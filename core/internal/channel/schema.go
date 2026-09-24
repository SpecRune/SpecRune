package channel

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
)

// Scope 是 channel 的作用域。
type Scope string

const (
	ScopeProject Scope = "project"
	ScopeGlobal  Scope = "global"
)

// Type 是 channel 的结构类型。
//
// `chat` 以时间线为主；`forum` 是话题区，每个 thread 是一个话题。老事件
// 日志里可能带着 `"thread"` / `"threads"` 这样的历史值——读取方**不做**
// 归一化，它们被当作非 forum（投影成 chat）。新写入永远发 `"forum"`。
type Type string

const (
	TypeChat  Type = "chat"
	TypeForum Type = "forum"
)

// ThreadAction 是 thread 事件的动作。
type ThreadAction string

const (
	ThreadOpened    ThreadAction = "opened"
	ThreadComment   ThreadAction = "comment"
	ThreadStatus    ThreadAction = "status"
	ThreadLabels    ThreadAction = "labels"
	ThreadAssignees ThreadAction = "assignees"
	ThreadSummary   ThreadAction = "summary"
	ThreadProcessed ThreadAction = "processed"
	ThreadRename    ThreadAction = "rename"
)

// ContextTarget 标记一条 context 变更挂在 channel 上还是 thread 上。
type ContextTarget string

const (
	TargetChannel ContextTarget = "channel"
	TargetThread  ContextTarget = "thread"
)

// ContextAction 是 context 变更的方向。
type ContextAction string

const (
	ContextAdd    ContextAction = "add"
	ContextDelete ContextAction = "delete"
)

// Origin 是事件的来源。
type Origin string

const (
	OriginCLI    Origin = "cli"
	OriginAPI    Origin = "api"
	OriginWorker Origin = "worker"
)

// InboxPolicy 是 worker 收件箱的投递策略。
//
// `explicitOnly` 只消费 `to` 指向自己的消息。`broadcastAndExplicit` 额外
// 消费广播消息（没有 `to` 的）。只作用于 `kind:"message"`。
type InboxPolicy string

const (
	PolicyExplicitOnly         InboxPolicy = "explicitOnly"
	PolicyBroadcastAndExplicit InboxPolicy = "broadcastAndExplicit"
)

// DefaultInboxPolicy 是没写策略的 spawned 事件所隐含的策略。
const DefaultInboxPolicy = PolicyExplicitOnly

// ChannelTypes / ThreadActions / EventOrigins / InboxPolicies 是各自取值
// 的合法集合。集合本身是 SOT——解析器的错误文案由它生成，所以「允许什么」
// 与「报错时列出什么」不可能不一致。
var (
	ChannelTypes  = []string{"chat", "forum"}
	ThreadActions = []ThreadAction{
		ThreadOpened, ThreadComment, ThreadStatus, ThreadLabels,
		ThreadAssignees, ThreadSummary, ThreadProcessed, ThreadRename,
	}
	EventOrigins  = []Origin{OriginCLI, OriginAPI, OriginWorker}
	InboxPolicies = []InboxPolicy{PolicyExplicitOnly, PolicyBroadcastAndExplicit}
)

// -----------------------------------------------------------------------------
// context entry
// -----------------------------------------------------------------------------

// ContextEntry 是一条上下文引用：要么指向一个文件，要么是一段内联文本。
//
// 上游把它建模成 `{type:"file",path}` / `{type:"raw",text}` 的可辨识联合。
// Go 里用带 omitempty 的结构体最省事，但那样 `{"type":"raw","text":""}`
// 会写成 `{"type":"raw"}`——下游读 `entry.text` 拿到的是 undefined 而不是
// 空串。为了不引入这种「同一份日志两种形状」的差异，序列化手写。
type ContextEntry struct {
	Type string // "file" 或 "raw"
	Path string // Type == "file" 时有意义
	Text string // Type == "raw" 时有意义
}

// FileEntry 构造一条文件上下文引用。
func FileEntry(path string) ContextEntry { return ContextEntry{Type: "file", Path: path} }

// RawEntry 构造一条内联文本上下文引用。
func RawEntry(text string) ContextEntry { return ContextEntry{Type: "raw", Text: text} }

// MarshalJSON 精确复刻上游的字段形状。
func (e ContextEntry) MarshalJSON() ([]byte, error) {
	switch e.Type {
	case "file":
		return json.Marshal(struct {
			Type string `json:"type"`
			Path string `json:"path"`
		}{"file", e.Path})
	case "raw":
		return json.Marshal(struct {
			Type string `json:"type"`
			Text string `json:"text"`
		}{"raw", e.Text})
	default:
		return nil, fmt.Errorf("unknown context entry type %q", e.Type)
	}
}

// UnmarshalJSON 读取任一种 entry；字段缺失按空值处理（与上游的宽松读取
// 一致——校验发生在 AsContextEntries 那一层）。
func (e *ContextEntry) UnmarshalJSON(data []byte) error {
	var raw struct {
		Type string `json:"type"`
		Path string `json:"path"`
		Text string `json:"text"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	e.Type, e.Path, e.Text = raw.Type, raw.Path, raw.Text
	return nil
}

// Key 是 context entry 的同一性键，用于 add/delete 投影。
// 文件按绝对路径认，内联文本按全文认。
func (e ContextEntry) Key() string {
	if e.Type == "file" {
		return "file:" + e.Path
	}
	return "raw:" + e.Text
}

// -----------------------------------------------------------------------------
// ref / metadata
// -----------------------------------------------------------------------------

// Ref 是一个已解析的 channel 位置。
//
// Dir 一旦算出来就不再需要校验名字，所有派生路径都基于它——这样内部各处
// 派生路径时不必反复处理「名字非法」这个已经不可能发生的分支。
type Ref struct {
	Name    string `json:"name"`
	Scope   Scope  `json:"scope"`
	Project string `json:"project"`
	Dir     string `json:"dir"`
}

// EventsPath 是事件日志路径。
func (r Ref) EventsPath() string { return filepath.Join(r.Dir, "events.jsonl") }

// LockPath 是写锁路径。
func (r Ref) LockPath() string { return filepath.Join(r.Dir, r.Name+".lock") }

// SeqPath 是 seq 侧车路径。
func (r Ref) SeqPath() string { return filepath.Join(r.Dir, ".seq") }

// WorkerFilePath 是 worker 附属文件路径。
func (r Ref) WorkerFilePath(worker, suffix string) (string, error) {
	if err := AssertSafeName(worker, "worker"); err != nil {
		return "", err
	}
	return filepath.Join(r.Dir, worker+"."+suffix), nil
}

// WorkerLockPath 是 worker 派发锁路径。
func (r Ref) WorkerLockPath(worker string) (string, error) {
	if err := AssertSafeName(worker, "worker"); err != nil {
		return "", err
	}
	return filepath.Join(r.Dir, worker+".spawnlock"), nil
}

// Metadata 是 channel 元数据在事件流之上的投影。
//
// 可选字段用指针 / nil 切片：**「没有这个字段」与「字段是空值」在输出里
// 必须能区分**。上游返回的是 `{type, title?, description?, context?, labels?}`
// 这样的条件展开，`labels: []`（显式空数组）会原样出现在输出里而不是被省略；
// 下游 `meta.labels.length` 对 `[]` 是 0，对缺失字段则直接抛错。
//
// 用 omitempty 会把这个区别吃掉（Go 对空切片与 nil 切片一视同仁地省略），
// 所以序列化手写。
type Metadata struct {
	Type        Type
	Title       *string
	Description *string
	Context     []ContextEntry
	Labels      []string
}

// MarshalJSON 按上游的字段顺序与存在性写出元数据。
func (m Metadata) MarshalJSON() ([]byte, error) {
	o := newOrderedObject()
	o.Set("type", string(m.Type))
	if m.Title != nil {
		o.Set("title", *m.Title)
	}
	if m.Description != nil {
		o.Set("description", *m.Description)
	}
	if m.Context != nil {
		o.Set("context", m.Context)
	}
	if m.Labels != nil {
		o.Set("labels", m.Labels)
	}
	return o.Bytes(), nil
}

// TitleOr 返回标题（缺失时给 fallback）。
func (m Metadata) TitleOr(fallback string) string {
	if m.Title == nil {
		return fallback
	}
	return *m.Title
}

// DescriptionOr 返回描述（缺失时给 fallback）。
func (m Metadata) DescriptionOr(fallback string) string {
	if m.Description == nil {
		return fallback
	}
	return *m.Description
}

// -----------------------------------------------------------------------------
// 解析器
// -----------------------------------------------------------------------------

// ParseScope 解析 `--scope`。空输入返回空（表示未指定）。
func ParseScope(v string) (Scope, error) {
	if v == "" {
		return "", nil
	}
	if v != string(ScopeProject) && v != string(ScopeGlobal) {
		return "", fmt.Errorf("Invalid --scope. Must be one of: project, global")
	}
	return Scope(v), nil
}

// ParseType 解析 `--type`。空输入默认 chat。
//
// 历史上这两个词曾经是合法取值；现在给出专门的提示而不是笼统的「不认」，
// 因为真正常见的错误就是有人照着旧文档敲了 `--type thread`。
func ParseType(v string) (Type, error) {
	if v == "" {
		return TypeChat, nil
	}
	if v == "thread" || v == "threads" {
		return "", fmt.Errorf("Invalid --type '%s'. Use '--type forum'.", v)
	}
	if v != string(TypeChat) && v != string(TypeForum) {
		return "", fmt.Errorf("Invalid --type. Must be one of: chat, forum")
	}
	return Type(v), nil
}

// ParseThreadAction 解析 thread 动作。
func ParseThreadAction(v string) (ThreadAction, error) {
	for _, a := range ThreadActions {
		if string(a) == v {
			return a, nil
		}
	}
	return "", fmt.Errorf("Invalid thread action '%s'. Must be one of: %s", v, joinThreadActions())
}

// ParseOrigin 解析 `--origin`。空输入返回空。
func ParseOrigin(v string) (Origin, error) {
	if v == "" {
		return "", nil
	}
	for _, o := range EventOrigins {
		if string(o) == v {
			return o, nil
		}
	}
	return "", fmt.Errorf("Invalid origin '%s'. Must be one of: %s", v, joinOrigins())
}

// ParseInboxPolicy 解析投递策略。空输入返回空。
func ParseInboxPolicy(v string) (InboxPolicy, error) {
	if v == "" {
		return "", nil
	}
	for _, p := range InboxPolicies {
		if string(p) == v {
			return p, nil
		}
	}
	return "", fmt.Errorf("Invalid inbox policy '%s'. Must be one of: %s", v, joinPolicies())
}

func joinThreadActions() string {
	out := make([]string, len(ThreadActions))
	for i, a := range ThreadActions {
		out[i] = string(a)
	}
	return strings.Join(out, ", ")
}

func joinOrigins() string {
	out := make([]string, len(EventOrigins))
	for i, o := range EventOrigins {
		out[i] = string(o)
	}
	return strings.Join(out, ", ")
}

func joinPolicies() string {
	out := make([]string, len(InboxPolicies))
	for i, p := range InboxPolicies {
		out[i] = string(p)
	}
	return strings.Join(out, ", ")
}

var threadKeyRe = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

// NormalizeThreadKey 校验并裁剪 thread key。
func NormalizeThreadKey(v string) (string, error) {
	trimmed := strings.TrimSpace(v)
	if trimmed == "" {
		return "", fmt.Errorf("Thread key must not be empty")
	}
	if !threadKeyRe.MatchString(trimmed) {
		return "", fmt.Errorf("Thread key may only contain letters, numbers, '.', '_' and '-'")
	}
	return trimmed, nil
}

// BuildContextEntries 把「绝对路径列表 + 内联文本列表」拼成 context 列表。
//
// 两个列表都空时返回 nil，让调用方可以用 omitempty 决定要不要写这个字段。
func BuildContextEntries(files, raw []string) ([]ContextEntry, error) {
	var entries []ContextEntry
	for _, file := range files {
		value := strings.TrimSpace(file)
		if !filepath.IsAbs(value) {
			return nil, fmt.Errorf("context file must be absolute path: %s", file)
		}
		entries = append(entries, FileEntry(value))
	}
	for _, text := range raw {
		if strings.TrimSpace(text) == "" {
			return nil, fmt.Errorf("context raw text must not be empty")
		}
		entries = append(entries, RawEntry(text))
	}
	if len(entries) == 0 {
		return nil, nil
	}
	return entries, nil
}

// AsStringArray 只保留数组里的字符串元素；非数组返回 nil。
//
// 名字保留上游的宽松语义：**不**校验非空、**不**去重。它服务的场景是读
// 别人写下的日志，任何「顺手清理一下」的想法都会让两个实现对同一份日志
// 给出不同的投影。
func AsStringArray(value any) []string {
	arr, ok := value.([]any)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(arr))
	for _, item := range arr {
		if s, ok := item.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

// AsContextEntries 从任意 JSON 值里挑出合法 context entry。全部非法返回 nil。
func AsContextEntries(value any) []ContextEntry {
	arr, ok := value.([]any)
	if !ok {
		return nil
	}
	out := make([]ContextEntry, 0, len(arr))
	for _, item := range arr {
		obj, ok := item.(map[string]any)
		if !ok {
			continue
		}
		typ, _ := obj["type"].(string)
		switch typ {
		case "file":
			if p, ok := obj["path"].(string); ok {
				out = append(out, FileEntry(p))
			}
		case "raw":
			if t, ok := obj["text"].(string); ok {
				out = append(out, RawEntry(t))
			}
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// ContextEntryKeys 返回一组 entry 的键集合，保持出现顺序去重。
func contextEntryKeySet(entries []ContextEntry) map[string]ContextEntry {
	out := make(map[string]ContextEntry, len(entries))
	for _, e := range entries {
		out[e.Key()] = e
	}
	return out
}
