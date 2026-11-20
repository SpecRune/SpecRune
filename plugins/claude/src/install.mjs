// specrune-claude 安装器 adapter。
//
// 通用编排（参数解析、CLI 定位、状态/哈希/原子写、scope 校验、互斥检测、
// skills 调用、install/uninstall/status 流程）在包内 lib/installer-core.mjs（随包发布，
// 源码唯一出处是仓库的 npm/cli/lib/installer-core.mjs）；
// 这里只保留 Claude Code 的落点、模板、settings.json hooks/env 键级合并与擦除、
// 旧 hook 路径识别。安装器放在插件包而不是 Go CLI 的原因见 README：
// 宿主装配是插件的版本轴。
//
// 默认按项目安装：Claude Code 同时发现 `~/.claude/` 与 `<项目>/.claude/`，
// 同一个适配两处都在会重复挂 hook、每轮注入两次。global 用 -g / --scope global，
// 供全局目录不可写或想跨项目共用时显式选择。
import { existsSync, readFileSync, readdirSync, rmSync, unlinkSync } from "node:fs";
import { homedir } from "node:os";
import { dirname, isAbsolute, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

// 共享安装核心随插件包发布：stage 把仓库里的 npm/cli/lib/installer-core.mjs 复制成
// 包内 lib/installer-core.mjs。插件不再依赖 specrune 包——CLI 是机器上的全局共享
// 二进制，不由每个插件各带一份。源码仓库里没有这份副本，回退到仓库内父包；
// 两档都解析不到说明插件包缺文件，给可操作错误而不是裸 ERR_MODULE_NOT_FOUND 堆栈。
const BUNDLED_CORE = new URL("../lib/installer-core.mjs", import.meta.url);

async function loadInstallerCore() {
  try {
    return await import(BUNDLED_CORE.href);
  } catch (err) {
    if (!err || err.code !== "ERR_MODULE_NOT_FOUND") throw err;
    try {
      return await import("../../../npm/cli/lib/installer-core.mjs");
    } catch (fallbackErr) {
      if (!fallbackErr || fallbackErr.code !== "ERR_MODULE_NOT_FOUND") throw fallbackErr;
      throw new Error(
        "无法加载共享安装核心 lib/installer-core.mjs：插件包不完整（缺少该文件）。" +
          "请重新安装本插件（npm i -g specrune-claude）。" +
          `\n原始错误: ${err.message}`,
      );
    }
  }
}

const core = await loadInstallerCore();
const {
  createInstaller,
  contentHash,
  findProjectRoot,
  hashContent,
  loadState,
  rawHash,
  readIfExists,
  readTemplateExisting,
  resolveWithin,
} = core;

const HERE = dirname(fileURLToPath(import.meta.url));
const PKG_ROOT = resolve(HERE, "..");
const PKG = JSON.parse(readFileSync(join(PKG_ROOT, "package.json"), "utf8"));

// protocol 是后端钩子帧协议的版本，不是产品版本。插件只检查它，产品命令可以
// 自由演进而不打断已装插件（.specrune/spec/backend/agent-plugin-contract.md）。
export const PROTOCOL = 1;

// 插件声明编写时依赖的 installer-core API 版本。必须写字面量：从核心导入
// 会让声明永远等于当前核心，旧插件在新核心上就无法被拦下。
const REQUIRED_CORE_VERSION = 1;

export const AGENTS_REL = "agents";
export const COMMANDS_REL = "commands";
export const SETTINGS_REL = "settings.json";

// 与 CLI 的 hook-claude 命令逐字一致：它是合并幂等判据，也是卸载
// 摘除判据——settings 里认领 specrune 条目的唯一标识。
export const HOOK_COMMAND = "specrune hook-claude";
export const HOOK_SUBCOMMAND = "hook-claude";
export const ENV_KEY = "CLAUDE_BASH_MAINTAIN_PROJECT_WORKING_DIR";

// SessionStart 必须存在的 matcher 分组。不含 resume：resume 时对话上下文
// 已经带着上一场的注入块，再注一遍只会重复；clear / compact 之后上下文被
// 清空，需要重新注入（与 Go 的 claudeSessionMatchers 同源）。
export const SESSION_MATCHERS = ["startup", "clear", "compact"];

const GLOBAL_STATE_FILE = "specrune-install.json";
const PROJECT_STATE_REL = ".specrune/.state/plugins/claude.json";

const USAGE = `specrune-claude — 把 SpecRune 的 Claude Code 适配装进宿主目录

用法:
  specrune-claude install   [-g | --scope global|project] [--dir <路径>] [--developer <名字>] [--dry-run] [--force]
  specrune-claude uninstall [-g | --scope global|project] [--dir <路径>] [--dry-run] [--force]
  specrune-claude status    [-g | --scope global|project] [--dir <路径>] [--json]

选项:
  -g                       等价 --scope global；不能与 --scope 同时出现
  --scope global|project   安装范围，默认 project
                           project 写 <项目根>/.claude/
                           global 写 ~/.claude/（--dir 可覆盖宿主根，便于测试）
  --dir <路径>             global 下是宿主根；project 下是项目根（默认自动识别）
  --developer <名字>       自动初始化 .specrune/ 时传给 specrune init
  --dry-run                只打印计划，不写盘、不改状态文件、不自动 init
  --force                  install 覆盖已修改的目标文件，并在检测到另一 scope 的安装时继续；
                           uninstall 连改过的文件一起删
  --json                   status 以机器可读 JSON 输出
  -h, --help               显示本帮助

settings.json 合并只动本工具的事件 hook 与 env 键：
  hooks.SessionStart      startup / clear / compact 各一条 <CLI 绝对路径> hook-claude
  hooks.UserPromptSubmit  一条同上的 hook 命令
  env.CLAUDE_BASH_MAINTAIN_PROJECT_WORKING_DIR = "1"（用户已设则不覆盖）
全局安装会把插件包自带的 specrune 二进制复制到 <宿主根>/specrune/bin/；project
安装不复制（CLI 全局唯一），hook 指向解析到的全局 CLI，找不到时保留裸命令回退 PATH。
技能由 'specrune skills install --adapter claude --scope <scope>' 统一落位。
project 模式缺 .specrune/workflow.md 时先自动运行 specrune init --dir <项目根>；
初始化失败则不写宿主文件。技能安装失败时状态仍写入，但 install 退出非 0 并给出
重跑命令。

退出码: 0 成功，1 运行失败，2 用法错误。
`;

// locateBundledBinary 以本模块为锚解析平台二进制：适配器自己的依赖树决定
// 查找起点，不能换成共享核心的位置。
export function locateBundledBinary() {
  return core.locateBundledBinary({ anchor: import.meta.url });
}

export { contentHash, rawHash };

// bundledRel 是自带 CLI 在宿主根下的相对路径。放进 `<root>/specrune/bin/`：
// 这个目录只归本工具，卸载时整目录清掉，不会碰到用户自己的文件。
export function bundledRel() {
  return process.platform === "win32" ? "specrune/bin/specrune.exe" : "specrune/bin/specrune";
}

function isBinaryRel(rel) {
  return rel === bundledRel();
}

function bundledDir(targets) {
  return join(targets.root, "specrune");
}

// missingBinaryWarning 在没产出二进制时给出可行动的告警。解析到的路径存在但
// 读不到，与「压根没解析到」是两种故障：前者多半是 SPECRUNE_BIN 指错，必须把
// 用户填的路径回显出来，否则他会去重装依赖。
function missingBinaryWarning(bundledBinary) {
  const tail =
    "hook 命令保留裸 `specrune hook-claude`，运行时回退 PATH 上的 specrune。" +
    "请用 `npm i -g specrune-claude` 安装（npx 的临时目录会被清理），或设置 SPECRUNE_BIN 指向二进制。";
  if (bundledBinary) return `解析到的 specrune 二进制读不到（${bundledBinary}）。${tail}`;
  return `未找到本机平台的 specrune 二进制（缺少 specrune 依赖）。${tail}`;
}

function binaryUsable(path) {
  if (!path) return false;
  try {
    readFileSync(path);
    return true;
  } catch {
    return false;
  }
}

// 二进制要按字节读，不能走 utf8——否则落盘的是替换字符而不是原可执行文件。

// listMarkdown 读包内一个目录的 .md，返回安装后的 POSIX 相对路径与正文。
// 排序让安装计划与状态文件稳定：每次 install 给出不同顺序会让「这次改了什么」
// 没法用 diff 看。
function listMarkdown(srcDir, targetDir) {
  const abs = join(PKG_ROOT, srcDir);
  return readdirSync(abs)
    .filter((name) => name.endsWith(".md"))
    .sort()
    .map((name) => ({
      rel: `${targetDir}/${name}`,
      content: readFileSync(join(abs, name), "utf8"),
    }));
}

// templateFiles 是本次安装要落盘的全部自有文件。settings.json 不在其中：
// 它是混合所有权文件，走键级合并与擦除，不能按「整文件哈希」删除。
//
// 技能不再由安装器复制：`specrune skills install` 负责共享根与 .claude/skills
// 额外落点（链接优先、复制回退）。包内 skills/ 仍保留一个版本周期，只作旧版
// 安装器与离线参考，本安装器不读取。
//
// bin/specrune[.exe] 只在全局安装时作为宿主目录副本产出；project 模式不复制
// CLI（全局唯一），hook 指向解析到的全局 CLI 或 PATH。卸载仍沿用旧语义，
// 把解析到的二进制列入模板哈希，用于无状态时判断文件是否原样。
export function templateFiles(bundledBinary = locateBundledBinary(), ctx) {
  if (ctx) ctx.bundledBinary = bundledBinary;
  const projectInstall = ctx?.command === "install" && ctx?.isProject === true;
  const bundled = projectInstall ? null : bundledBinaryEntry(bundledBinary);
  return [
    ...(bundled ? [bundled] : []),
    ...listMarkdown(AGENTS_REL, "agents"),
    ...listMarkdown(COMMANDS_REL, "commands"),
  ];
}

// bundledBinaryEntry 读成 Buffer 模板项；读不到（缺依赖、SPECRUNE_BIN 指错）
// 返回 null，调用方就不把二进制放进落盘清单。
function bundledBinaryEntry(bundledBinary) {
  if (!bundledBinary) return null;
  let content;
  try {
    content = readFileSync(bundledBinary);
  } catch {
    return null;
  }
  return { rel: bundledRel(), content };
}

// hookCommandFor 是 settings 里本工具的完整命令。路径加引号：宿主配置目录
// 可以在含空格的用户目录下（Windows 的 `C:\Users\John Doe`），裸路径会被
// shell 拆成两个参数；引号不影响不含空格的路径。
export function hookCommandFor(root) {
  if (!root) return HOOK_COMMAND;
  return hookCommandForBinary(join(resolve(root), ...bundledRel().split("/")));
}

// hookCommandForBinary 把「要执行的 CLI 路径」写成 hook 命令。空路径表示
// 解析不到 CLI，保留裸命令回退 PATH。
export function hookCommandForBinary(binary) {
  if (!binary) return HOOK_COMMAND;
  return `${JSON.stringify(resolve(binary))} ${HOOK_SUBCOMMAND}`;
}

// defaultSettings 取包内 settings.json 作模板，再把裸命令换成传入命令。
// 命令等于裸命令时逐字节返回，保持出厂模板与包内文件一致。
export function defaultSettings(command = HOOK_COMMAND) {
  const raw = readFileSync(join(PKG_ROOT, SETTINGS_REL), "utf8");
  if (command === HOOK_COMMAND) return raw;
  const doc = JSON.parse(raw);
  for (const groups of Object.values(doc.hooks ?? {})) {
    if (!Array.isArray(groups)) continue;
    for (const group of groups) {
      if (!Array.isArray(group?.hooks)) continue;
      for (const entry of group.hooks) {
        if (entry && typeof entry === "object" && entry.command === HOOK_COMMAND) {
          entry.command = command;
        }
      }
    }
  }
  return JSON.stringify(doc, null, 2) + "\n";
}

function parseSettingsDoc(raw) {
  let doc;
  try {
    doc = JSON.parse(raw);
  } catch (err) {
    return { error: `不是合法 JSON: ${err.message}` };
  }
  if (doc === null) return { doc: {} };
  if (typeof doc !== "object" || Array.isArray(doc)) {
    return { error: "顶层不是 JSON 对象" };
  }
  return { doc };
}

function normalizePathForCompare(path) {
  const abs = resolve(path);
  return process.platform === "win32" ? abs.replace(/\//g, "\\").toLowerCase() : abs;
}

// commandExecutable 拆出「命令首段」：带引号路径与裸命令都可能出现。
// 返回 null 表示这条命令不是 `... hook-claude` 的形状。
function commandExecutable(command) {
  const text = String(command).trim();
  if (!text.endsWith(` ${HOOK_SUBCOMMAND}`)) return null;
  let head = text.slice(0, -HOOK_SUBCOMMAND.length).trim();
  if (head.length >= 2 && head.startsWith('"') && head.endsWith('"')) {
    head = head.slice(1, -1);
  }
  return head;
}

// isOurHookCommand 认三类命令：
//   - 裸 `specrune hook-claude`（旧安装，或没有依赖时的 PATH 回退）；
//   - `<root>/specrune/bin/` 下的绝对路径 + hook-claude（全局安装写进宿主
//     目录的副本，或同根下的上一版安装）；
//   - 当前解析到的全局 CLI 或状态文件里记录的 cliPath（project 模式不复制
//     二进制，hook 直接指向全局 CLI）。
// 第三类必须显式传入，避免把用户自己指向别处 specrune 的 hook 当成我们的。
export function isOurHookCommand(command, root = "", ownedExecutables = []) {
  if (typeof command !== "string") return false;
  if (command.trim() === HOOK_COMMAND) return true;
  const executable = commandExecutable(command);
  if (!executable || !isAbsolute(executable)) return false;
  const candidate = normalizePathForCompare(executable);
  for (const owned of ownedExecutables) {
    if (owned && normalizePathForCompare(owned) === candidate) return true;
  }
  if (!root) return false;
  const expectedDir = normalizePathForCompare(join(resolve(root), "specrune", "bin"));
  return normalizePathForCompare(dirname(executable)) === expectedDir;
}

function isOurHookEntry(entry, root, ownedExecutables = []) {
  return (
    entry &&
    typeof entry === "object" &&
    !Array.isArray(entry) &&
    isOurHookCommand(entry.command, root, ownedExecutables)
  );
}

function hasHookCommand(group, root = "", ownedExecutables = []) {
  if (!group || typeof group !== "object" || Array.isArray(group)) return false;
  const inner = group.hooks;
  if (!Array.isArray(inner)) return false;
  return inner.some((entry) => isOurHookEntry(entry, root, ownedExecutables));
}

function hookEntry(timeout, command = HOOK_COMMAND) {
  return { type: "command", command, timeout };
}

// upsertHookEntry 把分组内的本工具条目收敛成一条当前命令：
// 命中旧命令（裸命令或旧路径）时原地替换，保留 timeout 等其它字段；重复命中
// 的后续条目删除。这样升级只改命令字符串，不会越追加越多。
function upsertHookEntry(inner, timeout, command, root, ownedExecutables = []) {
  const kept = [];
  let found = false;
  let changed = false;
  for (const entry of inner) {
    if (isOurHookEntry(entry, root, ownedExecutables)) {
      if (found) {
        changed = true;
        continue;
      }
      found = true;
      if (entry.command !== command) {
        entry.command = command;
        changed = true;
      }
      kept.push(entry);
      continue;
    }
    kept.push(entry);
  }
  if (!found) {
    kept.push(hookEntry(timeout, command));
    changed = true;
  }
  return { inner: kept, changed };
}

// mergeHookEntry 是 Go 侧 ensureHookEntry 的移植。返回 true/false/抛出结构
// 错误：事件值或分组内 hooks 存在但不是数组时，那是用户手写的结构，追加
// 自己那条就非得覆盖用户内容——拒绝整个文件，由调用方给出可执行指引。
function mergeHookEntry(hooks, event, matcher, timeout, command, root, ownedExecutables = []) {
  let groups = hooks[event];
  if (groups !== undefined && groups !== null) {
    if (!Array.isArray(groups)) return { error: `${event} 不是数组` };
  } else {
    groups = [];
  }

  if (matcher === "") {
    for (const group of groups) {
      if (!group || typeof group !== "object" || Array.isArray(group)) continue;
      if (!Array.isArray(group.hooks)) continue;
      if (!group.hooks.some((entry) => isOurHookEntry(entry, root, ownedExecutables))) continue;
      const result = upsertHookEntry(group.hooks, timeout, command, root, ownedExecutables);
      if (result.changed) group.hooks = result.inner;
      return { changed: result.changed };
    }
    groups.push({ hooks: [hookEntry(timeout, command)] });
    hooks[event] = groups;
    return { changed: true };
  }

  let found = null;
  for (const g of groups) {
    if (g && typeof g === "object" && !Array.isArray(g) && g.matcher === matcher) {
      found = g;
      break;
    }
  }
  if (found !== null) {
    let inner = found.hooks;
    if (inner !== undefined && inner !== null && !Array.isArray(inner)) {
      return { error: `${event}.${matcher}.hooks 不是数组` };
    }
    if (!Array.isArray(inner)) inner = [];
    const result = upsertHookEntry(inner, timeout, command, root, ownedExecutables);
    if (!result.changed) return { changed: false };
    found.hooks = result.inner;
  } else {
    groups.push({ matcher, hooks: [hookEntry(timeout, command)] });
    hooks[event] = groups;
  }
  return { changed: true };
}

function ensureMap(doc, key) {
  const value = doc[key];
  if (value !== undefined && value !== null) {
    if (typeof value !== "object" || Array.isArray(value)) return null;
    return value;
  }
  const created = {};
  doc[key] = created;
  return created;
}

// mergeSettings 把本工具的 hook 条目与 env 键并进 settings。
//
// 语义对齐 Go 的 mergeClaudeSettingsDoc：用户键一律保留；env 键只在用户未设
// 时补——用户显式设成别的值是他们的决定。无需改动时逐字节返回原文，避免
// 安装器把用户自己的格式重排成假差量。
export function mergeSettings(raw, root = "", command = "", ownedExecutables = []) {
  const parsed = parseSettingsDoc(raw);
  if (parsed.error) return { error: parsed.error };
  const doc = parsed.doc;
  const wanted = command || (root ? hookCommandFor(root) : HOOK_COMMAND);

  const hooks = ensureMap(doc, "hooks");
  if (hooks === null) return { error: "hooks 不是对象" };
  const env = ensureMap(doc, "env");
  if (env === null) return { error: "env 不是对象" };

  let changed = false;
  for (const matcher of SESSION_MATCHERS) {
    const result = mergeHookEntry(hooks, "SessionStart", matcher, 30, wanted, root, ownedExecutables);
    if (result.error) return result;
    changed = changed || result.changed;
  }
  const promptResult = mergeHookEntry(
    hooks,
    "UserPromptSubmit",
    "",
    15,
    wanted,
    root,
    ownedExecutables,
  );
  if (promptResult.error) return promptResult;
  changed = changed || promptResult.changed;

  if (!(ENV_KEY in env)) {
    env[ENV_KEY] = "1";
    changed = true;
  }

  if (!changed) return { content: raw, changed: false };
  return { content: JSON.stringify(doc, null, 2) + "\n", changed: true };
}

// scrubSettings 只摘本工具的事件 hook 条目与 env 键，其它键原样保留。
// 与 Go 的 ScrubClaudeSettings 同语义：分组里只剩我们的条目时删分组、事件
// 数组空了删事件键、hooks 对象空了删 hooks 键；env 键只在值仍是 "1" 时擦，
// 用户改过的值是他们的决定。
export function scrubSettings(raw, root = "", ownedExecutables = []) {
  const parsed = parseSettingsDoc(raw);
  if (parsed.error) return { error: parsed.error };
  const doc = parsed.doc;
  let changed = false;

  const hooks = doc.hooks;
  if (hooks && typeof hooks === "object" && !Array.isArray(hooks)) {
    for (const event of ["SessionStart", "UserPromptSubmit"]) {
      if (!Array.isArray(hooks[event])) continue;
      const kept = [];
      for (const group of hooks[event]) {
        if (group && typeof group === "object" && !Array.isArray(group)) {
          if (Array.isArray(group.hooks)) {
            const keptInner = group.hooks.filter(
              (entry) => !isOurHookEntry(entry, root, ownedExecutables),
            );
            if (keptInner.length !== group.hooks.length) {
              changed = true;
              if (keptInner.length === 0) continue;
              group.hooks = keptInner;
            }
          }
        }
        kept.push(group);
      }
      if (kept.length !== hooks[event].length) changed = true;
      if (kept.length === 0) {
        delete hooks[event];
      } else {
        hooks[event] = kept;
      }
    }
    if (Object.keys(hooks).length === 0) {
      delete doc.hooks;
      changed = true;
    }
  }

  const env = doc.env;
  if (env && typeof env === "object" && !Array.isArray(env)) {
    if (env[ENV_KEY] === "1") {
      delete env[ENV_KEY];
      changed = true;
    }
    if (Object.keys(env).length === 0) {
      delete doc.env;
      changed = true;
    }
  }

  if (!changed) return { content: raw, changed: false, fullyEmpty: false };
  const fullyEmpty = Object.keys(doc).length === 0;
  return {
    // 与 Go 的 finishScrub 同形：即便对象已空也返回规范 JSON，由调用方按
    // fullyEmpty 决定删文件；返回值本身永远是可解析的 JSON 字节。
    content: JSON.stringify(doc, null, 2) + "\n",
    changed: true,
    fullyEmpty,
  };
}

// settingsHasOurHook 判断 settings 里有没有本工具的 hook 条目。
export function settingsHasOurHook(raw, root = "", ownedExecutables = []) {
  const parsed = parseSettingsDoc(raw);
  if (parsed.error) return false;
  const hooks = parsed.doc.hooks;
  if (!hooks || typeof hooks !== "object" || Array.isArray(hooks)) return false;
  for (const value of Object.values(hooks)) {
    if (
      Array.isArray(value) &&
      value.some((group) => hasHookCommand(group, root, ownedExecutables))
    ) {
      return true;
    }
  }
  return false;
}

function defaultGlobalRoot() {
  return join(homedir(), ".claude");
}

function resolveTargets(opts, ctx) {
  if (ctx) {
    ctx.command = opts.command;
    ctx.isProject = opts.scope === "project";
  }
  if (opts.scope === "project") {
    const projectRoot = resolve(opts.dir || process.cwd());
    return {
      scope: "project",
      projectRoot,
      root: join(projectRoot, ".claude"),
      statePath: join(projectRoot, ...PROJECT_STATE_REL.split("/")),
    };
  }
  // global 的 --dir 覆盖宿主根：测试与隔离安装都需要一个不碰真实家目录的出口。
  const root = opts.dir ? resolve(opts.dir) : defaultGlobalRoot();
  return {
    scope: "global",
    projectRoot: null,
    root,
    statePath: join(root, GLOBAL_STATE_FILE),
  };
}

function ownedCliPaths(bundledBinary, state) {
  return [bundledBinary, state?.cliPath].filter(
    (path) => typeof path === "string" && path !== "",
  );
}

// findInstalledAt 收集某个宿主根下本工具的痕迹：agents / commands 按包内
// 模板路径逐个探测，settings 只看 hook 命令——目录本身是宿主与其它工具都会
// 建的，不能当证据。技能归 CLI 管，不纳入互斥判据。
function findInstalledAt(root, ownedExecutables = []) {
  const found = [];
  for (const file of templateFiles("")) {
    try {
      if (existsSync(resolveWithin(root, file.rel))) found.push(file.rel);
    } catch {
      /* 越界或坏根目录，跳过 */
    }
  }
  const raw = readIfExists(join(root, SETTINGS_REL));
  if (raw !== null && settingsHasOurHook(raw, root, ownedExecutables)) {
    found.push(SETTINGS_REL);
  }
  return found;
}

// 「重复加载」的安装器侧兜底：另一 scope 已装时默认拒绝，--force 才并存。
function otherScopeTarget(targets, ctx) {
  if (targets.scope === "project") {
    return { scope: "global", root: defaultGlobalRoot() };
  }
  const projectRoot = findProjectRoot(ctx?.cwd || process.cwd());
  return { scope: "project", root: join(projectRoot, ".claude") };
}

function detectOtherScope(targets, ctx) {
  const bundledBinary = ctx?.locateBinary ? ctx.locateBinary() : locateBundledBinary();
  const ownedPaths = ownedCliPaths(bundledBinary, loadState(targets.statePath).state);
  const other = otherScopeTarget(targets, ctx);
  const found = findInstalledAt(other.root, ownedPaths);
  return { ...other, found, installed: found.length > 0 };
}

// 与迁移前逐字一致：测试锁的是「拒绝 + 指出另一 scope + 提示 --force」。
function otherScopeError(other) {
  return (
    `specrune-claude: 检测到 ${other.scope} scope 已有 Claude Code 安装` +
    `（${other.found.length} 个，位于 ${other.root}）；继续安装会重复挂 hook、每轮注入两次。` +
    `请先卸载: specrune-claude uninstall --scope ${other.scope}；` +
    `确认要并存时加 --force。\n`
  );
}

function hookInfo(targets, templates, bundledBinary) {
  const isProject = targets.scope === "project";
  const cliUsable = binaryUsable(bundledBinary);
  const hasBinary = templates.some((file) => isBinaryRel(file.rel));
  // project 模式 CLI 全局唯一：不复制二进制，hook 指向解析到的全局 CLI。
  const hookBinary = isProject
    ? cliUsable
      ? resolve(bundledBinary)
      : ""
    : hasBinary
      ? join(targets.root, ...bundledRel().split("/"))
      : "";
  return { isProject, cliUsable, hasBinary, hookBinary, command: hookCommandForBinary(hookBinary) };
}

function mergeOwnedConfig(targets, templates, opts, ctx) {
  const bundledBinary = ctx.bundledBinary ?? (ctx.locateBinary ? ctx.locateBinary() : "");
  const info = hookInfo(targets, templates, bundledBinary);
  const ownedPaths = ownedCliPaths(bundledBinary, ctx.state);

  // settings.json 是混合所有权文件：只增删本工具条目，绝不整体替换。
  const settingsAbs = join(targets.root, SETTINGS_REL);
  const settingsRaw = ctx.readIfExists(settingsAbs);
  let action = "unchanged";
  let content = null;
  if (settingsRaw === null || settingsRaw.trim() === "") {
    action = "created";
    content = defaultSettings(info.command);
  } else {
    const merged = mergeSettings(settingsRaw, targets.root, info.command, ownedPaths);
    if (merged.error) {
      ctx.warn(
        `${SETTINGS_REL}: ${merged.error}，已保留原文件未改动；请手工把 ` +
          `"${info.command}" 加进 hooks，并补上 ${ENV_KEY}。`,
      );
      action = "skipped";
    } else if (merged.changed) {
      action = "updated";
      content = merged.content;
    }
  }
  if (content !== null && !opts.dryRun) {
    ctx.atomicWriteFile(settingsAbs, content);
  }
  return { label: "settings", action, path: settingsAbs };
}

function scrubOwnedConfig(targets, state, opts, ctx) {
  const bundledBinary = ctx.locateBinary ? ctx.locateBinary() : locateBundledBinary();
  const ownedPaths = ownedCliPaths(bundledBinary, state);

  // settings.json 走键级擦除：用户其它键必须原样留下。擦完为空才删文件。
  const settingsAbs = join(targets.root, SETTINGS_REL);
  const settingsRaw = ctx.readIfExists(settingsAbs);
  if (settingsRaw === null) {
    return { label: "settings", action: "absent", path: settingsAbs };
  }
  const scrubbed = scrubSettings(settingsRaw, targets.root, ownedPaths);
  if (scrubbed.error) {
    ctx.warn(
      `${SETTINGS_REL}: ${scrubbed.error}，未改动；请手工移除本工具的 hook 条目与 env 键。`,
    );
    return { label: "settings", action: "skipped", path: settingsAbs };
  }
  if (!scrubbed.changed) {
    return { label: "settings", action: "unchanged", path: settingsAbs };
  }
  if (scrubbed.fullyEmpty) {
    if (!opts.dryRun) unlinkSync(settingsAbs);
    return {
      label: "settings",
      action: "removed",
      path: settingsAbs,
      removedRel: SETTINGS_REL,
    };
  }
  if (!opts.dryRun) ctx.atomicWriteFile(settingsAbs, scrubbed.content);
  return { label: "settings", action: "updated", path: settingsAbs };
}

// ---- 输出：保持迁移前逐字一致 ----

function installPlanLines(result) {
  const { targets, bundledBinary, skills, stats, merge } = result;
  const info = hookInfo(targets, result.templates, bundledBinary);
  const lines = [];
  lines.push(`[dry-run] specrune 二进制: ${bundledBinary || "（未找到，hook 回退 PATH）"}`);
  if (info.hasBinary) {
    lines.push(`[dry-run] 二进制目标: ${join(targets.root, ...bundledRel().split("/"))}`);
  }
  if (skills) lines.push(`[dry-run] 技能: ${skills.scope} ${skills.sharedRoot}`);
  lines.push(`[dry-run] hook 命令: ${info.command}`);
  for (const rel of stats.created) {
    lines.push(`[dry-run] 写入 ${join(targets.root, ...rel.split("/"))}`);
  }
  for (const rel of stats.updated) {
    lines.push(`[dry-run] 更新 ${join(targets.root, ...rel.split("/"))}`);
  }
  for (const rel of stats.unchanged) {
    lines.push(`[dry-run] 未变 ${join(targets.root, ...rel.split("/"))}`);
  }
  for (const rel of stats.skipped) {
    lines.push(`[dry-run] 保留 ${join(targets.root, ...rel.split("/"))}`);
  }
  for (const rel of stats.stale) {
    lines.push(`[dry-run] 删除 ${join(targets.root, ...rel.split("/"))}`);
  }
  if (merge && (merge.action === "created" || merge.action === "updated")) {
    lines.push(`[dry-run] ${merge.action === "created" ? "写入" : "更新"} ${merge.path}`);
  }
  lines.push(`[dry-run] 写状态 ${targets.statePath}`);
  return lines.join("\n") + "\n";
}

function installSummary(result) {
  const { targets, bundledBinary, skills, stats, merge, opts } = result;
  const info = hookInfo(targets, result.templates, bundledBinary);
  const prefix = opts.dryRun ? "[dry-run] " : "";
  const stale = stats.stale.length > 0 ? ` / 清理 ${stats.stale.length}` : "";
  return (
    `${prefix}specrune-claude ${PKG.version}（scope=${targets.scope}）\n` +
    `  宿主根: ${targets.root}\n` +
    `  状态文件: ${targets.statePath}\n` +
    `  CLI: ${
      info.isProject
        ? `global（${info.hookBinary || "PATH 回退"}）`
        : info.hasBinary
          ? join(targets.root, ...bundledRel().split("/"))
          : "（未找到，hook 回退 PATH）"
    }\n` +
    `  技能: ${skills ? `${skills.scope} ${skills.sharedRoot}` : "未安装（CLI 不可用或失败）"}\n` +
    `  hook 命令: ${info.command}\n` +
    `  新增 ${stats.created.length} / 更新 ${stats.updated.length} / 未变 ${stats.unchanged.length} / 保留 ${stats.skipped.length}${stale}\n` +
    `  settings: ${merge ? merge.action : "unchanged"}\n`
  );
}

function uninstallSummary(result) {
  const { targets, skill, scrub, removed, kept, opts } = result;
  const prefix = opts.dryRun ? "[dry-run] " : "";
  const lines = [
    `${prefix}specrune-claude 卸载（scope=${targets.scope}）`,
    `  宿主根: ${targets.root}`,
    `  技能: ${skill.record ? `${skill.record.scope} ${skill.record.sharedRoot}` : "未变更（CLI 不可用或失败）"}`,
    `  删除 ${removed.length} / 保留 ${kept.length}`,
    `  settings: ${scrub ? scrub.action : "absent"}`,
  ];
  if (opts.dryRun && result.extra?.binDirExists) {
    lines.push(`  [dry-run] 删除 ${result.extra.binDir}`);
  }
  for (const rel of removed) lines.push(`  - ${rel}`);
  return lines.join("\n") + "\n";
}

// 返回完整 payload：binary 与 settings 在旧输出里位于 files 与 skills 之间，
// 只有控制字段顺序才能保持 status --json 的字节级兼容。
function statusPayload(targets, state, ctx, payload) {
  const bundledBinary = ctx.locateBinary ? ctx.locateBinary() : locateBundledBinary();
  const ownedPaths = ownedCliPaths(bundledBinary, state);

  // 二进制即使不在状态里（旧版状态、手工删过状态）也要单独报告：它决定 hook
  // 绝对路径是否还指向一个真实可执行文件。
  const binaryAbs = join(targets.root, ...bundledRel().split("/"));
  const binaryExisting = readTemplateExisting(binaryAbs, true);
  const binaryEntry = (state?.files ?? []).find((entry) => isBinaryRel(entry.path));
  let binaryState = "missing";
  if (binaryExisting !== null) {
    binaryState = !binaryEntry
      ? "present"
      : hashContent(binaryExisting) === binaryEntry.sha256
        ? "ok"
        : "modified";
  }
  const binary = { path: binaryAbs, present: binaryExisting !== null, state: binaryState };

  const settingsAbs = join(targets.root, SETTINGS_REL);
  const settingsRaw = ctx.readIfExists(settingsAbs);
  let settingsCommand = null;
  if (settingsRaw !== null) {
    const parsed = parseSettingsDoc(settingsRaw);
    if (!parsed.error) {
      outer: for (const groups of Object.values(parsed.doc.hooks ?? {})) {
        if (!Array.isArray(groups)) continue;
        for (const group of groups) {
          if (!Array.isArray(group?.hooks)) continue;
          for (const entry of group.hooks) {
            if (isOurHookEntry(entry, targets.root, ownedPaths)) {
              settingsCommand = entry.command;
              break outer;
            }
          }
        }
      }
    }
  }
  const settings = {
    path: settingsAbs,
    present: settingsRaw !== null,
    hook: settingsRaw !== null && settingsHasOurHook(settingsRaw, targets.root, ownedPaths),
    command: settingsCommand,
  };

  return {
    scope: payload.scope,
    root: payload.root,
    statePath: payload.statePath,
    installed: Boolean(payload.installed) || settings.hook,
    protocol: payload.protocol,
    version: payload.version,
    cli: payload.cli,
    cliPath: state?.cliPath ?? null,
    files: payload.files,
    binary,
    settings,
    skills: payload.skills,
    otherScope: payload.otherScope,
  };
}

function statusSummary(payload, targets, ctx) {
  const other = payload.otherScope || {
    scope: "project",
    root: null,
    installed: false,
    found: [],
  };
  const settingsLabel = payload.settings;
  const lines = [
    `scope: ${payload.scope}`,
    `宿主根: ${payload.root}`,
    `状态文件: ${payload.statePath}`,
    `CLI: ${payload.cli ?? "unknown"}${payload.cliPath ? `（${payload.cliPath}）` : ""}`,
    `技能: ${core.skillsLabel(payload.skills)}`,
    `其它 scope: ${other.scope} ${other.root} — ${
      other.installed ? `已安装（${other.found.length} 个文件）` : "未安装"
    }`,
    `宿主目录二进制: ${
      payload.binary.present
        ? `${payload.binary.path}（${payload.binary.state}）`
        : "缺失（project 模式属预期，hook 指向全局 CLI）"
    }`,
    `hook 命令: ${settingsLabel.command ?? "未挂载"}`,
  ];
  if (!payload.installed) {
    const suffix = ctx.state === null && !ctx.stateError ? "（无状态文件）" : "";
    lines.push(`状态: 未安装${suffix}`);
    return lines.join("\n") + "\n";
  }
  lines.push(
    `状态: 已安装（specrune-claude ${payload.version ?? "-"}，protocol ${payload.protocol ?? "-"}）`,
  );
  for (const file of payload.files) {
    const label = { ok: "正常", modified: "已修改", missing: "缺失" }[file.state] || file.state;
    lines.push(`  ${file.path}: ${label}`);
  }
  lines.push(`  ${SETTINGS_REL}: ${settingsLabel.hook ? "已挂载" : "未挂载"}`);
  return lines.join("\n") + "\n";
}

// 解析到的路径存在但读不到时，核心不会替你告警（它只按「解析结果为空」判断），
// 这里补上同一条可行动提示。
function legacyWarnings(targets, warnings, ctx) {
  const bundledBinary = ctx.bundledBinary ?? (ctx.locateBinary ? ctx.locateBinary() : "");
  if (!bundledBinary) return;
  const templates = ctx.templates ?? [];
  const info = hookInfo(targets, templates, bundledBinary);
  if (info.isProject ? !info.cliUsable : !info.hasBinary) {
    warnings.push(missingBinaryWarning(bundledBinary));
  }
}

// 卸载时 `<root>/specrune/` 整个目录归本工具：即便状态文件丢了、二进制被改过，
// 卸载语义也是清场。只删这一个目录，不碰宿主根下其它内容。
function uninstallExtra(targets, state, opts, ctx) {
  const binDir = bundledDir(targets);
  const binDirExists = existsSync(binDir);
  if (binDirExists && !opts.dryRun) {
    rmSync(binDir, { recursive: true, force: true });
  }
  return { binDir, binDirExists };
}

const adapter = {
  name: "claude",
  displayName: "specrune-claude",
  command: "specrune-claude",
  packageName: "specrune-claude",
  version: PKG.version,
  protocol: PROTOCOL,
  coreVersion: REQUIRED_CORE_VERSION,
  moduleUrl: import.meta.url,
  usage: USAGE,
  rootLabel: "宿主根",
  defaultScope: "project",
  resolveTargets,
  templateFiles,
  detectOtherScope,
  otherScopeError,
  missingBinaryWarning,
  mergeOwnedConfig,
  scrubOwnedConfig,
  stateFields(result) {
    const info = hookInfo(result.targets, result.templates, result.bundledBinary);
    return {
      cli: info.isProject ? "global" : info.hasBinary ? "bundled" : "path",
      cliPath: info.hookBinary,
    };
  },
  installPlanLines,
  installSummary,
  uninstallExtra,
  uninstallSummary,
  statusPayload,
  statusSummary,
  legacyWarnings,
};

export const { install, uninstall, status, parse, main } = createInstaller(adapter);
export { adapter };
