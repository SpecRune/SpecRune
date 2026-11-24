import test from "node:test";
import assert from "node:assert/strict";

import { mkdirSync, mkdtempSync, rmSync, utimesSync, writeFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { tmpdir } from "node:os";

import { readSessionRecords } from "../lib/index.js";

// record-session-records.test.mjs 锁 req:backend/dsh-panel-state#task-record-read：
// 扫 .specrune/sessions/*.md，按 frontmatter task 匹配任务目录名（历史短名兜底），
// 文件名倒序即时间序；frontmatter 另解析为 meta/body 供面板展开区展示。
// 直接 import 宿主侧纯读取函数，不经过 HTTP 路由。

const makeDir = () => mkdtempSync(join(tmpdir(), "sp-record-session-"));

/** 写文件并顺带把 mtime 钉死，避免用例依赖真实时间的先后。 */
const writeAt = (root, rel, content, seconds) => {
  const abs = join(root, rel);
  mkdirSync(dirname(abs), { recursive: true });
  writeFileSync(abs, content);
  utimesSync(abs, seconds, seconds);
  return abs;
};

const session = (task, body = "# 会话\n") =>
  `---\nschema: 1\nid: x\ntitle: 会话标题\nstatus: Completed\ncreated: 2026-11-23T19:00:00+08:00\ndeveloper: 52mzd\nplatform: dsh\nbranch: master\ntask: ${task}\n---\n\n${body}`;

// 真实 .specrune/sessions 的记录以 CRLF 为主（107/124），夹具必须走同一落盘形态。
const sessionCRLF = (task, body = "### Git Commits\r\n") =>
  `---\r\nschema: 1\r\nid: x\r\ntitle: CRLF 标题\r\nstatus: Completed\r\ncreated: 2026-11-23T19:00:00+08:00\r\ndeveloper: 52mzd\r\nplatform: dsh\r\nbranch: master\r\ntask: ${task}\r\n---\r\n\r\n${body}`;

const EXPECTED_META = {
  title: "会话标题",
  status: "Completed",
  created: "2026-11-23T19:00:00+08:00",
  developer: "52mzd",
  platform: "dsh",
  branch: "master",
};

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
      assert.deepEqual(Object.keys(row).sort(), ["at", "body", "bytes", "content", "meta", "name", "truncated"]);
      assert.match(row.at, /^\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}$/);
      assert.equal(row.truncated, false);
    }
    // frontmatter 解析为 meta/body：body 去掉 frontmatter 段，content 仍保留全文兼容。
    assert.deepEqual(rows[0].meta, EXPECTED_META);
    assert.ok(rows[0].body.startsWith("# 第二次"));
    assert.ok(!rows[0].body.includes("schema:"));
    assert.ok(!rows[0].body.includes("id:"));
    assert.ok(rows[0].content.includes("schema:"));
    assert.ok(rows[0].content.includes("# 第二次"));
    assert.ok(rows[1].content.includes("# 第一次"));
  } finally {
    rmSync(root, { recursive: true, force: true });
  }
});

test("frontmatter 解析后正文从 ### Git Commits 开始，meta 供展开区展示", () => {
  const root = makeDir();
  try {
    writeAt(root, ".specrune/sessions/20261120T100000-aaaa.md",
      session("11-23-panel-record-frontmatter",
        "### Git Commits\n\n| Commit | Message |\n|--------|---------|\n| `abc1234` | fix |\n"),
      1_700_000_100);

    const [row] = readSessionRecords(root, "11-23-panel-record-frontmatter");
    assert.deepEqual(row.meta, EXPECTED_META);
    assert.ok(row.body.startsWith("### Git Commits"));
    assert.ok(!row.body.includes("schema:"));
    assert.ok(!row.body.includes("id:"));
    assert.ok(row.content.includes("schema:"));
  } finally {
    rmSync(root, { recursive: true, force: true });
  }
});

test("CRLF 换行：body 前导空行剥净，meta 正常解析", () => {
  const root = makeDir();
  try {
    // F1：`^\r?\n+` 只吃一组 CRLF，真实 CRLF 文件的 body 会以 "\r\n" 开头。
    writeAt(root, ".specrune/sessions/20261120T100000-aaaa.md",
      sessionCRLF("11-23-panel-record-frontmatter"), 1_700_000_100);

    const [row] = readSessionRecords(root, "11-23-panel-record-frontmatter");
    assert.deepEqual(row.meta, { ...EXPECTED_META, title: "CRLF 标题" });
    assert.ok(!/^[\r\n]/.test(row.body), `body 不应以换行开头：${JSON.stringify(row.body.slice(0, 20))}`);
    assert.ok(row.body.startsWith("### Git Commits"));
    assert.equal(row.body, "### Git Commits\r\n");
    assert.ok(row.content.includes("schema:"));
  } finally {
    rmSync(root, { recursive: true, force: true });
  }
});

test("frontmatter 缺可选 meta 字段时省略空值，body 精确取正文", () => {
  const root = makeDir();
  try {
    writeAt(root, ".specrune/sessions/20261120T100000-aaaa.md",
      "---\nschema: 1\nid: x\ntask: 11-23-panel-record-frontmatter\n---\n\n### Git Commits\n", 1_700_000_100);

    const [row] = readSessionRecords(root, "11-23-panel-record-frontmatter");
    assert.deepEqual(row.meta, {});
    assert.equal(row.body, "### Git Commits\n");
  } finally {
    rmSync(root, { recursive: true, force: true });
  }
});

test("frontmatter 键存在但值为空或纯空白时省略该键，相邻字段保留", () => {
  const root = makeDir();
  try {
    // F2：真实数据 76/124 的 platform: 为空值；`[ \t]*` 保证空值不吞下一行。
    writeAt(root, ".specrune/sessions/20261120T100000-aaaa.md",
      "---\nschema: 1\nid: x\ntitle:   \nstatus:\ndeveloper: \nplatform:\ncreated: 2026-11-23T19:00:00+08:00\nbranch: master\ntask: 11-23-panel-record-frontmatter\n---\n\n### Git Commits\n",
      1_700_000_100);

    const [row] = readSessionRecords(root, "11-23-panel-record-frontmatter");
    assert.deepEqual(row.meta, { created: "2026-11-23T19:00:00+08:00", branch: "master" });
    for (const key of ["title", "status", "developer", "platform"]) {
      assert.ok(!(key in row.meta), `空值键不应出现在 meta：${key}`);
    }
    assert.equal(row.body, "### Git Commits\n");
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
    // 生切按字节：夹具含多字节中文 title，字符数会少于 1 MiB，字节数必须正好 1 MiB。
    assert.equal(Buffer.byteLength(rows[0].content), 1 << 20);
    assert.ok(Buffer.byteLength(rows[0].body) < (1 << 20));
  } finally {
    rmSync(root, { recursive: true, force: true });
  }
});
