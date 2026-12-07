# Review ledger

## Findings

### F1 · minor · .specrune/spec/codex-host.md:9
Evidence: 本 diff 把 :5-9 这段改成「经 `npx specrune-codex install`（或先 `npm i -g` …）」，但段尾旧句「npx 只适合一次性试装。」原样留下，同一段自相矛盾；也与 `.specrune/spec/npm/npm-distribution.md`（installer-npx 条：不落全局、事后经 npx 取用）和 `.specrune/spec/guides/platform-registry.md`（首选经 npx 取用）相反。
- R1 open: 删掉这句，或改成「想把安装器常驻时才 `npm i -g specrune-codex`」。
- Fix1 fixed: .specrune/spec/codex-host.md:9 的「npx 只适合一次性试装。」改为「想把安装器常驻时才用 `npm i -g specrune-codex`。」（needs a fresh round）
- R2 verified: `.specrune/spec/codex-host.md:5-9` 现为「经 `npx specrune-codex install`（或先 `npm i -g specrune-codex` 再在项目里执行 `specrune-codex install`）…想把安装器常驻时才用 `npm i -g specrune-codex`。」，旧句「npx 只适合一次性试装。」已删，与 npm-distribution.md、platform-registry.md 同向；`specrune specs --check`（Windows）通过。括号里与段尾各提一次全局安装，略重复，不达 nit。

### F2 · minor · core/internal/cli/npm.go:177
Evidence: 新增提示「或运行 npx specrune-<host>@%s install」——dsh 代入得 `npx specrune-dsh@<版本> install`，`npm view specrune-dsh` → E404（registry 包名是 `specrune-dsh-host`，`specrune-dsh` 只是命令名）。同类占位符还在未改动的 `core/internal/cli/misc.go:47-49`（"host 取 opencode / pi / dsh / claude / codex"）与 `core/internal/cli/init_preview.go:200`；本 diff 在 `init --help`（misc.go:292-294）恰好修了这一类，却漏了这三处。另：root help `core/internal/cli/cli.go:226-228` 仍写「用 npm i -g specrune-opencode && specrune-opencode install（pi / claude / codex / dsh-host 同理）」，`cli.go:237`、`core/internal/cli/skills.go:269-272` 的 Windows 示例也是 `npm i --global` 打头；而 `core/internal/cli/help_contract_test.go:159` 已把 `npm i -g specrune-opencode` 列为 `init --help` 的禁用串（理由「把全局安装当首选」）——两个帮助面两套口径。
- R1 open: npm.go:177 直接列包名（复用 `pluginPackages`）或写「npx specrune-<包名>@<版本> install（dsh 是 specrune-dsh-host）」；root help 与 Windows 示例改成 npx 首选、全局安装作等价做法，并同步 `TestHelpSemanticContracts` 的锚点。
- Fix2 fixed: core/internal/cli/plugin_packages.go 新增 pluginPackageNames()（plugin_packages_test.go 加单测）；npm.go:177、misc.go:47-49、init_preview.go:200 的 `specrune-<host>` 占位符改为真实包名清单，cli.go:226-228/237 与 skills.go:269-273 的 Windows 示例改为 npx 首选；同步 upgrade_installchannel_test.go:175-176、init_test.go:202、init_preview_test.go:165 的锚点（needs a fresh round）
- R2 verified: `plugin_packages.go:19-37` 的闭合表 `pluginPackages` + `pluginPackageNames()`（`slices.Sorted(maps.Values(pluginPackages))`），单测 `TestPluginPackagesMatchPluginManifests` / `TestPluginPackagesSortedNamesForHelpText` / `TestPluginPackageNameOnlyAdmitsKnownAdapters` / `TestNpxInstallCommandShape` 全过；`npm.go:177-178`（不在项目内的提示）、`misc.go:47-49`（init 收到旧旗标的用法错误）都列真实包名清单（含 `specrune-dsh-host`），`init_preview.go:200` 改为「specrune skills install --adapter <宿主> / npx <安装器包名> install」；`cli.go:226-228`、`:237` 与 `skills.go:269-273` 的 Windows 示例改为 npx 首选（`npm i --global` 行删除）；全仓 grep，Go 帮助面与运行时提示里不再有会把 dsh 拼成 `specrune-dsh` 的 `specrune-<host>` 占位——`misc.go:293-294` 的 `<host>` 指安装器命令名且同句标了 dsh 例外（`specrune-dsh`），属有意保留；`help_contract_test.go:145-159`、`upgrade_installchannel_test.go:175-177`、`init_test.go:202`、`init_preview_test.go:165` 的锚点与实现一致（Windows 原生 `go test` 通过）。同类占位符只剩文档（见 F5）。

### F3 · minor · plugins/dsh/panel/lib/index.js:188-194
Evidence: `HOST_PKG` 是第二份手工维护的 adapter→包名白名单。防漂移测试只在 Go 侧（`core/internal/cli/plugin_packages_test.go:15-46` 对 `plugins/*/package.json` 逐个比对）；`plugins/dsh/panel/test/hosts.test.mjs:223-227` 只断言写死的字面量，`source.test.mjs:651-654` 只钉源码形状。改一个 `plugins/*/package.json` 的 name，Go 测试会红，面板却继续在运行时拼 `npx --yes <旧包名>@<版本>`。
- R1 open: 面板加一条读 `../../../plugins/*/package.json`、断言 `HOST_PKG[adapter] === manifest.name`（五个宿主全覆盖）的测试，或两端共用一份表。
- Fix3 fixed: plugins/dsh/panel/test/hosts.test.mjs 新增用例，读 plugins/ 下各安装器包的 package.json 逐个比对 HOST_PKG，并断言宿主名单完全一致（needs a fresh round）
- R2 verified: `plugins/dsh/panel/test/hosts.test.mjs:229-245`：`pluginsDir = join(PKG_ROOT, "..", "..")` 从 test/ 上两级解析到 `plugins/`；只认「直接子目录 + `package.json` + `src/install.mjs`」，`dsh/panel`（name 为 `specrune-panel`，无 `src/`）两层判据都排除；被比对的 `HOST_PKG` 是用正则从 `lib/index.js:188-194` 源码抠出的真实表（:23-26），不是手抄副本；先 `deepEqual` 宿主名单（多一个少一个都红）、再逐宿主 `equal` 包名；`plugins/` 不存在时 `readdirSync` 直接抛，不会静默过。WSL 干净 PATH 下面板 107/107 通过（含该用例）。

### F4 · nit · core/internal/cli/autoupdate.go:306-308
Evidence: `runAutoUpdate(..., previousPlugins map[string]string)` 函数体从不使用该参数（master 同样是死参数，但本 diff 重写了函数体仍保留）。唯一喂它的 `autoUpdateSpawnedPluginVersions`（:429-443）注释写「用它判断『未推进』才不误报」，全仓不存在这项判断（`previousPlugins` 只出现在 :223 调用与 :308 声明）。另 `:174` 注释「（适配器包不随 CLI 升级）」在新设计下已不成立——跟随链现在正把适配器钉到 CLI 版本。
- R1 open: 删参数与辅助函数，改 :174 注释。
- Fix4 fixed: core/internal/cli/autoupdate.go 删掉 runAutoUpdate 的 previousPlugins 参数、唯一调用点的实参与 autoUpdateSpawnedPluginVersions，:177-179 注释改为新设计下的准确说法（needs a fresh round）
- R2 verified: 全仓 grep `previousPlugins` / `autoUpdateSpawnedPluginVersions` 零残留；`runAutoUpdate` 只剩 `autoupdate.go:224` 的调用与 `:305` 的声明，签名一致（repoRoot, cliVersion, projectBefore, projectOutdated, plugins）；`:174-178` 注释改为「`started` 是唯一需要再读一次磁盘的终态：只看项目骨架是否已推进到记录版本，插件版本不参与」，与 upgrade-contract.md#auto-update-actions「完成判定只看项目骨架」一致；`go build ./...`、`go vet ./internal/cli/` 通过。

### F5 · nit · README.md:42
Evidence: 文档里仍有会把 dsh 代入不存在包名 `specrune-dsh` 的占位符：`README.md:42`「带上版本号重跑安装命令（`npx specrune-<host>@<版本> install`）」、`npm/cli/README.md:22`「`npx --yes specrune-<host>@<版本> install --scope project --dir <项目根>`」与 `:29`「`npx specrune-<host>@<版本> install`」。同篇 `README.md:84` 已改用 `<npm 包>` 并写明「只有 DSH 是 `specrune-dsh-host` / `specrune-dsh`」，F2 修复后的 Go 帮助面也列真实包名，只剩这几处文档没跟上。另 `npm/cli/README.md:27` 的注释「（经 npx 重装安装器）」描述不准：npx 是取来安装器运行 `install` 重装宿主插件，安装器本身不落盘。属 F2 同类（review 技能清单「同层一致」）；prd.md R6.1 自己写的就是 `specrune-<host>` 措辞，故只记 nit。
- R2 open: `README.md:42`、`npm/cli/README.md:22`、`:29` 统一成 `<npm 包>`（或补一句「dsh 的包是 specrune-dsh-host」）；`npm/cli/README.md:27` 改为「经 npx 取安装器重装宿主插件」。
- Fix1 fixed: `README.md:42`、`npm/cli/README.md:22`、`:29` 的 `specrune-<host>` 占位改为 `<npm 包>`（`<npm 包>` 的记法两篇 README 都已在使用，dsh 例外在 `README.md:84` 与 `npm/cli/README.md` 的包清单里写明）；`npm/cli/README.md:22`、`:26` 的「刷新宿主文件 / 经 npx 重装安装器」改为「重装宿主插件 / 经 npx 取安装器重装」。纯文档措辞，不改行为。(needs a fresh round)
- R3 reopened: R2 open 的字面要求都已落地：`README.md:42`「只想重装一个宿主，就带上版本号重跑安装命令（`npx <npm 包>@<版本> install`）」；`npm/cli/README.md:22`「（`npx --yes <npm 包>@<版本> install --scope project --dir <项目根>`）重装宿主插件」、`:29`「再对每个宿主跑 `npx <npm 包>@<版本> install`」；`:26`（R2 记作 :27）的注释已是「（经 npx 取安装器重装）」。`README.md`、`npm/cli/README.md` 与 `plugins/{claude,codex,dsh,dsh/panel,opencode,pi}/README.md` 里 `specrune-<` 只剩 `README.md:41`（`specrune-<os>-<arch>`，平台二进制包）和 `:86`（`specrune-<adapter>`，命令名），都不在 npx 包名位。但 Fix1 说的「`<npm 包>` 的记法两篇 README 都已在使用，dsh 例外在 … `npm/cli/README.md` 的包清单里写明」不成立：`<npm 包>` 在 `npm/cli/README.md` 只出现在 `:22`、`:29`，全页没有定义，也没有任何安装器包名（`specrune-dsh-host`、`specrune-opencode` 都是 0 命中）；页面唯一的包清单 `:10-11` 列的是平台二进制包（`specrune-linux-x64` 等），而 `README.md:86` 明说这类不是安装器。`README.md` 则是 `:42` 先用、`:84` 才定义（「npm 包」列在 `:76-82`）。另外，F5 旧证据判定「经 npx 重装安装器」不准的那条理由，同样适用于没改的 `README.md:28`「再经 npx 把已装的宿主安装器升到同一版本」：安装器已经不常驻，被升级的是宿主插件。
- R3 deferred: nit，不阻塞 green。推迟理由：三处都是单句措辞，不影响行为与验收，主会话提交前顺手改掉即可闭合。建议改法：(a) `npm/cli/README.md:22` 的 `<npm 包>` 首次出现处补「安装器包名：`specrune-opencode` / `specrune-pi` / `specrune-claude` / `specrune-codex`，DSH 是 `specrune-dsh-host`」（与 `core/internal/cli/npm.go:177` 提示用的 `pluginPackageNames()` 同一份清单）；(b) `README.md:42` 的 `<npm 包>` 后加「见下文宿主能力表的『npm 包』列」；(c) `README.md:28` 改成「再经 npx 把已装的宿主插件升到同一版本」。可选的精度补充：两篇 README 写「每个已装的宿主」，实现只处理记录版本落后的宿主（`core/internal/cli/npm.go:188` `if !needsUpgrade(plugin.from, target) { continue }`，与 prd 验收项「每个落后的宿主」一致），加「落后的」三字更准，不加也不误导。

## Rounds

### Round 1 — 2026-12-07
Diff: 工作树 vs master（分支 feat/npx-installer-no-global，未提交；50 个已跟踪改动 + 新增 core/internal/cli/plugin_packages.go、plugin_packages_test.go，删除 npm/cli/test/upgrade.test.mjs）
Reviewer: specrune-check（acp_delegate 派发的 reviewer 子代理，只读；runId del_mxcpeh1t_c8u8）
Candidate: green
Verdict: 待定（F1–F4 处置后需一轮新鲜检查）
New: F1, F2, F3, F4
Verified:
- 安全/信任边界：Go 侧 `installedAutoUpdatePlugins`（autoupdate.go:268-297）先用 `adapterNamePattern`（:54）过滤文件名，再查 `pluginPackages`（plugin_packages.go:16-22，五项闭合表）；名单外 `pkg==""` → 两条路径都只打印/记状态，不进命令（npm.go:180-183、autoupdate.go:346-352）。`npxInstallArgs` 只拼包名表里的值 + `target`（来自 `npm view` 校验过的版本或 CLI 自身版本）；状态文件里的 `version` 只用于显示，从不进命令行。DSH 面板 `runInstaller` 的包名查 `HOST_PKG[host]`，`host` 先过 `HOSTS[host]`/`manageable` 校验，版本经 `specrune version` 正则提取，无 shell 拼接（argv 数组）。白名单 ↔ `plugins/*/package.json` 有 `TestPluginPackagesMatchPluginManifests`。
- Windows 引号与路径：`execCmdContext` → `cmd /d /s /c "…"`，`windowsCommandLine` 对 path/args 逐个 `quoteWindowsArg`（含空格/引号才包，`"`→`""`），`SysProcAttr.CmdLine` 走 UTF-16，中文路径无代码页问题；`TestAutoUpdateCommandLineQuotesWindowsArguments` 覆盖。同步路径 `runAutoUpdateCommandSync`（npm.go:238-259）透传 stdout/stderr、`ExitError` → 退出码、ctx 超时 → error。
- 超时与失败语义：前台每宿主 `npmInstallTimeout = 300s`（npm.go:28，`upgradeDeps.pluginInstallTimeout` 可注入）；detached 跟随链无超时；找不到 npx：`upgrade` 逐宿主 stderr「! <包>: 找不到 npx（需要 Node.js）；手动执行: npx --yes <包>@<版本> install …」+ 汇总 error，跟随链写 `skipped[].command`；`--check` 全程不定位 npx、不装（`TestUpgradeNpmChannelCheckOnlyReportsAndRunsNothing`）；`upgrade` 子命令在五个安装器里按未知命令退出 2（各 install.test.mjs 均有用例），入口导出不含 `upgrade`（plugin-exports.test.mjs:18）。
- 死代码：`refreshing` / `UPGRADE_HANDOFF_ENV` / `targetsForUpgradeScope` / 旧安装器定位函数全仓零残留；`launcher.js:207-208` 仍用 `isNpxRun` + `ensureGlobalPackage`（CLI 启动器契约，未误删）。
- 规范 ↔ 实现：`upgrade-contract.md#installer-self-update`（命令形态、`--yes` 必带、旗标在位置参数前、子进程 `SPECRUNE_AUTO_UPDATE=0`、npx 查找顺序 PATH→exe 同级→同级 bin/、Windows .cmd 限制、未知 adapter 文案、退出 2、无交接环境变量）、`npm-distribution.md`、`platform-registry.md`、`dsh-panel-state.md`（status 60s / install,uninstall 300s、无 CLI 时整体报错）、`cli-contract.md`（环境变量表删掉 `SPECRUNE_INSTALLER_UPGRADE_HANDOFF`）逐条对上。例外见 F1。
- 测试清单：`Taskfile.yml` npm:test / plugins:test 列出的文件全部存在，现存测试文件全部在列。
- 文档旧口径：README.md、npm/cli/README.md、五个 plugins/*/README.md 均已是 npx 首选、全局安装作等价做法；`specrune-<host> upgrade` 仅作为禁用串出现在测试里。例外见 F2。
Notes:
- dsh 收到 `install --scope project` 会被安装器纠正为 global 并提示（plugins/dsh/src/install.mjs:118、:1191-1197），统一命令形态对 dsh 不构成回归。
- Windows 前台超时的实际上界 = 300s + `npxWaitGrace`（10s，npm.go:31）：stdout/stderr 是管道时 cmd.exe 被杀后孙进程仍握着管道，Run 最多再等 10s；是控制台句柄时立即返回。有界，可接受。
- `quoteWindowsArg`（master 同款）只对含空白/引号的值加引号：仓库根含 `&` 且无空格（如 `C:\dev\a&b`）会被 cmd 截断。既有行为，非本 diff 引入。
- 偏差①②③评估：① 正则改为 npx 形态，副本逐字节一致；残余风险是 `auto-update.json` 可被 `git add -f` 植入任意 `specrune-<x>@<版本>`（master 正则同样不封包名，文件被 `.specrune/.gitignore:34` 忽略，展示前滤控制字符），风险等级不变，可选把五个包名写死进正则。② `ctx.selfCommand` 只在 `isNpxRun` 时返回 npx 形态，所有提示点（重跑钉版本、事后提示不钉、跨 scope 卸载、迁移提示）都有用例。③ `init --help` 与 `help_contract_test.go:133-163` 一致。

### Round 2 — 2026-12-07
Diff: 工作树 vs master（分支 feat/npx-installer-no-global，未提交；`git diff master --shortstat` = 53 files, +1404/−1895：52 个已跟踪改动 + 新增 core/internal/cli/plugin_packages.go、plugin_packages_test.go，删除 npm/cli/test/upgrade.test.mjs）。Round 1 之后变动 14 个文件：.specrune/spec/codex-host.md、core/internal/cli/{plugin_packages.go, plugin_packages_test.go, npm.go, misc.go, init_preview.go, cli.go, skills.go, autoupdate.go, upgrade_installchannel_test.go, init_test.go, init_preview_test.go}、plugins/dsh/panel/test/hosts.test.mjs，以及派发清单未列的 plugins/dsh/panel/lib/index.js（mtime 12:18:01，已对其最终 diff 逐行复核）；其余文件 mtime 均早于 Round 1，按 Round 1 的 Verified/Notes 抽查。
Reviewer: specrune-check（acp_delegate 派发的 reviewer 子代理，只读）
Candidate: green
New: F5（nit）
Verified:
- F1–F4：逐条对着当前工作树确认修好，无修偏/修漏/新引入问题（各条下的 `R2 verified`）。
- 安全/信任边界（复核）：`npxInstallCommand`（plugin_packages.go:53）只收白名单里的 pkg，`TestPluginPackageNameOnlyAdmitsKnownAdapters` 证伪 ""、"evil"、"opencode "、"OpenCode"、"dsh-host"、"specrune-pi"、".."、"opencode/../pi"、"pi\x00"；面板 POST 路由 `HOSTS[host]` 为空 → 400「未知宿主」、`!manageable` → 400（index.js:1507-1510）后才进 `runInstaller`，argv 数组、无 shell 拼接；`pinInstaller` 的版本只用于 `@<版本>`，来自 `specrune version` 的 semver 正则或面板包自身版本。
- 规范 ↔ 实现：upgrade-contract.md:67-69 的表（npm 渠道每宿主 300 s / 跟随链 detached 无超时 / 面板 status 60 s、install·uninstall 300 s）与 `npm.go:28` `npmInstallTimeout = 300s`、`index.js:690-691` `STATUS_TIMEOUT_MS = 60_000` / `INSTALLER_TIMEOUT_MS = 300_000` 一致；dsh-panel-state.md:98-99 同；autoupdate.go:174-178 注释与 #auto-update-actions 一致；`specrune specs --check` 通过（Windows，无悬空引用/孤儿规范）。
- 帮助口径与排版：root help（cli.go:226-228、:237）、`skills --help` Windows 示例（skills.go:269-273）、`init --help`（misc.go:279-298）、README.md:84-123、五个 plugins/*/README.md 均为 npx 首选、全局安装只作等价做法；Go 帮助与运行时提示里残留的 `npm i -g` 只针对 CLI 本体（misc.go:57）或安装器的等价做法（misc.go:293）。多行帮助续行逐行量过显示宽度：cli.go:223-230 续行统一缩进 27 空格（最宽一行 95 列，同文件既有行已有 96 列，无宽度契约）、misc.go 换行宽 ≤82、skills.go 示例块 2 空格缩进，无错位。
- 测试（WSL 干净 PATH）：面板 `node --test plugins/dsh/panel/test/*.test.mjs` → 107 条 / 107 通过 / 0 失败（714 ms）；JS 全量 `node --test npm/cli/test/*.test.mjs plugins/*/test/*.test.mjs` → 421 条：418 通过 / 0 失败 / 3 跳过（跳过均环境性且既有：无 DSH app.asar、bin/specrune 未构建）。
- 测试（Windows 原生 go1.27.4）：`go test ./internal/cli/ -run 'TestPluginPackages|TestInitHelp|TestInit|TestUpgradeNpmChannel|TestAutoUpdate|TestHelp|TestRootHelp|TestFlagHelpParity|TestRenderInitFacts' -count=1` → `ok specrune/internal/cli 24.279s`，顶层 144 PASS / 0 FAIL，含 Windows 引号用例 `TestAutoUpdateCommandLineQuotesWindowsArguments`；派发 pattern 匹配不到的 `TestPluginPackageNameOnlyAdmitsKnownAdapters`、`TestNpxInstallCommandShape` 单独跑 → PASS。`go build ./...` exit 0；`go vet ./internal/cli/` 无输出。
- 间歇性「Access is denied」本轮未遇到。
Notes:
- `specrune context compile --role check` 在 WSL 里失败（找不到 specrune-linux-x64 包），改经 powershell.exe 调 Windows CLI 成功；注入 4/6 条规范（cli-contract.md、testing-guidelines.md 因总预算 128917/131072 字节未注入，按需从磁盘读）。
- `init --help` 的「（已全局安装时的等价做法：npm i -g specrune-<包> && specrune-<host> install，…）」措辞略别扭（已全局安装就不会再 `npm i -g`），但立场与 README「想把安装器常驻时」一致，未记 finding。
- `init_preview.go:200` 在 prd.md「不动」清单里，修复轮为去掉 `<host>` 占位改了它；语义不变，有 `init_preview_test.go:165` 锚点。
- 未验证：完整 `go test ./...`（派发禁止）、golangci-lint / `task lint`、面板 `npx.cmd` 路径在真 Windows DSH 里的端到端（代码注释已注明无覆盖）。
- 评审前后 diff 哈希 `{ git diff master; git ls-files --others --exclude-standard; } | sha256sum` 前 16 位 = `4efdfcf970fc5677`、`git status --short` 条数 56 均一致；本轮只写了本文件。

### Round 3 — 2026-12-07
Diff: 工作树 vs master（分支 feat/npx-installer-no-global，未提交，HEAD = master = d83b5464；`git diff master --stat` = 53 files, +1404/−1895，与 Round 2 相同）。Round 2 之后只变了 `README.md`、`npm/cli/README.md`（mtime 12:46）与本文件；其余改动文件的 mtime 都不晚于 12:18:01；`git diff --check master -- README.md npm/cli/README.md` 无告警。基线哈希（派发的原命令，pwsh 7.6.10 执行；评审开始 12:50 与写台账前 13:08 各算一次）= `0b3c2068fcfda9343ae7bc8aa88c84101b94fe4fc5eca59675db7fc6dde97cee`，前 16 位 `0b3c2068fcfda934`，与期望一致；另用 Windows git 的原始字节管道和 WSL Linux git 2.56.1 各复算一次，同值。续跑后（13:20）同一条命令变成 `3552d282680487e0…`，`git status --short` 由 56 条变 57 条：差的是 13:08:48 才新建、与本任务无关的另一任务目录 `.specrune/tasks/12-07-pi-installer-drop-settings/`（5 个未跟踪文件：check.jsonl、design.md、implement.jsonl、prd.md、task.json，主会话还在写）。在 `git ls-files --others` 上加 `':!.specrune/tasks/12-07-pi-installer-drop-settings'` 排除后，哈希回到 `0b3c2068fcfda934…`；12:47 之后没有任何已跟踪文件被改动，两篇 README 的 diff 哈希前后不变（`README.md` = `72dc9f985105e0c0…`，`npm/cli/README.md` = `38a83b959317dde9…`）。结论：本任务范围内没有未申报的改动。
Reviewer: specrune-check（acp_delegate 派发的 reviewer 子代理，只读）
Candidate: green
Verdict: green（主会话确认于 2026-12-07 13:40：本轮为全新派发的检查、只写了 review.md、无新 blocker/major；F1–F4 为 verified，F5 是 nit、评审者已带理由 deferred，属终态。中途被 ACP 代理故障打断一次，续跑前后基线哈希一致，不算两轮。）
New: 无新发现。F5 的同类残余记在 F5 小节下（`R3 reopened` → `R3 deferred`），不另开编号。
Verified:
- F5：见 F5 小节的 R3 两行。Candidate 取 green 的依据：F1–F4 对应的文件自 Round 2 起没有再变，状态仍为 verified；F5 是 nit 且已 deferred，不构成阻塞。
- 实现对照（`README.md:28`、`:42`，`npm/cli/README.md:22`、`:26`、`:29`）：npm 渠道确为 `npm view` 查最新 → 不是最新就 `npm install -g` 装 CLI 的 latest → 对当前项目 `.specrune/.state/plugins/<adapter>.json` 里名单内、记录版本落后的每个宿主，前台同步跑 `npx --yes <包名>` + `@` + `<CLI 版本>` + `install --scope project --dir <项目根>`（`core/internal/cli/npm.go:145`、`:159`、`:164`、`:188`、`:213`；参数拼装在 `core/internal/cli/plugin_packages.go:47-49`，白名单在 `:19-26`，dsh → `specrune-dsh-host`）；`--check` 只报告（`npm.go:196-200`）。安装器没有 `upgrade`：`npm/cli/lib/installer-core.mjs` 全文 `upgrade` 0 命中，`:977-978` 只接受 `install` / `uninstall` / `status`，其余走 `failUsage`（`:767-769`，UsageError）。安装器不把自己落 npm 全局：`:617` 注释「宿主安装器不落全局…每次经 npx <包名> 现取」，`:788-792` 的 `hintNpxFollowUp`；`ensureGlobalPackage`（`:667`）在 installer-core 里没有调用点，唯一调用方是 `npm/cli/lib/launcher.js:208`，落的是共享 CLI `specrune`（`README.md:40-41` 已说明，属 prd 保留的 Q1）。五个入口导出的仍只有 install / uninstall / status / parse / main。文档与实现一致，唯一的措辞差是「每个已装的宿主」对「落后的」，见 F5。
- `specrune specs --check`（仓库根，Windows，全局垫片 CLI v0.13.0）：「规格引用校验通过：没有悬空引用，也没有未被 index 收录的孤儿规范文件。」文档示例 85 条，56 文件 / 758.1 KB / 11108 行，exit 0。
- 文档格式：两篇 README 均无 CR、无 BOM、以换行结尾；改动行的反引号成对、全角括号配平。
Notes:
- 本轮是断点续跑：中断发生在写台账之前，中断前的核实结果全部沿用，并在续跑后（13:19–13:20）复核了基线哈希、README 哈希与本文件未被改动。
- 范围外的同类占位（不记发现，供主会话取舍）：`.agents/skills/specrune-meta/references/platform-files.md:7`「(`npx specrune-<host> install`)」，连同两份逐字节相同的跟踪副本 `core/internal/specrune/assets/skills/specrune-meta/references/platform-files.md:7`、`plugins/claude/skills/specrune-meta/references/platform-files.md:7`；对 dsh 会读成不存在的 `specrune-dsh`。prd.md:71 把它列在「不动…已是 npx 口径」里，性质与本轮 F5 相同；Round 2 的修复轮对同样在「不动」清单里的 `init_preview.go:200` 动过，先例一致。规范里的通用记法（`.specrune/spec/npm/npm-distribution.md:9`、`:207`，`.specrune/spec/guides/platform-registry.md:42-43`）在 `.specrune/spec/upgrade-contract.md:97` 有「不按 `specrune-<adapter>` 推导（dsh 对不上）」的兜底，未记发现。
- 文档「每个已装的宿主」与规范 `upgrade-contract.md`「每个宿主」的措辞一致，比实现（只跑落后的）宽；实现与 prd 验收项一致，属文档精度问题，见 F5。
- 环境观察（与本 diff 无关，未处置）：会话开始时注入的「SpecRune 自动升级已启动（CLI v0.13.0）」是 08:29 那一链的旧状态（`.specrune/.state/auto-update.json` mtime 08:29:01，`.specrune/.version` 仍是 v0.12.1），不是新的一轮；但那条链的进程还挂着：`specrune.exe update --yes`（pid 16000，08:29:01 启动，路径在 npm 全局包的 `node_modules\specrune\node_modules\specrune-windows-x64\bin\` 下，即已发布的 v0.13.0，不是本工作树的构建）在持续往被忽略的 `.specrune/.state/auto-update.log` 追加 `ESC[J` 重绘帧（13:20 时已过 8.5 MB，约 180 B/s）。它没有改动任何已跟踪文件；按约束我没有结束它，建议主会话或用户确认后处理。
- 读取受限说明：本会话的代理会把「字母或数字紧挨 at 符号」的记号打码，`README.md:42` 的示例命令读出来时包名与版本粘连失真；已用 `grep -cF` 逐字核实原文是 `npx --yes specrune-opencode` + at + `<版本> install --scope project --dir <项目根>`（1 命中，失真形式 0 命中）。
- 未验证：`go test`（派发禁止）、`specrune context compile --role check`（派发只允许 `specs --check`，prd.md 改为直接读盘）、lint。
- 主会话提交前的收口（Verdict 之后，纯文档，无行为变化）：按 F5 `R3 deferred` 的建议改了 `README.md:28`（「宿主安装器」→「宿主插件」）、`README.md:42`（补「版本落后的」「见下文五宿主能力矩阵的「npm 包」列」）、`npm/cli/README.md:22`（首次出现处列出四个安装器包名并写明 DSH 是 `specrune-dsh-host`）；并把 Notes 里范围外的同类占位 `.agents/skills/specrune-meta/references/platform-files.md:6-10` 连同两份逐字节相同的副本（`core/internal/specrune/assets/…`、`plugins/claude/skills/…`）一起改成 `npx <plugin-package> install` 记法并写明 DSH 包名（三份 SHA1 仍同为 `84D9813BDDA8…`）。F5 至此闭合；验证结果见下一行。
- 提交前验证（主会话，在 detached worktree 检出工作提交 `770a0028`）：`go build ./...`、`go vet ./...`、`gofmt -l` 干净；`go test ./internal/cli/ -run 'Help|Init|Upgrade|AutoUpdate|Npm|Plugin|Install'` ok；`TestSpecCheckGate` ok；`specrune specs --check` 通过；npm 8 个测试文件 161 / 160 过 / 0 败 / 1 跳过；五个插件安装器测试全过（opencode 40、pi 48、claude 46、codex 51、dsh 109 含 3 条既有跳过）；DSH 面板六个文件（WSL 干净 PATH）107 / 107。全量门禁（`go fix -diff`、`golangci-lint`、`go test ./... -count=1` 全过、`task npm:test`、build）在同一份代码上跑过。实机端到端见 prd.md 的「验收证据」。未实机验证：真 DSH 里的面板（本机未装 DSH）。
- 提交范围说明：提交时同一工作树里还有另一会话（任务 12-07-pi-installer-drop-settings）的未提交改动，混在 `plugins/pi/README.md`、`plugins/pi/src/install.mjs`、`plugins/pi/test/install.test.mjs`、`.specrune/spec/guides/platform-registry.md` 与三份 `platform-files.md` 里。工作提交只收本任务的 hunk（按 `git diff -U0` 逐块挑选，混合块按内容拆开），对方的内容原样留在工作树，不在本提交里。提交里的三份 `platform-files.md` 即 `84D9813BDDA8…`；工作树里那七个文件此后含对方的后续改动，不属本任务。
