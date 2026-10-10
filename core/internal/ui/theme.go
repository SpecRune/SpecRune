package ui

import (
	"charm.land/huh/v2"
	"charm.land/lipgloss/v2"
)

// theme 用本仓色板构造 huh 主题（design.md §5）。
//
// 不直接用 huh.ThemeCharm：它的紫/品红与 req:cli-contract#cli-interaction-style「一色一义」冲突，会让交互层与
// 输出层变成两套视觉语言（同一个终端里，列表用蓝绿琥珀、表单却用紫粉）。
//
// isDark 用 huh 传进来的值（Bubble Tea 在表单启动时查询终端背景），而不是我们
// 自己缓存的探测结果——主题必须与表单内部渲染对背景的判断一致，否则会出现
// 「输出层按深色、表单按浅色」的割裂。
func (e *Env) theme() huh.Theme {
	return huh.ThemeFunc(func(isDark bool) *huh.Styles {
		t := huh.ThemeBase(isDark)
		ld := lipgloss.LightDark(isDark)
		accent := ld(lipgloss.Color(colLightAccent), lipgloss.Color(colDarkAccent))
		ok := ld(lipgloss.Color(colLightOK), lipgloss.Color(colDarkOK))
		danger := ld(lipgloss.Color(colLightDanger), lipgloss.Color(colDarkDanger))
		muted := ld(lipgloss.Color(colLightMuted), lipgloss.Color(colDarkMuted))

		// 用 .Foreground(...) 就地改色而不是整个替换：ThemeBase 已在部分字段上
		// SetString（→ ← [•] 等），替换会把字形一起丢掉。
		t.Focused.Base = t.Focused.Base.BorderForeground(muted)
		t.Focused.Card = t.Focused.Base
		t.Focused.Title = t.Focused.Title.Foreground(accent).Bold(true)
		t.Focused.NoteTitle = t.Focused.NoteTitle.Foreground(accent).Bold(true)
		t.Focused.Description = t.Focused.Description.Foreground(muted)
		t.Focused.ErrorIndicator = t.Focused.ErrorIndicator.Foreground(danger)
		t.Focused.ErrorMessage = t.Focused.ErrorMessage.Foreground(danger)
		t.Focused.SelectSelector = t.Focused.SelectSelector.Foreground(accent)
		t.Focused.MultiSelectSelector = t.Focused.MultiSelectSelector.Foreground(accent)
		t.Focused.NextIndicator = t.Focused.NextIndicator.Foreground(accent)
		t.Focused.PrevIndicator = t.Focused.PrevIndicator.Foreground(accent)
		t.Focused.SelectedOption = t.Focused.SelectedOption.Foreground(ok)
		// 勾选前缀换成符号系统里的 ✓ / □（含 ASCII 回退），与输出层同一套字形。
		t.Focused.SelectedPrefix = t.Focused.SelectedPrefix.Foreground(ok).SetString(e.Sym(SymOK) + " ")
		t.Focused.UnselectedPrefix = t.Focused.UnselectedPrefix.Foreground(muted).SetString(e.Sym(SymCellTodo) + " ")
		t.Focused.FocusedButton = t.Focused.FocusedButton.Background(accent)
		t.Focused.BlurredButton = t.Focused.BlurredButton.Foreground(muted)

		// 失焦字段：沿用 ThemeBase 的隐藏边框，但颜色与选择器跟着主题走。
		t.Blurred = t.Focused
		t.Blurred.Base = t.Blurred.Base.BorderStyle(lipgloss.HiddenBorder())
		t.Blurred.MultiSelectSelector = lipgloss.NewStyle().SetString("  ")
		return t
	})
}
