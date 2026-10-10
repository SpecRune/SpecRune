package ui

import (
	"errors"
	"fmt"
	"io"
	"os"

	"charm.land/huh/v2"
)

// 交互组件（req:cli-contract#cli-style-contract）：用 Bubble Tea 生态的 huh 表单实现，不自研输入循环。
//
// 2026-09-27 修订背景：自研的 raw 模式重绘勾选框与逐行读单选，手感明显劣于
// 成熟 TUI 组件，而自研输入循环还要自己承下光标、宽度、终端状态的长尾。
//
// 两条必须守住的边界：
//  1. **非交互短路发生在构造表单之前**——Bubble Tea 程序会接管终端，绝不能
//     交给管道/重定向运行。判定由本文件与调用方（cli）共同保证。
//  2. 取消语义统一映射到 ErrCanceled：调用方各自决定文案（init 是「未写入
//     任何文件」，菜单是「保留现状」）。

// ErrCanceled 表示用户在交互组件里主动取消（Esc / Ctrl-C / 中止）。
var ErrCanceled = errors.New("交互已取消")

// CheckItem 是勾选框的一项：Label 是返回标识，Desc 是说明，On 是初值。
type CheckItem struct {
	Label string
	Desc  string
	On    bool
}

// Option 是一个单选项：Label 给人看，Value 是返回标识。
type Option struct {
	Label string
	Value string
}

// Checkbox 弹一个多选勾选框，返回被勾选项的 Label（**按 items 顺序**，与
// 迁入前的约定一致——调用方依赖这个顺序写盘）。
//
// in 必须是真实终端；非终端直接报错，不进 Bubble Tea。
func (e *Env) Checkbox(in *os.File, header string, items []CheckItem) ([]string, error) {
	if len(items) == 0 {
		return nil, nil
	}
	if in == nil || !isTerminalFile(in) {
		return nil, fmt.Errorf("stdin 不是终端，无法弹出勾选框")
	}

	var chosen []string
	form := e.checkboxForm(header, items, &chosen).WithInput(in)
	if err := form.Run(); err != nil {
		return nil, mapFormErr(err)
	}

	// huh 返回顺序不保证；按 items 顺序归一，调用方无需再排序。
	selected := make(map[string]bool, len(chosen))
	for _, c := range chosen {
		selected[c] = true
	}
	picked := make([]string, 0, len(chosen))
	for _, it := range items {
		if selected[it.Label] {
			picked = append(picked, it.Label)
		}
	}
	return picked, nil
}

// checkboxForm 组装多选表单。抽出来是为了能在测试里直接驱动表单模型
// （Init/Update/View），不必开真终端也不必引 pty。
func (e *Env) checkboxForm(header string, items []CheckItem, chosen *[]string) *huh.Form {
	opts := make([]huh.Option[string], 0, len(items))
	for _, it := range items {
		// 补齐在交给 huh 之前做：选项文本里混 ANSI 会数错宽。
		label := fmt.Sprintf("%-9s %s", it.Label, it.Desc)
		opts = append(opts, huh.NewOption(label, it.Label).Selected(it.On))
	}
	// 必须显式给高度，不能让 huh 自动算：它的自动分支（field_multiselect.go
	// updateViewportSize）先按选项数取满高，再把标题行从 yoffset 里减一次，
	// 等于把标题算了两遍——两个选项的视口只剩 1 行，看上去「少一个平台」。
	// 单选没这个问题（Select 的自动分支不减 yoffset），所以只有多选要钉。
	//
	// +1 是标题那一行。终端不够高时 huh 会把字段压回视口内并滚动，
	// 那才是我们想要的行为：宁可滚动，不要静默藏选项。
	return e.newForm(huh.NewMultiSelect[string]().
		Title(header).
		Options(opts...).
		Height(len(items) + 1).
		Value(chosen))
}

// Select 弹一个单选列表，返回选中项下标；拿不到选择返回 -1。
//
// 非交互 stdin（管道/重定向/测试注入）直接返回 -1，由调用方决定回退
// （安全兜底或显式报错），绝不挂住等输入（req:cli-contract#cli-style-contract）。
func (e *Env) Select(in io.Reader, message string, items []Option, defaultIdx int) int {
	if !isTTYReader(in) || len(items) == 0 {
		return -1
	}

	var chosen string
	form := e.selectForm(message, items, defaultIdx, &chosen).WithInput(in)
	if err := form.Run(); err != nil {
		return -1
	}
	for i, it := range items {
		if it.Value == chosen {
			return i
		}
	}
	return -1
}

// selectForm 组装单选表单；默认项 = 初始光标位置（先把 Value 赋成默认项的
// 取值，huh 会把光标停在匹配项上，回车即取默认——与迁入前「回车 = 默认项」
// 的行为等价）。抽出来是为了能在测试里直接驱动表单模型。
func (e *Env) selectForm(message string, items []Option, defaultIdx int, chosen *string) *huh.Form {
	if defaultIdx < 0 || defaultIdx >= len(items) {
		defaultIdx = 0
	}
	opts := make([]huh.Option[string], 0, len(items))
	for _, it := range items {
		opts = append(opts, huh.NewOption(it.Label, it.Value))
	}
	*chosen = items[defaultIdx].Value
	return e.newForm(huh.NewSelect[string]().Title(message).Options(opts...).Value(chosen))
}

// newForm 组装单组表单：接本仓主题、绑定输出流、inline 渲染
// （不传 tea.WithAltScreen——req:cli-contract#cli-style-non-goals 明确不进入备用屏）。
// 输入流由调用方按需接（WithInput），测试驱动模型时不接。
func (e *Env) newForm(field huh.Field) *huh.Form {
	form := huh.NewForm(huh.NewGroup(field)).WithTheme(e.theme())
	if e.w != nil {
		form = form.WithOutput(e.w)
	}
	return form
}

// mapFormErr 把 huh 的中止错误翻译成 ErrCanceled；其余原样返回。
func mapFormErr(err error) error {
	if errors.Is(err, huh.ErrUserAborted) || errors.Is(err, huh.ErrTimeout) {
		return ErrCanceled
	}
	return err
}
