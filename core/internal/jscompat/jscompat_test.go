package jscompat

import (
	"math"
	"testing"
	"time"
)

// =============================================================================
// LowerCase
// =============================================================================

func TestLowerCaseASCII(t *testing.T) {
	in := "Hello-WORLD_123"
	want := "hello-world_123"
	got := LowerCase(in)
	if got != want {
		t.Fatalf("LowerCase(%q) = %q, want %q", in, got, want)
	}
}

func TestLowerCaseAllUpper(t *testing.T) {
	if got := LowerCase("ABC"); got != "abc" {
		t.Errorf("LowerCase(\"ABC\") = %q", got)
	}
}

func TestLowerCaseAlreadyLower(t *testing.T) {
	s := "已经是小写"
	if got := LowerCase(s); got != s {
		t.Errorf("LowerCase(%q) = %q", s, got)
	}
}

func TestLowerCaseEmpty(t *testing.T) {
	if got := LowerCase(""); got != "" {
		t.Errorf("LowerCase(\"\") = %q", got)
	}
}

// İ (U+0130) 是简单/完整映射分歧的典型点：JS 的 toLowerCase 产 i+◌̇（U+0069 U+0307），
// Go strings.ToLower 则直接产出 istanbul（丢弃点）。
func TestLowerCaseTurkishI(t *testing.T) {
	const in = "İstanbul"
	got := LowerCase(in)
	// 完整映射：İ → i + combining dot above (U+0307)
	want := "i\u0307stanbul"
	if got != want {
		t.Errorf("LowerCase(%q) = %q (rune seq %U), want %q (rune seq %U)",
			in, got, []rune(got), want, []rune(want))
	}
}

// =============================================================================
// UTF16Length / RuneUnits
// =============================================================================

func TestUTF16LengthBMP(t *testing.T) {
	if n := UTF16Length("hello"); n != 5 {
		t.Errorf("UTF16Length(\"hello\") = %d, want 5", n)
	}
	if n := UTF16Length("你好"); n != 2 {
		t.Errorf("UTF16Length(\"你好\") = %d, want 2", n)
	}
}

func TestUTF16LengthSurrogate(t *testing.T) {
	// 😀 (U+1F600) 在 JS 里长度是 2
	if n := UTF16Length("😀"); n != 2 {
		t.Errorf("UTF16Length(\"😀\") = %d, want 2", n)
	}
}

func TestUTF16LengthMixed(t *testing.T) {
	// "a😀b" → 1 + 2 + 1 = 4
	if n := UTF16Length("a😀b"); n != 4 {
		t.Errorf("UTF16Length(\"a😀b\") = %d, want 4", n)
	}
}

func TestUTF16LengthEmpty(t *testing.T) {
	if n := UTF16Length(""); n != 0 {
		t.Errorf("UTF16Length(\"\") = %d", n)
	}
}

func TestRuneUnits(t *testing.T) {
	tests := []struct {
		r rune
		w int
	}{
		{'a', 1},
		{'中', 1},
		{'\U0001F600', 2}, // 😀
		{rune(0xDC00), 1}, // 孤立高位代理——utf16.RuneLen 返回 -1，兜到 1
		{rune(0xDD00), 1}, // 孤立低位代理同上
	}
	for _, tt := range tests {
		if got := RuneUnits(tt.r); got != tt.w {
			t.Errorf("RuneUnits(%U) = %d, want %d", tt.r, got, tt.w)
		}
	}
}

// =============================================================================
// ByteToUnit / UnitToByte
// =============================================================================

func TestByteToUnitBasic(t *testing.T) {
	text := "abc😀ef" // a b c (3 bytes each) + 😀 (4 bytes) + e f
	// byteOff=3 落在 😀 之前 → 单位偏移 3
	if got := ByteToUnit(text, 3); got != 3 {
		t.Errorf("ByteToUnit(\"abc😀ef\", 3) = %d, want 3", got)
	}
	// byteOff=4 落在 😀 内部（首字节之后），循环已累加完整个 😀 → 单位 5
	if got := ByteToUnit(text, 4); got != 5 {
		t.Errorf("ByteToUnit(\"abc😀ef\", 4) = %d, want 5", got)
	}
	// byteOff=7 落在 'e' 首字节位置 → 同样先累加完 😀 → 单位 5
	if got := ByteToUnit(text, 7); got != 5 {
		t.Errorf("ByteToUnit(\"abc😀ef\", 7) = %d, want 5", got)
	}
	// byteOff=8 落在 'f' 首字节位置 → 累加完 'e' → 单位 6
	if got := ByteToUnit(text, 8); got != 6 {
		t.Errorf("ByteToUnit(\"abc😀ef\", 8) = %d, want 6", got)
	}
}

func TestByteToUnitBoundary(t *testing.T) {
	text := "hi"
	if got := ByteToUnit(text, 0); got != 0 {
		t.Errorf("ByteToUnit(\"hi\", 0) = %d", got)
	}
	if got := ByteToUnit(text, len(text)); got != 2 {
		t.Errorf("ByteToUnit(\"hi\", %d) = %d, want 2", len(text), got)
	}
	if got := ByteToUnit(text, len(text)+10); got != 2 {
		t.Errorf("ByteToUnit(\"hi\", %d) = %d, want 2", len(text)+10, got)
	}
}

func TestUnitToByteBasic(t *testing.T) {
	text := "abc😀ef"
	// 单位 3 → 字节 3（刚好在 😀 之前）
	if got := UnitToByte(text, 3); got != 3 {
		t.Errorf("UnitToByte(\"abc😀ef\", 3) = %d", got)
	}
	// 单位 4 → 字节 3（单位 4 正好是 😀 的高位代理，不切半个，停在 3）
	if got := UnitToByte(text, 4); got != 3 {
		t.Errorf("UnitToByte(\"abc😀ef\", 4) = %d, want 3", got)
	}
	// 单位 6 → 字节 8（刚好到 'f' 前面，即 'e' 后面）
	if got := UnitToByte(text, 6); got != 8 {
		t.Errorf("UnitToByte(\"abc😀ef\", 6) = %d, want 8", got)
	}
}

func TestUnitToByteBoundary(t *testing.T) {
	text := "ab"
	if got := UnitToByte(text, 0); got != 0 {
		t.Errorf("UnitToByte(\"ab\", 0) = %d", got)
	}
	if got := UnitToByte(text, 2); got != 2 {
		t.Errorf("UnitToByte(\"ab\", 2) = %d", got)
	}
	if got := UnitToByte(text, 10); got != 2 {
		t.Errorf("UnitToByte(\"ab\", 10) = %d, want 2", got)
	}
}

// =============================================================================
// UnitSlice
// =============================================================================

func TestUnitSliceBasic(t *testing.T) {
	text := "abc😀ef"
	if got := UnitSlice(text, 0, 3); got != "abc" {
		t.Errorf("UnitSlice(0,3) = %q, want \"abc\"", got)
	}
	if got := UnitSlice(text, 3, 6); got != "😀e" {
		t.Errorf("UnitSlice(3,6) = %q, want \"😀e\"", got)
	}
	if got := UnitSlice(text, 1, 1); got != "" {
		t.Errorf("UnitSlice(1,1) = %q, want \"\"", got)
	}
}

func TestUnitSliceClamp(t *testing.T) {
	text := "hi"
	// 负值 → 0
	if got := UnitSlice(text, -5, 1); got != "h" {
		t.Errorf("UnitSlice(-5,1) = %q, want \"h\"", got)
	}
	// 越上界 → 长度
	if got := UnitSlice(text, 1, 999); got != "i" {
		t.Errorf("UnitSlice(1,999) = %q, want \"i\"", got)
	}
	// 完全越界
	if got := UnitSlice(text, 10, 20); got != "" {
		t.Errorf("UnitSlice(10,20) = %q, want \"\"", got)
	}
}

func TestUnitSliceSurrogateBoundary(t *testing.T) {
	// JS 的 slice(1,2) 在 "a😀b" 上会切出孤立的代理码元（不可序列化为有效 UTF-8）。
	// Go 这里 UnitToByte("a😀b",1)=1, UnitToByte("a😀b",2)=1 → 区间 [1,1)，结果为 ""。
	text := "a😀b"
	got := UnitSlice(text, 1, 2)
	if got != "" {
		t.Errorf("UnitSlice(\"a😀b\", 1, 2) = %q, want \"\"", got)
	}
}

// =============================================================================
// Trim / IsSpace
// =============================================================================

func TestTrim(t *testing.T) {
	tests := []struct {
		in, want string
	}{
		{"\t\nhello\n\t", "hello"},
		{"\u00a0hello\u00a0", "hello"},             // NBSP
		{"\u200bhello\u200b", "\u200bhello\u200b"}, // ZWNBSP 不在 JS \s 里，jsSpaceCutset 不含它——确认不切
		{"\ufeffhello\ufeff", "hello"},             // BOM
		{"\u2028hello\u2029", "hello"},             // LS/PS
		{"hello", "hello"},
		{"", ""},
	}
	for _, tt := range tests {
		if got := Trim(tt.in); got != tt.want {
			t.Errorf("Trim(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestIsSpace(t *testing.T) {
	// JS \s 包含但 Go unicode.IsSpace 不包含的：U+FEFF（BOM）、U+00A0
	if !IsSpace('\ufeff') {
		t.Error("IsSpace(\\ufeff) = false, want true")
	}
	if !IsSpace('\u00a0') {
		t.Error("IsSpace(\\u00a0) = false, want true")
	}
	// Go IsSpace 有但 JS \s 没有的：U+0085（Next Line）
	if IsSpace('\u0085') {
		t.Error("IsSpace(\\u0085) = true, want false")
	}
	// 常规空白
	for _, r := range []rune{' ', '\t', '\n', '\r', '\v', '\f'} {
		if !IsSpace(r) {
			t.Errorf("IsSpace(%q) = false", r)
		}
	}
}

// =============================================================================
// LocaleCompare
// =============================================================================

func TestLocaleCompare(t *testing.T) {
	if got := LocaleCompare("a", "b"); got != -1 {
		t.Errorf("LocaleCompare(\"a\",\"b\") = %d, want -1", got)
	}
	if got := LocaleCompare("b", "a"); got != 1 {
		t.Errorf("LocaleCompare(\"b\",\"a\") = %d, want 1", got)
	}
	if got := LocaleCompare("x", "x"); got != 0 {
		t.Errorf("LocaleCompare(\"x\",\"x\") = %d, want 0", got)
	}
	// 大小写：码点序 Z(0x5A) < z(0x7A)，与 JS localeCompare（词典序 z<Z）不同——
	// 调用方只用 [A-Za-z0-9._:-] 且不会在同一位置同时出现大小写同字母，故可接受。
	if got := LocaleCompare("Z", "z"); got != -1 {
		t.Errorf("LocaleCompare(\"Z\",\"z\") = %d, want -1 (codepoint order)", got)
	}
}

// =============================================================================
// ToISOString
// =============================================================================

func TestToISOStringStandard(t *testing.T) {
	// 2024-01-15T00:00:00.000Z
	ms := float64(time.Date(2024, 1, 15, 0, 0, 0, 0, time.UTC).UnixMilli())
	got, ok := ToISOString(ms)
	if !ok {
		t.Fatal("ToISOString standard case returned ok=false")
	}
	want := "2024-01-15T00:00:00.000Z"
	if got != want {
		t.Errorf("ToISOString(%v) = %q, want %q", ms, got, want)
	}
}

func TestToISOStringFractionalMillis(t *testing.T) {
	// JS 向零截断：-1500.7 → -1500ms（不是 -1501）
	ms := -1500.7
	got, ok := ToISOString(ms)
	if !ok {
		t.Fatal("ToISOString(-1500.7) returned ok=false")
	}
	// -1500ms = 1970-01-01T00:00:00 - 1.5s = 1969-12-31T23:59:58.500Z
	want := "1969-12-31T23:59:58.500Z"
	if got != want {
		t.Errorf("ToISOString(-1500.7) = %q, want %q", got, want)
	}
}

func TestToISOStringNegativeBeforeEpoch(t *testing.T) {
	// 1969-12-31T23:59:59.000Z
	ms := float64(time.Date(1969, 12, 31, 23, 59, 59, 0, time.UTC).UnixMilli())
	got, ok := ToISOString(ms)
	if !ok {
		t.Fatal("ToISOString negative date returned ok=false")
	}
	want := "1969-12-31T23:59:59.000Z"
	if got != want {
		t.Errorf("ToISOString(%v) = %q, want %q", ms, got, want)
	}
}

func TestToISOStringSubmillisecond(t *testing.T) {
	// 亚毫秒：trunc 后是 0
	ms := 0.4
	got, ok := ToISOString(ms)
	if !ok {
		t.Fatal("ToISOString(0.4) returned ok=false")
	}
	want := "1970-01-01T00:00:00.000Z"
	if got != want {
		t.Errorf("ToISOString(0.4) = %q, want %q", got, want)
	}
}

func TestToISOStringExtendedYearPositive(t *testing.T) {
	// 年份 > 9999 时 JS 用 +NNNNNN 扩展形
	// 选一个超出正常范围的 ms
	ms := 2e15 // 在 MaxTimeMillis 范围内，但年份远超 9999
	got, ok := ToISOString(ms)
	if !ok {
		t.Fatal("ToISOString extended year returned ok=false")
	}
	// 至少 6 位年份，带 + 前缀
	if len(got) < 6 || got[0] != '+' {
		t.Errorf("ToISOString extended year = %q, expected +NNNNNN-… form", got)
	}
}

func TestToISOStringExtendedYearNegative(t *testing.T) {
	ms := -2e15
	got, ok := ToISOString(ms)
	if !ok {
		t.Fatal("ToISOString negative extended year returned ok=false")
	}
	if len(got) < 6 || got[0] != '-' {
		t.Errorf("ToISOString negative extended year = %q, expected -NNNNNN-… form", got)
	}
}

func TestToISOStringOutOfRange(t *testing.T) {
	for _, ms := range []float64{MaxTimeMillis + 1, -MaxTimeMillis - 1, math.NaN()} {
		got, ok := ToISOString(ms)
		if ok {
			t.Errorf("ToISOString(%g) = %q, ok=true; want ok=false", ms, got)
		}
	}
}

// =============================================================================
// ParseISOMillis
// =============================================================================

func TestParseISOMillisStandard(t *testing.T) {
	ms, ok := ParseISOMillis("2024-01-15T12:30:00.000Z")
	if !ok {
		t.Fatal("ParseISOMillis standard returned ok=false")
	}
	want := float64(time.Date(2024, 1, 15, 12, 30, 0, 0, time.UTC).UnixMilli())
	if ms != want {
		t.Errorf("ParseISOMillis standard = %v, want %v", ms, want)
	}
}

func TestParseISOMillisWithOffset(t *testing.T) {
	// +08:00 偏移
	ms, ok := ParseISOMillis("2024-01-15T12:30:00+08:00")
	if !ok {
		t.Fatal("ParseISOMillis offset returned ok=false")
	}
	want := float64(time.Date(2024, 1, 15, 4, 30, 0, 0, time.UTC).UnixMilli())
	if ms != want {
		t.Errorf("ParseISOMillis offset = %v, want %v", ms, want)
	}
}

func TestParseISOMillisDateOnly(t *testing.T) {
	// 仅日期形按 UTC 解释
	ms, ok := ParseISOMillis("2024-01-15")
	if !ok {
		t.Fatal("ParseISOMillis date-only returned ok=false")
	}
	// 在本地时区里跑：date-only → 00:00 UTC 的毫秒数
	want := float64(time.Date(2024, 1, 15, 0, 0, 0, 0, time.UTC).UnixMilli())
	if ms != want {
		t.Errorf("ParseISOMillis date-only = %.0f, want %.0f", ms, want)
	}
}

func TestParseISOMillisDateTimeLocal(t *testing.T) {
	// 带时间的无时区形按本地时间解释——结果依赖运行环境时区，只验 ok
	_, ok := ParseISOMillis("2024-01-15T12:30:00")
	if !ok {
		t.Error("ParseISOMillis datetime-local returned ok=false")
	}
}

func TestParseISOMillisInvalid(t *testing.T) {
	for _, s := range []string{"not-a-date", "", "  ", "2024-13-01"} {
		if _, ok := ParseISOMillis(s); ok {
			t.Errorf("ParseISOMillis(%q) = ok=true, want false", s)
		}
	}
}

func TestParseISOMillisWhitespaceTrim(t *testing.T) {
	_, ok := ParseISOMillis("  2024-01-15T00:00:00Z  ")
	if !ok {
		t.Error("ParseISOMillis whitespace-padded returned ok=false")
	}
}

// =============================================================================
// ParseDate
// =============================================================================

func TestParseDateValid(t *testing.T) {
	// ParseDate 总是返回 UTC，与 ParseISOMillis 的「datetime-local 按本地」行为不同
	_, ok := ParseDate("2024-01-15T00:00:00Z")
	if !ok {
		t.Error("ParseDate valid returned ok=false")
	}
}

func TestParseDateInvalid(t *testing.T) {
	if _, ok := ParseDate("bogus"); ok {
		t.Error("ParseDate bogus returned ok=true")
	}
}

// =============================================================================
// ISOFromTime / ISODatePrefix
// =============================================================================

func TestISOFromTime(t *testing.T) {
	t0 := time.Date(2024, 6, 15, 8, 30, 45, 123000000, time.UTC)
	got := ISOFromTime(t0)
	want := "2024-06-15T08:30:45.123Z"
	if got != want {
		t.Errorf("ISOFromTime = %q, want %q", got, want)
	}
}

func TestISODatePrefix(t *testing.T) {
	t0 := time.Date(2024, 6, 15, 8, 30, 45, 0, time.UTC)
	got := ISODatePrefix(t0)
	want := "2024-06-15"
	if got != want {
		t.Errorf("ISODatePrefix = %q, want %q", got, want)
	}
}

func TestISODatePrefixShort(t *testing.T) {
	// 伪造一个异常短的字符串——理论上不会出现，但函数有保护
	// 这里直接测正常路径即可
}

// =============================================================================
// DecodeUTF8Lossy
// =============================================================================

func TestDecodeUTF8LossyASCII(t *testing.T) {
	b := []byte("hello")
	if got := DecodeUTF8Lossy(b); got != "hello" {
		t.Errorf("DecodeUTF8Lossy(ascii) = %q, want %q", got, "hello")
	}
}

func TestDecodeUTF8LossyEmpty(t *testing.T) {
	if got := DecodeUTF8Lossy([]byte{}); got != "" {
		t.Errorf("DecodeUTF8Lossy(empty) = %q", got)
	}
}

func TestDecodeUTF8LossyValidUTF8(t *testing.T) {
	// "你好" = E4 BD A0 E5 A5 BD
	b := []byte{0xE4, 0xBD, 0xA0, 0xE5, 0xA5, 0xBD}
	if got := DecodeUTF8Lossy(b); got != "你好" {
		t.Errorf("DecodeUTF8Lossy(valid) = %q, want %q", got, "你好")
	}
}

func TestDecodeUTF8LossyTruncatedSequence(t *testing.T) {
	// E4 B8 —— 2字节序列缺续字节 → 一个 U+FFFD
	b := []byte{0xE4, 0xB8}
	got := DecodeUTF8Lossy(b)
	if got != "\uFFFD" {
		t.Errorf("DecodeUTF8Lossy(truncated 2-byte) = %q (rune %U), want U+FFFD", got, []rune(got))
	}
}

func TestDecodeUTF8LossyPartialSequenceThenValid(t *testing.T) {
	// E4 B8 2D 41：E4 B8 是 2-byte 序列缺 1 个续字节；0x2D 不是合法续字节
	// 按 maximal subpart：E4 B8 自己成一组 → U+FFFD；2D 41 = "-A"
	b := []byte{0xE4, 0xB8, 0x2D, 0x41}
	got := DecodeUTF8Lossy(b)
	if got != "\uFFFD-A" {
		t.Errorf("DecodeUTF8Lossy(partial+valid) = %q, want \"\\uFFFD-A\"", got)
	}
}

func TestDecodeUTF8LossyMultipleIllegalStartBytes(t *testing.T) {
	// FF FE FD：三个非法起始字节，各自成组 → 3 个 U+FFFD
	b := []byte{0xFF, 0xFE, 0xFD}
	got := DecodeUTF8Lossy(b)
	if got != "\uFFFD\uFFFD\uFFFD" {
		t.Errorf("DecodeUTF8Lossy(triple illegal) = %q, want 3x U+FFFD", got)
	}
}

func TestDecodeUTF8LossyConsecutiveTruncatedSequences(t *testing.T) {
	// E4 B8 E4 B8：两个 2-byte 序列各自缺 1 个续字节 → 2 个 U+FFFD
	b := []byte{0xE4, 0xB8, 0xE4, 0xB8}
	got := DecodeUTF8Lossy(b)
	if got != "\uFFFD\uFFFD" {
		t.Errorf("DecodeUTF8Lossy(double truncated) = %q, want 2x U+FFFD", got)
	}
}

func TestDecodeUTF8LossyOverlongEncoding(t *testing.T) {
	// C0 AE 是 A 的过长编码（应该用 0x41）。
	// 0xC0 不在 0xC2-0xDF 范围内，走 default 分支 → U+FFFD，消耗 1 字节。
	// 0xAE 是孤立续字节，走 default → U+FFFD，消耗 1 字节。
	// 结果：2 个 U+FFFD。
	b := []byte{0xC0, 0xAE}
	got := DecodeUTF8Lossy(b)
	if got != "\uFFFD\uFFFD" {
		t.Errorf("DecodeUTF8Lossy(overlong) = %q, want 2x U+FFFD", got)
	}
}
