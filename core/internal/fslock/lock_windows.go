//go:build windows

package fslock

import (
	"errors"
	"os"

	"golang.org/x/sys/windows"
)

// lockOffset 把锁范围挪到正文之外：排障的人照常能读锁文件内容。
const lockOffset = 0x7fffffff

func tryLockExclusive(f *os.File) error {
	err := withLockFd(f, func(fd uintptr) error {
		ov := windows.Overlapped{Offset: lockOffset}
		return windows.LockFileEx(windows.Handle(fd),
			windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY, 0, 1, 0, &ov)
	})
	if errors.Is(err, windows.ERROR_LOCK_VIOLATION) {
		return ErrBusy
	}
	return err
}

func unlock(f *os.File) error {
	return withLockFd(f, func(fd uintptr) error {
		ov := windows.Overlapped{Offset: lockOffset}
		return windows.UnlockFileEx(windows.Handle(fd), 0, 1, 0, &ov)
	})
}
