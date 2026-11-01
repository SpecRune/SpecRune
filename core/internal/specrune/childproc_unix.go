//go:build !windows

package specrune

import "os/exec"

// hideChildWindow 是 Windows 之外的空实现：POSIX 派生子进程不涉及控制台
// 分配，没有闪窗问题。保留钩子让 RunGitFull 的调用点保持平台无关。
func hideChildWindow(cmd *exec.Cmd) {}
