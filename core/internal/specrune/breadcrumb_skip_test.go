package specrune

import (
	"strings"
	"testing"

	"specrune/internal/config"
	"specrune/internal/workflow"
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
		{"  no-specrune  ", true},
		{"No-SpecRune", true},
		{"no-specrune。", true},
		{"İ no-specrune", true},
		{"xno-specrune", false},
		{"no-specrunex", false},
		{"中no-specrune", false},
		{"İno-specrune", false},
		{"", false},
	}
	for _, tc := range cases {
		if got := workflow.ShouldSkipBreadcrumb(tc.prompt, config.DefaultPromptInjectionSkipKeyword); got != tc.want {
			t.Errorf("ShouldSkipBreadcrumb(%q, %q) = %v, want %v",
				tc.prompt, config.DefaultPromptInjectionSkipKeyword, got, tc.want)
		}
	}
	// 空关键字不跳过（trim 后为空），默认路径不因配置缺失而误关面包屑。
	if workflow.ShouldSkipBreadcrumb(config.DefaultPromptInjectionSkipKeyword, "   ") {
		t.Error("空关键字不得命中")
	}
}

// 生效词只有配置的那一个；显式配置别的词就只认自己的词。

func TestShouldSkipBreadcrumbExplicitKeyword(t *testing.T) {
	// 默认配置（无 prompt_injection 段）：默认词生效。
	var defaultCfg config.Config
	keywords := defaultCfg.PromptInjectionSkipKeywords()
	if len(keywords) != 1 || keywords[0] != config.DefaultPromptInjectionSkipKeyword {
		t.Fatalf("默认配置应只含新词 %q，实际 %v", config.DefaultPromptInjectionSkipKeyword, keywords)
	}
	if workflow.ShouldSkipBreadcrumb("no-injection", config.DefaultPromptInjectionSkipKeyword) {
		t.Error("不同词面不应互相命中")
	}

	explicit := config.Config{Raw: map[string]any{
		"prompt_injection": map[string]any{"skip_keyword": "no-injection"},
	}}
	explicitKeywords := explicit.PromptInjectionSkipKeywords()
	if len(explicitKeywords) != 1 || explicitKeywords[0] != "no-injection" {
		t.Fatalf("显式词配置应只含自己的词，实际 %v", explicitKeywords)
	}
	if !workflow.ShouldSkipBreadcrumb("no-injection", explicitKeywords[0]) {
		t.Error("显式配置的词应能跳过面包屑")
	}
	if workflow.ShouldSkipBreadcrumb(config.DefaultPromptInjectionSkipKeyword, explicitKeywords[0]) {
		t.Error("默认词不应被显式的别的词命中")
	}
}

// 折叠改变字节长度的字符不得 panic——这是旧实现最直接的失效。
//
// 复现：`strings.Repeat("Ⱥ", 11) + "no-specrune"`，11 个 Ⱥ 折叠后每个多 1 字节，
// 折叠串里关键字起点（32）越过原串长度（22），`prompt[:start]` 越界。
func TestShouldSkipBreadcrumbFoldingCharsNoPanic(t *testing.T) {
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("ShouldSkipBreadcrumb 在折叠改变字节长度的输入上 panic: %v", r)
		}
	}()

	// Ⱥ 是词字符（Unicode 字母），紧邻关键字左侧命中应被拒绝。
	prompt := strings.Repeat("Ⱥ", 11) + config.DefaultPromptInjectionSkipKeyword
	if workflow.ShouldSkipBreadcrumb(prompt, config.DefaultPromptInjectionSkipKeyword) {
		t.Errorf("Ⱥ 是词字符，不应命中：%q", prompt)
	}

	// 另一方向：İ 折叠后变短（3 字节 → 1 字节）。前面有分割符时是合法命中。
	if !workflow.ShouldSkipBreadcrumb("İ "+config.DefaultPromptInjectionSkipKeyword, config.DefaultPromptInjectionSkipKeyword) {
		t.Error("İ 与关键字之间有空格（非词字符），应命中")
	}

	// 词字符边界在折叠输入上同样成立：xno-specrune / no-specrunex / 中no-specrune
	// 三个方向的紧邻都不算命中。
	for _, tc := range []string{"x" + config.DefaultPromptInjectionSkipKeyword, config.DefaultPromptInjectionSkipKeyword + "x", "中" + config.DefaultPromptInjectionSkipKeyword} {
		if workflow.ShouldSkipBreadcrumb(tc, config.DefaultPromptInjectionSkipKeyword) {
			t.Errorf("词字符紧邻不应命中：%q", tc)
		}
	}
}
