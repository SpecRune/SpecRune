# 评审 R3-A（追加范围）· core 六个提交的注释删除

- 范围：`213d201b..HEAD` 下 `core` 的 47 个文件（+54/−96，全部是 `//` 注释行）。提交：506b7b88（W2）、3a0758a4（W4）、782a1a7f（W3）、b30eac7b（三处搬移）、8fd211f9（W1）、5c879e6a（两处行号指针）。工作区 `core` 下无未提交改动，六个提交之外没有别的 core 改动。
- 判据：prd R3（只删不改；删后剩余的话仍为真且通顺；拿不准就保留）、R8（「顺带发现」逐条处置）、验收标准 6；quality-guidelines 注释约定（判据「删掉这行，读者会不会做错改动」；不写 file.go:N）。
- 做法：逐 hunk 对照 HEAD 代码；外部对照物（上游 `add_session.py`、fork 的 `data.rs`）实际抓取核对；评审子代理内联完成，未派子代理。

## 结论

**green，附 2 条 major 需主会话处置后再合。** 没有 blocker：非注释代码改动 0 条，受保护行（`//go:`、`nolint`、`req:`、`ponytail:`、TODO/FIXME）被删 0 条，JSDoc 不适用（core 全是 Go）。除下面列出的几处外，其余删除点逐条成立；2 处删错/删多（都是因为 worker 用「本仓库里没有这个文件」去判一句指向外部文件的话），1 处存疑需用户裁决，其余是通顺/完整性问题。

| 级别 | 条数 | 说明 |
|---|---|---|
| blocker | 0 | — |
| major | 2 | F1 删错了、F2 删多了 |
| minor | 9 | F3–F11（F3 需用户裁决） |

## 发现

**F1 · major · 删错了 · `core/internal/ipc/methods.go:31`（3a0758a4，W4）**
- 被删：「（兼容 add_session.py）」，只剩 `// SessionRecordParams 是 session.record 的入参。`
- 证据：上游文件真实存在——2026-12-06 抓取 `https://raw.githubusercontent.com/mindfold-ai/Trellis/main/.trellis/scripts/add_session.py`（HTTP 200），argparse 选项 `--title/--commit/--summary/--content-file/--package/--branch/--change×n/--test×n/--next-step×n/--no-commit/--stdin` 与 `SessionRecordParams`（`methods.go:32-52`）字段一一对应，`core/internal/cli/session.go:306-322` 的旗标映射也是逐项同名；同仓 `core/internal/specrune/git.go:21` 还在引用「上游 `add_session.py`」。W4 的理由「仓库无 Python 文件」正是 implement.md 明说对上游文件不适用的那条判据（W2 对「上游 task.py」就是这样核实的）。
- 反而是留下的半句过时：点号方法名 `session.record` 全仓只剩这一处（`git grep "session\.record\b"`），`methods.go:4-8` 文件头自述方法表已退役，`.specrune/spec/core/ipc-protocol.md:378-385` 退役留档写明「保留的只有数据形状」。
- 建议：还原这一处删除；若要删，该删的是「是 session.record 的入参」那半句（或两者都留）。

**F2 · major · 删多了 · `core/internal/specrune/workflow.go:248`（8fd211f9，W1）**
- 被删：「；id 与标记里的标签不一致时靠 platformMarkerLabels 映射，否则过滤会静默返回空章节。」，只剩 `// platformMatches 做大小写与分隔符不敏感的匹配`。
- 证据：`platformMarkerLabels` 存在（`workflow.go:268-269`），由 `ResolveEffectivePlatform`（`:284-290`）查表；`FilterPlatform`（`:196`）在 `:208` 把调用方传入的 `platform` 原样交给 `platformMatches`，唯一调用方 `:478` 先经 `ResolveEffectivePlatform` 解析。这句话说的是入参契约（必须传标签而不是 id，否则整段被静默滤掉），内容为真；W1 把它读成「函数体自己查表」属误读。未被规范/文档引用（`git grep` 0 命中）。
- 建议：还原；或按本轮「挂错位置→搬移」规则原文搬到 `:208` 调用点旁。

**F3 · minor · 存疑（需用户裁决）· `core/internal/specrune/task.go:352-353`（8fd211f9，W1）与 `core/internal/ipc/methods.go:140-141`（3a0758a4，W4）**
- 被删：「，与 Rust data.rs 同步产出」（两处同句，口径一致）。
- 证据：`data.rs` 指 fork（52mzd）的 Rust 直读客户端，`.specrune/spec/core/disk-format.md:3、:9-10、:305` 与 `.specrune/spec/scope.md:80` 仍把它写成在用的跨语言契约（「Go 写盘 / fork Rust 直读」）；`plugins/dsh/panel/lib/index.js:234` 也还写着「旧壳 data.rs task_detail 同契约」；该句由 ac8e4913（52mzd，2026-10-06）引入。W1/W4 的「仓库无 .rs」同样不适用于外部文件。
- 但无法确认指向物还在：`gh api` 查 fork，默认分支 master（pushed_at 2026-11-30）的树里没有任何 `.rs`；`.specrune/spec` 里也没有把 `spec_refs` 登记为契约键（`git grep spec_refs .specrune/spec` 0 命中）。
- 建议：用户裁决——fork 仍在用 Rust 读盘就还原；fork 已放弃 Rust 则删除成立，但 `disk-format.md` 的「Rust 读盘」表述也该一并清理。

**F4 · minor · 剩句不通顺 · `core/internal/cli/tracker_pr.go:617-618`（506b7b88，W2）**
- 现状：「// 台账语义：最新的几轮最该看」「// 并在开头报出被省略的较早条数。」——「并」字悬空（违 R3 通顺）。
- 证据：两行整体与常量 doc `:595-597`（「超限时保留最新 20 条，并在开头报出被省略的较早条数…」）重复；第二行被 P4 挡是因为 `.specrune/spec/external-tracker.md:45` 引了 8 字片段「被省略的较早条数」，规范引的是这条规则本身，常量 doc 原句仍在。
- 建议：两行一起删，并把该片段登记进 `proof/quoted-allow.txt`；或接受现状。

**F5 · minor · 剩句不通顺 · `core/internal/specrune/workflow_consistency_test.go:25-26`（8fd211f9，W1）**
- 现状：「// 遍历它而不是硬编码 native —— 加模板时」「// 断言自动覆盖。」——主语 `templateNames` 删掉后「它」没有先行词（函数是 `allTemplates`，`templateNames` 全仓不存在 ✓）。
- 建议：两行一起删（调用方都用 `allTemplates(t)`，「加模板自动覆盖」从代码可见），或保留。

**F6 · minor · doc 首句只剩函数名 · `core/internal/specrune/fill_tracker_test.go:121-123`（8fd211f9，W1）**
- 现状：「// TestFillExternalTrackerFieldsTreatsQuotedEmptyAsGap」+「// 只认字面空串时，被引号包住的空值永远补不上——…」。
- 证据：被删句「`owner: ”` 与 `owner:` 一样是空位」唯一的毛病是弯引号（夹具是 `owner: ''` / `project: ""`），说的正是这条用例的目的，内容为真；按只删不改删掉可以接受，但 doc 现在读起来像断句。
- 建议：接受，或把光秃秃的首行也删掉。

**F7 · minor · 存疑 · `core/internal/specrune/specfix_test.go:922-923`（8fd211f9，W1）**
- 被删：「22 条」「7 条」。证据：这两个数字其实与测试自造夹具吻合（`for i := range 22` 行；「何时读」表 5+2=7 行），与本仓真实 `.specrune/spec/index.md` 不符（文件清单 `:44-87` 内 29 个 `.md` 链接，何时读 7 个）。删数字说得通，但留下的「本仓 index.md 的真实形态」严格讲也不准（测试用 `specFixFixture` 自造）。
- 建议：接受；不要求再动。

**F8 · minor · 存疑 · `core/internal/specrune/speccheck_gate_test.go:592-593`（8fd211f9，W1）**
- 被删：「不引入 json 包依赖。」。证据：该文件 import 只有 fmt/io/fs/os/path/filepath/regexp/strings/testing/assets，这句话字面为真；W1 的理由是包内别的文件早已 import `encoding/json`——动机过时，不等于陈述为假。按 R3「拿不准就保留」偏保守。
- 建议：接受或还原均可，价值低。

**F9 · minor · 删多了（无害）· `core/internal/specrune/ablationstore_test.go:361`（8fd211f9，W1）**
- 被删：「（Run 覆盖 Start+Wait）」。证据：这是关于标准库的真话旁注，解释为什么分开调 `cmd.Start()` 与 `cmd.Wait()`（`:355-362`）；W1 把它读成「代码用了 Run」。
- 建议：接受，无需还原。

**F10 · minor · 漏删 · `core/internal/cli/json_style_test.go:51`（782a1a7f 同文件，W3 归为「不是注释问题」）**
- 现状：「免得「33」这个数被悄悄改小」。证据：表 `jsonCheckpoints` 现为 50 条（44 gate + 6 read），`33` 与代码对不上，和同文件 `:83-84` 已删的「51 处」是同一类；R8 要求逐条处置。
- 建议：只删「33」二字，剩「免得这个数被悄悄改小」仍通顺。

**F11 · minor · 剩句不完整（不为假）· `core/internal/cli/json_style_test.go:306-307`（782a1a7f，W3）**
- 现状：「tracker.go：init 一处 read（读 json 压制样式层）+ 一处 gate（JSON 出口），push/pull 各一处 gate。」。证据：tracker 组实际是 read ×2（trackerInit#1、trackerComment#1）、gate ×5（trackerInit#2、trackerLink#1、trackerPush#1、trackerPull#1、trackerLinkPR#1），且 7 个锚里 5 个在 `tracker_pr.go`。
- 建议：按 R8「只是不够精确的保留」接受。

## 逐项核实记录（非发现）

| 提交 | 核实结果 |
|---|---|
| 506b7b88（W2，6 处） | 6 处删除成立（autoupdate.go 排序句、mem.go 文件头「不走 IPC」两行、mem.go:190 `printWarnings`、task.go `taskListArchive`「刻意不走守护进程」、taskdoc.go「默认（含 --show）：读正文」、tracker_pr.go 限句子句）；剩句问题见 F4 |
| 3a0758a4（W4，10 文件） | main.go:3「控制台」、frame_test.go:29「接近 64 MiB」（负载 `1<<20`，上限 `frame.go:20`）、api_test.go:18「三个」（`TestAPI*` 五个）、api_test.go asNotFound doc（`:1190` 直接类型断言）、context.go `ContextDefaults`/`readMemContext`（全仓不存在）、jsonl.go `:15`→`:12`、parity_dump_test.go「%q」（自写 `quote()`）、platform_dsh_test.go「旧版本文件」（测试体只有坏头部一例）、windows.go「misc.go」（无此文件）成立；methods.go 见 F1、F3 |
| 782a1a7f（W3，15 文件） | `:328`→`:383`（`cli.go:383` = `arg == "-"` 分支；该测试文件只有 276 行，引用的是 cli.go）、`:94`→`:100`（`dispatch_test.go:100` 即被引断言）成立；help_test.go「四组」（表 5 组）、「至今」、newHelpApp「守护进程」/「Cwd 仅为字段非零」成立；hookserve_test.go:19「piplatform/ocplatform 的 E2E」（目录不存在，`plugins/*/test` 无一提到 hook-serve）成立；import_flow_test.go:318「.gitattributes」（`importFill` 只调 `RemoveJournalMergeRule`，无文件时 `scaffold.go` 直接返回空串，不新建）成立；:532「平台 settings 不再由 CLI 改写」（legacy 路径仍经 `pruneLegacyClaudeSettings` 改 `.claude/settings.json`）成立；json_style_test.go「51 处」「加 7 处 read」「5 处 gate + 1」「link 各一处 read」成立（实数 50 = 44 + 6；context 组 context.go 6 gate + 1 read 另有 doctor/skills 两个 gate）；pi_extension_bridge_test.go「TS 侧没有测试设施」成立；prompt_test.go 文件头（`core/internal/ui` 无 `select_test.go`，`init_test.go` 顶部无 TTY 约定；p1-allow 登记行在位）成立；session_log_test.go journal 排序三行成立；style_test.go:7-8（p3-allow，`req:` 原样）成立；task_canceled_test.go set-meta 两句成立；task_decompose_test.go:526 剩句「`create --parent` 会报错」为真（`store.go:454`「父任务的 task.json 不存在」）且与函数体「先建出它」衔接得上；init_preview_test.go:497-498 两行为真但挂错位置，同义说明已在 `tracker_mode.go:157`，属重复，删而不搬成立；tracker_cred_test.go 原 :159 整行删（「丢 `/api/v3` 路径取 host」半句为真但断言 `gh:ghe.example.com` 自明）成立；upgrade_test.go `/download/` 路由成立。另见 F10、F11 |
| b30eac7b（3 处搬移） | `autoupdate.go`「排序让状态文件…逐字节稳定」→ `installedAutoUpdatePlugins` doc 末尾（`:260-262`，函数末尾 `slices.SortFunc` `:281-283`，经 `scanOutdatedAutoUpdatePlugins`→`runAutoUpdate` `:369` 落盘）✓；`hookserve_test.go` 五行 → `TestHookServeBudgetServesSlowContext` 正上方（300ms 假派发、`hookServeBudgets["session.context"]=800ms` `hookserve.go:136`、默认 200ms `:139`、方法名走真实档位表均为真；搬移版去掉了带「至今」的末句「这正是 Pi 侧至今每轮静默超时的那个洞」，合理）✓；`tracker_cred_test.go` `fakeCredExec` doc → 函数正上方（按命令名返回、记录顺序与 stdin，为真）✓。`proof/moves.jsonl` 3 条登记与实际一致 |
| 8fd211f9（W1，16 文件） | 其余 13 处成立：decompose.go「listItemRe」、ops.go:13-14 守护进程半句、ops.go:557「只报一次」（`:529-568` 无去重）、store.go:604-606（`taskData["depends_on"]` 在 `:549-551` 首次写盘前已写）、initbootstrap_test.go:399/:434（测试方向是磁盘→PRD）、lifecycle_test.go:537/:775/:841/:1686、ablationstore_test.go `:974-978`→`:948-950`（`ablationstore.go:948-950` 即被引段）、`TestExpectedFileFingerprintMatchesFileOnDisk` 整段 doc（`ExpectedFileFingerprint` 只在 `ablationstore.go` 与该测试出现）、archive_branch_wording_test.go:12-13（同文件 `:158-161` 用 `SkipBranchValidation` 断言归档放行）、assets_install_test.go:19、doctor_skills_test.go「12 」（`assets/skills` 11 个）、task.go:353 见 F3；另见 F2、F5–F9 |
| 5c879e6a（2 处行号） | `task.go:1858`→`:1857`（`:1857` = `flags.bools["note"]`）✓；`plugin.ts:915`→`:909`（`plugins/opencode/src/plugin.ts:909` = `${split.reason === "error" ? … : ""}`）✓ |

## 要求 2、4 的全局核验

- 非注释改动：`git diff -U0 213d201b -- core` 的 −96 / +54 行逐行看，全部以 `//` 开头，0 条代码行改动，0 条空行增删。
- 受保护行：被删行里含 `req:` 的只有 `core/internal/cli/style_test.go:8`，替换行 `req:cli-contract#cli-self-discovery-contract` 原样（p3-allow 已登记）；`//go:`、`nolint`、`ponytail:`、TODO/FIXME 被删 0 条。
- 导出符号 doc 首句被删：0 条（`fill_tracker_test.go` 那条首行只剩函数名，见 F6）。
- JSDoc `@` 行：不适用，47 个文件全是 `.go`。
- 机械校验（WSL，go1.27.4）：47 个文件 `gofmt -l` 无输出；`go vet` 跑 `./internal/cli/ ./internal/specrune/ ./internal/mem/ ./internal/ipc/ ./internal/jscompat/ ./internal/ui/ ./cmd/specrune/` 全过。

## 要求 5 · 「疑似代码缺陷」抽查

| # | 位置 | 核对 | 谁更可能对 |
|---|---|---|---|
| S1 | `core/internal/cli/mem.go:545`、`:647` 把「会话不存在」报成 `usagef`（退出码 2），`core/internal/cli/mem_test.go:508` 把 2 锁死 | 全仓同类「找不到任务」都是 `fmt.Errorf`→退出码 1（`taskdoc.go:85`、`:385`，`tracker_pr.go:120`、`:281`、`:461`）；`.specrune/spec/core/error-handling.md:26-33` 把退出码 2 定义为 `requireRepo` 之前的用法校验，查无此物不在其列；没有注释声称别的口径 | **代码侧更可能偏离**（查无此物是查找结果，不是用法错误）。但它是被测试锁住的契约，改不改请用户裁决 |
| S2 | `core/internal/jscompat/time.go:118-124` 的 `len(s) < 10` 分支不可达；`core/internal/jscompat/jscompat_test.go:428` `TestISODatePrefixShort` 函数体为空 | `s` 来自 `t.UTC().Format(ISOMillisFormat)`（`:13`，定长 24），入参是 `time.Time`，不存在「短串」输入 | **注释侧（被删的那两行）对，代码侧是死分支 + 空测试**。处置只能是二选一：删空测试和死分支；既然签名收 `time.Time`，补不出有意义的断言 |
| S3 | `core/internal/cli/dispatch_test.go:56` 传 `[]string{"dispatch", "x"}` | `cmdDispatch`（`dispatch.go:21-33`）期望 rest：于是 slug 成了 `"dispatch"`、`args[0]` 成了 `"x"`；用例仍过，只因「无活跃任务」的用法检查排在 slug 校验之后 | **注释 `:52` 对，测试入参错**。应改成 `[]string{"x"}`（非注释问题，本轮不动） |
| S4 | `core/internal/specrune/store.go:606-610` else-if 分支重复写盘 | `taskData["depends_on"]` 在 `:549-551` 已写入并于 `:553` 首次落盘，该分支只是把同内容再写一次（幂等） | 被删注释说「补一次写入」为假 ✓；代码侧这个分支可删，属代码改动，留用户裁决 |

## 统计

blocker 0 · major 2 · minor 9（其中 F3 需用户裁决）
