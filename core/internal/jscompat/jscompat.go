// Package jscompat 收拢「与 JavaScript 运行时逐位等价」的那几个原语。
//
// 存在理由：本仓有两个上游——mem 对译上游的 Node 实现，specrune 对译上游的 Python 实现
// （req:architecture#disk-key-background）。两边都要求磁盘格式、比较规则、时间格式与上游
// 互相认得出对方写下的东西。这些规则里有一小撮是语言语义而不是业务逻辑——大小写折叠用
// 完整映射还是简单映射、字符串长度按 UTF-16 码元还是按字节、仅日期的时间戳按 UTC 还是按
// 本地——它们只能照着对应运行时的规范实现，而且必须只有一份实现：同一个转换在两个包里有
// 两种行为，就会出现「同一份日志两处投影不同」的幽灵 bug，且每处单独看都自洽。
//
// 两个上游在这些点上的结论一致，所以一份实现同时服务两边：toLowerCase() 与 str.lower()
// 都走完整大小写映射（req:architecture#disk-key-case-forks），UTF-16 偏移与仅日期时间戳的
// 判定则是 JS 侧语义，specrune 不经手那两条。
//
// 因此这里的函数不做「顺手优化」：每一条偏离上游的可疑之处都写在注释里，并附判定依据。
package jscompat

import (
	"strings"
	"unicode/utf16"

	"golang.org/x/text/cases"
	"golang.org/x/text/language"
)

// lowerCaser 是语言无关的完整小写映射。language.Und 表示语言无关——JS 的 toLowerCase 同样
// 是语言无关的（带语言的是 toLocaleLowerCase）。
var lowerCaser = cases.Lower(language.Und)

// LowerCase 等价于 JS 的 `String.prototype.toLowerCase()`。
//
// Go 的 strings.ToLower 用的是 Unicode 简单大小写映射，JS 用的是完整映射。两者在 U+0130（İ）
// 这类字符上不一致：
//
//	"İstanbul".toLowerCase()      → "i̇stanbul"（i + U+0307 组合点）
//	strings.ToLower("İstanbul")   → "istanbul"
//
// 后果不是「两边都匹配不上」，而是一边匹配、另一边不匹配。要一致就得用完整映射。
func LowerCase(s string) string {
	// 纯 ASCII 走快路径：绝大多数路径、命令名、工具名都是 ASCII。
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

// UTF16Length 返回 JS 语义下的字符串长度。
//
// JS 的 String.prototype.length 数的是 UTF-16 码元：BMP 内 1 个，补充平面（emoji 等）2 个。
// len() 会把中文按 3 倍算，utf8.RuneCountInString 又会把 emoji 少算一倍。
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
// 一处已知且不可避免的偏差：码元偏移量可能落在代理对中间（截断点是星形字符的高位代理）。
// JS 会切出一个孤立的代理码元（序列化成 \udXXX），Go 的字符串无法表示孤立代理，这里向前取整
// 到完整字符，于是截断处最多比 JS 少一个字符。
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

// jsSpaceCutset 是 ECMAScript 的 WhiteSpace + LineTerminator。
//
// 与 Go 的 unicode.IsSpace 不完全相同：JS 多一个 U+FEFF（BOM），少一个 U+0085。真实文件里
// BOM 真的会出现，所以按 JS 的集合来。
const jsSpaceCutset = "\t\n\v\f\r \u00a0\u1680\u2000\u2001\u2002\u2003\u2004" +
	"\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000\ufeff"

// Trim 等价于 JS 的 `String.prototype.trim()`。
func Trim(s string) string { return strings.Trim(s, jsSpaceCutset) }

// IsSpace 判断 r 是否属于 ECMAScript 的 WhiteSpace + LineTerminator（即 JS 的 `\s`）。
//
// 判定只有这一份实现，值域直接由 jsSpaceCutset 导出：多份各自维护的字符清单，任何一侧补进
// 新码点，其余就会静默分叉。
func IsSpace(r rune) bool { return strings.ContainsRune(jsSpaceCutset, r) }

// LocaleCompare 等价于 `a.localeCompare(b)` 的符号。
//
// 这里用码点序近似。已知差异：ICU 排序与码点序在标点的相对顺序（按 DUCET 可变字符序列，例如
// `.` 在 `+` 之前，而码点序里 `+`(0x2B) 在 `.`(0x2E) 之前）与同字母大小写（ICU 里 `z` < `Z`，
// 码点序相反）上不同，但两者都要求同一位置出现这类差异才显现。
//
// 本项目的调用点（会话 id、任务名、ISO 时间戳）都属于 `[A-Za-z0-9._:-]`，其中大小写差异在
// 实践中不存在（id 由我们生成，全是小写），标点差异需要同一位置既有一个 `+` 又有一个 `.`
// 且前文全等——生成不出这种输入。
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
