import type {
  StatusSnapshot,
  TasksResponse,
  SnapshotsResponse,
  SnapshotRecord,
  SpecsResponse,
  SessionsResponse,
  SubagentsResponse,
  SubagentEvent,
  TaskDetail,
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

// fetchTask 拉单个任务的详情。ref 语义与 CLI 一致：
// 活跃 = 目录名；归档 = archive/<月>/<目录>。前端不做路径拼接。
export function fetchTask(root: string, ref: string): Promise<TaskDetail> {
  return getJSON<TaskDetail>(`/api/task?root=${q(root)}&ref=${q(ref)}`);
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

// EventHandlers 是 SSE 的三类事件的去向。
export interface EventHandlers {
  // onChange 在任何「可能变了」的信号到达时被调用（含 5s 兜底 tick）。
  onChange: () => void;
  // onSubagent 收到子代理的流式进度事件。
  onSubagent?: (ev: SubagentEvent) => void;
}

// 订阅 SSE 推送。
//
// 三类事件：
//   changed   守护进程广播「状态变了」（任务/会话/快照被改写），或 5s 兜底 tick
//   subagent  子代理的流式进度，带 role / event / percent
//   tick      保留兼容：后端早期版本推的是 tick
//
// 返回取消函数。
export function subscribeEvents(h: EventHandlers): () => void {
  let es: EventSource | null = null;
  try {
    es = new EventSource("/api/events");
    let pending: number | null = null;
    const fire = () => {
      // 去抖：一次批量写操作会打出一串通知，逐个刷等于替用户做了一轮
      // 分布式压力测试，而画面到最后都是一样的。
      if (pending !== null) return;
      pending = window.setTimeout(() => {
        pending = null;
        h.onChange();
      }, 150);
    };
    es.addEventListener("changed", fire);
    es.addEventListener("tick", fire);
    es.addEventListener("subagent", (e) => {
      if (!h.onSubagent) return;
      try {
        h.onSubagent(JSON.parse((e as MessageEvent).data) as SubagentEvent);
      } catch {
        // 数据不是合法 JSON：丢掉这一条即可，下一次刷新会把画面纠正回来。
        // 这里不重试也不报错——一条进度事件没有那么重要。
      }
      fire();
    });
    es.addEventListener("error", () => {
      /* EventSource 自行重连 */
    });
  } catch {
    const id = window.setInterval(h.onChange, 5000);
    return () => window.clearInterval(id);
  }
  return () => {
    if (es) es.close();
  };
}
