package cli

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"specrune/internal/specrune"
	"specrune/internal/specrune/assets"
)

// skills_copy_refresh_test.go 锁住 `specrune update` 对复制形态技能副本的刷新
// （req:skills-commands#skills-copy-refresh）：未改动的文件对齐到共享根并更新
// 基线、被改动的保留并点名、没有基线的旧清单靠覆盖前的共享根内容引导、
// dry-run 只报计划且与 skills install 同口径、mixed 落点照样刷、被删的落点
// 与技能目录不复活、global scope 的落点不归 update 管。
//
// 夹具直接手写清单与副本目录，不走 InstallSkills：落点里是全部受管技能的
// 真实副本，形态与运行测试的机器能不能建目录链接无关。

const (
	copyRefreshSkill = "specrune-spec-health"
	copyRefreshRel   = "references/prose-audit.md"
	copyRefreshOld   = "old managed skill body\n"
)

type copyLanding struct {
	root   string
	abs    string // 副本文件
	shared string // 共享根里的同一文件
	want   string // 该文件的当前资产内容
}

func copyRefreshAsset(t *testing.T) string {
	t.Helper()
	for _, s := range assets.Skills() {
		if s.Name == copyRefreshSkill && s.Rel == copyRefreshRel {
			return s.Content
		}
	}
	t.Fatalf("测试前提失败：找不到资产 %s/%s", copyRefreshSkill, copyRefreshRel)
	return ""
}

func writeCopyRefreshFile(t *testing.T, abs, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(abs, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// seedCopyLanding 搭一个「共享根与副本都落后一个版本」的项目：全部受管技能
// 都在共享根与副本里，只有 references/prose-audit.md 停在旧内容。baseline
// 为 true 时清单带逐文件基线（= 副本当前内容的哈希），否则是 v0.13.0 形态的
// 旧清单。
func seedCopyLanding(t *testing.T, sharedBody, copyBody string, baseline bool) (copyLanding, *App) {
	t.Helper()
	root, app := initProject(t)
	isolateSkillsHome(t)
	l := copyLanding{
		root:   root,
		abs:    filepath.Join(root, ".claude", "skills", copyRefreshSkill, filepath.FromSlash(copyRefreshRel)),
		shared: filepath.Join(root, ".agents", "skills", copyRefreshSkill, filepath.FromSlash(copyRefreshRel)),
		want:   copyRefreshAsset(t),
	}

	manifest := specrune.SkillsManifest{
		Version:  specrune.SkillsManifestVersion,
		Scope:    specrune.SkillsScopeProject,
		Adapters: []string{"claude"},
		Extras: []specrune.SkillsExtra{{
			Adapter: "claude",
			Root:    filepath.Join(root, ".claude", "skills"),
			Mode:    specrune.SkillsModeCopy,
		}},
	}
	for _, s := range assets.Skills() {
		sharedText, copyText := s.Content, s.Content
		if s.Name == copyRefreshSkill && s.Rel == copyRefreshRel {
			sharedText, copyText = sharedBody, copyBody
		}
		writeCopyRefreshFile(t, filepath.Join(root, ".agents", "skills", s.Name, filepath.FromSlash(s.Rel)), sharedText)
		writeCopyRefreshFile(t, filepath.Join(root, ".claude", "skills", s.Name, filepath.FromSlash(s.Rel)), copyText)
		manifest.Files = append(manifest.Files, specrune.SkillsManifestFile{
			Path: ".agents/skills/" + s.Name + "/" + s.Rel, SHA256: specrune.ComputeHash(sharedText),
		})
		if baseline {
			manifest.Extras[0].Files = append(manifest.Extras[0].Files, specrune.SkillsManifestFile{
				Path: s.Name + "/" + s.Rel, SHA256: specrune.ComputeHash(copyText),
			})
		}
	}
	if err := specrune.SaveSkillsManifest(specrune.ProjectSkillsManifestPath(root), &manifest); err != nil {
		t.Fatal(err)
	}
	return l, app
}

func (l copyLanding) read(t *testing.T, abs string) string {
	t.Helper()
	raw, err := os.ReadFile(abs)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// extraBaseline 返回清单里该副本文件的逐文件基线哈希；没有则返回空串。
func (l copyLanding) extraBaseline(t *testing.T) string {
	t.Helper()
	for _, f := range claudeExtra(t, l.root).Files {
		if f.Path == copyRefreshSkill+"/"+copyRefreshRel {
			return f.SHA256
		}
	}
	return ""
}

// claudeExtra 返回项目清单里的 claude 额外落点条目。
func claudeExtra(t *testing.T, root string) specrune.SkillsExtra {
	t.Helper()
	manifest, ok, err := specrune.LoadSkillsManifest(specrune.ProjectSkillsManifestPath(root))
	if err != nil || !ok {
		t.Fatalf("项目技能清单应存在: ok=%v err=%v", ok, err)
	}
	for _, extra := range manifest.Extras {
		if extra.Adapter == "claude" {
			return extra
		}
	}
	t.Fatalf("项目技能清单应记录 claude 额外落点，实际 %#v", manifest.Extras)
	return specrune.SkillsExtra{}
}

// setClaudeExtraMode 改写清单里 claude 落点的 mode。
func setClaudeExtraMode(t *testing.T, root, mode string) {
	t.Helper()
	manifestPath := specrune.ProjectSkillsManifestPath(root)
	manifest, ok, err := specrune.LoadSkillsManifest(manifestPath)
	if err != nil || !ok {
		t.Fatalf("项目技能清单应存在: ok=%v err=%v", ok, err)
	}
	for i := range manifest.Extras {
		if manifest.Extras[i].Adapter == "claude" {
			manifest.Extras[i].Mode = mode
		}
	}
	if err := specrune.SaveSkillsManifest(manifestPath, manifest); err != nil {
		t.Fatal(err)
	}
}

// refreshPlan 取 update 输出里「将刷新 / 已刷新复制形态的技能副本」块列出的
// 副本文件（项目相对路径）。
func refreshPlan(out string) []string {
	var plan []string
	inPlan := false
	for line := range strings.SplitSeq(out, "\n") {
		trimmed := strings.TrimSpace(line)
		switch {
		case strings.Contains(trimmed, "复制形态的技能副本") && strings.HasSuffix(trimmed, "个文件："):
			inPlan = true
		case inPlan && strings.HasPrefix(trimmed, "↑"):
			plan = append(plan, strings.TrimSpace(strings.TrimPrefix(trimmed, "↑")))
		default:
			inPlan = false
		}
	}
	return plan
}

// setSkillManifestHash 把一条清单记录的哈希改成 hash；没有这条就追加。
func setSkillManifestHash(files []specrune.SkillsManifestFile, path, hash string) []specrune.SkillsManifestFile {
	for i := range files {
		if files[i].Path == path {
			files[i].SHA256 = hash
			return files
		}
	}
	return append(files, specrune.SkillsManifestFile{Path: path, SHA256: hash})
}

func runUpdate(t *testing.T, app *App, args ...string) string {
	t.Helper()
	out, ok := app.Stdout.(*strings.Builder)
	if !ok {
		t.Fatal("测试夹具要求 App.Stdout 是 *strings.Builder")
	}
	errOut := app.Stderr.(*strings.Builder)
	out.Reset()
	errOut.Reset()
	if err := app.cmdUpdate(args); err != nil {
		t.Fatalf("specrune update %v 失败: %v\nstdout:\n%s\nstderr:\n%s", args, err, out.String(), errOut.String())
	}
	return out.String() + "\n" + errOut.String()
}

// TestUpdateRefreshesUnmodifiedSkillCopies：共享根随 update 升级后，没被改过的
// 副本文件对齐到新内容并更新基线；再跑一次无事可做。
func TestUpdateRefreshesUnmodifiedSkillCopies(t *testing.T) {
	l, app := seedCopyLanding(t, copyRefreshOld, copyRefreshOld, true)

	out := runUpdate(t, app, "--yes")
	if got := l.read(t, l.abs); got != l.want {
		t.Fatalf("update 应把未改动的副本刷新到共享根内容，实际 %q", got)
	}
	if got := l.extraBaseline(t); got != specrune.ComputeHash(l.want) {
		t.Fatalf("刷新后应更新逐文件基线，实际 %q", got)
	}
	rel := ".claude/skills/" + copyRefreshSkill + "/" + copyRefreshRel
	if !strings.Contains(out, "已刷新复制形态的技能副本 1 个文件") || !strings.Contains(out, rel) ||
		!strings.Contains(out, "刷新副本文件: 1 个文件") {
		t.Fatalf("update 应报告刷新的副本文件与汇总，实际输出:\n%s", out)
	}

	again := runUpdate(t, app, "--dry-run")
	if !strings.Contains(again, "已经是最新的") || strings.Contains(again, "刷新") {
		t.Fatalf("收敛后的再次 update 应无事可做，实际输出:\n%s", again)
	}
}

// TestUpdateRefreshesSkillCopiesAtAlreadyLatestExit：共享根已经写完、副本还没
// 刷新时中断——重跑走「已经是最新的」出口，仍要把副本续上。
func TestUpdateRefreshesSkillCopiesAtAlreadyLatestExit(t *testing.T) {
	l, app := seedCopyLanding(t, copyRefreshOld, copyRefreshOld, true)
	runUpdate(t, app, "--yes") // 共享根升到最新，副本与基线也对齐

	// 回到中断点之后的状态：共享根与主清单已是最新，副本与基线停在旧版本。
	writeCopyRefreshFile(t, l.abs, copyRefreshOld)
	manifest, ok, err := specrune.LoadSkillsManifest(specrune.ProjectSkillsManifestPath(l.root))
	if err != nil || !ok {
		t.Fatalf("项目技能清单应存在: ok=%v err=%v", ok, err)
	}
	manifest.Extras[0].Files = setSkillManifestHash(manifest.Extras[0].Files,
		copyRefreshSkill+"/"+copyRefreshRel, specrune.ComputeHash(copyRefreshOld))
	if err := specrune.SaveSkillsManifest(specrune.ProjectSkillsManifestPath(l.root), manifest); err != nil {
		t.Fatal(err)
	}

	out := runUpdate(t, app, "--yes")
	if !strings.Contains(out, "已经是最新的") {
		t.Fatalf("测试前提失败：应走「已经是最新的」出口，实际输出:\n%s", out)
	}
	if got := l.read(t, l.abs); got != l.want {
		t.Fatalf("「已经是最新的」出口也应把落后的副本续上，实际 %q", got)
	}
	if got := l.extraBaseline(t); got != specrune.ComputeHash(l.want) {
		t.Fatalf("续跑后基线应更新，实际 %q", got)
	}
}

// TestUpdateKeepsModifiedSkillCopyFileAndNamesIt：被用户改过的副本文件保留，
// 告警点名该文件并给出 skills install --force 出路。
func TestUpdateKeepsModifiedSkillCopyFileAndNamesIt(t *testing.T) {
	l, app := seedCopyLanding(t, copyRefreshOld, "mine\n", false)
	// 基线记录的是我们上次写出的内容，不是用户改后的内容。
	manifest, ok, err := specrune.LoadSkillsManifest(specrune.ProjectSkillsManifestPath(l.root))
	if err != nil || !ok {
		t.Fatalf("项目技能清单应存在: ok=%v err=%v", ok, err)
	}
	manifest.Extras[0].Files = setSkillManifestHash(manifest.Extras[0].Files,
		copyRefreshSkill+"/"+copyRefreshRel, specrune.ComputeHash(copyRefreshOld))
	if err := specrune.SaveSkillsManifest(specrune.ProjectSkillsManifestPath(l.root), manifest); err != nil {
		t.Fatal(err)
	}

	out := runUpdate(t, app, "--yes")
	if got := l.read(t, l.abs); got != "mine\n" {
		t.Fatalf("用户改过的副本文件不得被 update 覆盖，实际 %q", got)
	}
	if !strings.Contains(out, copyRefreshRel) || !strings.Contains(out, "skills install --force") {
		t.Fatalf("应点名被保留的副本文件并提示 skills install --force，实际输出:\n%s", out)
	}
	if strings.Contains(out, "刷新副本文件") {
		t.Fatalf("没有文件被刷新时汇总不该出现刷新计数，实际输出:\n%s", out)
	}
	if got := l.read(t, l.shared); got != l.want {
		t.Fatalf("共享根仍应照常升级，实际 %q", got)
	}
}

// TestUpdateBootstrapsLegacySkillCopyBaseline：没有逐文件基线的 v0.13.0 清单，
// 副本等于「覆盖之前的共享根内容」时用它作一次性证据完成刷新并写入基线；
// 副本连旧共享根都对不上时没有证据，保留并提示 --force。
func TestUpdateBootstrapsLegacySkillCopyBaseline(t *testing.T) {
	l, app := seedCopyLanding(t, copyRefreshOld, copyRefreshOld, false)

	runUpdate(t, app, "--yes")
	if got := l.read(t, l.abs); got != l.want {
		t.Fatalf("旧清单经一次性证据引导后应刷新副本，实际 %q", got)
	}
	if got := l.extraBaseline(t); got != specrune.ComputeHash(l.want) {
		t.Fatalf("引导刷新后应写入逐文件基线，实际 %q", got)
	}

	l, app = seedCopyLanding(t, copyRefreshOld, "edited before upgrade\n", false)
	out := runUpdate(t, app, "--yes")
	if got := l.read(t, l.abs); got != "edited before upgrade\n" {
		t.Fatalf("拿不到证据的副本文件不得被覆盖，实际 %q", got)
	}
	if !strings.Contains(out, copyRefreshRel) || !strings.Contains(out, "skills install --force") {
		t.Fatalf("拿不到证据时应点名该文件并提示 skills install --force，实际输出:\n%s", out)
	}
	if got := l.extraBaseline(t); got == specrune.ComputeHash(l.want) {
		t.Fatalf("没刷新的文件不得被记成「已对齐到当前内容」的基线，实际 %q", got)
	}
}

// TestUpdateSkillCopyRefreshDryRunWritesNothing：dry-run 只把计划列入输出，
// 副本、共享根、清单一个字节都不动。
func TestUpdateSkillCopyRefreshDryRunWritesNothing(t *testing.T) {
	l, app := seedCopyLanding(t, copyRefreshOld, copyRefreshOld, true)
	manifestPath := specrune.ProjectSkillsManifestPath(l.root)
	before, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatal(err)
	}

	out := runUpdate(t, app, "--dry-run")
	if !strings.Contains(out, "将刷新复制形态的技能副本 1 个文件") || !strings.Contains(out, copyRefreshRel) {
		t.Fatalf("dry-run 应在计划里列出将刷新的副本文件，实际输出:\n%s", out)
	}
	if got := l.read(t, l.abs); got != copyRefreshOld {
		t.Fatalf("dry-run 不得改写副本，实际 %q", got)
	}
	if got := l.read(t, l.shared); got != copyRefreshOld {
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

// TestUpdateLeavesGlobalSkillCopiesAlone：技能装在 global scope 时，update 只在
// 项目里干活，不碰全局落点的副本，也不改全局清单。
func TestUpdateLeavesGlobalSkillCopiesAlone(t *testing.T) {
	_, app := initProject(t)
	home := isolateSkillsHome(t)
	shared := filepath.Join(home, ".agents", "skills", copyRefreshSkill, filepath.FromSlash(copyRefreshRel))
	abs := filepath.Join(home, ".claude", "skills", copyRefreshSkill, filepath.FromSlash(copyRefreshRel))
	writeCopyRefreshFile(t, shared, copyRefreshOld)
	writeCopyRefreshFile(t, abs, copyRefreshOld)
	manifestPath, err := specrune.SkillsManifestPath(specrune.SkillsScopeGlobal, "")
	if err != nil {
		t.Fatal(err)
	}
	manifest := specrune.SkillsManifest{
		Version: specrune.SkillsManifestVersion,
		Scope:   specrune.SkillsScopeGlobal,
		Files: []specrune.SkillsManifestFile{{
			Path:   copyRefreshSkill + "/" + copyRefreshRel,
			SHA256: specrune.ComputeHash(copyRefreshOld),
		}},
		Extras: []specrune.SkillsExtra{{
			Adapter: "claude",
			Root:    filepath.Join(home, ".claude", "skills"),
			Mode:    specrune.SkillsModeCopy,
			Files: []specrune.SkillsManifestFile{{
				Path:   copyRefreshSkill + "/" + copyRefreshRel,
				SHA256: specrune.ComputeHash(copyRefreshOld),
			}},
		}},
	}
	if err := specrune.SaveSkillsManifest(manifestPath, &manifest); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatal(err)
	}

	out := runUpdate(t, app, "--yes")
	if strings.Contains(out, "刷新") {
		t.Fatalf("scope=global 时 update 不该刷新任何技能副本，实际输出:\n%s", out)
	}
	if raw, err := os.ReadFile(abs); err != nil || string(raw) != copyRefreshOld {
		t.Fatalf("update 不得改写全局落点的副本，实际 %q err=%v", raw, err)
	}
	after, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) {
		t.Fatalf("update 不得改写全局技能清单：\n前 %s\n后 %s", before, after)
	}
}

// TestUpdateRefreshesSkillCopiesInMixedLanding：清单的 mode 只是上次的汇总。
// mixed 落点（一部分技能建了链接、其余复制回退）里的副本同样要刷。
func TestUpdateRefreshesSkillCopiesInMixedLanding(t *testing.T) {
	l, app := seedCopyLanding(t, copyRefreshOld, copyRefreshOld, true)
	setClaudeExtraMode(t, l.root, "mixed")

	out := runUpdate(t, app, "--yes")
	if got := l.read(t, l.abs); got != l.want {
		t.Fatalf("mixed 落点里的副本应被 update 刷新，实际 %q", got)
	}
	if !strings.Contains(out, "已刷新复制形态的技能副本 1 个文件") {
		t.Fatalf("update 应报告刷新的副本文件，实际输出:\n%s", out)
	}
	if mode := claudeExtra(t, l.root).Mode; mode != specrune.SkillsModeCopy {
		t.Fatalf("刷新后清单 mode 应按磁盘形态回到 copy，实际 %q", mode)
	}
}

// TestUpdateLeavesLinkedSkillExtrasAlone：链接形态的落点跟着共享根走，没有
// 副本可刷；update 不因清单里有它而做任何事。
func TestUpdateLeavesLinkedSkillExtrasAlone(t *testing.T) {
	l, app := seedCopyLanding(t, copyRefreshOld, copyRefreshOld, true)
	landing := filepath.Join(l.root, ".claude", "skills")
	// 把全部技能的副本目录换成指向共享根的真实链接（与安装器同样的相对链接）。
	for _, s := range assets.Skills() {
		if s.Rel != "SKILL.md" {
			continue
		}
		target := filepath.Join(landing, s.Name)
		if err := os.RemoveAll(target); err != nil {
			t.Fatal(err)
		}
		link := filepath.Join("..", "..", ".agents", "skills", s.Name)
		if err := os.Symlink(link, target); err != nil {
			t.Skipf("本机不允许创建符号链接，跳过链接形态用例: %v", err)
		}
	}
	manifestPath := specrune.ProjectSkillsManifestPath(l.root)
	manifest, ok, err := specrune.LoadSkillsManifest(manifestPath)
	if err != nil || !ok {
		t.Fatalf("项目技能清单应存在: ok=%v err=%v", ok, err)
	}
	// 真实的链接安装不产生逐文件基线。
	manifest.Extras[0].Mode = specrune.SkillsModeSymlink
	manifest.Extras[0].Files = nil
	if err := specrune.SaveSkillsManifest(manifestPath, manifest); err != nil {
		t.Fatal(err)
	}

	out := runUpdate(t, app, "--yes")
	if strings.Contains(out, "刷新") || strings.Contains(out, "新建") {
		t.Fatalf("链接形态的落点不该被 update 刷新或新建，实际输出:\n%s", out)
	}
	for _, s := range assets.Skills() {
		if s.Rel != "SKILL.md" {
			continue
		}
		info, err := os.Lstat(filepath.Join(landing, s.Name))
		if err != nil || info.Mode()&os.ModeSymlink == 0 {
			t.Fatalf("链接应原样保留: %s err=%v", s.Name, err)
		}
	}
	// 链接跟着共享根走：共享根升级后链接另一头就是新内容。
	if got := l.read(t, l.abs); got != l.want {
		t.Fatalf("链接形态下共享根升级后应读到新内容，实际 %q", got)
	}
	if mode := claudeExtra(t, l.root).Mode; mode != specrune.SkillsModeSymlink {
		t.Fatalf("链接形态落点的清单 mode 应保持 symlink，实际 %q", mode)
	}
}

// TestUpdateKeepsMissingSkillLanding：落点根目录被整个删掉时 update 不重建，
// 告警点名并指向 skills install；清单条目原样保留，共享根照常升级。
func TestUpdateKeepsMissingSkillLanding(t *testing.T) {
	l, app := seedCopyLanding(t, copyRefreshOld, copyRefreshOld, true)
	landing := filepath.Join(l.root, ".claude", "skills")
	if err := os.RemoveAll(landing); err != nil {
		t.Fatal(err)
	}
	before := claudeExtra(t, l.root)

	out := runUpdate(t, app, "--yes")
	if _, err := os.Lstat(landing); !os.IsNotExist(err) {
		t.Fatalf("update 不得重建被删的落点: %v", err)
	}
	if !strings.Contains(out, "不重建") || !strings.Contains(out, "skills install") {
		t.Fatalf("应告警点名被删的落点并指向 skills install，实际输出:\n%s", out)
	}
	if got := l.read(t, l.shared); got != l.want {
		t.Fatalf("落点被删不影响共享根升级，实际 %q", got)
	}
	if after := claudeExtra(t, l.root); !reflect.DeepEqual(after, before) {
		t.Fatalf("落点条目应原样保留：\n前 %#v\n后 %#v", before, after)
	}

	out = runUpdate(t, app, "--dry-run")
	if _, err := os.Lstat(landing); !os.IsNotExist(err) {
		t.Fatalf("dry-run 不得重建落点: %v", err)
	}
	if !strings.Contains(out, "不重建") {
		t.Fatalf("dry-run 同样应告警被删的落点，实际输出:\n%s", out)
	}
}

// TestUpdateDoesNotResurrectDeletedSkillDir：落点在、某个技能目录被删时，
// update 与不带 --force 的 skills install 都不补回（按用户删除处理），告警
// 点名；同一落点里其它副本照常刷新；--force 才重建。
func TestUpdateDoesNotResurrectDeletedSkillDir(t *testing.T) {
	l, app := seedCopyLanding(t, copyRefreshOld, copyRefreshOld, true)
	deleted := filepath.Join(l.root, ".claude", "skills", "specrune-next")
	if err := os.RemoveAll(deleted); err != nil {
		t.Fatal(err)
	}

	out := runUpdate(t, app, "--yes")
	if _, err := os.Lstat(deleted); !os.IsNotExist(err) {
		t.Fatalf("update 不得复活被删的技能目录: %v", err)
	}
	if !strings.Contains(out, "specrune-next") || !strings.Contains(out, "技能目录已被删除") {
		t.Fatalf("应告警点名被删的技能目录，实际输出:\n%s", out)
	}
	if got := l.read(t, l.abs); got != l.want {
		t.Fatalf("同一落点里其它副本应照常刷新，实际 %q", got)
	}
	found := false
	for _, f := range claudeExtra(t, l.root).Files {
		if f.Path == "specrune-next/SKILL.md" {
			found = true
		}
	}
	if !found {
		t.Fatal("被删技能的基线应留在清单里，下次仍认得出它是被删的")
	}

	res := runSkillsJSON(t, app, "skills", "install", "--adapter", "claude", "--scope", "project", "--json")
	if _, err := os.Lstat(deleted); !os.IsNotExist(err) {
		t.Fatalf("不带 --force 的 skills install 不得复活被删的技能目录: %v", err)
	}
	if !containsSub(res.Warnings, "技能目录已被删除") {
		t.Fatalf("skills install 应告警点名被删的技能目录，实际 %v", res.Warnings)
	}
	runSkillsJSON(t, app, "skills", "install", "--adapter", "claude", "--scope", "project", "--force", "--json")
	if _, err := os.Stat(filepath.Join(deleted, "SKILL.md")); err != nil {
		t.Fatalf("--force 应重建被删的技能目录: %v", err)
	}
}

// TestUpdateSkillCopyDryRunPlanMatchesSkillsInstall：共享根和副本一起落后时，
// update --dry-run 与 skills install --dry-run 对同一状态报同样的刷新计划——
// 计划按写出后的共享根判定，不能读成无事可做。
func TestUpdateSkillCopyDryRunPlanMatchesSkillsInstall(t *testing.T) {
	l, app := seedCopyLanding(t, copyRefreshOld, copyRefreshOld, true)

	out := runUpdate(t, app, "--dry-run")
	rel := ".claude/skills/" + copyRefreshSkill + "/" + copyRefreshRel
	if plan := refreshPlan(out); !reflect.DeepEqual(plan, []string{rel}) {
		t.Fatalf("update --dry-run 应计划刷新且只刷新 %s，实际 %v，输出:\n%s", rel, plan, out)
	}
	res := runSkillsJSON(t, app, "skills", "install", "--adapter", "claude", "--scope", "project", "--dry-run", "--json")
	if len(res.Refreshed) != 1 || filepath.ToSlash(res.Refreshed[0]) != filepath.ToSlash(filepath.Join(l.root, filepath.FromSlash(rel))) {
		t.Fatalf("skills install --dry-run 应报同一个刷新计划，实际 %v", res.Refreshed)
	}
	if got := l.read(t, l.abs); got != copyRefreshOld {
		t.Fatalf("两个 dry-run 都不得改写副本，实际 %q", got)
	}
	if got := l.read(t, l.shared); got != copyRefreshOld {
		t.Fatalf("两个 dry-run 都不得改写共享根，实际 %q", got)
	}
}

// TestPendingSkillWritesFollowsWhatUpdateWillWrite：dry-run 的副本刷新计划按
// 「本次将写出的共享根」判定，冲突文件只有 --force 才会被写出，也只在那时
// 进计划。（这条差异在输出里看不见——同一条副本路径两种情况都进计划，
// 区别只在刷新后的内容——所以直接锁函数。）
func TestPendingSkillWritesFollowsWhatUpdateWillWrite(t *testing.T) {
	shared := specrune.SharedSkillDir + "/"
	changes := &specrune.ChangeAnalysis{
		New:        []specrune.FileChange{{RelativePath: shared + "a/SKILL.md", NewContent: "new"}},
		AutoUpdate: []specrune.FileChange{{RelativePath: shared + "b/SKILL.md", NewContent: "auto"}},
		Conflict: []specrune.FileChange{
			{RelativePath: shared + "c/SKILL.md", NewContent: "conflict"},
			{RelativePath: "README.md", NewContent: "not a skill"},
		},
	}
	got := pendingSkillWrites(changes, false)
	if len(got) != 2 || got["a/SKILL.md"] != "new" || got["b/SKILL.md"] != "auto" {
		t.Fatalf("不带 --force 时只应含新增与自动更新的技能文件，实际 %v", got)
	}
	got = pendingSkillWrites(changes, true)
	if len(got) != 3 || got["c/SKILL.md"] != "conflict" {
		t.Fatalf("--force 下冲突的技能文件也会写出，应进计划，实际 %v", got)
	}
	for key := range got {
		if !strings.HasPrefix(key, "a/") && !strings.HasPrefix(key, "b/") && !strings.HasPrefix(key, "c/") {
			t.Fatalf("技能目录之外的文件不该进计划: %q", key)
		}
	}
}

func containsSub(list []string, sub string) bool {
	return slices.ContainsFunc(list, func(s string) bool { return strings.Contains(s, sub) })
}

// TestUpdateCreatesLandingDirForSkillAddedThisRun：上一版没有的技能，update 在
// 共享根新建它时也在额外落点里新建目录；只有新建、没有刷新时同样要在计划与
// 汇总里报告，不能静默。
func TestUpdateCreatesLandingDirForSkillAddedThisRun(t *testing.T) {
	asset := copyRefreshAsset(t)
	l, app := seedCopyLanding(t, asset, asset, true)
	// 抹掉 specrune-next：共享根、副本、主清单哈希、逐文件基线——即「上一版没有
	// 这个技能」。
	skill := "specrune-next"
	if err := os.RemoveAll(filepath.Join(l.root, ".agents", "skills", skill)); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(l.root, ".claude", "skills", skill)); err != nil {
		t.Fatal(err)
	}
	manifestPath := specrune.ProjectSkillsManifestPath(l.root)
	manifest, ok, err := specrune.LoadSkillsManifest(manifestPath)
	if err != nil || !ok {
		t.Fatalf("项目技能清单应存在: ok=%v err=%v", ok, err)
	}
	manifest.Files = slices.DeleteFunc(manifest.Files, func(f specrune.SkillsManifestFile) bool {
		return strings.HasPrefix(f.Path, ".agents/skills/"+skill+"/")
	})
	manifest.Extras[0].Files = slices.DeleteFunc(manifest.Extras[0].Files, func(f specrune.SkillsManifestFile) bool {
		return strings.HasPrefix(f.Path, skill+"/")
	})
	if err := specrune.SaveSkillsManifest(manifestPath, manifest); err != nil {
		t.Fatal(err)
	}

	landingDir := filepath.Join(l.root, ".claude", "skills", skill)
	out := runUpdate(t, app, "--dry-run")
	if !strings.Contains(out, "将新建技能目录 1 个") || !strings.Contains(out, ".claude/skills/"+skill) {
		t.Fatalf("dry-run 应把落点新建列入计划，实际输出:\n%s", out)
	}
	if _, err := os.Lstat(landingDir); !os.IsNotExist(err) {
		t.Fatalf("dry-run 不得新建技能目录: %v", err)
	}

	out = runUpdate(t, app, "--yes")
	if !strings.Contains(out, "已新建技能目录 1 个") || !strings.Contains(out, ".claude/skills/"+skill) {
		t.Fatalf("汇总应报告新建的技能目录，实际输出:\n%s", out)
	}
	if _, err := os.Stat(filepath.Join(landingDir, "SKILL.md")); err != nil {
		t.Fatalf("update 应在额外落点新建本次新增的技能: %v", err)
	}
	// 能建链接的机器上新建的是指向共享根的链接，不记逐文件基线；复制形态才有。
	if info, err := os.Lstat(landingDir); err == nil && info.Mode()&os.ModeSymlink == 0 {
		found := false
		for _, f := range claudeExtra(t, l.root).Files {
			if f.Path == skill+"/SKILL.md" {
				found = true
			}
		}
		if !found {
			t.Fatal("复制形态下新建的技能目录应进入逐文件基线")
		}
	}
	again := runUpdate(t, app, "--dry-run")
	if !strings.Contains(again, "已经是最新的") || strings.Contains(again, "新建") {
		t.Fatalf("收敛后的再次 update 应无事可做，实际输出:\n%s", again)
	}
}

// TestUpdateDoesNotResurrectDeletedSkillLink：链接形态的落点从不记逐文件基线，
// 用户删掉某个技能链接后 update 不得把它装回来（按用户删除告警）。
func TestUpdateDoesNotResurrectDeletedSkillLink(t *testing.T) {
	l, app := seedCopyLanding(t, copyRefreshOld, copyRefreshOld, true)
	landing := filepath.Join(l.root, ".claude", "skills")
	for _, s := range assets.Skills() {
		if s.Rel != "SKILL.md" {
			continue
		}
		target := filepath.Join(landing, s.Name)
		if err := os.RemoveAll(target); err != nil {
			t.Fatal(err)
		}
		link := filepath.Join("..", "..", ".agents", "skills", s.Name)
		if err := os.Symlink(link, target); err != nil {
			t.Skipf("本机不允许创建符号链接，跳过链接形态用例: %v", err)
		}
	}
	manifestPath := specrune.ProjectSkillsManifestPath(l.root)
	manifest, ok, err := specrune.LoadSkillsManifest(manifestPath)
	if err != nil || !ok {
		t.Fatalf("项目技能清单应存在: ok=%v err=%v", ok, err)
	}
	// 真实的链接安装就是这个形态：没有逐文件基线。
	manifest.Extras[0].Mode = specrune.SkillsModeSymlink
	manifest.Extras[0].Files = nil
	if err := specrune.SaveSkillsManifest(manifestPath, manifest); err != nil {
		t.Fatal(err)
	}

	link := filepath.Join(landing, "specrune-next")
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"--dry-run"}, {"--yes"}} {
		out := runUpdate(t, app, args...)
		if _, err := os.Lstat(link); !os.IsNotExist(err) {
			t.Fatalf("update %v 后被删的技能链接不得复活: %v", args, err)
		}
		if !strings.Contains(out, "specrune-next") || !strings.Contains(out, "技能目录已被删除") {
			t.Fatalf("update %v 应告警点名被删的技能链接，实际输出:\n%s", args, out)
		}
	}
}
