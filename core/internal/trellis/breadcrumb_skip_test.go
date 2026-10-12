package trellis

import (
	"strings"
	"testing"
)

// ShouldSkipBreadcrumb 决定本轮是否被逃生口关键字豁免。旧实现把 prompt 与
// keyword 都 ToLower 后按**字节偏移**去切原串；折叠改变字节长度的字符会让
// 偏移越界 panic（Ⱥ U+023A 2 字节 → ⱥ U+2C65 3 字节）或取错边界 rune
// （İ U+0130 3 字节 → i 1 字节）。本文件钉住：任意输入不得 panic，且结果与
// 「大小写不敏感 + 词字符边界（含连字符、Unicode 字母数字）」语义一致。
func TestShouldSkipBreadcrumbBoundaries(t *testing.T) {
	cases := []struct {
		prompt string
		want   bool
	}{
		{"  no-trellis  ", true},
		{"No-Trellis", true},
		{"no-trellis。", true},
		{"İ no-trellis", true},
		{"xno-trellis", false},
		{"no-trellisx", false},
		{"中no-trellis", false},
		{"İno-trellis", false},
		{"", false},
	}
	for _, tc := range cases {
		if got := ShouldSkipBreadcrumb(tc.prompt, "no-trellis"); got != tc.want {
			t.Errorf("ShouldSkipBreadcrumb(%q, %q) = %v, want %v", tc.prompt, "no-trellis", got, tc.want)
		}
	}
	// 空关键字不跳过（trim 后为空），默认路径不因配置缺失而误关面包屑。
	if ShouldSkipBreadcrumb("no-trellis", "   ") {
		t.Error("空关键字不得命中")
	}
}

// 折叠改变字节长度的字符不得 panic——这是旧实现最直接的失效。
//
// 复现：`strings.Repeat("Ⱥ", 11) + "no-trellis"`，11 个 Ⱥ 折叠后每个多 1 字节，
// 折叠串里关键字起点（32）越过原串长度（22），`prompt[:start]` 越界。
func TestShouldSkipBreadcrumbFoldingCharsNoPanic(t *testing.T) {
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("ShouldSkipBreadcrumb 在折叠改变字节长度的输入上 panic: %v", r)
		}
	}()

	// Ⱥ 是词字符（Unicode 字母），紧邻关键字左侧命中应被拒绝。
	prompt := strings.Repeat("Ⱥ", 11) + "no-trellis"
	if ShouldSkipBreadcrumb(prompt, "no-trellis") {
		t.Errorf("Ⱥ 是词字符，不应命中：%q", prompt)
	}

	// 另一方向：İ 折叠后变短（3 字节 → 1 字节）。前面有分割符时是合法命中。
	if !ShouldSkipBreadcrumb("İ no-trellis", "no-trellis") {
		t.Error("İ 与关键字之间有空格（非词字符），应命中")
	}
}
