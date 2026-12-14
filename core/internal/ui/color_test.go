package ui

import (
	"strings"
	"testing"
)

// 语义域 → 固定 16 色 SGR 码（req:cli-contract#cli-interaction-style 一色一义）。
//
// 断言写死字节：16 色码是常量，没有 profile 推导、没有背景自适应，同一份断言
// 在 Windows / Linux / CI 结论一致（design.md D2 换掉真彩的直接目的）。

const (
	seqBold   = "\x1b[1m"
	seqAccent = "\x1b[94m"
	seqOK     = "\x1b[32m"
	seqWarn   = "\x1b[33m"
	seqDanger = "\x1b[31m"
	seqMuted  = "\x1b[2;90m"
	seqReset  = "\x1b[m"
)

// TestSemanticColorMapping：五语义域各落到自己的 16 色码；muted 额外携带
// dim（≤90 是「墨的减淡」，不算新色相）；bold 只加字重不落色。
func TestSemanticColorMapping(t *testing.T) {
	e := NewEnvWith(nil, true, true)
	cases := []struct {
		name string
		got  string
		want string
	}{
		{"accent", e.Accent("x"), seqAccent + "x" + seqReset},
		{"ok", e.OkText("x"), seqOK + "x" + seqReset},
		{"warn", e.WarnText("x"), seqWarn + "x" + seqReset},
		{"danger", e.Danger("x"), seqDanger + "x" + seqReset},
		{"muted", e.Muted("x"), seqMuted + "x" + seqReset},
		{"bold", e.Bold("x"), seqBold + "x" + seqReset},
	}
	for _, c := range cases {
		if c.got != c.want {
			t.Errorf("%s = %q, want %q", c.name, c.got, c.want)
		}
	}
}

// TestSemanticColorsDistinct：五语义色的 SGR 互不相同——「一色一义，绝不复用」
// 的机器表达。同时钉住「不是真彩」：序列里不得出现 `38;2;`。
func TestSemanticColorsDistinct(t *testing.T) {
	e := NewEnvWith(nil, true, true)
	seqs := []string{e.Accent("|"), e.OkText("|"), e.WarnText("|"), e.Danger("|"), e.Muted("|")}
	seen := map[string]bool{}
	for _, s := range seqs {
		if seen[s] {
			t.Fatalf("语义色出现复用: %q", s)
		}
		if strings.Contains(s, "38;2;") || strings.Contains(s, "38;5;") {
			t.Fatalf("语义色应落固定 16 色，得到 %q", s)
		}
		seen[s] = true
	}
}

// TestZeroANSITokensArePlain：零 ANSI 档所有 token 返回原文。
func TestZeroANSITokensArePlain(t *testing.T) {
	plain := NewEnvWith(nil, false, true)
	for name, token := range map[string]func(string) string{
		"bold": plain.Bold, "accent": plain.Accent, "ok": plain.OkText,
		"warn": plain.WarnText, "danger": plain.Danger, "muted": plain.Muted,
	} {
		if got := token("abc"); got != "abc" {
			t.Errorf("%s 在零 ANSI 档应原样返回, got %q", name, got)
		}
	}
}

// TestPaintLeavesEmptyAlone：空串不产生「一对孤立转义序列」——否则拼接后
// 会出现 `\x1b[32m\x1b[m` 这种看得见的噪音。
func TestPaintLeavesEmptyAlone(t *testing.T) {
	e := NewEnvWith(nil, true, true)
	for name, token := range map[string]func(string) string{
		"bold": e.Bold, "accent": e.Accent, "ok": e.OkText,
		"warn": e.WarnText, "danger": e.Danger, "muted": e.Muted,
	} {
		if got := token(""); got != "" {
			t.Errorf("%s(\"\") = %q, 期望空串", name, got)
		}
	}
}

// TestFeedbackLines：反馈行统一语法的行形（零 ANSI 档看文本，
// styled 档看锚点符号携带语义色）。
func TestFeedbackLines(t *testing.T) {
	t.Run("零ANSI文本形", func(t *testing.T) {
		var buf strings.Builder
		e := NewEnvWith(&buf, false, false)
		e.OK("09-27-cli", "当前任务已设为")
		e.OK("", "校验通过")
		e.ERR("套接字路径超长")
		e.Warn("警告: 有未提交文件")
		want := "+ 当前任务已设为: 09-27-cli\n" +
			"+ 校验通过\n" +
			"x 错误: 套接字路径超长\n" +
			"警告: 有未提交文件\n"
		if got := buf.String(); got != want {
			t.Fatalf("got:\n%q\nwant:\n%q", got, want)
		}
	})
	t.Run("styled锚点", func(t *testing.T) {
		// 样式判定只看「TTY 或 CLICOLOR_FORCE」，与终端 profile 无关：
		// 不再需要钉 COLORTERM 才能断言序列（旧实现必须钉，否则 Linux 得
		// ANSI256、CI 得 ANSI16、Windows 得真彩）。
		t.Setenv("CLICOLOR_FORCE", "1")
		var buf strings.Builder
		e := NewEnvWith(&buf, true, true)
		e.OK("", "完成")
		if !strings.Contains(buf.String(), seqOK+"✓") {
			t.Errorf("成功行应绿✓开头: %q", buf.String())
		}
		buf.Reset()
		e.ERR("失败")
		if !strings.Contains(buf.String(), seqDanger+"✗ 错误: 失败") {
			t.Errorf("错误行应整行红且带「错误: 」前缀: %q", buf.String())
		}
	})
}
