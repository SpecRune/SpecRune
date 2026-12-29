// 受信终端负责授权与子进程。模型只收到任务材料，不能通过回复提出下一条命令。
import { execFileSync, spawn } from "node:child_process";
import { isUtf8 } from "node:buffer";
import { createHash, randomBytes } from "node:crypto";
import { createInterface } from "node:readline/promises";
import { mkdtempSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";

export const digest = value => createHash("sha256").update(JSON.stringify(value)).digest("hex");
export function requireThat(ok, message) {
  if (!ok) throw new Error(message);
}

export const pathIdentity = name => name.normalize("NFC").toLowerCase();

export function isProjectPath(name) {
  return typeof name === "string" && name.length < 512 &&
    name.split("/").every(p => /^[\p{L}\p{N}_[(\-][\p{L}\p{N}._ ()[\]\-]*$/u.test(p) && !/[. ]$/.test(p));
}

export async function consent(summary) {
  requireThat(process.stdin.isTTY && process.stderr.isTTY, "必须在用户终端确认，不能通过管道授权");
  const code = randomBytes(4).toString("hex");
  const quote = value => JSON.stringify(value);
  console.error("SpecRune Goal", summary.host, summary.key, summary.taskRef);
  console.error("工作树", quote(summary.root), "分支", quote(summary.branch), "HEAD", summary.initial.head);
  if (summary.run) console.error("恢复运行", summary.run);
  if (summary.reconcile) console.error("先核对已执行的步骤", summary.reconcile, "不重放");
  console.error("下一步", summary.step, summary.next, "授权终点", summary.endpoint);
  console.error("允许操作", summary.grants.join("  "), "本次最多", summary.steps, "步");
  console.error("评审上限", summary.rounds, "轮", summary.previousRounds ? "（原上限 " + summary.previousRounds + " 轮）" : "");
  console.error("可写文件", quote(summary.writable));
  if (summary.tests.length) console.error("仅测试步骤可写", quote(summary.tests));
  if (summary.context.length) console.error("只读文件", quote(summary.context));
  if (summary.materials) console.error("任务材料", quote(summary.materials), "清单验收项", summary.criteria);
  if (summary.deliverables && Object.keys(summary.deliverables).length) {
    console.error("逐项交付文件", quote(summary.deliverables));
  }
  if (summary.profile) console.error("验证配置", quote(summary.profile.name));
  if (summary.checks) console.error("逐项成功行", quote(summary.checks));
  console.error("验证命令", quote(summary.verify));
  if (summary.assertion) console.error("预期失败断言", quote(summary.assertion));
  console.error(summary.notice);
  const rl = createInterface({ input: process.stdin, output: process.stderr });
  try {
    const answer = await rl.question("确认以上范围请输入 " + code + " > ");
    requireThat(answer === code, "未授权");
  } finally {
    rl.close();
  }
}

function client(binary, repoRoot) {
  const env = { ...process.env, SPECRUNE_REPO: repoRoot, SPECRUNE_AUTO_UPDATE: "0", SPECRUNE_NO_UPDATE: "1" };
  delete env.SPECRUNE_GOAL_OPERATION;
  const execute = (args, input, operation) => execFileSync(binary, args, {
    cwd: repoRoot, env: operation ? { ...env, SPECRUNE_GOAL_OPERATION: operation } : env, input, timeout: 15000, windowsHide: true,
    // 512 KiB 的 PRD 在 JSON 里逐字转义时最多膨胀约六倍。
    maxBuffer: args[1] === "goal-input" ? 2 ** 22 : 2 ** 21,
    stdio: ["pipe", "pipe", "pipe"],
  });
  return execute;
}

// 只接受被 CLI 明确识别的本宿主会话。没有身份时不使用 shell 票据或其他会话的指针。
export function currentBinding(binary, root, host, key) {
  const env = process.env;
  const native = host === "codex" ? env.CODEX_THREAD_ID : host === "dsh" ? env.DSH_SESSION_ID : undefined;
  const expected = key ?? (env.SPECRUNE_CONTEXT_ID ||
    (native && host + "_" + native.replace(/^session-/, "")));
  requireThat(expected?.startsWith(host + "_") && /^[A-Za-z0-9_.-]+$/.test(expected),
    "请在原宿主会话用 specrune task current --json 核对身份，再传 --current --context-key KEY");
  const args = ["task", "current", "--repo", root, "--json"];
  if (key) args.push("--context-key", key);
  const missing = "无法核实当前绑定，请用 specrune task current --json 检查。归档后请用原 --task REF --context-key KEY 查询";
  let bound;
  try {
    bound = JSON.parse(client(binary, root)(args));
  } catch (error) {
    // task current 在无任务时也输出 JSON，但会以 1 退出。任何非零退出都不能作为绑定。
    if (error.status === 1) throw new Error(missing);
    throw error;
  }
  requireThat(bound && !bound.stale && bound.contextKey === expected &&
    bound.source === "session:" + expected && bound.taskRef, missing);
  return bound;
}

// 由同一份核心代码读取验收正文。摘要绑定此次传入的原始字节，不能使用检查点的 JSON 摘要。
export function criteriaFromCLI(run, prd) {
  requireThat(typeof prd === "string" && prd.trim(), "缺少 PRD 正文");
  const incompatible = "无法核实 task goal-input 的结果，请升级配套的 SpecRune CLI 或走手动流程";
  let raw;
  try {
    raw = run(["task", "goal-input", "criteria", "--stdin", "--json"], prd);
  } catch (error) {
    // 不输出外部程序的错误原文，避免把用户的 PRD 或环境信息写进终端。
    if (error.status === 1) throw new Error("PRD 验收清单不明确，请用 specrune task goal-input criteria --stdin < prd.md 查看修正建议");
    throw new Error(incompatible);
  }
  let reply;
  try {
    if (isUtf8(raw)) reply = uniqueObject(raw.toString("utf8"));
  } catch { /* 不转发可能包含正文的解析错误 */ }
  requireThat(reply?.version === 1 && reply.kind === "criteria" &&
    reply.digest === createHash("sha256").update(prd).digest("hex") &&
    Array.isArray(reply.criteria) && reply.criteria.every(item => typeof item === "string" && item.trim()), incompatible);
  return reply.criteria;
}

export class GuardTimeout extends Error {
  constructor(command, request) {
    super("守卫超时");
    this.command = command;
    this.request = request;
  }
}

export function bridge(binary, repoRoot, contextKey, taskRef) {
  const execute = client(binary, repoRoot);
  const flags = ["--repo", repoRoot, "--context-key", contextKey, "--json"];
  const cli = (...args) => JSON.parse(execute([...args, ...flags]));
  const task = (operation, ...args) => JSON.parse(execute(["task", ...args, ...flags], undefined, operation));
  function rpc(method, fields) {
    const id = 1;
    const params = { repoRoot, contextKey, ...fields };
    const body = Buffer.from(JSON.stringify({ id, method, params }));
    const header = size => Buffer.from("Content-Length: " + size + "\r\n\r\n");
    const raw = execute(["hook-serve"], Buffer.concat([header(body.length), body]));
    const offset = raw.indexOf("\r\n\r\n") + 4;
    requireThat(offset > 3 && raw.subarray(0, offset).equals(header(raw.length - offset)), "hook-serve 响应不完整");
    const out = JSON.parse(raw.subarray(offset));
    requireThat(out.id === id && out.protocol === 1 && !("error" in out), "hook-serve 不兼容或调用失败");
    return out;
  }
  function readCapabilities() {
    const values = rpc("session.context", { mode: "stable" });
    requireThat(values.goalGuard === 1, "当前 CLI 未提供 goalGuard=1，保留手动流程");
    return values;
  }
  const capabilities = readCapabilities();
  function guard(command, fields = {}) {
    let d;
    try {
      d = rpc("goal.guard", { taskRef, command, ...fields }).decision;
    } catch (error) {
      // 只有守卫的预算退出或进程超时才触发进度核对，不能混入其他子命令的失败。
      if (error.status === 3 || error.code === "ETIMEDOUT") throw new GuardTimeout(command, fields);
      throw error;
    }
    requireThat(d && typeof d.reason === "string" && d.allow === (command === "begin" && d.reason === "reserved"),
      "守卫响应不完整");
    return d;
  }
  const record = (operation, ...args) => JSON.parse(execute(["session", "record", ...args, ...flags], undefined, operation));
  // 回执只提供观察，丢失、超时或不支持均不改变流程，更不返回新的许可。
  function observe(fields) {
    if (capabilities.goalWorkflow !== 1 || capabilities.workflowReceipts !== 1) return;
    try { rpc("workflow.record", fields); } catch { /* best effort */ }
  }
  const criteria = prd => criteriaFromCLI(execute, prd);
  return { cli, task, record, guard, observe, capabilities, readCapabilities, criteria };
}

// 不使用 shell，避免超时或撤权后仍有同组模型/测试子进程继续工作。
export function execute(file, args, { cwd, env, input, current, verification = false }) {
  current();
  return new Promise((resolve, reject) => {
    const proc = spawn(file, args, { cwd, env, detached: true, stdio: ["pipe", "pipe", "pipe"] });
    const out = [];
    const err = [];
    let bytes = 0;
    let aborted;
    function abort(error) {
      if (aborted) return;
      aborted = error;
      if (proc.pid) {
        try { process.kill(-proc.pid, "SIGKILL"); } catch { proc.kill("SIGKILL"); }
      }
    }
    const timeout = setTimeout(() => abort(new Error("单步执行超时")), 10 * 60 * 1000);
    const poll = setInterval(() => {
      try { current(); } catch (error) { abort(error); }
    }, 1200);
    function collect(list, chunk) {
      bytes += chunk.length;
      if (bytes > 4 * 1024 * 1024) abort(new Error("子进程输出超过 4 MiB"));
      else list.push(chunk);
    }
    proc.stdout.on("data", chunk => collect(out, chunk));
    proc.stderr.on("data", chunk => collect(err, chunk));
    proc.stdin.on("error", abort);
    proc.stdin.end(input);
    proc.on("error", abort);
    proc.on("close", (code, signal) => {
      clearTimeout(timeout);
      clearInterval(poll);
      if (aborted) return reject(aborted);
      if (signal || (code !== 0 && !verification)) {
        return reject(new Error(file + " 执行失败 " + (signal ?? code)));
      }
      const stdout = Buffer.concat(out);
      if (!isUtf8(stdout)) return reject(new Error("子进程输出不是 UTF-8 文本"));
      if (!verification) return resolve(stdout.toString());
      const stderr = Buffer.concat(err);
      if (!isUtf8(stderr)) return reject(new Error("验证结果不是 UTF-8 文本"));
      resolve({ code, stdout: stdout.toString(), stderr: stderr.toString() });
    });
  });
}

// 宿主确认一次无工具回复已经完整结束，才允许区分未应用的格式错误与执行结果未知。
export class InvalidProposal extends Error {}

// JSON.parse 会覆盖重复字段。有效 JSON 里的每个字符串外冒号对应一个成员，
// 与解码后的成员总数对照也能发现不同转义写出的同名键。
export function uniqueObject(json) {
  let members = 0;
  const result = JSON.parse(json, (_, value) => {
    if (value && typeof value === "object" && !Array.isArray(value)) members += Object.keys(value).length;
    return value;
  });
  let quoted = false;
  for (let i = 0; i < json.length; i++) {
    if (quoted && json[i] === "\\") i++;
    else if (json[i] === '"') quoted = !quoted;
    else if (!quoted && json[i] === ":") members--;
  }
  return members === 0 && result && typeof result === "object" && !Array.isArray(result) ? result : null;
}

export function parseProposal(raw) {
  requireThat(typeof raw === "string" && raw.trim(), "宿主未返回提议");
  const text = raw.trim();
  const fenced = /^```(?:json)?[ \t]*\r?\n([\s\S]*?)\r?\n```$/i.exec(text);
  try {
    const result = uniqueObject(fenced ? fenced[1] : text);
    if (result) return result;
  } catch { /* 不把回复正文或 JSON 解析器摘录写到终端 */ }
  throw new InvalidProposal("宿主提议需要单个不含重复字段的 JSON 对象");
}

export async function proposal(adapter, action, prompt, current) {
  const cwd = mkdtempSync(join(tmpdir(), "specrune-turn-"));
  try {
    const env = { ...process.env, PWD: cwd };
    for (const key of Object.keys(env)) {
      if (/^(SPECRUNE_|CODEX_THREAD_ID|DSH_SESSION_ID|PI_SESSION_ID|OPENCODE_SESSION_ID|GIT_)/.test(key)) delete env[key];
    }
    const invoke = (file, args, extra = {}) => execute(file, args, {
      cwd, current, input: extra.input, env: { ...env, ...extra.env },
    });
    const raw = await adapter.turn({ prompt, invoke, cwd, action });
    return parseProposal(raw);
  } finally {
    rmSync(cwd, { recursive: true, force: true });
  }
}
