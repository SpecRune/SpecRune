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
import { homedir } from "node:os";
import { basename, dirname, join, resolve, sep } from "node:path";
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

// 与 Go 的 ccplatform.HookCommand 逐字一致：它是合并幂等判据，也是卸载
// 摘除判据——settings 里认领 specrune 条目的唯一标识。
export const HOOK_COMMAND = "specrune hook-claude";
export const ENV_KEY = "CLAUDE_BASH_MAINTAIN_PROJECT_WORKING_DIR";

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
  hooks.SessionStart      startup / clear / compact 各一条 "specrune hook-claude"
  hooks.UserPromptSubmit  一条 "specrune hook-claude"
  env.CLAUDE_BASH_MAINTAIN_PROJECT_WORKING_DIR = "1"（用户已设则不覆盖）
用户其它键原样保留；非法 JSON 不改并告警。

退出码: 0 成功，1 运行失败，2 用法错误。
`;

class UsageError extends Error {}

function failUsage(msg) {
  throw new UsageError(msg);
}

// contentHash 与 Go 侧 ComputeHash 同口径：先把 CRLF 归一成 LF 再哈希。
// 安装器与 \`specrune doctor --fix\` 靠这个哈希判断「这份文件是不是旧模板」，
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
export function templateFiles() {
  return [
    ...listMarkdown(AGENTS_REL, "agents"),
    ...listMarkdown(COMMANDS_REL, "commands"),
    ...listSkills(),
  ];
}

// defaultSettings 直接取包内 settings.json：全新安装后磁盘上的样子必须与
// Go embed 的出厂模板逐字节一致（迁移期由同步测试守住）。
export function defaultSettings() {
  return readFileSync(join(PKG_ROOT, SETTINGS_REL), "utf8");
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

function hasHookCommand(group) {
  if (!group || typeof group !== "object" || Array.isArray(group)) return false;
  const inner = group.hooks;
  if (!Array.isArray(inner)) return false;
  return inner.some(
    (entry) =>
      entry &&
      typeof entry === "object" &&
      !Array.isArray(entry) &&
      entry.command === HOOK_COMMAND,
  );
}

function hookEntry(timeout) {
  return { type: "command", command: HOOK_COMMAND, timeout };
}

// mergeHookEntry 是 Go 侧 ensureHookEntry 的移植。返回 true/false/抛出结构
// 错误：事件值或分组内 hooks 存在但不是数组时，那是用户手写的结构，追加
// 自己那条就非得覆盖用户内容——拒绝整个文件，由调用方给出可执行指引。
function mergeHookEntry(hooks, event, matcher, timeout) {
  let groups = hooks[event];
  if (groups !== undefined && groups !== null) {
    if (!Array.isArray(groups)) return { error: `${event} 不是数组` };
  } else {
    groups = [];
  }

  if (matcher === "") {
    if (groups.some(hasHookCommand)) return { changed: false };
    groups.push({ hooks: [hookEntry(timeout)] });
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
    if (hasHookCommand(found)) return { changed: false };
    let inner = found.hooks;
    if (inner !== undefined && inner !== null && !Array.isArray(inner)) {
      return { error: `${event}.${matcher}.hooks 不是数组` };
    }
    if (!Array.isArray(inner)) inner = [];
    inner.push(hookEntry(timeout));
    found.hooks = inner;
  } else {
    groups.push({ matcher, hooks: [hookEntry(timeout)] });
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
export function mergeSettings(raw) {
  const parsed = parseSettingsDoc(raw);
  if (parsed.error) return { error: parsed.error };
  const doc = parsed.doc;

  const hooks = ensureMap(doc, "hooks");
  if (hooks === null) return { error: "hooks 不是对象" };
  const env = ensureMap(doc, "env");
  if (env === null) return { error: "env 不是对象" };

  let changed = false;
  for (const matcher of SESSION_MATCHERS) {
    const result = mergeHookEntry(hooks, "SessionStart", matcher, 30);
    if (result.error) return result;
    changed = changed || result.changed;
  }
  const promptResult = mergeHookEntry(hooks, "UserPromptSubmit", "", 15);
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
export function scrubSettings(raw) {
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
            const keptInner = group.hooks.filter(
              (entry) =>
                !(
                  entry &&
                  typeof entry === "object" &&
                  !Array.isArray(entry) &&
                  entry.command === HOOK_COMMAND
                ),
            );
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
export function settingsHasOurHook(raw) {
  const parsed = parseSettingsDoc(raw);
  if (parsed.error) return false;
  const hooks = parsed.doc.hooks;
  if (!hooks || typeof hooks !== "object" || Array.isArray(hooks)) return false;
  for (const value of Object.values(hooks)) {
    if (Array.isArray(value) && value.some(hasHookCommand)) return true;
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
  if (raw !== null && settingsHasOurHook(raw)) found.push(SETTINGS_REL);
  return found;
}

// warnDuplicateLoad 是「重复加载」的安装器侧兜底。
//
// 项目级旧文件只能由项目内的 doctor 清理：安装器不知道用户当前在哪个项目里，
// 也不该跨仓库删文件。project 范围的反向检查同理——全局那一份照样会加载。
function warnDuplicateLoad(opts, warnings) {
  if (opts.scope === "global") {
    const projectRoot = findProjectRoot(process.cwd());
    const found = findInstalledAt(join(projectRoot, ".claude"));
    if (found.length > 0) {
      warnings.push(
        `检测到项目级旧 Claude Code 适配（${found.length} 个，位于 ${projectRoot}/.claude）：` +
          `它会与全局安装重复挂 hook、每轮注入两次。请在该项目运行 \`specrune doctor --fix\` 清理` +
          `（只删除与旧模板哈希一致的文件）。`,
      );
    }
    return;
  }
  const found = findInstalledAt(defaultGlobalRoot());
  if (found.length > 0) {
    warnings.push(
      `全局 Claude Code 安装已存在于 ${defaultGlobalRoot()}，项目级安装会与它重复加载。` +
        `通常应改用 \`specrune-claude install --scope global\`，并删除本项目的 .claude/；` +
        `旧文件可用 \`specrune doctor --fix\` 清理。`,
    );
  }
}

function install(opts) {
  const targets = resolveTargets(opts);
  const templates = templateFiles();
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
  // 改过的留在原地并告警。这一步让升级能清掉被删除的命令，又不会误删用户改动。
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

  // settings.json 是混合所有权文件：只增删本工具条目，绝不整体替换。
  const settingsAbs = join(targets.root, SETTINGS_REL);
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
          `"${HOOK_COMMAND}" 加进 hooks，并补上 ${ENV_KEY}。`,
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

  // settings.json 走键级擦除：用户其它键必须原样留下。擦完为空才删文件。
  const settingsAbs = join(targets.root, SETTINGS_REL);
  const settingsRaw = readIfExists(settingsAbs);
  let settingsAction = "absent";
  if (settingsRaw !== null) {
    const scrubbed = scrubSettings(settingsRaw);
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

  if (!opts.dryRun) {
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

  const settingsAbs = join(targets.root, SETTINGS_REL);
  const settingsRaw = readIfExists(settingsAbs);
  const settings = {
    path: settingsAbs,
    present: settingsRaw !== null,
    hook: settingsRaw !== null && settingsHasOurHook(settingsRaw),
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
    settings,
  };

  if (opts.json) {
    process.stdout.write(`${JSON.stringify(payload, null, 2)}\n`);
    printWarnings(warnings);
    return 0;
  }

  process.stdout.write(`scope: ${targets.scope}\n宿主根: ${targets.root}\n状态文件: ${targets.statePath}\n`);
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
