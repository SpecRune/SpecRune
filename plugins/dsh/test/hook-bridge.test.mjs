import test from "node:test";
import assert from "node:assert/strict";
import { EventEmitter } from "node:events";

import { HookBridge } from "../plugin.js";

const frame = (obj) => {
  const payload = Buffer.from(JSON.stringify(obj), "utf8");
  return Buffer.concat([
    Buffer.from(`Content-Length: ${payload.length}\r\n\r\n`, "utf8"),
    payload,
  ]);
};

const mockChild = () => {
  const child = new EventEmitter();
  child.stdout = new EventEmitter();
  child.stdin = {
    writes: [],
    write(chunk) {
      this.writes.push(chunk);
      return true;
    },
    end() {},
  };
  child.exitCode = null;
  child.killed = false;
  child.kill = () => {
    child.killed = true;
    return true;
  };
  return child;
};

test("成功响应清零失败计数，随后 stdout 收流不再把它加回来", async () => {
  const children = [];
  const warnings = [];
  const bridge = new HookBridge({
    spawnImpl: () => {
      const child = mockChild();
      children.push(child);
      queueMicrotask(() => {
        child.stdout.emit("data", frame({ pong: true }));
        // 成功帧之后，子进程退出并关闭 stdout，和真实的一次性 hook-serve 一致。
        child.exitCode = 0;
        child.emit("exit", 0);
        child.stdout.emit("close");
      });
      return child;
    },
    locate: () => "/fake/specrune",
    warning: (text) => warnings.push(text),
  });
  // 前两次真实失败之后再成功一次，计数必须归零。
  bridge.failures = 2;

  const result = await bridge.call("session.context", {}, "/repo");
  assert.deepEqual(result, { ok: true, value: { pong: true } });
  assert.equal(children.length, 1);
  assert.equal(children[0].killed, true);
  assert.equal(bridge.failures, 0);
  assert.equal(bridge.cooldownUntil, 0);
  assert.deepEqual(warnings, []);
});

test("一次真实超时只计一次失败，随后收流/退出不再追加", async () => {
  const children = [];
  const warnings = [];
  const bridge = new HookBridge({
    fallbackMs: 10,
    spawnImpl: () => {
      const child = mockChild();
      children.push(child);
      return child;
    },
    locate: () => "/fake/specrune",
    warning: (text) => warnings.push(text),
  });

  const result = await bridge.call("workflow.state", {}, "/repo");
  assert.deepEqual(result, { ok: false, reason: "timeout" });
  assert.equal(bridge.failures, 1);

  // 超时后宿主会 kill 子进程；清理阶段的 close/exit 不是新的失败。
  children[0].stdout.emit("close");
  children[0].emit("exit", null);
  await new Promise((resolve) => setTimeout(resolve, 70));

  assert.equal(bridge.failures, 1);
  assert.equal(bridge.cooldownUntil, 0);
  assert.deepEqual(warnings, []);
});

test("连续三次真实失败才进入 30 秒冷却并告警一次，冷却中不再派发", async () => {
  let now = 1_000;
  let spawnCount = 0;
  const warnings = [];
  const bridge = new HookBridge({
    spawnImpl: () => {
      spawnCount += 1;
      const child = mockChild();
      queueMicrotask(() => child.emit("error", new Error("boom")));
      return child;
    },
    locate: () => "/fake/specrune",
    warning: (text) => warnings.push(text),
    now: () => now,
  });

  for (let i = 0; i < 3; i += 1) {
    const result = await bridge.call("session.context", {}, "/repo");
    assert.deepEqual(result, { ok: false, reason: "dead" });
    assert.equal(bridge.lastFailure, "启动失败：boom");
  }
  assert.equal(spawnCount, 3);
  assert.equal(bridge.failures, 0);
  assert.equal(bridge.cooldownUntil, 1_000 + 30_000);
  assert.equal(warnings.length, 1);
  assert.match(warnings[0], /连续 3 次没能应答/);
  assert.match(warnings[0], /本轮原因：启动失败：boom/);
  assert.match(warnings[0], /\/fake\/specrune/);

  const duringCooldown = await bridge.call("session.context", {}, "/repo");
  assert.deepEqual(duringCooldown, {
    ok: false,
    reason: "dead",
    message: "启动失败：boom",
  });
  assert.equal(spawnCount, 3);

  now += 30_000;
  await bridge.call("session.context", {}, "/repo");
  assert.equal(spawnCount, 4);
  assert.equal(warnings.length, 1);
});
