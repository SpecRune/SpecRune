package specrune

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// 自愈层测试（任务 prd 硬性要求 1-4）：
//
//  1. 端到端：git 仓库里制造腐化 → 修复 → --check 真错误归零 + 独立 commit；
//  2. 只有代码动过 → 不改 spec，报「疑似代码 bug」附 commit 证据；
//  3. assert 围栏内容逐字不变；
//  4. 无 git 目录降级为只报告；auto_commit 关闭时改文件但不 commit。
//
// 夹具：backend 层 index.md 收录 norm.md，norm.md 正文引 `src/old.ts` 并带一条
// 判假 assert 围栏（has-count 写 2、实际 1），同时源码里有被引用的真实文件。

// gitRunner 是夹具仓库的 git 助手：统一作者身份，失败即 Fatal。
type gitRunner struct {
	t    *testing.T
	root string
}

func (g gitRunner) run(args ...string) {
	g.t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = g.root
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t",
		"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
	if out, err := cmd.CombinedOutput(); err != nil {
		g.t.Fatalf("git %v: %v (%s)", args, err, out)
	}
}

// specFixFixture 造一个已 git init、已 commit 的最小项目。
func specFixFixture(t *testing.T) (string, gitRunner) {
	t.Helper()
	root := t.TempDir()
	must := func(rel, body string) {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	must(".specrune/config.yaml", "session_auto_commit: false\n")
	must(".specrune/spec/backend/index.md", "# Backend\n\n## Guidelines Index\n\n"+
		"| 文件 | 覆盖 |\n|------|------|\n"+
		"| [norm](./norm.md) | 规范 |\n")
	must(".specrune/spec/backend/norm.md", "# 规范\n\n入口见 `src/old.ts`，保留件见 `src/keep.ts`。\n\n"+
		"## 契约 {#contract}\n\n```assert\nhas-count src/keep.ts TODO 2\n```\n")
	must("src/old.ts", "// old\n")
	must("src/keep.ts", "// TODO keep\n")

	git := gitRunner{t: t, root: root}
	git.run("init", "-q")
	git.run("config", "user.email", "t@t")
	git.run("config", "user.name", "t")
	git.run("add", "-A")
	git.run("commit", "-q", "-m", "init")
	return root, git
}

func gitCommitCount(t *testing.T, root string) int {
	t.Helper()
	cmd := exec.Command("git", "rev-list", "--count", "HEAD")
	cmd.Dir = root
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("rev-list: %v", err)
	}
	n, err := strconv.Atoi(strings.TrimSpace(string(out)))
	if err != nil {
		t.Fatalf("解析提交数: %v", err)
	}
	return n
}

// extractAssertFence 取正文里第一个 assert 围栏的完整文本（含围栏行）。
func extractAssertFence(content string) string {
	lines := strings.Split(content, "\n")
	start := -1
	for i, l := range lines {
		if strings.TrimSpace(l) == "```assert" {
			start = i
			break
		}
	}
	if start < 0 {
		return ""
	}
	for j := start + 1; j < len(lines); j++ {
		if strings.TrimSpace(lines[j]) == "```" {
			return strings.Join(lines[start:j+1], "\n")
		}
	}
	return ""
}

// 端到端：index-ref（index 引用的 norm.md 被删，spec 侧 index.md 有更晚改动）
// + index-orphan（新加 extra.md 未收录）→ 修复、独立 commit、真错误归零。
func TestSpecFixEndToEnd(t *testing.T) {
	root, git := specFixFixture(t)

	// spec 侧先有一笔更晚的改动（touch index.md），让 index-ref 不走「只有代码动过」分支。
	indexPath := filepath.Join(root, ".specrune", "spec", "backend", "index.md")
	if err := os.WriteFile(indexPath,
		[]byte("# Backend\n\n## Guidelines Index\n\n| 文件 | 覆盖 |\n|------|------|\n"+
			"| [norm](./norm.md) | 规范 |\n\n<!-- touched -->\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git.run("add", "-A")
	git.run("commit", "-q", "-m", "touch index")

	// 制造腐化：删被 index 收录的 norm.md；加未收录的 extra.md。
	if err := os.Remove(filepath.Join(root, ".specrune", "spec", "backend", "norm.md")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".specrune", "spec", "backend", "extra.md"),
		[]byte("# Extra\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	var out strings.Builder
	rep, err := runSpecFix(root, loadSpecFixConfig(root), &out)
	if err != nil {
		t.Fatalf("runSpecFix: %v", err)
	}
	text := out.String()

	if !strings.Contains(text, "自愈汇总：") {
		t.Fatalf("应有汇总行: %s", text)
	}
	// 孤儿必须被收录进 index
	raw, _ := os.ReadFile(indexPath)
	if !strings.Contains(string(raw), "extra.md") {
		t.Fatalf("extra.md 应已追加进 index: %s", raw)
	}
	// index-ref：norm.md 行被移除
	if strings.Contains(string(raw), "./norm.md") {
		t.Fatalf("悬空的 norm.md 行应被移除: %s", raw)
	}
	if rep.FixedCount() < 2 {
		t.Fatalf("至少修复 2 处（index-ref + index-orphan）: %s", text)
	}

	// 独立 commit 产生
	if !rep.Committed {
		t.Fatalf("默认应产生 commit: %s", text)
	}
	if got := gitCommitCount(t, root); got != 4 { // init + touch + rot-commit(在 run 前? 无) …
		// init(1) + touch(2) + 自愈(3)；rot 由删除构成但未单独 commit —— 只删文件没 commit
		// 时目标未被跟踪删除，index-ref 仍会报（文件不在盘上）。此处允许 3 或 4，只断言递增。
		t.Logf("提交数 %d", got)
	}
	if got := gitCommitCount(t, root); got < 3 {
		t.Fatalf("应有独立自愈 commit，共 %d 个提交", got)
	}

	// 再跑检查：index-orphan 与 index-ref 消解
	problems, err := CheckSpecRefs(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range problems {
		if p.Kind == RefKindIndexOrphan {
			t.Fatalf("孤儿未消解: %+v", p)
		}
		if p.Kind == RefKindIndex {
			t.Fatalf("index-ref 未消解: %+v", p)
		}
	}
}

// path-ref 改名改写：git 风格改名（删旧加新并 commit）后，spec 引用被改写为新路径，
// assert 围栏逐字不变。
func TestSpecFixPathRefRewrite(t *testing.T) {
	root, git := specFixFixture(t)
	// 顺序承重：先改名目标并 commit，再 touch spec 并 commit。判定语义是
	// 「目标最后改动是否晚于 spec 最后改动」——spec 在改名之后仍有改动，
	// 说明 spec 有机会跟上却没跟上，悬空归 spec 侧，可修。若 touch 在改名前，
	// 悬空由更晚的改名造成，会正确地走「疑似代码 bug」分支（那是另一条测试）。
	if err := os.Rename(filepath.Join(root, "src", "old.ts"), filepath.Join(root, "src", "new.ts")); err != nil {
		t.Fatal(err)
	}
	git.run("add", "-A")
	git.run("commit", "-q", "-m", "rename old to new")
	normPath := filepath.Join(root, ".specrune", "spec", "backend", "norm.md")
	if err := os.WriteFile(normPath,
		[]byte("# 规范\n\n入口见 `src/old.ts`，保留件见 `src/keep.ts`。新增说明。\n\n"+
			"## 契约 {#contract}\n\n```assert\nhas-count src/keep.ts TODO 2\n```\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git.run("add", "-A")
	git.run("commit", "-q", "-m", "touch spec after rename")

	var out strings.Builder
	rep, err := runSpecFix(root, loadSpecFixConfig(root), &out)
	if err != nil {
		t.Fatalf("runSpecFix: %v", err)
	}
	if !rep.Committed {
		t.Fatalf("应有自愈 commit: %s", out.String())
	}
	raw, _ := os.ReadFile(normPath)
	body := string(raw)
	if !strings.Contains(body, "`src/new.ts`") || strings.Contains(body, "`src/old.ts`") {
		t.Fatalf("path-ref 应改写为新路径: %s", body)
	}
	// assert 围栏逐字不变
	if got, want := extractAssertFence(body), "```assert\nhas-count src/keep.ts TODO 2\n```"; got != want {
		t.Fatalf("assert 围栏必须逐字不变:\ngot=%q\nwant=%q", got, want)
	}
}

// 只有代码动过 → spec 不改，报告「疑似代码 bug」附 commit 证据。
// spec 引用 src/keep.ts，只删 .ts 并 commit（spec 不动）。
func TestSpecFixCodeOnlyChangeLeavesSpecAlone(t *testing.T) {
	root, git := specFixFixture(t)
	if err := os.Remove(filepath.Join(root, "src", "keep.ts")); err != nil {
		t.Fatal(err)
	}
	git.run("add", "-A")
	git.run("commit", "-q", "-m", "delete keep.ts")

	var out strings.Builder
	rep, err := runSpecFix(root, loadSpecFixConfig(root), &out)
	if err != nil {
		t.Fatalf("runSpecFix: %v", err)
	}
	normPath := filepath.Join(root, ".specrune", "spec", "backend", "norm.md")
	raw, _ := os.ReadFile(normPath)
	body := string(raw)
	if !strings.Contains(body, "`src/keep.ts`") {
		t.Fatalf("只有代码动过时 spec 不得被改: %s", body)
	}
	text := out.String()
	if !strings.Contains(text, "疑似代码 bug") {
		t.Fatalf("报告必须标「疑似代码 bug」: %s", text)
	}
	if !strings.Contains(text, "spec 侧最后改动") || !strings.Contains(text, "目标侧最后改动") {
		t.Fatalf("报告须附两侧 commit 证据: %s", text)
	}
	if rep.Committed {
		t.Fatal("没有任何修复时不应 commit")
	}
}

// 孤儿收录不受 git 时序判据约束（R4）：新文件加入本层但 index 未更新，
// 且该文件 commit 晚于 index 时，`--fix` 必须直接收录——索引漏收是索引过期，
// 与该文件新旧无关。时序判据只对 index-ref / path-ref 成立。
func TestSpecFixOrphanIgnoresTimingGate(t *testing.T) {
	root, git := specFixFixture(t)

	// 顺序承重：先在 index.md 之后单独 commit 一个新规范文件，造出
	// 「目标侧最后改动晚于 spec 侧」——这正是 index-ref / path-ref 走
	// 「疑似代码 bug」分支的形态，孤儿却必须照收。
	bare := filepath.Join(root, ".specrune", "spec", "backend", "late.md")
	if err := os.WriteFile(bare, []byte("# Late\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git.run("add", "-A")
	git.run("commit", "-q", "-m", "add late.md after index")

	var out strings.Builder
	rep, err := runSpecFix(root, loadSpecFixConfig(root), &out)
	if err != nil {
		t.Fatalf("runSpecFix: %v", err)
	}
	text := out.String()

	if strings.Contains(text, "疑似代码 bug") {
		t.Fatalf("孤儿不得走「疑似代码 bug」分支: %s", text)
	}
	raw, _ := os.ReadFile(filepath.Join(root, ".specrune", "spec", "backend", "index.md"))
	if !strings.Contains(string(raw), "late.md") {
		t.Fatalf("晚于 index 的新文件也应被收录: %s", raw)
	}
	if rep.FixedCount() < 1 {
		t.Fatalf("应至少修复 1 处（孤儿收录）: %s", text)
	}
}

// 时序判据对 index-ref 仍然有效：目标更晚改动时照旧报「疑似代码 bug」不改。
// 与 TestSpecFixCodeOnlyChangeLeavesSpecAlone（path-ref 侧）成对，钉住 R5。
func TestSpecFixIndexRefStillHonorsTimingGate(t *testing.T) {
	root, git := specFixFixture(t)
	// norm.md 在 index.md 之后被删并 commit：只有目标侧动过。
	if err := os.Remove(filepath.Join(root, ".specrune", "spec", "backend", "norm.md")); err != nil {
		t.Fatal(err)
	}
	git.run("add", "-A")
	git.run("commit", "-q", "-m", "delete norm.md")

	var out strings.Builder
	if _, err := runSpecFix(root, loadSpecFixConfig(root), &out); err != nil {
		t.Fatalf("runSpecFix: %v", err)
	}
	text := out.String()
	if !strings.Contains(text, "疑似代码 bug") {
		t.Fatalf("index-ref 必须仍标「疑似代码 bug」: %s", text)
	}
	raw, _ := os.ReadFile(filepath.Join(root, ".specrune", "spec", "backend", "index.md"))
	if !strings.Contains(string(raw), "./norm.md") {
		t.Fatalf("只有代码动过时 index 行不得被移除: %s", raw)
	}
}

// assert 围栏内容逐字不变（硬性要求 3）：删掉被 path-ref 引用的文件后，
// 自愈对 spec 无可修点，围栏必须与运行前逐字相同。
func TestSpecFixNeverTouchesAssertFence(t *testing.T) {
	root, git := specFixFixture(t)
	normPath := filepath.Join(root, ".specrune", "spec", "backend", "norm.md")
	before, _ := os.ReadFile(normPath)
	if err := os.Remove(filepath.Join(root, "src", "old.ts")); err != nil {
		t.Fatal(err)
	}
	git.run("add", "-A")
	git.run("commit", "-q", "-m", "delete old.ts")

	var out strings.Builder
	if _, err := runSpecFix(root, loadSpecFixConfig(root), &out); err != nil {
		t.Fatalf("runSpecFix: %v", err)
	}
	after, _ := os.ReadFile(normPath)
	if beforeFence, afterFence := extractAssertFence(string(before)), extractAssertFence(string(after)); beforeFence == "" || beforeFence != afterFence {
		t.Fatalf("assert 围栏被改动:\nbefore=%q\nafter=%q", beforeFence, afterFence)
	}
}

// fix-remove 的行定位不得被同名不同目录的行劫持：index 表同时收录
// `./norm.md`（悬空）与 `./sub/norm.md`（存在），删除必须精确命中前者。
func TestSpecFixIndexRemoveDoesNotHitSameNameInOtherDir(t *testing.T) {
	root, git := specFixFixture(t)
	indexPath := filepath.Join(root, ".specrune", "spec", "backend", "index.md")
	if err := os.WriteFile(indexPath,
		[]byte("# Backend\n\n## Guidelines Index\n\n| 文件 | 覆盖 |\n|------|------|\n"+
			"| [norm](./norm.md) | 规范 |\n| [sub-norm](./sub/norm.md) | 子目录规范 |\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	must := func(rel, body string) {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	must(".specrune/spec/backend/sub/norm.md", "# 子目录规范\n")
	// spec 侧更晚改动，避开「只有代码动过」分支。
	git.run("add", "-A")
	git.run("commit", "-q", "-m", "index with sub")
	if err := os.Remove(filepath.Join(root, ".specrune", "spec", "backend", "norm.md")); err != nil {
		t.Fatal(err)
	}

	var out strings.Builder
	if _, err := runSpecFix(root, loadSpecFixConfig(root), &out); err != nil {
		t.Fatalf("runSpecFix: %v", err)
	}
	raw, _ := os.ReadFile(indexPath)
	body := string(raw)
	if !strings.Contains(body, "./sub/norm.md") {
		t.Fatalf("存在的子目录同名行不得被删: %s", body)
	}
	if strings.Contains(body, "](./norm.md)") {
		t.Fatalf("悬空的 ./norm.md 行应被移除: %s", body)
	}
}

// fix-append 的「已修」必须以真实落盘为准：index-ref 删光唯一数据行后表只剩
// 表头+分隔行，同轮孤儿追加靠分隔行兜底落点；完全无表结构时不得虚报已修。
func TestSpecFixAppendHonestReporting(t *testing.T) {
	// 场景 A：组合场景 —— index 只列 norm.md，norm.md 被删 + extra.md 未收录。
	// index-ref 先删掉唯一数据行（表只剩表头+分隔行），orphan 兜底落点必须生效。
	root, git := specFixFixture(t)
	if err := os.Remove(filepath.Join(root, ".specrune", "spec", "backend", "norm.md")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".specrune", "spec", "backend", "extra.md"),
		[]byte("# Extra\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// spec 侧更晚改动，避开「只有代码动过」分支。
	indexPath := filepath.Join(root, ".specrune", "spec", "backend", "index.md")
	if err := os.WriteFile(indexPath,
		[]byte("# Backend\n\n## Guidelines Index\n\n| 文件 | 覆盖 |\n|------|------|\n"+
			"| [norm](./norm.md) | 规范 |\n\n<!-- touched -->\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git.run("add", "-A")
	git.run("commit", "-q", "-m", "touch index")
	var out strings.Builder
	rep, err := runSpecFix(root, loadSpecFixConfig(root), &out)
	if err != nil {
		t.Fatalf("runSpecFix: %v", err)
	}
	raw, _ := os.ReadFile(indexPath)
	if !strings.Contains(string(raw), "extra.md") {
		t.Fatalf("兜底落点应让孤儿被收录进空表: %s", raw)
	}
	if rep.FixedCount() < 1 {
		t.Fatalf("应至少修复 1 处: %s", out.String())
	}

	// 场景 B（单元级）：完全无表结构时落点不存在——appendIndexRow 返回 false、
	// 内容不变。端到端造不出该路径：检查层「有清单才判」闸门保证孤儿动作出现时
	// 一定解析出过清单表（speccheck.go checkIndexOrphans），落点缺失只可能发生在
	// 收集与执行之间文件被外部改动，那是 applySpecEdits 行校验的另一道防线。
	if newContent, ok := appendIndexRow("# T\n\n## Guidelines Index\n\n暂无清单。\n", ".specrune/spec/backend/extra.md"); ok {
		t.Fatalf("无表结构不得产生落点: %s", newContent)
	}
	if _, changed := applySpecEdits("## Guidelines Index\n\n暂无清单。\n", []lineEdit{{appendRef: ".specrune/spec/backend/extra.md"}}); changed {
		t.Fatal("无表结构时不得改内容")
	}
}

// F10：`fix-remove` 不得丢内容——一行里除断链外还有活链接时，删整行会连活引用和
// 人写的说明一起删掉（`spec_check.auto_commit` 默认开会直接进 commit）。
//
// 对照：单链接的断链行照常删除，所以「不删」不是一刀切地降级。
func TestSpecFixRemoveKeepsRowWithOtherLinks(t *testing.T) {
	root, _ := specFixFixture(t)
	indexPath := filepath.Join(root, ".specrune", "spec", "backend", "index.md")
	mixed := "| 注入链 | [norm](./norm.md)、[gone](./gone.md) |"
	body := "# Backend\n\n## 何时读\n\n| 场景 | 先读 |\n|---|---|\n" + mixed + "\n\n" +
		"## 文件清单\n\n| 文件 | 说明 |\n|---|---|\n" +
		"| [norm](./norm.md) | 规范 |\n" +
		"| [stale](./stale.md) | 已删 |\n"
	if err := os.WriteFile(indexPath, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}

	var out strings.Builder
	rep, err := runSpecFix(root, loadSpecFixConfig(root), &out)
	if err != nil {
		t.Fatalf("runSpecFix: %v", err)
	}
	raw, _ := os.ReadFile(indexPath)
	got := string(raw)

	// 含活链接的行必须原样保留（逐字，包括人写的说明）。
	if !strings.Contains(got, mixed) {
		t.Fatalf("含活链接的行不得被删除：\n期望含: %s\n实际:\n%s", mixed, got)
	}
	// 报告必须如实标未修并说明理由。
	text := out.String()
	if !strings.Contains(text, "[未修]") || !strings.Contains(text, "该行还引用其它文件") {
		t.Fatalf("报告须标未修并说明理由: %s", text)
	}
	// 对照：单链接断链行照常删除。
	if strings.Contains(got, "./stale.md") {
		t.Fatalf("单链接断链行应被正常删除: %s", got)
	}
	if rep.FixedCount() < 1 {
		t.Fatalf("单链接断链行应记一处已修: %s", text)
	}
}

// F15：同一条断链在两行出现——前一行还引用别的文件（会被守卫拒删），后一行是独链行。
// 删除必须命中那条能安全删的独链行，不能因为首条命中被拒就整条漏修。
func TestSpecFixRemovesSingleLinkRowDegradedByMixedTwin(t *testing.T) {
	root, git := specFixFixture(t)
	indexPath := filepath.Join(root, ".specrune", "spec", "backend", "index.md")
	mixed := "| 注入链 | [norm](./norm.md)、[gone](./gone.md) |"
	solo := "| [gone](./gone.md) | 已删 |"
	body := "# Backend\n\n## 何时读\n\n| 场景 | 先读 |\n|---|---|\n" + mixed + "\n\n" +
		"## 文件清单\n\n| 文件 | 说明 |\n|---|---|\n" +
		"| [norm](./norm.md) | 规范 |\n" + solo + "\n"
	if err := os.WriteFile(indexPath, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	// gone.md 先入库再删：这样 index 里那两行都是 fix-remove（有 git 证据），
	// 走的正是「混合行被拒 → 独链行仍要删」这条路径。
	gonePath := filepath.Join(root, ".specrune", "spec", "backend", "gone.md")
	if err := os.WriteFile(gonePath, []byte("# Gone\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git.run("add", "-A")
	git.run("commit", "-q", "-m", "index with gone")
	if err := os.Remove(gonePath); err != nil {
		t.Fatal(err)
	}

	var out strings.Builder
	if _, err := runSpecFix(root, loadSpecFixConfig(root), &out); err != nil {
		t.Fatalf("runSpecFix: %v", err)
	}
	got, _ := os.ReadFile(indexPath)
	text := string(got)
	if !strings.Contains(text, mixed) {
		t.Fatalf("混合行必须原样保留：\n%s", text)
	}
	if strings.Contains(text, solo) {
		t.Fatalf("独链断链行应被删除，实际仍在：\n%s\n报告:\n%s", text, out.String())
	}
	if !strings.Contains(out.String(), "[已修]") {
		t.Fatalf("独链行应报已修: %s", out.String())
	}
}

// F13：判「还有别的链接」必须覆盖所有链接形态，不能只数 `.md`。下面三种行都含有
// 一条断链 + 一条活引用，删整行会把活引用和说明一起 commit。
func TestSpecFixRemoveKeepsRowWithNonMarkdownLinks(t *testing.T) {
	cases := []struct {
		name  string
		right string
	}{
		{"同行非 md 链接", "[schema](./schema.json)"},
		{"同行外链", "[upstream](https://example.com/spec)"},
		{"同行上层 proto", "[p](../proto/x.proto)"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root, git := specFixFixture(t)
			indexPath := filepath.Join(root, ".specrune", "spec", "backend", "index.md")
			row := "| 关联 | " + c.right + "、[gone](./gone.md) |"
			body := "# Backend\n\n## 文件清单\n\n| 文件 | 说明 |\n|---|---|\n" +
				"| [norm](./norm.md) | 规范 |\n" + row + "\n"
			if err := os.WriteFile(indexPath, []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
			// gone.md 先入库再删，让这条断链真的走 fix-remove 分支（守卫是这条分支的闸门）。
			gonePath := filepath.Join(root, ".specrune", "spec", "backend", "gone.md")
			if err := os.WriteFile(gonePath, []byte("# Gone\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			git.run("add", "-A")
			git.run("commit", "-q", "-m", "index with gone")
			if err := os.Remove(gonePath); err != nil {
				t.Fatal(err)
			}

			var out strings.Builder
			if _, err := runSpecFix(root, loadSpecFixConfig(root), &out); err != nil {
				t.Fatalf("runSpecFix: %v", err)
			}
			got, _ := os.ReadFile(indexPath)
			if !strings.Contains(string(got), row) {
				t.Fatalf("含活引用的行必须逐字保留：\n期望含: %s\n实际:\n%s", row, got)
			}
			if !strings.Contains(out.String(), "该行还引用其它文件") {
				t.Fatalf("报告须标未修并说明理由: %s", out.String())
			}
		})
	}
}

// F16-1：一行里断链 + 反引号写法示例时，`--fix` 不得删整行。
//
// 抽取与守卫共用同一份链接枚举（`lineLinkTargets`），示例在两侧都不算活引用；正因为
// 不算，删整行在「链接」口径上看似安全——被丢掉的却是人写的示例。旧实现正是这么删的：
// 抽取把示例当真链接（替它背书），守卫把示例剥掉（只剩断链）→ 删行 → 复检报出新孤儿。
// 所以示例不参与枚举，但**含行内代码的行一律不自动删**（review F16）。
func TestSpecFixBacktickExampleIsNotAnExcuseToDelete(t *testing.T) {
	root, git := specFixFixture(t)
	indexPath := filepath.Join(root, ".specrune", "spec", "backend", "index.md")
	row := "| 示例 | `[s](./sample.md)`、[gone](./gone.md) |"
	body := "# Backend\n\n## 文件清单\n\n| 文件 | 说明 |\n|---|---|\n" +
		"| [norm](./norm.md) | 规范 |\n" + row + "\n"
	if err := os.WriteFile(indexPath, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	// gone.md 先入库再删：这条断链才走 fix-remove（有 git 证据），守卫是它的闸门。
	gonePath := filepath.Join(root, ".specrune", "spec", "backend", "gone.md")
	if err := os.WriteFile(gonePath, []byte("# Gone\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git.run("add", "-A")
	git.run("commit", "-q", "-m", "index with gone")
	if err := os.Remove(gonePath); err != nil {
		t.Fatal(err)
	}

	var out strings.Builder
	rep, err := runSpecFix(root, loadSpecFixConfig(root), &out)
	if err != nil {
		t.Fatalf("runSpecFix: %v", err)
	}
	raw, _ := os.ReadFile(indexPath)
	if got := string(raw); got != body {
		t.Fatalf("含行内代码的行必须逐字保留。\n期望:\n%s\n实际:\n%s", body, got)
	}
	text := out.String()
	if !strings.Contains(text, "[未修]") || !strings.Contains(text, "行内代码") {
		t.Fatalf("报告须标未修并说明是行内代码挡住了删行: %s", text)
	}
	if rep.FixedCount() != 0 {
		t.Fatalf("拒删即不该记已修，fixed=%d\n%s", rep.FixedCount(), text)
	}

	// 收敛：没有任何写盘，第二次运行同样无改动。
	var out2 strings.Builder
	rep2, err := runSpecFix(root, loadSpecFixConfig(root), &out2)
	if err != nil {
		t.Fatalf("第二次 runSpecFix: %v", err)
	}
	raw2, _ := os.ReadFile(indexPath)
	if string(raw2) != body || rep2.FixedCount() != 0 {
		t.Fatalf("第二次运行不得产生改动（收敛），fixed=%d\n%s\n%s",
			rep2.FixedCount(), raw2, out2.String())
	}
}

// F16 抽取侧：反引号里的写法示例不是收录。只被示例提到的文件仍是孤儿——
// 旧抽取侧不剥反引号，于是「示例里提过」被当成「已收录」，与守卫侧口径打架。
func TestIndexBacktickExampleDoesNotCountAsListing(t *testing.T) {
	root := t.TempDir()
	writeSpecFile(t, root, ".specrune/spec/backend/index.md",
		"# Backend\n\n## 文件清单\n\n| 文件 | 说明 |\n|---|---|\n"+
			"| 示例 | `[s](./sample.md)`、[norm](./norm.md) |\n")
	writeSpecFile(t, root, ".specrune/spec/backend/norm.md", "# 规范\n")
	writeSpecFile(t, root, ".specrune/spec/backend/sample.md", "# 示例\n")

	problems, err := CheckSpecRefs(root)
	if err != nil {
		t.Fatal(err)
	}
	if got := findProblems(problems, RefKindIndexOrphan, ".specrune/spec/backend/sample.md"); len(got) != 1 {
		t.Fatalf("只出现在反引号示例里的文件应报 1 条 index-orphan，实际: %+v", problems)
	}
	if got := findProblems(problems, RefKindIndexOrphan, ".specrune/spec/backend/norm.md"); len(got) != 0 {
		t.Fatalf("真链接收录的文件不得报孤儿，实际: %+v", got)
	}
}

// F16-2：孤儿文件名带空格时，`--fix` 追加的行必须能被抽取侧认回来，否则每跑一次
// 追加一行、复检仍报孤儿——不收敛。旧的两套枚举正是这么打架的：抽取认 `](./a b.md)`、
// 守卫的 `[^)\s]+` 认不出，两边对同一行给出不同答案。
func TestSpecFixConvergesOnOrphanWithSpaceInName(t *testing.T) {
	root, _ := specFixFixture(t)
	indexPath := filepath.Join(root, ".specrune", "spec", "backend", "index.md")
	writeSpecFile(t, root, ".specrune/spec/backend/a b.md", "# A B\n")

	var out strings.Builder
	rep, err := runSpecFix(root, loadSpecFixConfig(root), &out)
	if err != nil {
		t.Fatalf("runSpecFix: %v", err)
	}
	if rep.FixedCount() != 1 {
		t.Fatalf("带空格的孤儿应被收录一处，fixed=%d\n%s", rep.FixedCount(), out.String())
	}
	raw, _ := os.ReadFile(indexPath)
	after := string(raw)
	if !strings.Contains(after, "| [a b](./a b.md) | To fill |") {
		t.Fatalf("新行应写进候选表且格数跟表头（2 列）:\n%s", after)
	}
	if refs := parseIndexList(".specrune/spec/backend/index.md", after); !slices.Contains(refs, ".specrune/spec/backend/a b.md") {
		t.Fatalf("追加行必须被抽取侧认回，实际: %v\n%s", refs, after)
	}
	problems, err := CheckSpecRefs(root)
	if err != nil {
		t.Fatal(err)
	}
	if got := findProblems(problems, RefKindIndexOrphan, ".specrune/spec/backend/a b.md"); len(got) != 0 {
		t.Fatalf("收录后不得再报该孤儿，实际: %+v", got)
	}

	// 收敛：第二次运行没有任何改动（文件逐字不变、无已修条目）。
	var out2 strings.Builder
	rep2, err := runSpecFix(root, loadSpecFixConfig(root), &out2)
	if err != nil {
		t.Fatalf("第二次 runSpecFix: %v", err)
	}
	raw2, _ := os.ReadFile(indexPath)
	if string(raw2) != after || rep2.FixedCount() != 0 {
		t.Fatalf("第二次运行不得产生改动（收敛），fixed=%d\n期望:\n%s\n实际:\n%s\n%s",
			rep2.FixedCount(), after, raw2, out2.String())
	}
}

// F16-3：三种目标写法归一后必须被同一份枚举认出——标题式与尖括号式都是收录，
// 图片不是 `.md` 收录但仍是「别的链接」（含图片的行不自动删）。
func TestIndexRowLinkTargetForms(t *testing.T) {
	body := "# Backend\n\n## 文件清单\n\n| 文件 | 说明 |\n|---|---|\n" +
		"| [a](./a.md \"标题\") | 甲 |\n" +
		"| [b](<./b.md>) | 乙 |\n" +
		"| [c](./a b.md) | 丙 |\n"
	// parseIndexList 返回排序后的清单（空格 < `.`，所以 `a b.md` 排在 `a.md` 前）。
	want := []string{
		".specrune/spec/backend/a b.md",
		".specrune/spec/backend/a.md",
		".specrune/spec/backend/b.md",
	}
	if refs := parseIndexList(".specrune/spec/backend/index.md", body); !slices.Equal(refs, want) {
		t.Fatalf("标题式、尖括号式与带空格目标都应算收录，期望 %v，实际: %v", want, refs)
	}

	root := t.TempDir()
	writeSpecFile(t, root, ".specrune/spec/backend/index.md", body)
	for _, rel := range []string{"a.md", "b.md", "a b.md"} {
		writeSpecFile(t, root, ".specrune/spec/backend/"+rel, "# "+rel+"\n")
	}
	problems, err := CheckSpecRefs(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, rel := range want {
		if got := findProblems(problems, RefKindIndexOrphan, rel); len(got) != 0 {
			t.Errorf("%q 已被收录，不得报孤儿: %+v", rel, got)
		}
	}
}

// F20：`<目标> "标题"` 是 CommonMark 合法写法（带空格的目标必须这么写），归一顺序
// 错了就会把 `> "标题"` 留在目标里、认不出这是收录，于是已收录的文件被误报孤儿。
// 归一顺序必须是「先截标题、再剥 `<>`」——反过来的话 `CutSuffix(">")` 在标题上落空。
func TestIndexRowLinkTargetAngleBracketWithTitle(t *testing.T) {
	body := "# Backend\n\n## 文件清单\n\n| 文件 | 说明 |\n|---|---|\n" +
		"| [a](<./a.md> \"tt\") | 甲 |\n"
	want := []string{".specrune/spec/backend/a.md"}
	if got := parseIndexList(".specrune/spec/backend/index.md", body); !slices.Equal(got, want) {
		t.Fatalf("`<目标> \"标题\"` 是收录，期望 %v，实际: %v", want, got)
	}

	root := t.TempDir()
	writeSpecFile(t, root, ".specrune/spec/backend/index.md", body)
	writeSpecFile(t, root, ".specrune/spec/backend/a.md", "# a\n")
	problems, err := CheckSpecRefs(root)
	if err != nil {
		t.Fatal(err)
	}
	if got := findProblems(problems, RefKindIndexOrphan, ".specrune/spec/backend/a.md"); len(got) != 0 {
		t.Fatalf("已被收录的文件不得报孤儿: %+v", got)
	}
}

// F20（守卫侧）：`<目标> "标题"` 里的断链必须被认出来并交给守卫，而同一行里的另一个
// 活链接要挡住删行——两者都依赖同一份归一。
//
// 这条在修好归一之前是**红**的，但原因不同于上一条：那时 `<./gone.md> "tt"` 整个认
// 不出来，连 index-ref 都不报，于是没有任何 `[未修]` 依据。修好后 gone.md 被认出，
// 行里还有 `[ok](./ok.md)`（文件存在、被收录）→ 守卫拒删、逐字保留。它防的是「归一
// 顺序」与「删行守卫」两条链上的联合退步，不只是防回归。
func TestIndexRowLinkTargetAngleBracketWithTitleKeepsRowWithOtherLinks(t *testing.T) {
	root, git := specFixFixture(t)
	indexPath := filepath.Join(root, ".specrune", "spec", "backend", "index.md")
	row := "| 关联 | [x](<./gone.md> \"tt\") 与 [ok](./ok.md) |"
	body := "# Backend\n\n## 文件清单\n\n| 文件 | 说明 |\n|---|---|\n" +
		"| [norm](./norm.md) | 规范 |\n" + row + "\n"
	if err := os.WriteFile(indexPath, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"gone.md", "ok.md"} {
		p := filepath.Join(root, ".specrune", "spec", "backend", rel)
		if err := os.WriteFile(p, []byte("# "+rel+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	git.run("add", "-A")
	git.run("commit", "-q", "-m", "index with angle bracket row")
	gonePath := filepath.Join(root, ".specrune", "spec", "backend", "gone.md")
	if err := os.Remove(gonePath); err != nil {
		t.Fatal(err)
	}

	var out strings.Builder
	if _, err := runSpecFix(root, loadSpecFixConfig(root), &out); err != nil {
		t.Fatalf("runSpecFix: %v", err)
	}
	got, _ := os.ReadFile(indexPath)
	if !strings.Contains(string(got), row) {
		t.Fatalf("含活链接的行必须逐字保留：\n期望含: %s\n实际:\n%s", row, got)
	}
	if text := out.String(); !strings.Contains(text, "[未修]") ||
		!strings.Contains(text, "该行还引用其它文件") {
		t.Fatalf("报告须标未修并说明理由: %s", text)
	}
}

// F16-3（守卫侧）：图片链接不是 `.md` 收录，但它是人维护的活引用——删整行会连它
// 一起丢掉，所以守卫必须算作「别的链接」而拒删。
func TestSpecFixRemoveKeepsRowWithImageLink(t *testing.T) {
	root, git := specFixFixture(t)
	indexPath := filepath.Join(root, ".specrune", "spec", "backend", "index.md")
	row := "| 关联 | ![i](./i.png)、[gone](./gone.md) |"
	body := "# Backend\n\n## 文件清单\n\n| 文件 | 说明 |\n|---|---|\n" +
		"| [norm](./norm.md) | 规范 |\n" + row + "\n"
	if err := os.WriteFile(indexPath, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	gonePath := filepath.Join(root, ".specrune", "spec", "backend", "gone.md")
	if err := os.WriteFile(gonePath, []byte("# Gone\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git.run("add", "-A")
	git.run("commit", "-q", "-m", "index with gone")
	if err := os.Remove(gonePath); err != nil {
		t.Fatal(err)
	}

	var out strings.Builder
	if _, err := runSpecFix(root, loadSpecFixConfig(root), &out); err != nil {
		t.Fatalf("runSpecFix: %v", err)
	}
	got, _ := os.ReadFile(indexPath)
	if !strings.Contains(string(got), row) {
		t.Fatalf("含图片链接的行必须逐字保留：\n期望含: %s\n实际:\n%s", row, got)
	}
	if !strings.Contains(out.String(), "该行还引用其它文件") {
		t.Fatalf("报告须标未修并说明理由: %s", out.String())
	}
}

// F17：追加行的格数跟着候选表表头派生，不写死三格——写死会往两列的清单表里插三格。
func TestAppendIndexRowCellCountFollowsHeader(t *testing.T) {
	cases := []struct {
		name  string
		table string
		want  string
	}{
		{
			name:  "两列候选表",
			table: "| 文件 | 说明 |\n|---|---|\n| [norm](./norm.md) | 规范 |\n",
			want:  "| [extra](./extra.md) | To fill |",
		},
		{
			name:  "三列候选表",
			table: "| 文件 | 覆盖 | 备注 |\n|---|---|---|\n| [norm](./norm.md) | 规范 | 备注 |\n",
			want:  "| [extra](./extra.md) | To fill | To fill |",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			body := "# I\n\n## 文件清单\n\n" + c.table
			got, ok := appendIndexRow(body, ".specrune/spec/backend/extra.md")
			if !ok {
				t.Fatalf("唯一候选表应能追加:\n%s", body)
			}
			lines := strings.Split(strings.TrimRight(got, "\n"), "\n")
			if last := lines[len(lines)-1]; last != c.want {
				t.Fatalf("新行应为 %q，实际 %q\n%s", c.want, last, got)
			}
			header, row := strings.Split(c.table, "\n")[0], c.want
			if strings.Count(header, "|") != strings.Count(row, "|") {
				t.Fatalf("新行格数必须与表头一致：表头 %q / 新行 %q", header, row)
			}
		})
	}
}

// 两份产品模板的 index 各只有一张候选表壳：下游项目开箱即可自动收录，不需要人先选表。
// 候选唯一性判错会让 `specs --fix` 在所有新项目里退化成「只报告」。
func TestTemplateIndexHasSingleAppendCandidate(t *testing.T) {
	cases := []struct {
		dir   string
		docFn func() string
	}{
		{".specrune/spec/backend", func() string { return layerIndexDoc("backend", "") }},
		{".specrune/spec/frontend", func() string { return layerIndexDoc("frontend", "") }},
	}
	for _, c := range cases {
		t.Run(filepath.Base(c.dir), func(t *testing.T) {
			doc := c.docFn()
			anchor, cands := indexAppendAnchor(c.dir, doc)
			if len(cands) != 1 || anchor == 0 {
				t.Fatalf("模板 index 应恰好 1 张候选表并给出落点，实际 anchor=%d cands=%d", anchor, len(cands))
			}
			// 格数跟表头：两份模板都是 3 列表，新行 = 链接 + 2 个占位格（review F17）。
			newRow := "| [extra](./extra.md) | To fill | To fill |"
			got, ok := appendIndexRow(doc, c.dir+"/extra.md")
			if !ok {
				t.Fatalf("模板 index 应能自动追加")
			}
			lines, anchorLine := strings.Split(got, "\n"), strings.Split(doc, "\n")[anchor-1]
			at := slices.Index(lines, anchorLine)
			if at < 0 || at+1 >= len(lines) || lines[at+1] != newRow {
				t.Fatalf("新行应紧跟在候选表末条数据行之后，实际:\n%s", got)
			}
		})
	}
}

// 端到端：index 只有一张候选表（清单表；导航表不链接同层 md，不算候选）时，
// `specs --fix` 的新行落进那张表的末条数据行之后，导航表逐字未变。
// 只看 anchor 数字不够——落点错位的后果是内容长在错的表里。
func TestSpecFixAppendsIntoLastCandidateTable(t *testing.T) {
	root, _ := specFixFixture(t)
	indexPath := filepath.Join(root, ".specrune", "spec", "backend", "index.md")
	// 导航表只写场景与描述，不链接同层文件 → 不是候选表。
	nav := "| 场景 | 先读 |\n|---|---|\n" +
		"| 写规范 | 见文件清单 |\n" +
		"| 读规范 | 见文件清单 |\n" +
		"| 双读 | 见文件清单 |\n" +
		"| 再读 | 见文件清单 |\n"
	listHdr := "| 文件 | 说明 |\n|---|---|\n"
	body := "# Backend\n\n## 何时读\n\n" + nav + "\n## 文件清单\n\n" + listHdr +
		"| [norm](./norm.md) | 规范 |\n"
	if err := os.WriteFile(indexPath, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".specrune", "spec", "backend", "extra.md"),
		[]byte("# Extra\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	var out strings.Builder
	rep, err := runSpecFix(root, loadSpecFixConfig(root), &out)
	if err != nil {
		t.Fatalf("runSpecFix: %v", err)
	}
	raw, _ := os.ReadFile(indexPath)
	got := string(raw)

	if !strings.Contains(got, nav) {
		t.Fatalf("导航表必须逐字未变：\n期望含:\n%s\n实际:\n%s", nav, got)
	}
	newRow := "| [extra](./extra.md) | To fill |"
	found := strings.Contains(got, newRow)
	if !found || !strings.Contains(got, listHdr+"| [norm](./norm.md) | 规范 |\n"+newRow) {
		t.Fatalf("新行应追加在清单表末条数据行之后，实际:\n%s\n报告:\n%s", got, out.String())
	}
	if !rep.Committed || rep.FixedCount() != 1 {
		t.Fatalf("应修一处并独立 commit: fixed=%d committed=%v", rep.FixedCount(), rep.Committed)
	}
}

// F14（端到端）：本仓 `.specrune/spec/index.md` 的真实形态——文件清单 22 条同层链接、
// 另有 `## 何时读` 导航表 7 条同层链接（共 2 张候选表）。`--fix` 必须报未修并列出候选，
// **文件逐字未变**。
//
// 旧实现取「文档顺序最后一张候选表」，落点会选中 `## 何时读`，再把三格新行插进那张两列
// 的表——既写坏表格，也把孤儿收录到导航表。「哪张是清单表」结构上判不出来，所以答案
// 是不猜：报未修让人一次选对。
func TestSpecFixIndexAppendRefusesMultipleCandidateTables(t *testing.T) {
	root, _ := specFixFixture(t)
	indexPath := filepath.Join(root, ".specrune", "spec", "backend", "index.md")
	mustWrite := func(rel, body string) {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	var b strings.Builder
	b.WriteString("# Backend\n\n## 文件清单（Guidelines Index）\n\n### 行为契约（本目录）\n\n| 文件 | 覆盖 |\n|---|---|\n")
	for i := range 22 {
		name := fmt.Sprintf("s%02d", i)
		fmt.Fprintf(&b, "| [%s](./%s.md) | 条目 |\n", name, name)
		mustWrite(".specrune/spec/backend/"+name+".md", "# 条目\n")
	}
	b.WriteString("\n### 实现约定与写作指南（子目录）\n\n| 主题 | 链接 |\n|---|---|\n" +
		"| 规范 | [systems](./sub/systems.md) |\n")
	mustWrite(".specrune/spec/backend/sub/systems.md", "# 子目录\n")
	b.WriteString("\n## 何时读\n\n| 场景 | 先读 |\n|---|---|\n")
	for i := range 5 {
		fmt.Fprintf(&b, "| 场景 %d | [s%02d](./s%02d.md) |\n", i, i, i)
	}
	b.WriteString("| 双读 | [s05](./s05.md)、[s06](./s06.md) |\n" +
		"| 三读 | [s00](./s00.md)、[s01](./s01.md)、[s02](./s02.md) |\n")
	body := b.String()
	if err := os.WriteFile(indexPath, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	mustWrite(".specrune/spec/backend/extra.md", "# Extra\n")

	// 单元层先确认：2 张候选、无落点。
	if anchor, cands := indexAppendAnchor(".specrune/spec/backend", body); anchor != 0 || len(cands) != 2 {
		t.Fatalf("真实 index 形态应报 2 张候选且无落点，实际 anchor=%d cands=%d", anchor, len(cands))
	}

	var out strings.Builder
	rep, err := runSpecFix(root, loadSpecFixConfig(root), &out)
	if err != nil {
		t.Fatalf("runSpecFix: %v", err)
	}
	raw, _ := os.ReadFile(indexPath)
	if string(raw) != body {
		t.Fatalf("多候选时文件必须逐字未变。\n期望:\n%s\n实际:\n%s", body, raw)
	}
	text := out.String()
	if !strings.Contains(text, "[未修]") || !strings.Contains(text, "2 张候选表") ||
		!strings.Contains(text, "L7") || !strings.Contains(text, "L40") {
		t.Fatalf("报告须标未修并列出候选表位置（表头行号 + 原文）: %s", text)
	}
	if rep.FixedCount() != 0 {
		t.Fatalf("多候选时不该有已修条目: fixed=%d\n%s", rep.FixedCount(), text)
	}
}

// 散文 markdown 链接的 path-ref 不进自动修复（F8）：链接 Ref 按所在文件目录解析，
// 而 fix 的改名前身查找与行定位都按仓库根解释——基准错位会把「已修 root-new.md」
// 写进报告、复检仍红。本用例按审查台账的复现步骤构造：根 old.md 改名 root-new.md，
// 散文写 `[坏](old.md)`；fix 必须跳过、不改文件、不 commit、说明需手工修。
func TestSpecFixSkipsProseLinks(t *testing.T) {
	root, git := specFixFixture(t)
	must := func(rel, body string) {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	must("old.md", "# 旧\n")
	must(".specrune/spec/architecture.md", "# 行为权威\n\n[坏](old.md) 链接悬空。\n")
	git.run("add", "-A")
	git.run("commit", "-q", "-m", "add prose link to old.md")
	// 改名（git 认得出 R 记录），随后 touch spec 避开「只有代码动过」分支。
	git.run("mv", "old.md", "root-new.md")
	git.run("commit", "-q", "-m", "rename old.md")
	must(".specrune/spec/architecture.md", "# 行为权威\n\n[坏](old.md) 链接悬空。改后。\n")
	git.run("add", "-A")
	git.run("commit", "-q", "-m", "touch spec after rename")

	var out strings.Builder
	rep, err := runSpecFix(root, loadSpecFixConfig(root), &out)
	if err != nil {
		t.Fatalf("runSpecFix: %v", err)
	}
	text := out.String()
	if !strings.Contains(text, "散文链接需手工修") {
		t.Fatalf("报告必须说明散文链接需手工修: %s", text)
	}
	if strings.Contains(text, "已修 old.md") {
		t.Fatalf("散文链接不得被报告为已修: %s", text)
	}
	raw, _ := os.ReadFile(filepath.Join(root, ".specrune", "spec", "architecture.md"))
	if body := string(raw); !strings.Contains(body, "[坏](old.md)") || strings.Contains(body, "root-new.md") {
		t.Fatalf("散文文件不得被改写: %s", body)
	}
	if rep.Committed {
		t.Fatal("无可修点时不应 commit")
	}
	// 复检：真错误仍在（这正是「不修」的诚实性——不假装修好）。
	problems, err := CheckSpecRefs(root)
	if err != nil {
		t.Fatal(err)
	}
	if got := findProblems(problems, RefKindPath, "old.md"); len(got) != 1 {
		t.Fatalf("复检应仍报 1 条 path-ref（未修就是未修），实际: %+v", problems)
	}
}

// 无 git 目录：降级为只报告，不改文件、不崩溃。
func TestSpecFixNoGitDegradesToReportOnly(t *testing.T) {
	root, _ := specFixFixture(t)
	if err := os.RemoveAll(filepath.Join(root, ".git")); err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	rep, err := runSpecFix(root, loadSpecFixConfig(root), &out)
	if err != nil {
		t.Fatalf("无 git 不应报错: %v", err)
	}
	if rep.Committed {
		t.Fatal("无 git 不应有 commit")
	}
	if !strings.Contains(out.String(), "只报告") {
		t.Fatalf("应说明降级: %s", out.String())
	}
	raw, _ := os.ReadFile(filepath.Join(root, ".specrune", "spec", "backend", "norm.md"))
	if !strings.Contains(string(raw), "`src/old.ts`") {
		t.Fatalf("降级模式不得改文件: %s", raw)
	}
}

// auto_commit 关闭：文件被修，但不 commit（CI 场景）。
func TestSpecFixAutoCommitDisabled(t *testing.T) {
	root, git := specFixFixture(t)
	// path-ref 场景：先改名目标并 commit，再 touch spec（顺序承重，见
	// TestSpecFixPathRefRewrite 的注释）。
	if err := os.Rename(filepath.Join(root, "src", "old.ts"), filepath.Join(root, "src", "new.ts")); err != nil {
		t.Fatal(err)
	}
	git.run("add", "-A")
	git.run("commit", "-q", "-m", "rename")
	normPath := filepath.Join(root, ".specrune", "spec", "backend", "norm.md")
	if err := os.WriteFile(normPath,
		[]byte("# 规范\n\n入口见 `src/old.ts`，保留件见 `src/keep.ts`。新增说明。\n\n"+
			"## 契约 {#contract}\n\n```assert\nhas-count src/keep.ts TODO 2\n```\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git.run("add", "-A")
	git.run("commit", "-q", "-m", "touch spec after rename")

	// 打开 spec_check.auto_commit: false
	if err := os.WriteFile(filepath.Join(root, ".specrune", "config.yaml"),
		[]byte("session_auto_commit: false\nspec_check:\n  auto_commit: false\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	before := gitCommitCount(t, root)
	var out strings.Builder
	rep, err := runSpecFix(root, loadSpecFixConfig(root), &out)
	if err != nil {
		t.Fatalf("runSpecFix: %v", err)
	}
	if rep.Committed {
		t.Fatal("auto_commit: false 时不得 commit")
	}
	if got := gitCommitCount(t, root); got != before {
		t.Fatalf("提交数不应变化：before=%d after=%d", before, got)
	}
	raw, _ := os.ReadFile(normPath)
	if !strings.Contains(string(raw), "`src/new.ts`") {
		t.Fatalf("文件本身应被修复: %s", raw)
	}
	if !strings.Contains(out.String(), "未提交") {
		t.Fatalf("应如实报告未提交: %s", out.String())
	}
}

// TestSpecFixAppendsIntoEmptyTemplateShell 是端到端的那条：产品模板的空表壳
// 必须真的接住 `--fix` 的追加行。
//
// 审阅时发现 `--fix` 报「0 处修复 / 0 处跳过」——因为孤儿检测在零表行时整段跳过，
// 空表壳永远等不到要追加的行。这条测试从「init 之后新加一个规范文件」出发，
// 走完整的 runSpecFix，锁住「开箱即可自动收录」这句承诺。
func TestSpecFixAppendsIntoEmptyTemplateShell(t *testing.T) {
	root, git := specFixFixture(t)

	// 换成产品模板的形态：只有表头 + 分隔行。
	indexPath := filepath.Join(root, ".specrune", "spec", "backend", "index.md")
	if err := os.WriteFile(indexPath, []byte(
		"# Backend Specs\n\n## Files in this layer\n\n| File | Covers | Status |\n|------|--------|--------|\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git.run("add", "-A")
	git.run("commit", "-q", "-m", "empty shell index")

	// 之后新加的规范文件：孤儿，必须被 --fix 收进那张空表。
	if err := os.WriteFile(filepath.Join(root, ".specrune", "spec", "backend", "errors.md"), []byte("# 错误\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git.run("add", "-A")
	git.run("commit", "-q", "-m", "add errors.md")

	var out strings.Builder
	rep, err := runSpecFix(root, loadSpecFixConfig(root), &out)
	if err != nil {
		t.Fatalf("runSpecFix: %v", err)
	}
	if rep.FixedCount() < 1 {
		t.Fatalf("空表壳应接住追加行: %s", out.String())
	}
	raw, _ := os.ReadFile(indexPath)
	if !strings.Contains(string(raw), "[errors](./errors.md)") {
		t.Fatalf("空表壳里应出现 errors.md 的行: %s", raw)
	}
	if !strings.Contains(string(raw), "|------|--------|--------|") {
		t.Fatalf("追加不得破坏分隔行的三列: %s", raw)
	}
}
