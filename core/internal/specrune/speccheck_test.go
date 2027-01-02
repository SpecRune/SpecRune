package specrune

import (
	"go/scanner"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"specrune/internal/disk"
)

// 造一个最小规格项目：backend 层两份规格 + 根目录散文（行为权威）+ core 源码。
// 夹具结构对齐 req:consistency#check-scope-classes 的三类检查，各留一个命中点与一个悬空点。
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
	mustWrite(".specrune/spec/backend/index.md", "# Backend\n\n"+
		"## Guidelines Index\n\n"+
		"| 文件 | 覆盖 |\n"+
		"|------|------|\n"+
		"| [error-handling](./error-handling.md) | 错误 |\n"+
		"| [ghost](./ghost.md) | 不存在 |\n")
	mustWrite(".specrune/spec/backend/error-handling.md", "# 错误处理\n\n"+
		"帧错误见 `ipc/frame.go`，用法错误见 `internal/cli/cli.go`，约定见 `.specrune/config.yaml`。\n"+
		"依赖纪律见 `golang.org/x/sys`；任务工件见 `implement.jsonl`、`task.json`、`check.jsonl`。\n"+
		"依据 req:architecture#architecture 与 req:engineering#go-engineering-constraints；编号 req:scope#milestones 尚不存在。\n"+
		"笔记在 `.agents/notes/implemented/architecture/2026-09-23-x.md`。\n"+
		"命令例子 `go test ./...` 与 URL `https://example.com/a.md` 不应被报。\n")
	mustWrite("core/internal/ipc/frame.go", "package ipc\n")
	mustWrite("core/internal/cli/cli.go", "package cli\n")
	mustWrite(".specrune/config.yaml", "session_auto_commit: false\n")
	mustWrite(".specrune/tasks/09-26-demo/prd.md", "# demo\n")
	mustWrite(".specrune/tasks/09-26-demo/implement.jsonl", "")
	// 归档任务在深度 3（tasks/archive/<YYYY-MM>/<任务>/），比活跃任务深两级。工件在
	// 归档任务里放齐，是为了让「活跃任务为 0 时仍能解析」成为可构造的场景——旧 glob
	// 只扫深度 1，那个时段它恒为空，任务工件引用一条都解析不了。
	mustWrite(".specrune/tasks/archive/2026-09/09-25-old/task.json", "{}\n")
	mustWrite(".specrune/tasks/archive/2026-09/09-25-old/implement.jsonl", "")
	mustWrite(".specrune/tasks/archive/2026-09/09-25-old/check.jsonl", "")
	// 行为权威层（req:consistency#check-scope-classes）：req: 标记的对齐目标是
	// .specrune/spec/ 里真实存在的 {#slug}。
	mustWrite(".specrune/spec/index.md", "# 需求规格\n")
	mustWrite(".specrune/spec/architecture.md",
		"# 行为权威\n\n## 系统架构 {#architecture}\n")
	mustWrite(".specrune/spec/engineering.md",
		"# 行为权威\n\n## 工程约束 {#go-engineering-constraints}\n")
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
	// 三类各一个悬空点：ghost.md（index-ref）、req:scope#milestones（anchor-ref）、.agents/notes（path-ref）
	if got := findProblems(problems, RefKindIndex, ".specrune/spec/backend/ghost.md"); len(got) != 1 {
		t.Fatalf("应报 ghost.md 的 index-ref，实际: %+v", problems)
	}
	if got := findProblems(problems, RefKindAnchor, "req:scope#milestones"); len(got) != 1 {
		t.Fatalf("应报 req:scope#milestones 的 anchor-ref，实际: %+v", problems)
	}
	if got := findProblems(problems, RefKindAnchor, "req:architecture#architecture"); len(got) != 0 {
		t.Fatalf("req:architecture#architecture 存在，不应报: %+v", got)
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
		if p.Ref == "ipc/frame.go" || p.Ref == "internal/cli/cli.go" || p.Ref == ".specrune/config.yaml" {
			t.Fatalf("可解析引用被误报: %+v", p)
		}
		if p.Ref == "golang.org/x/sys" {
			t.Fatalf("模块路径不应被当作文件引用: %+v", p)
		}
	}
	// 任务工件裸文件名按「任意任务中存在」解析——**含归档任务**。归档在深度 3
	// （tasks/archive/<YYYY-MM>/<任务>/），只 glob 深度 1 的活跃任务会漏掉它。
	for _, tok := range []string{"implement.jsonl", "task.json", "check.jsonl"} {
		if got := findProblems(problems, RefKindPath, tok); len(got) != 0 {
			t.Fatalf("任务工件 %q 应可解析（含归档任务）: %+v", tok, got)
		}
	}
}

// 散文文件的 markdown 链接照查、反引号 token 仍豁免（req:consistency#check-scope-classes）。
//
// 散文豁免的裁决依据是「反引号 token 误报太多」，不能顺带把 `[text](rel-path)` 这种
// 明确引用意图放走——否则 `[workflow-templates.md](../../backend/workflow-templates.md)`
// 这类真实悬空会静默存活。链接按所在文件目录解析，四类跳过（外链 / 纯锚点 / `<>` 占位 /
// req: 锚点）各自不报。
func TestProseMarkdownLinkChecked(t *testing.T) {
	root := writeCheckFixture(t)
	prose := filepath.Join(root, ".specrune/spec/architecture.md")
	body, err := os.ReadFile(prose)
	if err != nil {
		t.Fatal(err)
	}
	extra := "\n[工程约束](engineering.md) 与 [指南](guides/index.md) 与 [回退](../spec/engineering.md)。\n" +
		"[模板](workflow-templates.md) 不存在。\n" +
		"[外链](https://example.com/a.md) [邮箱](mailto:a@b.c) [锚点](#architecture) " +
		"[归档](archive/<YYYY-MM>/x.md) [需求](req:engineering#go-engineering-constraints) 都不报。\n" +
		"反引号 `ipc/frame.go` 与示例 `archive/2099-99/` 在散文里仍豁免。\n"
	if err := os.WriteFile(prose, append(body, []byte(extra)...), 0o644); err != nil {
		t.Fatal(err)
	}
	// 子目录相对目标（guides/）不在夹具默认结构里，好链接需要一个真实落点
	guides := filepath.Join(root, ".specrune/spec/guides/index.md")
	if err := os.MkdirAll(filepath.Dir(guides), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(guides, []byte("# 指南\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	problems, err := CheckSpecRefs(root)
	if err != nil {
		t.Fatal(err)
	}
	// 坏链接带精确行号：extra 追加在夹具 3 行正文之后，第 4 行空行、第 5 行好链接，
	// [模板](workflow-templates.md) 在第 6 行。
	got := findProblems(problems, RefKindPath, "workflow-templates.md")
	if len(got) != 1 {
		t.Fatalf("散文坏链接应报 path-ref，实际: %+v", problems)
	}
	if got[0].Line != 6 {
		t.Fatalf("坏链接应报精确行号 6，实际 %d", got[0].Line)
	}
	if !got[0].Prose {
		t.Fatalf("markdown 链接来源的问题应带 Prose 标记（specfix 据此跳过）: %+v", got[0])
	}
	for _, ref := range []string{"engineering.md", "guides/index.md", "../spec/engineering.md",
		"https://example.com/a.md", "mailto:a@b.c", "#architecture",
		"archive/<YYYY-MM>/x.md", "req:engineering#go-engineering-constraints"} {
		if got := findProblems(problems, RefKindPath, ref); len(got) != 0 {
			t.Fatalf("可跳过或可解析的链接 %q 不应报: %+v", ref, got)
		}
	}
	// 锁豁免不回退：散文里的反引号 token（含故意不存在的示例）不进任何 path 检查
	for _, p := range problems {
		if p.SpecPath == ".specrune/spec/architecture.md" &&
			(p.Ref == "ipc/frame.go" || p.Ref == "archive/2099-99/") {
			t.Fatalf("散文反引号 token 应保持豁免: %+v", p)
		}
	}
	// 非散文（层目录）文件的反引号 + 链接全查不变，由 TestCheckSpecRefsFindsDangling 覆盖。
}

// markdown 链接检查必须跳过围栏代码块与行内反引号段：前者是引用的原文示例，
// 后者是写法示例，都不是活引用。旧实现在原始行上匹配链接正则——反引号内的
// 示例链接被当活引用报 path-ref，围栏内的示例同样误报。
func TestProseLinkSkipsCodeFencesAndInlineCode(t *testing.T) {
	root := writeCheckFixture(t)
	writeSpecFile(t, root, ".specrune/spec/fence-prose.md",
		"# 围栏与反引号\n\n"+
			"写法 `[示例](.specrune/spec/old.md)` 是示例，不是活引用。\n"+
			"```markdown\n"+ // 围栏开
			"[围栏示例](fenced-ghost.md) 也不算。\n"+
			"```\n"+ // 围栏闭
			"但正文里的 [真悬空](real-ghost.md) 必须报。\n"+
			// 混写围栏：``` 开的围栏按 CommonMark 只能由 ``` 关——~~~ 在其中只是
			// 内容。共用翻转布尔会让 ~~~ 假关闭围栏：其后围栏内的示例被当活引用误报，
			// 围栏后的正文反被漏报。
			"```go\n[围栏内容](inside-tilde-ghost.md)。\n~~~ 假关闭\n```\n"+
			"混写围栏后的正文 [真悬空2](post-tilde-ghost.md) 必须报。\n"+
			"```text\n未闭合围栏后的 [链接](unclosed-ghost.md) 仍在围栏内。\n")

	problems, err := CheckSpecRefs(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, ref := range []string{".specrune/spec/old.md", "fenced-ghost.md", "unclosed-ghost.md",
		"inside-tilde-ghost.md"} {
		if got := findProblems(problems, RefKindPath, ref); len(got) != 0 {
			t.Errorf("示例链接 %q 在围栏/反引号内，不该报: %+v", ref, got)
		}
	}
	for _, ref := range []string{"real-ghost.md", "post-tilde-ghost.md"} {
		if got := findProblems(problems, RefKindPath, ref); len(got) != 1 {
			t.Errorf("正文真悬空链接 %q 应报 1 条 path-ref，实际: %+v", ref, problems)
		}
	}
}

// 带行内锚点的合法链接不报：`[章节](a.md#section)` 的存在性只看文件，
// 目标先剥 `#fragment` 再查。旧实现拿整串 join 路径，必然解析不出。
func TestProseLinkStripsFragment(t *testing.T) {
	root := writeCheckFixture(t)
	writeSpecFile(t, root, ".specrune/spec/fragment-prose.md",
		"# 锚点链接\n\n"+
			"[存在章节](engineering.md#go-engineering-constraints) 不报。\n"+
			"[锚点错文件对](architecture.md#no-such) 也不报——锚点正确性归 anchor 检查口径管。\n"+
			"[真悬空](ghost.md#section) 要报，且报的 Ref 剥掉 fragment。\n")

	problems, err := CheckSpecRefs(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, ref := range []string{"engineering.md#go-engineering-constraints",
		"architecture.md#no-such", "ghost.md#section"} {
		if got := findProblems(problems, RefKindPath, ref); len(got) != 0 {
			t.Errorf("带 fragment 的链接 %q 不应按整串报: %+v", ref, got)
		}
	}
	if got := findProblems(problems, RefKindPath, "ghost.md"); len(got) != 1 {
		t.Errorf("悬空链接应报剥掉 fragment 后的路径，实际: %+v", problems)
	}
}

// 根 spec/index.md 同时是散文与 index：清单表的断链先报 index-ref，
// markdown 链接检查不得对同一目标再报 path-ref（consistency.md 的既有去重约定）。
func TestProseLinkDedupesIndexRef(t *testing.T) {
	root := writeCheckFixture(t)
	writeSpecFile(t, root, ".specrune/spec/index.md",
		"# 需求规格\n\n## Guidelines Index\n\n"+
			"| 文件 | 覆盖 |\n|------|------|\n"+
			"| [architecture](./architecture.md) | 架构 |\n"+
			"| [ghost](./ghost.md) | 不存在 |\n")

	problems, err := CheckSpecRefs(root)
	if err != nil {
		t.Fatal(err)
	}
	if got := findProblems(problems, RefKindIndex, ".specrune/spec/ghost.md"); len(got) != 1 {
		t.Fatalf("清单表断链应报 1 条 index-ref，实际: %+v", got)
	}
	if got := findProblems(problems, RefKindPath, "ghost.md"); len(got) != 0 {
		t.Fatalf("index 表已报告的断链不应再报 path-ref，实际: %+v", got)
	}
	if got := findProblems(problems, RefKindPath, "./ghost.md"); len(got) != 0 {
		t.Fatalf("./ghost.md 形态也不应重复报，实际: %+v", got)
	}
}

// 子目录散文形态文件（非 index 的 .md）的 `..` 相对链接必须受守护：
// pathLikeToken 显式排除含 `..` 的 token，反引号 token 检查对它恒不命中，
// 这里是唯一的守护层。不含 `..` 的链接由既有 token 检查覆盖，不得双报。
func TestSubdirProseDottedLinkChecked(t *testing.T) {
	root := writeCheckFixture(t)
	writeSpecFile(t, root, ".specrune/spec/guides/review.md",
		"# 审查指南\n\n"+
			"[好链接](../engineering.md) 不报；[幽灵](../ghost.md) 必须报。\n"+
			"不带 .. 的 [普通坏链](plain-ghost.md) 走 token 检查，只报一条。\n")
	writeSpecFile(t, root, ".specrune/spec/backend/dots.md",
		"# 层目录同理\n\n[幽灵](../ghost.md) 报。\n")

	problems, err := CheckSpecRefs(root)
	if err != nil {
		t.Fatal(err)
	}
	var dotted int
	for _, p := range problems {
		if p.Ref == "../ghost.md" {
			dotted++
			if !p.Prose {
				t.Errorf("`..` 链接问题应带 Prose 标记: %+v", p)
			}
		}
	}
	if dotted != 2 {
		t.Errorf("guides 与 backend 各应报 1 条 ../ghost.md（共 2），实际 %d: %+v", dotted, problems)
	}
	if got := findProblems(problems, RefKindPath, "../engineering.md"); len(got) != 0 {
		t.Errorf("可解析的 .. 链接不应报: %+v", got)
	}
	if got := findProblems(problems, RefKindPath, "plain-ghost.md"); len(got) != 1 {
		t.Errorf("不含 .. 的坏链应由 token 检查恰好报 1 条，实际: %+v", got)
	}
}

// 活跃任务为 0 时任务工件仍必须解析。旧 glob 只扫 `tasks/*/`（深度 1），而归档在深度 3，
// 所以「一个活跃任务都没有」的时段里那条 glob 恒为空——而这恰恰是任务进行中的常态：
// 本任务自己的工件此刻也只在归档里。这个用例把那个时段单独钉住，否则回归只会被
// 夹具里那个活跃任务意外兜住。
func TestTaskArtifactsResolveWithNoActiveTask(t *testing.T) {
	root := writeCheckFixture(t)
	active := filepath.Join(root, filepath.FromSlash(".specrune/tasks/09-26-demo"))
	if err := os.RemoveAll(active); err != nil {
		t.Fatal(err)
	}
	problems, err := CheckSpecRefs(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, tok := range []string{"implement.jsonl", "task.json", "check.jsonl"} {
		if got := findProblems(problems, RefKindPath, tok); len(got) != 0 {
			t.Errorf("无活跃任务时，归档任务里的工件 %q 应可解析: %+v", tok, got)
		}
	}
}

// 裸文件名（不带 /）必须**进入**检查管线。`domainLeadRe` 曾写成 `(/|$)`，把
// `prd.md` / `index.md` / `config.yaml` 全部当裸域名跳过，于是 specBareExt 那道门
// 对任何正常裸文件名都不可达——本用例锁死「不再被跳过」这条事实。
func TestBareFilenamesAreChecked(t *testing.T) {
	root := writeCheckFixture(t)
	mustWriteSpec := func(rel, body string) {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	mustWriteSpec(".specrune/spec/backend/bare.md",
		"# 裸文件名\n\n存在：`prd.md`、`index.md`、`config.yaml`、`task.json`。\n"+
			"缺失：`nosuchbare.md`、`ghostartifact.json`。\n")

	problems, err := CheckSpecRefs(root)
	if err != nil {
		t.Fatal(err)
	}
	// 正向：存在的裸文件名一个都不能被报出来（要么解析成功，要么进 problems 但不是 path-ref）
	for _, tok := range []string{"prd.md", "index.md", "config.yaml", "task.json"} {
		if got := findProblems(problems, RefKindPath, tok); len(got) != 0 {
			t.Errorf("存在的裸文件名 %q 不该报 path-ref: %+v", tok, got)
		}
	}
	// 反向验证（R6）：不存在的裸文件名必须报**真错误**，不得被静默跳过。
	// 规则一旦宽到「裸 .md 就放过」，这条与正例形似，门禁就此失去唯一的价值。
	for _, tok := range []string{"nosuchbare.md", "ghostartifact.json"} {
		if got := findProblems(problems, RefKindPath, tok); len(got) != 1 {
			t.Errorf("不存在的裸文件名 %q 应报 1 条 path-ref，实际: %+v", tok, problems)
		}
	}
}

// 收窄 domainLeadRe 不能把**裸域名**放进检查管线：`golang.org` / `example.com` 仍
// 该被滤掉——它们的真后缀（`.org` / `.com`）不在文档后缀表内，由 specBareExt 拦下。
func TestBareDomainStillFiltered(t *testing.T) {
	for _, tok := range []string{"golang.org", "example.com", "modernc.org"} {
		if pathLikeToken(tok) {
			t.Errorf("%q 是裸域名，不该进入检查管线", tok)
		}
	}
	for _, tok := range []string{"golang.org/x/sys", "modernc.org/sqlite"} {
		if pathLikeToken(tok) {
			t.Errorf("%q 是模块路径，不该进入检查管线", tok)
		}
	}
	for _, tok := range []string{"prd.md", "index.md", "config.yaml", "task.json", "nosuchbare.md"} {
		if !pathLikeToken(tok) {
			t.Errorf("%q 是文档后缀裸文件名，应进入检查管线", tok)
		}
	}
}

// req:consistency#check-command-surface 的去重契约：index 表里已报告的断链，
// 正文扫描不重复报——两侧键必须同量纲（都按仓库根解析成绝对路径）。
//
// 旧实现写侧是仓库根**相对**路径、读侧是 spec 文件目录**绝对**路径，量纲不同、
// 键永不相等，去重意图从不生效：同一条断链在 index 表与正文各报一次。
//
// index.md 的表格行本身也是正文，`pathTokensInLine` 会把 `[ghost](./ghost.md)`
// 抽成 `./ghost.md` token，故这条断链天然同时出现在 index-ref 与正文扫描里。
func TestIndexRefDedupesBodyScan(t *testing.T) {
	root := writeCheckFixture(t)
	problems, err := CheckSpecRefs(root)
	if err != nil {
		t.Fatal(err)
	}
	if got := findProblems(problems, RefKindIndex, ".specrune/spec/backend/ghost.md"); len(got) != 1 {
		t.Fatalf("ghost.md 应报 1 条 index-ref，实际: %+v", got)
	}
	if got := findProblems(problems, RefKindPath, "./ghost.md"); len(got) != 0 {
		t.Fatalf("index 表已报告的断链不应在正文重复报，实际: %+v", got)
	}
	// 别的断链仍照常报：夹具里 .agents/notes/... 只出现在正文，必须报。
	if got := findProblems(problems, RefKindPath, ".agents/notes/implemented/architecture/2026-09-23-x.md"); len(got) != 1 {
		t.Fatalf("别的断链仍应报 1 条 path-ref，实际: %+v", got)
	}
}

func TestCheckSpecRefsClean(t *testing.T) {
	root := writeCheckFixture(t)
	// 修掉三处悬空：删 ghost 行、改 req:scope#milestones 为 req:engineering#go-engineering-constraints、去掉笔记引用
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
	rewrite(".specrune/spec/backend/index.md", "| [ghost](./ghost.md) | 不存在 |\n", "")
	rewrite(".specrune/spec/backend/error-handling.md", "编号 req:scope#milestones 尚不存在", "编号 req:engineering#go-engineering-constraints 已存在")
	rewrite(".specrune/spec/backend/error-handling.md",
		"笔记在 `.agents/notes/implemented/architecture/2026-09-23-x.md`。\n", "")
	problems, err := CheckSpecRefs(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) != 0 {
		t.Fatalf("干净夹具应零问题，实际: %+v", problems)
	}
}

// req:consistency#example-classification-exit-code 的分类判据必须**窄**：占位符被替换成真实名字之后，token 要能自动回到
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
	mustWrite("core/internal/specrune/scaffold.go", "package specrune\n")

	// 判据⑤（运行期产物）要读 gitignore，而本夹具**刻意不放 .gitignore**：
	// 于是该判据在这条用例里恒不命中，用例只覆盖前四条。
	ignore := disk.NewGitIgnoreChecker(root)
	ex := func(specDir, tok string) bool {
		_, ok := pathExampleReason(root, specDir, tok, ignore)
		return ok
	}
	real := func(specDir, tok string) bool {
		return resolveSpecRef(root, specDir, tok) || !ex(specDir, tok)
	}

	// 正例：四条判据各自命中
	for _, tok := range []string{
		"archive/<YYYY-MM>/",  // ① 占位标记
		"feature/<主题>",        // ① 占位标记
		"</workflow-state>",   // ① 占位标记
		"~/.codex/sessions/a", // ② 机器本地路径
		"$XDG_DATA_HOME/opencode",
		"os/exec",                                // ③ Go 包路径
		"x/sys",                                  // ③ golang.org/x 简写
		"core/internal/specrune/scaffold.go:283", // ④ 行号锚点，基路径可解析
	} {
		if !ex(root, tok) {
			t.Errorf("%q 应归为示例，实际仍是真错误", tok)
		}
	}

	// 负例：与正例形似的真错误。**反向验证**——每一条都必须仍被报为错误。
	for _, tok := range []string{
		"archive/2099-99/",                    // 占位符被替换成真实名字
		"archive/",                            // 目录形态不走 Go 包路径判据
		"os/exec.go",                          // 有扩展名 = 文件引用，不是包路径
		"internal/daemon",                     // internal 刻意不在标准库表内
		"core/internal/specrune/ghost.go:283", // 锚点基路径解析不出
		"ipc/ghost.go",                        // 首段不是标准包名的普通错路径
		"mem/ghost.go",                        // 同上，形式更接近包路径
	} {
		if !real(root, tok) {
			t.Errorf("%q 是真错误却被当示例放过（规则太宽）", tok)
		}
	}
}

// req:consistency#example-classification-exit-code 的端到端契约：示例进 problems 且标 path-example，真错误仍是 path-ref，
// 两者互不串味。
func TestCheckSpecRefsSeparatesExamplesFromRealErrors(t *testing.T) {
	root := writeCheckFixture(t)
	p := filepath.Join(root, ".specrune", "spec", "backend", "error-handling.md")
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

// runartifactFixture 给 writeCheckFixture 补上 `.specrune/.gitignore` 与引用运行期
// 目录的规格文件。返回三个运行期目录引用的 token（覆盖两种写法：以仓库根为基准
// 的 `.specrune/.state/`，与以 `.specrune/` 为基准的 `.state/`）。
func runtimeArtifactFixture(t *testing.T) (string, []string) {
	t.Helper()
	root := writeCheckFixture(t)
	writeSpecFile(t, root, ".specrune/.gitignore", ".developer\n.runtime/\n.state/\n")
	toks := []string{
		".specrune/.state/",
		".specrune/.state/snapshots/",
		".state/",
	}
	var b strings.Builder
	b.WriteString("# 运行期目录\n\n快照写 ")
	for i, tok := range toks {
		if i > 0 {
			b.WriteString("；索引在 ")
		}
		b.WriteString("`" + tok + "`")
	}
	b.WriteString("。\n")
	writeSpecFile(t, root, ".specrune/spec/backend/runtime-artifact.md", b.String())
	return root, toks
}

// req:consistency#example-classification-exit-code 判据⑤：gitignored 的运行期命名空间在**尚未创建**时归为 path-example。
//
// 这是新鲜 clone 上 `spec check` 退 1 的那 14 条引用的形态：规格陈述的是
// 「工具运行时写在哪」，形态合法、路径真实，只是还没被创建。
func TestRuntimeArtifactRefIsExample(t *testing.T) {
	root, toks := runtimeArtifactFixture(t)
	problems, err := CheckSpecRefs(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, tok := range toks {
		got := findProblems(problems, RefKindPathExample, tok)
		if len(got) != 1 {
			t.Errorf("%q 应报 1 条 path-example，实际: %+v", tok, got)
			continue
		}
		if !IsExampleRef(got[0]) {
			t.Errorf("IsExampleRef 对 %q 应为真: %+v", tok, got[0])
		}
		// R3：归类理由必须逐条可审计，不能只给一个 kind。
		for _, want := range []string{"gitignore", ".specrune/.gitignore", "当前不存在"} {
			if !strings.Contains(got[0].Message, want) {
				t.Errorf("%q 的 message 必须含 %q，实际 %q", tok, want, got[0].Message)
			}
		}
		if n := findProblems(problems, RefKindPath, tok); len(n) != 0 {
			t.Errorf("%q 不该再报真错误: %+v", tok, n)
		}
	}
}

// req:consistency#example-classification-exit-code 判据⑤的反向验证：规则一旦放宽，下列 token 会被一起放过，而它们全是真错误。
//
// 覆盖的是**文件型规则**（无尾斜杠）圈住的单个文件：`generated.md` 与
// `ghost.go` 都是「被误加进 .gitignore 的源文件」这一形态——它们不是运行期命名
// 空间，缺失就是写错了引用。
//
// **`.specrune/.developer` 刻意测不了**：它压根进不了检查管线——
// `filepath.Ext(".specrune/.developer")` 返回 `.developer`，不在 `specKnownExt` 内，
// 于是 `pathLikeToken` 直接判否。所以「`.developer` 缺失要报真错误」这条要求在
// 当前 token 过滤规则下**不可能被构造出来**（详见任务报告）。文件型规则的判据
// 只能拿别的 token 来钉。
//
// **刻意不覆盖**：`core/generated/` 这类**目录型**规则圈住的源目录也会被归为
// 示例（祖先目录被忽略即整条路径被忽略）。要收窄它只能靠「这条规则是不是由
// 工具生成」的判据，而那需要硬编码目录名——R4 明确禁止，而新加目录正是最需要
// 豁免的那一类。这里记下这条已知边界，而不是写一条用例把它当成期望行为。
func TestRuntimeArtifactRuleIsNarrow(t *testing.T) {
	root, _ := runtimeArtifactFixture(t)
	// 文件型规则：`.specrune/` 层的 `generated.md`，与根层的 `ghost.go`
	writeSpecFile(t, root, ".gitignore", "ghost.go\n")
	writeSpecFile(t, root, ".specrune/.gitignore", ".developer\n.runtime/\n.state/\ngenerated.md\n")
	writeSpecFile(t, root, ".specrune/spec/backend/runtime-artifact.md",
		"# 反例\n\n缺失的源文件 `.specrune/generated.md` 与 `ipc/ghost.go` 都要报。\n")

	problems, err := CheckSpecRefs(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, tok := range []string{".specrune/generated.md", "ipc/ghost.go"} {
		if got := findProblems(problems, RefKindPath, tok); len(got) != 1 {
			t.Errorf("%q 是真错误，应报 1 条 path-ref，实际: %+v", tok, got)
		}
		if got := findProblems(problems, RefKindPathExample, tok); len(got) != 0 {
			t.Errorf("%q 不该被归为示例（文件型 gitignore 规则）: %+v", tok, got)
		}
	}
}

// 「当前不存在」这一半是承重的：gitignored 目录**存在**时判据⑤不得命中。
//
// 这条用例守的是判据自身的契约，而不是 CLI 流程——`CheckSpecRefs` 里
// `pathExampleReason` 只在 `resolveSpecRef` 失败后才被调用，所以 CLI 路径上
// 「不存在」已被上游蕴含。把 `runtimeArtifactReason` 里的 pathExists 判断删掉
// （退化成「gitignored 就算」），本用例**必须红在这条断言上**。
func TestRuntimeArtifactRuleRequiresCurrentAbsence(t *testing.T) {
	root, _ := runtimeArtifactFixture(t)
	specDir := filepath.Join(root, ".specrune", "spec", "backend")
	ignore := disk.NewGitIgnoreChecker(root)
	runtimeDir := filepath.Join(root, ".specrune", ".state", "snapshots")
	if err := os.MkdirAll(runtimeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, ok := pathExampleReason(root, specDir, ".specrune/.state/", ignore); ok {
		t.Error(".specrune/.state/ 已存在时不该归为示例（「当前不存在」这一半失效）")
	}
	if err := os.RemoveAll(filepath.Join(root, ".specrune", ".state")); err != nil {
		t.Fatal(err)
	}
	reason, ok := pathExampleReason(root, specDir, ".specrune/.state/", ignore)
	if !ok {
		t.Fatal(".specrune/.state/ 不存在且被 gitignore 覆盖，应归为示例")
	}
	if !strings.Contains(reason, "gitignore") {
		t.Errorf("message 必须给出具体理由，实际 %q", reason)
	}
}

// 判据⑤的 `dirShaped` 约束：**不带尾斜杠的 token 不享受目录型规则的豁免**。
//
// git 的目录型规则只圈目录——把 `foo2` 建成**文件**后 `git check-ignore` 退出码
// 为 1（实测）。token 不带尾斜杠时静态无从区分它引的是目录还是同名文件，
// 于是取「不豁免」这一侧。
//
// 这条也是判据「窄到可证伪」的守门石：豁免条件若只看「被目录型规则圈住」，
// `docs/probe` 会被 `.gitignore` 里的 `probe/` 放过，而它是一个真错误。
func TestRuntimeArtifactRuleNeedsDirShapedToken(t *testing.T) {
	root := writeCheckFixture(t)
	writeSpecFile(t, root, ".gitignore", "probe/\n")
	writeSpecFile(t, root, ".specrune/spec/backend/dirshaped.md",
		"# 目录形态\n\n带尾斜杠的 `.specrune/probe/` 是运行期命名空间，"+
			"不带尾斜杠的 `.specrune/probe` 不是。\n")

	problems, err := CheckSpecRefs(root)
	if err != nil {
		t.Fatal(err)
	}
	if got := findProblems(problems, RefKindPathExample, ".specrune/probe/"); len(got) != 1 {
		t.Errorf("带尾斜杠的 `.specrune/probe/` 应归为示例，实际: %+v", got)
	}
	if got := findProblems(problems, RefKindPath, ".specrune/probe"); len(got) != 1 {
		t.Errorf("不带尾斜杠的 `.specrune/probe` 应报真错误，实际: %+v", got)
	}
	if got := findProblems(problems, RefKindPathExample, ".specrune/probe"); len(got) != 0 {
		t.Errorf("`.specrune/probe` 不该被归为示例（token 非目录形态）: %+v", got)
	}
}

// 判据⑤必须走**整条**基准链，不是一个基准。
//
// 夹具刻意把规格放在 `.specrune/spec/backend/`（基准链第 0 环），规则写成
// **锚定**形态 `/.state/`（相对 `.specrune/` 锚定）。锚定是关键：
// 无锚点规则（`.state/`，本仓真实写法）按任意层级匹配，于是**第一个**基准
// `.specrune/spec/backend/` join 出的 `.state` 也照样命中——只试一个基准的
// 实现在无锚点规则下看不出差别，这条用例也就白写。锚定规则把「必须换基准才能
// 查到」变成可观测的差别。
//
// 反向的另一头也钉住：`.specrune/.state/` 只在仓库根基准下匹配锚定规则，
// 第一个基准 join 出的 `.specrune/spec/backend/.specrune/.state` 匹配不上。
func TestRuntimeArtifactRuleWalksWholeBaseChain(t *testing.T) {
	root := writeCheckFixture(t)
	writeSpecFile(t, root, ".specrune/.gitignore", "/.state/\n")
	specDir := filepath.Join(root, ".specrune", "spec", "backend")
	ignore := disk.NewGitIgnoreChecker(root)

	// 经 `.specrune/` 基准（基准链第 4 环）才匹配锚定规则
	if _, ok := pathExampleReason(root, specDir, ".state/", ignore); !ok {
		t.Error(".state/ 经 `.specrune/` 基准可解析为被忽略的运行期目录，应归为示例")
	}
	// 经仓库根基准匹配；第 0 环 join 出的深路径匹配不上
	if _, ok := pathExampleReason(root, specDir, ".specrune/.state/", ignore); !ok {
		t.Error(".specrune/.state/ 经仓库根基准可解析，应归为示例")
	}
	// 无锚点规则下同样成立（本仓真实形态）
	root2 := writeCheckFixture(t)
	writeSpecFile(t, root2, ".specrune/.gitignore", ".state/\n")
	if _, ok := pathExampleReason(root2, specDir, ".state/", disk.NewGitIgnoreChecker(root2)); !ok {
		t.Error("无锚点规则 `.state/` 下也应归为示例")
	}
}

// R4 / AC5 的反向验证：判据读的是**实际生效的忽略规则**，不是查表。
//
// 上半段证明「新加一条 gitignore 规则即自动覆盖」——同一个 token 在规则存在时
// 归示例、规则不存在时报真错误，差别只来自规则文本。下半段证明多层读取：仓库根
// 与 `.specrune/spec/backend/` 两层的规则都生效。硬编码 `.state` 字面量的
// 实现会在上半段整体失效。
func TestGitIgnoreRuleIsReadNotHardcoded(t *testing.T) {
	root := writeCheckFixture(t)
	const probe = ".specrune/probe-scratch/notes.json"
	writeSpecFile(t, root, ".specrune/spec/backend/probe.md",
		"# 探针\n\n运行期目录 `"+probe+"` 不存在。\n")

	problems, err := CheckSpecRefs(root)
	if err != nil {
		t.Fatal(err)
	}
	if got := findProblems(problems, RefKindPath, probe); len(got) != 1 {
		t.Fatalf("没有 gitignore 规则时 %q 应报真错误，实际: %+v", probe, got)
	}

	// 临时加一条从未出现在本仓任何 .gitignore 里的规则
	writeSpecFile(t, root, ".specrune/.gitignore", "probe-scratch/\n")
	problems, err = CheckSpecRefs(root)
	if err != nil {
		t.Fatal(err)
	}
	if got := findProblems(problems, RefKindPathExample, probe); len(got) != 1 {
		t.Fatalf("加了 gitignore 规则后 %q 应自动归示例，实际: %+v", probe, got)
	}
	if got := findProblems(problems, RefKindPath, probe); len(got) != 0 {
		t.Fatalf("%q 不该再报真错误: %+v", probe, got)
	}

	writeSpecFile(t, root, ".gitignore", "rootprobe/\n")
	writeSpecFile(t, root, ".specrune/spec/backend/.gitignore", "layerprobe/\n")
	writeSpecFile(t, root, ".specrune/spec/backend/probe.md",
		"# 探针\n\n运行期目录 "+probe+"、`rootprobe/cache.md`"+
			"、`.specrune/spec/backend/layerprobe/x.md` 都不存在。\n")
	problems, err = CheckSpecRefs(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, tok := range []string{"rootprobe/cache.md", ".specrune/spec/backend/layerprobe/x.md"} {
		if got := findProblems(problems, RefKindPathExample, tok); len(got) != 1 {
			t.Errorf("多层 gitignore 规则应让 %q 归示例，实际: %+v", tok, got)
		}
	}
}

// 跨层锚点解析：req:<layer>/<file>#<slug> 在 `.specrune/spec/<layer>/<file>.md` 里找
// `{#slug}`——层名取自 token 前缀。这是 backend 内部引用形态
// `req:backend/<file>#<slug>` 能被闸门校验的前提。
//
// **先补负例**：backend 层的悬空锚点必须报 anchor-ref；存在的不得报。
// 单层化：不带层前缀的 <file> 直接命中根目录散文（spec/<file>.md）——
// 带层前缀的历史写法先在子目录找，找不到再回退根目录。
func TestBackendLayerAnchorResolves(t *testing.T) {
	root := writeCheckFixture(t)
	writeSpecFile(t, root, ".specrune/spec/backend/anchor-fixture.md",
		"# 锚点夹具\n\n## 存在的节 {#anchor-existing}\n\n"+
			"存在：req:backend/anchor-fixture#anchor-existing。\n"+
			"悬空：req:backend/anchor-fixture#anchor-ghost。\n"+
			"裸名回退到根目录：req:architecture#architecture。\n"+
			"穿越：req:backend/../architecture#architecture。\n")
	// 锚点形态反例：`{#slug}` 出现在**散文**里不算锚点——否则任何提到过该字面量的
	// 文件都会让悬空引用静默通过（`strings.Contains` 时代的洞）。
	writeSpecFile(t, root, ".specrune/spec/backend/prose-anchor.md",
		"# 散文锚点夹具\n\n正文提到 `{#prose-only}` 这个字面量，但它不在标题行上。\n\n"+
			"引用：req:backend/prose-anchor#prose-only。\n")

	problems, err := CheckSpecRefs(root)
	if err != nil {
		t.Fatal(err)
	}
	if got := findProblems(problems, RefKindAnchor, "req:backend/anchor-fixture#anchor-ghost"); len(got) != 1 {
		t.Fatalf("backend 层悬空锚点应报 1 条 anchor-ref，实际: %+v", problems)
	}
	if got := findProblems(problems, RefKindAnchor, "req:backend/anchor-fixture#anchor-existing"); len(got) != 0 {
		t.Fatalf("存在的 backend 层锚点不应报: %+v", got)
	}
	if got := findProblems(problems, RefKindAnchor, "req:architecture#architecture"); len(got) != 0 {
		t.Fatalf("无层前缀的 req:architecture#architecture 应命中根目录散文（不能被报为悬空），实际: %+v", problems)
	}
	// 路径穿越防御：带 `..` 的段必须被拒。夹具里 requirements/architecture.md 真实存在
	// 且带 {#architecture}——若防御失效，这条会借 `..` 穿越静默解析成功而不报，正是要钉住的。
	if got := findProblems(problems, RefKindAnchor, "req:backend/../architecture#architecture"); len(got) != 1 {
		t.Fatalf("带 `..` 的穿越引用必须被拒（报 anchor-ref），实际: %+v", problems)
	}
	if got := findProblems(problems, RefKindAnchor, "req:backend/prose-anchor#prose-only"); len(got) != 1 {
		t.Fatalf("散文里的 {#slug} 不算锚点（应报 1 条 anchor-ref），实际: %+v", problems)
	}
}

// 锚点重复声明（req:consistency#anchor-duplicate）：同一文件里同一 `{#slug}` 写了两遍即报红。
//
// 负例优先：**重复声明的文件仍然能解析**，所以 anchor-ref 全绿——这正是它需要独立成类的原因。
// 正向断言必须证明「只报重复、不误报散文提及或围栏内的伪标题」。
func TestDuplicateAnchorsReported(t *testing.T) {
	root := writeCheckFixture(t)
	writeSpecFile(t, root, ".specrune/spec/dup.md",
		"# 重复锚点\n\n"+
			"## 第一份 {#twin}\n\n正文 A。\n\n"+
			"## 第二份 {#twin}\n\n正文 B。\n\n"+
			"## 散文提及\n\n这里提到 `{#twin}` 两次 `{#twin}`，不是标题行。\n\n"+
			"```text\n## 围栏里的伪标题 {#twin}\n```\n")

	problems, err := CheckSpecRefs(root)
	if err != nil {
		t.Fatal(err)
	}
	dups := []RefProblem{}
	for _, p := range problems {
		if p.Kind == RefKindAnchorDuplicate {
			dups = append(dups, p)
		}
	}
	if len(dups) != 1 {
		t.Fatalf("应只报 1 条 anchor-duplicate（散文提及与围栏伪标题不算），实际 %d 条: %+v", len(dups), dups)
	}
	if dups[0].Ref != "{#twin}" {
		t.Errorf("Ref 应为 {#twin}，实际 %q", dups[0].Ref)
	}
	if dups[0].Line != 7 {
		t.Errorf("应报在第二次出现的行（7），实际 L%d", dups[0].Line)
	}
	if !strings.Contains(dups[0].Message, "第 3 行") {
		t.Errorf("message 应给出首次声明行号（第 3 行），实际 %q", dups[0].Message)
	}
	// 重复声明不影响解析：引用它不产生 anchor-ref。这条钉住「为什么需要独立成类」。
	// 只看 dup.md 自己的问题——夹具里另有既有的悬空引用，与本用例无关。
	for _, p := range problems {
		if p.Kind == RefKindAnchor && strings.Contains(p.SpecPath, "dup.md") {
			t.Errorf("重复声明不应导致 anchor-ref，实际: %+v", p)
		}
	}
}

// 裸行号闸门（req:spec-assertion#spec-assertion-noline）：正文反引号内的 `*.go:N` 报为
// line-anchor，**警告级不计退出码**。
//
// 正向（必须报）覆盖三种行号锚形态；反向（不得报）覆盖围栏内的代码片段——围栏里是
// 引用它的原文，逐行改它的行号没有意义，报它只会制造一片假警告。
func TestLineAnchorDetection(t *testing.T) {
	root := writeCheckFixture(t)
	writeSpecFile(t, root, ".specrune/spec/lineanchor.md",
		"# 行号引用\n\n"+
			"单行见 `core/internal/ipc/frame.go:24`，区间见 `a.go:10-12`，表见 `b.go:139/152`。\n"+
			"围栏里的原文不算：\n\n"+
			"```go\n// 见 frame.go:24\n```\n"+
			"非行号形态不算：`frame.go` 与 `frame.go:x`。\n")

	problems, err := CheckSpecRefs(root)
	if err != nil {
		t.Fatal(err)
	}
	var got []RefProblem
	for _, p := range problems {
		if p.Kind == RefKindLineAnchor {
			got = append(got, p)
		}
	}
	want := []string{"core/internal/ipc/frame.go:24", "a.go:10-12", "b.go:139/152"}
	if len(got) != len(want) {
		t.Fatalf("应只报 %d 条 line-anchor，实际 %d 条: %+v", len(want), len(got), got)
	}
	for i, ref := range want {
		if got[i].Ref != ref {
			t.Errorf("第 %d 条应为 %q，实际 %q", i, ref, got[i].Ref)
		}
		// 警告级：不计退出码，必须被 IsExampleRef 认作可豁免。
		if !IsExampleRef(got[i]) {
			t.Errorf("line-anchor 必须计入警告级（IsExampleRef），否则退出码会被它打红: %+v", got[i])
		}
		// 处置必须可执行：只说「行号不好」而不说改什么，读者只能自己发明写法。
		for _, sub := range []string{"符号", "has-symbol"} {
			if !strings.Contains(got[i].Message, sub) {
				t.Errorf("message 必须指明替代写法（缺 %q）: %q", sub, got[i].Message)
			}
		}
		if got[i].Line <= 0 {
			t.Errorf("必须能定位到行，实际 line=%d", got[i].Line)
		}
	}
}

// 退役块体积预算（req:spec-health#retired-budget）：超阈值报警告级问题，不计退出码。
//
// 负例优先：**误报比漏报更贵**——一条「该清了」的假警报会让整个信号失去可信度。
// 本用例钉住三次真实误判的形态：正文引用带「已废弃」字样的真实输出、活文档里的
// `> 已废弃…见 X` 指路句、标题含「已废弃」但整节是现行契约。
func TestRetiredBudgetDetection(t *testing.T) {
	root := writeCheckFixture(t)

	// 1) 真退役块：标题含关键词，块内只有一行指针。
	var over strings.Builder
	over.WriteString("# 超标\n\n")
	over.WriteString("## 已退役：旧机制 {#old-thing-retired}\n\n见 req:retired-budget#live-thing。\n\n")
	// 2) 现役块，但正文用 `>` 引用了一段**真实输出**，输出里带「已废弃」字样。
	over.WriteString("## 自查命令 {#live-thing}\n\n```text\n$ rg 已废弃\n其中 3 行已废弃\n```\n\n")
	// 3) 现役块，正文有 `> 已废弃…见 X` 这种指路句（不是 `> 已被`）。
	over.WriteString("## 写侧 {#live-write-side}\n\n> 已废弃的写法见上文。\n\n正常内容若干行。\n")
	writeSpecFile(t, root, ".specrune/spec/over.md", over.String())

	problems, err := CheckSpecRefs(root)
	if err != nil {
		t.Fatal(err)
	}
	got := []RefProblem{}
	for _, p := range problems {
		if p.Kind == RefKindRetiredBudget {
			got = append(got, p)
		}
	}
	if len(got) != 1 {
		t.Fatalf("应只报 1 条 retired-budget（只有 over.md 超标），实际 %d 条: %+v", len(got), got)
	}
	if !strings.Contains(got[0].SpecPath, "over.md") {
		t.Errorf("应报 over.md，实际 %s", got[0].SpecPath)
	}
	// 警告级：不计退出码，必须被 IsExampleRef 认作可豁免。
	if !IsExampleRef(got[0]) {
		t.Errorf("retired-budget 必须计入警告级（IsExampleRef），否则退出码会被它打红")
	}
}

// 同一口径下，正常文件（退役块占比很低）不得报警。
func TestRetiredBudgetSilentBelowThreshold(t *testing.T) {
	root := writeCheckFixture(t)
	var b strings.Builder
	b.WriteString("# 正常\n\n## 现役契约 {#alive}\n\n")
	for range 40 {
		b.WriteString("一行活文档内容。\n")
	}
	b.WriteString("\n### 已退役：小的 {#tiny-retired}\n\n见 req:consistency#anchor-duplicate。\n")
	writeSpecFile(t, root, ".specrune/spec/fine.md", b.String())

	problems, err := CheckSpecRefs(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range problems {
		if p.Kind == RefKindRetiredBudget {
			t.Errorf("占比远低于阈值不该报警，实际: %+v", p)
		}
	}
}

// 标题行可并列多个锚点：墓碑块（正文删掉、只剩 slug）把多个退役 slug 挂在同一行，
// 否则「一个 slug 一个标题」会把删正文省下的行又还回去。
//
// 负例优先：散文里提到的 `{#a}-{#b}` 字面量**不是**锚点——规则退回 `strings.Contains`
// 就会让任何提到过该字面量的引用静默通过。
func TestParallelAnchorsOnHeading(t *testing.T) {
	root := writeCheckFixture(t)
	writeSpecFile(t, root, ".specrune/spec/retired.md",
		"# 退役台账\n\n"+
			"## 已退役：X {#retired-a} {#retired-b}\n\n见上节。\n\n"+
			"## 散文提及\n\n正文提到 `{#prose-a} {#prose-b}`，不在标题行上。\n\n"+
			"引用：req:retired#prose-a\n")

	problems, err := CheckSpecRefs(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, ref := range []string{"req:retired#retired-a", "req:retired#retired-b"} {
		if got := findProblems(problems, RefKindAnchor, ref); len(got) != 0 {
			t.Errorf("并列锚点 %s 应可解析，实际报: %+v", ref, got)
		}
	}
	if got := findProblems(problems, RefKindAnchor, "req:retired#prose-a"); len(got) != 1 {
		t.Errorf("散文里提到的 {#prose-a} 不是锚点，引用它必须报红，实际: %+v", problems)
	}
}

// TestCheckSpecRefsDoesNotScanGoComments 锁住产品扫描面：Go 注释里的 req:
// 标记不是 specs --check 的活引用面。把 checkGoSourceAnchors 重新接回
// CheckSpecRefs 会让本测试变红。
func TestCheckSpecRefsDoesNotScanGoComments(t *testing.T) {
	root := writeCheckFixture(t)
	writeSpecFile(t, root, "core/internal/foo/foo.go",
		"package foo\n\n// 悬空：req:scope#go-comment-ghost\n")

	problems, err := CheckSpecRefs(root)
	if err != nil {
		t.Fatal(err)
	}
	if got := findProblems(problems, RefKindAnchor, "req:scope#go-comment-ghost"); len(got) != 0 {
		t.Fatalf("产品 specs --check 不得扫描 Go 注释，实际报: %+v", got)
	}
}

// 本仓库测试专用：Go 注释扫描覆盖**整行 `//`、行尾 `//` 与块 `/* … */`** 三种形态，
// 而**字符串 / 原始字符串字面量里的 `req:` 不是活引用**（夹具数据）。
// 它不属于产品 specs --check：下游项目不假设使用 Go，也不假设注释里写 req:。
//
// 负例优先：字符串字面量里的悬空引用与正例形似，规则一旦退回「扫全行」就会
// 把它们一起当活引用——后端测试消息、帮助文本 raw string 里大量存在这类字面量。
func TestGoCommentScanningCoversBlockAndTrailing(t *testing.T) {
	root := writeCheckFixture(t)
	src := "package foo\n" +
		"\n" +
		"// 整行存在：req:architecture#architecture。\n" +
		"// 整行悬空：req:scope#ghost-line\n" +
		"var A = 1 // 行尾悬空：req:scope#ghost-trailing\n" +
		"\n" +
		"/*\n" +
		"块注释悬空：req:scope#ghost-block\n" +
		"*/\n" +
		"\n" +
		"var B = \"req:scope#ghost-string\"\n" +
		"var C = `req:scope#ghost-raw`\n"
	writeSpecFile(t, root, "core/internal/foo/foo.go", src)

	problems := checkGoSourceAnchorsInRoot(root, "core")
	// 整行、行尾、块注释里的悬空引用都必须在闸门内。
	for _, ref := range []string{
		"req:scope#ghost-line",
		"req:scope#ghost-trailing",
		"req:scope#ghost-block",
	} {
		if got := findProblems(problems, RefKindAnchor, ref); len(got) != 1 {
			t.Errorf("%q 是活引用（注释），应报 1 条 anchor-ref，实际: %+v", ref, got)
		}
	}
	// 块注释可跨行：命中行号是块内那一行（第 8 行），不是注释起始行（第 7 行）。
	if got := findProblems(problems, RefKindAnchor, "req:scope#ghost-block"); len(got) == 1 && got[0].Line != 8 {
		t.Errorf("块注释命中行号应为 8，实际 %d", got[0].Line)
	}
	// 反向验证：字符串 / 原始字符串字面量里的悬空是夹具数据，绝不进活引用面。
	for _, ref := range []string{"req:scope#ghost-string", "req:scope#ghost-raw"} {
		if got := findProblems(problems, RefKindAnchor, ref); len(got) != 0 {
			t.Errorf("%q 在字符串字面量里，不是活引用，不该报: %+v", ref, got)
		}
	}
	if got := findProblems(problems, RefKindAnchor, "req:architecture#architecture"); len(got) != 0 {
		t.Errorf("存在的锚点不该报: %+v", got)
	}
}

// req:consistency#index-orphan：本层 index.md 文件清单未收录的本层 `.md` 报孤儿。
func TestIndexOrphanDetection(t *testing.T) {
	root := t.TempDir()
	writeSpecFile(t, root, ".specrune/config.yaml", "session_auto_commit: false\n")
	writeSpecFile(t, root, ".specrune/spec/backend/index.md",
		"# Backend\n\n## 文件清单 {#file-inventory}\n\n"+
			"| 文件 | 覆盖 |\n|------|------|\n"+
			"| [a](./a.md) | 收录 |\n")
	writeSpecFile(t, root, ".specrune/spec/backend/a.md", "# A\n")
	writeSpecFile(t, root, ".specrune/spec/backend/orphan.md", "# 孤儿\n")
	// 层目录下的子目录（任意子目录）：只判直接子文件，子目录整体排除，不得报。
	writeSpecFile(t, root, ".specrune/spec/backend/notes/x.md", "# 子目录文件\n")

	problems, err := CheckSpecRefs(root)
	if err != nil {
		t.Fatal(err)
	}
	got := findProblems(problems, RefKindIndexOrphan, ".specrune/spec/backend/orphan.md")
	if len(got) != 1 {
		t.Fatalf("孤儿 orphan.md 应报 1 条 index-orphan，实际: %+v", problems)
	}
	if got[0].SpecPath != ".specrune/spec/backend/index.md" {
		t.Errorf("index-orphan 的 SpecPath 应指向 index.md，实际 %q", got[0].SpecPath)
	}
	// 已收录文件、index.md 自身、子目录内文件都不得报。
	for _, ref := range []string{
		".specrune/spec/backend/a.md",
		".specrune/spec/backend/index.md",
		".specrune/spec/backend/notes/x.md",
	} {
		if g := findProblems(problems, RefKindIndexOrphan, ref); len(g) != 0 {
			t.Errorf("%q 不该被报为孤儿: %+v", ref, g)
		}
	}
}

// 干净夹具零孤儿——「只判直接子文件」与「只判已收录清单」两条防误报墙的正面。
func TestIndexOrphanCleanWhenListed(t *testing.T) {
	root := writeCheckFixture(t)
	problems, err := CheckSpecRefs(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range problems {
		if p.Kind == RefKindIndexOrphan {
			t.Errorf("干净夹具不该有 index-orphan，实际: %+v", p)
		}
	}
}

// index 没有同层清单表（本层收录为空）时不判孤儿——避免「没清单 = 全孤儿」的误报。
func TestIndexOrphanSkippedWithoutList(t *testing.T) {
	root := t.TempDir()
	writeSpecFile(t, root, ".specrune/config.yaml", "session_auto_commit: false\n")
	writeSpecFile(t, root, ".specrune/spec/backend/index.md", "# Backend\n\n自由散文，没有文件清单表。\n")
	writeSpecFile(t, root, ".specrune/spec/backend/lonely.md", "# 无清单层的文件\n")

	problems, err := CheckSpecRefs(root)
	if err != nil {
		t.Fatal(err)
	}
	if got := findProblems(problems, RefKindIndexOrphan, ".specrune/spec/backend/lonely.md"); len(got) != 0 {
		t.Errorf("index 无文件清单时不得判孤儿，实际: %+v", got)
	}
}

// req:consistency#index-orphan：`文件清单` 表头必须被 parseIndexRefs 认出来。
//
// backend/index.md 用的是中文标题 `## 文件清单 {#file-inventory}`，不带
// `index`/`指南`/`guidelines` 任何一个词。漏认它会让该层 IndexRefs 恒为空——
// index-ref 与孤儿检测双双静默失效。本用例直接钉住 parseIndexRefs 的识别面。
func TestParseIndexRefsRecognizesFileInventory(t *testing.T) {
	refs := parseIndexRefs(".specrune/spec/backend/index.md",
		"# Backend\n\n## 文件清单 {#file-inventory}\n\n"+
			"| 文件 | 覆盖 |\n|------|------|\n"+
			"| [a](./a.md) | 甲 |\n| [b](./b.md) | 乙 |\n")
	if len(refs) != 2 ||
		refs[0] != ".specrune/spec/backend/a.md" || refs[1] != ".specrune/spec/backend/b.md" {
		t.Fatalf("`文件清单` 标题下的两个链接都应被解析，实际: %v", refs)
	}
}

// req:consistency#index-orphan：清单表靠**结构**识别，标题文字不参与判定。
//
// `## Available Guides` 是 guides/index.md 的真实标题，却不在旧的关键词白名单里，
// 整层孤儿检测因此静默失效。本用例是该事故的回归锚：标题换了也必须解析出清单。
func TestParseIndexRefsStructuralCriterion(t *testing.T) {
	refs := parseIndexRefs(".specrune/spec/guides/index.md",
		"# Thinking Guides\n\n## Available Guides\n\n"+
			"| Guide | Purpose |\n|-------|---------|\n"+
			"| [Reuse](./reuse.md) | 复用 |\n| [Cross](cross.md) | 跨层 |\n")
	want := []string{".specrune/spec/guides/cross.md", ".specrune/spec/guides/reuse.md"}
	if !slices.Equal(refs, want) {
		t.Fatalf("`## Available Guides` 下的同层表应解析出 %v，实际: %v", want, refs)
	}
}

// 任意中性标题都成立——判据是结构，不是词表。标题换个与清单无关的说法，
// 行为必须一模一样；否则下次再来一个 `## 参考` 就是第三次静默失效。
func TestParseIndexRefsNeutralHeading(t *testing.T) {
	refs := parseIndexRefs(".specrune/spec/backend/index.md",
		"# Backend\n\n## 参考\n\n| 文件 | 说明 |\n|---|---|\n| [a](./a.md) | 甲 |\n")
	if !slices.Equal(refs, []string{".specrune/spec/backend/a.md"}) {
		t.Fatalf("中性标题下同层表应解析出 a.md，实际: %v", refs)
	}
}

// 本层收录只认同目录目标：子目录、上层、绝对路径、外链都不是「本层收录」。
// 同时钉住两件事：收录面必须窄（否则会把子目录文件误报成孤儿），
// index-ref 的引用面必须宽（清单里指向别处的断链仍要报）。
func TestIndexListOnlySameDirTargets(t *testing.T) {
	body := "# Backend\n\n## Guidelines Index\n\n| 文件 | 说明 |\n|---|---|\n" +
		"| [同层](./a.md) | 收 |\n" +
		"| [裸名](b.md) | 收 |\n" +
		"| [子目录](./sub/c.md) | 不收 |\n" +
		"| [上层](../d.md) | 不收 |\n" +
		"| [绝对](/e.md) | 不收 |\n" +
		"| [外链](https://example.com/f.md) | 不收 |\n"
	want := []string{".specrune/spec/backend/a.md", ".specrune/spec/backend/b.md"}
	if refs := parseIndexList(".specrune/spec/backend/index.md", body); !slices.Equal(refs, want) {
		t.Fatalf("本层收录应只有 %v，实际: %v", want, refs)
	}
	refs := parseIndexRefs(".specrune/spec/backend/index.md", body)
	for _, ref := range []string{".specrune/spec/backend/sub/c.md", ".specrune/spec/d.md"} {
		if !slices.Contains(refs, ref) {
			t.Errorf("index-ref 仍应覆盖 %q（断链要报），实际: %v", ref, refs)
		}
	}
	for _, ref := range []string{"/e.md", "https://example.com/f.md"} {
		if slices.Contains(refs, ref) {
			t.Errorf("绝对路径与外链不该进 index-ref，实际: %v", refs)
		}
	}
}

// 清单行里的链接写法变体不得改变「是否已收录」：`./a.md#sec`（带锚点）、
// `././a.md`、`sub/../a.md` 指向的都是本层的 a.md。按字面判会把已收录的文件
// 报成 index-orphan——对用户是纯噪音，且会把表里的锚点写法一并判失效。
func TestIndexListToleratesLinkVariants(t *testing.T) {
	body := "# Backend\n\n## 文件清单\n\n| 文件 | 说明 |\n|---|---|\n" +
		"| [带锚点](./with-anchor.md#sec) | 甲 |\n" +
		"| [冗余点](././redundant.md) | 乙 |\n" +
		"| [回环](sub/../looped.md) | 丙 |\n"
	want := []string{
		".specrune/spec/backend/looped.md",
		".specrune/spec/backend/redundant.md",
		".specrune/spec/backend/with-anchor.md",
	}
	if got := parseIndexList(".specrune/spec/backend/index.md", body); !slices.Equal(got, want) {
		t.Fatalf("三种写法都应算本层收录 %v，实际: %v", want, got)
	}
	if got := parseIndexRefs(".specrune/spec/backend/index.md", body); !slices.Equal(got, want) {
		t.Fatalf("index-ref 侧的引用 %v，实际: %v", want, got)
	}
}

// 围栏代码块里的伪表格不参与识别（req:consistency#fence-state-single-source）：
// 复用的 fenceState 必须真的被这条判据调用，否则围栏里的示例会被当清单。
func TestParseIndexRefsSkipsFencedTable(t *testing.T) {
	refs := parseIndexRefs(".specrune/spec/backend/index.md",
		"# Backend\n\n## Guidelines Index\n\n```\n| [伪](./fake.md) | 围栏内 |\n```\n")
	if len(refs) != 0 {
		t.Fatalf("围栏内的伪表格不得被解析，实际: %v", refs)
	}
}

// 端到端：guides 风格的 index（`## Available Guides`）+ 未收录的兄弟 md 必须报
// `index-orphan`。旧实现在这里退出 0——孤儿检测整层被跳过。
func TestIndexOrphanGuidesStyleIndex(t *testing.T) {
	root := t.TempDir()
	writeSpecFile(t, root, ".specrune/config.yaml", "session_auto_commit: false\n")
	writeSpecFile(t, root, ".specrune/spec/guides/index.md",
		"# Thinking Guides\n\n## Available Guides\n\n"+
			"| Guide | Purpose |\n|-------|---------|\n"+
			"| [Reuse](./code-reuse.md) | 复用 |\n")
	writeSpecFile(t, root, ".specrune/spec/guides/code-reuse.md", "# 复用\n")
	writeSpecFile(t, root, ".specrune/spec/guides/orphan.md", "# 孤儿\n")

	problems, err := CheckSpecRefs(root)
	if err != nil {
		t.Fatal(err)
	}
	got := findProblems(problems, RefKindIndexOrphan, ".specrune/spec/guides/orphan.md")
	if len(got) != 1 {
		t.Fatalf("guides 风格 index 下未收录的 orphan.md 应报 1 条 index-orphan，实际: %+v", problems)
	}
	if got[0].SpecPath != ".specrune/spec/guides/index.md" {
		t.Errorf("SpecPath 应指向 guides/index.md，实际 %q", got[0].SpecPath)
	}
	for _, ref := range []string{".specrune/spec/guides/code-reuse.md", ".specrune/spec/guides/index.md"} {
		if g := findProblems(problems, RefKindIndexOrphan, ref); len(g) != 0 {
			t.Errorf("%q 不该被报为孤儿: %+v", ref, g)
		}
	}
}

// F1：完全扁平的 index（只有 `# 标题` + 表格、没有 `## `）也必须被识别。
//
// 中间版本按 `## ` 切段，扁平 index 里「是否在段内」恒 false，`parseIndexList` 为空，
// 孤儿检测整层静默跳过——与被修的 bug 是同一类失效。判据只认「围栏外连续的 `|` 行」。
func TestIndexOrphanFlatHeadingIndex(t *testing.T) {
	root := t.TempDir()
	writeSpecFile(t, root, ".specrune/config.yaml", "session_auto_commit: false\n")
	writeSpecFile(t, root, ".specrune/spec/backend/index.md",
		"# Backend\n\n| 文件 | 覆盖 |\n|------|------|\n| [a](./a.md) | 甲 |\n")
	writeSpecFile(t, root, ".specrune/spec/backend/a.md", "# A\n")
	writeSpecFile(t, root, ".specrune/spec/backend/orphan.md", "# 孤儿\n")

	problems, err := CheckSpecRefs(root)
	if err != nil {
		t.Fatal(err)
	}
	if got := findProblems(problems, RefKindIndexOrphan, ".specrune/spec/backend/orphan.md"); len(got) != 1 {
		t.Fatalf("扁平 index 下未收录的 orphan.md 应报 1 条 index-orphan，实际: %+v", problems)
	}
}

// F1：只用 `### 文件清单` 分段同样成立——标题层级不参与判定。
func TestIndexOrphanDeepHeadingIndex(t *testing.T) {
	root := t.TempDir()
	writeSpecFile(t, root, ".specrune/config.yaml", "session_auto_commit: false\n")
	writeSpecFile(t, root, ".specrune/spec/backend/index.md",
		"# Backend\n\n### 文件清单\n\n| 文件 | 说明 |\n|---|---|\n| [a](./a.md) | 甲 |\n")
	writeSpecFile(t, root, ".specrune/spec/backend/a.md", "# A\n")
	writeSpecFile(t, root, ".specrune/spec/backend/orphan.md", "# 孤儿\n")

	problems, err := CheckSpecRefs(root)
	if err != nil {
		t.Fatal(err)
	}
	if got := findProblems(problems, RefKindIndexOrphan, ".specrune/spec/backend/orphan.md"); len(got) != 1 {
		t.Fatalf("`###` 分段的 index 下未收录的 orphan.md 应报 1 条 index-orphan，实际: %+v", problems)
	}
}

// F2-1：链接落在第二格（`| 层 | 索引 |` 风格）同样是收录。
//
// 旧实现的行级门只认 `| [`，第二格的链接被滤掉，已收录的文件被报成孤儿。
func TestIndexListSecondCellLink(t *testing.T) {
	root := t.TempDir()
	writeSpecFile(t, root, ".specrune/config.yaml", "session_auto_commit: false\n")
	writeSpecFile(t, root, ".specrune/spec/backend/index.md",
		"# Backend\n\n## Guidelines Index\n\n| 层 | 索引 |\n|---|---|\n| 实现 | [a](./a.md) |\n")
	writeSpecFile(t, root, ".specrune/spec/backend/a.md", "# A\n")
	writeSpecFile(t, root, ".specrune/spec/backend/orphan.md", "# 孤儿\n")

	problems, err := CheckSpecRefs(root)
	if err != nil {
		t.Fatal(err)
	}
	if got := findProblems(problems, RefKindIndexOrphan, ".specrune/spec/backend/a.md"); len(got) != 0 {
		t.Errorf("第二格的链接同样是收录，a.md 不该被报孤儿: %+v", got)
	}
	if got := findProblems(problems, RefKindIndexOrphan, ".specrune/spec/backend/orphan.md"); len(got) != 1 {
		t.Errorf("未收录的 orphan.md 仍应报 1 条 index-orphan，实际: %+v", problems)
	}
}

// F2-2：整张表只指向子目录时 `parseIndexRefs` 仍非空。
//
// 旧实现的段级门要求段内有「本层收录」，只含子目录链接的表整段被丢，index-ref 覆盖面
// 比白名单版本更窄。引用面与收录面是同一次解析的两种投影，不能各用一套门槛。
func TestParseIndexRefsSubdirOnlyTable(t *testing.T) {
	body := "# Backend\n\n## Guidelines Index\n\n| 层 | 索引 |\n|---|---|\n" +
		"| 后端 | [backend](./backend/index.md) |\n"
	want := []string{".specrune/spec/backend/backend/index.md"}
	if got := parseIndexRefs(".specrune/spec/backend/index.md", body); !slices.Equal(got, want) {
		t.Fatalf("只含子目录链接的表仍应进 index-ref，期望 %v，实际: %v", want, got)
	}
	if got := parseIndexList(".specrune/spec/backend/index.md", body); len(got) != 0 {
		t.Fatalf("子目录目标不是本层收录，实际: %v", got)
	}
}

// 孤儿的语义是**可达性**，不是「哪张表是清单表」：某层只要有任何一张表行链接了同层
// `.md`，该层每个直接子文件都必须至少被任一表行链接一次。
//
// 所以「场景导航表列了 nav.md、文件清单表列了 a.md」时，两张表都是「读者能从 index
// 找到这个文件」的证据，nav.md 与 a.md 都不算孤儿；只有两边都没提到的 silent.md 报。
// 这是预期行为（代价：只出现在导航表里的文件不会被催进清单表）。按「哪张表才是权威
// 清单」分类会让这条从「漏报」变成「误报」，两个方向都错过——结构上判不出来。
func TestIndexOrphanReachabilityAcrossTables(t *testing.T) {
	root := t.TempDir()
	writeSpecFile(t, root, ".specrune/config.yaml", "session_auto_commit: false\n")
	writeSpecFile(t, root, ".specrune/spec/backend/index.md",
		"# Backend\n\n## 何时读\n\n| 场景 | 先读 |\n|---|---|\n"+
			"| 导航 | [nav](./nav.md) |\n\n"+
			"## 文件清单\n\n| 文件 | 说明 |\n|---|---|\n"+
			"| [a](./a.md) | 甲 |\n")
	writeSpecFile(t, root, ".specrune/spec/backend/nav.md", "# 导航目标\n")
	writeSpecFile(t, root, ".specrune/spec/backend/a.md", "# A\n")
	writeSpecFile(t, root, ".specrune/spec/backend/silent.md", "# 两边都没提\n")

	problems, err := CheckSpecRefs(root)
	if err != nil {
		t.Fatal(err)
	}
	orphans := findProblems(problems, RefKindIndexOrphan, ".specrune/spec/backend/silent.md")
	if len(orphans) != 1 {
		t.Fatalf("只有两边都没提到的 silent.md 该报孤儿，实际: %+v", problems)
	}
	for _, ref := range []string{".specrune/spec/backend/nav.md", ".specrune/spec/backend/a.md"} {
		if got := findProblems(problems, RefKindIndexOrphan, ref); len(got) != 0 {
			t.Errorf("%q 已被某张表行链接（可达），不该报孤儿: %+v", ref, got)
		}
	}
}

// F11（记录现状，不加判据）：缩进代码块在本仓围栏口径里**不是**围栏
// （req:consistency#fence-state-single-source 只管 ``` / ~~~），所以 4 空格缩进块里的
// 示例表格会被当成表。这是已知边界，以围栏口径为准——不为它加第二套缩进状态机，
// 否则「表 = 围栏外连续 | 行」这条判据就多出第二份入口。
func TestIndexListIndentedBlockIsTable(t *testing.T) {
	body := "# Backend\n\n示例：\n\n    | 文件 | 说明 |\n    |---|---|\n    | [x](./x.md) | 示例 |\n"
	if got := parseIndexList(".specrune/spec/backend/index.md", body); !slices.Equal(got, []string{".specrune/spec/backend/x.md"}) {
		t.Fatalf("缩进代码块不在围栏口径内，其表格按现状会被当表：期望 [x.md]，实际: %v", got)
	}
	if got, cands := indexAppendAnchor(".specrune/spec/backend/index.md", body); got != 7 || len(cands) != 1 {
		t.Fatalf("同理落点落在该表末条数据行（7，唯一候选），实际 %d 张候选 %d", got, len(cands))
	}
}

// 落点规则：**候选表恰好一张**才给落点（该表末条数据行；空表壳取分隔行）。
//
// 候选表 = 有数据行且至少一行链接了同层 `.md`，或只有表头 + 分隔行。多张候选时返回 0 并
// 交出全部候选——「哪张表才是权威清单」在结构上不可判定（F14：本仓 `.specrune/spec/index.md`
// 的导航表 `## 何时读` 排在文件清单表之后，按「取靠后那张」会把三格新行插进两列的导航表）。
// `--fix` 是便利不是权威：判不出来就报未修，让人一次选对。
func TestIndexAppendAnchorRequiresUniqueCandidate(t *testing.T) {
	cases := []struct {
		name     string
		body     string
		want     int
		wantCand int
	}{
		{
			// 唯一候选：导航表没有同层链接（不是候选），清单表是唯一落点。
			name: "单候选导航表不算",
			body: "# I\n\n| 场景 | 先读 |\n|---|---|\n| 甲 | 见文档 |\n\n" +
				"| 文件 | 说明 |\n|---|---|\n| [a](./a.md) | 甲 |\n| [b](./b.md) | 乙 |\n",
			want: 10, wantCand: 1,
		},
		{
			// F14 的复现体：导航表 + 清单表都链接同层 md，候选 2 张 → 不猜。
			name: "两表都链接同层则不猜",
			body: "# I\n\n| 场景 | 先读 |\n|---|---|\n| 甲 | [a](./a.md) |\n| 乙 | [b](./b.md) |\n\n" +
				"| 文件 | 说明 |\n|---|---|\n| [a](./a.md) | 甲 |\n",
			want: 0, wantCand: 2,
		},
		{
			// 两张同形清单表同样判不出来——链接条数、列数、位置都不参与选表。
			name: "两张同形表不猜",
			body: "# I\n\n| A | B |\n|---|---|\n| [a](./a.md) | 甲 |\n| [b](./b.md) | 乙 |\n\n" +
				"| C | D |\n|---|---|\n| [c](./c.md) | 丙 |\n| [d](./d.md) | 丁 |\n",
			want: 0, wantCand: 2,
		},
		{
			// 一张同层链接都没有的表不是候选：没有候选就不猜落点。
			name: "无候选表返回 0",
			body: "# I\n\n| 场景 | 先读 |\n|---|---|\n| 甲 | 见文档 |\n",
			want: 0, wantCand: 0,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, cands := indexAppendAnchor(".specrune/spec/backend/index.md", c.body)
			if got != c.want || len(cands) != c.wantCand {
				t.Fatalf("落点应为第 %d 行、候选 %d 张，实际 %d / %d\n%s",
					c.want, c.wantCand, got, len(cands), c.body)
			}
		})
	}
}

// 多候选时报告要能定位到人眼：每张候选的表头行号与表头原文都进 Basis。
func TestIndexAppendAnchorReportsCandidateLocations(t *testing.T) {
	body := "# I\n\n## 文件清单\n\n| 文件 | 说明 |\n|---|---|\n| [a](./a.md) | 甲 |\n\n" +
		"## 何时读\n\n| 场景 | 先读 |\n|---|---|\n| 乙 | [b](./b.md) |\n"
	anchor, cands := indexAppendAnchor(".specrune/spec/backend/index.md", body)
	if anchor != 0 {
		t.Fatalf("两表都是候选时不该给落点，实际 %d", anchor)
	}
	if len(cands) != 2 {
		t.Fatalf("应报 2 张候选表，实际 %d: %+v", len(cands), cands)
	}
	if cands[0].headerLine != 5 || !strings.Contains(cands[0].header, "文件") {
		t.Errorf("首张候选应带表头行号 5 与原文，实际 %+v", cands[0])
	}
	if cands[1].headerLine != 11 || !strings.Contains(cands[1].header, "场景") {
		t.Errorf("第二张候选应带表头行号 11 与原文，实际 %+v", cands[1])
	}
}

// F3-1：清单表被同轮删空（只剩表头 + 分隔行）时，新行落进那张表的分隔行之后。
//
// 旧实现的表壳兜底跨段扫第一张含 `---` 的行，会把新行插进前面 `## 何时读` 之类的无关表。
func TestIndexAppendAnchorFallsBackToEmptiedTable(t *testing.T) {
	body := "# I\n\n## 何时读\n\n| 场景 | 先读 |\n|---|---|\n| 改代码 | 本目录 |\n\n" +
		"## 文件清单\n\n| 文件 | 说明 |\n|---|---|\n"
	// 格数跟着表头派生（这张表 2 列 → 新行 2 格，review F17）。
	want := body + "| [extra](./extra.md) | To fill |\n"
	got, ok := appendIndexRow(body, ".specrune/spec/backend/extra.md")
	if !ok {
		t.Fatalf("被删空的清单表仍应给出落点，实际未追加")
	}
	if got != want {
		t.Fatalf("新行应落进被删空那张表的分隔行之后。\n期望:\n%s\n实际:\n%s", want, got)
	}
}

// F3-2：数据行里含 `---` 不是分隔行，不得当表壳落点。
func TestIndexAppendAnchorSeparatorNotSubstring(t *testing.T) {
	cases := []struct {
		name string
		body string
		want int
	}{
		{
			// 前面表的 `---` 数据行不是分隔行；真正的空表壳是后面那张。
			name: "数据行含 --- 不算表壳",
			body: "# I\n\n| 场景 | 先读 |\n|---|---|\n| 说明 | 用 --- 分隔 |\n\n" +
				"| 文件 | 说明 |\n|---|---|\n",
			want: 8,
		},
		{
			name: "没有空表壳时返回 0",
			body: "# I\n\n| 场景 | 先读 |\n|---|---|\n| 说明 | 用 --- 分隔 |\n",
			want: 0,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got, cands := indexAppendAnchor(".specrune/spec/backend/index.md", c.body); got != c.want || len(cands) > 1 {
				t.Fatalf("落点应为 %d，实际 %d（候选 %d 张）\n%s", c.want, got, len(cands), c.body)
			}
		})
	}
}

// 取代链的锚点同样受校验。req:write-time-conflict#write-time-contract 约定：新契约块内写一行
// `取代：req:<file>#<slug>`（旧块改成指针或加墓碑）。这一行里的 `<file>#<slug>` 是一条
// **普通 `req:` 标记**——所以它落在既有 anchor-ref 校验面上，无需新增闸门类别。
//
// 判据（负例 + 正例）：指向不存在的锚点 → 报 anchor-ref（死指针）；指向存在的 → 不报。
// 这条负例是「取代行不是装饰、真的会被拦住」的证据；若有人把取代行改成别的形态
// （例如不带 `req:` 前缀的散文），本用例会失去意义——故它同时是形态的回归锚。
func TestSupersedesLineAnchorIsChecked(t *testing.T) {
	root := writeCheckFixture(t)
	// 夹具里根目录的 architecture.md 已有 {#architecture}，作为取代行的正例目标。
	writeSpecFile(t, root, ".specrune/spec/supersede-fixture.md",
		"# 取代夹具\n\n## 新契约 {#new-contract}\n\n"+
			"取代：req:architecture#architecture。\n"+
			"取代：req:architecture#ghost-contract。\n")

	problems, err := CheckSpecRefs(root)
	if err != nil {
		t.Fatal(err)
	}
	if got := findProblems(problems, RefKindAnchor, "req:architecture#ghost-contract"); len(got) != 1 {
		t.Fatalf("取代行指向不存在的锚点必须报 1 条 anchor-ref（死指针），实际: %+v", problems)
	}
	if got := findProblems(problems, RefKindAnchor, "req:architecture#architecture"); len(got) != 0 {
		t.Fatalf("取代行指向存在的锚点不得报，实际: %+v", got)
	}
}

// TestColonTokenIsNotPathUnlessLineAnchor：含 `:` 但冒号后不是行号锚表
// （`^\d+([/-]\d+)*$`）的 token 不是路径——CSS 属性值（`position:absolute/z-index`）
// 被反引号包住时长得像路径，此前是 specs --check 真错误的唯一常客。
func TestColonTokenIsNotPathUnlessLineAnchor(t *testing.T) {
	for _, tok := range []string{"position:absolute/z-index", "display:none", "C:/x"} {
		if pathLikeToken(tok) {
			t.Errorf("%q 含非行号冒号，是 CSS/盘符文本不是路径，不该进入检查管线", tok)
		}
	}
	// 正例带 `/`（真实规格里的行号锚点形态）：filepath.Ext 只看最后一段，
	// 冒号后跟行号表时裸 `a.go:10-12` 的 ext 是 ".go:10-12"、本就进不了管线
	// （既有行为，非本次引入）；故正例的行号表后也带 `/`。
	for _, tok := range []string{"specrune/speccheck.go:12/18", "scaffold.go:139/152/168", "specrune/a.go:10-12/14"} {
		if !pathLikeToken(tok) {
			t.Errorf("%q 是行号锚点形态，应进入检查管线（交判据④审计基路径）", tok)
		}
	}
	// `+` 开头是 diff 装饰前缀（规格里引用 diff 行的 `+/−/`），不是仓库路径形态。
	if pathLikeToken("+/−/") {
		t.Errorf("`+/−/` 是 diff 行前缀描述，不该进入检查管线")
	}
}

// line-anchor 语言无关化（req:spec-assertion#spec-assertion-noline）后的四类实测。
// 正则放开成「任意 token + 数字」后，端口写法（localhost:8080）与行号引用结构同构，
// 必须靠 path 段形态判据挡住——这些用例是「挡得住」的证据，不是推理。

// 正例：任意语言文件形态的行号锚都要报。此前只认 .go，TS/Python/Markdown 的
// `file.ts:42` 全部静默通过——行号腐化对它们同样无感。
func TestLineAnchorLanguageAgnostic(t *testing.T) {
	root := writeCheckFixture(t)
	writeSpecFile(t, root, ".specrune/spec/multilang.md",
		"# 多语言行号\n\n"+
			"TS 见 `src/foo.ts:42`，Python 区间见 `bar.py:10-12`，Markdown 单行见 `baz.md:5`。\n")

	problems, err := CheckSpecRefs(root)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, p := range problems {
		if p.Kind == RefKindLineAnchor {
			got = append(got, p.Ref)
		}
	}
	want := []string{"src/foo.ts:42", "bar.py:10-12", "baz.md:5"}
	if len(got) != len(want) {
		t.Fatalf("应报 %d 条 line-anchor（任意语言的行号锚），实际 %d 条: %v", len(want), len(got), got)
	}
	for i, ref := range want {
		if got[i] != ref {
			t.Errorf("第 %d 条应为 %q，实际 %q", i, ref, got[i])
		}
	}
}

// 负例：端口与纯数字冒号对不得报。放开正则的最大风险就是 localhost:8080 / redis:6379
// 这类写法被当成行号引用——它们的 path 段既无 `/` 也无已知扩展名，应被挡在门外。
func TestLineAnchorPortTokensNotReported(t *testing.T) {
	root := writeCheckFixture(t)
	writeSpecFile(t, root, ".specrune/spec/ports.md",
		"# 端口写法\n\n"+
			"服务地址见 `localhost:8080`，缓存见 `redis:6379`，数据库见 `127.0.0.1:5432`。\n")

	problems, err := CheckSpecRefs(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range problems {
		if p.Kind == RefKindLineAnchor {
			t.Errorf("端口冒号对不是行号引用，不得报 line-anchor: %+v", p)
		}
	}
}

// 围栏状态机（req:consistency#check-scope-classes；review F1/F17/F18/F20/F11/F14/F12）
//
// 围栏的开合是**状态机**，不是「行首是 ``` 就翻转」的布尔：关闭必须同种定界符、长度
// 不短于开栏、标记后仅余空白（CommonMark）。缩进 4 格是缩进代码块不是围栏。
// 围栏内的行整行跳过——不做反引号剥离、不查链接、不查 req 锚点、不查层目录 token。
//
// 每条形态一个用例：旧实现在每一条上都给错误答案，用例同时钉住两个方向（该报的报、
// 该静的静），只钉一个方向会让「全部不报」也通过。

// ownPathRefs 取某个用例文件自己的 path-ref（夹具 error-handling.md 自带一条悬空，不属于本用例）。
// 按文件名比：SpecPath 带 `./` 前缀。
func ownPathRefs(problems []RefProblem, spec string) []RefProblem {
	var out []RefProblem
	for _, p := range problems {
		if p.Kind == RefKindPath && filepath.Base(p.SpecPath) == filepath.Base(spec) {
			out = append(out, p)
		}
	}
	return out
}

// mustRefs 要求用例文件恰好报出 want 这些 path-ref：既钉「该报的报」也钉「该静的静」。
func mustRefs(t *testing.T, problems []RefProblem, want []string, spec string) {
	t.Helper()
	got := ownPathRefs(problems, spec)
	if len(got) != len(want) {
		t.Fatalf("应恰好报 %d 条 path-ref %v，实际 %d 条（全部问题: %+v）", len(want), want, len(got), problems)
	}
	for _, ref := range want {
		if len(findProblems(got, RefKindPath, ref)) != 1 {
			t.Fatalf("应报 %q，实际 %+v", ref, got)
		}
	}
}

// F17 形态一：带信息串开栏（```go）+ 围栏内一行带信息串的 ```go 是内容。旧实现只按前缀
// 判开合，围栏内的 ```go 被当关闭——围栏内的示例链接误报，紧随其后的真悬空反而落进
// 「围栏」被漏报，exit 0。
func TestFenceContentCloseFormDoesNotClose(t *testing.T) {
	root := writeCheckFixture(t)
	writeSpecFile(t, root, ".specrune/spec/fence-info.md",
		"# 信息串开栏\n\n"+
			"```go\nx\n```go\n"+
			"[围栏内](ghost-info-in.md)\n"+
			"```\n"+
			"[真悬空](ghost-info.md)\n")

	problems, err := CheckSpecRefs(root)
	if err != nil {
		t.Fatal(err)
	}
	mustRefs(t, problems, []string{"ghost-info.md"}, "fence-info.md")
}

// F17 形态二：四反引号开、三反引号是内容。旧实现按前缀提前关闭——围栏内的示例链接被
// 当活引用误报，其后正文链接漏报，两头都错。
func TestFenceShorterMarkerIsContent(t *testing.T) {
	root := writeCheckFixture(t)
	writeSpecFile(t, root, ".specrune/spec/fence-long.md",
		"# 长定界符\n\n"+
			"````md\n示例\n```\n围栏内 [内](ghost-in.md)\n````\n"+
			"正文 [外](ghost-out.md)\n")

	problems, err := CheckSpecRefs(root)
	if err != nil {
		t.Fatal(err)
	}
	mustRefs(t, problems, []string{"ghost-out.md"}, "fence-long.md")
}

// F18：`~~~` 围栏里的 ``` 行是内容（Go 源码围栏里很常见）。旧实现两份各自翻转，
// 围栏被假关闭。这里顺带钉住 `~~~` 围栏内的锚点重复伪标题不算重复声明。
func TestTildeFenceSwallowsBacktickLines(t *testing.T) {
	root := writeCheckFixture(t)
	writeSpecFile(t, root, ".specrune/spec/fence-tilde.md",
		"# 波浪围栏\n\n"+
			"## 第一份 {#twin}\n\n"+
			"~~~\n```\n## 伪标题 {#twin}\n```\n围栏内 [内](ghost-tilde.md)\n~~~\n"+
			"## 第二份 {#twin}\n\n正文 [外](ghost-tilde-out.md)\n")

	problems, err := CheckSpecRefs(root)
	if err != nil {
		t.Fatal(err)
	}
	mustRefs(t, problems, []string{"ghost-tilde-out.md"}, "fence-tilde.md")
	var dups int
	for _, p := range problems {
		if p.Kind == RefKindAnchorDuplicate && strings.Contains(p.SpecPath, "fence-tilde.md") {
			dups++
			if p.Line != 11 {
				t.Errorf("重复声明应报在围栏外的第二次声明（L11），实际 L%d", p.Line)
			}
		}
	}
	if dups != 1 {
		t.Fatalf("围栏内的伪标题不算重复声明，应只报 1 条，实际 %d 条: %+v", dups, problems)
	}
}

// F20：围栏行先判、不剥反引号。围栏内的行 `x` 被剥成 “ 后行首不再是 ```；
// 单行围栏 ``` 被行内正则吃掉整行。旧实现在这两种形态下都让围栏状态错乱。
func TestFenceLinesSurviveBacktickStripping(t *testing.T) {
	root := writeCheckFixture(t)
	writeSpecFile(t, root, ".specrune/spec/fence-strip.md",
		"# 反引号剥离\n\n"+
			"```md\n`x`\n```\n"+
			"[围栏后](ghost-strip.md)\n\n"+
			"```\n[单行围栏内](ghost-single.md)\n```\n"+
			"[单行围栏后](ghost-single-out.md)\n")

	problems, err := CheckSpecRefs(root)
	if err != nil {
		t.Fatal(err)
	}
	mustRefs(t, problems, []string{"ghost-strip.md", "ghost-single-out.md"}, "fence-strip.md")
}

// F11：缩进 4 格的 ``` 是缩进代码块，不是围栏——成对出现时不翻转，中间的正文照查。
func TestIndentedFenceIsCodeBlock(t *testing.T) {
	root := writeCheckFixture(t)
	writeSpecFile(t, root, ".specrune/spec/indented.md",
		"# 缩进代码块\n\n"+
			"    ```\n[仍在正文](ghost-indented.md)\n    ```\n"+
			"[其后正文](ghost-indented-out.md)\n")

	problems, err := CheckSpecRefs(root)
	if err != nil {
		t.Fatal(err)
	}
	mustRefs(t, problems, []string{"ghost-indented.md", "ghost-indented-out.md"}, "indented.md")
}

// F14：围栏内的 req: 锚点是示例原文，不报 anchor-ref。
func TestFencedReqMarkerNotReported(t *testing.T) {
	root := writeCheckFixture(t)
	writeSpecFile(t, root, ".specrune/spec/fence-req.md",
		"# 围栏锚点\n\n"+
			"```md\n依据 req:engineering#no-such-anchor。\n```\n"+
			"正文依据 req:engineering#no-such-outside。\n")

	problems, err := CheckSpecRefs(root)
	if err != nil {
		t.Fatal(err)
	}
	if got := findProblems(problems, RefKindAnchor, "req:engineering#no-such-anchor"); len(got) != 0 {
		t.Errorf("围栏内的 req: 不应报: %+v", got)
	}
	if got := findProblems(problems, RefKindAnchor, "req:engineering#no-such-outside"); len(got) != 1 {
		t.Fatalf("正文的 req: 照报 1 条，实际: %+v", problems)
	}
}

// F12：围栏跳过同样作用于层目录文件的反引号 token 检查——同一份围栏内容在散文层
// 不报、在层目录也不报，两个检查面行为一致。
func TestFenceSkippedInLayerDirTokens(t *testing.T) {
	root := writeCheckFixture(t)
	writeSpecFile(t, root, ".specrune/spec/backend/fence-token.md",
		"# 层目录围栏\n\n"+
			"```text\n[围栏内](ghost-layer.md)\n`ghost-token.md`\n```\n"+
			"正文 `ghost-token-live.md`\n")

	problems, err := CheckSpecRefs(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, ref := range []string{"ghost-layer.md", "ghost-token.md"} {
		if got := findProblems(problems, RefKindPath, ref); len(got) != 0 {
			t.Errorf("围栏内的 %q 不应报: %+v", ref, got)
		}
	}
	if got := findProblems(problems, RefKindPath, "ghost-token-live.md"); len(got) != 1 {
		t.Fatalf("正文反引号 token 照报 1 条，实际: %+v", problems)
	}
}

// `~~删字~~` 这类以波浪线起头的散文段落不是围栏（~~ 长度不足 3）：围栏若在这里误开，
// 之后整段正文都被吞掉，anchor-ref 与链接全线漏报（真实事故：injection-chain.md L82）。
func TestTildeStrikethroughIsNotFence(t *testing.T) {
	root := writeCheckFixture(t)
	writeSpecFile(t, root, ".specrune/spec/strike.md",
		"# 删字\n\n"+
			"~~旧写法~~ 改成新写法，依据 req:engineering#no-such-strike。\n"+
			"[正文](ghost-strike.md)\n")

	problems, err := CheckSpecRefs(root)
	if err != nil {
		t.Fatal(err)
	}
	mustRefs(t, problems, []string{"ghost-strike.md"}, "strike.md")
	if got := findProblems(problems, RefKindAnchor, "req:engineering#no-such-strike"); len(got) != 1 {
		t.Fatalf("删字行之后的正文仍在围栏外，req: 照报 1 条，实际: %+v", problems)
	}
}

// fileHasAnchor 与检查器共用同一判定：`~~~` 围栏里的 ``` 行不能假关闭，
// 围栏内的伪标题 `### 伪 {#slug}` 不是可解析的锚点。
func TestFileHasAnchorSharesFenceState(t *testing.T) {
	raw := []byte("# t\n\n~~~\n```\n### 伪 {#inside}\n```\n~~~\n\n### 真 {#outside}\n")
	if !fileHasAnchor(raw, "outside") {
		t.Error("围栏外的标题锚点应命中")
	}
	if fileHasAnchor(raw, "inside") {
		t.Error("~~~ 围栏内的伪标题不应命中")
	}
	if !fileHasAnchor([]byte("    ```\n### 缩进块内 {#indented}\n    ```\n"), "indented") {
		t.Error("缩进 4 格的 ``` 不构成围栏，中间标题应命中")
	}
	// 对照：同样内容的真围栏，内部标题必须被吞掉。
	if fileHasAnchor([]byte("```\n### 被吞 {#swallowed}\n```\n"), "swallowed") {
		t.Error("真围栏内的标题不应命中")
	}
}

// 跳过规则与顺序（review F2/F19）

// 非仓库路径形态的链接一律跳过：协议相对、绝对路径、纯查询串。带 query / fragment 的
// 目标剥完能解析就不报；剥完仍悬空的照报。旧实现只剥 `#`，`a.md?raw=1#frag` 剥完仍带
// query、`?raw=1` 剥完是空串、`x.md#a?b` 剥成 `x.md#a`，三条各误报一条。
func TestProseLinkSkipsNonRepoTargets(t *testing.T) {
	root := writeCheckFixture(t)
	writeSpecFile(t, root, ".specrune/spec/skip-forms.md",
		"# 跳过形态\n\n"+
			"[协议相对](//host/a.md) [绝对](/etc/hosts) [查询](ghost-missing.md?raw=1)\n"+
			"[纯查询](?raw=1) [混序一](engineering.md?raw=1#frag) [混序二](architecture.md#a?b)\n"+
			"[剥完仍悬空](ghost-q.md)\n")

	problems, err := CheckSpecRefs(root)
	if err != nil {
		t.Fatal(err)
	}
	mustRefs(t, problems, []string{"ghost-missing.md", "ghost-q.md"}, "skip-forms.md")
}

// 含空格目标（review F10）

// 尖括号目标允许空格：剥尖括号后按整个目标查，存在的 `<my file.md>` 不报、不存在的照报。
// 旧实现既不剥尖括号、又按空格截断，两条都漏（`my` 与 `ghost` 都不存在却被 `<` `>` 跳过）。
func TestProseLinkAngleBracketTarget(t *testing.T) {
	root := writeCheckFixture(t)
	writeSpecFile(t, root, ".specrune/spec/angle.md",
		"# 含空格目标\n\n"+
			"[好](<my file.md>) [坏](<ghost file.md>)\n")
	writeSpecFile(t, root, ".specrune/spec/my file.md", "# 空格文件\n")

	problems, err := CheckSpecRefs(root)
	if err != nil {
		t.Fatal(err)
	}
	mustRefs(t, problems, []string{"ghost file.md"}, "angle.md")
}

// 子目录 index 的 .. 链接（review F13）

// 子目录 index 里含 `..` 的链接同样查：index 的 token 检查显式排除 `..`，
// 若再按 `!IsIndex` 排除链接检查，这类链接整条无守护。不含 `..` 的仍由 token 检查覆盖。
func TestSubdirIndexDottedLinkChecked(t *testing.T) {
	root := writeCheckFixture(t)
	writeSpecFile(t, root, ".specrune/spec/guides/index.md",
		"# 指南\n\n## Guidelines Index\n\n"+
			"| 文件 | 覆盖 |\n|------|------|\n"+
			"| [审查](./review.md) | 审查 |\n| [幽灵](../ghost.md) | 不存在 |\n")
	writeSpecFile(t, root, ".specrune/spec/guides/review.md", "# 审查\n")
	writeSpecFile(t, root, ".specrune/spec/guides/plain.md",
		"# 指南\n\n[好](review.md) [幽灵](plain-ghost.md) [上跳](../ghost.md)\n")

	problems, err := CheckSpecRefs(root)
	if err != nil {
		t.Fatal(err)
	}
	var dotted int
	for _, p := range problems {
		if p.Ref == "../ghost.md" {
			dotted++
		}
	}
	// 清单表那行先报 index-ref，链接检查对同一目标去重不报；plain.md 那条照报。
	if dotted != 1 {
		t.Fatalf("应只报 plain.md 的 1 条 ../ghost.md（清单表那条已由 index-ref 报），实际 %d: %+v", dotted, problems)
	}
	if got := findProblems(problems, RefKindPath, "plain-ghost.md"); len(got) != 1 {
		t.Fatalf("不含 .. 的坏链应由 token 检查报 1 条，实际: %+v", problems)
	}
	// `../ghost.md` 经 Join+Clean 归一为 `.specrune/spec/ghost.md`（review F25 修掉前缀被剥的旧行为）。
	if got := findProblems(problems, RefKindIndex, ".specrune/spec/ghost.md"); len(got) != 1 {
		t.Fatalf("清单表断链应报 1 条 index-ref，实际: %+v", problems)
	}
}

// 链接目标走基准链回退（review F8）

// 链接所在目录未命中时回退反引号 token 的五段基准链：同一张 path-ref 契约下，
// 散文里按惯例写的仓库内目标不该因写法不同而误报。回退只加命中、不减命中，
// 所以三个方向一起钉：仓库内目标静、真悬空照报、spec 树外的裸文件名仍报（consistency.md 已知限制）。
func TestProseLinkFallsBackToBaseChain(t *testing.T) {
	root := writeCheckFixture(t)
	writeSpecFile(t, root, "core/internal/specrune/spec.go", "package specrune\n")
	writeSpecFile(t, root, ".specrune/spec/base-chain.md",
		"# 基准链回退\n\n"+
			"[仓库内](core/internal/specrune/spec.go) 不报。\n"+
			"[真悬空](ghost-f8.md) 要报。\n"+
			"[树外裸名](start.md) 仍报。\n")

	problems, err := CheckSpecRefs(root)
	if err != nil {
		t.Fatal(err)
	}
	mustRefs(t, problems, []string{"ghost-f8.md", "start.md"}, "base-chain.md")
}

// checkGoSourceAnchorsInRoot 是 SpecRune 仓库自己的 dogfood 测试实现，不属于
// 产品 `specs --check`：下游项目不假设使用 Go，也不假设注释里写 `req:`。
// 用 go/scanner 抽取注释，而不是逐行嗅探 `//`——字符串 / 字符 / 原始字符串
// 字面量里的 `req:` 是夹具数据，不是活引用。
func checkGoSourceAnchorsInRoot(repoRoot, sourceRoot string) []RefProblem {
	var problems []RefProblem
	_ = filepath.WalkDir(filepath.Join(repoRoot, filepath.FromSlash(sourceRoot)), func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		rel, _ := filepath.Rel(repoRoot, path)
		if d.IsDir() {
			if isGateExcluded(rel) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(d.Name(), ".go") {
			return nil
		}
		rel = filepath.ToSlash(rel)
		raw, rerr := os.ReadFile(path)
		if rerr != nil {
			return nil
		}
		for _, c := range goCommentsInFile(raw) {
			for _, m := range reqMarkerRe.FindAllStringSubmatchIndex(c.Text, -1) {
				file, slug := c.Text[m[2]:m[3]], c.Text[m[4]:m[5]]
				if anchorTargetExists(repoRoot, file+"#"+slug) {
					continue
				}
				problems = append(problems, RefProblem{
					SpecPath: rel,
					// 块注释可跨行：命中处相对注释起点的换行数换成绝对行号。
					Line:    c.Line + strings.Count(c.Text[:m[0]], "\n"),
					Kind:    RefKindAnchor,
					Ref:     "req:" + file + "#" + slug,
					Message: "req: 标记指向的锚点不存在",
				})
			}
		}
		return nil
	})
	return problems
}

// goComment 是一段注释：起始行（1 基）与正文（含 `//` 或 `/* */` 定界符）。
type goComment struct {
	Line int
	Text string
}

// goCommentsInFile 返回 raw 里全部注释。
//
// 用 go/scanner（ScanComments 模式）而不是正则匹配 `//`：扫描器按 Go 词法区分注释与
// 字符串字面量，字符串里的 `req:` 因此不会混进活引用面。
// 错误处理器传 nil——坏文件不该让整轮检查失败。
func goCommentsInFile(raw []byte) []goComment {
	fset := token.NewFileSet()
	file := fset.AddFile("", fset.Base(), len(raw))
	var s scanner.Scanner
	s.Init(file, raw, nil, scanner.ScanComments)
	var out []goComment
	for {
		pos, tok, lit := s.Scan()
		if tok == token.EOF {
			break
		}
		if tok != token.COMMENT {
			continue
		}
		out = append(out, goComment{Line: fset.Position(pos).Line, Text: lit})
	}
	return out
}

// TestCheckIndexOrphansEmptyShell 锁住「产品模板初铺的空表壳仍能报孤儿」。
//
// 产品模板每层只铺一份 index.md，里面只有空的 `| File | Covers | Status |` 表壳。
// 若「零收录 ⇒ 跳过」照旧生效，用户新加的文件永远收不到 index-orphan，
// `specs --fix` 也就永远不会替它补行——模板承诺的自愈入口成了死区（2026-11-23
// 审阅实测：新项目加 backend/errors.md 后 --fix 报「0 处修复」）。
// 同时钉住承重墙：没有文件表的散文 index 不得把整层报成孤儿。
func TestCheckIndexOrphansEmptyShell(t *testing.T) {
	cases := []struct {
		name    string
		index   string
		wantHit bool
	}{
		{
			name:    "空表壳报孤儿",
			index:   "# Backend Specs\n\n## Files in this layer\n\n| File | Covers | Status |\n|------|--------|--------|\n",
			wantHit: true,
		},
		{
			name:    "纯散文不报",
			index:   "# Backend Specs\n\n这一层只讲为什么不这么写，文件清单见仓库根。\n",
			wantHit: false,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			write := func(rel, body string) {
				p := filepath.Join(root, filepath.FromSlash(rel))
				if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			write(".specrune/config.yaml", "session_auto_commit: false\n")
			write(".specrune/spec/backend/index.md", c.index)
			write(".specrune/spec/backend/errors.md", "# 错误\n")

			problems, err := CheckSpecRefs(root)
			if err != nil {
				t.Fatal(err)
			}
			got := findProblems(problems, RefKindIndexOrphan, ".specrune/spec/backend/errors.md")
			if c.wantHit && len(got) != 1 {
				t.Fatalf("空表壳下应报 errors.md 的 index-orphan，实际: %+v", problems)
			}
			if !c.wantHit && len(got) != 0 {
				t.Fatalf("散文 index 不应报孤儿，实际: %+v", got)
			}
		})
	}
}

// req:consistency#check-scope-classes 的补洞：只指文件、不指块的 `req:<file>` 过去不在
// 任何校验范围内——它既不是反引号路径 token 也不是 markdown 链接，reqMarkerRe 又要求
// `#<slug>`，于是指向的文件被搬走后门禁依然全绿（本仓实测 4 处断址静默存活）。这里钉住
// 「无锚点也要解析」，并同时钉住两条刻意放过：占位写法与 `..` 穿越。
func TestBareReqMarkerMustResolve(t *testing.T) {
	write := func(root, rel, body string) {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cases := []struct {
		name     string
		line     string
		wantRefs []string
	}{
		{name: "指向存在且带锚点的写法不受影响", line: "见 req:topic#topic-root。"},
		{name: "无锚点指向存在的文件", line: "见 req:topic。"},
		{name: "无锚点指向不存在的文件", line: "见 req:ghost。", wantRefs: []string{"req:ghost"}},
		{name: "跨层无锚点指向不存在的文件", line: "见 req:backend/ghost。", wantRefs: []string{"req:backend/ghost"}},
		{name: "占位写法不校验", line: "见 req:backend/<file>#<slug>。"},
		{name: "路径穿越被拒", line: "见 req:../outside。", wantRefs: []string{"req:../outside"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			write(root, ".specrune/spec/index.md", "# 索引\n\n| 文件 | 覆盖 |\n|------|------|\n| [topic.md](./topic.md) | 主题 |\n")
			write(root, ".specrune/spec/topic.md", "# 主题\n\n## 主题块 {#topic-root}\n\n"+c.line+"\n")
			problems, err := CheckSpecRefs(root)
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, p := range problems {
				if p.Kind == RefKindAnchor {
					got = append(got, p.Ref)
				}
			}
			if strings.Join(got, ",") != strings.Join(c.wantRefs, ",") {
				t.Fatalf("anchor 问题 = %v，期望 %v", got, c.wantRefs)
			}
		})
	}
}

// TestSplitReqMarkerReported：`req:<file>#<slug>` 跨行断裂时，旧实现只按行匹配到
// 文件段、下一行的 slug 完全不被校验。行尾截断的 `req:<file>#` 必须报 anchor-ref；
// 围栏示例与合法形态不报。
func TestSplitReqMarkerReported(t *testing.T) {
	cases := []struct {
		name     string
		body     string
		wantRefs []string
		wantLine int
	}{
		{
			name:     "行尾 # 后换行：锚点丢失",
			body:     "# 主题\n\n## 主题块 {#topic-root}\n\n见 req:topic#\ntopic-root 的说明。\n",
			wantRefs: []string{"req:topic#"},
			wantLine: 5,
		},
		{
			name:     "行尾反引号包住截断标记",
			body:     "# 主题\n\n## 主题块 {#topic-root}\n\n见 `req:topic#`\ntopic-root 的说明。\n",
			wantRefs: []string{"req:topic#"},
			wantLine: 5,
		},
		{
			name: "围栏里的截断示例不报",
			body: "# 主题\n\n## 主题块 {#topic-root}\n\n" +
				"```text\n见 req:topic#\n说明\n```\n",
		},
		{
			name: "合法单行引用不报",
			body: "# 主题\n\n## 主题块 {#topic-root}\n\n见 req:topic#topic-root。\n",
		},
		{
			name: "只指文件不报",
			body: "# 主题\n\n## 主题块 {#topic-root}\n\n见 req:topic。\n",
		},
		{
			name: "占位写法不报",
			body: "# 主题\n\n## 主题块 {#topic-root}\n\n见 req:topic#<slug>。\n",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			write := func(rel, body string) {
				p := filepath.Join(root, filepath.FromSlash(rel))
				if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			write(".specrune/spec/index.md", "# 索引\n\n| 文件 | 覆盖 |\n|------|------|\n| [topic.md](./topic.md) | 主题 |\n")
			write(".specrune/spec/topic.md", c.body)
			problems, err := CheckSpecRefs(root)
			if err != nil {
				t.Fatal(err)
			}
			var refs []string
			for _, p := range problems {
				if p.Kind != RefKindAnchor {
					continue
				}
				refs = append(refs, p.Ref)
				if c.wantLine > 0 {
					if p.Line != c.wantLine {
						t.Errorf("断行标记报在第 %d 行，want %d", p.Line, c.wantLine)
					}
					if !strings.Contains(p.Message, "单行") && !strings.Contains(p.Message, "跨行") {
						t.Errorf("断行标记的 message 未说明单行/跨行要求：%q", p.Message)
					}
				}
			}
			if strings.Join(refs, ",") != strings.Join(c.wantRefs, ",") {
				t.Fatalf("anchor 问题 = %v，期望 %v", refs, c.wantRefs)
			}
		})
	}
}

// 附录不是 `--check` 的盲区：附录里的坏 `req:` 锚点与坏路径仍是真错误。
//
// 切分只发生在注入链（`materializeFile`），检查器必须继续读整份文件。附录是作者
// 写给未来的史料，但里面的 `req:` 与路径同样是「将来有人照着找」的承诺——在注入
// 时省掉附录的体积，不能顺手省掉它的体检。
func TestAppendixRefsStillChecked(t *testing.T) {
	root := writeCheckFixture(t)
	writeSpecFile(t, root, ".specrune/spec/backend/with-appendix.md",
		"# 带附录\n\n"+
			"正文见 req:architecture#architecture。\n\n"+
			"## 附录\n\n"+
			"史料引用 req:scope#history 与 `.agents/notes/implemented/x.md`。\n")

	problems, err := CheckSpecRefs(root)
	if err != nil {
		t.Fatal(err)
	}
	// 附录标题在第 5 行，坏锚点与坏路径都在第 7 行（1-based 全文行号）。
	if got := findProblems(problems, RefKindAnchor, "req:scope#history"); len(got) != 1 {
		t.Fatalf("附录里的坏 req: 锚点应报 anchor-ref：%+v", problems)
	} else if got[0].Line != 7 {
		t.Fatalf("附录里的坏锚点行号应为 7，实际 %d", got[0].Line)
	}
	if got := findProblems(problems, RefKindPath, ".agents/notes/implemented/x.md"); len(got) != 1 {
		t.Fatalf("附录里的坏路径应报 path-ref：%+v", problems)
	} else if got[0].Line != 7 {
		t.Fatalf("附录里的坏路径行号应为 7，实际 %d", got[0].Line)
	}
	// 正文里的好锚点仍不报：加用例不能靠在夹具里埋一条恒真的悬空。
	if got := findProblems(problems, RefKindAnchor, "req:architecture#architecture"); len(got) != 0 {
		t.Fatalf("存在的锚点不该报：%+v", got)
	}
}
