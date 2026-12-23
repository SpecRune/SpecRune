#!/usr/bin/env node
// specrune-dsh：标准组合包只留两个运维入口。
//
// 安装 / 更新 / 卸载都由 DSH 插件管理器负责（Plugins 页，或 `dsh plugin add|remove`），
// 本命令不再提供 install/uninstall——那套自定义安装器把包副本写进
// <DSH_HOME>/specrune，正是 0.3.0 要清掉的东西。

import { existsSync, readdirSync, readFileSync, realpathSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath, pathToFileURL } from "node:url";

import { locateSpecruneBinary } from "../locate.js";
import { quarantineLegacy } from "../quarantine.mjs";
import { specruneHome, stateDir } from "../state-dir.mjs";

const USAGE = `用法: specrune-dsh <命令> [选项]

命令:
  cleanup     把旧版安装器写下的代码副本隔离到 <DSH_HOME>/specrune/backup-<时间戳>/
              （state/ 原地保留，不删除任何用户文件）
  status      打印 CLI 解析结果、状态目录与遗留目录
  --version   打印包版本
  --help      打印本帮助

安装、更新、卸载走 DSH 的 Plugins 页（或 dsh plugin add / dsh plugin remove）。
`;

/** 旧中立目录下的备份清单（只读目录名，不进去）。 */
function backups(root) {
  try {
    return readdirSync(root).filter((name) => name.startsWith("backup-")).sort();
  } catch {
    return [];
  }
}

function packageVersion() {
  try {
    const dir = dirname(fileURLToPath(import.meta.url));
    return JSON.parse(readFileSync(join(dir, "..", "package.json"), "utf8")).version ?? "unknown";
  } catch {
    return "unknown";
  }
}

function printStatus(out) {
  const root = specruneHome();
  out(`CLI: ${locateSpecruneBinary()}`);
  out(`状态目录: ${stateDir() || "(找不到 DSH home)"}`);
  if (!root) {
    out("旧安装目录: (找不到 DSH home)");
    return 0;
  }
  const legacy = existsSync(join(root, "specrune-install.json"));
  out(`旧安装目录: ${root}${legacy ? "（发现 specrune-install.json，运行 specrune-dsh cleanup 隔离）" : "（无遗留）"}`);
  const list = backups(root);
  out(`备份目录: ${list.length > 0 ? list.join(", ") : "(无)"}`);
  return 0;
}

/**
 * @param {string[]} argv 去掉 node 与脚本路径后的参数
 * @param {{stdout?: (s: string) => void, stderr?: (s: string) => void}} [io]
 * @returns {Promise<number>} 退出码
 */
export async function main(argv = [], io = {}) {
  const out = io.stdout ?? ((s) => process.stdout.write(`${s}\n`));
  const err = io.stderr ?? ((s) => process.stderr.write(`${s}\n`));
  const args = argv.filter((a) => typeof a === "string");
  const command = args.find((a) => !a.startsWith("-")) ?? "";
  const dryRun = args.includes("--dry-run");

  if (args.includes("--version") || command === "version") {
    out(packageVersion());
    return 0;
  }
  if (args.includes("--help") || args.includes("-h") || command === "help" || command === "") {
    out(USAGE.trimEnd());
    return 0;
  }
  if (command === "status") return printStatus(out);

  if (command === "cleanup") {
    const result = quarantineLegacy({
      mode: dryRun ? "dry-run" : "auto",
      log: (msg) => out(msg),
    });
    // design §4：旧装配在 profile 里留下的 specrune-panel link 依赖成了孤儿——README
    // 与 cleanup 都要提示怎么把它移出 profile。
    const panelOrphanHint =
      "旧装配在 profile 里留下的 specrune-panel link 依赖已成孤儿：用 " +
      "dsh plugin --profile <profile> remove specrune-panel（或 pnpm remove）把它移出 profile。";
    switch (result.action) {
      case "none":
        out("没有发现旧安装（<DSH_HOME>/specrune/specrune-install.json 不存在），无需清理。");
        return 0;
      case "skipped":
        out("已跳过清理。");
        return 0;
      case "dry-run":
        for (const rel of result.planned) out(`[dry-run] 将隔离 ${rel}`);
        out(panelOrphanHint);
        return 0;
      case "moved":
        out(`已隔离 ${result.moved.length} 项到 ${result.backupDir}`);
        out("确认不再需要后，可整体删除该备份目录。");
        out(panelOrphanHint);
        return 0;
      default:
        err(`清理未完成：${result.error ?? "未知原因"}`);
        return 1;
    }
  }

  err(`specrune-dsh: 未知命令 ${JSON.stringify(command)}`);
  err(USAGE.trimEnd());
  return 2;
}

// Node 20 没有 import.meta.main。pnpm 的 .bin 入口可能是指向本文件的链接。
const entry = process.argv[1];
if (import.meta.main ?? (entry && existsSync(entry) && import.meta.url === pathToFileURL(realpathSync(entry)).href)) {
  main(process.argv.slice(2))
    .then((code) => {
      process.exitCode = code;
    })
    .catch((e) => {
      process.stderr.write(`specrune-dsh: ${e?.message ?? e}\n`);
      process.exitCode = 1;
    });
}
