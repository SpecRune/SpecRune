import test from "node:test";
import assert from "node:assert/strict";
import { EventEmitter } from "node:events";
import { copyFileSync, mkdirSync, mkdtempSync, readFileSync, realpathSync, rmSync, symlinkSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";
import { pathToFileURL } from "node:url";
import { EXTENSION_REL, templateFiles } from "../src/install.mjs";

const extension = new URL("../src/extension.ts", import.meta.url);

// 与 bridge_parity.mjs 一样，SPECRUNE_BIN 指向 Node，让扩展在实际项目根运行 node hook-serve。
const bridge = String.raw`
const { appendFileSync, readFileSync, writeFileSync } = require("node:fs");
// POSIX 入口直接链接到 Node，argv0 保留实际启动的链接路径。
if (process.argv0 === require("node:path").resolve("bin", "specrune")) writeFileSync("used-path", "path");
let buf = Buffer.alloc(0);
process.stdin.on("data", chunk => {
  buf = Buffer.concat([buf, chunk]);
  const header = /^Content-Length: (\d+)\r\n\r\n/.exec(buf.toString());
  if (!header || buf.length < header[0].length + Number(header[1])) return;
  const req = JSON.parse(buf.subarray(header[0].length).toString());
  appendFileSync("calls", JSON.stringify(req) + "\n");
  const { reject, ...context } = JSON.parse(readFileSync("capability", "utf8"));
  const reply = req.method === "session.context" ? { ...context, text: req.params.mode }
    : req.method === "workflow.state" ? { protocol: 1, block: "breadcrumb" }
    : { protocol: 1, error: req.params.kind === reject ? "rejected" : undefined };
  const body = JSON.stringify({ id: req.id, ...reply });
  process.stdout.write("Content-Length: " + Buffer.byteLength(body) + "\r\n\r\n" + body);
});
`;

async function host(entries = [extension], bus = new EventEmitter()) {
  const handlers = new Map();
  const events = {
    emit: (name, data) => bus.emit(name, data),
    on(name, handler) {
      bus.on(name, handler);
      return () => bus.off(name, handler);
    },
  };
  for (const entry of entries) {
    const { default: install } = await import(entry);
    await install({
      events,
      on(type, handler) {
        assert.ok(!handlers.has(type), `重复注册 ${type}`);
        handlers.set(type, handler);
        return () => handlers.delete(type);
      },
      getActiveTools: () => ["bash"],
      sendMessage: () => assert.fail("不应追加消息"),
      sendUserMessage: () => assert.fail("不应触发续轮"),
    });
  }
  return (ctx, type, data) => handlers.get(type)?.({ type, ...data }, ctx);
}

const supported = { protocol: 1, workflowReceipts: 1 };

function session(dispatch, id = "main", capability = supported, {
  root = mkdtempSync(join(process.cwd(), "project-")), initialized = true,
} = {}) {
  const cwd = join(root, "sub");
  mkdirSync(cwd);
  if (initialized) mkdirSync(join(root, ".specrune"), { recursive: true });
  writeFileSync(join(root, "hook-serve"), bridge);
  writeFileSync(join(root, "calls"), "");
  const configure = value => writeFileSync(join(root, "capability"), JSON.stringify(value));
  configure(capability);
  const abort = new AbortController();
  const ctx = {
    cwd, signal: abort.signal,
    isProjectTrusted: () => true,
    sessionManager: { getSessionId: () => id, getHeader: () => ({ id }) },
  };
  const emit = (type, data) => dispatch(ctx, type, data);
  const calls = () => readFileSync(join(root, "calls"), "utf8").split("\n").filter(Boolean).map(line => JSON.parse(line));
  const records = () => calls().filter(r => r.method === "workflow.record").map(r => r.params);
  const input = { command: "echo private-input" };
  const content = [{ type: "text", text: "private-output" }];
  return {
    root, ctx, abort, emit, calls, records, input, configure,
    async start(reason = "startup") {
      if (reason) await emit("session_start", { reason });
      const sections = {};
      const reply = await emit("before_agent_start", {
        messageType: "user", prompt: "private-prompt", systemPrompt: "Pi", systemPromptOptions: { sections },
      });
      await emit("agent_start");
      return { sections, message: reply?.message };
    },
    begin: toolCallId => emit("tool_execution_start", { toolCallId, toolName: "bash", args: { ...input } }),
    shell: toolCallId => emit("tool_call", { toolCallId, toolName: "bash", input }),
    end: (toolCallId, extra) => emit("tool_execution_end", {
      toolCallId, toolName: "bash", durationMs: 0, result: { content }, isError: false, ...extra,
    }),
    async settle() {
      const aborted = abort.signal.aborted;
      await emit("agent_end", { messages: [] });
      const result = await emit("agent_before_settle", { outcome: aborted ? "aborted" : "completed" });
      assert.ok(!result?.continue, "不应触发续轮");
      await emit("agent_settled", { aborted });
    },
  };
}

const ts = process.features.typescript || process.execArgv.includes("--experimental-strip-types");
test("Pi 工作流回执", { skip: !ts && "加载 TS 需 Node ≥ 22.6 开启 --experimental-strip-types，CI 用 Node 24" }, async t => {
  const cwd = process.cwd();
  const env = process.env;
  const home = realpathSync(mkdtempSync(join(tmpdir(), "specrune-pi-workflow-")));
  t.after(() => {
    process.chdir(cwd);
    process.env = env;
    rmSync(home, { recursive: true, force: true, maxRetries: 3 });
  });
  process.chdir(home);
  process.env = { ...env, HOME: home, USERPROFILE: home, SPECRUNE_BIN: process.execPath, SPECRUNE_AUTO_UPDATE: "0" };
  delete process.env.SPECRUNE_REPO;
  delete process.env.SPECRUNE_CONTEXT_ID;

  await t.test("从非项目目录启动后切换到受信会话，按目标目录注入、传递身份和投递", async () => {
    const dispatch = await host();
    const a = session(dispatch, "empty", supported, { root: home, initialized: false });
    a.ctx.cwd = home;
    assert.deepEqual(await a.start(), { sections: {}, message: undefined });
    await a.shell("empty");
    assert.equal(a.input.command, "echo private-input");
    assert.deepEqual(a.calls(), []);
    await a.emit("session_shutdown", { reason: "switch" });

    const b = session(dispatch, "target");
    const { sections, message } = await b.start("switch");
    assert.match(sections["specrune-context"], /stable/);
    assert.match(message.content, /volatile/);
    await b.begin("tool");
    await b.shell("tool");
    assert.match(b.input.command, /SPECRUNE_CONTEXT_ID='pi_target'/);
    await b.end("tool");
    await b.settle();
    assert.deepEqual(b.records().map(r => r.kind), ["active", "begin", "end", "stop"]);
    for (const { params } of b.calls()) {
      assert.equal(params.repoRoot, b.root);
      assert.equal(params.contextKey, "pi_target");
    }
    await b.emit("session_shutdown", { reason: "switch" });
    for (const id of ["disabled", "untrusted"]) {
      const s = session(dispatch, id);
      if (id === "disabled") writeFileSync(join(s.root, ".specrune-disabled"), "");
      else s.ctx.isProjectTrusted = () => false;
      assert.deepEqual(await s.start("switch"), { sections: {}, message: undefined });
      await s.shell("blocked");
      assert.equal(s.input.command, "echo private-input");
      await s.emit("session_shutdown", { reason: "switch" });
      assert.deepEqual(s.calls(), []);
    }
  });

  for (const scope of ["project", "global"]) {
    await t.test(`原生全局入口先加载且 PATH 无 CLI 时沿用受管 ${scope} 的 CLI`, async t => {
      const root = mkdtempSync(join(home, "managed-"));
      const previous = process.env;
      t.after(() => {
        process.chdir(home);
        process.env = previous;
      });
      process.chdir(root);
      process.env = { ...previous, PATH: "" };
      delete process.env.Path;
      delete process.env.SPECRUNE_BIN;
      const state = join(root, ".specrune", ".state", "plugins");
      mkdirSync(state, { recursive: true });
      if (scope === "project") {
        writeFileSync(join(state, "pi.json"), JSON.stringify({ cliPath: process.execPath }));
      }
      const native = join(home, `native-${scope}`, "src", "extension.ts");
      mkdirSync(dirname(native), { recursive: true });
      copyFileSync(extension, native);
      const pi = scope === "project" ? join(root, ".pi") : join(home, ".pi", "agent");
      const managed = join(pi, EXTENSION_REL);
      mkdirSync(dirname(managed), { recursive: true });
      const files = templateFiles(process.execPath, { targets: { scope } });
      writeFileSync(managed, files.find(f => f.rel === EXTENSION_REL).content);
      const dispatch = await host([pathToFileURL(native), pathToFileURL(managed)]);
      const s = session(dispatch, scope, supported, { root });
      const { sections, message } = await s.start();
      assert.match(sections["specrune-context"], /stable/);
      assert.match(message.content, /volatile/);
      await s.begin("tool");
      await s.end("tool");
      await s.settle();
      assert.deepEqual(s.records().map(r => r.kind), ["active", "begin", "end", "stop"]);

      // 用 PATH 入口留下标记，区分同样返回成功的显式覆盖、PATH 和受管路径。
      const bin = join(root, "bin");
      mkdirSync(bin);
      const used = join(root, "used-path");
      writeFileSync(used, "");
      if (process.platform === "win32") {
        writeFileSync(join(bin, "specrune.cmd"), `@echo off\r\necho path>used-path\r\n"${process.execPath}" %*\r\n`);
      } else {
        symlinkSync(process.execPath, join(bin, "specrune"));
      }
      process.env.PATH = bin;
      process.env.SPECRUNE_BIN = process.execPath;
      await s.start(null);
      await s.settle();
      assert.equal(readFileSync(used, "utf8"), "", "显式覆盖优先于 PATH");
      delete process.env.SPECRUNE_BIN;
      await s.start(null);
      await s.settle();
      assert.equal(readFileSync(used, "utf8").trim(), "path", "PATH 优先于受管路径");
      assert.equal(s.records().filter(r => r.kind === "stop").length, 3);

      if (scope === "project") {
        await s.emit("session_shutdown", { reason: "switch" });
        process.env.PATH = "";
        const other = session(dispatch, "other");
        assert.equal((await other.start("switch")).message, undefined);
        assert.deepEqual(other.calls(), [], "新项目不能沿用上一项目的 cliPath");
      }
    });
  }

  const { platformPackageName, cliBinaryName } = await import("../../../npm/cli/lib/platforms.cjs");
  const pkg = platformPackageName(process.platform, process.arch);
  const skip = (!pkg || !["x64", "arm64"].includes(process.arch)) && "当前平台没有对应的 npm 包";
  for (const nested of [false, true]) {
    for (const managedFirst of [false, true]) {
      const label = `${managedFirst ? "受管项目" : "原生全局"}入口先加载，${nested ? "嵌套" : "提升"}平台包`;
      await t.test(`${label}仅用于所属项目`, { skip }, async t => {
        const previous = process.env;
        t.after(() => { process.env = previous; });
        process.env = { ...previous, PATH: "" };
        delete process.env.Path;
        delete process.env.SPECRUNE_BIN;
        const root = mkdtempSync(join(home, "legacy-"));
        mkdirSync(join(root, ".specrune"));
        const modules = join(root, "node_modules");
        const base = nested ? join(modules, "specrune", "node_modules") : modules;
        const bin = join(base, pkg, "bin", cliBinaryName(process.platform));
        mkdirSync(dirname(bin), { recursive: true });
        if (process.platform === "win32") copyFileSync(process.execPath, bin);
        else symlinkSync(process.execPath, bin);

        const native = join(home, "native.ts");
        const managed = join(root, ".pi", EXTENSION_REL);
        mkdirSync(dirname(managed), { recursive: true });
        copyFileSync(extension, native);
        copyFileSync(extension, managed);
        const entries = [pathToFileURL(native), pathToFileURL(managed)];
        const dispatch = await host(managedFirst ? entries.reverse() : entries);
        const s = session(dispatch, "legacy", supported, { root });
        const { sections, message } = await s.start();
        assert.match(sections["specrune-context"], /stable/);
        assert.match(message.content, /volatile/);
        await s.settle();
        assert.deepEqual(s.records().map(r => r.kind), ["active", "stop"]);

        await s.emit("session_shutdown", { reason: "switch" });
        const other = session(dispatch, "other");
        assert.equal((await other.start("switch")).message, undefined);
        assert.deepEqual(other.calls(), [], "切换后不能沿用旧项目的平台包");
      });
    }
  }

  mkdirSync(".specrune");
  await t.test("原生和受管入口共享总线只注册一次，工具逆序完成按 ID 配对，重复事件不重发", async () => {
    const bus = new EventEmitter();
    const s = session(await host([extension, `${extension}?copy`], bus));
    const { sections, message } = await s.start();
    assert.match(sections["specrune-context"], /stable/);
    assert.match(message.content, /breadcrumb[\s\S]*volatile/);
    await s.begin("first");
    await s.shell("first");
    assert.match(s.input.command, /SPECRUNE_CONTEXT_ID='pi_main'/);
    assert.equal((await s.start()).message, undefined, "重发启动事件不应重复追加易变段");
    await s.begin("first");
    await s.begin("second");
    await s.shell("second");
    await s.emit("tool_result", { toolCallId: "second", toolName: "bash", input: s.input, content: [], isError: true });
    await s.end("second", { isError: true });
    await s.end("second");
    await s.end("first");
    await s.begin("first");
    await s.end("first");
    await s.settle();
    await s.settle();
    await s.emit("session_shutdown", { reason: "reload" });
    const records = s.records();
    const [a, b] = records.filter(r => r.kind === "begin").map(r => r.operation);
    for (const op of [a, b]) assert.match(op, /^[0-9a-f]{32}$/);
    assert.notEqual(a, b);
    const scope = { repoRoot: s.root, contextKey: "pi_main" };
    assert.deepEqual(records, [
      { ...scope, kind: "active" },
      { ...scope, kind: "begin", action: "tool", operation: a },
      { ...scope, kind: "begin", action: "tool", operation: b },
      { ...scope, kind: "end", operation: b, outcome: "failed" },
      { ...scope, kind: "end", operation: a, outcome: "succeeded" },
      { ...scope, kind: "stop" },
    ]);
    const next = session(await host([extension], bus));
    await next.start("reload");
    await next.settle();
    assert.deepEqual(next.records().map(r => r.kind), ["active", "stop"]);
  });

  await t.test("缺失、未知、错误类型或报错的能力不启用回执，旧 CLI 仍能注入", async () => {
    for (const capability of [
      { protocol: 1 }, { workflowReceipts: 1 }, { ...supported, protocol: 2 }, { ...supported, id: 2 },
      { ...supported, workflowReceipts: 2 }, { ...supported, workflowReceipts: "1" }, { ...supported, error: "offline" },
    ]) {
      const s = session(await host(), "old", capability);
      const { sections, message } = await s.start();
      assert.ok(s.calls().some(r => r.method === "session.context"));
      if (!capability.workflowReceipts) {
        assert.match(sections["specrune-context"], /stable/);
        assert.match(message.content, /volatile/);
      }
      await s.begin("id");
      await s.end("id");
      await s.settle();
      assert.deepEqual(s.records(), [], JSON.stringify(capability));
    }
  });

  await t.test("开始回执被拒绝不补发结果，下一轮能力丢失不沿用缓存", async () => {
    const s = session(await host(), "retry", { ...supported, reject: "begin" });
    await s.start();
    await s.begin("one");
    assert.equal(await s.shell("one"), undefined);
    assert.match(s.input.command, /SPECRUNE_CONTEXT_ID='pi_retry'/);
    await s.end("one");
    await s.settle();
    assert.deepEqual(s.records().map(r => r.kind), ["active", "begin", "stop"]);
    s.configure({ protocol: 1 });
    assert.match((await s.start(null)).sections["specrune-context"], /stable/);
    await s.begin("next");
    await s.end("next");
    await s.settle();
    assert.deepEqual(s.records().map(r => r.kind), ["active", "begin", "stop"]);
  });

  await t.test("未信任或运行中停用时不注入、不改命令、不调用 CLI", async () => {
    for (const untrusted of [true, false]) {
      const s = session(await host());
      if (untrusted) s.ctx.isProjectTrusted = () => false;
      else {
        await s.start();
        await s.begin("id");
        writeFileSync(join(s.root, ".specrune-disabled"), "");
      }
      const before = s.calls();
      await s.end("id");
      assert.deepEqual(await s.start(untrusted ? "startup" : null), { sections: {}, message: undefined });
      await s.begin("new");
      await s.shell("new");
      await s.end("new");
      await s.settle();
      assert.equal(s.input.command, "echo private-input");
      assert.deepEqual(s.calls(), before);
    }
  });

  await t.test("缺少宿主身份、会话头或子会话都不能用作主会话执行证据", async () => {
    for (const manager of [
      { getSessionId: () => "" }, { getHeader: () => null }, { getHeader: () => ({ parentSession: "parent.jsonl" }) },
    ]) {
      const s = session(await host());
      Object.assign(s.ctx.sessionManager, manager);
      await s.start();
      await s.begin("id");
      await s.end("id");
      await s.settle();
      assert.deepEqual(s.records(), []);
    }
  });

  await t.test("未运行、结果缺损、先结束后开始或未结束不计成功，中止后停止", async () => {
    const s = session(await host());
    await s.start();
    await s.end("early");
    await s.begin("early");
    await s.end("early");
    const pending = s.begin("pending");
    await s.end("pending", { isError: true });
    await pending;
    await s.end("pending");
    for (const [id, extra] of Object.entries({
      invalid: { isError: true, durationMs: undefined }, blocked: { durationMs: undefined },
      absent: { result: undefined }, malformed: { result: {} }, ambiguous: { isError: undefined },
      conflict: { result: { content: [], isError: true } },
    })) {
      await s.begin(id);
      await s.end(id, extra);
    }
    await s.begin("missing");
    await s.begin("abort");
    s.abort.abort();
    await s.end("abort", { isError: true });
    await s.settle();
    const records = s.records();
    assert.equal(records[0]?.kind, "active");
    assert.equal(records.at(-1)?.kind, "stop");
    assert.equal(records.findLast(r => r.kind === "end")?.outcome, "canceled");
    assert.ok(!records.some(r => r.outcome === "succeeded"));
    await s.end("missing");
    await s.begin("late");
    assert.deepEqual(s.records(), records);
  });

  await t.test("两个独立宿主并发，切换后旧会话迟到的事件不串入新会话", async () => {
    const dispatch = await host();
    const a = session(dispatch, "a");
    const b = session(await host(), "b");
    await Promise.all([a.start(), b.start()]);
    await Promise.all([a.begin("same"), b.begin("same")]);
    await a.emit("session_shutdown", { reason: "new" });
    const c = session(dispatch, "c");
    await c.start("new");
    await c.begin("same");
    await a.end("same");
    await a.begin("late");
    await a.settle();
    await b.end("same", { isError: true });
    await c.end("same");
    await Promise.all([b.settle(), c.settle()]);
    for (const [s, key, result] of [[a, "pi_a"], [b, "pi_b", "failed"], [c, "pi_c", "succeeded"]]) {
      const records = s.records();
      assert.deepEqual(records.map(r => r.outcome ?? r.kind), ["active", "begin", ...(result ? [result] : []), "stop"]);
      for (const r of records) {
        assert.equal(r.contextKey, key);
        assert.equal(r.repoRoot, s.root);
      }
    }
  });

  await t.test("CLI 不可用仍保留 shell 身份，不阻止工具执行", async () => {
    const s = session(await host());
    process.env.SPECRUNE_BIN = join(home, "missing-cli");
    const { message, sections } = await s.start();
    assert.equal(message, undefined);
    assert.equal(sections["specrune-context"], undefined);
    await s.begin("id");
    assert.equal(await s.shell("id"), undefined);
    assert.match(s.input.command, /SPECRUNE_CONTEXT_ID='pi_main'/);
    await s.end("id");
    await s.settle();
  });
});
