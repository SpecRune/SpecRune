// 启动器：npx 运行先落全局（ensureGlobalPackage），再把结果注入子进程环境。
// 安装核心与子进程一律注入，不跑真实 npm，也不跑真实二进制。
import test from "node:test";
import assert from "node:assert/strict";
import { EventEmitter } from "node:events";
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { createRequire } from "node:module";

const require = createRequire(import.meta.url);
const { main } = require("../lib/launcher.js");
const { version: LAUNCHER_VERSION, name: LAUNCHER_NAME } = require("../package.json");

function tempPlatformPackage(t) {
  const dir = mkdtempSync(join(tmpdir(), "specrune-launcher-"));
  t.after(() => rmSync(dir, { recursive: true, force: true }));
  writeFileSync(join(dir, "package.json"), JSON.stringify({ name: "specrune-test-platform", version: LAUNCHER_VERSION }));
  mkdirSync(join(dir, "bin"), { recursive: true });
  writeFileSync(join(dir, "bin", "specrune"), "");
  return join(dir, "package.json");
}

function fakeSpawn(exitCode = 0) {
  const calls = [];
  const spawn = (binPath, args, options) => {
    calls.push({ binPath, args, options });
    const child = new EventEmitter();
    child.kill = () => {};
    process.nextTick(() => child.emit("exit", exitCode, null));
    return child;
  };
  spawn.calls = calls;
  return spawn;
}

function sink() {
  const chunks = [];
  return { chunks, stream: { isTTY: true, write: (text) => (chunks.push(text), true) }, text: () => chunks.join("") };
}

function deps(t, extra = {}) {
  const stdout = sink();
  const stderr = sink();
  return {
    env: { PATH: "" },
    stdout: stdout.stream,
    stderr: stderr.stream,
    spawn: fakeSpawn(0),
    resolvePackageJson: () => tempPlatformPackage(t),
    loadCore: async () => {
      throw new Error("非 npx 运行不应加载安装核心");
    },
    ...extra,
    stderrText: stderr.text,
    stdoutText: stdout.text,
  };
}

const flushed = () => new Promise((resolve) => setImmediate(resolve));

test.afterEach(() => {
  process.exitCode = undefined;
});

test("main：非 npx 运行不落全局、不打印，子进程环境只多 SPECRUNE_LAUNCHER", async (t) => {
  const d = deps(t, {
    loadCore: async () => ({
      isNpxRun: () => false,
      ensureGlobalPackage: () => {
        throw new Error("非 npx 运行不应落全局");
      },
    }),
  });
  await main(["init"], d);
  await flushed();
  assert.equal(d.spawn.calls.length, 1);
  assert.deepEqual(d.spawn.calls[0].args, ["init"]);
  assert.equal(d.spawn.calls[0].options.env.SPECRUNE_LAUNCHER, "npm");
  assert.equal("SPECRUNE_NPX_BOOTSTRAP" in d.spawn.calls[0].options.env, false);
  assert.equal(d.stderrText(), "");
});

test("main：原生 Goal Hook 和安装锁不触发 npx 安装，目录描述符只交给安装锁", async (t) => {
  for (const action of ["hook", "_install-lock"]) {
    const d = deps(t, { env: { npm_lifecycle_event: "npx" } });
    await main(["goal", action], d);
    await flushed();
    assert.equal(d.stderrText(), "");
    const { args, options } = d.spawn.calls[0];
    assert.deepEqual(args, ["goal", action]);
    assert.equal(options.argv0, action === "hook" ? process.argv[1] : undefined);
    const passLock = action === "_install-lock" && process.platform !== "win32";
    assert.deepEqual(options.stdio, passLock ? ["inherit", "inherit", "inherit", 3] : "inherit");
  }
});

test("main：交互 npx 的 Goal 帮助、查询和内部命令不探测 npm，写命令仍引导安装", async (t) => {
  const { isNpxRun, ensureGlobalPackage } = await import("../lib/installer-core.mjs");
  const ref = ".specrune/tasks/help";
  const check = async (args, write = false) => {
    const calls = [];
    const d = deps(t, {
      env: { PATH: "", npm_lifecycle_event: "npx" },
      loadCore: async () => ({
        isNpxRun,
        // 模拟发布版本和空 PATH。真实安装核心只调用下面的离线 npm。
        ensureGlobalPackage: (spec, ctx) =>
          ensureGlobalPackage({ ...spec, version: "1.2.3" }, { ...ctx, platform: "linux" }),
      }),
      spawnSync: (command, args) => {
        calls.push([command, ...args]);
        return { status: 1 };
      },
    });
    await main(["goal", ...args], d);
    await flushed();
    const bootstrap = [["npm", "root", "-g"], ["npm", "install", "-g", "specrune@1.2.3"]];
    assert.deepEqual(calls, write ? bootstrap : [], args.join(" "));
    if (!write) assert.equal(d.stderrText(), "");
    assert.deepEqual(d.spawn.calls[0].args, ["goal", ...args]);
    assert.equal(d.spawn.calls[0].options.argv0, undefined);
    assert.equal(d.spawn.calls[0].options.stdio, "inherit");
  };
  for (const args of [
    [], ["--help"], ["help"], ["status"], ["status", "--ref", ref],
    ["finish", "--help"], ["archive", "help"], ["pin", "-h"], ["release", "-help"],
    ["recover", "--ref", ref, "--help"], ["pin", "--help=yes", "--ref", ref],
    ["archive", "help", "--ref", ref], ["finish", "--ref=" + ref, "help"],
    ["release", "--h=ON"], ["pin", "---help"], ["pin", "--ref", "--help"], ["archive", "-hh"], ["_stage"],
  ]) await check(args);
  for (const action of ["pin", "finish", "archive", "release", "recover"]) {
    await check([action, "--ref", ref], true);
    await check([action, "-ref=" + ref], true);
  }
  await check(["pin", "--ref=" + ref], true);
  await check(["finish", "---ref", ref], true);
});

test("main：npx 运行先落全局，结果写进 stderr 与子进程 env", async (t) => {
  const seen = [];
  const d = deps(t, {
    env: { PATH: "", npm_lifecycle_event: "npx" },
    loadCore: async () => ({
      isNpxRun: (options) => {
        seen.push(["isNpxRun", options]);
        return true;
      },
      ensureGlobalPackage: (spec, ctx) => {
        seen.push(["ensureGlobalPackage", spec, ctx]);
        return { status: "installed", message: `已全局安装 ${spec.name}@${spec.version}` };
      },
    }),
  });

  await main(["init"], d);
  await flushed();
  const [signal, spec, ctx] = [seen[0][1], seen[1][1], seen[1][2]];
  assert.equal(signal.env.npm_lifecycle_event, "npx");
  assert.match(signal.moduleUrl, /npm[\\/]cli$/, "包根是启动器所在包，不是平台包");
  assert.deepEqual(spec, {
    name: LAUNCHER_NAME,
    version: LAUNCHER_VERSION,
    bin: LAUNCHER_NAME,
    probeVersion: true,
    binEnv: "SPECRUNE_BIN",
  });
  assert.equal(ctx.dryRun, false, "不带 --dry-run");
  assert.equal(ctx.env.npm_lifecycle_event, "npx");
  assert.equal(d.spawn.calls[0].options.env.SPECRUNE_NPX_BOOTSTRAP, "installed");
  assert.equal(d.spawn.calls[0].options.env.SPECRUNE_LAUNCHER, "npm");
  assert.match(d.stderrText(), /已全局安装 specrune@/);
});

test("main：present 不打印；其余状态打印各自的文案；五种状态都注入 env", async (t) => {
  for (const [status, message, printed] of [
    ["present", "", false],
    ["installed", "已全局安装 specrune@0.0.0", true],
    ["hinted", "本次经 npx 运行…请执行：npm i -g specrune@0.0.0", true],
    ["failed", "npm i -g specrune@0.0.0 失败。", true],
    ["skipped", "本次运行的 specrune 是开发版本", true],
  ]) {
    const d = deps(t, {
      env: { PATH: "", npm_command: "exec" },
      loadCore: async () => ({
        isNpxRun: () => true,
        ensureGlobalPackage: () => ({ status, message }),
      }),
    });
    await main(["init"], d);
    await flushed();
    assert.equal(d.spawn.calls[0].options.env.SPECRUNE_NPX_BOOTSTRAP, status);
    assert.equal(d.stderrText() !== "", printed, status);
    assert.equal(d.stdoutText(), "", status);
  }
});

test("main：argv 带 --dry-run（含 Go 端认可的别名写法）→ 引导按 dry-run 跑（只提示不装）", async (t) => {
  for (const [argv, dryRun] of [
    [["task", "archive", "--dry-run"], true],
    [["task", "archive", "-dry-run"], true],
    [["task", "archive", "--dry-run=true"], true],
    [["task", "archive", "--dry-run=YES"], true],
    [["task", "archive", "--dry-run=false"], false],
    [["task", "rename", "--", "--dry-run"], false],
    [["task", "archive"], false],
  ]) {
    let seen;
    const d = deps(t, {
      env: { PATH: "", npm_lifecycle_event: "npx" },
      loadCore: async () => ({
        isNpxRun: () => true,
        ensureGlobalPackage: (spec, ctx) => {
          seen = ctx.dryRun;
          return { status: "hinted", message: "" };
        },
      }),
    });
    await main(argv, d);
    await flushed();
    assert.equal(seen, dryRun, argv.join(" "));
  }
});

test("main：真实安装核心 + 开发版本 → skipped，零 npm 调用，提示在 stderr", async (t) => {
  const spawnSync = () => {
    throw new Error("skipped 不得调用 npm");
  };
  const d = deps(t, { env: { PATH: "", npm_lifecycle_event: "npx" }, loadCore: undefined, spawnSync });
  await main(["init", "--json"], d);
  await flushed();
  assert.equal(d.spawn.calls[0].options.env.SPECRUNE_NPX_BOOTSTRAP, "skipped");
  assert.deepEqual(d.spawn.calls[0].args, ["init", "--json"]);
  assert.match(d.stderrText(), /开发版本/);
  assert.equal(d.stdoutText(), "");
});

test("main：version / help 等只读入口与无参数都不做引导", async (t) => {
  for (const argv of [["version"], ["-v"], ["--version"], ["help"], ["--help"], ["-h"], []]) {
    const d = deps(t, { env: { PATH: "", npm_lifecycle_event: "npx" } });
    await main(argv, d);
    await flushed();
    assert.equal(d.spawn.calls.length, 1, argv.join(" "));
    assert.equal("SPECRUNE_NPX_BOOTSTRAP" in d.spawn.calls[0].options.env, false, argv.join(" "));
  }
});

test("main：安装核心抛错 → 退出 1、一行 specrune: 前缀、不打印堆栈、不启动二进制", async (t) => {
  const d = deps(t, {
    env: { PATH: "", npm_lifecycle_event: "npx" },
    loadCore: async () => {
      throw new Error("核心加载失败");
    },
  });
  await main(["init"], d);
  await flushed();
  assert.equal(process.exitCode, 1);
  assert.equal(d.spawn.calls.length, 0);
  const errOut = d.stderrText();
  assert.match(errOut, /^specrune: /m);
  assert.match(errOut, /核心加载失败/);
  assert.doesNotMatch(errOut, /^\s+at /m);
});

test("main：子进程退出码与参数原样透传", async (t) => {
  const d = deps(t, {
    spawn: fakeSpawn(3),
    loadCore: async () => ({ isNpxRun: () => false }),
  });
  await main(["task", "list", "--json"], d);
  await flushed();
  assert.deepEqual(d.spawn.calls[0].args, ["task", "list", "--json"]);
  assert.equal(process.exitCode, 3);
});
