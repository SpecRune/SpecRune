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

// install_modes_e2e_test.go 以隔离 HOME / USERPROFILE / DSH_HOME 的方式跑
// global / project 两种安装模式、scope 切换、卸载与 doctor。插件安装器本身由
// plugins/* 的 node --test 覆盖；这里锁 CLI 侧的布局与生命周期边界。

func uniqueSkillNames() int {
	seen := map[string]bool{}
	for _, s := range assets.Skills() {
		if s.Rel == "SKILL.md" {
			seen[s.Name] = true
		}
	}
	return len(seen)
}

func e2eCountSkills(t *testing.T, root string) int {
	t.Helper()
	entries, err := os.ReadDir(root)
	if err != nil {
		return 0
	}
	n := 0
	for _, e := range entries {
		// Claude 额外落点优先用符号链接；Linux 上 e.IsDir() 对链接返回 false，
		// 必须 Stat 跟随链接后再判断目标是否为目录。
		info, ierr := os.Stat(filepath.Join(root, e.Name()))
		if ierr != nil || !info.IsDir() {
			continue
		}
		if _, serr := os.Stat(filepath.Join(root, e.Name(), "SKILL.md")); serr == nil {
			n++
		}
	}
	return n
}

func e2eApp(t *testing.T) (*App, string, string) {
	t.Helper()
	app, root := newInitApp(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("DSH_HOME", filepath.Join(home, ".dsh"))
	return app, root, home
}

func runE2E(t *testing.T, app *App, args ...string) string {
	t.Helper()
	if b, ok := app.Stdout.(*strings.Builder); ok {
		b.Reset()
	}
	if b, ok := app.Stderr.(*strings.Builder); ok {
		b.Reset()
	}
	if code := app.Run(args); code != 0 {
		t.Fatalf("specrune %v 退出码 = %d\nstdout=%s\nstderr=%s", args, code,
			app.Stdout.(*strings.Builder).String(), app.Stderr.(*strings.Builder).String())
	}
	return app.Stdout.(*strings.Builder).String()
}

func TestInstallModesE2EGlobalKeepsProjectClean(t *testing.T) {
	app, root, home := e2eApp(t)
	runE2E(t, app, "init")
	runE2E(t, app, "skills", "install", "--adapter", "opencode", "--scope", "global", "--json")

	if got := e2eCountSkills(t, filepath.Join(home, ".agents", "skills")); got != uniqueSkillNames() {
		t.Fatalf("全局共享根技能数 = %d，期望 %d", got, uniqueSkillNames())
	}
	for _, dir := range []string{".agents", ".opencode", ".claude", ".pi", ".codex", ".dsh"} {
		if _, err := os.Stat(filepath.Join(root, dir)); !os.IsNotExist(err) {
			t.Fatalf("global 安装后项目里不应有 %s", dir)
		}
	}
	if _, err := os.Stat(filepath.Join(root, ".specrune")); err != nil {
		t.Fatalf("项目 .specrune 应存在: %v", err)
	}
}

func TestInstallModesE2EProjectKeepsEverythingInside(t *testing.T) {
	app, root, home := e2eApp(t)
	runE2E(t, app, "init")
	runE2E(t, app, "skills", "install", "--adapter", "claude", "--scope", "project", "--dir", root, "--json")

	if got := e2eCountSkills(t, filepath.Join(root, ".agents", "skills")); got != uniqueSkillNames() {
		t.Fatalf("项目共享根技能数 = %d，期望 %d", got, uniqueSkillNames())
	}
	if got := e2eCountSkills(t, filepath.Join(root, ".claude", "skills")); got != uniqueSkillNames() {
		t.Fatalf("项目 Claude 额外落点技能数 = %d，期望 %d", got, uniqueSkillNames())
	}
	if _, err := os.Stat(filepath.Join(root, ".specrune", ".state", "skills.json")); err != nil {
		t.Fatalf("项目技能清单应存在: %v", err)
	}
	if _, err := os.Stat(filepath.Join(home, ".agents", "skills")); !os.IsNotExist(err) {
		t.Fatal("project 安装不得写全局共享根")
	}
}

func TestInstallModesE2ESwitchBothDirections(t *testing.T) {
	app, root, home := e2eApp(t)
	runE2E(t, app, "init")
	runE2E(t, app, "skills", "install", "--adapter", "claude", "--scope", "global", "--json")

	runE2E(t, app, "skills", "migrate", "--scope", "project", "--dir", root, "--json")
	if got := e2eCountSkills(t, filepath.Join(root, ".agents", "skills")); got != uniqueSkillNames() {
		t.Fatalf("切到 project 后项目技能数 = %d，期望 %d", got, uniqueSkillNames())
	}
	if got := e2eCountSkills(t, filepath.Join(home, ".agents", "skills")); got != 0 {
		t.Fatalf("切到 project 后全局共享根应清空，仍有 %d", got)
	}
	if _, err := os.Stat(filepath.Join(root, ".specrune")); err != nil {
		t.Fatalf("切换模式不得删除项目 .specrune: %v", err)
	}

	runE2E(t, app, "skills", "migrate", "--scope", "global", "--dir", root, "--json")
	if got := e2eCountSkills(t, filepath.Join(home, ".agents", "skills")); got != uniqueSkillNames() {
		t.Fatalf("切回 global 后全局技能数 = %d，期望 %d", got, uniqueSkillNames())
	}
	if got := e2eCountSkills(t, filepath.Join(root, ".agents", "skills")); got != 0 {
		t.Fatalf("切回 global 后项目共享根应清空，仍有 %d", got)
	}
}

func TestInstallModesE2EUninstallOnlyProjectScope(t *testing.T) {
	app, root, home := e2eApp(t)
	runE2E(t, app, "init")
	runE2E(t, app, "skills", "install", "--adapter", "opencode", "--scope", "global", "--json")
	runE2E(t, app, "skills", "install", "--adapter", "opencode", "--scope", "project", "--dir", root, "--json")

	t.Setenv(envAllowDirtyUninstall, "1")
	runE2E(t, app, "uninstall", "--yes")

	if _, err := os.Stat(filepath.Join(root, ".specrune")); !os.IsNotExist(err) {
		t.Fatal("uninstall 应删除项目 .specrune")
	}
	if got := e2eCountSkills(t, filepath.Join(home, ".agents", "skills")); got != uniqueSkillNames() {
		t.Fatalf("uninstall 不得删除全局技能，剩余 %d", got)
	}
}

func TestInstallModesE2EDoctorReportsScopeAndDisabled(t *testing.T) {
	app, root, _ := e2eApp(t)
	runE2E(t, app, "init")
	runE2E(t, app, "skills", "install", "--adapter", "opencode", "--scope", "project", "--dir", root, "--json")
	runE2E(t, app, "skills", "install", "--adapter", "opencode", "--scope", "global", "--json")

	raw := runE2E(t, app, "doctor", "--json")
	var payload struct {
		Disabled     bool     `json:"disabled"`
		SkillsScopes []string `json:"skillsScopes"`
	}
	if err := json.Unmarshal([]byte(raw), &payload); err != nil {
		t.Fatalf("doctor --json 不是合法 JSON: %v\n%s", err, raw)
	}
	if payload.Disabled {
		t.Fatal("未放 .specrune-disabled 时不应报告禁用")
	}
	if len(payload.SkillsScopes) != 2 ||
		!strings.Contains(strings.Join(payload.SkillsScopes, ","), "global") ||
		!strings.Contains(strings.Join(payload.SkillsScopes, ","), "project") {
		t.Fatalf("doctor 应报告 global 与 project 两个 scope，实际 %v", payload.SkillsScopes)
	}

	if err := os.WriteFile(filepath.Join(root, specrune.FileProjectDisabled), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	raw = runE2E(t, app, "doctor", "--json")
	payload = struct {
		Disabled     bool     `json:"disabled"`
		SkillsScopes []string `json:"skillsScopes"`
	}{}
	if err := json.Unmarshal([]byte(raw), &payload); err != nil {
		t.Fatalf("doctor --json 不是合法 JSON: %v\n%s", err, raw)
	}
	if !payload.Disabled {
		t.Fatal("存在 .specrune-disabled 时 doctor 应报告禁用")
	}
}
