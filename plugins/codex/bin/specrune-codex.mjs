#!/usr/bin/env node
// 项目级和用户级安装均由显式命令触发，不修改 Codex 的信任配置。
try {
  // 装包时偷偷改用户全局配置既不可见也不可控，pnpm 10 也会拦截依赖的生命周期脚本。
  const { main } = await import("../src/install.mjs");
  process.exitCode = await main(process.argv.slice(2));
} catch (err) {
  // 共享核心缺失（旧版 specrune）等启动错误只打印可操作消息，不甩模块堆栈。
  process.stderr.write(`specrune-codex: ${err?.message ?? err}\n`);
  process.exitCode = 1;
}
