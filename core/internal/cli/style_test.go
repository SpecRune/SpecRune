package cli

// 视觉层的降级回归（req:cli-contract#cli-style-guard 守护机制）。
//
// ui 包单测锁定样式引擎本身；本文件锁定的是 **cli 链路**：真实命令在
// 非交互输出（测试注入的 buffer 即非 TTY）下必须零 ANSI，帮助页样式
// 叠加不得改动 req:cli-contract#cli-self-discovery-contract 契约文本。交互样式需要真终端，沿用 init_test.go
// 顶部约定不在这里测。

import (
	"bytes"
	"strings"
	"testing"

	"charm.land/lipgloss/v2"

	"specrune/internal/ui"
)

// TestPipedOutputHasNoANSI：关键子命令在重定向下输出零 ESC 序列（req:cli-contract#cli-interaction-style 降
// 级矩阵硬要求）。覆盖首批评测面：根帮助、task create/list/current、
// init 完成反馈，以及错误路径（stderr 也不得漏转义）。
func TestPipedOutputHasNoANSI(t *testing.T) {
	app, _, _ := newGapTestApp(t)

	steps := []struct {
		name string
		run  func() error
	}{
		{"task create", func() error {
			return app.cmdTask([]string{"create", "样式", "--slug", "ansi", "--description", "d", "--no-start"})
		}},
		{"task list", func() error { return app.cmdTask([]string{"list"}) }},
		// 无活跃任务时 current 返回 silentExit（退出码 1 是正常结果，
		// 不是失败）；这里只验证输出零 ANSI。
		{"task current --source", func() error { _ = app.cmdTask([]string{"current", "--source"}); return nil }},
		{"task help", func() error { return app.cmdTask([]string{"help"}) }},
		{"根帮助", func() error { app.printHelp(); return nil }},
		// 错误行走 Run 层统一的 uiErr().ERR() 出口，验证 stderr 零转义。
		{"未知子命令（错误路径）", func() error { app.Run([]string{"task", "record"}); return nil }},
	}
	for _, s := range steps {
		t.Run(s.name, func(t *testing.T) {
			if err := s.run(); err != nil {
				t.Fatalf("%s: %v", s.name, err)
			}
			for name, w := range map[string]string{
				"stdout": app.Stdout.(*strings.Builder).String(),
				"stderr": app.Stderr.(*strings.Builder).String(),
			} {
				if strings.Contains(w, "\x1b") {
					t.Errorf("%s 的 %s 混入 ANSI 转义序列:\n%q", s.name, name, w)
				}
			}
		})
	}
}

// TestNoColorDisablesANSI：NO_COLOR 置位时整条链路零 ANSI（层级由缩进、
// 符号形状、字重承载——样式引擎在降级档根本不渲染，无转义可漏）。
func TestNoColorDisablesANSI(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	app, _, _ := newGapTestApp(t)

	if err := app.cmdTask([]string{"create", "无色", "--slug", "nocolor", "--description", "d", "--no-start"}); err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := app.cmdTask([]string{"list"}); err != nil {
		t.Fatalf("list: %v", err)
	}
	app.printHelp()
	for name, w := range map[string]string{
		"stdout": app.Stdout.(*strings.Builder).String(),
		"stderr": app.Stderr.(*strings.Builder).String(),
	} {
		if strings.Contains(w, "\x1b") {
			t.Errorf("NO_COLOR 下 %s 混入 ANSI 转义序列:\n%q", name, w)
		}
	}
}

// TestJSONPathNeverTouchesStyle 已并入 json_style_test.go 的 jsonCheckpoints
// 表（锚点 `task.go:taskCreate#1`），R5 要求不与表驱动重叠。
//
// 并入而不是并存的理由：**本条旧断言在默认环境下是空转的**。它没设
// CLICOLOR_FORCE，而测试的 Stdout 是 buffer（非 TTY），`ui.resolve` 因此给
// styled=false —— 样式层在降级档压根不渲染。于是即使 `--json` 分支漏了
// `return`、走进 `a.ui().OK(...)`，输出里也不会有 `\x1b`，这条照样全绿。
// 表里那行用 `CLICOLOR_FORCE=1` + `COLORTERM=truecolor` 强推 styled 档，
// 同一命令、断言更严（stderr 一并查、stdout 必须恰是一个 JSON 值）。
// 见 json_style_test.go 的 TestStyledPathIsObservable——它专防这种空转。

// TestRootHelpStylingKeepsContent：根帮助样式叠加的守护——styled 输出
// 剥离 ANSI 后必须与 rootHelpText 逐字节一致（req:cli-contract#cli-self-discovery-contract 文本逐字不变）。
// 与 help_test.go 的口径不同：那里验证覆盖度，这里验证「内容零漂移」。
func TestRootHelpStylingKeepsContent(t *testing.T) {
	styled := ui.NewEnvWith(nil, true, true, true).StyleHelp(rootHelpText)
	if got := stripANSI(styled); got != rootHelpText {
		t.Fatalf("根帮助样式叠加改变了文本内容:\n--- got ---\n%q\n--- want ---\n%q", got, rootHelpText)
	}
	// 样式确实存在（防止测试空转：剥离相等 + 无样式 = 样式器没生效）。
	if !strings.Contains(styled, "\x1b[1m用法:") {
		t.Error("节标题未加 bold，样式器疑似未生效")
	}
}

// TestStyledHelpFallsBackOnDumbTerminal：TERM=dumb 时帮助整块素面，
// 无任何转义序列（req:cli-contract#cli-interaction-style 降级矩阵：dumb 终端零 ANSI）。
func TestStyledHelpFallsBackOnDumbTerminal(t *testing.T) {
	t.Setenv("TERM", "dumb")
	app := newHelpApp(t)
	app.printHelp()
	out := app.Stdout.(*bytes.Buffer).String()
	if strings.Contains(out, "\x1b") {
		t.Errorf("TERM=dumb 下帮助混入 ANSI:\n%q", out[:min(200, len(out))])
	}
	if !strings.Contains(out, "specrune — spec-driven workflow") {
		t.Error("降级档帮助内容缺失")
	}
}

// 编译期锚点：cli 与 ui 共享同一 lipgloss 版本（req:engineering#dependency-selection 唯一样式依赖），
// 防止将来有人绕过 ui 直接引第二套样式库。
var _ = lipgloss.NewStyle
