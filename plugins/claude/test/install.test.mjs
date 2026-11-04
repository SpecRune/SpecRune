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
  ENV_KEY,
  HOOK_COMMAND,
  SESSION_MATCHERS,
  contentHash,
  defaultSettings,
  mergeSettings,
  scrubSettings,
  settingsHasOurHook,
  templateFiles,
} from "../src/install.mjs";

const PKG_ROOT = resolve(dirname(fileURLToPath(import.meta.url)), "..");
const BIN = join(PKG_ROOT, "bin", "specrune-claude.mjs");

function tempDir(prefix) {
  return mkdtempSync(join(tmpdir(), prefix));
}

// 每次跑安装器都给一个空的“项目根”和家目录：避免测试机器上真实的
// ~/.claude 与仓库自己的 .claude 触发重复加载告警，污染断言。
function run(args, opts = {}) {
  return spawnSync(process.execPath, [BIN, ...args], {
    encoding: "utf8",
    cwd: opts.cwd ?? tempDir("specrune-claude-cwd-"),
    env: {
      ...process.env,
      HOME: opts.home ?? tempDir("specrune-claude-home-"),
      USERPROFILE: opts.home ?? tempDir("specrune-claude-home-"),
      ...opts.env,
    },
  });
}

function installGlobal(args, opts = {}) {
  return run(["install", "--scope", "global", ...args], opts);
}

function readJson(path) {
  return JSON.parse(readFileSync(path, "utf8"));
}

function expectedRels() {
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

function ourHookCount(hooks) {
  let count = 0;
  const walk = (value) => {
    if (Array.isArray(value)) {
      for (const item of value) walk(item);
      return;
    }
    if (value && typeof value === "object") {
      if (value.command === HOOK_COMMAND) count += 1;
      for (const item of Object.values(value)) walk(item);
    }
  };
  walk(hooks);
  return count;
}

test("contentHash 对 CRLF 与 LF 给出同一哈希", () => {
  assert.equal(contentHash("a\nb\n"), contentHash("a\r\nb\r\n"));
});

test("mergeSettings 只补本工具 hook 与 env，保留用户键", () => {
  const raw = JSON.stringify(
    {
      model: "opus",
      env: { MY_KEY: "x" },
      hooks: {
        SessionStart: [
          { matcher: "startup", hooks: [{ type: "command", command: "echo hi" }] },
        ],
        Stop: [{ hooks: [{ type: "command", command: "echo stop" }] }],
      },
    },
    null,
    2,
  );
  const merged = mergeSettings(raw);
  assert.equal(merged.changed, true, merged.error);
  const doc = JSON.parse(merged.content);
  assert.equal(doc.model, "opus");
  assert.equal(doc.env.MY_KEY, "x");
  assert.equal(doc.env[ENV_KEY], "1");
  assert.equal(ourHookCount(doc.hooks), 4); // startup / clear / compact / UserPromptSubmit
  for (const matcher of SESSION_MATCHERS) {
    const group = doc.hooks.SessionStart.find((g) => g.matcher === matcher);
    assert.ok(group, `缺 matcher ${matcher}`);
  }
  const startup = doc.hooks.SessionStart.find((g) => g.matcher === "startup");
  assert.equal(startup.hooks.length, 2, "用户条目与我们的条目应并存");
  assert.equal(startup.hooks[0].command, "echo hi");
  assert.ok(Array.isArray(doc.hooks.UserPromptSubmit));
  assert.ok(doc.hooks.Stop, "用户的 Stop hooks 必须保留");
  // 幂等：对结果再合并必须逐字节不变。
  const twice = mergeSettings(merged.content);
  assert.equal(twice.changed, false);
  assert.equal(twice.content, merged.content);
});

test("mergeSettings 不覆盖用户已设的 env 值", () => {
  const raw = JSON.stringify({ env: { [ENV_KEY]: "0" } }, null, 2);
  const merged = mergeSettings(raw);
  assert.equal(JSON.parse(merged.content).env[ENV_KEY], "0");
});

test("mergeSettings 拒绝非法 JSON 与结构不可控的键", () => {
  for (const raw of [
    "{ broken",
    JSON.stringify({ hooks: "wrong" }),
    JSON.stringify({ env: [] }),
    JSON.stringify({ hooks: { SessionStart: "wrong" } }),
    JSON.stringify({ hooks: { SessionStart: [{ matcher: "startup", hooks: "wrong" }] } }),
  ]) {
    const merged = mergeSettings(raw);
    assert.ok(merged.error, `应拒绝: ${raw}`);
    assert.equal(merged.content, undefined);
  }
});

test("scrubSettings 只摘本工具条目，空数组删键且保留用户内容", () => {
  const raw = JSON.stringify(
    {
      model: "opus",
      env: { [ENV_KEY]: "1", MY_KEY: "x" },
      hooks: {
        SessionStart: [
          {
            matcher: "startup",
            hooks: [
              { type: "command", command: HOOK_COMMAND, timeout: 30 },
              { type: "command", command: "echo hi" },
            ],
          },
          { matcher: "resume", hooks: [{ type: "command", command: "echo resume" }] },
        ],
        UserPromptSubmit: [
          { hooks: [{ type: "command", command: HOOK_COMMAND, timeout: 15 }] },
        ],
        Stop: [{ hooks: [{ type: "command", command: "echo stop" }] }],
      },
    },
    null,
    2,
  );
  const scrubbed = scrubSettings(raw);
  assert.equal(scrubbed.changed, true, scrubbed.error);
  const doc = JSON.parse(scrubbed.content);
  assert.equal(ourHookCount(doc.hooks), 0);
  assert.equal(doc.env[ENV_KEY], undefined);
  assert.equal(doc.env.MY_KEY, "x");
  assert.equal(doc.model, "opus");
  assert.equal("UserPromptSubmit" in doc.hooks, false, "只剩我们的条目时事件键应删除");
  assert.ok(doc.hooks.Stop, "用户的 Stop hooks 必须保留");
  assert.equal(doc.hooks.SessionStart.length, 2);
  assert.equal(doc.hooks.SessionStart[0].hooks.length, 1);
  assert.equal(doc.hooks.SessionStart[0].hooks[0].command, "echo hi");
});

test("scrubSettings 保留用户改过的 env 值与非法 JSON", () => {
  const userEnv = JSON.stringify({ env: { [ENV_KEY]: "0" } }, null, 2);
  const scrubbed = scrubSettings(userEnv);
  assert.equal(scrubbed.changed, false);
  assert.equal(scrubbed.content, userEnv);

  const broken = '{"hooks": { broken';
  const bad = scrubSettings(broken);
  assert.ok(bad.error);
});

test("全新 global 安装：落 agents、commands、skills、settings 与状态", () => {
  const root = tempDir("specrune-claude-global-");
  const result = installGlobal(["--dir", root]);
  assert.equal(result.status, 0, result.stderr);
  assertInstalled(root);

  assert.equal(
    readFileSync(join(root, "settings.json"), "utf8"),
    defaultSettings(),
    "全新安装的 settings.json 应等于包内模板",
  );
  assert.equal(readFileSync(join(root, "agents", "specrune-implement.md"), "utf8"),
    readFileSync(join(PKG_ROOT, "agents", "specrune-implement.md"), "utf8"));
  assert.ok(settingsHasOurHook(readFileSync(join(root, "settings.json"), "utf8")));
});

test("install 不带 --dir 时默认写 $HOME/.claude", () => {
  const home = tempDir("specrune-claude-home-default-");
  const res = run(["install"], { home });
  assert.equal(res.status, 0, res.stderr);
  const host = join(home, ".claude");
  assertInstalled(host);
  assert.ok(existsSync(join(host, "settings.json")), "默认全局安装应写 settings.json");
});

test("status --json 报告已安装文件为 ok 与 settings 挂载", () => {
  const root = tempDir("specrune-claude-status-");
  assert.equal(installGlobal(["--dir", root]).status, 0);
  const res = run(["status", "--json", "--dir", root]);
  assert.equal(res.status, 0, res.stderr);
  const payload = JSON.parse(res.stdout);
  assert.equal(payload.scope, "global");
  assert.equal(payload.installed, true);
  assert.equal(payload.protocol, 1);
  assert.deepEqual(payload.files.map((f) => f.path).sort(), expectedRels());
  assert.ok(payload.files.every((f) => f.state === "ok"), JSON.stringify(payload.files));
  assert.equal(payload.settings.hook, true);
});

test("project 安装与 uninstall：settings 擦除后用户键保留", () => {
  const project = tempDir("specrune-claude-project-");
  const settingsPath = join(project, ".claude", "settings.json");
  mkdirSync(join(project, ".claude"), { recursive: true });
  writeFileSync(
    settingsPath,
    JSON.stringify(
      {
        model: "opus",
        env: { MY_KEY: "x" },
        hooks: {
          Stop: [{ hooks: [{ type: "command", command: "echo stop" }] }],
        },
      },
      null,
      2,
    ) + "\n",
    "utf8",
  );

  const home = tempDir("specrune-claude-project-home-");
  const install = run(["install", "--scope", "project", "--dir", project], {
    cwd: project,
    home,
  });
  assert.equal(install.status, 0, install.stderr);
  for (const rel of expectedRels()) {
    assert.ok(existsSync(join(project, ".claude", ...rel.split("/"))), `缺项目文件 ${rel}`);
  }
  const merged = readJson(settingsPath);
  assert.equal(merged.model, "opus");
  assert.equal(merged.env.MY_KEY, "x");
  assert.equal(merged.env[ENV_KEY], "1");
  assert.equal(ourHookCount(merged.hooks), 4);

  const statePath = join(project, ".specrune", ".state", "plugins", "claude.json");
  assert.ok(existsSync(statePath), "缺项目状态文件");

  const uninstall = run(["uninstall", "--scope", "project", "--dir", project], {
    cwd: project,
    home,
  });
  assert.equal(uninstall.status, 0, uninstall.stderr);
  for (const rel of expectedRels()) {
    assert.ok(!existsSync(join(project, ".claude", ...rel.split("/"))), `未删除 ${rel}`);
  }
  assert.ok(!existsSync(statePath), "状态文件未删除");
  // settings.json 仍有用户键，所以 .claude/ 本身会留下；我方目录必须清空。
  assert.ok(existsSync(settingsPath), "有用户键时 settings.json 应保留");
  for (const dir of ["agents", "commands", "skills"]) {
    assert.ok(!existsSync(join(project, ".claude", dir)), `.claude/${dir}/ 应清理`);
  }
  assert.ok(!existsSync(join(project, ".specrune", ".state")), ".specrune/.state 空目录应被清理");

  const kept = readJson(settingsPath);
  assert.equal(kept.env[ENV_KEY], undefined);
  assert.equal(kept.env.MY_KEY, "x");
  assert.equal(ourHookCount(kept.hooks), 0);
  assert.ok(kept.hooks.Stop, "用户的 Stop hooks 必须保留");

  const status = run(["status", "--json", "--scope", "project", "--dir", project], {
    cwd: project,
    home,
  });
  assert.equal(status.status, 0, status.stderr);
  assert.equal(JSON.parse(status.stdout).installed, false);
});

test("非法 JSON 不被覆盖，安装仍继续并告警", () => {
  const root = tempDir("specrune-claude-badjson-");
  const settingsPath = join(root, "settings.json");
  const broken = '{"hooks": {"SessionStart": [';
  writeFileSync(settingsPath, broken, "utf8");

  const res = installGlobal(["--dir", root]);
  assert.equal(res.status, 0, res.stderr);
  assert.match(res.stderr, /保留原文件/);
  assert.equal(readFileSync(settingsPath, "utf8"), broken, "非法 JSON 必须原样保留");
  // 自有文件仍然装好：settings 坏掉不该让 agents 缺失。
  assert.ok(existsSync(join(root, "agents", "specrune-implement.md")));
});

test("--dry-run 只打印计划，不写盘", () => {
  const root = tempDir("specrune-claude-dry-");
  const res = run(["install", "--dry-run", "--dir", root]);
  assert.equal(res.status, 0, res.stderr);
  assert.match(res.stdout, /\[dry-run\]/);
  assert.ok(!existsSync(join(root, "agents")), "dry-run 不应创建 agents/");
  assert.ok(!existsSync(join(root, "settings.json")), "dry-run 不应创建 settings.json");
  assert.ok(!existsSync(join(root, "specrune-install.json")), "dry-run 不应写状态文件");
});

test("重复安装是幂等的：不重写、不漂移状态与 settings", () => {
  const root = tempDir("specrune-claude-idem-");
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
  const root = tempDir("specrune-claude-force-");
  assert.equal(installGlobal(["--dir", root]).status, 0);
  const agent = join(root, "agents", "specrune-implement.md");
  writeFileSync(agent, "<!-- 用户改动 -->\n", "utf8");

  const keep = installGlobal(["--dir", root]);
  assert.equal(keep.status, 0, keep.stderr);
  assert.equal(readFileSync(agent, "utf8"), "<!-- 用户改动 -->\n", "未加 --force 不应覆盖");
  assert.match(keep.stderr, /--force/);

  const forced = installGlobal(["--dir", root, "--force"]);
  assert.equal(forced.status, 0, forced.stderr);
  assert.equal(
    readFileSync(agent, "utf8"),
    readFileSync(join(PKG_ROOT, "agents", "specrune-implement.md"), "utf8"),
    "--force 应覆盖为用户改动前的模板",
  );
});

test("uninstall 保留用户改过的文件并告警；--force 才删", () => {
  const root = tempDir("specrune-claude-keep-");
  assert.equal(installGlobal(["--dir", root]).status, 0);
  const agent = join(root, "agents", "specrune-implement.md");
  writeFileSync(agent, "<!-- 用户改动 -->\n", "utf8");

  const keep = run(["uninstall", "--dir", root]);
  assert.equal(keep.status, 0, keep.stderr);
  assert.ok(existsSync(agent), "改过的文件应保留");
  assert.match(keep.stderr, /未删除/);
  assert.ok(!existsSync(join(root, "specrune-install.json")), "状态文件应删除");

  const forced = run(["uninstall", "--force", "--dir", root]);
  assert.equal(forced.status, 0, forced.stderr);
  assert.ok(!existsSync(agent), "--force 应删除改过的文件");
});

test("uninstall 把 settings 擦空时删除文件", () => {
  const root = tempDir("specrune-claude-empty-settings-");
  assert.equal(installGlobal(["--dir", root]).status, 0);
  // 全新安装的 settings 只有本工具条目，擦除后对象为空，应删除文件而不是留 `{}`。
  const res = run(["uninstall", "--dir", root]);
  assert.equal(res.status, 0, res.stderr);
  assert.match(res.stdout, /settings: removed/);
  assert.ok(!existsSync(join(root, "settings.json")), "擦空的 settings.json 应被删除");
});

test("uninstall 无状态时只删与当前模板一致的文件", () => {
  const root = tempDir("specrune-claude-nostate-");
  assert.equal(installGlobal(["--dir", root]).status, 0);
  const agent = join(root, "agents", "specrune-implement.md");
  writeFileSync(agent, "<!-- 用户改动 -->\n", "utf8");
  unlinkSync(join(root, "specrune-install.json"));

  const res = run(["uninstall", "--dir", root]);
  assert.equal(res.status, 0, res.stderr);
  assert.ok(existsSync(agent), "无状态时改过的文件应保留");
  assert.match(res.stderr, /未删除/);
  assert.ok(
    !existsSync(join(root, "agents", "specrune-check.md")),
    "无状态时与模板一致的文件应删除",
  );
});

test("uninstall 清理损坏的状态文件", () => {
  const root = tempDir("specrune-claude-badstate-");
  assert.equal(installGlobal(["--dir", root]).status, 0);
  const statePath = join(root, "specrune-install.json");
  writeFileSync(statePath, "{ not json", "utf8");

  const res = run(["uninstall", "--dir", root]);
  assert.equal(res.status, 0, res.stderr);
  assert.match(res.stderr, /按无状态处理/);
  assert.ok(!existsSync(statePath), "损坏的状态文件应被删除");
});

test("global 安装后检测到项目级旧文件会提示 doctor --fix", () => {
  const project = tempDir("specrune-claude-dup-");
  const root = tempDir("specrune-claude-dup-cfg-");
  mkdirSync(join(project, ".specrune"), { recursive: true });
  mkdirSync(join(project, ".claude", "agents"), { recursive: true });
  writeFileSync(join(project, ".claude", "agents", "specrune-implement.md"), "<!-- legacy -->\n", "utf8");

  const res = installGlobal(["--dir", root], { cwd: project });
  assert.equal(res.status, 0, res.stderr);
  assert.match(res.stderr, /doctor --fix/);
  assert.match(res.stderr, /重复/);
});

test("project 安装后检测到全局安装会提示改用 global", () => {
  const project = tempDir("specrune-claude-dup-project-");
  const home = tempDir("specrune-claude-fake-home-");
  mkdirSync(join(home, ".claude", "agents"), { recursive: true });
  writeFileSync(join(home, ".claude", "agents", "specrune-implement.md"), "<!-- global -->\n", "utf8");

  const res = run(["install", "--scope", "project", "--dir", project], {
    cwd: project,
    home,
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
  const root = tempDir("specrune-claude-empty-");
  const res = run(["status", "--json", "--dir", root]);
  assert.equal(res.status, 0, res.stderr);
  const payload = JSON.parse(res.stdout);
  assert.equal(payload.installed, false);
  assert.deepEqual(payload.files, []);
});
