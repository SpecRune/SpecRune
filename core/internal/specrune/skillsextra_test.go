package specrune

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"specrune/internal/specrune/assets"
)

// skillsextra_test.go 覆盖复制形态额外落点的逐文件刷新
// （req:skills-commands#skills-command-contract）：清单逐文件基线、旧清单的一次性证据引导、
// 用户改动保留、中断续跑、dry-run 不写盘，以及 doctor 对「落后」与「被改」的区分。

var errNoSymlinkPrivilege = errors.New("no symlink privilege")

// forceCopyFallback 注入「创建不了目录链接」，让额外落点走复制回退。
func forceCopyFallback(t *testing.T) {
	t.Helper()
	old := skillSymlink
	t.Cleanup(func() { skillSymlink = old })
	skillSymlink = func(oldname, newname string) error { return errNoSymlinkPrivilege }
}

// copyDir 是额外落点根（DSH global 落点，测试里显式指到家目录下的 .dsh/skills）。
func copyDir(root string) string {
	return filepath.Join(root, ".dsh", "skills")
}

// extraOpts 是安装带额外落点的宿主（dsh global）的标准选项；root 是家目录。
func extraOpts(root string) SkillsOptions {
	return SkillsOptions{Adapter: "dsh", Scope: SkillsScopeGlobal, SkillsDir: copyDir(root)}
}

func dryOpts(root string) SkillsOptions {
	opts := extraOpts(root)
	opts.DryRun = true
	return opts
}

func forceOpts(root string) SkillsOptions {
	opts := extraOpts(root)
	opts.Force = true
	return opts
}

func extraManifestPath(root string) string {
	return filepath.Join(root, ".agents", "skills", GlobalSkillsManifestName)
}

// installLegacyProjectExtra 构造一份带额外落点的 project scope 安装（旧形态）：
// opencode 正常写共享根与清单，再手工把共享文件复制到额外落点并登记进项目清单。
func installLegacyProjectExtra(t *testing.T, root string) {
	t.Helper()
	forceCopyFallback(t)
	if err := os.MkdirAll(filepath.Join(root, ".specrune"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := InstallSkills(SkillsOptions{Adapter: "opencode", Scope: SkillsScopeProject, Dir: root}); err != nil {
		t.Fatal(err)
	}
	manifestPath := ProjectSkillsManifestPath(root)
	manifest, ok, err := LoadSkillsManifest(manifestPath)
	if err != nil || !ok {
		t.Fatalf("项目技能清单应存在: ok=%v err=%v", ok, err)
	}
	sharedRoot := filepath.Join(root, filepath.FromSlash(SharedSkillDir))
	extraRoot := copyDir(root)
	var files []SkillsManifestFile
	werr := filepath.WalkDir(sharedRoot, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || d.Name() == GlobalSkillsManifestName {
			return err
		}
		raw, rerr := os.ReadFile(path)
		if rerr != nil {
			return rerr
		}
		rel, rerr := filepath.Rel(sharedRoot, path)
		if rerr != nil {
			return rerr
		}
		rel = filepath.ToSlash(rel)
		dest := filepath.Join(extraRoot, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(dest, raw, 0o644); err != nil {
			return err
		}
		files = append(files, SkillsManifestFile{Path: rel, SHA256: ComputeHash(string(raw))})
		return nil
	})
	if werr != nil {
		t.Fatal(werr)
	}
	slices.SortFunc(files, func(a, b SkillsManifestFile) int { return strings.Compare(a.Path, b.Path) })
	manifest.Extras = []SkillsExtra{{Adapter: "dsh", Root: extraRoot, Mode: SkillsModeCopy, Files: files}}
	if !slices.Contains(manifest.Adapters, "dsh") {
		manifest.Adapters = append(manifest.Adapters, "dsh")
	}
	if err := SaveSkillsManifest(manifestPath, manifest); err != nil {
		t.Fatal(err)
	}
}

func projectExtra(t *testing.T, root string) SkillsExtra {
	t.Helper()
	manifest, ok, err := LoadSkillsManifest(ProjectSkillsManifestPath(root))
	if err != nil || !ok {
		t.Fatalf("项目技能清单应存在: ok=%v err=%v", ok, err)
	}
	for _, extra := range manifest.Extras {
		if extra.Adapter == "dsh" {
			return extra
		}
	}
	t.Fatalf("项目技能清单应记录额外落点，实际 %#v", manifest.Extras)
	return SkillsExtra{}
}

func ageSharedAndCopyProject(t *testing.T, root, rel, oldContent string) {
	t.Helper()
	for _, abs := range []string{sharedAbs(root, rel), copyAbs(root, rel)} {
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(abs, []byte(oldContent), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	oldHash := ComputeHash(oldContent)
	manifestPath := ProjectSkillsManifestPath(root)
	manifest, ok, err := LoadSkillsManifest(manifestPath)
	if err != nil || !ok {
		t.Fatalf("项目技能清单应存在: ok=%v err=%v", ok, err)
	}
	for i := range manifest.Files {
		if manifest.Files[i].Path == SharedSkillDir+"/"+rel {
			manifest.Files[i].SHA256 = oldHash
		}
	}
	for i := range manifest.Extras {
		for j := range manifest.Extras[i].Files {
			if manifest.Extras[i].Files[j].Path == rel {
				manifest.Extras[i].Files[j].SHA256 = oldHash
			}
		}
	}
	if err := SaveSkillsManifest(manifestPath, manifest); err != nil {
		t.Fatal(err)
	}
}

func dropProjectExtraBaseline(t *testing.T, root string) {
	t.Helper()
	manifestPath := ProjectSkillsManifestPath(root)
	manifest, ok, err := LoadSkillsManifest(manifestPath)
	if err != nil || !ok {
		t.Fatalf("项目技能清单应存在: ok=%v err=%v", ok, err)
	}
	for i := range manifest.Extras {
		manifest.Extras[i].Files = nil
	}
	if err := SaveSkillsManifest(manifestPath, manifest); err != nil {
		t.Fatal(err)
	}
}

func setProjectExtraMode(t *testing.T, root, mode string) {
	t.Helper()
	manifestPath := ProjectSkillsManifestPath(root)
	manifest, ok, err := LoadSkillsManifest(manifestPath)
	if err != nil || !ok {
		t.Fatalf("项目技能清单应存在: ok=%v err=%v", ok, err)
	}
	for i := range manifest.Extras {
		if manifest.Extras[i].Adapter == "dsh" {
			manifest.Extras[i].Mode = mode
		}
	}
	if err := SaveSkillsManifest(manifestPath, manifest); err != nil {
		t.Fatal(err)
	}
}

func assetContent(t *testing.T, skill, rel string) string {
	t.Helper()
	for _, s := range assets.Skills() {
		if s.Name == skill && s.Rel == rel {
			return s.Content
		}
	}
	t.Fatalf("测试前提失败：资产里没有 %s/%s", skill, rel)
	return ""
}

func readTestFile(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读取 %s 失败: %v", path, err)
	}
	return string(raw)
}

func extraSkillExtra(t *testing.T, root string) SkillsExtra {
	t.Helper()
	manifest, ok, err := LoadSkillsManifest(extraManifestPath(root))
	if err != nil || !ok {
		t.Fatalf("技能清单应存在: ok=%v err=%v", ok, err)
	}
	for _, extra := range manifest.Extras {
		if extra.Adapter == "dsh" {
			return extra
		}
	}
	t.Fatalf("技能清单应记录 dsh 额外落点，实际 %#v", manifest.Extras)
	return SkillsExtra{}
}

func extraBaselineHash(extra SkillsExtra, rel string) string {
	for _, f := range extra.Files {
		if f.Path == rel {
			return f.SHA256
		}
	}
	return ""
}

func installExtraCopy(t *testing.T, root string) {
	t.Helper()
	forceCopyFallback(t)
	if _, err := InstallSkills(extraOpts(root)); err != nil {
		t.Fatal(err)
	}
	if extra := extraSkillExtra(t, root); extra.Mode != SkillsModeCopy {
		t.Fatalf("测试前提失败：额外落点应是复制回退，实际 %q", extra.Mode)
	}
}

func copyAbs(root, rel string) string {
	return filepath.Join(copyDir(root), filepath.FromSlash(rel))
}

func sharedAbs(root, rel string) string {
	return filepath.Join(root, filepath.FromSlash(SharedSkillDir), filepath.FromSlash(rel))
}

// ageSharedAndCopy 把共享根与副本里的同一个文件一起写成旧内容，并把两处
// 清单哈希改成旧内容的哈希——即「本工具上次写的就是这份旧内容，之后 CLI
// 升级、模板变了」的升级前状态。
func ageSharedAndCopy(t *testing.T, root, rel, oldContent string) {
	t.Helper()
	for _, abs := range []string{sharedAbs(root, rel), copyAbs(root, rel)} {
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(abs, []byte(oldContent), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	oldHash := ComputeHash(oldContent)
	manifestPath := extraManifestPath(root)
	manifest, ok, err := LoadSkillsManifest(manifestPath)
	if err != nil || !ok {
		t.Fatalf("技能清单应存在: ok=%v err=%v", ok, err)
	}
	for i := range manifest.Files {
		if manifest.Files[i].Path == rel {
			manifest.Files[i].SHA256 = oldHash
		}
	}
	for i := range manifest.Extras {
		for j := range manifest.Extras[i].Files {
			if manifest.Extras[i].Files[j].Path == rel {
				manifest.Extras[i].Files[j].SHA256 = oldHash
			}
		}
	}
	if err := SaveSkillsManifest(manifestPath, manifest); err != nil {
		t.Fatal(err)
	}
}

func dropExtraBaseline(t *testing.T, root string) {
	t.Helper()
	manifestPath := extraManifestPath(root)
	manifest, ok, err := LoadSkillsManifest(manifestPath)
	if err != nil || !ok {
		t.Fatalf("技能清单应存在: ok=%v err=%v", ok, err)
	}
	for i := range manifest.Extras {
		manifest.Extras[i].Files = nil
	}
	if err := SaveSkillsManifest(manifestPath, manifest); err != nil {
		t.Fatal(err)
	}
}

// TestSkillsManifestExtraFilesRoundTrip：额外落点的逐文件基线是清单的新可选
// 字段，不升 version；读写一轮不能把它弄丢，旧清单（没有该字段）照常可读。
func TestSkillsManifestExtraFilesRoundTrip(t *testing.T) {
	root := t.TempDir()
	manifestPath := extraManifestPath(root)
	baseline := []SkillsManifestFile{
		{Path: "specrune-next/SKILL.md", SHA256: ComputeHash("a")},
		{Path: "specrune-next/references/x.md", SHA256: ComputeHash("b")},
	}
	manifest := &SkillsManifest{
		Version:  SkillsManifestVersion,
		Scope:    SkillsScopeGlobal,
		Adapters: []string{"dsh"},
		Files:    []SkillsManifestFile{{Path: "specrune-next/SKILL.md", SHA256: ComputeHash("a")}},
		Extras:   []SkillsExtra{{Adapter: "dsh", Root: copyDir(root), Mode: SkillsModeCopy, Files: baseline}},
	}
	if err := SaveSkillsManifest(manifestPath, manifest); err != nil {
		t.Fatal(err)
	}
	loaded, ok, err := LoadSkillsManifest(manifestPath)
	if err != nil || !ok {
		t.Fatalf("清单应可读: ok=%v err=%v", ok, err)
	}
	if loaded.Version != SkillsManifestVersion {
		t.Fatalf("新字段不得抬升清单 version：实际 %d", loaded.Version)
	}
	if len(loaded.Extras) != 1 || !slices.Equal(loaded.Extras[0].Files, baseline) {
		t.Fatalf("额外落点的逐文件基线在读写后丢失：实际 %#v", loaded.Extras)
	}
	// 再存一轮：normalize 与序列化都不能把它弄丢。
	if err := SaveSkillsManifest(manifestPath, loaded); err != nil {
		t.Fatal(err)
	}
	reloaded, _, err := LoadSkillsManifest(manifestPath)
	if err != nil || !slices.Equal(reloaded.Extras[0].Files, baseline) {
		t.Fatalf("逐文件基线在第二轮读写后丢失：实际 %#v", reloaded.Extras)
	}

	legacy := `{"version":1,"scope":"global","adapters":["dsh"],"files":[],"extras":[{"adapter":"dsh","root":` +
		mustJSONQuote(copyDir(root)) + `,"mode":"copy"}]}`
	if err := os.WriteFile(manifestPath, []byte(legacy), 0o644); err != nil {
		t.Fatal(err)
	}
	loaded, ok, err = LoadSkillsManifest(manifestPath)
	if err != nil || !ok {
		t.Fatalf("没有 files 的旧清单应照常可读: ok=%v err=%v", ok, err)
	}
	if len(loaded.Extras) != 1 || len(loaded.Extras[0].Files) != 0 {
		t.Fatalf("旧清单的额外落点不应凭空出现基线：实际 %#v", loaded.Extras)
	}
	if err := SaveSkillsManifest(manifestPath, loaded); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(manifestPath)
	if strings.Count(string(raw), `"files"`) != 1 {
		t.Fatalf("没有基线的落点不该写出空的 files 键：实际 %s", raw)
	}
}

func mustJSONQuote(s string) string {
	raw, err := json.Marshal(s)
	if err != nil {
		return `""`
	}
	return string(raw)
}

// TestInstallSkillsRefreshesUnmodifiedCopyOnUpgrade：共享根升级后，副本里没被
// 改过的文件刷新到与共享根一致，基线跟着更新；共享根新增的文件补进副本。
// TestInstallSkillsKeepsUserModifiedCopyFile：用户改过的副本文件保留并在告警
// 里点名，同一技能里其它没改的文件照常刷新。
// TestInstallSkillsKeepsUserAddedAndDeletedCopyFiles：用户新增的文件不动，用户
// 删掉的文件不复活。
func firstReferenceRel(t *testing.T, skill string) string {
	t.Helper()
	for _, s := range assets.Skills() {
		if s.Name == skill && s.Rel != "SKILL.md" {
			return s.Rel
		}
	}
	t.Fatalf("测试前提失败：%s 没有 SKILL.md 之外的文件", skill)
	return ""
}

// upgradeSharedOnly 只把共享根里的文件升级成新内容并同步主清单哈希——即
// update 写完共享根、额外落点副本还没轮到的那一刻。
func upgradeSharedOnly(t *testing.T, root, rel, newContent string) {
	t.Helper()
	abs := sharedAbs(root, rel)
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(abs, []byte(newContent), 0o644); err != nil {
		t.Fatal(err)
	}
	manifestPath := skillManifestPathForTest(t, root)
	manifest, ok, err := LoadSkillsManifest(manifestPath)
	if err != nil || !ok {
		t.Fatalf("技能清单应存在: ok=%v err=%v", ok, err)
	}
	for i := range manifest.Files {
		if manifest.Files[i].Path == SharedSkillDir+"/"+rel || manifest.Files[i].Path == rel {
			manifest.Files[i].SHA256 = ComputeHash(newContent)
		}
	}
	if err := SaveSkillsManifest(manifestPath, manifest); err != nil {
		t.Fatal(err)
	}
}

// containsSamePath 按本工具的路径比较规则（Windows 大小写不敏感）判断成员。
func containsSamePath(list []string, abs string) bool {
	return slices.ContainsFunc(list, func(p string) bool { return sameSkillsPath(p, abs) })
}

// TestInstallSkillsBootstrapsLegacyManifestBaseline：v0.13.0 形态的清单没有逐
// 文件基线。副本等于「覆盖之前的共享根内容」时，用它作一次性证据完成刷新
// 并写入基线；副本连旧共享根都对不上时没有证据，保留并提示 --force。
// TestInstallSkillExtraKeepsCopyWithoutEvidence：没有基线、也拿不到覆盖前的
// 共享根内容时，副本整体保留并提示 --force，绝不凭「内容不一样」就覆盖。
func TestInstallSkillExtraKeepsCopyWithoutEvidence(t *testing.T) {
	shared := filepath.Join(t.TempDir(), "shared", "specrune-next")
	if err := os.MkdirAll(shared, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(shared, "SKILL.md"), []byte("shared now\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(t.TempDir(), "extra-host", "specrune-next")
	if err := os.MkdirAll(target, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(target, "SKILL.md"), []byte("copy as installed\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	got, err := InstallSkillExtra(shared, target, nil, nil, nil, false, false)
	if err != nil {
		t.Fatal(err)
	}
	if got.Action != "skipped" || len(got.Refreshed) != 0 {
		t.Fatalf("没有证据时不应刷新，实际 %#v", got)
	}
	if content := readTestFile(t, filepath.Join(target, "SKILL.md")); content != "copy as installed\n" {
		t.Fatalf("没有证据时副本内容不得被覆盖，实际 %q", content)
	}
	joined := strings.Join(slices.Concat(got.Warnings, got.FileWarnings), "\n")
	if !strings.Contains(joined, "skills install --force") {
		t.Fatalf("没有证据时应提示 skills install --force，实际 %v", joined)
	}
}

// TestInstallSkillsCopyRefreshResumesAfterInterruption：刷新逐文件原子写；
// 写到一半失败后重跑必须收敛到同一结果。
// TestInstallSkillsCopyRefreshTreatsCRLFAsUnmodified：git 把副本换成 CRLF 后
// 内容哈希仍等于基线，判定逻辑内容未改，照常刷新。
// TestInstallSkillsDryRunReportsCopyRefreshWithoutWriting：dry-run 只列计划，
// 副本与清单一个字节都不动。
// TestInspectSkillInstallSeparatesBehindFromModified：同样是「副本与共享根不一
// 致」，文件仍等于基线只是落后时要给出刷新出路，被改过才叫漂移；doctor 的
// 告警沿用这个区分。
func writeSkillFile(t *testing.T, abs, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(abs, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func skillManifestPathForTest(t *testing.T, root string) string {
	t.Helper()
	if _, ok, err := LoadSkillsManifest(extraManifestPath(root)); err == nil && ok {
		return extraManifestPath(root)
	}
	return ProjectSkillsManifestPath(root)
}

func loadProjectManifest(t *testing.T, root string) *SkillsManifest {
	t.Helper()
	manifest, ok, err := LoadSkillsManifest(skillManifestPathForTest(t, root))
	if err != nil || !ok {
		t.Fatalf("技能清单应存在: ok=%v err=%v", ok, err)
	}
	return manifest
}

func setSkillFileHash(files []SkillsManifestFile, path, hash string) []SkillsManifestFile {
	for i := range files {
		if files[i].Path == path {
			files[i].SHA256 = hash
			return files
		}
	}
	return append(files, SkillsManifestFile{Path: path, SHA256: hash})
}

// TestRefreshSkillCopyKeepsFileUpstreamStoppedDistributing：判定表第 6 行——
// 副本有、基线有、共享根已不再包含的文件不删，保留并告警，基线原样带回。
func TestRefreshSkillCopyKeepsFileUpstreamStoppedDistributing(t *testing.T) {
	shared := filepath.Join(t.TempDir(), "shared", "specrune-next")
	target := filepath.Join(t.TempDir(), "extra-host", "specrune-next")
	writeSkillFile(t, filepath.Join(shared, "SKILL.md"), "current\n")
	writeSkillFile(t, filepath.Join(target, "SKILL.md"), "current\n")
	writeSkillFile(t, filepath.Join(target, "references", "retired.md"), "retired upstream\n")
	baseline := []SkillsManifestFile{
		{Path: "SKILL.md", SHA256: ComputeHash("current\n")},
		{Path: "references/retired.md", SHA256: ComputeHash("retired upstream\n")},
	}

	got, err := InstallSkillExtra(shared, target, baseline, nil, nil, false, false)
	if err != nil {
		t.Fatal(err)
	}
	if got.Action != "skipped" || len(got.Refreshed) != 0 {
		t.Fatalf("上游停分发不该有任何写入，实际 %#v", got)
	}
	if content := readTestFile(t, filepath.Join(target, "references", "retired.md")); content != "retired upstream\n" {
		t.Fatalf("上游停分发的文件不得被删，实际 %q", content)
	}
	joined := strings.Join(got.FileWarnings, "\n")
	if !strings.Contains(joined, "references/retired.md") || !strings.Contains(joined, "在共享根里已不存在") {
		t.Fatalf("上游停分发的文件应告警点名，实际 %v", got.FileWarnings)
	}
	if !slices.Contains(got.Files, baseline[1]) {
		t.Fatalf("上游停分发的文件应保留原基线，实际 %#v", got.Files)
	}
}

// TestRefreshSkillCopyKeepsBaselineWhenSymlinkGuardHits：副本里某文件的上级
// 目录被换成符号链接时不穿过它写入，基线也保持原值——文件没写成就不能记成
// 「已对齐」，否则下次会被当成用户改动，不 --force 永不收敛。
func TestRefreshSkillCopyKeepsBaselineWhenSymlinkGuardHits(t *testing.T) {
	base := t.TempDir()
	shared := filepath.Join(base, "shared", "specrune-next")
	elsewhere := filepath.Join(base, "elsewhere")
	target := filepath.Join(base, "extra-host", "specrune-next")
	writeSkillFile(t, filepath.Join(shared, "SKILL.md"), "new body\n")
	writeSkillFile(t, filepath.Join(shared, "references", "x.md"), "new ref\n")
	writeSkillFile(t, filepath.Join(target, "SKILL.md"), "old body\n")
	writeSkillFile(t, filepath.Join(elsewhere, "x.md"), "old ref\n")
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(elsewhere, filepath.Join(target, "references")); err != nil {
		t.Skipf("本机不允许创建符号链接，跳过守卫用例: %v", err)
	}
	baseline := []SkillsManifestFile{
		{Path: "SKILL.md", SHA256: ComputeHash("old body\n")},
		{Path: "references/x.md", SHA256: ComputeHash("old ref\n")},
	}

	got, err := InstallSkillExtra(shared, target, baseline, nil, nil, false, false)
	if err != nil {
		t.Fatal(err)
	}
	if content := readTestFile(t, filepath.Join(target, "SKILL.md")); content != "new body\n" {
		t.Fatalf("同一副本里不受守卫影响的文件应照常刷新，实际 %q", content)
	}
	if content := readTestFile(t, filepath.Join(elsewhere, "x.md")); content != "old ref\n" {
		t.Fatalf("不得穿过符号链接写入，实际 %q", content)
	}
	joined := strings.Join(got.FileWarnings, "\n")
	if !strings.Contains(joined, "references/x.md") || !strings.Contains(joined, "符号链接") {
		t.Fatalf("守卫命中应点名该文件，实际 %v", got.FileWarnings)
	}
	var kept string
	for _, f := range got.Files {
		if f.Path == "references/x.md" {
			kept = f.SHA256
		}
	}
	if kept != ComputeHash("old ref\n") {
		t.Fatalf("没写入的文件不得记成新内容的基线，实际 %s", kept)
	}
}

// TestInstallSkillsKeepsDeletedSkillDirWithoutBaseline：没有逐文件基线的清单
// （旧清单，或链接形态——它从不记文件）下，技能目录不在同样按用户删除处理：
// 不补回，告警，--force 才重建。
// TestInstallSkillsCreatesLandingDirForSkillCreatedThisRun：共享根里某技能是本次
// 新建的（上一版没有这个技能），额外落点里就要新建它的目录——哪怕旧基线里
// 碰巧还有它的文件。
// TestRefreshProjectSkillExtrasCreatesLandingDirOnlyForSkillsAddedThisRun：update
// 侧同一条规则——只有本次在共享根新建的技能才在额外落点里新建目录；其余缺失
// 的技能目录（含链接形态下被用户删掉的链接）按用户删除处理。
func TestRefreshProjectSkillExtrasCreatesLandingDirOnlyForSkillsAddedThisRun(t *testing.T) {
	root := skillsTestHome(t)
	installLegacyProjectExtra(t, root)
	dropProjectExtraBaseline(t, root)

	deleted := copyAbs(root, "specrune-next")
	if err := os.RemoveAll(deleted); err != nil {
		t.Fatal(err)
	}
	res, err := RefreshProjectSkillExtras(root, nil, nil, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(deleted); !os.IsNotExist(err) {
		t.Fatalf("不是本次新增的技能，目录不在就是不补回: %v", err)
	}
	if !containsSamePath(res.Kept, deleted) {
		t.Fatalf("被删的技能目录应计入 kept，实际 %v", res.Kept)
	}
	joined := strings.Join(res.Warnings, "\n")
	if !strings.Contains(joined, "specrune-next") || !strings.Contains(joined, "技能目录已被删除") {
		t.Fatalf("应告警点名被删的技能目录，实际 %v", res.Warnings)
	}

	res, err = RefreshProjectSkillExtras(root, nil, nil, map[string]bool{"specrune-next": true}, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(deleted, "SKILL.md")); err != nil {
		t.Fatalf("本次新增的技能应在额外落点新建目录: %v", err)
	}
	if !containsSamePath(res.Created, deleted) {
		t.Fatalf("新建的落点技能目录应计入 created，实际 %v", res.Created)
	}
}

// TestInstallSkillsDoesNotResurrectDeletedSkillDir：走完整的 skills install——
// 不带 --force 不复活被删的技能目录，清单保留它的基线；--force 才重建。
// TestRefreshProjectSkillExtrasJudgesByDiskNotManifestMode：清单的 mode 只是
// 上次的汇总，刷新与否看磁盘。mixed 落点里以复制回退落下的技能同样要刷；
// 更早清单没有 mode、以及清单说链接而磁盘是副本的情况也一样。
func TestRefreshProjectSkillExtrasJudgesByDiskNotManifestMode(t *testing.T) {
	for _, mode := range []string{SkillsModeCopy, "mixed", SkillsModeSymlink, ""} {
		t.Run("mode="+mode, func(t *testing.T) {
			root := skillsTestHome(t)
			installLegacyProjectExtra(t, root)

			rel := "specrune-next/SKILL.md"
			want := assetContent(t, "specrune-next", "SKILL.md")
			ageSharedAndCopyProject(t, root, rel, "old managed skill body\n")
			upgradeSharedOnly(t, root, rel, want)
			setProjectExtraMode(t, root, mode)

			res, err := RefreshProjectSkillExtras(root, nil, nil, nil, false)
			if err != nil {
				t.Fatal(err)
			}
			if got := readTestFile(t, copyAbs(root, rel)); got != want {
				t.Fatalf("磁盘上是副本就要刷新，与清单 mode=%q 无关，实际 %q", mode, got)
			}
			if !containsSamePath(res.Refreshed, copyAbs(root, rel)) {
				t.Fatalf("应报告刷新的副本文件，实际 %v", res.Refreshed)
			}
			if extra := projectExtra(t, root); extra.Mode != SkillsModeCopy {
				t.Fatalf("刷新后清单 mode 应按磁盘形态回到 copy，实际 %q", extra.Mode)
			}
		})
	}
}

// TestRefreshProjectSkillExtrasKeepsMissingLanding：落点根目录被整个删掉时
// update 不重建（多半是有意卸载），告警点名并指向 skills install；清单条目
// 原样保留。skills install 是用户主动要装，照常重建。
func TestRefreshProjectSkillExtrasKeepsMissingLanding(t *testing.T) {
	root := skillsTestHome(t)
	installLegacyProjectExtra(t, root)

	landing := copyDir(root)
	if err := os.RemoveAll(landing); err != nil {
		t.Fatal(err)
	}
	before := loadProjectManifest(t, root)

	for _, dryRun := range []bool{true, false} {
		res, err := RefreshProjectSkillExtras(root, nil, nil, nil, dryRun)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := os.Lstat(landing); !os.IsNotExist(err) {
			t.Fatalf("update 不得重建被删的落点（dryRun=%v）: %v", dryRun, err)
		}
		joined := strings.Join(res.Warnings, "\n")
		if !strings.Contains(joined, "不重建") || !strings.Contains(joined, "skills install") {
			t.Fatalf("应告警点名被删的落点并指向 skills install（dryRun=%v），实际 %v", dryRun, res.Warnings)
		}
	}
	if after := loadProjectManifest(t, root); !reflect.DeepEqual(after.Extras, before.Extras) {
		t.Fatalf("落点条目应原样保留：\n前 %#v\n后 %#v", before.Extras, after.Extras)
	}

	dry, err := InstallSkills(dryOpts(root))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(landing); !os.IsNotExist(err) {
		t.Fatalf("dry-run 不得重建落点: %v", err)
	}
	if len(dry.Created) == 0 {
		t.Fatalf("skills install --dry-run 应把落点重建列入计划，实际 %v", dry.Created)
	}
	if _, err := InstallSkills(extraOpts(root)); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(copyAbs(root, "specrune-next/SKILL.md")); err != nil {
		t.Fatalf("skills install 应重建落点: %v", err)
	}
}

// TestBootstrapBaselineSurvivesFailedFirstRefresh：没有逐文件基线的旧清单，
// 「副本没被改过」的证据只存在于覆盖共享根之前。update / install 在覆盖之前
// 把它固化进清单，首次刷新写失败后重跑才拿得到证据、收敛到共享根；写失败
// 那一轮清单一个字节不动。
func TestBootstrapBaselineSurvivesFailedFirstRefresh(t *testing.T) {
	root := skillsTestHome(t)
	installLegacyProjectExtra(t, root)
	dropProjectExtraBaseline(t, root)

	rel := "specrune-next/SKILL.md"
	want := assetContent(t, "specrune-next", "SKILL.md")
	ageSharedAndCopyProject(t, root, rel, "old managed skill body\n")
	editedRel := "specrune-review/SKILL.md"
	writeSkillFile(t, copyAbs(root, editedRel), "mine\n")

	// update 写共享根之前：快照，然后固化。
	snapshot, err := SnapshotProjectSkillExtras(root)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := BootstrapProjectSkillExtraBaselines(root, snapshot); err != nil {
		t.Fatal(err)
	}
	extra := projectExtra(t, root)
	if got := extraBaselineHash(extra, rel); got != ComputeHash("old managed skill body\n") {
		t.Fatalf("固化应记下「副本 == 覆盖前共享根」的文件，实际 %q", got)
	}
	if got := extraBaselineHash(extra, editedRel); got != "" {
		t.Fatalf("副本与覆盖前共享根不等的文件不该被固化成基线，实际 %q", got)
	}

	// 共享根升级；首次刷新写失败。
	upgradeSharedOnly(t, root, rel, want)
	manifestPath := ProjectSkillsManifestPath(root)
	before, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	old := skillExtraWriteFile
	t.Cleanup(func() { skillExtraWriteFile = old })
	skillExtraWriteFile = func(string, []byte, os.FileMode) error { return errors.New("simulated full disk") }
	if _, err := RefreshProjectSkillExtras(root, nil, nil, nil, false); err == nil {
		t.Fatal("写失败时刷新应报错")
	}
	if after, err := os.ReadFile(manifestPath); err != nil || string(before) != string(after) {
		t.Fatalf("写失败那一轮清单不得改动：err=%v\n前 %s\n后 %s", err, before, after)
	}

	// 重跑：续跑时覆盖前的共享根内容已不可得（快照传 nil），只靠固化下来的基线。
	skillExtraWriteFile = old
	res, err := RefreshProjectSkillExtras(root, nil, nil, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	if got := readTestFile(t, copyAbs(root, rel)); got != want {
		t.Fatalf("固化后首次刷新中断，重跑应凭基线收敛，实际 %q", got)
	}
	if !containsSamePath(res.Refreshed, copyAbs(root, rel)) {
		t.Fatalf("重跑应报告补完的刷新，实际 %v", res.Refreshed)
	}
	if got := readTestFile(t, copyAbs(root, editedRel)); got != "mine\n" {
		t.Fatalf("用户改过的副本文件不得被覆盖，实际 %q", got)
	}
	if got := extraBaselineHash(projectExtra(t, root), rel); got != ComputeHash(want) {
		t.Fatalf("收敛后基线应更新，实际 %q", got)
	}
	again, err := RefreshProjectSkillExtras(root, nil, nil, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(again.Refreshed) != 0 {
		t.Fatalf("收敛后的再次刷新应无事可做，实际 %v", again.Refreshed)
	}
}

// TestInstallSkillsGlobalScopeRefreshesCopies：复制回退的副本在 global scope
// 同样随 skills install 刷新（update 不动全局落点，这条路是唯一的出路）。
// TestInspectSkillInstallNamesDriftAndBehindSeparately：同一个副本既有被改
// 的文件、又落后于共享根（含缺上游新增的文件）时，doctor / status 要分开
// 点名，并说明刷新只补落后部分。
