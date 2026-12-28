#!/usr/bin/env node
// 从 task release 的 6 个平台产物与 plugins/ 的 4 个安装器生成 11 个 npm 包
// （父包 + 6 个平台包 + 4 个插件包）到 dist/npm/。
//
// 版本唯一来源是 git tag：包版本去掉开头的 v，产物名保留 v（与 Taskfile 的
// specrune_{{.VERSION}}_<goos>_<goarch> 逐字对应）。
//
// 用法：
//   node npm/stage.mjs --tag v0.8.0 [--artifacts bin] [--out dist/npm]

import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

import launcher from "./cli/lib/launcher.js";
import { buildGoal } from "../plugins/codex/build-goal.mjs";
import { readPluginManifests } from "./plugin-packages.mjs";

const { TARGETS } = launcher;

const npmDir = path.dirname(fileURLToPath(import.meta.url));
const repoRoot = path.dirname(npmDir);
const templateDir = path.join(npmDir, "cli");
const licenseFile = path.join(repoRoot, "LICENSE");

const SEMVER = /^\d+\.\d+\.\d+(?:-[0-9A-Za-z-]+(?:\.[0-9A-Za-z-]+)*)?$/;
// 只有带这个标记的目录才允许被 stage 清空。没有标记的非空目录一律拒绝，
// 避免 `--out .`、`--out ~` 这类手误把用户目录删掉。
const STAGE_MARKER = ".specrune-npm-stage";

function usage() {
  return [
    "用法: node npm/stage.mjs --tag v0.8.0 [--artifacts <dir>] [--out <dir>]",
    "",
    "  --tag        git tag（含 v 前缀），决定包版本与产物文件名后缀",
    "  --artifacts  平台产物目录，默认 <repo>/bin",
    "  --out        输出目录，默认 <repo>/dist/npm",
  ].join("\n");
}

function parseArgs(argv) {
  const options = {
    tag: null,
    artifactsDir: path.join(repoRoot, "bin"),
    outDir: path.join(repoRoot, "dist", "npm"),
  };

  for (let i = 0; i < argv.length; i += 1) {
    const arg = argv[i];
    const value = () => {
      const next = argv[i + 1];
      if (next === undefined || next.startsWith("--")) throw new Error(`${arg} 缺少取值`);
      i += 1;
      return next;
    };

    switch (arg) {
      case "--tag":
        options.tag = value();
        break;
      case "--artifacts":
        options.artifactsDir = path.resolve(value());
        break;
      case "--out":
        options.outDir = path.resolve(value());
        break;
      case "-h":
      case "--help":
        options.help = true;
        break;
      default:
        throw new Error(`未知参数 ${arg}`);
    }
  }

  return options;
}

function normalizeTag(tag) {
  if (!tag) throw new Error("缺少 --tag（例如 --tag v0.8.0）");
  if (!tag.startsWith("v")) {
    throw new Error(
      `tag 必须以 v 开头：${tag}。产物名是 specrune_<tag>_<goos>_<goarch>，与 git tag 逐字对应。`,
    );
  }
  const version = tag.slice(1);
  if (!SEMVER.test(version)) throw new Error(`tag 不是合法的语义化版本：${tag}`);
  return version;
}

function artifactName(target, tag) {
  const suffix = target.goos === "windows" ? ".exe" : "";
  return `specrune_${tag}_${target.goos}_${target.goarch}${suffix}`;
}

function writeJson(file, value) {
  fs.writeFileSync(file, `${JSON.stringify(value, null, 2)}\n`);
}

function copyEntry(fromDir, toDir, entry) {
  const source = path.join(fromDir, entry);
  if (!fs.existsSync(source)) return;
  fs.cpSync(source, path.join(toDir, entry), { recursive: true });
}

// npm 只自动收录包根目录的 LICENSE；根仓库那一份不会被打进 npm/cli 的 tarball，
// 所以每个产物目录都要各放一份。
function copyLicense(dir) {
  fs.copyFileSync(licenseFile, path.join(dir, "LICENSE"));
}

function makeExecutable(file) {
  if (process.platform === "win32") return;
  try {
    fs.chmodSync(file, 0o755);
  } catch {
    // 执行位由 npm 在链接 bin 时恢复；构建机上 chmod 失败不阻断打包。
  }
}

function assertSafeOutDir(outDir, artifactsDir) {
  const inside = (parent, child) => {
    const rel = path.relative(parent, child);
    return rel === "" || (!rel.startsWith("..") && !path.isAbsolute(rel));
  };

  if (inside(outDir, repoRoot)) {
    throw new Error(`--out 不能是仓库根或其上级目录：${outDir}`);
  }
  if (inside(npmDir, outDir)) {
    throw new Error(`--out 不能落在 npm 源码目录里：${outDir}`);
  }
  if (inside(outDir, artifactsDir) || inside(artifactsDir, outDir)) {
    throw new Error(`--out 与 --artifacts 不能互相包含：${outDir}`);
  }
}

function prepareOutDir(outDir) {
  if (fs.existsSync(outDir)) {
    const entries = fs.readdirSync(outDir);
    if (entries.length > 0 && !fs.existsSync(path.join(outDir, STAGE_MARKER))) {
      throw new Error(
        [
          `输出目录非空，且不是上一次 stage 的产物：${outDir}`,
          "为防误删，请手动清理或换一个 --out。",
        ].join("\n"),
      );
    }
    fs.rmSync(outDir, { recursive: true, force: true });
  }
  fs.mkdirSync(outDir, { recursive: true });
  // 先写空清单占住标记：中途失败时目录仍可被下一次 stage 安全清理。
  writeJson(path.join(outDir, STAGE_MARKER), { version: null, packages: [] });
}

// 插件包没有 files 白名单时的兜底：整包复制，但测试与依赖不会进安装产物。
const PLUGIN_FALLBACK_IGNORES = new Set(["node_modules", "test", "tests"]);

// 插件包分两类发布形态：
//
//   · 标准组合包（dsh）：由 DSH 插件管理器装进 profile，声明
//     `dependencies.specrune = <tag 版本>`，CLI 二进制随依赖树落地。它没有安装器，
//     平台表在自己的 locate.js 里，所以不复制共享安装核心。
//   · 安装器包（其余四个）：不声明 specrune 依赖，共享安装核心与平台表随包复制成
//     `lib/`，安装器从自身包里 import 这两份副本。
//
// 名单按 npm 包名而不是源目录：产物断言与 publish 都只认包名。
const BUNDLE_PACKAGES = new Set(["specrune-dsh-host"]);

// 共享安装核心与平台表的仓库内唯一出处。安装器包发布时复制成
// `lib/installer-core.mjs` 与 `lib/platforms.cjs`。
// 两件事必须同时成立，缺一件就只会在发布后才露：
//   1. 插件 package.json 的 `files` 要包含 `lib`，否则 `npm pack` 直接丢掉这个目录；
//   2. stage 要真的把文件放进去，否则白名单里列了一个空目录。
// 所以这里复制、`npm/stage.test.mjs` 同时断言字节一致与白名单包含 `lib`。
const SHARED_LIB_RELS = [
  path.join("lib", "installer-core.mjs"),
  path.join("lib", "platforms.cjs"),
  ...["goal-runner.mjs", "goal-work.mjs", "goal-control.mjs", "goal-review.mjs", "goal-plan.mjs"].map(file => path.join("lib", file)),
];

function copySharedLib(sourceDir, dir) {
  for (const rel of SHARED_LIB_RELS) {
    const from = path.join(sourceDir, "..", "..", "npm", "cli", rel);
    if (!fs.existsSync(from)) {
      throw new Error(`缺少共享安装核心：${from}\n插件包不能在没有 ${rel} 的情况下发布。`);
    }
    const to = path.join(dir, rel);
    fs.mkdirSync(path.dirname(to), { recursive: true });
    fs.copyFileSync(from, to);
  }
}

function binPaths(bin) {
  if (!bin) return [];
  return typeof bin === "string" ? [bin] : Object.values(bin);
}

// 安装器包绝不声明 specrune 依赖：CLI 是机器上的全局共享二进制，由安装器补齐。
// 组合包（dsh）相反——它靠这条依赖把 CLI 装进自己的依赖树（见 BUNDLE_PACKAGES）。
// 导出它是为了让这条契约能单独钉住：
// 失败必须发生在清空输出目录之前，否则一次手滑的 package.json 能把上一轮 dist 抹掉。
// （产物断言自己也能发现依赖回退，但它对「何时失败」无话可说。）
export function assertNoBundledCoreDependency(manifest) {
  if (manifest.dependencies && Object.prototype.hasOwnProperty.call(manifest.dependencies, "specrune")) {
    throw new Error(
      `${manifest.name} 声明了 dependencies.specrune：安装器包不自带 CLI（全局共享一份），` +
        "请删除这条依赖；只有标准组合包（specrune-dsh-host）才声明它。",
    );
  }
}

function stagePlugin({ sourceDir, manifest, version, outDir }) {
  const dir = path.join(outDir, manifest.name);
  fs.mkdirSync(dir, { recursive: true });

  // files 是 npm 的发布白名单；没有它时按 npm 的口径整包复制，只排除不该发布的目录。
  const entries = Array.isArray(manifest.files)
    ? manifest.files
    : fs.readdirSync(sourceDir).filter((entry) => !PLUGIN_FALLBACK_IGNORES.has(entry));
  for (const entry of entries) {
    // Goal 按发布标签重新构建，不能带入开发机上次生成的 native 目录。
    if (manifest.name === "specrune-codex" && entry === "native") continue;
    copyEntry(sourceDir, dir, entry);
  }
  if (manifest.name === "specrune-codex") buildGoal(dir, version);

  const pkg = { ...manifest, version };
  // 源包若被标了 private，产物也要能发布；这里和父包一样防御性摘掉。
  delete pkg.private;
  if (BUNDLE_PACKAGES.has(manifest.name)) {
    // 精确版本（不带 ^）：组合包与 CLI 同源同发，范围会让宿主里跑上另一代二进制。
    pkg.dependencies = { ...(manifest.dependencies ?? {}), specrune: version };
  }
  writeJson(path.join(dir, "package.json"), pkg);
  // 组合包没有安装器，不复制共享核心；平台表在它的 locate.js 里。
  if (!BUNDLE_PACKAGES.has(manifest.name)) copySharedLib(sourceDir, dir);
  copyLicense(dir);

  for (const binPath of binPaths(pkg.bin)) makeExecutable(path.join(dir, binPath));
  return dir;
}

function stageParent({ version, outDir, template }) {
  const dir = path.join(outDir, template.name);
  fs.mkdirSync(dir, { recursive: true });

  for (const entry of template.files ?? []) copyEntry(templateDir, dir, entry);

  const optionalDependencies = {};
  for (const target of Object.values(TARGETS)) optionalDependencies[target.package] = version;

  const pkg = { ...template, version, optionalDependencies };
  // 源模板标了 private，防止有人在 npm/cli 里直接 publish 出 0.0.0 模板；
  // 产物必须可发布，所以这里摘掉。漏摘的代价是发布直接失败，不会发出半成品。
  delete pkg.private;
  writeJson(path.join(dir, "package.json"), pkg);
  copyLicense(dir);
  makeExecutable(path.join(dir, "bin", "specrune.js"));
  return dir;
}

function stagePlatform({ target, version, artifactPath, outDir, template }) {
  const dir = path.join(outDir, target.package);
  const binPath = path.join(dir, target.binary);
  fs.mkdirSync(path.dirname(binPath), { recursive: true });
  fs.copyFileSync(artifactPath, binPath);
  makeExecutable(binPath);

  // 平台包刻意不写 exports：启动器用 require.resolve("<pkg>/package.json") 定位包目录。
  writeJson(path.join(dir, "package.json"), {
    name: target.package,
    version,
    description: `SpecRune 原生二进制（${target.os}-${target.cpu}）。请安装 specrune，不要直接安装本包。`,
    os: [target.os],
    cpu: [target.cpu],
    preferUnplugged: true,
    // bin 只用于让 npm 恢复可执行位。键刻意不叫 specrune：平台包被全局安装时
    // 不能与父包的同名 shim 抢链接，否则启动器可能被覆盖、丢掉 SPECRUNE_LAUNCHER=npm。
    bin: { "specrune-native": target.binary },
    files: ["bin"],
    license: template.license,
    repository: { type: template.repository.type, url: template.repository.url },
  });
  copyLicense(dir);
  return dir;
}

// pluginManifests 只是测试句柄：默认从仓库读，测试用它能造一份「把依赖加回去」的
// 清单去跑真实入口，从而验证守卫不但存在、而且接在清空输出目录之前。
export function stage({ tag, artifactsDir, outDir, pluginManifests }) {
  const version = normalizeTag(tag);
  const template = JSON.parse(fs.readFileSync(path.join(templateDir, "package.json"), "utf8"));
  if (!fs.existsSync(licenseFile)) throw new Error(`缺少许可证文件：${licenseFile}`);

  const artifacts = [];
  const missing = [];
  for (const target of Object.values(TARGETS)) {
    const name = artifactName(target, tag);
    const file = path.join(artifactsDir, name);
    if (fs.existsSync(file)) artifacts.push({ target, file });
    else missing.push(name);
  }

  if (missing.length > 0) {
    const lines = [
      `缺少 ${missing.length}/${Object.keys(TARGETS).length} 个平台产物，未生成任何包：`,
      ...missing.map((name) => `  ${path.join(artifactsDir, name)}`),
      "先跑 task release 生成全部平台产物。",
    ];
    throw new Error(lines.join("\n"));
  }

  assertSafeOutDir(outDir, artifactsDir);

  // 先读插件清单再清空输出目录：源清单损坏时不要留下一个被清空一半的 dist。
  // 新契约的前置校验也放在这里，同一个理由：把依赖加回 package.json 的代价
  // 不该是「dist 被清空后才发现」。
  const plugins = pluginManifests ?? readPluginManifests(repoRoot);
  for (const { manifest } of plugins) {
    if (!BUNDLE_PACKAGES.has(manifest.name)) assertNoBundledCoreDependency(manifest);
  }
  prepareOutDir(outDir);

  const dirs = [stageParent({ version, outDir, template })];
  for (const { target, file } of artifacts) {
    dirs.push(stagePlatform({ target, version, artifactPath: file, outDir, template }));
  }
  for (const { dir: sourceDir, manifest } of plugins) {
    dirs.push(stagePlugin({ sourceDir, manifest, version, outDir }));
  }

  // 标记文件同时充当产物清单：publish 只认 stage 写下的包名，不回读仓库源码，
  // 这样 `--dir` 指向任意 stage 产物时发布计划仍然正确。
  writeJson(path.join(outDir, STAGE_MARKER), {
    version,
    packages: dirs.map((dir) => path.basename(dir)),
  });
  return { version, dirs };
}

function main(argv) {
  let options;
  try {
    options = parseArgs(argv);
  } catch (error) {
    process.stderr.write(`specrune stage: ${error.message}\n${usage()}\n`);
    process.exitCode = 1;
    return;
  }

  if (options.help) {
    process.stdout.write(`${usage()}\n`);
    return;
  }

  try {
    const { version, dirs } = stage(options);
    process.stdout.write(
      [
        `已生成 ${dirs.length} 个包（版本 ${version}）→ ${options.outDir}`,
        ...dirs.map((dir) => `  ${path.basename(dir)}`),
      ].join("\n") + "\n",
    );
  } catch (error) {
    process.stderr.write(`specrune stage: ${error.message}\n`);
    process.exitCode = 1;
  }
}

if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  main(process.argv.slice(2));
}
