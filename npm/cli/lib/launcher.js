"use strict";

const fs = require("node:fs");
const os = require("node:os");
const path = require("node:path");
const { spawn } = require("node:child_process");

// 唯一平台映射表：npm 打包（stage.mjs）与启动器共用，避免两处各自维护而漂移。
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

function fail(message) {
  process.stderr.write(`specrune: ${message}\n`);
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

function run(binPath, args) {
  const child = spawn(binPath, args, {
    stdio: "inherit",
    env: injectLauncherEnv(process.env),
  });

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

function main(argv = process.argv.slice(2)) {
  const target = resolveTarget();
  if (!target) {
    fail(
      [
        `不支持当前平台 ${process.platform}-${process.arch}。`,
        `支持的平台：${supportedTargets()}`,
        "独立二进制见 https://github.com/SpecRune/SpecRune/releases",
      ].join("\n"),
    );
    return;
  }

  const { version: launcherVersion } = require("../package.json");
  let packageJsonPath;
  try {
    packageJsonPath = resolvePackageJson(target.package, path.join(__dirname, ".."));
  } catch (error) {
    if (error && error.code === "MODULE_NOT_FOUND") {
      fail(describeMissingPackage(target, launcherVersion));
      return;
    }
    fail(`解析平台包 ${target.package} 失败：${error && error.message ? error.message : error}`);
    return;
  }

  const packageRoot = path.dirname(packageJsonPath);
  const { version: packageVersion } = require(packageJsonPath);
  if (packageVersion !== launcherVersion) {
    fail(describeVersionMismatch(target, launcherVersion, packageVersion));
    return;
  }

  const binPath = path.join(packageRoot, target.binary);
  ensureExecutable(binPath);
  run(binPath, argv);
}

module.exports = { TARGETS, main, resolveTarget, supportedTargets };
