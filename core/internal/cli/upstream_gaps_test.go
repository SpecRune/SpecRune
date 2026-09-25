package cli

// 对齐缺口修复的端到端回归：task set-scope、task list-archive、
// channel __parse-trace。三者都是 2026-09-25 上游对照时发现的缺失面，
// 这里的测试不只锁「命令能跑」，也锁与上游 task.py / dev-parse-trace
// 对齐的关键语义（scope 落 task.json、归档月份过滤、trace 行号与副作用）。

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// newGapTestApp 初始化一个最小项目（不装平台资产，测试只关心 .trellis 数据层），
// 返回 app 与仓库根。git init 是 create/archive 的前置：base_branch 解析与
// 归档校验都会碰 git，没有 .git 时行为会偏离真实使用。
func newGapTestApp(t *testing.T) (*App, string, *strings.Builder) {
	t.Helper()
	app, root := newInitApp(t)
	if err := app.cmdInit([]string{"--platform", "none"}); err != nil {
		t.Fatalf("cmdInit: %v", err)
	}
	if out, err := exec.Command("git", "init", "-q", root).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v (%s)", err, out)
	}
	out := app.Stdout.(*strings.Builder)
	return app, root, out
}

func TestTaskSetScope(t *testing.T) {
	app, root, _ := newGapTestApp(t)
	if err := app.cmdTask([]string{"create", "对齐", "--slug", "scp", "--description", "d", "--no-start"}); err != nil {
		t.Fatalf("create: %v", err)
	}

	if err := app.cmdTask([]string{"set-scope", "scp", "backend"}); err != nil {
		t.Fatalf("set-scope: %v", err)
	}
	raw, err := os.ReadFile(filepath.Join(root, ".trellis", "tasks", time.Now().Format("01-02")+"-scp", "task.json"))
	if err != nil {
		t.Fatalf("读 task.json: %v", err)
	}
	if !strings.Contains(string(raw), `"scope": "backend"`) && !strings.Contains(string(raw), `"scope":"backend"`) {
		t.Fatalf("scope 未落 task.json: %s", raw)
	}

	// 缺值要给出可用性报错，而不是静默成功或难懂的越界消息。
	if err := app.cmdTask([]string{"set-scope", "scp"}); err == nil {
		t.Fatal("缺值的 set-scope 应当报错")
	}
}

func TestTaskListArchive(t *testing.T) {
	app, _, out := newGapTestApp(t)
	if err := app.cmdTask([]string{"create", "对齐", "--slug", "arch", "--description", "d", "--no-start"}); err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := app.cmdTask([]string{"archive", "arch", "--skip-branch-validation", "--no-commit"}); err != nil {
		t.Fatalf("archive: %v", err)
	}

	// 无月份：按月汇总（与上游 cmd_list_archive 的 [YYYY-MM] - N task(s) 形态对齐）。
	if err := app.cmdTask([]string{"list-archive"}); err != nil {
		t.Fatalf("list-archive: %v", err)
	}
	month := time.Now().Format("2006-01")
	if got := out.String(); !strings.Contains(got, "["+month+"]") {
		t.Fatalf("输出缺 [%s] 汇总行: %s", month, got)
	}

	// 带月份：列出该月归档的任务目录。
	out.Reset()
	if err := app.cmdTask([]string{"list-archive", month}); err != nil {
		t.Fatalf("list-archive %s: %v", month, err)
	}
	if got := out.String(); !strings.Contains(got, "-scp") && !strings.Contains(got, "-arch") {
		t.Fatalf("输出未列出归档任务: %s", got)
	}

	// 月份入参直接拼路径，路径形态必须被拦在门外。
	if err := app.cmdTask([]string{"list-archive", "../evil"}); err == nil {
		t.Fatal("非法月份应当报错")
	}

	// 不存在的月份：正常结果而非错误（对齐上游 "No archives for <month>"）。
	out.Reset()
	if err := app.cmdTask([]string{"list-archive", "1999-01"}); err != nil {
		t.Fatalf("空月份不应报错: %v", err)
	}
	if got := out.String(); !strings.Contains(got, "1999-01") {
		t.Fatalf("空月份输出应提到该月份: %s", got)
	}
}

func TestChannelParseTrace(t *testing.T) {
	trace := strings.Join([]string{
		`{"type":"system","subtype":"init","session_id":"s1"}`,
		`{"type":"assistant","message":{"content":[{"type":"text","text":"hi"}]}}`,
		"",
	}, "\n")
	file := filepath.Join(t.TempDir(), "trace.jsonl")
	if err := os.WriteFile(file, []byte(trace), 0o644); err != nil {
		t.Fatal(err)
	}

	app := &App{Version: "0.1.0", Stdout: &strings.Builder{}, Stderr: &strings.Builder{}}
	if err := app.cmdChannel([]string{"__parse-trace", "claude", file}); err != nil {
		t.Fatalf("__parse-trace: %v", err)
	}
	got := app.Stdout.(*strings.Builder).String()
	for _, want := range []string{`"line":1`, "<side-effect>", "s1", `"line":2`, `"kind":"message"`, "hi"} {
		if !strings.Contains(got, want) {
			t.Fatalf("输出缺 %s:\n%s", want, got)
		}
	}
}

// TestChannelParseTraceCodexPreseed 锁定 codex 的 pending 预置：探针录制
// 的轨迹只含入站行，出站 id=1/2/3（initialize / thread/start / turn/start）
// 必须预置才能对上号——id=1 的应答（thread 对象）应被解析成 rpc-resolved，
// 而不是当成无关行丢弃。
func TestChannelParseTraceCodexPreseed(t *testing.T) {
	file := filepath.Join(t.TempDir(), "trace.jsonl")
	if err := os.WriteFile(file, []byte(`{"jsonrpc":"2.0","id":1,"result":{"thread":{"id":"t-1"}}}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	app := &App{Version: "0.1.0", Stdout: &strings.Builder{}, Stderr: &strings.Builder{}}
	if err := app.cmdChannel([]string{"__parse-trace", "codex", file}); err != nil {
		t.Fatalf("__parse-trace: %v", err)
	}
	got := app.Stdout.(*strings.Builder).String()
	for _, want := range []string{"<rpc-resolved>", "t-1"} {
		if !strings.Contains(got, want) {
			t.Fatalf("输出缺 %s:\n%s", want, got)
		}
	}
}
