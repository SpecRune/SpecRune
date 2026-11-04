import test from "node:test";
import assert from "node:assert/strict";

import { spawnSync } from "node:child_process";
import {
  existsSync,
  mkdirSync,
  mkdtempSync,
  readFileSync,
  readdirSync,
  unlinkSync,
  writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

import {
  HOOK_COMMAND,
  contentHash,
  defaultHooks,
  hooksHaveOurHook,
  mergeHooks,
  scrubHooks,
  templateAgents,
  updateHooksTemplate,
} from "../src/install.mjs";

const PKG_ROOT = resolve(dirname(fileURLToPath(import.meta.url)), "..");
const BIN = join(PKG_ROOT, "bin", "specrune-codex.mjs");

function tempDir(prefix) {
  return mkdtempSync(join(tmpdir(), prefix));
}

// 每次跑安装器都给一个空的假家目录：避免测试机器上真实的 ~/.codex 干扰
// 「不写全局配置」的断言。
function run(args, opts = {}) {
  const cwd = opts.cwd ?? tempDir("specrune-codex-cwd-");
  const home = opts.home ?? tempDir("specrune-codex-home-");
  return spawnSync(process.execPath, [BIN, ...args], {
    encoding: "utf8",
    cwd,
    env: {
      ...process.env,
      HOME: home,
      USERPROFILE: home,
      ...opts.env,
    },
  });
}

function readJson(path) {
  return JSON.parse(readFileSync(path, "utf8"));
}

function expectedRels() {
  return templateAgents().map((f) => f.rel).sort();
}

function write(path, content) {
  mkdirSync(dirname(path), { recursive: true });
  writeFileSync(path, content, "utf8");
}

function ourCommandCount(hooks) {
  let count = 0;
  const walk = (value) => {
    if (Array.isArray(value)) {
      for (const item of value) walk(item);
      return;
    }
    if (value && typeof value === "object") {
      if (typeof value.command === "string" && value.command.trim() === HOOK_COMMAND) count += 1;
      for (const item of Object.values(value)) walk(item);
    }
  };
  walk(hooks);
  return count;
}

test("contentHash 对 CRLF 与 LF 给出同一哈希", () => {
  assert.equal(contentHash("a\nb\n"), contentHash("a\r\nb\r\n"));
});

test("mergeHooks 只补本工具组，保留用户组与顶层键", () => {
  const raw =
    JSON.stringify(
      {
        description: "mine",
        custom: true,
        hooks: {
          SessionStart: [{ hooks: [{ type: "command", command: "my-hook" }] }],
          Stop: [{ hooks: [{ type: "command", command: "echo stop" }] }],
        },
      },
      null,
      2,
    ) + "\n";
  const merged = mergeHooks(raw);
  assert.equal(merged.changed, true, merged.error);
  const doc = JSON.parse(merged.content);
  assert.equal(doc.description, "mine");
  assert.equal(doc.custom, true);
  assert.equal(ourCommandCount(doc.hooks), 3);
  assert.equal(doc.hooks.SessionStart[0].hooks[0].command, "my-hook", "用户组必须保留");
  assert.ok(doc.hooks.Stop, "用户的 Stop hooks 必须保留");
  // 幂等：对结果再合并必须逐字节不变。
  const twice = mergeHooks(merged.content);
  assert.equal(twice.changed, false);
  assert.equal(twice.content, merged.content);
});

test("mergeHooks 对已有同 matcher 的自有组不重复追加", () => {
  const template = JSON.parse(defaultHooks());
  const merged = mergeHooks(JSON.stringify(template, null, 2) + "\n");
  assert.equal(merged.changed, false);
  assert.equal(ourCommandCount(JSON.parse(defaultHooks()).hooks), 3);
});

test("mergeHooks 拒绝非法 JSON 与结构不可控的键", () => {
  for (const raw of [
    "{ broken",
    JSON.stringify([]),
    JSON.stringify({ hooks: "wrong" }),
    JSON.stringify({ hooks: [] }),
    JSON.stringify({ hooks: { SessionStart: "wrong" } }),
    JSON.stringify({ hooks: { SessionStart: { hooks: [] } } }),
  ]) {
    const merged = mergeHooks(raw);
    assert.ok(merged.error, `应拒绝: ${raw}`);
    assert.equal(merged.content, undefined);
  }
  // hooks 为 null 等价于缺省：可以补，不算结构不可控。
  const merged = mergeHooks(JSON.stringify({ hooks: null, other: 1 }));
  assert.equal(merged.changed, true, merged.error);
  assert.equal(JSON.parse(merged.content).other, 1);
});

test("updateHooksTemplate 整体刷新自有组且保留用户内容", () => {
  const doc = JSON.parse(defaultHooks());
  doc.hooks.SessionStart[0].hooks[0].timeout = 1;
  doc.hooks.SessionStart.push({ hooks: [{ type: "command", command: "my-hook" }] });
  const updated = updateHooksTemplate(JSON.stringify(doc));
  assert.equal(updated.ok, true);
  assert.match(updated.content, /my-hook/);
  assert.doesNotMatch(updated.content, /"timeout": 1\b/);
  const twice = updateHooksTemplate(updated.content);
  assert.equal(twice.ok, true);
  assert.equal(twice.content, updated.content, "更新应幂等");
  for (const malformed of ["{broken", `{"hooks":{"SessionStart":"wrong-shape"}}`]) {
    const got = updateHooksTemplate(malformed);
    assert.equal(got.ok, false);
    assert.equal(got.content, malformed);
  }
});

test("scrubHooks 只摘本工具条目，空事件删键且保留用户内容", () => {
  const raw = JSON.stringify(
    {
      description: "mine",
      custom: true,
      hooks: {
        SessionStart: [
          {
            hooks: [
              { type: "command", command: HOOK_COMMAND, timeout: 3 },
              { type: "command", command: "my-hook" },
            ],
          },
        ],
        UserPromptSubmit: [{ hooks: [{ type: "command", command: HOOK_COMMAND }] }],
        Stop: [{ hooks: [{ type: "command", command: "echo stop" }] }],
      },
    },
    null,
    2,
  );
  const scrubbed = scrubHooks(raw);
  assert.equal(scrubbed.changed, true, scrubbed.error);
  const doc = JSON.parse(scrubbed.content);
  assert.equal(ourCommandCount(doc.hooks), 0);
  assert.equal(doc.description, "mine");
  assert.equal(doc.custom, true);
  assert.equal("UserPromptSubmit" in doc.hooks, false, "只剩我们的条目时事件键应删除");
  assert.ok(doc.hooks.Stop, "用户的 Stop hooks 必须保留");
  assert.equal(doc.hooks.SessionStart[0].hooks.length, 1);
  assert.equal(doc.hooks.SessionStart[0].hooks[0].command, "my-hook");
});

test("scrubHooks 擦空模板时删 description 并判 FullyEmpty", () => {
  const scrubbed = scrubHooks(defaultHooks());
  assert.equal(scrubbed.changed, true);
  assert.equal(scrubbed.fullyEmpty, true);
  assert.deepEqual(JSON.parse(scrubbed.content), {});
});

test("scrubHooks 对非法 JSON 返回错误且不改内容", () => {
  assert.ok(scrubHooks('{"hooks": { broken').error);
});

test("全新项目安装：落 agents、hooks 与状态，不写全局配置", () => {
  const project = tempDir("specrune-codex-fresh-");
  const home = tempDir("specrune-codex-fresh-home-");
  const res = run(["install", "--dir", project], { cwd: project, home });
  assert.equal(res.status, 0, res.stderr);

  for (const rel of expectedRels()) {
    assert.ok(existsSync(join(project, ".codex", ...rel.split("/"))), `缺文件 ${rel}`);
  }
  assert.equal(
    readFileSync(join(project, ".codex", "hooks.json"), "utf8"),
    defaultHooks(),
    "全新安装的 hooks.json 应等于包内模板",
  );

  const statePath = join(project, ".specrune", ".state", "plugins", "codex.json");
  const state = readJson(statePath);
  assert.equal(state.protocol, 1);
  assert.equal(typeof state.version, "string");
  assert.deepEqual(state.files.map((f) => f.path).sort(), expectedRels());
  for (const file of state.files) assert.match(file.sha256, /^[0-9a-f]{64}$/);

  assert.ok(!existsSync(join(home, ".codex")), "安装器不得写全局 ~/.codex");
});

test("已有 hooks.json 时只合并本工具组，用户组保留", () => {
  const project = tempDir("specrune-codex-merge-");
  const hooksPath = join(project, ".codex", "hooks.json");
  write(
    hooksPath,
    JSON.stringify(
      {
        description: "mine",
        custom: true,
        hooks: {
          SessionStart: [{ hooks: [{ type: "command", command: "echo start" }] }],
          Stop: [{ hooks: [{ type: "command", command: "echo stop" }] }],
        },
      },
      null,
      2,
    ) + "\n",
  );

  const res = run(["install", "--dir", project]);
  assert.equal(res.status, 0, res.stderr);
  const doc = readJson(hooksPath);
  assert.equal(doc.description, "mine");
  assert.equal(doc.custom, true);
  assert.equal(doc.hooks.SessionStart[0].hooks[0].command, "echo start");
  assert.ok(doc.hooks.Stop);
  assert.equal(ourCommandCount(doc.hooks), 3);
  assert.ok(hooksHaveOurHook(readFileSync(hooksPath, "utf8")));
});

test("非法 JSON 不被覆盖，安装仍继续并告警", () => {
  const project = tempDir("specrune-codex-badjson-");
  const hooksPath = join(project, ".codex", "hooks.json");
  const broken = '{"hooks": {"SessionStart": [';
  write(hooksPath, broken);

  const res = run(["install", "--dir", project]);
  assert.equal(res.status, 0, res.stderr);
  assert.match(res.stderr, /保留原文件/);
  assert.equal(readFileSync(hooksPath, "utf8"), broken, "非法 JSON 必须原样保留");
  // 自有文件仍然装好：hooks 坏掉不该让 agents 缺失。
  assert.ok(existsSync(join(project, ".codex", "agents", "specrune-implement.toml")));
});

test("--dry-run 只打印计划，不写盘", () => {
  const project = tempDir("specrune-codex-dry-");
  const res = run(["install", "--dry-run", "--dir", project]);
  assert.equal(res.status, 0, res.stderr);
  assert.match(res.stdout, /\[dry-run\]/);
  assert.ok(!existsSync(join(project, ".codex")), "dry-run 不应创建 .codex/");
  assert.ok(!existsSync(join(project, ".specrune")), "dry-run 不应写状态文件");
});

test("重复安装是幂等的：不重写、不漂移状态与 hooks", () => {
  const project = tempDir("specrune-codex-idem-");
  assert.equal(run(["install", "--dir", project]).status, 0);
  const statePath = join(project, ".specrune", ".state", "plugins", "codex.json");
  const before = readJson(statePath);
  const hooksBefore = readFileSync(join(project, ".codex", "hooks.json"), "utf8");

  const again = run(["install", "--dir", project]);
  assert.equal(again.status, 0, again.stderr);
  assert.match(again.stdout, new RegExp(`未变 ${expectedRels().length}`));
  assert.deepEqual(readJson(statePath), before);
  assert.equal(readFileSync(join(project, ".codex", "hooks.json"), "utf8"), hooksBefore);
});

test("install 默认保留改过的 agents，--force 才覆盖", () => {
  const project = tempDir("specrune-codex-force-");
  assert.equal(run(["install", "--dir", project]).status, 0);
  const agent = join(project, ".codex", "agents", "specrune-implement.toml");
  write(agent, "# 用户改动\n");

  const keep = run(["install", "--dir", project]);
  assert.equal(keep.status, 0, keep.stderr);
  assert.equal(readFileSync(agent, "utf8"), "# 用户改动\n", "未加 --force 不应覆盖");
  assert.match(keep.stderr, /--force/);

  const forced = run(["install", "--dir", project, "--force"]);
  assert.equal(forced.status, 0, forced.stderr);
  assert.equal(
    readFileSync(agent, "utf8"),
    readFileSync(join(PKG_ROOT, "agents", "specrune-implement.toml"), "utf8"),
    "--force 应覆盖为用户改动前的模板",
  );
});

test("uninstall 擦除本工具 hooks 并保留用户组；agents 与状态清空", () => {
  const project = tempDir("specrune-codex-uninstall-");
  const hooksPath = join(project, ".codex", "hooks.json");
  write(
    hooksPath,
    JSON.stringify(
      {
        description: "mine",
        custom: true,
        hooks: {
          Stop: [{ hooks: [{ type: "command", command: "echo stop" }] }],
        },
      },
      null,
      2,
    ) + "\n",
  );
  assert.equal(run(["install", "--dir", project]).status, 0);

  const res = run(["uninstall", "--dir", project]);
  assert.equal(res.status, 0, res.stderr);
  for (const rel of expectedRels()) {
    assert.ok(!existsSync(join(project, ".codex", ...rel.split("/"))), `未删除 ${rel}`);
  }
  assert.ok(!existsSync(join(project, ".specrune", ".state")), "空状态目录应清理");
  const doc = readJson(hooksPath);
  assert.equal(ourCommandCount(doc.hooks), 0);
  assert.equal(doc.description, "mine");
  assert.equal(doc.custom, true);
  assert.ok(doc.hooks.Stop, "用户 hook 必须保留");
  assert.ok(!existsSync(join(project, ".codex", "agents")), "agents/ 空目录应清理");
});

test("uninstall 把 hooks 擦空时删除文件", () => {
  const project = tempDir("specrune-codex-empty-hooks-");
  assert.equal(run(["install", "--dir", project]).status, 0);
  const hooksPath = join(project, ".codex", "hooks.json");
  const res = run(["uninstall", "--dir", project]);
  assert.equal(res.status, 0, res.stderr);
  assert.match(res.stdout, /hooks: removed/);
  assert.ok(!existsSync(hooksPath), "擦空的 hooks.json 应被删除");
  assert.ok(!existsSync(join(project, ".codex")), ".codex/ 空目录应清理");
});

test("uninstall 保留用户改过的 agents 并告警；--force 才删", () => {
  const project = tempDir("specrune-codex-keep-");
  assert.equal(run(["install", "--dir", project]).status, 0);
  const agent = join(project, ".codex", "agents", "specrune-implement.toml");
  write(agent, "# 用户改动\n");

  const keep = run(["uninstall", "--dir", project]);
  assert.equal(keep.status, 0, keep.stderr);
  assert.ok(existsSync(agent), "改过的文件应保留");
  assert.match(keep.stderr, /未删除/);
  assert.ok(!existsSync(join(project, ".specrune", ".state", "plugins", "codex.json")));

  const forced = run(["uninstall", "--dir", project, "--force"]);
  assert.equal(forced.status, 0, forced.stderr);
  assert.ok(!existsSync(agent), "--force 应删除改过的文件");
});

test("uninstall 无状态时只删与当前模板一致的文件", () => {
  const project = tempDir("specrune-codex-nostate-");
  assert.equal(run(["install", "--dir", project]).status, 0);
  const agent = join(project, ".codex", "agents", "specrune-implement.toml");
  write(agent, "# 用户改动\n");
  unlinkSync(join(project, ".specrune", ".state", "plugins", "codex.json"));

  const res = run(["uninstall", "--dir", project]);
  assert.equal(res.status, 0, res.stderr);
  assert.ok(existsSync(agent), "无状态时改过的文件应保留");
  assert.match(res.stderr, /未删除/);
  assert.ok(
    !existsSync(join(project, ".codex", "agents", "specrune-check.toml")),
    "无状态时与模板一致的文件应删除",
  );
});

test("install 对旧 CLI 的下划线 agents 给出迁移提示", () => {
  const project = tempDir("specrune-codex-legacy-");
  write(join(project, ".codex", "agents", "specrune_implement.toml"), "name = \"specrune_implement\"\n");
  const res = run(["install", "--dir", project]);
  assert.equal(res.status, 0, res.stderr);
  assert.match(res.stderr, /doctor --fix/);
  assert.match(res.stderr, /specrune_implement\.toml/);
});

test("status --json 报告已安装文件与 hooks 挂载", () => {
  const project = tempDir("specrune-codex-status-");
  assert.equal(run(["install", "--dir", project]).status, 0);
  const res = run(["status", "--json", "--dir", project]);
  assert.equal(res.status, 0, res.stderr);
  const payload = JSON.parse(res.stdout);
  assert.equal(payload.scope, "project");
  assert.equal(payload.installed, true);
  assert.equal(payload.protocol, 1);
  assert.deepEqual(payload.files.map((f) => f.path).sort(), expectedRels());
  assert.ok(payload.files.every((f) => f.state === "ok"), JSON.stringify(payload.files));
  assert.equal(payload.hooks.hook, true);
});

test("status 无状态时 installed=false", () => {
  const project = tempDir("specrune-codex-empty-");
  const res = run(["status", "--json", "--dir", project]);
  assert.equal(res.status, 0, res.stderr);
  const payload = JSON.parse(res.stdout);
  assert.equal(payload.installed, false);
  assert.deepEqual(payload.files, []);
});

test("只接受项目级：--scope global 退出码 2", () => {
  const project = tempDir("specrune-codex-scope-");
  for (const args of [
    ["install", "--scope", "global", "--dir", project],
    ["install", "--scope=global", "--dir", project],
    ["uninstall", "--scope", "global", "--dir", project],
    ["status", "--scope", "global", "--dir", project],
  ]) {
    const res = run(args, { cwd: project });
    assert.equal(res.status, 2, `${args.join(" ")}\n${res.stderr}`);
    assert.match(res.stderr, /只支持 project/);
  }
  assert.ok(!existsSync(join(project, ".codex")), "用法错误不得写盘");
  assert.ok(!existsSync(join(project, ".specrune")), "用法错误不得写状态");
});

test("未知子命令、未知参数与冲突选项是用法错误", () => {
  assert.equal(run(["bogus"]).status, 2);
  assert.equal(run(["install", "--nope"]).status, 2);
  assert.equal(run(["status", "--force"]).status, 2);
  assert.equal(run(["install", "--json"]).status, 2);
  assert.equal(run(["uninstall", "--dry-run", "--json"]).status, 2);
});
