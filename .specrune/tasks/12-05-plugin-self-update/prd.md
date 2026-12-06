# 宿主插件安装器自更新

父任务：`../12-05-npx-bootstrap-plugin-selfupdate/prd.md`。前置：`../12-05-npx-bootstrap/`（npx 引导；共用 `installer-core.mjs`，先改）。用户裁定（父任务 Q2）：后台跟随链允许把**已全局安装**的安装器包钉到 CLI 版本原地升级，带护栏。

## Goal

npm 渠道的升级链补齐最后一环：`specrune-<host>` 安装器能报告自己的版本、检查并升级自己，升级后由**新版本**刷新已装的宿主文件；`specrune upgrade` 在 npm 渠道可用并带动当前项目的插件安装器；后台跟随链在 CLI 升级后把已全局安装的安装器包升到 CLI 版本。用户从此只需要记一条命令 `specrune upgrade`（或什么都不做，等下一次会话）。

- 服务对象：用 npm 安装 SpecRune 的下游项目开发者；以及被钩子每轮调用的 `hook-serve`（预算不变）。
- 成功 = CLI、平台包、插件安装器、项目内宿主文件四处版本一致，且升级过程中没有旧进程写盘、没有后台新装。
- 反目标（即使跑通也算失败）：后台 `npm i -g` 一个未安装的包；旧安装器在升级后继续渲染宿主文件；跟随链追 `latest`（越过 CLI 版本）；给 `install/uninstall/status` 改参数或退出码；在 `hook-serve` 进程里同步跑 npm；破坏二进制渠道的 `upgrade`。

## Confirmed Facts

### 现状与缺口

- `core/internal/cli/upgrade.go:116-119`：npm 渠道在任何网络请求前拒绝（`--check` 同样拒绝），文案「specrune 由 npm 安装，不能自更新。请运行： npm i -g specrune@latest」。`cmdUpgrade` 只有 `--check` 旗标（`:84`）；`--check` / 已最新都 `return nil`（`:134-137`）。
- `core/internal/cli/autoupdate.go`：`maybeTriggerAutoUpdate`（`:143`）是唯一入口；`scanOutdatedAutoUpdatePlugins` 读 `.specrune/.state/plugins/<adapter>.json`，`version` < CLI 即落后；`runAutoUpdate`（`:292`）对每个落后插件 spawn **磁盘上的旧安装器** `install --scope project --dir <root>`，安装器版本永不推进，只能靠 `:97` 的提示「可能需要 npm i -g specrune-<adapter>@latest」。进程是 detached fire-and-forget（`startDetachedAutoUpdate` `:719`），子进程 env `SPECRUNE_AUTO_UPDATE=0`，输出进 `.specrune/.state/auto-update.log`；每项目每 CLI 版本一次、锁 30 分钟；`findAutoUpdateInstaller`（`:677`）PATH → 当前 exe 同级 → 同级 `bin/`。
- `npm/cli/lib/installer-core.mjs`：`parseArgs`（`:738`）只认 `install|uninstall|status`，未知子命令 `failUsage` 退出 2；首参是选项且非 `-h/--help` 时补 `install`（`:786-789`）→ `specrune-pi --version` 今天是「未知参数」退出 2。`commandUsage`（`:693`）含退出码表（0 成功 / 1 运行失败 / 2 用法错）。状态文件 `version` = `adapter.version`，不记安装器路径。追踪旗标只喂给「项目核心缺失时的自动 init」（`:1154,1182`），项目核心已存在时重跑 `install` 不碰追踪配置。
- 5 个适配器入口一致：`export const { install, uninstall, status, parse, main } = createInstaller(adapter)`。`ensureSharedCli` 要求 CLI 不旧于安装器自身版本（`:1631-1635`）。
- 版本同源：`npm/stage.mjs --tag vX.Y.Z` 用同一个 tag 给父包、6 个平台包、5 个插件包定版本（`npm/stage.mjs:5-9`），所以「钉到 CLI 版本」是确定的。
- Windows 实测（npm 11.21.3）：进程运行中 `npm i` 同包新版本成功（exit 2 s 内），旧目录被 npm 改名，仅 `EPERM … unlink` 清理警告 → 旧进程继续运行不受影响，新版本落到原路径。
- Go 侧没有任何 npm 调用封装；`upgradeDeps`（`upgrade.go:50`）是现成的测试注入点；`specrune.FindRepoRoot(start)`（`paths.go:99`）可判断是否在项目内。
- 规范：`.specrune/spec/upgrade-contract.md:7-9`（安装渠道守卫）、`:54`（npm 全局包仍由 `npm i -g` 负责）、`:91`（完成判定不看适配器版本）、`:97`（提示文案）、`:112`（不负责 npm 全局包自升级）；`.specrune/spec/npm/npm-distribution.md` §install-awareness「`upgrade` 在 npm 安装上拒绝」与「项目安装自动跟随」段。
- 插件 README 的升级段写的是 `npm i -g specrune-<host>@latest`（`plugins/pi/README.md` 等 4 个）。

### 门禁

`task pr` = lint → Go 全量 → `task npm:test`（逐文件枚举，`Taskfile.yml:61`）→ `task plugins:test`（每个插件的 `package.test.mjs`、`install.test.mjs`）→ 本机构建。`plugins/*/lib/` 不入库，插件测试走 `../../../npm/cli/lib/` 回退。

## Requirements

1. **安装器 `--version` / `-v`**：解析层最先生效，输出自身包版本，退出 0。
2. **安装器 `upgrade [--check] [--json] [--to <ver>] [--dir <root>]`**（共享核心，5 个适配器同时获得）：
   - 目标 = `--to`，否则 `npm view <pkg>@latest version`；`--check` 只报告（退出 0；网络失败退出 1）；`--json` 输出 `{ package, current, latest, upToDate }`。
   - 自更新前提：运行副本是 npm 全局包（`npm root -g` 下存在同名包）；否则退出 1 并给 `npm i -g <pkg>@<ver>`——`upgrade` 永不新装。
   - 全局包版本 `< 目标`：先 `npm view <pkg>@<目标> version` 确认 registry 有该版本，再 `npm i -g <pkg>@<目标>`（显式命令，不限 TTY）；然后由**全局新副本**（`node <全局包>/bin/…` 同参数）接管，本进程透传退出码，不再写任何文件。
   - 新副本（自身版本 == 目标）：刷新有状态的作用域——project（`--dir` 或 cwd 下存在该适配器状态文件）、global（存在全局状态文件）——各执行一次现有 `install` 流程，不带 `--force`；之后 `status` 报告新版本。
   - 目标 ≤ 当前：不降级，报「已是 <版本>」退出 0。
3. **CLI npm 渠道 `upgrade`**（`core/internal/cli/upgrade.go`）：
   - `--check`：`npm view specrune@latest version`，报告「已是最新 / 可升级」，退出 0（与二进制渠道同形）。
   - 升级：`npm i -g specrune@<latest>`；随后**无论 CLI 是否刚升级**都执行跟随：在项目内时，对 `.specrune/.state/plugins/*.json` 的每个适配器，若 `<npm root -g>/specrune-<adapter>` 存在且版本更低则 `npm i -g specrune-<adapter>@<CLI 版本>`，再同步调用新安装器 `upgrade --to <CLI 版本> --dir <root>` 刷新；项目外提示对每个宿主运行 `specrune-<host> upgrade`。
   - 二进制渠道行为不变。
4. **跟随链**（`autoupdate.go`，护栏 = 父任务 Q2）：状态文件 `version` 不低于「首个带自更新的安装器版本」时，落后插件的命令改为 `specrune-<adapter> upgrade --to <CLI 版本> --dir <root>`（detached、输出进 `auto-update.log`、`SPECRUNE_AUTO_UPDATE=0`）；低于该版本的旧安装器维持原命令并当场记一条提示「运行 `specrune upgrade`」。不新装（安装器找不到仍走现有 skipped 路径）、不追 `latest`、不加 `--force`、沿用锁与每版本一次。
5. **文档与规范**：`upgrade-contract.md`（守卫、已知限制、跟随三节、不负责清单）、`npm-distribution.md`（两条 bullet、红线）、README 与 4 个插件 README 的升级段改为 `specrune upgrade` / `specrune-<host> upgrade` 口径。

## Acceptance Criteria

- [x] `specrune-pi --version` 与 `npm ls -g specrune-pi` 版本一致；`specrune-pi upgrade --check` 在已是最新时退出 0 并报告最新；`--json` 输出 `{ package, current, latest, upToDate }`。
- [x] `npm i -g specrune-pi@<旧>` 后运行 `specrune-pi upgrade`：全局包与 `specrune-pi --version` 变为 `<latest>`，已装 project 作用域的状态文件 `version` 更新、宿主文件与新模板一致；用假安装器断言旧进程在 `npm i -g` 之后没有写盘。
- [x] npm 渠道 `specrune upgrade --check` 报告版本而不报错；`specrune upgrade` 后 `specrune version` = latest，当前项目内已装插件的包版本与状态文件版本 = CLI 版本。
- [x] CLI 升级后首次会话：已全局安装且支持自更新的安装器被升到 CLI 版本并刷新项目安装，`auto-update.log` 有记录；`SPECRUNE_AUTO_UPDATE=0` 时不发生；旧版安装器只得到提示、维持原行为。
- [x] 二进制渠道 `upgrade`、`install/uninstall/status` 的参数面与退出码不变；`task pr` 通过。

验收记录（2026-12-05）：标准 1 的 `--check` 与标准 3 的 `--check` 对真实 npm 跑过；「真升级」那一半（标准 2、3 的 `npm i -g`，标准 4 的后台链）registry 上还没有带 `upgrade` 的版本（0.13.0 未发布），改用假 npm + 本地 staged 副本跑通了全链：全局副本 1.0.0 → `npm install -g specrune-pi@2.0.0` → 交接给新副本 → 刷新 project（状态 version 1.0.0 → 2.0.0）；`hook-serve` 一帧触发 detached 的 `specrune-pi upgrade --to 0.14.0 --dir <项目根>`，`auto-update.log` 与 `auto-update.json` 记下同一条命令。这一跑抓到并修掉一个真缺陷：构建注入的 CLI 版本带 `v` 前缀，`--to v0.14.0` 被安装器拒绝——现在 CLI 侧剥 `v`、安装器侧也容忍 `v`。标准 4 的 `SPECRUNE_AUTO_UPDATE=0` 与旧安装器分支由单测覆盖（`TestAutoUpdateRoutesPluginByInstallerVersion`）。

## Deliverables

- `npm/cli/lib/installer-core.mjs`：`--version`、`upgrade`、作用域刷新与单测（镜像进 5 个插件包）。
- `core/internal/cli/upgrade.go`、`autoupdate.go` + npm 调用封装（`npm view` / `npm root -g` / `npm i -g`，带超时与测试接缝）与 Go 测试。
- 文档与规范：`upgrade-contract.md`、`npm-distribution.md`、`README.md` 与 4 个插件 README 的升级段。

## Out of Scope

- 降级、prerelease / beta 通道、跨大版本破坏性迁移（规范既有「不负责」保留）。
- pnpm / yarn 全局布局、`npm link` 的开发副本自更新（明确报「不是 npm 全局安装」）。
- 项目外的 global 作用域安装的自动枚举（状态文件分散在各宿主目录；用户运行 `specrune-<host> upgrade` 即刷新）。
- CLI 内部命令形式的跟随（见 design 备选）、`doctor` 输出变更。

## Open Questions

- 无阻塞。实现细节见 `design.md`。

## Coverage taxonomy

| 类别 | 状态 | 说明 |
|---|---|---|
| Goal & scope | covered | Goal / 反目标 / Out of Scope |
| Domain & data | covered | 状态文件 `version`、`npm root -g` 布局、同源版本 |
| Interaction & states | covered | `upgrade` 的已最新 / 升级中（交接给新副本）/ 刷新 / 非全局包 / registry 无该版本五种结果 |
| Non-functional quality | covered | hook 进程零 npm 调用；npm 调用 15 s（view）/ 300 s（install）超时 |
| Integration & dependencies | covered | npm 11.21.3 实测进程运行中替换；`.cmd` 经 `cmd /d /s /c` |
| Edge cases & failure handling | covered | 安装失败退出 1 不写盘；旧安装器缺 `upgrade`；registry 无目标版本；并发由 npm 自身锁 |
| Constraints & trade-offs | covered | 护栏清单；旧进程不重渲染；不新增 CLI 命令 |
| Completion signals | covered | 验收标准均可观察 |

## Implicit requirements sweep

| 条目 | 判定 | 说明 |
|---|---|---|
| 崩溃后不得丢失或重复的数据 | applied | `npm i -g` 原子性归 npm；刷新失败只影响宿主文件，状态文件仍指向旧版本并可在下次跟随重试 |
| 敏感 / 个人数据 | not-applying | 不接触（npm 凭据由 npm 自己读） |
| 权限 | applied | 显式命令才允许非 TTY `npm i -g`；后台只升级已安装的包；EACCES/EPERM：`--json` 下按 npm stderr 内容给权限提示，非 `--json` 下 npm 原始报错直接落终端、失败再补一句引导；npm 没跑完（超时 / 起不来）写出原因 |
| 审计轨迹 | applied | `auto-update.log` 记录命令与结果；`upgrade --json` 可机读 |
| 失败时用户看到什么 | applied | 每种失败都有下一步命令 |
| 依赖现有行为的人与兼容性 | applied | 二进制渠道、`install/uninstall/status`、旧安装器路径不变；首次过渡需手动 `specrune upgrade` 一次 |
| 无障碍 / 本地化 / 合规 | not-applying | 无新增 |
