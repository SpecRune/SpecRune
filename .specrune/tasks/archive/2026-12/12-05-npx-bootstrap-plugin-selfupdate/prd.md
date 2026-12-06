# npx 引导安装与宿主插件自更新

## Goal

让 npm 用户从 `npx` 进来也能装成可长期使用的 SpecRune，并让每个宿主插件安装器自己能查更新、能升级，和 CLI 的升级接上。

- 服务对象：用 npm / npx 安装 SpecRune 的下游项目开发者。
- **Q1 已定（用户）**：稳定的 `specrune` CLI 只有两种来源——npm 全局安装，或 PATH 上已有的二进制（如自行下载的 GitHub Release）。npx 运行不构成独立模式，按前者落地。
- **Q2 已定（用户）**：后台跟随链**允许**把已全局安装的插件安装器包钉在 CLI 版本原地升级（带护栏：只在 CLI 更新时、从不新装、可关闭、有锁有日志、失败不重试）；规范红线收窄为「非交互环境不得**新装**全局包」。
- 成功 = `npx specrune@latest init` 在交互终端一次走通，结束后全局 `specrune` 可用；`specrune-<host> upgrade --check` / `specrune upgrade` 可用，升级后宿主文件与状态版本同步跟进。

## Confirmed Facts

### 入口与拒绝点

- `core/internal/cli/misc.go:50-52`：`InstallChannel()==npm && IsNpxTempPath(ExecutablePath())` 时 init 直接报错「npx 安装是临时的：退出后宿主钩子找不到 specrune。请先 npm i -g specrune，再重跑 init。」`core/internal/specrune/installchannel.go:49-51` 的 `IsNpxTempPath` = 路径含 `_npx` 段。注释给的理由（init 会写下指向临时路径的宿主钩子）自 P5 起已不成立——init 只写 `.specrune/`，不写宿主钩子。
- 实测（npm 11.21.3）：未全局安装的版本经 `npx --yes specrune@0.12.0 init` 必中这条拒绝（exit 1）；已全局安装同版本时 npm 直接跑全局副本，不触发。`doctor --json` 在 npx 下报 `installChannel:"npm"`、`sharedCli` 指向 `<npm cache>\_npx\<hash>\node_modules\specrune-windows-x64\bin\specrune.exe`。
- npx 子进程环境：`npm_lifecycle_event=npx`、`npm_command=exec`；`process.argv[1]` 在 `<cache>\_npx\<hash>\node_modules\<pkg>\bin\…` 下。npx 缓存目录长期保留（本机有 09-22 的条目），文档「退出即清」的说法不实，但缓存不是契约。
- `npm/cli/lib/launcher.js`：`specrune` 包的 JS 启动器，定位平台包、注入 `SPECRUNE_LAUNCHER=npm` 后 spawn Go 二进制；`npm/cli/lib/installer-core.mjs` 随 `specrune` 包一起发布（`npm/cli/package.json` 的 `files` 含 `lib`），启动器可复用其中的 `resolveGlobalCli` / `readCliVersion` / `installGlobalCli` / `npmCommand`。

### 安装器

- `npm/cli/lib/installer-core.mjs:565` `ensureGlobalCli`：找不到 CLI 时 `interactive = stdout.isTTY && !env.CI` 且非 dry-run 才自动 `npm i -g specrune@<同版本>`——**交互终端自动落全局已有先例**（任务 11-25-host-install-command）。
- 安装器子命令只有 `install | uninstall | status`（`installer-core.mjs:693` 用法、`:738` `parseArgs`）；没有 `--version`，没有 `upgrade`。
- `npx specrune-pi@0.12.0 install --dry-run` 可正常出计划；真实安装从 npx 缓存运行后，`specrune-pi` 不在 PATH，后续 `status` / `uninstall` / 自动跟随链都找不到安装器。状态文件不记录安装器自身路径（`installer-core.mjs` 写 `{protocol, version, cli, files, skills, …}`）。
- project scope 状态在 `<project>/.specrune/.state/plugins/<adapter>.json`；global scope 状态在宿主全局根下的 `GLOBAL_STATE_FILE`（各 adapter 自定，如 `plugins/pi/src/install.mjs:302`、`plugins/opencode/src/install.mjs:175`、`plugins/claude/src/install.mjs:552`）。

### 升级链现状

- `core/internal/cli/upgrade.go:119`：npm 渠道在网络请求前拒绝——「specrune 由 npm 安装，不能自更新。请运行: npm i -g specrune@latest」。`--check` 在 npm 渠道同样被拒；二进制渠道 `--check` 两种结果都 exit 0。
- `core/internal/cli/autoupdate.go:253` `outdatedAutoUpdatePlugins` 只扫 **project 级**状态（`.specrune/.state/plugins/*.json`）；global scope 安装（DSH 只有 global；其他宿主 `-g`）不在自动跟随链里。`runAutoUpdate` 对落后插件重跑磁盘上的**旧**安装器 `install`：旧模板重渲染、状态版本不前进，下一轮落到「安装器未能推进版本」提示——插件包本身从不升级。
- 后台链是 detached、必然非 TTY；`startDetachedAutoUpdate` 注入 `SPECRUNE_AUTO_UPDATE=0`、写 `.specrune/.state/auto-update.log`、锁 30 分钟。

### 规范与文档

- `.specrune/spec/npm/npm-distribution.md:215`「init 在 `_npx` 临时目录拒绝」；反模式红线「在非交互环境里悄悄 `npm i -g`……判定是 `stdout.isTTY && !env.CI`」，点名「安装器的自动升级链（detached spawn，必然非 TTY）」。
- `.specrune/spec/upgrade-contract.md`（GitHub Release 自更新）与 §auto-update-contract（完成判定只看 `.version`；npm 渠道日志提示手动重装）。
- 文档口径统一为「只支持全局安装、npx 不受支持 / 仅临时试装」：`README.md:40`、`README.md:84`、`npm/cli/README.md:17`、`plugins/pi/README.md:37`、`plugins/opencode/README.md:37`、`plugins/claude/README.md:29`、`plugins/codex/README.md:30`、`plugins/dsh/src/install.mjs:100`（用法文本「不要用 npx」）。
- `core/internal/cli/init_preview.go:201` 的来源行已写 `npx specrune-<host> install`，与上述口径自相矛盾。

### 平台行为（实验）

- 实验目录 `%TEMP%\specrune-lock-exp`：本地装 `specrune@0.12.0`，让 `specrune.exe` 保持运行，再 `npm i specrune@0.12.1` → **npm exit 0**，旧平台包目录被改名为 `node_modules\.specrune-windows-x64-<随机>`，仅警告 `EPERM: operation not permitted, unlink …\specrune.exe`；新版本就位，旧进程继续运行。结论：npm 渠道在进程内 `npm i -g` 可行，残留目录的后续清理时机未验证。

### 桥的时限与 npx 调用耗时（实验）

- 宿主桥每一轮请求都 spawn 一个 `specrune hook-serve` 子进程，发一帧、读一帧即终止；宿主只等 `BRIDGE_FALLBACK_MS = 1_500`（`plugins/pi/src/extension.ts:56`，须大于桥最高档 800 ms），超时即降级、规范注入跳过。OpenCode 同形（`plugins/opencode/src/plugin.ts`）。
- 实测耗时（npm 11.21.3，`%TEMP%\npx-timing-probe`）：全局 `specrune version` 209 / 164 ms；`npx --yes specrune@0.12.0 version`（已在 npx 缓存）2289 / 1207 ms；`npx --yes specrune@latest version` 2600 / 1211 ms。经 npx 每次调用慢 6–13 倍，稳定超过 1.5 s 兜底 → 「纯 npx 常驻运行」不可行。
- 扩展的 CLI 定位链已含 project 安装状态的 `cliPath`（`plugins/pi/src/extension.ts:233` `findProjectStateBinary()`、`plugins/opencode/src/plugin.ts:197`），即「指向一份非 npm 全局副本」在架构上有先例。

## 拆分决定

父任务 + 2 个有序子任务（两者共享 `installer-core.mjs` 与 `npm-distribution.md`，且 B 以 A 的「npx 运行落为全局」为前提）：

| 子任务 | 目录 | 范围 |
|---|---|---|
| A · npx 引导 | `12-05-npx-bootstrap` | npx 识别、启动器与安装器的落点规则、Go init 拒绝改提示、文档与规范口径 |
| B · 插件自更新 | `12-05-plugin-self-update`（depends-on A） | `--version`、`upgrade [--check] [--json] [--to]`、CLI npm 渠道 `upgrade`、自动跟随链原地升级安装器包、规范红线收窄 |

B 依赖 A：链与 `upgrade` 要找的「已全局安装的安装器」正是 A 的落点规则保证存在的；两者共用 `installer-core.mjs`，A 先改避免冲突。

## Requirements

父级需求；子任务的 prd.md 各自细化。

1. **npx 识别**：CLI 启动器与插件安装器共用一条判定——`npm_lifecycle_event=npx`、`npm_command=exec`、或自身包根路径含 `_npx` 段，任一命中即为 npx 运行。
2. **npx 运行的落点规则**（沿用 `ensureGlobalCli` 的既有判定）：先按 `SPECRUNE_BIN` → PATH → `npm root -g` 找稳定 CLI。找到且不旧于本次运行的副本 → 直接用它，不重复安装。找不到或更旧时：交互终端（stdout TTY、非 CI、非 dry-run）自动执行 `npm i -g <包>@<本次版本>` 并打印一行提示；非交互不装、只提示。装失败不改原命令的退出码，给出手工命令。
   - CLI：`npx specrune init` 先完成落点，再从稳定副本继续执行同一条命令。
   - 插件：`npx specrune-<host> install` 安装成功后把安装器自己落全局，使 `status` / `uninstall` / `upgrade` 与自动跟随链找得到它。
3. **Go `init`**：npx 下的硬拒绝改为 stderr 提示（`--json` 时 stdout 保持纯 JSON）。
4. **安装器命令面**（5 个宿主一致）：`--version` 输出自身包版本；`upgrade [--check] [--json]` 用 `npm view <pkg>@latest version` 查最新；升级 = `npm i -g <pkg>@<latest>`，随后由**新**安装器对已有状态的 scope 重跑 `install`，旧进程不重渲染。
5. **CLI `upgrade` 在 npm 渠道可用**：`--check` 查 npm latest；升级 = `npm i -g specrune@<latest>`，随后对当前项目已安装的每个宿主插件：把 `specrune-<host>` 包升到同一版本，再调用新安装器 `upgrade --to <CLI 版本>` 刷新 project 与 global 两个 scope；二进制渠道行为不变。
6. **自动跟随链**：插件安装器落后于 CLI 且该安装器是**已全局安装的 npm 包**时，链先 `npm i -g specrune-<host>@<CLI 版本>`，再由新安装器重跑 `install --scope project --dir <项目根>`；不是 npm 全局包（PATH 上其他来源的二进制、找不到）时维持现状（写状态与手工命令）。护栏：从不新装、不追 latest、不加 `--force`、`SPECRUNE_AUTO_UPDATE=0` 与 `auto_update.enabled: false` 可关、沿用锁与日志、失败不重试。
7. **文档与规范同步**：上列 README、DSH 用法文本、`npm-distribution.md`、`upgrade-contract.md`、auto-update-contract 与实现一致。

## Acceptance Criteria

- [x] 交互终端里 `npx --yes specrune@latest init --developer <名字>` 完成初始化，随后新开终端 `specrune version` 报同版本。 证据：A·M1/M4：isTTY 下启动器自动 `npm i -g specrune@<同版本>`，把 prefix 放进 PATH 后再跑不再提示。验收用本地 tgz 代替 registry 的 latest。
- [x] 无 TTY 或 `CI=1` 时同一命令初始化成功、不写全局，stderr 给出 `npm i -g specrune@<版本>` 提示；`--json` 输出仍是单个 JSON 文档。 证据：A·M2/M2b：受限 PATH + 非 TTY 下 init 成功、不写全局，stderr 一行 `npm i -g specrune@<版本>`；`--json` 时提示在 stderr、stdout 单个 JSON。
- [x] 交互终端里 `npx --yes specrune-pi@latest install` 成功后 `specrune-pi status` 在新终端可用。 证据：A·M1/M4：isTTY 下启动器自动 `npm i -g specrune@<同版本>`，把 prefix 放进 PATH 后再跑不再提示。验收用本地 tgz 代替 registry 的 latest。
- [x] 5 个安装器均支持 `--version` 与 `upgrade --check`；`upgrade` 后 `status` 的版本与宿主文件均为新版本。 证据：B：五个安装器的 `--version` / `upgrade --check` 有单测（plugins/*/test/install.test.mjs）；真升级交接链实测 specrune-pi 1.0.0 → 2.0.0 后状态 version 与宿主文件均为新版本。
- [x] npm 渠道 `specrune upgrade --check` 报出可升级版本；`specrune upgrade` 升级 CLI 并带动 project 与 global scope 的已安装插件。 证据：B：`specrune upgrade --check`（假 npm）报可升级并逐个列出项目内插件；钉插件再交接由 upgrade_installchannel_test 覆盖，project / global 两个 scope 的刷新由 upgrade.test 覆盖。
- [x] CLI 升级后的首次会话，已全局安装的插件安装器被升到 CLI 版本并重跑 install，`.specrune/.state/auto-update.log` 有记录；`SPECRUNE_AUTO_UPDATE=0` 时不发生。 证据：B：真实 hook-serve 后台链实测 0.13.5 → 0.14.0，auto-update.log 与 auto-update.json 记了 upgrade 命令；`SPECRUNE_AUTO_UPDATE=0` 的早退沿用既有实现与测试。
- [x] 上列文档与规范页不再写「不支持 npx」，且与实际行为一致。 证据：两份 PR 的 docs 提交；`git grep` 旧口径只剩与渠道无关的位置参数说明。

## Out of Scope

- 让 npx 成为常驻运行方式（宿主钩子每次经 npx 调用）。
- `pnpm dlx` / `yarn dlx` / `bunx` 的识别。
- 二进制渠道的 GitHub Release 自更新与发布流程。
- 宿主插件架构重构（模板改由 CLI 提供、安装器变成薄壳）。
- 把 global scope 的状态文件搬到统一的机器级注册表。

## Open Questions

- 无阻塞问题。Q1（npx 落地形态）、Q2（跟随链能否原地升级安装器包）已由用户裁定，见 Goal。
- 技术细节（由子任务 design.md 定，不需用户决策）：启动器是否重执行稳定副本（A 选不重执行）、安装器 `upgrade` 的 scope 刷新规则与状态字段（B）。

## Coverage taxonomy

| 类别 | 状态 | 说明 |
|---|---|---|
| Goal & scope | covered | Goal、Out of Scope 已写明；npx 落地形态已定（Q1） |
| Domain & data | covered | npx 判定信号、状态文件位置、安装器命令面已核实；安装器自身路径不进状态文件（由落全局解决） |
| Interaction & states | covered | npx → 稳定安装的转换、跟随链「安装器落后」分支（原地升级）均已定 |
| Non-functional quality | covered | 后台链保持 detached、加锁、写日志；`status` 保持离线，联网只在 `upgrade` |
| Integration & dependencies | partial | npm 11.21.3 实测；旧 npm 版本的 npx 行为由「包根含 `_npx` 段」兜底，未实测；Linux 全局前缀不可写时失败并给 prefix 提示（沿用 `installGlobalCli` 的 EACCES 文案） |
| Edge cases & failure handling | covered | 装失败不改退出码、Windows 运行中 exe 的 npm 替换已实验、旧安装器缺 `upgrade` 时不被调用（CLI 自己升包后只调新安装器） |
| Constraints & trade-offs | covered | 规范红线按 Q2 收窄，落在 B 的范围里 |
| Completion signals | covered | 上方验收标准均可观察 |

## Implicit requirements sweep

| 条目 | 判定 | 说明 |
|---|---|---|
| 崩溃后不得丢失或重复的数据 | applied | `npm i -g` 中断后旧版本仍可用（npm 原子换目录）；后台链沿用 auto-update 锁与状态文件，不重复触发 |
| 敏感 / 个人数据 | not-applying | 只处理包版本与 npm 配置，不接触个人数据；`npm view` 走用户自己的 registry 配置 |
| 权限 | applied | 非交互不写全局；Linux 全局前缀不可写时失败并提示，不提权 |
| 审计轨迹 | applied | 后台链的每次尝试写入 `.specrune/.state/auto-update.log` 与 `auto-update.json`（沿用） |
| 失败时用户看到什么 | applied | 每条失败路径给出退出码与手工命令（需求 2、4、5） |
| 依赖现有行为的人与兼容性 | applied | 已装旧安装器（无 `upgrade`）给手工命令；二进制渠道行为不变；`install/uninstall/status` 参数面不变 |
| 无障碍 / 本地化 / 合规 | not-applying | 无新增；文案沿用现有中英混排风格 |
