package ipc

import "specrune/internal/trellis"

// 方法名常量。集中定义避免服务端与客户端写错字符串。
const (
	MethodDaemonPing     = "daemon.ping"
	MethodDaemonStatus   = "daemon.status"
	MethodDaemonReload   = "daemon.reload"
	MethodDaemonShutdown = "daemon.shutdown"

	MethodSessionHandshake = "session.handshake"
	MethodSessionContext   = "session.context"
	MethodSessionRecord    = "session.record"

	MethodContextCompile  = "context.compile"
	MethodContextPackages = "context.packages"
	MethodContextSpecList = "context.specList"

	MethodWorkflowPhase = "workflow.phase"
	MethodWorkflowState = "workflow.state"

	MethodTaskList        = "task.list"
	MethodTaskGet         = "task.get"
	MethodTaskCreate      = "task.create"
	MethodTaskStart       = "task.start"
	MethodTaskCurrent     = "task.current"
	MethodTaskFinish      = "task.finish"
	MethodTaskArchive     = "task.archive"
	MethodTaskRename      = "task.rename"
	MethodTaskAddContext  = "task.addContext"
	MethodTaskListContext = "task.listContext"
	MethodTaskValidate    = "task.validate"
	MethodTaskAddSubtask  = "task.addSubtask"
	MethodTaskRmSubtask   = "task.removeSubtask"
	MethodTaskSetBranch   = "task.setBranch"
	MethodTaskSetScope    = "task.setScope"
	MethodTaskSetMeta     = "task.setMeta"

	MethodSnapshotList = "snapshot.list"
	MethodSnapshotGet  = "snapshot.get"
	MethodSnapshotDiff = "snapshot.diff"

	MethodRepoRegister   = "repo.register"
	MethodRepoList       = "repo.list"
	MethodRepoUnregister = "repo.unregister"
	MethodRepoPrune      = "repo.prune"

	MethodSubagentList = "subagent.list"

	// 服务端 → 客户端
	NotifySubagentEvent = "subagent.event"
	NotifyStateChanged  = "state.changed"
)

// PingResult 是 daemon.ping 的返回。
type PingResult struct {
	OK              bool   `json:"ok"`
	DaemonVersion   string `json:"daemonVersion"`
	ProtocolVersion int    `json:"protocolVersion"`
	Uptime          string `json:"uptime"`
}

// RepoStatus 描述一个已注册仓库的状态。
type RepoStatus struct {
	Root           string `json:"root"`
	Alias          string `json:"alias,omitempty"`
	Developer      string `json:"developer,omitempty"`
	ActiveTask     string `json:"activeTask,omitempty"`
	ActiveTaskName string `json:"activeTaskName,omitempty"`
	ActiveStatus   string `json:"activeStatus,omitempty"`
	TaskCount      int    `json:"taskCount"`
	SpecCount      int    `json:"specCount"`
	LastActive     string `json:"lastActive,omitempty"`
	Missing        bool   `json:"missing,omitempty"`
}

// RepoPruneResult 是 repo.prune 的返回：被剪除的仓库根（已排序）。
type RepoPruneResult struct {
	Removed []string `json:"removed"`
}

// StatusResult 是 daemon.status 的返回。
type StatusResult struct {
	DaemonVersion   string          `json:"daemonVersion"`
	ProtocolVersion int             `json:"protocolVersion"`
	PID             int             `json:"pid"`
	SocketPath      string          `json:"socketPath"`
	RuntimeDir      string          `json:"runtimeDir"`
	StartedAt       string          `json:"startedAt"`
	UptimeSeconds   float64         `json:"uptimeSeconds"`
	Repos           []RepoStatus    `json:"repos"`
	SnapshotCount   int             `json:"snapshotCount"`
	Subagents       []SubagentEntry `json:"subagents"`
	WatcherActive   bool            `json:"watcherActive"`
	// TokenEnforced 表示本次请求实际经过了访问令牌校验。
	// 为 false 有且只有一个成因：令牌文件在启动时读/写失败，守护进程
	// 降级为无鉴权（目录 ACL / peer-UID 仍在兜底）。这是安全姿态的
	// 降级，必须可见而不是可被发现——见规格 §3.4。
	TokenEnforced bool   `json:"tokenEnforced"`
	ConsoleAddr   string `json:"consoleAddr,omitempty"`
}

// HandshakeParams 是 session.handshake 的入参。
type HandshakeParams struct {
	RepoRoot        string `json:"repoRoot"`
	ClientVersion   string `json:"clientVersion,omitempty"`
	ProtocolVersion int    `json:"protocolVersion,omitempty"`
	ContextKey      string `json:"contextKey,omitempty"`
	Platform        string `json:"platform,omitempty"`
}

// HandshakeResult 告诉客户端当前仓库状态与是否需要重启守护进程。
type HandshakeResult struct {
	RepoRoot        string `json:"repoRoot"`
	RepoRegistered  bool   `json:"repoRegistered"`
	Developer       string `json:"developer,omitempty"`
	DaemonVersion   string `json:"daemonVersion"`
	ProtocolVersion int    `json:"protocolVersion"`
	NeedsRestart    bool   `json:"needsRestart"`
	RestartReason   string `json:"restartReason,omitempty"`
}

// SessionContextParams 是 session.context 的入参（兼容 get_context.py）。
type SessionContextParams struct {
	RepoRoot string `json:"repoRoot"`
	// Mode 取 "default" | "record" | "packages" | "phase"
	Mode       string `json:"mode,omitempty"`
	Step       string `json:"step,omitempty"`
	Platform   string `json:"platform,omitempty"`
	ContextKey string `json:"contextKey,omitempty"`
	WantJSON   bool   `json:"wantJson,omitempty"`
}

// SessionContextResult 同时返回文本与结构化两种形态。
type SessionContextResult struct {
	Mode string `json:"mode"`
	Text string `json:"text"`
	JSON any    `json:"json,omitempty"`
	// Stable / Volatile 是 mode="split" 的两段产物。拆成两个字段而不是让调用方
	// 连发两次 mode=stable/volatile，是因为 BuildSessionContext 每次都要跑 git
	// （status / for-each-ref / log），两次调用等于把 git 成本翻倍——而逐轮注入
	// 的超时预算只有 200ms（§4.3-3），翻倍直接把它顶穿。构建一次、渲染两次
	// 是这里的正确形状。
	Stable   string `json:"stable,omitempty"`
	Volatile string `json:"volatile,omitempty"`
	// Source 是活跃任务来源，形如 "session:<key>" / "none"
	Source string `json:"source,omitempty"`
	// Status 是用于逐轮面包屑的状态标识（no_task / planning / in_progress ...）
	Status string `json:"status,omitempty"`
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
}

// Options 把 IPC 入参转成数据层的记录选项。
func (p SessionRecordParams) Options() trellis.SessionRecordOptions {
	return trellis.SessionRecordOptions{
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
	}
}

// SessionRecordResult 直接别名到数据层：它既是 IPC 契约也是落盘行为的描述，
// 两份定义漂移会让看板显示的与磁盘上的对不上。
type SessionRecordResult = trellis.SessionRecordResult

// CompileParams 是 context.compile 的入参。
type CompileParams struct {
	RepoRoot string `json:"repoRoot"`
	TaskRef  string `json:"taskRef,omitempty"`
	// Agent 取 "implement" | "check" | "research" | ""
	Agent      string `json:"agent,omitempty"`
	ContextKey string `json:"contextKey,omitempty"`
	Platform   string `json:"platform,omitempty"`
	// Budget 是注入块的字节预算，0 表示用配置默认值。
	Budget int `json:"budget,omitempty"`
}

// 快照相关类型直接别名到数据层。
//
// 别名而不是复制：这些结构既是 IPC 契约也是磁盘格式，两份定义一旦漂移
// 就会让「看板显示的」和「落盘的」对不上，而那种不一致极难察觉。
type (
	SnapshotEntry = trellis.SnapshotEntry
	DroppedEntry  = trellis.DroppedEntry
	SnapshotMeta  = trellis.SnapshotMeta
	DiffLine      = trellis.DiffLine
	SnapshotDiff  = trellis.SnapshotDiff
)

// CompileResult 是 context.compile 的返回。
type CompileResult struct {
	Block      string          `json:"block"`
	SnapshotID string          `json:"snapshotId"`
	TaskRef    string          `json:"taskRef,omitempty"`
	TaskName   string          `json:"taskName,omitempty"`
	Agent      string          `json:"agent,omitempty"`
	Bytes      int             `json:"bytes"`
	Budget     int             `json:"budget"`
	Entries    []SnapshotEntry `json:"entries"`
	Dropped    []DroppedEntry  `json:"dropped"`
	// Stable 表示本次注入块与前一次是否逐字节相同（前缀缓存友好性）
	Stable             bool   `json:"stable"`
	PreviousSnapshotID string `json:"previousSnapshotId,omitempty"`
	CompileMillis      int64  `json:"compileMillis"`
}

// TaskSummary 是任务的精简视图（列表与看板用）。
type TaskSummary struct {
	Dir          string   `json:"dir"`
	Name         string   `json:"name"`
	Title        string   `json:"title"`
	Status       string   `json:"status"`
	Priority     string   `json:"priority"`
	Assignee     string   `json:"assignee"`
	Package      string   `json:"package,omitempty"`
	Children     []string `json:"children"`
	Parent       string   `json:"parent,omitempty"`
	ChildDone    int      `json:"childDone"`
	CreatedAt    string   `json:"createdAt,omitempty"`
	CompletedAt  string   `json:"completedAt,omitempty"`
	HasPRD       bool     `json:"hasPrd"`
	HasDesign    bool     `json:"hasDesign"`
	HasImplement bool     `json:"hasImplement"`
	ContextCount int      `json:"contextCount"`
	Archived     bool     `json:"archived"`
	ArchiveMonth string   `json:"archiveMonth,omitempty"`
	// Active 表示这是当前会话的活跃任务
	Active bool   `json:"active"`
	Path   string `json:"path"`
}

// TaskListResult 是任务列表结果。
type TaskListResult struct {
	Tasks       []TaskSummary `json:"tasks"`
	Archive     []TaskSummary `json:"archive"`
	TotalActive int           `json:"totalActive"`
}

// TaskCreateParams 是 task.create 的入参。
type TaskCreateParams struct {
	RepoRoot    string `json:"repoRoot"`
	Title       string `json:"title"`
	Slug        string `json:"slug,omitempty"`
	Description string `json:"description,omitempty"`
	Priority    string `json:"priority,omitempty"`
	Package     string `json:"package,omitempty"`
	Parent      string `json:"parent,omitempty"`
	Assignee    string `json:"assignee,omitempty"`
	ContextKey  string `json:"contextKey,omitempty"`
	Platform    string `json:"platform,omitempty"`
	BaseBranch  string `json:"baseBranch,omitempty"`
	// 行为开关跨 IPC 保真（§16.2）：CLI 发了、daemon 必须消费，
	// 否则 --no-start / --force / --meta 在守护进程路径下静默失效。
	Force   bool              `json:"force,omitempty"`
	NoStart bool              `json:"noStart,omitempty"`
	Meta    map[string]string `json:"meta,omitempty"`
}

// TaskMutateParams 是多数任务变更类方法的通用入参。
type TaskMutateParams struct {
	RepoRoot   string `json:"repoRoot"`
	TaskRef    string `json:"taskRef"`
	ContextKey string `json:"contextKey,omitempty"`
	Platform   string `json:"platform,omitempty"`
	Value      string `json:"value,omitempty"`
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

// AddContextParams 是 task.addContext 的入参。
type AddContextParams struct {
	RepoRoot string `json:"repoRoot"`
	TaskRef  string `json:"taskRef"`
	Action   string `json:"action"` // implement | check
	File     string `json:"file"`
	Reason   string `json:"reason"`
}

// ContextEntry 是 jsonl 里的一行。
type ContextEntry struct {
	File   string `json:"file"`
	Reason string `json:"reason"`
	// Example 标记这是上游留下的种子行（`{"_example": ...}`），消费端跳过
	Example bool `json:"-"`
}

// ContextCompileOut 是 `specrune context compile --json` 的单行 stdout 契约。
// 字段名即 JSON 键：扩展派发子代理时按 role/task/context/snapshotId 解析
// （§4.5），四个键恒在，消费方不需要判缺。
type ContextCompileOut struct {
	Role       string `json:"role"`
	Task       string `json:"task"`
	Context    string `json:"context"`
	SnapshotID string `json:"snapshotId"`
}

// SubagentEntry 描述一个子代理运行实例。
type SubagentEntry struct {
	ID         string   `json:"id"`
	Role       string   `json:"role"`
	TaskRef    string   `json:"taskRef,omitempty"`
	PID        int      `json:"pid"`
	State      string   `json:"state"` // running | succeeded | failed | cancelled
	StartedAt  string   `json:"startedAt"`
	EndedAt    string   `json:"endedAt,omitempty"`
	ExitCode   *int     `json:"exitCode,omitempty"`
	AgentEnded bool     `json:"agentEnded"`
	Message    string   `json:"message,omitempty"`
	ToolsSeen  []string `json:"toolsSeen,omitempty"`
	TurnCount  int      `json:"turnCount"`
}

// SubagentEvent 是 subagent.event 通知的负载。
type SubagentEvent struct {
	ID      string `json:"id"`
	Role    string `json:"role"`
	Event   string `json:"event"` // started | tool | message | progress | ended | failed
	Detail  string `json:"detail,omitempty"`
	Tool    string `json:"tool,omitempty"`
	Percent int    `json:"percent,omitempty"`
}

// StateChangedEvent 是 state.changed 通知的负载。
type StateChangedEvent struct {
	RepoRoot string `json:"repoRoot,omitempty"`
	Kind     string `json:"kind"` // task | session | snapshot | repo | subagent
	Detail   string `json:"detail,omitempty"`
}

// PhaseParams 是 workflow.phase 的入参。
type PhaseParams struct {
	RepoRoot   string `json:"repoRoot"`
	Step       string `json:"step,omitempty"`
	Platform   string `json:"platform,omitempty"`
	ContextKey string `json:"contextKey,omitempty"`
}

// PhaseResult 返回 workflow.md 的片段与从实时状态推导出的面包屑。
type PhaseResult struct {
	Text       string `json:"text"`
	Status     string `json:"status"`
	Breadcrumb string `json:"breadcrumb"`
	Phase      string `json:"phase"`
}

// WorkflowStateParams 是 workflow.state 的入参（逐轮面包屑）。
type WorkflowStateParams struct {
	RepoRoot   string `json:"repoRoot"`
	ContextKey string `json:"contextKey,omitempty"`
	Platform   string `json:"platform,omitempty"`
	Prompt     string `json:"prompt,omitempty"`
}

// WorkflowStateResult 是逐轮注入的内容。
type WorkflowStateResult struct {
	Status  string `json:"status"`
	Block   string `json:"block"`
	Skipped bool   `json:"skipped,omitempty"`
	Reason  string `json:"reason,omitempty"`
}

// RepoRegisterParams 是 repo.register 的入参。
type RepoRegisterParams struct {
	Root  string `json:"root"`
	Alias string `json:"alias,omitempty"`
}

// RepoListResult 返回已注册仓库。
type RepoListResult struct {
	Repos []RepoStatus `json:"repos"`
}

// SpecListParams 是 context.specList 的入参。
type SpecListParams struct {
	RepoRoot string `json:"repoRoot"`
	Package  string `json:"package,omitempty"`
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
