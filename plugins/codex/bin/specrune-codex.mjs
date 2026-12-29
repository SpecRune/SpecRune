#!/usr/bin/env node
// 导出无需本机 CLI。各安装入口共用同一份共享 CLI 定位逻辑。
try {
  // 装包时偷偷改用户全局配置既不可见也不可控，pnpm 10 也会拦截依赖的生命周期脚本。
  const args = process.argv.slice(2);
  if (args[0] === "bundle") {
    const { main } = await import("../src/bundle.mjs");
    process.exitCode = main(args.slice(1));
  } else {
    const { main } = await import("../src/install.mjs");
    process.exitCode = await main(args);
  }
} catch (err) {
  // 共享核心缺失（旧版 specrune）等启动错误只打印可操作消息，不甩模块堆栈。
  process.stderr.write(`specrune-codex: ${err?.message ?? err}\n`);
  process.exitCode = 1;
}
