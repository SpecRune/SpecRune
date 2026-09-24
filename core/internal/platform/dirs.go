// Package platform 收敛操作系统差异：运行时目录定位、本地套接字、
// 单例锁文件、对端身份校验。
//
// 设计约束（见需求规格 §10.2 / §10.4）：
//
//  1. 守护进程是跨仓库全局单例，套接字不隶属于任何仓库；
//  2. Windows 的 AF_UNIX 路径上限为 108 字节（UNIX_PATH_MAX），
//     所以套接字必须落在用户级短路径下，且启动时必须做长度断言。
package platform

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// UnixPathMax 是 AF_UNIX 路径的硬上限。
//
// Windows 上这个限制真实生效（Go 的 syscall/types_windows.go:
// `const UNIX_PATH_MAX = 108 // defined in afunix.h`），超限时 bind 会返回
// 难以理解的 `invalid argument`，因此必须自己先断言。
const UnixPathMax = 108

// AppDirName 是用户级目录名。
const AppDirName = "SpecRune"

// SocketFileName 是守护进程套接字文件名，故意取得很短。
const SocketFileName = "daemon.sock"

// ErrNotInitialized 表示用户级目录尚未建立。
var ErrNotInitialized = errors.New("specrune: 运行时目录不存在")

// RuntimeDir 返回用户级运行时目录（套接字、pid、令牌、日志）。
//
// Windows: %LOCALAPPDATA%\SpecRune
// Linux:   $XDG_CACHE_HOME/specrune 或 ~/.cache/specrune
// macOS:   ~/Library/Caches/SpecRune
//
// Windows 上该目录默认由 NTFS ACL 保护为「仅当前用户」，
// 因此套接字天然不可被同机其他用户连接，无需写安全描述符代码。
func RuntimeDir() (string, error) {
	base, err := os.UserCacheDir()
	if err != nil {
		return "", fmt.Errorf("定位用户缓存目录失败: %w", err)
	}
	return filepath.Join(base, AppDirName), nil
}

// ConfigDir 返回用户级配置目录（仓库注册表）。
func ConfigDir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("定位用户配置目录失败: %w", err)
	}
	return filepath.Join(base, AppDirName), nil
}

// EnsureRuntimeDir 建立运行时目录并返回其路径。
func EnsureRuntimeDir() (string, error) {
	dir, err := RuntimeDir()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("创建运行时目录失败 %s: %w", dir, err)
	}
	return dir, nil
}

// EnsureConfigDir 建立配置目录并返回其路径。
func EnsureConfigDir() (string, error) {
	dir, err := ConfigDir()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("创建配置目录失败 %s: %w", dir, err)
	}
	return dir, nil
}

// SocketPath 返回守护进程套接字的绝对路径，并断言其长度在上限内。
//
// 断言失败时返回的错误里带上完整的路径与长度，避免用户拿到
// 一个无法定位的 `bind: invalid argument`。
func SocketPath() (string, error) {
	dir, err := RuntimeDir()
	if err != nil {
		return "", err
	}
	return checkSocketPath(filepath.Join(dir, SocketFileName))
}

func checkSocketPath(p string) (string, error) {
	if n := len(p); n > UnixPathMax {
		return "", fmt.Errorf(
			"套接字路径超长（%d 字节 > %d 上限）: %s\n"+
				"  这是 AF_UNIX 的硬限制（Windows 上定义于 afunix.h）。\n"+
				"  请缩短用户级目录路径（如设置 LOCALAPPDATA 到更短的位置）",
			n, UnixPathMax, p)
	}
	return p, nil
}

// PidPath / TokenPath / LogPath 返回守护进程的运行时文件路径。
func PidPath() (string, error)   { return runtimeFile("daemon.pid") }
func TokenPath() (string, error) { return runtimeFile("daemon.token") }
func LogPath() (string, error)   { return runtimeFile("daemon.log") }
func LockPath() (string, error)  { return runtimeFile("daemon.lock") }

func runtimeFile(name string) (string, error) {
	dir, err := RuntimeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, name), nil
}

// RepoRegistryPath 返回仓库注册表路径（多项目中控的名单）。
func RepoRegistryPath() (string, error) {
	dir, err := ConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "repos.json"), nil
}

// NormalizePath 把路径规范化为可稳定比较的形式。
//
// Windows 路径大小写不敏感：若不做折叠，同一个仓库会被注册两次，
// 或绕过路径白名单。统一返回绝对路径 + Windows 下大小写折叠。
func NormalizePath(p string) string {
	if p == "" {
		return ""
	}
	abs, err := filepath.Abs(p)
	if err != nil {
		abs = p
	}
	abs = filepath.Clean(abs)
	if runtime.GOOS == "windows" {
		abs = strings.ToLower(abs)
	}
	return abs
}

// SamePath 判断两个路径是否指向同一位置（含 Windows 大小写折叠）。
func SamePath(a, b string) bool {
	if a == "" || b == "" {
		return a == b
	}
	return NormalizePath(a) == NormalizePath(b)
}
