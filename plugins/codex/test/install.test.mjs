import test, { after } from "node:test";
import assert from "node:assert/strict";

import { spawnSync } from "node:child_process";
import {
  chmodSync,
  closeSync,
  copyFileSync,
  existsSync,
  linkSync,
  mkdirSync,
  mkdtempSync,
  openSync,
  readFileSync,
  readdirSync,
  realpathSync,
  renameSync,
  rmSync,
  statSync,
  symlinkSync,
  unlinkSync,
  writeFileSync,
} from "node:fs";
import { createHash } from "node:crypto";
import { tmpdir } from "node:os";
import { delimiter, dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { copyPackage, posixGoal, supported, testCli } from "./shared-cli.mjs";
import { shim as codexShim } from "./fake-codex.mjs";
import { prepareHostGoal } from "../src/goal-install.mjs";
import { GoalLocks } from "../src/goal-lock.mjs";

import {
  HOOK_COMMAND,
  bundledRel,
  contentHash,
  defaultHooks,
  hookCommandFor,
  hooksHaveOurHook,
  isOurHookCommand,
  mergeHooks,
  scrubHooks,
  templateAgents,
  updateHooksTemplate,
} from "../src/install.mjs";

const PKG_ROOT = resolve(dirname(fileURLToPath(import.meta.url)), "..");
// 假 CLI 要回答 --version：安装器用它判断共享 CLI 是否落后，答不上来会
// 按占位符处理（不比较），新语义就测不出来了。
const PKG_VERSION = JSON.parse(readFileSync(join(PKG_ROOT, "package.json"), "utf8")).version;

const createdTempDirs = [];
after(() => {
  for (const dir of createdTempDirs) rmSync(dir, { recursive: true, force: true, maxRetries: 3 });
});

function tempDir(prefix) {
  // 与子进程的 cwd 使用同一实际路径。macOS 会将 /var 解析为 /private/var。
  const dir = mkdtempSync(join(realpathSync(tmpdir()), prefix));
  createdTempDirs.push(dir);
  return dir;
}

// projectDir 建一个已初始化的项目：workflow.md 存在时安装器不会触发自动 init。
function projectDir(prefix) {
  const dir = tempDir(prefix);
  mkdirSync(join(dir, ".specrune"), { recursive: true });
  writeFileSync(join(dir, ".specrune", "workflow.md"), "# workflow\n", "utf8");
  return dir;
}

const INSTALLER_ROOT = copyPackage(join(tempDir("specrune-codex-pkg-"), "pkg"));
const BIN = join(INSTALLER_ROOT, "bin", "specrune-codex.mjs");

// 不注入的话，干净的 CI runner 上这些用例全红，而开发机上全绿——同一个文件两种
// 结果，门禁结论不可信。默认把假 CLI 所在目录放进 PATH；需要自己那份 PATH 的
// 用例显式传 `PATH`。
const DEFAULT_CLI_DIR = dirname(fakeSkillsCli(tempDir("specrune-codex-path-")));
const DEFAULT_CLI = join(
  DEFAULT_CLI_DIR,
  process.platform === "win32" ? "specrune.cmd" : "specrune",
);
// 安装器把 PATHEXT 的每个条目原样接到命令名后面去找文件。NTFS 不分大小写，大写条目也能
// 找到小写垫片，但注入和回显的路径会变成 specrune.CMD；夹具与断言都按小写文件名写，
// 所以把 PATHEXT 钉成与垫片同名，用例才不依赖开发机的 PATHEXT 形态。
const FIXTURE_PATHEXT = ".COM;.EXE;.BAT;.cmd";

function pathKey(env) {
  return Object.keys(env).find((name) => name.toUpperCase() === "PATH");
}

function withDefaultPath(env) {
  const key = pathKey(env);
  if (key) {
    env[key] = env[key] ? `${DEFAULT_CLI_DIR}${delimiter}${env[key]}` : DEFAULT_CLI_DIR;
  } else {
    env.PATH = DEFAULT_CLI_DIR;
  }
  return env;
}

// 全局安装还会读取 CODEX_HOME，必须与 HOME / USERPROFILE 一起隔离。
function run(args, opts = {}) {
  const cwd = opts.cwd ?? tempDir("specrune-codex-cwd-");
  const home = opts.home ?? tempDir("specrune-codex-home-");
  const env = {
    ...process.env,
    SPECRUNE_BIN: "",
    SPECRUNE_REPO: "",
    SPECRUNE_NO_UPDATE: "1",
    SPECRUNE_AUTO_UPDATE: "0",
    HOME: home,
    USERPROFILE: home,
    CODEX_HOME: "",
    PATHEXT: FIXTURE_PATHEXT,
    ...opts.env,
  };
  if (!(opts.env && pathKey(opts.env))) withDefaultPath(env);
  return spawnSync(process.execPath, [opts.entry || BIN, ...args], {
    encoding: "utf8",
    cwd,
    env,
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

function ourCommandCount(hooks, root = "", owned = []) {
  let count = 0;
  const walk = (value) => {
    if (Array.isArray(value)) {
      for (const item of value) walk(item);
      return;
    }
    if (value && typeof value === "object") {
      if (typeof value.command === "string" && isOurHookCommand(value.command, root, owned)) {
        count += 1;
      }
      for (const item of Object.values(value)) walk(item);
    }
  };
  walk(hooks);
  return count;
}

function bundledName() {
  return process.platform === "win32" ? "specrune.exe" : "specrune";
}

// fakeBinary 必须可执行：安装结束时会用它跑 skills。
// 内容换成一个能输出 skills JSON 的假 CLI。
function fakeBinary() {
  const path = fakeSkillsCli(tempDir("specrune-codex-bin-"));
  return { path, bytes: readFileSync(path) };
}

// fakeSkillsCli 是可执行的假 specrune：记录 skills 参数并输出稳定 JSON。
function fakeSkillsCli(root) {
  const dir = join(root, "fake-cli");
  mkdirSync(dir, { recursive: true });
  const script = join(dir, "fake-skills-cli.mjs");
  writeFileSync(
    script,
    `import { appendFileSync, mkdirSync, writeFileSync } from "node:fs";
import { join } from "node:path";
const args = process.argv.slice(2);
const log = process.env.SPECRUNE_FAKE_CLI_LOG;
if (log) appendFileSync(log, JSON.stringify(args) + "\\n");
const pick = (flag) => { const i = args.indexOf(flag); return i >= 0 ? args[i + 1] : ""; };
if (args[0] === "--version") {
  process.stdout.write((process.env.SPECRUNE_FAKE_CLI_VERSION || "${PKG_VERSION}") + "\\n");
  process.exit(0);
}
if (args[0] === "init") {
  const code = Number(process.env.SPECRUNE_FAKE_INIT_EXIT || 0);
  const dir = pick("--dir");
  if (code === 0 && dir) {
    mkdirSync(join(dir, ".specrune"), { recursive: true });
    writeFileSync(join(dir, ".specrune", "workflow.md"), "# workflow\\n");
  }
  process.exit(code);
}
process.stdout.write(JSON.stringify({
  adapter: pick("--adapter"),
  scope: pick("--scope") || "project",
  sharedRoot: "/fake/project/agents/skills",
  extraRoots: [],
  created: [], updated: [], skipped: [], removed: [], warnings: [],
  managed: true, files: 1, missing: [], drifted: [],
}));
process.exit(Number(process.env.SPECRUNE_FAKE_CLI_EXIT || 0));
`,
    "utf8",
  );
  if (process.platform === "win32") {
    const cmd = join(dir, "specrune.cmd");
    writeFileSync(
      cmd,
      `@echo off\r\n"${process.execPath}" "${script}" %*\r\nexit /b %errorlevel%\r\n`,
      "utf8",
    );
    return cmd;
  }
  const shim = join(dir, "specrune");
  // 只替身化 init、技能和版本。目录 fd 3 与 Hook 走主 CLI 的实际命令。
  const quote = (file) => "'" + file.replaceAll("'", "'\"'\"'") + "'";
  const goal = supported ? `if [ "$1" = goal ]; then exec ${quote(testCli())} "$@"; fi\n` : "";
  writeFileSync(shim, `#!/bin/sh\n${goal}exec ${quote(process.execPath)} ${quote(script)} "$@"\n`, "utf8");
  chmodSync(shim, 0o755);
  return shim;
}

function cliCalls(logPath) {
  if (!existsSync(logPath)) return [];
  return readFileSync(logPath, "utf8")
    .split("\n")
    .filter((line) => line.trim() !== "")
    .map((line) => JSON.parse(line));
}

function expectedHookCommand(root) {
  return `${JSON.stringify(join(resolve(root), ...bundledRel().split("/")))} codex-hook`;
}

// 插件包不再自带二进制：全新安装的 hook 指向机器上那份共享 CLI。
function expectedHookCommandFor(cli) {
  return `${JSON.stringify(resolve(cli))} codex-hook`;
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
  const project = projectDir("specrune-codex-fresh-");
  const home = tempDir("specrune-codex-fresh-home-");
  const res = run(["install", "--dir", project], { cwd: project, home });
  assert.equal(res.status, 0, res.stderr);

  for (const rel of expectedRels()) {
    assert.ok(existsSync(join(project, ".codex", ...rel.split("/"))), `缺文件 ${rel}`);
  }
  const hooks = readJson(join(project, ".codex", "hooks.json"));
  if (supported) {
    assert.deepEqual(hooks.hooks.PreToolUse, [{
      matcher: "Bash",
      hooks: [{ type: "command", command: JSON.stringify(DEFAULT_CLI) + " goal hook", timeout: 5 }],
    }]);
    delete hooks.hooks.PreToolUse;
  }
  assert.deepEqual(hooks, JSON.parse(defaultHooks(expectedHookCommandFor(DEFAULT_CLI))));

  const statePath = join(project, ".specrune", ".state", "plugins", "codex.json");
  const state = readJson(statePath);
  assert.equal(state.protocol, 1);
  assert.equal(typeof state.version, "string");
  assert.deepEqual(state.files.map((f) => f.path).sort(), expectedRels());
  for (const file of state.files) assert.match(file.sha256, /^[0-9a-f]{64}$/);

  assert.ok(!existsSync(join(home, ".codex")), "安装器不得写全局 ~/.codex");
});

test("已有 hooks.json 时只合并本工具组，用户组保留", () => {
  const project = projectDir("specrune-codex-merge-");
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
  assert.equal(ourCommandCount(doc.hooks, join(project, ".codex"), [DEFAULT_CLI]), 3);
  assert.ok(hooksHaveOurHook(readFileSync(hooksPath, "utf8"), "", [DEFAULT_CLI]));
});

test("非法 JSON 不被覆盖，安装仍继续并告警", () => {
  const project = projectDir("specrune-codex-badjson-");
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
  const project = projectDir("specrune-codex-dry-");
  const res = run(["install", "--dry-run", "--dir", project]);
  assert.equal(res.status, 0, res.stderr);
  assert.match(res.stdout, /\[dry-run\]/);
  assert.ok(!existsSync(join(project, ".codex")), "dry-run 不应创建 .codex/");
  assert.ok(
    !existsSync(join(project, ".specrune", ".state", "plugins", "codex.json")),
    "dry-run 不应写状态文件",
  );
});

test("重复安装是幂等的：不重写、不漂移状态与 hooks", () => {
  const project = projectDir("specrune-codex-idem-");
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
  const project = projectDir("specrune-codex-force-");
  assert.equal(run(["install", "--dir", project]).status, 0);
  const agent = join(project, ".codex", "agents", "specrune-implement.toml");
  write(agent, "# 用户改动\n");

  const keep = run(["install", "--dir", project]);
  assert.equal(keep.status, 0, keep.stderr);
  assert.equal(readFileSync(agent, "utf8"), "# 用户改动\n", "未加 --force 不应覆盖");
  assert.match(keep.stdout, /个文件未更新/);
  assert.match(keep.stdout, /加 --force 更新/);

  const forced = run(["install", "--dir", project, "--force"]);
  assert.equal(forced.status, 0, forced.stderr);
  assert.equal(
    readFileSync(agent, "utf8"),
    readFileSync(join(PKG_ROOT, "agents", "specrune-implement.toml"), "utf8"),
    "--force 应覆盖为用户改动前的模板",
  );
});

test("uninstall 擦除本工具 hooks 并保留用户组；agents 与状态清空", () => {
  const project = projectDir("specrune-codex-uninstall-");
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
  const project = projectDir("specrune-codex-empty-hooks-");
  assert.equal(run(["install", "--dir", project]).status, 0);
  const hooksPath = join(project, ".codex", "hooks.json");
  const res = run(["uninstall", "--dir", project]);
  assert.equal(res.status, 0, res.stderr);
  assert.match(res.stdout, /hooks: removed/);
  assert.ok(!existsSync(hooksPath), "擦空的 hooks.json 应被删除");
  assert.ok(!existsSync(join(project, ".codex")), ".codex/ 空目录应清理");
});

test("uninstall 保留用户改过的 agents 并告警；--force 才删", () => {
  const project = projectDir("specrune-codex-keep-");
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
  const project = projectDir("specrune-codex-nostate-");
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
  const project = projectDir("specrune-codex-legacy-");
  write(join(project, ".codex", "agents", "specrune_implement.toml"), "name = \"specrune_implement\"\n");
  const res = run(["install", "--dir", project]);
  assert.equal(res.status, 0, res.stderr);
  assert.match(res.stderr, /手工删除/);
  assert.match(res.stderr, /specrune_implement\.toml/);
});

test("status --json 报告已安装文件与 hooks 挂载", () => {
  const project = projectDir("specrune-codex-status-");
  assert.equal(run(["install", "--dir", project]).status, 0);
  const res = run(["status", "--json", "--dir", project]);
  assert.equal(res.status, 0, res.stderr);
  const payload = JSON.parse(res.stdout);
  assert.equal(payload.scope, "project");
  assert.equal(payload.hookMode, "file");
  assert.equal(payload.goal.supported, supported);
  assert.equal(payload.installed, true);
  assert.equal(payload.protocol, 1);
  assert.deepEqual(payload.files.map((f) => f.path).sort(), expectedRels());
  assert.ok(payload.files.every((f) => f.state === "ok"), JSON.stringify(payload.files));
  assert.equal(payload.hooks.hook, true);
});

test("原生插件已登记时仍可查询项目状态，但项目安装在初始化前拒绝重复注入", () => {
  const cwd = tempDir("specrune-codex-native-status-");
  const home = tempDir("specrune-codex-native-home-");
  const inspect = () => run(["status", "--scope", "project", "--json"], { cwd, home });
  const before = inspect();
  assert.equal(before.status, 0, before.stderr);
  const config = join(home, ".codex", "config.toml");
  const registration = '[plugins."specrune@specrune-local"]\nenabled = true\n';
  write(config, registration);
  const after = inspect();
  assert.equal(after.status, 0, after.stderr);
  assert.deepEqual(JSON.parse(after.stdout), JSON.parse(before.stdout));

  const blocked = run(["install", "--scope", "project", "--force"], { cwd, home });
  assert.equal(blocked.status, 1);
  assert.match(blocked.stderr, /specrune-local/);
  assert.deepEqual(readdirSync(cwd), []);
  assert.equal(readFileSync(config, "utf8"), registration);
});

test("status 无状态时 installed=false", () => {
  const project = projectDir("specrune-codex-empty-");
  const res = run(["status", "--json", "--dir", project]);
  assert.equal(res.status, 0, res.stderr);
  const payload = JSON.parse(res.stdout);
  assert.equal(payload.installed, false);
  assert.deepEqual(payload.files, []);

  // 人读输出的「无状态文件」后缀依赖 statusSummary 拿到 ctx，不能静默丢掉。
  const human = run(["status", "--dir", project]);
  assert.equal(human.status, 0, human.stderr);
  assert.match(human.stdout, /状态: 未安装（无状态文件）/);
});

// 与原生插件单测共用 Codex CLI 夹具，实际从隔离的 npm 包入口走完整宿主生命周期。
function nativeHost() {
  const home = tempDir("specrune-codex-host-");
  const cwd = tempDir("specrune-codex-workspace-");
  const root = join(home, ".codex");
  const bin = join(home, "bin");
  const windows = process.platform === "win32";
  const cli = join(bin, windows ? "codex.cmd" : "codex");
  write(cli, windows ? "@exit /b 97\r\n" : codexShim);
  if (windows) write(join(bin, "node_modules/@openai/codex/bin/codex.js"), codexShim);
  else chmodSync(cli, 0o700);
  const log = join(home, "cli.log");
  const env = {
    SPECRUNE_FAKE_CLI_LOG: log,
    [pathKey(process.env) ?? "PATH"]: [bin, DEFAULT_CLI_DIR, dirname(process.execPath)].join(delimiter),
  };
  function invoke(args, code = 0) {
    const res = run(args, { cwd, home, env });
    assert.equal(res.status, code, [args.join(" "), res.stdout, res.stderr].join("\n"));
    return code === 0 ? res.stdout : res.stderr;
  }
  const status = () => JSON.parse(invoke(["status", "--json"]));
  const skills = () => cliCalls(log).filter(([cmd]) => cmd === "skills");
  return { root, cwd, invoke, status, skills, env };
}

test("全新裸命令使用原生插件和全局资产，预览、重装、修复与卸载均不写项目", () => {
  const { root, cwd, invoke, status, skills } = nativeHost();
  const config = join(root, "config.toml");
  const manifest = join(root, "specrune-install.json");
  const source = join(root, "specrune-marketplace");
  const cache = join(root, "plugins/cache/specrune-local/specrune", PKG_VERSION, "hooks/hooks.json");
  const agents = expectedRels().map((rel) => join(root, rel));

  assert.match(invoke(["--dry-run"]), /specrune@specrune-local/);
  assert.equal(existsSync(root), false);
  const result = invoke([]);
  assert.match(result, /scope=global/);
  assert.match(result, /\/hooks(?!\.json)/);
  const state = readJson(manifest);
  assert.equal(state.hookMode, "plugin");
  assert.equal(state.skills.scope, "global");
  assert.deepEqual(state.files.map((f) => f.path).sort(), expectedRels());
  for (const path of agents) assert.ok(existsSync(path), path);
  const registered = readFileSync(config, "utf8");
  assert.equal(registered.split("specrune@specrune-local").length - 1, 1);
  assert.doesNotMatch(registered, /trusted_hash/);
  const cached = readJson(cache);
  if (supported) {
    assert.equal(cached.hooks.PreToolUse.length, 1);
    assert.equal(cached.hooks.PreToolUse[0].matcher, "Bash");
    assert.equal(cached.hooks.PreToolUse[0].hooks[0].command, JSON.stringify(DEFAULT_CLI) + " goal hook");
    delete cached.hooks.PreToolUse;
  }
  assert.deepEqual(cached, JSON.parse(defaultHooks(expectedHookCommandFor(DEFAULT_CLI))));
  const active = status();
  assert.equal(active.scope, "global");
  assert.equal(active.hookMode, "plugin");
  assert.equal(active.installed, true);
  assert.equal(active.hooks.hook, true);
  assert.equal(active.hooks.incomplete, false);
  assert.equal(active.skills.scope, "global");
  if (supported) {
    assert.deepEqual(active.goal, { supported: true, installed: true, hook: true, runtime: "cli" });
  }

  invoke(["install"]);
  invoke(["uninstall", "--dry-run"]);
  assert.deepEqual(status(), active);
  assert.deepEqual(readJson(manifest), state);
  assert.equal(readFileSync(config, "utf8"), registered);
  assert.equal(existsSync(join(root, "hooks.json")), false);
  unlinkSync(cache);
  assert.equal(status().hooks.incomplete, true);
  invoke(["install", "-g"]);
  assert.deepEqual(status(), active);
  invoke(["uninstall"]);
  for (const path of [source, cache, manifest, ...agents]) {
    assert.equal(existsSync(path), false, path);
  }
  assert.doesNotMatch(readFileSync(config, "utf8"), /specrune-local/);
  assert.equal(status().installed, false);
  assert.deepEqual(readdirSync(cwd), []);
  for (const sub of ["install", "status", "remove"]) {
    assert.deepEqual(
      skills().find((args) => args[1] === sub && !args.includes("--dry-run")),
      ["skills", sub, "--adapter", "codex", "--scope", "global", "--json"],
    );
  }
});

test("plugin 命令独立维护原生插件，宿主安装复用同一份插件，强制切换文件模式也不叠加", () => {
  const { root, invoke, skills } = nativeHost();
  const config = join(root, "config.toml");
  const manifest = join(root, "specrune-install.json");
  invoke(["plugin", "install"]);
  const registered = readFileSync(config, "utf8");
  assert.equal(existsSync(manifest), false);
  assert.equal(existsSync(join(root, "agents")), false);
  assert.deepEqual(skills(), []);
  invoke(["install"]);
  assert.equal(readJson(manifest).hookMode, "plugin");
  assert.equal(readFileSync(config, "utf8"), registered);
  invoke(["install", "-g", "--hooks", "file", "--force"], 1);
  assert.equal(existsSync(join(root, "hooks.json")), false);
  assert.equal(readFileSync(config, "utf8"), registered);
  invoke(["plugin", "uninstall"]);
  assert.equal(readJson(manifest).hookMode, "plugin");
  for (const rel of expectedRels()) assert.ok(existsSync(join(root, rel)), rel);
  assert.deepEqual(skills().map((args) => args[1]), ["install"]);
});

test("全局插件登记或卸载失败时，不改变子代理、Skills 和宿主清单", () => {
  const { root, invoke, skills } = nativeHost();
  const manifest = join(root, "specrune-install.json");
  const files = [manifest, ...expectedRels().map((rel) => join(root, rel))];
  const fail = join(root, "fail-add");
  write(fail, "");
  assert.match(invoke(["install", "-g"], 1), /Codex 插件操作失败/);
  for (const path of [...files, join(root, "hooks.json"), join(root, "specrune-marketplace")]) {
    assert.equal(existsSync(path), false, path);
  }
  assert.deepEqual(skills(), []);
  unlinkSync(fail);
  invoke(["install", "-g"]);
  const snapshot = () => files.map((file) => readFileSync(file, "utf8"));
  const before = snapshot();
  write(join(root, "fail-remove"), "");
  assert.match(invoke(["uninstall"], 1), /Codex 插件操作失败/);
  assert.deepEqual(snapshot(), before);
  assert.deepEqual(skills().map((args) => args[1]), ["install"]);
});

for (const [name, path, content] of [
  ["旧版文件", "hooks.json", defaultHooks(HOOK_COMMAND)],
  ["内联 Hook", "config.toml", '[[hooks.SessionStart.hooks]]\ncommand = "specrune codex-hook"\n'],
  ["桌面插件", "config.toml", '[plugins."specrune@workflow-lite-local"]\nenabled = true\n'],
]) {
  test("全局强制安装不能叠加" + name, () => {
    const { root, cwd, invoke, skills } = nativeHost();
    const file = join(root, path);
    write(file, content);
    for (const flags of [["--dry-run"], []]) {
      assert.match(invoke(["install", "-g", "--force", ...flags], 1), /重复/);
    }
    assert.deepEqual(readdirSync(root), [path]);
    assert.equal(readFileSync(file, "utf8"), content);
    assert.deepEqual(readdirSync(cwd), []);
    assert.deepEqual(skills(), []);
  });
}

test("全局文件安装只写用户目录，重复安装、查询、卸载都按 global 调用技能", () => {
  const cwd = tempDir("specrune-codex-global-cwd-");
  const home = tempDir("specrune-codex-global-home-");
  const log = join(home, "cli.log");
  const opts = { cwd, home, env: { SPECRUNE_FAKE_CLI_LOG: log } };
  const root = join(home, ".codex");
  const hooks = join(root, "hooks.json");
  const manifest = join(root, "specrune-install.json");

  const preview = run(["install", "-g", "--hooks", "file", "--dry-run"], opts);
  assert.equal(preview.status, 0, preview.stderr);
  assert.ok(preview.stdout.includes(manifest), preview.stdout);
  assert.ok(!existsSync(root));
  const first = run(["install", "--scope", "global", "--hooks", "file"], opts);
  assert.equal(first.status, 0, first.stderr);
  assert.match(first.stdout, /scope=global/);
  assert.match(first.stdout + first.stderr, /\/hooks(?!\.json)/);
  const state = readJson(manifest);
  assert.equal(state.host, "codex");
  assert.equal(state.cli, "global");
  assert.equal(state.skills.scope, "global");
  assert.deepEqual(state.files.map((f) => f.path).sort(), expectedRels());
  for (const rel of expectedRels()) assert.ok(existsSync(join(root, rel)), rel);
  assert.equal(readFileSync(hooks, "utf8"), defaultHooks(expectedHookCommandFor(DEFAULT_CLI)));

  const again = run(["install", "-g"], opts);
  assert.equal(again.status, 0, again.stderr);
  assert.deepEqual(readJson(manifest), state);
  const events = readJson(hooks).hooks;
  for (const event of ["SessionStart", "UserPromptSubmit", "SubagentStart"]) {
    assert.equal(ourCommandCount(events[event], "", [DEFAULT_CLI]), 1, event);
  }
  const status = run(["status", "--json"], opts);
  assert.equal(status.status, 0, status.stderr);
  const payload = JSON.parse(status.stdout);
  assert.equal(payload.scope, "global");
  assert.equal(payload.hookMode, "file");
  assert.equal(payload.goal, undefined);
  assert.equal(payload.root, root);
  assert.equal(payload.statePath, manifest);
  assert.equal(payload.installed, true);
  assert.equal(payload.hooks.hook, true);
  assert.equal(payload.skills.scope, "global");
  assert.equal(payload.otherScope.scope, "project");

  const un = run(["uninstall", "-g"], opts);
  assert.equal(un.status, 0, un.stderr);
  assert.match(un.stdout, /scope=global/);
  for (const path of [hooks, manifest, ...expectedRels().map((rel) => join(root, rel))]) {
    assert.ok(!existsSync(path), path);
  }
  assert.deepEqual(readdirSync(cwd), [], "显式全局安装不得初始化项目");
  const calls = cliCalls(log).filter((args) => args[0] === "skills");
  for (const sub of ["install", "status", "remove"]) {
    assert.deepEqual(
      calls.find((args) => args[1] === sub && !args.includes("--dry-run")),
      ["skills", sub, "--adapter", "codex", "--scope", "global", "--json"],
    );
  }
});

test("全局 --dir 优先于 CODEX_HOME，卸载保留用户 Hook、配置和同名目录", () => {
  const home = tempDir("specrune-codex-override-");
  const root = join(home, "custom root");
  const env = { CODEX_HOME: join(home, "codex home") };
  const opts = { home, env };
  const flags = ["--scope", "global", "--dir", root];
  // 旧版内嵌 CLI 只存在于项目目录，全局目录中的同路径命令仍归用户。
  const userHooks = {
    hooks: { SessionStart: [{ hooks: [{ type: "command", command: expectedHookCommand(root) }] }] },
  };
  const hooks = join(root, "hooks.json");
  write(hooks, JSON.stringify(userHooks));
  if (process.platform !== "win32") chmodSync(hooks, 0o600);
  const keep = ["config.toml", "agents/user.toml", bundledRel()];
  for (const path of keep) write(join(root, path), "user data");

  const blocked = run(["install", ...flags, "--hooks", "file", "--force"], opts);
  assert.equal(blocked.status, 1);
  assert.match(blocked.stderr, /重复注入/);
  assert.deepEqual(readJson(hooks), userHooks);
  assert.ok(!existsSync(join(root, "specrune-install.json")));
  // 不再含有另一份 codex-hook 后，安装和卸载仍须保留用户自己的组。
  userHooks.hooks.SessionStart[0].hooks[0].command = "user-session-start";
  write(hooks, JSON.stringify(userHooks));
  const install = run(["install", ...flags, "--hooks", "file"], opts);
  assert.equal(install.status, 0, install.stderr);
  if (process.platform !== "win32") assert.equal(statSync(hooks).mode & 0o777, 0o600);
  assert.equal(ourCommandCount(readJson(hooks), "", [DEFAULT_CLI]), 3);
  const status = run(["status", ...flags, "--json"], opts);
  assert.equal(status.status, 0, status.stderr);
  assert.equal(JSON.parse(status.stdout).root, root);
  const un = run(["uninstall", ...flags], opts);
  assert.equal(un.status, 0, un.stderr);
  if (process.platform !== "win32") assert.equal(statSync(hooks).mode & 0o777, 0o600);
  assert.deepEqual(readJson(hooks), userHooks);
  for (const path of keep) assert.equal(readFileSync(join(root, path), "utf8"), "user data");
  assert.ok(!existsSync(env.CODEX_HOME));
  assert.ok(!existsSync(join(home, ".codex")));
});

for (const flags of [["--developer", "Ada"], ["--tracker", "local"]]) {
  test(`新装时 ${flags[0]} 选择项目范围并透传给 init`, () => {
    const project = tempDir("specrune-codex-default-project-");
    const log = join(project, "cli.log");
    const cli = fakeSkillsCli(project);
    const res = run(["install", ...flags], {
      cwd: project,
      env: { SPECRUNE_BIN: cli, SPECRUNE_FAKE_CLI_LOG: log },
    });
    assert.equal(res.status, 0, res.stderr);
    assert.ok(existsSync(join(project, ".codex", "agents", "specrune-implement.toml")));
    assert.ok(existsSync(join(project, ".specrune", "workflow.md")), "应自动 init");
    const initCall = cliCalls(log).find((args) => args[0] === "init");
    assert.deepEqual(initCall, ["init", "--dir", resolve(project), ...flags]);
  });
}

test("自动 init 失败：退出 1、不写宿主文件，提示 --developer", () => {
  const project = tempDir("specrune-codex-init-fail-");
  const cli = fakeSkillsCli(project);
  const res = run(["install", "--scope", "project"], {
    cwd: project,
    env: { SPECRUNE_BIN: cli, SPECRUNE_FAKE_INIT_EXIT: "1" },
  });
  assert.equal(res.status, 1);
  assert.match(res.stderr, /自动初始化项目失败/);
  assert.match(res.stderr, /--developer/);
  assert.ok(!existsSync(join(project, ".codex")), "不得写入插件文件");
});

test("CODEX_HOME 生效，项目显式安装在 init 前拦截冲突，裸命令沿用全局", () => {
  const cwd = tempDir("specrune-codex-custom-cwd-");
  const home = tempDir("specrune-codex-custom-home-");
  const root = join(home, "my codex");
  const opts = { cwd, home, env: { CODEX_HOME: root } };
  const res = run(["install", "-g", "--hooks", "file"], opts);
  assert.equal(res.status, 0, res.stderr);
  assert.ok(existsSync(join(root, "hooks.json")));
  // #203 的旧清单未标明来源，裸命令应继续维护文件，不引入插件。
  const path = join(root, "specrune-install.json");
  const state = readJson(path);
  delete state.hookMode;
  write(path, JSON.stringify(state));
  const blocked = run(["install", "--scope", "project"], opts);
  assert.equal(blocked.status, 1);
  assert.match(blocked.stderr, /重复/);
  assert.deepEqual(readdirSync(cwd), []);
  const inherited = run(["install"], opts);
  assert.equal(inherited.status, 0, inherited.stderr);
  assert.ok(existsSync(join(cwd, ".specrune", "workflow.md")));
  assert.ok(!existsSync(join(cwd, ".codex")));
  assert.ok(!existsSync(join(root, "specrune-marketplace")));
  assert.equal(ourCommandCount(readJson(join(root, "hooks.json")), "", [DEFAULT_CLI]), 3);
  const un = run(["uninstall"], opts);
  assert.equal(un.status, 0, un.stderr);
  assert.ok(!existsSync(join(root, "hooks.json")));
  assert.ok(!existsSync(join(home, ".codex")));
});

test("从子目录强制安装也不能重复注入，两处并存时卸载必须指定范围", () => {
  const project = projectDir("specrune-codex-both-");
  const home = tempDir("specrune-codex-both-home-");
  const cwd = join(project, "src");
  mkdirSync(cwd);
  const opts = { cwd, home };
  const local = run(["install", "--scope", "project", "--dir", project], opts);
  assert.equal(local.status, 0, local.stderr);
  const hooks = join(project, ".codex", "hooks.json");
  const before = readFileSync(hooks, "utf8");
  for (const flags of [[], ["--force"], ["--hooks", "file", "--force"]]) {
    const blocked = run(["install", "-g", ...flags], opts);
    assert.equal(blocked.status, 1);
    assert.match(blocked.stderr, /重复/);
    assert.ok(!existsSync(join(home, ".codex")));
  }
  // 在另一工作目录安装，模拟过去已并存的两个范围。
  const global = run(["install", "-g", "--hooks", "file"], { home });
  assert.equal(global.status, 0, global.stderr);
  const ambiguous = run(["uninstall"], opts);
  assert.equal(ambiguous.status, 1);
  assert.match(ambiguous.stderr, /--scope/);
  assert.ok(existsSync(join(home, ".codex", "hooks.json")));
  const un = run(["uninstall", "-g"], opts);
  assert.equal(un.status, 0, un.stderr);
  assert.ok(!existsSync(join(home, ".codex", "hooks.json")));
  assert.equal(readFileSync(hooks, "utf8"), before);
  assert.ok(existsSync(join(project, ".specrune", ".state", "plugins", "codex.json")));
});

for (const invalid of ["project", "global"]) {
  test(`双清单且 ${invalid} 校验失败时，不能自动改选另一处卸载`, () => {
    const cwd = projectDir("specrune-codex-conflict-");
    const home = tempDir("specrune-codex-conflict-home-");
    const log = join(home, "cli.log");
    const opts = { cwd, home, env: { SPECRUNE_FAKE_CLI_LOG: log } };
    const local = run(["install", "--scope", "project"], opts);
    assert.equal(local.status, 0, local.stderr);
    const other = run(["install", "-g", "--hooks", "file"], { home });
    assert.equal(other.status, 0, other.stderr);
    const project = join(cwd, ".codex");
    const global = join(home, ".codex");
    const globalState = join(global, "specrune-install.json");
    if (invalid === "global") {
      write(globalState, "{");
    } else {
      const agents = join(project, "agents");
      const target = join(cwd, "linked-agents");
      renameSync(agents, target);
      symlinkSync(target, agents, process.platform === "win32" ? "junction" : "dir");
    }
    const hostFiles = ["hooks.json", ...expectedRels()];
    const files = [
      globalState,
      join(cwd, ".specrune", ".state", "plugins", "codex.json"),
      ...[project, global].flatMap((root) => hostFiles.map((rel) => join(root, rel))),
    ];
    const snapshot = () => files.map((file) => readFileSync(file, "utf8"));
    const before = snapshot();
    const results = [
      run(["status", "--json"], opts),
      run(["uninstall", "--dry-run"], opts),
      run(["uninstall"], opts),
    ];
    assert.deepEqual(results.map((r) => r.status), [1, 1, 1]);
    for (const result of results) assert.match(result.stderr, /--scope/);
    const explicit = run(["uninstall", "--scope", invalid], opts);
    assert.equal(explicit.status, 1, explicit.stderr);
    assert.match(explicit.stderr, invalid === "global" ? /JSON/ : /符号链接/);
    assert.deepEqual(snapshot(), before);
    assert.ok(!cliCalls(log).some(([cmd, sub]) => cmd === "skills" && sub === "remove"));
  });
}

test("项目旧副本清理保留嵌套的 CODEX_HOME 和自定义文件", () => {
  const cwd = projectDir("specrune-codex-nested-");
  const home = tempDir("specrune-codex-nested-home-");
  const legacy = join(cwd, ".codex", "specrune");
  const root = join(legacy, "profile");
  const opts = { cwd, home, env: { CODEX_HOME: root } };
  const install = run(["install", "-g", "--hooks", "file"], opts);
  assert.equal(install.status, 0, install.stderr);
  const custom = join(legacy, "bin", "custom");
  write(custom, "user data");
  const args = ["uninstall", "--scope", "project"];
  const preview = run([...args, "--dry-run"], opts);
  assert.equal(preview.status, 0, preview.stderr);
  const un = run(args, opts);
  assert.equal(un.status, 0, un.stderr);
  assert.ok(existsSync(join(root, "specrune-install.json")));
  for (const rel of ["hooks.json", ...expectedRels()]) assert.ok(existsSync(join(root, rel)), rel);
  assert.equal(readFileSync(custom, "utf8"), "user data");
  assert.ok(!preview.stdout.includes(legacy), preview.stdout);
});

test("项目旧副本清理不跟随 bin 目录链接", () => {
  const cwd = projectDir("specrune-codex-bin-link-");
  const legacy = join(cwd, ".codex", "specrune");
  const target = tempDir("specrune-codex-other-bin-");
  const bin = join(legacy, "bin");
  mkdirSync(legacy, { recursive: true });
  symlinkSync(target, bin, process.platform === "win32" ? "junction" : "dir");
  const file = join(target, bundledName());
  write(file, "user data");
  const un = run(["uninstall", "--scope", "project", "--force"], { cwd });
  assert.equal(un.status, 0, un.stderr);
  assert.equal(readFileSync(file, "utf8"), "user data");
  assert.ok(existsSync(bin));

  // 即使旧清单登记了二进制，也不能让共享安装器沿链接先行删除。
  const manifest = join(cwd, ".specrune", ".state", "plugins", "codex.json");
  for (const name of ["specrune", "specrune.exe"]) {
    const path = `specrune/bin/${name}`;
    write(join(target, name), "user data");
    write(manifest, JSON.stringify({ files: [{ path, sha256: contentHash("user data") }] }));
    const tracked = run(["uninstall", "--scope", "project", "--force"], { cwd });
    assert.equal(tracked.status, 1, name);
    assert.ok(existsSync(manifest));
    assert.equal(readFileSync(join(target, name), "utf8"), "user data");
  }
});

test("项目旧副本清理保留用户根下的同名二进制", () => {
  const cwd = projectDir("specrune-codex-old-root-");
  const root = join(cwd, ".codex");
  const opts = { cwd, env: { CODEX_HOME: join(root, "specrune") } };
  const binary = join(root, bundledRel());
  write(binary, "user CLI");
  const result = run(["uninstall", "--scope", "project", "--force"], opts);
  assert.equal(result.status, 0, result.stderr);
  assert.equal(readFileSync(binary, "utf8"), "user CLI");
});

test("项目旧副本清理预览和实际卸载只删除清单登记且摘要匹配的旧二进制并回收空目录", () => {
  const cwd = projectDir("specrune-codex-old-bin-");
  const root = join(cwd, ".codex");
  const binary = join(root, bundledRel());
  const manifest = join(cwd, ".specrune/.state/plugins/codex.json");
  const bytes = Buffer.from([0xff, 0x0d, 0x0a, 0x00]);
  write(binary, bytes);
  const sha256 = createHash("sha256").update(bytes).digest("hex");
  write(manifest, JSON.stringify({ protocol: 1, version: "0.8.0", files: [{ path: bundledRel(), sha256 }] }));
  const args = ["uninstall", "--scope", "project"];
  const preview = run([...args, "--dry-run"], { cwd });
  assert.equal(preview.status, 0, preview.stderr);
  assert.ok(preview.stdout.includes("  - " + bundledRel() + "\n"), preview.stdout);
  assert.deepEqual(readFileSync(binary), bytes);
  assert.ok(existsSync(manifest));
  const un = run(args, { cwd });
  assert.equal(un.status, 0, un.stderr);
  assert.ok(un.stdout.includes("  - " + bundledRel() + "\n"), un.stdout);
  assert.ok(!existsSync(manifest));
  assert.ok(!existsSync(binary));
  assert.ok(!existsSync(join(root, "specrune")));
});

test("同一 Codex 根不能由两个范围管理，--force 也不能跨范围卸载", () => {
  const home = tempDir("specrune-codex-overlap-home-");
  const cwd = projectDir("specrune-codex-overlap-project-");
  const opts = { cwd, home };
  const local = run(["install", "--scope", "project"], opts);
  assert.equal(local.status, 0, local.stderr);
  const blocked = run(["uninstall", "-g", "--dir", join(cwd, ".codex"), "--force"], opts);
  assert.equal(blocked.status, 1);
  assert.match(blocked.stderr, /重叠/);
  assert.ok(existsSync(join(cwd, ".codex", "hooks.json")));

  const global = run(["install", "-g", "--hooks", "file"], { cwd: home, home });
  assert.equal(global.status, 0, global.stderr);
  const other = run(["uninstall", "--scope", "project", "--force"], { cwd: home, home });
  assert.equal(other.status, 1);
  assert.match(other.stderr, /重叠/);
  assert.ok(existsSync(join(home, ".codex", "hooks.json")));
});

test("全局卸载不能通过目录链接清理项目 Hooks 和子代理", () => {
  const project = projectDir("specrune-codex-project-link-");
  const home = tempDir("specrune-codex-link-home-");
  const root = tempDir("specrune-codex-link-root-");
  const link = join(project, ".codex");
  symlinkSync(root, link, process.platform === "win32" ? "junction" : "dir");
  const install = run(["install", "--scope", "project"], { cwd: project, home });
  assert.equal(install.status, 0, install.stderr);
  for (const [cwd, dir] of [[home, link], [project, root]]) {
    const un = run(["uninstall", "-g", "--dir", dir], { cwd, home });
    assert.equal(un.status, 1, un.stderr);
    assert.match(un.stderr, /重叠/);
    for (const file of ["hooks.json", ...expectedRels()]) assert.ok(existsSync(join(root, file)));
  }
});

test("全局 --dir 指向其它宿主清单时，查询、安装与卸载都拒绝认领", () => {
  const root = tempDir("specrune-codex-other-host-");
  const path = "agents/specrune-check.md";
  const manifest = join(root, "specrune-install.json");
  const data = JSON.stringify({ host: "opencode", files: [{ path, sha256: contentHash("agent") }] });
  write(manifest, data);
  write(join(root, path), "agent");
  for (const command of ["status", "install", "uninstall"]) {
    const res = run([command, "-g", "--dir", root, command === "status" ? "--json" : "--force"]);
    assert.equal(res.status, 1);
    assert.match(res.stderr, /清单/);
    assert.equal(readFileSync(manifest, "utf8"), data);
    assert.equal(readFileSync(join(root, path), "utf8"), "agent");
    assert.ok(!existsSync(join(root, "hooks.json")));
  }
});

test("项目卸载不能经 agents 目录链接删除全局角色", () => {
  const cwd = projectDir("specrune-codex-agent-link-");
  const home = tempDir("specrune-codex-agent-link-home-");
  const install = run(["install", "-g", "--hooks", "file"], { cwd, home });
  assert.equal(install.status, 0, install.stderr);
  const root = join(home, ".codex");
  mkdirSync(join(cwd, ".codex"));
  symlinkSync(join(root, "agents"), join(cwd, ".codex", "agents"),
    process.platform === "win32" ? "junction" : "dir");
  const un = run(["uninstall", "--scope", "project"], { cwd, home });
  assert.equal(un.status, 1, un.stderr);
  assert.match(un.stderr, /符号链接/);
  for (const rel of expectedRels()) assert.ok(existsSync(join(root, rel)), rel);
});

test("-g 与 --scope 同时出现是用法错误", () => {
  assert.equal(run(["install", "-g", "--scope", "global"]).status, 2);
  assert.equal(run(["install", "--scope", "project", "-g"]).status, 2);
});

test("install 调 skills install 并记录落点；uninstall 调 skills remove", () => {
  const project = projectDir("specrune-codex-skills-");
  const log = join(project, "cli.log");
  const cli = fakeSkillsCli(project);
  const env = { SPECRUNE_BIN: cli, SPECRUNE_FAKE_CLI_LOG: log };

  const res = run(["install", "--dir", project], { env });
  assert.equal(res.status, 0, res.stderr);
  const installCall = cliCalls(log).find((args) => args[0] === "skills" && args[1] === "install");
  assert.deepEqual(installCall, [
    "skills",
    "install",
    "--adapter",
    "codex",
    "--scope",
    "project",
    "--dir",
    join(resolve(project)),
    "--json",
  ]);
  const state = readJson(join(project, ".specrune", ".state", "plugins", "codex.json"));
  assert.equal(state.skills.scope, "project");
  assert.equal(state.skills.sharedRoot, "/fake/project/agents/skills");
  assert.equal(state.cli, "global");

  const statusRes = run(["status", "--json", "--dir", project], { env });
  assert.equal(statusRes.status, 0, statusRes.stderr);
  const status = JSON.parse(statusRes.stdout);
  assert.equal(status.skills.source, "cli");
  assert.equal(status.skills.scope, "project");
  assert.equal(status.cli, "global");

  const un = run(["uninstall", "--dir", project], { env });
  assert.equal(un.status, 0, un.stderr);
  const removeCall = cliCalls(log).find((args) => args[0] === "skills" && args[1] === "remove");
  assert.deepEqual(removeCall, [
    "skills",
    "remove",
    "--adapter",
    "codex",
    "--scope",
    "project",
    "--dir",
    join(resolve(project)),
    "--json",
  ]);
});

test("skills 失败时安装退出非 0 并给出重跑命令", () => {
  const project = projectDir("specrune-codex-skills-fail-");
  const log = join(project, "cli.log");
  const cli = fakeSkillsCli(project);
  const res = run(["install", "--dir", project], {
    env: { SPECRUNE_BIN: cli, SPECRUNE_FAKE_CLI_LOG: log, SPECRUNE_FAKE_CLI_EXIT: "1" },
  });
  assert.equal(res.status, 1);
  assert.match(res.stderr, /技能安装失败/);
  assert.match(res.stderr, /重跑: specrune skills install/);
  assert.match(res.stderr, /安装未完成/);
  assert.ok(existsSync(join(project, ".codex", "agents", "specrune-implement.toml")));
});

test("skills 失败的重跑命令给含空格的路径加引号", () => {
  const root = tempDir("specrune-codex-rerun-");
  const project = join(root, "my project");
  mkdirSync(join(project, ".specrune"), { recursive: true });
  const cli = fakeSkillsCli(join(root, "cli"));
  const res = run(["install", "--dir", project], {
    cwd: project,
    env: { SPECRUNE_BIN: cli, SPECRUNE_FAKE_CLI_EXIT: "1" },
  });
  assert.equal(res.status, 1);
  assert.ok(
    res.stderr.includes(`--dir "${resolve(project)}"`),
    `重跑命令必须给含空格的路径加引号：${res.stderr}`,
  );
});

test("检测到全局 ~/.codex 痕迹时默认拒绝，--force 才继续", () => {
  const project = projectDir("specrune-codex-global-dup-");
  const home = tempDir("specrune-codex-global-dup-home-");
  mkdirSync(join(home, ".codex", "agents"), { recursive: true });
  writeFileSync(join(home, ".codex", "agents", "specrune-implement.toml"), 'name = "x"\n', "utf8");

  const blocked = run(["install", "--dir", project], { cwd: project, home });
  assert.equal(blocked.status, 1);
  assert.match(blocked.stderr, /全局 ~\/\.codex/);
  assert.ok(!existsSync(join(project, ".codex")), "拒绝时不得写入项目文件");

  const forced = run(["install", "--dir", project, "--force"], { cwd: project, home });
  assert.equal(forced.status, 0, forced.stderr);
  assert.match(forced.stderr, /重复加载/);
});

test("检测到全局 hooks.json 的自有命令也算安装痕迹", () => {
  const project = projectDir("specrune-codex-global-hooks-");
  const home = tempDir("specrune-codex-global-hooks-home-");
  mkdirSync(join(home, ".codex"), { recursive: true });
  writeFileSync(
    join(home, ".codex", "hooks.json"),
    JSON.stringify(
      { hooks: { SessionStart: [{ hooks: [{ type: "command", command: HOOK_COMMAND }] }] } },
      null,
      2,
    ),
    "utf8",
  );

  const blocked = run(["install", "--dir", project], { cwd: project, home });
  assert.equal(blocked.status, 1);
  assert.match(blocked.stderr, /重复注入/);
  assert.ok(blocked.stderr.includes(join(home, ".codex", "hooks.json")));
  assert.ok(!existsSync(join(project, ".codex")), "拒绝时不得写入项目文件");
});

test("未知子命令、未知参数与冲突选项是用法错误", () => {
  assert.equal(run(["bogus"]).status, 2);
  assert.equal(run(["install", "--nope"]).status, 2);
  assert.equal(run(["install", "--hooks", "unknown"]).status, 2);
  assert.equal(run(["install", "--scope", "project", "--hooks", "plugin"]).status, 2);
  assert.equal(run(["uninstall", "--hooks", "file"]).status, 2);
  assert.equal(run(["status", "--force"]).status, 2);
  assert.equal(run(["install", "--json"]).status, 2);
  assert.equal(run(["uninstall", "--dry-run", "--json"]).status, 2);
});

function expectedGlobalHookCommand(source) {
  return `${JSON.stringify(resolve(source))} codex-hook`;
}

test("project 安装不复制 CLI 二进制，hook 指向全局 CLI，状态记录 cli=global", () => {
  const project = projectDir("specrune-codex-global-cli-");
  const { path: source } = fakeBinary();
  const res = run(["install", "--dir", project], { env: { SPECRUNE_BIN: source } });
  assert.equal(res.status, 0, res.stderr);

  const target = join(project, ".codex", ...bundledRel().split("/"));
  assert.ok(!existsSync(target), "project 模式不得复制 CLI 二进制");

  const state = readJson(join(project, ".specrune", ".state", "plugins", "codex.json"));
  assert.equal(state.cli, "global");
  assert.equal(state.cliPath, resolve(source));
  assert.equal(state.files.some((file) => file.path === bundledRel()), false);

  const doc = readJson(join(project, ".codex", "hooks.json"));
  assert.equal(ourCommandCount(doc.hooks, join(project, ".codex"), [source]), 3);
  assert.equal(
    doc.hooks.SessionStart[0].hooks[0].command,
    expectedGlobalHookCommand(source),
    "hook 命令必须指向全局 CLI",
  );

  const statusRes = run(["status", "--json", "--dir", project]);
  assert.equal(statusRes.status, 0, statusRes.stderr);
  const status = JSON.parse(statusRes.stdout);
  assert.equal(status.cli, "global");
  assert.equal(status.hooks.command, expectedGlobalHookCommand(source));

  const again = run(["install", "--dir", project], { env: { SPECRUNE_BIN: source } });
  assert.equal(again.status, 0, again.stderr);
  assert.match(again.stdout, /未变 /);
});

test("项目路径含空格时 hook 命令整体加引号，重装判定未变", () => {
  const project = join(projectDir("specrune-codex-space-"), "John Doe", "project");
  mkdirSync(join(project, ".specrune"), { recursive: true });
  const { path: source } = fakeBinary();
  const first = run(["install", "--dir", project], { env: { SPECRUNE_BIN: source } });
  assert.equal(first.status, 0, first.stderr);

  const root = join(project, ".codex");
  const command = readJson(join(root, "hooks.json")).hooks.SessionStart[0].hooks[0].command;
  assert.equal(command, expectedGlobalHookCommand(source), "全局 CLI 路径必须整体加引号");

  const second = run(["install", "--dir", project], { env: { SPECRUNE_BIN: source } });
  assert.equal(second.status, 0, second.stderr);
  assert.match(second.stdout, /未变 /, "同一路径重装不得判成改动");
  assert.equal(ourCommandCount(readJson(join(root, "hooks.json")).hooks, root, [source]), 3);
});

test("hook 命令换成绝对路径时保留用户分组与其它事件", () => {
  const project = projectDir("specrune-codex-merge-bundled-");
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
  const { path: source } = fakeBinary();
  const res = run(["install", "--dir", project], { env: { SPECRUNE_BIN: source } });
  assert.equal(res.status, 0, res.stderr);

  const doc = readJson(hooksPath);
  assert.equal(doc.description, "mine");
  assert.equal(doc.custom, true);
  assert.equal(doc.hooks.SessionStart[0].hooks[0].command, "echo start");
  assert.ok(doc.hooks.Stop, "用户的 Stop hooks 必须保留");
  assert.equal(ourCommandCount(doc.hooks, join(project, ".codex"), [source]), 3);
});

test("升级替换旧的裸命令与旧绝对路径，不重复追加", () => {
  const project = projectDir("specrune-codex-upgrade-");
  const hooksPath = join(project, ".codex", "hooks.json");
  write(hooksPath, defaultHooks());
  const { path: source } = fakeBinary();

  const first = run(["install", "--dir", project], { env: { SPECRUNE_BIN: source } });
  assert.equal(first.status, 0, first.stderr);
  let doc = readJson(hooksPath);
  assert.equal(ourCommandCount(doc.hooks, join(project, ".codex"), [source]), 3);
  assert.equal(ourCommandCount(doc.hooks), 0, "裸命令必须已被替换");
  assert.equal(doc.hooks.SessionStart[0].hooks.length, 1, "不得追加第二条");

  // 模拟上一版安装：把命令改成同根 specrune/bin/ 下的旧文件名。
  const root = join(project, ".codex");
  const oldCommand = `${JSON.stringify(join(root, "specrune", "bin", "specrune-old"))} codex-hook`;
  const mutate = (value) => {
    if (Array.isArray(value)) return value.map(mutate);
    if (value && typeof value === "object") {
      const next = {};
      for (const [key, item] of Object.entries(value)) next[key] = mutate(item);
      if (isOurHookCommand(next.command, root, [source])) next.command = oldCommand;
      return next;
    }
    return value;
  };
  doc = mutate(doc);
  writeFileSync(hooksPath, JSON.stringify(doc, null, 2) + "\n", "utf8");

  const second = run(["install", "--dir", project], { env: { SPECRUNE_BIN: source } });
  assert.equal(second.status, 0, second.stderr);
  doc = readJson(hooksPath);
  assert.equal(ourCommandCount(doc.hooks, root, [source]), 3);
  assert.equal(ourCommandCount(doc.hooks), 0, "旧路径必须已被替换");
  assert.equal(doc.hooks.SessionStart[0].hooks.length, 1, "不得追加第二条");
  assert.doesNotMatch(JSON.stringify(doc), /specrune-old/);
});

test("卸载用状态里的 cliPath 擦除全局 CLI 命令，用户组保留", () => {
  const project = projectDir("specrune-codex-uninstall-cli-");
  const hooksPath = join(project, ".codex", "hooks.json");
  const { path: source } = fakeBinary();
  assert.equal(run(["install", "--dir", project], { env: { SPECRUNE_BIN: source } }).status, 0);

  const doc = readJson(hooksPath);
  doc.description = "mine";
  doc.custom = true;
  doc.hooks.SessionStart.push({ hooks: [{ type: "command", command: "echo start" }] });
  doc.hooks.Stop = [{ hooks: [{ type: "command", command: "echo stop" }] }];
  writeFileSync(hooksPath, JSON.stringify(doc, null, 2) + "\n", "utf8");

  // 卸载不依赖当前解析：状态里的 cliPath 足以认出全局 CLI 命令。
  const res = run(["uninstall", "--dir", project], { env: { SPECRUNE_BIN: "" } });
  assert.equal(res.status, 0, res.stderr);
  assert.ok(!existsSync(join(project, ".codex", "specrune")), "旧版二进制目录应被删除");
  assert.ok(
    !existsSync(join(project, ".specrune", ".state", "plugins", "codex.json")),
    "状态文件应删除",
  );

  const kept = readJson(hooksPath);
  assert.equal(ourCommandCount(kept.hooks, join(project, ".codex"), [source]), 0);
  assert.equal(kept.description, "mine");
  assert.equal(kept.custom, true);
  assert.ok(kept.hooks.Stop, "用户的 Stop hooks 必须保留");
  assert.equal(kept.hooks.SessionStart[0].hooks[0].command, "echo start");
});

test("SPECRUNE_BIN 指向目录时回显该路径，原生 Goal 平台不写入任何文件", () => {
  const project = projectDir("specrune-codex-broken-");
  // 目录存在但不是可读文件：定位只验存在性，读版本会失败。这时不能假装没事
  // ——回显用户填的路径，他才看得出是 SPECRUNE_BIN 指错了。
  const broken = tempDir("specrune-codex-broken-bin-");
  const res = run(["install", "--dir", project], { env: { SPECRUNE_BIN: broken } });
  if (supported) {
    assert.equal(res.status, 1);
    assert.match(res.stderr, /Goal 工作树锁/);
    assert.ok(res.stderr.includes(broken));
    assert.ok(!existsSync(join(project, ".codex")));
    return;
  }
  // 无法执行 CLI 时技能那一步必然 spawn 失败，所以退出码非 0；这里要钉的是
  // 「CLI 告警回显了用户填的路径」，别让技能失败掩盖它。
  const out = res.stdout + res.stderr;
  assert.ok(out.includes(`解析到的 specrune CLI 无法执行（${broken}`), out);
  assert.match(out, /安装未完成：技能未安装/);
});

test("机器上没有任何 CLI 且非交互：安装失败并给出安装命令，不落盘", () => {
  const project = projectDir("specrune-codex-missing-");
  const emptyBin = tempDir("specrune-codex-empty-bin-");
  const res = run(["install", "--dir", project], {
    env: { SPECRUNE_BIN: "", PATH: emptyBin },
  });
  assert.equal(res.status, 1, `缺 CLI 必须非零退出：${res.stdout}`);
  assert.match(res.stderr, /未找到可用的共享 CLI/);
  assert.match(res.stderr, /npm i -g specrune/);
  assert.ok(!existsSync(join(project, ".codex", "hooks.json")), "失败时不得写 hooks");
  assert.ok(!existsSync(join(project, ".codex", "specrune")), "不得写二进制目录");
  assert.ok(
    !existsSync(join(project, ".specrune", ".state", "plugins", "codex.json")),
    "失败时不得写状态",
  );
});

test("SPECRUNE_BIN 指向不存在的文件时，原生 Goal 不能静默改用 PATH 里的另一份 CLI", () => {
  const project = projectDir("specrune-codex-badbin-");
  const missing = join(tempDir("specrune-codex-badbin-src-"), "nope");
  const res = run(["install", "--dir", project], { env: { SPECRUNE_BIN: missing } });
  if (supported) {
    assert.equal(res.status, 1);
    assert.ok(res.stderr.includes(missing));
    assert.ok(!existsSync(join(project, ".codex")));
    return;
  }
  assert.equal(res.status, 0, res.stderr);
  assert.ok(res.stderr.includes(missing), "告警必须回显用户给的路径");
  assert.match(res.stderr, /SPECRUNE_BIN 指向的路径不存在/);
  assert.ok(!existsSync(join(project, ".codex", "specrune")), "不应写二进制目录");
  assert.equal(
    readJson(join(project, ".codex", "hooks.json")).hooks.SessionStart[0].hooks[0].command,
    expectedHookCommandFor(DEFAULT_CLI),
  );
});

test("重装时换了另一份 CLI：旧绝对命令被替换，不追加", () => {
  const project = projectDir("specrune-codex-downgrade-");
  const { path: first } = fakeBinary();
  assert.equal(run(["install", "--dir", project], { env: { SPECRUNE_BIN: first } }).status, 0);
  const root = join(project, ".codex");
  const hooksPath = join(root, "hooks.json");
  assert.equal(ourCommandCount(readJson(hooksPath).hooks, root, [first]), 3);

  // 用户把 PATH 上那份换成另一份 CLI：重装必须整体改写，而不是并排留两条。
  assert.equal(run(["install", "--dir", project]).status, 0);
  const doc = readJson(hooksPath);
  const commands = [];
  for (const [event, groups] of Object.entries(doc.hooks)) {
    if (event === "PreToolUse") {
      assert.equal(groups.length, 1);
      assert.equal(groups[0].hooks[0].command, JSON.stringify(DEFAULT_CLI) + " goal hook");
      const skill = readFileSync(join(root, "skills/specrune-goal/SKILL.md"), "utf8");
      assert.ok(skill.includes(JSON.stringify(DEFAULT_CLI) + " goal pin"));
      assert.ok(!skill.includes(first));
      continue;
    }
    for (const group of groups) {
      for (const entry of group.hooks) commands.push(entry.command);
    }
  }
  assert.deepEqual(
    commands,
    [expectedHookCommandFor(DEFAULT_CLI), expectedHookCommandFor(DEFAULT_CLI), expectedHookCommandFor(DEFAULT_CLI)],
    "hook 命令应全部指向当前共享 CLI",
  );
  assert.equal(ourCommandCount(doc.hooks, root, [DEFAULT_CLI]), 3);
  assert.equal(ourCommandCount(doc.hooks, root, [first]), 0, "旧路径必须已被替换");
  assert.ok(!existsSync(join(root, "specrune")), "旧版二进制目录不应存在");
  const state = readJson(join(project, ".specrune", ".state", "plugins", "codex.json"));
  assert.equal(state.cli, "global", "project 模式状态始终记录全局 CLI");
  assert.equal(state.cliPath, resolve(DEFAULT_CLI));
  assert.equal(state.files.some((file) => file.path === bundledRel()), false);
});

test("uninstall 遇非法 hooks JSON：不覆盖文件，仍清二进制与状态", () => {
  const project = projectDir("specrune-codex-uninstall-badjson-");
  const { path: source } = fakeBinary();
  assert.equal(run(["install", "--dir", project], { env: { SPECRUNE_BIN: source } }).status, 0);
  const hooksPath = join(project, ".codex", "hooks.json");
  const broken = '{"hooks": {"SessionStart": [';
  writeFileSync(hooksPath, broken);

  const res = run(["uninstall", "--dir", project], { env: { SPECRUNE_BIN: "" } });
  assert.equal(res.status, 0, res.stderr);
  assert.match(res.stderr, /未改动/);
  assert.equal(readFileSync(hooksPath, "utf8"), broken, "非法 JSON 必须原样保留");
  assert.ok(!existsSync(join(project, ".codex", "specrune")), "二进制目录仍应删除");
  assert.ok(
    !existsSync(join(project, ".specrune", ".state", "plugins", "codex.json")),
    "状态文件仍应删除",
  );
});

test("--dry-run 打印全局 CLI 与最终 hook 命令，不写盘", () => {
  const project = projectDir("specrune-codex-dry-bundled-");
  const { path: source } = fakeBinary();
  const res = run(["install", "--dry-run", "--dir", project], { env: { SPECRUNE_BIN: source } });
  assert.equal(res.status, 0, res.stderr);
  assert.ok(res.stdout.includes(source), "应打印解析到的二进制路径");
  assert.ok(
    res.stdout.includes(expectedGlobalHookCommand(source)),
    "应打印最终 hook 命令",
  );
  assert.ok(!existsSync(join(project, ".codex")), "dry-run 不应创建 .codex/");
  assert.ok(
    !existsSync(join(project, ".specrune", ".state", "plugins", "codex.json")),
    "dry-run 不应写状态文件",
  );
});

test("mergeHooks / scrubHooks 识别 .codex/specrune/bin 下的绝对命令", () => {
  const root = join(tempDir("specrune-codex-own-"), ".codex");
  const ours = `${JSON.stringify(join(root, "specrune", "bin", "specrune-old"))} codex-hook`;
  const raw =
    JSON.stringify(
      {
        hooks: {
          SessionStart: [{ hooks: [{ type: "command", command: ours, timeout: 3 }] }],
          Stop: [{ hooks: [{ type: "command", command: "echo stop" }] }],
        },
      },
      null,
      2,
    ) + "\n";

  assert.equal(isOurHookCommand(ours, root), true);
  assert.equal(isOurHookCommand(ours, join(root, "..", "other")), false);

  const merged = mergeHooks(raw, root);
  assert.equal(merged.changed, true, merged.error);
  const doc = JSON.parse(merged.content);
  assert.equal(doc.hooks.SessionStart[0].hooks.length, 1, "同 matcher 的自有组不得重复追加");
  assert.equal(doc.hooks.SessionStart[0].hooks[0].command, expectedHookCommand(root));
  assert.equal(doc.hooks.SessionStart[0].hooks[0].timeout, 3, "timeout 等字段必须保留");

  const scrubbed = scrubHooks(merged.content, root);
  assert.equal(scrubbed.changed, true, scrubbed.error);
  const after = JSON.parse(scrubbed.content);
  assert.equal("SessionStart" in after.hooks, false, "只剩我们的条目时事件键应删除");
  assert.ok(after.hooks.Stop, "用户的 Stop hooks 必须保留");
});

test("包内缺 installer-core 时提示重装插件，而不是抛裸模块错误", () => {
  const root = tempDir("specrune-codex-broken-pkg-");
  // 不补 lib/installer-core.mjs：模拟被裁掉文件的破损插件包。
  const pkgDir = copyPackage(join(root, "node_modules", "specrune-codex"), false);
  const res = spawnSync(process.execPath, [join(pkgDir, "bin", "specrune-codex.mjs"), "status"], {
    encoding: "utf8",
    cwd: root,
    env: { ...process.env, HOME: root, USERPROFILE: root, CODEX_HOME: "", SPECRUNE_BIN: "" },
  });
  assert.equal(res.status, 1);
  assert.match(res.stderr, /插件包不完整/);
  assert.match(res.stderr, /请重新安装本插件/);
  // 包名必须钉在指南那句话里。只断言「stderr 含包名」是空转：`\n原始错误: Cannot find
  // module '<tmp>/node_modules/specrune-codex/lib/...'` 自带包名，指南写错也照样绿。
  assert.match(
    res.stderr,
    /请重新安装本插件（npx specrune-codex install；想把安装器常驻时用 npm i -g specrune-codex）/,
    "重装指引里的包名必须是本插件",
  );
});

test("--version 打印包版本，不碰 npm", () => {
  const result = run(["--version"]);
  assert.equal(result.status, 0, result.stderr);
  assert.equal(result.stdout, `${PKG_VERSION}\n`);
  assert.equal(run(["-v"]).stdout, `${PKG_VERSION}\n`);
});

test("upgrade 是未知命令，退出 2", () => {
  const result = run(["upgrade", "--check"]);
  assert.equal(result.status, 2, result.stderr);
  assert.match(result.stderr, /未知子命令：upgrade/);
});

test("经 npx 运行成功后不落 npm 全局，stderr 末尾提示事后经 npx 取用", () => {
  const result = run(["install", "--dir", projectDir("specrune-codex-npx-")], { env: { npm_lifecycle_event: "npx" } });
  assert.equal(result.status, 0, result.stderr);
  assert.doesNotMatch(result.stderr, /npm i -g/, "经 npx 运行不再把自己落成 npm 全局");
  assert.equal(result.stderr.trimEnd().split("\n").pop(), "安装器经 npx 取用，未装进 npm 全局；之后：npx specrune-codex status | uninstall");
});

test("嵌套的 .specrune 不能遮住 Git 根的 Hooks，显式项目只检查目标目录链", () => {
  const { root, cwd: repo, invoke } = nativeHost();
  mkdirSync(join(repo, ".git"));
  const nested = join(repo, "nested");
  write(join(nested, ".specrune", "workflow.md"), "# workflow");
  const existing = join(repo, ".codex", "hooks.json");
  write(existing, defaultHooks());
  const home = dirname(root);
  for (const args of [["install"], ["plugin", "install"], ["install", "--scope", "project"]]) {
    const result = run([...args, "--dry-run"], { cwd: nested, home });
    assert.equal(result.status, 1, result.stdout);
    assert.ok(result.stderr.includes(existing), result.stderr);
  }
  const elsewhere = projectDir("specrune-codex-elsewhere-");
  const blocked = run(["install", "--dir", nested, "--force"], { cwd: elsewhere, home });
  assert.equal(blocked.status, 1, blocked.stdout);
  assert.ok(blocked.stderr.includes(existing), blocked.stderr);
  assert.ok(!existsSync(join(nested, ".codex")));
  invoke(["install", "--scope", "project", "--dir", elsewhere]);
  assert.ok(existsSync(join(elsewhere, ".codex", "hooks.json")));
  assert.equal(readFileSync(existing, "utf8"), defaultHooks());
});

test("编程调用 uninstall 不需要伪造命令行字段即可卸载全局插件", () => {
  const { root, cwd, invoke, env } = nativeHost();
  invoke([]);
  const entry = join(cwd, "remove.mjs");
  write(entry, [
    'import { pathToFileURL } from "node:url";',
    'const { uninstall } = await import(pathToFileURL(process.argv[2]));',
    'process.exitCode = uninstall({ scope: "global", scopeExplicit: true });',
  ].join("\n"));
  const result = run([join(INSTALLER_ROOT, "src/install.mjs")], { cwd, home: dirname(root), env, entry });
  assert.equal(result.status, 0, result.stderr);
  assert.ok(!existsSync(join(root, "specrune-install.json")));
  assert.ok(!existsSync(join(root, "specrune-marketplace")));
  invoke(["install", "-g"]);
  write(entry, [
    'import { pathToFileURL } from "node:url";',
    'const { uninstall, parse } = await import(pathToFileURL(process.argv[2]));',
    'process.exitCode = uninstall(parse(["install", "-g"]));',
  ].join("\n"));
  const reused = run([join(INSTALLER_ROOT, "src/install.mjs")], { cwd, home: dirname(root), env, entry });
  assert.equal(reused.status, 0, reused.stderr);
  assert.equal(JSON.parse(invoke(["plugin", "status", "--json"])).installed, false);
});

test("沿用全局清单修复插件前仍检查 --dir 指向的项目", () => {
  const { invoke, status } = nativeHost();
  invoke(["install", "-g", "--hooks", "plugin"]);
  invoke(["plugin", "uninstall"]);
  const project = projectDir("specrune-codex-inherited-");
  const existing = join(project, ".codex", "hooks.json");
  write(existing, defaultHooks());
  assert.ok(invoke(["install", "--dir", project, "--force"], 1).includes(existing));
  assert.equal(status().hooks.incomplete, true);
  assert.equal(readFileSync(existing, "utf8"), defaultHooks());
});

test("同一个项目通过目录链接和实际路径重装不会重复或误拒绝", () => {
  const parent = tempDir("specrune-codex-alias-");
  const home = tempDir("specrune-codex-alias-home-");
  const project = projectDir("specrune-codex-physical-");
  const alias = join(parent, "alias");
  symlinkSync(project, alias, process.platform === "win32" ? "junction" : "dir");
  for (const dir of [alias, alias, project]) {
    const installed = run(["install", "--scope", "project", "--dir", dir], { home });
    assert.equal(installed.status, 0, installed.stderr);
    const doc = readJson(join(project, ".codex", "hooks.json"));
    assert.equal(ourCommandCount(doc, "", [DEFAULT_CLI]), 3);
  }
});

test("宿主一键安装、查询、补回缺失的 Goal、卸载，保留用户钩子和其他宿主技能", posixGoal, () => {
  const root = projectDir("codex-host-and-goal-");
  const invoke = (...args) => {
    const result = run([...args, "--dir", root]);
    assert.equal(result.status, 0, result.stderr);
    return result.stdout;
  };
  const hooks = join(root, ".codex/hooks.json");
  const skill = join(root, ".codex/skills/specrune-goal");
  const shared = join(root, ".agents/skills/specrune-goal/SKILL.md");
  const user = { hooks: { PreToolUse: [{ matcher: "Bash", hooks: [{ type: "command", command: "echo user" }] }] } };
  write(hooks, JSON.stringify(user));
  write(shared, "shared");
  assert.match(invoke("install", "--dry-run"), /specrune-goal: created/);
  assert.ok(!existsSync(skill));
  assert.deepEqual(readJson(hooks), user);
  assert.match(invoke("install"), /specrune-goal: created/);
  assert.equal(readJson(hooks).hooks.PreToolUse.length, 2);
  const status = () => JSON.parse(invoke("status", "--json")).goal;
  assert.deepEqual(status(), { installed: true, hook: true, supported: true, runtime: "cli" });
  assert.match(invoke("status"), /specrune-goal: 已安装，PreToolUse 已挂载/);
  const before = readFileSync(hooks, "utf8");
  unlinkSync(join(skill, "SKILL.md"));
  const doc = readJson(hooks);
  doc.hooks.PreToolUse.pop();
  write(hooks, JSON.stringify(doc));
  assert.deepEqual(status(), { installed: false, hook: false, supported: true, runtime: "cli" });
  assert.match(invoke("install"), /specrune-goal: updated/);
  assert.equal(readFileSync(hooks, "utf8"), before);
  assert.ok(existsSync(join(skill, "SKILL.md")));
  assert.ok(!existsSync(join(skill, "scripts")));
  assert.match(invoke("uninstall", "--dry-run"), /specrune-goal: removed/);
  assert.ok(existsSync(join(skill, "SKILL.md")));
  assert.equal(readFileSync(hooks, "utf8"), before);
  invoke("uninstall");
  assert.deepEqual(readJson(hooks), user);
  assert.equal(readFileSync(shared, "utf8"), "shared");
  assert.ok(!existsSync(skill));
  assert.deepEqual(status(), { installed: false, hook: false, supported: true, runtime: null });
});

test("升级接管已单装的 Goal，旧清单不丢失，宿主卸载不留重复钩子", posixGoal, () => {
  const root = projectDir("codex-legacy-goal-");
  const hooks = join(root, ".codex/hooks.json");
  const skill = join(root, ".codex/skills/specrune-goal");
  const file = join(skill, "SKILL.md");
  const record = join(skill, ".install.json");
  assert.equal(run(["goal", "install", "--dir", root]).status, 0);
  const state = readJson(record);
  write(file, "prior managed release");
  state.files["SKILL.md"] = createHash("sha256").update(readFileSync(file)).digest("hex");
  write(record, JSON.stringify(state));
  for (const action of ["updated", "unchanged"]) {
    const result = run(["install", "--dir", root]);
    assert.equal(result.status, 0, result.stderr);
    assert.match(result.stdout, new RegExp("specrune-goal: " + action));
    assert.equal(readJson(hooks).hooks.PreToolUse.length, 1);
    assert.equal(readJson(hooks).hooks.SessionStart.length, 1);
    assert.ok(readFileSync(file, "utf8").includes(JSON.stringify(DEFAULT_CLI) + " goal pin"));
  }
  assert.equal(run(["uninstall", "--dir", root]).status, 0);
  assert.ok(!existsSync(hooks));
  assert.ok(!existsSync(skill));
});

test("活动 Goal 或技能漂移时，在删除宿主与共享技能之前停止，包括 --force", posixGoal, () => {
  const root = projectDir("codex-goal-preflight-");
  const skill = join(root, ".codex/skills/specrune-goal");
  const agent = join(root, ".codex/agents/specrune-check.toml");
  const hooks = join(root, ".codex/hooks.json");
  const receipt = join(root, ".specrune/.runtime/codex-goal/thread.json");
  const log = join(root, "calls.log");
  const env = { SPECRUNE_FAKE_CLI_LOG: log };
  assert.equal(run(["install", "--dir", root]).status, 0);
  const current = readFileSync(hooks, "utf8");
  write(receipt, JSON.stringify({ phase: "running" }));
  for (const action of ["install", "uninstall"]) {
    const attempt = run([action, "--dir", root, "--force"], { env });
    assert.equal(attempt.status, 1);
    assert.match(attempt.stderr, /仍有活动/);
  }
  write(receipt, JSON.stringify({ phase: "released" }));
  write(join(skill, "SKILL.md"), "local changes");
  const attempt = run(["uninstall", "--dir", root, "--force"], { env });
  assert.equal(attempt.status, 1);
  assert.match(attempt.stderr, /保留已修改/);
  assert.ok(existsSync(agent));
  assert.ok(existsSync(join(root, ".specrune/.state/plugins/codex.json")));
  assert.equal(readFileSync(hooks, "utf8"), current);
  assert.equal(cliCalls(log).filter(([cmd]) => cmd === "skills").length, 0);
});

test("PATH 没有 Python 或 Go 时仍能安装、运行主 CLI 的 Goal Hook 并卸载", posixGoal, () => {
  const root = projectDir("codex-host-no-python-");
  const binary = fakeSkillsCli(tempDir("codex-no-python-"));
  const env = { PATH: dirname(binary) };
  const hooks = join(root, ".codex/hooks.json");
  const skill = join(root, ".codex/skills/specrune-goal");
  const result = run(["install", "--dir", root], { env });
  assert.equal(result.status, 0, result.stderr);
  assert.ok(existsSync(join(root, ".codex/agents/specrune-check.toml")));
  assert.ok(!existsSync(join(skill, "scripts")));
  const installed = readJson(hooks).hooks.PreToolUse[0].hooks[0];
  assert.equal(installed.command, JSON.stringify(binary) + " goal hook");
  const hook = spawnSync("/bin/sh", ["-c", installed.command], { cwd: root, env, input: "{}", encoding: "utf8" });
  assert.equal(hook.status, 0, hook.stderr);
  assert.equal(hook.stdout, "");
  assert.equal(readJson(hooks).hooks.SessionStart.length, 1);
  assert.equal(readJson(hooks).hooks.PreToolUse.length, 1);
  assert.equal(run(["uninstall", "--dir", root], { env }).status, 0);
  assert.ok(!existsSync(skill));
  assert.ok(!existsSync(hooks));
});

test("缺解释器、禁用项目和清单丢失时也必须预检活动 Goal", posixGoal, () => {
  for (const mode of ["missing-python", "disabled", "missing-manifest"]) {
    const root = projectDir("codex-goal-active-");
    assert.equal(run(["install", "--dir", root]).status, 0);
    write(join(root, ".specrune/.runtime/codex-goal/thread.json"), '{"phase":"running"}');
    const env = {};
    if (mode === "missing-python") env.PATH = dirname(fakeSkillsCli(tempDir("no-python-")));
    if (mode === "disabled") write(join(root, ".specrune-disabled"), "");
    if (mode === "missing-manifest") unlinkSync(join(root, ".codex/skills/specrune-goal/.install.json"));
    const command = mode === "missing-manifest" ? "uninstall" : "install";
    const attempt = run([command, "--force", "--dir", root], { env });
    assert.equal(attempt.status, 1, mode + ": " + attempt.stdout);
    assert.match(attempt.stderr, /仍有活动/);
    assert.ok(existsSync(join(root, ".codex/agents/specrune-check.toml")));
  }
});

test("宿主兼容空白与 null 钩子文件，无法合并时警告并保留旧内容", posixGoal, () => {
  for (const raw of ["  ", "null", '{"hooks":null}', "[]", '{"hooks":"bad"}']) {
    const root = projectDir("codex-goal-hooks-shape-");
    const file = join(root, ".codex/hooks.json");
    write(file, raw);
    const result = run(["install", "--dir", root]);
    assert.equal(result.status, 0, result.stderr);
    assert.ok(existsSync(join(root, ".codex/agents/specrune-check.toml")));
    if (raw === "[]" || raw.includes("bad")) {
      assert.equal(readFileSync(file, "utf8"), raw);
      assert.match(result.stderr, /保留原文件/);
      assert.ok(!existsSync(join(root, ".codex/skills/specrune-goal")));
    } else {
      assert.equal(readJson(file).hooks.PreToolUse?.length, 1, raw);
      assert.equal(readJson(file).hooks.SessionStart.length, 1);
    }
  }
});

test("卸载只清理由宿主填充的钩子，原有空事件保持原样", posixGoal, () => {
  const root = projectDir("codex-goal-hooks-empty-");
  const file = join(root, ".codex/hooks.json");
  const original = { custom: true, hooks: { PreToolUse: [], Stop: [] } };
  write(file, JSON.stringify(original));
  assert.equal(run(["install", "--dir", root]).status, 0);
  assert.equal(run(["uninstall", "--dir", root]).status, 0);
  assert.deepEqual(readJson(file), original);
});

test("状态独立报告 Goal 文件漂移和实际挂载的处理器", posixGoal, () => {
  const root = projectDir("codex-goal-status-");
  assert.equal(run(["install", "--dir", root]).status, 0);
  write(join(root, ".codex/skills/specrune-goal/SKILL.md"), "modified");
  const status = JSON.parse(run(["status", "--json", "--dir", root]).stdout);
  assert.match(status.goal.error, /specrune-goal\/SKILL.md/);
  assert.equal(status.goal.installed, false);
  assert.equal(status.goal.hook, true);
});

// 以旧版真实的清单格式生成测试项目，不要求开发机保留已移除的运行时代码。
function legacyGoal(version = 1) {
  const root = realpathSync(projectDir("codex-goal-legacy-"));
  const dir = join(root, ".codex/skills/specrune-goal");
  const hooks = join(root, ".codex/hooks.json");
  const manifest = join(dir, ".install.json");
  const files = {};
  const scripts = version === 1 ? ["guard.py", "hook.py", "service.py", "isolation.py"] : ["specrune-goal"];
  for (const name of ["SKILL.md", "agents/openai.yaml", ...scripts.map((name) => "scripts/" + name)]) {
    const data = "managed " + name;
    write(join(dir, name), data);
    files[name] = createHash("sha256").update(data).digest("hex");
  }
  write(manifest, JSON.stringify({
    version, files, original: { file: true, hooks: true, event: true },
  }));
  if (version === 2) chmodSync(join(dir, "scripts/specrune-goal"), 0o755);
  const command = version === 1 ? "python3 -B '" + join(dir, "scripts/hook.py") + "'"
    : "'" + join(dir, "scripts/specrune-goal") + "' hook";
  const old = { type: "command", timeout: 5, command };
  const user = { type: "command", timeout: 1, command: "echo user" };
  const group = { matcher: "Bash", custom: "keep", hooks: [user, old] };
  write(hooks, JSON.stringify({ hooks: { PreToolUse: [group] } }));
  write(join(dir, "scripts/user.py"), "user file");
  return { root, dir, hooks, manifest, group, scripts };
}

for (const [version, runtime] of [[1, "python"], [2, "go"]]) {
  test(`v${version} 升级只移除旧清单受管文件，原位替换处理器，重复安装不重复挂载`, posixGoal, () => {
    const { root, dir, hooks, group, manifest } = legacyGoal(version);
    const cli = fakeSkillsCli(tempDir("codex-migrate-no-python-"));
    const env = { PATH: dirname(cli) };
    const status = () => JSON.parse(run(["status", "--dir", root, "--json"], { env }).stdout).goal;
    assert.deepEqual(status(), { installed: true, hook: true, supported: true, runtime });
    const preview = run(["install", "--dry-run", "--dir", root], { env });
    assert.equal(preview.status, 0, preview.stderr);
    assert.match(preview.stdout, /specrune-goal: updated/);
    assert.deepEqual(readJson(hooks).hooks.PreToolUse, [group]);
    assert.equal(readJson(manifest).version, version);
    group.hooks[1].command = JSON.stringify(cli) + " goal hook";
    for (const action of ["updated", "unchanged"]) {
      const out = run(["install", "--dir", root], { env });
      assert.equal(out.status, 0, out.stderr);
      assert.match(out.stdout, new RegExp("specrune-goal: " + action));
      assert.deepEqual(status(), { installed: true, hook: true, supported: true, runtime: "cli" });
      assert.deepEqual(readJson(hooks).hooks.PreToolUse, [group]);
      assert.deepEqual(readdirSync(join(dir, "scripts")), ["user.py"]);
      assert.equal(readJson(manifest).version, 3);
      assert.equal(readJson(manifest).cliPath, cli);
      assert.deepEqual(Object.keys(readJson(manifest).files).sort(), [
        "SKILL.md", "agents/openai.yaml",
      ]);
    }
    assert.equal(run(["uninstall", "--dir", root], { env }).status, 0);
    group.hooks.pop();
    assert.deepEqual(readJson(hooks), { hooks: { PreToolUse: [group] } });
    assert.deepEqual(readdirSync(join(dir, "scripts")), ["user.py"]);
    assert.equal(readFileSync(join(dir, "scripts/user.py"), "utf8"), "user file");
  });

  test(`v${version} 单装可直接卸载，篡改的脚本或程序使升级和卸载停止`, posixGoal, () => {
    const { root, dir, hooks, scripts, group } = legacyGoal(version);
    const file = join(dir, "scripts", scripts[0]);
    const original = readFileSync(file);
    const raw = readFileSync(hooks);
    write(file, "user changes");
    for (const action of ["install", "uninstall"]) {
      const attempt = run(["goal", action, "--dir", root]);
      assert.equal(attempt.status, 1);
      assert.match(attempt.stderr, /保留已修改/);
      assert.deepEqual(readFileSync(hooks), raw);
      assert.equal(readFileSync(file, "utf8"), "user changes");
    }
    writeFileSync(file, original);
    const result = run(["goal", "uninstall", "--dir", root]);
    assert.equal(result.status, 0, result.stderr);
    group.hooks.pop();
    assert.deepEqual(readJson(hooks), { hooks: { PreToolUse: [group] } });
    assert.deepEqual(readdirSync(join(dir, "scripts")), ["user.py"]);
  });
}

test("v2 切换处理器后遇清单并发编辑，持锁回滚技能、处理器和旧程序，保留编辑", posixGoal, () => {
  const { root, dir, hooks, manifest } = legacyGoal(2);
  const binary = join(dir, "scripts/specrune-goal");
  chmodSync(binary, 0o751);
  const files = [hooks, binary, join(dir, "SKILL.md"), join(dir, "agents/openai.yaml")];
  const snapshot = () => files.map((file) => readFileSync(file));
  const before = snapshot();
  const locks = new GoalLocks();
  const other = new GoalLocks();
  try {
    const cli = locks.select({}, testCli);
    other.select({}, testCli);
    const plan = prepareHostGoal({
      targets: { projectRoot: root }, goalLocks: locks, bundledBinary: cli,
      platform: process.platform, arch: process.arch,
    }, "install");
    assert.throws(() => other.acquire(root), /工作树锁/);
    write(manifest, "concurrent edit");
    assert.throws(() => plan.commit(), /安装期间文件变化/);
    assert.deepEqual(snapshot(), before);
    assert.equal(statSync(binary).mode & 0o777, 0o751);
    assert.equal(readFileSync(manifest, "utf8"), "concurrent edit");
    assert.throws(() => other.acquire(root), /工作树锁/);
    locks.close();
    other.acquire(root);
  } finally {
    locks.close();
    other.close();
  }
});

test("v1 升级拒绝修改过的脚本、处理器、未受管的原生文件和运行中的任务", posixGoal, () => {
  for (const mode of ["edited", "hook", "unmanaged", "active"]) {
    const { root, dir, hooks, manifest, group, scripts } = legacyGoal();
    const binary = join(dir, "scripts/specrune-goal");
    if (mode === "edited") write(join(dir, "scripts/service.py"), "user changes");
    if (mode === "hook") {
      group.hooks[1].timeout = 7;
      write(hooks, JSON.stringify({ hooks: { PreToolUse: [group] } }));
    }
    if (mode === "unmanaged") write(binary, "user file");
    if (mode === "active") write(join(root, ".specrune/.runtime/codex-goal/thread.json"), '{"phase":"running"}');
    const files = [hooks, manifest, ...scripts.map((n) => join(dir, "scripts", n)), join(dir, "SKILL.md")];
    const snapshot = () => files.map((f) => readFileSync(f, "utf8"));
    const before = snapshot();
    const attempt = run(["install", "--dir", root, "--force"]);
    assert.equal(attempt.status, 1, mode);
    assert.match(attempt.stderr, /保留已修改|冲突或已修改|仍有活动/);
    assert.deepEqual(snapshot(), before);
    assert.ok(!existsSync(join(root, ".codex/agents")));
    if (mode === "unmanaged") assert.equal(readFileSync(binary, "utf8"), "user file");
    else assert.ok(!existsSync(binary));
  }
});

test("项目安装和兼容单装均拒绝已登记的全局插件和外来 Goal 处理器", posixGoal, () => {
  const cwd = projectDir("codex-goal-conflicting-source-");
  const home = tempDir("codex-goal-foreign-");
  const skill = join(cwd, ".codex/skills/specrune-goal");
  const file = join(cwd, ".codex/hooks.json");
  const config = join(home, ".codex/config.toml");
  const attempt = (pattern) => {
    for (const args of [["install", "--scope", "project", "--force"], ["goal", "install"]]) {
      const result = run(args, { cwd, home });
      assert.equal(result.status, 1, result.stdout);
      assert.match(result.stderr, pattern);
      assert.equal(existsSync(skill), false);
      assert.equal(existsSync(join(cwd, ".codex/agents")), false);
    }
  };
  write(config, '[plugins."specrune@specrune-local"]\nenabled = true\n');
  attempt(/重复注入/);
  unlinkSync(config);
  const command = '"${PLUGIN_ROOT}/skills/specrune-goal/scripts/specrune-goal" hook';
  const foreign = { hooks: { PreToolUse: [{ matcher: "Bash", hooks: [{ type: "command", command }] }] } };
  write(file, JSON.stringify(foreign));
  attempt(/Goal Hook/);
  assert.deepEqual(readJson(file), foreign);
});

test("在可见项目的 Goal 运行期间禁止修改全局原生插件，查询不受影响", posixGoal, () => {
  const { cwd, invoke, status, skills } = nativeHost();
  invoke(["install", "-g"]);
  const original = status();
  const receipt = join(cwd, ".specrune/.runtime/codex-goal/thread.json");
  write(receipt, '{"phase":"finishing"}');
  for (const action of ["install", "uninstall"]) {
    assert.match(invoke([action, "-g", "--force"], 1), /仍有活动/);
  }
  assert.deepEqual(status(), original);
  assert.deepEqual(skills().filter((args) => args[1] === "remove"), []);
  write(receipt, '{"phase":"released"}');
  invoke(["uninstall", "-g"]);
  assert.equal(status().installed, false);
});

test("宿主拒绝 hooks.json 重复键，在初始化、写入和卸载前停止", () => {
  const root = tempDir("codex-duplicate-hooks-");
  const hooks = join(root, ".codex/hooks.json");
  const agent = join(root, ".codex/agents/specrune-check.toml");
  const manifest = join(root, ".specrune/.state/plugins/codex.json");
  const log = join(root, "calls.log");
  const blocked = (action, raw) => {
    write(hooks, raw);
    const result = run([action, "--dir", root, "--force"], { env: { SPECRUNE_FAKE_CLI_LOG: log } });
    assert.equal(result.status, 1, result.stdout);
    assert.match(result.stderr, /hooks\.json.*重复/);
    assert.deepEqual(readFileSync(hooks), Buffer.from(raw));
    assert.ok(!cliCalls(log).some(([cmd]) => cmd === "init" || cmd === "skills"));
  };
  blocked("install", '{"hooks":{"Stop":[]},"h\\u006foks":{}}');
  assert.ok(!existsSync(join(root, ".specrune")));
  assert.ok(!existsSync(agent));
  unlinkSync(hooks);
  const installed = run(["install", "--dir", root]);
  assert.equal(installed.status, 0, installed.stderr);
  const original = readFileSync(hooks, "utf8");
  const state = readFileSync(manifest);
  blocked("uninstall", '{"user":{"a":1,"a":2},' + original.slice(1));
  assert.deepEqual(readFileSync(manifest), state);
  assert.ok(existsSync(agent));
});

test("独立 Goal 只接受项目清单和模板能核实的会话 Hook，并保留同组用户命令", posixGoal, () => {
  const root = projectDir("codex-goal-session-hooks-");
  const hooks = join(root, ".codex/hooks.json");
  const state = join(root, ".specrune/.state/plugins/codex.json");
  const skill = join(root, ".codex/skills/specrune-goal");
  const source = fakeSkillsCli(tempDir("codex cli with spaces-"));
  const installed = run(["install", "--dir", root], { env: { SPECRUNE_BIN: source } });
  assert.equal(installed.status, 0, installed.stderr);
  const goal = (action) => run(["goal", action, "--dir", root], { env: { SPECRUNE_BIN: source } });
  assert.equal(goal("uninstall").status, 0);
  const mismatch = run(["goal", "install", "--dir", root]);
  assert.equal(mismatch.status, 1);
  assert.match(mismatch.stderr, /另一份 CLI/);
  assert.ok(!existsSync(skill));
  const doc = readJson(hooks);
  const manifest = readJson(state);
  doc.hooks.SessionStart[0].hooks.push({ type: "command", command: "echo user" });
  write(hooks, JSON.stringify(doc));
  const valid = goal("install");
  assert.equal(valid.status, 0, valid.stderr);
  assert.deepEqual(readJson(hooks).hooks.SessionStart, doc.hooks.SessionStart);
  assert.equal(goal("uninstall").status, 0);
  for (const change of [
    (events, entry) => { entry.command = expectedGlobalHookCommand(DEFAULT_CLI); },
    (events, entry) => { entry.command += " --other"; },
    (events, entry) => { entry.command = "echo changed"; },
    (events, entry) => { entry.timeout++; },
    (events, entry) => { entry.type = "other"; },
    (events) => { events.Stop = events.SessionStart; delete events.SessionStart; },
    (events) => { events.SubagentStart[0].matcher = ".*"; },
    (events, entry) => { events.SessionStart[0].hooks.push(entry); },
    (events, entry, record) => { record.cliPath = DEFAULT_CLI; },
    (events, entry, record) => { record.files[0].path = "other.toml"; },
    (events, entry, record) => { record.files[0].sha256 = "bad"; },
    (events, entry, record) => { record.host = "codex"; record.hookMode = "file"; },
    (events, entry, record) => { record.protocol++; },
  ]) {
    const copy = structuredClone(doc);
    const record = structuredClone(manifest);
    change(copy.hooks, copy.hooks.SessionStart[0].hooks[0], record);
    const raw = JSON.stringify(copy);
    write(hooks, raw);
    write(state, JSON.stringify(record));
    const blocked = goal("install");
    assert.equal(blocked.status, 1, String(change));
    assert.match(blocked.stderr, /codex-hook|清单/);
    assert.equal(readFileSync(hooks, "utf8"), raw);
    assert.ok(!existsSync(skill));
  }
});

for (const action of ["install", "uninstall"]) {
  test(`跨项目沿用全局清单时，${action} 同时检查调用目录和 --dir 的 Goal 锁与回执`, posixGoal, () => {
    const { cwd, invoke, status, skills } = nativeHost();
    const other = projectDir("codex-goal-other-");
    invoke(["install", "-g"]);
    const original = status();
    const calls = skills();
    const args = [action, "--dir", other];
    for (const project of [other, cwd]) {
      const fd = openSync(project, "r");
      try {
        const owner = spawnSync(testCli(), ["goal", "_install-lock"], { stdio: ["ignore", "pipe", "pipe", fd] });
        assert.equal(owner.status, 0, String(owner.stderr));
        assert.match(invoke(args, 1), /Goal 工作树锁/);
      } finally {
        closeSync(fd);
      }
      const receipt = join(project, ".specrune/.runtime/codex-goal/thread.json");
      write(receipt, '{"phase":"running"}');
      assert.match(invoke(args, 1), /仍有活动/);
      write(receipt, '{"phase":"released"}');
    }
    assert.deepEqual(skills(), calls);
    assert.deepEqual(status(), original);
    invoke(args);
    assert.equal(status().installed, action === "install");
  });
}

for (const action of ["install", "uninstall"]) {
  for (const [route, name] of [
    ["目录链接与 ..", "tool"], ["链接目标已删除", "tool"],
    ["变量展开", "$USER_CLI"], ["反引号展开", "`printf other`"],
  ]) {
    test(`${action} 保留同组用户 codex-hook（${route}）`, posixGoal, () => {
      const cwd = projectDir("codex-own-hook-");
      const home = tempDir("codex-own-cli-");
      const cli = join(home, "a", name);
      mkdirSync(dirname(cli));
      symlinkSync(testCli(), cli);
      const options = { cwd, home, env: { SPECRUNE_BIN: cli, USER_CLI: "other" } };
      const installed = run(["install", "--scope", "project"], options);
      assert.equal(installed.status, 0, installed.stderr);
      const path = join(cwd, ".codex/hooks.json");
      const doc = readJson(path);
      let user = join(home, "a/other");
      let command = '"' + cli + '" codex-hook';
      if (name === "tool") {
        user = join(home, "b/tool");
        mkdirSync(join(home, "b/dir"), { recursive: true });
        symlinkSync(join(home, "b/dir"), join(home, "a/mount"));
        command = '"' + join(home, "a/mount") + '/../tool" codex-hook';
      }
      writeFileSync(user, "#!/bin/sh\necho user-program\n", { mode: 0o700 });
      const executed = spawnSync("/bin/sh", ["-c", command], { cwd, env: options.env, encoding: "utf8" });
      assert.equal(executed.stdout, "user-program\n", executed.stderr);
      if (route === "链接目标已删除") unlinkSync(user);
      const entry = { type: "command", command, timeout: 17 };
      doc.hooks.SessionStart[0].hooks.push(entry);
      const raw = JSON.stringify(doc);
      write(path, raw);
      const result = run([action, "--scope", "project"], options);
      assert.equal(existsSync(path), true, "不得删除含用户 Hook 的文件");
      if (action === "install") {
        assert.equal(result.status, 1, result.stdout);
        assert.match(result.stderr, /已有 codex-hook/);
        assert.equal(readFileSync(path, "utf8"), raw);
      } else {
        assert.equal(result.status, 0, result.stderr);
        assert.deepEqual(readJson(path).hooks, { SessionStart: [{ hooks: [entry] }] });
      }
    });
  }
}

test("旧二进制目录中的其他用户命令不归安装器，保留旧版 CLI 命令兼容", () => {
  const root = join(tempDir("codex-hook-legacy-"), ".codex");
  const legacy = join(root, "specrune/bin");
  for (const file of ["specrune", "specrune.exe", "specrune-old"]) {
    assert.equal(isOurHookCommand(expectedHookCommandFor(join(legacy, file)), root), true);
  }
  assert.equal(isOurHookCommand(expectedHookCommandFor(join(legacy, "user-tool")), root), false);
  const cli = process.platform === "win32" ? "C:\\Tools\\specrune.cmd" : "/opt/tools/specrune";
  assert.equal(isOurHookCommand(cli + " codex-hook", "", [cli]), true);
  if (process.platform === "win32") {
    assert.equal(isOurHookCommand('"c:/tools/specrune.cmd" codex-hook', "", [cli]), true);
  } else {
    for (const path of ["/cli/$BIN", "/cli/`echo tool`", "/cli/*", "/cli/one two"]) {
      assert.equal(isOurHookCommand(path + " codex-hook", "", [path]), false);
    }
  }
});

for (const mode of ["project", "file", "plugin"]) {
  test(`${mode} 使用可执行但不可读的 CLI，Hook、技能、清单与展示路径一致`, posixGoal, () => {
    const { root, cwd, env, invoke } = nativeHost();
    const project = mode === "project";
    const plugin = mode === "plugin";
    const cli = join(dirname(root), "execute only");
    copyFileSync(testCli(), cli);
    chmodSync(cli, 0o111);
    env.SPECRUNE_BIN = cli;
    // root 可绕过文件读权限。让安装器读此文件时稳定返回 EACCES，保留真实执行与加锁。
    const guard = join(dirname(root), "deny-read.cjs");
    write(guard, `const fs = require("node:fs");
const read = fs.readFileSync;
fs.readFileSync = (file, ...args) => {
  if (file === process.env.SPECRUNE_BIN) {
    fs.appendFileSync(file + ".reads", "read\\n");
    throw Object.assign(Error("EACCES"), { code: "EACCES" });
  }
  return read(file, ...args);
};
require("node:module").syncBuiltinESMExports();
`);
    env.NODE_OPTIONS = "--require " + JSON.stringify(guard);
    if (project) write(join(cwd, ".specrune/workflow.md"), "# workflow");
    const scope = project ? ["--scope", "project"] : ["-g"];
    const install = ["install", ...scope, ...(project ? [] : ["--hooks", mode])];
    const host = project ? join(cwd, ".codex") : plugin ? join(root, "specrune-marketplace/plugins/specrune") : root;
    const hooks = join(host, plugin ? "hooks/hooks.json" : "hooks.json");
    const manifest = project ? join(cwd, ".specrune/.state/plugins/codex.json") : join(root, "specrune-install.json");
    const preview = invoke([...install, "--dry-run"]);
    assert.equal(existsSync(manifest), false);
    const summary = invoke(install);
    assert.equal(readJson(manifest).cliPath, cli);
    const command = expectedHookCommandFor(cli);
    for (const text of [preview, summary]) {
      assert.ok(text.includes("hook 命令: " + command), text);
      assert.ok(text.includes("CLI: global（" + cli + "）"), text);
      assert.doesNotMatch(text, /PATH 回退/);
    }
    const events = readJson(hooks).hooks;
    for (const event of ["SessionStart", "UserPromptSubmit", "SubagentStart"])
      assert.equal(events[event][0].hooks[0].command, command);
    if (mode !== "file") {
      assert.equal(events.PreToolUse[0].hooks[0].command, JSON.stringify(cli) + " goal hook");
      const skill = join(host, "skills/specrune-goal");
      assert.ok(readFileSync(join(skill, "SKILL.md"), "utf8").includes(JSON.stringify(cli) + " goal status"));
      if (project) {
        assert.equal(readJson(join(skill, ".install.json")).cliPath, cli);
        invoke(["goal", "install"]);
      }
    }
    const status = JSON.parse(invoke(["status", ...scope, "--json"]));
    assert.equal(status.cliPath, cli);
    assert.equal(status.hooks.command, command);
    invoke(install);
    assert.deepEqual(readJson(hooks).hooks, events);
    invoke(["uninstall", ...scope]);
    assert.equal(existsSync(manifest), false);
    assert.equal(existsSync(cli + ".reads"), false);
  });
}

test("取得工作树锁后 CLI 已失去执行权限，写入项目宿主前停止", posixGoal, () => {
  const cwd = projectDir("codex-cli-mode-");
  const cli = join(tempDir("codex-cli-mode-bin-"), "specrune");
  write(cli, `#!/bin/sh
if [ "$1" = goal ] && [ "$2" = _install-lock ]; then /bin/chmod 600 "$0" || exit 1; fi
exec "$REAL_CLI" "$@"
`);
  chmodSync(cli, 0o700);
  const result = run(["install", "--scope", "project"], { cwd, env: { SPECRUNE_BIN: cli, REAL_CLI: testCli() } });
  assert.equal(result.status, 1, result.stdout);
  assert.equal(existsSync(join(cwd, ".codex")), false, "不得留下无法执行的 Hook");
  assert.equal(existsSync(join(cwd, ".specrune/.state/plugins/codex.json")), false);
  assert.match(result.stderr, /执行.*CLI/);
});

for (const [issue, damage] of [
  ["项目禁用", null],
  ["JSON 截断", () => '{"hooks":'],
  ["hooks 非对象", () => '{"hooks":[]}'],
  ["PreToolUse 非数组", (hooks) => JSON.stringify({ hooks: { ...hooks, PreToolUse: {} } })],
  ["PreToolUse 分组缺失 hooks", (hooks) =>
    JSON.stringify({ hooks: { ...hooks, PreToolUse: [...hooks.PreToolUse, { matcher: "other" }] } })],
  ...["SessionStart", "UserPromptSubmit", "SubagentStart"].map((event) =>
    [event + " 非数组", (hooks) => JSON.stringify({ hooks: { ...hooks, [event]: {} } })]),
]) {
  test(`已有 Goal 时拒绝部分重装（${issue}），修复后同步切换 CLI`, posixGoal, () => {
    const cwd = projectDir("codex-reinstall-");
    const home = tempDir("codex-reinstall-home-");
    const args = ["install", "--scope", "project", "--force"];
    const installed = run(args, { cwd, home });
    assert.equal(installed.status, 0, installed.stderr);
    const root = join(cwd, ".codex");
    const manifest = join(cwd, ".specrune/.state/plugins/codex.json");
    const skill = join(root, "skills/specrune-goal");
    const goal = join(skill, ".install.json");
    const file = join(root, "hooks.json");
    const agent = join(root, "agents/specrune-check.toml");
    const disabled = join(cwd, ".specrune-disabled");
    const config = join(root, "config.toml");
    const doc = readJson(file);
    const user = { type: "command", command: "echo user", timeout: 17 };
    doc.hooks.PreToolUse[0].hooks.push(user);
    write(file, damage ? damage(doc.hooks) : JSON.stringify(doc));
    if (!damage) write(disabled, "keep");
    write(config, "# keep\n");
    write(agent, "# --force 不能提前覆盖此文件\n");
    const files = [manifest, goal, file, agent, config, join(skill, "SKILL.md"), join(skill, "agents/openai.yaml")];
    if (!damage) files.push(disabled);
    const snapshot = () => files.map((path) => readFileSync(path, "utf8"));
    const before = snapshot();
    const cli = fakeSkillsCli(home);
    const log = join(home, "calls.log");
    const options = { cwd, home, env: { SPECRUNE_BIN: cli, SPECRUNE_FAKE_CLI_LOG: log } };
    for (const flags of [[], ["--dry-run"]]) {
      const refused = run([...args, ...flags], options);
      assert.equal(refused.status, 1, refused.stdout);
      assert.match(refused.stderr, damage ? /hooks\.json/ : /禁用/);
      assert.deepEqual(snapshot(), before);
      assert.equal(cliCalls(log).some(([cmd]) => cmd === "skills"), false);
    }
    if (!damage) unlinkSync(disabled);
    write(file, JSON.stringify(doc));
    const restored = run(args, options);
    assert.equal(restored.status, 0, restored.stderr);
    assert.equal(readJson(manifest).cliPath, cli);
    assert.equal(readJson(goal).cliPath, cli);
    const events = readJson(file).hooks;
    for (const event of ["SessionStart", "UserPromptSubmit", "SubagentStart"])
      assert.equal(events[event][0].hooks[0].command, expectedHookCommandFor(cli));
    assert.equal(events.PreToolUse[0].hooks[0].command, JSON.stringify(cli) + " goal hook");
    assert.deepEqual(events.PreToolUse[0].hooks[1], user);
    assert.ok(readFileSync(join(skill, "SKILL.md"), "utf8").includes(JSON.stringify(cli) + " goal status"));
    assert.equal(readFileSync(config, "utf8"), "# keep\n");
  });
}

for (const version of [1, 2]) {
  test(`升级 v${version} Goal 前检查会话 Hook，无法合并时保留旧程序和清单`, posixGoal, () => {
    const { root, dir, hooks, manifest, scripts } = legacyGoal(version);
    const doc = readJson(hooks);
    doc.hooks.SubagentStart = {};
    write(hooks, JSON.stringify(doc));
    const files = [manifest, hooks, join(dir, "SKILL.md"), ...scripts.map((name) => join(dir, "scripts", name))];
    const snapshot = () => files.map((path) => readFileSync(path, "utf8"));
    const before = snapshot();
    const result = run(["install", "--scope", "project", "--force"], { cwd: root });
    assert.equal(result.status, 1, result.stdout);
    assert.match(result.stderr, /SubagentStart/);
    assert.deepEqual(snapshot(), before);
    assert.equal(existsSync(join(root, ".codex/agents")), false);
    assert.equal(existsSync(join(root, ".specrune/.state/plugins/codex.json")), false);
  });
}

test("不支持 Goal 的平台仅在没有安装记录时跳过组件", () => {
  const warnings = [];
  const { root, manifest, hooks } = legacyGoal(2);
  const prepare = (projectRoot) => prepareHostGoal({
    targets: { projectRoot }, goalLocks: null, dryRun: true, platform: "win32", arch: "x64",
    warn: (message) => warnings.push(message),
  }, "install");
  const before = [readFileSync(manifest), readFileSync(hooks)];
  assert.throws(() => prepare(root), /不支持.*Goal/);
  assert.deepEqual([readFileSync(manifest), readFileSync(hooks)], before);
  assert.equal(prepare(projectDir("codex-no-goal-")), null);
  assert.equal(warnings.length, 1);
  assert.match(warnings[0], /不支持.*Goal/);
});

test("禁用项目中没有 Goal 安装记录时保留会话 Hook 安装", posixGoal, () => {
  const cwd = projectDir("codex-no-goal-disabled-");
  const marker = join(cwd, ".specrune-disabled");
  write(marker, "keep");
  const result = run(["install", "--scope", "project"], { cwd });
  assert.equal(result.status, 0, result.stderr);
  assert.equal(readFileSync(marker, "utf8"), "keep");
  assert.equal(existsSync(join(cwd, ".codex/skills/specrune-goal")), false);
  assert.deepEqual(readJson(join(cwd, ".codex/hooks.json")), JSON.parse(defaultHooks(expectedHookCommandFor(DEFAULT_CLI))));
});

function bundledProject(name = "specrune") {
  const cwd = projectDir("codex bundled-");
  const home = tempDir("codex-shared-");
  const root = join(cwd, ".codex");
  const manifest = join(cwd, ".specrune/.state/plugins/codex.json");
  const hooks = join(root, "hooks.json");
  const rel = "specrune/bin/" + name;
  const binary = join(root, rel);
  mkdirSync(dirname(binary), { recursive: true });
  copyFileSync(DEFAULT_CLI, binary);
  const agent = "agents/specrune-check.toml";
  write(join(root, agent), "# old agent");
  const files = [agent, rel].map((path) => ({
    path, sha256: createHash("sha256").update(readFileSync(join(root, path))).digest("hex"),
  }));
  // 旧版以宿主根为基准记账，没有 cliPath。三个会话命令直接引用副本。
  write(manifest, JSON.stringify({ protocol: 1, version: "0.8.0", files }));
  const doc = JSON.parse(defaultHooks(expectedHookCommandFor(binary)));
  doc.hooks.SessionStart[0].hooks.push({ type: "command", command: "echo user" });
  write(hooks, JSON.stringify(doc));
  return { cwd, home, root, binary, manifest, hooks };
}

for (const route of ["直接路径", "文件链接", "目录链接", "旧 Windows 文件名", "PATH"]) {
  for (const force of [false, true]) {
    test(`拒绝清理选定 CLI 依赖的旧项目副本（${route}，${force ? "手改后 --force" : "原摘要"}）`, posixGoal, () => {
      const { cwd, home, root, binary, manifest, hooks } = bundledProject(
        route === "旧 Windows 文件名" ? "specrune.exe" : "specrune",
      );
      if (force) write(binary, readFileSync(binary, "utf8") + "# updated\n");
      const env = { SPECRUNE_BIN: binary, SPECRUNE_FAKE_CLI_LOG: join(home, "calls.log") };
      if (route === "文件链接") {
        env.SPECRUNE_BIN = join(home, "shared cli");
        symlinkSync(binary, env.SPECRUNE_BIN);
      } else if (route === "目录链接") {
        symlinkSync(dirname(binary), join(home, "bin"));
        env.SPECRUNE_BIN = join(home, "bin/specrune");
      } else if (route === "PATH") {
        env.SPECRUNE_BIN = "";
        env.PATH = dirname(binary);
      }
      const snapshot = () => [binary, hooks, manifest, join(root, "agents/specrune-check.toml")].map(
        (path) => readFileSync(path),
      );
      const before = snapshot();
      const args = ["install", "--scope", "project", ...(force ? ["--force"] : [])];
      const preview = run([...args, "--dry-run"], { cwd, home, env });
      const install = run(args, { cwd, home, env });
      assert.equal(existsSync(binary), true, "不得删除本次选定的 CLI");
      assert.deepEqual(snapshot(), before);
      assert.equal(existsSync(join(root, "skills")), false);
      assert.deepEqual(readdirSync(join(root, "agents")), ["specrune-check.toml"]);
      assert.equal(cliCalls(env.SPECRUNE_FAKE_CLI_LOG).some(([cmd]) => cmd === "skills"), false);
      for (const result of [preview, install]) {
        assert.equal(result.status, 1, result.stdout);
        assert.match(result.stderr, /独立.*CLI/);
        assert.ok(result.stderr.includes(binary), result.stderr);
      }
    });
  }
}

for (const mode of ["外部同名 CLI", "独立硬链接", "清单未登记", "手改未强制"]) {
  test(`允许升级时使用不会被清理的 CLI（${mode}）`, posixGoal, () => {
    const { cwd, home, root, binary, manifest, hooks } = bundledProject();
    const args = ["install", "--scope", "project"];
    let cli = binary;
    if (mode === "外部同名 CLI") {
      const refused = run(args, { cwd, home, env: { SPECRUNE_BIN: binary } });
      assert.equal(refused.status, 1, refused.stdout);
      assert.match(refused.stderr, /独立.*CLI/);
      cli = DEFAULT_CLI;
    }
    if (mode === "独立硬链接") {
      cli = join(home, "specrune");
      linkSync(binary, cli);
    }
    if (mode === "清单未登记") {
      const state = readJson(manifest);
      state.files.pop();
      write(manifest, JSON.stringify(state));
    }
    if (mode === "手改未强制") write(binary, readFileSync(binary, "utf8") + "# updated\n");
    const options = { cwd, home, env: { SPECRUNE_BIN: cli } };
    const preview = run([...args, "--dry-run"], options);
    assert.equal(preview.status, 0, preview.stderr);
    assert.ok(existsSync(binary));
    const installed = run(args, options);
    assert.equal(installed.status, 0, installed.stderr);
    assert.equal(existsSync(binary), cli === binary);
    assert.ok(existsSync(cli));
    assert.equal(readJson(manifest).cliPath, cli);
    const skill = join(root, "skills/specrune-goal");
    assert.equal(readJson(join(skill, ".install.json")).cliPath, cli);
    assert.ok(readFileSync(join(skill, "SKILL.md"), "utf8").includes(JSON.stringify(cli) + " goal status"));
    const events = readJson(hooks).hooks;
    assert.equal(events.SessionStart[0].hooks[1].command, "echo user");
    for (const event of ["SessionStart", "UserPromptSubmit", "SubagentStart"])
      assert.equal(events[event][0].hooks[0].command, expectedHookCommandFor(cli));
    assert.equal(events.PreToolUse[0].hooks[0].command, JSON.stringify(cli) + " goal hook");
  });
}

test("使用另一项目的旧 CLI 时只检查本次安装目标的清理计划", posixGoal, () => {
  const { cwd, home, binary, manifest } = bundledProject();
  const other = projectDir("codex-independent-");
  const before = readFileSync(manifest);
  const result = run(["install", "--scope", "project", "--dir", other], {
    cwd, home, env: { SPECRUNE_BIN: binary },
  });
  assert.equal(result.status, 0, result.stderr);
  assert.equal(readJson(join(other, ".specrune/.state/plugins/codex.json")).cliPath, binary);
  assert.deepEqual(readFileSync(manifest), before);
  assert.ok(existsSync(binary));
});

function assertCliPreserved(options, binary, force) {
  const before = readFileSync(binary);
  const args = ["uninstall", "--scope", "project", ...(force ? ["--force"] : [])];
  const preview = run([...args, "--dry-run"], options);
  assert.deepEqual(readFileSync(binary), before);
  const actual = run(args, options);
  assert.equal(existsSync(binary), true, "无清单依据不能删除同名程序");
  assert.deepEqual(readFileSync(binary), before);
  for (const result of [preview, actual]) {
    assert.equal(result.status, 0, result.stderr);
    assert.ok(!result.stdout.includes(binary), result.stdout);
    assert.ok(!result.stdout.includes("  - " + bundledRel() + "\n"), result.stdout);
  }
  return actual;
}

for (const force of [false, true]) {
  for (const mode of ["无清单", "清单损坏", "清单未登记", "正常卸载后放回同名程序"]) {
    test(`卸载保留无归属依据的旧程序（${mode}，${force ? "--force" : "普通"}）`, () => {
      const { cwd, home, binary, manifest } = bundledProject(bundledName());
      const options = { cwd, home };
      if (mode === "无清单") unlinkSync(manifest);
      if (mode === "清单损坏") write(manifest, '{"files":[');
      if (mode === "清单未登记") {
        const install = run(["install", "--scope", "project"], options);
        assert.equal(install.status, 0, install.stderr);
        assert.ok(!readJson(manifest).files.some((entry) => entry.path === bundledRel()));
      }
      if (mode === "正常卸载后放回同名程序") {
        const removed = run(["uninstall", "--scope", "project"], options);
        assert.equal(removed.status, 0, removed.stderr);
        assert.equal(existsSync(binary), false);
        assert.equal(existsSync(manifest), false);
      }
      write(binary, "user program");
      assertCliPreserved(options, binary, force);
      assertCliPreserved(options, binary, force);
    });
  }
}

for (const mode of ["直接卸载", "使用外部 CLI 升级", "使用原位置的 CLI 升级"]) {
  test(`卸载保留手改旧程序，重复卸载也不删除（${mode}）`, posixGoal, () => {
    const { cwd, home, binary, manifest } = bundledProject();
    write(binary, readFileSync(binary, "utf8") + "# updated\n");
    const options = { cwd, home, env: { SPECRUNE_BIN: mode === "使用原位置的 CLI 升级" ? binary : DEFAULT_CLI } };
    if (mode !== "直接卸载") {
      const installed = run(["install", "--scope", "project"], options);
      assert.equal(installed.status, 0, installed.stderr);
      assert.match(installed.stderr, /旧版本文件已被修改/);
      assert.ok(!readJson(manifest).files.some((entry) => entry.path === bundledRel()));
    }
    const first = assertCliPreserved(options, binary, false);
    if (mode === "直接卸载") assert.match(first.stderr, /内容已被修改，未删除/);
    assert.equal(existsSync(manifest), false);
    assertCliPreserved(options, binary, false);
    assertCliPreserved(options, binary, true);
  });
}

test("强制卸载仍删除清单明确登记的手改旧程序，保留同目录用户文件", () => {
  const { cwd, home, binary, manifest } = bundledProject(bundledName());
  const custom = join(dirname(binary), "custom");
  write(custom, "keep");
  write(binary, "updated");
  const args = ["uninstall", "--scope", "project", "--force"];
  for (const flags of [["--dry-run"], []]) {
    const result = run([...args, ...flags], { cwd, home });
    assert.equal(result.status, 0, result.stderr);
    assert.ok(result.stdout.includes("  - " + bundledRel() + "\n"), result.stdout);
    assert.equal(existsSync(binary), flags.length > 0);
    assert.equal(existsSync(manifest), flags.length > 0);
    assert.equal(readFileSync(custom, "utf8"), "keep");
  }
});

for (const action of ["install", "uninstall"]) {
  for (const [name, issue, change] of [
    ["specrune", "缺摘要", (file) => { delete file.sha256; }],
    ["specrune.exe", "缺摘要", (file) => { delete file.sha256; }],
    ["specrune", "短摘要", (file) => { file.sha256 = "bad"; }],
    ["specrune.exe", "截短摘要", (file) => { file.sha256 = file.sha256.slice(1); }],
    ["specrune", "空摘要", (file) => { file.sha256 = null; }],
    ["specrune.exe", "摘要数组", (file) => { file.sha256 = [file.sha256]; }],
    ["specrune", "非十六进制", (file) => { file.sha256 = "x".repeat(64); }],
    ["specrune.exe", "非规范路径", (file) => { file.path = "./" + file.path; delete file.sha256; }],
    ["specrune", "路径含上级目录", (file) => { file.path = "agents/../" + file.path; }],
    ["specrune.exe", "重复登记", (file, files) => files.push({ path: file.path })],
    ["specrune", "摘要冲突", (file, files) => files.push({ ...file, sha256: "0".repeat(64) })],
    ["specrune", "重复摘要字段", (file) => { file.sha256 = "0".repeat(64); }],
  ]) {
    test(`${action} --force 拒绝损坏的旧 CLI 登记（${name}，${issue}）`, () => {
      const { cwd, home, root, manifest, binary, hooks } = bundledProject(name);
      const state = readJson(manifest);
      change(state.files.at(-1), state.files);
      const raw = JSON.stringify(state);
      write(manifest, issue === "重复摘要字段" ? raw.replace(/"sha256":"0{64}"/, '"sha\\u003256":null,$&') : raw);
      write(binary, "user CLI");
      const log = join(home, "calls.log");
      const options = { cwd, home, env: { SPECRUNE_FAKE_CLI_LOG: log } };
      const snapshot = () => [manifest, binary, hooks, join(root, "agents/specrune-check.toml")].map(
        (path) => readFileSync(path),
      );
      const before = snapshot();
      const args = [action, "--scope", "project", "--force"];
      const preview = run([...args, "--dry-run"], options);
      const actual = run(args, options);
      assert.equal(existsSync(binary), true, "损坏的登记不能授权删除旧 CLI");
      assert.deepEqual(snapshot(), before);
      assert.equal(existsSync(join(root, "skills")), false);
      assert.equal(cliCalls(log).some(([cmd]) => cmd === "skills"), false);
      for (const result of [preview, actual]) {
        assert.equal(result.status, 1, result.stdout);
        assert.match(result.stderr, /核对/);
        assert.ok(result.stderr.includes(manifest), result.stderr);
        assert.ok(!result.stdout.includes("specrune/bin/" + name));
      }
    });
  }
}

for (const name of ["specrune", "specrune.exe"]) {
  test(`强制升级仍清理合法登记但内容已变的旧 CLI（${name}）`, () => {
    const { cwd, home, binary, manifest } = bundledProject(name);
    write(binary, "updated");
    const args = ["install", "--scope", "project", "--force"];
    const preview = run([...args, "--dry-run"], { cwd, home });
    assert.equal(preview.status, 0, preview.stderr);
    assert.ok(preview.stdout.includes(binary), preview.stdout);
    assert.equal(readFileSync(binary, "utf8"), "updated");
    const actual = run(args, { cwd, home });
    assert.equal(actual.status, 0, actual.stderr);
    assert.equal(existsSync(binary), false);
    assert.equal(readJson(manifest).cliPath, DEFAULT_CLI);
  });
}
