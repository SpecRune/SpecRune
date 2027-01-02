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
  for (const entry of ["bin", "src", "lib", "agents", "skills"]) {
    assert.ok(pkg.files.includes(entry), `files 缺 ${entry}`);
  }
  assert.equal(pkg.files.includes("commands"), false, "files 不应再登记 commands");
  assert.equal(existsSync(join(PKG_ROOT, "commands")), false, "包内不应再有 commands 资产");
});

test("专用技能和使用说明区分 OpenCode 的查询、控制与替换命令", () => {
  const skill = readFileSync(join(PKG_ROOT, "skills", "specrune-goal", "SKILL.md"), "utf8");
  assert.match(skill, /^---\r?\nname: specrune-goal\r?\ndescription: .*OpenCode.*\/goal.*\r?\n---/);
  for (const text of [skill, readFileSync(join(PKG_ROOT, "README.md"), "utf8")]) {
    for (const command of ["/goal", "/goal pause", "/goal resume", "/goal clear"]) {
      assert.ok(text.includes(`\`${command}\``), `缺 ${command}`);
    }
    assert.match(text, /`\/goal status`.*(?:replacement|替换)/);
  }
  for (const token of [
    "specrune task current --json", "contextKey", "taskRef", "instance_id", ".specrune-disabled",
    ".specrune/workflow.md", "workflow_binding_id", "in_progress", "implement.jsonl",
    "check.jsonl", "review.md", "specrune-review", "specrune-finish-work",
  ]) {
    assert.ok(skill.includes(token), `缺 ${token}`);
  }
  assert.doesNotMatch(skill, /\b(?:phase|step)\s+\d|--step\s+\d/i);
});

test("一行目标草稿保留原实例，写入前核对绑定和实例", () => {
  const skill = readFileSync(join(PKG_ROOT, "skills", "specrune-goal", "SKILL.md"), "utf8");
  const draft = skill.match(/^[ \t]*\/goal .+$/m)?.[0] ?? "";
  assert.match(draft, /specrune-goal.*<taskRef>.*instance_id=<value>/);
  assert.match(draft, /Before .*writ.*original binding.*compare.*top-level instance_id.*this goal/i);
  assert.match(draft, /Stop writes.*absent becomes present.*changes or disappears.*uncertain/);
  assert.match(skill.replace(/\s+/g, " "), /full top-level `instance_id`.*initially verified `task\.json`.*`absent` only if the key was missing/);
  const readme = readFileSync(join(PKG_ROOT, "README.md"), "utf8");
  assert.match(readme, /助手.*完整.*`instance_id`.*`absent`/);
  assert.doesNotMatch(readme, /^[ \t]*\/goal .*<任务目录>/m);
});

test("只有本会话已核实的授权归档可在解绑后继续剩余交付", () => {
  const skill = readFileSync(join(PKG_ROOT, "skills", "specrune-goal", "SKILL.md"), "utf8")
    .replace(/\s+/g, " ");
  assert.match(skill, /`task finish` leaves the `completed` task bound/);
  assert.match(skill, /Only if device IDs differ and all checks pass.*copy's new directory identity/);
  assert.match(skill, /On the same device, require the original directory identity.*even with identical contents/);
  assert.match(skill, /source and destination device and directory IDs side by side/);
  assert.match(skill, /only binding exception is this session's own verified, authorized `specrune task archive <taskRef> --json`.*successful JSON result/);
  assert.match(skill, /source is gone.*`archivedRef` resolves to `\.specrune\/tasks\/archive\/<YYYY-MM>\/<original-name>`.*`month` and `dirName`/);
  assert.match(skill, /`specrune task current --json` must exit 1 with the original `contextKey`, `source: none` and no `taskRef`/);
  assert.match(skill, /On every device.*expected `task\.json` in memory from the pre-archive snapshot.*Never edit/);
  assert.match(skill, /`status` must change from `done` to `completed` or stay `completed`/);
  assert.match(skill, /both cases.*`completedAt` was missing, `null` or blank.*local date.*YYYY-MM-DD.*Otherwise require its original value/);
  assert.match(skill, /Deep-compare the parsed `task\.json`.*ignoring only JSON formatting and key order/);
  assert.match(skill, /expected and actual `completedAt`.*every differing field path.*nested fields.*Require an empty diff/);
  assert.match(skill, /other fields.*`instance_id` or its absence.*other files must match exactly/);
  assert.match(skill, /history against the snapshot.*`committed`/);
  assert.match(skill, /local history.*destination branch.*only pending, authorized delivery/);
  assert.match(skill, /any other missing binding, external archive.*stop writes/i);
  assert.match(skill, /Skip completed actions.*Keep local-only work local/);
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
});

test("OpenCode 角色提示保留旧全局 .agents/skills 兜底", () => {
  for (const rel of [
    "agents/specrune-check.md",
    "agents/specrune-implement.md",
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
