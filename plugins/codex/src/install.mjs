// specrune-codex 安装器。
//
// 为什么安装器在插件包里、而不是在 Go CLI 里：CLI 只负责平台无关的后端与
// 项目核心，宿主装配是插件的版本轴。CLI 一旦保留安装知识，就要为每个宿主
// 维护模板与擦除分支，版本也被绑死在 CLI 的发布节奏上。
//
// Codex 只支持项目级：hooks 与 agents 都从 `<项目>/.codex/` 发现，现有规范
// 明确不写全局 `~/.codex/config.toml`。因此没有 `--scope global`，也不推断
// Codex 的 hooks 信任状态——那只能由用户在 `/hooks` 里审阅。
import { createHash } from "node:crypto";
import { spawnSync } from "node:child_process";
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
  statSync,
  unlinkSync,
  writeSync,
} from "node:fs";
import { createRequire } from "node:module";
import { homedir } from "node:os";
import { basename, dirname, isAbsolute, join, resolve, sep } from "node:path";
import { fileURLToPath } from "node:url";

const HERE = dirname(fileURLToPath(import.meta.url));
const PKG_ROOT = resolve(HERE, "..");
const PKG = JSON.parse(readFileSync(join(PKG_ROOT, "package.json"), "utf8"));

// protocol 是后端钩子帧协议的版本，不是产品版本。插件只检查它，产品命令可以
// 自由演进而不打断已装插件（.specrune/spec/backend/agent-plugin-contract.md）。
export const PROTOCOL = 1;

export const AGENTS_REL = "agents";
export const HOOKS_REL = "hooks.json";

// 与 CLI 的 codex-hook 命令逐字一致：它是合并幂等判据，也是卸载摘除判据——
// hooks.json 里认领本工具条目的唯一标识。
export const HOOK_COMMAND = "specrune codex-hook";
export const HOOK_SUBCOMMAND = "codex-hook";
export const HOOK_DESCRIPTION = "SpecRune session context and task workflow for Codex";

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

export const STATE_REL = ".specrune/.state/plugins/codex.json";

const USAGE = `specrune-codex — 把 SpecRune 的 Codex 适配装进项目

用法:
  specrune-codex install   [--scope project|global] [--dir <项目根>] [--dry-run] [--force]
  specrune-codex uninstall [--scope project|global] [--dir <项目根>] [--dry-run] [--force]
  specrune-codex status    [--scope project|global] [--dir <项目根>] [--json]

选项:
  --scope project|global  只支持项目级：显式传 global 会纠正为 project 并提示
  --dir <路径>            项目根（默认当前目录）
  --dry-run               只打印计划，不写盘、不改状态文件
  --force                 install 覆盖已修改的 agents，并在检测到全局 ~/.codex 痕迹时继续；
                          uninstall 连改过的文件一起删
  --json                  status 以机器可读 JSON 输出
  -h, --help              显示本帮助

安装内容:
  <项目根>/.codex/agents/specrune-*.toml   implement / check / research 子代理
  <项目根>/.codex/hooks.json               只增删本工具的 hook 组

hooks.json 是混合所有权文件：用户自己的分组、事件与顶层键原样保留；只替换
本工具的条目（裸命令，或旧版 .codex/specrune/bin/ 下的绝对路径 + codex-hook）。
project 模式不复制 CLI 二进制（CLI 全局唯一），命令写为解析到的全局 CLI 绝对
路径 + codex-hook；找不到时保留裸 "specrune codex-hook" 并回退 PATH。非法 JSON
或结构不可控时不动并告警。状态写在 <项目根>/.specrune/.state/plugins/codex.json。
技能由 'specrune skills install --adapter codex --scope project --dir <项目根>'
统一落位；project 模式要求目标目录已有 .specrune/（先运行 specrune init）。
技能失败只告警，插件安装仍成功。

安装器不写 ~/.codex/config.toml，也不判断 hooks 是否已被信任；首次运行请在
Codex 的 /hooks 中审阅并信任。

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

// bundledRel 是自带 CLI 在宿主根（`.codex/`）下的相对路径。放进
// `<项目根>/.codex/specrune/bin/`：这个目录只归本工具，卸载时整目录清掉，
// 不会碰到用户自己的文件。
export function bundledRel() {
  return process.platform === "win32" ? "specrune/bin/specrune.exe" : "specrune/bin/specrune";
}

function isBinaryRel(rel) {
  return rel === bundledRel();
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

// locateBundledBinary 解析本机平台的 specrune 二进制（与 OpenCode/Pi/DSH/Claude
// 同款逻辑）：
//   ① SPECRUNE_BIN —— 开发/测试覆盖；
//   ② 以 specrune 依赖为锚解析平台包（npm 在版本冲突时会把平台包塞进
//      node_modules/specrune/node_modules/，只从本包目录出发会漏掉）；
//   ③ 直接从自身依赖树解析（平台包被提升到与本包同级）；
//   ④ 沿 node_modules 向上 fs 查找（pnpm / 非标准安装布局）。
// 找不到返回空串：安装器仍会落盘 agents，但不产出二进制，hook 回退 PATH。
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
    "hook 命令保留裸 `specrune codex-hook`，运行时回退 PATH 上的 specrune。" +
    "请用 `npm i -g specrune-codex` 安装（npx 的临时目录会被清理），或设置 SPECRUNE_BIN 指向二进制。";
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

// templateAgents 读包内 agents/*.toml，返回安装后的 POSIX 相对路径与正文。
// 排序让安装计划与状态文件稳定：每次 install 给出不同顺序会让「这次改了什么」
// 没法用 diff 看。
//
// 文件名用连字符（specrune-implement.toml），与旧 CLI 写的下划线
// （specrune_implement.toml）区分开：旧 CLI 只写下划线文件，
// 不会把插件当前安装误判成旧装配再删掉。Codex 以 TOML 内的 name 字段为身份，
// 文件名只影响磁盘可读性。
export function templateAgents() {
  const abs = join(PKG_ROOT, AGENTS_REL);
  return readdirSync(abs)
    .filter((name) => name.endsWith(".toml"))
    .sort()
    .map((name) => ({
      rel: `${AGENTS_REL}/${name}`,
      content: readFileSync(join(abs, name), "utf8"),
    }));
}

// templateFiles 是本次安装要落盘的全部自有文件。hooks.json 不在其中：
// 它是混合所有权文件，走键级合并与擦除，不能按「整文件哈希」删除。
//
// CLI 全局唯一：Codex 没有全局安装，project 模式也不复制二进制；hook 指向
// 解析到的全局 CLI（或裸 specrune 回退 PATH）。<root>/specrune/ 仍按旧版
// 安装痕迹处理，卸载时整目录清掉。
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

// hookCommandForBinary 把「要执行的 CLI 路径」写成 hook 命令。空路径表示
// 解析不到 CLI，保留裸命令回退 PATH。
export function hookCommandForBinary(binary) {
  if (!binary) return HOOK_COMMAND;
  return `${JSON.stringify(resolve(binary))} ${HOOK_SUBCOMMAND}`;
}

// defaultHooks 直接取包内 hooks.json：命令等于裸命令时逐字节返回，保持全新
// 安装（以及迁移期同步测试）与包内模板一致；有自带二进制时把模板里的裸命令
// 换成绝对路径，返回结构与 merge 产物同形。
export function defaultHooks(command = HOOK_COMMAND) {
  const raw = readFileSync(join(PKG_ROOT, HOOKS_REL), "utf8");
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

function parseHooksDoc(raw) {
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
// 返回 null 表示这条命令不是 `... codex-hook` 的形状。
function commandExecutable(command) {
  const text = String(command).trim();
  if (!text.endsWith(` ${HOOK_SUBCOMMAND}`)) return null;
  let head = text.slice(0, -HOOK_SUBCOMMAND.length).trim();
  if (head.length >= 2 && head.startsWith('"') && head.endsWith('"')) {
    head = head.slice(1, -1);
  }
  return head;
}

// isOurHookCommand 认三类命令：
//   - 裸 `specrune codex-hook`（旧安装，或没有依赖时的 PATH 回退）；
//   - `<root>/specrune/bin/` 下的绝对路径 + codex-hook（旧版把二进制复制
//     进项目时的安装）；
//   - 当前解析到的全局 CLI 或状态文件里记录的 cliPath（新版 project 模式
//     不复制二进制，hook 直接指向全局 CLI）。
// 第三类必须显式传入，避免把用户自己指向别处 specrune 的 hook 当成我们的。
export function isOurHookCommand(command, root = "", ownedExecutables = []) {
  if (typeof command !== "string") return false;
  if (command.trim() === HOOK_COMMAND) return true;
  const executable = commandExecutable(command);
  if (!executable || !isAbsolute(executable)) return false;
  const candidate = normalizePathForCompare(executable);
  for (const owned of ownedExecutables) {
    if (owned && normalizePathForCompare(owned) === candidate) return true;
  }
  if (!root) return false;
  const expectedDir = normalizePathForCompare(join(resolve(root), "specrune", "bin"));
  return normalizePathForCompare(dirname(executable)) === expectedDir;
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

// sameMatcher 对齐 Go 的 reflect.DeepEqual：模板里 SessionStart /
// UserPromptSubmit 没有 matcher（undefined），SubagentStart 是字符串。
function sameMatcher(a, b) {
  return JSON.stringify(a ?? null) === JSON.stringify(b ?? null);
}

// mergeHooks 是 Go 侧 mergeCodexHooks 的移植，并补上自带二进制后的命令改写。
//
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

// updateHooksTemplate 是 Go 侧 CodexHooksUpdateTemplate 的移植：升级时把本工具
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

// scrubHooks 是 Go 侧 ScrubCodexHooks 的移植：只摘本工具的命令（裸命令或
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
      if (kept.length === 0) {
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
    // 与 Go 的 finishScrub 同形：即便对象已空也返回规范 JSON，由调用方按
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
// 非空目录 rmdir 会失败，忽略即可——那说明那里还有用户自己的东西。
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

function resolveTargets(opts) {
  // 只支持项目级：--dir 是项目根，默认当前目录。这里不做向上查找——
  // 安装位置必须由用户显式所在的项目决定，猜祖先仓库只会写错地方。
  const projectRoot = resolve(opts.dir || process.cwd());
  return {
    projectRoot,
    root: join(projectRoot, ".codex"),
    statePath: join(projectRoot, ...STATE_REL.split("/")),
  };
}

// pruneStateDirs 只清理项目级状态文件的空父目录，不碰 `.specrune/` 本身：
// 那里还有任务、规范与运行态。非空目录 rmdir 失败即停。
function pruneStateDirs(targets) {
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

const SKILLS_ADAPTER = "codex";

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
  const args = ["skills", sub, "--adapter", SKILLS_ADAPTER, "--scope", "project"];
  args.push("--dir", targets.projectRoot);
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

function binaryUsable(path) {
  if (!path) return false;
  try {
    readFileSync(path);
    return true;
  } catch {
    return false;
  }
}

function ownedCliPaths(bundledBinary, state) {
  return [bundledBinary, state?.cliPath].filter(
    (path) => typeof path === "string" && path !== "",
  );
}

// Codex 只能项目级：显式传 global 时纠正为 project，并让调用方输出实际 scope。
function actualScope(requested) {
  return { scope: "project", correctedFrom: requested === "global" ? "global" : "" };
}

function requireProject(targets) {
  const dir = join(targets.projectRoot, ".specrune");
  try {
    if (statSync(dir).isDirectory()) return null;
  } catch {
    /* 缺目录 */
  }
  return `项目未初始化：${dir} 不存在。请先运行 \`specrune init\`，本次未写入任何文件。`;
}

// 互斥检测的另一 scope：Codex 没有全局安装，但用户可能手工留过 ~/.codex
// 的 agents/hooks；两处都在会让 Codex 看到重复子代理与 hook。
function detectOtherScope(ownedExecutables) {
  const root = join(homedir(), ".codex");
  const found = [];
  for (const file of templateAgents()) {
    try {
      if (existsSync(resolveWithin(root, file.rel))) found.push(file.rel);
    } catch {
      /* 越界，跳过 */
    }
  }
  const raw = readIfExists(join(root, HOOKS_REL));
  if (raw !== null && hooksHaveOurHook(raw, root, ownedExecutables)) found.push(HOOKS_REL);
  if (existsSync(join(root, ...bundledRel().split("/")))) found.push(bundledRel());
  return { scope: "global", root, found, installed: found.length > 0 };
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

function install(opts) {
  const targets = resolveTargets(opts);
  const actual = actualScope(opts.scope);
  const initError = requireProject(targets);
  if (initError) {
    process.stderr.write(`specrune-codex: ${initError}\n`);
    return 1;
  }
  const bundledBinary = locateBundledBinary();
  const { state, error } = loadState(targets.statePath);
  const ownedPaths = ownedCliPaths(bundledBinary, state);
  const other = detectOtherScope(ownedPaths);
  if (other.installed && !opts.force) {
    process.stderr.write(
      `specrune-codex: 检测到全局 ~/.codex 已有 Codex 安装痕迹` +
        `（${other.found.length} 个，位于 ${other.root}）；继续安装会重复定义子代理/hook。` +
        `请先清理这些全局文件；确认要并存时加 --force。\n`,
    );
    return 1;
  }

  // CLI 全局唯一：project 模式不复制二进制，hook 指向解析到的全局 CLI。
  const cliUsable = binaryUsable(bundledBinary);
  const templates = templateFiles();
  const hookCommand = hookCommandForBinary(cliUsable ? resolve(bundledBinary) : "");
  const warnings = [];
  if (actual.correctedFrom) {
    warnings.push(`已按 ${actual.scope} 安装（Codex 适配只支持项目级，不写全局配置）`);
  }
  if (error) warnings.push(`${error}；按无状态处理，已修改的文件不会被覆盖。`);
  if (!cliUsable) warnings.push(missingBinaryWarning(bundledBinary));
  if (other.installed && opts.force) {
    warnings.push(
      `已按 --force 忽略全局 ~/.codex 的既有安装痕迹（${other.root}）；两处并存会重复加载，请尽快清理。`,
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
  // 改过的留在原地并告警。这一步让升级能清掉被删除的 agent（或不再解析到的
  // 二进制），又不会误删用户改动。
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

  // hooks.json 是混合所有权文件：只增删本工具条目，绝不整体替换。
  const hooksAbs = join(targets.root, HOOKS_REL);
  const hooksRaw = readIfExists(hooksAbs);
  let hooksAction = "unchanged";
  let hooksContent = null;
  if (hooksRaw === null || hooksRaw.trim() === "") {
    hooksAction = "created";
    hooksContent = defaultHooks(hookCommand);
  } else {
    const merged = mergeHooks(hooksRaw, targets.root, hookCommand, ownedPaths);
    if (merged.error) {
      warnings.push(
        `${HOOKS_REL}: ${merged.error}，已保留原文件未改动；请手工把 ` +
          `"${hookCommand}" 加进对应事件。`,
      );
      hooksAction = "skipped";
    } else if (merged.changed) {
      hooksAction = "updated";
      hooksContent = merged.content;
    }
  }
  if (hooksContent !== null && !opts.dryRun) {
    atomicWriteFile(hooksAbs, hooksContent);
  }

  const skill = runSkills("install", targets, bundledBinary, opts);
  warnings.push(...skill.warnings);
  const previousSkills = normalizeSkillsState(state?.skills);
  const skills =
    skill.record ?? (previousSkills.scope === "unknown" ? undefined : previousSkills);
  const nextState = {
    protocol: PROTOCOL,
    version: PKG.version,
    cli: "global",
    cliPath: cliUsable ? resolve(bundledBinary) : "",
    files: nextFiles,
  };
  if (skills) nextState.skills = skills;

  if (opts.dryRun) {
    process.stdout.write(
      `[dry-run] specrune 二进制: ${bundledBinary || "（未找到，hook 回退 PATH）"}\n`,
    );
    if (skills) {
      process.stdout.write(`[dry-run] 技能: ${skills.scope} ${skills.sharedRoot}\n`);
    }
    process.stdout.write(`[dry-run] hook 命令: ${hookCommand}\n`);
    for (const rel of created) process.stdout.write(`[dry-run] 写入 ${join(targets.root, ...rel.split("/"))}\n`);
    for (const rel of updated) process.stdout.write(`[dry-run] 更新 ${join(targets.root, ...rel.split("/"))}\n`);
    for (const rel of unchanged) process.stdout.write(`[dry-run] 未变 ${join(targets.root, ...rel.split("/"))}\n`);
    for (const rel of skipped) process.stdout.write(`[dry-run] 保留 ${join(targets.root, ...rel.split("/"))}\n`);
    for (const rel of stale) process.stdout.write(`[dry-run] 删除 ${join(targets.root, ...rel.split("/"))}\n`);
    if (hooksAction === "created" || hooksAction === "updated") {
      process.stdout.write(`[dry-run] ${hooksAction === "created" ? "写入" : "更新"} ${hooksAbs}\n`);
    }
    process.stdout.write(`[dry-run] 写状态 ${targets.statePath}\n`);
  } else {
    atomicWriteFile(targets.statePath, `${JSON.stringify(nextState, null, 2)}\n`);
    if (stale.length > 0) pruneEmptyDirs(targets.root, stale);
  }

  warnLegacyAgents(targets, warnings);

  const prefix = opts.dryRun ? "[dry-run] " : "";
  process.stdout.write(
    `${prefix}specrune-codex ${PKG.version}（scope=project）\n` +
      `  项目根: ${targets.projectRoot}\n` +
      `  状态文件: ${targets.statePath}\n` +
      `  CLI: global（${cliUsable ? resolve(bundledBinary) : "PATH 回退"}）\n` +
      `  技能: ${skills ? `${skills.scope} ${skills.sharedRoot}` : "未安装（CLI 不可用或失败）"}\n` +
      `  hook 命令: ${hookCommand}\n` +
      `  新增 ${created.length} / 更新 ${updated.length} / 未变 ${unchanged.length} / 保留 ${skipped.length}` +
      (stale.length > 0 ? ` / 清理 ${stale.length}` : "") +
      `\n  hooks: ${hooksAction}\n`,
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

  // 先摘技能再删插件文件：共享技能只在该 adapter 是最后一个使用者时被 CLI 删除。
  const skill = runSkills("remove", targets, locateBundledBinary(), opts);
  warnings.push(...skill.warnings);
  const ownedPaths = ownedCliPaths(locateBundledBinary(), state);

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

  // hooks.json 走键级擦除：用户其它分组、事件与顶层键必须原样留下。
  // 擦完为空才删文件。
  const hooksAbs = join(targets.root, HOOKS_REL);
  const hooksRaw = readIfExists(hooksAbs);
  let hooksAction = "absent";
  if (hooksRaw !== null) {
    const scrubbed = scrubHooks(hooksRaw, targets.root, ownedPaths);
    if (scrubbed.error) {
      hooksAction = "skipped";
      warnings.push(`${HOOKS_REL}: ${scrubbed.error}，未改动；请手工移除本工具的 hook 条目。`);
    } else if (!scrubbed.changed) {
      hooksAction = "unchanged";
    } else if (scrubbed.fullyEmpty) {
      hooksAction = "removed";
      if (!opts.dryRun) unlinkSync(hooksAbs);
    } else {
      hooksAction = "updated";
      if (!opts.dryRun) atomicWriteFile(hooksAbs, scrubbed.content);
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
  const binDir = join(targets.root, "specrune");
  const binDirExists = existsSync(binDir);
  if (!opts.dryRun) {
    if (binDirExists) rmSync(binDir, { recursive: true, force: true });
    const pruned = [...removed];
    if (hooksAction === "removed") pruned.push(HOOKS_REL);
    pruneEmptyDirs(targets.root, pruned);
    pruneStateDirs(targets);
  }

  const prefix = opts.dryRun ? "[dry-run] " : "";
  process.stdout.write(
    `${prefix}specrune-codex 卸载（scope=project）\n` +
      `  项目根: ${targets.projectRoot}\n` +
      `  技能: ${skill.record ? `${skill.record.scope} ${skill.record.sharedRoot}` : "未变更（CLI 不可用或失败）"}\n` +
      `  删除 ${removed.length} / 保留 ${kept.length}\n` +
      `  hooks: ${hooksAction}\n`,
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

  const ownedPaths = ownedCliPaths(locateBundledBinary(), state);
  const skills = querySkillsStatus(targets, locateBundledBinary(), state);
  const other = detectOtherScope(ownedPaths);

  const hooksAbs = join(targets.root, HOOKS_REL);
  const hooksRaw = readIfExists(hooksAbs);
  let hooksCommand = null;
  if (hooksRaw !== null) {
    const parsed = parseHooksDoc(hooksRaw);
    if (!parsed.error) {
      outer: for (const groups of Object.values(parsed.doc.hooks ?? {})) {
        if (!Array.isArray(groups)) continue;
        for (const group of groups) {
          if (!Array.isArray(group?.hooks)) continue;
          for (const entry of group.hooks) {
            if (isOursCommand(entry, targets.root, ownedPaths)) {
              hooksCommand = entry.command;
              break outer;
            }
          }
        }
      }
    }
  }
  const hooks = {
    path: hooksAbs,
    present: hooksRaw !== null,
    hook: hooksRaw !== null && hooksHaveOurHook(hooksRaw, targets.root, ownedPaths),
    command: hooksCommand,
  };

  const installed =
    (state !== null && files.some((f) => f.state !== "missing")) || hooks.hook;
  const payload = {
    scope: "project",
    projectRoot: targets.projectRoot,
    root: targets.root,
    statePath: targets.statePath,
    installed,
    protocol: state?.protocol ?? null,
    version: state?.version ?? null,
    cli: state?.cli ?? "unknown",
    cliPath: state?.cliPath ?? null,
    files,
    binary,
    hooks,
    skills,
    otherScope: other,
  };

  if (opts.json) {
    process.stdout.write(`${JSON.stringify(payload, null, 2)}\n`);
    printWarnings(warnings);
    return 0;
  }

  process.stdout.write(
    `scope: project\n项目根: ${targets.projectRoot}\n宿主根: ${targets.root}\n状态文件: ${targets.statePath}\n`,
  );
  process.stdout.write(
    `CLI: ${state?.cli ?? "unknown"}${state?.cliPath ? `（${state.cliPath}）` : ""}\n`,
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
  process.stdout.write(
    `其它 scope: ${other.scope} ${other.root} — ${
      other.installed ? `已安装（${other.found.length} 个文件）` : "未安装"
    }\n`,
  );
  process.stdout.write(
    `旧版宿主目录二进制: ${binary.present ? `${binary.path}（${binary.state}）` : "缺失（新版不复制，hook 指向全局 CLI）"}\n`,
  );
  process.stdout.write(`hook 命令: ${hooks.command ?? "未挂载"}\n`);
  if (!installed) {
    process.stdout.write(`状态: 未安装${state === null && error === null ? "（无状态文件）" : ""}\n`);
    printWarnings(warnings);
    return 0;
  }
  process.stdout.write(`状态: 已安装（specrune-codex ${state?.version ?? "-"}，protocol ${state?.protocol ?? "-"}）\n`);
  for (const file of files) {
    const label = { ok: "正常", modified: "已修改", missing: "缺失" }[file.state];
    process.stdout.write(`  ${file.path}: ${label}\n`);
  }
  process.stdout.write(`  ${HOOKS_REL}: ${hooks.hook ? "已挂载" : "未挂载"}\n`);
  printWarnings(warnings);
  return 0;
}

function parse(argv) {
  const opts = {
    command: "",
    scope: "project",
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
          failUsage(`--scope 取值无效：${value}（可选 global / project；Codex 只装项目级，global 会纠正为 project）`);
        }
        opts.scope = value;
      } else {
        opts.dir = value;
      }
    } else if (arg.startsWith("--scope=")) {
      const value = arg.slice("--scope=".length);
      if (value !== "global" && value !== "project") {
        failUsage(`--scope 取值无效：${value}（可选 global / project；Codex 只装项目级，global 会纠正为 project）`);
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
      process.stderr.write(`specrune-codex: ${err.message}\n\n${USAGE}`);
      return 2;
    }
    process.stderr.write(`specrune-codex: ${err.message}\n`);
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
        process.stderr.write(`specrune-codex: 内部错误：未知子命令 ${opts.command}\n`);
        return 1;
    }
  } catch (err) {
    process.stderr.write(`specrune-codex: ${err.message}\n`);
    return 1;
  }
}
