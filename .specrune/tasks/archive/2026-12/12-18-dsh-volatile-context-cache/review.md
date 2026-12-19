# Review ledger

## Findings

### F1 · minor · core/internal/specrune/sessionctx_render_test.go:166

Evidence: `TestRenderSessionTextDefaultExcludesTimeline` 的理由句仍写「时间线是本仓自有的增强，
**只能走 stable**——把它塞进 default 会让「与上游对齐」这句悄悄失效」。改动后时间线只在
`RenderSessionVolatile`（`core/internal/specrune/sessionctx.go:375`），且 check.jsonl 里的
`.specrune/spec/sessions-memory.md:42` 已写明「时间线不能进 stable」——注释与落地契约相反。
用例本体正确（断言 default 段无 `RECENT SESSIONS`，本轮跑绿），只有理由句是旧归属。

- R1 open: 本次改动换了时间线归属，但同一文件里这句理由没跟着改。
- R1 deferred: 纯注释、零行为变化，不落在任何 AC 上；本轮 check 角色只写本文件，不改代码
  （改它会把本轮置红，为一行注释多烧一轮）。建议改法：把「只能走 stable」改成「只能走 volatile」。
- Fix1 fixed: `core/internal/specrune/sessionctx_render_test.go` 的理由句改成「只能走 volatile」。
  纯注释、零行为；gofmt 无输出，`go test -run '^TestRenderSessionTextDefaultExcludesTimeline$'` 绿。
- R2 verified: 当前 `core/internal/specrune/sessionctx_render_test.go:166` 为「时间线是本仓自有的
  增强，只能走 volatile」，与实现（时间线只在 `sessionctx.go:375`）和
  `.specrune/spec/sessions-memory.md:42` 一致，旧表述「只能走 stable」零残留；同文件其余行与 R1
  一致，无连带改动（判据见 Round 2「F1/F2 验证」：R1→R2 的 diff 增量恰为 +2/−2 行，就是 F1、F2
  这两条注释行）。

### F2 · minor · core/internal/specrune/injection_invariants_test.go:101

Evidence: `TestStableSegmentSurvivesVolatileChangesWithoutByteDrift` 里注释写「一条记录：它只进
stable 时间线，用来保证稳定段非空」，改动后不成立：该记录只进 volatile；稳定段由
header + `## DEVELOPER` + `## PATHS` 保证非空（与记录无关）。fixture 本身已失去所述作用，
仅剩噪音；注释会让下一个读者以为稳定段依赖这条记录。

- R1 open: 归属改动后留下的过时理由句 + 已失效的 fixture 目的。
- R1 deferred: 纯注释/fixture 噪音，零行为；修正方式二选一且都已验证——① 该句改成「只进
  volatile 时间线」；② 直接删掉这条 fixture，删后在完整修复副本上
  `TestStableSegmentSurvivesVolatileChangesWithoutByteDrift` 仍绿（`ok specrune/internal/specrune 0.394s`）。
  同样留给主会话的同批注释修订，不在本轮改正。
- Fix2 fixed: 取①，注释改成「一条起点记录：它只进 volatile 的时间线，让『后来又写了一条』有可比的
  旧值」（fixture 保留：它让 `before` 有内容，漂移比较才有意义）。纯注释、零行为；gofmt 无输出，
  `go test -run '^TestStableSegmentSurvivesVolatileChangesWithoutByteDrift$'` 绿。
- R2 verified: 当前 `core/internal/specrune/injection_invariants_test.go:101` 为「一条起点记录：
  它只进 volatile 的时间线，……」，F2 报的两处缺陷（时间线归属写成 stable、声称该记录用来保证
  稳定段非空）均已消除，fixture 保留、用例绿。
  遗留（不上账的 nit）：后半句「让『后来又写了一条』有可比的旧值」在本用例里没有对应动作——本用例
  变的是「新增一个活跃任务」（`:116-125`），第二条记录出现在同文件的 `:178`（另一条用例）；
  建议下次碰到该文件时改成「给 volatile 段一条有内容的时间线」或直接删掉后半句。

### F3 · minor · .specrune/tasks/12-18-dsh-volatile-context-cache/prd.md:143

Evidence: PRD 的「Open Questions」段（`:142-144`）仍写「…`RenderSessionStable` 只被 CLI
`context` 消费；**claude 无上下文注入**…」，与同一文件 `:72` 的表格（`hook-claude`：
SessionStart 注入 stable、UserPromptSubmit 每轮注入 volatile）以及 `analysis.md:251`、
`:281-285` 的修正直接矛盾。`core/internal/cli/hookclaude.go:81`（SessionStart → stable）、
`:86`（其余事件 → volatile）与 `plugins/claude/settings.json`（SessionStart 的
startup/clear/compact 与 UserPromptSubmit）证实表格与 analysis 是对的。issue #199 的 PRD 分节
与本地 `prd.md` 逐字节一致（`specrune task doc dsh-volatile-context-cache prd` 与本地 diff 为
空），两处都带这条残留，因此 Post-round-2 fixes 的第 4 项只完成了一半。

- R3 open: 事实修正落在 `Confirmed Facts` 表与 analysis，Open Questions 的旧结论没跟着改。
- R3 deferred: 纯任务制品文字（零行为、不落在任何 AC；PRD 的 R5 只约束两份规范），改法一行：
  把「claude 无上下文注入」换成「claude 经 `hook-claude` 注入 user 上下文（SessionStart
  stable、UserPromptSubmit volatile），不废 system 前缀」。本轮 check 角色只写本文件，不改
  任务制品。
- R4 verified: 读 diff + 回读 issue 定案（纯文字、无行为可破，按 SKILL 的 Status 规则读 diff
  即足）。本地 `prd.md:142-145` 的 Open Questions 已改为「…claude 经 `hook-claude` 注入 user
  上下文（SessionStart→stable、UserPromptSubmit→volatile），不废 system 前缀…」，与同文件
  `:72` 宿主表、`analysis.md:281-285` 一致。**issue #199 回读**：
  `GODEBUG=netdns=cgo specrune task doc dsh-volatile-context-cache prd` → 7538 字节，与本地
  `diff -u` **为空**（逐字节一致），即修正在远端分节也生效。事实侧本轮重读源码复核：
  `core/internal/cli/hookclaude.go:81`（`SessionStart` → `localSessionContext(root, "stable", …)`）、
  `:86`（其余事件 → `volatile`）；`plugins/claude/settings.json` 注册 SessionStart 的
  startup/clear/compact 与 UserPromptSubmit。全仓 grep「claude 无上下文注入 / 无注入」只剩本
  ledger 的历史事件与 `analysis.md` 的更正说明，无现存陈述残留。

### F4 · nit · core/internal/specrune/injection_invariants_test.go:3

Evidence: 文件头仍写「本文件是注入层的两条**防回归闸门**（PRD R9）」，下一段「两条性质都曾被
上游用事故换来的结论」；本任务新增 `TestStableSegmentSurvivesSessionRecordWithoutByteDrift`
（`:144`）后文件里已三条用例（体量、任务漂移、会话记录漂移），「两条」与「两条性质」都陈旧。
（「PRD R9」是更早任务的引用，本任务 PRD 只有 R1–R5，不属本次引入。）

- R3 open: 新增第三条闸门时没同步文件头。
- R3 deferred: nit，纯注释、零行为；改法：两处「两条」改「三条」，或改成不计数量的表述。
- R4 verified: 读 diff 定案。`injection_invariants_test.go:3-8` 现为「本文件是注入层的**防回归
  闸门**（PRD R9）。它们不测某次改动的对错，而是测…」+「前两条源于上游的真实教训
  （issue #154 / #595），第三条来自本仓 issue #199」；「两条」「两条性质」零残留（该文件
  R3→R4 的 diff 恰为文件头 4 行），与文件内三条用例（`:34`、`:90`、`:152`）对得上，新增的正是
  `TestStableSegmentSurvivesSessionRecordWithoutByteDrift`。文件头仍带「（PRD R9）」——按本
  finding 的 Evidence 它属更早任务的引用、非本次引入，不构成未解决。

## Rounds

### Round 1 — 2026-12-18

Diff: 工作树 vs HEAD，10 个任务文件（`git diff --shortstat`：161 insertions / 60 deletions）。
不含 `.specrune/tasks/archive/2026-12/12-10-derived-source-decoupling/review.md`——按 dispatch
是另一会话的未提交改动，`git status` 仍显示 `M`，**不要随本任务提交**。
Reviewer: specrune-check
Candidate: green
Verdict: green
New: F1, F2
Verified: none（首轮）

Notes:

- **AC1 ✓**：stable 不再含 `## RECENT SESSIONS`（`sessionctx.go:350-361`），volatile 在
  `CURRENT TASK` 之后、`TASKS` 之前渲染时间线（`:368-379`，插入点 `:375`，与 design 决策 2 一致）。
  用例覆盖：`TestRenderSessionStableExcludesVolatile`（fixture 带 `Timeline`，forbidden 含
  `RECENT SESSIONS`）、`TestRenderSessionVolatileIncludesRecentSessions`（volatile 有且 stable 无）、
  `TestRenderSessionVolatileKeepsOneRecentSession`（只留 1 条）、
  `TestAddSessionRecordAppearsInInjection` 与 `TestBuildSessionContextCarriesTimeline`（磁盘 → 渲染）。

- **AC2 ✓（本轮亲自重做变异，非转述 implement 记录）**：变异全部在 `/tmp` 的独立 worktree 副本里做，
  工作树零改动；副本事后已 `git worktree remove --force` 清理（`git worktree list` 只剩主树与既有
  `tauri-revive`）。
  - A（新测试 × 旧实现）：HEAD worktree 只放入新的 `injection_invariants_test.go`，
    `go test -run '^TestStableSegmentSurvivesSessionRecordWithoutByteDrift$'` → FAIL 于
    `injection_invariants_test.go:192`「稳定段随会话记录发生字节偏移——…（issue #199）」，
    输出里可见 stable 的 `#1 起始会话` 换成 `#2 并行的另一次收尾`。这正是 AC2 要求的「旧实现上该断言失败」。
  - B（完整修复副本）：HEAD + 本次 `git diff`（仅任务路径）→ 同用例绿；再把
    `lines = appendTimelineSection(lines, ctx)` 加回 `RenderSessionStable`（落地确认：`grep -n` 命中
    `sessionctx.go:359` 与 `:376`）→ 同用例红在同一条断言 `:192`；还原后 `shasum` 与变异前逐字节
    一致（`f3793a7458b73d80a7d1d94347529b6c200ba455`），再跑绿。
  - 结论：新闸门确实由「时间线离开 stable」决定，不是空断言。

- **AC3 ✓**：`plugins/dsh/plugin.js:335-342` 新增 `VOLATILE_CONTEXT_ORDER = Number.MAX_SAFE_INTEGER`，
  注册处 `:633` 改用它；`grep getContextOrder plugins/` 显示 `plugin.js` 已无调用点（仅测试 stub 里
  还有，见下）。node 用例 `易变段注册在快照最后一位（大于所有具名位置）`
  （`plugins/dsh/test/volatile-context.test.mjs:98-108`）绿。
  - 变异（完整修复副本）：把 `order` 改回 `ctx.systemPrompt.getContextOrder("SUBAGENT_DELEGATION")`
    → `node --test test/volatile-context.test.mjs` 红在该用例的
    `assert.equal(provider.order, Number.MAX_SAFE_INTEGER)`（5 pass / 1 fail）；还原后 shasum
    `df117fe0eccf7db9f8cb5716c45d794c87f1fbc2` 与工作树的 `plugin.js` 逐字节相同，而该文件 6 条用例
    在工作树的 `node --test` 全量里全绿（失败集合不含本文件）。
  - DSH 真实 API 核实（从 `app.asar` 抽出 `@deepseek-ai/dsh-system-prompt/src/index.ts`）：
    `CONTEXT_ORDERS` 最大是 `WEB_SURFACE: 210`（:177-184）；`context()` 只在 `!Number.isFinite(order)`
    时抛（:519-527）；排序比较器 `a.order - b.order`（:255/:679）。故 `MAX_SAFE_INTEGER` 合法、
    在双精度下精确、且必为所有 finite 位置之后。

- **AC4 ✓（带既有失败豁免）**：
  - core `go test ./...`：除下述基线既有失败外全绿。`internal/cli` 5 条
    （`TestUpdateSkillCopyDryRunPlanMatchesSkillsInstall`、`TestUpdateCreatesLandingDirForSkillAddedThisRun`、
    `TestUpgradeNpmChannelInstallsPluginsThroughNpx`、`TestUpgradeNpmChannelSkipsOrphanPluginState`、
    `TestUpgradeNpmChannelMissingNpxGivesManualCommands`）与 `internal/specrune` 2 条
    （`TestInstallSkillsUpdatesUnmodifiedOutdatedFile`、`TestInstallSkillsKeepsUserModifiedFile`）——
    在 `git worktree add /tmp/sr-check-base HEAD` 的基线 worktree 上逐条复现同一集合。
    `TestAgentTextHasNoLiveLineAnchors` 只在主工作树失败（`tauri-revive/` 使
    `.agents/skills/specrune-update-spec/references/go.md` 的 `path.go:123` 解析成真实文件），
    基线 worktree 单跑绿——环境性失败，非本次改动。
    `TestUpgradeNpmChannelNpxTimeoutIsInjectedPerPlugin` 在「两包并发」那一轮偶发一次红；
    `go test ./...` 与单跑均绿（基线同样），不记为 finding。
  - 前置门禁：`gofmt -l ./internal/specrune ./internal/cli` 无输出；`go fix -diff ./...` 退出 0；
    `golangci-lint run ./...` = 0 issues；规格闸门
    `go test -run '^TestSpecCheckGate' -count=1 ./internal/specrune/` 绿（已带 `-count=1`，符合
    req:guides/testing-guidelines#gate-freshness）。
  - `plugins/dsh`：`node --test` = 259 tests / 255 pass / 4 fail；基线 worktree = 258 tests / 252 pass /
    4 fail（另 2 skip：基线无 `bin/specrune`）。两边失败集合完全一致：升级只跑 update…、
    researchFiles、sessionRecords、`locate.js` 状态档（macOS `/private/var` 符号链接）。**无新增失败**。

- **AC5 ✓**：`.specrune/spec/core/injection-chain-impl.md:52-60`（三段清单）与 `:69-71`（顺序纪律 2）
  改成「`RECENT SESSIONS` 只在 volatile 段」；`.specrune/spec/sessions-memory.md:40-44` 改成
  「注入面走 volatile 段」，`:96-99` 的守护机制改成「分别断言 volatile 有、default 无」。在
  `.specrune/spec/`、`docs/`、`.agents/`、`plugins/*/skills/` 里 grep
  `RECENT SESSIONS|时间线|最近会话`（排除 `.specrune/.backup*`、`tauri-revive/`、`.specrune/tasks/`）
  已无「时间线属 stable」的残留陈述——只剩 F1/F2 两条 Go 测试注释（已单列）。`injection-chain.md`
  未提时间线，无需改。

- **AC6 未执行**：真实长会话的缓存复用率验证需要用户环境；按 dispatch 不作为 blocker。

- **稳定段消费面已逐条核查，无人假设 stable 含时间线**：
  - 非测试调用点只有 `core/internal/cli/context.go:212`（mode stable）与 `:223`（split）；
    `recordSessionSnapshot`（`:167-182`）只对 stable/split 取稳定段字节。时间线移出后「一次 record
    不再落会话快照」正是 `injection-runtime.md#round-snapshot-contract` 的对象定义（稳定段），无回归。
  - opencode `plugins/opencode/src/plugin.ts:851-905`（stable→system、volatile→messages）、
    pi `plugins/pi/src/extension.ts:1002-1065`（stable→sections、volatile→append-only 消息）、
    dsh `plugins/dsh/plugin.js:699-783`（split，volatile→runtime context）都同时消费 volatile，
    时间线仍可见（R2）；codex `core/internal/cli/codex_hook.go:95-107` 只注入静态指引与面包屑，
    从不注入 stable/volatile，claude 无注入。`grep RECENT SESSIONS plugins/` 零命中（只有技能文档
    里的「usually already injected」，与归属无关）。

- **Promote**: `DSH 易变 context 必须注册在 Number.MAX_SAFE_INTEGER（运行时快照最后一位），不得挂具名位置
  → .specrune/spec/plugins/dsh-plugin-conventions.md#volatile-context-order（新增锚点）`。
  依据：implement.md 第 6 步「如无冲突则补一行」在本次 diff 里未落（该步是条件句，规则目前只活在
  代码常量注释 `plugins/dsh/plugin.js:335-342` 与 node 用例里）；这条规则跨任务、长期、可验证、当前有效，
  按 decision-promotion 机制留给 `specrune-finish-work` 落笔，本轮不改规格（改规格会置红）。

- 非 finding（按本条记录，不上账）：
  - `volatile-context.test.mjs:48`、`specrune-task.test.mjs:473,532` 的 `getContextOrder: () => 1`
    在插件不再调用后已无消费点；保留与 DSH 真实 API 面一致，无害。
  - `.specrune/spec/sessions-memory.md:56` 的「实测注入段 462 字节」是更早、更长条目下的测量；
    本次单条实测 175–190 字节（两处 fixture 计数），新写的「约 300 字节」是量级表述，不同口径，
    不构成矛盾。
  - node 用例里复制的 DSH 具名位置表（`[100,110,115,120,200,210]`）会随 DSH 版本陈旧，但主断言
    `provider.order === Number.MAX_SAFE_INTEGER` 不依赖这份复制；测试注释已写明「不 import
    app.asar」，属 design 决策 4 的既定取舍，不记为 finding。
  - 工作树在本轮结束时与开始时一致：`git status --short` 同一组文件；本轮唯一写入是本文件。

### Round 2 — 2026-12-18

Diff: 工作树 vs HEAD，同样是 10 个任务文件；`git diff --shortstat`：163 insertions / 62 deletions
（R1 记录为 161/60，差值恰为 2 行，即 F1、F2 两条注释）。不含
`.specrune/tasks/archive/2026-12/12-10-derived-source-decoupling/review.md`——按 dispatch 是另一
会话的未提交改动，本次既未审也未改，`git status` 仍显示 `M`。
Reviewer: specrune-check
Candidate: green
Verdict: green
New: none
Verified: F1, F2

Notes:

- **F1/F2 验证（读 diff 定案：两条都是纯注释、零行为）**
  - F1：`sessionctx_render_test.go:166` 已是「只能走 volatile」，与实现（时间线只在
    `sessionctx.go:375`）和 `sessions-memory.md:42` 一致。
  - F2：`injection_invariants_test.go:101` 已改成 volatile 归属，R1 指出的「只进 stable」
    「保证稳定段非空」两处都不成立，fixture 保留、用例绿；后半句的遗留按 nit 记在 F2 的
    `R2 verified` 下，不上账。
  - **无连带改动**：R1→R2 全树 diff 增量 = 2 insertions / 2 deletions，且这 2 行正是上述两处；
    两文件其余内容与 R1 一致。`gofmt -l ./internal/specrune ./internal/cli` 无输出；两条对应用例
    在整包跑里均绿。

- **AC1 ✓（重读实现与测试）**：`RenderSessionStable`（`sessionctx.go:350-361`）不再调用
  `appendTimelineSection`；`RenderSessionVolatile` 在 `CURRENT TASK` 之后、`TASKS` 之前插入
  （`:375`），与 design 决策 2 一致。测试侧：`TestRenderSessionStableExcludesVolatile` 的 fixture
  带 `Timeline` 且 forbidden 含 `RECENT SESSIONS`；`TestRenderSessionVolatileExcludesStable` 的
  want 含 `## RECENT SESSIONS`；`TestRenderSessionVolatileIncludesRecentSessions` 反向再断言 stable
  无该段；另有「空时间线整段省略」「只留 1 条」以及两条「磁盘 → 渲染」
  （`TestAddSessionRecordAppearsInInjection`、`TestBuildSessionContextCarriesTimeline`）。

- **AC2 ✓（本轮亲自重做变异，非转述 R1）**：全部在 `/tmp` 的独立 worktree 里做，工作树零改动，
  事后 `git worktree remove --force` 已清理（`git worktree list` 只剩主树与既有 `tauri-revive`）。
  - A（旧实现 + 新测试）：HEAD worktree 只放入当前 `injection_invariants_test.go`，
    `go test -run '^TestStableSegmentSurvivesSessionRecordWithoutByteDrift$'` → FAIL 于
    `injection_invariants_test.go:192`「稳定段随会话记录发生字节偏移——…（issue #199）」
    （同轮 `:196` 亦红：旧实现的 volatile 里没有时间线）。
  - B（修复实现 + 新测试）：再放入当前 `sessionctx.go` → `ok specrune/internal/specrune 0.362s`。
  - B′（反向变异）：在副本的 `RenderSessionStable` 里、`appendPathsSection`（工作树 `:359`）之前
    加回 `lines = appendTimelineSection(lines, ctx)` → 同一用例红在同一条断言 `:192`；
    还原后副本 `sessionctx.go` 的 shasum `f3793a7458b73d80a7d1d94347529b6c200ba455` 与工作树
    逐字节相同，再跑绿。
  - 结论：闸门确实由「时间线离开 stable」决定，不是空断言；AC2 的「旧实现上该断言失败」成立。

- **AC3 ✓**：`plugins/dsh/plugin.js:342` 定义 `VOLATILE_CONTEXT_ORDER = Number.MAX_SAFE_INTEGER`，
  `:633` 用它注册；`grep getContextOrder plugins/` 只剩测试 stub，插件已无调用点。node 用例
  `volatile-context.test.mjs:98-108` 断言 `provider.order === Number.MAX_SAFE_INTEGER` 且大于具名
  位置最大值 210，绿。
  - DSH 运行时事实（本轮从装机 asar 重新抽取，非沿用 R1 结论）：
    `/node_modules/@deepseek-ai/dsh-system-prompt/lib/index.js:47-54` 的 `CONTEXT_ORDERS` 最大
    `WEB_SURFACE: 210`；`:282` 只在 `!Number.isFinite(context.order)` 时抛；`:104`/`:398` 的比较器
    是 `a.order - b.order`（同序时按 name）。故 `MAX_SAFE_INTEGER` 合法、在双精度下精确、且必在所有
    finite 位置之后。

- **AC4 ✓（既有失败豁免；失败集合与 dispatch 给的基线一致）**：
  - `./internal/specrune/`：仅 `TestAgentTextHasNoLiveLineAnchors`（主树专有的环境性失败）、
    `TestInstallSkillsUpdatesUnmodifiedOutdatedFile`、`TestInstallSkillsKeepsUserModifiedFile`。
  - `./internal/cli/`：dispatch 列的 5 条；并发跑那一轮里
    `TestUpgradeNpmChannelNpxTimeoutIsInjectedPerPlugin` 也红，单跑 `ok specrune/internal/cli 4.322s`，
    按 dispatch 属偶发，不记账。
  - `gofmt -l ./internal/specrune ./internal/cli` 无输出；规格闸门
    `go test -run '^TestSpecCheckGate' -count=1 ./internal/specrune/` 绿。
  - `plugins/dsh`：`node --test` = 259 tests / 255 pass / 4 fail，失败集合恰为 dispatch 列的四条
    （升级只跑 update…、researchFiles、sessionRecords、`locate.js` 状态档），与基线一致，**无新增失败**。

- **AC5 ✓**：两份规范都已改到位（`injection-chain-impl.md:52-60`、`:69-71`；
  `sessions-memory.md:40-44`、`:48-49`、`:96-99`）。在 `.specrune/spec/`、`docs/`、`.agents/`、
  `plugins/*/skills/` 里 grep `RECENT SESSIONS|时间线|最近会话`（排除 `.specrune/tasks/`、
  `.specrune/.runtime/`、`.specrune/sessions/`、`tauri-revive/`）已无「时间线属 stable」的规范陈述。
  `dsh-plugin-conventions.md` 确认原本没有 order 约定、本次也没加——按 R1 的 `Promote:` 留给
  `specrune-finish-work` 落笔（该文件不在 diff 里，本轮不改）。

- **AC6 仍未执行**：真实长会话的缓存复用率要在用户环境实测；按 R1 与 dispatch 不作为 blocker，
  记在此处以免被当成已验证。

- **R2 消费面（本轮重新 grep 确认）**：opencode `plugin.ts:895` 把 `volatile` 拼进 messages；pi
  `extension.ts:1039` 取 `mode=volatile`；dsh 走 `split` 的 volatile；claude `hookclaude.go:81` 在
  SessionStart 注入 stable、`:86` 在 UserPromptSubmit 每轮注入 volatile。时间线离开 stable 后仍逐轮
  可见，R2 不丢。
  （更正 R1 的两条记录：R1 写的「claude 无注入」不成立——claude 经 `hook-claude` 有注入；PRD
  「Confirmed Facts」表里 claude 那一行同样不准。结论不变：claude 的 hook 输出是 user 上下文，
  不废 system 前缀。）

- 非 finding（按本条记录，不上账）：
  - `core/internal/cli/session.go:142`「摘要行与注入 stable 段走 `RenderTimelineLines` 同一份实现」
    在本次归属改动后已陈旧（注入面是 volatile 了），但该文件不在本任务 diff 与审查范围、也不落在
    任何 AC 上，属 nit；改则一行（stable → volatile），要与不要由主会话定。
  - `core/internal/cli/context.go:93` 的 `--mode volatile` 帮助串仍只列「git/任务」，没提时间线；
    语义没错、只是不完整，且 `help_*_test.go` 可能钉住字符串。nit。
  - `.specrune/sessions/20261002T000002-d2f0.md:24` 仍写「`RenderSessionStable` 的
    `## RECENT SESSIONS` 段」——那是 2026-10-02 的历史流水，描述当时做了什么，不是对当前行为的
    声明；按 sessions-memory 的读侧定位不改为历史记录，不算 AC5 的残留陈述。
  - 工作树在本轮结束时与开始时一致（同样 10 个文件，`git status --short` 无新增变动）；本轮唯一
    写入是本文件。

### Post-round-2 fixes（main session）— 2026-12-18

按 Round 2 的「非 finding」清单修掉三条纯注释/帮助串与一处事实修正，零行为变化，待 Round 3 以读 diff 定案：

- `core/internal/cli/session.go:142`：注释「摘要行与注入 stable 段」→「注入 volatile 段」。
- `core/internal/cli/context.go:93`：`--mode volatile` 帮助串「仅易变项（git/任务）」→「仅易变项（git/任务/会话时间线）」。
- `core/internal/specrune/injection_invariants_test.go:101`：起点记录注释的后半句改成「给易变段一条有内容的时间线可比」（本用例变化的是任务清单，不是第二条记录）。
- PRD（issue 分节）与 `analysis.md`：claude 不是「无注入」——`hook-claude` 在 SessionStart 注入 stable、UserPromptSubmit 每轮注入 volatile
  （`core/internal/cli/hookclaude.go:81`、`:86`；`plugins/claude/settings.json`）。结论不变：hook 输出是 user 上下文，不废 system 前缀。

验证：`gofmt -l ./internal/cli ./internal/specrune` 无输出；
`go test ./internal/specrune/ ./internal/cli/ -run 'TestRenderSession|TestStableSegment|TestTimeline|TestHelp|TestContext'` 两包 `ok`。

### Round 3 — 2026-12-18

Diff: 工作树 vs HEAD，11 个任务文件（`git diff --shortstat` 排除归档 review：165 insertions /
64 deletions）：两份规范、`core/internal/cli` 两文件、`core/internal/specrune` 五个文件，
`plugins/dsh` 两文件。任务目录的 `prd.md` / `analysis.md` 是未跟踪文件，Post-round-2 的事实修
正不进 git diff 统计，按全文单独核对。不含
`.specrune/tasks/archive/2026-12/12-10-derived-source-decoupling/review.md`——按 dispatch 是另
一会话的未提交改动，本轮未审未改，`git status` 仍显示 `M`。
Reviewer: specrune-check
Candidate: green
Verdict: green
New: F3, F4
Verified: F1, F2（维持 R2 的 verified，本轮复核未被后续改动破坏）

Notes:

- **F1/F2 复核（先读 ledger，再对当前 diff）**
  - F1：`core/internal/specrune/sessionctx_render_test.go:166` 仍是「时间线是本仓自有的增强，
    只能走 volatile」，与实现（时间线只在 `sessionctx.go:375`）和 `sessions-memory.md:42` 一
    致；R2 之后该文件未再改。
  - F2：`core/internal/specrune/injection_invariants_test.go:101` 现为「一条起点记录：它只进
    volatile 的时间线，给易变段一条有内容的时间线可比。」——R2 的 verified 结论仍成立，R2 遗
    留的 nit（后半句「后来又写了一条」在本用例里没有对应动作）已按建议改掉，fixture 保留、用
    例逻辑未动；这是该文件 R2→R3 的唯一改动。

- **Post-round-2 fixes 四项（逐项读 diff / 读源码定案）**
  1. `core/internal/cli/session.go:142`：「注入 stable 段」→「注入 volatile 段」✓ 纯注释。
  2. `core/internal/cli/context.go:93`：帮助串改为「仅易变项（git/任务/会话时间线）」✓；同文件
     `:216` 的 volatile 分支注释（R1 时期改的）一并核对为「git / 任务 / 会话时间线」，与实现一
     致。帮助串没有被测试钉住（`grep 仅易变项` 只命中该行）。
  3. `injection_invariants_test.go:101`：见 F2 ✓。
  4. claude 事实：`core/internal/cli/hookclaude.go:81`（SessionStart → `stable`）、`:86`（其余
     事件 → `volatile`）与 `plugins/claude/settings.json`（SessionStart 的 startup/clear/compact
     + UserPromptSubmit）和修正后的表述一致；`analysis.md:251`、`:281-285` 已改，PRD 表格`:72`
     已改，issue #199 的 PRD 分节与本地 `prd.md` 逐字节一致。**但 PRD 的 Open Questions 段仍留
     「claude 无上下文注入」——第 4 项只完成一半，记 F3。**

- **AC1/AC2 ✓（重读实现与测试；被测实现的校验和与 R2 记录一致）**
  - shasum 对照：`sessionctx.go` = `f3793a7458b73d80a7d1d94347529b6c200ba455`（R1 记录的工作
    树值）、`plugin.js` = `df117fe0eccf7db9f8cb5716c45d794c87f1fbc2`（R1/R2 记录）——两处自
    R1/R2 变异验证以来逐字节未变，R2 的变异结论（旧实现上新用例红在
    `injection_invariants_test.go:192`）继续适用；fresh round 不重演 `Proof:`（按 skill 的
    Status 规则）。
  - `RenderSessionStable`（`sessionctx.go:350-361`）不再调 `appendTimelineSection`；时间线在
    `RenderSessionVolatile` 的 `:375`（`appendCurrentTaskSection` 之后、`appendTasksSection`
    之前）。`RenderSessionStable` 的调用点仍只有 `context.go:212`（stable）与 `:223`（split）。
  - 新用例 `TestStableSegmentSurvivesSessionRecordWithoutByteDrift`（`:144-199`）文本与 R2 一
    致，断言仍是「stable 逐字节不变 + volatile 必变」；周边用例（stable 禁用词含
    `RECENT SESSIONS`、volatile 反向断言、空时间线省略、只留 1 条、磁盘→渲染两条）本轮逐条重
    读，未被弱化。

- **AC3 ✓**：`plugins/dsh/plugin.js:342` 定义 `VOLATILE_CONTEXT_ORDER`、`:633` 用它注册；node
  用例（`volatile-context.test.mjs:98-108`）断言 `order === Number.MAX_SAFE_INTEGER` 且大于具
  名位置最大值 210。
- **AC4 ✓（既有失败豁免）**：
  - `go test ./internal/specrune/ ./internal/cli/`：失败恰为 dispatch 列的基线集合——specrune
    包 `TestAgentTextHasNoLiveLineAnchors`（主树环境性）、
    `TestInstallSkillsUpdatesUnmodifiedOutdatedFile`、`TestInstallSkillsKeepsUserModifiedFile`；
    cli 包 dispatch 列的 5 条（`TestUpdateSkillCopyDryRunPlanMatchesSkillsInstall`、
    `TestUpdateCreatesLandingDirForSkillAddedThisRun`、`TestUpgradeNpmChannelInstallsPluginsThroughNpx`、
    `TestUpgradeNpmChannelSkipsOrphanPluginState`、`TestUpgradeNpmChannelMissingNpxGivesManualCommands`）。
    本轮 `TestUpgradeNpmChannelNpxTimeoutIsInjectedPerPlugin` 未红。**无新增失败**。
  - `gofmt -l ./internal/specrune ./internal/cli` 无输出；`go vet ./internal/specrune
    ./internal/cli` 退出 0。
  - `plugins/dsh` 的 `node --test`：259 tests / 255 pass / 4 fail / 0 skipped，失败恰为 dispatch
    列的 4 条（升级只跑 update…、researchFiles、sessionRecords、`locate.js` 状态档），与基线一
    致，**无新增失败**。
- **AC5 ✓**：`injection-chain-impl.md:52-60`、`:69-71` 与 `sessions-memory.md:40-44`、`:48-49`、
  `:96-99` 已按新归属改写，形态与实现一致（volatile 清单里「最近一条会话摘要」的位置在
  CURRENT TASK 之后、任务清单之前）。grep `.specrune/spec/`、`docs/`、`.agents/`、
  `plugins/*/skills/` 的 `RECENT SESSIONS|时间线|最近会话`：无「时间线属 stable」的残留陈述
  （技能文档里的「usually already injected as RECENT SESSIONS」与归属无关）。
- **AC6 仍未执行**：真实长会话的缓存复用率要在用户环境实测；按 dispatch 不作为 blocker。

- **快照契约复核（时间线离开 stable 后是否丢观测）**：
  `injection-runtime.md#round-snapshot-contract` 的对象是「逐轮注入的稳定段
  （`RenderSessionStable`）；仅 `mode ∈ {stable, split}` 记录」，`recordSessionSnapshot`
  （`core/internal/cli/context.go:167-182`）也只对 stable/split 取稳定段字节——时间线移出后快照
  不再含时间线，正是该契约的对象定义，不构成回归。
- **消费面复核**：opencode `plugin.ts:895`（volatile → messages）、pi `extension.ts:1039-1047`
  （volatile → append 消息）、dsh `split`（volatile → runtime context）、claude
  `hookclaude.go:86`（UserPromptSubmit → volatile）都消费 volatile，时间线仍逐轮可见。

- 非 finding（按本条记录，不上账）：
  - `plugins/dsh/plugin.js:337-341` 常量注释把 98.5% 实测归属到「order 移到末尾」；design 决策
    3 已说明「order 只决定快照内部顺序，仍有一条未看清的路径」，注释用条件句表述、与 design 的
    （a）（b）理由一致，不记 finding。
  - `sessions-memory.md:48-49` 新加的「（同样在 stable 禁用词里）」与上句语义重复，正确但啰嗦；
    nit，本轮无改规范的权限。
  - `plugins/dsh/test/*.mjs` 里 `getContextOrder: () => 1` 的 stub 已无消费点（R1 已记）。
  - `prd.md` 与 issue 分节逐字节一致（`specrune task doc dsh-volatile-context-cache prd` 与本地
    diff 为空）。
  - 工作树在本轮结束时与开始时一致（同样 11 个任务文件 + 归档那条 `M`）；本轮唯一写入是本文件，
    未编辑任何代码、规范或任务制品。

### Post-round-3 fixes（main session）— 2026-12-18

按 Round 3 的 F3/F4 修掉两处文字，零行为变化，待 Round 4 以读 diff 定案：

- **F3 · `prd.md` Open Questions**：把「claude 无上下文注入」改成「claude 经 `hook-claude`
  注入 user 上下文（SessionStart→stable、UserPromptSubmit→volatile），不废 system 前缀」，
  与同文件宿主表及 `analysis.md` 一致；issue #199 的 prd 分节已用 `task doc --set` 重写并回读确认。
- **F4 · `core/internal/specrune/injection_invariants_test.go` 文件头**：「两条防回归闸门」改成
  「防回归闸门」，并注明前两条来自上游 #154/#595、第三条来自本仓 #199（本任务新增的用例）。

验证：`gofmt -l ./internal/specrune` 无输出；
`go test ./internal/specrune/ -run 'TestStableSegment|TestInjectedVolume'` → `ok`。

Round 4 说明：3 轮上限已显式延长 1 轮，只为这两处纯文字修正在提交前取得 fresh 确认，
避免把 PRD 的事实矛盾带进 issue 的最终版本。不再修任何其它内容。

### Round 4 — 2026-12-18

Diff: 工作树 vs HEAD，11 个任务文件（`git diff --shortstat` 排除归档 review：169 insertions /
68 deletions；R3 记录的 165/64 与本轮差值 +4/−4 恰为 F4 的文件头改动）。任务目录的 `prd.md`
是未跟踪文件，按全文核对。不含
`.specrune/tasks/archive/2026-12/12-10-derived-source-decoupling/review.md`——按 dispatch 是另
一会话的未提交改动，本轮未审未改，`git status` 仍显示 `M`。
Reviewer: specrune-check
Candidate: green
Verdict: green
New: none
Verified: F3, F4（本轮定案）；F1、F2 复核仍成立（状态不变）

Notes:

- **本轮是第 4 轮（主会话显式延长 3 轮上限）**，只验 Post-round-3 fixes 的两处文字并确认整体无
  新 blocker/major；未编辑任何代码、规范或任务制品，本轮唯一写入是本文件。

- **F1/F2 复核（先读 ledger，再对当前 diff）**
  - F1：`core/internal/specrune/sessionctx_render_test.go:166` 仍为「时间线是本仓自有的增强，
    只能走 volatile」，与实现（`appendTimelineSection` 的唯一调用点是 `sessionctx.go:375`，
    定义在 `:656`）和 `sessions-memory.md:42` 一致；R3 之后该行未改。
  - F2：`core/internal/specrune/injection_invariants_test.go:101` 仍为「一条起点记录：它只进
    volatile 的时间线，给易变段一条有内容的时间线可比。」；fixture 与用例逻辑未动，维持
    R2/R3 的 verified。

- **F3 verified**：本地 `prd.md:142-145` 与 issue #199 分节逐字节一致（`task doc` 输出 7538
  字节，`diff -u` 为空），旧句「claude 无上下文注入」已被「hook-claude 注入 user 上下文
  （SessionStart→stable、UserPromptSubmit→volatile），不废 system 前缀」取代；事实由
  `hookclaude.go:81`/`:86` 与 `plugins/claude/settings.json` 复核。证据见 F3 下的 `R4 verified`。

- **F4 verified**：`injection_invariants_test.go:3-8` 已改为泛称并注明第三条来自 #199，文件内
  三条用例（`:34`、`:90`、`:152`）与描述一致；证据见 F4 下的 `R4 verified`。

- **AC1–AC5 复核（本轮重读，不改结论）**
  - AC1 ✓：`RenderSessionStable`（`sessionctx.go:350-361`）不调 `appendTimelineSection`；
    `RenderSessionVolatile` 在 `CURRENT TASK` 之后、`TASKS` 之前调用（`:375`）。
  - AC2 ✓：新用例 `TestStableSegmentSurvivesSessionRecordWithoutByteDrift`（注释块 `:144` 起、
    func `:152`，用例至 `:199`，与 R3 记录同一范围）正文未变；被测实现 shasum 仍是
    `f3793a7458b73d80a7d1d94347529b6c200ba455`（R1/R2 变异验证时的工作树值），按 SKILL 的
    Status 规则 fresh round 不重演 `Proof:`。
  - AC3 ✓：`plugins/dsh/plugin.js` shasum `df117fe0eccf7db9f8cb5716c45d794c87f1fbc2` 与
    R1/R2/R3 一致；`:342` 常量、`:633` 注册；`volatile-context.test.mjs:98-108` 的用例不在
    node 失败集合里。
  - AC4 ✓（既有失败豁免）：见下条。
  - AC5 ✓：`injection-chain-impl.md:69-71`、`sessions-memory.md:40-44`、`:48-49`、`:96-99`
    已是新归属；grep `RECENT SESSIONS` 于 `.specrune/spec/`、`docs/`、`.agents/`、
    `plugins/*/skills/` 只剩规范里的新陈述与技能文档「usually already injected as RECENT
    SESSIONS」的无关句，无「时间线属 stable」残留。
  - AC6 仍未执行：真实长会话复用率要在用户环境实测（dispatch 不作为 blocker，与前几轮一致）。

- **测试与门禁（本轮亲自跑）**
  - `go test ./internal/specrune/ ./internal/cli/`：失败集合恰为 dispatch 列的基线——
    specrune 包 `TestAgentTextHasNoLiveLineAnchors`（主树 `tauri-revive/` 环境性）、
    `TestInstallSkillsUpdatesUnmodifiedOutdatedFile`、`TestInstallSkillsKeepsUserModifiedFile`；
    cli 包 `TestUpdateSkillCopyDryRunPlanMatchesSkillsInstall`、
    `TestUpdateCreatesLandingDirForSkillAddedThisRun`、`TestUpgradeNpmChannelInstallsPluginsThroughNpx`、
    `TestUpgradeNpmChannelSkipsOrphanPluginState`、`TestUpgradeNpmChannelMissingNpxGivesManualCommands`。
    `TestUpgradeNpmChannelNpxTimeoutIsInjectedPerPlugin` 在整包并发那轮红，单跑
    `ok specrune/internal/cli 4.332s`，按 dispatch 属偶发，不记账。**无新增失败。**
  - `gofmt -l ./internal/specrune ./internal/cli` 无输出；`go vet ./internal/specrune
    ./internal/cli` 退出 0。
  - 规格闸门 `go test -run '^TestSpecCheckGate' -count=1 ./internal/specrune/` → `ok`。
  - `plugins/dsh` 的 `node --test`：259 tests / 255 pass / 4 fail / 0 skipped，失败恰为 dispatch
    列的 4 条（升级只跑 update…、researchFiles、sessionRecords、`locate.js` 状态档），与基线
    一致，**无新增失败**。

- 非 finding（按本条记录，不上账）：
  - `injection_invariants_test.go:8` 的 `//注入体量会被…` 在 `//` 后缺空格，是 HEAD 既有格式，
    主会话这轮只改前 5 行、未顺手修；纯格式、零行为。
  - 同一文件头新句「前两条源于上游的真实教训（#154 / #595），第三条来自本仓 #199：注入体量
    会被『没人测就慢慢烂』地长上去，而前缀一断整段缓存从头失效」——冒号后的两句混着概括三条
    性质，读起来像只解释第三条；属措辞，正确性无误。
  - `plugins/dsh/plugin.js:337-341` 注释「29 万 token 的会话改一个字符即全量重算（111 秒）」
    与 PRD 实测的两段口径不同（111 秒是改前 164,960 token 的实验；29 万 token 是改后复用
    98.5% 的真实会话）；R1–R3 已判非 finding，本轮不改。
  - 工作树在本轮结束时与开始时一致（11 个任务文件 + 归档那条 `M` + 未跟踪的任务目录）；
    本轮唯一写入是本文件。
