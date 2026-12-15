# 投影遗留项收尾

## Goal

处理任务 J 遗留的三个 defer：会话缓存 5 分钟滞后、投影 slug 归档/活跃同名冲突、fast path 与投影步数的测试缺口。

## Confirmed Facts

- `readSessionLog` 的 `LOG_CACHE_TTL_MS = 300_000` 全局生效：`ensure`（assemble 每轮、真正推进投影）也吃 5 分钟缓存 → 同一 phase 内新事件最多滞后 5 分钟才进投影。
- `projectionSlug(taskRef)` 只取 `basename`：`.specrune/tasks/12-03-x` 与 `.specrune/tasks/archive/2026-12/12-03-x` 都归到 `12-03-x.json` → 同名冲突。
- R2-1：`ensureDerived` 的 fast path（cursor 一致复用投影）无可观测断言——删掉仍绿。
- R2-2：`graph/list` 无实例时读投影步数无可观测断言——删掉仍绿。

## Requirements

1. **分层 TTL**：`readSessionLog` 接受 `maxAgeMs`（默认 5 分钟）；`ensure` 的调用链（`readTriggeredSteps`/`readCurrentStepAt`/`subagentActive`）传 **3 秒**——同 phase 新事件最多滞后 3 秒；`graph/load`/`graph/list` 保持 5 分钟（秒开）。
2. **slug 防冲突**：`projectionSlug` 用完整 `taskRef` 归一（`.specrune/tasks/` 前缀去掉、`/` → `-`）——归档与活跃任务不再同名。
3. **可观测测试**：
   - fast path：`ensureDerived` 第二次调用（cursor 一致）不调 `readTriggeredSteps`（用哨兵投影 + 断言 readSession 次数或注入 spy）。
   - 投影步数：`graph/list` 无实例 + 有投影 → `nodeCount` = 投影步骤数（删投影分支必红）。
4. 兼容：旧 slug 文件的投影读不到时回退（现场生成一次并写新 slug）。

## Acceptance Criteria

- [ ] `ensure` 路径的会话缓存最多 3 秒（`readTriggeredSteps` 的 `maxAgeMs` 生效，测试断言）。
- [ ] 归档任务与活跃任务同名时投影文件不同（测试两个 taskRef）。
- [ ] fast path 有可观测测试（删除 fast path 必红）。
- [ ] `graph/list` 投影步数有可观测测试（删除投影分支必红）。
- [ ] 既有测试 + 新增测试通过（基线 watchKit 1 + listView 2）。

## 交付物

- `workflowSteps.ts` 的 `maxAgeMs` 透传
- `projections.ts` 的 slug 归一
- 两个可观测测试

## Out of Scope

- DSH 增量会话读取 API（外部限制）
- 投影的跨工作区隔离（同 slug 不同工作区，另议）

## Open Questions

- 3 秒是否够短：assemble 每轮一次，3 秒覆盖「同一轮多次调用」且跨轮必重读——design 定。
