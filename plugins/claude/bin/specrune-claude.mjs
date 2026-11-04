#!/usr/bin/env node
// specrune-claude 的可执行入口。
//
// 包内只有这一个 bin：安装器负责把 agents / commands / skills 落到 Claude Code
// 的配置目录，并对 settings.json 做键级合并——pnpm 10 默认拦截依赖的生命周期
// 脚本，装包时偷偷写用户配置既不可见也不可控。
import { main } from "../src/install.mjs";

process.exitCode = await main(process.argv.slice(2));
