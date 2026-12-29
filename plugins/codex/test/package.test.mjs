import test from "node:test";
import { codexTurn } from "../src/goal-turn.mjs";
import assert from "node:assert/strict";

import { existsSync, readFileSync, readdirSync } from "node:fs";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const PKG_ROOT = resolve(dirname(fileURLToPath(import.meta.url)), "..");
const pkg = JSON.parse(readFileSync(join(PKG_ROOT, "package.json"), "utf8"));

test("package.json 暴露正确的包名、入口与 Node 下限", () => {
  assert.equal(pkg.name, "specrune-codex");
  assert.equal(pkg.version, "0.1.0");
  assert.equal(pkg.type, "module");
  assert.equal(pkg.bin["specrune-codex"], "bin/specrune-codex.mjs");
  assert.equal(pkg.bin["specrune-codex-goal"], "bin/specrune-codex-goal.mjs");
  assert.equal(pkg.engines.node, ">=20");
  assert.equal(pkg.scripts.test, "node --test");
  // 共享安装核心随包发布：files 漏掉 lib 时，npm pack 出来的安装器起不来。
  for (const entry of ["lib", "agents", "assets", "goal/specrune-goal", "hooks.json"]) {
    assert.ok(pkg.files.includes(entry), `files 缺 ${entry}`);
  }
  assert.ok(!pkg.files.includes("native"));
});

test("agents 是三个连字符 TOML，name 字段保持 Codex 子代理身份", () => {
  assert.ok(existsSync(join(PKG_ROOT, "src", "install.mjs")));
  const agents = readdirSync(join(PKG_ROOT, "agents")).filter((n) => n.endsWith(".toml"));
  assert.deepEqual(agents.sort(), [
    "specrune-check.toml",
    "specrune-implement.toml",
    "specrune-research.toml",
  ]);
  for (const [file, name] of [
    ["specrune-check.toml", "specrune_check"],
    ["specrune-implement.toml", "specrune_implement"],
    ["specrune-research.toml", "specrune_research"],
  ]) {
    const raw = readFileSync(join(PKG_ROOT, "agents", file), "utf8");
    assert.match(raw, new RegExp(`^name = "${name}"$`, "m"), `${file} 的 name 字段不符`);
    assert.match(raw, /^description = ".+"$/m, `${file} 缺 description`);
    assert.match(raw, /^developer_instructions = """/m, `${file} 缺 developer_instructions`);
  }
});

test("hooks.json 只登记三个本工具事件", () => {
  const hooks = JSON.parse(readFileSync(join(PKG_ROOT, "hooks.json"), "utf8"));
  assert.equal(hooks.description, "SpecRune session context and task workflow for Codex");
  assert.deepEqual(Object.keys(hooks.hooks).sort(), [
    "SessionStart",
    "SubagentStart",
    "UserPromptSubmit",
  ]);
  for (const [event, groups] of Object.entries(hooks.hooks)) {
    assert.ok(Array.isArray(groups) && groups.length === 1, `${event} 应恰好一组`);
    assert.equal(groups[0].hooks[0].command, "specrune codex-hook", `${event} 命令不符`);
  }
  assert.equal(hooks.hooks.SubagentStart[0].matcher, "^specrune_(implement|check|research)$");
});

test("共享 Goal 使用独立只读会话，完整结束后才返回唯一提议", async () => {
  const prompt = "中文\nproposal";
  const begin = { type: "thread.started", thread_id: "fixture" };
  const start = { type: "turn.started" };
  const warning = { type: "item.completed", item: { type: "error", severity: "warning" } };
  const result = { type: "item.completed", item: { type: "agent_message", text: '{"files":[]}' } };
  const done = { type: "turn.completed" };
  const turn = (...items) => codexTurn({
    prompt,
    async invoke(file, args, { input }) {
      assert.equal(file, "codex");
      assert.deepEqual(args.slice(0, 3), ["--no-daemon", "exec", "--json"]);
      assert.equal(args.at(-1), "-");
      assert.equal(input, prompt);
      assert.ok(!args.includes(prompt));
      for (const flag of ["--no-subagents", "--ephemeral", "--no-read-memories"]) assert.ok(args.includes(flag));
      for (const feature of ["shell_tool", "unified_exec", "goals", "apps", "plugins", "multi_agent_v2"]) {
        assert.equal(args[args.indexOf(feature) - 1], "--disable");
      }
      assert.equal(args[args.indexOf("--sandbox") + 1], "read-only");
      return items.map(item => JSON.stringify(item)).join("\n") + "\n";
    },
  });
  assert.equal(await turn(begin, warning, start, result, done), result.item.text);
  for (const events of [
    [start, result, done], [begin, start, done], [begin, start, result], [begin, start, result, result, done],
    [begin, start, { type: "item.completed", item: { type: "command_execution" } }, result, done],
    [begin, start, result, { type: "turn.failed" }], [begin, start, result, done, start],
  ]) await assert.rejects(turn(...events), /Codex/);
});

test("Codex 技能区分用户终端、Persistent 与原生 Goal 的许可边界", () => {
  const skill = readFileSync(join(PKG_ROOT, "goal/specrune-goal/SKILL.md"), "utf8");
  assert.match(skill, /specrune-codex-goal[\s\S]+Never run it, approve its prompts/);
  assert.match(skill, /goal-v1\.json[\s\S]+codex-goal\//);
  assert.match(skill, /\*\*Persistent\*\*[^\n]+Do not create a Goal/);
  assert.match(skill, /\*\*Goal\*\*[^\n]+get_goal[^\n]+create_goal/);
  for (const verb of ["pin", "status", "finish", "archive", "release", "recover"]) {
    assert.ok(skill.includes('specrune goal ' + verb + ' --ref "$REF"'));
  }
  assert.doesNotMatch(skill, /scripts\/specrune-goal|\$GUARD/);
});

test("check 角色模板带 fan-out 只读 lens 边界", () => {
  const text = readFileSync(join(PKG_ROOT, "agents", "specrune-check.toml"), "utf8").toLowerCase();
  for (const needle of ["fan-out read-only", "requirements", "engineering", "read-only", "lenscandidate: green|red", "frozen diff", "never edit any file", "single-check mode"]) {
    assert.ok(text.includes(needle), `specrune-check.toml 缺 ${needle}`);
  }
});
