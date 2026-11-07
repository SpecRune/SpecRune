// specrune-pi 安装器。
//
// 为什么安装器在插件包里、而不是在 Go CLI 里：CLI 只负责「平台无关的后端 +
// 项目核心」，宿主装配是插件的版本轴。CLI 一旦保留安装知识，就要为每个宿主
// 维护一套模板与擦除分支，版本也被绑死在 CLI 的发布节奏上。
//
// 默认装全局：Pi 同时加载全局与项目级扩展，同一个扩展两处都在会重复挂 hook、
// 每轮注入两次。项目级安装只作为例外与回退路径保留。
import { createHash } from "node:crypto";
import { spawnSync } from "node:child_process";
import {
  closeSync,
  existsSync,
  fsyncSync,
  mkdirSync,
  openSync,
  readFileSync,
  readdirSync,
  renameSync,
  rmdirSync,
  statSync,
  unlinkSync,
  writeSync,
} from "node:fs";
import { homedir } from "node:os";
import { basename, dirname, join, resolve, sep } from "node:path";
import { createRequire } from "node:module";
import { fileURLToPath } from "node:url";

const HERE = dirname(fileURLToPath(import.meta.url));
const PKG_ROOT = resolve(HERE, "..");
const PKG = JSON.parse(readFileSync(join(PKG_ROOT, "package.json"), "utf8"));

// protocol 是后端钩子帧协议的版本，不是产品版本。插件只检查它，产品命令可以
// 自由演进而不打断已装插件（.specrune/spec/backend/agent-plugin-contract.md）。
const PROTOCOL = 1;

// 平台映射表是 npm/cli/lib/launcher.js 的 TARGETS 的镜像，那边是唯一出处。
// 安装器运行时不携带 npm/cli 模板，只能抄一份包名与二进制名；漂移由 stage 测试
// 的平台包名断言兜住。
const NPM_PLATFORM_PACKAGES = {
  "linux-x64": "specrune-linux-x64",
  "linux-arm64": "specrune-linux-arm64",
  "darwin-x64": "specrune-darwin-x64",
  "darwin-arm64": "specrune-darwin-arm64",
  "win32-x64": "specrune-windows-x64",
  "win32-arm64": "specrune-windows-arm64",
};

// extension.ts 里的带引号占位符。带引号替换才能整体换成 JSON 字面量，同时借
// JSON.stringify 处理 Windows 路径的反斜杠转义。
const BUNDLED_PLACEHOLDER = '"__SPECRUNE_BUNDLED_BIN__"';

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

// locateBundledBinary 解析本机平台的 specrune 二进制：
//   ① SPECRUNE_BIN —— 开发/测试覆盖；
//   ② 以 specrune 依赖为锚解析平台包（npm 在版本冲突时会把平台包塞进
//      node_modules/specrune/node_modules/，只从本包目录出发会漏掉）；
//   ③ 直接从自身依赖树解析（平台包被提升到与本包同级）；
//   ④ 沿 node_modules 向上 fs 查找（pnpm / 非标准安装布局）。
// 找不到返回空串：安装器仍会落盘扩展，但注入空路径，运行时回退 PATH。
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
  specrune-pi install   [--scope global|project] [--dir <路径>] [--dry-run] [--force]
  specrune-pi uninstall [--scope global|project] [--dir <路径>] [--dry-run] [--force]
  specrune-pi status    [--scope global|project] [--dir <路径>] [--json]

选项:
  --scope global|project  安装范围，默认 global
                          global 写 ~/.pi/agent/（--dir 可覆盖宿主根，便于测试）
                          project 写 <项目根>/.pi/
  --dir <路径>            global 下是宿主根；project 下是项目根（默认当前目录）
  --dry-run               只打印计划，不写盘、不改状态文件
  --force                 install 覆盖已修改的目标文件，并在检测到另一 scope 的安装时继续；
                          uninstall 连改过的文件一起删
  --json                  status 以机器可读 JSON 输出
  -h, --help              显示本帮助

安装同时调用自带 CLI 的 'specrune skills install --adapter pi --scope <scope>'；
project 模式要求目标目录已有 .specrune/（先运行 specrune init）。技能安装失败只告警，
插件安装仍然成功。

settings.json 合并只动本工具的两条挂载：
  extensions: "${EXTENSION_MOUNT}"
  prompts:    "${PROMPTS_MOUNT}"
用户其它键原样保留；非法 JSON 不改并告警。

退出码: 0 成功，1 运行失败，2 用法错误。
`;

class UsageError extends Error {}

function failUsage(msg) {
  throw new UsageError(msg);
}

// contentHash 与 Go 侧 ComputeHash 同口径：先把 CRLF 归一成 LF 再哈希。
// 安装器用这个哈希判断「这份文件是不是旧模板」，
// 两边不归一化的话，Windows 上同一份逻辑内容会被判成「用户改过」。
export function contentHash(text) {
  return createHash("sha256").update(text.replace(/\r\n/g, "\n"), "utf8").digest("hex");
}

function readIfExists(path) {
  try {
    return readFileSync(path, "utf8");
  } catch (err) {
    if (err && err.code === "ENOENT") return null;
    throw err;
  }
}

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
// 扩展内容按解析到的本机二进制注入后再返回：状态哈希也随即按注入后的内容计算，
// 否则升级时会把「注入路径变了」误判成用户改动。
export function templateFiles(bundledBinary = locateBundledBinary()) {
  const extensionSource = readFileSync(join(PKG_ROOT, "src", "extension.ts"), "utf8");
  return [
    { rel: EXTENSION_REL, content: injectBundledBinary(extensionSource, bundledBinary) },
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

function loadState(path) {
  const raw = readIfExists(path);
  if (raw === null) return { state: null, error: null };
  try {
    const state = JSON.parse(raw);
    if (!state || typeof state !== "object" || !Array.isArray(state.files)) {
      return { state: null, error: `${path} 不是有效的安装状态（缺 files 数组）` };
    }
    return { state, error: null };
  } catch (err) {
    return { state: null, error: `${path} 不是合法 JSON: ${err.message}` };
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

// atomicWriteFile 先写同目录临时文件、fsync，再 rename 覆盖目标。
// 同目录保证 rename 不跨卷；rename 的替换语义在 POSIX 与 Windows 上都成立，
// 崩溃最多留下一个临时文件，不会留下半截正文。
function atomicWriteFile(path, content) {
  mkdirSync(dirname(path), { recursive: true });
  const tmp = join(
    dirname(path),
    `.${basename(path)}.${process.pid}.${Math.random().toString(16).slice(2)}.tmp`,
  );
  let fd;
  try {
    fd = openSync(tmp, "w", 0o644);
    writeSync(fd, content, null, "utf8");
    fsyncSync(fd);
    closeSync(fd);
    fd = undefined;
    renameSync(tmp, path);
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

// pruneEmptyDirs 从最深的目录往上删空目录，只到 root 为止（含 root）。
// 非空目录 os.rmdir 会失败，忽略即可——那说明那里还有用户自己的东西。
function pruneEmptyDirs(root, rels) {
  const rootAbs = resolve(root);
  const dirs = new Set();
  for (const rel of rels) {
    let dir = dirname(resolveWithin(rootAbs, rel));
    while (dir === rootAbs || dir.startsWith(rootAbs + sep)) {
      dirs.add(dir);
      if (dir === rootAbs) break;
      dir = dirname(dir);
    }
  }
  for (const dir of [...dirs].sort((a, b) => b.length - a.length)) {
    try {
      rmdirSync(dir);
    } catch {
      /* 非空或已不存在 */
    }
  }
}

function findProjectRoot(start) {
  const origin = resolve(start);
  let dir = origin;
  for (;;) {
    if (existsSync(join(dir, ".specrune"))) return dir;
    const parent = dirname(dir);
    if (parent === dir) return origin;
    dir = parent;
  }
}

function defaultGlobalRoot() {
  return join(homedir(), ".pi", "agent");
}

function resolveTargets(opts) {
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

// pruneStateDirs 只清理项目级状态文件的空父目录，不碰 `.specrune/` 本身：
// 那里还有任务、规范与运行态。非空目录 rmdir 失败即停。
function pruneStateDirs(targets) {
  if (targets.scope !== "project") return;
  const stateDir = join(targets.projectRoot, ".specrune", ".state");
  try {
    rmdirSync(join(stateDir, "plugins"));
  } catch {
    /* 非空或已不存在 */
  }
  try {
    rmdirSync(stateDir);
  } catch {
    /* 非空或已不存在 */
  }
}

function printWarnings(warnings) {
  for (const w of warnings) process.stderr.write(`! ${w}\n`);
}

const SKILLS_ADAPTER = "pi";

function quoteCmdArg(arg) {
  return `"${String(arg).replace(/"/g, '""')}"`;
}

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

function skillsArgs(sub, targets, opts) {
  const args = ["skills", sub, "--adapter", SKILLS_ADAPTER, "--scope", targets.scope];
  if (targets.scope === "project") args.push("--dir", targets.projectRoot);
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
    scope: typeof parsed.scope === "string" ? parsed.scope : targets.scope,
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
  const raw = readIfExists(settingsPath({ root }));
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

function requireProject(targets) {
  if (targets.scope !== "project") return null;
  const dir = join(targets.projectRoot, ".specrune");
  try {
    if (statSync(dir).isDirectory()) return null;
  } catch {
    /* 缺目录 */
  }
  return `项目未初始化：${dir} 不存在。请先运行 \`specrune init\`，本次未写入任何文件。`;
}

function install(opts) {
  const targets = resolveTargets(opts);
  const initError = requireProject(targets);
  if (initError) {
    process.stderr.write(`specrune-pi: ${initError}\n`);
    return 1;
  }
  const other = detectOtherScope(targets);
  if (other.installed && !opts.force) {
    process.stderr.write(
      `specrune-pi: 检测到 ${other.scope} scope 已有 Pi 安装` +
        `（${other.found.length} 个文件，位于 ${other.root}）；继续安装会重复加载 hook。` +
        `请先卸载: specrune-pi uninstall --scope ${other.scope}；` +
        `确认要并存时加 --force。\n`,
    );
    return 1;
  }
  const bundledBinary = locateBundledBinary();
  const templates = templateFiles(bundledBinary);
  const { state, error } = loadState(targets.statePath);
  const warnings = [];
  if (error) warnings.push(`${error}；按无状态处理，已修改的文件不会被覆盖。`);
  if (!bundledBinary) {
    warnings.push(
      "未找到本机平台的 specrune 二进制（缺少 specrune 依赖）。扩展已写入，但运行时会回退 PATH 上的 specrune；" +
        "请用 `npm i -g specrune-pi` 安装（npx 的临时目录会被清理），或设置 SPECRUNE_BIN 指向二进制。",
    );
  }
  if (other.installed && opts.force) {
    warnings.push(
      `已按 --force 忽略 ${other.scope} scope 的既有安装（${other.root}）；两处并存会重复加载，请尽快清理。`,
    );
  }

  const owned = new Map((state?.files ?? []).map((f) => [f.path, f.sha256]));
  const nextFiles = [];
  const created = [];
  const updated = [];
  const unchanged = [];
  const skipped = [];
  const templateRels = new Set(templates.map((f) => f.rel));

  for (const file of templates) {
    const abs = resolveWithin(targets.root, file.rel);
    const existing = readIfExists(abs);
    const wanted = contentHash(file.content);

    if (existing === null) {
      if (!opts.dryRun) atomicWriteFile(abs, file.content);
      created.push(file.rel);
      nextFiles.push({ path: file.rel, sha256: wanted });
      continue;
    }

    const current = contentHash(existing);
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

  // 状态里登记过、但当前模板已不再产出的文件：只删「我们写的且没被改过」的。
  const stale = [];
  for (const entry of state?.files ?? []) {
    if (templateRels.has(entry.path)) continue;
    const abs = resolveWithin(targets.root, entry.path);
    const existing = readIfExists(abs);
    if (existing === null) continue;
    if (contentHash(existing) === entry.sha256 || opts.force) {
      if (!opts.dryRun) unlinkSync(abs);
      stale.push(entry.path);
      continue;
    }
    warnings.push(`${entry.path}: 旧版本文件已被修改，保留原文件（--force 才删除）。`);
  }

  // settings.json 是混合所有权文件：只增删两条挂载，绝不整体替换。
  const settingsAbs = settingsPath(targets);
  const settingsRaw = readIfExists(settingsAbs);
  let settingsAction = "unchanged";
  let settingsContent = null;
  if (settingsRaw === null || settingsRaw.trim() === "") {
    settingsAction = "created";
    settingsContent = defaultSettings();
  } else {
    const merged = mergeSettings(settingsRaw);
    if (merged.error) {
      warnings.push(
        `${SETTINGS_REL}: ${merged.error}，已保留原文件未改动；请手工把 ` +
          `"${EXTENSION_MOUNT}" 与 "${PROMPTS_MOUNT}" 挂进对应数组。`,
      );
      settingsAction = "skipped";
    } else if (merged.changed) {
      settingsAction = "updated";
      settingsContent = merged.content;
    }
  }
  if (settingsContent !== null && !opts.dryRun) {
    atomicWriteFile(settingsAbs, settingsContent);
  }

  const skill = runSkills("install", targets, bundledBinary, opts);
  warnings.push(...skill.warnings);
  const previousSkills = normalizeSkillsState(state?.skills);
  const skills =
    skill.record ?? (previousSkills.scope === "unknown" ? undefined : previousSkills);
  const nextState = {
    protocol: PROTOCOL,
    version: PKG.version,
    cli: bundledBinary ? "global" : "path",
    files: nextFiles,
  };
  if (skills) nextState.skills = skills;

  if (opts.dryRun) {
    process.stdout.write(
      `[dry-run] specrune 二进制: ${bundledBinary || "（未找到，运行时回退 PATH）"}\n`,
    );
    if (skills) {
      process.stdout.write(`[dry-run] 技能: ${skills.scope} ${skills.sharedRoot}\n`);
    }
    for (const rel of created) process.stdout.write(`[dry-run] 写入 ${join(targets.root, ...rel.split("/"))}\n`);
    for (const rel of updated) process.stdout.write(`[dry-run] 更新 ${join(targets.root, ...rel.split("/"))}\n`);
    for (const rel of unchanged) process.stdout.write(`[dry-run] 未变 ${join(targets.root, ...rel.split("/"))}\n`);
    for (const rel of skipped) process.stdout.write(`[dry-run] 保留 ${join(targets.root, ...rel.split("/"))}\n`);
    for (const rel of stale) process.stdout.write(`[dry-run] 删除 ${join(targets.root, ...rel.split("/"))}\n`);
    if (settingsAction === "created" || settingsAction === "updated") {
      process.stdout.write(`[dry-run] ${settingsAction === "created" ? "写入" : "更新"} ${settingsAbs}\n`);
    }
    process.stdout.write(`[dry-run] 写状态 ${targets.statePath}\n`);
  } else {
    atomicWriteFile(targets.statePath, `${JSON.stringify(nextState, null, 2)}\n`);
    if (stale.length > 0) pruneEmptyDirs(targets.root, stale);
  }

  const prefix = opts.dryRun ? "[dry-run] " : "";
  process.stdout.write(
    `${prefix}specrune-pi ${PKG.version}（scope=${targets.scope}）\n` +
      `  宿主根: ${targets.root}\n` +
      `  状态文件: ${targets.statePath}\n` +
      `  二进制: ${bundledBinary || "（未找到，运行时回退 PATH）"}\n` +
      `  技能: ${skills ? `${skills.scope} ${skills.sharedRoot}` : "未安装（CLI 不可用或失败）"}\n` +
      `  新增 ${created.length} / 更新 ${updated.length} / 未变 ${unchanged.length} / 保留 ${skipped.length}` +
      (stale.length > 0 ? ` / 清理 ${stale.length}` : "") +
      `\n  settings: ${settingsAction}\n`,
  );
  printWarnings(warnings);
  return 0;
}

function uninstall(opts) {
  const targets = resolveTargets(opts);
  const templates = new Map(templateFiles().map((f) => [f.rel, contentHash(f.content)]));
  const { state, error } = loadState(targets.statePath);
  // 状态文件损坏时 loadState 返回 state=null，但文件本身仍是本安装器写的。
  // 只按 state 判断会让一份坏状态在 uninstall 之后永远留在磁盘上。
  const stateFileExists = existsSync(targets.statePath);
  const warnings = [];
  if (error) warnings.push(`${error}；按无状态处理，只删与当前模板一致的文件。`);

  // 先摘技能再删插件文件：共享技能只在该 adapter 是最后一个使用者时被 CLI 删除。
  const skill = runSkills("remove", targets, locateBundledBinary(), opts);
  warnings.push(...skill.warnings);

  const known = state?.files ?? [...templates.keys()].map((path) => ({ path, sha256: null }));
  // `./prompts` 是 Pi 的约定俗成名，用户可能自己挂过同一个值。只有在状态里
  // 登记过本工具的 prompts 文件、或磁盘上确实还留着它们时，这条挂载才算
  // 我们的足迹；否则擦除会摘掉用户的目录挂载。
  const promptEvidence =
    (state?.files ?? []).some((entry) => entry.path.startsWith("prompts/specrune-")) ||
    known.some(
      (entry) =>
        entry.path.startsWith("prompts/specrune-") &&
        readIfExists(resolveWithin(targets.root, entry.path)) !== null,
    );
  const removed = [];
  const kept = [];

  for (const entry of known) {
    const abs = resolveWithin(targets.root, entry.path);
    const existing = readIfExists(abs);
    if (existing === null) continue;
    const current = contentHash(existing);
    const safe =
      opts.force ||
      current === entry.sha256 ||
      (entry.sha256 === null && current === templates.get(entry.path));
    if (safe) {
      if (!opts.dryRun) unlinkSync(abs);
      removed.push(entry.path);
      continue;
    }
    kept.push(entry.path);
    warnings.push(`${entry.path}: 内容已被修改，未删除（确认不再需要后手动删除，或用 --force）。`);
  }

  // settings.json 走键级擦除：用户其它键必须原样留下。擦完为空才删文件。
  const settingsAbs = settingsPath(targets);
  const settingsRaw = readIfExists(settingsAbs);
  let settingsAction = "absent";
  if (settingsRaw !== null) {
    const scrubbed = scrubSettings(settingsRaw, { removePrompts: promptEvidence });
    if (scrubbed.error) {
      settingsAction = "skipped";
      warnings.push(`${SETTINGS_REL}: ${scrubbed.error}，未改动；请手工移除本工具的挂载。`);
    } else if (!scrubbed.changed) {
      settingsAction = "unchanged";
    } else if (scrubbed.fullyEmpty) {
      settingsAction = "removed";
      if (!opts.dryRun) unlinkSync(settingsAbs);
    } else {
      settingsAction = "updated";
      if (!opts.dryRun) atomicWriteFile(settingsAbs, scrubbed.content);
    }
  }

  if (stateFileExists && !opts.dryRun) {
    try {
      unlinkSync(targets.statePath);
    } catch (err) {
      if (!err || err.code !== "ENOENT") throw err;
    }
  }

  if (!opts.dryRun) {
    const pruned = [...removed];
    if (settingsAction === "removed") pruned.push(SETTINGS_REL);
    pruneEmptyDirs(targets.root, pruned);
    pruneStateDirs(targets);
  }

  const prefix = opts.dryRun ? "[dry-run] " : "";
  process.stdout.write(
    `${prefix}specrune-pi 卸载（scope=${targets.scope}）\n` +
      `  宿主根: ${targets.root}\n` +
      `  技能: ${skill.record ? `${skill.record.scope} ${skill.record.sharedRoot}` : "未变更（CLI 不可用或失败）"}\n` +
      `  删除 ${removed.length} / 保留 ${kept.length}\n` +
      `  settings: ${settingsAction}\n`,
  );
  for (const rel of removed) process.stdout.write(`  - ${rel}\n`);
  printWarnings(warnings);
  return 0;
}

function status(opts) {
  const targets = resolveTargets(opts);
  const { state, error } = loadState(targets.statePath);
  const warnings = [];
  if (error) warnings.push(error);

  const files = (state?.files ?? []).map((entry) => {
    const abs = resolveWithin(targets.root, entry.path);
    const existing = readIfExists(abs);
    let stateName = "missing";
    if (existing !== null) {
      stateName = contentHash(existing) === entry.sha256 ? "ok" : "modified";
    }
    return { path: entry.path, sha256: entry.sha256, state: stateName };
  });

  const settingsAbs = settingsPath(targets);
  const settingsRaw = readIfExists(settingsAbs);
  const settings = {
    path: settingsAbs,
    present: settingsRaw !== null,
    extensionMount: settingsRaw !== null && settingsHasOurMount(settingsRaw),
  };

  const installed =
    (state !== null && files.some((f) => f.state !== "missing")) ||
    settings.extensionMount;
  const skills = querySkillsStatus(targets, locateBundledBinary(), state);
  const other = detectOtherScope(targets);
  const payload = {
    scope: targets.scope,
    root: targets.root,
    statePath: targets.statePath,
    installed,
    protocol: state?.protocol ?? null,
    version: state?.version ?? null,
    cli: state?.cli ?? "unknown",
    files,
    settings,
    skills,
    otherScope: other,
  };

  if (opts.json) {
    process.stdout.write(`${JSON.stringify(payload, null, 2)}\n`);
    printWarnings(warnings);
    return 0;
  }

  process.stdout.write(`scope: ${targets.scope}\n宿主根: ${targets.root}\n状态文件: ${targets.statePath}\n`);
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
  process.stdout.write(
    `其它 scope: ${other.scope} ${other.root} — ${
      other.installed ? `已安装（${other.found.length} 个文件）` : "未安装"
    }\n`,
  );
  if (!installed) {
    process.stdout.write(`状态: 未安装${state === null && error === null ? "（无状态文件）" : ""}\n`);
    printWarnings(warnings);
    return 0;
  }
  process.stdout.write(`状态: 已安装（specrune-pi ${state?.version ?? "-"}，protocol ${state?.protocol ?? "-"}）\n`);
  for (const file of files) {
    const label = { ok: "正常", modified: "已修改", missing: "缺失" }[file.state];
    process.stdout.write(`  ${file.path}: ${label}\n`);
  }
  process.stdout.write(`  ${SETTINGS_REL}: ${settings.extensionMount ? "已挂载" : "未挂载"}\n`);
  printWarnings(warnings);
  return 0;
}

function parse(argv) {
  const opts = {
    command: "",
    scope: "global",
    dir: "",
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
    } else if (arg === "--scope" || arg === "--dir") {
      const value = rest[i + 1];
      if (value === undefined || value.startsWith("-")) {
        failUsage(`${arg} 需要一个值`);
      }
      i += 1;
      if (arg === "--scope") {
        if (value !== "global" && value !== "project") {
          failUsage(`--scope 取值无效：${value}（可选 global / project）`);
        }
        opts.scope = value;
      } else {
        opts.dir = value;
      }
    } else if (arg.startsWith("--scope=")) {
      const value = arg.slice("--scope=".length);
      if (value !== "global" && value !== "project") {
        failUsage(`--scope 取值无效：${value}（可选 global / project）`);
      }
      opts.scope = value;
    } else if (arg.startsWith("--dir=")) {
      const value = arg.slice("--dir=".length);
      if (value === "") failUsage("--dir 需要一个值");
      opts.dir = value;
    } else {
      failUsage(`未知参数：${arg}`);
    }
  }

  if (opts.help) {
    return opts;
  }

  if (opts.command === "status") {
    if (opts.dryRun) failUsage("status 不支持 --dry-run");
    if (opts.force) failUsage("status 不支持 --force");
  } else if (opts.command === "install" && opts.json) {
    failUsage("install 不支持 --json");
  } else if (opts.command === "uninstall" && opts.json) {
    failUsage("uninstall 不支持 --json");
  }
  return opts;
}

export async function main(argv = process.argv.slice(2)) {
  let opts;
  try {
    opts = parse(argv);
  } catch (err) {
    if (err instanceof UsageError) {
      process.stderr.write(`specrune-pi: ${err.message}\n\n${USAGE}`);
      return 2;
    }
    process.stderr.write(`specrune-pi: ${err.message}\n`);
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
        process.stderr.write(`specrune-pi: 内部错误：未知子命令 ${opts.command}\n`);
        return 1;
    }
  } catch (err) {
    process.stderr.write(`specrune-pi: ${err.message}\n`);
    return 1;
  }
}
