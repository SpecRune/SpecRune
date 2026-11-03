// specrune-opencode 安装器。
//
// 为什么安装器在插件包里、而不是在 Go CLI 里：CLI 只负责「平台无关的后端 +
// 项目核心」，宿主装配是插件的版本轴。CLI 一旦保留安装知识，就要为每个宿主
// 维护一套模板与擦除分支，版本也被绑死在 CLI 的发布节奏上。
//
// 安装位置默认全局：OpenCode 会同时发现全局与项目级插件，同一个插件两处都在
// 会重复挂 hook。项目级安装只作为例外与回退路径保留。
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
const PROTOCOL = 1;

export const PLUGIN_REL = "plugins/specrune.ts";
const AGENTS_REL = "agents";
const COMMANDS_SRC = "commands";
const COMMANDS_REL = "commands/specrune";
const GLOBAL_STATE_FILE = "specrune-install.json";
const PROJECT_STATE_REL = ".specrune/.state/plugins/opencode.json";

const USAGE = `specrune-opencode — 把 SpecRune 的 OpenCode 插件装进宿主目录

用法:
  specrune-opencode install   [--scope global|project] [--dir <路径>] [--dry-run] [--force]
  specrune-opencode uninstall [--scope global|project] [--dir <路径>] [--dry-run] [--force]
  specrune-opencode status    [--scope global|project] [--dir <路径>] [--json]

选项:
  --scope global|project  安装范围，默认 global
                          global 写 ~/.config/opencode/（--dir 可覆盖配置根，便于测试）
                          project 写 <项目根>/.opencode/
  --dir <路径>            global 下是配置根；project 下是项目根（默认当前目录）
  --dry-run               只打印计划，不写盘、不改状态文件
  --force                 install 覆盖已修改的目标文件；uninstall 连改过的文件一起删
  --json                  status 以机器可读 JSON 输出
  -h, --help              显示本帮助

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

// templateFiles 是本次安装要落盘的全部自有文件。插件本体在 src/ 下，代理与
// 命令按宿主发现规则分目录；命令的文件名不加 specrune- 前缀，子目录名
// `specrune/` 已经是命令组前缀。
export function templateFiles() {
  return [
    { rel: PLUGIN_REL, content: readFileSync(join(PKG_ROOT, "src", "plugin.ts"), "utf8") },
    ...listMarkdown(AGENTS_REL, "agents"),
    ...listMarkdown(COMMANDS_SRC, COMMANDS_REL),
  ];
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

function legacyProjectFiles(projectRoot) {
  const known = [
    PLUGIN_REL,
    ...listMarkdown(AGENTS_REL, "agents").map((f) => f.rel),
    ...listMarkdown(COMMANDS_SRC, COMMANDS_REL).map((f) => f.rel),
  ];
  const base = join(projectRoot, ".opencode");
  return known
    .map((rel) => join(base, ...rel.split("/")))
    .filter((path) => existsSync(path));
}

function defaultGlobalRoot() {
  return join(homedir(), ".config", "opencode");
}

function resolveTargets(opts) {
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

// warnDuplicateProjectPlugin 是「重复加载」的安装器侧兜底。项目级旧文件
// 只能由项目内的 doctor 清理：安装器不知道用户当前在哪个项目里，也不该
// 跨仓库删文件。
function warnDuplicateProjectPlugin(opts, warnings) {
  if (opts.scope === "global") {
    const projectRoot = findProjectRoot(process.cwd());
    const found = legacyProjectFiles(projectRoot);
    if (found.length > 0) {
      warnings.push(
        `检测到项目级旧 OpenCode 文件（${found.length} 个，位于 ${projectRoot}）：` +
          `它们会与全局插件重复加载。请在该项目运行 \`specrune doctor --fix\` 清理` +
          `（只删除与旧模板哈希一致的文件）。`,
      );
    }
    return;
  }
  // project 范围的反向检查：全局已装时，项目级这一份同样会重复挂 hook。
  if (existsSync(join(defaultGlobalRoot(), ...PLUGIN_REL.split("/")))) {
    warnings.push(
      `全局插件已存在于 ${defaultGlobalRoot()}，项目级安装会与它重复加载。` +
        `通常应改用 \`specrune-opencode install --scope global\`，并删除本项目的 .opencode/。`,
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

  const nextState = { protocol: PROTOCOL, version: PKG.version, files: nextFiles };

  if (opts.dryRun) {
    for (const rel of created) process.stdout.write(`[dry-run] 写入 ${join(targets.root, ...rel.split("/"))}\n`);
    for (const rel of updated) process.stdout.write(`[dry-run] 更新 ${join(targets.root, ...rel.split("/"))}\n`);
    for (const rel of unchanged) process.stdout.write(`[dry-run] 未变 ${join(targets.root, ...rel.split("/"))}\n`);
    for (const rel of skipped) process.stdout.write(`[dry-run] 保留 ${join(targets.root, ...rel.split("/"))}\n`);
    for (const rel of stale) process.stdout.write(`[dry-run] 删除 ${join(targets.root, ...rel.split("/"))}\n`);
    process.stdout.write(`[dry-run] 写状态 ${targets.statePath}\n`);
  } else {
    atomicWriteFile(targets.statePath, `${JSON.stringify(nextState, null, 2)}\n`);
    if (stale.length > 0) pruneEmptyDirs(targets.root, stale);
  }

  warnDuplicateProjectPlugin(opts, warnings);

  const prefix = opts.dryRun ? "[dry-run] " : "";
  process.stdout.write(
    `${prefix}specrune-opencode ${PKG.version}（scope=${targets.scope}）\n` +
      `  配置根: ${targets.root}\n` +
      `  状态文件: ${targets.statePath}\n` +
      `  新增 ${created.length} / 更新 ${updated.length} / 未变 ${unchanged.length} / 保留 ${skipped.length}` +
      (stale.length > 0 ? ` / 清理 ${stale.length}` : "") +
      `\n`,
  );
  printWarnings(warnings);
  return 0;
}

function uninstall(opts) {
  const targets = resolveTargets(opts);
  const templates = new Map(templateFiles().map((f) => [f.rel, contentHash(f.content)]));
  const { state, error } = loadState(targets.statePath);
  // 状态文件损坏时 loadState 返回 state=null，但文件本身仍是本安装器写的。
  // 只按 state 判断会让一份坏状态在 uninstall 之后永远留在磁盘上，之后每次
  // install/status 都继续告警——卸载必须能清掉自己的状态。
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

  if (stateFileExists) {
    if (!opts.dryRun) {
      try {
        unlinkSync(targets.statePath);
      } catch (err) {
        if (!err || err.code !== "ENOENT") throw err;
      }
    }
  }

  if (!opts.dryRun) {
    pruneEmptyDirs(targets.root, removed);
    pruneStateDirs(targets);
  }

  const prefix = opts.dryRun ? "[dry-run] " : "";
  process.stdout.write(
    `${prefix}specrune-opencode 卸载（scope=${targets.scope}）\n` +
      `  配置根: ${targets.root}\n` +
      `  删除 ${removed.length} / 保留 ${kept.length}\n`,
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

  const installed = state !== null && files.some((f) => f.state !== "missing");
  const payload = {
    scope: targets.scope,
    root: targets.root,
    statePath: targets.statePath,
    installed,
    protocol: state?.protocol ?? null,
    version: state?.version ?? null,
    files,
  };

  if (opts.json) {
    process.stdout.write(`${JSON.stringify(payload, null, 2)}\n`);
    printWarnings(warnings);
    return 0;
  }

  process.stdout.write(`scope: ${targets.scope}\n配置根: ${targets.root}\n状态文件: ${targets.statePath}\n`);
  if (!installed) {
    process.stdout.write(`状态: 未安装${state === null && error === null ? "（无状态文件）" : ""}\n`);
    printWarnings(warnings);
    return 0;
  }
  process.stdout.write(`状态: 已安装（specrune-opencode ${state.version}，protocol ${state.protocol}）\n`);
  for (const file of files) {
    const label = { ok: "正常", modified: "已修改", missing: "缺失" }[file.state];
    process.stdout.write(`  ${file.path}: ${label}\n`);
  }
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
      process.stderr.write(`specrune-opencode: ${err.message}\n\n${USAGE}`);
      return 2;
    }
    process.stderr.write(`specrune-opencode: ${err.message}\n`);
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
        process.stderr.write(`specrune-opencode: 内部错误：未知子命令 ${opts.command}\n`);
        return 1;
    }
  } catch (err) {
    process.stderr.write(`specrune-opencode: ${err.message}\n`);
    return 1;
  }
}
