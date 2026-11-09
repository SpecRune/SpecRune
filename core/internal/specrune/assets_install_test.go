package specrune

import (
	"path/filepath"
	"strings"
	"testing"

	"specrune/internal/specrune/assets"
)

// =============================================================================
// 共享资产落位（skills / commands）
// =============================================================================

// TestAssetsAreNonEmpty 防「内容没落盘但安装器默默成功」。
//
// assets 包的读取失败会 panic，但 Skills() 返回空切片是完全
// 静默的：embed 指令与目录结构对不上时，init 会愉快地什么都不装。
func TestAssetsAreNonEmpty(t *testing.T) {
	if len(assets.Skills()) == 0 {
		t.Fatal("assets.Skills() 为空")
	}
	// 每个技能必须有 SKILL.md，否则宿主不会把它当技能加载。
	seen := map[string]bool{}
	for _, s := range assets.Skills() {
		seen[s.Name] = true
		if s.Rel == "SKILL.md" && strings.TrimSpace(s.Content) == "" {
			t.Fatalf("%s/SKILL.md 为空", s.Name)
		}
	}
	if len(seen) < 2 {
		t.Fatalf("技能数 %d 异常偏少", len(seen))
	}
}

// TestSkillFrontmatterIsHostLoadable 锁住「技能能被宿主加载」这个最小前提。
//
// 2026-10-02 实测事故：`specrune-session-insight` 的 description 里写了
// `journal: what was done`，而 YAML 的 plain scalar 不允许出现 `: `（冒号加空格）。
// 宿主解析 frontmatter 失败后**静默不注册**该技能——技能在宿主里直接消失，而全套
// 测试当时全绿：TestAssetsAreNonEmpty 只查文件非空，全仓没有一处校验 frontmatter。
//
// 这类缺陷的特征是「本地看不出来、跑起来才发现、且没有任何报错」，只能靠测试钉。
func TestSkillFrontmatterIsHostLoadable(t *testing.T) {
	checked := 0
	for _, s := range assets.Skills() {
		if s.Rel != "SKILL.md" {
			continue
		}
		checked++
		t.Run(s.Name, func(t *testing.T) {
			lines := strings.Split(strings.ReplaceAll(s.Content, "\r\n", "\n"), "\n")
			if len(lines) < 3 || strings.TrimSpace(lines[0]) != "---" {
				t.Fatalf("首行必须是 ---，实际 %q", lines[0])
			}
			end := -1
			for i := 1; i < len(lines); i++ {
				if strings.TrimSpace(lines[i]) == "---" {
					end = i
					break
				}
			}
			if end < 0 {
				t.Fatal("frontmatter 没有闭合的 ---")
			}

			fields := map[string]string{}
			for _, line := range lines[1:end] {
				k, v, ok := strings.Cut(line, ": ")
				if !ok {
					continue
				}
				fields[k] = v
				// plain scalar 里的 ": " 是 frontmatter 解析失败的头号原因。
				// 带引号的标量是安全的，跳过。
				if strings.HasPrefix(v, `"`) || strings.HasPrefix(v, `'`) {
					continue
				}
				if idx := strings.Index(v, ": "); idx >= 0 {
					t.Errorf("%s 的值里出现 %q\n"+
						"YAML plain scalar 不允许「冒号+空格」，宿主会解析失败并**静默不注册**该技能。"+
						"改写成破折号，或给整个值加引号。",
						k, v[idx:min(idx+24, len(v))])
				}
			}

			if fields["name"] == "" {
				t.Error("frontmatter 缺 name")
			} else if fields["name"] != s.Name {
				// 宿主以 name 注册技能；与目录名不一致会加载成另一个 ID。
				t.Errorf("name %q 与目录名 %q 不一致", fields["name"], s.Name)
			}
			if fields["description"] == "" {
				t.Error("frontmatter 缺 description——没有它宿主不会触发这个技能")
			}
		})
	}
	if checked < 2 {
		t.Fatalf("只校验了 %d 个技能的 frontmatter，资产枚举可能已失效", checked)
	}
}

// =============================================================================
// 受管路径归属
// =============================================================================

func TestCoreManagedPaths(t *testing.T) {
	// 共享技能根必须整体受管：否则 CleanupEmptyDirs 会把 `.agents` 从
	// 用户的编辑器里删掉。
	if !IsManagedPath(".agents/skills/x/SKILL.md") {
		t.Error(".agents 下的路径必须受管")
	}
	if !IsManagedRootDir(".agents") {
		t.Error(".agents 是受管根，不可删")
	}
	// 平台配置目录已不归 CLI 管：它们是插件安装器的领地。
	for _, p := range []string{".pi/agents/x.md", ".opencode/plugins/x.ts", ".claude/settings.json", ".codex/hooks.json", ".dsh/plugin.js"} {
		if IsManagedPath(p) {
			t.Errorf("%s 不再属于 CLI 受管面", p)
		}
	}
}

// TestUpdateTemplateSetCoversCoreAssets 是「模板集合 = 项目 scope 安装产物」的核对：
// 项目技能清单存在且 scope=project 时，共享技能必须全部在集合里；集合不得再含
// 任何平台安装落位。
func TestUpdateTemplateSetCoversCoreAssets(t *testing.T) {
	dir := t.TempDir()
	if err := SaveSkillsManifest(ProjectSkillsManifestPath(dir), &SkillsManifest{
		Version: SkillsManifestVersion,
		Scope:   SkillsScopeProject,
	}); err != nil {
		t.Fatal(err)
	}
	set := UpdateTemplateSet(dir)
	for _, s := range assets.Skills() {
		p := SharedSkillDir + "/" + s.Name + "/" + s.Rel
		if set[p] != s.Content {
			t.Errorf("模板集合缺少或内容不符 %s", p)
		}
	}
	for p := range set {
		for _, dir := range []string{".pi/", ".opencode/", ".claude/", ".codex/", ".dsh/"} {
			if strings.HasPrefix(p, dir) {
				t.Errorf("模板集合残留平台落位 %s", p)
			}
		}
	}
}

// TestUpdateTemplateSetSkipsSkillsWithoutProjectManifest 锁住新安装模型：
// init 不再装技能，没有项目 scope 清单时 update 不纳入技能、也不凭空创建它们。
func TestUpdateTemplateSetSkipsSkillsWithoutProjectManifest(t *testing.T) {
	dir := t.TempDir()
	set := UpdateTemplateSet(dir)
	for _, s := range assets.Skills() {
		p := SharedSkillDir + "/" + s.Name + "/" + s.Rel
		if _, ok := set[p]; ok {
			t.Fatalf("没有项目技能清单时 %s 不应进模板集合", p)
		}
	}
	// 全局 scope 清单也不该让项目 update 纳管技能。
	if err := SaveSkillsManifest(filepath.Join(dir, "global-skills", GlobalSkillsManifestName), &SkillsManifest{
		Version: SkillsManifestVersion,
		Scope:   SkillsScopeGlobal,
	}); err != nil {
		t.Fatal(err)
	}
	set = UpdateTemplateSet(dir)
	for _, s := range assets.Skills() {
		if _, ok := set[SharedSkillDir+"/"+s.Name+"/"+s.Rel]; ok {
			t.Fatalf("global scope 清单不应影响项目 update 的技能模板")
		}
	}
}

// =============================================================================
// 迁移：.pi/skills → .agents/skills
// =============================================================================

func TestSkillsMigrationRegistered(t *testing.T) {
	var found bool
	for _, m := range AllMigrations() {
		if m.Type == MigrationRenameDir && m.From == ".pi/skills" && m.To == ".agents/skills" {
			found = true
		}
	}
	if !found {
		t.Fatal("缺少 .pi/skills → .agents/skills 的 rename-dir 迁移")
	}
}

// TestContinueRenameMigrationsRegistered 锁定 0.7.5 更名的六个落位。
//
// 漏一条不会报错：旧安装里的 specrune-continue 技能目录或 continue.md 会与新的
// next 并存，旧 description 仍会响应 /continue——这正是本次改名要消除的冲突。
// 其中 `.claude/skills` 与 `.pi/skills` 在本仓没有安装副本，只能靠这张表钉住。
// 技能目录走 rename-dir（目录迁移），命令文件仍走 rename。
func TestContinueRenameMigrationsRegistered(t *testing.T) {
	want := map[string]string{
		".agents/skills/specrune-continue":        ".agents/skills/specrune-next",
		".pi/skills/specrune-continue":            ".pi/skills/specrune-next",
		".claude/skills/specrune-continue":        ".claude/skills/specrune-next",
		".opencode/commands/specrune/continue.md": ".opencode/commands/specrune/next.md",
		".pi/prompts/specrune-continue.md":        ".pi/prompts/specrune-next.md",
		".claude/commands/specrune-continue.md":   ".claude/commands/specrune-next.md",
	}
	got := map[string]string{}
	for _, m := range AllMigrations() {
		if m.Type != MigrationRename && m.Type != MigrationRenameDir {
			continue
		}
		if _, ok := want[m.From]; !ok {
			continue
		}
		wantType := MigrationRename
		if strings.Contains(m.From, "/skills/") {
			wantType = MigrationRenameDir
		}
		if m.Type != wantType {
			t.Errorf("%s 的迁移类型 = %q, want %q（技能目录必须走 rename-dir）", m.From, m.Type, wantType)
		}
		got[m.From] = m.To
		if m.Version != "0.7.5" {
			t.Errorf("%s 的迁移版本 = %q, want 0.7.5（版本不对等于这条迁移永不执行）", m.From, m.Version)
		}
	}
	for from, to := range want {
		if got[from] != to {
			t.Errorf("缺迁移 %s → %s（实际目标 %q）", from, to, got[from])
		}
	}
}

// TestSkillRenameCoversAllInstallRoots 直接钉 K9：每个技能改名必须在 .agents、
// .claude、.pi 三个安装落位各有一条迁移。漏一条不会让现有测试变红，只会让
// 用户侧旧名残留——bootstrap 的 .pi/.claude 遗漏正是这样活下来的。
//
// 类型同样是契约的一部分：技能目录必须用 rename-dir。登记成文件级 rename 时，
// 迁移会把整个目录当文件处理（目标已存在时甚至只认「普通文件」而永远 Conflict），
// 三根齐全也救不回来。
func TestSkillRenameCoversAllInstallRoots(t *testing.T) {
	roots := []string{".agents/skills", ".claude/skills", ".pi/skills"}
	// 新技能名 → 已登记的源根集合。
	renames := map[string]map[string]bool{}
	for _, m := range AllMigrations() {
		if m.Type != MigrationRename && m.Type != MigrationRenameDir {
			continue
		}
		fromRoot, fromSkill, ok := cutSkillMigrationPath(m.From)
		if !ok {
			continue
		}
		toRoot, toSkill, ok := cutSkillMigrationPath(m.To)
		if !ok || fromRoot != toRoot {
			continue
		}
		if fromSkill == toSkill {
			continue
		}
		if m.Type != MigrationRenameDir {
			t.Errorf("%s 的迁移类型 = %q, want %q（技能目录必须走 rename-dir）", m.From, m.Type, MigrationRenameDir)
			continue
		}
		if !liveSkillNames()[toSkill] {
			continue
		}
		if renames[toSkill] == nil {
			renames[toSkill] = map[string]bool{}
		}
		renames[toSkill][fromRoot] = true
	}
	if len(renames) == 0 {
		t.Fatal("没有任何技能改名迁移：本守护会空转")
	}
	for skill, covered := range renames {
		for _, root := range roots {
			if !covered[root] {
				t.Errorf("技能 %s 的改名缺 %s 落位（K9：技能/命令改名必须覆盖每个安装落位）", skill, root)
			}
		}
	}
}

// cutSkillMigrationPath 把 `<root>/<skill>[/...]` 拆成技能根与技能名。
func cutSkillMigrationPath(posixPath string) (root, skill string, ok bool) {
	for _, root := range []string{".agents/skills", ".claude/skills", ".pi/skills"} {
		rest, found := strings.CutPrefix(posixPath, root+"/")
		if !found {
			continue
		}
		skill, _, _ = strings.Cut(rest, "/")
		return root, skill, skill != ""
	}
	return "", "", false
}

// TestSharedSkillSkipOnlyClaimsExactTemplate 锁定共享技能安装的认领门禁：
// 跳过分支只在磁盘内容与本次模板逐字节一致时认领；改过的文件不得重记哈希
// （那会把改动刷成 update 的基线，让后续 update 静默覆盖）。
func TestSharedSkillSkipOnlyClaimsExactTemplate(t *testing.T) {
	root := t.TempDir()
	if _, err := InstallSharedSkills(root, false, NewWriteRecorder()); err != nil {
		t.Fatal(err)
	}
	skills := assets.Skills()
	edited := SharedSkillDir + "/" + skills[0].Name + "/" + skills[0].Rel
	untouched := SharedSkillDir + "/" + skills[1].Name + "/" + skills[1].Rel
	writeFile(t, filepath.Join(root, filepath.FromSlash(edited)), "user edit")

	rec := NewWriteRecorder()
	if _, err := InstallSharedSkills(root, false, rec); err != nil {
		t.Fatal(err)
	}
	if rec.Tracked()[edited] {
		t.Error("改过的技能文件不得在跳过分支被认领")
	}
	if !rec.Tracked()[untouched] {
		t.Error("未改动的跳过分支仍应认领（保留所有权）")
	}
	if got := readFile(t, filepath.Join(root, filepath.FromSlash(edited))); got != "user edit" {
		t.Error("跳过分支不得改动磁盘")
	}
}

// TestPruneKeepsMigrationDirKeys 是迁移可用的前提：清单键是目录**下**的
// 具体文件，prune 若只按精确匹配保留 from/to，整目录键会被剪光，
// dirHasManifestEntries 随即判假，迁移永远卡在 Skip。
func TestPruneKeepsMigrationDirKeys(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, ".pi/agents/specrune-check.md"), "x")
	// 迁移源必须真的在盘上：分类器第一道闸门就是「源不在 → Skip」，
	// 不写源会让测试测的变成那道闸门，而不是清单键保留。
	writeFile(t, filepath.Join(dir, ".pi/skills/specrune-meta/SKILL.md"), "skill")
	hashes := TemplateHashes{
		".pi/agents/specrune-check.md":      ComputeHash("x"),
		".pi/skills/specrune-meta/SKILL.md": ComputeHash("skill"),
		".pi/sessions/user.jsonl":           "poisoned",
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
		t.Fatal("迁移源目录下的清单键必须保留，否则迁移永远不触发")
	}
	if _, ok := got.Hashes[".pi/sessions/user.jsonl"]; ok {
		t.Fatal("未被认领的运行时数据仍应剪掉")
	}
	// 迁移分类依据同一个清单：保留下来的键必须让目录迁移被 Auto 而非 Skip。
	templates := UpdateTemplateSet(dir)
	classified := ClassifyMigrations(AllMigrations(), dir, hashes, templates)
	for _, m := range classified.Skip {
		if m.From == ".pi/skills" {
			t.Fatal("清单键已保留时 .pi/skills 迁移不应被 Skip")
		}
	}
}
