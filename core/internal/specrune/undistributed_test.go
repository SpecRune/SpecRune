package specrune

import (
	"os"
	"path/filepath"
	"testing"
)

// =============================================================================
// 差集检测：清单有、模板集没有
// =============================================================================

// TestAnalyzeChangesReportsUndistributedPaths 是 R1 的主用例。
//
// 夹具刻意照抄真实事故的形状：一个曾经由本工具分发、当前版本已从模板集合里
// 删掉的路径。修复前它对 AnalyzeChanges 完全隐形——分类循环只遍历 templates
// 的 key，这个路径一个桶都进不去，于是既不被分类、不被清理、也不被报告。
func TestAnalyzeChangesReportsUndistributedPaths(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "kept.md"), "v1")
	// orphan.md 在磁盘上，也记在清单里，但本次模板集里没有它。
	writeFile(t, filepath.Join(dir, "orphan.md"), "v1")

	templates := map[string]string{"kept.md": "v1"}
	hashes := TemplateHashes{
		"kept.md":   ComputeHash("v1"),
		"orphan.md": ComputeHash("v1"),
	}

	changes, err := AnalyzeChanges(dir, hashes, templates, nil)
	if err != nil {
		t.Fatal(err)
	}

	if len(changes.NoLongerDistributed) != 1 ||
		changes.NoLongerDistributed[0].RelativePath != "orphan.md" {
		t.Fatalf("清单有、模板集没有的路径必须被报告，实际 %#v", changes.NoLongerDistributed)
	}
	if got := changes.NoLongerDistributed[0].Status; got != ChangeNoLongerDistributed {
		t.Errorf("状态应是 %q，实际 %q", ChangeNoLongerDistributed, got)
	}

	// 三向合并的语义不变：差集条目不得混进任何既有桶。混进去就意味着某个桶
	// 的判定被悄悄改了，而那五个桶正是 update 决定写不写盘的依据。
	buckets := map[string][]FileChange{
		"new":          changes.New,
		"unchanged":    changes.Unchanged,
		"auto-update":  changes.AutoUpdate,
		"conflict":     changes.Conflict,
		"user-deleted": changes.UserDeleted,
	}
	for name, bucket := range buckets {
		for _, f := range bucket {
			if f.RelativePath == "orphan.md" {
				t.Errorf("orphan.md 不应出现在 %s 桶里（三向合并语义必须不变）", name)
			}
		}
	}

	// 差集没有「当前版本的内容」可言。留空让「写不出内容」在类型上就是显式的，
	// 调用方无法误把它当成一份待写出的模板。
	if content := changes.NoLongerDistributed[0].NewContent; content != "" {
		t.Errorf("差集条目不得带内容（没有可写的模板），实际 %q", content)
	}
}

// TestCollectUndistributedExcludesNonOrphanKeys 锁住三类排除项。
//
// 每一类都会让「报告」变成噪声，而噪声的代价是真实的：用户配一次
// update.skip、或者有一条迁移还没跑，就凭空多出一批「不再分发」的假警报，
// 于是真正的孤儿也被一起无视——这正是 R1 要防的失败模式。
func TestCollectUndistributedExcludesNonOrphanKeys(t *testing.T) {
	dir := t.TempDir()
	templates := map[string]string{}

	// 排除项判的是「源还在不在盘上」，所以待执行迁移的源必须真的存在，
	// 否则这条用例测的是另一个闸门（源不在 = 迁移已应用 = 不豁免）。
	writeFile(t, filepath.Join(dir, ".pi/agents/"+LegacyUpstreamPrefix+"-check.md"), "old")
	writeFile(t, filepath.Join(dir, ".pi/skills/specrune-meta/SKILL.md"), "old")

	hashes := TemplateHashes{
		// 真孤儿：清单有、模板集没有、不在任何排除项下。
		".pi/agents/a.md": "x",
		// update.skip 覆盖：调用方已把它从 templates 里剔掉了。
		".pi/skipped/b.md": "x",
		// 待执行迁移的源（精确路径）：还没搬走的那次更名。
		".pi/agents/" + LegacyUpstreamPrefix + "-check.md": "x",
		// 待执行迁移的源（目录前缀）：rename-dir 的源是目录，清单记的是它下面的文件。
		".pi/skills/specrune-meta/SKILL.md": "x",
		// 受保护的用户数据。
		".specrune/tasks/01-01-x/prd.md": "x",
		// workspace 已不在保护面内（import 会整树删除，10-26），它和普通
		// 受管文件一样：不在模板集里、没有待执行迁移 = 真孤儿。
		".specrune/workspace/alice/j.md": "x",
		// 逐会话记录（受保护 + 清单排除）：修 R7「不再分发」孤儿误报缺口。
		".specrune/sessions/20261001T000000-aaaa.md": "x",
		// 刻意不进清单的路径（hashExcludePatterns）。
		".specrune/.version":    "x",
		".specrune/.gitignore":  "x",
		".specrune/spec/x/y.md": "x",
	}
	skipPaths := []string{".pi/skipped"}

	got := collectUndistributed(dir, hashes, templates, skipPaths)
	if len(got) != 1 || got[0].RelativePath != ".pi/agents/a.md" {
		t.Fatalf("只应报告真孤儿 .pi/agents/a.md，实际 %#v", got)
	}
}

// TestCollectUndistributedReportsUnderMigrationTarget 是「迁移目标不得被豁免」
// 的守护用例，也就是孤儿在本仓库**第一次发作**的形态：
// `.agents/skills/specrune-channel/` 的 6 个文件。
//
// `.agents/skills` 是 v0.1.1 rename-dir（`.pi/skills` → `.agents/skills`）的目标。
// 豁免规则一旦把 `To` 也算进去，**每一个** skill 路径都被永久豁免——正是出事的
// 目录从此再也不会被任何机制看见。所以迁移一旦执行完（源不在），它的目标路径
// 就与普通受管文件无异：不在模板集里 = 确实停分发 = 必须被报出来。
func TestCollectUndistributedReportsUnderMigrationTarget(t *testing.T) {
	dir := t.TempDir()
	// 迁移已执行：源不在，目标在。
	writeFile(t, filepath.Join(dir, ".agents/skills/specrune-meta/SKILL.md"), "skill")

	hashes := TemplateHashes{
		".agents/skills/specrune-meta/SKILL.md": "x", // 仍在分发，不该被报
		".agents/skills/zzz/SKILL.md":           "x", // 孤儿：必须被报出来
	}
	templates := map[string]string{
		".agents/skills/specrune-meta/SKILL.md": "skill",
	}

	got := collectUndistributed(dir, hashes, templates, nil)
	if len(got) != 1 || got[0].RelativePath != ".agents/skills/zzz/SKILL.md" {
		t.Fatalf("迁移目标下的孤儿必须被报出来，实际 %#v", got)
	}
}

// TestPruneDoesNotKeepAppliedMigrationTargetKeys 锁住剪枝侧的对称改动。
//
// 与上一条同一个判据、另一个消费者：迁移执行完后，`To` 下的未认领键必须
// 被剪掉，否则它在清单里永久留存，而清单条目就是一条常驻的 uninstall unlink
// 授权——一条我们自己都不再负责的文件却留着删除授权，比孤儿本身更糟。
func TestPruneDoesNotKeepAppliedMigrationTargetKeys(t *testing.T) {
	dir := t.TempDir()
	// 让 shared 被判为已配置平台，否则下面的键会因「平台没装」而被另一条规则剪掉，
	// 那样这条用例就测不到迁移豁免这一条了。
	writeFile(t, filepath.Join(dir, ".agents/skills/specrune-meta/SKILL.md"), "skill")
	writeFile(t, filepath.Join(dir, ".agents/skills/zzz/SKILL.md"), "orphan")
	if err := SaveSkillsManifest(ProjectSkillsManifestPath(dir), &SkillsManifest{
		Version: SkillsManifestVersion,
		Scope:   SkillsScopeProject,
	}); err != nil {
		t.Fatal(err)
	}

	hashes := TemplateHashes{
		".agents/skills/specrune-meta/SKILL.md": ComputeHash("skill"),
		".agents/skills/zzz/SKILL.md":           "orphan",
	}
	if err := SaveHashes(dir, hashes); err != nil {
		t.Fatal(err)
	}

	persist := false
	got, err := PruneOrphanManifestKeys(dir, hashes, PruneOptions{Persist: &persist})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := got.Hashes[".agents/skills/zzz/SKILL.md"]; ok {
		t.Fatal("迁移已执行，其目标下的未认领键必须被剪掉（否则清单里留着永久 unlink 授权）")
	}
	if _, ok := got.Hashes[".agents/skills/specrune-meta/SKILL.md"]; !ok {
		t.Fatal("模板集合认领的技能键必须保留")
	}
}

// TestPruneKeepsPendingMigrationSourceKeys 是剪枝侧的对称守护：迁移**还没执行**
// 时，源下的键必须保留，否则 dirHasManifestEntries 查不到，迁移永远卡在 Skip。
func TestPruneKeepsPendingMigrationSourceKeys(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, ".pi/agents/specrune-check.md"), "x")
	writeFile(t, filepath.Join(dir, ".pi/skills/specrune-meta/SKILL.md"), "skill")

	hashes := TemplateHashes{
		".pi/agents/specrune-check.md":      ComputeHash("x"),
		".pi/skills/specrune-meta/SKILL.md": ComputeHash("skill"),
	}
	if err := SaveHashes(dir, hashes); err != nil {
		t.Fatal(err)
	}

	persist := false
	got, err := PruneOrphanManifestKeys(dir, hashes, PruneOptions{Persist: &persist})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := got.Hashes[".pi/skills/specrune-meta/SKILL.md"]; !ok {
		t.Fatal("待执行迁移的源键必须保留，否则那次迁移永远触发不了")
	}
}

// TestRepoManifestHasNoUndistributedEntries 是 R3 的守护测试：真实清单与真实
// 模板集合的差集必须为空。
//
// 为什么必须比对**真实的**清单：孤儿缺陷在本仓库已发作两次，两次都在这个
// 仓库自己的安装副本上，而合成夹具证明不了「真实清单里没有孤儿」——它只证明
// 夹具里没有。合成夹具那一层由上面的用例覆盖。
//
// core/ 是独立 module，所以下面的路径必然越出 module 边界。找不到清单时跳过
// 而不是失败：core/ 有可能被单独取用，那不是本仓库，而一个恒红的测试会训练
// 所有人忽略它。本仓库里该路径恒定存在，CI 恒定执行这条断言。
func TestRepoManifestHasNoUndistributedEntries(t *testing.T) {
	manifest := filepath.Join("..", "..", "..", DirWorkflow, FileHashes)
	if _, err := os.Stat(manifest); err != nil {
		t.Skipf("不在 SpecRune 仓库检出里（找不到 %s），跳过真实清单的差集守护", manifest)
	}
	repoRoot := filepath.Clean(filepath.Join(manifest, "..", ".."))

	hashes := LoadHashes(repoRoot)
	if len(hashes) == 0 {
		t.Fatalf("%s 读不出任何条目，守护测试已失去意义（路径或 schema 变了？）", manifest)
	}

	got := collectUndistributed(repoRoot, hashes, UpdateTemplateSet(repoRoot), LoadUpdateSkipPaths(repoRoot))
	got = withoutLegacySkillChanges(repoRoot, got)
	if len(got) == 0 {
		return
	}
	var paths []string
	for _, f := range got {
		paths = append(paths, f.RelativePath)
	}
	t.Fatalf("清单与模板集合的差集非空（%d 条）：%v\n"+
		"  清单说这些文件归本工具管，而当前版本不再分发它们。孤儿对 update 完全隐形：\n"+
		"  不被分类、不被清理、也不被报告（直到 uninstall 按清单逐条 unlink）。\n"+
		"  逐条定性，不要批量剪掉：确实停分发 → 从清单移除（磁盘上若有副本且内容\n"+
		"  未变，走 safe-file-delete 的哈希白名单路径清理）；仍在分发 → 把它加回\n"+
		"  模板集合。漏掉的路径会一直留到下一次人工审计。",
		len(got), paths)
}
