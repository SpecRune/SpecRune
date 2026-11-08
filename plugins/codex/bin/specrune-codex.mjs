#!/usr/bin/env node
// specrune-codex 的可执行入口。
//
// 安装器只写项目内 `.codex/`：Codex 的 hooks 与 agents 都是项目级发现，
// 现有规范还明确不写全局 `~/.codex/config.toml`。装包时偷偷改用户全局配置
// 既不可见也不可控，pnpm 10 也会拦截依赖的生命周期脚本。
// 共享核心缺失（旧版 specrune）等启动错误只打印可操作消息，不甩模块堆栈。
try {
  const { main } = await import("../src/install.mjs");
  process.exitCode = await main(process.argv.slice(2));
} catch (err) {
  process.stderr.write(`specrune-codex: ${err?.message ?? err}\n`);
  process.exitCode = 1;
}
