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
import { dirname, join, resolve } from "node:path";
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
// 「安装器产出的文件真的能被 CLI 认出来」的跨语言端到端。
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

function runDoctor(args) {
  const spec = findSpecrune();
  if (!spec) return null;
  return spawnSync(spec.cmd, [...spec.prefix, ...args], {
    encoding: "utf8",
    cwd: spec.cwd,
  });
}

function packageRels() {
  const agents = readdirSync(join(PKG_ROOT, "agents"))
    .filter((n) => n.endsWith(".md"))
    .map((n) => `agents/${n}`);
  const commands = readdirSync(join(PKG_ROOT, "commands"))
    .filter((n) => n.endsWith(".md"))
    .map((n) => `commands/${n}`);
  const skills = [];
  const walk = (dir, prefix) => {
    for (const entry of readdirSync(dir, { withFileTypes: true }).sort((a, b) =>
      a.name < b.name ? -1 : a.name > b.name ? 1 : 0,
    )) {
      const rel = `${prefix}/${entry.name}`;
      if (entry.isDirectory()) walk(join(dir, entry.name), rel);
      else skills.push(rel);
    }
  };
  for (const name of readdirSync(join(PKG_ROOT, "skills")).sort()) {
    walk(join(PKG_ROOT, "skills", name), `skills/${name}`);
  }
  return [...agents, ...commands, ...skills].sort();
}

// copyLegacyProject 造一份旧版 `init --claude` 的项目落位：agents、commands、
// skills 直接取自插件包（迁移期它们与 Go embed 逐字节一致），settings 用
// 包内模板再叠用户键，验证键级擦除只动本工具条目。
function copyLegacyProject(root) {
  const rels = packageRels();
  for (const rel of rels) {
    const dest = join(root, ".claude", ...rel.split("/"));
    mkdirSync(dirname(dest), { recursive: true });
    writeFileSync(dest, readFileSync(join(PKG_ROOT, ...rel.split("/"))));
  }
  const settings = JSON.parse(readFileSync(join(PKG_ROOT, "settings.json"), "utf8"));
  settings.model = "opus";
  settings.hooks.Stop = [{ hooks: [{ type: "command", command: "echo stop" }] }];
  writeFileSync(
    join(root, ".claude", "settings.json"),
    JSON.stringify(settings, null, 2) + "\n",
    "utf8",
  );
  return rels;
}

test("doctor --json 报告项目级旧 Claude 文件与 settings 挂载；--fix 删除/擦除", (t) => {
  const spec = findSpecrune();
  if (!spec) {
    t.skip("未找到 specrune 或 go：跳过跨语言 doctor 端到端");
    return;
  }

  const project = tempDir("specrune-claude-doctor-");
  mkdirSync(join(project, ".specrune"), { recursive: true });
  const files = copyLegacyProject(project);
  const total = files.length + 1; // 自有文件 + settings

  const modifiedRel = "agents/specrune-check.md";
  appendFileSync(join(project, ".claude", ...modifiedRel.split("/")), "\n<!-- 用户改动 -->\n");

  const report = runDoctor(["doctor", "--json", "--repo", project]);
  assert.equal(report.status, 0, report.stderr);
  const before = JSON.parse(report.stdout);
  assert.equal(before.legacyPlugins.length, total, JSON.stringify(before.legacyPlugins));
  assert.equal(
    before.legacyPlugins.filter((f) => f.status === "found").length,
    total - 1,
    JSON.stringify(before.legacyPlugins),
  );
  assert.equal(
    before.legacyPlugins.filter((f) => f.status === "modified").length,
    1,
    JSON.stringify(before.legacyPlugins),
  );
  assert.ok(
    before.warnings.some((w) => w.includes(modifiedRel) && w.includes("保留")),
    before.warnings.join("\n"),
  );

  const fix = runDoctor(["doctor", "--fix", "--json", "--repo", project]);
  assert.equal(fix.status, 0, fix.stderr);
  const after = JSON.parse(fix.stdout);
  assert.equal(
    after.legacyPlugins.filter((f) => f.status === "removed").length,
    total - 1,
    JSON.stringify(after.legacyPlugins),
  );
  assert.equal(
    after.legacyPlugins.filter((f) => f.status === "modified").length,
    1,
    JSON.stringify(after.legacyPlugins),
  );
  assert.equal(after.fixed.length, total - 1, JSON.stringify(after.fixed));

  for (const rel of files) {
    const abs = join(project, ".claude", ...rel.split("/"));
    if (rel === modifiedRel) {
      assert.ok(existsSync(abs), "改过的文件必须保留");
    } else {
      assert.ok(!existsSync(abs), `哈希一致的文件应删除：${rel}`);
    }
  }

  // settings 只擦本工具条目，用户键与用户 hook 保留。
  const settings = JSON.parse(readFileSync(join(project, ".claude", "settings.json"), "utf8"));
  assert.equal(settings.model, "opus");
  assert.ok(settings.hooks.Stop, "用户的 Stop hooks 必须保留");
  assert.equal(JSON.stringify(settings).includes("specrune hook-claude"), false);
  assert.equal("CLAUDE_BASH_MAINTAIN_PROJECT_WORKING_DIR" in (settings.env ?? {}), false);

  // 清理空目录：agents/ 因保留文件仍在，skills/ 应消失。
  assert.ok(!existsSync(join(project, ".claude", "commands")), "commands/ 应清理");
  assert.ok(!existsSync(join(project, ".claude", "skills")), "skills/ 应清理");
  assert.ok(existsSync(join(project, ".claude", "agents")), "agents/ 仍有保留文件");
});

test("doctor --fix 不覆盖非法 JSON 的 settings", (t) => {
  const spec = findSpecrune();
  if (!spec) {
    t.skip("未找到 specrune 或 go：跳过跨语言 doctor 端到端");
    return;
  }

  const project = tempDir("specrune-claude-doctor-badjson-");
  mkdirSync(join(project, ".specrune"), { recursive: true });
  mkdirSync(join(project, ".claude"), { recursive: true });
  const broken =
    '{"hooks": {"SessionStart": [{"hooks": [{"command": "specrune hook-claude"}]}], broken';
  writeFileSync(join(project, ".claude", "settings.json"), broken, "utf8");

  const fix = runDoctor(["doctor", "--fix", "--json", "--repo", project]);
  assert.equal(fix.status, 0, fix.stderr);
  const after = JSON.parse(fix.stdout);
  assert.equal(
    after.legacyPlugins.filter((f) => f.status === "modified").length,
    1,
    JSON.stringify(after.legacyPlugins),
  );
  assert.equal(readFileSync(join(project, ".claude", "settings.json"), "utf8"), broken);
});
