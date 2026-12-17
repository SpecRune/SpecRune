package specrune

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"specrune/internal/fslock"
)

// tryLockFile 是测试接缝：用来造出「文件系统不支持文件锁」这种本机造不出来的
// 加锁错误。
var tryLockFile = fslock.TryLockExclusive

// kernelLock 是持有中的内核排他锁。释放只解锁并关句柄，不删锁文件——内核锁绑在
// 这份文件上，删了再建就是另一把互不相知的锁。
type kernelLock struct {
	file *os.File
}

func tryAcquireKernelLock(path string) (*kernelLock, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := tryLockFile(file); err != nil {
		_ = file.Close()
		return nil, err
	}
	writeLockHolderInfo(file)
	return &kernelLock{file: file}, nil
}

// writeLockHolderInfo 写下的内容只供排障：读到它的人看到的是最后一次拿到锁的
// 进程，不代表此刻有人在持有。
func writeLockHolderInfo(file *os.File) {
	payload := fmt.Sprintf("%d\n%s\n", os.Getpid(), time.Now().UTC().Format(time.RFC3339))
	if _, err := file.WriteString(payload); err != nil {
		return
	}
	_ = file.Truncate(int64(len(payload)))
}

func (l *kernelLock) release() {
	if l == nil || l.file == nil {
		return
	}
	_ = fslock.Unlock(l.file)
	_ = l.file.Close()
}
