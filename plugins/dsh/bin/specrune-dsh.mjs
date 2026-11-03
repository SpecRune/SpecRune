#!/usr/bin/env node
// specrune-dsh 的可执行入口。
//
// 包内只有这一个 bin：安装器负责把宿主桥落到 DSH 的中立目录并挂 profile，
// 不在 postinstall 里做任何事（pnpm 10 默认拦截依赖的生命周期脚本）。
import { main } from "../src/install.mjs";

process.exitCode = await main(process.argv.slice(2));
