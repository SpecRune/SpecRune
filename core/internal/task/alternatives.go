package task

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"specrune/internal/disk"
)

// AlternativesHeadings 是 design.md 里备选方案章节的合法标题。
//
// 只认两个别名是刻意的：放宽匹配就回到「标题各写各的」原点。
var AlternativesHeadings = []string{"备选方案", "Alternatives considered"}

// 章节编号前缀，如 `## 6. 备选方案` 的 `6. `。
var sectionNumPrefixRe = regexp.MustCompile(`^\d+(\.\d+)*[.)]?[ \t]+`)

// 尾部括号注记，如 `备选方案 (Alternatives considered)` 的 `(Alternatives considered)`。
// 注记段不含任何括号（不嵌套），左 `(` 配右 `）` 也认。
var trailingParenRe = regexp.MustCompile(`^(.*)[（(]([^()（）]*)[)）]$`)

// sectionHeading 归一化一行二级 ATX 标题，返回标题正文；非二级标题或空标题时 ok=false。
// 只认 `## ` 起（带空格），`###` 更深层不算顶层章节。
func sectionHeading(line string) (heading string, ok bool) {
	if !strings.HasPrefix(line, "## ") {
		return "", false
	}
	body := strings.TrimSpace(strings.TrimPrefix(line, "## "))
	body = strings.TrimSpace(sectionNumPrefixRe.ReplaceAllString(body, ""))
	if body == "" {
		return "", false
	}
	return body, true
}

// markdownSection 是一个二级章节：归一化后的标题正文 + 该章节的正文。
type markdownSection struct {
	Heading string
	Body    string
}

// scanMarkdownSections 扫描 markdown 里的二级章节，按出现顺序返回。
// 章节正文止于下一个同级或更高级标题，更深层的子节留在章节内。
func scanMarkdownSections(markdown string) []markdownSection {
	lines := strings.Split(markdown, "\n")
	type span struct {
		heading string
		start   int // 正文起始行
		end     int // 正文结束行（不含）
	}

	var spans []span
	for i, line := range lines {
		heading, ok := sectionHeading(line)
		if !ok {
			continue
		}
		if n := len(spans); n > 0 {
			spans[n-1].end = i
		}
		spans = append(spans, span{heading: heading, start: i + 1, end: len(lines)})
	}
	out := make([]markdownSection, 0, len(spans))
	for _, s := range spans {
		out = append(out, markdownSection{Heading: s.heading, Body: strings.Join(lines[s.start:s.end], "\n")})
	}
	return out
}

// headingMatchesAny 判断一个二级标题是否命中别名表。正文必须相等而非包含，
// 大小写不敏感（英文别名）。
func headingMatchesAny(heading string, aliases []string) bool {
	for _, alias := range aliases {
		if strings.EqualFold(heading, alias) {
			return true
		}
	}
	return false
}

// splitTrailingParen 把标题拆成基础部分与尾部括号注记；不以 `)` 结尾或找不到左括号时 ok=false。
func splitTrailingParen(heading string) (base, note string, ok bool) {
	m := trailingParenRe.FindStringSubmatch(heading)
	if m == nil {
		return "", "", false
	}
	return strings.TrimSpace(m[1]), strings.TrimSpace(m[2]), true
}

// headingIsAlternatives 判断一个二级标题是否命中备选章节别名。
//
// 除完全相等外，再认「基础部分命中别名且尾部括号注记命中另一个别名」的双语双锚
// 形态（`## 备选方案 (Alternatives considered)`）。这不是包含匹配：两个合法锚点
// 必须同时出现，`## 备选方案与风险` 仍然判红。
func headingIsAlternatives(heading string) bool {
	if headingMatchesAny(heading, AlternativesHeadings) {
		return true
	}
	base, note, ok := splitTrailingParen(heading)
	if !ok {
		return false
	}
	return headingMatchesAny(base, AlternativesHeadings) &&
		headingMatchesAny(note, AlternativesHeadings) &&
		!strings.EqualFold(base, note)
}

// HasAlternativesSection 判断 markdown 里是否存在备选方案章节。
func HasAlternativesSection(markdown string) bool {
	for _, sec := range scanMarkdownSections(markdown) {
		if headingIsAlternatives(sec.Heading) {
			return true
		}
	}
	return false
}

// designMissingAlternatives 判断任务目录的 design.md 是否缺备选章节。
// 只在 design.md 存在时返回 true（PRD-only 任务合法），archive/ 下由 IsWithinTasksDir 豁免。
func designMissingAlternatives(taskDir, repoRoot string) (bool, error) {
	if !IsWithinTasksDir(taskDir, repoRoot) {
		return false, nil
	}
	path := filepath.Join(taskDir, disk.FileDesign)
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return false, nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return false, err
	}
	return !HasAlternativesSection(string(raw)), nil
}

// DesignAlternativesProblem 是「有 design.md 却缺备选章节」的问题文案，ValidateProject 与 StartTask 共用。
func DesignAlternativesProblem() string {
	return "design.md 缺少备选方案章节（## 备选方案 / ## Alternatives considered）——只写结论等于把决策成本推给下一个会读"
}

// DesignAlternativesGuidance 是 task start 拒绝时补的修复指引，与既有清单闸门同形：
// 首行说问题，其余每行 `\n  ` 缩进，末段给校验命令。
//
// 指引里的标题行只能写裸标题，说明行不得带可抄的括号注记：闸门只认别名或双语双锚，
// 括号形态的标题会被判红，而写成括号又会被 agent 抄进正文变成空句。
func DesignAlternativesGuidance(ref string) string {
	return "\n" +
		"  有 design.md 说明这个任务有真实技术决策；只写结论，下一个会读的人\n" +
		"  只能看到做了什么，看不到为什么不是别的做法。\n" +
		"  修复:  在 " + ref + "/" + disk.FileDesign + " 加一节，标题逐字写 ## 备选方案\n" +
		"        这一节的正文写清否决了什么、为什么否决；标题不加括号注记\n" +
		"  校验:  specrune task validate " + ref
}
