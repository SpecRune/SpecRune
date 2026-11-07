// installer-core 的独立单测：用 fake adapter 锁住通用编排。
// 不触碰真实宿主目录；所有安装落点都在系统临时目录里。
import test from "node:test";
import assert from "node:assert/strict";
import {
  existsSync,
  mkdirSync,
  mkdtempSync,
  readFileSync,
  rmSync,
  writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join, resolve } from "node:path";

import {
  INSTALLER_CORE_VERSION,
  contentHash,
  createInstaller,
  rawHash,
} from "../lib/installer-core.mjs";

function tempDir(t) {
  const dir = mkdtempSync(join(tmpdir(), "specrune-installer-core-"));
  t.after(() => rmSync(dir, { recursive: true, force: true }));
  return dir;
}

function makeAdapter(overrides = {}) {
  const adapter = {
    name: "fake",
    displayName: "specrune-fake",
    command: "specrune-fake",
    version: "9.9.9",
    protocol: 1,
    coreVersion: INSTALLER_CORE_VERSION,
    defaultScope: "global",
    resolveTargets(opts) {
      if (opts.scope === "project") {
        const projectRoot = resolve(opts.dir || process.cwd());
        return {
          scope: "project",
          projectRoot,
          root: join(projectRoot, ".fake"),
          statePath: join(projectRoot, ".specrune", ".state", "plugins", "fake.json"),
        };
      }
      const root = resolve(opts.dir || join(tmpdir(), "specrune-fake-global"));
      return {
        scope: "global",
        projectRoot: null,
        root,
        statePath: join(root, "specrune-install.json"),
      };
    },
    templateFiles() {
      return [
        { rel: "plugin.txt", content: `plugin-v${adapterState.version}\n` },
        { rel: "agents/a.txt", content: `agent-v${adapterState.version}\n` },
      ];
    },
    ...overrides,
  };
  const adapterState = { version: 1 };
  return { adapter, adapterState };
}

function defaultSkills(args) {
  return {
    status: 0,
    stdout: JSON.stringify({
      scope: args.includes("project") ? "project" : "global",
      sharedRoot: "/skills",
      extraRoots: [],
      warnings: [],
    }),
    stderr: "",
  };
}

function harness(adapterOverrides = {}, coreOverrides = {}) {
  const { adapter, adapterState } = makeAdapter(adapterOverrides);
  const stdout = [];
  const stderr = [];
  const calls = [];
  const { skills = defaultSkills } = coreOverrides;

  const installer = createInstaller(adapter, {
    locateBinary: () => "",
    spawnSkills: (binary, args) => {
      const result = skills(args, binary);
      calls.push({ binary, args, result });
      return result;
    },
    stdout: { write: (text) => (stdout.push(text), true) },
    stderr: { write: (text) => (stderr.push(text), true) },
  });

  return {
    adapter,
    adapterState,
    installer,
    calls,
    clear: () => {
      stdout.length = 0;
      stderr.length = 0;
    },
    stdout: () => stdout.join(""),
    stderr: () => stderr.join(""),
  };
}

function skillInstallCalls(calls) {
  return calls.filter((call) => call.args[0] === "skills" && call.args[1] === "install");
}

function skillRemoveCalls(calls) {
  return calls.filter((call) => call.args[0] === "skills" && call.args[1] === "remove");
}

test("parse：install/uninstall/status 与通用参数", () => {
  const h = harness();

  const install = h.installer.parse([
    "install",
    "--scope=project",
    "--dir",
    "somewhere",
    "--dry-run",
    "--force",
  ]);
  assert.equal(install.command, "install");
  assert.equal(install.scope, "project");
  assert.equal(install.dir, "somewhere");
  assert.equal(install.dryRun, true);
  assert.equal(install.force, true);

  const uninstall = h.installer.parse(["uninstall", "--scope", "global"]);
  assert.equal(uninstall.command, "uninstall");
  assert.equal(uninstall.scope, "global");

  const status = h.installer.parse(["status", "--json"]);
  assert.equal(status.command, "status");
  assert.equal(status.json, true);

  assert.throws(() => h.installer.parse(["install", "--json"]), /不支持 --json/);
  assert.throws(() => h.installer.parse(["status", "--dry-run"]), /不支持 --dry-run/);
  assert.throws(() => h.installer.parse(["status", "--force"]), /不支持 --force/);
  assert.throws(() => h.installer.parse(["install", "--scope", "nope"]), /--scope 取值无效/);
});

test("parse：未知 scope 退出码 2", async (t) => {
  const root = tempDir(t);
  const h = harness();

  const code = await h.installer.main(["install", "--dir", root, "--scope", "nope"]);
  assert.equal(code, 2);
  assert.match(h.stderr(), /^specrune-fake: --scope 取值无效/);
  assert.match(h.stderr(), /用法:/);
  assert.equal(h.stdout(), "");
});

test("parse：--help 输出用法并返回 0", async () => {
  const h = harness();
  const code = await h.installer.main(["--help"]);

  assert.equal(code, 0);
  assert.match(h.stdout(), /specrune-fake/);
  assert.match(h.stdout(), /用法:/);
  assert.equal(h.stderr(), "");
});

test("parse：adapter.options 接受额外取值选项", () => {
  const h = harness({
    options: [
      { name: "--home", key: "home" },
      { name: "--profile", key: "profile" },
    ],
  });
  const opts = h.installer.parse([
    "install",
    "--home=/tmp/dsh-home",
    "--profile",
    "work",
  ]);
  assert.equal(opts.home, "/tmp/dsh-home");
  assert.equal(opts.profile, "work");
});

test("adapter.coreVersion 不匹配时报错并给出对应升级方向", () => {
  assert.throws(
    () => harness({ coreVersion: INSTALLER_CORE_VERSION + 1 }),
    /请升级 specrune CLI/,
  );
  assert.throws(
    () => harness({ coreVersion: INSTALLER_CORE_VERSION - 1 }),
    /请升级 fake 插件/,
  );
});

test("scope 纠正：requested → actual，输出实际 scope", async (t) => {
  const root = tempDir(t);
  mkdirSync(join(root, ".specrune"), { recursive: true });
  const h = harness({
    actualScope: (requested) => ({
      scope: "project",
      correctedFrom: requested === "global" ? "global" : "",
    }),
  });

  const code = await h.installer.main(["install", "--dir", root]);
  assert.equal(code, 0);
  assert.ok(existsSync(join(root, ".fake", "plugin.txt")));
  assert.match(h.stdout(), /scope=project/);
  assert.match(h.stderr(), /已按 project 安装/);
  assert.ok(
    existsSync(join(root, ".specrune", ".state", "plugins", "fake.json")),
  );
});

test("project 前置：缺 .specrune 拒绝安装", async (t) => {
  const root = tempDir(t);
  const h = harness();

  const code = await h.installer.main(["install", "--scope", "project", "--dir", root]);
  assert.equal(code, 1);
  assert.match(h.stderr(), /项目未初始化/);
  assert.equal(existsSync(join(root, ".fake")), false);
  assert.equal(skillInstallCalls(h.calls).length, 0);
});

test("互斥：另一 scope 存在时默认拒绝", async (t) => {
  const root = tempDir(t);
  mkdirSync(join(root, ".specrune"), { recursive: true });
  const h = harness({
    detectOtherScope: () => ({
      scope: "global",
      root: join(root, "global-fake"),
      found: ["plugin.txt"],
      installed: true,
    }),
  });

  const code = await h.installer.main(["install", "--scope", "project", "--dir", root]);
  assert.equal(code, 1);
  assert.match(h.stderr(), /已有 fake 安装/);
  assert.equal(existsSync(join(root, ".fake", "plugin.txt")), false);
  assert.equal(skillInstallCalls(h.calls).length, 0);
});

test("互斥：--force 继续并警告", async (t) => {
  const root = tempDir(t);
  mkdirSync(join(root, ".specrune"), { recursive: true });
  const h = harness({
    detectOtherScope: () => ({
      scope: "global",
      root: join(root, "global-fake"),
      found: ["plugin.txt"],
      installed: true,
    }),
  });

  const code = await h.installer.main([
    "install",
    "--scope",
    "project",
    "--dir",
    root,
    "--force",
  ]);
  assert.equal(code, 0);
  assert.ok(existsSync(join(root, ".fake", "plugin.txt")));
  assert.match(h.stderr(), /--force/);
  assert.equal(skillInstallCalls(h.calls).length, 1);
});

test("state：写读、哈希与所有权；改过的文件默认保留，--force 覆盖", async (t) => {
  const root = tempDir(t);
  const h = harness();

  assert.equal(await h.installer.main(["install", "--dir", root]), 0);
  const statePath = join(root, "specrune-install.json");
  const state = JSON.parse(readFileSync(statePath, "utf8"));
  assert.equal(state.protocol, 1);
  assert.equal(state.version, "9.9.9");
  assert.equal(state.cli, "path");
  assert.deepEqual(
    state.files.map((file) => file.path),
    ["plugin.txt", "agents/a.txt"],
  );
  assert.equal(state.files[0].sha256, contentHash("plugin-v1\n"));
  assert.equal(state.files[1].sha256, contentHash("agent-v1\n"));

  // 我们上一版写的、用户没动过：升级直接覆盖。
  h.adapterState.version = 2;
  assert.equal(await h.installer.main(["install", "--dir", root]), 0);
  assert.equal(readFileSync(join(root, "plugin.txt"), "utf8"), "plugin-v2\n");

  // 用户改过：默认保留，并在下次安装时仍然跳过。
  writeFileSync(join(root, "plugin.txt"), "user edit\n");
  h.adapterState.version = 3;
  assert.equal(await h.installer.main(["install", "--dir", root]), 0);
  assert.equal(readFileSync(join(root, "plugin.txt"), "utf8"), "user edit\n");
  assert.match(h.stderr(), /plugin\.txt: 已存在且内容与当前模板不同/);

  // --force 覆盖用户改动。
  assert.equal(await h.installer.main(["install", "--dir", root, "--force"]), 0);
  assert.equal(readFileSync(join(root, "plugin.txt"), "utf8"), "plugin-v3\n");
});

test("stateFields：cli 兜底放在 adapter 字段之后，保持旧状态键序", async (t) => {
  const root = tempDir(t);
  const h = harness({
    stateFields: () => ({
      home: "/home",
      profile: "work",
      cli: "bundled",
      cliPath: "/bin/specrune",
    }),
  });

  assert.equal(await h.installer.main(["install", "--dir", root]), 0);
  const state = JSON.parse(readFileSync(join(root, "specrune-install.json"), "utf8"));
  assert.deepEqual(Object.keys(state), [
    "protocol",
    "version",
    "home",
    "profile",
    "cli",
    "cliPath",
    "files",
    "skills",
  ]);
  assert.equal(state.cli, "bundled");
  assert.equal(state.cliPath, "/bin/specrune");
});

test("skills fail-open：失败时插件仍安装成功并给出重跑命令", async (t) => {
  const root = tempDir(t);
  const h = harness(
    {},
    {
      skills: () => ({ status: 1, stdout: "", stderr: "boom" }),
    },
  );

  const code = await h.installer.main(["install", "--dir", root]);
  assert.equal(code, 0);
  assert.ok(existsSync(join(root, "plugin.txt")));
  assert.ok(existsSync(join(root, "specrune-install.json")));
  const state = JSON.parse(readFileSync(join(root, "specrune-install.json"), "utf8"));
  assert.equal(state.skills, undefined);
  assert.match(h.stderr(), /技能安装失败/);
  assert.match(h.stderr(), /重跑: specrune skills install --adapter fake/);
  assert.match(h.stderr(), /boom/);
});

test("skills fail-open：spawn 抛错也不阻断插件安装", async (t) => {
  const root = tempDir(t);
  const h = harness(
    {},
    {
      skills: () => {
        throw new Error("spawn failed");
      },
    },
  );

  const code = await h.installer.main(["install", "--dir", root]);
  assert.equal(code, 0);
  assert.ok(existsSync(join(root, "plugin.txt")));
  assert.match(h.stderr(), /spawn failed/);
  assert.match(h.stderr(), /重跑:/);
});

test("uninstall：先 skills remove，再删文件，再清空目录", async (t) => {
  const root = tempDir(t);
  const plugin = join(root, "plugin.txt");
  const statePath = join(root, "specrune-install.json");
  const order = [];
  let pluginAtSkillsRemove = null;
  let pluginAtExtra = null;
  let stateAtExtra = null;

  const h = harness(
    {
      scrubOwnedConfig: () => {
        order.push("scrub");
        return null;
      },
      uninstallExtra: () => {
        order.push("extra");
        pluginAtExtra = existsSync(plugin);
        stateAtExtra = existsSync(statePath);
        return {};
      },
    },
    {
      skills: (args) => {
        if (args[1] === "remove") {
          order.push("skills-remove");
          pluginAtSkillsRemove = existsSync(plugin);
        }
        return defaultSkills(args);
      },
    },
  );

  assert.equal(await h.installer.main(["install", "--dir", root]), 0);
  order.length = 0;

  const code = await h.installer.main(["uninstall", "--dir", root]);
  assert.equal(code, 0);
  assert.equal(pluginAtSkillsRemove, true);
  assert.equal(pluginAtExtra, false);
  assert.equal(stateAtExtra, false);
  assert.equal(existsSync(plugin), false);
  assert.equal(existsSync(join(root, "agents", "a.txt")), false);
  assert.equal(existsSync(statePath), false);
  assert.equal(existsSync(root), false);
  assert.deepEqual(order, ["skills-remove", "scrub", "extra"]);
  assert.match(h.stdout(), /删除 2 \/ 保留 0/);
});

test("templateFiles：Buffer 按原始字节落盘，状态与 status 用字节哈希", async (t) => {
  const root = tempDir(t);
  const bytes = Buffer.from([0x7f, 0x45, 0x4c, 0x46, 0x00, 0xff, 0x0a, 0x0d]);
  const h = harness({
    templateFiles: () => [
      { rel: "bin/tool", content: bytes },
      { rel: "plugin.txt", content: "text\n" },
    ],
    isBinaryRel: (rel) => rel === "bin/tool",
  });

  assert.equal(await h.installer.main(["install", "--dir", root]), 0);
  assert.deepEqual(
    readFileSync(join(root, "bin", "tool")),
    bytes,
    "二进制不能被 utf8 编码破坏",
  );
  const state = JSON.parse(readFileSync(join(root, "specrune-install.json"), "utf8"));
  const binaryEntry = state.files.find((file) => file.path === "bin/tool");
  const textEntry = state.files.find((file) => file.path === "plugin.txt");
  assert.equal(binaryEntry.sha256, rawHash(bytes));
  assert.equal(textEntry.sha256, contentHash("text\n"));

  h.clear();
  assert.equal(await h.installer.main(["status", "--dir", root, "--json"]), 0);
  const status = JSON.parse(h.stdout()).files;
  assert.deepEqual(
    status.map((file) => [file.path, file.state]),
    [
      ["bin/tool", "ok"],
      ["plugin.txt", "ok"],
    ],
  );

  // 改一个字节就必须判成 modified；卸载默认保留，--force 才删。
  const edited = Buffer.from(bytes);
  edited[0] = 0x00;
  writeFileSync(join(root, "bin", "tool"), edited);
  h.clear();
  assert.equal(await h.installer.main(["status", "--dir", root, "--json"]), 0);
  assert.deepEqual(
    JSON.parse(h.stdout()).files.map((file) => [file.path, file.state]),
    [
      ["bin/tool", "modified"],
      ["plugin.txt", "ok"],
    ],
  );
  assert.equal(await h.installer.main(["uninstall", "--dir", root]), 0);
  assert.deepEqual(readFileSync(join(root, "bin", "tool")), edited);
  assert.equal(existsSync(join(root, "plugin.txt")), false);
});

test("uninstall：改过的文件默认保留，--force 删除", async (t) => {
  const root = tempDir(t);
  const plugin = join(root, "plugin.txt");
  const h = harness();

  assert.equal(await h.installer.main(["install", "--dir", root]), 0);
  writeFileSync(plugin, "user edit\n");
  assert.equal(await h.installer.main(["uninstall", "--dir", root]), 0);
  assert.equal(readFileSync(plugin, "utf8"), "user edit\n");
  assert.match(h.stderr(), /内容已被修改，未删除/);
  assert.equal(existsSync(join(root, "specrune-install.json")), false);

  assert.equal(await h.installer.main(["install", "--dir", root, "--force"]), 0);
  writeFileSync(plugin, "user edit again\n");
  assert.equal(await h.installer.main(["uninstall", "--dir", root, "--force"]), 0);
  assert.equal(existsSync(plugin), false);
});

test("uninstall：状态文件里的越界条目不能阻断卸载", async (t) => {
  const parent = tempDir(t);
  const root = join(parent, "root");
  const outside = join(parent, "escape.txt");
  writeFileSync(outside, "user file\n");
  const h = harness();

  assert.equal(await h.installer.main(["install", "--dir", root]), 0);
  const statePath = join(root, "specrune-install.json");
  const state = JSON.parse(readFileSync(statePath, "utf8"));
  state.files.push({ path: "../escape.txt", sha256: "not-ours" });
  writeFileSync(statePath, `${JSON.stringify(state, null, 2)}\n`);

  const code = await h.installer.main(["uninstall", "--dir", root]);
  assert.equal(code, 0);
  assert.match(h.stderr(), /越界/);
  assert.equal(readFileSync(outside, "utf8"), "user file\n", "不能删除中立目录之外的文件");
  assert.equal(existsSync(join(root, "plugin.txt")), false);
});

test("status --json：空列表是 [] 而不是 null", async (t) => {
  const root = tempDir(t);
  const h = harness();

  const code = await h.installer.main(["status", "--dir", root, "--json"]);
  assert.equal(code, 0);
  const payload = JSON.parse(h.stdout());
  assert.deepEqual(payload.files, []);
  assert.equal(payload.installed, false);
  assert.deepEqual(payload.skills.extraRoots, []);
  assert.deepEqual(payload.otherScope.found, []);
});

test("status --json：安装后报告文件状态与 skills 记录", async (t) => {
  const root = tempDir(t);
  const h = harness();

  assert.equal(await h.installer.main(["install", "--dir", root]), 0);
  writeFileSync(join(root, "plugin.txt"), "user edit\n");
  h.clear();

  const code = await h.installer.main(["status", "--dir", root, "--json"]);
  assert.equal(code, 0);
  const payload = JSON.parse(h.stdout());
  assert.equal(payload.scope, "global");
  assert.equal(payload.installed, true);
  assert.deepEqual(
    payload.files.map((file) => [file.path, file.state]),
    [
      ["plugin.txt", "modified"],
      ["agents/a.txt", "ok"],
    ],
  );
  assert.equal(payload.skills.sharedRoot, "/skills");
});

test("status --json：statusPayload 返回完整 payload（字段顺序可控）", async (t) => {
  const root = tempDir(t);
  const h = harness({
    statusPayload: (targets, state, ctx, payload) => ({
      scope: payload.scope,
      extra: "ordered",
      ...payload,
    }),
  });

  const code = await h.installer.main(["status", "--dir", root, "--json"]);
  assert.equal(code, 0);
  const raw = JSON.parse(h.stdout());
  assert.equal(raw.extra, "ordered");
  const keys = Object.keys(raw);
  assert.equal(keys[0], "scope");
  assert.equal(keys[1], "extra");
  assert.ok(keys.includes("otherScope"));
});

test("未安装时 status 人读输出仍包含其它 scope", async (t) => {
  const root = tempDir(t);
  const h = harness();

  assert.equal(await h.installer.main(["status", "--dir", root]), 0);
  assert.match(h.stdout(), /scope: global/);
  assert.match(h.stdout(), /状态: 未安装/);
  assert.match(h.stdout(), /其它 scope: project/);
});
