// 只读、离线重放宿主样例。这里的断言描述样例，不限制生产窗口的合法形态。
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { mergeWindow } from "./read.mjs";

const files = process.argv.slice(2);
if (!files.length) {
  console.error("请指定宿主快照文件");
  process.exitCode = 1;
}

for (const path of files) {
  const sample = JSON.parse(readFileSync(path, "utf8"));
  const full = mergeWindow(undefined, sample);
  const { events } = full;
  assert.equal(full.first, 1);
  assert.equal(new Set(events.map(e => e.session)).size, 1);
  assert.equal(new Set(events.map(e => e.host)).size, 1);
  assert.equal(events.filter(e => e.kind === "bind").length, 1);
  assert.deepEqual(events.filter(e => e.kind === "guide").map(e => e.step), ["2.2"]);

  const pending = new Map();
  const outcomes = [];
  for (const e of events) {
    if (e.kind === "begin") {
      assert.ok(!pending.has(e.operation));
      pending.set(e.operation, e);
    } else if (e.kind === "end") {
      const begin = pending.get(e.operation);
      assert.ok(begin && begin.seq === e.beginSeq, "结果缺少原始请求");
      for (const field of ["session", "action", "run", "taskRef", "generation", "attempt", "step"]) {
        assert.equal(e[field], begin[field], field);
      }
      outcomes.push(e.outcome);
      pending.delete(e.operation);
    }
  }
  assert.equal(pending.size, 0);
  assert.ok(outcomes.includes("succeeded") && outcomes.includes("failed"));

  // 在每一条事件前后切开，模拟首次加载后继续读游标。
  for (let i = 0; i <= events.length; i++) {
    const prefix = mergeWindow(undefined, { ...sample, seq: i, events: events.slice(0, i) });
    const delta = { ...sample, reset: false, events: events.slice(i) };
    assert.deepEqual(mergeWindow(prefix, delta), full);
  }
  console.log(`${events[0].host} 共 ${events.length} 条事件，工具结果为 ${outcomes.join(", ")}，增量重放一致`);
}
