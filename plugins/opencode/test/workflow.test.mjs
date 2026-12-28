import test from "node:test";
import assert from "node:assert/strict";
import { EventEmitter, on } from "node:events";
import { mkdirSync, mkdtempSync, readdirSync, readFileSync, realpathSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";

// SPECRUNE_BIN 指向 Node，插件每次在目标项目启动 node hook-serve，走实际的分帧和响应校验。
const bridge = String.raw`
const { appendFileSync, readFileSync } = require("node:fs");
let buf = Buffer.alloc(0);
process.stdin.on("data", chunk => {
  buf = Buffer.concat([buf, chunk]);
  const header = /^Content-Length: (\d+)\r\n\r\n/.exec(buf.toString());
  if (!header || buf.length < header[0].length + Number(header[1])) return;
  const req = JSON.parse(buf.subarray(header[0].length));
  appendFileSync("calls", JSON.stringify(req) + "\n");
  const { reject, ...context } = JSON.parse(readFileSync("capability"));
  const reply = req.method === "session.context" ? { ...context, stable: "stable", volatile: "volatile" }
    : req.method === "workflow.state" ? {
      protocol: 1, block: req.params.role === "subagent" ? "Status: delegated" : "breadcrumb: no_task, specrune task create",
    }
    : { protocol: 1, error: req.params.kind === reject ? "rejected" : undefined };
  const body = JSON.stringify({ id: req.id, ...reply });
  process.stdout.write("Content-Length: " + Buffer.byteLength(body) + "\r\n\r\n" + body);
});
`;

const supported = { protocol: 1, workflowReceipts: 1 };
const command = "specrune task current --json";
const call = (sessionID, id = "call_same", extra) => ({
  sessionID, id, messageID: "msg_same", tool: "shell", input: { command }, ...extra,
});
const completed = (exitCode = 0) => ({
  status: "completed",
  result: {
    output: { exitCode, output: "private-output" },
    metadata: { status: "completed", exit: exitCode },
    content: [{ type: "text", text: "private-output" }],
  },
});

function project() {
  const root = mkdtempSync(join(process.cwd(), "project-"));
  mkdirSync(join(root, "sub"));
  mkdirSync(join(root, ".specrune"));
  writeFileSync(join(root, "hook-serve"), bridge);
  writeFileSync(join(root, "calls"), "");
  const configure = value => writeFileSync(join(root, "capability"), JSON.stringify(value));
  configure(supported);
  const calls = () => readFileSync(join(root, "calls"), "utf8").trim().split("\n").filter(Boolean).map(line => JSON.parse(line));
  const records = () => calls().filter(r => r.method === "workflow.record").map(r => r.params);
  const disable = () => writeFileSync(join(root, ".specrune-disabled"), "");
  return { root, configure, disable, calls, records };
}

async function host(t, { legacy = false, disabled = false } = {}) {
  const { default: plugin } = await import("specrune-opencode/server");
  assert.equal(plugin.id, "specrune");
  const p = project();
  if (disabled) p.disable();
  const location = { directory: join(p.root, "sub") };
  const hooks = new Map();
  function hook(name, handler) {
    if (legacy && name === "execute.after") throw new Error("unknown hook");
    assert.ok(!hooks.has(name), `重复注册 ${name}`);
    hooks.set(name, handler);
  }
  const emit = (name, ev) => hooks.get(name)?.(ev);
  const session = { hook, get: async ({ sessionID }) => ({ id: sessionID, location }) };
  const events = new EventEmitter();
  async function* subscribe({ signal }) {
    for await (const [event, done] of on(events, "event", { signal })) {
      yield event;
      done();
    }
  }

  // OpenCode 2.6.7 的 create.before 没有会话或调用 ID，只有包裹它的 execute 知道归属。
  const executions = new WeakMap();
  const shell = {
    async execute(input, { signal }) {
      const run = executions.get(signal);
      await run.wait?.();
      const ev = { command: input.command, cwd: run.cwd ?? input.workdir ?? location.directory, env: { KEEP: "host" } };
      await emit("create.before", ev);
      run.created = ev;
      if (run.extra) await emit("create.before", run.extra);
      if (run.abort) {
        run.controller.abort();
        throw signal.reason;
      }
      return run.result;
    },
  };
  const tool = { hook };
  if (!legacy) tool.transform = edit => edit({
    update(name, change) {
      assert.equal(name, "shell");
      change(shell);
    },
  });
  const cleanup = await plugin.setup({ location, session, tool, shell: { hook }, event: { subscribe } });
  const close = async () => cleanup?.();
  t.after(close);
  const before = ev => emit("execute.before", ev);
  const after = (ev, reply = completed()) => emit("execute.after", { ...ev, ...reply });
  async function execute(ev, reply = completed(), options = {}) {
    const { sessionID, id, messageID, input } = ev;
    const run = { controller: new AbortController(), result: reply.result, ...options };
    const { signal } = run.controller;
    executions.set(signal, run);
    const execution = shell.execute(input, { id, messageID, sessionID, signal });
    if (run.abort) await assert.rejects(execution, err => err === signal.reason);
    else assert.equal(await execution, reply.result);
    return run.created;
  }
  async function run(ev, reply = completed(), options) {
    await before(ev);
    const created = ev.tool === "shell" ? await execute(ev, reply, options) : undefined;
    await after(ev, reply);
    return created;
  }
  return {
    ...p, location, session, hooks, emit, close, before, execute, after, run,
    tickets: join(p.root, ".specrune", ".runtime", "shell-tickets"),
    async context(sessionID) {
      const ev = { sessionID, system: [], messages: [] };
      await emit("prompt", { sessionID, prompt: { text: "会话输入" } });
      await emit("context", ev);
      return ev;
    },
    idle: sessionID => emit("experimental.idle", { sessionID, background: [] }),
    interrupt: sessionID => new Promise(done => {
      assert.ok(events.emit("event", { type: "session.execution.interrupted", data: { sessionID } }, done));
    }),
  };
}

function checkInjection(ev) {
  assert.equal(ev.system.length, 1);
  assert.match(ev.system[0].text, /stable/);
  assert.doesNotMatch(ev.system[0].text, /volatile|breadcrumb/);
  assert.equal(ev.messages.length, 1);
  assert.equal(ev.messages[0].role, "user");
  assert.match(ev.messages[0].content[0].text, /volatile[\s\S]*breadcrumb/);
}

const ts = process.features.typescript || process.execArgv.includes("--experimental-strip-types");
test("OpenCode 工作流回执", { skip: !ts && "加载 TS 需 Node ≥ 22.6 开启 --experimental-strip-types，CI 用 Node 24" }, async t => {
  const cwd = process.cwd();
  const env = process.env;
  const home = realpathSync(mkdtempSync(join(tmpdir(), "specrune-opencode-")));
  t.after(() => {
    process.chdir(cwd);
    process.env = env;
    rmSync(home, { recursive: true, force: true, maxRetries: 3 });
  });
  process.chdir(home);
  process.env = { ...env, HOME: home, USERPROFILE: home, SPECRUNE_BIN: process.execPath, SPECRUNE_AUTO_UPDATE: "0" };
  delete process.env.SPECRUNE_REPO;
  delete process.env.SPECRUNE_CONTEXT_ID;
  delete process.env.SPECRUNE_PLUGIN_DEBUG;
  const stderr = t.mock.method(process.stderr, "write", () => true);

  await t.test("同目录两个会话并发执行相同命令和调用 ID，身份只进本次环境，按真实退出码配对", async t => {
    const h = await host(t);
    mkdirSync(h.tickets, { recursive: true });
    const other = join(h.tickets, "other.json");
    writeFileSync(other, "untouched");
    const a = call("ses_A"), b = call("ses_B");
    const contexts = await Promise.all([h.context(a.sessionID), h.context(b.sessionID)]);
    contexts.forEach(checkInjection);
    await Promise.all([h.before(a), h.before(b)]);
    // 两个执行都进入 transform 后才放行，防止串行夹具掩盖共享变量串号。
    const both = Promise.withResolvers();
    let count = 0;
    function wait() {
      if (++count === 2) both.resolve();
      return both.promise;
    }
    const extra = { command, cwd: h.root, env: {} };
    const shells = await Promise.all([h.execute(a, completed(7), { wait, extra }), h.execute(b, completed(), { wait })]);
    assert.deepEqual(extra.env, {}, "同一执行链派生的其他 shell 不能复用身份");
    for (const [i, ev] of [a, b].entries()) {
      assert.deepEqual(ev.input, { command });
      assert.deepEqual(shells[i], {
        command, cwd: h.location.directory,
        env: { KEEP: "host", SPECRUNE_CONTEXT_ID: "opencode_" + ev.sessionID, SPECRUNE_PLATFORM: "opencode" },
      });
    }
    const unrelated = { command, cwd: h.root, env: {} };
    await h.emit("create.before", unrelated);
    assert.deepEqual(unrelated.env, {});
    assert.equal(process.env.SPECRUNE_CONTEXT_ID, undefined);
    assert.deepEqual(readdirSync(h.tickets), ["other.json"]);
    assert.equal(readFileSync(other, "utf8"), "untouched");
    assert.ok(!h.records().some(r => r.kind === "end"), "宿主尚未确认执行结果");
    await h.after(b);
    await h.after(a, completed(7));
    await Promise.all([h.idle(a.sessionID), h.idle(b.sessionID)]);
    const records = h.records();
    assert.equal(records.length, 8);
    const operations = new Set();
    for (const [ev, outcome] of [[a, "failed"], [b, "succeeded"]]) {
      const scope = { repoRoot: h.root, contextKey: "opencode_" + ev.sessionID };
      const group = records.filter(r => r.contextKey === scope.contextKey);
      const operation = group[1]?.operation;
      assert.match(operation, /^[0-9a-f]{32}$/);
      operations.add(operation);
      assert.deepEqual(group, [
        { ...scope, kind: "active" },
        { ...scope, kind: "begin", action: "tool", operation },
        { ...scope, kind: "end", operation, outcome },
        { ...scope, kind: "stop" },
      ]);
    }
    assert.equal(operations.size, 2);
  });

  await t.test("重复、乱序和迟到的事件不重发，跨消息复用 ID 时逆序完成各自配对", async t => {
    const h = await host(t);
    const first = call("main"), next = { ...first, messageID: "msg_next" };
    checkInjection(await h.context("main"));
    checkInjection(await h.context("main"));
    await h.after(call("main", "orphan"));
    await h.run({ ...first, id: undefined });
    await h.run({ ...first, messageID: undefined });
    await h.before(first);
    await h.execute(first);
    await h.run(next, completed(7));
    await h.after(next);
    await h.after(first);
    await h.run(first);
    await h.idle("main");
    await h.idle("main");
    await h.after(first);
    const records = h.records();
    assert.deepEqual(records.map(r => r.outcome ?? r.kind), ["active", "begin", "begin", "failed", "succeeded", "stop"]);
    assert.notEqual(records[1].operation, records[2].operation);
    assert.equal(records[3].operation, records[2].operation);
    assert.equal(records[4].operation, records[1].operation);
  });

  await t.test("后台、缺损或矛盾结果和子代理派发不计成功，宿主中止时按信号取消并停止", async t => {
    const h = await host(t);
    await h.context("main");
    await h.run(call("main", "background", { input: { command, background: true } }), {
      status: "completed", result: { output: { shellID: "sh_id", exitCode: null }, metadata: { status: "running", shellID: "sh_id" } },
    });
    await h.run(call("main", "missing"), { status: "completed" });
    await h.run(call("main", "conflict"), { status: "completed", result: { output: { exitCode: 0 }, metadata: { exit: 7 } } });
    await h.run(call("main", "no-code"), { status: "completed", result: { metadata: { status: "completed", exit: 0 } } });
    await h.run(call("main", "child", { tool: "subagent", input: { agent: "general" } }), {
      status: "completed", result: { content: [] },
    });
    const error = { status: "error", error: { _tag: "Tool.Error" } };
    await h.run(call("main", "failure"), error);
    await h.run(call("main", "abort"), error, { abort: true });
    const canceled = h.records();
    assert.equal(canceled.at(-1).kind, "stop", "中止后宿主可能在 idle 或中断事件前退出");
    await h.run(call("main", "late"));
    await h.interrupt("main");
    await h.idle("main");
    assert.deepEqual(h.records(), canceled);
    assert.deepEqual(h.records().filter(r => r.kind === "end").map(r => r.outcome), [
      "unknown", "unknown", "unknown", "unknown", "unknown", "failed", "canceled",
    ]);
  });

  await t.test("仅收到中断事件也要停止，下次上下文才可重新接收工具", async t => {
    const h = await host(t);
    const lookup = Promise.withResolvers();
    const get = h.session.get;
    h.session.get = () => lookup.promise;
    const pending = h.emit("context", { sessionID: "main", system: [], messages: [] });
    await h.interrupt("main");
    lookup.resolve({ id: "main", location: h.location });
    await pending;
    assert.deepEqual(h.records(), [], "中断前发起的上下文查询不能重新激活会话");
    h.session.get = get;
    const interrupted = call("main");
    await h.context("main");
    await h.before(interrupted);
    await h.execute(interrupted);
    await h.interrupt("main");
    await h.after(interrupted);
    await h.run(call("main", "late"));
    assert.deepEqual(h.records().map(r => r.kind), ["active", "begin", "stop"]);
    await h.context("main");
    await h.run(call("main", "read", { tool: "read", input: {} }), { status: "completed", result: { content: [] } });
    await h.idle("main");
    assert.deepEqual(h.records().slice(3).map(r => r.outcome ?? r.kind), ["active", "begin", "succeeded", "stop"]);
  });

  await t.test("宿主关闭后丢弃缺失完成通知的请求与迟到结果", async t => {
    const h = await host(t);
    const ev = call("main");
    await h.context("main");
    await h.before(ev);
    await h.execute(ev);
    await h.close();
    await h.after(ev);
    await h.run(call("main", "late"));
    assert.deepEqual(h.records().map(r => r.kind), ["active", "begin", "stop"]);
  });

  await t.test("已确认的子会话在后续查询失败时保留委派提示和角色技能", async t => {
    const h = await host(t);
    for (const get of [
      async () => ({ id: "child", parentID: "main", location: h.location }),
      async () => { throw new Error("offline"); }, async () => undefined,
    ]) {
      h.session.get = get;
      const ev = await h.context("child");
      const text = ev.messages[0].content[0].text;
      assert.doesNotMatch(text, /no_task|specrune task create/);
      assert.match(text, /Status: delegated/);
      assert.match(ev.system[1].text, /specrune-before-dev/);
      await h.run(call("child"));
      await h.idle("child");
    }
    const states = h.calls().filter(r => r.method === "workflow.state");
    assert.deepEqual(states.map(r => r.params.role), ["subagent", "subagent", "subagent"]);
    assert.deepEqual(h.records(), []);

    const other = project();
    h.location.directory = other.root;
    h.session.get = async () => ({ id: "child", location: h.location });
    const main = await h.context("child");
    checkInjection(main);
    assert.match(main.messages[0].content[0].text, /no_task/);
    assert.equal(other.records()[0]?.kind, "active");
  });

  await t.test("身份缺失、错配或无法核实时不提供主任务证据", async t => {
    const h = await host(t);
    const { location } = h;
    for (const get of [
      undefined, async () => { throw new Error("offline"); }, async () => ({ id: "main" }),
      async () => ({ id: "other", location }), async () => ({ id: "main", location: { directory: project().root } }),
    ]) {
      h.session.get = get;
      await h.context("main");
      await h.run(call("main"));
      await h.idle("main");
    }
    h.session.get = async ({ sessionID }) => ({ id: sessionID, location });
    for (const id of ["", "process_123", "bad/id"]) {
      await h.context(id);
      const shell = await h.run(call(id));
      assert.equal(shell.env.SPECRUNE_CONTEXT_ID, undefined);
    }
    assert.deepEqual(h.records(), []);
  });

  await t.test("其他工作树的 workdir、实际 shell cwd 及项目切换不记入原任务", async t => {
    const h = await host(t);
    const other = project();
    await h.context("main");
    await h.run(call("main", "elsewhere", { input: { command, workdir: other.root } }));
    await h.run(call("main", "redirect"), completed(), { cwd: other.root });
    const late = call("main", "late");
    await h.before(late);
    await h.execute(late);
    h.location.directory = other.root;
    await h.after(late);
    assert.equal(h.records()[0]?.kind, "active");
    assert.ok(!h.records().some(r => r.outcome === "succeeded"));
    assert.deepEqual(other.records(), []);
    checkInjection(await h.context("main"));
    await h.run(call("main", "local"));
    await h.idle("main");
    assert.deepEqual(other.records().map(r => r.outcome ?? r.kind), ["active", "begin", "succeeded", "stop"]);
    for (const r of other.records()) assert.equal(r.repoRoot, other.root);
  });

  await t.test("旧 CLI 仍注入并显式绑定，协议、能力或响应身份不匹配时停发回执", async t => {
    const h = await host(t);
    for (const capability of [
      { protocol: 1 }, { workflowReceipts: 1 }, { ...supported, protocol: 2 }, { ...supported, id: 2 },
      { ...supported, workflowReceipts: "1" }, { ...supported, workflowReceipts: 2 }, { ...supported, error: "offline" },
    ]) {
      h.configure(capability);
      const ev = await h.context("main");
      if (!capability.workflowReceipts) checkInjection(ev);
      const shell = await h.run(call("main"));
      assert.equal(shell.env.SPECRUNE_CONTEXT_ID, "opencode_main");
      await h.idle("main");
      assert.deepEqual(h.records(), [], JSON.stringify(capability));
    }
  });

  await t.test("开始回执被拒不补发结果，下一轮重新核实能力", async t => {
    const h = await host(t);
    h.configure({ ...supported, reject: "begin" });
    await h.context("main");
    await h.run(call("main"));
    assert.deepEqual(h.records().map(r => r.kind), ["active", "begin"]);
    h.configure({ protocol: 1 });
    checkInjection(await h.context("main"));
    await h.run(call("main", "next"));
    await h.idle("main");
    assert.deepEqual(h.records().map(r => r.kind), ["active", "begin"]);
  });

  await t.test("启动前停用不注册钩子，运行中停用停止注入、审计和回执", async t => {
    const disabled = await host(t, { disabled: true });
    assert.equal(disabled.hooks.size, 0);
    const h = await host(t);
    await h.context("main");
    const pending = call("main");
    await h.before(pending);
    await h.execute(pending);
    assert.match(String(stderr.mock.calls.at(-1).arguments[0]), /specrune-audit/);
    const count = stderr.mock.callCount();
    const calls = h.calls();
    h.disable();
    await h.after(pending);
    const ev = await h.context("main");
    assert.deepEqual([ev.system, ev.messages], [[], []]);
    await h.run(call("main", "disabled"));
    await h.idle("main");
    assert.equal(stderr.mock.callCount(), count);
    assert.deepEqual(h.calls(), calls);
  });

  await t.test("缺少单次环境钩子的旧宿主保留兼容票据，中途停用不影响显式命令", async t => {
    const h = await host(t, { legacy: true });
    checkInjection(await h.context("legacy"));
    assert.deepEqual(h.records(), []);
    const calls = h.calls();
    h.disable();
    await h.before(call("main", "ignored", { input: { command: "foo-specrune task start other" } }));
    const cmd = "bin\\specrune.exe task start alpha && ./specrune task current; specrune task finish; specrune session record";
    await h.before(call("legacy", "tool", { input: { command: cmd, workdir: h.location.directory } }));
    assert.deepEqual(readdirSync(h.tickets), ["opencode_legacy.json"]);
    const ticket = JSON.parse(readFileSync(join(h.tickets, "opencode_legacy.json")));
    assert.equal(ticket.context_key, "opencode_legacy");
    assert.equal(ticket.cwd, h.location.directory);
    assert.equal(ticket.expires_at_epoch - ticket.created_at_epoch, 30);
    assert.deepEqual(ticket.subcommands, [
      { name: "start", task_ref: "alpha" }, { name: "current" }, { name: "finish" }, { name: "record" },
    ]);
    assert.deepEqual(h.calls(), calls);
  });
});
