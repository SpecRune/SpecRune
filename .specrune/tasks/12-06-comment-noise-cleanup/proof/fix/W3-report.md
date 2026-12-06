# W3 报告：与代码对不上的注释（追加范围）

范围：W3.txt 列出的 20 个文件（全部是 `core/internal/cli/` 下的 Go 测试）。19 条清单逐条处置如下；只删不改，未改任何代码、测试名、规范或 Markdown。行号为当前工作区行号。

| # | 文件 | 注释声称 | 代码实际 | 处置 |
|---|---|---|---|---|
| 1 | `core/internal/cli/json_style_test.go` | `jsonCheckpoints` 覆盖 51 处 `boolFlag("json")`：44 gate + 7 read；「context.go：5 处 gate + 1 处 read」；「tracker.go：init/link 各一处 read + 一处 gate，push/pull 各一处 gate」 | 表实数 50 = 44 gate + 6 read（`TestJSONCheckpointTableMatchesSource` 与源码双向比对锁死）。context 组 9 条：context.go 6 gate + 1 read，外加 doctor.go 的 `cmdDoctor#1`、skills.go 的 `cmdSkills#1` 两个 gate。tracker 组 8 条：`trackerInit#1` read、`trackerLink#1` 是 **gate**，`trackerPush#1` / `trackerPull#1` / `trackerLinkPR#1` 都是 gate，`trackerComment#1` read | 删「51 处 」（:83）、「加 7 处 read（非出口读法）。」（:84）、「5 处 gate + 」（:190）、「/link 各」（:307）。保留 :308「push/pull 各一处 gate。全部读 token 走 env、走假 GitHub 服务器。」——push/pull 确为 gate；读 token 走 `initTrackerTestProject` 的 `t.Setenv("TRACKER_TEST_TOKEN", …)`，GitHub 为 httptest 假服务器，属实 |
| 2 | `core/internal/cli/import_flow_test.go` | TestImportRestore：恢复会移除 import 补建的 `.gitattributes`、`.developer`。TestImportLegacyMigration：「平台 settings 不再由 CLI 改写（平台适配归插件）」 | import 已不建 `.gitattributes`（`TestImportFullFlow` 断言之，`scaffold.go` 无此文件），恢复只移除 `.developer` 等。legacy 导入路径仍调 `specrune.LegacyCleanup` → `pruneLegacyClaudeSettings`，会改写 `.claude/settings.json`（`core/internal/specrune/legacycleanup.go`） | TestImportRestore 删「.gitattributes、」（:318）。TestImportLegacyMigration 整行删那句（原 :532）。后者列入「疑似代码缺陷」 |
| 3 | `core/internal/cli/help_test.go` | 「task / session / mem / snapshot 四组」；「session.go 至今没有子命令清单」；`newHelpApp`「不触守护进程，Cwd 用临时目录仅为满足字段非零」 | 表 5 组（含 skills → `skillsSubcommands`）；`session.go` 已有 `sessionSubcommandNames`；守护进程 RPC 已退役（`context.go` 的 `req:architecture#daemon-rpc-retired`）；Cwd 给临时目录是有意的——`cli.go` 用 `FindRepoRoot(a.Cwd)`，同文件 :262-263、:335 都说无 `.specrune` 的临时目录是为了让漏掉的短路撞上 requireRepo | 删「四组」（:61）、「至今」（:63，同一注释块的残留，清单未列）；`newHelpApp` doc 删行尾「、」（:101）并整行删「不触守护进程，Cwd 用临时目录仅为满足字段非零。」（原 :102） |
| 4 | `core/internal/cli/init_preview_test.go` | 挂在 `seedTrackerSection`（:497）上的两行：「一屏确认过的追踪值不能走高『追加新段』那条路……『回车接受』在任何已配 online 的项目上都是必败的重初始化」 | 描述的是 `resolveTrackerInit` 当年的 bug 成因（`tracker_mode.go` 有同义说明），与夹具函数无关 | 两行都是挂错位置的 doc → 从错位删（b 类，不挪动） |
| 5 | `core/internal/cli/lifecycle_test.go` | :442「提示不改变版本戳语义：冲突场景仍推进（req:prd 的 Out of Scope）」 | 指向本任务 prd 的 Out of Scope 节，是真实的需求引用，不是对代码的假描述 | 保留（f）；且 `req:` 行受保护 |
| 6 | `core/internal/cli/task_decompose_test.go` | `createChildFor` doc：「所以调用方必须先有那个父任务。返回空串表示失败（已 t.Fatal）」 | 函数体（:527 起）自己 `ResolveTaskDir` 判父任务不存在后调 `task create --parent` 补建；失败走 `t.Fatalf`，正常返回 `DatePrefix() + "-" + slug`，没有返回空串的路径 | 删「——所以调用方必须先」（:526），整行删「有那个父任务。返回空串表示失败（已 t.Fatal）。」（原 :527） |
| 7 | `core/internal/cli/cli_input_surface_test.go` | :64 引「cli.go:328」为参数切分的判定位置 | 判定 `if !strings.HasPrefix(arg, "-") \|\| arg == "-"` 在 `cli.go:383`；:328 现为帮助文本 | 只改数字 328 → 383（e 类），已核对 :383 内容 |
| 8 | `core/internal/cli/dispatch_test.go` | :286「同 :94」 | 被引的「Rel 原生分隔符 vs ToSlash 归一」断言注释在 :100 | 只改数字 94 → 100（e 类）。:37「直调 cmdDispatch 传的是去掉命令名的 rest」作为约定陈述为真，保留；:56 的实际参数偏离列入「疑似代码缺陷」 |
| 9 | `core/internal/cli/hookserve_test.go` | :19「TS 宿主调用链另由 piplatform/ocplatform 的 E2E 覆盖」；:302-306 五行 doc 讲「TestHookServeBudgetServesSlowContext 钉住超 200ms 的上下文构建仍被送达」 | `piplatform` / `ocplatform` 目录不存在；现为 `plugins/{claude,codex,dsh,opencode,pi}/test`，都不测 hook-serve（真正的 E2E `TestInjectionBridgeParityE2E` 被 `t.Skip`）。被挂的函数是 `TestHookServeSessionContextRecordsSnapshot`，真测试在 :348 且无 doc | 删「TS 宿主调用链另由 piplatform/ocplatform 的 E2E 覆盖。」（:19）；五行挂错位置的 doc 从错位删（b 类，不挪到 :348） |
| 10 | `core/internal/cli/prompt_test.go` | 文件头：「选项解析（ParseChoice）随组件统一移入 internal/ui/select_test.go；真实终端读入不在这里测（需要真 TTY，见 init_test.go 顶部注释）」 | `core/internal/ui/` 没有 `select_test.go`，`ParseChoice` 全仓无测试；`init_test.go` 顶部没有任何 TTY 约定段 | 删「选项解析（ParseChoice）随组件统一移入」、「internal/ui/select_test.go；」、「（需要真 TTY，见」、「init_test.go 顶部注释）」（:22-24）。括号跨两行无法闭合，故整段删。保留「真实终端读入不在这里测；chooseOption 在非交互 stdin 上的空返回是『安全兜底』契约的一部分」（`TestChooseOptionNonInteractiveReturnsEmpty` 属实）。`style_test.go:7-8` 的同类引用见「拿不准」 |
| 11 | `core/internal/cli/task_canceled_test.go` | :175「当前实现缺值静默写入空串、K=V 键名原样落盘，两者都还打印『✓ 成功』」 | set-meta 现在对缺值 / 空值 / 纯空白值 / 含 `=` 的键名一律 `usagef`（UsageError，退出码 2）且不落盘；`TestSetMetaRejectsAmbiguousForms` 等全过 | 删「当前实现缺值静默写入空串、K=V 键名原样落盘，」（:175），整行删「两者都还打印『✓ 成功』。」（c 类残留）。:174「两条误用」保留：表里 6 种形态按「缺值」「K=V」两族归类说得通 |
| 12 | `core/internal/cli/pi_extension_bridge_test.go` | :13「TS 侧没有测试设施」；:156-159「于是 Pi 的稳定段与易变段至今每轮静默超时……800ms 档当时只落到了 OpenCode」 | `plugins/*/test` 都有 node:test（pi 的两个文件只测打包与安装，不测扩展行为）。Pi 现在每次调用 spawn `specrune hook-serve` 走共享 stdio 桥，`hookServeBudgets["session.context"]` 是 800ms | :13 删「TS 侧没有测试设施，」。:156-159 **未动**：:157、:158 都带 `req:`，P3 逐字保护，见「拿不准」 |
| 13 | `core/internal/cli/tracker_test.go` | master:442「URL 是 o/other 而 config 是 o/r —— 应拒绝，不写 meta」 | 该注释已在本分支提交 `fa0edeb9`（U23）删除，当前 `TestTrackerLinkRejectsMismatchedRepo`（:430）无此注释 | 无需处理；「不写 meta」至今没有断言，列入「不是注释问题」 |
| 14 | `core/internal/cli/repo_flag_resolution_test.go` | :77-78「platforms 只报运行时探测到的宿主，不再需要仓库根，也不再列安装器」 | `platforms.go` 的 `cmdPlatforms` 无 requireRepo / FindRepoRoot，只 `DetectPlatform` 后打印，属实 | 保留（f）。该测试没有任何断言，列入「不是注释问题」 |
| 15 | `core/internal/cli/session_log_test.go` | 「12 个 journal 文件时，字典序会把 journal-10 排到 journal-2 前面，输出看起来『有 12 条』，但顺序是错的」 | 夹具写的是 12 条 `.specrune/sessions/*.md` 记录；读侧 `collectTimeline`（`core/internal/specrune/timeline.go`）按 created 时间稳定排序、ID 只做同刻 tie-break，没有按文件名字典序这回事 | 删那两行及其上方空注释行（原 :92-94）。保留 :91「轮转排序的 CLI 面回归」——与测试名一致 |
| 16 | `core/internal/cli/upgrade_test.go` | `upgradeFixture`：「/download/<资产> 返回资产内容，/download/checksums.txt 返回校验清单」 | 夹具路由是 `GET /assets/<资产>` 和 `GET /assets/checksums.txt` | 删 :121 行尾「，」，整行删那句（原 :122） |
| 17 | `core/internal/cli/tracker_cred_test.go` | 「fakeCredExec 伪造外部命令……」紧贴 `type credCall`；:159「API base 带 /api/v3 时，向 gh 要令牌的 host 要去掉 api. 前缀后的站点 host」 | 函数 `fakeCredExec` 在 6 行之下；该用例的 BaseURL 是 `https://ghe.example.com/api/v3`（没有 api. 前缀），断言的是 `gh:ghe.example.com` 即丢路径。剥 api. 前缀由 `TestCredentialHost`（:226）表覆盖 | 前者挂错位置 → 从错位删（b 类）。后者整行删：删半截读不通 |
| 18 | `core/internal/cli/help_flags_test.go` | :79 一行挤了两条 `//` | 格式问题，内容属实 | 不动（g 类） |
| 19 | `core/internal/cli/skills_test.go` | :429「用法错误的退出码是 2，环境/执行错误是 1」 | `skills.go` 里全部 `usagef` → 2，其余 `return err` → 1；测试断言 2/2/2/1 通过 | 保留（f）；未发现代码偏离 |

## 疑似代码缺陷

注释描述的是合理意图而代码没做到的，按要求删了注释、没动代码：

1. **`core/internal/cli/dispatch_test.go:56`** — `app.cmdDispatch([]string{"dispatch", "x"})`。:37 的约定是传去掉命令名的 rest，这里却带了命令名：slug 实际是 `"dispatch"`，`"x"` 是被 `parseArgs` 忽略的多余位置参数。测试仍通过，只因「无活跃任务」的检查排在 slug 校验之后。判断：测试侧错，应为 `[]string{"x"}`。
2. **`core/internal/cli/import_flow_test.go` TestImportLegacyMigration** — 被删注释声称「平台 settings 不再由 CLI 改写」。实际 legacy 导入路径（`import_flow.go` → `specrune.LegacyCleanup` → `pruneLegacyClaudeSettings`）仍改写 `.claude/settings.json`；当前版本导入路径则有断言保证 settings 不动。判断：legacy 清理是有意行为（`legacycleanup.go` 自带说明），注释错；但这个测试对 settings 没有任何断言，两种口径都没被锁住。
3. **`core/internal/cli/import_flow_test.go:324`** — `t.Fatal("恢复应移除 import 补建的 .gitattributes")` 是恒真断言：import 已不再建 `.gitattributes`。生产侧 `core/internal/specrune/importbackup.go` 的 `restoreScaffoldUndo` 与 `updater.go` 的备份快照仍列着 `.gitattributes`，无害遗留。

## 不是注释问题

- `core/internal/cli/json_style_test.go:51`「免得「33」这个数被悄悄改小」— 33 已过时（现 50），清单未列、未动；:78「33 行全是 true」是历史表述，保留。
- `core/internal/cli/import_flow_test.go:324` 恒真断言、TestImportLegacyMigration 缺 settings 断言（见上）。
- `core/internal/cli/dispatch_test.go:56` 参数与约定不符（见上）。
- `core/internal/cli/tracker_test.go` `TestTrackerLinkRejectsMismatchedRepo` 没有「不写 meta」的断言。
- `core/internal/cli/repo_flag_resolution_test.go` `TestPlatformsReportsDetectedHost` 没有任何断言。
- `core/internal/cli/help_flags_test.go:79` 两条注释挤在同一代码行。
- `core/internal/cli/init_preview_test.go:332` 错别字「眼睠睠」（应为「眼睁睁」）。
- 规范正文过时（不在范围，交主会话）：`.specrune/spec/task-lifecycle.md:93` 仍写 set-meta「当前静默写入空串再打印成功」，代码已改为用法错误；`.specrune/spec/architecture.md:100` 与 `.specrune/spec/injection-chain.md:56` 仍写 Pi 侧 session.context「至今仍在每轮静默超时」，而 Pi 现走共享桥、预算已是 800ms。
- 仓库根有未跟踪的 `-my.patch`（`plugins/dsh/panel/lib/client.js` 的补丁），非本轮产物。

## 被规范 / 文档引用

无。P4 片段命中 0，没有还原任何句子。

## 拿不准

1. **`core/internal/cli/style_test.go:7-8`** —「交互样式需要真终端，沿用 init_test.go 顶部约定不在这里测。」`init_test.go` 没有这个约定段，引用是假的。但 :7 含 `req:cli-contract#cli-self-discovery-contract`，P3 逐字保护、硬规则也禁动 `req:` 行；只删 :8 的「顶部约定」会读成「沿用 init_test.go不在这里测」。需要主会话决定：要么允许改写 :7（去掉「，沿用 init_test.go」并把 :8 改成「不在这里测。」），要么保留现状。
2. **`core/internal/cli/pi_extension_bridge_test.go:156-159`** —「至今每轮静默超时……800ms 档当时只落到了 OpenCode」已过时，但 :157、:158 都带 `req:`。且 `architecture.md:100` 写着同样的「至今仍在」——要么注释与规范一起改，要么先确认规范。
3. `core/internal/cli/task_canceled_test.go:174`「两条误用」— 表里是 6 种形态，不够精确但按两族归类不算假，保留。
4. `core/internal/cli/session_log_test.go:91`「轮转排序」— 记录模型下已无「轮转」概念，但与测试名 `NumericOrderAcrossRotation` 一致，保留。
5. `core/internal/cli/init_preview_test.go` 被删的两行描述的那个 bug（已配 online 的项目上「回车接受」必败）是否已修，本轮没有核对 `tracker_mode.go`。

## 自检结果

- `gofmt -l`（W3.txt 全部 20 个 Go 文件）：无输出。
- `go vet ./internal/cli/`：无输出。
- `node --check`：本轮无 JS / MJS / TS 文件，不适用。
- 聚焦测试（`core/` 下）全部 ok：`TestJSONCheckpointTableMatchesSource`、`TestJSONCheckpointsNeverTouchStyle`、`TestImportRestore`、`TestImportLegacyMigration`、`TestRootHelp`、`TestEveryCommandShortCircuitsHelp`、`TestContextHelpDoesNotExecute`、`TestUnknownSubcommandErrorListsAll`、`TestHelpOmitsMigrateFlag`、`TestResolveTrackerInit*`、`TestDeriveInitRewrites`、`TestHookServe*`、`TestDispatch*`、`TestParseArgs*`、`TestApplyConflictChoice`、`TestApplyMigrationChoice`、`TestChooseOptionNonInteractiveReturnsEmpty`、`TestInitPreviewGate`、`TestSetMeta*`、`TestSessionLog*`、`TestUpgrade*`、`TestResolveTrackerCredential*`、`TestNormalizeTokenSource`、`TestCredentialHost`、`TestSkillsUsageErrorsExitCode2`、`TestPlatformsReportsDetectedHost`。
- prove 最后一行：`通过（4.1s）→ deletions.log`。它另有一条与本轮无关的既有提示：`⚠ P5 镜像与源文件不同（收尾时须同步）：.pi/extensions/specrune/index.ts ↔ plugins/pi/src/extension.ts`。
