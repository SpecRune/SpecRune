// npx 运行识别：isNpxRun 的三个信号、ensureGlobalPackage 的各种结果（调用方是启动器，
// 落的是 specrune CLI）、install() 成功尾巴——宿主安装器经 npx 运行不再落全局，
// 只在 stderr 留一行事后提示。全程不调用真实 npm —— spawnSync 一律注入。
import test from "node:test";
import assert from "node:assert/strict";
import {
  chmodSync,
  mkdirSync,
  mkdtempSync,
  rmSync,
  writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { delimiter, join } from "node:path";
import { pathToFileURL } from "node:url";

import { createInstaller, ensureGlobalPackage, isNpxRun } from "../lib/installer-core.mjs";

function tempDir(t) {
  const dir = mkdtempSync(join(tmpdir(), "specrune-npx-bootstrap-"));
  t.after(() => rmSync(dir, { recursive: true, force: true }));
  return dir;
}

function writeBin(t, dir, name, body = "#!/bin/sh\nexit 0\n") {
  mkdirSync(dir, { recursive: true });
  const file = join(dir, name);
  writeFileSync(file, body, "utf8");
  if (process.platform !== "win32") chmodSync(file, 0o755);
  return file;
}

function writePackage(dir, name, version) {
  mkdirSync(dir, { recursive: true });
  writeFileSync(join(dir, "package.json"), JSON.stringify({ name, version }), "utf8");
}

function fakeSpawn(handlers = {}) {
  const calls = [];
  const spawn = (command, args, options = {}) => {
    calls.push({ command, args, options });
    const key = args.join(" ");
    const handler = handlers[key] || handlers[args[0]] || handlers.default;
    if (!handler) return { status: 1, stdout: "", stderr: "unhandled" };
    return handler({ command, args, options });
  };
  spawn.calls = calls;
  return spawn;
}

const installCalls = (spawnSync) => spawnSync.calls.filter((call) => call.args[0] === "install");

function makeCtx({ env, spawnSync, tty = false, dryRun = false, platform = "linux" } = {}) {
  const stdout = [];
  const stderr = [];
  const ctx = {
    env,
    platform,
    arch: "x64",
    dryRun,
    warnings: [],
    stdout: { isTTY: tty, write: (text) => (stdout.push(text), true) },
    stderr: { write: (text) => (stderr.push(text), true) },
    warn: (message) => ctx.warnings.push(message),
    spawnSync,
  };
  return { ctx, stdout: () => stdout.join(""), stderr: () => stderr.join("") };
}

const PLUGIN = { name: "specrune-pi", version: "1.2.3", bin: "specrune-pi" };

test("isNpxRun：npm_lifecycle_event / npm_command / _npx 路径段，任一命中即 npx", () => {
  assert.equal(isNpxRun({ env: { npm_lifecycle_event: "npx" } }), true);
  assert.equal(isNpxRun({ env: { npm_lifecycle_event: " npx " } }), true, "首尾空白不算不同事件");
  assert.equal(isNpxRun({ env: { npm_command: "exec" } }), true);

  const cache = join(tmpdir(), "_npx", "beef7ea66303525d", "node_modules", "specrune", "bin", "specrune.js");
  assert.equal(isNpxRun({ env: {}, moduleUrl: pathToFileURL(cache).href }), true, "file URL");
  assert.equal(isNpxRun({ env: {}, moduleUrl: cache }), true, "普通路径也认");
  assert.equal(
    isNpxRun({ env: {}, moduleUrl: pathToFileURL(join(tmpdir(), "_NPX", "h", "x.js")).href }),
    true,
    "目录段大小写不敏感，与 Go 的 IsNpxTempPath 同判据",
  );
});

test("isNpxRun：全局安装、项目 node_modules 与同前缀目录都不算 npx", () => {
  const global = join(tmpdir(), "node_modules", "specrune", "bin", "specrune.js");
  assert.equal(isNpxRun({ env: {}, moduleUrl: pathToFileURL(global).href }), false);
  assert.equal(isNpxRun({ env: {}, moduleUrl: pathToFileURL(join(tmpdir(), "my_npx_cache", "x.js")).href }), false);
  assert.equal(
    isNpxRun({ env: { npm_lifecycle_event: "run-script", npm_command: "run-script" }, moduleUrl: pathToFileURL(global).href }),
    false,
  );
  assert.equal(isNpxRun({ env: {} }), false);
});

test("ensureGlobalPackage：PATH 上已有同版本 → present，不碰 npm", (t) => {
  const dir = tempDir(t);
  const bin = writeBin(t, dir, "specrune");
  const spawnSync = fakeSpawn({ "--version": () => ({ status: 0, stdout: "1.2.3\n", stderr: "" }) });
  const h = makeCtx({ env: { PATH: dir }, spawnSync, tty: true });

  const result = ensureGlobalPackage(
    { name: "specrune", version: "1.2.3", bin: "specrune", probeVersion: true },
    h.ctx,
  );
  assert.equal(result.status, "present");
  assert.equal(result.path, bin);
  assert.equal(result.message, "");
  assert.deepEqual(
    spawnSync.calls.map((call) => call.args),
    [["--version"]],
    "只读一次版本，不跑 npm root -g，更不装",
  );
});

test("ensureGlobalPackage：npm 全局目录下已有同版本包 → present（读 package.json）", (t) => {
  const root = tempDir(t);
  writePackage(join(root, "specrune-pi"), "specrune-pi", "1.2.3");
  const spawnSync = fakeSpawn({ "root -g": () => ({ status: 0, stdout: `${root}\n`, stderr: "" }) });
  const h = makeCtx({ env: { PATH: "" }, spawnSync, tty: true });

  const result = ensureGlobalPackage(PLUGIN, h.ctx);
  assert.equal(result.status, "present");
  assert.equal(result.path, join(root, "specrune-pi"));
  assert.deepEqual(
    spawnSync.calls.map((call) => call.args),
    [["root", "-g"]],
  );
});

test("ensureGlobalPackage：PATH 上的副本读不出版本 → 按已存在处理，不装", (t) => {
  const dir = tempDir(t);
  const bin = writeBin(t, dir, "specrune-pi");
  const spawnSync = fakeSpawn({});
  const h = makeCtx({ env: { PATH: dir }, spawnSync, tty: true });

  const result = ensureGlobalPackage(PLUGIN, h.ctx);
  assert.equal(result.status, "present");
  assert.equal(result.path, bin);
  assert.equal(spawnSync.calls.length, 0, "插件 shim 不支持 --version（B 之前），不得拿它探测");
});

test("ensureGlobalPackage：binEnv 指的那份存在即认，排在 PATH 与 npm root -g 之前", (t) => {
  const dir = tempDir(t);
  const bin = writeBin(t, dir, "specrune");
  const spawnSync = fakeSpawn({
    "--version": () => {
      throw new Error("SPECRUNE_BIN 指的那份不探测");
    },
  });
  const h = makeCtx({ env: { PATH: "", SPECRUNE_BIN: bin }, spawnSync, tty: true });

  const result = ensureGlobalPackage(
    { name: "specrune", version: "1.2.3", bin: "specrune", probeVersion: true, binEnv: "SPECRUNE_BIN" },
    h.ctx,
  );
  assert.equal(result.status, "present", "版本读不出按已存在：不因为 SPECRUNE_BIN 那份旧就越过它再装");
  assert.equal(result.path, bin);
  assert.deepEqual(spawnSync.calls, [], "不探测版本、不查 npm root -g、不装");
});

test("ensureGlobalPackage：binEnv 指的路径不存在 → 跳过它照常往下找", (t) => {
  const root = tempDir(t);
  const spawnSync = fakeSpawn({ "root -g": () => ({ status: 0, stdout: `${root}\n`, stderr: "" }) });
  const h = makeCtx({
    env: { PATH: "", SPECRUNE_BIN: join(root, "nope", "specrune") },
    spawnSync,
    tty: false,
  });

  const result = ensureGlobalPackage(
    { name: "specrune", version: "1.2.3", bin: "specrune", probeVersion: true, binEnv: "SPECRUNE_BIN" },
    h.ctx,
  );
  assert.equal(result.status, "hinted");
  assert.deepEqual(spawnSync.calls.map((call) => call.args), [["root", "-g"]]);
});

test("ensureGlobalPackage：缺失 + TTY → npm i -g <name>@<version>，装完复探到才算 installed", (t) => {
  const root = tempDir(t);
  const spawnSync = fakeSpawn({
    "root -g": () => ({ status: 0, stdout: `${root}\n`, stderr: "" }),
    install: () => {
      writePackage(join(root, "specrune-pi"), "specrune-pi", "1.2.3");
      return { status: 0, stdout: "", stderr: "" };
    },
  });
  const h = makeCtx({ env: { PATH: "" }, spawnSync, tty: true });

  const result = ensureGlobalPackage(PLUGIN, h.ctx);
  assert.equal(result.status, "installed");
  assert.equal(result.path, join(root, "specrune-pi"));
  assert.match(result.message, /已全局安装 specrune-pi@1\.2\.3 到 /);
  assert.match(result.message, /npm 全局 bin 目录不在 PATH 里，加进 PATH 后运行 specrune-pi/);
  assert.deepEqual(installCalls(spawnSync).map((call) => [call.command, call.args]), [
    ["npm", ["install", "-g", "specrune-pi@1.2.3"]],
  ]);
  assert.equal(h.stdout(), "", "进度行与结果都不进 stdout：--json 的 stdout 必须是纯 JSON");
  assert.match(h.stderr(), /正在安装 specrune-pi@1\.2\.3/);
});

test("ensureGlobalPackage：PATH 上版本更旧 + TTY → 装上后复探到新版本", (t) => {
  const dir = tempDir(t);
  const bin = writeBin(t, dir, "specrune");
  let current = "1.2.2";
  const spawnSync = fakeSpawn({
    "--version": () => ({ status: 0, stdout: `${current}\n`, stderr: "" }),
    install: () => {
      current = "1.2.3";
      return { status: 0, stdout: "", stderr: "" };
    },
  });
  const h = makeCtx({ env: { PATH: dir }, spawnSync, tty: true });

  const result = ensureGlobalPackage(
    { name: "specrune", version: "1.2.3", bin: "specrune", probeVersion: true },
    h.ctx,
  );
  assert.equal(result.status, "installed");
  assert.equal(result.path, bin);
  assert.match(result.message, /已全局安装 specrune@1\.2\.3/);
  assert.equal(installCalls(spawnSync).length, 1);
});

test("ensureGlobalPackage：装完 PATH 仍指向旧版本 → installed 但说明现状，不谎报", (t) => {
  const dir = tempDir(t);
  writeBin(t, dir, "specrune");
  const spawnSync = fakeSpawn({
    "--version": () => ({ status: 0, stdout: "1.2.2\n", stderr: "" }),
    install: () => ({ status: 0, stdout: "", stderr: "" }),
  });
  const h = makeCtx({ env: { PATH: dir }, spawnSync, tty: true });

  const result = ensureGlobalPackage(
    { name: "specrune", version: "1.2.3", bin: "specrune", probeVersion: true },
    h.ctx,
  );
  assert.equal(result.status, "installed");
  assert.match(result.message, /PATH 上的 specrune 仍是 1\.2\.2/);
});

test("ensureGlobalPackage：npm 返回 0 但仍找不到 → failed", (t) => {
  const root = tempDir(t);
  const spawnSync = fakeSpawn({
    "root -g": () => ({ status: 0, stdout: `${root}\n`, stderr: "" }),
    install: () => ({ status: 0, stdout: "", stderr: "" }),
  });
  const h = makeCtx({ env: { PATH: "" }, spawnSync, tty: true });

  const result = ensureGlobalPackage(PLUGIN, h.ctx);
  assert.equal(result.status, "failed");
  assert.match(result.message, /npm i -g specrune-pi@1\.2\.3/);
  assert.match(result.message, /仍找不到 specrune-pi/);
});

test("ensureGlobalPackage：无 TTY / CI=1 / --dry-run 三种非交互都只提示", (t) => {
  const root = tempDir(t);
  const spawnSync = fakeSpawn({ "root -g": () => ({ status: 0, stdout: `${root}\n`, stderr: "" }) });
  const cases = [
    ["无 TTY", { env: { PATH: "" }, spawnSync, tty: false }],
    ["CI=1", { env: { PATH: "", CI: "1" }, spawnSync, tty: true }],
    ["--dry-run", { env: { PATH: "" }, spawnSync, tty: true, dryRun: true }],
  ];
  for (const [label, options] of cases) {
    const h = makeCtx(options);
    const result = ensureGlobalPackage(PLUGIN, h.ctx);
    assert.equal(result.status, "hinted", label);
    assert.match(result.message, /npm i -g specrune-pi@1\.2\.3/, label);
  }
  assert.equal(installCalls(spawnSync).length, 0);
});

test("ensureGlobalPackage：PATH 上版本更旧 + 非 TTY → 提示里点出旧版本，不装", (t) => {
  const dir = tempDir(t);
  writeBin(t, dir, "specrune");
  const spawnSync = fakeSpawn({ "--version": () => ({ status: 0, stdout: "1.2.2\n", stderr: "" }) });
  const h = makeCtx({ env: { PATH: dir }, spawnSync, tty: false });

  const result = ensureGlobalPackage(
    { name: "specrune", version: "1.2.3", bin: "specrune", probeVersion: true },
    h.ctx,
  );
  assert.equal(result.status, "hinted");
  assert.match(result.message, /机器上的 specrune 是 1\.2\.2（PATH），旧于本次运行的 1\.2\.3/);
  assert.match(result.message, /npm i -g specrune@1\.2\.3/);
  assert.equal(installCalls(spawnSync).length, 0);
});

test("ensureGlobalPackage：npm 非零退出 → failed，带权限提示，不抛", (t) => {
  const root = tempDir(t);
  const spawnSync = fakeSpawn({
    "root -g": () => ({ status: 0, stdout: `${root}\n`, stderr: "" }),
    install: () => ({ status: 1, stdout: "", stderr: "npm ERR! code EACCES\nnpm ERR! syscall mkdir\n" }),
  });
  const h = makeCtx({ env: { PATH: "" }, spawnSync, tty: true });

  const result = ensureGlobalPackage(PLUGIN, h.ctx);
  assert.equal(result.status, "failed");
  assert.match(result.message, /npm i -g specrune-pi@1\.2\.3/);
  assert.match(result.message, /全局 npm 目录不可写/);
  assert.equal(installCalls(spawnSync).length, 1);
});

test("ensureGlobalPackage：PATH 上命中 _npx 缓存里的 shim 不算已安装", (t) => {
  const base = tempDir(t);
  const npxBin = join(base, "_npx", "122d612938302af1", "node_modules", ".bin");
  writeBin(t, npxBin, "specrune-pi");

  const hinted = makeCtx({ env: { PATH: npxBin }, spawnSync: fakeSpawn({ "root -g": () => ({ status: 0, stdout: `${join(base, "global")}\n`, stderr: "" }) }) });
  assert.equal(ensureGlobalPackage(PLUGIN, hinted.ctx).status, "hinted", "npx 自己前置的 .bin 不能当成稳定副本");

  // npx 条目在前、稳定副本在后：跳过前者，认后者。
  const stable = join(base, "stable-bin");
  const stableBin = writeBin(t, stable, "specrune-pi");
  const present = makeCtx({ env: { PATH: `${npxBin}${delimiter}${stable}` }, spawnSync: fakeSpawn({}) });
  const result = ensureGlobalPackage(PLUGIN, present.ctx);
  assert.equal(result.status, "present");
  assert.equal(result.path, stableBin);
});

test("ensureGlobalPackage：win32 的 .cmd shim 同样跳过 _npx 条目", (t) => {
  const base = tempDir(t);
  const npxBin = join(base, "_npx", "h", "node_modules", ".bin");
  writeBin(t, npxBin, "specrune-pi.cmd", "@echo off\r\n");
  const h = makeCtx({
    env: { PATH: npxBin },
    spawnSync: fakeSpawn({ "root -g": () => ({ status: 0, stdout: `${join(base, "global")}\n`, stderr: "" }) }),
    platform: "win32",
  });
  assert.equal(ensureGlobalPackage(PLUGIN, h.ctx).status, "hinted");
});

test("ensureGlobalPackage：占位版本或畸形版本（含未 stage 的 0.0.0 与本地试打包的 0.0.0-test）→ skipped，不跑 npm、不抛", (t) => {
  const spawnSync = fakeSpawn({ "root -g": () => ({ status: 0, stdout: "/nowhere\n", stderr: "" }) });
  for (const version of ["0.0.0-dev", "0.0.0", "0.0.0-test", "", "unknown", "1.0;rm -rf /"]) {
    const h = makeCtx({ env: { PATH: "" }, spawnSync, tty: true });
    const result = ensureGlobalPackage({ ...PLUGIN, version }, h.ctx);
    assert.equal(result.status, "skipped", version);
    assert.match(result.message, /npm i -g specrune-pi/, version);
  }
  assert.equal(spawnSync.calls.length, 0);
});

test("ensureGlobalPackage：裸调用（没有 stdout/stderr 的 ctx）不抛", () => {
  const result = ensureGlobalPackage(PLUGIN, { env: { PATH: "" }, spawnSync: () => ({ status: 1, stdout: "", stderr: "" }) });
  assert.equal(result.status, "hinted");
});

function fakeAdapter(root, extra = {}) {
  return {
    name: "fake",
    displayName: "specrune-fake",
    command: "specrune-fake",
    packageName: "specrune-fake",
    version: "9.9.9",
    protocol: 1,
    coreVersion: 1,
    defaultScope: "global",
    resolveTargets() {
      return { scope: "global", projectRoot: null, root, statePath: join(root, "specrune-install.json") };
    },
    templateFiles() {
      return [{ rel: "plugin.txt", content: "plugin\n" }];
    },
    ...extra,
  };
}

function skillsOk() {
  return {
    status: 0,
    stdout: JSON.stringify({ scope: "global", sharedRoot: "/skills", extraRoots: [], warnings: [] }),
    stderr: "",
  };
}

function npxInstaller(t, { tty = false, withoutPackageName = false } = {}) {
  const root = tempDir(t);
  const npmRoot = tempDir(t);
  const stdout = [];
  const stderr = [];
  const spawnSync = fakeSpawn({
    "root -g": () => ({ status: 0, stdout: `${npmRoot}\n`, stderr: "" }),
    install: () => {
      writePackage(join(npmRoot, "specrune-fake"), "specrune-fake", "9.9.9");
      return { status: 0, stdout: "", stderr: "" };
    },
  });
  // env 是 overrides.env 的同一个对象：测试原地增删 npx 信号，不必重建安装器。
  const env = { PATH: "" };
  const installer = createInstaller(fakeAdapter(root, withoutPackageName ? { packageName: undefined } : {}), {
    locateBinary: () => "/bin/specrune",
    spawnSkills: () => skillsOk(),
    spawnSync,
    // 钉死平台：win32 下 npm.cmd 要经 cmd.exe，那是 spawnCapture 自己的事，不是这里测的。
    platform: "linux",
    env,
    stdout: { isTTY: tty, write: (text) => (stdout.push(text), true) },
    stderr: { write: (text) => (stderr.push(text), true) },
  });
  return {
    installer,
    spawnSync,
    stdout: () => stdout.join(""),
    stderr: () => stderr.join(""),
    env,
  };
}

const NPX_NOTICE = "安装器经 npx 取用，未装进 npm 全局；之后：npx specrune-fake status | uninstall";

const lastLine = (text) => text.trimEnd().split("\n").pop();

test("install：经 npx 运行成功后不落 npm 全局，stderr 末尾提示事后取用方式", async (t) => {
  const h = npxInstaller(t, { tty: true });
  h.env.npm_lifecycle_event = "npx";
  const code = await h.installer.main(["install", "--scope", "global"]);
  assert.equal(code, 0);
  assert.equal(installCalls(h.spawnSync).length, 0, "交互终端里也不再 npm i -g 自己");
  assert.equal(lastLine(h.stderr()), NPX_NOTICE);
  assert.ok(!h.stdout().includes(NPX_NOTICE), "提示只进 stderr，stdout 留给安装结果");
});

test("install：经 npx 运行、非交互 → 同样不落全局，提示不变", async (t) => {
  const h = npxInstaller(t, { tty: false });
  h.env.npm_lifecycle_event = "npx";
  const code = await h.installer.main(["install", "--scope", "global"]);
  assert.equal(code, 0);
  assert.equal(installCalls(h.spawnSync).length, 0);
  assert.equal(lastLine(h.stderr()), NPX_NOTICE);
});

test("install：--dry-run 经 npx 运行 → 不碰 npm，提示照给", async (t) => {
  const h = npxInstaller(t, { tty: true });
  h.env.npm_lifecycle_event = "npx";
  const code = await h.installer.main(["install", "--scope", "global", "--dry-run"]);
  assert.equal(code, 0);
  assert.equal(installCalls(h.spawnSync).length, 0);
  assert.equal(lastLine(h.stderr()), NPX_NOTICE);
});

test("install：不是 npx 运行时完全不碰 npm，也不提示", async (t) => {
  const h = npxInstaller(t, { tty: true });
  const code = await h.installer.main(["install", "--scope", "global"]);
  assert.equal(code, 0);
  assert.equal(h.spawnSync.calls.length, 0);
  assert.equal(h.stderr(), "");
});

test("install：适配器没声明 packageName 时，经 npx 运行也不提示、不碰 npm", async (t) => {
  const h = npxInstaller(t, { tty: true, withoutPackageName: true });
  h.env.npm_lifecycle_event = "npx";
  const code = await h.installer.main(["install", "--scope", "global"]);
  assert.equal(code, 0);
  assert.equal(h.spawnSync.calls.length, 0, `不应碰 npm：\n${h.stderr()}`);
  assert.equal(h.stderr(), "");
});
