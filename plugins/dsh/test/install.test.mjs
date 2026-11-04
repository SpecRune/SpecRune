import test from "node:test";
import assert from "node:assert/strict";

import { spawnSync } from "node:child_process";
import {
  chmodSync,
  existsSync,
  mkdirSync,
  mkdtempSync,
  readFileSync,
  rmSync,
  symlinkSync,
  writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { delimiter, dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

import { BLOCK_START, BLOCK_END, contentHash, templateFiles } from "../src/install.mjs";

const PKG_ROOT = resolve(dirname(fileURLToPath(import.meta.url)), "..");
const BIN = join(PKG_ROOT, "bin", "specrune-dsh.mjs");

function tempDir(prefix) {
  return mkdtempSync(join(tmpdir(), prefix));
}

// 假 pnpm：把调用参数追加到日志后成功退出。测试不碰真实 profile 的
// node_modules，也不访问 registry；Windows 用 .cmd（安装器按 PATHEXT 解析），
// POSIX 用带 shebang 的可执行脚本。
function makeFakePnpm(binDir) {
  mkdirSync(binDir, { recursive: true });
  if (process.platform === "win32") {
    const file = join(binDir, "pnpm.cmd");
    writeFileSync(
      file,
      '@echo off\r\necho %*>>"%SPECRUNE_FAKE_PNPM_LOG%"\r\nexit /b 0\r\n',
      "utf8",
    );
    return file;
  }
  const file = join(binDir, "pnpm");
  writeFileSync(
    file,
    '#!/bin/sh\nprintf \'%s\\n\' "$*" >> "$SPECRUNE_FAKE_PNPM_LOG"\nexit 0\n',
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
    pathEnv: binDir + delimiter + (process.env.PATH || ""),
  };
}

function run(args, opts = {}) {
  const env = { ...process.env };
  delete env.DSH_HOME;
  delete env.DSH_PROFILE;
  delete env.SPECRUNE_FAKE_PNPM_LOG;
  Object.assign(env, opts.env ?? {});
  if (opts.pathEnv !== undefined) env.PATH = opts.pathEnv;
  return spawnSync(process.execPath, [BIN, ...args], {
    encoding: "utf8",
    cwd: opts.cwd ?? PKG_ROOT,
    env,
  });
}

function install(home, profile, opts = {}) {
  return run(["install", "--home", home, "--profile", profile, ...(opts.args ?? [])], opts);
}

function patchPath(home, profile) {
  return join(home, "profiles", profile, "cordis.patch.yml");
}

function readJson(path) {
  return JSON.parse(readFileSync(path, "utf8"));
}

function count(haystack, needle) {
  return haystack.split(needle).length - 1;
}

const NEUTRAL_RELS = [
  "package.json",
  "plugin.js",
  "locate.js",
  "panel_follow.js",
  "locale/en.json",
  "locale/zh.json",
  "agents/specrune-check.md",
  "agents/specrune-implement.md",
  "agents/specrune-research.md",
  "panel/package.json",
  "panel/lib/client.js",
  "panel/lib/index.js",
  "panel/locale/en.json",
  "panel/locale/zh.json",
];

test("全新安装：中立六文件、profile 受管块、状态文件与 pnpm link", () => {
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
  assert.equal(manifest.version, "0.1.0");
  assert.equal(manifest.type, "module");
  assert.equal(manifest.main, "plugin.js");

  const patch = readFileSync(patchPath(s.home, "work"), "utf8");
  assert.equal(count(patch, BLOCK_START), 1);
  assert.equal(count(patch, BLOCK_END), 1);
  assert.match(patch, /name: "specrune-dsh-host"/);
  for (const role of ["implement", "check", "research"]) {
    assert.match(patch, new RegExp(`id: specrune-subagent-${role}`));
    assert.match(patch, new RegExp(`provider: specrune-${role}`));
    assert.match(patch, new RegExp(`toolName: specrune_${role}`));
  }
  assert.match(patch, /maxDepth: provider-managed/);
  assert.match(patch, /- id: specrune-panel\n      name: "specrune-panel"\n      config: \{\}/);

  const state = readJson(join(neutral, "specrune-install.json"));
  assert.equal(state.protocol, 1);
  assert.equal(state.version, "0.1.0");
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

test("重复安装幂等，块外用户内容一字不动", () => {
  const s = setup();
  const opts = { pathEnv: s.pathEnv, env: { SPECRUNE_FAKE_PNPM_LOG: s.log } };
  assert.equal(install(s.home, "work", opts).status, 0);

  const patch = patchPath(s.home, "work");
  const userHead = "# 用户自己的条目\n- insert:\n    - id: user-head\n      name: \"user\"\n      config: {}\n";
  const userTail = "\n# 用户尾巴\n- insert:\n    - id: user-tail\n      name: \"user\"\n      config: {}\n";
  writeFileSync(patch, userHead + readFileSync(patch, "utf8") + userTail, "utf8");
  const beforeState = readJson(join(s.home, "specrune", "specrune-install.json"));

  const again = install(s.home, "work", opts);
  assert.equal(again.status, 0, again.stderr);
  assert.match(again.stdout, new RegExp(`未变 ${NEUTRAL_RELS.length}`));

  const after = readFileSync(patch, "utf8");
  assert.ok(after.startsWith(userHead), "块前用户内容应原样保留");
  assert.ok(after.endsWith(userTail), "块后用户内容应原样保留");
  assert.equal(count(after, BLOCK_START), 1, "重复安装不应产生第二个块");
  assert.deepEqual(readJson(join(s.home, "specrune", "specrune-install.json")), beforeState);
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
});

test("uninstall 擦块、清中立目录，保留块外内容", () => {
  const s = setup();
  const opts = { pathEnv: s.pathEnv, env: { SPECRUNE_FAKE_PNPM_LOG: s.log } };
  assert.equal(install(s.home, "work", opts).status, 0);

  const patch = patchPath(s.home, "work");
  const tail = "# 用户自己的条目\n- insert:\n    - id: user\n      name: \"user\"\n      config: {}\n";
  writeFileSync(patch, readFileSync(patch, "utf8") + "\n" + tail, "utf8");

  const res = run(["uninstall", "--home", s.home, "--profile", "work"], opts);
  assert.equal(res.status, 0, res.stderr);

  const after = readFileSync(patch, "utf8");
  assert.ok(!after.includes(BLOCK_START));
  assert.ok(!after.includes(BLOCK_END));
  assert.ok(after.includes(tail), "块外用户内容应保留");
  assert.ok(!existsSync(join(s.home, "specrune")), "中立目录应被清掉");
  assert.ok(!existsSync(join(s.home, "specrune", "specrune-install.json")));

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

  const res = install(s.home, "work", { pathEnv: emptyBin });
  assert.equal(res.status, 1);
  assert.match(res.stderr, /pnpm 不在 PATH/);
  assert.match(res.stderr, /pnpm add specrune-dsh-host@link:/);
  assert.match(res.stderr, /specrune-panel@link:/);

  // 中立目录与 profile 已就位，只是 link 没完成：状态文件仍应可诊断。
  assert.ok(existsSync(join(s.home, "specrune", "plugin.js")));
  assert.ok(existsSync(patchPath(s.home, "work")));
  assert.ok(existsSync(join(s.home, "specrune", "specrune-install.json")));
});

test("pnpm 失败：报退出码与输出，半装状态重跑收敛", () => {
  const s = setup();
  const failBin = join(s.root, "fail-bin");
  makeFailingPnpm(failBin);

  const res = install(s.home, "work", { pathEnv: failBin + delimiter + (process.env.PATH || "") });
  assert.equal(res.status, 1);
  assert.match(res.stderr, /pnpm add 失败（退出码 1）/);
  assert.match(res.stderr, /registry down/);

  // 中立目录、profile 与状态文件已经落盘：重跑（pnpm 可用）即收敛。
  assert.ok(existsSync(join(s.home, "specrune", "plugin.js")));
  assert.ok(existsSync(patchPath(s.home, "work")));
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

test("--dry-run 只打印计划，不写盘", () => {
  const s = setup();
  const res = install(s.home, "work", {
    args: ["--dry-run"],
    pathEnv: s.pathEnv,
    env: { SPECRUNE_FAKE_PNPM_LOG: s.log },
  });
  assert.equal(res.status, 0, res.stderr);
  assert.match(res.stdout, /\[dry-run\]/);
  assert.match(res.stdout, /pnpm add specrune-dsh-host@link:/);
  assert.match(res.stdout, /specrune-panel@link:/);
  assert.ok(!existsSync(join(s.home, "specrune")), "dry-run 不应创建中立目录");
  assert.ok(!existsSync(patchPath(s.home, "work")), "dry-run 不应写 profile");
  assert.ok(!existsSync(s.log), "dry-run 不应调用 pnpm");
});

test("status --json 报告 home/profile/中立文件/link", () => {
  const s = setup();
  const opts = { pathEnv: s.pathEnv, env: { SPECRUNE_FAKE_PNPM_LOG: s.log } };
  assert.equal(install(s.home, "work", opts).status, 0);

  const res = run(["status", "--json", "--home", s.home, "--profile", "work"], opts);
  assert.equal(res.status, 0, res.stderr);
  const payload = JSON.parse(res.stdout);
  assert.equal(payload.home, resolve(s.home));
  assert.equal(payload.profile, "work");
  assert.equal(payload.neutralDir, join(s.home, "specrune"));
  assert.equal(payload.installed, true);
  assert.equal(payload.protocol, 1);
  assert.equal(payload.managedBlock, "complete");
  assert.deepEqual(payload.links, { host: "missing", panel: "missing" });
  assert.deepEqual(payload.files.map((f) => f.path).sort(), [...NEUTRAL_RELS].sort());
  assert.ok(payload.files.every((f) => f.state === "ok"), JSON.stringify(payload.files));
});

test("status 区分 linked / broken / market", () => {
  const s = setup();
  const opts = { pathEnv: s.pathEnv, env: { SPECRUNE_FAKE_PNPM_LOG: s.log } };
  assert.equal(install(s.home, "work", opts).status, 0);

  const nm = join(s.home, "profiles", "work", "node_modules");
  const hostLink = join(nm, "specrune-dsh-host");
  const panelLink = join(nm, "specrune-panel");
  mkdirSync(nm, { recursive: true });
  symlinkSync(
    join(s.home, "specrune"),
    hostLink,
    process.platform === "win32" ? "junction" : "dir",
  );
  symlinkSync(
    join(s.home, "specrune", "panel"),
    panelLink,
    process.platform === "win32" ? "junction" : "dir",
  );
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
  assert.match(kept.stderr, /保留原文件/);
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

test("用法错误退出码为 2", () => {
  assert.equal(run(["bogus"]).status, 2);
  assert.equal(run(["install", "--home"]).status, 2);
  assert.equal(run(["status", "--dry-run"]).status, 2);
  assert.equal(run(["uninstall", "--json"]).status, 2);
});

test("templateFiles 与中立文件清单一致", () => {
  const files = templateFiles();
  assert.deepEqual(
    files.map((f) => f.rel),
    [...NEUTRAL_RELS].sort(),
  );
  for (const rel of [
    "plugin.js",
    "locate.js",
    "panel_follow.js",
    "locale/en.json",
    "locale/zh.json",
    "agents/specrune-check.md",
    "agents/specrune-implement.md",
    "agents/specrune-research.md",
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
});
