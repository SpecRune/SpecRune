// SpecRune 的 Pi 扩展入口（由 Pi 经 jiti 加载，无编译步骤）。
//
// 暴露三个规范化的生命周期钩子，Pi 在其对应的扩展点调用它们：
//   sessionStart(raw)      → 会话开始：与守护进程握手
//   beforeAgentStart(raw)  → Agent 启动前：编译并注入规范上下文
//   toolCall(raw)          → 工具调用：只读审计
//
// 注入与审计逻辑与具体 Pi 版本解耦：Pi 差异收敛在 adapter.ts。

import type { RpcClientOptions } from "./client.ts";
import type { TuiSink } from "./render.ts";
import { DaemonClient } from "./client.ts";
import { SubagentTui } from "./render.ts";
import { resolveSocketPath, ensureDaemon, readDaemonToken } from "./daemon.ts";
import { selectAdapter } from "./adapter.ts";

const adapter = selectAdapter();

// 单例客户端：所有钩子共享一条到守护进程的连接（守护进程是全局单例）。
let client: DaemonClient | null = null;
let clientConfig: ClientConfig = {};

export interface ClientConfig {
  // 传输目标，默认守护进程套接字路径。
  target?: string;
  // 追加到默认客户端选项之上（超时预算等）。
  opts?: RpcClientOptions;
}

// configureClient 覆盖客户端的创建方式。
//
// 存在的理由：三个钩子的正确性（握手、注入、审计）不能只在「本机 AF_UNIX 恰好
// 可用」的机器上才验证得起。把 target / opts 做成可覆盖之后，测试可以指向本机
// mock 守护进程（AF_UNIX 在本机不可用时用 TCP 顶上），生产路径完全不变。
export function configureClient(cfg: ClientConfig): void {
  clientConfig = cfg;
  client = null;
}

function getClient(): DaemonClient {
  if (!client) {
    client = new DaemonClient(clientConfig.target ?? resolveSocketPath(), {
      callTimeoutMs: 200,
      // 令牌每次请求都捎上（见 client.ts 的注释）：守护进程能读写任意
      // 已注册仓库，调用资格没有「上次验证过了」这种说法。
      token: readDaemonToken(),
      ...clientConfig.opts,
    });
  }
  return client;
}

// ---- 子代理进度 TUI（必须留在 TS：Go 侧调不到 Pi 的 pi-tui） ----

let tui: SubagentTui | null = null;

// startSubagentTui 订阅 subagent.event 并把进度渲染成人类可读的行。
// 幂等：重复调用返回同一个实例（只挂一个监听器）。
// sink 省略时写 stderr；真实接入时换成 Pi 的 TUI 组件即可，渲染逻辑不动。
export function startSubagentTui(sink?: TuiSink): SubagentTui {
  if (!tui) {
    tui = new SubagentTui(getClient(), sink);
  }
  return tui;
}

export function stopSubagentTui(): void {
  tui?.close();
  tui = null;
}

// 审计环缓冲区（只读审计，不拦截、不修改）。
const auditLog: Array<{ ts: number; tool: string; input: string }> = [];
const AUDIT_MAX = 256;

export function getAuditLog() {
  return auditLog.slice();
}

// sessionStart：会话开始即与守护进程握手，确认是否需要重启。
export async function sessionStart(raw: unknown): Promise<void> {
  const ctx = adapter.normalizeSessionStart(raw);
  const repoRoot = ctx.repoRoot ?? ctx.cwd ?? process.cwd();
  try {
    // 惰性拉起：守护进程是全局单例，任何客户端发现它不在都可以拉起。
    // 拉不起来也不阻断会话——后面的注入会自行降级。
    // 注入了自定义传输（测试）时跳过：那条通道是自己搭的，不该再去探本机守护进程。
    if (!clientConfig.target) await ensureDaemon();
    const c = getClient();
    const handshakeParams = {
      repoRoot,
      clientVersion: ctx.clientVersion,
      protocolVersion: 1,
      contextKey: ctx.contextKey,
      platform: ctx.platform,
    };
    const res = await c.handshake(handshakeParams);
    if (res.needsRestart) {
      process.stderr.write(`[specrune] 协议不一致，正在重启守护进程：${res.restartReason ?? ""}\n`);
      await restartDaemon(handshakeParams);
    }
  } catch (e) {
    // 握手失败绝不阻断会话启动：注入降级会兜底。
    process.stderr.write(`[specrune] 握手失败（已降级）：${(e as Error).message}\n`);
  }
}

// restartDaemon 让旧守护进程退出并拉起一个新的，然后用新连接重握手一次。
//
// 为什么必须由客户端来做：单例锁握在旧实例手里，不让它退出就没有新实例的
// 位置。而 handshake 只能返回一个「该重启了」的布尔值——它自己退出了就没人
// 把它拉起来，会话会掉进「守护进程不在」的降级里，直到用户手动干预。
async function restartDaemon(handshakeParams: {
  repoRoot: string;
  clientVersion?: string;
  protocolVersion?: number;
  contextKey?: string;
  platform?: string;
}): Promise<void> {
  const old = client;
  try {
    await old?.shutdown();
  } catch {
    // shutdown 最常见的失败是「守护进程在回包之前就退出了」——而这恰好
    // 就是我们要的结果，不值得为此报错。
  }
  client = null;
  old?.close();

  const ready = await ensureDaemon();
  if (!ready) {
    process.stderr.write(
      "[specrune] 重启守护进程失败，本次会话继续降级运行（拿不到最新能力，但不影响基本注入）\n",
    );
    return;
  }
  try {
    await getClient().handshake(handshakeParams);
  } catch (e) {
    process.stderr.write(`[specrune] 重启后重握手失败：${(e as Error).message}\n`);
  }
}

// beforeAgentStart：编译上下文并注入到 systemPrompt。
export async function beforeAgentStart(raw: unknown): Promise<void> {
  const ctx = adapter.normalizeBeforeAgentStart(raw);
  const repoRoot = ctx.repoRoot ?? ctx.cwd ?? process.cwd();
  const c = getClient();
  const res = await c.compileOrFallback({
    repoRoot,
    taskRef: undefined, // 活跃任务由守护进程按仓库解析
    agent: ctx.agent,
    contextKey: ctx.contextKey,
    platform: ctx.platform,
  });
  if (!res || !res.block) {
    if (!res) {
      process.stderr.write("[specrune] 注入降级：守护进程不可用且无可用微缓存，本轮跳过注入\n");
    }
    return;
  }
  if (ctx.inject) {
    try {
      await ctx.inject(res.block);
    } catch (e) {
      process.stderr.write(`[specrune] 注入入口失败：${(e as Error).message}\n`);
    }
  } else {
    process.stderr.write("[specrune] 该 Pi 版本未提供注入入口，块未注入（adapter 需核对）\n");
  }
}

// toolCall：只读审计一次工具调用（不拦截、不修改）。
export function toolCall(raw: unknown): void {
  const ev = adapter.normalizeToolCall(raw);
  if (!ev) return;
  const entry = {
    ts: Date.now(),
    tool: ev.tool,
    input: safeStringify(ev.input),
  };
  auditLog.push(entry);
  if (auditLog.length > AUDIT_MAX) auditLog.shift();
  ctxAudit(ev.tool, entry.input);
}

function ctxAudit(tool: string, input: string): void {
  process.stderr.write(`[specrune-audit] ${tool} ${input.slice(0, 200)}\n`);
}

function safeStringify(v: unknown): string {
  try {
    return typeof v === "string" ? v : JSON.stringify(v);
  } catch {
    return String(v);
  }
}

// 供测试 / 调试导出。
export { getClient, adapter };
