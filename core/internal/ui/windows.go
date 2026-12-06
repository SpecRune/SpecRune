//go:build windows

package ui

import (
	"io"
	"os"

	"charm.land/lipgloss/v2"
)

// enableLegacyANSI 给老 conhost 打开 VT 序列支持（Win10+；Windows Terminal
// 原生支持）。非控制台句柄（管道、文件、测试 buffer）在 GetConsoleMode
// 一层就直接返回，天然 no-op。
func enableLegacyANSI(w io.Writer) {
	if f, ok := w.(*os.File); ok {
		lipgloss.EnableLegacyWindowsANSI(f)
	}
}
