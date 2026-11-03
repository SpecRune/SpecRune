package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"specrune/internal/specrune"
)

// 本文件覆盖 init 的平台选择入口：--pi 多选、--platform 存量单选、
// 两者冲突、非交互裸跑报错，以及 OpenCode 迁移后的弃用指引。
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
		wantGuide bool
		wantPi    bool
		wantCodex bool
	}{
		{name: "--pi 只装 pi", args: []string{"--pi"}, wantPi: true},
		{name: "--platform pi 存量单选", args: []string{"--platform", "pi"}, wantPi: true},
		{name: "--codex 只装 codex", args: []string{"--codex"}, wantCodex: true},
		{name: "--platform codex 单选", args: []string{"--platform", "codex"}, wantCodex: true},
		{name: "--platform none 跳过", args: []string{"--platform", "none"}},
		{
			name:      "--opencode 只打印安装指引",
			args:      []string{"--opencode"},
			wantCode:  2,
			wantGuide: true,
		},
		{
			name:      "--platform opencode 也只打印指引",
			args:      []string{"--platform", "opencode"},
			wantCode:  2,
			wantGuide: true,
		},
		{
			name:      "--pi --opencode 不写盘，先提示迁移",
			args:      []string{"--pi", "--opencode"},
			wantCode:  2,
			wantGuide: true,
		},
		{
			name:     "旗标与 --platform 冲突",
			args:     []string{"--pi", "--platform", "opencode"},
			wantErr:  "不能同时给",
			wantCode: 2,
		},
		{
			name:     "非交互裸跑报错",
			args:     nil,
			wantErr:  "非交互环境下必须显式选择平台",
			wantCode: 1,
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
			if tc.wantGuide {
				if !strings.Contains(out, "npx specrune-opencode install") {
					t.Fatalf("弃用路径必须打印安装指引：\n%s", out)
				}
				if _, e := os.Stat(filepath.Join(root, ".opencode")); !os.IsNotExist(e) {
					t.Fatal("弃用路径不得写 .opencode/")
				}
				return
			}
			// 用 os.Stat 而不是 statPath：后者返回 IsDir()，对文件恒为 false。
			_, piErr := os.Stat(filepath.Join(root, piExt))
			if got := piErr == nil; got != tc.wantPi {
				t.Errorf(".pi 安装状态 = %v，期望 %v", got, tc.wantPi)
			}
			_, ocErr := os.Stat(filepath.Join(root, ocPlugin))
			if ocErr == nil {
				t.Error("init 不应再写项目级 OpenCode 插件")
			}
			_, codexErr := os.Stat(filepath.Join(root, ".codex", "hooks.json"))
			if got := codexErr == nil; got != tc.wantCodex {
				t.Errorf(".codex hooks 安装状态 = %v，期望 %v", got, tc.wantCodex)
			}
		})
	}
}
