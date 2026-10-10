package ui

import (
	"strings"
	"testing"
)

// 帮助页视觉叠加的守护测试（req:cli-contract#cli-interaction-style：内容逐字不变，样式只叠加）。

const sampleHelp = `specrune task — 任务全生命周期管理

用法:
  specrune task <子命令> [参数]

通用参数:
  task list [--mine] [--status S] [--all] [--json]
  task set-base-branch <任务> <分支>  设置任务基线分支
  task rename <任务> <新slug> [--dry-run]
  set-base-branch 不是选项，不该被误染
  [-f|--force] [-s|--skip-all] 全部覆盖/全部跳过
`

// TestStyleHelpContentUnchanged：叠加样式后剥离 ANSI 必须与原文逐字一致
// （含对齐空格）——req:cli-contract#cli-self-discovery-contract 帮助契约的机器表达。
func TestStyleHelpContentUnchanged(t *testing.T) {
	e := NewEnvWith(nil, true, true, true)
	if got := stripANSI(e.StyleHelp(sampleHelp)); got != sampleHelp {
		t.Fatalf("样式叠加改变了帮助内容:\n--- got ---\n%q\n--- want ---\n%q", got, sampleHelp)
	}
}

// TestStyleHelpSectionHeadersBold：无缩进的「节标题:」整行 bold，
// 缩进行不受影响。
func TestStyleHelpSectionHeadersBold(t *testing.T) {
	e := NewEnvWith(nil, true, true, true)
	styled := e.StyleHelp(sampleHelp)
	for _, header := range []string{"用法:", "通用参数:"} {
		if !strings.Contains(styled, "\x1b[1m"+header+"\x1b[m") {
			t.Errorf("节标题 %q 应整行 bold", header)
		}
	}
	if strings.Contains(styled, "\x1b[1m  task list") {
		t.Error("缩进条目行不应被当节标题加粗")
	}
}

// TestStyleHelpOptionTokensMuted：行内选项 token 落 muted，且不误伤
// 正文里的连字符词（set-base-branch、新slug）。
func TestStyleHelpOptionTokensMuted(t *testing.T) {
	e := NewEnvWith(nil, true, true, true)
	styled := e.StyleHelp(sampleHelp)
	for _, token := range []string{"--mine", "--status", "--json", "--dry-run", "-f", "--force"} {
		if !strings.Contains(styled, e.Muted(token)) {
			t.Errorf("选项 token %q 应为 muted", token)
		}
	}
	if strings.Contains(styled, e.Muted("-branch")) {
		t.Error("set-base-branch 的 -branch 不应被当成选项 token")
	}
	if strings.Contains(styled, e.Muted("-run")) {
		t.Error("--dry-run 的 -run 不应被二次切分")
	}
	// 剥离后正文完好（已在 TestStyleHelpContentUnchanged 全文锁过，这里
	// 单点复查最容易出错的连字符词）。
	if !strings.Contains(stripANSI(styled), "set-base-branch <任务> <分支>") {
		t.Error("剥离样式后连字符词应完好")
	}
}
