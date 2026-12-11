//go:build !windows

package cli

import (
	"errors"
	"os"
	"os/exec"
	"syscall"
)

func lockAutoUpdateFile(f *os.File) error {
	err := withAutoUpdateLockFd(f, func(fd uintptr) error {
		return syscall.Flock(int(fd), syscall.LOCK_EX|syscall.LOCK_NB)
	})
	if errors.Is(err, syscall.EWOULDBLOCK) {
		return errAutoUpdateLockBusy
	}
	return err
}

func unlockAutoUpdateFile(f *os.File) error {
	return withAutoUpdateLockFd(f, func(fd uintptr) error {
		return syscall.Flock(int(fd), syscall.LOCK_UN)
	})
}

// hook 进程随即退出；Setsid 保证子进程不随宿主进程组收到 SIGHUP，升级在
// 后台继续跑完（req:upgrade-contract#auto-update-contract）。
func prepareDetachedAutoUpdate(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.Setsid = true
}

// setAutoUpdateCommandLine 只在 Windows 的 cmd.exe 分支使用；POSIX 没有
// 「用 CreateProcess 现成命令行」这个概念，保留空实现让调用点跨平台。
func setAutoUpdateCommandLine(cmd *exec.Cmd, line string) {}
