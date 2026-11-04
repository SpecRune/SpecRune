import test from "node:test";
import assert from "node:assert/strict";

import { existsSync, readFileSync, readdirSync } from "node:fs";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const PKG_ROOT = resolve(dirname(fileURLToPath(import.meta.url)), "..");
const pkg = JSON.parse(readFileSync(join(PKG_ROOT, "package.json"), "utf8"));

test("package.json 暴露正确的包名、入口与 Node 下限", () => {
  assert.equal(pkg.name, "specrune-pi");
  assert.equal(pkg.type, "module");
  assert.equal(pkg.bin["specrune-pi"], "bin/specrune-pi.mjs");
  assert.equal(pkg.engines.node, ">=20");
  assert.equal(pkg.scripts.test, "node --test");
  // 插件自带 CLI 的前提：包声明 specrune 依赖。stage 会把它重写成 ^<tag>。
  assert.match(pkg.dependencies?.specrune ?? "", /^\^\d+\.\d+\.\d+$/);
});

test("扩展、代理与 prompts 都在包里", () => {
  assert.ok(existsSync(join(PKG_ROOT, "src", "extension.ts")));
  const extension = readFileSync(join(PKG_ROOT, "src", "extension.ts"), "utf8");
  assert.match(extension, /SpecRune — Pi Agent 扩展/);
  assert.match(extension, /specrune_subagent/);

  const agents = readdirSync(join(PKG_ROOT, "agents")).filter((n) => n.endsWith(".md"));
  assert.deepEqual(agents.sort(), [
    "specrune-check.md",
    "specrune-implement.md",
    "specrune-research.md",
  ]);
  const prompts = readdirSync(join(PKG_ROOT, "prompts")).filter((n) => n.endsWith(".md"));
  assert.deepEqual(prompts.sort(), ["finish-work.md", "next.md", "start.md"]);
});
