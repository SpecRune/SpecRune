package specrune

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"specrune/internal/specrune/assets"
)

// skillsmigrate_test.go 覆盖 `skills migrate` 的先写后删、清单所有权、用户
// 改动保留与幂等。CLI 形状由 cli 包的 skills_test.go 覆盖。

func skillAssetCount() int {
	seen := map[string]bool{}
	for _, s := range assets.Skills() {
		if s.Rel == "SKILL.md" {
			seen[s.Name] = true
		}
	}
	return len(seen)
}

func countSkillDirs(t *testing.T, root string) int {
	t.Helper()
	entries, err := os.ReadDir(root)
	if err != nil {
		return 0
	}
	count := 0
	for _, e := range entries {
		if e.IsDir() {
			if _, serr := os.Stat(filepath.Join(root, e.Name(), "SKILL.md")); serr == nil {
				count++
			}
		}
	}
	return count
}

func TestMigrateSkillsGlobalToProject(t *testing.T) {
	home := skillsTestHome(t)
	root := skillsTestProject(t)
	if _, err := InstallSkills(SkillsOptions{Adapter: "opencode", Scope: SkillsScopeGlobal}); err != nil {
		t.Fatal(err)
	}
	if _, err := InstallSkills(SkillsOptions{Adapter: "pi", Scope: SkillsScopeGlobal}); err != nil {
		t.Fatal(err)
	}

	res, err := MigrateSkills(SkillsOptions{Scope: SkillsScopeProject, Dir: root})
	if err != nil {
		t.Fatal(err)
	}
	if res.Scope != SkillsScopeProject {
		t.Fatalf("scope = %q，期望 project", res.Scope)
	}
	if len(res.Moved) == 0 {
		t.Fatal("migrate 应报告从源删除的文件")
	}
	if got := countSkillDirs(t, filepath.Join(root, ".agents", "skills")); got != skillAssetCount() {
		t.Fatalf("项目共享根技能数 = %d，期望 %d", got, skillAssetCount())
	}
	for _, root := range []string{
		filepath.Join(home, ".config", "opencode", "skills"),
		filepath.Join(home, ".pi", "agent", "skills"),
	} {
		if _, err := os.Stat(filepath.Join(root, GlobalSkillsManifestName)); !os.IsNotExist(err) {
			t.Fatalf("迁移完成后全局清单应删除: %s", root)
		}
		if got := countSkillDirs(t, root); got != 0 {
			t.Fatalf("全局原生根应清空: %s 仍有 %d 个技能", root, got)
		}
	}
}

func TestMigrateSkillsProjectToGlobal(t *testing.T) {
	home := skillsTestHome(t)
	root := skillsTestProject(t)
	if _, err := InstallSkills(SkillsOptions{Adapter: "opencode", Scope: SkillsScopeProject, Dir: root}); err != nil {
		t.Fatal(err)
	}

	res, err := MigrateSkills(SkillsOptions{Scope: SkillsScopeGlobal, Dir: root})
	if err != nil {
		t.Fatal(err)
	}
	if res.Scope != SkillsScopeGlobal {
		t.Fatalf("scope = %q，期望 global", res.Scope)
	}
	if got := countSkillDirs(t, filepath.Join(home, ".config", "opencode", "skills")); got != skillAssetCount() {
		t.Fatalf("全局共享根技能数 = %d，期望 %d", got, skillAssetCount())
	}
	if _, err := os.Stat(ProjectSkillsManifestPath(root)); !os.IsNotExist(err) {
		t.Fatal("迁移完成后项目清单应删除")
	}
	if got := countSkillDirs(t, filepath.Join(root, ".agents", "skills")); got != 0 {
		t.Fatalf("项目共享根应清空，仍有 %d 个技能", got)
	}
}

func TestMigrateSkillsDryRunWritesNothing(t *testing.T) {
	home := skillsTestHome(t)
	root := skillsTestProject(t)
	if _, err := InstallSkills(SkillsOptions{Adapter: "opencode", Scope: SkillsScopeGlobal}); err != nil {
		t.Fatal(err)
	}

	res, err := MigrateSkills(SkillsOptions{Scope: SkillsScopeProject, Dir: root, DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	if !res.DryRun || len(res.Moved) == 0 {
		t.Fatalf("dry-run 应报告计划搬移，实际 dryRun=%v moved=%d", res.DryRun, len(res.Moved))
	}
	if _, err := os.Stat(filepath.Join(root, ".agents")); !os.IsNotExist(err) {
		t.Fatal("dry-run 不得创建项目 .agents")
	}
	if _, err := os.Stat(ProjectSkillsManifestPath(root)); !os.IsNotExist(err) {
		t.Fatal("dry-run 不得写项目清单")
	}
	if got := countSkillDirs(t, filepath.Join(home, ".config", "opencode", "skills")); got != skillAssetCount() {
		t.Fatalf("dry-run 不得删除源技能，实际剩余 %d", got)
	}
}

func TestMigrateSkillsKeepsUserModifiedSourceFile(t *testing.T) {
	skillsTestHome(t)
	root := skillsTestProject(t)
	if _, err := InstallSkills(SkillsOptions{Adapter: "opencode", Scope: SkillsScopeProject, Dir: root}); err != nil {
		t.Fatal(err)
	}
	edited := filepath.Join(root, ".agents", "skills", "specrune-review", "SKILL.md")
	if err := os.WriteFile(edited, []byte("user edit"), 0o644); err != nil {
		t.Fatal(err)
	}

	res, err := MigrateSkills(SkillsOptions{Scope: SkillsScopeGlobal, Dir: root})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(edited); err != nil {
		t.Fatal("用户改过的源文件默认必须保留")
	}
	foundKept := false
	for _, p := range res.Kept {
		if sameSkillsPath(p, edited) {
			foundKept = true
		}
	}
	if !foundKept {
		t.Fatalf("结果应把 %s 列进 kept，实际 %v", edited, res.Kept)
	}
	if len(res.Warnings) == 0 {
		t.Fatal("保留用户改动必须告警")
	}

	again, err := MigrateSkills(SkillsOptions{Scope: SkillsScopeGlobal, Dir: root})
	if err != nil {
		t.Fatal(err)
	}
	if len(again.Moved) != 0 {
		t.Fatalf("二次迁移不应再删源文件，实际 moved=%v", again.Moved)
	}
	if _, err := os.Stat(edited); err != nil {
		t.Fatal("二次迁移仍应保留用户改动")
	}

	if _, err := MigrateSkills(SkillsOptions{Scope: SkillsScopeGlobal, Dir: root, Force: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(edited); !os.IsNotExist(err) {
		t.Fatal("--force 应删除用户改过的源文件")
	}
}

// TestMigrateSkillsSecondRunIsNoop：同方向二次执行必须幂等成功，不能因为
// 源清单已被第一次迁移清空而报错——否则脚本重试与「确认是否已迁移」都会被
// 当成失败。
func TestMigrateSkillsSecondRunIsNoop(t *testing.T) {
	skillsTestHome(t)
	root := skillsTestProject(t)
	if _, err := InstallSkills(SkillsOptions{Adapter: "opencode", Scope: SkillsScopeGlobal}); err != nil {
		t.Fatal(err)
	}
	if _, err := MigrateSkills(SkillsOptions{Scope: SkillsScopeProject, Dir: root}); err != nil {
		t.Fatal(err)
	}

	again, err := MigrateSkills(SkillsOptions{Scope: SkillsScopeProject, Dir: root})
	if err != nil {
		t.Fatalf("二次迁移应幂等成功，实际 %v", err)
	}
	if len(again.Moved) != 0 || len(again.Created) != 0 || len(again.Updated) != 0 {
		t.Fatalf("二次迁移不应再写盘或删源，实际 %#v", again)
	}
	if len(again.Warnings) == 0 {
		t.Fatal("二次迁移应说明无源可迁、目标已受管")
	}
	if got := countSkillDirs(t, filepath.Join(root, ".agents", "skills")); got != skillAssetCount() {
		t.Fatalf("二次迁移后项目技能数 = %d，期望 %d", got, skillAssetCount())
	}

	if _, err := MigrateSkills(SkillsOptions{Scope: SkillsScopeGlobal, Dir: root}); err != nil {
		t.Fatal(err)
	}
	if _, err := MigrateSkills(SkillsOptions{Scope: SkillsScopeGlobal, Dir: root}); err != nil {
		t.Fatalf("反向迁移的二次执行应幂等成功，实际 %v", err)
	}
}

func TestMigrateSkillsRequiresSourceManifest(t *testing.T) {
	skillsTestHome(t)
	root := skillsTestProject(t)
	_, err := MigrateSkills(SkillsOptions{Scope: SkillsScopeProject, Dir: root})
	if err == nil || !strings.Contains(err.Error(), "没有可迁移的受管技能") {
		t.Fatalf("无源清单应明确报错，实际 %v", err)
	}
	if _, serr := os.Stat(filepath.Join(root, ".agents")); !os.IsNotExist(serr) {
		t.Fatal("失败的迁移不得写目标")
	}
}

func TestMigrateSkillsDSHGlobalToProject(t *testing.T) {
	home := skillsTestHome(t)
	root := skillsTestProject(t)
	t.Setenv("DSH_HOME", filepath.Join(home, "dsh"))
	if _, err := InstallSkills(SkillsOptions{Adapter: "dsh", Scope: SkillsScopeGlobal}); err != nil {
		t.Fatal(err)
	}
	if _, err := MigrateSkills(SkillsOptions{Scope: SkillsScopeProject, Dir: root}); err != nil {
		t.Fatalf("DSH 应可迁移到 project: %v", err)
	}
	if got := countSkillDirs(t, filepath.Join(root, ".agents", "skills")); got != skillAssetCount() {
		t.Fatalf("项目技能数 = %d，期望 %d", got, skillAssetCount())
	}
	if _, serr := os.Stat(filepath.Join(home, "dsh", "skills", GlobalSkillsManifestName)); !os.IsNotExist(serr) {
		t.Fatal("迁移完成后 DSH 原生全局清单应删除")
	}
}
