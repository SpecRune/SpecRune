import { test } from "node:test";
import assert from "node:assert/strict";
import { mkdtempSync, mkdirSync, writeFileSync, readFileSync, rmSync, symlinkSync } from "node:fs";
import { join } from "node:path";
import { tmpdir } from "node:os";
import { deliveryContext, safePath, verificationResult } from "../lib/goal-work.mjs";
import { budget, checkResumeReview, options, readCheckpoint, restore, saveCheckpoint, recovery, resumeHint } from "../lib/goal-runner.mjs";
import { digest } from "../lib/goal-control.mjs";

function fixture(t) {
  const root = mkdtempSync(join(tmpdir(), "goal-config-"));
  const before = process.cwd();
  t.after(() => {
    process.chdir(before);
    rmSync(root, { recursive: true, force: true });
  });
  mkdirSync(join(root, ".specrune/.runtime"), { recursive: true });
  process.chdir(root);
}

const base = ["--task", ".specrune/tasks/12-27-test", "--context-key", "pi_test"];
const command = ["node", "check.mjs"];
const args = ["run", ...base, "--file", "result.txt", "--verify", "@verify.json"];

test("接受真实路由、中文和内部空格，路径段仍须是普通本地名称", () => {
  for (const name of ["src/app/[id]/page.tsx", "app/(tabs)/index.tsx", "docs/user guide.md",
    "src/[[...slug]]/page.tsx", "docs/使用 说明.md", "a/one(two) three.txt"]) safePath(name);
  for (const name of ["", "/", ".git/config", "a/.env", "a/../b", "a/ ./b", "foo.", "foo /abc",
    "docs/ guide", "docs/a\tb", "a//b", "a\\b", "a/*.js", "a/?", "a/:b", ":::", "a\nb",
    ":(glob)*", "foo\u0000bar", "a/.git", "a/.\u0020", "a/../[id]", "a/\u200f.md"]) {
    assert.throws(() => safePath(name), /相对路径/);
  }
});

test("验证文件只解析无重复键的受限 JSON，不把保密参数写入检查点", t => {
  fixture(t);
  const plan = { command: [...command, "private-argument"], assertion: "private-pattern", checks: { AC1: "check-user-guide" } };
  writeFileSync("verify.json", JSON.stringify(plan));
  const opts = options("pi", args);
  assert.deepEqual(opts.verify, plan.command);
  assert.deepEqual(opts.checks, plan.checks);
  assert.equal(opts.assertion, plan.assertion);
  const state = { run: "fixture-012345", revision: 1, next: "implement" };
  const scope = { ...opts, branch: "work" };
  saveCheckpoint(state, scope, {});
  const file = readFileSync(".specrune/.runtime/goal-host-fixture-012345-1.json", "utf8");
  assert.doesNotMatch(file, /private-|check-user-guide|check\.mjs/);
  assert.match(file, /verify\.json/);
  assert.ok(restore(state, readCheckpoint(state), scope));
  assert.throws(() => options("pi", [...args, "--file", "verify.json"]));
  assert.throws(() => options("pi", [...args, "--assertion", "other"]));
  if (process.platform !== "win32") {
    symlinkSync("verify.json", "alias.json");
    assert.throws(() => options("pi", [...args.slice(0, -1), "@alias.json"]));
  }
  for (const raw of ['{"command":["node"],"command":["other"]}', JSON.stringify({ command, other: 1 }),
    JSON.stringify({ command, assertion: 23 }), JSON.stringify({ command, checks: { AC0: "bad" } }),
    JSON.stringify({ command, checks: { AC1: "line\nbreak" } }),
    JSON.stringify({ command, checks: { AC1: "ok", AC2: "ok" } }),
    JSON.stringify({ command: [], assertion: "private-pattern" }), "private-invalid"]) {
    writeFileSync("verify.json", raw);
    assert.throws(() => options("pi", args), e => !e.message.includes("private-"));
  }
});

test("只有验证程序完整标准输出中的独立成功行能证明指定项，摘要裁剪不影响结果", () => {
  const check = (stdout, stderr = "") => verificationResult({ code: 0, stdout, stderr }, undefined,
    { AC1: "Output passes", AC2: "Guide passes" });
  assert.deepEqual(check("Output passes\r\nGuide passes\n" + "a".repeat(5000)).missing, []);
  assert.deepEqual(check("Output passes\nGuide passes NOT", "Guide passes").missing, ["AC2"]);
  assert.deepEqual(check("Output pass", "es\nGuide passes").missing, ["AC1", "AC2"]);
});

test("可读旧 v2 检查点，新检查点的接续不能忽略权限和验证参数", t => {
  fixture(t);
  const state = { run: "fixture-012345", revision: 1, next: "implement" };
  const scope = { rounds: 6, writable: ["result.txt"], context: [], grants: ["implement", "review", "fix"], tests: [], verify: command };
  const data = { rounds: 6 };
  const signature = "v2:" + digest(scope);
  const checksum = digest([state.run, state.revision, signature, data]);
  writeFileSync(".specrune/.runtime/goal-host-fixture-012345-1.json", JSON.stringify({ ...state, signature, data, checksum }));
  const saved = readCheckpoint(state);
  assert.deepEqual(restore(state, saved, scope), data);
  assert.throws(() => restore(state, saved, { ...scope, grants: [...scope.grants, "commit"] }));
  assert.throws(() => restore(state, saved, { ...scope, verify: ["other"] }));
});

test("区分待补断言、原操作待确认和收尾前验证失败", () => {
  const state = { reason: "active", next: "review" };
  assert.equal(recovery(state, { needsAssertion: true }), "add-assertion");
  assert.equal(recovery(state, { retryChecks: { missing: ["AC1"] } }), "retry-checks");
  assert.equal(recovery({ ...state, pending: "implement" }, { needsAssertion: true }), "reconcile");
  assert.equal(recovery({ ...state, next: "finish" }, { recheck: { passed: false } }), "recheck");
  assert.equal(recovery(state, null), "inspect");
});

test("首次失败没有可匹配断言行时只提示人工核查，接续不能再验证", () => {
  const state = { reason: "active", next: "review" };
  const grants = ["implement", "review", "fix"];
  for (const [stdout, stderr] of [["", ""], [" \r\n", "\t\n　"], ["\x00\x7f", "\x1b"],
    ["x".repeat(4097), ""], ["重复失败\n".repeat(1000), ""]]) {
    const { summary, failure, needsAssertion } = verificationResult({ code: 1, stdout, stderr });
    const record = { lastCheck: summary, failure, needsAssertion };
    assert.equal(recovery(state, record), "inspect");
    assert.equal(recovery({ ...state, pending: "implement" }, record), "reconcile");
    for (const assertion of [undefined, "TestResult"]) {
      assert.throws(() => budget(state, { grants, assertion }, record), /断言.*人工核查/);
    }
  }
});

test("两路输出中有可用失败行时仍可补标识，原已匹配的断言允许接续", () => {
  const state = { reason: "active", next: "review" };
  const opts = { grants: ["review"], assertion: "Error" };
  const output = { code: 1, stdout: "x".repeat(4097), stderr: "\tError failed\r\n" };
  for (const assertion of [undefined, opts.assertion]) {
    const { summary, failure, needsAssertion } = verificationResult(output, assertion);
    const record = { lastCheck: summary, failure, needsAssertion };
    assert.equal(recovery(state, record), assertion ? "resume" : "add-assertion");
    assert.doesNotThrow(() => budget(state, opts, record));
  }
});

test("补断言优先核对日志末尾，候选逐个命中超长行时限制扫描量", () => {
  const labels = Array.from({ length: 16 }, (_, i) => "label-" + i);
  const trace = [...labels, labels.join(" ") + "x".repeat(4096)].join("\n");
  const failed = "TestResult expected OK";
  const output = { code: 1, stdout: failed + "\n" + trace, stderr: "" };
  assert.equal(verificationResult(output).needsAssertion, false);
  assert.deepEqual(verificationResult(output, "TestResult").lines, [failed]);
  assert.equal(verificationResult({ ...output, stdout: trace, stderr: failed }).needsAssertion, true);
  assert.equal(verificationResult({ ...output, stdout: failed + "\n" + "x".repeat(8192) }).needsAssertion, true);
});

const review = { pending: "review", next: "review", step: "2.2", revision: 4, run: "fixture-012345", operation: "a".repeat(32) };
const contexts = { criteria: ["输出 result.txt", "新增 guide.md"], deliverables: { AC1: ["result.txt"], AC2: ["guide.md"] } };
const writable = ["result.txt", "guide.md"];
const green = { open: { ids: [], count: 0 }, verified: digest([0, "OK", ""]) };

for (const endpoint of ["review", "commit"]) {
  test("旧版待确认绿灯缺少交付依据时保留现场，授权到 " + endpoint, t => {
    fixture(t);
    const grants = ["implement", "review", "fix", ...(endpoint === "commit" ? ["commit"] : [])];
    const scope = { root: process.cwd(), host: "pi", key: base[3], taskRef: base[1], branch: "work", grants,
      rounds: 6, writable, tests: [], context: [], verify: command };
    const { run, operation, step, revision } = review;
    const data = { ...green, rounds: 6, completed: { revision, action: "review", operation, step }, paused: false };
    const signature = "v2:" + digest(scope);
    const checksum = digest([run, revision + 1, signature, data]);
    const file = ".specrune/.runtime/goal-host-" + run + "-" + (revision + 1) + ".json";
    const original = JSON.stringify({ run, revision: revision + 1, signature, data, checksum });
    writeFileSync(file, original);
    writeFileSync("result.txt", "OK");
    const record = restore(review, readCheckpoint(review), scope);
    assert.throws(() => checkResumeReview(review, scope, contexts, record), /缺少.*交付.*人工核查/);
    assert.equal(readFileSync(file, "utf8"), original);
    assert.equal(readFileSync("result.txt", "utf8"), "OK");
  });
}

test("待确认绿灯复核实际交付行，旧红灯、暂停和已执行的收尾操作仍可核实", t => {
  fixture(t);
  const scope = { root: process.cwd(), writable };
  const record = { ...green, locations: { AC1: [1], AC2: [2] }, requirements: digest([contexts.criteria, contexts.deliverables]) };
  writeFileSync("result.txt", "OK");
  writeFileSync("guide.md", "Guide\n  ");
  assert.throws(() => checkResumeReview(review, scope, contexts, record), /不存在或为空行 guide.md:2/);
  writeFileSync("guide.md", "Guide\nRead result.txt");
  assert.doesNotThrow(() => checkResumeReview(review, scope, contexts, record));
  assert.throws(() => checkResumeReview(review, scope, { ...contexts, criteria: ["验收内容已更换"] }, record), /不一致/);
  const legacy = { open: green.open };
  assert.throws(() => checkResumeReview(review, scope, contexts, legacy), /缺少逐项验收证据/);
  assert.doesNotThrow(() => checkResumeReview(review, scope, { criteria: ["输出正确"], deliverables: {} }, green));
  assert.doesNotThrow(() => checkResumeReview(review, scope, contexts, { open: { ids: ["F1"] } }));
  assert.doesNotThrow(() => checkResumeReview(review, scope, contexts, { open: { ids: [] }, paused: true }));
  for (const pending of ["commit", "finish", "archive"]) {
    for (const saved of [legacy, green]) {
      assert.doesNotThrow(() => checkResumeReview({ pending, next: pending }, scope, pending === "archive" ? null : contexts, saved));
    }
    assert.throws(() => checkResumeReview({ next: pending }, scope, contexts, legacy), /缺少逐项验收证据/);
    assert.throws(() => checkResumeReview({ next: pending }, scope, contexts, green), /交付/);
  }
});

test("待确认归档给出原任务、身份、运行号和所需验证参数，不能依赖已清除的绑定", t => {
  fixture(t);
  const opts = options("pi", ["status", ...base]);
  const state = { pending: "archive", run: review.run };
  const record = { selection: { needsMarker: true } };
  const hint = resumeHint(state, record, opts);
  const command = "specrune-pi-goal resume --task .specrune/tasks/12-27-test --context-key pi_test --run " + state.run;
  assert.ok(hint.includes(command), hint);
  assert.doesNotMatch(hint, /--current/);
  assert.match(hint, /--verify.*--assertion/);
  const resumed = options("pi", [...hint.split("\n")[1].split(" ").slice(1), "--verify", '["node","check.mjs"]', "--assertion", "OK"]);
  assert.equal(resumed.taskRef, opts.taskRef);
  assert.equal(resumed.key, opts.key);
  assert.equal(resumed.run, state.run);
  const profile = resumeHint(state, { selection: { profile: { name: "verify.json" } } }, opts);
  assert.ok(profile.includes(command), profile);
  assert.doesNotMatch(profile, /--verify|--assertion|--current/);
  const legacy = resumeHint(state, {}, opts);
  assert.ok(legacy.includes(command), legacy);
  assert.match(legacy, /完整原参数/);
  assert.match(resumeHint({ ...state, pending: "finish" }, record, opts), /resume --current/);
});

test("验证配置可按项补充交付文件，复用文件范围，不保存明文", t => {
  fixture(t);
  const deliverables = { AC1: ["result.txt", "使用 说明.md"], AC2: ["使用 说明.md"] };
  writeFileSync("verify.json", JSON.stringify({ command, checks: { AC1: "private-pass" }, deliverables }));
  const opts = options("pi", [...args, "--file", "使用 说明.md"]);
  assert.deepEqual(opts.declared, deliverables);
  assert.deepEqual(opts.writable, ["result.txt", "使用 说明.md"]);
  const state = { run: "fixture-012345", revision: 1, next: "implement" };
  saveCheckpoint(state, { ...opts, branch: "work" }, {});
  const file = readFileSync(".specrune/.runtime/goal-host-fixture-012345-1.json", "utf8");
  assert.doesNotMatch(file, /private-pass|check\.mjs|"declared"|"deliverables"/);
  const saved = readCheckpoint(state);
  assert.match(saved.signature, /^v4:/);
  writeFileSync("verify.json", JSON.stringify({ command, deliverables: { AC1: ["result.txt"] } }));
  const changed = options("pi", [...args, "--file", "使用 说明.md"]);
  assert.throws(() => restore(state, saved, { ...changed, branch: "work" }), /恢复参数不一致/);
});

test("无效声明、越权、只读文件、别名与重复键在启动前拒绝", t => {
  fixture(t);
  const full = [...args, "--read", "guide.md"];
  for (const deliverables of [null, [], {}, "result.txt", { AC0: ["result.txt"] }, { AC01: ["result.txt"] },
    { AC1: [] }, { AC1: "result.txt" }, { AC1: [true] }, { AC1: [null] }, { AC1: ["result.txt", "result.txt"] },
    ...["guide.md", "verify.json", "RESULT.TXT", "other.txt", "./result.txt", "../x", "/etc/file", ".git/config"]
      .map(name => ({ AC1: [name] }))]) {
    writeFileSync("verify.json", JSON.stringify({ command, deliverables }));
    assert.throws(() => options("pi", full), /deliverables|交付文件/, JSON.stringify(deliverables));
  }
  writeFileSync("verify.json", '{"command":["node"],"deliverables":{"AC1":["wrong"],"AC1":["result.txt"]}}');
  assert.throws(() => options("pi", full), /重复字段/);
});

test("旧 v3 检查点仍需匹配原运行、修订与权限", t => {
  fixture(t);
  const state = { run: "fixture-012345", revision: 1, next: "implement" };
  const scope = { writable: ["result.txt"], grants: ["implement", "review", "fix"], verify: command };
  const data = { rounds: 6 };
  const signature = "v3:" + digest(scope);
  const checksum = digest([state.run, state.revision, signature, data]);
  writeFileSync(".specrune/.runtime/goal-host-fixture-012345-1.json", JSON.stringify({ ...state, signature, data, checksum }));
  const saved = readCheckpoint(state);
  assert.deepEqual(restore(state, saved, scope), data);
  assert.throws(() => restore(state, saved, { ...scope, writable: [...scope.writable, "other.md"] }));
});

test("升级时新识别的交付文件不能妨碍核实旧写入，也不能用于申请下一步", t => {
  fixture(t);
  const opts = { mode: "resume", root: process.cwd(), taskRef: base[1], writable: ["result.txt"] };
  mkdirSync(opts.taskRef, { recursive: true });
  writeFileSync(join(opts.taskRef, "prd.md"), "## 验收标准\n- [ ] 新增指南.md，包含使用说明\n");
  for (const pending of ["test", "implement", "fix"]) {
    const state = { pending, next: pending };
    const ctx = deliveryContext(opts, state);
    assert.deepEqual(ctx.deliverables, { AC1: ["指南.md"] });
    assert.doesNotThrow(() => checkResumeReview(state, opts, ctx, {}));
    assert.throws(() => checkResumeReview({ next: "review" }, opts, ctx, {}), /原授权范围.*指南\.md/);
  }
  assert.throws(() => deliveryContext({ ...opts, mode: "run" }), /--file/);
});

test("明确禁止存在或创建的路径不能进入普通或测试可写范围", t => {
  fixture(t);
  mkdirSync(base[1], { recursive: true });
  const prd = join(base[1], "prd.md");
  for (const flag of ["--file", "--test-file"]) {
    for (const path of ["guide.md", "GUIDE.md"]) {
      const opts = options("pi", ["preview", ...base, "--file", "result.txt", flag, path,
        "--verify", JSON.stringify(command)]);
      writeFileSync(prd, "## 验收标准\n- [ ] 交付 result.txt，guide.md 不能存在。\n");
      assert.throws(() => deliveryContext(opts), /AC1.*guide\.md.*--file.*--test-file/);
      for (const note of ["是可选的", "无需修改"]) {
        writeFileSync(prd, "## 验收标准\n- [ ] 交付 result.txt，guide.md " + note + "。\n");
        assert.deepEqual(deliveryContext(opts).deliverables, { AC1: ["result.txt"] });
      }
    }
  }
});

test("升级后新识别的禁止项或跨项冲突只允许核实既成结果，不能确认绿灯或继续执行", t => {
  fixture(t);
  const opts = { mode: "resume", root: process.cwd(), taskRef: base[1], writable: ["result.txt", "guide.md"] };
  mkdirSync(opts.taskRef, { recursive: true });
  for (const second of ["", "- [ ] 交付 guide.md。\n"]) {
    const conflict = second ? /AC2.*AC1.*冲突.*guide\.md/ : /AC1.*guide\.md.*--file/;
    writeFileSync(join(opts.taskRef, "prd.md"), "## 验收标准\n- [ ] 交付 result.txt，guide.md 不得存在。\n" + second);
    for (const pending of ["test", "implement", "fix", "recheck", "commit", "finish", "review"]) {
      const state = { pending, next: pending === "recheck" ? "commit" : pending };
      const ctx = deliveryContext(opts, state);
      assert.doesNotThrow(() => checkResumeReview(state, opts, ctx, { open: { ids: ["F1"] } }));
      if (pending === "review") {
        assert.throws(() => checkResumeReview(state, opts, ctx, { open: { ids: [] } }), conflict);
      }
      for (const next of ["review", "fix", "commit", "finish", "archive"]) {
        assert.throws(() => checkResumeReview({ next }, opts, ctx, {}), conflict);
      }
      assert.throws(() => deliveryContext({ ...opts, checks: { AC3: "unknown" } }, state), /清单之外/);
    }
  }
});
