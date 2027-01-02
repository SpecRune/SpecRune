package ipc

import (
	"specrune/internal/session"
	"specrune/internal/workflow"
)

// 本文件曾集中定义跨进程 JSON-RPC 方法名与入参/返回结构。守护进程删除后
// （req:architecture#injection-bridge-process-shape）方法表失去唯一消费者，全部退役；控制台删除后
// （v0.4.0，req:scope#what-is-in-scope 墓碑）连 /api 载荷也不复存在，~~RepoStatus~~ 一并删除。
// 保留下来的只有仍被 CLI 与注入桥消费的**数据形状**——进程内直调的
// 返回结构，与「跨进程」无关。
//
// frame.go 的帧协议（hook-serve 在用）独立于本文件，见该文件。

// SessionContextResult 同时返回文本与结构化两种形态。
type SessionContextResult struct {
	Mode string `json:"mode"`
	Text string `json:"text"`
	JSON any    `json:"json,omitempty"`
	// Stable / Volatile 是 mode="split" 的两段产物。拆成两个字段而不是让调用方
	// 连发两次 mode=stable/volatile，是因为 BuildSessionContext 每次都要跑 git
	// （status / for-each-ref / log），两次调用等于把 git 成本翻倍——而逐轮注入
	// 的超时预算只有 200ms（req:injection-chain#injection-pipeline-hard-constraints），翻倍直接把它顶穿。构建一次、渲染两次
	// 是这里的正确形状。
	Stable   string `json:"stable,omitempty"`
	Volatile string `json:"volatile,omitempty"`
	// Source 是活跃任务来源，形如 "session:<key>" / "none"
	Source string `json:"source,omitempty"`
	// Status 是用于逐轮面包屑的状态标识（no_task / planning / in_progress ...）
	Status string `json:"status,omitempty"`
	// 只供本地指南回执核对渲染版本，不能随响应交付文档。
	Workflow *workflow.Workflow `json:"-"`
}

// SessionRecordParams 是 session.record 的入参（兼容 add_session.py）。
type SessionRecordParams struct {
	RepoRoot  string   `json:"repoRoot"`
	Title     string   `json:"title"`
	Commit    string   `json:"commit,omitempty"`
	Summary   string   `json:"summary,omitempty"`
	Changes   []string `json:"changes,omitempty"`
	Content   string   `json:"content,omitempty"`
	Tests     []string `json:"tests,omitempty"`
	NextSteps []string `json:"nextSteps,omitempty"`
	NoCommit  bool     `json:"noCommit,omitempty"`
	Package   string   `json:"package,omitempty"`
	Branch    string   `json:"branch,omitempty"`
	// CommitSubjects 是 `oid=subject` 形式的显式主题（可重复）。
	CommitSubjects []string `json:"commitSubjects,omitempty"`
	IdempotencyKey string   `json:"idempotencyKey,omitempty"`
	ContextKey     string   `json:"contextKey,omitempty"`
	// Platform 是调用方**已经解析出**的平台名。数据层不再自行 DetectPlatform()
	// 覆盖它：CLI 边界算得出来（contextKey 前缀兜底），而 OpenCode 的 bash 里
	// 没有 DetectPlatform() 认的环境变量，重算只会把已知信息抹成空串。
	Platform string `json:"platform,omitempty"`
}

// Options 把入参转成数据层的记录选项。
func (p SessionRecordParams) Options() session.SessionRecordOptions {
	return session.SessionRecordOptions{
		Title:          p.Title,
		Commit:         p.Commit,
		Summary:        p.Summary,
		Changes:        p.Changes,
		Content:        p.Content,
		Tests:          p.Tests,
		NextSteps:      p.NextSteps,
		NoCommit:       p.NoCommit,
		Package:        p.Package,
		Branch:         p.Branch,
		CommitSubjects: p.CommitSubjects,
		IdempotencyKey: p.IdempotencyKey,
		ContextKey:     p.ContextKey,
		Platform:       p.Platform,
	}
}

// SessionRecordResult 直接别名到数据层：它既是接口契约也是落盘行为的描述，
// 两份定义漂移会让看板显示的与磁盘上的对不上。
type SessionRecordResult = session.SessionRecordResult

// 快照相关类型直接别名到数据层。
//
// 别名而不是复制：这些结构既是接口契约也是磁盘格式，两份定义一旦漂移
// 就会让「看板显示的」和「落盘的」对不上，而那种不一致极难察觉。
type (
	SnapshotEntry = session.SnapshotEntry
	DroppedEntry  = session.DroppedEntry
)

// CompileResult 是 context.compile 的返回。
type CompileResult struct {
	Block      string `json:"block"`
	SnapshotID string `json:"snapshotId"`
	TaskRef    string `json:"taskRef,omitempty"`
	TaskName   string `json:"taskName,omitempty"`
	Agent      string `json:"agent,omitempty"`
	Bytes      int    `json:"bytes"`
	Budget     int    `json:"budget"`
	// BudgetDrops 是因总预算未交付的条目数（含 research 导航遗漏）。与 Dropped 分开：
	// 后者还含路径写错/读取失败，前者才是「加预算或精简清单」这一个处方。
	BudgetDrops int             `json:"budgetDrops,omitempty"`
	Entries     []SnapshotEntry `json:"entries"`
	Dropped     []DroppedEntry  `json:"dropped"`
	// Stable 表示本次注入块与前一次是否逐字节相同（前缀缓存友好性）
	Stable             bool     `json:"stable"`
	PreviousSnapshotID string   `json:"previousSnapshotId,omitempty"`
	CompileMillis      int64    `json:"compileMillis"`
	Warnings           []string `json:"warnings,omitempty"`
}

// TaskSummary 是任务的精简视图（列表与看板用）。
type TaskSummary struct {
	Dir       string   `json:"dir"`
	Name      string   `json:"name"`
	Title     string   `json:"title"`
	Status    string   `json:"status"`
	Priority  string   `json:"priority"`
	Assignee  string   `json:"assignee"`
	Package   string   `json:"package,omitempty"`
	Children  []string `json:"children"`
	Parent    string   `json:"parent,omitempty"`
	ChildDone int      `json:"childDone"`
	// DependsOn 是本任务依赖的兄弟任务目录名（req:task-decomposition#task-depends-on-contract）；
	// 无依赖时为空数组——与 children 同形，消费方不必判缺。
	DependsOn []string `json:"dependsOn"`
	// DecomposeReason 是「不拆的理由」，空串表示尚未判定（req:task-decomposition#task-decomposition-keys）。
	DecomposeReason string `json:"decomposeReason,omitempty"`
	// ImplDone/ImplTotal：implement.md 勾选行统计。有子任务时消费方优先
	// childDone/children，这两个键是无子任务任务的进度来源。
	ImplDone     int    `json:"implDone"`
	ImplTotal    int    `json:"implTotal"`
	CreatedAt    string `json:"createdAt,omitempty"`
	CompletedAt  string `json:"completedAt,omitempty"`
	HasPRD       bool   `json:"hasPrd"`
	HasDesign    bool   `json:"hasDesign"`
	HasImplement bool   `json:"hasImplement"`
	ContextCount int    `json:"contextCount"`
	Archived     bool   `json:"archived"`
	ArchiveMonth string `json:"archiveMonth,omitempty"`
	// Active 表示这是当前会话的活跃任务
	Active bool   `json:"active"`
	Path   string `json:"path"`
	// SpecRefs：implement/check manifest 指向 .specrune/spec/ 的条目
	// （去重、字典序）；无引用省键——看板「共享规范」关联组数据锚
	SpecRefs []string `json:"specRefs,omitempty"`
	// WorktreePath 是任务开工所在的 linked worktree 根绝对路径（req:sessions-memory#task-worktree-path-record）；
	// 主检出内为 null、不展示，故空值省键。
	WorktreePath string `json:"worktreePath,omitempty"`
	// Tracker 是外部平台 issue 引用（github:owner/repo#12）；无关联省键。
	Tracker string `json:"tracker,omitempty"`
	// TrackerRemoteState 是最近一次 push/pull 看到的远端状态（open/closed）。
	TrackerRemoteState string `json:"trackerRemoteState,omitempty"`
	// Online 表示正文权威在远端 issue（external_tracker.mode: online），
	// 此时 hasPrd/hasDesign/hasImplement 由正文缓存的分节决定。
	Online bool `json:"online,omitempty"`
	// DocCache 是正文缓存的仓库相对路径（.runtime，gitignored）；DocCacheFetched 是抓取时间。
	DocCache        string `json:"docCache,omitempty"`
	DocCacheFetched string `json:"docCacheFetched,omitempty"`
}

// TaskListResult 是任务列表结果。
type TaskListResult struct {
	Tasks       []TaskSummary `json:"tasks"`
	Archive     []TaskSummary `json:"archive"`
	TotalActive int           `json:"totalActive"`
}

// CurrentTaskResult 描述当前会话的活跃任务。
type CurrentTaskResult struct {
	TaskRef    string `json:"taskRef,omitempty"`
	TaskName   string `json:"taskName,omitempty"`
	Title      string `json:"title,omitempty"`
	Status     string `json:"status,omitempty"`
	Source     string `json:"source"`
	ContextKey string `json:"contextKey,omitempty"`
	Stale      bool   `json:"stale,omitempty"`
	TaskPath   string `json:"taskPath,omitempty"`
}

// ContextCompileOut 是 `specrune context compile --json` 的单行 stdout 契约。
// 字段名即 JSON 键：扩展派发子代理时按 role/task/context/snapshotId 解析
// （req:subagent-dispatch#subagent-dispatch），四个键恒在，消费方不需要判缺。
type ContextCompileOut struct {
	Role       string `json:"role"`
	Task       string `json:"task"`
	Context    string `json:"context"`
	SnapshotID string `json:"snapshotId"`
	// Warnings（req:injection-chain#research-package-priority）：编译期告警（如 --package 拼错包名），omitempty——
	// 无告警时保持四键老契约，消费方不需要判缺。
	Warnings []string `json:"warnings,omitempty"`
}

// WorkflowStateResult 是逐轮注入的内容。
type WorkflowStateResult struct {
	Status  string `json:"status"`
	Block   string `json:"block"`
	Skipped bool   `json:"skipped,omitempty"`
	Reason  string `json:"reason,omitempty"`
}

// SpecEntry 描述一个规范文件。
type SpecEntry struct {
	Path     string   `json:"path"`
	Package  string   `json:"package,omitempty"`
	Layer    string   `json:"layer,omitempty"`
	Title    string   `json:"title,omitempty"`
	IsIndex  bool     `json:"isIndex"`
	Scope    string   `json:"scope,omitempty"`
	Globs    []string `json:"globs,omitempty"`
	Tags     []string `json:"tags,omitempty"`
	Priority int      `json:"priority,omitempty"`
	Always   bool     `json:"always,omitempty"`
	Bytes    int      `json:"bytes"`
	// BodyLines / Headings 是"标题多、正文薄"的可读信号，只用于 specs 展示。
	BodyLines int `json:"bodyLines"`
	Headings  int `json:"headings"`
	// HasFrontmatter 表示是否带可选 frontmatter 扩展（上游文件都没有）
	HasFrontmatter bool `json:"hasFrontmatter"`
	// IndexRefs 是 index.md 指向的子文件路径
	IndexRefs []string `json:"indexRefs,omitempty"`
}

// SpecListResult 返回规范清单。
type SpecListResult struct {
	Packages   map[string]string `json:"packages,omitempty"`
	DefaultPkg string            `json:"defaultPackage,omitempty"`
	Entries    []SpecEntry       `json:"entries"`
	Layers     []string          `json:"layers,omitempty"`
}
