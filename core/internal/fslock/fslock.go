// Package fslock 用内核文件锁表达跨进程互斥：谁持有由内核记录，持锁进程退出
// （含被杀）即释放，没有过期锁、残留回收或接管。
package fslock

import (
	"cmp"
	"errors"
	"os"
)

// ErrBusy 表示锁正被别的进程（或本进程的另一个句柄）持有。
var ErrBusy = errors.New("file lock held by another handle")

// TryLockExclusive 非阻塞地对 f 加排他内核锁；被占用返回 ErrBusy，其它错误
// （如文件系统不支持文件锁）原样返回。
func TryLockExclusive(f *os.File) error { return tryLockExclusive(f) }

// Unlock 释放 f 上由 TryLockExclusive 取得的锁。
func Unlock(f *os.File) error { return unlock(f) }

// withLockFd 在 f 的描述符上执行一次系统调用。描述符经 SyscallConn 取，不改
// poller 状态；回调只在 Control 成功时运行，所以回调里的错误优先。
func withLockFd(f *os.File, op func(fd uintptr) error) error {
	var err error
	conn, cerr := f.SyscallConn()
	if cerr != nil {
		return cerr
	}
	cerr = conn.Control(func(fd uintptr) { err = op(fd) })
	return cmp.Or(err, cerr)
}
