package specrune

// 上游遗留标识集中定义。
//
// 这些字符串属于分叉之前的上游工具，运行期一律不认；**只在 import 的
// 识别 / 迁移 / 清理链路上使用**。其余代码不得内联它们的字面量——需要时
// 引用本文件的常量或常量拼接，保证「上游叫什么」只有这一处知识。
const (
	// LegacyUpstreamPrefix 是上游受管文件、目录与二进制的统一命名前缀。
	LegacyUpstreamPrefix = "trellis"

	// LegacyJournalMarker 是上游 journal 条目的 HTML 注释标记。
	LegacyJournalMarker = LegacyUpstreamPrefix + "-session:"

	// LegacyBinaryName / LegacyBinaryNameExe 是上游 CLI 的可执行文件名。
	LegacyBinaryName    = LegacyUpstreamPrefix
	LegacyBinaryNameExe = LegacyUpstreamPrefix + ".exe"

	// LegacyBlockStart / LegacyBlockEnd 是上游写进 ~/AGENTS.md 的整段边界标记。
	LegacyBlockStart = "TRELLIS:START"
	LegacyBlockEnd   = "TRELLIS:END"
)

// legacyAgentFileName 返回上游子代理文件名（`<前缀>-<role>.md`）。
func legacyAgentFileName(role string) string {
	return LegacyUpstreamPrefix + "-" + role + ".md"
}
