package cli

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"time"

	"specrune/internal/channel"
)

// =============================================================================
// worker provider 适配器
// =============================================================================
//
// 每个 provider（claude、codex，将来可能还有别的）实现一份 WorkerAdapter，
// 描述：
//   - 怎么起 worker 进程（BuildArgs）
//   - 怎么建 per-worker 的可变上下文（CreateCtx）
//   - 起进程之后要不要握手（Handshake，只有 codex 需要）
//   - 什么时候可以接受用户输入（IsReady）
//   - 怎么把一行 stdout 翻译成 channel 事件（ParseLine）
//   - 怎么把一条 channel 消息编码成写进 stdin 的字节（EncodeUserMessage）
//
// supervisor 与 spawn 因此完全不知道 provider 是谁——加一个新 provider 就是
// 写一个新适配器再登记进 REGISTRY。

// AdapterEvent 是适配器从一行 stdout 里解析出的事件。
//
// 适配器**不**赋 seq / ts / by —— 那三个由 supervisor 在落盘前补上。适配器
// 只决定 kind 与 payload。
type AdapterEvent struct {
	Kind    channel.EventKind
	Payload map[string]any
}

// ResolvedRequest 是一次出站 RPC 的应答。
type ResolvedRequest struct {
	ID     float64
	Result any
	Error  any
}

// AdapterSideEffect 是适配器在解析这一行时请求的副作用，由 supervisor 在追加
// 事件之后执行。
type AdapterSideEffect struct {
	PersistSessionID string
	PersistThreadID  string
	// Reply 是要写回 worker stdin 的行，已经自带换行。
	Reply    []string
	Resolved []ResolvedRequest
}

// ParseResult 是一行 stdout 的解析结果。
type ParseResult struct {
	Events []AdapterEvent
	Side   *AdapterSideEffect
}

// SupervisorView 是适配器构建参数时能读到的东西。
type SupervisorView struct {
	Resume           string
	Model            string
	SystemPrompt     string
	SystemPromptFile string
	Cwd              string
	Sandbox          string
}

// AdapterHandshakeArgs 是握手的输入。
type AdapterHandshakeArgs struct {
	Stdin io.Writer
	Ctx   any
	View  SupervisorView
}

// WorkerAdapter 是一个 provider 适配器。
type WorkerAdapter interface {
	// Provider 是显示名兼可执行文件名。
	Provider() string
	BuildArgs(view SupervisorView) []string
	CreateCtx() any
	IsReady(ctx any) bool
	ParseLine(line string, ctx any) ParseResult
	EncodeUserMessage(text string, ctx any) string
	EncodeInterruptMessage(text string, ctx any) string
}

// AdapterHandshaker 是可选接口：需要在用户消息流动之前做握手的适配器实现它。
type AdapterHandshaker interface {
	Handshake(args AdapterHandshakeArgs) error
}

// =============================================================================
// 注册表
// =============================================================================

var providerRegistry = map[string]WorkerAdapter{
	"claude": &claudeAdapter{},
	"codex":  &codexAdapter{},
}

// listProviders 返回已登记的 provider 名（有序）。
func listProviders() []string {
	return []string{"claude", "codex"}
}

// isProvider 判断一个字符串是不是已登记的 provider。
func isProvider(v string) bool {
	_, ok := providerRegistry[v]
	return ok
}

// getAdapter 取适配器。
func getAdapter(provider string) (WorkerAdapter, error) {
	a, ok := providerRegistry[provider]
	if !ok {
		return nil, fmt.Errorf("Unknown provider '%s' (registered: %s)", provider, strings.Join(listProviders(), ", "))
	}
	return a, nil
}

// jsonLine 把一个值序列化成不带 HTML 转义的一行 JSON。
//
// `json.Marshal` 默认会把 `<` 变成 `\u003c`。上游 `JSON.stringify` 不做这件事，
// 而这里写出去的字节是要被 worker 原样 JSON.parse 的——转义虽然后来回得来，
// 但会让我们落进日志的 `raw_excerpt` 与上游对不上。
func jsonLine(v any) string {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return ""
	}
	return buf.String()
}

// adapterSummarize 把一个任意值压成短字符串，用于放进事件的 detail。
//
// 截断用的是字符数而不是字节数：这个值只用于人看（progress 一行、错误摘要），
// 按字节截会在 CJK 上切出半个字。
func adapterSummarize(v any, max int) string {
	if v == nil {
		return ""
	}
	var s string
	switch t := v.(type) {
	case string:
		s = t
	default:
		b, err := json.Marshal(v)
		if err != nil {
			s = fmt.Sprint(v)
		} else {
			s = string(b)
		}
	}
	if len([]rune(s)) > max {
		return string([]rune(s)[:max]) + "…"
	}
	return s
}

// =============================================================================
// claude
// =============================================================================

// INLINE_SYSTEM_PROMPT_MAX_CHARS 是「还能塞进命令行」的提示词长度上限。
//
// 内联能让 Claude Code v2.0.34 之前（还没有 `--append-system-prompt-file`）
// 的安装照旧工作；超过这个长度就必须走文件，因为 Windows 的 CreateProcess
// 把整条命令行卡在 32,767 字符（spawn 报 ENAMETOOLONG），Linux 的
// MAX_ARG_STRLEN 把单个参数卡在 128KiB。8,000 给固定参数与 Windows 的引号
// 转义留足了余量。
const INLINE_SYSTEM_PROMPT_MAX_CHARS = 8000

type claudeAdapter struct{}

func (a *claudeAdapter) Provider() string { return "claude" }

func (a *claudeAdapter) CreateCtx() any { return nil }

func (a *claudeAdapter) IsReady(any) bool { return true }

func (a *claudeAdapter) BuildArgs(view SupervisorView) []string {
	args := []string{
		"-p",
		"--input-format", "stream-json",
		"--output-format", "stream-json",
		"--permission-mode", "bypassPermissions",
		"--dangerously-skip-permissions",
		"--verbose",
	}
	if view.Resume != "" {
		args = append(args, "--resume", view.Resume)
	}
	if view.Model != "" {
		args = append(args, "--model", view.Model)
	}
	if view.SystemPromptFile != "" {
		args = append(args, "--append-system-prompt-file", view.SystemPromptFile)
	} else if strings.TrimSpace(view.SystemPrompt) != "" {
		args = append(args, "--append-system-prompt", view.SystemPrompt)
	}
	return args
}

// shouldUseSystemPromptFile 判断提示词是不是大到必须走文件。
func shouldUseSystemPromptFile(prompt string) bool {
	return strings.TrimSpace(prompt) != "" && len(prompt) > INLINE_SYSTEM_PROMPT_MAX_CHARS
}

var mcpToolRe = regexp.MustCompile(`^mcp__`)

func (a *claudeAdapter) ParseLine(line string, _ any) ParseResult {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" {
		return ParseResult{}
	}
	var msg map[string]any
	if err := json.Unmarshal([]byte(trimmed), &msg); err != nil {
		return ParseResult{Events: []AdapterEvent{{
			Kind: channel.KindError,
			Payload: map[string]any{
				"message":     "Failed to parse Claude stdout line",
				"raw_excerpt": truncateRunes(trimmed, 200),
			},
		}}}
	}
	switch asString2(msg["type"]) {
	case "system":
		return claudeHandleSystem(msg)
	case "assistant":
		return claudeHandleAssistant(msg)
	case "result":
		return claudeHandleResult(msg)
	default:
		// user / rate_limit_event / control_response / 未知类型：静默吞掉。
		return ParseResult{}
	}
}

func claudeHandleSystem(msg map[string]any) ParseResult {
	if asString2(msg["subtype"]) == "init" {
		if sid, ok := msg["session_id"].(string); ok && sid != "" {
			return ParseResult{Side: &AdapterSideEffect{PersistSessionID: sid}}
		}
	}
	return ParseResult{}
}

func claudeHandleAssistant(msg map[string]any) ParseResult {
	message, _ := msg["message"].(map[string]any)
	blocks, _ := message["content"].([]any)
	if blocks == nil {
		return ParseResult{}
	}
	var events []AdapterEvent
	for _, raw := range blocks {
		block, _ := raw.(map[string]any)
		if block == nil {
			continue
		}
		switch asString2(block["type"]) {
		case "text":
			if text := asString2(block["text"]); text != "" {
				events = append(events, AdapterEvent{
					Kind:    channel.KindMessage,
					Payload: map[string]any{"text": text},
				})
			}
		case "tool_use":
			name := asString2(block["name"])
			detail := map[string]any{
				"tool":          name,
				"input_summary": adapterSummarize(block["input"], 120),
			}
			if mcpToolRe.MatchString(name) {
				detail["kind"] = "mcp"
				parts := strings.Split(name, "__")
				if len(parts) >= 3 {
					detail["server"] = parts[1]
					detail["tool_name"] = strings.Join(parts[2:], "__")
				}
			}
			events = append(events, AdapterEvent{
				Kind:    channel.KindProgress,
				Payload: map[string]any{"detail": detail},
			})
		default:
			// thinking 与未知块：默认模式下不广播。
		}
	}
	return ParseResult{Events: events}
}

func claudeHandleResult(msg map[string]any) ParseResult {
	if truthy2(msg["is_error"]) {
		text := asString2(msg["result"])
		if text == "" {
			text = "Claude reported is_error"
		}
		return ParseResult{Events: []AdapterEvent{{
			Kind: channel.KindError,
			Payload: map[string]any{
				"message":     text,
				"duration_ms": msg["duration_ms"],
			},
		}}}
	}
	// 刻意**不**把 msg.result 塞进 done.text：Claude 已经把最终答案作为
	// assistant 的 text 块发过一次了，重复一遍会让消费方渲染两遍。
	return ParseResult{Events: []AdapterEvent{{
		Kind: channel.KindDone,
		Payload: map[string]any{
			"duration_ms":    msg["duration_ms"],
			"total_cost_usd": msg["total_cost_usd"],
			"num_turns":      msg["num_turns"],
		},
	}}}
}

func (a *claudeAdapter) EncodeUserMessage(text string, _ any) string {
	return jsonLine(map[string]any{
		"type": "user",
		"message": map[string]any{
			"role":    "user",
			"content": []any{map[string]any{"type": "text", "text": text}},
		},
	})
}

func (a *claudeAdapter) EncodeInterruptMessage(text string, _ any) string {
	requestID := fmt.Sprintf("trellis-int-%d-%s",
		time.Now().UnixMilli(), randomSuffix(6))
	control := jsonLine(map[string]any{
		"type":       "control_request",
		"request_id": requestID,
		"request":    map[string]any{"subtype": "interrupt"},
	})
	return control + strings.TrimRight(a.EncodeUserMessage(text, nil), "\n") + "\n"
}

// =============================================================================
// codex
// =============================================================================

// CodexSandboxMode 是 codex `thread/start` 的沙箱模式。
type CodexSandboxMode string

const (
	CodexSandboxReadOnly       CodexSandboxMode = "read-only"
	CodexSandboxWorkspaceWrite CodexSandboxMode = "workspace-write"
	CodexSandboxFullAccess     CodexSandboxMode = "danger-full-access"
)

var codexSandboxModes = []string{
	string(CodexSandboxReadOnly), string(CodexSandboxWorkspaceWrite), string(CodexSandboxFullAccess),
}

// parseCodexSandboxMode 校验 --sandbox。空串返回空（调用方回落到默认）。
func parseCodexSandboxMode(v string) (CodexSandboxMode, error) {
	if v == "" {
		return "", nil
	}
	for _, m := range codexSandboxModes {
		if v == m {
			return CodexSandboxMode(v), nil
		}
	}
	return "", fmt.Errorf("Invalid --sandbox '%s'. Must be one of: %s", v, strings.Join(codexSandboxModes, ", "))
}

// CodexCtx 是 codex 适配器的 per-worker 上下文。
type CodexCtx struct {
	// Pending 记录出站请求的 id → label，用来认出它们的应答。
	Pending map[float64]string
	// Items 是 codex item id → 元数据，用来给交错的 delta 分类。
	Items map[string]codexItemMeta
	// FinalMessageSeen 标记这一轮已经出过最终答案。
	FinalMessageSeen bool
	// PendingDone 标记 codex 先发了 turn/completed 再发最终 agentMessage。
	PendingDone bool
	// TerminalErrorSeen 防止 codex 把同一个失败报两遍。
	TerminalErrorSeen bool
	ThreadID          string
	nextID            float64
}

type codexItemMeta struct {
	Type  string
	Phase string
}

func createCodexCtx() *CodexCtx {
	return &CodexCtx{Pending: map[float64]string{}, Items: map[string]codexItemMeta{}, nextID: 1}
}

type codexAdapter struct{}

func (a *codexAdapter) Provider() string { return "codex" }

func (a *codexAdapter) CreateCtx() any { return createCodexCtx() }

func (a *codexAdapter) IsReady(ctx any) bool {
	c, _ := ctx.(*CodexCtx)
	return c != nil && c.ThreadID != ""
}

func (a *codexAdapter) BuildArgs(view SupervisorView) []string {
	args := []string{"app-server"}
	if view.Model != "" {
		args = append(args, "-c", fmt.Sprintf("model=%q", view.Model))
	}
	return args
}

func (a *codexAdapter) Handshake(args AdapterHandshakeArgs) error {
	ctx, _ := args.Ctx.(*CodexCtx)
	if ctx == nil {
		return fmt.Errorf("codex adapter: missing context")
	}
	// 1. initialize
	initLine := a.encodeRequest(ctx, "initialize", map[string]any{
		"clientInfo":   map[string]any{"name": "trellis-channel", "version": "0.1"},
		"capabilities": map[string]any{},
	}, "initialize")
	if _, err := io.WriteString(args.Stdin, initLine); err != nil {
		return err
	}
	// 2. 稍等，让 initialize 先落地
	time.Sleep(150 * time.Millisecond)
	tsLine := a.encodeRequest(ctx, "thread/start",
		buildCodexThreadStartParams(args.View.Cwd, args.View.SystemPrompt, args.View.Sandbox),
		"thread/start")
	if _, err := io.WriteString(args.Stdin, tsLine); err != nil {
		return err
	}
	// 3. 等 thread/start 的应答把 threadId 填回来
	deadline := time.Now().Add(30 * time.Second)
	for ctx.ThreadID == "" && time.Now().Before(deadline) {
		time.Sleep(50 * time.Millisecond)
	}
	if ctx.ThreadID == "" {
		return fmt.Errorf("Codex thread/start did not produce a threadId within 30s")
	}
	return nil
}

func (a *codexAdapter) encodeRequest(ctx *CodexCtx, method string, params any, label string) string {
	id := ctx.nextID
	ctx.nextID++
	ctx.Pending[id] = label
	return jsonLine(map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params})
}

// buildCodexThreadStartParams 构造 codex 的 thread/start 参数。
func buildCodexThreadStartParams(cwd, systemPrompt, sandbox string) map[string]any {
	if sandbox == "" {
		sandbox = string(CodexSandboxWorkspaceWrite)
	}
	params := map[string]any{
		"cwd": cwd,
		// MVP：激进的宽松默认值，免得 worker 卡在半轮上等审批。
		"approvalPolicy": "never",
		"sandbox":        sandbox,
		// 关掉 codex 原生的 multi-agent，这样被派发的 worker 不会再递归派发
		// 自己的子 agent（会与 channel 的协作层冲突并复现递归问题）。
		"config": map[string]any{
			"features": map[string]any{
				"multi_agent":    false,
				"multi_agent_v2": map[string]any{"enabled": false},
			},
		},
	}
	if strings.TrimSpace(systemPrompt) != "" {
		params["developerInstructions"] = systemPrompt
	}
	return params
}

// codexSkipMethods 是静默忽略的通知方法（噪声过滤）。
var codexSkipMethods = map[string]bool{
	"remoteControl/status/changed":         true,
	"mcpServer/startupStatus/updated":      true,
	"mcpServer/oauthLoginCompleted":        true,
	"account/rateLimits/updated":           true,
	"thread/tokenUsage/updated":            true,
	"thread/status/changed":                true,
	"thread/started":                       true,
	"turn/started":                         true,
	"serverRequest/resolved":               true,
	"itemGuardianApprovalReview/started":   true,
	"itemGuardianApprovalReview/completed": true,
}

func (a *codexAdapter) ParseLine(line string, ctxAny any) ParseResult {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" {
		return ParseResult{}
	}
	ctx, _ := ctxAny.(*CodexCtx)
	if ctx == nil {
		ctx = createCodexCtx()
	}
	var msg map[string]any
	if err := json.Unmarshal([]byte(trimmed), &msg); err != nil {
		return ParseResult{Events: []AdapterEvent{{
			Kind: channel.KindError,
			Payload: map[string]any{
				"message":     "Failed to parse Codex stdout line",
				"raw_excerpt": truncateRunes(trimmed, 200),
			},
		}}}
	}
	method, hasMethod := msg["method"].(string)
	id, hasID := msg["id"].(float64)

	switch {
	// (1) 服务端发起的请求：method 与 id 都有，必须应答
	case hasMethod && hasID:
		return codexHandleServerRequest(msg, id)
	// (2) 我们出站请求的应答：有 id 没 method
	case hasID:
		return codexHandleResponse(msg, id, ctx)
	// (3) 通知
	case hasMethod:
		return codexHandleNotification(msg, method, ctx)
	}
	return ParseResult{}
}

func codexHandleServerRequest(msg map[string]any, id float64) ParseResult {
	var events []AdapterEvent
	result := any(map[string]any{"action": "decline"})
	if asString2(msg["method"]) == "mcpServer/elicitation/request" {
		// MVP：自动放行 MCP 调用。权限边界在 `channel spawn` 那一次，
		// 不在每一次 MCP 调用上——能 spawn worker 的人已经信任这个 worker 了。
		result = map[string]any{"action": "accept", "content": map[string]any{}}
		params, _ := msg["params"].(map[string]any)
		meta, _ := params["_meta"].(map[string]any)
		events = append(events, AdapterEvent{
			Kind: channel.KindProgress,
			Payload: map[string]any{"detail": map[string]any{
				"kind":             "mcp_elicitation_auto_accept",
				"server":           params["serverName"],
				"tool_description": meta["tool_description"],
			}},
		})
	} else {
		events = append(events, AdapterEvent{
			Kind: channel.KindError,
			Payload: map[string]any{
				"message":    fmt.Sprintf("Unknown server-initiated request: %s", asString2(msg["method"])),
				"request_id": id,
			},
		})
	}
	return ParseResult{
		Events: events,
		Side: &AdapterSideEffect{
			Reply: []string{jsonLine(map[string]any{"jsonrpc": "2.0", "id": id, "result": result})},
		},
	}
}

func codexHandleResponse(msg map[string]any, id float64, ctx *CodexCtx) ParseResult {
	label := ctx.Pending[id]
	delete(ctx.Pending, id)

	side := &AdapterSideEffect{Resolved: []ResolvedRequest{{ID: id, Result: msg["result"], Error: msg["error"]}}}
	if errObj, ok := msg["error"].(map[string]any); ok && msg["error"] != nil {
		if label == "" {
			label = "<unknown>"
		}
		return ParseResult{
			Events: []AdapterEvent{{
				Kind: channel.KindError,
				Payload: map[string]any{
					"message": fmt.Sprintf("RPC error for %s (id=%s): %s", label, formatSeq(id), asString2(errObj["message"])),
					"code":    errObj["code"],
				},
			}},
			Side: side,
		}
	}
	if label == "thread/start" {
		if result, ok := msg["result"].(map[string]any); ok {
			if thread, ok := result["thread"].(map[string]any); ok {
				if tid := firstString(thread["id"], thread["sessionId"]); tid != "" {
					ctx.ThreadID = tid
					side.PersistThreadID = tid
					// codex 的 thread id 与 session id 在观测到的 trace 里是同一个
					// UUIDv7，两个槽位都写，让消费方不必知道这个细节。
					side.PersistSessionID = tid
				}
			}
		}
	}
	return ParseResult{Side: side}
}

func codexHandleNotification(msg map[string]any, method string, ctx *CodexCtx) ParseResult {
	if codexSkipMethods[method] {
		return ParseResult{}
	}
	params, _ := msg["params"].(map[string]any)

	switch method {
	case "item/started":
		return codexHandleItemStarted(params, ctx)
	case "item/completed":
		return codexHandleItemCompleted(params, ctx)
	case "item/agentMessage/delta":
		return codexHandleAgentMessageDelta(params, ctx)
	case "turn/completed":
		return codexHandleTurnCompleted(params, ctx)
	case "error":
		return codexHandleError(params, ctx)
	case "turn/aborted":
		return ParseResult{Events: []AdapterEvent{{
			Kind:    channel.KindError,
			Payload: map[string]any{"message": "turn aborted"},
		}}}
	case "warning":
		message, _ := params["message"].(string)
		if message == "" {
			message = "<no message>"
		}
		return ParseResult{Events: []AdapterEvent{{
			Kind:    channel.KindProgress,
			Payload: map[string]any{"detail": map[string]any{"kind": "warning", "message": message}},
		}}}
	case "mcp/toolCall/progress":
		return ParseResult{Events: []AdapterEvent{{
			Kind: channel.KindProgress,
			Payload: map[string]any{"detail": map[string]any{
				"kind":       "mcp_progress",
				"text_delta": asString2(params["message"]),
			}},
		}}}
	}
	return ParseResult{}
}

func codexHandleTurnCompleted(params map[string]any, ctx *CodexCtx) ParseResult {
	turn, _ := params["turn"].(map[string]any)
	if asString2(turn["status"]) == "failed" {
		ctx.PendingDone = false
		if ctx.TerminalErrorSeen {
			return ParseResult{}
		}
		ctx.TerminalErrorSeen = true
		return ParseResult{Events: []AdapterEvent{{
			Kind:    channel.KindError,
			Payload: map[string]any{"message": codexErrorMessage(turn["error"], "Codex turn failed")},
		}}}
	}
	if ctx.TerminalErrorSeen {
		return ParseResult{}
	}
	if ctx.FinalMessageSeen {
		ctx.PendingDone = false
		return ParseResult{Events: []AdapterEvent{{Kind: channel.KindDone, Payload: map[string]any{}}}}
	}
	// codex 可能在最终 agentMessage 之前就发 turn/completed；先记下来，
	// 等真正的答案到达时再补 done。
	ctx.PendingDone = true
	return ParseResult{}
}

func codexHandleError(params map[string]any, ctx *CodexCtx) ParseResult {
	message := codexErrorMessage(params["error"], "Codex app-server error")
	if truthy2(params["willRetry"]) {
		return ParseResult{Events: []AdapterEvent{{
			Kind:    channel.KindProgress,
			Payload: map[string]any{"detail": map[string]any{"kind": "warning", "message": message}},
		}}}
	}
	if ctx.TerminalErrorSeen {
		return ParseResult{}
	}
	ctx.TerminalErrorSeen = true
	ctx.PendingDone = false
	return ParseResult{Events: []AdapterEvent{{
		Kind:    channel.KindError,
		Payload: map[string]any{"message": message},
	}}}
}

func codexHandleItemStarted(params map[string]any, ctx *CodexCtx) ParseResult {
	item, ok := params["item"].(map[string]any)
	if !ok {
		return ParseResult{}
	}
	codexRememberItem(ctx, item)
	progress := func(detail map[string]any) ParseResult {
		return ParseResult{Events: []AdapterEvent{{
			Kind:    channel.KindProgress,
			Payload: map[string]any{"detail": detail},
		}}}
	}
	switch asString2(item["type"]) {
	case "commandExecution":
		return progress(map[string]any{
			"tool":   "shell",
			"cmd":    adapterSummarize(item["command"], 120),
			"status": item["status"],
		})
	case "mcpToolCall":
		return progress(map[string]any{
			"kind":         "mcp",
			"server":       item["server"],
			"tool_name":    item["tool"],
			"args_summary": adapterSummarize(item["arguments"], 120),
		})
	case "dynamicToolCall":
		return progress(map[string]any{
			"kind":         "dynamic_tool",
			"namespace":    item["namespace"],
			"tool_name":    item["tool"],
			"args_summary": adapterSummarize(item["arguments"], 120),
		})
	case "webSearch":
		action, _ := item["action"].(map[string]any)
		return progress(map[string]any{"kind": "web_search", "query": action["query"]})
	case "fileChange":
		return progress(map[string]any{"kind": "file_change", "status": item["status"]})
	case "imageView":
		return progress(map[string]any{"kind": "image_view", "path": item["path"]})
	case "collabAgentToolCall":
		return ParseResult{Events: []AdapterEvent{{
			Kind: channel.KindError,
			Payload: map[string]any{
				"message":             "Worker tried to spawn codex sub-agent (collabAgentToolCall) — channel blocks this",
				"recommendation":      "thread/start must set features.multi_agent=false to prevent recursion",
				"receiver_thread_ids": item["receiverThreadIds"],
			},
		}}}
	}
	// agentMessage / userMessage / reasoning / plan / hookPrompt /
	// contextCompaction / enteredReviewMode / exitedReviewMode / 未知类型
	return ParseResult{}
}

func codexHandleItemCompleted(params map[string]any, ctx *CodexCtx) ParseResult {
	item, ok := params["item"].(map[string]any)
	if !ok {
		return ParseResult{}
	}
	codexRememberItem(ctx, item)
	switch asString2(item["type"]) {
	case "agentMessage":
		text := asString2(item["text"])
		if text == "" {
			return ParseResult{}
		}
		// codex 把 `commentary` 阶段的 agentMessage 当作轮中的旁白／思考，
		// 真正的答案是 `final_answer`（或没有 phase 的 agentMessage）。把
		// commentary 映射成 progress，日志里的 `kind:message` 才能保持
		// 「一轮一个答案」，`--no-progress` / `wait --kind message` 才有意义。
		if asString2(item["phase"]) == "commentary" {
			return ParseResult{Events: []AdapterEvent{{
				Kind: channel.KindProgress,
				Payload: map[string]any{"detail": map[string]any{
					"kind":       "commentary",
					"text_delta": adapterSummarize(text, 4000),
				}},
			}}}
		}
		ctx.FinalMessageSeen = true
		events := []AdapterEvent{{Kind: channel.KindMessage, Payload: map[string]any{"text": text}}}
		if ctx.PendingDone {
			ctx.PendingDone = false
			events = append(events, AdapterEvent{Kind: channel.KindDone, Payload: map[string]any{}})
		}
		return ParseResult{Events: events}
	case "commandExecution":
		if code, ok := item["exitCode"].(float64); ok && code != 0 {
			return ParseResult{Events: []AdapterEvent{{
				Kind: channel.KindProgress,
				Payload: map[string]any{"detail": map[string]any{
					"tool":        "shell",
					"status":      "failed",
					"exit_code":   code,
					"duration_ms": item["durationMs"],
				}},
			}}}
		}
	case "mcpToolCall":
		if item["error"] != nil {
			return ParseResult{Events: []AdapterEvent{{
				Kind: channel.KindProgress,
				Payload: map[string]any{"detail": map[string]any{
					"kind":        "mcp",
					"status":      "failed",
					"server":      item["server"],
					"tool_name":   item["tool"],
					"error":       adapterSummarize(item["error"], 120),
					"duration_ms": item["durationMs"],
				}},
			}}}
		}
	}
	return ParseResult{}
}

func codexHandleAgentMessageDelta(params map[string]any, ctx *CodexCtx) ParseResult {
	delta := firstString(params["delta"], params["text"])
	if delta == "" {
		return ParseResult{}
	}
	itemID, _ := params["itemId"].(string)
	item, _ := params["item"].(map[string]any)
	if item != nil {
		codexRememberItem(ctx, item)
	}
	var meta *codexItemMeta
	if itemID != "" {
		if m, ok := ctx.Items[itemID]; ok {
			meta = &m
		}
	} else if item != nil {
		m := codexItemMetaOf(item)
		meta = &m
	}
	detail := map[string]any{"kind": classifyAgentMessageDelta(meta), "text_delta": delta}
	if itemID != "" {
		detail["stream_id"] = itemID
	}
	if meta != nil && meta.Phase != "" {
		detail["phase"] = meta.Phase
	}
	return ParseResult{Events: []AdapterEvent{{
		Kind:    channel.KindProgress,
		Payload: map[string]any{"detail": detail},
	}}}
}

func classifyAgentMessageDelta(meta *codexItemMeta) string {
	if meta == nil {
		return "output"
	}
	if meta.Type == "reasoning" {
		return "reasoning"
	}
	if meta.Phase == "commentary" {
		return "commentary"
	}
	return "output"
}

func codexRememberItem(ctx *CodexCtx, item map[string]any) {
	id, ok := item["id"].(string)
	if !ok {
		return
	}
	ctx.Items[id] = codexItemMetaOf(item)
}

func codexItemMetaOf(item map[string]any) codexItemMeta {
	return codexItemMeta{Type: asString2(item["type"]), Phase: asString2(item["phase"])}
}

func codexErrorMessage(err any, fallback string) string {
	if s, ok := err.(string); ok && strings.TrimSpace(s) != "" {
		return s
	}
	if m, ok := err.(map[string]any); ok {
		if s := asString2(m["message"]); strings.TrimSpace(s) != "" {
			return s
		}
	}
	return fallback
}

func (a *codexAdapter) EncodeUserMessage(text string, ctxAny any) string {
	ctx, _ := ctxAny.(*CodexCtx)
	if ctx == nil || ctx.ThreadID == "" {
		// 上游这里直接抛错。supervisor 的收件箱 watcher 会在写之前用
		// IsReady 拦住，走到这里说明是调用顺序错了。
		return ""
	}
	ctx.FinalMessageSeen = false
	ctx.PendingDone = false
	ctx.TerminalErrorSeen = false
	return a.encodeRequest(ctx, "turn/start", map[string]any{
		"threadId": ctx.ThreadID,
		"input":    []any{map[string]any{"type": "text", "text": text}},
	}, "turn/start")
}

func (a *codexAdapter) EncodeInterruptMessage(text string, ctx any) string {
	return a.EncodeUserMessage(
		"[GRID INTERRUPT - drop current work and follow this new instruction]\n"+text, ctx)
}

// =============================================================================
// 小工具
// =============================================================================

func asString2(v any) string {
	s, _ := v.(string)
	return s
}

func truthy2(v any) bool {
	b, ok := v.(bool)
	return ok && b
}

func firstString(values ...any) string {
	for _, v := range values {
		if s, ok := v.(string); ok && s != "" {
			return s
		}
	}
	return ""
}

// truncateRunes 按字符截到 max，用于 raw_excerpt 之类的展示字段。
func truncateRunes(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max])
}

// randomSuffix 生成一段 base36 随机后缀，用于 interrupt 的 request_id。
//
// 它不参与任何安全决策——只是让同一毫秒内的两次打断拿到不同的 id，便于在
// 日志里区分。
func randomSuffix(n int) string {
	const alphabet = "0123456789abcdefghijklmnopqrstuvwxyz"
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		// 退化为时间派生，保证不阻塞。
		seed := time.Now().UnixNano()
		for i := range b {
			b[i] = byte(seed >> (uint(i) * 8))
		}
	}
	for i := range b {
		b[i] = alphabet[int(b[i])%len(alphabet)]
	}
	return string(b)
}

func formatSeq(v float64) string {
	return strconv.FormatFloat(v, 'g', -1, 64)
}
