package cli

import (
	"fmt"
	"strings"

	"specrune/internal/channel"
)

// =============================================================================
// post —— 往 forum channel 追加一条结构化话题事件
// =============================================================================

func (a *App) channelPost(args []string) error {
	flags := channelParse(args, "stdin")
	as := flags.flag("as")
	if as == "" {
		return usagef("channel post 需要 --as <agent>")
	}
	if len(flags.positional) < 2 {
		return usagef("channel post <name> <action> 需要 channel 名与动作")
	}
	name, actionRaw := flags.positional[0], flags.positional[1]

	action, err := channel.ParseThreadAction(actionRaw)
	if err != nil {
		return err
	}
	if action == channel.ThreadRename {
		// 改名要走专门的命令：它要校验「不许合并两条时间线」，而 post 这条
		// 路径没有那些校验，从这里放进去等于给了一个能静默毁掉日志的入口。
		return usagef("用 `specrune channel thread rename <channel> <old> <new>` 改名，而不是 `post rename`")
	}
	if !containsPostAction(action) {
		return usagef("Invalid thread action '%s'. Must be one of: %s",
			action, joinPostActions())
	}

	context, err := channel.BuildContextEntries(
		append(flags.multi("context-file"), flags.multi("linked-context-file")...),
		append(flags.multi("context-raw"), flags.multi("linked-context-raw")...),
	)
	if err != nil {
		return err
	}
	text, err := a.optionalText(flags, "", "Empty thread event text")
	if err != nil {
		return err
	}
	addr, err := channelAddr(name, flags)
	if err != nil {
		return err
	}

	event, err := channel.PostThread(channel.PostThreadOptions{
		Address:     addr,
		Mutation:    channelMutation(as, ""),
		Action:      action,
		Thread:      flags.flag("thread"),
		Title:       flags.flag("title"),
		Text:        text,
		Description: flags.flag("description"),
		Status:      flags.flag("status"),
		Labels:      parseCSV(flags.flag("labels")),
		Assignees:   parseCSV(flags.flag("assignees")),
		Summary:     flags.flag("summary"),
		Context:     context,
	})
	if err != nil {
		return err
	}
	return printEventJSON(a.Stdout, event)
}

func containsPostAction(action channel.ThreadAction) bool {
	for _, candidate := range channel.PostThreadActions {
		if candidate == action {
			return true
		}
	}
	return false
}

func joinPostActions() string {
	names := make([]string, 0, len(channel.PostThreadActions))
	for _, action := range channel.PostThreadActions {
		names = append(names, string(action))
	}
	return strings.Join(names, ", ")
}

// =============================================================================
// forum —— 列出 forum channel 的帖子
// =============================================================================

func (a *App) channelForum(args []string) error {
	flags := channelParse(args, "raw")
	if len(flags.positional) == 0 {
		return usagef("channel forum <name> 需要 channel 名")
	}
	name := flags.positional[0]
	addr, err := channelAddr(name, flags)
	if err != nil {
		return err
	}

	states, err := addr.ListForumThreads()
	if err != nil {
		return err
	}
	status := flags.flag("status")
	kept := states[:0]
	for _, state := range states {
		if status != "" && state.Status != status {
			continue
		}
		kept = append(kept, state)
	}
	states = kept

	if flags.bools["raw"] {
		for _, state := range states {
			if err := threadStateJSON(a.Stdout, state); err != nil {
				return err
			}
		}
		return nil
	}
	for _, line := range formatThreadBoard(states) {
		fmt.Fprintln(a.Stdout, line)
	}
	return nil
}

// =============================================================================
// thread —— 查看单个话题，或改名
// =============================================================================

func (a *App) channelThread(args []string) error {
	if len(args) > 0 && args[0] == "rename" {
		return a.channelThreadRename(args[1:])
	}
	flags := channelParse(args, "raw")
	if len(flags.positional) < 2 {
		return usagef("channel thread <name> <thread> 需要 channel 名与话题键")
	}
	name, threadKey := flags.positional[0], flags.positional[1]
	addr, err := channelAddr(name, flags)
	if err != nil {
		return err
	}

	events, err := addr.ShowThread(threadKey)
	if err != nil {
		return err
	}
	if flags.bools["raw"] {
		for _, ev := range events {
			if err := printEventJSON(a.Stdout, ev); err != nil {
				return err
			}
		}
		return nil
	}
	if len(events) == 0 {
		return fmt.Errorf("Thread '%s' not found in channel '%s'", threadKey, name)
	}

	state := channel.ReduceThreads(events)[0]
	fmt.Fprintln(a.Stdout, strings.TrimRight(
		fmt.Sprintf("%s [%s] %s", state.Thread, state.Status, derefStr(state.Title)), " "))
	if state.Description != nil {
		fmt.Fprintf(a.Stdout, "description: %s\n", *state.Description)
	}
	if len(state.Labels) > 0 {
		fmt.Fprintf(a.Stdout, "labels: %s\n", strings.Join(state.Labels, ","))
	}
	if len(state.Assignees) > 0 {
		fmt.Fprintf(a.Stdout, "assignees: %s\n", strings.Join(state.Assignees, ","))
	}
	if state.Summary != nil {
		fmt.Fprintf(a.Stdout, "summary: %s\n", *state.Summary)
	}
	for _, ev := range events {
		fmt.Fprintln(a.Stdout, formatTimelineEvent(ev))
	}
	return nil
}

func (a *App) channelThreadRename(args []string) error {
	flags := channelParse(args)
	as := flags.flag("as")
	if as == "" {
		return usagef("channel thread rename 需要 --as <agent>")
	}
	if len(flags.positional) < 3 {
		return usagef("channel thread rename <name> <old> <new> 需要三个参数")
	}
	name, oldKey, newKey := flags.positional[0], flags.positional[1], flags.positional[2]
	addr, err := channelAddr(name, flags)
	if err != nil {
		return err
	}

	event, err := channel.RenameThread(channel.RenameThreadOptions{
		Address:   addr,
		Mutation:  channelMutation(as, ""),
		Thread:    oldKey,
		NewThread: newKey,
	})
	if err != nil {
		return err
	}
	return printEventJSON(a.Stdout, event)
}

// formatTimelineEvent 把时间线上的一条事件压成一行。
//
// `ts` 到秒、`T` 换成空格：时间线是给人扫的，毫秒与时区在这里只占宽度。
func formatTimelineEvent(ev channel.Event) string {
	ts := ev.TS()
	if len(ts) >= 19 {
		ts = strings.ReplaceAll(ts[:19], "T", " ")
	}
	if ev.Kind() == channel.KindThread {
		text := ""
		if t := ev.Str("text"); t != "" {
			text = " " + t
		}
		return fmt.Sprintf("  %s %s by=%s%s", ts, orQuestion(ev.Str("action")), ev.By(), text)
	}
	return fmt.Sprintf("  %s context-%s by=%s", ts, orQuestion(ev.Str("action")), ev.By())
}

// =============================================================================
// context
// =============================================================================

func (a *App) channelContext(args []string) error {
	if len(args) == 0 {
		return usagef("channel context 需要 add / delete / list 子命令")
	}
	sub, rest := args[0], args[1:]
	switch sub {
	case "add":
		return a.channelContextMutate(rest, true)
	case "delete", "del", "rm":
		return a.channelContextMutate(rest, false)
	case "list", "ls":
		return a.channelContextList(rest)
	default:
		return usagef("未知的 channel context 子命令 %q（用 add / delete / list）", sub)
	}
}

func (a *App) channelContextMutate(args []string, isAdd bool) error {
	// 这里**不**把 `raw` 声明成布尔开关：`--raw <text>` 在这条命令上要接
	// 一个文本参数。声明成布尔会让参数被静默吞掉。
	flags := channelParse(args)
	verb := "add"
	if !isAdd {
		verb = "delete"
	}
	if len(flags.positional) == 0 {
		return usagef("channel context %s <name> 需要 channel 名", verb)
	}
	name := flags.positional[0]

	entries, err := channel.BuildContextEntries(flags.multi("file"), flags.multi("raw"))
	if err != nil {
		return err
	}
	if len(entries) == 0 {
		return fmt.Errorf("Provide at least one --file <abs-path> or --raw <text>")
	}
	addr, err := channelAddr(name, flags)
	if err != nil {
		return err
	}
	mutation := channel.ContextMutation{
		Address:  addr,
		Mutation: channelMutation(flags.flag("as"), ""),
		Context:  entries,
		Thread:   flags.flag("thread"),
	}

	var event channel.Event
	if isAdd {
		if mutation.Thread != "" {
			event, err = channel.AddThreadContext(mutation)
		} else {
			event, err = channel.AddChannelContext(mutation)
		}
	} else {
		if mutation.Thread != "" {
			event, err = channel.DeleteThreadContext(mutation)
		} else {
			event, err = channel.DeleteChannelContext(mutation)
		}
	}
	if err != nil {
		return err
	}
	return printEventJSON(a.Stdout, event)
}

func (a *App) channelContextList(args []string) error {
	flags := channelParse(args, "raw")
	if len(flags.positional) == 0 {
		return usagef("channel context list <name> 需要 channel 名")
	}
	name := flags.positional[0]
	addr, err := channelAddr(name, flags)
	if err != nil {
		return err
	}

	var entries []channel.ContextEntry
	if thread := flags.flag("thread"); thread != "" {
		entries, err = addr.ListThreadContext(thread)
	} else {
		entries, err = addr.ListContext()
	}
	if err != nil {
		return err
	}

	if flags.bools["raw"] {
		for _, entry := range entries {
			if err := printEventJSON(a.Stdout, channel.Event{
				"type": entry.Type, "path": entry.Path, "text": entry.Text,
			}); err != nil {
				return err
			}
		}
		return nil
	}
	if len(entries) == 0 {
		fmt.Fprintln(a.Stdout, "(no context)")
		return nil
	}
	for _, entry := range entries {
		if entry.Type == "file" {
			fmt.Fprintf(a.Stdout, "file %s\n", entry.Path)
			continue
		}
		oneLine := strings.TrimSpace(whitespaceRunRe.ReplaceAllString(entry.Text, " "))
		display := truncStr(oneLine, 201)
		fmt.Fprintf(a.Stdout, "raw  %s\n", display)
	}
	return nil
}

// =============================================================================
// title
// =============================================================================

func (a *App) channelTitle(args []string) error {
	if len(args) == 0 {
		return usagef("channel title 需要 set / clear 子命令")
	}
	sub, rest := args[0], args[1:]
	switch sub {
	case "set":
		return a.channelTitleSet(rest)
	case "clear":
		return a.channelTitleClear(rest)
	default:
		return usagef("未知的 channel title 子命令 %q（用 set / clear）", sub)
	}
}

func (a *App) channelTitleSet(args []string) error {
	flags := channelParse(args)
	if len(flags.positional) == 0 {
		return usagef("channel title set <name> 需要 channel 名")
	}
	name := flags.positional[0]
	title := flags.flag("title")
	if title == "" {
		return usagef("channel title set 需要 --title <text>")
	}
	addr, err := channelAddr(name, flags)
	if err != nil {
		return err
	}
	event, err := channel.SetChannelTitle(addr, channelMutation(flags.flag("as"), ""), title)
	if err != nil {
		return err
	}
	return printEventJSON(a.Stdout, event)
}

func (a *App) channelTitleClear(args []string) error {
	flags := channelParse(args)
	if len(flags.positional) == 0 {
		return usagef("channel title clear <name> 需要 channel 名")
	}
	name := flags.positional[0]
	addr, err := channelAddr(name, flags)
	if err != nil {
		return err
	}
	event, err := channel.ClearChannelTitle(addr, channelMutation(flags.flag("as"), ""))
	if err != nil {
		return err
	}
	return printEventJSON(a.Stdout, event)
}
