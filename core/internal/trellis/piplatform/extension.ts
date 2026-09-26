/**
 * SpecRune — Pi Agent 扩展
 *
 * 职责边界（有意做窄）：这个文件不做任何领域逻辑。
 * 会话上下文编译、任务状态推导、注入快照留存，全部在 SpecRune 守护进程里；
 * 子代理的运输层是 pi-subagents 的进程内派发服务（§4.5）。扩展只做四件事：
 *   1. 解析项目根；
 *   2. 按 Pi 的事件契约转发；
 *   3. 把结果摆到 Pi 能消费的位置；
 *   4. 派发子代理：先异步调 `context compile` 拿编译产物与快照 id，
 *      再交给 pi-subagents 起进程内子会话并等待终态。
 *
 * 上游 Trellis 的等价扩展有 2100 余行，因为它在扩展进程内重新实现了一遍
 * 上下文编译（YAML 解析、JSONL 读取、路径归一化）。那份实现与它命令行侧的
 * 版本是两套代码，长期必然漂移——同一个字段在两处被解释成不同含义时，
 * 没有任何测试会失败，只会有一个用户报告「注入的内容不对」。
 *
 * 三个必须遵守的契约：
 *
 * 1. systemPrompt 里只放逐字节稳定的内容。
 *    provider 的 prefix cache 在 system prompt 任何字节变化时从第 0 字节
 *    失效。把逐轮变化的进度塞进去，等于每一轮都让缓存全部重算。所以
 *    会话上下文进 systemPrompt（每个会话算一次就不再变），逐轮变化的内容
 *    走持久化消息（append-only 历史，不进前缀）。
 *
 * 2. CLI 调用全部异步。
 *    曾经 `specrune_subagent` 同步等待子代理跑完（阻塞 pi 主进程事件循环，
 *    上限 30 分钟，派发期间 TUI 完全卡死）。
 *    现在扩展内禁止任何同步 exec：编译走 execFile 异步（毫秒级），
 *    等待子代理走事件订阅 + 轮询，主进程始终可响应。
 *
 * 3. 子会话里不激活工作流（递归闸门）。
 *    进程内子会话与父会话共享进程环境，环境变量闸门因此失效。替代判据：
 *    pi-subagents（以及 /fork、/clone）创建的子会话经 newSession({parentSession})
 *    产生，会话头首行含 parentSession 字段——扩展在 session_start 读该字段，
 *    是子会话就摘除 specrune_subagent、不做工作流注入。判定宁漏关不误关：
 *    读失败按主会话处理并告警，误关会让主会话失去派发能力。
 */

import { execFile } from "node:child_process";
import { existsSync, statSync } from "node:fs";
import { dirname, join, resolve } from "node:path";
import { promisify } from "node:util";

const execFileAsync = promisify(execFile);
const BIN = (process.env.SPECRUNE_BIN || "").trim() || "specrune";
const TURN_CACHE_MS = 1500;
const CLI_TIMEOUT_MS = 20000;
const RUNTIME_CONTEXT_TYPE = "specrune-runtime-context";
const TOOL_NAME = "specrune_subagent";

// 与守护进程侧 trellis.InjectionSentinel 同值：编译产物不含哨兵，由扩展
// 置于 prompt 之首，保持「上下文块可被识别去重」的约定（§4.3-2）。
const INJECTION_SENTINEL = "<!-- trellis-hook-injected -->";

// ── pi-subagents 进程内服务（§4.5） ──────────────────────────────────

interface SubagentRecord {
  id: string;
  type: string;
  status: "queued" | "running" | "completed" | "steered" | "aborted" | "stopped" | "error";
  result?: string;
  error?: string;
}

interface SubagentsService {
  spawn(type: string, prompt: string, options?: { description?: string; foreground?: boolean }): string;
  getRecord(id: string): SubagentRecord | undefined;
  abort(id: string): boolean;
}

// 服务经 Symbol.for 发布在 globalThis（pi-subagents 的跨扩展公共接缝）。
// 不走动态 import：扩展落在项目目录里，模块解析看不到 agent 级 npm 树，
// 而发布路径对「装没装、开没开」的判定语义完全一致。
const SUBAGENTS_SERVICE_KEY = Symbol.for("@gotgenes/pi-subagents:service");

function getSubagentsService(): SubagentsService | undefined {
  return (globalThis as Record<symbol, unknown>)[SUBAGENTS_SERVICE_KEY] as
    | SubagentsService
    | undefined;
}

// 终态集合与状态映射对齐 pi-subagents 的 SubagentStatus：completed 之外
// 的终态（error / aborted / stopped）全部按失败呈现，绝不把「体面地失败」
// 当成功报给模型。
const TERMINAL_STATES = new Set(["completed", "aborted", "stopped", "error"]);
const POLL_INTERVAL_MS = 500;

interface PiContext {
  cwd?: string;
  sessionId?: string;
  ui?: { notify?: (message: string, level?: string) => void };
  sessionManager?: {
    getHeader?: () => { parentSession?: string } | null | undefined;
  };
}

interface PiToolResult {
  content: Array<{ type: "text"; text: string }>;
  details?: Record<string, unknown>;
  isError?: boolean;
}

interface SubagentInput {
  agent?: string;
  prompt?: string;
  task?: string;
  timeout?: number;
}

interface PiApi {
  registerTool?: (tool: Record<string, unknown>) => void;
  on?: (
    event: string,
    handler: (event: unknown, ctx?: PiContext) => unknown,
  ) => void;
  getActiveTools?: () => string[];
  setActiveTools?: (names: string[]) => void;
  events?: {
    on?: (
      channel: string,
      handler: (data: unknown) => void,
    ) => void | (() => void);
  };
}

// ── 项目根解析 ────────────────────────────────────────────────────────

/**
 * 从起始目录向上找到第一个含 `.trellis/` 的目录。
 *
 * `.trellis` 必须是**目录**才认。同名文件不是项目标记；接受它会让解析
 * 停在一个并不含任何工作流的位置，之后所有路径都偏。
 */
function findRoot(start: string): string {
  const origin = resolve(start);
  let cur = origin;
  for (;;) {
    const marker = join(cur, ".trellis");
    try {
      if (existsSync(marker) && statSync(marker).isDirectory()) return cur;
    } catch {
      // 权限问题按「这里没有标记」处理，继续向上找。
    }
    const parent = dirname(cur);
    if (parent === cur) return origin;
    cur = parent;
  }
}

/**
 * 用会话工作目录解析根，而不是进程启动目录。
 *
 * 在 pi-web / RPC / 多项目宿主里，两者并不相同——用进程 cwd 会让
 * `.pi/agents/` 的查找落到错误的项目上，或者干脆找不到。
 */
function resolveRoot(ctx?: PiContext): string {
  return findRoot(ctx?.cwd || process.cwd());
}

function isSpecruneProject(root: string): boolean {
  try {
    const marker = join(root, ".trellis");
    return existsSync(marker) && statSync(marker).isDirectory();
  } catch {
    return false;
  }
}

// ── 会话标识 ──────────────────────────────────────────────────────────

const KEY_FIELDS = [
  "sessionId",
  "session_id",
  "sessionID",
  "contextId",
  "context_id",
  "conversationId",
];

/** 在嵌套对象里按字段名捞出第一个非空字符串。 */
function lookup(value: unknown, depth = 0): string | null {
  if (depth > 3 || !value || typeof value !== "object") return null;
  const obj = value as Record<string, unknown>;
  for (const k of KEY_FIELDS) {
    const v = obj[k];
    if (typeof v === "string" && v.trim()) return v.trim();
  }
  for (const nested of ["session", "context", "input", "properties", "event"]) {
    const found = lookup(obj[nested], depth + 1);
    if (found) return found;
  }
  return null;
}

let fallbackKey: string | null = null;

/**
 * 解析会话标识。
 *
 * 拿不到就退化成一个进程级标识，并且**明确知道这是退化的**：多窗口并行时
 * 进程级标识会把两个会话认成同一个。上游用 #549 / #608 / #511 / #415 四个
 * 缺陷证明了按「候选文件数量」猜会话是有害的，所以这里不猜，只记录。
 */
function getKey(event: unknown, ctx?: PiContext): string {
  const fromEvent = lookup(event);
  if (fromEvent) return fromEvent;
  const fromCtx = lookup(ctx);
  if (fromCtx) return fromCtx;
  // 变量名必须与 Go 侧权威名一致（trellis.EnvContextID，§13.3 契约表）。
  // 曾写成 SPECRUNE_CONTEXT_ID，CLI 从不读这个名字——注入了也等于没注入，
  // task start/finish 全部降级。改名时同步守护测试 TestPiExtensionSessionBridge。
  const fromEnv = (process.env.TRELLIS_CONTEXT_ID || "").trim();
  if (fromEnv) return fromEnv;
  if (!fallbackKey) fallbackKey = `pi_process_${process.pid}`;
  return fallbackKey;
}

/**
 * 递归闸门判定：本会话是否为子会话。
 *
 * 判据是会话头的 parentSession 字段（pi-subagents 与 /fork /clone 同一
 * 机制产生）。读失败一律按主会话处理并留下警告——闸门宁可漏关不可误关。
 */
function isChildSession(ctx?: PiContext): boolean {
  try {
    const header = ctx?.sessionManager?.getHeader?.();
    return typeof header?.parentSession === "string" && header.parentSession.length > 0;
  } catch (err) {
    console.warn(
      "[specrune] 读取会话头失败，按主会话处理（递归闸门未关闭）:",
      err,
    );
    return false;
  }
}

// ── CLI 调用（全部异步） ─────────────────────────────────────────────

async function runCli(args: string[], root: string, timeout: number): Promise<string> {
  const { stdout } = await execFileAsync(BIN, args, {
    cwd: root,
    encoding: "utf8",
    timeout,
    // windowsHide：钩子在无控制台可继承的宿主（RPC/GUI 集成）里跑时，
    // 每次派生 console 程序都会让系统分配一个新控制台——用户看到
    // 的就是闪黑框。CREATE_NO_WINDOW 等价物让子进程根本不分配控制台。
    windowsHide: true,
    maxBuffer: 32 * 1024 * 1024,
    env: { ...process.env, SPECRUNE_REPO: root },
  });
  return stdout;
}

/** 调用失败返回空串：钩子失败必须静默降级，不能打断用户的这一轮提问。 */
async function safeCli(args: string[], root: string): Promise<string> {
  try {
    return (await runCli(args, root, CLI_TIMEOUT_MS)).trim();
  } catch {
    return "";
  }
}

function shellQuote(v: string): string {
  return `'${v.replace(/'/g, `'\\''`)}'`;
}

function psQuote(v: string): string {
  // PowerShell 单引号字面量：内部单引号只能双写转义，不支持 POSIX 的
  // 跨引号拼接。会话 id 通常不含单引号，但桥接代码不能赌这一点。
  return `'${v.replace(/'/g, "''")}'`;
}

function hasContextExport(cmd: string): boolean {
  const t = cmd.trimStart();
  // 两组前缀对应两个 shell 工具：bash（POSIX）与 powershell（Windows）。
  // 漏掉任何一组，对应平台的命令会被重复注入前缀。
  return (
    /^export\s+TRELLIS_CONTEXT_ID=/.test(t) ||
    /^TRELLIS_CONTEXT_ID=/.test(t) ||
    /^env\s+.*TRELLIS_CONTEXT_ID=/.test(t) ||
    /^\$env:TRELLIS_CONTEXT_ID\s*=/.test(t)
  );
}

// ── 子代理定义 ────────────────────────────────────────────────────────

const AGENT_ROLES: Record<string, string> = {
  "specrune-implement": "implement",
  implement: "implement",
  "specrune-check": "check",
  check: "check",
  "specrune-research": "research",
  research: "research",
};

function normalizeAgent(name: string): string {
  return name.trim().toLowerCase();
}

function roleOf(agent: string): string | null {
  return AGENT_ROLES[agent] || null;
}

/** 只有 `.pi/agents/<name>.md` 存在的名字才是工作流代理。 */
function hasDefinition(root: string, agent: string): boolean {
  try {
    return existsSync(join(root, ".pi", "agents", `${agent}.md`));
  } catch {
    return false;
  }
}

// ── 缓存 ──────────────────────────────────────────────────────────────

// 按「会话 + 项目根」做键。一个会话的生命周期里 cwd 可能变化
// （项目切换、多项目宿主），只按会话键会让 A 项目的启动上下文泄进 B 项目。
// 值是 Promise：CLI 调用异步化后，用 in-flight 去重避免同一轮并发重算。
const startupCache = new Map<string, Promise<string>>();
const lastTurn = new Map<string, string>();
let turnCache: { key: string; at: number; text: string } | null = null;

function scopedKey(key: string, root: string): string {
  return `${key}::${root}`;
}

function startupContext(key: string, root: string): Promise<string> {
  let cached = startupCache.get(key);
  if (!cached) {
    // 这个值会被写进 systemPrompt，所以每个「会话+根」只算一次，
    // 之后即使磁盘上的任务变了也不重算——变化通过消息通道送达。
    cached = safeCli(["context", "--context-key", key], root);
    startupCache.set(key, cached);
  }
  return cached;
}

async function turnBreadcrumb(key: string, root: string): Promise<string> {
  const now = Date.now();
  if (turnCache && turnCache.key === key && now - turnCache.at < TURN_CACHE_MS) {
    return turnCache.text;
  }
  // 一轮里 before_agent_start 可能被触发多次（重试、多代理启动），
  // 短的合并窗口避免同一轮里反复起进程。
  const text = await safeCli(["inject", "--quiet", "--context-key", key], root);
  turnCache = { key, at: now, text };
  return text;
}

// ── 子代理派发（编译—派发两步模型，§4.5） ────────────────────────────

interface WaitOutcome {
  state: "completed" | "failed" | "aborted" | "timeout";
  record: SubagentRecord | null;
}

/**
 * spawn 一个进程内子代理并等待终态。
 *
 * 等待有三重保险：
 *   1. pi.events 订阅 subagents:completed / failed（先订阅后 spawn，
 *      两者在同一轮事件循环里同步完成，事件派发不可能插进中间）；
 *   2. getRecord 每 500ms 轮询兜底——事件丢失（宿主不发、订阅失败）
 *      也不能让等待悬挂；
 *   3. timeoutMs > 0 时到点 abort，外层信号中止同样映射为 abort。
 */
function dispatchSubagent(
  pi: PiApi,
  svc: SubagentsService,
  agentType: string,
  prompt: string,
  description: string,
  timeoutMs: number,
  signal: AbortSignal | undefined,
  onUpdate?: (r: PiToolResult) => void,
): Promise<WaitOutcome> {
  let agentId: string | null = null;
  let settled = false;
  let timer: ReturnType<typeof setTimeout> | undefined;
  let poll: ReturnType<typeof setInterval> | undefined;
  const offs: Array<() => void> = [];

  return new Promise<WaitOutcome>((resolveWait) => {
    const finish = (state: WaitOutcome["state"], record: SubagentRecord | null) => {
      if (settled) return;
      settled = true;
      if (timer) clearTimeout(timer);
      if (poll) clearInterval(poll);
      for (const off of offs) {
        try {
          off();
        } catch {
          // 取消订阅失败不影响结果交付。
        }
      }
      resolveWait({ state, record });
    };

    const matches = (data: unknown): data is SubagentRecord =>
      !!data &&
      typeof data === "object" &&
      agentId !== null &&
      (data as { id?: unknown }).id === agentId;

    const subscribe = (channel: string, handler: (data: unknown) => void) => {
      const off = pi.events?.on?.(channel, handler);
      if (typeof off === "function") offs.push(off);
    };

    subscribe("subagents:completed", (data) => {
      if (matches(data)) finish("completed", data);
    });
    subscribe("subagents:failed", (data) => {
      if (!matches(data)) return;
      finish(data.status === "error" ? "failed" : "aborted", data);
    });

    poll = setInterval(() => {
      if (agentId === null) return;
      const rec = svc.getRecord(agentId);
      if (rec && TERMINAL_STATES.has(rec.status)) {
        finish(
          rec.status === "completed" ? "completed" : rec.status === "error" ? "failed" : "aborted",
          rec,
        );
      }
    }, POLL_INTERVAL_MS);

    if (timeoutMs > 0) {
      timer = setTimeout(() => {
        if (agentId !== null) svc.abort(agentId);
        finish("timeout", agentId === null ? null : svc.getRecord(agentId) ?? null);
      }, timeoutMs);
    }

    if (signal) {
      const abortNow = () => {
        if (agentId !== null) svc.abort(agentId);
        finish("aborted", agentId === null ? null : svc.getRecord(agentId) ?? null);
      };
      if (signal.aborted) {
        abortNow();
        return;
      }
      signal.addEventListener("abort", abortNow, { once: true });
      offs.push(() => signal.removeEventListener("abort", abortNow));
    }

    // foreground: true 绕过并发队列、让 pi-subagents 内联渲染进度；
    // 服务本身仍然立即返回 id，等待逻辑在我们这边。
    agentId = svc.spawn(agentType, prompt, { foreground: true, description });

    subscribe("subagents:started", (data) => {
      if (!matches(data)) return;
      onUpdate?.({
        content: [{ type: "text", text: `${agentType} started (${agentId}).` }],
      });
    });
  });
}

// ── 扩展主体 ──────────────────────────────────────────────────────────

export default function specruneExtension(pi: PiApi): void {
  // 递归闸门的运行时标记：工厂注册发生在拿到会话身份之前（Pi 的扩展
  // API 在工厂阶段不给 ctx），所以工具先注册、session_start 判定后撤销。
  // 缺省 false＝闸门开：session_start 不触发（极少数宿主）时按主会话
  // 处理，宁可漏关不误关。
  let childSession = false;

  pi.on?.("session_start", (_event, ctx) => {
    childSession = isChildSession(ctx);
    if (childSession) {
      // 从活动工具集摘除派发工具：这是能感知会话身份的最早时机。
      try {
        const active = pi.getActiveTools?.() || [];
        pi.setActiveTools?.(active.filter((n) => n !== TOOL_NAME));
      } catch (err) {
        console.warn("[specrune] 子会话中摘除 specrune_subagent 失败:", err);
      }
      return undefined;
    }
    const root = resolveRoot(ctx);
    if (!isSpecruneProject(root)) return undefined;
    ctx?.ui?.notify?.(
      "SpecRune project context is available. Use specrune_subagent to dispatch implement / check / research agents.",
      "info",
    );
    return undefined;
  });

  pi.on?.("session_shutdown", () => {
    startupCache.clear();
    lastTurn.clear();
    turnCache = null;
    childSession = false;
  });

  /**
   * 逐轮注入。
   *
   * 返回值分两路：systemPrompt 只承载稳定内容，逐轮变化的部分走 message。
   * 这不是风格选择——systemPrompt 一变，provider 的 prefix cache 就从
   * 第 0 字节失效，整段上下文都要重算。
   */
  pi.on?.("before_agent_start", async (event, ctx) => {
    if (childSession) return undefined;
    const root = resolveRoot(ctx);
    if (!isSpecruneProject(root)) return undefined;

    const key = getKey(event, ctx);
    const scoped = scopedKey(key, root);
    const current = String(
      (event as { systemPrompt?: string } | undefined)?.systemPrompt || "",
    );

    const updates: string[] = [];
    const turn = await turnBreadcrumb(key, root);
    if (turn && turn !== lastTurn.get(scoped)) {
      lastTurn.set(scoped, turn);
      updates.push(turn);
    }

    const startup = await startupContext(key, root);
    return {
      message: updates.length
        ? {
            customType: RUNTIME_CONTEXT_TYPE,
            content: updates.join("\n\n"),
            display: false,
          }
        : undefined,
      systemPrompt: [current, startup].filter(Boolean).join("\n\n"),
    };
  });

  /**
   * 给 shell 命令带上会话标识。
   *
   * 宿主把会话 id 交给钩子，却不交给钩子派生出的 shell 子进程。没有这一步，
   * AI 派生的 `specrune task start/finish` 拿不到身份，只能降级——不写
   * / 清不掉会话指针。
   *
   * 必须同时拦两个 shell 工具：POSIX 上是 `bash`，Windows 上是
   * `powershell`（pi 的 ToolName 联合类型里两者并存）。曾只拦 bash，
   * Windows 上整条身份链路断死，这是本次修复的主因。注入语法与引号
   * 转义按目标 shell 分别处理，变量名用 Go 侧权威名 TRELLIS_CONTEXT_ID。
   * 这是身份通道而非工作流注入，子会话里同样保留。
   */
  pi.on?.("tool_call", (event, ctx) => {
    const ev = event as
      | { toolName?: string; input?: Record<string, unknown> }
      | undefined;
    if (!ev || !ev.input) return undefined;
    const command = ev.input.command;
    if (typeof command !== "string" || hasContextExport(command)) return undefined;
    if (ev.toolName === "bash") {
      ev.input.command = `export TRELLIS_CONTEXT_ID=${shellQuote(getKey(event, ctx))}; ${command}`;
    } else if (ev.toolName === "powershell") {
      ev.input.command = `$env:TRELLIS_CONTEXT_ID = ${psQuote(getKey(event, ctx))}; ${command}`;
    }
    return undefined;
  });

  /**
   * 把子代理的失败如实标出去。
   *
   * 不这么做的话，子代理报错但工具结果看起来是成功的，模型会基于
   * 「我检查过了，没问题」继续往下走——这比直接报错危险得多。
   * state 取值：completed / failed / aborted / timeout。
   */
  pi.on?.("tool_result", (event) => {
    const ev = event as
      | { toolName?: string; details?: unknown }
      | undefined;
    if (!ev || ev.toolName !== TOOL_NAME) return undefined;
    const details = ev.details as Record<string, unknown> | undefined;
    if (!details || details.kind !== "specrune-subagent") return undefined;
    const state = String(details.state || "");
    if (state === "failed" || state === "aborted" || state === "timeout") {
      return { isError: true };
    }
    return undefined;
  });

  pi.registerTool?.({
    name: TOOL_NAME,
    label: "SpecRune Subagent",
    description:
      "Dispatch a SpecRune workflow sub-agent (implement / check / research) with the active task's curated context. Blocks until the sub-agent finishes and returns its report.",
    promptGuidelines: [
      "Use specrune_subagent for SpecRune workflow work: implementation goes to specrune-implement, review goes to specrune-check, and investigation goes to specrune-research when the reading spans five or more files, the answers live outside the repository yet affect requirements, or the reading itself would crowd out the main session's context.",
      "The sub-agent already receives the task's curated spec and research context; do not paste file contents into the prompt.",
    ],
    parameters: {
      type: "object",
      properties: {
        agent: {
          type: "string",
          description:
            "Agent name: specrune-implement, specrune-check, or specrune-research.",
        },
        prompt: {
          type: "string",
          description: "Task prompt for the sub-agent.",
        },
        task: {
          type: "string",
          description:
            "Optional task reference. Defaults to the session's active task.",
        },
        timeout: {
          type: "number",
          description:
            "Optional timeout in milliseconds. On expiry the sub-agent is aborted and the result is marked as a timeout.",
        },
      },
      required: ["agent", "prompt"],
    },
    execute: async (
      _id: string,
      input: SubagentInput | undefined,
      signal?: AbortSignal,
      onUpdate?: (r: PiToolResult) => void,
      ctx?: PiContext,
    ): Promise<PiToolResult> => {
      const root = resolveRoot(ctx);
      const requested = normalizeAgent(String(input?.agent || ""));
      const agent = roleOf(requested) ? requested : `specrune-${requested}`;
      const role = roleOf(agent);

      if (!role) {
        return textResult(
          `Unknown agent: ${requested || "(empty)"}.\n` +
            "Available: specrune-implement, specrune-check, specrune-research.",
        );
      }
      if (!hasDefinition(root, agent)) {
        return textResult(
          `No agent definition found for ${agent}.\n` +
            `Expected: ${join(root, ".pi", "agents", `${agent}.md`)}\n` +
            "Run `specrune init --platform pi` to restore the standard agents.",
        );
      }

      const prompt = String(input?.prompt || "").trim();
      if (!prompt) {
        throw new Error("specrune_subagent requires a non-empty prompt");
      }

      // 服务缺失：新环境 init 后默认没有 pi-subagents。报可操作错误，
      // 绝不静默失败——静默的表现是「工具从此不可用」却无人知道原因。
      const svc = getSubagentsService();
      if (!svc) {
        return {
          content: [
            {
              type: "text",
              text:
                "pi-subagents extension is not installed or not enabled; specrune_subagent cannot dispatch.\n" +
                "  Install: pi install npm:@gotgenes/pi-subagents\n" +
                '  Or add "@gotgenes/pi-subagents" to the packages list in your global pi settings and restart pi.',
            },
          ],
          details: { kind: "specrune-subagent", state: "failed", agent },
          isError: true,
        };
      }

      // ① 编译：异步 execFile，毫秒级。失败即中止，不产生半截派发。
      const args = [
        "context",
        "compile",
        "--role",
        role,
        "--json",
        "--context-key",
        getKey(undefined, ctx),
      ];
      const task = String(input?.task || "").trim();
      if (task) args.push("--task", task);

      onUpdate?.({
        content: [{ type: "text", text: `Compiling context for ${agent}…` }],
      });

      let compiled: { role?: string; task?: string; context?: string; snapshotId?: string };
      try {
        compiled = JSON.parse(await runCli(args, root, CLI_TIMEOUT_MS)) as typeof compiled;
      } catch (e) {
        const message = e instanceof Error ? e.message : String(e);
        return {
          content: [
            {
              type: "text",
              text: `Failed to compile context for ${agent}: ${message}`,
            },
          ],
          details: { kind: "specrune-subagent", state: "failed", agent },
          isError: true,
        };
      }
      const context = String(compiled.context || "");
      if (!context.trim()) {
        return {
          content: [
            {
              type: "text",
              text: `Context compilation for ${agent} returned an empty block; dispatch aborted.`,
            },
          ],
          details: { kind: "specrune-subagent", state: "failed", agent },
          isError: true,
        };
      }

      // ② 派发：curated context + 用户 prompt，经 pi-subagents 进程内子会话。
      const description = `${agent}: ${prompt.slice(0, 80)}`;
      onUpdate?.({
        content: [{ type: "text", text: `Dispatching ${agent}…` }],
      });
      const timeoutMs = Number(input?.timeout || 0);
      const outcome = await dispatchSubagent(
        pi,
        svc,
        agent,
        `${INJECTION_SENTINEL}\n${context}\n\n---\n\n${prompt}`,
        description,
        timeoutMs,
        signal,
        onUpdate,
      );

      const record = outcome.record;
      const output = String(record?.result || "").trim();
      const details: Record<string, unknown> = {
        kind: "specrune-subagent",
        state: outcome.state,
        agent,
        subagentId: record?.id,
        snapshotId: compiled.snapshotId,
        task: String(compiled.task || task || ""),
      };

      if (outcome.state === "completed") {
        return {
          content: [{ type: "text", text: output || `${agent} completed.` }],
          details,
        };
      }

      const reason = String(record?.error || "").trim();
      let text: string;
      if (outcome.state === "timeout") {
        text = `${agent} timed out after ${Math.floor(timeoutMs)}ms and was aborted.`;
      } else if (outcome.state === "aborted") {
        text = `${agent} was aborted.`;
      } else {
        text = `${agent} failed${reason ? `: ${reason}` : "."}`;
      }
      if (output) text += `\n\nPartial output:\n${output}`;
      return { content: [{ type: "text", text }], details, isError: true };
    },
  });
}

function textResult(text: string): PiToolResult {
  return { content: [{ type: "text", text }] };
}
