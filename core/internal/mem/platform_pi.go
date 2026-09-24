package mem

// =============================================================================
// Pi Agent 适配器
// =============================================================================
//
// 布局：默认存储在 `~/.pi/agent/sessions/--<编码后的 cwd>--/<时间戳>_<id>.jsonl`；
// 也可以通过环境变量或 settings 指定自定义会话目录，那种情况下目录下直接放
// `.jsonl` 文件。
//
// 条目通过 `id` / `parentId` 构成一棵**树**（会话被回退/分叉过就不止一条链），
// 提取时走「最后一个条目所在的那条活跃分支」。
//
// 压缩：Pi 会写一条 `compaction` 条目，指名它保留下来的第一个条目。那是 Pi 的
// 上下文规则，不是「说了什么」的记录——更早的每一条都还在活跃路径上。所以提取
// 保留完整路径，并把 compaction 条目就地渲染成边界标记。

import (
	"path/filepath"
	"strings"
)

const piSessionsSubdir = "sessions"

// piCandidateFiles 列出所有候选的会话文件。
//
// 两个来源（默认存储 + env/settings 自定义目录）可能指向同一批文件，所以按
// 规范化后的绝对路径去重；否则同一个会话会被列出两次，在检索结果里占两个位次。
func piCandidateFiles(f Filter) []string {
	defaultRoot := filepath.Join(piAgentDir(), piSessionsSubdir)
	seen := map[string]bool{}
	var out []string

	pushJSONLFiles := func(root string) {
		if !dirExists(root) {
			return
		}
		for _, file := range walkDir(root) {
			if !strings.HasSuffix(file, ".jsonl") {
				continue
			}
			normalized := absClean(file)
			if seen[normalized] {
				continue
			}
			seen[normalized] = true
			out = append(out, file)
		}
	}

	for _, root := range piSessionRoots(f.Cwd) {
		// 有 --cwd 且轮到默认存储时，只扫该 cwd 对应的那一个项目目录，
		// 而不是整个 sessions 树。
		if f.Cwd != "" && absClean(root) == absClean(defaultRoot) {
			pushJSONLFiles(piProjectDirFromCwd(f.Cwd))
			continue
		}
		pushJSONLFiles(root)
	}
	return out
}

// piIDFromFile 从 `<时间戳>_<id>.jsonl` 里取出 id 部分。
func piIDFromFile(filePath string) string {
	base := strings.TrimSuffix(filepath.Base(filePath), ".jsonl")
	if i := strings.IndexByte(base, '_'); i >= 0 {
		return base[i+1:]
	}
	return base
}

// piTimestampMs 把数字或字符串形式的时间戳换算成毫秒。
func piTimestampMs(value any) (float64, bool) {
	switch v := value.(type) {
	case float64:
		if isFiniteNumber(v) {
			return v, true
		}
		return 0, false
	case string:
		ms, ok := parseISOMillis(v)
		if !ok {
			return 0, false
		}
		return ms, true
	}
	return 0, false
}

// PiListSessions 列出 Pi 会话。
func PiListSessions(f Filter) []Session {
	var out []Session
	for _, filePath := range piCandidateFiles(f) {
		header, ok := ReadJSONLFirst(filePath)
		if !ok || str(header["type"]) != "session" {
			continue
		}

		id := ""
		if s, ok := header["id"].(string); ok {
			id = s
		} else {
			id = piIDFromFile(filePath)
		}
		cwd, _ := header["cwd"].(string)
		if f.Cwd != "" && !sameProject(cwd, f.Cwd) {
			continue
		}

		var title string
		var lastActivityMs *float64
		ReadJSONL(filePath, func(entry map[string]any) bool {
			switch str(entry["type"]) {
			case "session_info":
				// 刻意是「最后一次说了算」而不是「第一次说了算」：Pi 可以在
				// 会话中途改名，后写的那条才是当前标题。改名成空白视作清空。
				title = ""
				if name, ok := entry["name"].(string); ok {
					title = jsTrim(name)
				}
				return false
			case "message":
				msg := obj(entry["message"])
				if msg == nil {
					return false
				}
				role := str(msg["role"])
				if role != "user" && role != "assistant" {
					return false
				}
				activityMs, ok := piTimestampMs(msg["timestamp"])
				if !ok {
					activityMs, ok = piTimestampMs(entry["timestamp"])
				}
				if !ok {
					return false
				}
				cur := 0.0
				if lastActivityMs != nil {
					cur = *lastActivityMs
				}
				if activityMs > cur {
					lastActivityMs = &activityMs
				}
				return false
			}
			return false
		})

		updated := ""
		if lastActivityMs != nil {
			updated, _ = jsToISOString(*lastActivityMs)
		}
		if updated == "" {
			updated = fileModTimeISO(filePath)
		}
		created, _ := header["timestamp"].(string)
		if !inRangeOverlap(created, updated, f) {
			continue
		}

		out = append(out, Session{
			Platform: SourcePi,
			ID:       id,
			Title:    title,
			Cwd:      cwd,
			Created:  created,
			Updated:  updated,
			FilePath: filePath,
		})
	}
	return out
}

// piActivePath 沿 parentId 从最后一个条目往回走，得到会话最终停下的那条分支，
// 按时间顺序返回。
//
// 不做压缩截断：`compaction` 条目是 Pi 的上下文规则，它排除掉的那些条目仍然
// 在这条路径上。
func piActivePath(filePath string) []map[string]any {
	var entries []map[string]any
	ReadJSONL(filePath, func(entry map[string]any) bool {
		if str(entry["type"]) == "session" {
			return false
		}
		if _, ok := entry["id"].(string); !ok {
			return false
		}
		entries = append(entries, entry)
		return false
	})
	if len(entries) == 0 {
		return nil
	}

	byID := make(map[string]map[string]any, len(entries))
	for _, entry := range entries {
		byID[entry["id"].(string)] = entry
	}

	var reversed []map[string]any
	current := entries[len(entries)-1]
	seen := map[string]bool{}
	for current != nil {
		id, ok := current["id"].(string)
		// `seen` 兜住环形 parentId：日志被截断或被手工改过时可能成环，
		// 没有这道防线就是死循环。
		if !ok || seen[id] {
			break
		}
		seen[id] = true
		reversed = append(reversed, current)
		parentID, ok := current["parentId"].(string)
		if !ok {
			break
		}
		current = byID[parentID]
	}
	// 往回走得到的是倒序，翻回来才是时间顺序。先前插（unshift）做法在长会话上
	// 是 O(n²) 的元素搬移，一万条条目就是几千万次拷贝。
	active := make([]map[string]any, len(reversed))
	for i, entry := range reversed {
		active[len(reversed)-1-i] = entry
	}
	return active
}

const piCompactionDetail = "context compacted here; the turns above stayed on the active branch"

func piCompactionBoundary(raw any) Turn {
	summary := ""
	if s, ok := raw.(string); ok {
		summary = stripInjectionTags(s)
	}
	return compactionBoundaryTurn(piCompactionDetail, summary)
}

// piSyntheticTurn 构造一轮人造发言（分支摘要）。
func piSyntheticTurn(prefix string, raw any) (Turn, bool) {
	s, ok := raw.(string)
	if !ok {
		return Turn{}, false
	}
	text := stripInjectionTags(s)
	if text == "" {
		return Turn{}, false
	}
	return Turn{Role: RoleUser, Text: prefix + "\n" + text}, true
}

// piBuildTurn 把 content（字符串或分片数组）拼成一轮。
func piBuildTurn(role Role, content any) (Turn, bool) {
	var parts []string
	totalRaw := 0

	switch c := content.(type) {
	case string:
		totalRaw = utf16Length(c)
		if cleaned := stripInjectionTags(c); cleaned != "" {
			parts = append(parts, cleaned)
		}
	case []any:
		for _, b := range c {
			block := obj(b)
			if block == nil {
				continue
			}
			if str(block["type"]) != "text" {
				continue
			}
			text, ok := block["text"].(string)
			if !ok {
				continue
			}
			totalRaw += utf16Length(text)
			if cleaned := stripInjectionTags(text); cleaned != "" {
				parts = append(parts, cleaned)
			}
		}
	}

	if len(parts) == 0 {
		return Turn{}, false
	}
	merged := strings.Join(parts, "\n\n")
	if isBootstrapTurn(merged, totalRaw) {
		return Turn{}, false
	}
	return Turn{Role: role, Text: merged}, true
}

func piTurnFromEntry(entry map[string]any) (Turn, bool) {
	switch str(entry["type"]) {
	case "compaction":
		return piCompactionBoundary(entry["summary"]), true
	case "branch_summary":
		return piSyntheticTurn("[branch summary]", entry["summary"])
	case "custom_message":
		return piBuildTurn(RoleUser, entry["content"])
	case "message":
	default:
		return Turn{}, false
	}

	msg := obj(entry["message"])
	if msg == nil {
		return Turn{}, false
	}
	switch str(msg["role"]) {
	case "user", "custom":
		return piBuildTurn(RoleUser, msg["content"])
	case "assistant":
		return piBuildTurn(RoleAssistant, msg["content"])
	case "branchSummary":
		return piSyntheticTurn("[branch summary]", msg["summary"])
	case "compactionSummary":
		return piCompactionBoundary(msg["summary"]), true
	}
	return Turn{}, false
}

// piPushTaskEvents 解析命令里的 task.py 调用并记录成事件。
func piPushTaskEvents(command string, timestamp any, turnIndex int, events *[]TaskEvent) {
	ts, _ := timestamp.(string)
	for _, parsed := range ParseTaskPyCommands(command) {
		ev := TaskEvent{Action: parsed.Action, Timestamp: ts, TurnIndex: turnIndex}
		if parsed.Action == "create" {
			ev.Slug = parsed.Slug
		} else {
			ev.TaskDir = parsed.TaskDir
		}
		*events = append(*events, ev)
	}
}

// piCollectTaskEvents 从一个条目里捞出 shell 调用。
//
// 两条来源：`bashExecution` 角色的 message 直接带 `command`；assistant 的
// `toolCall` 分片里 `name` 是 bash/shell（大小写不敏感）时从 `arguments.command`
// 取。
func piCollectTaskEvents(entry map[string]any, turnIndex int, events *[]TaskEvent) {
	if str(entry["type"]) != "message" {
		return
	}
	msg := obj(entry["message"])
	if msg == nil {
		return
	}

	if str(msg["role"]) == "bashExecution" {
		if command, ok := msg["command"].(string); ok {
			piPushTaskEvents(command, entry["timestamp"], turnIndex, events)
		}
		return
	}

	if str(msg["role"]) != "assistant" {
		return
	}
	for _, b := range arr(msg["content"]) {
		block := obj(b)
		if block == nil {
			continue
		}
		if str(block["type"]) != "toolCall" {
			continue
		}
		name, ok := block["name"].(string)
		if !ok {
			continue
		}
		toolName := jsLowerCase(name)
		if toolName != "bash" && toolName != "shell" {
			continue
		}
		// 必须是对象、且不是数组——`arguments` 是字符串时这里要跳过，
		// 因为下面读的是 `arguments.command` 这个键。
		args, ok := block["arguments"].(map[string]any)
		if !ok {
			continue
		}
		command, ok := args["command"].(string)
		if !ok {
			continue
		}
		piPushTaskEvents(command, entry["timestamp"], turnIndex, events)
	}
}

func piBuildTurnsAndEvents(s Session) ([]Turn, []TaskEvent) {
	var turns []Turn
	var events []TaskEvent

	for _, entry := range piActivePath(s.FilePath) {
		// 事件记录在「当前已积累的轮数」上，即该条目**之前**的位置。
		piCollectTaskEvents(entry, len(turns), &events)
		if turn, ok := piTurnFromEntry(entry); ok {
			turns = append(turns, turn)
		}
	}

	return turns, events
}

// PiExtractDialogue 导出 Pi 会话的对话。
func PiExtractDialogue(s Session) []Turn {
	turns, _ := piBuildTurnsAndEvents(s)
	return turns
}

// PiSearch 在单个 Pi 会话上检索。
func PiSearch(s Session, kw string) Hit {
	return SearchInDialogue(PiExtractDialogue(s), kw)
}

// CollectPiTurnsAndEvents 单趟产出对话与 task.py 事件。
func CollectPiTurnsAndEvents(s Session) ([]Turn, []TaskEvent) {
	return piBuildTurnsAndEvents(s)
}
