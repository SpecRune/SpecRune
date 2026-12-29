package specrune

import (
	"errors"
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

var errRuntimeLockUnsupported = errors.New("文件系统不支持内核锁")

// 会话指针和可丢弃的观察窗口各用独立的锁。文件只用作锁，
// 不向可能被替换的文件写持有者信息。
func acquireRuntimeLock(path string, until time.Time) (*kernelLock, error) {
	return acquireRuntimeLockWithFlags(path, until, 0)
}

func acquireRuntimeLockWithFlags(path string, until time.Time, flags int) (*kernelLock, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	if info, err := os.Lstat(path); err == nil && !info.Mode().IsRegular() {
		return nil, fmt.Errorf("锁路径不是普通文件: %s", path)
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR|flags, 0o600)
	if err != nil {
		return nil, err
	}
	for {
		err = tryLockFile(f)
		if err == nil {
			return &kernelLock{file: f}, nil
		}
		// 只有内核加锁本身可以报告不支持。打开锁文件的错误必须保留。
		if err == os.ErrInvalid || errors.Is(err, errors.ErrUnsupported) {
			_ = f.Close()
			return nil, errRuntimeLockUnsupported
		}
		if !errors.Is(err, fslock.ErrBusy) || time.Now().After(until) {
			_ = f.Close()
			return nil, err
		}
		time.Sleep(2 * time.Millisecond)
	}
}

// 即使文件系统不支持内核锁，仍可按原有方式原子写入并核对指针版本。
// 已知其他进程在移动或改绑时，不能跳过它的锁。
func lockSessions(root string) (*kernelLock, error) {
	lock, err := acquireRuntimeLock(SessionsDir(root)+".lock", time.Now().Add(3*time.Second))
	if err != nil && !errors.Is(err, errRuntimeLockUnsupported) {
		return nil, fmt.Errorf("无法锁定会话目录 %s，请检查权限或稍后重试: %w", SessionsDir(root), err)
	}
	if err := recoverPendingSessions(root, lock != nil); err != nil {
		lock.release()
		return nil, fmt.Errorf("未能恢复会话指针，请检查 %s 后重试: %w", SessionsDir(root), err)
	}
	return lock, nil
}
