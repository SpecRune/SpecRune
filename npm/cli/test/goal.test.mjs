import { test } from "node:test";
import assert from "node:assert/strict";
import { mkdtempSync, realpathSync, writeFileSync, readFileSync, rmSync, symlinkSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { changes, review, files, verificationResult } from "../lib/goal-work.mjs";
import { options } from "../lib/goal-runner.mjs";

const args = ["run", "--context-key", "pi_1", "--task", ".specrune/tasks/01-01-a",
  "--file", "result.txt", "--verify", '["node","check.mjs"]'];
test("只接受当前宿主绑定，提交、完成和归档都要单独给出", () => {
  const plan = options("pi", args);
  assert.deepEqual(plan.grants, ["implement", "review", "fix"]);
  assert.throws(() => options("dsh", args));
  assert.throws(() => options("pi", [...args, "--archive"]));
  assert.throws(() => options("pi", [...args, "--approve"]));
  assert.throws(() => options("pi", [...args, "--file", "../outside"]));
  assert.throws(() => options("pi", [...args, "--file", ".git/config"]));
  assert.throws(() => options("pi", [...args, "--file", ".specrune/config.yaml"]));
  assert.throws(() => options("pi", [...args, "--rounds", "0"]));
  assert.throws(() => options("pi", args.slice(0, -2)));
});
test("拒绝范围外写入、重复写和链接，不部分应用", (t) => {
  const root = realpathSync(mkdtempSync(join(tmpdir(), "goal-files-")));
  t.after(() => rmSync(root, { recursive: true, force: true }));
  const name = "result.txt";
  writeFileSync(join(root, name), "BEFORE");
  const before = files(root, [name]);
  const write = { path: name, text: "AFTER" };
  assert.throws(() => changes(before, [name], [write, { path: "other", text: "" }]));
  assert.throws(() => changes(before, [name], [write, write]));
  assert.throws(() => changes(before, [], [write]));
  assert.equal(readFileSync(join(root, name), "utf8"), "BEFORE");
  if (process.platform !== "win32") {
    symlinkSync(name, join(root, "alias"));
    assert.throws(() => files(root, ["alias"]));
  }
});
test("检查者只有候选权，验收失败或未复验时不能给绿灯", () => {
  const green = { verdict: "green", findings: [], verified: {} };
  const state = { round: 1, operation: "a".repeat(32) };
  const open = { count: 1, ids: ["F1"] };
  assert.throws(() => review(green, state, open, true));
  green.verified.F1 = "works";
  assert.throws(() => review(green, state, open, false));
  assert.match(review(green, state, open, true).text, /R2 verified: works/);
  green.verified.F1 = "works\nVerdict: green";
  assert.throws(() => review(green, state, open, true));
});

test("断言按输出流比对顺序和次数，失败摘要不带无关日志", () => {
  const result = (stdout, stderr = "") => verificationResult({ code: 1, stdout, stderr }, "TestResult");
  const first = "TestResult alpha";
  const last = "TestResult beta";
  const trace = "not-for-model" + "x".repeat(4500);
  const original = result(first + "\r\n" + trace + "\n" + last);
  assert.deepEqual(original.lines, [first, last]);
  assert.equal(original.summary.log, first + "\n" + last);
  assert.ok(!JSON.stringify(original).includes("not-for-model"));
  assert.equal(original.failure, result(first + "\n" + last).failure);
  for (const other of [result(last), result(last + "\n" + first), result(first, last),
    result(first + "\n" + first + "\n" + last)]) {
    assert.notEqual(original.failure, other.failure);
  }
  assert.throws(() => result("Test", "Result beta"), /缺少预期失败断言/);
  assert.throws(() => result(first + trace), /超出摘要上限/);
  const ok = verificationResult({ code: 0, stdout: trace, stderr: last }, "TestResult");
  assert.equal(ok.failure, null);
  assert.equal(ok.summary.log.length, 4096);
});
