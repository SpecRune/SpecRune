import test from "node:test";
import assert from "node:assert/strict";

import { spawnSync } from "node:child_process";
import { createHash } from "node:crypto";
import {
  chmodSync,
  cpSync,
  existsSync,
  mkdirSync,
  mkdtempSync,
  readFileSync,
  readdirSync,
  statSync,
  unlinkSync,
  writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { delimiter, dirname, join, relative, resolve } from "node:path";
import { fileURLToPath } from "node:url";

import {
  ENV_KEY,
  HOOK_COMMAND,
  SESSION_MATCHERS,
  bundledRel,
  contentHash,
  defaultSettings,
  isOurHookCommand,
  mergeSettings,
  scrubSettings,
  settingsHasOurHook,
  templateFiles,
} from "../src/install.mjs";

const PKG_ROOT = resolve(dirname(fileURLToPath(import.meta.url)), "..");

function tempDir(prefix) {
  return mkdtempSync(join(tmpdir(), prefix));
}

// projectDir 建一个已初始化的项目：workflow.md 存在时安装器不会触发自动 init。
function projectDir(prefix) {
  const dir = tempDir(prefix);
  mkdirSync(join(dir, ".specrune"), { recursive: true });
  writeFileSync(join(dir, ".specrune", "workflow.md"), "# workflow\n", "utf8");
  return dir;
}

// copyPackage 把插件包复制到目标目录，排除 test/ 与 node_modules/。安装器在
// 仓库源码里跑会解析到本机 `npm i` 的依赖：那样「缺 specrune 依赖」的用例会
// 变成永远绿的空壳，基线用例也会因多出一个二进制而失败。所有 e2e 都从隔离
// 副本启动，仓库里有没有装依赖都不影响断言。
function copyPackage(dir) {
  cpSync(PKG_ROOT, dir, {
    recursive: true,
    filter: (src) => !/^(?:node_modules|test)(?:[\\/]|$)/.test(relative(PKG_ROOT, src)),
  });
  return dir;
}

// 安装器从 specrune 依赖导入共享核心；隔离副本必须带上这份依赖，否则
// 安装器在临时目录里解析不到 specrune/lib/installer-core.mjs。
const REPO_NPM_CLI = resolve(PKG_ROOT, "..", "..", "npm", "cli");

function ensureSpecruneDependency(pkgDir) {
  const specruneDir = join(pkgDir, "node_modules", "specrune");
  mkdirSync(join(specruneDir, "lib"), { recursive: true });
  cpSync(
    join(REPO_NPM_CLI, "lib", "installer-core.mjs"),
    join(specruneDir, "lib", "installer-core.mjs"),
  );
  const manifest = join(specruneDir, "package.json");
  if (!existsSync(manifest)) {
    writeFileSync(
      manifest,
      JSON.stringify({ name: "specrune", version: "0.0.0", type: "module" }),
      "utf8",
    );
  }
}

const INSTALLER_ROOT = copyPackage(join(tempDir("specrune-claude-pkg-"), "pkg"));
ensureSpecruneDependency(INSTALLER_ROOT);
const BIN = join(INSTALLER_ROOT, "bin", "specrune-claude.mjs");
const DEFAULT_HOME = tempDir("specrune-claude-home-");
const DEFAULT_CWD = tempDir("specrune-claude-cwd-");

// 安装器解析不到包内二进制时会**回退到 PATH 上的 `specrune`** 去跑 skills。
// 不注入的话，干净的 CI runner 上这些用例全红，而开发机上全绿——同一个文件两种
// 结果，门禁结论不可信。默认把假 CLI 所在目录放进 PATH；需要自己那份 PATH 的
// 用例显式传 `PATH`。
const DEFAULT_CLI_DIR = dirname(fakeSkillsCli(tempDir("specrune-claude-path-")));

function pathKey(env) {
  return Object.keys(env).find((name) => name.toUpperCase() === "PATH");
}

function withDefaultPath(env) {
  const key = pathKey(env);
  if (key) {
    env[key] = env[key] ? `${DEFAULT_CLI_DIR}${delimiter}${env[key]}` : DEFAULT_CLI_DIR;
  } else {
    env.PATH = DEFAULT_CLI_DIR;
  }
  return env;
}

// 每次跑安装器都给一个隔离的“项目根”和家目录：避免测试机器上真实的
// ~/.claude 与仓库自己的 .claude 触发重复加载告警，污染断言。
// SPECRUNE_BIN 默认清空：继承的开发者环境变量会让「依赖缺失」用例失真。
function run(args, opts = {}) {
  const home = opts.home ?? DEFAULT_HOME;
  if (opts.bin) ensureSpecruneDependency(resolve(dirname(opts.bin), ".."));
  const env = {
    ...process.env,
    SPECRUNE_BIN: "",
    HOME: home,
    USERPROFILE: home,
    ...opts.env,
  };
  if (!(opts.env && pathKey(opts.env))) withDefaultPath(env);
  return spawnSync(process.execPath, [opts.bin ?? BIN, ...args], {
    encoding: "utf8",
    cwd: opts.cwd ?? DEFAULT_CWD,
    env,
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
  return [...agents, ...commands].sort();
}

function assertInstalled(root) {
  const rels = expectedRels();
  assert.deepEqual(
    // 显式传空：隔离副本没有依赖树，模板里不该出现二进制，避免开发者本机
    // `npm i` 的结果影响这条断言。
    templateFiles("").map((f) => f.rel).sort(),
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

function ourHookCount(hooks, root = "") {
  let count = 0;
  const walk = (value) => {
    if (Array.isArray(value)) {
      for (const item of value) walk(item);
      return;
    }
    if (value && typeof value === "object") {
      if (isOurHookCommand(value.command, root)) count += 1;
      for (const item of Object.values(value)) walk(item);
    }
  };
  walk(hooks);
  return count;
}

function bundledName() {
  return process.platform === "win32" ? "specrune.exe" : "specrune";
}

// fakeBinary 必须可执行：安装结束时会用它跑 skills。返回的 bytes 仍然用于
// 校验“原样复制”，只是内容换成一个能输出 skills JSON 的假 CLI。
function fakeBinary() {
  const path = fakeSkillsCli(tempDir("specrune-claude-bin-"));
  return { path, bytes: readFileSync(path) };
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

test("全新 global 安装：落 agents、commands、settings 与状态", () => {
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

test("install -g 不带 --dir 时写 $HOME/.claude", () => {
  const home = tempDir("specrune-claude-home-default-");
  const res = run(["install", "-g"], { home });
  assert.equal(res.status, 0, res.stderr);
  const host = join(home, ".claude");
  assertInstalled(host);
  assert.ok(existsSync(join(host, "settings.json")), "global 安装应写 settings.json");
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
  const project = projectDir("specrune-claude-project-");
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
  const res = installGlobal(["--dry-run", "--dir", root]);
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
  assert.match(keep.stdout, /个文件未更新/);
  assert.match(keep.stdout, /加 --force 更新/);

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

  const forced = run(["uninstall", "--scope", "global", "--force", "--dir", root]);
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

  const res = run(["uninstall", "--scope", "global", "--dir", root]);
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

test("global 安装检测到项目级旧文件时默认拒绝，--force 才继续", () => {
  const project = tempDir("specrune-claude-dup-");
  const root = tempDir("specrune-claude-dup-cfg-");
  mkdirSync(join(project, ".specrune"), { recursive: true });
  mkdirSync(join(project, ".claude", "agents"), { recursive: true });
  writeFileSync(join(project, ".claude", "agents", "specrune-implement.md"), "<!-- legacy -->\n", "utf8");

  const blocked = installGlobal(["--dir", root], { cwd: project });
  assert.equal(blocked.status, 1);
  assert.match(blocked.stderr, /先卸载/);
  assert.ok(!existsSync(join(root, "agents")), "拒绝时不得写入全局 agents");

  const forced = installGlobal(["--dir", root, "--force"], { cwd: project });
  assert.equal(forced.status, 0, forced.stderr);
  assert.match(forced.stderr, /重复加载/);
});

test("global 安装检测到项目 settings 的 hook 也算已安装", () => {
  const project = tempDir("specrune-claude-dup-settings-");
  const root = tempDir("specrune-claude-dup-settings-cfg-");
  mkdirSync(join(project, ".specrune"), { recursive: true });
  mkdirSync(join(project, ".claude"), { recursive: true });
  writeFileSync(
    join(project, ".claude", "settings.json"),
    JSON.stringify(
      { hooks: { SessionStart: [{ hooks: [{ type: "command", command: HOOK_COMMAND }] }] } },
      null,
      2,
    ),
    "utf8",
  );

  const blocked = installGlobal(["--dir", root], { cwd: project });
  assert.equal(blocked.status, 1);
  assert.match(blocked.stderr, /先卸载/);
  assert.ok(!existsSync(join(root, "agents")), "拒绝时不得写入全局 agents");
});

test("project 安装检测到全局安装时默认拒绝，--force 才继续", () => {
  const project = projectDir("specrune-claude-dup-project-");
  const home = tempDir("specrune-claude-fake-home-");
  mkdirSync(join(home, ".claude", "agents"), { recursive: true });
  writeFileSync(join(home, ".claude", "agents", "specrune-implement.md"), "<!-- global -->\n", "utf8");

  const blocked = run(["install", "--scope", "project", "--dir", project], {
    cwd: project,
    home,
  });
  assert.equal(blocked.status, 1);
  assert.match(blocked.stderr, /先卸载/);
  assert.match(blocked.stderr, /--scope global/);

  const forced = run(["install", "--scope", "project", "--dir", project, "--force"], {
    cwd: project,
    home,
  });
  assert.equal(forced.status, 0, forced.stderr);
  assert.match(forced.stderr, /重复加载/);
});

test("不带 scope 默认 project：自动 init 并落项目文件，--developer 透传", () => {
  const project = tempDir("specrune-claude-default-project-");
  const log = join(project, "cli.log");
  const cli = fakeSkillsCli(project);
  const res = run(["install", "--developer", "Ada"], {
    cwd: project,
    env: { SPECRUNE_BIN: cli, SPECRUNE_FAKE_CLI_LOG: log },
  });
  assert.equal(res.status, 0, res.stderr);
  assert.ok(existsSync(join(project, ".claude", "agents", "specrune-check.md")));
  assert.ok(existsSync(join(project, ".specrune", "workflow.md")), "应自动 init");
  const initCall = cliCalls(log).find((args) => args[0] === "init");
  assert.deepEqual(initCall, ["init", "--dir", resolve(project), "--developer", "Ada"]);
});

test("自动 init 失败：退出 1、不写宿主文件，提示 --developer", () => {
  const project = tempDir("specrune-claude-init-fail-");
  const cli = fakeSkillsCli(project);
  const res = run(["install"], {
    cwd: project,
    env: { SPECRUNE_BIN: cli, SPECRUNE_FAKE_INIT_EXIT: "1" },
  });
  assert.equal(res.status, 1);
  assert.match(res.stderr, /自动初始化项目失败/);
  assert.match(res.stderr, /--developer/);
  assert.ok(!existsSync(join(project, ".claude")), "不得写入插件文件");
});

test("-g 等价 --scope global：只写全局目录，不创建 .specrune", () => {
  const root = tempDir("specrune-claude-short-g-");
  const project = tempDir("specrune-claude-short-g-cwd-");
  const res = run(["install", "-g", "--dir", root], { cwd: project });
  assert.equal(res.status, 0, res.stderr);
  const state = readJson(join(root, "specrune-install.json"));
  assert.equal(state.protocol, 1);
  assert.ok(!existsSync(join(project, ".specrune")), "global 安装不得创建项目核心");
});

test("-g 与 --scope 同时出现是用法错误", () => {
  assert.equal(run(["install", "-g", "--scope", "global"]).status, 2);
  assert.equal(run(["install", "--scope", "project", "-g"]).status, 2);
});

// fakeSkillsCli 是可执行的假 specrune：记录 skills 参数并输出稳定 JSON。
function fakeSkillsCli(root) {
  const dir = join(root, "fake-cli");
  mkdirSync(dir, { recursive: true });
  const script = join(dir, "fake-skills-cli.mjs");
  writeFileSync(
    script,
    `import { appendFileSync, mkdirSync, writeFileSync } from "node:fs";
import { join } from "node:path";
const args = process.argv.slice(2);
const log = process.env.SPECRUNE_FAKE_CLI_LOG;
if (log) appendFileSync(log, JSON.stringify(args) + "\\n");
const pick = (flag) => { const i = args.indexOf(flag); return i >= 0 ? args[i + 1] : ""; };
if (args[0] === "init") {
  const code = Number(process.env.SPECRUNE_FAKE_INIT_EXIT || 0);
  const dir = pick("--dir");
  if (code === 0 && dir) {
    mkdirSync(join(dir, ".specrune"), { recursive: true });
    writeFileSync(join(dir, ".specrune", "workflow.md"), "# workflow\\n");
  }
  process.exit(code);
}
const scope = pick("--scope") || "global";
process.stdout.write(JSON.stringify({
  adapter: pick("--adapter"),
  scope,
  sharedRoot: "/fake/" + scope + "/agents/skills",
  extraRoots: [{ adapter: "claude", root: "/fake/" + scope + "/claude/skills", mode: "symlink" }],
  created: [], updated: [], skipped: [], removed: [], warnings: [],
  managed: true, files: 1, missing: [], drifted: [],
}));
process.exit(Number(process.env.SPECRUNE_FAKE_CLI_EXIT || 0));
`,
    "utf8",
  );
  if (process.platform === "win32") {
    const cmd = join(dir, "specrune.cmd");
    writeFileSync(
      cmd,
      `@echo off\r\n"${process.execPath}" "${script}" %*\r\nexit /b %errorlevel%\r\n`,
      "utf8",
    );
    return cmd;
  }
  const shim = join(dir, "specrune");
  writeFileSync(shim, `#!/bin/sh\nexec "${process.execPath}" "${script}" "$@"\n`, "utf8");
  chmodSync(shim, 0o755);
  return shim;
}

function cliCalls(logPath) {
  if (!existsSync(logPath)) return [];
  return readFileSync(logPath, "utf8")
    .split("\n")
    .filter((line) => line.trim() !== "")
    .map((line) => JSON.parse(line));
}

test("install 调 skills install；uninstall 调 skills remove；status 合并状态", () => {
  const root = tempDir("specrune-claude-skills-");
  const log = join(root, "cli.log");
  const cli = fakeSkillsCli(root);
  const env = { SPECRUNE_BIN: cli, SPECRUNE_FAKE_CLI_LOG: log };

  const res = installGlobal(["--dir", root], { env });
  assert.equal(res.status, 0, res.stderr);
  const installCall = cliCalls(log).find((args) => args[0] === "skills" && args[1] === "install");
  assert.deepEqual(installCall, [
    "skills",
    "install",
    "--adapter",
    "claude",
    "--scope",
    "global",
    "--json",
  ]);
  const state = readJson(join(root, "specrune-install.json"));
  assert.equal(state.skills.scope, "global");
  assert.equal(state.skills.extraRoots[0].root, "/fake/global/claude/skills");
  assert.equal(state.cli, "bundled");

  const status = run(["status", "--json", "--dir", root], { env });
  assert.equal(status.status, 0, status.stderr);
  const payload = JSON.parse(status.stdout);
  assert.equal(payload.skills.source, "cli");
  assert.equal(payload.skills.scope, "global");
  assert.equal(payload.otherScope.scope, "project");

  const un = run(["uninstall", "--dir", root], { env });
  assert.equal(un.status, 0, un.stderr);
  const removeCall = cliCalls(log).find((args) => args[0] === "skills" && args[1] === "remove");
  assert.deepEqual(removeCall, [
    "skills",
    "remove",
    "--adapter",
    "claude",
    "--scope",
    "global",
    "--json",
  ]);
});

test("skills 失败时安装退出非 0 并给出重跑命令", () => {
  const root = tempDir("specrune-claude-skills-fail-");
  const log = join(root, "cli.log");
  const cli = fakeSkillsCli(root);
  const res = installGlobal(["--dir", root], {
    env: { SPECRUNE_BIN: cli, SPECRUNE_FAKE_CLI_LOG: log, SPECRUNE_FAKE_CLI_EXIT: "1" },
  });
  assert.equal(res.status, 1);
  assert.match(res.stderr, /技能安装失败/);
  assert.match(res.stderr, /重跑: specrune skills install/);
  assert.match(res.stderr, /安装未完成/);
  assert.ok(existsSync(join(root, "agents", "specrune-implement.md")));
});

test("skills 失败的重跑命令给含空格的路径加引号", () => {
  const root = tempDir("specrune-claude-rerun-");
  const project = join(root, "my project");
  mkdirSync(join(project, ".specrune"), { recursive: true });
  const cli = fakeSkillsCli(join(root, "cli"));
  const res = run(["install", "--scope", "project", "--dir", project], {
    cwd: project,
    env: { SPECRUNE_BIN: cli, SPECRUNE_FAKE_CLI_EXIT: "1" },
  });
  assert.equal(res.status, 1);
  assert.ok(
    res.stderr.includes(`--dir "${resolve(project)}"`),
    `重跑命令必须给含空格的路径加引号：${res.stderr}`,
  );
});

function expectedHookCommand(root) {
  return `${JSON.stringify(join(resolve(root), ...bundledRel().split("/")))} hook-claude`;
}

test("SPECRUNE_BIN 指向的平台二进制复制到宿主根并按原始字节记账", () => {
  const root = tempDir("specrune-claude-bundled-");
  const { path: source, bytes } = fakeBinary();
  const res = installGlobal(["--dir", root], { env: { SPECRUNE_BIN: source } });
  assert.equal(res.status, 0, res.stderr);

  const target = join(root, ...bundledRel().split("/"));
  assert.ok(existsSync(target), `缺 ${target}`);
  assert.deepEqual(readFileSync(target), bytes, "二进制必须逐字节原样复制");
  if (process.platform !== "win32") {
    assert.notEqual(statSync(target).mode & 0o111, 0, "POSIX 上二进制必须有可执行位");
  }

  const state = readJson(join(root, "specrune-install.json"));
  const entry = state.files.find((file) => file.path === bundledRel());
  assert.ok(entry, "状态文件必须登记二进制");
  assert.equal(entry.sha256, createHash("sha256").update(bytes).digest("hex"));

  const settings = readJson(join(root, "settings.json"));
  assert.equal(ourHookCount(settings.hooks, root), 4);
  assert.equal(
    settings.hooks.SessionStart[0].hooks[0].command,
    expectedHookCommand(root),
    "hook 命令必须改写为带引号的绝对路径",
  );

  const status = JSON.parse(run(["status", "--json", "--dir", root]).stdout);
  assert.equal(status.binary.state, "ok");
  assert.equal(status.settings.command, expectedHookCommand(root));

  // 同一份字节重装必须判未变；被改过则 status 报 modified。
  const again = installGlobal(["--dir", root], { env: { SPECRUNE_BIN: source } });
  assert.equal(again.status, 0, again.stderr);
  assert.match(again.stdout, /未变 /);
  writeFileSync(target, Buffer.concat([bytes, Buffer.from([0x00])]));
  const tainted = JSON.parse(run(["status", "--json", "--dir", root]).stdout);
  assert.equal(tainted.binary.state, "modified");
});

function expectedGlobalHookCommand(source) {
  return `${JSON.stringify(resolve(source))} hook-claude`;
}

test("project 安装不复制 CLI 二进制，hook 指向全局 CLI，状态记录 cli=global", () => {
  const project = projectDir("specrune-claude-project-cli-");
  const { path: source } = fakeBinary();
  const home = tempDir("specrune-claude-project-cli-home-");
  const env = { SPECRUNE_BIN: source };

  const res = run(["install", "--scope", "project", "--dir", project], {
    cwd: project,
    home,
    env,
  });
  assert.equal(res.status, 0, res.stderr);
  assert.ok(
    !existsSync(join(project, ".claude", ...bundledRel().split("/"))),
    "project 模式不得把 CLI 复制进项目",
  );

  const root = join(project, ".claude");
  const settingsPath = join(root, "settings.json");
  const settings = JSON.parse(readFileSync(settingsPath, "utf8"));
  assert.equal(
    settings.hooks.SessionStart[0].hooks[0].command,
    expectedGlobalHookCommand(source),
    "hook 必须指向解析到的全局 CLI",
  );
  // 留一个用户键，确保卸载后 settings.json 不会被整体删掉，便于验证擦除。
  settings.userKey = "keep";
  writeFileSync(settingsPath, JSON.stringify(settings, null, 2) + "\n", "utf8");

  const statePath = join(project, ".specrune", ".state", "plugins", "claude.json");
  const state = readJson(statePath);
  assert.equal(state.cli, "global");
  assert.equal(state.cliPath, resolve(source));
  assert.equal(state.files.some((file) => file.path === bundledRel()), false);

  const status = JSON.parse(
    run(["status", "--json", "--scope", "project", "--dir", project], { cwd: project, home, env })
      .stdout,
  );
  assert.equal(status.cli, "global");
  assert.equal(status.settings.command, expectedGlobalHookCommand(source));

  // 卸载时不依赖当前解析：状态里的 cliPath 足以认出全局 CLI 命令。
  const un = run(["uninstall", "--scope", "project", "--dir", project], {
    cwd: project,
    home,
    env: { SPECRUNE_BIN: "" },
  });
  assert.equal(un.status, 0, un.stderr);
  const keptRaw = readFileSync(settingsPath, "utf8");
  assert.equal(settingsHasOurHook(keptRaw, root, [source]), false, "全局 CLI hook 应被摘掉");
  assert.equal(JSON.parse(keptRaw).userKey, "keep", "用户键必须保留");
});

test("宿主根含空格时 hook 命令仍可执行，重装判定未变", () => {
  const root = join(tempDir("specrune-claude-space-"), "John Doe", ".claude");
  const { path: source } = fakeBinary();
  const first = installGlobal(["--dir", root], { env: { SPECRUNE_BIN: source } });
  assert.equal(first.status, 0, first.stderr);

  const command = readJson(join(root, "settings.json")).hooks.SessionStart[0].hooks[0].command;
  assert.equal(command, expectedHookCommand(root), "带空格路径必须整体加引号");

  const second = installGlobal(["--dir", root], { env: { SPECRUNE_BIN: source } });
  assert.equal(second.status, 0, second.stderr);
  assert.match(second.stdout, /未变 /, "同一路径重装不得判成改动");
  assert.equal(ourHookCount(readJson(join(root, "settings.json")).hooks, root), 4);
});

test("从 npm 全局布局解析平台二进制（specrune 锚 + 提升的同级平台包）", () => {
  const root = tempDir("specrune-claude-npmlayout-");
  const pkgDir = copyPackage(join(root, "node_modules", "specrune-claude"));
  const platformPkg = `specrune-${process.platform === "win32" ? "windows" : process.platform}-${process.arch}`;
  const binName = bundledName();
  const bin = join(root, "node_modules", platformPkg, "bin", binName);
  mkdirSync(dirname(bin), { recursive: true });
  const bytes = Buffer.from([0x7f, 0x45, 0x4c, 0x46, 0x00, 0xff]);
  writeFileSync(bin, bytes);
  writeFileSync(
    join(root, "node_modules", platformPkg, "package.json"),
    JSON.stringify({ name: platformPkg, version: "0.0.0" }),
    "utf8",
  );
  mkdirSync(join(root, "node_modules", "specrune"), { recursive: true });
  writeFileSync(
    join(root, "node_modules", "specrune", "package.json"),
    JSON.stringify({ name: "specrune", version: "0.0.0" }),
    "utf8",
  );

  const cfg = join(root, "host");
  const res = run(["install", "--scope", "global", "--dir", cfg], {
    bin: join(pkgDir, "bin", "specrune-claude.mjs"),
    env: { SPECRUNE_BIN: "" },
  });
  // 这里的“平台二进制”是故意不可执行的字节，用于验证原样复制；技能调用会
  // 按新语义失败并让 install 退出 1，但复制与 settings 合并在失败前已完成。
  assert.equal(res.status, 1, res.stderr);
  assert.match(res.stderr, /安装未完成/);

  // 解析链必须与 OpenCode/Pi/DSH 同款：依赖锚 → 提升的平台包 → fs 兜底。
  assert.deepEqual(readFileSync(join(cfg, ...bundledRel().split("/"))), bytes);
  const settings = readJson(join(cfg, "settings.json"));
  assert.equal(settings.hooks.SessionStart[0].hooks[0].command, expectedHookCommand(cfg));
});

test("hook 命令换成绝对路径时保留用户 hooks 与 env", () => {
  const root = tempDir("specrune-claude-merge-user-");
  mkdirSync(root, { recursive: true });
  const settingsPath = join(root, "settings.json");
  writeFileSync(
    settingsPath,
    JSON.stringify(
      {
        model: "opus",
        env: { MY_KEY: "x" },
        hooks: {
          Stop: [{ hooks: [{ type: "command", command: "echo stop" }] }],
          SessionStart: [
            { matcher: "startup", hooks: [{ type: "command", command: "echo hi" }] },
          ],
        },
      },
      null,
      2,
    ) + "\n",
    "utf8",
  );
  const { path: source } = fakeBinary();
  const res = installGlobal(["--dir", root], { env: { SPECRUNE_BIN: source } });
  assert.equal(res.status, 0, res.stderr);

  const doc = readJson(settingsPath);
  assert.equal(doc.model, "opus");
  assert.equal(doc.env.MY_KEY, "x");
  assert.equal(doc.env[ENV_KEY], "1");
  assert.equal(ourHookCount(doc.hooks, root), 4);
  const startup = doc.hooks.SessionStart.find((g) => g.matcher === "startup");
  assert.equal(startup.hooks.length, 2, "用户条目与我们的条目应并存");
  assert.equal(startup.hooks[0].command, "echo hi");
  assert.ok(doc.hooks.Stop, "用户的 Stop hooks 必须保留");
});

test("升级替换旧的裸命令与旧绝对路径，不重复追加", () => {
  const root = tempDir("specrune-claude-upgrade-");
  const settingsPath = join(root, "settings.json");
  mkdirSync(root, { recursive: true });
  writeFileSync(settingsPath, defaultSettings(), "utf8");
  const { path: source } = fakeBinary();

  const first = installGlobal(["--dir", root], { env: { SPECRUNE_BIN: source } });
  assert.equal(first.status, 0, first.stderr);
  let doc = readJson(settingsPath);
  assert.equal(ourHookCount(doc.hooks, root), 4);
  assert.equal(ourHookCount(doc.hooks), 0, "裸命令必须已被替换");
  assert.equal(doc.hooks.SessionStart[0].hooks.length, 1, "不得追加第二条");

  // 模拟上一版安装：把命令改成同根 specrune/bin/ 下的旧文件名。
  const oldCommand = `${JSON.stringify(join(root, "specrune", "bin", "specrune-old"))} hook-claude`;
  const mutate = (value) => {
    if (Array.isArray(value)) return value.map(mutate);
    if (value && typeof value === "object") {
      const next = {};
      for (const [key, item] of Object.entries(value)) next[key] = mutate(item);
      if (isOurHookCommand(next.command, root)) next.command = oldCommand;
      return next;
    }
    return value;
  };
  doc = mutate(doc);
  writeFileSync(settingsPath, JSON.stringify(doc, null, 2) + "\n", "utf8");

  const second = installGlobal(["--dir", root], { env: { SPECRUNE_BIN: source } });
  assert.equal(second.status, 0, second.stderr);
  doc = readJson(settingsPath);
  assert.equal(ourHookCount(doc.hooks, root), 4);
  assert.equal(ourHookCount(doc.hooks), 0, "旧路径必须已被替换");
  assert.equal(doc.hooks.SessionStart[0].hooks.length, 1, "不得追加第二条");
  assert.doesNotMatch(JSON.stringify(doc), /specrune-old/);
});

test("卸载删除自带二进制并擦除本工具命令，用户 hooks 保留", () => {
  const root = tempDir("specrune-claude-uninstall-bundled-");
  const { path: source } = fakeBinary();
  assert.equal(installGlobal(["--dir", root], { env: { SPECRUNE_BIN: source } }).status, 0);
  const settingsPath = join(root, "settings.json");
  const doc = readJson(settingsPath);
  doc.env.MY_KEY = "x";
  doc.hooks.Stop = [{ hooks: [{ type: "command", command: "echo stop" }] }];
  writeFileSync(settingsPath, JSON.stringify(doc, null, 2) + "\n", "utf8");
  assert.ok(existsSync(join(root, ...bundledRel().split("/"))));

  const res = run(["uninstall", "--dir", root], { env: { SPECRUNE_BIN: source } });
  assert.equal(res.status, 0, res.stderr);
  assert.ok(!existsSync(join(root, "specrune")), "二进制目录应被删除");
  assert.ok(!existsSync(join(root, "specrune-install.json")), "状态文件应删除");

  const kept = readJson(settingsPath);
  assert.equal(ourHookCount(kept.hooks, root), 0);
  assert.ok(kept.hooks.Stop, "用户的 Stop hooks 必须保留");
  assert.equal(kept.env.MY_KEY, "x");
});

test("缺 specrune 依赖：保留裸命令并告警", () => {
  const root = tempDir("specrune-claude-missing-");
  const res = installGlobal(["--dir", root], { env: { SPECRUNE_BIN: "" } });
  assert.equal(res.status, 0, res.stderr);
  assert.match(res.stderr, /缺少 specrune 依赖/);
  assert.match(res.stderr, /保留裸/);
  const doc = readJson(join(root, "settings.json"));
  assert.equal(ourHookCount(doc.hooks, root), 4);
  assert.equal(doc.hooks.SessionStart[0].hooks[0].command, HOOK_COMMAND);
  assert.ok(!existsSync(join(root, "specrune")), "依赖缺失时不应写二进制目录");
});

test("--dry-run 打印二进制与最终 hook 命令，不写盘", () => {
  const root = tempDir("specrune-claude-dry-bundled-");
  const { path: source } = fakeBinary();
  const res = installGlobal(["--dry-run", "--dir", root], { env: { SPECRUNE_BIN: source } });
  assert.equal(res.status, 0, res.stderr);
  assert.ok(res.stdout.includes(source), "应打印解析到的二进制路径");
  assert.ok(res.stdout.includes(expectedHookCommand(root)), "应打印最终 hook 命令");
  assert.ok(!existsSync(join(root, "specrune")), "dry-run 不应创建二进制目录");
  assert.ok(!existsSync(join(root, "settings.json")), "dry-run 不应创建 settings.json");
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

test("旧版 specrune 缺 installer-core 时提示升级，而不是抛裸模块错误", () => {
  const root = tempDir("specrune-claude-old-core-");
  const pkgDir = copyPackage(join(root, "node_modules", "specrune-claude"));
  // 只造依赖清单，不放 lib/installer-core.mjs：模拟没有共享核心的旧版 specrune。
  const specruneDir = join(root, "node_modules", "specrune");
  mkdirSync(specruneDir, { recursive: true });
  writeFileSync(
    join(specruneDir, "package.json"),
    JSON.stringify({ name: "specrune", version: "0.0.1", type: "module" }),
    "utf8",
  );
  const res = spawnSync(process.execPath, [join(pkgDir, "bin", "specrune-claude.mjs"), "status"], {
    encoding: "utf8",
    cwd: root,
    env: { ...process.env, HOME: root, USERPROFILE: root },
  });
  assert.equal(res.status, 1);
  assert.match(res.stderr, /当前 specrune 版本不含 installer-core/);
  assert.match(res.stderr, /请升级 specrune/);
});
