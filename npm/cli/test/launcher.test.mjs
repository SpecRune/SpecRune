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
  assert.deepEqual(spec, { name: LAUNCHER_NAME, version: LAUNCHER_VERSION, bin: LAUNCHER_NAME, probeVersion: true });
  assert.equal(ctx.env.npm_lifecycle_event, "npx");
  assert.equal(d.spawn.calls[0].options.env.SPECRUNE_NPX_BOOTSTRAP, "installed");
  assert.equal(d.spawn.calls[0].options.env.SPECRUNE_LAUNCHER, "npm");
  assert.match(d.stderrText(), /已全局安装 specrune@/);
});

test("main：present 不打印；hinted 打印手工命令；两者都注入 env", async (t) => {
  for (const [status, message, printed] of [
    ["present", "", false],
    ["hinted", "本次经 npx 运行…请执行：npm i -g specrune@0.0.0", true],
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
  }
});

test("main：version / help 等只读入口与无参数都不做引导", async (t) => {
  for (const argv of [["version"], ["--version"], ["help"], ["--help"], ["-h"], []]) {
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
