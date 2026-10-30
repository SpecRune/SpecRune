package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"specrune/internal/trellis"
)

// 10-16 ScrubDshProfile 接线的 CLI 层验收：临时目录 init --dsh 装好两端
// （仓库内 .dsh/ + 家目录 profile managed 块），走完整 uninstall 流程后
// profile 受管块被擦除、块外用户内容逐字保留、仓库内平台目录移除。
//
// HOME 必须换掉（同 trellis 侧 newDshTestEnv 的理由）：本用例跑在 DSH 宿主
// 内时真实 ~/.dsh 就在环境里，不隔离等于对真实 profile 做卸载演练。
func TestUninstallScrubsDshProfile(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home) // Windows 下 os.UserHomeDir 的来源
	t.Setenv("DSH_PROFILE", "")
	// DSH 宿主还会导出 DSH_HOME（数据根）：不清掉的话 profile 落进宿主
	// 实际的根，下面按 HOME/.dsh 断言的路径全部扑空。
	t.Setenv("DSH_HOME", "")
	app, root := newInitApp(t)
	t.Setenv("TRELLIS_ALLOW_DIRTY_UNINSTALL", "1")

	if err := app.cmdInit([]string{"--dsh"}); err != nil {
		t.Fatalf("cmdInit --dsh: %v", err)
	}
	profile := filepath.Join(home, ".dsh", "profiles", "desktop", "cordis.patch.yml")
	raw, err := os.ReadFile(profile)
	if err != nil {
		t.Fatalf("init 后 profile patch 应已创建: %v", err)
	}

	// 块前注入用户自有条目：卸载后必须逐字保留。
	userEntry := "- id: mine\n  name: \"my-own-loader\"\n"
	if err := os.WriteFile(profile, []byte(userEntry+string(raw)), 0o644); err != nil {
		t.Fatal(err)
	}

	var out strings.Builder
	app.Stdout = &out
	if err := app.cmdUninstall([]string{"--yes"}); err != nil {
		t.Fatalf("cmdUninstall: %v", err)
	}

	after, err := os.ReadFile(profile)
	if err != nil {
		t.Fatalf("profile 不应被整体删除（还有用户条目）: %v", err)
	}
	if !strings.HasPrefix(string(after), userEntry) {
		t.Fatalf("块外用户条目未逐字保留：\n%q", string(after))
	}
	if strings.Contains(string(after), "specrune managed") {
		t.Fatalf("受管块未擦净：\n%q", string(after))
	}
	if _, err := os.Stat(filepath.Join(root, ".dsh")); !os.IsNotExist(err) {
		t.Fatal("仓库内 .dsh/ 应随 uninstall 移除")
	}
	if _, err := os.Stat(filepath.Join(root, trellis.DirWorkflow)); !os.IsNotExist(err) {
		t.Fatal(".specrune/ 应随 uninstall 移除")
	}
	if !strings.Contains(out.String(), "已擦除家目录受管块") {
		t.Fatalf("卸载输出应汇报家目录擦除（降级可观测），实际：\n%s", out.String())
	}
}
