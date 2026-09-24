import net from "node:net";
import { encodeFrame, FrameReader } from "./framing.ts";
import type {
  CompileParams,
  CompileResult,
  HandshakeParams,
  HandshakeResult,
  PingResult,
  RpcErrorDTO,
} from "./types.ts";

// RpcError 是 JSON-RPC 错误，携带 code 以便区分「守护进程卡死」与「已死」。
export class RpcError extends Error {
  code: number;
  data?: unknown;
  constructor(code: number, message: string, data?: unknown) {
    super(message);
    this.name = "RpcError";
    this.code = code;
    this.data = data;
  }
}

// TimeoutError 表示单次调用超预算（默认 200ms）。注入降级就靠它：
// 超时绝不阻塞推理循环，而是回退到微缓存或跳过本轮注入。
export class TimeoutError extends Error {
  constructor(message: string) {
    super(message);
    this.name = "TimeoutError";
  }
}

// SocketDialer 建立并返回底层流式 socket。默认实现连 AF_UNIX 域套接字。
//
// 为什么留这个注入点：客户端的正确性（分帧、超时、错误传播、通知分发、微缓存）
// 必须在没有守护进程的机器上也能验证——Windows 上并非每台机器都允许 Node 创建
// AF_UNIX 套接字（libuv 直接报 EACCES），而 Go 侧守护进程本身没问题。
// 注入 dial 之后，测试可以拿任意流式传输（本机 TCP / 命名管道）驱动同一份协议代码。
export type SocketDialer = (target: string) => net.Socket;

export interface RpcClientOptions {
  // 建立连接的最长等待时间。
  connectTimeoutMs?: number;
  // 单次调用的最长等待时间（注入预算）。默认 200ms。
  callTimeoutMs?: number;
  // 自定义底层传输（测试用）。不传则连 AF_UNIX 域套接字。
  dial?: SocketDialer;
  // 访问令牌。守护进程对每条请求校验它；为空表示「我没有票」。
  //
  // 不做「连接时握手一次」那种优化：令牌的存在意义是让轮换立即失效旧
  // 客户端，而握手一次就意味着一条长连接终生不校验——轮换形同虚设。
  token?: string;
}

interface Pending {
  resolve: (v: unknown) => void;
  reject: (e: Error) => void;
  timer: NodeJS.Timeout;
}

type NotificationHandler = (method: string, params: unknown) => void;

// DaemonClient 是扩展侧与守护进程之间的 JSON-RPC 2.0 客户端。
//
// 关键点（与 Go 侧一致）：
//  - 单次调用设硬超时（callTimeoutMs），超时即 reject 并销毁底层连接。
//    Node 的 socket timeout 会真正中断挂起的 I/O，不会留下半死连接。
//  - 维护「上一个已知可用的上下文块」微缓存：守护进程不可用时注入降级，
//    但不阻塞 Agent 的推理循环。
//  - 守护进程推送的通知（state.changed / subagent.event）通过 onNotification 暴露。
export class DaemonClient {
  private sock: net.Socket | null = null;
  private reader: FrameReader;
  private pending = new Map<number, Pending>();
  private notifHandlers: NotificationHandler[] = [];
  private nextId = 1;
  private connecting: Promise<void> | null = null;
  private closed = false;
  // 微缓存：key = repoRoot|taskRef|agent → 最近一次成功的注入块。
  private cache = new Map<string, CompileResult>();

  private readonly socketPath: string;
  private readonly connectTimeoutMs: number;
  private readonly callTimeoutMs: number;
  private readonly dial: SocketDialer;
  private readonly token: string;

  constructor(socketPath: string, opts: RpcClientOptions = {}) {
    this.socketPath = socketPath;
    this.connectTimeoutMs = opts.connectTimeoutMs ?? 1500;
    this.callTimeoutMs = opts.callTimeoutMs ?? 200;
    this.dial = opts.dial ?? ((target) => net.connect({ path: target }));
    this.token = opts.token ?? "";
    this.reader = new FrameReader((msg) => this.handleMessage(msg));
  }

  // connect 建立（或复用）到守护进程的 AF_UNIX 连接。
  connect(): Promise<void> {
    if (this.sock && !this.sock.destroyed) return Promise.resolve();
    if (this.connecting) return this.connecting;
    this.connecting = new Promise<void>((resolve, reject) => {
      const sock = this.dial(this.socketPath);
      const timer = setTimeout(() => {
        sock.destroy();
        reject(new TimeoutError(`连接守护进程超时（${this.connectTimeoutMs}ms）`));
      }, this.connectTimeoutMs);
      sock.once("connect", () => {
        clearTimeout(timer);
        this.sock = sock;
        this.connecting = null;
        resolve();
      });
      sock.on("data", (chunk: Buffer) => {
        try {
          this.reader.feed(chunk);
        } catch (e) {
          this.failAll(e instanceof Error ? e : new Error(String(e)));
          this.close();
        }
      });
      sock.once("error", (err) => {
        clearTimeout(timer);
        this.connecting = null;
        reject(err);
      });
      // 只认自己这条连接：超时销毁旧连接后我们会立刻重连，
      // 而旧 socket 的 'close' 事件是在下一个 tick 才到的——如果不比对身份，
      // 它会把新连接上正在等待的请求一起 reject 掉。
      sock.once("close", () => {
        if (this.sock !== sock) return;
        this.sock = null;
        this.failAll(new Error("守护进程连接已关闭"));
      });
    });
    return this.connecting;
  }

  private handleMessage(msg: Record<string, unknown>): void {
    const id = msg["id"];
    if (id === undefined || id === null) {
      // 通知（无 id）：推送给订阅者。
      const method = msg["method"];
      if (typeof method === "string") {
        const params = msg["params"];
        for (const h of this.notifHandlers) h(method, params);
      }
      return;
    }
    const idNum = Number(id);
    const p = this.pending.get(idNum);
    if (!p) return;
    clearTimeout(p.timer);
    this.pending.delete(idNum);
    const errObj = msg["error"] as RpcErrorDTO | undefined;
    if (errObj && typeof errObj === "object") {
      p.reject(new RpcError(errObj.code, errObj.message, errObj.data));
      return;
    }
    p.resolve(msg["result"]);
  }

  // call 发送一个请求并等待响应，受 callTimeoutMs 约束。
  async call<T = unknown>(method: string, params: unknown, timeoutMs?: number): Promise<T> {
    if (this.closed) throw new Error("客户端已关闭");
    await this.connect();
    const sock = this.sock;
    if (!sock || sock.destroyed) throw new Error("守护进程连接不可用");

    const id = this.nextId++;
    const budget = timeoutMs ?? this.callTimeoutMs;
    const payload = { jsonrpc: "2.0", id, method, params, token: this.token };
    const resp = await new Promise<unknown>((resolve, reject) => {
      const timer = setTimeout(() => {
        this.pending.delete(id);
        // 真实取消挂起的 I/O：销毁连接，释放连接槽，不让它一直挂着。
        // 目的明确≠可靠：销毁后 'close' 还在下一个 tick 才到，而那时可能已经重连，
        // 所以这里立刻摘掉 this.sock，别让后续请求误用这条死连接。
        if (this.sock === sock) this.sock = null;
        sock.destroy();
        reject(new TimeoutError(`调用 ${method} 超时（${budget}ms），已降级`));
      }, budget);
      this.pending.set(id, {
        resolve,
        reject,
        timer,
      });
      try {
        sock.write(encodeFrame(payload));
      } catch (e) {
        clearTimeout(timer);
        this.pending.delete(id);
        reject(e instanceof Error ? e : new Error(String(e)));
      }
    });
    return resp as T;
  }

  notify(method: string, params: unknown): void {
    if (!this.sock || this.sock.destroyed) return;
    try {
      this.sock.write(encodeFrame({ jsonrpc: "2.0", method, params, token: this.token }));
    } catch {
      /* 通知失败静默丢弃：注入降级已经处理，不值得为通知再报错 */
    }
  }

  onNotification(handler: NotificationHandler): void {
    this.notifHandlers.push(handler);
  }

  // ---- 微缓存：注入块的「最后一个已知可用值」 ----

  cacheKey(repoRoot: string, taskRef?: string, agent?: string): string {
    return `${repoRoot}|${taskRef ?? ""}|${agent ?? ""}`;
  }

  cacheGet(key: string): CompileResult | undefined {
    return this.cache.get(key);
  }

  cacheSet(key: string, value: CompileResult): void {
    // 只保留最近 16 份，防止长时间运行无界增长。
    if (this.cache.size > 16) {
      const first = this.cache.keys().next().value;
      if (first !== undefined) this.cache.delete(first);
    }
    this.cache.set(key, value);
  }

  private failAll(err: Error): void {
    for (const [, p] of this.pending) {
      clearTimeout(p.timer);
      p.reject(err);
    }
    this.pending.clear();
  }

  close(): void {
    this.closed = true;
    this.connecting = null;
    if (this.sock) {
      this.sock.destroy();
      this.sock = null;
    }
  }

  // ---- 业务快捷方法（带微缓存 + 超时降级） ----

  async ping(): Promise<PingResult> {
    return this.call<PingResult>("daemon.ping", {});
  }

  async handshake(params: HandshakeParams): Promise<HandshakeResult> {
    return this.call<HandshakeResult>("session.handshake", params);
  }

  // shutdown 请求守护进程优雅退出。
  //
  // 唯一的实际用途是「版本不一致时换一个新实例」：旧守护进程握着旧协议，
  // 不让它退出就没有新实例的位置（单例锁握在它手里）。这条路径必须存在，
  // 否则握手返回 needsRestart 就成了只能给人看、没人去执行的空话。
  async shutdown(): Promise<void> {
    await this.call("daemon.shutdown", {});
    this.close();
  }

  // compile 注入编译，成功则写入微缓存；调用方负责在超时/失败时回退缓存。
  async compile(params: CompileParams): Promise<CompileResult> {
    const res = await this.call<CompileResult>("context.compile", params);
    if (res && res.block) {
      this.cacheSet(this.cacheKey(params.repoRoot, params.taskRef, params.agent), res);
    }
    return res;
  }

  // compileOrFallback 在守护进程不可用或超时时返回微缓存（若有），否则返回 null。
  async compileOrFallback(params: CompileParams): Promise<CompileResult | null> {
    try {
      return await this.compile(params);
    } catch {
      return this.cacheGet(this.cacheKey(params.repoRoot, params.taskRef, params.agent)) ?? null;
    }
  }
}
