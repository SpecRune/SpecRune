//go:build windows

package cli

import (
	"errors"
	"os"
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
)

// autoUpdateLockOffset 把锁范围挪到正文之外：排障的人照常能读锁文件内容。
const autoUpdateLockOffset = 0x7fffffff

func lockAutoUpdateFile(f *os.File) error {
	err := withAutoUpdateLockFd(f, func(fd uintptr) error {
		ov := windows.Overlapped{Offset: autoUpdateLockOffset}
		return windows.LockFileEx(windows.Handle(fd),
			windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY, 0, 1, 0, &ov)
	})
	if errors.Is(err, windows.ERROR_LOCK_VIOLATION) {
		return errAutoUpdateLockBusy
	}
	return err
}

func unlockAutoUpdateFile(f *os.File) error {
	return withAutoUpdateLockFd(f, func(fd uintptr) error {
		ov := windows.Overlapped{Offset: autoUpdateLockOffset}
		return windows.UnlockFileEx(windows.Handle(fd), 0, 1, 0, &ov)
	})
}

// 宿主（OpenCode / Pi）可能没有可见控制台；不隐藏时 cmd.exe 与原生二进制
// 每次点火都会闪一个黑框（req:upgrade-contract#auto-update-contract）。
//
// 注意：这里只隐藏窗口，不是 Unix `Setsid` 意义上的「脱离进程树」——Windows
// 的 `taskkill /T` 仍会按父 PID 找到升级进程。升级进程不被连带杀掉靠的是宿主
// 收尾：成功与 error 帧都走 `settleBridgeProcess`，只有 timeout / 管道异常才杀树。
func prepareDetachedAutoUpdate(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.HideWindow = true
	cmd.SysProcAttr.CreationFlags |= 0x08000000 // CREATE_NO_WINDOW
}

// Go 默认的 Windows 参数转义会把内层引号写成 `\"`，而 cmd.exe 不认这种转义；
// 这里必须与 TS 侧 `windowsVerbatimArguments` 同形，原样交给 cmd.exe 解析
// （req:npm/npm-distribution#install-awareness）。
func setAutoUpdateCommandLine(cmd *exec.Cmd, line string) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.CmdLine = line
}
