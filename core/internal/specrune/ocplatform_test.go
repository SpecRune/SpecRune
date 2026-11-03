package specrune

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"specrune/internal/specrune/assets"
	"specrune/internal/specrune/ocplatform"
)

// =============================================================================
// OpenCode v2 平台安装
// =============================================================================

// initOpencode 在临时目录里以 opencode 平台初始化一个项目。
func initOpencode(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	if _, err := InitProject(root, InitParams{Developer: "alice", Platform: "opencode"}); err != nil {
		t.Fatalf("初始化失败: %v", err)
	}
	return root
}

func TestInitOpencodeWritesPlugin(t *testing.T) {
	root := initOpencode(t)

	abs := filepath.Join(root, filepath.FromSlash(ocplatform.PluginRelPath))
	raw, err := os.ReadFile(abs)
	if err != nil {
		t.Fatalf("插件未落盘: %v", err)
	}
	if string(raw) != ocplatform.PluginSource() {
		t.Fatal("插件内容应与内嵌源码逐字节一致")
	}

	// 模板表是 update / uninstall 判断「这个路径归不归我们」的依据，
	// 与安装产物漂移会让两个方向都出错。
	tpl, ok := PlatformTemplates()[ocplatform.PluginRelPath]
	if !ok || tpl != ocplatform.PluginSource() {
		t.Fatal("PlatformTemplates 必须包含插件路径且内容一致")
	}
	if got := PlatformOfTemplate(ocplatform.PluginRelPath); got != "opencode" {
		t.Fatalf("PlatformOfTemplate = %q, want opencode", got)
	}
	if !IsManagedPath(ocplatform.PluginRelPath) {
		t.Fatal("插件路径必须被识别为受管路径")
	}
}

// TestInitOpencodeLandsSharedSkillsOnce 锁定「OpenCode 不再单独拷一份技能」：
// 技能只落共享根 `.agents/skills`，`.opencode/skills` 必须不被创建——那边的
// 发现优先级更高，副本一旦存在就会压过共享根里的新内容。
func TestInitOpencodeLandsSharedSkillsOnce(t *testing.T) {
	root := initOpencode(t)

	for _, s := range assets.Skills() {
		rel := SharedSkillDir + "/" + s.Name + "/" + s.Rel
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("技能文件未落盘 %s: %v", rel, err)
		}
		if string(raw) != s.Content {
			t.Fatalf("%s 内容应与内嵌资产一致", rel)
		}
	}
	if _, err := os.Stat(filepath.Join(root, ".opencode/skills")); !os.IsNotExist(err) {
		t.Fatal(".opencode/skills 不应再被创建")
	}
}

func TestInitOpencodeIsIdempotent(t *testing.T) {
	root := initOpencode(t)

	rec := NewWriteRecorder()
	res, err := InstallOpencodePlatform(root, false, rec)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Updated) != 0 || len(res.Created) != 0 {
		t.Fatalf("重复安装应跳过而不是重写，得到 %+v", res)
	}
	// 跳过集合必须恰好等于全部安装产物：多一个说明有文件没被首次安装认领，
	// 少一个说明重复安装在偷偷重写。
	want := map[string]bool{}
	for p := range PlatformTemplates() {
		if PlatformOfTemplate(p) == "opencode" {
			want[p] = true
		}
	}
	got := map[string]bool{}
	for _, p := range res.Skipped {
		got[p] = true
	}
	if len(got) != len(want) {
		t.Fatalf("skipped 数量 = %d, want %d\n多余: %v\n缺失: %v",
			len(got), len(want), diffKeys(got, want), diffKeys(want, got))
	}
	for p := range want {
		if !got[p] {
			t.Fatalf("skipped 缺少 %s", p)
		}
	}

	// force 才允许覆盖：这是「本工具生成的文件」，与用户文件不同。
	res, err = InstallOpencodePlatform(root, true, rec)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Updated) != len(want) {
		t.Fatalf("force 更新应记 Updated 全部 %d 项，得到 %d 项", len(want), len(res.Updated))
	}
}

// diffKeys 返回在 a 里但不在 b 里的键。
func diffKeys(a, b map[string]bool) []string {
	var out []string
	for k := range a {
		if !b[k] {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}

// TestOpencodeSkippedFilesRespectOwnership 锁定认领门禁：跳过分支只在磁盘内容
// 与本次模板逐字节一致时认领；改过的文件不得重记哈希（那会把改动刷成 update
// 的基线，让后续 update 静默覆盖）。
func TestOpencodeSkippedFilesRespectOwnership(t *testing.T) {
	root := initOpencode(t)
	writeFile(t, filepath.Join(root, filepath.FromSlash(ocplatform.PluginRelPath)), "user patched plugin")

	rec := NewWriteRecorder()
	if _, err := InstallOpencodePlatform(root, false, rec); err != nil {
		t.Fatal(err)
	}
	if rec.Tracked()[ocplatform.PluginRelPath] {
		t.Error("改过的插件不得在跳过分支被认领")
	}
	agent := ocplatform.AgentDir + "/" + ocplatform.Agents()[0].Name
	if !rec.Tracked()[agent] {
		t.Error("未改动的跳过分支仍应认领（保留所有权）")
	}
	if got := readFile(t, filepath.Join(root, filepath.FromSlash(ocplatform.PluginRelPath))); got != "user patched plugin" {
		t.Error("跳过分支不得改动磁盘")
	}
}

func TestConfiguredPlatformsDetectsOpencode(t *testing.T) {
	root := initOpencode(t)

	configured := ConfiguredPlatforms(root)
	if !configured["opencode"] {
		t.Fatalf("应探测到 opencode 平台，得到 %v", configured)
	}
	// 共享技能不属于任何单一平台，但只要装了平台就该随它一起纳入更新。
	if !configured[PlatformShared] {
		t.Fatalf("装了 opencode 时共享技能也应被视为已配置，得到 %v", configured)
	}
	if configured["pi"] {
		t.Fatalf("OpenCode-only 项目不应误报装了 Pi，得到 %v", configured)
	}
	// update 对每个模板都会问 configured[PlatformOfTemplate(p)]：共享技能必须
	// 在这条真实路径上被判为已配置，否则 OpenCode-only 项目永远收不到技能更新。
	for _, s := range assets.Skills() {
		p := SharedSkillDir + "/" + s.Name + "/" + s.Rel
		if !configured[PlatformOfTemplate(p)] {
			t.Fatalf("OpenCode-only 项目未认领共享技能路径 %s", p)
		}
	}
	// 判据是析取：清单条目 **或** 平台上留有我方痕迹（req:backend/storage-guidelines#platform-detection）。
	// 只看清单曾让「清单缺一条」等于「平台没装」，连带把该平台的模板整批排除，
	// 缺失文件永远补不回来。裸目录不是痕迹——这里刻意只建目录、不落插件。
	empty := t.TempDir()
	if err := os.MkdirAll(filepath.Join(empty, ocplatform.PlatformDir, "plugins"), 0o755); err != nil {
		t.Fatal(err)
	}
	if ConfiguredPlatforms(empty)["opencode"] {
		t.Fatal("只有 .opencode/ 目录、没有插件本体时不应判定为已装配")
	}
	// 别人自建的代理与命令同样不是我们的痕迹。
	userOwned := t.TempDir()
	for _, rel := range []string{ocplatform.AgentDir + "/mine.md", ocplatform.CommandDir + "/mine.md"} {
		writeFile(t, filepath.Join(userOwned, filepath.FromSlash(rel)), "mine")
	}
	if ConfiguredPlatforms(userOwned)["opencode"] {
		t.Fatal("只有用户自建内容时不应判定为已装配")
	}
	if ConfiguredPlatforms(t.TempDir())["opencode"] {
		t.Fatal("空仓库不应判定为已装配")
	}
}

func TestInitPlatformNoneStillWorks(t *testing.T) {
	root := t.TempDir()
	if _, err := InitProject(root, InitParams{Developer: "alice", Platform: "none"}); err != nil {
		t.Fatalf("platform=none 应继续可用: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(ocplatform.PluginRelPath))); !os.IsNotExist(err) {
		t.Fatal("platform=none 不应落任何平台文件")
	}
	if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(SharedSkillDir))); !os.IsNotExist(err) {
		t.Fatal("platform=none 不应落共享技能")
	}
}

// =============================================================================
// 多平台选择（Platforms）
// =============================================================================

func TestInitPlatformsMultiSelect(t *testing.T) {
	root := t.TempDir()
	if _, err := InitProject(root, InitParams{Developer: "alice", Platforms: []string{"pi", "opencode"}}); err != nil {
		t.Fatalf("多平台初始化失败: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, ".pi")); err != nil {
		t.Errorf(".pi 未落盘: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(ocplatform.PluginRelPath))); err != nil {
		t.Errorf(".opencode 插件未落盘: %v", err)
	}
}

func TestInitPlatformsValidation(t *testing.T) {
	// 显式空列表是合法输入：只建核心（`.specrune/` 与 `.agents/skills`），
	// 不装任何平台适配。nil 仍保留旧的单选默认（pi），两条路径不能合并。
	t.Run("空列表只建核心", func(t *testing.T) {
		root := t.TempDir()
		if _, err := InitProject(root, InitParams{Developer: "alice", Platforms: []string{}}); err != nil {
			t.Fatalf("显式空平台列表应合法: %v", err)
		}
		if _, err := os.Stat(filepath.Join(root, DirWorkflow)); err != nil {
			t.Fatalf(".specrune/ 未创建: %v", err)
		}
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(SharedSkillDir))); err != nil {
			t.Fatalf(".agents/skills 未创建: %v", err)
		}
		for _, p := range Platforms() {
			if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(p.ConfigDir()))); !os.IsNotExist(err) {
				t.Fatalf("显式空平台列表不应落 %s/", p.ConfigDir())
			}
		}
	})
	t.Run("none 混排报错", func(t *testing.T) {
		_, err := InitProject(t.TempDir(), InitParams{Developer: "alice", Platforms: []string{"none", "pi"}})
		if err == nil || !strings.Contains(err.Error(), "none 只能单独出现") {
			t.Fatalf("err = %v，期望「none 只能单独出现」", err)
		}
	})
}
