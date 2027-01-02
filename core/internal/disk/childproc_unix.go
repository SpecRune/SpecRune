//go:build !windows

package disk

import "os/exec"

// HideChildWindow 是 Windows 之外的空实现：POSIX 派生子进程不涉及控制台
// 分配，没有闪窗问题。保留钩子让 RunGitFull 的调用点保持平台无关。
func HideChildWindow(cmd *exec.Cmd) {}
