package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"specrune/internal/specrune"
)

// init 在 P5 之后只建核心：`.specrune/` 与 `.agents/skills`。平台适配已迁到
// plugins/，init 不再识别任何平台旗标，也不弹平台勾选。

func newInitApp(t *testing.T) (*App, string) {
	t.Helper()
	t.Setenv(specrune.EnvDeveloper, "alice")
	root := t.TempDir()
	return &App{
		Version: "0.1.0",
		Stdout:  &strings.Builder{},
		Stderr:  &strings.Builder{},
		Stdin:   strings.NewReader(""), // 非终端：走非交互分支
		Cwd:     root,
	}, root
}

func TestInitCreatesCoreOnly(t *testing.T) {
	app, root := newInitApp(t)
	if code := app.Run([]string{"init"}); code != 0 {
		t.Fatalf("退出码 = %d：\nstdout=%s\nstderr=%s", code,
			app.Stdout.(*strings.Builder).String(), app.Stderr.(*strings.Builder).String())
	}
	for _, rel := range []string{".specrune/workflow.md", ".agents/skills"} {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel))); err != nil {
			t.Fatalf("init 应建立 %s: %v", rel, err)
		}
	}
	for _, dir := range []string{".pi", ".opencode", ".claude", ".codex", ".dsh"} {
		if _, err := os.Stat(filepath.Join(root, dir)); !os.IsNotExist(err) {
			t.Errorf("init 不应再写平台目录 %s", dir)
		}
	}
}

func TestInitHelpHasNoPlatformFlags(t *testing.T) {
	app, _ := newInitApp(t)
	if code := app.Run([]string{"init", "--help"}); code != 0 {
		t.Fatal(code)
	}
	out := app.Stdout.(*strings.Builder).String()
	for _, banned := range []string{"--platform", "--pi", "--opencode", "--claude", "--codex", "--dsh"} {
		if strings.Contains(out, banned) {
			t.Errorf("init 帮助仍提到已删除的平台旗标 %s:\n%s", banned, out)
		}
	}
	for _, want := range []string{"npm i -g specrune-opencode", "specrune-opencode install", "npm i -g specrune-pi", "specrune-pi install"} {
		if !strings.Contains(out, want) {
			t.Errorf("init 帮助应给出插件全局安装指引（缺 %s）", want)
		}
	}
}

// TestInitRejectsRemovedPlatformFlags：平台旗标已删除，但 parseArgs 会静默吞
// 未知旗标。若不再单独拒绝，`init --opencode` 会退出 0 并建出 core-only 项目，
// 脚本以为宿主集成装好了。这里钉住「退出码 2 + 安装指引 + 不写盘」。
func TestInitRejectsRemovedPlatformFlags(t *testing.T) {
	cases := [][]string{
		{"--pi"},
		{"--opencode"},
		{"--claude"},
		{"--codex"},
		{"--dsh"},
		{"--platform", "opencode"},
		{"--platform=pi"},
	}
	for _, args := range cases {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			app, root := newInitApp(t)
			full := append([]string{"init"}, args...)
			if code := app.Run(full); code != 2 {
				t.Fatalf("退出码 = %d，期望 2（用法错误）：\nstdout=%s\nstderr=%s", code,
					app.Stdout.(*strings.Builder).String(), app.Stderr.(*strings.Builder).String())
			}
			out := app.Stdout.(*strings.Builder).String() + app.Stderr.(*strings.Builder).String()
			if !strings.Contains(out, "npx specrune-<host> install") {
				t.Errorf("报错应给出插件安装指引：\n%s", out)
			}
			if _, err := os.Stat(filepath.Join(root, ".specrune")); !os.IsNotExist(err) {
				t.Error("被拒绝的 init 不得写盘")
			}
		})
	}
}

// TestReinitDeveloperKeepsLegacyManifestKeys：旧项目清单里残留的平台键在
// 「重设身份」时保持原样，也不重新写平台文件。
func TestReinitDeveloperKeepsLegacyManifestKeys(t *testing.T) {
	app, root := newInitApp(t)
	app.Stdin = strings.NewReader("bob\n")
	hashes := specrune.LoadHashes(root)
	hashes[".dsh/plugin.js"] = "stale"
	hashes[".claude/settings.json"] = "stale"
	hashes[".codex/hooks.json"] = "stale"
	if err := specrune.SaveHashes(root, hashes); err != nil {
		t.Fatal(err)
	}
	if err := app.reinitAddDeveloper(root); err != nil {
		t.Fatalf("旧项目重设开发者身份不应失败：%v", err)
	}
	got := specrune.LoadHashes(root)
	for _, key := range []string{".dsh/plugin.js", ".claude/settings.json", ".codex/hooks.json"} {
		if got[key] != "stale" {
			t.Errorf("重设身份不应摘掉旧清单键 %s", key)
		}
	}
	for _, dir := range []string{".dsh", ".claude", ".codex"} {
		if _, err := os.Stat(filepath.Join(root, dir)); !os.IsNotExist(err) {
			t.Errorf("重设身份不得写项目 %s/", dir)
		}
	}
}
