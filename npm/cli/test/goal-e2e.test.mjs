// 只替换 Pi 的模型响应。前台、终端确认、核心、验证命令和 Git 均走生产入口。
import assert from "node:assert/strict";
import { execFileSync, spawn } from "node:child_process";
import { once } from "node:events";
import { existsSync, mkdirSync, mkdtempSync, readFileSync, readdirSync, realpathSync, rmSync, statSync, writeFileSync } from "node:fs";
import { devNull, tmpdir } from "node:os";
import { basename, delimiter, dirname, join } from "node:path";
import test from "node:test";
import { fileURLToPath } from "node:url";
import { readWindow } from "./workflow-receipts/read.mjs";

const entry = fileURLToPath(new URL("../../../plugins/pi/bin/specrune-pi-goal.mjs", import.meta.url));
const key = "pi_fixture";
const read = path => readFileSync(path, "utf8");
const proof = "result.txt:1 TestResult expected OK but found NO";
const answers = [
  { writes: [{ path: "result.txt", text: "NO" }] },
  { verdict: "red", verified: {}, findings: [{ location: "result.txt:1", evidence: "NO", reason: "Expected OK" }] },
  { writes: [{ path: "result.txt", text: "OK" }],
    fixes: { F1: { change: "corrected output", proof: proof + " (changed to OK)" } } },
  { writes: [{ path: "result.txt", text: "OK" }],
    fixes: { F1: { change: "corrected output", proof } } },
  { verdict: "green", findings: [], verified: { F1: "TestResult passes with OK" }, acceptance: { AC1: "result.txt:1 Output is OK" } },
];

function project(t, replies = answers) {
  const home = realpathSync(mkdtempSync(join(tmpdir(), "goal cli ")));
  t.after(() => rmSync(home, { recursive: true, force: true, maxRetries: 3 }));
  const root = join(home, "repo");
  mkdirSync(root);
  let cli = process.env.SPECRUNE_TEST_BIN;
  if (!cli) {
    cli = join(home, "specrune");
    execFileSync("go", ["build", "-o", cli, "./cmd/specrune"], { cwd: new URL("../../../core/", import.meta.url) });
  }
  const env = {
    HOME: home, USERPROFILE: home, TMPDIR: home, PATH: home + delimiter + process.env.PATH,
    GIT_CONFIG_NOSYSTEM: "1", GIT_CONFIG_GLOBAL: devNull, GIT_AUTHOR_NAME: "Fixture", GIT_COMMITTER_NAME: "Fixture",
    GIT_AUTHOR_EMAIL: "test@example.org", GIT_COMMITTER_EMAIL: "test@example.org",
    SPECRUNE_BIN: cli, SPECRUNE_NO_UPDATE: "1", SPECRUNE_AUTO_UPDATE: "0", SHELL: "/bin/sh",
  };
  const run = (cmd, ...args) => execFileSync(cmd, args, { cwd: root, env, stdio: "pipe", timeout: 60_000, encoding: "utf8" }).trim();
  const sr = (...args) => JSON.parse(run(cli, ...args, "--context-key", key, "--json"));
  run("git", "init", "-q", "-b", "fixture");
  sr("init", "--developer", "fixture", "--tracker", "local");
  const { taskRef } = sr("task", "create", "test", "--slug", "test", "--description", "Write OK", "--base-branch", "main", "--no-start");
  const task = join(root, taskRef);
  writeFileSync(join(task, "prd.md"), "## 验收标准\r\n- [ ] 交付 result.txt，guide.md 和 extra.md 都\r\n  不得创建。\r\n");
  sr("task", "set-decompose", taskRef, "One file");
  for (const role of ["implement", "check"]) sr("task", "add-context", taskRef, role, ".specrune/spec/backend/index.md", "Fixture");
  sr("task", "start", taskRef);
  writeFileSync(join(root, "check.mjs"), 'import fs from "node:fs"; if(fs.readFileSync("result.txt","utf8") !== "OK") ' +
    '{console.error("TestResult expected OK but found NO");process.exit(1)}' +
    'fs.appendFileSync(process.env.HOME + "/calls.checks", "OK\\n");');
  run("git", "add", "--", "check.mjs");
  run("git", "commit", "-qm", "fixture");
  const log = join(home, "calls");
  writeFileSync(join(home, "pi"), String.raw`#!/usr/bin/env node
const fs = require("node:fs");
const log = process.env.HOME + "/calls";
const calls = fs.existsSync(log) ? fs.readFileSync(log, "utf8").trim().split("\n") : [];
const prompt = fs.readFileSync(0, "utf8").trimEnd().split("\n");
const { action, failingLog } = JSON.parse(prompt.pop());
if (action === "fix") fs.writeFileSync(log + ".failure", failingLog);
fs.appendFileSync(log, action + "\n");
fs.writeFileSync(log + "." + action, prompt.join("\n"));
console.log(JSON.stringify(${JSON.stringify(replies)}[calls.length]));
`, { mode: 0o755 });
  const command = (mode, ...args) => [process.execPath, entry, mode, "--task", taskRef, "--context-key", key, ...args];
  const options = ["--file", "result.txt", "--verify", '["node","check.mjs"]', "--assertion", "TestResult",
    "--commit", "--finish", "--archive"];
  return { env, root, task, log, run, options, command };
}

// BSD script 接收 argv、要求真正的管道，util-linux 的 -c 接收 shell 字符串。
async function terminal({ env, root }, args, approve, expectedCode = approve ? 0 : 1) {
  const darwin = process.platform === "darwin";
  const quoted = args.map(s => "'" + s.replaceAll("'", "'\\''") + "'").join(" ");
  const child = spawn(darwin ? "/bin/bash" : "/usr/bin/script", darwin
    ? ["-c", 'exec /usr/bin/script "$@" < <(cat)', "script", "-q", devNull, ...args]
    : ["-qefc", quoted, devNull], { env, cwd: root, detached: true });
  let output = "", answered = false;
  const timeout = setTimeout(() => {
    if (child.pid > 0 && child.exitCode === null) {
      try { process.kill(-child.pid, "SIGKILL"); } catch (e) { if (e.code !== "ESRCH") throw e; }
    }
  }, 120_000);
  child.once("exit", () => child.stdin.destroy());
  function consume(chunk) {
    output += chunk;
    const challenge = !answered && output.match(/ ([a-f0-9]{8}) > /);
    if (challenge) {
      answered = true;
      child.stdin.write((approve ? challenge[1] : "no") + "\n");
    }
  }
  child.stdout.setEncoding("utf8").on("data", consume);
  child.stderr.setEncoding("utf8").on("data", consume);
  try {
    const [code, signal] = await once(child, "close");
    assert.ok(answered && !signal && code === expectedCode, output.slice(-2000));
    return output;
  } finally {
    clearTimeout(timeout);
    child.stdin.destroy();
  }
}

function archivedReview(task) {
  assert.ok(!existsSync(task));
  const history = join(dirname(task), "archive");
  const archived = readdirSync(history).map(month => join(history, month, basename(task))).filter(existsSync);
  assert.equal(archived.length, 1);
  assert.equal(JSON.parse(read(join(archived[0], "task.json"))).status, "completed");
  return read(join(archived[0], "review.md"));
}

const posix = { skip: process.platform === "win32" && "前台驱动需要 POSIX 进程组" };
test("真实 CLI 预览解析跨行禁令，拒绝通过管道授权", posix, t => {
  const { root, log, run, command, options } = project(t);
  const plan = JSON.parse(run(...command("preview", ...options)));
  assert.equal(plan.criteria, 1);
  assert.deepEqual(plan.deliverables, { AC1: ["result.txt"] });
  assert.throws(() => run(...command("preview", ...options, "--file", "guide.md")), /guide\.md.*冲突/);
  assert.throws(() => run(...command("run", ...options)), /终端确认/);
  assert.equal(JSON.parse(run(...command("status"))).reason, "idle");
  assert.ok(!existsSync(log) && !existsSync(join(root, "result.txt")));
});

const pty = {
  skip: !["darwin", "linux"].includes(process.platform) && "需要 macOS 或 Linux 的 script 伪终端",
};

// 真正落盘后丢弃指定帧。记录后续请求，防止把只读核对变成重复执行或补记。
function loseReply(p, target, progress) {
  const proxy = join(p.env.HOME, "bridge");
  const log = p.log + "." + target;
  writeFileSync(proxy, `#!/usr/bin/env node
const fs = require("node:fs"), args = process.argv.slice(2);
const input = args[0] === "hook-serve" && fs.readFileSync(0);
const { method, params } = input ? JSON.parse(input.toString().split("\\r\\n\\r\\n")[1]) : {};
const name = method === "goal.guard" ? [params.command, params.action].filter(Boolean).join("-") : method;
const log = process.env.TRACE;
if (name && fs.existsSync(log)) {
  fs.appendFileSync(log, name + "\\n");
  if (process.env.TARGET === "revoke" && fs.existsSync(fs.readFileSync(process.env.HOME + "/calls", "utf8"))) {
    fs.appendFileSync(log, "turn-still-active\\n");
  }
}
const r = require("node:child_process").spawnSync(process.env.REAL_CLI, args, input ? { input } : { stdio: "inherit" });
if (!r.status && name === process.env.TARGET) {
  fs.writeFileSync(log, "", { flag: "wx" });
  console.error("private-diagnostic");
  process.exit(Number(process.env.LOST_STATUS || 3));
}
if (name === "status" && fs.existsSync(log) && process.env.PROGRESS) {
  const frame = JSON.parse(r.stdout.toString().split("\\r\\n\\r\\n")[1]);
  Object.assign(frame.decision, JSON.parse(process.env.PROGRESS));
  const body = JSON.stringify(frame);
  process.stdout.write("Content-Length: " + Buffer.byteLength(body) + "\\r\\n\\r\\n" + body);
} else if (r.stdout) process.stdout.write(r.stdout);
process.exit(r.status ?? 1);
`, { mode: 0o755 });
  return { ...p, env: { ...p.env, SPECRUNE_BIN: proxy, REAL_CLI: p.env.SPECRUNE_BIN, TRACE: log, TARGET: target,
    PROGRESS: JSON.stringify(progress) } };
}

test("查询超时不递归，其他方法退出 3 不触发守卫诊断", posix, t => {
  const p = project(t);
  for (const target of ["status", "session.context"]) {
    const { env, root } = loseReply(p, target);
    const [cmd, ...args] = p.command("status");
    assert.throws(() => execFileSync(cmd, args, { env, cwd: root, stdio: "pipe", timeout: 60_000 }), error => {
      assert.equal(error.status, 1);
      assert.equal(error.stdout.length, 0);
      const message = String(error.stderr);
      assert.match(message, target === "status" ? /守卫超时.*核查/ : /本地命令未成功/);
      assert.doesNotMatch(message, /private-diagnostic|resume/);
      return true;
    });
    assert.equal(read(env.TRACE), "");
  }
});

test("守卫超时核对遇到异常步骤或轮次时仅提示核查", pty, async t => {
  const p = project(t, [
    { writes: [{ path: "result.txt", text: "OK" }] },
    { verdict: "green", findings: [], verified: {}, acceptance: { AC1: "result.txt:1 Output is OK" } },
  ]);
  const { run, command, options, log } = p;
  const scope = options.slice(0, -3);
  const started = await terminal(loseReply(p, "confirm-implement", { step: "99.99" }), command("run", ...scope), true, 1);
  const { run: id } = JSON.parse(run(...command("status")));
  const ended = await terminal(loseReply(p, "confirm-review", { round: -1 }), command("resume", "--run", id, ...scope), true, 1);
  const messages = [started, ended].map(output => output.match(/守卫超时.*/)?.[0]).join("\n");
  assert.doesNotMatch(messages, /可恢复|已完成授权范围/);
  assert.equal(messages.match(/人工核查/g)?.length, 2);
  assert.equal(read(log + ".confirm-implement"), "status\n");
  assert.equal(read(log + ".confirm-review"), "status\n");
});

test("守卫超时只查询原运行，暂停修复可接续，归档确认后不重放", pty, async t => {
  const p = project(t);
  const { run, command, options, log } = p;
  const paused = await terminal(loseReply(p, "pause-fix"), command("run", ...options), true, 1);
  assert.match(paused, /守卫超时.*resume/);
  assert.doesNotMatch(paused, /private-diagnostic|本地命令未成功/);
  assert.equal(read(log + ".pause-fix"), "status\n");
  const { run: id } = JSON.parse(run(...command("status")));
  const done = await terminal(loseReply(p, "confirm-archive"), command("resume", "--run", id, ...options), true, 1);
  assert.match(done, /守卫超时.*已完成授权范围/);
  assert.doesNotMatch(done, /private-diagnostic|"reason":"done"/);
  assert.equal(read(log + ".confirm-archive"), "status\n");
  assert.equal(read(log), "implement\nreview\nfix\nfix\nreview\n");
  assert.equal(run("git", "rev-list", "--count", "HEAD"), "2");
  assert.match(archivedReview(p.task), /Verdict: green/);
  assert.equal(JSON.parse(run(...command("status"))).reason, "done");
});

test("提交许可丢失时只提示核查，不重做操作", pty, async t => {
  const p = project(t, [
    { writes: [{ path: "result.txt", text: "OK" }] },
    { verdict: "green", findings: [], verified: {}, acceptance: { AC1: "result.txt:1 Output is OK" } },
  ]);
  const result = await terminal(loseReply(p, "begin-commit"), p.command("run", ...p.options), true, 1);
  assert.match(result, /守卫超时.*核查/);
  assert.doesNotMatch(result, /private-diagnostic|resume/);
  assert.equal(read(p.log + ".begin-commit"), "status\n");
  assert.equal(p.run("git", "rev-list", "--count", "HEAD"), "1");
  assert.equal(JSON.parse(p.run(...p.command("status"))).pending, "commit");
});

for (const [signals, code] of [["SIGINT", 3], ["SIGTERM SIGINT", 3], ["SIGTERM", 2]]) {
  test("信号撤权只发一次，停止在途模型后仅核对超时：" + signals, pty, async t => {
    const p = project(t);
    const lost = loseReply(p, "revoke");
    lost.env.LOST_STATUS = String(code);
    // 模型进程记录临时工作目录，前台须等它退出并清理后再查守卫。
    writeFileSync(join(p.env.HOME, "pi"), `#!/usr/bin/env node
const fs = require("node:fs");
fs.readFileSync(0);
fs.writeFileSync(process.env.HOME + "/calls", process.cwd(), { flag: "wx" });
for (const signal of "${signals}".split(" ")) process.kill(process.ppid, signal);
setTimeout(() => process.exit(1), 10000);
`);
    const result = await terminal(lost, p.command("run", ...p.options), true, 1);
    assert.equal(read(lost.env.TRACE), code === 3 ? "status\n" : "");
    assert.match(result, code === 3 ? /守卫超时.*已撤权/ : /撤权结果未知[\s\S]*已停止/);
    assert.doesNotMatch(result, /private-diagnostic|resume/);
    assert.equal(JSON.parse(p.run(...p.command("status"))).reason, "revoked");
    assert.ok(!existsSync(join(p.root, "result.txt")));
  });
}

test("终端拒绝不执行，红灯后引用夹带说明会暂停，改用原文接续复审、提交并归档一次", pty, async t => {
  const p = project(t);
  const { root, log, task, run, command, options } = p;
  const status = () => JSON.parse(run(...command("status")));
  assert.match(await terminal(p, command("run", ...options), false), /未授权/);
  assert.equal(status().reason, "idle");
  assert.ok(!existsSync(log));
  await terminal(p, command("run", ...options, "--steps", "2"), true);
  const paused = status();
  const first = readWindow(root, undefined, p.env);
  assert.equal(paused.next, "fix");
  const prompt = read(log + ".review");
  assert.match(prompt, /one 1-based line number per location.*never a range/);
  assert.match(prompt, /multiple locations.*array of separate evidence strings/);
  const before = fileSnapshot(join(root, "result.txt"));
  const red = read(join(task, "review.md"));
  assert.equal(before.text, "NO");
  assert.match(red, /Verdict: red/);
  const resume = command("resume", "--run", paused.run, ...options);
  assert.match(await terminal(p, resume, true, 1), /修复依据与实际验证失败行不一致.*未应用提议/);
  const fix = read(log + ".fix");
  assert.match(fix, /For each proof, concatenate the actual file:line, one space, and one exact line copied verbatim from failingLog\. Nothing else\./);
  assert.match(fix, /For example, if that line is "TestResult expected OK, got NO", proof is "result\.txt:1 TestResult expected OK, got NO"\./);
  assert.match(fix, /Keep proof and change each on one line\. Put all explanations in change\./);
  assert.equal(read(log + ".failure"), "TestResult expected OK but found NO");
  assert.doesNotMatch(read(log + ".implement") + prompt, /For each proof, concatenate/);
  assert.deepEqual(fileSnapshot(join(root, "result.txt")), before);
  assert.equal(read(join(task, "review.md")), red);
  assert.equal(run("git", "rev-list", "--count", "HEAD"), "1");
  assert.equal(status().next, "fix");
  await terminal(p, resume, true);
  const done = status();
  const window = readWindow(root, first, p.env);
  assert.deepEqual(window, readWindow(root, undefined, p.env));
  assert.deepEqual(window.events.filter(e => e.kind === "review").map(e => e.verdict), ["red", "green"]);
  assert.deepEqual([done.run, done.reason, done.next], [paused.run, "done", "done"]);
  assert.equal(read(log), "implement\nreview\nfix\nfix\nreview\n");
  assert.equal(read(log + ".checks"), "OK\nOK\n");
  assert.equal(run("git", "show", "HEAD:result.txt"), "OK");
  assert.equal(run("git", "rev-list", "--count", "HEAD"), "2");
  assert.equal(run("git", "diff", "--cached", "--name-only"), "");
  assert.equal(readdirSync(join(root, ".specrune/sessions")).filter(name => name.endsWith(".md")).length, 1);
  assert.match(archivedReview(task), /Verdict: red[\s\S]*Proof: result\.txt:1 TestResult expected OK but found NO\n[\s\S]*Verdict: green/);
});

function fileSnapshot(path) {
  const { ino, mtimeNs, mode } = statSync(path, { bigint: true });
  return { ino, mtimeNs, mode, text: read(path) };
}

test("混合提议保留原样文件，只提交末尾换行的实际改动", pty, async t => {
  const same = { path: "status.txt", text: "ready\n" };
  const p = project(t, [
    { writes: [same, { path: "result.txt", text: "OK" }] },
    { verdict: "green", findings: [], verified: {}, acceptance: { AC1: "result.txt:1 Output is OK" } },
  ]);
  const { root, task, log, run, command, options } = p;
  const path = join(root, same.path);
  writeFileSync(path, same.text, { mode: 0o600 });
  writeFileSync(join(root, "result.txt"), "OK\n");
  run("git", "add", "--", same.path, "result.txt");
  run("git", "commit", "-qm", "existing files");
  const before = fileSnapshot(path);

  await terminal(p, command("run", ...options, "--file", same.path), true);
  assert.deepEqual(fileSnapshot(path), before);
  assert.equal(read(join(root, "result.txt")), "OK");
  assert.equal(run("git", "diff-tree", "--no-commit-id", "--name-only", "-r", "HEAD"), "result.txt");
  assert.equal(read(log), "implement\nreview\n");
  assert.equal(read(log + ".checks"), "OK\nOK\n");
  assert.match(archivedReview(task), /Verdict: green/);
});

test("原样写回、重复、越权和无效编码均在落盘前拒绝，单独新建空文件有效", pty, async t => {
  const same = { path: "result.txt", text: "OK" };
  const context = { path: "notes.txt", text: "read only" };
  const empty = { path: "empty.txt", text: "" };
  const invalid = [[same], [empty, same, same], [empty, same, context], [empty, { ...same, text: "\ud800" }]];
  const p = project(t, [...invalid, [empty]].map(writes => ({ writes })));
  const { root, log, run, command, options } = p;
  for (const file of [same, context]) writeFileSync(join(root, file.path), file.text);
  run("git", "add", "--", same.path, context.path);
  run("git", "commit", "-qm", "existing files");
  const snapshot = () => [same, context].map(file => fileSnapshot(join(root, file.path)));
  const before = snapshot();
  const scope = [...options, "--file", empty.path, "--read", context.path, "--steps", "1"];
  let args = command("run", ...scope);
  for (const writes of invalid) {
    const output = await terminal(p, args, true, 1);
    assert.match(output, writes.length === 1 ? /没有有效变更/ : /写入范围、编码或次数不符/);
    assert.deepEqual(snapshot(), before);
    assert.ok(!existsSync(join(root, empty.path)) && !existsSync(log + ".checks"));
    const paused = JSON.parse(run(...command("status")));
    assert.equal(paused.next, "implement");
    args = command("resume", "--run", paused.run, ...scope);
  }
  await terminal(p, args, true);
  assert.equal(read(join(root, empty.path)), "");
  assert.equal(read(log + ".checks"), "OK\n");
});

test("已有正确文件只报位置会暂停，补充说明后原运行复审归档且不改写或提交", pty, async t => {
  const p = project(t, [
    { writes: [], unchanged: "result.txt:1" },
    { writes: [], unchanged: "result.txt:1 已经只包含要求的 OK" },
    { verdict: "green", findings: [], verified: {}, acceptance: { AC1: "result.txt:1 Output is OK" } },
  ]);
  const { root, task, log, run, command, options } = p;
  const path = join(root, "result.txt");
  writeFileSync(path, "OK");
  run("git", "add", "--", "result.txt");
  run("git", "commit", "-qm", "existing result");
  const status = () => JSON.parse(run(...command("status")));
  function snapshot() {
    return { ...fileSnapshot(path), head: run("git", "rev-parse", "HEAD") };
  }
  const before = snapshot();
  const output = await terminal(p, command("run", ...options), true, 1);
  assert.match(output, /空修改需要已符合要求的文件、行号和说明/);
  const paused = status();
  assert.equal(paused.next, "implement");
  assert.equal(read(log), "implement\n");
  assert.ok(!existsSync(join(task, "review.md")));
  assert.deepEqual(snapshot(), before);
  const prompt = read(log + ".implement");
  assert.match(prompt, /one 1-based line number.*a space and a concrete explanation.*A location alone is invalid/);
  assert.match(prompt, /Preserve already correct files/);
  assert.match(prompt, /"writes":\[\],"unchanged":"User Guide\.md:2 already lists the required setup steps"/);

  const resumed = await terminal(p, command("resume", "--run", paused.run, ...options), true);
  assert.match(resumed, /"skipped":"unchanged"/);
  const done = status();
  assert.deepEqual([done.run, done.next], [paused.run, "done"]);
  assert.equal(read(log), "implement\nimplement\nreview\n");
  assert.equal(read(log + ".checks"), "OK\nOK\n");
  assert.deepEqual(snapshot(), before);
  assert.match(archivedReview(task), /Verdict: green/);
});
