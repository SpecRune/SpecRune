# npm 分发

> 覆盖 npm 包的物理布局、平台映射、启动器契约与打包脚本。
> 发布流水线与安装形态识别在后续章节补齐。

## 包模型 {#package-model}

- 父包 `specrune` 只含 JS 启动器；6 个平台包 `specrune-<os>-<arch>` 各含一个 Go 二进制。
- 平台包声明 `os` / `cpu` / `preferUnplugged`，不写 `exports`。
- 平台包的 `bin` 键是 `specrune-native`。它只用于让 npm 安装时恢复可执行位；
  键不能叫 `specrune`，否则会与父包的全局 shim 抢链接，启动器可能被覆盖。
- 父包 `optionalDependencies` 精确锁同版本，不用 `^`。
- 版本唯一来源是 git tag：包版本去掉 `v`，产物名保留 `v`。

## 平台映射 {#platform-matrix}

| Node 平台 | npm 包 | 二进制 |
| --- | --- | --- |
| linux-x64 | `specrune-linux-x64` | `bin/specrune` |
| linux-arm64 | `specrune-linux-arm64` | `bin/specrune` |
| darwin-x64 | `specrune-darwin-x64` | `bin/specrune` |
| darwin-arm64 | `specrune-darwin-arm64` | `bin/specrune` |
| win32-x64 | `specrune-win32-x64` | `bin/specrune.exe` |
| win32-arm64 | `specrune-win32-arm64` | `bin/specrune.exe` |

映射表唯一出处是 `npm/cli/lib/launcher.js` 的 `TARGETS`；`npm/stage.mjs` 复用它，
不另抄一份。

## 启动器 {#launcher-contract}

- `require.resolve("<pkg>/package.json")` 定位平台包，兼容 npm / pnpm / Bun 的
  `node_modules` 布局。
- spawn 使用 `stdio: "inherit"`；参数、退出码、信号原样透传。
- 注入 `SPECRUNE_LAUNCHER=npm`，供 `upgrade` 识别安装渠道。
- 缺平台包或版本不一致时给可操作报错，退出 1，不打印堆栈。
- POSIX 下 best-effort `chmod 0755` 兜底。

## 打包 {#stage-contract}

- `node npm/stage.mjs --tag v0.8.0` 从
  `bin/specrune_<tag>_<goos>_<goarch>[.exe]` 生成 `dist/npm/` 七个包。
- 6 个产物缺一即失败，且不写任何包。
- 输出目录非空且没有 `.specrune-npm-stage` 标记时拒绝清空；`--out` 不能是仓库根、
  仓库根的上级、`npm/` 源码目录，也不能与 `--artifacts` 互相包含。
- `task npm:stage` 要求 HEAD 正好在 tag 上；本地试打包直接跑
  `node npm/stage.mjs --tag v0.0.0-test`。
- `dist/` 是构建产物，不入库。

## 反模式 {#anti-patterns}

- 用 `postinstall` 下载二进制：pnpm 10 默认拦截依赖的生命周期脚本。
- 单包塞 6 个平台二进制：每个用户下载约 95 MB。
- 在 `npm/cli` 里直接 `npm publish`：模板标了 `private: true`，产物由 stage 摘掉。
- 平台包声明 `exports`：启动器要解析包清单子路径。
