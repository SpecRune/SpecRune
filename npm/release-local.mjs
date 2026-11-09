#!/usr/bin/env node
// 本地发布辅助脚本：Taskfile 的 shell 没有 sha256sum，也不会展开 bin/*，
// 校验和与 gh 文件列表放在 Node 里，Windows / POSIX 走同一条逻辑。
//
// 用法：
//   node npm/release-local.mjs checksums
//   node npm/release-local.mjs github --tag v0.9.0 [--prerelease] [--draft] [--dry-run]
//   node npm/release-local.mjs verify-stage --tag v0.9.0

import { spawnSync } from "node:child_process";
import { createHash } from "node:crypto";
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const npmDir = path.dirname(fileURLToPath(import.meta.url));
const repoRoot = path.dirname(npmDir);
const binDir = path.join(repoRoot, "bin");
const stageDir = path.join(repoRoot, "dist", "npm");
const LICENSE_FILE = "LICENSE";
const CHECKSUMS_FILE = "checksums.txt";
const STAGE_MARKER = ".specrune-npm-stage";
const ARTIFACT_COUNT = 6;
const ARTIFACT_PREFIX = "specrune_";

function usage() {
  return [
    "用法:",
    "  node npm/release-local.mjs checksums",
    "  node npm/release-local.mjs github --tag v0.9.0 [--prerelease] [--draft] [--dry-run]",
    "  node npm/release-local.mjs verify-stage --tag v0.9.0",
    "",
    "  checksums     为 bin/ 下 6 个 specrune_* 产物生成 bin/checksums.txt",
    "  github        创建 GitHub Release 并上传 6 个产物、bin/LICENSE 与 bin/checksums.txt",
    "  verify-stage  校验 dist/npm 的 stage 版本与 tag 一致（发布到 npm 前检查）",
  ].join("\n");
}

function usageError(message) {
  const error = new Error(message);
  error.showUsage = true;
  return error;
}

function readArtifacts() {
  if (!fs.existsSync(binDir) || !fs.statSync(binDir).isDirectory()) {
    throw new Error(`缺少产物目录 ${binDir}：先跑 task release:build。`);
  }
  return fs
    .readdirSync(binDir)
    .filter((name) => name.startsWith(ARTIFACT_PREFIX))
    .sort();
}

function assertArtifactCount(artifacts) {
  if (artifacts.length === ARTIFACT_COUNT) return;
  throw new Error(
    [
      `bin/ 下应有 ${ARTIFACT_COUNT} 个 specrune_* 平台产物，实际 ${artifacts.length} 个：`,
      ...(artifacts.length === 0 ? ["  （没有）"] : artifacts.map((name) => `  ${name}`)),
      "先跑 task release:build 生成全部平台产物。",
    ].join("\n"),
  );
}

function checksums() {
  const artifacts = readArtifacts();
  assertArtifactCount(artifacts);

  const lines = artifacts.map((name) => {
    const digest = createHash("sha256")
      .update(fs.readFileSync(path.join(binDir, name)))
      .digest("hex");
    return `${digest}  ${name}`;
  });
  fs.writeFileSync(path.join(binDir, CHECKSUMS_FILE), `${lines.join("\n")}\n`);
  process.stdout.write(
    `已写入 ${artifacts.length} 个产物的 SHA-256：${path.join(binDir, CHECKSUMS_FILE)}\n`,
  );
}

// publish 只按 stage 清单发版，不接收版本号；这里把清单版本与调用方的 TAG 对齐，
// 防止新 tag 下复用上一版 dist/npm，静默跳过（或发错）版本。
function verifyStage(argv) {
  let tag = null;

  for (let i = 0; i < argv.length; i += 1) {
    const arg = argv[i];
    if (arg === "--tag") {
      const next = argv[i + 1];
      if (next === undefined || next.startsWith("--")) {
        throw usageError("--tag 缺少取值（例如 --tag v0.9.0）");
      }
      tag = next;
      i += 1;
      continue;
    }
    if (arg === "-h" || arg === "--help") {
      process.stdout.write(`${usage()}\n`);
      return;
    }
    throw usageError(`未知参数 ${arg}`);
  }

  if (!tag) throw usageError("缺少 --tag（例如 --tag v0.9.0）");

  const marker = path.join(stageDir, STAGE_MARKER);
  if (!fs.existsSync(marker)) {
    throw new Error(`缺少 ${marker}：先跑 task release:npm:stage TAG=${tag}。`);
  }

  let manifest;
  try {
    manifest = JSON.parse(fs.readFileSync(marker, "utf8"));
  } catch (error) {
    throw new Error(`${marker} 不是合法清单：${error.message}。重跑 task release:npm:stage TAG=${tag}。`);
  }

  const expected = tag.startsWith("v") ? tag.slice(1) : tag;
  if (manifest.version !== expected) {
    throw new Error(
      [
        `${marker} 记录的版本是 ${manifest.version ?? "（空）"}，与 TAG ${tag} 不一致。`,
        `先跑 task release:npm:stage TAG=${tag} 重新生成 stage 产物。`,
      ].join("\n"),
    );
  }
}

function parseGithubArgs(argv) {
  const options = { tag: null, prerelease: false, draft: false, dryRun: false, help: false };

  for (let i = 0; i < argv.length; i += 1) {
    const arg = argv[i];
    switch (arg) {
      case "--tag": {
        const next = argv[i + 1];
        if (next === undefined || next.startsWith("--")) {
          throw usageError("--tag 缺少取值（例如 --tag v0.9.0）");
        }
        options.tag = next;
        i += 1;
        break;
      }
      case "--prerelease":
        options.prerelease = true;
        break;
      case "--draft":
        options.draft = true;
        break;
      case "--dry-run":
        options.dryRun = true;
        break;
      case "-h":
      case "--help":
        options.help = true;
        break;
      default:
        throw usageError(`未知参数 ${arg}`);
    }
  }

  if (!options.help && !options.tag) throw usageError("缺少 --tag（例如 --tag v0.9.0）");
  return options;
}

function githubArgs(options, artifacts) {
  const args = [
    "release",
    "create",
    options.tag,
    ...artifacts.map((name) => path.join("bin", name)),
    path.join("bin", LICENSE_FILE),
    path.join("bin", CHECKSUMS_FILE),
    "--verify-tag",
    "--generate-notes",
  ];
  if (options.prerelease) args.push("--prerelease");
  if (options.draft) args.push("--draft");
  return args;
}

function github(argv) {
  const options = parseGithubArgs(argv);
  if (options.help) {
    process.stdout.write(`${usage()}\n`);
    return;
  }

  for (const name of [CHECKSUMS_FILE, LICENSE_FILE]) {
    const file = path.join(binDir, name);
    if (!fs.existsSync(file)) {
      throw new Error(
        `缺少 ${file}：先跑 task release:build 生成 bin/LICENSE 与 bin/checksums.txt。`,
      );
    }
  }

  const artifacts = readArtifacts();
  assertArtifactCount(artifacts);
  // 防止把上一版构建残留传进本次 Release：产物名必须带本次 tag。
  const stale = artifacts.filter((name) => !name.includes(`_${options.tag}_`));
  if (stale.length > 0) {
    throw new Error(
      [
        `bin/ 中有 ${stale.length} 个产物与 tag ${options.tag} 不匹配：`,
        ...stale.map((name) => `  ${name}`),
        `产物名必须包含 _${options.tag}_；先跑 task release:build（HEAD 必须在 ${options.tag} 上）。`,
      ].join("\n"),
    );
  }

  const args = githubArgs(options, artifacts);
  if (options.dryRun) {
    process.stdout.write(`gh ${args.join(" ")}\n`);
    return;
  }

  // Windows 上 gh 是 .cmd/.exe，Node 直接 spawn 需要 shell 才能按 PATHEXT 解析。
  const result = spawnSync("gh", args, { stdio: "inherit", shell: process.platform === "win32" });
  if (result.error) {
    throw new Error(
      `无法执行 gh：${result.error.message}\n安装 GitHub CLI（https://cli.github.com）并确认 gh 在 PATH 中。`,
    );
  }
  process.exitCode = result.status ?? 1;
}

function main(argv) {
  const [command, ...rest] = argv;
  if (!command || command === "-h" || command === "--help") {
    process.stdout.write(`${usage()}\n`);
    return;
  }

  try {
    if (command === "checksums") checksums();
    else if (command === "github") github(rest);
    else if (command === "verify-stage") verifyStage(rest);
    else throw usageError(`未知子命令 ${command}`);
  } catch (error) {
    process.stderr.write(`specrune release: ${error.message}\n`);
    if (error.showUsage) process.stderr.write(`${usage()}\n`);
    process.exitCode = 1;
  }
}

main(process.argv.slice(2));
