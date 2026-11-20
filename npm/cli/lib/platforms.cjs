"use strict";

// 平台包名与 CLI 文件名的唯一出处。
//
// 为什么是 .cjs 而不是 .mjs：这份表要被四份宿主运行时同时使用，其中
// 两份是 CJS（`plugins/dsh/locate.js` 跑在 Electron main、`plugins/dsh/panel/lib/index.js`
// 跑在面板进程），另两份是 ESM（pi / opencode 的 .ts 扩展）。CJS 能被 ESM 直接
// import（Node 的静态分析认得 `module.exports = {...}`），反过来不行，所以取交集。
//
// 发布形态：仓库里只有这一份，`npm/stage.mjs` 把它复制进每个插件包的 `lib/`，
// 安装器（`lib/installer-core.mjs`）与四份运行时都从 `lib/platforms.cjs` 取。
// npm 分发的平台包名由 `npm/cli/lib/launcher.js` 的 TARGETS 决定，那是另一处
// 声明；`npm/stage.test.mjs` 逐项对账，漂移会变成测试失败而不是运行时错。

const PLATFORM_OS = {
  win32: "windows",
  windows: "windows",
  linux: "linux",
  darwin: "darwin",
};

// platformPackageName 给出 npm 可选依赖的包名（`specrune-linux-x64` 之类）。
// 未知平台返回空串：调用方据此跳过这一档，而不是拼出一个不存在的包名。
function platformPackageName(platform, arch) {
  const os = PLATFORM_OS[platform];
  if (!os || !arch) return "";
  return `specrune-${os}-${arch}`;
}

// cliBinaryName 给出平台包里那份可执行文件的文件名。
function cliBinaryName(platform) {
  return platform === "win32" ? "specrune.exe" : "specrune";
}

module.exports = { platformPackageName, cliBinaryName };
