import test from "node:test";
import assert from "node:assert/strict";
import { existsSync, mkdirSync, mkdtempSync, readFileSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { templateFiles } from "../src/install.mjs";
import { openCodeTurn } from "../src/goal.mjs";

const skill = "skills/specrune-goal/SKILL.md";
const file = name => readFileSync(new URL("../" + name, import.meta.url), "utf8");

test("OpenCode 的受管安装、包和项目使用同一份 Goal 技能", () => {
  const pkg = JSON.parse(file("package.json"));
  assert.equal(pkg.bin["specrune-opencode-goal"], "bin/specrune-opencode-goal.mjs");
  assert.ok(pkg.files.includes("skills"));
  const source = file(skill);
  assert.match(source, /^---\nname: specrune-goal\ndescription: .+\n---/);
  assert.match(source, /specrune-opencode-goal/);
  assert.equal(file("../../.opencode/" + skill), source);
  for (const scope of ["project", "global"]) {
    assert.equal(templateFiles("", { targets: { scope } }).find(f => f.rel === skill).content, source);
  }
});

const ts = process.features.typescript || process.execArgv.includes("--experimental-strip-types");
test("没有技能接口的宿主在 setup 首次返回前就能投递首轮事件", { skip: !ts && "需要 Node TypeScript 支持" }, async t => {
  const { default: plugin } = await import("specrune-opencode/server");
  const directory = mkdtempSync(join(tmpdir(), "oc-legacy-"));
  t.after(() => rmSync(directory, { recursive: true, force: true }));
  mkdirSync(join(directory, ".specrune"));
  const handlers = new Map();
  const ready = plugin.setup({
    location: { directory },
    tool: { hook() {} },
    session: { hook(name, fn) { handlers.set(name, fn); } },
  });
  t.after(async () => (await ready)());
  assert.equal(typeof handlers.get("prompt"), "function");
  assert.equal(typeof handlers.get("context"), "function");
});

test("原生包按需注册 Goal，已有同名技能时保留", { skip: !ts && "需要 Node TypeScript 支持" }, async t => {
  const { default: plugin } = await import("specrune-opencode/server");
  const directory = mkdtempSync(join(tmpdir(), "oc-skill-"));
  t.after(() => rmSync(directory, { recursive: true, force: true }));
  mkdirSync(join(directory, ".specrune"));
  const skills = new Map();
  let count = 0;
  const close = await plugin.setup({
    location: { directory },
    tool: { hook() {} },
    session: { hook() {} },
    skill: { transform(fn) {
      const editor = {
        get: id => skills.get(id),
        add: item => { count++; skills.set(item.id, item); },
      };
      fn(editor);
      fn(editor);
    } },
  });
  t.after(close);
  const goal = skills.get("specrune-goal");
  assert.equal(count, 1);
  assert.ok(existsSync(goal.path));
  assert.ok(file(skill).includes(goal.description));
  assert.match(goal.content, /^# SpecRune Goal/);
});

const event = (type, fields = {}) => JSON.stringify({
  type, sessionID: "ses_1", part: { sessionID: "ses_1", messageID: "msg_1", type: type.replace("_", "-"), ...fields },
});
const start = event("step_start");
const output = event("text", { text: '{"ok":true}' });
const stop = event("step_finish", { reason: "stop" });

test("独立运行，不复用旧会话或工具授权，返回最后的文本", async () => {
  const prompt = "ample \n text";
  const answer = await openCodeTurn({ prompt, invoke: async (file, args, opts) => {
    assert.equal(file, "opencode");
    assert.equal(args[0], "run");
    assert.ok(args.includes("--standalone"));
    assert.ok(!args.some(x => ["--continue", "--session", "--auto", prompt].includes(x)));
    assert.equal(opts.input, prompt);
    const cfg = JSON.parse(opts.env.OPENCODE_CONFIG_CONTENT);
    assert.equal(cfg.permission["*"], "deny");
    assert.equal(cfg.tools["*"], false);
    const name = args[args.indexOf("--agent") + 1];
    assert.match(name, /^specrune-proposal-[0-9a-f]+$/);
    assert.deepEqual(cfg.agent[name], { mode: "primary", permission: { "*": "deny" }, tools: { "*": false } });
    assert.equal(cfg.share, "disabled");
    return [start, output, stop].join("\n") + "\n";
  } });
  assert.equal(answer, '{"ok":true}');
});

test("成功退出仍拒绝缺失终态、混入别的消息、重复步骤、工具或错误", async () => {
  for (const frames of [
    [], [start, output], [start, stop], [start, output, event("step_finish", { reason: "length" })],
    [start, output.replace("ses_1", "ses_2"), stop], [start, output.replace("msg_1", "msg_2"), stop],
    [start, output, stop, start, output, stop], [start, event("tool_use"), output, stop],
    [start, output, stop, event("error")], [start, "x", stop],
  ]) {
    await assert.rejects(openCodeTurn({ prompt: "test", invoke: async () => frames.join("\n") }));
  }
});
