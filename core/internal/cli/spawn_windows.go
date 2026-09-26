//go:build windows

package cli

import (
	"os/exec"
	"syscall"
)

const (
	// createNoWindow = CREATE_NO_WINDOW，系统为子进程分配控制台但不显示窗口。
	// 与 DETACHED_PROCESS（完全不配控制台）互斥，二者不可叠加。
	// syscall 包在 Windows 上没有导出这个名字（CREATE_NEW_PROCESS_GROUP 有
	// 导出，直接用；同 trellis、daemon 的处理），按 Win32 的值定义。
	createNoWindow = 0x08000000
)

// spawnDetached 启动一个脱离本进程的 supervisor（Windows 版本）。
//
// 两个标志各管一件事：CREATE_NEW_PROCESS_GROUP 让 supervisor 不随我们的控制
// 台一起收到 CTRL_CLOSE_EVENT——否则用户一关终端，所有 worker 就跟着没了；
// CREATE_NO_WINDOW 管另一件事——发起方若在无控制台宿主链（daemon）上，
// supervisor 这个控制台子系统程序会被分到新的可见控制台，表现为常驻黑框。
// 两者互不替代，按位或叠加。
func spawnDetached(argv0 string, args, env []string) (*exec.Cmd, error) {
	cmd := exec.Command(argv0, args...)
	cmd.Env = env
	cmd.Stdin = nil
	cmd.Stdout = nil
	cmd.Stderr = nil
	cmd.SysProcAttr = supervisorProcAttr()
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	go func() { _ = cmd.Wait() }()
	return cmd, nil
}

// supervisorProcAttr 返回 supervisor 的脱离属性，单独立出来是为了让
// CreationFlags 能被结构性测试锁死（见 workerspawn_windows_test.go）。
func supervisorProcAttr() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{CreationFlags: syscall.CREATE_NEW_PROCESS_GROUP | createNoWindow}
}
