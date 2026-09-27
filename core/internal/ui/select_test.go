package ui

import (
	"strings"
	"testing"
)

// TestParseChoice：单选输入的解析规则（随组件统一迁自
// internal/cli/prompt_test.go）：回车取默认、序号 1..n、选项值全匹配
// （大小写不敏感）；解析不了返回 -1。
func TestParseChoice(t *testing.T) {
	items := []Option{
		{Label: "覆盖", Value: "overwrite"},
		{Label: "跳过", Value: "skip"},
		{Label: "生成副本", Value: "create-new"},
	}
	cases := []struct {
		line       string
		defaultIdx int
		want       int
	}{
		{line: "", defaultIdx: 1, want: 1},            // 回车 = 默认
		{line: "\n", defaultIdx: 0, want: 0},          // 换行也算回车
		{line: "  \n", defaultIdx: 2, want: 2},        // 空白 = 回车
		{line: "1", defaultIdx: 1, want: 0},           // 序号从 1 起
		{line: "3\n", defaultIdx: 0, want: 2},         // 序号带换行
		{line: "skip", defaultIdx: 0, want: 1},        // 选项值直输
		{line: "OVERWRITE\n", defaultIdx: 0, want: 0}, // 值匹配大小写不敏感
		{line: "0", defaultIdx: 0, want: -1},          // 序号越界（下）
		{line: "4", defaultIdx: 0, want: -1},          // 序号越界（上）
		{line: "abc", defaultIdx: 0, want: -1},        // 无匹配
	}
	for _, tc := range cases {
		if got := ParseChoice(tc.line, items, tc.defaultIdx); got != tc.want {
			t.Errorf("ParseChoice(%q, default=%d) = %d, 期望 %d", tc.line, tc.defaultIdx, got, tc.want)
		}
	}
}

// TestSelectNonInteractiveReturnsMinusOne：非终端 stdin（管道/测试注入）
// 不做任何输出、直接返回 -1——绝不挂住等输入（§20.2 安全兜底）。
func TestSelectNonInteractiveReturnsMinusOne(t *testing.T) {
	var out strings.Builder
	e := NewEnvWith(&out, true, true, true)
	got := e.Select(strings.NewReader("1\n"), "选一个：", []Option{{Label: "a", Value: "a"}}, 0)
	if got != -1 {
		t.Errorf("非交互 Select = %d, 期望 -1", got)
	}
	if out.Len() != 0 {
		t.Errorf("非交互 Select 不应产生输出，得到 %q", out.String())
	}
}

// TestSelectEmptyItemsReturnsMinusOne：空选项表直接返回 -1，不打印空菜单。
func TestSelectEmptyItemsReturnsMinusOne(t *testing.T) {
	var out strings.Builder
	e := NewEnvWith(&out, true, true, true)
	if got := e.Select(strings.NewReader(""), "选一个：", nil, 0); got != -1 {
		t.Errorf("空选项表 Select = %d, 期望 -1", got)
	}
}

// TestCheckboxEmptyItems：空选项表返回 (nil, nil)，不进 raw 模式。
func TestCheckboxEmptyItems(t *testing.T) {
	e := NewEnvWith(&strings.Builder{}, true, true, true)
	picked, err := e.Checkbox(nil, "标题", nil)
	if err != nil || picked != nil {
		t.Errorf("空选项表 Checkbox = (%v, %v), 期望 (nil, nil)", picked, err)
	}
}
