import type {
  StatusSnapshot,
  TasksResponse,
  SnapshotsResponse,
  SnapshotRecord,
  SpecsResponse,
  SessionsResponse,
  SubagentsResponse,
} from "./types";

// 控制台后端（守护进程内嵌的只读 HTTP 服务）的所有端点封装。
// 后端严格只读：所有写操作都在 CLI / IPC 上，看板永远不是「另一个真相来源」。

const q = encodeURIComponent;

async function getJSON<T>(url: string): Promise<T> {
  const r = await fetch(url, { headers: { Accept: "application/json" } });
  const j = await r.json();
  if (!r.ok) {
    throw new Error(j && j.error ? j.error : `HTTP ${r.status}`);
  }
  return j as T;
}

export function fetchStatus(): Promise<StatusSnapshot> {
  return getJSON<StatusSnapshot>("/api/status");
}

export function fetchTasks(root: string): Promise<TasksResponse> {
  return getJSON<TasksResponse>(`/api/tasks?root=${q(root)}`).catch(() => ({
    root,
    tasks: [],
    archive: [],
    active: "",
  }));
}

export function fetchSnapshots(root: string): Promise<SnapshotsResponse> {
  return getJSON<SnapshotsResponse>(`/api/snapshots?root=${q(root)}`);
}

export function fetchSnapshot(root: string, id: string): Promise<SnapshotRecord> {
  return getJSON<SnapshotRecord>(`/api/snapshot?root=${q(root)}&id=${q(id)}`);
}

export function fetchSpecs(root: string, pkg?: string): Promise<SpecsResponse> {
  const qs = pkg ? `&package=${q(pkg)}` : "";
  return getJSON<SpecsResponse>(`/api/specs?root=${q(root)}${qs}`).catch(() => ({
    specs: [],
  }));
}

export function fetchSessions(root: string): Promise<SessionsResponse> {
  return getJSON<SessionsResponse>(`/api/sessions?root=${q(root)}`);
}

export function fetchSubagents(): Promise<SubagentsResponse> {
  return getJSON<SubagentsResponse>("/api/subagents").catch(() => ({
    subagents: [],
    error: "守护进程未运行",
  }));
}

// 订阅 SSE 推送。后端在状态变化时推 `changed`，并有 5s 兜底 `tick`；
// 任意一个都触发一次刷新。返回取消函数。
export function subscribeEvents(onChange: () => void): () => void {
  let es: EventSource | null = null;
  try {
    es = new EventSource("/api/events");
    let pending: number | null = null;
    const fire = () => {
      if (pending !== null) return;
      pending = window.setTimeout(() => {
        pending = null;
        onChange();
      }, 150);
    };
    es.addEventListener("changed", fire);
    es.addEventListener("tick", fire);
    es.addEventListener("error", () => {
      /* EventSource 自行重连 */
    });
  } catch {
    const id = window.setInterval(onChange, 5000);
    return () => window.clearInterval(id);
  }
  return () => {
    if (es) es.close();
  };
}
