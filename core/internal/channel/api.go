package channel

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// =============================================================================
// 定位
// =============================================================================

// Address 是「定位一个 channel」的通用参数。
//
// ProjectKey 的优先级最高：它来自 TRELLIS_CHANNEL_PROJECT 或调用方显式指定，
// 表示「别猜了，就是这一桶」。supervisor 派生 worker 时靠它把子进程钉回
// 自己的桶——子进程的 cwd 可能完全不同。
type Address struct {
	Channel    string
	Scope      Scope
	ProjectKey string
	Cwd        string
	// ForCreate 为真时不要求 channel 已存在。
	ForCreate bool
}

// Resolve 解析出 Ref。
func (a Address) Resolve() (Ref, error) {
	if a.ProjectKey != "" {
		dir, err := ChannelDir(a.Channel, a.ProjectKey)
		if err != nil {
			return Ref{}, err
		}
		scope := a.Scope
		if scope == "" {
			scope = ScopeProject
		}
		return Ref{Name: a.Channel, Scope: scope, Project: a.ProjectKey, Dir: dir}, nil
	}
	if a.ForCreate {
		return ResolveRefForCreate(a.Channel, ResolveOptions{Scope: a.Scope, Cwd: a.Cwd})
	}
	return ResolveExistingRef(a.Channel, ResolveOptions{Scope: a.Scope, Cwd: a.Cwd})
}

// =============================================================================
// 写入的公共部分
// =============================================================================

// Mutation 是所有变更操作的公共参数。
type Mutation struct {
	By     string
	Origin Origin
	Meta   map[string]any
	// IdempotencyKey 非空时，同一个键重复调用只会写入一次。
	IdempotencyKey string
}

// applyTo 把公共字段铺进事件体。
func (m Mutation) applyTo(p Partial) Partial {
	if m.IdempotencyKey != "" {
		p["idempotencyKey"] = m.IdempotencyKey
	}
	if m.Origin != "" {
		p["origin"] = string(m.Origin)
	}
	if m.Meta != nil {
		p["meta"] = m.Meta
	}
	return p
}

// =============================================================================
// create
// =============================================================================

// CreateOptions 是 createChannel 的参数。
type CreateOptions struct {
	Address
	Mutation

	Type        Type
	Task        string
	Project     string
	Labels      []string
	Description string
	Context     []ContextEntry
	Ephemeral   bool
	// Force 为真时先杀掉目录里记录的 worker 进程，再整目录删掉重建。
	Force bool
}

// CreateChannel 新建一个 channel。
//
// channel 已存在时报错，除非 Force——那时先按目录里的 `*.pid` 把还活着的
// worker 结束掉，再删目录。杀进程这一步不是为了「干净」，而是因为被删掉
// 目录的 worker 之后每次写事件都会失败，而它会一直重试；留着它反而更吵。
func CreateChannel(opts CreateOptions) (Event, error) {
	addr := opts.Address
	addr.ForCreate = true
	ref, err := addr.Resolve()
	if err != nil {
		return nil, err
	}
	channelType, err := ParseType(string(opts.Type))
	if err != nil {
		return nil, err
	}
	events := ref.EventsPath()

	if fileExists(events) && !opts.Force {
		return nil, fmt.Errorf("Channel '%s' already exists at %s. Use --force to overwrite.",
			opts.Channel, ref.Dir)
	}
	if opts.Force && isDir(ref.Dir) {
		forceCleanChannel(ref)
	}
	if err := EnsureBucketMarker(ref.Project); err != nil {
		return nil, err
	}

	cwd := opts.Cwd
	if cwd == "" {
		cwd, _ = os.Getwd()
	}

	p := Partial{
		"kind":  string(KindCreate),
		"by":    opts.By,
		"cwd":   cwd,
		"scope": string(ref.Scope),
		"type":  string(channelType),
	}
	if opts.Task != "" {
		p["task"] = opts.Task
	}
	if opts.Project != "" {
		p["project"] = opts.Project
	}
	if len(opts.Labels) > 0 {
		p["labels"] = opts.Labels
	}
	if opts.Description != "" {
		p["description"] = opts.Description
	}
	if len(opts.Context) > 0 {
		p["context"] = opts.Context
	}
	if opts.Ephemeral {
		p["ephemeral"] = true
	}
	opts.Mutation.applyTo(p)
	return AppendEvent(ref, p)
}

// forceCleanChannel 结束目录里记录过的 worker，然后删掉整个 channel 目录。
func forceCleanChannel(ref Ref) {
	entries, err := os.ReadDir(ref.Dir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasSuffix(name, ".pid") {
			continue
		}
		pidFile := filepath.Join(ref.Dir, name)
		data, err := os.ReadFile(pidFile)
		if err != nil {
			continue
		}
		pid, err := strconv.Atoi(trimJS(string(data)))
		if err != nil || pid <= 0 || !pidAlive(pid) {
			continue
		}
		terminateProcess(pid)
		deadline := time.Now().Add(1500 * time.Millisecond)
		for pidAlive(pid) && time.Now().Before(deadline) {
			time.Sleep(50 * time.Millisecond)
		}
		if pidAlive(pid) {
			killProcess(pid)
		}
	}
	if err := os.RemoveAll(ref.Dir); err != nil {
		Logf("[channel create --force] warning: failed to fully clean %s: %v\n", ref.Dir, err)
	}
}

// =============================================================================
// send
// =============================================================================

// SendOptions 是 sendMessage 的参数。
type SendOptions struct {
	Address
	Mutation

	Text string
	To   []string
	// DeliveryMode 为空时按 appendOnly 处理。
	DeliveryMode DeliveryMode
}

// SendMessage 往 channel 追加一条消息。
//
// 定向投递的严格模式（requireKnownWorker / requireRunningWorker）在消息**已经
// 落盘之后**才追加 `undeliverable` 事件。顺序不能反：先把用户的意图持久化，
// 再去判定能不能送到。反过来的话，一次判定失误就等于那条消息从未存在过。
func SendMessage(opts SendOptions) (Event, error) {
	ref, err := opts.Address.Resolve()
	if err != nil {
		return nil, err
	}
	p := Partial{
		"kind": string(KindMessage),
		"by":   opts.By,
		"text": opts.Text,
	}
	if len(opts.To) > 0 {
		p["to"] = targetsForJSON(opts.To)
	}
	opts.Mutation.applyTo(p)

	event, err := AppendEvent(ref, p)
	if err != nil {
		return nil, err
	}

	mode := opts.DeliveryMode
	if mode == "" {
		mode = DeliveryAppendOnly
	}
	if mode == DeliveryAppendOnly || !event.HasTarget() {
		return event, nil
	}

	// 重放时用的是**落盘事件里的**目标，而不是调用方这次传的参数：一次重试
	// 可能带着不同的 to，而我们要为真正写下去的那条消息负责。
	targets := event.Targets()
	events, err := ReadEvents(ref, nil)
	if err != nil {
		return nil, err
	}
	registry := ReduceWorkerRegistry(events, nil)
	for _, failure := range ClassifyDelivery(registry, targets, mode) {
		up := Partial{
			"kind":         string(KindUndeliverable),
			"by":           opts.By,
			"targetWorker": failure.TargetWorker,
			"messageSeq":   event.SeqOr0(),
			"reason":       failure.Reason,
		}
		if opts.IdempotencyKey != "" {
			up["idempotencyKey"] = opts.IdempotencyKey + ":undeliverable:" + failure.TargetWorker
		}
		if opts.Origin != "" {
			up["origin"] = string(opts.Origin)
		}
		if opts.Meta != nil {
			up["meta"] = opts.Meta
		}
		if _, err := AppendEvent(ref, up); err != nil {
			return nil, err
		}
	}
	return event, nil
}

// targetsForJSON 决定 `to` 写成字符串还是数组。
//
// 单个目标写字符串、多个写数组，与上游的 `string | string[]` 一致。这不只是
// 省几个字节：日志里 `"to":"builder"` 比 `"to":["builder"]` 好读得多，而
// `to` 是人最常看的字段之一。
func targetsForJSON(to []string) any {
	if len(to) == 1 {
		return to[0]
	}
	return to
}
