import test from "node:test";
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
  assert.equal(pkg.engines.node, ">=20");
  assert.equal(pkg.scripts.test, "node --test");
  // 共享安装核心随包发布：files 漏掉 lib 时，npm pack 出来的安装器起不来。
  for (const entry of ["lib", "agents", "skills", "assets", "hooks.json"]) {
    assert.ok(pkg.files.includes(entry), `files 缺 ${entry}`);
  }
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

test("check 角色模板带 fan-out 只读 lens 边界", () => {
  const text = readFileSync(join(PKG_ROOT, "agents", "specrune-check.toml"), "utf8").toLowerCase();
  for (const needle of ["fan-out read-only", "requirements", "engineering", "read-only", "lenscandidate: green|red", "frozen diff", "never edit any file", "single-check mode"]) {
    assert.ok(text.includes(needle), `specrune-check.toml 缺 ${needle}`);
  }
});
