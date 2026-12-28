import test from "node:test";
import assert from "node:assert/strict";
import { chmodSync, existsSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { homedir, tmpdir } from "node:os";
import { join } from "node:path";

import { apply, installSharedSkills } from "../plugin.js";

const okResult = (over = {}) =>
  JSON.stringify({
    adapter: "dsh",
    scope: "global",
    created: [],
    updated: [],
    skipped: [],
    removed: [],
    warnings: [],
    ...over,
  });

const withTempDshHome = (t) => {
  const dir = mkdtempSync(join(tmpdir(), "specrune-dsh-skills-"));
  t.after(() => rmSync(dir, { recursive: true, force: true }));
  const saved = process.env.DSH_HOME;
  const home = join(dir, "dsh-home");
  process.env.DSH_HOME = home;
  t.after(() => {
    if (saved === undefined) delete process.env.DSH_HOME;
    else process.env.DSH_HOME = saved;
  });
  return { dir, home };
};

test("installSharedSkills 用随包 CLI 安装 dsh 共享技能并传 --skills-dir", (t) => {
  const { dir, home } = withTempDshHome(t);
  const calls = [];
  const warns = [];
  const infos = [];
  const binary = join(dir, "specrune.exe");
  const result = installSharedSkills({
    locate: () => binary,
    spawnSyncImpl: (command, args, options) => {
      calls.push({ command, args, options });
      return { status: 0, stdout: okResult({ created: ["a", "b"], warnings: ["保留用户改动"] }) };
    },
    warn: (text) => warns.push(text),
    info: (text) => infos.push(text),
  });

  assert.equal(result.ok, true);
  assert.equal(calls.length, 1);
  assert.equal(calls[0].command, binary);
  assert.deepEqual(calls[0].args, [
    "skills",
    "install",
    "--adapter",
    "dsh",
    "--scope",
    "global",
    "--json",
    "--skills-dir",
    join(home, "skills"),
  ]);
  assert.equal(calls[0].options.cwd, homedir() || process.cwd());
  assert.equal(calls[0].options.encoding, "utf8");
  assert.equal(calls[0].options.windowsHide, true);
  assert.ok(calls[0].options.timeout > 0);
  assert.deepEqual(warns, ["[specrune] 技能安装提示：保留用户改动"]);
  assert.match(infos.join("\n"), /已自动安装共享技能（新增 2/);
});

test("installSharedSkills 对 Windows .cmd 路径经 cmd.exe 包装且保留参数引号", (t) => {
  const { dir } = withTempDshHome(t);
  const calls = [];
  const binary = join(dir, "specrune.cmd");
  const result = installSharedSkills({
    locate: () => binary,
    spawnSyncImpl: (command, args, options) => {
      calls.push({ command, args, options });
      return { status: 0, stdout: okResult() };
    },
    warn: () => {},
  });

  assert.equal(result.ok, true);
  assert.equal(calls[0].command, process.env.ComSpec || "cmd.exe");
  assert.deepEqual(calls[0].args.slice(0, 3), ["/d", "/s", "/c"]);
  assert.equal(calls[0].options.windowsVerbatimArguments, true);
  assert.ok(calls[0].args[3].includes(`"${binary}"`));
  assert.ok(calls[0].args[3].includes('"skills"'));
});

test("installSharedSkills 失败只告警并返回 ok=false，不抛异常", (t) => {
  const { dir } = withTempDshHome(t);
  const binary = join(dir, "specrune.exe");
  const scenarios = [
    [
      "exit",
      () => ({ status: 1, stderr: "boom" }),
      /exit 1：boom/,
    ],
    [
      "spawn",
      () => ({ error: new Error("ENOENT") }),
      /ENOENT/,
    ],
    [
      "parse",
      () => ({ status: 0, stdout: "not-json" }),
      /不是合法 JSON/,
    ],
    [
      "spawn",
      () => {
        throw new Error("exploded");
      },
      /exploded/,
    ],
  ];
  for (const [reason, spawnSyncImpl, pattern] of scenarios) {
    const warns = [];
    const result = installSharedSkills({
      locate: () => binary,
      spawnSyncImpl,
      warn: (text) => warns.push(text),
    });
    assert.equal(result.ok, false);
    assert.equal(result.reason, reason);
    assert.match(warns.join("\n"), pattern);
    assert.match(warns.join("\n"), /skills install --adapter dsh --scope global/);
  }
});

const makeFakeCli = (dir) => {
  const script = join(dir, "fake-cli.mjs");
  writeFileSync(
    script,
    `import { appendFileSync } from "node:fs";
appendFileSync(process.env.SPECRUNE_FAKE_CALLS, JSON.stringify(process.argv.slice(2)) + "\\n");
if (process.env.SPECRUNE_FAKE_FAIL === "1") {
  process.stderr.write("fake failure");
  process.exit(1);
}
process.stdout.write(${JSON.stringify(okResult())});
`,
  );
  if (process.platform === "win32") {
    const cmd = join(dir, "fake-specrune.cmd");
    writeFileSync(cmd, `@echo off\r\n"${process.execPath}" "${script}" %*\r\n`);
    return cmd;
  }
  const sh = join(dir, "fake-specrune");
  writeFileSync(sh, `#!/bin/sh\nexec "${process.execPath}" "${script}" "$@"\n`);
  chmodSync(sh, 0o755);
  return sh;
};

const fakeCtx = (warns, infos) => ({
  systemPrompt: {
    section: () => () => {},
    context: () => () => {},
    getSectionOrder: () => 1,
    getContextOrder: () => 1,
  },
  on: () => () => {},
  effect: (fn) => {
    fn();
    return () => {};
  },
  inject: () => {},
  logger: { info: (s) => infos.push(s), warn: (s) => warns.push(s) },
});

test("apply 默认自动安装共享技能；失败只记告警；autoInstallSkills:false 跳过", async (t) => {
  const mod = await import("../plugin.js");
  const { dir, home } = withTempDshHome(t);
  const fake = makeFakeCli(dir);
  const callsFile = join(dir, "calls.jsonl");
  const saved = {
    SPECRUNE_BIN: process.env.SPECRUNE_BIN,
    SPECRUNE_FAKE_CALLS: process.env.SPECRUNE_FAKE_CALLS,
    SPECRUNE_FAKE_FAIL: process.env.SPECRUNE_FAKE_FAIL,
  };
  process.env.SPECRUNE_BIN = fake;
  process.env.SPECRUNE_FAKE_CALLS = callsFile;
  delete process.env.SPECRUNE_FAKE_FAIL;
  t.after(() => {
    if (saved.SPECRUNE_BIN === undefined) delete process.env.SPECRUNE_BIN;
    else process.env.SPECRUNE_BIN = saved.SPECRUNE_BIN;
    if (saved.SPECRUNE_FAKE_CALLS === undefined) delete process.env.SPECRUNE_FAKE_CALLS;
    else process.env.SPECRUNE_FAKE_CALLS = saved.SPECRUNE_FAKE_CALLS;
    if (saved.SPECRUNE_FAKE_FAIL === undefined) delete process.env.SPECRUNE_FAKE_FAIL;
    else process.env.SPECRUNE_FAKE_FAIL = saved.SPECRUNE_FAKE_FAIL;
  });

  const warns = [];
  const infos = [];
  mod.apply(fakeCtx(warns, infos), { quarantineLegacy: "off" });
  assert.equal(existsSync(callsFile), true, "apply 应实际调用 CLI");
  const calls = readFileSync(callsFile, "utf8")
    .trim()
    .split("\n")
    .map((line) => JSON.parse(line));
  assert.deepEqual(calls, [
    [
      "skills",
      "install",
      "--adapter",
      "dsh",
      "--scope",
      "global",
      "--json",
      "--skills-dir",
      join(home, "skills"),
    ],
  ]);
  assert.deepEqual(warns, []);
  assert.deepEqual(infos, []);

  rmSync(callsFile);
  mod.apply(fakeCtx(warns, infos), { quarantineLegacy: "off", autoInstallSkills: false });
  assert.equal(existsSync(callsFile), false, "autoInstallSkills:false 不应调用 CLI");

  process.env.SPECRUNE_FAKE_FAIL = "1";
  mod.apply(fakeCtx(warns, infos), { quarantineLegacy: "off" });
  assert.match(warns.join("\n"), /自动安装共享技能失败.*exit 1：fake failure/);
});
