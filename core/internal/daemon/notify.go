package daemon

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"specrune/internal/ipc"
	"specrune/internal/platform"
)

// NotifyEvent 是守护进程主动推送的一条通知。
//
// Params 保留原始 JSON：订阅方只负责把它转发出去，不去解释字段含义。
// 这样协议演进时加了新字段，订阅方不需要跟着改。
type NotifyEvent struct {
	Method string
	Params json.RawMessage
}

// notifyRetryDelay 是通知连接断开后的重连等待。
//
// 不立刻重试：守护进程重启时套接字要几百毫秒才就绪，立刻重试会在最密集
// 的窗口里打出一串必然失败的连接。1s 对「几百毫秒级」的实时性承诺影响
// 有限，因为这段时间里订阅方还有自己的兜底 tick 顶着。
const notifyRetryDelay = 1 * time.Second

// notifyLogEvery 是断开日志的最小间隔。
//
// 守护进程长时间不可用时重连会每秒试一次，逐次打日志等于把日志刷爆——
// 而「还没连上」这件事说一遍就够了，说五十遍不增加任何信息。
const notifyLogEvery = 30 * time.Second

// WaitForDaemon 等待守护进程就绪，最多等 max。
//
// 为什么需要它：控制台经常与守护进程在同一个进程里启动（`daemon run`
// 默认内嵌看板），而控制台的 HTTP 端口比守护进程的套接字先就绪。少了这个
// 等待，每次启动都会在日志里留一条「连接失败，正在重连」——那是一条假
// 警报：没有出错，只是还没轮到。
func WaitForDaemon(max time.Duration) error {
	deadline := time.Now().Add(max)
	var lastErr error
	for {
		if lastErr = probeDaemon(); lastErr == nil {
			return nil
		}
		if time.Now().After(deadline) {
			return lastErr
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// WatchNotifications 订阅守护进程的通知，阻塞到 ctx 取消才返回。
//
// 为什么订阅方需要这条连接：真实状态写在磁盘上，而改磁盘的是别的进程
// （CLI、编辑器扩展、子代理）。没有推送就只能定时轮询，轮询要么慢（用户
// 觉得卡）要么频繁（每个观察者都在重复打磁盘）。
//
// 连接断开会自动重连：守护进程在订阅方的生命周期里可能重启（升级、崩溃
// 自愈），订阅方不该因此需要重启。
//
// 刻意不在订阅前 ping：这条连接只用来收。「收不到」本身就是一种可容忍的
// 状态，而 ping 要额外处理「ping 卡住」的超时分支——多一处能卡住的地方，
// 却不带来额外信息。
func WatchNotifications(ctx context.Context, logf func(string, ...any), onEvent func(ev NotifyEvent)) error {
	return watchNotifications(ctx, dialNotifyConn, logf, onEvent)
}

func dialNotifyConn() (*ipc.Conn, error) {
	socketPath, err := platform.SocketPath()
	if err != nil {
		return nil, err
	}
	raw, err := platform.DialTimeout(socketPath, ClientDialTimeout)
	if err != nil {
		return nil, fmt.Errorf("连接守护进程失败 %s: %w", socketPath, err)
	}
	return ipc.NewConn(raw), nil
}

// watchNotifications 是带重连的订阅循环。
//
// dial 做成参数是留给测试的注入点：重连正是「写了却常年跑不到」的那类
// 代码，能用内存连接驱动它比留它在生产里第一次真正被触发要好。
func watchNotifications(
	ctx context.Context,
	dial func() (*ipc.Conn, error),
	logf func(string, ...any),
	onEvent func(ev NotifyEvent),
) error {
	loggedAt := time.Time{}
	logged := func(format string, args ...any) {
		if logf == nil || time.Since(loggedAt) < notifyLogEvery {
			return
		}
		loggedAt = time.Now()
		logf(format, args...)
	}
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		err := watchOnce(ctx, dial, onEvent)
		if cerr := ctx.Err(); cerr != nil {
			return cerr
		}
		logged("守护进程通知连接断开（%v），%.0fs 后重连", err, notifyRetryDelay.Seconds())
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(notifyRetryDelay):
		}
	}
}

func watchOnce(ctx context.Context, dial func() (*ipc.Conn, error), onEvent func(ev NotifyEvent)) error {
	conn, err := dial()
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close() }()
	return conn.ReadNotifications(ctx, func(n *ipc.Notification) {
		onEvent(NotifyEvent{Method: n.Method, Params: n.Params})
	})
}
