//go:build !windows

package fslock

import (
	"errors"
	"os"
	"syscall"
)

func tryLockExclusive(f *os.File) error {
	err := withLockFd(f, func(fd uintptr) error {
		return syscall.Flock(int(fd), syscall.LOCK_EX|syscall.LOCK_NB)
	})
	if errors.Is(err, syscall.EWOULDBLOCK) {
		return ErrBusy
	}
	return err
}

func unlock(f *os.File) error {
	return withLockFd(f, func(fd uintptr) error {
		return syscall.Flock(int(fd), syscall.LOCK_UN)
	})
}
