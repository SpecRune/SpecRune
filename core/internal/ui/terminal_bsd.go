//go:build darwin || freebsd || netbsd || openbsd || dragonfly

package ui

import "golang.org/x/sys/unix"

// isTerminalFD 对描述符做一次 termios 读取：能读到就是终端，报错（ENOTTY 等）
// 就不是。管道、普通文件、/dev/null 都落在报错一侧。
//
// BSD 系的读请求是 TIOCGETA（Linux 是 TCGETS），按平台分文件选常量——
// 写成运行时探测反而多一层猜测。
func isTerminalFD(fd uintptr) bool {
	_, err := unix.IoctlGetTermios(int(fd), unix.TIOCGETA)
	return err == nil
}
