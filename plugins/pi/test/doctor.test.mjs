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

// copyLegacyProject 造一份旧版 `init --pi` 的项目落位。文件直接取自插件包，
// 迁移期它们与 Go embed 逐字节一致（Go 侧同步测试守住）。
// 旧项目夹具必须用「冻结的上一版扩展」，不能用当前包里的 src/extension.ts：
// P2 之后扩展已加入全局 agent 目录回退，当前内容不再等于旧 CLI 写下的文件。
// 冻结副本由 Go 侧的迁移判据共用，P5 删除。
const LEGACY_EXTENSION = join(
  CORE_ROOT,
  "internal",
  "specrune",
  "piplatform",
  "legacy",
  "extension-v1.ts",
);

function copyLegacyProject(root) {
  const files = [
    { rel: "extensions/specrune/index.ts", src: LEGACY_EXTENSION },
    ...readdirSync(join(PKG_ROOT, "agents"))
      .filter((n) => n.endsWith(".md"))
      .map((n) => ({ rel: `agents/${n}`, src: join(PKG_ROOT, "agents", n) })),
    ...readdirSync(join(PKG_ROOT, "prompts"))
      .filter((n) => n.endsWith(".md"))
      .map((n) => ({ rel: `prompts/specrune-${n}`, src: join(PKG_ROOT, "prompts", n) })),
  ];
  for (const file of files) {
    const dest = join(root, ".pi", ...file.rel.split("/"));
    mkdirSync(dirname(dest), { recursive: true });
    writeFileSync(dest, readFileSync(file.src));
  }
  writeFileSync(
    join(root, ".pi", "settings.json"),
    JSON.stringify(
      { extensions: ["./extensions/specrune/index.ts"], prompts: ["./prompts"], model: "opus" },
      null,
      2,
    ) + "\n",
    "utf8",
  );
  return files;
}

test("doctor --json 报告项目级旧 Pi 文件与 settings 挂载；--fix 删除/擦除", (t) => {
  const spec = findSpecrune();
  if (!spec) {
    t.skip("未找到 specrune 或 go：跳过跨语言 doctor 端到端");
    return;
  }

  const project = tempDir("specrune-pi-doctor-");
  mkdirSync(join(project, ".specrune"), { recursive: true });
  const files = copyLegacyProject(project);
  assert.equal(files.length, 7, "旧项目夹具应含 1 扩展 + 3 代理 + 3 prompts");

  const modifiedRel = "agents/specrune-check.md";
  appendFileSync(join(project, ".pi", ...modifiedRel.split("/")), "\n<!-- 用户改动 -->\n");

  const report = runDoctor(["doctor", "--json", "--repo", project]);
  assert.equal(report.status, 0, report.stderr);
  const before = JSON.parse(report.stdout);
  assert.equal(before.legacyPlugins.length, 8, JSON.stringify(before.legacyPlugins));
  assert.equal(
    before.legacyPlugins.filter((f) => f.status === "found").length,
    7,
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
    7,
    JSON.stringify(after.legacyPlugins),
  );
  assert.equal(
    after.legacyPlugins.filter((f) => f.status === "modified").length,
    1,
    JSON.stringify(after.legacyPlugins),
  );
  assert.equal(after.fixed.length, 7, JSON.stringify(after.fixed));

  for (const rel of files.map((f) => f.rel)) {
    const abs = join(project, ".pi", ...rel.split("/"));
    if (rel === modifiedRel) {
      assert.ok(existsSync(abs), "改过的文件必须保留");
    } else {
      assert.ok(!existsSync(abs), `哈希一致的文件应删除：${rel}`);
    }
  }

  // settings 只擦本工具挂载，用户键保留。
  const settings = JSON.parse(readFileSync(join(project, ".pi", "settings.json"), "utf8"));
  assert.equal("extensions" in settings, false);
  assert.equal("prompts" in settings, false);
  assert.equal(settings.model, "opus");

  // 清理空目录：扩展与 prompts 目录消失，代理目录因保留文件仍在。
  assert.ok(!existsSync(join(project, ".pi", "extensions")), "extensions/ 应清理");
  assert.ok(!existsSync(join(project, ".pi", "prompts")), "prompts/ 应清理");
  assert.ok(existsSync(join(project, ".pi", "agents")), "agents/ 仍有保留文件");
});

test("doctor --fix 不覆盖非法 JSON 的 settings", (t) => {
  const spec = findSpecrune();
  if (!spec) {
    t.skip("未找到 specrune 或 go：跳过跨语言 doctor 端到端");
    return;
  }

  const project = tempDir("specrune-pi-doctor-badjson-");
  mkdirSync(join(project, ".specrune"), { recursive: true });
  mkdirSync(join(project, ".pi"), { recursive: true });
  const broken = '{"extensions": ["./extensions/specrune/index.ts"], broken';
  writeFileSync(join(project, ".pi", "settings.json"), broken, "utf8");

  const fix = runDoctor(["doctor", "--fix", "--json", "--repo", project]);
  assert.equal(fix.status, 0, fix.stderr);
  const after = JSON.parse(fix.stdout);
  assert.equal(
    after.legacyPlugins.filter((f) => f.status === "modified").length,
    1,
    JSON.stringify(after.legacyPlugins),
  );
  assert.equal(readFileSync(join(project, ".pi", "settings.json"), "utf8"), broken);
});
