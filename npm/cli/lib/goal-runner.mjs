// 只有显式调用的前台命令会加载此模块。授权与执行均不依赖消息内容或观察回执。
import { existsSync, readFileSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { bridge, consent, digest, GuardTimeout, InvalidProposal, requireThat } from "./goal-control.mjs";
import { cleanTarget, closing, confirmDeliverables, deliveryContext, git, materials, snapshot, work } from "./goal-work.mjs";
import { checkProfile, configuration, limit, maxRounds, options, resumeOptions, selection } from "./goal-plan.mjs";

export { options };
const exhausted = `已达 ${maxRounds} 轮评审上限，保留未结问题和账本。请查看 review.md 并人工核查`;
const noAssertion = "验证返回 1，未能确认可用的失败断言行。文件已保留，请人工核查验证输出和工作树";
const cannotMatch = record => record?.lastCheck?.code === 1 && !record.failure && !record.needsAssertion;
const endpoint = grants => grants.findLast(g => g === "review" || closing(g));

function readyChild(api, parent, taskRef) {
  const family = api.cli("task", "next", ".specrune/tasks/" + parent);
  requireThat(family.parent === parent && !family.warnings?.length &&
    family.ready?.some(child => child.ref === taskRef.split("/").pop() && child.status === "in_progress"),
    "父任务或依赖未就绪，请先查看 specrune task next --json");
}

function preflight(opts, api, state, starting = false) {
  const { root, key, taskRef, grants } = opts;
  checkProfile(root, opts.profile);
  // 上一次应用已成功，只有 confirm 未提交。原任务可能已经完成或归档。
  // 只检查留存结果，由守卫在 confirm 内验证原身份、绑定、账本和归档目录。
  if (state.pending) return snapshot(opts);
  const binding = api.cli("task", "current");
  requireThat(binding.contextKey === key && binding.source === "session:" + key && binding.taskRef === taskRef && !binding.stale &&
    binding.status === (state.next === "archive" ? "completed" : "in_progress"), "当前会话未绑定目标任务");
  const meta = JSON.parse(readFileSync(join(root, taskRef, "task.json")));
  requireThat(meta.branch && meta.branch !== meta.base_branch && !meta.children?.length, "需要已批准的叶任务和独立工作分支");
  requireThat(opts.branch === meta.branch, "任务与当前分支不匹配");
  if (state.next !== "archive" && (meta.parent || meta.depends_on?.length)) {
    requireThat(/^[A-Za-z0-9_-]+$/.test(meta.parent || ""), "无法核实父任务");
    opts.parent = meta.parent;
    readyChild(api, opts.parent, taskRef);
  }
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

const guardHints = {
  legacy: "检测到 Codex 原生 Goal 或 Persistent 记录，请沿用原会话。切换驱动需使用独立工作树",
  busy: "工作树正忙，请稍后用 status 核对原运行，不要启动第二个驱动",
  ledger: "请核对已有的 review.md，保留评审记录。已有运行请用 status 查询，否则手动继续",
  plan: "请核对本地 PRD、配置和内置 native 或 tdd 模板。自定义流程请手动继续",
  identity: "请核对工作树、原会话键、任务引用及运行号。查询时可省略 --run",
  binding: "请在原会话用 specrune task current --json 核对已激活的任务",
  changed: "原绑定、计划或评审记录已变化，请先核对任务和工作树",
  pending: "原操作尚未确认，用 status 核对结果，不能重做",
  stale: "运行进度已经变化，请用 status 重新核对，不能沿用旧进度",
  corrupt: "守卫记录无法读取，请保留现场并核对备份，不要删除或覆盖记录",
  storage: "无法保存守卫记录，请检查存储空间和权限，再用 status 核对结果",
  unresolved: "上次操作结果未明，请核对原任务文件、Git 和评审记录，不要重发操作",
  done: "已完成授权范围，用 status 查看结果",
  revoked: "运行已撤权，请核实在途操作并保留现场",
};

function guardMessage(reason) {
  return Object.hasOwn(guardHints, reason) ? reason + " " + guardHints[reason] : "请用 status 核对原运行 " + reason;
}

function expect(d, reason, run) {
  requireThat(d.reason === reason && (!run || d.run === run), guardMessage(d.reason));
  if (reason !== "consent") {
    requireThat(typeof d.run === "string" && /^[A-Za-z0-9_-]{10,80}$/.test(d.run) && Number.isSafeInteger(d.revision) && d.revision > 0,
      "缺少运行身份");
  }
  return d;
}

// 宿主检查点不能独立授权。恢复备份时还要核对内容里的运行号和修订号。
// 用下一修订号独占创建，确认应答丢失时只补交同一份结果。
function checkpointFile({ run, revision, pending }) {
  const target = revision + (pending ? 1 : 0);
  const file = join(".specrune/.runtime", "goal-host-" + run + "-" + target + ".json");
  return { file, run, revision: target };
}

// 防止旧驱动在复审前接管新运行，按旧规则漏验已确认的交付文件。
const checkpointVersion = "v4:";
const checkpointPrefixes = [checkpointVersion, "v3:", "v2:"];
export function saveCheckpoint(state, scope, data) {
  const { file, run, revision } = checkpointFile(state);
  // 补断言未能复现原失败时，仍按最初的无标识范围保存。
  const approved = data.needsAssertion ? { ...scope, assertion: undefined } : scope;
  const signature = checkpointVersion + digest(approved);
  data.rounds = scope.rounds;
  if (scope.branch && scope.tests && scope.context) data.selection = selection(approved);
  const checksum = digest([run, revision, signature, data]);
  writeFileSync(file, JSON.stringify({ run, revision, signature, data, checksum }), { flag: "wx", mode: 0o600 });
}

export function readCheckpoint(state) {
  const { file, run, revision } = checkpointFile(state);
  requireThat(existsSync(file), "缺少已完成检查点，请核实待确认操作，禁止重发");
  const saved = JSON.parse(readFileSync(file));
  const { signature, data, checksum } = saved ?? {};
  requireThat(typeof signature === "string" && data, "检查点损坏");
  const versioned = checkpointPrefixes.find(prefix => signature.startsWith(prefix));
  const hash = versioned ? signature.slice(versioned.length) : signature;
  requireThat(/^[0-9a-f]{64}$/.test(hash), "无法识别检查点签名");
  if (versioned) {
    requireThat(saved.run === run && saved.revision === revision, "检查点与运行或修订不一致");
  }
  requireThat(checksum === digest(versioned ? [run, revision, signature, data] : [signature, data]), "检查点损坏");
  // 旧格式只能从完成步骤核对修订。首次授权尚未执行步骤，此后每次确认或暂停都推进一版。
  const completed = data.completed;
  requireThat(revision === 1 ? completed === undefined : completed?.revision === revision - 1,
    "检查点与步骤修订不一致");
  if (state.pending) {
    requireThat(completed?.operation === state.operation && completed.action === state.pending &&
      completed.step === state.step, "没有本次操作的完成依据，禁止重发");
  }
  return saved;
}

export function restore(state, saved, scope) {
  const rounds = saved.data?.rounds;
  const extending = !state.pending && state.next === "fix" && Number.isSafeInteger(rounds) &&
    state.round >= rounds && scope.rounds > rounds;
  const prior = saved.data?.needsAssertion ? { ...scope, assertion: undefined } : scope;
  const hash = digest(extending ? { ...prior, rounds } : prior);
  requireThat(saved.signature === hash || checkpointPrefixes.some(prefix => saved.signature === prefix + hash),
    "恢复参数不一致，请核对原文件、验证命令、权限和 --rounds");
  return saved.data;
}

function ledgerDigest(taskRef) {
  const file = join(taskRef, "review.md");
  return digest(existsSync(file) ? readFileSync(file, "utf8") : null);
}

function needsReviewEvidence(state, record) {
  // 已经执行的收尾只补确认。待确认的绿灯可能就是授权终点，必须在确认前核实。
  if (state.pending) return state.pending === "review" && !record.paused && !record.open.ids.length;
  return closing(state.next);
}

export function checkResumeReview(state, opts, contexts, record) {
  const verify = needsReviewEvidence(state, record);
  if (state.pending && !verify) return closing(state.next);
  if (contexts.deliveryError) throw contexts.deliveryError;
  const missing = Object.values(contexts.deliverables).flat().find(path => !opts.writable.includes(path));
  requireThat(!missing, "原授权范围不含交付文件 " + JSON.stringify(missing) + "，请保留现场并人工核查");
  if (!verify) return false;
  requireThat(!contexts.criteria.length || record.verified,
    "旧运行缺少逐项验收证据，请核实评审账本并手动收尾");
  requireThat(!Object.keys(contexts.deliverables).length || record.requirements,
    "缺少原逐项交付依据，请保留现场并人工核查 review.md 和交付文件");
  confirmDeliverables(opts, contexts, record);
  return true;
}

function requiredFlags(record, recovery) {
  if (!record?.selection || recovery === "inspect") return;
  return [
    ...(!record.selection.profile ? ["--verify"] : []),
    ...(record.selection.needsMarker || record.needsAssertion ? ["--assertion"] : []),
    ...(recovery === "extend-rounds" ? ["--rounds"] : []),
  ];
}

export function resumeHint({ pending, run }, record, opts) {
  const flags = requiredFlags(record);
  if (pending === "archive") {
    const command = `specrune-${opts.host}-goal resume --task ${opts.taskRef} --context-key ${opts.key} --run ${run}`;
    const extra = !flags ? "请在命令后补充完整原参数" :
      flags.length ? "请在命令后补充原参数及对应值 " + flags.join(" ") : "";
    return ["归档后请用原任务和身份核实", command, extra].filter(Boolean).join("\n");
  }
  if (flags) return "原绑定可用 resume --current" + (flags.length ? "。请补充原参数 " + flags.join(" ") : "");
}

function report(d, record, recovery, opts, compatibilityIssue) {
  const { reason, run, revision, next, step, pending, operation, round } = d;
  // status 展示进度，恢复时只报告新确认的步骤，复验不能冒充第二轮评审。
  const checking = record?.completed?.action === "recheck";
  const last = checking || record?.paused ? record.lastAction : record?.completed?.action;
  const showProgress = reason === "done" || (reason === "active" && recovery && !pending);
  const completed = showProgress || (reason === "confirmed" && !checking) ? last : undefined;
  const rechecked = (showProgress && recovery !== "inspect") || (checking && reason === "confirmed")
    ? record?.recheck?.passed : undefined;
  const missing = record?.retryChecks?.missing ?? record?.recheck?.missing;
  let verdict;
  if (completed === "review") {
    if (next === "fix") verdict = "red";
    else if (rechecked !== false && recovery !== "inspect") verdict = "green";
  }
  const skipped = completed === "commit" && !record.commit ? "unchanged" : undefined;
  console.log(JSON.stringify({ reason, run, revision, next, step, pending, operation, round, completed, verdict, skipped,
    recovery, compatibilityIssue, rounds: record?.rounds, rechecked, missingChecks: missing?.length ? missing : undefined,
    requiredFlags: recovery && requiredFlags(record, recovery) }));
  if (!process.stderr.isTTY) return;
  if (reason === "reserved") console.error("执行", step, pending, pending === "review" ? "第 " + ((round || 0) + 1) + " 轮" : "");
  if (rechecked === false) console.error("恢复复验未通过，尚未执行", next);
  if (missing?.length) console.error("缺少成功行", missing.join(", "));
  if (verdict) console.error("独立复审第 " + round + " 轮", verdict);
  if (skipped) console.error("已有内容符合要求，未创建空提交");
  if (next === "done" && completed) {
    console.error("已完成授权范围，终点", completed);
    if (completed !== "archive") console.error("本次授权已结束。其余步骤请核对结果后按项目流程手动处理");
  }
  if (reason === "idle") console.error("当前绑定没有共享运行");
  if (reason === "changed") console.error("原绑定或计划已变化，请保留现场并核对原任务");
  if (reason === "revoked") console.error(pending ? "已撤权，仍有待核实的操作" : "已撤权");
  if (recovery) {
    console.error(compatibilityIssue ?? recoveryMessage(recovery, record, d), "运行号", run);
    const usage = recovery !== "inspect" && resumeHint(d, record, opts);
    if (usage) console.error(usage);
  }
}

function recoveryMessage(hint, record, { next, pending, round }) {
  return {
    resume: !record?.selection ? "旧检查点请用完整原参数核对恢复条件。若缺少交付文件依据，请人工核查" : "核对原文件、验证命令和权限后可恢复",
    reconcile: "有待确认结果，恢复时先核对检查点，不重发原操作",
    "add-assertion": "首次验证失败。确认输出后用 resume 补充 --assertion，已保存的修改不会重做",
    "retry-checks": "尚未派发复审。请核实验证环境和成功行，恢复后须连续验证通过两次",
    recheck: "请核实原验证环境。再次恢复将先重跑原验证",
    inspect: cannotMatch(record) ? noAssertion :
      record && !record.selection && (closing(next) || pending === "review")
        ? "旧检查点未保存文件清单。请核实 review.md 和交付文件，再用完整原参数核对原范围。缺少交付依据时请人工处理" :
      next === "fix" && round >= maxRounds ? exhausted : "结果或证据不足，请先核实工作树和评审记录",
    "extend-rounds": "已达评审上限，确需继续时显式提高 --rounds",
  }[hint];
}

// 评审可引用可写、测试和只读文件。旧 CLI 可能写入后才发现无法解析账本。
function incompatibility({ next, pending }, { writable = [], context = [], grants = [next] } = {}, capabilities) {
  if (pending || next === "done") return;
  if (capabilities.goalInput !== 1) return "当前 CLI 不支持统一验收解析 (goalInput=1)，请升级 CLI 或走手动流程";
  if (!closing(next) && capabilities.goalReviewPaths !== 1 &&
      [...writable, ...context].some(path => path.includes(" "))) {
    return "当前 CLI 未声明支持带空格的评审路径 (goalReviewPaths=1)，请升级 CLI 或手动处理";
  }
  if ((grants.includes("finish") || next === "archive") && capabilities.goalBoundWrites !== 1) {
    return "当前 CLI 不支持锁内核对收尾操作，请升级 CLI 或手动收尾";
  }
  if (grants.some(closing) && capabilities.goalRecheck !== 1) {
    return "自动收尾需要支持独占复验的 CLI (goalRecheck=1)，请升级 CLI 或仅授权到复审后手动收尾";
  }
}

function checkCapabilities(state, opts, capabilities) {
  requireThat(capabilities.goalWorkflow === 1, "当前 CLI 不支持无占用预览与接续，请升级或走手动流程");
  const issue = incompatibility(state, opts, capabilities);
  requireThat(!issue, issue);
}

function checkedStatus(state, opts, api) {
  if (state.reason === "active") expect(state, "active", opts.run);
  else if (state.reason !== "done") return {};
  let record;
  try { record = readCheckpoint(state).data; } catch { /* 即使宿主检查点损坏也应能查询和撤权 */ }
  let hint = recovery(state, record);
  let issue;
  if (hint && hint !== "inspect") {
    try {
      const selected = record.selection;
      issue = incompatibility(state, selected, api.capabilities);
      const plan = selected?.profile && configuration(opts.root, selected.profile.name);
      if (selected && (plan?.profile.digest !== selected.profile?.digest ||
        digest(snapshot({ ...selected, root: opts.root })) !== digest(record.snapshot))) hint = "inspect";
      if (hint !== "inspect" && ((!state.pending && selected) || needsReviewEvidence(state, record))) {
        const scope = { root: opts.root, taskRef: opts.taskRef, writable: selected?.writable ?? [],
          checks: plan?.checks, declared: plan?.deliverables };
        const contexts = deliveryContext(api, scope, state);
        // 没有原文件范围时，无法区分普通词和无扩展名路径。留待接续时用完整原参数核对。
        if (!selected && contexts.criteria.length) hint = "inspect";
        else checkResumeReview(state, scope, contexts, record);
      }
    } catch { hint = "inspect"; }
  }
  return { record, hint: issue ? "inspect" : hint, issue };
}

// 核对只用于 stderr 提示。没有拿到许可就不能执行，也不能把查询结果当成确认回执。
function timeoutHint(api, opts, { command, request, previous }) {
  const inspect = "请保留现场并人工核查，勿重发操作";
  const { run, revision, action, operation, step } = request;
  if (command === "authorize") return "未取得运行号。" + inspect;
  if (!run || command === "status") return inspect;
  try {
    const state = api.guard("status", { run });
    if (state.run !== run || !Number.isSafeInteger(state.revision) || state.revision <= 0) return inspect;
    const { round = 0 } = state;
    if (!Number.isSafeInteger(round) || round < 0 || round > maxRounds) return inspect;
    if (command === "revoke" && state.reason === "revoked" && state.next === "revoked") return guardHints.revoked;
    // 未收到 begin 的首次许可时，无法凭待确认状态判断操作结果。
    if (!previous || previous.run !== run || previous.revision !== revision || previous.pending !== action ||
        previous.operation !== operation || previous.step !== step) return inspect;
    const pending = state.pending === action && state.operation === operation && state.revision === revision;
    const advanced = state.pending === undefined && state.operation === undefined && state.revision === revision + 1;
    if (!pending && !advanced) return inspect;
    const { round: prior = 0 } = previous;
    const confirmed = advanced && command === "confirm";
    if (!Number.isSafeInteger(prior) || prior < 0 || round !== prior + Number(confirmed && action === "review")) return inspect;
    if (state.reason === "active") {
      // 跨步骤后的新编号只能由核心解释，原许可没有独立依据核实它。
      if (confirmed && action !== "recheck") return "请用 status 人工核查新步骤和工作树，保留现场，勿重发操作";
      if (state.step !== step || state.next !== previous.next ||
          (action === "recheck" ? !closing(state.next) : state.next !== action)) return inspect;
    }
    const { record, hint, issue } = checkedStatus(state, opts, api);
    const grants = record?.selection?.grants;
    if (!Array.isArray(grants) || record.completed?.operation !== operation || record.completed.action !== action ||
        record.completed.step !== step || record.paused !== (command === "pause")) return inspect;
    if (state.reason === "done" && state.next === "done" && state.step === undefined && confirmed &&
        round > 0 && action === endpoint(grants) && !record.open.ids.length) {
      return "已完成授权范围，请核对结果，不要重复提交或归档";
    }
    if (!hint || !grants.includes(state.next) || hint === "inspect") return issue ?? inspect;
    return recoveryMessage(hint, record, state) + "（" + hint + "）";
  } catch { return inspect; }
}

export function recovery(state, record) {
  if (state.reason !== "active") return;
  if (!record) return "inspect";
  if (state.pending) return "reconcile";
  if (cannotMatch(record)) return "inspect";
  if (record.needsAssertion) return "add-assertion";
  if (record.retryChecks) return "retry-checks";
  if (record.recheck?.passed === false) return "recheck";
  if (state.next === "fix" && (!record.failure || state.round >= maxRounds)) return "inspect";
  if (state.next === "fix" && state.round >= record.rounds) return "extend-rounds";
  return "resume";
}

function revoke(api, run) {
  const result = api.guard("revoke", { run });
  report(result);
  requireThat(result.run === run && ["revoked", "done"].includes(result.reason), "撤权未确认");
  if (result.pending && !["archive", "recheck"].includes(result.pending)) {
    api.observe({ kind: "end", operation: result.operation, outcome: "revoked" });
  }
}

function observeResult(api, { paused, completed }) {
  if (!["archive", "recheck"].includes(completed.action)) {
    api.observe({ kind: "end", operation: completed.operation, outcome: paused ? "failed" : "succeeded" });
  }
}

function acknowledge(api, previous, record) {
  const { run } = previous;
  const { paused, completed } = record;
  const command = paused ? "pause" : "confirm";
  let decision;
  try {
    decision = api.guard(command, { run, ...completed, stopAtLimit: paused ? undefined : true });
  } catch (error) {
    if (error instanceof GuardTimeout) {
      error.previous = previous;
      throw error;
    }
    // 许可终点没有下一次 resume。只在守卫已明确确认同一运行的下一修订为 done 时补回执。
    // 保留原错误，不据观察继续调度或重试 confirm。
    if (!paused && ["review", "commit", "finish"].includes(completed.action)) {
      try {
        const latest = api.guard("status", { run });
        if (latest.run === run && latest.reason === "done" && latest.next === "done" &&
          !latest.pending && latest.revision === completed.revision + 1) observeResult(api, record);
      } catch { /* 结果不明时保留缺口 */ }
    }
    throw error;
  }
  const state = expect(decision, paused ? "paused" : "confirmed", run);
  observeResult(api, record);
  return state;
}

async function drive(adapter, opts, api) {
  const { root, key, taskRef, mode } = opts;
  const { guard } = api;
  let run = opts.run;
  if (mode === "cancel") return revoke(api, run);
  requireThat(api.capabilities.goalWorkflow === 1, "当前 CLI 不支持无占用预览与接续，请升级或走手动流程");
  let state = mode === "resume" || mode === "status" ? guard("status", { run }) : guard("preview");
  if (mode === "status") {
    requireThat((!run && state.reason === "idle") || (state.run && (!run || state.run === run)),
      guardMessage(state.reason));
    const { record, hint, issue } = checkedStatus(state, opts, api);
    return report(state, record, hint, opts, issue);
  }
  expect(state, mode === "resume" ? "active" : "consent", run);
  if (mode === "resume") run = state.run;
  const saved = run ? readCheckpoint(state) : null;
  if (!state.pending) requireThat(!cannotMatch(saved?.data), noAssertion);
  opts = resumeOptions(opts, saved?.data.selection);
  const { grants } = opts;
  checkCapabilities(state, opts, api.capabilities);
  opts.branch = git("symbolic-ref", "--short", "HEAD");
  opts.rounds ??= limit(saved?.data.rounds, 6, maxRounds);
  const initial = preflight(opts, api, state, !run);
  const scope = { root, host: opts.host, key, taskRef, branch: opts.branch, grants, rounds: opts.rounds,
    writable: opts.writable, tests: opts.tests, assertion: opts.assertion, context: opts.context, verify: opts.verify,
    ...(opts.profile && { profile: opts.profile, profileAssertion: opts.profileAssertion }) };
  requireThat(state.next !== "test" || (opts.tests.length && opts.assertion), "TDD 需要 --test-file 和 --assertion");
  requireThat(run || state.next === "test" || !opts.tests.length, "只有 TDD 模板允许 --test-file");
  const contexts = state.pending === "archive" ? null : materials(api, opts, state);
  // 旧检查点的材料指纹只包含这三项。验收项直接来自守卫已固定的 PRD。
  const materialDigest = contexts && digest({ implement: contexts.implement, check: contexts.check, paths: contexts.paths });
  const record = run ? restore(state, saved, scope) : {
    snapshot: initial, materials: materialDigest, open: { ids: [], count: 0 },
  };
  requireThat(!contexts || record.materials === materialDigest, "派发材料已改变");
  requireThat(digest(record.snapshot) === digest(initial), "工作树或文件已改变");
  const pastReview = checkResumeReview(state, opts, contexts, record);
  const summary = { ...scope, materials: contexts?.paths, criteria: contexts?.criteria.length,
    deliverables: contexts?.deliverables, checks: opts.checks, run,
    reconcile: state.pending, next: state.next, step: state.step, steps: opts.steps,
    previousRounds: record.rounds !== opts.rounds ? record.rounds : undefined,
    endpoint: endpoint(grants), scope: state.scope, initial,
    notice: contexts?.deliveryError ? contexts.deliveryError.message + "。本次仅核实已执行的操作，不申请新许可。" :
      (contexts?.criteria.length === 0 ? "未识别到标准验收清单，独立复审将依据任务正文，无法逐项核对。请先检查 PRD。\n" : "") +
      (!opts.assertion ? "未设 --assertion。首次验证返回 1 时会保留改动，有可用失败行时可补充标识，否则请人工核查。\n" : "") +
      (record.retryChecks ? "上次验证缺少完整成功依据，继续复审前将重跑原验证两次，请确认命令可重复执行。\n" : "") +
      (run && pastReview ? "只核实已执行的操作。若要继续新的收尾步骤，将先重跑原验证，请确认命令可重复执行。\n" : "") +
      "将任务上下文、所选文件及其变更对照和验证输出发送给宿主配置的模型。允许执行验证命令及其加载的代码。请仅在受信项目和独立工作树使用，先停止其他驱动。" };
  if (mode === "preview") return console.log(JSON.stringify(summary, null, 2));
  if (!state.pending) budget(state, opts, record);
  await consent(summary);
  // 等待终端确认期间，独立安装的 CLI 可能已切换版本。
  const confirmedCapabilities = api.readCapabilities();
  checkCapabilities(state, opts, confirmedCapabilities);
  contexts?.validate();
  requireThat(digest(preflight(opts, api, state, !run)) === digest(initial), "确认期间文件已改变");
  if (!run) {
    requireThat(state.scope, "缺少预览范围");
    const consented = expect(guard("inspect", { scope: state.scope }), "consent");
    requireThat(consented.scope && consented.scope !== state.scope, "缺少授权范围");
    state = expect(guard("authorize", { scope: consented.scope, grants }), "authorized");
    run = state.run;
    saveCheckpoint(state, scope, record);
  } else if (state.pending) {
    requireThat(!record.ledger || record.ledger === ledgerDigest(taskRef), "检查点后的评审记录有变动");
    state = acknowledge(api, state, record);
  } else if (saved.signature.includes(":") && record.completed?.revision + 1 === state.revision) {
    // 守卫已确认或暂停，但应答可能丢失。仅在用户确认恢复后补同一操作的幂等回执，
    // 否则旧评审未闭合会挡住下一轮的观察。查询不写回执，未决操作只能走上面的核对。
    observeResult(api, record);
  }
  report(state, record);
  // 已发生的步骤仍可补确认。核对下一步的实际需要后，才可发出新许可。
  if (summary.reconcile && state.next !== "done") {
    checkCapabilities(state, opts, confirmedCapabilities);
    if (!closing(state.next)) checkResumeReview(state, opts, contexts, record);
  }
  let stopped = false, revokeTimeout;
  function cancel() {
    if (stopped) return;
    stopped = true;
    try { revoke(api, run); } catch (error) {
      if (error instanceof GuardTimeout) revokeTimeout = error;
      else console.error("撤权结果未知，请按原运行号核实");
    }
  }
  process.on("SIGINT", cancel);
  process.on("SIGTERM", cancel);
  try {
    // 同一进程刚复审过的结果仍然有效。恢复到收尾时，先独占复验，不能消费提交许可。
    let mustCheck = mode === "resume" && closing(state.next);
    for (let i = 0; i < opts.steps && state.next !== "done";) {
      requireThat(!stopped, "已停止");
      budget(state, opts, record);
      const { step, revision } = state;
      const action = mustCheck ? "recheck" : state.next;
      if (mustCheck) {
        checkResumeReview(state, opts, contexts, record);
      } else i++;
      contexts.validate();
      requireThat(step && digest(preflight(opts, api, state)) === digest(record.snapshot), "步骤间工作树已改变");
      state = expect(guard("begin", { run, revision, action, step }), "reserved", run);
      requireThat(state.allow && state.pending === action && state.step === step && state.revision === revision + 1 &&
        /^[0-9a-f]{32}$/.test(state.operation), "没有有效的单次执行许可");
      report(state);
      const { operation } = state;
      if (!["archive", "recheck"].includes(action)) {
        api.observe({ kind: "begin", goalRun: run, operation, action: action === "review" ? "review" : "tool", step });
      }
      function current() {
        requireThat(!stopped, "已停止");
        contexts.validate();
        checkProfile(opts.root, opts.profile);
        const d = expect(guard("status", { run }), "active", run);
        requireThat(d.revision === state.revision && d.operation === operation && d.pending === action &&
          d.step === step && git("symbolic-ref", "--short", "HEAD") === opts.branch, "运行或分支已改变");
        // 兄弟任务的状态不在本任务计划中。模型返回、验证和写入前均需再核对。
        if (opts.parent && state.next !== "archive") readyChild(api, opts.parent, taskRef);
        if (action === "archive") {
          const bound = api.cli("task", "current");
          requireThat(bound.contextKey === key && bound.taskRef === taskRef && bound.status === "completed", "归档目标已改变");
        }
      }
      current();
      let result, invalid;
      try {
        result = await work(adapter, opts, api, state, record, current, contexts);
      } catch (error) {
        if (!(error instanceof InvalidProposal)) throw error;
        current();
        invalid = error;
        result = ["not-applied", record.snapshot];
      }
      requireThat(!stopped, "已停止");
      const after = snapshot(opts);
      requireThat(after.data === record.snapshot.data && digest(after.modes) === digest(record.snapshot.modes), "已检查文件改变");
      const head = action === "commit" && record.commit ? record.commit : record.snapshot.head;
      requireThat(after.head === head, "HEAD 已改变");
      record.snapshot = after;
      const evidence = result ? digest([operation, result]).slice(0, 32) : undefined;
      if ((action === "recheck" || invalid) && !record.paused && record.completed?.action !== "recheck") {
        record.lastAction = record.completed?.action;
      }
      record.completed = { revision: state.revision, action, step, operation, evidence };
      record.paused = Boolean(invalid);
      record.ledger = action === "archive" ? undefined : ledgerDigest(taskRef);
      saveCheckpoint(state, scope, record);
      state = acknowledge(api, state, record);
      report(state, record);
      if (mustCheck) {
        mustCheck = false;
        const { passed, code, missing } = record.recheck;
        requireThat(passed, "恢复复验未通过，" + (code ? "退出码 " + code : "缺少成功行 " + missing.join(", ")) +
          "。未执行 " + state.next + "，核实后可用 resume 重跑验证");
        console.error("恢复复验通过，继续", state.next);
      }
      if (record.needsAssertion && !invalid) throw new Error("验证返回 1，文件已保留。请核实后用 resume 补充 --assertion 失败标识");
      if (record.retryChecks && !invalid) {
        throw new Error("验证未输出成功行 " + record.retryChecks.missing.join(", ") + "。文件已保留，核实后可用 resume 重新验证");
      }
      if (invalid) {
        const phase = invalid.beforeProposal ? "尚未派发复审" : "未应用提议";
        throw new Error(invalid.message + "。" + phase + "，核实后可用 resume 重新确认");
      }
    }
    if (state.next !== "done") {
      budget(state, opts, record);
      console.error("已达本次步数上限。在原绑定查看 status 后用 resume --current 接续，也可提供原参数和 --run", run);
    }
  } catch (error) {
    // 信号处理只记下超时。等在途进程退出后，再由前台统一核对撤权结果。
    throw revokeTimeout ?? error;
  } finally {
    process.removeListener("SIGINT", cancel);
    process.removeListener("SIGTERM", cancel);
  }
}

export function budget(state, opts, record) {
  requireThat(opts.grants.includes(state.next), "下一步不在授权范围内，保留现有结果");
  requireThat(!cannotMatch(record), noAssertion);
  if (record.needsAssertion) requireThat(opts.assertion, "请确认原失败后用 resume 补充 --assertion 失败标识");
  if (state.next === "fix") {
    requireThat(state.round < maxRounds, exhausted);
    requireThat(record.failure, "复审发现问题，但验证未复现失败断言。已记录红灯，请查看 review.md 并人工核查");
    requireThat(record.rounds !== undefined || state.round < opts.rounds, "旧检查点已达原评审上限，保留账本，请人工核查");
    requireThat(state.round < opts.rounds, `已达评审轮次上限，保留账本。可用原范围 resume 并显式提高 --rounds（最多 ${maxRounds}）`);
  }
}

export async function runGoal(adapter) {
  let opts, api;
  try {
    const args = process.argv.slice(2);
    if (!args.length || ["--help", "-h"].includes(args[0])) {
      const command = "specrune-" + adapter.host + "-goal";
      console.log([
        command + " preview|run|resume|status|cancel",
        "  用 --current [--context-key KEY] 读取当前绑定，或传 --context-key KEY --task REF",
        "  preview、run 需要 --file PATH 和 --verify '[\"node\",\"check.mjs\"]'，也可用 --verify @checks.json",
        '  配置示例 {"command":["node","check.mjs"],"deliverables":{"AC1":["result.txt","guide.md"]},"checks":{"AC1":"output passed"}}',
        "  预览自动整理必交文件。可用 deliverables 按验收项补充已授权文件，不能遗漏必交文件或扩大权限。",
        "  配置中的 assertion 和 checks 可选。checks 匹配验证标准输出的完整成功行。",
        "  可选 --read PATH、--assertion TEXT、--test-file PATH、--rounds N、--steps N",
        `  文件可多选。TDD 需要 --test-file 和 --assertion。默认最多 6 轮评审，范围为 1 到 ${maxRounds}。`,
        "  默认停在独立复审通过。按需添加 --commit、--finish、--archive，归档需要同时授权完成。",
        "  preview 和 status 不占用守卫。run 和 resume 需用户在终端确认，可能产生模型费用。",
        "  status 可找回运行号。resume --current 可沿用原文件和权限，按 requiredFlags 补交原参数。",
        "  用原验证配置时可省略命令。恢复到收尾前会重跑验证。显式 --task 接续和 cancel 需要 --run ID。",
        "  未设 --assertion 且首次验证返回 1 时，仅在 status 提示 add-assertion 时用 resume 补充标识。",
        "  retry-checks 要求在复审前连续验证通过两次。inspect 需要人工核实，请勿重发操作。",
        "", "先在主会话核对 specrune task current --json，再按项目和权限替换示例参数。",
        command + " preview --current --context-key KEY --file result.txt --verify '[\"node\",\"check.mjs\"]'",
        command + " status --current --context-key KEY",
        command + " resume --current --context-key KEY --verify '[\"node\",\"check.mjs\"]'",
      ].join("\n"));
      return;
    }
    requireThat(process.platform !== "win32", "当前宿主驱动需要 POSIX 进程组，Windows 请使用手动流程");
    for (const name of ["GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_COMMON_DIR", "GIT_OBJECT_DIRECTORY"]) {
      requireThat(!process.env[name], "请先清除 Git 路由变量 " + name);
    }
    const binary = adapter.binary || process.env.SPECRUNE_BIN || "specrune";
    opts = options(adapter.host, args, binary);
    api = bridge(binary, opts.root, opts.key, opts.taskRef);
    await drive({ ...adapter, binary }, opts, api);
  } catch (error) {
    const timeout = error instanceof GuardTimeout;
    const reason = timeout ? error.message + "。" + timeoutHint(api, opts, error) :
      error instanceof SyntaxError ? "响应或文件格式无效" :
      error.cmd || error.output ? "本地命令未成功，请核对任务绑定、Git 状态与 CLI 版本" : error.message.split("\n")[0];
    console.error("SpecRune Goal 停止", reason);
    if (opts && ["run", "resume"].includes(opts.mode)) {
      const run = timeout && error.request.run;
      console.error("检查进度", "specrune-" + adapter.host + "-goal status --context-key " + opts.key + " --task " + opts.taskRef +
        (run ? " --run " + run : ""));
    }
    process.exitCode = 1;
  }
}
