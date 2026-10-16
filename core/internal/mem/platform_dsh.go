package mem

// =============================================================================
// DSH 桌面宿主适配器
// =============================================================================
//
// 布局：`~/.dsh/sessions/<munged-cwd>/<session-id>/session.v4.jsonl.zstd`——
// 项目目录名是 `--<cwd 去首分隔符、[/\:] 换成 ->--`（与 Pi 同族规则）；会话
// 目录名是头部 id（顶层会话带 `session-` 前缀，subagent 会话是裸 UUID）。
// 日志是 zstd 帧包着的 JSONL，事件形状 `{type, seq, time, data}`。
//
// 只认 v4 文件：同名目录里的 session.jsonl.zstd 是旧版本格式，头部校验
// （首事件 type=="session"）兜底，不专门解析。
//
// 用户侧有个别的平台都没有的坑：`user/message` 事件大量是宿主注入的
// （runtime-context / skill-catalog / agent-instructions…），真用户原话只占
// 一小部分。判据是 `data.source.kind == "user"`——不带这道过滤，检索池子
// 会被注入噪声灌满，每条命中都是假线索。

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"github.com/klauspost/compress/zstd"
)

// dshSessionFileName 是 DSH v4 会话日志的文件名（固定）。
const dshSessionFileName = "session.v4.jsonl.zstd"

// dshSessionsDir 返回 DSH 的会话根目录。测试通过改 HOME 覆盖。
func dshSessionsDir() string {
	return joinHome(".dsh", "sessions")
}

// joinHome 拼主目录下的路径。
func joinHome(parts ...string) string {
	return filepath.Join(append([]string{homeDir()}, parts...)...)
}

// dshCandidateFiles 列出所有候选的 v4 会话文件。
//
// 有 --cwd 时只扫该项目目录（walkDir 递归会跨会话目录，无须再按会话目录
// 过滤）；没有则全量。返回顺序经 walkDir 排序，稳定可复现。
func dshCandidateFiles(f Filter) []string {
	root := dshSessionsDir()
	if f.Cwd != "" {
		return dshJSONLUnder(dshProjectDirFromCwd(f.Cwd))
	}
	return dshJSONLUnder(root)
}

func dshJSONLUnder(dir string) []string {
	var out []string
	for _, file := range walkDir(dir) {
		if strings.HasSuffix(file, dshSessionFileName) {
			out = append(out, file)
		}
	}
	return out
}

// dshCwdEscapeRe 与 Pi 同族：`/ \ :` 都换成 `-`。
var dshCwdEscapeRe = piCwdEscapeRe

// dshProjectDirFromCwd 复刻 DSH 用 `--<编码 cwd>--` 命名项目目录的规则。
func dshProjectDirFromCwd(cwd string) string {
	abs := absClean(cwd)
	safe := strings.TrimPrefix(abs, "/")
	safe = strings.TrimPrefix(safe, `\`)
	safe = dshCwdEscapeRe.ReplaceAllString(safe, "-")
	return filepath.Join(dshSessionsDir(), "--"+safe+"--")
}

// readDshJSONL 流式解压并逐行派发 zstd JSONL。
//
// 与其余 JSONL 平台的差异只在解压层：行语义（坏行跳过、visit 返回 true 停）
// 对齐 ReadJSONL，适配器代码因此不用为 zstd 长出第二套控制流。
// 超大日志按行流式处理，不全量进内存（design D3 取舍）。
func readDshJSONL(path string, visit func(entry map[string]any) bool) {
	file, err := os.Open(path)
	if err != nil {
		return
	}
	defer file.Close()
	dec, err := zstd.NewReader(bufio.NewReaderSize(file, 1<<16))
	if err != nil {
		return
	}
	defer dec.Close()

	scanner := bufio.NewScanner(dec)
	// 单行可能很大（request/header 带 helm 全量工具定义，实测数百 KB），
	// 给足缓冲；超过上限的行按坏行跳过而不是让整次枚举失败。
	scanner.Buffer(make([]byte, 0, 1<<20), 64<<20)
	for scanner.Scan() {
		line := scanner.Bytes()
		if len(strings.TrimSpace(string(line))) == 0 {
			continue
		}
		var entry map[string]any
		if json.Unmarshal(line, &entry) != nil || entry == nil {
			continue
		}
		if visit(entry) {
			return
		}
	}
}

// dshTimeMs 取事件的 time 字段（epoch 毫秒）。
func dshTimeMs(entry map[string]any) float64 {
	ms, ok := entry["time"].(float64)
	if !ok || !isFiniteNumber(ms) {
		return 0
	}
	return ms
}

// dshUserSourceOK 判定 user/message 是否用户原话（见文件头注释）。
func dshUserSourceOK(data map[string]any) bool {
	src := obj(data["source"])
	return src != nil && str(src["kind"]) == "user"
}

// dshBuildTurn 从 content 分片拼一轮；清洗后为空或引导注入轮丢弃。
func dshBuildTurn(role Role, content any) (Turn, bool) {
	merged, totalRaw, _ := collectTextParts(arr(content), obj, textKind, false)
	if merged == "" {
		return Turn{}, false
	}
	if isBootstrapTurn(merged, totalRaw) {
		return Turn{}, false
	}
	return Turn{Role: role, Text: merged}, true
}

// dshFirstUserText 记录首条用户原话，作标题兜底。
func dshTitleFallback(text string) string {
	t := strings.TrimSpace(text)
	// 种子/注入消息以哨兵开头——那是 SpecRune 注入的上下文，不是用户原话。
	// 剥掉哨兵后取首个 markdown 标题行（子代理种子是「# Check Agent」这种
	// 角色标题），没有标题行再退回首行文本；不剥的话列表里整排都是
	// `<!-- trellis-hook-injected --> # …`。
	const sentinel = "<!-- trellis-hook-injected -->"
	if strings.HasPrefix(t, sentinel) {
		t = strings.TrimSpace(strings.TrimPrefix(t, sentinel))
		for _, line := range strings.Split(t, "\n") {
			line = strings.TrimSpace(line)
			if strings.HasPrefix(line, "# ") {
				t = strings.TrimSpace(strings.TrimPrefix(line, "# "))
				break
			}
		}
	}
	if len([]rune(t)) > 60 {
		return string([]rune(t)[:60]) + "…"
	}
	return t
}

// DshListSessions 列出 DSH 会话。
func DshListSessions(f Filter) []Session {
	var out []Session
	for _, filePath := range dshCandidateFiles(f) {
		var header map[string]any
		var title, titleFallback string
		var titleFromInjection bool
		var lastMs float64
		sawHeader := false
		readDshJSONL(filePath, func(entry map[string]any) bool {
			if !sawHeader {
				sawHeader = true
				header = entry
				// 首事件不是 session 头部的文件不认（旧版本/异种文件）。
				if str(header["type"]) != "session" {
					return true
				}
				return false
			}
			data := obj(entry["data"])
			switch str(entry["type"]) {
			case "session/title":
				// 最后一次说了算：DSH 可能在会话中途改标题。
				if data != nil {
					title = str(data["title"])
					// 预览是哨兵开头说明它派生自注入消息——截断预览不如
					// 从完整种子文本解析的角色标题（见下方 titleFromInjection 让位）。
					titleFromInjection = strings.HasPrefix(title, "<!-- trellis-hook-injected -->")
				}
			case "user/message":
				if data != nil && dshUserSourceOK(data) && titleFallback == "" {
					if t, ok := dshBuildTurn(RoleUser, data["content"]); ok {
						titleFallback = dshTitleFallback(t.Text)
					}
				}
				fallthrough
			case "assistant/message":
				if ms := dshTimeMs(entry); ms > lastMs {
					lastMs = ms
				}
			}
			return false
		})
		if !sawHeader || str(header["type"]) != "session" {
			continue
		}
		cwd, _ := header["cwd"].(string)
		if f.Cwd != "" && !sameProject(cwd, f.Cwd) {
			continue
		}
		// createdAt 缺失/异型时置 0（isoFromMillis 会折叠成 ""），不能裸
		// 断言 `.(float64)`：一条坏头部会让整个 mem 枚举 panic。
		createdMs, _ := asFiniteNumber(header["createdAt"])
		created := isoFromMillis(createdMs)
		updated, _ := jsToISOString(lastMs)
		if updated == "" {
			updated = fileModTimeISO(filePath)
		}
		// createdAt 缺失时 created 折叠成 ""，CLI 侧渲染成 1970 纪元——
		// 退到 updated（已含 mtime 兜底），好过给用户一个 Unix 纪元生日。
		if created == "" {
			created = updated
		}
		if !inRangeOverlap(created, updated, f) {
			continue
		}
		if title == "" || titleFromInjection {
			title = titleFallback
		}
		// DSH 的 session/title 常是首消息预览——种子/注入消息开头就是哨兵，
		// 事件侧的标题同样要剥（与 dshTitleFallback 同一规则）。
		title = dshTitleFallback(title)
		out = append(out, Session{
			Platform: SourceDsh,
			ID:       str(header["id"]),
			Title:    title,
			Cwd:      cwd,
			Created:  created,
			Updated:  updated,
			FilePath: filePath,
			// subagent 会话头部带 parentSession；与 OpenCode 同语义，
			// 供检索时的子会话合并。
			ParentID: str(header["parentSession"]),
		})
	}
	return out
}

// dshCollectTaskEvents 从 tool/call 事件里捞 bash/shell 调用（task.py 边界）。
//
// arguments 是 **JSON 字符串**（不是对象），要再解一层才能拿到 command。
func dshCollectTaskEvents(entry map[string]any, turnIndex int, events *[]TaskEvent) {
	data := obj(entry["data"])
	if data == nil {
		return
	}
	name := jsLowerCase(str(data["name"]))
	if name != "bash" && name != "shell" {
		return
	}
	raw, ok := data["arguments"].(string)
	if !ok {
		return
	}
	var args map[string]any
	if json.Unmarshal([]byte(raw), &args) != nil {
		return
	}
	command, _ := args["command"].(string)
	if command == "" {
		return
	}
	AppendTaskEvents(events, command, isoFromMillis(dshTimeMs(entry)), turnIndex)
}

func dshBuildTurnsAndEvents(s Session) ([]Turn, []TaskEvent) {
	var turns []Turn
	var events []TaskEvent
	readDshJSONL(s.FilePath, func(entry map[string]any) bool {
		// 事件记录在「当前已积累的轮数」上，即该条目之前的位置。
		if str(entry["type"]) == "tool/call" {
			dshCollectTaskEvents(entry, len(turns), &events)
			return false
		}
		data := obj(entry["data"])
		if data == nil {
			return false
		}
		switch str(entry["type"]) {
		case "user/message":
			// 注入消息（skill-catalog / runtime-context / …）在这里跳过，
			// 见文件头注释——不跳的话检索池全是宿主噪声。
			if !dshUserSourceOK(data) {
				return false
			}
			if turn, ok := dshBuildTurn(RoleUser, data["content"]); ok {
				turns = append(turns, turn)
			}
		case "assistant/message":
			msg := obj(data["message"])
			if msg == nil {
				return false
			}
			// content 里 reasoning / tool-call 与 text 混排；只取 text
			// 分片，内部思考不进对话池。
			if turn, ok := dshBuildTurn(RoleAssistant, msg["content"]); ok {
				turns = append(turns, turn)
			}
		}
		return false
	})
	return turns, events
}

// DshExtractDialogue 导出 DSH 会话的对话。
func DshExtractDialogue(s Session) []Turn {
	turns, _ := dshBuildTurnsAndEvents(s)
	return turns
}

// DshSearch 在单个 DSH 会话上检索。
func DshSearch(s Session, kw string) Hit {
	return SearchInDialogue(DshExtractDialogue(s), kw)
}

// CollectDshTurnsAndEvents 单趟产出对话与 task.py 事件。
func CollectDshTurnsAndEvents(s Session) ([]Turn, []TaskEvent) {
	return dshBuildTurnsAndEvents(s)
}
