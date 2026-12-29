// 通用编排在包内 lib/installer-core.mjs；
// 这里只保留 Codex 的落点、agents/*.toml、hooks.json 键级合并/擦除、
// 双范围冲突检测与旧 agent 警告。
import { accessSync, constants, existsSync, lstatSync, readFileSync, realpathSync, statSync, unlinkSync } from "node:fs";
import { homedir } from "node:os";
import { basename, dirname, isAbsolute, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { isDeepStrictEqual } from "node:util";
import { GoalLocks } from "./goal-lock.mjs";
import { goalCommand, goalStatus, prepareHostGoal } from "./goal-install.mjs";
import { supportsGoal } from "./bundle.mjs";
import {
  checkActiveGoal, checkHookSources, checkVisibleGoals, nativeEnvironment, nativeHooks, pluginCommand, pluginUsage,
  parseUniqueJSON, readHookEvents,
} from "./native-command.mjs";
import {
  AGENTS_REL, HOOK_COMMAND, HOOK_SUBCOMMAND, HOOKS_REL, PROTOCOL, STATE_REL,
  defaultHooks, hookCommandForBinary, templateAgents, validAgentFiles,
} from "./session-hooks.mjs";

export {
  AGENTS_REL, HOOK_COMMAND, HOOK_SUBCOMMAND, HOOKS_REL, PROTOCOL, STATE_REL,
  defaultHooks, hookCommandForBinary, templateAgents,
};

// 共享安装核心随插件包发布：stage 把仓库里的 npm/cli/lib/installer-core.mjs 复制成
// 包内 lib/installer-core.mjs。插件不依赖 specrune 包——CLI 是机器上的全局共享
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
        "无法加载共享安装核心：插件包不完整（缺少 lib/installer-core.mjs 或 lib/platforms.cjs）。" +
          "请重新安装本插件（npx specrune-codex install；想把安装器常驻时用 npm i -g specrune-codex）。" +
          `\n原始错误: ${err.message}`,
      );
    }
  }
}

const core = await loadInstallerCore();
const {
  DEFAULT_COMMAND_NOTE,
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

// 插件声明编写时依赖的 installer-core API 版本。必须写字面量：从核心导入
// 会让声明永远等于当前核心，旧插件在新核心上就无法被拦下。
const REQUIRED_CORE_VERSION = 1;

export const HOOK_DESCRIPTION = "SpecRune session context and task workflow for Codex";

const GLOBAL_STATE_FILE = "specrune-install.json";

const USAGE = `specrune-codex — 为项目或当前用户安装 SpecRune 的 Codex 适配

用法:
  specrune-codex install   [-g | --scope project|global] [--hooks plugin|file] [--dir <路径>] [--developer <名字>] [--tracker local|online] [--tracker-type <类型>] [--tracker-owner <所有者>] [--tracker-project <名>] [--tracker-token-env <V>] [--tracker-base-url <URL>] [--dry-run] [--force]
  specrune-codex uninstall [-g | --scope project|global] [--dir <路径>] [--dry-run] [--force]
  specrune-codex status    [-g | --scope project|global] [--dir <路径>] [--json]
  specrune-codex bundle --out <新目录> [--cli <specrune 绝对路径>]
  specrune-codex goal install|uninstall [--dir <项目根>]    兼容单独管理项目 Goal

选项:
  -g                       等价 --scope global，面向当前用户
  --scope project|global   新装默认 global，已有安装时自动识别范围
  --hooks plugin|file      全局新装默认原生插件，-g --hooks file 保留用户级文件方式
                           项目安装只用 file。切换来源前请先卸载原宿主
  --dir <路径>             project 指项目根，global 指 Codex 根（默认 CODEX_HOME 或 ~/.codex）
  --developer <名字>       自动初始化 .specrune/ 时传给 specrune init
  --tracker local|online  自动初始化时确定任务追踪（缺省 local）；online 需同时给三件套
  --tracker-type <类型>    github / gitlab / azure-devops
  --tracker-owner <名称>   GitHub owner / GitLab group / Azure organization
  --tracker-project <名>  GitHub repo / GitLab project / Azure project
  --tracker-token-env <V>  读 token 的 env 变量名（缺省按平台）
  --tracker-base-url <URL>  自托管实例的 API base（缺省按平台）
  --dry-run                只打印计划，不写盘、不改状态文件、不自动 init
  --force                  install 覆盖已修改的 agents，不绕过重复注入检查，
                           uninstall 连改过的文件一起删
  --json                   status 以机器可读 JSON 输出
  -h, --help               显示本帮助

安装内容:
  <Codex 根>/agents/specrune-*.toml   implement / check / research 子代理
  specrune@specrune-local            全局默认插件，内含会话 Hook 和 Goal，不写用户 hooks.json
  <Codex 根>/hooks.json               文件模式只增删本工具的 hook 条目
  <项目根>/.codex/skills/specrune-goal/   项目模式的 Goal 技能，调用同一份共享 CLI

macOS、Linux 的 x64 和 arm64 支持 Goal 与 Bash PreToolUse。全局文件模式保留三个会话事件。
安装不启动任务，不自动信任 Hook。bundle 只导出插件目录，由 Codex 注册。

首次安装时，未指定范围的 --dir、--developer 或追踪参数会选择项目安装。
默认全局安装后请在项目中运行 specrune init，并在 Codex /hooks 核对和信任已安装的事件。

hooks.json 是混合所有权文件：用户自己的分组、事件与顶层键原样保留；只替换
本工具的条目。两种范围都不复制 CLI 二进制，命令写为解析到的全局 CLI 绝对
路径 + codex-hook；找不到时保留裸 "specrune codex-hook" 并回退 PATH。非法 JSON
或结构不可控时不动并告警。项目状态写在 <项目根>/${STATE_REL}，
全局状态写在 <Codex 根>/${GLOBAL_STATE_FILE}。技能随安装范围写入 .agents/skills/。
${DEFAULT_COMMAND_NOTE}
project 模式缺 .specrune/workflow.md 时先自动运行 specrune init
--dir <项目根>；初始化失败则不写宿主文件。技能安装失败时状态仍写入，但 install
退出非 0 并给出重跑命令。

项目安装不写 ~/.codex/config.toml，也不判断 hooks 是否已被信任；首次运行请在
Codex 的 /hooks 中审阅并信任。

${pluginUsage}

退出码: 0 成功，1 运行失败，2 用法错误。
`;

// locateBundledBinary 以本模块为锚解析平台二进制：适配器自己的依赖树决定
// 查找起点，不能换成共享核心的位置。
export function locateBundledBinary() {
  return core.locateBundledBinary({ anchor: import.meta.url });
}

export { contentHash, rawHash };

// 项目可能从另一种操作系统迁过来。清单保护要覆盖两种旧文件名。
const LEGACY_CLI = "specrune/bin/specrune";
const LEGACY_CLI_WINDOWS = `${LEGACY_CLI}.exe`;

export function bundledRel() {
  return process.platform === "win32" ? LEGACY_CLI_WINDOWS : LEGACY_CLI;
}

function isBinaryRel(rel) {
  return rel === LEGACY_CLI || rel === LEGACY_CLI_WINDOWS;
}

// 路径存在但不能执行时，回显用户指定的路径，便于核对 SPECRUNE_BIN。
function missingBinaryWarning(bundledBinary) {
  const tail =
    "hook 命令保留裸 `specrune codex-hook`，运行时回退 PATH 上的 specrune。" +
    "请用 `npm i -g specrune` 装上共享 CLI，或设置 SPECRUNE_BIN 指向它的绝对路径。";
  if (bundledBinary) return `解析到的 specrune CLI 无法执行（${bundledBinary}）。${tail}`;
  return `未找到本机上的 specrune CLI。${tail}`;
}

// templateFiles 是本次安装要落盘的全部自有文件。hooks.json 不在其中：
// 它是混合所有权文件，走键级合并与擦除，不能按「整文件哈希」删除。
//
// 两种范围共用全局 CLI。只有旧版项目安装曾复制二进制。
export function templateFiles() {
  return templateAgents();
}

// hookCommandFor 是 hooks.json 里本工具的完整命令。路径加引号：项目目录可以
// 在含空格的路径下（Windows 的 `C:\Users\John Doe`），裸路径会被 shell 拆成
// 两个参数；引号不影响不含空格的路径。
export function hookCommandFor(root) {
  if (!root) return HOOK_COMMAND;
  return hookCommandForBinary(join(resolve(root), ...bundledRel().split("/")));
}

function parseHooksDoc(raw) {
  let doc;
  try {
    doc = parseUniqueJSON(raw);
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

// 从受管路径生成命令再对照。不能把用户命令里的 ..、变量或反引号化简成另一条路径，
// 也不能依赖卸载时旧程序仍然存在。
function matchesHookExecutable(command, file) {
  if (typeof file !== "string" || !isAbsolute(file) || /[\0\r\n]/.test(file)) return false;
  if (process.platform === "win32") {
    command = command.replaceAll("/", "\\").toLowerCase();
    file = file.replaceAll("/", "\\").toLowerCase();
    // 兼容旧版直接给 Windows 路径加引号的写法。
    if (command === `"${file}" ${HOOK_SUBCOMMAND}`) return true;
  }
  if (command === hookCommandForBinary(file)) return true;
  // 旧的无引号绝对路径仅在不含 shell 分词、展开或控制符时可认领。
  const bare = process.platform === "win32" ? file.replaceAll("\\", "/") : file;
  return /^[\p{L}\p{N}._:/@+,=-]+$/u.test(bare) && command === `${file} ${HOOK_SUBCOMMAND}`;
}

// isOurHookCommand 认三类命令：
//   - 裸 `specrune codex-hook`（旧安装，或没有依赖时的 PATH 回退）；
//   - `<root>/specrune/bin/` 下的绝对路径 + codex-hook（旧版把二进制复制
//     进项目时的安装，只剩清场用途）；
//   - 当前解析到的共享 CLI 或状态文件里记录的 cliPath（任何模式都不复制
//     二进制，hook 直接指向它）。
// 第三类必须显式传入，避免把用户自己指向别处 specrune 的 hook 当成我们的。
export function isOurHookCommand(command, root = "", ownedExecutables = []) {
  if (typeof command !== "string") return false;
  const text = command.trim();
  if (text === HOOK_COMMAND) return true;
  if (!text.endsWith(` ${HOOK_SUBCOMMAND}`)) return false;
  if (ownedExecutables.some((file) => matchesHookExecutable(text, file))) return true;
  if (!root) return false;
  return [LEGACY_CLI, LEGACY_CLI_WINDOWS, "specrune/bin/specrune-old"].some((rel) =>
    matchesHookExecutable(text, resolve(root, rel))
  );
}

function isOursCommand(value, root = "", ownedExecutables = []) {
  return (
    value !== null &&
    typeof value === "object" &&
    !Array.isArray(value) &&
    typeof value.command === "string" &&
    isOurHookCommand(value.command, root, ownedExecutables)
  );
}

function isOursGroup(group, root = "", ownedExecutables = []) {
  if (!group || typeof group !== "object" || Array.isArray(group)) return false;
  return (
    Array.isArray(group.hooks) &&
    group.hooks.some((entry) => isOursCommand(entry, root, ownedExecutables))
  );
}

// withoutOurs 保留分组元数据与相邻的用户命令，只摘掉本工具的命令。
// 分组里只剩我们的命令时返回 null（调用方据此丢弃整个分组）。
function withoutOurs(group, root = "", ownedExecutables = []) {
  if (!isOursGroup(group, root, ownedExecutables)) return group;
  const kept = group.hooks.filter(
    (entry) => !isOursCommand(entry, root, ownedExecutables),
  );
  if (kept.length === 0) return null;
  return { ...group, hooks: kept };
}

// upsertOursCommand 把分组内的本工具条目收敛成一条当前命令：命中旧命令
// （裸命令或旧路径）时原地替换，保留 timeout 等其它字段；重复命中的后续条目
// 删除。这样升级只改命令字符串，不会越追加越多。
function upsertOursCommand(group, command, root, ownedExecutables = []) {
  const kept = [];
  let found = false;
  let changed = false;
  for (const entry of group.hooks) {
    if (isOursCommand(entry, root, ownedExecutables)) {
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
  group.hooks = kept;
  return changed;
}

// sameMatcher：模板里 SessionStart /
// UserPromptSubmit 没有 matcher（undefined），SubagentStart 是字符串。
function sameMatcher(a, b) {
  return JSON.stringify(a ?? null) === JSON.stringify(b ?? null);
}

// 只替换本工具的 hook 组：用户分组与其它事件原样保留；同一事件里已有本工具
// 组且 matcher 与模板一致时只更新命令，避免重复安装叠加。结构不可控（hooks 或
// 事件不是预期形态）时拒绝整个文件，由调用方给出可执行指引。
export function mergeHooks(raw, root = "", command = "", ownedExecutables = []) {
  const parsed = parseHooksDoc(raw);
  if (parsed.error) return { error: parsed.error };
  const doc = parsed.doc;
  const wanted = command || (root ? hookCommandFor(root) : HOOK_COMMAND);
  const generated = JSON.parse(defaultHooks(wanted));
  const ours = generated.hooks;

  let hooks = doc.hooks;
  if (hooks !== undefined && hooks !== null) {
    if (typeof hooks !== "object" || Array.isArray(hooks)) {
      return { error: "hooks 不是对象" };
    }
  } else {
    hooks = {};
  }

  let changed = false;
  for (const event of Object.keys(ours)) {
    const value = hooks[event];
    if (value !== undefined && value !== null && !Array.isArray(value)) {
      return { error: `${event} 不是数组` };
    }
    const groups = Array.isArray(value) ? value : [];
    const expected = ours[event];
    const match = groups.find(
      (group) =>
        isOursGroup(group, root, ownedExecutables) &&
        sameMatcher(group.matcher, expected[0].matcher),
    );

    if (match) {
      // 同 matcher 的自有组：只改命令，保留分组内用户条目与 timeout。
      if (upsertOursCommand(match, wanted, root, ownedExecutables)) changed = true;
      // 其它分组里若还有本工具条目（旧 matcher、重复安装），一并摘掉。
      const kept = [];
      for (const group of groups) {
        if (group === match) {
          kept.push(group);
          continue;
        }
        const remaining = withoutOurs(group, root, ownedExecutables);
        if (remaining === null && isOursGroup(group, root, ownedExecutables)) changed = true;
        else if (remaining !== group) changed = true;
        if (remaining !== null || !isOursGroup(group, root, ownedExecutables)) {
          kept.push(remaining);
        }
      }
      if (changed) hooks[event] = kept;
      continue;
    }

    const kept = [];
    for (const group of groups) {
      const remaining = withoutOurs(group, root, ownedExecutables);
      if (remaining !== null || !isOursGroup(group, root, ownedExecutables)) kept.push(remaining);
    }
    hooks[event] = [...kept, ...expected];
    changed = true;
  }

  if (!changed) return { content: raw, changed: false };
  doc.hooks = hooks;
  if (!("description" in doc)) doc.description = generated.description;
  return { content: JSON.stringify(doc, null, 2) + "\n", changed: true };
}

// updateHooksTemplate 升级时把本工具
// 的组整体替换为当前模板（不比较 matcher），用户组与其它事件保留。无法安全
// 合并时返回 ok=false，调用方不得写回。
export function updateHooksTemplate(raw, root = "", command = "", ownedExecutables = []) {
  const parsed = parseHooksDoc(raw);
  if (parsed.error) return { content: raw, ok: false };
  const doc = parsed.doc;
  const wanted = command || (root ? hookCommandFor(root) : HOOK_COMMAND);
  const generated = JSON.parse(defaultHooks(wanted));
  const ours = generated.hooks;
  const hooks = doc.hooks;
  if (!hooks || typeof hooks !== "object" || Array.isArray(hooks)) {
    return { content: raw, ok: false };
  }
  for (const event of Object.keys(ours)) {
    const value = hooks[event];
    if (value !== undefined && value !== null && !Array.isArray(value)) {
      return { content: raw, ok: false };
    }
  }

  let changed = false;
  for (const event of Object.keys(ours)) {
    const groups = Array.isArray(hooks[event]) ? hooks[event] : [];
    const expected = ours[event];
    const kept = [];
    for (const group of groups) {
      const remaining = withoutOurs(group, root, ownedExecutables);
      if (remaining !== null || !isOursGroup(group, root, ownedExecutables)) {
        kept.push(remaining);
      }
    }
    const next = [...kept, ...expected];
    if (JSON.stringify(groups) === JSON.stringify(next)) continue;
    hooks[event] = next;
    changed = true;
  }

  if (!changed) return { content: raw, ok: true };
  doc.hooks = hooks;
  if (!("description" in doc)) doc.description = generated.description;
  return { content: JSON.stringify(doc, null, 2) + "\n", ok: true };
}

// scrubHooks 只摘本工具的命令（裸命令或
// `<root>/specrune/bin/` 下的绝对路径）。分组里只剩我们的条目时删分组、事件
// 数组空了删事件键、hooks 对象空了删 hooks 键；顶层 description 只在仍是模板
// 原文时删。
export function scrubHooks(raw, root = "", ownedExecutables = []) {
  const parsed = parseHooksDoc(raw);
  if (parsed.error) return { error: parsed.error };
  const doc = parsed.doc;
  let changed = false;

  const hooks = doc.hooks;
  if (hooks && typeof hooks === "object" && !Array.isArray(hooks)) {
    for (const event of Object.keys(hooks)) {
      const groups = hooks[event];
      if (!Array.isArray(groups)) continue;
      const kept = [];
      for (const group of groups) {
        if (isOursGroup(group, root, ownedExecutables)) changed = true;
        const remaining = withoutOurs(group, root, ownedExecutables);
        if (remaining !== null || !isOursGroup(group, root, ownedExecutables)) {
          kept.push(remaining);
        }
      }
      if (groups.length && kept.length === 0) {
        delete hooks[event];
      } else {
        hooks[event] = kept;
      }
    }
    if (changed && Object.keys(hooks).length === 0) {
      delete doc.hooks;
    }
  }

  if (doc.description === HOOK_DESCRIPTION) {
    delete doc.description;
    changed = true;
  }

  if (!changed) return { content: raw, changed: false, fullyEmpty: false };
  const fullyEmpty = Object.keys(doc).length === 0;
  return {
    // 即便对象已空也返回规范 JSON，由调用方按
    // fullyEmpty 决定删文件；返回值本身永远是可解析的 JSON 字节。
    content: JSON.stringify(doc, null, 2) + "\n",
    changed: true,
    fullyEmpty,
  };
}

// hooksHaveOurHook 判断 hooks.json 里有没有本工具的 hook 条目。
export function hooksHaveOurHook(raw, root = "", ownedExecutables = []) {
  const parsed = parseHooksDoc(raw);
  if (parsed.error) return false;
  const hooks = parsed.doc.hooks;
  if (!hooks || typeof hooks !== "object" || Array.isArray(hooks)) return false;
  for (const value of Object.values(hooks)) {
    if (
      Array.isArray(value) &&
      value.some((group) => isOursGroup(group, root, ownedExecutables))
    ) {
      return true;
    }
  }
  return false;
}

function projectTargets(projectRoot) {
  return {
    scope: "project",
    projectRoot,
    root: join(projectRoot, ".codex"),
    statePath: join(projectRoot, ...STATE_REL.split("/")),
  };
}

function globalTargets(ctx, dir = "") {
  const home = (ctx?.env ?? process.env).CODEX_HOME || join(homedir(), ".codex");
  if (!dir && !isAbsolute(home)) throw new Error("CODEX_HOME 必须是绝对路径");
  const root = resolve(dir || home);
  if (dirname(root) === root) throw new Error("Codex 根不能是文件系统根目录");
  return { scope: "global", projectRoot: null, root, statePath: join(root, GLOBAL_STATE_FILE) };
}

// 宿主目录可能还未创建，先解析已有父目录中的别名（如 macOS 的 /var）。
function physicalRoot(path) {
  if (existsSync(path)) return realpathSync(path);
  const parent = dirname(path);
  return parent === path ? path : join(physicalRoot(parent), basename(path));
}

function sameRoot(a, b) {
  return normalizePathForCompare(physicalRoot(a)) === normalizePathForCompare(physicalRoot(b));
}

// 宿主根允许使用目录链接，但不能经由其中的链接写到其它安装范围。
function checkConfigLinks({ root, statePath }) {
  for (const path of [join(root, AGENTS_REL), join(root, HOOKS_REL), statePath]) {
    if (lstatSync(path, { throwIfNoEntry: false })?.isSymbolicLink()) {
      throw new Error(`Codex 配置是符号链接，请先检查 ${path}`);
    }
  }
}

// 用户目录可能与其它安装器共用。验证清单归属，避免 --dir 指错时按
// 其它宿主的清单清理文件。没有清单时仍可补装、识别裸 hook。
function checkGlobalTarget({ root, statePath }, ctx) {
  const physical = physicalRoot(root);
  if (dirname(physical) === physical) throw new Error("Codex 根不能是文件系统根目录");
  // .codex 可以是项目内的目录链接。无论从链接、真实路径还是项目子目录进入，
  // 只要能定位到管理同一目录的项目清单，都不能当作全局安装处理。
  const projects = new Set([dirname(root), dirname(physical), findProjectRoot(ctx?.cwd || process.cwd())]);
  for (const dir of projects) {
    const project = projectTargets(dir);
    if (existsSync(project.statePath) && sameRoot(physical, project.root)) {
      throw new Error(`全局 Codex 目录与项目安装重叠，请检查 ${root}`);
    }
  }
  const { state, error } = loadState(statePath);
  if (error) throw new Error(error);
  if (!state) return;
  if (state.hookMode !== undefined && !["plugin", "file"].includes(state.hookMode)) {
    throw Error("无法确认 Codex Hooks 来源，请检查 " + statePath);
  }
  if (state.host !== "codex" || state.protocol !== PROTOCOL || !validAgentFiles(state.files)) {
    throw new Error(`无法确认 Codex 全局安装清单，请先检查 ${statePath}`);
  }
  return state;
}

function locateTargets(opts, ctx) {
  return opts.scope === "global"
    ? globalTargets(ctx, opts.dir)
    : projectTargets(resolve(opts.dir || process.cwd()));
}

function probeInstall(opts, ctx) {
  const { root, statePath } = locateTargets(opts, ctx);
  // 即使清单损坏或是失效的链接，也要让它参与双范围冲突判定。
  const installed = Boolean(lstatSync(statePath, { throwIfNoEntry: false }));
  return { root, statePath, installed };
}

// 共享安装器按项目清单处理已登记的旧版 CLI。
// 在读取和改动文件前就排除目录链接、用户宿主根和被替换的非普通文件。
function canManageLegacyBinary(root, userRoot) {
  for (const dir of [join(root, "specrune"), join(root, "specrune", "bin")]) {
    const entry = lstatSync(dir, { throwIfNoEntry: false });
    if (!entry) return true;
    if (!entry.isDirectory() || sameRoot(dir, userRoot) || existsSync(join(dir, GLOBAL_STATE_FILE))) {
      return false;
    }
  }
  return [LEGACY_CLI, LEGACY_CLI_WINDOWS].every((rel) => {
    const entry = lstatSync(join(root, rel), { throwIfNoEntry: false });
    return !entry || entry.isFile();
  });
}

// req:codex-host#codex-native-plugin
// 范围先由共享核心按清单判定。没有 hookMode 的全局清单来自文件安装器。
function resolveTargets(opts, ctx, locks) {
  const targets = locateTargets(opts, ctx);
  let globalState;
  if (targets.scope === "global") {
    checkConfigLinks(targets);
    globalState = checkGlobalTarget(targets, ctx);
    const existing = globalState && (globalState.hookMode ?? "file");
    if (existing && opts.hookMode && opts.hookMode !== existing) {
      throw Error("切换 Hooks 来源会重复注入，请先卸载已有全局宿主（uninstall -g）。");
    }
    // #203 的文件安装即使丢了清单，也可按精确的命令归属查询和清理。
    const legacy = !globalState && opts.command !== "install" &&
      hooksHaveOurHook(readIfExists(join(targets.root, HOOKS_REL)) || "", "", [ctx.locateBinary()]);
    targets.hookMode = existing || opts.hookMode || (legacy ? "file" : "plugin");
    if (targets.hookMode === "plugin") {
      ctx.env = nativeEnvironment(ctx.env);
      targets.initProject = Boolean(opts.developer || opts.tracker);
    }
  } else {
    if (opts.hookMode === "plugin") throw Error("原生插件只支持全局安装，请使用 -g。");
    targets.hookMode = "file";
  }
  if (opts.command !== "status") {
    ctx.goalLocks = opts.dryRun ? null : locks;
    let changingCli = false;
    // 替换共享 CLI 与全局宿主同样影响调用工作树和 --dir 指定的项目。
    const checkSharedGoals = (held) => {
      const roots = new Set([ctx.cwd, opts.projectDir, targets.projectRoot].filter(Boolean).map(physicalRoot));
      for (const root of roots) checkVisibleGoals(root, held);
    };
    if (ctx.goalLocks && supportsGoal(ctx)) {
      if (opts.command === "install") {
        ctx.beforeGlobalCliChange = (current) => {
          changingCli = true;
          if (current) locks.select(ctx.env, () => current);
          // 仅首次补装时没有 CLI 可加锁。先只读排除活动回执，装完后持锁复查。
          checkSharedGoals(current ? locks : null);
        };
      }
      // 在过滤原生市场的 PATH 后选定路径。初始化、锁、技能与所有 Hook 必须一致。
      const cli = locks.select(ctx.env, opts.command === "install" ? ctx.ensureSharedCli : ctx.locateBinary);
      ctx.ensureSharedCli = ctx.locateBinary = () => cli;
    }
    if (targets.scope === "global" || changingCli) {
      checkSharedGoals(ctx.goalLocks);
    } else {
      // 全新目录由共享安装器初始化，prepareHostGoal 会在写宿主资产前再次确认。
      if (existsSync(targets.projectRoot)) checkActiveGoal(realpathSync(targets.projectRoot), ctx.goalLocks);
    }
  }
  if (targets.scope === "project") {
    checkConfigLinks(targets);
    checkProjectTarget(targets, ctx);
  } else if (ctx.goalLocks) {
    // 全局清单决定 PATH 过滤方式。在外部 CLI 返回后，必须重新核对路径与清单。
    checkConfigLinks(targets);
    if (!isDeepStrictEqual(globalState, checkGlobalTarget(targets, ctx)))
      throw Error("取得 Goal 工作树锁期间全局清单已变化，请核对 " + targets.statePath);
  }
  if (opts.command === "uninstall") readHookEvents(join(targets.root, HOOKS_REL), true);
  if (opts.command === "install") {
    // 显式项目路径可能位于另一个仓库。自动探测时保留调用点到根之间的所有层。
    const projectDir = opts.dirExplicit ? targets.projectRoot : opts.projectDir;
    const cwd = projectDir ? physicalRoot(projectDir) : ctx.cwd;
    const state = loadState(targets.statePath).state;
    if (targets.scope === "project") checkLegacyCliRecords(targets, state);
    const paths = ownedCliPaths(ctx.locateBinary(), state);
    checkHookSources({
      root: targets.root,
      user: globalTargets(ctx).root,
      cwd,
      sameRoot,
      allowProjectGoal: targets.scope === "project",
      ownsFileHook: targets.hookMode === "file"
        ? (hook) => isOursCommand(hook, legacyRoot(targets), paths)
        : undefined,
    });
  }
  return targets;
}

// --force 可以跳过内容比对，但旧程序仍须有唯一、完整的清单依据。
// 按共享安装器的路径规则找出同一目标，只接受旧安装器实际写出的相对路径。
function checkLegacyCliRecords({ root, statePath }, state) {
  if (!state) return;
  const location = (rel) => {
    const path = resolve(root, rel);
    return existsSync(path) ? realpathSync.native(path) : path;
  };
  const paths = new Set([LEGACY_CLI, LEGACY_CLI_WINDOWS].map(location));
  const seen = new Set();
  for (const file of state.files) {
    if (typeof file?.path !== "string" || !paths.has(location(file.path))) continue;
    if (!isBinaryRel(file.path) || seen.has(file.path) ||
        typeof file.sha256 !== "string" || !/^[a-f0-9]{64}$/.test(file.sha256))
      throw Error("旧版 CLI 的登记路径或摘要无效，请先核对 " + statePath);
    seen.add(file.path);
  }
  // 通用清单解析会折叠重复键。核对原文并确保本次使用的是同一份登记。
  if (seen.size && !isDeepStrictEqual(state, parseUniqueJSON(readFileSync(statePath), statePath)))
    throw Error("旧版 CLI 安装清单已变化，请先核对 " + statePath);
}

function checkProjectTarget(targets, ctx) {
  const userRoot = globalTargets(ctx).root;
  if (sameRoot(targets.root, userRoot) || existsSync(join(targets.root, GLOBAL_STATE_FILE))) {
    throw new Error(`项目 Codex 目录与用户级安装重叠，请检查 ${targets.root}`);
  }
  targets.allowLegacyBinary = canManageLegacyBinary(targets.root, userRoot);
  if (!targets.allowLegacyBinary && loadState(targets.statePath).state?.files.some((f) => isBinaryRel(f?.path))) {
    throw new Error(`旧版 Codex 二进制路径与用户配置重叠或已被替换，请检查 ${targets.statePath}`);
  }
}

// 仅项目旧版曾把 CLI 复制到宿主根下。全局不认领用户的 specrune/bin/。
function legacyRoot(targets) {
  return targets.scope === "project" && targets.allowLegacyBinary !== false ? targets.root : "";
}

function binaryUsable(path) {
  try {
    accessSync(path, constants.X_OK);
    return statSync(path).isFile();
  } catch {
    return false;
  }
}

function ownedCliPaths(bundledBinary, state) {
  return [bundledBinary, state?.cliPath].filter(
    (path) => typeof path === "string" && path !== "",
  );
}

// 命令可能指向已升级或移动的 CLI，必须从另一范围自己的清单取旧路径。
function detectOtherScope(targets, ctx) {
  const other = targets.scope === "project"
    ? globalTargets(ctx)
    : projectTargets(findProjectRoot(ctx?.cwd || process.cwd()));
  const { scope, root } = other;
  // 从 HOME 运行 -g 时，当前目录下的 .codex 就是用户目录本身。
  if (sameRoot(root, targets.root)) return { scope, root, found: [], installed: false };
  const bundledBinary = ctx?.locateBinary ? ctx.locateBinary() : locateBundledBinary();
  const ownedPaths = ownedCliPaths(bundledBinary, loadState(other.statePath).state);
  const found = [];
  for (const file of templateAgents()) {
    try {
      if (existsSync(resolveWithin(root, file.rel))) found.push(file.rel);
    } catch {
      /* 越界，跳过 */
    }
  }
  const raw = readIfExists(join(root, HOOKS_REL));
  if (raw !== null && hooksHaveOurHook(raw, legacyRoot(other), ownedPaths)) found.push(HOOKS_REL);
  if (scope === "project" && existsSync(join(root, bundledRel()))) found.push(bundledRel());
  return { scope, root, found, installed: found.length > 0 };
}

function otherScopeError(other, opts, ctx) {
  const label = other.scope === "project"
    ? "项目 .codex"
    : ctx.env.CODEX_HOME ? "全局 CODEX_HOME" : "全局 ~/.codex";
  return (
    `specrune-codex: 检测到${label} 已有 Codex 安装痕迹` +
    `（${other.found.length} 个，位于 ${other.root}）；继续安装会重复定义子代理/hook。` +
    `请先卸载: ${ctx.selfCommand()} uninstall --scope ${other.scope}；--force 只能忽略文件痕迹，不能重复注入 Hooks。\n`
  );
}

function forceWarning(other) {
  return `已按 --force 忽略 ${other.scope} 的既有安装痕迹（${other.root}）；两处并存会重复加载，请尽快清理。`;
}

// 可执行文件不一定允许读取。写宿主前确定一次，Hook、清单和安装输出共用同一结果。
function hookInfo(cli, ctx) {
  if (cli && !binaryUsable(cli)) {
    if (supportsGoal(ctx)) throw Error("无法执行选定的共享 CLI，请核对 " + cli);
    ctx.warn(missingBinaryWarning(cli));
    cli = "";
  }
  const cliPath = cli ? resolve(cli) : "";
  return { cliPath, command: hookCommandForBinary(cliPath) };
}

// 用户的 hooks.json 可能含私有命令。原子替换时不能放宽已有读取权限。
function writeHooks(ctx, targets, path, content) {
  const previous = lstatSync(path, { throwIfNoEntry: false });
  const mode = previous ? previous.mode & 0o777 : targets.scope === "global" ? 0o600 : 0o644;
  ctx.atomicWriteFile(path, content, mode);
}

function hostPlugin(targets, cli, ctx) {
  return nativeHooks({ root: targets.root, version: PKG.version, env: ctx.env, cli });
}

function mergeSessionHooks(raw, targets, ctx) {
  const { cliPath, command } = ctx.sessionHook;
  return mergeHooks(raw, legacyRoot(targets), command, ownedCliPaths(cliPath, ctx.state));
}

// 共享安装器会按旧清单清理不再分发的程序。解析链接后比较路径，独立硬链接仍能保留。
function checkLegacyCliRemoval(root, cli, state, force) {
  for (const entry of state?.files ?? []) {
    if (!isBinaryRel(entry.path)) continue;
    const path = join(root, entry.path);
    if (!existsSync(path) || realpathSync.native(path) !== realpathSync.native(cli)) continue;
    if (force || rawHash(readFileSync(path)) === entry.sha256) {
      throw Error(`本次升级将删除所选 CLI 依赖的旧项目副本 ${path}。请用 SPECRUNE_BIN 或 PATH 选择独立安装的 CLI。`);
    }
  }
}

// 插件事务在子代理和技能变动之前完成，失败时原生市场、缓存与配置由插件层回退。
function prepareComponents(targets, cli, opts, ctx) {
  if (targets.scope === "project") {
    // 自动初始化可能运行外部 CLI，写入前核对共享安装器实际加载的清单。
    checkLegacyCliRecords(targets, ctx.state);
    ctx.bundledBinary = cli;
    ctx.goal = prepareHostGoal(ctx, opts.command);
  }
  const uninstall = opts.command === "uninstall";
  if (!uninstall) {
    ctx.sessionHook = hookInfo(cli, ctx);
    if (targets.scope === "project" && ctx.sessionHook.cliPath)
      checkLegacyCliRemoval(targets.root, ctx.sessionHook.cliPath, ctx.state, opts.force);
    // 已有 Goal 时，先验证两类 Hook 能一起写回，再允许改动子代理和技能。
    if (ctx.goal && ctx.goal.action !== "created") {
      ctx.sessionMerge = mergeSessionHooks(ctx.goal.after, targets, ctx);
      if (ctx.sessionMerge.error)
        throw Error(`无法同步已有 Goal，请先核对 ${join(targets.root, HOOKS_REL)}：${ctx.sessionMerge.error}`);
    }
  }
  if (targets.hookMode !== "plugin") return;
  const plugin = hostPlugin(targets, uninstall ? undefined : cli, ctx);
  if (uninstall && !ctx.state) {
    throw Error("没有 Codex 全局宿主清单。若只安装了 Hooks，请使用 plugin uninstall。");
  }
  plugin.run(opts.command, opts.dryRun);
  const action = uninstall
    ? plugin.installed ? "removed" : "absent"
    : !plugin.installed ? "created" : plugin.incomplete ? "updated" : "unchanged";
  ctx.pluginResult = { label: plugin.pluginId, action, path: plugin.path };
}

function mergeOwnedConfig(targets, templates, opts, ctx) {
  if (targets.hookMode === "plugin") return ctx.pluginResult;
  const info = ctx.sessionHook;

  // hooks.json 是混合所有权文件：只增删本工具条目，绝不整体替换。
  const hooksAbs = join(targets.root, HOOKS_REL);
  const hooksRaw = ctx.goal ? ctx.goal.after : ctx.readIfExists(hooksAbs);
  let action = "unchanged";
  let content = null;
  if (hooksRaw === null || hooksRaw.trim() === "") {
    action = "created";
    content = defaultHooks(info.command);
  } else {
    const merged = ctx.sessionMerge ?? mergeSessionHooks(hooksRaw, targets, ctx);
    if (merged.error) {
      ctx.warn(
        `${HOOKS_REL}: ${merged.error}，已保留原文件未改动；请手工把 ` +
          `"${info.command}" 加进对应事件。`,
      );
      action = "skipped";
    } else if (merged.changed) {
      action = "updated";
      content = merged.content;
    }
  }
  if (ctx.goal && action !== "skipped") {
    const updated = content ?? hooksRaw;
    action = ctx.goal.before === updated ? "unchanged" : ctx.goal.before === null ? "created" : "updated";
    ctx.goal.commit(updated);
    return { label: "hooks", action, path: hooksAbs, goal: ctx.goal.action };
  }
  if (content !== null && !opts.dryRun) writeHooks(ctx, targets, hooksAbs, content);
  return { label: "hooks", action, path: hooksAbs };
}

function scrubOwnedConfig(targets, state, opts, ctx) {
  if (targets.hookMode === "plugin") return ctx.pluginResult;
  const bundledBinary = ctx.locateBinary ? ctx.locateBinary() : locateBundledBinary();
  const ownedPaths = ownedCliPaths(bundledBinary, state);

  // hooks.json 走键级擦除：用户其它分组、事件与顶层键必须原样留下。
  // 擦完为空才删文件。
  const hooksAbs = join(targets.root, HOOKS_REL);
  const hooksRaw = ctx.goal ? ctx.goal.after : ctx.readIfExists(hooksAbs);
  if (!ctx.goal && hooksRaw === null) return { label: "hooks", action: "absent", path: hooksAbs };
  const scrubbed = hooksRaw === null
    ? { changed: true, fullyEmpty: true }
    : scrubHooks(hooksRaw, legacyRoot(targets), ownedPaths);
  if (scrubbed.error) {
    ctx.warn(`${HOOKS_REL}: ${scrubbed.error}，未改动；请手工移除本工具的 hook 条目。`);
    return { label: "hooks", action: "skipped", path: hooksAbs };
  }
  if (ctx.goal) {
    const updated = scrubbed.fullyEmpty ? null : scrubbed.content;
    ctx.goal.commit(updated);
    const action = updated === null ? "removed" : updated === ctx.goal.before ? "unchanged" : "updated";
    return { label: "hooks", action, path: hooksAbs, removedRel: updated === null ? HOOKS_REL : undefined, goal: ctx.goal.action };
  }
  if (!scrubbed.changed) {
    return { label: "hooks", action: "unchanged", path: hooksAbs };
  }
  if (scrubbed.fullyEmpty) {
    if (!opts.dryRun) unlinkSync(hooksAbs);
    return {
      label: "hooks",
      action: "removed",
      path: hooksAbs,
      removedRel: HOOKS_REL,
    };
  }
  if (!opts.dryRun) writeHooks(ctx, targets, hooksAbs, scrubbed.content);
  return { label: "hooks", action: "updated", path: hooksAbs };
}

function installPlanLines(result, ctx) {
  const { targets, skills, stats, merge } = result;
  const info = ctx.sessionHook;
  const lines = [];
  lines.push(`[dry-run] specrune CLI: ${info.cliPath || "（未找到，运行时回退 PATH）"}`);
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
  if (merge?.goal) lines.push(`[dry-run] specrune-goal: ${merge.goal} ${join(targets.root, "skills/specrune-goal")}`);
  if (merge && targets.hookMode === "plugin") lines.push(`[dry-run] 原生插件 ${merge.label}`);
  if (merge && (merge.action === "created" || merge.action === "updated")) {
    lines.push(`[dry-run] ${merge.action === "created" ? "写入" : "更新"} ${merge.path}`);
  }
  lines.push(`[dry-run] 写状态 ${targets.statePath}`);
  return lines.join("\n") + "\n";
}

function targetLabel(targets) {
  return targets.projectRoot ? `项目根: ${targets.projectRoot}` : `宿主根: ${targets.root}`;
}

function installSummary(result, ctx) {
  const { targets, skills, stats, merge, opts } = result;
  const info = ctx.sessionHook;
  const prefix = opts.dryRun ? "[dry-run] " : "";
  const stale = stats.stale.length > 0 ? ` / 清理 ${stats.stale.length}` : "";
  return (
    `${prefix}specrune-codex ${PKG.version}（scope=${targets.scope}）\n` +
    `  ${targetLabel(targets)}\n` +
    `  状态文件: ${targets.statePath}\n` +
    `  CLI: global（${info.cliPath || "PATH 回退"}）\n` +
    `  技能: ${skills ? `${skills.scope} ${skills.sharedRoot}` : "未安装（CLI 不可用或失败）"}\n` +
    (merge?.goal ? `  specrune-goal: ${merge.goal}\n` : "") +
    `  hook 命令: ${info.command}\n` +
    `  新增 ${stats.created.length} / 更新 ${stats.updated.length} / 未变 ${stats.unchanged.length} / 保留 ${stats.skipped.length}${stale}\n` +
    `  hooks: ${merge?.action ?? "unchanged"}${targets.hookMode === "plugin" ? " " + merge.label : ""}\n` +
    (merge?.action === "skipped" ? "" : "  请在 Codex 的 /hooks 中审阅并信任 SpecRune Hooks。\n")
  );
}

function uninstallSummary(result) {
  const { targets, skill, scrub, removed, kept, opts } = result;
  const prefix = opts.dryRun ? "[dry-run] " : "";
  const lines = [
    `${prefix}specrune-codex 卸载（scope=${targets.scope}）`,
    `  ${targetLabel(targets)}`,
    `  技能: ${skill.record ? `${skill.record.scope} ${skill.record.sharedRoot}` : "未变更（CLI 不可用或失败）"}`,
    `  删除 ${removed.length} / 保留 ${kept.length}`,
    `  hooks: ${scrub?.action ?? "absent"}${targets.hookMode === "plugin" ? " " + scrub.label : ""}`,
  ];
  if (scrub?.goal) lines.push(`  specrune-goal: ${scrub.goal}`);
  for (const rel of removed) lines.push(`  - ${rel}`);
  return lines.join("\n") + "\n";
}

function legacyBinaryStatus(targets, state) {
  if (!targets.allowLegacyBinary) return null;
  // 二进制即使不在状态里（旧版状态、手工删过状态）也要单独报告：它决定 hook
  // 绝对路径是否还指向一个真实可执行文件。
  const binaryAbs = join(targets.root, ...bundledRel().split("/"));
  const binaryExisting = readTemplateExisting(binaryAbs, true);
  const binaryEntry = state?.files.find((entry) => entry.path === bundledRel());
  let binaryState = "missing";
  if (binaryExisting !== null) {
    binaryState = !binaryEntry
      ? "present"
      : hashContent(binaryExisting) === binaryEntry.sha256
        ? "ok"
        : "modified";
  }
  return { path: binaryAbs, present: binaryExisting !== null, state: binaryState };
}

// 保持已有项目 status --json 的字段顺序。
function fileStatus(targets, state, ctx) {
  const bundledBinary = ctx.locateBinary ? ctx.locateBinary() : locateBundledBinary();
  const ownedPaths = ownedCliPaths(bundledBinary, state);
  const hooksAbs = join(targets.root, HOOKS_REL);
  const hooksRaw = ctx.readIfExists(hooksAbs);
  let hooksCommand = null;
  if (hooksRaw !== null) {
    const parsed = parseHooksDoc(hooksRaw);
    if (!parsed.error) {
      outer: for (const groups of Object.values(parsed.doc.hooks ?? {})) {
        if (!Array.isArray(groups)) continue;
        for (const group of groups) {
          if (!Array.isArray(group?.hooks)) continue;
          for (const entry of group.hooks) {
            if (isOursCommand(entry, legacyRoot(targets), ownedPaths)) {
              hooksCommand = entry.command;
              break outer;
            }
          }
        }
      }
    }
  }
  return {
    path: hooksAbs,
    present: hooksRaw !== null,
    hook: hooksRaw !== null && hooksHaveOurHook(hooksRaw, legacyRoot(targets), ownedPaths),
    command: hooksCommand,
  };
}

function pluginStatus(targets, ctx) {
  const cli = ctx.locateBinary();
  const plugin = hostPlugin(targets, cli, ctx);
  const ready = plugin.installed && !plugin.incomplete;
  return {
    goal: plugin.goal,
    pluginId: plugin.pluginId,
    path: plugin.path,
    present: plugin.installed,
    hook: ready,
    incomplete: plugin.incomplete || Boolean(ctx.state && !plugin.installed),
    command: ready ? hookCommandForBinary(cli) : null,
  };
}

function statusPayload(targets, state, ctx, payload) {
  const { goal, ...hooks } = targets.hookMode === "plugin"
    ? pluginStatus(targets, ctx)
    : { ...fileStatus(targets, state, ctx), goal: targets.projectRoot && goalStatus(targets.projectRoot, ctx) };
  return {
    scope: targets.scope,
    projectRoot: targets.projectRoot,
    root: payload.root,
    statePath: payload.statePath,
    installed: Boolean(payload.installed) || hooks.hook || Boolean(state && hooks.incomplete),
    protocol: payload.protocol,
    version: payload.version,
    cli: payload.cli,
    cliPath: state?.cliPath ?? null,
    files: payload.files,
    binary: legacyBinaryStatus(targets, state),
    hookMode: targets.hookMode,
    hooks,
    ...(goal ? { goal } : {}),
    skills: payload.skills,
    otherScope: payload.otherScope,
  };
}

function statusSummary(payload, targets, ctx) {
  const other = payload.otherScope || {
    scope: "global",
    root: null,
    installed: false,
    found: [],
  };
  const hooks = payload.hooks;
  const lines = [
    `scope: ${payload.scope}`,
    ...(payload.projectRoot ? [`项目根: ${payload.projectRoot}`] : []),
    `宿主根: ${payload.root}`,
    `状态文件: ${payload.statePath}`,
    `CLI: ${payload.cli ?? "unknown"}${payload.cliPath ? `（${payload.cliPath}）` : ""}`,
    `技能: ${core.skillsLabel(payload.skills)}`,
    `其它 scope: ${other.scope} ${other.root} — ${
      other.installed ? `已安装（${other.found.length} 个文件）` : "未安装"
    }`,
  ];
  const { goal } = payload;
  if (goal) {
    const state = goal.supported ? (goal.installed ? "已安装" : "未安装") : "当前平台不支持原生 Goal";
    lines.push(`specrune-goal: ${goal.error ?? state}，PreToolUse ${goal.hook ? "已挂载" : "未挂载"}`);
  }
  if (payload.binary) {
    const binary = payload.binary;
    const label = binary.present
      ? `${binary.path}（${binary.state}）`
      : "缺失（新版不复制，hook 指向全局 CLI）";
    lines.push(`旧版宿主目录二进制: ${label}`);
  }
  lines.push(`hook 命令: ${hooks.command ?? "未挂载"}`);
  if (!payload.installed) {
    const suffix = ctx.state === null && !ctx.stateError ? "（无状态文件）" : "";
    lines.push(`状态: 未安装${suffix}`);
    return lines.join("\n") + "\n";
  }
  lines.push(
    `状态: 已安装（specrune-codex ${payload.version ?? "-"}，protocol ${payload.protocol ?? "-"}）`,
  );
  for (const file of payload.files) {
    const label = { ok: "正常", modified: "已修改", missing: "缺失" }[file.state] || file.state;
    lines.push(`  ${file.path}: ${label}`);
  }
  lines.push(`  ${hooks.pluginId ?? HOOKS_REL}: ${hooks.incomplete ? "待修复，请重跑 install" : hooks.hook ? "已挂载" : "未挂载"}`);
  return lines.join("\n") + "\n";
}

// legacyAgentRels 报旧 CLI 写的下划线文件落位。它们与插件当前安装的连字符
// 文件同名（TOML 的 name 字段相同），两套都在会让 Codex 看到重复子代理定义。
//
// 命名不合 `specrune-<role>.toml` 约定的文件推导不出旧落位：跳过而不是原样
// 保留相对路径，否则刚装好的当前文件会被当成 legacy 误报。
function legacyAgentRels() {
  const out = [];
  for (const file of templateAgents()) {
    const match = /^specrune-([a-z0-9]+)\.toml$/.exec(basename(file.rel));
    if (match) out.push({ rel: `${AGENTS_REL}/specrune_${match[1]}.toml` });
  }
  return out;
}

function warnLegacyAgents(targets, warnings) {
  const found = [];
  for (const file of legacyAgentRels()) {
    if (existsSync(resolveWithin(targets.root, file.rel))) found.push(file.rel);
  }
  if (found.length > 0) {
    warnings.push(
      `检测到旧 CLI 写过的 Codex 子代理（${found.join(", ")}）；它们会与本次安装重复定义同名子代理。` +
        `请手工删除这些旧文件（保留内容已改过的）。`,
    );
  }
}

const adapter = {
  name: "codex",
  displayName: "specrune-codex",
  command: "specrune-codex",
  packageName: "specrune-codex",
  version: PKG.version,
  protocol: PROTOCOL,
  coreVersion: REQUIRED_CORE_VERSION,
  moduleUrl: import.meta.url,
  usage: USAGE,
  rootLabel: "宿主根",
  defaultScope: "global",
  freshScope: (opts) => opts.dirExplicit || opts.developer || opts.tracker ? "project" : "global",
  options: [{ name: "--hooks", key: "hookMode", default: "" }],
  validateOptions(opts) {
    if (opts.hookMode && (opts.command !== "install" || !["plugin", "file"].includes(opts.hookMode)))
      throw new core.UsageError("--hooks 仅用于 install，取值为 plugin 或 file");
    if (opts.scopeExplicit && opts.scope === "project" && opts.hookMode === "plugin")
      throw new core.UsageError("项目安装只能使用 --hooks file");
  },
  beforeInstall: prepareComponents,
  beforeUninstall: prepareComponents,
  probeInstall,
  resolveTargets,
  isBinaryRel,
  templateFiles,
  detectOtherScope,
  otherScopeError,
  forceWarning,
  missingBinaryWarning,
  mergeOwnedConfig,
  scrubOwnedConfig,
  stateFields(result, ctx) {
    const cli = { cli: "global", cliPath: ctx.sessionHook.cliPath };
    return result.targets.scope === "global" ? { ...cli, host: "codex", hookMode: result.targets.hookMode } : cli;
  },
  installPlanLines,
  installSummary,
  uninstallSummary,
  statusPayload,
  statusSummary,
  legacyWarnings: warnLegacyAgents,
};

// 实际范围由共享核心决定。每次调用独立持锁，覆盖 resolveTargets 至共享技能和清单写回。
function hostInstaller(locks) {
  return createInstaller({ ...adapter, resolveTargets: (opts, ctx) => resolveTargets(opts, ctx, locks) });
}

const installer = createInstaller(adapter);
export const { parse } = installer;

// 编程调用可跳过命令行解析，仍须走安装互斥检测。
function changeHost(command, opts) {
  const locks = new GoalLocks();
  try {
    return hostInstaller(locks)[command]({ ...opts, command });
  } finally {
    locks.close();
  }
}

export function install(opts) {
  return changeHost("install", opts);
}

export function uninstall(opts) {
  return changeHost("uninstall", opts);
}

export function status(opts) {
  return installer.status({ ...opts, command: "status" });
}

export async function main(argv = process.argv.slice(2)) {
  const locks = new GoalLocks();
  try {
    if (argv[0] === "goal") return goalCommand(argv.slice(1), { core, locks });
    if (argv[0] !== "plugin") return await hostInstaller(locks).main(argv);
    return pluginCommand(argv.slice(1), { core, locks, sameRoot, version: PKG.version });
  } finally {
    locks.close();
  }
}
export { adapter };
