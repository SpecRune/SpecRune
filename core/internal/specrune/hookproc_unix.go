//go:build !windows

package specrune

import (
	"os/exec"
	"syscall"
)

// detachHookProcess 给钩子开一个新的会话（也就意味着新的进程组）。
//
// 这是「超时能杀掉整个钩子进程树」的前提：shell 与它的所有后代共享一个
// 新的进程组，于是可以对整组发信号。调用方必须保证它在 cmd.Start() **之前**
// 执行（见 prepareHookCmd）——SysProcAttr 只在 Start 时被读取，之后再设
// 等于从未生效；也正因为如此，这里不能有 cmd.Process == nil 守卫。
func detachHookProcess(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.Setpgid = true
}

// killHookTree 向钩子所在的整个进程组发 SIGKILL。
//
// 只杀直接子进程会留下孙进程活着并握着继承来的 stdout/stderr 管道，
// 之后收集输出就会一直阻塞——正是超时机制想要防住的那种「永不返回」。
//
// 自组保护：隔离万一没生效（回归），子进程的 pgid 就是本进程的 pgid，
// 对 -pgid 发 SIGKILL 等于自杀。判别出这种情形时退回只杀直接子进程。
//
// ownErr != nil 也退回：读不到本进程的 pgid，就**证明不了**子进程一定在别的
// 组里，此时发组信号仍可能打到自己身上。证明不了就不发——与 {#ablation-lock}
// 的「不确定 → 往挡住的方向倒」同一条纪律，这里挡的是「杀掉自己」。
func killHookTree(cmd *exec.Cmd) {
	if cmd.Process == nil {
		return
	}
	pgid, err := syscall.Getpgid(cmd.Process.Pid)
	if err == nil {
		own, ownErr := syscall.Getpgid(0)
		if ownErr != nil || pgid == own {
			_ = cmd.Process.Kill()
			return
		}
		if killErr := syscall.Kill(-pgid, syscall.SIGKILL); killErr == nil {
			return
		}
	}
	_ = cmd.Process.Kill()
}
