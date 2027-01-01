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
  rmSync,
  unlinkSync,
  writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { delimiter, dirname, join, relative, resolve } from "node:path";
import { fileURLToPath } from "node:url";

import {
  contentHash,
  scrubSettings,
  templateFiles,
  EXTENSION_MOUNT,
  EXTENSION_REL,
  PROMPTS_MOUNT,
} from "../src/install.mjs";

const PKG_ROOT = resolve(dirname(fileURLToPath(import.meta.url)), "..");
// 假 CLI 要回答 --version：安装器用它判断共享 CLI 是否落后，答不上来会
// 按占位符处理（不比较），新语义就测不出来了。
const PKG_VERSION = JSON.parse(readFileSync(join(PKG_ROOT, "package.json"), "utf8")).version;
const BIN = join(PKG_ROOT, "bin", "specrune-pi.mjs");

const createdTempDirs = [];
after(() => {
  for (const dir of createdTempDirs) rmSync(dir, { recursive: true, force: true, maxRetries: 3 });
});

function tempDir(prefix) {
  const dir = mkdtempSync(join(tmpdir(), prefix));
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

// 旧版安装器会往 settings.json 合并两条挂载。现在的安装器不再写这个文件（Pi 自动
// 发现 extensions/ 与 prompts/），但存量机器上有它，卸载时仍要摘干净。
function writeLegacySettings(settingsPath, doc) {
  mkdirSync(dirname(settingsPath), { recursive: true });
  writeFileSync(settingsPath, typeof doc === "string" ? doc : JSON.stringify(doc, null, 2) + "\n", "utf8");
}

// Pi 按所在 settings 文件的位置解析相对路径，`./x` 与 `x` 是同一个文件；Windows 上
// 手写的路径还常带反斜杠。旧挂载无论写成哪种拼法，卸载都要摘掉、互斥检测都要认。
const LEGACY_MOUNT_SPELLINGS = [
  ["带 ./", EXTENSION_MOUNT],
  ["不带 ./", "extensions/specrune/index.ts"],
  ["反斜杠", ".\\extensions\\specrune\\index.ts"],
];

const DEFAULT_HOME = tempDir("specrune-pi-home-");
const DEFAULT_CWD = tempDir("specrune-pi-cwd-");

// 安装器解析不到包内二进制时会**回退到 PATH 上的 `specrune`** 去跑 skills。
// 不注入的话，干净的 CI runner 上这些用例全红，而开发机上全绿——同一个文件两种
// 结果，门禁结论不可信。默认把假 CLI 所在目录放进 PATH；需要自己那份 PATH 的
// 用例显式传 `PATH`。
const DEFAULT_CLI_DIR = dirname(fakeSkillsCli(tempDir("specrune-pi-path-")));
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
// 不能直接读 src/extension.ts。
function extensionTemplate(scope = "global", cli = "") {
  return templateFiles(cli, { targets: { scope } }).find(
    (f) => f.rel === EXTENSION_REL,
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
  const home = opts.home ?? DEFAULT_HOME;
  const env = { ...process.env, HOME: home, USERPROFILE: home, PATHEXT: FIXTURE_PATHEXT, ...opts.env };
  if (!(opts.env && pathKey(opts.env))) withDefaultPath(env);
  return spawnSync(process.execPath, [join(pkgDir, "bin", "specrune-pi.mjs"), "install", ...args], {
    encoding: "utf8",
    cwd: opts.cwd ?? pkgDir,
    env,
  });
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
  writeFileSync(shim, `#!/bin/sh\nexec "${process.execPath}" "${script}" "$@"\n`, "utf8");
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

// fakeBinary 必须可执行：安装结束时会用它跑 skills，空文件在 Windows 上
// 会以 EFTYPE 失败，把“注入路径”用例变成技能失败用例。
function fakeBinary() {
  return fakeSkillsCli(tempDir("specrune-pi-bin-"));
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

// 安装器的「已知文件」清单直接来自包内资产，测试再枚举一次目录，
// 避免把清单抄成两份后测试只验证自己抄的那份。
function expectedRels() {
  const agents = readdirSync(join(PKG_ROOT, "agents"))
    .filter((n) => n.endsWith(".md"))
    .map((n) => `agents/${n}`);
  return ["extensions/specrune/index.ts", ...agents].sort();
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
  assert.equal(existsSync(join(root, "prompts")), false, "安装不应产生 prompts/");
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
    root: join(dir, ".pi"),
    statePath: join(dir, ".specrune", ".state", "plugins", "pi.json"),
  };
}

function installFor(scope, dir, extra = []) {
  return scope === "global"
    ? installGlobal(["--dir", dir, ...extra])
    : run(["install", "--scope", "project", "--dir", dir, ...extra], { cwd: dir });
}

function seedLegacyPrompts(scope, dir, files) {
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

// Pi 自动发现 extensions/ 与 prompts/，并对同一路径去重：安装器不需要、也不该动
// settings.json。「不存在时没创建」和「存在时没改写」是两种失败方式，各形态单独立例；
// global 与 project 是两套落点解析，只测一侧时另一侧写回 settings.json 也绿。
const SETTINGS_FORMS = [
  ["不存在", null],
  [
    "只有用户自己的挂载",
    { extensions: ["./extensions/mine.ts"], prompts: ["./other"], mine: { a: 1 } },
  ],
  [
    "含旧版安装器留下的挂载",
    { extensions: [EXTENSION_MOUNT, "./extensions/mine.ts"], prompts: [PROMPTS_MOUNT], model: "opus" },
  ],
  ["非法 JSON", '{"extensions": ['],
];
for (const scope of ["global", "project"]) {
  for (const [label, before] of SETTINGS_FORMS) {
    test(`install 不创建也不改动 settings.json：${scope} × ${label}`, () => {
      const dir =
        scope === "project" ? projectDir("specrune-pi-nosettings-project-") : tempDir("specrune-pi-nosettings-global-");
      const hostRoot = scope === "project" ? join(dir, ".pi") : dir;
      const settingsPath = join(hostRoot, "settings.json");
      const raw =
        before === null ? null : typeof before === "string" ? before : JSON.stringify(before, null, 2) + "\n";
      if (raw !== null) {
        mkdirSync(hostRoot, { recursive: true });
        writeFileSync(settingsPath, raw, "utf8");
      }

      const res =
        scope === "project"
          ? run(["install", "--scope", "project", "--dir", dir], { cwd: dir })
          : installGlobal(["--dir", dir]);
      assert.equal(res.status, 0, res.stderr);
      assert.ok(existsSync(join(hostRoot, "extensions", "specrune", "index.ts")), "扩展仍要装好");
      assert.doesNotMatch(`${res.stdout}${res.stderr}`, /settings\.json|settings:/, "输出不该再提 settings");
      if (raw === null) {
        assert.ok(!existsSync(settingsPath), `${scope} 安装不该创建 settings.json`);
      } else {
        assert.equal(readFileSync(settingsPath, "utf8"), raw, "settings.json 必须逐字节不变");
      }
    });
  }
}

test("scrubSettings 摘掉本工具条目，空数组删键", () => {
  const raw = JSON.stringify({
    extensions: [EXTENSION_MOUNT],
    prompts: [PROMPTS_MOUNT, "./mine"],
    model: "opus",
  });
  const scrubbed = scrubSettings(raw);
  assert.equal(scrubbed.changed, true, scrubbed.error);
  const doc = JSON.parse(scrubbed.content);
  assert.equal("extensions" in doc, false, "空数组对应的键应删除");
  assert.deepEqual(doc.prompts, ["./mine"]);
  assert.equal(doc.model, "opus");
});

test("全新 global 安装：落扩展、代理与状态", () => {
  const root = tempDir("specrune-pi-global-");
  const result = installGlobal(["--dir", root]);
  assert.equal(result.status, 0, result.stderr);
  assertInstalled(root);

  const extension = readFileSync(join(root, "extensions", "specrune", "index.ts"), "utf8");
  assert.equal(extension, extensionTemplate("global", DEFAULT_CLI));

  assert.ok(
    !existsSync(join(root, "settings.json")),
    "Pi 自动发现扩展与 prompts，不该写 settings.json",
  );
});

for (const scope of ["global", "project"]) {
  test(`新装不含工作流命令：${scope}`, () => {
    const dir = scope === "global" ? tempDir("specrune-pi-new-") : projectDir("specrune-pi-new-");
    const res = installFor(scope, dir);
    assert.equal(res.status, 0, res.stderr);
    const { root, statePath } = hostTarget(scope, dir);
    assert.equal(existsSync(join(root, "prompts")), false, "新装不应产生 prompts/");
    assert.doesNotMatch(JSON.stringify(readJson(statePath)), /prompts\//);
  });

  test(`升级删除旧状态登记且未改动的 prompts 并清理空目录：${scope}`, () => {
    const dir = scope === "global" ? tempDir("specrune-pi-stale-") : projectDir("specrune-pi-stale-");
    assert.equal(installFor(scope, dir).status, 0);
    const { root, statePath } = hostTarget(scope, dir);
    seedLegacyPrompts(scope, dir, {
      "prompts/specrune-start.md": "old start\n",
      "prompts/specrune-next.md": "old next\n",
    });
    const before = readFileSync(statePath, "utf8");

    const dry = installFor(scope, dir, ["--dry-run"]);
    assert.equal(dry.status, 0, dry.stderr);
    assert.match(dry.stdout, /\[dry-run\] 删除/);
    assert.ok(existsSync(join(root, "prompts", "specrune-start.md")), "dry-run 不应删除文件");
    assert.equal(readFileSync(statePath, "utf8"), before, "dry-run 不应改写状态");

    const upgraded = installFor(scope, dir);
    assert.equal(upgraded.status, 0, upgraded.stderr);
    assert.match(upgraded.stdout, /清理 2/);
    assert.equal(existsSync(join(root, "prompts")), false, "旧 prompts 与空目录应被清理");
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
    assert.equal(existsSync(join(root, "prompts")), false, "二次安装不应重建 prompts");
  });

  test(`改过的旧 prompts 默认保留并告警：${scope}`, () => {
    const dir = scope === "global" ? tempDir("specrune-pi-keep-old-") : projectDir("specrune-pi-keep-old-");
    assert.equal(installFor(scope, dir).status, 0);
    const { root, statePath } = hostTarget(scope, dir);
    seedLegacyPrompts(scope, dir, {
      "prompts/specrune-start.md": "old start\n",
      "prompts/specrune-next.md": "old next\n",
    });
    const modified = join(root, "prompts", "specrune-next.md");
    writeFileSync(modified, "user edited\n", "utf8");

    const kept = installFor(scope, dir);
    assert.equal(kept.status, 0, kept.stderr);
    assert.equal(readFileSync(modified, "utf8"), "user edited\n", "改过的旧 prompts 必须保留");
    assert.match(kept.stderr, /旧版本文件已被修改，保留原文件（--force 才删除）/);
    assert.equal(existsSync(join(root, "prompts", "specrune-start.md")), false, "未改动的应删除");
    assert.equal(
      readJson(statePath).files.some((f) => f.path.startsWith("prompts/")),
      false,
      "改过的旧 prompts 应退出受管清单",
    );

    const again = installFor(scope, dir);
    assert.equal(again.status, 0, again.stderr);
    assert.doesNotMatch(again.stderr, /旧版本文件已被修改/);
    assert.ok(existsSync(modified), "后续升级不应反复删除或告警");
  });

  test(`改过的旧 prompts 只有 --force 才删除：${scope}`, () => {
    const dir = scope === "global" ? tempDir("specrune-pi-force-old-") : projectDir("specrune-pi-force-old-");
    assert.equal(installFor(scope, dir).status, 0);
    const { root } = hostTarget(scope, dir);
    seedLegacyPrompts(scope, dir, { "prompts/specrune-next.md": "old next\n" });
    writeFileSync(join(root, "prompts", "specrune-next.md"), "user edited\n", "utf8");

    const forced = installFor(scope, dir, ["--force"]);
    assert.equal(forced.status, 0, forced.stderr);
    assert.equal(existsSync(join(root, "prompts")), false, "--force 应删除改过的旧 prompts 并清理空目录");
  });

  test(`无状态旧 prompts 与用户同目录文件保持原样：${scope}`, () => {
    const noState = scope === "global" ? tempDir("specrune-pi-nostate-old-") : projectDir("specrune-pi-nostate-old-");
    assert.equal(installFor(scope, noState).status, 0);
    const first = hostTarget(scope, noState);
    const oldFile = join(first.root, "prompts", "specrune-next.md");
    const userFile = join(first.root, "prompts", "mine.md");
    seedLegacyPrompts(scope, noState, { "prompts/specrune-next.md": "old next\n" });
    writeFileSync(userFile, "mine\n", "utf8");
    unlinkSync(first.statePath);

    const noStateRun = installFor(scope, noState);
    assert.equal(noStateRun.status, 0, noStateRun.stderr);
    assert.equal(readFileSync(oldFile, "utf8"), "old next\n", "无状态时不得猜测所有权");
    assert.equal(readFileSync(userFile, "utf8"), "mine\n", "用户同目录文件必须保留");

    const withState = scope === "global" ? tempDir("specrune-pi-user-old-") : projectDir("specrune-pi-user-old-");
    assert.equal(installFor(scope, withState).status, 0);
    const second = hostTarget(scope, withState);
    seedLegacyPrompts(scope, withState, { "prompts/specrune-next.md": "old next\n" });
    const ownFile = join(second.root, "prompts", "mine.md");
    writeFileSync(ownFile, "mine\n", "utf8");

    const upgraded = installFor(scope, withState);
    assert.equal(upgraded.status, 0, upgraded.stderr);
    assert.equal(
      existsSync(join(second.root, "prompts", "specrune-next.md")),
      false,
      "状态登记且未改动的旧 prompts 应删除",
    );
    assert.equal(readFileSync(ownFile, "utf8"), "mine\n", "用户同目录文件不得被删除");
    assert.ok(existsSync(join(second.root, "prompts")), "非空目录不得删除");
  });
}

test("status --json 报告已安装文件为 ok，不再带 settings 字段", () => {
  const root = tempDir("specrune-pi-status-");
  assert.equal(installGlobal(["--dir", root]).status, 0);
  const res = run(["status", "--json", "--dir", root]);
  assert.equal(res.status, 0, res.stderr);
  const payload = JSON.parse(res.stdout);
  assert.equal(payload.scope, "global");
  assert.equal(payload.installed, true);
  assert.equal(payload.protocol, 1);
  assert.deepEqual(payload.files.map((f) => f.path).sort(), expectedRels());
  assert.ok(payload.files.every((f) => f.state === "ok"), JSON.stringify(payload.files));
  assert.deepEqual(Object.keys(payload), [
    "scope",
    "root",
    "statePath",
    "installed",
    "protocol",
    "version",
    "cli",
    "files",
    "skills",
    "otherScope",
  ]);
  assert.doesNotMatch(run(["status", "--dir", root]).stdout, /settings/, "文本 status 不再报告挂载");
});

test("project 安装不动用户已有的 settings.json，uninstall 后原样保留", () => {
  const project = projectDir("specrune-pi-project-");
  const settingsPath = join(project, ".pi", "settings.json");
  const userSettings = { model: "opus", extensions: ["./extensions/mine.ts"] };
  const raw = JSON.stringify(userSettings, null, 2) + "\n";
  writeLegacySettings(settingsPath, userSettings);

  const install = run(["install", "--scope", "project", "--dir", project], { cwd: project });
  assert.equal(install.status, 0, install.stderr);
  for (const rel of expectedRels()) {
    assert.ok(existsSync(join(project, ".pi", ...rel.split("/"))), `缺项目文件 ${rel}`);
  }
  assert.equal(readFileSync(settingsPath, "utf8"), raw, "install 不该动 settings.json");

  const statePath = join(project, ".specrune", ".state", "plugins", "pi.json");
  assert.ok(existsSync(statePath), "缺项目状态文件");

  const uninstall = run(["uninstall", "--scope", "project", "--dir", project], { cwd: project });
  assert.equal(uninstall.status, 0, uninstall.stderr);
  for (const rel of expectedRels()) {
    assert.ok(!existsSync(join(project, ".pi", ...rel.split("/"))), `未删除 ${rel}`);
  }
  assert.ok(!existsSync(statePath), "状态文件未删除");
  // settings.json 是用户的，所以 .pi/ 本身会留下；我方目录必须清空。
  assert.equal(
    readFileSync(settingsPath, "utf8"),
    raw,
    "没有本工具条目的 settings.json 不该被改写",
  );
  for (const dir of ["extensions", "agents", "prompts"]) {
    assert.ok(!existsSync(join(project, ".pi", dir)), `.pi/${dir}/ 应清理`);
  }
  assert.ok(!existsSync(join(project, ".specrune", ".state")), ".specrune/.state 空目录应被清理");

  const status = run(["status", "--json", "--scope", "project", "--dir", project], { cwd: project });
  assert.equal(status.status, 0, status.stderr);
  assert.equal(JSON.parse(status.stdout).installed, false);
});

for (const [label, spelling] of LEGACY_MOUNT_SPELLINGS) {
  test(`project uninstall 摘掉旧版留下的扩展挂载（${label}），用户条目与文件保留`, () => {
    const project = projectDir("specrune-pi-project-legacy-");
    const settingsPath = join(project, ".pi", "settings.json");
    writeLegacySettings(settingsPath, {
      extensions: [spelling, "./extensions/mine.ts"],
      model: "opus",
    });
    // 与 settings 里那条用户挂载呼应的用户文件：卸载只认状态里登记过的路径。
    const userFile = join(project, ".pi", "extensions", "mine.ts");
    mkdirSync(join(project, ".pi", "extensions"), { recursive: true });
    writeFileSync(userFile, "// mine\n", "utf8");
    assert.equal(run(["install", "--scope", "project", "--dir", project], { cwd: project }).status, 0);

    const res = run(["uninstall", "--scope", "project", "--dir", project], { cwd: project });
    assert.equal(res.status, 0, res.stderr);

    const kept = readJson(settingsPath);
    assert.deepEqual(kept.extensions, ["./extensions/mine.ts"]);
    assert.equal(kept.model, "opus");
    assert.equal(readFileSync(userFile, "utf8"), "// mine\n", "用户的扩展文件不能跟着被删");
    assert.ok(!existsSync(join(project, ".pi", "extensions", "specrune")), ".pi/extensions/specrune/ 应清理");
    for (const dir of ["agents", "prompts"]) {
      assert.ok(!existsSync(join(project, ".pi", dir)), `.pi/${dir}/ 应清理`);
    }
  });
}

// 卸载的擦除面对坏文件只能告警：改写会把用户的坏文件变成「我们的」输出，删除更是
// 直接丢配置。两种坏法各立一例；其余自有文件照常卸干净。
for (const [label, broken, error] of [
  ["非法 JSON", '{"extensions": [', /不是合法 JSON/],
  ["顶层不是对象", "[]", /顶层不是 JSON 对象/],
]) {
  test(`uninstall 遇到${label}的 settings.json：不改不删，告警后其余照常卸干净`, () => {
    const root = tempDir("specrune-pi-uninstall-bad-");
    assert.equal(installGlobal(["--dir", root]).status, 0);
    const settingsPath = join(root, "settings.json");
    writeFileSync(settingsPath, broken, "utf8");

    const res = run(["uninstall", "--scope", "global", "--dir", root]);
    assert.equal(res.status, 0, res.stderr);
    assert.equal(readFileSync(settingsPath, "utf8"), broken, "坏文件必须逐字节不变");
    assert.match(res.stderr, error);
    assert.match(res.stderr, /未改动/);
    for (const rel of expectedRels()) {
      assert.ok(!existsSync(join(root, ...rel.split("/"))), `未删除 ${rel}`);
    }
  });
}

test("--help 不再描述 settings 合并，只留 uninstall 擦除旧挂载的一句说明", () => {
  const res = run(["--help"]);
  assert.equal(res.status, 0, res.stderr);
  const settingsLines = res.stdout.split(/\r?\n/).filter((line) => /settings/i.test(line));
  assert.equal(settingsLines.length, 1, res.stdout);
  assert.match(settingsLines[0], /uninstall/);
  assert.doesNotMatch(res.stdout, /合并|merge/);
});

test("--dry-run 只打印计划，不写盘", () => {
  const root = tempDir("specrune-pi-dry-");
  const res = installGlobal(["--dry-run", "--dir", root]);
  assert.equal(res.status, 0, res.stderr);
  assert.match(res.stdout, /\[dry-run\]/);
  assert.doesNotMatch(res.stdout, /settings/, "计划里不该再出现 settings.json");
  assert.ok(!existsSync(join(root, "extensions")), "dry-run 不应创建 extensions/");
  assert.ok(!existsSync(join(root, "settings.json")), "dry-run 不应创建 settings.json");
  assert.ok(!existsSync(join(root, "specrune-install.json")), "dry-run 不应写状态文件");
});

test("重复安装是幂等的：不重写、不漂移状态", () => {
  const root = tempDir("specrune-pi-idem-");
  assert.equal(installGlobal(["--dir", root]).status, 0);
  const before = readJson(join(root, "specrune-install.json"));
  const again = installGlobal(["--dir", root]);
  assert.equal(again.status, 0, again.stderr);
  assert.match(again.stdout, new RegExp(`未变 ${expectedRels().length}`));
  assert.deepEqual(readJson(join(root, "specrune-install.json")), before);
});

test("install 默认保留改过的文件，--force 才覆盖", () => {
  const root = tempDir("specrune-pi-force-");
  assert.equal(installGlobal(["--dir", root]).status, 0);
  const extension = join(root, "extensions", "specrune", "index.ts");
  writeFileSync(extension, "// 用户改动\n", "utf8");

  const keep = installGlobal(["--dir", root]);
  assert.equal(keep.status, 0, keep.stderr);
  assert.equal(readFileSync(extension, "utf8"), "// 用户改动\n", "未加 --force 不应覆盖");
  assert.match(keep.stdout, /个文件未更新/);
  assert.match(keep.stdout, /加 --force 更新/);

  const forced = installGlobal(["--dir", root, "--force"]);
  assert.equal(forced.status, 0, forced.stderr);
  assert.equal(
    readFileSync(extension, "utf8"),
    extensionTemplate("global", DEFAULT_CLI),
    "--force 应覆盖为用户改动前的模板",
  );
});

test("uninstall 保留用户改过的文件并告警；--force 才删", () => {
  const root = tempDir("specrune-pi-keep-");
  assert.equal(installGlobal(["--dir", root]).status, 0);
  const extension = join(root, "extensions", "specrune", "index.ts");
  writeFileSync(extension, "// 用户改动\n", "utf8");

  const keep = run(["uninstall", "--dir", root]);
  assert.equal(keep.status, 0, keep.stderr);
  assert.ok(existsSync(extension), "改过的文件应保留");
  assert.match(keep.stderr, /未删除/);
  assert.ok(!existsSync(join(root, "specrune-install.json")), "状态文件应删除");

  const forced = run(["uninstall", "--scope", "global", "--force", "--dir", root]);
  assert.equal(forced.status, 0, forced.stderr);
  assert.ok(!existsSync(extension), "--force 应删除改过的文件");
});

test("uninstall 无状态时只删与当前模板一致的文件", () => {
  const root = tempDir("specrune-pi-nostate-");
  assert.equal(installGlobal(["--dir", root]).status, 0);
  const extension = join(root, "extensions", "specrune", "index.ts");
  writeFileSync(extension, "// 用户改动\n", "utf8");
  unlinkSync(join(root, "specrune-install.json"));

  const res = run(["uninstall", "--scope", "global", "--dir", root]);
  assert.equal(res.status, 0, res.stderr);
  assert.ok(existsSync(extension), "无状态时改过的文件应保留");
  assert.match(res.stderr, /未删除/);
  assert.ok(
    !existsSync(join(root, "agents", "specrune-check.md")),
    "无状态时与模板一致的文件应删除",
  );
});

test("uninstall 无状态时也能识别本工具的 prompts 挂载", () => {
  // 状态文件丢失（或损坏）时，删除前的磁盘痕迹是唯一证据：
  // prompts/specrune-*.md 是本工具装的，settings 里的 "./prompts" 才该被摘掉。
  const root = tempDir("specrune-pi-nostate-prompts-");
  assert.equal(installGlobal(["--dir", root]).status, 0);
  const settingsPath = join(root, "settings.json");
  writeLegacySettings(settingsPath, { extensions: [EXTENSION_MOUNT], prompts: [PROMPTS_MOUNT] });
  mkdirSync(join(root, "prompts"), { recursive: true });
  writeFileSync(join(root, "prompts", "specrune-next.md"), "legacy prompt\n", "utf8");
  unlinkSync(join(root, "specrune-install.json"));

  const res = run(["uninstall", "--scope", "global", "--dir", root]);
  assert.equal(res.status, 0, res.stderr);
  assert.ok(
    !existsSync(settingsPath),
    "只剩本工具挂载的 settings.json 应在擦除后删除；残留 ./prompts 说明证据丢失",
  );
});

test("uninstall 不摘用户自己的 ./prompts 挂载", () => {
  // `./prompts` 是 Pi 的约定俗成名：用户可能自己挂了这个目录。没有本工具的
  // prompts 文件作证据时，uninstall 只能摘扩展挂载，不能动 prompts。
  const project = projectDir("specrune-pi-user-prompts-");
  const settingsPath = join(project, ".pi", "settings.json");
  mkdirSync(join(project, ".pi"), { recursive: true });
  const raw = JSON.stringify({ prompts: [PROMPTS_MOUNT], model: "opus" }, null, 2) + "\n";
  writeFileSync(settingsPath, raw, "utf8");

  const res = run(["uninstall", "--scope", "project", "--dir", project], { cwd: project });
  assert.equal(res.status, 0, res.stderr);
  assert.equal(readFileSync(settingsPath, "utf8"), raw, "用户的 prompts 挂载必须原样保留");
});

test("uninstall 有本工具 prompts 文件作证据时摘掉旧版留下的 ./prompts 挂载", () => {
  const project = projectDir("specrune-pi-own-prompts-");
  const settingsPath = join(project, ".pi", "settings.json");
  writeLegacySettings(settingsPath, {
    extensions: [EXTENSION_MOUNT],
    prompts: [PROMPTS_MOUNT],
    model: "opus",
  });
  assert.equal(run(["install", "--scope", "project", "--dir", project], { cwd: project }).status, 0);
  mkdirSync(join(project, ".pi", "prompts"), { recursive: true });
  writeFileSync(join(project, ".pi", "prompts", "specrune-next.md"), "legacy prompt\n", "utf8");

  const res = run(["uninstall", "--scope", "project", "--dir", project], { cwd: project });
  assert.equal(res.status, 0, res.stderr);
  const kept = readJson(settingsPath);
  assert.equal("prompts" in kept, false, "本工具的 prompts 挂载应被摘掉");
  assert.equal("extensions" in kept, false, "只剩本工具条目的数组应删键");
  assert.equal(kept.model, "opus");
});

test("uninstall 清理损坏的状态文件", () => {
  const root = tempDir("specrune-pi-badstate-");
  assert.equal(installGlobal(["--dir", root]).status, 0);
  const statePath = join(root, "specrune-install.json");
  writeFileSync(statePath, "{ not json", "utf8");

  const res = run(["uninstall", "--dir", root]);
  assert.equal(res.status, 0, res.stderr);
  assert.match(res.stderr, /按无状态处理/);
  assert.ok(!existsSync(statePath), "损坏的状态文件应被删除");
});

test("global 安装检测到项目级旧扩展时默认拒绝，--force 才继续", () => {
  const project = tempDir("specrune-pi-dup-");
  const root = tempDir("specrune-pi-dup-cfg-");
  mkdirSync(join(project, ".specrune"), { recursive: true });
  mkdirSync(join(project, ".pi", "extensions", "specrune"), { recursive: true });
  writeFileSync(join(project, ".pi", "extensions", "specrune", "index.ts"), "// legacy\n", "utf8");

  const blocked = installGlobal(["--dir", root], { cwd: project });
  assert.equal(blocked.status, 1);
  assert.match(blocked.stderr, /先卸载/);
  assert.ok(!existsSync(join(root, "extensions")), "拒绝时不得写入全局扩展");

  const forced = installGlobal(["--dir", root, "--force"], { cwd: project });
  assert.equal(forced.status, 0, forced.stderr);
  assert.match(forced.stderr, /重复加载/);
});

for (const [label, spelling] of LEGACY_MOUNT_SPELLINGS) {
  test(`global 安装检测到项目 settings 里旧版留下的扩展挂载（${label}）也算已安装`, () => {
    const project = tempDir("specrune-pi-dup-settings-");
    const root = tempDir("specrune-pi-dup-settings-cfg-");
    mkdirSync(join(project, ".specrune"), { recursive: true });
    mkdirSync(join(project, ".pi"), { recursive: true });
    writeFileSync(
      join(project, ".pi", "settings.json"),
      JSON.stringify({ extensions: [spelling] }, null, 2),
      "utf8",
    );

    const blocked = installGlobal(["--dir", root], { cwd: project });
    assert.equal(blocked.status, 1);
    assert.match(blocked.stderr, /先卸载/);
    assert.ok(!existsSync(join(root, "extensions")), "拒绝时不得写入全局扩展");
  });
}

// 互斥检测只认「另一 scope 里有本工具的痕迹」。另一 scope 的 settings.json 是用户
// 自己的配置：文件存在、挂着用户自己的扩展或 `./prompts`、甚至已经坏掉，都不说明
// 本工具装过。只测「有挂载就拒绝」的话，探针退化成「settings.json 存在即已安装」
// 或「解析不了就算已安装」也是绿的。
const FOREIGN_SETTINGS_FORMS = [
  ["只有用户自己的挂载", { extensions: ["./extensions/mine.ts"], prompts: ["./my-prompts"] }],
  ["只有 ./prompts 挂载", { prompts: [PROMPTS_MOUNT] }],
  ["没有任何挂载", { model: "opus" }],
  ["内容损坏（不是合法 JSON）", '{"extensions": ['],
];
for (const [label, doc] of FOREIGN_SETTINGS_FORMS) {
  const raw = typeof doc === "string" ? doc : JSON.stringify(doc, null, 2) + "\n";

  test(`global 安装：项目 settings.json ${label}时不算项目已安装`, () => {
    const project = tempDir("specrune-pi-foreign-project-");
    const root = tempDir("specrune-pi-foreign-global-");
    mkdirSync(join(project, ".specrune"), { recursive: true });
    const settingsPath = join(project, ".pi", "settings.json");
    writeLegacySettings(settingsPath, raw);

    const res = installGlobal(["--dir", root], { cwd: project });
    assert.equal(res.status, 0, res.stderr);
    assert.doesNotMatch(res.stderr, /先卸载/);
    assert.ok(existsSync(join(root, "extensions", "specrune", "index.ts")), "应正常装到全局");
    assert.equal(readFileSync(settingsPath, "utf8"), raw, "项目的 settings.json 不该被碰");
  });

  test(`project 安装：全局 settings.json ${label}时不算全局已安装`, () => {
    const project = projectDir("specrune-pi-foreign-cfg-");
    const home = tempDir("specrune-pi-foreign-home-");
    const settingsPath = join(home, ".pi", "agent", "settings.json");
    writeLegacySettings(settingsPath, raw);

    const res = run(["install", "--scope", "project", "--dir", project], {
      cwd: project,
      env: { HOME: home, USERPROFILE: home },
    });
    assert.equal(res.status, 0, res.stderr);
    assert.doesNotMatch(res.stderr, /先卸载/);
    assert.ok(existsSync(join(project, ".pi", "extensions", "specrune", "index.ts")), "应正常装到项目");
    assert.equal(readFileSync(settingsPath, "utf8"), raw, "全局的 settings.json 不该被碰");
  });
}

test("project 安装检测到全局 settings 里旧版留下的扩展挂载也算已安装", () => {
  const project = projectDir("specrune-pi-dup-settings-project-");
  const home = tempDir("specrune-pi-fake-home-");
  writeLegacySettings(join(home, ".pi", "agent", "settings.json"), { extensions: [EXTENSION_MOUNT] });

  const blocked = run(["install", "--scope", "project", "--dir", project], {
    cwd: project,
    env: { HOME: home, USERPROFILE: home },
  });
  assert.equal(blocked.status, 1);
  assert.match(blocked.stderr, /先卸载/);
  assert.match(blocked.stderr, /--scope global/);
  assert.ok(!existsSync(join(project, ".pi", "extensions")), "拒绝时不得写入项目扩展");
});

test("project 安装检测到全局扩展时默认拒绝，--force 才继续", () => {
  const project = projectDir("specrune-pi-dup-project-");
  const home = tempDir("specrune-pi-fake-home-");
  mkdirSync(join(home, ".pi", "agent", "extensions", "specrune"), { recursive: true });
  writeFileSync(join(home, ".pi", "agent", "extensions", "specrune", "index.ts"), "// global\n", "utf8");

  const blocked = run(["install", "--scope", "project", "--dir", project], {
    cwd: project,
    // os.homedir() 在 Windows 读 USERPROFILE、POSIX 读 HOME；两个都改，
    // 测试才不会碰真实的 ~/.pi/agent。
    env: { HOME: home, USERPROFILE: home },
  });
  assert.equal(blocked.status, 1);
  assert.match(blocked.stderr, /先卸载/);
  assert.match(blocked.stderr, /--scope global/);

  const forced = run(["install", "--scope", "project", "--dir", project, "--force"], {
    cwd: project,
    env: { HOME: home, USERPROFILE: home },
  });
  assert.equal(forced.status, 0, forced.stderr);
  assert.match(forced.stderr, /重复加载/);
});

test("不带 scope 默认 project：自动 init 并落项目文件，--developer 透传", () => {
  const project = tempDir("specrune-pi-default-project-");
  const log = join(project, "cli.log");
  const cli = fakeSkillsCli(project);
  const res = run(["install", "--developer", "Ada"], {
    cwd: project,
    env: { SPECRUNE_BIN: cli, SPECRUNE_FAKE_CLI_LOG: log },
  });
  assert.equal(res.status, 0, res.stderr);
  assert.ok(existsSync(join(project, ".pi", "extensions", "specrune", "index.ts")));
  assert.ok(existsSync(join(project, ".specrune", "workflow.md")), "应自动 init");
  const initCall = cliCalls(log).find((args) => args[0] === "init");
  assert.deepEqual(initCall, ["init", "--dir", resolve(project), "--developer", "Ada"]);
});

// 端到端：真实进程（非安装核心单测）验证追踪旗标一路拼进自动 init 参数。
test("追踪旗标透传到自动 init（端到端）", () => {
  const project = tempDir("specrune-pi-tracker-");
  const log = join(project, "cli.log");
  const cli = fakeSkillsCli(project);
  const res = run(
    [
      "install",
      "--tracker",
      "online",
      "--tracker-type",
      "github",
      "--tracker-owner",
      "o",
      "--tracker-project",
      "r",
      "--tracker-token-env",
      "MY_TOKEN",
    ],
    { cwd: project, env: { SPECRUNE_BIN: cli, SPECRUNE_FAKE_CLI_LOG: log } },
  );
  assert.equal(res.status, 0, res.stderr);
  const initCall = cliCalls(log).find((args) => args[0] === "init");
  assert.deepEqual(initCall, [
    "init",
    "--dir",
    resolve(project),
    "--tracker",
    "online",
    "--tracker-type",
    "github",
    "--tracker-owner",
    "o",
    "--tracker-project",
    "r",
    "--tracker-token-env",
    "MY_TOKEN",
  ]);
});

test("追踪旗标缺字段：退出 2，不调 init、不写宿主文件", () => {
  const project = tempDir("specrune-pi-tracker-bad-");
  const log = join(project, "cli.log");
  const cli = fakeSkillsCli(project);
  const res = run(["install", "--tracker", "online", "--tracker-type", "github"], {
    cwd: project,
    env: { SPECRUNE_BIN: cli, SPECRUNE_FAKE_CLI_LOG: log },
  });
  assert.equal(res.status, 2, res.stderr);
  assert.match(res.stderr, /tracker/);
  assert.equal(cliCalls(log).filter((args) => args[0] === "init").length, 0);
  assert.ok(!existsSync(join(project, ".specrune")), "不得写盘");
  assert.ok(!existsSync(join(project, ".pi")), "不得写宿主文件");
});

test("自动 init 失败：退出 1、不写宿主文件，提示 --developer", () => {
  const project = tempDir("specrune-pi-init-fail-");
  const cli = fakeSkillsCli(project);
  const res = run(["install"], {
    cwd: project,
    env: { SPECRUNE_BIN: cli, SPECRUNE_FAKE_INIT_EXIT: "1" },
  });
  assert.equal(res.status, 1);
  assert.match(res.stderr, /自动初始化项目失败/);
  assert.match(res.stderr, /--developer/);
  assert.ok(!existsSync(join(project, ".pi")), "不得写入扩展文件");
});

test("-g 等价 --scope global：只写全局目录，不创建 .specrune", () => {
  const root = tempDir("specrune-pi-short-g-");
  const project = tempDir("specrune-pi-short-g-cwd-");
  const res = run(["install", "-g", "--dir", root], { cwd: project });
  assert.equal(res.status, 0, res.stderr);
  assertInstalled(root);
  assert.ok(!existsSync(join(project, ".specrune")), "global 安装不得创建项目核心");
});

test("-g 与 --scope 同时出现是用法错误", () => {
  assert.equal(run(["install", "-g", "--scope", "global"]).status, 2);
  assert.equal(run(["install", "--scope", "project", "-g"]).status, 2);
});

test("install 调 skills install 并记录落点；uninstall 调 skills remove", () => {
  const root = tempDir("specrune-pi-skills-");
  const log = join(root, "cli.log");
  const cli = fakeSkillsCli(root);
  const env = { SPECRUNE_BIN: cli, SPECRUNE_FAKE_CLI_LOG: log };

  const res = installGlobal(["--dir", root], { env });
  assert.equal(res.status, 0, res.stderr);
  const installCall = cliCalls(log).find((args) => args[0] === "skills" && args[1] === "install");
  assert.deepEqual(installCall, [
    "skills",
    "install",
    "--adapter",
    "pi",
    "--scope",
    "global",
    "--json",
  ]);
  const state = readJson(join(root, "specrune-install.json"));
  assert.equal(state.skills.scope, "global");
  assert.equal(state.skills.sharedRoot, "/fake/global/agents/skills");
  assert.equal(state.cli, "global");

  const un = run(["uninstall", "--dir", root], { env });
  assert.equal(un.status, 0, un.stderr);
  const removeCall = cliCalls(log).find((args) => args[0] === "skills" && args[1] === "remove");
  assert.deepEqual(removeCall, [
    "skills",
    "remove",
    "--adapter",
    "pi",
    "--scope",
    "global",
    "--json",
  ]);
});

test("project install 调 skills 时带 --dir；status 合并 CLI 与状态", () => {
  const project = projectDir("specrune-pi-skills-project-");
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
    "pi",
    "--scope",
    "project",
    "--dir",
    join(resolve(project)),
    "--json",
  ]);

  const status = run(["status", "--json", "--scope", "project", "--dir", project], {
    cwd: project,
    env,
  });
  assert.equal(status.status, 0, status.stderr);
  const payload = JSON.parse(status.stdout);
  assert.equal(payload.skills.source, "cli");
  assert.equal(payload.skills.scope, "project");
  assert.equal(payload.otherScope.scope, "global");
});

test("skills 失败时安装退出非 0 并给出重跑命令", () => {
  const root = tempDir("specrune-pi-skills-fail-");
  const log = join(root, "cli.log");
  const cli = fakeSkillsCli(root);
  const res = installGlobal(["--dir", root], {
    env: { SPECRUNE_BIN: cli, SPECRUNE_FAKE_CLI_LOG: log, SPECRUNE_FAKE_CLI_EXIT: "1" },
  });
  assert.equal(res.status, 1);
  assert.match(res.stderr, /技能安装失败/);
  assert.match(res.stderr, /重跑: specrune skills install/);
  assert.match(res.stderr, /安装未完成/);
  assert.ok(existsSync(join(root, "extensions", "specrune", "index.ts")));
});

test("skills 失败的重跑命令给含空格的路径加引号", () => {
  const root = tempDir("specrune-pi-rerun-");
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
  const root = tempDir("specrune-pi-legacy-state-");
  assert.equal(installGlobal(["--dir", root], { env: { SPECRUNE_BIN: "" } }).status, 0);
  const statePath = join(root, "specrune-install.json");
  const state = readJson(statePath);
  delete state.skills;
  delete state.cli;
  writeFileSync(statePath, `${JSON.stringify(state, null, 2)}\n`, "utf8");

  const res = run(["status", "--json", "--dir", root], {
    env: { SPECRUNE_BIN: join(root, "no-such-cli") },
  });
  assert.equal(res.status, 0, res.stderr);
  const payload = JSON.parse(res.stdout);
  assert.equal(payload.skills.source, "unknown");
  assert.equal(payload.cli, "unknown");
});

test("安装器把 SPECRUNE_BIN 指向的共享 CLI 注入扩展", () => {
  const root = tempDir("specrune-pi-inject-");
  const bin = fakeBinary();
  const res = installGlobal(["--dir", root], { env: { SPECRUNE_BIN: bin } });
  assert.equal(res.status, 0, res.stderr);

  const extension = readFileSync(join(root, "extensions", "specrune", "index.ts"), "utf8");
  assert.ok(
    extension.includes(`const BUNDLED_SPECRUNE = ${JSON.stringify(bin)};`),
    "扩展里的占位符应被替换成解析到的绝对路径",
  );
  assert.ok(!extension.includes("__SPECRUNE_BUNDLED_BIN__"), "注入后不应残留占位符");

  // 状态文件记录的是注入后内容的哈希：二次安装必须判为「未变」而不是被当成用户改动。
  const again = installGlobal(["--dir", root], { env: { SPECRUNE_BIN: bin } });
  assert.equal(again.status, 0, again.stderr);
  assert.match(again.stdout, new RegExp(`未变 ${expectedRels().length}`));
});

test("project 安装保留占位符，不写入本机绝对路径", () => {
  const project = projectDir("specrune-pi-project-bin-");
  const bin = fakeBinary();
  const res = run(["install", "--scope", "project", "--dir", project], {
    cwd: project,
    env: { SPECRUNE_BIN: bin },
  });
  assert.equal(res.status, 0, res.stderr);

  const extension = readFileSync(
    join(project, ".pi", "extensions", "specrune", "index.ts"),
    "utf8",
  );
  assert.ok(
    extension.includes('const BUNDLED_SPECRUNE = "__SPECRUNE_BUNDLED_BIN__";'),
    "项目级扩展必须保留占位符，运行时按状态 cliPath、项目依赖与 PATH 定位",
  );
  assert.ok(!extension.includes(bin), "项目级扩展不得写入安装机上的绝对路径");
  // 项目扩展随仓库提交：任何机器、任何安装来源都必须生成逐字相同的内容。
  assert.equal(extension, readFileSync(join(PKG_ROOT, "src", "extension.ts"), "utf8"));

  const state = readJson(join(project, ".specrune", ".state", "plugins", "pi.json"));
  assert.equal(
    state.cliPath,
    bin,
    "机器本地路径应记在 .specrune/.state，运行时由扩展读取",
  );
});

test("SPECRUNE_BIN 指向读不到的文件：安装继续，但告警回显该路径", () => {
  const root = tempDir("specrune-pi-broken-");
  const pkgDir = join(root, "node_modules", "specrune-pi");
  copyPackage(pkgDir);
  const cfg = join(root, "config");
  // 目录存在但不是可读文件：定位只验存在性，读版本会失败。这时不能假装没事
  // ——回显用户填的路径，他才看得出是 SPECRUNE_BIN 指错了。
  const broken = tempDir("specrune-pi-broken-bin-");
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
  const root = tempDir("specrune-pi-nobin-");
  // 复制到临时目录再跑：仓库源码若被本机 `npm i` 过，直接跑会有依赖可解析。
  const pkgDir = join(root, "node_modules", "specrune-pi");
  copyPackage(pkgDir);
  const cfg = join(root, "config");
  const emptyBin = tempDir("specrune-pi-empty-bin-");
  const res = installFrom(pkgDir, ["--scope", "global", "--dir", cfg], {
    env: { SPECRUNE_BIN: "", PATH: emptyBin },
  });
  assert.equal(res.status, 1, `缺 CLI 必须非零退出：${res.stdout}`);
  assert.match(res.stderr, /未找到可用的共享 CLI/);
  assert.match(res.stderr, /npm i -g specrune/);
  assert.ok(
    !existsSync(join(cfg, "extensions", "specrune", "index.ts")),
    "失败时不得写扩展文件",
  );
  assert.ok(!existsSync(join(cfg, "specrune-install.json")), "失败时不得写状态文件");
});

test("依赖树里的平台包不再被采用：注入机器上的共享 CLI", () => {
  const root = tempDir("specrune-pi-npmlayout-");
  // 复制出一个假的 npm 全局布局：node_modules/specrune-pi + 同层平台包。
  const pkgDir = join(root, "node_modules", "specrune-pi");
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
  const extension = readFileSync(join(cfg, "extensions", "specrune", "index.ts"), "utf8");
  assert.ok(
    extension.includes(`const BUNDLED_SPECRUNE = ${JSON.stringify(DEFAULT_CLI)};`),
    "应注入机器上的共享 CLI，而不是依赖树里的平台包",
  );
  assert.ok(!extension.includes(JSON.stringify(bin)), "依赖树里的平台包不得被注入");
  assert.ok(existsSync(bin), "依赖树里的文件必须原样不动");
});

test("嵌套依赖里的平台包同样不被采用：注入机器上的共享 CLI", () => {
  const root = tempDir("specrune-pi-nested-");
  const pkgDir = join(root, "node_modules", "specrune-pi");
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
  // node_modules 下；只从 specrune-pi 出发解析会漏掉这一档。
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

  const extension = readFileSync(join(cfg, "extensions", "specrune", "index.ts"), "utf8");
  assert.ok(
    extension.includes(`const BUNDLED_SPECRUNE = ${JSON.stringify(DEFAULT_CLI)};`),
    "嵌套布局同样不再被采用：一律注入机器上的共享 CLI",
  );
  assert.ok(!extension.includes(JSON.stringify(bin)), "嵌套的平台包不得被注入");
});

test("--dry-run 打印解析到的 CLI 路径但不写盘", () => {
  const root = tempDir("specrune-pi-dry-bin-");
  const bin = fakeBinary();
  const res = run(["install", "--dry-run", "--dir", root], { env: { SPECRUNE_BIN: bin } });
  assert.equal(res.status, 0, res.stderr);
  assert.ok(res.stdout.includes(`[dry-run] specrune CLI: ${bin}`), res.stdout);
  assert.ok(!existsSync(join(root, "extensions")), "dry-run 不应创建 extensions/");
  assert.ok(!existsSync(join(root, "settings.json")), "dry-run 不应创建 settings.json");
  assert.ok(!existsSync(join(root, "specrune-install.json")), "dry-run 不应写状态文件");
});

test("注入路径变化时按更新覆盖，不判成用户改动", () => {
  const root = tempDir("specrune-pi-reinject-");
  const first = fakeBinary();
  const second = fakeBinary();

  assert.equal(installGlobal(["--dir", root], { env: { SPECRUNE_BIN: first } }).status, 0);
  const res = installGlobal(["--dir", root], { env: { SPECRUNE_BIN: second } });
  assert.equal(res.status, 0, res.stderr);
  assert.doesNotMatch(res.stderr, /--force/, "注入路径变化是升级，不是用户改动");
  assert.match(res.stdout, /更新 1 /);
  assert.match(res.stdout, new RegExp(`未变 ${expectedRels().length - 1} `));

  const extension = readFileSync(join(root, "extensions", "specrune", "index.ts"), "utf8");
  assert.ok(extension.includes(`const BUNDLED_SPECRUNE = ${JSON.stringify(second)};`));
});

test("AUTO_UPDATE_COMMAND 放行孤儿清理命令的 uninstall 形状", () => {
  const source = readFileSync(join(PKG_ROOT, "src", "extension.ts"), "utf8");
  const literal = source.match(/const AUTO_UPDATE_COMMAND =\s*\n\s*\/(.+)\/;/);
  assert.ok(literal, "找不到 AUTO_UPDATE_COMMAND 字面量");
  const pattern = new RegExp(literal[1]);
  const root = "C:\\proj";
  assert.ok(pattern.test(`npx --yes specrune-pi@0.14.0 install --scope project --dir ${root}`));
  // 孤儿状态的清理命令来自 Go 侧 skipped.command，必须能进易变段（req:upgrade-contract#auto-update-visibility）。
  assert.ok(pattern.test(`npx --yes specrune-opencode@0.14.0 uninstall --scope project --dir ${root}`));
  assert.ok(!pattern.test(`npx --yes other@1.0.0 uninstall --scope project --dir ${root}`));
  assert.ok(!pattern.test(`rm -rf ${root}`));
});

test("extension.ts 的定位链包含占位注入与 npm 平台包回退", () => {
  const source = readFileSync(join(PKG_ROOT, "src", "extension.ts"), "utf8");
  assert.match(source, /const BUNDLED_SPECRUNE = "__SPECRUNE_BUNDLED_BIN__";/);
  assert.match(source, /"specrune-windows-x64"/);
  assert.match(source, /"specrune-linux-x64"/);

  // 只在 locateSpecruneBinary 的函数体里断言顺序：文件顶部的注释与 findOnPath
  // 定义会干扰全文 indexOf。
  const body = source.slice(
    source.indexOf("function locateSpecruneBinary"),
    source.indexOf("function cmdCommandLine"),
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
  // .cmd / .bat 只能经 cmd.exe 拉起：SPECRUNE_BIN 与注入档都要按扩展名判定。
  assert.match(source, /function isCmdShim\(command: string\): boolean/, "缺少 shim 判定 helper");
  assert.match(source, /\\\.\(\?:cmd\|bat\)\$\/i\.test\(command\)/, "shim 判定必须覆盖 .cmd 与 .bat");
  assert.match(body, /viaCmd: isCmdShim\(fromEnv\)/, "SPECRUNE_BIN 指向 .cmd 时必须走 cmd.exe");
  assert.match(body, /viaCmd: isCmdShim\(BUNDLED_SPECRUNE\)/, "注入路径为 shim 时也必须走 cmd.exe");
});

test("用法错误退出码为 2", () => {
  assert.equal(run(["bogus"]).status, 2);
  assert.equal(run(["install", "--scope", "nope"]).status, 2);
});

test("status 无状态时 installed=false", () => {
  const root = tempDir("specrune-pi-empty-");
  const res = run(["status", "--json", "--dir", root]);
  assert.equal(res.status, 0, res.stderr);
  const payload = JSON.parse(res.stdout);
  assert.equal(payload.installed, false);
  assert.deepEqual(payload.files, []);
});

test("包内缺 installer-core 时提示重装插件，而不是抛裸模块错误", () => {
  const root = tempDir("specrune-pi-broken-pkg-");
  // 不补 lib/installer-core.mjs：模拟被裁掉文件的破损插件包。
  const pkgDir = join(root, "node_modules", "specrune-pi");
  copyPackage(pkgDir);
  const res = spawnSync(process.execPath, [join(pkgDir, "bin", "specrune-pi.mjs"), "status"], {
    encoding: "utf8",
    cwd: root,
    env: { ...process.env, HOME: root, USERPROFILE: root, SPECRUNE_BIN: "" },
  });
  assert.equal(res.status, 1);
  assert.match(res.stderr, /插件包不完整/);
  assert.match(res.stderr, /请重新安装本插件/);
  // 包名必须钉在指南那句话里。只断言「stderr 含包名」是空转：`\n原始错误: Cannot find
  // module '<tmp>/node_modules/specrune-pi/lib/...'` 自带包名，指南写错也照样绿。
  assert.match(
    res.stderr,
    /请重新安装本插件（npx specrune-pi install；想把安装器常驻时用 npm i -g specrune-pi）/,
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
  const result = run(["install", "--scope", "global"], { home: tempDir("specrune-pi-npx-home-"), env: { npm_lifecycle_event: "npx" } });
  assert.equal(result.status, 0, result.stderr);
  assert.doesNotMatch(result.stderr, /npm i -g/, "经 npx 运行不再把自己落成 npm 全局");
  assert.equal(result.stderr.trimEnd().split("\n").pop(), "安装器经 npx 取用，未装进 npm 全局；之后：npx specrune-pi status | uninstall");
});
