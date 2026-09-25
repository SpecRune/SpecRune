package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"specrune/internal/channel"
)

// =============================================================================
// 分派
// =============================================================================

// cmdChannel 实现 `specrune channel` 一族命令。
//
// 与其余命令不同，channel **不走守护进程**，直接读写
// `$TRELLIS_CHANNEL_ROOT/<project>/<channel>/events.jsonl`。这条看起来像
// 「绕过架构」的路径其实是被格式逼出来的：channel 存储是多个进程（多个
// Agent 会话、各自派发的 worker）**同时**追加的共享日志，而互斥是由
// O_EXCL 文件锁在文件系统上完成的。把它搬到守护进程里，就等于给一个
// 已经正确的跨进程协议再加一层单点。
//
// 另外，`--scope global` 与 `--cwd` 让同一条命令可以操作别的项目桶，那种
// 跨项目寻址对「当前项目」的守护进程是不成立的。
func (a *App) cmdChannel(args []string) error {
	if len(args) == 0 {
		a.channelHelp()
		return nil
	}
	sub, rest := args[0], args[1:]
	switch sub {
	case "help", "-h", "--help":
		a.channelHelp()
		return nil

	case "create":
		return a.channelCreate(rest)
	case "send":
		return a.channelSend(rest)
	case "wait":
		return a.channelWait(rest)
	case "interrupt":
		return a.channelInterrupt(rest)
	case "spawn":
		return a.channelSpawn(rest)
	case "run":
		return a.channelRun(rest)
	case "rm", "remove":
		return a.channelRemove(rest)
	case "prune":
		return a.channelPrune(rest)
	case "list", "ls":
		return a.channelList(rest)
	case "messages", "msg":
		return a.channelMessages(rest)
	case "kill":
		return a.channelKill(rest)

	case "post":
		return a.channelPost(rest)
	case "forum":
		return a.channelForum(rest)
	case "thread":
		return a.channelThread(rest)
	case "context":
		return a.channelContext(rest)
	case "title":
		return a.channelTitle(rest)

	case "__supervisor":
		return a.channelSupervisor(rest)
	case "__parse-trace":
		return a.channelParseTrace(rest)

	default:
		return usagef("未知的 channel 子命令 %q（可用: %s，或用 `specrune channel help` 看用法）",
			sub, strings.Join(channelSubcommands, " "))
	}
}

// channelSubcommands 是 channel 子命令清单（帮助与一致性测试共用）。
// 双下划线开头的开发期命令不进本表：它们不面向用户，也不该被资产文档引用。
var channelSubcommands = []string{
	"create", "send", "wait", "interrupt", "spawn", "run", "rm", "prune",
	"list", "messages", "kill", "post", "forum", "thread", "context", "title",
}

// =============================================================================
// 公共参数
// =============================================================================

// channelParse 解析参数，并总是把 `--json` 之类全局开关算作布尔。
//
// 布尔开关必须**逐子命令**声明而不是拉一张全局表：`--raw` 在 `messages`
// 里是开关，在 `context add` 里却要接一个文本参数。用一张合成表会让
// `context add --raw "..."` 把文本吞掉当成布尔，参数悄悄消失。
func channelParse(args []string, bools ...string) *argSet {
	return parseArgs(args, append([]string{"json"}, bools...)...)
}

// channelAddr 从命令行参数里取出定位信息。
func channelAddr(name string, flags *argSet) (channel.Address, error) {
	scope, err := channel.ParseScope(flags.flag("scope"))
	if err != nil {
		return channel.Address{}, err
	}
	return channel.Address{
		Channel: name,
		Scope:   scope,
		Cwd:     flags.flag("cwd"),
	}, nil
}

// parseCSV 解析逗号分隔列表。
//
// 空串与「全是逗号」都返回 nil——上游的 `parseCsv` 就是这样，而下游的
// `?? undefined` 依赖这个区别来决定「要不要写这个字段」。
func parseCSV(value string) []string {
	if value == "" {
		return nil
	}
	var out []string
	for _, part := range strings.Split(value, ",") {
		if t := strings.TrimSpace(part); t != "" {
			out = append(out, t)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

var durationRe = regexp.MustCompile(`^(\d+)(ms|s|m|h)?$`)

// parseDuration 解析 `30s` / `2m` / `1h` / `500ms`。
//
// 默认单位是秒（`30` == `30s`）。这个默认值在语言里是含糊的，但在命令行
// 上不是：`--timeout 30` 是本命令唯一自然的读法。
func parseDuration(s string) (time.Duration, bool, error) {
	if strings.TrimSpace(s) == "" {
		return 0, false, nil
	}
	m := durationRe.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil {
		return 0, false, fmt.Errorf("Invalid duration: %s (use Ns / Nm / Nh / Nms)", s)
	}
	n, err := strconv.ParseInt(m[1], 10, 64)
	if err != nil {
		return 0, false, fmt.Errorf("Invalid duration: %s", s)
	}
	unit := m[2]
	if unit == "" {
		unit = "s"
	}
	var mult time.Duration
	switch unit {
	case "ms":
		mult = time.Millisecond
	case "s":
		mult = time.Second
	case "m":
		mult = time.Minute
	case "h":
		mult = time.Hour
	}
	return time.Duration(n) * mult, true, nil
}

// resolveTextBody 按「位置参数 → --text → --text-file → --stdin」取出正文。
//
// 空串会**穿透**到下一个来源：`--text ""` 在 shell 里通常是变量展开成空的
// 结果，把它当成「用户就是要发一条空消息」既反直觉又没法撤销。
func (a *App) resolveTextBody(flags *argSet, positional string) (string, bool, error) {
	if positional != "" {
		return positional, true, nil
	}
	// `--message` / `--message-file` 是 `--text` / `--text-file` 的别名：`run`
	// 这条命令里「提示词」叫 message，而其余命令里叫 text。两组名字都接，
	// 免得调用方记住某一条命令用的是哪个。
	if text := flags.flag("text", "message"); text != "" {
		return text, true, nil
	}
	if path := flags.flag("text-file", "message-file"); path != "" {
		data, err := os.ReadFile(path)
		if err != nil {
			return "", false, fmt.Errorf("读取 %s: %w", path, err)
		}
		return string(data), true, nil
	}
	if flags.bools["stdin"] {
		data, err := io.ReadAll(a.Stdin)
		if err != nil {
			return "", false, fmt.Errorf("读取 stdin: %w", err)
		}
		return string(data), true, nil
	}
	return "", false, nil
}

// requireText 取出正文并去掉尾部空白；缺失或去空白后为空都报错。
func (a *App) requireText(flags *argSet, positional, missingMsg, emptyMsg string) (string, error) {
	raw, ok, err := a.resolveTextBody(flags, positional)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", fmt.Errorf("%s", missingMsg)
	}
	text := jsTrimEnd(raw)
	if text == "" {
		return "", fmt.Errorf("%s", emptyMsg)
	}
	return text, nil
}

// optionalText 与 requireText 相同，但「没给」是合法的——返回空串。
//
// 空串在这里不区分「没给」和「给了空」：`post`/`run` 这些命令里两者都等于
// 「这次不带正文」，而正文是可选字段。
func (a *App) optionalText(flags *argSet, positional, emptyMsg string) (string, error) {
	raw, ok, err := a.resolveTextBody(flags, positional)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", nil
	}
	text := jsTrimEnd(raw)
	if text == "" {
		return "", fmt.Errorf("%s", emptyMsg)
	}
	return text, nil
}

// channelMutation 是 CLI 写入事件时统一的公共字段。
func channelMutation(by string, idempotencyKey string) channel.Mutation {
	if by == "" {
		by = "main"
	}
	return channel.Mutation{By: by, Origin: channel.OriginCLI, IdempotencyKey: idempotencyKey}
}

// =============================================================================
// create
// =============================================================================

func (a *App) channelCreate(args []string) error {
	flags := channelParse(args, "force", "ephemeral")
	if len(flags.positional) == 0 {
		return usagef("channel create <name> 需要 channel 名")
	}
	name := flags.positional[0]

	addr, err := channelAddr(name, flags)
	if err != nil {
		return err
	}
	scope, err := channel.ParseScope(flags.flag("scope"))
	if err != nil {
		return err
	}
	// create 是唯一把「没给 scope」当 project 的命令：新建必须落在某处，
	// 而 project 桶是最不意外的那个。
	if scope == "" {
		scope = channel.ScopeProject
	}
	addr.Scope = scope

	channelType, err := channel.ParseType(flags.flag("type"))
	if err != nil {
		return err
	}
	context, err := channel.BuildContextEntries(
		append(flags.multi("context-file"), flags.multi("linked-context-file")...),
		append(flags.multi("context-raw"), flags.multi("linked-context-raw")...),
	)
	if err != nil {
		return err
	}

	event, err := channel.CreateChannel(channel.CreateOptions{
		Address:     addr,
		Mutation:    channelMutation(flags.flag("by"), ""),
		Type:        channelType,
		Task:        flags.flag("task"),
		Project:     flags.flag("project"),
		Labels:      parseCSV(flags.flag("labels")),
		Description: flags.flag("description"),
		Context:     context,
		Ephemeral:   flags.bools["ephemeral"],
		Force:       flags.bools["force"],
	})
	if err != nil {
		return err
	}

	// 输出里的目录由「为新建而解析」算出，而不是回读事件：事件里没有目录，
	// 而 Force 路径会重建目录，回读容易拿到用户没想到的位置。
	ref, err := channel.ResolveRefForCreate(name, channel.ResolveOptions{Scope: scope, Cwd: addr.Cwd})
	if err != nil {
		return err
	}
	_ = event
	fmt.Fprintf(a.Stdout, "Created channel '%s' (%s) at %s\n", name, channelType, ref.Dir)
	if flags.bools["ephemeral"] {
		fmt.Fprintln(a.Stderr,
			"ephemeral channel is hidden from `channel list`; use `channel list --all` or `channel prune --ephemeral`")
	}
	return nil
}

// =============================================================================
// send
// =============================================================================

func (a *App) channelSend(args []string) error {
	flags := channelParse(args, "stdin")
	as := flags.flag("as")
	if as == "" {
		return usagef("channel send 需要 --as <agent>")
	}
	if len(flags.positional) == 0 {
		return usagef("channel send <name> 需要 channel 名")
	}
	name := flags.positional[0]
	// `send <name> [text]`：正文既可以当位置参数给，也可以走 --text /
	// --text-file / --stdin。可重复的位置参数要用 `--` 隔开。
	inline := ""
	if len(flags.positional) > 1 {
		inline = flags.positional[1]
	}

	text, err := a.requireText(flags, inline,
		"No text provided (use <text> arg, --stdin, or --text-file)",
		"Empty message")
	if err != nil {
		return err
	}
	addr, err := channelAddr(name, flags)
	if err != nil {
		return err
	}
	mode, err := channel.ParseDeliveryMode(flags.flag("delivery-mode", "delivery"))
	if err != nil {
		return err
	}

	event, err := channel.SendMessage(channel.SendOptions{
		Address:      addr,
		Mutation:     channelMutation(as, flags.flag("idempotency-key")),
		Text:         text,
		To:           parseCSV(flags.flag("to")),
		DeliveryMode: mode,
	})
	if err != nil {
		return err
	}
	// 无条件打印事件 JSON：send 的主要调用方是脚本与另一个 Agent 的钩子，
	// 它们要拿 seq / ts 去对账，而不是给人看。
	return printEventJSON(a.Stdout, event)
}

// =============================================================================
// list
// =============================================================================

// channelSummary 是 `channel list` 的一行。
type channelSummary struct {
	Name          string  `json:"name"`
	Project       string  `json:"project"`
	CreatedAt     *string `json:"createdAt,omitempty"`
	Task          *string `json:"task,omitempty"`
	WorkersAlive  int     `json:"workersAlive"`
	WorkersTotal  int     `json:"workersTotal"`
	LastEventTS   *string `json:"lastEventTs,omitempty"`
	LastEventKind *string `json:"lastEventKind,omitempty"`
	TotalEvents   int     `json:"totalEvents"`
	Ephemeral     bool    `json:"ephemeral"`
	Type          string  `json:"type"`
	Description   *string `json:"description,omitempty"`
}

func (a *App) channelList(args []string) error {
	flags := channelParse(args, "all", "all-projects")
	scope, err := channel.ParseScope(flags.flag("scope"))
	if err != nil {
		return err
	}

	channel.MigrateLegacyChannels()

	var projects []string
	switch {
	case scope == channel.ScopeGlobal:
		projects = []string{channel.GlobalProjectKey}
	case flags.bools["all-projects"]:
		projects = channel.ListProjects()
	default:
		projects = []string{channel.CurrentProjectKey()}
	}

	var summaries []channelSummary
	for _, project := range projects {
		for _, name := range channel.ListChannelNamesInProject(project) {
			if s, ok := summarizeChannel(name, project); ok {
				summaries = append(summaries, s)
			}
		}
	}

	if filter := flags.flag("project"); filter != "" {
		kept := make([]channelSummary, 0, len(summaries))
		for _, s := range summaries {
			if s.Task != nil && strings.Contains(*s.Task, filter) {
				kept = append(kept, s)
			}
		}
		summaries = kept
	}

	// 默认隐藏 ephemeral channel：一次性的 CR / 头脑风暴会话会把默认列表
	// 淹掉，而它们本来就只该在那一次会话里被看见。
	hidden := 0
	if !flags.bools["all"] {
		kept := make([]channelSummary, 0, len(summaries))
		for _, s := range summaries {
			if s.Ephemeral {
				hidden++
				continue
			}
			kept = append(kept, s)
		}
		summaries = kept
	}

	sort.SliceStable(summaries, func(i, j int) bool {
		return derefStr(summaries[j].LastEventTS) < derefStr(summaries[i].LastEventTS)
	})

	if flags.bools["json"] {
		if summaries == nil {
			summaries = []channelSummary{}
		}
		return a.printJSON(summaries)
	}

	if len(summaries) == 0 {
		fmt.Fprintln(a.Stdout, "(no channels match)")
		printEphemeralHidden(a.Stdout, hidden)
		return nil
	}

	fmt.Fprintf(a.Stdout, "%s  %s  %s  %s  %s  %s  %s\n",
		padRight("NAME", 24), padRight("WORKERS", 9), padRight("EVENTS", 7),
		padRight("LAST", 19), padRight("KIND", 9), padRight("TYPE", 7), "TASK")
	for _, s := range summaries {
		displayName := s.Name
		if s.Ephemeral {
			displayName += " *"
		}
		workers := "-"
		if s.WorkersTotal > 0 {
			workers = fmt.Sprintf("%d/%d", s.WorkersAlive, s.WorkersTotal)
		}
		last := "-"
		if s.LastEventTS != nil {
			last = strings.ReplaceAll(truncStr(*s.LastEventTS, 19), "T", " ")
		}
		kind := "-"
		if s.LastEventKind != nil {
			kind = *s.LastEventKind
		}
		// task 兜底到 description：一个没关联 task 的 channel 只有描述能说明
		// 它是干嘛的，留空会让表格里出现一排没有意义的行。
		task := "-"
		if s.Task != nil {
			task = *s.Task
		} else if s.Description != nil {
			task = *s.Description
		}
		fmt.Fprintf(a.Stdout, "%s  %s  %s  %s  %s  %s  %s\n",
			padRight(truncStr(displayName, 24), 24),
			padRight(workers, 9),
			padRight(strconv.Itoa(s.TotalEvents), 7),
			padRight(last, 19),
			padRight(kind, 9),
			padRight(s.Type, 7),
			task)
	}
	if hidden > 0 {
		fmt.Fprintln(a.Stdout)
		printEphemeralHidden(a.Stdout, hidden)
	}
	return nil
}

func printEphemeralHidden(w io.Writer, hidden int) {
	if hidden == 0 {
		return
	}
	fmt.Fprintf(w, "(%d ephemeral %s hidden — use --all to show)\n",
		hidden, plural(hidden, "channel", "channels"))
}

// summarizeChannel 读一遍事件日志，投影出列表所需的一行。
//
// 这里**全量读**一个 channel 的事件。听起来不可接受，但 channel 不会自动
// 轮转，最坏也就几 MB，而列表页需要在每个 channel 上算「元数据 + worker
// 计数」——把这件事拆成增量视图要付出的复杂度（缓存失效、跨进程同步）
// 远超读几 MB 的代价。
func summarizeChannel(name, project string) (channelSummary, bool) {
	dir, err := channel.ChannelDir(name, project)
	if err != nil {
		return channelSummary{}, false
	}
	eventsPath := filepath.Join(dir, "events.jsonl")
	if !fileExistsAt(eventsPath) {
		return channelSummary{}, false
	}

	events, err := channel.ReadEvents(channel.Ref{Name: name, Project: project, Dir: dir}, nil)
	if err != nil && len(events) == 0 {
		return channelSummary{}, false
	}
	total, _, _ := scanFileLines(eventsPath)

	out := channelSummary{Name: name, Project: project, TotalEvents: total}
	if len(events) > 0 {
		// createdAt / task / ephemeral 只认**第一条且是 create** 的事件：一条
		// 被截断或迁移坏了的日志不该让列表显示出半个 create 的字段。
		first := events[0]
		if channel.IsCreateEvent(first) {
			if ts, ok := first.StrOK("ts"); ok {
				out.CreatedAt = &ts
			}
			if task, ok := first.StrOK("task"); ok {
				out.Task = &task
			}
			out.Ephemeral = first.Bool("ephemeral")
		}
		last := events[len(events)-1]
		if ts, ok := last.StrOK("ts"); ok {
			out.LastEventTS = &ts
		}
		kind := string(last.Kind())
		out.LastEventKind = &kind
	}

	meta := channel.ReduceChannelMetadata(events)
	out.Type = string(meta.Type)
	if meta.Title != nil {
		out.Description = meta.Title
	} else if meta.Description != nil {
		out.Description = meta.Description
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		return out, true
	}
	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), ".pid") {
			continue
		}
		out.WorkersTotal++
		if pid, ok := channel.ReadPidFile(filepath.Join(dir, entry.Name())); ok && channel.PidAlive(pid) {
			out.WorkersAlive++
		}
	}
	return out, true
}

// =============================================================================
// messages
// =============================================================================

func (a *App) channelMessages(args []string) error {
	flags := channelParse(args, "raw", "follow", "no-progress")
	if len(flags.positional) == 0 {
		return usagef("channel messages <name> 需要 channel 名")
	}
	name := flags.positional[0]
	addr, err := channelAddr(name, flags)
	if err != nil {
		return err
	}

	kind, err := channel.ParseKind(flags.flag("kind"))
	if err != nil {
		return err
	}
	var kinds []channel.EventKind
	if kind != "" {
		kinds = []channel.EventKind{kind}
	}
	var threadFilter *string
	if v := flags.flag("thread"); v != "" {
		key, err := channel.NormalizeThreadKey(v)
		if err != nil {
			return err
		}
		threadFilter = &key
	}
	var actionFilter *channel.ThreadAction
	if v := flags.flag("action"); v != "" {
		action, err := channel.ParseThreadAction(v)
		if err != nil {
			return err
		}
		actionFilter = &action
	}

	ref, err := addr.Resolve()
	if err != nil {
		return err
	}
	if !fileExistsAt(ref.EventsPath()) {
		return fmt.Errorf("Channel '%s' not found at %s", name, ref.EventsPath())
	}

	all, err := channel.ReadEvents(ref, nil)
	if err != nil {
		return err
	}
	meta := channel.ReduceChannelMetadata(all)
	if meta.Type != channel.TypeForum && (threadFilter != nil || actionFilter != nil) {
		return fmt.Errorf(
			"Channel '%s' is type 'chat'. --thread/--action require a forum channel.", name)
	}

	filter := channel.EventFilter{
		Kind:                 kinds,
		From:                 parseCSV(flags.flag("from")),
		To:                   flags.flag("to"),
		Thread:               threadFilter,
		Action:               actionFilter,
		IncludeProgress:      !flags.bools["no-progress"],
		IncludeNonMeaningful: true,
	}

	since := int64(-1)
	if v := flags.flag("since"); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			return usagef("--since 需要整数，得到 %q", v)
		}
		since = n
	}

	var view []channel.Event
	for _, ev := range all {
		if since >= 0 && int64(ev.SeqOr0()) <= since {
			continue
		}
		if channel.MatchesEventFilter(ev, filter) {
			view = append(view, ev)
		}
	}

	if v := flags.flag("last"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			return usagef("--last 需要非负整数，得到 %q", v)
		}
		if len(view) > n {
			view = view[len(view)-n:]
		}
	}

	raw := flags.bools["raw"]
	// 不带任何过滤地看一个 forum channel 时，用户想看的几乎总是「有哪些
	// 帖子」，而不是几百条 append 事件。给一块看板，并说明怎么下钻。
	threadBoard := !raw && meta.Type == channel.TypeForum && threadFilter == nil &&
		kind == "" && actionFilter == nil &&
		flags.flag("from") == "" && flags.flag("to") == ""

	if threadBoard {
		fmt.Fprintln(a.Stdout,
			"Forum channel: showing threads. Use --thread <key> for timeline, --raw for event log.")
		for _, line := range formatThreadBoard(channel.ReduceThreads(all)) {
			fmt.Fprintln(a.Stdout, line)
		}
	} else {
		for _, ev := range view {
			if err := a.printChannelEvent(ev, raw); err != nil {
				return err
			}
		}
	}

	if !flags.bools["follow"] {
		return nil
	}
	signalCh := make(chan struct{})
	cleanup := notifyInterrupt(signalCh)
	defer cleanup()
	return channel.WatchEvents(ref, filter, channel.WatchOptions{Signal: signalCh},
		func(ev channel.Event) bool {
			if since >= 0 && int64(ev.SeqOr0()) <= since {
				return true
			}
			_ = a.printChannelEvent(ev, raw)
			return true
		})
}

// notifyInterrupt 把 Ctrl-C 转成 watch 的停止信号。
//
// 用信号而不是直接 os.Exit：watch 的退出路径要删掉 fsnotify 的监视、把
// inotify 句柄还回去。直接退出在 Linux 上会把那些句柄留给内核回收，
// 连续几次就会撞到上限。
func notifyInterrupt(stop chan struct{}) func() {
	sig := make(chan os.Signal, 1)
	closed := make(chan struct{})
	signal.Notify(sig, os.Interrupt)
	go func() {
		select {
		case <-sig:
			close(stop)
		case <-closed:
		}
	}()
	return func() {
		signal.Stop(sig)
		close(closed)
	}
}

// =============================================================================
// wait
// =============================================================================

// WaitTimeoutExitCode 是 `channel wait` 超时的退出码（沿用 GNU timeout 的约定）。
const WaitTimeoutExitCode = 124

func (a *App) channelWait(args []string) error {
	flags := channelParse(args, "include-progress", "all")
	as := flags.flag("as")
	if as == "" {
		return usagef("channel wait 需要 --as <agent>")
	}
	if len(flags.positional) == 0 {
		return usagef("channel wait <name> 需要 channel 名")
	}
	name := flags.positional[0]
	addr, err := channelAddr(name, flags)
	if err != nil {
		return err
	}

	fromList := parseCSV(flags.flag("from"))
	if flags.bools["all"] && len(fromList) == 0 {
		return fmt.Errorf("--all requires --from <a,b,...>")
	}

	kinds, err := channel.ParseKinds(flags.flag("kind"))
	if err != nil {
		return err
	}
	var threadFilter *string
	if v := flags.flag("thread"); v != "" {
		key, err := channel.NormalizeThreadKey(v)
		if err != nil {
			return err
		}
		threadFilter = &key
	}
	var actionFilter *channel.ThreadAction
	if v := flags.flag("action"); v != "" {
		action, err := channel.ParseThreadAction(v)
		if err != nil {
			return err
		}
		actionFilter = &action
	}

	// 默认 `to` 是等待者自己：广播消息对它可见，定向消息只有指向它的可见。
	// 这条默认值让 `wait --as builder` 不必附带任何过滤就能等到「该我做活了」。
	to := flags.flag("to")
	if to == "" {
		to = as
	}

	filter := channel.EventFilter{
		Self:            as,
		From:            fromList,
		Kind:            kinds,
		To:              to,
		Thread:          threadFilter,
		Action:          actionFilter,
		IncludeProgress: flags.bools["include-progress"],
	}

	timeout, hasTimeout, err := parseDuration(flags.flag("timeout"))
	if err != nil {
		return err
	}

	stop := make(chan struct{})
	if hasTimeout {
		timer := time.AfterFunc(timeout, func() { close(stop) })
		defer timer.Stop()
	}

	pending := map[string]bool{}
	for _, f := range fromList {
		pending[f] = true
	}
	satisfied := false

	ref, err := addr.Resolve()
	if err != nil {
		return err
	}
	// 默认从文件尾开始：一个「等我下一件事」的等待不该被上一轮已经落盘的
	// done 立刻解开。
	err = channel.WatchEvents(ref, filter, channel.WatchOptions{Signal: stop},
		func(ev channel.Event) bool {
			_ = printEventJSON(a.Stdout, ev)
			if !flags.bools["all"] {
				satisfied = true
				return false
			}
			delete(pending, ev.By())
			if len(pending) == 0 {
				satisfied = true
				return false
			}
			return true
		})
	if err != nil {
		return err
	}
	if satisfied {
		return nil
	}
	// 走到这里就是超时（或信号）。把还没等到的对象报出来——只说「超时」
	// 会让调用方不得不自己回推是哪个 Agent 没交卷。
	if flags.bools["all"] && len(pending) > 0 {
		fmt.Fprintf(a.Stderr, "timeout: still waiting on %s\n", strings.Join(sortedKeys(pending), ","))
	}
	return &silentExit{code: WaitTimeoutExitCode}
}

// =============================================================================
// 小工具
// =============================================================================

// printEventJSON 按「一行一个紧凑 JSON 对象」打印事件。
//
// 用 json.Marshal 而不是 Encoder：Encoder 会给每一行补换行，而下面还要
// 自己加；更重要的是这里必须**关掉 HTML 转义**，否则 `<` 会变成 `\u003c`，
// 与上游写进日志的字节不一致。
func printEventJSON(w io.Writer, ev channel.Event) error {
	line, err := json.Marshal(ev)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(w, string(line))
	return err
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func derefStr(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// fileExistsAt 判断一个路径是不是一个已存在的非目录文件。
func fileExistsAt(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}
