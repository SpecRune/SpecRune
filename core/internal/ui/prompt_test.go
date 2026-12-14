package ui

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 交互组件的可测面：编号解析是纯函数，非交互短路是判定，二者都在这里钉。
// 真终端里的按键与读行路径无法在单测里表达（需要真控制台），按
// req:guides/testing-guidelines#assertion-choice 留给人工手测。

// TestParseChoice 锁编号语义：空行 = 默认项，1..n = 对应下标（编号从 1 起），
// 越界与非数字一律无效。
func TestParseChoice(t *testing.T) {
	tests := []struct {
		name       string
		line       string
		n          int
		defaultIdx int
		want       int
		wantOK     bool
	}{
		{"空行取默认", "", 3, 1, 1, true},
		{"只有空白也取默认", "  \t\n", 3, 2, 2, true},
		{"首项", "1\n", 3, 0, 0, true},
		{"末项", "3\n", 3, 0, 2, true},
		{"带空格", "  2  \n", 3, 0, 1, true},
		{"没有换行也算", "2", 3, 0, 1, true},
		{"0 越界", "0\n", 3, 0, 0, false},
		{"n+1 越界", "4\n", 3, 0, 0, false},
		{"负数", "-1\n", 3, 0, 0, false},
		{"非数字", "x\n", 3, 0, 0, false},
		{"字母档已取消", "a\n", 6, 0, 0, false},
		{"单项表", "1\n", 1, 0, 0, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := parseChoice(tt.line, tt.n, tt.defaultIdx)
			if ok != tt.wantOK || (ok && got != tt.want) {
				t.Fatalf("parseChoice(%q, n=%d, default=%d) = (%d, %v), want (%d, %v)",
					tt.line, tt.n, tt.defaultIdx, got, ok, tt.want, tt.wantOK)
			}
		})
	}
}

// TestSelectNonInteractiveReturnsMinusOne：非终端 stdin（重定向进来的普通文件）
// 不做任何输出、直接返回 -1——绝不挂住等输入（req:cli-contract#cli-style-contract）。
func TestSelectNonInteractiveReturnsMinusOne(t *testing.T) {
	f, err := os.Create(filepath.Join(t.TempDir(), "not-a-tty"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.Close() })

	var out strings.Builder
	e := NewEnvWith(&out, true, true)
	got := e.Select(Prompt{File: f, Lines: bufio.NewReader(strings.NewReader("1\n"))},
		"选一个：", []Option{{Label: "a", Value: "a"}}, 0)
	if got != -1 {
		t.Errorf("非交互 Select = %d, 期望 -1", got)
	}
	if out.Len() != 0 {
		t.Errorf("非交互 Select 不应产生输出，得到 %q", out.String())
	}
}

// TestSelectZeroPromptReturnsMinusOne：句柄或读取器缺失（stdin 不是 *os.File、
// 或构造函数没接上）同样不打印、直接 -1。
func TestSelectZeroPromptReturnsMinusOne(t *testing.T) {
	var out strings.Builder
	e := NewEnvWith(&out, true, true)
	if got := e.Select(Prompt{}, "选一个：", []Option{{Label: "a", Value: "a"}}, 0); got != -1 {
		t.Errorf("零值 Prompt Select = %d, 期望 -1", got)
	}
	if out.Len() != 0 {
		t.Errorf("零值 Prompt 不应产生输出，得到 %q", out.String())
	}
}

// TestSelectEmptyItemsReturnsMinusOne：空选项表直接返回 -1，不打印空列表。
func TestSelectEmptyItemsReturnsMinusOne(t *testing.T) {
	f, err := os.OpenFile(os.DevNull, os.O_RDONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.Close() })

	var out strings.Builder
	e := NewEnvWith(&out, true, true)
	if got := e.Select(Prompt{File: f, Lines: bufio.NewReader(strings.NewReader(""))}, "选一个：", nil, 0); got != -1 {
		t.Errorf("空选项表 Select = %d, 期望 -1", got)
	}
	if out.Len() != 0 {
		t.Errorf("空选项表不应产生输出，得到 %q", out.String())
	}
}
