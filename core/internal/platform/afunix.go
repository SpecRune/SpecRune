package platform

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// AFUnixSupported 做一次真实的 Listen 探测，确认当前系统支持 AF_UNIX 流式套接字。
//
// 为什么需要运行期探测：Zig 的 `has_unix_sockets` 是编译期常量，配置漏写会
// 静默编译成「不支持」；Go 没有这个陷阱——系统版本过低时 Listen 直接报错。
// 但报错信息很难读懂，所以我们在启动时主动探测一次并给出可操作的提示。
//
// 为什么探测文件名带 PID：固定名 specrune-probe.sock 曾被用在这里，而 Windows
// 上被占用的 AF_UNIX 文件删不掉（os.Remove 返回 Access is denied）。一旦某次
// 探测留下残骸，之后每次启动都在 bind 时撞 WSAEADDRINUSE，上层把它解释成
// 「当前系统不支持 AF_UNIX」——既不是真相，也无从恢复，是个死局。
// 带上 PID 后残骸最多影响自己那一次，下一次启动天然绕开。
//
// 实测（Windows 11 Build 26200）：AF_UNIX 可用，往返正常。
func AFUnixSupported() error {
	dir, err := RuntimeDir()
	if err != nil {
		// 退到系统临时目录，探测本身不应因为缓存目录问题而失败
		dir = os.TempDir()
	}
	// 清理上一次留下的过期探针文件，再开始本次探测。
	//
	// Windows 上 ln.Close() 之后紧接着 os.Remove 偶尔仍返回 Access is denied
	//（内核释放那个文件对象要晚一步），于是每次启动都可能留一个 0 字节残骸。
	// 文件名带 PID 让它们互相不冲突，但没人回收的话 %LOCALAPPDATA%\SpecRune
	// 里会越堆越多——而用户完全不知道那是什么。
	sweepStaleProbes(dir)

	probe, err := checkSocketPath(filepath.Join(dir, fmt.Sprintf("specrune-probe-%d.sock", os.Getpid())))
	if err != nil {
		// 路径太长也要能探测：换临时目录里的极短名
		probe = filepath.Join(os.TempDir(), "sr.sock")
	}
	_ = os.Remove(probe)

	ln, err := net.Listen("unix", probe)
	if err != nil {
		// 「地址已被占用」跟「系统不支持」是两回事，不能混为一谈：
		// 前者是文件名撞车/残骸，换一个名字就好；后者才是环境不具备条件。
		if isAddrInUse(err) {
			fallback := filepath.Join(os.TempDir(), fmt.Sprintf("sr-%d.sock", time.Now().UnixNano()))
			_ = os.Remove(fallback)
			if ln2, err2 := net.Listen("unix", fallback); err2 == nil {
				_ = ln2.Close()
				_ = os.Remove(fallback)
				return nil
			}
		}
		return fmt.Errorf(
			"AF_UNIX 流式套接字不可用: %w\n"+
				"  Windows 需要 10 1803（Redstone 4）或更高版本。\n"+
				"  本机系统: %s", err, osDescription())
	}
	_ = ln.Close()
	_ = os.Remove(probe)
	return nil
}

// sweepStaleProbes 删掉一天前的探针残骸。
//
// 只碰自己认得的文件（specrune-probe-*.sock），且只看修改时间：删别人的
// 套接字文件会让别的守护进程下次起不来，那种错误既难归因也不可恢复。
// 删除失败的忽略——它们是零字节垃圾，不值得为它们阻塞启动。
func sweepStaleProbes(dir string) {
	const maxAge = 24 * time.Hour
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		name := e.Name()
		if !strings.HasPrefix(name, "specrune-probe-") || !strings.HasSuffix(name, ".sock") {
			continue
		}
		info, ierr := e.Info()
		if ierr != nil {
			continue
		}
		if time.Since(info.ModTime()) < maxAge {
			continue
		}
		_ = os.Remove(filepath.Join(dir, name))
	}
}

// DialTimeout 以带超时的方式连接本地套接字。
func DialTimeout(socketPath string, timeout time.Duration) (net.Conn, error) {
	return net.DialTimeout("unix", socketPath, timeout)
}

// isAddrInUse 判断错误是否为「地址/文件已被占用」。
//
// 三个平台的措辞都不一样，而 Windows 那句尤其荒唐
// （"Only one usage of each socket address is normally permitted"）——
// 不看这份清单没人能认出这就是 EADDRINUSE。
func isAddrInUse(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	for _, s := range []string{
		"address already in use",
		"Only one usage of each socket address",
		"EADDRINUSE",
	} {
		if strings.Contains(msg, s) {
			return true
		}
	}
	return false
}

// Listen 在给定路径上绑定 AF_UNIX 监听套接字。
//
// 绑定前先处理残骸：守护进程被 kill -9 / 崩溃后，套接字文件会留在磁盘上，
// 而 Windows 的 AF_UNIX 不允许覆盖既有文件（bind 返回 WSAEADDRINUSE），
// 结果就是守护进程再也起不来，而报错看不出跟残骸有关。
// 但清理前必须确认没有活着的进程在听——否则就是去偷另一个守护进程的套接字。
func Listen(socketPath string) (net.Listener, error) {
	if _, err := checkSocketPath(socketPath); err != nil {
		return nil, err
	}
	if _, err := os.Stat(socketPath); err == nil {
		if conn, derr := DialTimeout(socketPath, 300*time.Millisecond); derr == nil {
			_ = conn.Close()
			return nil, fmt.Errorf("套接字已被占用（守护进程可能已在运行）: %s", socketPath)
		}
		if rerr := os.Remove(socketPath); rerr != nil {
			return nil, fmt.Errorf(
				"清理残留套接字文件失败 %s: %w\n"+
					"  这是上次异常退出留下的残骸，Windows 上被占用的 AF_UNIX 文件无法删除。",
				socketPath, rerr)
		}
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
