//go:build darwin

package platform

// macOS 的自启动载体是 LaunchAgent（用户级 launchd 服务）。只设 RunAtLoad
// 而不设 KeepAlive：登录时拉起一次即可；KeepAlive 会在 `specrune daemon stop`
// 后立刻把进程拉回来，跟手动停止打架。

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

// AutostartLabel 是 LaunchAgent 的 Label，也是 plist 文件名的主体。
const AutostartLabel = "com.specrune.daemon"

// autostartPlistPath 返回 plist 的落盘位置。
func autostartPlistPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "Library", "LaunchAgents", AutostartLabel+".plist"), nil
}

// BuildAutostartPlist 渲染 plist 内容。独立出来是为了可测：
// XML 少一个闭合标签要到下次登录才暴露。
func BuildAutostartPlist(exe string) string {
	return fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key>
	<string>%s</string>
	<key>ProgramArguments</key>
	<array>
		<string>%s</string>
		<string>daemon</string>
		<string>run</string>
	</array>
	<key>RunAtLoad</key>
	<true/>
</dict>
</plist>
`, AutostartLabel, exe)
}

func autostartStatus() (AutostartStatus, error) {
	plist, err := autostartPlistPath()
	if err != nil {
		return AutostartStatus{}, err
	}
	if _, err := os.Stat(plist); err != nil {
		return AutostartStatus{}, nil
	}
	return AutostartStatus{Installed: true, Detail: "LaunchAgent: " + plist}, nil
}

func installAutostart(exe string) (AutostartStatus, error) {
	plist, err := autostartPlistPath()
	if err != nil {
		return AutostartStatus{}, err
	}
	if err := os.MkdirAll(filepath.Dir(plist), 0o755); err != nil {
		return AutostartStatus{}, err
	}
	if err := os.WriteFile(plist, []byte(BuildAutostartPlist(exe)), 0o644); err != nil {
		return AutostartStatus{}, err
	}
	// load 失败不回滚写盘：plist 本身没错，多半是旧实例还在或 launchd 忙，
	// 下次登录照样生效。带上 load 的报错让用户能判断当下要不要处理。
	if err := exec.Command("launchctl", "load", plist).Run(); err != nil {
		return AutostartStatus{Installed: true, Detail: "LaunchAgent: " + plist},
			fmt.Errorf("plist 已写入 %s，但 launchctl load 失败: %w（下次登录仍会生效）", plist, err)
	}
	return AutostartStatus{Installed: true, Detail: "LaunchAgent: " + plist}, nil
}

func removeAutostart() error {
	plist, err := autostartPlistPath()
	if err != nil {
		return err
	}
	if _, err := os.Stat(plist); err != nil {
		return ErrAutostartNotInstalled
	}
	// 同 load：unload 失败只影响「当下这一份常驻」，文件删除后登记已解除。
	_ = exec.Command("launchctl", "unload", plist).Run()
	return os.Remove(plist)
}
