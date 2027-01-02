package specrune

import (
	"reflect"
	"strings"
	"testing"

	"specrune/internal/config"
)

// 本测试接管 .specrune/spec/scope.md 里「YAML 子集只支持哪几种形态」的散文：
// 支持的形态必须解析成预期结构，不支持的形态必须报错而不是静默降级。

func TestParseYAMLSubsetSupportedForms(t *testing.T) {
	src := `
# 注释行
name: specrune   # 行尾注释
enabled: yes
count: 3
empty:
nested:
  inner:
    - a
    - b: 1
      c: "x, y"
flow: [p, q]
quoted_hash: "#not-comment"
`
	got, err := config.ParseYAMLSubset(src)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := map[string]any{
		"name":        "specrune",
		"enabled":     true,
		"count":       3,
		"empty":       map[string]any{},
		"flow":        []any{"p", "q"},
		"quoted_hash": "#not-comment",
		"nested": map[string]any{
			"inner": []any{"a", map[string]any{"b": 1, "c": "x, y"}},
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v\nwant %#v", got, want)
	}
}

func TestParseYAMLSubsetRejectsUnsupportedForms(t *testing.T) {
	cases := map[string]string{
		"多行标量 |": "a: |\n  line\n",
		"折叠标量 >": "a: >\n  line\n",
		"锚点":     "a: &anchor 1\nb: *anchor\n",
		"标签":     "a: !!str 1\n",
		"顶层非映射":  "- a\n- b\n",
		"缩进意外加深": "a: 1\n  b: 2\n",
		"非映射项":   "a: 1\nplain line\n",
	}
	for name, src := range cases {
		if m, err := config.ParseYAMLSubset(src); err == nil {
			t.Errorf("%s: 应该报错，实际得到 %#v", name, m)
		}
	}
}

func TestParseFrontmatter(t *testing.T) {
	meta, body, ok := config.ParseFrontmatter("---\ntitle: t\nflag: true\n---\nbody\n")
	if !ok || body != "body\n" {
		t.Fatalf("ok=%v body=%q", ok, body)
	}
	if meta["title"] != "t" || meta["flag"] != true {
		t.Fatalf("meta=%#v", meta)
	}
	// 没有或不完整的 frontmatter 不是错误，原样返回。
	for _, src := range []string{"body\n", "---\ntitle: t\n"} {
		if _, b, ok := config.ParseFrontmatter(src); ok || !strings.HasPrefix(src, b) {
			t.Errorf("%q 应原样返回，ok=%v body=%q", src, ok, b)
		}
	}
}
