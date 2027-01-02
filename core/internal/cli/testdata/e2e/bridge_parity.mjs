// 两侧注入桥的**行为**一致性回归（Go 驱动见 bridge_parity_e2e_test.go）。
//
// 为什么不能只读 TS 源码断言字符串：本次修的三处漂移里有两处是「调用点缺一行」——
// 超时不进熔断、成功不清零计数。两侧源码里 `noteFailure` / `noteSuccess` 这两个名字
// 都在，文本断言全绿而行为是错的。本文件把两份 TS 资产**装进假宿主真跑一遍**，
// 断言的是「桥被调了几次、告警打了几次、冷却有没有生效」这些外部可观测事实。
//
// 跨平台：现有两个 e2e harness 在 Windows 上 skip，原因是假 CLI 是 POSIX `sh`
// 脚本。这里不用脚本——把假桥写成**无扩展名 CommonJS 文件 `hook-serve`**，再用
// `SPECRUNE_BIN=<node.exe>` 让扩展那句 `spawn(bin, ["hook-serve"])` 变成
// `node hook-serve`，帧管道在 Windows / POSIX 上完全一致。
//
// 两侧跑的是**同一批场景、同一套断言**——这正是 R5 要的：任一侧少了「超时计入
// 熔断」或「成功清零」，本文件对应断言立刻红，且红在该侧的断言上。
import { execFileSync } from "node:child_process";
import { existsSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { rm } from "node:fs/promises";
import { tmpdir } from "node:os";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath, pathToFileURL } from "node:url";
const HERE = dirname(fileURLToPath(import.meta.url));
// Go 侧把两份 embed 资产写到 SRC_DIR 再传进来：保证测的是**随二进制分发的那份**，
// 而不是仓库里某个可能过期的副本。
const SRC_DIR = (process.env["PARITY_SRC"] || "").trim();
const SCENARIO = (process.argv[2] || "").trim();
const SIDE = (process.argv[3] || "").trim();
const ASSET = SIDE === "pi" ? "extension.ts" : "plugin.ts";
// MAX_SPAWN_FAILURES 两侧都是 3（ipc-protocol.md §7）。这里独立写死而不从源码
// 正则抓：改坏了阈值要红，而不是跟着一起变。
const MAX_SPAWN_FAILURES = 3;
// stderr 捕获
//
// 熔断告警是扩展直接 `process.stderr.write` 的（不经 debug()），它是**唯一**能证明
// 「冷却真的触发了」的外部信号。这里劫持 write 并**原样转发**——转发是为了让 Go 侧
// 仍然看得到 harness 自己的 FAIL 行。
const captured = [];
{
  const real = process.stderr.write.bind(process.stderr);
  process.stderr.write = (chunk, ...rest) => {
    captured.push(String(chunk));
    return real(chunk, ...rest);
  };
}
const results = [];
function check(name, cond, extra = "") {
  results.push({ name, ok: !!cond, extra });
  if (!cond) console.error(`FAIL ${name} ${extra}`);
  else console.log(`ok   ${name}`);
}
// 假桥（无扩展名 CommonJS，由 `node hook-serve` 加载）
//
// 行为由工程根下的 plan 文件逐次指定：每次被 spawn 消费一项，写进 spawns 日志。
//   ok   → 回一帧合法应答，随即退出
//   hang → 读到请求后**永不回帧**，让宿主侧 BRIDGE_FALLBACK_MS 兜底判超时
//
// 为什么用 plan 而不是环境变量：环境变量对整个子进程固定，而一次宿主钩子会连发
// 多次桥调用（pi 首次 3 次、其后 2 次；oc 每次 2 次），只有逐次消费才能排出
// 「失败、失败、成功」这种顺序。
const FAKE_BRIDGE = `
const { appendFileSync, readFileSync, writeFileSync } = require("node:fs");
const { join } = require("node:path");
const dir = __dirname;
const idxFile = join(dir, "bridge-idx");
const planFile = join(dir, "bridge-plan.json");
const logFile = join(dir, "bridge-log.jsonl");
const idx = Number(readFileSync(idxFile, "utf8") || "0");
writeFileSync(idxFile, String(idx + 1));
const plan = JSON.parse(readFileSync(planFile, "utf8"));
// plan 用尽后默认成功：多出来的一次往返不该把「没到冷却」误判成「到了冷却」。
// 条目可以是字符串（"ok" / "hang" / "dead"），也可以是
// { mode: "ok", text: "VOLATILE-R2" }：逐轮换易变段文本，用来区分 append-only
// 去重与「提示已读」两条不同的抑制路径。
const entry = plan[idx] === undefined ? "ok" : plan[idx];
const mode = typeof entry === "string" ? entry : entry.mode;
const volatileText = typeof entry === "object" && typeof entry.text === "string" ? entry.text : "VOLATILE";
let buf = Buffer.alloc(0);
process.stdin.on("data", (c) => {
  buf = Buffer.concat([buf, c]);
  const he = buf.indexOf("\\r\\n\\r\\n");
  if (he < 0) return;
  const m = /Content-Length:\\s*(\\d+)/i.exec(buf.subarray(0, he).toString());
  if (!m) return;
  const len = parseInt(m[1], 10);
  const start = he + 4;
  if (buf.length < start + len) return;
  const req = JSON.parse(buf.subarray(start, start + len).toString());
  appendFileSync(logFile, JSON.stringify({ mode: mode, req: req }) + "\\n");
  if (mode === "hang") return;
  // dead 模拟「桥没给出任何帧就退出」：宿主立刻判本轮失败，不白等超时预算。
  if (mode === "dead") process.exit(1);
  // \`text\` 是 Pi 侧 session.context 的字段（按 mode 取单段），stable/volatile 是
  // OpenCode split 的字段；两个宿主共用同一座桥，假桥把两套都给全。
  const text = req.params && req.params.mode === "stable" ? "STABLE" : volatileText;
  const extra = JSON.parse(process.env.PARITY_RECEIPTS || "{}");
  if (req.method === "workflow.record" && extra.hang) return;
  const response = { id: req.id, protocol: 1 };
  if (req.method === "session.context") Object.assign(response, { stable: "STABLE", volatile: volatileText, text, ...extra });
  if (req.method === "workflow.state") response.block = "CRUMB";
  const payload = Buffer.from(JSON.stringify(response), "utf8");
  process.stdout.write(
    Buffer.concat([Buffer.from("Content-Length: " + payload.length + "\\r\\n\\r\\n"), payload]),
  );
  setTimeout(() => process.exit(0), 5);
});
`;
// Windows 上桥回包后子进程可能还持有工作目录。只对收尾目录容忍短暂占用。
async function cleanupProject(dir) {
  try {
    await rm(dir, { recursive: true, force: true, maxRetries: 3, retryDelay: 50 });
  } catch (err) {
    if (!["EPERM", "EBUSY", "ENOTEMPTY"].includes(err.code)) throw err;
    console.warn(`临时目录仍被占用 (${err.code})，跳过清理 ${dir}`);
  }
}
function newProject(plan) {
  const root = mkdtempSync(join(tmpdir(), "parity-"));
  mkdirSync(join(root, ".specrune"), { recursive: true });
  writeFileSync(join(root, "hook-serve"), FAKE_BRIDGE, "utf8");
  writeFileSync(join(root, "bridge-plan.json"), JSON.stringify(plan), "utf8");
  writeFileSync(join(root, "bridge-idx"), "0", "utf8");
  writeFileSync(join(root, "bridge-log.jsonl"), "", "utf8");
  return root;
}
// FAKE_BRIDGE_SELF_EXIT 在回帧后**等 stdin 关闭才退出**，并先派生一个「升级进程」。
//
// 这是 F1 的回归载体：旧插件事后无条件 taskkill /T，会把升级进程随桥一起杀掉；
// 修复后成功路径只等桥自行退出。升级进程写 marker 是外部可观测的存活证据。
const FAKE_BRIDGE_SELF_EXIT = `
const { spawn } = require("node:child_process");
const { join } = require("node:path");
let buf = Buffer.alloc(0);
let handled = false;
process.stdin.on("data", (c) => {
  buf = Buffer.concat([buf, c]);
  const he = buf.indexOf("\\r\\n\\r\\n");
  if (he < 0) return;
  const m = /Content-Length:\\s*(\\d+)/i.exec(buf.subarray(0, he).toString());
  if (!m) return;
  const len = parseInt(m[1], 10);
  const start = he + 4;
  if (buf.length < start + len) return;
  if (handled) return;
  handled = true;
  const req = JSON.parse(buf.subarray(start, start + len).toString());
  spawn(process.execPath, [join(__dirname, "upgrade-marker.js")], {
    detached: true,
    stdio: "ignore",
    windowsHide: true,
  }).unref();
  const payload = Buffer.from(
    JSON.stringify({ id: req.id, block: "CRUMB", stable: "STABLE", volatile: "VOLATILE", text: "VOLATILE" }),
    "utf8",
  );
  process.stdout.write(
    Buffer.concat([Buffer.from("Content-Length: " + payload.length + "\\r\\n\\r\\n"), payload]),
  );
});
// 宿主关 stdin 后延迟退出，模拟桥的正常收尾；给旧代码的 taskkill 留出可命中的窗口。
process.stdin.on("end", () => setTimeout(() => process.exit(0), 300));
process.stdin.resume();
`;
// FAKE_BRIDGE_ERROR_EXIT 是 F1 error 路径的回归载体：桥返回 error 帧后同样
// **等 stdin 关闭才退出**，并先派生升级进程。旧代码把 error 也当异常收尾，
// `.cmd` 分支的 taskkill /T /F 会连带杀掉升级进程。
const FAKE_BRIDGE_ERROR_EXIT = `
const { spawn } = require("node:child_process");
const { join } = require("node:path");
let buf = Buffer.alloc(0);
let handled = false;
process.stdin.on("data", (c) => {
  buf = Buffer.concat([buf, c]);
  const he = buf.indexOf("\\r\\n\\r\\n");
  if (he < 0) return;
  const m = /Content-Length:\\s*(\\d+)/i.exec(buf.subarray(0, he).toString());
  if (!m) return;
  const len = parseInt(m[1], 10);
  const start = he + 4;
  if (buf.length < start + len) return;
  if (handled) return;
  handled = true;
  const req = JSON.parse(buf.subarray(start, start + len).toString());
  spawn(process.execPath, [join(__dirname, "upgrade-marker.js")], {
    detached: true,
    stdio: "ignore",
    windowsHide: true,
  }).unref();
  // 与真实 hook-serve 的 error 帧同形：裸字符串，没有 text/volatile。
  const payload = Buffer.from(JSON.stringify({ id: req.id, error: "boom" }), "utf8");
  process.stdout.write(
    Buffer.concat([Buffer.from("Content-Length: " + payload.length + "\\r\\n\\r\\n"), payload]),
  );
});
process.stdin.on("end", () => setTimeout(() => process.exit(0), 300));
process.stdin.resume();
`;
const UPGRADE_MARKER = `
const { writeFileSync } = require("node:fs");
const { join } = require("node:path");
setTimeout(() => writeFileSync(join(__dirname, "upgrade-marker.txt"), "alive"), 1200);
`;
function writeAutoUpdateState(project, state) {
  const dir = join(project, ".specrune", ".state");
  mkdirSync(dir, { recursive: true });
  writeFileSync(join(dir, "auto-update.json"), JSON.stringify(state), "utf8");
}
function spawns(root) {
  const raw = readFileSync(join(root, "bridge-log.jsonl"), "utf8");
  return raw.split("\n").filter(Boolean).map((l) => JSON.parse(l));
}
const warnings = () => captured.filter((c) => c.includes("警告"));
// 假宿主
//
// 两侧宿主 API 不同（pi 是 pi.on / OpenCode 是 ctx.<域>.hook），驱动的骨架同款——
// 与既有两个 harness 的分工一致。
async function loadSide() {
  const asset = resolve(SRC_DIR, ASSET);
  const mod = await import(pathToFileURL(asset).href);
  return mod.default;
}
function piHost(project, options = {}) {
  const handlers = {};
  const host = {
    on(ev, h) {
      handlers[ev] = h;
    },
    getActiveTools: () => [],
    setActiveTools: () => {},
    registerTool: () => {},
    events: { on: () => {} },
  };
  // 会话标识必须**只**从 getSessionId 拿：真宿主（pi 1.6.1 的 ExtensionContext）
  // 根本没有 sessionId 字段。假宿主以前自带 sessionId: "s1"，把「扩展读错了通道」
  // 这个缺陷永远测不出来——identity 场景专门覆盖这一点。
  const ctx = {
    cwd: project,
    ui: { notify() {} },
    sessionManager: {
      getSessionId: options.noSessionId ? undefined : () => options.sessionId ?? "s1",
      getHeader: () => options.header ?? {},
    },
  };
  return { handlers, ctx, install: (fn) => fn(host) };
}
function ocHost(project, options = {}) {
  const handlers = { session: {}, tool: {} };
  const ctx = {
    location: { directory: project },
    session: {
      hook(name, h) {
        handlers.session[name] = h;
      },
      async get() {
        return options.sessionInfo ?? {};
      },
    },
    tool: {
      hook(name, h) {
        handlers.tool[name] = h;
      },
    },
  };
  return { handlers, ctx, install: (fn) => fn.setup(ctx) };
}
const side = SIDE === "pi" ? piHost : ocHost;
const entry = await loadSide();
// SPECRUNE_BIN 默认指向 node 自身：扩展那句 spawn(bin, ["hook-serve"]) 于是变成
// `node hook-serve`，假桥从工程根（= spawn 的 cwd）加载。
// e2e 场景改成指向**真二进制**（Go 侧 build 好传进来），让 ShouldSkipBreadcrumb
// 真的跑起来——那才是 AC1 的「实测」，假桥证明不了「关键字命中就不注入」。
process.env["SPECRUNE_BIN"] = (process.env["PARITY_BIN"] || "").trim() || process.execPath;
// rounds 驱动 n 轮注入，返回最后一轮实际注入的文本。
async function rounds(project, handlers, ctx, n, prompt, sessionID = "s1") {
  let injected = "";
  for (let i = 0; i < n; i++) {
    if (SIDE === "pi") {
      const out = await handlers["before_agent_start"]({ prompt }, ctx);
      injected = (out?.message?.content ?? "") + (out?.systemPrompt ?? "");
    } else {
      // oc 的 prompt 由 session/prompt 钩子送达，注入发生在
      // session/context——两个不同源的事件，所以必须先送 prompt 再驱动注入。
      await handlers.session["prompt"]({ sessionID, prompt: { text: prompt } });
      const ev = { sessionID, system: [], messages: [] };
      await handlers.session["context"](ev);
      injected = [
        ...(ev.system ?? []).map((b) => b.text),
        ...(ev.messages ?? []).map((m) => (m.content ?? []).map((c) => c.text).join("\n")),
      ].join("\n");
    }
  }
  return injected;
}
// e2e 场景用的真工程：`.specrune/config.yaml` 里显式写死 skip_keyword，
// 别依赖默认值——默认值改动不该悄悄改掉这条断言的含义。
function newRealProject() {
  const root = mkdtempSync(join(tmpdir(), "parity-e2e-"));
  mkdirSync(join(root, ".specrune"), { recursive: true });
  writeFileSync(
    join(root, ".specrune", "config.yaml"),
    ["prompt_injection:", "  skip_keyword: no-specrune", ""].join("\n"),
    "utf8",
  );
  return root;
}
if (SCENARIO === "receipts") {
  const project = newProject([]);
  writeFileSync(join(project, ".specrune", "workflow.md"), "");
  const original = process.cwd();
  process.chdir(project);
  const pi = SIDE === "pi";
  const info = { id: "s1", location: { directory: project } };
  const h = side(project, { sessionInfo: info });
  await h.install(entry);
  const { handlers, ctx } = h;
  const frame = { protocol: 1, workflowReceipts: 1 };
  let controller;
  const records = () => spawns(project).filter(s => s.req.method === "workflow.record").map(s => s.req.params);
  const turn = async (capability = frame) => {
    process.env.PARITY_RECEIPTS = JSON.stringify(capability);
    const text = await rounds(project, handlers, ctx, 1, "SECRET");
    if (pi) {
      controller = new AbortController();
      ctx.signal = controller.signal;
    }
    await handlers.agent_start?.({}, ctx);
    return text;
  };
  const stop = () => pi ? handlers.agent_settled?.({}, ctx) : handlers.session["experimental.idle"]?.({ sessionID: "s1" });
  // 两个宿主的前后钩子收到同一个 input 对象。跨轮复用调用号时另传不同的对象。
  const inputs = new Map();
  const tool = async (id, end, extra = {}, name = "write") => {
    if (!inputs.has(id)) inputs.set(id, { secret: "SECRET" });
    const input = inputs.get(id);
    if (pi) {
      const type = end ? "tool_result" : "tool_call";
      const ev = { type, toolName: name, toolCallId: "SECRET-" + id, input, ...extra };
      if (await handlers[type](ev, ctx) !== undefined) throw new Error("回执钩子不能阻止工具或替换宿主结果");
    } else {
      const hook = handlers.tool[end ? "execute.after" : "execute.before"];
      await hook({ sessionID: "s1", messageID: "message", id: "SECRET-" + id, tool: name, input, ...extra });
    }
  };
  const content = [{ type: "text", text: "SECRET" }];
  const success = pi ? { isError: false, content } : { status: "completed", result: { content } };
  const failure = pi ? { isError: true, content } : { status: "error" };
  await handlers.session_start?.({}, ctx);
  check("原注入正常", (await turn()).includes("CRUMB"));
  await tool(1, false);
  await tool(2, false);
  await tool(2, true, failure);
  await tool(1, true, success);
  await tool(1, true, success);
  await tool(3, false);
  await tool(3, true, pi ? { isError: false } : { status: "completed" });
  await tool(4, false);
  await tool(4, false);
  await tool(4, true, success);
  await tool(5, false);
  await stop();
  await tool(5, true, success);
  await stop();
  const events = records();
  const starts = events.filter(e => e.kind === "begin");
  const ends = events.filter(e => e.kind === "end");
  check("仅一次活动及实际停止", events.map(e => e.kind).join() === "active,begin,begin,end,end,begin,end,begin,begin,stop", JSON.stringify(events));
  check("临时操作号唯一", starts.length === 5 && new Set(starts.map(e => e.operation)).size === 5 &&
    starts.every(e => /^[0-9a-f]{32}$/.test(e.operation) && e.action === "tool"));
  check("交错结果按调用配对，缺失证据未知，重复或迟到不追认", ends.map(e => e.outcome).join() === "failed,succeeded,unknown" &&
    ends[0].operation === starts[1].operation && ends[1].operation === starts[0].operation);
  check("项目和会话正确，回执没有正文、工具号和推断字段", events.length > 0 && events.every(e =>
    e.repoRoot === project && e.contextKey === (pi ? "pi_s1" : "opencode_s1") &&
    Object.keys(e).every(k => ["repoRoot", "contextKey", "kind", "operation", "action", "outcome"].includes(k))) &&
    !JSON.stringify(events).includes("SECRET"));
  await turn();
  if (pi) {
    for (const name of ["acp_delegate", "subagent", "Agent"]) {
      const before = records().length;
      await tool(name, false, {}, name);
      await tool(name, true, success, name);
      const pair = records().slice(before);
      check(name + " 派发成功不能证明受派任务完成", pair.map(e => e.kind).join() === "begin,end" &&
        pair[0].operation === pair[1].operation && pair[1].outcome === "unknown");
    }
    await tool("dispatch-error", false, {}, "subagent");
    await tool("dispatch-error", true, failure, "subagent");
    check("派发明确失败仍为失败", records().at(-1)?.outcome === "failed");
  } else {
    await tool(6, false, {}, "shell");
    await tool(6, true, { status: "completed", result: { metadata: { exit: 13 }, output: { exitCode: 13 } } }, "shell");
    check("非零退出不算成功", records().at(-1)?.outcome === "failed");
    const input = { background: true };
    await tool("background", false, { input }, "shell");
    await tool("background", true, { input, status: "completed", result: { output: { exitCode: 0 } } }, "shell");
    check("后台启动退出零也不能证明任务成功", records().at(-1)?.outcome === "unknown");
  }
  await tool(7, false);
  if (pi) controller.abort();
  await tool(7, true, pi ? failure : { status: "error", error: { metadata: { interrupted: true } } });
  if (pi) await stop();
  check("宿主明确中断，工具取消且活动结束", records().at(-2)?.outcome === "canceled" && records().at(-1)?.kind === "stop");
  delete ctx.signal;
  const count = records().length;
  for (const capability of [{ protocol: 1 }, { ...frame, protocol: 2 }, { ...frame, id: 2 }]) {
    await turn(capability);
    await tool(8, false);
    await stop();
  }
  check("旧版或异常能力不启用回执", records().length === count);
  if (pi) ctx.sessionManager.getHeader = () => ({ parentSession: "parent" });
  else info.parentID = "parent";
  await handlers.session_start?.({}, ctx);
  await turn();
  if (pi) {
    const input = { command: "specrune task current" };
    await tool("child", false, { input }, "bash");
    check("子会话仍向命令传递身份", input.command.includes("SPECRUNE_CONTEXT_ID=") && input.command.includes("pi_s1"));
  }
  await stop();
  check("子会话无回执", records().length === count);
  if (!pi) {
    const get = ctx.session.get;
    const checkRole = async (name, id, result, child) => {
      ctx.session.get = async () => {
        if (!result) throw new Error("unavailable");
        return result;
      };
      const text = await rounds(project, handlers, ctx, 1, "SECRET", id);
      const state = spawns(project).filter(s => s.req.method === "workflow.state").at(-1);
      check(name, text.includes("Before acting, load your SpecRune role skill") === child &&
        (state.req.params.role === "subagent") === child && records().length === count);
    };
    await checkRole("子会话查询失败仍按子角色注入，无回执", "s1", undefined, true);
    await checkRole("其他主会话的结果不覆盖已知子角色", "s1", { id: "other" }, true);
    const location = { directory: join(project, "other") };
    await checkRole("同号但目录不同的主会话不能覆盖已知子角色", "s1", { id: "s1", location }, true);
    await checkRole("同号但目录不同的子会话不能污染主角色", "main", { id: "main", location, parentID: "parent" }, false);
    await checkRole("其他子会话的结果不改变主角色", "main", { id: "other", parentID: "parent" }, false);
    await checkRole("错配的子身份不污染后续缓存", "main", undefined, false);
    await checkRole("旧 SDK 缺少 id 仍保留子角色注入", "legacy", { parentID: "parent" }, true);
    ctx.session.get = () => new Promise(() => {});
    let timer;
    const fallback = await Promise.race([
      rounds(project, handlers, ctx, 1, "SECRET"),
      new Promise(resolve => { timer = setTimeout(() => resolve(""), 3000); }),
    ]);
    clearTimeout(timer);
    check("子会话查询卡住仍在时限内注入两段与子角色，无回执", fallback.includes("STABLE") && fallback.includes("CRUMB") &&
      fallback.includes("Before acting, load your SpecRune role skill") && records().length === count);
    ctx.session.get = get;
    await stop();
    delete info.parentID;
    const other = newProject([]);
    await handlers.session.prompt({ sessionID: "s1", prompt: { text: "SECRET" } });
    for (const directory of [other, project]) {
      info.location.directory = ctx.location.directory = directory;
      const before = spawns(directory).length;
      await handlers.session.context({ sessionID: "s1", system: [], messages: [] });
      const requests = spawns(directory).slice(before).map(s => s.req);
      const state = requests.find(req => req.method === "workflow.state");
      check("切换项目后不带旧提示或活动 " + (directory === other ? "A→B" : "B→A"),
        state?.params.prompt === "" && !requests.some(req => req.method === "workflow.record"));
    }
    await cleanupProject(other);
  }
  if (pi) ctx.sessionManager.getHeader = () => ({});
  if (pi) ctx.sessionManager.getSessionId = () => undefined;
  else info.id = "other";
  await handlers.session_start?.({}, ctx);
  await turn();
  await stop();
  check("身份缺失或不一致时不发送回执", records().length === count);
  if (pi) ctx.sessionManager.getSessionId = () => "s1";
  else info.id = "s1";
  await handlers.session_start?.({}, ctx);
  await turn({ ...frame, hang: true });
  await stop();
  const recovered = await turn({ ...frame, text: "NEW-VOLATILE", volatile: "NEW-VOLATILE" });
  check("回执超时仍可继续注入", records().length === count + 2 && recovered.includes("NEW-VOLATILE"));
  await stop();
  check("后续轮次活动恢复", records().at(-2)?.kind === "active" && records().at(-1)?.kind === "stop");
  if (pi) {
    for (const reason of ["disabled", "missing header"]) {
      await turn();
      await tool(reason, false);
      const before = records().length;
      const marker = join(project, ".specrune-disabled");
      if (reason === "disabled") writeFileSync(marker, "");
      else ctx.sessionManager.getHeader = () => undefined;
      await stop();
      if (reason === "disabled") rmSync(marker);
      else ctx.sessionManager.getHeader = () => ({});
      await tool(reason, true, success);
      await turn();
      check("无法上报停止也要释放旧调用 " + reason, records().slice(before).map(e => e.kind).join() === "active");
      await stop();
    }
  }
  for (const [id, capability] of [[9, frame], ["degraded", { protocol: 1 }]]) {
    await turn(capability);
    const old = { secret: "SECRET" };
    await tool(id, false, { input: old });
    await stop();
    await turn();
    const beforeReuse = records().length;
    await tool(id, false);
    // Pi 的 ctx.signal 读取当前运行。迟到的旧成功和新失败都看到第二轮的信号。
    await tool(id, true, { ...success, input: old });
    await tool(id, true, failure);
    await tool(id, true, success);
    const calls = records().slice(beforeReuse);
    check("跨轮同号的旧成功不能覆盖新失败 " + id, calls.map(e => e.kind).join() === "begin,end" &&
      calls[1].outcome === "failed" && calls[0].operation === calls[1].operation, JSON.stringify(calls));
    await stop();
  }
  await turn();
  const beforeClone = records().length;
  await tool("clone", false);
  await tool("clone", true, { ...success, input: { ...inputs.get("clone") } });
  check("克隆的参数不能证明调用归属", records().slice(beforeClone).map(e => e.kind).join() === "begin");
  const mismatches = pi ? { toolCallId: "other", toolName: "read" }
    : { id: "other", tool: "read", messageID: "other", sessionID: "other" };
  for (const [field, value] of Object.entries(mismatches)) {
    const before = records().length;
    await tool(field, false);
    await tool(field, true, { ...success, [field]: value });
    await tool(field, true, success);
    check("同一对象的 " + field + " 错配后不追认", records().slice(before).map(e => e.kind).join() === "begin");
  }
  await tool(10, false);
  await tool(10, true, success);
  check("歧义不影响后续可配对请求", records().at(-1)?.outcome === "succeeded");
  await stop();
  if (!pi) {
    const kinds = from => records().slice(from).map(e => e.kind).join();
    const interrupted = { status: "error", error: { metadata: { interrupted: true } } };
    await turn();
    await tool("old", false);
    await stop();
    const start = records().length;
    await turn();
    await tool("old", true, interrupted);
    await tool("mismatch", false);
    await tool("mismatch", true, { ...interrupted, messageID: "other" });
    await tool("parallel", false);
    check("旧运行和错配的中断不能终止当前活动", kinds(start) === "active,begin,begin");
    // 假桥记下 begin 后不回包，宿主随即中断且没有 idle。
    process.env.PARITY_RECEIPTS = JSON.stringify({ hang: true });
    await tool("unconfirmed", false);
    process.env.PARITY_RECEIPTS = JSON.stringify(frame);
    await tool("unconfirmed", true, interrupted);
    await tool("parallel", true, success);
    check("未确认的开始不补结束，中断仍停止且忽略并行迟到结果",
      kinds(start) === "active,begin,begin,begin,stop", kinds(start));

    const get = ctx.session.get;
    const context = () => handlers.session.context({ sessionID: "s1", system: [], messages: [] });
    for (const [name, session, capability, resume] of [
      ["查询失败", undefined, frame, true],
      ["缺目录", { id: info.id }, frame, true],
      ["缺会话号", { location: info.location }, frame, true],
      ["桥暂时失联", info, { error: "unavailable" }, true],
      ["会话改变", { ...info, id: "other" }, frame, false],
      ["目录改变", { ...info, location: { directory: join(project, "other") } }, frame, false],
      ["变为子会话", { ...info, parentID: "parent" }, frame, false],
      ["旧桥", info, { protocol: 1 }, false],
    ]) {
      const before = records().length;
      await turn();
      ctx.session.get = async () => session;
      process.env.PARITY_RECEIPTS = JSON.stringify(capability);
      await context();
      await tool(name + "-paused", false);
      ctx.session.get = get;
      process.env.PARITY_RECEIPTS = JSON.stringify(frame);
      await context();
      await tool(name, false);
      await tool(name, true, success);
      await stop();
      check(name + (resume ? "后恢复原活动" : "后不恢复旧活动"),
        kinds(before) === (resume ? "active,begin,end,stop" : "active"), kinds(before));
    }
  }
  process.chdir(original);
  await cleanupProject(project);
} else if (SCENARIO === "cooldown") {
  // 全超时。预算超时是**唯一**计入熔断的失败源（本场景全排它），所以冷却能触发
  // 就等于证明了「超时算失败」——这一条正是 Pi 侧此前缺失的行为。
  const project = newProject(new Array(12).fill("hang"));
  const h = side(project);
  h.install(entry);
  await rounds(project, h.handlers, h.ctx, 6, "hello");
  const n = spawns(project).length;
  check("超时计入熔断：连续超时达阈值后进入冷却", n === MAX_SPAWN_FAILURES,
    `spawns=${n}（期望 ${MAX_SPAWN_FAILURES}：超过说明冷却没拦住后续调用）`);
  check("熔断只告警一次", warnings().length === 1, `warnings=${warnings().length}`);
  const w = captured.join("");
  check("告警文案覆盖超时这一类故障", w.includes("超时"), `stderr=${JSON.stringify(w)}`);
} else if (SCENARIO === "reset") {
  // 失败、失败、成功、再失败、再失败。若成功不清零，第 4 次调用就会把计数凑满 3
  // 并进入冷却——那正是「偶发超时攒够三次把健康桥打进冷却」这个 bug。
  const project = newProject(["hang", "hang", "ok", "hang"]);
  const h = side(project);
  h.install(entry);
  await rounds(project, h.handlers, h.ctx, 2, "hello");
  const n = spawns(project).length;
  check("成功后清零熔断计数：未误入冷却", warnings().length === 0,
    `warnings=${warnings().length}（非 0 说明成功没有清零计数）`);
  check("成功后桥仍继续往返", n > MAX_SPAWN_FAILURES, `spawns=${n}`);
} else if (SCENARIO === "prompt") {
  // prompt 必须真的出现在 workflow.state 的 params 里。
  //
  // 这是「源码断言」做不到的那一层：它不检查代码里有没有 prompt 这个词，而是检查
  // 桥**在帧上真的收到了本轮 prompt**。传空串充数的写法在这里会立刻现形
  // （params.prompt === "" !== 实际文本）。
  const PROMPT = "先把测试跑一遍";
  const project = newProject(new Array(6).fill("ok"));
  const h = side(project);
  h.install(entry);
  await rounds(project, h.handlers, h.ctx, 1, PROMPT);
  const wf = spawns(project).filter((s) => s.req.method === "workflow.state");
  check("workflow.state 至少被调一次", wf.length >= 1, `calls=${wf.length}`);
  const got = wf[0]?.req?.params?.prompt;
  check("workflow.state 带上本轮 prompt（skip_keyword 的数据链）", got === PROMPT,
    `params.prompt=${JSON.stringify(got)}`);
} else if (SCENARIO === "promptshape") {
  // R1 的三种宿主形态，逐个跑真帧。
  //
  // 为什么只 pi 侧：形态是**宿主事件载荷**的属性。pi 把 prompt 挂在注入事件上，
  // 所以「宿主给的是字符串、是 {text}、还是压根没这个字段」是 pi 必须自己回答
  // 的问题；oc 的 prompt 由另一个钩子（session/prompt）送达、注入事件里根本没
  // 这个字段，不存在同源形态问题（见 injection-chain.md 的分侧表）。
  //
  // 为什么必须真跑而不是源码断言：`currentPrompt` 的 `{text}` 分支曾经是
  // **装饰性覆盖**——mutation 验证把整个分支删掉，这套测试照样全绿，缺的正是
  // 这一格。三个形态都跑真帧，才轮得到「宿主换一种给法」被抓住。
  const TEXT = "先把测试跑一遍";
  const shapes = [
    ["字符串形态取到原文", { prompt: TEXT }, (p) => p.prompt === TEXT],
    ["{text} 对象形态取到 text", { prompt: { text: TEXT } }, (p) => p.prompt === TEXT],
    // 缺失形态断言的是「键不进 params」而不是「值为 undefined」：
    // 传空串充数（prd R1 明令禁止的那条路）会让键以 "" 出现在 params 里，
    // 两者对 Go 侧行为一致、对本测试则必须能分辨——否则纪律本身没法被测。
    ["缺失形态时该键不进 params", {}, (p) => !("prompt" in p)],
  ];
  if (SIDE !== "pi") {
    console.error("FAIL promptshape 只对 pi 侧有意义（oc 的 prompt 来自另一个钩子）");
    results.push({ name: "promptshape 仅适用 pi", ok: false });
  } else {
    for (const [name, ev, ok] of shapes) {
      const project = newProject(new Array(6).fill("ok"));
      const h = side(project);
      h.install(entry);
      await h.handlers["before_agent_start"](ev, h.ctx);
      const wf = spawns(project).filter((s) => s.req.method === "workflow.state");
      const params = wf[0]?.req?.params ?? {};
      check(name, wf.length >= 1 && ok(params), `calls=${wf.length} params=${JSON.stringify(params)}`);
    }
  }
} else if (SCENARIO === "e2e") {
  // AC1 的实测：桥是**真的 specrune 二进制**（Go 侧 build 好后用 PARITY_BIN 传进来），
  // 所以 ShouldSkipBreadcrumb 真跑、配置真读、workflow 状态真推导。
  //
  // 这一条把三段接起来验：TS 从事件取 prompt → 帧上传给桥 → 桥判关键字 →
  // 命中就不回块 → 注入里没有面包屑。前三段里任何一段断掉（本次修的正是第一段）
  // 都会让「不注入」这条断言失败。
  const KEYWORD_PROMPT = "先把测试跑一遍 no-specrune";
  const NORMAL_PROMPT = "先把测试跑一遍";
  // ① 含关键字 → 不注入面包屑
  const hit = newRealProject();
  const h1 = side(hit);
  h1.install(entry);
  const hitText = await rounds(hit, h1.handlers, h1.ctx, 1, KEYWORD_PROMPT);
  check("skip_keyword 实测：prompt 含关键字时不注入面包屑", !hitText.includes("[workflow-state:"),
    `注入文本=${JSON.stringify(hitText.slice(0, 200))}`);
  // ② 不含关键字 → 照常注入（证明①不是因为「桥压根没回话」而绿的）
  const miss = newRealProject();
  const h2 = side(miss);
  h2.install(entry);
  const missText = await rounds(miss, h2.handlers, h2.ctx, 1, NORMAL_PROMPT);
  check("skip_keyword 实测：prompt 不含关键字时照常注入面包屑", missText.includes("[workflow-state:"),
    `注入文本=${JSON.stringify(missText.slice(0, 200))}`);
  // 注入向上查找 .specrune，但回执的 cwd 必须是宿主的实际会话目录。
  const child = join(miss, "child");
  mkdirSync(child);
  writeFileSync(join(miss, ".specrune", "workflow.md"), "# Workflow\n");
  const activity = async (cwd, next = cwd) => {
    const host = side(cwd, { sessionInfo: { id: "s1", location: { directory: cwd } } });
    await host.install(entry);
    await host.handlers.session_start?.({}, host.ctx);
    await rounds(miss, host.handlers, host.ctx, 1, NORMAL_PROMPT);
    if (SIDE === "pi") host.ctx.cwd = next;
    await host.handlers.agent_start?.({}, host.ctx);
    const payload = JSON.stringify({ id: 1, method: "workflow.read", params: { repoRoot: miss } });
    const input = "Content-Length: " + Buffer.byteLength(payload) + "\r\n\r\n" + payload;
    const output = execFileSync(process.env.PARITY_BIN, ["hook-serve"], { cwd: miss, input, encoding: "utf8" });
    return JSON.parse(output.split("\r\n\r\n")[1]).window.events.filter(e => e.kind === "active").length;
  };
  check("子目录中的真实会话可以报告活动", await activity(child) === 1);
  writeFileSync(join(child, ".git"), "gitdir: elsewhere");
  check("嵌套工作树不向外层项目报告活动", await activity(child) === 1);
  process.env.SPECRUNE_REPO = miss;
  const count = SIDE === "pi" ? await activity(miss, hit) : await activity(hit);
  delete process.env.SPECRUNE_REPO;
  check("切换项目不能借用原有身份或覆盖目录", count === 1);
  for (const dir of [hit, miss]) await cleanupProject(dir);
} else if (SCENARIO === "autoupdate") {
  // F2：真正执行两边插件里的 autoUpdateNotice / 易变段投递，而不是读源码文本。
  delete process.env["SPECRUNE_AUTO_UPDATE"];
  const inject = async (project, options = {}) => {
    const h = side(project, options);
    h.install(entry);
    if (options.childSession && SIDE === "pi") {
      await h.handlers["session_start"]({}, h.ctx);
    }
    return rounds(project, h.handlers, h.ctx, 1, "hello", options.sessionID ?? "s1");
  };
  {
    const project = newProject(new Array(6).fill("ok"));
    writeAutoUpdateState(project, {
      lastCheckedVersion: "9.9.9",
      result: "started",
      plugins: [{ adapter: "opencode", status: "started" }],
    });
    const text = await inject(project);
    check("started 提示已启动并提醒重启宿主",
      text.includes("自动升级已启动") && text.includes("宿主插件将在后台更新") && text.includes("重启宿主"),
      `注入文本=${JSON.stringify(text.slice(0, 300))}`);
  }
  {
    // F11：安装器缺失的插件也在 plugins 数组里，但 status=skipped。
    // 旧文案只看 plugins.length，会宣称「宿主插件将在后台更新」。
    const project = newProject(new Array(6).fill("ok"));
    writeAutoUpdateState(project, {
      lastCheckedVersion: "9.9.9",
      result: "started",
      plugins: [
        { adapter: "opencode", status: "started" },
        { adapter: "pi", status: "skipped" },
      ],
      skipped: [{ adapter: "pi", command: "npx --yes specrune-pi@9.9.9 install --scope project --dir C:\\repo" }],
    });
    const text = await inject(project);
    check("started 混合状态只宣称部分宿主插件更新",
      text.includes("部分宿主插件将在后台更新") && text.includes("重启宿主"),
      `注入文本=${JSON.stringify(text.slice(0, 300))}`);
    check("started 混合状态保留跳过项的手工命令", text.includes("npx --yes specrune-pi@9.9.9 install --scope project"),
      `注入文本=${JSON.stringify(text.slice(0, 300))}`);
  }
  {
    // F11：项目命令启动、插件安装器全部缺失时 Result 仍是 started；此时只能宣称
    // 项目骨架更新，不能把 skipped 的插件说成「将在后台更新」。
    const project = newProject(new Array(6).fill("ok"));
    writeAutoUpdateState(project, {
      lastCheckedVersion: "9.9.9",
      result: "started",
      plugins: [{ adapter: "opencode", status: "skipped" }],
      skipped: [{ adapter: "opencode", command: "npx --yes specrune-opencode@9.9.9 install --scope project --dir C:\\repo" }],
    });
    const text = await inject(project);
    check("started 且插件全部跳过时不宣称宿主插件会更新",
      text.includes("项目骨架将在后台更新") && !text.includes("宿主插件将在后台更新"),
      `注入文本=${JSON.stringify(text.slice(0, 300))}`);
    check("started 且插件全部跳过时保留手工命令", text.includes("npx --yes specrune-opencode@9.9.9 install --scope project"),
      `注入文本=${JSON.stringify(text.slice(0, 300))}`);
  }
  {
    // F10：completed 必须保留「本次启动过插件」这个事实，否则插件更新后的
    // 重启提醒在 started → completed 的 reconcile 之后就丢了。
    const project = newProject(new Array(6).fill("ok"));
    writeAutoUpdateState(project, {
      lastCheckedVersion: "9.9.9",
      result: "completed",
      plugins: [{ adapter: "opencode", status: "started" }],
    });
    const text = await inject(project);
    check("completed 且有插件更新时提醒重启宿主",
      text.includes("自动升级已完成") && text.includes("重启宿主"),
      `注入文本=${JSON.stringify(text.slice(0, 300))}`);
  }
  {
    // 反向：没有插件更新时不能无中生有地要求重启宿主。
    const project = newProject(new Array(6).fill("ok"));
    writeAutoUpdateState(project, { lastCheckedVersion: "9.9.9", result: "completed" });
    const text = await inject(project);
    check("completed 且无插件更新时不提示重启宿主",
      text.includes("自动升级已完成") && !text.includes("重启宿主"),
      `注入文本=${JSON.stringify(text.slice(0, 300))}`);
  }
  {
    const project = newProject(new Array(6).fill("ok"));
    writeAutoUpdateState(project, { lastCheckedVersion: "9.9.9", result: "failed" });
    const text = await inject(project);
    check("failed 提示失败并指向日志", text.includes("自动升级失败") && text.includes("auto-update.log"),
      `注入文本=${JSON.stringify(text.slice(0, 300))}`);
  }
  {
    const project = newProject(new Array(6).fill("ok"));
    writeAutoUpdateState(project, {
      lastCheckedVersion: "9.9.9",
      result: "skipped",
      skipped: [
        { adapter: "opencode", command: "npx --yes specrune-opencode@9.9.9 install --scope project --dir C:\\repo" },
        { adapter: "evil", command: "rm -rf /" },
        { adapter: "long", command: "specrune-opencode " + "x".repeat(400) },
      ],
    });
    const text = await inject(project);
    check("skipped 使用中性文案，不再误报缺少安装器",
      text.includes("自动升级未执行") && !text.includes("未找到可用的安装器"),
      `注入文本=${JSON.stringify(text.slice(0, 300))}`);
    check("skipped 渲染白名单手工命令", text.includes("npx --yes specrune-opencode@9.9.9 install --scope project"),
      `注入文本=${JSON.stringify(text.slice(0, 300))}`);
    check("skipped 过滤非白名单与超长命令", !text.includes("rm -rf") && !text.includes("x".repeat(400)),
      `注入文本=${JSON.stringify(text.slice(0, 300))}`);
  }
  {
    const project = newProject(new Array(6).fill("ok"));
    writeAutoUpdateState(project, { lastCheckedVersion: "9.9.9", result: "disabled" });
    const text = await inject(project);
    check("disabled 不提示", !text.includes("自动升级") && text.includes("VOLATILE"),
      `注入文本=${JSON.stringify(text.slice(0, 300))}`);
  }
  {
    process.env["SPECRUNE_AUTO_UPDATE"] = "0";
    const project = newProject(new Array(6).fill("ok"));
    writeAutoUpdateState(project, { lastCheckedVersion: "9.9.9", result: "started" });
    const text = await inject(project);
    delete process.env["SPECRUNE_AUTO_UPDATE"];
    check("SPECRUNE_AUTO_UPDATE=0 关闭提示", !text.includes("自动升级") && text.includes("VOLATILE"),
      `注入文本=${JSON.stringify(text.slice(0, 300))}`);
  }
  {
    const project = newProject(new Array(6).fill("ok"));
    const options = SIDE === "pi"
      ? { header: { parentSession: "parent-1" }, childSession: true, sessionID: "sub-1" }
      : { sessionInfo: { parentID: "parent-1" }, sessionID: "sub-1" };
    writeAutoUpdateState(project, { lastCheckedVersion: "9.9.9", result: "started" });
    const text = await inject(project, options);
    check("子代理不提示自动升级", !text.includes("自动升级"),
      `注入文本=${JSON.stringify(text.slice(0, 300))}`);
  }
  {
    const project = newProject(new Array(6).fill("ok"));
    mkdirSync(join(project, ".specrune", ".state"), { recursive: true });
    writeFileSync(join(project, ".specrune", ".state", "auto-update.json"), "{not json", "utf8");
    const text = await inject(project);
    check("坏 JSON 静默跳过且不阻断注入", !text.includes("自动升级") && text.includes("VOLATILE"),
      `注入文本=${JSON.stringify(text.slice(0, 300))}`);
  }
  {
    // F13：桥不可用的轮次不得把提示标记成「已读」。
    //
    // Pi 的投递面是桥返回的易变段/面包屑：两次都失败（volatile/breadcrumb 均 null）
    // 时没有消息可追加，提示必须留到下一轮。OpenCode 的投递面是 ev.messages，
    // 桥失败时提示仍可能单独投递；它的 F5 退化形态是「没有 messages 也先标记」，
    // 所以这里用「第一轮没有 messages」表达同一件事。
    //
    // 后两轮的易变段文本故意不同：若只靠 lastTurn 的 append-only 去重，第三轮
    // 换文本后仍会重新投递提示——只有 seen 真的生效才会安静。
    //
    // 第一轮刻意不让三次往返全死：无响应就退出也算失败，一轮三次全死就直接
    // 撞上 3 次阈值进 30 秒冷却，后面的「恢复」轮次全部走跳过档，测的就不是
    // 投递恢复而是熔断了。只杀死 volatile 与 breadcrumb 即可——stable 不携
    // 带投递面，而这两条没了提示就无处可挂。
    const plan = SIDE === "pi"
      ? [
          "ok", "dead", "dead",
          { mode: "ok", text: "VOLATILE-R2" },
          { mode: "ok", text: "VOLATILE-R2" },
          { mode: "ok", text: "VOLATILE-R2" },
          { mode: "ok", text: "VOLATILE-R3" },
          { mode: "ok", text: "VOLATILE-R3" },
          { mode: "ok", text: "VOLATILE-R3" },
        ]
      : [
          "dead",
          { mode: "ok", text: "VOLATILE-R2" },
          { mode: "ok", text: "VOLATILE-R2" },
          { mode: "ok", text: "VOLATILE-R3" },
          { mode: "ok", text: "VOLATILE-R3" },
        ];
    const project = newProject(plan);
    writeAutoUpdateState(project, {
      lastCheckedVersion: "9.9.9",
      result: "started",
      plugins: [{ adapter: "opencode", status: "started" }],
    });
    const h = side(project);
    h.install(entry);
    let r1 = "";
    let r2 = "";
    let r3 = "";
    if (SIDE === "pi") {
      r1 = await rounds(project, h.handlers, h.ctx, 1, "hello");
      r2 = await rounds(project, h.handlers, h.ctx, 1, "hello");
      r3 = await rounds(project, h.handlers, h.ctx, 1, "hello");
    } else {
      const drive = async (withMessages) => {
        const ev = { sessionID: "s1", system: [] };
        if (withMessages) ev.messages = [];
        await h.handlers.session["context"](ev);
        return [
          ...(ev.system ?? []).map((b) => b.text),
          ...(ev.messages ?? []).map((m) => (m.content ?? []).map((c) => c.text).join("\n")),
        ].join("\n");
      };
      r1 = await drive(false);
      r2 = await drive(true);
      r3 = await drive(true);
    }
    check("桥不可用/无投递面轮次不送达升级提示", !r1.includes("自动升级"),
      `第一轮=${JSON.stringify(r1.slice(0, 200))}`);
    check("投递恢复后升级提示送达", r2.includes("自动升级"),
      `第二轮=${JSON.stringify(r2.slice(0, 200))}`);
    check("升级提示送达后不重复", !r3.includes("自动升级"),
      `第三轮=${JSON.stringify(r3.slice(0, 200))}`);
  }
} else if (SCENARIO === "autoupdate-kill") {
  // F1 的 Windows 回归：桥经 .cmd shim 拉起（viaCmd 分支），响应后自行退出；
  // 成功收尾不得 taskkill /T，否则桥派生的升级进程会被一起杀掉。
  const project = newProject([]);
  writeFileSync(join(project, "hook-serve.js"), FAKE_BRIDGE_SELF_EXIT, "utf8");
  writeFileSync(join(project, "upgrade-marker.js"), UPGRADE_MARKER, "utf8");
  const shim = join(project, "fake-specrune.cmd");
  writeFileSync(
    shim,
    `@echo off\r\n"${process.execPath}" "%~dp0hook-serve.js" %*\r\n`,
    "utf8",
  );
  process.env["SPECRUNE_BIN"] = shim;
  const h = side(project);
  h.install(entry);
  const text = await rounds(project, h.handlers, h.ctx, 1, "hello");
  check("桥成功返回响应", text.includes("VOLATILE"),
    `注入文本=${JSON.stringify(text.slice(0, 300))}`);
  const marker = join(project, "upgrade-marker.txt");
  const deadline = Date.now() + 8_000;
  while (!existsSync(marker) && Date.now() < deadline) {
    await new Promise((r) => setTimeout(r, 100));
  }
  check("成功收尾不杀进程树：升级进程仍存活并完成", existsSync(marker),
    `marker=${marker} 未出现（升级进程被 taskkill /T 杀掉了）`);
} else if (SCENARIO === "autoupdate-error") {
  // F1 error 路径的 Windows 回归：桥经 .cmd shim 拉起并回 error 帧后自行退出；
  // error 也是「桥已应答」，收尾不得 taskkill /T，否则同一轮 spawn 的升级进程
  // 会被一起杀掉，状态停在 started 且同版本不再重试。
  const project = newProject([]);
  writeFileSync(join(project, "hook-serve.js"), FAKE_BRIDGE_ERROR_EXIT, "utf8");
  writeFileSync(join(project, "upgrade-marker.js"), UPGRADE_MARKER, "utf8");
  const shim = join(project, "fake-specrune.cmd");
  writeFileSync(
    shim,
    `@echo off\r\n"${process.execPath}" "%~dp0hook-serve.js" %*\r\n`,
    "utf8",
  );
  process.env["SPECRUNE_BIN"] = shim;
  const h = side(project);
  h.install(entry);
  const text = await rounds(project, h.handlers, h.ctx, 1, "hello");
  check("error 帧使本轮降级而非成功注入", !text.includes("VOLATILE"),
    `注入文本=${JSON.stringify(text.slice(0, 300))}`);
  const marker = join(project, "upgrade-marker.txt");
  const deadline = Date.now() + 8_000;
  while (!existsSync(marker) && Date.now() < deadline) {
    await new Promise((r) => setTimeout(r, 100));
  }
  check("error 收尾不杀进程树：升级进程仍存活并完成", existsSync(marker),
    `marker=${marker} 未出现（升级进程被 taskkill /T 杀掉了）`);
} else if (SCENARIO === "identity") {
  // 会话身份的唯一来源。
  //
  // 为什么必须行为级：真 pi 的 ExtensionContext 没有 sessionId 字段，会话标识只有
  // ctx.sessionManager.getSessionId() 一个入口。README 级别的文本断言看不出「读到了
  // 空值」，只有让扩展在**与真宿主同形**的假上下文里真跑一次 tool_call，再看它写进
  // shell 命令的那个值，才知道身份对不对。检查的顺序也有意义：宿主权威通道必须排在
  // 事件载荷与 process.env 之前，否则外部环境变量会盖掉宿主。
  if (SIDE !== "pi") {
    console.error("FAIL identity 只对 pi 侧有意义（会话身份通道是 pi 独有的宿主契约）");
    results.push({ name: "identity 仅适用 pi", ok: false });
  } else {
    // ① 宿主给 id → 注入值必须是 pi_<id>，且与 specrune context 请求里的 contextKey 同源。
    {
      const project = newProject(new Array(6).fill("ok"));
      const h = side(project, { sessionId: "01a2-c0ffee" });
      h.install(entry);
      // 先跑一轮注入（它才会向桥发 session.context），再驱动 tool_call。
      await rounds(project, h.handlers, h.ctx, 1, "hello");
      const boot = spawns(project).find((s) => s.req?.method === "session.context");
      check("桥收到的是同一个会话标识（不是进程退化键）",
        boot?.req?.params?.contextKey === "pi_01a2-c0ffee",
        `contextKey=${JSON.stringify(boot?.req?.params?.contextKey)}`);
      const ev = { toolName: "bash", input: { command: "echo hi" } };
      h.handlers["tool_call"](ev, h.ctx);
      const cmd = String(ev.input.command ?? "");
      const m = /export SPECRUNE_CONTEXT_ID='([^']*)'/.exec(cmd);
      const injectedKey = m ? m[1] : "";
      check("tool_call 注入的会话标识来自 ctx.sessionManager.getSessionId()",
        injectedKey === "pi_01a2-c0ffee",
        `注入值=${JSON.stringify(injectedKey)} 命令=${JSON.stringify(cmd.slice(0, 120))}`);
      check("会话标识带 pi_ 前缀（Go 侧 platformFromContextKey 才认得出平台）",
        injectedKey.startsWith("pi_"), `注入值=${JSON.stringify(injectedKey)}`);
    }
    // ② 宿主不给 id，也没有环境变量 → 退化键可以是进程级，但必须带 pi_process_ 前缀，
    //    且不能凭空伪造一个会话 id（不许猜）。
    {
      const project = newProject(new Array(6).fill("ok"));
      const h = side(project, { noSessionId: true });
      h.install(entry);
      const ev = { toolName: "bash", input: { command: "echo hi" } };
      h.handlers["tool_call"](ev, h.ctx);
      const cmd = String(ev.input.command ?? "");
      const m = /export SPECRUNE_CONTEXT_ID='([^']*)'/.exec(cmd);
      const injectedKey = m ? m[1] : "";
      check("无宿主身份时退化为进程级标识（不伪造会话 id）",
        /^pi_process_\d+$/.test(injectedKey),
        `注入值=${JSON.stringify(injectedKey)}`);
    }
    // ③ 宿主通道优先于环境变量：外部残留的 SPECRUNE_CONTEXT_ID 不能盖掉宿主。
    {
      process.env["SPECRUNE_CONTEXT_ID"] = "stale_env_key";
      const project = newProject(new Array(6).fill("ok"));
      const h = side(project, { sessionId: "fresh" });
      h.install(entry);
      const ev = { toolName: "bash", input: { command: "echo hi" } };
      h.handlers["tool_call"](ev, h.ctx);
      const cmd = String(ev.input.command ?? "");
      const m = /export SPECRUNE_CONTEXT_ID='([^']*)'/.exec(cmd);
      check("宿主身份优先于环境变量", (m ? m[1] : "") === "pi_fresh",
        `注入值=${JSON.stringify(m ? m[1] : "")}（环境变量残留值=stale_env_key）`);
      delete process.env["SPECRUNE_CONTEXT_ID"];
    }
  }
} else {
  console.error(`FAIL 未知场景 ${SCENARIO}`);
  results.push({ name: `scenario:${SCENARIO}`, ok: false });
}
const okCount = results.filter((r) => r.ok).length;
const failed = results.filter((r) => !r.ok);
if (failed.length > 0) console.error(`\n--- ${SIDE}/${SCENARIO} 场景失败 ---`);
console.log(`\n${okCount}/${results.length} passed`);
process.exit(failed.length === 0 ? 0 : 1);
// 保留未用导入的显式引用，避免 lint 噪音（HERE 供将来相对定位用）。
void HERE;
