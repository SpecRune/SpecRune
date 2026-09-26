package mem

// =============================================================================
// Codex 适配器
// =============================================================================
//
// 布局：`~/.codex/sessions/**/rollout-<ts>-<id>.jsonl`。元数据取第一个事件的
// `payload`；文件名里的时间戳是 `created` 的兜底。
//
// 压缩：顶层 `compacted` 事件标记 Codex 在哪里切了自己的上下文。它的
// `payload.replacement_history` **不是摘要**——对 1865 份本地 rollout 的实测
// 显示它是对话的逐字保留切片（268k 条 message/user，3 条 message/assistant）。
// 在续接的会话里，它是更早那段对话唯一的存在形式。所以：标出边界、保留已收集
// 的轮次、把 `replacement_history` 用「按出现次数去重」并进来——池子里已有的
// 不重复加，只有 Codex 留住的那部分被找回。
//
// 多智能体：`response_item` / `agent_message` 事件带
// `Message Type: NEW_TASK | MESSAGE | FINAL_ANSWER` 信封。只有 `FINAL_ANSWER`
// 有明文负载；`NEW_TASK` / `MESSAGE` 是 `encrypted_content`，读不回来——这一点
// 会以告警如实报告，而不是含糊过去。

import (
	"encoding/json"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// parseDialogueRole 只认这两个角色。
func parseDialogueRole(v any) (Role, bool) {
	s, ok := v.(string)
	if !ok {
		return "", false
	}
	switch s {
	case "user":
		return RoleUser, true
	case "assistant":
		return RoleAssistant, true
	}
	return "", false
}

// CommandFromCodexArguments 从 Codex `function_call` 事件的 `arguments` 里
// 恢复出 shell 命令字符串。
//
// Codex 各版本对它的编码方式不一致，都要认：
//   - 一段裸的 shell 字符串
//   - 一个 JSON 字符串，内含 `cmd` / `command`（字符串）或 `argv`（字符串数组，
//     用空格连接）
//   - 一个原始对象，形状同上
//
// 恢复不出来时返回 ok=false。Grok 也用同一套编码，所以这个函数是导出的。
func CommandFromCodexArguments(argsRaw any) (string, bool) {
	fromObject := func(o map[string]any) (string, bool) {
		if s, ok := o["cmd"].(string); ok {
			return s, true
		}
		if s, ok := o["command"].(string); ok {
			return s, true
		}
		if argv, ok := o["argv"].([]any); ok {
			var parts []string
			for _, a := range argv {
				if s, ok := a.(string); ok {
					parts = append(parts, s)
				}
			}
			if len(parts) > 0 {
				return strings.Join(parts, " "), true
			}
		}
		return "", false
	}

	if s, ok := argsRaw.(string); ok {
		var parsed any
		if err := json.Unmarshal([]byte(s), &parsed); err != nil {
			// 不是 JSON：有些 Codex 版本直接把 shell 字符串内联在这里。
			return s, true
		}
		if o, ok := parsed.(map[string]any); ok {
			return fromObject(o)
		}
		return "", false
	}

	if o, ok := argsRaw.(map[string]any); ok {
		return fromObject(o)
	}
	return "", false
}

// codexRolloutNameRe 匹配 `rollout-2026-09-24T01-02-03-<id>`。
var codexRolloutNameRe = regexp.MustCompile(`^rollout-(\d{4}-\d{2}-\d{2}T\d{2}-\d{2}-\d{2})-(.+)$`)

var codexNameTimeRe = regexp.MustCompile(`T(\d{2})-(\d{2})-(\d{2})`)

// codexTimeFromName 从文件名里的时间戳恢复 ISO 字符串。
//
// 文件名用 `-` 分隔时分秒，替换回 `:` 再按 **UTC** 解析（末尾补 `Z`）。解析
// 不出来时返回空串：上游在这里会抛 RangeError 把整条命令带崩，而一个畸形
// 文件名不该有这种权力。
func codexTimeFromName(raw string) string {
	normalized := codexNameTimeRe.ReplaceAllString(raw, "T$1:$2:$3")
	t, err := time.Parse("2006-01-02T15:04:05Z07:00", normalized+"Z")
	if err != nil {
		return ""
	}
	return isoFromTime(t)
}

// CodexListSessions 列出 Codex 会话。
func CodexListSessions(f Filter) []Session {
	root := codexSessionsDir()
	if !dirExists(root) {
		return nil
	}

	var out []Session
	for _, file := range walkDir(root) {
		if !strings.HasSuffix(file, ".jsonl") {
			continue
		}
		base := strings.TrimSuffix(filepath.Base(file), ".jsonl")
		var nameMatch []string
		if m := codexRolloutNameRe.FindStringSubmatch(base); m != nil {
			nameMatch = m
		}
		tsFromName := ""
		if nameMatch != nil {
			tsFromName = codexTimeFromName(nameMatch[1])
		}

		first, hasFirst := ReadJSONLFirst(file)
		var meta map[string]any
		if hasFirst {
			meta = obj(first["payload"])
		}

		// id 的取法照抄上游的三级兜底 `meta?.id ?? m?.[2] ?? base`。
		// 注意 `??` 只在 null/undefined 时下沉：`id` 存在但为空串时**不会**
		// 往下走。所以这里要区分「没取到」与「取到空串」。
		id := ""
		idTaken := false
		if meta != nil {
			if s, ok := meta["id"].(string); ok {
				id = s
				idTaken = true
			}
		}
		if !idTaken {
			if nameMatch != nil {
				id = nameMatch[2]
			} else {
				id = base
			}
		}
		cwd := ""
		if meta != nil {
			cwd = str(meta["cwd"])
		}

		created := ""
		if hasFirst {
			created = str(first["timestamp"])
		}
		if created == "" {
			created = tsFromName
		}

		if f.Cwd != "" && !sameProject(cwd, f.Cwd) {
			continue
		}
		updated := fileModTimeISO(file)
		if updated == "" {
			continue
		}
		if !inRangeOverlap(created, updated, f) {
			continue
		}

		out = append(out, Session{
			Platform: SourceCodex,
			ID:       id,
			Cwd:      cwd,
			Created:  created,
			Updated:  updated,
			FilePath: file,
		})
	}
	return out
}

// buildTurnFromMessage 把一条 Codex message 的 content 拼成一轮。
//
// 只取 `input_text` / `output_text` 两类分片：其它类型（reasoning、加密负载、
// 工具输出）不是对话。`totalRaw` 累加的是**原始**长度，用于引导轮次判定。
func buildTurnFromMessage(role Role, parts []any) (Turn, bool) {
	var collected []string
	totalRaw := 0
	for _, p := range parts {
		part := obj(p)
		if part == nil {
			continue
		}
		txt, ok := part["text"].(string)
		if !ok {
			continue
		}
		switch str(part["type"]) {
		case "input_text", "output_text":
		default:
			continue
		}
		totalRaw += utf16Length(txt)
		if cleaned := stripInjectionTags(txt); cleaned != "" {
			collected = append(collected, cleaned)
		}
	}
	if len(collected) == 0 {
		return Turn{}, false
	}
	merged := strings.Join(collected, "\n\n")
	if isBootstrapTurn(merged, totalRaw) {
		return Turn{}, false
	}
	return Turn{Role: role, Text: merged}, true
}

// codexTurnPool 是带「按出现次数去重」的轮次池。
//
// 用一个文本集合去重是错的：`ok` / `继续` 在一次真实会话里会发几十遍，每一次
// 都是独立的一轮。按出现次数计数才能做到：`replacement_history` 里对池中已有
// 轮次的复制品按次数各跳过一次，而真正的重复发言得以保留。
type codexTurnPool struct {
	turns  []Turn
	counts map[string]int
}

func newCodexTurnPool() *codexTurnPool {
	return &codexTurnPool{counts: map[string]int{}}
}

func (p *codexTurnPool) push(turn Turn) {
	p.turns = append(p.turns, turn)
	p.bump(turn)
}

func (p *codexTurnPool) len() int { return len(p.turns) }

func (p *codexTurnPool) toArray() []Turn { return p.turns }

func (p *codexTurnPool) bump(turn Turn) {
	if turn.Marker {
		return
	}
	k := TurnKey(turn)
	p.counts[k]++
}

// absorbRetainedHistory 并入 Codex 跨压缩保留下来的对话。
//
// 池里已有的丢弃；其余插到已收集轮次**之前**，因为保留历史在时间上是这个文件
// 所展示内容的更早前缀。返回找回的轮次，供调用方平移事件下标。
//
// 第二次及以后的压缩时，「插到最前」也会把找回的轮次排到更早那个边界标记之前，
// 这只是对它们真实位置的一个近似。对本地 365 份含两次以上压缩的 rollout 实测：
// 这么晚才被找回的共 32 项，且全部是被重新注入的 AGENTS.md / 插件前言而非对话。
// 若将来情况变了，需要回到这里重新审视。
func (p *codexTurnPool) absorbRetainedHistory(items []any) []Turn {
	consumed := map[string]int{}
	var recovered []Turn
	for _, it := range items {
		item := obj(it)
		if item == nil || str(item["type"]) != "message" {
			continue
		}
		role, ok := parseDialogueRole(item["role"])
		if !ok {
			continue
		}
		turn, ok := buildTurnFromMessage(role, arr(item["content"]))
		if !ok {
			continue
		}
		k := TurnKey(turn)
		alreadyInPool := p.counts[k]
		used := consumed[k]
		if used < alreadyInPool {
			consumed[k] = used + 1
			continue
		}
		recovered = append(recovered, turn)
		consumed[k] = used + 1
	}
	if len(recovered) > 0 {
		merged := make([]Turn, 0, len(recovered)+len(p.turns))
		merged = append(merged, recovered...)
		merged = append(merged, p.turns...)
		p.turns = merged
		for _, turn := range recovered {
			p.bump(turn)
		}
	}
	return recovered
}

// agentEnvelopeKindRe 是智能体信封的头行，例如 `Message Type: FINAL_ANSWER`。
var agentEnvelopeKindRe = regexp.MustCompile(`^Message Type:\s*(\S+)`)

type codexAgentEnvelope struct {
	Kind string
	// Body 是明文负载；Codex 加密过时为空。
	Body      string
	Encrypted bool
}

// parseCodexAgentEnvelope 解析 `response_item` / `agent_message` 的信封。
//
// `input_text` 分片永远是头部（`Message Type` / `Task name` / `Sender` /
// `Payload:`）；明文负载跟在 `Payload:` 之后，非明文则放在同级的
// `encrypted_content` 分片里。
func parseCodexAgentEnvelope(parts []any) (codexAgentEnvelope, bool) {
	var header strings.Builder
	encrypted := false
	for _, p := range parts {
		part := obj(p)
		if part == nil {
			continue
		}
		partType := str(part["type"])
		if partType == "encrypted_content" {
			encrypted = true
			continue
		}
		if partType != "input_text" && partType != "output_text" {
			continue
		}
		if text, ok := part["text"].(string); ok {
			header.WriteString(text)
		}
	}
	if header.String() == "" {
		return codexAgentEnvelope{}, false
	}
	kindMatch := agentEnvelopeKindRe.FindStringSubmatch(header.String())
	if kindMatch == nil {
		return codexAgentEnvelope{}, false
	}
	marker := strings.Index(header.String(), "Payload:")
	body := ""
	if marker != -1 {
		body = header.String()[marker+len("Payload:"):]
	}
	return codexAgentEnvelope{
		Kind:      kindMatch[1],
		Body:      jsTrim(body),
		Encrypted: encrypted,
	}, true
}

// agentEnvelopeRole：`FINAL_ANSWER` 是子智能体 → 父智能体，从读取会话的角度
// 看是助手输出；其余信封都是流向某个智能体的指令，即用户侧。
func agentEnvelopeRole(kind string) Role {
	if kind == "FINAL_ANSWER" {
		return RoleAssistant
	}
	return RoleUser
}

const (
	warnCodexEncryptedInterAgent = "codex-inter-agent-encrypted"
	warnCodexCompactionLossy     = "codex-compaction-assistant-dropped"
)

// CodexExtractDialogue 导出 Codex 会话的对话。
func CodexExtractDialogue(s Session, w *Warnings) []Turn {
	turns, _ := CollectCodexTurnsAndEvents(s, w)
	return turns
}

// CodexSearch 在单个 Codex 会话上检索。
//
// 不接收告警收集器：检索会扇出到整个语料，每条会话一条提示会被打印上千遍。
func CodexSearch(s Session, kw string) Hit {
	return SearchInDialogue(CodexExtractDialogue(s, nil), kw)
}

// CollectCodexTurnsAndEvents 是 claude 那个单趟扫描的 Codex 版。
//
// 压缩时一切都保留：已收集的轮次留下、保留历史并入到它们之前、边界标记记录
// 切口。压缩**之前**记录的事件 turnIndex 要按找回的轮次数平移，这样 brainstorm
// 窗口仍然指向同一段对话。
func CollectCodexTurnsAndEvents(s Session, w *Warnings) ([]Turn, []TaskEvent) {
	pool := newCodexTurnPool()
	var events []TaskEvent
	encryptedInterAgent := 0

	ReadJSONL(s.FilePath, func(o map[string]any) bool {
		if str(o["type"]) == "compacted" {
			payload := obj(o["payload"])
			var recovered []Turn
			if payload != nil {
				if rh, ok := payload["replacement_history"].([]any); ok {
					recovered = pool.absorbRetainedHistory(rh)
				}
			}
			if len(recovered) > 0 {
				for i := range events {
					events[i].TurnIndex += len(recovered)
				}
				hasAssistant := false
				for _, t := range recovered {
					if t.Role == RoleAssistant {
						hasAssistant = true
						break
					}
				}
				if !hasAssistant {
					w.AddOnce(warnCodexCompactionLossy,
						"session "+s.ID+": recovered "+itoa(len(recovered))+
							" pre-compaction turn(s) from Codex's retained history, but it retains user messages only — "+
							"assistant replies from before the boundary are not in this file.")
				}
			}
			detail := "context compacted here; the platform's retained history added nothing beyond the turns above"
			if len(recovered) > 0 {
				detail = "context compacted here; " + itoa(len(recovered)) +
					" earlier turn(s) recovered from the platform's retained history"
			}
			pool.push(compactionBoundaryTurn(detail, ""))
			return false
		}

		payload := obj(o["payload"])
		if payload == nil {
			return false
		}

		switch str(payload["type"]) {
		case "agent_message":
			if str(o["type"]) != "response_item" {
				return false
			}
			envelope, ok := parseCodexAgentEnvelope(arr(payload["content"]))
			if !ok {
				return false
			}
			if envelope.Body == "" {
				if envelope.Encrypted {
					encryptedInterAgent++
				}
				return false
			}
			cleaned := stripInjectionTags(envelope.Body)
			if cleaned == "" {
				return false
			}
			pool.push(Turn{Role: agentEnvelopeRole(envelope.Kind), Text: cleaned})
			return false

		case "function_call":
			fnName := str(payload["name"])
			if fnName != "exec_command" && fnName != "shell" {
				return false
			}
			cmd, ok := CommandFromCodexArguments(payload["arguments"])
			if !ok {
				return false
			}
			for _, parsed := range ParseTaskPyCommands(cmd) {
				ev := TaskEvent{
					Action:    parsed.Action,
					Timestamp: str(o["timestamp"]),
					TurnIndex: pool.len(),
				}
				if parsed.Action == "create" {
					ev.Slug = parsed.Slug
				} else {
					ev.TaskDir = parsed.TaskDir
				}
				events = append(events, ev)
			}
			return false

		case "message":
			role, ok := parseDialogueRole(payload["role"])
			if !ok {
				return false
			}
			if turn, ok := buildTurnFromMessage(role, arr(payload["content"])); ok {
				pool.push(turn)
			}
			return false
		}
		return false
	})

	if encryptedInterAgent > 0 {
		w.AddOnce(warnCodexEncryptedInterAgent,
			"session "+s.ID+": "+itoa(encryptedInterAgent)+
				" inter-agent message payload(s) are stored encrypted by Codex and cannot be read back — "+
				"the instructions driving this multi-agent run are not recoverable from the rollout.")
	}

	return pool.toArray(), events
}
