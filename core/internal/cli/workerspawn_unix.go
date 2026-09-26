//go:build !windows

package cli

import "os/exec"

// applyWorkerSpawnAttrs 是 Windows 之外的空实现：POSIX 派生子进程不涉及
// 控制台分配，没有闪窗问题。保留钩子让 channel_supervisor 的调用点保持
// 平台无关。
func applyWorkerSpawnAttrs(cmd *exec.Cmd) {}
