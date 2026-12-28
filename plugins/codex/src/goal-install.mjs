// Codex 专属组件。宿主在写 agents 之前预检，在合并 hooks 时一次写回。
import { createHash, randomUUID } from "node:crypto";
import {
  chmodSync, lstatSync, mkdirSync, readFileSync, readdirSync, realpathSync,
  renameSync, rmdirSync, statSync, unlinkSync, writeFileSync,
} from "node:fs";
import { homedir } from "node:os";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { isDeepStrictEqual } from "node:util";
import { checkActiveGoal, checkHookSources, isGoalHookCommand, parseUniqueJSON } from "./native-command.mjs";
import { PROTOCOL, STATE_REL, defaultHooks, hookCommandForBinary, validAgentFiles } from "./session-hooks.mjs";
import { GoalLocks } from "./goal-lock.mjs";
import { goalBinaryPath } from "./bundle.mjs";

const SOURCE = fileURLToPath(new URL("../goal/specrune-goal/", import.meta.url));
const BINARY = "scripts/specrune-goal";
const USAGE = "specrune-codex goal install|uninstall [--dir <项目根>]";
const FILES = ["SKILL.md", "agents/openai.yaml", BINARY];
const LEGACY_FILES = [
  "SKILL.md", "agents/openai.yaml",
  "scripts/guard.py", "scripts/hook.py", "scripts/service.py", "scripts/isolation.py",
];
const isObject = (value) => value && typeof value === "object" && !Array.isArray(value);
const hash = (data) => createHash("sha256").update(data).digest("hex");
const json = (value) => Buffer.from(JSON.stringify(value, null, 2) + "\n");

function stat(path) {
  const info = lstatSync(path, { throwIfNoEntry: false });
  if (info?.isSymbolicLink()) throw new Error("拒绝写入符号链接路径 " + path);
  return info;
}

// 路径均由固定白名单生成，包含卸载时从清单读取的脚本名。
function read(path) {
  const info = stat(path);
  if (!info) return null;
  if (!info.isFile()) throw new Error("需要普通文件 " + path);
  return readFileSync(path);
}

function handler(skill, legacy = false) {
  const path = join(skill, legacy ? "scripts/hook.py" : BINARY).replaceAll("'", "'\"'\"'");
  const command = legacy ? "python3 -B '" + path + "'" : "'" + path + "' hook";
  return { type: "command", command, timeout: 5 };
}

// 不能按整个 hooks.json 的哈希认领。项目清单记录本次安装实际使用的 CLI，
// 与模板一起限定可共存的处理器。每个事件只允许一条，保留同组的用户命令。
function projectSessionHooks(root) {
  const path = join(root, STATE_REL);
  for (const dir of [dirname(dirname(path)), dirname(path)]) stat(dir);
  const raw = read(path);
  if (!raw) return new Map();
  const state = parseUniqueJSON(raw, path);
  if (state?.protocol !== PROTOCOL || typeof state.version !== "string" || !state.version ||
      state.cli !== "global" || state.host !== undefined || state.hookMode !== undefined ||
      typeof state.cliPath !== "string" || (state.cliPath && resolve(state.cliPath) !== state.cliPath) ||
      !state.files?.length || !validAgentFiles(state.files)) {
    throw Error("无法确认 Codex 项目安装清单，请先检查 " + path);
  }
  const template = JSON.parse(defaultHooks(hookCommandForBinary(state.cliPath)));
  return new Map(Object.entries(template.hooks));
}

function checkProjectSources(root, raw) {
  const expected = projectSessionHooks(root);
  checkHookSources({
    root: join(root, ".codex"),
    user: process.env.CODEX_HOME || join(homedir(), ".codex"),
    cwd: root,
    targetHooks: raw?.toString() ?? "",
    allowProjectGoal: true,
    ownsFileHook(entry, event, group) {
      const wanted = expected.get(event)?.[0];
      if (!wanted || group.matcher !== wanted.matcher || !isDeepStrictEqual(entry, wanted.hooks[0])) return false;
      return expected.delete(event);
    },
  });
  if (expected.size) throw Error("项目 codex-hook 缺失或已修改，请先核对 hooks.json");
}

class InvalidHooks extends Error {}

// 不按整个 hooks 文件认领。处理器若混入用户分组，按条目摘除并保留其余键。
function hooksPlan(raw, skill, state, installing) {
  const doc = raw?.toString().trim() ? parseUniqueJSON(raw) ?? {} : {};
  if (!isObject(doc) || (doc.hooks != null && !isObject(doc.hooks))) {
    throw new InvalidHooks("hooks.json 的 hooks 必须为对象");
  }
  const original = state?.original ?? {
    file: raw !== null, hooks: "hooks" in doc, event: "PreToolUse" in (doc.hooks ?? {}),
  };
  doc.hooks ??= {};
  const groups = doc.hooks.PreToolUse;
  if (groups !== undefined && !Array.isArray(groups)) throw new InvalidHooks("PreToolUse 必须为数组");
  const wanted = handler(skill);
  const previous = handler(skill, state?.version === 1);
  const kept = [];
  let found = false;
  for (const group of groups ?? []) {
    if (!Array.isArray(group?.hooks)) throw new InvalidHooks("PreToolUse 分组缺少 hooks 数组");
    const rest = [];
    for (const entry of group.hooks) {
      if (entry?.command !== previous.command) {
        if (isGoalHookCommand(entry?.command)) {
          throw new Error("Goal Hook 的路径或命令已变化，请先核对 hooks.json");
        }
        rest.push(entry);
        continue;
      }
      if (!state || found || group.matcher !== "Bash" || !isDeepStrictEqual(entry, previous)) {
        throw new Error("检测到冲突或已修改的 Goal Hook，请先核对 hooks.json");
      }
      found = true;
      if (installing) rest.push(wanted);
    }
    if (rest.length === group.hooks.length || rest.length || Object.keys(group).length > 2) {
      kept.push({ ...group, hooks: rest });
    }
  }
  if (found === installing && (!installing || state?.version !== 1)) return { original, after: raw };
  if (installing && !found) kept.push({ matcher: "Bash", hooks: [wanted] });
  if (kept.length || original.event) doc.hooks.PreToolUse = kept;
  else delete doc.hooks.PreToolUse;
  if (!original.hooks && !Object.keys(doc.hooks).length) delete doc.hooks;
  return { original, after: original.file || Object.keys(doc).length ? json(doc) : null };
}

// 先整体核对再写入。单文件原子替换，失败只回滚仍与本次写入内容相符的文件。
function replace(path, before, after, mode) {
  if (!isDeepStrictEqual(read(path), before)) throw new Error("安装期间文件变化 " + path);
  if (after === null) return unlinkSync(path);
  mkdirSync(dirname(path), { recursive: true });
  const temp = path + "." + randomUUID() + ".tmp";
  try {
    writeFileSync(temp, after, { flag: "wx", mode: stat(path)?.mode });
    if (mode !== undefined) chmodSync(temp, mode);
    renameSync(temp, path);
  } finally {
    if (stat(temp)) unlinkSync(temp);
  }
}

function needsChange([path, before, after, mode]) {
  return !isDeepStrictEqual(before, after) || (mode !== undefined && (stat(path)?.mode & 0o777) !== mode);
}

function apply(changes) {
  const applied = [];
  try {
    for (const change of changes) {
      if (!needsChange(change)) continue;
      const [path, before, after] = change;
      const mode = before === null ? undefined : stat(path).mode & 0o777;
      replace(...change);
      applied.push([path, after, before, mode]);
    }
  } catch (error) {
    for (const rollback of applied.reverse()) {
      try {
        replace(...rollback);
      } catch (failure) {
        console.error("无法自动恢复", rollback[0], failure.message);
      }
    }
    throw error;
  }
}

function planGoal(root, installing, { dryRun, status, host } = {}) {
  // 宿主已确认项目根与用户根不重叠。仅根目录允许链接，后续检查与写入固定在实际路径。
  const configRoot = join(root, ".codex");
  const codex = (host || status) && lstatSync(configRoot, { throwIfNoEntry: false })?.isSymbolicLink()
    ? realpathSync(configRoot)
    : configRoot;
  const skills = join(codex, "skills");
  const skill = join(skills, "specrune-goal");
  const manifest = join(skill, ".install.json");
  const hooks = join(codex, "hooks.json");
  // 不向用户级目录安装，也不借用自定义 CODEX_HOME 的全局配置。
  for (const home of [join(homedir(), ".codex"), process.env.CODEX_HOME]) {
    if (home && (codex === home || (lstatSync(home, { throwIfNoEntry: false }) && codex === realpathSync(home)))) {
      throw new Error("拒绝写入用户级 Codex 目录");
    }
  }
  for (const path of [join(root, ".specrune"), codex, skills, skill, join(skill, "agents"), join(skill, "scripts")]) {
    stat(path);
  }
  if (installing && !dryRun && !read(join(root, ".specrune", "workflow.md"))?.length) {
    throw new Error("需要一个已启用且已初始化 SpecRune 的项目");
  }
  if (installing && stat(join(root, ".specrune-disabled"))) {
    if (host) return null;
    throw new Error("项目已禁用 SpecRune");
  }
  const old = read(manifest);
  const currentHooks = read(hooks);
  if (!installing && old === null) {
    if (!host && !status && currentHooks?.toString().trim()) parseUniqueJSON(currentHooks);
    return null;
  }
  const state = old === null ? null : JSON.parse(old);
  if (stat(skill) && (![1, 2].includes(state?.version) || !isObject(state.files) || !isObject(state.original))) {
    throw new Error("已有同名技能或安装记录无效，保留原文件 " + skill);
  }
  if (installing && !host) checkProjectSources(root, currentHooks);
  let hookPlan;
  try {
    hookPlan = hooksPlan(currentHooks, skill, state, installing);
  } catch (err) {
    // 无法解析时沿用宿主的告警策略，不能把所有权冲突也降级成跳过。
    if (host && (err instanceof SyntaxError || err instanceof InvalidHooks)) {
      host.warn("保留 specrune-goal 原文件，无法处理 hooks.json：" + err.message);
      return null;
    }
    throw err;
  }
  const { original, after } = hookPlan;
  if (status) {
    status.hook = !isDeepStrictEqual(currentHooks, after);
    status.runtime = state.version === 1 ? "python" : "go";
  }
  const files = {};
  const changes = [];
  const removed = [];
  const managed = state?.version === 1 ? LEGACY_FILES : FILES;
  if (state && Object.keys(state.files).some((name) => !managed.includes(name))) {
    throw new Error("安装记录包含未知路径，保留原文件");
  }
  let complete = true;
  // v1 只清理原清单里有哈希凭证的脚本。新二进制生效、钩子切换后再移除旧脚本。
  const entries = installing ? new Set([...FILES, ...Object.keys(state?.files ?? {})]) : managed;
  for (const name of entries) {
    if (!installing && !Object.hasOwn(state.files, name)) {
      complete = false;
      continue;
    }
    const path = join(skill, name);
    const existing = read(path);
    if (!existing) complete = false;
    if (existing && hash(existing) !== state?.files[name]) {
      throw new Error("保留已修改或未受管的文件，请先核对 " + path);
    }
    if (!installing || !FILES.includes(name)) {
      if (status && name === BINARY && (stat(path)?.mode & 0o111) === 0) complete = false;
      removed.push([path, existing, null]);
      continue;
    }
    const source = name === BINARY ? goalBinaryPath(host ?? process) : join(SOURCE, name);
    const target = read(source);
    if (!target?.length) throw new Error("插件缺少 " + source + "，请重新安装完整的 specrune-codex 包");
    files[name] = hash(target);
    changes.push([path, existing, target, name === BINARY ? 0o755 : undefined]);
  }
  if (status) {
    status.installed = complete;
    return;
  }
  const next = installing ? json({ version: 2, files, original }) : null;
  const record = [manifest, old, next];
  const changed = !isDeepStrictEqual(currentHooks, after) || needsChange(record) ||
    changes.some(needsChange) || removed.some(needsChange);
  return {
    action: !changed ? "unchanged" : !installing ? "removed" : state ? "updated" : "created",
    before: currentHooks?.toString() ?? null,
    after: after?.toString() ?? null,
    commit(content = this.after) {
      if (dryRun) return;
      const hookChange = [hooks, currentHooks, content === null ? null : Buffer.from(content)];
      apply([...changes, hookChange, ...removed, record]);
      if (!installing) {
        for (const dir of [join(skill, "scripts"), join(skill, "agents"), skill, skills]) {
          if (stat(dir) && !readdirSync(dir).length) rmdirSync(dir);
        }
      }
    },
  };
}

export function prepareHostGoal(ctx, command) {
  const project = ctx.targets.projectRoot;
  const root = statSync(project, { throwIfNoEntry: false }) ? realpathSync(project) : project;
  // 宿主还会动到评审技能和 agents。即使平台不支持、清单缺失或项目禁用也要先检查。
  checkActiveGoal(root, ctx.goalLocks);
  const installing = command === "install";
  if (installing && !goalBinaryPath(ctx)) {
    ctx.warn("当前平台暂无 specrune-goal 原生程序，本次跳过该组件。");
    return null;
  }
  return planGoal(root, installing, { host: ctx, dryRun: ctx.dryRun });
}

export function goalStatus(root, ctx) {
  const status = { installed: false, hook: false, supported: Boolean(goalBinaryPath(ctx)), runtime: null };
  try {
    if (statSync(root, { throwIfNoEntry: false })) {
      planGoal(realpathSync(root), false, { status });
    }
    return status;
  } catch (err) {
    return { ...status, error: err.message };
  }
}

export function main(args) {
  if (["-h", "--help"].includes(args[0])) {
    console.log(USAGE);
    return 0;
  }
  const [action, flag, dir] = args;
  if (!["install", "uninstall"].includes(action) ||
      !(args.length === 1 || (args.length === 3 && flag === "--dir" && dir))) {
    console.error(USAGE);
    return 2;
  }
  if (action === "install" && !goalBinaryPath(process)) throw new Error("当前平台暂无 specrune-goal 原生程序");
  const root = realpathSync(dir ?? process.cwd());
  const locks = new GoalLocks();
  const installing = action === "install";
  try {
    checkActiveGoal(root, locks);
    planGoal(root, installing)?.commit();
  } finally {
    locks.close();
  }
  console.log(installing
    ? "已安装项目级 specrune-goal。请在 Codex /hooks 中审阅并信任项目 Hook。"
    : "已移除本项目受管的 specrune-goal 组件。");
  return 0;
}
