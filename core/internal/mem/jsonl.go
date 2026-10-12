package mem

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
)

// =============================================================================
// JSONL 流式读取
// =============================================================================
//
// 会话文件动辄几十 MB，读取必须满足两点：
//
//  1. **有界内存**：按 256 KB 窗口推进，跨块的行靠 leftover 拼接，不整文件载入。
//  2. **可提前停止**：只要文件头部信息时（读标题、读首条时间戳），访问器返回
//     true 就立刻收手，不再空读余下的几十 MB。
//
// 另外有一条 0x7b 快速拒绝：JSONL 事件行几乎都以 `{` 开头，首字节不是它的行
// 是空行 / 日志前言 / 半截写入，直接跳过，不付 JSON 解析的代价。

const jsonlChunkSize = 256 * 1024

// jsonlMaxLeftover 是跨块 leftover 的上界，超过即判定为「这一行超长」并丢弃。
//
// 取 64 个 chunk（16 MB）：这是**防畸形文件，不是限行宽**。工具输出整段嵌进
// 事件行时，合法的单行常有几 MB，上界必须远大于它，否则会误伤正常内容；
// 而一旦某行真的无界增长，read 循环会吃穿内存——`:15` 承诺的「有界内存」就
// 成了空话。超限的处理与坏行一致：静默丢弃，跳到下一个换行重新同步。
const jsonlMaxLeftover = 64 * jsonlChunkSize

// jsonlOpenBrace 是 '{'。
//
// 上游用 `line.charCodeAt(0) !== 0x7b` 判断，我比对首**字节**。两者等价：
// 0x7b 作为 UTF-8 首字节只能来自 ASCII 的 `{`，任何以多字节字符或非法字节
// 开头的行，其首字节都不可能是 0x7b。
const jsonlOpenBrace = 0x7b

// JSONLVisitor 访问每一行解析出的顶层对象；返回 true 表示停止遍历。
//
// 顶层一定是对象：能走到这里的行首字节都是 `{`，而只有对象能长这样。
type JSONLVisitor func(obj map[string]any) bool

// ReadJSONL 逐行遍历 JSONL 文件。坏行静默跳过，打不开就直接返回。
//
// 分块同步读取：每读一块就**单独**做一次有损解码再与 leftover 拼接。这一点
// 不是实现细节而是语义的一部分——若某个多字节字符正好被切在块边界上，逐块
// 解码会产出两个 U+FFFD，整体解码只会产出一个。上游就是这么解码的，所以这里
// 也照做（见 utf8lossy.go）。
func ReadJSONL(file string, visit JSONLVisitor) {
	f, err := os.Open(file)
	if err != nil {
		return
	}
	defer func() { _ = f.Close() }()

	buf := make([]byte, jsonlChunkSize)
	leftover := ""
	// overlong 为 true 表示 leftover 已被判定为一个超长行，正在丢弃它直到
	// 下一个换行重新同步。这段丢弃不付解码与 JSON 解析的代价，但仍在 read
	// 循环内推进，因此不会吞掉访问器返 true 的提前收手机会。
	overlong := false
	stop := false

	for !stop {
		n, err := f.Read(buf)
		if n == 0 {
			if err != nil {
				break
			}
			continue
		}
		start := 0
		if overlong {
			i := bytes.IndexByte(buf[:n], '\n')
			if i < 0 {
				continue
			}
			// 换行之前的字节属于那条超长行，整段丢弃；换行之后的字节回到
			// 正常解析路径，如同它是一条新行的开头。
			overlong = false
			leftover = ""
			start = i + 1
		}
		chunk := leftover + decodeUTF8Lossy(buf[start:n])
		from := 0
		for {
			rel := strings.IndexByte(chunk[from:], '\n')
			if rel < 0 {
				leftover = chunk[from:]
				if len(leftover) > jsonlMaxLeftover {
					// 这一行超长：丢弃已缓冲内容并跳到下一个换行重新同步。
					// 与坏行同一处理——静默跳过，绝不返回错误。
					leftover = ""
					overlong = true
				}
				break
			}
			nl := from + rel
			line := chunk[from:nl]
			from = nl + 1

			// 空行与首字节非 `{` 的行跳过。注意空行判断要在快速拒绝之前，
			// 否则空行的 line[0] 会越界。
			if len(line) == 0 {
				continue
			}
			if line[0] != jsonlOpenBrace {
				continue
			}
			var obj map[string]any
			if err := json.Unmarshal([]byte(line), &obj); err != nil || obj == nil {
				continue
			}
			if visit(obj) {
				stop = true
				break
			}
		}
	}

	// 文件末尾没有换行符时，最后那截残行也要处理——但已经主动停止的话就不再
	// 碰它，保持「停止即不再读取」的语义。
	if !stop && leftover != "" {
		line := leftover
		if len(line) > 0 && line[0] == jsonlOpenBrace {
			var obj map[string]any
			if err := json.Unmarshal([]byte(line), &obj); err == nil && obj != nil {
				visit(obj)
			}
		}
	}
}

// ReadJSONLFirst 只读第一个可解析对象。
func ReadJSONLFirst(file string) (map[string]any, bool) {
	var result map[string]any
	var found bool
	ReadJSONL(file, func(obj map[string]any) bool {
		result = obj
		found = true
		return true
	})
	return result, found
}

// FindInJSONL 找第一个满足条件的对象，最多扫描 maxLines 行。
func FindInJSONL(file string, pred func(map[string]any) bool, maxLines int) (map[string]any, bool) {
	if maxLines <= 0 {
		maxLines = 200
	}
	count := 0
	var hit map[string]any
	var found bool
	ReadJSONL(file, func(obj map[string]any) bool {
		count++
		if pred(obj) {
			hit = obj
			found = true
			return true
		}
		return count >= maxLines
	})
	return hit, found
}

// ReadJSONFile 整体读取并解析一个 JSON 文件；读失败或解析失败都返回 false。
// 调用方负责校验形状。
func ReadJSONFile(file string) (any, bool) {
	raw, err := os.ReadFile(file)
	if err != nil {
		return nil, false
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return nil, false
	}
	return v, true
}
