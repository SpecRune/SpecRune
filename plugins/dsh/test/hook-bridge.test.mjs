import test from "node:test";
import assert from "node:assert/strict";
import { EventEmitter } from "node:events";
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";

import { apply, HookBridge } from "../plugin.js";

test("只为同一项目主会话新领取的用户消息上报一次，旧桥或上报失败不影响注入", async (t) => {
  const root = mkdtempSync(join(tmpdir(), "dsh-activity-"));
  t.after(() => rmSync(root, { recursive: true, force: true }));
  mkdirSync(join(root, ".specrune"));
  writeFileSync(join(root, ".specrune", "workflow.md"), "");
  const handlers = {};
  const records = [];
  const prompts = [];
  const frame = { id: 1, protocol: 1, workflowReceipts: 1, stable: "stable" };
  t.mock.method(HookBridge.prototype, "call", async (method, params) => {
    if (method === "workflow.state") prompts.push(params.prompt);
    if (method === "workflow.record") {
      records.push(params);
      throw new Error("unavailable");
    }
    return { ok: true, value: method === "session.context" ? frame : { block: "crumb" } };
  });
  apply({
    on: (name, fn) => { handlers[name] = fn; },
    systemPrompt: { section() {}, context() {}, getSectionOrder: () => 1 },
  }, { autoInstallSkills: false, quarantineLegacy: "off" });
  const session = { id: "session-abc", header: { cwd: root } };
  const agent = { session };
  const claim = (kind = "user") => handlers["agent/inbox/claimed"]({
    agent, message: { source: { kind }, content: [{ type: "text", text: "SECRET" }] },
  });
  const assemble = async () => {
    const assembly = { sections: [{ name: "specrune:stable" }], contexts: [{ name: "specrune:volatile" }] };
    await handlers["system-prompt/assemble"](assembly, { agent }, () => assembly);
    assert.match(assembly.sections[0].text, /stable/);
    assert.match(assembly.contexts[0].text, /crumb/);
  };
  claim("skill-invocation");
  await assemble();
  claim();
  await assemble();
  await assemble();
  assert.deepEqual(records, [{ kind: "active", repoRoot: root, contextKey: "dsh_abc" }]);

  session.header.origin = "subagent";
  claim();
  await assemble();
  delete session.header.origin;
  await assemble();
  for (const version of [undefined, 2]) {
    frame.workflowReceipts = version;
    claim();
    await assemble();
  }
  frame.workflowReceipts = 1;
  await assemble();
  claim();
  const nested = join(root, "nested");
  mkdirSync(join(nested, ".git"), { recursive: true });
  session.header.cwd = nested;
  await assemble();
  session.header.cwd = root;
  await assemble();
  assert.equal(records.length, 1);
  handlers["agent/inbox/claimed"]({
    agent, message: { source: { kind: "user" }, content: [{ type: "image", data: "SECRET" }] },
  });
  await assemble();
  await assemble();
  assert.deepEqual(records.slice(1), [{ kind: "active", repoRoot: root, contextKey: "dsh_abc" }]);
  assert.deepEqual(prompts.slice(-2), ["", ""]);
});

test("DSH 同号会话切换目录或子角色时丢弃旧提示和易变段", async (t) => {
  const tmp = mkdtempSync(join(tmpdir(), "dsh-context-"));
  t.after(() => rmSync(tmp, { recursive: true, force: true }));
  const [a, b, c] = ["A", "B", "C"].map(name => join(tmp, name));
  for (const dir of [a, b]) {
    mkdirSync(join(dir, ".specrune"), { recursive: true });
    writeFileSync(join(dir, ".specrune", "workflow.md"), "");
  }
  mkdirSync(c);
  const handlers = {};
  const prompts = [];
  const records = [];
  let provider;
  let delayed;
  let delayedMethod = "session.context";
  const bridge = t.mock.method(HookBridge.prototype, "call", async (method, params) => {
    if (method === delayedMethod && params.repoRoot === a && delayed) await delayed;
    if (method === "workflow.state") {
      prompts.push(params.prompt);
      if (params.prompt === "SKIP") return { ok: true, value: { skipped: true } };
      return { ok: true, value: { block: (params.repoRoot === a ? "A-" : "B-") + (params.role || "main") } };
    }
    if (method === "workflow.record") records.push(params.repoRoot);
    return { ok: true, value: { id: 1, protocol: 1, workflowReceipts: 1, stable: "STABLE" } };
  });
  apply({
    on: (name, fn) => { handlers[name] = fn; },
    systemPrompt: { section() {}, context(p) { provider = p; }, getSectionOrder: () => 1 },
  }, { autoInstallSkills: false, quarantineLegacy: "off" });
  const session = { id: "session-abc", header: { cwd: a } };
  const context = { agent: { session } };
  const claim = text => handlers["agent/inbox/claimed"]({
    ...context, message: { source: { kind: "user" }, content: [{ type: "text", text }] },
  });
  const refresh = () => provider.text(context);
  const assemble = async () => {
    const assembly = { sections: [], contexts: [{ name: provider.name, text: refresh() }] };
    await handlers["system-prompt/assemble"](assembly, context, () => assembly);
    assert.equal(assembly.contexts[0].text, refresh());
  };
  claim("A-SECRET");
  session.header.cwd = b;
  await assemble();
  assert.match(refresh(), /B-main/);
  session.header.cwd = a;
  await assemble();
  assert.deepEqual(prompts, ["", ""]);
  assert.deepEqual(records, []);

  claim("A-USED");
  await assemble();
  await assemble();
  assert.deepEqual(prompts.slice(-2), ["A-USED", "A-USED"]);
  session.header.cwd = b;
  assert.equal(refresh(), "");
  await assemble();
  assert.equal(prompts.at(-1), "");
  assert.match(refresh(), /B-main/);

  session.header.cwd = c;
  assert.equal(refresh(), "");
  await assemble();
  session.header.cwd = b;
  assert.equal(refresh(), "");
  await assemble();
  assert.equal(prompts.at(-1), "");

  claim("MAIN");
  session.header.origin = "subagent";
  assert.equal(refresh(), "");
  await assemble();
  assert.equal(prompts.at(-1), "");
  assert.match(refresh(), /B-subagent/);
  claim("CHILD");
  await assemble();
  assert.equal(prompts.at(-1), "CHILD");
  delete session.header.origin;
  assert.equal(refresh(), "");
  await assemble();
  assert.equal(prompts.at(-1), "");
  claim("BEFORE-DISABLE");
  const marker = join(b, ".specrune-disabled");
  writeFileSync(marker, "");
  await assemble();
  assert.equal(refresh(), "");
  rmSync(marker);
  await assemble();
  assert.equal(prompts.at(-1), "");
  assert.deepEqual(records, [a]);

  // A 的旧组装最后才返回，不能覆盖或清除 B 已经写入的易变段。
  let resume;
  delayed = new Promise(resolve => { resume = resolve; });
  const old = { agent: { session: { id: session.id, header: { cwd: a } } } };
  const assembly = { sections: [], contexts: [] };
  const first = handlers["system-prompt/assemble"](assembly, old, () => assembly);
  await Promise.resolve(); // A 已通过 next，正在等待桥返回。
  await assemble();
  assert.match(refresh(), /B-main/);
  resume();
  await first;
  assert.match(refresh(), /B-main/);

  // 若 A 卡在更早的 next，恢复时也不能消费或清除同号会话 B 的新消息。
  for (const assembled of [false, true]) {
    await t.test(assembled ? "A 等待 next 时 B 已组装" : "A 等待 next 时 B 已领取", async () => {
      const before = records.length;
      const start = prompts.length;
      const pending = handlers["system-prompt/assemble"](assembly, old, () => new Promise(resolve => { resume = resolve; }));
      claim("B-NEW");
      if (assembled) await assemble();
      resume(assembly);
      await pending;
      assert.equal(provider.text(old), ""); // 旧 A 同步刷新不得清除 B 的提示或易变段。
      if (!assembled) await assemble();
      assert.match(refresh(), /B-main/);
      assert.deepEqual(prompts.slice(start), ["B-NEW"]);
      assert.deepEqual(records.slice(before), [b]);
    });
  }

  session.header.cwd = a;
  await t.test("同会话新消息跳过面包屑后，上轮回执晚返回不能恢复旧内容", async () => {
    delayedMethod = "workflow.record";
    delayed = new Promise(resolve => { resume = resolve; });
    claim("FIRST");
    const pending = assemble();
    await new Promise(resolve => setImmediate(resolve));
    assert.equal(bridge.mock.calls.at(-1).arguments[0], "workflow.record");
    delayed = undefined;
    claim("SKIP");
    await assemble();
    assert.equal(refresh(), "");
    resume();
    await pending;
    assert.equal(refresh(), "");

    claim("NEXT");
    await assemble();
    assert.match(refresh(), /A-main/);
    claim("SKIP");
    assert.equal(refresh(), "");
  });

  for (const [stage, method, expectedCalls] of [
    ["next", undefined, 0],
    ["bridge", "session.context", 2],
    ["record", "workflow.record", 3],
  ]) {
    await t.test("等待 " + stage + " 时禁用项目，重新启用后不恢复旧提示", async () => {
      await assemble();
      claim("DISABLED");
      const before = bridge.mock.callCount();
      const count = records.length;
      const output = {
        sections: [{ name: "specrune:stable", text: "" }],
        contexts: [{ name: provider.name, text: refresh() }],
      };
      const gate = new Promise(resolve => { resume = resolve; });
      delayedMethod = method;
      delayed = gate;
      const pending = handlers["system-prompt/assemble"](output, context, () => stage === "next" ? gate : output);
      await new Promise(resolve => setImmediate(resolve));
      assert.equal(bridge.mock.callCount() - before, expectedCalls);
      const disabled = join(a, ".specrune-disabled");
      writeFileSync(disabled, "");
      resume(output);
      await pending;
      const calls = bridge.mock.callCount() - before;
      const cached = refresh();
      rmSync(disabled);
      await assemble();
      assert.deepEqual({
        calls, stable: output.sections[0].text, volatile: output.contexts[0].text, cached,
        resumedPrompt: prompts.at(-1), records: records.slice(count),
      }, {
        calls: expectedCalls, stable: "", volatile: "", cached: "", resumedPrompt: "",
        records: stage === "record" ? [a] : [],
      });
      assert.match(refresh(), /A-main/);
    });
  }
});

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
