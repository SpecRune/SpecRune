# Implement — 清理代码注释里的废话，只留必须内容

> 归档说明（2026-12-06）：`proof/…` 指的脚本、清单、登记簿、日志与报告随任务过程产生，按用户裁定不入库；下文这些路径是过程记录，不是可打开的文件。

依据：`prd.md` 需求 1–7、`design.md` 判据与工具。范围以 `proof/scope.txt`（404 个文件）为准，派单以 `proof/units.md`（41 个单元）为准。

## 改动边界（开工前声明）

- 行为缺口：无。代码行为一行不变，变的只有注释文本。
- 改哪里：`proof/scope.txt` 列出的 `core/**/*.go`（含测试）、`npm/**`、`plugins/**` 的 JS / MJS / CJS / TS（含测试），以及 `Taskfile.yml`、`core/.golangci.yml`、`.github/workflows/*.yml`、`.github/actions/setup/action.yml`。
- 允许一起变的文件：两份镜像副本（`.pi/extensions/specrune/index.ts`、`.opencode/plugins/specrune.ts`，由主会话从源拷贝）、`.specrune/spec/**/*.md`（行号重锚与两处引文修正）、本任务目录。
- 不做：不改写、不新增、不挪动注释；不动代码行（含字符串、模板字面量、空白）；不动 testdata、dist、bin、embed 资产、skills、HTML / SVG / TOML、`.specrune/config.yaml`、`plugins/dsh/cordis.patch.yml`；不直接编辑镜像副本；不提交。

## 开工前检查

- [x] `specrune task current` 指向本任务；`specrune task validate` 通过。
- [x] 分支 `feat/comment-noise-cleanup` 自干净的 master 开出。
- [x] 范围与派单清单生成：`node proof/gen-units.mjs` → 404 个文件、41 个单元。
- [x] 守卫自检 `node proof/mutate.mjs`：10 个变异全部符合预期（`proof/mutation-report.md`）——该红的红（改代码 token、改字符串字面量、改模板字面量、代码区多空行 → P1；注释加字、换词 → P2；删 `req:` → P3 + P5；删被引原文 → P3），该绿的绿（删整行注释、删一句）。
- [x] 守卫对未改动的树空跑通过（0.4 s）；范围内 54 个 JS / TS 文件 `node --check` 基线零失败。
- [x] `specrune specs --check` 基线（master）：零错误、零警告；文档示例 81 条。

## 顺序清单

### 1. 分波派单（worker，每波 7 个单元）

worker 只读 `.pi/agents/specrune-implement.md`、本任务 prd / design / implement 与自己单元的文件清单，按 `design.md` §1 四步判定逐条处理，自检 `gofmt -l` + `node proof/prove.mjs --unit Uxx`。主会话每波回来逐单元重跑守卫，通过的单元一个提交 `refactor(comments): <包>`。

- [x] 第一波 U01–U07
- [x] 第二波 U08–U12
- [x] 第三波 U13–U20
- [x] 第四波 U21–U25
- [x] 第五波 U26–U28
- [x] 第六波 U29–U33、U35
- [x] 第七波 U34、U36–U40
- [x] U41（主会话）：五个 YAML + 镜像同步

实际每波 5–6 个单元并行（7 个会触发账号限流，见「限流教训」）。41 个单元各一个提交，主会话另有两个提交：代码注释里的行号指针重算、规范重锚。

### 2. 全量门禁

- [x] `node proof/prove.mjs`（不带 `--unit`）对全部改动通过，产出 `proof/deletions.log`。
- [x] `cd core && gofmt -l .` 无输出；`task pr` 通过（第二次运行 EXIT=0，日志 `%TEMP%\sr-task-pr-2.log`；第一次因规范文件体积触顶失败，见「收尾」）。

### 3. 规范重锚

- [x] 29 处行号引用逐条核对改正（`docs(spec):`）；另修正 17 处「`path/x.go` / `:N`」形式的裸行号。
- [x] 代码注释里的 35 处行号指针重算（见运行记录末尾），单独一个提交 `59aca89a`。
- [x] 两处失真引文修正：`cli-command-surface.md` parseArgs 注释原话、`ipc-protocol.md` 的 64 条上限（实际在 `LAST_PROMPT_LIMIT` 处）。
- [x] `specrune specs --check` 错误数与警告数不多于 master（两侧都是 0 / 0）。

### 4. 评审

- [x] `reviewer` 读删除日志，按判据挑不该删的；开项回修至清零，记 `review.md`（两轮：blocker 0 / major 2 / minor 7，全部关闭）。

## 运行记录

每波、每个单元的结果与返工原因按时间追加在这里。每个单元由一个 `worker` 子代理处理（指令原文见 `proof/worker-prompt.md`），主会话只做验证与提交：`node proof/prove.mjs --unit Uxx` 通过 → 看 `git diff -U0 master` → `git commit -- <单元文件>`。

### 第一波（2026-12-06，U01–U07）

| 单元 | 提交 | 改动文件 | 删除 | 备注 |
| --- | --- | --- | --- | --- |
| U01 | `28a94f24` | store.go | 4 行 | 名字翻译 doc ×2、复述分支 ×1、复述返回值 ×1 |
| U03 | `4266f751` | active.go、context.go、scaffold.go、session.go | 12 行 | 名字翻译 ×9、复述下一条语句 ×4；dispatch.go 零改动 |
| U04 | `914101c2` | config.go、sessionctx.go、specfix.go | 5 行 + 1 从句 | 从句 = UnknownDispatchPhases doc 里复述 switch case 的一句 |
| U05 | `6f38b939` | decompose.go、legacyjournal.go、ops.go、packages.go、snapshot.go、spec.go | 11 行 + 1 从句 | 从句 = DroppedEntry doc 的「是本项目最核心的差异化」自证句 |
| U06 | `75f169f9` | doctor_skills.go、importbackup.go、monorepo.go、sessionrecord.go、yaml.go | 6 行 + 1 从句 | 从句 = RawBody doc 的「，行为不变」 |
| U07 | `5d38027f` | gitignore.go、legacymigrate.go | 3 行 | 段落标签 ×2、名字翻译 ×1 |
| U02 | `f2320b73` | ablationstore.go、skillsinstall.go、spectemplates.go、updater.go | 22 行 | 名字翻译 doc 为主。前两次派单失败（第一次子代理零工具调用、谎称角色文件不存在；第二次被模型限流 429 打断、无产出），第三次完成 |

返工记录：U04、U05 各有一行「名字翻译」注释删后 gofmt 要求改 var 块里代码行的对齐空白——代码不能动，两处都已还原（`sessionctx.go:27`、`legacyjournal.go:25`）。U05 删过 `ops.go:557`，被 P4 拦下（`spec/task-decomposition.md` 引了「父子两侧各看到一次」原文），已还原。

非测试 specrune 包合计约删 41 行 + 4 处从句（该包原有 5,446 行注释）。保留率高的原因：这一包在 PR #140 之后剩下的多是带 `req:` 的约束句、实测依据和取舍，按「删掉这行读者会不会做错改动」的判据本来就该留。

限流教训：同时跑 7 个子代理 + 主会话会触发账户级 429（`HTTP 429, 1302`）。之后并发压到 ≤6，一个结束再补一个。

### 第二波（2026-12-06，U08–U12）

specrune 包的测试。测试里能删的主要是两类：未导出 helper 上只把名字翻译一遍的 doc，和紧贴断言、把断言消息再说一遍的步骤标签。

| 单元 | 提交 | 改动文件 | 删除 | 备注 |
| --- | --- | --- | --- | --- |
| U08 | `6eaa2090` | speccheck_test.go | 12 行 | 子用例里复述断言的步骤标签（「正例：…不得报」「负例：…必须报」） |
| U09 | `9048b528` | lifecycle_test.go | 20 行 + 1 从句 | 断言前的步骤标签；从句 = 「它同样进不了三向合并，所以剪掉无损失」 |
| U11 | `f8348091` | doctor_test.go、skillsinstall_test.go、spectemplates_test.go、validate_workflow_test.go | 8 行 + 1 从句 | helper 名字翻译 doc ×3、case 表分组标签 ×2；从句 = 「真值：只报 1.1/1.3/1.4」 |
| U12 | `9cb5454e` | agents_consistency / breadcrumb_content / breadcrumb_taskslot / command_pointer / compile_admission / importbackup / init_reinit / legacyjournal / session_add 的 _test.go | 28 行 + 1 从句 | 名字翻译 doc ×7、断言标签 ×21；从句 = 「这是本次修复的核心诚实性条款：」 |
| U10 | `208402a5` | ablationstore_test.go、decompose_test.go、snapshot_concurrent_test.go、speccheck_gate_test.go、specfix_test.go | 16 行 + 4 从句 | 分组标签、helper doc、旧实现叙述；从句 = 「旧实现正是这么删的：抽取把示例当真链接…」「旧的两套枚举正是这么打架的：…」（评审重点：机制描述删到什么程度） |

返工记录：U11 的 skillsinstall_test.go 第一次编辑把注释行的换行一起删了，下一行代码被接到注释尾部；子代理看 `git diff` 时自己发现并改回整行删除（守卫 P1 也会拦这种 diff）。

### 第三波（2026-12-06，U13–U20）

specrune 测试收尾 + cli 包非测试文件。

| 单元 | 提交 | 改动文件 | 删除 | 备注 |
| --- | --- | --- | --- | --- |
| U16 | `687dc1da` | cli/task.go | 1 行 + 1 行内 | `// cmdTask 分发 task 子命令。`、`bare = base[6:]` 行尾的复述 |
| U17 | `72b4120c` | cli/lifecycle.go | 21 行 | 未导出函数的名字翻译 doc ×12、断言/分支前的步骤标签；从句 = 「判定一律走 confirmAnswer：」（理由句已含同一约束） |
| U14 | `652567de` | 14 个 specrune *_test.go | 33 行 | helper 名字翻译 doc、子用例标签；从句 = 「（曾用 Sleep 隔开）」 |
| U15 | `9612a359` | 10 个 specrune *_test.go | 10 行 + 2 从句 | 断言前的步骤标签（前提留下、复述断言的半句删） |
| U13 | `a596411b` | 12 个 specrune *_test.go | 33 行 + 6 从句 | helper doc、「本次新增 / 本任务」叙述、步骤标签 |
| U18 | `c66774b6` | cli/autoupdate.go、context.go、import_flow.go、mem.go、misc.go、workflow.go | 98 行 + 10 从句 | 未导出符号的名字翻译 doc ×40+、旗标分支复述、「弃用窗口内…现在改为…」；主会话还原 1 行（autoupdate.go「先写去重状态；写不进去就放弃 spawn，避免每轮重复点火」是排序理由） |
| U19 | `b620def6` | cli/cli.go、init_preview.go、output_budget.go、taskdoc.go、tracker*.go、upgrade.go | 32 行 + 1 从句 | 未导出符号的名字翻译 doc ×32；`// parseArgs 解析参数。` 因规范引用保留 |
| U20 | `fc819519` | cli/autoupdate_unix.go、autoupdate_windows.go、hookclaude.go、hookserve.go、init_flow.go、npm.go、prompt.go、session.go | 21 行 + 3 从句 | 名字翻译 doc ×13、代码块前的段落标签；从句 = 「逐字节现行为」「（曾用 a.session(flags) 时票据查找根本不进入）」；主会话还原 2 处「纯函数，单测锚点。」（说明函数为何拆出来，是理由不是复述） |

#### 顺带发现（只记录，不在本任务修；行号指 master）

- `core/internal/specrune/ops.go:557` 注释写「两个任务都带着依赖时，只报一次」，但该分支里没有去重逻辑；`spec/task-decomposition.md` 引的也是这句话。规范、注释、代码三者口径需要对一次。
- `core/internal/specrune/decompose.go:174` 注释写的变量名是 `listItemRe`，下一行实际变量是 `orderedItemRe`（疑重构遗留）。
- `core/internal/specrune/ops.go:13` 文件头「供守护进程方法处理器…共用」——daemon RPC 已退役，前半句疑过时。
- `core/internal/specrune/workflow.go` platformMatches doc 第二句说「靠 platformMarkerLabels 映射」，映射实际发生在 ResolveEffectivePlatform。
- `core/internal/specrune/store.go:608-610` 的 else-if 分支疑似重复写入 depends_on（`:552`/`:555` 已写过），可能是代码层面的冗余。
- `.specrune/spec/core/cli-command-surface.md:117` 与 `ipc-protocol.md:236` 两处「注释原文」与代码对不上（见 prd 需求 6，重锚时一并修）。
- `core/internal/specrune/initbootstrap_test.go:400` doc 写「锁定 PRD 指向的规范文件真实存在」（PRD→磁盘），代码实际遍历磁盘条目检查 PRD 是否列出它（磁盘→PRD），且 PRD 缺该层标题时整层跳过，「每个文件」并不成立。
- `core/internal/specrune/lifecycle_test.go:548`「剪掉的每一条都必须出现在报告里」——后面的断言查的是相反方向（`got.Pruned` 不含模板集合的键），没有断言核对被剪键是否都在报告里。
- `core/internal/specrune/lifecycle_test.go:1706-1707` doc 写「擦除项 → 期望擦除后的文件指纹」，`buildEntriesForTest` 没有擦除项分支；CLI 层 `core/internal/cli/lifecycle.go:1354-1398` 的 `buildAblationEntries` 同样没有。
- `core/internal/specrune/lifecycle_test.go:1704`「复用 CLI 层的建条目逻辑」与下一行「重新实现一遍」自相矛盾。
- `core/internal/specrune/lifecycle_test.go:789` 注释说的是「模板自身的注释示例不应被当成用户段落重复追加」，断言统计的却是 `session_commit_message` 的出现次数。
- `core/internal/specrune/lifecycle_test.go:856` 注释说「重复跑同一个模板不能把注释堆成两堆」，用例只调用了一次 `MergeConfigForForce`。
- `core/internal/cli/task.go:997`、`:1001` 注释提到「上游 task.py」，仓库里没有这个文件。
- `core/internal/cli/task.go:1074` 注释引「design.md §1」，指向的是已归档任务的设计稿，不是本仓库现行文档。
- `core/internal/cli/task.go:1158-1160` `_ = filepath.Separator` 是为了留住 import 的死代码。
- `core/internal/specrune/ablationstore_test.go:366` 写「Run 覆盖 Start+Wait」，代码用的是 `cmd.Start()` + `cmd.Wait()`；`:705` 引「ablationstore.go:974-978 那条注释」，该处现在是代码、行号已漂移。
- `core/internal/specrune/decompose_test.go:247` 写「seedGraph …返回父名」，函数没有返回值。
- `core/internal/specrune/speccheck_gate_test.go:204` 引 `config.go:18`，常量实际在 `:19`；`:593` 写「不引入 json 包依赖」，本包多处已 import `encoding/json`。
- `core/internal/specrune/specfix_test.go:923` 写「22 条同层链接、7 条导航表」，`index.md` 实测 29 条、10 条。
- `core/internal/specrune/workflow_consistency_test.go:25` 注释名 `templateNames`，下一行函数是 `allTemplates`。
- `core/internal/cli/cli.go:549` `repoRoot` 的 doc 写「显式 --repo → 环境变量 → 向上找 .specrune/」三级顺序，实际是 `repoRootFrom` 的实现；规范 `core/cli-command-surface.md:159` 照抄了这段。
- `core/internal/cli/taskdoc.go:136`「默认（含 --show）：读正文」，但下一行 `name == ""` 时走的是 `taskDocStatus`。
- `core/internal/cli/tracker_pr.go:595` 与 `:618` 同一条截断规则写了两遍。
- `core/internal/cli/mem.go:193` doc 写 `printWarnings`，方法名是 `print`；`mem.go:22`「不走 IPC」的理由已随 daemon RPC 退役失效；`autoupdate.go:249`「排序让状态文件逐字节稳定」挂在 `outdatedAutoUpdatePlugins` 上，排序实际在 `installedAutoUpdatePlugins` 里。
- `core/internal/specrune/archive_branch_wording_test.go:15-16` 文件头说「只断言字符串」，但 `:172-173` 断言了 SkipBranchValidation 放行归档成功；`assets_install_test.go:21`「每个技能必须有 SKILL.md」，循环只查已存在文件；`doctor_skills_test.go:127`「12 技能」实际 11 个；`fill_tracker_test.go:121` doc 写右弯引号、夹具是 `''`；`legacycleanup_test.go:17-18`「一份非上游文件」夹具是两份。
- `core/internal/cli/json_style_test.go` `jsonCheckpoints` 的 doc 写「51 处 = 44 gate + 7 read」，表内实数 50 = 44 + 6，同文件别处又写 50；分组标签「context.go：5 处 gate + 1 处 read」实际 9 条且混入 doctor.go / skills.go；「tracker.go：init/link 各一处 read」但 `trackerLink#1` 登记为 `jsonGate`。
- `core/internal/cli/import_flow_test.go` `TestImportRestore` 断言「恢复应移除 import 补建的 .gitattributes」，而 `TestImportFullFlow` 断言 import 不再建 .gitattributes——前者恒真；`TestImportLegacyMigration`「平台 settings 不再由 CLI 改写」没有对应断言。
- `core/internal/cli/help_test.go:61` doc 写「task / session / mem / snapshot 四组」，表里 5 组（漏 skills）；`newHelpApp` doc「不触守护进程」已随 daemon RPC 退役过时，且与 `:335` 对 Cwd 临时目录的用途说法相反；`init_preview_test.go:332` 错别字「眼睠睠」；`:497-498` 两行讲的是别的函数的 bug 成因。
- `core/internal/cli/lifecycle_test.go:442`「req:prd 的 Out of Scope」不是合法的 `req:<file>#<slug>` 形态；`task_decompose_test.go:526-527` `createChildFor` doc 说「调用方必须先有父任务、失败返回空串」，函数体自己补建父任务且没有返回空串的路径。
- `core/internal/cli/mem.go:548`、`:650` 把「会话不存在」报成用法错（退出码 2），与 `skills_test.go:429`「用法错 2、环境/执行错 1」的口径冲突。
- 行号指针已漂移或路径已不存在：`core/internal/cli/cli_input_surface_test.go:64` 引 `cli.go:328`/`:324`，判定实际在 `cli.go:383`/`:379`；`dispatch_test.go:286` 引 `:94` 已不是所说的断言；`hookserve_test.go:19` 与 `core/internal/specrune/host_runtime_matrix_test.go:27-31` 写的 `piplatform/ocplatform` 目录已不存在；`prompt_test.go:23-24` 引不存在的 `core/internal/ui/select_test.go`；`prompt_test.go:25-26`、`style_test.go:7-8` 引 `init_test.go` 顶部已不存在的 TTY 约定段。
- 修复前表述残留：`task_canceled_test.go:175`「当前实现缺值静默写入空串…」；`pi_extension_bridge_test.go:13`「TS 侧没有测试设施」（各 `plugins/*/test/` 都在）、`:158`「至今每轮静默超时」。
- 断言与注释不符：`tracker_test.go:442`（master）声称「不写 meta」但无断言；`repo_flag_resolution_test.go:63-64`「不再列安装器」无断言；`session_log_test.go:93` 说 journal 文件排序，夹具写的是 `.specrune/sessions/<id>.md`；`upgrade_test.go:122` 写 `/download/…`，实际路由 `/assets/…`；`dispatch_test.go:37` 约定传 rest，`:56` 却传了含命令名的参数（slug 变成 `"dispatch"`）；`tracker_cred_test.go:159` 说去 `api.` 前缀，实际验的是丢 `/api/v3` 路径；`help_flags_test.go:80` 一行塞了两条 `//`；`hookserve_test.go:303-306` doc 挂错了函数；`tracker_cred_test.go:15-16` doc 紧挨的是类型不是函数。
- mem 包：`core/internal/mem/api_test.go:1186` `asNotFound` doc 说「errors.As 的薄封装」，实现是直接类型断言（不沿 Unwrap 链）；`api_test.go:18` 文件头说「三个对外入口」实际覆盖五个；`platform_dsh_test.go:172` doc 说有「旧版本文件」用例，实际只有坏头部一例；`platform_dsh_test.go:101` `s.Created != "…" && s.Created == ""` 前半条件恒真；`sessions.go:69`「等价于 JS 的 turns.slice」在负 start 时不等价（只因调用方非负才成立）；`context.go:13` 提到的 `ContextDefaults` / `readMemContext` 两个名字都不存在；`jsonl.go:25` 自引 `:15` 指错；`platforms.go:46`「七个适配器」实际 8 项；`parity_dump_test.go:13` 说用 `%q`，实际是自写 `quote()`；`jsonwire_test.go:14` 拼写「funcionality」；`init_preview_test.go:332` 之外又一处错别字。
- dsh 面板（行号为清理后工作区行号）：`plugins/dsh/panel/lib/client.js:6` 文件头写 `pageContent(max-width 960 居中)`，但 `.sp-pageContent` 是 `width:100%` 不限宽（模板串里「+ 居中内容列」同样过时）；`:50`「无默认仓库：跟随信号…（prd Q1）」挂在无关的 `const join = …` 上；`:981-988` 一段讲会话绑定取法的 JSDoc 后面没有函数，且与 `taskRefOfSession`、`resolveSessionTask` 的实际取法不一致（旧实现残留）；`:1669-1671` WtTree doc（refs 字典序逐条 join）与 `:1687`（按 specrune-bases.json 递归渲染多级树）口径不同；`:2486` `showPanelToast` doc 写「反色变量」，函数内是 `bg-layer-2` + `label-primary`。
- dsh 面板后端 `plugins/dsh/panel/lib/index.js`：L9「只读看板，无写路径」但下面有多条 POST；L19-20「缺 repo 一律 400」但 `REPO_FREE_ROUTES` 豁免 16 条（L990 又写「两条豁免」）；L165「init 路由按勾选拉起」但 L1287-1289 只校验平台名；L179 / L1481 提到 `dsh` 与 `manageable=false`，`HOSTS` 表里没有；L1482「安装器缺失的项带 error」实际返回 `missing: true`；L234「docs 固定四文档」实际六个；L671-672「五级顺序」实际七级来源加裸名兜底；L870-873 还在描述已删除的 merge-base 推导，`mounted` 定义后未使用；L912 / L923 / L1707-1710 写 `.specrune-base 标记文件`，实际载体是 `<git-common-dir>/specrune-bases.json`；L1243「offset 是已收到的字节数」但 `raw.slice(from)` 按 UTF-16 码元切，日志含中文前缀时可能错位（疑似 bug）；L146「探测失败落 PATH」实际返回裸名。
- dsh 插件入口：`plugins/dsh/plugin.js:139` `killTree(child);        else {` 挤在同一代码行（master 即如此，上一轮清理的残留）；`:340` `prefixPromptWithRole` 上叠着两块 JSDoc，第一块讲的是 `recordRoleForChild`；`:82` HookBridge「每轮只调一次」实际每轮调两次；`:761`「写缓存（空段删键）」实际写空串（`test/volatile-context.test.mjs:116-117` 同样说法）。`plugins/dsh/locate.js:6` 头注释的顺序表 ①–⑦ 没有 PATH 档，但 `findOnPathBinary()` 在 ② 与 ③ 之间被调，`:95` 又写「PATH 排在注入路径之前」。`plugins/dsh/src/install.mjs:284` templateFiles 的 doc 挂在 `panelTemplateFiles` 上方；`:327` 首句「解析不到…就不产出这一项」已过时；`:338`「②」应为 ④；`:296` 笔误「不进行使能目录」。`plugins/dsh/panel_follow.js:6`「原子写 + 同值跳过」实际是 `writeFileSync` 直接覆盖、跳过只在进程内生效。
- dsh 测试：`plugins/dsh/test/install.test.mjs:725-726` `fakeBinary` 的 doc 提到 `.bytes`，全文件无人读，安装器也已不复制二进制；`:68`「所有 e2e 都从隔离副本启动」有两个用例从各自的 `copyPackage` 副本启动；`:451-452`「manifest 里还没有 dsh.profile.bundles 的登记」但紧接着的种子数据里有；`:986`「只装中立目录、不登记」实际是完整安装后删 `manifest.dsh`。`test/volatile-context.test.mjs:142-144`「已存在键更新不触发淘汰」只断言了 k2，抓不住 k3 被误淘汰；`panel/test/source.test.mjs:631-632`「dsh 不进列表」是后端 `HOSTS` 表不含它所致，不是这个 filter 的功劳；同文件有 8 个 `test(` 名完全重复（整块复制粘贴）。规范 `testing-guidelines.md` 夹具一节把 `plugins/dsh/test/install.test.mjs` 的 `yamlQuotedPath` 列为范本，但该目录下没有这个名字。
- pi 插件：`plugins/pi/src/install.mjs:174` / `:231` / `:234` 指向的 Go 符号 `sameExtensionMount`、`ScrubPiSettings` 已随平台安装层删除（`plugins/pi/README.md:93` 同）；`core/internal/specrune/assets/skills/specrune-meta/references/platform-files.md:18`（及 `plugins/claude/skills/` 下的副本）写安装器会写入 `enableSkillCommands`，但 `defaultSettings()`（`install.mjs:163-169`）刻意不写，也没有任何代码再写它。

- 四插件源码：`plugins/opencode/src/plugin.ts:149-156` `findOnPathBinary` 的 doc 讲的是整条定位顺序（那是 `locateSpecRuneBinary` 的事，顺序在 `:176-186` 又复述一遍）；`:573`「每个 setup 调用一份」不成立；`:756-763` `autoUpdateNotice` 的 doc 挂在 `interface AutoUpdateFile` 上，真正的 `autoUpdateNotice` / `buildAutoUpdateNotice` 没有 doc；`:954`「判据见 INJECTION_SENTINEL 上方的注释」指错了块。`plugins/pi/src/extension.ts:846-851` `buildAutoUpdateNotice` 的 JSDoc 没挂在它上面。
- npm 安装器：`npm/cli/lib/installer-core.mjs:424-425` `resolveGlobalCli` 的 doc 说「只在安装期调用」，`:1909-1914` 的 uninstall / status 也调；`:283`「GO」大小写。`npm/stage.mjs:159-160`「安装器与四份宿主运行时都从自身包里 import 这两份副本」——实际是五个安装器，运行时也不 import（`npm/cli/lib/platforms.cjs:11`、`installer-core.mjs:75`、`stage.test.mjs:157` 同样说法，`launcher.js:199` 写的又是五个）。`npm/cli/lib/platforms.cjs:3` 与 `:12` 互相都说自己是「唯一出处」。`npm/cli/test/npx-bootstrap.test.mjs:390`「env 是 overrides.env 的同一个对象」——没有 overrides 参数。
- npm 测试：`npm/migration.test.mjs:98` 说 HOME 指到临时目录，实际没人设 HOME / USERPROFILE；`plugins/claude/test/install.test.mjs:205-206`、`plugins/codex/test/install.test.mjs:169-170` 提到 `.bytes`，全文件无人读；两处「解析不到包内二进制时回退 PATH」现在恒真（插件不再自带二进制）；`claude …:58` 引用已删的「缺 specrune 依赖」用例。
- ipc / tracker / jscompat / ui：`core/cmd/specrune/main.go:3`「CLI 与控制台都在这一个可执行文件里」——控制台 v0.4.0 已下线；`core/internal/ipc/frame_test.go:29`「接近 64 MiB」实际 1 MiB；`core/internal/ipc/methods.go:31`「兼容 add_session.py」、`:142`「与 Rust data.rs」——仓库里已无 Python / Rust；`core/internal/jscompat/jscompat_test.go:428-430` `TestISODatePrefixShort` 函数体为空；`core/internal/ui/windows.go:14` 引用不存在的 misc.go；规范 `ipc-protocol.md:347` 说 `CurrentTaskResult` 上有一句「结构固定」的注释，实际没有。

### 第四波（2026-12-06，U21–U25）

cli 包的测试。autoupdate_test.go 零改动：它的 TestX doc 都在说「钉住什么」，行内注释是夹具理由。

| 单元 | 提交 | 改动文件 | 删除 | 备注 |
| --- | --- | --- | --- | --- |
| U21 | `d1cf5ef3` | brief_output_test.go、import_flow_test.go、json_style_test.go、tracker_doc_test.go | 39 行 + 1 从句 | 断言前的步骤/场景标签 ×31、helper 名字翻译 doc ×7、装饰 banner「声明点护栏」；从句 = 「（2026-10-11 补）」；autoupdate_test.go 零改动 |
| U22 | `a61be06a` | help_test.go、lifecycle_test.go、mem_test.go、task_decompose_test.go | 30 行 | 断言前的步骤标签 ×22、helper 名字翻译 doc ×7、已删分组的说明「（daemon / repo / subagent 组已随守护进程拆除…）」 |
| U23 | `fa0edeb9` | context_compile_test.go、help_flags_test.go、hookserve_test.go、session_log_test.go、task_output_slim_test.go、task_set_status_test.go、tracker_test.go | 34 行 | 断言前的步骤标签 ×26、helper 名字翻译 doc ×8 |
| U24 | `16c91e1b` | cli_input_surface_test.go、dispatch_test.go、hookclaude_test.go、import_legacydirs_test.go、parity_test.go、prunereport_test.go、session_routing_test.go、spec_check_test.go、task_canceled_test.go、upgrade_test.go、workflow_sync_test.go | 25 行 + 4 从句 | 名字翻译 doc ×18、步骤标签 ×7；从句 = 「而那正是本次要改的行为」「平台安装层下线后」「dropped 不再逐条刷屏」「（无需额外改动）」；主会话还原 cli_input_surface_test.go 文件头的目的句「单测逐条钉住输入 → 输出的映射，避免下次重构把它们改回去而无人察觉」 |
| U25 | `f65635ac` | 17 个 cli *_test.go | 38 行 + 1 行尾 | helper 名字翻译 doc ×24、步骤标签 ×12、main_test.go 里「曾经还负责…已退休」的段落；主会话还原 2 处理由（bridge_parity_e2e_test.go `t.Parallel()` 行尾「每个子用例自带多次超时等待，串行白等」、init_test.go「启动器已经说过：不重复提示」） |

### 第五波（2026-12-06，U26–U28）

mem 包。平台适配器里成片的「X 做 Y」未导出 doc、文件内分节标题（「大小写折叠」「JSONL 流式读取」这类只有标题的 banner）是主要删除对象。

| 单元 | 提交 | 改动文件 | 删除 | 备注 |
| --- | --- | --- | --- | --- |
| U26 | `891fdff0` | api_test.go、helpers_test.go、mem.go、platform_devin.go、platform_dsh_test.go、sqlite.go | 30 行 | 名字翻译 doc ×23、断言前标签 ×6；主会话还原 platform_devin.go「回溯得到的是倒序，翻回来才是时间顺序」（手写翻转循环的理由） |
| U27 | `720bde2f` | parity_fixture_test.go、phase.go、platform_{claude,codex,dsh,grok,opencode,pi,zcode}.go、projects.go、sessions.go | 70 行 + 2 从句 | 名字翻译 doc ×60+、夹具里的平台分组标签；主会话还原 phase.go 三遍配对的步骤标题（「第一遍：slug 匹配」等，各管一段 20–30 行的循环） |
| U28 | `4db8f6fd` | casefold.go、context.go、filter.go、jsonl.go、jsonl_test.go、jsonwire_test.go、platforms.go、sqliteadapter.go、textparts.go、utf16.go | 23 行 + 2 从句 | 只有标题的分节 banner ×6、名字翻译 doc ×11；从句 = 「每个命中向两侧各扩 around 轮」「空行与首字节非 `{` 的行跳过」（复述代码，「注意空行判断要在快速拒绝之前」的理由句保留） |

### 第六波（2026-12-06，U29–U33、U35）

dsh 插件（源码 + 测试）与 pi 插件源码。面板 `client.js` 里的日期括注（「（10-19）」「（11-05 二修恢复）」）是本轮新识别的一类：注释正文保留，只摘日期。

| 单元 | 提交 | 改动文件 | 删除 | 备注 |
| --- | --- | --- | --- | --- |
| U29 | `f01dad87`，返工 `04b49ae8` | plugins/dsh/panel/lib/client.js | 11 行 + 日期从句 | 视图块标签 ×5（「任务详情」「概览 meta 单行…」「上下文：chips…」等）、向导 `chain` 下的两条事故实录、`goBack` 的行为复述；主会话还原平台区的目的句「已装检测照旧标注，避免重复装配。」 |
| U30 | `a04646ce` | plugins/dsh/panel/lib/index.js | 4 行 + 4 从句 | 签名复述（`runExe`、`runGit`、「返回 { taskRef } 或 null」）、日期叙述（「10-19 增「调研」、10-22 补「审查」」）、pump 标签 |
| U31 | `15e6e10e` | plugins/dsh 的 bin/specrune-dsh.mjs、locate.js、plugin.js、src/install.mjs | 19 行 + 从句 | 分节 banner（「二进制定位 + 熔断」「注入桥」「插件主体」「子代理派发」「/ 菜单里的三个工作流入口」「profile 受管块」）、名字翻译 doc、「正是本任务要修的现象」；locate.js 的定位顺序契约与熔断理由保留 |
| U32 | `69327269` | plugins/dsh/test/install.test.mjs | 14 行 | 断言前的步骤标签 |
| U33 | `85daca16` | plugins/dsh 的 panel/test/hosts.test.mjs、panel/test/source.test.mjs、test/goal-host-contract.test.mjs、test/wizard-chain.test.mjs | 25 行 | 断言翻译 ×22、段落标签 ×2（「buildSteps：首参类型 + 展开顺序」「源码守卫：call site…」）；另 7 个文件零改动 |
| U35 | `5b7fd672` | plugins/pi/src/install.mjs | 5 行 + 1 从句 | 名字翻译 doc ×3、参照已删版本的 banner（「混合所有权配置」「status / 输出：保持迁移前逐字一致」）；从句 = 「与迁移前逐字一致：」 |

### 第七波（2026-12-06，U34、U36–U40）

pi / opencode / claude / codex 四个插件的源码、npm 脚本与测试、ui / jscompat / tracker / ipc 四个包。worker 对 JSDoc 块、`req:` 行一条未动；「不再」改成「不」只发生在 `//` 行里当前契约仍然成立的地方。

| 单元 | 提交 | 改动文件 | 删除 | 备注 |
| --- | --- | --- | --- | --- |
| U34 | `aa3b92b5` | plugins/{pi,opencode,claude,codex} 的 bin/*.mjs、src/plugin.ts、src/extension.ts、src/install.mjs 等 9 个 | 16 行 + 17 处行内 | 入口文件头「X 的可执行入口。」「X 安装器 adapter。」、未导出 `listMarkdown` / `missingBinaryWarning` 的名字翻译句、「不再」→「不」；主会话又删 7 个只有标题的分节标签（plugin.ts「二进制定位 + 熔断」「插件入口」等，extension.ts「项目根解析」「会话标识」等）；「插件状态（每个 setup 调用一份…）」与代码不符（状态是模块级），删 |
| U36 | `84ca3e80` | npm/cli/lib/installer-core.mjs | 1 行 | 只删 `backupPathFor` 的名字翻译 doc；主会话还原两处理由：「提升布局（<root>/<pkg>）与 npm i -g 默认的嵌套布局…都认」「旧状态没有 skills 字段：按 unknown 处理」 |
| U37 | `08c2280d` | npm/stage.test.mjs、plugins/claude/test/install.test.mjs、plugins/codex/test/install.test.mjs | 2 行 + 3 从句 | 装饰 banner「--version 与 upgrade --check -----…」×2；「现在会被拒绝删除」「改为从包内」的历史词 |
| U38 | `fd093560` | npm/cli/lib/launcher.js、npm/cli/test/*.test.mjs | 15 行 + 1 从句 | launcher.js `boolFlag` doc 里逐条复述文法的从句、global-cli / npx-bootstrap 测试里的分节 banner、夹具复述 |
| U39 | `a0d0ae32` | npm/stage.test.mjs、npm/publish.test.mjs | 2 从句 | 「一是「拒绝了什么、不误判什么」，二是更值钱的那部分——」（两个半句说的是同一件事）、「，合并后统一按包名排序」（代码就是这一行） |
| U40 | `7b975a0b` | core/internal/{ipc,tracker,jscompat,ui} 的 12 个文件、core/cmd/specrune/main.go | 14 行 | `ReadMessage` 机制段落（复述下一行代码）、tracker.go 行内重复自己 doc 的一句、测试里的 `// --- GitHub ---` 分节 banner、未导出函数的名字翻译 doc |
| 镜像 | `18bc0181` | .pi/extensions/specrune/index.ts、.opencode/plugins/specrune.ts | — | 从 plugins/pi/src/extension.ts、plugins/opencode/src/plugin.ts 重新复制，逐字节相同 |

### 代码注释里的行号指针

清理前记录到 35 处代码注释引用代码行号（`proof/codecites-master.txt`，`node proof/codecites.mjs` 列出；不含 speccheck.go 里 `file.go:12` 这类示例）。这些指针本来就脆（规范 `spec-assertion.md` 自己的口径），删注释行会让它们再偏几行。处置：全部代码单元提交后，按「被引行内容不变」重算行号，只改注释里的数字；`prove.mjs` 的 P1 逐行与 P2 为「只变数字」放行一条窄口（新旧行把数字段替换成 `#` 后相等）。

结果（`59aca89a`）：35 处里 21 处偏移、13 处未变、1 处是上游文件（`compat/utf8/gen.js:4000`）不动，无悬空。重算脚本 `proof/codecites-write.mjs`，报告 `proof/codecites.log`。

### 收尾（2026-12-06）

- 全量守卫（最终树，head `0f6961e8`）：`node proof/prove.mjs` 对 404 个文件通过，217 个文件有改动，删除 1030 行 = 整行注释 814 行 + 随注释块删掉的空行 46 行 + 170 行行内删减（其中 24 行只改了行号数字），净减 860 行；P4 引文体检 0 命中；`gofmt -l .` 无输出。
- `task pr` 第一次红：`TestSpecCheckGateSpecFilesFitMaxFileBytes` 报 `cli-command-surface.md` 正文 24682 B 超过 24576 B 上限（master 上该文件只剩 45 B 余量，引文修正写长了）。把那段并成一行后 24538 B，第二次 `task pr` 全绿（golangci-lint 0 issues，`go test ./...` 全部 ok，npm 与插件测试全过，本机构建 ok），约 11 分钟。行号重算与规范重锚之后又跑了一遍，结果见下。
- 规范重锚（`ca4ce8fc`）：29 处行号引用 = 11 处偏移已改、18 处未变、0 处悬空，逐条按「被引行内容不变」核对（`proof/reanchor.mjs`）；另修正 17 处「`path/x.go` / `:N`」形式的裸行号（`proof/reanchor-bare.mjs`，首版写回时丢了冒号，已修并复核）。两处失真引文：`cli-command-surface.md` 的 parseArgs 引文换成代码里真实的那句；`ipc-protocol.md` 的「64 条上限」改成说清楚两侧各管哪张表（pi `CACHE_LIMIT` 管上下文文本表，OpenCode `SUBAGENT_CACHE_LIMIT` 管 `subagentCache`，后者处没有注释，「上限 64 条只为防长会话无界增长」是 `LAST_PROMPT_LIMIT` 处的）。
- `task pr` 最终一次（head `0f6961e8`，14:11–14:22，日志 `%TEMP%\sr-task-pr-3.log`）：golangci-lint 0 issues，`go test ./...` 全部 ok，npm 与五个插件测试 0 失败，构建成功，EXIT=0。
- `specrune specs --check`：与 master 相同，0 错误 0 警告，文档示例 81 条。
- 规范沉淀（`quality-guidelines.md#comment-doc-conventions`）：本轮最大的两类废话是变更历史叙述（「不再 / 改成 / 现在」、日期戳）和代码注释里的行号指针，各补一条判据——变更历史不进注释，`git log` 才是它的家；代码注释引用别处代码写符号名，不写 `file.go:N`。

### 评审与回修（2026-12-06）

三个 `reviewer` 各读一份删除日志（`proof/review/deletions-{A,B,C}.log`），第一轮（10:40 派出）撞上账号的 5 小时用量上限，13:40 重派后出结果：blocker 0 / major 2 / minor 6，台账 `review.md`，发现原文 `proof/review/findings-{A,B,C}.md`。

- 两条 major 都是行号重锚的错：按偏移平移的指针里有一批在 master 上就已指错。写了 `proof/codecites-audit.mjs` 把 35 处指针连同被引行并排打出逐条核，27 处指错（被引代码搬过家，或偏一两行），`43b47a1d` 按内容改正，只动数字；6 处是计数不是行号，1 处是 2026-10-05 的快照引用，1 处所引段落没挪。
- minor 6：还原 5 处（`7811e0b7` io_test.go / lifecycle.go / autoupdate.go，`e6105f21` locate.js / install.mjs，都是 master 原文），不还原 1 处（`archive_branch_wording_test.go`「不评判动机」，同一测试的禁用词循环就是它的承载）。
- 第二轮只审回修提交：blocker 0 / major 0 / minor 1（`parity_test.go:163` 的括号），连同它的两处 nit 在 `0f6961e8` 关闭——快照引用 `cli.go:222-225` 改回原值，`source.test.mjs` 的 576 改 577，过时的「只剩 session 组是 test 侧字面量」整句删掉。这一句横跨两行，是全任务唯一一处逐行配对表达不了的删除，`proof/p1-allow.txt` 登记，去掉登记簿或给它加字都会红。


### 追加范围：与代码对不上的注释（2026-12-06，W1–W7）

用户在 PR #150 开出后追加指示：「和代码对不上的注释也还不如废话，一定要删掉」。任务从 completed 改回 in_progress（`task.json` 记了原因），prd 补 R8 与验收标准 6，`set-decompose` 的理由按 6 条验收重写。对象就是上面「顺带发现」里属于注释问题的条目，外加各 worker 报告里同类的新发现。

做法：只删不改——被代码证伪的句子或从句删掉，其余保留；挂错位置但内容为真的 doc 原文搬到所属函数旁，不丢掉承载约束的话（`proof/move-comment.mjs`，登记簿 `proof/moves.jsonl`，守卫 P1 / P2 按登记簿放行并把它们记成「搬移」而不是「删除」）；注释与代码冲突但注释更像对的，只删注释、不动代码，各报告列进「疑似代码缺陷」等用户裁决。清单 `proof/fix/W1..W7.md` 由「顺带发现」拆出，规则写在 `proof/fix/worker-prompt.md`（a–g），每份一个 worker，报告 `proof/fix/Wx-report.md`，主会话逐条对 diff 复核后再提交。

守卫为这一轮开了三条窄口，都先证明会红：JSDoc 块不再整块冻结，只要求 `@` 行齐全，块内的说明文字可以删减（P2）；`req:` 行内删掉一句假话（`style_test.go`）登记在 `proof/p3-allow.txt`，条件是 `req:` / `ponytail:` 标记集合逐字不变（P3）；两处跨行并句登记在 `proof/p1-allow.txt`（P1，P2 仍验）。

| 清单 | 范围 | 提交 | 改动 |
|---|---|---|---|
| W1 | core/internal/specrune 非测试与测试（22 条） | `8fd211f9` | 16 文件，+15 / −35 |
| W2 | core/internal/cli 非测试（10 条） | `506b7b88` | 5 文件，+2 / −8 |
| W3 | core/internal/cli 测试 | `782a1a7f` | 15 文件，+19 / −37 |
| W4 | mem、ipc、jscompat、ui、cmd（13 条） | `3a0758a4` | 10 文件，+9 / −14 |
| W5 | plugins/dsh/panel/lib（client.js、index.js，16 条） | `20f10ac1` | 2 文件，+15 / −32 |
| W6 | plugins/dsh 插件与测试 | `03f8ed5c` | 6 文件，+24 / −34 |
| W7 | pi / opencode / claude 插件与 npm | `6ea238c1` | 11 文件，+39 / −61 |
| 搬移 | cli 包三处挂错位置的 doc | `b30eac7b` | 3 文件，+7 |
| 镜像 | `.pi/extensions/specrune/index.ts`、`.opencode/plugins/specrune.ts` | `20bdbd7b` | 2 文件 |
| 指针 | 追加范围落地后重算的两处行号指针 | `5c879e6a` | 2 文件 |

主会话复核时改过的 worker 结论：`mem.go` 文件头「不走 IPC」整段论证一起删（守护进程退役后前提与结论都没有对照物）；`plugins/dsh/panel/lib/index.js` worktree 创建处「载体用 worktree 目录内的标记文件」四行删（同一设计理由在 `deriveChildren` 上方 867–873 行完整保留）；W5 留在仓库根的 `-my.patch` 是它自己的 diff 转储，已删；W1 首次派出的 worker 分析 13 分钟后把一段压缩工具调用当成回复、没有改文件，续跑后才有结果。W3 提交前主会话又补了三处：`style_test.go` 的假指针（`req:` 行内，走 P3 登记）、`prompt_test.go` 两行重排、`json_style_test.go` 一行标签整个删。W7 主会话补做：opencode `findOnPathBinary` 的 doc 缩成真的一句、定位顺序里带 `req:cli-contract#env-contract-table` 的两行搬进 `locateSpecruneBinary` 的顺序链、pi 与 opencode 两段挂错函数的 JSDoc 搬回（见 `moves.jsonl`）。

核实为真、保留的（各报告「拿不准」里有逐条理由）：`cli.go` 的 `repoRoot` doc（写的是返回值契约，转发不改变它）、`task.go` 的「上游 task.py」（本仓对 Trellis 的统一称呼，上游文件核实过）、`platforms.go` 的「七个适配器」（按 Collect 签名数正好七个）、`sessions.go` 的 JS slice 等价（调用方取值都非负）、`index.js:148`「探测失败落 PATH」（裸名交给宿主 PATH，效果上成立）。

规范侧同批修正：`ipc-protocol.md:347` 原来引了一段不存在的注释（`CurrentTaskResult`「结构固定……」），改成引 `ContextCompileOut` doc 里真实的一句；`testing-guidelines.md:262` 的范本 `yamlQuotedPath` 早在 `cc252acc` 随 Go 安装路径一起删了，换成公式本身；`task-decomposition.md:99` 的「父子两侧各看到一次，文本相同」与 `ops.go` 那句一起删（`dependencyProblems` 按任务逐条遍历 `DependsOn`，没有去重，同一条边只看一次）。行号引用以 `213d201b` 为基线重算：`reanchor.mjs` 3 处、`reanchor-bare.mjs` 2 处偏移，`codecites-shift.mjs` 2 处，逐条按被引行内容核对。

全量守卫（head `5c879e6a`）：404 个文件通过，233 个文件有改动，整行删除 934 行（其中搬移 32 行），P4 0 命中，`gofmt -l .` 无输出，`specrune specs --check` 0 错误 0 警告。追加范围合计 68 个文件，+149 / −246。

留给用户裁决的「疑似代码缺陷」（只删了注释，代码没动，各报告里有注释声称 / 代码实际 / 判断三栏）：`mem context|extract` 把「会话不存在」报成用法错退出码 2（全仓同类都是 1）；`task doc --show` 是空旗标，帮助文案与实际不符；`specrune` `dependencyProblems` 同一条依赖边重复列出时报两次；dsh 面板升级日志轮询把 UTF-8 字节数当 UTF-16 下标用（中文日志会丢字）；`deriveChildren` 里给已删推导准备的 `rows` / `mounted` 每次多跑一次 `git worktree list --porcelain`；`panel_follow.js` 写文件不是原子写；`jscompat_test.go` 的 `TestISODatePrefixShort` 是空测试且保护分支不可达；`TestDshSkipsNonV4AndBadFiles` 没有旧版本文件名的夹具；parity 基线没有 dsh。另有几处只删不改修不了的错别字（`funcionality`、`眼睠睩`、`不进行使能目录`）和一处因为对应物已不存在而失去唯一文字记录的设计理由（pi 安装器不带 `enableSkillCommands` 的原因：该键在擦除面之外，装进来卸不掉），值得在正确的位置补一句。`installedAutoUpdatePlugins` 排序的动机没丢——挂错在 `outdatedAutoUpdatePlugins` 上的那句已搬回它上方（`b30eac7b`）。

### 第 3 轮评审与回修（2026-12-06）

两位评审分读 core 与插件 / npm 的删除日志（`proof/review/findings-R3-A.md`、`findings-R3-B.md`），合计 major 3 / minor 14 / nit 8，逐条处置记在 `review.md`。回修提交 `f33b0467`（18 个源码文件 +24/−39）与镜像同步 `06eaea8d`：还原四处被错删的真话（`add_session.py` 括号——worker 没核实上游就断言文件不存在；`platformMatches` 的入参契约；两处测试里为真的旁注），删七处删后悬空的句子，`plugins/dsh/locate.js` 文件头与代码相反的「顺序」表整段删、三条为真的档位说明搬到各自函数前。

守卫随之补了三个窄口，都先证明会红再用：P2 的旧注释并集纳入同一 hunk 删掉的注释行（「删两行、改一行」的 hunk 里，被改行的旧文本可以是其中任一行）；搬移登记支持 `extra` 附加行，逐行验它是本文件某条被删注释的删减（`install.mjs` 搬移块末尾补回的分隔行与尾句）；`p1-allow.txt` +3（跨行并句）、`quoted-allow.txt` +1（`tracker_pr.go` 使用点的「被省略的较早条数」，被引的常量 doc 那句还在）。全量守卫：404 个文件通过，232 个文件有改动，整行删除 953 行（其中搬移 37 行），P4 命中 1（已登记放行），只变数字的重锚 28 行。第 4 轮评审只审回修提交，报告 `findings-R4.md`：green（minor 3 / nit 7）。它的三条 minor 在 `77607d21` 修掉：搬到 `locate.js` 的三行去掉已删列表的序号 ④⑤⑥ 与分号、`$DSH_HOME` 那行补回函数体内的缩进、`locateViaNpmPackage` 上方重复的「迁移期兜底，下个大版本删」删掉；`install.mjs` 搬移块末尾按第 3 轮 nit 补回的尾句「解析结果可以作为参数传入……」丢了先行词（它指的那句在第 6 波已作为假话删掉），连同 `//` 一起删，登记里的 `extra` 撤掉。两处台账更正：`f33b0467` 的提交信息写「按代码重排」，实际是整段删 + 三条搬移，不改历史；R3-B 派单里的「20 个文件 +24/−39」是两个提交合计。PRD R1、design 第 0 步与 P2 行、守卫头注释统一成「带 `@` 的 JSDoc：`@` 行逐字保留，说明文字只删不加」。修后全量守卫：整行删除 955 行（搬移 36 行），通过。
