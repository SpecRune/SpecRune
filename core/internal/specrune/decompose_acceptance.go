package specrune

import (
	"regexp"
	"strings"

	"specrune/internal/jscompat"
)

var (
	acceptanceTitle        = regexp.MustCompile(`(?i)^(?:验收标准|acceptance criteria)(?:[ \t]*(?:\(([^()（）]+)\)|（([^()（）]+)）))?(?:[ \t]+#+)?$`)
	acceptanceMarker       = regexp.MustCompile(`^([-*+]|(\d{1,9})[.)])(?:[ \t]+|$)`)
	acceptanceCheck        = regexp.MustCompile(`^\[[ \txX]\](?:[ \t]|$)`)
	acceptanceRule         = regexp.MustCompile(`^(?:-(?:[ \t]*-){2,}|\*(?:[ \t]*\*){2,}|_(?:[ \t]*_){2,})$`)
	acceptanceBlockStart   = regexp.MustCompile(`^(?:#{1,6}(?:[ \t]|$)|>|\[\^[^\]]+\]:)`)
	acceptanceTableDivider = regexp.MustCompile(`^\|?[ \t]*:?-+:?[ \t]*(?:\|[ \t]*:?-+:?[ \t]*)*\|?$`)
	acceptanceInline       = regexp.MustCompile(`\\.|\x60+|<!--`)
)

// 只去掉标题内的真实注释，反引号和转义里的示例标记仍是可见正文。
func visibleAcceptanceHeading(text string) string {
	if !strings.Contains(text, "<!--") {
		return text
	}
	var visible strings.Builder
	var code string
	start := 0
	for _, span := range acceptanceInline.FindAllStringIndex(text, -1) {
		i, j := span[0], span[1]
		if i < start {
			continue
		}
		token := text[i:j]
		switch {
		case code != "":
			if token == code {
				code = ""
			}
		case token[0] == '`':
			code = token
		case token == "<!--":
			visible.WriteString(text[start:i])
			end := strings.Index(text[j:], "-->")
			if end < 0 {
				return visible.String()
			}
			start = j + end + 3
		}
	}
	visible.WriteString(text[start:])
	return visible.String()
}

func isAcceptanceTitle(text string) bool {
	text = jscompat.Trim(visibleAcceptanceHeading(text))
	m := acceptanceTitle.FindStringSubmatch(sectionNumPrefixRe.ReplaceAllString(text, ""))
	if m == nil {
		return false
	}
	note := m[1] + m[2]
	return note == "" || jscompat.Trim(note) != ""
}

// 列表层级按正文开始列记录。制表符推进到下一个四列边界，不能按字节数计算。
func acceptanceColumn(prefix string, col int) int {
	for _, ch := range prefix {
		if ch == '\t' {
			col += 4 - col%4
		} else {
			col++
		}
	}
	return col
}

type acceptanceLevels []int

func (levels acceptanceLevels) base() int {
	return levels[len(levels)-1]
}

// 同一行可以连续开启多层列表。空项和首行是缩进代码的项，续行都从标记后一列开始。
func (levels *acceptanceLevels) listBody(body string, indent int, paragraph bool) (text string, unordered, code bool) {
	for {
		m := acceptanceMarker.FindStringSubmatch(body)
		if m == nil {
			return body, unordered, false
		}
		// 只有非空的无序项或从 1 开始的有序项能打断同层段落。
		if paragraph && (m[0] == body || m[2] != "" && strings.TrimLeft(m[2], "0") != "1") {
			return body, unordered, false
		}
		paragraph = false
		unordered = m[2] == ""
		end := indent + len(m[1])
		indent = acceptanceColumn(m[0], indent)
		if indent-end > 4 {
			*levels = append(*levels, end+1)
			return "", false, true
		}
		*levels = append(*levels, max(indent, end+1))
		body = body[len(m[0]):]
	}
}

const acceptanceOpenTag = `<[a-z][a-z0-9-]*(?:[ \t]+[a-z_:][a-z0-9_.:-]*(?:[ \t]*=[ \t]*(?:"[^"]*"|'[^']*'|[^\x00-\x20"'=<>\x60]+))?)*[ \t]*/?>`

var (
	acceptanceRawStart    = regexp.MustCompile(`(?i)^<(?:pre|script|style|textarea)(?:[ \t>]|$)`)
	acceptanceRawToken    = regexp.MustCompile(`(?i)` + acceptanceOpenTag + `|</(?:pre|script|style|textarea)>`)
	acceptanceHTMLTag     = regexp.MustCompile(`(?i)^(?:` + acceptanceOpenTag + `|</[a-z][a-z0-9-]*[ \t]*>)$`)
	acceptanceDeclaration = regexp.MustCompile(`(?i)^<![a-z]`)
	acceptanceBlockTag    = regexp.MustCompile(`(?i)^</?(?:address|article|aside|base|basefont|blockquote|body|caption|center|col|colgroup|dd|details|dialog|dir|div|dl|dt|` +
		`fieldset|figcaption|figure|footer|form|frame|frameset|h[1-6]|head|header|hr|html|iframe|legend|li|link|main|menu|menuitem|nav|noframes|ol|optgroup|option|` +
		`p|param|search|section|summary|table|tbody|td|tfoot|th|thead|title|tr|track|ul)(?:[ \t]|/?>|$)`)
)

// 普通 HTML 块到空行结束。独占一行的行内标签不能打断普通段落。
func acceptanceHTMLEnd(body string, paragraph bool) string {
	switch {
	case !strings.HasPrefix(body, "<"):
		return ""
	case strings.HasPrefix(body, "<!--"):
		return "-->"
	case strings.HasPrefix(body, "<![CDATA["):
		return "]]>"
	case strings.HasPrefix(body, "<?"):
		return "?>"
	case acceptanceDeclaration.MatchString(body):
		return ">"
	case acceptanceRawStart.MatchString(body):
		return "raw"
	case acceptanceBlockTag.MatchString(body), !paragraph && acceptanceHTMLTag.MatchString(body):
		return "blank"
	}
	return ""
}

func acceptanceHTMLClosed(line, end string) bool {
	switch end {
	case "blank":
		return false
	case "raw":
		// 完整跳过开标签，以免把属性引号里的闭标签当作示例结束。
		for _, tag := range acceptanceRawToken.FindAllString(line, -1) {
			if strings.HasPrefix(tag, "</") {
				return true
			}
		}
		return false
	}
	return strings.Contains(line, end)
}

// 与 Goal 的 acceptanceCriteria 共用 testdata/goal-acceptance.json。这里只取结构计数，
// 不把 Goal 的排版诊断带到普通任务，也不改变交付物和设计文档的章节口径。
func countAcceptanceCriteria(prd string) int {
	levels := acceptanceLevels{0}
	var fence fenceState
	var fenceBase, htmlBase, count int
	var html string
	type block struct {
		kind         string
		base         int
		numberedTask bool
	}
	var prev block
	active := false
	prd = strings.ReplaceAll(strings.TrimPrefix(prd, "\uFEFF"), "\r\n", "\n")
	for raw := range strings.SplitSeq(strings.ReplaceAll(prd, "\r", "\n"), "\n") {
		left := strings.TrimLeft(raw, " \t")
		indent := acceptanceColumn(raw[:len(raw)-len(left)], 0)
		item := strings.TrimRight(left, " \t")
		if html == "blank" && (item == "" || indent < htmlBase) {
			html = ""
		}
		last := prev
		prev = block{}
		if item == "" {
			if last.kind == "empty" {
				levels = levels[:len(levels)-1]
			}
			continue
		}

		depth := len(levels)
		for indent < levels.base() {
			levels = levels[:len(levels)-1]
		}
		base := levels.base()
		if html != "" {
			if acceptanceHTMLClosed(item, html) {
				html = ""
			}
			continue
		}
		if indent-base >= 4 {
			if last.base == base && last.kind != "table" {
				prev = last
			}
			continue
		}
		if fence.length > 0 && base == fenceBase {
			// item 已去掉行尾空格和制表符。全角空格等属于代码，不能关闭围栏。
			if item[len(item)-1] == fence.char {
				fence.fenceLine(item)
			}
			continue
		}
		fence = fenceState{}
		if acceptanceRule.MatchString(item) {
			continue
		}

		paragraph := last.kind == "paragraph" && last.base == base
		body, unordered, code := levels.listBody(item, indent, paragraph && !last.numberedTask)
		if code {
			continue
		}
		col := levels.base()
		if body == "" {
			prev = block{kind: "empty", base: col}
			continue
		}
		listed := body != item
		if end := acceptanceHTMLEnd(body, !listed && paragraph); end != "" {
			if !acceptanceHTMLClosed(body, end) {
				html, htmlBase = end, col
			}
			continue
		}
		if fence.fenceLine(body) {
			fenceBase = col
			continue
		}
		if base == 0 && (strings.HasPrefix(item, "## ") || strings.HasPrefix(item, "##\t")) {
			active = isAcceptanceTitle(item[2:])
			continue
		}

		prev = block{kind: "paragraph", base: col}
		switch {
		case active && listed && acceptanceCheck.MatchString(body):
			count++
			// 复选框后的编号本身可以开列表，后续子项可直接从 2 开始。
			prev.numberedTask = unordered && acceptanceMarker.MatchString(strings.TrimLeft(body[3:], " \t"))
		case acceptanceBlockStart.MatchString(body) || acceptanceRule.MatchString(body):
			prev = block{}
		case !listed && paragraph && (strings.Trim(body, "=") == "" || strings.Trim(body, "-") == ""):
			prev = block{}
		case !listed && last.base == base && strings.Contains(body, "|") && (last.kind == "table" || paragraph && acceptanceTableDivider.MatchString(body)):
			prev.kind = "table"
		case !listed && last.kind == "paragraph" && last.base > base:
			// 省略缩进的普通续行仍属于上一层，下一行可能重新缩进。
			levels = levels[:depth]
			prev = last
		}
	}
	return count
}
