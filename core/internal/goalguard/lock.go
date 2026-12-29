//go:build darwin || linux

package goalguard

import (
	"errors"
	"os"

	"specrune/internal/fslock"
)

// InstallLock acquires a lock on the installer's open directory. Closing
// our copy preserves the lock until the installer finishes or rolls back.
func InstallLock() error {
	dir := os.NewFile(3, "Goal install lock")
	if dir == nil {
		return errors.New("需要安装器传入工作树目录描述符 3")
	}
	defer func() { _ = dir.Close() }()
	info, err := dir.Stat()
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return errors.New("请传入工作树目录以取得 Goal 安装锁")
	}
	return fslock.TryLockExclusive(dir)
}
