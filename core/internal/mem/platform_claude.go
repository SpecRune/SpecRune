package mem

// =============================================================================
// Claude Code 适配器
// =============================================================================
//
// 布局：`~/.claude/projects/<sanitized-cwd>/<sessionId>.jsonl`，同目录下可能
// 有 `sessions-index.json` 提供 cwd / created / title。
//
// 事件形状（`type` 决定语义）：
//   - `user` + `message.role == "user"` + `content` 是字符串 → 一轮用户发言
//   - `assistant` + `message.role == "assistant"` + `content` 是数组 → 只取
//     `type:"text"` 的块；`thinking` / `tool_use` 块的正文不参与对话（但
//     `tool_use` 里的 Bash 命令要用来恢复 phase 边界）
//   - `user` + `isCompactSummary === true` → 压缩边界标记
//
// 压缩后 Claude 继续往**同一个文件**追加，所以压缩前的轮次都还在。摘要变成
// 一个标记轮次插在中间，而不是替换掉原有的对话。

import (
	"path/filepath"
	"strings"
)

// claudeProjectsDir 由 mem.go 的 claudeProjectsDir() 提供。

// claudeIndexEntry 是 sessions-index.json 里的一条。
type claudeIndexEntry struct {
	ID      string
	Cwd     string
	Created string
	Title   string
}

func claudeLoadIndex(dir string) map[string]claudeIndexEntry {
	out := map[string]claudeIndexEntry{}
	raw, ok := ReadJSONFile(filepath.Join(dir, "sessions-index.json"))
	if !ok {
		return out
	}
	root, ok := raw.(map[string]any)
	if !ok {
		return out
	}
	for _, item := range arr(root["entries"]) {
		entry := obj(item)
		if entry == nil {
			continue
		}
		id := str(entry["id"])
		if id == "" {
			continue
		}
		out[id] = claudeIndexEntry{
			ID:      id,
			Cwd:     str(entry["cwd"]),
			Created: str(entry["created"]),
			Title:   str(entry["title"]),
		}
	}
	return out
}

// ClaudeListSessions 列出 Claude 会话。
func ClaudeListSessions(f Filter) []Session {
	root := claudeProjectsDir()
	if !dirExists(root) {
		return nil
	}

	allDirs := func() []string { return listDirs(root) }
	var projectDirs []string
	if f.Cwd != "" {
		// --cwd 快路径：由 cwd 反推唯一的项目目录。若推出来的名字在盘上不存在
		// （比如 Claude 改了转义方案），退回全量扫描——下面每个会话还会再做一次
		// sameProject(cwd, f.cwd)，所以绝不会静默返回 0 条。
		derived := claudeProjectDirFromCwd(f.Cwd)
		if dirExists(derived) {
			projectDirs = []string{derived}
		} else {
			projectDirs = allDirs()
		}
	} else {
		projectDirs = allDirs()
	}

	var out []Session
	for _, dir := range projectDirs {
		entries := readDirEntries(dir)
		index := claudeLoadIndex(dir)

		for _, e := range entries {
			if !e.IsFile || !strings.HasSuffix(e.Name, ".jsonl") {
				continue
			}
			filePath := filepath.Join(dir, e.Name)
			id := strings.TrimSuffix(e.Name, ".jsonl")
			idx := index[id]

			cwd := idx.Cwd
			created := idx.Created
			title := idx.Title

			if cwd == "" || created == "" {
				evt, found := FindInJSONL(filePath, func(o map[string]any) bool {
					_, ok := o["cwd"].(string)
					return ok
				}, 100)
				if cwd == "" && found {
					cwd = str(evt["cwd"])
				}
				if created == "" && found {
					created = str(evt["timestamp"])
				}
				if created == "" {
					if first, ok := ReadJSONLFirst(filePath); ok {
						created = str(first["timestamp"])
					}
				}
			}

			stamped := fileModTimeISO(filePath)
			if stamped == "" {
				// 读文件属性时文件被删/改名了。跳过而不是让整条命令失败。
				continue
			}
			updated := stamped
			// 区间重叠而非单点比较：跨天会话在 --since 之前开始、但窗口内仍在
			// 活动，必须留下。
			if !inRangeOverlap(created, updated, f) {
				continue
			}
			if f.Cwd != "" && cwd != "" && !sameProject(cwd, f.Cwd) {
				continue
			}

			out = append(out, Session{
				Platform: SourceClaude,
				ID:       id,
				Title:    title,
				Cwd:      cwd,
				Created:  created,
				Updated:  updated,
				FilePath: filePath,
			})
		}
	}
	return out
}

// claudeText 从 Claude 的 message.content 里取出文本，兼容两种形状。
func claudeText(content any) string {
	if s, ok := content.(string); ok {
		return stripInjectionTags(s)
	}
	blocks, ok := content.([]any)
	if !ok {
		return ""
	}
	var parts []string
	for _, b := range blocks {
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
		if cleaned := stripInjectionTags(text); cleaned != "" {
			parts = append(parts, cleaned)
		}
	}
	return strings.Join(parts, "\n\n")
}

const claudeCompactionDetail = "context compacted here; the turns above are the conversation Claude summarized"

// ClaudeExtractDialogue 导出 Claude 会话的对话。
func ClaudeExtractDialogue(s Session) []Turn {
	turns, _ := collectClaude(s, false)
	return turns
}

// CollectClaudeTurnsAndEvents 一趟扫描同时产出清洗后的对话与
// `task.py create|start` 事件及其 turnIndex。
//
// 为什么要一趟而不是两趟：两者必须建立在**同一份**轮次序列上——事件里的
// turnIndex 是索引，分成两趟就可能出现「索引指向的轮次在另一趟里并不存在」。
func CollectClaudeTurnsAndEvents(s Session) ([]Turn, []TaskEvent) {
	return collectClaude(s, true)
}

func collectClaude(s Session, withEvents bool) ([]Turn, []TaskEvent) {
	var turns []Turn
	var events []TaskEvent

	ReadJSONL(s.FilePath, func(o map[string]any) bool {
		t := str(o["type"])
		msg := obj(o["message"])
		if msg == nil {
			return false
		}
		content := msg["content"]

		if t == "user" && isTrue(o["isCompactSummary"]) {
			turns = append(turns, compactionBoundaryTurn(claudeCompactionDetail, claudeText(content)))
			return false
		}

		if t == "user" && str(msg["role"]) == "user" {
			if text, ok := content.(string); ok {
				cleaned := stripInjectionTags(text)
				if cleaned != "" && !isBootstrapTurn(cleaned, utf16Length(text)) {
					turns = append(turns, Turn{Role: RoleUser, Text: cleaned})
				}
			}
			return false
		}

		if t != "assistant" || str(msg["role"]) != "assistant" {
			return false
		}
		blocks, ok := content.([]any)
		if !ok {
			return false
		}

		var parts []string
		for _, b := range blocks {
			block := obj(b)
			if block == nil {
				continue
			}
			switch str(block["type"]) {
			case "text":
				text, ok := block["text"].(string)
				if !ok {
					continue
				}
				if cleaned := stripInjectionTags(text); cleaned != "" {
					parts = append(parts, cleaned)
				}
			case "tool_use":
				if !withEvents {
					continue
				}
				// 只认 Bash：phase 边界的信号是 shell 命令，别的工具没有。
				if str(block["name"]) != "Bash" {
					continue
				}
				input := obj(block["input"])
				if input == nil {
					continue
				}
				command, ok := input["command"].(string)
				if !ok {
					continue
				}
				for _, parsed := range ParseTaskPyCommands(command) {
					ev := TaskEvent{
						Action:    parsed.Action,
						Timestamp: str(o["timestamp"]),
						// turnIndex 取**当前**轮数：这条 assistant 轮次本身还没
						// push 进去，所以边界落在它之前，符合「命令发出时对话
						// 进行到哪」的语义。
						TurnIndex: len(turns),
					}
					if parsed.Action == "create" {
						ev.Slug = parsed.Slug
					} else {
						ev.TaskDir = parsed.TaskDir
					}
					events = append(events, ev)
				}
			}
		}
		if len(parts) > 0 {
			turns = append(turns, Turn{Role: RoleAssistant, Text: strings.Join(parts, "\n\n")})
		}
		return false
	})

	return turns, events
}

// ClaudeSearch 在单个 Claude 会话上检索。
func ClaudeSearch(s Session, kw string) Hit {
	return SearchInDialogue(ClaudeExtractDialogue(s), kw)
}
