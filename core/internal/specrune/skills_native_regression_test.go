package specrune

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func writeLegacySkillManifest(t *testing.T, root string, adapters []string, extras []SkillsExtra) string {
	t.Helper()
	content := assetContent(t, "specrune-next", "SKILL.md")
	file := filepath.Join(root, "specrune-next", "SKILL.md")
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	manifest := &SkillsManifest{
		Version:  SkillsManifestVersion,
		Scope:    SkillsScopeGlobal,
		Adapters: adapters,
		Files:    []SkillsManifestFile{{Path: "specrune-next/SKILL.md", SHA256: ComputeHash(content)}},
		Extras:   extras,
	}
	manifestPath := filepath.Join(root, GlobalSkillsManifestName)
	if err := SaveSkillsManifest(manifestPath, manifest); err != nil {
		t.Fatal(err)
	}
	return manifestPath
}

func TestProjectInstallRefusesLegacyGlobalOwner(t *testing.T) {
	home := skillsTestHome(t)
	writeLegacySkillManifest(t, filepath.Join(home, ".agents", "skills"), []string{"pi"}, nil)
	project := skillsTestProject(t)
	_, err := InstallSkills(SkillsOptions{Adapter: "pi", Scope: SkillsScopeProject, Dir: project})
	if err == nil || !strings.Contains(err.Error(), "只启用一种 scope") {
		t.Fatalf("旧全局清单仍拥有 pi 时应拒绝 project，实际 %v", err)
	}
	if !strings.Contains(err.Error(), "skills migrate --scope project") || strings.Contains(err.Error(), "skills remove") {
		t.Fatalf("旧全局布局应提示可执行的 migrate 路径，实际 %v", err)
	}
	if _, err := MigrateSkills(SkillsOptions{Scope: SkillsScopeProject, Dir: project}); err != nil {
		t.Fatalf("提示的 migrate 应能解除冲突: %v", err)
	}
}

func TestProjectInstallRefusesDshCustomGlobal(t *testing.T) {
	skillsTestHome(t)
	custom := filepath.Join(t.TempDir(), "custom-dsh")
	writeLegacySkillManifest(t, custom, []string{"dsh"}, nil)
	project := skillsTestProject(t)
	_, err := InstallSkills(SkillsOptions{Adapter: "dsh", Scope: SkillsScopeProject, Dir: project, SkillsDir: custom})
	if err == nil || !strings.Contains(err.Error(), "只启用一种 scope") {
		t.Fatalf("DSH 自定义全局根仍拥有技能时应拒绝 project，实际 %v", err)
	}
	if !strings.Contains(err.Error(), "--skills-dir") {
		t.Fatalf("DSH 自定义目录冲突提示应带 --skills-dir，实际 %v", err)
	}
	if _, err := RemoveSkills(SkillsOptions{Adapter: "dsh", Scope: SkillsScopeGlobal, Dir: project, SkillsDir: custom}); err != nil {
		t.Fatalf("提示的 remove 应能解除冲突: %v", err)
	}
	if _, err := InstallSkills(SkillsOptions{Adapter: "dsh", Scope: SkillsScopeProject, Dir: project, SkillsDir: custom}); err != nil {
		t.Fatalf("移除自定义全局技能后 project 应可安装: %v", err)
	}
}

func TestProjectInstallWarnsPrivateProjectSkill(t *testing.T) {
	skillsTestHome(t)
	project := skillsTestProject(t)
	privateSkill := filepath.Join(project, ".pi", "skills", "specrune-next", "SKILL.md")
	if err := os.MkdirAll(filepath.Dir(privateSkill), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(privateSkill, []byte("private"), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := InstallSkills(SkillsOptions{Adapter: "pi", Scope: SkillsScopeProject, Dir: project})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, warning := range res.Warnings {
		if strings.Contains(warning, "宿主私有项目技能") {
			found = true
		}
	}
	if !found {
		t.Fatalf("应告警同名宿主私有项目技能，实际 %v", res.Warnings)
	}
}

func TestLegacyDshExtraCleanedWhenUsingCustomSkillsDir(t *testing.T) {
	home := skillsTestHome(t)
	legacyRoot := filepath.Join(home, ".agents", "skills")
	oldExtra := filepath.Join(home, "old-dsh", "skills")
	content := assetContent(t, "specrune-next", "SKILL.md")
	extraFile := filepath.Join(oldExtra, "specrune-next", "SKILL.md")
	if err := os.MkdirAll(filepath.Dir(extraFile), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(extraFile, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	writeLegacySkillManifest(t, legacyRoot, []string{"dsh"}, []SkillsExtra{{
		Adapter: "dsh", Root: oldExtra, Mode: SkillsModeCopy,
		Files: []SkillsManifestFile{{Path: "specrune-next/SKILL.md", SHA256: ComputeHash(content)}},
	}})
	newRoot := filepath.Join(home, "new-dsh", "skills")
	if _, err := InstallSkills(SkillsOptions{Adapter: "dsh", Scope: SkillsScopeGlobal, SkillsDir: newRoot}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(extraFile); !os.IsNotExist(err) {
		t.Fatalf("旧 DSH 额外副本应被清理，实际 %v", err)
	}
	if _, err := os.Stat(filepath.Join(legacyRoot, GlobalSkillsManifestName)); !os.IsNotExist(err) {
		t.Fatalf("旧全局清单应删除，实际 %v", err)
	}
	if _, err := os.Stat(filepath.Join(newRoot, "specrune-next", "SKILL.md")); err != nil {
		t.Fatalf("新原生目录应写入技能: %v", err)
	}
}

func TestMigrateGlobalToProjectLegacyOwner(t *testing.T) {
	home := skillsTestHome(t)
	legacyRoot := filepath.Join(home, ".agents", "skills")
	writeLegacySkillManifest(t, legacyRoot, []string{"pi"}, nil)
	project := skillsTestProject(t)
	if _, err := MigrateSkills(SkillsOptions{Scope: SkillsScopeProject, Dir: project}); err != nil {
		t.Fatal(err)
	}
	manifest, ok, err := LoadSkillsManifest(ProjectSkillsManifestPath(project))
	if err != nil || !ok {
		t.Fatalf("项目清单应存在: ok=%v err=%v", ok, err)
	}
	if len(manifest.Adapters) != 1 || manifest.Adapters[0] != "pi" {
		t.Fatalf("项目清单应迁移 pi，实际 %#v", manifest.Adapters)
	}
	if _, err := os.Stat(filepath.Join(legacyRoot, GlobalSkillsManifestName)); !os.IsNotExist(err) {
		t.Fatalf("旧全局清单应删除，实际 %v", err)
	}
}

func TestMigrateGlobalToProjectDshCustomDir(t *testing.T) {
	skillsTestHome(t)
	custom := filepath.Join(t.TempDir(), "custom-dsh")
	project := skillsTestProject(t)
	if _, err := InstallSkills(SkillsOptions{Adapter: "dsh", Scope: SkillsScopeGlobal, SkillsDir: custom}); err != nil {
		t.Fatal(err)
	}
	if _, err := MigrateSkills(SkillsOptions{Scope: SkillsScopeProject, Dir: project, SkillsDir: custom}); err != nil {
		t.Fatal(err)
	}
	manifest, ok, err := LoadSkillsManifest(ProjectSkillsManifestPath(project))
	if err != nil || !ok {
		t.Fatalf("项目清单应存在: ok=%v err=%v", ok, err)
	}
	if len(manifest.Adapters) != 1 || manifest.Adapters[0] != "dsh" {
		t.Fatalf("项目清单应迁入 dsh，实际 %#v", manifest.Adapters)
	}
	if _, err := os.Stat(filepath.Join(custom, GlobalSkillsManifestName)); !os.IsNotExist(err) {
		t.Fatalf("迁移完成后自定义全局清单应删除，实际 %v", err)
	}
	if _, err := os.Stat(filepath.Join(custom, "specrune-next", "SKILL.md")); !os.IsNotExist(err) {
		t.Fatalf("迁移完成后自定义全局技能应删除，实际 %v", err)
	}
	if _, err := os.Stat(filepath.Join(project, SharedSkillDir, "specrune-next", "SKILL.md")); err != nil {
		t.Fatalf("项目应写入 dsh 技能: %v", err)
	}
}

func makeDirLink(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err == nil {
		return
	}
	if runtime.GOOS == "windows" {
		out, err := exec.Command("cmd", "/c", "mklink", "/J", link, target).CombinedOutput()
		if err == nil {
			return
		}
		t.Skipf("无法创建目录链接: %v %s", err, out)
	}
	t.Skip("当前环境无法创建目录链接")
}

func TestLegacyDshExtraLinkIsRemovedWithoutTouchingTarget(t *testing.T) {
	home := skillsTestHome(t)
	legacyRoot := filepath.Join(home, ".agents", "skills")
	writeLegacySkillManifest(t, legacyRoot, []string{"dsh"}, []SkillsExtra{{
		Adapter: "dsh", Root: filepath.Join(home, "old-dsh", "skills"),
	}})
	link := filepath.Join(home, "old-dsh", "skills")
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		t.Fatal(err)
	}
	makeDirLink(t, legacyRoot, link)
	newRoot := filepath.Join(home, "new-dsh", "skills")
	if _, err := InstallSkills(SkillsOptions{Adapter: "dsh", Scope: SkillsScopeGlobal, SkillsDir: newRoot}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(link); !os.IsNotExist(err) {
		t.Fatalf("旧 DSH 额外链接应被移除，实际 %v", err)
	}
	if _, err := os.Stat(filepath.Join(newRoot, "specrune-next", "SKILL.md")); err != nil {
		t.Fatalf("新原生目录应写入技能: %v", err)
	}
	if _, err := os.Stat(filepath.Join(legacyRoot, GlobalSkillsManifestName)); !os.IsNotExist(err) {
		t.Fatalf("旧全局清单应删除，实际 %v", err)
	}
}

func TestLegacyMigrationDryRunAndUserModifiedPreserved(t *testing.T) {
	home := skillsTestHome(t)
	legacyRoot := filepath.Join(home, ".agents", "skills")
	oldExtra := filepath.Join(home, "old-dsh", "skills")
	content := assetContent(t, "specrune-next", "SKILL.md")
	extraFile := filepath.Join(oldExtra, "specrune-next", "SKILL.md")
	if err := os.MkdirAll(filepath.Dir(extraFile), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(extraFile, []byte("user extra edit"), 0o644); err != nil {
		t.Fatal(err)
	}
	writeLegacySkillManifest(t, legacyRoot, []string{"dsh"}, []SkillsExtra{{
		Adapter: "dsh", Root: oldExtra, Mode: SkillsModeCopy,
		Files: []SkillsManifestFile{{Path: "specrune-next/SKILL.md", SHA256: ComputeHash(content)}},
	}})
	legacyFile := filepath.Join(legacyRoot, "specrune-next", "SKILL.md")
	if err := os.WriteFile(legacyFile, []byte("user global edit"), 0o644); err != nil {
		t.Fatal(err)
	}
	newRoot := filepath.Join(home, "new-dsh", "skills")
	_, err := InstallSkills(SkillsOptions{Adapter: "dsh", Scope: SkillsScopeGlobal, SkillsDir: newRoot, DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(newRoot); !os.IsNotExist(err) {
		t.Fatalf("dry-run 不得写新原生目录，实际 %v", err)
	}
	if _, err := os.Stat(extraFile); err != nil {
		t.Fatalf("dry-run 不得删除旧额外文件: %v", err)
	}
	res, err := InstallSkills(SkillsOptions{Adapter: "dsh", Scope: SkillsScopeGlobal, SkillsDir: newRoot})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(extraFile); err != nil {
		t.Fatalf("用户改过的旧额外文件应保留: %v", err)
	}
	raw, err := os.ReadFile(legacyFile)
	if err != nil || string(raw) != "user global edit" {
		t.Fatalf("用户改过的旧全局文件应保留，实际 %q err=%v", raw, err)
	}
	found := false
	for _, warning := range res.Warnings {
		if strings.Contains(warning, "内容已被改动") || strings.Contains(warning, "保留") {
			found = true
		}
	}
	if !found {
		t.Fatalf("应告警保留用户改动，实际 %v", res.Warnings)
	}
	manifest, ok, err := LoadSkillsManifest(filepath.Join(legacyRoot, GlobalSkillsManifestName))
	if err != nil || !ok || len(manifest.Adapters) == 0 {
		t.Fatalf("保留旧文件时旧清单应保留 adapter 以便重试: ok=%v err=%v manifest=%#v", ok, err, manifest)
	}
}
