# 旧实例甘特时间修正

## Goal

重启后历史实例的甘特条不再停在旧时间：状态没变也按事件时间修正 `startedAt`/`finishedAt` 与合成流水。

## Confirmed Facts

- 用户重启后看到「投影遗留项收尾」：耗时 **11h29m**（时间轴 01:47 → 13:17），`2.4 回滚` 一根长条。
- 根因：`DerivedRuns.apply` 里 `if (!changed) return true` —— 实例状态全是 `done` 时 `changed` 恒假，
  `updatedAt` 与节点时间**永不更新**，保留旧值（甘特条改动前 apply 的 `now` = 12-04 13:17）。
- `runSpans` 非 live 时 `end = max(lastAt, updated)` → 被旧 `updatedAt` 拉到 13:17。
- 甘特条按合成流水的 `at` 画段，流水时间也是旧的。

## Requirements

1. **时间修正**：`apply` 在 `changed === false` 时也跑 `fixTimes(state, patch)`——按 patch 的 `at`/`from`
   重写节点 `startedAt`/`finishedAt` 与该节点的合成流水 `at`（幂等）。
2. **`updatedAt`**：`changed === false` 且 patch 带 `at` 时，`updatedAt` 也更新到最新 `at`。
3. 测试：旧实例（先无 at apply、再带 at apply）→ 时间被修正、流水跟着改、`updatedAt` = 最新 at。

## Acceptance Criteria

- [ ] 状态没变（全 done）时再次 apply 带 `at` 的 patch：节点 `startedAt`/`finishedAt` 变成 `from`/`at`。
- [ ] 该节点的合成流水 `at` 同步修正。
- [ ] `state.updatedAt` = 本批最新 `at`（不再停在旧值）。
- [ ] 既有测试通过（基线 watchKit 1 + listView 2）。

## 交付物

- `derived.ts` 的 `fixTimes` 与 `apply` 分支
- 测试

## Out of Scope

- 普通实例（`RunProgress.applyPatch`）——它有真实流水，不走这条路径

## Open Questions

（无）
