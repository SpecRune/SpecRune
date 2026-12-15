# 设计：graph/load 用 owner 会话重算

## 改动（`src/host/rpc/graph.ts`）

```ts
const source = projection.session ?? session
const fresh =
  projection.stale === true && source !== undefined
    ? await readTriggeredSteps(deps.sessionQuery?.(), source, task.fact.taskDir, {
        skipChildren: true,
        requireScoped: true,
      })
    : []
```

## 为什么

- `graph/load` 是**看图**入口：打开者不是 owner，其会话没有该任务的事件。
- 投影里记了 owner（`projection.session`），重算必须回到 owner 的历史。
- `restoreDerived` 已这么做（`source = outdated ? (projection.session ?? session) : session`），本处补齐一致性。

## 兼容/回滚

- 投影没有 `session`（更旧格式）→ 退回打开会话，行为不变。
- 回滚：`const source = session`。

## 备选方案

| 方案 | 内容 | 取舍 |
|---|---|---|
| **A（推荐）** | `projection.session ?? session` | owner 的历史才是真相来源；无 owner 时自动退回 |
| B | 只用打开会话 | 跨会话看图永远补不回 1.1（本次 bug） |
| C | 打开时强制要求 owner 会话存在 | 用户可能已换会话，做不到 |

选 **A**。

## 决策摘要

- **选择**：`projection.session ?? session`。
- **原因**：owner 的历史才是该任务的真相来源。
- **代价/权衡**：无（owner 会话不存在时 readSession 返回空，自动退回）。
- **影响范围**：`rpc/graph.ts`、测试。
