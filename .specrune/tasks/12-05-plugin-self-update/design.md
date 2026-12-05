# Design — 宿主插件安装器自更新

对应 `prd.md` 需求 1–5。父任务 Q2 护栏：只在 CLI 更新时、从不新装、不追 `latest`、不加 `--force`、`SPECRUNE_AUTO_UPDATE=0` / `auto_update.enabled: false` 可关、沿用锁与日志、失败不重试。

## 架构与边界

```
specrune upgrade（npm 渠道，用户在场）                hook-serve → maybeTriggerAutoUpdate（detached，无人看）
   │ npm view specrune@latest                              │ 插件状态 version ≥ 自更新起始版本？
   │ npm i -g specrune@<latest>                            ├─ 是：spawn specrune-<adapter> upgrade --to <CLI 版本> --dir <root>
   │ 对项目内每个已装插件：                                 └─ 否：原命令 install --scope project（旧安装器）+ 提示 specrune upgrade
   │   npm i -g specrune-<adapter>@<CLI 版本>（已全局安装且更旧时）            │
   │   spawn specrune-<adapter> upgrade --to <CLI 版本> --dir <root> ◄──────┘
   ▼                                                        ▼
                   installer-core.mjs 的 upgrade（5 个适配器共享）
                     不是 npm 全局包 → 退出 1，不新装
                     全局包 < 目标 → npm view <pkg>@<目标> → npm i -g → 交给全局新副本
                     新副本 → 刷新有状态的 scope（project / global）→ 退出码
```

- **安装器是自更新的唯一执行者**：它最清楚自己的包名、全局目录、bin 入口和状态文件。CLI 与跟随链只负责「点名目标版本」。
- **hook 进程零 npm 调用**：链保持 detached fire-and-forget，只换命令与参数；预算与可见性不变（`upgrade-contract.md` §auto-update-contract）。
- **不新增 CLI 命令**：跟随链直接调用安装器的 `upgrade`；`specrune upgrade` 的 npm 调用是用户在场的显式命令。

## 契约

### 安装器 `--version` / `upgrade`（`npm/cli/lib/installer-core.mjs`）

解析层（`parseArgs` `:738` 之前）：`--version` / `-v` → stdout 输出 `adapter.version`，退出 0。

`upgrade [--check] [--json] [--to <ver>] [--dir <root>]`，退出码 0 成功 / 1 运行失败 / 2 用法错（与 `commandUsage` 的表一致）；`--check` 拒 `--dry-run/--force`，同 `status`：

```
pkg        = adapter.packageName                                  // 5 个适配器都已声明（DSH 是 specrune-dsh-host）
ownRoot    = dirname(pkg 目录)
globalRoot = realpath(npmGlobalRoot())/<pkg>                 // package.json 存在才算
current    = globalRoot ? version(globalRoot/package.json) : adapter.version
target     = opts.to ?? npmView(pkg, "latest")               // 15 s 超时

--check → 「已是最新 <current>」或「可升级 <current> -> <target>」；--json 打 {package,current,latest,upToDate}；return 0
         （npm 失败 → stderr + return 1）

!globalRoot
  → stderr「<pkg> 不是 npm 全局安装（<ownRoot>）：upgrade 只升级已安装的包。要安装：npm i -g <pkg>@<target>」；return 1

compareVersions(target, current) <= 0
  → 「已是 <current>（不降级）」；进入刷新

否则
  npmView(pkg, target) != target → 「npm 上没有 <pkg>@<target>」；return 1
  npm i -g <pkg>@<target>（300 s；非 --json：stdio 继承，npm 的进度条与原始报错直接落在用户终端，
                                            失败时补一句通用引导；--json：改为捕获，stderr 原样转写，
                                            失败时按内容给 EACCES/EPERM 提示）失败 → return 1（本进程未写盘）
  重读全局版本 != target → return 1
  本进程内存里是旧代码、原目录已被 npm 改名 →  spawn `node <globalRoot>/<binRel> upgrade --to <target> [--dir <root>] [--json]`
                                           （process.execPath；binRel 取全局 package.json 的 bin 条目；不套 5 s 默认超时
                                             ——新副本自己每步有上限）→ 透传退出码

刷新（新副本：adapter.version == current == target）
  scopes = []
  global 状态文件存在                                              → "global"
  --dir 或 cwd 下存在本适配器的 project 状态文件                  → "project"
  每个 scope 跑一次现有 install({scope, dir, ...})，不带 --force；追踪旗标不传（核心已存在时 install 不碰追踪配置）
  --json：内层 install 的 stdout 置空，最后打 {package,current,latest,upToDate,refreshed:[{scope,exitCode}]}
  否则：「<bin> <old> -> <target>：已刷新 project / global」
  return max(exitCodes)
```

- 刷新只写安装器拥有的文件（`reconcileFiles` 的既有所有权规则），不会动用户手改的内容。
- `install()` 内的 `ensureSharedCli` 要求 CLI ≥ 安装器版本：链场景 CLI 刚升到同一版本，满足；用户手动 `upgrade` 追 `latest` 而 CLI 更旧时，沿用 `ensureGlobalCli` 的既有交互/告警。

### CLI npm 渠道 `upgrade`（`core/internal/cli/upgrade.go`）

`runUpgrade` 的 npm 守卫改为分流到 `runNpmUpgrade(checkOnly, deps)`：

```
latest = npmViewLatest("specrune")                           // 15 s；失败 → 退出 1 并提示
local  = CLI 版本
target = local
needsUpgrade(local, latest) → target = latest；checkOnly 时只报告，不装
checkOnly：报告 CLI；再列出项目内 version < local 的插件（只读状态文件）；return nil

npm i -g specrune@<latest>（若 target 被提升）                // 300 s；stdio 继承，权限错误可见
repoRoot, ok := FindRepoRoot(cwd)
!ok → 「不在项目内：对每个宿主运行 specrune-<host> upgrade」；return nil
for state in <repoRoot>/.specrune/.state/plugins/*.json:
    pkgDir = <npm root -g>/specrune-<adapter>
    不存在 → 「<adapter> 的安装器不是 npm 全局安装，跳过」（不新装）
    版本 < target → npm i -g specrune-<adapter>@<target>
    installer, err := findAutoUpdateInstaller(adapter)   // 复用 autoupdate.go 的定位
    !err → 同步 spawn `upgrade --to <target> --dir <repoRoot>`，env SPECRUNE_AUTO_UPDATE=0
           非零 → 打印退出码与手工命令 `specrune-<adapter> upgrade --to <target> --dir <repoRoot>`
```

- 二进制渠道走原路径，一行不改。
- 新增 npm 调用封装（`core/internal/cli/npm.go`）：`npmView(pkg, spec) (string, error)`、`npmGlobalRoot() (string, error)`、`npmInstallGlobal(pkg, version) error`，默认实现经 `npm` / `npm.cmd`（Windows 上 `.cmd` 用 `cmd /d /s /c`，引号规则复用 `autoUpdateCommand`），并挂进 `upgradeDeps` 作测试接缝。

### 跟随链（`core/internal/cli/autoupdate.go`）

```go
const installerSelfUpdateVersion = "0.13.0" // 首个带 upgrade 子命令的安装器版本，发布时与 tag 对齐

// runAutoUpdate 内每个落后插件：
if specrune.CompareVersions(plugin.version, installerSelfUpdateVersion) >= 0 {
    command.args = []string{"upgrade", "--to", cliVersion, "--dir", repoRoot}
} else {
    // 旧安装器：原命令 + 当场提示
    hints = append(hints, fmt.Sprintf("%s: 安装器 %s 不支持自更新，运行 specrune upgrade 把它升到 %s", adapter, plugin.version, cliVersion))
}
```

- 其余不变：detached、`SPECRUNE_AUTO_UPDATE=0`、输出进 `auto-update.log`、每项目每 CLI 版本一次、锁 30 分钟、完成判定仍只看项目骨架。
- 安装器找不到（未全局安装）仍走现有 `skipped` 路径——链永不新装。

## 数据与状态

- 状态文件不改 schema：`version` 就是安装器版本，刷新后由 `install()` 写成新版本。
- `auto-update.json` 不改 schema：`Command` 文本变为 `specrune-<adapter> upgrade --to <v> --dir <root>`；`manual()` 同步。

## 兼容与迁移（首次过渡）

| 用户所在版本 | 发生什么 |
|---|---|
| CLI 0.12.x（npm） | `specrune upgrade` 仍被旧 CLI 拒绝；`npm i -g specrune@0.13.0` 后运行一次 `specrune upgrade`：Go 侧把项目内已装插件包升到 0.13.0，再由新安装器刷新 |
| CLI 0.13.0，安装器 0.12.x | 后台链走「旧安装器」分支：维持原命令，日志提示运行 `specrune upgrade` |
| CLI ≥ 0.13.0，安装器 ≥ 0.13.0 | 后台链自动：`npm i -g` 钉 CLI 版本 → 新副本刷新；用户无感 |
| 二进制渠道 | 无变化 |

## 权衡

- **安装器 `upgrade` 自己做 `npm i -g`，CLI `upgrade` 也做一次**：两处调用 npm。替代是 CLI 只调安装器 `upgrade --to`，但 0.12.x 安装器没有 `upgrade`，首次过渡就断；Go 侧多做一步换来过渡期不断链，之后是幂等的快速路径。
- **`--to` 钉版本而不是 `latest`**：链里追 `latest` 会越过 CLI 版本，触发 `ensureSharedCli` 的交互补装或告警。
- **升级后总是重执行全局副本**：`npm i -g` 后原路径指向新目录、本进程是旧代码，重执行是唯一不混用两版代码的办法；代价是多一次进程启动（约 200 ms）。
- **刷新不带原 `install` 选项**：状态文件不保存选项；追踪旗标只影响缺失核心时的自动 init，重跑不改变已配置内容。与跟随链 2026-11-12 以来的既有行为一致。

## 决策摘要

| 项 | 内容 |
|---|---|
| 选择 | 安装器自带 `--version` / `upgrade`（包升级 + 交接全局新副本 + 刷新）；CLI npm 渠道 `upgrade` = 包升级 + 调安装器刷新；跟随链只换命令，不加 CLI 内部命令 |
| 原因 | 安装器最了解自己的包与状态；detached 链不能在 hook 进程里跑 npm；从 0.13.0 起旧安装器都有 `upgrade`，链只需换参数 |
| 代价 / 权衡 | 首次过渡需手动 `specrune upgrade` 一次（用户接受，不为此加命令）；Go 与 JS 各一处 `npm i -g`；升级多一次进程启动 |
| 影响范围 | `npm/cli/lib/installer-core.mjs`（镜像进 5 个插件包；复用 A 任务加的 `ensureGlobalPackage` 同族工具：`npmGlobalRoot`、`readPackageVersion`、`spawnCapture`）、`core/internal/cli/upgrade.go`、`autoupdate.go`、新 `npm.go`、`upgrade-contract.md`、`npm-distribution.md`、README 升级段 |
| 重新评估条件 | 插件出现非 npm 分发（二进制插件）或 pnpm 全局成为默认布局时，`upgrade` 的「npm 全局包」前提要放宽 |

## 备选方案

- **CLI 内部命令 `specrune autoupdate-plugin <adapter> <to> <root>` 在 detached 侧做 npm 升级 + install** —— 否决（用户裁定 2026-12-05：不为首次过渡这个一次性动作新增命令）：新增 CLI 命令（与 auto-update 边界「不新增 CLI 命令」冲突），Go 要写两套 npm 逻辑，首跳的旧安装器仍需单独处理。
- **链只做 `npm i -g`，不刷新** —— 否决：状态文件 `version` 不推进，插件永远「落后」，每轮都重跑。
- **链追 `latest`** —— 否决：越过 CLI 版本，`ensureSharedCli` 会触发交互补装 CLI 或告警。
- **升级后原地继续渲染** —— 否决：本进程是旧代码，新版本模板/规则不会生效；且原目录已被 npm 改名。
- **把安装器路径与版本记进状态文件** —— 否决：`version` 已经是安装器版本（同源 tag），不缺信息。
- **`upgrade` 在非 TTY 一律拒绝 `npm i -g`** —— 否决：链（detached）正是非 TTY；Q2 已允许带护栏的原地升级，红线只保留「不新装」。

## 回滚

- 代码回滚即恢复旧命令与拒绝逻辑；状态文件、`auto-update.json` schema 未变，无需迁移。
- 已被升级的安装器包由 npm 管理，`npm i -g <pkg>@<旧>` 可回退。
