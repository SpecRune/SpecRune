#!/usr/bin/env node
// 包内只有这一个 bin：安装器负责把扩展与 prompts 落到宿主目录，由 Pi 自动发现；
// 子代理角色落到 agents/，供子代理扩展读取（Pi 本体不内置子代理）。它不写
// settings.json（pnpm 10 默认拦截依赖的生命周期脚本，装包时偷偷写用户配置既
// 不可见也不可控），只在 uninstall 时摘掉旧版留下的挂载。
// 共享核心缺失（旧版 specrune）等启动错误只打印可操作消息，不甩模块堆栈。
try {
  const { main } = await import("../src/install.mjs");
  process.exitCode = await main(process.argv.slice(2));
} catch (err) {
  process.stderr.write(`specrune-pi: ${err?.message ?? err}\n`);
  process.exitCode = 1;
}
