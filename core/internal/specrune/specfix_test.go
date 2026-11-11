package specrune

import (
	"os"
	"os/exec"
	"path/filepath"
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
