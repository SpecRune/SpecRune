package mem

import (
	"regexp"
	"strings"

	"specrune/internal/jscompat"
)

// =============================================================================
// task.py 调用解析
// =============================================================================
//
// 会话的 phase 切片靠的是「什么时候创建了任务、什么时候开始做」这两个信号。
// 它们只能从历史里的 shell 调用字符串里恢复——会话日志本身不记录 phase。
// 于是这一段是纯字符串处理，没有任何 I/O。

// ParsedTaskCommand 是从一条 shell 命令里恢复出的 task 调用。
type ParsedTaskCommand struct {
	Action   string // create | start
	Slug     string
	TitleArg string
	TaskDir  string
}

// TaskEvent 是带时间与轮次位置的任务调用事件。
type TaskEvent struct {
	Action string
	// Timestamp 为原始时间戳字符串，平台未提供时是空串。
	Timestamp string
	// TurnIndex 是该事件发生时清洗后的轮次数量。注意各平台的记录时机不同
	// （见各适配器的说明），不要试图统一。
	TurnIndex int
	Slug      string
	TaskDir   string
}

var taskPyFindRe = regexp.MustCompile(`(^|[\s/\\])task\.py\s+(create|start)(?:\s+|$)`)

// taskPyProseRe 排除「正文里提到 task.py」的误判。
//
// 一个纯字母词后跟另一个纯字母词，是英文句子的形状（"task.py create a new
// project"），不是真实调用。
var taskPyProseRe = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]*\s+[A-Za-z]{2,}\b`)

// ParseTaskPyCommands 找出单条 Bash 命令里的**所有** task.py create/start 调用。
//
// 一条真实命令可能有多个（`SMOKE=$(task.py create …); task.py start "$SMOKE"`）。
// 返回值按出现顺序排列，每个调用的参数边界到下一个 task.py 调用或行尾为止。
func ParseTaskPyCommands(cmd string) []ParsedTaskCommand {
	if cmd == "" {
		return nil
	}
	locs := taskPyFindRe.FindAllStringSubmatchIndex(cmd, -1)
	if len(locs) == 0 {
		return nil
	}

	type span struct {
		action    string
		bodyStart int
	}
	spans := make([]span, 0, len(locs))
	for _, m := range locs {
		// FindAllStringSubmatchIndex 的布局：[fullStart, fullEnd, g1Start, g1End, g2Start, g2End]
		// g2 是 action（create|start）；bodyStart 取 full match 的**结尾**，
		// 即 `... create ` 之后的位置。
		action := cmd[m[4]:m[5]]
		spans = append(spans, span{action: action, bodyStart: m[1]})
	}

	var out []ParsedTaskCommand
	for i, cur := range spans {
		end := len(cmd)
		if i+1 < len(spans) {
			end = spans[i+1].bodyStart
		}
		if end < cur.bodyStart {
			end = cur.bodyStart
		}
		slice := cmd[cur.bodyStart:end]
		restRaw := ""
		if before, _, ok := strings.Cut(slice, "\n"); ok {
			restRaw = jsTrim(before)
		} else {
			restRaw = jsTrim(slice)
		}
		if taskPyProseRe.MatchString(restRaw) {
			continue
		}
		parsed := parseRestOfTaskCommand(cur.action, restRaw)
		if cur.action == "create" && parsed.Action == "create" &&
			parsed.Slug == "" && parsed.TitleArg == "" {
			continue
		}
		if cur.action == "start" && parsed.Action == "start" && parsed.TaskDir == "" {
			continue
		}
		out = append(out, parsed)
	}
	return out
}

// AppendTaskEvents 把一条 shell 命令里的 task.py create/start 调用记录成事件。
//
// 六个平台要为同一件事写一遍同样的 if/else：create 填 Slug，其余填 TaskDir。
// 这段本身没有平台差异，差异全在**调用点**——命令从哪取、时间戳从哪来、
// turnIndex 记在哪一轮，那些由各适配器自己负责。
//
// timestamp 传平台给的**原始**时间戳串；平台不给（如 Grok）就传空串。
// turnIndex 的含义各平台不一致，见 TaskEvent 的字段注释——不要试图统一。
func AppendTaskEvents(events *[]TaskEvent, command, timestamp string, turnIndex int) {
	for _, parsed := range ParseTaskPyCommands(command) {
		ev := TaskEvent{Action: parsed.Action, Timestamp: timestamp, TurnIndex: turnIndex}
		if parsed.Action == "create" {
			ev.Slug = parsed.Slug
		} else {
			ev.TaskDir = parsed.TaskDir
		}
		*events = append(*events, ev)
	}
}

// ParseTaskPyCommand 只取第一个匹配，没有则返回 ok=false。
func ParseTaskPyCommand(cmd string) (ParsedTaskCommand, bool) {
	all := ParseTaskPyCommands(cmd)
	if len(all) == 0 {
		return ParsedTaskCommand{}, false
	}
	return all[0], true
}

func parseRestOfTaskCommand(action, restRaw string) ParsedTaskCommand {
	args := SplitShellArgs(restRaw)
	if action == "create" {
		var slug, title string
		for i := 0; i < len(args); i++ {
			a := args[i]
			switch {
			case a == "--slug" || a == "-s":
				if i+1 < len(args) {
					slug = args[i+1]
				}
				i++
			case strings.HasPrefix(a, "--slug="):
				slug = a[len("--slug="):]
			case strings.HasPrefix(a, "-"):
				// 其它选项忽略
			default:
				if title == "" {
					title = a
				}
			}
		}
		return ParsedTaskCommand{Action: "create", Slug: slug, TitleArg: title}
	}
	var taskDir string
	for _, a := range args {
		if strings.HasPrefix(a, "-") {
			continue
		}
		taskDir = a
		break
	}
	return ParsedTaskCommand{Action: "start", TaskDir: taskDir}
}

var shellTokenTailRe = regexp.MustCompile(`[)};&|>]+$`)

// SplitShellArgs 是一个尽力而为的 shell 参数切分器。
//
// 它处理引号、把空白与 `;|&()` 当分隔符、剥掉 token 末尾的 shell 元字符。
// 它不是完整的 POSIX 解析器——目标只是从 `task.py` 调用里抠出 slug 与路径，
// 为了这个目标去实现一个正确的 shell 词法分析器，是给自己找一个更难的 bug。
func SplitShellArgs(s string) []string {
	var out []string
	var cur strings.Builder
	var quote rune
	flush := func() {
		if cur.Len() == 0 {
			return
		}
		cleaned := shellTokenTailRe.ReplaceAllString(cur.String(), "")
		if cleaned != "" {
			out = append(out, cleaned)
		}
		cur.Reset()
	}
	for _, ch := range s {
		if quote != 0 {
			if ch == quote {
				quote = 0
				continue
			}
			cur.WriteRune(ch)
			continue
		}
		if ch == '"' || ch == '\'' {
			quote = ch
			continue
		}
		if jscompat.IsSpace(ch) {
			flush()
			continue
		}
		if ch == ';' || ch == '|' || ch == '&' || ch == '(' || ch == ')' {
			flush()
			continue
		}
		cur.WriteRune(ch)
	}
	flush()
	return out
}

var slugDatePrefixRe = regexp.MustCompile(`^\d{2}-\d{2}-`)

// SlugFromTaskDir 从 `start` 的任务目录路径推导 slug。
//
// `.trellis/tasks/05-08-mem-phase-slice/` → `mem-phase-slice`：剥掉 `MM-DD-`
// 日期前缀，好与配对的 `create --slug` 对上。
func SlugFromTaskDir(p string) string {
	if p == "" {
		return ""
	}
	norm := strings.TrimRight(multipleBackslashRe.ReplaceAllString(p, "/"), "/")
	parts := strings.FieldsFunc(norm, func(r rune) bool { return r == '/' })
	if len(parts) == 0 {
		return ""
	}
	return slugDatePrefixRe.ReplaceAllString(parts[len(parts)-1], "")
}

var multipleBackslashRe = regexp.MustCompile(`\\+`)

// =============================================================================
// brainstorm 窗口
// =============================================================================

// BuildBrainstormWindows 把 create → start 事件配对成 brainstorm 窗口。
//
// 配对策略：
//  1. slug 匹配优先，与位置无关；
//  2. FIFO 兜底：剩下的 create 与它之后第一个未配对的 start 配对；
//  3. 未配对的 create → `[create, totalTurns)`；
//  4. 未配对的 start  → `[0, start)`。
//
// 窗口按 startTurn 升序返回，保证输出顺序稳定。
func BuildBrainstormWindows(events []TaskEvent, totalTurns int) []Window {
	type entry struct {
		ev  TaskEvent
		idx int
	}
	var creates, starts []entry
	for i, e := range events {
		switch e.Action {
		case "create":
			creates = append(creates, entry{e, i})
		case "start":
			starts = append(starts, entry{e, i})
		}
	}

	usedStart := map[int]bool{}
	usedCreate := map[int]bool{}
	var windows []Window
	counter := 0

	// 第一遍：slug 匹配。
	for _, ci := range creates {
		if ci.ev.Slug == "" {
			continue
		}
		matchIdx := -1
		for si, se := range starts {
			if usedStart[se.idx] {
				continue
			}
			if SlugFromTaskDir(se.ev.TaskDir) == ci.ev.Slug {
				matchIdx = si
				break
			}
		}
		if matchIdx == -1 {
			continue
		}
		se := starts[matchIdx]
		usedStart[se.idx] = true
		usedCreate[ci.idx] = true
		counter++
		pushWindow(&windows, ci.ev.TurnIndex, se.ev.TurnIndex, ci.ev.Slug, counter)
	}

	// 第二遍：FIFO 把剩余 create 与之后的 start 配对。
	for _, ci := range creates {
		if usedCreate[ci.idx] {
			continue
		}
		var paired *entry
		for si := range starts {
			se := &starts[si]
			if !usedStart[se.idx] && se.idx > ci.idx {
				paired = se
				break
			}
		}
		usedCreate[ci.idx] = true
		if paired != nil {
			usedStart[paired.idx] = true
			slug := ci.ev.Slug
			if slug == "" {
				slug = SlugFromTaskDir(paired.ev.TaskDir)
			}
			counter++
			pushWindow(&windows, ci.ev.TurnIndex, paired.ev.TurnIndex, slug, counter)
		} else {
			counter++
			pushWindow(&windows, ci.ev.TurnIndex, totalTurns, ci.ev.Slug, counter)
		}
	}

	// 第三遍：未配对的 start → [0, start)。
	for _, se := range starts {
		if usedStart[se.idx] {
			continue
		}
		counter++
		pushWindow(&windows, 0, se.ev.TurnIndex, SlugFromTaskDir(se.ev.TaskDir), counter)
	}

	sortWindows(windows)
	return windows
}

// pushWindow 丢弃畸形窗口（end < start），而不是产出一个负长度的切片。
func pushWindow(windows *[]Window, startTurn, endTurn int, slug string, counter int) {
	if endTurn < startTurn {
		return
	}
	label := slug
	if label == "" {
		label = "window-" + itoa(counter)
	}
	*windows = append(*windows, Window{Label: label, StartTurn: startTurn, EndTurn: endTurn})
}

func sortWindows(w []Window) {
	// 窗口数量很小（一个会话里 task 切换次数有限），插入排序足够且稳定。
	for i := 1; i < len(w); i++ {
		for j := i; j > 0 && w[j].StartTurn < w[j-1].StartTurn; j-- {
			w[j], w[j-1] = w[j-1], w[j]
		}
	}
}

// itoa 是 strconv.Itoa 的极简替代，避免为一个窗口编号引入 strconv。
func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
