// Pi 扩展 API 适配层。
//
// 规格 §8 明确：「Pi 扩展 API 未定版」，@earendil-works 与 @mariozechner 两套包名并存。
// 因此这里把「Pi 如何把会话信息交给扩展、扩展如何把上下文块塞回 systemPrompt、
// 工具调用审计如何触发」这三件与具体 Pi 版本耦合的事，收敛到一个 adapter 上。
// 切换到另一个 Pi 版本时，只改这里，不动注入/握手逻辑。
//
// 注意：下面两种 adapter 是基于规格描述的「最佳努力」实现，字段名需在真正接入
// 对应 Pi 包时按其文档核对（已在各函数标注 TODO）。扩展的核心逻辑（IPC 客户端、
// 握手、注入、微缓存、超时降级）与 adapter 完全解耦，不受 Pi API 漂移影响。

export interface HostContext {
  // 仓库根目录（规范 / 任务数据所在）。
  repoRoot: string;
  // 当前工作目录，用于回退推断 repoRoot。
  cwd: string;
  // 平台标识，传给会话握手。
  platform: string;
  // 扩展自身版本，传给会话握手。
  clientVersion: string;
  // 会话键（跨会话去重的上下文缓存键）。
  contextKey?: string;
  // 当前 agent 角色：implement | check | research。
  agent?: string;
  // 注入：把编译出的上下文块送进 systemPrompt。
  inject: (block: string) => void | Promise<void>;
  // 审计：记录一次工具调用（只读，不拦截、不修改）。
  auditToolCall?: (tool: string, input: unknown) => void;
}

export interface ToolCallEvent {
  tool: string;
  input: unknown;
}

export interface PiAdapter {
  name: string;
  // 从 Pi 的 session_start / 等价生命周期钩子的原始参数里取出规范化的 HostContext 子集。
  normalizeSessionStart(raw: unknown): Partial<HostContext>;
  // 从 before_agent_start 原始参数里取出 HostContext（含 inject 闭包）。
  normalizeBeforeAgentStart(raw: unknown): Partial<HostContext>;
  // 从 tool_call 原始参数里取出被调用的工具名与输入；返回 null 表示忽略该事件。
  normalizeToolCall(raw: unknown): ToolCallEvent | null;
}

const EXT_VERSION = "0.1.0";

function baseContext(raw: Record<string, any>): Partial<HostContext> {
  const repoRoot = raw.repoRoot ?? raw.projectRoot ?? raw.cwd ?? process.cwd();
  return {
    repoRoot,
    cwd: raw.cwd ?? process.cwd(),
    platform: raw.platform ?? process.platform,
    clientVersion: EXT_VERSION,
    contextKey: raw.contextKey ?? raw.sessionId ?? raw.conversationId,
    agent: raw.agent ?? raw.role,
    // 默认审计：打到 stderr（Pi 会把 stderr 收集进日志）。真实接入时可改为发往看板。
    auditToolCall: (tool, input) => {
      process.stderr.write(`[specrune-audit] ${tool} ${JSON.stringify(input).slice(0, 200)}\n`);
    },
  };
}

// EarendilAdapter：假设 Pi 的 before_agent_start 提供 appendSystemPrompt 方法，
// 或允许就地写回 block 字段。
export const EarendilAdapter: PiAdapter = {
  name: "earendil-works",
  normalizeSessionStart(raw: unknown) {
    return baseContext((raw ?? {}) as Record<string, any>);
  },
  normalizeBeforeAgentStart(raw: unknown) {
    const r = (raw ?? {}) as Record<string, any>;
    const ctx = baseContext(r);
    ctx.inject = (block: string) => {
      // TODO(verify): 按 @earendil-works 实际 API 核对注入入口。
      if (r && typeof r.appendSystemPrompt === "function") {
        r.appendSystemPrompt(block);
      } else if (r && "block" in r) {
        r.block = block;
      }
      // 既无 append 也无 block：交给调用方决定（已在 index 中记录警告）。
    };
    return ctx;
  },
  normalizeToolCall(raw: unknown) {
    const r = (raw ?? {}) as Record<string, any>;
    // TODO(verify): 按 @earendil-works 实际字段核对。
    const tool = r.tool ?? r.name ?? r.toolName;
    if (typeof tool !== "string") return null;
    return { tool, input: r.input ?? r.arguments ?? r.params };
  },
};

// MariozechnerAdapter：假设 Pi 通过 context.system 对象或返回值注入。
export const MariozechnerAdapter: PiAdapter = {
  name: "mariozechner",
  normalizeSessionStart(raw: unknown) {
    return baseContext((raw ?? {}) as Record<string, any>);
  },
  normalizeBeforeAgentStart(raw: unknown) {
    const r = (raw ?? {}) as Record<string, any>;
    const ctx = baseContext(r);
    ctx.inject = (block: string) => {
      // TODO(verify): 按 @mariozechner 实际 API 核对注入入口。
      if (r && r.context && typeof r.context.appendSystem === "function") {
        r.context.appendSystem(block);
      } else if (r && "system" in r) {
        r.system = (r.system ? r.system + "\n\n" : "") + block;
      }
    };
    return ctx;
  },
  normalizeToolCall(raw: unknown) {
    const r = (raw ?? {}) as Record<string, any>;
    // TODO(verify): 按 @mariozechner 实际字段核对。
    const tool = r.toolName ?? r.tool ?? r.name;
    if (typeof tool !== "string") return null;
    return { tool, input: r.input ?? r.args ?? r.arguments };
  },
};

const ADAPTERS: Record<string, PiAdapter> = {
  earendil: EarendilAdapter,
  mariozechner: MariozechnerAdapter,
};

// selectAdapter 让用户通过 SPEC_RUNE_PI_ADAPTER 环境变量选择（默认 earendil）。
export function selectAdapter(): PiAdapter {
  const name = (process.env["SPEC_RUNE_PI_ADAPTER"] ?? "earendil").toLowerCase();
  return ADAPTERS[name] ?? EarendilAdapter;
}
