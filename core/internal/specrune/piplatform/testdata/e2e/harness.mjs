// specrune_subagent 的端到端回归 harness（回归资产，勿删、勿放宽）。
//
// 它在 Node 里直接加载扩展源 TS 资产（core/internal/specrune/piplatform/extension.ts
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
//   - NB 载荷形状错位（2026-09-30 实机冒烟）：夹具按「形状假设」造的载荷与真机
//     三处不符（runId 的层级、终态词源、status DTO 结构），于是整套断言为一个
//     现实中不存在的接口全绿，而真机上把成功误报成失败。夹具与现实脱节比没有
//     覆盖更坏——它给错误形状背书。
//   - 「无证据收敛」的不变量（21 号用例）：NB 进程已 observed 但三处证据源全
//     交白卷时，删掉那一支就会退化成干等到超时——结果与合法的超时不可区分，
//     既不收敛也不谎报的中间地带一旦被清掉，失败模式对用户完全隐形。
// 同理，「运行中记录不可当终态」这条不变量也是它钉的：漏了就等于半个 run 被
// 判成功，模型拿到一句空结论还以为子代理跑完了。
//
// 断言只增不减。任何「让它好跑」的改法（删用例、放宽条件、拿延长超时掩盖时序
// 问题、让降级用例捡到上一例的假服务）都会让这个文件失去价值。

import { existsSync, readFileSync, realpathSync } from "node:fs";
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
if (!existsSync(join(PROJECT, ".specrune"))) die(`假工程缺 .specrune/ 标记: ${PROJECT}`);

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
          { version: 1, requestId: env.requestId, method: env.method, success: true, ...body }));
    }, 5);
  });
}

// ── NB 载荷夹具（2026-09-30 实机原始载荷，取证见 research/nb-real-shapes.md） ──
//
// 下面每个 builder 的键名都照真机抄，别顺手「简化」：NB 的载荷没有稳定文档，而本
// 文件的价值恰恰是「形状错了会红」。简化掉的键正是当初把三条断言一起骗过的键。
// 值（run id 用短串、时间戳用当前时刻）不参与判定，不追求仿真。
const NB_STAMP = () => new Date().toISOString();
const NB_ASYNC_DIR = (runId) => `/tmp/nb-async/${runId}`;

// ping 回信：methods 清单、capabilities（含 status 与 processTerminalProof 版本）、
// events 通道名自述、session 三元组。capabilities.status 是本扩展唯一消费的能力位
// （决定要不要做 status 轮询兜底），其余广告位本版不读——照抄是为了形状对齐，不是
// 为了让它们生效。
function nbPingData() {
  return {
    version: 1,
    methods: ["ping", "status", "manage", "spawn", "steer", "interrupt", "stop", "resume", "cost"],
    capabilities: {
      status: true,
      statusProjection: { version: 1, untargeted: "in-memory-when-ready", targeted: "executor" },
      asyncSpawn: true,
      steer: true,
      stop: true,
      resume: true,
      processTerminalProof: { version: 1, lifecycleArtifactVersion: 3 },
      cost: { version: 1 },
    },
    // NB 自述它广播/消费的通道名：ready、request、replyPrefix、asyncComplete、
    // childStatus、processTerminal。与我们订阅的 subagent:async-complete 对得上。
    events: ["ready", "request", "replyPrefix", "asyncComplete", "childStatus", "processTerminal"],
    session: { cwd: PROJECT, sessionId: "nb-session", sessionFile: "/tmp/nb-session.jsonl" },
  };
}

// spawn 回信：data 顶层只有 text 与 details，**run id 在 data.details.runId**
// （顶层没有 runId/id）。这是 2026-09-30 实机冒烟抓出的第一处形状错位。
function nbSpawnData(runId) {
  return {
    text: `Run fan-out: 1/64 used, 63 remaining. Spawned run ${runId}.`,
    details: {
      mode: "single",
      runId,
      results: [],
      asyncId: `${runId}-async`,
      asyncDir: NB_ASYNC_DIR(runId),
      launchContractDigest: "sha256:stub",
      launchResolvedExtensions: [],
      context: "fresh",
      timeoutMs: 900_000,
      deadlineAt: new Date(Date.now() + 900_000).toISOString(),
      runFanoutBudget: { used: 1, limit: 64, remaining: 63 },
      missionId: null,
      missionPath: null,
      mission: null,
    },
  };
}

// results[] 里的一条产出记录。顶层 summary 带 "agent:\n" 前缀，output 干净——
// 扩展的产出口径取 output 就是为了躲开那个前缀（见 20 号用例的判据）。
function nbResultRecord(agent, output, over = {}) {
  return {
    agent,
    sessionName: `${agent}-session`,
    context: "fresh",
    output,
    outputState: "present",
    success: true,
    sessionFile: `/tmp/nb-${agent}.jsonl`,
    model: "stub-model",
    usage: { inputTokens: 128, outputTokens: 256, totalTokens: 384 },
    acceptance: "auto",
    status: "completed",
    summary: `${agent}:\n${output}`,
    ...over,
  };
}

// status 回信 DTO：三个终态证据来源各就各位——details.results[]（产出）、
// details.lifecycleStatus.processTerminal.state（进程退出证明，状态词表
// pending|observed|unknown|not-started）、asyncSnapshot.runs[].state（run 快照）。
// 顶层没有可直接当终态词的字段，只有 text 摘要。
function nbStatusData(runId, { state = "running", processTerminal = "pending", results = [] } = {}) {
  return {
    text: `Status target: run ${runId}\nState: ${state}\nResults: ${results.length}`,
    details: {
      mode: "single",
      results,
      runFanoutBudget: { used: 1, limit: 64, remaining: 63 },
      lifecycleStatus: {
        processTerminal: {
          version: 1,
          state: processTerminal,
          runId,
          runnerProcessInstanceId: `proc-${runId}`,
        },
      },
      spawnBudget: { used: 1, limit: 64, remaining: 63 },
      activeAsyncCapacity: { used: 1, limit: 8, remaining: 7 },
    },
    fleet: { version: 1, entries: [], totalActive: state === "running" ? 1 : 0 },
    asyncSnapshot: {
      kind: "async-runs",
      version: 1,
      generatedAt: NB_STAMP(),
      caps: { limit: 8 },
      omitted: 0,
      runs: [
        {
          id: runId,
          kind: "async",
          label: "specrune-research",
          state,
          startedAt: NB_STAMP(),
          updatedAt: NB_STAMP(),
          activity: "running",
          children: [],
        },
      ],
    },
  };
}

// subagent:async-started：run id 在 id 键（不是 runId）。
function nbAsyncStarted(runId, { agent = "specrune-research", task = "" } = {}) {
  return {
    lifecycleArtifactVersion: 3,
    id: runId,
    pid: 4242,
    sessionId: "nb-child-session",
    completionOwnerId: "nb-owner-1",
    mode: "single",
    agent,
    task,
    goal: task,
    cwd: PROJECT,
    asyncDir: NB_ASYNC_DIR(runId),
  };
}

// subagent:async-complete：终态词在顶层 state（实测 "complete"），**没有 outcome
// 字段**；id 与 runId 同值都在。summary 带 agent 前缀，干净产出在 results[].output。
// 刻意不放顶层 status/outcome：放了就等于给「词源正确」这条判据开后门。
function nbAsyncComplete(runId, { agent = "specrune-research", output = "NB-OK", summary } = {}) {
  return {
    lifecycleArtifactVersion: 3,
    id: runId,
    runId,
    agent,
    mode: "single",
    success: true,
    state: "complete",
    summary: summary ?? `${agent}:\n${output}`,
    timeoutMs: 900_000,
    deadlineAt: new Date(Date.now() + 900_000).toISOString(),
    results: [nbResultRecord(agent, output)],
    outputs: [output],
    exitCode: 0,
    timestamp: NB_STAMP(),
    durationMs: 1234,
    totalTokens: 384,
    totalCost: 0.0004,
    truncated: false,
    artifactsDir: `/tmp/nb-artifacts/${runId}`,
    cwd: PROJECT,
    asyncDir: NB_ASYNC_DIR(runId),
    sessionId: "nb-child-session",
    completionOwnerId: "nb-owner-1",
    sessionFile: `/tmp/nb-${agent}.jsonl`,
    intercomTarget: "main",
    notificationDeliveredAt: NB_STAMP(),
    triggerTurn: 3,
    intercomDelivered: true,
  };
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
    && String(seen.prompt).includes("<!-- specrune-hook-injected -->")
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
  // NB 侧：应答 ping、spawn；async-started/async-complete 事件由 fake NB 发。
  // spawn 回信的 run id 藏在 data.details.runId（实机形状）——顶层不给 id，
  // 真实 NB 就是这样回的。
  fakeNb(bus, (env, reply) => {
    if (env.method === "ping") {
      reply({ data: nbPingData() });
    } else if (env.method === "spawn") {
      spawnParams = env.params;
      reply({ data: nbSpawnData("nb1") });
      setTimeout(() => bus.emit("subagent:async-started", nbAsyncStarted("nb1")), 10);
      setTimeout(() => bus.emit("subagent:async-complete", nbAsyncComplete("nb1", { output: "NB-OK" })), 30);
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
    if (env.method === "ping") reply({ data: nbPingData() });
    else if (env.method === "spawn") reply({ data: nbSpawnData("nb2") });
    else if (env.method === "status") {
      // 实机：status 的请求参数是 {runId}，回信是 status DTO。参数形状漂了就不
      // 回信——真 NB 同样会因定位不到 run 而拿不出终态证据，用例会超时变红，
      // 不会静悄悄退化成别的路径。
      const target = env.params?.runId;
      if (typeof target !== "string" || !target) return;
      reply({
        data: nbStatusData(target, {
          state: "completed",
          processTerminal: "observed",
          results: [nbResultRecord("specrune-research", "NB-POLL-OK")],
        }),
      });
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
    if (env.method === "ping") reply({ data: nbPingData() });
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
    if (env.method === "ping") reply({ data: nbPingData() });
    else if (env.method === "spawn") reply({ data: nbSpawnData("nb3") }); // 永不完成
    else if (env.method === "status") {
      const target = env.params?.runId;
      if (typeof target !== "string" || !target) return;
      // 进程退出证明停在 pending：正在跑，不是终态（无「进程已退但读不出词」语义）。
      reply({ data: nbStatusData(target, { state: "running", processTerminal: "pending" }) });
    }
    else if (env.method === "stop") stopSeen = true;
  });
  const r = await dispatch(host, { timeout: 400 });
  check("NB stop 即发即忘 + timeout", r.details?.state === "timeout" && r.isError === true && stopSeen, `stopSeen=${stopSeen}`);
}

// ── 13. NB payload 判定不了终态就不判（保守化）：success:true + 无任何终态词 → 继续等 ──
{
  const host = makeHost({});
  const bus = host.bus;
  fakeNb(bus, (env, reply) => {
    if (env.method === "ping") reply({ data: nbPingData() });
    else if (env.method === "spawn") {
      reply({ data: nbSpawnData("nb4") });
      // 实机形状、但抽掉终态词：success、results、lifecycleArtifactVersion 都在，
      // 独缺 state/outcome/status 任何一个词——若被误判成功即回归。
      bus.emit("subagent:async-complete", { ...nbAsyncComplete("nb4", { output: "NB-PRE" }), state: undefined });
      setTimeout(() => bus.emit("subagent:async-complete", nbAsyncComplete("nb4", { output: "NB-LATE" })), 400);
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
    if (env.method === "ping") reply({ data: nbPingData() });
    else if (env.method === "spawn") {
      gate.then(() => reply({ data: nbSpawnData("nb5") }));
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
  // cwd 比较必须物理化：macOS 的 t.TempDir 给 /var/...，而 sh 的 $PWD 在
  // 与实际 cwd 不符时被重置成 getcwd 物理路径（/private/var/...）；resolve()
  // 只做字符串归一，两侧一逻辑一物理就永远不等。
  const physical = (p) => { try { return realpathSync(p); } catch { return resolve(p); } };
  const wrongCwd = calls.filter((c) => physical(c[0]) !== physical(PROJECT));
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

// ── 19. NB spawn 回信封：run id 只在 data.details.runId（实机形状回归） ──
//
// 钉住 2026-09-30 实机冒烟抓出的第一处形状错位：初版只读顶层 data.runId，而真机
// 把它放在 data.details.runId，于是**跑成功的 NB run 被同步抛成** “spawn reply
// carried no run id”，成功误报成失败。判据：回信顶层一个 id 键都不给（照实机：顶层
// 只有 text 与 details），派发仍要拿到那个 id 并走完终态。
{
  const host = makeHost({});
  const bus = host.bus;
  const id = "nb-details-only";
  fakeNb(bus, (env, reply) => {
    if (env.method === "ping") reply({ data: nbPingData() });
    else if (env.method === "spawn") {
      const data = nbSpawnData(id);
      // 夹具自身的形状守卫：实机顶层没有 runId/id，有的话这条用例就名不副实了。
      if (data.runId !== undefined || data.id !== undefined) {
        throw new Error("夹具形状漂了：实机 spawn 回信的 data 顶层没有 runId/id");
      }
      reply({ data });
      setTimeout(() => bus.emit("subagent:async-complete", nbAsyncComplete(id, { output: "NB-DETAILS-OK" })), 30);
    }
  });
  const r = await dispatch(host, { timeout: 5000 });
  check("NB spawn 回信：runId 只在 data.details.runId 仍派发成功", r.details?.state === "completed"
    && r.details?.subagentId === id && r.isError !== true
    && String(r.content[0].text).includes("NB-DETAILS-OK"), JSON.stringify(r.details));
}

// ── 20. NB 终态事件：只有 state（无 outcome）+ 产出取 results[].output ──
//
// 钉住第二处错位：初版终态词源只有 outcome，实机的词在顶层 state 且**没有**
// outcome 字段，于是终态事件判不了、只能靠轮询兜底；同时顶层 summary 带
// "agent:\n" 前缀，拿它当产出会把前缀一起交给模型。判据两条同时钉：
//   ① 只有 state:"complete" 也必须收敛为 completed（退化成 timeout 即回归）；
//   ② 产出文本取 results[0].output，summary 里的哨兵不得泄进结果。
{
  const host = makeHost({});
  const bus = host.bus;
  const id = "nb-state-only";
  const output = "NB-STATE-OUTPUT";
  const summaryLeak = "SUMMARY-PREFIX-MUST-NOT-LEAK";
  fakeNb(bus, (env, reply) => {
    if (env.method === "ping") reply({ data: nbPingData() });
    else if (env.method === "spawn") {
      reply({ data: nbSpawnData(id) });
      const ev = nbAsyncComplete(id, { output, summary: `specrune-research:\n${summaryLeak}` });
      // 同样一道夹具守卫：放了 outcome 就等于给「词源正确」这条判据开后门。
      if (ev.outcome !== undefined) throw new Error("夹具形状漂了：实机 async-complete 没有 outcome 字段");
      setTimeout(() => bus.emit("subagent:async-complete", ev), 30);
    }
  });
  const r = await dispatch(host, { timeout: 5000 });
  const t = String(r.content[0].text);
  check("NB 终态：state 收敛 + 产出取 results[].output（不取带前缀 summary）",
    r.details?.state === "completed" && r.details?.subagentId === id && r.isError !== true
    && t.includes(output) && !t.includes(summaryLeak),
    `details=${JSON.stringify(r.details)} text=${t.slice(0, 120)}`);
}

// ── 21. NB 进程已退出但读不出成败词 → 收敛为 failed（不是等到超时，也不是谎报成功）──
//
// req:subagents#transport-adapter-seam 允许「无证据收敛」的唯一情形，实机 DTO 形状：终态词表里没有 run 的
// 任何词（run 快照的 state 是 unknown 这类不可解码值），details.results 空，但
// processTerminal.state 是 observed——NB 明确说子进程退出了，只是不给出可解码的
// 成败证据。三个终态证据源（run 快照词 / results[] / 进程退出证明）里前两个交白卷，
// 第三个证明「别再等了」。
//
// 错法各有一种，且都静默：把 observed 当成「还在跑」就一直轮询，编排器等到超时，
// 子代理白跑一轮（症状与 12 号用例的合法超时一模一样，从结果上分不开）；反过来
// 拿 observed 直接判 completed 则是把没证据的 run 说成成功，模型拿着一句空结论
// 以为子代理跑完了。判据因此必须同时钉住三件事：
//   ① 收敛为 failed 且 isError，措辞含「结果不可读」（without a readable outcome）——
//      证明走的是 observed 分支而不是别的失败路径；
//   ② 用时远小于本例的 timeout——证明是轮询拿到证据后主动收敛，不是被超时兜底；
//   ③ results 为空，所以文本里既没有产出也不该出现成功措辞。
{
  const host = makeHost({});
  const bus = host.bus;
  const id = "nb-no-outcome";
  // 不可解码的 run 状态词。守卫用的词表是扩展 NB_OUTCOME_OK/FAILED/ABORTED 的
  // 镜像：镜像漂了就红在这里，而不是让本用例悄悄退化成「靠 run 快照的词收敛」，
  // 那正是它要防的近邻误判。
  const UNDECODABLE = "unknown";
  const OUTFALL_WORDS = new Set([
    "ok", "success", "succeeded", "completed", "complete", "done", "finished",
    "error", "failed", "failure", "timeout", "timed-out",
    "aborted", "abort", "cancelled", "canceled", "stopped", "stop",
  ]);
  if (UNDECODABLE.toLowerCase().split(/[^a-z]+/).some((w) => OUTFALL_WORDS.has(w))) {
    throw new Error("夹具形状漂了：用于本用例的 state 变成可解码词，判据会退化成走 run 快照");
  }
  fakeNb(bus, (env, reply) => {
    if (env.method === "ping") reply({ data: nbPingData() });
    else if (env.method === "spawn") {
      // 刻意不发 subagent:async-started/async-complete：事件路径整条抽掉，
      // 逼适配器只能靠 status 轮询收敛。
      reply({ data: nbSpawnData(id) });
    } else if (env.method === "status") {
      const target = env.params?.runId;
      if (typeof target !== "string" || !target) return;
      const data = nbStatusData(target, {
        state: UNDECODABLE,      // run 快照有记录，但状态词不可解码
        processTerminal: "observed", // 进程确已退出
        results: [],             // 产出为空
      });
      // 形状守卫：三处证据源必须同时是「交白卷」形态，任一被顺手填上真值
      // （比如给 results 塞一条记录）本用例就名不副实了。
      const run = data.asyncSnapshot.runs[0];
      if (data.details.results.length !== 0 || run.state !== UNDECODABLE
        || data.details.lifecycleStatus.processTerminal.state !== "observed") {
        throw new Error("夹具形状漂了：observed 分支需要 run 词不可解码 + results 空 + 进程已退出");
      }
      reply({ data });
    }
  });
  const t0 = Date.now();
  // timeout 给 4s，轮询间隔 500ms：真收敛应落在 1s 上下，用时上限取 2s，
  // 夹在「远小于 timeout」与「不会因机器慢而假红」之间。
  const r = await dispatch(host, { timeout: 4000 });
  const elapsed = Date.now() - t0;
  const t = String(r.content[0].text);
  check("NB 进程已退出但无可解码成败词 → 收敛 failed（结果不可读，且非等到超时）",
    r.details?.state === "failed" && r.isError === true && r.details?.subagentId === id
    && t.includes("without a readable outcome") && !t.includes("completed")
    && elapsed < 2000,
    `details=${JSON.stringify(r.details)} elapsed=${elapsed}ms text=${t.slice(0, 120)}`);
}

// ── 22. 子会话逐轮注入整体关闭（req:injection-runtime#workflow-state-applicability 不同病）：before_agent_start 返回 undefined ──
//
// extension.ts 对子会话的 before_agent_start 短路（`if (childSession) return
// undefined`）：pi 的子会话任务上下文唯一来源是 curated prompt（req:injection-chain#subagent-dispatch），逐轮
// 注入整体关闭——没有矛盾块，只有静默。此前这一行**无断言**：删掉它，其余
// 各条照样全绿。req:injection-runtime#workflow-state-consistency 回补这条：子会话触发 before_agent_start 必须原样返回
// undefined，不产生任何注入。
{
  const host = makeHost({});
  host.childHeader = "parent-xyz";
  host.sessionHandlers["session_start"](undefined, host.ctx); // 置 childSession 标记
  const out = await host.sessionHandlers["before_agent_start"]({ prompt: "hi" }, host.ctx);
  check("递归闸门：子会话 before_agent_start 返回 undefined（req:injection-runtime#workflow-state-applicability 零逐轮注入）",
    out === undefined, `returned ${JSON.stringify(out)}`);
}

const failed = results.filter((r) => !r.ok);
console.log(`\n${results.length - failed.length}/${results.length} passed`);
process.exit(failed.length ? 1 : 0);
