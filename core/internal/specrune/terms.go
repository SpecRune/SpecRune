package specrune

import (
	"regexp"
	"strings"

	"specrune/internal/config"
)

// termSlugPrefix 是术语块的约定前缀。它不是保留命名空间：锚点正则按字面量读 slug，
// 所以 `## 条款 {#term-limits}` 同样会被当成术语——写文档时要提醒读者这一点。
const termSlugPrefix = "term-"

// Term 是一个 `{#term-<word>}` 块：规范树里被命名的一个概念，加上 Avoid 行列出的拼法。
//
// 字段是 `specs --terms` 的序列化契约（技能与下游逐行消费），改名即破坏面。
type Term struct {
	Path    string `json:"path"`
	Line    int    `json:"line"`
	Slug    string `json:"slug"`
	Heading string `json:"heading"`
	// Avoid 是 Avoid 行去掉标记与语言标签后的原文；没有这一行时为空。
	// 不做拆词：分隔符是散文（「、」「，」「——」混用），拆错比不拆更糟。
	Avoid string `json:"avoid,omitempty"`
}

// termAvoidRe 匹配 Avoid 行的开头形态：`**避用**（`Avoid`）：…` 与 `**Avoid**: …`。
var termAvoidRe = regexp.MustCompile(`^\*\*(?:避用|Avoid)\*\*\s*(?:[（(][^）)]*[）)])?\s*[：:]?\s*(.*)$`)

// ListTerms 列出规范树里的全部术语块（req:write-time-conflict#naming-drift）。
//
// 解析口径与 `specs --check` 同源（headingLevel / headingAnchorRe / fencedLines），
// 不另写一套：技能里若贴正则，规则一改就是每份分发副本各错各的，而且没有信号。
// 围栏内的伪标题不算定义——示例里的术语块不能进词表。
func ListTerms(repoRoot string, cfg *config.Config, pkg string) []Term {
	var out []Term
	for _, sf := range ListSpecs(repoRoot, cfg, pkg) {
		out = append(out, termsInSpec(sf.Path, sf.Content)...)
	}
	return out
}

func termsInSpec(path, content string) []Term {
	type specLine struct {
		no  int
		txt string
	}
	var lines []specLine
	fencedLines(content, func(no int, raw string) {
		lines = append(lines, specLine{no, strings.TrimSpace(strings.ReplaceAll(raw, "\r", ""))})
	})

	var out []Term
	for i := 0; i < len(lines); i++ {
		if headingLevel(lines[i].txt) == 0 {
			continue
		}
		slugs := termSlugs(lines[i].txt)
		if len(slugs) == 0 {
			continue
		}
		// 块体到下一个标题为止：术语块不嵌套，Avoid 行在块内第一条出现即可。
		avoid := ""
		for j := i + 1; j < len(lines) && headingLevel(lines[j].txt) == 0; j++ {
			if v, ok := avoidFromLine(lines[j].txt); ok {
				avoid = v
				break
			}
		}
		heading := headingText(lines[i].txt)
		for _, slug := range slugs {
			out = append(out, Term{Path: path, Line: lines[i].no, Slug: slug, Heading: heading, Avoid: avoid})
		}
	}
	return out
}

// termSlugs 取出标题行上 `term-` 前缀的锚点，保持出现顺序。
func termSlugs(line string) []string {
	var out []string
	for _, m := range headingAnchorRe.FindAllStringSubmatch(line, -1) {
		if strings.HasPrefix(m[1], termSlugPrefix) {
			out = append(out, m[1])
		}
	}
	return out
}

// headingText 去掉标题前缀与锚点，返回标题文字。
func headingText(line string) string {
	line = headingAnchorRe.ReplaceAllString(line, "")
	line = strings.TrimLeft(strings.TrimSpace(line), "#")
	return strings.TrimSpace(line)
}

// avoidFromLine 解析一行 Avoid 声明；第二个返回值表示这行是不是 Avoid 行
// （标记存在但内容为空也算，调用方据此停止向后找）。
func avoidFromLine(line string) (string, bool) {
	m := termAvoidRe.FindStringSubmatch(line)
	if m == nil {
		return "", false
	}
	return strings.TrimSpace(m[1]), true
}
