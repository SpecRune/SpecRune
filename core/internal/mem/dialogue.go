package mem

import (
	"regexp"
	"strings"

	"specrune/internal/jscompat"
)

// =============================================================================
// 对话清洗
// =============================================================================
//
// 清洗这一步是「用朴素子串匹配做相关性排序」能成立的前提。会话文件里混着
// 平台自己注入的大段指令（system-reminder、workflow-state、AGENTS.md 前言…），
// 不清掉的话每一次检索都命中它们——用户搜的是自己说过的话，返回的却是一段
// 每次都出现的协议文本。

// injectionTags 是要整块移除的标签，顺序敏感（逐个移除）。
var injectionTags = []string{
	"system-reminder",
	"task-status",
	"ready",
	"current-state",
	"workflow",
	"workflow-state",
	"guidelines",
	"instructions",
	"command-name",
	"command-message",
	"command-args",
	"local-command-stdout",
	"local-command-stderr",
	"permissions instructions",
	"collaboration_mode",
	"environment_context",
	"auto_compact_summary",
	"user_instructions",
}

var injectionRes = func() []*regexp.Regexp {
	out := make([]*regexp.Regexp, 0, len(injectionTags))
	for _, tag := range injectionTags {
		esc := regexp.QuoteMeta(tag)
		out = append(out, regexp.MustCompile(`(?is)<`+esc+`[^>]*>.*?</`+esc+`>`))
	}
	return out
}()

var collapseBlankLinesRe = regexp.MustCompile(`\n{3,}`)

// jsTrim 等价于 JS 的 `String.prototype.trim()`。
//
// 用 JS 的空白集合而不是 Go 的 unicode.IsSpace：两者差在 U+FEFF（BOM，
// JS 算空白、Go 不算）与 U+0085（反之）。会话文件里 BOM 真的会出现。
func jsTrim(s string) string { return jscompat.Trim(s) }

// stripInjectionTags 大小写不敏感地移除所有注入标签块，并去掉 AGENTS.md 前言。
//
// 最后把连续三个以上换行折叠成段落间的一个空行、再做 trim：标签被挖掉之后
// 会留下成片的空行，它们会污染摘录的段落对齐（摘录按空行切段）。
func stripInjectionTags(text string) string {
	out := text
	for _, re := range injectionRes {
		out = re.ReplaceAllString(out, "")
	}
	out = stripAgentsPreamble(out)
	return jsTrim(collapseBlankLinesRe.ReplaceAllString(out, "\n\n"))
}

const agentsPreamblePrefix = "# AGENTS.md instructions for"

// stripAgentsPreamble 去掉首行 AGENTS.md 前言。
//
// 对应正则 `/^# AGENTS\.md instructions for[\s\S]*?(?=\n\n[A-Z一-龥]|$)/m`。
// Go 的 RE2 不支持 lookahead，所以手写——而且这里有个容易看走眼的细节：
// 因为 `$` 在 multiline 下匹配行尾，而非贪婪量词会停在**第一个**满足条件
// 的位置，于是「停止点」实际就是本行的行尾。那个 `\n\n` 分支永远不会被用到
// （同一行里不含换行）。整条正则的净效果就是「删掉这一行，保留换行符」。
func stripAgentsPreamble(s string) string {
	start := -1
	if strings.HasPrefix(s, agentsPreamblePrefix) {
		start = 0
	} else if i := strings.Index(s, "\n"+agentsPreamblePrefix); i >= 0 {
		start = i + 1
	}
	if start < 0 {
		return s
	}
	if e := strings.IndexByte(s[start:], '\n'); e >= 0 {
		return s[:start] + s[start+e:]
	}
	return s[:start]
}

// utf16Length 返回 JS 语义下的字符串长度。
//
// JS 的 `String.prototype.length` 数的是 UTF-16 码元：BMP 内 1 个，补充平面
// （emoji 等）2 个。用 `len()`（字节）会把中文按 3 倍算，用 `utf8.RuneCountInString`
// 又会把 emoji 少算一倍，两者都会让下面那个 4000 阈值在真实会话里判错。
func utf16Length(s string) int { return jscompat.UTF16Length(s) }

// isBootstrapTurn 判断这一轮是否是平台的引导注入（AGENTS.md 前言、纯
// INSTRUCTIONS 块等），应当整轮丢弃而不是逐块清洗。
//
// 注意两个参数的来源不同：`cleaned` 是清洗后的文本，而长度阈值用的是**原始**
// 文本长度。用清洗后的长度会让「注入内容很长、清洗后很短」的轮次恰好逃过
// 阈值判断。
func isBootstrapTurn(cleaned string, originalLength int) bool {
	if strings.HasPrefix(cleaned, agentsPreamblePrefix) {
		return true
	}
	if originalLength > 4000 && instructionsPrefixRe.MatchString(cleaned) {
		return true
	}
	return false
}

var instructionsPrefixRe = regexp.MustCompile(`(?i)^<INSTRUCTIONS>`)

// compactBoundaryPrefix 是压缩边界标记的开头，稳定不变，便于调用方识别。
const compactBoundaryPrefix = "[compaction boundary]"

// compactionBoundaryTurn 构造平台压缩上下文时留下的标记轮次。
//
// detail 说明这一位置之前发生了什么；summary 是平台自己的摘要或保留历史，
// 作为标记内容保留（它记录了模型认为什么重要），但永远不计入对话统计。
func compactionBoundaryTurn(detail string, summary string) Turn {
	body := jsTrim(summary)
	text := compactBoundaryPrefix + " " + detail
	if body != "" {
		text += "\n\n" + body
	}
	return Turn{Role: RoleUser, Text: text, Marker: true}
}
