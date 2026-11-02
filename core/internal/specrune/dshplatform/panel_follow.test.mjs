// 面板跟随信号回归（node --test）：状态文件写入、同值跳过、失败不抛。
import test from "node:test";
import assert from "node:assert/strict";
import { mkdtempSync, readFileSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { createActiveRepoRecorder } from "./panel_follow.js";

const noop = () => {};

test("写入状态文件，内容为仓库根加换行", () => {
  const dir = mkdtempSync(join(tmpdir(), "specrune-follow-"));
  const record = createActiveRepoRecorder(dir, noop);
  record("/tmp/proj-a");
  assert.equal(readFileSync(join(dir, "state", "active-repo"), "utf8"), "/tmp/proj-a\n");
});

test("同值跳过：不重复落盘", () => {
  const dir = mkdtempSync(join(tmpdir(), "specrune-follow-"));
  const file = join(dir, "state", "active-repo");
  const record = createActiveRepoRecorder(dir, noop);
  record("/tmp/proj-a");
  writeFileSync(file, "已被外部改掉\n", "utf8");
  record("/tmp/proj-a"); // 同值：不覆盖外部改动
  assert.equal(readFileSync(file, "utf8"), "已被外部改掉\n");
});

test("换仓库根时覆盖", () => {
  const dir = mkdtempSync(join(tmpdir(), "specrune-follow-"));
  const file = join(dir, "state", "active-repo");
  const record = createActiveRepoRecorder(dir, noop);
  record("/tmp/proj-a");
  record("/tmp/proj-b");
  assert.equal(readFileSync(file, "utf8"), "/tmp/proj-b\n");
});

test("空值忽略，不写空行", () => {
  const dir = mkdtempSync(join(tmpdir(), "specrune-follow-"));
  const record = createActiveRepoRecorder(dir, noop);
  record("");
  record("/tmp/proj-a");
  assert.equal(readFileSync(join(dir, "state", "active-repo"), "utf8"), "/tmp/proj-a\n");
});

test("写入失败走 debug 回调，不抛", () => {
  const logged = [];
  // 拿一个不存在的父路径当 moduleDir：mkdirSync 会自己建，改用文件占位目录名
  const dir = mkdtempSync(join(tmpdir(), "specrune-follow-"));
  const blocker = join(dir, "state");
  writeFileSync(blocker, "我是文件不是目录", "utf8");
  const record = createActiveRepoRecorder(dir, (m) => logged.push(m));
  assert.doesNotThrow(() => record("/tmp/proj-a"));
  assert.equal(logged.length, 1, "失败要留一条 debug 记录");
});
