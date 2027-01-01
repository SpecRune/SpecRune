// installer-core 的独立单测：用 fake adapter 锁住通用编排。
// 不触碰真实宿主目录；所有安装落点都在系统临时目录里。
import test from "node:test";
import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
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
  DEFAULT_COMMAND_NOTE,
  INSTALLER_CORE_VERSION,
  contentHash,
  createInstaller,
  detectProjectRoot,
  findProjectRoot,
  rawHash,
} from "../lib/installer-core.mjs";

function tempDir(t) {
  const dir = mkdtempSync(join(tmpdir(), "specrune-installer-core-"));
  t.after(() => rmSync(dir, { recursive: true, force: true }));
  return dir;
}

// initProject 造一个已初始化项目：project scope 自动 init 以 workflow.md 缺失
// 为触发条件，已有 workflow.md 时安装器不会再调外部 CLI。
function initProject(root) {
  mkdirSync(join(root, ".specrune"), { recursive: true });
  writeFileSync(join(root, ".specrune", "workflow.md"), "# workflow\n");
  return root;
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
      const root = resolve(opts.dir || adapterState.globalRoot);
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
  const adapterState = {
    version: 1,
    globalRoot: join(tmpdir(), `specrune-fake-global-${process.pid}-${Math.random().toString(16).slice(2)}`),
  };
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
  const initCalls = [];
  const {
    skills = defaultSkills,
    locateBinary = () => "",
    spawnInit,
    env,
    cwd,
  } = coreOverrides;

  const installer = createInstaller(adapter, {
    locateBinary,
    spawnSkills: (binary, args) => {
      const result = skills(args, binary);
      calls.push({ binary, args, result });
      return result;
    },
    spawnInit:
      spawnInit &&
      ((binary, args) => {
        initCalls.push({ binary, args });
        return spawnInit(binary, args);
      }),
    env,
    cwd,
    stdout: { write: (text) => (stdout.push(text), true) },
    stderr: { write: (text) => (stderr.push(text), true) },
  });

  return {
    adapter,
    adapterState,
    installer,
    calls,
    initCalls,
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

test("parse：upgrade 子命令与其专属旗标 --check / --to 退场，一律用法错退出 2", async () => {
  const h = harness();
  const seen = [];
  for (const argv of [["upgrade"], ["install", "--check"], ["status", "--to", "1.2.3"], ["--to=1.2.3"]]) {
    h.clear();
    assert.equal(await h.installer.main(argv), 2, argv.join(" "));
    seen.push(h.stderr());
  }
  assert.match(seen[0], /未知子命令：upgrade/);
  assert.match(seen[1], /未知参数：--check/);
  assert.match(seen[2], /未知参数：--to/);
  assert.match(seen[3], /未知参数：--to=1\.2\.3/);

  h.clear();
  assert.equal(await h.installer.main(["--help"]), 0);
  assert.doesNotMatch(h.stdout(), /upgrade|--check|--to\b/);
});

test("parse：--help 输出用法并返回 0", async () => {
  const h = harness();
  const code = await h.installer.main(["--help"]);

  assert.equal(code, 0);
  assert.match(h.stdout(), /specrune-fake/);
  assert.match(h.stdout(), /用法:/);
  // 共享说明必须真被插值进来：核心升级与 adapter 副本错配时，USAGE 里会剩一个
  // "undefined"，只断言 /install/ 抓不到。
  assert.equal(typeof DEFAULT_COMMAND_NOTE, "string");
  assert.ok(DEFAULT_COMMAND_NOTE.includes("install"), "帮助文案里必须提到 install");
  assert.ok(
    h.stdout().includes(DEFAULT_COMMAND_NOTE),
    "帮助里必须亲自说明无子命令等价 install",
  );
  assert.equal(h.stderr(), "");
});

test("parse：不带子命令等价 install，help 仍是显式入口", () => {
  const h = harness();

  const bare = h.installer.parse([]);
  assert.equal(bare.command, "install");
  assert.equal(bare.defaultCommand, true);
  assert.equal(bare.help, false);

  const optsOnly = h.installer.parse(["--dry-run"]);
  assert.equal(optsOnly.command, "install");
  assert.equal(optsOnly.defaultCommand, true);
  assert.equal(optsOnly.dryRun, true);

  for (const argv of [["help"], ["-h"], ["--help"]]) {
    const parsed = h.installer.parse(argv);
    assert.equal(parsed.help, true, `${argv.join(" ")} 仍然只打印帮助`);
    assert.equal(parsed.command, "");
    assert.equal(parsed.defaultCommand, false);
  }
});

test("main：无参数完成安装，效果与显式 install 一致", async (t) => {
  const bare = tempDir(t);
  initProject(bare);
  const h = harness({ defaultScope: "project" }, { cwd: bare });

  const code = await h.installer.main([]);
  assert.equal(code, 0);
  assert.equal(readFileSync(join(bare, ".fake", "plugin.txt"), "utf8"), "plugin-v1\n");
  assert.ok(existsSync(join(bare, ".specrune", ".state", "plugins", "fake.json")));
  assert.match(h.stdout(), /未指定子命令，按 install 执行/);
  assert.match(h.stdout(), /scope=project/);
  assert.match(h.stdout(), /--dry-run/);

  const explicit = tempDir(t);
  initProject(explicit);
  const h2 = harness({ defaultScope: "project" }, { cwd: explicit });
  assert.equal(await h2.installer.main(["install"]), 0);
  assert.equal(
    readFileSync(join(explicit, ".fake", "plugin.txt"), "utf8"),
    readFileSync(join(bare, ".fake", "plugin.txt"), "utf8"),
  );
  assert.doesNotMatch(h2.stdout(), /未指定子命令/);
});

test("main：无参数遇到另一 scope 已装时仍然拒绝", async (t) => {
  const root = tempDir(t);
  initProject(root);
  const h = harness(
    {
      defaultScope: "project",
      detectOtherScope: () => ({
        scope: "global",
        root: join(root, "global-fake"),
        found: ["plugin.txt"],
        installed: true,
      }),
    },
    { cwd: root },
  );

  const code = await h.installer.main([]);
  assert.equal(code, 1);
  assert.match(h.stderr(), /已有 fake 安装/);
  assert.equal(existsSync(join(root, ".fake", "plugin.txt")), false);
  assert.equal(skillInstallCalls(h.calls).length, 0);
});

test("main：无参数的冲突文案与显式 install 逐字相同", async (t) => {
  // 提示行只说明「本次按 install 执行」，不得改写后续错误文案：用户拿输出去搜
  // 「已有 … 安装」时，两条入口必须给出同一句话。
  const root = initProject(tempDir(t));
  const h = harness(
    {
      defaultScope: "project",
      detectOtherScope: () => ({
        scope: "global",
        root: join(tmpdir(), "specrune-fake-global-other"),
        found: ["plugin.txt"],
        installed: true,
      }),
    },
    { cwd: root },
  );

  assert.equal(await h.installer.main([]), 1);
  const bareStderr = h.stderr();
  h.clear();
  assert.equal(await h.installer.main(["install", "--scope", "project", "--dir", root]), 1);
  assert.equal(bareStderr, h.stderr());
});

test("main：help 两个短入口都不写盘", async (t) => {
  for (const flag of ["--help", "-h"]) {
    const root = tempDir(t);
    initProject(root);
    const h = harness({ defaultScope: "project" }, { cwd: root });

    const code = await h.installer.main([flag]);
    assert.equal(code, 0, flag);
    assert.match(h.stdout(), /用法:/);
    assert.equal(h.stderr(), "");
    assert.equal(existsSync(join(root, ".fake")), false, `${flag} 不能写宿主文件`);
  }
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
  initProject(root);
  const h = harness({
    actualScope: (requested) => ({
      scope: "project",
      correctedFrom: requested === "global" ? "global" : "",
    }),
  });

  const code = await h.installer.main(["install", "--scope", "global", "--dir", root]);
  assert.equal(code, 0);
  assert.ok(existsSync(join(root, ".fake", "plugin.txt")));
  assert.match(h.stdout(), /项目级安装/);
  assert.match(h.stderr(), /已按 project 安装/);
  assert.ok(
    existsSync(join(root, ".specrune", ".state", "plugins", "fake.json")),
  );
});

test("project 前置：自动 init 失败时拒绝安装", async (t) => {
  const root = tempDir(t);
  const h = harness(
    {},
    {
      locateBinary: () => "/fake/specrune",
      spawnInit: () => ({ status: 1 }),
    },
  );

  const code = await h.installer.main(["install", "--scope", "project", "--dir", root]);
  assert.equal(code, 1);
  assert.match(h.stderr(), /自动初始化项目失败/);
  assert.match(h.stderr(), /--developer/);
  assert.equal(existsSync(join(root, ".fake")), false);
  assert.equal(skillInstallCalls(h.calls).length, 0);
});

test("互斥：另一 scope 存在时默认拒绝", async (t) => {
  const root = tempDir(t);
  initProject(root);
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

test("经 npx 运行：互斥提示里的卸载命令用 npx <包名>，不钉版本", async (t) => {
  const root = tempDir(t);
  initProject(root);
  const h = harness(
    {
      packageName: "specrune-fake",
      detectOtherScope: () => ({
        scope: "global",
        root: join(root, "global-fake"),
        found: ["plugin.txt"],
        installed: true,
      }),
    },
    { env: { npm_lifecycle_event: "npx" } },
  );

  const code = await h.installer.main(["install", "--scope", "project", "--dir", root]);
  assert.equal(code, 1);
  assert.match(h.stderr(), /请先卸载: npx specrune-fake uninstall --scope global；/);
  assert.doesNotMatch(h.stderr(), /请先卸载: specrune-fake /, "经 npx 运行时用户没有 specrune-fake 这个命令");
});

test("互斥先于自动 init：显式 project + global 已装时不初始化项目", async (t) => {
  const root = tempDir(t);
  let initCalled = 0;
  const h = harness(
    {
      defaultScope: "project",
      detectOtherScope: () => ({
        scope: "global",
        root: join(root, "global-fake"),
        found: ["plugin.txt"],
        installed: true,
      }),
    },
    {
      locateBinary: () => "/fake/specrune",
      spawnInit: () => {
        initCalled += 1;
        mkdirSync(join(root, ".specrune"), { recursive: true });
        writeFileSync(join(root, ".specrune", "workflow.md"), "# workflow\n");
        return { status: 0 };
      },
    },
  );

  const code = await h.installer.main(["install", "--scope", "project", "--dir", root]);
  assert.equal(code, 1);
  assert.match(h.stderr(), /已有 fake 安装/);
  assert.equal(initCalled, 0, "互斥失败必须发生在自动 init 之前");
  assert.equal(existsSync(join(root, ".specrune")), false, "不得留下项目核心副作用");
  assert.equal(existsSync(join(root, ".fake")), false);
});

test("互斥：--force 继续并警告", async (t) => {
  const root = tempDir(t);
  initProject(root);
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

  // 用户改过：默认保留，结果里列出文件与覆盖方式。
  writeFileSync(join(root, "plugin.txt"), "user edit\n");
  h.adapterState.version = 3;
  assert.equal(await h.installer.main(["install", "--dir", root]), 0);
  assert.equal(readFileSync(join(root, "plugin.txt"), "utf8"), "user edit\n");
  assert.match(h.stdout(), /个文件未更新/);
  assert.match(h.stdout(), /plugin\.txt/);
  assert.match(h.stdout(), /与新版模板不同/);
  assert.match(h.stdout(), /加 --force 更新/);

  // --force 覆盖用户改动，先备份再报告覆盖了哪个文件。
  h.clear();
  assert.equal(await h.installer.main(["install", "--dir", root, "--force"]), 0);
  assert.equal(readFileSync(join(root, "plugin.txt"), "utf8"), "plugin-v3\n");
  assert.equal(readFileSync(join(root, "plugin.txt.bak"), "utf8"), "user edit\n");
  assert.match(h.stdout(), /按 --force 覆盖了 1 个原有文件/);
  assert.match(h.stdout(), /plugin\.txt（备份 plugin\.txt\.bak）/);
});

test("退休文件：未改动的旧模板随升级删除并清空空目录，dry-run 与二次安装无副作用", async (t) => {
  const root = tempDir(t);
  let legacy = true;
  const h = harness({
    templateFiles() {
      const files = [
        { rel: "plugin.txt", content: "plugin-v1\n" },
        { rel: "agents/a.txt", content: "agent-v1\n" },
      ];
      if (legacy) files.push({ rel: "commands/specrune/next.md", content: "old next\n" });
      return files;
    },
  });
  const statePath = join(root, "specrune-install.json");
  assert.equal(await h.installer.main(["install", "--dir", root]), 0);
  assert.ok(existsSync(join(root, "commands", "specrune", "next.md")));
  legacy = false;
  const before = readFileSync(statePath, "utf8");

  h.clear();
  assert.equal(await h.installer.main(["install", "--dir", root, "--dry-run"]), 0);
  assert.match(h.stdout(), /\[dry-run\] 删除/);
  assert.ok(existsSync(join(root, "commands", "specrune", "next.md")), "dry-run 不应删文件");
  assert.equal(readFileSync(statePath, "utf8"), before, "dry-run 不应改状态");

  h.clear();
  assert.equal(await h.installer.main(["install", "--dir", root]), 0);
  assert.match(h.stdout(), /清理 1/);
  assert.equal(existsSync(join(root, "commands")), false, "旧文件与独占空目录应删除");
  assert.deepEqual(
    JSON.parse(readFileSync(statePath, "utf8")).files.map((file) => file.path),
    ["plugin.txt", "agents/a.txt"],
  );

  const after = readFileSync(statePath, "utf8");
  h.clear();
  assert.equal(await h.installer.main(["install", "--dir", root]), 0);
  assert.doesNotMatch(h.stdout(), /清理/);
  assert.equal(readFileSync(statePath, "utf8"), after);
});

test("退休文件：改过的默认保留并告警一次，--force 才删除", async (t) => {
  const makeLegacyHarness = () => {
    let legacy = true;
    return {
      disable: () => {
        legacy = false;
      },
      harness: harness({
        templateFiles() {
          const files = [
            { rel: "plugin.txt", content: "plugin-v1\n" },
            { rel: "agents/a.txt", content: "agent-v1\n" },
          ];
          if (legacy) files.push({ rel: "commands/specrune/next.md", content: "old next\n" });
          return files;
        },
      }),
    };
  };

  const keptRoot = tempDir(t);
  const kept = makeLegacyHarness();
  assert.equal(await kept.harness.installer.main(["install", "--dir", keptRoot]), 0);
  kept.disable();
  const modified = join(keptRoot, "commands", "specrune", "next.md");
  writeFileSync(modified, "user edit\n");

  kept.harness.clear();
  assert.equal(await kept.harness.installer.main(["install", "--dir", keptRoot]), 0);
  assert.equal(readFileSync(modified, "utf8"), "user edit\n");
  assert.match(kept.harness.stderr(), /旧版本文件已被修改，保留原文件（--force 才删除）/);
  assert.equal(
    JSON.parse(readFileSync(join(keptRoot, "specrune-install.json"), "utf8")).files.some(
      (file) => file.path === "commands/specrune/next.md",
    ),
    false,
  );
  kept.harness.clear();
  assert.equal(await kept.harness.installer.main(["install", "--dir", keptRoot]), 0);
  assert.doesNotMatch(kept.harness.stderr(), /旧版本文件已被修改/);
  assert.ok(existsSync(modified));

  const forcedRoot = tempDir(t);
  const forced = makeLegacyHarness();
  assert.equal(await forced.harness.installer.main(["install", "--dir", forcedRoot]), 0);
  forced.disable();
  const forcedFile = join(forcedRoot, "commands", "specrune", "next.md");
  writeFileSync(forcedFile, "user edit\n");
  assert.equal(await forced.harness.installer.main(["install", "--dir", forcedRoot, "--force"]), 0);
  assert.equal(existsSync(join(forcedRoot, "commands")), false);
});

test("退休文件：无状态与用户同目录文件不被自动删除", async (t) => {
  const makeLegacyHarness = () => {
    let legacy = true;
    return {
      disable: () => {
        legacy = false;
      },
      harness: harness({
        templateFiles() {
          const files = [
            { rel: "plugin.txt", content: "plugin-v1\n" },
            { rel: "agents/a.txt", content: "agent-v1\n" },
          ];
          if (legacy) files.push({ rel: "commands/specrune/next.md", content: "old next\n" });
          return files;
        },
      }),
    };
  };

  const noStateRoot = tempDir(t);
  const noState = makeLegacyHarness();
  assert.equal(await noState.harness.installer.main(["install", "--dir", noStateRoot]), 0);
  noState.disable();
  const oldFile = join(noStateRoot, "commands", "specrune", "next.md");
  rmSync(join(noStateRoot, "specrune-install.json"));
  assert.equal(await noState.harness.installer.main(["install", "--dir", noStateRoot]), 0);
  assert.equal(readFileSync(oldFile, "utf8"), "old next\n", "无状态时不得猜测所有权");

  const ownedRoot = tempDir(t);
  const owned = makeLegacyHarness();
  assert.equal(await owned.harness.installer.main(["install", "--dir", ownedRoot]), 0);
  owned.disable();
  const userFile = join(ownedRoot, "commands", "specrune", "mine.md");
  writeFileSync(userFile, "mine\n");
  assert.equal(await owned.harness.installer.main(["install", "--dir", ownedRoot]), 0);
  assert.equal(existsSync(join(ownedRoot, "commands", "specrune", "next.md")), false);
  assert.equal(readFileSync(userFile, "utf8"), "mine\n", "用户同目录文件必须保留");
  assert.ok(existsSync(join(ownedRoot, "commands", "specrune")), "非空目录不得删除");
});

test("legacy：项目清单记录的旧模板未改过时自动更新，不要求 --force", async (t) => {
  const root = tempDir(t);
  initProject(root);
  // 模拟 v0.9 之前的安装：宿主文件由 init/update 管理，没有安装器状态文件，
  // 所有权只记在 .specrune/.template-hashes.json 里。
  mkdirSync(join(root, ".fake", "agents"), { recursive: true });
  writeFileSync(join(root, ".fake", "plugin.txt"), "plugin-v0\n");
  writeFileSync(join(root, ".fake", "agents", "a.txt"), "agent-v0\n");
  writeFileSync(
    join(root, ".specrune", ".template-hashes.json"),
    JSON.stringify({
      __version: 2,
      hashes: {
        ".fake/plugin.txt": contentHash("plugin-v0\n"),
        ".fake/agents/a.txt": contentHash("agent-v0\n"),
      },
    }),
  );
  const h = harness();

  const code = await h.installer.main(["install", "--scope", "project", "--dir", root]);
  assert.equal(code, 0, h.stderr());
  assert.equal(readFileSync(join(root, ".fake", "plugin.txt"), "utf8"), "plugin-v1\n");
  assert.equal(readFileSync(join(root, ".fake", "agents", "a.txt"), "utf8"), "agent-v1\n");
  assert.doesNotMatch(h.stderr(), /--force/);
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

test("skills 失败：状态仍写入，但 install 退出非 0 并给出重跑命令", async (t) => {
  const root = tempDir(t);
  let fail = true;
  const h = harness(
    {},
    {
      skills: (args) =>
        fail ? { status: 1, stdout: "", stderr: "boom" } : defaultSkills(args),
    },
  );

  const code = await h.installer.main(["install", "--dir", root]);
  assert.equal(code, 1);
  assert.ok(existsSync(join(root, "plugin.txt")));
  assert.ok(existsSync(join(root, "specrune-install.json")));
  const state = JSON.parse(readFileSync(join(root, "specrune-install.json"), "utf8"));
  assert.equal(state.skills, undefined);
  assert.match(h.stderr(), /技能安装失败/);
  assert.match(h.stderr(), /重跑: specrune skills install --adapter fake/);
  assert.match(h.stderr(), /安装未完成/);
  assert.match(h.stderr(), /重跑：specrune-fake install/);
  assert.match(h.stderr(), /boom/);

  // 状态已写入：技能恢复后重跑必须成功，且不能把我们写过的宿主文件当成用户改动。
  fail = false;
  h.clear();
  const retry = await h.installer.main(["install", "--dir", root]);
  assert.equal(retry, 0, h.stderr());
  assert.doesNotMatch(h.stdout(), /个文件未更新/);
  const retried = JSON.parse(readFileSync(join(root, "specrune-install.json"), "utf8"));
  assert.equal(retried.skills.sharedRoot, "/skills");
});

test("skills 失败：spawn 抛错也退出非 0，插件与状态仍写入", async (t) => {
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
  assert.equal(code, 1);
  assert.ok(existsSync(join(root, "plugin.txt")));
  assert.ok(existsSync(join(root, "specrune-install.json")));
  assert.match(h.stderr(), /spawn failed/);
  assert.match(h.stderr(), /安装未完成/);
});

test("经 npx 运行：技能失败的重跑提示用 npx <包名>@<版本>，钉本次版本", async (t) => {
  const root = tempDir(t);
  const h = harness(
    { packageName: "specrune-fake" },
    {
      env: { npm_lifecycle_event: "npx" },
      skills: () => ({ status: 1, stdout: "", stderr: "boom" }),
    },
  );

  const code = await h.installer.main(["install", "--dir", root]);
  assert.equal(code, 1);
  assert.match(h.stderr(), /重跑：npx specrune-fake@9\.9\.9 install --scope global/);
  assert.doesNotMatch(h.stderr(), /重跑：specrune-fake /, "经 npx 运行时用户没有 specrune-fake 这个命令");
  assert.doesNotMatch(h.stderr(), /未装进 npm 全局/, "安装没成功，不给事后提示");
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

test("parse：-g 等价 --scope global，且与 --scope 互斥", () => {
  const h = harness();

  const short = h.installer.parse(["install", "-g"]);
  assert.equal(short.scope, "global");
  assert.equal(short.scopeExplicit, true);

  assert.equal(h.installer.parse(["uninstall", "-g"]).scope, "global");
  assert.equal(h.installer.parse(["status", "-g"]).scope, "global");
  assert.equal(h.installer.parse(["uninstall", "-g"]).scopeExplicit, true);

  assert.throws(
    () => h.installer.parse(["install", "-g", "--scope", "project"]),
    /-g 与 --scope 不能同时使用/,
  );
  assert.throws(
    () => h.installer.parse(["install", "--scope", "project", "-g"]),
    /-g 与 --scope 不能同时使用/,
  );
  assert.throws(
    () => h.installer.parse(["install", "--scope=project", "-g"]),
    /-g 与 --scope 不能同时使用/,
  );

  const explicit = h.installer.parse(["install", "--scope", "project"]);
  assert.equal(explicit.scopeExplicit, true);
  assert.equal(h.installer.parse(["install"]).scopeExplicit, false);
});

test("parse：未配置 defaultScope 时默认 project；--developer 透传", () => {
  const h = harness({ defaultScope: undefined });
  assert.equal(h.installer.parse(["install"]).scope, "project");

  assert.equal(h.installer.parse(["install", "--developer", "Ada"]).developer, "Ada");
  assert.equal(h.installer.parse(["install", "--developer=Ada"]).developer, "Ada");
  assert.throws(
    () => h.installer.parse(["install", "--developer"]),
    /--developer 需要一个值/,
  );
});

test("-g 与 --scope 冲突退出 2，且不写任何文件", async (t) => {
  const root = tempDir(t);
  const h = harness();

  const code = await h.installer.main(["install", "-g", "--scope", "project", "--dir", root]);
  assert.equal(code, 2);
  assert.match(h.stderr(), /-g 与 --scope 不能同时使用/);
  assert.equal(existsSync(join(root, ".fake")), false);
});

test("-g 只装 global，不创建项目核心", async (t) => {
  const cfg = tempDir(t);
  const project = tempDir(t);
  const h = harness({ defaultScope: "project" }, { cwd: project });

  const code = await h.installer.main(["install", "-g", "--dir", cfg]);
  assert.equal(code, 0, h.stderr());
  assert.ok(existsSync(join(cfg, "plugin.txt")));
  assert.equal(existsSync(join(project, ".specrune")), false);
});

test("默认 project：新项目自动 init 并写宿主文件", async (t) => {
  const root = tempDir(t);
  const initCalls = [];
  const h = harness(
    { defaultScope: "project" },
    {
      locateBinary: () => "/fake/specrune",
      spawnInit: (binary, args) => {
        initCalls.push({ binary, args });
        mkdirSync(join(root, ".specrune"), { recursive: true });
        writeFileSync(join(root, ".specrune", "workflow.md"), "# workflow\n");
        return { status: 0 };
      },
    },
  );

  const code = await h.installer.main(["install", "--dir", root, "--developer", "Ada"]);
  assert.equal(code, 0, h.stderr());
  assert.deepEqual(initCalls, [
    { binary: "/fake/specrune", args: ["init", "--dir", root, "--developer", "Ada"] },
  ]);
  assert.ok(existsSync(join(root, ".specrune", "workflow.md")));
  assert.ok(existsSync(join(root, ".fake", "plugin.txt")));
  assert.match(h.stdout(), /已初始化项目核心/);
});

test("自动 init 失败：退出 1，不写宿主文件，提示 --developer", async (t) => {
  const root = tempDir(t);
  const h = harness(
    { defaultScope: "project" },
    {
      locateBinary: () => "/fake/specrune",
      spawnInit: () => ({ status: 1, stderr: "no developer" }),
    },
  );

  const code = await h.installer.main(["install", "--dir", root]);
  assert.equal(code, 1);
  assert.equal(existsSync(join(root, ".fake")), false);
  assert.equal(existsSync(join(root, ".specrune")), false);
  assert.match(h.stderr(), /自动初始化项目失败/);
  assert.match(h.stderr(), /--developer/);
  assert.equal(skillInstallCalls(h.calls).length, 0);
});

test("tracker：追踪旗标原样透传给自动 init", async (t) => {
  const root = tempDir(t);
  const h = harness(
    { defaultScope: "project" },
    {
      locateBinary: () => "/fake/specrune",
      spawnInit: () => {
        mkdirSync(join(root, ".specrune"), { recursive: true });
        writeFileSync(join(root, ".specrune", "workflow.md"), "# workflow\n");
        return { status: 0 };
      },
    },
  );

  const code = await h.installer.main([
    "install",
    "--dir",
    root,
    "--developer",
    "Ada",
    "--tracker",
    "online",
    "--tracker-type",
    "github",
    "--tracker-owner",
    "o",
    "--tracker-project",
    "r",
    "--tracker-token-env",
    "MY_TOKEN",
    "--tracker-base-url",
    "https://ghe.example.com/api/v3",
  ]);
  assert.equal(code, 0, h.stderr());
  assert.deepEqual(h.initCalls, [
    {
      binary: "/fake/specrune",
      args: [
        "init",
        "--dir",
        root,
        "--developer",
        "Ada",
        "--tracker",
        "online",
        "--tracker-type",
        "github",
        "--tracker-owner",
        "o",
        "--tracker-project",
        "r",
        "--tracker-token-env",
        "MY_TOKEN",
        "--tracker-base-url",
        "https://ghe.example.com/api/v3",
      ],
    },
  ]);
});

test("tracker：不传追踪旗标时 init 参数逐字不变", async (t) => {
  const root = tempDir(t);
  const h = harness(
    { defaultScope: "project" },
    {
      locateBinary: () => "/fake/specrune",
      spawnInit: () => {
        mkdirSync(join(root, ".specrune"), { recursive: true });
        writeFileSync(join(root, ".specrune", "workflow.md"), "# workflow\n");
        return { status: 0 };
      },
    },
  );
  assert.equal(await h.installer.main(["install", "--dir", root]), 0, h.stderr());
  assert.deepEqual(h.initCalls, [{ binary: "/fake/specrune", args: ["init", "--dir", root] }]);
});

test("tracker：--dry-run 的计划行也含追踪旗标", async (t) => {
  const root = tempDir(t);
  const h = harness({ defaultScope: "project" }, { locateBinary: () => "/fake/specrune" });
  const code = await h.installer.main([
    "install",
    "--dir",
    root,
    "--tracker",
    "online",
    "--tracker-type",
    "github",
    "--tracker-owner",
    "o",
    "--tracker-project",
    "r",
    "--dry-run",
  ]);
  assert.equal(code, 0, h.stderr());
  assert.match(h.stdout(), /--tracker online/);
  assert.match(h.stdout(), /--tracker-type github/);
  assert.match(h.stdout(), /--tracker-project r/);
  assert.equal(existsSync(join(root, ".specrune")), false);
});

// 逐成员枚举：值域错、三件套各缺一、只给平台字段不带 --tracker，
// 都由安装器自己拦下（退出码 2，不调 init、不写盘）。
test("tracker：取值非法或缺字段时退出 2，不调 init、不写盘", async (t) => {
  const cases = [
    ["--tracker", "mixed"],
    ["--tracker", "online", "--tracker-type", "github"],
    ["--tracker", "online", "--tracker-type", "github", "--tracker-owner", "o"],
    ["--tracker-type", "github"],
    ["--tracker-owner", "o"],
    ["--tracker-project", "r"],
  ];
  for (const extra of cases) {
    const root = tempDir(t);
    const h = harness(
      { defaultScope: "project" },
      { locateBinary: () => "/fake/specrune", spawnInit: () => ({ status: 0 }) },
    );
    const code = await h.installer.main(["install", "--dir", root, ...extra]);
    assert.equal(code, 2, `args=${extra.join(" ")} 应退出 2\n${h.stdout()}\n${h.stderr()}`);
    assert.equal(h.initCalls.length, 0, `args=${extra.join(" ")} 不该调用 init`);
    assert.equal(existsSync(join(root, ".specrune")), false);
    assert.match(h.stderr(), /tracker/);
  }
});

test("tracker：大小写与 init 一致，不因安装器多一条拒绝面", async (t) => {
  const root = tempDir(t);
  const h = harness(
    { defaultScope: "project" },
    {
      locateBinary: () => "/fake/specrune",
      spawnInit: () => {
        mkdirSync(join(root, ".specrune"), { recursive: true });
        writeFileSync(join(root, ".specrune", "workflow.md"), "# workflow\n");
        return { status: 0 };
      },
    },
  );
  const code = await h.installer.main([
    "install",
    "--dir",
    root,
    "--tracker",
    "Online",
    "--tracker-type",
    "github",
    "--tracker-owner",
    "o",
    "--tracker-project",
    "r",
  ]);
  assert.equal(code, 0, h.stderr());
  // 只透传：取值原样交给 init，由 Go 侧 ToLower 归一（同一个旗标在两条入口上
  // 一次成功一次退出 2 才是 bug）。
  assert.deepEqual(h.initCalls, [
    {
      binary: "/fake/specrune",
      args: [
        "init",
        "--dir",
        root,
        "--tracker",
        "Online",
        "--tracker-type",
        "github",
        "--tracker-owner",
        "o",
        "--tracker-project",
        "r",
      ],
    },
  ]);
});

// 已初始化的仓库不再跑 init，追踪旗标就没落点。静默丢弃会让「带了 --tracker
// 却什么都没配」看起来像成功；但也不能报错——install 必须可重复执行。
test("tracker：已初始化仓库上追踪旗标落空但有告警", async (t) => {
  const root = tempDir(t);
  mkdirSync(join(root, ".specrune"), { recursive: true });
  writeFileSync(join(root, ".specrune", "workflow.md"), "# workflow\n");
  const h = harness({ defaultScope: "project" }, { locateBinary: () => "/fake/specrune" });
  const code = await h.installer.main(["install", "--dir", root, "--tracker", "local"]);
  assert.equal(code, 0, h.stderr());
  assert.equal(h.initCalls.length, 0);
  assert.match(h.stderr(), /追踪旗标本次未生效/);
  assert.match(h.stderr(), /task tracker init/);
});

test("tracker：自动 init 失败的提示带上追踪旗标", async (t) => {
  const root = tempDir(t);
  const h = harness(
    { defaultScope: "project" },
    {
      locateBinary: () => "/fake/specrune",
      spawnInit: () => ({ status: 1, stderr: "boom" }),
    },
  );
  const code = await h.installer.main([
    "install",
    "--dir",
    root,
    "--tracker",
    "online",
    "--tracker-type",
    "github",
    "--tracker-owner",
    "o",
    "--tracker-project",
    "r",
  ]);
  assert.equal(code, 1);
  // 照提示手跑要能复现同一个意图，否则用户重试后项目静默变回 local。
  assert.match(h.stderr(), /--tracker online/);
  assert.match(h.stderr(), /--tracker-owner o/);
});

// 只给 token-env / base-url 也隐含 online（与 init 的推断一致）。不在安装器拦，
// init 会因缺三件套报错、安装器只剩退出码 1，与「形态错就是 2」的分工矛盾。
test("tracker：只给 token-env 也在安装器挡下，退出 2", async (t) => {
  const root = tempDir(t);
  const h = harness(
    { defaultScope: "project" },
    { locateBinary: () => "/fake/specrune", spawnInit: () => ({ status: 0 }) },
  );
  const code = await h.installer.main(["install", "--dir", root, "--tracker-token-env", "MY_TOKEN"]);
  assert.equal(code, 2, h.stderr());
  assert.equal(h.initCalls.length, 0);
  assert.equal(existsSync(join(root, ".specrune")), false);
});

// status / uninstall 不初始化项目核心，追踪旗标在那里只能是误用。
test("tracker：status / uninstall 带追踪旗标是用法错", async (t) => {
  for (const command of ["status", "uninstall"]) {
    const h = harness({ defaultScope: "project" }, { locateBinary: () => "/fake/specrune" });
    const code = await h.installer.main([command, "--tracker", "local"]);
    assert.equal(code, 2, `${command}\n${h.stderr()}`);
    assert.match(h.stderr(), /只对 install 生效/);
  }
});

test("tracker：local 模式不要求平台字段", async (t) => {
  const root = tempDir(t);
  const h = harness(
    { defaultScope: "project" },
    {
      locateBinary: () => "/fake/specrune",
      spawnInit: () => {
        mkdirSync(join(root, ".specrune"), { recursive: true });
        writeFileSync(join(root, ".specrune", "workflow.md"), "# workflow\n");
        return { status: 0 };
      },
    },
  );
  assert.equal(
    await h.installer.main(["install", "--dir", root, "--tracker", "local"]),
    0,
    h.stderr(),
  );
  assert.deepEqual(h.initCalls, [
    { binary: "/fake/specrune", args: ["init", "--dir", root, "--tracker", "local"] },
  ]);
});

test("tracker：global 安装不静默接受追踪旗标", async (t) => {
  const h = harness({ defaultScope: "global" }, { locateBinary: () => "/fake/specrune" });
  const code = await h.installer.main(["install", "--scope", "global", "--tracker", "local"]);
  assert.equal(code, 2);
  assert.match(h.stderr(), /project/);
  assert.equal(h.initCalls.length, 0);
});

// 只支持 global 的适配器（dsh）裸跑 install 也不该静默吞掉追踪旗标。
test("tracker：不支持 project 的适配器裸跑 install 也拒绝追踪旗标", async (t) => {
  const h = harness(
    { defaultScope: "global", actualScope: () => "global" },
    { locateBinary: () => "/fake/specrune" },
  );
  const code = await h.installer.main(["install", "--tracker", "local"]);
  assert.equal(code, 2);
  assert.match(h.stderr(), /project/);
  assert.equal(h.initCalls.length, 0);
});

test("tracker：adapter.options 不能重定义共享追踪旗标", () => {
  const { adapter } = makeAdapter({
    options: [{ name: "--tracker", key: "customTracker" }],
  });
  const installer = createInstaller(adapter, {});
  assert.throws(() => installer.parse(["install", "--tracker", "local"]), /共享旗标/);
});

test("--dry-run：新项目只打印 init 计划，不 init、不写盘", async (t) => {
  const root = tempDir(t);
  let initCalled = 0;
  const h = harness(
    { defaultScope: "project" },
    {
      locateBinary: () => "/fake/specrune",
      spawnInit: () => {
        initCalled += 1;
        return { status: 0 };
      },
    },
  );

  const code = await h.installer.main(["install", "--dir", root, "--dry-run"]);
  assert.equal(code, 0, h.stderr());
  assert.equal(initCalled, 0);
  assert.match(h.stdout(), /\[dry-run\] 初始化项目核心/);
  assert.equal(existsSync(join(root, ".specrune")), false);
  assert.equal(existsSync(join(root, ".fake")), false);
});

test("项目根识别：只有 .specrune/config.yaml 的祖先不算项目", (t) => {
  const home = tempDir(t);
  mkdirSync(join(home, ".specrune"), { recursive: true });
  writeFileSync(join(home, ".specrune", "config.yaml"), "decisions: {}\n");
  const nested = join(home, "work");
  mkdirSync(nested, { recursive: true });
  assert.equal(findProjectRoot(nested, home), nested);
  assert.equal(detectProjectRoot(nested, {}, { home }), nested);
});

test("项目根识别：家目录不作为隐式项目祖先", (t) => {
  const home = tempDir(t);
  initProject(home);
  const nested = join(home, "work");
  mkdirSync(nested, { recursive: true });
  assert.equal(findProjectRoot(nested, home), nested);
  assert.equal(detectProjectRoot(nested, {}, { home }), nested);
  assert.equal(detectProjectRoot(home, {}, { home }), home);
});

test("项目根识别：最近的已初始化项目祖先优先于子目录 cwd", async (t) => {
  const root = tempDir(t);
  initProject(root);
  const nested = join(root, "a", "b");
  mkdirSync(nested, { recursive: true });
  const h = harness({ defaultScope: "project" }, { cwd: nested });

  const code = await h.installer.main(["install", "--scope", "project"]);
  assert.equal(code, 0, h.stderr());
  assert.ok(existsSync(join(root, ".fake", "plugin.txt")));
  assert.equal(existsSync(join(nested, ".fake")), false);
});

test("项目根识别：显式 --dir 优先于祖先", async (t) => {
  const root = tempDir(t);
  initProject(root);
  const explicit = tempDir(t);
  initProject(explicit);
  const nested = join(root, "sub");
  mkdirSync(nested, { recursive: true });
  const h = harness({ defaultScope: "project" }, { cwd: nested });

  const code = await h.installer.main(["install", "--scope", "project", "--dir", explicit]);
  assert.equal(code, 0, h.stderr());
  assert.ok(existsSync(join(explicit, ".fake", "plugin.txt")));
  assert.equal(existsSync(join(root, ".fake")), false);
});

test("项目根识别：无 .specrune 时用 git worktree 根", async (t) => {
  const root = tempDir(t);
  const git = spawnSync("git", ["init", root], { encoding: "utf8", windowsHide: true });
  if (git.error || git.status !== 0) {
    t.skip("git 不可用");
    return;
  }
  const nested = join(root, "sub");
  mkdirSync(nested, { recursive: true });
  const h = harness(
    { defaultScope: "project" },
    {
      cwd: nested,
      locateBinary: () => "/fake/specrune",
      spawnInit: () => {
        mkdirSync(join(root, ".specrune"), { recursive: true });
        writeFileSync(join(root, ".specrune", "workflow.md"), "# workflow\n");
        return { status: 0 };
      },
    },
  );

  const code = await h.installer.main(["install", "--scope", "project"]);
  assert.equal(code, 0, h.stderr());
  assert.ok(existsSync(join(root, ".fake", "plugin.txt")));
  assert.equal(existsSync(join(nested, ".fake")), false);
});

test("模式识别：已有 project 安装时裸跑 install 沿用 project", async (t) => {
  const root = tempDir(t);
  initProject(root);
  const h = harness({ defaultScope: "project" });

  assert.equal(await h.installer.main(["install", "--dir", root]), 0);
  h.clear();
  const code = await h.installer.main(["install", "--dir", root]);
  assert.equal(code, 0, h.stderr());
  assert.match(h.stdout(), /项目级安装/);
  assert.ok(existsSync(join(root, ".fake", "plugin.txt")));
});

test("模式识别：已有 global 安装时裸跑 install 沿用 global 并只补项目 core", async (t) => {
  const globalRoot = mkdtempSync(join(tmpdir(), "specrune-fake-global-"));
  t.after(() => rmSync(globalRoot, { recursive: true, force: true }));
  const project = tempDir(t);
  const h = harness(
    { defaultScope: "project" },
    {
      cwd: project,
      locateBinary: () => "/fake/specrune",
      spawnInit: () => {
        mkdirSync(join(project, ".specrune"), { recursive: true });
        writeFileSync(join(project, ".specrune", "workflow.md"), "# workflow\n");
        return { status: 0 };
      },
    },
  );
  h.adapterState.globalRoot = globalRoot;

  assert.equal(
    await h.installer.main(["install", "--scope", "global", "--dir", globalRoot]),
    0,
  );
  h.clear();
  h.calls.length = 0;
  const code = await h.installer.main(["install"]);
  assert.equal(code, 0, h.stderr());
  assert.match(h.stdout(), /沿用 global/);
  assert.ok(existsSync(join(project, ".specrune", "workflow.md")));
  assert.equal(existsSync(join(project, ".fake")), false, "不得写项目宿主文件");
  assert.ok(existsSync(join(globalRoot, "plugin.txt")));
  assert.equal(skillInstallCalls(h.calls).length, 1);
  assert.ok(skillInstallCalls(h.calls)[0].args.includes("global"));
});

test("经 npx 运行：沿用 global 的提示里，改装项目级的两条命令用 npx <包名>", async (t) => {
  const globalRoot = mkdtempSync(join(tmpdir(), "specrune-fake-global-"));
  t.after(() => rmSync(globalRoot, { recursive: true, force: true }));
  const project = tempDir(t);
  const h = harness(
    { defaultScope: "project", packageName: "specrune-fake" },
    {
      cwd: project,
      env: { npm_lifecycle_event: "npx" },
      locateBinary: () => "/fake/specrune",
      spawnInit: () => {
        mkdirSync(join(project, ".specrune"), { recursive: true });
        writeFileSync(join(project, ".specrune", "workflow.md"), "# workflow\n");
        return { status: 0 };
      },
    },
  );
  h.adapterState.globalRoot = globalRoot;

  assert.equal(
    await h.installer.main(["install", "--scope", "global", "--dir", globalRoot]),
    0,
  );
  h.clear();
  assert.equal(await h.installer.main(["install"]), 0, h.stderr());
  assert.match(h.stdout(), /先 npx specrune-fake uninstall -g，再 npx specrune-fake install。/);
  assert.doesNotMatch(h.stdout(), /@9\.9\.9/, "事后命令不钉版本");
});

test("模式识别：两处都装时 status/uninstall 报冲突并给两条清理命令", async (t) => {
  const globalRoot = tempDir(t);
  const project = tempDir(t);
  initProject(project);
  const h = harness({ defaultScope: "project" }, { cwd: project });
  h.adapterState.globalRoot = globalRoot;

  assert.equal(await h.installer.main(["install", "--scope", "project", "--dir", project]), 0);
  assert.equal(await h.installer.main(["install", "--scope", "global", "--dir", globalRoot]), 0);

  h.clear();
  let code = await h.installer.main(["status"]);
  assert.equal(code, 1);
  assert.match(h.stderr(), /--scope project/);
  assert.match(h.stderr(), /--scope global/);

  h.clear();
  code = await h.installer.main(["uninstall"]);
  assert.equal(code, 1);
  assert.match(h.stderr(), /--scope project/);
  assert.ok(existsSync(join(project, ".fake", "plugin.txt")), "冲突时不得删除 project 安装");
  assert.ok(existsSync(join(globalRoot, "plugin.txt")), "冲突时不得删除 global 安装");
});

test("经 npx 运行：两处都装的冲突提示给两条 npx <包名> 清理命令，不钉版本", async (t) => {
  const globalRoot = tempDir(t);
  const project = tempDir(t);
  initProject(project);
  const h = harness(
    { defaultScope: "project", packageName: "specrune-fake" },
    { cwd: project, env: { npm_lifecycle_event: "npx" } },
  );
  h.adapterState.globalRoot = globalRoot;

  assert.equal(await h.installer.main(["install", "--scope", "project", "--dir", project]), 0);
  assert.equal(await h.installer.main(["install", "--scope", "global", "--dir", globalRoot]), 0);

  h.clear();
  assert.equal(await h.installer.main(["status"]), 1);
  assert.match(h.stderr(), /npx specrune-fake uninstall --scope project --dir /);
  assert.match(h.stderr(), /npx specrune-fake uninstall --scope global( --dir \S+)?\r?\n/);
  assert.doesNotMatch(h.stderr(), /specrune-fake@/, "事后清理命令不钉版本");

  h.clear();
  assert.equal(await h.installer.main(["uninstall"]), 1);
  assert.match(h.stderr(), /npx specrune-fake uninstall --scope project/);
});
