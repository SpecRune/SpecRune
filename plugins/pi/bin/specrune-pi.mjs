#!/usr/bin/env node
// specrune-pi 的可执行入口。
//
// 包内只有这一个 bin：安装器负责把扩展、代理与 prompts 落到宿主目录，并在
// postinstall 之外显式合并 settings.json——pnpm 10 默认拦截依赖的生命周期脚本，
// 装包时偷偷写用户配置既不可见也不可控。
import { main } from "../src/install.mjs";

process.exitCode = await main(process.argv.slice(2));
