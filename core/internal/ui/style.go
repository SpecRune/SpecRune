package ui

// 语义域 → 固定 16 色 SGR 码（req:cli-contract#cli-interaction-style 一色一义，design.md D2）。
//
// 为什么是 16 色而非真彩：
//   - 16 色由终端主题决定最终颜色，深色 / 浅色 / 高对比主题各自可读，不需要
//     再按背景明暗选一套 hex 色值对；
//   - 没有 color profile 推导，就没有「同一条断言在 Windows / Linux / CI 结论
//     不一」的坑（旧实现必须钉死 COLORTERM 才能断言具体序列）；
//   - 序列是常量，测试可以逐字节写死。
//
// 一色一义：每个语义域一个码，绝不复用；弱化不算色相，是墨的减淡（dim + 亮黑）。
const (
	sgrBold   = "\x1b[1m"    // 强调：命令、任务 ID、实体名、节标题
	sgrAccent = "\x1b[94m"   // 活动：in_progress、命令 token、光标、选中项
	sgrOK     = "\x1b[32m"   // 成功：✓、completed、■ 完成单元
	sgrWarn   = "\x1b[33m"   // 注意：警告、P1、planning
	sgrDanger = "\x1b[31m"   // 错误：✗、错误标签、「错误: 」前缀
	sgrMuted  = "\x1b[2;90m" // 弱化：元数据、占位符、注记、□ 待办单元
	sgrReset  = "\x1b[m"     // SGR 复位
)

// 语义样式原语。token 方法在零 ANSI 档直接返回原文——调用方无需关心降级档位。

// Bold 强调：命令、任务 ID、实体名、节标题（不加色，字重即语义）。
func (e *Env) Bold(s string) string { return e.paint(sgrBold, s) }

// Accent 活动：in_progress 状态、命令 token、光标、选中项。
func (e *Env) Accent(s string) string { return e.paint(sgrAccent, s) }

// OkText 成功语义文本：✓、completed、■ 完成单元。
func (e *Env) OkText(s string) string { return e.paint(sgrOK, s) }

// WarnText 注意：警告、P1、planning。
func (e *Env) WarnText(s string) string { return e.paint(sgrWarn, s) }

// Danger 错误：✗、错误标签、「错误: 」前缀。
func (e *Env) Danger(s string) string { return e.paint(sgrDanger, s) }

// Muted 弱化：元数据、占位符、注记、□ 待办单元。
func (e *Env) Muted(s string) string { return e.paint(sgrMuted, s) }

// paint 是六个语义 token 的唯一落地：styled 档用「码 + 原文 + 复位」包一层，
// 零 ANSI 档原样返回（降级是「不渲染」，不是「渲染后剥离」）。
func (e *Env) paint(code, s string) string {
	if !e.styled || s == "" {
		return s
	}
	return code + s + sgrReset
}
