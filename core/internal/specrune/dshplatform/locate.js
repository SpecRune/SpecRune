// CLI 二进制定位。与宿主桥 plugin.js 同一契约，独立成文件是为了让上游的
// plugin.js 只留一行 import。
//
// 四级顺序（双分发形态并存：壳注入的 SPECRUNE_BIN_APP 只在 Harness 壳里存在，
// 纯插件形态从 SPECRUNE_BIN 起；链本身不区分形态）：
//   ① SPECRUNE_BIN —— 本地开发期覆盖（go build 产物）；
//   ② npm 平台包 —— 实装形态：插件包 optionalDependencies 引 specrune 平台包
//      （pnpm 按 os/cpu 自动选，hoisted 平铺在 profile node_modules），纯 fs
//      向上查找定位。命中即实装，未命中即 link/开发形态——这一档同时就是
//      「实装 vs link」的自检，不需要单独探测安装形态；
//   ③ $DSH_HOME/specrune/bin/specrune —— init --dsh 中立目录装的自带二进制；
//   ④ PATH 裸名兜底。
// 顺序治理「PATH 漂到旧版 CLI」的实害（本机三 CLI 并存曾致 init 成功报失败）。
// ② 排在 ③ 前：插件包自带平台包与插件代际精确锁同版本，中立目录可能是旧代
// （用户先 init 后市场装的叠加态），代际一致性优先于本地存在性。

import { existsSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

// 平台映射表是 npm/cli/lib/launcher.js TARGETS 的镜像，那边是唯一出处。
const NPM_PLATFORM_PACKAGES = {
  "linux-x64": "specrune-linux-x64",
  "linux-arm64": "specrune-linux-arm64",
  "darwin-x64": "specrune-darwin-x64",
  "darwin-arm64": "specrune-darwin-arm64",
  "win32-x64": "specrune-windows-x64",
  "win32-arm64": "specrune-windows-arm64",
};

// 不用 createRequire().resolve：DSH host 是 Electron main（asar 感知模块系统），
// 对裸包名子路径 resolve 抛 "Invalid URL"（10-30 探针实录，panel 半侧同款）。
// 纯 fs 向上查找 node_modules/<pkg>/bin。
export function locateViaNpmPackage() {
  const pkg = NPM_PLATFORM_PACKAGES[`${process.platform}-${process.arch}`];
  if (!pkg) return "";
  const binName = process.platform === "win32" ? "specrune.exe" : "specrune";
  for (let dir = dirname(fileURLToPath(import.meta.url)); ; dir = dirname(dir)) {
    const bin = join(dir, "node_modules", pkg, "bin", binName);
    if (existsSync(bin)) return bin;
    const parent = dirname(dir);
    if (parent === dir) return "";
  }
}

// 按上面的顺序逐档探测；全不命中交回 PATH 裸名，由 spawn 报 ENOENT。
export function locateSpecruneBinary() {
  const fromApp = (process.env["SPECRUNE_BIN_APP"] || "").trim();
  if (fromApp) return fromApp;
  const fromEnv = (process.env["SPECRUNE_BIN"] || "").trim();
  if (fromEnv) return fromEnv;
  const viaNpm = locateViaNpmPackage();
  if (viaNpm) return viaNpm;
  const home = (process.env["DSH_HOME"] || "").trim();
  if (home) {
    const bundled = join(home, "specrune", "bin", process.platform === "win32" ? "specrune.exe" : "specrune");
    try {
      if (existsSync(bundled)) return bundled;
    } catch {
      /* 探测失败落 PATH */
    }
  }
  return process.platform === "win32" ? "specrune.exe" : "specrune";
}
