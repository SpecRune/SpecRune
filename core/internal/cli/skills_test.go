package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"specrune/internal/specrune"
	"specrune/internal/specrune/assets"
)

// skills_test.go 覆盖 `specrune skills` 的 CLI 契约：scope 落点、JSON 稳定字段、
// 链接/复制模式、用户改动保留、以及 init / update / uninstall 的 scope 边界。

func isolateSkillsHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	return home
}

func newSkillsApp(t *testing.T) (*App, string) {
	t.Helper()
	root := t.TempDir()
	return &App{
		Version: "test",
		Stdout:  &strings.Builder{},
		Stderr:  &strings.Builder{},
		Stdin:   strings.NewReader(""),
		Cwd:     root,
	}, root
}

func seedProjectSkills(t *testing.T, root string) {
	t.Helper()
	if _, err := specrune.InstallSkills(specrune.SkillsOptions{
		Adapter: "opencode",
		Scope:   specrune.SkillsScopeProject,
		Dir:     root,
	}); err != nil {
		t.Fatalf("安装项目技能失败: %v", err)
	}
}

func runSkillsJSON(t *testing.T, app *App, args ...string) specrune.SkillsResult {
	t.Helper()
	if b, ok := app.Stdout.(*strings.Builder); ok {
		b.Reset()
	}
	if b, ok := app.Stderr.(*strings.Builder); ok {
		b.Reset()
	}
	code := app.Run(args)
	if code != 0 {
		t.Fatalf("specrune %v 退出码 = %d\nstdout=%s\nstderr=%s", args, code,
			app.Stdout.(*strings.Builder).String(), app.Stderr.(*strings.Builder).String())
	}
	var res specrune.SkillsResult
	raw := app.Stdout.(*strings.Builder).String()
	if err := json.Unmarshal([]byte(raw), &res); err != nil {
		t.Fatalf("skills --json 输出不是合法 JSON: %v\n%s", err, raw)
	}
	return res
}

func TestSkillsInstallGlobalKeepsProjectClean(t *testing.T) {
	app, project := newSkillsApp(t)
	home := isolateSkillsHome(t)

	res := runSkillsJSON(t, app, "skills", "install", "--adapter", "opencode", "--scope", "global", "--json")
	if res.Scope != specrune.SkillsScopeGlobal {
		t.Fatalf("scope = %q，期望 global", res.Scope)
	}
	globalRoot := filepath.Join(home, ".agents", "skills")
	if !samePathForTest(res.SharedRoot, globalRoot) {
		t.Fatalf("sharedRoot = %q，期望 %q", res.SharedRoot, globalRoot)
	}
	for _, s := range assets.Skills() {
		if s.Rel != "SKILL.md" {
			continue
		}
		if _, err := os.Stat(filepath.Join(globalRoot, s.Name, "SKILL.md")); err != nil {
			t.Fatalf("全局共享根缺少技能 %s: %v", s.Name, err)
		}
	}
	if _, err := os.Stat(filepath.Join(globalRoot, specrune.GlobalSkillsManifestName)); err != nil {
		t.Fatalf("全局清单应存在: %v", err)
	}
	if _, err := os.Stat(filepath.Join(project, ".agents")); !os.IsNotExist(err) {
		t.Fatal("global 安装不得在项目里创建 .agents")
	}
}

func TestSkillsInstallProjectKeepsGlobalClean(t *testing.T) {
	app, root := newSkillsApp(t)
	home := isolateSkillsHome(t)
	if _, err := specrune.InitProject(root, specrune.InitParams{Developer: "alice"}); err != nil {
		t.Fatal(err)
	}

	res := runSkillsJSON(t, app, "skills", "install", "--adapter", "opencode", "--scope", "project", "--dir", root, "--json")
	if res.Scope != specrune.SkillsScopeProject {
		t.Fatalf("scope = %q，期望 project", res.Scope)
	}
	projectRoot := filepath.Join(root, ".agents", "skills")
	if !samePathForTest(res.SharedRoot, projectRoot) {
		t.Fatalf("sharedRoot = %q，期望 %q", res.SharedRoot, projectRoot)
	}
	if _, err := os.Stat(filepath.Join(projectRoot, "specrune-next", "SKILL.md")); err != nil {
		t.Fatalf("项目共享根缺少技能: %v", err)
	}
	manifest, ok, err := specrune.LoadSkillsManifest(specrune.ProjectSkillsManifestPath(root))
	if err != nil || !ok {
		t.Fatalf("项目技能清单应存在: ok=%v err=%v", ok, err)
	}
	if manifest.Scope != specrune.SkillsScopeProject {
		t.Fatalf("项目清单 scope = %q", manifest.Scope)
	}
	if _, err := os.Stat(filepath.Join(home, ".agents", "skills")); !os.IsNotExist(err) {
		t.Fatal("project 安装不得写全局共享根")
	}
}

func TestSkillsClaudeExtraModeIsSymlinkOrCopy(t *testing.T) {
	app, root := newSkillsApp(t)
	isolateSkillsHome(t)
	if _, err := specrune.InitProject(root, specrune.InitParams{Developer: "alice"}); err != nil {
		t.Fatal(err)
	}
	res := runSkillsJSON(t, app, "skills", "install", "--adapter", "claude", "--scope", "project", "--dir", root, "--json")
	if len(res.ExtraRoots) != 1 {
		t.Fatalf("claude 应有一个额外落点，实际 %#v", res.ExtraRoots)
	}
	mode := res.ExtraRoots[0].Mode
	if mode != specrune.SkillsModeSymlink && mode != specrune.SkillsModeCopy {
		t.Fatalf("claude 额外落点 mode = %q，期望 symlink 或 copy", mode)
	}
	target := filepath.Join(root, ".claude", "skills", "specrune-next")
	info, err := os.Lstat(target)
	if err != nil {
		t.Fatalf("额外落点应存在: %v", err)
	}
	if mode == specrune.SkillsModeSymlink && info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("清单记 symlink，但 %s 不是链接", target)
	}
	if mode == specrune.SkillsModeCopy && !info.IsDir() {
		t.Fatalf("清单记 copy，但 %s 不是目录", target)
	}
	status := runSkillsJSON(t, app, "skills", "status", "--adapter", "claude", "--scope", "project", "--dir", root, "--json")
	if len(status.ExtraRoots) != 1 || status.ExtraRoots[0].Mode != mode {
		t.Fatalf("status 应报告 mode=%q，实际 %#v", mode, status.ExtraRoots)
	}
}

func TestSkillsInstallForceOverwritesUserModifiedFile(t *testing.T) {
	app, root := newSkillsApp(t)
	isolateSkillsHome(t)
	if _, err := specrune.InitProject(root, specrune.InitParams{Developer: "alice"}); err != nil {
		t.Fatal(err)
	}
	seedProjectSkills(t, root)
	edited := filepath.Join(root, ".agents", "skills", "specrune-next", "SKILL.md")
	if err := os.WriteFile(edited, []byte("user edit"), 0o644); err != nil {
		t.Fatal(err)
	}

	res := runSkillsJSON(t, app, "skills", "install", "--adapter", "opencode", "--scope", "project", "--dir", root, "--json")
	if len(res.Warnings) == 0 {
		t.Fatal("不改动用户文件应产生告警")
	}
	raw, _ := os.ReadFile(edited)
	if string(raw) != "user edit" {
		t.Fatal("不带 --force 的 install 不得覆盖用户改动")
	}

	res = runSkillsJSON(t, app, "skills", "install", "--adapter", "opencode", "--scope", "project", "--dir", root, "--force", "--json")
	if len(res.Updated) == 0 {
		t.Fatal("--force 应覆盖被改动的受管文件")
	}
	raw, _ = os.ReadFile(edited)
	if string(raw) == "user edit" {
		t.Fatal("--force 未覆盖用户改动")
	}
}

func TestAblateDoesNotTouchGlobalSkills(t *testing.T) {
	root, app := initProject(t)
	home := isolateSkillsHome(t)
	t.Setenv("SPECRUNE_ABLATION_STATE_ROOT", t.TempDir())
	if _, err := specrune.InstallSkills(specrune.SkillsOptions{
		Adapter: "opencode", Scope: specrune.SkillsScopeGlobal,
	}); err != nil {
		t.Fatalf("安装全局技能失败: %v", err)
	}
	seedProjectSkills(t, root)

	if err := app.cmdAblate([]string{"--yes", "--repo", root}); err != nil {
		t.Fatalf("ablate 失败: %v", err)
	}
	globalRoot := filepath.Join(home, ".agents", "skills")
	if _, err := os.Stat(filepath.Join(globalRoot, "specrune-next", "SKILL.md")); err != nil {
		t.Fatalf("ablate 不得删除全局技能: %v", err)
	}
	if _, err := os.Stat(filepath.Join(globalRoot, specrune.GlobalSkillsManifestName)); err != nil {
		t.Fatalf("ablate 不得删除全局清单: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, ".specrune")); !os.IsNotExist(err) {
		t.Fatal("ablate 应搬走项目 .specrune/")
	}
}

func TestSkillsRemovePreservesUserModifiedFile(t *testing.T) {
	app, root := newSkillsApp(t)
	isolateSkillsHome(t)
	if _, err := specrune.InitProject(root, specrune.InitParams{Developer: "alice"}); err != nil {
		t.Fatal(err)
	}
	seedProjectSkills(t, root)
	edited := filepath.Join(root, ".agents", "skills", "specrune-review", "SKILL.md")
	if err := os.WriteFile(edited, []byte("user edit"), 0o644); err != nil {
		t.Fatal(err)
	}

	res := runSkillsJSON(t, app, "skills", "remove", "--adapter", "opencode", "--scope", "project", "--dir", root, "--json")
	if _, err := os.Stat(edited); err != nil {
		t.Fatal("用户改过的受管文件默认必须保留")
	}
	if len(res.Warnings) == 0 {
		t.Fatal("保留用户改动必须产生告警")
	}

	res = runSkillsJSON(t, app, "skills", "remove", "--adapter", "opencode", "--scope", "project", "--dir", root, "--force", "--json")
	if _, err := os.Stat(edited); !os.IsNotExist(err) {
		t.Fatal("--force 应删除用户改过的受管文件")
	}
	for _, p := range res.Removed {
		if samePathForTest(p, edited) {
			return
		}
	}
	t.Fatalf("--force 删除后应报告 %s，实际 removed=%v", edited, res.Removed)
}

func TestSkillsStatusReportsModeAndMissing(t *testing.T) {
	app, root := newSkillsApp(t)
	isolateSkillsHome(t)
	if _, err := specrune.InitProject(root, specrune.InitParams{Developer: "alice"}); err != nil {
		t.Fatal(err)
	}
	seedProjectSkills(t, root)
	missing := filepath.Join(root, ".agents", "skills", "specrune-board", "SKILL.md")
	if err := os.Remove(missing); err != nil {
		t.Fatal(err)
	}

	res := runSkillsJSON(t, app, "skills", "status", "--adapter", "opencode", "--scope", "project", "--dir", root, "--json")
	if !res.Managed || res.Files == 0 {
		t.Fatalf("status 应报告受管文件: %#v", res)
	}
	found := false
	for _, p := range res.Missing {
		if samePathForTest(p, missing) {
			found = true
		}
	}
	if !found {
		t.Fatalf("status 应报告缺失文件 %s，实际 %v", missing, res.Missing)
	}
}

func TestSkillsDSHProjectCorrectedToGlobal(t *testing.T) {
	app, root := newSkillsApp(t)
	isolateSkillsHome(t)
	if _, err := specrune.InitProject(root, specrune.InitParams{Developer: "alice"}); err != nil {
		t.Fatal(err)
	}
	skillsDir := t.TempDir()
	res := runSkillsJSON(t, app, "skills", "install", "--adapter", "dsh", "--scope", "project", "--dir", root, "--skills-dir", skillsDir, "--json")
	if res.Scope != specrune.SkillsScopeGlobal {
		t.Fatalf("dsh project 应纠正为 global，实际 %q", res.Scope)
	}
	found := false
	for _, w := range res.Warnings {
		if strings.Contains(w, "dsh 不支持 project") {
			found = true
		}
	}
	if !found {
		t.Fatalf("应提示 scope 已纠正，实际 warnings=%v", res.Warnings)
	}
	if _, err := os.Stat(filepath.Join(skillsDir, "specrune-next")); err != nil {
		t.Fatalf("DSH 额外落点应存在: %v", err)
	}
}

func TestUninstallDoesNotTouchGlobalSkills(t *testing.T) {
	root, app := initProject(t)
	home := isolateSkillsHome(t)
	app.Cwd = root
	if _, err := specrune.InstallSkills(specrune.SkillsOptions{
		Adapter: "opencode", Scope: specrune.SkillsScopeGlobal,
	}); err != nil {
		t.Fatalf("安装全局技能失败: %v", err)
	}
	seedProjectSkills(t, root)

	t.Setenv(envAllowDirtyUninstall, "1")
	if err := app.cmdUninstall([]string{"--yes"}); err != nil {
		t.Fatalf("卸载失败: %v", err)
	}
	globalRoot := filepath.Join(home, ".agents", "skills")
	if _, err := os.Stat(filepath.Join(globalRoot, "specrune-next", "SKILL.md")); err != nil {
		t.Fatalf("uninstall 不得删除全局技能: %v", err)
	}
	if _, err := os.Stat(filepath.Join(globalRoot, specrune.GlobalSkillsManifestName)); err != nil {
		t.Fatalf("uninstall 不得删除全局清单: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, ".specrune")); !os.IsNotExist(err) {
		t.Fatal("项目 .specrune/ 应被删除")
	}
}

func TestUpdateSkipsSkillsWithoutProjectManifest(t *testing.T) {
	root, app := initProject(t)
	isolateSkillsHome(t)
	var out strings.Builder
	app.Stdout = &out
	if err := app.cmdUpdate([]string{"--dry-run"}); err != nil {
		t.Fatalf("update --dry-run 失败: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, ".agents")); !os.IsNotExist(err) {
		t.Fatal("没有项目技能清单时 update 不得创建 .agents")
	}
}

// TestUpdateRefreshesProjectSkillManifest 锁住 update 写出技能后的清单同步。
//
// 只更新 `.template-hashes.json` 而漏掉 `.specrune/.state/skills.json`，下一轮
// update 会把刚写出的内容当成「用户改动」重新进冲突队列，doctor 也会一直报
// 副本漂移，uninstall 还会因为哈希不匹配而把本工具写的技能保留下来。
func TestUpdateRefreshesProjectSkillManifest(t *testing.T) {
	root, app := initProject(t)
	isolateSkillsHome(t)
	seedProjectSkills(t, root)

	rel := ".agents/skills/specrune-next/SKILL.md"
	abs := filepath.Join(root, filepath.FromSlash(rel))
	oldContent := "old managed skill body\n"
	manifest, ok, err := specrune.LoadSkillsManifest(specrune.ProjectSkillsManifestPath(root))
	if err != nil || !ok {
		t.Fatalf("项目技能清单应存在: ok=%v err=%v", ok, err)
	}
	found := false
	for i := range manifest.Files {
		if manifest.Files[i].Path == rel {
			manifest.Files[i].SHA256 = specrune.ComputeHash(oldContent)
			found = true
		}
	}
	if !found {
		t.Fatalf("清单缺少 %s", rel)
	}
	if err := specrune.SaveSkillsManifest(specrune.ProjectSkillsManifestPath(root), manifest); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(abs, []byte(oldContent), 0o644); err != nil {
		t.Fatal(err)
	}

	app.Stdout = &strings.Builder{}
	if err := app.cmdUpdate([]string{"--force"}); err != nil {
		t.Fatalf("update 失败: %v", err)
	}

	manifest, ok, err = specrune.LoadSkillsManifest(specrune.ProjectSkillsManifestPath(root))
	if err != nil || !ok {
		t.Fatalf("update 后技能清单应存在: ok=%v err=%v", ok, err)
	}
	want := ""
	for _, s := range assets.Skills() {
		if s.Name == "specrune-next" && s.Rel == "SKILL.md" {
			want = specrune.ComputeHash(s.Content)
		}
	}
	if want == "" {
		t.Fatal("测试前提失败：找不到 specrune-next 资产")
	}
	for _, f := range manifest.Files {
		if f.Path == rel {
			if f.SHA256 != want {
				t.Fatalf("update 后清单哈希未同步：got %s want %s", f.SHA256, want)
			}
			return
		}
	}
	t.Fatalf("update 后清单缺少 %s", rel)
}

// TestSkillsInstallProjectWarnsWhenGlobalManaged 锁住设计里的模式互斥提示：
// project 安装会新建项目清单，此时 duplicateSkillsWarning 还看不到它，必须
// 直接读全局清单告警。
func TestSkillsInstallProjectWarnsWhenGlobalManaged(t *testing.T) {
	app, root := newSkillsApp(t)
	isolateSkillsHome(t)
	if _, err := specrune.InitProject(root, specrune.InitParams{Developer: "alice"}); err != nil {
		t.Fatal(err)
	}
	if _, err := specrune.InstallSkills(specrune.SkillsOptions{
		Adapter: "opencode", Scope: specrune.SkillsScopeGlobal,
	}); err != nil {
		t.Fatalf("安装全局技能失败: %v", err)
	}

	res := runSkillsJSON(t, app, "skills", "install", "--adapter", "opencode", "--scope", "project", "--dir", root, "--json")
	found := false
	for _, w := range res.Warnings {
		if strings.Contains(w, "全局受管技能已存在") {
			found = true
		}
	}
	if !found {
		t.Fatalf("project 安装应提示全局受管技能已存在，实际 warnings=%v", res.Warnings)
	}
}

// TestSkillsUsageErrorsExitCode2：用法错误的退出码是 2，环境/执行错误是 1。
func TestSkillsUsageErrorsExitCode2(t *testing.T) {
	app, _ := newSkillsApp(t)
	if code := app.Run([]string{"skills"}); code != 2 {
		t.Fatalf("裸 skills 退出码 = %d，期望 2", code)
	}
	if code := app.Run([]string{"skills", "install", "--adapter", "nope"}); code != 2 {
		t.Fatalf("未知 adapter 退出码 = %d，期望 2", code)
	}
	if code := app.Run([]string{"skills", "install", "--adapter", "opencode", "--scope", "bogus"}); code != 2 {
		t.Fatalf("未知 scope 退出码 = %d，期望 2", code)
	}
	if code := app.Run([]string{"skills", "install", "--adapter", "opencode", "--scope", "project"}); code != 1 {
		t.Fatalf("未初始化项目的 project 安装退出码 = %d，期望 1", code)
	}
}

// TestSkillsJSONStableFieldsAreArrays：稳定字段里的数组即使为空也必须是 []，
// 不能是 null——消费方按数组解析时两者类型不同。
func TestSkillsJSONStableFieldsAreArrays(t *testing.T) {
	app, root := newSkillsApp(t)
	isolateSkillsHome(t)
	if _, err := specrune.InitProject(root, specrune.InitParams{Developer: "alice"}); err != nil {
		t.Fatal(err)
	}
	app.Stdout.(*strings.Builder).Reset()
	if code := app.Run([]string{"skills", "install", "--adapter", "opencode", "--scope", "project", "--dir", root, "--json"}); code != 0 {
		t.Fatalf("退出码 = %d，stderr=%s", code, app.Stderr.(*strings.Builder).String())
	}
	var payload map[string]json.RawMessage
	if err := json.Unmarshal([]byte(app.Stdout.(*strings.Builder).String()), &payload); err != nil {
		t.Fatalf("不是合法 JSON: %v", err)
	}
	for _, key := range []string{"adapter", "scope", "sharedRoot"} {
		if _, ok := payload[key]; !ok {
			t.Fatalf("稳定字段 %q 缺失", key)
		}
	}
	for _, key := range []string{"extraRoots", "created", "updated", "skipped", "removed", "moved", "kept", "warnings"} {
		raw, ok := payload[key]
		if !ok {
			t.Fatalf("稳定字段 %q 缺失", key)
		}
		if string(raw) == "null" || len(raw) == 0 || raw[0] != '[' {
			t.Fatalf("稳定字段 %q 必须是数组，实际 %s", key, raw)
		}
	}
}

// TestSkillsMigrateGlobalToProjectJSON 锁 CLI 形状：migrate 没有 --adapter，
// --scope 是目标 scope，JSON 同时给出 moved / kept。
func TestSkillsMigrateGlobalToProjectJSON(t *testing.T) {
	app, root := newSkillsApp(t)
	isolateSkillsHome(t)
	if _, err := specrune.InitProject(root, specrune.InitParams{Developer: "alice"}); err != nil {
		t.Fatal(err)
	}
	runSkillsJSON(t, app, "skills", "install", "--adapter", "opencode", "--scope", "global", "--json")

	res := runSkillsJSON(t, app, "skills", "migrate", "--scope", "project", "--dir", root, "--json")
	if res.Scope != specrune.SkillsScopeProject {
		t.Fatalf("scope = %q，期望 project", res.Scope)
	}
	if res.Adapter != "all" {
		t.Fatalf("migrate 的 adapter 应报告 all，实际 %q", res.Adapter)
	}
	if len(res.Moved) == 0 {
		t.Fatal("migrate 应报告从源删除的路径")
	}
	if _, err := os.Stat(filepath.Join(root, ".agents", "skills", "specrune-next", "SKILL.md")); err != nil {
		t.Fatalf("目标项目共享根缺少技能: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, ".specrune", ".state", "skills.json")); err != nil {
		t.Fatalf("目标项目清单应存在: %v", err)
	}

	// 二次执行幂等：源清单已清空、目标已受管时应成功退出并报告无需迁移。
	again := runSkillsJSON(t, app, "skills", "migrate", "--scope", "project", "--dir", root, "--json")
	if len(again.Moved) != 0 || len(again.Created) != 0 || len(again.Updated) != 0 {
		t.Fatalf("二次迁移不应再写盘或删源，实际 %#v", again)
	}
	if len(again.Warnings) == 0 {
		t.Fatal("二次迁移应说明无需迁移")
	}

	var payload map[string]json.RawMessage
	if err := json.Unmarshal([]byte(app.Stdout.(*strings.Builder).String()), &payload); err != nil {
		t.Fatalf("migrate --json 不是合法 JSON: %v", err)
	}
	for _, key := range []string{"moved", "kept", "extraRoots", "warnings"} {
		raw, ok := payload[key]
		if !ok || len(raw) == 0 || raw[0] != '[' {
			t.Fatalf("migrate 稳定字段 %q 必须是数组，实际 %s", key, raw)
		}
	}
}

func TestSkillsMigrateDryRunPreservesSource(t *testing.T) {
	app, root := newSkillsApp(t)
	home := isolateSkillsHome(t)
	if _, err := specrune.InitProject(root, specrune.InitParams{Developer: "alice"}); err != nil {
		t.Fatal(err)
	}
	runSkillsJSON(t, app, "skills", "install", "--adapter", "opencode", "--scope", "global", "--json")

	res := runSkillsJSON(t, app, "skills", "migrate", "--scope", "project", "--dir", root, "--dry-run", "--json")
	if !res.DryRun || len(res.Moved) == 0 {
		t.Fatalf("dry-run 应报告计划，实际 dryRun=%v moved=%d", res.DryRun, len(res.Moved))
	}
	if _, err := os.Stat(filepath.Join(home, ".agents", "skills", "specrune-next", "SKILL.md")); err != nil {
		t.Fatal("dry-run 不得删除源技能")
	}
	if _, err := os.Stat(filepath.Join(root, ".agents")); !os.IsNotExist(err) {
		t.Fatal("dry-run 不得写目标技能")
	}
}

func TestSkillsMigrateUsageErrors(t *testing.T) {
	app, root := newSkillsApp(t)
	isolateSkillsHome(t)
	if code := app.Run([]string{"skills", "migrate", "--scope", "global", "--adapter", "opencode"}); code != 2 {
		t.Fatalf("migrate 带 --adapter 应为用法错误 2，实际 %d", code)
	}
	if _, err := specrune.InitProject(root, specrune.InitParams{Developer: "alice"}); err != nil {
		t.Fatal(err)
	}
	if code := app.Run([]string{"skills", "migrate", "--scope", "project", "--dir", root}); code != 1 {
		t.Fatalf("没有源清单应为执行错误 1，实际 %d", code)
	}
}

// evalTestPath 解析路径里存在的那一段的符号链接，保留尚不存在的尾段——
// 断言常在文件被删之后才比，EvalSymlinks 对不存在的路径直接报错。
func evalTestPath(p string) string {
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return r
	}
	dir, base := filepath.Split(p)
	if dir == "" {
		return p
	}
	return filepath.Join(evalTestPath(filepath.Clean(dir)), base)
}

func samePathForTest(a, b string) bool {
	aa, aerr := filepath.Abs(a)
	bb, berr := filepath.Abs(b)
	if aerr != nil || berr != nil {
		return a == b
	}
	// 解析符号链接再比：macOS 的 /var 指向 /private/var，生产侧返回的是解析后
	// 的路径，测试拼的是 os.TempDir 的原样路径，不解析就永远对不上。
	aa, bb = evalTestPath(aa), evalTestPath(bb)
	return strings.EqualFold(filepath.Clean(aa), filepath.Clean(bb))
}
