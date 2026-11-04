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
  unlinkSync,
  writeSync,
} from "node:fs";
import { basename, dirname, join, resolve, sep } from "node:path";
import { fileURLToPath } from "node:url";

const HERE = dirname(fileURLToPath(import.meta.url));
const PKG_ROOT = resolve(HERE, "..");
const PKG = JSON.parse(readFileSync(join(PKG_ROOT, "package.json"), "utf8"));

// protocol 是后端钩子帧协议的版本，不是产品版本。插件只检查它，产品命令可以
// 自由演进而不打断已装插件（.specrune/spec/backend/agent-plugin-contract.md）。
export const PROTOCOL = 1;

export const AGENTS_REL = "agents";
export const HOOKS_REL = "hooks.json";

// 与 Go 的 codexplatform 逐字一致：它是合并幂等判据，也是卸载摘除判据——
// hooks.json 里认领本工具条目的唯一标识。
export const HOOK_COMMAND = "specrune codex-hook";
export const HOOK_DESCRIPTION = "SpecRune session context and task workflow for Codex";

export const STATE_REL = ".specrune/.state/plugins/codex.json";

const USAGE = `specrune-codex — 把 SpecRune 的 Codex 适配装进项目

用法:
  specrune-codex install   [--scope project] [--dir <项目根>] [--dry-run] [--force]
  specrune-codex uninstall [--scope project] [--dir <项目根>] [--dry-run] [--force]
  specrune-codex status    [--scope project] [--dir <项目根>] [--json]

选项:
  --scope project         只支持项目级（默认即 project）；不写全局 Codex 配置
  --dir <路径>            项目根（默认当前目录）
  --dry-run               只打印计划，不写盘、不改状态文件
  --force                 install 覆盖已修改的 agents；uninstall 连改过的文件一起删
  --json                  status 以机器可读 JSON 输出
  -h, --help              显示本帮助

安装内容:
  <项目根>/.codex/agents/specrune-*.toml   implement / check / research 子代理
  <项目根>/.codex/hooks.json               只增删本工具的 hook 组

hooks.json 是混合所有权文件：用户自己的分组、事件与顶层键原样保留；只替换
command 为 "specrune codex-hook" 的条目。非法 JSON 或结构不可控时不动并告警。
状态写在 <项目根>/.specrune/.state/plugins/codex.json。

安装器不写 ~/.codex/config.toml，也不判断 hooks 是否已被信任；首次运行请在
Codex 的 /hooks 中审阅并信任。

退出码: 0 成功，1 运行失败，2 用法错误。
`;

class UsageError extends Error {}

function failUsage(msg) {
  throw new UsageError(msg);
}

// contentHash 与 Go 侧 ComputeHash 同口径：先把 CRLF 归一成 LF 再哈希。
// 安装器与 `specrune doctor --fix` 靠这个哈希判断「这份文件是不是旧模板」，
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

// templateAgents 读包内 agents/*.toml，返回安装后的 POSIX 相对路径与正文。
// 排序让安装计划与状态文件稳定：每次 install 给出不同顺序会让「这次改了什么」
// 没法用 diff 看。
//
// 文件名用连字符（specrune-implement.toml），与旧 CLI 写的下划线
// （specrune_implement.toml）区分开：doctor 的 legacy 判据只认旧下划线文件，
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

// defaultHooks 直接取包内 hooks.json：全新安装后磁盘上的样子必须与 Go embed
// 的出厂模板逐字节一致（迁移期由同步测试守住）。
export function defaultHooks() {
  return readFileSync(join(PKG_ROOT, HOOKS_REL), "utf8");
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

function isOursCommand(value) {
  return (
    value !== null &&
    typeof value === "object" &&
    !Array.isArray(value) &&
    typeof value.command === "string" &&
    value.command.trim() === HOOK_COMMAND
  );
}

function isOursGroup(group) {
  if (!group || typeof group !== "object" || Array.isArray(group)) return false;
  return Array.isArray(group.hooks) && group.hooks.some(isOursCommand);
}

// withoutOurs 保留分组元数据与相邻的用户命令，只摘掉本工具的命令。
// 分组里只剩我们的命令时返回 null（调用方据此丢弃整个分组）。
function withoutOurs(group) {
  if (!isOursGroup(group)) return group;
  const kept = group.hooks.filter((entry) => !isOursCommand(entry));
  if (kept.length === 0) return null;
  return { ...group, hooks: kept };
}

// sameMatcher 对齐 Go 的 reflect.DeepEqual：模板里 SessionStart /
// UserPromptSubmit 没有 matcher（undefined），SubagentStart 是字符串。
function sameMatcher(a, b) {
  return JSON.stringify(a ?? null) === JSON.stringify(b ?? null);
}

// mergeHooks 是 Go 侧 mergeCodexHooks 的移植。
//
// 只替换本工具的 hook 组：用户分组与其它事件原样保留；同一事件里已有本工具
// 组且 matcher 与模板一致时不改动，避免重复安装叠加。结构不可控（hooks 或
// 事件不是预期形态）时拒绝整个文件，由调用方给出可执行指引。
export function mergeHooks(raw) {
  const parsed = parseHooksDoc(raw);
  if (parsed.error) return { error: parsed.error };
  const doc = parsed.doc;
  const generated = JSON.parse(defaultHooks());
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
    const found = groups.some(
      (group) => isOursGroup(group) && sameMatcher(group.matcher, expected[0].matcher),
    );
    if (found) continue;

    const kept = [];
    for (const group of groups) {
      const remaining = withoutOurs(group);
      if (remaining !== null || !isOursGroup(group)) kept.push(remaining);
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
export function updateHooksTemplate(raw) {
  const parsed = parseHooksDoc(raw);
  if (parsed.error) return { content: raw, ok: false };
  const doc = parsed.doc;
  const generated = JSON.parse(defaultHooks());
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
      const remaining = withoutOurs(group);
      if (remaining !== null || !isOursGroup(group)) kept.push(remaining);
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

// scrubHooks 是 Go 侧 ScrubCodexHooks 的移植：只摘 command 为
// "specrune codex-hook" 的条目。分组里只剩我们的条目时删分组、事件数组空了
// 删事件键、hooks 对象空了删 hooks 键；顶层 description 只在仍是模板原文时删。
export function scrubHooks(raw) {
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
        if (isOursGroup(group)) changed = true;
        const remaining = withoutOurs(group);
        if (remaining !== null || !isOursGroup(group)) kept.push(remaining);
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
export function hooksHaveOurHook(raw) {
  const parsed = parseHooksDoc(raw);
  if (parsed.error) return false;
  const hooks = parsed.doc.hooks;
  if (!hooks || typeof hooks !== "object" || Array.isArray(hooks)) return false;
  for (const value of Object.values(hooks)) {
    if (Array.isArray(value) && value.some(isOursGroup)) return true;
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
        `请运行 \`specrune doctor --fix\` 清理（只删除哈希一致的旧文件）。`,
    );
  }
}

function install(opts) {
  const targets = resolveTargets(opts);
  const templates = templateAgents();
  const { state, error } = loadState(targets.statePath);
  const warnings = [];
  if (error) warnings.push(`${error}；按无状态处理，已修改的文件不会被覆盖。`);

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

  // 状态里登记过、但当前模板已不再产出的文件：只删「我们写的且没被改过」的，
  // 改过的留在原地并告警。这一步让升级能清掉被删除的 agent，又不会误删用户改动。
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

  // hooks.json 是混合所有权文件：只增删本工具条目，绝不整体替换。
  const hooksAbs = join(targets.root, HOOKS_REL);
  const hooksRaw = readIfExists(hooksAbs);
  let hooksAction = "unchanged";
  let hooksContent = null;
  if (hooksRaw === null || hooksRaw.trim() === "") {
    hooksAction = "created";
    hooksContent = defaultHooks();
  } else {
    const merged = mergeHooks(hooksRaw);
    if (merged.error) {
      warnings.push(
        `${HOOKS_REL}: ${merged.error}，已保留原文件未改动；请手工把 ` +
          `"${HOOK_COMMAND}" 加进对应事件。`,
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

  const nextState = { protocol: PROTOCOL, version: PKG.version, files: nextFiles };

  if (opts.dryRun) {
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
      `  新增 ${created.length} / 更新 ${updated.length} / 未变 ${unchanged.length} / 保留 ${skipped.length}` +
      (stale.length > 0 ? ` / 清理 ${stale.length}` : "") +
      `\n  hooks: ${hooksAction}\n`,
  );
  printWarnings(warnings);
  return 0;
}

function uninstall(opts) {
  const targets = resolveTargets(opts);
  const templates = new Map(templateAgents().map((f) => [f.rel, contentHash(f.content)]));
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

  // hooks.json 走键级擦除：用户其它分组、事件与顶层键必须原样留下。
  // 擦完为空才删文件。
  const hooksAbs = join(targets.root, HOOKS_REL);
  const hooksRaw = readIfExists(hooksAbs);
  let hooksAction = "absent";
  if (hooksRaw !== null) {
    const scrubbed = scrubHooks(hooksRaw);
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

  if (!opts.dryRun) {
    const pruned = [...removed];
    if (hooksAction === "removed") pruned.push(HOOKS_REL);
    pruneEmptyDirs(targets.root, pruned);
    pruneStateDirs(targets);
  }

  const prefix = opts.dryRun ? "[dry-run] " : "";
  process.stdout.write(
    `${prefix}specrune-codex 卸载（scope=project）\n` +
      `  项目根: ${targets.projectRoot}\n` +
      `  删除 ${removed.length} / 保留 ${kept.length}\n` +
      `  hooks: ${hooksAction}\n`,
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

  const hooksAbs = join(targets.root, HOOKS_REL);
  const hooksRaw = readIfExists(hooksAbs);
  const hooks = {
    path: hooksAbs,
    present: hooksRaw !== null,
    hook: hooksRaw !== null && hooksHaveOurHook(hooksRaw),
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
    files,
    hooks,
  };

  if (opts.json) {
    process.stdout.write(`${JSON.stringify(payload, null, 2)}\n`);
    printWarnings(warnings);
    return 0;
  }

  process.stdout.write(
    `scope: project\n项目根: ${targets.projectRoot}\n宿主根: ${targets.root}\n状态文件: ${targets.statePath}\n`,
  );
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
        if (value !== "project") {
          failUsage(`--scope 只支持 project：Codex 适配只装项目内 .codex/，不写全局配置`);
        }
        opts.scope = value;
      } else {
        opts.dir = value;
      }
    } else if (arg.startsWith("--scope=")) {
      const value = arg.slice("--scope=".length);
      if (value !== "project") {
        failUsage(`--scope 只支持 project：Codex 适配只装项目内 .codex/，不写全局配置`);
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
