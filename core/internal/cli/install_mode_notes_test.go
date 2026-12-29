package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"specrune/internal/specrune"
)

// install_mode_notes_test.go 锁 init / update 的「两处都有受管技能」提示：
// 只提示迁移入口，不自动搬移任何文件。

func installBothScopes(t *testing.T, root string) {
	t.Helper()
	if _, err := specrune.InstallSkills(specrune.SkillsOptions{
		Adapter: "opencode", Scope: specrune.SkillsScopeGlobal,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := specrune.InstallSkills(specrune.SkillsOptions{
		Adapter: "opencode", Scope: specrune.SkillsScopeProject, Dir: root, AllowScopeOverlap: true,
	}); err != nil {
		t.Fatal(err)
	}
}

func TestInitWarnsWhenBothScopesManaged(t *testing.T) {
	app, root := newInitApp(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	if code := app.Run([]string{"init"}); code != 0 {
		t.Fatalf("首次 init 退出码 = %d", code)
	}
	installBothScopes(t, root)

	app.Stderr.(*strings.Builder).Reset()
	if code := app.Run([]string{"init"}); code != 0 {
		t.Fatalf("重跑 init 退出码 = %d\nstderr=%s", code, app.Stderr.(*strings.Builder).String())
	}
	errOut := app.Stderr.(*strings.Builder).String()
	for _, want := range []string{"两处都有受管技能", "skills migrate", "不会自动搬移"} {
		if !strings.Contains(errOut, want) {
			t.Fatalf("init 提示应含 %q，实际 stderr:\n%s", want, errOut)
		}
	}
	if _, err := os.Stat(filepath.Join(root, ".agents", "skills", "specrune-next", "SKILL.md")); err != nil {
		t.Fatal("init 不得自动迁移或删除项目技能")
	}
}

func TestUpdateWarnsWhenBothScopesManaged(t *testing.T) {
	root, app := initProject(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	installBothScopes(t, root)

	app.Cwd = root
	var errOut strings.Builder
	app.Stderr = &errOut
	if err := app.cmdUpdate([]string{"--dry-run"}); err != nil {
		t.Fatalf("update --dry-run 失败: %v", err)
	}
	for _, want := range []string{"两处都有受管技能", "skills migrate", "不会自动搬移"} {
		if !strings.Contains(errOut.String(), want) {
			t.Fatalf("update 提示应含 %q，实际 stderr:\n%s", want, errOut.String())
		}
	}
	if _, err := os.Stat(filepath.Join(root, ".agents", "skills", "specrune-next", "SKILL.md")); err != nil {
		t.Fatal("update 不得自动迁移或删除项目技能")
	}
}
