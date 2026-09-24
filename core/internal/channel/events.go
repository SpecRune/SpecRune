package channel

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"specrune/internal/jscompat"
)

// =============================================================================
// 事件类型
// =============================================================================

// EventKind 是事件的种类。
type EventKind string

// 全部 21 种事件。
const (
	KindCreate             EventKind = "create"
	KindJoin               EventKind = "join"
	KindLeave              EventKind = "leave"
	KindMessage            EventKind = "message"
	KindThread             EventKind = "thread"
	KindContext            EventKind = "context"
	KindChannel            EventKind = "channel"
	KindSpawned            EventKind = "spawned"
	KindKilled             EventKind = "killed"
	KindRespawned          EventKind = "respawned"
	KindProgress           EventKind = "progress"
	KindDone               EventKind = "done"
	KindError              EventKind = "error"
	KindWaiting            EventKind = "waiting"
	KindAwake              EventKind = "awake"
	KindUndeliverable      EventKind = "undeliverable"
	KindInterruptRequested EventKind = "interrupt_requested"
	KindTurnStarted        EventKind = "turn_started"
	KindTurnFinished       EventKind = "turn_finished"
	KindInterrupted        EventKind = "interrupted"
	KindSupervisorWarning  EventKind = "supervisor_warning"
)

// ChannelEventKinds 是全部合法事件种类，顺序即错误信息里的列举顺序。
var ChannelEventKinds = []EventKind{
	KindCreate, KindJoin, KindLeave, KindMessage, KindThread, KindContext,
	KindChannel, KindSpawned, KindKilled, KindRespawned, KindProgress,
	KindDone, KindError, KindWaiting, KindAwake, KindUndeliverable,
	KindInterruptRequested, KindTurnStarted, KindTurnFinished,
	KindInterrupted, KindSupervisorWarning,
}

// ParseKind 校验单个事件种类。空输入返回空（表示未指定）。
func ParseKind(v string) (EventKind, error) {
	if v == "" {
		return "", nil
	}
	for _, k := range ChannelEventKinds {
		if string(k) == v {
			return k, nil
		}
	}
	return "", fmt.Errorf("Invalid --kind '%s'. Must be one of: %s", v, joinKinds())
}

func joinKinds() string {
	out := make([]string, len(ChannelEventKinds))
	for i, k := range ChannelEventKinds {
		out[i] = string(k)
	}
	return strings.Join(out, ", ")
}

// ParseKinds 把 CSV 形式的种类列表解析成有序去重的列表。
//
// 每个成员都过一遍 ParseKind，好让「单值时的错误文案」与「白名单」只有一个
// 真相来源。输入为空或全是空成员时返回 nil。
func ParseKinds(v string) ([]EventKind, error) {
	if v == "" {
		return nil, nil
	}
	parts := make([]string, 0, 4)
	for _, s := range strings.Split(v, ",") {
		if t := strings.TrimSpace(s); t != "" {
			parts = append(parts, t)
		}
	}
	if len(parts) == 0 {
		return nil, nil
	}
	var out []EventKind
	seen := map[EventKind]bool{}
	for _, part := range parts {
		parsed, err := ParseKind(part)
		if err != nil {
			return nil, err
		}
		if parsed == "" || seen[parsed] {
			continue
		}
		seen[parsed] = true
		out = append(out, parsed)
	}
	return out, nil
}

// =============================================================================
// 事件载体
// =============================================================================

// Event 是一条 channel 事件。
//
// 用 map 而不是结构体，是因为 events.jsonl 是一份**与他人共有**的格式：
// 读取时保留我们不认识的字段，写回时原样带出去。用结构体会在外部实现每加
// 一个字段时静默丢数据——而丢掉的往往正是别人在依赖的东西（`meta` 里的
// 追踪信息、`detail` 里的进度的结构化负载）。
//
// 代价是字段访问要走下面这些取值器。它们刻意做得很薄：只做类型判断，不做
// 任何「顺手归一化」——上游的类型检查（`typeof x === "number"`）是行为的一
// 部分，宽松一点就会让「字段写成字符串」的日志在两处得到不同投影。
type Event map[string]any

// Partial 是待追加的事件体，seq 与 ts 由 AppendEvent 补上。
type Partial map[string]any

// Seq 返回事件的 seq；缺失或不是有限数字时 ok=false。
func (e Event) Seq() (Seq, bool) { return jscompat.Number(e["seq"]) }

// SeqOr0 返回 seq，缺失按 0 计。
func (e Event) SeqOr0() Seq {
	if n, ok := jscompat.Number(e["seq"]); ok {
		return n
	}
	return 0
}

// SeqInt 返回 seq 的整数形式，供显示与数组下标使用。
func (e Event) SeqInt() int64 { return int64(e.SeqOr0()) }

// TS 返回时间戳字符串。
func (e Event) TS() string { return e.Str("ts") }

// Kind 返回事件种类。
func (e Event) Kind() EventKind {
	return EventKind(e.Str("kind"))
}

// By 返回事件的生产者标识。
func (e Event) By() string { return e.Str("by") }

// Str 取字符串字段；不是字符串时返回空串。
//
// 「不是字符串就当空串」正是上游 `typeof x === "string" ? x : undefined` 的
// 效果：下游的判断几乎都写成 `if (typeof ev.title === "string")`，一个数字
// 的 title 与缺失的 title 在上游走同一条分支。
func (e Event) Str(key string) string {
	s, _ := e[key].(string)
	return s
}

// StrOK 取字符串字段并区分「是字符串」与「不是」。
func (e Event) StrOK(key string) (string, bool) {
	s, ok := e[key].(string)
	return s, ok
}

// Num 取数字字段。
func (e Event) Num(key string) (float64, bool) { return jscompat.Number(e[key]) }

// Bool 取布尔字段，只有真正的 true 才算真。
func (e Event) Bool(key string) bool { return jscompat.Truthy(e[key]) }

// Has 判断字段是否存在（存在即为 true，哪怕是 null）。
func (e Event) Has(key string) bool {
	_, ok := e[key]
	return ok
}

// Raw 取原始 JSON 值。
func (e Event) Raw(key string) any { return e[key] }

// List 取字符串数组字段；不是数组时返回 nil。
func (e Event) List(key string) []string { return AsStringArray(e[key]) }

// Entries 取 context entry 数组字段。
func (e Event) Entries(key string) []ContextEntry { return AsContextEntries(e[key]) }

// Targets 把 `to` 归一化成数组。`to` 允许是单个字符串或字符串数组。
func (e Event) Targets() []string {
	switch v := e["to"].(type) {
	case nil:
		return nil
	case string:
		return []string{v}
	case []any:
		out := make([]string, 0, len(v))
		for _, item := range v {
			if s, ok := item.(string); ok {
				out = append(out, s)
			}
		}
		return out
	default:
		return nil
	}
}

// HasTarget 判断 `to` 是否非空（用于区分广播与定向）。
func (e Event) HasTarget() bool { return len(e.Targets()) > 0 }

// IsCreateEvent 等价于 `ev.kind === "create"`。
func IsCreateEvent(e Event) bool { return e.Kind() == KindCreate }

// IsThreadEvent 比 IsCreateEvent 多一个条件：`thread` 必须是字符串。
//
// 这个额外的严格性是必要的：老日志里存在 `kind:"thread"` 但 `thread` 字段
// 缺失或为 null 的行，它们不该被当成可投影的 thread 事件。
func IsThreadEvent(e Event) bool {
	if e.Kind() != KindThread {
		return false
	}
	_, ok := e["thread"].(string)
	return ok
}

// IsContextEvent 等价于 `ev.kind === "context"`。
func IsContextEvent(e Event) bool { return e.Kind() == KindContext }

// IsChannelMetadataEvent 等价于 `ev.kind === "channel"`。
func IsChannelMetadataEvent(e Event) bool { return e.Kind() == KindChannel }

// Clone 浅拷贝一条事件。
func (e Event) Clone() Event {
	out := make(Event, len(e))
	for k, v := range e {
		out[k] = v
	}
	return out
}

// =============================================================================
// JSON 序列化
// =============================================================================

// marshalEventLine 把一条事件序列化成 JSONL 的单行（不含换行）。
//
// 两个偏离 encoding/json 默认行为的点，都是为了不让写出去的日志与上游写
// 的日志在**字符层面**分叉：
//
//  1. 关闭 HTML 转义。Go 默认把 `<` `>` `&` 写成 `\u003c` 之类的，JS 的
//     JSON.stringify 不转。两者解析结果相同，但日志是人会 `cat` 的东西，
//     满屏的 `\u003c` 是实打实的可读性损失。
//  2. 不换行。Encoder.Encode 会自己补一个换行，而我们要自己控制行尾
//     （撕裂尾部检测依赖「完整记录以换行结束」这条约定）。
//
// 一处已知差异：Go 的 map 序列化按键名排序，JS 保留插入顺序。JSON 对象的
// 键序不是格式的一部分，任何解析器都读不出区别；只有逐字节 diff 会看出。
func marshalEventLine(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimRight(buf.Bytes(), "\n"), nil
}

// =============================================================================
// 读写
// =============================================================================

// EnsureChannelDir 建出 channel 目录并返回它。
//
// 权限 0o700：channel 里会有别的 Agent 的完整对话与派发命令，同机其他用户
// 没有理由读到。
func EnsureChannelDir(ref Ref) error {
	return os.MkdirAll(ref.Dir, 0o700)
}

// ReadLastSeq 读一个 channel 最后提交的 seq。
//
// 走与 AppendEvent 相同的 reconcile 路径，所以调用方拿到的快照不会是陈旧
// 的侧车值。
func ReadLastSeq(ref Ref) (Seq, error) {
	if !fileExists(ref.EventsPath()) {
		return 0, nil
	}
	return ReconcileSeq(ref.EventsPath(), ref.SeqPath())
}

// AppendEvent 在 channel 写锁保护下原子追加一条事件。
//
// 内部先截掉撕裂的 JSONL 尾部（缺收尾换行），再把 .seq 侧车与 JSONL 尾部
// 对齐。侧车在损坏、丢失、任一方向漂移时都会自动修好。撕裂尾部绝不能把
// seq 重置回 1，也不能让下一条记录黏在半行后面。
func AppendEvent(ref Ref, partial Partial) (Event, error) {
	if err := validateEventBase(partial); err != nil {
		return nil, err
	}
	if err := EnsureChannelDir(ref); err != nil {
		return nil, err
	}
	jsonl := ref.EventsPath()
	sidecar := ref.SeqPath()

	var out Event
	err := WithLock(ref.LockPath(), LockOptions{}, func() error {
		if err := TruncateIncompleteTail(jsonl); err != nil {
			return err
		}
		if existing, err := findIdempotentEvent(jsonl, partial); err != nil {
			return err
		} else if existing != nil {
			out = existing
			return nil
		}

		lastSeq, err := ReconcileSeq(jsonl, sidecar)
		if err != nil {
			return err
		}
		event := make(Event, len(partial)+2)
		for k, v := range partial {
			event[k] = v
		}
		event["seq"] = lastSeq + 1
		if ts, ok := partial["ts"].(string); ok && ts != "" {
			event["ts"] = ts
		} else {
			now, _ := jscompat.NowISO()
			event["ts"] = now
		}

		line, err := marshalEventLine(event)
		if err != nil {
			return err
		}
		if err := appendLine(jsonl, line); err != nil {
			return err
		}
		if err := WriteSidecar(sidecar, lastSeq+1); err != nil {
			return err
		}
		out = event
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func appendLine(path string, line []byte) error {
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	payload := append(append([]byte(nil), line...), '\n')
	_, err = f.Write(payload)
	return err
}

// findIdempotentEvent 在已有事件里找带同一个幂等键的事件。
//
// 找到了就返回它——调用方拿到的应当是「那次真正写入的结果」，包括它最终
// 分配到的 seq，而不是一个看起来成功的空壳。键被用在另一种 kind 上是明确
// 的调用错误，报出来而不是让两条语义不同的事件共享一个键。
func findIdempotentEvent(file string, partial Partial) (Event, error) {
	raw, ok := partial["idempotencyKey"]
	if !ok {
		return nil, nil
	}
	key, _ := raw.(string)
	wantKind := string(partial.Kind())

	for _, ev := range readAllEvents(file) {
		if ev.Str("idempotencyKey") != key {
			continue
		}
		if string(ev.Kind()) != wantKind {
			return nil, fmt.Errorf(
				"Idempotency key '%s' was already used for %s; cannot reuse it for %s",
				key, ev.Kind(), wantKind)
		}
		return ev, nil
	}
	return nil, nil
}

// validateEventBase 校验所有事件都有的公共字段。
func validateEventBase(partial Partial) error {
	if raw, ok := partial["idempotencyKey"]; ok {
		key, isStr := raw.(string)
		if !isStr || jscompat.Trim(key) == "" {
			return fmt.Errorf("idempotencyKey must be a non-empty string")
		}
	}
	if raw, ok := partial["origin"]; ok {
		s, isStr := raw.(string)
		if !isStr {
			s = jscompat.String(raw)
		}
		if _, err := ParseOrigin(s); err != nil {
			return err
		}
	}
	if raw, ok := partial["meta"]; ok {
		if raw != nil {
			if _, isObj := raw.(map[string]any); !isObj {
				return fmt.Errorf("meta must be a plain JSON object")
			}
		} else {
			return fmt.Errorf("meta must be a plain JSON object")
		}
	}
	return nil
}

// readAllEvents 读整个事件日志，跳过解析不了与非空白的行。
func readAllEvents(file string) []Event {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil
	}
	return parseEventLines(jscompat.DecodeUTF8Lossy(data))
}

func parseEventLines(text string) []Event {
	var events []Event
	for _, line := range strings.Split(text, "\n") {
		if jscompat.Trim(line) == "" {
			continue
		}
		var parsed map[string]any
		if err := json.Unmarshal([]byte(line), &parsed); err != nil {
			continue
		}
		events = append(events, Event(parsed))
	}
	return events
}

// =============================================================================
// 分页读取
// =============================================================================

// DefaultCursorPageSize 是给了游标但没给 limit 时的默认页大小。
const DefaultCursorPageSize = 200

// Pagination 是游标分页参数。三个字段全空时返回全部事件（兼容默认）。
type Pagination struct {
	// AfterSeq 返回 seq > AfterSeq 的事件，升序。
	AfterSeq *Seq
	// BeforeSeq 返回 seq < BeforeSeq 的事件，升序。
	BeforeSeq *Seq
	// Limit 限制页大小。带游标时是页上限；不带游标时返回**最新的 N 条**，
	// 仍按 seq 升序。
	Limit *int
}

// IsZero 判断这个分页参数是否等于「不传」。
func (p *Pagination) IsZero() bool {
	return p == nil || (p.AfterSeq == nil && p.BeforeSeq == nil && p.Limit == nil)
}

// ReadEvents 读取一个 channel 的事件日志，可选游标分页。
//
// 注意这是**存储层**入口，只要一个已解析的 Ref；按 Address（名字 + 作用域）
// 读取的是 Address.ReadEvents。
func ReadEvents(ref Ref, p *Pagination) ([]Event, error) {
	all := readAllEvents(ref.EventsPath())
	if p.IsZero() {
		return all, nil
	}

	after, before, limit := p.AfterSeq, p.BeforeSeq, p.Limit
	if after != nil && before != nil {
		return nil, fmt.Errorf("readChannelEvents: pass only one of afterSeq / beforeSeq")
	}
	if limit != nil && *limit < 0 {
		return nil, fmt.Errorf("readChannelEvents: limit must be a non-negative integer")
	}

	// 事件按 seq 单调追加，就以此作为契约。
	if after != nil {
		var page []Event
		for _, ev := range all {
			if n, ok := ev.Seq(); ok && n > *after {
				page = append(page, ev)
			}
		}
		return headN(page, pageCap(limit)), nil
	}
	if before != nil {
		var page []Event
		for _, ev := range all {
			if n, ok := ev.Seq(); ok && n < *before {
				page = append(page, ev)
			}
		}
		// 内部按「最新的那一页」截取，但返回时仍是升序——稳定消费方需要它。
		size := pageCap(limit)
		if len(page) > size {
			page = page[len(page)-size:]
		}
		return page, nil
	}

	// 只给了 limit：返回最新的 N 条，升序。
	if limit != nil {
		if len(all) > *limit {
			return all[len(all)-*limit:], nil
		}
	}
	return all, nil
}

func pageCap(limit *int) int {
	if limit != nil {
		return *limit
	}
	return DefaultCursorPageSize
}

func headN(in []Event, n int) []Event {
	if len(in) > n {
		return in[:n]
	}
	return in
}

// =============================================================================
// 便捷构造
// =============================================================================

// NewPartial 造一个带 kind 与 by 的事件体。
func NewPartial(kind EventKind, by string) Partial {
	return Partial{"kind": string(kind), "by": by}
}

// With 设置一个字段并返回自身，便于链式构造。
func (p Partial) With(key string, value any) Partial {
	p[key] = value
	return p
}

// WithIf 在条件成立时设置一个字段。
func (p Partial) WithIf(cond bool, key string, value any) Partial {
	if cond {
		p[key] = value
	}
	return p
}

// Str 取字符串字段（Partial 与 Event 共用一套取值语义）。
func (p Partial) Str(key string) string { return Event(p).Str(key) }

// Kind 取 kind。
func (p Partial) Kind() EventKind { return Event(p).Kind() }
