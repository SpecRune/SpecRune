// 旧安装隔离。
//
// 0.2.0 及更早由自定义安装器装配：把包副本写进 `<DSH_HOME>/specrune`，登记
// `specrune-install.json`，再给 profile 建 pnpm link。0.3.0 起改由 DSH 插件管理器
// 安装，那份副本不再被任何 loader 行引用——但它仍是可执行插件代码，留着会让人以为
// 还在生效。
//
// 策略是「隔离」而不是删除：把代码类条目移进 `backup-<时间戳>/`，`state/` 原地保留
// （新状态目录就是它）。用户可以随时把 backup 目录整体删掉，也可以原样移回。

import { copyFileSync, existsSync, mkdirSync, readdirSync, readFileSync, renameSync, rmSync, statSync } from "node:fs";
import { dirname, join, resolve } from "node:path";

import { dshHome, specruneHome } from "./state-dir.mjs";

// 旧副本的代码类条目。名单写死而不是只信清单：清单可能被写坏或缺失，
// 而「这个目录下哪些东西是可执行插件代码」是安装器的固定布局。
export const LEGACY_CODE_ENTRIES = [
  "plugin.js",
  "locate.js",
  "panel_follow.js",
  "cordis.patch.yml",
  "package.json",
  "agents",
  "skills",
  "bin",
  "lib",
  "src",
  "panel",
  "node_modules",
];

// 永远不动的条目：状态目录、历史备份，以及隔离清单自身（最后单独搬）。
const KEEP_PREFIXES = ["state", "backup-"];
const MANIFEST = "specrune-install.json";

/** 本地时间戳 `yyyyMMddHHmmss`，用作备份目录名。 */
export function backupStamp(date = new Date()) {
  const pad = (n) => String(n).padStart(2, "0");
  return (
    `${date.getFullYear()}${pad(date.getMonth() + 1)}${pad(date.getDate())}` +
    `${pad(date.getHours())}${pad(date.getMinutes())}${pad(date.getSeconds())}`
  );
}

/** 清单登记的相对路径：只接受目录内的相对路径，越界与绝对路径一律丢弃。 */
function manifestPaths(root) {
  const file = join(root, MANIFEST);
  let parsed;
  try {
    parsed = JSON.parse(readFileSync(file, "utf8"));
  } catch {
    return [];
  }
  const rows = Array.isArray(parsed?.files) ? parsed.files : [];
  const out = [];
  for (const row of rows) {
    const raw = String(row?.path ?? "").trim().replaceAll("\\", "/");
    if (!raw) continue;
    const abs = resolve(root, raw);
    const rel = abs.slice(resolve(root).length).replace(/^[/\\]/, "");
    if (!rel || rel.startsWith("..")) continue;
    out.push(rel);
  }
  return out;
}

function isKept(rel) {
  const head = rel.split("/")[0];
  return head === MANIFEST || KEEP_PREFIXES.some((p) => head.startsWith(p));
}

/** 收集要搬的条目（相对路径，去重，只留真实存在的）。 */
function collect(root) {
  const wanted = new Set();
  for (const rel of [...manifestPaths(root), ...LEGACY_CODE_ENTRIES]) {
    const norm = rel.replaceAll("\\", "/").replace(/^\.\//, "");
    if (!norm || isKept(norm)) continue;
    if (existsSync(join(root, norm))) wanted.add(norm);
  }
  // 嵌套条目（清单里逐文件登记的 panel/lib/x.js）在父目录整体搬走后就不存在了：
  // 浅的排前面，祖先已被收下的子项丢掉，避免第二遍搬时源已消失。
  const out = [];
  for (const rel of [...wanted].sort()) {
    if (out.some((parent) => rel.startsWith(`${parent}/`))) continue;
    out.push(rel);
  }
  return out;
}

/** 唯一备份目录名：同一秒内重复执行时追加序号，绝不覆盖已有备份。 */
function freshBackupDir(root) {
  const base = `backup-${backupStamp()}`;
  let dir = join(root, base);
  for (let n = 2; existsSync(dir); n += 1) dir = join(root, `${base}-${n}`);
  return dir;
}

/** 跨盘/被占用的 rename 兜底：复制后删源。 */
function moveEntry(from, to) {
  mkdirSync(dirname(to), { recursive: true });
  try {
    renameSync(from, to);
    return;
  } catch (err) {
    if (statSync(from).isDirectory()) throw err;
    copyFileSync(from, to);
    rmSync(from, { force: true });
  }
}

/**
 * 隔离旧安装。
 *
 * @param {object} [opts]
 * @param {string} [opts.mode] `auto`（默认，直接搬）/ `dry-run`（只报告）/ `off`（跳过）。
 * @param {(msg: string) => void} [opts.log] 诊断输出；失败只记日志，不抛。
 * @returns {{action: string, root: string, backupDir: string, moved: string[], planned: string[], error?: string}}
 *   action: `none`（没有旧安装）/ `skipped`（mode=off）/ `dry-run` / `moved` / `failed`。
 */
export function quarantineLegacy({ mode = "auto", log = () => {} } = {}) {
  const home = dshHome();
  const root = specruneHome();
  const result = { action: "none", root, backupDir: "", moved: [], planned: [] };
  if (mode === "off") return { ...result, action: "skipped" };
  if (!home || !root) {
    log("找不到 DSH home，跳过旧安装隔离");
    return { ...result, action: "skipped" };
  }
  if (!existsSync(join(root, MANIFEST))) return result;

  let entries;
  try {
    entries = collect(root);
  } catch (err) {
    log(`读取旧安装清单失败：${err?.message || err}`);
    return { ...result, action: "failed", error: String(err?.message || err) };
  }
  // 清单自己也搬走（放最后）：搬完只剩 state/ 与 backup-*，第二次执行就是 none。
  // 但清单只在其它条目全部搬完时才搬——否则下一次激活找不到清单，剩下的代码
  // 就永远不会再被隔离（失败的条目要能重试）。
  if (!entries.includes(MANIFEST)) entries.push(MANIFEST);
  result.planned = entries;
  if (mode === "dry-run") {
    log(`[dry-run] 将隔离 ${entries.length} 项到 ${join(root, `backup-${backupStamp()}`)}`);
    return { ...result, action: "dry-run" };
  }

  const backupDir = freshBackupDir(root);
  const moved = [];
  const failed = [];
  for (const rel of entries) {
    if (rel === MANIFEST) continue;
    try {
      moveEntry(join(root, rel), join(backupDir, rel));
      moved.push(rel);
    } catch (err) {
      failed.push(rel);
      log(`隔离 ${rel} 失败：${err?.message || err}`);
    }
  }
  if (failed.length === 0) {
    try {
      moveEntry(join(root, MANIFEST), join(backupDir, MANIFEST));
      moved.push(MANIFEST);
    } catch (err) {
      failed.push(MANIFEST);
      log(`隔离 ${MANIFEST} 失败：${err?.message || err}`);
    }
  }
  result.moved = moved;
  result.backupDir = backupDir;
  if (failed.length > 0) {
    return { ...result, action: "failed", error: `未搬走 ${failed.join("、")}` };
  }
  // 清单之外的东西一律不动：这里只报告，不替用户判断哪个文件能删。
  const leftover = safeReaddir(root).filter((name) => name !== "state" && !name.startsWith("backup-"));
  if (leftover.length > 0) log(`旧目录还留有未隔离的条目：${leftover.join("、")}`);
  log(`已隔离旧安装 ${moved.length} 项到 ${backupDir}`);
  return { ...result, action: "moved" };
}

function safeReaddir(dir) {
  try {
    return readdirSync(dir);
  } catch {
    return [];
  }
}
