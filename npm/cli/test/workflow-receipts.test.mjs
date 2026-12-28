import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import { mergeWindow } from "./workflow-receipts/read.mjs";

test("只读窗口合并、重置、裁剪和跨代重放", () => {
  const sample = JSON.parse(readFileSync(new URL("../../../core/internal/cli/testdata/e2e/workflow-receipts/v1.json", import.meta.url)));
  const { snapshot, delta } = sample;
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
});
