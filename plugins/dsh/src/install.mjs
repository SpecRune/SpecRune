// specrune-dsh 安装器 adapter：把宿主桥装进 DSH 的机器级中立目录，并把
// 它登记成当前 profile 的组合包（dsh.profile.bundles）。
//
// 通用编排（参数解析、CLI 定位、状态/哈希/原子写、scope 校验、互斥检测、
// skills 调用、install/uninstall/status 流程）在 specrune/lib/installer-core.mjs；
// 这里只保留 DSH 的落点、中立文件清单、组合包登记与 pnpm link。
//
// 与 OpenCode/Pi 的差别：DSH 只有机器级 profile，项目内没有配置目录。所以
// 这里写两处仓库外资产：
//   <home>/specrune/                            中立目录（插件源码，唯一真源）
//   <home>/profiles/<profile>/package.json      profile manifest：dsh.profile.bundles
//
// 插件行不再写进 profile 的 cordis.patch.yml：5 条 insert 是包自己的
// cordis.patch.yml（package.json 的 dsh.bundle.patch 指向它），profile 只声明
// 「选中这个包」。DSH 把组合包行显示成该包「包含的组件」，而不是 5 个散条。
// 旧装配的受管块仍会被摘除（迁移），见 mergeOwnedConfig。
import {
  existsSync,
  lstatSync,
  mkdirSync,
  readdirSync,
  readFileSync,
  realpathSync,
  rmSync,
} from "node:fs";
import { spawnSync } from "node:child_process";
import { homedir } from "node:os";
import { basename, delimiter, dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

// 发布后从 specrune 依赖导入；源码仓库未执行 npm install，回退到仓库内的父包。
// 旧版 specrune 没有 lib/installer-core.mjs：两档都解析不到时给可操作错误，
// 不让裸 ERR_MODULE_NOT_FOUND 堆栈直接抛给用户。
async function loadInstallerCore() {
  try {
    return await import("specrune/lib/installer-core.mjs");
  } catch (err) {
    if (!err || err.code !== "ERR_MODULE_NOT_FOUND") throw err;
    try {
      return await import("../../../npm/cli/lib/installer-core.mjs");
    } catch (fallbackErr) {
      if (!fallbackErr || fallbackErr.code !== "ERR_MODULE_NOT_FOUND") throw fallbackErr;
      throw new Error(
        "无法加载共享安装核心 specrune/lib/installer-core.mjs：当前 specrune 版本不含 installer-core。" +
          "请升级 specrune 后重试（npm i -g specrune@latest）；" +
          "若 specrune 尚未安装，请重新安装本插件。" +
          `\n原始错误: ${err.message}`,
      );
    }
  }
}

const core = await loadInstallerCore();
const {
  createInstaller,
  contentHash,
  hashContent,
  rawHash,
  readIfExists,
  readTemplateExisting,
  resolveWithin,
} = core;

const HERE = dirname(fileURLToPath(import.meta.url));
const PKG_ROOT = resolve(HERE, "..");
const PKG = JSON.parse(readFileSync(join(PKG_ROOT, "package.json"), "utf8"));

// 包名在组合包登记、link spec 与 node_modules 探测三处出现，只能有一个来源。
const PLUGIN_NAME = PKG.name;
// 面板是宿主包里的独立子包：profile 里以裸包名挂载，源码住中立目录的
// panel/ 下，pnpm link 指向该子目录。包名在这里是唯一来源。
const PANEL_NAME = "specrune-panel";
const PANEL_DIR = "panel";

// protocol 是后端钩子帧协议的版本，不是产品版本。安装器只检查它，产品命令
// 可以自由演进而不打断已装插件（.specrune/spec/backend/agent-plugin-contract.md）。
export const PROTOCOL = 1;

// 插件声明编写时依赖的 installer-core API 版本。必须写字面量：从核心导入
// 会让声明永远等于当前核心，旧插件在新核心上就无法被拦下。
const REQUIRED_CORE_VERSION = 1;

export const DEFAULT_PROFILE = "desktop";

export const BLOCK_START = "# --- specrune managed（删除下面这条 insert 即可卸载）---";
export const BLOCK_END = "# --- end specrune managed ---";

const USAGE = `specrune-dsh — 把 SpecRune 宿主桥装进 DSH profile

安装（插件包自带 specrune CLI，不需要另装）:
  npm i -g specrune-dsh-host
  specrune-dsh install

不要用 npx：它在临时目录里运行，装出来的中立目录会随缓存清理失效。

用法:
  specrune-dsh install   [-g | --scope global|project] [--home <DSH_HOME>] [--profile <名>] [--dry-run] [--force]
  specrune-dsh uninstall [-g | --scope global|project] [--home <DSH_HOME>] [--profile <名>] [--dry-run] [--force]
  specrune-dsh status    [-g | --scope global|project] [--home <DSH_HOME>] [--profile <名>] [--json]

选项:
  -g                等价 --scope global；DSH 默认 global，不能与 --scope 同时出现
  --scope global|project  DSH 只有机器级安装；默认 global，显式传 project 会纠正为 global 并提示
  --home <路径>      DSH 数据根，默认取环境变量 DSH_HOME，再回退 ~/.dsh
  --profile <名>     DSH profile，默认取环境变量 DSH_PROFILE，再回退 desktop
  --developer <名字> 兼容共享安装器选项；DSH 不初始化项目，不使用该值
  --dry-run          只打印计划，不写盘、不改状态文件、不跑 pnpm
  --force            install 覆盖被改过的中立文件（uninstall 总是清场）
  --json             status 以机器可读 JSON 输出
  -h, --help         显示本帮助

安装同时调用自带 CLI 的 'specrune skills install --adapter dsh --scope global
--skills-dir <home>/skills'。技能安装失败时状态仍写入，但 install 退出非 0 并给出
重跑命令。

install 把本包登记进 profile 的 dsh.profile.bundles（组合包），5 条插件行由包内的
cordis.patch.yml 提供，不再写进 profile 的 cordis.patch.yml；旧装配残留的受管块
在重装时自动摘除。

退出码: 0 成功，1 运行失败，2 用法错误。
`;

// locateBundledBinary 以本模块为锚解析平台二进制：适配器自己的依赖树决定
// 查找起点，不能换成共享核心的位置。
export function locateBundledBinary() {
  return core.locateBundledBinary({ anchor: import.meta.url });
}

export { contentHash, rawHash };

// bundledRel 是自带 CLI 在中立目录里的相对路径。DSH 从 <neutral> 运行（或经
// profile symlink），把二进制放在插件旁边比依赖宿主能否看见 profile 的
// node_modules 更稳。
export function bundledRel() {
  return process.platform === "win32" ? "bin/specrune.exe" : "bin/specrune";
}

function isBinaryRel(rel) {
  return rel === bundledRel();
}

// ---- profile 名 ----

// DSH 拒绝的 Windows 系统保留名（大小写不敏感）。与 Go 侧 dshProfileName
// 的保留表逐字一致：非法名 DSH 会拒绝启动，安装器回退默认名并告警。
const RESERVED_PROFILES = new Set([
  "node_modules",
  "con",
  "prn",
  "aux",
  "nul",
  "com1",
  "com2",
  "com3",
  "com4",
  "com5",
  "com6",
  "com7",
  "com8",
  "com9",
  "lpt1",
  "lpt2",
  "lpt3",
  "lpt4",
  "lpt5",
  "lpt6",
  "lpt7",
  "lpt8",
  "lpt9",
]);

export function profileNameValid(name) {
  const p = String(name);
  if (p.length < 1 || p.length > 64) return false;
  // 字符集全 ASCII，字节长度即字符长度；首字符必须是字母或数字。
  for (let i = 0; i < p.length; i += 1) {
    const c = p[i];
    const alnum = (c >= "a" && c <= "z") || (c >= "A" && c <= "Z") || (c >= "0" && c <= "9");
    if (i === 0 && !alnum) return false;
    if (!alnum && c !== "_" && c !== "-") return false;
  }
  return !RESERVED_PROFILES.has(p.toLowerCase());
}

// normalizeProfile 把原始值归一成实际 profile 名。空白与非法值都走默认，
// 第二个返回值报告原始值是否合法——调用方据此决定是否告警，而不是让路径
// 拼成 `profiles/a/b` 这种嵌套目录。
export function normalizeProfile(raw) {
  const p = String(raw ?? "").trim();
  if (p === "") return { name: DEFAULT_PROFILE, valid: true };
  if (!profileNameValid(p)) return { name: DEFAULT_PROFILE, valid: false };
  return { name: p, valid: true };
}

// ---- 目标路径 ----

function resolveHome(opts) {
  if (opts.home !== undefined && opts.home !== "") return resolve(opts.home);
  const fromEnv = (process.env.DSH_HOME || "").trim();
  if (fromEnv) return resolve(fromEnv);
  return join(homedir(), ".dsh");
}

function resolveTargets(opts, ctx) {
  const home = resolveHome(opts);
  const rawProfile = opts.profile !== undefined ? opts.profile : process.env.DSH_PROFILE;
  const { name: profile, valid } = normalizeProfile(rawProfile);
  if (!valid && ctx) {
    ctx.warn(
      `profile 名 ${JSON.stringify(String(rawProfile).trim())} 非法（1–64 个字母数字/下划线/连字符，` +
        `首字符字母或数字，且不是 Windows 保留名），已回退 ${DEFAULT_PROFILE}。`,
    );
  }
  const profileDir = join(home, "profiles", profile);
  const neutralDir = join(home, "specrune");
  const profilePath = join(profileDir, "cordis.patch.yml");
  const statePath = join(neutralDir, "specrune-install.json");

  if (ctx) {
    ctx.command = opts.command;
    // 残块必须在任何写盘/调用之前报错：install 与 uninstall 一个文件都不动。
    // status 例外——它只报告块状态，不写盘。
    if (opts.command !== "status") {
      const existing = readIfExists(profilePath);
      if (existing !== null && blockState(existing) === "incomplete") {
        throw new Error(`${profilePath}: ${incompleteBlockError()}`);
      }
    }
    if (opts.command === "uninstall") ctx.stateFileExisted = existsSync(statePath);
  }

  return {
    scope: "global",
    root: neutralDir,
    home,
    profile,
    profileDir,
    profilePath,
    neutralDir,
    statePath,
  };
}

// ---- 自带二进制 ----

// missingBinaryWarning 在没产出 bin/ 时给出可行动的告警。解析到的路径存在但
// 读不到，与「压根没解析到」是两种故障：前者多半是 SPECRUNE_BIN 指错，必须把
// 用户填的路径回显出来，否则他会去重装依赖。
function missingBinaryWarning(bundledBinary) {
  const tail =
    "插件已写入；运行时会使用中立目录里已有的 bin/（没有则回退 PATH 上的 specrune）。" +
    "请用 `npm i -g specrune-dsh-host` 安装（npx 的临时目录会被清理），或设置 SPECRUNE_BIN 指向二进制。";
  if (bundledBinary) return `解析到的 specrune 二进制读不到（${bundledBinary}）。${tail}`;
  return `未找到本机平台的 specrune 二进制（缺少 specrune 依赖）。${tail}`;
}

// bundledBinaryEntry 读成 Buffer 模板项；读不到（缺依赖、SPECRUNE_BIN 指错）
// 返回 null，调用方就不把 bin/ 放进落盘清单。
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

// ---- 中立目录内容 ----

// 中立目录的 package.json 是精简清单：DSH 的 readPluginMeta 只读
// name/description 与同目录 locale 文案，bin/scripts 属于安装器包自身，
// 不该出现在 profile 的 node_modules 里。
//
// dsh.bundle 必须原样跟着走：DSH 从 profile 的 node_modules 链接解析到的就是
// 这份清单（resolveBundleDir），缺了它 listBundles 认不出本包是组合包，5 条
// 组件会退回「没有归属的散条」——正是本任务要修的现象。
function neutralManifest() {
  const manifest = {
    name: PKG.name,
    version: PKG.version,
    private: true,
    description: PKG.description,
    type: "module",
    main: "plugin.js",
  };
  if (PKG.dsh) manifest.dsh = PKG.dsh;
  return JSON.stringify(manifest, null, 2) + "\n";
}

// templateFiles 是本次安装要落盘的全部中立文件。plugin.js 用相对导入引
// locate.js 与 panel_follow.js，三者必须同目录；locale 是插件列表标题/描述
// 的唯一来源；agents 是子代理角色的正文，plugin.js 从 MODULE_DIR/agents 读。
//
// cordis.patch.yml 是组合包声明的那一层（dsh.bundle.patch 指它）：DSH 解析
// 组合包目录时按包内相对路径读，中立目录就是被 link 进 profile 的那个目录，
// 所以它必须和中立 package.json 一起落盘。
//
// panel 是完整的独立 npm 包（manifest + lib 双半侧 + locale）：client-modules
// 从挂载路径向上找最近的 package.json 认包，缺一个文件包就不成立，所以整套
// 落进中性目录的 panel/。只搬这三处，test/ 与 README 不进行使能目录。
function panelTemplateFiles(read) {
  const files = [{ rel: `${PANEL_DIR}/package.json`, content: read(`${PANEL_DIR}/package.json`) }];
  for (const sub of ["lib", "locale"]) {
    const names = readdirSync(join(PKG_ROOT, PANEL_DIR, sub)).sort();
    for (const name of names) {
      files.push({ rel: `${PANEL_DIR}/${sub}/${name}`, content: read(`${PANEL_DIR}/${sub}/${name}`) });
    }
  }
  return files;
}

// bin/specrune[.exe] 是插件自带的 CLI：解析不到（缺 specrune 依赖、SPECRUNE_BIN
// 指向的文件不存在）就不产出这一项，其余文件照常；运行期 locate 自然回退
// npm 平台包与 PATH。解析结果可以作为参数传入，测试与 status 复用同一次解析。
export function templateFiles(bundledBinary = locateBundledBinary(), ctx) {
  if (ctx) ctx.bundledBinary = bundledBinary;
  const read = (rel) => readFileSync(join(PKG_ROOT, ...rel.split("/")), "utf8");
  const agents = readdirSync(join(PKG_ROOT, "agents"))
    .filter((name) => name.endsWith(".md"))
    .sort()
    .map((name) => ({ rel: `agents/${name}`, content: read(`agents/${name}`) }));
  const bundled = bundledBinaryEntry(bundledBinary);
  return [
    ...(bundled ? [bundled] : []),
    { rel: "package.json", content: neutralManifest() },
    { rel: "cordis.patch.yml", content: read("cordis.patch.yml") },
    { rel: "plugin.js", content: read("plugin.js") },
    { rel: "locate.js", content: read("locate.js") },
    { rel: "panel_follow.js", content: read("panel_follow.js") },
    { rel: "locale/en.json", content: read("locale/en.json") },
    { rel: "locale/zh.json", content: read("locale/zh.json") },
    ...agents,
    ...panelTemplateFiles(read),
  ].sort((a, b) => (a.rel < b.rel ? -1 : a.rel > b.rel ? 1 : 0));
}

// normalizeStateFiles 只留下形状合格的条目。状态文件在仓库外、可被手工改，
// status 会把它当路径用——形状不明的条目在这里丢掉，比让 resolve 拿到
// undefined 崩掉整个 status 更可诊断。
function normalizeStateFiles(files) {
  const out = [];
  for (const file of files) {
    if (!file || typeof file !== "object") return null;
    if (typeof file.path !== "string" || file.path === "") return null;
    if (file.sha256 !== undefined && file.sha256 !== null && typeof file.sha256 !== "string") {
      return null;
    }
    out.push({ path: file.path, sha256: file.sha256 ?? null });
  }
  return out;
}

function loadState(path) {
  const raw = readIfExists(path);
  if (raw === null) return { state: null, error: null };
  try {
    const state = JSON.parse(raw);
    if (!state || typeof state !== "object" || !Array.isArray(state.files)) {
      return { state: null, error: `${path} 不是有效的安装状态（缺 files 数组）` };
    }
    const files = normalizeStateFiles(state.files);
    if (files === null) {
      return { state: null, error: `${path} 不是有效的安装状态（files 条目形状不符）` };
    }
    return { state: { ...state, files }, error: null };
  } catch (err) {
    return { state: null, error: `${path} 不是合法 JSON: ${err.message}` };
  }
}

// ---- profile 组合包 ----

// 组合包选择住在 profile 的 package.json：dsh.profile.bundles 是一个有序
// 数组，DSH 按它依次应用各包自带的 cordis.patch.yml，再应用 profile 自己的
// patch。所以安装器只维护数组里的一个包名，不写任何插件行。
function profileManifestPath(targets) {
  return join(targets.profileDir, "package.json");
}

// 与 DSH initProfile 写出的形态逐键一致：profile 目录还不存在时由安装器自己
// 造一份，否则 DSH 会把它当成未初始化 profile（模板名不一定存在）。
function freshProfileManifest(targets) {
  return {
    name: `dsh-profile-${targets.profile}`,
    private: true,
    dependencies: {},
    dsh: { profile: { bundles: [] } },
  };
}

// readProfileManifest 读 profile manifest。文件是混合所有权（DSH 自己也写：
// dsh.desktopNext*、dependencies），所以只做读-改-写，不重建；坏 JSON 直接报错
// 并保留原文件——覆盖它等于替用户丢掉整份 profile 配置。
function readProfileManifest(targets) {
  const path = profileManifestPath(targets);
  const raw = readIfExists(path);
  if (raw === null) return { manifest: freshProfileManifest(targets), exists: false, path };
  let manifest;
  try {
    manifest = JSON.parse(raw);
  } catch (err) {
    throw new Error(`${path} 不是合法 JSON（${err.message}），已保留原文件；修好后再重跑`);
  }
  if (!manifest || typeof manifest !== "object" || Array.isArray(manifest)) {
    throw new Error(`${path} 顶层不是对象，已保留原文件；修好后再重跑`);
  }
  return { manifest, exists: true, path };
}

function bundleNames(manifest) {
  const bundles = manifest?.dsh?.profile?.bundles;
  return Array.isArray(bundles) ? bundles : [];
}

function bundleSelected(manifest) {
  return bundleNames(manifest).includes(PLUGIN_NAME);
}

// withBundles 只改 dsh.profile.bundles，其余键（含 dsh 下的桌面态字段与
// profile 的 dependencies）原样带过。
function withBundles(manifest, bundles) {
  const dsh = manifest.dsh && typeof manifest.dsh === "object" ? manifest.dsh : {};
  const profile = dsh.profile && typeof dsh.profile === "object" ? dsh.profile : {};
  return { ...manifest, dsh: { ...dsh, profile: { ...profile, bundles } } };
}

// 2 空格 + 尾换行：与 DSH saveManifest 逐字同格式，避免一次安装把整份
// profile manifest 重排成另一种风格。
function writeProfileManifest(targets, manifest, ctx) {
  const path = profileManifestPath(targets);
  ctx.atomicWriteFile(path, `${JSON.stringify(manifest, null, 2)}\n`);
  return path;
}

// selectBundle 追加到数组末尾（幂等）：DSH 的层顺序就是数组顺序，追加等价于
// 「最后应用」，与手动在面板里启用一个组合包一致。
function selectBundle(targets, opts, ctx) {
  const { manifest, path } = readProfileManifest(targets);
  const bundles = bundleNames(manifest);
  if (bundles.includes(PLUGIN_NAME)) return { action: "present", path };
  if (opts.dryRun) return { action: "planned", path };
  writeProfileManifest(targets, withBundles(manifest, [...bundles, PLUGIN_NAME]), ctx);
  return { action: "selected", path };
}

// deselectBundle 只摘本包名，其它组合包顺序不动。manifest 不存在或没登记时
// 不写盘——卸载不该凭空造一份 profile manifest。
function deselectBundle(targets, opts, ctx) {
  const { manifest, path } = readProfileManifest(targets);
  const bundles = bundleNames(manifest);
  if (!bundles.includes(PLUGIN_NAME)) return { action: "absent", path };
  if (opts.dryRun) return { action: "planned-removal", path };
  const next = bundles.filter((name) => name !== PLUGIN_NAME);
  writeProfileManifest(targets, withBundles(manifest, next), ctx);
  return { action: "removed", path };
}

// ---- profile 受管块（迁移用）----

// 5 条插件行已经搬进包内的 cordis.patch.yml（组合包层）。受管块只剩迁移职责：
// 旧装配把同样的 5 条写进 profile patch，与组合包层并存会让同 id 被插两次
// （insert 是追加、不覆盖），所以安装时必须先把块摘掉再登记组合包。

function findBlock(lines) {
  let start = -1;
  let end = -1;
  for (let i = 0; i < lines.length; i += 1) {
    if (lines[i].trim() === BLOCK_START) start = i;
    if (lines[i].trim() === BLOCK_END) end = i;
  }
  return { start, end };
}

// blockState 用于安装前的校验：残块（只有首/尾标记，或顺序颠倒）必须在写
// 任何文件之前报错——盲摘会把用户条目卷进去。
export function blockState(content) {
  const { start, end } = findBlock(content.split("\n"));
  if (start >= 0 && end >= start) return "complete";
  if (start >= 0 || end >= 0) return "incomplete";
  return "missing";
}

export function incompleteBlockError() {
  return "managed 块标记不完整（只有首标记或尾标记），已保留原文件，请手工处理";
}

// scrubManagedBlock 删掉受管块，块外内容保留。残块报错——与安装同一条
// 原则：不知道边界在哪里，宁可让人工收拾。
export function scrubManagedBlock(current) {
  const lines = current.split("\n");
  const { start, end } = findBlock(lines);
  if (start < 0 && end < 0) return { content: current, action: "absent" };
  if (start < 0 || end < start) throw new Error(incompleteBlockError());
  const next = [...lines.slice(0, start), ...lines.slice(end + 1)].join("\n");
  return { content: next, action: next === current ? "unchanged" : "removed" };
}

// ---- pnpm link ----

// findOnPath 显式解析可执行文件，不依赖 spawn 的 ENOENT：Windows 上的 pnpm
// 可能是 .cmd shim，而「没装 pnpm」与「pnpm 自己失败」需要给出不同的修复
// 指引（前者是可执行的安装命令，后者是退出码与日志）。
function findOnPath(name) {
  const pathEnv = process.env.PATH || "";
  const exts =
    process.platform === "win32"
      ? (process.env.PATHEXT || ".COM;.EXE;.BAT;.CMD").split(";").filter(Boolean)
      : [""];
  for (const dir of pathEnv.split(delimiter)) {
    if (!dir) continue;
    for (const ext of exts) {
      const candidate = join(dir, name + ext);
      if (!existsSync(candidate)) continue;
      try {
        if (!lstatSync(candidate).isDirectory()) return candidate;
      } catch {
        /* 权限/竞态，继续找 */
      }
    }
  }
  return "";
}

function quoteCmdArg(arg) {
  return `"${String(arg).replace(/"/g, '""')}"`;
}

function runPnpm(pnpmPath, args, cwd) {
  const options = {
    cwd,
    encoding: "utf8",
    windowsHide: true,
    env: process.env,
  };
  // .cmd/.bat 不能直接交给 CreateProcess：走 cmd.exe，并把整条命令作为
  // 一个已带外层引号的参数交给 /s /c（windowsVerbatimArguments 防止 Node
  // 再把内层引号转义成 \"，cmd 不认那种形式）。
  if (process.platform === "win32" && /\.(cmd|bat)$/i.test(pnpmPath)) {
    const line = [pnpmPath, ...args].map(quoteCmdArg).join(" ");
    return spawnSync(process.env.ComSpec || "cmd.exe", ["/d", "/s", "/c", `"${line}"`], {
      ...options,
      windowsVerbatimArguments: true,
    });
  }
  return spawnSync(pnpmPath, args, options);
}

function tail(text, limit = 500) {
  const chars = [...String(text || "")];
  return chars.length > limit ? chars.slice(-limit).join("") : chars.join("");
}

// packageLinkState 区分四种形态：
//   linked  —— 我们（或 pnpm）装的 symlink/junction，且指向的目录还在；
//   broken  —— 链接还在、目标没了（中立目录被删/没建），只靠目录探测会当成负载；
//   market  —— npm/pnpm 实装出来的真实目录，不能被 link 覆盖；
//   missing —— 还没装。
//
// Windows junction 的 lstat 不一定报 symlink，所以再用 realpath 对照一次。
// 对照基准是**父目录的 realpath**，不是 resolve(target)：后者在父路径本身是
// 符号链接时（macOS 的 /var → /private/var、Linux 的 /home 链接）会把一个
// 正常的实体目录误判成 link，市场实装互斥就会失效。
export function packageLinkState(profileDir, name) {
  const target = join(profileDir, "node_modules", name);
  let st;
  try {
    st = lstatSync(target);
  } catch {
    return "missing";
  }
  let linked = st.isSymbolicLink();
  if (!linked) {
    try {
      const canonical = join(realpathSync(dirname(target)), basename(target));
      linked = resolve(realpathSync(target)) !== resolve(canonical);
    } catch {
      /* realpath 失败：按实体目录处理，交给下面的 market 判定 */
    }
  }
  if (linked) {
    try {
      realpathSync(target);
    } catch {
      return "broken";
    }
    return "linked";
  }
  return st.isDirectory() ? "market" : "missing";
}

// profileLinkState 一次报告两个包的形态：profile 里宿主桥与面板是两条独立
// 的 node_modules 条目，任一被市场实装占用都不能整体 link（pnpm add 会失败
// 或覆盖）。键名 host/panel 是 status 的稳定字段。
export function profileLinkState(profileDir) {
  return {
    host: packageLinkState(profileDir, PLUGIN_NAME),
    panel: packageLinkState(profileDir, PANEL_NAME),
  };
}

function marketPackages(profileDir) {
  const states = profileLinkState(profileDir);
  return [["host", PLUGIN_NAME], ["panel", PANEL_NAME]]
    .filter(([key]) => states[key] === "market")
    .map(([, name]) => name);
}

function marketWarning(names) {
  return (
    `检测到市场实装（npm 安装的 ${names.join("、")}）：跳过 link 编排以免覆盖；` +
    `要切回开发态，先在 profile 目录 pnpm remove ${names.join(" ")}`
  );
}

// linkSpecs 的两个 link 源：宿主包在中立目录根，面板是其中的面板子包。
function linkSpecs(targets) {
  return [
    `${PLUGIN_NAME}@link:${targets.neutralDir}`,
    `${PANEL_NAME}@link:${join(targets.neutralDir, PANEL_DIR)}`,
  ];
}

function linkProfile(targets, warnings, dryRun) {
  const market = marketPackages(targets.profileDir);
  if (market.length) {
    warnings.push(marketWarning(market));
    return "skipped-market";
  }
  const specs = linkSpecs(targets);
  if (dryRun) {
    process.stdout.write(`[dry-run] pnpm add ${specs.join(" ")}（cwd ${targets.profileDir}）\n`);
    return "dry-run";
  }
  const pnpm = findOnPath("pnpm");
  if (!pnpm) {
    throw new Error(
      `pnpm 不在 PATH：无法把中立目录链进 profile。请安装 pnpm 后重跑，或手动执行: ` +
        `cd ${targets.profileDir} && pnpm add ${specs.join(" ")}`,
    );
  }
  mkdirSync(targets.profileDir, { recursive: true });
  const res = runPnpm(pnpm, ["add", ...specs], targets.profileDir);
  if (res.error) throw new Error(`pnpm add 失败: ${res.error.message}`);
  if (res.status !== 0) {
    throw new Error(
      `pnpm add 失败（退出码 ${res.status}）：\n${tail(res.stderr || res.stdout)}`,
    );
  }
  return "linked";
}

function unlinkProfile(targets, warnings, dryRun) {
  const market = marketPackages(targets.profileDir);
  if (market.length) {
    warnings.push(marketWarning(market));
    return "skipped-market";
  }
  if (dryRun) {
    process.stdout.write(
      `[dry-run] pnpm remove ${PLUGIN_NAME} ${PANEL_NAME}（cwd ${targets.profileDir}）\n`,
    );
    return "dry-run";
  }
  const pnpm = findOnPath("pnpm");
  if (!pnpm) {
    warnings.push(
      `pnpm 不在 PATH：跳过 pnpm remove。profile 里的 link 需要手动清掉：` +
        `cd ${targets.profileDir} && pnpm remove ${PLUGIN_NAME} ${PANEL_NAME}`,
    );
    return "skipped-no-pnpm";
  }
  const res = runPnpm(pnpm, ["remove", PLUGIN_NAME, PANEL_NAME], targets.profileDir);
  if (res.error || res.status !== 0) {
    warnings.push(
      `pnpm remove 未完成（可手动执行: cd ${targets.profileDir} && ` +
        `pnpm remove ${PLUGIN_NAME} ${PANEL_NAME}）` +
        (res.error ? `: ${res.error.message}` : `:\n${tail(res.stderr || res.stdout)}`),
    );
    return "failed";
  }
  return "removed";
}

// ---- 混合所有权配置 / 附加编排 ----

// profile 现在是两层混合所有权：
//   cordis.patch.yml       全归用户（我们只摘旧受管块，不再写入任何条目）
//   package.json           我们只维护 dsh.profile.bundles 里的一个包名
//
// 迁移顺序是硬约束：**先摘块、再登记组合包**。反序会让同 id 在组合包层与
// profile 层各插一次（insert 是追加、不覆盖），loader 直接重复挂载；两条路径
// 之间任何一步失败，块也已经先摘掉了（「迁移顺序」用例把 manifest 造成目录来
// 观察这一点）。
function mergeOwnedConfig(targets, templates, opts, ctx) {
  const block = scrubProfileBlock(targets, opts, ctx);
  const bundle = selectBundle(targets, opts, ctx);
  if (opts.dryRun) {
    const bundlePlan =
      bundle.action === "planned" ? `登记到 ${bundle.path}` : "已登记，无需改动";
    const blockPlan = block.action === "planned" ? "；旧受管块将摘除" : "";
    process.stdout.write(`[dry-run] 组合包: ${bundlePlan}${blockPlan}\n`);
  }
  return {
    label: "profile",
    action: block.action,
    path: targets.profilePath,
    bundle: bundle.action,
    manifestPath: bundle.path,
  };
}

// scrubProfileBlock 摘掉旧装配写进 profile patch 的受管块。全新 profile 没有
// patch 文件时什么都不做——patch 归 DSH 建，安装器不再代劳。
function scrubProfileBlock(targets, opts, ctx) {
  const existing = ctx.readIfExists(targets.profilePath);
  if (existing === null) return { action: "absent", path: targets.profilePath };
  const scrubbed = scrubManagedBlock(existing);
  if (scrubbed.action !== "removed") return { action: "absent", path: targets.profilePath };
  if (!opts.dryRun) ctx.atomicWriteFile(targets.profilePath, scrubbed.content);
  return { action: opts.dryRun ? "planned" : "removed", path: targets.profilePath };
}

function scrubOwnedConfig(targets, state, opts, ctx) {
  // 核心在删除文件之后才调用本钩子；DSH 的卸载语义是整目录清场，所以核心
  // 对「被改过的文件」保留、越界条目跳过、状态文件损坏的告警在这里都不成立
  // ——先摘掉这些告警，再由 uninstallExtra 统一清掉中立目录。
  const ignores = [
    "内容已被修改，未删除",
    "状态文件里的路径越界",
    "按无状态处理，只删与当前模板一致的文件",
  ];
  for (let i = ctx.warnings.length - 1; i >= 0; i -= 1) {
    if (ignores.some((text) => ctx.warnings[i].includes(text))) ctx.warnings.splice(i, 1);
  }

  // 卸载是反向操作：先取消组合包登记，再摘遗留受管块（老装配可能还在），
  // 最后交给 uninstallExtra 摘链接、删中立目录。profile manifest 坏掉时取消
  // 登记只告警：整场卸载不能因为一份读不了的 profile 配置半途而废，否则
  // 用户得先修好 manifest 才能清掉中立目录。
  let bundle;
  try {
    bundle = deselectBundle(targets, opts, ctx);
  } catch (err) {
    ctx.warn(`${err.message}；本次卸载跳过组合包取消登记`);
    bundle = { action: "unreadable", path: profileManifestPath(targets) };
  }
  const block = scrubProfileBlock(targets, opts, ctx);
  return {
    label: "profile",
    action: block.action,
    path: targets.profilePath,
    bundle: bundle.action,
    manifestPath: bundle.path,
  };
}

// 状态写入之后跑 pnpm link；失败只影响退出码，不回滚已落盘文件。
function installExtra(targets, opts, ctx) {
  let linkAction;
  let exitCode = 0;
  try {
    linkAction = linkProfile(targets, ctx.warnings, opts.dryRun);
  } catch (err) {
    ctx.warnings.push(err.message);
    exitCode = 1;
  }
  // 迁移前的 dry-run 顺序是「pnpm 计划 → 二进制路径 → 摘要」：link 计划由
  // linkProfile 打印，这里补上紧随其后的二进制行。非 dry-run 不打印。
  if (opts.dryRun) {
    const bundledTemplate = (ctx.templates ?? []).some((file) => isBinaryRel(file.rel));
    const bundledLabel = bundledTemplate
      ? ctx.bundledBinary
      : "（未找到，运行时按定位链回退）";
    process.stdout.write(`[dry-run] specrune 二进制: ${bundledLabel}\n`);
  }
  return { linkAction, exitCode };
}

// 卸载时 pnpm remove 与中立目录清场。dry-run 只打印计划，不跑 pnpm、不删盘。
function uninstallExtra(targets, state, opts, ctx) {
  if (!opts.dryRun) {
    unlinkProfile(targets, ctx.warnings, false);
    // 中立目录整目录归本工具（名字就是我们起的）。里面的文件被用户改过
    // 也不保护——卸载语义就是清场。
    rmSync(targets.neutralDir, { recursive: true, force: true });
  } else {
    unlinkProfile(targets, ctx.warnings, true);
  }
  return {};
}

function legacyWarnings(targets, warnings, ctx) {
  const bundledBinary = ctx.bundledBinary ?? (ctx.locateBinary ? ctx.locateBinary() : "");
  const templates = ctx.templates ?? [];
  if (bundledBinary && !templates.some((file) => isBinaryRel(file.rel))) {
    warnings.push(missingBinaryWarning(bundledBinary));
  }
}

// ---- 输出：保持迁移前逐字一致 ----

function installPlanLines() {
  // DSH 的 dry-run 输出顺序由 installExtra 控制（pnpm 计划在前、二进制行在后）。
  return "";
}

// 组合包动作的文案：install 与 uninstall 摘要共用，避免两处各写一套状态词。
const BUNDLE_ACTIONS = {
  selected: "已登记",
  present: "已登记",
  planned: "将登记",
  "planned-removal": "将取消登记",
  removed: "已取消登记",
  absent: "未登记",
  unreadable: "未取消（manifest 读写失败）",
};

function bundleActionLabel(action) {
  return BUNDLE_ACTIONS[action] ?? "未登记";
}

function installSummary(result) {
  const { targets, bundledBinary, skills, stats, merge, opts } = result;
  const bundledTemplate = result.templates.find((file) => isBinaryRel(file.rel));
  const bundledLabel = bundledTemplate ? bundledBinary : "（未找到，运行时按定位链回退）";
  const prefix = opts.dryRun ? "[dry-run] " : "";
  return (
    `${prefix}specrune-dsh-host ${PKG.version} 安装（scope=global）\n` +
    `  home: ${targets.home}\n` +
    `  profile: ${targets.profile}（${profileManifestPath(targets)}）\n` +
    `  中立目录: ${targets.neutralDir}\n` +
    `  二进制: ${bundledLabel}\n` +
    `  技能: ${skills ? `${skills.scope} ${skills.sharedRoot}` : "未安装（CLI 不可用或失败）"}\n` +
    `  新增 ${stats.created.length} / 更新 ${stats.updated.length} / 未变 ${stats.unchanged.length} / 保留 ${stats.skipped.length}\n` +
    `  组合包: ${bundleActionLabel(merge?.bundle)}（${merge?.manifestPath ?? "-"}）\n` +
    `  旧受管块: ${merge ? merge.action : "absent"} / link: ${result.extra?.linkAction}\n`
  );
}

function uninstallSummary(result, ctx) {
  const { targets, skill, scrub, opts } = result;
  const prefix = opts.dryRun ? "[dry-run] " : "";
  return (
    `${prefix}specrune-dsh-host 卸载（scope=global）\n` +
    `  home: ${targets.home}\n` +
    `  profile: ${targets.profile}（${profileManifestPath(targets)}）\n` +
    `  中立目录: ${targets.neutralDir}\n` +
    `  技能: ${skill.record ? `${skill.record.scope} ${skill.record.sharedRoot}` : "未变更（CLI 不可用或失败）"}\n` +
    `  组合包: ${bundleActionLabel(scrub?.bundle)} / 旧受管块: ${scrub ? scrub.action : "absent"}\n` +
    `  状态文件: ${ctx.stateFileExisted ? "删除" : "不存在"}\n`
  );
}

// statusFiles 用「状态文件 + 当前模板」的并集：install 跳过的用户改动文件
// 不在状态里，只按状态列会把它从 status 里静默漏掉——文件明明在盘上，
// 报告却像没这回事。越界条目只告警并跳过，不读中立目录之外。
function statusFiles(targets, state, ctx) {
  const bundledBinary = ctx.locateBinary ? ctx.locateBinary() : locateBundledBinary();
  const templates = new Map(templateFiles(bundledBinary).map((f) => [f.rel, hashContent(f.content)]));
  const known = new Map((state?.files ?? []).map((entry) => [entry.path, entry]));
  for (const path of templates.keys()) {
    if (!known.has(path)) known.set(path, { path, sha256: null });
  }
  const files = [];
  for (const entry of known.values()) {
    let abs;
    try {
      abs = resolveWithin(targets.neutralDir, entry.path);
    } catch (err) {
      ctx.warn(`${targets.statePath}: 忽略越界条目 ${entry.path}（${err.message}）`);
      continue;
    }
    const existing = readTemplateExisting(abs, isBinaryRel(entry.path));
    let stateName = "missing";
    if (existing !== null) {
      const current = hashContent(existing);
      stateName = current === (entry.sha256 ?? templates.get(entry.path)) ? "ok" : "modified";
    }
    files.push({ path: entry.path, sha256: entry.sha256, state: stateName });
  }
  return files;
}

// bundleStatus 只读：manifest 坏了也要能出 status，所以降级成告警而不是抛错。
function bundleStatus(targets, ctx, managedBlockState) {
  let selected = false;
  try {
    selected = bundleSelected(readProfileManifest(targets).manifest);
  } catch (err) {
    ctx.warn(err.message);
  }
  return {
    selected,
    // 任何残留都算 stale：完整块会与组合包层双插，残块连边界都不确定。
    staleBlock: managedBlockState === "complete" || managedBlockState === "incomplete",
  };
}

// 返回完整 payload：DSH 的 home/profile/链接字段在旧输出里有固定顺序。
function statusPayload(targets, state, ctx, payload) {
  const existingProfile = ctx.readIfExists(targets.profilePath);
  const managedBlockState = existingProfile === null ? "absent" : blockState(existingProfile);
  const links = profileLinkState(targets.profileDir);
  return {
    scope: "global",
    home: targets.home,
    profile: targets.profile,
    profilePath: targets.profilePath,
    profileManifestPath: profileManifestPath(targets),
    neutralDir: targets.neutralDir,
    statePath: targets.statePath,
    installed: Boolean(payload.installed),
    protocol: payload.protocol,
    version: payload.version,
    cli: payload.cli,
    cliPath: state?.cliPath ?? null,
    files: payload.files,
    managedBlock: managedBlockState,
    bundle: bundleStatus(targets, ctx, managedBlockState),
    links,
    skills: payload.skills,
    // DSH 没有项目级安装目录，另一 scope 恒为不支持。
    otherScope: { scope: "project", supported: false, root: null, installed: false, found: [] },
  };
}

function bundleSummaryLine(bundle) {
  if (!bundle?.selected) return "未登记（重跑 specrune-dsh install 迁移为组合包）";
  if (bundle.staleBlock) return "已登记（profile patch 仍残留受管块，重跑 install 摘除）";
  return "已登记";
}

function statusSummary(payload, targets, ctx) {
  const links = payload.links;
  const lines = [
    `scope: global`,
    `home: ${payload.home}`,
    `profile: ${payload.profile}`,
    `  patch: ${payload.profilePath}`,
    `  受管块: ${payload.managedBlock}`,
    `  组合包: ${bundleSummaryLine(payload.bundle)}`,
    `  中立目录: ${payload.neutralDir}`,
    `  link: host=${links.host} panel=${links.panel}`,
    `CLI: ${payload.cli ?? "unknown"}${payload.cliPath ? `（${payload.cliPath}）` : ""}`,
    `状态文件: ${payload.statePath}`,
    `技能: ${core.skillsLabel(payload.skills)}`,
    `其它 scope: project — 不支持（DSH 只有机器级安装）`,
  ];
  if (!payload.installed) {
    const suffix = ctx.state === null && !ctx.stateError ? "（无状态文件）" : "";
    lines.push(`状态: 未安装${suffix}`);
    return lines.join("\n") + "\n";
  }
  lines.push(`状态: 已安装（${PLUGIN_NAME} ${payload.version}，protocol ${payload.protocol}）`);
  for (const file of payload.files) {
    const label = { ok: "正常", modified: "已修改", missing: "缺失" }[file.state] || file.state;
    lines.push(`  ${file.path}: ${label}`);
  }
  return lines.join("\n") + "\n";
}

// DSH 只有机器级安装：显式传 project 会纠正为 global，并输出实际 scope。
function actualScope(requested) {
  return { scope: "global", correctedFrom: requested === "project" ? "project" : "" };
}

function scopeCorrectionWarning() {
  return "已按 global 安装（DSH 只有机器级安装，不支持 project scope）";
}

function skillsArgs(sub, targets, opts) {
  const args = [
    "skills",
    sub,
    "--adapter",
    "dsh",
    "--scope",
    "global",
    "--skills-dir",
    join(targets.home, "skills"),
  ];
  if (opts.dryRun) args.push("--dry-run");
  if (opts.force) args.push("--force");
  args.push("--json");
  return args;
}

const adapter = {
  name: "dsh",
  displayName: "specrune-dsh-host",
  command: "specrune-dsh",
  packageName: "specrune-dsh-host",
  version: PKG.version,
  protocol: PROTOCOL,
  coreVersion: REQUIRED_CORE_VERSION,
  moduleUrl: import.meta.url,
  usage: USAGE,
  rootLabel: "中立目录",
  defaultScope: "global",
  scopeHint: "DSH 只有机器级，project 会纠正为 global",
  allowDir: false,
  options: [
    { name: "--home", key: "home" },
    { name: "--profile", key: "profile" },
  ],
  resolveTargets,
  templateFiles,
  actualScope,
  scopeCorrectionWarning,
  missingBinaryWarning,
  loadState,
  isBinaryRel,
  skillsArgs,
  mergeOwnedConfig,
  scrubOwnedConfig,
  installExtra,
  uninstallExtra,
  stateFields(result) {
    const targets = result.targets;
    const bundledTemplate = result.templates.some((file) => isBinaryRel(file.rel));
    return {
      home: targets.home,
      profile: targets.profile,
      cli: bundledTemplate ? "bundled" : "path",
      cliPath: bundledTemplate ? join(targets.neutralDir, ...bundledRel().split("/")) : "",
    };
  },
  installPlanLines,
  installSummary,
  uninstallSummary,
  statusFiles,
  statusPayload,
  statusSummary,
  legacyWarnings,
};

export const { install, uninstall, status, parse, main } = createInstaller(adapter);
export { adapter };
