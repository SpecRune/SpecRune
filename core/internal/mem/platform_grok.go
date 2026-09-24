package mem

// =============================================================================
// Grok CLI 适配器
// =============================================================================
//
// 布局：`~/.grok/sessions/<url 编码的 cwd>/<session-id>/chat_history.jsonl`，
// 同级的 `summary.json` 提供元数据（`info.id`、`info.cwd`、`session_summary`、
// `created_at`、`updated_at`）。
//
// 没有数据库。同级的 `session_search.sqlite` 是 Grok 自己的检索索引，**刻意
// 不读**——它跟本适配器的目标无关。
//
// 事件形状按顶层 `type` 区分：
//
//	user              对话；但带 `synthetic_reason` 的是注入的提醒 / 项目指令 /
//	                  后台任务通知，不是用户说的话
//	assistant         对话；`content` 是纯字符串
//	reasoning         丢弃（加密的思维链）
//	tool_result       丢弃
//	system            丢弃（系统提示词）
//	backend_tool_call 丢弃
//
// 压缩：Grok 注入一条 `synthetic_reason: "compaction_meta"` 的 user 事件，并从
// 压缩后的状态开始写这个文件。它**之前**的轮次不在 `chat_history.jsonl` 里，
// 而同级 `compaction_checkpoints/*.json` 存的是压缩后的种子而非丢失的历史——
// 所以本适配器标记边界并告警，而不是假装这段会话是完整的。

import (
	"path/filepath"
	"strings"
)

const (
	grokChatHistory  = "chat_history.jsonl"
	grokCompactionMe = "compaction_meta"

	warnGrokCompactionUnrecoverable = "grok-compaction-unrecoverable"
)

// grokSessionDirPair 是一个「项目目录 + 会话目录」组合。
type grokSessionDirPair struct {
	ProjectDir string
	SessionDir string
}

// grokWalkSessionDirs 遍历出所有含对话历史的 `<projectDir>/<sessionDir>` 组合。
func grokWalkSessionDirs(f Filter, visit func(grokSessionDirPair) bool) {
	root := grokSessionsDir()
	if !dirExists(root) {
		return
	}
	for _, project := range readDirEntries(root) {
		if !project.IsDir {
			continue
		}
		// 快路径：目录名就是 cwd，所以范围外的项目不必碰它的会话。
		if f.Cwd != "" {
			cwd := grokCwdFromProjectDir(project.Name)
			if !sameProject(cwd, f.Cwd) {
				continue
			}
		}
		projectDir := filepath.Join(root, project.Name)
		for _, session := range readDirEntries(projectDir) {
			if !session.IsDir {
				continue
			}
			sessionDir := filepath.Join(projectDir, session.Name)
			if !fileExists(filepath.Join(sessionDir, grokChatHistory)) {
				continue
			}
			if !visit(grokSessionDirPair{ProjectDir: projectDir, SessionDir: sessionDir}) {
				return
			}
		}
	}
}

// GrokListSessions 列出 Grok 会话。
func GrokListSessions(f Filter) []Session {
	var out []Session
	grokWalkSessionDirs(f, func(pair grokSessionDirPair) bool {
		filePath := filepath.Join(pair.SessionDir, grokChatHistory)

		var info map[string]any
		var summary map[string]any
		if raw, ok := ReadJSONFile(filepath.Join(pair.SessionDir, "summary.json")); ok {
			summary = obj(raw)
			if summary != nil {
				info = obj(summary["info"])
			}
		}

		// `??` 只在 null/undefined 时下沉：`info.id` 存在但为空串时不会回退到
		// 目录名。所以要区分「没取到」与「取到空串」。
		id := ""
		idTaken := false
		if info != nil {
			if s, ok := info["id"].(string); ok {
				id = s
				idTaken = true
			}
		}
		if !idTaken {
			id = filepath.Base(pair.SessionDir)
		}

		cwd := ""
		cwdTaken := false
		if info != nil {
			if s, ok := info["cwd"].(string); ok {
				cwd = s
				cwdTaken = true
			}
		}
		if !cwdTaken {
			cwd = grokCwdFromProjectDir(filepath.Base(pair.ProjectDir))
		}
		if f.Cwd != "" && !sameProject(cwd, f.Cwd) {
			return true
		}

		created := ""
		updated := ""
		if summary != nil {
			created = str(summary["created_at"])
			updated = str(summary["updated_at"])
		}
		if updated == "" {
			updated = fileModTimeISO(filePath)
		}
		if !inRangeOverlap(created, updated, f) {
			return true
		}

		// 纯空白的摘要按「没有标题」处理。
		title := ""
		if summary != nil {
			title = jsTrim(str(summary["session_summary"]))
		}

		out = append(out, Session{
			Platform: SourceGrok,
			ID:       id,
			Title:    title,
			Cwd:      cwd,
			Created:  created,
			Updated:  updated,
			FilePath: filePath,
		})
		return true
	})
	return out
}

// grokText 取出 Grok content 的清洗后文本，同时回报**原始**长度。
//
// 两件事一起返回是因为引导轮次判定需要原始长度，而调用点拿到的只有清洗结果；
// 分两次遍历同一段 JSON 既慢又容易写出不一致。
func grokText(content any) (text string, rawLength int) {
	if s, ok := content.(string); ok {
		return stripInjectionTags(s), utf16Length(s)
	}
	blocks, ok := content.([]any)
	if !ok {
		return "", 0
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
		txt, ok := block["text"].(string)
		if !ok {
			continue
		}
		rawLength += utf16Length(txt)
		if cleaned := stripInjectionTags(txt); cleaned != "" {
			parts = append(parts, cleaned)
		}
	}
	return strings.Join(parts, "\n\n"), rawLength
}

const grokCompactionDetail = "context compacted here; Grok starts this file from the compacted state, so earlier turns are not in it"

// GrokExtractDialogue 导出 Grok 会话的对话。
func GrokExtractDialogue(s Session, w *Warnings) []Turn {
	turns, _ := CollectGrokTurnsAndEvents(s, w)
	return turns
}

// GrokSearch 在单个 Grok 会话上检索。
//
// 不接收告警收集器：检索会扇出到整个语料。
func GrokSearch(s Session, kw string) Hit {
	return SearchInDialogue(GrokExtractDialogue(s, nil), kw)
}

// CollectGrokTurnsAndEvents 单趟扫过 `chat_history.jsonl`：清洗后的对话轮次，
// 外加 `run_terminal_command` 工具调用里的 `task.py create|start` 调用——
// 后者正是 `--phase` 切片需要的。
func CollectGrokTurnsAndEvents(s Session, w *Warnings) ([]Turn, []TaskEvent) {
	var turns []Turn
	var events []TaskEvent
	compactions := 0

	ReadJSONL(s.FilePath, func(o map[string]any) bool {
		switch str(o["type"]) {
		case "user":
			reasonRaw, reasonPresent := o["synthetic_reason"]
			if reason, ok := reasonRaw.(string); ok && reason == grokCompactionMe {
				compactions++
				text, _ := grokText(o["content"])
				turns = append(turns, compactionBoundaryTurn(grokCompactionDetail, text))
				return false
			}
			// 其余任何 `synthetic_reason` 都是注入的提醒或后台任务通知，不是
			// 用户说过的话。注意判的是「键是否存在」：JSON 里的 null 在 JS 里
			// `!== undefined` 也为真，同样要丢。
			if reasonPresent {
				return false
			}
			text, rawLength := grokText(o["content"])
			if text != "" && !isBootstrapTurn(text, rawLength) {
				turns = append(turns, Turn{Role: RoleUser, Text: text})
			}
			return false

		case "assistant":
			for _, c := range arr(o["tool_calls"]) {
				call := obj(c)
				if call == nil {
					continue
				}
				if str(call["name"]) != "run_terminal_command" {
					continue
				}
				// Grok 的 tool `arguments` 与 Codex 编码方式一致。
				cmd, ok := CommandFromCodexArguments(call["arguments"])
				if !ok {
					continue
				}
				for _, parsed := range ParseTaskPyCommands(cmd) {
					ev := TaskEvent{
						Action:    parsed.Action,
						Timestamp: "",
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

			text, _ := grokText(o["content"])
			if text != "" {
				turns = append(turns, Turn{Role: RoleAssistant, Text: text})
			}
			return false
		}
		return false
	})

	if compactions > 0 {
		archive := filepath.Join(filepath.Dir(s.FilePath), "compaction")
		w.Add(warnGrokCompactionUnrecoverable,
			"session "+s.ID+": compacted "+itoa(compactions)+
				" time(s); the turns before each boundary are not in chat_history.jsonl and cannot be recovered as dialogue. "+
				"Grok keeps a rendered transcript at "+archive+"/ if you need to read them.")
	}

	return turns, events
}
