import type {
  StatusSnapshot,
  TasksResponse,
  SnapshotsResponse,
  SnapshotRecord,
  SpecsResponse,
  SessionsResponse,
  TaskDetail,
} from "./types";

// 控制台后端（`specrune console` 内嵌的只读 HTTP 服务）的所有端点封装。
// 后端严格只读：所有写操作都在 CLI 上，看板永远不是「另一个真相来源」。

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

// EventHandlers 是 SSE 的事件的去向。
export interface EventHandlers {
  // onChange 在任何「可能变了」的信号到达时被调用（含 5s 兜底 tick）。
  onChange: () => void;
}

// 订阅 SSE 推送。
//
// 后端只推两类内容：5s tick（前端对它整页刷新）与 25s 心跳注释。
// 没有「状态变了」的即时广播——那需要常驻进程监听磁盘，已随守护进程
// 删除。5s tick 是唯一的刷新源（需求规格 §4.5 的设计好的降级形态）。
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
    es.addEventListener("tick", fire);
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
