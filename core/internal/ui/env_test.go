package ui

import (
	"bytes"
	"os"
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

type ioWriterSpy struct{}

func (ioWriterSpy) Write(p []byte) (int, error) { return len(p), nil }
