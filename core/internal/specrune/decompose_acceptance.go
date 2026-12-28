package specrune

import (
	"errors"
	"regexp"
	"strings"

	"specrune/internal/jscompat"
)

// v1 范围摘要只忽略空格、x 和 X 三种原生勾选状态。普通 Markdown
// 清单还允许用制表符标记未勾选，不能据此改变旧绑定的摘要。
const (
	goalCheckbox       = `\[[ xX]\]`
	acceptanceCheckbox = `(?:` + goalCheckbox + `|\[\t\])`
)

var (
	acceptanceTitle     = regexp.MustCompile(`(?i)^(?:验收标准|acceptance criteria)(?:[ \t]*(?:\(([^()（）]+)\)|（([^()（）]+)）))?(?:[ \t]+#+)?$`)
	acceptanceMarker    = regexp.MustCompile(`^([-*+]|(\d{1,9})[.)])(?:[ \t]+|$)`)
	acceptanceCheck     = regexp.MustCompile(`^` + acceptanceCheckbox + `(?:[ \t]|$)`)
	acceptanceCheckLike = regexp.MustCompile(`^(?:>[ \t]*)*(?:(?:[-*+]|\d+[.)])[ \t]*)*` + acceptanceCheckbox)
	acceptanceRule      = regexp.MustCompile(`^(?:-(?:[ \t]*-){2,}|\*(?:[ \t]*\*){2,}|_(?:[ \t]*_){2,})$`)
	acceptanceInline    = regexp.MustCompile(`\\.|\x60+|<!--`)
	acceptanceHeading   = regexp.MustCompile(`^#{1,6}(?:[ \t]|$)`)
	acceptanceContainer = regexp.MustCompile(`^(?:>|\[\^[^\]]+\]:)`)
	acceptanceEscape    = regexp.MustCompile(`\\.`)
	acceptanceDivider   = regexp.MustCompile(`^[ \t]*:?-+:?[ \t]*$`)
)

// 只去掉标题和段落中的真实注释，反引号和转义里的示例标记仍是可见正文。
func visibleAcceptanceText(text string) string {
	if !strings.Contains(text, "<!--") {
		return jscompat.Trim(text)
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
				return jscompat.Trim(visible.String())
			}
			start = j + end + 3
		}
	}
	visible.WriteString(text[start:])
	return jscompat.Trim(visible.String())
}

func isAcceptanceTitle(text string) bool {
	text = visibleAcceptanceText(text)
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

type acceptanceLevel struct {
	base      int
	criterion int // 验收项从 1 开始编号，0 表示没有所属验收项。
}

type acceptanceBlock struct {
	kind   string
	base   int
	body   string
	lazy   bool
	resume int
}

type acceptanceTask struct {
	base, limit int
}

type acceptanceCriterion struct {
	paragraphs [][]string // 各段落内按软换行分隔。
}

const acceptanceTaskHint = "PRD 验收项的复选框后又开启了 Markdown 块，请拆成独立清单或先写普通正文"

type acceptanceScanner struct {
	levels    []acceptanceLevel
	block     acceptanceBlock
	task      acceptanceTask
	html      acceptanceHTML
	rawTail   bool
	fence     fenceState
	fenceBase int
	active    bool
	count     int
	strict    bool
	err       error
	criteria  []acceptanceCriterion
}

func (s *acceptanceScanner) reject(reason string) {
	if s.strict && s.err == nil {
		s.err = errors.New(reason)
	}
}

func (s *acceptanceScanner) level() *acceptanceLevel { return &s.levels[len(s.levels)-1] }

// 同一行可以连续开启多层列表。空项和首行是缩进代码的项，续行都从标记后一列开始。
func (s *acceptanceScanner) listBody(body string, indent int, previous string) (text string, unordered, code bool) {
	for {
		m := acceptanceMarker.FindStringSubmatch(body)
		if m == nil {
			return body, unordered, false
		}
		// 只有非空的无序项或从 1 开始的有序项能打断同层段落。
		if m[0] == body || m[2] != "" && strings.TrimLeft(m[2], "0") != "1" {
			if previous == "uncertain" {
				s.reject("PRD 中的列表与续行边界不明，请在列表前加空行")
			}
			if previous == "paragraph" {
				return body, false, false
			}
		}
		previous = ""
		unordered = m[2] == ""
		end := indent + len(m[1])
		indent = acceptanceColumn(m[0], indent)
		code = indent-end > 4
		level := acceptanceLevel{base: max(indent, end+1), criterion: s.level().criterion}
		if code {
			level.base = end + 1
		}
		s.levels = append(s.levels, level)
		if code {
			return "", false, true
		}
		body = body[len(m[0]):]
	}
}

func acceptanceCells(row string) []string {
	cells := strings.Split(acceptanceEscape.ReplaceAllString(row, "_"), "|")
	if len(cells) < 2 {
		return nil
	}
	if strings.Trim(cells[0], " \t") == "" {
		cells = cells[1:]
	}
	if strings.Trim(cells[len(cells)-1], " \t") == "" {
		cells = cells[:len(cells)-1]
	}
	return cells
}

func acceptanceTableDivider(cells []string) bool {
	for _, cell := range cells {
		if !acceptanceDivider.MatchString(cell) {
			return false
		}
	}
	return len(cells) > 0
}

func (s *acceptanceScanner) textBlock(body string, base int, prev acceptanceBlock, dropped int) acceptanceBlock {
	if body == "" || acceptanceHeading.MatchString(body) || acceptanceRule.MatchString(body) {
		return acceptanceBlock{}
	}
	if acceptanceContainer.MatchString(body) {
		// 普通计数在引用或脚注后重新开始段落。Goal 还需核实省略前缀的续行。
		if !s.strict {
			return acceptanceBlock{}
		}
		return acceptanceBlock{kind: "container", base: base}
	}
	if prev.base == base {
		if prev.kind == "paragraph" && (strings.Trim(body, "=") == "" || strings.Trim(body, "-") == "") {
			return acceptanceBlock{}
		}
		if strings.Contains(body, "|") {
			cells := acceptanceCells(body)
			if prev.kind == "table" && (!s.strict || len(cells) > 0) {
				return prev
			}
			if prev.kind == "paragraph" && acceptanceTableDivider(cells) {
				if s.strict && len(cells) != len(acceptanceCells(prev.body)) {
					return acceptanceBlock{kind: "uncertain", base: base}
				}
				return acceptanceBlock{kind: "table", base: base}
			}
		}
	}
	// 引用或脚注省略前缀时，后续重新缩进到原列表可能有两种归属。
	if prev.kind == "container" || prev.kind == "uncertain" {
		if dropped == 0 {
			dropped = prev.resume
		}
		return acceptanceBlock{kind: "uncertain", base: base, resume: dropped}
	}
	if prev.kind == "paragraph" && prev.base > base {
		return acceptanceBlock{kind: "paragraph", base: prev.base, body: body, lazy: true}
	}
	return acceptanceBlock{kind: "paragraph", base: base, body: body}
}

// 无序项的复选框后可能另开块。保留独立编号，直到后续缩进进入内层正文。
func (s *acceptanceScanner) taskBlock(text string, base int) acceptanceTask {
	if list := acceptanceMarker.FindStringSubmatch(text); list != nil {
		return acceptanceTask{base, base + min(4, len(list[1])+1)}
	}
	var fence fenceState
	if s.strict && (fence.fenceLine(text) || s.htmlEnd(text, "") != "" || s.textBlock(text, base, acceptanceBlock{}, 0).kind != "paragraph") {
		return acceptanceTask{base, base}
	}
	return acceptanceTask{}
}

func (s *acceptanceScanner) checkbox(body string, listed, unordered, paragraph bool) string {
	const missing = "验收项格式不明或没有正文，请先核对 PRD"
	if !listed && paragraph {
		s.reject("PRD 验收项无法打断普通段落，请在清单前加空行")
	}
	if !listed || !acceptanceCheck.MatchString(body) {
		s.reject(missing)
		return body
	}
	s.count++
	level := s.level()
	content := strings.TrimLeft(body[3:], " \t")
	if unordered && content != "" {
		s.task = s.taskBlock(content, level.base)
	}
	if s.strict {
		if visibleAcceptanceText(content) == "" {
			if s.task.base != 0 {
				s.reject(acceptanceTaskHint)
			} else {
				s.reject(missing)
			}
		}
		s.criteria = append(s.criteria, acceptanceCriterion{})
		level.criterion = s.count
	}
	return content
}

func (s *acceptanceScanner) appendText(text string, continued bool) {
	if s.level().criterion == 0 {
		return
	}
	item := &s.criteria[s.level().criterion-1]
	if !continued || len(item.paragraphs) == 0 {
		item.paragraphs = append(item.paragraphs, nil)
	}
	lines := &item.paragraphs[len(item.paragraphs)-1]
	*lines = append(*lines, text)
}

func (s *acceptanceScanner) line(raw string) {
	left := strings.TrimLeft(raw, " \t")
	indent := acceptanceColumn(raw[:len(raw)-len(left)], 0)
	item := strings.TrimRight(left, " \t")
	if s.html.end == "blank" && (item == "" || indent < s.html.base) {
		s.html = acceptanceHTML{}
	}
	prev := s.block
	s.block = acceptanceBlock{}
	if item == "" {
		if prev.kind == "empty" {
			s.levels = s.levels[:len(s.levels)-1]
		}
		s.block.resume = prev.resume
		s.rawTail = false
		return
	}

	if prev.resume > 0 && indent >= prev.resume {
		s.reject("PRD 中列表续行归属不明，请对齐缩进或在新段落前加空行")
	}
	prior := s.task
	s.task = acceptanceTask{}
	if prior.base > 0 && indent >= prior.base && (indent >= prior.limit || !acceptanceMarker.MatchString(item)) {
		s.reject(acceptanceTaskHint)
	}
	if s.rawTail {
		s.checkRawText(item, true)
	}

	depth := len(s.levels)
	dropped := 0
	for indent < s.level().base {
		dropped = s.level().base
		s.levels = s.levels[:len(s.levels)-1]
	}
	base := s.level().base
	heading := base == 0 && indent < 4 && (strings.HasPrefix(item, "## ") || strings.HasPrefix(item, "##\t"))
	if s.html.end != "" {
		if base != s.html.base {
			s.reject(acceptanceHTMLHint)
		}
		s.htmlLine(item, heading)
		return
	}
	if indent-base >= 4 {
		// 缩进代码不能打断已有段落。
		if prev.base == base && prev.kind != "table" {
			s.block = prev
			if prev.kind == "paragraph" {
				s.appendText(item, true)
			}
		}
		return
	}
	if s.fence.length > 0 && base == s.fenceBase {
		// item 已去掉行尾空格和制表符。全角空格等属于代码，不能关闭围栏。
		if item[len(item)-1] == s.fence.char {
			s.fence.fenceLine(item)
		}
		return
	}
	s.fence = fenceState{}
	if acceptanceRule.MatchString(item) {
		return
	}

	context := ""
	if prev.base == base {
		context = prev.kind
	}
	paragraph := context == "paragraph"
	if s.active && base == 0 && paragraph && item == "-" {
		s.reject("PRD 验收节内的单横线含义不明，请在列表前加空行或用 ## 明确标题")
	}
	listContext := context
	if prior.base != 0 {
		listContext = ""
	}
	body, unordered, code := s.listBody(item, indent, listContext)
	if code {
		return
	}
	level := s.level()
	if body == "" {
		s.block = acceptanceBlock{kind: "empty", base: level.base}
		return
	}
	listed := body != item
	if listed {
		prev = acceptanceBlock{}
		context = ""
	} else if prev.lazy && prev.base != base {
		context = "uncertain"
	}
	if end := s.htmlEnd(body, context); end != "" {
		s.html = acceptanceHTML{end: end, base: level.base}
		s.htmlLine(body, false)
		return
	}
	if s.fence.fenceLine(body) {
		s.fenceBase = level.base
		return
	}
	if heading {
		s.active = isAcceptanceTitle(item[2:])
		return
	}

	content := body
	if s.active && acceptanceCheckLike.MatchString(body) {
		content = s.checkbox(body, listed, unordered, paragraph)
	}

	s.block = s.textBlock(body, level.base, prev, dropped)
	// 省略列表缩进的续行仍属于原段落，下一行可能重新缩进到原列表。
	if s.block.lazy {
		s.task = prior
		s.levels = s.levels[:depth]
	}
	if s.block.kind == "paragraph" {
		s.appendText(content, prev.kind == "paragraph")
	}
}

func scanAcceptance(prd string, strict bool) *acceptanceScanner {
	s := &acceptanceScanner{levels: []acceptanceLevel{{}}, strict: strict}
	prd = strings.ReplaceAll(strings.TrimPrefix(prd, "\uFEFF"), "\r\n", "\n")
	for raw := range strings.SplitSeq(strings.ReplaceAll(prd, "\r", "\n"), "\n") {
		s.line(raw)
		if s.err != nil {
			break
		}
	}
	if s.html.end != "" && s.html.end != "blank" {
		s.reject(acceptanceHTMLHint)
	}
	return s
}

// 普通任务只看结构，不把 Goal 自动执行的排版限制带入拆分提示。
func countAcceptanceCriteria(prd string) int {
	return scanAcceptance(prd, false).count
}

// GoalCriteria 按出现顺序返回验收项。普通子清单和续行归入父项，子复选框独立编号。
// 歧义时不返回部分结果，以免据此授权。
func GoalCriteria(prd string) ([]string, error) {
	s := scanAcceptance(prd, true)
	if s.err != nil {
		return nil, s.err
	}
	items := make([]string, len(s.criteria))
	for i, item := range s.criteria {
		var paragraphs []string
		for _, lines := range item.paragraphs {
			// 合并软换行后再去行内注释，保留字面路径里的空格。
			if text := visibleAcceptanceText(strings.Join(lines, " ")); text != "" {
				paragraphs = append(paragraphs, text)
			}
		}
		items[i] = strings.Join(paragraphs, "\n")
	}
	return items, nil
}
