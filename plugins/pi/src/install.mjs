// specrune-pi 安装器 adapter。
//
// 通用编排（参数解析、CLI 定位、状态/哈希/原子写、scope 校验、互斥检测、
// skills 调用、install/uninstall/status 流程）在包内 lib/installer-core.mjs（随包发布，
// 源码唯一出处是仓库的 npm/cli/lib/installer-core.mjs）；
// 这里只保留 Pi 的落点、模板、settings.json 混合所有权与输出差异。
//
// 默认按项目安装：Pi 同时加载全局与项目级扩展，同一个扩展两处都在会重复挂
// hook、每轮注入两次。global 用 -g / --scope global，供跨项目共用时显式选择。
import { existsSync, readFileSync, readdirSync, unlinkSync } from "node:fs";
import { homedir } from "node:os";
import { dirname, join, resolve } from "node:path";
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
        "无法加载共享安装核心：插件包不完整（缺少 lib/installer-core.mjs 或 lib/platforms.cjs）。" +
          "请重新安装本插件（npm i -g specrune-pi）。" +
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

// extension.ts 里的带引号占位符。带引号替换才能整体换成 JSON 字面量，同时借
// JSON.stringify 处理 Windows 路径的反斜杠转义。
const BUNDLED_PLACEHOLDER = '"__SPECRUNE_BUNDLED_BIN__"';

// locateBundledBinary 以本模块为锚解析平台二进制：适配器自己的依赖树决定
// 查找起点，不能换成共享核心的位置。
export function locateBundledBinary() {
  return core.locateBundledBinary({ anchor: import.meta.url });
}

export { contentHash };

// injectBundledBinary 把扩展源里的占位符换成解析到的绝对路径。未找到时注入
// 空串：运行时把空串视为「未注入」，继续走 npm 平台包与 PATH 档。
export function injectBundledBinary(source, binPath) {
  return source.replace(BUNDLED_PLACEHOLDER, JSON.stringify(binPath || ""));
}

export const EXTENSION_REL = "extensions/specrune/index.ts";
export const AGENTS_REL = "agents";
export const PROMPTS_REL = "prompts";
export const SETTINGS_REL = "settings.json";
export const EXTENSION_MOUNT = "./extensions/specrune/index.ts";
export const PROMPTS_MOUNT = "./prompts";
const GLOBAL_STATE_FILE = "specrune-install.json";
const PROJECT_STATE_REL = ".specrune/.state/plugins/pi.json";

const USAGE = `specrune-pi — 把 SpecRune 的 Pi 扩展装进宿主目录

用法:
  specrune-pi install   [-g | --scope global|project] [--dir <路径>] [--developer <名字>] [--tracker local|online] [--tracker-type <类型>] [--tracker-owner <所有者>] [--tracker-project <名>] [--tracker-token-env <V>] [--tracker-base-url <URL>] [--dry-run] [--force]
  specrune-pi uninstall [-g | --scope global|project] [--dir <路径>] [--dry-run] [--force]
  specrune-pi status    [-g | --scope global|project] [--dir <路径>] [--json]

选项:
  -g                       等价 --scope global；不能与 --scope 同时出现
  --scope global|project   安装范围，默认 project
                           project 写 <项目根>/.pi/
                           global 写 ~/.pi/agent/（--dir 可覆盖宿主根，便于测试）
  --dir <路径>             global 下是宿主根；project 下是项目根（默认自动识别）
  --developer <名字>       自动初始化 .specrune/ 时传给 specrune init
  --tracker local|online  自动初始化时确定任务追踪（缺省 local）；online 需同时给三件套
  --tracker-type <类型>    github / gitlab / azure-devops
  --tracker-owner <名称>   GitHub owner / GitLab group / Azure organization
  --tracker-project <名>  GitHub repo / GitLab project / Azure project
  --tracker-token-env <V>  读 token 的 env 变量名（缺省按平台）
  --tracker-base-url <URL>  自托管实例的 API base（缺省按平台）
  --dry-run                只打印计划，不写盘、不改状态文件、不自动 init
  --force                  install 覆盖已修改的目标文件，并在检测到另一 scope 的安装时继续；
                           uninstall 连改过的文件一起删
  --json                   status 以机器可读 JSON 输出
  -h, --help               显示本帮助

安装同时调用整机共享的 specrune CLI 的 'specrune skills install --adapter pi
--scope <scope>'。
${DEFAULT_COMMAND_NOTE}
project 模式缺 .specrune/workflow.md 时先自动运行 specrune init --dir <项目根>；
初始化失败则不写宿主文件。技能安装失败时状态仍写入，但 install 退出非 0 并给出重跑命令。

settings.json 合并只动本工具的两条挂载：
  extensions: "${EXTENSION_MOUNT}"
  prompts:    "${PROMPTS_MOUNT}"
用户其它键原样保留；非法 JSON 不改并告警。

退出码: 0 成功，1 运行失败，2 用法错误。
`;

// listMarkdown 读包内一个目录的 .md，返回安装后的 POSIX 相对路径与正文。
// 排序让安装计划与状态文件稳定：每次 install 给出不同顺序会让「这次改了什么」
// 没法用 diff 看。
//
// prefix 用于 prompts：源文件名是 start.md，装到宿主后必须叫
// specrune-start.md，否则 `/specrune-start` 命令名不成立。
function listMarkdown(srcDir, targetDir, prefix = "") {
  const abs = join(PKG_ROOT, srcDir);
  return readdirSync(abs)
    .filter((name) => name.endsWith(".md"))
    .sort()
    .map((name) => ({
      rel: `${targetDir}/${prefix}${name}`,
      content: readFileSync(join(abs, name), "utf8"),
    }));
}

// templateFiles 是本次安装要落盘的全部自有文件。settings.json 不在其中：
// 它是混合所有权文件，走键级合并与擦除，不能按「整文件哈希」删除。
//
// 只有 global 安装把解析到的本机二进制注入扩展：project 的扩展文件通常随仓库
// 提交，写入绝对路径会在其他机器/开发者上失效，也会让每次安装产生无意义的
// diff。project 保留占位符，本机路径记进状态文件，运行时按 cliPath、项目依赖树
// 与 PATH 定位。
export function templateFiles(bundledBinary = locateBundledBinary(), ctx = {}) {
  const extensionSource = readFileSync(join(PKG_ROOT, "src", "extension.ts"), "utf8");
  const content =
    ctx.targets?.scope === "global"
      ? injectBundledBinary(extensionSource, bundledBinary)
      : extensionSource;
  return [
    { rel: EXTENSION_REL, content },
    ...listMarkdown(AGENTS_REL, AGENTS_REL),
    ...listMarkdown(PROMPTS_REL, PROMPTS_REL, "specrune-"),
  ];
}

// defaultSettings 只写本工具的两条挂载。
//
// 刻意不照抄 Go 侧的出厂模板（它还带 enableSkillCommands）：那个键在本工具的
// 擦除面之外，装进来却卸不掉，会让「uninstall 清干净」变成假的。
export function defaultSettings() {
  return (
    JSON.stringify({ extensions: [EXTENSION_MOUNT], prompts: [PROMPTS_MOUNT] }, null, 2) + "\n"
  );
}

// sameMount 判断两个挂载路径是否指向同一个文件。
// `./extensions/specrune/index.ts` 与 `extensions/specrune/index.ts` 在 Pi 眼里
// 是同一个；按字面比较会重复插入，配置越跑越乱。与 Go 的 sameExtensionMount 同义。
function sameMount(a, b) {
  const norm = (s) =>
    s
      .trim()
      .replace(/\\/g, "/")
      .replace(/^\.\//, "")
      .replace(/^\//, "");
  return norm(a) === norm(b);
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

function arrayHasMount(value, mount) {
  return Array.isArray(value) && value.some((item) => typeof item === "string" && sameMount(item, mount));
}

// mergeSettings 把两条挂载并进 settings 文档。
// 返回 error 表示结构不可控（extensions / prompts 存在但不是数组）——那是用户的
// 结构，动它等于丢配置，调用方应保留原文件并告警。
export function mergeSettings(raw) {
  const parsed = parseSettingsDoc(raw);
  if (parsed.error) return { error: parsed.error };
  const doc = parsed.doc;
  let changed = false;

  for (const [key, mount] of [
    ["extensions", EXTENSION_MOUNT],
    ["prompts", PROMPTS_MOUNT],
  ]) {
    const value = doc[key];
    if (value !== undefined && value !== null && !Array.isArray(value)) {
      return { error: `${key} 不是数组` };
    }
    if (arrayHasMount(value, mount)) continue;
    // 放最前面：Pi 按声明顺序加载扩展，让我们的钩子先注册。
    doc[key] = [mount, ...(Array.isArray(value) ? value : [])];
    changed = true;
  }

  if (!changed) return { content: raw, changed: false };
  return { content: JSON.stringify(doc, null, 2) + "\n", changed: true };
}

// scrubSettings 只摘掉本工具的两条挂载，其它键原样保留。
// 空数组删除对应键，与 Go 的 ScrubPiSettings 同语义：留一个 `[]` 会让
// 「这个文件还有我们的足迹吗」这种判断永远为真。
//
// removePrompts 默认 true（与 Go 的 ScrubPiSettings 一致）。调用方在**没有证据**
// 证明 `./prompts` 是本工具写的时应传 false：那是 Pi 的约定俗成名，用户的
// 目录挂载完全可能写成同一个值，摘掉它就是丢配置。
export function scrubSettings(raw, { removePrompts = true } = {}) {
  const parsed = parseSettingsDoc(raw);
  if (parsed.error) return { error: parsed.error };
  const doc = parsed.doc;
  let changed = false;

  for (const [key, mount] of [
    ["extensions", EXTENSION_MOUNT],
    ["prompts", PROMPTS_MOUNT],
  ]) {
    if (key === "prompts" && !removePrompts) continue;
    const value = doc[key];
    if (!Array.isArray(value)) continue;
    const kept = value.filter(
      (item) => !(typeof item === "string" && sameMount(item, mount)),
    );
    if (kept.length === value.length) continue;
    changed = true;
    if (kept.length === 0) {
      delete doc[key];
    } else {
      doc[key] = kept;
    }
  }

  if (!changed) return { content: raw, changed: false, fullyEmpty: false };
  const fullyEmpty = Object.keys(doc).length === 0;
  return {
    content: fullyEmpty ? "" : JSON.stringify(doc, null, 2) + "\n",
    changed: true,
    fullyEmpty,
  };
}

// settingsHasOurMount 判断 settings 里有没有本工具的挂载。
// 只看 extensions：`prompts: ["./prompts"]` 是 Pi 的约定俗成名，用户手工挂
// 自己的 prompts 目录完全可能写成同一个值，拿它当唯一证据会误伤。
export function settingsHasOurMount(raw) {
  const parsed = parseSettingsDoc(raw);
  if (parsed.error) return false;
  return arrayHasMount(parsed.doc.extensions, EXTENSION_MOUNT);
}

function defaultGlobalRoot() {
  return join(homedir(), ".pi", "agent");
}

export function resolveTargets(opts) {
  if (opts.scope === "project") {
    const projectRoot = resolve(opts.dir || process.cwd());
    return {
      scope: "project",
      projectRoot,
      root: join(projectRoot, ".pi"),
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

function settingsPath(targets) {
  return join(targets.root, SETTINGS_REL);
}

// installedAt 是互斥检测的探针：扩展、agents、prompts 与 settings 挂载都算。
function installedAt(root) {
  const found = [];
  for (const file of templateFiles("")) {
    try {
      if (existsSync(resolveWithin(root, file.rel))) found.push(file.rel);
    } catch {
      /* 越界或坏根目录，跳过 */
    }
  }
  const raw = core.readIfExists(settingsPath({ root }));
  if (raw !== null && settingsHasOurMount(raw)) found.push(SETTINGS_REL);
  return found;
}

function otherScopeTarget(targets) {
  if (targets.scope === "project") {
    return { scope: "global", root: defaultGlobalRoot() };
  }
  const projectRoot = findProjectRoot(process.cwd());
  return { scope: "project", root: join(projectRoot, ".pi") };
}

function detectOtherScope(targets) {
  const other = otherScopeTarget(targets);
  const found = installedAt(other.root);
  return { ...other, found, installed: found.length > 0 };
}

// 与迁移前逐字一致：测试锁的是「拒绝 + 指出另一 scope + 提示 --force」。
function otherScopeError(other) {
  return (
    `specrune-pi: 检测到 ${other.scope} scope 已有 Pi 安装` +
    `（${other.found.length} 个文件，位于 ${other.root}）；继续安装会重复加载 hook。` +
    `请先卸载: specrune-pi uninstall --scope ${other.scope}；` +
    `确认要并存时加 --force。\n`
  );
}

function missingBinaryWarning(bundledBinary) {
  const tail =
    "插件里不再带二进制副本；运行时按定位链找机器上那份 specrune CLI，找不到才回退 PATH。" +
    "请用 `npm i -g specrune` 装上共享 CLI，或设置 SPECRUNE_BIN 指向它的绝对路径。";
  if (bundledBinary) return `解析到的 specrune CLI 读不到（${bundledBinary}）。${tail}`;
  return `未找到本机上的 specrune CLI。${tail}`;
}

// 解析到的路径存在但读不到时，核心不会替你告警（它只按「解析结果为空」判断），
// 这里补上同一条可行动提示。
function legacyWarnings(targets, warnings, ctx) {
  const bundledBinary = ctx.bundledBinary ?? (ctx.locateBinary ? ctx.locateBinary() : "");
  if (bundledBinary && !binaryUsable(bundledBinary)) {
    warnings.push(missingBinaryWarning(bundledBinary));
  }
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

// 混合所有权配置：settings.json 键级合并/擦除

function mergeOwnedConfig(targets, templates, opts, ctx) {
  const settingsAbs = settingsPath(targets);
  const settingsRaw = ctx.readIfExists(settingsAbs);
  let action = "unchanged";
  let content = null;

  if (settingsRaw === null || settingsRaw.trim() === "") {
    action = "created";
    content = defaultSettings();
  } else {
    const merged = mergeSettings(settingsRaw);
    if (merged.error) {
      ctx.warn(
        `${SETTINGS_REL}: ${merged.error}，已保留原文件未改动；请手工把 ` +
          `"${EXTENSION_MOUNT}" 与 "${PROMPTS_MOUNT}" 挂进对应数组。`,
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
  const settingsAbs = settingsPath(targets);
  const settingsRaw = ctx.readIfExists(settingsAbs);
  if (settingsRaw === null) {
    return { label: "settings", action: "absent", path: settingsAbs };
  }

  // `./prompts` 是 Pi 的约定俗成名，用户可能自己挂过同一个值。只有在状态里
  // 登记过本工具的 prompts 文件、或磁盘上确实还留着它们时，这条挂载才算
  // 我们的足迹；否则擦除会摘掉用户的目录挂载。
  //
  // 核心在删除文件之后才调 scrubOwnedConfig，所以无状态时不能再看磁盘：
  // existedBeforeRemove 是删除前的存在性快照。
  const known = state?.files ?? (ctx.templates ?? []).map((file) => ({ path: file.rel }));
  const existedBeforeRemove = ctx.existedBeforeRemove;
  const promptEvidence =
    (state?.files ?? []).some((entry) => entry.path.startsWith("prompts/specrune-")) ||
    known.some(
      (entry) =>
        entry.path.startsWith("prompts/specrune-") &&
        (existedBeforeRemove
          ? existedBeforeRemove.has(entry.path)
          : ctx.readIfExists(resolveWithin(targets.root, entry.path)) !== null),
    );

  const scrubbed = scrubSettings(settingsRaw, { removePrompts: promptEvidence });
  if (scrubbed.error) {
    ctx.warn(`${SETTINGS_REL}: ${scrubbed.error}，未改动；请手工移除本工具的挂载。`);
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

// status / 输出：保持迁移前逐字一致

// 返回完整 payload 而不是增量：settings 在旧输出里位于 files 与 skills 之间，
// 只有控制字段顺序才能保持 status --json 的字节级兼容。
function statusPayload(targets, state, ctx, payload) {
  const settingsAbs = settingsPath(targets);
  const settingsRaw = ctx.readIfExists(settingsAbs);
  const settings = {
    path: settingsAbs,
    present: settingsRaw !== null,
    extensionMount: settingsRaw !== null && settingsHasOurMount(settingsRaw),
  };
  return {
    scope: payload.scope,
    root: payload.root,
    statePath: payload.statePath,
    installed: Boolean(payload.installed) || settings.extensionMount,
    protocol: payload.protocol,
    version: payload.version,
    cli: payload.cli,
    files: payload.files,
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
  const settings = payload.settings;
  const lines = [
    `scope: ${payload.scope}`,
    `宿主根: ${payload.root}`,
    `状态文件: ${payload.statePath}`,
    `技能: ${core.skillsLabel(payload.skills)}`,
    `其它 scope: ${other.scope} ${other.root} — ${
      other.installed ? `已安装（${other.found.length} 个文件）` : "未安装"
    }`,
  ];
  if (!payload.installed) {
    const suffix = ctx.state === null && !ctx.stateError ? "（无状态文件）" : "";
    lines.push(`状态: 未安装${suffix}`);
    return lines.join("\n") + "\n";
  }
  lines.push(
    `状态: 已安装（specrune-pi ${payload.version ?? "-"}，protocol ${payload.protocol ?? "-"}）`,
  );
  for (const file of payload.files) {
    const label = { ok: "正常", modified: "已修改", missing: "缺失" }[file.state];
    lines.push(`  ${file.path}: ${label}`);
  }
  lines.push(`  ${SETTINGS_REL}: ${settings.extensionMount ? "已挂载" : "未挂载"}`);
  return lines.join("\n") + "\n";
}

function installPlanLines(result) {
  const { targets, bundledBinary, skills, stats, merge } = result;
  const lines = [];
  lines.push(`[dry-run] specrune CLI: ${bundledBinary || "（未找到，运行时回退 PATH）"}`);
  if (skills) lines.push(`[dry-run] 技能: ${skills.scope} ${skills.sharedRoot}`);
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
  const prefix = opts.dryRun ? "[dry-run] " : "";
  const stale = stats.stale.length > 0 ? ` / 清理 ${stats.stale.length}` : "";
  return (
    `${prefix}specrune-pi ${PKG.version}（scope=${targets.scope}）\n` +
    `  宿主根: ${targets.root}\n` +
    `  状态文件: ${targets.statePath}\n` +
    `  CLI: ${bundledBinary || "（未找到，运行时回退 PATH）"}\n` +
    `  技能: ${skills ? `${skills.scope} ${skills.sharedRoot}` : "未安装（CLI 不可用或失败）"}\n` +
    `  新增 ${stats.created.length} / 更新 ${stats.updated.length} / 未变 ${stats.unchanged.length} / 保留 ${stats.skipped.length}` +
    stale +
    `\n  settings: ${merge ? merge.action : "unchanged"}\n`
  );
}

function uninstallSummary(result) {
  const { targets, skill, scrub, removed, kept, opts } = result;
  const prefix = opts.dryRun ? "[dry-run] " : "";
  const lines = [
    `${prefix}specrune-pi 卸载（scope=${targets.scope}）`,
    `  宿主根: ${targets.root}`,
    `  技能: ${skill.record ? `${skill.record.scope} ${skill.record.sharedRoot}` : "未变更（CLI 不可用或失败）"}`,
    `  删除 ${removed.length} / 保留 ${kept.length}`,
    `  settings: ${scrub ? scrub.action : "absent"}`,
  ];
  for (const rel of removed) lines.push(`  - ${rel}`);
  return lines.join("\n") + "\n";
}

const adapter = {
  name: "pi",
  displayName: "specrune-pi",
  command: "specrune-pi",
  packageName: "specrune-pi",
  version: PKG.version,
  protocol: PROTOCOL,
  coreVersion: REQUIRED_CORE_VERSION,
  moduleUrl: import.meta.url,
  usage: USAGE,
  rootLabel: "宿主根",
  defaultScope: "project",
  resolveTargets,
  templateFiles,
  // project 扩展不写绝对路径；运行时从状态文件读 cliPath。global 也一并记录，
  // 便于排障，且状态本来就是机器本地文件。
  stateFields(result) {
    return { cliPath: result.bundledBinary ? resolve(result.bundledBinary) : "" };
  },
  detectOtherScope,
  otherScopeError,
  missingBinaryWarning,
  legacyWarnings,
  mergeOwnedConfig,
  scrubOwnedConfig,
  statusPayload,
  statusSummary,
  installPlanLines,
  installSummary,
  uninstallSummary,
};

export const { install, uninstall, status, upgrade, parse, main } = createInstaller(adapter);
export { adapter };
