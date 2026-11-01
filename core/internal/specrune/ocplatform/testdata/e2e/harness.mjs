// OpenCode 插件（plugin.ts）的端到端回归 harness（回归资产，勿删、勿放宽）。
//
// 它在 Node 里直接加载插件源 TS 资产（core/internal/specrune/ocplatform/plugin.ts
// 即权威源，见本包 embed.go 的说明），配一套假宿主（mock ctx.session.hook /
// ctx.session.get / ctx.tool.hook）与假 specrune CLI（stdio Content-Length 帧），
// 把逐轮注入链上真正会坏的地方真跑一遍。由 plugin_e2e_test.go 驱动；跑法、
// 跳过条件、失败诊断都在那个文件里。
//
// 它存在的理由（req:injection-runtime#workflow-state-consistency）：逐轮注入按会话自身 ID 取身份键，面包屑状态由
// 会话指针推导。`task start` 把指针绑在主会话键上，子代理是宿主派生的独立
// session、自己的键下永远无指针——于是每轮收到「Status: no_task + 先 task
// create」的建任务引导，而同一块注入里 ACTIVE TASKS（全局口径）却显示任务在册。
// 两套口径同块自相矛盾，建任务引导对在岗子代理是毒性引导（上游前科：AI
// 高高兴兴地去建了第二个任务）。这套 harness 钉的是**行为**：子会话轮到底收到
// 什么块——文本断言只能钉「代码在不在」，钉不住这个。
//
// 与 pi 的 harness 不能复用：两份 TS 的宿主 API 完全不同（pi.on/registerTool
// vs ctx.session.hook / Effect schema 加载形状），「一个 harness 两头用」不成立。
//
// 断言只增不减。任何「让它好跑」的改法（删用例、放宽条件、让降级用例捡到
// 上一例的状态）都会让这个文件失去价值。

import { existsSync, mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath, pathToFileURL } from "node:url";

const HERE = dirname(fileURLToPath(import.meta.url));

// ── 前提：三个环境变量，缺一即退出（退出码 2，与断言失败区分开） ─────────
//
// 缺任何一件都直接退出，绝不「尽量跑跑」。理由与 pi harness 相同：SPECRUNE_BIN
// 缺失时插件会退回 PATH 上的真实 specrune，注入内容变成开发机的真实仓库状态，
// 断言红绿随机——这类故障比直接报错难查得多。前提缺失与「断言失败」是两件事。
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
  if (!value) die(`缺少环境变量 ${name}（见 plugin_e2e_test.go 的前提契约）`);
}
if (!existsSync(BIN)) die(`SPECRUNE_BIN 指向的文件不存在: ${BIN}`);
if (!existsSync(join(PROJECT, ".specrune"))) die(`假工程缺 .specrune/ 标记: ${PROJECT}`);

// 插件源与本文件同仓库定位：testdata/e2e/ → ../../plugin.ts。
// 写相对路径而不是绝对路径：仓库可以整体移动、可以克隆到别的盘符。Go 侧会
// 核对这里解析出的文件与 embed 源是同一个（防「测的是野副本」）。
const EXT = resolve(HERE, "..", "..", "plugin.ts");
if (!existsSync(EXT)) die(`插件源不存在: ${EXT}`);
console.log(`# ext ${EXT}`);

const { default: plugin } = await import(pathToFileURL(EXT).href);

// ── 断言记账 ─────────────────────────────────────────────────────────────
const results = [];
function check(name, cond, extra = "") {
  results.push({ name, ok: !!cond, extra });
  if (!cond) console.error(`FAIL ${name} ${extra}`);
  else console.log(`ok   ${name}`);
}

// ── 假宿主 ──────────────────────────────────────────────────────────────
//
// ctx.session.get 是宿主 SDK 面（插件 ctx 就是 OpenCode server client）：
// 返回 Session.Info（本 harness 只用 parentID 字段）。sessionInfo 按会话 ID
// 给定应答；sessionGetError 置位时 get 一律抛错（「宿主不可用」的降级用例）。
function makeHost({ sessionInfo = {}, sessionGetError = null } = {}) {
  const handlers = { session: {}, tool: {} };
  const getCalls = [];
  const ctx = {
    location: { directory: PROJECT },
    session: {
      hook(name, handler) {
        handlers.session[name] = handler;
      },
      async get(args) {
        getCalls.push(args?.sessionID ?? "");
        if (sessionGetError) throw sessionGetError;
        return sessionInfo[args?.sessionID] ?? {};
      },
    },
    tool: {
      hook(name, handler) {
        handlers.tool[name] = handler;
      },
    },
  };
  return { ctx, handlers, getCalls };
}

// round 模拟一轮「组装 LLM 上下文」：插件往 ev.system 追加稳定段、往
// ev.messages 追加一条合成消息（易变段 + 面包屑）。返回全部注入文本。
async function round(host, sessionID) {
  const ev = { sessionID, system: [], messages: [] };
  await host.handlers.session["context"](ev);
  const text = (ev.messages ?? [])
    .map((m) => (m.content ?? []).map((c) => c.text).join("\n"))
    .join("\n");
  return { text, system: (ev.system ?? []).map((b) => b.text).join("\n") };
}

// ── 场景夹具：主会话 task start 之后 ─────────────────────────────────────
//
// 指针绑在主会话键下（写会话指针文件，与 Go 侧 SessionPath 同位：
// .specrune/.runtime/sessions/<contextKey>.json，键名 current_task）。
// 子代理会话自己的键下永远为空——这正是 req:injection-runtime#workflow-state-consistency 病灶的机制根源。
const MAIN = "ses_main_fixture";
const CHILD = "ses_child_fixture";
const FRESH = "ses_fresh_fixture";
const TASK_REF = "10-02-e2e-fake";

const sessionsDir = join(PROJECT, ".specrune", ".runtime", "sessions");
mkdirSync(sessionsDir, { recursive: true });
writeFileSync(
  join(sessionsDir, `opencode_${MAIN}.json`),
  JSON.stringify({ current_task: TASK_REF }),
  "utf8",
);

// ── ① 主会话 + 子会话（task start 后）────────────────────────────────────
let host = makeHost({
  sessionInfo: {
    [MAIN]: {}, // 主会话 parentID 为空
    [CHILD]: { parentID: MAIN }, // 子代理：宿主派生、指向主会话
    [FRESH]: {},
  },
});
await plugin.setup(host.ctx);

// 主会话轮：指针在其键下 → in_progress 面包屑（contextKey 接线核对；
// 这条也保证「指针文件」夹具真的被假 CLI 认到，②的红不是夹具失效的假红）。
const main = await round(host, MAIN);
// 注入链活着的前置锚点：主会话轮连一个面包屑都没收到 = 假 CLI 没被调通 /
// 协议死了，此时后续断言会成批假绿（「没收到 no_task」恒真），必须立刻死掉。
if (!main.text.includes("<workflow-state>")) {
  die(`注入链死了：主会话轮没收到任何面包屑。实际 messages:\n${main.text}`);
}
check("主会话轮：指针键下的任务如实显示", main.text.includes(`Task: ${TASK_REF}`),
  `实际收到:\n${main.text.slice(0, 300)}`);
check("主会话轮：稳定段进 system", main.system.includes("SPEC-E2E-STABLE"),
  main.system.slice(0, 120));

// 子会话轮（req:injection-runtime#workflow-state-consistency 的病灶场景）。修复后必须：delegated 到达、no_task 建任务
// 引导缺席、块内无「本会话无任务 × 全局在册」的口径并存。
const child = await round(host, CHILD);
check("子会话轮：收到 delegated 面包屑（req:injection-runtime#workflow-state-decision）", child.text.includes("Status: delegated"),
  `实际收到:\n${child.text.slice(0, 400)}`);
check("子会话轮：不收 no_task 建任务引导（req:injection-runtime#workflow-state-contract 作用域例外）",
  !child.text.includes("Status: no_task") && !child.text.includes("task create"),
  `实际收到:\n${child.text.slice(0, 400)}`);
check("块内自洽：不同时出现 no_task 引导与全局在册任务表（R1）",
  !(child.text.includes("Status: no_task") && child.text.includes("ACTIVE TASKS")),
  child.text.slice(0, 200));
check("子代理判定：确实咨询了宿主 session.get", host.getCalls.includes(CHILD),
  `getCalls=${JSON.stringify(host.getCalls)}`);

// 判定按会话缓存：同会话第二轮不再付 SDK 往返（宿主持久化、创建后不变）。
const callsBefore = host.getCalls.length;
await round(host, CHILD);
check("子代理判定按会话缓存：第二轮不再查", host.getCalls.length === callsBefore,
  `${callsBefore} -> ${host.getCalls.length}`);

// ── ② 主会话无任务：no_task 引导不回归（R5，含 --slug 示例）──────────────
const fresh = await round(host, FRESH);
check("主会话无任务：仍收 no_task 引导（R5）", fresh.text.includes("Status: no_task"),
  `实际收到:\n${fresh.text.slice(0, 300)}`);
check("主会话无任务：引导带 --slug 示例（req:task-lifecycle#task-create-slug-required）", fresh.text.includes("--slug"),
  fresh.text.slice(0, 300));

// ── ③ session.get 失败：降级主会话路径（宁漏关不误关）────────────────────
const C2 = "ses_child_getfail";
let host2 = makeHost({ sessionGetError: new Error("host unavailable") });
await plugin.setup(host2.ctx);
const degraded = await round(host2, C2);
check("session.get 失败：降级主会话行为（no_task 到达，不崩）",
  degraded.text.includes("Status: no_task"),
  `实际收到:\n${degraded.text.slice(0, 300)}`);
// 失败结论不进缓存：下一轮重试（确定性的结论才缓存，异常不该钉死一个会话）。
await round(host2, C2);
check("session.get 失败：失败结论不进缓存（下轮重试）",
  host2.getCalls.filter((id) => id === C2).length === 2,
  `getCalls=${JSON.stringify(host2.getCalls)}`);

// ── ④ prompt 暂存接线：workflow.state 收到本轮 prompt（req:injection-runtime#rpc-injection-contract）────────────
const FRESH2 = "ses_prompt_fixture";
await host.handlers.session["prompt"]({ sessionID: FRESH2, prompt: { text: "round-prompt" } });
const prompted = await round(host, FRESH2);
const log = readFileSync(CLI_LOG, "utf8");
check("prompt 暂存：workflow.state 请求携带本轮 prompt",
  prompted.text.length >= 0 && log.includes('"prompt":"round-prompt"'),
  "cli 日志里没找到 round-prompt");

// ── 汇总 ────────────────────────────────────────────────────────────────
const failed = results.filter((r) => !r.ok);
console.log(`\n${results.length - failed.length}/${results.length} passed`);
process.exit(failed.length ? 1 : 0);
