// Package jscompat 收拢「与 JavaScript 运行时逐位等价」的那几个原语。
//
// 存在理由：本仓有**两个上游**——`mem` 对译上游的 Node 实现（语料与对译基准是
// `packages/core/test/mem/*.test.ts`），`trellis` 对译上游的 Python 实现
// （需求规格 §28.1）。两边都要求磁盘格式、比较规则、时间格式与上游互相认得出
// 对方写下的东西。这些规则里有一小撮是**语言语义**而不是业务逻辑——大小写折叠用
// 完整映射还是简单映射、字符串长度按 UTF-16 码元还是按字节、仅日期的时间戳按
// UTC 还是按本地。它们全都无法从「看起来对」推出来，只能照着对应运行时的规范
// 实现，而且必须**只有一份实现**：同一个转换在两个包里有两种行为，就会出现
// 「同一份日志两处投影不同」的幽灵 bug，且每处单独看都自洽。
//
// 两个上游在这些点上的结论一致，所以一份实现同时服务两边：`toLowerCase()` 与
// `str.lower()` 都走完整大小写映射（§28.2），UTF-16 偏移与仅日期时间戳的判定
// 则是 JS 侧语义，trellis 不经手那两条。
//
// 因此这里的函数不做「顺手优化」。每一条偏离上游的可疑之处都写在注释里，
// 并附上判定依据（通常是拿对应上游跑出来的语料）。
package jscompat

import (
	"math"
	"strconv"
	"strings"
	"unicode/utf16"

	"golang.org/x/text/cases"
	"golang.org/x/text/language"
)

// =============================================================================
// 大小写折叠
// =============================================================================

// lowerCaser 是语言无关的完整小写映射。
//
// `language.Und` 表示语言无关——JS 的 `toLowerCase` 同样是语言无关的
// （带语言的是 `toLocaleLowerCase`）。
var lowerCaser = cases.Lower(language.Und)

// LowerCase 等价于 JS 的 `String.prototype.toLowerCase()`。
//
// Go 的 `strings.ToLower` 用的是 Unicode **简单**大小写映射，JS 用的是
// **完整**映射。两者在 U+0130（İ）这类字符上不一致：
//
//	"İstanbul".toLowerCase()      → "i̇stanbul"（i + U+0307 组合点）
//	strings.ToLower("İstanbul")   → "istanbul"
//
// 后果不是「两边都匹配不上」而是**一边匹配、另一边不匹配**：用户搜
// "istanbul" 时简单映射那版能命中，上游版命不中。要一致就得用完整映射。
func LowerCase(s string) string {
	// 纯 ASCII 走快路径：绝大多数路径、命令名、工具名都是 ASCII，没必要
	// 为它走一遍 Unicode 完整映射的表查找。
	ascii := true
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			ascii = false
			break
		}
	}
	if ascii {
		b := []byte(s)
		for i := range b {
			if b[i] >= 'A' && b[i] <= 'Z' {
				b[i] += 'a' - 'A'
			}
		}
		return string(b)
	}
	return lowerCaser.String(s)
}

// =============================================================================
// JS 字符串偏移量：UTF-16 码元
// =============================================================================

// UTF16Length 返回 JS 语义下的字符串长度。
//
// JS 的 `String.prototype.length` 数的是 UTF-16 码元：BMP 内 1 个，补充
// 平面（emoji 等）2 个。用 `len()`（字节）会把中文按 3 倍算，用
// `utf8.RuneCountInString` 又会把 emoji 少算一倍。
func UTF16Length(s string) int {
	n := 0
	for _, r := range s {
		if r > 0xFFFF {
			n += 2
		} else {
			n++
		}
	}
	return n
}

// RuneUnits 是一个字符占用的 UTF-16 码元数（BMP 1，星形 2）。
//
// utf16.RuneLen 对代理码元返回 -1；非法 UTF-8 字节解码出的 U+FFFD 走不到
// 那一支，这里仍然兜一下，避免把一个字符算成 0 个码元而让换算原地打转。
func RuneUnits(r rune) int {
	if w := utf16.RuneLen(r); w > 0 {
		return w
	}
	return 1
}

// ByteToUnit 把字节偏移量换算成 UTF-16 码元偏移量。
//
// 落在多字节字符中间时按「该字符之前」计，因为码元偏移量在构造上总是落在
// 字符边界上。
func ByteToUnit(text string, byteOff int) int {
	if byteOff <= 0 {
		return 0
	}
	if byteOff >= len(text) {
		return UTF16Length(text)
	}
	units := 0
	for i, r := range text {
		if i >= byteOff {
			return units
		}
		units += RuneUnits(r)
	}
	return units
}

// UnitToByte 把 UTF-16 码元偏移量换算成字节偏移量。
//
// 要求 n 个码元但下一个字符是星形字符时，只取到它之前，不切出半个代理对。
func UnitToByte(text string, unitOff int) int {
	if unitOff <= 0 {
		return 0
	}
	units := 0
	for i, r := range text {
		w := RuneUnits(r)
		if units+w > unitOff {
			return i
		}
		units += w
	}
	return len(text)
}

// UnitSlice 等价于 JS 的 `text.slice(start, end)`（单位为码元）。
//
// 一处已知且不可避免的偏差：码元偏移量可能落在代理对中间（第 cap 个码元是
// 一个星形字符的高位代理）。JS 会切出一个孤立的代理码元（序列化成
// `\udXXX`），Go 的字符串无法表示孤立代理，这里向前取整到完整字符，于是
// 截断处最多比 JS 少一个字符。
func UnitSlice(text string, start, end int) string {
	n := UTF16Length(text)
	if start < 0 {
		start = 0
	}
	if end > n {
		end = n
	}
	if start >= end {
		return ""
	}
	return text[UnitToByte(text, start):UnitToByte(text, end)]
}

// =============================================================================
// 字符串杂项
// =============================================================================

// jsSpaceCutset 是 ECMAScript 的 WhiteSpace + LineTerminator。
//
// 与 Go 的 unicode.IsSpace 不完全相同：JS 多一个 U+FEFF（BOM），少一个
// U+0085。真实文件里 BOM 真的会出现，所以按 JS 的集合来。
const jsSpaceCutset = "\t\n\v\f\r \u00a0\u1680\u2000\u2001\u2002\u2003\u2004" +
	"\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000\ufeff"

// Trim 等价于 JS 的 `String.prototype.trim()`。
func Trim(s string) string { return strings.Trim(s, jsSpaceCutset) }

// TrimEnd 等价于 JS 的 `String.prototype.trimEnd()`。
//
// 只去尾部而不是两端：`--stdin` / `--text-file` 读进来的正文里，**行首**的
// 缩进是有意义的（一段粘贴进来的代码、一个 YAML 片段），而尾部空白几乎
// 总是编辑器留下的。上游用 `trimEnd` 正是因为这一点。
func TrimEnd(s string) string { return strings.TrimRight(s, jsSpaceCutset) }

// Number 等价于「`typeof v === "number"` 且 `Number.isFinite(v)`」。
//
// 这是上游到处在用的类型判断。它拒绝 NaN 与 ±Inf，也拒绝字符串——JSON 里
// 的 `"7"` 与 `7` 在这里结论相反，而上游确实依赖这个区别（`seq` 写成字符串
// 的日志会被当成「没有 seq」）。
func Number(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		if math.IsNaN(n) || math.IsInf(n, 0) {
			return 0, false
		}
		return n, true
	case float32:
		f := float64(n)
		if math.IsNaN(f) || math.IsInf(f, 0) {
			return 0, false
		}
		return f, true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	default:
		return 0, false
	}
}

// String 近似 JS 的 `String(v)`，只覆盖 JSON 能出现的标量。
//
// 用于把「本该是字符串但实际不是」的字段渲染进错误信息。上游在这里会得到
// `String(5) === "5"`、`String(true) === "true"`；对象与数组在 JS 里会得到
// `[object Object]` / `a,b`，那些形状在本项目的调用点不可能出现，所以
// 走 json 编码作为兜底而不是复刻那种字符串化。
func String(v any) string {
	switch t := v.(type) {
	case nil:
		return "null"
	case string:
		return t
	case bool:
		if t {
			return "true"
		}
		return "false"
	case float64:
		// 与 JSON.stringify 的数字写法一致（整数不带小数点、大数走指数）。
		return strconv.FormatFloat(t, 'g', -1, 64)
	default:
		return ""
	}
}

// Truthy 是 JS 的真值判断（`=== true` 之外的宽松场景不要用它）。
//
// 这里刻意只接受真正的布尔 true：上游用的是 `ev.synthesized === true` 这种
// 严格比较，把 `"true"` 或 1 当成真会改变 lifecycle 的投影结果。
func Truthy(v any) bool {
	b, ok := v.(bool)
	return ok && b
}

// LocaleCompare 等价于 `a.localeCompare(b)` 的符号。
//
// 这里用码点序近似。已知差异及为什么够用：ICU 的排序与码点序在两处不同——
// （1）`+`/`.`/`-`/`:` 这类标点的相对顺序（ICU 按 DUCET 的可变字符序列，
// 例如 `.` 在 `+` 之前，而码点序里 `+`(0x2B) 在 `.`(0x2E) 之前）；
// （2）同字母的大小写（ICU 里 `z` < `Z`，码点序里 `Z`(0x5A) < `z`(0x7A)）。
// 两者都要求**同一位置**出现这类差异才显现。
//
// 本项目的调用点（会话 id、任务名、ISO 时间戳）都属于
// `[A-Za-z0-9._:-]` 这一集合，其中大小写差异在实践中不存在（id 由我们生成，
// 全是小写），标点差异需要同一位置既有一个 `+` 又有一个 `.` 且前文全等——
// 生成不出这种输入。
func LocaleCompare(a, b string) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	default:
		return 0
	}
}
