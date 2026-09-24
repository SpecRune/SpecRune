package mem

import (
	"encoding/json"
	"os"
	"testing"
)

// TestDecodeUTF8LossyFixed 锁定「最大子部分」规则的关键样例。
//
// 期望值不是我推的，是把同一批字节喂给 Node 的 `Buffer.toString("utf8")`
// 跑出来的——上游就是用它解码会话文件。
func TestDecodeUTF8LossyFixed(t *testing.T) {
	cases := []struct {
		name string
		in   []byte
		want string
	}{
		{"empty", nil, ""},
		{"ascii", []byte("{}\n"), "{}\n"},
		{"truncated-2of3", []byte{0xE4, 0xB8}, "\uFFFD"},
		{"bad-cont-then-ascii", []byte{0xE4, 0xB8, 0x2D, 0x41}, "\uFFFD-A"},
		{"valid-cjk", []byte{0xE4, 0xB8, 0xAD}, "中"},
		{"three-invalid-starts", []byte{0xFF, 0xFE, 0xFD}, "\uFFFD\uFFFD\uFFFD"},
		{"two-truncated-in-a-row", []byte{0xE4, 0xB8, 0xE4, 0xB8}, "\uFFFD\uFFFD"},
		{"overlong-c0", []byte{0xC0, 0xAF}, "\uFFFD\uFFFD"},
		{"overlong-c1", []byte{0xC1, 0xBF}, "\uFFFD\uFFFD"},
		{"surrogate-high", []byte{0xED, 0xA0, 0x80}, "\uFFFD\uFFFD\uFFFD"},
		{"just-below-surrogate", []byte{0xED, 0x9F, 0xBF}, "\uD7FF"},
		{"emoji", []byte{0xF0, 0x9F, 0x98, 0x80}, "\U0001F600"},
		{"four-byte-too-low", []byte{0xF0, 0x8F, 0xBF, 0xBF}, "\uFFFD\uFFFD\uFFFD\uFFFD"},
		{"max-codepoint", []byte{0xF4, 0x8F, 0xBF, 0xBF}, "\U0010FFFF"},
		{"above-max-codepoint", []byte{0xF4, 0x90, 0x80, 0x80}, "\uFFFD\uFFFD\uFFFD\uFFFD"},
		{"invalid-start-f5", []byte{0xF5, 0x80, 0x80, 0x80}, "\uFFFD\uFFFD\uFFFD\uFFFD"},
		{"lone-continuation-80", []byte{0x80}, "\uFFFD"},
		{"lone-continuation-bf", []byte{0xBF}, "\uFFFD"},
		{"wrapped-cjk", []byte{0x7B, 0xE4, 0xB8, 0xAD, 0x7D}, "{中}"},
		{"three-byte-min", []byte{0xE0, 0xA0, 0x80}, "\u0800"},
		{"three-byte-too-low", []byte{0xE0, 0x9F, 0xBF}, "\uFFFD\uFFFD\uFFFD"},
		{"four-byte-min", []byte{0xF0, 0x90, 0x80, 0x80}, "\U00010000"},
		{"replacement-itself", []byte{0xEF, 0xBF, 0xBD}, "\uFFFD"},
		{"two-byte-min", []byte{0xC2, 0x80}, "\u0080"},
		{"two-byte-max", []byte{0xDF, 0xBF}, "\u07FF"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := decodeUTF8Lossy(tc.in); got != tc.want {
				t.Fatalf("decodeUTF8Lossy(%v) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

// TestDecodeUTF8LossyCorpus 用上游（Node）产出的语料做大规模对拍。
//
// 语料生成方式见 .compat/utf8/gen.js：4000 组确定性伪随机字节 + 27 组手挑
// 边界样例，每组都带 Node 的解码结果。未设置 MEM_UTF8_CORPUS 时跳过，避免
// 让单元测试依赖仓库外的对拍产物。
func TestDecodeUTF8LossyCorpus(t *testing.T) {
	path := os.Getenv("MEM_UTF8_CORPUS")
	if path == "" {
		t.Skip("set MEM_UTF8_CORPUS to run the Node-generated corpus sweep")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read corpus: %v", err)
	}
	var corpus struct {
		Inputs  [][]int  `json:"inputs"`
		Outputs []string `json:"outputs"`
	}
	if err := json.Unmarshal(raw, &corpus); err != nil {
		t.Fatalf("parse corpus: %v", err)
	}
	if len(corpus.Inputs) != len(corpus.Outputs) {
		t.Fatalf("corpus length mismatch: %d inputs vs %d outputs",
			len(corpus.Inputs), len(corpus.Outputs))
	}
	bad := 0
	for i, in := range corpus.Inputs {
		b := make([]byte, len(in))
		for j, v := range in {
			b[j] = byte(v)
		}
		got := decodeUTF8Lossy(b)
		if got != corpus.Outputs[i] {
			if bad < 10 {
				t.Errorf("case %d: bytes %v → %q, want %q", i, in, got, corpus.Outputs[i])
			}
			bad++
		}
	}
	if bad > 0 {
		t.Fatalf("%d/%d cases diverged from Node", bad, len(corpus.Inputs))
	}
}
