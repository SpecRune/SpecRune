package ui

import (
	"strings"
	"testing"
)

// stripANSI 剥离 ANSI 转义序列：阵列/药丸测试只关心格形与文本，
// 剥离后断言可读且对色值不脆弱。
func stripANSI(s string) string {
	var b strings.Builder
	inSeq := false
	for _, r := range s {
		switch {
		case inSeq:
			if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' {
				inSeq = false
			}
		case r == 0x1b:
			inSeq = true
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// TestItems：子任务阵列（1 ■ = 1 项）与边界（req:cli-contract#cli-style-guard：0/非整/满/越界锁死）。
func TestItems(t *testing.T) {
	e := NewEnvWith(nil, false, true, true)
	tests := []struct {
		done, total int
		want        string
	}{
		{0, 5, "□□□□□ 0/5"},
		{2, 5, "■■□□□ 2/5"},
		{5, 5, "■■■■■ 5/5"},
		{7, 5, "■■■■■ 5/5"}, // done 越界钳到 total，不展示溢出格
		{3, 0, ""},          // 无子任务
		{3, -2, ""},
	}
	for _, tt := range tests {
		if got := stripANSI(e.Items(tt.done, tt.total)); got != tt.want {
			t.Errorf("Items(%d,%d) = %q, want %q", tt.done, tt.total, got, tt.want)
		}
	}
}

// TestItemsCellColors：完成单元落成功色、待办单元落弱化色。
func TestItemsCellColors(t *testing.T) {
	e := NewEnvWith(nil, true, true, true)
	got := e.Items(2, 5)
	if strings.Count(got, "\x1b[38;2;86;197;150m■") != 2 {
		t.Errorf("完成单元应为成功色 ■×2: %q", got)
	}
	if strings.Count(got, "\x1b[2;38;2;139;147;158m□") != 3 {
		t.Errorf("待办单元应为弱化色 □×3: %q", got)
	}
}

// TestStatusPill：三态药丸的符号与语义色绑定，未知状态弱化。
// ASCII 符号档断言行形（好写好读），styled 档断言同色渲染。
func TestStatusPill(t *testing.T) {
	e := NewEnvWith(nil, false, false, true)
	cases := map[string]string{
		"planning":    "o planning",
		"in_progress": "* in_progress",
		"completed":   "+ completed",
		"unknown":     "unknown",
	}
	for status, want := range cases {
		if got := stripANSI(e.StatusPill(status, 0)); got != want {
			t.Errorf("StatusPill(%q) = %q, want %q", status, got, want)
		}
	}
	// 定宽：补齐发生在着色前，剥离后列宽可见（width 是标签段自身宽度，
	// 不含图标与前导空格）。
	if got := stripANSI(e.StatusPill("planning", 12)); got != "o planning    " {
		t.Errorf("定宽药丸 = %q", got)
	}
	// styled 档符号与标签同色（直接断言 token 返回值：出口链路的降采样
	// 由库按真实 writer 决定，不属本断言范围）。
	eStyled := NewEnvWith(nil, true, true, true)
	pill := eStyled.StatusPill("completed", 0)
	if !strings.Contains(pill, "✓ completed\x1b[m") || !strings.HasPrefix(pill, "\x1b[38;2;") {
		t.Errorf("药丸应整段同色: %q", pill)
	}
}
