package cli

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"specrune/internal/trellis"
)

// dispatch_test.go 锁住需求规格 §50 的命令面：slug 与无任务是用法错
// （退出码 2，用法分支先于环境分支），成功路径 stdout 恒为底单路径一行。

func newDispatchApp(t *testing.T, root string) *App {
	t.Helper()
	return &App{
		Version: "test", Stdout: &bytes.Buffer{}, Stderr: &bytes.Buffer{},
		Stdin: strings.NewReader(""), Cwd: root,
	}
}

func TestDispatchUsageErrors(t *testing.T) {
	// slug 非法在 requireRepo 之前：Cwd 无 .trellis 也不该报环境错。
	// 直调 cmdDispatch 传的是去掉命令名的 rest。
	for name, args := range map[string][]string{
		"裸调用":   {},
		"含路径分隔": {"a/b"},
		"穿越":    {".."},
	} {
		t.Run(name, func(t *testing.T) {
			app := newDispatchApp(t, t.TempDir())
			err := app.cmdDispatch(args)
			if _, ok := errors.AsType[*UsageError](err); !ok {
				t.Fatalf("应返回 UsageError，实际 %v", err)
			}
		})
	}

	// 有仓库、无活跃任务：用法错（§50.1——底单要对账，无任务无从对账）。
	t.Run("无活跃任务", func(t *testing.T) {
		root, _ := initProject(t)
		app := newDispatchApp(t, root)
		err := app.cmdDispatch([]string{"dispatch", "x"})
		var ue *UsageError
		if !errors.As(err, &ue) || !strings.Contains(ue.Msg, "活跃任务") {
			t.Fatalf("应报无活跃任务的用法错，实际 %v", err)
		}
	})
}

func TestDispatchWritesRecord(t *testing.T) {
	root, _ := initProject(t)
	app := newDispatchApp(t, root)
	spec := filepath.Join(root, ".trellis", "spec", "backend", "g1.md")
	if err := os.MkdirAll(filepath.Dir(spec), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(spec, []byte("# 规范\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// 显式 --task：不必依赖会话指针。任务目录带日期前缀（jsonTask 同款构造）。
	if err := app.cmdTask([]string{"create", "调查", "--slug", "disp", "--description", "d", "--no-start"}); err != nil {
		t.Fatal(err)
	}
	taskRef := time.Now().Format("01-02") + "-disp"
	app.Stdout.(*bytes.Buffer).Reset() // 夹具（create）留在 Stdout 里的输出先清掉
	if err := app.cmdDispatch([]string{"auth-flow", "--task", taskRef}); err != nil {
		t.Fatalf("dispatch: %v", err)
	}
	out := app.Stdout.(*bytes.Buffer).String()
	// ResolveTaskRef 会把 /var 解析成 /private/var，断言基准对齐后再比。
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(out, realRoot) {
		t.Fatalf("stdout 应为底单绝对路径行，得到 %q", out)
	}
	path := strings.TrimSpace(out)
	rel, err := filepath.Rel(realRoot, path)
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.ToSlash(filepath.Join(".trellis", "tasks", taskRef, ".dispatch", "auth-flow.json")); rel != want {
		t.Fatalf("底单相对路径 %q，want %q", rel, want)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("底单应已落盘: %v", err)
	}
}

// TestDispatchResolvesSessionBoundTask 锁 §50.1「任务解析与 context compile
// 同链」：session 绑定任务时 dispatch 不带 --task 也解析到同一任务——
// 曾经 dispatch 传空 contextKey，同 cwd 同时刻 task current 有任务而
// dispatch 报「没有活跃任务」。
func TestDispatchResolvesSessionBoundTask(t *testing.T) {
	root, _ := initProject(t)
	app := newDispatchApp(t, root)
	if err := app.cmdTask([]string{"create", "调查", "--slug", "disp2", "--description", "d", "--no-start"}); err != nil {
		t.Fatal(err)
	}
	taskRef := time.Now().Format("01-02") + "-disp2"

	// 会话文件带 current_task；身份经环境探测进入（CLAUDE_CODE_SESSION_ID
	// 在 bash 子进程可见，active.go envSessionKeys 表）。清掉可能抢先的
	// TRELLIS_CONTEXT_ID，保证来源单一可断言。contextKey 由环境值拼出
	// （claude_<id>），文件名与 env 值差一个前缀。
	t.Setenv("TRELLIS_CONTEXT_ID", "")
	t.Setenv("CLAUDE_CODE_SESSION_ID", "test-dispatch-session")
	key := "claude_test-dispatch-session"
	if err := os.MkdirAll(filepath.Dir(trellis.SessionPath(root, key)), 0o755); err != nil {
		t.Fatal(err)
	}
	raw := []byte(`{"current_task": "` + filepath.ToSlash(filepath.Join(".trellis", "tasks", taskRef)) + `"}`)
	if err := os.WriteFile(trellis.SessionPath(root, key), raw, 0o644); err != nil {
		t.Fatal(err)
	}

	// 同链对照：task current 解析到什么，dispatch 就该解析到什么。
	wantRef := filepath.ToSlash(filepath.Join(".trellis", "tasks", taskRef))
	app.Stdout.(*bytes.Buffer).Reset()
	if err := app.cmdTask([]string{"current"}); err != nil {
		t.Fatalf("task current: %v", err)
	}
	if got := strings.TrimSpace(app.Stdout.(*bytes.Buffer).String()); got != wantRef {
		t.Fatalf("task current 解析到 %q，want %q", got, wantRef)
	}

	// dispatch 无 --task：底单应落在同一任务下。
	app.Stdout.(*bytes.Buffer).Reset()
	if err := app.cmdDispatch([]string{"session-bound"}); err != nil {
		t.Fatalf("dispatch 无 --task 应解析 session 绑定任务: %v", err)
	}
	out := strings.TrimSpace(app.Stdout.(*bytes.Buffer).String())
	// ResolveTaskRef 会把 /var 解析成 /private/var，断言基准对齐后再比。
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(realRoot, ".trellis", "tasks", taskRef, ".dispatch", "session-bound.json"); out != want {
		t.Fatalf("底单路径 %q，want %q", out, want)
	}
}
