package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"regexp"
	"strconv"
	"strings"

	"specrune/internal/channel"
	"specrune/internal/jscompat"
)

// =============================================================================
// 事件渲染
// =============================================================================

// printChannelEvent 渲染一条事件。
//
// 与上游一样是「一行摘要 + 段落细节」，而不是把 JSON 直接倒出来：channel 的
// 主要读者是正在协作的 Agent，而它要回答的问题是「谁说了什么、谁在等谁」。
// 唯一的例外是 `--raw`，那是给脚本用的。
//
// 与上游的差异：这里**不带 ANSI 颜色**。specrune 的其余命令都是纯文本，
// 只有 channel 上色会让「同一份日志在终端和文件里的样子不一样」。
func (a *App) printChannelEvent(ev channel.Event, raw bool) error {
	if raw {
		return printEventJSON(a.Stdout, ev)
	}
	ts := ""
	if s := ev.TS(); len(s) >= 19 {
		ts = s[11:19]
	}
	by := ev.By()
	tag := fmt.Sprintf("%-10s", "["+string(ev.Kind())+"]")

	switch ev.Kind() {
	case channel.KindCreate:
		task := ev.Str("task")
		suffix := ""
		if task != "" {
			suffix = "  task=" + task
		}
		a.printChannelLine(fmt.Sprintf("%s by=%s  cwd=%s%s", tag, by, ev.Str("cwd"), suffix), ts)
		if d := ev.Str("description"); d != "" {
			fmt.Fprintf(a.Stdout, "         description: %s\n", d)
		}
		a.printChannelContext(ev)

	case channel.KindSpawned:
		agent := ev.Str("agent")
		agentStr := ""
		if agent != "" {
			agentStr = "  agent=" + agent
		}
		a.printChannelLine(fmt.Sprintf("%s by=%s  worker=%s provider=%s%s pid=%s",
			tag, by, orQuestion(ev.Str("as")), orQuestion(ev.Str("provider")), agentStr,
			orQuestion(numberOrString(ev.Raw("pid")))), ts)
		if files := ev.List("files"); len(files) > 0 {
			fmt.Fprintf(a.Stdout, "         files: %s\n", strings.Join(files, ", "))
		}
		if manifests := ev.List("manifests"); len(manifests) > 0 {
			fmt.Fprintf(a.Stdout, "         manifests: %s\n", strings.Join(manifests, ", "))
		}

	case channel.KindKilled:
		a.printChannelLine(fmt.Sprintf("%s by=%s  reason=%s signal=%s",
			tag, by, orQuestion(ev.Str("reason")), orQuestion(ev.Str("signal"))), ts)

	case channel.KindMessage:
		toStr := ""
		if targets := ev.Targets(); len(targets) > 0 {
			toStr = "  to=" + strings.Join(targets, ",")
		}
		a.printChannelLine(fmt.Sprintf("%s by=%s%s", tag, by, toStr), ts)
		text := strings.ReplaceAll(ev.Str("text"), "\n", "\n         ")
		fmt.Fprintf(a.Stdout, "         %s\n", text)

	case channel.KindThread:
		a.printChannelLine(fmt.Sprintf("%s by=%s  %s %s",
			tag, by, orQuestion(ev.Str("action")), ev.Str("thread")), ts)
		if d := ev.Str("description"); d != "" {
			fmt.Fprintf(a.Stdout, "         description: %s\n", d)
		}
		a.printChannelContext(ev)
		if text := strings.ReplaceAll(ev.Str("text"), "\n", "\n         "); text != "" {
			fmt.Fprintf(a.Stdout, "         %s\n", text)
		}

	case channel.KindDone:
		dur := ""
		if n, ok := ev.Num("duration_ms"); ok {
			dur = "  duration=" + formatNumber(n) + "ms"
		}
		a.printChannelLine(fmt.Sprintf("%s by=%s%s", tag, by, dur), ts)

	case channel.KindError:
		a.printChannelLine(fmt.Sprintf("%s by=%s  %s", tag, by, ev.Str("message")), ts)

	case channel.KindProgress:
		a.printChannelLine(fmt.Sprintf("%s by=%s  %s",
			tag, by, summarizeProgress(ev.Raw("detail"))), ts)

	case channel.KindSupervisorWarning:
		rest := ""
		if n, ok := ev.Num("remaining_ms"); ok {
			rest += "  remaining=" + formatNumber(n) + "ms"
		}
		if n, ok := ev.Num("timeout_ms"); ok {
			rest += "  timeout=" + formatNumber(n) + "ms"
		}
		a.printChannelLine(fmt.Sprintf("%s by=%s  worker=%s reason=%s%s",
			tag, by, orQuestion(ev.Str("worker")), orQuestion(ev.Str("reason")), rest), ts)

	default:
		a.printChannelLine(fmt.Sprintf("%s by=%s", tag, by), ts)
	}
	return nil
}

// printChannelLine 打印一行并补上时间戳。
//
// 与上游的差异：时间戳紧跟在正文后面（两个空格），而不是推到终端右边缘。
// 上游那种排版要先问 `process.stdout.columns`，在管道里会退化成默认宽度，
// 于是**同一份日志重定向到文件后每一步都多出一串空格**。时间戳贴在正文后
// 面既保留了信息，也让输出与终端宽度无关。
func (a *App) printChannelLine(body, ts string) {
	if ts == "" {
		fmt.Fprintln(a.Stdout, body)
		return
	}
	fmt.Fprintf(a.Stdout, "%s  %s\n", body, ts)
}

func (a *App) printChannelContext(ev channel.Event) {
	entries := ev.Entries("context")
	if entries == nil {
		// `linkedContext` 是 context 的旧名。读它但从不写它——README 里承诺过
		// 旧日志仍可读，而「旧的能读、新的只写新名」是这条承诺的最小实现。
		entries = ev.Entries("linkedContext")
	}
	for _, entry := range entries {
		detail := entry.Path
		if entry.Type == "raw" {
			detail = summarizeOneLine(entry.Text)
		}
		fmt.Fprintf(a.Stdout, "         context:%s: %s\n", entry.Type, detail)
	}
}

// =============================================================================
// 渲染小工具
// =============================================================================

var whitespaceRunRe = regexp.MustCompile(`\s+`)

// summarizeOneLine 把一段多行文本压成一行，超过 100 字符就截断。
func summarizeOneLine(text string) string {
	oneLine := strings.TrimSpace(whitespaceRunRe.ReplaceAllString(text, " "))
	if len([]rune(oneLine)) > 100 {
		return string([]rune(oneLine)[:100]) + "..."
	}
	return oneLine
}

// summarizeProgress 把 progress 事件的 detail 压成一行 key=value。
//
// 只取固定几个键：progress 事件是适配器随手写的，把整个 detail 铺开会让
// 日志被一堆没人读的字段淹没。这几个是各家的适配器都会写的。
func summarizeProgress(raw any) string {
	detail, ok := raw.(map[string]any)
	if !ok {
		return ""
	}
	var parts []string
	for _, key := range []string{"kind", "tool", "tool_name", "server", "status", "cmd"} {
		v, ok := detail[key]
		if !ok {
			continue
		}
		s := jscompat.String(v)
		if len([]rune(s)) > 60 {
			s = string([]rune(s)[:60]) + "…"
		}
		parts = append(parts, key+"="+s)
	}
	if delta, ok := detail["text_delta"]; ok && delta != nil {
		s := jscompat.String(delta)
		if len([]rune(s)) > 40 {
			s = string([]rune(s)[:40]) + "…"
		}
		parts = append(parts, `delta="`+s+`"`)
	}
	return strings.Join(parts, " ")
}

// formatThreadBoard 渲染 forum 的帖子看板。
func formatThreadBoard(states []channel.ThreadState) []string {
	if len(states) == 0 {
		return []string{"(no threads)"}
	}
	out := make([]string, 0, len(states)+1)
	out = append(out, "THREAD  STATUS  TITLE")
	for _, state := range states {
		labels := ""
		if len(state.Labels) > 0 {
			labels = " labels=" + strings.Join(state.Labels, ",")
		}
		assignees := ""
		if len(state.Assignees) > 0 {
			assignees = " assignees=" + strings.Join(state.Assignees, ",")
		}
		out = append(out, fmt.Sprintf("%s [%s] %s%s%s",
			state.Thread, state.Status, derefStr(state.Title), labels, assignees))
	}
	return out
}

func orQuestion(s string) string {
	if s == "" {
		return "?"
	}
	return s
}

// numberOrString 把 JSON 里的数字或字符串原样渲染。
//
// pid 是唯一一个「两种类型都合法」的字段：适配器可能写数字也可能写字符串
// （取决于它是从哪拿到的），渲染时不该把其中一种变成空白。
func numberOrString(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	case float64:
		return formatNumber(t)
	default:
		return ""
	}
}

// formatNumber 按 JS 的写法渲染数字（整数不带小数点）。
func formatNumber(n float64) string {
	return strconv.FormatFloat(n, 'g', -1, 64)
}

// truncStr 截到 w 列，溢出的部分用一个省略号代替。
func truncStr(s string, w int) string {
	if w <= 0 {
		return s
	}
	r := []rune(s)
	if len(r) <= w {
		return s
	}
	return string(r[:w-1]) + "…"
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// jsTrimEnd 去掉尾部的 JS 空白集（含 U+00A0 / U+FEFF）。
//
// 不能直接用 strings.TrimRight(raw, " \t\n")：`--stdin` 读进来的文本常常
// 来自一个带 BOM 或不断行空格的编辑器，那些字符在 JS 的
// `String.prototype.trimEnd` 里算空白，在 Go 的默认 cutset 里不算。
func jsTrimEnd(s string) string { return jscompat.TrimEnd(s) }

// scanFileLines 返回一个文件里的非空行数，以及首行与末行。
func scanFileLines(path string) (int, string, string) {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0, "", ""
	}
	total := 0
	first, last := "", ""
	for _, line := range strings.Split(string(data), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		total++
		if total == 1 {
			first = line
		}
		last = line
	}
	return total, first, last
}

// threadStateJSON 以 JSON 打印一个帖子状态（`forum --raw`）。
func threadStateJSON(w io.Writer, state channel.ThreadState) error {
	line, err := json.Marshal(state)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(w, string(line))
	return err
}
