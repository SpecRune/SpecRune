# 投影版本 3：让缺步骤的旧投影作废重算

## Goal

`version: 2` 的旧投影不再被无限信任：升到 **3**，让它们走既有的 stale 重算路径——补回因「文件信号精确匹配」丢失的 `1.1 / 1.3 / 2.2`，资源卡重新连上步骤。

## Confirmed Facts

- 用户截图（`控制台 server 跟随 oMLX 的监听地址`，3/3 完成）：`任务 PRD` / `设计文档` 卡只有读线、`审查报告` 卡看不到线。
- 该任务投影 `12-05-console-bind-host.json`：**`version: 2`**、`steps = 1.0,1.4,2.1`（缺 1.1、2.2）。
- 但它的 owner 会话 `session-46d3e422…` 现在跑 `readTriggeredSteps` 能返回 **`1.0,1.4,2.1,2.2`**
  （`2.2` 靠「归档任务按目录名兜底」修好的文件信号认出来）。
- **卡点是版本**：`graph/load` / `restoreDerived` 只对 `stale === true` 的投影重算，而 `stale` 只在
  `version !== PROJECTION_VERSION` 时为真。`version: 2` == 当前版本 → 不重算 → 缺的步骤永远补不回来。

## Requirements

1. `PROJECTION_VERSION` 2 → **3**（注释写明原因：3 起修了归档任务的文件类步骤信号）。
2. 旧 `version: 2` 投影按「要重算」处理：`steps` 保留、`stale: true`（沿用既有语义）。
3. 重算路径（已存在）：`graph/load` / `restoreDerived` 用当前会话 `readTriggeredSteps`（`requireScoped`），
   非空用重算的 steps，空则退回投影 steps。
4. 测试：`version: 2` 的投影 `readProjection` 返回 `stale: true` 且 steps 保留；新写入的是 3。

## Acceptance Criteria

- [ ] `PROJECTION_VERSION === 3`；`saveProjection` 写入 3。
- [ ] `version: 2` 的投影读出后 `stale === true` 且 `steps` 未被清空。
- [ ] 真实投影 `12-05-console-bind-host` 重算后步骤含 `2.2`，`2.2 → task-review` 边存在。
- [ ] 既有测试通过（基线 watchKit 1 + listView 2）。

## 交付物

- `projections.ts` 的版本常量
- 测试

## Out of Scope

- `1.1` 补不回来：该任务会话里**从未有** `--step 1.1`，`prd.md` 是 `task create` 脚手架生成的（不产生写信号）——
  数据本身没有这条证据。
- 投影里其他字段的契约（`cursor`/`session`）。
