// specrune-dsh 安装器：把宿主桥装进 DSH 的机器级中立目录，并把 profile
// 受管块挂到当前 profile 上。
//
// 为什么安装器在插件包里、不在 Go CLI 里：宿主装配是插件的版本轴。CLI 一旦
// 保留 DSH 的 profile 格式与 pnpm 编排，就要为每个宿主维护一套模板与擦除
// 分支，版本也会被绑死在 CLI 的发布节奏上。Go 侧只保留一个弃用窗口的
// `init --dsh` 提示（P3c）。
//
// 与 OpenCode/Pi 的差别：DSH 只有机器级 profile，项目内没有配置目录。所以
// 这里写两处仓库外资产：
//   <home>/specrune/                         中立目录（插件源码，唯一真源）
//   <home>/profiles/<profile>/cordis.patch.yml  profile 受管块（只指中立目录）
import { createHash } from "node:crypto";
import {
  chmodSync,
  closeSync,
  existsSync,
  fsyncSync,
  lstatSync,
  mkdirSync,
  openSync,
  readdirSync,
  readFileSync,
  realpathSync,
  renameSync,
  rmSync,
  unlinkSync,
  writeSync,
} from "node:fs";
import { spawnSync } from "node:child_process";
import { createRequire } from "node:module";
import { homedir } from "node:os";
import { basename, delimiter, dirname, join, resolve, sep } from "node:path";
import { fileURLToPath } from "node:url";

const HERE = dirname(fileURLToPath(import.meta.url));
const PKG_ROOT = resolve(HERE, "..");
const PKG = JSON.parse(readFileSync(join(PKG_ROOT, "package.json"), "utf8"));

// 包名在 profile 块、link spec 与 node_modules 探测三处出现，只能有一个来源。
const PLUGIN_NAME = PKG.name;
// 面板是宿主包里的独立子包：profile 里以裸包名挂载，源码住中立目录的
// panel/ 下，pnpm link 指向该子目录。包名在这里是唯一来源。
const PANEL_NAME = "specrune-panel";
const PANEL_DIR = "panel";

// protocol 是后端钩子帧协议的版本，不是产品版本。安装器只检查它，产品命令
// 可以自由演进而不打断已装插件（.specrune/spec/backend/agent-plugin-contract.md）。
export const PROTOCOL = 1;

// 平台映射表是 npm/cli/lib/launcher.js 的 TARGETS 的镜像，那边是唯一出处。
// 安装器运行时不携带 npm/cli 模板，只能抄一份包名与二进制名；漂移由 npm 的
// stage 测试对账。
const NPM_PLATFORM_PACKAGES = {
  "linux-x64": "specrune-linux-x64",
  "linux-arm64": "specrune-linux-arm64",
  "darwin-x64": "specrune-darwin-x64",
  "darwin-arm64": "specrune-darwin-arm64",
  "win32-x64": "specrune-windows-x64",
  "win32-arm64": "specrune-windows-arm64",
};

export const DEFAULT_PROFILE = "desktop";

export const BLOCK_START = "# --- specrune managed（删除下面这条 insert 即可卸载）---";
export const BLOCK_END = "# --- end specrune managed ---";

// 新建 profile patch 时的头注释，与 DSH 自建文件同文——保证文件形态与宿主
// 产物一致、最小可解析。
const DEFAULT_PROFILE_HEADER =
  "# Your patch layer for this dsh profile, applied after every bundle layer:\n" +
  "# a top-level YAML array of loader patch entries (id-targeted config\n" +
  "# overrides, disables, and insert lists; `!!js` expressions allowed).\n";

const USAGE = `specrune-dsh — 把 SpecRune 宿主桥装进 DSH profile

安装（插件包自带 specrune CLI，不需要另装）:
  npm i -g specrune-dsh-host
  specrune-dsh install

不要用 npx：它在临时目录里运行，装出来的中立目录会随缓存清理失效。

用法:
  specrune-dsh install   [--scope global|project] [--home <DSH_HOME>] [--profile <名>] [--dry-run] [--force]
  specrune-dsh uninstall [--scope global|project] [--home <DSH_HOME>] [--profile <名>] [--dry-run] [--force]
  specrune-dsh status    [--scope global|project] [--home <DSH_HOME>] [--profile <名>] [--json]

选项:
  --scope global|project  DSH 只有机器级安装；显式传 project 会纠正为 global 并提示
  --home <路径>      DSH 数据根，默认取环境变量 DSH_HOME，再回退 ~/.dsh
  --profile <名>     DSH profile，默认取环境变量 DSH_PROFILE，再回退 desktop
  --dry-run          只打印计划，不写盘、不改状态文件、不跑 pnpm
  --force            install 覆盖被改过的中立文件（uninstall 总是清场）
  --json             status 以机器可读 JSON 输出
  -h, --help         显示本帮助

安装同时调用自带 CLI 的 'specrune skills install --adapter dsh --scope global
--skills-dir <home>/skills'；技能安装失败只告警，插件安装仍然成功。

退出码: 0 成功，1 运行失败，2 用法错误。
`;

class UsageError extends Error {}

function failUsage(message) {
  throw new UsageError(message);
}

// contentHash 与 Go 侧 ComputeHash 同口径：先把 CRLF 归一成 LF 再哈希。
// 安装器靠它判断中立文件是不是本安装器上一版写的，两边不归一化的话，
// Windows 上同一份逻辑内容会被判成用户改过。
export function contentHash(text) {
  return createHash("sha256").update(text.replace(/\r\n/g, "\n"), "utf8").digest("hex");
}

// rawHash 用于二进制：可执行文件没有「CRLF 归一」的语义，按原始字节记哈希，
// 复制前后逐字节相等才算未变。文本文件仍走 contentHash。
export function rawHash(bytes) {
  return createHash("sha256").update(bytes).digest("hex");
}

// bundledRel 是自带 CLI 在中立目录里的相对路径。DSH 从 <neutral> 运行（或经
// profile symlink），把二进制放在插件旁边比依赖宿主能否看见 profile 的
// node_modules 更稳。
export function bundledRel() {
  return process.platform === "win32" ? "bin/specrune.exe" : "bin/specrune";
}

function isBinaryRel(rel) {
  return rel === bundledRel();
}

function hashContent(content) {
  return Buffer.isBuffer(content) ? rawHash(content) : contentHash(content);
}

function readIfExists(path) {
  try {
    return readFileSync(path, "utf8");
  } catch (err) {
    if (err && err.code === "ENOENT") return null;
    throw err;
  }
}

function readTemplateExisting(path, binary) {
  try {
    return binary ? readFileSync(path) : readFileSync(path, "utf8");
  } catch (err) {
    if (err && err.code === "ENOENT") return null;
    throw err;
  }
}

// atomicWriteFile 先写同目录临时文件、fsync，再 rename 覆盖目标。
// 同目录保证 rename 不跨卷；崩溃最多留下一个临时文件，不会留下半截正文。
//
// Buffer 按字节写入并补可执行位：二进制不能走 utf8 编码参数（fd 写入的第三/四
// 个参数是 offset/length，不是编码），否则写出的不是原字节。
function atomicWriteFile(path, content) {
  const binary = Buffer.isBuffer(content);
  mkdirSync(dirname(path), { recursive: true });
  const tmp = join(
    dirname(path),
    `.${basename(path)}.${process.pid}.${Math.random().toString(16).slice(2)}.tmp`,
  );
  let fd;
  try {
    fd = openSync(tmp, "w", binary ? 0o755 : 0o644);
    if (binary) writeSync(fd, content);
    else writeSync(fd, content, null, "utf8");
    fsyncSync(fd);
    closeSync(fd);
    fd = undefined;
    renameSync(tmp, path);
    if (binary && process.platform !== "win32") {
      // umask 可能剥掉执行位；rename 之后显式补一次（Windows 没有执行位语义）。
      // 失败不阻断安装：不支持的卷上文件仍可被 CLI 以解释器方式拉起。
      try {
        chmodSync(path, 0o755);
      } catch {
        /* 文件系统不支持执行位 */
      }
    }
  } catch (err) {
    if (fd !== undefined) {
      try {
        closeSync(fd);
      } catch {
        /* 已关闭 */
      }
    }
    try {
      unlinkSync(tmp);
    } catch {
      /* 临时文件可能没建出来 */
    }
    throw err;
  }
}

function resolveWithin(root, rel) {
  const rootAbs = resolve(root);
  const abs = resolve(rootAbs, rel);
  if (abs !== rootAbs && !abs.startsWith(rootAbs + sep)) {
    throw new Error(`状态文件里的路径越界：${rel}`);
  }
  return abs;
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

function resolveTargets(opts, warnings) {
  const home = resolveHome(opts);
  const rawProfile = opts.profile !== undefined ? opts.profile : process.env.DSH_PROFILE;
  const { name: profile, valid } = normalizeProfile(rawProfile);
  if (!valid) {
    warnings.push(
      `profile 名 ${JSON.stringify(String(rawProfile).trim())} 非法（1–64 个字母数字/下划线/连字符，` +
        `首字符字母或数字，且不是 Windows 保留名），已回退 ${DEFAULT_PROFILE}。`,
    );
  }
  const profileDir = join(home, "profiles", profile);
  const neutralDir = join(home, "specrune");
  return {
    scope: "global",
    home,
    profile,
    profileDir,
    profilePath: join(profileDir, "cordis.patch.yml"),
    neutralDir,
    statePath: join(neutralDir, "specrune-install.json"),
  };
}

// ---- 自带二进制 ----

// findUpPlatformBinary 是 pnpm 兜底：createRequire 在符号链接布局或非常规
// node_modules 下可能解析不到，此时沿包目录向上按真实目录找。
function findUpPlatformBinary(pkg, binName) {
  for (let dir = HERE; ; dir = dirname(dir)) {
    const bin = join(dir, "node_modules", pkg, "bin", binName);
    try {
      if (existsSync(bin)) return bin;
    } catch {
      // 单个坏目录项继续向上，不让整条查找失败。
    }
    const parent = dirname(dir);
    if (parent === dir) return "";
  }
}

// binaryFromPackageJson 把「平台包 package.json 的解析结果」换算成二进制路径。
// 解析不到或二进制不存在都返回空串，交给下一档。
function binaryFromPackageJson(manifest, binName) {
  const bin = join(dirname(manifest), "bin", binName);
  try {
    return existsSync(bin) ? bin : "";
  } catch {
    return "";
  }
}

// locateBundledBinary 解析本机平台的 specrune 二进制（与 OpenCode/Pi 同款逻辑）：
//   ① SPECRUNE_BIN —— 开发/测试覆盖；
//   ② 以 specrune 依赖为锚解析平台包（npm 在版本冲突时会把平台包塞进
//      node_modules/specrune/node_modules/，只从本包目录出发会漏掉）；
//   ③ 直接从自身依赖树解析（平台包被提升到与本包同级）；
//   ④ 沿 node_modules 向上 fs 查找（pnpm / 非标准安装布局）。
// 找不到返回空串：安装器仍会落盘插件，只是不产出 bin/，运行期回退下一档。
export function locateBundledBinary() {
  const fromEnv = (process.env["SPECRUNE_BIN"] || "").trim();
  if (fromEnv) return fromEnv;
  const pkg = NPM_PLATFORM_PACKAGES[`${process.platform}-${process.arch}`];
  if (!pkg) return "";
  const binName = process.platform === "win32" ? "specrune.exe" : "specrune";
  const req = createRequire(import.meta.url);

  try {
    const specruneRoot = dirname(req.resolve("specrune/package.json"));
    // paths 指向 specrune 包根：先查 specrune/node_modules，再沿祖先查提升后的平台包。
    const manifest = req.resolve(`${pkg}/package.json`, { paths: [specruneRoot] });
    const bin = binaryFromPackageJson(manifest, binName);
    if (bin) return bin;
  } catch {
    // specrune 依赖解析不到（或平台包没装），继续下一档。
  }

  try {
    const manifest = req.resolve(`${pkg}/package.json`);
    const bin = binaryFromPackageJson(manifest, binName);
    if (bin) return bin;
  } catch {
    // 解析不到就交给下面的 fs 兜底。
  }
  return findUpPlatformBinary(pkg, binName);
}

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
function neutralManifest() {
  return (
    JSON.stringify(
      {
        name: PKG.name,
        version: PKG.version,
        private: true,
        description: PKG.description,
        type: "module",
        main: "plugin.js",
      },
      null,
      2,
    ) + "\n"
  );
}

// templateFiles 是本次安装要落盘的全部中立文件。plugin.js 用相对导入引
// locate.js 与 panel_follow.js，三者必须同目录；locale 是插件列表标题/描述
// 的唯一来源；agents 是子代理角色的正文，plugin.js 从 MODULE_DIR/agents 读。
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
export function templateFiles(bundledBinary = locateBundledBinary()) {
  const read = (rel) => readFileSync(join(PKG_ROOT, ...rel.split("/")), "utf8");
  const agents = readdirSync(join(PKG_ROOT, "agents"))
    .filter((name) => name.endsWith(".md"))
    .sort()
    .map((name) => ({ rel: `agents/${name}`, content: read(`agents/${name}`) }));
  const bundled = bundledBinaryEntry(bundledBinary);
  return [
    ...(bundled ? [bundled] : []),
    { rel: "package.json", content: neutralManifest() },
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

// ---- profile 受管块 ----

// 面板挂载行：与 PR #84 的 dshExtraManagedLines 逐字一致。面板作为独立插件
// 条目挂在宿主桥之后，DSH 据 panel/package.json 的 dsh.client 加载浏览器半侧。
function panelMountLines() {
  return `    - id: ${PANEL_NAME}\n      name: "${PANEL_NAME}"\n      config: {}\n`;
}

// managedBlock 逐字移植 PR #84 的 DshManagedBlock：插件条目 + 三个
// dsh-tool-subagent 实例。三个角色各挂一个实例，是因为 DSH 把「选哪个
// provider」放在配置里（Config.provider 是必填字符串），工具参数里没有角色位。
export function managedBlock() {
  const lines = [];
  lines.push(BLOCK_START);
  lines.push("# 由 specrune init --dsh 写入。插件住在机器级中立目录 ~/.dsh/specrune/，");
  lines.push("# profile 块只指这一处，与任何项目的生死解耦。cordis-plugin-include 间接");
  lines.push("# 包含在真实桌面宿主里静默失效（loader 只挂内置 cordis:include，该包作为普通");
  lines.push("# 条目不激活、日志无痕迹），故直挂。换机器后重跑 specrune init --dsh 刷新此行。");
  lines.push("- insert:");
  lines.push("    - id: specrune");
  lines.push(`      name: "${PKG.name}"`);
  lines.push("      config: {}");
  lines.push("    # 三个角色各挂一个 subagent 工具实例。DSH 把「选哪个 provider」放在配置里");
  lines.push("    # （Config.provider 是必填字符串），工具参数里没有角色位——所以一个 provider");
  lines.push("    # 只能是一个角色，三个角色就是三个实例，toolName 各异以便模型区分。");
  lines.push("    # maxDepth 用 provider-managed：递归预算交给本地 provider 背后的 DSH 运行时，");
  lines.push("    # 而不是由这一层再设一道（设了会要求 provider 声明 depthLimit 能力）。");
  for (const role of ["implement", "check", "research"]) {
    lines.push(`    - id: specrune-subagent-${role}`);
    lines.push('      name: "@deepseek-ai/dsh-tool-subagent"');
    lines.push("      config:");
    lines.push(`        provider: specrune-${role}`);
    lines.push(`        toolName: specrune_${role}`);
    lines.push("        maxDepth: provider-managed");
  }
  const extra = panelMountLines();
  if (extra) lines.push(extra.replace(/\n$/, ""));
  lines.push(BLOCK_END);
  return lines.join("\n") + "\n";
}

function findBlock(lines) {
  let start = -1;
  let end = -1;
  for (let i = 0; i < lines.length; i += 1) {
    if (lines[i].trim() === BLOCK_START) start = i;
    if (lines[i].trim() === BLOCK_END) end = i;
  }
  return { start, end };
}

// blockState 只用于安装前的校验：残块（只有首/尾标记，或顺序颠倒）必须
// 在写任何文件之前报错——盲写会把用户条目卷进去。
export function blockState(content) {
  const { start, end } = findBlock(content.split("\n"));
  if (start >= 0 && end >= start) return "complete";
  if (start >= 0 || end >= 0) return "incomplete";
  return "missing";
}

export function incompleteBlockError() {
  return "managed 块标记不完整（只有首标记或尾标记），已保留原文件，请手工处理";
}

// spliceManagedBlock 替换或追加受管块。返回值 action 供安装结果汇报；
// 块外内容逐行原样保留（含行尾 \r），只有块本身按模板重写。
export function spliceManagedBlock(current, block = managedBlock()) {
  const lines = current.split("\n");
  const { start, end } = findBlock(lines);
  if (start >= 0 && end >= start) {
    const replacement = block.endsWith("\n") ? block.slice(0, -1) : block;
    const next = [
      ...lines.slice(0, start),
      ...replacement.split("\n"),
      ...lines.slice(end + 1),
    ].join("\n");
    return { content: next, action: next === current ? "unchanged" : "updated" };
  }
  if (start >= 0 || end >= 0) throw new Error(incompleteBlockError());
  // 无块：追加到末尾，前面补一个空行与既有条目隔开。
  const sep = current !== "" && !current.endsWith("\n") ? "\n" : "";
  return { content: current + sep + "\n" + block, action: "updated" };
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

// ---- 命令实现 ----

function printWarnings(warnings) {
  for (const w of warnings) process.stderr.write(`! ${w}\n`);
}

const SKILLS_ADAPTER = "dsh";

// runSkillsCli 调安装器自带的 CLI。未解析到平台二进制时回退 PATH 的
// `specrune`；Windows 上裸命令与 .cmd/.bat 只能经 cmd.exe 拉起。
function runSkillsCli(bundledBinary, args) {
  const options = { encoding: "utf8", windowsHide: true, env: process.env };
  const command = bundledBinary || "specrune";
  if (process.platform === "win32" && (!bundledBinary || /\.(cmd|bat)$/i.test(command))) {
    const line = [command, ...args].map(quoteCmdArg).join(" ");
    return spawnSync(process.env.ComSpec || "cmd.exe", ["/d", "/s", "/c", `"${line}"`], {
      ...options,
      windowsVerbatimArguments: true,
    });
  }
  return spawnSync(command, args, options);
}

// DSH 只有机器级安装：---scope project 会纠正为 global，并输出实际 scope。
function actualScope(requested) {
  return { scope: "global", correctedFrom: requested === "project" ? "project" : "" };
}

function skillsArgs(sub, targets, opts) {
  const args = [
    "skills",
    sub,
    "--adapter",
    SKILLS_ADAPTER,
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

// rerunCommand 把失败后的补跑命令写成可直接粘贴的形式：含空格的路径必须
// 加引号，否则用户目录（Windows 的 `C:\Users\John Doe`）会把命令拆成两个参数。
function shellArg(arg) {
  const text = String(arg);
  return /\s/.test(text) ? `"${text}"` : text;
}

function rerunCommand(args) {
  return `specrune ${args.map(shellArg).join(" ")}`;
}

function normalizeSkillsState(raw) {
  if (!raw || typeof raw !== "object") {
    return { scope: "unknown", sharedRoot: null, extraRoots: [], version: null };
  }
  return {
    scope: typeof raw.scope === "string" && raw.scope !== "" ? raw.scope : "unknown",
    sharedRoot:
      typeof raw.sharedRoot === "string" && raw.sharedRoot !== "" ? raw.sharedRoot : null,
    extraRoots: Array.isArray(raw.extraRoots) ? raw.extraRoots : [],
    version: typeof raw.version === "string" && raw.version !== "" ? raw.version : null,
  };
}

function skillsRecord(parsed, targets) {
  if (!parsed || typeof parsed !== "object") return null;
  return {
    scope: typeof parsed.scope === "string" && parsed.scope !== "" ? parsed.scope : targets.scope,
    sharedRoot: typeof parsed.sharedRoot === "string" ? parsed.sharedRoot : "",
    extraRoots: Array.isArray(parsed.extraRoots) ? parsed.extraRoots : [],
    // CLI 的 skills --json 不带版本；记录安装器版本，至少能判断由哪一版写入。
    version:
      typeof parsed.version === "string" && parsed.version !== ""
        ? parsed.version
        : PKG.version,
  };
}

// runSkills 执行 install / remove。技能失败不回滚插件安装，只给出告警与重跑命令。
function runSkills(sub, targets, bundledBinary, opts) {
  const args = skillsArgs(sub, targets, opts);
  const label = sub === "install" ? "安装" : "移除";
  let result;
  try {
    result = runSkillsCli(bundledBinary, args);
  } catch (err) {
    return {
      record: null,
      warnings: [`技能${label}失败（${err.message}）；插件不受影响。重跑: ${rerunCommand(args)}`],
    };
  }
  if (result.error) {
    return {
      record: null,
      warnings: [
        `技能${label}失败（${result.error.message}）；插件不受影响。重跑: ${rerunCommand(args)}`,
      ],
    };
  }
  if (result.status !== 0) {
    const detail = String(result.stderr || result.stdout || "").trim();
    return {
      record: null,
      warnings: [
        `技能${label}失败（退出码 ${result.status}${detail ? `：${detail}` : ""}）；` +
          `插件不受影响。重跑: ${rerunCommand(args)}`,
      ],
    };
  }
  let parsed;
  try {
    parsed = JSON.parse(String(result.stdout || ""));
  } catch (err) {
    return {
      record: null,
      warnings: [
        `技能${label}返回的 JSON 解析失败（${err.message}）；插件不受影响。重跑: ${rerunCommand(args)}`,
      ],
    };
  }
  return {
    record: skillsRecord(parsed, targets),
    warnings: Array.isArray(parsed.warnings) ? parsed.warnings : [],
  };
}

// querySkillsStatus 合并 CLI 实时状态与状态文件里的落点记录；旧状态没有
// skills 字段时显示 unknown，不报错。
function querySkillsStatus(targets, bundledBinary, state) {
  const recorded = normalizeSkillsState(state?.skills);
  const fallback = {
    ...recorded,
    source: recorded.scope === "unknown" ? "unknown" : "state",
    managed: null,
    files: null,
    missing: [],
    drifted: [],
  };
  // 旧状态没有 skills 字段：按 unknown 处理，不再用实时 CLI 覆盖这份未知。
  if (
    state !== null &&
    (state.skills === undefined ||
      state.skills === null ||
      typeof state.skills !== "object")
  ) {
    return fallback;
  }
  let result;
  try {
    result = runSkillsCli(bundledBinary, skillsArgs("status", targets, {}));
  } catch {
    return fallback;
  }
  if (result.error || result.status !== 0) return fallback;
  let parsed;
  try {
    parsed = JSON.parse(String(result.stdout || ""));
  } catch {
    return fallback;
  }
  return {
    scope: typeof parsed.scope === "string" ? parsed.scope : "global",
    sharedRoot:
      typeof parsed.sharedRoot === "string" ? parsed.sharedRoot : recorded.sharedRoot,
    extraRoots: Array.isArray(parsed.extraRoots) ? parsed.extraRoots : recorded.extraRoots,
    version: recorded.version ?? (typeof parsed.version === "string" ? parsed.version : null),
    managed: Boolean(parsed.managed),
    files: typeof parsed.files === "number" ? parsed.files : 0,
    missing: Array.isArray(parsed.missing) ? parsed.missing : [],
    drifted: Array.isArray(parsed.drifted) ? parsed.drifted : [],
    source: "cli",
  };
}

function install(opts) {
  const warnings = [];
  const actual = actualScope(opts.scope);
  if (actual.correctedFrom) {
    warnings.push(`已按 ${actual.scope} 安装（DSH 只有机器级安装，不支持 project scope）`);
  }
  const targets = resolveTargets(opts, warnings);

  // 残块必须在任何写盘之前报错：中立目录、profile、状态文件一个都不动。
  const existingProfile = readIfExists(targets.profilePath);
  if (existingProfile !== null && blockState(existingProfile) === "incomplete") {
    throw new Error(`${targets.profilePath}: ${incompleteBlockError()}`);
  }

  const bundledBinary = locateBundledBinary();
  const templates = templateFiles(bundledBinary);
  const bundledTemplate = templates.find((file) => isBinaryRel(file.rel));
  const { state, error } = loadState(targets.statePath);
  if (error) warnings.push(`${error}；按无状态处理，已修改的文件不会被覆盖。`);
  if (!bundledTemplate) {
    warnings.push(missingBinaryWarning(bundledBinary));
  }

  const owned = new Map((state?.files ?? []).map((f) => [f.path, f.sha256]));
  const nextFiles = [];
  const created = [];
  const updated = [];
  const unchanged = [];
  const skipped = [];

  for (const file of templates) {
    const binary = isBinaryRel(file.rel);
    const abs = resolveWithin(targets.neutralDir, file.rel);
    const existing = readTemplateExisting(abs, binary);
    const wanted = hashContent(file.content);

    if (existing === null) {
      if (!opts.dryRun) atomicWriteFile(abs, file.content);
      created.push(file.rel);
      nextFiles.push({ path: file.rel, sha256: wanted });
      continue;
    }

    const current = hashContent(existing);
    if (current === wanted) {
      unchanged.push(file.rel);
      nextFiles.push({ path: file.rel, sha256: wanted });
      continue;
    }

    // 状态里记录的哈希与磁盘一致，说明这是我们上一版写的、用户没动过：
    // 升级直接覆盖。哈希对不上则是用户改过，默认保留（--force 才覆盖）。
    const oursUnmodified = owned.get(file.rel) === current;
    if (oursUnmodified || opts.force) {
      if (!opts.dryRun) atomicWriteFile(abs, file.content);
      updated.push(file.rel);
      nextFiles.push({ path: file.rel, sha256: wanted });
      continue;
    }

    skipped.push(file.rel);
    warnings.push(`${file.rel}: 已存在且内容与当前模板不同，保留原文件（--force 才覆盖）。`);
  }

  // profile 块。
  let profileAction;
  if (existingProfile === null) {
    profileAction = "created";
    if (!opts.dryRun) {
      mkdirSync(targets.profileDir, { recursive: true });
      atomicWriteFile(targets.profilePath, DEFAULT_PROFILE_HEADER + "\n" + managedBlock());
    }
  } else {
    const { content: next, action } = spliceManagedBlock(existingProfile);
    profileAction = action;
    if (action !== "unchanged" && !opts.dryRun) {
      atomicWriteFile(targets.profilePath, next);
    }
  }

  const skill = runSkills("install", targets, bundledBinary, opts);
  warnings.push(...skill.warnings);
  const previousSkills = normalizeSkillsState(state?.skills);
  const skills =
    skill.record ?? (previousSkills.scope === "unknown" ? undefined : previousSkills);
  const nextState = {
    protocol: PROTOCOL,
    version: PKG.version,
    home: targets.home,
    profile: targets.profile,
    cli: bundledTemplate ? "bundled" : "path",
    cliPath: bundledTemplate ? join(targets.neutralDir, ...bundledRel().split("/")) : "",
    files: nextFiles,
  };
  if (skills) nextState.skills = skills;
  if (!opts.dryRun) {
    atomicWriteFile(targets.statePath, `${JSON.stringify(nextState, null, 2)}\n`);
  }

  let exitCode = 0;
  let linkAction;
  try {
    linkAction = linkProfile(targets, warnings, opts.dryRun);
  } catch (err) {
    warnings.push(err.message);
    exitCode = 1;
  }

  const bundledLabel = bundledTemplate ? bundledBinary : "（未找到，运行时按定位链回退）";
  if (opts.dryRun) {
    process.stdout.write(`[dry-run] specrune 二进制: ${bundledLabel}\n`);
  }

  const prefix = opts.dryRun ? "[dry-run] " : "";
  process.stdout.write(
    `${prefix}specrune-dsh-host ${PKG.version} 安装（scope=global）\n` +
      `  home: ${targets.home}\n` +
      `  profile: ${targets.profile}（${targets.profilePath}）\n` +
      `  中立目录: ${targets.neutralDir}\n` +
      `  二进制: ${bundledLabel}\n` +
      `  技能: ${skills ? `${skills.scope} ${skills.sharedRoot}` : "未安装（CLI 不可用或失败）"}\n` +
      `  新增 ${created.length} / 更新 ${updated.length} / 未变 ${unchanged.length} / 保留 ${skipped.length}\n` +
      `  profile 块: ${profileAction} / link: ${linkAction}\n`,
  );
  printWarnings(warnings);
  return exitCode;
}

function uninstall(opts) {
  const warnings = [];
  const targets = resolveTargets(opts, warnings);

  // 残块报错且不写盘：连中立目录与状态文件都不碰，先把人工处理留给人。
  const existingProfile = readIfExists(targets.profilePath);
  let scrub = null;
  if (existingProfile !== null) {
    scrub = scrubManagedBlock(existingProfile);
  }

  const stateExists = existsSync(targets.statePath);
  const prefix = opts.dryRun ? "[dry-run] " : "";

  // 先摘技能再清中立目录：共享技能只在该 adapter 是最后一个使用者时被 CLI 删除。
  const skill = runSkills("remove", targets, locateBundledBinary(), opts);
  warnings.push(...skill.warnings);

  if (!opts.dryRun) {
    if (scrub && scrub.action === "removed") {
      atomicWriteFile(targets.profilePath, scrub.content);
    }
    unlinkProfile(targets, warnings, false);
    // 中立目录整目录归本工具（名字就是我们起的）。里面的文件被用户改过
    // 也不保护——卸载语义就是清场。
    rmSync(targets.neutralDir, { recursive: true, force: true });
  } else {
    unlinkProfile(targets, warnings, true);
  }

  process.stdout.write(
    `${prefix}specrune-dsh-host 卸载（scope=global）\n` +
      `  home: ${targets.home}\n` +
      `  profile: ${targets.profile}（${targets.profilePath}）\n` +
      `  中立目录: ${targets.neutralDir}\n` +
      `  技能: ${skill.record ? `${skill.record.scope} ${skill.record.sharedRoot}` : "未变更（CLI 不可用或失败）"}\n` +
      `  profile 块: ${scrub ? scrub.action : "absent"}\n` +
      `  状态文件: ${stateExists ? "删除" : "不存在"}\n`,
  );
  printWarnings(warnings);
  return 0;
}

function status(opts) {
  const warnings = [];
  const targets = resolveTargets(opts, warnings);
  const { state, error } = loadState(targets.statePath);
  if (error) warnings.push(error);

  const templates = new Map(templateFiles().map((f) => [f.rel, hashContent(f.content)]));
  // 状态文件 + 当前模板的并集：install 跳过的用户改动文件不在状态里，只按
  // 状态列会把它从 status 里静默漏掉——文件明明在盘上，报告却像没这回事。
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
      warnings.push(`${targets.statePath}: 忽略越界条目 ${entry.path}（${err.message}）`);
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

  const existingProfile = readIfExists(targets.profilePath);
  const managedBlockState =
    existingProfile === null ? "absent" : blockState(existingProfile);
  const links = profileLinkState(targets.profileDir);
  const installed = state !== null && files.some((f) => f.state !== "missing");
  const skills = querySkillsStatus(targets, locateBundledBinary(), state);

  const payload = {
    scope: "global",
    home: targets.home,
    profile: targets.profile,
    profilePath: targets.profilePath,
    neutralDir: targets.neutralDir,
    statePath: targets.statePath,
    installed,
    protocol: state?.protocol ?? null,
    version: state?.version ?? null,
    cli: state?.cli ?? "unknown",
    cliPath: state?.cliPath ?? null,
    files,
    managedBlock: managedBlockState,
    links,
    skills,
    // DSH 没有项目级安装目录，另一 scope 恒为不支持。
    otherScope: { scope: "project", supported: false, root: null, installed: false, found: [] },
  };

  if (opts.json) {
    process.stdout.write(`${JSON.stringify(payload, null, 2)}\n`);
    printWarnings(warnings);
    return 0;
  }

  process.stdout.write(
    `scope: global\n` +
      `home: ${targets.home}\n` +
      `profile: ${targets.profile}\n` +
      `  patch: ${targets.profilePath}\n` +
      `  受管块: ${managedBlockState}\n` +
      `  中立目录: ${targets.neutralDir}\n` +
      `  link: host=${links.host} panel=${links.panel}\n` +
      `CLI: ${state?.cli ?? "unknown"}${state?.cliPath ? `（${state.cliPath}）` : ""}\n` +
      `状态文件: ${targets.statePath}\n`,
  );
  const skillsLabel =
    skills.source === "unknown"
      ? "未知（状态文件缺少 skills 字段）"
      : `${skills.scope} ${skills.sharedRoot ?? "?"}` +
        (skills.managed === true
          ? `（受管 ${skills.files} 个文件）`
          : skills.managed === false
            ? "（未受管）"
            : "");
  process.stdout.write(`技能: ${skillsLabel}\n`);
  process.stdout.write(`其它 scope: project — 不支持（DSH 只有机器级安装）\n`);
  if (!installed) {
    process.stdout.write(`状态: 未安装${state === null && error === null ? "（无状态文件）" : ""}\n`);
    printWarnings(warnings);
    return 0;
  }
  process.stdout.write(`状态: 已安装（${PLUGIN_NAME} ${state.version}，protocol ${state.protocol}）\n`);
  for (const file of files) {
    const label = { ok: "正常", modified: "已修改", missing: "缺失" }[file.state];
    process.stdout.write(`  ${file.path}: ${label}\n`);
  }
  printWarnings(warnings);
  return 0;
}

// ---- 参数解析 ----

function parse(argv) {
  const opts = {
    command: "",
    scope: "global",
    home: undefined,
    profile: undefined,
    dryRun: false,
    force: false,
    json: false,
    help: false,
  };
  if (argv.length === 0) {
    opts.help = true;
    return opts;
  }
  const [command, ...rest] = argv;
  if (command === "help" || command === "-h" || command === "--help") {
    opts.help = true;
    return opts;
  }
  if (!["install", "uninstall", "status"].includes(command)) {
    failUsage(`未知子命令：${command}`);
  }
  opts.command = command;

  for (let i = 0; i < rest.length; i += 1) {
    const arg = rest[i];
    if (arg === "--dry-run") {
      opts.dryRun = true;
    } else if (arg === "--force") {
      opts.force = true;
    } else if (arg === "--json") {
      opts.json = true;
    } else if (arg === "-h" || arg === "--help") {
      opts.help = true;
    } else if (arg === "--home" || arg === "--profile" || arg === "--scope") {
      const value = rest[i + 1];
      if (value === undefined || value === "" || value.startsWith("-")) {
        failUsage(`${arg} 需要一个值`);
      }
      i += 1;
      if (arg === "--home") opts.home = value;
      else if (arg === "--profile") opts.profile = value;
      else {
        if (value !== "global" && value !== "project") {
          failUsage(`--scope 取值无效：${value}（可选 global / project；DSH 只有机器级，project 会纠正为 global）`);
        }
        opts.scope = value;
      }
    } else if (arg.startsWith("--scope=")) {
      const value = arg.slice("--scope=".length);
      if (value !== "global" && value !== "project") {
        failUsage(`--scope 取值无效：${value}（可选 global / project；DSH 只有机器级，project 会纠正为 global）`);
      }
      opts.scope = value;
    } else if (arg.startsWith("--home=")) {
      const value = arg.slice("--home=".length);
      if (value === "") failUsage("--home 需要一个值");
      opts.home = value;
    } else if (arg.startsWith("--profile=")) {
      const value = arg.slice("--profile=".length);
      if (value === "") failUsage("--profile 需要一个值");
      opts.profile = value;
    } else {
      failUsage(`未知参数：${arg}`);
    }
  }

  if (opts.help) return opts;

  if (opts.command === "status") {
    if (opts.dryRun) failUsage("status 不支持 --dry-run");
    if (opts.force) failUsage("status 不支持 --force");
  } else if (opts.json) {
    failUsage(`${opts.command} 不支持 --json`);
  }
  return opts;
}

export async function main(argv = process.argv.slice(2)) {
  let opts;
  try {
    opts = parse(argv);
  } catch (err) {
    if (err instanceof UsageError) {
      process.stderr.write(`specrune-dsh: ${err.message}\n\n${USAGE}`);
      return 2;
    }
    process.stderr.write(`specrune-dsh: ${err.message}\n`);
    return 1;
  }

  if (opts.help) {
    process.stdout.write(USAGE);
    return 0;
  }

  try {
    switch (opts.command) {
      case "install":
        return install(opts);
      case "uninstall":
        return uninstall(opts);
      case "status":
        return status(opts);
      default:
        // parse 已经挡掉未知子命令；这里留一道结构性兜底。
        process.stderr.write(`specrune-dsh: 内部错误：未知子命令 ${opts.command}\n`);
        return 1;
    }
  } catch (err) {
    process.stderr.write(`specrune-dsh: ${err.message}\n`);
    return 1;
  }
}
