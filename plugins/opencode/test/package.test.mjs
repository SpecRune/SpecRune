import test from "node:test";
import assert from "node:assert/strict";

import { existsSync, readFileSync, readdirSync } from "node:fs";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const PKG_ROOT = resolve(dirname(fileURLToPath(import.meta.url)), "..");
const pkg = JSON.parse(readFileSync(join(PKG_ROOT, "package.json"), "utf8"));

test("package.json 暴露正确的包名、入口与 Node 下限", () => {
  assert.equal(pkg.name, "specrune-opencode");
  assert.equal(pkg.type, "module");
  assert.equal(pkg.bin["specrune-opencode"], "bin/specrune-opencode.mjs");
  assert.equal(pkg.engines.node, ">=20");
  assert.equal(pkg.scripts.test, "node --test");
  // 插件不自带 CLI：共享二进制由机器上的全局 specrune 提供，由安装器补齐。
  assert.equal(pkg.dependencies?.specrune, undefined, "插件包不应声明 specrune 依赖");
  // 共享安装核心随包发布：files 漏掉 lib 时，npm pack 出来的安装器起不来。
  for (const entry of ["bin", "src", "lib", "agents"]) {
    assert.ok(pkg.files.includes(entry), `files 缺 ${entry}`);
  }
});

test("插件源与宿主资产都在包里", () => {
  assert.ok(existsSync(join(PKG_ROOT, "src", "plugin.ts")));
  const plugin = readFileSync(join(PKG_ROOT, "src", "plugin.ts"), "utf8");
  assert.match(plugin, /export default \{/);
  assert.match(plugin, /id: "specrune"/);

  // 项目级禁用：setup 必须在注册任何 hook 之前短路，且判据同时覆盖
  // 「没有 .specrune/」与「存在 .specrune-disabled」。静态断言防的是接线回退——
  // 行为验证在 Go 侧 hook 与各宿主手工/集成测试里。
  assert.match(plugin, /\.specrune-disabled/);
  const guardAt = plugin.indexOf("if (projectDisabled(resolveRepoRoot(baseDir))) return;");
  const firstHookAt = plugin.indexOf('ctx.session.hook("prompt"');
  assert.ok(guardAt > 0, "setup 缺项目级禁用短路");
  assert.ok(firstHookAt > guardAt, "禁用判断必须早于任何 hook 注册");

  // 会话中途放上标记也必须停注：setup 短路之外，逐轮注入入口要再查一次，
  // 且必须早于 spawn 注入桥。
  const injectAt = plugin.indexOf("async function injectContext(");
  const injectCheckAt = plugin.indexOf("if (projectDisabled(repoRoot))", injectAt);
  const bridgeAt = plugin.indexOf('client.call<SessionCtxResult>("session.context"', injectAt);
  assert.ok(injectAt > 0, "找不到 injectContext");
  assert.ok(injectCheckAt > injectAt, "injectContext 缺每轮禁用复查");
  assert.ok(bridgeAt > injectCheckAt, "每轮禁用复查必须早于 spawn 注入桥");

  // 工具钩子：中途禁用后不能再写 stderr 审计；但票据必须继续写，
  // 否则显式 task / session 命令会失去会话身份。
  const toolHookAt = plugin.indexOf('ctx.tool.hook("execute.before"');
  assert.ok(toolHookAt > 0, "找不到 execute.before 钩子");
  const auditGuardAt = plugin.indexOf("if (!projectDisabled(root)) auditToolCall(ev);", toolHookAt);
  assert.ok(auditGuardAt > toolHookAt, "execute.before 的审计缺禁用复查");
  assert.ok(
    plugin.indexOf("writeShellTicket(ev, root);", toolHookAt) > auditGuardAt,
    "禁用时仍必须写 shell 票据，显式 CLI 命令不能失去会话身份",
  );

  const agents = readdirSync(join(PKG_ROOT, "agents")).filter((n) => n.endsWith(".md"));
  assert.deepEqual(agents.sort(), [
    "specrune-check.md",
    "specrune-implement.md",
    "specrune-research.md",
  ]);
  const commands = readdirSync(join(PKG_ROOT, "commands")).filter((n) => n.endsWith(".md"));
  assert.deepEqual(commands.sort(), ["finish-work.md", "next.md", "start.md"]);
});

test("OpenCode 角色与命令提示保留旧全局 .agents/skills 兜底", () => {
  for (const rel of [
    "agents/specrune-check.md",
    "agents/specrune-implement.md",
    "commands/start.md",
    "commands/next.md",
    "commands/finish-work.md",
  ]) {
    const text = readFileSync(join(PKG_ROOT, rel), "utf8");
    assert.match(text, /~\/\.agents\/skills/, `${rel} 应保留旧全局兜底`);
    assert.match(text, /legacy global fallback/i, `${rel} 应标明兜底优先级`);
  }
  const plugin = readFileSync(join(PKG_ROOT, "src", "plugin.ts"), "utf8");
  assert.match(plugin, /~\/\.agents\/skills\/<name>\/SKILL\.md.*legacy global fallback/);
});

test("check 角色模板带 fan-out 只读 lens 边界", () => {
  const text = readFileSync(join(PKG_ROOT, "agents", "specrune-check.md"), "utf8").toLowerCase();
  for (const needle of ["fan-out read-only", "requirements", "engineering", "read-only", "lenscandidate: green|red", "frozen diff", "never edit any file", "single-check mode"]) {
    assert.ok(text.includes(needle), `specrune-check.md 缺 ${needle}`);
  }
});
