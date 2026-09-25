package daemon

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"specrune/internal/ipc"
	"specrune/internal/platform"
)

// Client 是与守护进程通信的客户端。
//
// 每条连接一个客户端：JSON-RPC 的请求-响应在单连接上串行处理，
// 这让「同一客户端的请求按发出顺序生效」成为可依赖的语义——
// 任务状态变更尤其需要这个保证。
type Client struct {
	conn *ipc.Conn
	seq  atomic.Int64
}

// Connect 连接守护进程；不负责把它拉起来（那是 EnsureDaemon 的事）。
func Connect() (*Client, error) {
	socketPath, err := platform.SocketPath()
	if err != nil {
		return nil, err
	}
	conn, err := platform.DialTimeout(socketPath, ClientDialTimeout)
	if err != nil {
		return nil, fmt.Errorf("连接守护进程失败 %s: %w", socketPath, err)
	}
	return &Client{conn: ipc.NewConnWithToken(conn, currentToken())}, nil
}

// currentToken 读取本用户的访问令牌；读不到时返回空串。
//
// 刻意不在客户端生成令牌：生成是守护进程启动时的事。客户端拿着空令牌去
// 连一个要求令牌的守护进程会被拒，而拒绝本身是对的信息——它说明这次调用
// 的资格有问题，不该被「顺手造一个」掩盖过去。
func currentToken() string {
	p, err := platform.TokenPath()
	if err != nil {
		return ""
	}
	return platform.ReadToken(p)
}

// Call 调用一个方法。
func (c *Client) Call(method string, params, out any) error {
	id := c.seq.Add(1)
	return c.conn.Call(id, method, params, out)
}

// Notify 发送一条通知。
func (c *Client) Notify(method string, params any) error {
	return c.conn.Notify(method, params)
}

// Close 关闭连接。
func (c *Client) Close() error { return c.conn.Close() }

// ErrDaemonUnavailable 表示守护进程不可用，调用方应降级为进程内直调。
var ErrDaemonUnavailable = fmt.Errorf("SpecRune 守护进程不可用")

// ErrTokenMismatch 表示守护进程在，但不认可本次调用携带的访问令牌。
//
// 它必须是一条独立的错误：令牌不对时守护进程是健康的，任何「说说错了就
// 杀掉重来」的处理都会沿着令牌问题把用户的数据服务一起误伤。
var ErrTokenMismatch = fmt.Errorf("SpecRune 访问令牌不匹配")

// maxSpawnFailures 是连续拉起失败的上限。
//
// 规格 §3.4 要求「连续失败 3 次后停止重试并明确告警」。这里的价值不在
// 计数本身，而在**不再静默地一遍遍重试**：拉起失败通常是环境性的（二进制
// 不在 PATH、AF_UNIX 被策略禁用、磁盘只读），重试一万次也不会变好，
// 反而会让每一次 Agent 调用都在启动超时上多等 5 秒。
const maxSpawnFailures = 3

// spawnFailures 记录本进程内连续拉起失败的次数，成功一次即清零。
var spawnFailures atomic.Int32

// EnsureDaemon 保证守护进程在运行，必要时把它拉起来。
//
// 这是「惰性启动」与「崩溃自愈」的同一个实现：调用方从不关心
// 守护进程是本来就在跑、刚刚被杀、还是从未启动过——它只调用这个方法，
// 然后得到一个可用的连接或一个明确的错误。
//
// 探测顺序刻意是「先连后启」而不是「先查 pid 文件」：pid 文件是上一次
// 启动留下的证据，进程可能已经不在了；而连接成功本身就是「活着且就绪」
// 的证明，比任何记录都可靠。
func EnsureDaemon() error {
	if spawnFailures.Load() >= maxSpawnFailures {
		return fmt.Errorf("%w：已连续 %d 次拉起守护进程失败，停止重试。"+
			"请用 `specrune daemon run` 前台启动一次看具体报错，"+
			"或检查 %s 下的 daemon.log",
			ErrDaemonUnavailable, spawnFailures.Load(), runtimeDirHint())
	}

	if err := probeDaemon(); err == nil {
		spawnFailures.Store(0)
		return nil
	} else if errors.Is(err, ErrTokenMismatch) {
		// 守护进程活着，只是不认这张票。杀掉它重来只会把一个健康的
		// 服务换成另一个同样不认我们、而起不来的服务。
		return fmt.Errorf("%w：%v。令牌位于 %s，删掉后重启守护进程会重新生成",
			ErrDaemonUnavailable, err, runtimeDirHint())
	} else if !isDialFailure(err) {
		// 连得上但对不上协议（或响应异常）：留下的是一个僵尸。
		// 僵尸比「没有守护进程」更糟——它会让每次调用都失败在一个
		// 无法归因的地方。杀掉它再重启。
		killStaleDaemon()
	}

	if err := spawnDaemon(); err != nil {
		spawnFailures.Add(1)
		return fmt.Errorf("%w：%v", ErrDaemonUnavailable, err)
	}

	deadline := time.Now().Add(DefaultSocketWait)
	var lastErr error
	for time.Now().Before(deadline) {
		if err := probeDaemon(); err == nil {
			spawnFailures.Store(0)
			return nil
		} else {
			lastErr = err
		}
		time.Sleep(20 * time.Millisecond)
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("等待超时")
	}
	spawnFailures.Add(1)
	if spawnFailures.Load() >= maxSpawnFailures {
		return fmt.Errorf("%w：守护进程在 %s 内未就绪（%v）。"+
			"已连续 %d 次失败，后续调用将直接降级而不重试——"+
			"详细原因见 %s/daemon.log",
			ErrDaemonUnavailable, DefaultSocketWait, lastErr,
			spawnFailures.Load(), runtimeDirHint())
	}
	return fmt.Errorf("%w：守护进程在 %s 内未就绪（%v）", ErrDaemonUnavailable, DefaultSocketWait, lastErr)
}

// runtimeDirHint 返回运行时目录；定位失败时退回一个可读的说明。
//
// 告警里必须带上真实路径：让用户自己去猜「日志在哪」是这类提示最常见的
// 失败方式——而它出现的时刻恰恰是用户最需要看日志的时刻。
func runtimeDirHint() string {
	dir, err := platform.RuntimeDir()
	if err != nil {
		return "用户缓存目录下的 SpecRune/"
	}
	return dir
}

// probeDaemon 连接并做一次 ping。
//
// ping 而不是仅仅 connect：套接字文件存在不代表有人在监听，
// 而「能 connect」也不代表对面能应答（可能卡在启动中途）。
func probeDaemon() error {
	socketPath, err := platform.SocketPath()
	if err != nil {
		return err
	}
	conn, err := platform.DialTimeout(socketPath, ClientDialTimeout)
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close() }()

	// 探测本身也要有上限：一个 accept 之后就卡住的守护进程不能让
	// 客户端在这里无限等下去。AF_UNIX 上 SetDeadline 实测精确生效，
	// 所以这个上限是真的上限，不是「大概」。
	_ = conn.SetDeadline(time.Now().Add(2 * time.Second))

	c := ipc.NewConnWithToken(conn, currentToken())
	var ping ipc.PingResult
	if err := c.Call(1, ipc.MethodDaemonPing, struct{}{}, &ping); err != nil {
		var rpcErr *ipc.Error
		if errors.As(err, &rpcErr) && rpcErr.Code == ipc.CodeUnauthorized {
			return fmt.Errorf("%w: %s", ErrTokenMismatch, rpcErr.Message)
		}
		return fmt.Errorf("守护进程无响应: %w", err)
	}
	if !ping.OK {
		return fmt.Errorf("守护进程返回异常 ping 响应")
	}
	if ping.ProtocolVersion != ipc.ProtocolVersion {
		return fmt.Errorf("协议版本不一致：守护进程 %d，客户端 %d",
			ping.ProtocolVersion, ipc.ProtocolVersion)
	}
	return nil
}

func containsAny(s string, subs ...string) bool {
	for _, sub := range subs {
		if sub != "" && strings.Contains(s, sub) {
			return true
		}
	}
	return false
}

func isDialFailure(err error) bool {
	// 连接失败（套接字不存在 / 无人监听）是「没有守护进程」；
	// 其他错误（ping 失败、协议不匹配）是「有僵尸」。
	msg := err.Error()
	switch {
	case containsAny(msg, "connect: no such file", "connect: connection refused",
		"connectex", "No connection could be made", "cannot find the file",
		"系统找不到指定的文件", "由于目标计算机积极拒绝"):
		return true
	}
	if os.IsNotExist(err) {
		return true
	}
	// 套接字文件不存在也是「没有守护进程」
	if socketPath, serr := platform.SocketPath(); serr == nil {
		if _, statErr := os.Stat(socketPath); os.IsNotExist(statErr) {
			return true
		}
	}
	return false
}

// killStaleDaemon 终止一个无响应的守护进程并清掉它的残留文件。
func killStaleDaemon() {
	pidPath, err := platform.PidPath()
	if err != nil {
		return
	}
	pid, err := platform.ReadPid(pidPath)
	if err == nil && pid > 0 && pid != os.Getpid() {
		if p, perr := os.FindProcess(pid); perr == nil {
			_ = p.Kill()
			// 给进程一点时间释放套接字
			time.Sleep(100 * time.Millisecond)
		}
	}
	if socketPath, serr := platform.SocketPath(); serr == nil {
		_ = os.Remove(socketPath)
	}
	_ = os.Remove(pidPath)
	if lockPath, lerr := platform.LockPath(); lerr == nil {
		_ = os.Remove(lockPath)
	}
}

var spawnMu sync.Mutex

// spawnDaemon 以脱离父进程的方式启动守护进程。
//
// 三个必须做对的地方：
//
//  1. **不继承 stdio**：守护进程的日志写在运行时目录里。继承父进程的
//     管道会让父进程退出后守护进程的写入落到一个已经关闭的管道上，
//     在 Windows 上直接表现为守护进程崩溃。
//  2. **脱离控制台**：否则关闭启动它的终端会把守护进程一起带走，
//     「惰性启动」就退化成了「跟着终端一起死」。
//  3. **加锁**：并发调用时只启一个。没有这把锁时，两个同时到达的调用
//     会各起一个进程，其中一个 bind 失败退出——而用户看到的是随机失败。
func spawnDaemon() error {
	// 测试态绝不拉起。SPECRUNE_NO_DAEMON_SPAWN=1 由各测试包的 TestMain
	// 设置（internal/cli、internal/daemon；维护契约见那份 TestMain 注释）。
	// go test 下 os.Executable() 是测试二进制，它没有 "daemon run" 的分发
	// 入口——生成的测试 main 把参数当位置参数忽略、直接再跑一遍完整测试
	// 套件，套件里的惰性启动又拉起下一generation：2026-09-25 这条递归链
	// 曾两分钟倍增出上百进程拖垮开发机（详见
	// .agents/notes/implemented/testing/2026-09-25-no-daemon-spawn-under-go-test.md）。
	// 所有带本地实现的命令都有 call() 的本地兑底，测试不需要真守护进程；
	// 用环境变量而不是 testing.Testing() 是有意的裁决：生产文件不 import
	// testing（代价与维护契约见同一篇笔记）。
	if os.Getenv("SPECRUNE_NO_DAEMON_SPAWN") == "1" {
		return errors.New("测试态禁止拉起守护进程（SPECRUNE_NO_DAEMON_SPAWN）：测试二进制会递归执行测试套件")
	}

	spawnMu.Lock()
	defer spawnMu.Unlock()

	// 拿锁之后再看一眼：可能在我们等待期间已经有人把它拉起来了。
	if err := probeDaemon(); err == nil {
		return nil
	}

	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("定位自身可执行文件失败: %w", err)
	}

	cmd := exec.Command(exe, "daemon", "run")
	cmd.Stdin = nil
	cmd.Stdout = nil
	cmd.Stderr = nil
	cmd.Dir = filepath.Dir(exe)

	devNull, nerr := os.OpenFile(os.DevNull, os.O_RDWR, 0)
	if nerr == nil {
		cmd.Stdin, cmd.Stdout, cmd.Stderr = devNull, devNull, devNull
		defer func() { _ = devNull.Close() }()
	}

	applyDetachAttrs(cmd)

	if err := cmd.Start(); err != nil {
		return fmt.Errorf("启动守护进程失败: %w", err)
	}
	// 不 Wait：守护进程要活过这个客户端。释放句柄，避免子进程变成僵尸。
	_ = cmd.Process.Release()
	return nil
}

// ClientWithDaemon 保证守护进程可用并返回一个已连接的客户端。
//
// 失败时返回的错误会包裹 ErrDaemonUnavailable，调用方据此降级为
// 进程内直调——**注入降级但 Agent 不阻塞**是本项目的硬约束：
// 一个不可用的守护进程不该让用户的 Agent 停在原地等它。
func ClientWithDaemon() (*Client, error) {
	if err := EnsureDaemon(); err != nil {
		return nil, err
	}
	c, err := Connect()
	if err != nil {
		return nil, fmt.Errorf("%w：%v", ErrDaemonUnavailable, err)
	}
	return c, nil
}

// CallWithFallback 调用一个方法；守护进程不可用时用 fallback 兜底。
func CallWithFallback(method string, params, out any, fallback func() error) error {
	client, err := ClientWithDaemon()
	if err != nil {
		if fallback != nil {
			return fallback()
		}
		return err
	}
	defer func() { _ = client.Close() }()

	if err := client.Call(method, params, out); err != nil {
		// 单次调用失败也走兜底：可能是守护进程在调用中途被杀，
		// 而此时再重试一次惰性启动没有意义——兜底路径本来就是可用的。
		if fallback != nil {
			return fallback()
		}
		return err
	}
	return nil
}

// EncodeParams 把参数编码成 json.RawMessage，供手写调用使用。
func EncodeParams(v any) (json.RawMessage, error) {
	return json.Marshal(v)
}
