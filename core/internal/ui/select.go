package ui

import (
	"bufio"
	"fmt"
	"io"
	"strings"
)

// Option 是一个单选项：Label 给人看，Value 是返回标识。
type Option struct {
	Label string
	Value string
}

// Select 弹一个逐行读的单选列表，返回选中项下标；拿不到选择返回 -1。
//
// 与 Checkbox（多选、raw 模式）分工：单选走逐行读——不需要 raw 模式，
// 管道/重定向下天然失效，非交互 stdin 直接返回 -1，由调用方决定回退
// （安全兜底或显式报错），绝不挂住等输入（§20.2）。
//
// 回车 = 默认项；序号 1..n 或选项值直输皆可；非法输入重新提示；
// EOF / Ctrl+D / 空 items 返回 -1。
func (e *Env) Select(in io.Reader, message string, items []Option, defaultIdx int) int {
	if !isTTYReader(in) || len(items) == 0 {
		return -1
	}
	e.Println(e.Bold(message))
	for i, it := range items {
		marker := " "
		if i == defaultIdx {
			marker = "*"
		}
		// 补齐在着色前做（着色后混入 ANSI 会数错宽）。
		e.Printf("  %s %d) %s\n", e.Accent(marker), i+1, it.Label)
	}
	reader := bufio.NewReader(in)
	for {
		e.Print(e.Accent("> "))
		line, err := reader.ReadString('\n')
		if idx := ParseChoice(line, items, defaultIdx); idx >= 0 {
			return idx
		}
		if err != nil {
			e.Println()
			return -1
		}
		e.Println(e.Muted(fmt.Sprintf("  无效输入：输入 1-%d、选项名，或回车取默认。", len(items))))
	}
}

// ParseChoice 把一行输入翻译成选项下标：回车取默认、序号 1..n、选项值
// 全匹配（大小写不敏感）。解析不了返回 -1。纯函数，单测锚点。
func ParseChoice(line string, items []Option, defaultIdx int) int {
	answer := strings.TrimSpace(line)
	if answer == "" {
		if defaultIdx >= 0 && defaultIdx < len(items) {
			return defaultIdx
		}
		return -1
	}
	for i, it := range items {
		if strings.EqualFold(answer, it.Value) {
			return i
		}
	}
	var num int
	if _, err := fmt.Sscanf(answer, "%d", &num); err == nil && num >= 1 && num <= len(items) {
		return num - 1
	}
	return -1
}
