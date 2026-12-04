// SpecRune 的 DeepSeek Harness (Cordis) 宿主插件。
//
// 对应关系：Pi 那边是 `.pi/extensions/specrune/index.ts`，OpenCode 那边是
// `.opencode/plugins/specrune.ts`，本文件是 DSH 的等价物。
//
// 宿主不提供「配置一条命令、读它 stdout」的声明式通道（那是 Claude Code 的模型），
// 注入点是一个进程内的对象引用，Go 二进制够不着，所以必须有 JS 中间层去 spawn
// `specrune hook-serve` 把结构化结果取回来。桥接层（分帧、超时、熔断）与
// plugins/opencode/src/plugin.ts 逐字同源。
//
// 与两个宿主的差别在**注入面的形状**：OpenCode 给的是 `ev.system` 与 `ev.messages`
// 两个数组；DSH 给的是两个语义不同的注册点——
//   systemPrompt.section()  稳定段（进 system prompt，前缀缓存友好）
//   systemPrompt.context()  易变段（渲染为「Current runtime context」快照，
//                           语义本来就是逐轮替换）
// 于是 SpecRune 的 stable/volatile 二分在 DSH 上是天然的。
//
// **异步注入的两种姿势，按贡献点类型分。** `section.text` / `context.text` 是同步
// 接口（源码里直接调用，不 await），而注入桥是异步的，所以内容都在 assemble
// waterfall 里 await 完再落：
//   - 稳定段（section）：覆写 `entry.text` 即可。sections 没有 refresh 重读，
//     覆写值在整轮存活。
//   - 易变段（context）：**必须走 `text` 回调 + 缓存**。DSH 的
//     `systemPrompt.refreshContext()` 在每步请求准入前对已注册 context provider
//     重读 text（`resolveContext`），waterfall 对 `entry.text` 的覆写活不过这次
//     重读——静态串（含空串占位）会把覆写值刷掉（历史 bug：逐轮面包屑从未到达
//     模型）。回调纯同步只读缓存，waterfall 算好后写缓存。

import { spawn } from "node:child_process";
import { homedir } from "node:os";
import { existsSync, readFileSync, statSync } from "node:fs";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath, pathToFileURL } from "node:url";

import { isCmdShim, locateSpecruneBinary, specruneSpawnPlan } from "./locate.js";
import { createActiveRepoRecorder } from "./panel_follow.js";

// 二进制定位（locate.js）+ 熔断

// 拉起失败几乎总是环境性的（二进制不在 PATH、权限不足），重试不会变好，而每次重试
// 都在 Agent 的关键路径上。连续 3 次失败冷却 30 秒。
const MAX_SPAWN_FAILURES = 3;
const RETRY_COOLDOWN_MS = 30_000;

// 注入桥：每次调用 popen 一个 `specrune hook-serve` 子进程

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

// 预算放弃专用退出码，镜像 core/internal/cli/hookserve.go 的 hookServeBudgetMissExitCode。
// 超预算时 Go 侧刻意不写响应帧直接退出；宿主若把它混进「桥挂了」就会每轮误报熔断。
const BUDGET_MISS_EXIT_CODE = 3;

// BRIDGE_FALLBACK_MS 是「等不到响应就降级」的兜底，**不是**决定成败的预算。
// 预算档位表只在 Go 侧（cli/hookserve.go 按方法查表）：多个宿主共用同一座桥，预算只能
// 有一个来源。它必须大于桥的最高档（800ms），否则兜底会抢在档位之前把请求掐掉。
const BRIDGE_FALLBACK_MS = 1_500;

// HookBridge 是一次性的注入桥：每次调用 spawn 一个 `specrune hook-serve` 子进程，
// 发一帧、读一帧、随即终止。
//
// 不做常驻：常驻唯一的收益是省掉重复的 BuildSessionContext，而缓存 TTL 1s、每轮只调
// 一次，那个节省从不发生。per-call 之下新进程没有状态。
class HookBridge {
  constructor() {
    this.failures = 0;
    this.cooldownUntil = 0;
    this.lastFailure = "";
  }

  call(method, params, root) {
    if (Date.now() < this.cooldownUntil) {
      return Promise.resolve({ ok: false, reason: "dead", message: this.lastFailure });
    }
    return this.exchange(method, params, root);
  }

  exchange(method, params, root) {
    return new Promise((resolveCall) => {
      let child;
      const viaCmd = isCmdShim(locateSpecruneBinary());
      try {
        // 定位结果可能是 Windows 上的 npm shim（.cmd），Node 不能直接 spawn，
        // 得经 cmd.exe —— 计划由 locate.js 统一给出，与面板/其它宿主同一契约。
        const plan = specruneSpawnPlan(locateSpecruneBinary(), ["hook-serve"]);
        // detached: false —— 父子同生共死，不做后台进程。
        child = spawn(plan.command, plan.args, {
          cwd: root,
          windowsHide: true,
          stdio: ["pipe", "pipe", "ignore"],
          detached: false,
          env: { ...process.env, SPECRUNE_REPO: root },
          ...plan.options,
        });
      } catch (err) {
        this.noteFailure(`启动失败：${err?.message ?? String(err)}`);
        resolveCall({ ok: false, reason: "dead" });
        return;
      }

      // buf 是**这一次调用**的局部累积，不跨调用：进程随调用而生灭。
      let buf = Buffer.alloc(0);
      let settled = false;
      // exitCode 必须显式记：stdout 的 'close' 早于 'exit'，那一刻读 child.exitCode
      // 还是 null，拿不到「Go 侧主动按预算放弃」的 3。
      let exitCode = null;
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
        // .cmd 分支下 child.pid 是 cmd.exe：只 kill 它会留下真正的 CLI 子进程
        // （正是卡死的那个），每轮 hook 就多一个孤儿。超时/异常路径杀整棵树。
        if (viaCmd && (result.reason === "timeout" || result.reason === "dead")) killTree(child);        else {
          try {
            if (child.exitCode === null) child.kill();
          } catch {
            /* 已经死了 */
          }
        }
        resolveCall(result);
      };
      // 超时**必须**计入熔断：这段预算防的是「桥还在但不回话」——卡死、死锁、git
      // 探测挂起。只计 spawn 失败的话，这类卡死每轮都重试、永不冷却。
      const timer = setTimeout(() => {
        this.noteFailure(`超时：${BRIDGE_FALLBACK_MS}ms 内没回话`);
        finish({ ok: false, reason: "timeout" });
      }, BRIDGE_FALLBACK_MS);

      // spawn 失败是异步的：二进制不在 PATH 时若没有 'error' 监听者会变成未捕获异常。
      child.on("error", (err) => {
        this.noteFailure(`启动失败：${err?.message ?? String(err)}`);
        finish({ ok: false, reason: "dead" });
      });
      child.on("exit", (code) => {
        exitCode = code;
      });
      child.stdout?.on("data", (chunk) => {
        buf = Buffer.concat([buf, chunk]);
        const frame = decodeFrame(buf);
        if (frame === undefined) return; // 半截帧，等下一块
        if (frame === null) {
          this.noteFailure("响应流解帧失败");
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
      child.stdout?.on("close", () => {
        if (exitCode === BUDGET_MISS_EXIT_CODE) {
          // Go 侧主动放弃：本轮无答案，但桥是健康的。不计熔断、不告警。
          finish({ ok: false, reason: "budget" });
          return;
        }
        if (exitCode !== null) {
          this.noteFailure(`没有响应帧就退出（exit ${exitCode}）`);
          finish({ ok: false, reason: "dead" });
          return;
        }
        // 'close' 先于 'exit' 的正常情形：给 50ms 等退出码，再定案。
        const settledByExit = () => {
          if (exitCode === BUDGET_MISS_EXIT_CODE) {
            finish({ ok: false, reason: "budget" });
            return;
          }
          this.noteFailure(
            exitCode === null ? "没有响应帧就结束了" : `没有响应帧就退出（exit ${exitCode}）`,
          );
          finish({ ok: false, reason: "dead" });
        };
        const graceTimer = setTimeout(settledByExit, 50);
        child.once("exit", () => {
          clearTimeout(graceTimer);
          settledByExit();
        });
      });

      try {
        // 刻意不带 jsonrpc / token 字段：hook-serve 协议不含这两样。
        // id 恒为 1 —— 每进程只有一个请求，不用于配对。
        child.stdin?.write(encodeFrame({ id: 1, method, params }));
      } catch {
        this.noteFailure("写入请求帧失败（stdin 已关）");
        finish({ ok: false, reason: "dead" });
      }
    });
  }

  // noteFailure 累计失败并决定是否进入冷却。
  //
  // 冷却要**显式告警**而不静默失败：降级还在跑（保留上一轮的块），用户看到的
  // 现象只是「规范好像没生效」，没人知道原因。
  noteFailure(reason) {
    this.failures += 1;
    this.lastFailure = reason;
    if (this.failures < MAX_SPAWN_FAILURES) return;
    this.cooldownUntil = Date.now() + RETRY_COOLDOWN_MS;
    this.failures = 0;
    const binary = locateSpecruneBinary();
    process.stderr.write(
      `[specrune] 警告：注入桥已连续 ${MAX_SPAWN_FAILURES} 次没能应答（本轮原因：${reason}），` +
        `接下来 ${Math.round(RETRY_COOLDOWN_MS / 1000)} 秒内不再重试，规范注入降级。\n` +
        `  排查：① 当前解析到 \`${binary}\`，先确认它能跑（可用 SPECRUNE_BIN 指定绝对路径）；\n` +
        `        ② 手动执行 \`${binary} hook-serve\` 看前台报错；\n` +
        `        ③ 若能启动但经常超时，用 SPECRUNE_PLUGIN_DEBUG=1 看总耗时与预算。\n`,
    );
  }

  noteSuccess() {
    this.failures = 0;
  }
}

// killTree 终止 .cmd 分支的整棵进程树。taskkill /T 才会带走 cmd.exe 拉起的
// 真 CLI；仅 kill cmd.exe 会把它留下。
function killTree(child) {
  const pid = child.pid;
  if (pid === undefined) {
    try {
      child.kill();
    } catch {
      /* 已经死了 */
    }
    return;
  }
  try {
    const killer = spawn("taskkill", ["/pid", String(pid), "/T", "/F"], {
      stdio: "ignore",
      windowsHide: true,
    });
    killer.on("error", () => {
      try {
        child.kill();
      } catch {
        /* 已经死了 */
      }
    });
  } catch {
    try {
      child.kill();
    } catch {
      /* 已经死了 */
    }
  }
}

const bridge = new HookBridge();

// runCliJson 跑一条 specrune 子命令并解析它的单行 JSON 输出。
// 当前没有调用点（派发路径已改走桥），保留是为下一次需要 JSON 子命令时免重写；
// 它同样走 specruneSpawnPlan，别在这里退回裸 spawn。
//
// 与桥分开：桥讲 LSP 帧、只服务两个只读方法；子代理派发走的是普通 CLI 子命令
// （`context compile --json`），stdout 就是 JSON。桥没有鉴权面，而 CLI 有完整的参数与
// 错误语义。
async function runCliJson(args, root, { timeoutMs = 30_000, signal } = {}) {
  const { execFile } = await import("node:child_process");
  const { promisify } = await import("node:util");
  const execFileAsync = promisify(execFile);
  const plan = specruneSpawnPlan(locateSpecruneBinary(), args);
  const { stdout } = await execFileAsync(plan.command, plan.args, {
    cwd: root,
    encoding: "utf8",
    timeout: timeoutMs,
    // .cmd 分支跑的是 cmd.exe：超时只杀 shim，真正的 CLI 子进程会活到自然结束
    // （仅 Windows + SPECRUNE_BIN 指到 shim 时触发，代价是残留一个收尾中的进程）。
    ...plan.options,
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
const INJECTION_SENTINEL = "<!-- specrune-hook-injected -->";

// 派发时记录 childId→role：prepareContinuable 的 request 带 sessionId（即
// childId），子代理首轮 assemble 同进程查表——把角色正文带给主形态注入。
// 替代自造种子（种子格式与宿主 v4 会话校验/渲染器不兼容，见 compileSeed
// 注释）；500 条上限淘汰防长宿主无界增长（旧映射属已结束的子代理）。
const roleByChild = new Map();

// 命令 handler 找技能正文的两处落点：项目共享根，然后全局根。
// 全局根不能省。DSH 只支持 global scope（安装器写死 --scope global，CLI 落在
// `~/.agents/skills`），而 `specrune init` 出来的项目没有 `.agents/`——少了这档，
// /specrune-next 这类共享技能在 DSH 唯一的安装形态下找不到正文。
// 插件自带的 DSH 专属技能（`plugins/<host>/skills/`）不在这里：它们没有斜杠命令，
// 由宿主技能注册表经发现链接加载。
// 导出给回归测试直接断言顺序。
export const skillPaths = (root, skill) => {
  const paths = [join(root, ".agents", "skills", skill, "SKILL.md")];
  const home = homedir();
  if (home) paths.push(join(home, ".agents", "skills", skill, "SKILL.md"));
  return paths;
};


/** 记录 childId→role（导出供 dispatch_role.test.mjs 回归）：派发路径
 * （start 的 run.id 与 prepareContinuable 的 request.sessionId）都经此
 * 写入；500 上限淘汰防长宿主无界增长。 */
/** 工具派发路径的角色传递（导出供 dispatch_role.test.mjs 回归）：把角色
 * 正文前缀进 request.prompt——宿主把 prompt 作为子代理首条 user 消息投递，
 * 时序无关（不依赖子代理启动后的任何回写）。任务上下文仍由主形态注入
 * 的 systemPrompt 通道提供（子代理会话继承 profile 组合）。 */
export const prefixPromptWithRole = (request, role) => {
  const prompt = String(request?.prompt ?? "");
  const prelude = [roleSkillInstruction(role), readAgentBody(role)].filter(Boolean).join("\n\n");
  if (!prelude || !request) return request;
  return { ...request, prompt: `${INJECTION_SENTINEL}\n${prelude}\n\n---\n\n${prompt}` };
};

export const recordRoleForChild = (childId, role) => {
  const key = String(childId || "");
  if (!key) return;
  if (roleByChild.size > 500) roleByChild.delete(roleByChild.keys().next().value);
  roleByChild.set(key, role);
};

const STABLE_SECTION = "specrune:stable";
const VOLATILE_CONTEXT = "specrune:volatile";

const DEBUG = process.env["SPECRUNE_PLUGIN_DEBUG"] === "1";

function debug(msg) {
  if (DEBUG) process.stderr.write(`[specrune] ${msg}\n`);
}

// 仓库根与会话身份

// resolveRepoRoot 从起点目录向上找 `.specrune`。
//
// DSH 的会话工作目录不保证是仓库根（从子目录启动、monorepo），直接把 cwd 当 repoRoot
// 会让注入桥回答「这不是一个 SpecRune 项目」——注入静默消失，症状看起来像桥坏了。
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

/** 项目级禁用判定：与 Go 侧 specrune.ProjectDisabled 同判据。
 *
 * 没有 `.specrune/`（必须是目录）或根目录存在 `.specrune-disabled` 时返回 true。
 * 标记只关闭自动注入与插件能力；显式 CLI 命令不受影响。导出供禁用接线回归测试直接调用。 */
export const projectDisabled = (root) => {
  try {
    if (!statSync(join(root, ".specrune")).isDirectory()) return true;
  } catch {
    return true;
  }
  return existsSync(join(root, ".specrune-disabled"));
};

/**
 * 造一个按会话 cwd 解析仓库根的解析器。
 *
 * 正结果缓存的是「从 cwd 找到的根」，不能把「项目是否启用」一起缓存：会话中途
 * 放上 `.specrune-disabled` 必须立刻停注，删除标记后也必须立刻恢复，两者都不
 * 需要重启宿主。导出供禁用接线回归测试直接调用。
 */
export const createRepoRootResolver = ({ explicitRoot, sessionCwd }) => {
  const rootCache = new Map();
  return (session) => {
    if (explicitRoot && !projectDisabled(explicitRoot)) return explicitRoot;
    const cwd = sessionCwd(session);
    if (!cwd) return undefined;
    const cached = rootCache.get(cwd);
    if (cached !== undefined) {
      if (cached && !projectDisabled(cached)) return cached;
      // 标记可能在会话中途出现：缓存的是根，不是启用状态。
      rootCache.delete(cwd);
      return undefined;
    }
    const found = resolveRepoRoot(cwd);
    // 判据对齐 CLI 侧（context.go）：只看 .specrune 目录会把无 workflow.md 的
    // 配置目录残留误判成项目，家目录会话被灌无关上下文。禁用标记同理——
    // 每轮都查，删除标记后无需重启宿主即可恢复。
    const ok =
      existsSync(join(found, ".specrune", "workflow.md")) && !projectDisabled(found)
        ? found
        : "";
    // 负结果不缓存：会话先于 init 启动时「不是项目」会被记死，init 之后
    // 插件对本会话永远沉默。正结果照旧缓存；负结果每轮多一次 stat，可忽略。
    if (ok) rootCache.set(cwd, ok);
    return ok || undefined;
  };
};

// 插件主体

// ESM 没有 __dirname。代理定义与插件同目录，用 import.meta.url 还原。
const MODULE_DIR = dirname(fileURLToPath(import.meta.url));

// 面板跟随信号（实现见 panel_follow.js）。
const recordActiveRepo = createActiveRepoRecorder(MODULE_DIR, debug);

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

/** 派发时兜底的角色技能加载指令（req:subagents#subagent-skill-loading）。
 * research 没有角色技能，返回空串。 */
function roleSkillInstruction(role) {
  const skill = role === "implement" ? "specrune-before-dev" : role === "check" ? "specrune-review" : "";
  if (!skill) return "";
  return `Before acting, load the \`${skill}\` skill, plus any other skills named in your dispatch prompt. Use your host's skill tool when it has one; otherwise read \`.agents/skills/<name>/SKILL.md\` (project) or \`~/.agents/skills/<name>/SKILL.md\` (global) for each. If any is unavailable, report \`<name> skill unavailable\` and stop.`;
}


// 子代理真正跑起来要用官方的 in-process driver（dsh-subagent-in-process-driver 的
// startInProcessRun）：它构造子 Agent、投递 prompt、返回 {id, result, dispose} 的 run
// ——正是 subagents.start 对 provider.start 的全部要求。
//
// 不能写裸包名 import：本插件在项目目录里，普通 Node 解析走不到 app 的 node_modules。
// 改按 Electron 约定定位 app 目录后用文件 URL import——process.resourcesPath 在标准安装
// 和 ELECTRON_RUN_AS_NODE 子进程里都指向 <app>/Contents/Resources；env 兜底覆盖非标准布局。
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

/** DSH 会话 id 归一（导出供 context_key.test.mjs 回归）：剥 session- 前缀 +
 * 非法字符清洗。Go 侧 SanitizeKey 同款（active.go），两侧必须逐字一致。 */
export const normalizeDshSessionId = (id) =>
  String(id || "").trim().replace(/^session-/, "")
    .replace(/[^A-Za-z0-9._-]+/g, "_").replace(/^[._-]+|[._-]+$/g, "");
export const inject = ["systemPrompt"];

/** 易变段缓存上限：对齐 lastPrompt 的规模惯例（LAST_PROMPT_LIMIT=64）。 */
export const VOLATILE_CACHE_LIMIT = 64;

/**
 * 易变段文本缓存（contextKey → 最新文本），导出供 volatile-context.test.mjs 回归。
 *
 * 为什么需要它：refreshContext 每步重读已注册 provider 的 text，waterfall 的
 * entry.text 覆写存活不了；provider 注册 `text: (ctx) => cache.get(key) ?? ""`，
 * waterfall（异步、唯一写者）把算好的文本写进这里，refresh 重读时才取得回。
 * 键是 contextKeyFor 的会话键——refresh 回调收到的 context 与 assemble waterfall
 * 收到的是同一个 `assembleContextFor(agent)` 产物（`{ agent, scope, signal }`），
 * 两侧 `agent.session.id` 一致，不会串台。空文本删键：桥本轮没返回内容时 refresh
 * 渲染为空，而不是复用上一轮的旧面包屑。
 *
 * @param {number} limit 缓存键数上限，FIFO 淘汰。
 */
export const createVolatileCache = (limit = VOLATILE_CACHE_LIMIT) => {
  const map = new Map();
  return {
    get: (key) => map.get(key),
    /** @param {string} key 会话键；@param {string} text 最新易变段文本，空串删键。 */
    set(key, text) {
      if (!text) {
        map.delete(key);
        return;
      }
      if (!map.has(key) && map.size >= limit) {
        map.delete(map.keys().next().value);
      }
      map.set(key, text);
    },
  };
};

export function apply(ctx, config) {
  // **仓库根不能在这里定死。** apply 在宿主启动时跑一次，那时的 process.cwd() 是宿主
  // 进程自己的目录，不是会话的工作目录——resolveRepoRoot 会一路向上找不到 .specrune，
  // 退化成「注入到 home 的 AGENTS.md」。
  //
  // 正确来源是**会话自己的 cwd**：`agent.session.header.cwd`。所以仓库根推迟到 assemble
  // 时按会话解析并缓存——同一会话每轮都解析一遍是白付 stat 成本。
  const explicitRoot = config?.cwd ? resolveRepoRoot(config.cwd) : undefined;

  /** 会话的当前目录：header 优先，回退顶层字段（宿主按版本填不同位置）。 */
  const sessionCwd = (session) => session?.header?.cwd || session?.cwd;

  // 解析不出 .specrune 或项目已禁用时返回 undefined（不注入）。
  const repoRootFor = createRepoRootResolver({ explicitRoot, sessionCwd });

  // 会话键。真实身份来自 assemble 上下文的 `context.agent.session.id`（DSH 的 session id
  // 形如 `session-<uuid>`，即 ~/.dsh/sessions/<cwd>/ 下的目录名）。
  //
  // 键格式必须与 Go 侧 contextKeyFor 的产物逐字一致，否则 `task start` 写的会话文件与
  // 注入读的对不上——症状是「任务明明起了，注入却说没有活跃任务」。Go 侧规则
  // （active.go）：`<platform>_<SanitizeKey(value)>`，把非 [A-Za-z0-9._-] 的字符换成 `_`。
  // session id 只含字母数字与连字符，所以 sanitize 是恒等变换。
  //
  // 环境变量只作兜底：DSH 不保证把 session id 导出给插件进程。两者都没有时退化为进程级
  // 键并**明确告警**——多会话并行时进程级键会把两个会话认成同一个（静默错绑比降级更危险）。
  // 归一导出（context_key.test.mjs 覆盖）：env 兜底与显式 id 走同一逻辑
  // （review 指出旧宿主 env 带 session- 前缀时，不归一会双键漂移）。
  const contextKeyFor = (sessionId) => {
    const id = String(sessionId || "").trim();
    // 前缀归一：新宿主 env 的 DSH_SESSION_ID 是裸 uuid，旧版带 session- 前缀，
    // assemble 侧 session.id 恒带前缀——两种形态必须归一到同一个键，否则
    // task start（env 侧）与注入/派发编译（assemble 侧）互指不上。Go 侧
    // SanitizeKey 同步剥（active.go）。
    if (id) return `dsh_${normalizeDshSessionId(id)}`;
    const fromEnv = (process.env["DSH_SESSION_ID"] || "").trim();
    if (fromEnv) return `dsh_${normalizeDshSessionId(fromEnv)}`;
    return `dsh_process_${process.pid}`;
  };
  let warnedDegraded = false;

  // prompt 暂存：workflow.state 的跳过关键字判定需要「本轮用户说了什么」
  // （prompt_injection.skip_keyword——命中关键字的轮次不注面包屑）。
  //
  // 挂点必须是 `agent/inbox/claimed`（claim 时、assemble **之前**逐条发出）——不能挂
  // agent/pre-step：DSH 的顺序是 claim → systemPrompt.assemble → pre-step，pre-step 写、
  // assemble 读就是慢一拍：每轮第 1 步（skip_keyword 最该生效的那步）拿到的是上一轮的
  // prompt。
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

  // 微缓存：repoRoot → 最近一次成功的稳定段。桥 timeout/dead 时复用——稳定段逐字节
  // 相同，旧值就是对值；error（协议/数据错）不复用，避免把坏数据钉死。
  const stableCache = new Map();

  // 降级告警（req:architecture#bridge-degradation-contract「降级必须留日志」）：debug() 要
  // SPECRUNE_PLUGIN_DEBUG=1 才可见，桥持续挂掉时用户只看到「规范好像没生效」。按 reason
  // 去重，一次性 stderr。
  const warnedBridgeDown = new Set();
  const warnOnceBridgeDown = (reason, message) => {
    if (warnedBridgeDown.has(reason)) return;
    warnedBridgeDown.add(reason);
    process.stderr.write(
      `[specrune] 警告：注入桥不可用（${reason}${message ? `：${message}` : ""}）——` +
        `稳定段降级为${stableCache.size > 0 ? "微缓存" : "跳过"}，恢复后自动回归。\n`,
    );
  };

  // 稳定段仍是同步占位 + waterfall 覆写（sections 无 refresh 重读，覆写存活）。
  const disposeStable = ctx.systemPrompt.section({
    name: STABLE_SECTION,
    order: ctx.systemPrompt.getSectionOrder("FILE_REFERENCE"),
    interpolate: false,
    text: "",
  });
  // 易变段必须走 text 回调：refreshContext 每步重读已注册 provider 的 text，静态串
  // 占位会把 waterfall 覆写刷掉。回调纯同步只读 volatileCache（无 IO、无缓存时返回
  // 空串——首次 assemble 前 DSH 就会调它）；真正的内容由下面的 assemble waterfall
  // 算好写入缓存。回调收到的 context 即 assembleContextFor(agent) 产物，取
  // agent.session.id 推导的键与 waterfall 侧逐字一致。
  const volatileCache = createVolatileCache();
  const disposeVolatile = ctx.systemPrompt.context({
    name: VOLATILE_CONTEXT,
    order: ctx.systemPrompt.getContextOrder("SUBAGENT_DELEGATION"),
    interpolate: false,
    text: (c) => volatileCache.get(contextKeyFor(c?.agent?.session?.id)) ?? "",
  });

  // 逐轮注入。prepend: true 让本监听器先于下游跑，拿到 `next()` 之后的最终 assembly
  // 再覆写自己那两个贡献点的文本。
  //
  // 与 opencode 侧的关键差别：那里易变段必须**无条件每轮投递**（ev.messages 不进持久
  // 历史）；DSH 的 context 快照本来就是逐轮整体替换的，所以这里不需要那套论证。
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

      // 仓库根按**本会话的 cwd** 解析（apply 时的 process.cwd() 是宿主目录，不是会话目录）。
      // 解析不出 .specrune 就不注入——在非 SpecRune 项目里硬注入一段无关上下文，比不注入更糟。
      const root = repoRootFor(session);
      if (root === undefined) {
        debug(`会话 ${sessionId || "(无 id)"} 的 cwd 不是 SpecRune 项目，跳过注入`);
        return result;
      }
      // 面板跟随信号（last-write-wins）；子代理不记，它跟父会话的 cwd。
      if (session?.header?.origin !== "subagent") {
        recordActiveRepo(root);
      }

      // 子代理判定（对齐 opencode 的 parentID 判定，req:injection-runtime#workflow-state-decision）：
      // 真子代理的 header 带 origin:"subagent"，模型切换分叉的延续会话没有该字段；
      // delegationDepth>0 作补充判据——持久化恢复等边缘路径可能只带这一个字段。判定成立时
      // workflow.state 带 role:"subagent"，Go 侧对无指针的子代理渲染 delegated 面包屑。
      // 稳定段与易变段照注——git/任务状态对子代理同样有用。
      const isSubagent =
        session?.header?.origin === "subagent" ||
        (session?.header?.delegationDepth ?? 0) > 0;

      // 子代理角色正文：查 childId→role 映射（prepareContinuable 写入），
      // 命中则在稳定段头部附该角色的代理正文——替代种子通道（种子里的
      // 角色正文随种子废弃）。未命中（generic subagent 等其他派发）不附。
      let rolePrelude = "";
      if (isSubagent) {
        const role = roleByChild.get(String(sessionId || ""));
        if (role) {
          const prelude = [roleSkillInstruction(role), readAgentBody(role)].filter(Boolean).join("\n\n");
          if (prelude) rolePrelude = `${INJECTION_SENTINEL}\n${prelude}\n\n---\n\n`;
        }
      }

      // 桥是 per-call 的一次性进程，两次调用各起一个。session.context 用 mode=split 一次
      // 拿两段——刻意不分两次调，因为 BuildSessionContext 每次都要跑 git。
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
        if (entry) entry.text = rolePrelude
          ? `${rolePrelude}${INJECTION_SENTINEL}\n${stable}`
          : `${INJECTION_SENTINEL}\n${stable}`;
        debug(`注入 STABLE ${Buffer.byteLength(stable, "utf8")} 字节`);
      } else if (splitRes.ok) {
        debug("跳过 STABLE：注入桥返回空段");
      } else if (splitRes.reason !== "error") {
        // 预算放弃不是「桥挂了」：本轮无答案但桥健康，下一轮照旧，不该喊狼来了。
        if (splitRes.reason !== "budget") {
          warnOnceBridgeDown(splitRes.reason, splitRes.message);
        }
        const cached = stableCache.get(root);
        if (cached) {
          const entry = result.sections.find((s) => s.name === STABLE_SECTION);
          if (entry) entry.text = rolePrelude
            ? `${rolePrelude}${INJECTION_SENTINEL}\n${cached}`
            : `${INJECTION_SENTINEL}\n${cached}`;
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
      const volatileText = volatile ? `${INJECTION_SENTINEL}\n${volatile}` : "";
      // 写缓存（空段删键）——refreshContext 重读 provider 时靠它取回最新文本；
      // entry.text 覆写保留，waterfall 路径（assemble 当轮）仍以它为准。
      volatileCache.set(contextKey, volatileText);
      if (volatileText) {
        const entry = result.contexts.find((c) => c.name === VOLATILE_CONTEXT);
        if (entry) entry.text = volatileText;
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

  // 子代理派发
  //
  // DSH 的子代理是「provider 注册制」。关键机关在 dsh-subagent 的 startActivation：
  //
  //   return provider.prepareContinuable === void 0
  //     ? manager.startExternal(spec)    // 走 provider.start()，返回 run handle
  //     : manager.startLocal(spec);      // 走 agents.create + applyChildComposition
  //
  // **实现了 prepareContinuable 就是「本地 provider」**，DSH 会自己构造子 agent、跑它、
  // 等它结束、抓结论——递归闸门、深度预算、工具过滤、persona、会话持久化全由 DSH 负责。
  // SpecRune 只负责在派发前把 curated context 塞进子代理看得到的地方。
  //
  // 反过来说，**实现 start() 是错的路**：那是「外部后端」契约，provider 得自己起子会话
  // 并返回 run handle；那样写只能把 prompt 原样当结论返回——子代理根本没跑。
  //
  // 为什么是三个 provider，而不是一个：
  //
  // 角色必须能精确指定。DSH 把「选哪个 provider」放在**配置**里（dsh-tool-subagent 的
  // Config.provider 是必填字符串），工具参数里没有角色位，prepareContinuable 的 request
  // 也拿不到 agentType。所以一个 provider 只能是一个角色——三个角色就是三个 provider，
  // 各由 profile 里一个 dsh-tool-subagent 实例挂载（toolName 各异）。
  //
  // 三条备选路都不如这条：
  //   · 插件自己注册一个派发工具——要自带 output{schema,render}，且 tools.insert
  //     遇重名**直接抛异常**，会连累整个插件加载；更糟的是绕过 dsh-tool-subagent 的
  //     maxDepth/maxActiveSubagents 递归闸门。
  //   · 从活跃任务推断角色——任务决定「哪个任务的上下文」，不决定「什么
  //     角色」；同一任务下三个角色编译出的上下文完全不同，推不出来。
  //   · 从 prompt 前缀解析角色——把自然语言解析塞进本该结构化的接缝，
  //     模型不遵守时静默走默认。
  //
  // 用 ctx.inject 而不是写进 inject 数组：`inject` 声明的服务**缺失就整个插件不激活**，
  // 而子代理只是可选能力——没有 dsh-tool-subagent 的部署里注入照常该工作。ctx.inject 的
  // 语义是「服务出现时执行、消失时回滚」。
  const SPECRUNE_ROLES = ["implement", "check", "research"];

  /**
   * 读一份代理定义的正文（frontmatter 之后的部分）。
   *
   * DSH **没有**代理定义目录扫描机制——全仓只有 `.dsh/skills` 被扫，没有 `.dsh/agents`。
   * 所以这个文件不会被宿主自动加载，得我们自己读。
   *
   * 正文用 Pi 版而非 Claude 版：Claude 版写的是「你的上下文没有预加载，自己去跑
   * specrune context compile」——那是**拉模式**。DSH 走**推模式**（seed 已把上下文送达），
   * 与 Pi/OpenCode 同构，所以取它们的正文。
   *
   * @returns 正文；文件不存在或读不出时返回 null（调用方据此报错）。
   */

  /**
   * 造一个角色 provider。
   *
   * 三个 provider 只差 `role` 这一个值，其余逻辑（编译、组种子、报错）完全一样——
   * 所以是工厂，不是三份复制。
   */
  const makeRoleProvider = (role) => {
    const provider = ({
    name: `specrune-${role}`,
    // 不继承父上下文：SpecRune 的设计前提是子代理拿**编译过的**任务上下文，而不是父
    // 会话的全部历史（req:injection-chain#subagent-dispatch）。父上下文由 seed 显式注入。
    inheritsParentContext: false,
    // 本地 provider 的能力位全开：DSH 的本地运行时（startLocal）真的实现了这些——它自己
    // 构造子 agent，能执行 depthLimit、挂 outputSchema 的 scoped runtime、经
    // applyChildComposition 做 toolFilter/persona。声明 false 会让带这些参数的请求被提前
    // 拒绝（assertCapabilities）。
    capabilities: {
      agentOptions: true,
      outputSchema: true,
      depthLimit: true,
      toolFilter: true,
      persona: true,
    },

    /**
     * 无种子——对齐官方 subagent-spawn-in-process（"a spawned child starts
     * fresh, so it contributes no seed"）。子代理会话由宿主全权构造
     * （descriptor + turn 账本 + system + user），天然符合 v4 会话格式。
     *
     * 此前的自造种子（user 首条 + 自带 end-seed）不符合 v4 校验的三层要求
     * （system 首条 protected head / turn 账本 / inherited 标记），子代理
     * 历史会话加载全部报 corrupt；补全格式后又撞宿主渲染器崩溃（种子区
     * turn 事件）。角色正文与任务上下文改走主形态注入的 systemPrompt 通道
     * （见 apply 的 isSubagent 分支与 roleByChild）。
     */
    async compileSeed() {
      return {};
    },

    /**
     * 工具派发路径（dsh-tool-subagent → manager.start → provider.start）。
     *
     * manager.start 直接调 provider.start，没有 start 就是 TypeError。这里对齐官方 spawn
     * provider 的做法：编译种子后委托 startInProcessRun，由它构造子 Agent、投递 prompt、
     * 返回 {id, localAgent, result, dispose} 的 run。
     */
    async start(request) {
      const startInProcessRun = await loadSubagentDriver();
      const { seed } = await provider.compileSeed(request);
      // 工具派发路径的角色传递（二轮 review：映射回写有启动竞态——
      // startInProcessRun 返回前子代理可能已进首轮 assemble，run.id 回写
      // 晚于注入）。本路径 request 无预分配 childId（宿主 spec 的 childId
      // 仅 continuable 续聊携带），映射无法前置——改走 prompt 前缀：
      // 在调 driver 前变换 request.prompt，角色正文随宿主投递的首条
      // user 消息进入子代理，时序无关。
      request = prefixPromptWithRole(request, role);
      return startInProcessRun(request, { seed });
    },

    /**
     * continuable 路径（fork / agent-team）：只交种子，子会话由 DSH 的 startContinuable
     * 物化并另行投递 prompt。
     */
    async prepareContinuable(request) {
      // continuable 路径的 childId 在 request.sessionId（manager 预分配）。
      recordRoleForChild(request?.sessionId, role);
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

  // / 菜单里的三个工作流入口
  //
  // dsh-commands 的返回值只进 UI 流程节点，不产生模型消息；但 handler 拿到的
  // invocation.agent 自带 followup()——入 next-turn inbox 并唤醒回合。这里用它把技能正文
  // 投为 user message，让命令执行与「正文即 prompt」的原版语义一致：菜单选中或直接输入
  // /specrune-next → 正文注入 → 模型按路由表行动。
  //
  // 与技能手势不冲突：命令先拦截该行，手势只在未命中命令时兜底。正文的查找顺序见
  // readSkillBody——项目 .agents/skills 优先，全局 ~/.agents/skills 兜底。
  //
  // 已知代价：followup 是宿主内部 API，绕过附件准入链——本命令只投纯文本正文，无可准入
  // 内容；宿主升级若改此 API，症状是命令返回成功但模型无反应。
  const SPECRUNE_COMMANDS = [
    {
      name: "specrune-start",
      description: "Start a SpecRune session — load context, pick or resume a task",
      skill: "specrune-next",
    },
    {
      name: "specrune-next",
      description: "Pick up the bound task at the right workflow step",
      skill: "specrune-next",
    },
    {
      name: "specrune-finish-work",
      description: "Wrap up — spec update, commit check, archive, session record",
      skill: "specrune-finish-work",
    },
  ];

  /** 读技能正文（去 frontmatter）；按 skillPaths 的顺序找，两处都没有返回 null。 */
  const readSkillBody = (root, skill) => {
    const file = skillPaths(root, skill).find((path) => existsSync(path));
    if (file === undefined) return null;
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
            const session = agent?.session;
            const root = repoRootFor(session);
            const body = root === undefined ? null : readSkillBody(root, cmd.skill || cmd.name);
            if (body === null) {
              // 两种失败分开说：没项目要查目录，有项目缺文件要查文件。
              // 合成一句「需要 SpecRune 项目」会让第二种情况去查错方向。
              const cwd = sessionCwd(session);
              return {
                kind: "error",
                text:
                  root === undefined
                    ? `specrune: /${cmd.name} 需要 SpecRune 项目——` +
                      `会话目录 ${cwd ?? "(未知)"} 向上找不到 .specrune/workflow.md。`
                    : `specrune: /${cmd.name} 找不到技能正文——两处都不存在或缺 frontmatter：` +
                      skillPaths(root, cmd.skill || cmd.name).join("、"),
              };
            }
            agent.followup({
              id: `specrune-cmd-${cmd.name}-${Date.now().toString(36)}`,
              role: "user",
              content: [{ type: "text", text: body }],
              // source 与技能手势注入的同形（skill-invocation），下游工具能把它识别为
              // 指令注入而非用户原话。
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
