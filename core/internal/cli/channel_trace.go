package cli

// `channel __parse-trace <provider> <file>`：开发期调试命令，与上游
// `trellis channel __parse-trace` 对齐。
//
// 把一段录制的 worker stdout 轨迹喂给对应适配器，逐行打印解析出的
// channel 事件（JSON lines，每行附原始行号）。不面向最终用户：它的用途是
// 拿真实 CLI 的输出片段当 fixture，改动适配器解析器后重放比对，让
// 「解析器改动是否改变了事件语义」变成可 diff 的事实而不是靠猜。

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"os"
	"strings"
)

func (a *App) channelParseTrace(args []string) error {
	if len(args) < 2 {
		return usagef("用法: specrune channel __parse-trace <provider> <文件>（provider: %s）",
			strings.Join(listProviders(), ", "))
	}
	adapter, err := getAdapter(args[0])
	if err != nil {
		return err
	}
	f, err := os.Open(args[1])
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()

	// codex 轨迹只含入站行（server → 我们），录制的应答要靠预置的
	// pending 表才能对上号。预置 id=1/2/3（initialize / thread.start /
	// turn/start，与上游探针的录制约定一致），后续出站 id 从 4 起。
	ctx := adapter.CreateCtx()
	if c, ok := ctx.(*CodexCtx); ok {
		c.Pending[1] = "initialize"
		c.Pending[2] = "thread/start"
		c.Pending[3] = "turn/start"
		c.nextID = 4
	}

	// 单行上限给到 4MB：worker 的 assistant 消息整段走一行 stdout，
	// 默认 64KB 的 scanner 上限会把长轨迹截成半行，重放就失真了。
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	w := bufio.NewWriter(a.Stdout)
	defer func() { _ = w.Flush() }()

	lineNo := 0
	for sc.Scan() {
		lineNo++
		line := sc.Text()
		if strings.TrimSpace(line) == "" {
			continue
		}
		printParseResult(w, lineNo, adapter.ParseLine(line, ctx))
	}
	return sc.Err()
}

// printParseResult 打印一行的解析产物：事件在前，副作用（会话/线程 id 持久化、
// 要写回 worker stdin 的出站行、已应答的出站 RPC）跟在后面。
func printParseResult(w io.Writer, lineNo int, res ParseResult) {
	for _, ev := range res.Events {
		writeTraceJSON(w, lineNo, map[string]any{
			"kind":    string(ev.Kind),
			"payload": ev.Payload,
		})
	}
	if res.Side == nil {
		return
	}
	persist := map[string]any{}
	if res.Side.PersistSessionID != "" {
		persist["persistSessionID"] = res.Side.PersistSessionID
	}
	if res.Side.PersistThreadID != "" {
		persist["persistThreadID"] = res.Side.PersistThreadID
	}
	if len(persist) > 0 {
		writeTraceJSON(w, lineNo, map[string]any{"kind": "<side-effect>", "detail": persist})
	}
	for _, r := range res.Side.Reply {
		writeTraceJSON(w, lineNo, map[string]any{"kind": "<outbound>", "text": strings.TrimSpace(r)})
	}
	for _, rr := range res.Side.Resolved {
		writeTraceJSON(w, lineNo, map[string]any{
			"kind": "<rpc-resolved>", "id": rr.ID, "result": rr.Result, "error": rr.Error,
		})
	}
}

func writeTraceJSON(w io.Writer, lineNo int, fields map[string]any) {
	fields["line"] = lineNo
	// 关闭 HTML 转义：<outbound> 之类的 kind 字面量是给人看的，
	// 转义成 \u003c 会让 grep 和 diff 都变难。
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(fields); err != nil {
		return
	}
	_, _ = w.Write(buf.Bytes())
}
