package doctor

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"specrune/internal/install"
	"specrune/internal/install/assets"
)

func TestRetroSkillIdentityAndDescription(t *testing.T) {
	var retro assets.SkillFile
	for _, s := range assets.Skills() {
		if s.Name == "specrune-break-loop" {
			t.Fatal("旧技能目录 specrune-break-loop 仍在嵌入资产里")
		}
		if s.Name == "specrune-retro" && s.Rel == "SKILL.md" {
			retro = s
		}
	}
	if retro.Name == "" {
		t.Fatal("嵌入资产缺 specrune-retro/SKILL.md")
	}
	if install.LiveSkillNames()["specrune-break-loop"] || !install.LiveSkillNames()["specrune-retro"] {
		t.Fatalf("当前技能集合未切到新名: %#v", install.LiveSkillNames())
	}

	fm := parseSkillFrontmatter(retro.Content)
	if fm.name != "specrune-retro" {
		t.Errorf("frontmatter name = %q, want specrune-retro", fm.name)
	}
	desc := strings.ToLower(fm.description)
	if desc == "" {
		t.Fatal("description 为空")
	}
	if strings.Contains(desc, "post-mortem") {
		t.Errorf("description 仍使用 post-mortem: %q", fm.description)
	}
	for _, want := range []string{"stubborn", "recurring", "why earlier fixes failed", "prevent it from happening again"} {
		if !strings.Contains(desc, want) {
			t.Errorf("description 缺触发语义 %q: %q", want, fm.description)
		}
	}
	body := stripFrontmatter(retro.Content)
	firstHeading := ""
	for line := range strings.SplitSeq(body, "\n") {
		if strings.HasPrefix(line, "# ") {
			firstHeading = strings.TrimSpace(line)
			break
		}
	}
	if firstHeading != "# specrune-retro" {
		t.Errorf("一级标题 = %q, want # specrune-retro", firstHeading)
	}
	for _, section := range []string{
		"## 1. Root cause category",
		"## 2. Why earlier fixes failed",
		"## 3. Prevention mechanisms",
		"## 4. Systematic expansion",
		"## 5. Knowledge capture",
	} {
		if !strings.Contains(body, section) {
			t.Errorf("复盘方法步骤缺失: %q", section)
		}
	}
	if got := install.ComputeHash(retroMethodBody(retro.Content)); got != retroMethodBodySHA256 {
		t.Errorf("复盘方法步骤正文被改写：正文哈希 %s，基线 %s（只允许改 frontmatter 与一级标题）", got, retroMethodBodySHA256)
	}
	if strings.Contains(retro.Content, "specrune-break-loop") {
		t.Error("新技能正文仍引用旧名")
	}

	root := repoRootT(t)
	copied, err := os.ReadFile(filepath.Join(root, ".agents", "skills", "specrune-retro", "SKILL.md"))
	if err != nil {
		t.Fatalf("读 .agents 安装副本失败: %v", err)
	}
	if string(copied) != retro.Content {
		t.Error(".agents/skills/specrune-retro/SKILL.md 与嵌入源不一致")
	}
	if _, err := os.Stat(filepath.Join(root, ".agents", "skills", "specrune-break-loop")); !os.IsNotExist(err) {
		t.Error(".agents/skills 下旧名副本目录仍存在")
	}
}

const retroMethodBodySHA256 = "c015be756376aa767410a6fe45ca52e72cde361b2be71bb2f7947fa0268d78d5"

func retroMethodBody(content string) string {
	body := stripFrontmatter(content)
	lines := strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n")
	for i, line := range lines {
		if strings.TrimSpace(line) == "" {
			continue
		}
		if strings.HasPrefix(line, "# ") {
			lines = lines[i+1:]
		}
		break
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

func TestActiveSkillSurfacesUseRetroName(t *testing.T) {
	root := repoRootT(t)
	docs := classDocs(t, root, []string{
		"README.md",
		"core/internal/install/assets/skills",
		".agents/skills",
		"plugins/dsh/skills",
		".specrune/spec",
		".specrune/workflow.md",
		"core/internal/workflow/workflowtemplates.go",
	})
	checked := 0
	for _, doc := range docs {
		checked++
		if strings.Contains(doc.Content, "specrune-break-loop") {
			t.Errorf("%s 仍把旧名 specrune-break-loop 当作现行技能引用", doc.Rel)
		}
	}
	if checked == 0 {
		t.Fatal("没有扫描到任何现行文本，守护已空转")
	}

	for _, rel := range []string{
		"README.md",
		"core/internal/install/assets/skills/specrune-review/SKILL.md",
		".agents/skills/specrune-review/SKILL.md",
		"plugins/dsh/skills/specrune-goal/SKILL.md",
		"core/internal/workflow/workflowtemplates.go",
		".specrune/workflow.md",
		".specrune/spec/task-workflow.md",
		".specrune/spec/phase2-review.md",
	} {
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("读取 %s 失败: %v", rel, err)
		}
		if !strings.Contains(string(raw), "specrune-retro") {
			t.Errorf("%s 未同步到新名 specrune-retro", rel)
		}
	}
}

func TestRetroRenameMigrationsCoverBothRoots(t *testing.T) {
	want := []struct{ from, to string }{
		{".agents/skills/specrune-break-loop", ".agents/skills/specrune-retro"},
		{".pi/skills/specrune-break-loop", ".pi/skills/specrune-retro"},
	}
	items := map[string]install.MigrationItem{}
	for _, m := range install.AllMigrations() {
		if m.Type == install.MigrationRenameDir {
			items[m.From] = m
		}
	}
	for _, w := range want {
		item, ok := items[w.from]
		if !ok {
			t.Errorf("缺 rename-dir 迁移 %s → %s", w.from, w.to)
			continue
		}
		if item.To != w.to {
			t.Errorf("%s 的迁移目标 = %q, want %q", w.from, item.To, w.to)
		}
		if item.Version != "0.21.0" {
			t.Errorf("%s 的迁移版本 = %q, want 0.21.0", w.from, item.Version)
		}
		dir := t.TempDir()
		oldFile := w.from + "/SKILL.md"
		writeFile(t, filepath.Join(dir, filepath.FromSlash(oldFile)), "legacy")
		hashes := install.TemplateHashes{oldFile: install.ComputeHash("legacy")}
		classified := install.ClassifyMigrations([]install.MigrationItem{item}, dir, hashes, map[string]string{})
		if len(classified.Auto) != 1 {
			t.Fatalf("%s 的旧目录应自动迁移，分类结果 %#v", w.from, classified)
		}
		if _, err := install.ExecuteMigrations(classified, dir, map[string]string{}, nil); err != nil {
			t.Fatal(err)
		}
		newFile := w.to + "/SKILL.md"
		if got := readFile(t, filepath.Join(dir, filepath.FromSlash(newFile))); got != "legacy" {
			t.Errorf("迁移后 %s 内容 = %q, want legacy", newFile, got)
		}
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(w.from))); !os.IsNotExist(err) {
			t.Errorf("迁移后旧目录 %s 不得残留", w.from)
		}
	}
}

func writeLegacyRetroInstall(t *testing.T, skillsDir string) (oldSkill, oldRef, removedSkill, userSkill, modifiedBody string) {
	t.Helper()
	oldContent := "legacy break-loop skill\n"
	oldBaseline := "original notes\n"
	modifiedBody = "user edited notes\n"
	removedContent := "legacy retired skill\n"

	oldSkill = filepath.Join(skillsDir, "specrune-break-loop", "SKILL.md")
	oldRef = filepath.Join(skillsDir, "specrune-break-loop", "references", "notes.md")
	removedSkill = filepath.Join(skillsDir, "specrune-old-removed", "SKILL.md")
	userSkill = filepath.Join(skillsDir, "my-own-skill", "SKILL.md")
	writeFile(t, oldSkill, oldContent)
	writeFile(t, oldRef, modifiedBody)
	writeFile(t, removedSkill, removedContent)
	writeFile(t, userSkill, "user owned\n")

	manifest := &install.SkillsManifest{
		Version:  install.SkillsManifestVersion,
		Scope:    install.SkillsScopeGlobal,
		Adapters: []string{"dsh"},
		Files: []install.SkillsManifestFile{
			{Path: "specrune-break-loop/SKILL.md", SHA256: install.ComputeHash(oldContent)},
			{Path: "specrune-break-loop/references/notes.md", SHA256: install.ComputeHash(oldBaseline)},
			{Path: "specrune-old-removed/SKILL.md", SHA256: install.ComputeHash(removedContent)},
		},
	}
	if err := install.SaveSkillsManifest(filepath.Join(skillsDir, install.GlobalSkillsManifestName), manifest); err != nil {
		t.Fatal(err)
	}
	return oldSkill, oldRef, removedSkill, userSkill, modifiedBody
}

func TestInstallSkillsPrunesStaleManagedFiles(t *testing.T) {
	home := skillsTestHome(t)
	skillsDir := filepath.Join(home, "custom-dsh-skills")
	oldSkill, oldRef, removedSkill, userSkill, modifiedBody := writeLegacyRetroInstall(t, skillsDir)
	manifestPath := filepath.Join(skillsDir, install.GlobalSkillsManifestName)

	res, err := install.InstallSkills(install.SkillsOptions{Adapter: "dsh", Scope: install.SkillsScopeGlobal, SkillsDir: skillsDir})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(oldSkill); !os.IsNotExist(err) {
		t.Errorf("未改动的旧名受管文件应被清理: %v", err)
	}
	if _, err := os.Stat(filepath.Dir(removedSkill)); !os.IsNotExist(err) {
		t.Errorf("旧技能清空后的目录应被移除: %v", err)
	}
	if got := readFile(t, oldRef); got != modifiedBody {
		t.Errorf("用户改过的旧名文件应保留原内容，实际 %q", got)
	}
	if got := readFile(t, userSkill); got != "user owned\n" {
		t.Errorf("清单外的用户技能不应被改动，实际 %q", got)
	}
	newSkill := filepath.Join(skillsDir, "specrune-retro", "SKILL.md")
	if got := readFile(t, newSkill); got != assetContent(t, "specrune-retro", "SKILL.md") {
		t.Error("新名技能未正确安装")
	}
	if !slices.Contains(res.Removed, oldSkill) || !slices.Contains(res.Removed, removedSkill) {
		t.Errorf("removed 应报告被清理的旧文件，实际 %v", res.Removed)
	}
	if !slices.Contains(res.Kept, oldRef) {
		t.Errorf("kept 应报告用户改过的旧文件，实际 %v", res.Kept)
	}
	warnings := strings.Join(res.Warnings, "\n")
	if !strings.Contains(warnings, "specrune-break-loop/references/notes.md") || !strings.Contains(warnings, "保留") || !strings.Contains(warnings, "--force") {
		t.Errorf("用户改过的旧文件应写入 warnings，实际 %v", res.Warnings)
	}

	manifest, ok, err := install.LoadSkillsManifest(manifestPath)
	if err != nil || !ok {
		t.Fatalf("技能清单应存在: ok=%v err=%v", ok, err)
	}
	paths := map[string]string{}
	for _, f := range manifest.Files {
		paths[f.Path] = f.SHA256
	}
	if paths["specrune-retro/SKILL.md"] != install.ComputeHash(assetContent(t, "specrune-retro", "SKILL.md")) {
		t.Error("清单未登记新名技能")
	}
	if _, ok := paths["specrune-break-loop/SKILL.md"]; ok {
		t.Error("清单仍登记已清理的旧名文件")
	}
	if _, ok := paths["specrune-old-removed/SKILL.md"]; ok {
		t.Error("清单仍登记已清理的旧技能文件")
	}
	if _, ok := paths["specrune-break-loop/references/notes.md"]; !ok {
		t.Error("用户改过的旧文件应继续留在受管清单里等待处理")
	}
}

func TestInstallSkillsDryRunReportsStaleCleanupWithoutDeleting(t *testing.T) {
	home := skillsTestHome(t)
	skillsDir := filepath.Join(home, "custom-dsh-skills")
	oldSkill, oldRef, removedSkill, userSkill, _ := writeLegacyRetroInstall(t, skillsDir)
	manifestPath := filepath.Join(skillsDir, install.GlobalSkillsManifestName)
	beforeManifest := readTestFile(t, manifestPath)

	res, err := install.InstallSkills(install.SkillsOptions{Adapter: "dsh", Scope: install.SkillsScopeGlobal, SkillsDir: skillsDir, DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, kept := range []string{oldSkill, oldRef, removedSkill, userSkill} {
		if _, err := os.Stat(kept); err != nil {
			t.Errorf("dry-run 不得删除 %s: %v", kept, err)
		}
	}
	if _, err := os.Stat(filepath.Join(skillsDir, "specrune-retro", "SKILL.md")); !os.IsNotExist(err) {
		t.Errorf("dry-run 不得写入新技能: %v", err)
	}
	if got := readTestFile(t, manifestPath); got != beforeManifest {
		t.Error("dry-run 不得改写技能清单")
	}
	if !slices.Contains(res.Removed, oldSkill) || !slices.Contains(res.Removed, removedSkill) {
		t.Errorf("dry-run removed 应列出计划清理的旧文件，实际 %v", res.Removed)
	}
	if !slices.Contains(res.Kept, oldRef) {
		t.Errorf("dry-run kept 应报告用户改过的旧文件，实际 %v", res.Kept)
	}
	if warnings := strings.Join(res.Warnings, "\n"); !strings.Contains(warnings, "specrune-break-loop/references/notes.md") {
		t.Errorf("dry-run 也应告警用户改过的旧文件，实际 %v", res.Warnings)
	}
}

func TestInstallSkillsForcePrunesModifiedStaleManagedFiles(t *testing.T) {
	home := skillsTestHome(t)
	skillsDir := filepath.Join(home, "custom-dsh-skills")
	oldSkill, oldRef, removedSkill, userSkill, _ := writeLegacyRetroInstall(t, skillsDir)
	manifestPath := filepath.Join(skillsDir, install.GlobalSkillsManifestName)

	res, err := install.InstallSkills(install.SkillsOptions{Adapter: "dsh", Scope: install.SkillsScopeGlobal, SkillsDir: skillsDir, Force: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, gone := range []string{oldSkill, oldRef, removedSkill} {
		if _, err := os.Stat(gone); !os.IsNotExist(err) {
			t.Errorf("--force 应删除用户改过的旧受管文件 %s: %v", gone, err)
		}
		if !slices.Contains(res.Removed, gone) {
			t.Errorf("--force 删除的 %s 应记入 Removed，实际 %v", gone, res.Removed)
		}
	}
	if _, err := os.Stat(filepath.Dir(oldSkill)); !os.IsNotExist(err) {
		t.Errorf("--force 删除后应清理空的旧技能目录: %v", err)
	}
	if slices.Contains(res.Kept, oldRef) {
		t.Errorf("--force 删除的文件不应记入 Kept，实际 %v", res.Kept)
	}
	if got := readFile(t, userSkill); got != "user owned\n" {
		t.Errorf("清单外用户技能不受 --force 影响，实际 %q", got)
	}
	if got := readFile(t, filepath.Join(skillsDir, "specrune-retro", "SKILL.md")); got != assetContent(t, "specrune-retro", "SKILL.md") {
		t.Error("--force 下新名技能应正常安装")
	}

	manifest, ok, err := install.LoadSkillsManifest(manifestPath)
	if err != nil || !ok {
		t.Fatalf("技能清单应存在: ok=%v err=%v", ok, err)
	}
	for _, f := range manifest.Files {
		if strings.HasPrefix(f.Path, "specrune-break-loop/") || f.Path == "specrune-old-removed/SKILL.md" {
			t.Errorf("--force 删除后清单仍登记旧文件 %s", f.Path)
		}
	}
}

func TestInstallSkillsDryRunWithForcePlansWithoutDeleting(t *testing.T) {
	home := skillsTestHome(t)
	skillsDir := filepath.Join(home, "custom-dsh-skills")
	oldSkill, oldRef, removedSkill, userSkill, _ := writeLegacyRetroInstall(t, skillsDir)
	manifestPath := filepath.Join(skillsDir, install.GlobalSkillsManifestName)
	beforeManifest := readTestFile(t, manifestPath)

	res, err := install.InstallSkills(install.SkillsOptions{Adapter: "dsh", Scope: install.SkillsScopeGlobal, SkillsDir: skillsDir, Force: true, DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, kept := range []string{oldSkill, oldRef, removedSkill, userSkill} {
		if _, err := os.Stat(kept); err != nil {
			t.Errorf("dry-run --force 不得删除 %s: %v", kept, err)
		}
	}
	if _, err := os.Stat(filepath.Join(skillsDir, "specrune-retro", "SKILL.md")); !os.IsNotExist(err) {
		t.Errorf("dry-run --force 不得写入新技能: %v", err)
	}
	if got := readTestFile(t, manifestPath); got != beforeManifest {
		t.Error("dry-run --force 不得改写技能清单")
	}
	for _, planned := range []string{oldSkill, oldRef, removedSkill} {
		if !slices.Contains(res.Removed, planned) {
			t.Errorf("dry-run --force removed 应报告计划删除的 %s，实际 %v", planned, res.Removed)
		}
	}
	if slices.Contains(res.Kept, oldRef) {
		t.Errorf("dry-run --force 计划删除的文件不应记入 Kept，实际 %v", res.Kept)
	}
}
