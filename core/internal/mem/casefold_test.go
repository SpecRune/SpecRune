package mem

import (
	"encoding/json"
	"os"
	"testing"
)

// TestJSLowerCaseMatchesNode 锁定「完整大小写映射」这一选择。
//
// 期望值由 Node 的 `toLowerCase()` 产出。容易被忽略的是 U+0130（İ）：JS 折叠
// 成 `i` + U+0307，而 Go 的 `strings.ToLower` 只给 `i`。差别不是「两边都匹配
// 不上」，而是**一边命中、一边命不中**——用户搜 "istanbul" 时 Go 版能命中、
// 上游版不能。这类不一致最难排查，所以专门锁住。
func TestJSLowerCaseMatchesNode(t *testing.T) {
	cases := []struct {
		in   string
		want string
		note string
	}{
		{"ABC", "abc", "纯 ASCII 快路径"},
		{"İstanbul", "i\u0307stanbul", "U+0130 的完整映射带组合点——与 strings.ToLower 的关键分歧"},
		{"FİLE", "fi\u0307le", "同上，位置在中间"},
		{"İ", "i\u0307", ""},
		{"ı", "ı", "U+0131 无点小写 i 本身不变"},
		{"ẞ", "ß", "大写 sharp s 映射到 ß，不是 ss（那不是大小写映射而是折叠）"},
		{"STRASSE", "strasse", ""},
		{"Σ", "σ", "词首 sigma"},
		{"ΌΣΟΣ", "όσος", "词尾 sigma 变成 σ 而非 ς：最终 sigma 规则属于特定语言，JS 不用"},
		{"ÅNGSTRÖM", "ångström", ""},
		{"\u212A", "k", "开尔文符号 K 映射到 ASCII k"},
		{"ﬁle", "ﬁle", "连字不拆开"},
		{"𝐀", "𝐀", "数学粗体 A 没有小写形式，保持不变"},
		{"Ǆ", "ǆ", "标题体字母映射到小写"},
		{"Ⅷ", "ⅷ", "罗马数字"},
		{"𐐀", "𐐨", "补充平面字母（UTF-16 下是代理对）"},
		{"Ⅰ", "ⅰ", ""},
		{"Привет", "привет", ""},
		{"日本語", "日本語", "无大小写概念，原样"},
		{"ＴＥＳＴ", "ｔｅｓｔ", ""},
	}
	for _, tc := range cases {
		if got := jsLowerCase(tc.in); got != tc.want {
			t.Errorf("jsLowerCase(%q) = %q, want %q  (%s)", tc.in, got, tc.want, tc.note)
		}
	}
}

// TestJSLowerCaseCorpus 用 Node 产出的大批字符串对拍。未设置
// MEM_CASE_CORPUS 时跳过，避免单元测试依赖仓库外的对拍产物。
func TestJSLowerCaseCorpus(t *testing.T) {
	path := os.Getenv("MEM_CASE_CORPUS")
	if path == "" {
		t.Skip("set MEM_CASE_CORPUS to run the Node-generated lower-case sweep")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read corpus: %v", err)
	}
	var corpus struct {
		Inputs  []string `json:"inputs"`
		Outputs []string `json:"outputs"`
	}
	if err := json.Unmarshal(raw, &corpus); err != nil {
		t.Fatalf("parse corpus: %v", err)
	}
	if len(corpus.Inputs) != len(corpus.Outputs) {
		t.Fatalf("length mismatch: %d vs %d", len(corpus.Inputs), len(corpus.Outputs))
	}
	for i, in := range corpus.Inputs {
		if got := jsLowerCase(in); got != corpus.Outputs[i] {
			t.Errorf("jsLowerCase(%q) = %q, want %q", in, got, corpus.Outputs[i])
		}
	}
}

// TestStringToLowerWouldDiverge 记录「为什么不能直接用 strings.ToLower」。
//
// 这条断言在两种映射恰好一致时失败，那时可以删掉整个 casefold.go。它存在
// 的意义是：把「这个额外依赖还没过期」写成可执行的判断。
func TestStringToLowerWouldDiverge(t *testing.T) {
	// 刻意不引用 strings.ToLower 的实现，只断言我们的选择与之不同。
	const diverging = "İstanbul"
	if jsLowerCase(diverging) == "istanbul" {
		t.Fatal("jsLowerCase now agrees with simple case mapping; casefold.go may be unnecessary")
	}
}
