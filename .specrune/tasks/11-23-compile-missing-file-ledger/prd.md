# context compile 对清单里不存在的文件：补 stdout 告警

## Goal

implement/check.jsonl 里格式正确、但磁盘上不存在的 `{"file": …}` 条目，`context compile` 目前只在快照 `dropped` 里记账，stdout 单行 JSON 的 `warnings` 键不出现，Codex 头也不计数。主会话看不到「有一条规范没进上下文」，只能去翻快照文件。

改为：在记 `Dropped` 的同一分支同时追加一条 `res.Warnings`，复用同一段原因文本。不新增 stdout 键、不碰 `readManifest`、不改变任何已存在文件的注入行为。

## Confirmed Facts

- 丢弃点唯一：`materializeFile` 读不到 `return nil`（`core/internal/specrune/context.go:812-816`）→ `materializeCandidate` 返回 nil（:802-803）→ `CompileContext` 的 `len(items)==0` 分支记 `DroppedEntry` 后 `continue`（:392-401）。该分支**没有** `res.Warnings = append`。
- 原因文本已由 `materializeFailureReason`（:612-647）给出：`<声明 reason>（路径不存在——清单里写的路径可能错了）`，满足 `injection-runtime.md:279-281`「丢弃原因不得沿用清单声明的 reason」。
- 传播链已就位、零改动即生效：`res.Warnings` → `ContextCompileOut.Warnings`（`core/internal/cli/context.go:397`，`json:"warnings,omitempty"` 见 `core/internal/ipc/methods.go:178`）→ stdout；→ `SnapshotRecord.Warnings`（`context.go:507`）→ 磁盘 `warnings` 键（契约 `backend/disk-format.md:290`）；→ Codex 头 `warnings=%d`（`core/internal/cli/codex_hook.go:186`）。
- 受控实验（HEAD 构建）：合法 ghost 条目 → `dropped` 1 条、stdout 恰好 role/task/context/snapshotId 四键、快照无 `warnings` 键、stderr 空。
- 既有锁：`TestDroppedReasonTellsTruthAboutMissingFile`（`core/internal/specrune/compile_admission_test.go:122-150`）只断言 `Dropped`，不断言 `Warnings`；`TestManifestMissingWarnsInResultBlockAndSnapshot`（:233-278）是「告警要落快照」的先例；`TestContextCompileDefaultBudgetUnchanged`（`core/internal/cli/context_compile_test.go:276-299`）锁 stdout 不多出 `bytes`/`budget`/`budgetDrops` 键。
- 去重在物化之前（`context.go:373`），所以放在 :392 分支的告警不会对重复路径双报。
- 任务产物候选 `artifactCandidates`（:698-724）先 `fileExists` 再入列，缺失的 design/implement 不会到达 :392——只有 prd.md 的任务**不会**因此多出告警。
- `res.Hash`/`Stable` 只对 `Block` 做 sha256（:477-484），不受 Warnings 影响。
- 规范原文：「req:injection-chain#injection-snapshot 的差异化承诺是「回答为什么某条规范没被注入」」（`.specrune/spec/injection-runtime.md:274`）；物化失败表格只要求 `Dropped.Reason`，未要求 Warnings（`backend/injection-chain-impl.md:129`，且该行引用的 `:363` 已过期）；「compile 的非致命问题 → `warnings` 键」有先例（`injection-chain.md:229`、`backend/package-symmetry.md:42`）。
- 坏 JSON 行与无 `file`/`path` 键的行在 `readManifest`（:552-562）静默 `continue`，`ValidateProject`（`ops.go:455-468`）与 `ReadContextFile`（`task.go:480-490`）同一盲区。

## Requirements

- **R1** `context.go:392-401` 的 `len(items)==0` 分支：先算 `reason := materializeFailureReason(repoRoot, c)`，同一字符串既写 `DroppedEntry.Reason` 又写 `res.Warnings`。
- **R2** 告警文本形态对齐既有 :908「对象 + 发生了什么 +（原因）」：`清单条目未注入 <Rel>：<reason>`；不再重复声明 reason（`reason` 里已含）。
- **R3** 不新增 stdout 键（只走 `warnings`），不新增快照键，不改 `DroppedEntry` 形态，不改 `readManifest`。
- **R4** 已存在文件的注入结果、字节数、Hash 逐字节不变；清单全部存在时 `warnings` 键仍不出现。
- **R5** 规范同步：`backend/injection-chain-impl.md` 物化失败表格那一行补「事实进 `res.Warnings`」，并把过期行号 `:363` 改掉；`injection-chain.md` 快照契约处不动（它只点名预算裁剪，实现层约定在 impl 页）。

## Acceptance Criteria

- [x] AC1 `compile_admission_test.go`：ghost 条目编译后 `res.Warnings` 恰 1 条、含该路径与「不存在」；`Dropped` 仍恰 1 条且 `Reason` 与告警中的原因段一致。
- [x] AC2 同文件照 :233-278 写法：ghost 条目 → `Snapshot.Warnings` 非空，落盘 JSON 含 `warnings` 键。
- [x] AC3 `context_compile_test.go` 端到端：`context compile --role implement` stdout 的 `warnings` 含 ghost 路径；`loadCompileSnapshot` 的 `Dropped[0].Reason` 含「不存在」。
- [x] AC4 同文件：清单全部存在 → stdout 无 `warnings` 键（既有 :129-138 合法包用例继续绿；新增清单全存在的用例）。
- [x] AC5 `backend/injection-chain-impl.md` 表格行更新且 `specs --check` 通过；`go test ./... -count=1` 在 `core/` 下除既有 3 个 `TestDoctorSharedCLI*` 外全绿。

## Deliverables

1. `core/internal/specrune/context.go`：:392-401 分支 +2 行。
2. 测试：`core/internal/specrune/compile_admission_test.go`（AC1、AC2）、`core/internal/cli/context_compile_test.go`（AC3、AC4）。
3. 规格：`.specrune/spec/backend/injection-chain-impl.md` 物化失败行（R5）。

## Out of Scope

- `readManifest` 对坏 JSON 行 / 无 `file` 键行的静默跳过——告警会流进 `manifestWarnings` 并被冠以「规范清单**未能读取**」头（`context.go:454-457`，误标），需要另开渠道，另立任务。
- `task validate` 不检查 `file` 是否存在——同包不同入口，另立任务（L1）。
- 把缺失文件告警写进注入 Block 正文（`injection-runtime.md:276-278` 的「告警要进 prompt 正文」）——本任务只补 stdout/快照/Codex 头三个已有通道。
- stderr 输出、glob 展开、`DispatchDrop` 加 Bytes、任何新 JSON 键。

## Open Questions

- 无。范围与改法已在 research 报告 §7 定死；坏行与 validate 两项明确另立任务。

## Research

- `research/compile-missing-file-path.md`（VERIFIED，revision c16db40）：完整 trace、受控实验 10 行、风险表 14 项、规范原文对照表。
