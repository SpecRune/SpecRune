// req:codex-host#codex-native-plugin
// plugin 是独立的用户操作，不能落入宿主安装器的默认 install、自动 init 或 --force。
import { accessSync, constants, readFileSync, statSync } from "node:fs";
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

export function checkProjectInstall(projectCodex) {
  for (const dir of new Set([userRoot(), projectCodex])) {
    const path = join(dir, "config.toml");
    checkRegistrations(configView(readConfig(path)), path, false);
  }
}

function checkHookSources(root, project) {
  const directories = new Set([root]);
  // 从子目录调用时，工作目录和仓库根之间也可能有独立的 .codex。
  for (let dir = process.cwd(); ; dir = dirname(dir)) {
    directories.add(join(dir, ".codex"));
    if (dir === project || dirname(dir) === dir) break;
  }
  for (const dir of directories) {
    const config = join(dir, "config.toml");
    const text = configView(readConfig(config));
    checkRegistrations(text, config, dir === root);
    if (/(?:^|[,{.])\s*command\s*=\s*"(?:\\.|[^"\\])*codex-hook/m.test(text))
      throw Error("已有 codex-hook，请先处理以免重复注入。配置文件 " + config);
    const path = join(dir, "hooks.json");
    const raw = readConfig(path);
    if (!raw.trim()) continue;
    let events;
    try {
      events = JSON.parse(raw).hooks ?? {};
    } catch {
      throw Error("无法解析 Codex Hooks，请先核对 " + path);
    }
    for (const groups of Object.values(events)) {
      if (!Array.isArray(groups)) continue;
      for (const group of groups) {
        if (
          Array.isArray(group?.hooks) &&
          group.hooks.some((h) => /\bcodex-hook\b/.test(h?.command))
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

export function pluginCommand(args, { core, version, defaultHooks, hookCommandForBinary }) {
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
  if (verb === "install") checkHookSources(root, core.detectProjectRoot(process.cwd()));

  // npm exec 会把项目和临时缓存的 .bin 放在 PATH 前面。全局 Hooks 不能引用这些路径。
  const dirs = (process.env.PATH || "")
    .split(delimiter)
    .filter((dir) => isAbsolute(dir) && basename(dir) !== ".bin");
  const env = { ...process.env, PATH: dirs.join(delimiter) };
  const cli =
    verb === "uninstall" ? undefined : core.resolveGlobalCli({ env, exists: executable })?.path;
  if (verb === "install" && (!cli || !isAbsolute(cli)))
    throw Error("请先安装共享 SpecRune CLI，或设置 SPECRUNE_BIN 为绝对路径");
  const hooks = cli && JSON.parse(defaultHooks(hookCommandForBinary(cli)));
  const codex = codexExecutable(dirs);
  const plugin = codexPlugin({ root, version, cli, hooks, codex });
  const { installed, incomplete, path } = plugin;
  if (verb === "status") {
    if (flag === "--json") console.log(JSON.stringify({ pluginId, installed, incomplete, path }));
    else
      console.log(
        pluginId + " " + (!installed ? "未安装" : incomplete ? "待修复" : "已安装") + "\n" + path,
      );
    return 0;
  }
  if (!codex && (verb === "install" || installed)) throw Error("找不到支持插件管理的 Codex CLI");
  if (flag !== "--dry-run") plugin[verb]();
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
