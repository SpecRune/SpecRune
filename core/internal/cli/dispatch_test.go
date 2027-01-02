package cli

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"

	"specrune/internal/disk"
	"specrune/internal/specrune"
)

// dispatch_test.go 锁住 req:injection-chain#research-package-priority 的命令面：slug 与无任务是用法错
// （退出码 2，用法分支先于环境分支），成功路径 stdout 恒为单行摘要
// 「底单已落: <path>（进 N 条 | 裁剪汇总）」。

func newDispatchApp(t *testing.T, root string) *App {
	t.Helper()
	// Legacy dispatch cases declare their own identity instead of inheriting
	// the Codex session that launches go test and enabling its strict guard.
	clearRoutingEnvironment(t)
	t.Setenv("SPECRUNE_PLATFORM", "")
	t.Setenv(disk.EnvPlatform, "")
	return &App{
		Version: "test", Stdout: &bytes.Buffer{}, Stderr: &bytes.Buffer{},
		Stdin: strings.NewReader(""), Cwd: root,
	}
}

func TestDispatchUsageErrors(t *testing.T) {
	// slug 非法在 requireRepo 之前：Cwd 无 `.specrune` 也不该报环境错。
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

	// 有仓库、无活跃任务：用法错（req:injection-chain#research-package-priority——底单要对账，无任务无从对账）。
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
	spec := filepath.Join(root, ".specrune", "spec", "backend", "g1.md")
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
	if !strings.HasPrefix(out, "底单已落: ") {
		t.Fatalf("stdout 应为底单摘要行，得到 %q", out)
	}
	path := dispatchPathOf(t, out)
	// ResolveTaskRef 会把 /var 解析成 /private/var，断言基准对齐后再比。
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(path, realRoot) {
		t.Fatalf("摘要行应含底单绝对路径，得到 %q", out)
	}
	rel, err := filepath.Rel(realRoot, path)
	if err != nil {
		t.Fatal(err)
	}
	// Rel 返回原生分隔符（Windows 为 \），断言基准是 ToSlash 形态，归一后再比。
	rel = filepath.ToSlash(rel)
	if want := filepath.ToSlash(filepath.Join(".specrune", "tasks", taskRef, ".dispatch", "auth-flow.json")); rel != want {
		t.Fatalf("底单相对路径 %q，want %q", rel, want)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("底单应已落盘: %v", err)
	}
}

// TestDispatchResolvesSessionBoundTask 锁 req:injection-chain#research-package-priority「任务解析与 context compile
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

	// newDispatchApp 已清理外层身份；本例声明 Codex 原生身份，并验证
	// 环境值解析成 codex_<id> 后，task current 与 dispatch 使用同一绑定。
	t.Setenv("CODEX_THREAD_ID", "test-dispatch-session")
	key := "codex_test-dispatch-session"
	if err := os.MkdirAll(filepath.Dir(specrune.SessionPath(root, key)), 0o755); err != nil {
		t.Fatal(err)
	}
	raw := []byte(`{"current_task": "` + filepath.ToSlash(filepath.Join(".specrune", "tasks", taskRef)) + `"}`)
	if err := os.WriteFile(specrune.SessionPath(root, key), raw, 0o644); err != nil {
		t.Fatal(err)
	}

	// 同链对照：task current 解析到什么，dispatch 就该解析到什么。
	wantRef := filepath.ToSlash(filepath.Join(".specrune", "tasks", taskRef))
	app.Stdout.(*bytes.Buffer).Reset()
	if err := app.cmdTask([]string{"current"}); err != nil {
		t.Fatalf("task current: %v", err)
	}
	if got := strings.TrimSpace(app.Stdout.(*bytes.Buffer).String()); got != wantRef {
		t.Fatalf("task current 解析到 %q，want %q", got, wantRef)
	}

	app.Stdout.(*bytes.Buffer).Reset()
	if err := app.cmdDispatch([]string{"session-bound"}); err != nil {
		t.Fatalf("dispatch 无 --task 应解析 session 绑定任务: %v", err)
	}
	out := app.Stdout.(*bytes.Buffer).String()
	path := dispatchPathOf(t, out)
	// ResolveTaskRef 会把 /var 解析成 /private/var，断言基准对齐后再比。
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(realRoot, ".specrune", "tasks", taskRef, ".dispatch", "session-bound.json"); path != want {
		t.Fatalf("底单路径 %q，want %q", path, want)
	}
}

func dispatchPathOf(t *testing.T, out string) string {
	t.Helper()
	rest, ok := strings.CutPrefix(strings.TrimSpace(out), "底单已落: ")
	if !ok {
		t.Fatalf("stdout 应为底单摘要行，得到 %q", out)
	}
	if before, _, ok := strings.Cut(rest, "（"); ok {
		return before
	}
	return rest
}

// TestSplitPackageFlag：--package 两侧（compile / dispatch）共用的解析——空白即未声明（nil），
// 按段 trim，空段丢弃。nil 与空切片语义不同（nil 才触发底单回填），所以空白必须回 nil。
func TestSplitPackageFlag(t *testing.T) {
	cases := []struct {
		in   string
		want []string
	}{
		{"", nil},
		{"   ", nil},
		{"a, b", []string{"a", "b"}},
		{",,a,,,", []string{"a"}},
	}
	for _, c := range cases {
		got := splitPackageFlag(c.in)
		if (c.want == nil) != (got == nil) || strings.Join(got, "|") != strings.Join(c.want, "|") {
			t.Errorf("splitPackageFlag(%q) = %#v，期望 %#v", c.in, got, c.want)
		}
	}
}

// TestDispatchSummaryLine 锁 req:injection-chain#research-package-priority：dropped 在 stdout 汇总为一行（按包
// 统计分布），无裁剪时明说；拼错的 --package 走 stderr
// 告警而不是静默。
func TestDispatchSummaryLine(t *testing.T) {
	root, _ := initProject(t)
	app := newDispatchApp(t, root)
	// Tight navigation budget omits some seeded spec pointers, independent of body size.
	cfg := "context_injection:\n  max_file_bytes: 4096\n  max_total_bytes: 1024\n"
	if err := os.WriteFile(filepath.Join(root, ".specrune", "config.yaml"), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, pkg := range []string{"backend", "desktop"} {
		dir := filepath.Join(root, ".specrune", "spec", pkg)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		// 层 index 已经把三份文件登进清单：导航预算紧到装不下时才会落单，
		// 「无裁剪」说明夹具没造出压力（初铺只有一份 index.md，不列这些文件）。
		var idx strings.Builder
		idx.WriteString("# " + pkg + " Specs\n\n| File | Covers | Status |\n|---|---|---|\n")
		for i := 1; i <= 3; i++ {
			name := fmt.Sprintf("g%d.md", i)
			idx.WriteString("| [" + name + "](./" + name + ") | 组 " + name + " | ok |\n")
			p := filepath.Join(dir, name)
			if err := os.WriteFile(p, []byte(strings.Repeat("# 正文行\n", 200)), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.WriteFile(filepath.Join(dir, "index.md"), []byte(idx.String()), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := app.cmdTask([]string{"create", "调查", "--slug", "sum", "--description", "d", "--no-start"}); err != nil {
		t.Fatal(err)
	}
	taskRef := time.Now().Format("01-02") + "-sum"
	app.Stdout.(*bytes.Buffer).Reset()
	if err := app.cmdDispatch([]string{"priority-pkg", "--task", taskRef, "--package", "backend", "--package", "typo-pkg"}); err != nil {
		t.Fatalf("dispatch: %v", err)
	}
	out := app.Stdout.(*bytes.Buffer).String()
	if strings.Count(out, "\n") != 1 || !strings.HasPrefix(out, "底单已落: ") {
		t.Fatalf("stdout 应为单行摘要，得到 %q", out)
	}
	// 紧导航预算下必有落单：分布段按包统计（backend <n> 形态），总数与
	// dropped 一致——数字随夹具规范量浮动，锁形态不锁具体值。
	if !regexp.MustCompile(`导航 \d+ 条`).MatchString(out) {
		t.Fatalf("摘要应含进账数，得到 %q", out)
	}
	if !regexp.MustCompile(`导航未交付 \d+ 条: (\w+ \d+)(/\w+ \d+)*`).MatchString(out) {
		t.Fatalf("摘要应含按包落单分布，得到 %q", out)
	}
	stderr := app.Stderr.(*bytes.Buffer).String()
	if !strings.Contains(stderr, "typo-pkg") {
		t.Fatalf("拼错的 --package 应 stderr 告警，stderr: %q", stderr)
	}
}

// TestDispatchSummaryLineNoDrops：无裁剪时分布段直接说「无裁剪」，
// 不出现「仅索引行 0 条」这种废话。
func TestDispatchSummaryLineNoDrops(t *testing.T) {
	root, _ := initProject(t)
	app := newDispatchApp(t, root)
	if err := app.cmdTask([]string{"create", "调查", "--slug", "sum2", "--description", "d", "--no-start"}); err != nil {
		t.Fatal(err)
	}
	taskRef := time.Now().Format("01-02") + "-sum2"
	app.Stdout.(*bytes.Buffer).Reset()
	if err := app.cmdDispatch([]string{"clean-run", "--task", taskRef}); err != nil {
		t.Fatal(err)
	}
	out := app.Stdout.(*bytes.Buffer).String()
	if !strings.Contains(out, "无裁剪") {
		t.Fatalf("无裁剪时摘要应明说，得到 %q", out)
	}
	if strings.Contains(out, "仅索引行") {
		t.Fatalf("零落单不该出现落单分布段，得到 %q", out)
	}
}

// TestDispatchRecordPathCanonicalForm 锁 req:sessions-memory#read-side-single-generation：以别名形态（小写）进入仓库
// 落底单，stdout 与底单内的路径必须是真实形态——进入形态曾原样穿透
// 落盘，与 canonical 路径的字符串对账在形态漂移时静默失配。
func TestDispatchRecordPathCanonicalForm(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "windows" {
		t.Skip("大小写归一只在 darwin/windows 生效")
	}
	root, _ := initProject(t)
	app := newDispatchApp(t, root)
	if err := app.cmdTask([]string{"create", "调查", "--slug", "disp3", "--description", "d", "--no-start"}); err != nil {
		t.Fatal(err)
	}
	taskRef := time.Now().Format("01-02") + "-disp3"

	// 前提自证：小写形态能命中同一目录（卷不敏感）才谈得上「进入形态」。
	alias := strings.ToLower(root)
	if _, err := os.Stat(filepath.Join(alias, ".specrune")); err != nil {
		t.Skipf("卷大小写敏感，别名形态无法进入: %v", err)
	}

	aliasApp := newDispatchApp(t, alias)
	if err := aliasApp.cmdDispatch([]string{"canonical-form", "--task", taskRef}); err != nil {
		t.Fatalf("dispatch: %v", err)
	}
	out := aliasApp.Stdout.(*bytes.Buffer).String()
	path := dispatchPathOf(t, out)
	want := disk.NormalizeRepoRoot(root)
	if !strings.HasPrefix(path, want) {
		t.Fatalf("底单路径应携带真实形态 %q，得到 %q", want, out)
	}
	rel, err := filepath.Rel(want, path)
	if err != nil {
		t.Fatal(err)
	}
	// 同 :100：Rel 的原生分隔符与 ToSlash 断言基准不是同一形态。
	rel = filepath.ToSlash(rel)
	if wantRel := filepath.ToSlash(filepath.Join(".specrune", "tasks", taskRef, ".dispatch", "canonical-form.json")); rel != wantRel {
		t.Fatalf("底单应落在 %s 任务下（%q），得到 %q", taskRef, wantRel, rel)
	}
}
