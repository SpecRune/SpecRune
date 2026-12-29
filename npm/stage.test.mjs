import assert from "node:assert/strict";
import { spawn, spawnSync } from "node:child_process";
import { createHash } from "node:crypto";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import test from "node:test";
import { fileURLToPath } from "node:url";

import launcher from "./cli/lib/launcher.js";
import { cliBinaryName, platformPackageName } from "./cli/lib/installer-core.mjs";
import { assertNoBundledCoreDependency, stage } from "./stage.mjs";

const npmDir = path.dirname(fileURLToPath(import.meta.url));
const stageScript = path.join(npmDir, "stage.mjs");
const templateDir = path.join(npmDir, "cli");

const isWindows = process.platform === "win32";
const currentTarget = launcher.resolveTarget();
const LAUNCHER_VERSION = "1.2.3";

// 独立抄一遍设计表：产物名与平台字段不能从被测代码里取，否则映射写反了测试照样绿。
const EXPECTED = [
  { dir: "specrune-linux-x64", os: "linux", cpu: "x64", artifact: "specrune_<tag>_linux_amd64", binary: "bin/specrune" },
  { dir: "specrune-linux-arm64", os: "linux", cpu: "arm64", artifact: "specrune_<tag>_linux_arm64", binary: "bin/specrune" },
  { dir: "specrune-darwin-x64", os: "darwin", cpu: "x64", artifact: "specrune_<tag>_darwin_amd64", binary: "bin/specrune" },
  { dir: "specrune-darwin-arm64", os: "darwin", cpu: "arm64", artifact: "specrune_<tag>_darwin_arm64", binary: "bin/specrune" },
  { dir: "specrune-windows-x64", os: "win32", cpu: "x64", artifact: "specrune_<tag>_windows_amd64.exe", binary: "bin/specrune.exe" },
  { dir: "specrune-windows-arm64", os: "win32", cpu: "arm64", artifact: "specrune_<tag>_windows_arm64.exe", binary: "bin/specrune.exe" },
];

// 插件包与平台包一样独立抄一遍设计表：包名、入口与关键资产都不能从被测代码里取，
// 否则 files 白名单漏项时测试照样绿。
const PLUGINS = [
  {
    source: "opencode",
    name: "specrune-opencode",
    binKey: "specrune-opencode",
    binFile: "bin/specrune-opencode.mjs",
    assets: [
      "src/plugin.ts",
      "src/install.mjs",
      "agents/specrune-implement.md",
      "commands/next.md",
      "README.md",
    ],
  },
  {
    source: "pi",
    name: "specrune-pi",
    binKey: "specrune-pi",
    binFile: "bin/specrune-pi.mjs",
    assets: [
      "src/extension.ts",
      "src/install.mjs",
      "agents/specrune-check.md",
      "prompts/specrune-finish-work.md",
      "prompts/specrune-next.md",
      "prompts/specrune-start.md",
      "README.md",
    ],
  },
  {
    source: "dsh",
    name: "specrune-dsh-host",
    binKey: "specrune-dsh",
    binFile: "bin/specrune-dsh.mjs",
    assets: [
      "plugin.js",
      "locate.js",
      "state-dir.mjs",
      "quarantine.mjs",
      "cordis.patch.yml",
      "icon.svg",
      "locale/en.json",
      "agents/specrune-implement.md",
      "skills/specrune-goal/SKILL.md",
    ],
  },
  {
    source: "codex",
    name: "specrune-codex",
    binKey: "specrune-codex",
    binFile: "bin/specrune-codex.mjs",
    assets: [
      "hooks.json",
      "agents/specrune-check.toml",
      "assets/specrune.svg",
      "goal/specrune-goal/SKILL.md",
      "goal/specrune-goal/agents/openai.yaml",
      "src/bundle.mjs",
      "src/goal-install.mjs",
      "src/goal-lock.mjs",
      "src/install.mjs",
      "src/native-command.mjs",
      "src/native-config.mjs",
      "src/native-plugin.mjs",
      "src/session-hooks.mjs",
      "README.md",
    ],
  },
];

function artifactName(entry, tag) {
  return entry.artifact.replace("<tag>", tag);
}

function fakeArtifactContent(name) {
  return `fake binary ${name}\n`;
}

function tempRoot(t) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), "specrune-stage-"));
  t.after(() => fs.rmSync(dir, { recursive: true, force: true }));
  return dir;
}

function readJson(file) {
  return JSON.parse(fs.readFileSync(file, "utf8"));
}

function writeJson(file, value) {
  fs.mkdirSync(path.dirname(file), { recursive: true });
  fs.writeFileSync(file, `${JSON.stringify(value, null, 2)}\n`);
}

function writeArtifacts(dir, tag, { omit = [] } = {}) {
  fs.mkdirSync(dir, { recursive: true });
  for (const entry of EXPECTED) {
    const name = artifactName(entry, tag);
    if (omit.includes(name)) continue;
    fs.writeFileSync(path.join(dir, name), fakeArtifactContent(name));
  }
}

function runStage(args) {
  return spawnSync(process.execPath, [stageScript, ...args], { encoding: "utf8" });
}

// 直接调 stage() 时自己造输入。
function fakeStageInputs(t) {
  const root = tempRoot(t);
  const artifactsDir = path.join(root, "bin");
  writeArtifacts(artifactsDir, `v${LAUNCHER_VERSION}`);
  return { artifactsDir, outDir: path.join(root, "dist") };
}

// npm 会把带 win32 的新包名判成垃圾名（403 spam detection），包名只走 windows；
// 这个约束没法在运行时发现，只能靠测试焊住，防止有人「统一命名」时改回去。
test("平台包名避开 npm 的 win32 垃圾名拦截", () => {
  for (const target of Object.values(launcher.TARGETS)) {
    assert.ok(!target.package.includes("win32"), `${target.package} 含 win32：npm publish 会回 403`);
  }
});

// 插件运行时各自抄了一份极小的平台映射：运行时可能从源码目录（link 开发形态）加载，
// 那时插件包里的 lib/ 还不存在，硬 import 会直接加载失败。所以运行时不 import，
// 靠这里逐项对账：TARGETS 与 lib/platforms.cjs 是出处，三份镜像必须与它们同源。
test("插件与安装器的平台映射不漂移", () => {
  const repoRoot = path.dirname(npmDir);
  const sources = {
    "plugins/opencode/src/plugin.ts": fs.readFileSync(path.join(repoRoot, "plugins", "opencode", "src", "plugin.ts"), "utf8"),
    "plugins/pi/src/extension.ts": fs.readFileSync(path.join(repoRoot, "plugins", "pi", "src", "extension.ts"), "utf8"),
    "plugins/dsh/locate.js": fs.readFileSync(path.join(repoRoot, "plugins", "dsh", "locate.js"), "utf8"),
  };
  const targetCount = Object.keys(launcher.TARGETS).length;
  for (const [label, text] of Object.entries(sources)) {
    for (const [key, target] of Object.entries(launcher.TARGETS)) {
      assert.match(
        text,
        new RegExp(`"${key}":\\s*"${target.package}"`),
        `${label} 的平台映射缺少 ${key} → ${target.package}`,
      );
    }
    // 逐项 match 只证明「该有都有」，证明不了「没多抄一项」：镜像对象里多出一行
    // （例如 "win32-ia32"）不会被上面发现。这里把镜像的键集合与 TARGETS 做集合相等，
    // 缺项、多项一起红。
    const keys = new Set([...text.matchAll(/"([a-z0-9]+-[a-z0-9]+)":\s*"specrune-/g)].map((m) => m[1]));
    assert.deepEqual(
      [...keys].sort(),
      Object.keys(launcher.TARGETS).sort(),
      `${label} 的平台映射键集合与 TARGETS 不一致（有陈旧或多余的条目）`,
    );
  }

  // 共享核心的包名由 lib/platforms.cjs 的 platformPackageName 现算，这里钉住它和 TARGETS 同源。
  for (const [key, target] of Object.entries(launcher.TARGETS)) {
    const cut = key.lastIndexOf("-");
    assert.equal(
      platformPackageName(key.slice(0, cut), key.slice(cut + 1)),
      target.package,
      `installer-core.mjs 现算的平台包名与 TARGETS 不一致：${key}`,
    );
  }
  assert.equal(
    platformPackageName("win32", "x64"),
    "specrune-windows-x64",
    "win32 必须映射成 windows，否则 npm 会按垃圾名 403",
  );

  // 包名对了、二进制文件名不对，全局探测照样静默失效：两段都要对账。
  for (const [key, target] of Object.entries(launcher.TARGETS)) {
    const os = key.slice(0, key.lastIndexOf("-"));
    assert.equal(
      path.posix.join("bin", cliBinaryName(os === "windows" ? "win32" : os)),
      target.binary,
      `installer-core.mjs 现算的二进制名与 TARGETS 不一致：${key}`,
    );
  }

  // 镜像里各写一份二进制文件名（`process.platform === "win32" ? "specrune.exe" : "specrune"`
  // 三元），同样要钉住：包名对了、文件名不对，全局探测照样静默失效。
  // 两条一起：① 三元字面必须与 cliBinaryName 的取值一致；② 不许出现 "specrunex"
  // 这类拼错的变体（合法写法里 "specrune" 后面只会跟 `.` 或 `-` 或引号）。
  assert.equal(cliBinaryName("win32"), "specrune.exe");
  assert.equal(cliBinaryName("linux"), "specrune");
  for (const [label, text] of Object.entries(sources)) {
    // 只断言「存在一条正确三元」不够：同一份镜像里另有三元写反（`? "specrune" : "specrune.exe"`）
    // 两边都是合法字面量，负面正则也抓不到。所以逐个三元段核对取值。
    const ternaries = [
      ...text.matchAll(
        // 只收 specrune 相关的三元：同一份文件里还有 `? "npm.cmd" : "npm"` 这类。
        /process\.platform === "win32"\s*\?\s*"(specrune[^"]*)"\s*:\s*"(specrune[^"]*)"/g,
      ),
    ];
    assert.ok(ternaries.length > 0, `${label} 里找不到 platform 三元：镜像被改写了？`);
    for (const [, win, posix] of ternaries) {
      assert.equal(`"${win}"`, `"${cliBinaryName("win32")}"`, `${label} 的 win32 二进制名与 cliBinaryName 不一致`);
      assert.equal(`"${posix}"`, `"${cliBinaryName("linux")}"`, `${label} 的 posix 二进制名与 cliBinaryName 不一致`);
    }
    assert.doesNotMatch(text, /"specrune[a-z]/, `${label} 里出现了拼错的二进制文件名`);
    // 写反（`? "specrune" : "specrune.exe"`）两边都是合法字面量，只有这条能抓：
    // 变体里 win32 取到 posix 名，Windows 上会去找没有 .exe 的文件。
    assert.doesNotMatch(
      text,
      /\?\s*"specrune"\s*:\s*"specrune\.exe"/,
      `${label} 的 win32/posix 二进制名写反了`,
    );
  }

  // 现算替代了抄表，就得有一条负面断言：谁再往共享核心里抄一张包名表，立刻红。
  const coreText = fs.readFileSync(path.join(repoRoot, "npm", "cli", "lib", "installer-core.mjs"), "utf8");
  assert.doesNotMatch(
    coreText,
    // 引号种类一并覆盖：单引号、模板串抄一份表同样是回归。
    /['"`]specrune-(?:linux|darwin|windows)-(?:x64|arm64)['"`]/,
    "installer-core.mjs 不该再抄平台包名表：包名按 TARGETS 规则现算",
  );
});

test("stage 生成现有父包与 6 个平台包：版本、os、cpu、optionalDependencies", (t) => {
  const root = tempRoot(t);
  const tag = "v1.2.3";
  const artifactsDir = path.join(root, "bin");
  const outDir = path.join(root, "dist", "npm");
  writeArtifacts(artifactsDir, tag);

  // 上一轮构建残留必须被清掉，否则发出去的可能是旧平台的包。
  // 先写 stage 标记：没有标记的非空目录会被拒绝删除（防 --out 手误）。
  fs.mkdirSync(outDir, { recursive: true });
  fs.writeFileSync(path.join(outDir, ".specrune-npm-stage"), "test\n");
  writeJson(path.join(outDir, "specrune-stale", "package.json"), { name: "specrune-stale", version: "0.0.1" });

  const result = runStage(["--tag", tag, "--artifacts", artifactsDir, "--out", outDir]);
  assert.equal(result.status, 0, result.stderr);

  const parent = readJson(path.join(outDir, "specrune", "package.json"));
  assert.equal(parent.name, "specrune");
  assert.equal(parent.version, "1.2.3");
  assert.deepEqual(parent.bin, { specrune: "bin/specrune.js" });
  assert.equal(parent.engines.node, ">=18");
  assert.equal(parent.license, "SEE LICENSE IN LICENSE");
  assert.equal(parent.private, undefined, "源模板的 private 必须在产物里摘掉，否则发不出去");
  assert.match(parent.repository.url, /github\.com\/SpecRune\/SpecRune/);
  assert.ok(Array.isArray(parent.files) && parent.files.includes("lib"), "父包 files 必须带上 lib/launcher.js");

  const optional = parent.optionalDependencies;
  assert.deepEqual(Object.keys(optional).sort(), EXPECTED.map((entry) => entry.dir).sort());
  for (const name of Object.keys(optional)) {
    assert.equal(optional[name], "1.2.3", `${name} 必须精确锁同版本，不用 ^`);
  }

  assert.ok(fs.existsSync(path.join(outDir, "specrune", "bin", "specrune.js")));
  assert.ok(fs.existsSync(path.join(outDir, "specrune", "lib", "launcher.js")));
  // 插件安装器从包内 lib/installer-core.mjs 导入共享核心，但父包自己也要带
  // 这一份：CLI 是唯一二进制来源，它的 lib 不能只靠插件包里的副本顶着。
  assert.ok(
    fs.existsSync(path.join(outDir, "specrune", "lib", "installer-core.mjs")),
    "父包必须带 lib/installer-core.mjs",
  );
  assert.ok(fs.existsSync(path.join(outDir, "specrune", "README.md")));
  assert.equal(fs.existsSync(path.join(outDir, "specrune-stale")), false, "旧包目录必须清理");

  // 根仓库的 LICENSE 不会自动进 npm tarball，必须由 stage 复制到每个包的根目录。
  const licenseText = fs.readFileSync(path.join(path.dirname(npmDir), "LICENSE"), "utf8");
  assert.equal(fs.readFileSync(path.join(outDir, "specrune", "LICENSE"), "utf8"), licenseText);

  for (const entry of EXPECTED) {
    const dir = path.join(outDir, entry.dir);
    const pkg = readJson(path.join(dir, "package.json"));
    assert.equal(pkg.name, entry.dir);
    assert.equal(pkg.version, "1.2.3");
    assert.deepEqual(pkg.os, [entry.os]);
    assert.deepEqual(pkg.cpu, [entry.cpu]);
    assert.equal(pkg.preferUnplugged, true);
    assert.deepEqual(pkg.bin, { "specrune-native": entry.binary });
    assert.equal(pkg.exports, undefined, "平台包不能声明 exports，启动器要解析 package.json 子路径");
    assert.equal(fs.readFileSync(path.join(dir, "LICENSE"), "utf8"), licenseText, `${entry.dir} 缺少 LICENSE`);

    const name = artifactName(entry, tag);
    const binFile = path.join(dir, entry.binary);
    assert.ok(fs.existsSync(binFile), `${entry.dir} 缺少 ${entry.binary}`);
    assert.equal(fs.readFileSync(binFile, "utf8"), fakeArtifactContent(name));
  }
});

// npm 安装只落文件：父包与平台包都不带 lifecycle 脚本，启动器也不自己下载二进制。
// 谁加一个 postinstall 去拉安装包，这条就红。
test("stage 产物不带 lifecycle 脚本，启动器不做网络下载", (t) => {
  const { artifactsDir, outDir } = fakeStageInputs(t);
  const result = runStage(["--tag", `v${LAUNCHER_VERSION}`, "--artifacts", artifactsDir, "--out", outDir]);
  assert.equal(result.status, 0, result.stderr);

  const parentDir = path.join(outDir, "specrune");
  const packages = [readJson(path.join(parentDir, "package.json"))];
  for (const entry of EXPECTED) {
    packages.push(readJson(path.join(outDir, entry.dir, "package.json")));
  }
  assert.equal(packages.length, 1 + EXPECTED.length);
  for (const pkg of packages) {
    assert.equal(pkg.scripts, undefined, `${pkg.name}: npm 安装不得带 install / postinstall 脚本`);
    assert.equal(pkg.dependencies, undefined, `${pkg.name}: 运行依赖会带来额外的下载`);
  }
  for (const file of ["bin/specrune.js", "lib/launcher.js", "lib/platforms.cjs"]) {
    const source = fs.readFileSync(path.join(parentDir, file), "utf8");
    assert.doesNotMatch(source, /node:https?|node:net|node:dns|\bfetch\(/, `${file}: 启动器不得自行下载`);
  }
});

test("stage 生成全部 11 个包：插件包按 files 白名单打包并注入版本", (t) => {
  const root = tempRoot(t);
  const tag = "v1.2.3";
  const artifactsDir = path.join(root, "bin");
  const outDir = path.join(root, "dist", "npm");
  writeArtifacts(artifactsDir, tag);

  const result = runStage(["--tag", tag, "--artifacts", artifactsDir, "--out", outDir]);
  assert.equal(result.status, 0, result.stderr);
  assert.match(result.stdout, /已生成 11 个包/);

  const packages = fs
    .readdirSync(outDir)
    .filter((entry) => entry !== ".specrune-npm-stage");
  const expected = ["specrune", ...EXPECTED.map((entry) => entry.dir), ...PLUGINS.map((entry) => entry.name)];
  assert.deepEqual(packages.sort(), expected.sort());

  // 标记文件是 publish 的唯一清单来源：包名与版本都写在这里，publish 不回读仓库源码。
  const marker = readJson(path.join(outDir, ".specrune-npm-stage"));
  assert.equal(marker.version, "1.2.3");
  assert.deepEqual([...marker.packages].sort(), [...expected].sort());

  const licenseText = fs.readFileSync(path.join(path.dirname(npmDir), "LICENSE"), "utf8");
  for (const plugin of PLUGINS) {
    const dir = path.join(outDir, plugin.name);
    const pkg = readJson(path.join(dir, "package.json"));

    assert.equal(pkg.name, plugin.name);
    assert.equal(pkg.version, "1.2.3", `${plugin.name} 必须注入 tag 版本`);
    assert.equal(pkg.private, undefined, `${plugin.name} 不能带 private`);
    assert.equal(pkg.bin[plugin.binKey], plugin.binFile);
    // files 白名单里的条目要原样保留，发布计划与安装器都依赖它们。
    assert.ok(Array.isArray(pkg.files), `${plugin.name} 的 files 丢失`);
    assert.equal(pkg.repository.directory, `plugins/${plugin.source}`);
    if (plugin.name === "specrune-dsh-host") {
      // 标准组合包：CLI 是它的精确版本依赖，二进制随依赖树落进 profile。
      // 版本必须逐字等于 tag 版本（不带 ^ 或 ~），否则宿主里会跑上另一代二进制。
      assert.equal(
        pkg.dependencies?.specrune,
        "1.2.3",
        `${plugin.name} 必须声明 dependencies.specrune = <tag 版本>`,
      );
      // 组合包没有安装器，也就不该带共享安装核心。
      assert.equal(fs.existsSync(path.join(dir, "lib")), false, `${plugin.name} 不应再带 lib/ 共享核心`);
      assert.equal(
        pkg.files.includes("lib"),
        false,
        `${plugin.name} 的 files 不该再列 lib（stage 不往里复制）`,
      );
    } else {
      // 安装器包不声明 specrune 依赖：CLI 是全局共享二进制，不由插件各带一份。
      // 安装器要与插件一起发布，本体必须在产物里，而且是源文件的逐字节副本——
      // 换个空文件或旧版本也能让 build 绿，但发出去的安装器就跑了另一个版本的核心。
      assert.equal(
        pkg.dependencies?.specrune,
        undefined,
        `${plugin.name} 不应再声明 specrune 依赖`,
      );
      assert.ok(pkg.files.includes("lib"), `${plugin.name} 的 files 白名单缺 lib`);
      assert.equal(
        fs.readFileSync(path.join(dir, "lib", "installer-core.mjs"), "utf8"),
        fs.readFileSync(path.join(npmDir, "cli", "lib", "installer-core.mjs"), "utf8"),
        `${plugin.name} 的 lib/installer-core.mjs 与仓库源不一致`,
      );
      // 共享核心自己 import ./platforms.cjs：只复制核心不复制平台表，装上去的
      // 安装器会在加载期直接抛 ERR_MODULE_NOT_FOUND。
      assert.equal(
        fs.readFileSync(path.join(dir, "lib", "platforms.cjs"), "utf8"),
        fs.readFileSync(path.join(npmDir, "cli", "lib", "platforms.cjs"), "utf8"),
        `${plugin.name} 的 lib/platforms.cjs 与仓库源不一致`,
      );
    }
    assert.equal(fs.readFileSync(path.join(dir, "LICENSE"), "utf8"), licenseText, `${plugin.name} 缺少 LICENSE`);
    assert.equal(fs.existsSync(path.join(dir, "test")), false, `${plugin.name} 不应带 test/`);

    for (const rel of plugin.assets) {
      assert.ok(fs.existsSync(path.join(dir, rel)), `${plugin.name} 缺资产 ${rel}`);
    }

    const goal = "specrune-" + plugin.source + "-goal";
    assert.equal(pkg.bin[goal], "bin/" + goal + ".mjs");
    assert.ok(fs.existsSync(path.join(dir, pkg.bin[goal])));
    const skillRoot = plugin.source === "codex" ? "goal" : "skills";
    const skill = fs.readFileSync(path.join(dir, skillRoot, "specrune-goal", "SKILL.md"), "utf8");
    for (const term of ["deliverables", "AC1", "compatibilityIssue", "--verify @verify.json", "resume --current", "requiredFlags",
      "add-assertion", "retry-checks", "recheck", "inspect", "full original arguments", "resume --task REF --context-key KEY --run ID"]) {
      assert.ok(skill.includes(term), plugin.name + " 的 Goal 技能缺少 " + term);
    }
    for (const file of ["goal-runner.mjs", "goal-work.mjs", "goal-control.mjs", "goal-review.mjs", "goal-plan.mjs"]) {
      const owner = plugin.source === "dsh" ? path.join(outDir, "specrune") : dir;
      assert.deepEqual(fs.readFileSync(path.join(owner, "lib", file)),
        fs.readFileSync(path.join(npmDir, "cli", "lib", file)));
    }
    const binPath = path.join(dir, plugin.binFile);
    assert.ok(fs.existsSync(binPath), `${plugin.name} 缺少入口 ${plugin.binFile}`);
    if (!isWindows) {
      assert.notEqual(fs.statSync(binPath).mode & 0o111, 0, `${plugin.name} 的 bin 缺少执行位`);
    }
  }

  const opencode = readJson(path.join(outDir, "specrune-opencode", "package.json"));
  assert.equal(opencode.exports?.["./server"], "./src/plugin.ts");
  const pi = readJson(path.join(outDir, "specrune-pi", "package.json"));
  assert.deepEqual(pi.pi, { extensions: ["./src/extension.ts"], prompts: ["./prompts"], skills: ["./skills"] });
  const dshDir = path.join(outDir, "specrune-dsh-host");
  const dsh = readJson(path.join(dshDir, "package.json"));
  assert.deepEqual(dsh.dsh, { manifestVersion: 1, bundle: { patch: "./cordis.patch.yml" } });
  assert.equal(dsh.exports["./client"], undefined);
  assert.equal(dsh.exports["./panel"], undefined);
  for (const removed of ["panel", "panel_follow.js"]) {
    assert.equal(fs.existsSync(path.join(dshDir, removed)), false, `DSH 产物不应保留 ${removed}`);
  }
  const codexDir = path.join(outDir, "specrune-codex");
  const codex = readJson(path.join(codexDir, "package.json"));
  for (const entry of ["native", "goal-runtime", "build-goal.mjs", "goal/specrune-goal/scripts"]) {
    assert.ok(!codex.files.includes(entry), `Codex 包不应声明 ${entry}`);
    assert.equal(fs.existsSync(path.join(codexDir, entry)), false, `Codex 包不应携带 ${entry}`);
  }
  assert.deepEqual(
    fs.readFileSync(path.join(codexDir, "assets", "specrune.svg")),
    fs.readFileSync(path.join(dshDir, "icon.svg")),
    "Codex 与 DSH 必须使用同一份 SpecRune 图标",
  );
  assert.equal(fs.existsSync(path.join(outDir, "specrune-panel")), false, "不能单独生成 specrune-panel 包");
});

test("预发布 tag：包版本去掉 v，产物名保留 v", (t) => {
  const root = tempRoot(t);
  const tag = "v2.0.0-rc.1";
  const artifactsDir = path.join(root, "bin");
  const outDir = path.join(root, "dist", "npm");
  writeArtifacts(artifactsDir, tag);

  const result = runStage(["--tag", tag, "--artifacts", artifactsDir, "--out", outDir]);
  assert.equal(result.status, 0, result.stderr);

  const parent = readJson(path.join(outDir, "specrune", "package.json"));
  assert.equal(parent.version, "2.0.0-rc.1");
  for (const entry of EXPECTED) {
    const pkg = readJson(path.join(outDir, entry.dir, "package.json"));
    assert.equal(pkg.version, "2.0.0-rc.1");
    assert.ok(fs.existsSync(path.join(outDir, entry.dir, entry.binary)));
  }
});

test("非空且无 stage 标记的输出目录拒绝删除", (t) => {
  const root = tempRoot(t);
  const tag = "v1.2.3";
  const artifactsDir = path.join(root, "bin");
  const outDir = path.join(root, "dist", "npm");
  writeArtifacts(artifactsDir, tag);
  fs.mkdirSync(outDir, { recursive: true });
  const sentinel = path.join(outDir, "do-not-delete.txt");
  fs.writeFileSync(sentinel, "keep me\n");

  const result = runStage(["--tag", tag, "--artifacts", artifactsDir, "--out", outDir]);
  assert.notEqual(result.status, 0);
  assert.match(result.stderr, /不是上一次 stage 的产物/);
  assert.equal(fs.readFileSync(sentinel, "utf8"), "keep me\n", "没有标记的目录不得被清空");
});

test("--out 与 --artifacts 重叠时拒绝，产物保持完整", (t) => {
  const root = tempRoot(t);
  const tag = "v1.2.3";
  const artifactsDir = path.join(root, "bin");
  writeArtifacts(artifactsDir, tag);

  const result = runStage(["--tag", tag, "--artifacts", artifactsDir, "--out", artifactsDir]);
  assert.notEqual(result.status, 0);
  assert.match(result.stderr, /不能互相包含/);
  assert.ok(fs.existsSync(path.join(artifactsDir, artifactName(EXPECTED[0], tag))));
});

test("缺任一平台产物即失败，且不生成半套包", (t) => {
  const root = tempRoot(t);
  const tag = "v1.2.3";
  const artifactsDir = path.join(root, "bin");
  const outDir = path.join(root, "dist", "npm");
  const missing = "specrune_v1.2.3_darwin_arm64";
  writeArtifacts(artifactsDir, tag, { omit: [missing] });

  const result = runStage(["--tag", tag, "--artifacts", artifactsDir, "--out", outDir]);
  assert.notEqual(result.status, 0);
  assert.match(result.stderr, /缺少 1\/6 个平台产物/);
  assert.ok(result.stderr.includes(missing), `报错必须点名缺失文件：${result.stderr}`);
  assert.equal(fs.existsSync(outDir), false, "失败时不得留下半套包");
});

test("tag 不以 v 开头时直接失败", (t) => {
  const root = tempRoot(t);
  const artifactsDir = path.join(root, "bin");
  const outDir = path.join(root, "dist", "npm");
  writeArtifacts(artifactsDir, "v1.2.3");

  const result = runStage(["--tag", "1.2.3", "--artifacts", artifactsDir, "--out", outDir]);
  assert.notEqual(result.status, 0);
  assert.match(result.stderr, /必须以 v 开头/);
  assert.equal(fs.existsSync(outDir), false);
});

function makeLauncherTree(t, { withPlatform = true, platformVersion = LAUNCHER_VERSION, withBinary = true } = {}) {
  assert.ok(currentTarget, `当前平台 ${process.platform}-${process.arch} 不在支持矩阵内`);

  const root = fs.mkdtempSync(path.join(os.tmpdir(), "specrune-launcher-"));
  t.after(() => fs.rmSync(root, { recursive: true, force: true }));

  const parentDir = path.join(root, "node_modules", "specrune");
  fs.mkdirSync(path.join(parentDir, "bin"), { recursive: true });
  fs.mkdirSync(path.join(parentDir, "lib"), { recursive: true });
  fs.copyFileSync(path.join(templateDir, "bin", "specrune.js"), path.join(parentDir, "bin", "specrune.js"));
  fs.copyFileSync(path.join(templateDir, "lib", "launcher.js"), path.join(parentDir, "lib", "launcher.js"));
  // 启动器每次运行都 import 安装核心做 npx 判定；发布包按 files 白名单带整个 lib/，夹具同样整目录复制。
  for (const name of fs.readdirSync(path.join(templateDir, "lib"))) {
    fs.copyFileSync(path.join(templateDir, "lib", name), path.join(parentDir, "lib", name));
  }
  writeJson(path.join(parentDir, "package.json"), {
    name: "specrune",
    version: LAUNCHER_VERSION,
    bin: { specrune: "bin/specrune.js" },
    optionalDependencies: { [currentTarget.package]: LAUNCHER_VERSION },
  });

  // 假二进制 = 当前 Node 可执行文件的副本：这样同一套断言在 Windows（必须是 .exe）
  // 与 POSIX 上都能真的 spawn，并且可以用 Node 的 argv/env/exit 逐字验证透传。
  if (withPlatform) {
    const pkgDir = path.join(root, "node_modules", currentTarget.package);
    writeJson(path.join(pkgDir, "package.json"), {
      name: currentTarget.package,
      version: platformVersion,
      bin: { "specrune-native": currentTarget.binary },
    });
    if (withBinary) {
      const binPath = path.join(pkgDir, currentTarget.binary);
      fs.mkdirSync(path.dirname(binPath), { recursive: true });
      fs.copyFileSync(process.execPath, binPath);
      // POSIX 上先剥掉执行位，逼启动器走 best-effort chmod——否则 spawn 会 EACCES。
      if (!isWindows) fs.chmodSync(binPath, 0o644);
    }
  }

  const probe = path.join(root, "probe.cjs");
  fs.writeFileSync(
    probe,
    [
      '"use strict";',
      "const hang = process.argv.includes(\"--hang\");",
      // --hang 时先装 SIGTERM 处理器，再把 JSON 打出来：测试读到第一行就说明处理器已就位，
      // 不会出现「信号先于 handler 注册」的竞态。
      "if (hang) {",
      "  process.on(\"SIGTERM\", () => {",
      // 写回调里才自杀：管道是非阻塞的，直接 fs.writeSync 可能 EAGAIN 丢标记。
      "    process.stdout.write(\"PROBE_SIGTERM\\n\", () => {",
      "      process.removeAllListeners(\"SIGTERM\");",
      "      process.kill(process.pid, \"SIGTERM\");",
      "    });",
      "  });",
      "}",
      "process.stdout.write(JSON.stringify({",
      "  argv: process.argv.slice(2),",
      "  launcher: process.env.SPECRUNE_LAUNCHER ?? null,",
      "}) + \"\\n\");",
      "if (process.env.SPECRUNE_TEST_EXIT) process.exit(Number(process.env.SPECRUNE_TEST_EXIT));",
      "if (hang) setInterval(() => {}, 1000);",
      "",
    ].join("\n"),
  );

  return { root, parentDir, probe };
}

function launcherPath(tree) {
  return path.join(tree.parentDir, "bin", "specrune.js");
}

function runLauncher(tree, args, env = {}) {
  return spawnSync(process.execPath, [launcherPath(tree), ...args], {
    encoding: "utf8",
    env: { ...process.env, ...env },
  });
}

const launcherTests = currentTarget ? {} : { skip: `当前平台 ${process.platform}-${process.arch} 不在支持矩阵内` };

test("启动器透传参数、继承 stdio、注入 SPECRUNE_LAUNCHER", launcherTests, (t) => {
  const tree = makeLauncherTree(t);
  const args = [tree.probe, "alpha", "--beta=1", "带空格 的值"];

  const result = runLauncher(tree, args);
  assert.equal(result.status, 0, result.stderr);

  // 能读到子进程 stdout 本身就说明 stdio 是继承的（管道被吞则这里为空）。
  const payload = JSON.parse(result.stdout.trim());
  assert.deepEqual(payload.argv, ["alpha", "--beta=1", "带空格 的值"]);
  assert.equal(payload.launcher, "npm");
});

const goalTests = {
  skip: !["darwin", "linux"].includes(process.platform) && "原生 Goal 使用 POSIX 目录锁",
};

function makeGoalLauncherTree(t) {
  const tree = makeLauncherTree(t, { withBinary: false });
  fs.chmodSync(launcherPath(tree), 0o755);
  const cli = path.join(tree.root, "node_modules", currentTarget.package, currentTarget.binary);
  fs.mkdirSync(path.dirname(cli), { recursive: true });
  if (process.env.SPECRUNE_TEST_BIN) fs.copyFileSync(process.env.SPECRUNE_TEST_BIN, cli);
  else {
    const build = spawnSync("go", ["build", "-o", cli, "./cmd/specrune"], {
      cwd: path.join(npmDir, "..", "core"), encoding: "utf8",
    });
    assert.equal(build.status, 0, build.stderr);
  }
  return { ...tree, cli };
}

for (const source of ["npm", "native"]) {
  test(`bundle --cli 导出的 Goal Hook 只识别选定的 ${source} 入口和常规命令`, goalTests, (t) => {
    const tree = makeGoalLauncherTree(t);
    const root = fs.realpathSync(tree.root);
    const selected = path.join(tree.root, "selected tool");
    const other = path.join(tree.root, "other", "selected tool");
    fs.symlinkSync(source === "npm" ? launcherPath(tree) : tree.cli, selected);
    fs.mkdirSync(path.dirname(other));
    fs.symlinkSync(process.execPath, other);
    const out = path.join(root, "bundle");
    const options = {
      cwd: root, encoding: "utf8", timeout: 10_000,
      env: { PATH: path.dirname(process.execPath), HOME: root, USERPROFILE: root, SPECRUNE_NO_UPDATE: "1", SPECRUNE_BIN: other },
    };
    const bin = path.join(npmDir, "..", "plugins/codex/bin/specrune-codex.mjs");
    const exported = spawnSync(process.execPath, [bin, "bundle", "--out", out, "--cli", selected], options);
    assert.equal(exported.status, 0, exported.stderr);
    const hook = readJson(path.join(out, "hooks/hooks.json")).hooks.PreToolUse[0].hooks[0].command;
    const session = "test-thread";
    const digest = createHash("sha256").update(session).digest("hex");
    const receipt = path.join(root, ".specrune/.runtime/codex-goal", digest + ".json");
    fs.mkdirSync(path.dirname(receipt), { recursive: true });
    writeJson(receipt, { phase: "running", contextKey: "codex_" + session });
    for (const [command, deny] of [
      [`"${selected}" task finish`, true],
      [`"${selected}" task archive --help`, false],
      [`"${other}" task finish`, false],
      ["specrune task finish", true],
      [`"${launcherPath(tree)}" task finish`, true],
      [`"${tree.cli}" task finish`, true],
    ]) {
      const input = JSON.stringify({
        hook_event_name: "PreToolUse", tool_name: "Bash", cwd: root, session_id: session, tool_input: { command },
      });
      const result = spawnSync("/bin/sh", ["-c", hook], { ...options, input });
      assert.equal(result.status, 0, result.stderr);
      if (!deny) assert.equal(result.stdout, "", command);
      else {
        const decision = JSON.parse(result.stdout || "{}").hookSpecificOutput;
        assert.equal(decision?.permissionDecision, "deny", command);
        if (source === "npm") assert.ok(decision.permissionDecisionReason.includes(fs.realpathSync(tree.cli)));
      }
    }
  });
}

test("npm 启动器只给安装锁传递目录，退出后安装器继续持锁", goalTests, (t) => {
  const tree = makeGoalLauncherTree(t);
  const { cli } = tree;
  const lock = (bin, fd, ...args) => spawnSync(bin, [...args, "goal", "_install-lock"], {
    cwd: tree.root, encoding: "utf8", timeout: 10_000,
    env: { PATH: process.env.PATH, HOME: tree.root, SPECRUNE_NO_UPDATE: "1" },
    stdio: ["ignore", "pipe", "pipe", fd],
  });
  const missing = runLauncher(tree, ["goal", "_install-lock"], { HOME: tree.root, SPECRUNE_NO_UPDATE: "1" });
  assert.equal(missing.status, 1);
  assert.equal(missing.stdout, "");
  assert.match(missing.stderr, /安装锁/);
  assert.doesNotMatch(missing.stderr, /\n\s+at /);
  const owner = fs.openSync(tree.root, "r");
  const other = fs.openSync(tree.root, "r");
  t.after(() => fs.closeSync(other));
  try {
    const viaNpm = lock(process.execPath, owner, launcherPath(tree));
    assert.equal(viaNpm.status, 0, viaNpm.stderr);
    assert.equal(viaNpm.stdout.trim(), "locked");
    assert.equal(lock(cli, other).status, 1, "真实 CLI 必须与 npm 入口互斥");
  } finally {
    fs.closeSync(owner);
  }
  assert.equal(lock(cli, other).status, 0, "安装器关闭目录后必须释放锁");
});

test("启动器逐字透传退出码", launcherTests, (t) => {
  const tree = makeLauncherTree(t);

  const result = runLauncher(tree, [tree.probe], { SPECRUNE_TEST_EXIT: "42" });
  assert.equal(result.status, 42);
});

test("缺平台包时报可操作错误并退出 1", launcherTests, (t) => {
  const tree = makeLauncherTree(t, { withPlatform: false });

  const result = runLauncher(tree, [tree.probe]);
  assert.equal(result.status, 1);
  assert.ok(result.stderr.includes(currentTarget.package), result.stderr);
  assert.match(result.stderr, /--omit=optional/);
  assert.match(result.stderr, new RegExp(`npm i -g specrune@${LAUNCHER_VERSION.replace(/\./g, "\\.")}`));
  assert.doesNotMatch(result.stderr, /\n\s+at .*launcher\.js/, "报错不要以堆栈收场");
});

test("平台包版本不一致时报可操作错误", launcherTests, (t) => {
  const tree = makeLauncherTree(t, { platformVersion: "9.9.9", withBinary: false });

  const result = runLauncher(tree, [tree.probe]);
  assert.equal(result.status, 1);
  assert.ok(result.stderr.includes("9.9.9"), result.stderr);
  assert.ok(result.stderr.includes(LAUNCHER_VERSION), result.stderr);
  assert.match(result.stderr, /npm i -g specrune@latest/);
  assert.doesNotMatch(result.stderr, /\n\s+at .*launcher\.js/, "报错不要以堆栈收场");
});

test(
  "启动器把终止信号透传给子进程，并以同一信号退出",
  {
    skip: isWindows ? "Windows 没有 POSIX 信号语义，命令行里也拿不到 signal 退出状态" : false,
    // 转发一旦坏了（子进程收不到信号）就永远等不到 close；不给上限会把整套测试挂死。
    timeout: 15_000,
  },
  async (t) => {
    const tree = makeLauncherTree(t);
    // detached：让启动器自成进程组。转发一旦坏掉，子进程会成孤儿并攥住 stdout 管道，
    // 单杀启动器 PID 关不掉它，整套测试会永远等不到 close——清理必须连组端。
    const child = spawn(process.execPath, [launcherPath(tree), tree.probe, "--hang"], {
      stdio: ["ignore", "pipe", "inherit"],
      detached: true,
    });
    let stdout = "";
    child.stdout.setEncoding("utf8");
    child.stdout.on("data", (chunk) => {
      stdout += chunk;
    });
    t.after(() => {
      try {
        process.kill(-child.pid, "SIGKILL");
      } catch {
        // 进程组已空
      }
    });

    // 等子进程真的跑起来再发信号：太早会打在启动器注册 handler 之前。
    await new Promise((resolve, reject) => {
      child.stdout.once("data", resolve);
      child.once("error", reject);
    });

    child.kill("SIGTERM");
    const [code, signal] = await new Promise((resolve) => {
      child.once("close", (exitCode, exitSignal) => resolve([exitCode, exitSignal]));
    });

    // 只断言「启动器死于 SIGTERM」等于没测转发：完全不转发时它自己也会被信号打死。
    // PROBE_SIGTERM 是子进程收到转发后才写的，才是真正的覆盖。
    assert.match(stdout, /PROBE_SIGTERM/, "启动器没有把 SIGTERM 转发给子进程");
    assert.equal(signal, "SIGTERM", `退出码 ${code}（期望被 SIGTERM 终止）`);
  },
);

// 产物上那条 `dependencies.specrune === undefined` 断言能发现「这次带了」，但它对两个问题
// 无话可说：守卫本身是否还拒绝（有人把守卫删了，产物断言碰巧还绿），以及失败发生在哪——
// 依赖被加回 package.json 时，如果校验跑在 prepareOutDir() 之后，上一轮的 dist 已经被抹了。
// 所以这条契约单独钉两次：先钉守卫本身（含不误判），再钉「真实入口 stage() 真会因它失败，
// 并且在清空输出目录之前失败」——只测导出的守卫等于没测接线，删掉调用点也全绿。
test("assertNoBundledCoreDependency 接受无依赖、拒绝带 specrune 依赖", () => {
  assert.throws(
    () => assertNoBundledCoreDependency({ name: "specrune-pi", dependencies: { specrune: "^1.2.3" } }),
    /specrune-pi 声明了 dependencies\.specrune/,
  );
  // 只是不声明时不能误判：有别的依赖是合法的。
  assert.doesNotThrow(() => assertNoBundledCoreDependency({ name: "specrune-pi" }));
  assert.doesNotThrow(() =>
    assertNoBundledCoreDependency({ name: "specrune-pi", dependencies: { lodash: "^4.0.0" } }),
  );
});

test("插件包声明 dependencies.specrune 时 stage 失败且不动已有产物", (t) => {
  const { artifactsDir, outDir } = fakeStageInputs(t);
  // 先让 outDir 里有一个带标记的旧产物：stage 会清空它，除非前置校验先拦下来。
  const sentinel = path.join(outDir, "keep-me.txt");
  fs.mkdirSync(outDir, { recursive: true });
  fs.writeFileSync(path.join(outDir, ".specrune-npm-stage"), "{}\n");
  fs.writeFileSync(sentinel, "上一轮的产物\n");

  assert.throws(
    () =>
      stage({
        tag: `v${LAUNCHER_VERSION}`,
        artifactsDir,
        outDir,
        pluginManifests: [
          {
            sourceDir: path.join(npmDir, "..", "plugins", "pi"),
            manifest: { name: "specrune-pi", dependencies: { specrune: "^1.2.3" } },
          },
        ],
      }),
    /specrune-pi 声明了 dependencies\.specrune/,
  );
  assert.ok(fs.existsSync(sentinel), "前置校验必须在清空输出目录之前失败");
});
