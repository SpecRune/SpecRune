# 设计：运行实例列表按投影恢复

## 一、数据流

```
run/list
  → runs.list（磁盘实例）
  → restoreDerived(deps, session)
      · readProjectionSlugs(dataDir) → 有投影的 slug 集合
      · follow.index() → 任务（按 projectionSlug(taskRef) 匹配）
      · 对每个「有投影、无内存实例」的任务：readProjection → derived.ensure({ document })
        （串行 + 30 秒节流；不读会话、不重算、不写投影、不认领）
  → derived.list（内存实例，含刚恢复的）
```

## 二、为什么是「恢复实例」而不是「按投影造 summary」

- 按投影造 summary 只能列表好看，点进去 `run/load` 找不到实例（仍要 ensure）。
- `ensureDerived` 已经能「投影 + 会话 → 实例」，fast path 命中时几乎零成本；直接用它，`run/load` 也顺带能开。

## 三、限流与失败

- 串行（`for await`），不要 `Promise.all`——之前 475 个并发读会话把 DSH 撑爆过。
- 每个任务包 `try/catch`：任务已删/会话读不到 → 跳过。
- 只恢复「有投影」的（22 个量级），不扫全部任务。

## 四、兼容与回滚

- 只加 `run/list` 的恢复步骤；`ensureDerived` 行为不变。
- 回滚：删 `restoreDerived` 调用。

## 备选方案

| 方案 | 内容 | 取舍 |
|---|---|---|
| **A（推荐）** | 列表时按投影 ensure 恢复 | 点进去也能开；复用既有逻辑 |
| B | 按投影造 summary（不建实例） | 列表有了，但点进去仍空白 |
| C | 派生实例落盘 | 违背「派生不落盘」契约 |

选 **A**。

## 五、决策摘要

- **选择**：方案 A（列表时恢复）。
- **原因**：复用 `ensureDerived`，列表与详情一致；只对有投影的任务做，成本可控。
- **代价/权衡**：列表首次加载多一次 `follow.index()`（30 秒缓存）+ 22 次 ensure（fast path 秒出）。
- **影响范围**：`src/host/rpc/run.ts`、`src/host/projections.ts`（加列 slug 的函数）、测试。
- **重新评估条件**：投影数量到几百时改成分页/懒加载。
