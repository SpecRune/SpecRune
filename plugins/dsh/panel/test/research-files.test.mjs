import test from "node:test";
import assert from "node:assert/strict";

import { mkdirSync, mkdtempSync, rmSync, utimesSync, writeFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { tmpdir } from "node:os";

import { readResearchFiles } from "../lib/index.js";

// research-files.test.mjs 锁 req:plugins/dsh-panel-state#task-research-read：
// 任务根 research.md、任务根 research-<slug>.md（历史旧命名）与 research/ 第一层
// .md 进入同一清单；子目录、非 .md、无关文件不读。直接 import 宿主侧纯读取函数，
// 不经过 HTTP 路由，覆盖范围限定在聚合规则本身。

const makeDir = () => mkdtempSync(join(tmpdir(), "sp-research-files-"));

/** 写文件并顺带把 mtime 钉死，避免用例依赖真实时间的先后。 */
const writeAt = (root, rel, content, seconds) => {
  const abs = join(root, rel);
  mkdirSync(dirname(abs), { recursive: true });
  writeFileSync(abs, content);
  utimesSync(abs, seconds, seconds);
  return abs;
};

test("聚合任务根 research.md、research-<slug>.md 与 research/ 第一层 .md", () => {
  const root = makeDir();
  try {
    const base = 1_700_000_000;
    writeAt(root, "research.md", "# root reports\n", base + 10);
    writeAt(root, "research-legacy.md", "# legacy\n", base + 20);
    writeAt(root, "research/topic.md", "# topic\n", base + 30);
    writeAt(root, "research/UPPER.MD", "# upper\n", base + 40);
    // 以下都不该进清单：子目录、非 .md、无关文件。
    writeAt(root, "research/nested/deep.md", "# deep\n", base + 50);
    writeAt(root, "research/notes.txt", "notes\n", base + 60);
    writeAt(root, "unrelated.md", "# unrelated\n", base + 70);

    const rows = readResearchFiles(root);
    assert.deepEqual(rows.map((r) => r.name), ["UPPER.MD", "topic.md", "research-legacy.md", "research.md"]);
    for (const row of rows) {
      assert.deepEqual(Object.keys(row).sort(), ["at", "bytes", "content", "name", "truncated"]);
      assert.match(row.at, /^\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}$/);
      assert.equal(row.truncated, false);
    }
    assert.equal(rows.find((r) => r.name === "research-legacy.md").content, "# legacy\n");
  } finally {
    rmSync(root, { recursive: true, force: true });
  }
});

test("research.md 与 research/ 并存时两者都返回，根文件不被遮蔽", () => {
  const root = makeDir();
  try {
    writeAt(root, "research.md", "# root-only\n", 1_700_000_100);
    writeAt(root, "research/topic.md", "# topic\n", 1_700_000_200);

    const names = readResearchFiles(root).map((r) => r.name).sort();
    assert.deepEqual(names, ["research.md", "topic.md"]);
  } finally {
    rmSync(root, { recursive: true, force: true });
  }
});

test("同名去重：research/ 内版本优先于任务根文件", () => {
  const root = makeDir();
  try {
    // 根文件 mtime 更新：若按 mtime 覆盖会留下根版本，这里要证明目录版本赢。
    writeAt(root, "research.md", "# root\n", 1_700_000_300);
    writeAt(root, "research/research.md", "# from dir\n", 1_700_000_200);

    const rows = readResearchFiles(root);
    assert.equal(rows.length, 1);
    assert.equal(rows[0].name, "research.md");
    assert.equal(rows[0].content, "# from dir\n");
  } finally {
    rmSync(root, { recursive: true, force: true });
  }
});

test("缺 research/ 时仍读任务根文件；超过 1 MiB 按 1 MiB 截断", () => {
  const root = makeDir();
  try {
    writeAt(root, "research.md", "# small\n", 1_700_000_400);
    const big = "a".repeat((1 << 20) + 1024);
    writeAt(root, "research-legacy.md", big, 1_700_000_500);

    const rows = readResearchFiles(root);
    assert.deepEqual(rows.map((r) => r.name).sort(), ["research-legacy.md", "research.md"]);
    const legacy = rows.find((r) => r.name === "research-legacy.md");
    assert.equal(legacy.bytes, big.length);
    assert.equal(legacy.truncated, true);
    assert.equal(legacy.content.length, 1 << 20);
  } finally {
    rmSync(root, { recursive: true, force: true });
  }
});
