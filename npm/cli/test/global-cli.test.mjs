// 共享 CLI 的定位与补装：resolveGlobalCli 的四个档位 + ensureGlobalCli 的四象限。
// 全程不碰真实宿主目录，也不调用真实 npm —— spawnSync 一律注入。
import test from "node:test";
import assert from "node:assert/strict";
import {
  chmodSync,
  existsSync,
  mkdirSync,
  mkdtempSync,
  readFileSync,
  realpathSync,
  rmSync,
  writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";

import {
  compareVersions,
  createInstaller,
  INSTALLER_CORE_VERSION,
  ensureGlobalCli,
  isPlaceholderVersion,
  resolveGlobalCli,
} from "../lib/installer-core.mjs";

function tempDir(t) {
  const dir = mkdtempSync(join(tmpdir(), "specrune-global-cli-"));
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

function cleanEnv(t, extra = {}) {
  const home = tempDir(t);
  return { PATH: "", HOME: home, USERPROFILE: home, DSH_HOME: "", SPECRUNE_BIN: "", ...extra };
}

function fakeSpawn(handlers = {}) {
  const calls = [];
  const spawn = (command, args, options = {}) => {
    calls.push({ command, args, options });
    const key = args.join(" ");
    // win32 的 cmd /d /s /c 包装会把整条命令行塞进最后一个参数，按子串再兜一次。
    const handler =
      handlers[key] ||
      handlers[args[0]] ||
      Object.entries(handlers).find(([name]) => name !== "default" && key.includes(name))?.[1] ||
      handlers.default;
    if (!handler) return { status: 1, stdout: "", stderr: "unhandled" };
    return handler({ command, args, options });
  };
  spawn.calls = calls;
  return spawn;
}

function makeCtx({
  env,
  spawnSync,
  tty = false,
  dryRun = false,
  version = "1.0.0",
  platform = "linux",
  arch = "x64",
}) {
  const stdout = [];
  const stderr = [];
  const warnings = [];
  const ctx = {
    adapter: { name: "fake", version },
    env,
    platform,
    arch,
    dryRun,
    warnings,
    stdout: { isTTY: tty, write: (text) => stdout.push(text) },
    stderr: { write: (text) => stderr.push(text) },
    warn: (message) => warnings.push(message),
    spawnSync,
  };
  return {
    ctx,
    stdout: () => stdout.join(""),
    stderr: () => stderr.join(""),
    warnCount: () => warnings.length,
    warnings: () => warnings.join("\n"),
  };
}

test("resolveGlobalCli：SPECRUNE_BIN 优先，.cmd 判为 viaCmd", (t) => {
  const bin = writeBin(t, tempDir(t), "specrune");
  assert.deepEqual(resolveGlobalCli({ env: { PATH: "", SPECRUNE_BIN: bin }, platform: "linux", arch: "x64" }), {
    path: bin,
    viaCmd: false,
    source: "env",
  });

  const cmdPath = writeBin(t, tempDir(t), "specrune.cmd", "@echo off\r\n");
  const cmd = resolveGlobalCli({
    env: { PATH: "", SPECRUNE_BIN: cmdPath },
    platform: "win32",
    arch: "x64",
  });
  assert.equal(cmd.source, "env");
  assert.equal(cmd.viaCmd, true);
});

test("resolveGlobalCli：SPECRUNE_BIN 指错时告警并继续找下一档", (t) => {
  const dir = tempDir(t);
  const bin = writeBin(t, dir, "specrune");
  const warnings = [];
  const found = resolveGlobalCli({
    env: { PATH: dir, SPECRUNE_BIN: join(tempDir(t), "missing", "specrune") },
    platform: "linux",
    arch: "x64",
    warn: (message) => warnings.push(message),
  });
  assert.equal(found.source, "path");
  assert.equal(found.path, bin);
  assert.match(warnings.join("\n"), /SPECRUNE_BIN 指向的路径不存在/);
});

test("resolveGlobalCli：PATH 档跳过目录，Windows 按 PATHEXT 展开", (t) => {
  const binDir = tempDir(t);
  const bin = writeBin(t, binDir, "specrune");
  const found = resolveGlobalCli({
    env: { PATH: `${binDir}${process.platform === "win32" ? ";" : ":"}/nonexistent`, SPECRUNE_BIN: "" },
    platform: "linux",
    arch: "x64",
    spawnSync: fakeSpawn(),
  });
  assert.deepEqual(found, { path: bin, viaCmd: false, source: "path" });

  // Windows：PATH 上只有 .cmd 时也要命中，且标成 viaCmd（调用方需 cmd /c 包装）。
  const winDir = tempDir(t);
  // 同名目录不是可执行文件：PATHEXT 展开时探到它要跳过，继续命中 .cmd。
  mkdirSync(join(winDir, "specrune"), { recursive: true });
  const cmdPath = writeBin(t, winDir, "specrune.cmd", "@echo off\r\n");
  const winFound = resolveGlobalCli({
    env: { PATH: winDir, PATHEXT: ".EXE;.cmd", SPECRUNE_BIN: "" },
    platform: "win32",
    arch: "x64",
    spawnSync: fakeSpawn(),
  });
  assert.deepEqual(winFound, { path: cmdPath, viaCmd: true, source: "path" });
});

test("resolveGlobalCli：npm root -g 档取平台包里的真二进制", (t) => {
  const root = tempDir(t);
  const bin = writeBin(t, join(root, "specrune-linux-x64", "bin"), "specrune");
  const spawnSync = fakeSpawn({ "root -g": () => ({ status: 0, stdout: `${root}\n`, stderr: "" }) });

  const found = resolveGlobalCli({
    env: cleanEnv(t),
    platform: "linux",
    arch: "x64",
    spawnSync,
  });
  assert.deepEqual(found, { path: bin, viaCmd: false, source: "npm-root" });
  assert.deepEqual(
    spawnSync.calls.map((call) => call.args),
    [["root", "-g"]],
  );
});

// npm i -g 默认把依赖嵌套在 <prefix>/node_modules/specrune/node_modules/ 下，不会
// 提升到 <npm root -g> 同级；只查提升布局会让"装成功了却探测不到"。
test("resolveGlobalCli：npm root -g 档认 npm i -g 的嵌套平台包", (t) => {
  // Node 模块解析使用物理路径，macOS 的临时目录可能经 /var 链接到 /private/var。
  const root = realpathSync(tempDir(t));
  const specruneDir = join(root, "specrune");
  mkdirSync(specruneDir, { recursive: true });
  writeFileSync(
    join(specruneDir, "package.json"),
    JSON.stringify({ name: "specrune", version: "0.11.0" }),
    "utf8",
  );
  const pkgDir = join(specruneDir, "node_modules", "specrune-linux-x64");
  mkdirSync(pkgDir, { recursive: true });
  writeFileSync(
    join(pkgDir, "package.json"),
    JSON.stringify({
      name: "specrune-linux-x64",
      version: "0.11.0",
      bin: { "specrune-native": "bin/specrune" },
    }),
    "utf8",
  );
  const bin = writeBin(t, join(pkgDir, "bin"), "specrune");
  const spawnSync = fakeSpawn({ "root -g": () => ({ status: 0, stdout: `${root}\n`, stderr: "" }) });

  const found = resolveGlobalCli({ env: cleanEnv(t), platform: "linux", arch: "x64", spawnSync });
  assert.deepEqual(found, { path: bin, viaCmd: false, source: "npm-root" });
});

// 未知 platform-arch 组合算不出包名：不能把空包名交给 join()，否则候选会塌成
// `<npm root>/bin/specrune`，一个碰巧存在的路径就会把 source 谎报成 npm-root。
test("resolveGlobalCli：算不出平台包名时跳过 npm root 档，不吃诱饵路径", (t) => {
  const root = tempDir(t);
  writeBin(t, join(root, "bin"), "specrune");
  const spawnSync = fakeSpawn({ "root -g": () => ({ status: 0, stdout: `${root}\n`, stderr: "" }) });

  for (const arch of ["x64", ""]) {
    const found = resolveGlobalCli({ env: cleanEnv(t), platform: "freebsd", arch, spawnSync });
    assert.equal(found, null, `freebsd/${arch || "(空 arch)"} 不该命中 npm root 档`);
  }
});

test("resolveGlobalCli：npm root -g 失败时静默跳过，继续找 legacy 档", (t) => {
  const home = tempDir(t);
  const bin = writeBin(t, join(home, "specrune", "bin"), "specrune");
  const spawnSync = fakeSpawn({ "root -g": () => ({ status: 1, stdout: "", stderr: "boom" }) });

  const found = resolveGlobalCli({
    env: { ...cleanEnv(t), DSH_HOME: home },
    platform: "linux",
    arch: "x64",
    spawnSync,
  });
  assert.deepEqual(found, { path: bin, viaCmd: false, source: "legacy" });
});

test("resolveGlobalCli：全空返回 null", (t) => {
  const spawnSync = fakeSpawn({ "root -g": () => ({ status: 0, stdout: "/nowhere\n", stderr: "" }) });
  assert.equal(
    resolveGlobalCli({ env: cleanEnv(t), platform: "linux", arch: "x64", spawnSync }),
    null,
  );
});

// 用例表照抄 Go 的 core/internal/specrune/manifestprune_test.go：空串 / 恰好
// "unknown"（大小写敏感）/ "-dev" 后缀。宽松一格就会让 git-describe 版本永不升级。
test("isPlaceholderVersion 与 Go 侧同语义", () => {
  for (const value of ["", "  ", "unknown", "-dev", "0.10.1-dev", "v1.0.0-dev"]) {
    assert.equal(isPlaceholderVersion(value), true, `${JSON.stringify(value)} 应是占位符`);
  }
  for (const value of ["UNKNOWN", "0.10.1", "v1.0.0", "1.0.0-rc.1", "0.10.1-dev.2", "v0.3.0-2-g4d09c2d"]) {
    assert.equal(isPlaceholderVersion(value), false, `${JSON.stringify(value)} 不该是占位符`);
  }
});

test("compareVersions 只比数字段，长度不同按 0 补齐", () => {
  assert.ok(compareVersions("1.2.3", "1.2.3") === 0);
  assert.ok(compareVersions("v1.10.0", "1.9.9") > 0);
  assert.ok(compareVersions("0.10.1", "0.10.2") < 0);
  assert.ok(compareVersions("1.0", "1.0.0") === 0);
  assert.ok(compareVersions("2", "10") < 0);
});

test("ensureGlobalCli：够新就直接用，不碰 npm", (t) => {
  const bin = writeBin(t, tempDir(t), "specrune");
  const spawnSync = fakeSpawn({ "--version": () => ({ status: 0, stdout: "1.5.0\n", stderr: "" }) });
  const h = makeCtx({ env: { ...cleanEnv(t), SPECRUNE_BIN: bin }, spawnSync });

  const found = ensureGlobalCli("1.0.0", h.ctx);
  assert.equal(found.path, bin);
  assert.deepEqual(
    spawnSync.calls.map((call) => call.args),
    [["--version"]],
  );
  assert.equal(h.warnCount(), 0);
});

test("ensureGlobalCli：仅将实际补装或升级交给宿主先检查，可以阻止 npm 写入", (t) => {
  const bin = writeBin(t, tempDir(t), "specrune");
  for (const current of [undefined, bin]) {
    const env = cleanEnv(t, { SPECRUNE_BIN: current });
    const spawnSync = fakeSpawn({ "--version": () => ({ status: 0, stdout: "0.9.0\n" }) });
    const { ctx } = makeCtx({ env, spawnSync, tty: true });
    const checked = [];
    ctx.beforeGlobalCliChange = (path) => {
      checked.push(path);
      throw Error("宿主拒绝");
    };
    assert.throws(() => ensureGlobalCli("1.0.0", ctx), /宿主拒绝/);
    assert.deepEqual(checked, [current]);
    assert.equal(spawnSync.calls.some(({ args }) => args[0] === "install"), false);
  }
  for (const [required, dryRun, CI] of [["0.9.0"], ["1.0.0", true], ["1.0.0", false, "1"]]) {
    const env = cleanEnv(t, { SPECRUNE_BIN: bin, CI });
    const spawnSync = fakeSpawn({ "--version": () => ({ status: 0, stdout: "0.9.0\n" }) });
    const { ctx } = makeCtx({ env, spawnSync, tty: true, dryRun });
    ctx.beforeGlobalCliChange = () => assert.fail("只读探测不应触发宿主检查");
    assert.equal(ensureGlobalCli(required, ctx).path, bin);
  }
});

test("ensureGlobalCli：已装更高版本不降级", (t) => {
  const bin = writeBin(t, tempDir(t), "specrune");
  const spawnSync = fakeSpawn({ "--version": () => ({ status: 0, stdout: "2.0.0\n", stderr: "" }) });
  const h = makeCtx({ env: { ...cleanEnv(t), SPECRUNE_BIN: bin }, spawnSync, tty: true });

  assert.equal(ensureGlobalCli("1.0.0", h.ctx).path, bin);
  assert.equal(spawnSync.calls.length, 1, "不得触发安装");
  assert.equal(h.warnCount(), 0);
});

test("ensureGlobalCli：过旧 + 非 TTY → 警告并继续用旧版", (t) => {
  const bin = writeBin(t, tempDir(t), "specrune");
  const spawnSync = fakeSpawn({ "--version": () => ({ status: 0, stdout: "0.9.0\n", stderr: "" }) });
  const h = makeCtx({ env: { ...cleanEnv(t), SPECRUNE_BIN: bin }, spawnSync, tty: false });

  assert.equal(ensureGlobalCli("1.0.0", h.ctx).path, bin);
  assert.match(h.warnings(), /低于本插件要求的 1\.0\.0/);
  assert.equal(spawnSync.calls.filter((call) => call.args[0] === "install").length, 0);
});

test("ensureGlobalCli：过旧 + TTY → 装同版本后重探到新版", (t) => {
  let installed = false;
  const bin = writeBin(t, tempDir(t), "specrune");
  const spawnSync = fakeSpawn({
    "--version": () => ({ status: 0, stdout: installed ? "1.0.0\n" : "0.9.0\n", stderr: "" }),
    install: () => {
      installed = true;
      return { status: 0, stdout: "", stderr: "" };
    },
  });
  const h = makeCtx({ env: { ...cleanEnv(t), SPECRUNE_BIN: bin }, spawnSync, tty: true });

  assert.equal(ensureGlobalCli("1.0.0", h.ctx).path, bin);
  assert.match(h.stdout(), /正在安装共享 CLI 1\.0\.0/);
  assert.match(h.stdout(), /已安装共享 CLI 1\.0\.0 → /);
  assert.equal(h.warnCount(), 0);
  const installs = spawnSync.calls.filter((call) => call.args[0] === "install");
  assert.equal(installs.length, 1);
  assert.deepEqual(installs[0].args, ["install", "-g", "specrune@1.0.0"]);
});

// 装完重探仍指向旧二进制（PATH/SPECRUNE_BIN 没变）时不许打"已安装"就收工。
test("ensureGlobalCli：装完仍指向旧版本 → 告警，不谎报安装成功", (t) => {
  const bin = writeBin(t, tempDir(t), "specrune");
  const spawnSync = fakeSpawn({
    "--version": () => ({ status: 0, stdout: "0.9.0\n", stderr: "" }),
    install: () => ({ status: 0, stdout: "", stderr: "" }),
  });
  const h = makeCtx({ env: { ...cleanEnv(t), SPECRUNE_BIN: bin }, spawnSync, tty: true });

  assert.equal(ensureGlobalCli("1.0.0", h.ctx).path, bin);
  assert.doesNotMatch(h.stdout(), /已安装共享 CLI/);
  assert.match(h.warnings(), /已装到 1\.0\.0，但 .* 指向的仍是 0\.9\.0/);
});

// CI 常设 CI=1：带伪终端（tmux / script / 某些 runner）也不能装全局包。
test("ensureGlobalCli：CI=1 + TTY → 不装，按非交互处理", (t) => {
  const bin = writeBin(t, tempDir(t), "specrune");
  const spawnSync = fakeSpawn({ "--version": () => ({ status: 0, stdout: "0.9.0\n", stderr: "" }) });
  const h = makeCtx({ env: { ...cleanEnv(t), SPECRUNE_BIN: bin, CI: "1" }, spawnSync, tty: true });

  assert.equal(ensureGlobalCli("1.0.0", h.ctx).path, bin);
  assert.equal(spawnSync.calls.filter((call) => call.args[0] === "install").length, 0);
  assert.match(h.warnings(), /当前是 CI 环境，不自动升级/);
});

test("ensureGlobalCli：过旧 + --dry-run → 只打印计划，不装", (t) => {
  const bin = writeBin(t, tempDir(t), "specrune");
  const spawnSync = fakeSpawn({ "--version": () => ({ status: 0, stdout: "0.9.0\n", stderr: "" }) });
  const h = makeCtx({ env: { ...cleanEnv(t), SPECRUNE_BIN: bin }, spawnSync, tty: true, dryRun: true });

  assert.equal(ensureGlobalCli("1.0.0", h.ctx).path, bin);
  assert.match(h.stdout(), /\[dry-run\] 将执行 npm i -g specrune@1\.0\.0/);
  assert.match(h.warnings(), /--dry-run 不自动升级/);
  assert.deepEqual(
    spawnSync.calls.map((call) => call.args),
    [["--version"]],
    "dry-run 只允许读版本，不许碰 npm",
  );
});

// Windows 上 Node 不能直接 spawn .cmd，必须经 cmd /d /s /c；这条路径是本机主要
// 开发平台的实际执行路径，不能只靠注入假平台就算覆盖。
test("ensureGlobalCli：win32 走 npm.cmd + cmd /d /s /c 包装", (t) => {
  const root = tempDir(t);
  const spawnSync = fakeSpawn({
    // win32 下 npm 被包进 cmd /d /s /c，参数被逐段加引号，只能按子串认。
    root: () => ({ status: 0, stdout: `${root}\n`, stderr: "" }),
    install: () => {
      writeBin(t, join(root, "specrune-windows-x64", "bin"), "specrune.exe");
      return { status: 0, stdout: "", stderr: "" };
    },
    "--version": () => ({ status: 0, stdout: "1.0.0\n", stderr: "" }),
  });
  // arch 显式钉住：测试里 fixture 写死 x64 目录名，不能让跑测试的机器（arm64
  // 的 Mac / windows-arm64）改变探测路径。
  const h = makeCtx({ env: cleanEnv(t), spawnSync, tty: true, platform: "win32", arch: "x64" });

  const found = ensureGlobalCli("1.0.0", h.ctx);
  assert.ok(found.path.endsWith(join("specrune-windows-x64", "bin", "specrune.exe")));
  const install = spawnSync.calls.find((call) => call.args.join(" ").includes("install"));
  assert.equal(install.command.toLowerCase(), "cmd.exe");
  assert.deepEqual(install.args.slice(0, 3), ["/d", "/s", "/c"]);
  // 整条命令行被再包一层引号（cmd /c ""..." ..." 的惯用形态）。
  assert.match(install.args[3], /""npm\.cmd" "install" "-g" "specrune@1\.0\.0""$/);
  assert.equal(install.options.windowsVerbatimArguments, true);
});

test("ensureGlobalCli：win32 把裸 npm.cmd 解析成绝对路径再进 cmd", (t) => {
  // cmd /s /c 下被引号包住的裸命令名不会展开成解析后的路径：%0 保持字面量，
  // npm.cmd 里的 %~dp0 退化成当前工作目录，于是它去 <cwd>\node_modules\npm 找
  // 本体并 MODULE_NOT_FOUND（Windows + Node 26 实测）。绝对路径才能保住 %~dp0。
  const root = tempDir(t);
  const binDir = tempDir(t);
  const npmCmd = writeBin(t, binDir, "npm.cmd", "@echo off\r\n");
  const spawnSync = fakeSpawn({
    // win32 下参数被逐段加引号，"root -g" 不再连续出现，只能按 "root" 认。
    root: () => ({ status: 0, stdout: `${root}\n`, stderr: "" }),
    install: () => {
      writeBin(t, join(root, "specrune-windows-x64", "bin"), "specrune.exe");
      return { status: 0, stdout: "", stderr: "" };
    },
    "--version": () => ({ status: 0, stdout: "1.0.0\n", stderr: "" }),
  });
  const h = makeCtx({
    env: cleanEnv(t, { PATH: binDir }),
    spawnSync,
    tty: true,
    platform: "win32",
    arch: "x64",
  });

  ensureGlobalCli("1.0.0", h.ctx);
  const install = spawnSync.calls.find((call) => call.args.join(" ").includes("install"));
  assert.ok(
    install.args[3].includes(`"${npmCmd}" "install"`),
    `应当用 npm.cmd 的绝对路径，实际：${install.args[3]}`,
  );
});

// npm 包装器会在 stdout 追加提示行；取最后一行就会拿到提示文本，探测静默失效。
test("resolveGlobalCli：npm root -g 追加提示行时仍取第一条绝对路径", (t) => {
  const root = tempDir(t);
  writeBin(t, join(root, "specrune-linux-x64", "bin"), "specrune");
  // 末行也是一条绝对路径（但那里没有 CLI）：取最后一行的实现会解析到它，
  // 然后静默探测失败。
  const decoy = join(tempDir(t), "decoy-root");
  const spawnSync = fakeSpawn({
    "root -g": () => ({
      status: 0,
      stdout: `npm warn unknown config\n${root}\n${decoy}\n`,
      stderr: "",
    }),
  });
  const h = makeCtx({ env: cleanEnv(t), spawnSync, platform: "linux", arch: "x64" });

  const found = resolveGlobalCli({ env: h.ctx.env, platform: "linux", arch: "x64", spawnSync });
  assert.equal(found.source, "npm-root");
  assert.ok(found.path.endsWith(join("specrune-linux-x64", "bin", "specrune")));
});

// Windows 上 npm 全局 shim 是 specrune.cmd：读它的 --version 也必须走 cmd /d /s /c，
// 否则 Node 18.20+/20.12+ 直接 spawn .cmd 会 EINVAL（表现为"读不出版本"→ 误判过旧）。
test("ensureGlobalCli：win32 下 PATH 档命中的 .cmd 也经 cmd 包装读版本", (t) => {
  const dir = tempDir(t);
  const cmdPath = join(dir, "specrune.cmd");
  writeFileSync(cmdPath, "@echo off\r\n");
  const spawnSync = fakeSpawn({
    "--version": () => ({ status: 0, stdout: "1.0.0\n", stderr: "" }),
  });
  // PATHEXT 与文件名同大小写：这里是 Linux 上的大小写敏感文件系统，win32 的
  // 大小写不敏感不是本用例要测的东西。
  const env = { ...cleanEnv(t), PATH: dir, PATHEXT: ".cmd" };
  const h = makeCtx({ env, spawnSync, platform: "win32", arch: "x64" });

  const options = { env, platform: "win32", arch: "x64", spawnSync };
  const found = resolveGlobalCli(options);
  assert.equal(found.source, "path");
  assert.equal(found.viaCmd, true);

  assert.equal(ensureGlobalCli("1.0.0", h.ctx).path, cmdPath);
  const probe = spawnSync.calls.at(-1);
  assert.equal(probe.command.toLowerCase(), "cmd.exe");
  assert.deepEqual(probe.args.slice(0, 3), ["/d", "/s", "/c"]);
  assert.equal(probe.options.windowsVerbatimArguments, true);
});

test("ensureGlobalCli：缺失 + TTY → 装上并重新探测到路径", (t) => {
  const root = tempDir(t);
  const spawnSync = fakeSpawn({
    "root -g": () => ({ status: 0, stdout: `${root}\n`, stderr: "" }),
    install: () => {
      writeBin(t, join(root, "specrune-linux-x64", "bin"), "specrune");
      return { status: 0, stdout: "", stderr: "" };
    },
    "--version": () => ({ status: 0, stdout: "1.0.0\n", stderr: "" }),
  });
  const h = makeCtx({ env: cleanEnv(t), spawnSync, tty: true, platform: "linux", arch: "x64" });

  const found = ensureGlobalCli("1.0.0", h.ctx);
  assert.equal(found.source, "npm-root");
  assert.ok(found.path.endsWith(join("specrune-linux-x64", "bin", "specrune")));
  assert.match(h.stdout(), /已安装共享 CLI 1\.0\.0 → /);
  assert.equal(h.warnCount(), 0, "全程无提问、无告警");
});

test("ensureGlobalCli：缺失 + 非 TTY → 失败并给出手打命令", (t) => {
  const spawnSync = fakeSpawn({ "root -g": () => ({ status: 0, stdout: "/nowhere\n", stderr: "" }) });
  const h = makeCtx({ env: cleanEnv(t), spawnSync, tty: false });

  assert.throws(() => ensureGlobalCli("1.0.0", h.ctx), /未找到可用的共享 CLI/);
  assert.throws(() => ensureGlobalCli("1.0.0", h.ctx), /npm i -g specrune@1\.0\.0/);
  assert.equal(spawnSync.calls.filter((call) => call.args[0] === "install").length, 0);
});

test("ensureGlobalCli：缺失 + --dry-run → 只打印计划并失败，不跑 npm", (t) => {
  const spawnSync = fakeSpawn({ "root -g": () => ({ status: 0, stdout: "/nowhere\n", stderr: "" }) });
  const h = makeCtx({ env: cleanEnv(t), spawnSync, tty: true, dryRun: true });

  assert.throws(() => ensureGlobalCli("1.0.0", h.ctx), /未找到可用的共享 CLI/);
  assert.match(h.stdout(), /\[dry-run\] 将执行 npm i -g specrune@1\.0\.0/);
  assert.deepEqual(
    spawnSync.calls.map((call) => call.args),
    [["root", "-g"]],
    "dry-run 只允许只读探测 npm root -g",
  );
  assert.equal(spawnSync.calls.filter((call) => call.args[0] === "install").length, 0);
});

test("ensureGlobalCli：占位版本不比较也不补装", (t) => {
  const spawnSync = fakeSpawn({ "root -g": () => ({ status: 0, stdout: "/nowhere\n", stderr: "" }) });
  const h = makeCtx({ env: cleanEnv(t), spawnSync, tty: true });

  assert.throws(() => ensureGlobalCli("0.10.1-dev", h.ctx), (error) => {
    assert.doesNotMatch(error.message, /npm i -g/);
    return true;
  });
  assert.equal(spawnSync.calls.filter((call) => call.args[0] === "install").length, 0);
});

test("ensureGlobalCli：占位版本不为已装 CLI 判旧", (t) => {
  const bin = writeBin(t, tempDir(t), "specrune");
  const spawnSync = fakeSpawn({ "--version": () => ({ status: 0, stdout: "unknown\n", stderr: "" }) });
  const h = makeCtx({ env: { ...cleanEnv(t), SPECRUNE_BIN: bin }, spawnSync, tty: true });

  assert.equal(ensureGlobalCli("0.10.1", h.ctx).path, bin);
  assert.equal(h.warnCount(), 0);
});

// git-describe 版本（v0.3.0-2-g4d09c2d）在 Go 侧算非占位符，要真的参与比较。
test("ensureGlobalCli：git-describe 版本参与比较，不因读不出而被当成占位符", (t) => {
  const bin = writeBin(t, tempDir(t), "specrune");
  const spawnSync = fakeSpawn({
    "--version": () => ({ status: 0, stdout: "v0.3.0-2-g4d09c2d\n", stderr: "" }),
  });
  const h = makeCtx({ env: { ...cleanEnv(t), SPECRUNE_BIN: bin }, spawnSync, tty: false });

  assert.equal(ensureGlobalCli("1.0.0", h.ctx).path, bin);
  assert.match(h.warnings(), /版本 0\.3\.0-2-g4d09c2d 低于本插件要求的 1\.0\.0/);
});

// 版本串会进 npm spec（Windows 上还过一层 cmd 引号），畸形版本必须在 npm 之前挡下。
test("ensureGlobalCli：adapter 版本不是 x.y.z 时拒绝拼 npm spec", (t) => {
  const bin = writeBin(t, tempDir(t), "specrune");
  const spawnSync = fakeSpawn({
    "--version": () => ({ status: 0, stdout: "0.9.0\n", stderr: "" }),
    install: () => ({ status: 0, stdout: "", stderr: "" }),
  });
  const h = makeCtx({ env: { ...cleanEnv(t), SPECRUNE_BIN: bin }, spawnSync, tty: true });

  for (const bad of ["1.0;rm -rf /", "1.0.0 && id", '1.0.0"x', "1.0.0\nnpm i -g evil", "$(whoami)"]) {
    assert.throws(() => ensureGlobalCli(bad, h.ctx), /无法拼成 npm 包名/, bad);
  }
  assert.equal(spawnSync.calls.filter((call) => call.args[0] === "install").length, 0);
});

test("ensureGlobalCli：--version 输出不是版本号时按占位符处理，不判旧也不装包", (t) => {
  const bin = writeBin(t, tempDir(t), "specrune");
  const spawnSync = fakeSpawn({
    "--version": () => ({ status: 0, stdout: '{"scope":"global"}\n', stderr: "" }),
  });
  const h = makeCtx({ env: { ...cleanEnv(t), SPECRUNE_BIN: bin }, spawnSync, tty: true });

  assert.equal(ensureGlobalCli("1.0.0", h.ctx).path, bin);
  assert.equal(h.warnCount(), 0, "读不出真实版本时不该告警说它旧");
  assert.equal(spawnSync.calls.filter((call) => call.args[0] === "install").length, 0);
});

test("ensureGlobalCli：EACCES 不重试，直接给权限提示", (t) => {
  const spawnSync = fakeSpawn({
    "root -g": () => ({ status: 0, stdout: "/nowhere\n", stderr: "" }),
    install: () => ({
      status: 1,
      stdout: "",
      stderr: "npm ERR! code EACCES\nnpm ERR! syscall mkdir\n",
    }),
  });
  const h = makeCtx({ env: cleanEnv(t), spawnSync, tty: true });

  assert.throws(() => ensureGlobalCli("1.0.0", h.ctx), /全局 npm 目录不可写/);
  assert.equal(spawnSync.calls.filter((call) => call.args[0] === "install").length, 1);
});

function fakeAdapter(root) {
  return {
    name: "fake",
    displayName: "specrune-fake",
    command: "specrune-fake",
    version: "1.0.0",
    protocol: 1,
    coreVersion: INSTALLER_CORE_VERSION,
    defaultScope: "global",
    resolveTargets(opts) {
      return {
        scope: "global",
        projectRoot: null,
        root,
        statePath: join(root, "specrune-install.json"),
      };
    },
    templateFiles() {
      return [{ rel: "plugin.txt", content: "plugin\n" }];
    },
  };
}

function wiredInstaller(t, adapter, overrides = {}) {
  const stdout = [];
  const stderr = [];
  const [spawnSync] = [overrides.spawnSync ?? fakeSpawn({})];
  const installer = createInstaller(adapter, {
    spawnSync,
    spawnSkills: () => ({
      status: 0,
      stdout: JSON.stringify({
        scope: "global",
        sharedRoot: "/skills",
        extraRoots: [],
        warnings: [],
      }),
      stderr: "",
    }),
    env: overrides.env,
    stdout: { write: (text) => (stdout.push(text), true) },
    stderr: { write: (text) => (stderr.push(text), true) },
    ...(overrides.locateBinary ? { locateBinary: overrides.locateBinary } : {}),
  });
  return { installer, spawnSync, stdout: () => stdout.join(""), stderr: () => stderr.join("") };
}

test("install：非交互且探测不到共享 CLI 时退出 1，不落盘文件", async (t) => {
  const root = tempDir(t);
  const adapter = fakeAdapter(join(root, "host"));
  const w = wiredInstaller(t, adapter, { env: cleanEnv(t) });

  const code = await w.installer.main(["install", "--scope", "global"]);
  assert.equal(code, 1);
  assert.match(w.stderr(), /未找到可用的共享 CLI/);
  assert.match(w.stderr(), /npm i -g specrune/);
  assert.ok(!existsSync(join(root, "host", "plugin.txt")), "拿不到 CLI 时不应落盘");
  assert.ok(!existsSync(join(root, "host", "specrune-install.json")));
});

test("install：显式接管定位时既不探测也不补装", async (t) => {
  const root = tempDir(t);
  const adapter = fakeAdapter(join(root, "host"));
  const w = wiredInstaller(t, adapter, {
    env: cleanEnv(t),
    locateBinary: () => "/explicit/specrune",
  });

  const code = await w.installer.main(["install", "--scope", "global"]);
  assert.equal(code, 0, w.stderr());
  assert.equal(w.spawnSync.calls.length, 0, "接管定位后不该再 spawn npm 或 CLI");
  assert.ok(existsSync(join(root, "host", "plugin.txt")));
  assert.equal(
    JSON.parse(readFileSync(join(root, "host", "specrune-install.json"), "utf8")).cli,
    "global",
  );
});
