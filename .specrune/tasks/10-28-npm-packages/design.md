# 设计：npm 打包骨架与启动器

## 布局

```text
npm/cli/
  package.json          # 源模板；version 由 stage 改写
  bin/specrune.js       # 入口，只调 lib/launcher.js
  lib/launcher.js       # 平台映射、解析、spawn
  README.md
npm/stage.mjs           # 从 bin/ 产物生成 dist/npm/
npm/stage.test.mjs      # node --test
dist/npm/               # 构建产物，gitignore
```

## 平台映射

| process.platform | process.arch | 包名 | 二进制 |
| --- | --- | --- | --- |
| linux | x64 | specrune-linux-x64 | bin/specrune |
| linux | arm64 | specrune-linux-arm64 | bin/specrune |
| darwin | x64 | specrune-darwin-x64 | bin/specrune |
| darwin | arm64 | specrune-darwin-arm64 | bin/specrune |
| win32 | x64 | specrune-win32-x64 | bin/specrune.exe |
| win32 | arm64 | specrune-win32-arm64 | bin/specrune.exe |

映射表放在 `lib/launcher.js`，stage 脚本复用同一张表，避免两处漂移。

## 启动器

- `require.resolve("<pkg>/package.json")` 从父包所在目录解析，兼容 npm / pnpm / Bun 的 node_modules 布局。
- 平台包不写 `exports`，保证 `package.json` 子路径可解析。
- 平台包声明 `bin`，让 npm 安装时恢复可执行位；启动器仍按绝对路径直接 spawn。
- POSIX 下若目标文件没有执行位，启动器 best-effort `chmod 0755`。
- spawn 使用 `stdio: "inherit"`，`hook-serve` 的 stdin/stdout 帧管道原样穿过。
- `SPECRUNE_LAUNCHER=npm` 供 Go 侧识别安装渠道。

## 版本

- `stage.mjs --tag v0.8.0`：包版本 `0.8.0`，产物后缀 `v0.8.0`。
- 父包 `optionalDependencies` 精确锁 `0.8.0`，不用 `^`。
- stage 校验 6 个产物都存在；缺一个就报错退出，不生成半套包。

## 测试

- `stage.test.mjs` 用临时目录放假产物，断言 7 个 package.json 的字段与版本。
- 启动器测试用当前平台的假二进制（Node 脚本）验证参数与退出码透传。
- 本地安装冒烟用 `npm pack` + `npm i -g`，不依赖 registry。

## 备选方案

- **postinstall 下载**：pnpm 10 拦截生命周期脚本，`--ignore-scripts` 也常见；放弃。
- **单包放 6 个二进制**：安装体积约 95 MB；放弃。
- **启动器直接依赖 `@specrune/cli-<platform>` 作用域包**：需要额外建 npm org；先用未占用的 unscoped 名字，后续可迁移。
- **平台包不声明 `bin`**：`npm pack` 会把文件归一化为 0644，POSIX 上 spawn 会 EACCES；放弃。
