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
func TestInstallSkillsRefreshesUnmodifiedCopyOnUpgrade(t *testing.T) {
	root := skillsTestHome(t)
	installExtraCopy(t, root)

	rel := "specrune-next/SKILL.md"
	want := assetContent(t, "specrune-next", "SKILL.md")
	ageSharedAndCopy(t, root, rel, "old managed skill body\n")
	// 共享根里一个资产表之外的受管文件：模拟「新版多出来的文件」。
	addedRel := "specrune-next/references/added.md"
	added := "added by new version\n"
	if err := os.MkdirAll(filepath.Dir(sharedAbs(root, addedRel)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sharedAbs(root, addedRel), []byte(added), 0o644); err != nil {
		t.Fatal(err)
	}

	res, err := InstallSkills(extraOpts(root))
	if err != nil {
		t.Fatal(err)
	}
	if got := readTestFile(t, copyAbs(root, rel)); got != want {
		t.Fatalf("未改动的副本文件应刷新到共享根当前内容，实际 %q", got)
	}
	if got := readTestFile(t, copyAbs(root, addedRel)); got != added {
		t.Fatalf("共享根新增的文件应补进副本，实际 %q", got)
	}
	extra := extraSkillExtra(t, root)
	if extra.Mode != SkillsModeCopy {
		t.Fatalf("额外落点应仍是 copy，实际 %q", extra.Mode)
	}
	if got := extraBaselineHash(extra, rel); got != ComputeHash(want) {
		t.Fatalf("逐文件基线应更新为刷新后的内容哈希，实际 %s（期望 %s）", got, ComputeHash(want))
	}
	if got := extraBaselineHash(extra, addedRel); got != ComputeHash(added) {
		t.Fatalf("补进副本的文件应进入逐文件基线，实际 %q", got)
	}
	if !containsSamePath(res.Updated, filepath.Dir(copyAbs(root, rel))) {
		t.Fatalf("被刷新的副本目录应计入 updated，实际 %v", res.Updated)
	}
	if !containsSamePath(res.Refreshed, copyAbs(root, rel)) || !containsSamePath(res.Refreshed, copyAbs(root, addedRel)) {
		t.Fatalf("逐文件刷新结果应报告副本文件，实际 %v", res.Refreshed)
	}
	for _, w := range res.Warnings {
		if strings.Contains(w, "已改动的副本") || strings.Contains(w, "--force 才重建") {
			t.Fatalf("未改动的副本不该再报「已改动的副本」：实际 %v", res.Warnings)
		}
	}
	if _, valid, detail := InspectSkillInstall(
		sharedAbs(root, "specrune-next"),
		filepath.Join(copyDir(root), "specrune-next")); !valid {
		t.Fatalf("刷新后副本应与共享根一致: %s", detail)
	}

	again, err := InstallSkills(extraOpts(root))
	if err != nil {
		t.Fatal(err)
	}
	if len(again.Updated) != 0 || len(again.Refreshed) != 0 {
		t.Fatalf("刷新后的二次安装应幂等，实际 updated=%v refreshed=%v", again.Updated, again.Refreshed)
	}
}

// TestInstallSkillsKeepsUserModifiedCopyFile：用户改过的副本文件保留并在告警
// 里点名，同一技能里其它没改的文件照常刷新。
func TestInstallSkillsKeepsUserModifiedCopyFile(t *testing.T) {
	root := skillsTestHome(t)
	installExtraCopy(t, root)

	multiFile, editedRel := "", ""
	for _, s := range assets.Skills() {
		if s.Rel != "SKILL.md" && multiFile == "" {
			multiFile, editedRel = s.Name, s.Rel
		}
	}
	if multiFile == "" {
		t.Fatal("测试前提失败：资产里应有带 references 的技能")
	}
	editedRel = multiFile + "/" + editedRel
	untouchedRel := multiFile + "/SKILL.md"
	wantUntouched := assetContent(t, multiFile, "SKILL.md")

	ageSharedAndCopy(t, root, untouchedRel, "old managed skill body\n")
	if err := os.WriteFile(copyAbs(root, editedRel), []byte("user edit\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	res, err := InstallSkills(extraOpts(root))
	if err != nil {
		t.Fatal(err)
	}
	if got := readTestFile(t, copyAbs(root, editedRel)); got != "user edit\n" {
		t.Fatalf("用户改过的副本文件不得被覆盖，实际 %q", got)
	}
	if got := readTestFile(t, copyAbs(root, untouchedRel)); got != wantUntouched {
		t.Fatalf("同一技能里未改动的文件应刷新，实际 %q", got)
	}
	found := false
	for _, w := range res.Warnings {
		if strings.Contains(w, editedRel) && strings.Contains(w, "--force") {
			found = true
		}
	}
	if !found {
		t.Fatalf("保留用户改动必须在告警里点名该文件并提示 --force，实际 %v", res.Warnings)
	}
	if !containsSamePath(res.Kept, filepath.Join(copyDir(root), multiFile)) {
		t.Fatalf("有文件被保留的副本目录应计入 kept，实际 %v", res.Kept)
	}
	// 被改的文件保留原基线：下次运行仍能认出它被改过，而不是当成用户新增。
	extra := extraSkillExtra(t, root)
	if got := extraBaselineHash(extra, editedRel); got != ComputeHash(assetContent(t, multiFile, strings.TrimPrefix(editedRel, multiFile+"/"))) {
		t.Fatalf("被改动的文件应保留原基线，实际 %q", got)
	}
}

// TestInstallSkillsKeepsUserAddedAndDeletedCopyFiles：用户新增的文件不动，用户
// 删掉的文件不复活。
func TestInstallSkillsKeepsUserAddedAndDeletedCopyFiles(t *testing.T) {
	root := skillsTestHome(t)
	installExtraCopy(t, root)

	addedAbs := copyAbs(root, "specrune-meta/notes.md")
	if err := os.WriteFile(addedAbs, []byte("mine\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	deletedRel := "specrune-meta/SKILL.md"
	if err := os.Remove(copyAbs(root, deletedRel)); err != nil {
		t.Fatal(err)
	}
	ageSharedAndCopy(t, root, "specrune-meta/"+firstReferenceRel(t, "specrune-meta"), "old managed skill body\n")

	res, err := InstallSkills(extraOpts(root))
	if err != nil {
		t.Fatal(err)
	}
	if got := readTestFile(t, addedAbs); got != "mine\n" {
		t.Fatalf("用户新增的文件不得被改动，实际 %q", got)
	}
	if _, err := os.Stat(copyAbs(root, deletedRel)); !os.IsNotExist(err) {
		t.Fatalf("用户删掉的副本文件不得复活: %v", err)
	}
	found := false
	for _, w := range res.Warnings {
		if strings.Contains(w, deletedRel) {
			found = true
		}
	}
	if !found {
		t.Fatalf("用户删掉的文件应告警，实际 %v", res.Warnings)
	}
	extra := extraSkillExtra(t, root)
	if extraBaselineHash(extra, "specrune-meta/notes.md") != "" {
		t.Fatalf("用户新增的文件不该进入逐文件基线：实际 %#v", extra.Files)
	}
}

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
func TestInstallSkillsBootstrapsLegacyManifestBaseline(t *testing.T) {
	root := skillsTestHome(t)
	installExtraCopy(t, root)
	dropExtraBaseline(t, root)

	rel := "specrune-next/SKILL.md"
	want := assetContent(t, "specrune-next", "SKILL.md")
	ageSharedAndCopy(t, root, rel, "old managed skill body\n")

	if _, err := InstallSkills(extraOpts(root)); err != nil {
		t.Fatal(err)
	}
	if got := readTestFile(t, copyAbs(root, rel)); got != want {
		t.Fatalf("旧清单经一次性证据引导后应刷新副本，实际 %q", got)
	}
	extra := extraSkillExtra(t, root)
	if got := extraBaselineHash(extra, rel); got != ComputeHash(want) {
		t.Fatalf("引导刷新后应写入逐文件基线（刷新后的内容哈希），实际 %#v", extra.Files)
	}

	// 副本落后于共享根好几个版本、清单又没有基线：覆盖前的共享根内容证明
	// 不了「副本没被改过」，只能保留并给出 --force 出路。
	installExtraCopy(t, root)
	dropExtraBaseline(t, root)
	rel = "specrune-review/SKILL.md"
	if err := os.WriteFile(copyAbs(root, rel), []byte("two versions ago\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	ageSharedAndCopy(t, root, rel, "one version ago\n")
	if err := os.WriteFile(copyAbs(root, rel), []byte("two versions ago\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := InstallSkills(extraOpts(root))
	if err != nil {
		t.Fatal(err)
	}
	if got := readTestFile(t, copyAbs(root, rel)); got != "two versions ago\n" {
		t.Fatalf("拿不到证据的副本文件不得被覆盖，实际 %q", got)
	}
	joined := strings.Join(res.Warnings, "\n")
	if !strings.Contains(joined, rel) || !strings.Contains(joined, "skills install --force") {
		t.Fatalf("拿不到证据时应点名该文件并提示 skills install --force，实际 %v", res.Warnings)
	}

	// 覆盖前的共享根文件是个空文件：空内容也是证据——证据看的是快照里
	// 有没有这个文件，不能因为内容为空就当成拿不到。
	installExtraCopy(t, root)
	dropExtraBaseline(t, root)
	rel = "specrune-review/SKILL.md"
	want = assetContent(t, "specrune-review", "SKILL.md")
	ageSharedAndCopy(t, root, rel, "")
	if _, err := InstallSkills(extraOpts(root)); err != nil {
		t.Fatal(err)
	}
	if got := readTestFile(t, copyAbs(root, rel)); got != want {
		t.Fatalf("旧共享根内容为空文件时仍应凭快照刷新副本，实际 %q", got)
	}
}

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
func TestInstallSkillsCopyRefreshResumesAfterInterruption(t *testing.T) {
	root := skillsTestHome(t)
	installExtraCopy(t, root)

	skill := "specrune-meta"
	for _, s := range assets.Skills() {
		if s.Name != skill {
			continue
		}
		ageSharedAndCopy(t, root, skill+"/"+s.Rel, "old managed skill body\n")
	}
	if len(extraSkillExtra(t, root).Files) == 0 {
		t.Fatal("测试前提失败：复制形态落点应有逐文件基线")
	}

	old := skillExtraWriteFile
	t.Cleanup(func() { skillExtraWriteFile = old })
	writes := 0
	skillExtraWriteFile = func(path string, data []byte, perm os.FileMode) error {
		writes++
		if writes == 2 {
			return errors.New("simulated crash")
		}
		return WriteFileAtomic(path, data, perm)
	}
	if _, err := InstallSkills(extraOpts(root)); err == nil {
		t.Fatal("写入失败时 install 应报错，而不是把半截刷新报告成成功")
	}
	if writes < 2 {
		t.Fatalf("测试前提失败：应至少尝试写入两个文件，实际 %d", writes)
	}

	skillExtraWriteFile = old
	res, err := InstallSkills(extraOpts(root))
	if err != nil {
		t.Fatal(err)
	}
	extra := extraSkillExtra(t, root)
	for _, s := range assets.Skills() {
		if s.Name != skill {
			continue
		}
		rel := skill + "/" + s.Rel
		if got := readTestFile(t, copyAbs(root, rel)); got != s.Content {
			t.Fatalf("中断后重跑应把副本收敛到共享根内容：%s 实际 %q", rel, got)
		}
		if got := extraBaselineHash(extra, rel); got != ComputeHash(s.Content) {
			t.Fatalf("中断后重跑应把基线收敛到刷新后的哈希：%s 实际 %s", rel, got)
		}
	}
	if len(res.Refreshed) == 0 {
		t.Fatal("重跑应报告补完刷新的副本文件")
	}
	again, err := InstallSkills(extraOpts(root))
	if err != nil {
		t.Fatal(err)
	}
	if len(again.Updated) != 0 || len(again.Refreshed) != 0 {
		t.Fatalf("收敛后的再次安装应幂等，实际 updated=%v refreshed=%v", again.Updated, again.Refreshed)
	}
}

// TestInstallSkillsCopyRefreshTreatsCRLFAsUnmodified：git 把副本换成 CRLF 后
// 内容哈希仍等于基线，判定逻辑内容未改，照常刷新。
func TestInstallSkillsCopyRefreshTreatsCRLFAsUnmodified(t *testing.T) {
	root := skillsTestHome(t)
	installExtraCopy(t, root)

	rel := "specrune-next/SKILL.md"
	want := assetContent(t, "specrune-next", "SKILL.md")
	ageSharedAndCopy(t, root, rel, "old managed skill body\n")
	if err := os.WriteFile(copyAbs(root, rel), []byte("old managed skill body\r\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if _, err := InstallSkills(extraOpts(root)); err != nil {
		t.Fatal(err)
	}
	if got := readTestFile(t, copyAbs(root, rel)); got != want {
		t.Fatalf("只换了行尾的副本应视为未改动并刷新，实际 %q", got)
	}
}

// TestInstallSkillsDryRunReportsCopyRefreshWithoutWriting：dry-run 只列计划，
// 副本与清单一个字节都不动。
func TestInstallSkillsDryRunReportsCopyRefreshWithoutWriting(t *testing.T) {
	root := skillsTestHome(t)
	installExtraCopy(t, root)

	rel := "specrune-next/SKILL.md"
	ageSharedAndCopy(t, root, rel, "old managed skill body\n")
	upgradeSharedOnly(t, root, rel, assetContent(t, "specrune-next", "SKILL.md"))
	manifestPath := extraManifestPath(root)
	before, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	sharedBefore := readTestFile(t, sharedAbs(root, rel))

	res, err := InstallSkills(dryOpts(root))
	if err != nil {
		t.Fatal(err)
	}
	if !res.DryRun || !containsSamePath(res.Refreshed, copyAbs(root, rel)) {
		t.Fatalf("dry-run 应在计划里列出将刷新的副本文件，实际 dryRun=%v refreshed=%v", res.DryRun, res.Refreshed)
	}
	if got := readTestFile(t, copyAbs(root, rel)); got != "old managed skill body\n" {
		t.Fatalf("dry-run 不得改写副本，实际 %q", got)
	}
	if got := readTestFile(t, sharedAbs(root, rel)); got != sharedBefore {
		t.Fatalf("dry-run 不得改写共享根，实际 %q", got)
	}
	after, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) {
		t.Fatalf("dry-run 不得改写技能清单：\n前 %s\n后 %s", before, after)
	}
}

// TestInspectSkillInstallSeparatesBehindFromModified：同样是「副本与共享根不一
// 致」，文件仍等于基线只是落后时要给出刷新出路，被改过才叫漂移；doctor 的
// 告警沿用这个区分。
func TestInspectSkillInstallSeparatesBehindFromModified(t *testing.T) {
	root := skillsTestHome(t)
	installExtraCopy(t, root)

	rel := "specrune-next/SKILL.md"
	ageSharedAndCopy(t, root, rel, "old managed skill body\n")
	upgradeSharedOnly(t, root, rel, assetContent(t, "specrune-next", "SKILL.md"))
	shared := sharedAbs(root, "specrune-next")
	target := filepath.Join(copyDir(root), "specrune-next")
	baseline := extraSkillExtra(t, root).Files

	if _, valid, behind, detail := InspectSkillInstallWithBaseline(shared, target, skillExtraFilesFor(baseline, "specrune-next")); valid || !behind ||
		!strings.Contains(detail, "落后") || strings.Contains(detail, "副本漂移") {
		t.Fatalf("未改动、只是落后的副本应报「落后」: valid=%v behind=%v detail=%s", valid, behind, detail)
	}
	var res DoctorResult
	doctorInstalledSkills(root, &res)
	if len(res.Errors) > 0 {
		t.Fatalf("落后不该是 error: %v", res.Errors)
	}
	if !containsIn(res.Warnings, "落后") {
		t.Fatalf("doctor 应把落后副本报成 warning 并指出刷新出路，实际 %v", res.Warnings)
	}

	// 刷新之后不再报；改过的文件仍是「副本漂移」。
	if _, err := InstallSkills(extraOpts(root)); err != nil {
		t.Fatal(err)
	}
	res = DoctorResult{}
	doctorInstalledSkills(root, &res)
	if containsIn(res.Warnings, "specrune-next") {
		t.Fatalf("刷新后 doctor 不该再对这个副本报警告: %v", res.Warnings)
	}
	if err := os.WriteFile(filepath.Join(target, "SKILL.md"), []byte("custom"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, valid, behind, detail := InspectSkillInstallWithBaseline(shared, target, skillExtraFilesFor(extraSkillExtra(t, root).Files, "specrune-next")); valid || behind ||
		strings.Contains(detail, "落后") || !strings.Contains(detail, "副本漂移") {
		t.Fatalf("被改过的副本应报漂移而不是落后: valid=%v behind=%v detail=%s", valid, behind, detail)
	}
}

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
func TestInstallSkillsKeepsDeletedSkillDirWithoutBaseline(t *testing.T) {
	root := skillsTestHome(t)
	installExtraCopy(t, root)
	dropExtraBaseline(t, root)

	deleted := copyAbs(root, "specrune-next")
	if err := os.RemoveAll(deleted); err != nil {
		t.Fatal(err)
	}
	for _, dryRun := range []bool{true, false} {
		dryRunOpts := extraOpts(root)
		dryRunOpts.DryRun = dryRun
		res, err := InstallSkills(dryRunOpts)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := os.Lstat(deleted); !os.IsNotExist(err) {
			t.Fatalf("没有基线也不得复活被删的技能目录（dryRun=%v）: %v", dryRun, err)
		}
		joined := strings.Join(res.Warnings, "\n")
		if !strings.Contains(joined, "specrune-next") || !strings.Contains(joined, "技能目录已被删除") {
			t.Fatalf("应告警点名被删的技能目录（dryRun=%v），实际 %v", dryRun, res.Warnings)
		}
	}
	if _, err := InstallSkills(forceOpts(root)); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(deleted, "SKILL.md")); err != nil {
		t.Fatalf("--force 应重建被删的技能目录: %v", err)
	}
}

// TestInstallSkillsCreatesLandingDirForSkillCreatedThisRun：共享根里某技能是本次
// 新建的（上一版没有这个技能），额外落点里就要新建它的目录——哪怕旧基线里
// 碰巧还有它的文件。
func TestInstallSkillsCreatesLandingDirForSkillCreatedThisRun(t *testing.T) {
	root := skillsTestHome(t)
	installExtraCopy(t, root)

	skill := "specrune-next"
	for _, abs := range []string{sharedAbs(root, skill), copyAbs(root, skill)} {
		if err := os.RemoveAll(abs); err != nil {
			t.Fatal(err)
		}
	}
	res, err := InstallSkills(extraOpts(root))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(copyAbs(root, skill+"/SKILL.md")); err != nil {
		t.Fatalf("本次在共享根新建的技能应落到额外落点: %v", err)
	}
	if !containsSamePath(res.Created, copyAbs(root, skill)) {
		t.Fatalf("新建的落点技能目录应计入 created，实际 %v", res.Created)
	}
	for _, w := range res.Warnings {
		if strings.Contains(w, "技能目录已被删除") {
			t.Fatalf("本次新增的技能不该报「已被删除」: %v", res.Warnings)
		}
	}
}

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
func TestInstallSkillsDoesNotResurrectDeletedSkillDir(t *testing.T) {
	root := skillsTestHome(t)
	installExtraCopy(t, root)

	skill := "specrune-next"
	deleted := copyAbs(root, skill)
	if err := os.RemoveAll(deleted); err != nil {
		t.Fatal(err)
	}
	res, err := InstallSkills(extraOpts(root))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(deleted); !os.IsNotExist(err) {
		t.Fatalf("不带 --force 的 skills install 不得复活被删的技能目录: %v", err)
	}
	joined := strings.Join(res.Warnings, "\n")
	if !strings.Contains(joined, skill) || !strings.Contains(joined, "技能目录已被删除") {
		t.Fatalf("应告警点名被删的技能目录，实际 %v", res.Warnings)
	}
	if got := extraBaselineHash(extraSkillExtra(t, root), skill+"/SKILL.md"); got != ComputeHash(assetContent(t, skill, "SKILL.md")) {
		t.Fatalf("被删技能的基线应原样留在清单里，实际 %q", got)
	}

	force := forceOpts(root)
	if _, err := InstallSkills(force); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(deleted, "SKILL.md")); err != nil {
		t.Fatalf("--force 应重建被删的技能目录: %v", err)
	}
}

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
func TestInstallSkillsGlobalScopeRefreshesCopies(t *testing.T) {
	home := skillsTestHome(t)
	forceCopyFallback(t)
	opts := extraOpts(home)
	if _, err := InstallSkills(opts); err != nil {
		t.Fatal(err)
	}
	manifestPath, err := SkillsManifestPath(SkillsScopeGlobal, "")
	if err != nil {
		t.Fatal(err)
	}
	manifest, ok, err := LoadSkillsManifest(manifestPath)
	if err != nil || !ok {
		t.Fatalf("全局技能清单应存在: ok=%v err=%v", ok, err)
	}
	if len(manifest.Extras) != 1 || manifest.Extras[0].Mode != SkillsModeCopy || len(manifest.Extras[0].Files) == 0 {
		t.Fatalf("dsh 全局带额外落点时应是带基线的复制形态，实际 %#v", manifest.Extras)
	}

	rel := "specrune-next/SKILL.md"
	want := assetContent(t, "specrune-next", "SKILL.md")
	sharedPath := filepath.Join(home, ".agents", "skills", "specrune-next", "SKILL.md")
	copyPath := filepath.Join(copyDir(home), "specrune-next", "SKILL.md")
	writeSkillFile(t, sharedPath, "old managed skill body\n")
	writeSkillFile(t, copyPath, "old managed skill body\n")
	oldHash := ComputeHash("old managed skill body\n")
	manifest.Files = setSkillFileHash(manifest.Files, rel, oldHash)
	manifest.Extras[0].Files = setSkillFileHash(manifest.Extras[0].Files, rel, oldHash)
	if err := SaveSkillsManifest(manifestPath, manifest); err != nil {
		t.Fatal(err)
	}

	res, err := InstallSkills(opts)
	if err != nil {
		t.Fatal(err)
	}
	if got := readTestFile(t, copyPath); got != want {
		t.Fatalf("global scope 的 skills install 应刷新未改动的副本，实际 %q", got)
	}
	if !containsSamePath(res.Refreshed, copyPath) {
		t.Fatalf("应报告刷新的副本文件，实际 %v", res.Refreshed)
	}
}

// TestInspectSkillInstallNamesDriftAndBehindSeparately：同一个副本既有被改
// 的文件、又落后于共享根（含缺上游新增的文件）时，doctor / status 要分开
// 点名，并说明刷新只补落后部分。
func TestInspectSkillInstallNamesDriftAndBehindSeparately(t *testing.T) {
	root := skillsTestHome(t)
	installExtraCopy(t, root)

	skill := "specrune-meta"
	shared := sharedAbs(root, skill)
	target := copyAbs(root, skill)
	inspect := func() (bool, bool, string) {
		_, valid, behind, detail := InspectSkillInstallWithBaseline(shared, target, skillExtraFilesFor(extraSkillExtra(t, root).Files, skill))
		return valid, behind, detail
	}

	// 只是缺上游新增的文件：落后，不是漂移。
	addedRel := "references/brand-new.md"
	writeSkillFile(t, filepath.Join(shared, filepath.FromSlash(addedRel)), "new upstream file\n")
	if valid, behind, detail := inspect(); valid || !behind || strings.Contains(detail, "副本漂移") ||
		!strings.Contains(detail, "落后") || !strings.Contains(detail, addedRel) {
		t.Fatalf("只缺上游新增文件的副本应报「落后」: valid=%v behind=%v detail=%s", valid, behind, detail)
	}
	var res DoctorResult
	doctorInstalledSkills(root, &res)
	if len(res.Errors) > 0 || !containsIn(res.Warnings, "落后") || containsIn(res.Warnings, "不可用") {
		t.Fatalf("doctor 应把落后报成不带「不可用」的 warning，实际 errors=%v warnings=%v", res.Errors, res.Warnings)
	}

	// 再改一个文件：漂移与落后并存，分开点名。
	writeSkillFile(t, filepath.Join(target, "SKILL.md"), "custom\n")
	valid, behind, detail := inspect()
	for _, want := range []string{"副本漂移", "改 SKILL.md", "落后", addedRel, "只刷新"} {
		if valid || behind || !strings.Contains(detail, want) {
			t.Fatalf("漂移与落后并存时应分开点名（缺 %q）: valid=%v behind=%v detail=%s", want, valid, behind, detail)
		}
	}
	res = DoctorResult{}
	doctorInstalledSkills(root, &res)
	if len(res.Errors) > 0 || !containsIn(res.Warnings, "副本漂移") || !containsIn(res.Warnings, "落后") {
		t.Fatalf("doctor 应同时报出漂移与落后，实际 errors=%v warnings=%v", res.Errors, res.Warnings)
	}

	// 刷新只补落后部分：新文件补进，被改的文件原样保留。
	if _, err := InstallSkills(extraOpts(root)); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(target, filepath.FromSlash(addedRel))); err != nil {
		t.Fatalf("落后部分应被补进: %v", err)
	}
	if got := readTestFile(t, filepath.Join(target, "SKILL.md")); got != "custom\n" {
		t.Fatalf("被改动的文件不得被刷新覆盖，实际 %q", got)
	}
}
