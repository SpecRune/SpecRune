"use strict";

const fs = require("node:fs");
const os = require("node:os");
const path = require("node:path");
const { pathToFileURL } = require("node:url");
const { spawn } = require("node:child_process");

// 平台映射表：npm 打包（stage.mjs）与启动器共用，避免两处各自维护而漂移。
// 键是 Node 的 `${process.platform}-${process.arch}`，goos/goarch 只给打包侧用。
const TARGETS = {
  "linux-x64": {
    package: "specrune-linux-x64",
    os: "linux",
    cpu: "x64",
    goos: "linux",
    goarch: "amd64",
    binary: "bin/specrune",
  },
  "linux-arm64": {
    package: "specrune-linux-arm64",
    os: "linux",
    cpu: "arm64",
    goos: "linux",
    goarch: "arm64",
    binary: "bin/specrune",
  },
  "darwin-x64": {
    package: "specrune-darwin-x64",
    os: "darwin",
    cpu: "x64",
    goos: "darwin",
    goarch: "amd64",
    binary: "bin/specrune",
  },
  "darwin-arm64": {
    package: "specrune-darwin-arm64",
    os: "darwin",
    cpu: "arm64",
    goos: "darwin",
    goarch: "arm64",
    binary: "bin/specrune",
  },
  // 包名用 windows 而不是 win32：npm 会把新包名里的 `win32` 判成垃圾名并回 403
  // "Package name triggered spam detection"（同 git-cliff 等包的遭遇）。`os` 字段
  // 反过来必须是 Node 的平台名 win32，两者不是一回事，别顺手统一。
  "win32-x64": {
    package: "specrune-windows-x64",
    os: "win32",
    cpu: "x64",
    goos: "windows",
    goarch: "amd64",
    binary: "bin/specrune.exe",
  },
  "win32-arm64": {
    package: "specrune-windows-arm64",
    os: "win32",
    cpu: "arm64",
    goos: "windows",
    goarch: "arm64",
    binary: "bin/specrune.exe",
  },
};

// 子进程退出时要原样复现的信号。stdio 已继承，前台终端里子进程本身也会收到这些信号；
// 父进程转发是为了覆盖「信号只发给启动器」的场景（例如 CI 只 kill 最外层 PID）。
const FORWARDED_SIGNALS = ["SIGINT", "SIGTERM", "SIGHUP"];

// 只读入口与无参数（打印帮助）不做 npx 引导：看一眼版本不该顺手装全局包。
const INFO_ONLY_ARGS = new Set(["version", "-v", "--version", "help", "--help", "-h"]);

// 稳定副本先认 SPECRUNE_BIN 指的那份（与规范 §launcher-contract、resolveGlobalCli 同序）。
const BIN_ENV = "SPECRUNE_BIN";

// 启动器把 npx 引导的结果传给二进制：init 据此决定要不要再提示一次先全局安装。
const NPX_BOOTSTRAP_ENV = "SPECRUNE_NPX_BOOTSTRAP";

// boolFlag 的真值写法表，与 Go 端 parseArgs 同一语法
// 只认整串 `--dry-run` 会漏掉 `task archive --dry-run=true`——用户说了只看计划，
// 启动器却顺手写了全局。
const FLAG_TRUTHY = new Set(["true", "yes", "1", "on"]);

function wantsDryRun(argv) {
  for (const arg of argv) {
    if (arg === "--") return false;
    if (arg === "--dry-run" || arg === "-dry-run") return true;
    const match = /^--?dry-run=(.*)$/.exec(arg);
    if (match && FLAG_TRUTHY.has(match[1].toLowerCase())) return true;
  }
  return false;
}

// cmdGoal 只接受带单个 ref 的写操作。按此形态引导，让 Go 自行解析各式帮助和用法错误。
function wantsGoalBootstrap(argv) {
  if (!["pin", "finish", "archive", "release", "recover"].includes(argv[1])) return false;
  if (argv.length === 3) return /^-+ref=./.test(argv[2]);
  return argv.length === 4 && /^-+ref$/.test(argv[2]) && !argv[3].startsWith("-");
}

function fail(message, stderr = process.stderr) {
  stderr.write(`specrune: ${message}\n`);
  process.exitCode = 1;
}

function supportedTargets() {
  return Object.keys(TARGETS).join("、");
}

function resolveTarget(platform = process.platform, arch = process.arch) {
  return TARGETS[`${platform}-${arch}`] ?? null;
}

function resolvePackageJson(packageName, fromDir) {
  return require.resolve(`${packageName}/package.json`, { paths: [fromDir] });
}

function injectLauncherEnv(env) {
  return { ...env, SPECRUNE_LAUNCHER: "npm" };
}

function describeMissingPackage(target, version) {
  return [
    `未找到当前平台的 npm 包 ${target.package}（${target.os}-${target.cpu}）。`,
    "",
    "可能原因与处置：",
    `  1. 安装时省略了可选依赖（--omit=optional / --ignore-optional / pnpm 的 --no-optional）：`,
    `     npm i -g specrune@${version}`,
    "  2. 包管理器或镜像跳过了可选依赖：换回官方 registry 后重新安装",
    "  3. 该平台暂无预编译包：从 https://github.com/SpecRune/SpecRune/releases 下载独立二进制",
  ].join("\n");
}

function describeVersionMismatch(target, launcherVersion, packageVersion) {
  return [
    "平台包版本与启动器不一致。",
    `  启动器 specrune：${launcherVersion}`,
    `  平台包 ${target.package}：${packageVersion}`,
    "",
    "处置：npm i -g specrune@latest 重装；若仍不一致，删除全局 node_modules 下的 specrune-* 目录后重装。",
  ].join("\n");
}

function ensureExecutable(binPath) {
  if (process.platform === "win32") return;
  try {
    fs.chmodSync(binPath, 0o755);
  } catch {
    // best-effort：npm 的 bin 链接通常已经恢复执行位，失败就交给 spawn 的 EACCES 报错。
  }
}

function reRaise(signal) {
  for (const forwarded of FORWARDED_SIGNALS) process.removeAllListeners(forwarded);
  const number = os.constants.signals[signal];
  // Windows 没有信号投递：process.kill(self, sig) 不触发默认动作，而是以退出码 1 强杀自己，
  // 下面的 128+n 永远轮不到。直接设退出码，否则「按信号退出」在 Windows 上退化成 1。
  if (process.platform !== "win32") {
    try {
      process.kill(process.pid, signal);
    } catch {
      // 信号被忽略（例如 nohup）时同样落到 128+n。
    }
  }
  process.exitCode = number ? 128 + number : 1;
}

function run(binPath, args, env = injectLauncherEnv(process.env), spawnImpl = spawn) {
  // 仅安装锁需要继承安装器打开的目录。关闭最后一个副本才会释放锁。
  const goalAction = args.length === 2 && args[0] === "goal" ? args[1] : undefined;
  const passLock = process.platform !== "win32" && goalAction === "_install-lock";
  let child;
  try {
    child = spawnImpl(binPath, args, {
      // Hook 还需要识别用户直接调用的入口，包括指向启动器的自定义链接。
      argv0: goalAction === "hook" ? process.argv[1] : undefined,
      stdio: passLock ? ["inherit", "inherit", "inherit", 3] : "inherit",
      env,
    });
  } catch (error) {
    // 未经安装器直接调用时，Node 可能在创建子进程前就拒绝无效的 fd 3。
    if (passLock && error.code === "EBADF") return fail("无法取得 Goal 安装锁，请由安装器传入工作树目录描述符 3。");
    throw error;
  }

  for (const signal of FORWARDED_SIGNALS) {
    process.on(signal, () => {
      try {
        child.kill(signal);
      } catch {
        // 子进程已退出时 kill 会抛 ESRCH，忽略即可。
      }
    });
  }

  child.on("error", (error) => {
    fail(
      [
        `无法执行 ${binPath}：${error.message}`,
        "处置：npm i -g specrune@latest 重装。",
      ].join("\n"),
    );
  });

  child.on("exit", (code, signal) => {
    for (const forwarded of FORWARDED_SIGNALS) {
      process.removeAllListeners(forwarded);
    }
    if (signal) {
      reRaise(signal);
      return;
    }
    process.exitCode = code ?? 1;
  });
}

// bootstrapStableCopy：npx 运行时先把这份 specrune 落成 npm 全局安装（判定与落点
// 都在 installer-core，与四个宿主安装器同一份实现）。返回 null 表示不是 npx 运行；
// 否则 { status, message }。本次命令仍由 npx 这份跑完、不重执行稳定副本：钩子与
// 安装器各自按 PATH → npm root -g 找稳定副本，不需要「当前进程就是稳定副本」。
// 异常交给 main 转 fail()：退出 1、不打印堆栈，与平台包缺失同一口径。
// argv 带 --dry-run 时只提示不装：用户说了只看计划，就不能顺手写全局。
async function bootstrapStableCopy({ name, version }, deps, env, { dryRun }) {
  const loadCore = deps.loadCore || (() => import("./installer-core.mjs"));
  const core = await loadCore();
  const moduleUrl = pathToFileURL(path.join(__dirname, "..")).href;
  if (!core.isNpxRun({ env, moduleUrl })) return null;
  return core.ensureGlobalPackage(
    { name, version, bin: name, probeVersion: true, binEnv: BIN_ENV },
    {
      env,
      dryRun,
      stdout: deps.stdout || process.stdout,
      stderr: deps.stderr || process.stderr,
      platform: process.platform,
      spawnSync: deps.spawnSync,
    },
  );
}

// deps 是测试接缝：env / stdout / stderr / spawn / loadCore / resolvePackageJson。
// 生产入口 bin/specrune.js 不传：main 返回的 Promise 只承载引导，子进程的退出码
// 经 process.exitCode 落地，调用方不需要 await。
async function main(argv = process.argv.slice(2), deps = {}) {
  const env = deps.env || process.env;
  const stderr = deps.stderr || process.stderr;
  const target = resolveTarget();
  if (!target) {
    fail(
      [
        `不支持当前平台 ${process.platform}-${process.arch}。`,
        `支持的平台：${supportedTargets()}`,
        "独立二进制见 https://github.com/SpecRune/SpecRune/releases",
      ].join("\n"),
      stderr,
    );
    return;
  }

  const { version: launcherVersion, name: packageName } = require("../package.json");
  const resolvePackage = deps.resolvePackageJson || resolvePackageJson;
  let packageJsonPath;
  try {
    packageJsonPath = resolvePackage(target.package, path.join(__dirname, ".."));
  } catch (error) {
    if (error && error.code === "MODULE_NOT_FOUND") {
      fail(describeMissingPackage(target, launcherVersion), stderr);
      return;
    }
    fail(`解析平台包 ${target.package} 失败：${error && error.message ? error.message : error}`, stderr);
    return;
  }

  const packageRoot = path.dirname(packageJsonPath);
  const { version: packageVersion } = require(packageJsonPath);
  if (packageVersion !== launcherVersion) {
    fail(describeVersionMismatch(target, launcherVersion, packageVersion), stderr);
    return;
  }

  const binPath = path.join(packageRoot, target.binary);
  ensureExecutable(binPath);
  const childEnv = injectLauncherEnv(env);
  const skipGoalBootstrap = argv[0] === "goal" && !wantsGoalBootstrap(argv);
  if (argv.length > 0 && !INFO_ONLY_ARGS.has(argv[0]) && !skipGoalBootstrap) {
    let result;
    try {
      result = await bootstrapStableCopy({ name: packageName, version: launcherVersion }, deps, env, {
        dryRun: wantsDryRun(argv),
      });
    } catch (error) {
      fail(`npx 引导失败：${error && error.message ? error.message : error}`, stderr);
      return;
    }
    if (result) {
      if (result.message) stderr.write(`${result.message}\n`);
      childEnv[NPX_BOOTSTRAP_ENV] = result.status;
    }
  }
  run(binPath, argv, childEnv, deps.spawn);
}

module.exports = { TARGETS, main, resolveTarget, supportedTargets };
