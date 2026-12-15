# 旧投影恢复补事件时间

## Goal

恢复的历史实例不再「耗时 0 秒、甘特条每步一小截」：旧投影缺 `at` 时，用**当前会话的事件**补时间（步骤集合仍用投影的），并按 sessionId 缓存会话事件，避免逐个任务重复读几十 MB。

## Confirmed Facts

- 用户截图：恢复的 18 个历史实例（如「投影缓存格式版本化」8/8）全部「耗时 **0 秒**」，甘特条每步只有一个最小宽度的小截。
- 根因：旧投影（`version` 缺失）的 `steps` 只有 `id`/`via`，**没有 `at`**；`followPatch` 的 `timesOf` 返回 `{}` → `apply` 回退 `now` → `startedAt === finishedAt` → 零宽。
- 这些任务**都在当前会话里跑过**（`session-adeeeea0`），会话事件里有每个 `--step`/命令的时间戳。
- `readSessionLog` 的缓存 key 是 `sessionId|taskDir` —— 18 个任务 = 18 次读同一个 28MB 会话（慢）。
- 上一版已确定：恢复**不写投影**（viewer 不覆盖 owner 历史）、不 `claimSession`。

## Requirements

1. **按 sessionId 缓存事件**：`readSessionLog` 把「读会话 + 解析事件」提到按 `sessionId` 的缓存，`taskDir` 只用于算 boundary（同一会话的 18 个任务只读一次）。
2. **恢复补时间**：`run/list` 恢复 stale 投影时，用当前会话 `readTriggeredSteps(..., { skipChildren: true })` 重算；**步骤集合仍用投影的 `steps`**，只按 id 把 `at` 贴上去。
3. **认不出就回退**：会话里没有该任务的事件（`readTriggeredSteps` 返回空）→ 用投影的 steps（无时间），不报错。
4. **不写投影**：补的时间只进内存实例（owner-only 写入约束不变）。

## Acceptance Criteria

- [ ] 恢复的历史实例（同会话跑过）有真实时间：`runSpans` 跨度 > 0，甘特条每段有宽度。
- [ ] 步骤集合与投影一致（不因为重算多出/少掉步骤）。
- [ ] 会话里认不出该任务时，恢复仍成功（图在、状态按 phase），时间回退 now。
- [ ] 同一会话的多个任务只读一次会话（计数断言）。
- [ ] 既有测试通过（基线 watchKit 1 + listView 2）。

## 交付物

- `workflowSteps.ts` 的 sessionId 级缓存
- `rpc/run.ts` 恢复补时间
- 测试

## Out of Scope

- 写回投影（owner-only 约束不变；每次恢复重算，靠缓存分摊成本）
- 跨会话任务的时间补全（拿不到原会话的事件）

## Open Questions

（无）
