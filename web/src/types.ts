// 与守护进程 / Go 后端的 JSON 契约保持一一对应。
//
// 字段名严格对齐 core/internal/ipc/methods.go、core/internal/trellis/snapshot.go、
// core/internal/trellis/spec.go、core/internal/console/console.go 里的 struct tag，
// 漂移会让「看板显示的」和「落盘的 / 接口返回的」对不上。

export interface RepoStatus {
  root: string;
  alias?: string;
  developer?: string;
  activeTask?: string;
  activeTaskName?: string;
  activeStatus?: string;
  taskCount: number;
  specCount: number;
  lastActive?: string;
  missing?: boolean;
}

export interface SubagentEntry {
  id: string;
  role: string;
  taskRef?: string;
  pid: number;
  state: "running" | "succeeded" | "failed" | "cancelled" | string;
  startedAt: string;
  endedAt?: string;
  exitCode?: number | null;
  agentEnded: boolean;
  message?: string;
  toolsSeen?: string[];
  turnCount: number;
}

export interface StatusResult {
  daemonVersion: string;
  protocolVersion: number;
  pid: number;
  socketPath: string;
  runtimeDir: string;
  startedAt: string;
  uptimeSeconds: number;
  repos: RepoStatus[];
  snapshotCount: number;
  subagents: SubagentEntry[];
  watcherActive: boolean;
  consoleAddr?: string;
}

export interface SnapshotMeta {
  id: string;
  repoRoot: string;
  taskRef?: string;
  taskName?: string;
  agent?: string;
  contextKey?: string;
  createdAt: string;
  bytes: number;
  entryCount: number;
  droppedCount: number;
  stable: boolean;
  hash: string;
}

export interface SnapshotEntry {
  file: string;
  reason: string;
  source: string;
  bytes: number;
  truncated?: boolean;
}

export interface DroppedEntry {
  file: string;
  reason: string;
  source: string;
  bytes: number;
}

export interface SnapshotRecord {
  meta: SnapshotMeta;
  block: string;
  entries: SnapshotEntry[];
  dropped: DroppedEntry[];
  limits?: Record<string, number>;
}

export interface TaskSummary {
  dir: string;
  name: string;
  title: string;
  status: string;
  priority: string;
  assignee: string;
  package?: string;
  children: string[];
  parent?: string;
  childDone: number;
  createdAt?: string;
  completedAt?: string;
  hasPrd: boolean;
  hasDesign: boolean;
  hasImplement: boolean;
  contextCount: number;
  archived: boolean;
  archiveMonth?: string;
  active: boolean;
  path: string;
}

export interface SpecFile {
  path: string;
  package?: string;
  layer?: string;
  title?: string;
  isIndex: boolean;
  bytes: number;
  content: string;
  hasFrontmatter: boolean;
  scope?: string;
  globs?: string[];
  tags?: string[];
  priority?: number;
  always?: boolean;
  indexRefs?: string[];
}

// /api/task 返回的任务详情（对齐 core/internal/console/taskdetail.go 的 TaskDetail）。
export interface TaskDoc {
  content: string;
  bytes: number;
  truncated?: boolean;
}

export interface CtxRow {
  file: string;
  reason: string;
  example?: boolean;
}

export interface TaskContext {
  implement: CtxRow[];
  check: CtxRow[];
}

export interface TaskDetail {
  ref: string;
  dir: string;
  path: string;
  meta: Record<string, unknown>;
  files: Record<string, boolean>;
  docs: Record<string, TaskDoc>;
  context: TaskContext;
}

// /api/sessions 返回的是动态 map（见 trellis.ListSessions），这里宽松处理。
export interface SessionInfo {
  contextKey?: string;
  platform?: string;
  taskRef?: string;
  lastSeenAt?: string;
  [key: string]: unknown;
}

// /api/status 的整体包装（见 console.go 的 Snapshot 结构）。
export interface StatusSnapshot {
  daemon: StatusResult;
  daemonUp: boolean;
  repos: RepoStatus[];
  snapshots: SnapshotMeta[];
  serverTime: string;
  error?: string;
}

export interface TasksResponse {
  root: string;
  tasks: TaskSummary[];
  archive: TaskSummary[];
  active: string;
}

export interface SnapshotsResponse {
  snapshots: SnapshotMeta[];
}

export interface SpecsResponse {
  specs: SpecFile[];
}

export interface SessionsResponse {
  sessions: SessionInfo[];
}

export interface SubagentsResponse {
  subagents: SubagentEntry[];
  error?: string;
}

// SubagentEvent 是 SSE 上 subagent 事件的负载。
// 字段名对齐 Go 侧 internal/ipc/methods.go 的 SubagentEvent。
export interface SubagentEvent {
  id: string;
  role: string;
  // started | tool | message | progress | ended | failed
  event: string;
  detail?: string;
  tool?: string;
  percent?: number;
}
