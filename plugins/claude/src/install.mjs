// specrune-claude 安装器。
//
// 为什么安装器在插件包里、而不是在 Go CLI 里：CLI 只负责「平台无关的后端 +
// 项目核心」，宿主装配是插件的版本轴。CLI 一旦保留安装知识，就要为每个宿主
// 维护一套模板与擦除分支，版本也被绑死在 CLI 的发布节奏上。
//
// 默认装全局：Claude Code 同时发现 `~/.claude/` 与 `<项目>/.claude/`，同一个
// 适配两处都在会重复挂 hook、每轮注入两次。项目级安装只作为例外与回退路径
// 保留（例如全局目录不可写，或想随仓库锁版本）。
import { createHash } from "node:crypto";
import {
  chmodSync,
  closeSync,
  existsSync,
  fsyncSync,
  mkdirSync,
  openSync,
  readFileSync,
  readdirSync,
  renameSync,
  rmdirSync,
  rmSync,
  unlinkSync,
  writeSync,
} from "node:fs";
import { homedir } from "node:os";
import { createRequire } from "node:module";
import { basename, dirname, isAbsolute, join, resolve, sep } from "node:path";
import { fileURLToPath } from "node:url";

const HERE = dirname(fileURLToPath(import.meta.url));
const PKG_ROOT = resolve(HERE, "..");
const PKG = JSON.parse(readFileSync(join(PKG_ROOT, "package.json"), "utf8"));

// protocol 是后端钩子帧协议的版本，不是产品版本。插件只检查它，产品命令可以
// 自由演进而不打断已装插件（.specrune/spec/backend/agent-plugin-contract.md）。
export const PROTOCOL = 1;

export const AGENTS_REL = "agents";
export const COMMANDS_REL = "commands";
export const SKILLS_REL = "skills";
export const SETTINGS_REL = "settings.json";

// 与 CLI 的 hook-claude 命令逐字一致：它是合并幂等判据，也是卸载
// 摘除判据——settings 里认领 specrune 条目的唯一标识。
export const HOOK_COMMAND = "specrune hook-claude";
export const HOOK_SUBCOMMAND = "hook-claude";
export const ENV_KEY = "CLAUDE_BASH_MAINTAIN_PROJECT_WORKING_DIR";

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

// SessionStart 必须存在的 matcher 分组。不含 resume：resume 时对话上下文
// 已经带着上一场的注入块，再注一遍只会重复；clear / compact 之后上下文被
// 清空，需要重新注入（与 Go 的 claudeSessionMatchers 同源）。
export const SESSION_MATCHERS = ["startup", "clear", "compact"];

const GLOBAL_STATE_FILE = "specrune-install.json";
const PROJECT_STATE_REL = ".specrune/.state/plugins/claude.json";

const USAGE = `specrune-claude — 把 SpecRune 的 Claude Code 适配装进宿主目录

用法:
  specrune-claude install   [--scope global|project] [--dir <路径>] [--dry-run] [--force]
  specrune-claude uninstall [--scope global|project] [--dir <路径>] [--dry-run] [--force]
  specrune-claude status    [--scope global|project] [--dir <路径>] [--json]

选项:
  --scope global|project  安装范围，默认 global
                          global 写 ~/.claude/（--dir 可覆盖宿主根，便于测试）
                          project 写 <项目根>/.claude/
  --dir <路径>            global 下是宿主根；project 下是项目根（默认当前目录）
  --dry-run               只打印计划，不写盘、不改状态文件
  --force                 install 覆盖已修改的目标文件；uninstall 连改过的文件一起删
  --json                  status 以机器可读 JSON 输出
  -h, --help              显示本帮助

settings.json 合并只动本工具的事件 hook 与 env 键：
  hooks.SessionStart      startup / clear / compact 各一条 "<宿主根>/specrune/bin/specrune" hook-claude
  hooks.UserPromptSubmit  一条同上的 hook 命令
  env.CLAUDE_BASH_MAINTAIN_PROJECT_WORKING_DIR = "1"（用户已设则不覆盖）
插件包自带的 specrune 二进制会复制到 <宿主根>/specrune/bin/，hook 命令改写为
该绝对路径（带引号）；找不到二进制时保留裸命令并回退 PATH。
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

// rawHash 用于二进制：可执行文件没有「CRLF 归一」的语义，按原始字节记哈希，
// 复制前后逐字节相等才算未变。文本文件仍走 contentHash。
export function rawHash(bytes) {
  return createHash("sha256").update(bytes).digest("hex");
}

function hashContent(content) {
  return Buffer.isBuffer(content) ? rawHash(content) : contentHash(content);
}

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

// locateBundledBinary 解析本机平台的 specrune 二进制（与 OpenCode/Pi/DSH 同款逻辑）：
//   ① SPECRUNE_BIN —— 开发/测试覆盖；
//   ② 以 specrune 依赖为锚解析平台包（npm 在版本冲突时会把平台包塞进
//      node_modules/specrune/node_modules/，只从本包目录出发会漏掉）；
//   ③ 直接从自身依赖树解析（平台包被提升到与本包同级）；
//   ④ 沿 node_modules 向上 fs 查找（pnpm / 非标准安装布局）。
// 找不到返回空串：安装器仍会落盘插件，只是不产出二进制，hook 回退 PATH。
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

function readIfExists(path) {
  try {
    return readFileSync(path, "utf8");
  } catch (err) {
    if (err && err.code === "ENOENT") return null;
    throw err;
  }
}

// 二进制要按字节读，不能走 utf8——否则落盘的是替换字符而不是原可执行文件。
function readTemplateExisting(path, binary) {
  try {
    return binary ? readFileSync(path) : readFileSync(path, "utf8");
  } catch (err) {
    if (err && err.code === "ENOENT") return null;
    throw err;
  }
}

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

// listSkills 整树拷贝 skills/<name>/<rel>。Claude Code 只扫
// `.claude/skills/`，不像 OpenCode 那样兼容共享根 `.agents/skills/`；
// 正文仍是 assets 单源，这里只是落位。排序覆盖到每个文件，保证计划稳定。
function listSkills() {
  const root = join(PKG_ROOT, SKILLS_REL);
  const out = [];
  for (const name of readdirSync(root).sort()) {
    const skillDir = join(root, name);
    const walk = (dir, prefix) => {
      const entries = readdirSync(dir, { withFileTypes: true }).sort((a, b) =>
        a.name < b.name ? -1 : a.name > b.name ? 1 : 0,
      );
      for (const entry of entries) {
        const abs = join(dir, entry.name);
        const rel = prefix === "" ? entry.name : `${prefix}/${entry.name}`;
        if (entry.isDirectory()) {
          walk(abs, rel);
        } else {
          out.push({ rel: `${SKILLS_REL}/${name}/${rel}`, content: readFileSync(abs, "utf8") });
        }
      }
    };
    walk(skillDir, "");
  }
  return out;
}

// templateFiles 是本次安装要落盘的全部自有文件。settings.json 不在其中：
// 它是混合所有权文件，走键级合并与擦除，不能按「整文件哈希」删除。
//
// bin/specrune[.exe] 是插件自带的 CLI：解析不到（缺 specrune 依赖、SPECRUNE_BIN
// 指向的文件不存在）就不产出这一项，其余文件照常；hook 命令同时回退裸命令。
export function templateFiles(bundledBinary = locateBundledBinary()) {
  const bundled = bundledBinaryEntry(bundledBinary);
  return [
    ...(bundled ? [bundled] : []),
    ...listMarkdown(AGENTS_REL, "agents"),
    ...listMarkdown(COMMANDS_REL, "commands"),
    ...listSkills(),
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
  const abs = join(resolve(root), ...bundledRel().split("/"));
  return `${JSON.stringify(abs)} ${HOOK_SUBCOMMAND}`;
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

// isOurHookCommand 认两类命令：
//   - 裸 `specrune hook-claude`（旧安装，或没有依赖时的 PATH 回退）；
//   - `<root>/specrune/bin/` 下的绝对路径 + hook-claude（当前安装，或同根下
//     的上一版安装）。
// 只认 `<root>/specrune/bin/` 是为了不误伤用户自己指向别处 specrune 的 hook。
export function isOurHookCommand(command, root = "") {
  if (typeof command !== "string") return false;
  if (command.trim() === HOOK_COMMAND) return true;
  if (!root) return false;
  const executable = commandExecutable(command);
  if (!executable || !isAbsolute(executable)) return false;
  const expectedDir = normalizePathForCompare(join(resolve(root), "specrune", "bin"));
  return normalizePathForCompare(dirname(executable)) === expectedDir;
}

function isOurHookEntry(entry, root) {
  return (
    entry &&
    typeof entry === "object" &&
    !Array.isArray(entry) &&
    isOurHookCommand(entry.command, root)
  );
}

function hasHookCommand(group, root = "") {
  if (!group || typeof group !== "object" || Array.isArray(group)) return false;
  const inner = group.hooks;
  if (!Array.isArray(inner)) return false;
  return inner.some((entry) => isOurHookEntry(entry, root));
}

function hookEntry(timeout, command = HOOK_COMMAND) {
  return { type: "command", command, timeout };
}

// upsertHookEntry 把分组内的本工具条目收敛成一条当前命令：
// 命中旧命令（裸命令或旧路径）时原地替换，保留 timeout 等其它字段；重复命中
// 的后续条目删除。这样升级只改命令字符串，不会越追加越多。
function upsertHookEntry(inner, timeout, command, root) {
  const kept = [];
  let found = false;
  let changed = false;
  for (const entry of inner) {
    if (isOurHookEntry(entry, root)) {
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
function mergeHookEntry(hooks, event, matcher, timeout, command, root) {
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
      if (!group.hooks.some((entry) => isOurHookEntry(entry, root))) continue;
      const result = upsertHookEntry(group.hooks, timeout, command, root);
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
    const result = upsertHookEntry(inner, timeout, command, root);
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
export function mergeSettings(raw, root = "", command = "") {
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
    const result = mergeHookEntry(hooks, "SessionStart", matcher, 30, wanted, root);
    if (result.error) return result;
    changed = changed || result.changed;
  }
  const promptResult = mergeHookEntry(hooks, "UserPromptSubmit", "", 15, wanted, root);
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
export function scrubSettings(raw, root = "") {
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
            const keptInner = group.hooks.filter((entry) => !isOurHookEntry(entry, root));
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
export function settingsHasOurHook(raw, root = "") {
  const parsed = parseSettingsDoc(raw);
  if (parsed.error) return false;
  const hooks = parsed.doc.hooks;
  if (!hooks || typeof hooks !== "object" || Array.isArray(hooks)) return false;
  for (const value of Object.values(hooks)) {
    if (Array.isArray(value) && value.some((group) => hasHookCommand(group, root))) return true;
  }
  return false;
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
  return join(homedir(), ".claude");
}

function resolveTargets(opts) {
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

// findInstalledAt 收集某个宿主根下本工具的痕迹：自有文件按包内模板路径
// 逐个探测，settings 只看 hook 命令——目录本身是宿主与其它工具都会建的，
// 不能当证据。
function findInstalledAt(root) {
  const found = [];
  for (const file of templateFiles()) {
    if (existsSync(resolveWithin(root, file.rel))) found.push(file.rel);
  }
  const raw = readIfExists(join(root, SETTINGS_REL));
  if (raw !== null && settingsHasOurHook(raw, root)) found.push(SETTINGS_REL);
  return found;
}

// warnDuplicateLoad 是「重复加载」的安装器侧兜底。
//
// 项目级旧文件只能由用户手工清理：安装器不知道用户当前在哪个项目里，
// 也不该跨仓库删文件。project 范围的反向检查同理——全局那一份照样会加载。
function warnDuplicateLoad(opts, warnings) {
  if (opts.scope === "global") {
    const projectRoot = findProjectRoot(process.cwd());
    const found = findInstalledAt(join(projectRoot, ".claude"));
    if (found.length > 0) {
      warnings.push(
        `检测到项目级旧 Claude Code 适配（${found.length} 个，位于 ${projectRoot}/.claude）：` +
          `它会与全局安装重复挂 hook、每轮注入两次。请在该项目手工删除这些文件（保留内容已改过的）` +
          `。`,
      );
    }
    return;
  }
  const found = findInstalledAt(defaultGlobalRoot());
  if (found.length > 0) {
    warnings.push(
      `全局 Claude Code 安装已存在于 ${defaultGlobalRoot()}，项目级安装会与它重复加载。` +
        `通常应改用 \`specrune-claude install --scope global\`，并删除本项目的 .claude/；` +
        `旧文件请手工删除。`,
    );
  }
}

function install(opts) {
  const targets = resolveTargets(opts);
  const bundledBinary = locateBundledBinary();
  const templates = templateFiles(bundledBinary);
  const hasBinary = templates.some((file) => isBinaryRel(file.rel));
  // 没有二进制可落盘时保留裸命令：绝对路径指向不存在的文件比 PATH 回退更糟。
  const hookCommand = hasBinary ? hookCommandFor(targets.root) : HOOK_COMMAND;
  const { state, error } = loadState(targets.statePath);
  const warnings = [];
  if (error) warnings.push(`${error}；按无状态处理，已修改的文件不会被覆盖。`);
  if (!hasBinary) warnings.push(missingBinaryWarning(bundledBinary));

  const owned = new Map((state?.files ?? []).map((f) => [f.path, f.sha256]));
  const nextFiles = [];
  const created = [];
  const updated = [];
  const unchanged = [];
  const skipped = [];
  const templateRels = new Set(templates.map((f) => f.rel));

  for (const file of templates) {
    const binary = isBinaryRel(file.rel);
    const abs = resolveWithin(targets.root, file.rel);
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

  // 状态里登记过、但当前模板已不再产出的文件：只删「我们写的且没被改过」的，
  // 改过的留在原地并告警。这一步让升级能清掉被删除的命令，又不会误删用户改动。
  const stale = [];
  for (const entry of state?.files ?? []) {
    if (templateRels.has(entry.path)) continue;
    const abs = resolveWithin(targets.root, entry.path);
    const existing = readTemplateExisting(abs, isBinaryRel(entry.path));
    if (existing === null) continue;
    if (hashContent(existing) === entry.sha256 || opts.force) {
      if (!opts.dryRun) unlinkSync(abs);
      stale.push(entry.path);
      continue;
    }
    warnings.push(`${entry.path}: 旧版本文件已被修改，保留原文件（--force 才删除）。`);
  }

  // settings.json 是混合所有权文件：只增删本工具条目，绝不整体替换。
  const settingsAbs = join(targets.root, SETTINGS_REL);
  const settingsRaw = readIfExists(settingsAbs);
  let settingsAction = "unchanged";
  let settingsContent = null;
  if (settingsRaw === null || settingsRaw.trim() === "") {
    settingsAction = "created";
    settingsContent = defaultSettings(hookCommand);
  } else {
    const merged = mergeSettings(settingsRaw, targets.root, hookCommand);
    if (merged.error) {
      warnings.push(
        `${SETTINGS_REL}: ${merged.error}，已保留原文件未改动；请手工把 ` +
          `"${hookCommand}" 加进 hooks，并补上 ${ENV_KEY}。`,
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

  const nextState = { protocol: PROTOCOL, version: PKG.version, files: nextFiles };

  if (opts.dryRun) {
    process.stdout.write(
      `[dry-run] specrune 二进制: ${bundledBinary || "（未找到，hook 回退 PATH）"}\n`,
    );
    if (hasBinary) {
      process.stdout.write(
        `[dry-run] 二进制目标: ${join(targets.root, ...bundledRel().split("/"))}\n`,
      );
    }
    process.stdout.write(`[dry-run] hook 命令: ${hookCommand}\n`);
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

  warnDuplicateLoad(opts, warnings);

  const prefix = opts.dryRun ? "[dry-run] " : "";
  process.stdout.write(
    `${prefix}specrune-claude ${PKG.version}（scope=${targets.scope}）\n` +
      `  宿主根: ${targets.root}\n` +
      `  状态文件: ${targets.statePath}\n` +
      `  二进制: ${hasBinary ? join(targets.root, ...bundledRel().split("/")) : "（未找到，hook 回退 PATH）"}\n` +
      `  hook 命令: ${hookCommand}\n` +
      `  新增 ${created.length} / 更新 ${updated.length} / 未变 ${unchanged.length} / 保留 ${skipped.length}` +
      (stale.length > 0 ? ` / 清理 ${stale.length}` : "") +
      `\n  settings: ${settingsAction}\n`,
  );
  printWarnings(warnings);
  return 0;
}

function uninstall(opts) {
  const targets = resolveTargets(opts);
  const templates = new Map(templateFiles().map((f) => [f.rel, hashContent(f.content)]));
  const { state, error } = loadState(targets.statePath);
  // 状态文件损坏时 loadState 返回 state=null，但文件本身仍是本安装器写的。
  // 只按 state 判断会让一份坏状态在 uninstall 之后永远留在磁盘上。
  const stateFileExists = existsSync(targets.statePath);
  const warnings = [];
  if (error) warnings.push(`${error}；按无状态处理，只删与当前模板一致的文件。`);

  const known = state?.files ?? [...templates.keys()].map((path) => ({ path, sha256: null }));
  const removed = [];
  const kept = [];

  for (const entry of known) {
    const abs = resolveWithin(targets.root, entry.path);
    const existing = readTemplateExisting(abs, isBinaryRel(entry.path));
    if (existing === null) continue;
    const current = hashContent(existing);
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
  const settingsAbs = join(targets.root, SETTINGS_REL);
  const settingsRaw = readIfExists(settingsAbs);
  let settingsAction = "absent";
  if (settingsRaw !== null) {
    const scrubbed = scrubSettings(settingsRaw, targets.root);
    if (scrubbed.error) {
      settingsAction = "skipped";
      warnings.push(`${SETTINGS_REL}: ${scrubbed.error}，未改动；请手工移除本工具的 hook 条目与 env 键。`);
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

  // `<root>/specrune/` 整个目录归本工具：即便状态文件丢了、二进制被改过，
  // 卸载语义也是清场。只删这一个目录，不碰宿主根下其它内容。
  const binDir = bundledDir(targets);
  const binDirExists = existsSync(binDir);
  if (!opts.dryRun) {
    if (binDirExists) rmSync(binDir, { recursive: true, force: true });
    const pruned = [...removed];
    if (settingsAction === "removed") pruned.push(SETTINGS_REL);
    pruneEmptyDirs(targets.root, pruned);
    pruneStateDirs(targets);
  }

  const prefix = opts.dryRun ? "[dry-run] " : "";
  process.stdout.write(
    `${prefix}specrune-claude 卸载（scope=${targets.scope}）\n` +
      `  宿主根: ${targets.root}\n` +
      `  删除 ${removed.length} / 保留 ${kept.length}\n` +
      `  settings: ${settingsAction}\n`,
  );
  if (opts.dryRun && binDirExists) process.stdout.write(`  [dry-run] 删除 ${binDir}\n`);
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
    const existing = readTemplateExisting(abs, isBinaryRel(entry.path));
    let stateName = "missing";
    if (existing !== null) {
      stateName = hashContent(existing) === entry.sha256 ? "ok" : "modified";
    }
    return { path: entry.path, sha256: entry.sha256, state: stateName };
  });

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
  const settingsRaw = readIfExists(settingsAbs);
  let settingsCommand = null;
  if (settingsRaw !== null) {
    const parsed = parseSettingsDoc(settingsRaw);
    if (!parsed.error) {
      outer: for (const groups of Object.values(parsed.doc.hooks ?? {})) {
        if (!Array.isArray(groups)) continue;
        for (const group of groups) {
          if (!Array.isArray(group?.hooks)) continue;
          for (const entry of group.hooks) {
            if (isOurHookEntry(entry, targets.root)) {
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
    hook: settingsRaw !== null && settingsHasOurHook(settingsRaw, targets.root),
    command: settingsCommand,
  };

  const installed =
    (state !== null && files.some((f) => f.state !== "missing")) || settings.hook;
  const payload = {
    scope: targets.scope,
    root: targets.root,
    statePath: targets.statePath,
    installed,
    protocol: state?.protocol ?? null,
    version: state?.version ?? null,
    files,
    binary,
    settings,
  };

  if (opts.json) {
    process.stdout.write(`${JSON.stringify(payload, null, 2)}\n`);
    printWarnings(warnings);
    return 0;
  }

  process.stdout.write(`scope: ${targets.scope}\n宿主根: ${targets.root}\n状态文件: ${targets.statePath}\n`);
  process.stdout.write(
    `二进制: ${binary.present ? `${binary.path}（${binary.state}）` : "缺失（hook 回退 PATH）"}\n`,
  );
  process.stdout.write(`hook 命令: ${settings.command ?? "未挂载"}\n`);
  if (!installed) {
    process.stdout.write(`状态: 未安装${state === null && error === null ? "（无状态文件）" : ""}\n`);
    printWarnings(warnings);
    return 0;
  }
  process.stdout.write(`状态: 已安装（specrune-claude ${state?.version ?? "-"}，protocol ${state?.protocol ?? "-"}）\n`);
  for (const file of files) {
    const label = { ok: "正常", modified: "已修改", missing: "缺失" }[file.state];
    process.stdout.write(`  ${file.path}: ${label}\n`);
  }
  process.stdout.write(`  ${SETTINGS_REL}: ${settings.hook ? "已挂载" : "未挂载"}\n`);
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
      process.stderr.write(`specrune-claude: ${err.message}\n\n${USAGE}`);
      return 2;
    }
    process.stderr.write(`specrune-claude: ${err.message}\n`);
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
        process.stderr.write(`specrune-claude: 内部错误：未知子命令 ${opts.command}\n`);
        return 1;
    }
  } catch (err) {
    process.stderr.write(`specrune-claude: ${err.message}\n`);
    return 1;
  }
}
