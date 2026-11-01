package specrune

import (
	"path/filepath"
	"strings"
	"testing"
)

// 本文件的守护对象：平台装配判据是**我方痕迹**，不是 ConfigDir 存在
// （req:backend/storage-guidelines#platform-detection）。
//
// 误判方向决定了断言的写法：判成「已装」的代价是一次不可逆的污染（update 会在
// 别人的目录里建目录、写配置），判成「未装」的代价只是一次显式 init。所以空目录、
// 只有他人内容的目录都必须**不认领**。

// platformTreesUnderTest 是本工具四个仓库内平台目录加共享根。这是一个测试侧的清单：
// 它断言的是「产物里不该出现哪几棵树」，不是分发判据——分发判据仍只在注册表里。
var platformTreesUnderTest = []string{".claude", ".opencode", ".pi", ".codex", ".agents"}

// TestEmptyRepoClaimsNoPlatform：完全没有平台目录的仓库，update 不得认领任何平台。
//
// 这是用户报告的主诉：一次误跑就在别人仓库里铺满宿主配置。
func TestEmptyRepoClaimsNoPlatform(t *testing.T) {
	root := t.TempDir()
	configured := ConfiguredPlatforms(root)
	for _, dir := range platformTreesUnderTest {
		id := PlatformOfTemplate(dir + "/x")
		if id == "" {
			id = dir
		}
		if configured[id] {
			t.Errorf("空仓库不应认领 %s（键 %q），实际 %v", dir, id, configured)
		}
	}
	if configured[PlatformShared] {
		t.Errorf("没有任何平台痕迹时共享技能不应被认领，实际 %v", configured)
	}
}

// TestEmptyRepoTemplateSetHasNoPlatformPaths：模板集合不含任何平台路径，
// 于是 update 既不会写这些文件，也不会连目录一起建出来。
func TestEmptyRepoTemplateSetHasNoPlatformPaths(t *testing.T) {
	root := t.TempDir()
	set := UpdateTemplateSet(root)
	for p := range set {
		for _, dir := range platformTreesUnderTest {
			if p == dir || strings.HasPrefix(p, dir+"/") {
				t.Errorf("空仓库的模板集合不得含平台路径 %s", p)
			}
		}
	}
	// 断言非空：模板集合本身不该坍缩（config.yaml / workflow.md / gitignore 恒在）。
	if len(set) == 0 {
		t.Fatal("模板集合不应为空")
	}
}

// TestEmptyRepoAnalysisHasNoNewPlatformFiles 走完整的 update 判定路径：
// 分析结果里不得出现任何判 New（要写盘）的平台文件。
func TestEmptyRepoAnalysisHasNoNewPlatformFiles(t *testing.T) {
	root := t.TempDir()
	set := UpdateTemplateSet(root)
	analysis, err := AnalyzeChanges(root, TemplateHashes{}, set, nil)
	if err != nil {
		t.Fatal(err)
	}
	isPlatformPath := func(p string) bool {
		for _, dir := range platformTreesUnderTest {
			if p == dir || strings.HasPrefix(p, dir+"/") {
				return true
			}
		}
		return false
	}
	for _, c := range analysis.New {
		if isPlatformPath(c.RelativePath) {
			t.Errorf("空仓库不应把平台文件判为 New：%s", c.RelativePath)
		}
	}
	for _, c := range analysis.AutoUpdate {
		if isPlatformPath(c.RelativePath) {
			t.Errorf("空仓库不应把平台文件判为 AutoUpdate：%s", c.RelativePath)
		}
	}
	// 目录本身也不该被建出来：分析不写盘，这里顺手锁住「模板集合里没有它」。
	for _, dir := range platformTreesUnderTest {
		if fileExists(filepath.Join(root, dir)) {
			t.Errorf("分析过程不得创建 %s", dir)
		}
	}
}

// TestManifestKeyWithoutMarkerStillClaims：清单是最精确的依据，痕迹判据是它的补充
// 而不是替代——磁盘痕迹缺失的旧项目仍须被认领，否则缺失文件永远补不回来。
func TestManifestKeyWithoutMarkerStillClaims(t *testing.T) {
	root := t.TempDir()
	key := ".opencode/plugins/specrune.ts"
	if err := SaveHashes(root, TemplateHashes{key: ComputeHash("old")}); err != nil {
		t.Fatal(err)
	}
	if fileExists(filepath.Join(root, filepath.FromSlash(key))) {
		t.Fatal("前置条件失败：磁盘上不该有痕迹")
	}
	configured := ConfiguredPlatforms(root)
	if !configured["opencode"] {
		t.Fatalf("清单有键时应认领 opencode，实际 %v", configured)
	}
	if !configured[PlatformShared] {
		t.Fatalf("认领了平台就应连带认领共享技能，实际 %v", configured)
	}
	if _, ok := UpdateTemplateSet(root)[key]; !ok {
		t.Fatal("清单有键的平台模板仍应进模板集合")
	}
}

// TestForeignContentDoesNotClaimPlatform：目录里全是别人的东西时视为未装配。
// 四平台各一例，覆盖各自最容易撞上的那种他人内容。
func TestForeignContentDoesNotClaimPlatform(t *testing.T) {
	cases := []struct {
		platform string
		files    map[string]string
	}{
		{"claude", map[string]string{
			".claude/rules.md":      "user rules",
			".claude/commands/x.md": "user command",
		}},
		{"opencode", map[string]string{
			".opencode/agents/mine.md":         "user agent",
			".opencode/commands/specrune/x.md": "user's own dir, same name",
		}},
		{"pi", map[string]string{
			".pi/agents/mine.md":   "user agent",
			".pi/prompts/mine.md":  "user prompt",
			".pi/settings.json":    `{"extensions":["./extensions/mine.ts"]}`,
			".pi/themes/dark.json": "{}",
		}},
		{"codex", map[string]string{
			".codex/agents/mine.toml": "user agent",
			".codex/hooks.json":       `{"hooks":{"SessionStart":[{"hooks":[{"type":"command","command":"my-hook"}]}]}}`,
		}},
	}
	for _, tc := range cases {
		t.Run(tc.platform, func(t *testing.T) {
			root := t.TempDir()
			for rel, content := range tc.files {
				writeFile(t, filepath.Join(root, filepath.FromSlash(rel)), content)
			}
			if configured := ConfiguredPlatforms(root); configured[tc.platform] {
				t.Fatalf("只有他人内容时不应认领 %s，实际 %v", tc.platform, configured)
			}
		})
	}
}

// TestMarkerClaimsPlatform：每种痕迹单独存在就足以认领（四平台）。痕迹的具体
// 组合覆盖在各 adapter 自己的测试里，这里锁的是「认领之后 update 真的会补齐」。
func TestMarkerClaimsPlatform(t *testing.T) {
	cases := []struct {
		platform string
		file     string
		content  string
	}{
		{"claude", ".claude/commands/specrune-start.md", "# command"},
		{"opencode", ".opencode/plugins/specrune.ts", "export const x = 1"},
		{"pi", ".pi/extensions/specrune/index.ts", "export const x = 1"},
		{"codex", ".codex/hooks.json", `{"hooks":{"SessionStart":[{"hooks":[{"type":"command","command":"specrune codex-hook"}]}]}}`},
	}
	for _, tc := range cases {
		t.Run(tc.platform, func(t *testing.T) {
			root := t.TempDir()
			writeFile(t, filepath.Join(root, filepath.FromSlash(tc.file)), tc.content)
			configured := ConfiguredPlatforms(root)
			if !configured[tc.platform] {
				t.Fatalf("痕迹存在时应认领 %s，实际 %v", tc.platform, configured)
			}
			if !configured[PlatformShared] {
				t.Fatalf("认领了平台就应连带认领共享技能，实际 %v", configured)
			}
			claimed := 0
			for p := range UpdateTemplateSet(root) {
				if PlatformOfTemplate(p) == tc.platform {
					claimed++
				}
			}
			if claimed == 0 {
				t.Fatalf("%s 被认领后模板集合里应含它的模板", tc.platform)
			}
		})
	}
}
