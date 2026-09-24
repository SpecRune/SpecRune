// Package daemon 实现 SpecRune 的后台守护进程。
//
// 为什么是守护进程而不是每次调用的短进程：本项目要在同一台机器上同时
// 服务多个仓库、要维护跨会话的活跃任务视图、要被控制台实时观察。
// 一次性进程每次都要重新扫描规范树与任务目录，而这三件事都需要常驻状态。
//
// 生命周期模型：
//
//	惰性启动  客户端首次调用时由客户端自己把守护进程拉起来，无需用户手动启动
//	全局单例  跨仓库唯一实例，用锁文件保证；反复调用只会得到一个实例
//	崩溃自愈  守护进程被杀后，下一次请求会把它重新拉起来
//	优雅降级  守护进程起不来时，客户端降级为进程内直调，Agent 不阻塞
package daemon

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"path/filepath"
	"sync"
	"time"

	"specrune/internal/ipc"
	"specrune/internal/platform"
	"specrune/internal/trellis"
)

// DefaultSocketWait 是客户端等待守护进程套接字就绪的上限。
//
// 这个值决定「守护进程起不来」时用户要等多久。留得太长会让首次调用
// 显得卡住；太短会让冷启动（磁盘忙、杀软扫描）被误判为失败。
const DefaultSocketWait = 5 * time.Second

// ClientDialTimeout 是客户端连接尝试的超时。
//
// 200ms 是实测出来的：连接一个正在监听的 AF_UNIX 套接字在 Windows 11 上
// 是亚毫秒级，因此 200ms 已经宽裕到不会误杀正常连接，又短到「守护进程
// 卡死」不会拖慢任何一次调用。
const ClientDialTimeout = 200 * time.Millisecond

// Server 是守护进程实例。
type Server struct {
	Version string

	socketPath string
	logger     *log.Logger
	logFile    *os.File

	ln     net.Listener
	lock   *platform.Lock
	token  string
	repos  *RepoRegistry
	watch  *Watcher
	agents *SubagentManager

	mu         sync.Mutex
	startedAt  time.Time
	conns      map[*ipc.Conn]struct{}
	consoleURL string

	shutdownOnce sync.Once
	shutdown     chan struct{}
	done         chan struct{}
}

// New 构造一个尚未监听的守护进程。
func New(version string) (*Server, error) {
	runtimeDir, err := platform.EnsureRuntimeDir()
	if err != nil {
		return nil, err
	}
	logPath := filepath.Join(runtimeDir, "daemon.log")
	lf, err := os.OpenFile(logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, fmt.Errorf("打开守护进程日志失败 %s: %w", logPath, err)
	}

	s := &Server{
		Version:  version,
		logger:   log.New(io.MultiWriter(lf), "", log.LstdFlags|log.Lmicroseconds),
		logFile:  lf,
		conns:    map[*ipc.Conn]struct{}{},
		shutdown: make(chan struct{}),
		done:     make(chan struct{}),
	}
	registryPath, err := platform.RepoRegistryPath()
	if err != nil {
		_ = lf.Close()
		return nil, err
	}
	s.repos = NewRepoRegistry(registryPath, s.logger)
	s.agents = NewSubagentManager(s.logger)
	return s, nil
}

// Logf 写一条守护进程日志。
func (s *Server) Logf(format string, args ...any) {
	if s.logger != nil {
		s.logger.Printf(format, args...)
	}
}

// StartedAt 返回启动时间。
func (s *Server) StartedAt() time.Time {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.startedAt
}

// SocketPath 返回当前套接字路径。
func (s *Server) SocketPath() string { return s.socketPath }

// SetConsoleURL 记录控制台地址，供 daemon.status 与看板链接使用。
func (s *Server) SetConsoleURL(u string) {
	s.mu.Lock()
	s.consoleURL = u
	s.mu.Unlock()
}

func (s *Server) consoleAddress() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.consoleURL
}

// Serve 以阻塞方式运行守护进程，直到 Shutdown 被调用。
//
// 单例保证的顺序很重要：**先拿锁，再动套接字**。反过来会出现两个进程
// 同时看到「套接字没人监听」、同时删、同时 bind，其中一个拿到
// `address already in use`，而用户看到的是随机失败。
func (s *Server) Serve() error {
	if err := platform.AFUnixSupported(); err != nil {
		return err
	}

	socketPath, err := platform.SocketPath()
	if err != nil {
		return err
	}
	s.socketPath = socketPath

	lockPath, err := platform.LockPath()
	if err != nil {
		return err
	}
	lock, err := platform.AcquireLockWithStaleRecovery(lockPath, 0)
	if err != nil {
		return err
	}
	if lock == nil {
		return ErrAlreadyRunning
	}
	s.lock = lock
	defer s.lock.Release()

	// 走到这里说明我们持有单例锁，于是「套接字文件还在」只可能是上一次
	// 崩溃的残留（Unix 不会在进程退出时删除 socket 文件）。删掉再 bind。
	//
	// 这里有一个刻意的取舍：不检查残留套接字上是否还有活进程。理由是
	// 持锁本身就是活进程的证明——真正的活守护进程会一直握着锁文件，
	// 我们根本走不到这一行。
	_ = os.Remove(socketPath)

	ln, err := platform.Listen(socketPath)
	if err != nil {
		return err
	}
	s.ln = ln

	pidPath, err := platform.PidPath()
	if err == nil {
		_ = platform.WritePid(pidPath)
	}
	var tokenErr error
	tokenPath, terr := platform.TokenPath()
	if terr == nil {
		var tok string
		if tok, tokenErr = platform.EnsureToken(tokenPath); tokenErr == nil {
			s.token = tok
		}
	} else {
		tokenErr = terr
	}
	if s.token == "" {
		// 降级为无鉴权是规格 §3.4 明确允许的最后手段（一个把自己锁死的
		// 守护进程比少一道校验更糟），但绝不能静默：daemon.status 的
		// tokenEnforced=false、CLI 与看板都据此提示。这里补上启动日志这一路。
		hint := "运行时目录下的令牌文件"
		if terr == nil {
			hint = tokenPath
		}
		s.Logf("警告: 访问令牌不可用（%v），本实例以无令牌校验模式运行。"+
			"同机防护依赖目录 ACL / 对端 UID 校验；请检查 %s 的权限后重启守护进程。",
			tokenErr, hint)
	}

	s.mu.Lock()
	s.startedAt = time.Now()
	s.mu.Unlock()

	s.Logf("守护进程已启动 pid=%d socket=%s", os.Getpid(), socketPath)

	// 文件监听与子代理回收在后台跑，失败不影响主循环：
	// 监听只是加速通知，真实状态始终从磁盘读。
	s.watch = NewWatcher(s.logger, s.broadcastStateChanged)
	go s.watch.Run(s.shutdown)
	go s.agents.Reap(s.shutdown)

	go func() {
		<-s.shutdown
		_ = ln.Close()
	}()

	defer close(s.done)

	for {
		conn, err := ln.Accept()
		if err != nil {
			select {
			case <-s.shutdown:
				s.Logf("守护进程正在关闭")
				return nil
			default:
			}
			if ne, ok := err.(net.Error); ok && ne.Timeout() {
				continue
			}
			s.Logf("accept 失败: %v", err)
			return err
		}
		go s.serveConn(conn)
	}
}

// ErrAlreadyRunning 表示已经有一个守护进程在跑。
var ErrAlreadyRunning = fmt.Errorf("已有一个 SpecRune 守护进程在运行")

func (s *Server) serveConn(raw net.Conn) {
	// 身份校验：Unix 上比对 UID；Windows 上没有对应能力，由「用户目录
	// ACL + 访问令牌」覆盖。身份确实不符才断开——取不出身份（平台不支持）
	// 不算不符，那种情况下继续由令牌把关，而不是把守护进程变成不可用。
	if ok, unsupported := platform.VerifyPeerOwner(raw); !ok && !unsupported {
		s.Logf("拒绝来自其他用户的连接: %s", raw.RemoteAddr())
		_ = raw.Close()
		return
	}

	conn := ipc.NewConn(raw)
	s.mu.Lock()
	s.conns[conn] = struct{}{}
	s.mu.Unlock()

	defer func() {
		s.mu.Lock()
		delete(s.conns, conn)
		s.mu.Unlock()
		_ = conn.Close()
	}()

	h := &handler{server: s, conn: conn}
	if err := ipc.ServeConnWithAuth(conn, h, s.authorize()); err != nil {
		select {
		case <-conn.Done():
		default:
			// 令牌不对是安全事件，必须留痕：它能解释「为什么某个客户端
			// 今天突然全都调不通」，否则用户只会看到一片RPC错误。
			if errors.Is(err, ipc.ErrUnauthorized) {
				s.Logf("拒绝未授权连接: %v", err)
			} else {
				s.Logf("连接结束: %v", err)
			}
		}
	}
}

// authorize 返回本守护进程的鉴权函数。
//
// 令牌是空的唯一情况是令牌文件读不出来（首次启动写失败）。此时不校验：
// 一个把自己锁死、任何客户端都连不上的守护进程，比少一道校验更糟。
func (s *Server) authorize() ipc.AuthFunc {
	expected := s.Token()
	if expected == "" {
		return nil
	}
	return func(req *ipc.Request) *ipc.Error {
		if subtle.ConstantTimeCompare([]byte(req.Token), []byte(expected)) != 1 {
			return ipc.NewError(ipc.CodeUnauthorized, "访问令牌无效")
		}
		return nil
	}
}

// broadcastStateChanged 向所有连接推送一条状态变更通知。
func (s *Server) broadcastStateChanged(ev ipc.StateChangedEvent) {
	s.mu.Lock()
	conns := make([]*ipc.Conn, 0, len(s.conns))
	for c := range s.conns {
		conns = append(conns, c)
	}
	s.mu.Unlock()

	for _, c := range conns {
		_ = c.Notify(ipc.NotifyStateChanged, ev)
	}
}

// broadcastSubagentEvent 向所有连接推送一条子代理事件。
func (s *Server) broadcastSubagentEvent(ev ipc.SubagentEvent) {
	s.mu.Lock()
	conns := make([]*ipc.Conn, 0, len(s.conns))
	for c := range s.conns {
		conns = append(conns, c)
	}
	s.mu.Unlock()

	for _, c := range conns {
		_ = c.Notify(ipc.NotifySubagentEvent, ev)
	}
}

// contextBackground 是子代理派发的根上下文。
//
// 刻意不用请求连接的生命周期：客户端（编辑器扩展）可能是短命的，
// 而一次 implement 子代理要跑几分钟。挂到连接上会在扩展一重启时
// 把所有运行中的子代理一起杀掉。
func contextBackground() context.Context { return context.Background() }

// Shutdown 停止守护进程。
func (s *Server) Shutdown() {
	s.shutdownOnce.Do(func() {
		close(s.shutdown)
		if s.ln != nil {
			_ = s.ln.Close()
		}
		if s.socketPath != "" {
			_ = os.Remove(s.socketPath)
		}
		if s.lock != nil {
			s.lock.Release()
		}
		if s.logFile != nil {
			_ = s.logFile.Close()
		}
	})
}

// Wait 阻塞直到守护进程完全退出。
func (s *Server) Wait() { <-s.done }

// Token 返回访问令牌（握手校验用）。
func (s *Server) Token() string { return s.token }

// Uptime 返回已运行时长。
func (s *Server) Uptime() time.Duration {
	started := s.StartedAt()
	if started.IsZero() {
		return 0
	}
	return time.Since(started)
}

// ensureTrellisRepo 校验仓库并返回配置，是所有仓库级方法的统一入口。
func ensureTrellisRepo(repoRoot string) (*trellis.Config, error) {
	if repoRoot == "" {
		return nil, fmt.Errorf("缺少 repoRoot 参数")
	}
	info, err := os.Stat(trellis.WorkflowDir(repoRoot))
	if err != nil || !info.IsDir() {
		return nil, fmt.Errorf("这不是一个 Trellis 项目：%s 不存在", trellis.WorkflowDir(repoRoot))
	}
	return trellis.LoadConfig(repoRoot)
}
