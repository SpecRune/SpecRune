package mem

// =============================================================================
// 抽取前后逐字节对照（R4 的证据）
// =============================================================================
//
// 本文件把 7 个平台适配器的输出渲染成一份**确定性**文本，并与 testdata/parity/
// 下的基线文件逐字节比对。
//
// 基线是**抽取之前**用本文件生成的（见 TestParityDump 的 -update 分支），所以
// 「重构后测试仍然通过」就等于「重构没有改变任何一个字节」——这是 R4 要的
// 证据形态。AC 明写不能只靠「测试没红」：本仓这些分支在抽取前几乎无断言，
// 漏改一个 `keepEmpty` 之类的东西，重构照样全绿。
//
// 渲染刻意用 %q 引用文本：ZCode 的无条件收录会在 join 后多出空行
// （a\n\n\n\nb 与 a\n\nb），不转义就看不出来。

import (
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var updateParity = flag.Bool("update-parity", false,
	"用当前输出重写 testdata/parity 下的基线（仅在确认输出**应当**变化时用）")

// parityCwd 是全部 parity fixture 共用的项目目录（刻意用 Unix 形路径）。
const parityCwd = "/tmp/mem-parity-project"

// -----------------------------------------------------------------------------
// 渲染
// -----------------------------------------------------------------------------

// renderParity 把一次 Collect 的结果渲染成确定性文本。
//
// 只渲染**抽取**输出（轮次 + 事件 + 告警码）：列表里 updated 一列对 Claude /
// Codex 恒等于文件 mtime，不是确定值，放进基线只会制造假红。
func renderParity(turns []Turn, events []TaskEvent, warnings []Warning) string {
	var b strings.Builder
	for i, t := range turns {
		b.WriteString("turn[")
		b.WriteString(itoa(i))
		b.WriteString("] role=")
		b.WriteString(string(t.Role))
		b.WriteString(" marker=")
		b.WriteString(map[bool]string{true: "true", false: "false"}[t.Marker])
		b.WriteString(" text=")
		b.WriteString(quote(t.Text))
		b.WriteString("\n")
	}
	for i, e := range events {
		b.WriteString("event[")
		b.WriteString(itoa(i))
		b.WriteString("] action=")
		b.WriteString(e.Action)
		b.WriteString(" ts=")
		b.WriteString(quote(e.Timestamp))
		b.WriteString(" idx=")
		b.WriteString(itoa(e.TurnIndex))
		b.WriteString(" slug=")
		b.WriteString(quote(e.Slug))
		b.WriteString(" dir=")
		b.WriteString(quote(e.TaskDir))
		b.WriteString("\n")
	}
	for _, w := range warnings {
		b.WriteString("warn code=")
		b.WriteString(w.Code)
		b.WriteString(" msg=")
		b.WriteString(quote(w.Message))
		b.WriteString("\n")
	}
	return b.String()
}

// quote 把文本渲染成带转义的 Go 字面量：换行显示为 \n，空行一眼可见。
func quote(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}

// -----------------------------------------------------------------------------
// 基线比对
// -----------------------------------------------------------------------------

func TestParityDump(t *testing.T) {
	cases := []struct {
		name string
		kind SourceKind
		seed func(t *testing.T)
	}{
		{"claude", SourceClaude, func(t *testing.T) { seedParityClaude(t, "parity-claude") }},
		{"codex", SourceCodex, func(t *testing.T) { seedParityCodex(t, "parity-codex") }},
		{"devin", SourceDevin, func(t *testing.T) { seedParityDevin(t, "parity-devin") }},
		{"grok", SourceGrok, func(t *testing.T) { seedParityGrok(t, "parity-grok") }},
		{"opencode", SourceOpencode, func(t *testing.T) { seedParityOpencode(t, "parity-opencode") }},
		{"pi", SourcePi, func(t *testing.T) { seedParityPi(t, "parity-pi") }},
		{"zcode", SourceZcode, func(t *testing.T) { seedParityZcode(t, "parity-zcode") }},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			isolateHome(t)
			c.seed(t)

			got := collectParity(t, c.kind)

			path := filepath.Join("testdata", "parity", c.name+".golden")
			if *updateParity {
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
					t.Fatal(err)
				}
				t.Logf("已重写基线 %s（%d 字节）", path, len(got))
				return
			}

			wantBytes, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("读基线 %s 失败: %v（用 -update-parity 生成）", path, err)
			}
			if got != string(wantBytes) {
				t.Fatalf("输出与抽取前的基线不一致\n--- want ---\n%s--- got ---\n%s", wantBytes, got)
			}
		})
	}
}

// collectParity 通过 Platforms 表跑一次真实的 Collect，并把告警收集起来。
func collectParity(t *testing.T, kind SourceKind) string {
	t.Helper()
	adapter, ok := platformOf(kind)
	if !ok {
		t.Fatalf("没有 %s 适配器", kind)
	}
	f := Filter{Platform: string(kind), Cwd: parityCwd}.Resolve()

	var w Warnings
	sessions := adapter.List(f, &w)
	if len(sessions) != 1 {
		t.Fatalf("%s 列出了 %d 条会话，want 1（fixture 没被找到？）", kind, len(sessions))
	}
	s := sessions[0]

	var out TurnsAndEvents
	if kind == SourceOpencode {
		// OpenCode 的 Collect 走 SQLite 预热路径，与 Extract 同一份 store。
		adapter.Prepare(s.FilePath, &w)
		defer adapter.Release()
	}
	out = adapter.Collect(s, &w)
	return renderParity(out.Turns, out.Events, w.items)
}
