package ui

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// resolve 的判定表就是降级矩阵（design.md §3）；逐行锁死，
// 防止后续把 NO_COLOR/CLICOLOR_FORCE 的优先级搞反。
func TestResolveMatrix(t *testing.T) {
	tests := []struct {
		name    string
		environ []string
		tty     bool
		styled  bool
		unicode bool
	}{
		{"真实终端", []string{"TERM=xterm-256color"}, true, true, true},
		{"管道", []string{"TERM=xterm-256color"}, false, false, false},
		{"NO_COLOR 置位（终端）", []string{"TERM=xterm", "NO_COLOR=1"}, true, false, true},
		{"NO_COLOR 置位（管道）", []string{"TERM=xterm", "NO_COLOR=1"}, false, false, false},
		{"NO_COLOR 优先于 CLICOLOR_FORCE", []string{"NO_COLOR=1", "CLICOLOR_FORCE=1"}, false, false, false},
		{"CLICOLOR_FORCE 穿透管道（符号仍 ASCII）", []string{"CLICOLOR_FORCE=1"}, false, true, false},
		{"TERM=dumb（终端）", []string{"TERM=dumb"}, true, false, false},
		{"SPECRUNE_ASCII 强制回退", []string{"TERM=xterm", "SPECRUNE_ASCII=1"}, true, true, false},
		{"NO_COLOR 空串不算置位", []string{"TERM=xterm", "NO_COLOR="}, true, true, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			styled, uni := resolve(tt.environ, tt.tty)
			if styled != tt.styled || uni != tt.unicode {
				t.Fatalf("resolve(%v, tty=%v) = (%v, %v), want (%v, %v)",
					tt.environ, tt.tty, styled, uni, tt.styled, tt.unicode)
			}
		})
	}
}

// 非 TTY 输出（测试 buffer 即是）必须零 ANSI——这是 req:cli-contract#cli-interaction-style 降级矩阵的
// 回归底线，任何 token 与出口的组合都不得漏出转义序列。
func TestNonTTYOutputHasZeroANSI(t *testing.T) {
	var buf bytes.Buffer
	e := NewEnv(&buf, nil, os.Environ())
	if e.styled {
		t.Fatal("buffer 不是终端，Env 应落在零 ANSI 档")
	}
	e.Printf("%s 已创建 %s %d%%\n", e.OkMark(), e.Bold("x"), 40)
	e.ERR("失败")
	e.Warn("警告")
	_ = e.Items(2, 5)
	if strings.Contains(buf.String(), "\x1b") {
		t.Fatalf("零 ANSI 档输出混入转义序列: %q", buf.String())
	}
}

// WithWriter 必须保留能力判定：输出预算把 stdout 换成缓冲区时，TTY 上的
// 颜色与符号不能因为「buffer 不是终端」而整体降级。
func TestWithWriterKeepsCapabilities(t *testing.T) {
	// 钉死 lipgloss 出口 profile：否则 styled 档在非 TTY 上仍会被降采样成纯文本，
	// 断言「没有转义」就变成空转（见 backend/testing-guidelines#terminal-and-render）。
	t.Setenv("CLICOLOR_FORCE", "1")
	t.Setenv("COLORTERM", "truecolor")
	t.Setenv("NO_COLOR", "")
	t.Setenv("TERM", "xterm-256color")

	var styled, plain bytes.Buffer
	styledEnv := NewEnvWith(&plain, true, true, true)
	styledEnv.WithWriter(&styled).Println(styledEnv.Bold("x"))
	if !strings.Contains(styled.String(), "\x1b") {
		t.Fatalf("WithWriter 丢了 styled 能力: %q", styled.String())
	}

	var plainOut, src bytes.Buffer
	plainEnv := NewEnvWith(&src, false, false, true)
	plainEnv.WithWriter(&plainOut).Println(plainEnv.Bold("x"))
	if strings.Contains(plainOut.String(), "\x1b") {
		t.Fatalf("WithWriter 凭空造出 ANSI: %q", plainOut.String())
	}
}

// isTTY 与降级判定：buffer / 非 *os.File 一律非终端。
func TestIsTTY(t *testing.T) {
	if isTTY(&bytes.Buffer{}) {
		t.Fatal("bytes.Buffer 不应判为终端")
	}
	var w ioWriterSpy
	if isTTY(w) {
		t.Fatal("非 *os.File 不应判为终端")
	}
}

// 字符设备不是终端：exec.Cmd 不设 Stdin 时子进程拿到的 os.DevNull 正是字符设备，
// 按字符设备位判定会把它当成终端，detached 的 `update --yes` 因此进了交互表单。
//
// 这里只钉「非终端」一侧。「真终端判为终端」需要真控制台，按
// req:guides/testing-guidelines#assertion-choice 不进单测。
func TestIsTerminalRejectsCharacterDevices(t *testing.T) {
	devnull, err := os.OpenFile(os.DevNull, os.O_RDONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = devnull.Close() })
	if fi, err := devnull.Stat(); err != nil || fi.Mode()&os.ModeCharDevice == 0 {
		t.Fatalf("夹具前提失效：%s 应是字符设备（err=%v）", os.DevNull, err)
	}

	if isTerminalFile(devnull) {
		t.Fatalf("os.DevNull（%s）是字符设备，不是终端", os.DevNull)
	}
	if isTTYReader(devnull) {
		t.Fatal("isTTYReader 不应把空设备判为终端")
	}
	if isTTY(devnull) {
		t.Fatal("isTTY 不应把空设备判为终端")
	}

	plain, err := os.Create(filepath.Join(t.TempDir(), "plain.txt"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = plain.Close() })
	if isTerminalFile(plain) {
		t.Fatal("普通文件不是终端")
	}
}

type ioWriterSpy struct{}

func (ioWriterSpy) Write(p []byte) (int, error) { return len(p), nil }
