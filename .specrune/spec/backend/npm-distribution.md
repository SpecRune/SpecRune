# npm 分发

> 覆盖 npm 包的物理布局、平台映射、启动器契约、打包与发布脚本、安装形态识别。

> 本文的「平台」是 OS/arch（`specrune-<os>-<arch>`）。宿主插件是另一组独立包：
> `specrune-opencode` / `specrune-pi` / `specrune-dsh-host` / `specrune-claude` /
> `specrune-codex`，各自带运行时 glue 与安装器；CLI 不装、不更新它们，只通过
> `protocol` 与后端命令面协作。面板 `specrune-panel` 是 `specrune-dsh-host` 内的
> 嵌套目录，不是独立发布的包。

## 包模型 {#package-model}

- 父包 `specrune` 含 JS 启动器与安装器共享核心 `npm/cli/lib/installer-core.mjs`；6 个平台包
  `specrune-<os>-<arch>` 各含一个 Go 二进制。
- 5 个插件安装器包（`specrune-opencode` / `specrune-pi` / `specrune-dsh-host` /
  `specrune-claude` / `specrune-codex`）也由 stage/publish 统一打包发布，注入同一 tag 版本。
  `specrune-dsh-host` 的 `files` 携带嵌套 `panel` 目录，不单独发布 `specrune-panel`。
  插件包可声明 `dependencies.specrune`（当前 `specrune-opencode` / `specrune-pi` /
  `specrune-dsh-host` / `specrune-claude` / `specrune-codex`）：
  stage 会把它重写为 `^<tag>`。五个插件的安装器（如 `plugins/opencode/src/install.mjs`）
  只保留 adapter 差异（落点、模板、settings/hooks 合并），通用编排从
  `npm/cli/lib/installer-core.mjs` 导入；入口仍是 `specrune-<adapter> install`，
  stage 不新增包、不改包数量与发布顺序。adapter 契约中的 `defaultScope` 决定
  裸跑 `install` / `status` / `uninstall` 的默认 scope：opencode / pi / claude /
  codex 为 project，dsh 为 global；`-g` 等价 `--scope global` 且与 `--scope`
  互斥，不带 scope 的 install 会沿用已安装的 project / global，其它命令优先
  project、两处都装时报冲突。project 安装缺 `.specrune/workflow.md` 时，共享核心
  先调用自带二进制执行 `specrune init --dir <项目根> [--developer <名字>]`，失败
  则不写宿主文件；`--dry-run` 只打印计划，不 init、不写盘。
  旧版 `specrune` 缺少该文件时，安装器提示升级 `specrune`。
  升级覆盖的判据是「安装器状态或项目 `.specrune/.template-hashes.json` 记录的
  内容与磁盘一致」——旧版 init/update 管理过的宿主文件没有安装器状态，但项目
  清单仍能证明用户没改过；两处都对不上则保留并列出，`--force` 覆盖前把原文件
  备份为 `<文件名>.bak`。
  OpenCode / Pi 的 **global** 安装把平台包二进制**绝对路径注入**插件；project 安装
  保留占位符（项目宿主文件随仓库提交，本机绝对路径换台机器即失效），本机路径写进
  项目状态文件 `.specrune/.state/plugins/<adapter>.json` 的 `cliPath`（`.state/`
  在 gitignore 内）。运行时从插件所在目录向上找最近的 `.specrune` 读 `cliPath`，
  取不到再找项目 `node_modules` 平台包，最后回退 PATH。DSH 把二进制复制进
  中立目录的 `bin/`；Claude 全局安装复制到 `<claude-root>/specrune/bin`（project
  模式不复制，hook 指向全局 CLI）；Codex 不复制，hook 指向全局 CLI（旧版复制进
  项目 `.codex` 的二进制在卸载时整目录清场）。运行时或 hook 命令优先命中自带
  二进制，用户无需另装 CLI。
- 平台包声明 `os` / `cpu` / `preferUnplugged`，不写 `exports`。
- 平台包的 `bin` 键是 `specrune-native`。它只用于让 npm 安装时恢复可执行位；
  键不能叫 `specrune`，否则会与父包的全局 shim 抢链接，启动器可能被覆盖。
- 父包 `optionalDependencies` 精确锁同版本，不用 `^`。
- 版本唯一来源是 git tag：包版本去掉 `v`，产物名保留 `v`。
- 许可证为 MIT：仓库根 `LICENSE` 是唯一文本来源，包元数据 `license` 为 `MIT`。
  stage 时把 `LICENSE` 复制进父包与每个平台包的根目录——npm 只自动收录包根目录的
  LICENSE，仓库根那份不会进 tarball。GitHub Release 同样附一份 `LICENSE`。

## 平台映射 {#platform-matrix}

| Node 平台 | npm 包 | 二进制 |
| --- | --- | --- |
| linux-x64 | `specrune-linux-x64` | `bin/specrune` |
| linux-arm64 | `specrune-linux-arm64` | `bin/specrune` |
| darwin-x64 | `specrune-darwin-x64` | `bin/specrune` |
| darwin-arm64 | `specrune-darwin-arm64` | `bin/specrune` |
| win32-x64 | `specrune-windows-x64` | `bin/specrune.exe` |
| win32-arm64 | `specrune-windows-arm64` | `bin/specrune.exe` |

映射表唯一出处是 `npm/cli/lib/launcher.js` 的 `TARGETS`；`npm/stage.mjs` 复用它，
不另抄一份。

包名用 `windows` 而非 `win32` 是 npm 的硬约束：新包名带 `win32` 会被判成垃圾名，
`npm publish` 直接回 403 `Package name triggered spam detection`，重试无用（git-cliff
等包有过同样遭遇）。平台包元数据里的 `os` 字段反过来必须是 Node 的平台名 `win32`，
写成 `windows` 会让 npm 在任何平台都不安装该包。两者是两个不同命名空间，不要统一。

## 启动器 {#launcher-contract}

- `require.resolve("<pkg>/package.json")` 定位平台包，兼容 npm / pnpm / Bun 的
  `node_modules` 布局。
- spawn 使用 `stdio: "inherit"`；参数、退出码、信号原样透传。
- 注入 `SPECRUNE_LAUNCHER=npm`，供 `upgrade` 识别安装渠道。
- 缺平台包或版本不一致时给可操作报错，退出 1，不打印堆栈。
- POSIX 下 best-effort `chmod 0755` 兜底。

## 打包 {#stage-contract}

- `node npm/stage.mjs --tag v0.8.0` 从
  `bin/specrune_<tag>_<goos>_<goarch>[.exe]` 与 `plugins/` 生成 `dist/npm/` 十二个包。
- 插件包按各自 `plugins/<source>/package.json` 的 `name` 建目录、按 `files` 白名单复制并注入 tag 版本；
  `files` 缺失时整包复制（排除 `node_modules` / `test` / `tests`），并复制根 `LICENSE`。
- 父包 `files` 必须保留 `npm/cli/lib/`：`npm/cli/lib/installer-core.mjs` 是五个插件安装器的共享核心，
  漏掉会让发布后的插件在 import 阶段失败；`npm/stage.test.mjs` 断言产物中存在该文件。
- 6 个平台产物缺一即失败，且不写任何包。
- `.specrune-npm-stage` 标记同时记录 `version` 与 `packages` 清单（父包 + 6 平台包 +
  5 插件包）。publish 只认这份清单，不回读仓库源码。
- 输出目录非空且没有 `.specrune-npm-stage` 标记时拒绝清空；`--out` 不能是仓库根、
  仓库根的上级、`npm/` 源码目录，也不能与 `--artifacts` 互相包含。
- `task npm:stage` 要求 HEAD 正好在 tag 上；本地试打包直接跑
  `node npm/stage.mjs --tag v0.0.0-test`。
- `dist/` 是构建产物，不入库。

## 发布 {#publish-contract}

- `node npm/publish.mjs [--dir dist/npm] [--tag latest] [--dry-run]` 发布 stage 产物。
- 发布计划只读 `--dir` 下各包的清单文件与 `.specrune-npm-stage` 清单，不回读
  `plugins/` 源码；清单缺项、版本漂移或包目录缺失时给可操作报错。
- 顺序：平台包与插件包按包名排序，父包最后。任一包失败即中止，不碰父包。
- 幂等：发布前查 `npm view <pkg>@<version> version --json`。同版本跳过；只有 `E404`
  视为未发布；网络或认证错误中止，不盲目重试。
- **发布后 registry 可能短暂显示 `0.0.0-stage` 占位或查不到新版本**：这是 registry
  登记与 CDN 传播延迟，不代表发布失败。以完整 packument 的 `time` 出现目标版本、或
  `https://registry.npmjs.org/<包>/<版本>` 返回 200 为准；`npm view` 可能延迟数分钟。
- `--dry-run` 只打印计划，不查 registry、不发布。
- `--tag` 允许 `latest` / `next` / `beta.1`；语义化版本范围（`1.2.3`、`x.x`、`^1`）拒绝。
- `.github/workflows/release.yml` 在 GitHub Release 之后执行 stage 与 publish。`NPM_TOKEN` 缺失时用
  `::error::` 退出 1；npm 失败只让 job 变红，不回收已建的 Release。
- 预发布 tag（含 `-`）发 `next`，稳定 tag 发 `latest`。
- Actions 不可用时的本地入口：`task release:npm:stage TAG=vX.Y.Z` 生成 `dist/npm/` 并打印
  dry-run 计划，`task release:npm:publish TAG=vX.Y.Z CONFIRM=yes` 才真正发布。stage 与
  publish 刻意分离，publish 只认 stage 标记，重复执行按 registry 幂等跳过已发布版本。
- 私有仓不生成 provenance。仓库转公开后再改用 Trusted Publishing。

## 自动测试覆盖 {#ci-coverage}

- npm 相关测试跑在两条流水线上，命令都来自 `task pr`：
  `.github/workflows/ci.yml`（PR 与直推 `master`）与 `.github/workflows/release.yml`
  （推 `v*` tag，构建前）。两者都在 Node 24（`setup-node@v7`）下执行
  `node --test npm/stage.test.mjs npm/publish.test.mjs npm/cli/test/installer-core.test.mjs`
  （`task pr` 的 `npm:test` 一步）。本地等价入口是 `task npm:test`。
- 单测覆盖 stage 的产物结构、标记与输出路径守卫，以及 publish 的发布顺序、幂等判定与
  dist-tag 校验。这些断言不进 `task test`：Go 门禁不该依赖 Node。
- 原 `npm-smoke` 三平台安装冒烟不再恢复：它要起三平台矩阵，是额度消耗最大的部分。现有门禁
  不覆盖「stage → pack → 隔离 prefix 安装」这一层；需要时在本地执行
  `task release VERSION=v0.0.0-test` → `node npm/stage.mjs --tag v0.0.0-test` → `npm pack` →
  隔离 prefix 安装，再跑 `specrune version`。
- 两条流水线都不跑 `npm pack` 与真实安装：那需要 6 个平台产物和三平台矩阵，成本不再由
  GitHub Actions 承担。

## 安装形态识别 {#install-awareness}

- 判定在 `core/internal/specrune/installchannel.go`：启动器注入的
  `SPECRUNE_LAUNCHER=npm` 优先；否则看可执行文件路径是否含 node_modules 段；
  都不是则 standalone。
- `upgrade` 在任何网络请求之前拒绝 npm 安装，`--check` 同样拒绝；错误提示
  `npm i -g specrune@latest`。
- `init` 在 npm 的 `_npx` 临时目录拒绝，提示先全局安装。
- `doctor` 人读输出「安装渠道」，`--json` 增加 `installChannel`。
- Windows 插件定位顺序：`SPECRUNE_BIN` → 安装器注入的平台二进制 → 项目状态
  `cliPath` → 向上查找 npm 平台包 → PATH。`SPECRUNE_BIN` 与注入档按扩展名识别 shim；
  PATH 档依次找 `specrune.exe` / `specrune.cmd`。cmd shim 经 `cmd /d /s /c` 拉起；
  超时用 `taskkill` 杀进程树。
- 插件安装器找不到平台二进制时注入空串并告警，运行期自然回退下一档；不写死
  一个不存在的路径。
- **项目安装自动跟随**：`.specrune/.state/plugins/<adapter>.json` 的 `version` 与
  `cliPath` 是机器本地基准。`hook-serve` 检测到插件版本落后时，只 spawn
  `specrune-<adapter> install --scope project --dir <项目根>`（PATH → 当前 exe
  同级 → 同级 `bin/` 定位），安装器仍按状态哈希判定覆盖，不加 `--force`；
  找不到安装器时只写状态与手工命令。插件文件更新后必须重启宿主才加载
  （req:cli-commands#auto-update-contract）。

## 反模式 {#anti-patterns}

- 用 `postinstall` 下载二进制：pnpm 10 默认拦截依赖的生命周期脚本。
- 单包塞 6 个平台二进制：每个用户下载约 95 MB。
- 在 `npm/cli` 里直接 `npm publish`：模板标了 `private: true`，产物由 stage 摘掉。
- 平台包声明 `exports`：启动器要解析包清单子路径。
