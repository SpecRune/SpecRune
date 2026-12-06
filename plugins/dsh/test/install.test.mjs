import test from "node:test";
import assert from "node:assert/strict";

import { createHash } from "node:crypto";
import { spawnSync } from "node:child_process";
import {
  chmodSync,
  cpSync,
  existsSync,
  lstatSync,
  mkdirSync,
  mkdtempSync,
  readdirSync,
  readFileSync,
  readlinkSync,
  rmSync,
  statSync,
  symlinkSync,
  writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { delimiter, dirname, isAbsolute, join, relative, resolve } from "node:path";
import { fileURLToPath } from "node:url";

import {
  BLOCK_START,
  BLOCK_END,
  contentHash,
  normalizeLinkPath,
  templateFiles,
} from "../src/install.mjs";

const PKG_ROOT = resolve(dirname(fileURLToPath(import.meta.url)), "..");
// 假 CLI 要回答 --version：安装器用它判断共享 CLI 是否落后，答不上来会
// 按占位符处理（不比较），新语义就测不出来了。
const PKG_VERSION = JSON.parse(readFileSync(join(PKG_ROOT, "package.json"), "utf8")).version;

function tempDir(prefix) {
  return mkdtempSync(join(tmpdir(), prefix));
}

// copyPackage 把插件包复制到目标目录，排除 test/ 与 node_modules/。安装器在
// 仓库源码里跑会解析到本机 `npm i` 的依赖，测试必须自己造依赖布局，否则
// 「缺 specrune 依赖」的用例会变成永远绿的空壳。
function copyPackage(dir) {
  cpSync(PKG_ROOT, dir, {
    recursive: true,
    filter: (src) => !/^(?:node_modules|test)(?:[\\/]|$)/.test(relative(PKG_ROOT, src)),
  });
  return dir;
}

// 共享安装核心的仓库内唯一出处。插件包发布时 stage 把它复制成包内
// lib/installer-core.mjs；仓库源码里没有这份副本，隔离副本必须自己补上，
// 否则安装器会正确地报「插件包不完整」。
const REPO_NPM_CLI = resolve(PKG_ROOT, "..", "..", "npm", "cli");

function provideInstallerCore(pkgDir) {
  const dir = join(pkgDir, "lib");
  mkdirSync(dir, { recursive: true });
  // 共享核心自己 import ./platforms.cjs（平台包名与 CLI 文件名的唯一出处），
  // 只补 installer-core.mjs 会让隔离副本在加载期直接抛 ERR_MODULE_NOT_FOUND。
  for (const rel of ["installer-core.mjs", "platforms.cjs"]) {
    cpSync(join(REPO_NPM_CLI, "lib", rel), join(dir, rel));
  }
}

// 所有 e2e 都从隔离副本启动：仓库里有没有装依赖都不影响基线用例。
const INSTALLER_ROOT = copyPackage(join(tempDir("specrune-dsh-pkg-"), "pkg"));
provideInstallerCore(INSTALLER_ROOT);
const BIN = join(INSTALLER_ROOT, "bin", "specrune-dsh.mjs");
// 技能 CLI 写 ~/.agents/skills：每个测试文件固定一个假家目录，避免碰真实 HOME。
const DEFAULT_HOME = tempDir("specrune-dsh-home-");

// 安装器解析不到包内二进制时会**回退到 PATH 上的 `specrune`** 去跑 skills。
// 不注入的话，干净的 CI runner 上这些用例全红，而开发机上全绿——同一个文件两种
// 结果，门禁结论不可信。默认把假 CLI 所在目录放进 PATH；需要自己那份 PATH 的
// 用例显式传 `pathEnv`。
const DEFAULT_CLI_DIR = dirname(fakeSkillsCli(tempDir("specrune-dsh-path-")));
const DEFAULT_CLI = join(
  DEFAULT_CLI_DIR,
  process.platform === "win32" ? "specrune.cmd" : "specrune",
);
// 安装器把 PATHEXT 的每个条目原样接到命令名后面去找文件。NTFS 不分大小写，大写条目也能
// 找到小写垫片，但注入和回显的路径会变成 specrune.CMD；夹具与断言都按小写文件名写，
// 所以把 PATHEXT 钉成与垫片同名，用例才不依赖开发机的 PATHEXT 形态。
const FIXTURE_PATHEXT = ".COM;.EXE;.BAT;.cmd";

function withDefaultPath(pathEnv) {
  return pathEnv ? `${DEFAULT_CLI_DIR}${delimiter}${pathEnv}` : DEFAULT_CLI_DIR;
}

function escapeRegExp(text) {
  return text.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
}

function bundledName() {
  return process.platform === "win32" ? "specrune.exe" : "specrune";
}

function bundledRel() {
  return `bin/${bundledName()}`;
}

// 假 pnpm：把调用参数追加到日志后成功退出。`remove` 时按真实 pnpm 的效果删掉
// profile 里的 node_modules 条目——否则「卸载后链接不见」只能断言到参数，断不到
// 结果。Windows 用 .cmd（安装器按 PATHEXT 解析），POSIX 用带 shebang 的可执行脚本。
function makeFakePnpm(binDir) {
  mkdirSync(binDir, { recursive: true });
  if (process.platform === "win32") {
    const file = join(binDir, "pnpm.cmd");
    writeFileSync(
      file,
      "@echo off\r\n" +
        'echo %*>>"%SPECRUNE_FAKE_PNPM_LOG%"\r\n' +
        'if /I "%~1"=="remove" (\r\n' +
        '  rmdir /s /q "node_modules\\specrune-dsh-host" 2>nul\r\n' +
        '  rmdir /s /q "node_modules\\specrune-panel" 2>nul\r\n' +
        ")\r\n" +
        "exit /b 0\r\n",
      "utf8",
    );
    return file;
  }
  const file = join(binDir, "pnpm");
  writeFileSync(
    file,
    "#!/bin/sh\n" +
      'printf \'%s\\n\' "$*" >> "$SPECRUNE_FAKE_PNPM_LOG"\n' +
      'if [ "$1" = "remove" ]; then\n' +
      "  shift\n" +
      '  for p in "$@"; do\n' +
      '    case "$p" in -*) continue;; esac\n' +
      '    rm -rf "node_modules/$p"\n' +
      "  done\n" +
      "fi\n" +
      "exit 0\n",
    "utf8",
  );
  chmodSync(file, 0o755);
  return file;
}

// 失败版假 pnpm：模拟 registry/网络错误，用来验证退出码与错误尾部的可执行提示。
function makeFailingPnpm(binDir) {
  mkdirSync(binDir, { recursive: true });
  if (process.platform === "win32") {
    const file = join(binDir, "pnpm.cmd");
    writeFileSync(file, "@echo off\r\necho registry down 1>&2\r\nexit /b 1\r\n", "utf8");
    return file;
  }
  const file = join(binDir, "pnpm");
  writeFileSync(file, "#!/bin/sh\necho registry down >&2\nexit 1\n", "utf8");
  chmodSync(file, 0o755);
  return file;
}

function setup() {
  const root = tempDir("specrune-dsh-");
  const home = join(root, "dsh-home");
  const binDir = join(root, "fake-bin");
  const log = join(root, "pnpm.log");
  makeFakePnpm(binDir);
  return {
    root,
    home,
    log,
    pathEnv: withDefaultPath(binDir + delimiter + (process.env.PATH || "")),
  };
}

function run(args, opts = {}) {
  const env = { ...process.env, HOME: DEFAULT_HOME, USERPROFILE: DEFAULT_HOME, PATHEXT: FIXTURE_PATHEXT };
  delete env.DSH_HOME;
  delete env.DSH_PROFILE;
  delete env.SPECRUNE_BIN;
  delete env.SPECRUNE_BIN_APP;
  delete env.SPECRUNE_FAKE_PNPM_LOG;
  Object.assign(env, opts.env ?? {});
  if (opts.pathEnv !== undefined) env.PATH = opts.pathEnv;
  else env.PATH = withDefaultPath(env.PATH);
  return spawnSync(process.execPath, [BIN, ...args], {
    encoding: "utf8",
    cwd: opts.cwd ?? tempDir("specrune-dsh-cwd-"),
    env,
  });
}

function install(home, profile, opts = {}) {
  return run(["install", "--home", home, "--profile", profile, ...(opts.args ?? [])], opts);
}

function patchPath(home, profile) {
  return join(home, "profiles", profile, "cordis.patch.yml");
}

function manifestPath(home, profile) {
  return join(home, "profiles", profile, "package.json");
}

function readManifest(home, profile) {
  return readJson(manifestPath(home, profile));
}

function bundlesOf(home, profile) {
  return readManifest(home, profile).dsh?.profile?.bundles ?? [];
}

// legacyBlock 造一份「旧装配」的受管块。迁移前安装器写进 profile patch 的
// 就是这 5 条 insert，内容与包内 cordis.patch.yml 逐字一致，外面套起止标记。
function legacyBlock() {
  return `${BLOCK_START}\n${readFileSync(join(PKG_ROOT, "cordis.patch.yml"), "utf8")}${BLOCK_END}\n`;
}

function readJson(path) {
  return JSON.parse(readFileSync(path, "utf8"));
}

// fakeSkillsCli 是可执行的假 specrune：记录 skills 参数并输出稳定 JSON。
function fakeSkillsCli(root) {
  const dir = join(root, "fake-cli");
  mkdirSync(dir, { recursive: true });
  const script = join(dir, "fake-skills-cli.mjs");
  writeFileSync(
    script,
    `import { appendFileSync } from "node:fs";
const args = process.argv.slice(2);
const log = process.env.SPECRUNE_FAKE_CLI_LOG;
if (log) appendFileSync(log, JSON.stringify(args) + "\\n");
const pick = (flag) => { const i = args.indexOf(flag); return i >= 0 ? args[i + 1] : ""; };
if (args[0] === "--version") {
  process.stdout.write((process.env.SPECRUNE_FAKE_CLI_VERSION || "${PKG_VERSION}") + "\\n");
  process.exit(0);
}
process.stdout.write(JSON.stringify({
  adapter: pick("--adapter"),
  scope: pick("--scope") || "global",
  sharedRoot: "/fake/global/agents/skills",
  extraRoots: [{ adapter: "dsh", root: pick("--skills-dir"), mode: "copy" }],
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

function count(haystack, needle) {
  return haystack.split(needle).length - 1;
}

// pathExists 用 lstat 探存在性：existsSync 会跟随符号链接，中立目录删掉后
// 残留的悬空链接会被它判成「不存在」，断言就形同虚设。
function pathExists(path) {
  try {
    lstatSync(path);
    return true;
  } catch {
    return false;
  }
}

// makeDirLink 造一条指向目录的链接。Windows 普通账户建符号链接会 EPERM，而
// junction 不需要特权；两者在这里只是「等价链接」，用例不该为了造夹具去要权限。
// junction 的目标必须是绝对路径，所以相对写法要先按**落点所在目录**解析：这样
// 目标与 POSIX 上相对链接的语义完全一致，用例才能两边共用同一份断言。
function makeDirLink(target, dest) {
  if (process.platform !== "win32") {
    symlinkSync(target, dest);
    return dest;
  }
  const absolute = isAbsolute(target) ? target : resolve(dirname(dest), target);
  symlinkSync(absolute, dest, "junction");
  return dest;
}

// linkTarget 把链接还原成绝对目标。Windows 上 junction 的 readlink 本来就是绝对
// 路径，POSIX 上则是相对写法——统一 resolve 一次，断言才能只关心「指向哪里」。
function linkTarget(dest) {
  return resolve(dirname(dest), readlinkSync(dest));
}

const NEUTRAL_RELS = [
  "package.json",
  "cordis.patch.yml",
  "plugin.js",
  "locate.js",
  "panel_follow.js",
  "locale/en.json",
  "locale/zh.json",
  "agents/specrune-check.md",
  "agents/specrune-implement.md",
  "agents/specrune-research.md",
  "skills/specrune-goal/SKILL.md",
  "panel/package.json",
  "panel/lib/client.js",
  "panel/lib/index.js",
  "panel/locale/en.json",
  "panel/locale/zh.json",
];

test("全新安装：中立文件、组合包登记、状态文件与 pnpm link", () => {
  const s = setup();
  const res = install(s.home, "work", {
    pathEnv: s.pathEnv,
    env: { SPECRUNE_FAKE_PNPM_LOG: s.log },
  });
  assert.equal(res.status, 0, res.stderr);

  const neutral = join(s.home, "specrune");
  for (const rel of NEUTRAL_RELS) {
    assert.ok(existsSync(join(neutral, ...rel.split("/"))), `缺中立文件 ${rel}`);
  }
  assert.equal(
    readFileSync(join(neutral, "plugin.js"), "utf8"),
    readFileSync(join(PKG_ROOT, "plugin.js"), "utf8"),
    "plugin.js 必须原样搬迁",
  );
  assert.equal(
    readFileSync(join(neutral, "locate.js"), "utf8"),
    readFileSync(join(PKG_ROOT, "locate.js"), "utf8"),
  );
  assert.equal(
    readFileSync(join(neutral, "panel_follow.js"), "utf8"),
    readFileSync(join(PKG_ROOT, "panel_follow.js"), "utf8"),
  );
  for (const rel of ["panel/package.json", "panel/lib/client.js", "panel/lib/index.js"]) {
    assert.equal(
      readFileSync(join(neutral, ...rel.split("/")), "utf8"),
      readFileSync(join(PKG_ROOT, ...rel.split("/")), "utf8"),
      `${rel} 必须原样搬迁`,
    );
  }
  const panelManifest = readJson(join(neutral, "panel", "package.json"));
  assert.equal(panelManifest.name, "specrune-panel");
  assert.equal(panelManifest.dsh.client.platform, "web");

  const manifest = readJson(join(neutral, "package.json"));
  assert.equal(manifest.name, "specrune-dsh-host");
  assert.equal(manifest.version, "0.2.0");
  assert.equal(manifest.type, "module");
  assert.equal(manifest.main, "plugin.js");
  // DSH 经 profile 的 node_modules 链接解析到的就是这份精简清单：缺 dsh.bundle
  // 时 listBundles 认不出本包是组合包，5 条组件会退回「没有归属的散条」。
  assert.deepEqual(manifest.dsh, { bundle: { patch: "./cordis.patch.yml" } });
  assert.equal(
    readFileSync(join(neutral, "cordis.patch.yml"), "utf8"),
    readFileSync(join(PKG_ROOT, "cordis.patch.yml"), "utf8"),
    "组合包 patch 必须原样落盘，DSH 按包内相对路径读它",
  );

  // profile 侧：只登记组合包，patch 一个字节都不写（patch 归 DSH 与用户）。
  const profileManifest = readManifest(s.home, "work");
  assert.equal(profileManifest.name, "dsh-profile-work", "新建 manifest 与 DSH initProfile 同形");
  assert.equal(profileManifest.private, true);
  assert.deepEqual(profileManifest.dsh.profile.bundles, ["specrune-dsh-host"]);
  assert.equal(
    existsSync(patchPath(s.home, "work")),
    false,
    "全新 profile 的 cordis.patch.yml 归 DSH 建，安装器不再代劳",
  );
  assert.match(res.stdout, /组合包: 已登记/);

  const state = readJson(join(neutral, "specrune-install.json"));
  assert.equal(state.protocol, 1);
  assert.equal(state.version, "0.2.0");
  assert.equal(state.home, resolve(s.home));
  assert.equal(state.profile, "work");
  assert.deepEqual(
    state.files.map((f) => f.path).sort(),
    [...NEUTRAL_RELS].sort(),
  );
  for (const file of state.files) assert.match(file.sha256, /^[0-9a-f]{64}$/);

  const log = readFileSync(s.log, "utf8");
  assert.ok(log.includes("add"), "应调用 pnpm add");
  assert.ok(log.includes("specrune-dsh-host@link:"));
  assert.ok(log.includes(join(s.home, "specrune")));
  assert.ok(log.includes("specrune-panel@link:"));
  assert.ok(log.includes(join(s.home, "specrune", "panel")));
});

test("不带子命令等价 install：默认落 <HOME>/.dsh 的 desktop profile", () => {
  // 五个适配器共用同一处归一化，但只有 opencode 有真实 e2e；dsh 的默认 home 与
  // 默认 profile 都靠环境变量兜底，最容易在「无参 + 默认值」组合上漂移，补一条。
  const s = setup();
  const home = tempDir("specrune-dsh-bare-");
  const res = run([], {
    pathEnv: s.pathEnv,
    env: { HOME: home, USERPROFILE: home, SPECRUNE_FAKE_PNPM_LOG: s.log },
  });
  assert.equal(res.status, 0, res.stderr);
  assert.match(res.stdout, /未指定子命令，按 install 执行/);
  assert.match(res.stdout, /scope=global/);
  const dshHome = join(home, ".dsh");
  assert.ok(existsSync(join(dshHome, "specrune", "plugin.js")), "应落进默认 DSH_HOME");
  assert.ok(existsSync(join(dshHome, "profiles", "desktop", "package.json")), "应落进默认 desktop profile");
  assert.deepEqual(bundlesOf(dshHome, "desktop"), ["specrune-dsh-host"]);
});

test("重复安装幂等：组合包只登记一次，用户 patch 一字不动", () => {
  const s = setup();
  const opts = { pathEnv: s.pathEnv, env: { SPECRUNE_FAKE_PNPM_LOG: s.log } };
  assert.equal(install(s.home, "work", opts).status, 0);

  // 安装后用户自己写了 patch：安装器只读它、只摘旧受管块，别的一字不动。
  const patch = patchPath(s.home, "work");
  const userBody = "# 用户自己的条目\n- insert:\n    - id: user-head\n      name: \"user\"\n      config: {}\n";
  writeFileSync(patch, userBody, "utf8");
  const beforeState = readJson(join(s.home, "specrune", "specrune-install.json"));
  const beforeManifest = readFileSync(manifestPath(s.home, "work"), "utf8");

  const again = install(s.home, "work", opts);
  assert.equal(again.status, 0, again.stderr);
  assert.match(again.stdout, new RegExp(`未变 ${NEUTRAL_RELS.length}`));

  assert.equal(readFileSync(patch, "utf8"), userBody, "用户 patch 应逐字保留");
  assert.equal(
    readFileSync(manifestPath(s.home, "work"), "utf8"),
    beforeManifest,
    "重复安装不应重写 profile manifest",
  );
  assert.deepEqual(bundlesOf(s.home, "work"), ["specrune-dsh-host"], "组合包不应重复登记");
  assert.deepEqual(readJson(join(s.home, "specrune", "specrune-install.json")), beforeState);
});

test("旧装配迁移：先摘受管块再登记组合包，无重复 id、用户条目逐字保留", () => {
  const s = setup();
  // 旧装配的 profile：依赖已指向中立目录，patch 里有受管块与块外用户条目，
  // manifest 里还没有 dsh.profile.bundles 的登记。
  const profileDir = join(s.home, "profiles", "work");
  mkdirSync(profileDir, { recursive: true });
  const seeded = {
    name: "dsh-profile-work",
    private: true,
    dependencies: { "specrune-dsh-host": "link:/old/neutral" },
    dsh: { profile: { bundles: ["@deepseek-ai/dsh-base"] }, desktopNextPlugins: 1 },
  };
  writeFileSync(manifestPath(s.home, "work"), `${JSON.stringify(seeded, null, 2)}\n`, "utf8");

  const userHead = "# 用户自己的条目\n- insert:\n    - id: user-head\n      name: \"user\"\n      config: {}\n";
  const userTail = "\n# 用户尾巴\n- id: user-tail\n  config: {}\n";
  writeFileSync(patchPath(s.home, "work"), userHead + "\n" + legacyBlock() + userTail, "utf8");

  const res = install(s.home, "work", {
    pathEnv: s.pathEnv,
    env: { SPECRUNE_FAKE_PNPM_LOG: s.log },
  });
  assert.equal(res.status, 0, res.stderr);

  const patch = readFileSync(patchPath(s.home, "work"), "utf8");
  assert.ok(!patch.includes(BLOCK_START), "受管块首标记应被摘掉");
  assert.ok(!patch.includes(BLOCK_END), "受管块尾标记应被摘掉");
  assert.doesNotMatch(patch, /specrune/, `块内 specrune 行应全部消失：${patch}`);
  assert.ok(patch.startsWith(userHead), "块前用户内容应逐字保留");
  assert.ok(patch.endsWith(userTail), "块后用户内容应逐字保留");

  const manifest = readManifest(s.home, "work");
  assert.deepEqual(
    manifest.dsh.profile.bundles,
    ["@deepseek-ai/dsh-base", "specrune-dsh-host"],
    "组合包追加在末尾，既有层顺序不动",
  );
  assert.equal(manifest.dependencies["specrune-dsh-host"], "link:/old/neutral", "依赖项保留");
  assert.equal(manifest.dsh.desktopNextPlugins, 1, "dsh 下的其它字段保留");
  assert.equal(
    readFileSync(manifestPath(s.home, "work"), "utf8"),
    `${JSON.stringify(manifest, null, 2)}\n`,
    "写回格式固定为 2 空格 + 尾换行",
  );
  assert.match(res.stdout, /旧受管块: removed/);

  // 迁移后再跑一次：块已经没了，组合包不重复登记。
  const again = install(s.home, "work", {
    pathEnv: s.pathEnv,
    env: { SPECRUNE_FAKE_PNPM_LOG: s.log },
  });
  assert.equal(again.status, 0, again.stderr);
  assert.deepEqual(bundlesOf(s.home, "work"), ["@deepseek-ai/dsh-base", "specrune-dsh-host"]);
  assert.equal(readFileSync(patchPath(s.home, "work"), "utf8"), patch, "无块时 patch 不应被改写");
});

test("迁移顺序：登记失败时受管块也必须已经摘掉（先摘块、后写 manifest）", () => {
  const s = setup();
  // 把 profile manifest 造成目录：读/写它必然失败。于是本用例只观察一件事——
  // 失败之前块有没有被摘掉。顺序反了（先登记后摘块）块会留在原地。
  const profileDir = join(s.home, "profiles", "work");
  mkdirSync(join(profileDir, "package.json"), { recursive: true });
  writeFileSync(patchPath(s.home, "work"), legacyBlock(), "utf8");

  const res = install(s.home, "work", {
    pathEnv: s.pathEnv,
    env: { SPECRUNE_FAKE_PNPM_LOG: s.log },
  });
  assert.equal(res.status, 1, "manifest 不可写时安装应失败");
  assert.doesNotMatch(
    readFileSync(patchPath(s.home, "work"), "utf8"),
    /specrune/,
    "登记失败时块应已摘掉：反序实现会在这里留下块",
  );
});

test("profile manifest 坏 JSON：安装报错并保留原文件，status 降级不崩", () => {
  const s = setup();
  const opts = { pathEnv: s.pathEnv, env: { SPECRUNE_FAKE_PNPM_LOG: s.log } };
  const path = manifestPath(s.home, "work");
  mkdirSync(dirname(path), { recursive: true });
  const broken = '{ "name": "dsh-profile-work", ';
  writeFileSync(path, broken, "utf8");

  const res = install(s.home, "work", opts);
  assert.equal(res.status, 1);
  assert.match(res.stderr, /不是合法 JSON/);
  assert.equal(readFileSync(path, "utf8"), broken, "坏 manifest 不应被覆盖");

  // status 是诊断入口：manifest 坏了也要能出结果，只在告警里说明。
  const status = run(["status", "--json", "--home", s.home, "--profile", "work"], opts);
  assert.equal(status.status, 0, status.stderr);
  assert.equal(JSON.parse(status.stdout).bundle.selected, false);
  assert.match(status.stderr, /不是合法 JSON/);
});

test("CRLF 与 LF 同哈希：Windows 检出的中立文件不会被判成用户改动", () => {
  assert.equal(contentHash("a\r\nb\r\n"), contentHash("a\nb\n"));

  const s = setup();
  const opts = { pathEnv: s.pathEnv, env: { SPECRUNE_FAKE_PNPM_LOG: s.log } };
  assert.equal(install(s.home, "work", opts).status, 0);

  const plugin = join(s.home, "specrune", "plugin.js");
  const crlf = readFileSync(plugin, "utf8").replace(/\r\n/g, "\n").replace(/\n/g, "\r\n");
  writeFileSync(plugin, crlf, "utf8");

  const again = install(s.home, "work", opts);
  assert.equal(again.status, 0, again.stderr);
  assert.match(again.stdout, new RegExp(`未变 ${NEUTRAL_RELS.length}`));
  assert.match(readFileSync(plugin, "utf8"), /\r\n/, "未变时不应重写成 LF");
});

test("残块报错且不写盘", () => {
  const s = setup();
  const patch = patchPath(s.home, "work");
  mkdirSync(dirname(patch), { recursive: true });
  const broken = `${BLOCK_START}\n- insert:\n    - id: half\n      name: "half"\n`;
  writeFileSync(patch, broken, "utf8");

  const res = install(s.home, "work", {
    pathEnv: s.pathEnv,
    env: { SPECRUNE_FAKE_PNPM_LOG: s.log },
  });
  assert.equal(res.status, 1);
  assert.match(res.stderr, /标记不完整/);
  assert.equal(readFileSync(patch, "utf8"), broken, "残块文件不应被改写");
  assert.ok(!existsSync(join(s.home, "specrune")), "残块时不应写中立目录");
  assert.ok(!existsSync(manifestPath(s.home, "work")), "残块时不应登记组合包");
});

test("uninstall 取消组合包登记、擦块、摘链接并清中立目录", () => {
  const s = setup();
  const { bin } = fakeBinary();
  const opts = {
    pathEnv: s.pathEnv,
    env: { SPECRUNE_FAKE_PNPM_LOG: s.log, SPECRUNE_BIN: bin },
  };
  assert.equal(install(s.home, "work", opts).status, 0);
  // 老版本曾在 <中立目录>/bin/ 放二进制副本：手工造出一个，验证卸载会连它一起清掉。
  const bundledAbs = join(s.home, "specrune", ...bundledRel().split("/"));
  mkdirSync(dirname(bundledAbs), { recursive: true });
  writeFileSync(bundledAbs, "legacy");
  assert.ok(existsSync(bundledAbs), "安装后应存在旧版残留");

  // pnpm add 的真实效果：profile 的 node_modules 里两条链接指向中立目录。
  const nm = join(s.home, "profiles", "work", "node_modules");
  mkdirSync(nm, { recursive: true });
  const hostLink = join(nm, "specrune-dsh-host");
  const panelLink = join(nm, "specrune-panel");
  makeDirLink(join(s.home, "specrune"), hostLink);
  makeDirLink(join(s.home, "specrune", "panel"), panelLink);

  // 旧装配残留的受管块 + 用户自己的条目：一起摘干净，块外内容逐字保留。
  const patch = patchPath(s.home, "work");
  const tail = "# 用户自己的条目\n- insert:\n    - id: user\n      name: \"user\"\n      config: {}\n";
  writeFileSync(patch, legacyBlock() + "\n" + tail, "utf8");

  const res = run(["uninstall", "--home", s.home, "--profile", "work"], opts);
  assert.equal(res.status, 0, res.stderr);

  assert.deepEqual(bundlesOf(s.home, "work"), [], "组合包登记应被取消");
  assert.equal(readManifest(s.home, "work").name, "dsh-profile-work", "manifest 其余字段保留");
  const after = readFileSync(patch, "utf8");
  assert.ok(!after.includes(BLOCK_START));
  assert.ok(!after.includes(BLOCK_END));
  assert.doesNotMatch(after, /specrune/);
  assert.ok(after.includes(tail), "块外用户内容应保留");
  assert.equal(pathExists(hostLink), false, "node_modules 里的宿主链接应移除");
  assert.equal(pathExists(panelLink), false, "node_modules 里的面板链接应移除");
  assert.ok(!existsSync(join(s.home, "specrune")), "中立目录应被清掉");
  assert.ok(!existsSync(bundledAbs), "自带二进制应随中立目录一起清掉");
  assert.ok(!existsSync(join(s.home, "specrune", "specrune-install.json")));
  assert.match(res.stdout, /组合包: 已取消登记/);

  const log = readFileSync(s.log, "utf8");
  assert.ok(log.includes("remove"), "应调用 pnpm remove");
  assert.ok(log.includes("specrune-dsh-host"));
  assert.ok(log.includes("specrune-panel"), "uninstall 应同时移除面板包");
});

test("uninstall 遇残块报错且不写盘", () => {
  const s = setup();
  const patch = patchPath(s.home, "work");
  mkdirSync(dirname(patch), { recursive: true });
  const broken = `# 头部\n${BLOCK_START}\n- insert:\n    - id: half\n`;
  writeFileSync(patch, broken, "utf8");
  mkdirSync(join(s.home, "specrune"), { recursive: true });
  writeFileSync(join(s.home, "specrune", "plugin.js"), "// 保留\n", "utf8");

  const res = run(["uninstall", "--home", s.home, "--profile", "work"], {
    pathEnv: s.pathEnv,
    env: { SPECRUNE_FAKE_PNPM_LOG: s.log },
  });
  assert.equal(res.status, 1);
  assert.match(res.stderr, /标记不完整/);
  assert.equal(readFileSync(patch, "utf8"), broken);
  assert.ok(existsSync(join(s.home, "specrune", "plugin.js")), "残块时不应删中立文件");
});

test("pnpm 不在 PATH：给出可执行修复命令并非零退出", () => {
  const s = setup();
  const emptyBin = join(s.root, "empty-bin");
  mkdirSync(emptyBin, { recursive: true });

  // PATH 上既没有 pnpm 也没有 specrune：用 SPECRUNE_BIN 满足 CLI 前置，
  // 否则装到一半先停在「未找到共享 CLI」，测不到 pnpm 诊断。
  const res = install(s.home, "work", {
    pathEnv: emptyBin,
    env: { SPECRUNE_BIN: fakeBinary().bin },
  });
  assert.equal(res.status, 1);
  assert.match(res.stderr, /pnpm 不在 PATH/);
  assert.match(res.stderr, /pnpm add specrune-dsh-host@link:/);
  assert.match(res.stderr, /specrune-panel@link:/);

  // 中立目录与 profile 已就位，只是 link 没完成：状态文件仍应可诊断。
  assert.ok(existsSync(join(s.home, "specrune", "plugin.js")));
  assert.deepEqual(bundlesOf(s.home, "work"), ["specrune-dsh-host"], "组合包登记不依赖 pnpm");
  assert.ok(existsSync(join(s.home, "specrune", "specrune-install.json")));
});

test("pnpm 失败：报退出码与输出，半装状态重跑收敛", () => {
  const s = setup();
  const failBin = join(s.root, "fail-bin");
  makeFailingPnpm(failBin);

  const res = install(s.home, "work", {
    pathEnv: failBin + delimiter + (process.env.PATH || ""),
    env: { SPECRUNE_BIN: fakeBinary().bin },
  });
  assert.equal(res.status, 1);
  assert.match(res.stderr, /pnpm add 失败（退出码 1）/);
  assert.match(res.stderr, /registry down/);

  // 中立目录、profile 与状态文件已经落盘：重跑（pnpm 可用）即收敛。
  assert.ok(existsSync(join(s.home, "specrune", "plugin.js")));
  assert.deepEqual(bundlesOf(s.home, "work"), ["specrune-dsh-host"]);
  const again = install(s.home, "work", {
    pathEnv: s.pathEnv,
    env: { SPECRUNE_FAKE_PNPM_LOG: s.log },
  });
  assert.equal(again.status, 0, again.stderr);
});

test("市场实装（实体目录）跳过 link 并告警", () => {
  const s = setup();
  const installed = join(s.home, "profiles", "work", "node_modules", "specrune-dsh-host");
  mkdirSync(installed, { recursive: true });
  writeFileSync(join(installed, "package.json"), '{"name":"specrune-dsh-host"}\n', "utf8");

  const res = install(s.home, "work", {
    pathEnv: s.pathEnv,
    env: { SPECRUNE_FAKE_PNPM_LOG: s.log },
  });
  assert.equal(res.status, 0, res.stderr);
  assert.match(res.stderr, /市场实装/);
  assert.ok(!existsSync(s.log), "市场实装时不应调用 pnpm add");
});

test("市场实装互斥对面板包同样成立", () => {
  const s = setup();
  const installed = join(s.home, "profiles", "work", "node_modules", "specrune-panel");
  mkdirSync(installed, { recursive: true });
  writeFileSync(join(installed, "package.json"), '{"name":"specrune-panel"}\n', "utf8");

  const res = install(s.home, "work", {
    pathEnv: s.pathEnv,
    env: { SPECRUNE_FAKE_PNPM_LOG: s.log },
  });
  assert.equal(res.status, 0, res.stderr);
  assert.match(res.stderr, /市场实装/);
  assert.match(res.stderr, /specrune-panel/);
  assert.ok(!existsSync(s.log), "面板市场实装时不应调用 pnpm add");
});

// fakeBinary 必须可执行：安装结束时会用它跑 skills。bytes 仍用于校验
// “按原始字节复制”，只是内容换成一个能输出 skills JSON 的假 CLI。
function fakeBinary() {
  const bin = fakeSkillsCli(tempDir("specrune-dsh-bin-"));
  return { bin, bytes: readFileSync(bin) };
}

test("SPECRUNE_BIN 指向的 CLI 被直接使用：不写中立目录 bin/", () => {
  const s = setup();
  const { bin } = fakeBinary();
  const opts = {
    pathEnv: s.pathEnv,
    env: { SPECRUNE_FAKE_PNPM_LOG: s.log, SPECRUNE_BIN: bin },
  };

  const res = install(s.home, "work", opts);
  assert.equal(res.status, 0, res.stderr);
  assert.ok(
    !existsSync(join(s.home, "specrune", "bin")),
    "共享 CLI 由整机提供，中立目录不再存二进制副本",
  );

  const state = readJson(join(s.home, "specrune", "specrune-install.json"));
  assert.equal(state.cli, "global");
  assert.equal(state.cliPath, resolve(bin), "状态文件必须记下真正用到的那份 CLI");
  assert.ok(!state.files.some((file) => file.path === bundledRel()), "状态不应登记二进制");

  // 重复安装必须按同一口径判为「未变」：只剩文本文件。
  const again = install(s.home, "work", opts);
  assert.equal(again.status, 0, again.stderr);
  assert.match(again.stdout, new RegExp(`未变 ${NEUTRAL_RELS.length}`));

  const status = JSON.parse(
    run(["status", "--json", "--home", s.home, "--profile", "work"], opts).stdout,
  );
  assert.equal(status.cli, "global");
  assert.equal(status.cliPath, resolve(bin));
});

test("状态文件损坏：按无状态处理，中立目录仍按模板判未变", () => {
  const s = setup();
  const { bin } = fakeBinary();
  const opts = {
    pathEnv: s.pathEnv,
    env: { SPECRUNE_FAKE_PNPM_LOG: s.log, SPECRUNE_BIN: bin },
  };
  assert.equal(install(s.home, "work", opts).status, 0);
  writeFileSync(join(s.home, "specrune", "specrune-install.json"), "{ not json", "utf8");

  const res = install(s.home, "work", opts);
  assert.equal(res.status, 0, res.stderr);
  assert.match(res.stderr, /不是合法 JSON/);
  // 丢状态不等于「文件被用户改过」：文本按模板重新对齐，状态文件重建。
  assert.match(res.stdout, new RegExp(`未变 ${NEUTRAL_RELS.length}`));
  const state = readJson(join(s.home, "specrune", "specrune-install.json"));
  assert.equal(state.cli, "global", "重跑应重建状态文件并记下 CLI");
});

test("机器上没有任何 CLI 且非交互：安装失败并给出安装命令，不落盘", () => {
  const s = setup();
  const emptyBin = join(s.root, "no-cli-bin");
  mkdirSync(emptyBin, { recursive: true });

  const res = install(s.home, "work", {
    pathEnv: emptyBin,
    env: { SPECRUNE_FAKE_PNPM_LOG: s.log, SPECRUNE_BIN: "" },
  });
  assert.equal(res.status, 1, res.stderr);
  assert.match(res.stderr, /未找到可用的共享 CLI/);
  assert.match(res.stderr, /npm i -g specrune/);
  assert.ok(
    !existsSync(join(s.home, "specrune")),
    "拿不到 CLI 时不能先写一半中立目录",
  );
});

test("SPECRUNE_BIN 指向读不到的文件：告警回显并退到 PATH 上的 CLI", () => {
  const s = setup();
  const missing = join(s.root, "no-such-dir", "specrune");
  const res = install(s.home, "work", {
    pathEnv: s.pathEnv,
    env: { SPECRUNE_FAKE_PNPM_LOG: s.log, SPECRUNE_BIN: missing },
  });
  assert.equal(res.status, 0, res.stderr);
  assert.match(res.stderr, /SPECRUNE_BIN 指向的路径不存在/);
  assert.ok(res.stderr.includes(missing), "告警必须回显用户填的路径");
  assert.ok(!existsSync(join(s.home, "specrune", "bin")));
  const state = readJson(join(s.home, "specrune", "specrune-install.json"));
  assert.equal(state.cliPath, resolve(DEFAULT_CLI), "应退到 PATH 上那份 CLI");
});

test("依赖树里的平台包不再被采用：一律用整机上的共享 CLI", () => {
  const root = tempDir("specrune-dsh-npm-");
  const pkgDir = join(root, "node_modules", "specrune-dsh-host");
  copyPackage(pkgDir);
  provideInstallerCore(pkgDir);

  // 假 npm 布局：父包 specrune 与平台包都是 dsh 包的兄弟依赖。
  mkdirSync(join(root, "node_modules", "specrune"), { recursive: true });
  writeFileSync(
    join(root, "node_modules", "specrune", "package.json"),
    '{"name":"specrune","version":"0.0.0"}\n',
    "utf8",
  );
  const platformPkg = `specrune-${process.platform === "win32" ? "windows" : process.platform}-${process.arch}`;
  const platformBin = join(root, "node_modules", platformPkg, "bin", bundledName());
  const bytes = Buffer.from([0x7f, 0x45, 0x4c, 0x46, 0x00, 0x01]);
  mkdirSync(dirname(platformBin), { recursive: true });
  writeFileSync(platformBin, bytes);
  writeFileSync(
    join(root, "node_modules", platformPkg, "package.json"),
    JSON.stringify({ name: platformPkg, version: "0.0.0" }),
    "utf8",
  );

  const home = join(root, "dsh-home");
  const res = spawnSync(
    process.execPath,
    [join(pkgDir, "bin", "specrune-dsh.mjs"), "install", "--home", home, "--profile", "work"],
    {
      encoding: "utf8",
      env: {
        ...process.env,
        PATH:
          DEFAULT_CLI_DIR +
          delimiter +
          setupBin(root) +
          delimiter +
          (process.env.PATH || ""),
        SPECRUNE_FAKE_PNPM_LOG: join(root, "pnpm.log"),
        SPECRUNE_BIN: "",
        PATHEXT: FIXTURE_PATHEXT,
      },
    },
  );
  // 依赖树里的平台包不再被采用：CLI 一律来自整机（这里是 PATH 上的那份）。
  assert.equal(res.status, 0, res.stderr);
  assert.ok(!existsSync(join(home, "specrune", "bin")), "不再把依赖树里的二进制搬进中立目录");
  assert.deepEqual(readFileSync(platformBin), bytes, "依赖树里的文件必须原样不动");
  const state = readJson(join(home, "specrune", "specrune-install.json"));
  assert.equal(state.cliPath, resolve(DEFAULT_CLI));
});

// setupBin 给上面的 npm 布局用例造一个假 pnpm（避免依赖真实 npm/pnpm 编排）。
function setupBin(root) {
  const binDir = join(root, "fake-bin");
  makeFakePnpm(binDir);
  return binDir;
}

test("--dry-run 打印解析到的 CLI 路径且不写盘", () => {
  const s = setup();
  const { bin } = fakeBinary();
  const res = install(s.home, "work", {
    args: ["--dry-run"],
    pathEnv: s.pathEnv,
    env: { SPECRUNE_FAKE_PNPM_LOG: s.log, SPECRUNE_BIN: bin },
  });
  assert.equal(res.status, 0, res.stderr);
  assert.match(res.stdout, new RegExp(`\\[dry-run\\] specrune CLI: ${escapeRegExp(bin)}`));
  assert.ok(!existsSync(join(s.home, "specrune")), "dry-run 不应创建中立目录");
});

test("--dry-run 只打印计划，不写盘", () => {
  const s = setup();
  const res = install(s.home, "work", {
    args: ["--dry-run"],
    pathEnv: s.pathEnv,
    env: { SPECRUNE_FAKE_PNPM_LOG: s.log },
  });
  assert.equal(res.status, 0, res.stderr);
  assert.match(res.stdout, /\[dry-run\]/);
  assert.match(res.stdout, /\[dry-run\] 组合包: 登记到 .*package\.json/);
  assert.match(res.stdout, /pnpm add specrune-dsh-host@link:/);
  assert.match(res.stdout, /specrune-panel@link:/);
  assert.ok(!existsSync(join(s.home, "specrune")), "dry-run 不应创建中立目录");
  assert.ok(!existsSync(manifestPath(s.home, "work")), "dry-run 不应写 profile manifest");
  assert.ok(!existsSync(patchPath(s.home, "work")), "dry-run 不应写 profile");
  assert.ok(!existsSync(s.log), "dry-run 不应调用 pnpm");
});

test("uninstall --dry-run 只打印取消登记计划，不写盘", () => {
  const s = setup();
  const { bin } = fakeBinary();
  const opts = {
    pathEnv: s.pathEnv,
    env: { SPECRUNE_FAKE_PNPM_LOG: s.log, SPECRUNE_BIN: bin },
  };
  assert.equal(install(s.home, "work", opts).status, 0);

  const manifestBefore = readFileSync(manifestPath(s.home, "work"), "utf8");
  const stateBefore = readFileSync(join(s.home, "specrune", "specrune-install.json"), "utf8");
  const logBefore = readFileSync(s.log, "utf8");

  const res = run(["uninstall", "--home", s.home, "--profile", "work", "--dry-run"], opts);
  assert.equal(res.status, 0, res.stderr);

  // 方向必须与 install 的「将登记」相反：两条断言一正一反，把 deselectBundle 的
  // dry-run 返回值锁在 "planned-removal" 上——改回 "planned" 或删映射键都会红。
  assert.match(res.stdout, /组合包: 将取消登记/);
  assert.doesNotMatch(res.stdout, /组合包: 将登记/);
  assert.match(res.stdout, /\[dry-run\] pnpm remove specrune-dsh-host specrune-panel/);

  // dry-run 不写盘：manifest 逐字未变、登记仍在，中立目录与状态文件都还在。
  assert.equal(readFileSync(manifestPath(s.home, "work"), "utf8"), manifestBefore);
  assert.deepEqual(bundlesOf(s.home, "work"), ["specrune-dsh-host"], "dry-run 不应取消登记");
  assert.equal(
    readFileSync(join(s.home, "specrune", "specrune-install.json"), "utf8"),
    stateBefore,
  );
  assert.ok(existsSync(join(s.home, "specrune")), "dry-run 不应删中立目录");
  assert.equal(readFileSync(s.log, "utf8"), logBefore, "dry-run 不应跑 pnpm remove");
});

test("status --json 报告 home/profile/中立文件/link 与组合包", () => {
  const s = setup();
  const opts = { pathEnv: s.pathEnv, env: { SPECRUNE_FAKE_PNPM_LOG: s.log } };
  assert.equal(install(s.home, "work", opts).status, 0);

  const res = run(["status", "--json", "--home", s.home, "--profile", "work"], opts);
  assert.equal(res.status, 0, res.stderr);
  const payload = JSON.parse(res.stdout);
  assert.equal(payload.scope, "global");
  assert.equal(payload.home, resolve(s.home));
  assert.equal(payload.profile, "work");
  assert.equal(payload.neutralDir, join(s.home, "specrune"));
  assert.equal(payload.profileManifestPath, manifestPath(s.home, "work"));
  assert.equal(payload.installed, true);
  assert.equal(payload.protocol, 1);
  assert.equal(payload.managedBlock, "absent");
  assert.deepEqual(payload.bundle, { selected: true, staleBlock: false });
  assert.deepEqual(payload.links, { host: "missing", panel: "missing" });
  assert.deepEqual(payload.files.map((f) => f.path).sort(), [...NEUTRAL_RELS].sort());
  assert.ok(payload.files.every((f) => f.state === "ok"), JSON.stringify(payload.files));

  // 人类可读输出点明组合包形态。
  const human = run(["status", "--home", s.home, "--profile", "work"], opts);
  assert.equal(human.status, 0, human.stderr);
  assert.match(human.stdout, /组合包: 已登记/);
});

test("status 报告旧装配残留：selected 仍为真，但 staleBlock 为真", () => {
  const s = setup();
  const opts = { pathEnv: s.pathEnv, env: { SPECRUNE_FAKE_PNPM_LOG: s.log } };
  assert.equal(install(s.home, "work", opts).status, 0);

  // 手工把旧受管块写回 profile patch：bundle 已登记、块还在——正是迁移前的
  // 中间态，status 必须能分辨（否则面板显示 10 条也没人知道为什么）。
  writeFileSync(patchPath(s.home, "work"), legacyBlock(), "utf8");
  const payload = JSON.parse(
    run(["status", "--json", "--home", s.home, "--profile", "work"], opts).stdout,
  );
  assert.equal(payload.managedBlock, "complete");
  assert.deepEqual(payload.bundle, { selected: true, staleBlock: true });

  const human = run(["status", "--home", s.home, "--profile", "work"], opts);
  assert.match(human.stdout, /组合包: 已登记（profile patch 仍残留受管块/);
});

test("status 在未登记组合包时给出迁移提示", () => {
  const s = setup();
  // 只装中立目录、不登记：模拟旧版安装器装出来的 profile。
  const opts = { pathEnv: s.pathEnv, env: { SPECRUNE_FAKE_PNPM_LOG: s.log } };
  assert.equal(install(s.home, "work", opts).status, 0);
  const manifest = readManifest(s.home, "work");
  delete manifest.dsh;
  writeFileSync(manifestPath(s.home, "work"), `${JSON.stringify(manifest, null, 2)}\n`, "utf8");

  const human = run(["status", "--home", s.home, "--profile", "work"], opts);
  assert.equal(human.status, 0, human.stderr);
  assert.match(human.stdout, /组合包: 未登记（重跑 specrune-dsh install 迁移为组合包）/);
  const payload = JSON.parse(
    run(["status", "--json", "--home", s.home, "--profile", "work"], opts).stdout,
  );
  assert.equal(payload.bundle.selected, false);
});

test("status 区分 linked / broken / market", () => {
  const s = setup();
  const opts = { pathEnv: s.pathEnv, env: { SPECRUNE_FAKE_PNPM_LOG: s.log } };
  assert.equal(install(s.home, "work", opts).status, 0);

  const nm = join(s.home, "profiles", "work", "node_modules");
  const hostLink = join(nm, "specrune-dsh-host");
  const panelLink = join(nm, "specrune-panel");
  mkdirSync(nm, { recursive: true });
  makeDirLink(join(s.home, "specrune"), hostLink);
  makeDirLink(join(s.home, "specrune", "panel"), panelLink);
  const statusJson = () =>
    JSON.parse(run(["status", "--json", "--home", s.home, "--profile", "work"], opts).stdout);

  assert.deepEqual(statusJson().links, { host: "linked", panel: "linked" });

  // 中立目录被删，链接还在：必须报 broken，而不是把断链当健康。
  rmSync(join(s.home, "specrune"), { recursive: true, force: true });
  assert.deepEqual(statusJson().links, { host: "broken", panel: "broken" });

  // 实体目录（市场实装形态）：不能报 linked，否则 install 会拿 link 覆盖它。
  rmSync(hostLink, { recursive: true, force: true });
  mkdirSync(hostLink, { recursive: true });
  assert.deepEqual(statusJson().links, { host: "market", panel: "broken" });
});

test("中立文件被改：默认保留并在 status 中可见，--force 才覆盖", () => {
  const s = setup();
  const opts = { pathEnv: s.pathEnv, env: { SPECRUNE_FAKE_PNPM_LOG: s.log } };
  assert.equal(install(s.home, "work", opts).status, 0);

  const plugin = join(s.home, "specrune", "plugin.js");
  const userEdit = "// 用户改过\n";
  writeFileSync(plugin, userEdit, "utf8");

  const kept = install(s.home, "work", opts);
  assert.equal(kept.status, 0, kept.stderr);
  assert.match(kept.stdout, /个文件未更新/);
  assert.match(kept.stdout, /加 --force 更新/);
  assert.equal(readFileSync(plugin, "utf8"), userEdit);

  const payload = JSON.parse(
    run(["status", "--json", "--home", s.home, "--profile", "work"], opts).stdout,
  );
  const entry = payload.files.find((f) => f.path === "plugin.js");
  assert.ok(entry, "被跳过的文件也必须出现在 status 里");
  assert.equal(entry.state, "modified");

  const forced = install(s.home, "work", { ...opts, args: ["--force"] });
  assert.equal(forced.status, 0, forced.stderr);
  assert.equal(readFileSync(plugin, "utf8"), readFileSync(join(PKG_ROOT, "plugin.js"), "utf8"));
});

test("状态文件里的越界路径被忽略，status 不读中立目录之外", () => {
  const s = setup();
  const opts = { pathEnv: s.pathEnv, env: { SPECRUNE_FAKE_PNPM_LOG: s.log } };
  assert.equal(install(s.home, "work", opts).status, 0);

  const statePath = join(s.home, "specrune", "specrune-install.json");
  const state = readJson(statePath);
  state.files.push({ path: "../../escape.txt", sha256: "x" });
  writeFileSync(statePath, `${JSON.stringify(state, null, 2)}\n`, "utf8");

  const res = run(["status", "--json", "--home", s.home, "--profile", "work"], opts);
  assert.equal(res.status, 0, res.stderr);
  assert.match(res.stderr, /越界条目/);
  assert.ok(!JSON.parse(res.stdout).files.some((f) => f.path.includes("..")));
});

test("uninstall 不受状态文件越界条目或损坏影响：整目录照常清场", () => {
  // 状态文件在仓库外、可被手工改。DSH 的卸载语义是清场，不能因为一条越界
  // 条目或坏 JSON 留下半截安装；旧安装器根本不读这份状态。
  const s = setup();
  const opts = { pathEnv: s.pathEnv, env: { SPECRUNE_FAKE_PNPM_LOG: s.log } };
  assert.equal(install(s.home, "work", opts).status, 0);

  const statePath = join(s.home, "specrune", "specrune-install.json");
  const state = readJson(statePath);
  state.files.push({ path: "../../escape.txt", sha256: "x" });
  writeFileSync(statePath, `${JSON.stringify(state, null, 2)}\n`, "utf8");

  const res = run(["uninstall", "--home", s.home, "--profile", "work"], opts);
  assert.equal(res.status, 0, res.stderr);
  assert.ok(!existsSync(join(s.home, "specrune")), "中立目录应被清掉");

  const s2 = setup();
  assert.equal(install(s2.home, "work", { pathEnv: s2.pathEnv, env: { SPECRUNE_FAKE_PNPM_LOG: s2.log } }).status, 0);
  writeFileSync(join(s2.home, "specrune", "specrune-install.json"), "{ broken", "utf8");
  const res2 = run(["uninstall", "--home", s2.home, "--profile", "work"], {
    pathEnv: s2.pathEnv,
    env: { SPECRUNE_FAKE_PNPM_LOG: s2.log },
  });
  assert.equal(res2.status, 0, res2.stderr);
  assert.ok(!existsSync(join(s2.home, "specrune")), "坏状态也不能阻断清场");
  assert.doesNotMatch(res2.stderr, /不是合法 JSON|按无状态处理/, "整目录清场时状态告警没有意义");
});

test("uninstall 遇坏 profile manifest：告警后照常摘块、清中立目录", () => {
  // profile manifest 是混合所有权文件，可能被手工改坏。卸载不该因为读不了
  // 它就半途而废：取消登记失败只告警，遗留块与中立目录照常清理，否则用户
  // 得先修好 manifest 才能卸载。
  const s = setup();
  const opts = { pathEnv: s.pathEnv, env: { SPECRUNE_FAKE_PNPM_LOG: s.log } };
  assert.equal(install(s.home, "work", opts).status, 0);

  const manifest = manifestPath(s.home, "work");
  const broken = '{ "name": "dsh-profile-work", ';
  writeFileSync(manifest, broken, "utf8");
  writeFileSync(patchPath(s.home, "work"), legacyBlock(), "utf8");

  const res = run(["uninstall", "--home", s.home, "--profile", "work"], opts);
  assert.equal(res.status, 0, res.stderr);
  assert.match(res.stderr, /不是合法 JSON/);
  assert.match(res.stdout, /组合包: 未取消（manifest 读写失败）/);
  assert.equal(readFileSync(manifest, "utf8"), broken, "坏 manifest 应原样保留");
  assert.doesNotMatch(readFileSync(patchPath(s.home, "work"), "utf8"), /specrune/);
  assert.ok(!existsSync(join(s.home, "specrune")), "中立目录仍应被清掉");
});

test("环境变量提供 home/profile，非法 profile 回退 desktop 并告警", () => {
  const s = setup();
  const opts = {
    pathEnv: s.pathEnv,
    env: {
      SPECRUNE_FAKE_PNPM_LOG: s.log,
      DSH_HOME: s.home,
      DSH_PROFILE: "envprofile",
    },
  };
  assert.equal(run(["install"], opts).status, 0);
  const state = readJson(join(s.home, "specrune", "specrune-install.json"));
  assert.equal(state.home, resolve(s.home));
  assert.equal(state.profile, "envprofile");

  const bad = install(s.home, "bad/name", opts);
  assert.equal(bad.status, 0, bad.stderr);
  assert.match(bad.stderr, /已回退 desktop/);
  assert.equal(readJson(join(s.home, "specrune", "specrune-install.json")).profile, "desktop");
});

test("profile 名校验对齐 Go：首字符与保留名", () => {
  // 通过安装器行为验证：非法名一律落 desktop。
  const s = setup();
  for (const name of ["_hidden", "con", "NUL", "a".repeat(65)]) {
    const res = install(s.home, name, {
      pathEnv: s.pathEnv,
      env: { SPECRUNE_FAKE_PNPM_LOG: s.log },
    });
    assert.equal(res.status, 0, res.stderr);
    assert.match(res.stderr, /已回退 desktop/);
  }
  const ok = install(s.home, "Team_1-ok", {
    pathEnv: s.pathEnv,
    env: { SPECRUNE_FAKE_PNPM_LOG: s.log },
  });
  assert.equal(ok.status, 0, ok.stderr);
  assert.doesNotMatch(ok.stderr, /已回退/);
});

test("--scope project 自动纠正为 global，skills 调用带 --skills-dir", () => {
  const s = setup();
  const log = join(s.root, "cli.log");
  const cli = fakeSkillsCli(s.root);
  const res = install(s.home, "work", {
    args: ["--scope", "project"],
    pathEnv: s.pathEnv,
    env: {
      SPECRUNE_FAKE_PNPM_LOG: s.log,
      SPECRUNE_BIN: cli,
      SPECRUNE_FAKE_CLI_LOG: log,
    },
  });
  assert.equal(res.status, 0, res.stderr);
  assert.match(res.stderr, /已按 global 安装/);

  const call = cliCalls(log).find((args) => args[0] === "skills" && args[1] === "install");
  assert.deepEqual(call, [
    "skills",
    "install",
    "--adapter",
    "dsh",
    "--scope",
    "global",
    "--skills-dir",
    join(resolve(s.home), "skills"),
    "--json",
  ]);

  const state = readJson(join(s.home, "specrune", "specrune-install.json"));
  assert.equal(state.skills.scope, "global");
  assert.equal(state.skills.extraRoots[0].root, join(resolve(s.home), "skills"));
  assert.equal(state.cli, "global");

  const status = JSON.parse(
    run(["status", "--json", "--home", s.home, "--profile", "work"], {
      pathEnv: s.pathEnv,
      env: { SPECRUNE_FAKE_PNPM_LOG: s.log, SPECRUNE_BIN: cli, SPECRUNE_FAKE_CLI_LOG: log },
    }).stdout,
  );
  assert.equal(status.skills.source, "cli");
  assert.equal(status.skills.scope, "global");
  assert.equal(status.otherScope.supported, false);
  assert.equal(status.cli, "global");
});

test("旧状态缺 skills 字段时 status 显示 unknown", () => {
  const s = setup();
  const opts = { pathEnv: s.pathEnv, env: { SPECRUNE_FAKE_PNPM_LOG: s.log } };
  assert.equal(install(s.home, "work", opts).status, 0);

  const statePath = join(s.home, "specrune", "specrune-install.json");
  const state = readJson(statePath);
  delete state.skills;
  delete state.cli;
  writeFileSync(statePath, `${JSON.stringify(state, null, 2)}\n`, "utf8");

  const res = run(["status", "--json", "--home", s.home, "--profile", "work"], {
    pathEnv: s.pathEnv,
    env: { SPECRUNE_FAKE_PNPM_LOG: s.log, SPECRUNE_BIN: join(s.root, "no-such-cli") },
  });
  assert.equal(res.status, 0, res.stderr);
  const payload = JSON.parse(res.stdout);
  assert.equal(payload.skills.source, "unknown");
  assert.equal(payload.skills.scope, "unknown");
  assert.equal(payload.cli, "unknown");
});

test("skills 失败时安装退出非 0 并给出重跑命令", () => {
  const s = setup();
  const log = join(s.root, "cli.log");
  const cli = fakeSkillsCli(s.root);
  const res = install(s.home, "work", {
    pathEnv: s.pathEnv,
    env: {
      SPECRUNE_FAKE_PNPM_LOG: s.log,
      SPECRUNE_BIN: cli,
      SPECRUNE_FAKE_CLI_LOG: log,
      SPECRUNE_FAKE_CLI_EXIT: "1",
    },
  });
  assert.equal(res.status, 1, res.stderr);
  assert.match(res.stderr, /技能安装失败/);
  assert.match(res.stderr, /重跑: specrune skills install/);
  assert.match(res.stderr, /安装未完成/);
  assert.ok(existsSync(join(s.home, "specrune", "plugin.js")));
  const state = readJson(join(s.home, "specrune", "specrune-install.json"));
  assert.equal("skills" in state, false);
});

test("skills 失败的重跑命令给含空格的路径加引号", () => {
  const s = setup();
  const spacedHome = join(s.root, "my dsh home");
  const log = join(s.root, "cli.log");
  const cli = fakeSkillsCli(s.root);
  const res = install(spacedHome, "work", {
    pathEnv: s.pathEnv,
    env: {
      SPECRUNE_FAKE_PNPM_LOG: s.log,
      SPECRUNE_BIN: cli,
      SPECRUNE_FAKE_CLI_LOG: log,
      SPECRUNE_FAKE_CLI_EXIT: "1",
    },
  });
  assert.equal(res.status, 1, res.stderr);
  assert.ok(
    res.stderr.includes(`--skills-dir "${join(resolve(spacedHome), "skills")}"`),
    `重跑命令必须给含空格的路径加引号：${res.stderr}`,
  );
});

test("uninstall 调 skills remove，带 --skills-dir", () => {
  const s = setup();
  const log = join(s.root, "cli.log");
  const cli = fakeSkillsCli(s.root);
  const env = {
    SPECRUNE_FAKE_PNPM_LOG: s.log,
    SPECRUNE_BIN: cli,
    SPECRUNE_FAKE_CLI_LOG: log,
  };
  assert.equal(install(s.home, "work", { pathEnv: s.pathEnv, env }).status, 0);

  const un = run(["uninstall", "--home", s.home, "--profile", "work"], {
    pathEnv: s.pathEnv,
    env,
  });
  assert.equal(un.status, 0, un.stderr);
  const removeCall = cliCalls(log).find((args) => args[0] === "skills" && args[1] === "remove");
  assert.deepEqual(removeCall, [
    "skills",
    "remove",
    "--adapter",
    "dsh",
    "--scope",
    "global",
    "--skills-dir",
    join(resolve(s.home), "skills"),
    "--json",
  ]);
});

test("用法错误退出码为 2", () => {
  assert.equal(run(["bogus"]).status, 2);
  assert.equal(run(["install", "--home"]).status, 2);
  assert.equal(run(["status", "--dry-run"]).status, 2);
  assert.equal(run(["uninstall", "--json"]).status, 2);
  assert.equal(run(["install", "-g", "--scope", "global"]).status, 2);
});

test("-g 等价 --scope global，且 --developer 不参与 DSH 安装", () => {
  const s = setup();
  const res = run(["install", "-g", "--developer", "Ada", "--home", s.home, "--profile", "work"], {
    pathEnv: s.pathEnv,
    env: { SPECRUNE_FAKE_PNPM_LOG: s.log },
  });
  assert.equal(res.status, 0, res.stderr);
  const state = readJson(join(s.home, "specrune", "specrune-install.json"));
  assert.equal(state.scope, undefined);
  assert.equal(state.profile, "work");
});

test("templateFiles 与中立文件清单一致", () => {
  // 显式传空：本用例钉的是「无自带二进制」时的完整清单，不随本机依赖布局漂移。
  const files = templateFiles("");
  assert.deepEqual(
    files.map((f) => f.rel),
    [...NEUTRAL_RELS].sort(),
  );
  for (const rel of [
    "cordis.patch.yml",
    "plugin.js",
    "locate.js",
    "panel_follow.js",
    "locale/en.json",
    "locale/zh.json",
    "agents/specrune-check.md",
    "agents/specrune-implement.md",
    "agents/specrune-research.md",
    "skills/specrune-goal/SKILL.md",
    "panel/package.json",
    "panel/lib/client.js",
    "panel/lib/index.js",
    "panel/locale/en.json",
    "panel/locale/zh.json",
  ]) {
    const file = files.find((f) => f.rel === rel);
    assert.equal(file.content, readFileSync(join(PKG_ROOT, ...rel.split("/")), "utf8"));
  }
  const manifest = JSON.parse(files.find((f) => f.rel === "package.json").content);
  assert.equal(manifest.name, "specrune-dsh-host");
  assert.deepEqual(manifest.dsh, { bundle: { patch: "./cordis.patch.yml" } });
});

test("包内缺 installer-core 时提示重装插件，而不是抛裸模块错误", () => {
  const root = tempDir("specrune-dsh-broken-pkg-");
  // 不补 lib/installer-core.mjs：模拟被裁掉文件的破损插件包。
  const pkgDir = copyPackage(join(root, "node_modules", "specrune-dsh-host"));
  const res = spawnSync(process.execPath, [join(pkgDir, "bin", "specrune-dsh.mjs"), "status"], {
    encoding: "utf8",
    cwd: root,
    env: { ...process.env, HOME: root, USERPROFILE: root, SPECRUNE_BIN: "" },
  });
  assert.equal(res.status, 1);
  assert.match(res.stderr, /插件包不完整/);
  assert.match(res.stderr, /请重新安装本插件/);
  // 包名必须钉在指南那句话里。只断言「stderr 含包名」是空转：`\n原始错误: Cannot find
  // module '<tmp>/node_modules/specrune-dsh-host/lib/...'` 自带包名，指南写错也照样绿。
  assert.match(
    res.stderr,
    /请重新安装本插件（npm i -g specrune-dsh-host）/,
    "重装指引里的包名必须是本插件",
  );
});

// 插件技能的发现链接
//
// 宿主只扫自己的发现根（<home>/skills 等），中立目录不在其中。没有这条链接，
// 插件自带的技能完全不可达：它没有斜杠命令兜底，模型也看不到 description。

/** 本安装器为插件技能建的发现链接应指向中立目录。 */
const pluginSkillLink = (home, name = "specrune-goal") => join(home, "skills", name);

test("install 为插件技能建发现链接，指向中立目录", () => {
  const s = setup();
  const { bin } = fakeBinary();
  const res = install(s.home, "work", {
    pathEnv: s.pathEnv,
    env: { SPECRUNE_FAKE_PNPM_LOG: s.log, SPECRUNE_BIN: bin },
  });
  assert.equal(res.status, 0, res.stderr);

  const link = pluginSkillLink(s.home);
  assert.ok(lstatSync(link).isSymbolicLink(), "应为链接而不是副本");
  // 跨平台的共同契约是「指到哪里」。写法本身随平台变：POSIX 建的是相对符号链接
  // （真源可随中立目录整体搬迁），Windows 上普通账户只能建 junction，而 junction
  // 的目标必须是绝对路径——所以 readlink 的字面量不能当契约。
  assert.equal(
    linkTarget(link),
    join(s.home, "specrune", "skills", "specrune-goal"),
    "链接应指到中立目录",
  );
  if (process.platform === "win32") {
    assert.ok(isAbsolute(readlinkSync(link)), "junction 的目标必须是绝对路径");
  } else {
    assert.equal(
      readlinkSync(link),
      "../specrune/skills/specrune-goal",
      "POSIX 用相对写法：真源仍在中立目录",
    );
  }
  assert.ok(existsSync(join(link, "SKILL.md")), "通过链接应能读到正文");
});

test("重复 install 不改链接", () => {
  const s = setup();
  const { bin } = fakeBinary();
  const opts = {
    pathEnv: s.pathEnv,
    env: { SPECRUNE_FAKE_PNPM_LOG: s.log, SPECRUNE_BIN: bin },
  };
  assert.equal(install(s.home, "work", opts).status, 0);
  const link = pluginSkillLink(s.home);
  const first = readlinkSync(link);

  const again = install(s.home, "work", opts);
  assert.equal(again.status, 0, again.stderr);
  assert.equal(readlinkSync(link), first);
});

test("用户自己的同名条目不被覆盖：真目录与外来链接都保留并告警", () => {
  const s = setup();
  const { bin } = fakeBinary();
  const opts = {
    pathEnv: s.pathEnv,
    env: { SPECRUNE_FAKE_PNPM_LOG: s.log, SPECRUNE_BIN: bin },
  };
  // 预置冲突：<home>/skills/specrune-goal 是用户自己的真目录。
  // 必须赶在 install 之前建，否则 linkPluginSkills 建完链接就走不到冲突分支。
  const link = pluginSkillLink(s.home);
  mkdirSync(link, { recursive: true });
  const userBody = "---\nname: my-own\ndescription: user's own\n---\n# mine\n";
  writeFileSync(join(link, "SKILL.md"), userBody, "utf8");

  const res = install(s.home, "work", opts);
  assert.equal(res.status, 0, res.stderr);
  assert.ok(lstatSync(link).isDirectory(), "用户目录应保留");
  assert.ok(!lstatSync(link).isSymbolicLink(), "不得替换成链接");
  assert.equal(readFileSync(join(link, "SKILL.md"), "utf8"), userBody, "用户内容不得改写");
  assert.ok(
    (res.stdout + res.stderr).includes(link),
    "应告警点明该路径被保留、插件版不会被发现",
  );

  // 外来符号链接（指向别处）同样不动
  rmSync(link, { recursive: true, force: true });
  const elsewhere = join(s.root, "elsewhere");
  mkdirSync(elsewhere, { recursive: true });
  makeDirLink(elsewhere, link);
  const res2 = install(s.home, "work", opts);
  assert.equal(res2.status, 0, res2.stderr);
  assert.equal(linkTarget(link), elsewhere, "外来链接应保留原目标");
});

test("uninstall 摘掉发现链接，不留悬空链接", () => {
  const s = setup();
  const { bin } = fakeBinary();
  const opts = {
    pathEnv: s.pathEnv,
    env: { SPECRUNE_FAKE_PNPM_LOG: s.log, SPECRUNE_BIN: bin },
  };
  assert.equal(install(s.home, "work", opts).status, 0);
  const link = pluginSkillLink(s.home);
  assert.ok(existsSync(join(link, "SKILL.md")));

  const res = run(["uninstall", "--home", s.home, "--profile", "work"], opts);
  assert.equal(res.status, 0, res.stderr);

  // 链接本身不能留：中立目录已被清掉，留下的就是悬空链接。
  let still = true;
  try {
    lstatSync(link);
  } catch {
    still = false;
  }
  assert.equal(still, false, "发现链接应随卸载摘掉");
});

test("绝对目标的链接（Windows junction 形态）认作本安装器的链接", () => {
  const s = setup();
  const { bin } = fakeBinary();
  const opts = {
    pathEnv: s.pathEnv,
    env: { SPECRUNE_FAKE_PNPM_LOG: s.log, SPECRUNE_BIN: bin },
  };
  assert.equal(install(s.home, "work", opts).status, 0);

  // 普通 Windows 用户建符号链接会 EPERM，安装器回退成 junction，readlink 给的
  // 是绝对路径。归属判定必须认这种形态，否则重装误报「不是本安装器的链接」、
  // 卸载漏摘——删完中立目录就留悬空 junction。POSIX 上绝对目标同形，可测。
  const link = pluginSkillLink(s.home);
  const source = join(s.home, "specrune", "skills", "specrune-goal");
  rmSync(link, { force: true });
  makeDirLink(source, link);
  // 用绝对目标重建：Windows 上 junction 只接受绝对目标，POSIX 上绝对目标同形，
  // 同一个夹具两个平台都能表达「目标写成绝对路径」这一形态。
  const absoluteLink = lstatSync(link).isSymbolicLink();
  assert.ok(absoluteLink, "夹具应为链接");
  assert.ok(isAbsolute(readlinkSync(link)), "夹具目标必须是绝对路径");

  const again = install(s.home, "work", opts);
  assert.equal(again.status, 0, again.stderr);
  assert.ok(
    !(again.stdout + again.stderr).includes("不是本安装器的链接"),
    "绝对目标应认作本安装器的链接",
  );
  assert.equal(linkTarget(link), source, "重装不该改写已有链接");

  const res = run(["uninstall", "--home", s.home, "--profile", "work"], opts);
  assert.equal(res.status, 0, res.stderr);
  let still = true;
  try {
    lstatSync(link);
  } catch {
    still = false;
  }
  assert.equal(still, false, "卸载应摘掉绝对目标的链接");
});

test("链接判定忽略分隔符与大小写差异（平台的路径归一语义）", () => {
  // win32 的 relative() 产出 `..\specrune\skills`，junction 的 readlink 给绝对
  // 路径。判定若拿相对字符串直比会恒不相等——卸载漏摘、重装误报都从这来。
  // 这里断言归一的不变量而非字面量：函数在 win32 上还会整串小写，写死输出
  // 必然只有一个平台过得去。
  assert.equal(
    normalizeLinkPath("..\\specrune\\skills"),
    normalizeLinkPath("../specrune/skills"),
    "两种分隔符写法应归一到同一个结果",
  );
  assert.equal(
    normalizeLinkPath("C:\\u\\.dsh\\specrune\\skills"),
    normalizeLinkPath("C:/u/.dsh/specrune/skills"),
    "绝对路径同样只看分隔符差异",
  );
  // 大小写是平台语义的一部分：win32 的文件名不区分大小写，归一后必须相等，
  // 否则同一目录的两种写法会互相认不出来；POSIX 上相等反而会把两个不同目录
  // 混成一个，宁可漏摘也不能误删。
  if (process.platform === "win32") {
    assert.equal(
      normalizeLinkPath("C:\\Users\\U\\Skills"),
      normalizeLinkPath("c:\\users\\u\\skills"),
      "win32 上大小写不同的同一个路径应归一相等",
    );
  } else {
    assert.notEqual(
      normalizeLinkPath("/home/U/Skills"),
      normalizeLinkPath("/home/u/skills"),
      "POSIX 路径区分大小写，归一不得抹平",
    );
  }
});

test("建链失败：告警点名路径与源，安装仍退 0", () => {
  const s = setup();
  const { bin } = fakeBinary();
  const opts = {
    pathEnv: s.pathEnv,
    env: { SPECRUNE_FAKE_PNPM_LOG: s.log, SPECRUNE_BIN: bin },
  };
  // 把 <home>/skills 占成普通文件：安装器建链前要 mkdir 这个父目录，必抛 EEXIST，
  // 两级建链都失败。用 chmod 制造 EACCES 在 Windows 上不可行——chmod 不改 ACL，
  // junction 照样建得出来，用例会变成假绿；文件占位与权限无关，两平台同一条路径。
  mkdirSync(s.home, { recursive: true });
  writeFileSync(join(s.home, "skills"), "占位：不是目录\n", "utf8");

  const res = install(s.home, "work", opts);
  assert.equal(res.status, 0, "建链失败不应让安装失败");
  const out = res.stdout + res.stderr;
  assert.ok(out.includes("建发现链接失败"), "应告警说明建链失败");
  assert.ok(out.includes(pluginSkillLink(s.home)), "告警应点名目标路径");
  assert.ok(out.includes(join("specrune", "skills", "specrune-goal")), "告警应给出可手动指向的源");
});

test("升级删掉技能：悬空链接被清掉并告警", () => {
  const s = setup();
  const { bin } = fakeBinary();
  const opts = {
    pathEnv: s.pathEnv,
    env: { SPECRUNE_FAKE_PNPM_LOG: s.log, SPECRUNE_BIN: bin },
  };
  assert.equal(install(s.home, "work", opts).status, 0);

  // 模拟「上一版装过、这一版包源里没了」：链接仍在，目标目录已不存在。
  // 不能靠删真技能目录——install 会把落盘文件补回来。
  const gone = join(s.home, "skills", "specrune-gone");
  mkdirSync(dirname(gone), { recursive: true });
  makeDirLink(join("..", "specrune", "skills", "specrune-gone"), gone);

  const res = install(s.home, "work", opts);
  assert.equal(res.status, 0, res.stderr);

  let still = true;
  try {
    lstatSync(gone);
  } catch {
    still = false;
  }
  assert.equal(still, false, "指向已删技能的链接应被清掉");
  assert.ok((res.stdout + res.stderr).includes("悬空链接"), "清理应有告警");
});

test("清理悬空链接只碰本安装器的：CLI 与用户的悬空链接保留", () => {
  const s = setup();
  const { bin } = fakeBinary();
  const opts = {
    pathEnv: s.pathEnv,
    env: { SPECRUNE_FAKE_PNPM_LOG: s.log, SPECRUNE_BIN: bin },
  };
  assert.equal(install(s.home, "work", opts).status, 0);

  // 三条悬空链接：本安装器的（应清）、CLI 形态的（指向 .agents/skills）、用户的
  // （指向别处）。清理只按「目标落在本中立目录」认领，另外两条不能动——删用户
  // 的东西比留一条悬空链接重得多。
  const skills = join(s.home, "skills");
  const ours = join(skills, "specrune-gone");
  const cli = join(skills, "cli-gone");
  const user = join(skills, "user-gone");
  makeDirLink(join("..", "specrune", "skills", "specrune-gone"), ours);
  makeDirLink(join(s.home, ".agents", "skills", "cli-gone"), cli);
  makeDirLink(join(s.root, "user-elsewhere"), user);

  const res = install(s.home, "work", opts);
  assert.equal(res.status, 0, res.stderr);
  const stillThere = (path) => {
    try {
      lstatSync(path);
      return true;
    } catch {
      return false;
    }
  };
  assert.equal(stillThere(ours), false, "本安装器的悬空链接应清掉");
  assert.equal(stillThere(cli), true, "CLI 技能的悬空链接不归本安装器管");
  assert.equal(stillThere(user), true, "用户的悬空链接不得删除");

  const out = res.stdout + res.stderr;
  assert.ok(out.includes(ours), "告警应点名被清的链接");
  assert.ok(!out.includes(cli) && !out.includes(user), "告警不应列出没清的链接");
});

test("dry-run 不把「包源仍带、只是还没落盘」的技能报成待清理", () => {
  const s = setup();
  const { bin } = fakeBinary();
  const opts = {
    pathEnv: s.pathEnv,
    env: { SPECRUNE_FAKE_PNPM_LOG: s.log, SPECRUNE_BIN: bin },
  };
  assert.equal(install(s.home, "work", opts).status, 0);

  // 删掉整个中立目录：链接立刻悬空，但包源仍带这个技能——真实 install 会把
  // 目标补回来，所以这不是「技能已删」，dry-run 不该报待清理。
  rmSync(join(s.home, "specrune"), { recursive: true, force: true });
  const res = run(["install", "--home", s.home, "--profile", "work", "--dry-run"], opts);
  assert.equal(res.status, 0, res.stderr);
  assert.ok(
    !(res.stdout + res.stderr).includes("悬空链接"),
    "包源仍带的技能不应报成悬空待清理",
  );
});

test("uninstall 只摘本安装器的链接，CLI 与用户的链接保留", () => {
  const s = setup();
  const { bin } = fakeBinary();
  const opts = {
    pathEnv: s.pathEnv,
    env: { SPECRUNE_FAKE_PNPM_LOG: s.log, SPECRUNE_BIN: bin },
  };
  assert.equal(install(s.home, "work", opts).status, 0);

  // 两种「不是本安装器的」链接：CLI 技能（指向 .agents/skills）与用户自建。
  // 没有归属判定的话，卸载会把它们一起删掉——那是删用户的东西。
  const skillsDir = join(s.home, "skills");
  const cliLink = join(skillsDir, "specrune-next");
  const userLink = join(skillsDir, "user-own");
  makeDirLink(join("..", "..", ".agents", "skills", "specrune-next"), cliLink);
  makeDirLink(join(s.root, "elsewhere"), userLink);

  const res = run(["uninstall", "--home", s.home, "--profile", "work"], opts);
  assert.equal(res.status, 0, res.stderr);

  assert.equal(
    linkTarget(cliLink),
    join(s.root, ".agents", "skills", "specrune-next"),
    "CLI 链接应保留",
  );
  assert.equal(linkTarget(userLink), join(s.root, "elsewhere"), "用户链接应保留");
});

test("dry-run 打印链接计划（目标与相对指向），且不写盘", () => {
  const s = setup();
  const { bin } = fakeBinary();
  const res = run(["install", "--home", s.home, "--profile", "work", "--dry-run"], {
    pathEnv: s.pathEnv,
    env: { SPECRUNE_FAKE_PNPM_LOG: s.log, SPECRUNE_BIN: bin },
  });
  assert.equal(res.status, 0, res.stderr);
  const out = res.stdout + res.stderr;
  assert.ok(out.includes("技能发现链接"), "dry-run 应打印链接计划");
  // 相对指向由 relative() 产出，分隔符跟本机走；期望值必须同样用 join 拼，
  // 否则写死正斜杠就只在 POSIX 上成立。
  assert.ok(
    out.includes(
      `${pluginSkillLink(s.home)} -> ${join("..", "specrune", "skills", "specrune-goal")}`,
    ),
    "计划应同时给出落点与相对指向",
  );
  assert.equal(existsSync(join(s.home, "skills")), false, "dry-run 不得写盘");
});

test("<home>/skills 是普通文件时：安装不崩，且不刷「读不了」告警", () => {
  const s = setup();
  const { bin } = fakeBinary();
  const opts = {
    pathEnv: s.pathEnv,
    env: { SPECRUNE_FAKE_PNPM_LOG: s.log, SPECRUNE_BIN: bin },
  };
  // ENOTDIR：路径根本不是目录，里面不可能有链接条目——清理面为空不是异常。
  mkdirSync(s.home, { recursive: true });
  writeFileSync(join(s.home, "skills"), "not a directory\n", "utf8");

  const res = install(s.home, "work", opts);
  const out = res.stdout + res.stderr;
  assert.ok(!out.includes("读不了"), "ENOTDIR 不应刷告警");
  assert.ok(out.includes("建发现链接失败"), "技能确实没建上，要说出来");
});

test("<home>/skills 读不了时：卸载告警，不静默跳过", () => {
  const s = setup();
  const { bin } = fakeBinary();
  const opts = {
    pathEnv: s.pathEnv,
    env: { SPECRUNE_FAKE_PNPM_LOG: s.log, SPECRUNE_BIN: bin },
  };
  assert.equal(install(s.home, "work", opts).status, 0);

  const skillsDir = join(s.home, "skills");
  chmodSync(skillsDir, 0o000);
  const probe = (() => {
    try {
      readdirSync(skillsDir);
      return false;
    } catch {
      return true;
    }
  })();
  if (!probe) {
    chmodSync(skillsDir, 0o755);
    return; // root：权限不生效，这个用例没有意义
  }

  const res = run(["uninstall", "--home", s.home, "--profile", "work"], opts);
  chmodSync(skillsDir, 0o755);
  assert.equal(res.status, 0, res.stderr);
  // 读不了 = 摘不掉 = 中立目录删后留悬空链接，必须出声。
  assert.ok(
    (res.stdout + res.stderr).includes("读不了"),
    "EACCES 应告警，不能静默跳过摘链",
  );
});

// --version 与 upgrade --check ------------------------------------------------

// 假 npm：root -g 指向一个没装本包的目录，view 回固定版本。upgrade --check 因此离线可测。
// Windows 用 .cmd（安装器经 cmd /d /s /c 调 npm.cmd），POSIX 用带 shebang 的可执行脚本。
function fakeNpm(root) {
  const dir = join(root, "fake-npm");
  mkdirSync(dir, { recursive: true });
  if (process.platform === "win32") {
    writeFileSync(
      join(dir, "npm.cmd"),
      '@echo off\r\nif "%1"=="root" (\r\n  echo %FAKE_NPM_ROOT%\r\n  exit /b 0\r\n)\r\necho %FAKE_NPM_VERSION%\r\nexit /b 0\r\n',
    );
  } else {
    const file = join(dir, "npm");
    writeFileSync(file, '#!/bin/sh\nif [ "$1" = "root" ]; then echo "$FAKE_NPM_ROOT"; else echo "$FAKE_NPM_VERSION"; fi\n');
    chmodSync(file, 0o755);
  }
  return dir;
}

test("--version 打印包版本，不碰 npm", () => {
  const result = run(["--version"]);
  assert.equal(result.status, 0, result.stderr);
  assert.equal(result.stdout, `${PKG_VERSION}\n`);
  assert.equal(run(["-v"]).stdout, `${PKG_VERSION}\n`);
});

test("upgrade --check：不是 npm 全局包 → 拿自身版本与 npm latest 比较，退出 0 不装", () => {
  const root = tempDir("specrune-fake-npm-");
  const pkgName = JSON.parse(readFileSync(join(PKG_ROOT, "package.json"), "utf8")).name;
  const fakeEnv = { FAKE_NPM_ROOT: join(root, "npm-root"), FAKE_NPM_VERSION: "9.9.9" };
  const asJson = run(["upgrade", "--check", "--json"], { env: fakeEnv, pathEnv: fakeNpm(root) });
  assert.equal(asJson.status, 0, asJson.stderr);
  assert.deepEqual(JSON.parse(asJson.stdout), { package: pkgName, current: PKG_VERSION, latest: "9.9.9", upToDate: false });
  const plain = run(["upgrade", "--check"], { env: fakeEnv, pathEnv: fakeNpm(root) });
  assert.equal(plain.status, 0, plain.stderr);
  assert.ok(plain.stdout.includes(`可升级 ${PKG_VERSION} -> 9.9.9`), plain.stdout);
});
