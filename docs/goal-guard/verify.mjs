// 离线联调。仅模拟两个宿主的身份、授权和评审账本，每帧均由独立的真实 CLI 进程处理。
import assert from "node:assert/strict";
import { execFile, execFileSync } from "node:child_process";
import { createHash } from "node:crypto";
import { appendFileSync, existsSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";

const bin = process.env.SPECRUNE_BIN ? resolve(process.env.SPECRUNE_BIN) : "specrune";

function project(home, contextKey) {
  const repoRoot = join(home, "project");
  mkdirSync(repoRoot);
  const env = {
    PATH: process.env.PATH, SystemRoot: process.env.SystemRoot, HOME: home, USERPROFILE: home,
    TMPDIR: home, TMP: home, TEMP: home, XDG_CONFIG_HOME: home, XDG_CACHE_HOME: home,
    GIT_CONFIG_NOSYSTEM: "1", GIT_CONFIG_GLOBAL: join(home, "empty.gitconfig"),
    [contextKey === "codex_fixture" ? "CODEX_THREAD_ID" : "DSH_SESSION_ID"]: "fixture",
    SPECRUNE_AUTO_UPDATE: "0", SPECRUNE_NO_UPDATE: "1",
  };
  const options = { cwd: repoRoot, env, timeout: 10000, windowsHide: true };
  const cli = (...args) => JSON.parse(execFileSync(bin, [...args, "--json"], options));
  execFileSync("git", ["init", "-q", "-b", "fixture"], options);
  cli("init", "--developer", "tester", "--tracker", "local");

  function start(slug) {
    const task = cli("task", "create", slug, "--slug", slug, "--description", "Write OK",
      "--base-branch", "main", "--no-start");
    assert.equal(task.activated, false);
    writeFileSync(join(repoRoot, task.taskRef, "prd.md"), "# Goal\nWrite OK to result.txt.\n");
    cli("task", "set-decompose", slug, "One file");
    for (const role of ["implement", "check"]) {
      cli("task", "add-context", slug, role, ".specrune/spec/backend/index.md", "Fixture");
    }
    assert.equal(cli("task", "start", slug).taskRef, task.taskRef);
    assert.equal(cli("task", "current").contextKey, contextKey);
    return task.taskRef;
  }

  async function rpc(method, args) {
    const params = { repoRoot, contextKey, ...args };
    const payload = Buffer.from(JSON.stringify({ id: 1, method, params }));
    const output = await new Promise((accept, reject) => {
      const child = execFile(bin, ["hook-serve"], { ...options, encoding: "buffer" },
        (err, stdout) => err ? reject(err) : accept(stdout));
      child.stdin.on("error", reject);
      child.stdin.end(Buffer.concat([Buffer.from(`Content-Length: ${payload.length}\r\n\r\n`), payload]));
    });
    const offset = output.indexOf("\r\n\r\n") + 4;
    const body = output.subarray(offset);
    assert.equal(output.subarray(0, offset).toString(), `Content-Length: ${body.length}\r\n\r\n`);
    const reply = JSON.parse(body);
    assert.equal(reply.id, 1);
    assert.equal(reply.protocol, 1);
    assert.equal(reply.error, undefined);
    return reply;
  }
  return { repoRoot, cli, start, rpc };
}

async function verify(home, key) {
  const { repoRoot, cli, start, rpc } = project(home, key);
  assert.equal((await rpc("session.context", { mode: "stable" })).goalGuard, 1, "请通过 SPECRUNE_BIN 指定支持 goalGuard=1 的 CLI");
  const taskRef = start("guarded");
  const ledger = join(repoRoot, taskRef, "review.md");
  const result = join(repoRoot, "result.txt");
  const evidence = () => createHash("sha256").update(readFileSync(result)).digest("hex").slice(0, 32);
  const guard = async (command, fields = {}) => (await rpc("goal.guard", { taskRef, command, ...fields })).decision;
  const snapshot = await guard("inspect");
  assert.equal(snapshot.reason, "consent");
  assert.equal(snapshot.allow, false);
  const grants = ["implement", "review", "fix", "finish", "archive"];
  assert.equal((await guard("authorize", { grants })).reason, "denied");
  let state = await guard("authorize", { scope: snapshot.scope, grants });
  assert.equal(state.reason, "authorized");
  assert.equal(state.allow, false);
  const run = state.run;
  const request = (action, step) => ({ run, revision: state.revision, action, step });
  async function begin(action, step, count = 1) {
    assert.equal(state.next, action);
    assert.equal(state.step, step);
    const req = request(action, step);
    const replies = await Promise.all(Array.from({ length: count }, () => guard("begin", req)));
    const winners = replies.filter(r => r.allow);
    assert.equal(winners.length, 1, JSON.stringify(replies));
    assert.equal(winners[0].reason, "reserved");
    // 假设宿主没能保存 begin 的应答。复用旧请求或换用最新版本，都不能再执行。
    assert.equal((await guard("begin", req)).allow, false);
    state = await guard("inspect", { run });
    assert.equal(state.allow, false);
    assert.equal(state.operation, winners[0].operation);
    assert.equal(state.pending, action);
    assert.equal((await guard("begin", request(action, step))).reason, "pending");
  }
  const completion = evidence => ({ ...request(state.pending, state.step), operation: state.operation, evidence });
  async function confirm(evidence) {
    const req = completion(evidence);
    state = await guard("confirm", req);
    assert.equal(state.reason, "confirmed", JSON.stringify(state));
    assert.equal(state.allow, false);
    const duplicate = await guard("confirm", req);
    assert.equal(duplicate.allow, false);
    assert.equal(duplicate.revision, state.revision);
  }

  assert.equal((await guard("begin", request("implement", "9.9"))).reason, "denied");
  await begin("implement", "2.1", 2);
  writeFileSync(result, "NO");
  await confirm(evidence());

  await begin("review", "2.2");
  assert.equal((await guard("confirm", completion())).reason, "evidence");
  const round = (n, color) => `### Round ${n}\nReviewer: specrune-check\nOperation: ${state.operation}\nCandidate: ${color}\n`;
  writeFileSync(ledger, "### F1 · major · result.txt:1\nEvidence: NO\n- R1 open: expected OK\n" + round(1, "red"));
  assert.equal((await guard("confirm", completion())).reason, "evidence");
  appendFileSync(ledger, "Verdict: red\n");
  await confirm();
  assert.equal(state.round, 1);

  await begin("fix", "2.3");
  assert.equal(readFileSync(result, "utf8"), "NO");
  writeFileSync(result, "OK");
  appendFileSync(ledger, "### F1\n- Fix1 fixed: corrected result\n  Proof: result.txt:1 TestResult expected OK, got NO\n");
  await confirm(evidence());
  await begin("review", "2.2");
  assert.equal(readFileSync(result, "utf8"), "OK");
  appendFileSync(ledger, "- R2 verified: result is OK\n" + round(2, "green"));
  assert.equal((await guard("confirm", completion())).reason, "evidence");
  appendFileSync(ledger, "Verdict: green\n");
  await confirm();
  assert.equal(state.round, 2);

  for (const action of ["commit", "external"]) {
    assert.equal((await guard("begin", request(action, "3.3"))).reason, "denied");
  }
  await begin("finish", "3.4");
  assert.equal((await guard("confirm", completion())).reason, "evidence");
  assert.equal(cli("task", "finish").completed, true);
  // 宿主重启后只核实已完成的动作，不重发 task finish 或重新绑定。
  state = await guard("inspect", { run });
  assert.equal(state.pending, "finish");
  assert.equal(cli("task", "current").status, "completed");
  await confirm();
  await begin("archive", "3.4");
  assert.equal((await guard("confirm", completion())).reason, "evidence");
  const archived = cli("task", "archive", "guarded", "--no-commit");
  assert.equal(archived.committed, false);
  state = await guard("inspect", { run });
  assert.equal(state.pending, "archive");
  await confirm();
  assert.equal(state.next, "done");
  assert.equal((await guard("begin", request("archive", "3.4"))).allow, false);
  assert.equal(existsSync(join(repoRoot, taskRef)), false);
  assert.equal(JSON.parse(readFileSync(join(repoRoot, archived.archivedRef, "task.json"))).status, "completed");

  // 一份只允许实施的授权不会附带评审权限。撤权后也不能凭旧运行号继续。
  const limited = start("limited");
  const inspect = await guard("inspect", { taskRef: limited });
  const grant = await guard("authorize", { taskRef: limited, scope: inspect.scope, grants: ["implement"] });
  assert.equal(grant.reason, "authorized");
  const action = { taskRef: limited, run: grant.run, action: "implement", step: "2.1" };
  const once = await guard("begin", { ...action, revision: grant.revision });
  assert.equal(once.allow, true);
  writeFileSync(result, "OK");
  const completed = await guard("confirm", {
    ...action, operation: once.operation, revision: once.revision, evidence: evidence(),
  });
  assert.equal(completed.next, "review");
  const review = { taskRef: limited, run: grant.run, revision: completed.revision, action: "review", step: "2.2" };
  assert.equal((await guard("begin", review)).reason, "denied");
  assert.equal((await guard("revoke", { taskRef: limited, run: grant.run })).reason, "revoked");
  assert.equal((await guard("begin", review)).allow, false);
  assert.equal(cli("task", "finish").previousRef, limited);
  cli("task", "archive", "limited", "--no-commit");

  const manual = start("manual");
  assert.equal(cli("task", "finish").previousRef, manual);
  assert.equal(cli("task", "archive", "manual", "--no-commit").committed, false);
  console.log(`${key} 通过并发、撤权、评审修复、完成与归档恢复、手动任务检查`);
}

for (const key of ["codex_fixture", "dsh_fixture"]) {
  const home = mkdtempSync(join(tmpdir(), "specrune-guard-"));
  try {
    await verify(home, key);
  } finally {
    rmSync(home, { recursive: true, force: true });
  }
}
