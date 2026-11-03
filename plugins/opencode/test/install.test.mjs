import test from "node:test";
import assert from "node:assert/strict";

import { spawnSync } from "node:child_process";
import {
  existsSync,
  mkdirSync,
  mkdtempSync,
  readFileSync,
  readdirSync,
  unlinkSync,
  writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

import { contentHash, templateFiles, PLUGIN_REL } from "../src/install.mjs";

const PKG_ROOT = resolve(dirname(fileURLToPath(import.meta.url)), "..");
const BIN = join(PKG_ROOT, "bin", "specrune-opencode.mjs");

function tempDir(prefix) {
  return mkdtempSync(join(tmpdir(), prefix));
}

function run(args, opts = {}) {
  return spawnSync(process.execPath, [BIN, ...args], {
    encoding: "utf8",
    cwd: opts.cwd ?? PKG_ROOT,
    env: { ...process.env, ...opts.env },
  });
}

function installGlobal(args, opts = {}) {
  return run(["install", "--scope", "global", ...args], opts);
}

function readJson(path) {
  return JSON.parse(readFileSync(path, "utf8"));
}

// 安装器自己的「已知文件」清单直接来自包内资产，测试再枚举一次目录，
// 避免把清单抄成两份后测试只验证自己抄的那份。
function expectedRels() {
  const agents = readdirSync(join(PKG_ROOT, "agents"))
    .filter((n) => n.endsWith(".md"))
    .map((n) => `agents/${n}`);
  const commands = readdirSync(join(PKG_ROOT, "commands"))
    .filter((n) => n.endsWith(".md"))
    .map((n) => `commands/specrune/${n}`);
  return [PLUGIN_REL, ...agents, ...commands].sort();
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

test("contentHash 对 CRLF 与 LF 给出同一哈希", () => {
  assert.equal(contentHash("a\nb\n"), contentHash("a\r\nb\r\n"));
});

test("全新 global 安装：落插件、代理、命令与状态文件", () => {
  const cfg = tempDir("specrune-oc-global-");
  const result = installGlobal(["--dir", cfg]);
  assert.equal(result.status, 0, result.stderr);
  assertInstalled(cfg);
  const plugin = readFileSync(join(cfg, "plugins", "specrune.ts"), "utf8");
  assert.equal(plugin, readFileSync(join(PKG_ROOT, "src", "plugin.ts"), "utf8"));
});

test("status --json 报告已安装文件为 ok", () => {
  const cfg = tempDir("specrune-oc-status-");
  assert.equal(installGlobal(["--dir", cfg]).status, 0);
  const res = run(["status", "--json", "--dir", cfg]);
  assert.equal(res.status, 0, res.stderr);
  const payload = JSON.parse(res.stdout);
  assert.equal(payload.scope, "global");
  assert.equal(payload.installed, true);
  assert.equal(payload.protocol, 1);
  assert.deepEqual(payload.files.map((f) => f.path).sort(), expectedRels());
  assert.ok(payload.files.every((f) => f.state === "ok"), JSON.stringify(payload.files));
});

test("project 安装与 uninstall 清空", () => {
  const project = tempDir("specrune-oc-project-");
  const install = run(["install", "--scope", "project", "--dir", project], { cwd: project });
  assert.equal(install.status, 0, install.stderr);

  for (const rel of expectedRels()) {
    assert.ok(existsSync(join(project, ".opencode", ...rel.split("/"))), `缺项目文件 ${rel}`);
  }
  const statePath = join(project, ".specrune", ".state", "plugins", "opencode.json");
  assert.ok(existsSync(statePath), "缺项目状态文件");

  const uninstall = run(["uninstall", "--scope", "project", "--dir", project], { cwd: project });
  assert.equal(uninstall.status, 0, uninstall.stderr);
  for (const rel of expectedRels()) {
    assert.ok(!existsSync(join(project, ".opencode", ...rel.split("/"))), `未删除 ${rel}`);
  }
  assert.ok(!existsSync(statePath), "状态文件未删除");
  assert.ok(!existsSync(join(project, ".opencode")), ".opencode/ 空目录应被清理");
  assert.ok(!existsSync(join(project, ".specrune", ".state")), ".specrune/.state 空目录应被清理");

  const status = run(["status", "--json", "--scope", "project", "--dir", project], { cwd: project });
  assert.equal(status.status, 0, status.stderr);
  assert.equal(JSON.parse(status.stdout).installed, false);
});

test("--dry-run 只打印计划，不写盘", () => {
  const cfg = tempDir("specrune-oc-dry-");
  const res = run(["install", "--dry-run", "--dir", cfg]);
  assert.equal(res.status, 0, res.stderr);
  assert.match(res.stdout, /\[dry-run\]/);
  assert.ok(!existsSync(join(cfg, "plugins")), "dry-run 不应创建 plugins/");
  assert.ok(!existsSync(join(cfg, "specrune-install.json")), "dry-run 不应写状态文件");
});

test("重复安装是幂等的：不重写、不漂移状态", () => {
  const cfg = tempDir("specrune-oc-idem-");
  assert.equal(installGlobal(["--dir", cfg]).status, 0);
  const before = readJson(join(cfg, "specrune-install.json"));
  const again = installGlobal(["--dir", cfg]);
  assert.equal(again.status, 0, again.stderr);
  assert.match(again.stdout, new RegExp(`未变 ${expectedRels().length}`));
  assert.deepEqual(readJson(join(cfg, "specrune-install.json")), before);
});

test("uninstall 保留用户改过的文件并告警；--force 才删", () => {
  const cfg = tempDir("specrune-oc-keep-");
  assert.equal(installGlobal(["--dir", cfg]).status, 0);
  const plugin = join(cfg, "plugins", "specrune.ts");
  writeFileSync(plugin, "// 用户改动\n", "utf8");

  const keep = run(["uninstall", "--dir", cfg]);
  assert.equal(keep.status, 0, keep.stderr);
  assert.ok(existsSync(plugin), "改过的文件应保留");
  assert.match(keep.stderr, /未删除/);
  assert.ok(!existsSync(join(cfg, "specrune-install.json")), "状态文件应删除");

  const forced = run(["uninstall", "--force", "--dir", cfg]);
  assert.equal(forced.status, 0, forced.stderr);
  assert.ok(!existsSync(plugin), "--force 应删除改过的文件");
});

test("install 默认保留改过的文件，--force 才覆盖", () => {
  const cfg = tempDir("specrune-oc-force-");
  assert.equal(installGlobal(["--dir", cfg]).status, 0);
  const plugin = join(cfg, "plugins", "specrune.ts");
  writeFileSync(plugin, "// 用户改动\n", "utf8");

  const keep = installGlobal(["--dir", cfg]);
  assert.equal(keep.status, 0, keep.stderr);
  assert.equal(readFileSync(plugin, "utf8"), "// 用户改动\n", "未加 --force 不应覆盖");
  assert.match(keep.stderr, /--force/);

  const forced = installGlobal(["--dir", cfg, "--force"]);
  assert.equal(forced.status, 0, forced.stderr);
  assert.equal(
    readFileSync(plugin, "utf8"),
    readFileSync(join(PKG_ROOT, "src", "plugin.ts"), "utf8"),
    "--force 应覆盖为用户改动前的模板",
  );
});

test("uninstall 无状态时只删与当前模板一致的文件", () => {
  const cfg = tempDir("specrune-oc-nostate-");
  assert.equal(installGlobal(["--dir", cfg]).status, 0);
  const plugin = join(cfg, "plugins", "specrune.ts");
  writeFileSync(plugin, "// 用户改动\n", "utf8");
  unlinkSync(join(cfg, "specrune-install.json"));

  const res = run(["uninstall", "--dir", cfg]);
  assert.equal(res.status, 0, res.stderr);
  assert.ok(existsSync(plugin), "无状态时改过的文件应保留");
  assert.match(res.stderr, /未删除/);
  assert.ok(
    !existsSync(join(cfg, "agents", "specrune-check.md")),
    "无状态时与模板一致的文件应删除",
  );
});

test("uninstall 清理损坏的状态文件", () => {
  const cfg = tempDir("specrune-oc-badstate-");
  assert.equal(installGlobal(["--dir", cfg]).status, 0);
  const statePath = join(cfg, "specrune-install.json");
  writeFileSync(statePath, "{ not json", "utf8");

  const res = run(["uninstall", "--dir", cfg]);
  assert.equal(res.status, 0, res.stderr);
  assert.match(res.stderr, /按无状态处理/);
  assert.ok(!existsSync(statePath), "损坏的状态文件应被删除");
});

test("global 安装后检测到项目级同名插件会提示 doctor --fix", () => {
  const project = tempDir("specrune-oc-dup-");
  const cfg = tempDir("specrune-oc-dup-cfg-");
  mkdirSync(join(project, ".specrune"), { recursive: true });
  mkdirSync(join(project, ".opencode", "plugins"), { recursive: true });
  writeFileSync(join(project, ".opencode", "plugins", "specrune.ts"), "// legacy\n", "utf8");

  const res = installGlobal(["--dir", cfg], { cwd: project });
  assert.equal(res.status, 0, res.stderr);
  assert.match(res.stderr, /doctor --fix/);
});

test("用法错误退出码为 2", () => {
  assert.equal(run(["bogus"]).status, 2);
  assert.equal(run(["install", "--scope", "nope"]).status, 2);
});

test("status 无状态时 installed=false", () => {
  const cfg = tempDir("specrune-oc-empty-");
  const res = run(["status", "--json", "--dir", cfg]);
  assert.equal(res.status, 0, res.stderr);
  const payload = JSON.parse(res.stdout);
  assert.equal(payload.installed, false);
  assert.deepEqual(payload.files, []);
});
