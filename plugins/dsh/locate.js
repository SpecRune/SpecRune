// CLI 二进制定位。
//
// 标准组合包把 `specrune` 声明成精确版本的依赖（见 npm/stage.mjs），平台二进制随
// 依赖树落在 profile 的 node_modules 里。所以定位链只需要三档：显式覆盖 → 自身依赖树
// → PATH。旧版的「安装期状态文件 cliPath」「中立目录 bin 副本」「$DSH_HOME/specrune/bin」
// 都是自定义安装器的产物，随安装器一起删除。

import { existsSync, statSync } from "node:fs";
import { delimiter, dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

// 与宿主桥 plugin.js 的调用点解耦：独立成文件是为了让上游 plugin.js 只留一行 import。
const BIN_NAME = process.platform === "win32" ? "specrune.exe" : "specrune";

// 平台映射表是 npm/cli/lib/platforms.cjs 的镜像。不直接 import：运行期从包目录
// （profile 的 node_modules 或源码目录）加载，硬 import 一条只在发布产物里存在的
// 相对路径会让开发态直接失败。`npm/stage.test.mjs` 对账这份表。
const NPM_PLATFORM_PACKAGES = {
  "linux-x64": "specrune-linux-x64",
  "linux-arm64": "specrune-linux-arm64",
  "darwin-x64": "specrune-darwin-x64",
  "darwin-arm64": "specrune-darwin-arm64",
  "win32-x64": "specrune-windows-x64",
  "win32-arm64": "specrune-windows-arm64",
};

/** 本文件所在目录（包根）。状态/旧安装的路径由 state-dir.mjs 与 quarantine.mjs 管。 */
const moduleDir = () => dirname(fileURLToPath(import.meta.url));

/**
 * 从模块目录向上逐层找平台包里的原生二进制。
 *
 * 两种布局都要认：
 *   · 提升布局：`<dir>/node_modules/<pkg>/bin/<BIN>`（npm / pnpm 的 hoisted 形态）
 *   · pnpm 的 `.pnpm` 兄弟布局：`<dir>/<pkg>/bin/<BIN>`，其中 dir 已经是某个
 *     `node_modules`（如 `.../node_modules/.pnpm/specrune@0.3.0/node_modules`）
 *
 * 直接 spawn 原生二进制，不跑 `specrune/bin/specrune.js`：启动器会做全局引导与版本
 * 解析，那是给「用户手敲 npx」准备的，宿主里每轮 hook 都付不起。
 */
export function locateViaDependencyTree() {
  const pkg = NPM_PLATFORM_PACKAGES[`${process.platform}-${process.arch}`];
  if (!pkg) return "";
  for (let dir = moduleDir(); ; dir = dirname(dir)) {
    for (const candidate of [join(dir, pkg, "bin", BIN_NAME), join(dir, "node_modules", pkg, "bin", BIN_NAME)]) {
      if (existsSync(candidate)) return candidate;
    }
    const parent = dirname(dir);
    if (parent === dir) return "";
  }
}

// 按顺序逐档探测。显式覆盖是「就要这一份」的意图，优先于一切；依赖树其次（它由
// 包管理器保证与插件同版本）；PATH 最后，是用户唯一能自己拨动的杆杆。
// 全不命中交回 PATH 裸名，由 spawn 报 ENOENT。
export function locateSpecruneBinary() {
  const fromApp = (process.env["SPECRUNE_BIN_APP"] || "").trim();
  if (fromApp) return fromApp;
  const fromEnv = (process.env["SPECRUNE_BIN"] || "").trim();
  if (fromEnv) return fromEnv;
  const fromTree = locateViaDependencyTree();
  if (fromTree) return fromTree;
  const fromPath = findOnPathBinary();
  if (fromPath) return fromPath;
  // 都没有时保留裸名，让 spawn 报 ENOENT。
  return BIN_NAME;
}

// Windows 的 CreateProcess 对裸名只补 .exe，不会按 PATHEXT 找 specrune.cmd
// （npm i -g 的默认形态），所以自己按「exe → .cmd → .bat」找绝对路径；命中 shim
// 时交给 specruneSpawnPlan 包一层 cmd.exe。
function findOnPathBinary() {
  if (process.platform === "win32") {
    const exe = findOnPath("specrune.exe");
    if (exe) return exe;
    for (const shim of ["specrune.cmd", "specrune.bat"]) {
      const found = findOnPath(shim);
      if (found) return found;
    }
    return "";
  }
  return findOnPath(BIN_NAME);
}

// 名字自带扩展名，不做 PATHEXT 展开。
function findOnPath(name) {
  const raw = process.env["PATH"] ?? process.env["Path"] ?? "";
  for (const dir of raw.split(delimiter)) {
    if (!dir) continue;
    const candidate = join(dir, name);
    try {
      if (statSync(candidate).isFile()) return candidate;
    } catch {
      /* 单个坏目录项不该让整条 PATH 解析失败 */
    }
  }
  return "";
}

// .cmd / .bat 在 Windows 上不能直接交给 spawn/execFile（Node 会 EINVAL），必须
// 经 cmd.exe 拉起。SPECRUNE_BIN 可能被用户指到 shim，所以按扩展名判定，不能假设
// 某一档一定是原生可执行文件。
export function isCmdShim(file) {
  return /\.(?:cmd|bat)$/i.test(file);
}

// specruneSpawnPlan 把「定位结果 + 参数」翻成 spawn/execFile 的真实入参。
// windowsVerbatimArguments 下 Node 不再替我们转义，所以每个参数单独加引号，
// 否则含空格的路径会被 cmd 拆成多个参数。
export function specruneSpawnPlan(binary, args) {
  if (!isCmdShim(binary)) return { command: binary, args, options: {} };
  const line = [`"${binary}"`, ...args.map((a) => `"${a.replace(/"/g, '""')}"`)].join(" ");
  return {
    command: process.env["ComSpec"] || "cmd.exe",
    args: ["/d", "/s", "/c", `"${line}"`],
    options: { windowsVerbatimArguments: true },
  };
}
