// Package ui 是 specrune CLI 的唯一样式出口（req:cli-contract#cli-interaction-style）。
//
// 职责边界：语义色板、符号系统（含 ASCII 回退）、反馈行语法、进度阵列、
// 帮助页视觉叠加。业务代码不得手写 ANSI 转义；所有含样式 token 的输出
// 必须经 Env 的打印方法落地——降级剥离发生在出口处，直接 fmt.Print 到
// 原始流会把 ANSI 漏进管道（req:cli-contract#cli-interaction-style 降级矩阵是硬要求）。
//
// 降级矩阵（design.md §3，req:cli-contract#cli-style-contract）：
//
//	stdout 非 TTY     → 零 ANSI、ASCII 符号
//	NO_COLOR 置位     → 零 ANSI、保留 unicode 符号（形状承载层级）
//	TERM=dumb         → 零 ANSI、ASCII 符号
//	16 色 / 256 色    → 语义色经 lipgloss 自动降采样
//	--json            → 不经过本包（调用侧保证）
//
// 零 ANSI 的实现取「不渲染」而非「渲染后剥离」：样式 token 在降级档直接
// 返回原文，出口写原始字节——不依赖任何转义序列剥离器的完备性。
package ui

import (
	"fmt"
	"io"
	"os"
	"strings"
	"sync"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/term"
)

// Env 绑定一个输出流的样式环境。每个流（stdout / stderr）各建一个实例；
// 探测（TTY、环境变量、终端背景）在构建时做一次。
type Env struct {
	w       io.Writer
	styled  bool // false = 零 ANSI 档：token 原样返回、出口写原始字节
	unicode bool // false = 符号走 ASCII 回退列
	dark    bool // 终端背景明暗（色值对选择）
	styles  styleSet
}

// styleSet 是按背景明暗预构建的语义样式。构建一次、渲染复用；
// 每次调用 LightDark 重建 Style 是无谓的分配。
type styleSet struct {
	bold   lipgloss.Style
	accent lipgloss.Style
	ok     lipgloss.Style
	warn   lipgloss.Style
	danger lipgloss.Style
	muted  lipgloss.Style
}

// NewEnv 探测目标流能力并构建样式环境（req:cli-contract#cli-interaction-style 降级矩阵）。
//
// out / in 分别是输出流与输入流：背景色探测需要向终端写查询序列并从
// stdin 读响应，两者都得是真实终端才有意义。
func NewEnv(out io.Writer, in io.Reader, environ []string) *Env {
	enableLegacyANSI(out)
	tty := isTTY(out)
	styled, unicodeSymbols := resolve(environ, tty)
	return NewEnvWith(out, styled, unicodeSymbols, detectDark(in, out, tty))
}

// NewEnvWith 用显式能力组合构建 Env（单测与特殊宿主用）。
func NewEnvWith(out io.Writer, styled, unicodeSymbols, dark bool) *Env {
	e := &Env{w: out, styled: styled, unicode: unicodeSymbols, dark: dark}
	e.styles = buildStyles(dark)
	return e
}

// buildStyles 按背景明暗实例化语义样式（色值对见 design.md §1）。
func buildStyles(dark bool) styleSet {
	lightDark := lipgloss.LightDark(dark)
	fg := func(light, darkHex string) lipgloss.Style {
		return lipgloss.NewStyle().Foreground(lightDark(lipgloss.Color(light), lipgloss.Color(darkHex)))
	}
	return styleSet{
		bold:   lipgloss.NewStyle().Bold(true),
		accent: fg(colLightAccent, colDarkAccent),
		ok:     fg(colLightOK, colDarkOK),
		warn:   fg(colLightWarn, colDarkWarn),
		danger: fg(colLightDanger, colDarkDanger),
		// 弱化 = dim + 减淡的墨色（design.md §1：灰不算色相，是墨的减淡）。
		muted: lipgloss.NewStyle().Faint(true).Foreground(lightDark(lipgloss.Color(colLightMuted), lipgloss.Color(colDarkMuted))),
	}
}

// resolve 把降级矩阵翻译成「样式开关 + 符号集」二元判定。
//
// 样式开关：TTY 或 CLICOLOR_FORCE（显式要求穿透管道）才开，NO_COLOR 与
// TERM=dumb 一票否决。NO_COLOR 优先级高于 CLICOLOR_FORCE（no-color.org 惯例，
// 与 colorprofile 同序）。
//
// 符号集：只有真实 TTY 且非 dumb 才给 unicode；NO_COLOR 不改变符号集——
// 层级由形状承载（req:cli-contract#cli-interaction-style）。SPECRUNE_ASCII=1 手工强制 ASCII，供老 conhost
// 与极端环境兜底（design.md §2；表中 "SPECRunE_ASCII" 为笔误，取仓库
// 统一的 SPECRUNE_ 前缀）。
func resolve(environ []string, tty bool) (styled, unicodeSymbols bool) {
	env := environMap(environ)
	noColor := env["NO_COLOR"] != ""
	force := env["CLICOLOR_FORCE"] == "1" || env["CLICOLOR_FORCE"] == "true"
	dumb := env["TERM"] == "dumb"

	styled = (tty || force) && !noColor && !dumb
	unicodeSymbols = tty && !dumb && env["SPECRUNE_ASCII"] == ""
	return styled, unicodeSymbols
}

// Printf 把组装好的行写向绑定流。含样式 token 的输出必须走这里：
// styled 档经 lipgloss 出口按终端 profile 降采样（TrueColor→256→16），
// 非 styled 档直接写原始字节（token 已是纯文本，无转义可漏）。
func (e *Env) Printf(format string, args ...any) {
	if !e.styled {
		fmt.Fprintf(e.w, format, args...) //nolint:errcheck // CLI 打印失败无补救动作
		return
	}
	lipgloss.Fprintf(e.w, format, args...) //nolint:errcheck // 同上
}

// Println 等价 Printf + 换行。
func (e *Env) Println(args ...any) {
	if !e.styled {
		fmt.Fprintln(e.w, args...) //nolint:errcheck
		return
	}
	lipgloss.Fprintln(e.w, args...) //nolint:errcheck
}

// Print 等价 fmt.Fprint 的样式出口版本（帮助页整块文本用）。
func (e *Env) Print(args ...any) {
	if !e.styled {
		fmt.Fprint(e.w, args...) //nolint:errcheck
		return
	}
	lipgloss.Fprint(e.w, args...) //nolint:errcheck
}

// WithWriter 返回一个绑定到另一个输出流、但保留同一能力判定的 Env。
//
// 用途：输出预算把 stdout 换成内存缓冲时，样式判定必须沿用真实终端的能力——
// 直接对 buffer 调 NewEnv 会探测到「非 TTY」，TTY 上的颜色与符号会整体降级。
func (e *Env) WithWriter(w io.Writer) *Env {
	clone := *e
	clone.w = w
	return &clone
}

// isTTY 判断输出流是否直连终端；非 *os.File（测试 buffer、进程内注入）
// 视为否。
func isTTY(w io.Writer) bool {
	f, ok := w.(*os.File)
	return ok && isTerminalFile(f)
}

// isTTYReader 判断输入流是否直连终端（Select 的非交互判定用）。
func isTTYReader(r io.Reader) bool {
	f, ok := r.(*os.File)
	return ok && isTerminalFile(f)
}

// IsTerminal 报告 r 是否直连终端，是整个 CLI 唯一的终端判定；cli 侧的交互
// 判定经它走，不另存一份。非 *os.File（管道里注入的 bytes.Reader、测试 buffer）一律判否。
// 它不改文件的 poller 状态，调用之后同一个 *os.File 的 deadline 照常生效。
func IsTerminal(r any) bool {
	f, ok := r.(*os.File)
	return ok && isTerminalFile(f)
}

// isTerminalFile 是三类 TTY 判定的共同内核。判据是「句柄上能做终端操作」
// （Windows 查控制台模式，Unix 查 termios），不是字符设备位：NUL 与 /dev/null
// 都是字符设备，而 exec.Cmd 不设 Stdin 时子进程拿到的正是它。它与 huh /
// bubbletea 自己的终端判定同源，不会出现「这里判是终端、表单库判不是」的组合。
//
// 描述符经 SyscallConn 取：它不动 poller 的状态。换成 f.Fd() 会让同一个 *os.File
// 之后的 deadline 失效（os.File.Fd 的文档契约，Linux 上实测成立），而 hook-serve
// 的超时正压在 stdio 的 deadline 上（req:core/error-handling#degradation-contract）。
func isTerminalFile(f *os.File) bool {
	conn, err := f.SyscallConn()
	if err != nil {
		return false
	}
	terminal := false
	_ = conn.Control(func(fd uintptr) { terminal = term.IsTerminal(fd) })
	return terminal
}

// darkOnce / darkDetected 让背景探测在整个进程内只发生一次。
//
// 这是样式层唯一一处「读用户输入」的动作（OSC 查询 + 读 stdin 响应）。
// 重复执行既有性能代价，也可能在交互命令（init 的勾选框、各菜单）之前
// 多吞一次按键——交互组件起来时用户已经可能开始敲键了。做成进程级一次性，
// 把窗口收到最小。
var (
	darkOnce     sync.Once
	darkDetected bool
)

// detectDark 探测终端背景明暗。只在 in/out 都是真实终端时发起查询
// （查询会向终端写探测序列并等待响应，对管道毫无意义还有超时代价）；
// 探测失败默认深色——错一半只影响色值明暗，不影响语义绑定。
func detectDark(in io.Reader, out io.Writer, tty bool) bool {
	if !tty {
		return true
	}
	stdin, ok1 := in.(*os.File)
	stdout, ok2 := out.(*os.File)
	if !ok1 || !ok2 {
		return true
	}
	darkOnce.Do(func() { darkDetected = lipgloss.HasDarkBackground(stdin, stdout) })
	return darkDetected
}

// environMap 把 environ 切片转成查询表；同键后者覆盖（与进程语义一致）。
func environMap(environ []string) map[string]string {
	m := make(map[string]string, len(environ))
	for _, kv := range environ {
		if k, v, ok := strings.Cut(kv, "="); ok {
			m[k] = v
		}
	}
	return m
}
