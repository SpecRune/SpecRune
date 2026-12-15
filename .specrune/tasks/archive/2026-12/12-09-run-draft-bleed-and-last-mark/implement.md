# 实施：实例状态串台与「全部最后执行」

- [x] `runCursor.last`：同一时刻写下的多步只取链尾（`analysis.successors`）。
- [x] `useRuns`：抽出 `draftTarget(owner, id)`，effect 里 id 刚变时跳过写入。
- [x] `tests/shared/runCursor.spec.ts`：全部同时间 → 只标链尾；一次调用写 a→b → 只标 b。
- [x] `tests/client/runDraftTarget.spec.ts`：同实例正常写、切换那一次 null、A→B→A 来回切。
- [x] 变异：`last` 不取链尾 → 2 红；`draftTarget` 无守卫 → 2 红。

## 验证

全量 1181/3（基线 watchKit 1 + listView 2）、tsc 0、biome 0 error、build 0。
