//go:build windows

package cli

import (
	"os/exec"
	"syscall"
)

// spawnDetached 启动一个脱离本进程的 supervisor（Windows 版本）。
//
// CREATE_NEW_PROCESS_GROUP 让 supervisor 不随我们的控制台一起收到
// CTRL_CLOSE_EVENT / SIGHUP——否则用户一关终端，所有 worker 就跟着没了。
func spawnDetached(argv0 string, args, env []string) (*exec.Cmd, error) {
	cmd := exec.Command(argv0, args...)
	cmd.Env = env
	cmd.Stdin = nil
	cmd.Stdout = nil
	cmd.Stderr = nil
	const createNewProcessGroup = 0x00000200
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNewProcessGroup}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	go func() { _ = cmd.Wait() }()
	return cmd, nil
}
