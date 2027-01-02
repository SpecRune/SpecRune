// SpecRune 的 DeepSeek Harness (Cordis) 宿主插件。

import { spawn, spawnSync } from "node:child_process";
import { homedir } from "node:os";
import { existsSync, readFileSync, statSync } from "node:fs";
import { createRequire } from "node:module";
import { dirname, isAbsolute, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

import { isCmdShim, locateSpecruneBinary, specruneSpawnPlan } from "./locate.js";
import { quarantineLegacy } from "./quarantine.mjs";
import { dshHome } from "./state-dir.mjs";

// 拉起失败几乎总是环境性的（二进制不在 PATH、权限不足），重试不会变好，而每次重试
// 都在 Agent 的关键路径上。
const MAX_SPAWN_FAILURES = 3;
const RETRY_COOLDOWN_MS = 30_000;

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
const SKILLS_INSTALL_TIMEOUT_MS = 20_000;

// HookBridge 是一次性的注入桥：每次调用 spawn 一个 `specrune hook-serve` 子进程，
// 发一帧、读一帧、随即终止。
//
// 不做常驻：常驻唯一的收益是省掉重复的 BuildSessionContext，而缓存 TTL 1s，
// 那个节省从不发生。per-call 之下新进程没有状态。
export class HookBridge {
  constructor({
    spawnImpl = spawn,
    locate = locateSpecruneBinary,
    fallbackMs = BRIDGE_FALLBACK_MS,
    warning = (text) => process.stderr.write(text),
    now = () => Date.now(),
  } = {}) {
    this.failures = 0;
    this.cooldownUntil = 0;
    this.lastFailure = "";
    this.spawnImpl = spawnImpl;
    this.locate = locate;
    this.fallbackMs = fallbackMs;
    this.warning = warning;
    this.now = now;
  }

  call(method, params, root) {
    if (this.now() < this.cooldownUntil) {
      return Promise.resolve({ ok: false, reason: "dead", message: this.lastFailure });
    }
    return this.exchange(method, params, root);
  }

  exchange(method, params, root) {
    return new Promise((resolveCall) => {
      let child;
      const binary = this.locate();
      const viaCmd = isCmdShim(binary);
      try {
        // 定位结果可能是 Windows 上的 npm shim（.cmd），Node 不能直接 spawn，
        // 得经 cmd.exe，启动参数由 locate.js 统一给出。
        const plan = specruneSpawnPlan(binary, ["hook-serve"]);
        // detached: false —— 父子同生共死，不做后台进程。
        child = this.spawnImpl(plan.command, plan.args, {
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
        if (viaCmd && (result.reason === "timeout" || result.reason === "dead")) killTree(child);
        else {
          try {
            if (child.exitCode === null) child.kill();
          } catch {
            /* 已经死了 */
          }
        }
        resolveCall(result);
      };
      // 所有异步失败入口都经过这里：finish 只能定案一次，已定案的流关闭/迟到事件
      // 不能再增加连续失败计数。
      const fail = (message, result) => {
        if (settled) return;
        this.noteFailure(message);
        finish(result);
      };
      // 超时**必须**计入熔断：这段预算防的是「桥还在但不回话」——卡死、死锁、git
      // 探测挂起。只计 spawn 失败的话，这类卡死每轮都重试、永不冷却。
      const timer = setTimeout(() => {
        fail(`超时：${this.fallbackMs}ms 内没回话`, { ok: false, reason: "timeout" });
      }, this.fallbackMs);

      // spawn 失败是异步的：二进制不在 PATH 时若没有 'error' 监听者会变成未捕获异常。
      child.on("error", (err) => {
        fail(`启动失败：${err?.message ?? String(err)}`, { ok: false, reason: "dead" });
      });
      child.stdin?.on?.("error", () => fail("写入请求帧失败", { ok: false, reason: "dead" }));
      child.on("exit", (code) => {
        exitCode = code;
      });
      child.stdout?.on("data", (chunk) => {
        if (settled) return;
        buf = Buffer.concat([buf, chunk]);
        const frame = decodeFrame(buf);
        if (frame === undefined) return; // 半截帧，等下一块
        if (frame === null) {
          fail("响应流解帧失败", { ok: false, reason: "dead" });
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
        // 成功、解帧错误或超时已经由 finish 定案；随后收流只是正常清理，
        // 不能再记一次失败（否则成功清零后 close 又把计数加回来）。
        if (settled) return;
        if (exitCode === BUDGET_MISS_EXIT_CODE) {
          // Go 侧主动放弃：本轮无答案，但桥是健康的。不计熔断、不告警。
          finish({ ok: false, reason: "budget" });
          return;
        }
        if (exitCode !== null) {
          fail(`没有响应帧就退出（exit ${exitCode}）`, { ok: false, reason: "dead" });
          return;
        }
        // 'close' 先于 'exit' 的正常情形：给 50ms 等退出码，再定案。
        let waited = false;
        const settledByExit = () => {
          if (settled) return;
          if (exitCode === BUDGET_MISS_EXIT_CODE) {
            finish({ ok: false, reason: "budget" });
            return;
          }
          fail(
            exitCode === null ? "没有响应帧就结束了" : `没有响应帧就退出（exit ${exitCode}）`,
            { ok: false, reason: "dead" },
          );
        };
        const graceTimer = setTimeout(() => {
          waited = true;
          settledByExit();
        }, 50);
        graceTimer.unref?.();
        child.once("exit", () => {
          if (waited) return;
          clearTimeout(graceTimer);
          settledByExit();
        });
      });

      try {
        // 刻意不带 jsonrpc / token 字段：hook-serve 协议不含这两样。
        // id 恒为 1 —— 每进程只有一个请求，不用于配对。
        child.stdin?.write(encodeFrame({ id: 1, method, params }));
      } catch {
        fail("写入请求帧失败（stdin 已关）", { ok: false, reason: "dead" });
      }
    });
  }

  // 冷却要**显式告警**而不静默失败：降级还在跑（保留上一轮的块），用户看到的
  // 现象只是「规范好像没生效」，没人知道原因。
  noteFailure(reason) {
    this.failures += 1;
    this.lastFailure = reason;
    if (this.failures < MAX_SPAWN_FAILURES) return;
    this.cooldownUntil = this.now() + RETRY_COOLDOWN_MS;
    this.failures = 0;
    const binary = this.locate();
    this.warning(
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

// taskkill /T 才会带走 cmd.exe 拉起的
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

// 当前没有调用点，保留是为下一次需要 JSON 子命令时免重写；
// 它同样走 specruneSpawnPlan，别在这里退回裸 spawn。
//
// 与桥分开：桥讲 LSP 帧、服务上下文与可选回执；
// 桥没有鉴权面，而 CLI 有完整的参数与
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

// 命令 handler 按 DSH 发现顺序找技能正文：项目 .dsh/skills、项目共享 .agents/skills、
// 用户 DSH 原生 skills，最后是旧用户 .agents/skills 兼容兜底。
// 插件自带的 DSH 专属技能（`plugins/<host>/skills/`）不在这里：它们没有斜杠命令，
// 由 apply 内的 ctx.skills.register 交给宿主技能注册表。
// 导出给回归测试直接断言顺序。
export const skillPaths = (root, skill) => {
  const paths = [
    join(root, ".dsh", "skills", skill, "SKILL.md"),
    join(root, ".agents", "skills", skill, "SKILL.md"),
  ];
  const dsh = dshHome();
  if (dsh) paths.push(join(dsh, "skills", skill, "SKILL.md"));
  const home = homedir();
  if (home) paths.push(join(home, ".agents", "skills", skill, "SKILL.md"));
  return paths;
};

const STABLE_SECTION = "specrune:stable";
const VOLATILE_CONTEXT = "specrune:volatile";

// 子代理角色正文的 section 名。按子代理自己的 ctx 注册，只影响该子代理。
const ROLE_SECTION = "specrune:role";

// 易变段在运行时快照里的位置：必须是最后一位。
//
// DSH 的具名位置表（CONTEXT_ORDERS）最大是 WEB_SURFACE:210，没有「末尾」这个名字；
// 挂着具名位置只是碰巧靠后，DSH 将来新增更靠后的名字就会越过它。context.order 接受
// 任意 finite number 并按升序排列，MAX_SAFE_INTEGER 是所有 finite 位置的上界。
// 易变段一旦排在前缀中间，GIT STATUS 每轮都变会让其后的全部内容重算——实测 29 万
// token 的会话改一个字符即全量重算（111 秒），移到末尾后复用率 98.5%。
const VOLATILE_CONTEXT_ORDER = Number.MAX_SAFE_INTEGER;

const DEBUG = process.env["SPECRUNE_PLUGIN_DEBUG"] === "1";

function debug(msg) {
  if (DEBUG) process.stderr.write(`[specrune] ${msg}\n`);
}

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
    // 只看 .specrune 目录会把无 workflow.md 的
    // 配置目录残留误判成项目，家目录会话被灌无关上下文。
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

// ESM 没有 __dirname。代理定义、技能正文与插件同包，用 import.meta.url 还原。
const MODULE_DIR = dirname(fileURLToPath(import.meta.url));

// 包根：标准安装后插件从 profile 的 node_modules 加载，本文件在包根下；
// link/开发态直接跑源码目录时也一样。子路径导出在 asar 感知的模块系统里
// resolve 会抛 "Invalid URL"，所以失败就退回模块目录，不把它当致命错误。
function packageDir() {
  try {
    return dirname(createRequire(import.meta.url).resolve("specrune-dsh-host/package.json"));
  } catch {
    return MODULE_DIR;
  }
}

/**
 * 读一份代理定义的正文（frontmatter 之后的部分）。
 *
 * DSH **没有**代理定义目录扫描机制——全仓只有 `.dsh/skills` 被扫，没有 `.dsh/agents`。
 * 所以这个文件不会被宿主自动加载，得我们自己读。
 *
 * @returns 正文；文件不存在或读不出时返回 null。
 */
function readAgentBody(role) {
  try {
    const raw = readFileSync(join(packageDir(), "agents", `specrune-${role}.md`), "utf8");
    // frontmatter 以两行 `---` 包夹；正文是第二个 `---` 之后的部分。
    const parts = raw.split(/^---\s*$/m);
    const body = (parts.length >= 3 ? parts.slice(2).join("---") : raw).trim();
    return body || null;
  } catch {
    return null;
  }
}

/** 派发时兜底的角色技能加载指令。
 * research 没有角色技能，返回空串。 */
export function roleSkillInstruction(role) {
  const skill = role === "implement" ? "specrune-before-dev" : role === "check" ? "specrune-review" : "";
  if (!skill) return "";
  const dsh = dshHome();
  const native = dsh ? join(dsh, "skills", "<name>", "SKILL.md") : "$DSH_HOME/skills/<name>/SKILL.md";
  const home = homedir();
  const legacy = home ? join(home, ".agents", "skills", "<name>", "SKILL.md") : "~/.agents/skills/<name>/SKILL.md";
  return `Before acting, load the \`${skill}\` skill, plus any other skills named in your dispatch prompt. Use your host's skill tool when it has one; otherwise read \`.agents/skills/<name>/SKILL.md\` (project), \`${native}\` (DSH global), or \`${legacy}\` (legacy global fallback) for each. If any is unavailable, report \`<name> skill unavailable\` and stop.`;
}

/** 角色正文 = 技能加载兜底 + 代理定义正文。两者都缺时返回空串。 */
function roleText(role) {
  return [roleSkillInstruction(role), readAgentBody(role)].filter(Boolean).join("\n\n");
}

/** provider 名 → 角色名。非本插件的 provider 返回空串。 */
const roleOfProvider = (provider) => {
  const name = String(provider || "").trim();
  const prefix = "specrune-";
  if (!name.startsWith(prefix)) return "";
  const role = name.slice(prefix.length);
  return ["implement", "check", "research"].includes(role) ? role : "";
};

/** 读技能正文与 frontmatter 里的 description；缺文件时返回 null。 */
function readBundledSkill(name) {
  const dir = join(packageDir(), "skills", name);
  let raw;
  try {
    raw = readFileSync(join(dir, "SKILL.md"), "utf8");
  } catch {
    return null;
  }
  const parts = raw.split(/^---\s*$/m);
  const front = parts.length >= 3 ? parts[1] : "";
  const line = /^description:\s*(.+)$/m.exec(front)?.[1] ?? "";
  const description = line.trim().replace(/^["']|["']$/g, "").trim();
  if (!description) return null;
  return { content: raw, description, dir };
}

export const name = "specrune";

/** DSH 会话 id 归一（导出供 context_key.test.mjs 回归）：剥 session- 前缀 +
 * 非法字符清洗。Go 侧 SanitizeKey 同款（active.go），两侧必须逐字一致。 */
export const normalizeDshSessionId = (id) =>
  String(id || "").trim().replace(/^session-/, "")
    .replace(/[^A-Za-z0-9._-]+/g, "_").replace(/^[._-]+|[._-]+$/g, "");
export const inject = ["systemPrompt"];

/** 提示和易变段共用的会话缓存上限。 */
export const VOLATILE_CACHE_LIMIT = 64;

/**
 * 按会话保存本轮提示和最新易变段。空值删键，导出供 volatile-context.test.mjs 回归。
 *
 * @param {number} limit 缓存键数上限，FIFO 淘汰。
 */
export const createVolatileCache = (limit = VOLATILE_CACHE_LIMIT) => {
  const map = new Map();
  return {
    get: (key) => map.get(key),
    set(key, value) {
      if (!value) {
        map.delete(key);
        return;
      }
      if (!map.has(key) && map.size >= limit) {
        map.delete(map.keys().next().value);
      }
      map.set(key, value);
    },
  };
};

export function installSharedSkills({
  locate = locateSpecruneBinary,
  spawnSyncImpl = spawnSync,
  env = process.env,
  warn = (text) => process.stderr.write(`${text}\n`),
  info = () => {},
} = {}) {
  const binary = locate();
  const args = ["skills", "install", "--adapter", "dsh", "--scope", "global", "--json"];
  const home = dshHome();
  if (home) args.push("--skills-dir", join(home, "skills"));
  const plan = specruneSpawnPlan(binary, args);
  const manual = `\`${binary} skills install --adapter dsh --scope global\``;
  const fail = (reason, detail) => {
    warn(
      `[specrune] 警告：自动安装共享技能失败（${detail}）——共享技能与 /specrune-* 命令可能不可用。` +
        `可手动运行 ${manual} 排查。`,
    );
    return { ok: false, reason, message: detail };
  };
  let res;
  try {
    res = spawnSyncImpl(plan.command, plan.args, {
      cwd: homedir() || process.cwd(),
      env,
      encoding: "utf8",
      windowsHide: true,
      timeout: SKILLS_INSTALL_TIMEOUT_MS,
      maxBuffer: 8 * 1024 * 1024,
      ...plan.options,
    });
  } catch (err) {
    return fail("spawn", err?.message ?? String(err));
  }
  if (res?.error) return fail("spawn", res.error.message ?? String(res.error));
  if (res?.status !== 0) {
    const detail = (res?.stderr || "").trim();
    return fail("exit", `exit ${res?.status ?? "?"}${detail ? `：${detail}` : ""}`);
  }
  let result;
  try {
    result = JSON.parse(res.stdout || "");
  } catch {
    return fail("parse", "skills install 的输出不是合法 JSON");
  }
  for (const warning of Array.isArray(result?.warnings) ? result.warnings : []) {
    warn(`[specrune] 技能安装提示：${warning}`);
  }
  const created = result?.created?.length ?? 0;
  const updated = result?.updated?.length ?? 0;
  const refreshed = result?.refreshed?.length ?? 0;
  if (created + updated + refreshed > 0) {
    info(`[specrune] 已自动安装共享技能（新增 ${created}、更新 ${updated}、刷新 ${refreshed}）`);
  }
  return { ok: true, result };
}

export function apply(ctx, config) {
  // 旧安装隔离：0.2.0 及更早把包副本写进 <DSH_HOME>/specrune，那份代码已不被任何
  // loader 行引用。首启把它移进 backup-<时间戳>/，state/ 原地留给新状态目录。
  // 失败只记日志：隔离是清理，不是插件能不能跑的前提。
  try {
    const mode = ["auto", "off", "dry-run"].includes(config?.quarantineLegacy)
      ? config.quarantineLegacy
      : "auto";
    const log = (msg) => {
      if (ctx.logger?.info) ctx.logger.info(`specrune: ${msg}`);
      else debug(msg);
    };
    quarantineLegacy({ mode, log });
  } catch (err) {
    ctx.logger?.warn?.(`specrune: 旧安装隔离失败：${err?.message || err}`);
  }

  if (config?.autoInstallSkills !== false) {
    try {
      installSharedSkills({
        warn: (text) => {
          if (typeof ctx.logger?.warn === "function") ctx.logger.warn(text);
          else process.stderr.write(`${text}\n`);
        },
        info: (text) => {
          if (typeof ctx.logger?.info === "function") ctx.logger.info(text);
          else debug(text);
        },
      });
    } catch (err) {
      ctx.logger?.warn?.(`specrune: 自动安装共享技能失败：${err?.message || err}`);
    }
  }

  // **仓库根不能在这里定死。** apply 在宿主启动时跑一次，那时的 process.cwd() 是宿主
  // 进程自己的目录，不是会话的工作目录——resolveRepoRoot 会一路向上找不到 .specrune。
  //
  // 正确来源是**会话自己的 cwd**：`agent.session.header.cwd`。所以仓库根推迟到 assemble
  // 时按会话解析并缓存——同一会话每轮都解析一遍是白付 stat 成本。
  const explicitRoot = config?.cwd ? resolveRepoRoot(config.cwd) : undefined;

  /** 会话的当前目录：header 优先，回退顶层字段（宿主按版本填不同位置）。 */
  const sessionCwd = (session) => session?.header?.cwd || session?.cwd;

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
  const volatileCache = createVolatileCache();
  const receipts = new HookBridge({ warning: () => debug("工作流回执暂不可用") });
  const isChild = (session) => session?.header?.origin === "subagent" || (session?.header?.delegationDepth ?? 0) > 0;
  const cacheKey = (session) => session?.id || contextKeyFor();
  // 旧项目也可能在组装后同步刷新。只读当前会话匹配的内容，不切换项目或访问磁盘。
  const readState = (session) => {
    const cached = volatileCache.get(cacheKey(session));
    if (cached && cached.cwd === sessionCwd(session) && cached.isSubagent === isChild(session)) return cached;
  };
  // 只有领取消息和开始组装才确定新的项目归属。
  const selectState = (session, { newMessage = false } = {}) => {
    const root = repoRootFor(session);
    // 每条新消息独占一份状态，旧组装恢复时会因对象不再匹配而放弃写回。
    const cached = !newMessage && readState(session);
    if (cached && cached.root === root) return cached;
    const state = root && { root, cwd: sessionCwd(session), isSubagent: isChild(session) };
    volatileCache.set(cacheKey(session), state);
    return state;
  };
  const stashUserMessage = (session, message) => {
    const sessionId = session?.id;
    if (!sessionId || message?.source?.kind !== "user" || !Array.isArray(message.content) || !message.content.length) return;
    const state = selectState(session, { newMessage: true });
    if (!state) return;
    // 纯图片也是新消息，空文本清除上一轮的跳过关键字。
    state.prompt = message.content.filter((b) => b?.type === "text").map((b) => b.text).join("\n");
    state.pending = !state.isSubagent && typeof state.cwd === "string" && isAbsolute(state.cwd);
  };
  ctx.on("agent/inbox/claimed", (ev) => {
    stashUserMessage(ev?.agent?.session, ev?.message);
  });

  // 微缓存：repoRoot → 最近一次成功的稳定段。桥 timeout/dead 时复用——稳定段逐字节
  // 相同，旧值就是对值；error（协议/数据错）不复用，避免把坏数据钉死。
  const stableCache = new Map();

  // 降级告警：debug() 要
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
  // 占位会把 waterfall 覆写刷掉。首次 assemble 前无缓存，回调同步返回空串。
  const disposeVolatile = ctx.systemPrompt.context({
    name: VOLATILE_CONTEXT,
    order: VOLATILE_CONTEXT_ORDER,
    interpolate: false,
    text: (c) => readState(c?.agent?.session)?.volatile ?? "",
  });

  // 逐轮注入。prepend: true 让本监听器先于下游跑，拿到 `next()` 之后的最终 assembly
  // 再覆写自己那两个贡献点的文本。
  //
  // 与 opencode 侧的关键差别：那里易变段必须**无条件每轮投递**（ev.messages 不进持久
  // 历史）；DSH 的 context 快照本来就是逐轮整体替换的，所以这里不需要那套论证。
  ctx.on(
    "system-prompt/assemble",
    async (assembly, context, next) => {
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
      const state = selectState(session);
      const result = await next();
      const volatileEntry = result.contexts?.find((c) => c.name === VOLATILE_CONTEXT);
      // 每次等待都可能跨过一次项目切换或禁用。只有仍属本次组装的缓存才能清除。
      const resumeAssembly = () => {
        const current = context?.agent?.session;
        if (current?.id !== sessionId || readState(current) !== state) return false;
        if (state && !projectDisabled(state.root)) return true;
        if (state) volatileCache.set(cacheKey(current), undefined);
        if (volatileEntry) volatileEntry.text = "";
        debug(`会话 ${sessionId || "(无 id)"} 的项目未启用，跳过注入`);
        return false;
      };
      if (!resumeAssembly()) return result;

      // 子代理判定（对齐 opencode 的 parentID 判定）：
      // 真子代理的 header 带 origin:"subagent"，模型切换分叉的延续会话没有该字段；
      // delegationDepth>0 作补充判据——持久化恢复等边缘路径可能只带这一个字段。判定成立时
      // workflow.state 带 role:"subagent"，Go 侧对无指针的子代理渲染 delegated 面包屑。
      // 稳定段与易变段照注——git/任务状态对子代理同样有用。
      // 角色正文不在这里：它由 subagent/start 注册进子代理自己的 system prompt section。
      const { root, cwd, isSubagent, pending } = state;
      // 文本留给后续组装做关键字匹配，活动只在领取后的首次组装消费。
      state.pending = false;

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
            prompt: state.prompt ?? "",
            ...(isSubagent ? { role: "subagent" } : {}),
          },
          root,
        ),
      ]);
      if (!resumeAssembly()) return result;

      const frame = splitRes.ok && splitRes.value;
      if (pending && !isSubagent && typeof sessionId === "string" &&
          contextKey !== "dsh_" && contextKey === "dsh_" + sessionId.replace(/^session-/, "") &&
          frame?.id === 1 && frame.protocol === 1 && frame.workflowReceipts === 1 &&
          frame.error === undefined) {
        // 核心从会话的真实工作目录核对项目，拒绝跨仓库的注入根。
        await receipts.call("workflow.record", { repoRoot: root, contextKey, kind: "active" }, cwd).catch(() => {});
        if (!resumeAssembly()) return result;
      }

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
        // 预算放弃不是「桥挂了」：本轮无答案但桥健康，下一轮照旧，不该喊狼来了。
        if (splitRes.reason !== "budget") {
          warnOnceBridgeDown(splitRes.reason, splitRes.message);
        }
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
      const volatileText = volatile ? `${INJECTION_SENTINEL}\n${volatile}` : "";
      // 桥返回空段时也同步清除旧内容，后续 refreshContext 与当轮组装保持一致。
      state.volatile = volatileText;
      if (volatileEntry) volatileEntry.text = volatileText;
      if (volatileText) {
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

  // DSH 的子代理是「provider 注册制」。0.3 的本地 continuable provider 只声明名字、
  // 能力位与 `continuable: true`——**不实现 start**：manager.startLocal 自己构造子
  // Agent、跑它、等它结束、抓结论，递归闸门/深度预算/会话持久化全由 DSH 负责。
  // 写了 start 就会被当成 external provider，子代理不能续聊（send_message 失效）。
  //
  // 为什么是三个 provider，而不是一个：角色必须能精确指定。DSH 把「选哪个 provider」
  // 放在**配置**里（dsh-tool-subagent 的 Config.provider 是必填字符串），工具参数里
  // 没有角色位，所以一个 provider 只能是一个角色——三个角色就是三个 provider，各由
  // profile 里一个 dsh-tool-subagent 实例挂载（toolName 各异）。
  //
  // 角色正文不配 preset：preset 是独立挂载的子树而不是叠加层，只含 persona 的 preset
  // 会让子代理丢掉全部文件/shell 工具（它们都在 standard preset 里），自包含 preset
  // 又要随每次 DSH 升级对齐。不指定 preset 时 manager 走 composeFrom(parent)，子代理
  // 加入父的同一 revision、工具齐全；正文改由 subagent/start 注入子代理自己的 ctx
  // （该事件在子代理驻留之后、首条 prompt 投递之前发布）。
  //
  // 用 ctx.inject 而不是写进 inject 数组：`inject` 声明的服务**缺失就整个插件不激活**，
  // 而子代理只是可选能力——没有 dsh-tool-subagent 的部署里注入照常该工作。ctx.inject
  // 的语义是「服务出现时执行、消失时回滚」。
  const SPECRUNE_ROLES = ["implement", "check", "research"];

  /**
   * 造一个角色 provider。三个 provider 只差 name 里的角色值——所以是工厂，不是三份复制。
   */
  const makeRoleProvider = (role) => ({
    name: `specrune-${role}`,
    // 不继承父上下文：SpecRune 的设计前提是子代理拿**编译过的**任务上下文，而不是父
    // 会话的全部历史。
    inheritsParentContext: false,
    // 本地 provider 的能力位：agentOptions / depthLimit 由 manager.startLocal 真正
    // 实现（它自己构造子 agent）。agentPreset 是 false——本插件不提供 preset，声明 true
    // 会让带 agentPreset 的请求进来却无人实现。
    capabilities: {
      agentOptions: true,
      agentPreset: false,
      depthLimit: true,
    },
    // 不实现 start：走 manager.startLocal，子代理由 DSH 创建并可续聊。
    continuable: true,
  });

  // 已注册角色 section 的 disposer。子代理结束时它的 agent.ctx 会释放自己的 effect；
  // 这里再持一份，是为了插件卸载时能立刻摘掉还活着的子代理的 section。
  const roleSections = new Set();

  ctx.inject?.(["agents", "subagents"], (inner) => {
    for (const role of SPECRUNE_ROLES) {
      try {
        inner.subagents.registerProvider(makeRoleProvider(role));
      } catch (err) {
        // 注册失败不该拖垮注入：子代理是可选能力。
        ctx.logger?.warn?.(`specrune: ${role} provider 注册失败：${err?.message || err}`);
      }
    }

    // 角色正文在子代理自己的 ctx 上注册成 system prompt section：按 scope 可见，
    // 只影响该子代理。order 取官方 persona 位置，与 deployment persona 同段。
    inner.effect?.(
      () =>
        inner.on("subagent/start", ({ id, provider } = {}) => {
          const role = roleOfProvider(provider);
          const text = role ? roleText(role) : "";
          if (!text) return;
          const agent = inner.agents?.get?.(id);
          const systemPrompt = agent?.ctx?.systemPrompt;
          if (typeof systemPrompt?.section !== "function") return;
          const order = systemPrompt.getSectionOrder?.("DEPLOYMENT_PERSONA_PREFIX");
          try {
            const dispose = agent.ctx.effect(
              () =>
                systemPrompt.section({
                  name: ROLE_SECTION,
                  ...(order === undefined ? {} : { order }),
                  text,
                }),
              "specrune.role-section",
            );
            roleSections.add(dispose);
          } catch (err) {
            ctx.logger?.warn?.(
              `specrune: 角色正文注入失败（${provider}）：${err?.message || err}`,
            );
          }
        }),
      "specrune.role-listener",
    );

    ctx.logger?.info?.(
      `specrune: 子代理 provider 已注册（${SPECRUNE_ROLES.map((r) => `specrune-${r}`).join(", ")}）`,
    );
  });

  ctx.effect?.(() => () => {
    for (const dispose of roleSections) {
      try {
        dispose?.();
      } catch {
        /* 已随子代理释放 */
      }
    }
    roleSections.clear();
  });

  // 自带技能经宿主技能注册表注册。旧版安装器往 <DSH_HOME>/skills 建发现链接，标准
  // 组合包里没有安装器，链接机制随之删除。宿主插件注册进 global 层（rank 250），
  // preset 层的 skill-filesystem 更近——用户 ~/.dsh/skills 或项目 .dsh/skills /
  // .agents/skills 的同名技能会覆盖这一份，这正是「项目可覆盖」的期望语义。
  ctx.inject?.(["skills"], (inner) => {
    const skill = readBundledSkill("specrune-goal");
    if (!skill) {
      ctx.logger?.warn?.("specrune: 包内 skills/specrune-goal/SKILL.md 缺失，技能未注册");
      return;
    }
    try {
      inner.effect?.(
        () =>
          inner.skills.register({
            name: "specrune-goal",
            description: skill.description,
            content: skill.content,
            source: "bundled",
            resourceBase: { kind: "directory", path: skill.dir },
          }),
        "specrune.skill",
      );
    } catch (err) {
      ctx.logger?.warn?.(`specrune: 技能注册失败：${err?.message || err}`);
    }
  });

  // dsh-commands 的返回值只进 UI 流程节点，不产生模型消息；但 handler 拿到的
  // invocation.agent 自带 followup()——入 next-turn inbox 并唤醒回合。这里用它把技能正文
  // 投为 user message，让命令执行与「正文即 prompt」的原版语义一致：菜单选中或直接输入
  // /specrune-next → 正文注入 → 模型按路由表行动。
  //
  // 与技能手势不冲突：命令先拦截该行，手势只在未命中命令时兜底。正文的查找顺序见
// readSkillBody——项目 .dsh/.agents 优先，用户 DSH 原生目录优先，旧 ~/.agents 兜底。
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

  /** 读技能正文（去 frontmatter）；按 skillPaths 的顺序找，找不到返回 null。 */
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
                    : `specrune: /${cmd.name} 找不到技能正文——所有候选路径都不存在或缺 frontmatter：` +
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
