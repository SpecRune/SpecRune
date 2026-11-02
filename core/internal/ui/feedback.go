package ui

import (
	"fmt"
	"strings"
)

// 反馈行与进度阵列的统一出口（req:cli-contract#cli-interaction-style 反馈行语法 / design.md §4）。
//
// 全部 ✓/✗ 反馈行必须走这里，禁止调用点自造格式；
// 「警告: 」「说明: 」等既有文案前缀由调用方携带——本包只负责
// 语义着色与符号锚点，不改写文本契约。

// OkMark 带成功色的成功符号（绿 ✓，ASCII 档为 +）。
func (e *Env) OkMark() string { return e.OkText(e.Sym(SymOK)) }

// OK 成功反馈行：绿 ✓ + 默认色文本 + 实体名 bold（req:cli-contract#cli-interaction-style）。
// entity 非空时以「: entity」接在文本后——格式串里不要再放实体占位。
func (e *Env) OK(entity, format string, args ...any) {
	line := e.OkMark() + " " + fmt.Sprintf(format, args...)
	if entity != "" {
		line += ": " + e.Bold(entity)
	}
	e.Println(line)
}

// OKf 成功反馈行的自由形态：实体不出现在行尾时（如「原为: x）」），
// 由调用方自行用 OkMark + Bold 组装。
func (e *Env) OKf(format string, args ...any) {
	e.Println(fmt.Sprintf(format, args...))
}

// ERR 错误反馈行：红 ✗ + 整行红 + 「错误: 」前缀锚点（req:cli-contract#cli-interaction-style）。
// 整行红是刻意的：错误行必须在余光里先于文字被识别。
func (e *Env) ERR(format string, args ...any) {
	e.Println(e.Danger(e.Sym(SymErr) + " 错误: " + fmt.Sprintf(format, args...)))
}

// Warn 警告行：注意色整行渲染（警告、P1 类语义）。
func (e *Env) Warn(format string, args ...any) {
	e.Println(e.WarnText(fmt.Sprintf(format, args...)))
}

// Items 渲染子任务阵列「■■□ 2/3」：1 ■ = 1 项，总格数 = 子任务总数。
// done 越界截断到 [0,total]；total ≤ 0 视为无子任务，返回空串。
//
// 这是本任务唯一的「数量」渲染器：任务级完成度只能从子任务派生
// （TaskSummary 无百分比字段），而 1■=1项 比百分比刻度更精确——
// 百分比会把 7/12 和 8/12 压成同一格数，与 ISOTYPE「重复表数量」的
// 忠实度相悖。契约见 req:cli-contract#cli-style-contract（已同步删去 20% 刻度条款）。
func (e *Env) Items(done, total int) string {
	if total <= 0 {
		return ""
	}
	filled := min(max(done, 0), total)
	var b strings.Builder
	for range filled {
		b.WriteString(e.OkText(e.Sym(SymCellDone)))
	}
	for range total - filled {
		b.WriteString(e.Muted(e.Sym(SymCellTodo)))
	}
	fmt.Fprintf(&b, " %d/%d", filled, total)
	return b.String()
}

// StatusPill 状态药丸：planning ○（注意色）/ in_progress·active ●（活动色）/
// completed·done ✓（成功色）/ 其余弱化。图标与标签同色，状态列扫读线
// 一眼可辨；width > 0 时标签按 rune 宽补齐（列对齐在着色前做，
// 着色后的串混入 ANSI，pad 会数错）。width ≤ 0 为自然宽度。
func (e *Env) StatusPill(status string, width int) string {
	icon, paint := e.statusGlyph(status)
	if icon == "" {
		return paint(PadRight(status, width))
	}
	return paint(icon + " " + PadRight(status, width))
}

// statusGlyph 把归一化后的状态值映射到符号与语义色（design.md §1）。
// 状态字面量常量定义在 specrune 层，ui 不反向依赖，收窄后的字符串直接
// 匹配；"done"/"active" 是历史数据里出现的等价值，一并兼容。
func (e *Env) statusGlyph(status string) (icon string, paint func(string) string) {
	switch status {
	case "planning":
		return e.Sym(SymPlanning), e.WarnText
	case "in_progress", "active":
		return e.Sym(SymRunning), e.Accent
	case "completed", "done":
		return e.Sym(SymOK), e.OkText
	default:
		return "", e.Muted
	}
}

// PadRight 按 rune 宽右补空格到 n；超宽原样返回。n ≤ 0 不补。
//
// **仓内唯一实现**（req:backend/jscompat-primitives#duplicate-implementations）：
// `cli` 的列对齐与 `ui` 的状态药丸都调这里，不再各持一份。宽度按 **rune** 计
// 而非字节——中文按 1 个 rune 补齐，不会因 UTF-8 多字节把列宽算爆。
func PadRight(s string, n int) string {
	w := 0
	for range s {
		w++
	}
	if n <= 0 || w >= n {
		return s
	}
	return s + strings.Repeat(" ", n-w)
}
