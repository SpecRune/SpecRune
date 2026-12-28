// 独立消费者通过真实 stdin/stdout 帧读取，不共享 Go 内存或私有磁盘类型。
import assert from "node:assert/strict";
import { execFileSync, spawn } from "node:child_process";
import { once } from "node:events";
import { readFileSync } from "node:fs";
import { readWindow, mergeWindow } from "../../../../../docs/workflow-receipts/read.mjs";

const [root, task] = process.argv.slice(2);
const bin = process.env.SPECRUNE_BIN;
const sample = JSON.parse(readFileSync(new URL("../../../../../docs/workflow-receipts/v1.json", import.meta.url)));
const { snapshot, delta, rejected } = sample;
const expected = mergeWindow(snapshot, delta);
assert.deepEqual(mergeWindow(expected, delta), expected);
assert.deepEqual(expected.events.filter(e => e.kind === "review").map(e => e.verdict), ["red", "green"]);
assert.deepEqual([...new Set(expected.events.filter(e => e.host).map(e => e.host))].sort(), ["opencode", "pi"]);
assert.throws(() => mergeWindow(snapshot, { ...delta, epoch: "another" }));
assert.throws(() => mergeWindow(snapshot, { ...delta, events: delta.events.slice(1) }));
assert.throws(() => mergeWindow(snapshot, { ...delta, schema: 2 }));
assert.throws(() => mergeWindow(snapshot, { ...delta, worktree: "another", reset: true }));
assert.throws(() => mergeWindow(expected, {
  ...delta, events: [{ ...delta.events[0], kind: "finish" }],
}));
assert.deepEqual(mergeWindow(expected, { ...delta, first: delta.seq + 1, events: [] }).events, []);

// 同代留存窗口只能前移。重置允许跳过缺失的区间，不能恢复旧状态。
assert.throws(() => mergeWindow(expected, snapshot), "same epoch reset rolled back a newer window");
const conflict = { ...expected, reset: true, events: expected.events.map(e =>
  e.verdict === "red" ? { ...e, verdict: "green" } : e) };
assert.throws(() => mergeWindow(expected, conflict), "conflicting review survived a reset");
const replay = { ...expected, reset: true, events: expected.events.map(e =>
  Object.fromEntries(Object.entries(e).reverse())) };
assert.deepEqual(mergeWindow(expected, replay), expected);
const cut = { ...replay, first: 4, events: replay.events.slice(3) };
const trimmed = mergeWindow(expected, cut);
assert.deepEqual(trimmed.events, expected.events.slice(3));
assert.throws(() => mergeWindow(trimmed, replay), "older prefix restored");
const gap = { ...replay, first: snapshot.seq + 2, events: replay.events.slice(snapshot.seq + 1) };
assert.deepEqual(mergeWindow(snapshot, gap).events, gap.events);
assert.throws(() => mergeWindow(snapshot, { ...gap, reset: false }));
const changedEpoch = { ...snapshot, epoch: "other", reset: true };
assert.deepEqual(mergeWindow(expected, changedEpoch), mergeWindow(undefined, changedEpoch));

async function record(params) {
  const data = JSON.stringify({ id: 11, method: "workflow.record", params: { repoRoot: root, ...params } });
  const child = spawn(bin, ["hook-serve"], { cwd: root, windowsHide: true });
  const out = [];
  child.stdout.on("data", b => out.push(b));
  const closed = once(child,"close");
  child.stdin.end(`Content-Length: ${Buffer.byteLength(data)}\r\n\r\n${data}`);
  const [code] = await closed;
  assert.equal(code, 0);
  const response = JSON.parse(Buffer.concat(out).toString().split("\r\n\r\n")[1]);
  assert.equal(response.id, 11);
  assert.equal(response.protocol, 1);
  return response;
}

const keys = ["pi_fixture01", "opencode_fixture02"];
for (const key of keys) {
  execFileSync(bin, ["task", "start", task, "--allow-empty-context"], {
    cwd: root, env: { ...process.env, SPECRUNE_CONTEXT_ID: key },
  });
}
const start = readWindow(root);
assert.deepEqual(start.events.map(e => e.kind), ["bind", "bind"]);
for (const input of rejected) {
  assert.ok((await record(input)).error, JSON.stringify(input));
}
assert.deepEqual(readWindow(root), start);
const operation = "bc3c5e866a69ecdbf2cc1840b7a91fb4";
// 两个独立进程复用同一个工具 id，相反结果只能落到各自会话。
await Promise.all(keys.map(async (contextKey, i) => {
  assert.equal((await record({ contextKey, kind: "begin", operation, action: "tool" })).error, undefined);
  const end = { contextKey, kind: "end", operation, outcome: i ? "failed" : "succeeded" };
  assert.equal((await record(end)).error, undefined);
  await record(end);
}));
const incremental = readWindow(root, start);
assert.deepEqual(incremental, readWindow(root));
assert.equal(incremental.events.length, 6);
for (const [host, outcome] of [["pi", "succeeded"], ["opencode", "failed"]]) {
  const [bind, begin, end] = incremental.events.filter(e => e.host === host);
  assert.equal(begin.kind, "begin");
  assert.equal(end.kind, "end");
  assert.equal(end.outcome, outcome);
  assert.equal(begin.beginSeq, undefined);
  assert.equal(end.beginSeq, begin.seq);
  assert.equal(begin.operation, operation);
  assert.equal(begin.operation, end.operation);
  assert.equal(begin.session, bind.session);
  assert.equal(end.generation, bind.generation);
}
console.log("workflow-receipts-v1 verified");
