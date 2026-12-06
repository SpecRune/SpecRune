// 安装器自更新：--version、upgrade --check / --json / --to、非全局包不新装、
// npm i -g 之后交给全局新副本、新副本刷新有状态的 scope。全程不调用真实 npm。
import test from "node:test";
import assert from "node:assert/strict";
import {
  mkdirSync,
  mkdtempSync,
  readFileSync,
  rmSync,
  writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { pathToFileURL } from "node:url";

import { createInstaller } from "../lib/installer-core.mjs";

const PKG = "specrune-fake";
const BIN_REL = "bin/specrune-fake.mjs";
const HANDOFF_ENV = "SPECRUNE_INSTALLER_UPGRADE_HANDOFF";

function tempDir(t) {
  const dir = mkdtempSync(join(tmpdir(), "specrune-installer-upgrade-"));
  t.after(() => rmSync(dir, { recursive: true, force: true }));
  return dir;
}

function writePackage(dir, version) {
  mkdirSync(dir, { recursive: true });
  writeFileSync(
    join(dir, "package.json"),
    JSON.stringify({ name: PKG, version, bin: { [PKG]: BIN_REL } }),
    "utf8",
  );
}

function fakeSpawn(handlers = {}) {
  const calls = [];
  const spawn = (command, args, options = {}) => {
    calls.push({ command, args, options });
    const key = args.join(" ");
    const handler = handlers[key] || handlers[args[0]] || handlers.default;
    if (!handler) return { status: 1, stdout: "", stderr: "unhandled" };
    return handler({ command, args, options });
  };
  spawn.calls = calls;
  return spawn;
}

const npmCalls = (spawnSync) =>
  spawnSync.calls.filter((call) => call.command !== process.execPath && call.args[0] !== "--version");
const handoffCalls = (spawnSync) => spawnSync.calls.filter((call) => call.command === process.execPath);

function initProject(root) {
  mkdirSync(join(root, ".specrune"), { recursive: true });
  writeFileSync(join(root, ".specrune", "workflow.md"), "# workflow\n");
  return root;
}

function writeState(path, version) {
  mkdirSync(join(path, ".."), { recursive: true });
  writeFileSync(path, JSON.stringify({ protocol: 1, version, cli: "path", files: [] }), "utf8");
}

// harness 造一台机器：npm 全局目录（可缺席）、registry、以及可选的 project / global
// 安装状态。安装器自己的包根是另一个目录（ownRoot），所以它不是全局副本，
// 要在进程内刷新必须带 HANDOFF_ENV（模拟被交接的新副本）。
function harness(t, options = {}) {
  const {
    version = "1.0.0",
    globalVersion = "1.0.0", // "" 表示不是 npm 全局包
    latest = "1.1.0",
    registry = null, // { "1.1.0": "1.1.0" }；缺省认 latest 与 --to 的版本
    installStatus = 0,
    installedVersion = latest, // npm i -g 之后全局目录里的版本；"" 表示 npm 没写
    handoffStatus = 0,
    installStderr = "", // npm i -g 成功时仍可能打出告警
  installError = null, // npm i -g 没跑完（超时 / 起不来）：status null + error
    projectState = false, // project 安装在 cwd 里
    globalState = false,
    handoffEnv = false,
    skills,
    allowDir,
    optionDefs,
    extraEnv,
  } = options;

  const cwd = tempDir(t);
  initProject(cwd);
  const npmRoot = tempDir(t);
  const ownRoot = tempDir(t);
  const globalHome = tempDir(t);
  writePackage(ownRoot, version);
  const globalDir = join(npmRoot, PKG);
  if (globalVersion) writePackage(globalDir, globalVersion);

  const statePath = {
    global: join(globalHome, "specrune-install.json"),
    project: join(cwd, ".specrune", ".state", "plugins", "fake.json"),
  };
  if (globalState) writeState(statePath.global, version);
  if (projectState) writeState(statePath.project, version);

  const known = registry || { latest, [latest]: latest };
  let installed = globalVersion;
  const spawnSync = fakeSpawn({
    "root -g": () => ({ status: 0, stdout: `${npmRoot}\n`, stderr: "" }),
    view: ({ args }) => {
      const spec = String(args[1] || "").split("@").pop();
      const found = known[spec];
      return found ? { status: 0, stdout: `${found}\n`, stderr: "" } : { status: 1, stdout: "", stderr: "E404" };
    },
    install: ({ args, options }) => {
      // 与真实 spawnSync 一致：被继承的流在返回值里是 null，不替用户“补”内容。
      const inherited = (fd) => options.stdio === "inherit" || (Array.isArray(options.stdio) && options.stdio[fd] === "inherit");
      if (installError) return { status: null, error: installError, stdout: inherited(1) ? null : "", stderr: inherited(2) ? null : "" };
      if (installStatus !== 0) {
        return { status: installStatus, stdout: inherited(1) ? null : "", stderr: inherited(2) ? null : "npm ERR! code EACCES" };
      }
      installed = installedVersion;
      if (installed) writePackage(globalDir, installed);
      return { status: 0, stdout: inherited(1) ? null : "", stderr: inherited(2) ? null : installStderr };
    },
    default: ({ command, args }) => {
      if (command === process.execPath) {
        // 真实的新副本会把 --json 的结果打在自己的 stdout 上；替身照做，交接链的输出才是完整 JSON。
        if (args.includes("--json")) {
          stdout.push(`${JSON.stringify({ package: PKG, current: installed, latest: args[args.indexOf("--to") + 1], upToDate: true, refreshed: [] })}\n`);
        }
        return { status: handoffStatus, stdout: `child:${args.join(" ")}`, stderr: "" };
      }
      return { status: 1, stdout: "", stderr: "unhandled" };
    },
  });

  const stdout = [];
  const stderr = [];
  const skillsCalls = [];
  const env = { PATH: "", ...(handoffEnv ? { [HANDOFF_ENV]: "1" } : {}), ...extraEnv };
  const adapter = {
    name: "fake",
    displayName: PKG,
    command: PKG,
    packageName: PKG,
    version,
    protocol: 1,
    coreVersion: 1,
    defaultScope: "global",
    moduleUrl: pathToFileURL(join(ownRoot, "src", "install.mjs")).href,
    globalHome,
    allowDir,
    options: optionDefs,
    resolveTargets(opts) {
      if (opts.scope === "project") {
        const projectRoot = opts.dir;
        return {
          scope: "project",
          projectRoot,
          root: join(projectRoot, ".fake"),
          statePath: join(projectRoot, ".specrune", ".state", "plugins", "fake.json"),
        };
      }
      return { scope: "global", projectRoot: null, root: globalHome, statePath: statePath.global };
    },
    templateFiles() {
      return [{ rel: "plugin.txt", content: `plugin-v${version}\n` }];
    },
  };
  const installer = createInstaller(adapter, {
    locateBinary: () => "/bin/specrune",
    spawnSkills: (binary, args) => {
      skillsCalls.push(args);
      const result = skills ? skills(args) : { status: 0, stdout: JSON.stringify({ scope: "project", sharedRoot: "/skills", extraRoots: [], warnings: [] }), stderr: "" };
      return result;
    },
    spawnInit: () => ({ status: 1, stdout: "", stderr: "init 不应被调用" }),
    spawnSync,
    platform: "linux",
    env,
    cwd,
    stdout: { write: (text) => (stdout.push(text), true) },
    stderr: { write: (text) => (stderr.push(text), true) },
  });
  return {
    installer,
    spawnSync,
    cwd,
    npmRoot,
    globalDir,
    statePath,
    skillsCalls,
    installed: () => installed,
    stdout: () => stdout.join(""),
    stderr: () => stderr.join(""),
  };
}

// --version ----------------------------------------------------------------

test("--version / -v：stdout 输出自身版本，退出 0，不碰 npm", async (t) => {
  const h = harness(t);
  assert.equal(await h.installer.main(["--version"]), 0);
  assert.equal(h.stdout(), "1.0.0\n");
  assert.equal(await h.installer.main(["-v"]), 0);
  assert.equal(h.stdout(), "1.0.0\n1.0.0\n");
  assert.equal(h.spawnSync.calls.length, 0);
});

// upgrade --check ----------------------------------------------------------

test("upgrade --check：全局包已是最新 → 报告并退出 0，不装", async (t) => {
  const h = harness(t, { version: "1.1.0", globalVersion: "1.1.0", latest: "1.1.0" });
  assert.equal(await h.installer.main(["upgrade", "--check"]), 0);
  assert.match(h.stdout(), /已是最新 1\.1\.0/);
  assert.deepEqual(
    npmCalls(h.spawnSync).map((call) => call.args),
    [
      ["root", "-g"],
      ["view", `${PKG}@latest`, "version"],
    ],
    "先定位全局目录，再查 registry；不装",
  );
});

test("upgrade --check：可升级 → 报告 当前 -> 目标，不装", async (t) => {
  const h = harness(t, { globalVersion: "1.0.0", latest: "1.1.0" });
  assert.equal(await h.installer.main(["upgrade", "--check"]), 0);
  assert.match(h.stdout(), /可升级 1\.0\.0 -> 1\.1\.0/);
  assert.equal(npmCalls(h.spawnSync).some((call) => call.args[0] === "install"), false);
});

test("upgrade --check --json：stdout 只有 {package,current,latest,upToDate}", async (t) => {
  const h = harness(t, { globalVersion: "1.0.0", latest: "1.1.0" });
  assert.equal(await h.installer.main(["upgrade", "--check", "--json"]), 0);
  assert.deepEqual(JSON.parse(h.stdout()), { package: PKG, current: "1.0.0", latest: "1.1.0", upToDate: false });

  const fresh = harness(t, { version: "1.1.0", globalVersion: "1.1.0", latest: "1.1.0" });
  assert.equal(await fresh.installer.main(["upgrade", "--check", "--json"]), 0);
  assert.deepEqual(JSON.parse(fresh.stdout()), { package: PKG, current: "1.1.0", latest: "1.1.0", upToDate: true });
});

test("upgrade --check：不是 npm 全局包 → current 取自身版本，仍可查", async (t) => {
  const h = harness(t, { version: "1.0.0", globalVersion: "", latest: "1.1.0" });
  assert.equal(await h.installer.main(["upgrade", "--check", "--json"]), 0);
  assert.deepEqual(JSON.parse(h.stdout()), { package: PKG, current: "1.0.0", latest: "1.1.0", upToDate: false });
});

test("upgrade --check：npm view 失败 → stderr 提示，退出 1", async (t) => {
  const h = harness(t, { registry: {} });
  assert.equal(await h.installer.main(["upgrade", "--check"]), 1);
  assert.match(h.stderr(), /npm view/);
  assert.equal(h.stdout(), "");
});

test("upgrade --check --to：按指定版本比较", async (t) => {
  const h = harness(t, { globalVersion: "1.0.0", latest: "9.0.0", registry: { latest: "9.0.0", "1.0.5": "1.0.5" } });
  assert.equal(await h.installer.main(["upgrade", "--check", "--to", "1.0.5", "--json"]), 0);
  assert.deepEqual(JSON.parse(h.stdout()), { package: PKG, current: "1.0.0", latest: "1.0.5", upToDate: false });
  assert.deepEqual(
    npmCalls(h.spawnSync).map((call) => call.args),
    [["root", "-g"]],
    "--to 给了版本就不查 npm 上有没有",
  );
});

test("upgrade --check --to v1.0.5：容忍 Git tag 的 v 前缀", async (t) => {
  const h = harness(t, { globalVersion: "1.0.0", latest: "9.0.0", registry: { latest: "9.0.0", "1.0.5": "1.0.5" } });
  assert.equal(await h.installer.main(["upgrade", "--check", "--to", "v1.0.5", "--json"]), 0);
  assert.deepEqual(JSON.parse(h.stdout()), { package: PKG, current: "1.0.0", latest: "1.0.5", upToDate: false });
});

// upgrade：不新装、不降级、npm 失败 -----------------------------------------

test("upgrade：不是 npm 全局包 → 退出 1，给安装命令，不调 npm install", async (t) => {
  const h = harness(t, { version: "1.0.0", globalVersion: "", latest: "1.1.0" });
  assert.equal(await h.installer.main(["upgrade"]), 1);
  assert.match(h.stderr(), /不是 npm 全局安装/);
  assert.match(h.stderr(), /npm i -g specrune-fake@1\.1\.0/);
  assert.equal(npmCalls(h.spawnSync).some((call) => call.args[0] === "install"), false);
  assert.equal(handoffCalls(h.spawnSync).length, 0);
});

test("upgrade --to 低于当前 → 不降级、不查 npm、不装，只刷新", async (t) => {
  const h = harness(t, { globalVersion: "1.1.0", latest: "1.0.0", globalState: true, handoffEnv: true });
  assert.equal(await h.installer.main(["upgrade", "--to", "1.0.0"]), 0);
  assert.match(h.stdout(), /不降级/);
  assert.deepEqual(
    npmCalls(h.spawnSync).map((call) => call.args),
    [["root", "-g"]],
    "只问了一次 npm root -g",
  );
  assert.equal(h.skillsCalls.length, 1, "刷新了 global");
});

test("upgrade：npm 上没有目标版本 → 退出 1，不装", async (t) => {
  const h = harness(t, { globalVersion: "1.0.0", registry: { latest: "1.1.0" } });
  assert.equal(await h.installer.main(["upgrade"]), 1);
  assert.match(h.stderr(), /npm 上没有 specrune-fake@1\.1\.0/);
  assert.equal(npmCalls(h.spawnSync).some((call) => call.args[0] === "install"), false);
});

test("upgrade：npm i -g 失败 → 退出 1，不交接，未写盘；拿不到 npm 的 stderr 时给通用引导", async (t) => {
  const h = harness(t, { globalVersion: "1.0.0", installStatus: 1, globalState: true });
  const before = readFileSync(h.statePath.global, "utf8");
  assert.equal(await h.installer.main(["upgrade"]), 1);
  const install = npmCalls(h.spawnSync).find((call) => call.args[0] === "install");
  assert.equal(install.options.stdio, "inherit", "npm 的进度与原始报错直接落在用户终端上");
  assert.match(h.stderr(), /npm install -g specrune-fake@1\.1\.0 失败/);
  assert.match(h.stderr(), /权限足够的终端/);
  assert.doesNotMatch(h.stderr(), /全局 npm 目录不可写/, "拿不到 npm 的 stderr 就不猜具体原因");
  assert.equal(handoffCalls(h.spawnSync).length, 0);
  assert.equal(h.skillsCalls.length, 0);
  assert.equal(readFileSync(h.statePath.global, "utf8"), before);
});

test("upgrade：npm i -g 没跑完 → 写出原因，不再给权限味的提示", async (t) => {
  const h = harness(t, { globalVersion: "1.0.0", installError: { code: "ETIMEDOUT" }, globalState: true });
  const before = readFileSync(h.statePath.global, "utf8");
  assert.equal(await h.installer.main(["upgrade"]), 1);
  assert.match(h.stderr(), /npm install -g specrune-fake@1\.1\.0 失败（ETIMEDOUT）。\n/);
  assert.match(h.stderr(), /超过 5 分钟没有结束/);
  assert.doesNotMatch(h.stderr(), /权限/);
  assert.equal(handoffCalls(h.spawnSync).length, 0);
  assert.equal(readFileSync(h.statePath.global, "utf8"), before);
});

test("upgrade：npm i -g 返回 0 但全局版本没变 → 退出 1，不交接", async (t) => {
  const h = harness(t, { globalVersion: "1.0.0", installedVersion: "1.0.0" });
  assert.equal(await h.installer.main(["upgrade"]), 1);
  assert.match(h.stderr(), /仍是 1\.0\.0/);
  assert.equal(handoffCalls(h.spawnSync).length, 0);
});

// upgrade：升级后交给全局新副本 ---------------------------------------------

test("upgrade：view 目标 → npm i -g → node <全局包>/<bin> upgrade --to <目标>，透传退出码", async (t) => {
  const h = harness(t, { globalVersion: "1.0.0", latest: "1.1.0", handoffStatus: 3, globalState: true });
  const before = readFileSync(h.statePath.global, "utf8");
  assert.equal(await h.installer.main(["upgrade"]), 3);
  assert.deepEqual(
    npmCalls(h.spawnSync).map((call) => [call.command, ...call.args]),
    [
      ["npm", "root", "-g"],
      ["npm", "view", `${PKG}@latest`, "version"],
      ["npm", "view", `${PKG}@1.1.0`, "version"],
      ["npm", "install", "-g", `${PKG}@1.1.0`],
    ],
  );
  assert.equal(h.installed(), "1.1.0");
  const [handoff] = handoffCalls(h.spawnSync);
  assert.equal(handoff.args[0], join(h.globalDir, BIN_REL), "重执行的是全局包里的 bin 入口");
  assert.deepEqual(handoff.args.slice(1), ["upgrade", "--to", "1.1.0"]);
  assert.equal(handoff.options.env[HANDOFF_ENV], "1", "告诉新副本它已被交接，不要再交接一次");
  assert.equal(handoff.options.stdio, "inherit");
  assert.equal(handoff.options.timeout, 0, "交接不套默认 5 s：新副本刷新两个 scope 可能更慢");
  assert.equal(h.skillsCalls.length, 0, "旧进程在 npm i -g 之后零刷新");
  assert.equal(readFileSync(h.statePath.global, "utf8"), before, "旧进程零写盘");
});

test("upgrade --dir：--dir 原样传给新副本", async (t) => {
  const h = harness(t, { globalVersion: "1.0.0", projectState: true });
  const code = await h.installer.main(["upgrade", "--dir", h.cwd]);
  assert.equal(code, 0);
  const [handoff] = handoffCalls(h.spawnSync);
  assert.deepEqual(handoff.args.slice(1), ["upgrade", "--to", "1.1.0", "--dir", h.cwd]);
});

test("upgrade --home：宿主私有旗标原样传给新副本（DSH 这类 --home/--profile 适配器）", async (t) => {
  const h = harness(t, {
    globalVersion: "1.0.0",
    globalState: true,
    optionDefs: [
      { name: "--home", key: "home", takesValue: true, default: "" },
      { name: "--profile", key: "profile", takesValue: true, default: "desktop" },
    ],
  });
  assert.equal(await h.installer.main(["upgrade", "--home", "D:/dsh", "--profile=work"]), 0);
  const [handoff] = handoffCalls(h.spawnSync);
  assert.deepEqual(handoff.args.slice(1), ["upgrade", "--to", "1.1.0", "--home", "D:/dsh", "--profile", "work"]);
});

test("upgrade --json：交接时 --json 也带给新副本", async (t) => {
  const h = harness(t, { globalVersion: "1.0.0" });
  await h.installer.main(["upgrade", "--json"]);
  const [handoff] = handoffCalls(h.spawnSync);
  assert.deepEqual(handoff.args.slice(1), ["upgrade", "--to", "1.1.0", "--json"]);
});

test("upgrade --json：npm i -g 失败 → stderr 转写 npm 输出并按内容给权限提示，stdout 保持干净", async (t) => {
  const h = harness(t, { globalVersion: "1.0.0", installStatus: 1, globalState: true });
  assert.equal(await h.installer.main(["upgrade", "--to", "1.1.0", "--json"]), 1);
  assert.equal(h.stdout(), "");
  assert.match(
    h.stderr(),
    /^npm ERR! code EACCES\nspecrune-fake: npm install -g specrune-fake@1\.1\.0 失败。\n全局 npm 目录不可写/m,
    "npm 的 stderr 原样转写一次，不重复尾巴",
  );
  assert.match(h.stderr(), /全局 npm 目录不可写/);
  assert.equal(handoffCalls(h.spawnSync).length, 0);
});

test("upgrade --json 真升级：npm i -g 的输出不进 stdout，告警转写到 stderr", async (t) => {
  const h = harness(t, { globalVersion: "1.0.0", installStderr: "npm WARN deprecated\n" });
  assert.equal(await h.installer.main(["upgrade", "--to", "1.1.0", "--json"]), 0);
  const install = npmCalls(h.spawnSync).find((call) => call.args[0] === "install");
  assert.equal(install.options.stdio, undefined, "--json 下 npm i -g 不继承终端 stdout");
  const parsed = JSON.parse(h.stdout());
  assert.equal(parsed.latest, "1.1.0");
  assert.equal(parsed.current, "1.1.0");
  assert.equal(handoffCalls(h.spawnSync).length, 1, "npm 输出被捕获后仍要交接给新副本");
  assert.match(h.stderr(), /npm WARN deprecated/);
});

test("upgrade：同版本但本进程不是全局副本（npx 缓存里的它）→ 交给全局副本刷新", async (t) => {
  const h = harness(t, { version: "1.1.0", globalVersion: "1.1.0", latest: "1.1.0", globalState: true });
  assert.equal(await h.installer.main(["upgrade"]), 0);
  assert.equal(
    npmCalls(h.spawnSync).some((call) => call.args[0] === "install"),
    false,
    "不装",
  );
  assert.equal(handoffCalls(h.spawnSync).length, 1);
  assert.equal(h.skillsCalls.length, 0);
});

// upgrade：新副本刷新 --------------------------------------------------------

test("新副本刷新：global 与 project 都有状态 → 各重跑一次 install，状态版本推进", async (t) => {
  const h = harness(t, {
    version: "1.1.0",
    globalVersion: "1.1.0",
    latest: "1.1.0",
    globalState: true,
    projectState: true,
    handoffEnv: true,
  });
  assert.equal(await h.installer.main(["upgrade", "--to", "1.1.0", "--dir", h.cwd]), 0);
  assert.equal(h.skillsCalls.length, 2);
  assert.equal(JSON.parse(readFileSync(h.statePath.global, "utf8")).version, "1.1.0");
  assert.equal(JSON.parse(readFileSync(h.statePath.project, "utf8")).version, "1.1.0");
  assert.match(h.stdout(), /已刷新 global、project/);
  assert.equal(handoffCalls(h.spawnSync).length, 0);
});

test("新副本刷新：只有 global 有状态 → 只刷 global；不带 --force 也不会被另一 scope 拦住", async (t) => {
  const h = harness(t, {
    version: "1.1.0",
    globalVersion: "1.1.0",
    latest: "1.1.0",
    globalState: true,
    projectState: false,
    handoffEnv: true,
  });
  assert.equal(await h.installer.main(["upgrade"]), 0);
  assert.equal(h.skillsCalls.length, 1);
  assert.equal(JSON.parse(readFileSync(h.statePath.global, "utf8")).version, "1.1.0");
  assert.match(h.stdout(), /已刷新 global/);
});

test("新副本刷新：project 状态在 cwd，但 --dir 指向别处 → 只认 --dir 那个目录，什么都不刷", async (t) => {
  const h = harness(t, {
    version: "1.1.0",
    globalVersion: "1.1.0",
    latest: "1.1.0",
    globalState: false,
    projectState: true,
    handoffEnv: true,
  });
  const elsewhere = tempDir(t);
  assert.equal(await h.installer.main(["upgrade", "--dir", elsewhere]), 0);
  assert.equal(h.skillsCalls.length, 0, "别处没有安装，什么都不刷");
  assert.match(h.stdout(), /没有需要刷新的安装/);
});

test("新副本刷新：跟随链用 --dir <项目根> 指过来的项目，状态在那个目录下 → 刷它", async (t) => {
  const h = harness(t, {
    version: "1.1.0",
    globalVersion: "1.1.0",
    latest: "1.1.0",
    globalState: false,
    projectState: false,
    handoffEnv: true,
  });
  const repo = initProject(tempDir(t));
  writeState(join(repo, ".specrune", ".state", "plugins", "fake.json"), "1.0.0");
  assert.equal(await h.installer.main(["upgrade", "--dir", repo]), 0);
  assert.equal(h.skillsCalls.length, 1);
  assert.equal(JSON.parse(readFileSync(join(repo, ".specrune", ".state", "plugins", "fake.json"), "utf8")).version, "1.1.0");
  assert.match(h.stdout(), /已刷新 project/);
});

test("新副本刷新 --json：内层 install 的 stdout 不漏出来，末尾一份 JSON 含 refreshed", async (t) => {
  const h = harness(t, {
    version: "1.1.0",
    globalVersion: "1.1.0",
    latest: "1.1.0",
    globalState: true,
    projectState: true,
    handoffEnv: true,
  });
  assert.equal(await h.installer.main(["upgrade", "--to", "1.1.0", "--dir", h.cwd, "--json"]), 0);
  const parsed = JSON.parse(h.stdout());
  assert.deepEqual(parsed, {
    package: PKG,
    current: "1.1.0",
    latest: "1.1.0",
    upToDate: true,
    refreshed: [
      { scope: "global", exitCode: 0 },
      { scope: "project", exitCode: 0 },
    ],
  });
});

test("新副本刷新：某个 scope 的 install 失败 → 退出码取最大值", async (t) => {
  const h = harness(t, {
    version: "1.1.0",
    globalVersion: "1.1.0",
    latest: "1.1.0",
    globalState: true,
    projectState: true,
    handoffEnv: true,
    skills: (args) =>
      args.includes("project")
        ? { status: 1, stdout: "", stderr: "技能安装失败" }
        : { status: 0, stdout: JSON.stringify({ scope: "global", sharedRoot: "/skills", extraRoots: [], warnings: [] }), stderr: "" },
  });
  assert.equal(await h.installer.main(["upgrade"]), 1);
});

// 用法 ----------------------------------------------------------------------
//
test("用法：upgrade 拒 --dry-run / --force / --scope / 畸形 --to；--check 拒 --dry-run", async (t) => {
  const h = harness(t);
  for (const argv of [
    ["upgrade", "--dry-run"],
    ["upgrade", "--force"],
    ["upgrade", "--scope", "project"],
    ["upgrade", "-g"],
    ["upgrade", "--to", "abc"],
    ["upgrade", "--check", "--dry-run"],
    ["upgrade", "--check", "--force"],
  ]) {
    assert.equal(await h.installer.main(argv), 2, argv.join(" "));
  }
  assert.equal(h.spawnSync.calls.length, 0);
});

test("用法：allowDir=false 的适配器（DSH）upgrade 仍拒 --dir，裸 upgrade 走通", async (t) => {
  const h = harness(t, { version: "1.1.0", globalVersion: "1.1.0", latest: "1.1.0", allowDir: false, handoffEnv: true, globalState: true });
  assert.equal(await h.installer.main(["upgrade", "--dir", "x"]), 2);
  assert.equal(await h.installer.main(["upgrade"]), 0);
  assert.equal(h.skillsCalls.length, 1);
});

test("用法：帮助文本列出 --version 与 upgrade", async (t) => {
  const h = harness(t);
  await h.installer.main(["help"]);
  const text = h.stdout();
  assert.match(text, /--version/);
  assert.match(text, /upgrade\s+\[--check\]/);
  assert.match(text, /--to <版本>/);
});
