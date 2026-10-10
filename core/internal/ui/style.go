package ui

// 语义色值对（design.md §1）：输出层（buildStyles）与 huh 主题（theme.go）
// 共用同一组常量——两套色板各自维护必然漂移，而「一色一义」正是本体系的立身点。
const (
	colLightAccent, colDarkAccent = "#2b5f9e", "#6ba1ff"
	colLightOK, colDarkOK         = "#27693a", "#56c596"
	colLightWarn, colDarkWarn     = "#8a5e0c", "#e0b341"
	colLightDanger, colDarkDanger = "#b5352e", "#ef7a6d"
	colLightMuted, colDarkMuted   = "#5f5e57", "#8b939e"
)

// 语义样式原语（req:cli-contract#cli-interaction-style 一色一义）。
//
// 色只绑语义、绝不复用；灰（muted）不算色相。token 方法在零 ANSI 档
// 直接返回原文——调用方无需关心降级档位。

// Bold 强调：命令、任务 ID、实体名、节标题（不加色，字重即语义）。
func (e *Env) Bold(s string) string {
	if !e.styled {
		return s
	}
	return e.styles.bold.Render(s)
}

// Accent 活动：in_progress 状态、命令 token、光标、选中项。
func (e *Env) Accent(s string) string {
	if !e.styled {
		return s
	}
	return e.styles.accent.Render(s)
}

// OkText 成功语义文本：✓、completed、■ 完成单元。
func (e *Env) OkText(s string) string {
	if !e.styled {
		return s
	}
	return e.styles.ok.Render(s)
}

// WarnText 注意：警告、P1、planning。
func (e *Env) WarnText(s string) string {
	if !e.styled {
		return s
	}
	return e.styles.warn.Render(s)
}

// Danger 错误：✗、错误标签、「错误: 」前缀。
func (e *Env) Danger(s string) string {
	if !e.styled {
		return s
	}
	return e.styles.danger.Render(s)
}

// Muted 弱化：元数据、占位符、注记、□ 待办单元。
func (e *Env) Muted(s string) string {
	if !e.styled {
		return s
	}
	return e.styles.muted.Render(s)
}
