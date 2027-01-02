package spec

import (
	"fmt"
	"regexp"
	"strings"
)

// SnapshotAppendix 是被切出的附录段的段级事实。行号是全文 1-based、含 frontmatter 的绝对行号，
// 不是相对段落的 0-based 偏移——子代理要拿它直接 `read <path>:start-end`。
type SnapshotAppendix struct {
	StartLine int `json:"startLine"`
	EndLine   int `json:"endLine"`
	Bytes     int `json:"bytes"`
	// Reason 取 appendix-deferred（切出未注入）。未切分的情形只发告警，不挂事实。
	Reason string `json:"reason"`
}

// atxHeading 认 CommonMark ATX 标题行：最多 3 个空格缩进 + 1-6 个 `#` + 空格/制表符（或行尾）+ 标题文本。
//
// 附录识别与「附录后还有正文」的终止判定共用同一个定义。两处各写一套曾造成：
// 识别允许制表符、终止只认空格，于是 `##\t后记` 被当成附录内容静默切走。
var atxHeading = regexp.MustCompile(`^ {0,3}(#{1,6})(?:[ \t]+(.*))?$`)

// appendixName 认剥掉井号后的附录名：可带行尾 `{#anchor}`，也可带 `：` / `:` 引出的子标题。
//
// (?i) 只对英文别名有意义：作者按自己的语言写标题，解析器就得同时认两种写法，
// 否则同一份规范换个标题词，附录就整段回到注入块里。子标题放行是因为「附录」下面
// 分类写是自然写法（`## 附录：命令清单`），只认光标题会让人写了不生效、还查不出原因；
// 但分隔符必须显式存在，`## 附录怎么用` 这类正文标题不会被误判。
var appendixName = regexp.MustCompile(`(?i)^(附录|appendix)(\s*[:：].*)?$`)

// SplitAppendix 把「末段附录」从文件里切出来，返回正文前缀、段级事实与告警。
//
// 只认最末一个附录标题，且其后不得再出现一级或二级标题：中段附录意味着后面还有
// 正文，切了就把正文当附录丢掉——切错的代价是契约静默消失，多注入的代价只是体积，
// 所以那种情况原样返回并给「未切分」的告警，由调用方说进 Warnings。
//
// 纯函数：不读时钟、不看仓库状态，正文与原文前缀逐字节相等（直接切 byte 前缀，
// 不重排换行）。
func SplitAppendix(data []byte) (body []byte, ref *SnapshotAppendix, warning string) {
	starts := lineStarts(data)
	outside := unfencedLines(data)
	heading := -1
	for i, off := range starts {
		if !outside[i+1] {
			continue
		}
		if level, text, ok := headingOf(lineText(data, off)); ok && level == 2 && appendixName.MatchString(text) {
			heading = i
		}
	}
	if heading < 0 {
		return data, nil, ""
	}
	for j := heading + 1; j < len(starts); j++ {
		if !outside[j+1] {
			continue
		}
		if level, _, ok := headingOf(lineText(data, starts[j])); ok && level <= 2 {
			return data, nil, "appendix-not-trailing"
		}
	}
	cut := starts[heading]
	return data[:cut], &SnapshotAppendix{
		StartLine: heading + 1,
		EndLine:   len(starts),
		Bytes:     len(data) - cut,
		Reason:    AppendixDeferred,
	}, ""
}

// AppendixDeferred 是「附录故意未注入」的账本原因，与 Dropped（读取失败）和
// Truncated（预算裁剪）区分开。
const AppendixDeferred = "appendix-deferred"

// unfencedLines 标出哪些行在围栏代码块之外，下标是 1-based 行号。
//
// 不看围栏会让两种写法出错：规范里演示「附录长什么样」的代码块本身含 `## 附录`，
// 那段演示会被当成真附录切走；反过来附录里贴一段带 `## ` 的示例，会被误判成
// 「附录不在末尾」。两种都属于「文档里写了什么就按什么算」的误伤。
func unfencedLines(data []byte) []bool {
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	outside := make([]bool, strings.Count(text, "\n")+3)
	fencedLines(text, func(lineNo int, _ string) {
		if lineNo < len(outside) {
			outside[lineNo] = true
		}
	})
	return outside
}

// lineStarts 返回每一行的起始字节偏移。末尾换行不算新行；空文件没有行。
func lineStarts(data []byte) []int {
	if len(data) == 0 {
		return nil
	}
	starts := []int{0}
	for i, b := range data {
		if b == '\n' && i+1 < len(data) {
			starts = append(starts, i+1)
		}
	}
	return starts
}

// lineText 取一行文本，去掉行尾换行与 CRLF 的 CR（CRLF 文件的行首偏移仍按 \n 计）。
func lineText(data []byte, off int) string {
	end := off
	for end < len(data) && data[end] != '\n' {
		end++
	}
	return strings.TrimSuffix(string(data[off:end]), "\r")
}

// headingOf 拆开一个 ATX 标题行：层级、去掉锚点后的标题文本、是否真是标题。
func headingOf(line string) (level int, text string, ok bool) {
	m := atxHeading.FindStringSubmatch(line)
	if m == nil {
		return 0, "", false
	}
	return len(m[1]), stripHeadingAnchors(m[2]), true
}

// stripHeadingAnchors 剥掉标题行尾的 `{#anchor}`（可能不止一个），本仓标题普遍带它。
func stripHeadingAnchors(t string) string {
	t = strings.TrimSpace(t)
	for strings.HasSuffix(t, "}") {
		i := strings.LastIndex(t, "{#")
		if i < 0 {
			break
		}
		t = strings.TrimSpace(t[:i])
	}
	return t
}

// AppendixNotice 是块内那行指针，风格与 truncateNotice 一致。
func AppendixNotice(rel string, a *SnapshotAppendix) string {
	return fmt.Sprintf(
		"[SpecRune: appendix omitted (lines %d-%d, %d bytes) — read %s:%d-%d when needed]",
		a.StartLine, a.EndLine, a.Bytes, rel, a.StartLine, a.EndLine)
}
