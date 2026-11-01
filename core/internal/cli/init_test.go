package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"specrune/internal/specrune"
)

// 本文件覆盖 init 的平台选择入口：--pi/--opencode 多选、--platform 存量
// 单选、两者冲突、非交互裸跑报错。交互勾选框本身需要真终端，不在这里测
// （pickPlatforms 只在 isTerminal 通过后才会被调用）。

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
		wantPi    bool
		wantOC    bool
		wantCodex bool
	}{
		{name: "--opencode 只装 opencode", args: []string{"--opencode"}, wantOC: true},
		{name: "--pi 只装 pi", args: []string{"--pi"}, wantPi: true},
		{name: "--pi --opencode 都装", args: []string{"--pi", "--opencode"}, wantPi: true, wantOC: true},
		{name: "--platform opencode 存量单选", args: []string{"--platform", "opencode"}, wantOC: true},
		{name: "--codex 只装 codex", args: []string{"--codex"}, wantCodex: true},
		{name: "--platform codex 单选", args: []string{"--platform", "codex"}, wantCodex: true},
		{name: "三个平台一起装", args: []string{"--pi", "--opencode", "--codex"}, wantPi: true, wantOC: true, wantCodex: true},
		{name: "--platform none 跳过", args: []string{"--platform", "none"}},
		{
			name:    "旗标与 --platform 冲突",
			args:    []string{"--pi", "--platform", "opencode"},
			wantErr: "不能同时给",
		},
		{
			name:    "非交互裸跑报错",
			args:    nil,
			wantErr: "非交互环境下必须显式选择平台",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			app, root := newInitApp(t)
			err := app.cmdInit(tc.args)

			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("err = %v，期望包含 %q", err, tc.wantErr)
				}
				// 报错必须发生在写盘之前：非交互裸跑失败后不该留下半成品。
				if _, statErr := filepath.Glob(filepath.Join(root, ".specrune")); statErr == nil {
					if _, e := statPath(filepath.Join(root, ".specrune")); e == nil {
						t.Fatal("选择失败时不应写入 .specrune/")
					}
				}
				return
			}
			if err != nil {
				t.Fatalf("cmdInit 失败: %v", err)
			}
			// 用 os.Stat 而不是 statPath：后者返回 IsDir()，对文件恒为 false。
			_, piErr := os.Stat(filepath.Join(root, piExt))
			if got := piErr == nil; got != tc.wantPi {
				t.Errorf(".pi 安装状态 = %v，期望 %v", got, tc.wantPi)
			}
			_, ocErr := os.Stat(filepath.Join(root, ocPlugin))
			if got := ocErr == nil; got != tc.wantOC {
				t.Errorf(".opencode 插件安装状态 = %v，期望 %v", got, tc.wantOC)
			}
			_, codexErr := os.Stat(filepath.Join(root, ".codex", "hooks.json"))
			if got := codexErr == nil; got != tc.wantCodex {
				t.Errorf(".codex hooks 安装状态 = %v，期望 %v", got, tc.wantCodex)
			}
		})
	}
}
