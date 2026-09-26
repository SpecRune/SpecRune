//go:build windows

package cli

import (
	"os/exec"
	"syscall"
)

// applyWorkerSpawnAttrs 给 channel worker 进程加 Windows 启动属性。
//
// worker 由 supervisor 派生：supervisor 在终端里启动时 worker 继承其控制台，
// 无所谓窗口；但 supervisor 若从无控制台的宿主链（daemon → spawnDetached →
// supervisor）派生，worker 这种控制台子系统程序会被分到新的可见控制台，
// 表现为常驻黑框。CREATE_NO_WINDOW 让它拿到隐藏控制台，两种宿主形态下都
// 不出窗。
//
// 只设窗口可见性，不动进程组：worker 的 Ctrl-C 传播语义保持原样，终止仍走
// supervisor 的既有 kill 路径。
func applyWorkerSpawnAttrs(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.CreationFlags |= createNoWindow
}
