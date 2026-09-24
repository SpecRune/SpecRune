package ipc

import (
	"context"
	"net"
	"testing"
	"time"
)

// pipeConns 造一对内存连接，两端各包装成一个 Conn。
//
// 用 net.Pipe 而不是真套接字：要验证的是协议层的读写行为，而真套接字
// 会把「环境不许用 AF_UNIX」这类无关问题也拖进来。
func pipeConns() (client, server *Conn) {
	a, b := net.Pipe()
	return NewConn(a), NewConn(b)
}

func TestReadNotification(t *testing.T) {
	cli, srv := pipeConns()
	defer func() { _ = cli.Close(); _ = srv.Close() }()

	go func() {
		_ = srv.Notify(NotifyStateChanged, map[string]any{"kind": "task", "detail": "t1"})
		_ = srv.Notify(NotifySubagentEvent, map[string]any{"id": "a1", "percent": 40})
	}()

	n1, err := cli.ReadNotification()
	if err != nil {
		t.Fatalf("读取第一条通知失败: %v", err)
	}
	if n1.Method != NotifyStateChanged {
		t.Fatalf("method 应为 %s，实际 %s", NotifyStateChanged, n1.Method)
	}
	if string(n1.Params) == "" || n1.Params[0] != '{' {
		t.Fatalf("params 应保留原始 JSON 对象，实际 %q", string(n1.Params))
	}

	n2, err := cli.ReadNotification()
	if err != nil {
		t.Fatalf("读取第二条通知失败: %v", err)
	}
	if n2.Method != NotifySubagentEvent {
		t.Fatalf("第二条 method 应为 %s，实际 %s", NotifySubagentEvent, n2.Method)
	}
}

// TestCallEatsNotifications 锁住一条容易被改回去的行为：Call 会丢弃推到
// 它面前的通知。
//
// 这不是缺陷文档，而是「为什么要单独一条订阅连接」的证据。如果哪天有人
// 把 Call 改成不再跳过通知、并想着顺手删掉 notify.go 里的专用连接，
// 这个测试会先失败。
func TestCallEatsNotifications(t *testing.T) {
	cli, srv := pipeConns()
	defer func() { _ = cli.Close(); _ = srv.Close() }()

	go func() {
		req, err := srv.ReadRequest()
		if err != nil {
			return
		}
		// 请求已经到手，先把通知插在响应前面——这正是真实时序里
		// 「状态在你调用的同时被别的进程改了」的样子。
		_ = srv.Notify(NotifyStateChanged, map[string]any{"kind": "snapshot"})
		_ = srv.Send(&Response{JSONRPC: "2.0", ID: req.ID, Result: map[string]any{"ok": true}})
	}()

	var out struct {
		OK bool `json:"ok"`
	}
	if err := cli.Call(1, MethodDaemonPing, struct{}{}, &out); err != nil {
		t.Fatalf("Call 失败: %v", err)
	}
	if !out.OK {
		t.Fatalf("Call 应当拿到自己的响应")
	}

	// 那条通知已经不在流里了：再读只会超时。它既没被交付也没被缓冲。
	// net.Pipe 的具体类型是未导出的，所以用匿名接口拿它的 SetReadDeadline。
	if d, ok := cli.raw.(interface{ SetReadDeadline(time.Time) error }); !ok {
		t.Fatalf("测试依赖带读超时的连接")
	} else {
		_ = d.SetReadDeadline(time.Now().Add(200 * time.Millisecond))
	}
	if _, err := cli.ReadNotification(); err == nil {
		t.Fatalf("通知应当在 Call 期间被丢弃，但这里读到了内容")
	}
}

func TestReadNotificationsStopsOnContextCancel(t *testing.T) {
	cli, srv := pipeConns()
	defer func() { _ = cli.Close(); _ = srv.Close() }()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	got := make(chan string, 8)
	done := make(chan error, 1)
	go func() {
		done <- cli.ReadNotifications(ctx, func(n *Notification) {
			got <- n.Method
		})
	}()

	go func() { _ = srv.Notify(NotifyStateChanged, map[string]any{"kind": "repo"}) }()

	select {
	case m := <-got:
		if m != NotifyStateChanged {
			t.Fatalf("收到意外的 method: %s", m)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("通知没有被交付给回调")
	}

	cancel()
	select {
	case err := <-done:
		if err != context.Canceled {
			t.Fatalf("取消后应当返回 context.Canceled，实际 %v", err)
		}
	case <-time.After(3 * time.Second):
		// 这个断言的价值就在于：读必须有期限。裸读到一半的连接会让
		// 调用方的 Shutdown「看起来成功」而 goroutine 永远不退出。
		t.Fatalf("ctx 取消后 ReadNotifications 没有返回")
	}
}
