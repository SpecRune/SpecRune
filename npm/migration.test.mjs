// 迁移冒烟：老用户的宿主根里有一份"插件自带 CLI"的副本，hook 也指着它。
// 新版安装器要把它换成整机那份共享 CLI，且不再建副本目录；doctor 要提醒旧副本
// 可以删；卸载时清场。这层契约没法靠单元断言守——它跨 install/status/uninstall
// 三个命令与一个既有磁盘状态。
import test from "node:test";
import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { chmodSync, existsSync, mkdirSync, mkdtempSync, readFileSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const REPO = resolve(fileURLToPath(new URL("..", import.meta.url)));
const CLAUDE_ENTRY = join(REPO, "plugins", "claude", "bin", "specrune-claude.mjs");
const WIN = process.platform === "win32";

function tempDir(label) {
  return mkdtempSync(join(tmpdir(), `specrune-migration-${label}-`));
}

// makeCli 造一份"整机上的 specrune"：--version 回版本、init 建核心、skills 回 JSON。
function makeCli(root, version = "0.10.1") {
  const dir = join(root, "global-bin");
  mkdirSync(dir, { recursive: true });
  const script = join(dir, "fake-specrune.mjs");
  writeFileSync(
    script,
    `import { mkdirSync, writeFileSync } from "node:fs";
import { join } from "node:path";
const args = process.argv.slice(2);
const pick = (flag) => { const i = args.indexOf(flag); return i >= 0 ? args[i + 1] : ""; };
if (args[0] === "--version") {
  process.stdout.write("${version}\\n");
  process.exit(0);
}
if (args[0] === "init") {
  const dir = pick("--dir");
  if (dir) {
    mkdirSync(join(dir, ".specrune"), { recursive: true });
    writeFileSync(join(dir, ".specrune", "workflow.md"), "# workflow\\n");
  }
  process.exit(0);
}
const scope = pick("--scope") || "global";
process.stdout.write(JSON.stringify({
  adapter: pick("--adapter"), scope,
  sharedRoot: "/fake/" + scope + "/agents/skills",
  extraRoots: [{ adapter: "claude", root: "/fake/" + scope + "/claude/skills", mode: "symlink" }],
  created: [], updated: [], skipped: [], removed: [], warnings: [],
  managed: true, files: 1, missing: [], drifted: [],
}));
process.exit(0);
`,
    "utf8",
  );
  if (WIN) {
    const cmd = join(dir, "specrune.cmd");
    writeFileSync(cmd, `@echo off\r\n"${process.execPath}" "${script}" %*\r\nexit /b %errorlevel%\r\n`, "utf8");
    return cmd;
  }
  const shim = join(dir, "specrune");
  writeFileSync(shim, `#!/bin/sh\nexec "${process.execPath}" "${script}" "$@"\n`, "utf8");
  chmodSync(shim, 0o755);
  return shim;
}

// seedOldInstall 复刻老版本的落盘形态：宿主根下 specrune/bin/<bin> 的副本，
// settings.json 的 hook 指着它。
function seedOldInstall(hostRoot) {
  const binName = WIN ? "specrune.exe" : "specrune";
  const oldCopy = join(hostRoot, "specrune", "bin", binName);
  mkdirSync(join(hostRoot, "specrune", "bin"), { recursive: true });
  writeFileSync(oldCopy, "OLD-BUNDLED-CLI");
  mkdirSync(join(hostRoot, "agents"), { recursive: true });
  writeFileSync(join(hostRoot, "agents", "specrune-implement.md"), "# implement\n");
  writeFileSync(
    join(hostRoot, "settings.json"),
    JSON.stringify(
      {
        env: { KEEP_ME: "1" },
        hooks: {
          SessionStart: [
            {
              matcher: "startup",
              hooks: [{ type: "command", command: `"${oldCopy}" hook-claude`, timeout: 30 }],
            },
          ],
        },
      },
      null,
      2,
    ),
  );
  return oldCopy;
}

function hostRoots(home) {
  // global 安装在 --dir 下；把 HOME 指到临时目录，避免读开发者真实配置。
  return { dir: join(home, ".claude") };
}

function run(args, { env, cwd }) {
  return spawnSync(process.execPath, [CLAUDE_ENTRY, ...args], {
    cwd,
    env: { ...process.env, ...env, SPECRUNE_AUTO_UPDATE: "0" },
    encoding: "utf8",
  });
}

test("迁移：旧的宿主内副本被换掉，hook 指向整机那份，且不再建副本目录", () => {
  const home = tempDir("install");
  const cli = makeCli(home);
  const root = hostRoots(home).dir;
  const oldCopy = seedOldInstall(root);

  const res = run(["install", "--scope", "global", "--dir", root], { env: { SPECRUNE_BIN: cli } });
  assert.equal(res.status, 0, res.stderr);

  const settings = JSON.parse(readFileSync(join(root, "settings.json"), "utf8"));
  const command = settings.hooks.SessionStart[0].hooks[0].command;
  assert.equal(command, `${JSON.stringify(resolve(cli))} hook-claude`);
  assert.equal(settings.env.KEEP_ME, "1", "用户自己的 env 键不得丢");
  // 三个 matcher 各一条、命令全是新 CLI：startup 那条是原地替换（旧装只挂了它），
  // clear / compact 是补齐的，都不该出现重复。
  const matchers = settings.hooks.SessionStart.map((group) => group.matcher);
  assert.deepEqual(matchers, ["startup", "clear", "compact"]);
  for (const group of settings.hooks.SessionStart) {
    assert.equal(
      group.hooks.filter((entry) => String(entry.command).includes("hook-claude")).length,
      1,
      `matcher ${group.matcher} 下不得有两条本工具命令`,
    );
  }

  // 旧副本是用户文件：安装不动它（避免"升级顺手删东西"），只在新装时不创建。
  assert.equal(readFileSync(oldCopy, "utf8"), "OLD-BUNDLED-CLI");

  const state = JSON.parse(readFileSync(join(root, "specrune-install.json"), "utf8"));
  assert.equal(state.cli, "global");
  assert.equal(state.cliPath, resolve(cli));
  assert.ok(
    !(state.files ?? []).some((file) => String(file).includes("specrune/bin/")),
    "状态文件不得再把宿主内副本登记为本插件文件",
  );
});

test("迁移：status 把旧的宿主内副本标成旧版副本", () => {
  const home = tempDir("status");
  const cli = makeCli(home);
  const root = hostRoots(home).dir;
  seedOldInstall(root);

  assert.equal(
    run(["install", "--scope", "global", "--dir", root], { env: { SPECRUNE_BIN: cli } }).status,
    0,
  );
  const status = run(["status", "--dir", root], { env: { SPECRUNE_BIN: cli } });
  assert.equal(status.status, 0, status.stderr);
  assert.match(status.stdout, /宿主目录二进制（旧版副本）: .*specrune["/\\]bin/);
  assert.match(status.stdout, new RegExp(`CLI: global（${resolve(cli).replace(/[.*+?^${}()|[\]\\]/g, "\\$&")}`));
});

test("迁移：卸载清掉旧的宿主内副本目录，并摘掉本工具的 hook", () => {
  const home = tempDir("uninstall");
  const cli = makeCli(home);
  const root = hostRoots(home).dir;
  seedOldInstall(root);

  assert.equal(
    run(["install", "--scope", "global", "--dir", root], { env: { SPECRUNE_BIN: cli } }).status,
    0,
  );
  const res = run(["uninstall", "--scope", "global", "--dir", root], { env: { SPECRUNE_BIN: cli } });
  assert.equal(res.status, 0, res.stderr);

  assert.ok(!existsSync(join(root, "specrune")), "卸载必须清掉旧版副本目录");
  const settings = JSON.parse(readFileSync(join(root, "settings.json"), "utf8"));
  assert.equal(settings.env.KEEP_ME, "1", "用户自己的配置不得被动");
  const left = JSON.stringify(settings.hooks ?? {});
  assert.ok(!left.includes("hook-claude"), `卸载后不该残留本工具命令：${left}`);
});

test("迁移：整机没有 CLI 且非交互时失败，一个宿主文件都不写", () => {
  const home = tempDir("nodeps");
  const root = hostRoots(home).dir;
  seedOldInstall(root);

  const res = run(["install", "--scope", "global", "--dir", root], {
    env: { SPECRUNE_BIN: "", PATH: join(home, "empty-bin") },
  });
  assert.notEqual(res.status, 0);
  assert.match(res.stderr, /未找到可用的共享 CLI/);
  assert.match(res.stderr, /npm i -g specrune@/);
  assert.ok(!existsSync(join(root, "specrune-install.json")), "失败不得留下状态文件");
});
