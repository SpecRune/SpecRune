package specrune

// fork 追加装配面的断言。中立目录文件清单由 dshplatform_install_test.go 的
// dshNeutralRels 覆盖，这里只补上游没有的两个面：profile 的 panel 挂载行、
// 卸载时对 fork 资产的擦除。

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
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
