# 实例状态串台与「全部最后执行」

## Goal

实例视图里「最后执行」只标在**真正的链尾**（最近做完的那一步），不是每张卡都挂；切换实例时草稿不串台。

## Confirmed Facts

**问题 1：每张卡都挂「最后执行」**

- 用户截图（`适配-omlx-steer 到 oMLX 0.8.5（含可观测性）`，8/8 完成）：画布上**每一张**步骤卡都带
  「最后执行」标。
- 根因：`runCursor` 的 `last` 在「下游都接上了」时取「同一次调用写下的几步」：
  ```ts
  const at = state.log[touched(latest)]?.at
  last = finished.filter((id) => id === latest || state.log[touched(id)]?.at === at)
  ```
  恢复派生实例时 `followPatch` **一次性把全部步骤标 done**（流水 `at` 全相同）→ filter 命中全部 →
  每张卡都挂标。实测该任务 8 步全标。

**问题 2：改一个实例状态，其他实例也跟着改**

- 根因：`useRun` 的草稿写入 effect
  ```ts
  useEffect(() => { writeDraft(id, draft, note) }, [id, draft, note])
  ```
  `id` 变化时 `draft` 还是**上一个实例**的（重置在另一个 effect 里），于是
  `writeDraft(新 id, 旧草稿)` 把旧改动写进新实例的 `localStorage` key；紧接着的重置 effect
  `readDraft(新 id)` 读出来的正是刚被污染的草稿 → 新实例带着旧实例的改动。

## Requirements

1. `runCursor.last` 在「同一时刻写下多步」时只取**链尾**（没有下游也在该集合里的）。
2. 草稿写入按实例 id 归属：`id` 刚变的那一次跳过写入。
3. 两处都要有能在 CI 跑的确定性测试（不依赖用户数据）。

## Acceptance Criteria

- [ ] 全部步骤同一时刻 done → `last` 只有链尾一步（真实 8 步任务 → 只标 3.4）。
- [ ] 同一次调用写下连续两步（a→b）→ `last` 只有 b。
- [ ] 切换实例的那一次不写草稿；同一实例内的后续改动正常写。
- [ ] 既有测试通过（基线 watchKit 1 + listView 2）。

## 交付物

- `shared/runCursor.ts` 的 `last` 链尾判定
- `client/app/useRuns.ts` 的 `draftTarget`
- 测试

## Out of Scope

- 派生实例本身只读（`run/save` 仍 blocked）；本任务只保证**草稿不串台**。
