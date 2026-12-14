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
//	16 色终端         → 语义色就是固定 16 色 SGR 码，不探测 profile、不探测背景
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
)

// Env 绑定一个输出流的样式环境。每个流（stdout / stderr）各建一个实例；
// 探测（TTY、环境变量）在构建时做一次。
type Env struct {
	w       io.Writer
	styled  bool // false = 零 ANSI 档：token 原样返回、出口写原始字节
	unicode bool // false = 符号走 ASCII 回退列
}

// NewEnv 探测目标流能力并构建样式环境（req:cli-contract#cli-interaction-style 降级矩阵）。
//
// 只探测输出流：16 色 SGR 码与终端主题无关，不再向终端写背景色查询
// （design.md D2 删掉的那次 OSC 查询），输入流因此不参与构建。
func NewEnv(out io.Writer, environ []string) *Env {
	enableLegacyANSI(out)
	styled, unicodeSymbols := resolve(environ, isTTY(out))
	return NewEnvWith(out, styled, unicodeSymbols)
}

// NewEnvWith 用显式能力组合构建 Env（单测与特殊宿主用）。
func NewEnvWith(out io.Writer, styled, unicodeSymbols bool) *Env {
	return &Env{w: out, styled: styled, unicode: unicodeSymbols}
}

// resolve 把降级矩阵翻译成「样式开关 + 符号集」二元判定。
//
// 样式开关：TTY 或 CLICOLOR_FORCE（显式要求穿透管道）才开，NO_COLOR 与
// TERM=dumb 一票否决。NO_COLOR 优先级高于 CLICOLOR_FORCE（no-color.org 惯例）。
//
// 符号集：只有真实 TTY 且非 dumb 才给 unicode；NO_COLOR 不改变符号集——
// 层级由形状承载（req:cli-contract#cli-interaction-style）。SPECRUNE_ASCII=1 手工强制 ASCII，供老 conhost
// 与极端环境兜底（design.md §2）。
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
// token 自带 SGR 序列（见 style.go），出口只管写字节；降级档 token 已是
// 纯文本，没有转义可漏。
func (e *Env) Printf(format string, args ...any) {
	fmt.Fprintf(e.w, format, args...) //nolint:errcheck // CLI 打印失败无补救动作
}

// Println 等价 Printf + 换行。
func (e *Env) Println(args ...any) {
	fmt.Fprintln(e.w, args...) //nolint:errcheck
}

// Print 等价 fmt.Fprint 的样式出口版本（帮助页整块文本用）。
func (e *Env) Print(args ...any) {
	fmt.Fprint(e.w, args...) //nolint:errcheck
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

// IsTerminal 报告 r 是否直连终端，是整个 CLI 唯一的终端判定；cli 侧的交互
// 判定（stdinInteractive）经它走，不另存一份。非 *os.File（管道里注入的
// bytes.Reader、测试 buffer）一律判否。
// 它不改文件的 poller 状态，调用之后同一个 *os.File 的 deadline 照常生效。
func IsTerminal(r any) bool {
	f, ok := r.(*os.File)
	return ok && isTerminalFile(f)
}

// isTerminalFile 是三类 TTY 判定的共同内核。判据是「句柄上能做终端操作」
// （Windows 查控制台模式，Unix 查 termios），不是字符设备位：NUL 与 /dev/null
// 都是字符设备，而 exec.Cmd 不设 Stdin 时子进程拿到的正是它。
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
	_ = conn.Control(func(fd uintptr) { terminal = isTerminalFD(fd) })
	return terminal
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
