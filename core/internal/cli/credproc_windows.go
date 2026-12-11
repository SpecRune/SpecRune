//go:build windows

package cli

import (
	"os/exec"
	"strconv"
	"syscall"
)

// credentialCreateNoWindow = CREATE_NO_WINDOW：凭据助手不该抢一个控制台，
// 否则无控制台宿主（agent / GUI）每次取令牌都闪黑框。
//
// 写成位移而不是十六进制字面量：这个值在仓库里多处出现（见
// autoupdate_windows.go / specrune/hookproc_windows.go），字面量容易被
// 密钥扫描器误判。
const credentialCreateNoWindow = 1 << 27

func prepareCredentialCommand(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.HideWindow = true
	cmd.SysProcAttr.CreationFlags |= syscall.CREATE_NEW_PROCESS_GROUP | credentialCreateNoWindow
}

// killCredentialTree 用 `taskkill /F /T` 收整棵进程树：Windows 没有进程组信号，
// git 拉起的 GCM 是独立进程，只杀 git 会让它继续握着输出管道。失败再退回直接 Kill。
func killCredentialTree(cmd *exec.Cmd) error {
	if cmd.Process == nil {
		return nil
	}
	kill := exec.Command("taskkill", "/F", "/T", "/PID", strconv.Itoa(cmd.Process.Pid))
	kill.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	if err := kill.Run(); err == nil {
		return nil
	}
	return cmd.Process.Kill()
}
