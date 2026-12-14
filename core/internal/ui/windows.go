//go:build windows

package ui

import (
	"io"
	"os"

	"golang.org/x/sys/windows"
)

// enableLegacyANSI 给老 conhost 打开 VT 序列支持（Win10+；Windows Terminal
// 原生支持）。非控制台句柄（管道、文件、测试 buffer）在 GetConsoleMode
// 一层就直接返回，天然 no-op。
//
// 描述符经 SyscallConn 取而不是 f.Fd()：后者会让同一个 *os.File 之后未到期的
// deadline 失效（os.File.Fd 的文档契约），而 hook-serve 的超时压在 stdio 上。
//
// 任何一步失败都静默放行——最坏结果是没颜色，不是报错。
func enableLegacyANSI(w io.Writer) {
	f, ok := w.(*os.File)
	if !ok {
		return
	}
	conn, err := f.SyscallConn()
	if err != nil {
		return
	}
	_ = conn.Control(func(fd uintptr) {
		h := windows.Handle(fd)
		var mode uint32
		if err := windows.GetConsoleMode(h, &mode); err != nil {
			return
		}
		if mode&windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING != 0 {
			return
		}
		_ = windows.SetConsoleMode(h, mode|windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING)
	})
}
