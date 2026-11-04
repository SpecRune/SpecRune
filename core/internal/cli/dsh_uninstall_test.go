package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"specrune/internal/specrune"
)

// DSH 安装已迁到独立插件包，但旧安装的清理仍要保留一个弃用窗口。
// 本用例铺出旧版 init --dsh 的落位（项目内 .dsh/ + 清单键 + 家目录 profile
// managed 块 + 中立目录），走完整 uninstall 流程后两端都清干净。
//
// HOME 必须换掉（同 specrune 侧测试的理由）：本用例跑在 DSH 宿主内时真实
// ~/.dsh 就在环境里，不隔离等于对真实 profile 做卸载演练。
func TestUninstallScrubsDshProfile(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home) // Windows 下 os.UserHomeDir 的来源
	t.Setenv("DSH_PROFILE", "")
	// DSH 宿主还会导出 DSH_HOME（数据根）：不清掉的话 profile 落进宿主
	// 实际的根，下面按 HOME/.dsh 断言的路径全部扑空。
	t.Setenv("DSH_HOME", "")
	app, root := newInitApp(t)
	t.Setenv(envAllowDirtyUninstall, "1")

	// 先建一个正常的 core-only 项目，再补上旧 DSH 的清单键与文件。
	if err := app.cmdInit(nil); err != nil {
		t.Fatalf("cmdInit: %v", err)
	}
	legacyKeys := []string{
		".dsh/plugin.js",
		".dsh/agents/specrune-implement.md",
		".dsh/agents/specrune-check.md",
		".dsh/agents/specrune-research.md",
	}
	for _, rel := range legacyKeys {
		abs := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(abs, []byte("// legacy dsh asset\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	hashes := specrune.LoadHashes(root)
	for _, k := range legacyKeys {
		hashes[k] = "stale"
	}
	if err := specrune.SaveHashes(root, hashes); err != nil {
		t.Fatal(err)
	}

	// 旧版 profile 受管块 + 中立目录（用户自有条目放在块前，卸载后必须保留）。
	profile := filepath.Join(home, ".dsh", "profiles", "desktop", "cordis.patch.yml")
	if err := os.MkdirAll(filepath.Dir(profile), 0o755); err != nil {
		t.Fatal(err)
	}
	const block = "# --- specrune managed（删除下面这条 insert 即可卸载）---\n" +
		"- insert:\n    - id: specrune\n      name: \"/old/.dsh/specrune/plugin.js\"\n      config: {}\n" +
		"# --- end specrune managed ---\n"
	userEntry := "- id: mine\n  name: \"my-own-loader\"\n"
	if err := os.WriteFile(profile, []byte(userEntry+block), 0o644); err != nil {
		t.Fatal(err)
	}
	neutral := filepath.Join(home, ".dsh", "specrune")
	if err := os.MkdirAll(filepath.Join(neutral, "agents"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(neutral, "plugin.js"), []byte("// legacy\n"), 0o644); err != nil {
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
	if _, err := os.Stat(neutral); !os.IsNotExist(err) {
		t.Fatal("旧中立目录应随 uninstall 整目录删除")
	}
	if _, err := os.Stat(filepath.Join(root, ".dsh")); !os.IsNotExist(err) {
		t.Fatal("仓库内 .dsh/ 应随 uninstall 移除")
	}
	if _, err := os.Stat(filepath.Join(root, specrune.DirWorkflow)); !os.IsNotExist(err) {
		t.Fatal(".specrune/ 应随 uninstall 移除")
	}
	if !strings.Contains(out.String(), "已擦除家目录受管块") {
		t.Fatalf("卸载输出应汇报家目录擦除（降级可观测），实际：\n%s", out.String())
	}
}
