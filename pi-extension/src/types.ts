// 与守护进程 IPC 契约的子集（仅扩展侧需要的那部分）。
//
// 字段名对齐 core/internal/ipc/methods.go。完整契约以 Go 侧为准；这里只节选
// 握手、注入、心跳、状态变更通知等扩展会用到的方法。

export const Methods = {
  DaemonPing: "daemon.ping",
  DaemonStatus: "daemon.status",
  DaemonShutdown: "daemon.shutdown",
  SessionHandshake: "session.handshake",
  ContextCompile: "context.compile",
  StateChanged: "state.changed",
  SubagentEvent: "subagent.event",
} as const;

export interface HandshakeParams {
  repoRoot: string;
  clientVersion?: string;
  protocolVersion?: number;
  contextKey?: string;
  platform?: string;
}

export interface HandshakeResult {
  repoRoot: string;
  repoRegistered: boolean;
  developer?: string;
  daemonVersion: string;
  protocolVersion: number;
  needsRestart: boolean;
  restartReason?: string;
}

export interface CompileParams {
  repoRoot: string;
  taskRef?: string;
  agent?: string;
  contextKey?: string;
  platform?: string;
  budget?: number;
}

export interface SnapshotEntryDTO {
  file: string;
  reason: string;
  source: string;
  bytes: number;
  truncated?: boolean;
}

export interface DroppedEntryDTO {
  file: string;
  reason: string;
  source: string;
  bytes: number;
}

export interface CompileResult {
  block: string;
  snapshotId: string;
  taskRef?: string;
  taskName?: string;
  agent?: string;
  bytes: number;
  budget: number;
  entries: SnapshotEntryDTO[];
  dropped: DroppedEntryDTO[];
  stable: boolean;
  previousSnapshotId?: string;
  compileMillis: number;
}

export interface PingResult {
  ok: boolean;
  daemonVersion: string;
  protocolVersion: number;
  uptime: string;
}

export interface StateChangedEvent {
  repoRoot?: string;
  kind: string;
  detail?: string;
}

export interface SubagentEventDTO {
  id: string;
  role: string;
  event: string;
  detail?: string;
  tool?: string;
  percent?: number;
}

// 守护进程推送的 JSON-RPC 错误对象。
export interface RpcErrorDTO {
  code: number;
  message: string;
  data?: unknown;
}
