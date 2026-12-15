# 运行实例列表按投影恢复

## Goal

重启后「运行实例」页不再空白/只有一个：列表加载时按 `projections/` 把有缓存的历史派生实例建回来（串行、命中 fast path 秒出）。

## Confirmed Facts

- 用户重启后：进「运行实例」页**空白**，过一会才出现 **1 个**实例。
- 数据：`dataDir/runs/` **0 个**磁盘实例；`dataDir/projections/` **22 个**投影。
- `run/list` = `runs.list`（磁盘）+ `derived.list`（**内存**）——派生实例只在内存，重启后是空的。
- 只有被 `ensure`（assemble）/`run/latest`（打开图）碰到的任务才会建内存实例 → 用户看到「1 个」。
- 投影里已有 `task`、`steps`、`document`、`session`、`cursor`——足以在**不读会话**的情况下把实例建回来（`ensureDerived` 的 fast path 命中）。

## Requirements

1. **列表时恢复**：`run/list` 在返回前，对有投影但**没有内存实例**的派生任务**只用投影的 `document`** 建实例
   （不读会话、不重算）；串行 + 30 秒节流（UI 频繁调用会拖垮宿主）。
2. **只建不写**：不写投影、不认领会话（不调 `claimSession`）；旧投影（无 `session`）建**无主实例**并标
   `restored`（暂停 / 继续被拒），新投影沿用投影记录的 owner 会话。
3. **失败不阻塞**：单个任务恢复失败（任务已删、会话读不到）→ 跳过，列表照常返回。
4. 测试：有投影 + 无内存实例 → `run/list` 返回该实例；无投影的任务不出现；恢复失败不影响其他行。

## Acceptance Criteria

- [ ] 重启后（内存无实例）打开「运行实例」，有投影的历史任务出现在列表里（不再只有一个）。
- [ ] 列表恢复用 viewer 身份：不写投影、不认领会话（既有 `R1-1` 的 owner-only 不变）。
- [ ] 单个任务恢复失败只跳过它，其余照常返回。
- [ ] 既有测试通过（基线 watchKit 1 + listView 2）。

## 交付物

- `rpc/run.ts` 的 `run/list` 恢复逻辑
- 测试

## Out of Scope

- 派生实例持久化（设计上不落盘；投影就是它的持久化形态）
- 无投影任务的恢复（那要读会话，代价高，交给打开图时现场建）

## Open Questions

（无）
