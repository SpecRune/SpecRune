package ui

import "strings"

// 帮助页视觉叠加（req:cli-contract#cli-interaction-style / design.md §4.6）。
//
// 硬约束：req:cli-contract#cli-self-discovery-contract 帮助文本内容逐字不变，样式只叠加——本文件的所有变换
// 都必须满足「剥离 ANSI 后与原文逐字节一致」，由调用侧测试锁死。

// StyleHelp 给帮助文本叠加视觉层次：
//   - 无缩进且以「:」结尾的行是节标题，整行 bold；
//   - 行内选项 token（-f / --force 形态，前导为行首/空白/[/(/|）muted。
//
// 实现按字节扫描：只关心 ASCII 边界字符，UTF-8 多字节序列的高位字节
// 不会撞上这些取值，中文正文安全。
func (e *Env) StyleHelp(text string) string {
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		if isSectionHeader(line) {
			lines[i] = e.Bold(line)
			continue
		}
		if line == "" {
			continue
		}
		lines[i] = e.muteOptionTokens(line)
	}
	return strings.Join(lines, "\n")
}

// isSectionHeader 判定节标题：非空、无前导空白、以半角冒号结尾。
// 「用法:」「项目:」「常用意图速查（…）:」都落在这里；缩进的续行
// 与条目行一律不算。
func isSectionHeader(line string) bool {
	if line == "" || line[0] == ' ' || line[0] == '\t' {
		return false
	}
	return strings.HasSuffix(line, ":")
}

// muteOptionTokens 把一行内的选项 token 换成 muted 渲染，其余字节
// 原样保留（对齐空格一个不动——它们是版面的一部分）。
func (e *Env) muteOptionTokens(line string) string {
	var b strings.Builder
	i := 0
	for i < len(line) {
		if n := optionTokenLen(line, i); n > 0 {
			b.WriteString(e.Muted(line[i : i+n]))
			i += n
			continue
		}
		b.WriteByte(line[i])
		i++
	}
	return b.String()
}

// optionTokenLen 返回从位置 i 开始的选项 token 长度；不是 token 返回 0。
// token 形态：-x 或 --x-y（横线后必须紧跟字母，避免把「set-base-branch」
// 里的「-branch」之类误吃）；首字符前的合法边界：行首、空白、「[」「(」「|」。
func optionTokenLen(line string, i int) int {
	if line[i] != '-' {
		return 0
	}
	if i > 0 {
		switch line[i-1] {
		case ' ', '\t', '[', '(', '|':
		default:
			return 0
		}
	}
	j := i + 1
	if j < len(line) && line[j] == '-' {
		j++
	}
	if j >= len(line) || !isAlpha(line[j]) {
		return 0
	}
	for j < len(line) && isOptionChar(line[j]) {
		j++
	}
	return j - i
}

func isAlpha(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }

func isOptionChar(c byte) bool { return isAlpha(c) || c == '-' || c >= '0' && c <= '9' }
