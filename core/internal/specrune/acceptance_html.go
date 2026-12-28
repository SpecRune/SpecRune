package specrune

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"specrune/internal/jscompat"
)

const (
	acceptanceTagName  = `[A-Za-z][A-Za-z0-9-]*`
	acceptanceAttr     = `[ \t]+[A-Za-z_:][A-Za-z0-9_.:-]*`
	acceptanceValue    = `[ \t]*=[ \t]*(?:"[^"]*"|'[^']*'|[^\x00-\x20"'=<>\x60]+)`
	acceptanceOpenTag  = `<` + acceptanceTagName + `(?:` + acceptanceAttr + `(?:` + acceptanceValue + `)?)*`
	acceptanceCloseTag = `</` + acceptanceTagName + `[ \t]*>`
	// HTML 名称只折叠 ASCII 大小写。Go 的 (?i)s 也匹配 ſ，不能据此结束原样块。
	acceptanceRawTag = `(?:[sS](?i:cript|tyle)|(?i:pre|textarea))`

	acceptanceHTMLHint = "PRD 中的 HTML 示例或注释未在原层级闭合，请补齐结束标记或改用代码围栏"
	acceptanceTagHint  = "PRD 中的 HTML 标签不完整，请核对属性和引号或改用代码围栏"
	acceptanceRawHint  = "PRD 中的 HTML 属性含原样块结束标记，无法确认验收清单范围，请改用代码围栏"
)

var (
	acceptanceRawStart    = regexp.MustCompile(`^<` + acceptanceRawTag + `(?:[ \t>]|$)`)
	acceptanceRawClose    = regexp.MustCompile(`</` + acceptanceRawTag + `>`)
	acceptanceHTMLTag     = regexp.MustCompile(acceptanceOpenTag + `[ \t]*/?>|` + acceptanceCloseTag)
	acceptanceHTMLStart   = regexp.MustCompile(`^</?` + acceptanceTagName + `(?:[ \t]|/?>|$)`)
	acceptanceOpenQuote   = regexp.MustCompile(acceptanceOpenTag + acceptanceAttr + `[ \t]*=[ \t]*("[^"]*|'[^']*)$`)
	acceptanceBrokenQuote = regexp.MustCompile(`<` + acceptanceTagName + `[ \t][^<>]*=[ \t]*["']`)
	acceptanceOnlyClosing = regexp.MustCompile(`^(?:` + acceptanceCloseTag + `[ \t]*)+$`)
	acceptanceRawItem     = regexp.MustCompile(`^(?:[-*+]|\d{1,9}[.)])[ \t]{1,4}` + acceptanceCheckbox + `[ \t]+`)
	acceptanceDeclaration = regexp.MustCompile(`^<![A-Za-z]`)
	acceptanceBlockTag    = regexp.MustCompile(`(?i)^</?(?:address|article|aside|base|basefont|blockquote|body|caption|center|col|colgroup|dd|details|dialog|dir|div|dl|dt|` +
		`fieldset|figcaption|figure|footer|form|frame|frameset|h[1-6]|head|header|hr|html|iframe|legend|li|link|main|menu|menuitem|nav|noframes|ol|optgroup|option|` +
		`p|param|search|section|summary|table|tbody|td|tfoot|th|thead|title|tr|track|ul)(?:[ \t]|/?>|$)`)
)

type acceptanceHTML struct {
	end                string
	base               int
	closed             bool
	quote              byte
	quotedEnd, example bool
}

// 普通 HTML 块到空行结束。独占一行的行内标签不能打断普通段落。
func (s *acceptanceScanner) htmlEnd(body, context string) string {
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
	case !acceptanceHTMLStart.MatchString(body):
		return ""
	case acceptanceBlockTag.MatchString(body):
		return "blank"
	case context == "paragraph":
		return ""
	}
	if tag := acceptanceHTMLTag.FindStringIndex(body); tag == nil || tag[0] != 0 {
		s.reject(acceptanceTagHint)
	} else if tag[1] == len(body) {
		if context == "uncertain" {
			s.reject("PRD 中的 HTML 标签与段落边界不明，请在标签前加空行或改用代码围栏")
		}
		return "blank"
	}
	return ""
}

// 完整跳过开标签，以免把属性引号里的闭标签当作示例结束。
func (s *acceptanceScanner) closingTag(line string, raw bool) bool {
	if !strings.Contains(line, "</") {
		return false
	}
	start := 0
	for _, span := range acceptanceHTMLTag.FindAllStringIndex(line, -1) {
		if s.strict && acceptanceBrokenQuote.MatchString(line[start:span[0]]) {
			s.reject(acceptanceTagHint)
		}
		tag := line[span[0]:span[1]]
		if strings.HasPrefix(tag, "</") && (!raw || acceptanceRawClose.MatchString(tag)) {
			return true
		}
		start = span[1]
	}
	return false
}

// 属性中的原样块结束标记也可能已被 Markdown 视为闭合。后续内容只能是
// 明确的文本，或非验收标题下的单层示例项，不能靠嵌套块内的标题划界。
func (s *acceptanceScanner) checkRawText(line string, allowItem bool) {
	first, _ := utf8.DecodeRuneInString(line)
	if unicode.IsLetter(first) {
		return
	}
	if allowItem {
		if marker := acceptanceRawItem.FindString(line); marker != "" && len(marker) < len(line) {
			first, _ = utf8.DecodeRuneInString(line[len(marker):])
			if !jscompat.IsSpace(first) {
				return
			}
		}
	}
	s.reject(acceptanceRawHint)
}

func (s *acceptanceScanner) htmlLine(line string, heading bool) {
	h := &s.html
	switch h.end {
	case "blank":
		if !s.strict {
			return
		}
		if h.closed && acceptanceCheckLike.MatchString(line) {
			s.reject("请在 PRD 的 HTML 示例与验收清单之间加空行")
		}
		h.closed = h.closed || s.closingTag(line, false)
	case "raw":
		if h.quotedEnd {
			switch {
			case acceptanceRawClose.MatchString(line):
				if !acceptanceOnlyClosing.MatchString(line) {
					s.reject(acceptanceRawHint)
				}
				h.end = ""
				s.rawTail = true
			case heading:
				if isAcceptanceTitle(line[2:]) {
					s.reject(acceptanceRawHint)
				}
				h.example = true
			default:
				s.checkRawText(line, h.example)
			}
			return
		}
		if h.quote != 0 {
			before, _, closed := strings.Cut(line, string(h.quote))
			if acceptanceRawClose.MatchString(before) {
				s.reject(acceptanceRawHint)
			}
			if !closed {
				return
			}
			h.quote = 0
		}
		if s.closingTag(line, true) {
			h.end = ""
			return
		}
		h.quotedEnd = s.strict && acceptanceRawClose.MatchString(line)
		if s.strict && strings.Contains(line, "=") {
			if m := acceptanceOpenQuote.FindStringSubmatch(acceptanceHTMLTag.ReplaceAllString(line, "")); m != nil {
				h.quote = m[1][0]
			}
		}
	default:
		if strings.Contains(line, h.end) {
			h.end = ""
		}
	}
}
