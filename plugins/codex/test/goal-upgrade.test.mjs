import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import {
  existsSync, mkdirSync, mkdtempSync, readFileSync, realpathSync, rmSync, writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { delimiter, join } from "node:path";
import { test } from "node:test";
import { copyPackage, posixGoal, testCli } from "./shared-cli.mjs";

// 模拟可交互 stdout，PATH 只包含离线替身。真实安装核心负责判断版本和调用 npm。
const entry = 'Object.defineProperty(process.stdout, "isTTY", { value: true }); await import(process.argv[1]);';
const oldCli = `#!/bin/sh
if [ "$1" = --version ]; then echo 0.0.8; exit 0; fi
if [ "$1" = goal ] && [ "$NO_LOCK" = 1 ]; then exit 2; fi
exec "$REAL_CLI" "$@"
`;
const npm = `
import { spawnSync } from "node:child_process";
import { closeSync, existsSync, openSync, symlinkSync, unlinkSync, writeFileSync } from "node:fs";
const args = process.argv.slice(2);
if (args[0] !== "install") process.exit(1);
const { REAL_CLI, INSTALL_LOG, LOCK_DIRS, TARGET, UNSUPPORTED, RECEIPT } = process.env;
const locks = JSON.parse(LOCK_DIRS).map(dir => {
  const fd = openSync(dir, "r");
  try {
    return spawnSync(REAL_CLI, ["goal", "_install-lock"], {
      stdio: ["ignore", "pipe", "pipe", fd],
    }).status;
  } finally {
    closeSync(fd);
  }
});
writeFileSync(INSTALL_LOG, JSON.stringify({ args, locks }));
if (existsSync(TARGET)) unlinkSync(TARGET);
if (UNSUPPORTED) writeFileSync(TARGET, "#!/bin/sh\\nexit 0\\n", { mode: 0o755 });
else symlinkSync(REAL_CLI, TARGET);
if (RECEIPT) writeFileSync(RECEIPT, '{"phase":"running"}');
`;

function fixture(t, installed = true) {
  const dir = realpathSync(mkdtempSync(join(tmpdir(), "codex upgrade ")));
  t.after(() => rmSync(dir, { recursive: true, force: true }));
  const pkg = copyPackage(join(dir, "pkg"));
  const project = join(dir, "project");
  const cwd = join(project, "nested");
  const runtime = join(project, ".specrune/.runtime/codex-goal");
  const receipt = join(runtime, "thread.json");
  const home = join(dir, "home");
  const bin = join(dir, "bin");
  const first = join(dir, "first");
  const cli = join(bin, "specrune");
  for (const path of [cwd, runtime, home, bin, first]) mkdirSync(path, { recursive: true });
  writeFileSync(join(project, ".specrune/workflow.md"), "# Workflow");
  if (installed) writeFileSync(cli, oldCli, { mode: 0o755 });
  writeFileSync(join(bin, "npm"), '#!/bin/sh\nexec "$NODE" "$NPM_DRIVER" "$@"\n', { mode: 0o755 });
  writeFileSync(join(bin, "npm.mjs"), npm);
  const env = {
    HOME: home, USERPROFILE: home, CODEX_HOME: join(home, ".codex"), TMPDIR: dir,
    PATH: [first, bin].join(delimiter), NODE: process.execPath, NPM_DRIVER: join(bin, "npm.mjs"),
    SPECRUNE_NO_UPDATE: "1", SPECRUNE_AUTO_UPDATE: "0", REAL_CLI: testCli(), TARGET: cli,
    INSTALL_LOG: join(dir, "install.json"), LOCK_DIRS: JSON.stringify(installed ? [project, runtime] : []),
  };
  const run = (...args) => spawnSync(process.execPath,
    ["--input-type=module", "-e", entry, join(pkg, "bin/specrune-codex.mjs"), ...args],
    { cwd, env, encoding: "utf8", timeout: 20_000 });
  const invoke = (verb = "install", ...args) => run(verb, "--scope", "project", "--dir", project, ...args);
  const installedByNpm = () => existsSync(env.INSTALL_LOG) && JSON.parse(readFileSync(env.INSTALL_LOG));
  const hooks = join(project, ".codex/hooks.json");
  return { cli, env, first, hooks, installedByNpm, invoke, project, receipt, run };
}

for (const scope of ["project", "global"]) {
  for (const installed of [true, false]) {
    test(`${scope} 发现活动或待恢复回执时，交互模式不${installed ? "升级" : "补装"}共享 CLI`, posixGoal, (t) => {
      const { cli, env, hooks, installedByNpm, invoke, receipt, run } = fixture(t, installed);
      if (installed) env.SPECRUNE_BIN = cli;
      for (const state of ['{"phase":"running"}', '{"phase":"uncertain"}', '{"phase":"running","phase":"released"}']) {
        writeFileSync(receipt, state);
        const result = scope === "project" ? invoke() : run("install", "-g");
        assert.equal(result.status, 1, result.stdout);
        assert.match(result.stderr, /活动|回执/);
        assert.equal(installedByNpm(), false, "拒绝安装前不得运行 npm install");
        assert.equal(existsSync(hooks), false);
        assert.equal(existsSync(env.CODEX_HOME), false);
        assert.equal(readFileSync(receipt, "utf8"), state);
        if (installed) assert.equal(readFileSync(cli, "utf8"), oldCli);
        else assert.equal(existsSync(cli), false);
      }
    });
  }
}

test("交互升级期间持有项目和回执目录的实际锁，升级后使用原选定路径", posixGoal, (t) => {
  const { cli, env, hooks, installedByNpm, invoke } = fixture(t);
  env.SPECRUNE_BIN = cli;
  const result = invoke();
  assert.equal(result.status, 0, result.stderr);
  const { args, locks } = installedByNpm();
  assert.deepEqual(args.slice(0, 2), ["install", "-g"]);
  assert.deepEqual(locks, [1, 1], "npm 运行期间其他进程不得取得两个目录锁");
  assert.equal(JSON.parse(readFileSync(hooks)).hooks.PreToolUse[0].hooks[0].command, JSON.stringify(cli) + " goal hook");
});

test("旧 CLI 无法加锁时不自动替换，状态查询与预览也不写入", posixGoal, (t) => {
  const { cli, env, hooks, installedByNpm, invoke } = fixture(t);
  env.NO_LOCK = "1";
  assert.equal(invoke("status", "--json").status, 0);
  assert.equal(invoke("install", "--dry-run").status, 0);
  const result = invoke();
  assert.equal(result.status, 1, result.stdout);
  assert.match(result.stderr, /Goal 工作树锁/);
  assert.match(result.stderr, /恢复.+手动升级/);
  assert.equal(installedByNpm(), false);
  assert.equal(existsSync(hooks), false);
  assert.equal(readFileSync(cli, "utf8"), oldCli);
});

test("全新安装可由 npm 补装缺失的 CLI，随后持锁安装宿主", posixGoal, (t) => {
  const { cli, hooks, installedByNpm, invoke } = fixture(t, false);
  const result = invoke();
  assert.equal(result.status, 0, result.stderr);
  assert.ok(installedByNpm());
  assert.equal(JSON.parse(readFileSync(hooks)).hooks.SessionStart[0].hooks[0].command, JSON.stringify(cli) + " codex-hook");
});

for (const mode of ["路径改变", "丢失锁能力", "补装期间出现活动回执"]) {
  test(`交互安装后重新核对，${mode}时不写宿主`, posixGoal, (t) => {
    const { env, first, hooks, installedByNpm, invoke, receipt } = fixture(t, mode !== "补装期间出现活动回执");
    if (mode === "路径改变") env.TARGET = join(first, "specrune");
    if (mode === "丢失锁能力") env.UNSUPPORTED = "1";
    if (mode === "补装期间出现活动回执") env.RECEIPT = receipt;
    const result = invoke();
    assert.ok(installedByNpm(), result.stderr);
    assert.equal(result.status, 1, result.stdout);
    assert.match(result.stderr, /CLI|工作树锁|活动/);
    assert.equal(existsSync(hooks), false);
  });
}

for (const active of ["调用项目", "目标项目"]) {
  test(`--dir 指向另一工作树时，${active}的活动 Goal 也阻止共享 CLI 升级`, posixGoal, (t) => {
    const { env, installedByNpm, receipt, run } = fixture(t);
    const other = join(env.TMPDIR, "other");
    const runtime = join(other, ".specrune/.runtime/codex-goal");
    mkdirSync(runtime, { recursive: true });
    writeFileSync(join(other, ".specrune/workflow.md"), "# Workflow");
    const file = active === "调用项目" ? receipt : join(runtime, "other.json");
    writeFileSync(file, '{"phase":"running"}');
    const result = run("install", "--scope", "project", "--dir", other);
    assert.equal(result.status, 1, result.stdout);
    assert.match(result.stderr, /活动/);
    assert.equal(installedByNpm(), false);
    assert.equal(existsSync(join(other, ".codex")), false);
  });
}
