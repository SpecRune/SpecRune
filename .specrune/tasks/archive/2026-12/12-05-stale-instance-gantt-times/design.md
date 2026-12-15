# 设计：旧实例甘特时间修正

## 一、改动

`DerivedRuns.apply`：
- 先把 `latestAt`（本批 `at` 最大值）算出来（原来在 `changed` 判断之后）。
- `changed === false` 时：`fixTimes(state, patch)` + 有 `at` 就更新 `updatedAt`，再 `return`。

`fixTimes(state, patch)`（新增，文件末尾）：
- 遍历 patch 里带 `at` 的节点，重写 `startedAt = from`、`finishedAt = at`；
- 该节点的合成流水：`start` 事件的 `at = from`，其余 `at`；
- 幂等：值已一致就跳过（返回 `fixed` 仅用于可观测）。

## 二、为什么不是「重启时清空实例」

- 实例是内存的，重启后由 `ensure`/`run/latest` 重建；但**状态来源**（`followPatch` 的 done）与
  旧实例一致 → `changed` 恒假。清空只能靠「不重建」，做不到。

## 三、兼容与回滚

- 只影响派生实例；普通实例走 `RunProgress.applyPatch`，不经过这里。
- 回滚：删 `fixTimes` 调用。

## 备选方案

| 方案 | 内容 | 取舍 |
|---|---|---|
| **A（推荐）** | `changed === false` 时也修正时间 | 幂等、最小改动 |
| B | `runSpans` 的 `end` 不用 `updatedAt` | 只修右端，长条（节点时间）仍在 |
| C | 每次启动清空 `derived` 实例 | 做不到（状态由 patch 重建） |

选 **A**。

## 四、决策摘要

- **选择**：方案 A（幂等时间修正）。
- **原因**：旧实例的时间是错的，状态没变也得修一次；`fixTimes` 幂等、无副作用。
- **代价/权衡**：每次 unchanged apply 会扫一遍 patch 的节点（≤14，可忽略）。
- **影响范围**：`src/host/runs/derived.ts`、测试。
- **重新评估条件**：实例状态改成持久化后，迁移可在读盘时做。
