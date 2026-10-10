package ui

import (
	"os"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"
)

// drive 用合成消息驱动表单模型（Init → Update → 命令回馈序列），不碰终端、
// 不引 pty。这是本仓对「交互路径不单测」惯例的例外：组件交给 huh 后，行为
// 可以在模型层直接验证，没有理由再留给人工。
//
// 必须展开 tea.BatchMsg 并递归回馈命令产物——这是 Bubble Tea 事件循环做的事；
// 只调一次 cmd() 会漏掉表单内部的 updateFieldMsg → updateOptionsMsg 链，
// 表现为选项永远为空（写成测试会得到假失败）。
func drive(t *testing.T, m huh.Model, msgs ...tea.Msg) huh.Model {
	t.Helper()
	budget := 200 // 命令链上限：spinner.Tick 这类自续命令不会停
	m = drain(t, m, m.Init(), &budget)
	for _, msg := range msgs {
		var cmd tea.Cmd
		m, cmd = m.Update(msg)
		m = drain(t, m, cmd, &budget)
	}
	return m
}

// drain 把一条命令的产物回馈给模型，递归展开批量命令，直到没有后续命令
// 或触及预算。
func drain(t *testing.T, m huh.Model, cmd tea.Cmd, budget *int) huh.Model {
	t.Helper()
	if cmd == nil || *budget <= 0 {
		return m
	}
	*budget--
	msg := cmd()
	if msg == nil {
		return m
	}
	if batch, ok := msg.(tea.BatchMsg); ok {
		for _, c := range batch {
			m = drain(t, m, c, budget)
		}
		return m
	}
	var next tea.Cmd
	m, next = m.Update(msg)
	return drain(t, m, next, budget)
}

// size 是表单渲染前必须喂的窗口尺寸（没有尺寸 huh 不排版）。
var size = tea.WindowSizeMsg{Width: 80, Height: 24}

// TestSelectEnterTakesDefaultItem：回车直接取默认项——迁入前「回车 = 默认项」
// 的行为在 huh 里靠「先给 Value 赋默认值」保住，这条测试就是它的钉子。
func TestSelectEnterTakesDefaultItem(t *testing.T) {
	e := NewEnvWith(&strings.Builder{}, true, true, true)
	items := []Option{{Label: "一", Value: "a"}, {Label: "二", Value: "b"}, {Label: "三", Value: "c"}}

	var chosen string
	form := e.selectForm("选一个", items, 2, &chosen)
	drive(t, form, size, tea.KeyPressMsg{Code: tea.KeyEnter})

	if chosen != "c" {
		t.Errorf("回车应取默认项 c，得到 %q", chosen)
	}
}

// TestSelectDownMovesSelection：方向键真的能移动选择（这正是自研逐行读
// 单选做不好、被换成 huh 的那个体验）。
func TestSelectDownMovesSelection(t *testing.T) {
	e := NewEnvWith(&strings.Builder{}, true, true, true)
	items := []Option{{Label: "一", Value: "a"}, {Label: "二", Value: "b"}, {Label: "三", Value: "c"}}

	var chosen string
	form := e.selectForm("选一个", items, 0, &chosen)
	drive(t, form, size,
		tea.KeyPressMsg{Code: tea.KeyDown},
		tea.KeyPressMsg{Code: tea.KeyDown},
		tea.KeyPressMsg{Code: tea.KeyEnter},
	)

	if chosen != "c" {
		t.Errorf("下移两次后回车应得 c，得到 %q", chosen)
	}
}

// TestCheckboxSpaceTogglesAndEnterConfirms：空格切换勾选、回车确认。
func TestCheckboxSpaceTogglesAndEnterConfirms(t *testing.T) {
	e := NewEnvWith(&strings.Builder{}, true, true, true)
	items := []CheckItem{{Label: "pi", Desc: "Pi 扩展", On: true}, {Label: "opencode", Desc: "OpenCode 插件", On: true}}

	var chosen []string
	form := e.checkboxForm("选平台", items, &chosen)
	// 光标初始在第一项：空格取消勾选，下移，回车确认。
	drive(t, form, size,
		tea.KeyPressMsg{Code: tea.KeySpace},
		tea.KeyPressMsg{Code: tea.KeyDown},
		tea.KeyPressMsg{Code: tea.KeyEnter},
	)

	if len(chosen) != 1 || chosen[0] != "opencode" {
		t.Errorf("取消第一项后应只剩 opencode，得到 %v", chosen)
	}
}

// TestFormsRenderTitleAndOptions：表单确实渲染出标题（与单选的选项文本），
// 验证主题/选项接线，而不是只看「能编译」。
//
// 这里只断言标题：多选的**选项列表**由 TestCheckboxShowsEveryOption 专门钉。
// （2026-09-29 修正：本文早前写着「选项装载走 huh 异步链、硬断言只会假失败」
// ——错的。装载确实走 updateFieldMsg → updateOptionsMsg，但 drive() 展开
// tea.BatchMsg 后选项照样进 filteredOptions；当时是没人试过就写下了「测不了」。
// 断言渲染不需要引 pty，只有真终端接管才需要。）
func TestFormsRenderTitleAndOptions(t *testing.T) {
	e := NewEnvWith(&strings.Builder{}, true, true, true)

	var chosen string
	selView := stripANSI(drive(t, e.selectForm("选择 workflow 模板", []Option{{Label: "native 模板", Value: "native"}}, 0, &chosen), size).View())
	if !strings.Contains(selView, "选择 workflow 模板") || !strings.Contains(selView, "native 模板") {
		t.Errorf("单选表单未渲染标题与选项:\n%s", selView)
	}

	var picked []string
	cbView := stripANSI(drive(t, e.checkboxForm("选择要初始化的平台", []CheckItem{{Label: "pi", Desc: "Pi 扩展"}}, &picked), size).View())
	if !strings.Contains(cbView, "选择要初始化的平台") {
		t.Errorf("多选表单未渲染标题:\n%s", cbView)
	}
}

// TestCheckboxShowsEveryOption：多选框必须一次列出全部选项，不许只露一个。
//
// 这条钉的是 huh v2 的一个陷阱：MultiSelect 不显式设 Height 时，它的自动分支
// 先按选项数取满高、再把标题行从 yoffset 里减一次（标题被算两遍），两个选项
// 的视口只剩 1 行。真机上表现为「候选框太矮，第二个平台看不见」——功能测试
// 全绿（选项都在、按键都对），只有渲染结果说谎。
func TestCheckboxShowsEveryOption(t *testing.T) {
	e := NewEnvWith(&strings.Builder{}, true, true, true)
	items := []CheckItem{
		{Label: "pi", Desc: "Pi 扩展", On: true},
		{Label: "opencode", Desc: "OpenCode 插件", On: true},
	}

	var picked []string
	view := stripANSI(drive(t, e.checkboxForm("选择要初始化的平台", items, &picked), size).View())
	for _, it := range items {
		if !strings.Contains(view, it.Label) {
			t.Errorf("多选框未显示选项 %q:\n%s", it.Label, view)
		}
	}
}

// 交互组件的可测面：非交互短路与空选项表。真实按键路径由上面的模型驱动
// 测试覆盖；只有「终端接管」本身（raw 模式、按键字节流）仍需人工确认。

// TestSelectNonInteractiveReturnsMinusOne：非终端 stdin（管道/测试注入）
// 不做任何输出、直接返回 -1——绝不挂住等输入，也绝不把 Bubble Tea 程序
// 交给管道运行（req:cli-contract#cli-style-contract 短路必须在构造表单之前）。
func TestSelectNonInteractiveReturnsMinusOne(t *testing.T) {
	var out strings.Builder
	e := NewEnvWith(&out, true, true, true)
	got := e.Select(strings.NewReader("1\n"), "选一个：", []Option{{Label: "a", Value: "a"}}, 0)
	if got != -1 {
		t.Errorf("非交互 Select = %d, 期望 -1", got)
	}
	if out.Len() != 0 {
		t.Errorf("非交互 Select 不应产生输出，得到 %q", out.String())
	}
}

// TestSelectEmptyItemsReturnsMinusOne：空选项表直接返回 -1，不弹空表单。
func TestSelectEmptyItemsReturnsMinusOne(t *testing.T) {
	var out strings.Builder
	e := NewEnvWith(&out, true, true, true)
	if got := e.Select(strings.NewReader(""), "选一个：", nil, 0); got != -1 {
		t.Errorf("空选项表 Select = %d, 期望 -1", got)
	}
	if out.Len() != 0 {
		t.Errorf("空选项表不应产生输出，得到 %q", out.String())
	}
}

// TestCheckboxEmptyItems：空选项表返回 (nil, nil)，不进终端。
func TestCheckboxEmptyItems(t *testing.T) {
	e := NewEnvWith(&strings.Builder{}, true, true, true)
	picked, err := e.Checkbox(nil, "标题", nil)
	if err != nil || picked != nil {
		t.Errorf("空选项表 Checkbox = (%v, %v), 期望 (nil, nil)", picked, err)
	}
}

// TestCheckboxRejectsNonTerminal：非终端的 *os.File（如重定向进来的普通文件）
// 必须直接报错，不能让 Bubble Tea 接管。
func TestCheckboxRejectsNonTerminal(t *testing.T) {
	f, err := os.CreateTemp(t.TempDir(), "not-a-tty")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	e := NewEnvWith(&strings.Builder{}, true, true, true)
	if _, err := e.Checkbox(f, "标题", []CheckItem{{Label: "a", Desc: "d"}}); err == nil {
		t.Error("非终端文件应报错，得到 nil")
	}
}

// TestThemeUsesRepoPalette：主题必须来自本仓色板而非 huh 默认（req:cli-contract#cli-interaction-style 一色一义）。
// 断言色值三元组而非整段 SGR——标题带 bold，SGR 会合并成 1;38;2;…。
func TestThemeUsesRepoPalette(t *testing.T) {
	e := NewEnvWith(&strings.Builder{}, true, true, true)
	// colorOf 从 color_test.go 的精确序列里取「38;2;R;G;B」部分。
	colorOf := func(seq string) string { return strings.TrimSuffix(strings.TrimPrefix(seq, "\x1b["), "m") }

	dark := e.theme().Theme(true)
	if got := dark.Focused.Title.Render("x"); !strings.Contains(got, colorOf(seqAccentDark)) {
		t.Errorf("深色主题标题应落 accent（%q），得到 %q", seqAccentDark, got)
	}
	if got := dark.Focused.SelectSelector.String(); !strings.Contains(got, colorOf(seqAccentDark)) {
		t.Errorf("深色主题选择指示器应落 accent，得到 %q", got)
	}
	if got := dark.Focused.ErrorMessage.Render("x"); !strings.Contains(got, colorOf(seqDangerDark)) {
		t.Errorf("深色主题错误信息应落 danger，得到 %q", got)
	}
	if got := dark.Focused.SelectedOption.Render("x"); !strings.Contains(got, colorOf(seqOkDark)) {
		t.Errorf("深色主题已选项应落 ok，得到 %q", got)
	}

	light := e.theme().Theme(false)
	if got := light.Focused.Title.Render("x"); !strings.Contains(got, colorOf(seqAccentLite)) {
		t.Errorf("浅色主题标题应落 accent（%q），得到 %q", seqAccentLite, got)
	}
}

// TestThemeSelectedPrefixUsesSymbolTable：勾选前缀取自符号系统（含 ASCII 回退），
// 而不是 huh 默认的 [•]——输出层与交互层共用同一套字形。
func TestThemeSelectedPrefixUsesSymbolTable(t *testing.T) {
	for _, unicode := range []bool{true, false} {
		e := NewEnvWith(&strings.Builder{}, true, unicode, true)
		styles := e.theme().Theme(true)
		got := stripANSI(styles.Focused.SelectedPrefix.String())
		want := e.Sym(SymOK) + " "
		if got != want {
			t.Errorf("unicode=%v: 勾选前缀 = %q, 期望 %q", unicode, got, want)
		}
		todo := stripANSI(styles.Focused.UnselectedPrefix.String())
		if wantTodo := e.Sym(SymCellTodo) + " "; todo != wantTodo {
			t.Errorf("unicode=%v: 未选前缀 = %q, 期望 %q", unicode, todo, wantTodo)
		}
	}
}
