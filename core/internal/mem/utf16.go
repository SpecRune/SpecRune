package mem

import "specrune/internal/jscompat"

// =============================================================================
// JS 字符串偏移量：UTF-16 码元
// =============================================================================
//
// JS 字符串是 UTF-16 码元序列，`str.length` 与 `str.slice(a, b)` 都以码元为
// 单位。Go 字符串是 UTF-8 字节序列，两者的偏移量只在纯 ASCII 下重合。
//
// 这个差别在本包里是可观测的，不是学术问题：`maxChars` / `chunkChars` 这类
// 预算是按 JS 码元定的（默认 6000 / 400）。若用字节当单位，一段中文的
// 「400」会变成只有 133 个字——摘录长度直接差三倍，而这恰恰是主要使用场景。
//
// 所以：凡是**由 JS 的字符串长度或下标驱动的**算术，一律走这里的码元换算。
// 凡是纯子串查找（strings.Contains / strings.Index）则不必——UTF-8 是自同
// 步的，ASCII 针不会匹配进多字节序列内部，查找结果本身不受单位影响，只有
// 「报告的偏移量单位」需要换算。
//
// 换算规则与那处已知偏差（码元刀口落在星形字符中间）写在 jscompat 里。

// byteToUnit 把 text 中的字节偏移量换算成 UTF-16 码元偏移量。
func byteToUnit(text string, byteOff int) int { return jscompat.ByteToUnit(text, byteOff) }

// unitToByte 把 UTF-16 码元偏移量换算成字节偏移量。
func unitToByte(text string, unitOff int) int { return jscompat.UnitToByte(text, unitOff) }

// unitSlice 等价于 JS 的 `text.slice(start, end)`（单位为码元）。
func unitSlice(text string, start, end int) string { return jscompat.UnitSlice(text, start, end) }

// runeUnits 是一个字符占用的 UTF-16 码元数（BMP 1，星形 2）。
func runeUnits(r rune) int { return jscompat.RuneUnits(r) }
