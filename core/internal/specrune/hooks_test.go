package specrune

import (
	"os"
	"runtime"
	"sync"
	"testing"

	"specrune/internal/config"
)

// TestPrepareHookCmdIsolatesBeforeStart 钉住「隔离在 Start 之前」。
//
// SysProcAttr 只在 cmd.Start() 时被读取——Start 之后再设置等于从未生效。
// helper 返回时进程尚未启动（Process == nil），隔离必须已经就位；平台标志
// 本身由 hookproc_unix_test.go / hookproc_windows_test.go 断言。
func TestPrepareHookCmdIsolatesBeforeStart(t *testing.T) {
	cmd := config.PrepareHookCmd("exit 0", t.TempDir(), os.Environ())
	if cmd.Process != nil {
		t.Fatal("prepareHookCmd 不得在 Start 前持有进程句柄")
	}
	if cmd.SysProcAttr == nil {
		t.Fatal("隔离必须在 Start 前设置：SysProcAttr 仍为 nil")
	}
}

// TestSyncBufferConcurrentWriteRead 钉住输出缓冲的并发安全。
//
// 超时宽限到期后 runHookCommand 会直接读缓冲，而 os/exec 的复制协程可能
// 仍在写（孙进程握着继承来的管道）。裸 strings.Builder 在这种写读并发下
// 是数据竞争（-race 直接报）。互斥缓冲必须做到：不 panic、内容完整——
// 每次写入要么整块在、要么整块不在，不会撕裂或丢失。
func TestSyncBufferConcurrentWriteRead(t *testing.T) {
	var buf config.SyncBuffer
	const chunk = "0123456789abcdef"
	const writes = 1000

	done := make(chan struct{})
	var wg sync.WaitGroup
	wg.Go(func() {
		defer close(done)
		for range writes {
			if _, err := buf.Write([]byte(chunk)); err != nil {
				t.Errorf("写入失败: %v", err)
				return
			}
			// 每写一块让出 P：writer 的紧循环会把 reader 饿在互斥上
			//（Windows 实测），而「读写真的并发」正是本用例的前提。
			runtime.Gosched()
		}
	})

	// 并发阶段只做廉价断言（长度对齐）；逐块全量校验放到 writer 结束后：
	// 缓冲在并发期持续增长，每轮全量扫描会退化成二次方工作量（实测挂死）。
	// 是否观察到中间状态不构成判定依据：调度器可以在 writer 的紧循环里
	// 一直不切换，Gosched 只把 G 放回本地队列、立刻被捡回（Linux CI 实测）。
	// 「读写真的并发」是调度运气，不是被测对象的行为，只能记日志。
	sawPartial := false
	for {
		got := buf.String()
		if len(got)%len(chunk) != 0 {
			t.Fatalf("并发读取到半个块（写入撕裂）: %d 字节", len(got))
		}
		if len(got) > 0 && len(got) < writes*len(chunk) {
			sawPartial = true
		}
		select {
		case <-done:
			wg.Wait()
			final := buf.String()
			if len(final) != writes*len(chunk) {
				t.Fatalf("写入必须完整落地：期望 %d 字节，实际 %d", writes*len(chunk), len(final))
			}
			for i := 0; i < len(final); i += len(chunk) {
				if final[i:i+len(chunk)] != chunk {
					t.Fatalf("第 %d 块内容被撕裂: %q", i/len(chunk), final[i:i+len(chunk)])
				}
			}
			if !sawPartial {
				t.Log("本轮未观察到中间状态：writer 未被抢占，并发路径没被执行")
			}
			return
		default:
		}
	}
}
