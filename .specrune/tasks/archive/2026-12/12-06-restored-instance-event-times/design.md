# 设计：旧投影恢复补事件时间

## 一、缓存改造（`workflowSteps.ts`）

现状：`logCache` 的 key 是 `sessionId|taskDir`，值含 `events` + `boundary`。

改为两层：
- `eventsCache: Map<sessionId, { at, events, cwd }>` —— 读会话 + 解析只做一次；
- `logCache: Map<sessionId|taskDir, { at, log }>` —— 每次按需要算 `boundary`（纯内存计算，快）。

`readSessionLog` 流程：查 `eventsCache` → 命中复用 `events` → `taskBoundary(events, taskDir)` → 组装 `log` → 写 `logCache`。
TTL 不变（`maxAgeMs`）。

## 二、恢复补时间（`rpc/run.ts`）

对 `stale` 投影（缺 `at`）：
```
const triggered = await readTriggeredSteps(query, session, taskDir, { skipChildren: true, maxAgeMs: ??? })
const atById = new Map(triggered.map(s => [s.id, s.at]))
const steps = projection.steps.map(s => atById.has(s.id) ? { ...s, at: atById.get(s.id) } : s)
```
- **步骤集合仍来自投影**（图里的步骤与投影一致，不会因为重算多出少掉）；
- 时间只贴 `at`；重算里多出来的 id 忽略。
- `triggered` 为空（认不出任务）→ 直接用投影 steps（无时间）。

TTL 用 `LOG_CACHE_TTL_MS`（5 分钟）：列表恢复，不要求秒级新鲜。

## 三、成本

- 首次：读一次会话（~150ms @ 12000 事件）+ 18 次 boundary 计算（纯内存）。
- 之后：`eventsCache` 命中，零读盘。
- 30 秒恢复节流仍生效，不叠加。

## 四、兼容与回滚

- 不写投影：owner-only 约束不变，回滚只删补时间那几行。
- 认不出任务 → 行为与现在一致（无时间）。

## 备选方案

| 方案 | 内容 | 取舍 |
|---|---|---|
| **A（推荐）** | eventsCache + 恢复补时间（步骤集合用投影） | 有真实时间；一次读会话 |
| B | 只改显示（无时间就不显示「耗时」） | 便宜，但甘特条仍零宽 |
| C | 恢复时写回投影（version 2 + at） | 违背 owner-only；重复恢复会覆盖 |
| D | 恢复时调 `ensureDerived` 重算整图 | 图可能变（步骤集合被重算改掉） |

选 **A**。

## 五、决策摘要

- **选择**：方案 A。
- **原因**：时间就在会话事件里；步骤集合必须稳定（用投影）；缓存按 sessionId 才不重复读。
- **代价/权衡**：首次恢复多读一次会话；不写投影 → 每次进程重启都要重算（靠 5 分钟缓存）。
- **影响范围**：`workflowSteps.ts`、`rpc/run.ts`、测试。
- **重新评估条件**：会话事件量级再涨（>5 万）时考虑恢复分页。

## 备注

`run/list` 的恢复只对有投影的任务做，且 30 秒节流——不会因为补时间把 CPU 拉满。
