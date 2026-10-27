# 清理存量行号引用，并让孤儿收录不再受时序判据约束

## Goal

收掉上一个任务（spec 防腐化与自愈）留下的两处尾巴：

1. **存量行号引用**：`line-anchor` 语言无关化后，22 条此前只认 `.go` 而静默通过的存量行号引用首次显形。它们会持续出现在每次 `specs --check` 输出里，钝化对新增问题的敏感度。
2. **孤儿收录被时序判据误拦**：`index-orphan` 目前与 `index-ref` / `path-ref` 共用 git 时序判据，导致「代码新增文件、spec 未动」时 `--fix` 拒绝收录孤儿。这个判据对孤儿是错的。

## Confirmed Facts

- 当前 `specs --check` 的 22 条 `line-anchor` 全部是警告级，不计退出码；分布在 10 个文件（`ipc-protocol.md` 8 条、`quality-guidelines.md` 5 条、`logging-guidelines.md` 4 条，其余分散）。
- 这些引用全是 `<file>:<行号>` 形态，行号本身无意义（改一行代码就漂移），正文上下文已点明被引对象。
- `specfix.go` 的 `CollectSpecFixes` 在 L181 把 `RefKindIndex` / `RefKindPath` / `RefKindIndexOrphan` 三类一并送进时序判据，孤儿因此被拦。

## Requirements

- **R1** 22 条存量 `line-anchor` 全部清零，`specs --check` 文本输出不再出现 `[line-anchor]`。
- **R2** 清理时**只去掉行号**，保留对文件与符号/对象的定位；不得改变 spec 的含义，不得引入编造的符号名。
- **R3** 若某条引用的对象能明确对应到真实符号，改写为「文件 + 符号」形态；对应不到则保留文件级引用。判不出就不猜。
- **R4** `index-orphan` 从 git 时序判据中移除：孤儿收录**无条件执行**。理由是索引漏收是**索引过期**，与该文件新旧无关；要求 spec 更晚才收录方向反了。
- **R5** `index-ref` / `path-ref` 的时序判据保持不变——目标更晚改动仍报「疑似代码 bug」不改。
- **R6** 补测试锁死 R4：新文件加入本层但未更新 index 时，`--fix` 直接收录，不报「疑似代码 bug」。

## Acceptance Criteria

- [x] `specs --check` 输出中 `[line-anchor]` 条目数为 0（实测 22 → 0）。
- [x] 清理后的 spec 真错误仍为 0，`go test ./...` 全绿。
- [x] 孤儿收录在「目标文件更晚改动」时仍执行（`TestSpecFixOrphanIgnoresTimingGate`；变异验证：去掉 skipTiming 该测试变红）。
- [x] `index-ref` / `path-ref` 的「疑似代码 bug」分支行为不变（`TestSpecFixIndexRefStillHonorsTimingGate` 反向锁定；变异验证：把 index-ref 也放进 skipTiming 该测试变红）。

## Out of Scope

- 不调整 `line-anchor` 的警告级定位（仍是警告，不计退出码）。
- 不改其它检查的判据。

## Open Questions

- 无。
