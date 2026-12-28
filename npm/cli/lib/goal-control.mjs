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

export async function consent(summary) {
  requireThat(process.stdin.isTTY && process.stderr.isTTY, "必须在用户终端确认，不能通过管道授权");
  const code = randomBytes(4).toString("hex");
  console.error(JSON.stringify(summary, null, 2));
  const rl = createInterface({ input: process.stdin, output: process.stderr });
  try {
    const answer = await rl.question("确认以上范围请输入 " + code + " > ");
    requireThat(answer === code, "未授权");
  } finally {
    rl.close();
  }
}

export function bridge(binary, repoRoot, contextKey, taskRef) {
  const env = { ...process.env, SPECRUNE_REPO: repoRoot, SPECRUNE_AUTO_UPDATE: "0", SPECRUNE_NO_UPDATE: "1" };
  delete env.SPECRUNE_GOAL_OPERATION;
  const execute = (args, input, operation) => execFileSync(binary, args, {
    cwd: repoRoot, env: operation ? { ...env, SPECRUNE_GOAL_OPERATION: operation } : env, input, timeout: 15000, maxBuffer: 2 ** 21, windowsHide: true,
    stdio: ["pipe", "pipe", "pipe"],
  });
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
  const capabilities = rpc("session.context", { mode: "stable" });
  requireThat(capabilities.goalGuard === 1, "当前 CLI 未提供 goalGuard=1，保留手动流程");
  function guard(command, fields = {}) {
    const { decision: d } = rpc("goal.guard", { taskRef, command, ...fields });
    requireThat(d && typeof d.reason === "string" && d.allow === (command === "begin" && d.reason === "reserved"),
      "守卫响应不完整");
    return d;
  }
  const record = (operation, ...args) => JSON.parse(execute(["session", "record", ...args, ...flags], undefined, operation));
  return { cli, task, record, guard, capabilities };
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
      if (!verification) return resolve(stdout.toString());
      const stderr = Buffer.concat(err);
      if (!isUtf8(stdout) || !isUtf8(stderr)) return reject(new Error("验证结果不是 UTF-8 文本"));
      resolve({ code, stdout: stdout.toString(), stderr: stderr.toString() });
    });
  });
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
    requireThat(typeof raw === "string" && raw.trim(), "宿主未返回提议");
    return JSON.parse(raw);
  } finally {
    rmSync(cwd, { recursive: true, force: true });
  }
}
