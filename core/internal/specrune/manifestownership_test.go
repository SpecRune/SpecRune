package specrune

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"specrune/internal/disk"
	"specrune/internal/specrune/assets"
)

// 本文件锁住 R1：**清单条目必须能追溯到本工具的写入来源**。
//
// 缺陷的形状：`InitializeHashes` 对 `.specrune/` 走无差别递归扫描
// （`templatehash.go` 的 `collectHashableFiles`），从 `.specrune/` 往上问的
// 「谁写的」从来没有被问过。于是用户自己丢进 `.specrune/` 的文件也会被登记成
// 受管条目，而清单条目在 uninstall / ablate 里是**逐条 unlink 授权**——用户没法
// 从清单本身分辨一条授权到底该不该生效。
//
// 递归扫描不能收窄，但**理由必须写准**，否则下一个读者会顺着错的前提往下推：
// 错的说法是「盲扫整体是三向合并的基线」——`AnalyzeChanges` 的分类循环只遍历
// templates 的 key，`.specrune/` 下不在模板集合里的键永远进不了三向合并，剪掉它们
// 一个值都不损失。
//
// 对的理由是**保住那两个条目的来源**：workflow.md / config.yaml 的清单条目只可能
// 来自盲扫——`InitializeHashes` 的 TrackedPaths 分支显式跳过 `.specrune/`
// （`templatehash.go`），而这两条正是三向合并的基线：条目一旦没了，用户改过的
// workflow.md 只能落 ChangeConflict（需人工决定），而不是 ChangeAutoUpdate。
// 要保的是这两条的**来源**，不是整棵树的扫描。
//
// 所以修法不是「别扫」，而是给「谁写的」补上一个明确答案（`manifestWriteSources`），
// 让它 ① 被剪枝回收、② 被用户可见的逐条报告告知、③ 有守护测试在回归时变红。

// TestUntracedManifestKeysIdentifiesForeignFile 是判据本身的主用例
// （验收标准第 1、2 条）。
//
// 夹具刻意把两类文件放在同一个目录里：模板资产与用户自建文件。判据若只看
// 「在不在受管目录里」，两者无法区分——而这正是缺陷本身的成因。
func TestUntracedManifestKeysIdentifiesForeignFile(t *testing.T) {
	dir := t.TempDir()
	write := func(rel, content string) {
		t.Helper()
		writeFile(t, filepath.Join(dir, filepath.FromSlash(rel)), content)
	}

	// 本工具真实写入的模板：全部可追溯，回归不得误判成不可追溯。
	write(".specrune/workflow.md", "wf")
	write(".specrune/config.yaml", "cfg")
	// 核心共享资产：由登记表认领。
	write(".agents/skills/specrune-meta/SKILL.md", "skill")
	write(".agents/skills/specrune-review/SKILL.md", "skill")
	if err := SaveSkillsManifest(ProjectSkillsManifestPath(dir), &SkillsManifest{
		Version: SkillsManifestVersion,
		Scope:   SkillsScopeProject,
	}); err != nil {
		t.Fatal(err)
	}

	// 用户自建、只是碰巧躺在 `.specrune/` 下：必须被判为不可追溯。
	write(".specrune/notes.md", "我的笔记")
	write(".specrune/agents/architect.md", "我自己写的角色定义")

	hashes := TemplateHashes{}
	for _, rel := range []string{
		".specrune/workflow.md", ".specrune/config.yaml",
		".agents/skills/specrune-meta/SKILL.md", ".agents/skills/specrune-review/SKILL.md",
		".specrune/notes.md", ".specrune/agents/architect.md",
	} {
		hashes[rel] = ComputeHash("whatever")
	}
	// ConfiguredPlatforms 从磁盘上的清单判定「装了哪些平台」，必须先落盘。
	if err := SaveHashes(dir, hashes); err != nil {
		t.Fatal(err)
	}

	got := UntracedManifestKeys(dir, hashes)

	want := map[string]bool{".specrune/notes.md": true, ".specrune/agents/architect.md": true}
	if len(got) != len(want) {
		t.Fatalf("不可追溯条目应恰好是 %d 条，实际 %#v", len(want), got)
	}
	for _, p := range got {
		if !want[p] {
			t.Errorf("%s 是本工具真实写入的模板，必须可追溯（不得误判）", p)
		}
	}
}

// TestUntracedManifestKeysCoversPendingMigrationSources 锁住「待执行迁移的源」
// 这条豁免。
//
// 判据若只认当前版本分发的资产，`.pi/skills/` 下还没搬走的技能文件会被判成
// 不可追溯——而它们确实是本工具写的（只是落在改名前的位置）。误判的后果是
// 剪枝把一条真实授权剪掉，rename-dir 迁移因此永远触发不了，文件留在旧位置
// 成为永久孤儿。与剪枝保留规则 2 读同一份来源。
func TestUntracedManifestKeysCoversPendingMigrationSources(t *testing.T) {
	dir := t.TempDir()
	// 迁移未执行：源还在盘上。
	writeFile(t, filepath.Join(dir, ".pi/skills/specrune-meta/SKILL.md"), "skill")

	hashes := TemplateHashes{".pi/skills/specrune-meta/SKILL.md": ComputeHash("skill")}
	if err := SaveHashes(dir, hashes); err != nil {
		t.Fatal(err)
	}
	if got := UntracedManifestKeys(dir, hashes); len(got) != 0 {
		t.Fatalf("待执行迁移的源键必须可追溯，实际被判不可追溯: %#v", got)
	}
}

// TestPruneDropsUntraceableEntries 覆盖存量处置路径（验收标准第 4 条）：
// 不可追溯条目由 PruneOrphanManifestKeys 剪掉，**不是静默保留**。
//
// 同时锁住剪枝不能伤到的那一半：`workflow.md` / `config.yaml` 必须留下——
// update 的三向合并对模板集合的 key 求值，剪掉它们会让「用户改过 workflow.md」
// 退化成永远覆盖（R4）。这条断言是规则 1 从「`.specrune/` 恒保留」收窄的全部
// 依据所在。
func TestPruneDropsUntraceableEntries(t *testing.T) {
	dir := t.TempDir()
	write := func(rel, content string) {
		t.Helper()
		writeFile(t, filepath.Join(dir, filepath.FromSlash(rel)), content)
	}
	write(".specrune/workflow.md", "wf")
	write(".specrune/config.yaml", "cfg")
	write(".specrune/notes.md", "用户自己的笔记")
	write(".some-other-tool/config.md", "别的工具的配置")

	hashes := TemplateHashes{
		".specrune/workflow.md":      ComputeHash("wf"),
		".specrune/config.yaml":      ComputeHash("cfg"),
		".specrune/notes.md":         ComputeHash("用户自己的笔记"),
		".some-other-tool/config.md": ComputeHash("别的工具的配置"),
	}
	if err := SaveHashes(dir, hashes); err != nil {
		t.Fatal(err)
	}

	persist := false
	got, err := PruneOrphanManifestKeys(dir, hashes, PruneOptions{Persist: &persist})
	if err != nil {
		t.Fatal(err)
	}

	for _, keep := range []string{".specrune/workflow.md", ".specrune/config.yaml"} {
		if _, ok := got.Hashes[keep]; !ok {
			t.Errorf("%s 是三向合并的基线，绝不能被剪掉", keep)
		}
	}
	for _, drop := range []string{".specrune/notes.md", ".some-other-tool/config.md"} {
		if _, ok := got.Hashes[drop]; ok {
			t.Errorf("%s 追不到本工具的写入来源，必须被剪掉", drop)
		}
		if !slices.Contains(got.Pruned, drop) {
			t.Errorf("%s 必须出现在剪枝报告里（剪枝是写盘动作，不可见的写盘比不写更糟）", drop)
		}
	}
}

// TestRuntimeDirsStayOutOfManifest 锁住 `.state/` / `.runtime/` 的排除。
//
// 这两处是本工具写的**运行时状态**而非模板，`InitializeHashes` 的无差别递归
// 扫描会扫进来（实测：7 条里 3 条），而 update 的三向合并对它们一个都求不到值。
// 结果是清单凭空多出上百条归属不可追溯的条目，剪枝时逐条报告把真正的孤儿盖掉。
// 与 `.current-task`（同样是本工具写的、同样不进清单）同一处置。
func TestRuntimeDirsStayOutOfManifest(t *testing.T) {
	dir := t.TempDir()
	write := func(rel string) {
		t.Helper()
		writeFile(t, filepath.Join(dir, filepath.FromSlash(rel)), "x")
	}
	write(".specrune/workflow.md")
	write(".specrune/.state/snapshots/index.json")
	write(".specrune/.runtime/sessions/opencode_ses_x.json")

	if _, err := InitializeHashes(dir, InitializeHashesOptions{TrackedPaths: map[string]bool{}}); err != nil {
		t.Fatal(err)
	}
	hashes := LoadHashes(dir)
	for _, key := range []string{
		".specrune/.state/snapshots/index.json",
		".specrune/.runtime/sessions/opencode_ses_x.json",
	} {
		if _, ok := hashes[key]; ok {
			t.Errorf("%s 是运行时状态，不是模板，绝不能进清单", key)
		}
	}
	if _, ok := hashes[".specrune/workflow.md"]; !ok {
		t.Error(".specrune/workflow.md 是模板，必须进清单（排除项不能误伤）")
	}
}

// withoutLegacySkillsOutsideProjectScope 在项目没有 skills 清单时，把当前
// 技能资产对应的 `.agents/skills/**` 键从「不可追溯」结果里排除。
//
// init 已不再安装技能；没有项目 scope 清单的 `.agents/skills` 是旧版安装副本，
// 其归属已改由 skills 清单记录，不再是 update 的模板登记表责任。**只排除当前
// 资产清单里的精确路径**：`.agents/skills/zzz/SKILL.md` 这类孤儿仍必须被守护
// 测试抓到，否则等于在孤儿第一次发作的目录上又开了一个盲区。
func withoutLegacySkillsOutsideProjectScope(repoRoot string, keys []string) []string {
	if manifest, ok, err := LoadSkillsManifest(ProjectSkillsManifestPath(repoRoot)); err == nil && ok && manifest.Scope == SkillsScopeProject {
		return keys
	}
	var out []string
	for _, k := range keys {
		if !isCurrentSkillAssetPath(k) {
			out = append(out, k)
		}
	}
	return out
}

func withoutLegacySkillChanges(repoRoot string, changes []FileChange) []FileChange {
	if manifest, ok, err := LoadSkillsManifest(ProjectSkillsManifestPath(repoRoot)); err == nil && ok && manifest.Scope == SkillsScopeProject {
		return changes
	}
	var out []FileChange
	for _, c := range changes {
		if !isCurrentSkillAssetPath(c.RelativePath) {
			out = append(out, c)
		}
	}
	return out
}

// isCurrentSkillAssetPath 判断清单键是否是当前嵌入资产的精确路径。
//
// 只放行当前仍在分发的技能文件；历史改名/删除留下的旧技能键、以及用户自己
// 放进 `.agents/skills` 的路径都不在白名单里，必须继续被差集/归属守护抓到。
func isCurrentSkillAssetPath(rel string) bool {
	rel = toPosixPath(rel)
	for _, s := range assets.Skills() {
		if rel == SharedSkillDir+"/"+s.Name+"/"+s.Rel {
			return true
		}
	}
	return false
}

// TestLegacySkillFilterKeepsForeignPaths 锁住「旧技能白名单只放当前资产」：
// 过滤只要放宽成整个 `.agents/skills/` 前缀，孤儿第一次发作的目录又会变成
// 永久盲区。
func TestLegacySkillFilterKeepsForeignPaths(t *testing.T) {
	if !isCurrentSkillAssetPath(SharedSkillDir + "/specrune-meta/SKILL.md") {
		t.Fatal("当前资产应命中白名单")
	}
	for _, p := range []string{
		SharedSkillDir + "/zzz/SKILL.md",
		SharedSkillDir + "/specrune-channel/SKILL.md",
		SharedSkillDir + "/specrune-meta/notes.md",
	} {
		if isCurrentSkillAssetPath(p) {
			t.Fatalf("%s 不是当前资产，不得被旧技能白名单放过", p)
		}
	}
}

// TestRepoManifestHasNoUntraceableEntries 是 R1 的守护测试：真实清单里的每一条
// 都必须能追溯到本工具的写入来源。
//
// 为什么必须比对**真实的**清单：这缺陷在本仓库自己的安装副本上就会发作，而
// 合成夹具证明不了「真实清单是干净的」——它只证明夹具干净。合成夹具那一层由
// 上面的用例覆盖。
//
// core/ 是独立 module，所以下面的路径必然越出 module 边界。找不到清单时跳过
// 而不是失败：core/ 有可能被单独取用，那不是本仓库，而一个恒红的测试会训练
// 所有人忽略它。本仓库里该路径恒定存在。
func TestRepoManifestHasNoUntraceableEntries(t *testing.T) {
	manifest := filepath.Join("..", "..", "..", disk.DirWorkflow, FileHashes)
	if _, err := os.Stat(manifest); err != nil {
		t.Skipf("不在 SpecRune 仓库检出里（找不到 %s），跳过真实清单的归属守护", manifest)
	}
	repoRoot := filepath.Clean(filepath.Join(manifest, "..", ".."))

	hashes := LoadHashes(repoRoot)
	if len(hashes) == 0 {
		t.Fatalf("%s 读不出任何条目，守护测试已失去意义（路径或 schema 变了？）", manifest)
	}

	got := UntracedManifestKeys(repoRoot, hashes)
	got = withoutLegacySkillsOutsideProjectScope(repoRoot, got)
	if len(got) == 0 {
		return
	}
	t.Fatalf("清单里有 %d 条追不到本工具写入来源的条目：%v\n"+
		"  清单条目在 uninstall / ablate 里是一条常驻 unlink 授权，而这份授权的来源\n"+
		"  必须是本工具某一次真实的写入。逐条定性，不要批量剪掉：\n"+
		"    · 本工具写的、当前版本不再分发 → 走 safe-file-delete 的哈希白名单清理，\n"+
		"      并从清单移除；\n"+
		"    · 本工具从没有写过的（InitializeHashes 的无差别递归扫描扫进去的）→\n"+
		"      从清单移除即可，磁盘上的副本随 %s/ 整树删除，无需单独处置；\n"+
		"    · 本工具确实在写、只是漏进了模板登记表 → 把它加进 UpdateTemplateSet，\n"+
		"      否则下一次 update 不会更新它、剪枝会把它当孤儿。\n"+
		"  任何一条只要在这三档里说不清，就是判据本身漏了一处来源。",
		len(got), got, disk.DirWorkflow)
}
