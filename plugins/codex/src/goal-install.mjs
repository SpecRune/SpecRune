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
import { PROTOCOL, STATE_REL, defaultHooks, goalHook, hookCommandForBinary, validAgentFiles } from "./session-hooks.mjs";
import { goalSkill, supportsGoal } from "./bundle.mjs";

const SOURCE = fileURLToPath(new URL("../goal/specrune-goal/", import.meta.url));
const BINARY = "scripts/specrune-goal";
const USAGE = "specrune-codex goal install|uninstall [--dir <项目根>]";
const FILES = ["SKILL.md", "agents/openai.yaml"];
const PYTHON_FILES = [
  ...FILES,
  "scripts/guard.py", "scripts/hook.py", "scripts/service.py", "scripts/isolation.py",
];
const BINARY_FILES = [...FILES, BINARY];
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

function installedHandler(skill, state) {
  if (!state || state.version === 3) return goalHook(state?.cliPath);
  const python = state.version === 1;
  const path = join(skill, python ? "scripts/hook.py" : BINARY).replaceAll("'", "'\"'\"'");
  const command = python ? "python3 -B '" + path + "'" : "'" + path + "' hook";
  return { type: "command", command, timeout: 5 };
}

function managedFiles(state, manifest) {
  const files = state?.version === 1 ? PYTHON_FILES : state?.version === 2 ? BINARY_FILES : FILES;
  const cli = state?.version === 3;
  if (![1, 2, 3].includes(state?.version) ||
      Object.keys(state).length !== (cli ? 4 : 3) ||
      (cli && (typeof state.cliPath !== "string" || resolve(state.cliPath) !== state.cliPath)) ||
      !isObject(state.original) || Object.keys(state.original).length !== 3 ||
      !["file", "hooks", "event"].every((name) => typeof state.original[name] === "boolean") ||
      !isObject(state.files) || Object.keys(state.files).length !== files.length ||
      !files.every((name) => typeof state.files[name] === "string" && /^[a-f0-9]{64}$/.test(state.files[name]))) {
    throw Error("Goal 安装记录无效，保留原文件，请先核对 " + manifest);
  }
  return files;
}

// 不能按整个 hooks.json 的哈希认领。项目清单记录本次安装实际使用的 CLI，
// 与模板一起限定可共存的处理器。每个事件只允许一条，保留同组的用户命令。
function projectSessionHooks(root, cli) {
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
  if (state.cliPath !== cli)
    throw Error("项目清单中的 codex-hook 使用另一份 CLI，请先用选定的 CLI 重装项目宿主");
  const template = JSON.parse(defaultHooks(hookCommandForBinary(cli)));
  return new Map(Object.entries(template.hooks));
}

function checkProjectSources(root, raw, cli) {
  const expected = projectSessionHooks(root, cli);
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
function hooksPlan(raw, skill, state, installing, cli) {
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
  const wanted = goalHook(cli);
  const previous = installedHandler(skill, state);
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
  if (found === installing && (!installing || previous.command === wanted.command)) return { original, after: raw };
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

function needsChange([, before, after]) {
  return !isDeepStrictEqual(before, after);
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

function planGoal(root, installing, { dryRun, status, host, cli } = {}) {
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
    if (host && !stat(manifest)) return null;
    throw new Error("项目已禁用 SpecRune");
  }
  const old = read(manifest);
  const currentHooks = read(hooks);
  if (!installing && old === null) {
    if (!host && !status && currentHooks?.toString().trim()) parseUniqueJSON(currentHooks);
    return null;
  }
  if (stat(skill) && old === null) {
    throw new Error("已有同名技能或安装记录无效，保留原文件 " + skill);
  }
  let state = null;
  if (old !== null) {
    try {
      state = parseUniqueJSON(old, manifest);
    } catch {
      throw Error("Goal 安装记录无效或含重复字段，保留原文件，请先核对 " + manifest);
    }
  }
  const managed = old === null ? FILES : managedFiles(state, manifest);
  if (installing && !host) checkProjectSources(root, currentHooks, cli);
  if (installing && !managed.includes(BINARY) && stat(join(skill, BINARY)))
    throw Error("保留已修改或未受管的文件，请先核对 " + join(skill, BINARY));
  let hookPlan;
  try {
    hookPlan = hooksPlan(currentHooks, skill, state, installing, cli);
  } catch (err) {
    // 首装和卸载保留宿主的告警策略。重装不能只更新会话 Hook 和宿主清单。
    if (host && (err instanceof SyntaxError || err instanceof InvalidHooks)) {
      if (installing && old !== null) throw Error("无法更新已有 Goal，请先核对 " + hooks + "：" + err.message);
      host.warn("保留 specrune-goal 原文件，无法处理 hooks.json：" + err.message);
      return null;
    }
    throw err;
  }
  const { original, after } = hookPlan;
  if (status) {
    status.hook = !isDeepStrictEqual(currentHooks, after);
    status.runtime = state.version === 1 ? "python" : state.version === 2 ? "go" : "cli";
  }
  const files = {};
  const changes = [];
  const removed = [];
  let complete = true;
  // 三代都包含两个技能文件。Hook 切换后才移除旧清单中经核实的脚本或程序。
  for (const name of managed) {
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
    const source = join(SOURCE, name);
    const target = name === "SKILL.md" ? Buffer.from(goalSkill(cli)) : read(source);
    if (!target?.length) throw new Error("插件缺少 " + source + "，请重新安装完整的 specrune-codex 包");
    files[name] = hash(target);
    changes.push([path, existing, target]);
  }
  if (status) {
    status.installed = complete;
    return;
  }
  const next = installing ? json({ version: 3, cliPath: cli, files, original }) : null;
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
      const dirs = managed === FILES ? [] : [join(skill, "scripts")];
      if (!installing) dirs.push(join(skill, "agents"), skill, skills);
      for (const dir of dirs) {
        if (stat(dir) && !readdirSync(dir).length) rmdirSync(dir);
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
  if (installing && !supportsGoal(ctx)) {
    if (stat(join(root, ".codex/skills/specrune-goal/.install.json")))
      throw Error("当前平台不支持原生 Goal，请在支持的平台重装已有 Goal 的项目。");
    ctx.warn("当前平台不支持原生 Goal，本次跳过该组件。");
    return null;
  }
  return planGoal(root, installing, { host: ctx, dryRun: ctx.dryRun, cli: ctx.bundledBinary });
}

export function goalStatus(root, ctx) {
  const status = { installed: false, hook: false, supported: supportsGoal(ctx), runtime: null };
  try {
    if (statSync(root, { throwIfNoEntry: false })) {
      planGoal(realpathSync(root), false, { status });
    }
    return status;
  } catch (err) {
    return { ...status, error: err.message };
  }
}

export function goalCommand(args, { core, locks }) {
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
  if (action === "install" && !supportsGoal()) throw new Error("当前平台不支持原生 Goal");
  const root = realpathSync(dir ?? process.cwd());
  const cli = supportsGoal() ? locks.select(process.env, () => core.resolveGlobalCli()?.path) : undefined;
  const installing = action === "install";
  checkActiveGoal(root, locks);
  planGoal(root, installing, { cli })?.commit();
  console.log(installing
    ? "已安装项目级 specrune-goal。请在 Codex /hooks 中审阅并信任项目 Hook。"
    : "已移除本项目受管的 specrune-goal 组件。");
  return 0;
}
