// `specrune-task` 服务：把「这个会话现在在哪个任务」交给下游消费者（workflow-lite 画布等）。
//
// 独立成文件是为了让 plugin.js 只留一行 import、一处 provide 与 assemble 里一小段。
// 数据来源是唯一的真相源：会话指针 `<repo>/.specrune/.runtime/sessions/<key>.json`
// 的 `current_task`，**不落盘任何副本**（req:plugins/dsh-plugin-conventions#derived-not-persisted）。
//
// 只交数据、不做解析：`taskRef` 原样返回，步骤进度、图怎么画都归消费者
// （req:plugins/dsh-plugin-conventions#prefer-peer-side）。
//
// 读路径的键与 Go 侧 `contextKeyFor` 对齐（`dsh_<归一后的 session id>`），并保留
// `readSessionCompat` 的旧键回退——归一前落盘的 `dsh_session-<id>.json` 不迁移也能命中。

import { existsSync, readFileSync, readdirSync, statSync } from "node:fs";
import { basename, isAbsolute, join, relative, resolve } from "node:path";

/** sessionId → repoRoot 缓存上限：对齐 volatileCache / lastPrompt 的 64 条惯例。 */
export const TASK_ROOT_LIMIT = 64;

/** status 的语义映射；画布只用 phase 绘制，status 保留原值。 */
export const TASK_PHASES = Object.freeze({
  planning: "plan",
  in_progress: "execute",
  completed: "finish",
});

/**
 * 造 `specrune-task` 服务。
 *
 * @param {object} options
 * @param {(sessionId: string) => string} options.contextKeyFor 会话键（与 Go 侧逐字一致）
 * @param {(message: string) => void} [options.debug] 调试日志（SPECRUNE_PLUGIN_DEBUG=1 才输出）
 */
export function createSpecruneTaskService({ contextKeyFor, debug = () => {} }) {
  /** 进程级缓存：会话必须先跑过一轮对话，assemble 才知道它的仓库根。 */
  const roots = new Map();
  /** sessionId（或通配 `'*'`）→ Set<cb>。 */
  const watchers = new Map();

  /** 记下会话的仓库根（FIFO 淘汰，命中时刷新次序）。 */
  const remember = (sessionId, repoRoot) => {
    if (!sessionId || !repoRoot) return;
    roots.delete(sessionId);
    if (roots.size >= TASK_ROOT_LIMIT) roots.delete(roots.keys().next().value);
    roots.set(sessionId, repoRoot);
  };

  /** 有几个订阅者。assemble 据此决定要不要干活——没有消费者就零 IO。 */
  const subscriberCount = () => {
    let count = 0;
    for (const set of watchers.values()) count += set.size;
    return count;
  };

  /** 会话指针文件：主键优先，miss 时回退旧键（与 Go 侧 readSessionCompat 同款，只读）。 */
  const sessionFile = (repoRoot, sessionId) => {
    const dir = join(repoRoot, ".specrune", ".runtime", "sessions");
    const key = contextKeyFor(sessionId);
    const primary = join(dir, `${key}.json`);
    if (existsSync(primary)) return primary;
    if (key.startsWith("dsh_")) {
      const legacy = join(dir, `dsh_session-${key.slice(4)}.json`);
      if (existsSync(legacy)) return legacy;
    }
    return primary;
  };

  /** 读 `current_task`；文件不存在、坏 JSON、空值一律当「没有任务」。 */
  const readTaskRef = (repoRoot, sessionId) => {
    try {
      const data = JSON.parse(readFileSync(sessionFile(repoRoot, sessionId), "utf8"));
      const ref = data && typeof data.current_task === "string" ? data.current_task.trim() : "";
      return ref;
    } catch (err) {
      debug(`specrune-task: 会话指针读不出（${err?.message || err}）`);
      return "";
    }
  };

  /**
   * 任务引用 → 绝对目录（只做最小推导，不做 Go 侧 ResolveTaskRef 的完整复刻）：
   * 绝对路径直接用；`tasks/` 开头补 `.specrune/`；裸名字补 `.specrune/tasks/`；其余按仓库根拼。
   * 目录不在时由 {@link findArchivedTaskDir} 再回退一次归档区。
   */
  const resolveTaskDir = (repoRoot, ref) => {
    const raw = String(ref || "").trim().replace(/\\/g, "/").replace(/^\.\//, "");
    if (!raw) return "";
    if (isAbsolute(raw)) return resolve(raw);
    if (raw.startsWith("tasks/")) return join(repoRoot, ".specrune", ...raw.split("/"));
    if (!raw.includes("/")) return join(repoRoot, ".specrune", "tasks", raw);
    return join(repoRoot, ...raw.split("/"));
  };

  /**
   * 归档回退：`tasks/<task>` 不存在时扫 `tasks/archive/<YYYY-MM>/<task>`——指针没清空、或旧格式
   * 仍指向 `tasks/<task>` 时，归档任务照样找得到。只对 `.specrune/tasks/` 的直接子目录做，
   * 别处的路径不猜（`taskRef` 仍原样返回）。
   */
  const findArchivedTaskDir = (repoRoot, taskDir) => {
    const tasksRoot = resolve(repoRoot, ".specrune", "tasks");
    if (resolve(taskDir, "..") !== tasksRoot) return "";
    const name = basename(taskDir);
    if (!name) return "";
    let months;
    try {
      months = readdirSync(join(tasksRoot, "archive"), { withFileTypes: true });
    } catch {
      return "";
    }
    for (const month of months) {
      if (!month.isDirectory()) continue;
      const candidate = join(tasksRoot, "archive", month.name, name);
      try {
        if (statSync(candidate).isDirectory()) return candidate;
      } catch {
        // 这个月没有它，继续找。
      }
    }
    return "";
  };

  /** 仓库边界：指针里的 `..` 不能把任务目录带出仓库（与 Go 侧 ResolveTaskRef 同一条纪律）。 */
  const isWithin = (repoRoot, target) => {
    const rel = relative(resolve(repoRoot), resolve(target));
    return rel === "" || (!rel.startsWith("..") && !isAbsolute(rel));
  };

  /** 读 task.json 的 title / status；读不出来就空对象（title 退回目录名）。 */
  const readTaskMeta = (taskDir) => {
    try {
      const data = JSON.parse(readFileSync(join(taskDir, "task.json"), "utf8"));
      return data && typeof data === "object" ? data : {};
    } catch (err) {
      debug(`specrune-task: task.json 读不出（${err?.message || err}）`);
      return {};
    }
  };

  /**
   * 这个会话现在在哪个任务。没有任务返回 `null`，任何异常都不抛。
   *
   * @returns {Promise<null | {
   *   taskRef: string, taskDir: string, repoRoot: string, title: string,
   *   status: string, phase: 'plan'|'execute'|'finish', stale: boolean
   * }>}
   */
  const currentTask = async (sessionId) => {
    try {
      const repoRoot = roots.get(sessionId);
      if (!repoRoot) {
        debug(`specrune-task: 会话 ${sessionId || "(无 id)"} 没有仓库根（还没跑过一轮对话）`);
        return null;
      }
      const taskRef = readTaskRef(repoRoot, sessionId);
      if (!taskRef) return null;
      let taskDir = resolveTaskDir(repoRoot, taskRef);
      // 越界按 stale 处理：无法判断时保守，不把仓库外的路径交给消费者。
      let stale = !isWithin(repoRoot, taskDir);
      if (!stale) {
        try {
          stale = !statSync(taskDir).isDirectory();
        } catch {
          stale = true;
        }
      }
      // 指针没清空 / 旧格式仍指向 `tasks/<task>`：目录不在时回退归档区，归档任务照样可跟随。
      if (stale && isWithin(repoRoot, taskDir)) {
        const archived = findArchivedTaskDir(repoRoot, taskDir);
        if (archived) {
          taskDir = archived;
          stale = false;
        }
      }
      const meta = stale ? {} : readTaskMeta(taskDir);
      const status = typeof meta.status === "string" ? meta.status : "";
      const title =
        (typeof meta.title === "string" && meta.title.trim()) || basename(taskDir);
      return {
        taskRef,
        taskDir,
        repoRoot,
        title,
        status,
        phase: TASK_PHASES[status] ?? "plan",
        stale,
      };
    } catch (err) {
      debug(`specrune-task: 读取任务失败：${err?.message || err}`);
      return null;
    }
  };

  /** 订阅任务切换；返回退订函数。 */
  const onTaskChange = (sessionId, cb) => {
    if (!sessionId || typeof cb !== "function") return () => {};
    let set = watchers.get(sessionId);
    if (!set) {
      set = new Set();
      watchers.set(sessionId, set);
    }
    set.add(cb);
    return () => {
      const current = watchers.get(sessionId);
      if (!current) return;
      current.delete(cb);
      if (current.size === 0) watchers.delete(sessionId);
    };
  };

  /**
   * 任务变化时通知订阅者。**每轮都通知、不按签名去重**：`phase` 只在任务状态切换时变，
   * 同 phase 内的步骤推进（`--step 1.1 → 1.2`）只有消费者每轮重读会话事件才看得见。
   * 消费者自己按 patch 签名决定要不要落动作（重复的通知是幂等的）。
   *
   * `'*'` 是通配订阅（画布不知道有哪些会话）：回调收到 `(task, sessionId)`，
   * 具体会话的订阅者也一样收到第二个参数（向后兼容）。
   */
  const notify = async (sessionId, task) => {
    const direct = watchers.get(sessionId);
    const all = watchers.get("*");
    const targets = new Set([...(direct ?? []), ...(all ?? [])]);
    if (targets.size === 0) return;
    for (const cb of targets) {
      // 回调可以是 async：Promise 的 rejection 也要兜住，否则会变成
      // unhandledRejection 终止宿主进程。只挂错误处理、不 await——消费者处理快慢
      // 不该拖慢注入链（assemble 每轮一次）。
      try {
        Promise.resolve(cb(task, sessionId)).catch((err) => {
          debug(`specrune-task: 订阅者回调抛错：${err?.message || err}`);
        });
      } catch (err) {
        debug(`specrune-task: 订阅者回调抛错：${err?.message || err}`);
      }
    }
  };

  /** 卸载时清空（插件 fiber 结束后不留订阅者）。 */
  const dispose = () => {
    roots.clear();
    watchers.clear();
  };

  return { currentTask, onTaskChange, subscriberCount, remember, notify, dispose };
}
