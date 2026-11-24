# 清单坏行静默跳过：validate / compile / list-context 三处补可见性

## Goal

implement/check.jsonl 里格式坏的行——非法 JSON、没有 `file`/`path` 键——在三处被静默丢弃：`task validate` 只数合法条目、`context compile` 的 `readManifest` 直接 `continue`、`task list-context` 不显示。手改清单写错一行，没有任何命令会说出来。

改为：读清单时把被跳过的行连同原因标记出来（`ContextEntryRow.Skipped`），`task validate` 报问题、`context compile` 写进 `res.Warnings`（stdout / 快照，**不**走「规范清单未能读取」的 prompt 头）、`task list-context` 列出来、`doctor` 报 error。合法条目的行为逐字节不变。

## Confirmed Facts

- `readManifest`（`core/internal/specrune/context.go:539-582`）四处 `continue`：空行 :550、坏 JSON :552-553、`_example` :556-557、无 `file`/`path` :560。只有前两类是「用户写错了」，`_example` 是模板种子行、空行无信息。
- `ReadContextFile`（`core/internal/specrune/task.go:464-493`）同样逻辑，注释「坏行跳过而不是让整个清单失效」——跳过是对的，但跳过的事实没有带出来。
- `readManifest` 唯一调用点 `context.go:364`：`manifestEntries, warns := readManifest(...)`；`warns` 进 `manifestWarnings`（:366），在 :458-462 被冠以「规范清单**未能读取**，本次只注入了任务产物上下文」头放进 prompt——对坏行是误标（其余条目照常注入）。
- `res.Warnings` 三通道已由 #133 接通：stdout `warnings`（`ipc/methods.go` omitempty）、快照 `warnings`、Codex 头计数。
- `RealEntries`（`task.go`）过滤 `Example || Skipped != "" || File == ""`，是 `ValidateProject`（`ops.go:455-469`）、`doctor.go:100-110`、`ContainsContextEntry`（`ops.go:51-62`）、`CuratedEntryCount`（`store.go:318-327`）、`list-context`（`cli/task.go`）的统一入口；`TaskSummaryOf` 的 `contextCnt` 不走它（见 Out of Scope 的订正）。
- `ValidateProject` 对每个清单只做两件事：`ReadContextFile` 出错报「读取失败」、`len(RealEntries(rows)) == 0` 报「没有未整理的条目」。1 条合法 + N 条坏行恒绿。
- `doctor.go:97-110` 已检查「manifest 引用悬空」（file 指向不存在的文件 → error），注释写「context compile 对缺失文件是静默跳过」——自 #133 起已失实，顺手改。没有任何地方检查坏行。
- `task add-context` 的写路径（`cli/task.go:1343/1409/1466`）只写合法行；坏行只来自手改。
- `_example` 行：`ReadContextFile` 以 `Example: true` 保留，`readManifest` 直接丢——两者一致不算坏行。

## Requirements

- **R1** `ContextEntryRow` 加 `Skipped string \`json:"-"\``（非空 = 该行被跳过及原因），`ReadContextFile` 对坏 JSON 行与无 `file`/`path` 行不再 `continue`，而是追加 `Skipped` 行（`Example` 行、空行照旧不带出）。`RealEntries` 排除 `Skipped != ""`。行号从 1 计另存 `Line int`（`json:"-"`），`Skipped` 存纯原因（含原文前 40 字，不含行号）——R2/R3/R4 的文案都要「行号：原因」分离。
- **R2** `ValidateProject`：每个清单若有 `Skipped` 行 → 追加问题「<name> 有 N 行被跳过（格式坏了，没有生效）：<行号>：<原因>；…」；合法条目的 `file` 在仓库里不存在 → 追加问题「<name> 引用了不存在的文件：<file>（第 k 行）」（与 `doctor.go:107-109` 同判据，用户 2026-11-24 批准）。
- **R2a** 存在性检查用 `repoFileExists(repoRoot, file)`（doctor 已有的辅助，同包），不读文件内容。
- **R3** `readManifest` 返回值加一类「行级告警」：坏 JSON 行与无 `file`/`path` 行各产出一条，`CompileContext` 把它们追加进 `res.Warnings`（文本 `清单 <agent>.jsonl 第 k 行未生效：<原因>`），**不**进 `manifestWarnings`。
- **R4** `task list-context`：每个清单的输出加 `skipped` 数组（`{line, reason}`），text 模式在条目后列出；`count` 仍只数合法条目。
- **R5** `doctor`：活跃任务清单有 `Skipped` 行 → error（与「引用悬空」同级），注释改掉「静默跳过」的失实句。
- **R6** 规格同步：`backend/disk-format.md` 清单节补「坏行跳过并在 validate / compile / list-context / doctor 可见」；`task-validate-contract.md` 校验项加坏行；`injection-chain-impl.md` readManifest 一行补「坏行 → res.Warnings」。

## Acceptance Criteria

- [ ] AC1 `task_test.go`：`ReadContextFile` 对「合法 + 坏 JSON + 无 file 键 + _example + 空行」的夹具返回 4 行（1 合法、2 `Skipped` 带行号、1 `_example` 行照旧保留），`RealEntries` 恰 1 行、`SkippedEntries` 恰 2 行。
- [ ] AC2 `ops_test.go`：`ValidateProject` 对 1 合法 + 2 坏行的 implement.jsonl 报 1 条问题含「2 行被跳过」与两个行号；对 1 条合法但 `file` 不存在的清单报 1 条「引用了不存在的文件」；全合法且文件存在的清单不新增问题；既有 `TestValidateProject*` 全绿。
- [ ] AC3 `compile_admission_test.go`：坏行 → `res.Warnings` 含「implement.jsonl 第 k 行未生效」、`manifestWarnings` 对应的 prompt 头**不**出现（Block 不含「未能读取」）、合法条目照常注入且 Block 字节与无坏行时相同。
- [ ] AC4 `task_output_slim_test.go`：`list-context --json` 含 `skipped` 数组与正确 `count`；text 模式列出被跳过的行。
- [ ] AC5 `doctor_test.go`：坏行 → 1 条 error 含行号；规格三处更新且 `specs --check` 通过；全量 `go test ./...` 在 Windows 与 Linux CI 全绿。

## Deliverables

1. 读层：`core/internal/specrune/task.go`（`ContextEntryRow.Skipped`、`ReadContextFile`、`RealEntries`、`SkippedEntries` 辅助）。
2. 四个入口：`ops.go` ValidateProject、`context.go` readManifest + CompileContext、`doctor.go`、`cli/task.go` list-context。
3. 测试与规格：AC1–AC5 对应测试；`disk-format.md`、`task-validate-contract.md`、`injection-chain-impl.md`。

## Out of Scope

- 修坏行（自动改写清单）——只报告，不代改。
- `_example` 行的语义、`add-context` 的写入校验（`TestTaskAddContextBatchRejectsBadShapes` 已覆盖）。
- 把行级告警写进 prompt 正文——`injection-runtime.md` 的「告警要进 prompt 正文」只对「整份清单读不到」成立；单行坏掉不改变子代理拿到的上下文完整性判断，走 stdout / 快照即可。
- `store.go` / `ContainsContextEntry` 的展示——它们经 `RealEntries` 自动正确，不需要单独显示坏行。`TaskSummaryOf` 的 `contextCnt` 不经 `RealEntries`：坏行在返回值里会被数进计数，已改为只数生效行（`countEffectiveRows`，种子行照旧计入以保持看板口径）。

## Open Questions

- 无。三处入口与改法由 Confirmed Facts 定死；行号口径（1 起）与 `_example` 不算坏行已决定。
