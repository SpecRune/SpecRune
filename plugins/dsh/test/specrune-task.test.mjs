import test from "node:test";
import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { fileURLToPath, pathToFileURL } from "node:url";

import { apply, inject, normalizeDshSessionId } from "../plugin.js";
import {
  createSpecruneTaskService,
  TASK_PHASES,
  TASK_ROOT_LIMIT,
} from "../specrune_task.js";

// 回归：`specrune-task` 服务把会话指针里的当前任务交给下游（workflow-lite 画布等），
// 只交数据、不解析、不落盘副本；没有消费者时 assemble 零文件读。
//
// 钉住三件容易漂移的事：
//   1. 键格式与 Go 侧 contextKeyFor / readSessionCompat 一致（含双键残留）；
//   2. stale 与「没有任务」可区分；指针仍指 `tasks/<task>` 时归档任务回退到 archive 目录；
//   3. 任何坏数据都返回 null，不抛。

const MODULE_DIR = fileURLToPath(new URL("..", import.meta.url));
const PLUGIN_URL = pathToFileURL(join(MODULE_DIR, "plugin.js")).href;
const keyFor = (sessionId) => `dsh_${normalizeDshSessionId(sessionId)}`;
// `mock.module` 需要 Node 22.3+ 的 --experimental-test-module-mocks（本仓 CI 用 24）。
// package.json 的 engines 仍声明 >=20：低版本上跳过那两条用例，不让环境差异挡住宿主。
const [nodeMajor, nodeMinor] = process.versions.node.split(".").map(Number);
const MODULE_MOCKS = nodeMajor > 22 || (nodeMajor === 22 && nodeMinor >= 3);

/** 临时仓库：`.specrune/` 与 `.runtime/sessions/` 已就位。 */
const makeRepo = () => {
  const root = mkdtempSync(join(tmpdir(), "specrune-task-"));
  mkdirSync(join(root, ".specrune", ".runtime", "sessions"), { recursive: true });
  return root;
};

const sessionFile = (root, key) =>
  join(root, ".specrune", ".runtime", "sessions", `${key}.json`);

/** 写一份会话指针。 */
const writePointer = (root, key, ref) =>
  writeFileSync(sessionFile(root, key), JSON.stringify({ current_task: ref, platform: "dsh" }));

/** 建一个任务目录并写 task.json；`dir` 是目录名。 */
const writeTask = (root, dir, task) => {
  const taskDir = join(root, ".specrune", "tasks", dir);
  mkdirSync(taskDir, { recursive: true });
  writeFileSync(join(taskDir, "task.json"), JSON.stringify(task));
  return taskDir;
};

/** 建一个归档任务目录：`.specrune/tasks/archive/<YYYY-MM>/<dir>`。 */
const writeArchivedTask = (root, month, dir, task) => {
  const taskDir = join(root, ".specrune", "tasks", "archive", month, dir);
  mkdirSync(taskDir, { recursive: true });
  writeFileSync(join(taskDir, "task.json"), JSON.stringify(task));
  return taskDir;
};

const serviceFor = (root, sessionId) => {
  const service = createSpecruneTaskService({ contextKeyFor: keyFor });
  service.remember(sessionId, root);
  return service;
};

const tempRepos = [];
test.after(() => {
  for (const root of tempRepos) rmSync(root, { recursive: true, force: true });
});
const repo = () => {
  const root = makeRepo();
  tempRepos.push(root);
  return root;
};

test("有任务：taskRef 原样、title/status 来自 task.json、phase 是语义映射", async () => {
  const root = repo();
  const sessionId = "session-11111111-2222-3333-4444-555555555555";
  writePointer(root, keyFor(sessionId), ".specrune/tasks/12-01-demo");
  writeTask(root, "12-01-demo", {
    id: "demo",
    title: "演示任务：派生图",
    status: "in_progress",
  });

  const task = await serviceFor(root, sessionId).currentTask(sessionId);
  assert.equal(task.taskRef, ".specrune/tasks/12-01-demo", "taskRef 原样返回，不做归一");
  assert.equal(task.repoRoot, root);
  assert.equal(task.taskDir, join(root, ".specrune", "tasks", "12-01-demo"));
  assert.equal(task.title, "演示任务：派生图");
  assert.equal(task.status, "in_progress");
  assert.equal(task.phase, "execute");
  assert.equal(task.stale, false);
});

test("phase 映射：planning→plan、in_progress→execute、completed→finish，未知→plan", async () => {
  const root = repo();
  for (const [status, phase] of Object.entries(TASK_PHASES)) {
    const sessionId = `session-${status}`;
    writePointer(root, keyFor(sessionId), `.specrune/tasks/${status}`);
    writeTask(root, status, { title: status, status });
    const task = await serviceFor(root, sessionId).currentTask(sessionId);
    assert.equal(task.phase, phase);
    assert.equal(task.status, status, "status 保留原值");
  }
  const sessionId = "session-unknown";
  writePointer(root, keyFor(sessionId), ".specrune/tasks/unknown");
  writeTask(root, "unknown", { title: "未知状态", status: "blocked" });
  const task = await serviceFor(root, sessionId).currentTask(sessionId);
  assert.equal(task.phase, "plan");
  assert.equal(task.status, "blocked");
});

test("无任务：指针文件不存在或 current_task 为空都返回 null", async () => {
  const root = repo();
  const missing = "session-no-pointer";
  assert.equal(await serviceFor(root, missing).currentTask(missing), null);

  const empty = "session-empty-pointer";
  writePointer(root, keyFor(empty), "");
  assert.equal(await serviceFor(root, empty).currentTask(empty), null);

  const whitespace = "session-blank-pointer";
  writePointer(root, keyFor(whitespace), "   ");
  assert.equal(await serviceFor(root, whitespace).currentTask(whitespace), null);
});

test("stale：指针指向不存在的目录 → stale=true，title 退回目录名", async () => {
  const root = repo();
  const sessionId = "session-stale";
  writePointer(root, keyFor(sessionId), ".specrune/tasks/12-01-gone");
  const task = await serviceFor(root, sessionId).currentTask(sessionId);
  assert.equal(task.stale, true);
  assert.equal(task.taskRef, ".specrune/tasks/12-01-gone");
  assert.equal(task.title, "12-01-gone");
  assert.equal(task.status, "");
  assert.equal(task.phase, "plan");
});

test("归档回退：tasks/<task> 不存在时用 tasks/archive/<YYYY-MM>/<task>", async () => {
  const root = repo();
  const sessionId = "session-archived";
  writePointer(root, keyFor(sessionId), ".specrune/tasks/12-01-old");
  const archived = writeArchivedTask(root, "2026-11", "12-01-old", {
    title: "已归档任务",
    status: "completed",
  });
  const task = await serviceFor(root, sessionId).currentTask(sessionId);
  assert.equal(task.taskDir, archived, "taskDir 指向归档目录");
  assert.equal(task.stale, false, "归档任务找得到就不算 stale");
  assert.equal(task.taskRef, ".specrune/tasks/12-01-old", "taskRef 仍原样，不改写");
  assert.equal(task.title, "已归档任务");
  assert.equal(task.phase, "finish");
});

test("归档回退：归档区也没有同名任务 → 仍然 stale", async () => {
  const root = repo();
  const sessionId = "session-not-archived";
  writePointer(root, keyFor(sessionId), ".specrune/tasks/12-01-missing");
  writeArchivedTask(root, "2026-11", "12-01-other", { title: "别的任务", status: "completed" });
  const task = await serviceFor(root, sessionId).currentTask(sessionId);
  assert.equal(task.stale, true);
  assert.equal(task.taskDir, join(root, ".specrune", "tasks", "12-01-missing"));
  assert.equal(task.title, "12-01-missing", "title 退回指针里的目录名");
});

test("坏数据：坏 JSON / task.json 读不出 / 缓存未命中一律 null 或降级，不抛", async () => {
  const root = repo();
  const broken = "session-broken-pointer";
  writeFileSync(sessionFile(root, keyFor(broken)), "{ not json");
  assert.equal(await serviceFor(root, broken).currentTask(broken), null);

  const badTask = "session-bad-task";
  writePointer(root, keyFor(badTask), ".specrune/tasks/bad-task");
  const taskDir = join(root, ".specrune", "tasks", "bad-task");
  mkdirSync(taskDir, { recursive: true });
  writeFileSync(join(taskDir, "task.json"), "{ not json");
  const task = await serviceFor(root, badTask).currentTask(badTask);
  assert.equal(task.stale, false, "目录在就不算 stale");
  assert.equal(task.title, "bad-task", "task.json 读不出时 title 退回目录名");
  assert.equal(task.status, "");
  assert.equal(task.phase, "plan");

  // 缓存没有该会话（还没跑过一轮对话）→ null + 不抛
  const service = createSpecruneTaskService({ contextKeyFor: keyFor });
  writePointer(root, keyFor("session-never-seen"), ".specrune/tasks/x");
  assert.equal(await service.currentTask("session-never-seen"), null);
});

test("键格式：session- 前缀归一；主键优先；双键残留回退旧键", async () => {
  const root = repo();
  const bare = "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee";
  const prefixed = `session-${bare}`;
  // 归一后同一个键：`dsh_<uuid>`
  assert.equal(keyFor(prefixed), `dsh_${bare}`);

  // 只有旧键（归一前落盘的 dsh_session-<uuid>.json）：回退命中
  writePointer(root, `dsh_session-${bare}`, ".specrune/tasks/legacy");
  writeTask(root, "legacy", { title: "旧键任务", status: "planning" });
  const fromLegacy = await serviceFor(root, prefixed).currentTask(prefixed);
  assert.equal(fromLegacy.taskRef, ".specrune/tasks/legacy");
  assert.equal(fromLegacy.title, "旧键任务");

  // 双键并存：主键优先
  const other = "ffffffff-1111-2222-3333-444444444444";
  writePointer(root, `dsh_${other}`, ".specrune/tasks/primary");
  writePointer(root, `dsh_session-${other}`, ".specrune/tasks/legacy");
  writeTask(root, "primary", { title: "主键任务", status: "completed" });
  const task = await serviceFor(root, `session-${other}`).currentTask(`session-${other}`);
  assert.equal(task.taskRef, ".specrune/tasks/primary");
  assert.equal(task.phase, "finish");
});

test("路径推导：裸名字补 tasks/、tasks/ 前缀补 .specrune/、绝对路径原样", async () => {
  const root = repo();
  const bare = "session-bare";
  writePointer(root, keyFor(bare), "12-01-bare");
  writeTask(root, "12-01-bare", { title: "裸名字", status: "planning" });
  const fromBare = await serviceFor(root, bare).currentTask(bare);
  assert.equal(fromBare.taskDir, join(root, ".specrune", "tasks", "12-01-bare"));
  assert.equal(fromBare.stale, false);

  const prefixed = "session-prefixed";
  writePointer(root, keyFor(prefixed), "tasks/12-01-bare");
  const fromPrefixed = await serviceFor(root, prefixed).currentTask(prefixed);
  assert.equal(fromPrefixed.taskDir, join(root, ".specrune", "tasks", "12-01-bare"));
  assert.equal(fromPrefixed.stale, false);
  assert.equal(fromPrefixed.taskRef, "tasks/12-01-bare", "taskRef 原样，不改写");

  const absolute = "session-absolute";
  const taskDir = writeTask(root, "12-01-abs", { title: "绝对路径", status: "planning" });
  writePointer(root, keyFor(absolute), taskDir);
  const fromAbsolute = await serviceFor(root, absolute).currentTask(absolute);
  assert.equal(fromAbsolute.taskDir, taskDir);
  assert.equal(fromAbsolute.stale, false);
});

test("onTaskChange：每轮都通知（同 phase 内步骤推进才跟得上）、退订生效", async () => {
  const root = repo();
  const sessionId = "session-watch";
  writePointer(root, keyFor(sessionId), ".specrune/tasks/12-01-a");
  writeTask(root, "12-01-a", { title: "任务 A", status: "planning" });
  const service = serviceFor(root, sessionId);

  const seen = [];
  const off = service.onTaskChange(sessionId, (task) => seen.push(task));
  assert.equal(service.subscriberCount(), 1);

  const first = await service.currentTask(sessionId);
  await service.notify(sessionId, first);
  await service.notify(sessionId, await service.currentTask(sessionId));
  assert.equal(seen.length, 2, "不去重：phase 不变也要每轮推（步骤可能变了）");

  // 任务变化（taskRef 变了）
  writePointer(root, keyFor(sessionId), ".specrune/tasks/12-01-b");
  writeTask(root, "12-01-b", { title: "任务 B", status: "in_progress" });
  await service.notify(sessionId, await service.currentTask(sessionId));
  assert.equal(seen.length, 3);
  assert.equal(seen[2].taskRef, ".specrune/tasks/12-01-b");
  assert.equal(seen[2].phase, "execute");

  // 阶段变化
  writeTask(root, "12-01-b", { title: "任务 B", status: "completed" });
  await service.notify(sessionId, await service.currentTask(sessionId));
  assert.equal(seen.length, 4);
  assert.equal(seen[3].phase, "finish");

  // 退订后不再收到
  off();
  assert.equal(service.subscriberCount(), 0);
  writeTask(root, "12-01-b", { title: "任务 B", status: "in_progress" });
  await service.notify(sessionId, await service.currentTask(sessionId));
  assert.equal(seen.length, 4);
});

test("订阅者按会话隔离；任务消失时通知 null", async () => {
  const root = repo();
  const a = "session-a";
  const b = "session-b";
  writePointer(root, keyFor(a), ".specrune/tasks/12-01-a");
  writeTask(root, "12-01-a", { title: "任务 A", status: "planning" });
  const service = serviceFor(root, a);
  service.remember(b, root);

  const seenA = [];
  const seenB = [];
  service.onTaskChange(a, (task) => seenA.push(task));
  service.onTaskChange(b, (task) => seenB.push(task));
  assert.equal(service.subscriberCount(), 2);

  await service.notify(a, await service.currentTask(a));
  await service.notify(b, await service.currentTask(b));
  assert.equal(seenA.length, 1);
  assert.equal(seenB.length, 1, "无任务的会话首次也收到 null");
  assert.equal(seenB[0], null);

  // 指针清空：从有到无也要通知
  writePointer(root, keyFor(a), "");
  await service.notify(a, await service.currentTask(a));
  assert.equal(seenA.length, 2);
  assert.equal(seenA[1], null);
});

test("通配订阅 `*`：收到所有会话的任务，回调带 sessionId", async () => {
  const root = repo();
  const a = "session-wild-a";
  const b = "session-wild-b";
  writePointer(root, keyFor(a), ".specrune/tasks/12-01-a");
  writeTask(root, "12-01-a", { title: "任务 A", status: "planning" });
  writePointer(root, keyFor(b), ".specrune/tasks/12-01-b");
  writeTask(root, "12-01-b", { title: "任务 B", status: "in_progress" });
  const service = serviceFor(root, a);
  service.remember(b, root);

  const seen = [];
  service.onTaskChange("*", (task, sessionId) => seen.push({ task, sessionId }));
  assert.equal(service.subscriberCount(), 1);

  await service.notify(a, await service.currentTask(a));
  await service.notify(b, await service.currentTask(b));
  assert.deepEqual(
    seen.map((entry) => entry.sessionId),
    [a, b],
    "通配订阅者收到每个会话的变化",
  );
  assert.equal(seen[1].task.title, "任务 B");
  assert.equal(seen[1].task.phase, "execute");

  // 具体会话的订阅者也收到第二个参数（向后兼容），且每轮都推
  const direct = [];
  service.onTaskChange(a, (task, sessionId) => direct.push({ task, sessionId }));
  await service.notify(a, await service.currentTask(a));
  assert.equal(direct.length, 1);
  assert.equal(direct[0].sessionId, a);
});

test("仓库边界：指针里的 `..` 带出仓库时按 stale 处理", async () => {
  const root = repo();
  const sessionId = "session-escape";
  writePointer(root, keyFor(sessionId), ".specrune/tasks/../../../../etc");
  const task = await serviceFor(root, sessionId).currentTask(sessionId);
  assert.equal(task.stale, true, "越界路径不得交给消费者");
  assert.equal(task.taskRef, ".specrune/tasks/../../../../etc", "taskRef 仍原样");
});

test("坏数据写 debug 日志（不静默）", async () => {
  const root = repo();
  const logs = [];
  const sessionId = "session-debug";
  writeFileSync(sessionFile(root, keyFor(sessionId)), "{ not json");
  const service = createSpecruneTaskService({
    contextKeyFor: keyFor,
    debug: (message) => logs.push(message),
  });
  service.remember(sessionId, root);
  assert.equal(await service.currentTask(sessionId), null);
  assert.ok(
    logs.some((line) => line.includes("会话指针读不出")),
    "坏 JSON 要留 debug 日志",
  );

  writePointer(root, keyFor(sessionId), ".specrune/tasks/bad-meta");
  const taskDir = join(root, ".specrune", "tasks", "bad-meta");
  mkdirSync(taskDir, { recursive: true });
  writeFileSync(join(taskDir, "task.json"), "{ not json");
  await service.currentTask(sessionId);
  assert.ok(
    logs.some((line) => line.includes("task.json 读不出")),
    "坏 task.json 要留 debug 日志",
  );
});

test("缓存上限 64 条 FIFO；remember 命中会刷新次序", async () => {
  assert.equal(TASK_ROOT_LIMIT, 64);
  const logs = [];
  const service = createSpecruneTaskService({
    contextKeyFor: keyFor,
    debug: (message) => logs.push(message),
  });
  for (let i = 0; i < TASK_ROOT_LIMIT; i += 1) {
    service.remember(`session-${i}`, join(tmpdir(), `repo-${i}`));
  }
  service.remember("session-0", join(tmpdir(), "repo-0")); // 刷新：最老的变成 session-1
  service.remember("session-new", join(tmpdir(), "repo-new")); // 淘汰 session-1

  const misses = () => logs.filter((line) => line.includes("没有仓库根")).length;
  await service.currentTask("session-1");
  assert.equal(misses(), 1, "session-1 被淘汰 → 缓存未命中");
  await service.currentTask("session-0");
  assert.equal(misses(), 1, "session-0 刚刷新过 → 仍命中（只是没有指针文件）");
});

test("插件 inject 数组不变（不新增任何服务）", () => {
  assert.deepEqual(inject, ["systemPrompt"]);
});

test("dispose 清空订阅与缓存：卸载后不再收到通知、currentTask 回到 null", async () => {
  const root = repo();
  const sessionId = "session-dispose";
  writePointer(root, keyFor(sessionId), ".specrune/tasks/12-01-a");
  writeTask(root, "12-01-a", { title: "任务 A", status: "planning" });
  const service = serviceFor(root, sessionId);
  const seen = [];
  service.onTaskChange(sessionId, (task) => seen.push(task));
  assert.equal(service.subscriberCount(), 1);

  service.dispose();
  assert.equal(service.subscriberCount(), 0, "dispose 清空订阅者");
  await service.notify(sessionId, await service.currentTask(sessionId));
  assert.equal(seen.length, 0, "dispose 后不得再通知");
  assert.equal(await service.currentTask(sessionId), null, "缓存清空 → 没有仓库根");
});

test("订阅者回调抛错不中断其他订阅者（同步抛错与 async rejection 都兜住）", async () => {
  const root = repo();
  const sessionId = "session-cb-errors";
  writePointer(root, keyFor(sessionId), ".specrune/tasks/12-01-a");
  writeTask(root, "12-01-a", { title: "任务 A", status: "planning" });
  const logs = [];
  const service = createSpecruneTaskService({ contextKeyFor: keyFor, debug: (m) => logs.push(m) });
  service.remember(sessionId, root);

  const seen = [];
  service.onTaskChange(sessionId, () => {
    throw new Error("sync boom");
  });
  service.onTaskChange(sessionId, async () => {
    throw new Error("async boom");
  });
  service.onTaskChange(sessionId, (task) => seen.push(task?.taskRef));

  await service.notify(sessionId, await service.currentTask(sessionId));
  await new Promise((resolve) => setImmediate(resolve));

  assert.deepEqual(seen, [".specrune/tasks/12-01-a"], "抛错的订阅者不影响后面的订阅者");
  assert.ok(logs.some((line) => line.includes("sync boom")), "同步抛错落 debug");
  assert.ok(logs.some((line) => line.includes("async boom")), "async rejection 也落 debug");
});

// 「没装 workflow-lite 时 assemble 零文件读」——必须 spy 到 plugin.js 的具名导入，
// 而 ESM 具名导入不可从外部 monkey-patch，所以在子进程里用 --experimental-test-module-mocks
// 替换 node:fs 的 readFileSync 计数，再跑真实 apply + assemble。
test("没装 workflow-lite 时 assemble 零文件读", { skip: !MODULE_MOCKS }, () => {
  const root = repo();
  writeFileSync(join(root, ".specrune", "workflow.md"), "# workflow\n");
  const sessionId = "session-assemble";
  writePointer(root, keyFor(sessionId), ".specrune/tasks/12-01-assemble");
  writeTask(root, "12-01-assemble", { title: "不该被读", status: "in_progress" });

  const script = `
import { mock } from 'node:test';
import realFs from 'node:fs';
let reads = 0;
mock.module('node:fs', {
  exports: {
    ...realFs,
    readFileSync: (...args) => { reads += 1; return realFs.readFileSync(...args); },
    // 面板跟随会写状态文件：测试不污染插件目录。
    writeFileSync: () => {},
    mkdirSync: () => {},
  },
});
const { apply } = await import(${JSON.stringify(PLUGIN_URL)});
let handler;
const ctx = {
  on: (name, fn) => { if (name === 'system-prompt/assemble') handler = fn; },
  systemPrompt: {
    section: () => () => {},
    context: () => () => {},
    getSectionOrder: () => 1,
    getContextOrder: () => 1,
  },
  provide: () => () => {},
  logger: {},
  effect: () => {},
};
apply(ctx, {});
// apply 期的一次性读（旧安装隔离检查、二进制定位）不算 assemble 的每轮成本：
// 这里只钉「没有订阅者时，每轮 assemble 不碰任务文件」这一条。
reads = 0;
const result = { sections: [], contexts: [] };
await handler(result, { agent: { session: { id: ${JSON.stringify(sessionId)}, header: { cwd: ${JSON.stringify(root)} } } } }, async () => result);
console.log(JSON.stringify({ reads }));
`;

  const run = spawnSync(
    process.execPath,
    ["--experimental-test-module-mocks", "--input-type=module", "-e", script],
    {
      encoding: "utf8",
      timeout: 30_000,
      env: {
        ...process.env,
        SPECRUNE_BIN: join(root, "no-such-specrune"),
        SPECRUNE_PLUGIN_DEBUG: "",
      },
    },
  );
  assert.equal(run.status, 0, `子进程失败：${run.stderr}`);
  const lastLine = run.stdout.trim().split("\n").pop();
  const { reads } = JSON.parse(lastLine);
  assert.equal(reads, 0, "没有订阅者时 assemble 不得读任何文件（指针 / task.json）");
});

test("有订阅者时 assemble 才读任务事实（对照）", { skip: !MODULE_MOCKS }, () => {
  const root = repo();
  writeFileSync(join(root, ".specrune", "workflow.md"), "# workflow\n");
  const sessionId = "session-subscribed";
  writePointer(root, keyFor(sessionId), ".specrune/tasks/12-01-subscribed");
  writeTask(root, "12-01-subscribed", { title: "被跟随", status: "in_progress" });

  const script = `
import { mock } from 'node:test';
import realFs from 'node:fs';
let reads = 0;
mock.module('node:fs', {
  exports: {
    ...realFs,
    readFileSync: (...args) => { reads += 1; return realFs.readFileSync(...args); },
    writeFileSync: () => {},
    mkdirSync: () => {},
  },
});
const { apply } = await import(${JSON.stringify(PLUGIN_URL)});
let handler;
let service;
const ctx = {
  on: (name, fn) => { if (name === 'system-prompt/assemble') handler = fn; },
  systemPrompt: {
    section: () => () => {},
    context: () => () => {},
    getSectionOrder: () => 1,
    getContextOrder: () => 1,
  },
  provide: (name, value) => { if (name === 'specrune-task') service = value; return () => {}; },
  logger: {},
  effect: () => {},
};
apply(ctx, {});
const seen = [];
service.onTaskChange(${JSON.stringify(sessionId)}, (task) => seen.push(task));
const result = { sections: [], contexts: [] };
await handler(result, { agent: { session: { id: ${JSON.stringify(sessionId)}, header: { cwd: ${JSON.stringify(root)} } } } }, async () => result);
console.log(JSON.stringify({ reads, taskRef: seen[0]?.taskRef ?? null }));
`;

  const run = spawnSync(
    process.execPath,
    ["--experimental-test-module-mocks", "--input-type=module", "-e", script],
    {
      encoding: "utf8",
      timeout: 30_000,
      env: {
        ...process.env,
        SPECRUNE_BIN: join(root, "no-such-specrune"),
        SPECRUNE_PLUGIN_DEBUG: "",
      },
    },
  );
  assert.equal(run.status, 0, `子进程失败：${run.stderr}`);
  const lastLine = run.stdout.trim().split("\n").pop();
  const { reads, taskRef } = JSON.parse(lastLine);
  assert.ok(reads >= 1, "有订阅者时才读指针");
  assert.equal(taskRef, ".specrune/tasks/12-01-subscribed");
});
