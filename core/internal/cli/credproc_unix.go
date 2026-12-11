//go:build !windows

package cli

import (
	"os/exec"
	"syscall"
)

// prepareCredentialCommand 把凭据子进程放进独立进程组：超时时能整组收掉，
// 而不是只杀 git、留下握着管道的助手孙进程（GCM / shell 助手）。
func prepareCredentialCommand(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.Setpgid = true
}

// killCredentialTree 向整个进程组发 SIGKILL；组已不存在时退回直接 Kill。
//
// 返回 nil 表示「终止请求已发出」——调用方只关心能否让 Wait 收敛。
func killCredentialTree(cmd *exec.Cmd) error {
	if cmd.Process == nil {
		return nil
	}
	if err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL); err != nil {
		return cmd.Process.Kill()
	}
	return nil
}
