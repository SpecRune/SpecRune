// 通用编排在包内 lib/installer-core.mjs；
// 这里只保留 OpenCode 的落点、模板与互斥探针。
import { existsSync, readFileSync, readdirSync } from "node:fs";
import { homedir } from "node:os";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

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
          "请重新安装本插件（npx specrune-opencode install；想把安装器常驻时用 npm i -g specrune-opencode）。" +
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
  resolveWithin,
} = core;

const HERE = dirname(fileURLToPath(import.meta.url));
const PKG_ROOT = resolve(HERE, "..");
const PKG = JSON.parse(readFileSync(join(PKG_ROOT, "package.json"), "utf8"));

// protocol 是后端钩子帧协议的版本，不是产品版本。插件只检查它，产品命令可以
// 自由演进而不打断已装插件（.specrune/spec/guides/agent-plugin-contract.md）。
const PROTOCOL = 1;

// 插件声明编写时依赖的 installer-core API 版本。必须写字面量：从核心导入
// 会让声明永远等于当前核心，旧插件在新核心上就无法被拦下。
const REQUIRED_CORE_VERSION = 1;

// plugin.ts 里的带引号占位符。带引号替换才能整体换成 JSON 字面量，同时借
// JSON.stringify 处理 Windows 路径的反斜杠转义。
const BUNDLED_PLACEHOLDER = '"__SPECRUNE_BUNDLED_BIN__"';

// locateBundledBinary 以本模块为锚解析平台二进制：适配器自己的依赖树决定
// 查找起点，不能换成共享核心的位置。
export function locateBundledBinary() {
  return core.locateBundledBinary({ anchor: import.meta.url });
}

export { contentHash };

// injectBundledBinary 把插件源里的占位符换成解析到的绝对路径。未找到时注入
// 空串：运行时把空串视为「未注入」，继续走 npm 平台包与 PATH 档。
export function injectBundledBinary(source, binPath) {
  return source.replace(BUNDLED_PLACEHOLDER, JSON.stringify(binPath || ""));
}

export const PLUGIN_REL = "plugins/specrune.ts";
const GOAL_SKILL = "skills/specrune-goal/SKILL.md";
const AGENTS_REL = "agents";
const COMMANDS_SRC = "commands";
const COMMANDS_REL = "commands/specrune";
const GLOBAL_STATE_FILE = "specrune-install.json";
const PROJECT_STATE_REL = ".specrune/.state/plugins/opencode.json";

const RUNTIME_HINT =
  "安装状态仅涵盖受管文件，未验证插件加载。若使用 OpenCode 1.18.13（旧版 server() 入口），请升级到 2.x。\n" +
  "设置 SPECRUNE_PLUGIN_DEBUG=1 后重启，在已初始化的项目中发消息并检查「注入 STABLE」日志。";
const SCOPE_CONFLICT = "两处的同名命令或代理可能冲突。";

const USAGE = `specrune-opencode — 把 SpecRune 的 OpenCode 插件装进宿主目录

用法:
  specrune-opencode install   [-g | --scope global|project] [--dir <路径>] [--developer <名字>] [--tracker local|online] [--tracker-type <类型>] [--tracker-owner <所有者>] [--tracker-project <名>] [--tracker-token-env <V>] [--tracker-base-url <URL>] [--dry-run] [--force]
  specrune-opencode uninstall [-g | --scope global|project] [--dir <路径>] [--dry-run] [--force]
  specrune-opencode status    [-g | --scope global|project] [--dir <路径>] [--json]

选项:
  -g                       等价 --scope global；不能与 --scope 同时出现
  --scope global|project   安装范围，默认 project
                           project 写 <项目根>/.opencode/
                           global 写 ~/.config/opencode/（--dir 可覆盖配置根，便于测试）
  --dir <路径>             global 下是配置根；project 下是项目根（默认自动识别）
  --developer <名字>       自动初始化 .specrune/ 时传给 specrune init
  --tracker local|online  自动初始化时确定任务追踪（缺省 local）；online 需同时给三件套
  --tracker-type <类型>    github / gitlab / azure-devops
  --tracker-owner <名称>   GitHub owner / GitLab group / Azure organization
  --tracker-project <名>  GitHub repo / GitLab project / Azure project
  --tracker-token-env <V>  读 token 的 env 变量名（缺省按平台）
  --tracker-base-url <URL>  自托管实例的 API base（缺省按平台）
  --dry-run                只打印计划，不写盘、不改状态文件、不自动 init
  --force                  install 覆盖已修改的目标文件（覆盖前备份为 .bak），并在检测到
                           另一 scope 的安装时继续；uninstall 连改过的文件一起删
  --json                   status 以机器可读 JSON 输出
  -h, --help               显示本帮助

安装同时调用整机共享的 specrune CLI 的 'specrune skills install --adapter opencode
--scope <scope>'。
${DEFAULT_COMMAND_NOTE}
project 模式缺 .specrune/workflow.md 时先自动运行 specrune init --dir <项目根>；
初始化失败则不写宿主文件。技能安装失败时状态仍写入，但 install 退出非 0 并给出重跑命令。

退出码: 0 成功，1 运行失败，2 用法错误。
`;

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

// templateFiles 是本次安装要落盘的全部自有文件。插件本体在 src/ 下，代理与
// 命令按宿主发现规则分目录；命令的文件名不加 specrune- 前缀，子目录名
// `specrune/` 已经是命令组前缀。
//
// 只有 global 安装把解析到的本机二进制注入插件：project 的插件文件通常随仓库
// 提交，写入绝对路径会在其他机器/开发者上失效，也会让每次安装产生无意义的
// diff。project 保留占位符，本机路径记进状态文件，运行时按 cliPath、项目依赖树
// 与 PATH 定位。
export function templateFiles(bundledBinary = locateBundledBinary(), ctx = {}) {
  const pluginSource = readFileSync(join(PKG_ROOT, "src", "plugin.ts"), "utf8");
  const content =
    ctx.targets?.scope === "global"
      ? injectBundledBinary(pluginSource, bundledBinary)
      : pluginSource;
  return [
    { rel: PLUGIN_REL, content },
    ...listMarkdown(AGENTS_REL, "agents"),
    ...listMarkdown(COMMANDS_SRC, COMMANDS_REL),
    { rel: GOAL_SKILL, content: readFileSync(join(PKG_ROOT, GOAL_SKILL), "utf8") },
  ];
}

function defaultGlobalRoot() {
  return join(homedir(), ".config", "opencode");
}

export function resolveTargets(opts) {
  if (opts.scope === "project") {
    const projectRoot = resolve(opts.dir || process.cwd());
    return {
      scope: "project",
      projectRoot,
      root: join(projectRoot, ".opencode"),
      statePath: join(projectRoot, ...PROJECT_STATE_REL.split("/")),
    };
  }
  // global 的 --dir 覆盖配置根：测试与隔离安装都需要一个不碰真实家目录的出口。
  const root = opts.dir ? resolve(opts.dir) : defaultGlobalRoot();
  return {
    scope: "global",
    projectRoot: null,
    root,
    statePath: join(root, GLOBAL_STATE_FILE),
  };
}

// installedAt 是互斥检测的探针：插件入口、agents、commands 和 Goal 技能都算安装痕迹。
function installedAt(root) {
  const found = [];
  for (const file of templateFiles("")) {
    try {
      if (existsSync(resolveWithin(root, file.rel))) found.push(file.rel);
    } catch {
      /* 越界或坏根目录，跳过 */
    }
  }
  return found;
}

function otherScopeTarget(targets) {
  if (targets.scope === "project") {
    return { scope: "global", root: defaultGlobalRoot() };
  }
  const projectRoot = findProjectRoot(process.cwd());
  return { scope: "project", root: join(projectRoot, ".opencode") };
}

function detectOtherScope(targets) {
  const other = otherScopeTarget(targets);
  const found = installedAt(other.root);
  return { ...other, found, installed: found.length > 0 };
}

// 测试锁的是「拒绝 + 指出另一 scope + 提示 --force」。
// 经 npx 运行时用户没有 specrune-opencode 这个命令，卸载命令换成 npx 形式（ctx.selfCommand）。
function otherScopeError(other, _opts, ctx) {
  return (
    `specrune-opencode: 检测到 ${other.scope} scope 已有 OpenCode 安装` +
    `（${other.found.length} 个文件，位于 ${other.root}）。${SCOPE_CONFLICT}` +
    `请先卸载: ${ctx.selfCommand()} uninstall --scope ${other.scope}；` +
    `确认要并存时加 --force。\n`
  );
}

// 解析到的路径存在但读不到时，核心不会替你告警（它只按「解析结果为空」判断），
// 这里补上同一条可行动提示。
function legacyWarnings(targets, warnings, ctx) {
  const bundledBinary = ctx.bundledBinary ?? (ctx.locateBinary ? ctx.locateBinary() : "");
  if (bundledBinary && !binaryUsable(bundledBinary)) {
    warnings.push(missingBinaryWarning(bundledBinary));
  }
}

function missingBinaryWarning(bundledBinary) {
  const tail =
    "插件里不再带二进制副本；运行时按定位链找机器上那份 specrune CLI，找不到才回退 PATH。" +
    "请用 `npm i -g specrune` 装上共享 CLI，或设置 SPECRUNE_BIN 指向它的绝对路径。";
  if (bundledBinary) return `解析到的 specrune CLI 读不到（${bundledBinary}）。${tail}`;
  return `未找到本机上的 specrune CLI。${tail}`;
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

const adapter = {
  name: "opencode",
  displayName: "specrune-opencode",
  command: "specrune-opencode",
  packageName: "specrune-opencode",
  version: PKG.version,
  protocol: PROTOCOL,
  coreVersion: REQUIRED_CORE_VERSION,
  moduleUrl: import.meta.url,
  usage: USAGE,
  rootLabel: "配置根",
  installDoneHint: `重启 OpenCode 后在会话里用 /specrune/next 开始任务。\n${RUNTIME_HINT}`,
  statusSummary(_payload, _targets, ctx) {
    // 仅在文本模式加提示，随后沿用共享核心的状态摘要。
    ctx.stdout.write(`${RUNTIME_HINT}\n`);
  },
  defaultScope: "project",
  resolveTargets,
  templateFiles,
  // project 插件不写绝对路径；运行时从状态文件读 cliPath。global 也一并记录，
  // 便于排障，且状态本来就是机器本地文件。
  stateFields(result) {
    return { cliPath: result.bundledBinary ? resolve(result.bundledBinary) : "" };
  },
  detectOtherScope,
  otherScopeError,
  forceWarning(other) {
    return `已按 --force 保留 ${other.scope} scope 的既有安装（${other.root}）。${SCOPE_CONFLICT}`;
  },
  missingBinaryWarning,
  legacyWarnings,
};

export const { install, uninstall, status, parse, main } = createInstaller(adapter);
export { adapter };
