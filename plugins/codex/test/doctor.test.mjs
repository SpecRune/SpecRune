import test from "node:test";
import assert from "node:assert/strict";

import { spawnSync } from "node:child_process";
import {
  appendFileSync,
  existsSync,
  mkdirSync,
  mkdtempSync,
  readFileSync,
  readdirSync,
  writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { delimiter, dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const PKG_ROOT = resolve(dirname(fileURLToPath(import.meta.url)), "..");
const REPO_ROOT = resolve(PKG_ROOT, "..", "..");
const CORE_ROOT = join(REPO_ROOT, "core");

function tempDir(prefix) {
  return mkdtempSync(join(tmpdir(), prefix));
}

// findSpecrune 按优先级找 CLI：
//   1. SPECRUNE_BIN（CI/本地显式指定，最快也最可控）；
//   2. `go run ./cmd/specrune`（源码最新；仓库根的 bin/ 可能是上一次构建的旧产物，
//      优先用它会让断言随机地测到旧行为）；
//   3. 仓库根的 bin/specrune[.exe]（没有 Go 时的回退）。
// 都没有就跳过——doctor 的迁移语义归 Go 侧测试无条件覆盖，这里补的是
// 「旧项目文件真的能被 CLI 认出来」的跨语言端到端。
function findSpecrune() {
  const fromEnv = (process.env.SPECRUNE_BIN || "").trim();
  if (fromEnv && existsSync(fromEnv)) {
    return { cmd: fromEnv, prefix: [], cwd: REPO_ROOT };
  }
  const go = spawnSync("go", ["version"], { encoding: "utf8" });
  if (go.status === 0) {
    return { cmd: "go", prefix: ["run", "./cmd/specrune"], cwd: CORE_ROOT };
  }
  const exe = process.platform === "win32" ? "specrune.exe" : "specrune";
  const local = join(REPO_ROOT, "bin", exe);
  if (existsSync(local)) {
    return { cmd: local, prefix: [], cwd: REPO_ROOT };
  }
  return null;
}

// fakeSpecrunePATH 把可发现的 specrune 放到 PATH 最前面：doctor 的 Codex
// 安装预检只做 LookPath，不让它因为测试机没全局安装而污染迁移断言。
function fakeSpecrunePATH() {
  const bin = tempDir("specrune-codex-path-");
  if (process.platform === "win32") {
    writeFileSync(join(bin, "specrune.cmd"), "@exit /b 0\r\n", "utf8");
  } else {
    writeFileSync(join(bin, "specrune"), "#!/bin/sh\nexit 0\n", { mode: 0o755 });
  }
  return `${bin}${delimiter}${process.env.PATH ?? ""}`;
}

function runDoctor(args) {
  const spec = findSpecrune();
  if (!spec) return null;
  return spawnSync(spec.cmd, [...spec.prefix, ...args], {
    encoding: "utf8",
    cwd: spec.cwd,
    env: {
      ...process.env,
      PATH: fakeSpecrunePATH(),
      PATHEXT: process.env.PATHEXT ?? ".COM;.EXE;.BAT;.CMD",
    },
  });
}

function legacyAgents() {
  return readdirSync(join(PKG_ROOT, "agents"))
    .filter((n) => n.endsWith(".toml"))
    .map((n) => ({
      // 旧 CLI 用 TOML 的 name 字段做文件名：specrune_implement.toml。
      rel: `agents/${n.replace("specrune-", "specrune_")}`,
      content: readFileSync(join(PKG_ROOT, "agents", n), "utf8"),
    }));
}

// writeLegacyProject 造一份旧版 `init --codex` 的项目落位：agents 用旧下划线
// 文件名（内容与插件包一致，迁移期与 Go embed 逐字节相同），hooks 用包内模板
// 再叠一个用户组，验证键级擦除只动本工具条目。
function writeLegacyProject(root) {
  for (const agent of legacyAgents()) {
    const dest = join(root, ".codex", ...agent.rel.split("/"));
    mkdirSync(dirname(dest), { recursive: true });
    writeFileSync(dest, agent.content, "utf8");
  }
  const hooks = JSON.parse(readFileSync(join(PKG_ROOT, "hooks.json"), "utf8"));
  hooks.description = "mine";
  hooks.hooks.Stop = [{ hooks: [{ type: "command", command: "echo stop" }] }];
  writeFileSync(
    join(root, ".codex", "hooks.json"),
    JSON.stringify(hooks, null, 2) + "\n",
    "utf8",
  );
  return legacyAgents().map((a) => a.rel);
}

function countStatus(list, status) {
  return list.filter((f) => f.status === status).length;
}

test("doctor --json 报告旧 Codex agents/hooks；--fix 删除/擦除", (t) => {
  const spec = findSpecrune();
  if (!spec) {
    t.skip("未找到 specrune 或 go：跳过跨语言 doctor 端到端");
    return;
  }

  const project = tempDir("specrune-codex-doctor-");
  mkdirSync(join(project, ".specrune"), { recursive: true });
  const files = writeLegacyProject(project);
  const modifiedRel = "agents/specrune_check.toml";
  appendFileSync(join(project, ".codex", ...modifiedRel.split("/")), "\n# 用户改动\n");

  const report = runDoctor(["doctor", "--json", "--repo", project]);
  assert.ok(report, "doctor 应可运行");
  const before = JSON.parse(report.stdout);
  const total = files.length + 1; // 自有 agents + hooks.json
  assert.equal(before.legacyPlugins.length, total, JSON.stringify(before.legacyPlugins));
  assert.equal(
    countStatus(before.legacyPlugins, "found"),
    total - 1,
    JSON.stringify(before.legacyPlugins),
  );
  assert.equal(
    countStatus(before.legacyPlugins, "modified"),
    1,
    JSON.stringify(before.legacyPlugins),
  );
  assert.ok(
    before.warnings.some((w) => w.includes(modifiedRel) && w.includes("保留")),
    before.warnings.join("\n"),
  );

  const fix = runDoctor(["doctor", "--fix", "--json", "--repo", project]);
  const after = JSON.parse(fix.stdout);
  assert.equal(
    countStatus(after.legacyPlugins, "removed"),
    total - 1,
    JSON.stringify(after.legacyPlugins),
  );
  assert.equal(
    countStatus(after.legacyPlugins, "modified"),
    1,
    JSON.stringify(after.legacyPlugins),
  );

  for (const rel of files) {
    const abs = join(project, ".codex", ...rel.split("/"));
    if (rel === modifiedRel) {
      assert.ok(existsSync(abs), "改过的文件必须保留");
    } else {
      assert.ok(!existsSync(abs), `哈希一致的文件应删除：${rel}`);
    }
  }

  // hooks 只擦本工具条目，用户 description 与 Stop hook 保留。
  const hooks = JSON.parse(readFileSync(join(project, ".codex", "hooks.json"), "utf8"));
  assert.equal(hooks.description, "mine");
  assert.ok(hooks.hooks.Stop, "用户的 Stop hooks 必须保留");
  assert.equal(JSON.stringify(hooks).includes("specrune codex-hook"), false);
  // agents/ 因保留文件仍在。
  assert.ok(existsSync(join(project, ".codex", "agents")));
});

test("doctor --fix 不覆盖非法 JSON 的 hooks", (t) => {
  const spec = findSpecrune();
  if (!spec) {
    t.skip("未找到 specrune 或 go：跳过跨语言 doctor 端到端");
    return;
  }

  const project = tempDir("specrune-codex-doctor-badjson-");
  mkdirSync(join(project, ".specrune"), { recursive: true });
  mkdirSync(join(project, ".codex"), { recursive: true });
  const broken =
    '{"hooks": {"SessionStart": [{"hooks": [{"command": "specrune codex-hook"}]}], broken';
  writeFileSync(join(project, ".codex", "hooks.json"), broken, "utf8");

  const fix = runDoctor(["doctor", "--fix", "--json", "--repo", project]);
  const after = JSON.parse(fix.stdout);
  assert.equal(
    countStatus(after.legacyPlugins, "modified"),
    1,
    JSON.stringify(after.legacyPlugins),
  );
  assert.equal(readFileSync(join(project, ".codex", "hooks.json"), "utf8"), broken);
});

test("doctor --fix 不擦除新插件安装的 hooks", (t) => {
  const spec = findSpecrune();
  if (!spec) {
    t.skip("未找到 specrune 或 go：跳过跨语言 doctor 端到端");
    return;
  }

  const project = tempDir("specrune-codex-doctor-plugin-");
  mkdirSync(join(project, ".specrune", ".state", "plugins"), { recursive: true });
  for (const file of readdirSync(join(PKG_ROOT, "agents")).filter((n) => n.endsWith(".toml"))) {
    const dest = join(project, ".codex", "agents", file);
    mkdirSync(dirname(dest), { recursive: true });
    writeFileSync(dest, readFileSync(join(PKG_ROOT, "agents", file)), "utf8");
  }
  mkdirSync(join(project, ".codex"), { recursive: true });
  writeFileSync(
    join(project, ".codex", "hooks.json"),
    readFileSync(join(PKG_ROOT, "hooks.json"), "utf8"),
    "utf8",
  );
  writeFileSync(
    join(project, ".specrune", ".state", "plugins", "codex.json"),
    JSON.stringify({ protocol: 1, version: "0.1.0", files: [] }, null, 2) + "\n",
    "utf8",
  );

  const before = readFileSync(join(project, ".codex", "hooks.json"), "utf8");
  const fix = runDoctor(["doctor", "--fix", "--json", "--repo", project]);
  const after = JSON.parse(fix.stdout);
  assert.deepEqual(after.legacyPlugins, [], JSON.stringify(after.legacyPlugins));
  assert.equal(readFileSync(join(project, ".codex", "hooks.json"), "utf8"), before);
});
