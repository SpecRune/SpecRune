import test from "node:test";
import assert from "node:assert/strict";

import { existsSync, readFileSync, readdirSync } from "node:fs";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const PKG_ROOT = resolve(dirname(fileURLToPath(import.meta.url)), "..");
const pkg = JSON.parse(readFileSync(join(PKG_ROOT, "package.json"), "utf8"));

test("package.json 暴露正确的包名、入口与 Node 下限", () => {
  assert.equal(pkg.name, "specrune-claude");
  assert.equal(pkg.version, "0.1.0");
  assert.equal(pkg.type, "module");
  assert.equal(pkg.bin["specrune-claude"], "bin/specrune-claude.mjs");
  assert.equal(pkg.engines.node, ">=20");
  assert.equal(pkg.scripts.test, "node --test");
  // 插件不自带 CLI：共享二进制由机器上的全局 specrune 提供，由安装器补齐。
  assert.equal(pkg.dependencies?.specrune, undefined, "插件包不应声明 specrune 依赖");
  // 共享安装核心随包发布：files 漏掉 lib 时，npm pack 出来的安装器起不来。
  for (const entry of ["lib", "agents", "commands", "skills", "settings.json"]) {
    assert.ok(pkg.files.includes(entry), `files 缺 ${entry}`);
  }
});

test("agents、commands、skills、settings 都在包里", () => {
  assert.ok(existsSync(join(PKG_ROOT, "src", "install.mjs")));

  const agents = readdirSync(join(PKG_ROOT, "agents")).filter((n) => n.endsWith(".md"));
  assert.deepEqual(agents.sort(), [
    "specrune-check.md",
    "specrune-implement.md",
    "specrune-research.md",
  ]);

  const commands = readdirSync(join(PKG_ROOT, "commands")).filter((n) => n.endsWith(".md"));
  assert.deepEqual(commands.sort(), [
    "specrune-finish-work.md",
    "specrune-next.md",
    "specrune-start.md",
  ]);
  for (const name of commands) {
    const raw = readFileSync(join(PKG_ROOT, "commands", name), "utf8");
    assert.match(raw, /^---\ndescription: .+\n---\n\n/, `${name} 缺 description frontmatter`);
  }

  const skills = readdirSync(join(PKG_ROOT, "skills"), { withFileTypes: true })
    .filter((e) => e.isDirectory())
    .map((e) => e.name);
  assert.equal(skills.length, 11, `技能目录数 = ${skills.length}，want 11`);
  for (const name of skills) {
    assert.ok(existsSync(join(PKG_ROOT, "skills", name, "SKILL.md")), `${name} 缺 SKILL.md`);
  }

  const settings = JSON.parse(readFileSync(join(PKG_ROOT, "settings.json"), "utf8"));
  assert.equal(settings.env.CLAUDE_BASH_MAINTAIN_PROJECT_WORKING_DIR, "1");
  assert.ok(Array.isArray(settings.hooks.SessionStart));
  assert.ok(Array.isArray(settings.hooks.UserPromptSubmit));
});
