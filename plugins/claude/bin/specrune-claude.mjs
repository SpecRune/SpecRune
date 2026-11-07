#!/usr/bin/env node
// specrune-claude 的可执行入口。
//
// 包内只有这一个 bin：安装器负责把 agents / commands / skills 落到 Claude Code
// 的配置目录，并对 settings.json 做键级合并——pnpm 10 默认拦截依赖的生命周期
// 脚本，装包时偷偷写用户配置既不可见也不可控。
// 共享核心缺失（旧版 specrune）等启动错误只打印可操作消息，不甩模块堆栈。
try {
  const { main } = await import("../src/install.mjs");
  process.exitCode = await main(process.argv.slice(2));
} catch (err) {
  process.stderr.write(`specrune-claude: ${err?.message ?? err}\n`);
  process.exitCode = 1;
}
