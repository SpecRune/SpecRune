//go:build linux

package platform

// Linux 的自启动载体是 systemd user unit。选 systemd 而不是 XDG autostart
// 的原因：daemon 是长驻服务，systemd 给崩溃重启（Restart=on-failure）与
// `systemctl --user status` 的可观测性，XDG autostart 两者皆无。
//
// 写完 unit 后要过一遍 systemctl（daemon-reload + enable）。systemctl
// 不可用（无 systemd 的容器/WSL1）时不静默：unit 已落盘，报错里带上
// 手动启用命令，用户补一句 shell 就能接上。

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// AutostartUnitFileName 是 systemd user unit 的文件名。
const AutostartUnitFileName = AutostartEntryName + ".service"

// autostartUnitPath 返回 unit 文件的落盘位置（用户级，无需 root）。
func autostartUnitPath() (string, error) {
	configDir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(configDir, "systemd", "user", AutostartUnitFileName), nil
}

// BuildAutostartUnit 渲染 unit 文件内容。独立出来是为了可测：
// 内容错了要到下次登录才暴露，测试必须在写盘之前就拦住。
func BuildAutostartUnit(exe string) string {
	return fmt.Sprintf(`[Unit]
Description=SpecRune daemon

[Service]
ExecStart=%s
Restart=on-failure

[Install]
WantedBy=default.target
`, AutostartCommand(exe))
}

func autostartStatus() (AutostartStatus, error) {
	unit, err := autostartUnitPath()
	if err != nil {
		return AutostartStatus{}, err
	}
	if _, err := os.Stat(unit); err != nil {
		return AutostartStatus{}, nil
	}
	return AutostartStatus{Installed: true, Detail: "systemd user unit: " + unit}, nil
}

func installAutostart(exe string) (AutostartStatus, error) {
	unit, err := autostartUnitPath()
	if err != nil {
		return AutostartStatus{}, err
	}
	if err := os.MkdirAll(filepath.Dir(unit), 0o755); err != nil {
		return AutostartStatus{}, err
	}
	if err := os.WriteFile(unit, []byte(BuildAutostartUnit(exe)), 0o644); err != nil {
		return AutostartStatus{}, err
	}
	if err := runSystemctl("daemon-reload"); err != nil {
		return AutostartStatus{Installed: true, Detail: "systemd user unit: " + unit},
			fmt.Errorf("unit 已写入 %s，但 systemctl 不可用（无 systemd 环境？）。"+
				"下次登录不会自动启动；有 systemd 时手动执行: systemctl --user enable %s",
				unit, AutostartUnitFileName)
	}
	if err := runSystemctl("enable", AutostartUnitFileName); err != nil {
		return AutostartStatus{Installed: true, Detail: "systemd user unit: " + unit},
			fmt.Errorf("unit 已写入 %s，但 enable 失败: %w。手动执行: systemctl --user enable %s",
				unit, err, AutostartUnitFileName)
	}
	return AutostartStatus{Installed: true, Detail: "systemd user unit: " + unit}, nil
}

func removeAutostart() error {
	unit, err := autostartUnitPath()
	if err != nil {
		return err
	}
	if _, err := os.Stat(unit); err != nil {
		return ErrAutostartNotInstalled
	}
	// disable 失败不挡删除：unit 文件一删，enable 记录就成了悬空引用，
	// daemon-reload 会清掉它。把 disable 的报错压成提示而非错误。
	if derr := runSystemctl("disable", AutostartUnitFileName); derr != nil {
		_ = derr // 同上：悬空 enable 由 daemon-reload 收尾，不值得打断卸载。
	}
	if err := os.Remove(unit); err != nil {
		return err
	}
	return runSystemctl("daemon-reload")
}

// runSystemctl 执行 systemctl --user。输出吞掉：enable 的成功静默是惯例，
// 失败时调用方自己组织报错。
func runSystemctl(args ...string) error {
	full := append([]string{"--user"}, args...)
	cmd := exec.Command("systemctl", full...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			return err
		}
		msg := strings.TrimSpace(stderr.String())
		if msg != "" {
			return fmt.Errorf("%w: %s", err, msg)
		}
		return err
	}
	return nil
}
