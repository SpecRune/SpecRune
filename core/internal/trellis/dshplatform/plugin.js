// SpecRune 的 DeepSeek Harness (Cordis) 宿主插件。
//
// 对应关系：Pi 那边是 `.pi/extensions/specrune/index.ts`，OpenCode 那边是
// `.opencode/plugins/specrune.ts`，本文件是 DSH 的等价物。
//
// 与 OpenCode 侧同构：宿主不提供「配置一条命令、读它 stdout」的声明式通道
// （那是 Claude Code 的模型），注入点是一个进程内的对象引用，Go 二进制够不着，
// 所以必须有个 JS 中间层去 spawn `specrune hook-serve` 把结构化结果取回来。
// 桥接层（分帧、超时、熔断）与 ocplatform/plugin.ts 逐字同源。
//
// 与两个宿主的差别在**注入面的形状**：OpenCode 给的是 `ev.system` 与
// `ev.messages` 两个数组，往哪塞哪；DSH 给的是两个语义不同的注册点——
//   systemPrompt.section()  稳定段（进 system prompt，前缀缓存友好）
//   systemPrompt.context()  易变段（渲染为「Current runtime context」快照，
//                           语义本来就是逐轮替换）
// 于是 SpecRune 的 stable/volatile 二分在 DSH 上是天然的，不需要自己去争。
//
// **异步注入走 `system-prompt/assemble` waterfall，不走 text 回调。**
// `section.text` / `context.text` 是同步接口（源码里直接 `section.text(context)`
// 调用，不 await），而注入桥是异步的。DSH 自己的 working-directory 与
// session-reference 两个官方插件都是这个套路：注册一个同步占位，再在
// assemble waterfall 里 await 完把 `contribution.text` 覆写掉。
//
// 本文件是**可行性验证版**：只做注入，不做子代理派发与 shell 票据。

import { spawn } from "node:child_process";
import { existsSync, readFileSync } from "node:fs";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath, pathToFileURL } from "node:url";

// =============================================================================
// 二进制定位 + 熔断
// =============================================================================

// SPECRUNE_BIN 供本地开发期指向 go build 产物，其余交给 PATH。不做目录扫描。
function locateSpecruneBinary() {
  const fromEnv = (process.env["SPECRUNE_BIN"] || "").trim();
  if (fromEnv) return fromEnv;
  return process.platform === "win32" ? "specrune.exe" : "specrune";
}

// 拉起失败几乎总是环境性的（二进制不在 PATH、权限不足），重试一万次也不会
// 变好，而每次重试都在 Agent 的关键路径上。连续 3 次失败冷却 30 秒。
const MAX_SPAWN_FAILURES = 3;
const RETRY_COOLDOWN_MS = 30_000;

// =============================================================================
// 注入桥：每次调用 popen 一个 `specrune hook-serve` 子进程
// =============================================================================

const HEADER_END = "\r\n\r\n";

function encodeFrame(obj) {
  const payload = Buffer.from(JSON.stringify(obj), "utf8");
  return Buffer.concat([
    Buffer.from(`Content-Length: ${payload.length}${HEADER_END}`, "utf8"),
    payload,
  ]);
}

// decodeFrame 从缓冲里解出**一帧**。undefined = 半截帧（等更多字节），
// null = 头坏了（整条流已废）。per-call 下只读一帧，解出即返回。
function decodeFrame(buf) {
  const headerEnd = buf.indexOf(HEADER_END);
  if (headerEnd < 0) return undefined;
  const m = /Content-Length:\s*(\d+)/i.exec(buf.subarray(0, headerEnd).toString("utf8"));
  if (!m) return null;
  const length = parseInt(m[1], 10);
  const start = headerEnd + HEADER_END.length;
  if (buf.length < start + length) return undefined;
  try {
    return JSON.parse(buf.subarray(start, start + length).toString("utf8"));
  } catch {
    return null;
  }
}

// BRIDGE_FALLBACK_MS 是「等不到响应就降级」的兜底，**不是**决定成败的预算。
// 预算档位表只在 Go 侧（cli/hookserve.go 按方法查表）：多个宿主共用同一座桥，
// 预算只能有一个来源。它必须大于桥的最高档（800ms），否则兜底会抢在档位之前
// 把请求掐掉。它只负责「桥已经没了 / 卡住了」这两种情况。
const BRIDGE_FALLBACK_MS = 1_500;

// HookBridge 是一次性的注入桥：每次调用 spawn 一个 `specrune hook-serve`
// 子进程，发一帧、读一帧、随即终止。
//
// 为什么不常驻：常驻唯一的收益是省掉重复的 BuildSessionContext，而那个节省
// 从不发生——缓存 TTL 1s，而 session.context 每轮只调一次、轮次间隔秒到分钟。
// per-call 之下新进程没有状态，也就不需要保持新鲜。
class HookBridge {
  constructor() {
    this.failures = 0;
    this.cooldownUntil = 0;
  }

  call(method, params, root) {
    if (Date.now() < this.cooldownUntil) {
      return Promise.resolve({ ok: false, reason: "dead" });
    }
    return this.exchange(method, params, root);
  }

  exchange(method, params, root) {
    return new Promise((resolveCall) => {
      let child;
      try {
        // detached: false —— 父子同生共死，不做后台进程。
        child = spawn(locateSpecruneBinary(), ["hook-serve"], {
          cwd: root,
          windowsHide: true,
          stdio: ["pipe", "pipe", "ignore"],
          detached: false,
          env: { ...process.env, SPECRUNE_REPO: root },
        });
      } catch {
        this.noteFailure();
        resolveCall({ ok: false, reason: "dead" });
        return;
      }

      // buf 是**这一次调用**的局部累积，不跨调用：进程随调用而生灭。
      let buf = Buffer.alloc(0);
      let settled = false;
      const finish = (result) => {
        if (settled) return;
        settled = true;
        clearTimeout(timer);
        // 读完即毁：关 stdin 让 Go 侧读到 EOF 正常退出，再 kill 兜底。
        try {
          child.stdin?.end();
        } catch {
          /* 已关闭 */
        }
        try {
          if (child.exitCode === null) child.kill();
        } catch {
          /* 已经死了 */
        }
        resolveCall(result);
      };
      // 超时**必须**计入熔断：这段预算防的是「桥还在但不回话」——卡死、
      // 死锁、git 探测挂起。只计 spawn 失败的话，这类卡死每轮都重试、永不冷却。
      const timer = setTimeout(() => {
        this.noteFailure();
        finish({ ok: false, reason: "timeout" });
      }, BRIDGE_FALLBACK_MS);

      // spawn 失败是异步的：二进制不在 PATH 时若没有 'error' 监听者会变成
      // 未捕获异常。
      child.on("error", () => {
        this.noteFailure();
        finish({ ok: false, reason: "dead" });
      });
      child.stdout?.on("data", (chunk) => {
        buf = Buffer.concat([buf, chunk]);
        const frame = decodeFrame(buf);
        if (frame === undefined) return; // 半截帧，等下一块
        if (frame === null) {
          finish({ ok: false, reason: "dead" });
          return;
        }
        // 桥的 error 是**裸字符串**（不是 JSON-RPC 的那个对象）：hook-serve
        // 刻意不走守护进程那套带 jsonrpc 字段与令牌的协议。
        const err = frame["error"];
        if (typeof err === "string" && err.length > 0) {
          finish({ ok: false, reason: "error", message: err });
          return;
        }
        // 一次成功往返清零连续失败计数：熔断要判的是「**连续**失败」，
        // 若成功不重置，偶发超时会在长会话里攒满三次把健康的桥打进冷却。
        this.noteSuccess();
        finish({ ok: true, value: frame });
      });

      // 桥没给出任何帧就收流了——立刻判本轮失败，不让宿主干等。
      // 监听 stdout 的 'close' 而不是子进程的 'exit'：'exit' 可能早于 stdout
      // 排空触发，那一刻判失败会把**已经写完、正在路上的**应答丢掉。
      child.stdout?.on("close", () => finish({ ok: false, reason: "dead" }));

      try {
        // 刻意不带 jsonrpc / token 字段：hook-serve 协议不含这两样。
        // id 恒为 1 —— 每进程只有一个请求，不用于配对。
        child.stdin?.write(encodeFrame({ id: 1, method, params }));
      } catch {
        this.noteFailure();
        finish({ ok: false, reason: "dead" });
      }
    });
  }

  // noteFailure 累计失败并决定是否进入冷却。
  //
  // 冷却要**显式告警**而不静默失败：降级还在跑（保留上一轮的块），用户看到的
  // 现象只是「规范好像没生效」，没人知道原因。
  noteFailure() {
    this.failures += 1;
    if (this.failures < MAX_SPAWN_FAILURES) return;
    this.cooldownUntil = Date.now() + RETRY_COOLDOWN_MS;
    this.failures = 0;
    const binary = locateSpecruneBinary();
    process.stderr.write(
      `[specrune] 警告：注入桥已连续 ${MAX_SPAWN_FAILURES} 次没能应答（启动失败或超时未回），` +
        `接下来 ${Math.round(RETRY_COOLDOWN_MS / 1000)} 秒内不再重试，规范注入降级。\n` +
        `  排查：① 确认 \`${binary}\` 在 PATH 上（可用 SPECRUNE_BIN 指定绝对路径）；\n` +
        `        ② 手动执行 \`${binary} hook-serve\` 看前台报错。\n`,
    );
  }

  noteSuccess() {
    this.failures = 0;
  }
}

const bridge = new HookBridge();

// runCliJson 跑一条 specrune 子命令并解析它的单行 JSON 输出。
//
// 与桥分开的原因：桥讲 LSP 帧、只服务两个只读方法；子代理派发走的是普通
// CLI 子命令（`context compile --json`），stdout 就是 JSON。两条通道的
// 形状不同是设计——桥没有鉴权面，而 CLI 有完整的参数与错误语义。
async function runCliJson(args, root, { timeoutMs = 30_000, signal } = {}) {
  const { execFile } = await import("node:child_process");
  const { promisify } = await import("node:util");
  const execFileAsync = promisify(execFile);
  const { stdout } = await execFileAsync(locateSpecruneBinary(), args, {
    cwd: root,
    encoding: "utf8",
    timeout: timeoutMs,
    // signal 透传：父会话取消时编译立刻中断，不留半截派发。
    ...(signal ? { signal } : {}),
    // windowsHide：钩子在无控制台可继承的宿主里跑时，每次派生 console 程序
    // 都会让系统分配一个新控制台——用户看到的就是闪黑框。
    windowsHide: true,
    maxBuffer: 32 * 1024 * 1024,
    env: { ...process.env, SPECRUNE_REPO: root },
  });
  return JSON.parse(stdout);
}

// INJECTION_SENTINEL 标记「以下内容由 specrune 注入」。
// 值必须与 Go 侧 context.go 的 InjectionSentinel 逐字一致。
const INJECTION_SENTINEL = "<!-- trellis-hook-injected -->";

const STABLE_SECTION = "specrune:stable";
const VOLATILE_CONTEXT = "specrune:volatile";

const DEBUG = process.env["SPECRUNE_PLUGIN_DEBUG"] === "1";

function debug(msg) {
  if (DEBUG) process.stderr.write(`[specrune] ${msg}\n`);
}

// =============================================================================
// 仓库根与会话身份
// =============================================================================

// resolveRepoRoot 从起点目录向上找 `.specrune`。
//
// DSH 的会话工作目录不保证是仓库根（从子目录启动、monorepo），直接把 cwd
// 当 repoRoot 会让注入桥回答「这不是一个 SpecRune 项目」——注入静默消失，
// 而症状看起来像桥坏了。
function resolveRepoRoot(baseDir) {
  const start = (process.env["SPECRUNE_REPO"] || baseDir || process.cwd()).trim();
  let dir = resolve(start);
  for (;;) {
    if (existsSync(join(dir, ".specrune"))) return dir;
    const parent = dirname(dir);
    if (parent === dir) return resolve(start);
    dir = parent;
  }
}

// =============================================================================
// 插件主体
// =============================================================================

// ESM 没有 __dirname。代理定义与插件同目录，用 import.meta.url 还原。
const MODULE_DIR = dirname(fileURLToPath(import.meta.url));

// 子代理真正跑起来要用官方的 in-process driver（dsh-subagent-in-process-driver
// 的 startInProcessRun）：它构造子 Agent、投递 prompt、返回 {id, result, dispose}
// 的 run——正是 subagents.start 对 provider.start 的全部要求。官方 spawn provider
// 就是这么干的（dsh-subagent-spawn-in-process/lib/index.js:37）。
//
// 不能写裸包名 import：本插件在项目目录里，普通 Node 解析走不到 app 的
// node_modules。改按 Electron 约定定位 app 目录后用文件 URL import——
// process.resourcesPath 在标准安装和 ELECTRON_RUN_AS_NODE 子进程里都指向
// <app>/Contents/Resources；env 兜底覆盖非标准布局。
let subagentDriverPromise;
function loadSubagentDriver() {
  if (!subagentDriverPromise) {
    const candidates = [];
    if (process.env["SPECRUNE_DSH_APP"]) candidates.push(process.env["SPECRUNE_DSH_APP"]);
    if (process.resourcesPath) candidates.push(join(process.resourcesPath, "app"));
    candidates.push("/Applications/DSH Desktop.app/Contents/Resources/app");
    subagentDriverPromise = (async () => {
      const tried = [];
      for (const appDir of candidates) {
        const file = join(
          appDir, "node_modules", "@deepseek-ai",
          "dsh-subagent-in-process-driver", "lib", "index.js",
        );
        tried.push(file);
        if (!existsSync(file)) continue;
        try {
          const mod = await import(pathToFileURL(file).href);
          if (typeof mod.startInProcessRun === "function") return mod.startInProcessRun;
          tried.push(`${file}（无 startInProcessRun 导出）`);
        } catch (err) {
          tried.push(`${file}（${err?.message || err}）`);
        }
      }
      throw new Error(`specrune: 找不到 dsh-subagent-in-process-driver，试过：\n  ${tried.join("\n  ")}`);
    })();
  }
  return subagentDriverPromise;
}

export const name = "specrune";
export const inject = ["systemPrompt"];

export function apply(ctx, config) {
  // **仓库根不能在这里定死。** apply 在宿主启动时跑一次，那时的 process.cwd()
  // 是宿主进程自己的目录（macOS 上是 /Users/<name>），不是会话的工作目录——
  // 于是 resolveRepoRoot 一路向上找不到 .specrune，退化成「注入到 home 的
  // AGENTS.md」。实测症状：注入段出现，但内容是 DSH 全局的 AGENTS.md，
  // 而不是项目的任务上下文。
  //
  // 正确来源是**会话自己的 cwd**：`agent.session.header.cwd`（dsh-session-reference
  // 的 lib/index.js:523 就是这么取的）。所以仓库根推迟到 assemble 时按会话解析，
  // 并缓存——同一会话每轮都解析一遍是白付 stat 成本。
  const explicitRoot = config?.cwd ? resolveRepoRoot(config.cwd) : undefined;
  const rootCache = new Map();

  /** 按会话 cwd 解析仓库根；解析不出 .specrune 时返回 undefined（不注入）。 */
  const repoRootFor = (session) => {
    if (explicitRoot && existsSync(join(explicitRoot, ".specrune"))) return explicitRoot;
    const cwd = session?.header?.cwd || session?.cwd;
    if (!cwd) return undefined;
    const cached = rootCache.get(cwd);
    if (cached !== undefined) return cached || undefined;
    const found = resolveRepoRoot(cwd);
    const ok = existsSync(join(found, ".specrune")) ? found : "";
    rootCache.set(cwd, ok);
    return ok || undefined;
  };

  // 会话键。真实身份来自 assemble 上下文的 `context.agent.session.id`
  // （DSH 的 session id 形如 `session-<uuid>`，即 ~/.dsh/sessions/<cwd>/ 下的
  // 目录名；agent.id 与 session.id 恒等，见 dsh-agent 的 AgentRegistry.enter）。
  //
  // 键格式必须与 Go 侧 contextKeyFor 的产物逐字一致，否则 `task start` 写的
  // 会话文件与注入读的对不上——症状是「任务明明起了，注入却说没有活跃任务」。
  // Go 侧规则（active.go）：`<platform>_<SanitizeKey(value)>`，SanitizeKey 把
  // 非 [A-Za-z0-9._-] 的字符换成 `_` 并裁到长度上限。session id 只含
  // 字母数字与连字符，所以 sanitize 是恒等变换——这里直接拼即可。
  //
  // 环境变量只作兜底：DSH 不保证把 session id 导出给插件进程，而 assemble
  // 上下文一定带着 agent。两者都没有时退化为进程级键，并**明确告警**——
  // 多会话并行时进程级键会把两个会话认成同一个（静默错绑比降级更危险）。
  const contextKeyFor = (sessionId) => {
    const id = String(sessionId || "").trim();
    if (id) return `dsh_${id.replace(/[^A-Za-z0-9._-]+/g, "_").replace(/^[._-]+|[._-]+$/g, "")}`;
    const fromEnv = (process.env["DSH_SESSION_ID"] || "").trim();
    if (fromEnv) return `dsh_${fromEnv}`;
    return `dsh_process_${process.pid}`;
  };
  let warnedDegraded = false;

  // prompt 暂存：workflow.state 的跳过关键字判定需要「本轮用户说了什么」
  // （prompt_injection.skip_keyword——命中关键字的轮次不注面包屑）。
  //
  // 挂点必须是 `agent/inbox/claimed`（emit，claim 时、assemble **之前**逐条
  // 发出，payload 经 agentEvents 融合派发带 agent）——不能挂 agent/pre-step：
  // DSH 的顺序是 claim → systemPrompt.assemble → pre-step（dsh-agent-loop:905-917），
  // pre-step 写、assemble 读就是慢一拍：每轮第 1 步（用户消息真正进模型、
  // skip_keyword 最该生效的那步）拿到的是上一轮的 prompt，两个方向都错。
  // opencode 侧无此问题：它的 prompt 钩子先于 context 钩子。
  const lastPrompt = new Map();
  const LAST_PROMPT_LIMIT = 64;
  const stashUserMessage = (sessionId, message) => {
    if (!sessionId || message?.source?.kind !== "user" || !Array.isArray(message.content)) return;
    const text = message.content.filter((b) => b?.type === "text").map((b) => b.text).join("\n");
    if (!text) return;
    if (lastPrompt.size >= LAST_PROMPT_LIMIT) {
      lastPrompt.delete(lastPrompt.keys().next().value);
    }
    lastPrompt.set(sessionId, text);
  };
  ctx.on("agent/inbox/claimed", (ev) => {
    stashUserMessage(ev?.agent?.session?.id, ev?.message);
  });

  // 微缓存：repoRoot → 最近一次成功的稳定段。桥 timeout/dead 时复用——
  // 稳定段逐字节相同，旧值就是对值；error（协议/数据错）不复用，避免把
  // 坏数据钉死。与 opencode 侧 HookBridge 的微缓存同构。
  const stableCache = new Map();

  // 降级告警（req:architecture#bridge-degradation-contract「降级必须留日志」）：
  // debug() 要 SPECRUNE_PLUGIN_DEBUG=1 才可见，桥持续挂掉时用户只看到
  // 「规范好像没生效」——那正是静默降级要防的。按 reason 去重，一次性 stderr。
  const warnedBridgeDown = new Set();
  const warnOnceBridgeDown = (reason, message) => {
    if (warnedBridgeDown.has(reason)) return;
    warnedBridgeDown.add(reason);
    process.stderr.write(
      `[specrune] 警告：注入桥不可用（${reason}${message ? `：${message}` : ""}）——` +
        `稳定段降级为${stableCache.size > 0 ? "微缓存" : "跳过"}，恢复后自动回归。\n`,
    );
  };

  // 同步占位：真正的内容由下面的 assemble waterfall 覆写。注册它是为了让
  // 两个贡献点**有名字、有顺序、有稳定的位置**——waterfall 里按 name 找到
  // 再改 text，正是 working-directory 官方插件的做法。
  const disposeStable = ctx.systemPrompt.section({
    name: STABLE_SECTION,
    order: ctx.systemPrompt.getSectionOrder("FILE_REFERENCE"),
    interpolate: false,
    text: "",
  });
  const disposeVolatile = ctx.systemPrompt.context({
    name: VOLATILE_CONTEXT,
    order: ctx.systemPrompt.getContextOrder("SUBAGENT_DELEGATION"),
    interpolate: false,
    text: "",
  });

  // 逐轮注入。prepend: true 让本监听器先于下游跑，拿到 `next()` 之后的
  // 最终 assembly 再覆写自己那两个贡献点的文本。
  //
  // 与 opencode 侧的关键差别：那里易变段必须**无条件每轮投递**（ev.messages
  // 不进持久历史，未变而不投递 = 本轮上下文里根本没有易变段）；DSH 的
  // context 快照本来就是逐轮整体替换的，所以这里不需要那套论证。
  ctx.on(
    "system-prompt/assemble",
    async (assembly, context, next) => {
      const result = await next();
      const session = context?.agent?.session;
      const sessionId = session?.id;
      if (!sessionId && !warnedDegraded) {
        warnedDegraded = true;
        process.stderr.write(
          "[specrune] 警告：拿不到会话 id（assemble 上下文里没有 agent.session），" +
            "已退化为进程级会话键。多会话并行时任务指针可能错绑。\n",
        );
      }
      const contextKey = contextKeyFor(sessionId);

      // 仓库根按**本会话的 cwd** 解析（apply 时的 process.cwd() 是宿主目录，
      // 不是会话目录）。解析不出 .specrune 就不注入——在非 SpecRune 项目里
      // 硬注入一段无关上下文，比不注入更糟。
      const root = repoRootFor(session);
      if (root === undefined) {
        debug(`会话 ${sessionId || "(无 id)"} 的 cwd 不是 SpecRune 项目，跳过注入`);
        return result;
      }

      // 子代理判定（对齐 opencode 的 parentID 判定，req:injection-runtime#
      // workflow-state-decision）：真子代理的 header 带 origin:"subagent"
      // （childSessionMeta），模型切换分叉的延续会话没有该字段，不受影响。
      // delegationDepth>0 作补充判据（对齐 dsh-workspace-changes 的官方用法）
      // ——持久化恢复等边缘路径可能只带这一个字段。
      // 判定成立时 workflow.state 带 role:"subagent"——Go 侧对无指针的子代理
      // 渲染 delegated 面包屑，no_task 的建任务引导不再误导在岗子代理
      // （实测症状：research 子代理调查中途被灌「Status: no_task，去
      // specrune task create」）。稳定段与易变段照注——git/任务状态对子代理
      // 同样有用，变的只是面包屑的角色渲染。
      const isSubagent =
        session?.header?.origin === "subagent" ||
        (session?.header?.delegationDepth ?? 0) > 0;

      // 桥是 per-call 的一次性进程，两次调用各起一个。session.context 已经
      // 用 mode=split 一次拿两段——刻意不分两次调，因为 BuildSessionContext
      // 每次都要跑 git，两次调用等于把 git 成本翻倍。
      const [splitRes, wfRes] = await Promise.all([
        bridge.call(
          "session.context",
          { repoRoot: root, mode: "split", contextKey, platform: "dsh" },
          root,
        ),
        bridge.call(
          "workflow.state",
          {
            repoRoot: root,
            contextKey,
            platform: "dsh",
            prompt: lastPrompt.get(sessionId) ?? "",
            ...(isSubagent ? { role: "subagent" } : {}),
          },
          root,
        ),
      ]);

      if (!splitRes.ok) {
        debug(
          `session.context 失败：${splitRes.reason}` +
            (splitRes.message ? `（${splitRes.message}）` : ""),
        );
      }

      // ① 稳定段：逐字节稳定的身份/包/路径，进 system prompt 段。
      //    timeout/dead 降级到微缓存——稳定段旧值就是对值；error 不降级。
      const stable = splitRes.ok ? splitRes.value?.stable : undefined;
      if (stable) {
        stableCache.set(root, stable);
        const entry = result.sections.find((s) => s.name === STABLE_SECTION);
        if (entry) entry.text = `${INJECTION_SENTINEL}\n${stable}`;
        debug(`注入 STABLE ${Buffer.byteLength(stable, "utf8")} 字节`);
      } else if (splitRes.ok) {
        debug("跳过 STABLE：注入桥返回空段");
      } else if (splitRes.reason !== "error") {
        warnOnceBridgeDown(splitRes.reason, splitRes.message);
        const cached = stableCache.get(root);
        if (cached) {
          const entry = result.sections.find((s) => s.name === STABLE_SECTION);
          if (entry) entry.text = `${INJECTION_SENTINEL}\n${cached}`;
          debug(
            `注入 STABLE 微缓存 ${Buffer.byteLength(cached, "utf8")} 字节` +
              `（split ${splitRes.reason}）`,
          );
        } else {
          debug(`跳过 STABLE：${splitRes.reason} 且无微缓存`);
        }
      } else {
        debug(
          `跳过 STABLE：${splitRes.reason}` +
            (splitRes.message ? `（${splitRes.message}）` : ""),
        );
      }

      // ② 易变段 + 工作流面包屑：逐轮变化的任务与 git 状态，进 runtime context。
      const parts = [];
      if (splitRes.ok && splitRes.value?.volatile) parts.push(splitRes.value.volatile);
      const crumb = wfRes.ok ? wfRes.value?.block : undefined;
      if (crumb && !wfRes.value?.skipped && crumb.trim().length > 0) parts.push(crumb);
      const volatile = parts.join("\n\n");
      if (volatile) {
        const entry = result.contexts.find((c) => c.name === VOLATILE_CONTEXT);
        if (entry) entry.text = `${INJECTION_SENTINEL}\n${volatile}`;
        debug(
          `注入 VOLATILE ${Buffer.byteLength(volatile, "utf8")} 字节` +
            `（面包屑 ${crumb ? "有" : "无"}）`,
        );
      } else {
        debug("跳过 VOLATILE：桥返回空段且无面包屑");
      }

      return result;
    },
    { prepend: true },
  );

  // 卸载时释放两个注册点（Cordis effect disposer 由 ctx.on 之外的手动管理）。
  ctx.effect?.(() => () => {
    try {
      disposeStable?.();
    } catch {
      /* 已释放 */
    }
    try {
      disposeVolatile?.();
    } catch {
      /* 已释放 */
    }
  });

  // ── 子代理派发 ─────────────────────────────────────────────────────────
  //
  // DSH 的子代理是「provider 注册制」。关键机关在 dsh-subagent 的
  // startActivation（lib/index.js:3043）：
  //
  //   return provider.prepareContinuable === void 0
  //     ? manager.startExternal(spec)    // 走 provider.start()，返回 run handle
  //     : manager.startLocal(spec);      // 走 agents.create + applyChildComposition
  //
  // **实现了 prepareContinuable 就是「本地 provider」**，DSH 会自己构造子
  // agent、跑它、等它结束、抓结论——递归闸门、深度预算、工具过滤、persona、
  // 会话持久化全由 DSH 负责。SpecRune 只负责在派发前把 curated context
  // 塞进子代理看得到的地方。
  //
  // 反过来说，**实现 start() 是错的路**：那是「外部后端」契约，provider
  // 得自己起子会话并返回 run handle。早先那版就是那么写的，结果只能把
  // prompt 原样当结论返回——子代理根本没跑，却报 stopReason: "completed"。
  //
  // ── 为什么是三个 provider，而不是一个 ──────────────────────────────────
  //
  // 角色必须能精确指定。DSH 把「选哪个 provider」放在**配置**里
  // （dsh-tool-subagent 的 Config.provider 是必填字符串），工具参数里
  // 没有角色位，prepareContinuable 的 request 也拿不到 agentType。
  // 所以一个 provider 只能是一个角色——三个角色就是三个 provider，
  // 各由 profile 里一个 dsh-tool-subagent 实例挂载（toolName 各异）。
  //
  // 三条备选路都不如这条：
  //   · 插件自己注册 specrune_subagent 工具——要自带 output{schema,render}，
  //     且 tools.insert 遇重名**直接抛异常**（dsh-tools:2635），会连累整个
  //     插件加载；更糟的是绕过 dsh-tool-subagent 的 maxDepth/maxActiveSubagents
  //     递归闸门。
  //   · 从活跃任务推断角色——任务决定「哪个任务的上下文」，不决定「什么
  //     角色」；同一任务下三个角色编译出的上下文完全不同，推不出来。
  //   · 从 prompt 前缀解析角色——把自然语言解析塞进本该结构化的接缝，
  //     模型不遵守时静默走默认。
  //
  // 用 ctx.inject 而不是写进 inject 数组：`inject` 声明的服务**缺失就整个插件
  // 不激活**，而子代理只是可选能力——没有 dsh-tool-subagent 的部署里，注入
  // 照常该工作。ctx.inject 的语义是「服务出现时执行、消失时回滚」。
  const SPECRUNE_ROLES = ["implement", "check", "research"];

  /**
   * 读一份代理定义的正文（frontmatter 之后的部分）。
   *
   * DSH **没有**代理定义目录扫描机制——全仓只有 `.dsh/skills` 被扫
   * （dsh-skill-filesystem/lib/index.js:154），没有 `.dsh/agents`。
   * 所以这个文件不会被宿主自动加载，得我们自己读。这也正是 Pi 的做法
   * （extension.ts:1052 的 hasDefinition 读 `.pi/agents/<name>.md`）。
   *
   * 正文用 Pi 版而非 Claude 版：Claude 版写的是「你的上下文没有预加载，
   * 自己去跑 specrune context compile」——那是**拉模式**，对应 Claude 那种
   * 宿主不注入的形态。DSH 走**推模式**（seed 已把上下文送达），
   * 与 Pi/OpenCode 同构，所以取它们的正文。
   *
   * @returns 正文；文件不存在或读不出时返回 null（调用方据此报错）。
   */
  function readAgentBody(role) {
    try {
      const raw = readFileSync(join(MODULE_DIR, "agents", `specrune-${role}.md`), "utf8");
      // frontmatter 以两行 `---` 包夹；正文是第二个 `---` 之后的部分。
      const parts = raw.split(/^---\s*$/m);
      const body = (parts.length >= 3 ? parts.slice(2).join("---") : raw).trim();
      return body || null;
    } catch {
      return null;
    }
  }

  /**
   * 造一个角色 provider。
   *
   * 三个 provider 只差 `role` 这一个值，其余逻辑（编译、组种子、报错）
   * 完全一样——所以是工厂，不是三份复制。
   */
  const makeRoleProvider = (role) => {
    const provider = ({
    name: `specrune-${role}`,
    // 不继承父上下文：SpecRune 的设计前提是子代理拿**编译过的**任务上下文，
    // 而不是父会话的全部历史（req:injection-chain#subagent-dispatch）。
    // 父上下文由我们经 seed 显式注入，不靠继承。
    inheritsParentContext: false,
    // 本地 provider 的能力位全开：DSH 的本地运行时（startLocal）真的实现了
    // 这些——它自己构造子 agent，所以能执行 depthLimit、挂 outputSchema 的
    // scoped runtime、经 applyChildComposition 做 toolFilter/persona、
    // 把 agentOptions 合并到父路由之上。
    // 声明 false 会让带这些参数的请求被提前拒绝（assertCapabilities）。
    capabilities: {
      agentOptions: true,
      outputSchema: true,
      depthLimit: true,
      toolFilter: true,
      persona: true,
    },

    /**
     * 编译种子：SpecRune 任务上下文 + 该角色的代理正文，做成子会话的起始事件。
     *
     * 两条派发路径共用：
     *   - `start`（工具路径）：manager.start → provider.start(request)，
     *     request 含 prompt；种子经 startInProcessRun 的 options.seed 进入子会话，
     *     prompt 由 driver 作为子会话的第一条 followup 投递。
     *   - `prepareContinuable`（continuable 路径，fork/agent-team 用）：
     *     request 不含 prompt，种子由 DSH 的 startContinuable 物化。
     *
     * 事件序列的形状对齐 buildForkSeed 的产物：从 seq 0 连续，末尾补一条
     * session/end-seed 标记种子边界（inherited: false ——这些事件不是从父会话
     * 继承来的，是 SpecRune 现场编译的）。
     *
     * 三处形状约束来自 dsh-session 的 assertSessionEventEnvelope 与
     * SurfaceManager.validateNext，任何一条不符都会在子代理构造时抛错：
     *   ① `time` 必须是**数字**（epoch 毫秒），不是 ISO 字符串——写成
     *      字符串报「invalid event envelope」。
     *   ② user/message 的 `data` 就是消息本身（**不包一层 message**）；
     *      只有 developer/system/assistant/tool 那几种才走 data.message。
     *      包错了报「lacks an identified message」。
     *   ③ user/message 是 surface-eligible 类型，**必须带
     *      `surfaceOp: "append"`**——缺了报「requires a surfaceOp marker」。
     *      而 session/end-seed 不是 surface-eligible，**不能**带这个字段
     *      （带了报「cannot carry surfaceOp」）。
     *
     * 正文与任务材料之间用哨兵分隔：子代理据此区分「我是谁」与「任务是什么」。
     * 从不返回空种子：编译不出上下文是**错误**，该让派发失败而不是静默起一
     * 个没有上下文的子代理。
     */
    async compileSeed(request) {
      const signal = request?.signal;
      const parent = request?.parent;

      const body = readAgentBody(role);
      if (body === null) {
        throw new Error(
          `specrune: 找不到 ${role} 角色的代理定义` +
            `（期望 ${join(MODULE_DIR, "agents", `specrune-${role}.md`)}）——` +
            `没有正文的子代理会不知道自己是谁，派发中止`,
        );
      }

      const contextKey = contextKeyFor(request?.sessionId || parent?.session?.id);
      // 仓库根同样按父会话的 cwd 解析——provider 与注入共用同一个会话身份。
      const root = repoRootFor(parent?.session);
      if (root === undefined) {
        throw new Error(
          `specrune: ${role} 派发中止——父会话的 cwd 不在任何 SpecRune 项目内` +
            `（找不到 .specrune）。`,
        );
      }
      const args = ["context", "compile", "--role", role, "--json", "--context-key", contextKey];
      const compiled = await runCliJson(args, root, { signal });
      const context = String(compiled?.context || "");
      if (!context.trim()) {
        throw new Error(
          `specrune: ${role} 的上下文编译为空，派发中止` +
            `（通常是该会话没有活跃任务；先 specrune task start <task>）`,
        );
      }

      const text = `${INJECTION_SENTINEL}\n${body}\n\n---\n\n${context}`;
      const now = Date.now();
      const seed = [
        {
          type: "user/message",
          seq: 0,
          time: now,
          surfaceOp: "append",
          data: {
            id: `specrune-${role}-${now.toString(36)}`,
            role: "user",
            content: [{ type: "text", text }],
            source: { kind: "user" },
          },
        },
        {
          type: "session/end-seed",
          seq: 1,
          time: now,
          data: { inherited: false },
        },
      ];
      ctx.logger?.info?.(
        `specrune: ${role} 子代理种子已编译（task=${compiled?.task || "(无)"} ` +
          `snapshot=${compiled?.snapshotId || "(无)"} ${Buffer.byteLength(text, "utf8")} 字节）`,
      );
      return { seed };
    },

    /**
     * 工具派发路径（dsh-tool-subagent → manager.start → provider.start）。
     *
     * 曾经只实现 prepareContinuable 就指望工具能用——错的：manager.start
     * 直接调 provider.start（dsh-subagent/lib/index.js:3129），没有 start 就
     * 是 TypeError: provider.start is not a function。这里对齐官方 spawn
     * provider 的做法：编译种子后委托 startInProcessRun，由它构造子 Agent、
     * 投递 prompt、返回 {id, localAgent, result, dispose} 的 run。
     */
    async start(request) {
      const startInProcessRun = await loadSubagentDriver();
      const { seed } = await provider.compileSeed(request);
      return startInProcessRun(request, { seed });
    },

    /**
     * continuable 路径（fork / agent-team）：只交种子，子会话由 DSH 的
     * startContinuable 物化并另行投递 prompt。
     */
    async prepareContinuable(request) {
      return provider.compileSeed(request);
    },
  });
    return provider;
  };

  ctx.inject?.(["subagents"], (inner) => {
    for (const role of SPECRUNE_ROLES) {
      try {
        inner.subagents.registerProvider(makeRoleProvider(role));
      } catch (err) {
        // 注册失败不该拖垮注入：子代理是可选能力。
        ctx.logger?.warn?.(`specrune: ${role} provider 注册失败：${err?.message || err}`);
      }
    }
    ctx.logger?.info?.(
      `specrune: 子代理 provider 已注册（${SPECRUNE_ROLES.map((r) => `specrune-${r}`).join(", ")}）`,
    );
  });

  // ---- / 菜单里的三个工作流入口 ---------------------------------------------
  // 调研结论（任务 10-15-dsh-command-research）：dsh-commands 的返回值只进 UI
  // 流程节点，不产生模型消息；但 handler 拿到的 invocation.agent 自带
  // followup()——入 next-turn inbox 并唤醒回合，官方 in-process 子代理驱动
  // 投递 prompt 用的正是这条通道（dsh-agent-loop send/followup）。这里用它把
  // 技能正文投为 user message，让命令执行与「正文即 prompt」的原版语义一致：
  // 菜单选中或直接输入 /specrune-continue → 正文注入 → 模型按路由表行动。
  //
  // 与技能手势不冲突：命令先拦截该行（行不再成为 user message），手势只在
  // 未命中命令时兜底；模型自动触发仍走 skill 工具。正文读的就是
  // .agents/skills/<name>/SKILL.md——同一份文件，三条路径看到的内容一致。
  //
  // 已知代价（调研路 C 的风险，接受）：followup 是宿主内部 API，绕过附件
  // 准入链——本命令只投纯文本正文，无可准入内容；宿主升级若改此 API，症状
  // 是命令返回成功但模型无反应，届时回退到「手打 /name 触发手势」即可。
  const SPECRUNE_COMMANDS = [
    {
      name: "specrune-start",
      description: "Start a SpecRune session — load context, pick or resume a task",
    },
    {
      name: "specrune-continue",
      description: "Resume the bound task at the right workflow step",
    },
    {
      name: "specrune-finish-work",
      description: "Wrap up — spec update, commit check, archive, session record",
    },
  ];

  /** 读技能正文（去 frontmatter）；找不到返回 null。 */
  const readSkillBody = (root, skill) => {
    const file = join(root, ".agents", "skills", skill, "SKILL.md");
    if (!existsSync(file)) return null;
    const parts = readFileSync(file, "utf8").split(/^---\s*$/m);
    return parts.length >= 3 ? parts.slice(2).join("---").trim() : null;
  };

  ctx.inject?.(["commands"], (inner) => {
    for (const cmd of SPECRUNE_COMMANDS) {
      try {
        inner.commands.register({
          name: cmd.name,
          description: cmd.description,
          async handler(invocation) {
            const agent = invocation?.agent;
            const root = repoRootFor(agent?.session);
            const body = root === undefined ? null : readSkillBody(root, cmd.name);
            if (body === null) {
              return {
                kind: "error",
                text:
                  `specrune: /${cmd.name} 需要 SpecRune 项目——` +
                  `当前会话目录下找不到 .agents/skills/${cmd.name}/SKILL.md` +
                  `${root === undefined ? "（cwd 不在 SpecRune 项目内）" : ""}。`,
              };
            }
            agent.followup({
              id: `specrune-cmd-${cmd.name}-${Date.now().toString(36)}`,
              role: "user",
              content: [{ type: "text", text: body }],
              // source 与技能手势注入的同形（skill-invocation），下游工具
              // 能把它识别为指令注入而非用户原话。
              source: { kind: "skill-invocation", name: cmd.name, form: "instructions" },
            });
            return {
              kind: "success",
              text: `/${cmd.name} 已注入本轮（${Buffer.byteLength(body, "utf8")} 字节工作流指令）`,
            };
          },
        });
      } catch (err) {
        // 同 provider：命令是可选能力，注册失败只告警。
        ctx.logger?.warn?.(`specrune: 命令 ${cmd.name} 注册失败：${err?.message || err}`);
      }
    }
    ctx.logger?.info?.(
      `specrune: 工作流命令已注册（${SPECRUNE_COMMANDS.map((c) => c.name).join(", ")}）`,
    );
  });
}
