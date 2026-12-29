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
  // 插件不自带 CLI：共享二进制由机器上的全局 specrune 提供，由安装器补齐。
  assert.equal(pkg.dependencies?.specrune, undefined, "插件包不应声明 specrune 依赖");
  // 共享安装核心随包发布：files 漏掉 lib 时，npm pack 出来的安装器起不来。
  for (const entry of ["bin", "src", "lib", "agents"]) {
    assert.ok(pkg.files.includes(entry), `files 缺 ${entry}`);
  }
});

test("扩展、代理与 prompts 都在包里", () => {
  assert.ok(existsSync(join(PKG_ROOT, "src", "extension.ts")));
  const extension = readFileSync(join(PKG_ROOT, "src", "extension.ts"), "utf8");
  assert.match(extension, /SpecRune — Pi Agent 扩展/);
  // 派发交给宿主的模型工具，扩展自己既不注册工具也不带运输层。
  // 反向清单的权威在 Go 守卫（core/internal/cli/pi_extension_bridge_test.go），
  // 这里只钉包内容的形状，避免两份清单各自漂移。
  assert.doesNotMatch(extension, /registerTool/);
  assert.match(extension, /DELEGATE_TOOL_HINTS/);

  // 项目级禁用：扩展入口必须先判断、再注册任何 hook。静态断言防接线回退；
  // 会话内的 session_start / before_agent_start 仍按各自 cwd 复查标记。
  assert.match(extension, /\.specrune-disabled/);
  const guardAt = extension.indexOf("if (projectDisabled(resolveRoot())) return;");
  const firstHookAt = extension.indexOf('pi.on?.("session_start"');
  assert.ok(guardAt > 0, "扩展入口缺项目级禁用短路");
  assert.ok(firstHookAt > guardAt, "禁用判断必须早于任何 hook 注册");

  // 会话中途放上标记也必须停注：before_agent_start 每轮复查，且必须早于
  // 第一次 spawn 注入桥（fetchContext）。
  const beforeAt = extension.indexOf('pi.on?.("before_agent_start"');
  const beforeCheckAt = extension.indexOf("if (projectDisabled(root)) return undefined;", beforeAt);
  const fetchAt = extension.indexOf('fetchContext(root, key, "stable")', beforeAt);
  assert.ok(beforeAt > 0, "找不到 before_agent_start");
  assert.ok(beforeCheckAt > beforeAt, "before_agent_start 缺每轮禁用复查");
  assert.ok(fetchAt > beforeCheckAt, "每轮禁用复查必须早于 spawn 注入桥");

  const agents = readdirSync(join(PKG_ROOT, "agents")).filter((n) => n.endsWith(".md"));
  assert.deepEqual(agents.sort(), [
    "specrune-check.md",
    "specrune-implement.md",
    "specrune-research.md",
  ]);
  const prompts = readdirSync(join(PKG_ROOT, "prompts")).filter((n) => n.endsWith(".md"));
  assert.deepEqual(prompts.sort(), ["finish-work.md", "next.md", "start.md"]);
});

test("Pi 角色与命令提示保留旧全局 .agents/skills 兜底", () => {
  for (const rel of [
    "agents/specrune-check.md",
    "agents/specrune-implement.md",
    "prompts/start.md",
    "prompts/next.md",
    "prompts/finish-work.md",
  ]) {
    const text = readFileSync(join(PKG_ROOT, rel), "utf8");
    assert.match(text, /~\/\.agents\/skills/, `${rel} 应保留旧全局兜底`);
    assert.match(text, /legacy global fallback/i, `${rel} 应标明兜底优先级`);
  }
});

test("check 角色模板带 fan-out 只读 lens 边界", () => {
  const text = readFileSync(join(PKG_ROOT, "agents", "specrune-check.md"), "utf8").toLowerCase();
  for (const needle of ["fan-out read-only", "requirements", "engineering", "read-only", "lenscandidate: green|red", "frozen diff", "never edit any file", "single-check mode"]) {
    assert.ok(text.includes(needle), `specrune-check.md 缺 ${needle}`);
  }
});
