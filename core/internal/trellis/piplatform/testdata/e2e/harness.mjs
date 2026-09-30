// specrune_subagent 的端到端回归 harness（回归资产，勿删、勿放宽）。
//
// 它在 Node 里直接加载扩展源 TS 资产（core/internal/trellis/piplatform/extension.ts
// 即权威源，见本包 embed.go 的说明），配一套假 pi 宿主 / 假事件总线 / 假 GG 服务 /
// 假 NB 事件 RPC / 假 specrune CLI，把派发链路上真正会坏的地方真跑一遍。
// 由 extension_e2e_test.go 驱动；跑法、跳过条件、失败诊断都在那个文件里。
//
// 它抓过的回归——这些就是它存在的理由：
//   - 超时丢部分产出：pollOnce 改造前只回传**终态**记录，跑到一半被超时打断时
//     模型的半截产出整个消失。症状是「子代理白跑一轮」，静默，且只在超时这条
//     路径上出现，任何按「跑完的用例」写的测试都看不见它。
//   - steered 假守卫：GG 终态集合漏 steered 时，事件路径照常收敛、纯轮询路径
//     悬挂到超时——只在「事件丢失」这个分支炸，日常怎么测都测不出来。
// 同理，「运行中记录不可当终态」这条不变量也是它钉的：漏了就等于半个 run 被
// 判成功，模型拿到一句空结论还以为子代理跑完了。
//
// 断言只增不减。任何「让它好跑」的改法（删用例、放宽条件、拿延长超时掩盖时序
// 问题、让降级用例捡到上一例的假服务）都会让这个文件失去价值。

import { existsSync, readFileSync } from "node:fs";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath, pathToFileURL } from "node:url";

const HERE = dirname(fileURLToPath(import.meta.url));

// ── 前提：三个环境变量，缺一即退出（退出码 2，与断言失败区分开） ─────────
//
// 缺任何一件都直接退出，绝不「尽量跑跑」。理由具体：SPECRUNE_BIN 缺失时扩展会
// 退回 PATH 上的真实 specrune，context compile 于是真去编译当前仓库，断言里的
// snapshotId 变成随机值——失败信息指向一个与本 harness 无关的现象，排查成本
// 高于直接报错。前提缺失与「断言失败」是两件事，不该用后者的形式报告前者。
const BIN = (process.env["SPECRUNE_BIN"] || "").trim();
const PROJECT = (process.env["SPECRUNE_E2E_PROJ"] || "").trim();
const CLI_LOG = (process.env["SPECRUNE_E2E_CLI_LOG"] || "").trim();

function die(msg) {
  console.error(`harness 前提不满足: ${msg}`);
  process.exit(2);
}

for (const [name, value] of [
  ["SPECRUNE_BIN", BIN],
  ["SPECRUNE_E2E_PROJ", PROJECT],
  ["SPECRUNE_E2E_CLI_LOG", CLI_LOG],
]) {
  if (!value) die(`缺少环境变量 ${name}（见 extension_e2e_test.go 的前提契约）`);
}
if (!existsSync(BIN)) die(`SPECRUNE_BIN 指向的文件不存在: ${BIN}`);
if (!existsSync(join(PROJECT, ".trellis"))) die(`假工程缺 .trellis/ 标记: ${PROJECT}`);

// 扩展源与本文件同仓库定位：testdata/e2e/ → ../../extension.ts。
// 写相对路径而不是绝对路径：仓库可以整体移动、可以克隆到别的盘符，一次性脚本
// 里的绝对路径只在本机那一次成立。Go 侧会核对这里解析出的文件与 embed 源是同一个。
const EXT = resolve(HERE, "..", "..", "extension.ts");
if (!existsSync(EXT)) die(`扩展源不存在: ${EXT}`);
console.log(`# ext ${EXT}`);

const { default: specruneExtension } = await import(pathToFileURL(EXT).href);

// GG 发布共享服务的全局符号（扩展侧 GG_SERVICE_KEY 的同名副本）。这里必须与扩展
// 保持一致：符号名漂了，本文件的所有 GG 用例会退化成降级用例却仍然「通过」。
const GG_SERVICE = Symbol.for("@gotgenes/pi-subagents:service");

// ── 事件总线（带监听计数，供泄漏断言用） ──
function makeBus() {
  const subs = new Map(); // channel -> Map(handler -> off)
  return {
    listenerCount() {
      let n = 0;
      for (const m of subs.values()) n += m.size;
      return n;
    },
    on(channel, handler) {
      if (!subs.has(channel)) subs.set(channel, new Map());
      const m = subs.get(channel);
      m.set(handler, () => m.delete(handler));
      return m.get(handler);
    },
    emit(channel, payload) {
      const m = subs.get(channel);
      if (!m) return;
      for (const [h] of [...m]) h(payload);
    },
  };
}

// ── 假宿主 ──
let prevHost = null;
// 逐例隔离：GG 服务符号挂在 globalThis、NB 探测缓存（nbAvailable）是模块级变量，
// 两者都是**进程级**状态，而全部用例共用同一个模块实例。不清就会串味：降级用例
// 捡到前一例的假 GG 服务后照样走成功路径，于是「降级文案」这条断言是假通过。
// 两个清理动作缺一不可：
//   1. 抹掉 globalThis 上的 GG 服务符号；
//   2. 对上一个宿主发 session_shutdown —— NB 探测缓存只在扩展的 session_shutdown
//      里复原，没有第二个复位入口（漏了它，后一例会直接选中 NB 运输层）。
function resetProcessState() {
  globalThis[GG_SERVICE] = undefined;
  const shutdown = prevHost?.sessionHandlers?.["session_shutdown"];
  if (typeof shutdown === "function") shutdown();
  if (globalThis[GG_SERVICE] !== undefined) {
    throw new Error("逐例隔离失败：GG 服务符号在清理后仍存在，后续用例会捡到前一例的假服务");
  }
  prevHost = null;
}

function makeHost({ tools = [], ggService } = {}) {
  resetProcessState();
  const bus = makeBus();
  const host = {
    bus,
    tool: null,
    sessionHandlers: {},
    activeTools: [...tools],
    childHeader: undefined, // undefined=主会话
    events: bus,
    registerTool(t) { host.tool = t; },
    on(ev, h) { host.sessionHandlers[ev] = h; },
    getActiveTools() { return [...host.activeTools]; },
    setActiveTools(names) { host.activeTools = names; },
  };
  const ctx = {
    cwd: PROJECT,
    sessionId: "s1",
    ui: { notify() {} },
    sessionManager: { getHeader: () => ({ parentSession: host.childHeader }) },
  };
  host.ctx = ctx;
  prevHost = host;
  specruneExtension(host);
  // 注入假 GG 服务（扩展的探测是现查的，所以注入点放在扩展注册之后也无妨）。
  if (ggService) {
    globalThis[GG_SERVICE] = ggService;
  }
  return host;
}

const results = [];
function check(name, cond, extra = "") {
  results.push({ name, ok: !!cond, extra });
  if (!cond) console.error(`FAIL ${name} ${extra}`);
  else console.log(`ok   ${name}`);
}

async function dispatch(host, input) {
  return host.tool.execute("t1", { agent: "specrune-research", prompt: "do things", ...input },
    undefined, () => {}, host.ctx);
}

async function settle(ms) { await new Promise((r) => setTimeout(r, ms)); }

/** 取 argv 里 `--flag` 的值；flag 不存在返回 null。 */
function argValue(argv, flag) {
  const i = argv.indexOf(flag);
  return i >= 0 && i + 1 < argv.length ? argv[i + 1] : null;
}

// 假 NB 对端：把「收到什么 method 就回什么」这件事交给 onRequest。
// reply(body) 合成整条回信（默认 success:true，body 可覆盖 success 并补 error）——
// 默认值不能省：扩展只认显式的 success:true，缺字段的回信会被当成「接缝不可用」
// 静默降级，症状是「用例说 NB 链路失败」，而真因在假对端身上。
function fakeNb(bus, onRequest) {
  bus.on("subagents:rpc:v1:request", (env) => {
    setTimeout(() => {
      onRequest(env, (body) =>
        bus.emit(`subagents:rpc:v1:reply:${env.requestId}`,
          { version: 1, requestId: env.requestId, success: true, ...body }));
    }, 5);
  });
}

// ── 1. GG 事件路径：completed → state completed，details 形状不变 ──
{
  const seen = {};
  const host = makeHost({
    ggService: {
      spawn(type, prompt, opts) {
        seen.type = type;
        seen.prompt = prompt;
        seen.opts = opts;
        setTimeout(() => {
          host.bus.emit("subagents:started", { id: "g1", status: "running" });
          host.bus.emit("subagents:completed", { id: "g1", status: "completed", result: "GG-OK", error: undefined });
        }, 20);
        return "g1";
      },
      getRecord: () => ({ id: "g1", type: "x", status: "running" }),
      abort: () => true,
    },
  });
  const r = await dispatch(host, { timeout: 3000 });
  check("GG event completed", r.details?.state === "completed" && r.details?.kind === "specrune-subagent"
    && r.details?.subagentId === "g1" && r.details?.snapshotId === "snap-1" && r.isError !== true
    && String(r.content[0].text).includes("GG-OK"), JSON.stringify(r.details));

  // ── 1b. 编译结果真的进了子会话的 prompt（compile → dispatch 那一段没断） ──
  // 失效模式：编译照跑、快照号照样回传，但注入正文被换掉/丢掉（拼接模板改坏、
  // 上下文变量取空）。1 号用例对此完全无感——它只看 details 与终态文本。
  // foreground 也是契约的一部分：丢掉它 GG 会把派发排进并发队列，行为上表现为
  // 「派发迟迟不开始」，没有任何报错。
  check("GG 派发体：编译上下文 + 用户 prompt + 哨兵 + foreground",
    seen.type === "specrune-research" && String(seen.prompt).includes("CTX-BLOCK")
    && String(seen.prompt).includes("do things")
    && String(seen.prompt).includes("<!-- trellis-hook-injected -->")
    && seen.opts?.foreground === true, JSON.stringify({ type: seen.type, opts: seen.opts }));
}

// ── 2. steered 纯轮询收敛（事件丢失）——旧行为会悬挂到 timeout ──
{
  const svc = {
    spawn: () => "g2",
    getRecord: (id) => ({ id, type: "x", status: "steered", result: "STEERED-OUT" }),
    abort: () => true,
  };
  const host = makeHost({ ggService: svc });
  const r = await dispatch(host, { timeout: 3000 });
  check("GG steered poll-only → completed (no hang)", r.details?.state === "completed" && r.isError !== true
    && String(r.content[0].text).includes("STEERED-OUT"), JSON.stringify(r.details));
}

// ── 3. GG 超时：到点 abort，state timeout，isError，保留部分产出 ──
//
// 「保留部分产出」是本用例的核心断言，也是它抓到的那个回归：记录还在跑（running）
// 时被超时打断，模型必须拿到 result 的半截内容。全丢的话症状是「子代理白跑一轮」
// 且完全静默——超时本身就是预期行为，没人会去追问产出去了哪。
{
  let aborted = false;
  const svc = {
    spawn: () => "g3",
    getRecord: () => ({ id: "g3", type: "x", status: "running", result: "PARTIAL" }),
    abort: () => { aborted = true; return true; },
  };
  const host = makeHost({ ggService: svc });
  const t0 = Date.now();
  const r = await dispatch(host, { timeout: 300 });
  check("GG timeout → abort + state timeout + isError + 保留部分产出",
    r.details?.state === "timeout" && r.isError === true && aborted && Date.now() - t0 < 2000
    && String(r.content[0].text).includes("PARTIAL"), `aborted=${aborted}`);
}

// ── 4. GG failed 事件 status=error → failed → isError ──
{
  const host = makeHost({
    ggService: {
      spawn() {
        setTimeout(() => host.bus.emit("subagents:failed", { id: "g4", status: "error", error: "boom" }), 20);
        return "g4";
      },
      getRecord: () => undefined,
      abort: () => true,
    },
  });
  const r = await dispatch(host, { timeout: 3000 });
  check("GG failed event → failed + isError", r.details?.state === "failed" && r.isError === true
    && String(r.content[0].text).includes("boom"), JSON.stringify(r.details));
}

// ── 5. GG stopped 终态轮询 → aborted ──
{
  const svc = { spawn: () => "g5", getRecord: (id) => ({ id, type: "x", status: "stopped", error: "halted" }), abort: () => true };
  const host = makeHost({ ggService: svc });
  const r = await dispatch(host, { timeout: 3000 });
  check("GG stopped poll → aborted + isError", r.details?.state === "aborted" && r.isError === true);
}

// ── 6/7/8. 三态降级文案 ──
{
  const host = makeHost({}); // 无服务、无 NB 回信、无工具
  const r = await dispatch(host, {});
  const t = String(r.content[0].text);
  check("degrade 未安装：两条安装命令", r.isError === true
    && t.includes("pi install npm:@gotgenes/pi-subagents") && t.includes("pi install npm:pi-subagents"), t.slice(0, 80));
}
{
  // GG 服务被撤销：GG 专属工具在、服务符号不可取
  const host = makeHost({ tools: ["read", "subagent", "get_subagent_result", "steer_subagent"] });
  const r = await dispatch(host, {});
  const t = String(r.content[0].text);
  check("degrade GG 服务被撤销：归因 + 重启提示", r.isError === true
    && t.includes("unpublished") && t.includes("Restart pi"), t.slice(0, 80));
}
{
  const host = makeHost({ tools: ["read", "Agent"] });
  const r = await dispatch(host, {});
  const t = String(r.content[0].text);
  check("degrade Lite 点名", r.isError === true && t.includes("pi-subagents-lite"), t.slice(0, 80));
}

// ── 9. NB 全链路：ping → spawn RPC → async-complete(outcome ok) ──
{
  const host = makeHost({});
  const bus = host.bus;
  let spawnParams = null;
  // NB 侧：应答 ping、spawn；async-complete 事件由 fake NB 发
  fakeNb(bus, (env, reply) => {
    if (env.method === "ping") {
      reply({ data: { capabilities: {} } });
    } else if (env.method === "spawn") {
      spawnParams = env.params;
      reply({ data: { runId: "nb1" } });
      setTimeout(() => bus.emit("subagent:async-complete", { runId: "nb1", outcome: "success", result: "NB-OK" }), 30);
    }
  });
  const r = await dispatch(host, { timeout: 5000 });
  check("NB 全链路 → completed + isError 未标", r.details?.state === "completed" && r.details?.subagentId === "nb1"
    && r.isError !== true && String(r.content[0].text).includes("NB-OK"), JSON.stringify(r.details));

  // ── 9b. NB 派发体同上（1b 的 NB 版）：上下文要进 task，async:true 不能丢 ──
  // async 丢失的后果是 NB 走前台同步语义，回信被当成终态 —— 表现为「秒回一个
  // 空结果」，与「派发失败」在文本上很像，误判成本高。
  check("NB 派发体：编译上下文进 task + async:true",
    spawnParams?.agent === "specrune-research" && spawnParams?.async === true
    && String(spawnParams?.task).includes("CTX-BLOCK") && String(spawnParams?.task).includes("do things"),
    JSON.stringify(spawnParams));
}

// ── 10. NB status 轮询兜底（事件丢失） ──
{
  const host = makeHost({});
  fakeNb(host.bus, (env, reply) => {
    if (env.method === "ping") reply({ data: {} });
    else if (env.method === "spawn") reply({ data: { id: "nb2" } });
    else if (env.method === "status") {
      reply({ data: { id: env.params.id, status: "completed", output: "NB-POLL-OK" } });
    }
  });
  const r = await dispatch(host, { timeout: 5000 });
  check("NB status 轮询兜底 → completed", r.details?.state === "completed"
    && String(r.content[0].text).includes("NB-POLL-OK"), JSON.stringify(r.details));
}

// ── 11. NB spawn 失败（success:false）→ failed + isError ──
{
  const host = makeHost({});
  fakeNb(host.bus, (env, reply) => {
    if (env.method === "ping") reply({ data: {} });
    // 失败形态：只有 error，没有 data。
    else if (env.method === "spawn") reply({ success: false, error: { code: "E", message: "no such agent" } });
  });
  const r = await dispatch(host, { timeout: 5000 });
  check("NB spawn 失败 → failed 呈现", r.details?.state === "failed" && r.isError === true
    && String(r.content[0].text).includes("no such agent"), JSON.stringify(r.details));
}

// ── 12. NB stop 即发即忘（超时路径调 abort 不炸） ──
{
  const host = makeHost({});
  let stopSeen = false;
  fakeNb(host.bus, (env, reply) => {
    if (env.method === "ping") reply({ data: {} });
    else if (env.method === "spawn") reply({ data: { runId: "nb3" } }); // 永不完成
    else if (env.method === "status") reply({ data: { runId: "nb3", status: "running" } });
    else if (env.method === "stop") stopSeen = true;
  });
  const r = await dispatch(host, { timeout: 400 });
  check("NB stop 即发即忘 + timeout", r.details?.state === "timeout" && r.isError === true && stopSeen, `stopSeen=${stopSeen}`);
}

// ── 13. NB payload 判定不了终态就不判（保守化）：success:true + 无 outcome 词 → 继续等 ──
{
  const host = makeHost({});
  const bus = host.bus;
  fakeNb(bus, (env, reply) => {
    if (env.method === "ping") reply({ data: {} });
    else if (env.method === "spawn") {
      reply({ data: { runId: "nb4" } });
      // success:true + 不可判定的 payload——若被误判成功即回归
      bus.emit("subagent:async-complete", { runId: "nb4", success: true, weird: "shape" });
      setTimeout(() => bus.emit("subagent:async-complete", { runId: "nb4", outcome: "ok", result: "NB-LATE" }), 400);
    }
  });
  const r = await dispatch(host, { timeout: 5000 });
  check("NB 保守判别：不可判 payload 不误判，等下一信号", r.details?.state === "completed"
    && String(r.content[0].text).includes("NB-LATE"), JSON.stringify(r.details));
}

// ── 14. 泄漏路径：超时早于 NB spawn 回信收敛，回信到达后监听必须被退订 ──
{
  const host = makeHost({});
  const bus = host.bus;
  let releaseSpawn;
  const gate = new Promise((res) => { releaseSpawn = res; });
  fakeNb(bus, (env, reply) => {
    if (env.method === "ping") reply({ data: {} });
    else if (env.method === "spawn") {
      gate.then(() => reply({ data: { runId: "nb5" } }));
    }
  });
  const before = bus.listenerCount();
  const p = dispatch(host, { timeout: 200 }); // 超时先收敛，spawn 回信被闸住
  await p;
  const atSettle = bus.listenerCount();
  releaseSpawn();
  await settle(50);
  const afterRelease = bus.listenerCount();
  // settle 时刻 spawn 回信被闸住、dispose 尚不可得，NB 的两个生命周期监听
  // 理应仍在（编排层 finish 里的 dispose 此刻是 undefined）；不变量是回信
  // 迟到后编排层就地退订，监听数回到 before。
  check("dispose 无泄漏：超时先行收敛后回信到达须退订", afterRelease === before && atSettle > before,
    `before=${before} atSettle=${atSettle} afterRelease=${afterRelease}`);
}

// ── 15. 逐例隔离（NB 侧）：NB 用例之后再开宿主，必须重新 ping、不得复用缓存 ──
//
// 本文件最容易被「顺手改坏」的一处。扩展把 NB 探测的正结果按会话缓存，而复原
// 只挂在 session_shutdown 上：隔离逻辑若漏了 shutdown，这里不会发 ping，而是
// 直接选中 NB 运输层去 spawn，拿到的是 failed 而不是降级文案。所有降级用例都在
// NB 用例之前，唯独这条能钉住「用例顺序变了也不串味」。
{
  const host = makeHost({});
  const methods = [];
  // 什么都要拒绝的 NB 对端：ping 明确回 success:false（≈没装 NB），这样隔离正确时
  // 立刻走降级，不必干等 ping 超时，用例之间也不必付 2s。
  fakeNb(host.bus, (env, reply) => {
    methods.push(env.method);
    reply({ success: false, data: { refused: env.method } });
  });
  const r = await dispatch(host, { timeout: 3000 });
  check("隔离：NB 用例后不复用探测缓存（重 ping + 降级文案）",
    r.details?.state === "failed" && r.isError === true && methods.includes("ping")
    && String(r.content[0].text).includes("No compatible"),
    `methods=${JSON.stringify(methods)} text=${String(r.content[0].text).slice(0, 60)}`);
}

// ── 16. 递归闸门：子会话摘除工具（未被本任务改动，快速复核） ──
{
  const host = makeHost({ tools: ["read", "specrune_subagent"] });
  host.childHeader = "parent-xyz";
  host.sessionHandlers["session_start"](undefined, host.ctx);
  check("递归闸门：子会话摘除 specrune_subagent", !host.activeTools.includes("specrune_subagent"),
    JSON.stringify(host.activeTools));
}

// ── 17. GG 探测不缓存：服务中途消失后回落 NB/降级而非复用旧服务 ──
{
  let alive = true;
  const svc = {
    spawn: () => { if (!alive) throw new Error("should not be called"); return "g9"; },
    getRecord: () => ({ id: "g9", status: "completed", result: "R" }),
    abort: () => true,
  };
  const host = makeHost({ ggService: svc });
  alive = false;
  globalThis[GG_SERVICE] = undefined;
  const r = await dispatch(host, {});
  // 服务没了 → NB ping 无回信 → 降级文案（而不是「成功」）
  check("GG 探测现查：服务消失后不复用", r.isError === true && String(r.content[0].text).includes("No compatible"),
    String(r.content[0].text).slice(0, 60));
}

// ── 18. CLI 注入前提核对（SPECRUNE_BIN 真的被用上了吗） ────────────────
//
// 派发链路里 CLI 只被调一次：context compile --role <role> --json --context-key <会话键>。
// 假 CLI 把每次调用按「cwd \t argv…」记进 SPECRUNE_E2E_CLI_LOG，这里核对三件事：
//   a. 假 CLI 确实被调用过，且每次都在假工程根下（cwd 错了就是编译到了别的仓库）；
//   b. 角色由代理名映射而来（specrune-research → research）；
//   c. 会话键真的传到了 CLI —— 键名/取值一旦漂了，CLI 侧就绑不上会话，task
//      start/finish 全部降级，而扩展这边**一个错都不报**（这是本仓已发生过的事故）。
{
  let calls = [];
  try {
    calls = readFileSync(CLI_LOG, "utf8").split("\n").filter((l) => l.length > 0)
      .map((line) => line.split("\t"));
  } catch (err) {
    die(`读不到假 CLI 的调用日志 ${CLI_LOG}: ${err.message}（假 CLI 没被调用过？）`);
  }
  const wrongCwd = calls.filter((c) => resolve(c[0]) !== resolve(PROJECT));
  check("CLI 注入：假 CLI 被调用且都在假工程根下执行",
    calls.length > 0 && wrongCwd.length === 0,
    `calls=${calls.length} wrongCwd=${JSON.stringify(wrongCwd.slice(0, 2))}`);

  const compiles = calls.filter((c) => c[1] === "context" && c[2] === "compile");
  check("CLI 注入：context compile 带映射角色与本会话键",
    compiles.length > 0
    && compiles.every((c) => argValue(c, "--role") === "research" && argValue(c, "--context-key") === "s1"
      && c.includes("--json")),
    `compiles=${JSON.stringify(compiles.slice(0, 2))}`);
}

const failed = results.filter((r) => !r.ok);
console.log(`\n${results.length - failed.length}/${results.length} passed`);
process.exit(failed.length ? 1 : 0);
