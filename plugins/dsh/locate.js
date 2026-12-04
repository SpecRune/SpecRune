// CLI 二进制定位。与面板（panel/lib/index.js）同一契约，与宿主桥 plugin.js 的
// 调用点解耦：独立成文件是为了让上游 plugin.js 只留一行 import。
//
// 顺序（双分发形态并存：壳注入的 SPECRUNE_BIN_APP 只在 Harness 壳里存在，
// 纯插件形态从 SPECRUNE_BIN 起；链本身不区分形态）：
//   ① SPECRUNE_BIN_APP —— Harness 壳注入，壳里才有；
//   ② SPECRUNE_BIN —— 本地开发期覆盖（go build 产物）；
//   ③ 状态里的 cliPath —— 安装器写到 <neutral>/specrune-install.json 的整机共享
//      CLI 绝对路径。这是实装形态的正路：CLI 全机器一份，安装器已经探测过它
//      在哪（SPECRUNE_BIN / PATH / npm 全局根 / 旧 DSH 目录），运行时不再重复
//      探测——每轮 hook 都是新进程，spawn 一次 npm 要 200–500ms；
//   ④ 同目录 bin/specrune[.exe] —— 旧版安装器从插件依赖里复制到中立目录的副本。
//      迁移期保留：老用户的中立目录里可能还躺着它，卸载时才整目录清掉；
//   ⑤ npm 平台包 —— 旧契约时代市场和 pnpm 平铺在 profile 里的 specrune-<os>-<arch>。
//      迁移期兜底，下个大版本删；
//   ⑥ $DSH_HOME/specrune/bin/specrune —— 更早的 init --dsh 留下的二进制；
//   ⑦ PATH 裸名兜底，由 spawn 报 ENOENT。
// 顺序治理「PATH 漂到旧版 CLI」的实害（本机三 CLI 并存曾致 init 成功报失败）。

import { existsSync, readFileSync, statSync } from "node:fs";
import { delimiter, dirname, isAbsolute, join } from "node:path";
import { fileURLToPath } from "node:url";

const BIN_NAME = process.platform === "win32" ? "specrune.exe" : "specrune";

// 状态文件是我们自己写的，正常只有几百字节；超过这个尺寸一定不是它。
const STATE_MAX_BYTES = 64 * 1024;

// 平台映射表是 npm/cli/lib/platforms.cjs 的镜像。不直接 import：运行时在
// <neutral> 里从源码副本启动（profile 里是 symlink），而 lib/ 只在实装形态下
// 才跟着插件包走；漂移由 npm/stage.test.mjs 对着 launcher.TARGETS 逐项对账。
const NPM_PLATFORM_PACKAGES = {
  "linux-x64": "specrune-linux-x64",
  "linux-arm64": "specrune-linux-arm64",
  "darwin-x64": "specrune-darwin-x64",
  "darwin-arm64": "specrune-darwin-arm64",
  "win32-x64": "specrune-windows-x64",
  "win32-arm64": "specrune-windows-arm64",
};

// 中立目录：安装器把插件文件写到这里，profile 里是指回这里的 symlink。
// 用 import.meta.url 的 dirname 而不是 DSH_HOME 拼——解析后的真实位置就是
// 中立目录，跟着模块走比猜环境变量可靠。
function neutralDir() {
  return dirname(fileURLToPath(import.meta.url));
}

// 状态文件在仓库外、可被手工改：只接受「绝对路径的字符串且指向存在的文件」
// 这一种形状，其余一律落下一档。
export function locateViaState() {
  const file = join(neutralDir(), "specrune-install.json");
  let cliPath = "";
  try {
    // 每轮 hook 都要读一次：先卡体积，避免被写坏的巨型文件拖住 Electron main。
    if (statSync(file).size > STATE_MAX_BYTES) return "";
    const parsed = JSON.parse(readFileSync(file, "utf8"));
    if (typeof parsed.cliPath === "string") cliPath = parsed.cliPath;
  } catch {
    return "";
  }
  // 相对路径的解析基准是本进程 cwd（DSH 可能是任意目录），不可信，直接落档。
  if (cliPath === "" || !isAbsolute(cliPath)) return "";
  // 只要文件：目录也能 statSync 通过，但 spawn 它只会得到 EISDIR/ENOENT。
  try {
    return statSync(cliPath).isFile() ? cliPath : "";
  } catch {
    return "";
  }
}

// 旧版自带二进制：安装器曾把它写到 <neutral>/bin，本文件也在 <neutral>。
export function locateViaBundledBinary() {
  const bin = join(neutralDir(), "bin", BIN_NAME);
  try {
    return existsSync(bin) ? bin : "";
  } catch {
    return "";
  }
}

// 不用 createRequire().resolve：DSH host 是 Electron main（asar 感知模块系统），
// 对裸包名子路径 resolve 抛 "Invalid URL"（10-30 探针实录，panel 半侧同款）。
// 纯 fs 向上查找 node_modules/<pkg>/bin。迁移期保留，下个大版本删。
export function locateViaNpmPackage() {
  const pkg = NPM_PLATFORM_PACKAGES[`${process.platform}-${process.arch}`];
  if (!pkg) return "";
  for (let dir = neutralDir(); ; dir = dirname(dir)) {
    const bin = join(dir, "node_modules", pkg, "bin", BIN_NAME);
    if (existsSync(bin)) return bin;
    const parent = dirname(dir);
    if (parent === dir) return "";
  }
}

// 按顺序逐档探测；PATH 排在注入路径之前——理由与 pi/opencode 两份实现相同：
// 安装期把「哪一份」钉死进状态/注入值后，用户换安装方式（scoop、npm -g、自建 bin、
// 新版本）都不会生效，症状是「我明明换了新版本，注入却永远走旧的那份」。PATH 是
// 用户唯一能自己拨动的杆杆，让它有最终话语权（req:npm-distribution#install-awareness）。
// 全不命中交回 PATH 裸名，由 spawn 报 ENOENT。
export function locateSpecruneBinary() {
  const fromApp = (process.env["SPECRUNE_BIN_APP"] || "").trim();
  if (fromApp) return fromApp;
  const fromEnv = (process.env["SPECRUNE_BIN"] || "").trim();
  if (fromEnv) return fromEnv;
  const fromPath = findOnPathBinary();
  if (fromPath) return fromPath;
  const fromState = locateViaState();
  if (fromState) return fromState;
  const viaBundled = locateViaBundledBinary();
  if (viaBundled) return viaBundled;
  const viaNpm = locateViaNpmPackage();
  if (viaNpm) return viaNpm;
  const home = (process.env["DSH_HOME"] || "").trim();
  if (home) {
    const bundled = join(home, "specrune", "bin", BIN_NAME);
    try {
      if (existsSync(bundled)) return bundled;
    } catch {
      /* 探测失败落裸名 */
    }
  }
  // 都没有时保留裸名，让 spawn 报 ENOENT（与旧失败形态一致）。
  return BIN_NAME;
}

// findOnPathBinary 在 PATH 上解析 specrune，命中时返回绝对路径。
//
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

// findOnPath 在 PATH 里找一个存在的文件；名字自带扩展名，不做 PATHEXT 展开。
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
// 经 cmd.exe 拉起。安装器可能把 npm 的 shim 写进状态文件，SPECRUNE_BIN 也可能
// 被用户指到 shim，所以按扩展名判定，不能假设某一档一定是原生可执行文件。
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
