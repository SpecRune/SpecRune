#!/usr/bin/env node
// 把 npm/stage.mjs 生成的 12 个包发布到 npm：6 个平台包与 5 个插件包按包名排序，
// 父包 specrune 最后。插件包与平台包互不依赖，排序只是为了输出稳定。
//
// 幂等靠 registry 查询而不是本地状态：发布前跑 `npm view <pkg>@<version>`，
// 版本已存在就跳过。发布中断后重跑同一条命令即可补齐，不会重复发版本。
//
// 用法：
//   node npm/publish.mjs [--dir dist/npm] [--tag latest] [--dry-run]

import { spawnSync } from "node:child_process";
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const npmDir = path.dirname(fileURLToPath(import.meta.url));
const repoRoot = path.dirname(npmDir);

const STAGE_MARKER = ".specrune-npm-stage";
// stage 的固定产物数：父包 + 6 个平台包 + 5 个插件包。清单缺项意味着 stage
// 不完整，不能让它悄悄少发几个包。
const EXPECTED_PACKAGE_COUNT = 12;

// npm 在 `npm publish` 里用 `semver.validRange(tag)` 拒掉能被当成版本范围的 tag。
// 这里不引入 semver 依赖，用等价的保守规则：首字符必须是字母（1.2.3、2024 这类
// 部分版本都会被 semver 认成范围），且只允许 URL 安全的标签字符。
// 字母开头的范围只剩通配分段（x / X / x.x / vx / vx.x）和 v 前缀的部分版本
// （v1 / v1.2 / v1.2.3）。semver 只认小写 v 前缀（`vx` 是范围，`Vx` 不是），
// 这里按同一口径判断，避免误拒 npm 本来接受的合法标签。
const DIST_TAG = /^[A-Za-z][A-Za-z0-9._-]*$/;
const WILDCARD_RANGE = /^(?:x|X|\*)(?:\.(?:x|X|\*))*$/;

function looksLikeSemverRange(tag) {
  if (/^v\d/.test(tag)) return true;
  if (WILDCARD_RANGE.test(tag)) return true;
  return tag.startsWith("v") && WILDCARD_RANGE.test(tag.slice(1));
}

function usage() {
  return [
    "用法: node npm/publish.mjs [--dir <dist/npm>] [--tag <dist-tag>] [--dry-run]",
    "",
    "  --dir         stage 产物目录，默认 <repo>/dist/npm",
    "  --tag         dist-tag，默认 latest；预发布版本应由 CI 传 next",
    "  --dry-run     只打印发布计划，不查 registry、不执行 npm publish",
  ].join("\n");
}

export function normalizeDistTag(tag) {
  if (typeof tag !== "string" || tag.trim() === "") {
    throw new Error("缺少 --tag：dist-tag 不能为空，例如 latest / next / beta.1");
  }
  const value = tag.trim();
  if (!DIST_TAG.test(value) || looksLikeSemverRange(value)) {
    throw new Error(
      [
        `非法 dist-tag：${tag}`,
        "npm 拒绝把合法 semver 范围当成 dist-tag（例如 1.2.3、v1.2.3、x.x、^1、*）。",
        "改用不以数字开头的标签名：latest / next / beta.1 / rc-1。",
      ].join("\n"),
    );
  }
  return value;
}

export function parseArgs(argv) {
  const options = {
    dir: path.join(repoRoot, "dist", "npm"),
    tag: "latest",
    dryRun: false,
    help: false,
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
      case "--dir":
        options.dir = path.resolve(value());
        break;
      case "--tag":
        options.tag = normalizeDistTag(value());
        break;
      case "--dry-run":
        options.dryRun = true;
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

function readPackage(pkgDir, pkgName) {
  const file = path.join(pkgDir, "package.json");
  if (!fs.existsSync(file)) {
    throw new Error(
      [
        `缺少包 ${pkgName}：${file}`,
        "先跑 node npm/stage.mjs --tag <tag> 生成全部 12 个包。",
      ].join("\n"),
    );
  }
  try {
    return JSON.parse(fs.readFileSync(file, "utf8"));
  } catch (error) {
    throw new Error(`${file} 不是合法 JSON：${error.message}`);
  }
}

function stagePackage(dir, name, parent) {
  const pkgDir = path.join(dir, name);
  const pkg = readPackage(pkgDir, name);
  if (pkg.name !== name) {
    throw new Error(
      `${path.join(pkgDir, "package.json")} 的 name 是 ${pkg.name}，期望 ${name}。`,
    );
  }
  if (pkg.version !== parent.version) {
    throw new Error(
      [
        `${name} 的版本 ${pkg.version} 与父包 ${parent.name}@${parent.version} 不一致。`,
        "重跑 node npm/stage.mjs --tag <tag> 生成同一版本的全部包。",
      ].join("\n"),
    );
  }
  return pkg;
}

function readStageManifest(dir) {
  const file = path.join(dir, STAGE_MARKER);
  if (!fs.existsSync(file)) {
    throw new Error(
      [
        `${dir} 不是 npm/stage.mjs 的产物：缺少 ${STAGE_MARKER}`,
        "先跑 node npm/stage.mjs --tag <tag> 生成全部 12 个包。",
      ].join("\n"),
    );
  }

  let manifest;
  try {
    manifest = JSON.parse(fs.readFileSync(file, "utf8"));
  } catch {
    throw new Error(
      [
        `${file} 不是当前版本 stage 写下的清单。`,
        "重跑 node npm/stage.mjs --tag <tag> 生成全部 12 个包（不要手工创建标记文件）。",
      ].join("\n"),
    );
  }
  if (!Array.isArray(manifest.packages) || manifest.packages.length === 0) {
    throw new Error(
      [
        `${file} 的 packages 清单为空：stage 没有完成。`,
        "重跑 node npm/stage.mjs --tag <tag> 生成全部 12 个包。",
      ].join("\n"),
    );
  }
  return manifest;
}

export function buildPlan(dir) {
  const parentDir = path.join(dir, "specrune");
  const parent = readPackage(parentDir, "specrune");
  if (!parent.version) throw new Error(`${path.join(parentDir, "package.json")} 缺少 version`);

  const stage = readStageManifest(dir);
  if (stage.version !== parent.version) {
    throw new Error(
      [
        `${path.join(dir, STAGE_MARKER)} 记录的版本 ${stage.version} 与父包 ${parent.name}@${parent.version} 不一致。`,
        "重跑 node npm/stage.mjs --tag <tag> 生成同一版本的全部包。",
      ].join("\n"),
    );
  }
  if (stage.packages.length !== EXPECTED_PACKAGE_COUNT) {
    throw new Error(
      [
        `stage 清单应有 ${EXPECTED_PACKAGE_COUNT} 个包（父包 + 6 个平台包 + 5 个插件包），实际 ${stage.packages.length} 个：`,
        ...stage.packages.map((name) => `  ${name}`),
        "重跑 node npm/stage.mjs --tag <tag> 生成全部 12 个包。",
      ].join("\n"),
    );
  }
  if (!stage.packages.includes(parent.name)) {
    throw new Error(
      `${path.join(dir, STAGE_MARKER)} 的包清单缺少父包 ${parent.name}。重跑 node npm/stage.mjs --tag <tag>。`,
    );
  }

  const optional = parent.optionalDependencies ?? {};
  const platformNames = Object.keys(optional).sort();
  if (platformNames.length === 0) {
    throw new Error(
      [
        "父包 optionalDependencies 为空：stage 产物不完整。",
        "重跑 node npm/stage.mjs --tag <tag> 再发布。",
      ].join("\n"),
    );
  }

  for (const name of platformNames) {
    stagePackage(dir, name, parent);
    if (optional[name] !== parent.version) {
      throw new Error(
        [
          `父包 optionalDependencies.${name} 是 ${optional[name]}，与父包版本 ${parent.version} 不一致。`,
          "发布出去的父包会依赖不存在的平台包版本；重跑 node npm/stage.mjs --tag <tag> 生成同一版本的全部包。",
        ].join("\n"),
      );
    }
  }

  // 插件包不在父包的 optionalDependencies 里（安装器独立分发），从 stage 清单里
  // 减去父包与平台包即可得到。版本仍逐包校验，防止清单与目录内容漂移。
  const pluginNames = stage.packages
    .filter((name) => name !== parent.name && !optional[name])
    .sort();
  for (const name of pluginNames) stagePackage(dir, name, parent);

  const names = [...platformNames, ...pluginNames].sort();
  return {
    version: parent.version,
    items: [
      ...names.map((name) => ({
        name,
        version: parent.version,
        dir: path.join(dir, name),
        parent: false,
      })),
      { name: parent.name, version: parent.version, dir: parentDir, parent: true },
    ],
  };
}

export function formatPlan(plan, { dir, tag }) {
  return [
    `发布计划（版本 ${plan.version}，dist-tag ${tag}）→ ${dir}`,
    ...plan.items.map(
      (item, index) =>
        `  ${index + 1}. ${item.name}@${item.version}${item.parent ? "（父包，最后发布）" : ""}`,
    ),
    "dry-run：未查询 registry，也未执行 npm publish。",
  ].join("\n");
}

function resolveNpmCli() {
  const candidates = [];
  // npm run 下 npm_execpath 直接给出 CLI 入口；别的包管理器（pnpm/yarn）也会设
  // 同名变量，只认 npm-cli.js，避免发布脚本被换成别的客户端。
  if (process.env.npm_execpath && /(?:^|[\\/])npm-cli\.js$/.test(process.env.npm_execpath)) {
    candidates.push(process.env.npm_execpath);
  }
  const execDir = path.dirname(process.execPath);
  candidates.push(
    path.join(execDir, "node_modules", "npm", "bin", "npm-cli.js"),
    path.join(execDir, "..", "lib", "node_modules", "npm", "bin", "npm-cli.js"),
  );

  for (const candidate of candidates) {
    try {
      if (fs.statSync(candidate).isFile()) return candidate;
    } catch {
      // 继续找下一个候选路径
    }
  }
  return null;
}

function quoteForShell(arg) {
  return `"${arg.replaceAll('"', '""')}"`;
}

function defaultExec(args) {
  const cli = resolveNpmCli();
  // Windows 上 npm 只有 npm.cmd，Node 又不允许直接 spawn .cmd；优先用 node 跑
  // npm-cli.js 绕开 shell 与 .cmd 的引号差异。真的找不到时退回 shell 兜底。
  const result = cli
    ? spawnSync(process.execPath, [cli, ...args], { encoding: "utf8" })
    : spawnSync(["npm", ...args.map(quoteForShell)].join(" "), {
        encoding: "utf8",
        shell: true,
      });

  if (result.error) throw new Error(`无法执行 npm：${result.error.message}`);
  return {
    status: result.status ?? 1,
    stdout: result.stdout ?? "",
    stderr: result.stderr ?? "",
  };
}

function isPublished(item, exec) {
  const spec = `${item.name}@${item.version}`;
  // prefer-online：刚发布完本地缓存可能还是旧 packument，会误判 404。
  const result = exec(["view", spec, "version", "--json", "--prefer-online"]);

  if (result.status !== 0) {
    const output = [result.stdout, result.stderr].filter(Boolean).join("\n").trim();
    // 只有 404 才是「未发布」。网络错误、token 失效等非零退出必须中止，
    // 否则会盲目 publish，把真正的原因埋进一次失败的发布日志里。
    if (/\bE404\b/.test(output)) return false;
    throw new Error(
      [
        `查询 registry 失败：npm view ${spec} version`,
        output,
        "检查网络与 NODE_AUTH_TOKEN；确认 registry 可访问后重跑。",
      ]
        .filter(Boolean)
        .join("\n"),
    );
  }

  const raw = result.stdout.trim();
  if (raw === "") return false;
  let value;
  try {
    value = JSON.parse(raw);
  } catch {
    value = raw;
  }
  const versions = Array.isArray(value) ? value : [value];
  return versions.includes(item.version);
}

// npm CLI 退出码 0 只代表上传请求被接受。registry 可能异步处理（HTTP 202），
// 也可能因 registry 的幽灵 staged bug 把版本卡住：版本永远不出现，重发得到
// 409 Cannot publish over previously staged version（npm/cli#9889）。
// 发布后回查 registry，把这类失败暴露在本机，而不是让坏版本留在线上。
// registry 异步处理官方只说 “may take a few minutes”，2026-11 实测单个包可达 10 分钟，
// 按 15 分钟留余量；等待期间不重发，避免撞上同版本的 staged 冲突。
const VISIBILITY_ATTEMPTS = 60;
const VISIBILITY_INTERVAL_MS = 15000;

function sleepSync(ms) {
  if (ms > 0) Atomics.wait(new Int32Array(new SharedArrayBuffer(4)), 0, 0, ms);
}

function waitUntilVisible(item, exec, verify) {
  const attempts = verify.attempts ?? VISIBILITY_ATTEMPTS;
  const intervalMs = verify.intervalMs ?? VISIBILITY_INTERVAL_MS;
  const sleep = verify.sleep ?? sleepSync;
  for (let i = 0; i < attempts; i += 1) {
    if (isPublished(item, exec)) return true;
    if (i < attempts - 1) sleep(intervalMs);
  }
  return false;
}

function describeFailure(item, result, tag) {
  const output = [result.stdout, result.stderr].filter(Boolean).join("\n").trim();
  if (/previously staged version/i.test(output)) {
    return [
      `发布 ${item.name}@${item.version} 失败：registry 上已有同版本的 staged 记录。`,
      output,
      "可能只是上一个 202 还在异步处理（npm/cli#9889）：先 npm view 确认版本是否已出现。",
      "确认长时间不存在后，再把版本推进到下一个补丁号重发。",
    ]
      .filter(Boolean)
      .join("\n");
  }
  return [
    `发布 ${item.name}@${item.version} 失败（dist-tag ${tag}，退出码 ${result.status}）。`,
    output,
    item.parent
      ? "父包发布失败；修复后重跑同一条命令，已发布的平台包会被跳过。"
      : "父包尚未发布，后续包已停止；修复后重跑同一条命令，已发布的包会被跳过。",
  ]
    .filter(Boolean)
    .join("\n");
}

export function publish({
  dir = path.join(repoRoot, "dist", "npm"),
  tag = "latest",
  dryRun = false,
  exec = defaultExec,
  verify = {},
  log = (line) => process.stdout.write(`${line}\n`),
} = {}) {
  const distTag = normalizeDistTag(tag);
  const plan = buildPlan(dir);

  if (dryRun) {
    log(formatPlan(plan, { dir, tag: distTag }));
    return { plan, published: [], skipped: [] };
  }

  const published = [];
  const skipped = [];
  for (const item of plan.items) {
    if (isPublished(item, exec)) {
      skipped.push(item);
      log(`跳过 ${item.name}@${item.version}：registry 上已存在`);
      continue;
    }

    log(`发布 ${item.name}@${item.version}（dist-tag ${distTag}）…`);
    const result = exec([
      "publish",
      item.dir,
      "--tag",
      distTag,
      "--access",
      "public",
      "--ignore-scripts",
    ]);
    if (result.status !== 0) throw new Error(describeFailure(item, result, distTag));

    if (!waitUntilVisible(item, exec, verify)) {
      const output = [result.stdout, result.stderr].filter(Boolean).join("\n").trim();
      throw new Error(
        [
          `发布 ${item.name}@${item.version} 后 registry 在等待窗口内未出现该版本。`,
          output,
          "可能仍在异步处理：稍后用 npm view 复查，不要立即重发（会撞上 staged 冲突）。",
          "确认长时间不存在后，再把版本推进到下一个补丁号重发。",
        ]
          .filter(Boolean)
          .join("\n"),
      );
    }

    published.push(item);
    log(`已发布 ${item.name}@${item.version}`);
  }

  log(`完成：新发布 ${published.length} 个，已存在跳过 ${skipped.length} 个。`);
  return { plan, published, skipped };
}

function main(argv) {
  let options;
  try {
    options = parseArgs(argv);
  } catch (error) {
    process.stderr.write(`specrune publish: ${error.message}\n${usage()}\n`);
    process.exitCode = 1;
    return;
  }

  if (options.help) {
    process.stdout.write(`${usage()}\n`);
    return;
  }

  try {
    publish(options);
  } catch (error) {
    process.stderr.write(`specrune publish: ${error.message}\n`);
    process.exitCode = 1;
  }
}

if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  main(process.argv.slice(2));
}
