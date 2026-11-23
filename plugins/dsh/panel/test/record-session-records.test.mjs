import test from "node:test";
import assert from "node:assert/strict";

import { mkdirSync, mkdtempSync, rmSync, utimesSync, writeFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { tmpdir } from "node:os";

import { readSessionRecords } from "../lib/index.js";

// record-session-records.test.mjs 锁 req:backend/dsh-panel-state#task-record-read：
// 扫 .specrune/sessions/*.md，按 frontmatter task 匹配任务目录名（历史短名兜底），
// 文件名倒序即时间序。直接 import 宿主侧纯读取函数，不经过 HTTP 路由。

const makeDir = () => mkdtempSync(join(tmpdir(), "sp-record-session-"));

/** 写文件并顺带把 mtime 钉死，避免用例依赖真实时间的先后。 */
const writeAt = (root, rel, content, seconds) => {
  const abs = join(root, rel);
  mkdirSync(dirname(abs), { recursive: true });
  writeFileSync(abs, content);
  utimesSync(abs, seconds, seconds);
  return abs;
};

const session = (task, body = "# 会话\n") => `---\nschema: 1\nid: x\ntask: ${task}\n---\n\n${body}`;

test("按任务目录名匹配会话记录，跳过其他任务与空 task", () => {
  const root = makeDir();
  try {
    const base = 1_700_000_000;
    writeAt(root, ".specrune/sessions/20261120T100000-aaaa.md", session("11-23-panel-record-session-records", "# 第一次\n"), base + 10);
    writeAt(root, ".specrune/sessions/20261121T100000-bbbb.md", session("11-23-panel-record-session-records", "# 第二次\n"), base + 20);
    writeAt(root, ".specrune/sessions/20261122T100000-cccc.md", session("11-23-other-task"), base + 30);
    writeAt(root, ".specrune/sessions/20261123T100000-dddd.md", session(""), base + 40);

    const rows = readSessionRecords(root, "11-23-panel-record-session-records");
    assert.deepEqual(rows.map((r) => r.name), ["20261121T100000-bbbb.md", "20261120T100000-aaaa.md"]);
    for (const row of rows) {
      assert.deepEqual(Object.keys(row).sort(), ["at", "bytes", "content", "name", "truncated"]);
      assert.match(row.at, /^\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}$/);
      assert.equal(row.truncated, false);
    }
    assert.ok(rows[0].content.includes("# 第二次"));
    assert.ok(rows[1].content.includes("# 第一次"));
  } finally {
    rmSync(root, { recursive: true, force: true });
  }
});

test("短名兜底：frontmatter 只写 slug 也能匹配", () => {
  const root = makeDir();
  try {
    writeAt(root, ".specrune/sessions/20261120T100000-aaaa.md", session("panel-record-session-records"), 1_700_000_100);
    const rows = readSessionRecords(root, "11-23-panel-record-session-records");
    assert.deepEqual(rows.map((r) => r.name), ["20261120T100000-aaaa.md"]);
  } finally {
    rmSync(root, { recursive: true, force: true });
  }
});

test("缺 id 的畸形记录被跳过", () => {
  const root = makeDir();
  try {
    // disk-format 读侧契约：畸形记录（缺闭合 ---、缺 id）跳过该条，不整体失败。
    writeAt(root, ".specrune/sessions/20261120T100000-aaaa.md",
      "---\nschema: 1\ntask: 11-23-panel-record-session-records\n---\n\n# 无 id\n", 1_700_000_100);
    writeAt(root, ".specrune/sessions/20261121T100000-bbbb.md",
      session("11-23-panel-record-session-records"), 1_700_000_200);

    assert.deepEqual(readSessionRecords(root, "11-23-panel-record-session-records").map((r) => r.name),
      ["20261121T100000-bbbb.md"]);
  } finally {
    rmSync(root, { recursive: true, force: true });
  }
});

test("id 为空值（下一行有 task）时跳过该记录", () => {
  const root = makeDir();
  try {
    // F4：`\s*` 可跨行时，空 id 会把下一行 task 吞成 id 值而误放行。
    writeAt(root, ".specrune/sessions/20261120T100000-aaaa.md",
      "---\nschema: 1\nid:\ntask: 11-23-empty-id\n---\n\n# 空 id\n", 1_700_000_100);

    assert.deepEqual(readSessionRecords(root, "11-23-empty-id"), []);
  } finally {
    rmSync(root, { recursive: true, force: true });
  }
});

test("task 为空值（下一行是任务名）时跳过该记录", () => {
  const root = makeDir();
  try {
    // 同理：空 task 不能把下一行的任务名吞成 task 值。
    writeAt(root, ".specrune/sessions/20261121T100000-bbbb.md",
      "---\nschema: 1\nid: x\ntask:\n11-23-panel-record-session-records\n---\n\n# 空 task\n", 1_700_000_200);

    assert.deepEqual(readSessionRecords(root, "11-23-panel-record-session-records"), []);
  } finally {
    rmSync(root, { recursive: true, force: true });
  }
});

test("按文件名（UTC 时间戳）倒序，与 mtime 先后无关", () => {
  const root = makeDir();
  try {
    // mtime 与文件名顺序相反：若宿主按 mtime 排、或前端再按 at 重排，结果都会翻过来
    // （F3 回归夹具）。
    writeAt(root, ".specrune/sessions/20261119T100000-aaaa.md", session("11-23-panel-record-session-records"), 1_700_000_300);
    writeAt(root, ".specrune/sessions/20261121T100000-cccc.md", session("11-23-panel-record-session-records"), 1_700_000_100);
    writeAt(root, ".specrune/sessions/20261120T100000-bbbb.md", session("11-23-panel-record-session-records"), 1_700_000_200);

    assert.deepEqual(readSessionRecords(root, "11-23-panel-record-session-records").map((r) => r.name),
      ["20261121T100000-cccc.md", "20261120T100000-bbbb.md", "20261119T100000-aaaa.md"]);
  } finally {
    rmSync(root, { recursive: true, force: true });
  }
});

test("缺 sessions 目录返回空数组", () => {
  const root = makeDir();
  try {
    assert.deepEqual(readSessionRecords(root, "11-23-panel-record-session-records"), []);
  } finally {
    rmSync(root, { recursive: true, force: true });
  }
});

test("超过 1 MiB 按 1 MiB 截断", () => {
  const root = makeDir();
  try {
    const big = "a".repeat((1 << 20) + 1024);
    writeAt(root, ".specrune/sessions/20261120T100000-aaaa.md", session("11-23-panel-record-session-records", big), 1_700_000_100);

    const rows = readSessionRecords(root, "11-23-panel-record-session-records");
    assert.equal(rows.length, 1);
    assert.ok(rows[0].bytes > (1 << 20));
    assert.equal(rows[0].truncated, true);
    assert.equal(rows[0].content.length, 1 << 20);
  } finally {
    rmSync(root, { recursive: true, force: true });
  }
});
