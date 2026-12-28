import { test } from "node:test";
import assert from "node:assert/strict";
import { copyFileSync, mkdirSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { digest } from "../lib/goal-control.mjs";
import { budget, options, readCheckpoint, recovery, restore, saveCheckpoint } from "../lib/goal-runner.mjs";

const scope = { grants: ["implement", "review", "fix"], rounds: 3, writable: ["result.txt"], verify: ["node", "check.mjs"] };
const active = { reason: "active", run: "fixture-run", revision: 3, next: "review" };
const completed = { revision: 2, action: "implement", step: "2.1", operation: "a".repeat(32) };
const pending = { ...active, revision: 2, pending: "implement", step: completed.step, operation: completed.operation };

function workspace(t) {
  const root = mkdtempSync(join(tmpdir(), "goal-resume-"));
  const cwd = process.cwd();
  t.after(() => {
    process.chdir(cwd);
    rmSync(root, { recursive: true, force: true });
  });
  mkdirSync(join(root, ".specrune", ".runtime"), { recursive: true });
  process.chdir(root);
}

for (const [label, state, data] of [
  ["初始授权", { ...active, revision: 1, next: "implement" }, {}],
  ["已确认实施", active, { completed, paused: false }],
  ["暂停请求未送达", pending, { completed, paused: true }],
]) {
  test(label + "的检查点不能被旧驱动按原范围恢复", t => {
    workspace(t);
    saveCheckpoint(state, scope, data);
    const saved = readCheckpoint(state);
    // 旧驱动只接受原始授权摘要，且会把任何匹配的待确认操作一律按成功补交。
    assert.notEqual(saved.signature, digest(scope));
    assert.deepEqual(restore(state, saved, scope), { ...data, rounds: scope.rounds });
    if (state.pending) {
      assert.equal(recovery(state, saved.data), "reconcile");
      assert.equal(saved.data.paused, true);
      assert.throws(() => readCheckpoint({ ...state, operation: "b".repeat(32) }), /禁止重发/);
    }
  });
}

test("旧检查点可指定原非默认轮次恢复，不能推测或扩大原授权", t => {
  workspace(t);
  const signature = digest(scope);
  const data = { completed };
  const old = { signature, data, checksum: digest([signature, data]) };
  writeFileSync(join(".specrune", ".runtime", "goal-host-fixture-run-3.json"), JSON.stringify(old));
  const saved = readCheckpoint(pending);
  assert.deepEqual(restore(pending, saved, scope), data);
  const stopped = { ...active, next: "fix", round: 3 };
  for (const rounds of [6, 4, 2]) {
    assert.throws(() => restore(stopped, saved, { ...scope, rounds }), /恢复参数不一致.*--rounds/);
  }
  assert.throws(() => budget(stopped, scope, { failure: "failed" }), /旧检查点.*人工核查/);
  assert.doesNotThrow(() => budget({ ...stopped, round: 2 }, scope, { failure: "failed" }));
});

test("只在已达原上限且没有操作待确认时允许单独加轮", t => {
  workspace(t);
  const state = { ...active, next: "fix", round: 3 };
  const extended = { ...scope, rounds: 4 };
  saveCheckpoint(state, scope, { failure: "failed", completed: { ...completed, action: "review", step: "2.2" } });
  const saved = readCheckpoint(state);
  assert.equal(recovery(state, saved.data), "extend-rounds");
  assert.throws(() => budget(state, scope, saved.data), /提高 --rounds/);
  assert.doesNotThrow(() => budget(state, extended, restore(state, saved, extended)));
  for (const other of [{ grants: [...scope.grants, "finish"] }, { writable: ["other"] }, { verify: ["other"] }]) {
    assert.throws(() => restore(state, saved, { ...extended, ...other }), /恢复参数不一致/);
  }
  for (const other of [{ round: 2 }, { pending: "fix" }, { next: "review" }]) {
    assert.throws(() => restore({ ...state, ...other }, saved, extended), /恢复参数不一致/);
  }
});

const last = { ...active, next: "fix", round: 50 };
const red = { failure: "failed", rounds: 50 };
test("第 50 轮仍红时 status 指向核查，前一轮仍可恢复", () => {
  assert.equal(recovery({ ...last, round: 49 }, red), "resume");
  assert.equal(recovery(last, red), "inspect");
  assert.equal(recovery({ ...last, reason: "done", next: "done" }, red), undefined);
});

test("第 50 轮仍红时要求人工核查，不提示无法执行的加轮", () => {
  const args = ["run", "--context-key", "pi_1", "--task", ".specrune/tasks/01-01-a",
    "--file", "result.txt", "--verify", '["node","check.mjs"]', "--rounds"];
  assert.throws(() => options("pi", [...args, "51"]), /无效的执行上限/);
  const opts = options("pi", [...args, "50"]);
  assert.doesNotThrow(() => budget({ ...last, round: 49 }, opts, red));
  assert.throws(() => budget(last, opts, red), error => {
    assert.match(error.message, /人工核查/);
    assert.doesNotMatch(error.message, /--rounds|提高/);
    return true;
  });
});

test("检查点版本未知、签名损坏或移除版本标记后都不能补交", t => {
  workspace(t);
  saveCheckpoint(pending, scope, { completed, paused: true });
  const file = join(".specrune", ".runtime", "goal-host-fixture-run-3.json");
  const saved = readCheckpoint(pending);
  writeFileSync(file, JSON.stringify({ ...saved, signature: digest(scope) }));
  assert.throws(() => readCheckpoint(pending), /检查点/);
  for (const signature of ["v3:" + digest(scope), 1]) {
    const checksum = digest([signature, saved.data]);
    writeFileSync(file, JSON.stringify({ signature, data: saved.data, checksum }));
    assert.throws(() => readCheckpoint(pending), /检查点/);
  }
});

const progressFile = (run, revision) => join(".specrune", ".runtime", `goal-host-${run}-${revision}.json`);

test("归档后读到更早的复审备份时拒绝把复审当成终点", t => {
  workspace(t);
  const review = { ...active, revision: 5, next: "finish" };
  const done = { ...active, revision: 9, reason: "done", next: "done" };
  saveCheckpoint(review, scope, { completed: { ...completed, revision: 4, action: "review", step: "2.2" } });
  assert.equal(readCheckpoint(review).data.completed.action, "review");
  copyFileSync(progressFile(review.run, 5), progressFile(done.run, 9));
  assert.throws(() => readCheckpoint(done), /检查点/);
});

test("拒绝其他运行在相同修订的检查点，即使授权范围相同", t => {
  workspace(t);
  saveCheckpoint(active, scope, { completed });
  const other = { ...active, run: "other-run-id" };
  copyFileSync(progressFile(active.run, 3), progressFile(other.run, 3));
  assert.throws(() => readCheckpoint(other), /检查点/);
  assert.equal(recovery(other, undefined), "inspect");
});

test("待确认检查点记录确认后修订，确认前后都能核对同一份结果", t => {
  workspace(t);
  saveCheckpoint(pending, scope, { completed });
  const saved = readCheckpoint(pending);
  assert.equal(saved.run, pending.run);
  assert.equal(saved.revision, active.revision);
  assert.deepEqual(readCheckpoint(active), saved);
  const other = { ...active, run: "other-run-id" };
  writeFileSync(progressFile(other.run, 3), JSON.stringify({ ...saved, run: other.run }));
  assert.throws(() => readCheckpoint(other), /检查点/);
});

test("旧格式首个检查点无完成步骤，后续必须核对上一步修订", t => {
  workspace(t);
  const signature = digest(scope);
  const legacy = (revision, data) => writeFileSync(progressFile(active.run, revision),
    JSON.stringify({ signature, data, checksum: digest([signature, data]) }));
  const first = { ...active, revision: 1, next: "implement" };
  legacy(1, {});
  assert.deepEqual(restore(first, readCheckpoint(first), scope), {});
  legacy(3, { completed });
  assert.deepEqual(restore(active, readCheckpoint(active), scope), { completed });
  const later = { ...active, revision: 5, next: "fix" };
  for (const data of [{ completed }, {}]) {
    legacy(5, data);
    assert.throws(() => readCheckpoint(later), /检查点/);
  }
});
