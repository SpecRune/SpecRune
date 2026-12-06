package specrune

import (
	"os"
	"path/filepath"
	"strings"
)

// installchannel.go 判定本进程是 npm 安装还是独立二进制（req:npm/npm-distribution#launcher-contract）。
//
// npm 启动器注入 SPECRUNE_LAUNCHER=npm（npm/cli/lib/launcher.js），这是显式信号；
// 路径（node_modules）是兜底——用户绕过启动器直接执行平台包里的二进制时没有 env，
// 但那棵树同样归 npm 所有。判定结果供 upgrade 分流到 npm 升级链、init 识别 npx
// 缓存目录、doctor 报告安装渠道。

// LauncherEnv 是 npm 启动器注入的安装渠道信号名。
const LauncherEnv = "SPECRUNE_LAUNCHER"

// NpxBootstrapEnv 是 npm 启动器注入的 npx 引导结果（present / installed / hinted /
// failed / skipped）。经 npx 运行时启动器先把自己落成 npm 全局安装，init 据此
// 决定是否还要再提示一次。
const NpxBootstrapEnv = "SPECRUNE_NPX_BOOTSTRAP"

const (
	// InstallChannelNPM 表示二进制由 npm 包（node_modules）提供。
	InstallChannelNPM = "npm"
	// InstallChannelStandalone 表示独立二进制（release 下载、go build 等）。
	InstallChannelStandalone = "standalone"
)

// InstallChannel 判定当前进程的安装渠道：显式环境变量优先，路径兜底。
func InstallChannel() string {
	if strings.EqualFold(strings.TrimSpace(os.Getenv(LauncherEnv)), InstallChannelNPM) {
		return InstallChannelNPM
	}
	return InstallChannelFor(ExecutablePath())
}

// InstallChannelFor 仅按可执行文件路径判定安装渠道。
//
// slash 归一化后含 /node_modules/ 即 npm：Windows 的 os.Executable 返回反斜杠
// 路径，不能只按 POSIX 形态匹配。
func InstallChannelFor(exePath string) string {
	if hasPathSegment(exePath, "node_modules") {
		return InstallChannelNPM
	}
	return InstallChannelStandalone
}

// IsNpxTempPath 判断路径是否位于 npm 的 _npx 临时目录。
//
// npx 把包装进 `<_npx>/<hash>/node_modules/...`；那份副本只是缓存，随时会被清，
// 宿主钩子与安装器都不能依赖它。
func IsNpxTempPath(exePath string) bool {
	return hasPathSegment(exePath, "_npx")
}

// ExecutablePath 返回当前进程可执行文件的真实路径（解析符号链接）。
//
// 失败返回空串：调用方只按路径做保守判定，拿不到路径时等同 standalone，
// 不把探测失败升级成阻塞。
func ExecutablePath() string {
	path, err := os.Executable()
	if err != nil {
		return ""
	}
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		path = resolved
	}
	return path
}

// hasPathSegment 判断路径是否含指定目录段，大小写不敏感。
//
// 归一化后统一加前导斜杠，使相对路径（node_modules/...）与绝对路径同判；
// 段两侧必须都是分隔符，避免命中 `my_node_modules_backup` 这类同前缀目录。
func hasPathSegment(p, segment string) bool {
	p = strings.ToLower(strings.ReplaceAll(p, `\`, "/"))
	if p == "" {
		return false
	}
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	return strings.Contains(p, "/"+strings.ToLower(segment)+"/")
}
