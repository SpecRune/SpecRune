# 设计：实例状态串台与「全部最后执行」

## 一、`last` 只取链尾（`shared/runCursor.ts`）

```ts
const sameTime = new Set(finished.filter(...))          // 同一时刻写下的
const tails = [...sameTime].filter(
  (id) => !(analysis.successors.get(id) ?? []).some((next) => sameTime.has(next)),
)
last = (tails.length > 0 ? tails : [...sameTime]).sort(order)
```

- 正常场景（一次调用写下 a→b）：a 有下游 b 在集合里 → 只留 b；
- 恢复场景（全部同时间）：只有链尾没有「集合内下游」→ 只留最后一步；
- 并行分支：多个链尾都保留（本来就该都标）。

`analysis.successors` 已在 `runCursor` 里可用。

## 二、草稿按实例归属（`client/app/useRuns.ts`）

```ts
export function draftTarget(owner: { current: string }, id: string): string | null {
  if (owner.current === id) return id
  owner.current = id
  return null
}
```

effect 里 `const target = draftTarget(draftOwner, id); if (target === null) return`。

- 首次挂载：`owner` 初值就是 `id` → 正常写；
- 切换实例：那一次返回 `null`（草稿属于上一个实例），归属改成新 id；重置 effect 随后
  `readDraft(新 id)` 读到的是**它自己的**草稿；
- 之后在新实例上改动 → 正常写。

## 备选方案

| 方案 | 内容 | 取舍 |
|---|---|---|
| **A（推荐）** | `last` 取链尾 + 草稿归属守卫 | 两处都是小改动、语义明确 |
| B | 恢复实例时给每步写不同的 `at` | 造假时间，甘特条会失真 |
| C | 草稿只在保存时写 | 关掉视图就丢草稿，破坏「切走再回来接着改」 |

选 **A**。

## 决策摘要

- **选择**：A。
- **原因**：两处都是「同一时刻/同一批数据被当成多条独立事实」的误判，按归属判定即可。
- **代价/权衡**：并行分支时仍可能多标（正确）；切换实例那一次不写草稿（那份属于旧实例，已存在）。
- **影响范围**：`shared/runCursor.ts`、`client/app/useRuns.ts`、两处测试。
- **重新评估条件**：恢复实例时若改为逐步骤写时间，`last` 的链尾判定可简化。
