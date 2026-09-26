/**
 * SpecRune — Pi Agent 扩展
 *
 * 职责边界（有意做窄）：这个文件不做任何领域逻辑。
 * 会话上下文编译、任务状态推导、子代理进程管理、注入快照留存，全部在
 * SpecRune 守护进程里。扩展只做三件事：
 *   1. 解析项目根；
 *   2. 按 Pi 的事件契约转发；
 *   3. 把结果摆到 Pi 能消费的位置。
 *
 * 上游 Trellis 的等价扩展有 2100 余行，因为它在扩展进程内重新实现了一遍
 * 上下文编译（YAML 解析、JSONL 读取、路径归一化）。那份实现与它命令行侧的
 * 版本是两套代码，长期必然漂移——同一个字段在两处被解释成不同含义时，
 * 没有任何测试会失败，只会有一个用户报告「注入的内容不对」。
 *
 * 两个必须遵守的契约：
 *
 * 1. systemPrompt 里只放逐字节稳定的内容。
 *    provider 的 prefix cache 在 system prompt 任何字节变化时从第 0 字节
 *    失效。把逐轮变化的进度塞进去，等于每一轮都让缓存全部重算。所以
 *    会话上下文进 systemPrompt（每个会话算一次就不再变），逐轮变化的内容
 *    走持久化消息（append-only 历史，不进前缀）。
 *
 * 2. 子代理进程里不激活本扩展。
 *    守护进程派发的 pi 子进程如果又加载这个扩展，就会再注册一次工具、
 *    再注入一次上下文，形成递归。SPECRUNE_SUBAGENT_CHILD 是那道闸门，
 *    由守护进程在 spawn 时设置。
 */

import { execFileSync } from "node:child_process";
import { existsSync, statSync } from "node:fs";
import { dirname, join, resolve } from "node:path";

const BIN = (process.env.SPECRUNE_BIN || "").trim() || "specrune";
const TURN_CACHE_MS = 1500;
const CLI_TIMEOUT_MS = 20000;
const SPAWN_TIMEOUT_MS = 30 * 60 * 1000;
const RUNTIME_CONTEXT_TYPE = "specrune-runtime-context";

interface PiContext {
  cwd?: string;
  sessionId?: string;
  ui?: { notify?: (message: string, level?: string) => void };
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
  const fromEnv = (process.env.SPECRUNE_CONTEXT_ID || "").trim();
  if (fromEnv) return fromEnv;
  if (!fallbackKey) fallbackKey = `pi_process_${process.pid}`;
  return fallbackKey;
}

// ── CLI 调用 ──────────────────────────────────────────────────────────

function runCli(
  args: string[],
  root: string,
  timeout: number,
  stdin?: string,
): string {
  return execFileSync(BIN, args, {
    cwd: root,
    encoding: "utf8",
    timeout,
    // windowsHide：钩子在无控制台可继承的宿主（RPC/GUI 集成）里跑时，
    // 每次派生 console 程序都会让系统分配一个新控制台——用户看到
    // 的就是闪黑框。CREATE_NO_WINDOW 让子进程根本不分配控制台；
    // stdout/stderr 走管道，不受影响。
    windowsHide: true,
    // stderr 一律不接：钩子在后台跑，把 CLI 的诊断信息打到用户终端上
    // 只会变成噪音；真正的错误通过返回内容体现。
    stdio: [stdin === undefined ? "ignore" : "pipe", "pipe", "ignore"],
    input: stdin,
    env: { ...process.env, SPECRUNE_REPO: root },
    maxBuffer: 32 * 1024 * 1024,
  });
}

/** 调用失败返回空串：钩子失败必须静默降级，不能打断用户的这一轮提问。 */
function safeCli(args: string[], root: string): string {
  try {
    return runCli(args, root, CLI_TIMEOUT_MS).trim();
  } catch {
    return "";
  }
}

function shellQuote(v: string): string {
  return `'${v.replace(/'/g, `'\\''`)}'`;
}

function hasContextExport(cmd: string): boolean {
  const t = cmd.trimStart();
  return (
    /^export\s+SPECRUNE_CONTEXT_ID=/.test(t) ||
    /^SPECRUNE_CONTEXT_ID=/.test(t) ||
    /^env\s+.*SPECRUNE_CONTEXT_ID=/.test(t)
  );
}

// ── 子代理定义 ────────────────────────────────────────────────────────

const AGENT_ROLES: Record<string, string> = {
  "trellis-implement": "implement",
  implement: "implement",
  "trellis-check": "check",
  check: "check",
  "trellis-research": "research",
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
const startupCache = new Map<string, string>();
const lastTurn = new Map<string, string>();
let turnCache: { key: string; at: number; text: string } | null = null;

function scopedKey(key: string, root: string): string {
  return `${key}::${root}`;
}

function startupContext(key: string, root: string): string {
  let cached = startupCache.get(key);
  if (cached === undefined) {
    // 这个值会被写进 systemPrompt，所以每个「会话+根」只算一次，
    // 之后即使磁盘上的任务变了也不重算——变化通过消息通道送达。
    cached = safeCli(["context", "--context-key", key], root);
    startupCache.set(key, cached);
  }
  return cached;
}

function turnBreadcrumb(key: string, root: string): string {
  const now = Date.now();
  if (turnCache && turnCache.key === key && now - turnCache.at < TURN_CACHE_MS) {
    return turnCache.text;
  }
  // 一轮里 before_agent_start 可能被触发多次（重试、多代理启动），
  // 短的合并窗口避免同一轮里反复起进程。
  const text = safeCli(["inject", "--quiet", "--context-key", key], root);
  turnCache = { key, at: now, text };
  return text;
}

// ── 扩展主体 ──────────────────────────────────────────────────────────

export default function specruneExtension(pi: PiApi): void {
  // 递归闸门：子代理进程只干活，不再挂钩子。
  if (process.env.SPECRUNE_SUBAGENT_CHILD === "1") return;

  pi.on?.("session_start", (_event, ctx) => {
    const root = resolveRoot(ctx);
    if (!isSpecruneProject(root)) return;
    ctx?.ui?.notify?.(
      "SpecRune project context is available. Use trellis_subagent to dispatch implement / check / research agents.",
      "info",
    );
  });

  pi.on?.("session_shutdown", () => {
    startupCache.clear();
    lastTurn.clear();
    turnCache = null;
  });

  /**
   * 逐轮注入。
   *
   * 返回值分两路：systemPrompt 只承载稳定内容，逐轮变化的部分走 message。
   * 这不是风格选择——systemPrompt 一变，provider 的 prefix cache 就从
   * 第 0 字节失效，整段上下文都要重算。
   */
  pi.on?.("before_agent_start", (event, ctx) => {
    const root = resolveRoot(ctx);
    if (!isSpecruneProject(root)) return undefined;

    const key = getKey(event, ctx);
    const scoped = scopedKey(key, root);
    const current = String(
      (event as { systemPrompt?: string } | undefined)?.systemPrompt || "",
    );

    const updates: string[] = [];
    const turn = turnBreadcrumb(key, root);
    if (turn && turn !== lastTurn.get(scoped)) {
      lastTurn.set(scoped, turn);
      updates.push(turn);
    }

    const startup = startupContext(key, root);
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
   * 用户在终端里手动跑 `specrune task current` 会解析不出活跃任务。
   */
  pi.on?.("tool_call", (event, ctx) => {
    const ev = event as
      | { toolName?: string; input?: Record<string, unknown> }
      | undefined;
    if (!ev || ev.toolName !== "bash" || !ev.input) return undefined;
    const command = ev.input.command;
    if (typeof command !== "string" || hasContextExport(command)) return undefined;
    ev.input.command = `export SPECRUNE_CONTEXT_ID=${shellQuote(getKey(event, ctx))}; ${command}`;
    return undefined;
  });

  /**
   * 把子代理的失败如实标出去。
   *
   * 不这么做的话，子代理报错但工具结果看起来是成功的，模型会基于
   * 「我检查过了，没问题」继续往下走——这比直接报错危险得多。
   */
  pi.on?.("tool_result", (event) => {
    const ev = event as
      | { toolName?: string; details?: unknown }
      | undefined;
    if (!ev || ev.toolName !== "trellis_subagent") return undefined;
    const details = ev.details as Record<string, unknown> | undefined;
    if (!details || details.kind !== "specrune-subagent") return undefined;
    const state = String(details.state || "");
    if (state === "failed" || state === "cancelled") return { isError: true };
    return undefined;
  });

  pi.registerTool?.({
    name: "trellis_subagent",
    label: "SpecRune Subagent",
    description:
      "Dispatch a SpecRune workflow sub-agent (implement / check / research) with the active task's curated context. Blocks until the sub-agent finishes and returns its report.",
    promptGuidelines: [
      "Use trellis_subagent for Trellis workflow work: implementation goes to trellis-implement, review goes to trellis-check, and investigation goes to trellis-research when the reading spans five or more files, the answers live outside the repository yet affect requirements, or the reading itself would crowd out the main session's context.",
      "The sub-agent already receives the task's curated spec and research context; do not paste file contents into the prompt.",
    ],
    parameters: {
      type: "object",
      properties: {
        agent: {
          type: "string",
          description:
            "Agent name: trellis-implement, trellis-check, or trellis-research.",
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
          description: "Optional timeout in milliseconds.",
        },
      },
      required: ["agent", "prompt"],
    },
    execute: async (
      _id: string,
      input: SubagentInput | undefined,
      _signal?: AbortSignal,
      onUpdate?: (r: PiToolResult) => void,
      ctx?: PiContext,
    ): Promise<PiToolResult> => {
      const root = resolveRoot(ctx);
      const requested = normalizeAgent(String(input?.agent || ""));
      const agent = roleOf(requested) ? requested : `trellis-${requested}`;
      const role = roleOf(agent);

      if (!role) {
        return textResult(
          `Unknown agent: ${requested || "(empty)"}.\n` +
            "Available: trellis-implement, trellis-check, trellis-research.",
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
        throw new Error("trellis_subagent requires a non-empty prompt");
      }

      const args = [
        "subagent",
        "spawn",
        "--role",
        role,
        "--json",
        "--context-key",
        getKey(undefined, ctx),
        // prompt 走 stdin：它可能包含整段任务说明，而 Windows 的
        // CreateProcess 命令行上限是 32767 字符。走 argv 会在那里失败，
        // 且失败形态是「参数被截断」，极难归因。
        "--prompt-file",
        "-",
      ];
      const task = String(input?.task || "").trim();
      if (task) args.push("--task", task);
      const timeout = Number(input?.timeout || 0);
      if (timeout > 0) args.push("--timeout", String(Math.floor(timeout)));

      onUpdate?.({
        content: [{ type: "text", text: `Dispatching ${agent}…` }],
      });

      let raw: string;
      try {
        raw = runCli(args, root, SPAWN_TIMEOUT_MS, prompt);
      } catch (e) {
        const message = e instanceof Error ? e.message : String(e);
        return {
          content: [
            {
              type: "text",
              text: `Failed to dispatch ${agent}: ${message}`,
            },
          ],
          details: { kind: "specrune-subagent", state: "failed", agent },
          isError: true,
        };
      }

      let out: Record<string, unknown>;
      try {
        out = JSON.parse(raw) as Record<string, unknown>;
      } catch {
        return {
          content: [{ type: "text", text: raw.slice(0, 4000) }],
          details: { kind: "specrune-subagent", state: "unknown", agent },
        };
      }

      const entry = (out.entry || {}) as Record<string, unknown>;
      const state = String(entry.state || "unknown");
      const output = String(out.output || "").trim();
      const failed = state === "failed" || state === "cancelled";
      const note = String(entry.message || "").trim();

      let text = output;
      if (!text) {
        text = `${agent} finished with state: ${state}`;
        if (note) text += ` (${note})`;
      }

      return {
        content: [{ type: "text", text }],
        details: {
          kind: "specrune-subagent",
          state,
          agent,
          runId: out.id,
          snapshotId: out.snapshotId,
          task: entry.taskRef,
        },
        isError: failed,
      };
    },
  });
}

function textResult(text: string): PiToolResult {
  return { content: [{ type: "text", text }] };
}
