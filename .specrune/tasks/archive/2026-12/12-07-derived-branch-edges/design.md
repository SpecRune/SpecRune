# 设计：派生图分支边语义与坏投影重算

## 一、分支边（`deriveGraph.ts`）

```ts
/** 出边完全由条件决定（审查 / 修复）：不参与「相邻步骤连成链」。 */
const BRANCH_STEPS = new Set(['2.2', '2.3'])

const STEP_BRANCHES = {
  '2.2->2.3': 'fail',   // 审查未通过 → 修复
  '2.2->3.2': 'pass',   // 审查通过 → 更新规范
  '2.3->2.1': 'pass',   // 修好了 → 重做实现
  '2.3->2.4': 'fail',   // 修复也修不好 → 回滚
}
```

- 相邻链循环：`if (BRANCH_STEPS.has(source.id)) continue`；
- `STEP_LOOPS` 的 `2.3 -> 2.1` 挪进 `STEP_BRANCHES`（带 `pass`），删掉无条件的 LOOP 边。

**兜底**（实测修正）：分支步骤的两个目标都不在图里（任务卡在 2.2）→ 它**没有出边**，但**有入边**，
所以 `stray_entry`（要求「既没有上游也没有下游」）**不会**触发——比设计预期更安静，可接受。

## 二、资源终态（`deriveDocument`）

任务 `phase === 'finish'`（已完成）时，资源节点的 `data` 加 `final: true`。
`validate.ts` 的 `resource_unread`：`if (info.resource.data.final === true) continue`。

**为什么不用「writer 没有下游」判定**：2.2 还有下游 3.2（审查通过后更新规范），不是图上的终点；
但 review.md 作为**任务产出**确实没人再读。用 `phase` 判断语义最准。

**`DATA_KEYS` 要加 `final`**（`shared/model.ts`），否则写盘/读盘会丢。

## 三、stale 投影重算（`rpc/run.ts` / `rpc/graph.ts`）

现在两处都是：
```ts
const document = deriveDocument({ task, steps: mergeSteps(projection.document, projection.steps) })
```

改成：
```ts
// stale 投影的 steps 可能是「用打开图的会话现场生成」的（cursor.seq: 0），会缺步骤。
// 先用当前会话重算一次（认不出任务就返回空，由 requireScoped 挡住跨任务污染），
// 拿到步骤就用重算的；拿不到才用投影的。
const fresh =
  projection.stale === true && session !== undefined
    ? await readTriggeredSteps(query, session, task.fact.taskDir, {
        skipChildren: true,
        requireScoped: true,
      })
    : []
const steps = fresh.length > 0 ? fresh : mergeSteps(projection.document, projection.steps)
```

**成本**：stale 投影 = 旧格式 = 一次会话读（有 sessionId 级缓存分摊），只在 `graph/load`/恢复时跑，
且恢复有 30 秒节流。可接受。

## 四、兼容与回滚

- 文件图完全不受影响（只动派生图生成与 stale 分支）。
- 新投影（`version: 2`）不走重算（`stale !== true`）。
- 回滚：删 `BRANCH_STEPS` 与 `final` 标记、`stale` 重算退回 `mergeSteps`。

## 备选方案

| 方案 | 内容 | 取舍 |
|---|---|---|
| **A（推荐）** | 分支步骤条件化 + `final` 标记 + stale 重算 | 语义正确、警告消失 |
| B | 派生图抑制所有结构告警 | 快，但掩盖真问题（混用/无出口确实是图错） |
| C | 画出未触发的分支目标 | 违背「只画已触发步骤」，图会变长、且用户不知道那步没做 |

选 **A**。

## 五、决策摘要

- **选择**：方案 A。
- **原因**：2.2/2.3 的出边本来**只由条件决定**（原版设计如此，`STEP_BRANCHES` 就是证据），相邻链是错的；
  review.md 是终态产出；stale 投影的 steps 不该盲信。
- **代价/权衡**：`DATA_KEYS` 多一个键；stale 投影多一次会话读（有缓存 + 节流）。
- **影响范围**：`deriveGraph.ts`、`shared/model.ts`、`shared/validate.ts`、`rpc/graph.ts`、`rpc/run.ts`、测试。
- **重新评估条件**：SpecRune 的步骤编号/分支语义变化时，`STEP_BRANCHES` 与 `BRANCH_STEPS` 一起改。
