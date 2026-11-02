package specrune

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"specrune/internal/specrune/assets"
	"specrune/internal/specrune/piplatform"
)

// =============================================================================
// 共享资产落位（skills / commands）
// =============================================================================

// TestAssetsAreNonEmpty 防「内容没落盘但安装器默默成功」。
//
// assets 包的读取失败会 panic，但 Skills()/Commands() 返回空切片是完全
// 静默的：embed 指令与目录结构对不上时，init 会愉快地什么都不装。
func TestAssetsAreNonEmpty(t *testing.T) {
	if len(assets.Commands()) == 0 {
		t.Fatal("assets.Commands() 为空")
	}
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

// TestInstallPiLandsSharedAssets 校验 Pi 侧三类新落位。
func TestInstallPiLandsSharedAssets(t *testing.T) {
	root := t.TempDir()
	if _, err := InitProject(root, InitParams{Developer: "alice", Platform: "pi"}); err != nil {
		t.Fatalf("初始化失败: %v", err)
	}

	// skills 落共享根，不落 .pi/skills。
	for _, s := range assets.Skills() {
		rel := SharedSkillDir + "/" + s.Name + "/" + s.Rel
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("技能文件未落盘 %s: %v", rel, err)
		}
		if string(raw) != s.Content {
			t.Fatalf("%s 内容应与内嵌资产一致", rel)
		}
	}
	if _, err := os.Stat(filepath.Join(root, ".pi/skills")); !os.IsNotExist(err) {
		t.Fatal(".pi/skills 不应再被创建")
	}

	// commands 落 .pi/prompts/ 且带 specrune- 前缀。
	for _, c := range assets.Commands() {
		rel := piplatform.CommandDir + "/specrune-" + c.Name + ".md"
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel))); err != nil {
			t.Fatalf("命令未落盘 %s: %v", rel, err)
		}
	}

	// settings.json 挂 prompts。
	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(piplatform.SettingsPath)))
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("settings.json 不是合法 JSON: %v", err)
	}
	arr, _ := doc["prompts"].([]any)
	found := false
	for _, v := range arr {
		if s, ok := v.(string); ok && s == "./prompts" {
			found = true
		}
	}
	if !found {
		t.Fatalf("settings.json 应挂载 ./prompts，实际 %v", doc["prompts"])
	}
}

// TestMergePiSettingsPromptsIdempotent 覆盖 prompts 挂载的三种缺口。
func TestMergePiSettingsPromptsIdempotent(t *testing.T) {
	writeSettings := func(content string) string {
		t.Helper()
		root := t.TempDir()
		abs := filepath.Join(root, filepath.FromSlash(piplatform.SettingsPath))
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(abs, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		return root
	}
	promptsOf := func(t *testing.T, root string) ([]any, map[string]any) {
		t.Helper()
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(piplatform.SettingsPath)))
		if err != nil {
			t.Fatal(err)
		}
		var doc map[string]any
		if err := json.Unmarshal(raw, &doc); err != nil {
			t.Fatal(err)
		}
		arr, _ := doc["prompts"].([]any)
		return arr, doc
	}

	t.Run("两个挂载都齐时跳过", func(t *testing.T) {
		root := writeSettings(`{"extensions":["./extensions/specrune/index.ts"],"prompts":["./prompts"],"mine":1}`)
		_, action, _, err := mergePiSettings(root)
		if err != nil {
			t.Fatal(err)
		}
		if action != "skipped" {
			t.Fatalf("action = %s, want skipped", action)
		}
	})

	t.Run("缺 prompts 时补挂并保留用户键", func(t *testing.T) {
		root := writeSettings(`{"extensions":["./extensions/specrune/index.ts"],"mine":1}`)
		_, action, _, err := mergePiSettings(root)
		if err != nil {
			t.Fatal(err)
		}
		if action != "updated" {
			t.Fatalf("action = %s, want updated", action)
		}
		prompts, doc := promptsOf(t, root)
		if len(prompts) != 1 || prompts[0] != "./prompts" {
			t.Fatalf("prompts = %v", prompts)
		}
		if doc["mine"].(float64) != 1 {
			t.Fatal("用户键丢失")
		}
		// 再跑一次必须幂等。
		_, action, _, err = mergePiSettings(root)
		if err != nil {
			t.Fatal(err)
		}
		if action != "skipped" {
			t.Fatalf("二次合并 action = %s, want skipped", action)
		}
	})

	t.Run("prompts 不是数组时不动文件", func(t *testing.T) {
		root := writeSettings(`{"extensions":["./extensions/specrune/index.ts"],"prompts":"mine"}`)
		_, action, note, err := mergePiSettings(root)
		if err != nil {
			t.Fatal(err)
		}
		if action != "skipped" || note == "" {
			t.Fatalf("action/note = %q/%q，期望 skipped 且带指引", action, note)
		}
		raw, _ := os.ReadFile(filepath.Join(root, filepath.FromSlash(piplatform.SettingsPath)))
		if !strings.Contains(string(raw), `"prompts":"mine"`) && !strings.Contains(string(raw), `"prompts": "mine"`) {
			t.Fatalf("文件被改动: %s", raw)
		}
	})
}

// =============================================================================
// 受管路径归属
// =============================================================================

func TestPlatformOfTemplateSharedAndNewPaths(t *testing.T) {
	cases := map[string]string{
		".agents/skills/specrune-review/SKILL.md":  PlatformShared,
		".pi/prompts/specrune-start.md":            "pi",
		".opencode/skills/specrune-check/SKILL.md": "opencode",
		".opencode/commands/specrune/start.md":     "opencode",
		".opencode/agents/specrune-check.md":       "opencode",
	}
	for p, want := range cases {
		if got := PlatformOfTemplate(p); got != want {
			t.Errorf("PlatformOfTemplate(%q) = %q, want %q", p, got, want)
		}
	}
	// 共享技能根必须整体受管：否则 CleanupEmptyDirs 会把 `.agents` 从
	// 用户的编辑器里删掉。
	if !IsManagedPath(".agents/skills/x/SKILL.md") {
		t.Error(".agents 下的路径必须受管")
	}
	if !IsManagedRootDir(".agents") {
		t.Error(".agents 是受管根，不可删")
	}
}

// TestPlatformTemplatesCoverInstallOutputs 是「模板表 = 安装产物」的双向核对：
// 漂移会让 uninstall 漏删（模板里没有）或 update 误判（清单里有但没人认领）。
func TestPlatformTemplatesCoverInstallOutputs(t *testing.T) {
	tpl := PlatformTemplates()

	// 共享技能：只登记共享根一处落位。
	for _, s := range assets.Skills() {
		p := SharedSkillDir + "/" + s.Name + "/" + s.Rel
		if tpl[p] != s.Content {
			t.Errorf("模板表缺少或内容不符 %s", p)
		}
	}
	for _, c := range assets.Commands() {
		p := piplatform.CommandDir + "/specrune-" + c.Name + ".md"
		if tpl[p] != c.Content {
			t.Errorf("模板表缺少或内容不符 %s", p)
		}
	}
	// 模板表里不该再有旧落位；`.opencode/skills` 尤其危险——它优先级高于共享
	// 根，残留模板会让 update 继续往那边写副本、压过共享根的新内容。
	for p := range tpl {
		if strings.HasPrefix(p, ".pi/skills/") {
			t.Errorf("模板表残留旧落位 %s", p)
		}
		if strings.HasPrefix(p, ".opencode/skills/") {
			t.Errorf("模板表不应再登记 .opencode/skills 落位 %s", p)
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
		if m.Type != MigrationRename {
			continue
		}
		if _, ok := want[m.From]; !ok {
			continue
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
	templates := PlatformTemplates()
	classified := ClassifyMigrations(AllMigrations(), dir, hashes, templates)
	for _, m := range classified.Skip {
		if m.From == ".pi/skills" {
			t.Fatal("清单键已保留时 .pi/skills 迁移不应被 Skip")
		}
	}
}
