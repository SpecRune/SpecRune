// req:codex-host#codex-native-plugin
// plugin 是独立的用户操作，不能落入宿主安装器的默认 install、自动 init 或 --force。
import { accessSync, constants, existsSync, readFileSync, statSync } from "node:fs";
import { homedir } from "node:os";
import { basename, delimiter, dirname, isAbsolute, join, resolve } from "node:path";
import { configView } from "./native-config.mjs";
import { codexPlugin, pluginId } from "./native-plugin.mjs";

export const pluginUsage = `specrune-codex plugin — 只管理当前用户的三个原生 Hooks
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
export function projectConfigs(start) {
  const dirs = [];
  let fallback = 0;
  for (let dir = start; ; dir = dirname(dir)) {
    dirs.push(join(dir, ".codex"));
    if (existsSync(join(dir, ".git"))) return dirs;
    if (!fallback && existsSync(join(dir, ".specrune"))) fallback = dirs.length;
    if (dir === dirname(dir)) return dirs.slice(0, fallback || 1);
  }
}

// 两种入口共享同一套来源检查。文件安装只允许在目标文件中更新已认领的命令。
export function checkHookSources({ root, cwd, user = root, ownsFileHook, sameRoot }) {
  const directories = new Set([root, user, ...projectConfigs(cwd)]);
  for (const dir of directories) {
    // 先核对安装目标，再跳过指回它的别名，如 macOS 的 /var 与 /private/var。
    if (dir !== root && sameRoot?.(dir, root)) continue;
    const config = join(dir, "config.toml");
    const text = configView(readConfig(config));
    checkRegistrations(text, config, !ownsFileHook && dir === root);
    if (/(?:^|[,{.])\s*command\s*=\s*"(?:\\.|[^"\\])*codex-hook/m.test(text))
      throw Error("已有 codex-hook，请先处理以免重复注入。配置文件 " + config);
    const path = join(dir, "hooks.json");
    const raw = readConfig(path);
    if (!raw.trim()) continue;
    let events;
    try {
      events = JSON.parse(raw)?.hooks ?? {};
    } catch {
      // 文件模式遇到不可解析的目标文件会保留原文并告警。
      if (dir === root && ownsFileHook) continue;
      throw Error("无法解析 Codex Hooks，请先核对 " + path);
    }
    for (const groups of Object.values(events)) {
      if (!Array.isArray(groups)) continue;
      for (const group of groups) {
        if (
          Array.isArray(group?.hooks) &&
          group.hooks.some((h) =>
            /\bcodex-hook\b/.test(h?.command) && !(dir === root && ownsFileHook?.(h))
          )
        )
          throw Error("已有 codex-hook，请先处理以免重复注入。配置文件 " + path);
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

export function nativeHooks({ root, version, cli, env, defaultHooks, hookCommandForBinary }) {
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

export function pluginCommand(args, { core, version, defaultHooks, hookCommandForBinary, sameRoot }) {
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
  if (verb === "install") {
    checkHookSources({ root, cwd: process.cwd(), sameRoot });
  }
  const env = nativeEnvironment(process.env);
  const cli =
    verb === "uninstall" ? undefined : core.resolveGlobalCli({ env, exists: executable })?.path;
  const plugin = nativeHooks({ root, version, cli, env, defaultHooks, hookCommandForBinary });
  const { installed, incomplete, path } = plugin;
  if (verb === "status") {
    if (flag === "--json") console.log(JSON.stringify({ pluginId, installed, incomplete, path }));
    else
      console.log(
        pluginId + " " + (!installed ? "未安装" : incomplete ? "待修复" : "已安装") + "\n" + path,
      );
    return 0;
  }
  plugin.run(verb, flag === "--dry-run");
  const action = verb === "install" ? "安装或修复" : "卸载";
  console.log((flag ? "[dry-run] " : "") + action + " " + pluginId + "\n" + path);
  console.log("保留已有 Skills 和子代理。");
  if (verb === "install") {
    console.log(
      "SessionStart、UserPromptSubmit、SubagentStart 都调用 " + hookCommandForBinary(cli),
    );
    console.log(
      "请在 Codex /hooks 中核对并信任三个事件，再新开会话。其他项目如有旧版注册，请先清理。",
    );
  }
  return 0;
}
