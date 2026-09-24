//go:build !windows

package platform

import (
	"errors"
	"os"
	"syscall"
)

// signalProbe 在 Unix 上用 signal 0 探测进程存活。
func signalProbe(p *os.Process) bool {
	err := p.Signal(syscall.Signal(0))
	if err == nil {
		return true
	}
	// EPERM: 进程存在但无权限 —— 视为存活
	return errors.Is(err, syscall.EPERM)
}
