package doctor

import (
	"os"
	"path/filepath"
	"testing"

	"specrune/internal/disk"
	"specrune/internal/install"
	"specrune/internal/install/assets"
)

func writeSurfaceFile(t *testing.T, root, rel, content string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestBuildPromptSurfaceCounts(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("DSH_HOME", filepath.Join(home, ".dsh"))
	t.Setenv(disk.EnvDeveloper, "")
	root := t.TempDir()

	// 重复块名只算第一次出现；字节数按去首尾空白后的正文计。
	writeSurfaceFile(t, root, ".specrune/workflow.md", `# Workflow

[workflow-state:planning]
alpha
[/workflow-state:planning]

[workflow-state:completed]
beta beta
[/workflow-state:completed]

[workflow-state:planning]
ignored second copy
[/workflow-state:planning]
`)
	writeSurfaceFile(t, root, ".specrune/spec/layer/a.md", "abc")
	writeSurfaceFile(t, root, ".specrune/spec/layer/b.md", "hello")
	writeSurfaceFile(t, root, ".specrune/spec/layer/ignored.txt", "not markdown")

	writeSurfaceFile(t, root, ".agents/skills/alpha/SKILL.md", "12345")
	writeSurfaceFile(t, root, ".agents/skills/alpha/references/ref.md", "ignored")
	writeSurfaceFile(t, root, ".agents/skills/beta/SKILL.md", "123")
	if err := install.SaveSkillsManifest(install.ProjectSkillsManifestPath(root), &install.SkillsManifest{
		Scope: install.SkillsScopeProject,
		Files: []install.SkillsManifestFile{
			{Path: ".agents/skills/alpha/SKILL.md"},
			{Path: ".agents/skills/alpha/references/ref.md"},
			{Path: ".agents/skills/beta/SKILL.md"},
			{Path: ".agents/skills/ghost/SKILL.md"},
		},
	}); err != nil {
		t.Fatal(err)
	}

	globalRoot := filepath.Join(home, ".agents", "skills")
	writeSurfaceFile(t, globalRoot, "gamma/SKILL.md", "1234567")
	if err := install.SaveSkillsManifest(filepath.Join(globalRoot, install.GlobalSkillsManifestName), &install.SkillsManifest{
		Scope: install.SkillsScopeGlobal,
		Files: []install.SkillsManifestFile{{Path: "gamma/SKILL.md"}},
	}); err != nil {
		t.Fatal(err)
	}

	got := BuildPromptSurface(root)
	if got.Breadcrumbs.States != 2 || got.Breadcrumbs.Bytes != 14 {
		t.Errorf("breadcrumbs = %+v, want states=2 bytes=14", got.Breadcrumbs)
	}
	if got.Breadcrumbs.MaxState != "completed" || got.Breadcrumbs.MaxBytes != 9 {
		t.Errorf("breadcrumbs max = %+v, want completed/9", got.Breadcrumbs)
	}
	// 项目两个 + 全局一个；ghost 缺失不计。alpha/references 不是 SKILL.md 不计。
	if got.Skills.Skills != 3 || got.Skills.Bytes != 15 {
		t.Errorf("skills = %+v, want skills=3 bytes=15", got.Skills)
	}
	if got.Spec.Files != 2 || got.Spec.Bytes != 8 {
		t.Errorf("spec = %+v, want files=2 bytes=8", got.Spec)
	}
}

func TestSkillMainDocsBudget(t *testing.T) {
	total := 0
	count := 0
	for _, s := range assets.Skills() {
		if s.Rel != "SKILL.md" {
			continue
		}
		count++
		total += len(s.Content)
	}
	if count != 11 {
		t.Fatalf("技能主文档数 = %d，want 11", count)
	}
	if total > 54000 {
		t.Fatalf("技能主文档合计 %d 字节，超过 54000 预算（按需加载也进上下文）", total)
	}
}

func TestBreadcrumbSurfaceBudget(t *testing.T) {
	got := BuildPromptSurface(repoRootT(t))
	if got.Breadcrumbs.States != 10 {
		t.Fatalf("安装副本应含 10 个面包屑状态，实际 %d", got.Breadcrumbs.States)
	}
	if got.Breadcrumbs.Bytes > 3700 {
		t.Fatalf("面包屑正文合计 %d 字节，超过 3700 预算（逐轮注入，每轮都付成本）", got.Breadcrumbs.Bytes)
	}
}

func TestBuildPromptSurfaceDegradesToZero(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("DSH_HOME", filepath.Join(home, ".dsh"))
	t.Setenv(disk.EnvDeveloper, "")

	got := BuildPromptSurface(t.TempDir())
	if *got != (PromptSurface{}) {
		t.Fatalf("空项目应返回零值提示面，实际 %+v", *got)
	}
}

func TestDoctorAttachesPromptSurface(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("DSH_HOME", filepath.Join(home, ".dsh"))
	root := newDoctorRepo(t)
	writeSurfaceFile(t, root, ".specrune/workflow.md", `[workflow-state:no_task]
short
[/workflow-state:no_task]
`)
	writeSurfaceFile(t, root, ".specrune/spec/a.md", "1234")

	res, err := Doctor(root, false)
	if err != nil {
		t.Fatal(err)
	}
	if res.PromptSurface == nil {
		t.Fatal("Doctor 未附加 PromptSurface")
	}
	if res.PromptSurface.Breadcrumbs.States != 1 || res.PromptSurface.Breadcrumbs.Bytes != 5 ||
		res.PromptSurface.Spec.Files != 1 || res.PromptSurface.Spec.Bytes != 4 {
		t.Fatalf("PromptSurface 计数不对: %+v", *res.PromptSurface)
	}

	disabled := t.TempDir()
	res, err = Doctor(disabled, false)
	if err != nil {
		t.Fatal(err)
	}
	if res.PromptSurface != nil {
		t.Fatalf("禁用项目不应计算提示面，实际 %+v", *res.PromptSurface)
	}
}
