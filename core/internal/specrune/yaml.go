package specrune

import (
	"fmt"
	"strconv"
	"strings"
)

// ParseYAMLSubset 解析 `.specrune/config.yaml` 用到的 YAML 子集。
//
// 为什么自建而不引第三方 YAML 库：本文件实际只使用
// 注释、`key: value` 标量、缩进嵌套、块序列（`- item`）、
// 内联序列（`[a, b]`）、单/双引号字符串 与 布尔/整数。
// 用一个受控的解析器覆盖这几种形态，比引入完整 YAML 实现更可预测，
// 也避免把「YAML 的哪些边界行为算合法」这件事外包出去。
//
// 不支持的形态（会明确报错而不是静默产生错误结果）：
// 多行标量（`|` / `>`）、锚点与别名（`&` / `*`）、标签（`!!`）。
func ParseYAMLSubset(text string) (map[string]any, error) {
	lines := scanYAMLLines(text)
	if err := rejectUnsupportedYAML(lines); err != nil {
		return nil, err
	}
	v, _, err := parseYAMLBlock(lines, 0, 0)
	if err != nil {
		return nil, err
	}
	if v == nil {
		return map[string]any{}, nil
	}
	m, ok := v.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("顶层结构必须是映射，实际是 %T", v)
	}
	return m, nil
}

// rejectUnsupportedYAML 让注释里承诺的「明确报错」成为事实：锚点、别名、标签
// 不静默降级成标量文本。
func rejectUnsupportedYAML(lines []yamlLine) error {
	for _, ln := range lines {
		item := strings.TrimSpace(strings.TrimPrefix(ln.text, "-"))
		_, value, _ := splitYAMLKey(item)
		if value == "" {
			value = item
		}
		for _, mark := range []string{"&", "*", "!!"} {
			if strings.HasPrefix(value, mark) {
				return &yamlSyntaxError{Line: ln.num, Problem: "用了不支持的 YAML 形态（锚点/别名/标签）", Detail: ln.text}
			}
		}
	}
	return nil
}

// yamlSyntaxError 是 ParseYAMLSubset 的语法错误。Detail 是出错的原文行，可能含
// 配置值，只进 Error()；面向用户的诊断用 Location()，要留在错误链里的用 locationOnly()，
// 都不回显原文。
type yamlSyntaxError struct {
	Line    int
	Problem string
	Detail  string
}

func (e *yamlSyntaxError) Error() string {
	if e.Detail == "" {
		return e.Location()
	}
	return e.Location() + ": " + strconv.Quote(e.Detail)
}

// Location 是不含原文的定位文本：「第 N 行」加问题。
func (e *yamlSyntaxError) Location() string {
	return fmt.Sprintf("第 %d 行%s", e.Line, e.Problem)
}

// locationOnly 返回同一个语法错误去掉原文行的副本，给错误对象会离开本包、可能被记录的
// 调用方（用户级配置）用。
func (e *yamlSyntaxError) locationOnly() *yamlSyntaxError {
	return &yamlSyntaxError{Line: e.Line, Problem: e.Problem}
}

type yamlLine struct {
	indent int
	text   string
	num    int
}

func scanYAMLLines(text string) []yamlLine {
	var out []yamlLine
	for i, raw := range strings.Split(text, "\n") {
		line := strings.TrimRight(raw, "\r")
		// 去掉注释（引号内的 # 不算注释）
		line = stripYAMLComment(line)
		if strings.TrimSpace(line) == "" {
			continue
		}
		indent := 0
		for indent < len(line) && line[indent] == ' ' {
			indent++
		}
		out = append(out, yamlLine{
			indent: indent,
			text:   strings.TrimSpace(line),
			num:    i + 1,
		})
	}
	return out
}

// stripYAMLComment 移除行尾注释，处理引号转义。
func stripYAMLComment(line string) string {
	inSingle, inDouble := false, false
	for i := 0; i < len(line); i++ {
		switch line[i] {
		case '\'':
			if !inDouble {
				inSingle = !inSingle
			}
		case '"':
			if !inSingle {
				inDouble = !inDouble
			}
		case '#':
			if !inSingle && !inDouble {
				// `#` 只有在行首或前面是空白时才是注释起始
				if i == 0 || line[i-1] == ' ' || line[i-1] == '\t' {
					return line[:i]
				}
			}
		}
	}
	return line
}

// parseYAMLBlock 解析一个缩进层级上的块。
// 返回解析出的值（map 或 []any）与下一行的索引。
func parseYAMLBlock(lines []yamlLine, start, indent int) (any, int, error) {
	if start >= len(lines) {
		return nil, start, nil
	}
	if strings.HasPrefix(lines[start].text, "- ") || lines[start].text == "-" {
		return parseYAMLSequence(lines, start, indent)
	}
	return parseYAMLMapping(lines, start, indent)
}

func parseYAMLSequence(lines []yamlLine, start, indent int) (any, int, error) {
	var out []any
	i := start
	for i < len(lines) {
		ln := lines[i]
		if ln.indent != indent {
			if ln.indent < indent {
				break
			}
			return nil, i, &yamlSyntaxError{Line: ln.num, Problem: "缩进不一致"}
		}
		if !strings.HasPrefix(ln.text, "- ") && ln.text != "-" {
			break
		}
		item := strings.TrimSpace(strings.TrimPrefix(ln.text, "-"))
		if item == "" {
			// `-` 后面换行：值在下一个更高缩进的块里
			sub, next, err := parseYAMLBlock(lines, i+1, nextIndent(lines, i+1, indent))
			if err != nil {
				return nil, i, err
			}
			out = append(out, sub)
			i = next
			continue
		}
		// 形如 `- key: value` 的内联映射起始
		if k, v, ok := splitYAMLKey(item); ok {
			obj := map[string]any{}
			if v != "" {
				obj[k] = parseYAMLScalar(v)
				i++
			} else {
				sub, next, err := parseYAMLBlock(lines, i+1, nextIndent(lines, i+1, indent))
				if err != nil {
					return nil, i, err
				}
				obj[k] = sub
				i = next
			}
			// 同一序列项下的后续键（缩进更深）
			for i < len(lines) && lines[i].indent > indent {
				k2, v2, ok2 := splitYAMLKey(lines[i].text)
				if !ok2 {
					break
				}
				if v2 != "" {
					obj[k2] = parseYAMLScalar(v2)
					i++
					continue
				}
				sub, next, err := parseYAMLBlock(lines, i+1, nextIndent(lines, i+1, lines[i].indent))
				if err != nil {
					return nil, i, err
				}
				obj[k2] = sub
				i = next
			}
			out = append(out, obj)
			continue
		}
		out = append(out, parseYAMLScalar(item))
		i++
	}
	return out, i, nil
}

func parseYAMLMapping(lines []yamlLine, start, indent int) (any, int, error) {
	out := map[string]any{}
	i := start
	for i < len(lines) {
		ln := lines[i]
		if ln.indent < indent {
			break
		}
		if ln.indent > indent {
			return nil, i, &yamlSyntaxError{Line: ln.num, Problem: fmt.Sprintf("缩进意外加深（期望 %d，实际 %d）", indent, ln.indent)}
		}
		key, value, ok := splitYAMLKey(ln.text)
		if !ok {
			return nil, i, &yamlSyntaxError{Line: ln.num, Problem: "不是合法映射项", Detail: ln.text}
		}
		if value != "" {
			out[key] = parseYAMLScalar(value)
			i++
			continue
		}
		// 值为空 → 取下一个更深缩进的块；若无则视为空 map
		childIndent := nextIndent(lines, i+1, indent)
		if i+1 >= len(lines) || childIndent <= indent {
			out[key] = map[string]any{}
			i++
			continue
		}
		sub, next, err := parseYAMLBlock(lines, i+1, childIndent)
		if err != nil {
			return nil, i, err
		}
		out[key] = sub
		i = next
	}
	return out, i, nil
}

func nextIndent(lines []yamlLine, idx, fallback int) int {
	if idx >= len(lines) {
		return fallback
	}
	return lines[idx].indent
}

// splitYAMLKey 在第一个冒号处切分 `key: value`。
//
// 冒号必须在键之外才算分隔符：`a:b` 是标量，`a: b` 才是映射项。
func splitYAMLKey(text string) (string, string, bool) {
	inSingle, inDouble := false, false
	for i := 0; i < len(text); i++ {
		switch text[i] {
		case '\'':
			if !inDouble {
				inSingle = !inSingle
			}
		case '"':
			if !inSingle {
				inDouble = !inDouble
			}
		case ':':
			if inSingle || inDouble {
				continue
			}
			if i+1 < len(text) && text[i+1] != ' ' && text[i+1] != '\t' {
				continue
			}
			key := strings.TrimSpace(text[:i])
			key = strings.Trim(key, `"'`)
			if key == "" {
				return "", "", false
			}
			return key, strings.TrimSpace(text[i+1:]), true
		}
	}
	return "", "", false
}

func parseYAMLScalar(s string) any {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	// 内联序列 [a, b, c]
	if strings.HasPrefix(s, "[") && strings.HasSuffix(s, "]") {
		inner := strings.TrimSpace(s[1 : len(s)-1])
		if inner == "" {
			return []any{}
		}
		parts := splitFlowItems(inner)
		out := make([]any, 0, len(parts))
		for _, p := range parts {
			out = append(out, parseYAMLScalar(p))
		}
		return out
	}
	// 引号字符串
	if len(s) >= 2 {
		if s[0] == '"' && s[len(s)-1] == '"' {
			if unq, err := strconv.Unquote(s); err == nil {
				return unq
			}
			return s[1 : len(s)-1]
		}
		if s[0] == '\'' && s[len(s)-1] == '\'' {
			// YAML 单引号内 '' 表示一个单引号
			return strings.ReplaceAll(s[1:len(s)-1], "''", "'")
		}
	}
	switch strings.ToLower(s) {
	case "true", "yes", "on":
		return true
	case "false", "no", "off":
		return false
	case "null", "~":
		return nil
	}
	if n, err := strconv.Atoi(s); err == nil {
		return n
	}
	return s
}

// splitFlowItems 按逗号切分内联序列，尊重引号。
func splitFlowItems(s string) []string {
	var out []string
	var cur strings.Builder
	inSingle, inDouble := false, false
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch c {
		case '\'':
			if !inDouble {
				inSingle = !inSingle
			}
		case '"':
			if !inSingle {
				inDouble = !inDouble
			}
		case ',':
			if !inSingle && !inDouble {
				out = append(out, strings.TrimSpace(cur.String()))
				cur.Reset()
				continue
			}
		}
		cur.WriteByte(c)
	}
	if strings.TrimSpace(cur.String()) != "" {
		out = append(out, strings.TrimSpace(cur.String()))
	}
	return out
}

// ParseFrontmatter 解析文件开头的可选 YAML frontmatter。
//
// 上游的规范文件**没有** frontmatter，所以这是本项目的可选扩展：
// 解析失败或不存在都返回空的元数据，绝不因此拒绝一个规范文件。
func ParseFrontmatter(content string) (meta map[string]any, body string, ok bool) {
	normalized := strings.ReplaceAll(content, "\r\n", "\n")
	if !strings.HasPrefix(normalized, "---\n") {
		return nil, content, false
	}
	rest := normalized[len("---\n"):]
	before, after, ok := strings.Cut(rest, "\n---")
	if !ok {
		return nil, content, false
	}
	block := before
	tail := after
	tail = strings.TrimPrefix(tail, "\n")

	parsed, err := ParseYAMLSubset(block)
	if err != nil {
		return nil, content, false
	}
	return parsed, tail, true
}
