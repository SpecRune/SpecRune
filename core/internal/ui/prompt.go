package ui

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
)

// 交互组件（req:cli-contract#cli-style-contract）：编号逐行问答。
//
// 2026-12-14 修订背景：自 09-27 起单选列表由 huh（Bubble Tea）渲染，代价是
// 整个 charm 栈 + 「接管终端」这一整类失败面（DECRQM/kitty 查询在无终端回复的
// 宿主里空转，11-07 DSH 面板实录）。选项最多 6 个、只在人手动忽略旗标时出现，
// 用一行编号回答足够；去掉接管后 raw mode、光标、宽度、profile 推导全部消失。
//
// 两条必须守住的边界：
//  1. **非交互短路发生在读行之前**——非终端 stdin 不进读行循环，也不打印任何
//     东西（管道/重定向/空设备绝不能挂住等输入）。
//  2. 取消语义统一映射到 ErrCanceled 之外的一侧：读不到有效回答就返回 -1，
//     由调用方各自决定兜底文案。

// ErrCanceled 表示调用方要以「取消」收场（退出码 0，磁盘一个字节都不动）。
//
// 它不由本文件产生：`init` 的一屏预览（cli/init_preview.go）在 EOF、`q`、
// 子提示断流三处返回它，cli 侧据此打印「已取消，未写入任何文件」。
var ErrCanceled = errors.New("交互已取消")

// Option 是一个单选项：Label 给人看，Value 是返回标识。
type Option struct {
	Label string
	Value string
}

// Prompt 绑定一次问答的 stdin：File 用来判「能不能交互」，Lines 用来读行。
//
// 两者必须指向同一个流。同一个 *os.File 上不能开两个 bufio.Reader：先开的
// 那个会把粘贴进来的多行一起吞进自己的缓冲，后开的那个永远等不到数据。
// cli 的行读取器是进程内唯一一份（cli/App.lineReader），这里只借用。
type Prompt struct {
	File  *os.File
	Lines *bufio.Reader
}

// pickerMaxInvalid 是连续无效输入的容忍次数：到点按「放弃」处理，
// 不让一段乱输入把人卡在问答里。
const pickerMaxInvalid = 3

// Select 打印编号列表并从 p 读一行，返回选中项下标；拿不到选择返回 -1。
//
// 回答语义：空行 = 默认项（下标 defaultIdx，越界按 0），`1..n` = 对应项，
// 其余重问。EOF / Ctrl-D 返回 -1。非终端 stdin（管道、文件、空设备）直接
// 返回 -1，**不打印任何东西**——由调用方决定兜底（req:cli-contract#cli-style-contract）。
func (e *Env) Select(p Prompt, message string, items []Option, defaultIdx int) int {
	if len(items) == 0 || p.File == nil || p.Lines == nil || !isTerminalFile(p.File) {
		return -1
	}
	if defaultIdx < 0 || defaultIdx >= len(items) {
		defaultIdx = 0
	}
	e.printPicker(message, items, defaultIdx)

	invalid := 0
	for {
		line, err := p.Lines.ReadString('\n')
		if err != nil && strings.TrimSpace(line) == "" {
			// 行还没开始就断了（EOF / Ctrl-D）：补一个换行，别让调用方的
			// 后续输出接在提示符同一行上。
			e.Println()
			return -1
		}
		if idx, ok := parseChoice(line, len(items), defaultIdx); ok {
			return idx
		}
		invalid++
		if invalid >= pickerMaxInvalid {
			e.Println(e.Muted(fmt.Sprintf("输入无效 %d 次，已放弃。", invalid)))
			return -1
		}
		e.Println(e.Muted(fmt.Sprintf("输入 1-%d，或直接回车取默认 [%d]", len(items), defaultIdx+1)))
	}
}

// printPicker 打出一屏：问题一行、编号选项各一行、空行、带默认值的提示符。
//
// 提示符不换行——回答直接接在它后面，读一行即可。
func (e *Env) printPicker(message string, items []Option, defaultIdx int) {
	var b strings.Builder
	b.WriteString(message)
	b.WriteString("\n")
	for i, it := range items {
		fmt.Fprintf(&b, "  [%d] %s\n", i+1, it.Label)
	}
	fmt.Fprintf(&b, "\n选择 [%d]: ", defaultIdx+1)
	e.Print(b.String())
}

// parseChoice 把一行回答翻译成下标。纯函数，单测锚点（读行本身要真终端，
// 按 req:guides/testing-guidelines 不进单测）。
//
//	""            → 默认项
//	"2"           → 下标 1（编号从 1 起）
//	"0" / "7" / "x" → 无效
func parseChoice(line string, n, defaultIdx int) (int, bool) {
	s := strings.TrimSpace(line)
	if s == "" {
		return defaultIdx, true
	}
	v, err := strconv.Atoi(s)
	if err != nil || v < 1 || v > n {
		return 0, false
	}
	return v - 1, true
}
