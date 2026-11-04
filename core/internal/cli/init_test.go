package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"specrune/internal/specrune"
)

// 本文件覆盖 init 的平台选择入口：--platform 存量单选、旗标冲突、无平台旗标
// 只建核心，以及 OpenCode / Pi / DSH / Claude / Codex 迁移后的弃用指引。
// 交互勾选框本身需要真终端，不在这里测（pickPlatforms 只在 isTerminal 通过后才会被调用）。

func newInitApp(t *testing.T) (*App, string) {
	t.Helper()
	t.Setenv(specrune.EnvDeveloper, "alice") // 开发者身份与平台选择正交，固定住
	root := t.TempDir()
	return &App{
		Version: "0.1.0",
		Stdout:  &strings.Builder{},
		Stderr:  &strings.Builder{},
		Stdin:   strings.NewReader(""), // 非终端：走非交互分支
		Cwd:     root,
	}, root
}

func TestInitPlatformSelection(t *testing.T) {
	piExt := filepath.Join(".pi", "settings.json")
	ocPlugin := filepath.Join(".opencode", "plugins", "specrune.ts")

	cases := []struct {
		name      string
		args      []string
		wantErr   string // 空 = 期望成功
		wantCode  int    // 仅 wantErr 为空或弃用指引时检查
		wantGuide string // 非空 = 期望只打印该安装指引并退出 2
		wantPi    bool
		wantCodex bool
		// wantCoreOnly 表示成功路径不装任何宿主平台。
		wantCoreOnly bool
		// noSkills 对应 `--platform none`：显式跳过连共享技能也不落。
		noSkills bool
	}{
		{
			name:      "--pi 只打印安装指引",
			args:      []string{"--pi"},
			wantCode:  2,
			wantGuide: "npx specrune-pi install",
		},
		{
			name:      "--platform pi 也只打印指引",
			args:      []string{"--platform", "pi"},
			wantCode:  2,
			wantGuide: "npx specrune-pi install",
		},
		{
			name:      "--codex 只打印安装指引",
			args:      []string{"--codex"},
			wantCode:  2,
			wantGuide: "npx specrune-codex install",
		},
		{
			name:      "--platform codex 也只打印指引",
			args:      []string{"--platform", "codex"},
			wantCode:  2,
			wantGuide: "npx specrune-codex install",
		},
		{name: "--platform none 跳过", args: []string{"--platform", "none"}, noSkills: true},
		{
			name:      "--opencode 只打印安装指引",
			args:      []string{"--opencode"},
			wantCode:  2,
			wantGuide: "npx specrune-opencode install",
		},
		{
			name:      "--platform opencode 也只打印指引",
			args:      []string{"--platform", "opencode"},
			wantCode:  2,
			wantGuide: "npx specrune-opencode install",
		},
		{
			name:      "--dsh 只打印安装指引",
			args:      []string{"--dsh"},
			wantCode:  2,
			wantGuide: "npx specrune-dsh install",
		},
		{
			name:      "--platform dsh 也只打印指引",
			args:      []string{"--platform", "dsh"},
			wantCode:  2,
			wantGuide: "npx specrune-dsh install",
		},
		{
			name:      "--claude 只打印安装指引",
			args:      []string{"--claude"},
			wantCode:  2,
			wantGuide: "npx specrune-claude install",
		},
		{
			name:      "--platform claude 也只打印指引",
			args:      []string{"--platform", "claude"},
			wantCode:  2,
			wantGuide: "npx specrune-claude install",
		},
		{
			name:      "--pi --opencode 不写盘，先提示 OpenCode 迁移",
			args:      []string{"--pi", "--opencode"},
			wantCode:  2,
			wantGuide: "npx specrune-opencode install",
		},
		{
			name:     "旗标与 --platform 冲突",
			args:     []string{"--pi", "--platform", "opencode"},
			wantErr:  "不能同时给",
			wantCode: 2,
		},
		{
			name:         "非交互裸跑只建核心",
			args:         nil,
			wantCode:     0,
			wantCoreOnly: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			app, root := newInitApp(t)
			code := app.Run(append([]string{"init"}, tc.args...))
			out := app.Stdout.(*strings.Builder).String()
			diag := app.Stderr.(*strings.Builder).String()

			if tc.wantErr != "" {
				if code != tc.wantCode {
					t.Fatalf("退出码 = %d，期望 %d：\nstdout=%s\nstderr=%s", code, tc.wantCode, out, diag)
				}
				if !strings.Contains(out+diag, tc.wantErr) {
					t.Fatalf("输出未包含 %q：\nstdout=%s\nstderr=%s", tc.wantErr, out, diag)
				}
				// 报错必须发生在写盘之前：失败后不该留下半成品。
				if _, e := os.Stat(filepath.Join(root, ".specrune")); e == nil {
					t.Fatal("选择失败时不应写入 .specrune/")
				}
				return
			}

			if code != tc.wantCode {
				t.Fatalf("退出码 = %d，期望 %d：\nstdout=%s\nstderr=%s", code, tc.wantCode, out, app.Stderr)
			}
			if tc.wantGuide != "" {
				if !strings.Contains(out, tc.wantGuide) {
					t.Fatalf("弃用路径必须打印安装指引（%s）：\n%s", tc.wantGuide, out)
				}
				if _, e := os.Stat(filepath.Join(root, ".pi")); !os.IsNotExist(e) {
					t.Fatal("弃用路径不得写 .pi/")
				}
				if _, e := os.Stat(filepath.Join(root, ".opencode")); !os.IsNotExist(e) {
					t.Fatal("弃用路径不得写 .opencode/")
				}
				if _, e := os.Stat(filepath.Join(root, ".dsh")); !os.IsNotExist(e) {
					t.Fatal("弃用路径不得写 .dsh/")
				}
				if _, e := os.Stat(filepath.Join(root, ".claude")); !os.IsNotExist(e) {
					t.Fatal("弃用路径不得写 .claude/")
				}
				if _, e := os.Stat(filepath.Join(root, ".codex")); !os.IsNotExist(e) {
					t.Fatal("弃用路径不得写 .codex/")
				}
				if _, e := os.Stat(filepath.Join(root, ".specrune")); !os.IsNotExist(e) {
					t.Fatal("弃用路径不得写 .specrune/")
				}
				return
			}
			if _, e := os.Stat(filepath.Join(root, ".specrune")); e != nil {
				t.Fatalf("成功路径必须建立 .specrune/：%v", e)
			}
			if !tc.noSkills {
				if _, e := os.Stat(filepath.Join(root, ".agents", "skills")); e != nil {
					t.Fatalf("成功路径必须建立 .agents/skills：%v", e)
				}
			}
			// 用 os.Stat 而不是 statPath：后者返回 IsDir()，对文件恒为 false。
			_, piErr := os.Stat(filepath.Join(root, piExt))
			if got := piErr == nil; got != tc.wantPi {
				t.Errorf(".pi 安装状态 = %v，期望 %v", got, tc.wantPi)
			}
			if _, ocErr := os.Stat(filepath.Join(root, ocPlugin)); ocErr == nil {
				t.Error("init 不应再写项目级 OpenCode 插件")
			}
			_, codexErr := os.Stat(filepath.Join(root, ".codex", "hooks.json"))
			if got := codexErr == nil; got != tc.wantCodex {
				t.Errorf(".codex hooks 安装状态 = %v，期望 %v", got, tc.wantCodex)
			}
			if tc.wantCoreOnly {
				if _, e := os.Stat(filepath.Join(root, ".pi")); !os.IsNotExist(e) {
					t.Error("core-only 不得写 .pi/")
				}
				if _, e := os.Stat(filepath.Join(root, ".codex")); !os.IsNotExist(e) {
					t.Error("core-only 不得写 .codex/")
				}
				if _, e := os.Stat(filepath.Join(root, ".claude")); !os.IsNotExist(e) {
					t.Error("core-only 不得写 .claude/")
				}
			}
		})
	}
}

// TestReinitDeveloperSkipsDsh：旧项目的清单里仍留着 dsh 键时，重设开发者身份
// 不能把 dsh 带回 registry Install——那条路径现在只返回弃用错误，会让整个重设
// 失败（P3c 前的行为是重装成功）。
func TestReinitDeveloperSkipsDsh(t *testing.T) {
	app, root := newInitApp(t)
	app.Stdin = strings.NewReader("bob\n") // reinitAddDeveloper 无条件询问名字
	hashes := specrune.LoadHashes(root)
	hashes[".dsh/plugin.js"] = "stale"
	if err := specrune.SaveHashes(root, hashes); err != nil {
		t.Fatal(err)
	}
	if err := app.reinitAddDeveloper(root); err != nil {
		t.Fatalf("旧 dsh 项目重设开发者身份不应失败：%v", err)
	}
	// 旧清单键保持原样（不被重设身份顺手删掉），也不重新铺项目文件。
	if !specrune.ConfiguredPlatforms(root)["dsh"] {
		t.Error("重设身份不应摘掉旧 dsh 清单键")
	}
	if _, err := os.Stat(filepath.Join(root, ".dsh")); !os.IsNotExist(err) {
		t.Error("重设身份不得写项目 .dsh/")
	}
}

// TestReinitDeveloperSkipsClaude：旧项目的清单里仍留着 claude 键时，重设开发者
// 身份不能把已迁移的项目级 Claude 文件再写回来——那会与全局安装重复挂 hook。
func TestReinitDeveloperSkipsClaude(t *testing.T) {
	app, root := newInitApp(t)
	app.Stdin = strings.NewReader("bob\n")
	hashes := specrune.LoadHashes(root)
	hashes[".claude/settings.json"] = "stale"
	if err := specrune.SaveHashes(root, hashes); err != nil {
		t.Fatal(err)
	}
	if err := app.reinitAddDeveloper(root); err != nil {
		t.Fatalf("旧 claude 项目重设开发者身份不应失败：%v", err)
	}
	if !specrune.ConfiguredPlatforms(root)["claude"] {
		t.Error("重设身份不应摘掉旧 claude 清单键")
	}
	if _, err := os.Stat(filepath.Join(root, ".claude")); !os.IsNotExist(err) {
		t.Error("重设身份不得写项目 .claude/")
	}
}

// TestReinitDeveloperSkipsCodex：旧项目的清单里仍留着 codex 键时，重设开发者
// 身份不能把已迁移的项目级 Codex 文件再写回来——那会与项目插件重复定义子代理。
func TestReinitDeveloperSkipsCodex(t *testing.T) {
	app, root := newInitApp(t)
	app.Stdin = strings.NewReader("bob\n")
	hashes := specrune.LoadHashes(root)
	hashes[".codex/hooks.json"] = "stale"
	if err := specrune.SaveHashes(root, hashes); err != nil {
		t.Fatal(err)
	}
	if err := app.reinitAddDeveloper(root); err != nil {
		t.Fatalf("旧 codex 项目重设开发者身份不应失败：%v", err)
	}
	if !specrune.ConfiguredPlatforms(root)["codex"] {
		t.Error("重设身份不应摘掉旧 codex 清单键")
	}
	if _, err := os.Stat(filepath.Join(root, ".codex")); !os.IsNotExist(err) {
		t.Error("重设身份不得写项目 .codex/")
	}
}
