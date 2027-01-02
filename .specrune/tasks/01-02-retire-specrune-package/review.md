# Review ledger

## Findings

### F1 · major · .specrune/spec/core/storage-guidelines.md:21
Evidence: HEAD 为 `验证：go test ./internal/specrune ./internal/fslock（快照索引并发与锁断言）。`，本轮改成 `验证：go test ./internal/fslock（快照索引并发与锁断言）。`；但节内正文（同文件 line 19）写「见 `core/internal/session/snapshot.go` 与相关并发测试」，而并发用例 `TestSnapshotIndexConcurrentWriters` 在 `core/internal/session/snapshot_concurrent_test.go`（`internal/fslock` 只有 3 个普通锁用例）。验证命令指向不含所声称并发断言的包，应改为 `go test ./internal/session ./internal/fslock`。
- R1 open: 证实映射错误（描述中的并发断言在 internal/session，新命令漏掉该包）。

### F2 · major · .specrune/spec/sessions-memory.md:193
Evidence: 原 `验证：go test ./internal/specrune（单代读路径与排序投影断言）。` 被改成 `go test ./internal/session（单代读路径与排序投影断言）。`；节内（line 189）描述「时间线只聚合 `.specrune/sessions/<id>.md`，按 created 稳定排序投影 `#N`」。这些用例随 57 个测试文件从 specrune 迁入 `core/internal/cli`：`TestTimelineOrdersRecordsByCreated`、`TestTimelineIgnoresUnconvertedJournal`、`TestTimelineParsesRecordFields`（`core/internal/cli/timeline_test.go`）；`core/internal/session` 下无任何测试调用 `AllTimelineEntries`。应指向 `./internal/cli`（或 `./internal/cli ./internal/session`）。
- R1 open: 人工归口把随迁到 cli 的时间线断言指到了 internal/session。

### F3 · major · .specrune/spec/consistency.md:225
Evidence: 原 `验证：go test ./internal/specrune（面包屑路由契约断言，见 req:breadcrumb-routing#breadcrumb-routing）。` 被改成 `go test ./internal/spec（...）。`；面包屑契约测试全部在 `core/internal/cli`（`breadcrumb_content_test.go`、`breadcrumb_skip_test.go`、`breadcrumb_taskslot_test.go`、`workflow_test.go`，均由 `internal/specrune` 迁入），`core/internal/spec` 无任何 breadcrumb/路由相关断言（仅 anchor-duplicate 等通用引用检查）。应指向 `./internal/cli`。
- R1 open: 人工归口把随迁到 cli 的面包屑契约断言指到了 internal/spec。

### F4 · minor · .specrune/spec/core/ipc-protocol.md:39
Evidence: 正文仍写「DTO 对跨包重复类型必须用类型别名指向 `specrune` 的定义，禁止复制同名字段」——`specrune` 包已删除，别名定义实际在数据层（`core/internal/ipc/methods.go:81` `type SessionRecordResult = session.SessionRecordResult` 等指向 `session`）。属于「已退役包仍被描述为定义归属/组件」的规格残留，应改为指向 `session` 等数据层包。
- R1 open: 残留的包职责描述（PRD 要求 live spec 不再提 `specrune` 包）。

### F5 · minor · npm/cli/lib/installer-core.mjs:287（及 :292、:627；npm/cli/test/global-cli.test.mjs:236）
Evidence: 仍写 `core/internal/specrune/manifestprune.go` / `installchannel.go` / `manifestprune_test.go`。另 `.gitignore:42`、`.agents/skills/specrune-board/assets/specrune-board.html:946` 与内嵌副本 `core/internal/install/assets/skills/specrune-board/assets/specrune-board.html`（受 `core/internal/install/testdata/channel-skill-hashes.txt` 哈希夹具约束）同样存留旧路径。均为预存陈旧注释，不在本任务 PRD 声明的 live spec / 模板范围内。
- R1 deferred: 超出本任务范围（PRD 只收口 live spec 与指定模板），且内嵌技能资产需同步哈希夹具，建议另立清理。

## Rounds

### Round 1 — 2027-01-02
Diff: working tree vs HEAD (75c7bc6e)
Reviewer: specrune-check
Candidate: red
Verdict: red（主会话确认：F1–F3 major 需修，F4 minor 一并修；F5 范围外 deferred）
New: F1, F2, F3, F4, F5
Verified: none

Checks:
- `core/internal/specrune` 已删（60 个文件：3 源 + 57 测试）；`core/internal` 内 `"specrune/internal/specrune"` import 与 `specrune.X` 限定符零残留。
- 3 个包装源文件（task_lifecycle.go / ops.go / rename.go）与 HEAD 逐字节一致（仅 package 行改为 `package cli`）。
- 57 个测试中 53 个作为新文件迁入 cli，逐字节对比 HEAD 仅 3 个有差异：breadcrumb_content_test.go（1 行注释）、fill_tracker_test.go（`writeTrackerConfig`→`writeFillTrackerConfig`）、speccheck_gate_test.go（路径/注释与 `./internal/cli/` 断言）；另 3 个与 cli 同名合并（projectdisabled_test.go、protocol_test.go、workflow_receipts_test.go）均纯增量、未删改原有用例；`plugin_sources_test.go` 在 HEAD 仅含重复助手 `readPluginFile`（无 `func Test*`），删除合理。
- 全仓 `func Test*` 名集合与 HEAD 完全一致（1837 = 1837）；合并文件 projectdisabled/protocol/workflow_receipts 未丢任何用例，`sectionBetweenStrict` 与旧 `sectionBetween` 同体。
- `Taskfile.yml:97` 与 `TestSpecCheckGateNamesMatchRunnerRegex` 均指向 `./internal/cli/`（-run/-count=1 同行）；`TestSpecCheckGate*` 实测绿。
- `archtest/direction_test.go` 已删 `specrune` 条目与 `cli→specrune`、`decisions→specrune` 边；`size_test.go` 未动（cli 两项文件 + cli 包豁免保留）。
- live spec：42 文件 +242/−242，全部为逐行替换；`internal/specrune` 在 `.specrune/spec/` 计数 0；deferred 锚点（RecordStartState、DefaultWorkflowMD、DefaultPRDContent、disk/io.go、paths.go/platform.go、workflow-surface-consistency 的 project）均已落位。
- 模板改动最小且必要：`.pi/agents/specrune-check.md` 与 `plugins/pi/agents/specrune-check.md` 镜像同步（agents_consistency_test 断言镜像一致），`.codex/agents/specrune_research.toml` 与其他平台 research 模板已用的 `internal/service/context.go` 对齐；父任务 prd AC#3 已补 cli 豁免例外。
- 实测：`go test -count=1 -run '^(TestSpecCheckGate|TestDispatchCoversEveryRootCommand|TestInternalImportDirection|TestSourceFileSizeLimit|TestOnlyOneGoModule|TestSubagentTemplatesLoadRoleSkill|TestResearchAgentEvidenceCardConsistency|TestProtocolContractDocument|TestTaskSetStatusCanceledUnbindsWithoutCompleting|TestFinishMakesCompletedBreadcrumbReachable)$' ./internal/cli ./internal/archtest` EXIT=0；`go vet ./...` EXIT=0；`gofmt -l core` 空；`./bin/specrune.exe specs --check` EXIT=0（11,952,640 字节）。

---

### F6 · major · .specrune/spec/core/package-symmetry.md:20
Evidence: 该行由 HEAD `验证：go test ./internal/specrune ./internal/cli（底单回填、加权编排与拼错告警断言）。` 改成 `验证：go test ./internal/cli（底单回填、加权编排与拼错告警断言）。`——退役 `specrune` 后没有补上承接「加权编排」断言的包。加权轮转逐位序/纯轮转退化用例在 `core/internal/session/compile_research_priority_test.go`（`TestInterleaveGroupsPureRoundRobin`、`TestCompileResearchPriorityThroughput`），`core/internal/cli` 无 interleave/加权断言（`context_compile_test.go` 只测 `--package` 接线、预算与告警）。同节（:28）与 :34、:46 及 `.specrune/spec/injection-chain.md:116` 均已写 `./internal/session`，本条与自身节内陈述不一致。应与 F1/F2/F3 同类：改为 `go test ./internal/cli ./internal/session`。
- R2 open: fresh check 发现（修复轮引入/遗漏的同类错归，验证命令缺 `./internal/session`）。

### F7 · minor · .specrune/spec/guides/agent-plugin-contract.md:20
Evidence: 正文仍写「**协议版本：`1`**（`core/internal/disk/protocol.go` 的 `specrune.ProtocolVersion`，唯一来源）」。`core/internal/disk/protocol.go` 的包名是 `disk`，常量是 `disk.ProtocolVersion`，`package specrune` 已不存在（`grep -rln '^package specrune' core/` 为空）。属于 F4 同类的「live spec 仍把不存在的 `specrune` 包写成符号归属」，PRD 要求 live spec 的旧符号引用改到实际包/文件。
- R2 open: 确认非本轮引入（HEAD 即如此），但同属退役包残留，建议本轮顺带把限定符改成 `disk.ProtocolVersion`（一 token 改动）。

> 记账说明：本 ledger 只增不改，Round 2 的 finding 事件（F1–F4 的 `R2 verified`、F5 维持 `deferred`）与 Round 2 记录统一追加在下方；F6/F7 为 Round 2 新增。

### F1 · R2 verified
- R2 verified: `.specrune/spec/core/storage-guidelines.md:21` 现为 `验证：go test ./internal/session ./internal/fslock（快照索引并发与锁断言）。`，与同节 :19「并发测试」所指 `core/internal/session/snapshot.go` 对齐；`TestSnapshotIndexConcurrentWriters` 实测在 `core/internal/session/snapshot_concurrent_test.go:59`。无行为改动，读 diff 结案。

### F2 · R2 verified
- R2 verified: `.specrune/spec/sessions-memory.md:193` 现为 `验证：go test ./internal/cli（单代读路径与排序投影断言）。`；断言实际在 `core/internal/cli/timeline_test.go:179`（`TestTimelineOrdersRecordsByCreated`）与 `:307`（`TestTimelineIgnoresUnconvertedJournal`），`core/internal/session` 无对应用例。无行为改动，读 diff 结案。

### F3 · R2 verified
- R2 verified: `.specrune/spec/consistency.md:225` 现为 `验证：go test ./internal/cli（面包屑路由契约断言，见 req:breadcrumb-routing#breadcrumb-routing）。`；面包屑断言在 `core/internal/cli/breadcrumb_content_test.go`、`breadcrumb_skip_test.go`、`breadcrumb_taskslot_test.go`（R1 证据），`core/internal/spec` 无 breadcrumb 断言。无行为改动，读 diff 结案。

### F4 · R2 verified
- R2 verified: `.specrune/spec/core/ipc-protocol.md:39` 现为「DTO 对跨包重复类型必须用类型别名指向数据层（`session`）的定义」，与 `core/internal/ipc/methods.go:81/88/89` 的 `= session.…` 别名一致；该文件不再出现 `specrune` 包归属描述。无行为改动，读 diff 结案。

### F5 · R2 deferred（维持）
- R2 deferred: 范围未变（PRD 只收口 live spec 与指定模板；npm 侧注释与内嵌技能资产需同步哈希夹具），维持 R1 的 deferred 结论。

## Rounds

### Round 2 — 2027-01-02
Diff: working tree vs HEAD (75c7bc6e)
Reviewer: specrune-check
Candidate: red
Verdict: red（主会话确认：F1–F4 verified；新 F6 major 一行漏改、F7 minor 一并修）
New: F6, F7
Verified: F1, F2, F3, F4
Deferred: F5（维持）

Checks:
- 修复方未在 `review.md` 追加 `Fix1 fixed:` 记录（ledger 中无 fix 事件），本轮直接按当前工作区核实 F1–F4 目标行，均与自报一致（均为无行为改动的规格句，按 skill「读 diff 结案」）。
- 修复方自报的 4 处额外修改逐条独立核实，均正确：
  - `sessions-memory.md:92`（`#worktree-path-criteria`：唯一写入点 `RecordStartState` / `MainWorktreeRoot`）→ `./internal/cli`；`grep -rl 'RecordStartState\|MainWorktreeRoot' core/internal --include='*_test.go'` 只命中 `cli/{start_worktree,task_worktree,worktree}_test.go`，无 project 侧用例，去 `./internal/specrune` 后不再列 project 正确。
  - `sessions-memory.md:177`（转换逐字保留、排序、幂等与坏块保留）→ `./internal/cli ./internal/project`；`cli/import_flow_test.go`、`cli/import_legacydirs_test.go`、`cli/timeline_test.go` 与 `project/legacyjournal_test.go`（`TestLegacyJournalConversionVerbatimBody`/`Idempotent`/`SkipsBadBlocks`/`RetainsBadBlockFiles`）、`project/legacyroot_test.go` 覆盖全部断言。
  - `injection-runtime.md:153`（内建兜底与模板哈希）→ `./internal/cli ./internal/session`；内建兜底/缺块回退在 `core/internal/session/workflow_delegated_test.go:69/96/150`，模板哈希在 `core/internal/cli/workflow_describe_test.go:63`、`workflow_sync_test.go:130-147`。
  - `core/package-symmetry.md:28/:36`（:28 与 :36 两处 + :34 测试清单）→ `./internal/cli ./internal/session`；:34 点名的 `core/internal/session/compile_research_priority_test.go` 与 `core/internal/cli/context_compile_test.go` 均存在，断言分布与两包一致：正确。但同文件 :20 漏补 `./internal/session`（见 F6）。
- 全量机械核对（脚本）：把 `.specrune/spec/**.md` 每条 `验证：go test …` 中的 `Test*` 名与 `core/internal/<pkg>/*_test.go` 路径，与实际 `func Test*` 定义包比对——1 处报错为解析假阳性（`task-lifecycle.md:86` 命令本身就含 `./internal/task/status_predicate_test.go` 与 `./internal/cli/task_canceled_test.go`），无真实错归。
- 旧命令→新命令包集合比对：仅 2 条「丢失非 specrune 包」命中，均为行尾反引号解析假阳性（`guides/platform-registry.md`、`task-validate-contract.md`），已人工确认其断言在 `./internal/cli`。
- 节内提及 `core/internal/<pkg>` 但验证命令未列该包的 15 处候选逐条抽查（`injection-chain-impl.md:29/130/138`、`core/workflow-templates.md:169`、`breadcrumb-routing.md:292`、`task-workflow.md:200`、`core/disk-format.md:101`、`core/storage-guidelines.md:69`、`core/cli-command-surface.md:51`、`core/directory-structure.md:33`、`guides/agent-plugin-contract.md:36`、`architecture.md:12`、`engineering.md:32`）：均为「实现位置/源码引用」而非「测试断言归属」，验证命令覆盖成立。
- live spec 无 `internal/specrune`（`grep -rn 'internal/specrune' .specrune/spec/ | wc -l` = 0）；`package specrune` 在 `core/` 下已零定义；`specrune` 其余出现均为产品名/npm 包名/可执行名，属应当保留。
- 实测：`./bin/specrune.exe specs --check` EXIT=0（「规格引用校验通过：没有悬空引用，也没有未被 index 收录的孤儿规范文件」，57 文件 / 520.2 KB / 6426 行）；`cd core && go test -count=1 -timeout 180s -run '^TestSpecCheckGate' ./internal/cli` 18 passed EXIT=0；`TestSpecCheckGate|TestDispatchCoversEveryRootCommand|TestInternalImportDirection|TestSourceFileSizeLimit|TestOnlyOneGoModule` 于 `./internal/cli ./internal/archtest` 4 passed EXIT=0。
- 工作区未提交文件与 R1 一致（57 个迁移测试为 untracked 新增，`core/internal/specrune/*` 为删除），本轮只读、未改任何代码/规格。

---

### F6 · R3 verified
- R3 verified: `.specrune/spec/core/package-symmetry.md:20` 现为 `验证：go test ./internal/cli ./internal/session（底单回填、加权编排与拼错告警断言）。`，与同节 :28/:36/:46 及 `injection-chain.md:116` 一致；加权编排断言实际在 `core/internal/session/compile_research_priority_test.go:24`（`TestInterleaveGroupsPureRoundRobin`）与 `:58`（`TestCompileResearchPriorityThroughput`），`/internal/session` 5 个优先编排用例实测 5 passed EXIT=0。无行为改动，读 diff 结案。

### F7 · R3 verified
- R3 verified: `.specrune/spec/guides/agent-plugin-contract.md:20` 现为 `` `disk.ProtocolVersion`，唯一来源）。 ``（:19 为其所在括号的起始行）；`core/internal/disk/protocol.go` 为 `package disk`，`:10` `const ProtocolVersion = 1`，全仓唯一非测试定义（调用点 `cli/doctor.go:55`、`cli/hookserve.go:63` 均写 `disk.ProtocolVersion`）。无行为改动，读 diff 结案。

### F5 · R3 deferred（维持）
- R3 deferred: 范围与 R1/R2 相同（PRD 只收口 live spec 与指定模板；npm 侧陈旧注释与内嵌技能资产需同步 `channel-skill-hashes.txt` 夹具），维持 deferred。

## Rounds

### Round 3 — 2027-01-02
Diff: working tree vs HEAD (75c7bc6e)，本轮起点为 Round 2 结束后工作区
Reviewer: specrune-check
Candidate: green
Verdict: green（主会话确认：F1–F4/G6/F7 verified，F5 范围外 deferred，无 open/fixed 残留）
New: none
Verified: F6, F7
Deferred: F5（维持）

Checks:
- 本轮改动范围确认为 2 行：按 mtime 比对，Round 2 写 `review.md`（1798905896）之后仅 `.specrune/spec/core/package-symmetry.md` 与 `.specrune/spec/guides/agent-plugin-contract.md` 被修改（1798906105），其余 spec/代码/模板/任务工件时间戳均早于 Round 2；与修复方自报「只改这两行」一致。
- 两文件 vs HEAD 逐行 diff 复核（`git diff -U0` 块头）：`package-symmetry.md` 6 处改行（:20、:26、:28、:34、:36、:46），除 :20 外其余 5 处均为 Round 1/Round 2 已核过的 `internal/specrune → internal/session|cli` 替换；`agent-plugin-contract.md` 5 处改行（:20、:36、:92、:206、:213），仅 :20 为本轮新增（`specrune.ProtocolVersion` → `disk.ProtocolVersion`），另 4 处为已核过的包路径替换。
- 格式/引用：`disk.ProtocolVersion` 行内代码完整且不与换行交叉（`:19` 末尾为 `的`，`:20` 起为完整 backtick 跨度）；`./bin/specrune.exe specs --check` EXIT=0（57 文件 / 520.3 KB / 6426 行，无悬空引用、无孤儿规范）。
- 残留扫描：`.specrune/spec/` 与三处代理模板中 `internal/specrune` 计数 0、`` `specrune.<Symbol> `` 计数 0；`core/` 下 `^package specrune` 计数 0。
- 实测：`go test -count=1 -run '^TestSpecCheckGate' ./internal/cli/` 18 passed EXIT=0；`go test -count=1 -run 'TestInterleaveGroupsPureRoundRobin|TestCompileResearchPriorityThroughput|TestCompileResearchPriorityTypoWarns|TestCompileAdoptsLatestDispatchPriority|TestDispatchBlankDoesNotInheritStalePriority' ./internal/session/` 5 passed EXIT=0；`go test -count=1 -run TestProtocolContractDocument ./internal/cli/` 1 passed EXIT=0。
- 本轮为只读 fresh check，唯一写入为本 `review.md`；无新 finding，既有 blocker/major 全部终端态（F1–F4、F6 verified；F5 deferred）。
