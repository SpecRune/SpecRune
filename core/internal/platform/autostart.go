// 自启动登记：让登录后守护进程（连带只读控制台）可用，而不必装系统服务。
//
// 需求规格 §3.2 的定位是「可选项」：守护进程本来就由客户端惰性拉起，
// 自启动只是给「想开机常驻的人」的便利。三平台机制各不相同，收敛在
// 本组文件（按 GOOS 分文件）：
//
//   - Windows: HKCU Run 注册表键（登录后拉起，无需管理员）
//   - Linux:   systemd user unit（~/.config/systemd/user/specrune.service）
//   - macOS:   LaunchAgent（~/Library/LaunchAgents/com.specrune.daemon.plist）
//
// 三者共同语义：登记的是 `<exe> daemon run`；重复安装幂等（覆盖旧登记，
// 顺带修正二进制路径变动）；卸载只移除登记，不碰正在运行的实例。

package platform

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// AutostartEntryName 是自启动条目的名字（注册表值名 / unit 名 / Label 的主体）。
const AutostartEntryName = "specrune"

// ErrAutostartNotInstalled 表示自启动尚未登记，卸载时用它区分「失败」与「本来就没有」。
var ErrAutostartNotInstalled = errors.New("specrune: 开机自启尚未登记")

// AutostartStatus 是自启动登记状态。
type AutostartStatus struct {
	// Installed 表示当前用户是否已登记自启动。
	Installed bool
	// Detail 描述登记机制与位置（用于 daemon status 展示）；未登记时为空。
	Detail string
}

// AutostartCommand 拼出登记用的命令行。exe 路径可能含空格，整体加引号；
// `daemon run` 是唯一的守护进程入口（单二进制，见需求规格 §3.2）。
// 刻意不用 %q：它会把 Windows 路径的反斜杠转义成 \\，注册表值里
// 出现双反斜杠虽然多半还能跑，但属于不可读的脏数据。
func AutostartCommand(exe string) string {
	return `"` + exe + `" daemon run`
}

// InstallAutostart 登记开机自启，返回登记结果的描述。
//
// exePath 必须是已解析好的绝对路径（调用方用 os.Executable() 取得）；
// 这里只做防御性检查，不做路径解析——把「自己在哪里」的知识留在调用侧，
// 测试与平台实现就不必依赖进程环境。
func InstallAutostart(exePath string) (AutostartStatus, error) {
	exe := strings.TrimSpace(exePath)
	if exe == "" {
		return AutostartStatus{}, errors.New("specrune: 自启动需要可执行文件路径")
	}
	if !filepath.IsAbs(exe) {
		return AutostartStatus{}, fmt.Errorf("specrune: 自启动需要绝对路径，得到 %q", exe)
	}
	if _, err := os.Stat(exe); err != nil {
		return AutostartStatus{}, fmt.Errorf("specrune: 可执行文件不可用: %w", err)
	}
	return installAutostart(exe)
}

// RemoveAutostart 移除自启动登记。尚未登记时返回 ErrAutostartNotInstalled。
func RemoveAutostart() error {
	return removeAutostart()
}

// GetAutostartStatus 查询当前登记状态；查询失败一律视为未登记
// （自启动是纯增益，它的状态查询不该阻塞 status 命令）。
func GetAutostartStatus() AutostartStatus {
	st, err := autostartStatus()
	if err != nil {
		return AutostartStatus{}
	}
	return st
}
