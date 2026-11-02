package specrune

// fork 追加装配面的断言。中立目录文件清单由 dshplatform_install_test.go 的
// dshNeutralRels 覆盖，这里只补上游没有的两个面：profile 的 panel 挂载行、
// 卸载时对 fork 资产的擦除。

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"specrune/internal/specrune/dshplatform"
)

// TestDshProfileMountsPanel：profile 块除宿主桥外还要挂面板包。
func TestDshProfileMountsPanel(t *testing.T) {
	repoRoot, _ := newDshTestEnv(t)
	if _, err := InstallDshPlatform(repoRoot, false, NewWriteRecorder()); err != nil {
		t.Fatalf("InstallDshPlatform: %v", err)
	}
	raw, err := os.ReadFile(DshProfilePath())
	if err != nil {
		t.Fatalf("读 profile patch: %v", err)
	}
	if !strings.Contains(string(raw), `name: "specrune-panel"`) {
		t.Fatal("profile patch 未挂面板包")
	}
}

// TestDshUninstallScrubsForkAssets：卸载要把根 package.json、locale、panel
// 一并擦掉，不能留下半个包让 client-modules 认成损坏包。
func TestDshUninstallScrubsForkAssets(t *testing.T) {
	repoRoot, home := newDshTestEnv(t)
	if _, err := InstallDshPlatform(repoRoot, false, NewWriteRecorder()); err != nil {
		t.Fatalf("InstallDshPlatform: %v", err)
	}
	if _, failed := ScrubHomeManagedFiles(); len(failed) > 0 {
		t.Fatalf("ScrubHomeManagedFiles 失败项: %v", failed)
	}
	root := filepath.Join(home, ".dsh", "specrune")
	for _, rel := range []string{"package.json", "locale", "panel"} {
		if _, err := os.Stat(filepath.Join(root, rel)); !os.IsNotExist(err) {
			t.Fatalf("卸载后 %s 应不存在", rel)
		}
	}
}

// TestDshNeutralFilesCoverPluginImports：装配清单必须覆盖 plugin.js 的每个
// 相对导入。
//
// 判例（2026-11-03）：把定位链与面板跟随拆成独立模块后，plugin.js 加了
// `from "./locate.js"`，但 dshNeutralFiles 与 embed 声明都没跟上——init --dsh
// 铺出来的插件 import 直接断。市场实装形态（node_modules 里整套文件）不经过
// 装配清单，所以只在铺装形态暴露。
//
// 断言直接对着 plugin.js 的 import 走，新增模块自动纳入检查，不必再手工维护
// 一份文件清单。
func TestDshNeutralFilesCoverPluginImports(t *testing.T) {
	src := dshplatform.PluginSource()
	re := regexp.MustCompile(`from\s+"\./([^"]+)"`)
	matches := re.FindAllStringSubmatch(src, -1)
	if len(matches) == 0 {
		t.Fatal("plugin.js 里没找到相对导入——正则失效或插件结构变了")
	}
	files := dshNeutralFiles()
	for _, m := range matches {
		name := m[1]
		if _, ok := files[name]; !ok {
			t.Fatalf("plugin.js 导入 %q，但装配清单里没有它（中立目录形态会 import 失败）", name)
		}
	}
}
