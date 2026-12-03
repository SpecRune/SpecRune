package specrune

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"specrune/internal/specrune/assets"
)

// 本文件的测试集中在「所有权」上。
//
// 这几个命令（update / uninstall / ablate / restore）共用一个事实来源：
// .template-hashes.json。清单错一次，uninstall 就删错文件。所以这里的用例
// 大多不是「功能对不对」，而是「会不会误伤用户」。

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("建目录失败 %s: %v", path, err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("写文件失败 %s: %v", path, err)
	}
}

// mkWorkflowDir 建立 .specrune/ 目录。
//
// 不能用「写一个叫 .specrune 的文件」来占位：后续 MkdirAll 会失败，
// 而失败信息（"系统找不到指定的路径"）完全指不到真正的原因。
func mkWorkflowDir(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(dir, DirWorkflow), 0o755); err != nil {
		t.Fatalf("建 .specrune/ 失败: %v", err)
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读文件失败 %s: %v", path, err)
	}
	return string(raw)
}

func TestComputeHashNormalizesCRLF(t *testing.T) {
	lf := ComputeHash("a\nb\n")
	crlf := ComputeHash("a\r\nb\r\n")
	if lf != crlf {
		t.Fatalf("CRLF 与 LF 的同一份逻辑内容必须得到同一个哈希：%q vs %q", lf, crlf)
	}
	if ComputeHash("a\nb\n") == ComputeHash("a\nc\n") {
		t.Fatal("不同内容不能得到同一个哈希")
	}
}

func TestLoadHashesDropsLegacyFlatFormat(t *testing.T) {
	dir := t.TempDir()
	mkWorkflowDir(t, dir)
	// 旧扁平格式：没有 __version。
	writeFile(t, HashesPath(dir), `{"foo/bar.md":"deadbeef"}`)
	if got := LoadHashes(dir); len(got) != 0 {
		t.Fatalf("旧扁平格式必须被丢弃，实际读到 %d 条", len(got))
	}

	writeFile(t, HashesPath(dir), `{ not json`)
	if got := LoadHashes(dir); len(got) != 0 {
		t.Fatalf("非法 JSON 必须被当成空清单，实际读到 %d 条", len(got))
	}

	// v1 schema 也要丢弃：只有 v2 是契约。
	writeFile(t, HashesPath(dir), `{"__version":1,"hashes":{"a":"b"}}`)
	if got := LoadHashes(dir); len(got) != 0 {
		t.Fatalf("v1 schema 必须被丢弃，实际读到 %d 条", len(got))
	}
}

func TestHashesRoundTrip(t *testing.T) {
	dir := t.TempDir()
	mkWorkflowDir(t, dir)
	want := TemplateHashes{"a/b.md": ComputeHash("hello"), "c.md": ComputeHash("world")}
	if err := SaveHashes(dir, want); err != nil {
		t.Fatalf("保存失败: %v", err)
	}
	got := LoadHashes(dir)
	if len(got) != 2 || got["a/b.md"] != want["a/b.md"] {
		t.Fatalf("往返不一致: %#v", got)
	}
	raw := readFile(t, HashesPath(dir))
	var parsed struct {
		Version int `json:"__version"`
	}
	if err := json.Unmarshal([]byte(raw), &parsed); err != nil || parsed.Version != 2 {
		t.Fatalf("落盘必须是 v2 schema: %v / %d", err, parsed.Version)
	}
}

func TestRemoveAndRenameHash(t *testing.T) {
	dir := t.TempDir()
	mkWorkflowDir(t, dir)
	if err := SaveHashes(dir, TemplateHashes{"a.md": "1", "b.md": "2"}); err != nil {
		t.Fatal(err)
	}
	if err := RemoveHash(dir, "a.md"); err != nil {
		t.Fatal(err)
	}
	if _, ok := LoadHashes(dir)["a.md"]; ok {
		t.Fatal("删除后不应还有该条目")
	}
	if err := RenameHash(dir, "b.md", "c.md"); err != nil {
		t.Fatal(err)
	}
	got := LoadHashes(dir)
	if got["c.md"] != "2" {
		t.Fatalf("重命名后值必须跟着走: %#v", got)
	}
	// 不存在的旧键应当是静默 no-op，而不是报错。
	if err := RenameHash(dir, "nope.md", "d.md"); err != nil {
		t.Fatalf("重命名不存在的键不应报错: %v", err)
	}
}

func TestIsTemplateModifiedConservativeWhenUntracked(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "a.md"), "content")
	// 没有存过哈希 → 保守判为「改过」，这样它会进入需要确认的队列，
	// 而不是被模板静默覆盖。
	if !IsTemplateModified(dir, "a.md", TemplateHashes{}) {
		t.Fatal("未追踪的文件必须判为已改动")
	}
	hashes := TemplateHashes{"a.md": ComputeHash("content")}
	if IsTemplateModified(dir, "a.md", hashes) {
		t.Fatal("哈希对得上时不应判为已改动")
	}
	// 文件不存在 → 不算改动。
	if IsTemplateModified(dir, "missing.md", hashes) {
		t.Fatal("不存在的文件不应判为已改动")
	}
}

func TestShouldExcludeFromHash(t *testing.T) {
	cases := map[string]bool{
		".specrune/.version":                         true,
		".specrune/.template-hashes.json":            true,
		".specrune/.developer":                       true,
		".specrune/spec/backend/index.md":            true,
		".specrune/tasks/01-01-x/task.json":          true,
		".specrune/workspace/alice/j.md":             true,
		".specrune/sessions/20261001T000000-aaaa.md": true,
		".specrune/workflow.md":                      false,
		".specrune/config.yaml":                      false,
		".specrune/agents/architect.md":              false,
	}
	for path, want := range cases {
		if got := ShouldExcludeFromHash(path); got != want {
			t.Errorf("ShouldExcludeFromHash(%q) = %v, 期望 %v", path, got, want)
		}
	}
}

func TestInitializeHashesUsesTrackedPathsOnly(t *testing.T) {
	dir := t.TempDir()
	// 我们写出的文件。
	writeFile(t, filepath.Join(dir, ".agents/skills/x/SKILL.md"), "ours")
	// 用户自己的技能，躺在同一个受管根里但**没有**被我们写出。
	writeFile(t, filepath.Join(dir, ".agents/skills/mine/SKILL.md"), "user skill")
	// .specrune/ 走递归扫描。
	writeFile(t, filepath.Join(dir, DirWorkflow, "workflow.md"), "wf")

	n, err := InitializeHashes(dir, InitializeHashesOptions{
		TrackedPaths: map[string]bool{".agents/skills/x/SKILL.md": true},
	})
	if err != nil {
		t.Fatalf("InitializeHashes 失败: %v", err)
	}
	hashes := LoadHashes(dir)
	if _, ok := hashes[".agents/skills/mine/SKILL.md"]; ok {
		t.Fatal("未被写出的用户文件绝不能进清单——uninstall 会逐条 unlink 它")
	}
	if _, ok := hashes[".agents/skills/x/SKILL.md"]; !ok {
		t.Fatal("本次写出的受管文件必须进清单")
	}
	if _, ok := hashes[".specrune/workflow.md"]; !ok {
		t.Fatal(".specrune/ 下的文件必须进清单（update 的三向合并靠它）")
	}
	if n != len(hashes) {
		t.Fatalf("返回值 %d 应等于条目数 %d", n, len(hashes))
	}
}

func TestInitializeHashesMergeKeepsHistory(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, ".agents/skills/a/SKILL.md"), "ours")
	if _, err := InitializeHashes(dir, InitializeHashesOptions{
		TrackedPaths: map[string]bool{".agents/skills/a/SKILL.md": true},
	}); err != nil {
		t.Fatal(err)
	}
	// 升级补装技能：只记录新写入，merge 必须保留历史条目。
	writeFile(t, filepath.Join(dir, ".agents/skills/b/SKILL.md"), "ext")
	if _, err := InitializeHashes(dir, InitializeHashesOptions{
		TrackedPaths: map[string]bool{".agents/skills/b/SKILL.md": true},
		Merge:        true,
	}); err != nil {
		t.Fatal(err)
	}
	hashes := LoadHashes(dir)
	if _, ok := hashes[".agents/skills/a/SKILL.md"]; !ok {
		t.Fatal("merge 模式必须保留历史条目")
	}
	if _, ok := hashes[".agents/skills/b/SKILL.md"]; !ok {
		t.Fatal("merge 模式必须纳入本次写入")
	}
}

// TestReinitDoesNotPolluteBaselineForEditedFile 锁住「重跑 init 不把用户改动刷成
// 哈希基线」：安装器的跳过分支曾无条件认领，InitializeHashes 随即重读磁盘写
// 哈希——用户改过的生成文件于是拿到一份「改动版基线」，后续 update 判成
// auto-update 静默覆盖。认领必须只在磁盘内容与本次模板一致时发生。
func TestReinitDoesNotPolluteBaselineForEditedFile(t *testing.T) {
	root := t.TempDir()
	params := InitParams{Developer: "alice"}
	if _, err := InitProject(root, params); err != nil {
		t.Fatal(err)
	}
	// init 不再装技能；这里显式模拟一次项目 scope 安装，建立技能模板基线。
	rec := NewWriteRecorder()
	if _, err := InstallSharedSkills(root, false, rec); err != nil {
		t.Fatal(err)
	}
	if _, err := InitializeHashes(root, InitializeHashesOptions{TrackedPaths: rec.Tracked()}); err != nil {
		t.Fatal(err)
	}
	if _, err := InstallSkills(SkillsOptions{Adapter: "opencode", Scope: SkillsScopeProject, Dir: root}); err != nil {
		t.Fatal(err)
	}
	skill := assets.Skills()[0]
	rel := SharedSkillDir + "/" + skill.Name + "/" + skill.Rel
	abs := filepath.Join(root, filepath.FromSlash(rel))
	baseline := LoadHashes(root)[rel]
	if baseline == "" {
		t.Fatalf("显式安装技能后应记下 %s 的基线", rel)
	}

	const edited = "user edited agent"
	writeFile(t, abs, edited)
	if _, err := InitProject(root, params); err != nil {
		t.Fatal(err)
	}

	// 重跑 init 不得改动磁盘，也不得把基线刷成改动后的内容。
	if got := readFile(t, abs); got != edited {
		t.Errorf("重跑 init 改动了磁盘: %q", got)
	}
	if got := LoadHashes(root)[rel]; got != baseline {
		t.Errorf("重跑 init 污染了基线: %q -> %q", baseline, got)
	}
	if LoadHashes(root)[rel] == ComputeHash(edited) {
		t.Fatal("基线被换成了用户改动后的内容")
	}

	// update 侧分类必须落 Conflict（需要用户决定），而不是 auto-update。
	changes, err := AnalyzeChanges(root, MergeProjectSkillHashes(root, LoadHashes(root)), UpdateTemplateSet(root), nil)
	if err != nil {
		t.Fatal(err)
	}
	conflict := false
	for _, c := range changes.Conflict {
		if c.RelativePath == rel {
			conflict = true
		}
	}
	if !conflict {
		var auto []string
		for _, c := range changes.AutoUpdate {
			auto = append(auto, c.RelativePath)
		}
		t.Fatalf("%s 应落 Conflict（用户改过、基线未变），auto-update=%v", rel, auto)
	}
	if got := readFile(t, abs); got != edited {
		t.Errorf("分类过程不得改动磁盘: %q", got)
	}
}

// TestReinitDoesNotPolluteBaselineForEditedWorkflow 是上一条在 `.specrune/` 侧的
// 对偶：write 闭包的跳过分支曾无条件认领，InitializeHashes 的递归扫描随即重读
// 磁盘写哈希——用户改过的 workflow.md 于是拿到一份「改动版基线」，后续 update
// 判成 auto-update 静默覆盖。跳过时的认领必须只在磁盘内容与模板一致时发生，
// Merge 模式的递归扫描只刷新被认领的条目。
func TestReinitDoesNotPolluteBaselineForEditedWorkflow(t *testing.T) {
	root := t.TempDir()
	params := InitParams{Developer: "alice"}
	if _, err := InitProject(root, params); err != nil {
		t.Fatal(err)
	}
	rel := DirWorkflow + "/" + FileWorkflowMD
	abs := filepath.Join(root, filepath.FromSlash(rel))
	baseline := LoadHashes(root)[rel]
	if baseline == "" {
		t.Fatalf("首次 init 应记下 %s 的基线", rel)
	}

	const edited = "# 用户改过的流程\n"
	writeFile(t, abs, edited)
	if _, err := InitProject(root, params); err != nil {
		t.Fatal(err)
	}

	// 重跑 init 不得改动磁盘，也不得把基线刷成改动后的内容。
	if got := readFile(t, abs); got != edited {
		t.Errorf("重跑 init 改动了磁盘: %q", got)
	}
	if got := LoadHashes(root)[rel]; got != baseline {
		t.Errorf("重跑 init 污染了基线: %q -> %q", baseline, got)
	}
	if LoadHashes(root)[rel] == ComputeHash(edited) {
		t.Fatal("基线被换成了用户改动后的内容")
	}

	// update 侧分类必须落 Conflict（需要用户决定），而不是 auto-update。
	changes, err := AnalyzeChanges(root, LoadHashes(root), UpdateTemplateSet(root), nil)
	if err != nil {
		t.Fatal(err)
	}
	conflict := false
	for _, c := range changes.Conflict {
		if c.RelativePath == rel {
			conflict = true
		}
	}
	if !conflict {
		var auto []string
		for _, c := range changes.AutoUpdate {
			auto = append(auto, c.RelativePath)
		}
		t.Fatalf("%s 应落 Conflict（用户改过、基线未变），auto-update=%v", rel, auto)
	}
}

// TestReinitDoesNotRefillRemovedWorkflowHash 锁住变体选择的哈希边界不被重跑
// init 撤销：`workflow --template tdd` 会移除 workflow.md 的清单条目（非 native
// 变体不得被 update 覆盖回 native），而递归扫描曾无条件把它按磁盘内容重新填回，
// update 随即判成 auto-update 把变体静默覆盖回 native。条目一旦移除，重跑 init
// 不得复活它；分类必须落 Conflict 交给用户。
func TestReinitDoesNotRefillRemovedWorkflowHash(t *testing.T) {
	root := t.TempDir()
	params := InitParams{Developer: "alice"}
	if _, err := InitProject(root, params); err != nil {
		t.Fatal(err)
	}
	rel := DirWorkflow + "/" + FileWorkflowMD
	abs := filepath.Join(root, filepath.FromSlash(rel))

	// 模拟 `workflow --template tdd`：写变体内容并移除哈希条目。
	writeFile(t, abs, tddWorkflowMD())
	if err := RemoveHash(root, rel); err != nil {
		t.Fatal(err)
	}

	if _, err := InitProject(root, params); err != nil {
		t.Fatal(err)
	}

	if _, ok := LoadHashes(root)[rel]; ok {
		t.Fatal("重跑 init 把非 native 变体的条目填回了清单——update 会把它静默覆盖回 native")
	}
	if got := readFile(t, abs); got != tddWorkflowMD() {
		t.Errorf("重跑 init 改动了 tdd 变体: %q", got)
	}

	changes, err := AnalyzeChanges(root, LoadHashes(root), UpdateTemplateSet(root), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range changes.Conflict {
		if c.RelativePath == rel {
			return
		}
	}
	var auto []string
	for _, c := range changes.AutoUpdate {
		auto = append(auto, c.RelativePath)
	}
	t.Fatalf("%s 应落 Conflict（无基线，不得静默覆盖变体），auto-update=%v", rel, auto)
}

func TestWriteRecorder(t *testing.T) {
	r := NewWriteRecorder()
	r.Record(".agents/skills/x/SKILL.md")
	r.RecordAll([]string{"a.md", "b.md"})
	tracked := r.Tracked()
	for _, k := range []string{".agents/skills/x/SKILL.md", "a.md", "b.md"} {
		if !tracked[k] {
			t.Fatalf("%s 未被记录", k)
		}
	}
	if NewWriteRecorder().Record(".pi/x"); true {
		// nil 安全：未初始化的记录器上调用 Record 不应 panic。
		var nilR *WriteRecorder
		nilR.Record("x")
		if len(nilR.Tracked()) != 0 {
			t.Fatal("nil 记录器应返回空集合")
		}
	}
}

func TestValidateManagedRelativePath(t *testing.T) {
	bad := []string{"", ".", "..", "a/../b", "/abs", "a\\b", "C:/x", "a//b", "a/./b", "a\x00b"}
	for _, p := range bad {
		if err := ValidateManagedRelativePath(p); err == nil {
			t.Errorf("%q 应当被拒绝", p)
		}
	}
	good := []string{"a.md", ".agents/skills/x/SKILL.md", ".specrune/workflow.md"}
	for _, p := range good {
		if err := ValidateManagedRelativePath(p); err != nil {
			t.Errorf("%q 应当被接受: %v", p, err)
		}
	}
}

func TestAssertSafeManagedPathRejectsSymlinkEscape(t *testing.T) {
	dir := t.TempDir()
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(dir, "escape")); err != nil {
		t.Skip("本平台不支持符号链接")
	}
	if _, err := AssertSafeManagedPath(dir, "escape/x.md"); err == nil {
		t.Fatal("父级是符号链接且指向仓库外时必须拒绝")
	}
	abs, err := AssertSafeManagedPath(dir, ".agents/skills/x/SKILL.md")
	if err != nil {
		t.Fatalf("正常路径不应报错: %v", err)
	}
	if !strings.HasSuffix(filepath.ToSlash(abs), ".agents/skills/x/SKILL.md") {
		t.Fatalf("解析结果不对: %s", abs)
	}
}

func TestExecuteManagedRemovalPlanRemovesWorkflowDir(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, ".agents/skills/a/SKILL.md"), "x")
	writeFile(t, filepath.Join(dir, DirWorkflow, "workflow.md"), "wf")
	hashes := TemplateHashes{".agents/skills/a/SKILL.md": ComputeHash("x")}

	plan, err := BuildManagedRemovalPlan(dir, hashes, BuildManagedRemovalPlanOptions{})
	if err != nil {
		t.Fatal(err)
	}
	summary := ExecuteManagedRemovalPlan(dir, plan)
	if summary.DeletedFiles != 1 {
		t.Fatalf("应删除 1 个文件，实际 %d", summary.DeletedFiles)
	}
	if _, err := os.Stat(filepath.Join(dir, DirWorkflow)); !os.IsNotExist(err) {
		t.Fatal(".specrune/ 必须被整体移除")
	}
	// 空的受管父目录被清理，但受管根 `.agents` 必须保留。
	if _, err := os.Stat(filepath.Join(dir, ".agents/skills")); !os.IsNotExist(err) {
		t.Fatal(".agents/skills 变空后应被清理")
	}
	if _, err := os.Stat(filepath.Join(dir, ".agents")); err != nil {
		t.Fatal(".agents 是受管根，即使为空也不能删")
	}
}

func TestCleanupEmptyDirsRefusesManagedRoot(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".agents"), 0o755); err != nil {
		t.Fatal(err)
	}
	CleanupEmptyDirs(dir, ".agents")
	if _, err := os.Stat(filepath.Join(dir, ".agents")); err != nil {
		t.Fatal("受管根目录即使为空也不能删")
	}
}

func TestCleanupEmptyDirsRefusesEscape(t *testing.T) {
	dir := t.TempDir()
	CleanupEmptyDirs(dir, "../outside")
	CleanupEmptyDirs(dir, "/etc")
	CleanupEmptyDirs(dir, "a/../../b")
	// 走到这里不 panic、且没有删掉任何东西即可。
	if _, err := os.Stat(dir); err != nil {
		t.Fatalf("仓库根被误删: %v", err)
	}
}

// TestPruneOrphanManifestKeys 覆盖剪枝的两侧：认领得到的留下、追不到写入来源的剪掉。
//
// `.specrune/` 侧的判据曾经是「目录前缀恒保留」，那条规则的注释写着「update 靠它
// 做三向合并」。这个前提经不起推敲：AnalyzeChanges 的分类循环遍历的是
// **templates 的 key**，而 UpdateTemplateSet 里只有 config.yaml 与 workflow.md；
// 一条不在模板集合里的键永远进不了三向合并，被剪掉不损失任何合并精度。
// 反过来说，恒保留让 `.specrune/` 下每一条盲扫进来的用户文件都常驻一条删除授权，
// 而清单本身无法回答「这个文件是我们写的吗」。
//
// 所以规则改成按**归属**判：能追溯到一次真实写入的留下，其余剪掉。
func TestPruneOrphanManifestKeys(t *testing.T) {
	dir := t.TempDir()
	// 用真实的核心资产路径：共享技能属于当前分发集合。
	writeFile(t, filepath.Join(dir, ".agents/skills/specrune-meta/SKILL.md"), "x")
	// 技能只在项目 scope 清单存在时才算当前分发集合（init 不再装技能）。
	if err := SaveSkillsManifest(ProjectSkillsManifestPath(dir), &SkillsManifest{
		Version: SkillsManifestVersion,
		Scope:   SkillsScopeProject,
	}); err != nil {
		t.Fatal(err)
	}
	hashes := TemplateHashes{
		".agents/skills/specrune-meta/SKILL.md": ComputeHash("x"),
		".agents/skills/mine/SKILL.md":          "poisoned",
		".specrune/workflow.md":                 "keep",
		".specrune/config.yaml":                 "keep",
		".specrune/spec/x/index.md":             "poisoned",
		".some-other-tool/config.md":            "poisoned",
	}
	if err := SaveHashes(dir, hashes); err != nil {
		t.Fatal(err)
	}
	persist := false
	got, err := PruneOrphanManifestKeys(dir, hashes, PruneOptions{Persist: &persist})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := got.Hashes[".agents/skills/mine/SKILL.md"]; ok {
		t.Fatal("未被认领的用户技能文件必须被剪掉")
	}
	if _, ok := got.Hashes[".some-other-tool/config.md"]; ok {
		t.Fatal("不属于受管面的条目必须被剪掉")
	}
	// 这两条是 update 三向合并的基线（模板集合在 .specrune/ 侧的全部 key）。
	for _, keep := range []string{".specrune/workflow.md", ".specrune/config.yaml"} {
		if _, ok := got.Hashes[keep]; !ok {
			t.Fatalf("%s 是模板集合的 key，绝不能被剪掉", keep)
		}
	}
	// .specrune/ 不再是豁免区：这条既不在模板集合里、也不在任何待执行迁移的源
	// 之下，即追不到本工具的写入来源。它同样进不了三向合并，所以剪掉无损失。
	if _, ok := got.Hashes[".specrune/spec/x/index.md"]; ok {
		t.Fatal("追不到写入来源的 .specrune/ 条目必须被剪掉（它进不了三向合并，剪掉无损失）")
	}
	if len(got.Pruned) != 3 {
		t.Fatalf("应剪掉 3 条，实际 %#v", got.Pruned)
	}
	// 剪掉的每一条都必须出现在报告里：剪枝是写盘动作，不可见的写盘比不写更糟。
	for _, p := range got.Pruned {
		if strings.HasPrefix(p, ".specrune/workflow.md") || strings.HasPrefix(p, ".specrune/config.yaml") {
			t.Fatalf("模板集合的键绝不能被剪掉: %s", p)
		}
	}
}

func TestIsProtectedPath(t *testing.T) {
	protected := []string{
		".specrune/tasks/01-01-x/prd.md",
		".specrune/spec/backend/index.md",
		".specrune/sessions/20261001T000000-aaaa.md",
		".specrune/.developer",
		".specrune/.current-task",
	}
	for _, p := range protected {
		if !IsProtectedPath(p) {
			t.Errorf("%s 必须被视为用户数据", p)
		}
	}
	if IsProtectedPath(".specrune/workflow.md") {
		t.Error(".specrune/workflow.md 是模板文件，不是用户数据")
	}
	// workspace 不再受保护：import 在 journal 转换完成后整树删除它（10-26），
	// 把它留在这里会让删除类迁移永远够不着这块「已不再需要」的目录。
	if IsProtectedPath(".specrune/workspace/alice/x.md") {
		t.Error(".specrune/workspace/ 不再属于用户数据保护面（import 会整树清理）")
	}
	if IsProtectedPath(".specrune/scripts/task.py") {
		t.Error(".specrune/scripts/ 不是用户数据保护面（import 整树清理）")
	}
}

func TestAnalyzeChangesFourWay(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "same.md"), "v1")
	writeFile(t, filepath.Join(dir, "auto.md"), "v1")
	writeFile(t, filepath.Join(dir, "conflict.md"), "mine")
	// gone.md 在清单里、磁盘上没有。

	templates := map[string]string{
		"same.md":     "v1",
		"auto.md":     "v2",
		"conflict.md": "v2",
		"gone.md":     "v1",
		"new.md":      "v1",
	}
	hashes := TemplateHashes{
		"same.md":     ComputeHash("v1"),
		"auto.md":     ComputeHash("v1"),
		"conflict.md": ComputeHash("v1"),
		"gone.md":     ComputeHash("v1"),
	}

	changes, err := AnalyzeChanges(dir, hashes, templates, nil)
	if err != nil {
		t.Fatal(err)
	}
	assertOne := func(name string, got []FileChange, want string) {
		t.Helper()
		if len(got) != 1 || got[0].RelativePath != want {
			t.Fatalf("%s 应恰含 %s，实际 %#v", name, want, got)
		}
	}
	assertOne("unchanged", changes.Unchanged, "same.md")
	assertOne("auto-update", changes.AutoUpdate, "auto.md")
	assertOne("conflict", changes.Conflict, "conflict.md")
	assertOne("user-deleted", changes.UserDeleted, "gone.md")
	assertOne("new", changes.New, "new.md")
}

func TestAnalyzeChangesUntrackedIsConflict(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "a.md"), "user wrote this")
	changes, err := AnalyzeChanges(dir, TemplateHashes{}, map[string]string{"a.md": "template"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(changes.Conflict) != 1 {
		t.Fatalf("没有清单记录时必须保守判为冲突，实际 %#v", changes)
	}
}

func TestCollectUnchangedFileHashRepairs(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "a.md"), "v1")
	changes, err := AnalyzeChanges(dir, TemplateHashes{}, map[string]string{"a.md": "v1"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	// 条目缺失 + 文件已是模板 → 应当被补上。
	repairs := CollectUnchangedFileHashRepairs(changes, TemplateHashes{})
	if repairs["a.md"] != "v1" {
		t.Fatalf("缺失条目应被补上: %#v", repairs)
	}
	// 条目是错值 → 应当被修。
	repairs = CollectUnchangedFileHashRepairs(changes, TemplateHashes{"a.md": "deadbeef"})
	if repairs["a.md"] != "v1" {
		t.Fatalf("错值条目应被修复: %#v", repairs)
	}
	// 条目正确 → 什么都不做。
	repairs = CollectUnchangedFileHashRepairs(changes, TemplateHashes{"a.md": ComputeHash("v1")})
	if len(repairs) != 0 {
		t.Fatalf("正确条目不应被改动: %#v", repairs)
	}
}

func TestLoadUpdateSkipPaths(t *testing.T) {
	dir := t.TempDir()
	cfg := `# comment
update:
  skip:
    - .pi/commands
    - ".pi/agents"
    - '.pi/skills'

other: value
`
	writeFile(t, filepath.Join(dir, DirWorkflow, FileConfig), cfg)
	got := LoadUpdateSkipPaths(dir)
	if len(got) != 3 {
		t.Fatalf("应读到 3 条，实际 %#v", got)
	}
	if got[0] != ".pi/commands" || got[1] != ".pi/agents" || got[2] != ".pi/skills" {
		t.Fatalf("引号应被剥掉: %#v", got)
	}
}

func TestLoadUpdateSkipPathsIgnoresCommentedExamples(t *testing.T) {
	dir := t.TempDir()
	// 模板里大量键是注释掉的示例；把它们读进来会让整个平台被跳过。
	writeFile(t, filepath.Join(dir, DirWorkflow, FileConfig), "# packages:\n#   - .pi/\nsession_commit_message: \"x\"\n")
	if got := LoadUpdateSkipPaths(dir); len(got) != 0 {
		t.Fatalf("注释里的示例不应被当成 skip 规则: %#v", got)
	}
}

// 上一条只覆盖了「注释里的**列表项**」，夹具里压根没有 `update:` 段——
// 于是「先把行首 # 去掉再扫一遍」这种看起来更清爽的重构能全绿通过，
// 而那恰恰是这条语义最容易被归并掉的方式。
//
// 真实模板的形态是整段注释掉的 `update:` / `skip:` / `- item`，这里照
// 真实形态钉死；末段的对照则证明不是「一律返回空」骗过去的绿。
func TestLoadUpdateSkipPathsIgnoresCommentedSection(t *testing.T) {
	dir := t.TempDir()
	cfg := `#-------------------------------------------------------------------------------
# Update
#-------------------------------------------------------------------------------

# Paths to skip when updating.
# update:
#   skip:
#     - .pi/
#     - .pi/commands

session_commit_message: "x"
`
	writeFile(t, filepath.Join(dir, DirWorkflow, FileConfig), cfg)
	if got := LoadUpdateSkipPaths(dir); len(got) != 0 {
		t.Fatalf("注释掉的 update.skip 段不算启用配置，实际读到 %#v", got)
	}

	// 对照：真正未注释的 update.skip 必须仍然读得到。
	cfg += "update:\n  skip:\n    - .pi/agents\n"
	writeFile(t, filepath.Join(dir, DirWorkflow, FileConfig), cfg)
	if got := LoadUpdateSkipPaths(dir); len(got) != 1 || got[0] != ".pi/agents" {
		t.Fatalf("生效的 update.skip 必须读得到，实际 %#v", got)
	}
}

func TestPathSkippedAndApplyUpdateSkip(t *testing.T) {
	skips := []string{".pi/commands", ".pi/agents"}
	if !pathSkipped(".pi/commands/x.md", skips) {
		t.Error("目录前缀应当覆盖子路径")
	}
	if pathSkipped(".pi/agents-other.md", skips) {
		t.Error("前缀匹配不能把相似名字也算进去")
	}
	out := ApplyUpdateSkip(map[string]string{".pi/commands/a.md": "1", ".pi/keep.md": "2"}, skips)
	if len(out) != 1 || out[".pi/keep.md"] != "2" {
		t.Fatalf("skip 过滤不对: %#v", out)
	}
}

func TestShouldExcludeFromBackup(t *testing.T) {
	cases := map[string]bool{
		".specrune/.backup-2026/x":   true,
		".pi/node_modules/x":         true,
		".specrune/workspace/a/j.md": true,
		".specrune/tasks/x/prd.md":   true,
		".specrune/spec/x/index.md":  true,
		".pi/worktrees/foo/a.md":     true,
		".pi/agents/a.md":            false,
		".specrune/workflow.md":      false,
	}
	for p, want := range cases {
		if got := ShouldExcludeFromBackup(p); got != want {
			t.Errorf("ShouldExcludeFromBackup(%q) = %v, 期望 %v", p, got, want)
		}
	}
	// Windows 上 filepath.Rel 给的是反斜杠路径，归一化之后仍必须命中。
	if !ShouldExcludeFromBackup(".pi\\worktrees\\foo\\a.md") {
		t.Error("反斜杠路径归一化后也必须命中 /worktrees/")
	}
}

func TestCreateBackupSkipsUserData(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, ".agents/skills/a/SKILL.md"), "managed")
	writeFile(t, filepath.Join(dir, DirWorkflow, "workflow.md"), "wf")
	writeFile(t, filepath.Join(dir, DirWorkflow, "workspace/alice/journal-1.md"), "private")

	backup, err := CreateBackup(dir)
	if err != nil {
		t.Fatal(err)
	}
	if backup == "" {
		t.Fatal("有受管文件时必须建立备份")
	}
	if _, err := os.Stat(filepath.Join(backup, ".agents/skills/a/SKILL.md")); err != nil {
		t.Fatal("受管文件应进备份")
	}
	if _, err := os.Stat(filepath.Join(backup, DirWorkflow, "workspace/alice/journal-1.md")); !os.IsNotExist(err) {
		t.Fatal("用户数据不应进备份")
	}
}

func TestPreserveExistingConfigSections(t *testing.T) {
	dir := t.TempDir()
	template := "session_commit_message: \"x\"\n# packages:\n#   api:\n"
	disk := template + "\n# Auto-detected monorepo packages\npackages:\n  api:\n    path: services/api\ndefault_package: api\n"
	writeFile(t, filepath.Join(dir, DirWorkflow, FileConfig), disk)

	got := PreserveExistingConfigSections(dir, template)
	if !strings.Contains(got, "path: services/api") {
		t.Fatalf("monorepo 包声明必须保留:\n%s", got)
	}
	if !strings.Contains(got, "default_package: api") {
		t.Fatalf("default_package 必须保留:\n%s", got)
	}
	// 模板自身的注释示例不应被当成用户段落重复追加。
	if strings.Count(got, "session_commit_message") != 1 {
		t.Fatalf("模板内容不应被重复:\n%s", got)
	}
}

func TestExtractUserConfigBlocksKeepsUpdateSkip(t *testing.T) {
	template := "session_commit_message: \"x\"\n"
	disk := template + "\nupdate:\n  skip:\n    - .pi/commands\n"
	got := ExtractUserConfigBlocks(disk, template)
	if !strings.Contains(got, "- .pi/commands") {
		t.Fatalf("update.skip 必须保留:\n%s", got)
	}
}

func TestMergeConfigForForceKeepsUserSections(t *testing.T) {
	dir := t.TempDir()
	disk := DefaultConfigYAML() + `
external_tracker:
  mode: online
  type: github
  owner: acme
  project: widget
  token_env: GH_TOKEN

session_auto_commit: false
`
	writeFile(t, filepath.Join(dir, DirWorkflow, FileConfig), disk)

	got, err := MergeConfigForForce(dir, DefaultConfigYAML())
	if err != nil {
		t.Fatal(err)
	}
	if got != disk {
		t.Fatalf("用户段必须逐字保留（模板键齐全时应原样返回）:\n%s", got)
	}
}

func TestMergeConfigForForceAddsMissingTemplateKeys(t *testing.T) {
	dir := t.TempDir()
	disk := `# SpecRune Configuration
session_commit_message: "chore: record session"

external_tracker:
  mode: online
  type: github
  owner: acme
  project: widget
  token_env: GH_TOKEN

session_auto_commit: false
`
	writeFile(t, filepath.Join(dir, DirWorkflow, FileConfig), disk)

	got, err := MergeConfigForForce(dir, DefaultConfigYAML())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(got, disk) {
		t.Fatalf("磁盘内容必须逐字保留在前，只在末尾追加缺键:\n%s", got)
	}
	if !strings.Contains(got, "max_journal_lines: 2000") {
		t.Fatalf("缺的模板键必须补回:\n%s", got)
	}
	if !strings.Contains(got, "# Legacy (upstream reader compat)") {
		t.Fatalf("补键应带上模板里紧贴其上的注释:\n%s", got)
	}
	// 只搬一次：重复跑同一个模板不能把注释堆成两堆。
	if n := strings.Count(got, "# Legacy (upstream reader compat)"); n != 1 {
		t.Fatalf("注释块应只出现一次，实际 %d 次:\n%s", n, got)
	}
	// 注释掉的模板示例是用户可选启用，不能被强行写进用户文件。
	if strings.Contains(got, "# packages:") {
		t.Fatalf("注释示例不应被当成模板键追加:\n%s", got)
	}
}

func TestMergeConfigForForceRejectsInvalidYAML(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, DirWorkflow, FileConfig)
	bad := "session_commit_message: \"x\"\ngarbage line without colon\n"
	writeFile(t, path, bad)

	got, err := MergeConfigForForce(dir, DefaultConfigYAML())
	if err == nil {
		t.Fatalf("损坏的 YAML 必须报错，实际返回:\n%s", got)
	}
	if !strings.Contains(err.Error(), FileConfig) {
		t.Fatalf("错误应指向 config.yaml 路径，实际: %v", err)
	}
	raw, rerr := os.ReadFile(path)
	if rerr != nil {
		t.Fatal(rerr)
	}
	if string(raw) != bad {
		t.Fatalf("报错时原文件必须逐字不变:\n%s", raw)
	}
}

func TestMergeConfigForForceReturnsDiskWhenComplete(t *testing.T) {
	dir := t.TempDir()
	disk := "session_commit_message: \"x\"\nmax_journal_lines: 2000\n"
	writeFile(t, filepath.Join(dir, DirWorkflow, FileConfig), disk)

	got, err := MergeConfigForForce(dir, DefaultConfigYAML())
	if err != nil {
		t.Fatal(err)
	}
	if got != disk {
		t.Fatalf("无缺键时必须原样返回磁盘字节:\n%s", got)
	}
}

func TestSortMigrationsForExecution(t *testing.T) {
	items := []MigrationItem{
		{Type: MigrationRename, From: "a.md", To: "b.md"},
		{Type: MigrationRenameDir, From: "x", To: "y"},
		{Type: MigrationRenameDir, From: "x/deep/er", To: "y/deep/er"},
	}
	got := SortMigrationsForExecution(items)
	if got[0].From != "x/deep/er" {
		t.Fatalf("最深的 rename-dir 必须先执行: %#v", got)
	}
	if got[1].From != "x" {
		t.Fatalf("浅的 rename-dir 其次: %#v", got)
	}
	if got[2].From != "a.md" {
		t.Fatalf("文件级迁移最后: %#v", got)
	}
}

func TestClassifyMigrationsNeverMovesProtected(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, DirWorkflow, "tasks/x/prd.md"), "user")
	item := MigrationItem{Type: MigrationRename, From: ".specrune/tasks/x/prd.md", To: "elsewhere.md"}
	got := ClassifyMigrations([]MigrationItem{item}, dir, TemplateHashes{}, map[string]string{})
	if len(got.Skip) != 1 {
		t.Fatalf("受保护路径的迁移必须被跳过: %#v", got)
	}
}

func TestClassifyMigrationsRenameDirRequiresManifest(t *testing.T) {
	dir := t.TempDir()
	// 目录存在，但清单里没有任何属于它的条目 → 很可能是用户自己的目录。
	writeFile(t, filepath.Join(dir, ".windsurf/x.md"), "user config")
	item := MigrationItem{Type: MigrationRenameDir, From: ".windsurf", To: ".newplace"}
	got := ClassifyMigrations([]MigrationItem{item}, dir, TemplateHashes{}, map[string]string{})
	if len(got.Skip) != 1 {
		t.Fatalf("本工具没有创建过的目录不能被自动搬走: %#v", got)
	}

	// 清单里有了条目 → 是我们建的，可以自动搬。
	hashes := TemplateHashes{".windsurf/x.md": ComputeHash("user config")}
	got = ClassifyMigrations([]MigrationItem{item}, dir, hashes, map[string]string{})
	if len(got.Auto) != 1 {
		t.Fatalf("清单记过就应自动迁移: %#v", got)
	}
}

// TestCollectOrphanedMigrationsIncludesSourceWhenTargetExists 钉住「目标已写出后
// 旧路径仍然可见」：上一轮被跳过或冲突留下的源，不能因为目标存在就永久隐身。
func TestCollectOrphanedMigrationsIncludesSourceWhenTargetExists(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, ".agents/skills/specrune-continue/SKILL.md"), "legacy")
	writeFile(t, filepath.Join(dir, ".agents/skills/specrune-next/SKILL.md"), "current")

	for _, item := range CollectOrphanedMigrations(dir, nil) {
		if item.From == ".agents/skills/specrune-continue" &&
			item.To == ".agents/skills/specrune-next" {
			return
		}
	}
	t.Fatal("目标已存在时旧源仍应被重新发现，否则旧路径永久残留")
}

// TestClassifyMigrationsRenameTargetExistsDropsUnmodifiedSource 钉住目标已存在时
// 最安全的一类：目标等于当前模板、源未被改动 → 只删源，目标内容不动。
func TestClassifyMigrationsRenameTargetExistsDropsUnmodifiedSource(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "old.md"), "old copy")
	writeFile(t, filepath.Join(dir, "new.md"), "current template")
	hashes := TemplateHashes{
		"old.md": ComputeHash("old copy"),
		"new.md": ComputeHash("current template"),
	}
	templates := map[string]string{"new.md": "current template"}
	item := MigrationItem{Type: MigrationRename, From: "old.md", To: "new.md"}
	if err := SaveHashes(dir, hashes); err != nil {
		t.Fatal(err)
	}

	classified := ClassifyMigrations([]MigrationItem{item}, dir, hashes, templates)
	if len(classified.DropSource) != 1 {
		t.Fatalf("目标等于当前模板且源未改动时应进 DropSource: %#v", classified)
	}
	result, err := ExecuteMigrations(classified, dir, templates, nil)
	if err != nil {
		t.Fatal(err)
	}
	if result.Dropped != 1 {
		t.Fatalf("应清理 1 个旧副本，实际 %#v", result)
	}
	if got := readFile(t, filepath.Join(dir, "new.md")); got != "current template" {
		t.Fatalf("目标内容不得被改动: %q", got)
	}
	if _, err := os.Stat(filepath.Join(dir, "old.md")); !os.IsNotExist(err) {
		t.Fatalf("旧副本应被清理（err=%v）", err)
	}
	after := LoadHashes(dir)
	if _, ok := after["old.md"]; ok {
		t.Error("源清单键应被清理")
	}
	if _, ok := after["new.md"]; !ok {
		t.Error("目标清单条目应保留")
	}
}

// TestClassifyMigrationsRenameTargetExistsKeepsModifiedSource：源被用户改过时必须
// 保留并持续报告冲突，不能因为目标已存在就静默删除。
func TestClassifyMigrationsRenameTargetExistsKeepsModifiedSource(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "old.md"), "user edited old copy")
	writeFile(t, filepath.Join(dir, "new.md"), "current template")
	hashes := TemplateHashes{
		"old.md": ComputeHash("old copy"),
		"new.md": ComputeHash("current template"),
	}
	templates := map[string]string{"new.md": "current template"}
	item := MigrationItem{Type: MigrationRename, From: "old.md", To: "new.md"}

	classified := ClassifyMigrations([]MigrationItem{item}, dir, hashes, templates)
	if len(classified.DropSource) != 0 {
		t.Fatalf("源被改动过时不得进 DropSource: %#v", classified)
	}
	if len(classified.Conflict) != 1 {
		t.Fatalf("源被改动过时应报告冲突: %#v", classified)
	}
	if got := readFile(t, filepath.Join(dir, "old.md")); got != "user edited old copy" {
		t.Fatalf("用户改动不得被删除: %q", got)
	}
}

// TestClassifyMigrationsRenameDirTargetExistsKeepsModifiedSource：目标已存在时，
// 源目录里被用户改过的文件同样必须让整条迁移进 Conflict，不能因为目标可替换就删源。
func TestClassifyMigrationsRenameDirTargetExistsKeepsModifiedSource(t *testing.T) {
	dir := t.TempDir()
	const targetRel = ".agents/skills/specrune-x/SKILL.md"
	writeFile(t, filepath.Join(dir, "old", "SKILL.md"), "USER EDITED OLD")
	writeFile(t, filepath.Join(dir, filepath.FromSlash(targetRel)), "current template")
	hashes := TemplateHashes{
		"old/SKILL.md": ComputeHash("previous template"),
		targetRel:      ComputeHash("current template"),
	}
	templates := map[string]string{targetRel: "current template"}

	classified := ClassifyMigrations([]MigrationItem{
		{Type: MigrationRenameDir, From: "old", To: ".agents/skills/specrune-x"},
	}, dir, hashes, templates)
	if len(classified.DropSource) != 0 || len(classified.Conflict) != 1 {
		t.Fatalf("源被改动时必须 Conflict: %#v", classified)
	}
	if got := readFile(t, filepath.Join(dir, "old", "SKILL.md")); got != "USER EDITED OLD" {
		t.Fatalf("用户改动被删除: %q", got)
	}
}

// TestFileSourceSafeToDropRequiresReadableManifestMatch：删源判据必须证明「内容读得到
// 且与清单一致」。IsTemplateModified 把 ReadFile 失败当成「未改动」，直接复用会删掉
// 读不到内容的用户文件。
func TestFileSourceSafeToDropRequiresReadableManifestMatch(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "old.md"), "old copy")
	if !fileSourceSafeToDrop(dir, "old.md", TemplateHashes{"old.md": ComputeHash("old copy")}) {
		t.Fatal("内容与清单一致时应可安全丢弃")
	}
	if fileSourceSafeToDrop(dir, "old.md", TemplateHashes{}) {
		t.Fatal("清单没记过内容时不得判为可安全丢弃")
	}
	if fileSourceSafeToDrop(dir, "old.md", TemplateHashes{"old.md": ComputeHash("other")}) {
		t.Fatal("内容与清单不一致时不得判为可安全丢弃")
	}
	// 目录没有可读的文件内容：ReadFile 失败必须判否，不能当成「未改动」。
	if err := os.MkdirAll(filepath.Join(dir, "unreadable.md"), 0o755); err != nil {
		t.Fatal(err)
	}
	if fileSourceSafeToDrop(dir, "unreadable.md", TemplateHashes{"unreadable.md": ComputeHash("")}) {
		t.Fatal("读不到内容的源不得判为可安全丢弃")
	}
}

// TestClassifyMigrationsRenameTargetExistsKeepsDirectorySource：文件级改名迁移的源
// 若不是普通文件（用户在同名路径建了目录），IsTemplateModified 读不了内容会返回
// 「未改动」，DropSource 的 RemoveAll 于是会删掉整棵目录。源类型不符必须进 Conflict。
func TestClassifyMigrationsRenameTargetExistsKeepsDirectorySource(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "old.md", "notes.md"), "user data")
	writeFile(t, filepath.Join(dir, "new.md"), "current template")
	hashes := TemplateHashes{"new.md": ComputeHash("current template")}
	templates := map[string]string{"new.md": "current template"}
	item := MigrationItem{Type: MigrationRename, From: "old.md", To: "new.md"}

	classified := ClassifyMigrations([]MigrationItem{item}, dir, hashes, templates)
	if len(classified.DropSource) != 0 || len(classified.Conflict) != 1 {
		t.Fatalf("源是目录时不得进 DropSource: %#v", classified)
	}
	if _, err := ExecuteMigrations(classified, dir, templates, nil); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, filepath.Join(dir, "old.md", "notes.md")); got != "user data" {
		t.Fatalf("用户目录内容被删除: %q", got)
	}
}

// TestClassifyMigrationsRenameDirTargetExistsKeepsUnscannedSubdir：备份扫描会跳过
// `.backup-` / node_modules 这类子目录与符号链接，但 DropSource 的 RemoveAll 不会。
// 删除判据必须把扫描器看不见的内容当作未知而拒绝，不能当成「不存在」。
func TestClassifyMigrationsRenameDirTargetExistsKeepsUnscannedSubdir(t *testing.T) {
	dir := t.TempDir()
	const targetRel = ".agents/skills/specrune-x/SKILL.md"
	writeFile(t, filepath.Join(dir, "old", "SKILL.md"), "old template")
	writeFile(t, filepath.Join(dir, "old", ".backup-2024", "notes.md"), "user notes")
	writeFile(t, filepath.Join(dir, filepath.FromSlash(targetRel)), "current template")
	hashes := TemplateHashes{
		"old/SKILL.md": ComputeHash("old template"),
		targetRel:      ComputeHash("current template"),
	}
	templates := map[string]string{targetRel: "current template"}

	classified := ClassifyMigrations([]MigrationItem{
		{Type: MigrationRenameDir, From: "old", To: ".agents/skills/specrune-x"},
	}, dir, hashes, templates)
	if len(classified.DropSource) != 0 || len(classified.Conflict) != 1 {
		t.Fatalf("源含扫描器跳过的用户内容时不得进 DropSource: %#v", classified)
	}
	if _, err := ExecuteMigrations(classified, dir, templates, nil); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, filepath.Join(dir, "old", ".backup-2024", "notes.md")); got != "user notes" {
		t.Fatalf("被备份排除清单遮住的用户内容被删除: %q", got)
	}
}

func TestClassifySafeFileDeletesHashGate(t *testing.T) {
	dir := t.TempDir()
	pristine := "old template bytes"
	writeFile(t, filepath.Join(dir, "old.md"), pristine)
	writeFile(t, filepath.Join(dir, "edited.md"), "user edited it")

	items := []MigrationItem{
		{Type: MigrationSafeFileDelete, From: "old.md", AllowedHashes: []string{ComputeHash(pristine)}},
		{Type: MigrationSafeFileDelete, From: "edited.md", AllowedHashes: []string{ComputeHash(pristine)}},
		{Type: MigrationSafeFileDelete, From: "no-hashes.md", AllowedHashes: nil},
	}
	got := ClassifySafeFileDeletes(items, dir, nil, map[string]bool{}, false)
	want := map[string]string{
		"old.md":       "delete",
		"edited.md":    "skip-modified",
		"no-hashes.md": "skip-missing",
	}
	for _, c := range got {
		if want[c.Item.From] != c.Action {
			t.Errorf("%s 期望 %s，实际 %s", c.Item.From, want[c.Item.From], c.Action)
		}
	}
}

func TestClassifySafeFileDeletesRespectsCurrentTemplateOwnership(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "old.md"), "x")
	items := []MigrationItem{
		{Type: MigrationSafeFileDelete, From: "old.md", AllowedHashes: []string{ComputeHash("x")}},
	}
	// 当前模板仍然拥有这个路径 → 历史迁移不该删它。
	got := ClassifySafeFileDeletes(items, dir, nil, map[string]bool{"old.md": true}, false)
	if len(got) != 0 {
		t.Fatalf("当前模板拥有的路径不应被历史迁移删掉: %#v", got)
	}
}

func TestExecuteMigrationsRenameAndDelete(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "old.md"), "v1")
	writeFile(t, filepath.Join(dir, "gone.md"), "v1")
	hashes := TemplateHashes{"old.md": ComputeHash("v1"), "gone.md": ComputeHash("v1")}
	if err := SaveHashes(dir, hashes); err != nil {
		t.Fatal(err)
	}

	classified := ClassifyMigrations([]MigrationItem{
		{Type: MigrationRename, From: "old.md", To: "sub/new.md"},
		{Type: MigrationDelete, From: "gone.md"},
	}, dir, hashes, map[string]string{})

	if len(classified.Auto) != 2 {
		t.Fatalf("两条都应自动执行: %#v", classified)
	}
	result, err := ExecuteMigrations(classified, dir, map[string]string{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if result.Renamed != 1 || result.Deleted != 1 {
		t.Fatalf("计数不对: %#v", result)
	}
	if _, err := os.Stat(filepath.Join(dir, "sub/new.md")); err != nil {
		t.Fatal("重命名后的文件应存在")
	}
	// 清单条目必须跟着走，否则下次 update 会以为用户删了它。
	if _, ok := LoadHashes(dir)["sub/new.md"]; !ok {
		t.Fatal("重命名后清单条目必须跟着迁移")
	}
	if _, ok := LoadHashes(dir)["gone.md"]; ok {
		t.Fatal("删除后清单条目必须被移除")
	}
}

// TestClassifyMigrationsRenameDirKeepsCurrentTarget 锁住 rename-dir 的「目标已存在、
// 源可安全丢弃」分支：分类为 DropSource，执行时只删源，目标内容一个字不动。
func TestClassifyMigrationsRenameDirKeepsCurrentTarget(t *testing.T) {
	dir := t.TempDir()
	const targetRel = ".agents/skills/specrune-x/SKILL.md"
	writeFile(t, filepath.Join(dir, "old", "SKILL.md"), "old platform copy")
	writeFile(t, filepath.Join(dir, filepath.FromSlash(targetRel)), "current template")
	hashes := TemplateHashes{
		"old/SKILL.md": ComputeHash("old platform copy"),
		targetRel:      ComputeHash("current template"),
	}
	if err := SaveHashes(dir, hashes); err != nil {
		t.Fatal(err)
	}
	templates := map[string]string{targetRel: "current template"}
	classified := ClassifyMigrations([]MigrationItem{
		{Type: MigrationRenameDir, From: "old", To: ".agents/skills/specrune-x"},
	}, dir, hashes, templates)
	if len(classified.DropSource) != 1 {
		t.Fatalf("目标已存在且源未改动时应清理源: %#v", classified)
	}
	result, err := ExecuteMigrations(classified, dir, templates, nil)
	if err != nil {
		t.Fatal(err)
	}
	if result.Dropped != 1 {
		t.Fatalf("计数不对: %#v", result)
	}
	// 目标保住了当前模板内容，源目录已被收掉。
	if got := readFile(t, filepath.Join(dir, filepath.FromSlash(targetRel))); got != "current template" {
		t.Errorf("目标内容被旧副本覆盖: %q", got)
	}
	if _, err := os.Stat(filepath.Join(dir, "old")); !os.IsNotExist(err) {
		t.Error("源目录应被删除")
	}
	after := LoadHashes(dir)
	if _, ok := after["old/SKILL.md"]; ok {
		t.Error("源前缀的清单键应被清理")
	}
	if _, ok := after[targetRel]; !ok {
		t.Error("目标清单条目应保留")
	}
}

// TestExecuteMigrationsRenameDirReplacesStaleTarget 锁住 rename-dir 的另一半：
// 目标内容与当前模板不符时走保守路径（先删目标、再搬源），方向不能做反——
// 源可能是新渲染的副本，目标只是与本版本无关的旧文件。
func TestExecuteMigrationsRenameDirReplacesStaleTarget(t *testing.T) {
	dir := t.TempDir()
	const targetRel = ".agents/skills/specrune-x/SKILL.md"
	writeFile(t, filepath.Join(dir, "old", "SKILL.md"), "fresh source copy")
	writeFile(t, filepath.Join(dir, filepath.FromSlash(targetRel)), "stale unrelated copy")

	templates := map[string]string{targetRel: "current template"}
	item := MigrationItem{Type: MigrationRenameDir, From: "old", To: ".agents/skills/specrune-x"}
	if _, err := applyRenameDir(dir, item, templates); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, filepath.Join(dir, filepath.FromSlash(targetRel))); got != "fresh source copy" {
		t.Errorf("目标不符当前模板时应由源覆盖: %q", got)
	}
	if _, err := os.Stat(filepath.Join(dir, "old")); !os.IsNotExist(err) {
		t.Error("搬走后源目录不应残留")
	}
}

// TestExecuteMigrationsRenameDirPreservesModifiedSource 锁住删源闸门的另一半：
// 目标等于当前模板、但源里被用户改过（清单哈希对不上）时，删源会丢用户内容。
// 此时必须退回保守路径——把源搬过去，用户改动随之保留。分类阶段的
// dirSafeToReplace 只检查目标，看不见源，这道闸补的正是那一侧。
func TestExecuteMigrationsRenameDirPreservesModifiedSource(t *testing.T) {
	dir := t.TempDir()
	const targetRel = ".agents/skills/specrune-x/SKILL.md"
	writeFile(t, filepath.Join(dir, filepath.FromSlash(targetRel)), "current template")
	writeFile(t, filepath.Join(dir, "old", "SKILL.md"), "USER EDITED OLD")
	// 清单里记的是旧模板内容，磁盘是用户改动后的内容 → 源不可安全丢弃。
	hashes := TemplateHashes{
		"old/SKILL.md": ComputeHash("previous template"),
		targetRel:      ComputeHash("current template"),
	}
	if err := SaveHashes(dir, hashes); err != nil {
		t.Fatal(err)
	}

	templates := map[string]string{targetRel: "current template"}
	item := MigrationItem{Type: MigrationRenameDir, From: "old", To: ".agents/skills/specrune-x"}
	if _, err := applyRenameDir(dir, item, templates); err != nil {
		t.Fatal(err)
	}
	// 用户改动必须保住：走保守路径后它随源搬入目标，而不是被删源丢掉。
	if got := readFile(t, filepath.Join(dir, filepath.FromSlash(targetRel))); got != "USER EDITED OLD" {
		t.Errorf("源含用户改动时不得静默删除: %q", got)
	}
}

// TestExecuteMigrationsRenameDirPreservesSourceWithoutManifestJudgement 锁住判据
// 缺失时的 fail-safe：清单里没有源的任何条目时，无从证明源是未改动的旧渲染
// 副本，不能静默删除（可能丢用户内容）；退回保守路径把源搬进目标——用户内容
// 保留、目标（模板内容）可重建，后续 update 会以 Conflict 显式提示。
// 该状态在正常路径可达：目标已存在时分类只检查目标安全，不要求源有清单条目。
func TestExecuteMigrationsRenameDirPreservesSourceWithoutManifestJudgement(t *testing.T) {
	dir := t.TempDir()
	const targetRel = ".agents/skills/specrune-x/SKILL.md"
	writeFile(t, filepath.Join(dir, filepath.FromSlash(targetRel)), "current template")
	writeFile(t, filepath.Join(dir, "old", "SKILL.md"), "stale old copy")

	templates := map[string]string{targetRel: "current template"}
	item := MigrationItem{Type: MigrationRenameDir, From: "old", To: ".agents/skills/specrune-x"}
	if _, err := applyRenameDir(dir, item, templates); err != nil {
		t.Fatal(err)
	}
	// 源内容（可能是用户改动）必须保住：随源搬入目标，而不是被删源丢掉。
	if got := readFile(t, filepath.Join(dir, filepath.FromSlash(targetRel))); got != "stale old copy" {
		t.Errorf("判据缺失时不得静默删除源内容: %q", got)
	}
	if _, err := os.Stat(filepath.Join(dir, "old")); !os.IsNotExist(err) {
		t.Error("源应已搬入目标（旧路径不再存在）")
	}
}

// TestExecuteMigrationsRemapsPathsAfterRenameDir 锁住 rename-dir 之后的路径重映射：
// 同一批里祖先目录先搬走，后代 rename 仍按旧路径执行会 ENOENT 中断整条 update。
// 重写必须按执行顺序依次生效，最终落点在新根下。
func TestExecuteMigrationsRemapsPathsAfterRenameDir(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "oldroot/child/SKILL.md"), "skill body")

	classified := &ClassifiedMigrations{Auto: []MigrationItem{
		{Type: MigrationRename, From: "oldroot/child", To: "oldroot/child-next"},
		{Type: MigrationRenameDir, From: "oldroot", To: "newroot"},
	}}
	result, err := ExecuteMigrations(classified, dir, map[string]string{}, nil)
	if err != nil {
		t.Fatalf("同一批的 rename-dir + 后代 rename 不得中断 update: %v", err)
	}
	if result.Renamed != 2 {
		t.Fatalf("两个迁移都应执行，实际 %#v", result)
	}
	if got := readFile(t, filepath.Join(dir, "newroot/child-next/SKILL.md")); got != "skill body" {
		t.Fatalf("最终落点内容不对: %q", got)
	}
	if _, err := os.Stat(filepath.Join(dir, "oldroot")); !os.IsNotExist(err) {
		t.Fatalf("旧根必须消失（err=%v）", err)
	}
}

// TestExecuteMigrationsRemapsChainedRenameDirs 锁住链式重写：A→B→C 同批执行时，
// 重写必须按执行顺序累积。只应用第一条命中会把后代项指向已经被搬走的中间根。
func TestExecuteMigrationsRemapsChainedRenameDirs(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "root-a/child/SKILL.md"), "skill body")

	classified := &ClassifiedMigrations{Auto: []MigrationItem{
		{Type: MigrationRenameDir, From: "root-a", To: "root-b"},
		{Type: MigrationRenameDir, From: "root-b", To: "root-c"},
		{Type: MigrationRename, From: "root-a/child", To: "root-a/child-next"},
	}}
	result, err := ExecuteMigrations(classified, dir, map[string]string{}, nil)
	if err != nil {
		t.Fatalf("链式目录搬迁 + 后代 rename 不得中断 update: %v", err)
	}
	if result.Renamed != 3 {
		t.Fatalf("三个迁移都应执行，实际 %#v", result)
	}
	if got := readFile(t, filepath.Join(dir, "root-c/child-next/SKILL.md")); got != "skill body" {
		t.Fatalf("链式重写后落点应为最终根 root-c，实际内容 %q", got)
	}
	if _, err := os.Stat(filepath.Join(dir, "root-b")); !os.IsNotExist(err) {
		t.Fatalf("中间根必须消失（err=%v）", err)
	}
}

// TestExecuteMigrationsDoesNotRewriteAfterSourceDeletion 锁住「删源保目标」分支：
// 该分支没有把源搬到新根（源已删除），不得记录重写。否则后续项会被指向新根下
// 的同名路径，把目标目录里的当前模板文件当成迁移源搬走。
func TestExecuteMigrationsDoesNotRewriteAfterSourceDeletion(t *testing.T) {
	dir := t.TempDir()
	const targetRel = "newroot/keep.md"
	writeFile(t, filepath.Join(dir, "old", "keep.md"), "current template")
	writeFile(t, filepath.Join(dir, filepath.FromSlash(targetRel)), "current template")
	hashes := TemplateHashes{
		"old/keep.md": ComputeHash("current template"),
		targetRel:     ComputeHash("current template"),
	}
	if err := SaveHashes(dir, hashes); err != nil {
		t.Fatal(err)
	}

	templates := map[string]string{targetRel: "current template"}
	classified := &ClassifiedMigrations{Auto: []MigrationItem{
		{Type: MigrationRenameDir, From: "old", To: "newroot"},
		{Type: MigrationRename, From: "old/keep.md", To: "old/keep-next.md"},
	}}
	result, err := ExecuteMigrations(classified, dir, templates, nil)
	if err != nil {
		t.Fatalf("删源保目标后的后代项应跳过而非中断 update: %v", err)
	}
	if result.Renamed != 1 || result.Skipped != 1 {
		t.Fatalf("目录迁移应执行、后代项应跳过，实际 %#v", result)
	}
	if got := readFile(t, filepath.Join(dir, filepath.FromSlash(targetRel))); got != "current template" {
		t.Fatalf("新根下的当前模板文件被错误搬走: %q", got)
	}
	if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash("newroot/keep-next.md"))); !os.IsNotExist(err) {
		t.Fatalf("删源分支不得产生重写（err=%v）", err)
	}
}

func TestCompareVersions(t *testing.T) {
	cases := []struct {
		l, r string
		want int
	}{
		{"0.1.0", "0.1.0", 0},
		{"0.2.0", "0.1.0", 1},
		{"0.1.0", "0.2.0", -1},
		{"0.1.10", "0.1.9", 1},
		{"1.0.0", "0.9.9", 1},
		{"0.1.0-dev", "0.1.0", 0},
		{"unknown", "0.1.0", -1},
	}
	for _, c := range cases {
		if got := CompareVersions(c.l, c.r); got != c.want {
			t.Errorf("CompareVersions(%q,%q) = %d, 期望 %d", c.l, c.r, got, c.want)
		}
	}
}

func TestIsPlaceholderVersion(t *testing.T) {
	cases := []struct {
		v    string
		want bool
	}{
		{"0.1.0", false},
		{"v0.3.0", false},
		{"v0.3.0-2-g4d09c2d", false}, // git describe 的发布间描述，可信
		{"0.1.0-dev", true},          // main.go 无 ldflags 兜底
		{"0.0.0-dev", true},          // Taskfile 无 tag 兜底
		{"", true},
		{"unknown", true},
	}
	for _, c := range cases {
		if got := IsPlaceholderVersion(c.v); got != c.want {
			t.Errorf("IsPlaceholderVersion(%q) = %v, 期望 %v", c.v, got, c.want)
		}
	}
}

func TestVersionFileRoundTrip(t *testing.T) {
	dir := t.TempDir()
	mkWorkflowDir(t, dir)
	if got := ReadInstalledVersion(dir); got != "unknown" {
		t.Fatalf("缺版本文件应返回 unknown，实际 %q", got)
	}
	if err := WriteInstalledVersion(dir, "0.3.0"); err != nil {
		t.Fatal(err)
	}
	if got := ReadInstalledVersion(dir); got != "0.3.0" {
		t.Fatalf("往返不一致: %q", got)
	}
	// 与 init 一致：不带结尾换行。
	raw := readFile(t, filepath.Join(dir, DirWorkflow, FileVersion))
	if raw != "0.3.0" {
		t.Fatalf("版本戳不应有结尾换行: %q", raw)
	}
}

func TestFingerprintPathKinds(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "a.md")
	writeFile(t, file, "hello")

	fp, err := FingerprintPath(file)
	if err != nil {
		t.Fatal(err)
	}
	if fp.Kind != PathFile || fp.Size != 5 {
		t.Fatalf("文件指纹不对: %#v", fp)
	}

	absent, err := FingerprintPath(filepath.Join(dir, "nope"))
	if err != nil || absent.Kind != PathAbsent {
		t.Fatalf("不存在的路径应得到 absent: %#v / %v", absent, err)
	}

	dirFp, err := FingerprintPath(dir)
	if err != nil || dirFp.Kind != PathDirectory || dirFp.SHA256 == "" {
		t.Fatalf("目录指纹不对: %#v / %v", dirFp, err)
	}

	// 目录内容变了，目录指纹必须变——只哈希文件名会让改动被漏掉。
	writeFile(t, filepath.Join(dir, "b.md"), "more")
	dirFp2, err := FingerprintPath(dir)
	if err != nil {
		t.Fatal(err)
	}
	if dirFp2.SHA256 == dirFp.SHA256 {
		t.Fatal("目录内容变化后目录指纹必须变化")
	}
}

func TestFingerprintsEqual(t *testing.T) {
	if !FingerprintsEqual(PathFingerprint{Kind: PathAbsent}, PathFingerprint{Kind: PathAbsent}) {
		t.Fatal("两个 absent 应相等")
	}
	if FingerprintsEqual(PathFingerprint{Kind: PathAbsent}, PathFingerprint{Kind: PathFile}) {
		t.Fatal("不同形态不能相等")
	}
	if !FingerprintsEqual(
		PathFingerprint{Kind: PathFile, SHA256: "a", Size: 1, Mode: 0644},
		PathFingerprint{Kind: PathFile, SHA256: "a", Size: 1, Mode: 0644},
	) {
		t.Fatal("同内容同权限的文件指纹应相等")
	}
	if FingerprintsEqual(
		PathFingerprint{Kind: PathFile, SHA256: "a", Size: 1, Mode: 0644},
		PathFingerprint{Kind: PathFile, SHA256: "a", Size: 1, Mode: 0755},
	) {
		t.Fatal("权限不同不应相等")
	}
}

func TestAblationRoundTrip(t *testing.T) {
	project := t.TempDir()
	stateRoot := t.TempDir()
	t.Setenv(AblationStateRootEnv, stateRoot)

	secret := "# my private spec\n"
	writeFile(t, filepath.Join(project, DirWorkflow, "spec/backend/index.md"), secret)
	writeFile(t, filepath.Join(project, ".agents/skills/a/SKILL.md"), "agent")

	hashes := TemplateHashes{
		".agents/skills/a/SKILL.md": ComputeHash("agent"),
	}
	if err := SaveHashes(project, hashes); err != nil {
		t.Fatal(err)
	}

	plan, err := BuildManagedRemovalPlan(project, hashes, BuildManagedRemovalPlanOptions{StrictPaths: true})
	if err != nil {
		t.Fatalf("建计划失败: %v", err)
	}
	entries, err := buildEntriesForTest(project, plan)
	if err != nil {
		t.Fatal(err)
	}

	tx, err := StageAblationTransaction(StageAblationInput{
		ProjectRoot: project,
		Manifest:    hashes,
		Entries:     entries,
	}, StageAblationOptions{Version: "0.1.0"})
	if err != nil {
		t.Fatalf("暂存失败: %v", err)
	}
	if tx.State.Status != AblationPreparing {
		t.Fatalf("暂存后状态应为 preparing，实际 %s", tx.State.Status)
	}

	// 事务必须落在项目外。
	if withinPath(tx.Paths.TransactionDir, project) {
		t.Fatal("事务目录绝不能落在项目内")
	}

	if err := os.RemoveAll(filepath.Join(project, DirWorkflow)); err != nil {
		t.Fatal(err)
	}
	for _, d := range plan.Deletions {
		if isWorkflowPath(d.PosixPath) {
			continue
		}
		_ = os.Remove(d.AbsPath)
	}
	if err := VerifyAblatedState(tx); err != nil {
		t.Fatalf("消融校验失败: %v", err)
	}
	if err := TransitionAblationState(tx, AblationApplied); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(project, DirWorkflow)); !os.IsNotExist(err) {
		t.Fatal(".specrune/ 应已被移除")
	}

	reloaded, err := LoadAblationTransaction(project)
	if err != nil || reloaded == nil {
		t.Fatalf("加载事务失败: %v", err)
	}
	if err := RestoreAblationTransaction(reloaded, RestoreAblationOptions{DeleteAfterRestore: true}); err != nil {
		t.Fatalf("还原失败: %v", err)
	}
	if got := readFile(t, filepath.Join(project, DirWorkflow, "spec/backend/index.md")); got != secret {
		t.Fatalf("用户数据未精确还原: %q", got)
	}
	if got := readFile(t, filepath.Join(project, ".agents/skills/a/SKILL.md")); got != "agent" {
		t.Fatalf("受管文件未还原: %q", got)
	}
	if _, err := os.Stat(reloaded.Paths.TransactionDir); !os.IsNotExist(err) {
		t.Fatal("还原后事务必须被删除")
	}
}

func TestRestoreDetectsConflict(t *testing.T) {
	project := t.TempDir()
	stateRoot := t.TempDir()
	t.Setenv(AblationStateRootEnv, stateRoot)

	writeFile(t, filepath.Join(project, ".agents/skills/a/SKILL.md"), "agent")
	hashes := TemplateHashes{".agents/skills/a/SKILL.md": ComputeHash("agent")}

	plan, err := BuildManagedRemovalPlan(project, hashes, BuildManagedRemovalPlanOptions{StrictPaths: true})
	if err != nil {
		t.Fatal(err)
	}
	entries, err := buildEntriesForTest(project, plan)
	if err != nil {
		t.Fatal(err)
	}
	tx, err := StageAblationTransaction(StageAblationInput{
		ProjectRoot: project,
		Manifest:    hashes,
		Entries:     entries,
	}, StageAblationOptions{Version: "0.1.0"})
	if err != nil {
		t.Fatal(err)
	}
	_ = os.Remove(filepath.Join(project, ".agents/skills/a/SKILL.md"))
	if err := TransitionAblationState(tx, AblationApplied); err != nil {
		t.Fatal(err)
	}

	// 消融期间用户又建了同名文件 → 还原必须被拒绝且零写入。
	writeFile(t, filepath.Join(project, ".agents/skills/a/SKILL.md"), "user recreated it")

	reloaded, err := LoadAblationTransaction(project)
	if err != nil || reloaded == nil {
		t.Fatal(err)
	}
	err = RestoreAblationTransaction(reloaded, RestoreAblationOptions{DeleteAfterRestore: true})
	if err == nil {
		t.Fatal("存在冲突时还原必须失败")
	}
	if got := readFile(t, filepath.Join(project, ".agents/skills/a/SKILL.md")); got != "user recreated it" {
		t.Fatalf("冲突时不得写入任何东西，实际内容: %q", got)
	}
}

func TestAssertExternalStateRoot(t *testing.T) {
	project := t.TempDir()
	if err := AssertExternalStateRoot(project, filepath.Join(project, "inside")); err == nil {
		t.Fatal("项目内的事务根目录必须被拒绝")
	}
	outside := t.TempDir()
	if err := AssertExternalStateRoot(project, outside); err != nil {
		t.Fatalf("项目外的位置应被接受: %v", err)
	}
}

func TestValidateAblationStateRejectsBadShape(t *testing.T) {
	base := func() AblationState {
		return AblationState{
			SchemaVersion:   AblationSchemaVersion,
			Status:          AblationPreparing,
			ProjectRoot:     "/p",
			ProjectKey:      "k",
			SpecruneVersion: "0.1.0",
			Capabilities:    []string{FullAblationCapability},
			CreatedAt:       "2026-01-01T00:00:00Z",
			Manifest:        map[string]string{},
			Entries: []AblationEntry{{
				RelativePath: ".specrune",
				Pre:          PathFingerprint{Kind: PathDirectory, SHA256: "a"},
				BackupPath:   "backup/.specrune",
			}},
		}
	}
	if err := validateAblationState(base()); err != nil {
		t.Fatalf("合法状态不应报错: %v", err)
	}
	bad := base()
	bad.Entries = nil
	if err := validateAblationState(bad); err == nil {
		t.Fatal("没有条目的事务必须被拒绝")
	}
	bad = base()
	bad.SpecruneVersion = ""
	if err := validateAblationState(bad); err == nil {
		t.Fatal("版本字段为空的事务必须被拒绝（归一后新键是唯一必需版本字段）")
	}
	bad = base()
	bad.Entries[0].RelativePath = "../escape"
	if err := validateAblationState(bad); err == nil {
		t.Fatal("逃出仓库的路径必须被拒绝")
	}
	bad = base()
	bad.Entries[0].BackupPath = "somewhere/else"
	if err := validateAblationState(bad); err == nil {
		t.Fatal("备份路径必须与项目路径匹配")
	}
}

// buildEntriesForTest 复用 CLI 层的建条目逻辑的等价实现。
//
// 这里不能直接用 cli 包的私有函数（会形成循环依赖），所以按同样的规则
// 重新实现一遍：删除项 → 期望 absent；擦除项 → 期望擦除后的文件指纹。
func buildEntriesForTest(projectRoot string, plan *ManagedRemovalPlan) ([]AblationEntry, error) {
	var entries []AblationEntry
	seen := map[string]bool{}
	add := func(rel string, pre, expected PathFingerprint) {
		if seen[rel] {
			return
		}
		seen[rel] = true
		e := AblationEntry{RelativePath: rel, Pre: pre, ExpectedAblated: expected}
		if pre.Kind != PathAbsent {
			e.BackupPath = "backup/" + rel
		}
		entries = append(entries, e)
	}
	for _, d := range plan.Deletions {
		if isWorkflowPath(d.PosixPath) {
			continue
		}
		pre, err := FingerprintPath(d.AbsPath)
		if err != nil {
			return nil, err
		}
		add(d.PosixPath, pre, PathFingerprint{Kind: PathAbsent})
	}
	pre, err := FingerprintPath(filepath.Join(projectRoot, DirWorkflow))
	if err != nil {
		return nil, err
	}
	add(DirWorkflow, pre, PathFingerprint{Kind: PathAbsent})
	return entries, nil
}

func isWorkflowPath(p string) bool {
	return p == DirWorkflow || strings.HasPrefix(p, DirWorkflow+"/")
}
