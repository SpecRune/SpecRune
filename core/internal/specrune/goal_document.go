package specrune

import (
	"bytes"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

// GoalInputLimit bounds both task goal-input and the native guard.
const GoalInputLimit = 4 << 20

func ValidateGoalInput(raw []byte) error {
	if len(raw) > GoalInputLimit || len(bytes.TrimSpace(raw)) == 0 || !utf8.Valid(raw) || bytes.IndexByte(raw, 0) >= 0 {
		return fmt.Errorf("需要不超过 4 MiB 的非空 UTF-8 文档，不得包含 NUL")
	}
	return nil
}

// v1 回执绑定的是整篇 PRD。只允许原生清单标记的勾选状态变化，
// 不能用验收项投影替代，或顺带改写缩进、换行和有序列表。
var goalPinCheckbox = regexp.MustCompile(`(?m)^([ \t]*[-*+] )` + goalCheckbox + ` `)

// GoalPRDScope 返回用于现有 Codex 绑定的规范化 PRD，保留其余原始字节。
func GoalPRDScope(text string) string {
	return goalPinCheckbox.ReplaceAllString(text, "$1[ ] ")
}

// 不能把注释两侧的碎片拼成有效裁决或步骤标题。可疑的转义、行内
// 示例和正文后跨行的注释还可能遮住新裁决，此时旧裁决失效。
type goalMarkdown struct {
	blocks             acceptanceScanner
	comment, uncertain bool
}

type goalLine struct {
	text             string
	split, ambiguous bool
}

func (md *goalMarkdown) complete() bool {
	s := &md.blocks
	return !md.comment && s.fence.length == 0 && s.err == nil && !s.rawTail &&
		(s.html.end == "" || s.html.end == "blank")
}

func (md *goalMarkdown) visible(line string) goalLine {
	if !md.comment {
		s := &md.blocks
		item := strings.Trim(line, " \t\r")
		if s.html.end != "" {
			if s.html.end == "blank" && item == "" {
				s.html = acceptanceHTML{}
			} else {
				s.htmlLine(item, false)
			}
			return goalLine{}
		}
		// 只有 ASCII 空格和制表符可跟在闭栏符之后。
		if s.fence.length != 0 && !strings.HasSuffix(item, string(s.fence.char)) {
			return goalLine{}
		}
		if s.fence.fenceLine(line) || s.fence.length > 0 ||
			strings.HasPrefix(line, "    ") || strings.HasPrefix(strings.TrimLeft(line, " "), "\t") {
			return goalLine{}
		}
		// 沿用验收清单的 HTML 块与属性检查。注释后可能紧跟可见的裁决，单独处理。
		s.strict = true
		if end := s.htmlEnd(item, ""); end != "" && end != "-->" {
			s.html = acceptanceHTML{end: end}
			s.htmlLine(item, false)
			return goalLine{}
		}
		if !strings.Contains(line, "<!--") || strings.Contains(line, "-->") && visibleAcceptanceText(item) == item {
			return goalLine{text: line}
		}
	}
	out := goalLine{split: md.comment || strings.HasPrefix(strings.TrimSpace(line), "<!--"), ambiguous: md.uncertain}
	var text strings.Builder
	parts := 0
	for {
		if md.comment {
			_, rest, closed := strings.Cut(line, "-->")
			if !closed {
				md.uncertain = md.uncertain || parts > 0
				out.ambiguous = out.ambiguous || md.uncertain
				break
			}
			md.uncertain = false
			line = rest
		}
		head, rest, opened := strings.Cut(line, "<!--")
		if strings.TrimSpace(head) != "" {
			parts++
			if parts > 1 && reviewDecision.MatchString(head) {
				out.ambiguous = true
			}
		}
		if opened && strings.ContainsAny(head, "\x60\\") {
			out.ambiguous = true
		}
		text.WriteString(head)
		md.comment = opened
		if !opened {
			break
		}
		line = rest
	}
	out.text = text.String()
	out.split = out.split || parts > 1
	return out
}

// ValidateGoalWorkflow 只核对本文声明的引用，不要求下游沿用内置模板的编号。
// 面包屑本身可以放在围栏里，示例中的标题则不能成为实际步骤。
func ValidateGoalWorkflow(text string) error {
	blocks := findStateBlocks(text)
	titles := map[string]bool{}
	var md goalMarkdown
	tags := 0
	for raw := range strings.SplitSeq(text, "\n") {
		tag := strings.TrimSpace(raw)
		if strings.HasSuffix(tag, "]") && (strings.HasPrefix(tag, "[workflow-state:") || strings.HasPrefix(tag, "[/workflow-state:")) {
			tags++
		}
		line := md.visible(raw)
		if line.split || line.ambiguous {
			continue
		}
		m := stepHeadingRe.FindStringSubmatch(line.text)
		if m == nil || strings.TrimSpace(m[2]) == "" || m[2][0] != ' ' && m[2][0] != '\t' {
			continue
		}
		id := m[1]
		if titles[id] {
			return fmt.Errorf("duplicate workflow step %s", id)
		}
		titles[id] = true
	}
	if tags != 2*len(blocks) {
		return fmt.Errorf("unpaired workflow state")
	}
	if !md.complete() {
		return fmt.Errorf("工作流的示例或注释边界不明确")
	}
	states := map[string]bool{}
	for _, b := range blocks {
		if states[b.Name] || strings.TrimSpace(b.Body) == "" {
			return fmt.Errorf("duplicate or empty workflow state %s", b.Name)
		}
		states[b.Name] = true
		for r := range stepReferences(b.Body) {
			if r.invalid {
				return fmt.Errorf("invalid workflow step range %s-%s", r.first, r.last)
			}
			for _, id := range []string{r.first, r.last} {
				if id != "" && !titles[id] {
					return fmt.Errorf("missing workflow step %s", id)
				}
			}
			for r.hi-r.lo > 1 {
				r.lo++
				id := r.phase + "." + strconv.Itoa(r.lo)
				if !titles[id] {
					return fmt.Errorf("missing workflow step %s", id)
				}
			}
		}
	}
	return nil
}
