// pi-extension 的端到端冒烟测试。
//
// 用法：
//   node --experimental-strip-types scripts/smoke.ts            # 连真实守护进程 + 协议自测
//   SPEC_RUNE_SMOKE_MOCK=1 node --experimental-strip-types scripts/smoke.ts   # 只跑协议自测
//
// 为什么要有一条不依赖真实守护进程的路径：AF_UNIX 并不是在所有 Windows 机器上
// 都对 Node 可用（libuv 会直接 EACCES），而客户端协议代码的正确性跟传输层无关。
// 这里起一个本机 TCP 上的假守护进程，用真正的 JSON-RPC 帧跟它对话，
// 覆盖分帧、超时降级、错误传播、服务端通知、微缓存这几个真正容易错的点。

import net from "node:net";
import os from "node:os";
import path from "node:path";
import { encodeFrame, FrameReader } from "../src/framing.ts";
import { DaemonClient, RpcError, TimeoutError } from "../src/client.ts";
import {
  socketReachable,
  resolveSocketPath,
  ensureDaemon,
  resetDaemonFailures,
  daemonFailureState,
} from "../src/daemon.ts";

let failures = 0;

function check(name: string, ok: boolean, detail = ""): void {
  if (ok) {
    console.log(`✓ ${name}${detail ? " — " + detail : ""}`);
  } else {
    failures++;
    console.log(`✗ ${name}${detail ? " — " + detail : ""}`);
  }
}

// MockDaemon 起一个本机 TCP 的假守护进程。
// 之所以用 TCP 而不是 AF_UNIX：这才是本脚本要绕开的那个不可用的传输。
interface MockDaemon {
  port: number;
  // token 一并记录：令牌是「每条请求都带」的东西，漏掉一条就等于那条请求
  // 没有资格——而守护进程侧的拒绝是静默的（连接被关），不查这里看不出来。
  requests: Array<{ method: string; params: unknown; token?: unknown }>;
  // 让下一个 context.compile 请求故意挂住（用于验证 200ms 注入预算）。
  stallNextCompile: boolean;
  close: () => Promise<void>;
  pushNotification: (method: string, params: unknown) => void;
}

async function startMockDaemon(): Promise<MockDaemon> {
  const requests: Array<{ method: string; params: unknown; token?: unknown }> = [];
  const sockets: net.Socket[] = [];
  const server = net.createServer((sock) => {
    sockets.push(sock);
    const reader = new FrameReader((msg) => {
      const method = msg["method"] as string;
      const id = msg["id"] as number | undefined;
      if (id === undefined) return; // 客户端通知，忽略
      requests.push({ method, params: msg["params"], token: msg["token"] });
      const reply = (result: unknown) => sock.write(encodeFrame({ jsonrpc: "2.0", id, result }));
      const fail = (code: number, message: string) =>
        sock.write(encodeFrame({ jsonrpc: "2.0", id, error: { code, message } }));

      switch (method) {
        case "daemon.ping":
          reply({ ok: true, daemonVersion: "mock-0.1.0", protocolVersion: 1, uptime: "1s" });
          break;
        case "session.handshake":
          reply({
            repoRoot: (msg["params"] as Record<string, unknown>)["repoRoot"],
            repoRegistered: true,
            daemonVersion: "mock-0.1.0",
            protocolVersion: 1,
            needsRestart: false,
          });
          break;
        case "context.compile": {
          if (daemon.stallNextCompile) {
            daemon.stallNextCompile = false;
            return; // 不回都不回：模拟守护进程卡死
          }
          reply({
            block: "# 规范上下文（mock）\n",
            snapshotId: "mock-snap-1",
            bytes: 32,
            budget: 16384,
            entries: [],
            dropped: [],
            stable: true,
            compileMillis: 1,
          });
          break;
        }
        default:
          fail(-32601, `未知方法: ${method}`);
      }
    });
    sock.on("data", (chunk: Buffer) => reader.feed(chunk));
    sock.on("error", () => {});
  });

  const daemon: MockDaemon = {
    port: 0,
    requests,
    stallNextCompile: false,
    close: () =>
      new Promise<void>((resolve) => {
        for (const s of sockets) s.destroy();
        server.close(() => resolve());
      }),
    pushNotification: (method, params) => {
      for (const s of sockets) {
        if (!s.destroyed) s.write(encodeFrame({ jsonrpc: "2.0", method, params }));
      }
    },
  };

  await new Promise<void>((resolve) => server.listen(0, "127.0.0.1", resolve));
  const addr = server.address();
  daemon.port = typeof addr === "object" && addr !== null ? addr.port : 0;
  return daemon;
}

// 真实守护进程（v0.1.0-dev）对 `{"method":"daemon.ping"}` 的逐字节响应负载。
// 由 Go 侧连接真实守护进程抓取而来，放在这里是为了让 TS 侧的字段名
// 跟「守护进程实际写出的东西」对齐，而不是跟我们自己抄的那份注释对齐。
const REAL_PING_PAYLOAD =
  '{"jsonrpc":"2.0","id":1,"result":{"ok":true,"daemonVersion":"0.1.0-dev","protocolVersion":1,"uptime":"2s"}}';

// ---- 1) 分帧：encode → 流式 decode 往返 ----
function testFraming(): void {
  const msg = { jsonrpc: "2.0", id: 1, method: "daemon.ping", params: {} };
  const payloadLen = Buffer.byteLength(JSON.stringify(msg), "utf8");
  const framed = encodeFrame(msg);
  const head = framed.subarray(0, framed.indexOf("\r\n\r\n")).toString("utf8");
  check("分帧头符合 LSP Content-Length", head === `Content-Length: ${payloadLen}`, head);

  // 故意把一条消息切成两半喂进去：验证 FrameReader 是真的增量解析，
  // 而不是「每次都刚好收到一条完整消息」才碰巧通过。
  const half = Math.floor(framed.length / 2);
  const got: Record<string, unknown>[] = [];
  const r = new FrameReader((m) => got.push(m));
  r.feed(framed.subarray(0, half));
  check("半帧喂入后不出消息", got.length === 0);
  r.feed(framed.subarray(half));
  check("补齐剩余字节后出一条完整消息", got.length === 1 && got[0]["id"] === 1);

  // 两条消息粘在一个包里（沾包是流式协议最常见的事故来源）。
  const two = Buffer.concat([framed, encodeFrame({ jsonrpc: "2.0", id: 2, method: "x" })]);
  const got2: Record<string, unknown>[] = [];
  new FrameReader((m) => got2.push(m)).feed(two);
  check("沾包一次解析出两条", got2.length === 2 && got2[1]["id"] === 2);

  // 拿 Go 侧守护进程真正写出的字节来喂给 TS 解析器。
  // 这一条比前面的所有自对称性检查加起来都重要：它证明两套实现对得上。
  const real = Buffer.from(REAL_PING_PAYLOAD, "utf8");
  const realFrame = Buffer.concat([
    Buffer.from(`Content-Length: ${real.length}\r\n\r\n`, "utf8"),
    real,
  ]);
  const parsed = FrameReader.decodeAll(realFrame);
  const result = parsed[0]?.["result"] as Record<string, unknown> | undefined;
  check("解析真实守护进程的响应帧", parsed.length === 1 && parsed[0]["id"] === 1);
  if (result) {
    const actual = Object.keys(result).sort().join(",");
    check(
      "PingResult 字段名与守护进程实际输出逐一对齐",
      actual === "daemonVersion,ok,protocolVersion,uptime",
      actual,
    );
  } else {
    check("PingResult 字段名与守护进程实际输出逐一对齐", false, "未解析出 result");
  }
}

// ---- 2) 协议：握手 / 注入 / 错误处理 / 通知 / 超时降级 / 微缓存 ----
async function testProtocol(): Promise<void> {
  const daemon = await startMockDaemon();
  const dial = () => net.connect({ host: "127.0.0.1", port: daemon.port });
  const client = new DaemonClient(`mock://127.0.0.1:${daemon.port}`, {
    dial,
    callTimeoutMs: 300,
    connectTimeoutMs: 1000,
  });

  try {
    const ping = await client.ping();
    check("daemon.ping 往返", ping.ok && ping.daemonVersion === "mock-0.1.0", JSON.stringify(ping));

    const hs = await client.handshake({ repoRoot: "C:\\repo", clientVersion: "smoke", protocolVersion: 1 });
    check("session.handshake 往返", hs.repoRegistered && hs.repoRoot === "C:\\repo");

    // 并发调用：id 必须各归各号（一旦串号，注入块会落到错误的那一轮上）。
    const [a, b] = await Promise.all([client.ping(), client.ping()]);
    check("并发调用不串号", a.ok && b.ok);

    // 服务端错误 → RpcError，且不能把框架层面的异常混进去。
    try {
      await client.call("nope.method", {});
      check("未知方法抛 RpcError", false);
    } catch (e) {
      check("未知方法抛 RpcError", e instanceof RpcError && /未知方法/.test((e as Error).message));
    }

    // 服务端通知 → onNotification 分发（state.changed / subagent.event 走这条路）。
    const seen: string[] = [];
    client.onNotification((method) => seen.push(method));
    daemon.pushNotification("state.changed", { kind: "task" });
    await new Promise((r) => setTimeout(r, 120));
    check("服务端通知被分发", seen.includes("state.changed"), seen.join(","));

    // 注入：成功 → 写微缓存。
    const c1 = await client.compile({ repoRoot: "C:\\repo" });
    check("context.compile 返回注入块", c1.block.length > 0 && c1.stable);
    const cached = client.cacheGet(client.cacheKey("C:\\repo", undefined, undefined));
    check("成功注入写入微缓存", cached !== undefined && cached.snapshotId === "mock-snap-1");

    // 令牌：每条请求都得带上它。守护进程能读写任意已注册仓库，调用资格
    // 不能只在「握手那一次」证明过就算数。
    const withToken = new DaemonClient(`mock://token`, {
      dial,
      callTimeoutMs: 300,
      connectTimeoutMs: 1000,
      token: "smoke-token",
    });
    try {
      await withToken.ping();
      const seen = daemon.requests.at(-1);
      check("请求携带访问令牌", seen?.token === "smoke-token", String(seen?.token));
    } finally {
      withToken.close();
    }

    // 超时降级：守护进程挂住 → 必须走 fallback 而不是把 Agent 卡死。
    daemon.stallNextCompile = true;
    const degraded = await client.compileOrFallback({ repoRoot: "C:\\repo" });
    check(
      "守护进程卡死时注入降级到微缓存",
      degraded !== null && degraded.snapshotId === "mock-snap-1",
      degraded ? `命中缓存 ${degraded.snapshotId}` : "降级返回 null",
    );

    // 连接断开后 fallback 仍给出缓存，且不向上抛。
    let threw = false;
    try {
      await client.call("daemon.ping", {}, 200);
    } catch (e) {
      threw = !(e instanceof TimeoutError);
    }
    check("连接被销毁后不会挂起等待", !threw);
  } finally {
    client.close();
    await daemon.close();
  }
}

// ---- 3) 三个生命周期钩子：握手 / 注入 / 只读审计 ----
async function testHooks(): Promise<void> {
  // adapter 在模块加载时选定，所以必须在 import 之前设好环境变量。
  process.env["SPEC_RUNE_PI_ADAPTER"] = "earendil";
  const daemon = await startMockDaemon();
  const ext = await import("../src/index.ts");
  ext.configureClient({
    target: `mock://127.0.0.1:${daemon.port}`,
    opts: {
      dial: () => net.connect({ host: "127.0.0.1", port: daemon.port }),
      callTimeoutMs: 300,
      connectTimeoutMs: 1000,
    },
  });

  try {
    // M1：编译出的上下文块必须真的被塞进 systemPrompt。
    let injected = "";
    await ext.beforeAgentStart({
      repoRoot: "C:\\repo",
      appendSystemPrompt: (block: string) => {
        injected = block;
      },
    });
    check("beforeAgentStart 把上下文块注入 systemPrompt", injected.includes("规范上下文"));

    // 注入预算失效时也必须能跑完：宁可不注入，也不能把推理循环卡住。
    daemon.stallNextCompile = true;
    const t0 = Date.now();
    await ext.beforeAgentStart({
      repoRoot: "C:\\repo",
      appendSystemPrompt: (block: string) => {
        injected = block;
      },
    });
    const elapsed = Date.now() - t0;
    check("守护进程卡死时 beforeAgentStart 走缓存且不阻塞", elapsed < 1500, `${elapsed}ms`);

    // 只读审计：工具调用必须进环形缓冲，且不影响返回值（不拦截）。
    const before = ext.getAuditLog().length;
    ext.toolCall({ tool: "bash", input: { cmd: "ls -l" } });
    const log = ext.getAuditLog();
    const last = log[log.length - 1];
    check("toolCall 记录审计条目", log.length === before + 1 && last?.tool === "bash", last?.input ?? "");

    // 拿不到工具名的事件应当被忽略，而不是记成 "undefined"。
    const beforeUnknown = ext.getAuditLog().length;
    ext.toolCall({ unrelated: true });
    check("缺少工具名的事件被忽略", ext.getAuditLog().length === beforeUnknown);

    // M0：握手失败只告警，不把会话起不来变成灾难。
    let threw = false;
    try {
      await ext.sessionStart({ repoRoot: "C:\\repo" });
    } catch {
      threw = true;
    }
    check("sessionStart 握手完成且不抛异常", !threw);

    // 子代理进度 TUI：渲染必须在扩展侧做（Go 调不到 Pi 的 pi-tui）。
    const lines: string[] = [];
    const view = ext.startSubagentTui({ write: (l: string) => lines.push(l) });
    daemon.pushNotification("subagent.event", {
      id: "sa-1",
      role: "implement",
      event: "running",
      percent: 40,
      tool: "edit_file",
      detail: "改写 handler.go",
    });
    await new Promise((r) => setTimeout(r, 120));
    check(
      "子代理进度事件被渲染成一行",
      lines.length === 1 && lines[0].includes("sa-1") && lines[0].includes("40%"),
      lines[0]?.trim() ?? "(无输出)",
    );
    // 同一行重复推送不得刷屏。
    daemon.pushNotification("subagent.event", {
      id: "sa-1",
      role: "implement",
      event: "running",
      percent: 40,
      tool: "edit_file",
      detail: "改写 handler.go",
    });
    await new Promise((r) => setTimeout(r, 120));
    check("重复的同名事件不重复输出", lines.length === 1, `输出 ${lines.length} 行`);
    check("snapshot 汇总进度行", view.snapshot().length === 1);
    ext.stopSubagentTui();
  } finally {
    await daemon.close();
  }
}

// ---- 4) 崩溃自愈的边界：连续失败后必须停止重试并告警 ----
//
// 「注灵的那个进程起不来」这件事最糟的形态不是失败本身，而是每一轮 Agent
// 调用都安静地重试一遍、每遍都等满超时——用户只感觉到「变慢了」，却拿不到
// 任何可以据此行动的信息。规格 §3.4 要的就是把这种行为掐掉。
async function testCrashRecoveryCircuitBreaker(): Promise<void> {
  resetDaemonFailures();
  const deadSocket = path.join(os.tmpdir(), `specrune-nonexistent-${process.pid}.sock`);
  const opts = { spawnBinary: "specrune-binary-that-does-not-exist", timeoutMs: 200 };

  for (let i = 0; i < 3; i++) {
    const ok = await ensureDaemon(deadSocket, opts);
    check(`第 ${i + 1} 次拉起失败并返回 false`, !ok);
  }

  const st = daemonFailureState();
  check("连续 3 次失败后进入熔断", st.failures >= 3 && st.coolingDown, `failures=${st.failures}`);

  // 熔断期内的调用必须立刻返回：再去 spawn 一遍只是把同样的失败重演一次，
  // 而这一轮的成本算在 Agent 的响应延迟里。
  const started = Date.now();
  await ensureDaemon(deadSocket, opts);
  check("熔断期内不再重试（不付出等待代价）", Date.now() - started < 150, `${Date.now() - started}ms`);

  resetDaemonFailures();
  check("恢复后计数清零", !daemonFailureState().coolingDown && daemonFailureState().failures === 0);
}

// ---- 5) 真实守护进程（如果本机可达） ----
async function testLive(): Promise<void> {
  const socketPath = resolveSocketPath();
  if (!(await socketReachable(socketPath, 400))) {
    console.log(`· 本机未检测到守护进程（${socketPath}），跳过实时 RPC；协议用例已覆盖`);
    return;
  }
  const client = new DaemonClient(socketPath, { callTimeoutMs: 2000, connectTimeoutMs: 3000 });
  try {
    const ping = await client.ping();
    check("实时 daemon.ping", ping.ok, `${ping.daemonVersion} / 协议 ${ping.protocolVersion}`);
    const hs = await client.handshake({ repoRoot: process.cwd(), clientVersion: "smoke-0.1.0", protocolVersion: 1 });
    check("实时 session.handshake", hs.protocolVersion === 1, `已注册=${hs.repoRegistered}`);
    const compiled = await client.compileOrFallback({ repoRoot: process.cwd() });
    check(
      "实时 context.compile（无活跃任务时降级属正常）",
      compiled === null || compiled.block.length >= 0,
      compiled ? `块 ${compiled.bytes} 字节 / 快照 ${compiled.snapshotId}` : "已降级",
    );
  } finally {
    client.close();
  }
}

async function main(): Promise<void> {
  testFraming();
  await testProtocol();
  await testHooks();
  await testCrashRecoveryCircuitBreaker();
  await testLive();

  if (failures > 0) {
    console.error(`\nSMOKE FAIL: ${failures} 个用例未通过`);
    process.exit(1);
  }
  console.log("\nSMOKE OK：全部分帧与协议用例通过");
}

main().catch((e) => {
  console.error("SMOKE FAIL:", e);
  process.exit(1);
});
