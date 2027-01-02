import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { mkdirSync, mkdtempSync, readFileSync, renameSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import test from "node:test";

const skill = readFileSync(new URL("../skills/specrune-goal/SKILL.md", import.meta.url), "utf8");

test("Codex 技能说明区分原生 Goal、Persistent 和项目工作流", () => {
  const header = skill.match(/^---\r?\nname: specrune-goal\r?\ndescription: (.+)\r?\n---/);
  assert.ok(header);
  assert.ok(Buffer.byteLength(header[1]) <= 1024);
  assert.match(header[1], /Codex.*Goal.*Persistent/);
  const body = skill.slice(header[0].length).replace(/\s+/g, " ");
  assert.match(body, /Skip Goal tools for ordinary work or a Persistent-only request/);
  assert.match(body, /`get_goal`.*explicitly asks to pause.*`paused`.*specrune task current --json/);
  assert.match(body, /\.specrune\/workflow\.md.*specrune task doc <task> prd.*explicitly requests creation.*`create_goal`/);
  assert.match(body, /`update_goal`.*`blocked`.*three consecutive Goal turns.*`complete`/);
  assert.doesNotMatch(body, /\b(?:resume_goal|max_goal_rounds|Phase \d+|step \d+\.\d+)\b/i);
});

test("技能给出的目录核对命令能区分同一路径下重建的任务", (t) => {
  const root = mkdtempSync(join(tmpdir(), "goal skill-"));
  t.after(() => rmSync(root, { recursive: true, force: true }));
  const task = join(root, "task");
  const [, script] = skill.match(/`node -e "([^"]+)" "<task>"`/);
  const identity = () => execFileSync(process.execPath, ["-e", script, task], { encoding: "utf8" });
  mkdirSync(task);
  const original = identity();
  mkdirSync(join(task, "research"));
  assert.equal(identity(), original);
  renameSync(task, join(root, "old"));
  mkdirSync(task);
  assert.notEqual(identity(), original);
});
