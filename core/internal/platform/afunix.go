package platform

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// AFUnixSupported 在临时目录里做一次真实的 Listen 探测，确认当前系统支持
// AF_UNIX 流式套接字。
//
// 为什么需要运行期探测：Zig 的 `has_unix_sockets` 是编译期常量，配置漏写会
// 静默编译成「不支持」；Go 没有这个陷阱——系统版本过低时 Listen 直接报错。
// 但报错信息很难读懂，所以我们在启动时主动探测一次并给出可操作的提示。
//
// 实测（Windows 11 Build 26200）：AF_UNIX 可用，往返正常。
func AFUnixSupported() error {
	dir, err := RuntimeDir()
	if err != nil {
		// 退到系统临时目录，探测本身不应因为缓存目录问题而失败
		dir = os.TempDir()
	}
	probe, err := checkSocketPath(filepath.Join(dir, "specrune-probe.sock"))
	if err != nil {
		// 路径太长也要能探测：换临时目录里的极短名
		probe = filepath.Join(os.TempDir(), "sr.sock")
	}
	_ = os.Remove(probe)

	ln, err := net.Listen("unix", probe)
	if err != nil {
		return fmt.Errorf(
			"当前系统不支持 AF_UNIX 流式套接字: %w\n"+
				"  Windows 需要 10 1803（Redstone 4）或更高版本。\n"+
				"  本机系统: %s", err, osDescription())
	}
	_ = ln.Close()
	_ = os.Remove(probe)
	return nil
}

// DialTimeout 以带超时的方式连接本地套接字。
func DialTimeout(socketPath string, timeout time.Duration) (net.Conn, error) {
	return net.DialTimeout("unix", socketPath, timeout)
}

// Listen 在给定路径上绑定 AF_UNIX 监听套接字。
func Listen(socketPath string) (net.Listener, error) {
	if _, err := checkSocketPath(socketPath); err != nil {
		return nil, err
	}
	ln, err := net.Listen("unix", socketPath)
	if err != nil {
		if strings.Contains(err.Error(), "invalid argument") {
			return nil, fmt.Errorf(
				"绑定套接字失败（%w）。常见原因：路径超过 %d 字节，或系统版本过低。\n  路径: %s",
				err, UnixPathMax, socketPath)
		}
		return nil, err
	}
	// Unix 下显式收紧权限；Windows 下由 %LOCALAPPDATA% 的 ACL 覆盖，
	// Chmod 在那里是 no-op，不会报错。
	if err := os.Chmod(socketPath, 0o600); err != nil && !os.IsNotExist(err) {
		// 权限收紧失败不阻断启动，但要让调用方知道
		return ln, fmt.Errorf("警告: 无法收紧套接字权限: %w", err)
	}
	return ln, nil
}
