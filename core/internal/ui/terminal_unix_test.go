//go:build unix

package ui

import (
	"errors"
	"os"
	"testing"
	"time"
)

// 终端判定不得动 poller 的状态：经 f.Fd() 取描述符会让同一个 *os.File 之后的 SetDeadline
// 失效（os.File.Fd 的文档契约），而 hook-serve 的超时正压在 stdio 的 deadline 上
// （req:core/error-handling#degradation-contract）。
//
// 只在 unix 编译：Windows 的 os.Pipe 不支持 deadline（SetReadDeadline 返回
// os.ErrNoDeadline），这个场景在那边表达不出来，按 req:guides/testing-guidelines#skip-discipline
// 不造一个永远绿的前提。这里对「换回 f.Fd()」的变异敏感（2026-12-10 Linux 实测：换回去后
// Read 不按期返回）。
func TestIsTerminalKeepsDeadlineWorking(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Close(); _ = w.Close() })

	if isTerminalFile(r) {
		t.Fatal("管道不是终端")
	}
	// 用未到期的 deadline：hook-serve 的写超时就是未来时刻，已过期的 deadline 走不到 poller。
	if err := r.SetReadDeadline(time.Now().Add(200 * time.Millisecond)); err != nil {
		t.Fatalf("管道应支持读 deadline: %v", err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := r.Read(make([]byte, 1))
		done <- err
	}()
	select {
	case err := <-done:
		if !errors.Is(err, os.ErrDeadlineExceeded) {
			t.Fatalf("判定之后读 deadline 应生效，实际 Read 返回 %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("判定之后读 deadline 失效：Read 没有按期返回（isTerminalFile 动了 poller 的状态）")
	}
}
