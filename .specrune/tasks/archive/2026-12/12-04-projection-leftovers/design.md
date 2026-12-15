# 设计：投影遗留项收尾

## 一、分层 TTL

- `readSessionLog(query, sessionId, taskDir, maxAgeMs = LOG_CACHE_TTL_MS)`。
- 缓存条目记 `at`；命中条件 `Date.now() - at < maxAgeMs`。**短 TTL 调用会覆盖写缓存**（`at` 更新），所以 ensure 每轮读完后，后续 `graph/load` 也拿到新数据。
- 透传链：
  - `readTriggeredSteps(..., { skipChildren?, maxAgeMs? })`
  - `readCurrentStepAt(..., maxAgeMs?)`
  - `subagentActive(..., maxAgeMs?)`
- `specruneTask.ensureDerived` 传 `ENSURE_CACHE_MS = 3_000`（导出常量，测试用）。
- `graph/load` / `graph/list` 不传（默认 5 分钟）。

## 二、slug 归一

- `projectionSlug(taskRef)`：去掉 `.specrune/tasks/` 前缀（含 `archive/<YYYY-MM>/`），`/` → `-`。
  - `.specrune/tasks/12-03-x` → `12-03-x`
  - `.specrune/tasks/archive/2026-12/12-03-x` → `archive-2026-12-12-03-x`
- 旧文件（basename 形式）兼容：`readProjection` 先试新 slug，再试旧 slug（basename）；写只用新 slug。

## 三、可观测测试

- **fast path**：`specruneTask.spec` 注入 `readSession` 计数 spy；第二次 `fire` 且会话事件不变 → 断言 `reads` 只增 0（或投影 steps 用哨兵值 `9.9` 证明走了投影）。
  - 关键：fast path 时**不调 `readTriggeredSteps`**，所以 `readSession` 调用数应比慢路径少。
- **投影步数**：`graph/list` 造 3 步投影、无实例 → `nodeCount === 3`；删 `readProjection` 分支 → 回退 1 步 → 红。

## 四、兼容与回滚

- 旧 slug 投影仍可读（回退）；新写入用新 slug。
- 回滚：`maxAgeMs` 默认值即旧行为；slug 改回 basename 会重新冲突。

## 备选方案

| 方案 | 内容 | 取舍 |
|---|---|---|
| **A（推荐）** | 分层 TTL + 全路径 slug + 两个 spy 测试 | 改动小、直击三个 defer |
| B | 监听 DSH `session/event` 增量更新缓存 | 更实时，但要接事件总线，超出收尾范围 |

选 **A**。

## 五、决策摘要

- **选择**：方案 A。
- **原因**：三个 defer 都是局部改动，不需要新架构。
- **代价/权衡**：ensure 每轮多读一次会话（本来就要读，只是不吃长缓存）。
- **影响范围**：`workflowSteps.ts`、`projections.ts`、`specruneTask.ts`、`rpc/graph.ts`、测试。
- **重新评估条件**：DSH 提供增量读取后，TTL 可去掉。
