package trellis

import (
	"strings"
	"testing"
)

// TestSlugify 锁定任务目录 slug 的生成规则（需求规格 §28）。
//
// 这组用例的分工不是「测得全」，而是**能区分完整大小写映射与简单映射**——
// U+0130 展开成 `i` + U+0307 是两者在 `Slugify` 上**唯一可观测**的分叉。
// 退化用例（中文、纯希腊文得空串）与首尾连字符裁剪则守住 §28.3 里
// 「与上游一致、不改」的那部分。
//
// 注意「纯希腊文得空串」锁的是**空串语义**，不是 `Σ` 的映射一致性：Python 的
// `str.lower()` 对词尾 `Σ` 给 `ς`、Go 简单映射给 `σ`，这是真实存在的第二类分叉，
// 但两者同为非 ASCII，在 `Slugify` 里都压成 `-`，因而不可观测（需求规格 §28.2）。
// 别把这个用例当成 U+03A3 的对照证据。
func TestSlugify(t *testing.T) {
	cases := []struct {
		name  string
		title string
		want  string
	}{
		// ASCII 基本形态
		{"纯 ASCII", "Add Feature", "add-feature"},
		{"含大写与下划线", "Add_HTTP_Server", "add-http-server"},
		{"纯数字", "2026 09 29", "2026-09-29"},

		// 完整映射 vs 简单映射的唯一可观测分叉（需求规格 §28.2）
		// 简单映射给 "istanbul"，完整映射给 "i-stanbul"（U+0307 落成连字符）
		{"U+0130 展开成多码点", "İstanbul 功能", "i-stanbul"},

		// 两侧一致但不是 ASCII 的字符：用来确认没有「一律拒绝非 ASCII」的错误实现
		{"U+212A Kelvin 符号", "Kelvin 度", "kelvin"},
		{"U+1E9E 大写锐 S", "ẞeta Release", "eta-release"},
		{"U+00C5/U+00F6 环状元音", "Ångström", "ngstr-m"},

		// 全非 ASCII → 空串，由 store.go 的守卫报错要求显式 --slug（§28.3）
		{"纯中文得空串", "修复控制台溢出", ""},
		{"纯希腊文得空串", "ΣΟΦΊΑ 模块", ""},
		{"纯符号得空串", "!!! ??? ---", ""},

		// 首尾连字符裁剪（§28.3 明确不改，但要有测试钉住）
		{"首尾空格被裁", "  Add Feature  ", "add-feature"},
		{"开头非 ASCII", "功能 add", "add"},
		{"结尾非 ASCII", "add 功能", "add"},

		// 连续非 ASCII 折叠成**单个**连字符（不是留一串），且首尾的会被裁掉
		{"中间折叠", "add 功能 x 优化", "add-x"},
		{"尾部非 ASCII 被裁", "add 功能 优化", "add"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := Slugify(c.title); got != c.want {
				t.Errorf("Slugify(%q)\n  = %q\n  期望 %q", c.title, got, c.want)
			}
		})
	}
}

// TestSlugifyHasNoPathSeparators slug 永远不含路径分隔符或 ..，
// 即使标题里带了它们——目录名由 slug 拼成，一个斜杠就是路径穿越。
func TestSlugifyHasNoPathSeparators(t *testing.T) {
	for _, title := range []string{
		"../../etc/passwd",
		`..\..\windows\system32`,
		"a/b/c",
		"任务/子任务",
	} {
		got := Slugify(title)
		for _, bad := range []string{"/", `\`, ".."} {
			if strings.Contains(got, bad) {
				t.Errorf("Slugify(%q) = %q，不应包含 %q", title, got, bad)
			}
		}
	}
}
