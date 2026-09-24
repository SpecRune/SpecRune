package daemon

import (
	"context"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"specrune/internal/ipc"
)

// fakeNotifyServer 模拟「推一条通知然后把连接掐断」的守护进程端。
//
// 掐断模拟的是守护进程重启：它在订阅方的生命周期里会真的发生（升级、
// 崩溃自愈），而重连代码恰恰是那种写了却常年跑不到、等到真跑时才发现
// 早写坏了的东西。
func fakeNotifyServer(t *testing.T, seq int32) *ipc.Conn {
	t.Helper()
	local, remote := net.Pipe()
	srv := ipc.NewConn(remote)
	go func() {
		defer func() { _ = srv.Close() }()
		_ = srv.Notify(ipc.NotifyStateChanged, map[string]any{"seq": seq})
		time.Sleep(50 * time.Millisecond)
		_ = srv.Close()
	}()
	return ipc.NewConn(local)
}

func TestWatchNotificationsReconnects(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var dialed int32
	dial := func() (*ipc.Conn, error) {
		return fakeNotifyServer(t, atomic.AddInt32(&dialed, 1)), nil
	}

	var mu sync.Mutex
	var got []NotifyEvent
	done := make(chan error, 1)
	go func() {
		done <- watchNotifications(ctx, dial, nil, func(ev NotifyEvent) {
			mu.Lock()
			got = append(got, ev)
			mu.Unlock()
		})
	}()

	// 重连间隔是 1s，给到 10s 富余——这条用例的价值在于覆盖重连路径，
	// 而不是压测它的速度。
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		mu.Lock()
		n := len(got)
		mu.Unlock()
		if n >= 2 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}

	cancel()
	select {
	case err := <-done:
		if err != context.Canceled {
			t.Fatalf("取消后应当返回 context.Canceled，实际 %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatalf("ctx 取消后订阅循环没有退出")
	}

	mu.Lock()
	defer mu.Unlock()
	if len(got) < 2 {
		t.Fatalf("断开后应当自动重连并继续收通知，实际只收到 %d 条", len(got))
	}
	if atomic.LoadInt32(&dialed) < 2 {
		t.Fatalf("应当至少重连一次，实际 dial 次数 %d", dialed)
	}
	for i, ev := range got {
		if ev.Method != ipc.NotifyStateChanged {
			t.Fatalf("第 %d 条 method 应为 %s，实际 %s", i+1, ipc.NotifyStateChanged, ev.Method)
		}
		if len(ev.Params) == 0 {
			t.Fatalf("第 %d 条通知的 params 为空", i+1)
		}
	}
}

func TestWatchNotificationsReturnsOnCancelledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	// 已经取消的 ctx：一次连接都不该建，立刻返回。
	err := watchNotifications(ctx, func() (*ipc.Conn, error) {
		t.Fatal("ctx 已取消，不应再发起连接")
		return nil, nil
	}, nil, func(NotifyEvent) {})
	if err != context.Canceled {
		t.Fatalf("应当返回 context.Canceled，实际 %v", err)
	}
}
