package ui

import (
	"strings"
	"testing"
)

// 语义域 → ANSI 映射（req:cli-contract#cli-interaction-style 一色一义）。序列取自 lipgloss v2 的实际编码
// （SGR 复位为 ESC[m），刻意写成精确断言：色值对被改动时测试先红，
// 评审时对照 design.md §1 的色板表逐域核对。

const (
	seqAccentDark = "\x1b[38;2;107;161;255m" // #6ba1ff
	seqOkDark     = "\x1b[38;2;86;197;150m"  // #56c596
	seqWarnDark   = "\x1b[38;2;224;179;65m"  // #e0b341
	seqDangerDark = "\x1b[38;2;239;122;109m" // #ef7a6d
	seqMutedDark  = "\x1b[2;38;2;139;147;158m"
	seqAccentLite = "\x1b[38;2;43;95;158m" // #2b5f9e
	seqOkLite     = "\x1b[38;2;39;105;58m" // #27693a
)

// TestSemanticColorMapping：五语义域在深浅两套背景下各自落到自己的
// 色值对；muted 额外携带 dim；bold 只加字重不落色。
func TestSemanticColorMapping(t *testing.T) {
	dark := NewEnvWith(nil, true, true, true)
	if got := dark.Accent("x"); got != seqAccentDark+"x\x1b[m" {
		t.Errorf("accent(dark) = %q, want %q", got, seqAccentDark+"x\x1b[m")
	}
	if got := dark.OkText("x"); got != seqOkDark+"x\x1b[m" {
		t.Errorf("ok(dark) = %q, want %q", got, seqOkDark+"x\x1b[m")
	}
	if got := dark.WarnText("x"); got != seqWarnDark+"x\x1b[m" {
		t.Errorf("warn(dark) = %q, want %q", got, seqWarnDark+"x\x1b[m")
	}
	if got := dark.Danger("x"); got != seqDangerDark+"x\x1b[m" {
		t.Errorf("danger(dark) = %q, want %q", got, seqDangerDark+"x\x1b[m")
	}
	if got := dark.Muted("x"); got != seqMutedDark+"x\x1b[m" {
		t.Errorf("muted(dark) = %q, want %q（应含 dim）", got, seqMutedDark+"x\x1b[m")
	}
	if got := dark.Bold("x"); got != "\x1b[1mx\x1b[m" {
		t.Errorf("bold = %q, want 纯字重", got)
	}

	light := NewEnvWith(nil, true, true, false)
	if got := light.Accent("x"); got != seqAccentLite+"x\x1b[m" {
		t.Errorf("accent(light) = %q, want %q", got, seqAccentLite+"x\x1b[m")
	}
	if got := light.OkText("x"); got != seqOkLite+"x\x1b[m" {
		t.Errorf("ok(light) = %q, want %q", got, seqOkLite+"x\x1b[m")
	}
}

// TestSemanticColorsDistinct：同一终端档位下五语义色的 SGR 互不相同——
// 「一色一义，绝不复用」的机器表达。
func TestSemanticColorsDistinct(t *testing.T) {
	dark := NewEnvWith(nil, true, true, true)
	seqs := []string{dark.Accent("|"), dark.OkText("|"), dark.WarnText("|"), dark.Danger("|"), dark.Muted("|")}
	seen := map[string]bool{}
	for _, s := range seqs {
		if seen[s] {
			t.Fatalf("语义色出现复用: %q", s)
		}
		seen[s] = true
	}
}

// TestZeroANSITokensArePlain：零 ANSI 档所有 token 返回原文。
func TestZeroANSITokensArePlain(t *testing.T) {
	plain := NewEnvWith(nil, false, true, true)
	for name, token := range map[string]func(string) string{
		"bold": plain.Bold, "accent": plain.Accent, "ok": plain.OkText,
		"warn": plain.WarnText, "danger": plain.Danger, "muted": plain.Muted,
	} {
		if got := token("abc"); got != "abc" {
			t.Errorf("%s 在零 ANSI 档应原样返回, got %q", name, got)
		}
	}
}

// TestFeedbackLines：反馈行统一语法的行形（零 ANSI 档看文本，
// styled 档看锚点符号携带语义色）。
func TestFeedbackLines(t *testing.T) {
	t.Run("零ANSI文本形", func(t *testing.T) {
		var buf strings.Builder
		e := NewEnvWith(&buf, false, false, true)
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
		// styled 档出口经 lipgloss 落地时会按真实 writer 再探测一次；
		// 测试 buffer 非 TTY，用 CLICOLOR_FORCE=1 让库保留序列——这同时
		// 验证了「显式穿透管道」链路上序列不被误剥。
		t.Setenv("CLICOLOR_FORCE", "1")
		// 断言写死 TrueColor 序列，而 profile 由 lipgloss 读进程环境推导：
		// 无 COLORTERM 时 Windows 走 WT_SESSION 得真彩、Linux 得 ANSI256、
		// CI(无 TERM) 得 ANSI16，同一份测试在三处结论不一（2026-09-28 CI 实测
		// \x1b[91m 红）。显式钉死 COLORTERM 才让断言与运行机器无关。
		// 不能改用 NO_COLOR：colorprofile 的 NO_COLOR 判定带 isatty 前置条件，
		// 非 TTY 出口根本不认它——加了是空操作，真生效了反而剥掉序列让断言红。
		t.Setenv("COLORTERM", "truecolor")
		var buf strings.Builder
		e := NewEnvWith(&buf, true, true, true)
		e.OK("", "完成")
		if !strings.Contains(buf.String(), seqOkDark+"✓") {
			t.Errorf("成功行应绿✓开头: %q", buf.String())
		}
		buf.Reset()
		e.ERR("失败")
		if !strings.Contains(buf.String(), seqDangerDark+"✗ 错误: 失败") {
			t.Errorf("错误行应整行红且带「错误: 」前缀: %q", buf.String())
		}
	})
}
