import test, { after } from "node:test";
import assert from "node:assert/strict";

import { spawnSync } from "node:child_process";
import {
  chmodSync,
  cpSync,
  existsSync,
  mkdirSync,
  mkdtempSync,
  readFileSync,
  readdirSync,
  realpathSync,
  rmSync,
  symlinkSync,
  unlinkSync,
  writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { delimiter, dirname, join, relative, resolve } from "node:path";
import { fileURLToPath } from "node:url";

import { contentHash, templateFiles, PLUGIN_REL } from "../src/install.mjs";

const PKG_ROOT = resolve(dirname(fileURLToPath(import.meta.url)), "..");
// 假 CLI 要回答 --version：安装器用它判断共享 CLI 是否落后，答不上来会按
// 占位符处理（不比较），新语义就测不出来了。
const PKG_VERSION = JSON.parse(readFileSync(join(PKG_ROOT, "package.json"), "utf8")).version;
const BIN = join(PKG_ROOT, "bin", "specrune-opencode.mjs");
const GOAL = "skills/specrune-goal/SKILL.md";

const createdTempDirs = [];
after(() => {
  for (const dir of createdTempDirs) rmSync(dir, { recursive: true, force: true, maxRetries: 3 });
});

function tempDir(prefix) {
  // Git 和子进程的 cwd 会解析 macOS 上 /var 等临时目录链接。
  const dir = mkdtempSync(join(realpathSync(tmpdir()), prefix));
  createdTempDirs.push(dir);
  return dir;
}

// 默认家目录/工作目录每个测试文件固定一份：同一文件内的重复安装必须看到同一
// 落点（幂等断言比较状态文件），同时不碰真实 HOME 与其他用例。
const DEFAULT_HOME = tempDir("specrune-oc-home-");
const DEFAULT_CWD = tempDir("specrune-oc-cwd-");

// projectDir 建一个已初始化的项目：workflow.md 存在时安装器不会触发自动 init。
function projectDir(prefix) {
  const dir = tempDir(prefix);
  mkdirSync(join(dir, ".specrune"), { recursive: true });
  writeFileSync(join(dir, ".specrune", "workflow.md"), "# workflow\n", "utf8");
  return dir;
}

// 安装器解析不到随包二进制时会**回退到 PATH 上的 `specrune`** 去跑 skills。
// 用例必须与「本机恰好装过 specrune」无关：不注入的话，干净的 CI 上这些
// 用例全红，而开发机上全绿——同一个文件两种结果，门禁结论不可信。
// 默认把假 CLI 所在目录放进 PATH；需要自己那份 PATH 的用例显式传 `PATH`。
const DEFAULT_CLI_DIR = dirname(fakeSkillsCli(tempDir("specrune-oc-path-")));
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

// 每次跑安装器都给一个空的假家目录：避免测试机器上真实的全局 OpenCode
// 安装触发互斥拒绝，也避免技能 CLI 写到真实 ~/.agents。
function run(args, opts = {}) {
  const home = opts.home ?? DEFAULT_HOME;
  const env = { ...process.env, HOME: home, USERPROFILE: home, PATHEXT: FIXTURE_PATHEXT, ...opts.env };
  if (!(opts.env && pathKey(opts.env))) withDefaultPath(env);
  return spawnSync(process.execPath, [BIN, ...args], {
    encoding: "utf8",
    cwd: opts.cwd ?? DEFAULT_CWD,
    env,
  });
}

function installGlobal(args, opts = {}) {
  return run(["install", "--scope", "global", ...args], opts);
}

function readJson(path) {
  return JSON.parse(readFileSync(path, "utf8"));
}

// 安装器只对 global 安装注入本机二进制路径，所以「模板」必须显式给出 scope，
// 不能直接读 src/plugin.ts。
function pluginTemplate(scope = "global", cli = "") {
  return templateFiles(cli, { targets: { scope } }).find(
    (f) => f.rel === PLUGIN_REL,
  ).content;
}

// copyPackage 把插件包复制到 test 目录，排除 test/ 与 node_modules/：
// 安装器在仓库源码里跑会受本机 `npm i` 结果影响，测试必须自己造依赖布局。
function copyPackage(dir) {
  cpSync(PKG_ROOT, dir, {
    recursive: true,
    filter: (src) => !/^(?:node_modules|test)(?:[\\/]|$)/.test(relative(PKG_ROOT, src)),
  });
}
// 共享安装核心的仓库内唯一出处。插件包发布时 stage 把它复制成包内
// lib/installer-core.mjs；仓库源码里没有这份副本，隔离副本必须自己补上，
// 否则安装器会正确地报「插件包不完整」。
const REPO_NPM_CLI = resolve(PKG_ROOT, "..", "..", "npm", "cli");

function provideInstallerCore(pkgDir) {
  const dir = join(pkgDir, "lib");
  mkdirSync(dir, { recursive: true });
  // 共享核心自己 import ./platforms.cjs（平台包名与 CLI 文件名的出处），
  // 只补 installer-core.mjs 会让隔离副本在加载期直接抛 ERR_MODULE_NOT_FOUND。
  for (const rel of ["installer-core.mjs", "platforms.cjs"]) {
    cpSync(join(REPO_NPM_CLI, "lib", rel), join(dir, rel));
  }
}

function installFrom(pkgDir, args, opts = {}) {
  provideInstallerCore(pkgDir);
  const home = opts.home ?? tempDir("specrune-oc-home-");
  const env = { ...process.env, HOME: home, USERPROFILE: home, PATHEXT: FIXTURE_PATHEXT, ...opts.env };
  if (!(opts.env && pathKey(opts.env))) withDefaultPath(env);
  return spawnSync(process.execPath, [join(pkgDir, "bin", "specrune-opencode.mjs"), "install", ...args], {
    encoding: "utf8",
    cwd: opts.cwd ?? pkgDir,
    env,
  });
}

// fakeSkillsCli 是一个可执行的假 specrune：记录 skills 子命令参数并输出
// 稳定 JSON。SPECRUNE_BIN 指向它时，安装器既把它注入插件，也用它跑 skills。
function fakeSkillsCli(root, { exit = 0 } = {}) {
  const dir = join(root, "fake-cli");
  mkdirSync(dir, { recursive: true });
  const script = join(dir, "fake-skills-cli.mjs");
  writeFileSync(
    script,
    `import { appendFileSync, mkdirSync, symlinkSync, writeFileSync } from "node:fs";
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
    const link = process.env.SPECRUNE_FAKE_INIT_LINK;
    if (link) {
      mkdirSync(join(dir, ".opencode"), { recursive: true });
      symlinkSync(link, join(dir, ".opencode", "skills"), "junction");
    }
  }
  process.exit(code);
}
const scope = pick("--scope") || "global";
process.stdout.write(JSON.stringify({
  adapter: pick("--adapter"),
  scope,
  sharedRoot: "/fake/" + scope + "/agents/skills",
  extraRoots: [],
  created: [], updated: [], skipped: [], removed: [], warnings: [],
  managed: true, files: 1, missing: [], drifted: [],
}));
process.exit(Number(process.env.SPECRUNE_FAKE_CLI_EXIT || 0));
`,
    "utf8",
  );
  const shim =
    process.platform === "win32"
      ? join(dir, "specrune.cmd")
      : join(dir, "specrune");
  if (process.platform === "win32") {
    writeFileSync(
      shim,
      `@echo off\r\n"${process.execPath}" "${script}" %*\r\nexit /b %errorlevel%\r\n`,
      "utf8",
    );
  } else {
    writeFileSync(shim, `#!/bin/sh\nexec "${process.execPath}" "${script}" "$@"\n`, "utf8");
    chmodSync(shim, 0o755);
  }
  return shim;
}

function cliCalls(logPath) {
  if (!existsSync(logPath)) return [];
  return readFileSync(logPath, "utf8")
    .split("\n")
    .filter((line) => line.trim() !== "")
    .map((line) => JSON.parse(line));
}

// 安装器自己的「已知文件」清单直接来自包内资产，测试再枚举一次目录，
// 避免把清单抄成两份后测试只验证自己抄的那份。
function expectedRels() {
  const agents = readdirSync(join(PKG_ROOT, "agents"))
    .filter((n) => n.endsWith(".md"))
    .map((n) => `agents/${n}`);
  return [PLUGIN_REL, ...agents, GOAL].sort();
}

function assertInstalled(root) {
  const rels = expectedRels();
  assert.deepEqual(
    templateFiles().map((f) => f.rel).sort(),
    rels,
    "templateFiles() 与包内资产目录不一致",
  );
  for (const rel of rels) {
    assert.ok(existsSync(join(root, ...rel.split("/"))), `缺文件 ${rel}`);
  }
  assert.equal(existsSync(join(root, "commands")), false, "安装不应产生 commands/");
  const state = readJson(join(root, "specrune-install.json"));
  assert.equal(state.protocol, 1);
  assert.equal(typeof state.version, "string");
  assert.deepEqual(
    state.files.map((f) => f.path).sort(),
    rels,
    "状态文件没有登记全部安装文件",
  );
  for (const file of state.files) {
    assert.match(file.sha256, /^[0-9a-f]{64}$/);
  }
  return state;
}

function hostTarget(scope, dir) {
  if (scope === "global") {
    return { root: dir, statePath: join(dir, "specrune-install.json") };
  }
  return {
    root: join(dir, ".opencode"),
    statePath: join(dir, ".specrune", ".state", "plugins", "opencode.json"),
  };
}

function installFor(scope, dir, extra = []) {
  return scope === "global"
    ? installGlobal(["--dir", dir, ...extra])
    : run(["install", "--scope", "project", "--dir", dir, ...extra], { cwd: dir });
}

function seedLegacyCommands(scope, dir, files) {
  const { root, statePath } = hostTarget(scope, dir);
  const state = readJson(statePath);
  for (const [rel, content] of Object.entries(files)) {
    const abs = join(root, ...rel.split("/"));
    mkdirSync(dirname(abs), { recursive: true });
    writeFileSync(abs, content, "utf8");
    state.files.push({ path: rel, sha256: contentHash(content) });
  }
  writeFileSync(statePath, JSON.stringify(state, null, 2) + "\n", "utf8");
  return state;
}

test("contentHash 对 CRLF 与 LF 给出同一哈希", () => {
  assert.equal(contentHash("a\nb\n"), contentHash("a\r\nb\r\n"));
});

test("全新 global 安装：落插件、代理、专用技能与状态文件", () => {
  const cfg = tempDir("specrune-oc-global-");
  const result = installGlobal(["--dir", cfg]);
  assert.equal(result.status, 0, result.stderr);
  assertInstalled(cfg);
  assert.deepEqual(readFileSync(join(cfg, GOAL)), readFileSync(join(PKG_ROOT, GOAL)));
  const plugin = readFileSync(join(cfg, "plugins", "specrune.ts"), "utf8");
  assert.equal(plugin, pluginTemplate("global", DEFAULT_CLI));
  // 结果先回答「装好了没有」，排障字段留给 status。
  assert.match(result.stdout, /全局安装/);
  assert.match(result.stdout, /下一步: 重启 OpenCode/);
  assert.doesNotMatch(result.stdout, /状态文件|二进制:/);
});

for (const scope of ["global", "project"]) {
  test(`新装不含工作流命令：${scope}`, () => {
    const dir = scope === "global" ? tempDir("specrune-oc-new-") : projectDir("specrune-oc-new-");
    const res = installFor(scope, dir);
    assert.equal(res.status, 0, res.stderr);
    const { root } = hostTarget(scope, dir);
    assert.equal(existsSync(join(root, "commands")), false, "新装不应产生 commands/");
    assert.doesNotMatch(JSON.stringify(readJson(hostTarget(scope, dir).statePath)), /commands\//);
  });

  test(`升级删除旧状态登记且未改动的命令并清理空目录：${scope}`, () => {
    const dir = scope === "global" ? tempDir("specrune-oc-stale-") : projectDir("specrune-oc-stale-");
    assert.equal(installFor(scope, dir).status, 0);
    const { root, statePath } = hostTarget(scope, dir);
    seedLegacyCommands(scope, dir, {
      "commands/specrune/start.md": "old start\n",
      "commands/specrune/next.md": "old next\n",
    });
    const before = readFileSync(statePath, "utf8");

    const dry = installFor(scope, dir, ["--dry-run"]);
    assert.equal(dry.status, 0, dry.stderr);
    assert.match(dry.stdout, /\[dry-run\] 删除/);
    assert.ok(existsSync(join(root, "commands", "specrune", "start.md")), "dry-run 不应删除文件");
    assert.equal(readFileSync(statePath, "utf8"), before, "dry-run 不应改写状态");

    const upgraded = installFor(scope, dir);
    assert.equal(upgraded.status, 0, upgraded.stderr);
    assert.match(upgraded.stdout, /清理 2/);
    assert.equal(existsSync(join(root, "commands")), false, "旧命令与空目录应被清理");
    assert.deepEqual(
      readJson(statePath).files.map((f) => f.path).sort(),
      expectedRels(),
      "退休文件应退出新状态",
    );

    const after = readFileSync(statePath, "utf8");
    const again = installFor(scope, dir);
    assert.equal(again.status, 0, again.stderr);
    assert.match(again.stdout, new RegExp(`未变 ${expectedRels().length}`));
    assert.equal(readFileSync(statePath, "utf8"), after, "二次安装不应改写状态");
    assert.equal(existsSync(join(root, "commands")), false, "二次安装不应重建 commands");
  });

  test(`改过的旧命令默认保留并告警：${scope}`, () => {
    const dir = scope === "global" ? tempDir("specrune-oc-keep-old-") : projectDir("specrune-oc-keep-old-");
    assert.equal(installFor(scope, dir).status, 0);
    const { root, statePath } = hostTarget(scope, dir);
    seedLegacyCommands(scope, dir, {
      "commands/specrune/start.md": "old start\n",
      "commands/specrune/next.md": "old next\n",
    });
    const modified = join(root, "commands", "specrune", "next.md");
    writeFileSync(modified, "user edited\n", "utf8");

    const kept = installFor(scope, dir);
    assert.equal(kept.status, 0, kept.stderr);
    assert.equal(readFileSync(modified, "utf8"), "user edited\n", "改过的旧命令必须保留");
    assert.match(kept.stderr, /旧版本文件已被修改，保留原文件（--force 才删除）/);
    assert.equal(existsSync(join(root, "commands", "specrune", "start.md")), false, "未改动的应删除");
    assert.equal(
      readJson(statePath).files.some((f) => f.path.startsWith("commands/")),
      false,
      "改过的旧命令应退出受管清单",
    );

    const again = installFor(scope, dir);
    assert.equal(again.status, 0, again.stderr);
    assert.doesNotMatch(again.stderr, /旧版本文件已被修改/);
    assert.ok(existsSync(modified), "后续升级不应反复删除或告警");
  });

  test(`改过的旧命令只有 --force 才删除：${scope}`, () => {
    const dir = scope === "global" ? tempDir("specrune-oc-force-old-") : projectDir("specrune-oc-force-old-");
    assert.equal(installFor(scope, dir).status, 0);
    const { root } = hostTarget(scope, dir);
    seedLegacyCommands(scope, dir, { "commands/specrune/next.md": "old next\n" });
    writeFileSync(join(root, "commands", "specrune", "next.md"), "user edited\n", "utf8");

    const forced = installFor(scope, dir, ["--force"]);
    assert.equal(forced.status, 0, forced.stderr);
    assert.equal(existsSync(join(root, "commands")), false, "--force 应删除改过的旧命令并清理空目录");
  });

  test(`无状态旧命令与用户同目录文件保持原样：${scope}`, () => {
    const noState = scope === "global" ? tempDir("specrune-oc-nostate-old-") : projectDir("specrune-oc-nostate-old-");
    assert.equal(installFor(scope, noState).status, 0);
    const first = hostTarget(scope, noState);
    const oldFile = join(first.root, "commands", "specrune", "next.md");
    const userFile = join(first.root, "commands", "specrune", "mine.md");
    seedLegacyCommands(scope, noState, { "commands/specrune/next.md": "old next\n" });
    writeFileSync(userFile, "mine\n", "utf8");
    unlinkSync(first.statePath);

    const noStateRun = installFor(scope, noState);
    assert.equal(noStateRun.status, 0, noStateRun.stderr);
    assert.equal(readFileSync(oldFile, "utf8"), "old next\n", "无状态时不得猜测所有权");
    assert.equal(readFileSync(userFile, "utf8"), "mine\n", "用户同目录文件必须保留");

    const withState = scope === "global" ? tempDir("specrune-oc-user-old-") : projectDir("specrune-oc-user-old-");
    assert.equal(installFor(scope, withState).status, 0);
    const second = hostTarget(scope, withState);
    seedLegacyCommands(scope, withState, { "commands/specrune/next.md": "old next\n" });
    const ownFile = join(second.root, "commands", "specrune", "mine.md");
    writeFileSync(ownFile, "mine\n", "utf8");

    const upgraded = installFor(scope, withState);
    assert.equal(upgraded.status, 0, upgraded.stderr);
    assert.equal(
      existsSync(join(second.root, "commands", "specrune", "next.md")),
      false,
      "状态登记且未改动的旧命令应删除",
    );
    assert.equal(readFileSync(ownFile, "utf8"), "mine\n", "用户同目录文件不得被删除");
    assert.ok(existsSync(join(second.root, "commands", "specrune")), "非空目录不得删除");
  });
}

test("status --json 报告已安装文件为 ok", () => {
  const cfg = tempDir("specrune-oc-status-");
  assert.equal(installGlobal(["--dir", cfg]).status, 0);
  const res = run(["status", "--json", "--dir", cfg]);
  assert.equal(res.status, 0, res.stderr);
  const payload = JSON.parse(res.stdout);
  assert.equal(payload.scope, "global");
  assert.equal(payload.installed, true);
  assert.equal(payload.protocol, 1);
  assert.deepEqual(payload.files.map((f) => f.path).sort(), expectedRels());
  assert.ok(payload.files.every((f) => f.state === "ok"), JSON.stringify(payload.files));
});

test("project 安装与 uninstall 清空", () => {
  const project = projectDir("specrune-oc-project-");
  const install = run(["install", "--scope", "project", "--dir", project], { cwd: project });
  assert.equal(install.status, 0, install.stderr);

  for (const rel of expectedRels()) {
    assert.ok(existsSync(join(project, ".opencode", ...rel.split("/"))), `缺项目文件 ${rel}`);
  }
  const statePath = join(project, ".specrune", ".state", "plugins", "opencode.json");
  assert.ok(existsSync(statePath), "缺项目状态文件");
  assert.deepEqual(readFileSync(join(project, ".opencode", GOAL)), readFileSync(join(PKG_ROOT, GOAL)));
  assert.ok(!existsSync(join(project, ".agents", GOAL)));

  const uninstall = run(["uninstall", "--scope", "project", "--dir", project], { cwd: project });
  assert.equal(uninstall.status, 0, uninstall.stderr);
  for (const rel of expectedRels()) {
    assert.ok(!existsSync(join(project, ".opencode", ...rel.split("/"))), `未删除 ${rel}`);
  }
  assert.ok(!existsSync(statePath), "状态文件未删除");
  assert.ok(!existsSync(join(project, ".opencode")), ".opencode/ 空目录应被清理");
  assert.ok(!existsSync(join(project, ".specrune", ".state")), ".specrune/.state 空目录应被清理");

  const status = run(["status", "--json", "--scope", "project", "--dir", project], { cwd: project });
  assert.equal(status.status, 0, status.stderr);
  assert.equal(JSON.parse(status.stdout).installed, false);
});

test("不带子命令等价 install：一条命令装上并自动 init 项目", () => {
  const project = tempDir("specrune-oc-default-");
  const res = run([], { cwd: project });
  assert.equal(res.status, 0, res.stderr);
  for (const rel of expectedRels()) {
    assert.ok(existsSync(join(project, ".opencode", ...rel.split("/"))), `缺项目文件 ${rel}`);
  }
  assert.ok(existsSync(join(project, ".specrune", "workflow.md")), "应自动 init");
  assert.match(res.stdout, /未指定子命令，按 install 执行/);
  assert.match(res.stdout, /scope=project/);
  assert.match(res.stdout, /--dry-run/);
});

test("--dry-run 只打印计划，不写盘", () => {
  const cfg = tempDir("specrune-oc-dry-");
  const res = installGlobal(["--dry-run", "--dir", cfg]);
  assert.equal(res.status, 0, res.stderr);
  assert.match(res.stdout, /\[dry-run\]/);
  assert.ok(res.stdout.includes(join(cfg, GOAL)));
  assert.ok(!existsSync(join(cfg, "skills")));
  assert.ok(!existsSync(join(cfg, "plugins")), "dry-run 不应创建 plugins/");
  assert.ok(!existsSync(join(cfg, "specrune-install.json")), "dry-run 不应写状态文件");
});

// fakeBinary 必须可执行：安装结束时会用它跑 skills，空文件在 Windows 上
// 会以 EFTYPE 失败，把“注入路径”用例变成技能失败用例。
function fakeBinary() {
  return fakeSkillsCli(tempDir("specrune-oc-bin-"));
}

// 平台包布局用例需要 bin/specrune[.exe] 本身可执行。POSIX 用脚本；Windows
// 复制 node.exe，并在安装器 cwd 放一个 skills 入口让 node 执行它。
function writePlatformBin(pkgDir, bin) {
  mkdirSync(dirname(bin), { recursive: true });
  const json =
    '{"scope":"global","sharedRoot":"/fake/platform","extraRoots":[],"warnings":[],"managed":true,"files":1}';
  if (process.platform === "win32") {
    cpSync(process.execPath, bin);
    writeFileSync(join(pkgDir, "skills"), `process.stdout.write(${JSON.stringify(json)});\n`, "utf8");
    return;
  }
  writeFileSync(bin, `#!/bin/sh\nprintf '%s\\n' '${json}'\n`, "utf8");
  chmodSync(bin, 0o755);
}

test("安装器把 SPECRUNE_BIN 指向的共享 CLI 注入插件", () => {
  const cfg = tempDir("specrune-oc-inject-");
  const bin = fakeBinary();
  const res = installGlobal(["--dir", cfg], { env: { SPECRUNE_BIN: bin } });
  assert.equal(res.status, 0, res.stderr);

  const plugin = readFileSync(join(cfg, "plugins", "specrune.ts"), "utf8");
  assert.ok(
    plugin.includes(`const BUNDLED_SPECRUNE = ${JSON.stringify(bin)};`),
    "插件里的占位符应被替换成解析到的绝对路径",
  );
  assert.ok(!plugin.includes("__SPECRUNE_BUNDLED_BIN__"), "注入后不应残留占位符");

  // 状态文件记录的是注入后内容的哈希：二次安装必须判为「未变」而不是被当成用户改动。
  const again = installGlobal(["--dir", cfg], { env: { SPECRUNE_BIN: bin } });
  assert.equal(again.status, 0, again.stderr);
  assert.match(again.stdout, new RegExp(`未变 ${expectedRels().length}`));
});

test("project 安装保留占位符，不写入本机绝对路径", () => {
  const project = projectDir("specrune-oc-project-bin-");
  const bin = fakeBinary();
  const res = run(["install", "--scope", "project", "--dir", project], {
    cwd: project,
    env: { SPECRUNE_BIN: bin },
  });
  assert.equal(res.status, 0, res.stderr);

  const plugin = readFileSync(
    join(project, ".opencode", "plugins", "specrune.ts"),
    "utf8",
  );
  assert.ok(
    plugin.includes('const BUNDLED_SPECRUNE = "__SPECRUNE_BUNDLED_BIN__";'),
    "项目级插件必须保留占位符，运行时按状态 cliPath、项目依赖与 PATH 定位",
  );
  assert.ok(!plugin.includes(bin), "项目级插件不得写入安装机上的绝对路径");
  // 项目插件随仓库提交：任何机器、任何安装来源都必须生成逐字相同的内容。
  assert.equal(plugin, readFileSync(join(PKG_ROOT, "src", "plugin.ts"), "utf8"));

  const state = readJson(
    join(project, ".specrune", ".state", "plugins", "opencode.json"),
  );
  assert.equal(
    state.cliPath,
    bin,
    "机器本地路径应记在 .specrune/.state，运行时由插件读取",
  );
});

test("SPECRUNE_BIN 指向读不到的文件：安装继续，但告警回显该路径", () => {
  const root = tempDir("specrune-oc-broken-");
  const pkgDir = join(root, "node_modules", "specrune-opencode");
  copyPackage(pkgDir);
  const cfg = join(root, "config");
  // 目录存在但不是可读文件：定位只验存在性，读版本会失败。这时不能假装没事
  // ——回显用户填的路径，他才看得出是 SPECRUNE_BIN 指错了。
  const broken = tempDir("specrune-oc-broken-bin-");
  const res = installFrom(pkgDir, ["--scope", "global", "--dir", cfg], {
    env: { SPECRUNE_BIN: broken },
  });
  // 读不到 CLI 时技能那一步必然 spawn 失败，所以退出码非 0；这里要钉的是
  // 「CLI 告警回显了用户填的路径」，别让技能失败掩盖它。
  const out = res.stdout + res.stderr;
  assert.ok(out.includes(`解析到的 specrune CLI 读不到（${broken}`), out);
  assert.match(out, /安装未完成：技能未安装/);
});

test("机器上没有任何 CLI 且非交互：安装失败并给出安装命令，不落盘", () => {
  const root = tempDir("specrune-oc-nobin-");
  // 复制到临时目录再跑：仓库源码若被本机 `npm i` 过，直接跑会有依赖可解析。
  const pkgDir = join(root, "node_modules", "specrune-opencode");
  copyPackage(pkgDir);
  const cfg = join(root, "config");
  const emptyBin = tempDir("specrune-oc-empty-bin-");
  const res = installFrom(pkgDir, ["--scope", "global", "--dir", cfg], {
    env: { SPECRUNE_BIN: "", PATH: emptyBin },
  });
  assert.equal(res.status, 1, `缺 CLI 必须非零退出：${res.stdout}`);
  assert.match(res.stderr, /未找到可用的共享 CLI/);
  assert.match(res.stderr, /npm i -g specrune/);
  assert.ok(!existsSync(join(cfg, "plugins", "specrune.ts")), "失败时不得写插件文件");
  assert.ok(!existsSync(join(cfg, "specrune-install.json")), "失败时不得写状态文件");
});

test("依赖树里的平台包不再被采用：注入机器上的共享 CLI", () => {
  const root = tempDir("specrune-oc-npmlayout-");
  // 复制出一个假的 npm 全局布局：node_modules/specrune-opencode + 同层平台包。
  const pkgDir = join(root, "node_modules", "specrune-opencode");
  copyPackage(pkgDir);

  const platformPkg = `specrune-${process.platform === "win32" ? "windows" : process.platform}-${process.arch}`;
  const binName = process.platform === "win32" ? "specrune.exe" : "specrune";
  const bin = join(root, "node_modules", platformPkg, "bin", binName);
  writePlatformBin(pkgDir, bin);
  writeFileSync(
    join(root, "node_modules", platformPkg, "package.json"),
    JSON.stringify({ name: platformPkg, version: "0.0.0" }),
    "utf8",
  );

  const cfg = join(root, "config");
  const res = installFrom(pkgDir, ["--scope", "global", "--dir", cfg], {
    env: { SPECRUNE_BIN: "" },
  });
  assert.equal(res.status, 0, res.stderr);

  // 插件包不再声明 specrune 依赖：依赖树里的平台包是历史布局，安装器不读它。
  const plugin = readFileSync(join(cfg, "plugins", "specrune.ts"), "utf8");
  assert.ok(
    plugin.includes(`const BUNDLED_SPECRUNE = ${JSON.stringify(DEFAULT_CLI)};`),
    "应注入机器上的共享 CLI，而不是依赖树里的平台包",
  );
  assert.ok(!plugin.includes(JSON.stringify(bin)), "依赖树里的平台包不得被注入");
  assert.ok(existsSync(bin), "依赖树里的文件必须原样不动");
});

test("嵌套依赖里的平台包同样不被采用：注入机器上的共享 CLI", () => {
  const root = tempDir("specrune-oc-nested-");
  const pkgDir = join(root, "node_modules", "specrune-opencode");
  copyPackage(pkgDir);

  const platformPkg = `specrune-${process.platform === "win32" ? "windows" : process.platform}-${process.arch}`;
  const binName = process.platform === "win32" ? "specrune.exe" : "specrune";
  const specruneRoot = join(root, "node_modules", "specrune");
  mkdirSync(specruneRoot, { recursive: true });
  writeFileSync(
    join(specruneRoot, "package.json"),
    JSON.stringify({ name: "specrune", version: "0.8.3" }),
    "utf8",
  );
  // npm 在同名平台包已占顶层时（版本不同）会把本次的平台包放在 specrune 自己的
  // node_modules 下；只从 specrune-opencode 出发解析会漏掉这一档。
  const bin = join(specruneRoot, "node_modules", platformPkg, "bin", binName);
  writePlatformBin(pkgDir, bin);
  writeFileSync(
    join(specruneRoot, "node_modules", platformPkg, "package.json"),
    JSON.stringify({ name: platformPkg, version: "0.8.3" }),
    "utf8",
  );

  const cfg = join(root, "config");
  const res = installFrom(pkgDir, ["--scope", "global", "--dir", cfg], {
    env: { SPECRUNE_BIN: "" },
  });
  assert.equal(res.status, 0, res.stderr);

  const plugin = readFileSync(join(cfg, "plugins", "specrune.ts"), "utf8");
  assert.ok(
    plugin.includes(`const BUNDLED_SPECRUNE = ${JSON.stringify(DEFAULT_CLI)};`),
    "嵌套布局同样不再被采用：一律注入机器上的共享 CLI",
  );
  assert.ok(!plugin.includes(JSON.stringify(bin)), "嵌套的平台包不得被注入");
});

test("注入路径变化时按更新覆盖，不判成用户改动", () => {
  const cfg = tempDir("specrune-oc-reinject-");
  const first = fakeBinary();
  const second = fakeBinary();

  assert.equal(installGlobal(["--dir", cfg], { env: { SPECRUNE_BIN: first } }).status, 0);
  const res = installGlobal(["--dir", cfg], { env: { SPECRUNE_BIN: second } });
  assert.equal(res.status, 0, res.stderr);
  assert.doesNotMatch(res.stderr, /--force/, "注入路径变化是升级，不是用户改动");
  assert.match(res.stdout, /更新 1 /);
  assert.match(res.stdout, new RegExp(`未变 ${expectedRels().length - 1}\\b`));

  const plugin = readFileSync(join(cfg, "plugins", "specrune.ts"), "utf8");
  assert.ok(plugin.includes(`const BUNDLED_SPECRUNE = ${JSON.stringify(second)};`));
});

test("--dry-run 打印解析到的 CLI 路径但不写盘", () => {
  const cfg = tempDir("specrune-oc-dry-bin-");
  const bin = fakeBinary();
  const res = run(["install", "--dry-run", "--dir", cfg], { env: { SPECRUNE_BIN: bin } });
  assert.equal(res.status, 0, res.stderr);
  assert.ok(res.stdout.includes(`[dry-run] specrune CLI: ${bin}`), res.stdout);
  assert.ok(!existsSync(join(cfg, "plugins")), "dry-run 不应创建 plugins/");
  assert.ok(!existsSync(join(cfg, "specrune-install.json")), "dry-run 不应写状态文件");
});

test("AUTO_UPDATE_COMMAND 放行孤儿清理命令的 uninstall 形状", () => {
  const source = readFileSync(join(PKG_ROOT, "src", "plugin.ts"), "utf8");
  const literal = source.match(/const AUTO_UPDATE_COMMAND =\s*\n\s*\/(.+)\/;/);
  assert.ok(literal, "找不到 AUTO_UPDATE_COMMAND 字面量");
  const pattern = new RegExp(literal[1]);
  const root = "C:\\proj";
  assert.ok(pattern.test(`npx --yes specrune-opencode@0.14.0 install --scope project --dir ${root}`));
  // 孤儿状态的清理命令来自 Go 侧 skipped.command，必须能进易变段（req:upgrade-contract#auto-update-visibility）。
  assert.ok(pattern.test(`npx --yes specrune-opencode@0.14.0 uninstall --scope project --dir ${root}`));
  assert.ok(!pattern.test(`npx --yes other@1.0.0 uninstall --scope project --dir ${root}`));
  assert.ok(!pattern.test(`rm -rf ${root}`));
});

test("plugin.ts 的定位链包含占位注入与 npm 平台包回退", () => {
  const source = readFileSync(join(PKG_ROOT, "src", "plugin.ts"), "utf8");
  assert.match(source, /const BUNDLED_SPECRUNE = "__SPECRUNE_BUNDLED_BIN__";/);
  assert.match(source, /"specrune-windows-x64"/);
  assert.match(source, /"specrune-linux-x64"/);

  // 只在 locateSpecruneBinary 的函数体里断言顺序：文件顶部的注释与 findOnPath
  // 定义会干扰全文 indexOf。
  const body = source.slice(
    source.indexOf("function locateSpecruneBinary"),
    source.indexOf("function spawnSpecrune"),
  );
  const envAt = body.indexOf('process.env["SPECRUNE_BIN"]');
  const pathAt = body.indexOf("findOnPathBinary()");
  const bundledAt = body.indexOf("BUNDLED_SPECRUNE");
  const stateAt = body.indexOf("findProjectStateBinary()");
  const npmAt = body.indexOf("findPlatformPackageBinary()");
  // PATH 排在第二是刻意的：安装期把「哪一份」钉死后，用户换安装方式（scoop、
  // npm -g、自建 bin、新版本）都不生效，而 PATH 是他唯一能自己剥动的杆杆。
  assert.ok(envAt >= 0 && pathAt > envAt, "PATH 档必须排在 SPECRUNE_BIN 之后、其余各档之前");
  assert.ok(bundledAt > pathAt, "注入档必须排在 PATH 档之后");
  assert.ok(stateAt > bundledAt, "项目状态档必须排在注入档之后");
  assert.ok(npmAt > stateAt, "npm 平台包档必须排在项目状态档之后");

  // 占位符未被安装器替换时必须落到下一档，而不是把 "__SPECRUNE_..." 当路径 spawn。
  assert.ok(
    body.includes('BUNDLED_SPECRUNE.startsWith("__")'),
    "未替换的占位符必须被显式忽略",
  );
  // .cmd / .bat 只能经 cmd.exe 拉起：SPECRUNE_BIN 与注入档都要按扩展名判定，
  // 只给 PATH 档判 viaCmd 会让 Windows 上的 shim 直接 ENOENT/EINVAL。
  assert.match(source, /function isCmdShim\(command: string\): boolean/, "缺少 shim 判定 helper");
  assert.match(source, /\\\.\(\?:cmd\|bat\)\$\/i\.test\(command\)/, "shim 判定必须覆盖 .cmd 与 .bat");
  assert.match(body, /viaCmd: isCmdShim\(fromEnv\)/, "SPECRUNE_BIN 指向 .cmd 时必须走 cmd.exe");
  assert.match(body, /viaCmd: isCmdShim\(BUNDLED_SPECRUNE\)/, "注入路径为 shim 时也必须走 cmd.exe");
});

test("重复安装是幂等的：不重写、不漂移状态", () => {
  const cfg = tempDir("specrune-oc-idem-");
  assert.equal(installGlobal(["--dir", cfg]).status, 0);
  const before = readJson(join(cfg, "specrune-install.json"));
  const again = installGlobal(["--dir", cfg]);
  assert.equal(again.status, 0, again.stderr);
  assert.match(again.stdout, new RegExp(`未变 ${expectedRels().length}`));
  assert.deepEqual(readJson(join(cfg, "specrune-install.json")), before);
});

test("旧版重装补齐专用技能，预览和卸载保留同目录的用户文件", () => {
  const cfg = tempDir("specrune-oc-upgrade-");
  const args = ["--scope", "global", "--dir", cfg];
  const goal = join(cfg, GOAL);
  const state = join(cfg, "specrune-install.json");
  const note = join(dirname(goal), "notes.md");
  assert.equal(run(["install", ...args]).status, 0);
  const previous = readJson(state);
  previous.files = previous.files.filter((f) => f.path !== GOAL);
  writeFileSync(state, JSON.stringify(previous));
  unlinkSync(goal);
  writeFileSync(note, "mine");
  const result = run(["install", ...args]);
  assert.equal(result.status, 0, result.stderr);
  assert.match(result.stdout, /新增 1\b/);
  assertInstalled(cfg);
  const preview = run(["uninstall", ...args, "--dry-run"]);
  assert.equal(preview.status, 0, preview.stderr);
  assert.ok(preview.stdout.includes(GOAL));
  assert.ok(existsSync(goal) && existsSync(state));
  assert.equal(run(["uninstall", ...args]).status, 0);
  assert.ok(!existsSync(goal));
  assert.equal(readFileSync(note, "utf8"), "mine");
});

test("同名用户技能默认不接管，强制更新先备份，卸载保留后续修改", () => {
  const cfg = tempDir("specrune-oc-goal-");
  const goal = join(cfg, GOAL);
  mkdirSync(dirname(goal), { recursive: true });
  writeFileSync(goal, "mine");
  assert.equal(installGlobal(["--dir", cfg]).status, 0);
  assert.equal(readFileSync(goal, "utf8"), "mine");
  assert.ok(!readJson(join(cfg, "specrune-install.json")).files.some((f) => f.path === GOAL));
  assert.equal(installGlobal(["--dir", cfg, "--force"]).status, 0);
  assert.equal(readFileSync(`${goal}.bak`, "utf8"), "mine");
  assert.deepEqual(readFileSync(goal), readFileSync(join(PKG_ROOT, GOAL)));
  writeFileSync(goal, "edited");
  const result = run(["uninstall", "--dir", cfg]);
  assert.equal(result.status, 0, result.stderr);
  assert.ok(result.stderr.includes(GOAL));
  assert.equal(readFileSync(goal, "utf8"), "edited");
});

test("安装和卸载即使强制也不沿技能目录链接写入或删除", () => {
  for (const rel of [".", "skills", dirname(GOAL)]) {
    const cfg = join(tempDir("specrune-oc-links-"), "config");
    const outside = tempDir("specrune-oc-other-");
    const link = join(cfg, rel);
    mkdirSync(dirname(link), { recursive: true });
    symlinkSync(outside, link, "junction");
    const goal = join(cfg, GOAL);
    mkdirSync(dirname(goal), { recursive: true });
    writeFileSync(goal, "mine");
    for (const command of ["install", "uninstall"]) {
      const result = run([command, "-g", "--dir", cfg, "--force"]);
      assert.equal(result.status, 1, result.stderr);
      assert.ok(result.stderr.includes(link));
      assert.equal(readFileSync(goal, "utf8"), "mine");
      assert.ok(!existsSync(join(cfg, "plugins")));
    }
  }
});

for (const scope of ["project", "global"]) {
  test(`${scope} 技能路径有链接时在自动 init 前停止，status 仍可用`, () => {
    const cwd = tempDir("specrune-oc-project-");
    const home = tempDir("specrune-oc-home-");
    const root = scope === "project" ? join(cwd, ".opencode") : join(home, ".config", "opencode");
    const outside = tempDir("specrune-oc-outside-");
    mkdirSync(root, { recursive: true });
    // 沿用已有 global 安装也会自动初始化当前项目。
    if (scope === "global") writeFileSync(join(root, "specrune-install.json"), '{"files":[]}');
    symlinkSync(outside, join(root, "skills"), "junction");
    const opts = { cwd, home };
    const args = scope === "project" ? ["--scope", "project"] : [];
    const status = run(["status", "--json", ...args], opts);
    assert.equal(status.status, 0, status.stderr);
    assert.equal(JSON.parse(status.stdout).scope, scope);
    for (const flags of [["--force"], [], ["--dry-run"]]) {
      const result = run(["install", ...args, ...flags], opts);
      assert.equal(result.status, 1, result.stderr);
      assert.ok(result.stderr.includes(join(root, "skills")), result.stderr);
      assert.ok(!existsSync(join(cwd, ".specrune")), "拒绝安装前不得自动 init");
      assert.doesNotMatch(result.stdout, /初始化项目核心/);
      assert.ok(!existsSync(join(root, "plugins")));
      assert.deepEqual(readdirSync(outside), []);
    }
  });
}

test("自动 init 期间技能目录变为链接，写宿主文件前再次拒绝", () => {
  const cwd = tempDir("specrune-oc-project-");
  const outside = tempDir("specrune-oc-outside-");
  const result = run(["install", "--force"], { cwd, env: { SPECRUNE_FAKE_INIT_LINK: outside } });
  assert.equal(result.status, 1, result.stderr);
  assert.ok(existsSync(join(cwd, ".specrune", "workflow.md")));
  assert.ok(result.stderr.includes(join(cwd, ".opencode", "skills")), result.stderr);
  assert.ok(!existsSync(join(cwd, ".opencode", "plugins")));
  assert.deepEqual(readdirSync(outside), []);
});

test("uninstall 保留用户改过的文件并告警；--force 才删", () => {
  const cfg = tempDir("specrune-oc-keep-");
  assert.equal(installGlobal(["--dir", cfg]).status, 0);
  const plugin = join(cfg, "plugins", "specrune.ts");
  writeFileSync(plugin, "// 用户改动\n", "utf8");

  const keep = run(["uninstall", "--dir", cfg]);
  assert.equal(keep.status, 0, keep.stderr);
  assert.ok(existsSync(plugin), "改过的文件应保留");
  assert.match(keep.stderr, /未删除/);
  assert.ok(!existsSync(join(cfg, "specrune-install.json")), "状态文件应删除");

  const forced = run(["uninstall", "--scope", "global", "--force", "--dir", cfg]);
  assert.equal(forced.status, 0, forced.stderr);
  assert.ok(!existsSync(plugin), "--force 应删除改过的文件");
});

test("install 默认保留改过的文件，--force 才覆盖", () => {
  const cfg = tempDir("specrune-oc-force-");
  assert.equal(installGlobal(["--dir", cfg]).status, 0);
  const plugin = join(cfg, "plugins", "specrune.ts");
  writeFileSync(plugin, "// 用户改动\n", "utf8");

  const keep = installGlobal(["--dir", cfg]);
  assert.equal(keep.status, 0, keep.stderr);
  assert.equal(readFileSync(plugin, "utf8"), "// 用户改动\n", "未加 --force 不应覆盖");
  assert.match(keep.stdout, /个文件未更新/);
  assert.match(keep.stdout, /加 --force 更新/);

  const forced = installGlobal(["--dir", cfg, "--force"]);
  assert.equal(forced.status, 0, forced.stderr);
  assert.equal(
    readFileSync(plugin, "utf8"),
    pluginTemplate("global", DEFAULT_CLI),
    "--force 应覆盖为用户改动前的模板",
  );
  assert.equal(readFileSync(`${plugin}.bak`, "utf8"), "// 用户改动\n");
  assert.match(forced.stdout, /按 --force 覆盖了 1 个原有文件/);
});

test("uninstall 无状态时只删与当前模板一致的文件", () => {
  const cfg = tempDir("specrune-oc-nostate-");
  assert.equal(installGlobal(["--dir", cfg]).status, 0);
  const plugin = join(cfg, "plugins", "specrune.ts");
  writeFileSync(plugin, "// 用户改动\n", "utf8");
  unlinkSync(join(cfg, "specrune-install.json"));

  const res = run(["uninstall", "--scope", "global", "--dir", cfg]);
  assert.equal(res.status, 0, res.stderr);
  assert.ok(existsSync(plugin), "无状态时改过的文件应保留");
  assert.match(res.stderr, /未删除/);
  assert.ok(
    !existsSync(join(cfg, "agents", "specrune-check.md")),
    "无状态时与模板一致的文件应删除",
  );
});

test("uninstall 清理损坏的状态文件", () => {
  const cfg = tempDir("specrune-oc-badstate-");
  assert.equal(installGlobal(["--dir", cfg]).status, 0);
  const statePath = join(cfg, "specrune-install.json");
  writeFileSync(statePath, "{ not json", "utf8");

  const res = run(["uninstall", "--dir", cfg]);
  assert.equal(res.status, 0, res.stderr);
  assert.match(res.stderr, /按无状态处理/);
  assert.ok(!existsSync(statePath), "损坏的状态文件应被删除");
});

test("global 安装检测到项目级同名插件时默认拒绝，--force 才继续并警告", () => {
  const project = tempDir("specrune-oc-dup-");
  const cfg = tempDir("specrune-oc-dup-cfg-");
  mkdirSync(join(project, ".specrune"), { recursive: true });
  mkdirSync(join(project, ".opencode", "plugins"), { recursive: true });
  writeFileSync(join(project, ".opencode", "plugins", "specrune.ts"), "// legacy\n", "utf8");

  const blocked = installGlobal(["--dir", cfg], { cwd: project });
  assert.equal(blocked.status, 1);
  assert.match(blocked.stderr, /先卸载/);
  assert.match(blocked.stderr, /--force/);
  assert.ok(!existsSync(join(cfg, "plugins")), "拒绝时不得写入全局插件");

  const forced = installGlobal(["--dir", cfg, "--force"], { cwd: project });
  assert.equal(forced.status, 0, forced.stderr);
  assert.match(forced.stderr, /重复加载/);
  assert.ok(existsSync(join(cfg, "plugins", "specrune.ts")));
});

test("global 安装不把项目级用户 commands 当成 SpecRune 已安装", () => {
  const project = tempDir("specrune-oc-dup-cmd-");
  const cfg = tempDir("specrune-oc-dup-cmd-cfg-");
  mkdirSync(join(project, ".specrune"), { recursive: true });
  mkdirSync(join(project, ".opencode", "commands", "specrune"), { recursive: true });
  const userCommand = join(project, ".opencode", "commands", "specrune", "next.md");
  writeFileSync(userCommand, "// user command\n", "utf8");

  const res = installGlobal(["--dir", cfg], { cwd: project });
  assert.equal(res.status, 0, res.stderr);
  assert.doesNotMatch(res.stderr, /先卸载/);
  assert.ok(existsSync(join(cfg, "plugins", "specrune.ts")), "应正常装到全局");
  assert.equal(readFileSync(userCommand, "utf8"), "// user command\n", "用户命令不得被改动");
});

test("project 安装检测到全局安装时默认拒绝，--force 才继续", () => {
  const project = projectDir("specrune-oc-dup-project-");
  const home = tempDir("specrune-oc-dup-home-");
  mkdirSync(join(home, ".config", "opencode", "plugins"), { recursive: true });
  writeFileSync(join(home, ".config", "opencode", "plugins", "specrune.ts"), "// global\n", "utf8");

  const blocked = run(["install", "--scope", "project", "--dir", project], {
    cwd: project,
    home,
  });
  assert.equal(blocked.status, 1);
  assert.match(blocked.stderr, /先卸载/);
  assert.match(blocked.stderr, /--scope global/);

  const forced = run(["install", "--scope", "project", "--dir", project, "--force"], {
    cwd: project,
    home,
  });
  assert.equal(forced.status, 0, forced.stderr);
  assert.match(forced.stderr, /重复加载/);
});

test("另一范围仅有专用技能也在自动 init 前阻止安装", () => {
  const project = tempDir("specrune-oc-goal-project-");
  const home = tempDir("specrune-oc-goal-home-");
  const goal = join(home, ".config", "opencode", GOAL);
  mkdirSync(dirname(goal), { recursive: true });
  writeFileSync(goal, "mine");
  const result = run(["install", "--scope", "project"], { cwd: project, home });
  assert.equal(result.status, 1, result.stderr);
  assert.match(result.stderr, /--scope global/);
  assert.ok(!existsSync(join(project, ".specrune")));
  assert.equal(readFileSync(goal, "utf8"), "mine");
});

for (const scope of ["project", "global"]) {
  test(`${scope} 安装识别另一范围的平铺、目录和分组技能，不接管用户文件`, () => {
    const cwd = tempDir("specrune-oc-project-");
    const home = tempDir("specrune-oc-home-");
    const root = scope === "project" ? join(home, ".config", "opencode") : join(cwd, ".opencode");
    const files = [
      "skill/specrune-goal.md", "skills/specrune-goal.md", "skill/specrune-goal/SKILL.md",
      "skill/group/specrune-goal/SKILL.md", "skills/team/sub/specrune-goal/SKILL.md",
      "skills/a/b/c/d/e/specrune-goal/SKILL.md",
    ];
    mkdirSync(join(root, "skill"), { recursive: true });
    symlinkSync(tempDir("specrune-oc-group-"), join(root, "skill", "group"), "junction");
    for (const rel of files) {
      mkdirSync(dirname(join(root, rel)), { recursive: true });
      writeFileSync(join(root, rel), "mine");
    }
    const args = ["--scope", scope];
    const status = run(["status", "--json", ...args], { cwd, home });
    assert.equal(status.status, 0, status.stderr);
    const other = JSON.parse(status.stdout).otherScope;
    assert.equal(other.root, root);
    assert.deepEqual(other.found.sort(), files.sort());
    for (const flags of [["--dry-run"], []]) {
      const blocked = run(["install", ...args, ...flags], { cwd, home });
      assert.equal(blocked.status, 1, blocked.stdout);
      assert.doesNotMatch(blocked.stderr, /uninstall --scope|不由插件管理/);
      assert.match(blocked.stderr, /核实文件归属/);
      assert.ok(blocked.stderr.includes("skill/specrune-goal.md"), blocked.stderr);
      assert.ok(!existsSync(join(cwd, ".specrune")));
    }
    // 切到已有自建文件的一侧，强制安装和卸载仍只管理模板。
    const force = ["--scope", other.scope, "--force"];
    const { statePath } = hostTarget(other.scope, other.scope === "global" ? root : cwd);
    assert.equal(run(["install", ...force], { cwd, home }).status, 0);
    assert.deepEqual(readJson(statePath).files.map((f) => f.path).sort(), expectedRels());
    assert.equal(run(["uninstall", ...force], { cwd, home }).status, 0);
    for (const rel of files) assert.equal(readFileSync(join(root, rel), "utf8"), "mine");
  });

  test(`${scope} 安装遇到另一范围的 skill 指向 skills 时保留正式路径和卸载提示`, () => {
    const cwd = tempDir("specrune-oc-project-");
    const home = tempDir("specrune-oc-home-");
    const opts = { cwd, home };
    const other = scope === "project" ? "global" : "project";
    const root = other === "global" ? join(home, ".config", "opencode") : join(cwd, ".opencode");
    assert.equal(run(["install", "--scope", other], opts).status, 0);
    symlinkSync(join(root, "skills"), join(root, "skill"), "junction");
    const status = run(["status", "--scope", scope, "--json"], opts);
    assert.equal(status.status, 0, status.stderr);
    assert.deepEqual(JSON.parse(status.stdout).otherScope.found.sort(), expectedRels());
    for (const flags of [["--dry-run"], []]) {
      const blocked = run(["install", "--scope", scope, ...flags], opts);
      assert.equal(blocked.status, 1, blocked.stdout);
      assert.match(blocked.stderr, /核实文件归属.*若为受管安装/);
      assert.ok(blocked.stderr.includes(`uninstall --scope ${other}`), blocked.stderr);
    }
    assert.equal(run(["uninstall", "--scope", other], opts).status, 0);
    assert.ok(!existsSync(join(root, GOAL)));
    assert.ok(!existsSync(join(root, "skill", "specrune-goal", "SKILL.md")));
  });
}

test("另一范围的同名目录、嵌套平铺和不可见分组不算技能冲突", () => {
  const cwd = tempDir("specrune-oc-project-");
  const root = join(cwd, ".opencode");
  mkdirSync(join(root, GOAL), { recursive: true });
  mkdirSync(join(root, "skill", "specrune-goal.md"), { recursive: true });
  for (const rel of [
    "skills/team/specrune-goal.md", "skill/.hidden/specrune-goal/SKILL.md",
    "skill/node_modules/specrune-goal/SKILL.md", "skills/other/SKILL.md",
    "skill/venv/specrune-goal/SKILL.md", "skills/__pycache__/specrune-goal/SKILL.md",
    "skills/other/specrune-goal/SKILL.md", "skills/group/specrune-goal/Skill.md",
    "skills/specrune-goal.MD", "skill/a/b/c/d/e/f/specrune-goal/SKILL.md",
  ]) {
    mkdirSync(dirname(join(root, rel)), { recursive: true });
    writeFileSync(join(root, rel), "mine");
  }
  symlinkSync(join(root, "skills"), join(root, "skills", "loop"), "junction");
  const status = run(["status", "-g", "--json"], { cwd });
  assert.equal(status.status, 0, status.stderr);
  assert.deepEqual(JSON.parse(status.stdout).otherScope.found, []);
});

test("另一范围的技能根有 SKILL.md 时停止扫描，坏链接不遮住同级技能", () => {
  const cwd = tempDir("specrune-oc-project-");
  const root = join(cwd, ".opencode");
  for (const rel of ["skill/SKILL.md", "skill/specrune-goal.md", "skill/specrune-goal/SKILL.md", GOAL]) {
    mkdirSync(dirname(join(root, rel)), { recursive: true });
    writeFileSync(join(root, rel), "mine");
  }
  symlinkSync(join(root, "missing"), join(root, "skills", "specrune-goal.md"), "junction");
  const status = run(["status", "-g", "--json"], { cwd });
  assert.equal(status.status, 0, status.stderr);
  assert.deepEqual(JSON.parse(status.stdout).otherScope.found, [GOAL]);
});

function seedGlobalWithoutGoal(opts) {
  const cfg = join(opts.home, ".config", "opencode");
  const manifest = join(cfg, "specrune-install.json");
  assert.equal(installGlobal([], opts).status, 0);
  const old = readJson(manifest);
  old.files = old.files.filter((file) => file.path !== GOAL);
  writeFileSync(manifest, JSON.stringify(old));
  unlinkSync(join(cfg, GOAL));
  return { cfg, manifest, old };
}

test("从未初始化项目的 Git 子目录运行 global 安装时保护根目录的同名技能", (t) => {
  const home = tempDir("specrune-oc-goal-home-");
  const project = tempDir("specrune-oc-goal-git-");
  const cwd = join(project, "sub");
  mkdirSync(cwd);
  const env = { GIT_DIR: undefined, GIT_WORK_TREE: undefined, SPECRUNE_BIN: DEFAULT_CLI };
  const git = spawnSync("git", ["init", "-q", project], {
    encoding: "utf8", windowsHide: true, env: { ...process.env, HOME: home, USERPROFILE: home, ...env },
  });
  if (git.error?.code === "ENOENT") return t.skip("未安装 Git，无法建立工作树");
  assert.equal(git.status, 0, git.stderr);

  const opts = { cwd, home, env };
  const { cfg, manifest, old } = seedGlobalWithoutGoal(opts);
  const root = join(project, ".opencode");
  const goal = join(root, GOAL);
  mkdirSync(dirname(goal), { recursive: true });
  writeFileSync(goal, "mine");

  for (const flags of [[], ["-g"], ["-g", "--dir", cfg], ["--dir", cfg]]) {
    const status = run(["status", "--json", ...flags], opts);
    assert.equal(status.status, 0, status.stderr);
    const { scope, otherScope } = JSON.parse(status.stdout);
    assert.equal(scope, "global");
    const preview = run(["install", ...flags, "--dry-run"], opts);
    const result = run(["install", ...flags], opts);
    assert.deepEqual(
      { found: otherScope.found, preview: preview.status, install: result.status },
      { found: [GOAL], preview: 1, install: 1 },
      flags.join(" ") || "沿用 global",
    );
    assert.equal(otherScope.root, root);
    for (const blocked of [preview, result]) assert.ok(blocked.stderr.includes(root), blocked.stderr);
    assert.ok(!existsSync(join(project, ".specrune")));
    assert.deepEqual(readdirSync(cwd), []);
    assert.ok(!existsSync(join(cfg, GOAL)));
    assert.equal(readFileSync(manifest, "utf8"), JSON.stringify(old));
    assert.equal(readFileSync(goal, "utf8"), "mine");
  }

  // 根目录的技能不能遮住调用目录中更近的插件。
  const local = join(cwd, ".opencode");
  mkdirSync(join(local, "plugins"), { recursive: true });
  writeFileSync(join(local, PLUGIN_REL), pluginTemplate("project"));
  const status = run(["status", "-g", "--json"], opts);
  assert.equal(status.status, 0, status.stderr);
  assert.deepEqual(JSON.parse(status.stdout).otherScope, {
    scope: "project", root: local, found: [PLUGIN_REL], installed: true,
  });
  const blocked = run(["install", "-g"], opts);
  assert.equal(blocked.status, 1, blocked.stdout);
  assert.ok(blocked.stderr.includes(`进入 ${cwd} 后运行`), blocked.stderr);
  assert.match(blocked.stderr, /uninstall --scope project --dir \./);
  assert.ok(!existsSync(join(cfg, GOAL)));
});

test("global 只查调用目录及祖先，越过已初始化项目，不误报兄弟目录或全局安装自身", () => {
  const parent = tempDir("specrune-oc-parent-");
  const project = join(parent, "project");
  const cwd = join(project, "sub");
  mkdirSync(cwd, { recursive: true });
  mkdirSync(join(project, ".specrune"));
  writeFileSync(join(project, ".specrune", "workflow.md"), "# workflow\n");
  const opts = { cwd, home: tempDir("specrune-oc-goal-home-") };
  const { cfg } = seedGlobalWithoutGoal(opts);
  const sibling = join(parent, "sibling", ".opencode");
  mkdirSync(dirname(join(sibling, GOAL)), { recursive: true });
  writeFileSync(join(sibling, GOAL), "mine");
  symlinkSync(cfg, join(cwd, ".opencode"), "junction");
  const other = () => {
    const status = run(["status", "--json", "--dir", cfg], opts);
    assert.equal(status.status, 0, status.stderr);
    return JSON.parse(status.stdout).otherScope;
  };
  assert.deepEqual(other(), {
    scope: "project", root: join(project, ".opencode"), found: [], installed: false,
  });
  const root = join(parent, ".opencode");
  symlinkSync(sibling, root, "junction");
  assert.deepEqual(other(), { scope: "project", root, found: [GOAL], installed: true });
  const blocked = run(["install", "--dir", project, "--dry-run"], opts);
  assert.equal(blocked.status, 1, blocked.stdout);
  assert.match(blocked.stderr, /核实文件归属.*受管安装/);
  assert.doesNotMatch(blocked.stderr, /在目标项目目录中卸载/);
  assert.ok(blocked.stderr.includes(`进入 ${parent} 后运行`), blocked.stderr);
  assert.match(blocked.stderr, /uninstall --scope project --dir \./);
});

for (const inProject of [true, false]) {
  test(`沿用 global 安装，只有${inProject ? "指定项目" : "运行目录"}有同名技能`, () => {
    const home = tempDir("specrune-oc-goal-home-");
    const cwd = projectDir("specrune-oc-goal-cwd-");
    const project = join(projectDir("specrune-oc-parent-"), "target");
    mkdirSync(project);
    const opts = { cwd, home };
    const { cfg, manifest, old } = seedGlobalWithoutGoal(opts);

    const goal = join(inProject ? project : cwd, ".opencode", GOAL);
    mkdirSync(dirname(goal), { recursive: true });
    writeFileSync(goal, "mine");
    const args = ["install", "--dir", project];
    const preview = run([...args, "--dry-run"], opts);
    assert.equal(preview.status, inProject ? 1 : 0, preview.stderr || preview.stdout);
    assert.ok(!existsSync(join(cfg, GOAL)));
    const status = run(["status", "--json", "--dir", project], opts);
    assert.equal(status.status, 0, status.stderr);
    const other = JSON.parse(status.stdout).otherScope;
    assert.equal(other.root, join(project, ".opencode"));
    assert.deepEqual(other.found, inProject ? [GOAL] : []);

    const result = run(args, opts);
    if (inProject) {
      assert.equal(result.status, 1, result.stdout);
      assert.ok(result.stderr.includes(other.root));
      assert.ok(result.stderr.includes(`进入 ${project} 后运行`), result.stderr);
      assert.match(result.stderr, /uninstall --scope project --dir \./);
      assert.ok(!existsSync(join(project, ".specrune")));
      assert.ok(!existsSync(join(cfg, GOAL)));
      assert.deepEqual(readJson(manifest), old);
    } else {
      assert.ok(preview.stdout.includes(join(cfg, GOAL)));
      assert.equal(result.status, 0, result.stderr);
      assertInstalled(cfg);
      for (const flags of [["-g"], []]) {
        const blocked = run(["install", ...flags, "--dir", cfg, "--dry-run"], opts);
        assert.equal(blocked.status, 1, blocked.stdout);
        assert.ok(blocked.stderr.includes(join(cwd, ".opencode")));
        assert.ok(blocked.stderr.includes(`进入 ${cwd} 后运行`), blocked.stderr);
        assert.match(blocked.stderr, /uninstall --scope project --dir \./);
      }
    }
    assert.equal(readFileSync(goal, "utf8"), "mine");
  });
}

test("不带 scope 默认 project：自动 init 并落项目文件，--developer 透传", () => {
  const project = tempDir("specrune-oc-default-project-");
  const log = join(project, "cli.log");
  const cli = fakeSkillsCli(project);
  const res = run(["install", "--developer", "Ada"], {
    cwd: project,
    env: { SPECRUNE_BIN: cli, SPECRUNE_FAKE_CLI_LOG: log },
  });
  assert.equal(res.status, 0, res.stderr);
  assert.ok(existsSync(join(project, ".opencode", "plugins", "specrune.ts")));
  assert.ok(existsSync(join(project, ".specrune", "workflow.md")), "应自动 init");
  const initCall = cliCalls(log).find((args) => args[0] === "init");
  assert.deepEqual(initCall, ["init", "--dir", resolve(project), "--developer", "Ada"]);
  assert.match(res.stdout, /已初始化项目核心/);
});

test("自动 init 失败：退出 1、不写宿主文件，提示 --developer", () => {
  const project = tempDir("specrune-oc-init-fail-");
  const cli = fakeSkillsCli(project);
  const res = run(["install"], {
    cwd: project,
    env: { SPECRUNE_BIN: cli, SPECRUNE_FAKE_INIT_EXIT: "1" },
  });
  assert.equal(res.status, 1);
  assert.match(res.stderr, /自动初始化项目失败/);
  assert.match(res.stderr, /--developer/);
  assert.ok(!existsSync(join(project, ".opencode")), "不得写入插件文件");
});

test("-g 等价 --scope global：只写全局目录，不创建 .specrune", () => {
  const cfg = tempDir("specrune-oc-short-g-");
  const project = tempDir("specrune-oc-short-g-cwd-");
  const res = run(["install", "-g", "--dir", cfg], { cwd: project });
  assert.equal(res.status, 0, res.stderr);
  assertInstalled(cfg);
  assert.ok(!existsSync(join(project, ".specrune")), "global 安装不得创建项目核心");
});

test("-g 与 --scope 同时出现是用法错误", () => {
  assert.equal(run(["install", "-g", "--scope", "global"]).status, 2);
  assert.equal(run(["install", "--scope", "project", "-g"]).status, 2);
});

test("install 调 skills install 并记录落点；uninstall 调 skills remove", () => {
  const cfg = tempDir("specrune-oc-skills-");
  const log = join(cfg, "cli.log");
  const cli = fakeSkillsCli(cfg);
  const env = { SPECRUNE_BIN: cli, SPECRUNE_FAKE_CLI_LOG: log };

  const res = installGlobal(["--dir", cfg], { env });
  assert.equal(res.status, 0, res.stderr);
  const installCall = cliCalls(log).find((args) => args[0] === "skills" && args[1] === "install");
  assert.deepEqual(installCall, [
    "skills",
    "install",
    "--adapter",
    "opencode",
    "--scope",
    "global",
    "--json",
  ]);
  const state = readJson(join(cfg, "specrune-install.json"));
  assert.equal(state.skills.scope, "global");
  assert.equal(state.skills.sharedRoot, "/fake/global/agents/skills");
  assert.deepEqual(state.skills.extraRoots, []);
  assert.equal(state.cli, "global");

  const un = run(["uninstall", "--dir", cfg], { env });
  assert.equal(un.status, 0, un.stderr);
  const removeCall = cliCalls(log).find((args) => args[0] === "skills" && args[1] === "remove");
  assert.deepEqual(removeCall, [
    "skills",
    "remove",
    "--adapter",
    "opencode",
    "--scope",
    "global",
    "--json",
  ]);
});

test("project install 调 skills 时带 --dir；status 合并 CLI 与状态", () => {
  const project = projectDir("specrune-oc-skills-project-");
  const log = join(project, "cli.log");
  const cli = fakeSkillsCli(project);
  const env = { SPECRUNE_BIN: cli, SPECRUNE_FAKE_CLI_LOG: log };

  const res = run(["install", "--scope", "project", "--dir", project], { cwd: project, env });
  assert.equal(res.status, 0, res.stderr);
  const installCall = cliCalls(log).find((args) => args[0] === "skills" && args[1] === "install");
  assert.deepEqual(installCall, [
    "skills",
    "install",
    "--adapter",
    "opencode",
    "--scope",
    "project",
    "--dir",
    join(resolve(project)),
    "--json",
  ]);
  assert.equal(readJson(join(project, ".specrune", ".state", "plugins", "opencode.json")).skills.scope, "project");

  const status = run(["status", "--json", "--scope", "project", "--dir", project], {
    cwd: project,
    env,
  });
  assert.equal(status.status, 0, status.stderr);
  const payload = JSON.parse(status.stdout);
  assert.equal(payload.skills.source, "cli");
  assert.equal(payload.skills.scope, "project");
  assert.equal(payload.skills.managed, true);
  assert.equal(payload.otherScope.scope, "global");
});

test("skills 失败时安装退出非 0 并给出重跑命令", () => {
  const cfg = tempDir("specrune-oc-skills-fail-");
  const log = join(cfg, "cli.log");
  const cli = fakeSkillsCli(cfg);
  const res = installGlobal(["--dir", cfg], {
    env: { SPECRUNE_BIN: cli, SPECRUNE_FAKE_CLI_LOG: log, SPECRUNE_FAKE_CLI_EXIT: "1" },
  });
  assert.equal(res.status, 1);
  assert.match(res.stderr, /技能安装失败/);
  assert.match(res.stderr, /重跑: specrune skills install/);
  assert.match(res.stderr, /安装未完成/);
  assert.ok(existsSync(join(cfg, "plugins", "specrune.ts")), "插件文件仍应写入");
  const state = readJson(join(cfg, "specrune-install.json"));
  assert.equal("skills" in state, false, "失败的技能安装不写 skills 字段");
});

test("skills 失败的重跑命令给含空格的路径加引号", () => {
  const root = tempDir("specrune-oc-rerun-");
  const project = join(root, "my project");
  mkdirSync(join(project, ".specrune"), { recursive: true });
  const cli = fakeSkillsCli(join(root, "cli"));
  const res = run(["install", "--scope", "project", "--dir", project], {
    cwd: project,
    env: { SPECRUNE_BIN: cli, SPECRUNE_FAKE_CLI_EXIT: "1" },
  });
  assert.equal(res.status, 1);
  assert.ok(
    res.stderr.includes(`--dir "${resolve(project)}"`),
    `重跑命令必须给含空格的路径加引号：${res.stderr}`,
  );
});

test("旧状态缺 skills 字段时 status 显示 unknown", () => {
  const cfg = tempDir("specrune-oc-legacy-state-");
  assert.equal(installGlobal(["--dir", cfg], { env: { SPECRUNE_BIN: "" } }).status, 0);
  const statePath = join(cfg, "specrune-install.json");
  const state = readJson(statePath);
  delete state.skills;
  delete state.cli;
  writeFileSync(statePath, `${JSON.stringify(state, null, 2)}\n`, "utf8");

  const res = run(["status", "--json", "--dir", cfg], {
    env: { SPECRUNE_BIN: join(cfg, "no-such-cli") },
  });
  assert.equal(res.status, 0, res.stderr);
  const payload = JSON.parse(res.stdout);
  assert.equal(payload.skills.source, "unknown");
  assert.equal(payload.skills.scope, "unknown");
  assert.equal(payload.cli, "unknown");
});

test("用法错误退出码为 2", () => {
  assert.equal(run(["bogus"]).status, 2);
  assert.equal(run(["install", "--scope", "nope"]).status, 2);
});

test("status 无状态时 installed=false", () => {
  const cfg = tempDir("specrune-oc-empty-");
  const res = run(["status", "--json", "--dir", cfg]);
  assert.equal(res.status, 0, res.stderr);
  const payload = JSON.parse(res.stdout);
  assert.equal(payload.installed, false);
  assert.deepEqual(payload.files, []);
});

test("包内缺 installer-core 时提示重装插件，而不是抛裸模块错误", () => {
  const root = tempDir("specrune-oc-broken-pkg-");
  // 不补 lib/installer-core.mjs：模拟被裁掉文件的破损插件包。
  const pkgDir = join(root, "node_modules", "specrune-opencode");
  copyPackage(pkgDir);
  const res = spawnSync(process.execPath, [join(pkgDir, "bin", "specrune-opencode.mjs"), "status"], {
    encoding: "utf8",
    cwd: root,
    env: { ...process.env, HOME: root, USERPROFILE: root, SPECRUNE_BIN: "" },
  });
  assert.equal(res.status, 1);
  assert.match(res.stderr, /插件包不完整/);
  assert.match(res.stderr, /请重新安装本插件/);
  // 包名必须钉在指南那句话里。只断言「stderr 含包名」是空转：`\n原始错误: Cannot find
  // module '<tmp>/node_modules/specrune-opencode/lib/...'` 自带包名，指南写错也照样绿。
  assert.match(
    res.stderr,
    /请重新安装本插件（npx specrune-opencode install；想把安装器常驻时用 npm i -g specrune-opencode）/,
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
  const result = run(["install", "--scope", "global"], { home: tempDir("specrune-oc-npx-home-"), env: { npm_lifecycle_event: "npx" } });
  assert.equal(result.status, 0, result.stderr);
  assert.doesNotMatch(result.stderr, /npm i -g/, "经 npx 运行不再把自己落成 npm 全局");
  assert.equal(result.stderr.trimEnd().split("\n").pop(), "安装器经 npx 取用，未装进 npm 全局；之后：npx specrune-opencode status | uninstall");
});
