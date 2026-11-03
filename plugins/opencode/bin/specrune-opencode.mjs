#!/usr/bin/env node
// specrune-opencode 的可执行入口。
//
// 包内只有这一个 bin：安装器负责把插件、代理与命令落到宿主目录，
// 不在 postinstall 里做任何事（pnpm 10 默认拦截依赖的生命周期脚本）。
import { main } from "../src/install.mjs";

process.exitCode = await main(process.argv.slice(2));
