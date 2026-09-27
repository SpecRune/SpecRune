//go:build windows

package platform

// Windows 的自启动载体是 HKCU 的 Run 键：登录后由 explorer 拉起，无需
// 管理员权限，也不产生可见窗口残留。写注册表用 x/sys/windows/registry
// 而不是 shell 出 reg.exe：后者要处理引号转义，且错误信息隔了一层。

import (
	"fmt"

	"golang.org/x/sys/windows/registry"
)

// autostartRunKeyPath 是当前用户的登录自启动键。
const autostartRunKeyPath = `Software\Microsoft\Windows\CurrentVersion\Run`

// autostartValueName 是我们在 Run 键下的值名。
const autostartValueName = "SpecRune"

func autostartStatus() (AutostartStatus, error) {
	key, err := registry.OpenKey(registry.CURRENT_USER, autostartRunKeyPath, registry.QUERY_VALUE)
	if err != nil {
		// 键不存在 = 从未登记过，属正常状态。
		return AutostartStatus{}, nil
	}
	defer func() { _ = key.Close() }()
	val, _, err := key.GetStringValue(autostartValueName)
	if err == registry.ErrNotExist {
		return AutostartStatus{}, nil
	}
	if err != nil {
		return AutostartStatus{}, err
	}
	return AutostartStatus{Installed: true, Detail: "HKCU Run 键: " + val}, nil
}

func installAutostart(exe string) (AutostartStatus, error) {
	key, err := registry.OpenKey(registry.CURRENT_USER, autostartRunKeyPath, registry.SET_VALUE)
	if err != nil {
		return AutostartStatus{}, err
	}
	defer func() { _ = key.Close() }()
	cmd := AutostartCommand(exe)
	if err := key.SetStringValue(autostartValueName, cmd); err != nil {
		return AutostartStatus{}, err
	}
	return AutostartStatus{Installed: true, Detail: "HKCU Run 键: " + cmd}, nil
}

func removeAutostart() error {
	installed, err := autostartStatus()
	if err != nil {
		return err
	}
	if !installed.Installed {
		return ErrAutostartNotInstalled
	}
	key, err := registry.OpenKey(registry.CURRENT_USER, autostartRunKeyPath, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer func() { _ = key.Close() }()
	if err := key.DeleteValue(autostartValueName); err != nil {
		return fmt.Errorf("删除 Run 键值失败: %w", err)
	}
	return nil
}
