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

import {
  contentHash,
  mergeSettings,
  scrubSettings,
  templateFiles,
  EXTENSION_MOUNT,
  PROMPTS_MOUNT,
} from "../src/install.mjs";

const PKG_ROOT = resolve(dirname(fileURLToPath(import.meta.url)), "..");
const BIN = join(PKG_ROOT, "bin", "specrune-pi.mjs");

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

// 安装器的「已知文件」清单直接来自包内资产，测试再枚举一次目录，
// 避免把清单抄成两份后测试只验证自己抄的那份。
function expectedRels() {
  const agents = readdirSync(join(PKG_ROOT, "agents"))
    .filter((n) => n.endsWith(".md"))
    .map((n) => `agents/${n}`);
  const prompts = readdirSync(join(PKG_ROOT, "prompts"))
    .filter((n) => n.endsWith(".md"))
    .map((n) => `prompts/specrune-${n}`);
  return ["extensions/specrune/index.ts", ...agents, ...prompts].sort();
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

test("mergeSettings 只补本工具挂载并保留用户键与顺序", () => {
  const raw = JSON.stringify({
    model: "opus",
    extensions: ["./extensions/mine.ts"],
    prompts: ["./other"],
  });
  const merged = mergeSettings(raw);
  assert.equal(merged.changed, true, merged.error);
  const doc = JSON.parse(merged.content);
  assert.deepEqual(doc.extensions, [EXTENSION_MOUNT, "./extensions/mine.ts"]);
  assert.deepEqual(doc.prompts, [PROMPTS_MOUNT, "./other"]);
  assert.equal(doc.model, "opus");
  // 幂等：对结果再合并必须逐字节不变。
  const twice = mergeSettings(merged.content);
  assert.equal(twice.changed, false);
  assert.equal(twice.content, merged.content);
});

test("scrubSettings 摘掉本工具条目，空数组删键", () => {
  const raw = JSON.stringify({
    extensions: [EXTENSION_MOUNT],
    prompts: [PROMPTS_MOUNT, "./mine"],
    model: "opus",
  });
  const scrubbed = scrubSettings(raw);
  assert.equal(scrubbed.changed, true, scrubbed.error);
  const doc = JSON.parse(scrubbed.content);
  assert.equal("extensions" in doc, false, "空数组对应的键应删除");
  assert.deepEqual(doc.prompts, ["./mine"]);
  assert.equal(doc.model, "opus");
});

test("全新 global 安装：落扩展、代理、prompts、settings 与状态", () => {
  const root = tempDir("specrune-pi-global-");
  const result = installGlobal(["--dir", root]);
  assert.equal(result.status, 0, result.stderr);
  assertInstalled(root);

  const extension = readFileSync(join(root, "extensions", "specrune", "index.ts"), "utf8");
  assert.equal(extension, readFileSync(join(PKG_ROOT, "src", "extension.ts"), "utf8"));

  const settings = readJson(join(root, "settings.json"));
  assert.deepEqual(settings.extensions, [EXTENSION_MOUNT]);
  assert.deepEqual(settings.prompts, [PROMPTS_MOUNT]);
});

test("status --json 报告已安装文件为 ok 与 settings 挂载", () => {
  const root = tempDir("specrune-pi-status-");
  assert.equal(installGlobal(["--dir", root]).status, 0);
  const res = run(["status", "--json", "--dir", root]);
  assert.equal(res.status, 0, res.stderr);
  const payload = JSON.parse(res.stdout);
  assert.equal(payload.scope, "global");
  assert.equal(payload.installed, true);
  assert.equal(payload.protocol, 1);
  assert.deepEqual(payload.files.map((f) => f.path).sort(), expectedRels());
  assert.ok(payload.files.every((f) => f.state === "ok"), JSON.stringify(payload.files));
  assert.equal(payload.settings.extensionMount, true);
});

test("project 安装与 uninstall：settings 擦除后用户键保留", () => {
  const project = tempDir("specrune-pi-project-");
  const settingsPath = join(project, ".pi", "settings.json");
  mkdirSync(join(project, ".pi"), { recursive: true });
  writeFileSync(
    settingsPath,
    JSON.stringify({ model: "opus", extensions: ["./extensions/mine.ts"] }, null, 2) + "\n",
    "utf8",
  );

  const install = run(["install", "--scope", "project", "--dir", project], { cwd: project });
  assert.equal(install.status, 0, install.stderr);
  for (const rel of expectedRels()) {
    assert.ok(existsSync(join(project, ".pi", ...rel.split("/"))), `缺项目文件 ${rel}`);
  }
  const merged = readJson(settingsPath);
  assert.deepEqual(merged.extensions, [EXTENSION_MOUNT, "./extensions/mine.ts"]);
  assert.deepEqual(merged.prompts, [PROMPTS_MOUNT]);
  assert.equal(merged.model, "opus");

  const statePath = join(project, ".specrune", ".state", "plugins", "pi.json");
  assert.ok(existsSync(statePath), "缺项目状态文件");

  const uninstall = run(["uninstall", "--scope", "project", "--dir", project], { cwd: project });
  assert.equal(uninstall.status, 0, uninstall.stderr);
  for (const rel of expectedRels()) {
    assert.ok(!existsSync(join(project, ".pi", ...rel.split("/"))), `未删除 ${rel}`);
  }
  assert.ok(!existsSync(statePath), "状态文件未删除");
  // settings.json 仍有用户键，所以 .pi/ 本身会留下；我方目录必须清空。
  assert.ok(existsSync(settingsPath), "有用户键时 settings.json 应保留");
  for (const dir of ["extensions", "agents", "prompts"]) {
    assert.ok(!existsSync(join(project, ".pi", dir)), `.pi/${dir}/ 应清理`);
  }
  assert.ok(!existsSync(join(project, ".specrune", ".state")), ".specrune/.state 空目录应被清理");

  const kept = readJson(settingsPath);
  assert.deepEqual(kept.extensions, ["./extensions/mine.ts"]);
  assert.equal("prompts" in kept, false);
  assert.equal(kept.model, "opus");

  const status = run(["status", "--json", "--scope", "project", "--dir", project], { cwd: project });
  assert.equal(status.status, 0, status.stderr);
  assert.equal(JSON.parse(status.stdout).installed, false);
});

test("用户已有 extensions/prompts 条目时只补本工具条目", () => {
  const root = tempDir("specrune-pi-user-");
  const settingsPath = join(root, "settings.json");
  const raw = JSON.stringify(
    { extensions: ["./extensions/mine.ts"], prompts: ["./other"], mine: { a: 1 } },
    null,
    2,
  );
  writeFileSync(settingsPath, raw, "utf8");

  assert.equal(installGlobal(["--dir", root]).status, 0);
  const doc = readJson(settingsPath);
  assert.deepEqual(doc.extensions, [EXTENSION_MOUNT, "./extensions/mine.ts"]);
  assert.deepEqual(doc.prompts, [PROMPTS_MOUNT, "./other"]);
  assert.deepEqual(doc.mine, { a: 1 });
});

test("非法 JSON 不被覆盖，安装仍继续并告警", () => {
  const root = tempDir("specrune-pi-badjson-");
  const settingsPath = join(root, "settings.json");
  const broken = '{"extensions": ["./extensions/specrune/index.ts"], broken';
  writeFileSync(settingsPath, broken, "utf8");

  const res = installGlobal(["--dir", root]);
  assert.equal(res.status, 0, res.stderr);
  assert.match(res.stderr, /保留原文件/);
  assert.equal(readFileSync(settingsPath, "utf8"), broken, "非法 JSON 必须原样保留");
  // 自有文件仍然装好：settings 坏掉不该让扩展缺失。
  assert.ok(existsSync(join(root, "extensions", "specrune", "index.ts")));
});

test("--dry-run 只打印计划，不写盘", () => {
  const root = tempDir("specrune-pi-dry-");
  const res = run(["install", "--dry-run", "--dir", root]);
  assert.equal(res.status, 0, res.stderr);
  assert.match(res.stdout, /\[dry-run\]/);
  assert.ok(!existsSync(join(root, "extensions")), "dry-run 不应创建 extensions/");
  assert.ok(!existsSync(join(root, "settings.json")), "dry-run 不应创建 settings.json");
  assert.ok(!existsSync(join(root, "specrune-install.json")), "dry-run 不应写状态文件");
});

test("重复安装是幂等的：不重写、不漂移状态与 settings", () => {
  const root = tempDir("specrune-pi-idem-");
  assert.equal(installGlobal(["--dir", root]).status, 0);
  const before = readJson(join(root, "specrune-install.json"));
  const settingsBefore = readFileSync(join(root, "settings.json"), "utf8");
  const again = installGlobal(["--dir", root]);
  assert.equal(again.status, 0, again.stderr);
  assert.match(again.stdout, new RegExp(`未变 ${expectedRels().length}`));
  assert.deepEqual(readJson(join(root, "specrune-install.json")), before);
  assert.equal(readFileSync(join(root, "settings.json"), "utf8"), settingsBefore);
});

test("install 默认保留改过的文件，--force 才覆盖", () => {
  const root = tempDir("specrune-pi-force-");
  assert.equal(installGlobal(["--dir", root]).status, 0);
  const extension = join(root, "extensions", "specrune", "index.ts");
  writeFileSync(extension, "// 用户改动\n", "utf8");

  const keep = installGlobal(["--dir", root]);
  assert.equal(keep.status, 0, keep.stderr);
  assert.equal(readFileSync(extension, "utf8"), "// 用户改动\n", "未加 --force 不应覆盖");
  assert.match(keep.stderr, /--force/);

  const forced = installGlobal(["--dir", root, "--force"]);
  assert.equal(forced.status, 0, forced.stderr);
  assert.equal(
    readFileSync(extension, "utf8"),
    readFileSync(join(PKG_ROOT, "src", "extension.ts"), "utf8"),
    "--force 应覆盖为用户改动前的模板",
  );
});

test("uninstall 保留用户改过的文件并告警；--force 才删", () => {
  const root = tempDir("specrune-pi-keep-");
  assert.equal(installGlobal(["--dir", root]).status, 0);
  const extension = join(root, "extensions", "specrune", "index.ts");
  writeFileSync(extension, "// 用户改动\n", "utf8");

  const keep = run(["uninstall", "--dir", root]);
  assert.equal(keep.status, 0, keep.stderr);
  assert.ok(existsSync(extension), "改过的文件应保留");
  assert.match(keep.stderr, /未删除/);
  assert.ok(!existsSync(join(root, "specrune-install.json")), "状态文件应删除");

  const forced = run(["uninstall", "--force", "--dir", root]);
  assert.equal(forced.status, 0, forced.stderr);
  assert.ok(!existsSync(extension), "--force 应删除改过的文件");
});

test("uninstall 无状态时只删与当前模板一致的文件", () => {
  const root = tempDir("specrune-pi-nostate-");
  assert.equal(installGlobal(["--dir", root]).status, 0);
  const extension = join(root, "extensions", "specrune", "index.ts");
  writeFileSync(extension, "// 用户改动\n", "utf8");
  unlinkSync(join(root, "specrune-install.json"));

  const res = run(["uninstall", "--dir", root]);
  assert.equal(res.status, 0, res.stderr);
  assert.ok(existsSync(extension), "无状态时改过的文件应保留");
  assert.match(res.stderr, /未删除/);
  assert.ok(
    !existsSync(join(root, "agents", "specrune-check.md")),
    "无状态时与模板一致的文件应删除",
  );
});

test("uninstall 不摘用户自己的 ./prompts 挂载", () => {
  // `./prompts` 是 Pi 的约定俗成名：用户可能自己挂了这个目录。没有本工具的
  // prompts 文件作证据时，uninstall 只能摘扩展挂载，不能动 prompts。
  const project = tempDir("specrune-pi-user-prompts-");
  const settingsPath = join(project, ".pi", "settings.json");
  mkdirSync(join(project, ".pi"), { recursive: true });
  const raw = JSON.stringify({ prompts: [PROMPTS_MOUNT], model: "opus" }, null, 2) + "\n";
  writeFileSync(settingsPath, raw, "utf8");

  const res = run(["uninstall", "--scope", "project", "--dir", project], { cwd: project });
  assert.equal(res.status, 0, res.stderr);
  assert.equal(readFileSync(settingsPath, "utf8"), raw, "用户的 prompts 挂载必须原样保留");
});

test("uninstall 有本工具 prompts 文件时摘掉 ./prompts", () => {
  const project = tempDir("specrune-pi-own-prompts-");
  const settingsPath = join(project, ".pi", "settings.json");
  mkdirSync(join(project, ".pi"), { recursive: true });
  writeFileSync(settingsPath, JSON.stringify({ model: "opus" }, null, 2) + "\n", "utf8");

  assert.equal(run(["install", "--scope", "project", "--dir", project], { cwd: project }).status, 0);
  assert.deepEqual(readJson(settingsPath).prompts, [PROMPTS_MOUNT]);

  const res = run(["uninstall", "--scope", "project", "--dir", project], { cwd: project });
  assert.equal(res.status, 0, res.stderr);
  const kept = readJson(settingsPath);
  assert.equal("prompts" in kept, false, "本工具的 prompts 挂载应被摘掉");
  assert.equal(kept.model, "opus");
});

test("uninstall 清理损坏的状态文件", () => {
  const root = tempDir("specrune-pi-badstate-");
  assert.equal(installGlobal(["--dir", root]).status, 0);
  const statePath = join(root, "specrune-install.json");
  writeFileSync(statePath, "{ not json", "utf8");

  const res = run(["uninstall", "--dir", root]);
  assert.equal(res.status, 0, res.stderr);
  assert.match(res.stderr, /按无状态处理/);
  assert.ok(!existsSync(statePath), "损坏的状态文件应被删除");
});

test("global 安装后检测到项目级旧扩展会提示 doctor --fix", () => {
  const project = tempDir("specrune-pi-dup-");
  const root = tempDir("specrune-pi-dup-cfg-");
  mkdirSync(join(project, ".specrune"), { recursive: true });
  mkdirSync(join(project, ".pi", "extensions", "specrune"), { recursive: true });
  writeFileSync(join(project, ".pi", "extensions", "specrune", "index.ts"), "// legacy\n", "utf8");

  const res = installGlobal(["--dir", root], { cwd: project });
  assert.equal(res.status, 0, res.stderr);
  assert.match(res.stderr, /doctor --fix/);
});

test("project 安装后检测到全局扩展会提示改用 global", () => {
  const project = tempDir("specrune-pi-dup-project-");
  const home = tempDir("specrune-pi-fake-home-");
  mkdirSync(join(home, ".pi", "agent", "extensions", "specrune"), { recursive: true });
  writeFileSync(join(home, ".pi", "agent", "extensions", "specrune", "index.ts"), "// global\n", "utf8");

  const res = run(["install", "--scope", "project", "--dir", project], {
    cwd: project,
    // os.homedir() 在 Windows 读 USERPROFILE、POSIX 读 HOME；两个都改，
    // 测试才不会碰真实的 ~/.pi/agent。
    env: { HOME: home, USERPROFILE: home },
  });
  assert.equal(res.status, 0, res.stderr);
  assert.match(res.stderr, /重复加载/);
  assert.match(res.stderr, /--scope global/);
});

test("用法错误退出码为 2", () => {
  assert.equal(run(["bogus"]).status, 2);
  assert.equal(run(["install", "--scope", "nope"]).status, 2);
});

test("status 无状态时 installed=false", () => {
  const root = tempDir("specrune-pi-empty-");
  const res = run(["status", "--json", "--dir", root]);
  assert.equal(res.status, 0, res.stderr);
  const payload = JSON.parse(res.stdout);
  assert.equal(payload.installed, false);
  assert.deepEqual(payload.files, []);
});
