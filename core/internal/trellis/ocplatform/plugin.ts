// SpecRune 的 OpenCode v2 宿主插件（由 OpenCode 以 Bun 加载，无编译步骤）。
//
// 对应关系：Pi 那边这套职责由 `.pi/extensions/specrune/index.ts` 承担；OpenCode
// 的等价物就是本文件，落盘在 `.opencode/plugins/specrune.ts`，OpenCode 启动时
// 自动加载该目录下的所有插件，不需要任何配置挂载。
//
// 模块形状与钩子名是**实测** OpenCode v2.0.15 得出的，不是文档抄写：
//   - 模块必须 `export default { id, setup }`，Effect schema 会校验这个形状；
//     v1 时代的「具名导出函数」与 dev 分支文档的 `{ server }` 字段名在 2.0.15
//     上都会被静默拒载（WARN "failed to load plugin"）。
//   - `setup(ctx)` 收到的是服务注册表（ctx.session / ctx.tool / ctx.shell /
//     ctx.permission / ctx.aisdk / ctx.rpc …），钩子用 `ctx.<域>.hook(名字, 处理器)`
//     命令式注册，而不是 v1 那样返回一个 hooks 对象。注册时名字不做校验，
//     名字打错就静默不触发——所以下面的名字全部经过真机触发验证。
//   - `session/prompt`  ：每条用户发言触发，载荷含 sessionID / prompt.text。
//   - `session/context` ：每轮组装 LLM 上下文时触发，载荷含 sessionID / agent /
//     system（{type:"text",text} 块数组）。往 system **追加**文本块即完成注入：
//     前面的块保持逐字节不变，provider 的前缀缓存不受影响（规格 §4.3-1）；
//     每轮重新组装、每轮重新注入，压缩后照常存活（§4.3-2）。
//   - `tool/execute.before`：工具调用前触发，载荷含 tool / input，只读审计用。
//
// 注入与审计逻辑与具体 OpenCode 版本解耦：若 2.x 后续小版本改了钩子名，
// 只改本文件顶部的注册表，协议层（分帧、超时、微缓存、降级）不动。

import net from "node:net";
import os from "node:os";
import path from "node:path";
import { existsSync, mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { spawn } from "node:child_process";

// =============================================================================
// 守护进程定位（与 Go 侧 platform.RuntimeDir 一致）
// =============================================================================

// specRuneDir 是用户级运行时目录：套接字、pid、令牌、日志都在这里。
// 它们跨仓库共享（守护进程是全局单例），且受 Windows 108 字节 AF_UNIX
// 路径上限约束，必须落在短路径上（规格 §10.2 / §10.4）。
function specRuneDir(): string {
  const home = os.homedir();
  let cacheDir: string;
  if (process.platform === "win32") {
    cacheDir = process.env["LOCALAPPDATA"] ?? path.join(home, "AppData", "Local");
  } else if (process.platform === "darwin") {
    cacheDir = path.join(home, "Library", "Caches");
  } else {
    cacheDir = process.env["XDG_CACHE_HOME"] ?? path.join(home, ".cache");
  }
  return path.join(cacheDir, "SpecRune");
}

function normalizeSocketPath(p: string): string {
  // Windows 的 AF_UNIX 对路径分隔符敏感：Go 侧监听什么形式就连什么形式，
  // 否则症状是每次探测都超时，而不是报「文件不存在」。
  return process.platform === "win32" ? p.split("/").join("\\") : p;
}

export function resolveSocketPath(): string {
  const fromEnv = process.env["SPEC_RUNE_SOCKET"];
  if (fromEnv && fromEnv.length > 0) return normalizeSocketPath(fromEnv);
  // Go 侧 platform.SocketFileName 实际是 daemon.sock（规格 §10.4 文本写的
  // specrune.sock 以 Go 侧源码为准）。
  return normalizeSocketPath(path.join(specRuneDir(), "daemon.sock"));
}

function resolveTokenPath(): string {
  return path.join(specRuneDir(), "daemon.token");
}

// readDaemonToken 读不到就返回空串：令牌缺失由守护进程一侧拒绝时校对，
// 在这里抛异常会把「没有令牌」升级成「宿主会话启动失败」。
function readDaemonToken(): string {
  try {
    const p = resolveTokenPath();
    if (!existsSync(p)) return "";
    return readFileSync(p, "utf8").trim();
  } catch {
    return "";
  }
}

// 定位 specrune 可执行文件。SPECRUNE_BIN 供本地开发期指向 go build 产物
// （与 pi 扩展同名，见需求规格 §13.3），其余交给 PATH。不做目录扫描。
function locateSpecruneBinary(): string {
  const fromEnv = process.env["SPECRUNE_BIN"];
  if (fromEnv && fromEnv.length > 0) return fromEnv;
  return process.platform === "win32" ? "specrune.exe" : "specrune";
}

// socketReachable 探测套接字是否可连接（不发数据）。守护进程不在时走的正是
// error 分支，而 Node/Bun 会把没有监听者的 'error' 当未捕获异常——探测失败
// 必须是返回 false，不是把宿主带走。
function socketReachable(socketPath: string, timeoutMs = 400): Promise<boolean> {
  return new Promise((resolve) => {
    let done = false;
    const sock = net.connect({ path: socketPath });
    const timer = setTimeout(() => finish(false), timeoutMs);
    const finish = (ok: boolean) => {
      if (done) return;
      done = true;
      clearTimeout(timer);
      sock.destroy();
      resolve(ok);
    };
    sock.once("connect", () => finish(true));
    sock.once("error", () => finish(false));
  });
}

// 拉起失败几乎总是环境性的（二进制不在 PATH、AF_UNIX 不可用、目录不可写），
// 重试一万次也不会变好，而每次重试都发生在 Agent 的关键路径上。熔断：
// 连续 3 次失败后冷却 30 秒，期间直接走降级（微缓存 / 跳过注入）。
const MAX_SPAWN_FAILURES = 3;
const RETRY_COOLDOWN_MS = 30_000;

let spawnFailures = 0;
let cooldownUntil = 0;

function ensureDaemon(): Promise<boolean> {
  const socketPath = resolveSocketPath();
  return (async () => {
    if (await socketReachable(socketPath, 400)) {
      spawnFailures = 0;
      return true;
    }
    if (Date.now() < cooldownUntil) return false;

    const binary = locateSpecruneBinary();
    try {
      // 单二进制：只有 `daemon run` 才让它变成守护进程。漏传参数的失败方式
      // 很难看——进程起来、打印 usage、退出，这边看到的是「套接字一直没就绪」。
      const child = spawn(binary, ["daemon", "run"], {
        detached: true,
        stdio: "ignore",
        windowsHide: true,
      });
      // spawn 是异步报错：二进制不在 PATH 时若没有 'error' 监听者会变成
      // 未捕获异常。安静记一笔，让下面的轮询自然返回 false。
      child.on("error", () => {});
      child.unref();
    } catch {
      return false;
    }

    const deadline = Date.now() + 4000;
    while (Date.now() < deadline) {
      if (await socketReachable(socketPath, 300)) {
        spawnFailures = 0;
        return true;
      }
      await new Promise((r) => setTimeout(r, 200));
    }

    spawnFailures += 1;
    if (spawnFailures >= MAX_SPAWN_FAILURES) {
      cooldownUntil = Date.now() + RETRY_COOLDOWN_MS;
      process.stderr.write(
        `[specrune] 警告：已连续 ${spawnFailures} 次无法启动守护进程，接下来 ` +
          `${Math.round(RETRY_COOLDOWN_MS / 1000)} 秒内不再重试，规范注入降级为「跳过/微缓存」。\n` +
          `  排查：① 确认 \`${binary}\` 在 PATH 上（可用 SPECRUNE_BIN 指定绝对路径）；\n` +
          `        ② 手动执行 \`${binary} daemon run\` 看前台报错。\n`,
      );
    }
    return false;
  })();
}

// =============================================================================
// JSON-RPC 客户端（LSP 式 Content-Length 分帧 + 200ms 预算 + 微缓存）
// =============================================================================

const HEADER_END = "\r\n\r\n";

function encodeFrame(obj: unknown): Buffer {
  const payload = Buffer.from(JSON.stringify(obj), "utf8");
  return Buffer.concat([Buffer.from(`Content-Length: ${payload.length}${HEADER_END}`, "utf8"), payload]);
}

// CallResult 承载一次调用的三种结局：结果 / 守护进程已死 / 超时（卡死）/ 对端
// 报错。「卡死」只降级本轮，「已死」才值得拉起进程——信号必须可区分（规格 §10.7）。
// message 只在 reason==="error" 时有值：那是守护进程**应答了**的业务错误
// （最常见是「没有活跃任务」），属于正常跳过，不是故障。
type CallResult<T> =
  | { ok: true; value: T }
  | { ok: false; reason: "dead" | "timeout" | "error"; message?: string };

class DaemonClient {
  private sock: net.Socket | null = null;
  private buf = Buffer.alloc(0);
  private pending = new Map<number, { resolve: (v: CallResult<unknown>) => void; timer: ReturnType<typeof setTimeout> }>();
  private nextId = 1;
  private connecting: Promise<boolean> | null = null;
  // 微缓存：key = repoRoot|agent → 最近一次成功的注入块。守护进程不在或超时
  // 时注入降级用它的值，Agent 的推理循环不被阻塞（规格 §3.2）。
  private cache = new Map<string, string>();

  // 令牌**每次调用现读**，不在构造时定格：插件模块加载时守护进程可能还没
  // 起来（token 文件不存在），定格空串会让之后所有请求被拒，且症状是
  // 「守护进程明明在却说不可用」。现读同时覆盖令牌轮换（规格 §10.11）。
  constructor(
    private readonly socketPath: string,
    private readonly tokenGetter: () => string,
    private readonly callTimeoutMs = 200,
  ) {}

  private connect(): Promise<boolean> {
    if (this.sock && !this.sock.destroyed) return Promise.resolve(true);
    if (this.connecting) return this.connecting;
    this.connecting = new Promise<boolean>((resolve) => {
      const sock = net.connect({ path: this.socketPath });
      const timer = setTimeout(() => {
        sock.destroy();
        resolve(false);
      }, 1500);
      sock.once("connect", () => {
        clearTimeout(timer);
        this.sock = sock;
        this.connecting = null;
        resolve(true);
      });
      sock.on("data", (chunk: Buffer) => this.feed(chunk));
      sock.once("error", () => {
        clearTimeout(timer);
        this.connecting = null;
        resolve(false);
      });
      // 只认自己这条连接：超时销毁旧连接后立刻重连，旧 socket 的 'close' 在
      // 下一个 tick 才到，不比对身份会拒绝掉新连接上正在等待的请求。
      sock.once("close", () => {
        if (this.sock !== sock) return;
        this.sock = null;
        for (const [, p] of this.pending) {
          clearTimeout(p.timer);
          p.resolve({ ok: false, reason: "dead" });
        }
        this.pending.clear();
      });
    });
    return this.connecting;
  }

  private feed(chunk: Buffer): void {
    this.buf = Buffer.concat([this.buf, chunk]);
    for (;;) {
      const headerEnd = this.buf.indexOf(HEADER_END);
      if (headerEnd < 0) return;
      const header = this.buf.subarray(0, headerEnd).toString("utf8");
      const m = /Content-Length:\s*(\d+)/i.exec(header);
      if (!m) return;
      const length = parseInt(m[1], 10);
      const start = headerEnd + HEADER_END.length;
      if (this.buf.length < start + length) return;
      const payload = this.buf.subarray(start, start + length);
      this.buf = this.buf.subarray(start + length);
      try {
        this.handleMessage(JSON.parse(payload.toString("utf8")) as Record<string, unknown>);
      } catch {
        /* 半截 JSON 只可能来自对端异常，丢弃即可；请求侧有自己的超时兜底 */
      }
    }
  }

  private handleMessage(msg: Record<string, unknown>): void {
    const id = msg["id"];
    if (id === undefined || id === null) return; // 通知：本插件不消费
    const p = this.pending.get(Number(id));
    if (!p) return;
    clearTimeout(p.timer);
    this.pending.delete(Number(id));
    const err = msg["error"] as { code?: number; message?: string } | undefined;
    if (err && typeof err === "object") {
      p.resolve({ ok: false, reason: "error", message: String(err.message ?? "") });
      return;
    }
    p.resolve({ ok: true, value: msg["result"] });
  }

  call<T>(method: string, params: unknown): Promise<CallResult<T>> {
    return this.connect().then((connected) => {
      if (!connected) return { ok: false, reason: "dead" } as CallResult<T>;
      return this.send<T>(method, params).then((res) => {
        // 首次尝试被拒且令牌与刚才不同 → 大概率是「守护进程刚写好 token」
        // 的启动竞态（或轮换），拿新令牌重试一次。令牌没变还被拒就是真实
        // 错误，重试只会重复同一份拒绝。
        if (res.ok || res.reason !== "error") return res;
        const fresh = this.tokenGetter();
        if (!fresh) return res;
        const used = this.lastToken;
        if (fresh === used) return res;
        this.sock?.destroy();
        this.sock = null;
        return this.connect().then((reconnected) =>
          reconnected ? this.send<T>(method, params) : ({ ok: false, reason: "dead" } as CallResult<T>),
        );
      });
    });
  }

  private lastToken = "";

  private send<T>(method: string, params: unknown): Promise<CallResult<T>> {
    const sock = this.sock;
    if (!sock || sock.destroyed) return Promise.resolve({ ok: false, reason: "dead" } as CallResult<T>);
    const id = this.nextId++;
    const token = this.tokenGetter();
    this.lastToken = token;
    return new Promise<CallResult<T>>((resolve) => {
      const timer = setTimeout(() => {
        this.pending.delete(id);
        if (this.sock === sock) this.sock = null;
        // 超时必须销毁连接：挂起的 Read 在对端有数据前会一直占着连接槽，
        // 只有销毁才是真实取消（规格 §4.3-3）。
        sock.destroy();
        resolve({ ok: false, reason: "timeout" });
      }, this.callTimeoutMs);
      this.pending.set(id, { resolve, timer });
      try {
        sock.write(encodeFrame({ jsonrpc: "2.0", id, method, params, token }));
      } catch {
        clearTimeout(timer);
        this.pending.delete(id);
        resolve({ ok: false, reason: "dead" });
      }
    });
  }

  shutdown(): Promise<void> {
    return this.call("daemon.shutdown", {}).then(() => {
      this.sock?.destroy();
      this.sock = null;
    });
  }

  cacheKey(repoRoot: string, agent?: string): string {
    return `${repoRoot}|${agent ?? ""}`;
  }

  cacheGet(key: string): string | undefined {
    return this.cache.get(key);
  }

  cacheSet(key: string, block: string): void {
    if (this.cache.size > 16) {
      const first = this.cache.keys().next().value;
      if (first !== undefined) this.cache.delete(first);
    }
    this.cache.set(key, block);
  }
}

// =============================================================================
// 插件状态（每个 setup 调用一份；OpenCode 可能按目录多次实例化插件）
// =============================================================================

const PLUGIN_VERSION = "0.1.0";
const PROTOCOL_VERSION = 1;
const COMPILE_BUDGET_MS = 200;

// SPECRUNE_PLUGIN_DEBUG 打开后，握手与注入的关键节点各打一行到 stderr。
// 插件跑在宿主进程里，出问题时唯一的观测口就是宿主日志——没有这个开关，
// 「注入没生效」和「注入了但内容为空」在外部看来是同一件事。
const DEBUG = process.env["SPECRUNE_PLUGIN_DEBUG"] === "1";

function debug(msg: string): void {
  if (DEBUG) process.stderr.write(`[specrune] ${msg}\n`);
}

const client = new DaemonClient(resolveSocketPath(), readDaemonToken, COMPILE_BUDGET_MS);
const handshaked = new Set<string>();
let daemonDown = false; // 一轮会话里「守护进程不在」只告警一次，不刷屏

// mapAgent 把 OpenCode 的 agent 名翻译成 SpecRune 的子代理角色。
//
// 两边的命名体系是独立演化的：OpenCode 是 build/plan/general，SpecRune 是
// implement/check/research，直接透传会让守护进程校验报错，注入整轮失败。
// SpecRune 自己落的子代理（specrune-implement / -check / -research）也会作为
// agent 名回到这里，必须一并收录——否则它们会落到下面的默认 implement 上，
// check / research 子代理拿到的是实现角色的上下文。
// 未收录的自定义 agent 返回空串——调用方**不传** agent 字段，守护进程回落
// 默认的 implement；这比猜一个映射更安全（SpecRune 的实现角色是最常见默认）。
function mapAgent(agent: string | undefined): string | undefined {
  switch (agent) {
    case "build", "specrune-implement":
      return "implement"; // OpenCode 的执行角色 / SpecRune 实现子代理
    case "plan", "specrune-research":
      return "research"; // 规划以读与调研为主 / SpecRune 调研子代理
    case "specrune-check":
      return "check";
    default:
      return undefined;
  }
}

interface PromptEvent {
  sessionID: string;
  messageID?: string;
}

interface ContextEvent {
  sessionID: string;
  agent?: string;
  // system 是 {type:"text",text} 块数组；追加块 = 注入，前缀保持逐字节稳定。
  system: Array<{ type: string; text: string }>;
}

interface ToolEvent {
  tool: string;
  sessionID?: string;
  input?: unknown;
}

// resolveRepoRoot 从起点目录向上找 `.trellis`。
//
// OpenCode 的项目目录不保证是仓库根（从子目录启动、monorepo），直接把 cwd
// 当 repoRoot 会让守护进程回答「这不是一个 Trellis 项目」——注入静默消失，
// 而症状看起来像守护进程坏了。向上走到根为止，找不到就原样返回（交给守护
// 进程去明确报错，那条错误比这里猜一个仓库强）。
// SPECRUNE_REPO 是显式覆盖（与 CLI 同名，见 §13.3），优先于向上查找。
function resolveRepoRoot(baseDir: string): string {
  const start = process.env["SPECRUNE_REPO"] || baseDir;
  let dir = path.resolve(start);
  for (;;) {
    if (existsSync(path.join(dir, ".trellis"))) return dir;
    const parent = path.dirname(dir);
    if (parent === dir) return path.resolve(start);
    dir = parent;
  }
}

function warnOnceDaemonDown(): void {
  if (daemonDown) return;
  daemonDown = true;
  process.stderr.write("[specrune] 守护进程不可用，本轮注入降级（不影响 Agent 运行）\n");
}

// handshake 在每条会话的第一条发言时执行：登记仓库、校验协议版本。
// needsRestart 说明旧守护进程握着旧协议——由这里请求它退出并重新拉起，
// 单例锁握在旧实例手里，客户端不做这件事就没有人做（规格 §3.4）。
async function handshake(ev: PromptEvent, repoRoot: string): Promise<void> {
  if (handshaked.has(ev.sessionID)) return;
  handshaked.add(ev.sessionID);
  try {
    const ready = await ensureDaemon();
    if (!ready) {
      warnOnceDaemonDown();
      return;
    }
    const params = {
      repoRoot,
      clientVersion: PLUGIN_VERSION,
      protocolVersion: PROTOCOL_VERSION,
      contextKey: `opencode_${ev.sessionID}`,
      platform: "opencode",
    };
    const res = await client.call<{ needsRestart?: boolean; restartReason?: string }>("session.handshake", params);
    if (res.ok) {
      debug(`握手完成 session=${ev.sessionID} repo=${repoRoot}`);
      if (res.value?.needsRestart) {
        process.stderr.write(`[specrune] 协议不一致，正在重启守护进程：${res.value.restartReason ?? ""}\n`);
        await client.shutdown();
        const reready = await ensureDaemon();
        if (reready) await client.call("session.handshake", params);
      }
    } else if (res.reason === "error") {
      debug(`握手被拒（守护进程有应答，本轮注入将跳过）：${res.message ?? ""}`);
    } else {
      warnOnceDaemonDown();
    }
  } catch (e) {
    process.stderr.write(`[specrune] 握手失败（已降级）：${(e as Error).message}\n`);
  }
}

// injectContext 在每轮上下文组装时编译并追加注入块。
//
// 为什么每轮都调：任务状态在会话中途可能切换（task start / finish），
// 注入块必须跟着走；块内容由守护进程按快照编译，任务不变则逐字节相同，
// 前缀缓存不会因此失效。守护进程超时或不在时回退微缓存，再不行就跳过。
async function injectContext(ev: ContextEvent, repoRoot: string): Promise<void> {
  try {
    if (!Array.isArray(ev.system)) return;
    const key = client.cacheKey(repoRoot, ev.agent);
    const agent = mapAgent(ev.agent);
    const params: Record<string, unknown> = {
      repoRoot,
      contextKey: `opencode_${ev.sessionID}`,
      platform: "opencode",
    };
    // 未映射到角色时不带 agent 字段，守护进程回落默认 implement——比猜一个
    // 映射再吃校验错误安全。
    if (agent) params["agent"] = agent;
    const res = await client.call<{ block?: string }>("context.compile", params);
    if (res.ok && res.value?.block) {
      client.cacheSet(key, res.value.block);
      ev.system.push({ type: "text", text: res.value.block });
      debug(`注入 ${Buffer.byteLength(res.value.block, "utf8")} 字节（agent=${agent ?? "默认"} session=${ev.sessionID}）`);
      return;
    }
    if (!res.ok && res.reason === "error") {
      // 守护进程应答了业务错误——最常见是「没有活跃任务」。这是**正常**状态
      // （无任务即无上下文），静默跳过；告警留给真正的故障。
      debug(`跳过注入：${res.message ?? ""}`);
      return;
    }
    if (res.ok) {
      debug("跳过注入：compile 返回空块");
      return;
    }
    const cached = client.cacheGet(key);
    if (cached) {
      ev.system.push({ type: "text", text: cached });
      debug(`注入微缓存 ${Buffer.byteLength(cached, "utf8")} 字节（compile ${res.reason}）`);
      return;
    }
    warnOnceDaemonDown();
  } catch (e) {
    process.stderr.write(`[specrune] 注入失败（已跳过本轮）：${(e as Error).message}\n`);
  }
}

// parseTaskSubcommands 从 shell 命令串里识别会话敏感的 task 子命令。
//
// 这是 shell 票据的写端。存在理由是实测结论（见 Go 侧 active.go 的票据注释）：
// **没有任何被调研的平台会把会话 id 导出到 shell 子进程**——OpenCode 也是。
// 于是 `specrune task start <ref>` 在 OpenCode 的 bash 里跑时无从得知自己属于
// 哪个会话，任务指针写不到 `opencode_<sessionID>` 名下，注入就永远不会发生。
// 钩子恰好在 shell 命令执行**前**触发，这里是唯一能桥接的时机。
//
// 只认显式 `specrune task start/current/finish`（带路径前缀也认）；解析不出
// 任务引用的 start 不写——票据侧 taskRefsMatch 对空引用本来也判不中。
function parseTaskSubcommands(command: string): Array<{ name: string; task_ref?: string }> {
  const out: Array<{ name: string; task_ref?: string }> = [];
  const re = /\bspecrune\s+task\s+(start|current|finish)\b(?:\s+([^\s;&|]+))?/g;
  let m: RegExpExecArray | null;
  while ((m = re.exec(command)) !== null) {
    const name = m[1];
    if (name === "start") {
      const ref = m[2];
      if (!ref || ref.startsWith("-")) continue;
      out.push({ name, task_ref: ref });
    } else {
      out.push({ name });
    }
  }
  return out;
}

// writeShellTicket 在 shell 工具执行前写一张 30 秒票据。
//
// 字段与 TTL 必须与 Go 侧 lookupShellTicketContextKey 的读取逻辑逐项一致
// （.trellis/.runtime/shell-tickets/*.json，TTL 30 秒与 ShellTicketTTLSeconds
// 对齐）。任何一步失败都静默退化为「无身份」——那是 task start 会显式报错的
// 状态，不是崩溃状态。
function writeShellTicket(ev: ToolEvent, repoRoot: string): void {
  try {
    if (ev.tool !== "shell" || !ev.sessionID) return;
    const input = ev.input as { command?: string; workdir?: string } | undefined;
    if (!input?.command) return;
    const subs = parseTaskSubcommands(input.command);
    if (subs.length === 0) return; // 没有会话敏感的命令就不需要桥接
    // 非 SpecRune 仓库不落任何文件：不能因为装了 OpenCode 就在每个项目里
    // 制造 .trellis/。
    if (!existsSync(path.join(repoRoot, ".trellis"))) return;
    const dir = path.join(repoRoot, ".trellis", ".runtime", "shell-tickets");
    mkdirSync(dir, { recursive: true });
    const now = Date.now() / 1000;
    const ticket = {
      context_key: `opencode_${ev.sessionID}`,
      platform: "opencode",
      cwd: input.workdir || repoRoot,
      created_at_epoch: now,
      expires_at_epoch: now + 30,
      subcommands: subs,
    };
    const file = path.join(dir, `opencode_${ev.sessionID.replace(/[^\w-]/g, "_")}.json`);
    writeFileSync(file, JSON.stringify(ticket), "utf8");
    debug(`写 shell 票据：${subs.map((s) => s.name).join(" / ")}`);
  } catch {
    /* 票据是尽力而为：失败退化为无身份，命令侧会显式报错，不会静默错绑 */
  }
}

// auditToolCall 只读审计：打到 stderr，由 OpenCode 收进日志。不拦截、不改参。
function auditToolCall(ev: ToolEvent): void {
  try {
    let input = "";
    try {
      input = JSON.stringify(ev.input ?? "").slice(0, 200);
    } catch {
      input = String(ev.input).slice(0, 200);
    }
    process.stderr.write(`[specrune-audit] ${ev.tool} ${input}\n`);
  } catch {
    /* 审计是旁路，任何失败都不许影响工具调用 */
  }
}

// =============================================================================
// 插件入口
// =============================================================================

// 钩子注册在 setup 闭包里而不是模块顶层：OpenCode 可能以不同项目目录多次
// 实例化同一份插件，repoRoot 必须跟各自的 location.directory 走，共享的
// 只有连接与微缓存。
const setup = async (ctx: {
  location?: { directory?: string };
  session: { hook: (name: string, handler: (ev: any) => Promise<void>) => void };
  tool: { hook: (name: string, handler: (ev: any) => Promise<void>) => void };
}) => {
  const baseDir = ctx.location?.directory || process.cwd();
  const repoRoot = () => resolveRepoRoot(baseDir);

  ctx.session.hook("prompt", async (ev: PromptEvent) => {
    try {
      await handshake(ev, repoRoot());
    } catch {
      /* 握手失败绝不阻断会话启动：注入降级会兜底 */
    }
  });

  ctx.session.hook("context", async (ev: ContextEvent) => {
    await injectContext(ev, repoRoot());
  });

  ctx.tool.hook("execute.before", async (ev: ToolEvent) => {
    auditToolCall(ev);
    writeShellTicket(ev, repoRoot());
  });
};

export default {
  id: "specrune",
  // 字段名必须是 setup：2.0.15 的加载 schema 只认 id + setup/effect 之一，
  // 名字写错（比如 dev 分支的 server）整份插件会被静默拒载。
  setup,
};
