// 仅终端参数和用户明确选定的验证配置提供命令。检查点只帮助找回原范围。
import { parseArgs } from "node:util";
import { realpathSync } from "node:fs";
import { currentBinding, digest, isProjectPath, pathIdentity, requireThat, uniqueObject } from "./goal-control.mjs";
import { files, safePath } from "./goal-work.mjs";

export const maxRounds = 50;
const text = { type: "string" };
const flag = { type: "boolean" };
const list = { type: "string", multiple: true, default: [] };
const closeFlags = ["commit", "finish", "archive"];
const singleLine = value => typeof value === "string" && value.trim() && !/[\x00-\x1f\x7f\u2028\u2029]/.test(value);

export function limit(value, initial, max) {
  if (value === undefined) return initial;
  requireThat(/^[1-9][0-9]*$/.test(value) && Number(value) <= max, "无效的执行上限");
  return Number(value);
}

export function configuration(root, name) {
  safePath(name);
  const raw = files(root, [name])[name];
  let plan;
  try { plan = uniqueObject(raw); } catch { /* 不输出命令片段 */ }
  requireThat(plan && Object.keys(plan).every(k => ["command", "assertion", "checks", "deliverables"].includes(k)),
    "验证配置需为含 command 和可选 assertion、checks、deliverables 的 JSON 对象，不能有重复字段");
  const { checks, deliverables } = plan;
  if (deliverables !== undefined) {
    requireThat(deliverables && typeof deliverables === "object" && !Array.isArray(deliverables) &&
      Object.keys(deliverables).length &&
      Object.entries(deliverables).every(([id, names]) => /^AC[1-9]\d*$/.test(id) &&
        Array.isArray(names) && names.length && names.every(isProjectPath) &&
        new Set(names.map(pathIdentity)).size === names.length),
    "deliverables 需要按 AC 编号列出非空、不重复的项目相对路径数组");
  }
  if (checks !== undefined) {
    requireThat(checks && typeof checks === "object" && !Array.isArray(checks) &&
      Object.entries(checks).every(([id, value]) => /^AC[1-9]\d*$/.test(id) && singleLine(value) &&
        value.trim() === value && value.length <= 2048) &&
      new Set(Object.values(checks)).size === Object.keys(checks).length,
    "checks 需要按 AC 编号分别给出唯一的标准输出成功行");
  }
  return { ...plan, profile: { name, digest: digest(raw) } };
}

export function checkProfile(root, profile) {
  if (profile) requireThat(digest(files(root, [profile.name])[profile.name]) === profile.digest,
    "验证配置已改变，请核实原文件，未执行新操作");
}

function complete(base, v) {
  const tests = v["test-file"];
  const names = [...v.file, ...tests, ...v.read];
  names.forEach(safePath);
  requireThat(v.file.length && new Set(names.map(pathIdentity)).size === names.length,
    "需要 --file，文件不能重复");
  const writable = [...v.file, ...tests];
  let verify, profile, checks, declared, profileAssertion;
  if (v.verify?.startsWith("@")) {
    const plan = configuration(base.root, v.verify.slice(1));
    ({ command: verify, profile, checks, deliverables: declared, assertion: profileAssertion } = plan);
    if (declared) {
      const allowed = new Set(writable);
      for (const [id, paths] of Object.entries(declared)) {
        requireThat(paths.every(path => allowed.has(path)), id + " 交付文件不在可写范围，请核对 --file 或 --test-file");
      }
    }
    requireThat(!names.some(name => pathIdentity(name) === pathIdentity(profile.name)),
      "验证配置不能同时作为模型文件");
    requireThat(profileAssertion === undefined || v.assertion === undefined, "请只在一处给出失败标识");
  } else {
    try { verify = JSON.parse(v.verify ?? "null"); } catch { /* 不回显命令 */ }
  }
  const assertion = profileAssertion === undefined ? v.assertion : profileAssertion;
  requireThat(assertion === undefined || singleLine(assertion), "请输入预期失败断言的单行标识");
  requireThat(Array.isArray(verify) && verify.length && verify.every(x => typeof x === "string" && x && !x.includes("\0")),
    "请用 --verify 指定受信的本地验证命令及参数 JSON 数组或 @验证配置文件");
  requireThat(!v.archive || v.finish, "归档也需要 --finish");
  const grants = tests.length ? ["test", "implement", "review", "fix"] : ["implement", "review", "fix"];
  for (const action of closeFlags) if (v[action]) grants.push(action);
  return { ...base, writable, tests, assertion, context: v.read, verify, grants,
    profile, checks, declared, profileAssertion: profileAssertion !== undefined };
}

export function options(host, argv, binary) {
  const [mode, ...args] = argv;
  const { values: v } = parseArgs({ args, options: {
    "context-key": text, current: flag, task: text, run: text, file: list, read: list, verify: text,
    commit: flag, finish: flag, archive: flag, steps: text, rounds: text, "test-file": list, assertion: text,
  } });
  const root = realpathSync(".");
  let key = v["context-key"];
  if (v.current) {
    requireThat(v.task === undefined, "--current 不可与 --task 同用");
    const bound = currentBinding(binary, root, host, key);
    key = bound.contextKey;
    v.task = bound.taskRef;
  }
  requireThat(["preview", "run", "status", "cancel", "resume"].includes(mode) &&
    key?.startsWith(host + "_") && /^[A-Za-z0-9_.-]+$/.test(key) &&
    /^\.specrune\/tasks\/[A-Za-z0-9_-]+$/.test(v.task ?? ""), "需要明确的本宿主 --context-key 和完整 --task");
  const existing = mode === "cancel" || (mode === "resume" && !v.current);
  requireThat(v.run === undefined ? !existing :
    ["resume", "cancel", "status"].includes(mode) && /^[A-Za-z0-9_-]{10,80}$/.test(v.run),
  "取消及按任务引用恢复需要原 --run，可用 status 找回运行号");
  const base = { host, mode, key, taskRef: v.task, run: v.run, root };
  if (mode === "status" || mode === "cancel") return base;
  base.rounds = limit(v.rounds, mode === "resume" ? undefined : 6, maxRounds);
  base.steps = limit(v.steps, 110, 110);
  if (mode === "resume" && !v.file.length) {
    requireThat(!v.read.length && !v["test-file"].length && !closeFlags.some(k => v[k]),
      "简写接续不能覆盖文件或权限。请省略范围或完整提供原参数");
    return { ...base, shorthand: { verify: v.verify, assertion: v.assertion } };
  }
  return complete(base, v);
}

// 不记录命令、断言、成功行或模型内容。profile 只有路径与内容指纹。
export function selection(scope) {
  const { branch, writable, tests, context, grants, profile } = scope;
  return { branch, writable, tests, context, grants, profile,
    needsMarker: Boolean(scope.assertion && !scope.profileAssertion) };
}

export function resumeOptions(opts, selected) {
  if (!opts.shorthand) return opts;
  requireThat(selected, "旧检查点请完整提供原文件、验证命令、权限与 --run");
  const { writable, tests, context, grants, profile } = selected;
  const { shorthand, ...base } = opts;
  const verify = shorthand.verify ?? (profile && "@" + profile.name);
  requireThat(verify && (!selected.needsMarker || shorthand.assertion),
    "请补充原" + (profile ? "" : " --verify") + (selected.needsMarker ? " --assertion" : "") +
    "。检查点不保存命令和断言");
  return complete(base, { file: writable.slice(0, writable.length - tests.length), "test-file": tests,
    read: context, verify, assertion: shorthand.assertion,
    ...Object.fromEntries(closeFlags.map(k => [k, grants.includes(k)])) });
}
