// 只有显式调用的前台命令会加载此模块。授权与执行均不依赖消息内容或观察回执。
import { parseArgs } from "node:util";
import { existsSync, readFileSync, realpathSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { bridge, consent, digest, requireThat } from "./goal-control.mjs";
import { cleanTarget, git, materials, safePath, snapshot, work } from "./goal-work.mjs";

const text = { type: "string" };
const flag = { type: "boolean" };
const list = { type: "string", multiple: true, default: [] };
function limit(value, initial, max) {
  if (value === undefined) return initial;
  requireThat(/^[1-9][0-9]*$/.test(value) && Number(value) <= max, "无效的执行上限");
  return Number(value);
}
export function options(host, argv) {
  const [mode, ...args] = argv;
  const { values: v } = parseArgs({ args, options: {
    "context-key": text, task: text, run: text, file: list, read: list, verify: text,
    commit: flag, finish: flag, archive: flag, steps: text, rounds: text, "test-file": list, assertion: text,
  } });
  const key = v["context-key"];
  requireThat(["preview", "run", "status", "cancel", "resume"].includes(mode) &&
    key?.startsWith(host + "_") && /^[A-Za-z0-9_.-]+$/.test(key) &&
    /^\.specrune\/tasks\/[A-Za-z0-9_-]+$/.test(v.task ?? ""), "需要明确的本宿主 --context-key 和完整 --task");
  const existing = ["resume", "cancel", "status"].includes(mode);
  requireThat(existing ? /^[A-Za-z0-9_-]{10,80}$/.test(v.run ?? "") : !v.run, "恢复、查询或取消需要原 --run");
  const base = { host, mode, key, taskRef: v.task, run: v.run, root: realpathSync(".") };
  if (mode === "status" || mode === "cancel") return base;
  const tests = v["test-file"];
  const names = [...v.file, ...tests, ...v.read];
  if (v.assertion !== undefined) {
    requireThat(v.assertion.trim() && !/[\x00-\x1f\x7f]/.test(v.assertion), "请输入预期失败断言的单行标识");
  }
  names.forEach(safePath);
  requireThat(v.file.length && new Set(names.map(p => p.toLowerCase())).size === names.length,
    "需要 --file，文件不能重复");
  const verify = JSON.parse(v.verify ?? "null");
  requireThat(Array.isArray(verify) && verify.length && verify.every(x => typeof x === "string" && x && !x.includes("\0")),
    "请用 --verify 指定受信的本地验证命令及参数 JSON 数组");
  requireThat(!v.archive || v.finish, "归档也需要 --finish");
  const grants = tests.length ? ["test", "implement", "review", "fix"] : ["implement", "review", "fix"];
  for (const action of ["commit", "finish", "archive"]) if (v[action]) grants.push(action);
  return { ...base, writable: [...v.file, ...tests], tests, assertion: v.assertion, context: v.read, verify, grants,
    rounds: limit(v.rounds, 6, 50), steps: limit(v.steps, 110, 110) };
}

function preflight(opts, api, state, starting = false) {
  const { root, key, taskRef, grants } = opts;
  // 上一次应用已成功，只有 confirm 未提交。原任务可能已经完成或归档。
  // 只检查留存结果，由守卫在 confirm 内验证原身份、绑定、账本和归档目录。
  if (state.pending) return snapshot(opts);
  const binding = api.cli("task", "current");
  requireThat(binding.contextKey === key && binding.taskRef === taskRef && !binding.stale &&
    binding.status === (state.next === "archive" ? "completed" : "in_progress"), "当前会话未绑定目标任务");
  const meta = JSON.parse(readFileSync(join(root, taskRef, "task.json")));
  requireThat(meta.branch && meta.branch !== meta.base_branch && !meta.children?.length, "需要已批准的叶任务和独立工作分支");
  requireThat(opts.branch === meta.branch, "任务与当前分支不匹配");
  const config = join(root, ".specrune/config.yaml");
  if (grants.includes("finish") && existsSync(config)) {
    const active = readFileSync(config, "utf8").split("\n").filter(x => !/^\s*#/.test(x));
    requireThat(!active.some(x => x.includes("hooks")), "配置含项目钩子，请手动收尾");
  }
  requireThat(!existsSync(join(root, ".specrune-disabled")), "项目已停用");
  if (grants.includes("commit")) {
    const hooks = git("rev-parse", "--git-path", "hooks");
    for (const hook of ["pre-commit", "prepare-commit-msg", "commit-msg", "post-commit", "reference-transaction", "post-index-change"]) {
      requireThat(!existsSync(join(hooks, hook)), "检测到 Git 钩子 " + hook + "，请手动提交");
    }
  }
  for (const path of opts.writable) {
    let trackedOrVisible = false;
    try { git("check-ignore", "--quiet", "--", path); }
    catch (error) { trackedOrVisible = error.status === 1; }
    requireThat(trackedOrVisible, "目标被 Git 忽略或无法检查 " + path);
    const indexed = git("ls-files", "-v", "-z", "--", path);
    requireThat(!indexed || indexed === "H " + path + "\0", "索引标记或路径不符合要求 " + path);
    if (starting) requireThat(cleanTarget(root, path), "文件与 HEAD 不符 " + path);
  }
  if (starting) {
    requireThat(!git("status", "--porcelain", "--untracked-files=all", "--", ...opts.writable),
      "授权文件已有未提交的修改");
  }
  return snapshot(opts);
}

function expect(d, reason, run) {
  requireThat(d.reason === reason && (!run || d.run === run), "守卫停止 " + d.reason);
  if (reason !== "consent") {
    requireThat(/^[A-Za-z0-9_-]{10,80}$/.test(d.run) && Number.isSafeInteger(d.revision) && d.revision > 0,
      "缺少运行身份");
  }
  return d;
}

// 仅保存许可摘要、文件指纹和问题编号。检查点不能单独授权，不保存模型内容或验证日志。
// 原子独占创建，每次 confirm 前落盘下一版检查点，应答丢失时不重发动作。
function checkpoint(state, signature, data) {
  const file = join(".specrune/.runtime", "goal-host-" + state.run + "-" + state.revision + ".json");
  if (data) {
    writeFileSync(file, JSON.stringify({ signature, data, checksum: digest([signature, data]) }), { flag: "wx", mode: 0o600 });
    return data;
  }
  requireThat(existsSync(file), "缺少已完成检查点，请核实待确认操作，禁止重发");
  const saved = JSON.parse(readFileSync(file));
  requireThat(saved.signature === signature && saved.checksum === digest([signature, saved.data]),
    "检查点损坏或恢复参数不一致");
  return saved.data;
}

function ledgerDigest(taskRef) {
  const file = join(taskRef, "review.md");
  return digest(existsSync(file) ? readFileSync(file, "utf8") : null);
}

function report(d) {
  const { reason, run, revision, next, pending, operation, round } = d;
  console.log(JSON.stringify({ reason, run, revision, next, pending, operation, round }));
}

async function drive(adapter, opts) {
  const { root, key, taskRef, mode, grants } = opts;
  const api = bridge(adapter.binary || process.env.SPECRUNE_BIN || "specrune", root, key, taskRef);
  const { guard } = api;
  let run = opts.run;
  if (mode === "cancel") {
    const result = guard("revoke", { run });
    report(result);
    requireThat(result.run === run && ["revoked", "done"].includes(result.reason), "撤权未确认");
    return;
  }
  let state = guard("inspect", { run });
  if (mode === "status") {
    requireThat(state.run === run, "无法确认原运行 " + state.reason);
    return report(state);
  }
  expect(state, run ? "active" : "consent", run);
  requireThat(!grants.includes("finish") || api.capabilities.goalBoundWrites === 1,
    "当前 CLI 不支持锁内核对收尾操作，请改用手动流程");
  opts.branch = git("symbolic-ref", "--short", "HEAD");
  const initial = preflight(opts, api, state, !run);
  const scope = { root, host: opts.host, key, taskRef, branch: opts.branch, grants, rounds: opts.rounds,
    writable: opts.writable, tests: opts.tests, assertion: opts.assertion, context: opts.context, verify: opts.verify };
  requireThat(state.next !== "test" || (opts.tests.length && opts.assertion), "TDD 需要 --test-file 和 --assertion");
  requireThat(run || state.next === "test" || !opts.tests.length, "只有 TDD 模板允许 --test-file");
  const signature = digest(scope);
  const contexts = state.pending === "archive" ? null : materials(api, opts);
  const summary = { ...scope, materials: contexts?.paths, run, confirmOnly: state.pending, next: state.next, steps: opts.steps, scope: state.scope, initial,
    notice: "将任务上下文、所选文件和验证输出发送给宿主配置的模型。允许执行验证命令及其加载的代码。请仅在受信项目和独立工作树使用，先停止其他驱动。" };
  if (mode === "preview") return console.log(JSON.stringify(summary, null, 2));
  const saved = state.pending ? { run, revision: state.revision + 1 } : state;
  const record = run ? checkpoint(saved, signature) : { snapshot: initial, materials: digest(contexts), open: { ids: [], count: 0 } };
  requireThat(!contexts || record.materials === digest(contexts), "派发材料已改变");
  if (state.pending) {
    const completed = record.completed;
    requireThat(completed?.operation === state.operation && completed.action === state.pending &&
      completed.step === state.step && completed.revision === state.revision, "没有本次操作的完成依据，禁止重发");
  }
  requireThat(digest(record.snapshot) === digest(initial), "工作树或文件已改变");
  await consent(summary);
  requireThat(digest(preflight(opts, api, state, !run)) === digest(initial), "确认期间文件已改变");
  if (!run) {
    requireThat(state.scope, "缺少授权范围");
    state = expect(guard("authorize", { scope: state.scope, grants }), "authorized");
    run = state.run;
    checkpoint(state, signature, record);
  } else if (state.pending) {
    requireThat(!record.ledger || record.ledger === ledgerDigest(taskRef), "检查点后的评审记录有变动");
    state = expect(guard("confirm", { run, ...record.completed }), "confirmed", run);
  }
  report(state);
  let stopped = false;
  function cancel() {
    stopped = true;
    try { report(guard("revoke", { run })); } catch { console.error("撤权结果未知，请按原运行号核实"); }
  }
  process.once("SIGINT", cancel);
  process.once("SIGTERM", cancel);
  try {
    for (let i = 0; i < opts.steps && state.next !== "done"; i++) {
      requireThat(!stopped, "已停止");
      if (!grants.includes(state.next)) {
        report(expect(guard("revoke", { run }), "revoked", run));
        return;
      }
      if (state.next === "fix" && state.round >= opts.rounds) {
        throw new Error("已达评审轮次上限，保留问题和账本，请手动核实");
      }
      const action = state.next;
      const step = state.step;
      const revision = state.revision;
      requireThat(step && digest(preflight(opts, api, state)) === digest(record.snapshot), "步骤间工作树已改变");
      state = expect(guard("begin", { run, revision, action, step }), "reserved", run);
      requireThat(state.allow && state.pending === action && state.step === step && state.revision === revision + 1 &&
        /^[0-9a-f]{32}$/.test(state.operation), "没有有效的单次执行许可");
      report(state);
      const { operation } = state;
      function current() {
        requireThat(!stopped, "已停止");
        const d = expect(guard("inspect", { run }), "active", run);
        requireThat(d.revision === state.revision && d.operation === operation && d.pending === action &&
          d.step === step && git("symbolic-ref", "--short", "HEAD") === opts.branch, "运行或分支已改变");
        if (action === "archive") {
          const bound = api.cli("task", "current");
          requireThat(bound.contextKey === key && bound.taskRef === taskRef && bound.status === "completed", "归档目标已改变");
        }
      }
      current();
      const result = await work(adapter, opts, api, state, record, current, contexts);
      requireThat(!stopped, "已停止");
      const after = snapshot(opts);
      requireThat(after.data === record.snapshot.data && digest(after.modes) === digest(record.snapshot.modes), "已检查文件改变");
      requireThat(after.head === (action === "commit" ? record.commit : record.snapshot.head), "HEAD 已改变");
      record.snapshot = after;
      const evidence = result ? digest([operation, result]).slice(0, 32) : undefined;
      record.completed = { revision: state.revision, action, step, operation, evidence };
      record.ledger = action === "archive" ? undefined : ledgerDigest(taskRef);
      checkpoint({ run, revision: state.revision + 1 }, signature, record);
      state = expect(guard("confirm", { run, ...record.completed }), "confirmed", run);
      report(state);
    }
  } finally {
    process.removeListener("SIGINT", cancel);
    process.removeListener("SIGTERM", cancel);
  }
}

export async function runGoal(adapter) {
  try {
    const args = process.argv.slice(2);
    if (!args.length || ["--help", "-h"].includes(args[0])) {
      console.log("specrune-" + adapter.host + "-goal preview|run|resume|status|cancel --context-key KEY --task REF " +
        "[--run ID] [--file PATH ...] [--read PATH ...] [--verify '[\"node\",\"test.mjs\"]'] " +
        "[--assertion TEXT] [--test-file PATH ...] [--rounds N] [--steps N] [--commit] [--finish] [--archive]\n" +
        "preview 首次建立共享守卫记录，不能与 Codex 专用守卫共用工作树。run/resume 需用户终端确认。");
      return;
    }
    requireThat(process.platform !== "win32", "当前宿主驱动需要 POSIX 进程组，Windows 请使用手动流程");
    for (const name of ["GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_COMMON_DIR", "GIT_OBJECT_DIRECTORY"]) {
      requireThat(!process.env[name], "请先清除 Git 路由变量 " + name);
    }
    await drive(adapter, options(adapter.host, args));
  } catch (error) {
    console.error("SpecRune Goal 停止", error.message.split("\n")[0]);
    process.exitCode = 1;
  }
}
