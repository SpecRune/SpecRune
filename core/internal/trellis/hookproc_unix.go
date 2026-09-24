//go:build !windows

package trellis

import (
	"os/exec"
	"syscall"
)

// detachHookProcess 给钩子开一个新的会话（也就意味着新的进程组）。
//
// 这是「超时能杀掉整个钩子进程树」的前提：shell 与它的所有后代共享一个
// 新的进程组，于是可以对整组发信号。
func detachHookProcess(cmd *exec.Cmd) {
	if cmd.Process == nil {
		return
	}
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.Setpgid = true
}

// killHookTree 向钩子所在的整个进程组发 SIGKILL。
//
// 只杀直接子进程会留下孙进程活着并握着继承来的 stdout/stderr 管道，
// 之后收集输出就会一直阻塞——正是超时机制想要防住的那种「永不返回」。
func killHookTree(cmd *exec.Cmd) {
	if cmd.Process == nil {
		return
	}
	pgid, err := syscall.Getpgid(cmd.Process.Pid)
	if err == nil {
		if killErr := syscall.Kill(-pgid, syscall.SIGKILL); killErr == nil {
			return
		}
	}
	_ = cmd.Process.Kill()
}
