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

import { mkdirSync, mkdtempSync, readFileSync, writeFileSync } from "node:fs";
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

// ── stderr 捕获 ───────────────────────────────────────────────────────────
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

// ── 假桥（无扩展名 CommonJS，由 `node hook-serve` 加载） ───────────────────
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
const mode = plan[idx] === undefined ? "ok" : plan[idx];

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
  const payload = Buffer.from(
    JSON.stringify({ id: req.id, block: "CRUMB", stable: "STABLE", volatile: "VOLATILE" }),
    "utf8",
  );
  process.stdout.write(
    Buffer.concat([Buffer.from("Content-Length: " + payload.length + "\\r\\n\\r\\n"), payload]),
  );
  setTimeout(() => process.exit(0), 5);
});
`;

function newProject(plan) {
  const root = mkdtempSync(join(tmpdir(), "parity-"));
  mkdirSync(join(root, ".specrune"), { recursive: true });
  writeFileSync(join(root, "hook-serve"), FAKE_BRIDGE, "utf8");
  writeFileSync(join(root, "bridge-plan.json"), JSON.stringify(plan), "utf8");
  writeFileSync(join(root, "bridge-idx"), "0", "utf8");
  writeFileSync(join(root, "bridge-log.jsonl"), "", "utf8");
  return root;
}

function spawns(root) {
  const raw = readFileSync(join(root, "bridge-log.jsonl"), "utf8");
  return raw.split("\n").filter(Boolean).map((l) => JSON.parse(l));
}

const warnings = () => captured.filter((c) => c.includes("警告"));

// ── 假宿主 ───────────────────────────────────────────────────────────────
//
// 两侧宿主 API 不同（pi 是 pi.on / OpenCode 是 ctx.<域>.hook），驱动的骨架同款——
// 与既有两个 harness 的分工一致。
async function loadSide() {
  const asset = resolve(SRC_DIR, ASSET);
  const mod = await import(pathToFileURL(asset).href);
  return mod.default;
}

function piHost(project) {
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
  const ctx = {
    cwd: project,
    sessionId: "s1",
    ui: { notify() {} },
    sessionManager: { getHeader: () => ({}) },
  };
  return { handlers, ctx, install: (fn) => fn(host) };
}

function ocHost(project) {
  const handlers = { session: {}, tool: {} };
  const ctx = {
    location: { directory: project },
    session: {
      hook(name, h) {
        handlers.session[name] = h;
      },
      async get() {
        return {};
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
async function rounds(project, handlers, ctx, n, prompt) {
  let injected = "";
  for (let i = 0; i < n; i++) {
    if (SIDE === "pi") {
      const out = await handlers["before_agent_start"]({ prompt }, ctx);
      injected = (out?.message?.content ?? "") + (out?.systemPrompt ?? "");
    } else {
      // oc 的 prompt 由 session/prompt 钩子送达（stashPrompt），注入发生在
      // session/context——两个不同源的事件，所以必须先送 prompt 再驱动注入。
      await handlers.session["prompt"]({ sessionID: "s1", prompt: { text: prompt } });
      const ev = { sessionID: "s1", system: [], messages: [] };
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
    ["prompt_injection:", "  skip_keyword: no-trellis", ""].join("\n"),
    "utf8",
  );
  return root;
}

if (SCENARIO === "cooldown") {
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
  const PROMPT = "先把测试跑一遍 no-trellis";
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
  const TEXT = "先把测试跑一遍 no-trellis";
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
  const KEYWORD_PROMPT = "先把测试跑一遍 no-trellis";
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