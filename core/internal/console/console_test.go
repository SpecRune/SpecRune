package console

import (
	"encoding/json"
	"testing"
	"time"

	"specrune/internal/daemon"
	"specrune/internal/ipc"
)

// TestDaemonEventFanout 验证「守护进程通知 → SSE 事件」这一段翻译。
//
// 这是整条实时链路上最容易写错的一环：它是纯内存的一段判断，既不能靠
// 手点浏览器也不能靠 curl 稳定覆盖，而写错了的表现是「看板不刷新」——
// 一个会被归因为网络、浏览器或者运气的问题。
func TestDaemonEventFanout(t *testing.T) {
	srv, err := New(Options{})
	if err != nil {
		t.Fatalf("构造控制台失败: %v", err)
	}
	ch := make(chan sseEvent, 16)
	srv.mu.Lock()
	srv.clients[ch] = struct{}{}
	srv.mu.Unlock()

	srv.onDaemonEvent(daemon.NotifyEvent{
		Method: ipc.NotifyStateChanged,
		Params: json.RawMessage(`{"kind":"task","detail":"t1"}`),
	})
	srv.onDaemonEvent(daemon.NotifyEvent{
		Method: ipc.NotifySubagentEvent,
		Params: json.RawMessage(`{"id":"a1","percent":40}`),
	})

	expect := func(wantEvent, wantData string) {
		t.Helper()
		select {
		case ev := <-ch:
			if ev.event != wantEvent {
				t.Fatalf("事件名应为 %s，实际 %s", wantEvent, ev.event)
			}
			if ev.data != wantData {
				t.Fatalf("数据应为 %s，实际 %s", wantData, ev.data)
			}
		case <-time.After(time.Second):
			t.Fatalf("没有收到期望的 %s 事件", wantEvent)
		}
	}
	// state.changed 走 changed，参数原样透传（前端据此判断要不要细化渲染）。
	expect("changed", `{"kind":"task","detail":"t1"}`)
	// subagent.event 单独一个事件名：它是流式进度，压平成 changed 就把
	// 「哪个子代理、跑到百分之几」这些信息全丢了。
	expect("subagent", `{"id":"a1","percent":40}`)
}

// TestPublishDoesNotBlockOnStuckClient 锁住一条取舍：慢客户端被丢弃，
// 而不是反过来拖住广播者。
func TestPublishDoesNotBlockOnStuckClient(t *testing.T) {
	srv, err := New(Options{})
	if err != nil {
		t.Fatalf("构造控制台失败: %v", err)
	}
	// 容量 1 且没人读：塞满之后每一次 publish 都只能走丢弃分支。
	stuck := make(chan sseEvent, 1)
	srv.mu.Lock()
	srv.clients[stuck] = struct{}{}
	srv.mu.Unlock()

	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := 0; i < 50; i++ {
			srv.publish(sseEvent{event: "changed", data: "{}"})
		}
	}()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatalf("publish 被一个不读的客户端堵住了")
	}
}

// TestPublishFillsEmptyData 保证 SSE 的 data 段永远非空：空的 data 会让
// 浏览器端抛非法事件并静默忽略整条消息。
func TestPublishFillsEmptyData(t *testing.T) {
	srv, err := New(Options{})
	if err != nil {
		t.Fatalf("构造控制台失败: %v", err)
	}
	ch := make(chan sseEvent, 4)
	srv.mu.Lock()
	srv.clients[ch] = struct{}{}
	srv.mu.Unlock()

	srv.publish(sseEvent{event: "changed"})
	select {
	case ev := <-ch:
		if ev.data == "" {
			t.Fatalf("空 data 应被补成占位对象")
		}
	case <-time.After(time.Second):
		t.Fatalf("没有收到事件")
	}
}
