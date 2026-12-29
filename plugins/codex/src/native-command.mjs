// req:codex-host#codex-native-plugin
// plugin 是独立的用户操作，不能落入宿主安装器的默认 install、自动 init 或 --force。
import { accessSync, constants, existsSync, lstatSync, readdirSync, readFileSync, statSync } from "node:fs";
import { homedir } from "node:os";
import { basename, delimiter, dirname, isAbsolute, join, resolve } from "node:path";
import { configView } from "./native-config.mjs";
import { codexPlugin, pluginId } from "./native-plugin.mjs";
import { supportsGoal } from "./bundle.mjs";
import { defaultHooks, hookCommandForBinary } from "./session-hooks.mjs";

export const pluginUsage = `specrune-codex plugin — 管理当前用户的原生 Hooks 和受支持平台上的 Goal
  specrune-codex plugin install   [--dry-run]
  specrune-codex plugin status    [--json]
  specrune-codex plugin uninstall [--dry-run]`;

function userRoot() {
  const home = process.env.CODEX_HOME || join(homedir(), ".codex");
  if (!isAbsolute(home) || dirname(resolve(home)) === resolve(home))
    throw Error("CODEX_HOME 必须是用户目录的绝对路径");
  return resolve(home);
}

function readConfig(path) {
  try {
    if (!statSync(path).isFile()) throw Error("配置不是文件，请核对 " + path);
    return readFileSync(path, "utf8");
  } catch (error) {
    if (error.code === "ENOENT") return "";
    throw error;
  }
}

// 只取原生登记表。hooks.state 里可能一直留有曾经信任过的插件名。
function checkRegistrations(config, path, allowSelf) {
  let inPlugins = false;
  for (const line of config.split(/\r?\n/)) {
    if (/^\s*\[/.test(line)) inPlugins = /^\s*\[\s*plugins\s*\]/.test(line);
    if (!inPlugins && !/^\s*\[?\s*plugins\s*[.=]/.test(line)) continue;
    if (/^\s*#/.test(line)) continue;
    for (const [, id] of line.matchAll(/["'](specrune@[^"'\s:]+)["']\s*[.=\]]/g)) {
      if (!allowSelf || id !== pluginId)
        throw Error(`已登记 Codex 插件 ${id}，请先卸载以免重复注入。配置文件 ${path}`);
    }
  }
}

// Codex 加载到工作树根，嵌套的 .specrune/ 只决定任务目录。直接检查
// .git 标记（含 worktree 文件），避免依赖执行时 PATH 中恰好有 git。
function projectConfigs(start) {
  const dirs = [];
  let fallback = 0;
  for (let dir = start; ; dir = dirname(dir)) {
    dirs.push(join(dir, ".codex"));
    if (existsSync(join(dir, ".git"))) return dirs;
    if (!fallback && existsSync(join(dir, ".specrune"))) fallback = dirs.length;
    if (dir === dirname(dir)) return dirs.slice(0, fallback || 1);
  }
}

// 全局插件只能检查调用目录可见的项目，不推测其他仓库的运行状态。
export function checkVisibleGoals(cwd, locks) {
  for (const dir of projectConfigs(cwd)) {
    const root = dirname(dir);
    if (statSync(root, { throwIfNoEntry: false })) checkActiveGoal(root, locks);
  }
}

// JSON.parse 会覆盖重复键。先校验语法，再按对象边界核对解码后的键名。
export function parseUniqueJSON(raw, file = "hooks.json") {
  const text = typeof raw === "string"
    ? raw
    : new TextDecoder("utf-8", { fatal: true, ignoreBOM: true }).decode(raw);
  const value = JSON.parse(text);
  const stack = [];
  const tokens = /"(?:[^"\\]|\\.)*"\s*:?|[{}\[\]]|[^\s{}\[\],":]+/g;
  for (const [token] of text.matchAll(tokens)) {
    if (token === "}" || token === "]") {
      stack.pop();
      continue;
    }
    if (stack.length > 128) throw Error(file + " 嵌套过深");
    if (token === "{") stack.push(new Set());
    else if (token === "[") stack.push(null);
    else if (token.endsWith(":")) {
      const key = JSON.parse(token.slice(0, -1));
      const keys = stack.at(-1);
      if (keys.has(key) || /[\ud800-\udfff]/u.test(key)) throw Error(file + " 含重复或无效字段，请先核对");
      keys.add(key);
    }
  }
  return value;
}

function readGoalReceipt(file) {
  const bytes = readFileSync(file);
  if (bytes.length > 1024 * 1024) throw Error("Goal 回执过大，请核对 " + file);
  try {
    const state = parseUniqueJSON(bytes, file);
    if (state && !Array.isArray(state) && typeof state === "object") return state;
  } catch {
    // 不把回执内容带进解析错误。
  }
  throw Error("Goal 回执无效或含重复字段，请核对 " + file);
}

export function checkActiveGoal(root, locks) {
  // 首次 pin 尚未创建回执目录。先锁工作树根，再与既有运行时及其子进程共享目录锁。
  // 只读预览和首次补装 CLI 前的预检传 null。直接调用底层 adapter 也不能跳过互斥。
  if (locks === undefined) throw Error("缺少 Goal 工作树锁，请通过 Codex 安装器执行");
  locks?.acquire(root);
  let dir = root;
  for (const part of [".specrune", ".runtime", "codex-goal"]) {
    dir = join(dir, part);
    const stat = lstatSync(dir, { throwIfNoEntry: false });
    if (!stat) return;
    if (!stat.isDirectory()) throw Error("Goal 状态路径不是目录或为符号链接，请核对 " + dir);
  }
  locks?.acquire(dir);
  for (const name of readdirSync(dir)) {
    if (!name.endsWith(".json")) continue;
    const file = join(dir, name);
    const stat = lstatSync(file);
    if (!stat.isFile()) throw Error("Goal 回执不是普通文件或为符号链接，请核对 " + file);
    // 同 Go Hook 的回执上限。过大时无法确认已释放，不得移除正在使用的插件。
    if (stat.size > 1024 * 1024) throw Error("Goal 回执过大，请核对 " + file);
    const state = readGoalReceipt(file);
    if (!["released", "archived"].includes(state?.phase))
      throw Error("仍有活动或需要恢复的 Goal，请先核对 " + file);
  }
}

// 识别 CLI 和旧版处理器以防重复注入。具体归属仍由项目清单精确校验。
export function isGoalHookCommand(command) {
  return typeof command === "string" &&
    (/(?:^|[/\\])skills[/\\]specrune-goal[/\\]scripts[/\\](?:hook\.py|specrune-goal)\b/.test(command) ||
      /(?:^|\s)(?:specrune|\/\S+|"(?:\\.|[^"\\])+"|'[^']+')\s+goal\s+hook\b/.test(command));
}

// 文件模式遇到语法错误时保留原文并告警。语法合法但有歧义的文件必须阻止写入。
export function readHookEvents(path, keepInvalid, raw = readConfig(path)) {
  if (!raw.trim()) return {};
  try {
    return parseUniqueJSON(raw, path)?.hooks ?? {};
  } catch (error) {
    if (!(error instanceof SyntaxError)) throw error;
    if (keepInvalid) return {};
    throw Error("无法解析 Codex Hooks，请先核对 " + path);
  }
}

// 两种入口共享同一套来源检查。文件安装只允许在目标文件中更新已认领的命令。
export function checkHookSources({
  root, cwd, user = root, ownsFileHook, sameRoot, allowProjectGoal = false, targetHooks,
}) {
  const directories = new Set([root, user, ...projectConfigs(cwd)]);
  for (const dir of directories) {
    // 先核对安装目标，再跳过指回它的别名，如 macOS 的 /var 与 /private/var。
    if (dir !== root && sameRoot?.(dir, root)) continue;
    const config = join(dir, "config.toml");
    const text = configView(readConfig(config));
    checkRegistrations(text, config, !ownsFileHook && dir === root);
    for (const match of text.matchAll(/(?:^|[,{.])\s*command\s*=\s*("(?:\\.|[^"\\])*")/gm)) {
      const command = JSON.parse(match[1]);
      if (command.includes("codex-hook") || isGoalHookCommand(command))
        throw Error("已有 codex-hook 或 Goal Hook，请先处理以免重复注入。配置文件 " + config);
    }
    const path = join(dir, "hooks.json");
    const events = dir === root
      ? readHookEvents(path, Boolean(ownsFileHook), targetHooks)
      : readHookEvents(path);
    for (const [event, groups] of Object.entries(events)) {
      if (!Array.isArray(groups)) continue;
      for (const group of groups) {
        if (!Array.isArray(group?.hooks)) continue;
        for (const entry of group.hooks) {
          const goal = isGoalHookCommand(entry?.command);
          if (!goal && /\bcodex-hook\b/.test(entry?.command) && !(dir === root && ownsFileHook?.(entry, event, group)))
            throw Error("已有 codex-hook，请先处理以免重复注入。配置文件 " + path);
          if (goal && !(allowProjectGoal && dir === root && event === "PreToolUse"))
            throw Error("已有 Goal Hook，请先处理以免重复注入。配置文件 " + path);
        }
      }
    }
  }
}

function executable(file) {
  try {
    accessSync(file, constants.X_OK);
    return statSync(file).isFile();
  } catch {
    return false;
  }
}

function codexExecutable(dirs) {
  if (process.platform === "darwin")
    dirs.push(
      "/Applications/Codex.app/Contents/Resources",
      "/Applications/ChatGPT.app/Contents/Resources/codex-cli/CodexCLI.app/Contents/MacOS",
    );
  const names = process.platform === "win32" ? ["codex.exe", "codex.cmd"] : ["codex"];
  return dirs.flatMap((dir) => names.map((name) => join(dir, name))).find(executable);
}

// npm exec 会把项目和临时缓存的 .bin 放在 PATH 前面。全局 Hooks 不能引用这些路径。
export function nativeEnvironment(env) {
  const dirs = (env.PATH || "")
    .split(delimiter)
    .filter((dir) => isAbsolute(dir) && basename(dir) !== ".bin");
  return { ...env, PATH: dirs.join(delimiter) };
}

export function nativeHooks({ root, version, cli, env }) {
  const codex = codexExecutable(env.PATH.split(delimiter).filter(Boolean));
  const hooks = cli && isAbsolute(cli) && executable(cli)
    ? JSON.parse(defaultHooks(hookCommandForBinary(cli)))
    : undefined;
  const plugin = codexPlugin({ root, version, cli, hooks, codex });
  return {
    ...plugin,
    pluginId,
    run(verb, dryRun) {
      if (verb === "install" && !hooks)
        throw Error("请先安装共享 SpecRune CLI，或设置 SPECRUNE_BIN 为可执行文件的绝对路径");
      if (!codex && (verb === "install" || plugin.installed))
        throw Error("找不到支持插件管理的 Codex CLI。使用文件安装可指定 -g --hooks file。");
      if (!dryRun) plugin[verb]();
    },
  };
}

export function pluginCommand(args, { core, locks, version, sameRoot }) {
  const [verb, flag] = args;
  if (args.length === 1 && ["-h", "--help"].includes(verb)) {
    console.log(pluginUsage);
    return 0;
  }
  if (
    !["install", "uninstall", "status"].includes(verb) ||
    args.length > 2 ||
    (args.length === 2 && flag !== (verb === "status" ? "--json" : "--dry-run"))
  ) {
    console.error(pluginUsage);
    return 2;
  }
  const root = userRoot();
  const env = nativeEnvironment(process.env);
  const locate = () => core.resolveGlobalCli({ env, exists: executable })?.path;
  const cli = verb !== "status" && !flag && supportsGoal()
    ? locks.select(env, locate)
    : verb === "uninstall" ? undefined : locate();
  if (verb !== "status") checkVisibleGoals(process.cwd(), flag ? null : locks);
  if (verb === "install") {
    checkHookSources({ root, cwd: process.cwd(), sameRoot });
  }
  const plugin = nativeHooks({ root, version, cli: verb === "uninstall" ? undefined : cli, env });
  const { installed, incomplete, path, goal } = plugin;
  if (verb === "status") {
    if (flag === "--json") console.log(JSON.stringify({ pluginId, installed, incomplete, path, goal }));
    else
      console.log(
        pluginId + " " + (!installed ? "未安装" : incomplete ? "待修复" : "已安装") + "\n" + path,
      );
    return 0;
  }
  plugin.run(verb, flag === "--dry-run");
  const action = verb === "install" ? "安装或修复" : "卸载";
  console.log((flag ? "[dry-run] " : "") + action + " " + pluginId + "\n" + path);
  console.log("保留已有共享 Skills 和子代理。");
  if (verb === "install") {
    console.log(
      "SessionStart、UserPromptSubmit、SubagentStart 都调用 " + hookCommandForBinary(cli),
    );
    console.log(goal.supported
      ? "包含 specrune-goal 技能和 Bash PreToolUse。"
      : "当前平台不支持原生 Goal，仅安装三个会话事件。");
    console.log("请在 Codex /hooks 中核对并信任这些事件，再新开会话。其他项目如有旧版注册，请先清理。");
  }
  return 0;
}
