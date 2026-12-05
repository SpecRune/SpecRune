package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"specrune/internal/specrune"
)

// init 在 P5 之后只建核心 `.specrune/`；技能安装已移到 `specrune skills`，
// 平台适配已迁到 plugins/。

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
	if _, err := os.Stat(filepath.Join(root, ".specrune", "workflow.md")); err != nil {
		t.Fatalf("init 应建立 .specrune/workflow.md: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, ".agents")); !os.IsNotExist(err) {
		t.Errorf("init 不应再安装技能（.agents 应不存在）")
	}
	for _, dir := range []string{".pi", ".opencode", ".claude", ".codex", ".dsh"} {
		if _, err := os.Stat(filepath.Join(root, dir)); !os.IsNotExist(err) {
			t.Errorf("init 不应再写平台目录 %s", dir)
		}
	}
}

// TestInitNotesLegacyProjectSkills：旧版 init 装过项目技能时，init 不删除它们，
// 但必须提示迁移入口（新模型里技能安装只有一个决策点）。
func TestInitNotesLegacyProjectSkills(t *testing.T) {
	app, root := newInitApp(t)
	legacy := filepath.Join(root, ".agents", "skills", "specrune-next")
	if err := os.MkdirAll(legacy, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(legacy, "SKILL.md"), []byte("legacy"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code := app.Run([]string{"init"}); code != 0 {
		t.Fatalf("退出码 = %d：\nstdout=%s\nstderr=%s", code,
			app.Stdout.(*strings.Builder).String(), app.Stderr.(*strings.Builder).String())
	}
	errOut := app.Stderr.(*strings.Builder).String()
	if !strings.Contains(errOut, "skills migrate") {
		t.Fatalf("旧项目技能应提示迁移命令，stderr:\n%s", errOut)
	}
	if _, err := os.Stat(filepath.Join(legacy, "SKILL.md")); err != nil {
		t.Fatal("init 不得删除旧项目技能")
	}
}

// TestInitSurvivesCorruptSkillsManifest：清单存在但读不懂时不能把 nil 当清单
// 解引用；init 仍应成功，并给出可行动的提示。
func TestInitSurvivesCorruptSkillsManifest(t *testing.T) {
	app, root := newInitApp(t)
	path := specrune.ProjectSkillsManifestPath(root)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code := app.Run([]string{"init"}); code != 0 {
		t.Fatalf("退出码 = %d：\nstdout=%s\nstderr=%s", code,
			app.Stdout.(*strings.Builder).String(), app.Stderr.(*strings.Builder).String())
	}
	if !strings.Contains(app.Stderr.(*strings.Builder).String(), "项目技能清单无法读取") {
		t.Fatalf("应提示技能清单无法读取，stderr:\n%s", app.Stderr.(*strings.Builder).String())
	}
}

// TestInitWarnsWhenProjectDisabledMarkerExists：init 初始化后项目仍处于禁用
// 状态时必须明确提示「删除标记才激活」，且不擅自删除用户的标记文件。
func TestInitWarnsWhenProjectDisabledMarkerExists(t *testing.T) {
	app, root := newInitApp(t)
	marker := filepath.Join(root, specrune.FileProjectDisabled)
	if err := os.WriteFile(marker, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if code := app.Run([]string{"init"}); code != 0 {
		t.Fatalf("退出码 = %d：\nstdout=%s\nstderr=%s", code,
			app.Stdout.(*strings.Builder).String(), app.Stderr.(*strings.Builder).String())
	}
	errOut := app.Stderr.(*strings.Builder).String()
	for _, want := range []string{"仍处于禁用状态", specrune.FileProjectDisabled, "删除"} {
		if !strings.Contains(errOut, want) {
			t.Errorf("init 提示应含 %q，stderr:\n%s", want, errOut)
		}
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatal("init 不得擅自删除禁用标记")
	}
}

// TestInitFromNpxCacheOnlyHints：从 npx 临时目录运行 init 不再被拒绝。启动器
// 已在命令之前把副本落成全局安装（SPECRUNE_NPX_BOOTSTRAP 记录结果）；绕过启动器
// 直接执行临时目录里的二进制时，init 照常建核心，只在 stderr 留一行提示。
func TestInitFromNpxCacheOnlyHints(t *testing.T) {
	old := runningFromNpxCache
	runningFromNpxCache = func() bool { return true }
	t.Cleanup(func() { runningFromNpxCache = old })

	app, root := newInitApp(t)
	if code := app.Run([]string{"init"}); code != 0 {
		t.Fatalf("退出码 = %d：\nstdout=%s\nstderr=%s", code,
			app.Stdout.(*strings.Builder).String(), app.Stderr.(*strings.Builder).String())
	}
	if _, err := os.Stat(filepath.Join(root, ".specrune", "workflow.md")); err != nil {
		t.Fatalf("npx 运行的 init 应照常建立核心: %v", err)
	}
	errOut := app.Stderr.(*strings.Builder).String()
	if !strings.Contains(errOut, "npx") || !strings.Contains(errOut, "npm i -g specrune") {
		t.Fatalf("绕过启动器时应提示先全局安装，stderr:\n%s", errOut)
	}

	// 启动器已经说过：不重复提示。
	t.Setenv(specrune.NpxBootstrapEnv, "installed")
	app, _ = newInitApp(t)
	if code := app.Run([]string{"init"}); code != 0 {
		t.Fatalf("退出码 = %d：\nstdout=%s\nstderr=%s", code,
			app.Stdout.(*strings.Builder).String(), app.Stderr.(*strings.Builder).String())
	}
	if out := app.Stderr.(*strings.Builder).String(); strings.Contains(out, "npx") {
		t.Fatalf("启动器已提示过时 init 不应重复，stderr:\n%s", out)
	}

	// --json：stdout 仍是单个 JSON 文档，提示只在 stderr。
	t.Setenv(specrune.NpxBootstrapEnv, "")
	app, _ = newInitApp(t)
	if code := app.Run([]string{"init", "--json"}); code != 0 {
		t.Fatalf("退出码 = %d：\nstdout=%s\nstderr=%s", code,
			app.Stdout.(*strings.Builder).String(), app.Stderr.(*strings.Builder).String())
	}
	out := app.Stdout.(*strings.Builder).String()
	if !json.Valid([]byte(out)) || strings.Contains(out, "npx") {
		t.Fatalf("--json 的 stdout 应是单个 JSON 文档且不含提示：\n%s", out)
	}
	if out := app.Stderr.(*strings.Builder).String(); !strings.Contains(out, "npx") {
		t.Fatalf("--json 下提示仍应进 stderr，stderr:\n%s", out)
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
// 「重设身份」时保持原样，也不重新写平台文件。一屏预览改身份走的就是这条
// （OverwriteDeveloper 只豁免 `.developer` 一个文件）。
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
	if err := app.runInit(root, specrune.InitParams{Developer: "bob", OverwriteDeveloper: true},
		false, nil, initOutputOptions{}); err != nil {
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
