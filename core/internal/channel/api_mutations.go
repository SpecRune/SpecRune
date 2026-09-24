package channel

import (
	"fmt"
	"strconv"
	"time"
)

// PostThreadActions 是 postThread 允许的动作。
//
// 注意这里**不含** rename：改名要额外校验（不许覆盖、不许自己改自己），
// 走的是 RenameThread。把它混进这个集合会得到一个「看起来能用但会静默合并
// 两条时间线」的命令。
var PostThreadActions = []ThreadAction{
	ThreadOpened, ThreadComment, ThreadStatus, ThreadLabels,
	ThreadAssignees, ThreadSummary, ThreadProcessed,
}

// PostThreadOptions 是 postThread 的参数。
type PostThreadOptions struct {
	Address
	Mutation

	Action      ThreadAction
	Thread      string
	Title       string
	Text        string
	Description string
	Status      string
	Labels      []string
	Assignees   []string
	Summary     string
	Context     []ContextEntry
}

// PostThread 追加一条结构化的话题事件。
//
// channel 不是 forum、动作非法、或非 opened 动作缺 thread 键时报错。
func PostThread(opts PostThreadOptions) (Event, error) {
	ref, err := opts.Address.Resolve()
	if err != nil {
		return nil, err
	}
	if !containsThreadAction(PostThreadActions, opts.Action) {
		return nil, fmt.Errorf("Invalid thread action '%s'. Must be one of: %s",
			opts.Action, joinPostThreadActions())
	}
	if _, err := ReadForumChannelEvents(ref, "post"); err != nil {
		return nil, err
	}
	thread, err := resolveThreadKey(opts.Action, opts.Thread)
	if err != nil {
		return nil, err
	}

	p := Partial{
		"kind":   string(KindThread),
		"by":     opts.By,
		"action": string(opts.Action),
		"thread": thread,
	}
	if opts.Title != "" {
		p["title"] = opts.Title
	}
	if opts.Text != "" {
		p["text"] = opts.Text
	}
	if opts.Description != "" {
		p["description"] = opts.Description
	}
	if opts.Status != "" {
		p["status"] = opts.Status
	}
	if opts.Labels != nil {
		p["labels"] = opts.Labels
	}
	if opts.Assignees != nil {
		p["assignees"] = opts.Assignees
	}
	if opts.Summary != "" {
		p["summary"] = opts.Summary
	}
	if len(opts.Context) > 0 {
		p["context"] = opts.Context
	}
	opts.Mutation.applyTo(p)
	return AppendEvent(ref, p)
}

// resolveThreadKey 决定这次事件挂在哪个话题上。
//
// `opened` 可以不给键——那时生成一个基于当前毫秒的 36 进制短键。用时间戳
// 而不是随机数是有意的：同一毫秒内开两个话题会撞键，但那种调用在同一台机器
// 上本来就串行，而可读的短键让人在日志里能一眼对上是哪一批。
func resolveThreadKey(action ThreadAction, value string) (string, error) {
	if value != "" {
		return NormalizeThreadKey(value)
	}
	if action == ThreadOpened {
		return "thread-" + strconv.FormatInt(time.Now().UnixMilli(), 36), nil
	}
	return "", fmt.Errorf("--thread is required unless action is 'opened'")
}

// RenameThreadOptions 是 renameThread 的参数。
type RenameThreadOptions struct {
	Address
	Mutation

	Thread    string
	NewThread string
}

// RenameThread 给话题改名。
//
// 写入一条 `kind:"thread", action:"rename"` 事件，后续的 reducer 靠它压平
// 别名链。**不改写历史事件**：把旧事件里的 thread 键直接改掉会让日志不再
// 是「append-only 的事实记录」，而改名本身恰恰是一条需要被记住的事实。
func RenameThread(opts RenameThreadOptions) (Event, error) {
	ref, err := opts.Address.Resolve()
	if err != nil {
		return nil, err
	}
	events, err := ReadForumChannelEvents(ref, "thread rename")
	if err != nil {
		return nil, err
	}
	oldKey, err := NormalizeThreadKey(opts.Thread)
	if err != nil {
		return nil, err
	}
	newKey, err := NormalizeThreadKey(opts.NewThread)
	if err != nil {
		return nil, err
	}
	if oldKey == newKey {
		return nil, fmt.Errorf("Old and new thread keys are identical")
	}

	// 拒绝会静默合并两条时间线的改名。
	resolver := BuildThreadAliasResolver(events)
	oldCurrent := resolver.Resolve(oldKey)
	currentTarget := resolver.Resolve(newKey)
	knownKeys := map[string]bool{}
	for _, ev := range events {
		if IsThreadEvent(ev) {
			knownKeys[resolver.Resolve(ev.Str("thread"))] = true
		}
	}
	if !knownKeys[oldCurrent] {
		return nil, fmt.Errorf("Thread '%s' not found in channel '%s'.", oldKey, opts.Channel)
	}
	if knownKeys[currentTarget] && currentTarget != oldCurrent {
		return nil, fmt.Errorf(
			"Thread '%s' already exists in channel '%s'. Refusing to merge two timelines.",
			newKey, opts.Channel)
	}

	p := Partial{
		"kind":      string(KindThread),
		"by":        opts.By,
		"action":    string(ThreadRename),
		"thread":    oldKey,
		"newThread": newKey,
	}
	opts.Mutation.applyTo(p)
	return AppendEvent(ref, p)
}

// =============================================================================
// context
// =============================================================================

// ContextMutation 是 channel / thread 级 context 增删的参数。
type ContextMutation struct {
	Address
	Mutation

	Context []ContextEntry
	// Thread 非空时操作挂在话题上而不是 channel 上。
	Thread string
}

func (c ContextMutation) appendContextEvent(ref Ref, action ContextAction, target ContextTarget, thread string) (Event, error) {
	if len(c.Context) == 0 {
		return nil, fmt.Errorf("context must contain at least one entry")
	}
	p := Partial{
		"kind":    string(KindContext),
		"by":      c.By,
		"target":  string(target),
		"action":  string(action),
		"context": c.Context,
	}
	if thread != "" {
		p["thread"] = thread
	}
	c.Mutation.applyTo(p)
	return AppendEvent(ref, p)
}

// AddChannelContext 给 channel 挂上下文。
func AddChannelContext(opts ContextMutation) (Event, error) {
	ref, err := opts.Address.Resolve()
	if err != nil {
		return nil, err
	}
	return opts.appendContextEvent(ref, ContextAdd, TargetChannel, "")
}

// DeleteChannelContext 摘掉 channel 上的上下文。
func DeleteChannelContext(opts ContextMutation) (Event, error) {
	ref, err := opts.Address.Resolve()
	if err != nil {
		return nil, err
	}
	return opts.appendContextEvent(ref, ContextDelete, TargetChannel, "")
}

// AddThreadContext 给话题挂上下文。
func AddThreadContext(opts ContextMutation) (Event, error) {
	ref, err := opts.Address.Resolve()
	if err != nil {
		return nil, err
	}
	thread, err := NormalizeThreadKey(opts.Thread)
	if err != nil {
		return nil, err
	}
	events, err := ReadForumChannelEvents(ref, "context add")
	if err != nil {
		return nil, err
	}
	if err := assertKnownThread(ReduceThreads(events), thread, opts.Channel); err != nil {
		return nil, err
	}
	return opts.appendContextEvent(ref, ContextAdd, TargetThread, thread)
}

// DeleteThreadContext 摘掉话题上的上下文。
func DeleteThreadContext(opts ContextMutation) (Event, error) {
	ref, err := opts.Address.Resolve()
	if err != nil {
		return nil, err
	}
	thread, err := NormalizeThreadKey(opts.Thread)
	if err != nil {
		return nil, err
	}
	events, err := ReadForumChannelEvents(ref, "context delete")
	if err != nil {
		return nil, err
	}
	if err := assertKnownThread(ReduceThreads(events), thread, opts.Channel); err != nil {
		return nil, err
	}
	return opts.appendContextEvent(ref, ContextDelete, TargetThread, thread)
}

func assertKnownThread(states []ThreadState, thread, channel string) error {
	for _, state := range states {
		if state.Thread == thread || containsString(state.Aliases, thread) {
			return nil
		}
	}
	return fmt.Errorf("Thread '%s' not found in channel '%s'.", thread, channel)
}

// =============================================================================
// title
// =============================================================================

// SetChannelTitle 设置 channel 标题。
func SetChannelTitle(a Address, m Mutation, title string) (Event, error) {
	if title == "" {
		return nil, fmt.Errorf("Channel title must not be empty (use clearChannelTitle)")
	}
	ref, err := a.Resolve()
	if err != nil {
		return nil, err
	}
	p := Partial{
		"kind":   string(KindChannel),
		"action": "title",
		"by":     m.By,
		"title":  title,
	}
	m.applyTo(p)
	return AppendEvent(ref, p)
}

// ClearChannelTitle 清除 channel 标题。
//
// 写的是显式 `null` 而不是删字段——`{action:"title"}` 缺 `title` 字段时
// reducer 会**保持原值**（那是上游的规则）。要清除就必须把 null 写下去。
func ClearChannelTitle(a Address, m Mutation) (Event, error) {
	ref, err := a.Resolve()
	if err != nil {
		return nil, err
	}
	p := Partial{
		"kind":   string(KindChannel),
		"action": "title",
		"by":     m.By,
		"title":  nil,
	}
	m.applyTo(p)
	return AppendEvent(ref, p)
}

func containsThreadAction(list []ThreadAction, v ThreadAction) bool {
	for _, a := range list {
		if a == v {
			return true
		}
	}
	return false
}

func joinPostThreadActions() string {
	out := ""
	for i, a := range PostThreadActions {
		if i > 0 {
			out += ", "
		}
		out += string(a)
	}
	return out
}
