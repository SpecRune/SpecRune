# 安装器不落 npm 全局：经 npx 一次性取用

## Goal

`npx specrune-<host> install` 是宿主插件的首选安装方式，安装器只在这一次运行里被用到，不该在 npm 全局再留下一个常驻包。目标：安装器停止把自己落成 npm 全局；事后需要安装器的每条路径（`specrune upgrade`、后台跟随链、DSH 面板的宿主管理、用户手工 status / uninstall）改为 `npx --yes specrune-<host>@<版本>` 现取现用；安装器的 `upgrade` 子命令随全局包一起退场。常驻的仍然只有 `specrune` CLI。

**跑通也算失败**：

- 新机器按 README 装完，`npm ls -g --depth=0` 里出现任何 `specrune-<host>` 包。
- CLI 升级后宿主插件不再自动跟上（跟随链找不到 npx 或命令拼错后静默失败）。
- 非 TTY 下 npx 停在「Need to install the following packages」确认（漏了 `--yes`）。
- 克隆来的仓库靠一份 `.specrune/.state/plugins/<任意名>.json` 让 CLI 去 npx 执行一个非 SpecRune 官方的包。
- 顺手改掉 Q1（让 `npx specrune init` 也不再落全局 CLI）——这不在本任务范围，做了算越界。

## 与既有决策的关系

- **保留** 12-05 任务的 Q1：稳定的 `specrune` CLI 只有两种来源——npm 全局安装，或 PATH 上已有的二进制。
- **保留** Q2 的护栏精神，但它的对象消失：本任务之后没有任何路径新装或升级全局的安装器包，规范红线收窄为「非交互环境不得新装全局包（`specrune` CLI 自身的引导除外）」。
- **取代** `.specrune/tasks/archive/2026-12/12-05-npx-bootstrap-plugin-selfupdate/prd.md` 的需求 2（「安装成功后把安装器自己落全局，使 status / uninstall / upgrade 与自动跟随链找得到它」）与对应验收第 3 条。当时落全局是为了让事后路径找得到安装器；现在事后路径改经 npx，前提不成立。

## Confirmed Facts

### 现状：一次 npx 安装落两个全局包

- `bootstrapSelf`（`npm/cli/lib/installer-core.mjs:768`，调用点 `:2411`）：经 npx 运行且 `install` 退出 0 时，交互终端里把自己 `npm i -g` 进全局，非交互只打印命令。所以 `npx specrune-pi install` 在新机器上装两个全局包：`specrune`（启动器引导，必须常驻）+ `specrune-pi`（安装器，只在装/升/卸时用）。
- 事后路径全都假设安装器在 PATH：
  - `specrune upgrade` 的 npm 渠道：`core/internal/cli/npm.go:189-245`——先看 `npm root -g` 下有没有 `specrune-<adapter>`、版本是否更低，才 `npm i -g`，再同步跑它的 `upgrade --to <目标> --dir <项目根>`。
  - 后台跟随链：`core/internal/cli/autoupdate.go:696-721` 按 PATH → 当前 exe 同级 → 同级 `bin/` 找 `specrune-<adapter>`；`:353` 按安装器版本是否 ≥ `0.13.0` 分流成 `upgrade --to` 或 `install`。
  - DSH 面板的宿主管理：`plugins/dsh/panel/lib/index.js:685-712`（`hostExe` / `hostStatus`，PATH 上没有就报 `{missing: true, install: "npm i -g …"}`）、`:725-757`（`runHost`：缺安装器先 `npm i -g`，卸载成功后 `npm rm -g`）。
  - 用户手工 `specrune-<host> status | uninstall | upgrade`。
- 实测时延：`npx --yes specrune@0.12.0 version` 2289 / 1207 ms，`@latest` 2600 / 1211 ms，全局安装的 CLI 209 / 164 ms。CLI 必须常驻（宿主每轮 spawn，桥只等 1.5 s），安装器没有这个约束。

### npm exec 的官方行为（docs.npmjs.com/cli/v11/commands/npm-exec）

- 「When standard input is not a TTY or a CI environment is detected, `--yes` is assumed.」→ 非 TTY 下不会卡确认，但显式 `--yes` 更稳，不依赖这条默认。
- 「The requested packages are installed to a folder in the npm cache, which is added to the PATH environment variable in the executed process.」→ 取用不留全局包，每个（包, 版本）在 `_npx` 缓存留一份。
- 「Package names with a specifier will only be considered a match if they have the exact same name and version as the local dependency.」→ 带 `@<精确版本>` 的调用不会被当前项目的本地依赖截胡。
- `npx` 下旗标必须在位置参数之前：`npx --yes <包>@<版本> <子命令> …`。

### 既有缺陷：CLI 升级链对 DSH 用错了包名

- `npm.go:210` `pkg := "specrune-" + plugin.adapter`，adapter `dsh` 得到 `specrune-dsh`；真正的包名是 `specrune-dsh-host`（`plugins/dsh/package.json:2`），`specrune-dsh` 只是命令名（`plugins/dsh/src/install.mjs:1217-1219`：`command: "specrune-dsh"`、`packageName: "specrune-dsh-host"`）。
- 结果：`specrune upgrade` 对 DSH 永远走「不是 npm 全局安装…跳过；要安装: `npm i -g specrune-dsh@X`」——既没升，提示的包在 registry 上也不存在。改经 npx 必须带包名映射，顺带修掉。

### DSH 运行时不依赖安装器包的位置

- 中立目录 `<DSH_HOME>/specrune/` 是安装器从包源**复制**出来的副本（`plugins/dsh/src/install.mjs:11`「中立目录（插件源码，唯一真源）」），profile 以 `link:<中立目录>` 挂载（`:620-624`），不是链到 npm 全局包目录。安装器包待在 npx 缓存里不影响 DSH 加载。

### 信任边界：adapter 名来自项目目录

- `installedAutoUpdatePlugins`（`core/internal/cli/autoupdate.go:263-291`）把项目 `.specrune/.state/plugins/` 目录下每个 `.json` 的文件名当 adapter，只用 `adapterNamePattern`（`:54`，`^[a-z][a-z0-9-]*$`）卡字符集；注释写明状态文件不可信。
- 今天这个名字只用来在 PATH 上找 `specrune-<adapter>`，找不到即跳过，无害。改成 `npx --yes specrune-<adapter>@<版本>` 之后，同一个名字会让 CLI **从 registry 下载并执行**对应的包：`specrune-` 前缀下没被官方占用的名字任何人都能发布，克隆来的恶意仓库加一份 `.specrune/.state/plugins/evil.json` 就能借升级链在受害者机器上后台执行代码。
- 结论：交给 npx 的包名只能来自 CLI 内置的 adapter → 包名白名单，名单外的状态文件跳过并说明原因。它同时给出 DSH 的包名映射。
- 先例：`core/internal/cli/misc.go:250` 的生产代码已有硬编码平台名列表（`removedPlatformInitFlags`）。与 `.specrune/spec/guides/platform-registry.md:18-19`「CLI 里出现具体平台名用于安装/卸载/模板落位就是越界」的关系：白名单是信任边界，不是安装表；规范里补一句说明。

### 规范与文档里要改的口径

| 位置 | 现在的说法 |
|---|---|
| `.specrune/spec/upgrade-contract.md` `## npm 渠道与安装器自更新 {#installer-self-update}` | npm root -g 下有且更低才 `npm i -g specrune-<adapter>`，再跑 `upgrade --to`；含安装器 upgrade 子命令契约与「跟随链按安装器版本分流」。锚点被 `core/cli-command-surface.md:193-194`、`npm/npm-distribution.md:196-199,:264` 引用，改写时保留锚点 |
| 同文件 `## 动作与幂等 {#auto-update-actions}` | 「宿主插件」条的定位链与版本分流；「旧安装器给日志提示」整条 |
| 同文件 `## 可见性与存量 {#auto-update-visibility}` | 末条「npm 全局包的升级由 specrune upgrade 与安装器 upgrade 负责」 |
| `.specrune/spec/npm/npm-distribution.md` `:175-179`、`:196-199`、`:202-213`、`:244-251`、`:255-264` | 「安装器成功后自落全局」「安装器的 upgrade [--check] [--to <版本>] 只升全局包里已有的自己」；反模式条把「插件安装器的自落全局」列为 npx 引导的附加动作 |
| `.specrune/spec/cli-contract.md:43` | 环境变量 `SPECRUNE_INSTALLER_UPGRADE_HANDOFF` 行 |
| `.specrune/spec/plugins/dsh-panel-state.md:136-159` | 部署链路把「全局 npm 包」当作安装器的输入源 |
| `core/internal/cli/misc.go:283-292` | `initHelp` 的安装指引全是 `npm i -g … && … install`，并写着「也可以经 npx 运行安装器：交互终端里它会在装完后把自己落成 npm 全局安装」 |
| `.specrune/spec/guides/platform-registry.md:18-19` | 判据「CLI 里出现具体平台名用于安装/卸载/模板落位就是越界」；补一句：升级链的 adapter → 包名白名单是信任边界，不是安装表 |
| `README.md:42`、`:84` | upgrade 说明里的 `specrune-<host> upgrade`；「npx <npm 包> install 也可以：装完后…把自己落成 npm 全局」 |
| `npm/cli/README.md:18`、`:29`、`:47`；`plugins/{pi,claude,codex,opencode,dsh}/README.md`；`plugins/dsh/panel/README.md:19` | 同上口径；panel README 还写着「不要用 `npx specrune-dsh install`」 |

不动：`README.md:40`、`npm/cli/README.md` 里启动器经 `ensureGlobalPackage` 落全局 CLI 的说明（Q1）；`core/internal/specrune/assets/skills/specrune-meta/references/platform-files.md:7` 与 `init_preview.go:200` 已是 npx 口径；`plugins/pi/src/extension.ts:129`、`plugins/opencode/src/plugin.ts:80` 的注释写着 `specrune-<adapter> install …`，动到时顺手改成 npx 形式（只是注释）。

### 代码位

- 安装器核心 `npm/cli/lib/installer-core.mjs`：`UPGRADE_HANDOFF_ENV` `:781`；用法与旗标说明 `:959`、`:975-977`、`:987`；命令集 `:1062`；upgrade 专属拒绝 `:1186-1191`；`targetsForUpgradeScope` `:2635`；`upgrade(opts)` `:2659`；交接 `:2700-2711`、`:2777-2778`；dispatch `:2848-2849`；导出 `:2861`。`install()` 的 `silent` / `refreshing` 选项（`:1879`、`:2239`）只为 upgrade 服务，随之核实清理。
- 五个入口的 `export const { install, uninstall, status, upgrade, parse, main } = createInstaller(adapter)`：`plugins/opencode/src/install.mjs:269`、`plugins/pi/src/install.mjs:593`、`plugins/claude/src/install.mjs:913`、`plugins/codex/src/install.mjs:918`、`plugins/dsh/src/install.mjs:1266`；DSH 用法文本 `plugins/dsh/src/install.mjs:97-126`。
- Go：`core/internal/cli/autoupdate.go` `adapterNamePattern` `:50-54`、`installedAutoUpdatePlugins` `:263-291`、`installerSelfUpdateVersion` `:32-35`、`resolveAutoUpdateInstaller` `:115`、分流 `:333-364`、`installerSupportsSelfUpdate` `:417-419`、`manualPluginCommand` `:493-495`、`findAutoUpdateInstaller` `:696-721`、`:808` 日志；`core/internal/cli/upgrade.go:59-67` 测试注入缝 `upgradeDeps.locateInstaller` / `installerFor`；`core/internal/cli/npm.go:189-245`。
- DSH 面板：`plugins/dsh/panel/lib/index.js:188` `HOST_PKG`、`:128-150` `specruneExe()`（取本机 CLI 版本时复用）、`:685-712`、`:725-757`、路由 `:1476-1514`；前端 `plugins/dsh/panel/lib/client.js:3457`「未装 · 含装安装器」。
- 测试清单：`Taskfile.yml:61`（`npm:test` 显式列了 `npm/cli/test/upgrade.test.mjs`，删文件后同步）、`:73`（`plugins:test` 的面板一行只列了 `package` 与 `source`，`hosts` 等四个面板测试文件没进 CI）。
- 测试：`npm/cli/test/upgrade.test.mjs`（551 行，整文件删）；`npx-bootstrap.test.mjs`（`isNpxRun` / `ensureGlobalPackage` 用例保留，「安装器成功后自落全局」用例改写）；`installer-core.test.mjs` 无 upgrade 命中；各插件 `install.test.mjs` 的 upgrade 用例（pi `:1064,:1089`；claude `:957,:1094,:1119`；codex `:856,:1087,:1112`；dsh `:1757,:1782`）；Go `autoupdate_test.go`（`:49-65`、`:587`、`:627`、`:690`）与 `upgrade_installchannel_test.go`（`:68` 假安装器、`:205`）；面板 `test/hosts.test.mjs`（`:131-134`）、`test/source.test.mjs`（`:546`、`:586-595`、`:652-655`）。

## 拆分决定

单任务，`decompose_reason` 见 task.json。四条取用路径与「停止自落全局」必须同一个提交切换：安装器一旦不再落全局，仍按全局包定位的升级链和面板就会断，拆成子任务会在主干留下不可用的中间态。

## Requirements

### R1 安装器不再把自己落全局

1. 删除 `bootstrapSelf` 及其调用。`npx specrune-<host> install` 成功后，npm 全局最多只多出 `specrune`（已有则不动或原样升级，Q1 不变）。
2. 经 npx 运行且 `install` 成功时，stderr 末尾一行提示事后取用方式：`安装器经 npx 取用，未装进 npm 全局；之后：npx <包名> status | uninstall`。`--json` 时 stdout 仍只有 JSON。
3. `isNpxRun`、`ensureGlobalPackage` 保留：启动器仍靠它们落全局 CLI（`npm/cli/lib/launcher.js:207-208`）。
4. 安装器经 npx 运行时，它自己打印的、以自身命令开头的提示（技能没装完时的「重跑」`rerunInstallCommand`、卸载与 status 的后续命令）改成 `npx <包名>[@<版本>] …` 形式；非 npx 运行（显式全局安装或仓库内）保持 `specrune-<host> …`。

### R2 删除安装器的 `upgrade` 子命令

- 从 `installer-core.mjs` 与五个入口删除：`upgrade()`、`targetsForUpgradeScope`、`UPGRADE_HANDOFF_ENV` 与交接逻辑、用法与旗标说明、命令集里的 `upgrade`、upgrade 专属的旗标拒绝；只为 upgrade 服务的 `install()` 选项一并清理。
- 入口导出改为 `{ install, uninstall, status, parse, main }`；`specrune-<host> upgrade` 按未知命令处理（退出码 2）。
- DSH 安装器用法文本同步。

### R3 `specrune upgrade` 的 npm 渠道（`npm.go`）

1. `npm i -g specrune@latest` 之后，对项目 `.specrune/.state/plugins/` 状态里名单内（R8）的每个宿主（项目范围与现在相同）：同步执行 `npx --yes <包名>@<CLI 目标版本> install --scope project --dir <项目根>`，输出透传，子进程环境 `SPECRUNE_AUTO_UPDATE=0`，每个宿主 300 s 超时（新增：现在前台同步跑安装器没有超时）。
2. 包名只取自 R8 的白名单（`dsh` 对应 `specrune-dsh-host`）；命令名恒为 `specrune-<adapter>`，只出现在文案里。
3. 删除「`npm root -g` 下有它且更低才升」的判定、`runInstallerUpgrade`、退出码 2 分支；这条路径不再读全局包版本。
4. npx 定位顺序：PATH → 当前可执行文件同级目录 → 同级 `bin/`；Windows 经 `cmd /d /s /c`。找不到时该宿主报「<包名>: 找不到 npx（需要 Node.js）；手动执行: npx --yes <包名>@<版本> install --scope project --dir <项目根>」，计入失败汇总，不拦其余宿主。
5. `--check` 行为不变（只报告，不取安装器）。不在项目内时的提示改为「在项目根目录重跑 specrune upgrade，或运行 npx specrune-<host>@<版本> install」。

### R4 后台跟随链（`autoupdate.go`）

1. 落后的宿主插件恒用一条命令：`npx --yes <包名>@<当前 CLI 版本> install --scope project --dir <项目根>`；detached；`SPECRUNE_AUTO_UPDATE=0`；不设超时（沿用）。拿到的安装器必然与 CLI 同版本，不再出现「重跑磁盘上的旧安装器」。
2. 定位缝 `resolveAutoUpdateInstaller(adapter)` 与 `upgradeDeps.locateInstaller` 改为定位 npx（同一个函数，测试可注入）；adapter 名字符集校验保留，并套 R8 的包名白名单（状态文件不可信）。
3. 删除 `installerSelfUpdateVersion`、`installerSupportsSelfUpdate`、按安装器版本的分流、`manualPluginCommand` 的版本分支与「旧安装器」日志；手工提示恒为 `npx --yes <包名>@<版本> install --scope project --dir <项目根>`。
4. 幂等与失败语义不变：每个 CLI 版本、每个落后插件至多一次尝试；失败不重试同一版本；状态文件记 `failed` 与 stderr 尾部。日志与状态里记实际执行的命令行。

### R5 DSH 面板的宿主管理

1. `hostStatus` / `runHost` 统一经 `npx --yes <HOST_PKG[host]>@<本机 CLI 版本>` 取用安装器；`status` 超时 60 s，`install` / `uninstall` 超时 300 s。
2. 不再 `npm i -g` / `npm rm -g` 安装器包；删除 `missing` 状态与前端「未装 · 含装安装器」分支。npx 找不到或退出非 0 归入现有 `error` 字段。
3. 本机没有 `specrune` CLI 时，宿主管理返回 `error`，提示先装 CLI（`npx specrune init`）。

### R6 文档与规范

1. README 把 `npx specrune-<host> install`（可带 `@<版本>`）写成首选；`npm i -g <包名> && specrune-<host> install` 仍可用，标为「想把安装器常驻时」。事后命令统一写 `npx specrune-<host>[@<版本>] status | uninstall`。
2. 改写 Confirmed Facts 表里列出的全部位置。`upgrade-contract.md` 的 `{#installer-self-update}` 一节改题为「npm 渠道与宿主安装器的取用」，锚点不动。
3. `npm-distribution.md` 的反模式条：npx 引导只剩「启动器落全局 CLI」一项；「非交互环境不得新装全局包」红线保留。
4. `dsh-panel-state.md` 部署链路的「输入源」改为「安装器包所在目录（npx 缓存副本、显式全局安装的包、或仓库工作区）」，本仓库的部署步骤随之改写。

### R7 测试

- 删 `npm/cli/test/upgrade.test.mjs`。`npx-bootstrap.test.mjs`：「安装器经 npx 运行成功后不落全局（不调 `npm i -g`）、stderr 有提示、`--json` 时 stdout 纯净」。五个插件的 `install.test.mjs` 删 upgrade 用例，各加一条「`upgrade` 是未知命令，退出 2」。`plugin-exports.test.mjs` 断言新的导出集合。
- Go：假安装器换成记录 argv 的假 `npx`。覆盖：钉到 CLI 版本的包名参数、`--yes`、`SPECRUNE_AUTO_UPDATE=0`、`install --scope project --dir <根>`、DSH 包名映射、找不到 npx 的文案、npm 渠道不再调 `npm root -g`、名单外 adapter 被跳过且不调 npx、前台 300 s 超时、白名单与 `plugins/*/package.json` 的 `name` 逐项一致（防漂移）。
- `Taskfile.yml`：`npm:test` 去掉 `upgrade.test.mjs`；`plugins:test` 的面板一行补齐全部六个测试文件（`clone-route`、`hosts`、`package`、`record-session-records`、`research-files`、`source`）。开工前先单独跑这六个文件确认基线。
- 面板：`hosts.test.mjs` / `source.test.mjs` 断言 npx 调用形态与超时，`missing` 不再出现。

### R8 信任边界：adapter → 包名白名单

1. CLI 内置一张 adapter → 包名表：`pi` → `specrune-pi`、`claude` → `specrune-claude`、`codex` → `specrune-codex`、`opencode` → `specrune-opencode`、`dsh` → `specrune-dsh-host`。R3、R4 两条路径只对表内 adapter 调 npx；包名与版本（CLI 自身版本）都不取自状态文件。
2. 名单外的状态文件：`specrune upgrade` 打印「<adapter>: 不是已知宿主，跳过」；跟随链把它记进状态的 skipped 列表（原因同上），不 spawn。效果等同今天「PATH 上找不到」。
3. Go 单测读仓库 `plugins/*/package.json` 的 `name`，断言与白名单逐项一致，防止两份名单漂移。
4. `platform-registry.md` 的越界判据下补一句：这张表是升级链的信任边界，不是安装表；新宿主随同一个版本集加进来。

## Acceptance Criteria

- [x] 新机器上非交互执行 `npx --yes specrune-pi@<版本> install --scope project --dir <项目>` 后，`npm ls -g --depth=0` 有 `specrune`、没有 `specrune-pi`；交互终端里同样不落安装器包，只在 stderr 多一行事后取用提示。
- [x] 项目内 `specrune upgrade` 把 CLI 升到 X 后，对每个落后的宿主执行 `npx --yes specrune-<host>@X install --scope project --dir <项目根>`（DSH 用 `specrune-dsh-host`），不再 `npm i -g` 安装器包；后台跟随链执行同一条命令；两处的子进程都带 `SPECRUNE_AUTO_UPDATE=0`，跑完后项目状态里的插件版本等于 X；项目里放一份名单外的状态文件（如 `.specrune/.state/plugins/evil.json`）时两处都不为它调 npx，输出与状态里记「不是已知宿主，跳过」。
- [x] 五个安装器不再有 `upgrade` 子命令与 `SPECRUNE_INSTALLER_UPGRADE_HANDOFF`，`specrune-<host> upgrade` 退出码 2；CLI 二进制里不再有 `installerSelfUpdateVersion` 分流。
- [x] DSH 面板的宿主状态、安装、卸载都经 `npx --yes <包名>@<本机 CLI 版本>` 完成，不再 `npm i -g` / `npm rm -g` 安装器包，界面上没有「未装 · 含装安装器」。
- [x] Confirmed Facts 表列出的文档与规范位置不再出现「安装器自落全局」「`specrune-<host> upgrade`」口径且 `specrune specs --check` 无悬空引用；`go test ./...`、`npm test`（npm/cli、五个插件、DSH 面板）全过。

### 验收证据（2026-12-07，工作提交 `770a0028`）

- 第 1 条：实机（Windows，隔离的 npm prefix 与 cache）经真 npx 跑 `install --scope project`，退出 0，全局目录里没有安装器包，stderr 末尾有事后取用提示；`npx-bootstrap.test.mjs` 覆盖交互 / 非交互 / `--json`。
- 第 2 条：实机 `specrune upgrade --check` 报 `specrune-pi: 0.12.0 -> 0.13.0`，`specrune upgrade` 经真 npx 取 0.13.0 的安装器重装，项目状态回到 0.13.0，全局目录前后无变化；后台跟随链经 `hook-serve` 触发后同样经 npx 重装并写回状态。名单外状态文件不调 npx 由 Go 单测覆盖（`TestPluginPackageNameOnlyAdmitsKnownAdapters` 与 npm 渠道用例）。
- 第 3 条：实机 `specrune-pi upgrade --dir <项目>` 退出 2（未知子命令）；五个入口导出集合由 `plugin-exports.test.mjs` 断言；`installerSelfUpdateVersion`、`SPECRUNE_INSTALLER_UPGRADE_HANDOFF` 在产品代码与规范里 0 命中。
- 第 4 条：面板测试断言 npx 调用形态、超时与 `missing` 不再出现（`hosts.test.mjs`、`source.test.mjs`）。**未在真 DSH 里实机验证**（本机未装 DSH）。
- 第 5 条：在检出工作提交的干净 worktree 里 `specrune specs --check` 通过、`TestSpecCheckGate` 通过；`go test ./... -count=1` 全过（同一份代码在全量门禁里跑过）；npm 8 个测试文件 161 / 160 过 / 0 败 / 1 跳过；五个插件安装器测试全过；DSH 面板六个文件 107 / 107。

## 交付物

1. 安装器与面板改动：`npm/cli/lib/installer-core.mjs`、五个 `plugins/<host>/src/install.mjs`、`plugins/dsh/panel/lib/{index,client}.js`，及各自测试与 `Taskfile.yml` 的测试清单。
2. CLI 改动：`core/internal/cli/{npm,autoupdate,upgrade}.go` 及测试。
3. 文档与规范同步：`README.md`、`npm/cli/README.md`、六个插件 README、`.specrune/spec/` 五份规范（upgrade-contract、npm-distribution、cli-contract、dsh-panel-state、platform-registry）。

## Out of Scope

- 让 `specrune` CLI 自身改经 npx 常驻，或让 `npx specrune init` 不落全局 CLI（反转 Q1，理由仍成立）。
- 给 CLI 加 `specrune plugin <cmd> <host>` 门面（11-25 已取消的 R2 边界，可作后续独立提案）。
- 二进制（standalone）渠道用户没有 Node 时如何装宿主插件（未立项）。
- `pnpm dlx` / `yarn dlx` / `bunx` 适配。
- 清理用户机器上已经落全局的 `specrune-<host>` 包：无害孤儿，用户可自行 `npm rm -g`。
- 把 `ensureGlobalPackage` 从 `installer-core.mjs` 搬去启动器一侧（无关搬移）。
- global scope（`-g`）安装的自动刷新：仍靠手工 `npx specrune-<host>@latest install`，与现状相同。

## Open Questions

均不阻塞，设计阶段按默认值定：

1. 面板钉哪个版本——默认问本机 `specrune` CLI 的版本（`specrune version` 输出带 `v` 前缀，如 `v0.13.0`，要去掉），取不到时用面板包自身版本回退。
2. 事后命令是否钉版本——文档与安装器的事后提示不钉（命令短）；CLI、面板生成的命令与安装器的「重跑」提示钉（必须与 CLI 或本次运行同版本）。

## Risks

- **每次取用要联网解析**：暖缓存 1.2–2.6 s，冷缓存更久。离线时升级与面板宿主管理不可用。今天这两条路径同样要联网（`npm view` / `npm i -g`），唯一少掉的离线特例是「全局安装器恰好的目标版本」。
- **发布竞态（已核实不存在）**：`npm/publish.mjs` 的 `buildPlan` 把父包 `specrune` 排在发布计划最后（「父包，最后发布」），插件包先可见。将来若有人改了顺序，这个风险立刻成立：`npx specrune-<host>@X` 404，跟随链对该版本不再重试，恢复手段是手工 `specrune upgrade`（CLI 已是最新时仍会刷新落后的宿主）。
- **名单外的新宿主不跟随**：新宿主的 adapter 没进白名单时，升级链不跟随；靠 R8 的「不是已知宿主，跳过」提示暴露，靠 R8.3 的防漂移测试兜底。
- **npx 缓存占空间**：每个（包, 版本）一份，由 npm 自己管理，不额外清理。
- **面板 status 超时**：从 15 s 放宽到 60 s，代价是 npx 缺失或网络不通时界面多转一会儿。

## Coverage taxonomy

| 类别 | 状态 | 落点 |
|---|---|---|
| Goal & scope | covered | Goal、反目标、Out of Scope |
| Domain & data | covered | 包名/命令名映射（R3.2）、npx 缓存、状态文件语义不变（R4.4） |
| Interaction & states | covered | 四条取用路径（R3–R5）、面板 `missing` 状态删除（R5.2）、未知命令退出 2（R2） |
| Non-functional quality | covered | 时延、离线、缓存（Risks）；无新增全局写权限面；信任边界（R8） |
| Integration & dependencies | covered | npm exec 官方行为、`--yes`、npx 定位顺序（R3.4）、发布顺序（父包最后，已核实） |
| Edge cases & failure handling | covered | 找不到 npx、npx 非 0 退出、无 CLI（R3.4、R4.4、R5.3）；失败不重试同一版本 |
| Constraints & trade-offs | covered | Q1 保留、单任务拆分理由、全局安装器包不再受支持于自动路径 |
| Completion signals | covered | Acceptance Criteria 五条、R7 测试清单 |

## Implicit requirements sweep

| 项 | 判定 | 说明 |
|---|---|---|
| 崩溃时不丢不重的数据 | applied | 状态文件由 CLI 写，语义不变（R4.4）；npx 缓存可丢可重建 |
| 敏感 / 个人数据 | not-applying | 不新增数据采集；命令行只含包名、版本、项目路径 |
| 权限 | applied | 不再写 npm 全局目录（R1、R5.2）；子进程环境 `SPECRUNE_AUTO_UPDATE=0`（R3.1、R4.1）；不可信的 adapter 名不进 npx 命令行（R8） |
| 审计痕迹 | applied | 跟随链日志与状态记录实际命令行（R4.4） |
| 失败时用户看到什么 | applied | 找不到 npx、npx 失败、无 CLI 三种文案（R3.4、R4.4、R5.3） |
| 谁依赖现状 | applied | 已显式全局安装的安装器照常可用；旧安装器的 `upgrade` 调用方只有 CLI，一并删除 |
| 无障碍 / 本地化 / 合规 | not-applying | 文案沿用现有中文风格，无新增界面元素 |
