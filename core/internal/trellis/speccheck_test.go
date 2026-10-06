package trellis

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 造一个最小规格项目：backend 层两份规格 + core 源码 + docs/需求规格。
// 夹具结构对齐 §12.3 的三类检查，各留一个命中点与一个悬空点。
func writeCheckFixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	mustWrite := func(rel, body string) {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	mustWrite(".trellis/spec/backend/index.md", "# Backend\n\n"+
		"## Guidelines Index\n\n"+
		"| 文件 | 覆盖 |\n"+
		"|------|------|\n"+
		"| [error-handling](./error-handling.md) | 错误 |\n"+
		"| [ghost](./ghost.md) | 不存在 |\n")
	mustWrite(".trellis/spec/backend/error-handling.md", "# 错误处理\n\n"+
		"帧错误见 `ipc/frame.go`，用法错误见 `internal/cli/cli.go`，约定见 `.trellis/config.yaml`。\n"+
		"依赖纪律见 `golang.org/x/sys`；任务工件见 implement.jsonl。\n"+
		"依据 §3 与 §10；编号 §9 尚不存在。\n"+
		"笔记在 `.agents/notes/implemented/architecture/2026-09-23-x.md`。\n"+
		"命令例子 `go test ./...` 与 URL `https://example.com/a.md` 不应被报。\n")
	mustWrite("core/internal/ipc/frame.go", "package ipc\n")
	mustWrite("core/internal/cli/cli.go", "package cli\n")
	mustWrite(".trellis/config.yaml", "session_auto_commit: false\n")
	mustWrite(".trellis/tasks/09-26-demo/prd.md", "# demo\n")
	mustWrite(".trellis/tasks/09-26-demo/implement.jsonl", "")
	mustWrite("docs/需求规格.md", "# 规格\n\n## 3. 系统架构\n\n## 10. 工程约束\n")
	return root
}

func findProblems(problems []RefProblem, kind, ref string) []RefProblem {
	var out []RefProblem
	for _, p := range problems {
		if p.Kind == kind && p.Ref == ref {
			out = append(out, p)
		}
	}
	return out
}

func TestCheckSpecRefsFindsDangling(t *testing.T) {
	root := writeCheckFixture(t)
	problems, err := CheckSpecRefs(root)
	if err != nil {
		t.Fatal(err)
	}
	// 三类各一个悬空点：ghost.md（index-ref）、§9（section-ref）、.agents/notes（path-ref）
	if got := findProblems(problems, RefKindIndex, ".trellis/spec/backend/ghost.md"); len(got) != 1 {
		t.Fatalf("应报 ghost.md 的 index-ref，实际: %+v", problems)
	}
	if got := findProblems(problems, RefKindSection, "§9"); len(got) != 1 {
		t.Fatalf("应报 §9 的 section-ref，实际: %+v", problems)
	}
	if got := findProblems(problems, RefKindSection, "§3"); len(got) != 0 {
		t.Fatalf("§3 存在，不应报: %+v", got)
	}
	notes := findProblems(problems, RefKindPath, ".agents/notes/implemented/architecture/2026-09-23-x.md")
	if len(notes) != 1 {
		t.Fatalf("应报 .agents/notes 的 path-ref，实际: %+v", problems)
	}
	if notes[0].Line != 6 {
		t.Fatalf("path-ref 行号应为 6（1 基，含标题、空行与依赖行），实际 %d", notes[0].Line)
	}
	// 解析基准链：core/ 相对、core/internal/ 相对与仓库相对都该命中，不该出现在问题里
	for _, p := range problems {
		if p.Ref == "ipc/frame.go" || p.Ref == "internal/cli/cli.go" || p.Ref == ".trellis/config.yaml" {
			t.Fatalf("可解析引用被误报: %+v", p)
		}
		if p.Ref == "golang.org/x/sys" {
			t.Fatalf("模块路径不应被当作文件引用: %+v", p)
		}
	}
	// 任务工件裸文件名按「任意任务中存在」解析
	if got := findProblems(problems, RefKindPath, "implement.jsonl"); len(got) != 0 {
		t.Fatalf("任务工件应可解析: %+v", got)
	}
}

func TestCheckSpecRefsClean(t *testing.T) {
	root := writeCheckFixture(t)
	// 修掉三处悬空：删 ghost 行、改 §9 为 §10、去掉笔记引用
	rewrite := func(rel, old, new string) {
		p := filepath.Join(root, filepath.FromSlash(rel))
		raw, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(strings.ReplaceAll(string(raw), old, new)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	rewrite(".trellis/spec/backend/index.md", "| [ghost](./ghost.md) | 不存在 |\n", "")
	rewrite(".trellis/spec/backend/error-handling.md", "编号 §9 尚不存在", "编号 §10 已存在")
	rewrite(".trellis/spec/backend/error-handling.md",
		"笔记在 `.agents/notes/implemented/architecture/2026-09-23-x.md`。\n", "")
	problems, err := CheckSpecRefs(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) != 0 {
		t.Fatalf("干净夹具应零问题，实际: %+v", problems)
	}
}

func TestCheckSpecRefsSkipsSectionWhenDocMissing(t *testing.T) {
	root := writeCheckFixture(t)
	if err := os.Remove(filepath.Join(root, "docs", "需求规格.md")); err != nil {
		t.Fatal(err)
	}
	problems, err := CheckSpecRefs(root)
	if err != nil {
		t.Fatal(err)
	}
	// 需求规格缺失：§ 检查整体静默跳过，不产生任何 section-ref——
	// 带编号的需求规格是本仓库约定，通用项目没有它，缺失不该让闸门常红（§12.3）
	for _, p := range problems {
		if p.Kind == RefKindSection {
			t.Fatalf("需求规格缺失时不应有任何 section-ref: %+v", p)
		}
	}
	if got := findProblems(problems, RefKindPath, ".agents/notes/implemented/architecture/2026-09-23-x.md"); len(got) != 1 {
		t.Fatalf("路径检查不应受需求规格缺失影响: %+v", problems)
	}
}

// §12.5 的分类判据必须**窄**：占位符被替换成真实名字之后，token 要能自动回到
// 真错误。下表的负例就是反向验证——它们全部与正例**形似**，一旦规则放宽就全被放过，
// 而门禁就此失去唯一的价值。
func TestPathExampleRuleIsNarrow(t *testing.T) {
	root := t.TempDir()
	mustWrite := func(rel, body string) {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	mustWrite("core/internal/trellis/scaffold.go", "package trellis\n")

	ex := func(specDir, tok string) bool {
		_, ok := pathExampleReason(root, specDir, tok)
		return ok
	}
	real := func(specDir, tok string) bool {
		return resolveSpecRef(root, specDir, tok) || !ex(specDir, tok)
	}

	// 正例：四条判据各自命中
	for _, tok := range []string{
		"archive/<YYYY-MM>/",   // ① 占位标记
		"feature/<主题>",         // ① 占位标记
		"</workflow-state>",    // ① 占位标记
		"~/.claude/projects/a", // ② 机器本地路径
		"$XDG_DATA_HOME/opencode",
		"os/exec",                               // ③ Go 包路径
		"x/sys",                                 // ③ golang.org/x 简写
		"core/internal/trellis/scaffold.go:283", // ④ 行号锚点，基路径可解析
	} {
		if !ex(root, tok) {
			t.Errorf("%q 应归为示例，实际仍是真错误", tok)
		}
	}

	// 负例：与正例形似的真错误。**反向验证**——每一条都必须仍被报为错误。
	for _, tok := range []string{
		"archive/2099-99/",                   // 占位符被替换成真实名字
		"archive/",                           // 目录形态不走 Go 包路径判据
		"os/exec.go",                         // 有扩展名 = 文件引用，不是包路径
		"internal/daemon",                    // internal 刻意不在标准库表内
		"core/internal/trellis/ghost.go:283", // 锚点基路径解析不出
		"ipc/ghost.go",                       // 首段不是标准包名的普通错路径
		"mem/ghost.go",                       // 同上，形式更接近包路径
	} {
		if !real(root, tok) {
			t.Errorf("%q 是真错误却被当示例放过（规则太宽）", tok)
		}
	}
}

// §12.5 的端到端契约：示例进 problems 且标 path-example，真错误仍是 path-ref，
// 两者互不串味。
func TestCheckSpecRefsSeparatesExamplesFromRealErrors(t *testing.T) {
	root := writeCheckFixture(t)
	p := filepath.Join(root, ".trellis", "spec", "backend", "error-handling.md")
	body := "归档落到 `archive/<YYYY-MM>/`；归档月写错成 `archive/2099-99/` 才是错。\n" +
		"宿主钩子 `session/prompt` 不是路径；错路径 `internal/console` 要报。\n"
	raw, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, append(raw, []byte(body)...), 0o644); err != nil {
		t.Fatal(err)
	}

	problems, err := CheckSpecRefs(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, tok := range []string{"archive/<YYYY-MM>/"} {
		got := findProblems(problems, RefKindPathExample, tok)
		if len(got) != 1 {
			t.Fatalf("%q 应报 1 条 path-example，实际: %+v", tok, got)
		}
		if !IsExampleRef(got[0]) {
			t.Fatalf("IsExampleRef 对 path-example 应为真: %+v", got[0])
		}
	}
	// 反向验证落到端到端：形似但真错的两个 token 仍须是 path-ref
	for _, tok := range []string{"archive/2099-99/", "internal/console"} {
		if got := findProblems(problems, RefKindPath, tok); len(got) != 1 {
			t.Fatalf("%q 是真错误，应报 1 条 path-ref，实际: %+v", tok, got)
		}
		if got := findProblems(problems, RefKindPathExample, tok); len(got) != 0 {
			t.Fatalf("%q 不该被归为示例: %+v", tok, got)
		}
	}
}
