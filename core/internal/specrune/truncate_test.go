package specrune

import (
	"bytes"
	"strings"
	"testing"
	"unicode/utf8"
)

// TruncateUTF8 的输出直接进 prompt——一旦截断点产出非法 UTF-8，注入到模型
// 面前的规范就是乱码，比「截断」本身更糟。本文件钉住两件事：
//
//  1. 「完整序列恰好放下」时保留包括续字节在内的整个序列；「序列没放下」
//     连首字节一起丢弃。旧实现在前一情形只保留到首字节，丢掉其后已存在的
//     续字节（`TruncateUTF8([]byte("中文测试"), 3)` → `"\xe4"`）。
//  2. 对合法 UTF-8 输入，输出恒为输入前缀、合法 UTF-8、长度 ≤ cap。
func TestTruncateUTF8Table(t *testing.T) {
	cases := []struct {
		name string
		in   string
		cap  int
		want string
	}{
		{"完整序列恰好放下", "中文测试", 3, "中"},
		{"ASCII 前缀 + 完整序列", "a中b𝄞c", 4, "a中"},
		{"序列没放下连首字节丢", "中文测试", 2, ""},
		{"切在续字节中间", "café", 4, "caf"},
		{"cap 大于输入原样", "abc", 10, "abc"},
		{"cap<=0 原样（含多字节）", "中文测试", 0, "中文测试"},
		{"cap<0 原样", "中文测试", -1, "中文测试"},
		{"空输入", "", 3, ""},
		{"四字节序列恰好放下", "𝄞", 4, "𝄞"},
		{"四字节序列缺一字节", "𝄞", 3, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := string(TruncateUTF8([]byte(tc.in), tc.cap))
			if got != tc.want {
				t.Errorf("TruncateUTF8(%q, %d) = %q, want %q", tc.in, tc.cap, got, tc.want)
			}
		})
	}
}

// 性质：合法 UTF-8 输入下，输出必须是输入前缀、合法 UTF-8、长度 ≤ cap。
//
// 逐 cap 扫过整个输入（含越过末尾的 cap），覆盖「切在首字节 / 切在续字节 /
// 恰好放下 / 多字节与 ASCII 交错」的所有边界。
func TestTruncateUTF8Properties(t *testing.T) {
	inputs := []string{
		"",
		"abc",
		"中文测试",
		"a中b𝄞c",
		"café",
		"日本語テキストと中文",
		"emoji 😀🎉 end",
		strings.Repeat("Ⱥ", 5), // 折叠会改字节长度的字符，确认截断不看折叠
		"混合mixed内容€\n尾",
	}
	for _, in := range inputs {
		data := []byte(in)
		for cap := 1; cap <= len(data)+2; cap++ {
			got := TruncateUTF8(bytes.Clone(data), cap)
			if len(got) > cap {
				t.Errorf("cap=%d 输出 %d 字节，超过 cap（in=%q, got=%q）", cap, len(got), in, got)
			}
			if !bytes.HasPrefix(data, got) {
				t.Errorf("cap=%d 输出不是输入前缀（in=%q, got=%q）", cap, in, got)
			}
			if !utf8.Valid(got) {
				t.Errorf("cap=%d 输出非法 UTF-8（in=%q, got=%x）", cap, in, got)
			}
		}
	}
}
