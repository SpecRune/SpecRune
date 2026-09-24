package platform

import "os"

// processAlive 判断进程是否存活。
//
// 用 signal 0 探测：进程存在但没有权限发送信号时，Unix 返回 EPERM，
// 这也说明进程是活的，所以只有 ESRCH 才算「不存在」。
func processAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	if pid == os.Getpid() {
		return true
	}
	p, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	return signalProbe(p)
}
