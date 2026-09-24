package jscompat

import "strings"

// =============================================================================
// UTF-8 有损解码
// =============================================================================
//
// 参考实现是 Node 的 `Buffer.prototype.toString("utf8")`，它遵循 Unicode 的
// 「最大子部分」（maximal subpart）规则：
//
//	E4 B8         → 一个 U+FFFD（截断的序列整体算一个）
//	E4 B8 2D 41   → U+FFFD + "-A"（0x2D 不是合法续字节，子部分停在 E4 B8）
//	FF FE FD      → 三个 U+FFFD（三个非法起始字节各自成组）
//	E4 B8 E4 B8   → 两个 U+FFFD
//
// Go 标准库的两个候选都不等价：`utf8.DecodeRune` 恒返回 size=1（会多报替换
// 字符），`strings.ToValidUTF8` 把**连续**非法字节折叠成一个（会少报）。
//
// 这个差别是可观测的：会话文件按块读取，块边界可能正好落在一个多字节字符
// 中间，于是「每块单独解码」与「整个文件一起解码」的结果不同。要逐字节对齐
// 上游，分块方式与解码算法都得对齐。
func DecodeUTF8Lossy(b []byte) string {
	if len(b) == 0 {
		return ""
	}
	var sb strings.Builder
	sb.Grow(len(b))
	i := 0
	for i < len(b) {
		c := b[i]
		if c < 0x80 {
			sb.WriteByte(c)
			i++
			continue
		}

		// 首字节决定后续需要几个续字节，以及第二个字节的合法区间
		// （区间收紧是为了排除过长编码与 UTF-16 代理区）。
		var need int
		var lo, hi byte
		switch {
		case c >= 0xC2 && c <= 0xDF:
			need, lo, hi = 1, 0x80, 0xBF
		case c == 0xE0:
			need, lo, hi = 2, 0xA0, 0xBF
		case c >= 0xE1 && c <= 0xEC:
			need, lo, hi = 2, 0x80, 0xBF
		case c == 0xED:
			need, lo, hi = 2, 0x80, 0x9F
		case c >= 0xEE && c <= 0xEF:
			need, lo, hi = 2, 0x80, 0xBF
		case c == 0xF0:
			need, lo, hi = 3, 0x90, 0xBF
		case c >= 0xF1 && c <= 0xF3:
			need, lo, hi = 3, 0x80, 0xBF
		case c == 0xF4:
			need, lo, hi = 3, 0x80, 0x8F
		default:
			// 0x80–0xC1（孤立续字节 / 过长编码起始）、0xF5–0xFF：非法起始字节
			sb.WriteString("\uFFFD")
			i++
			continue
		}

		// 尽量往后吃，吃到第一个不合法或文件尾为止——吃掉的这截就是最大子部分。
		j := i + 1
		complete := true
		for k := 0; k < need; k++ {
			if j >= len(b) {
				complete = false
				break
			}
			d := b[j]
			ok := false
			if k == 0 {
				ok = d >= lo && d <= hi
			} else {
				ok = d >= 0x80 && d <= 0xBF
			}
			if !ok {
				complete = false
				break
			}
			j++
		}

		if complete {
			sb.Write(b[i:j])
			i = j
			continue
		}
		consumed := j - i
		if consumed < 1 {
			consumed = 1
		}
		sb.WriteString("\uFFFD")
		i += consumed
	}
	return sb.String()
}
