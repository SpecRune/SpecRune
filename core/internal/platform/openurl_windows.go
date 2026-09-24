//go:build windows

package platform

import (
	"os/exec"
	"syscall"
)

// OpenURL 用系统默认浏览器打开一个 URL。
//
// 用 `rundll32 url.dll,FileProtocolHandler` 而不是 `cmd /c start`：
// 后者的 `start` 会把 URL 里 `&` 之后的部分当成新命令，而看板链接里
// 带查询参数是常态——那会变成一次「打开了浏览器但地址不完整」且
// 顺带执行了半条命令的故障。前者是 Windows 官方的协议处理器入口，
// 直接吃下整个 URL。
func OpenURL(url string) error {
	cmd := exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return cmd.Start()
}
