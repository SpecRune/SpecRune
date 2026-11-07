#!/usr/bin/env node
// specrune-opencode 的可执行入口。
//
// 包内只有这一个 bin：安装器负责把插件、代理与命令落到宿主目录，
// 不在 postinstall 里做任何事（pnpm 10 默认拦截依赖的生命周期脚本）。
// 共享核心缺失（旧版 specrune）等启动错误只打印可操作消息，不甩模块堆栈。
try {
  const { main } = await import("../src/install.mjs");
  process.exitCode = await main(process.argv.slice(2));
} catch (err) {
  process.stderr.write(`specrune-opencode: ${err?.message ?? err}\n`);
  process.exitCode = 1;
}
