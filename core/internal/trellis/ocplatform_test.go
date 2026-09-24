package trellis

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"specrune/internal/trellis/ocplatform"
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

func TestConfiguredPlatformsDetectsOpencode(t *testing.T) {
	root := initOpencode(t)

	configured := ConfiguredPlatforms(root)
	if !configured["opencode"] {
		t.Fatalf("应探测到 opencode 平台，得到 %v", configured)
	}
	// 判据是清单条目而不是目录存在：用户手工 mkdir 的目录不算我们装的。
	empty := t.TempDir()
	if err := os.MkdirAll(filepath.Join(empty, ocplatform.PlatformDir, "plugins"), 0o755); err != nil {
		t.Fatal(err)
	}
	if ConfiguredPlatforms(empty)["opencode"] {
		t.Fatal("只有目录而没有清单条目时不应判定为已装配")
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
	// 空列表是调用方的编程错误：静默变成「什么都不装」会把错误藏到
	// 用户发现仓库没被宿主加载的那天。
	t.Run("空列表报错", func(t *testing.T) {
		_, err := InitProject(t.TempDir(), InitParams{Developer: "alice", Platforms: []string{}})
		if err == nil || !strings.Contains(err.Error(), "平台列表为空") {
			t.Fatalf("err = %v，期望「平台列表为空」", err)
		}
	})
	t.Run("none 混排报错", func(t *testing.T) {
		_, err := InitProject(t.TempDir(), InitParams{Developer: "alice", Platforms: []string{"none", "pi"}})
		if err == nil || !strings.Contains(err.Error(), "none 只能单独出现") {
			t.Fatalf("err = %v，期望「none 只能单独出现」", err)
		}
	})
}
