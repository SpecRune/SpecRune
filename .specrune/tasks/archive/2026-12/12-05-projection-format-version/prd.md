# 投影缓存格式版本化

## Goal

历史任务的派生实例甘特条也能按事件时间展开：旧投影（`steps` 没有 `at`）的 `steps` 不再被复用，
由**写它的那个会话**重算并重写；图本身仍用旧 `document`（跨会话打开不丢步骤、不串步骤）。

## Confirmed Facts

- 甘特条改动（`69665a7`）让 `steps` 带上 `at`；**旧投影文件里的 `steps` 全部没有 `at`**（实测 5 个投影 `with at: 0`）。
- `ensureDerived` 的 fast path：`cursor` 与投影一致时**直接复用 `projection.steps`**（旧格式）→ `followPatch` 的 `nearestAt` 全无 → 回退 `now` → **历史任务甘特条仍零宽**。
- 归档任务没有 `ensure`（不 assemble），实例由 `graph/load`/`run/latest` 现场建 → 走同一条 fast path → 同样零宽。
- 投影是**只读缓存**（可删、自动重建），所以「旧格式失效」没有数据风险。

## Requirements

1. **格式版本**：`DerivedProjection` 加 `version: number`（当前 `2`）与 `session?: string`（写投影的 owner 会话）；
   `saveProjection` 内部补版本；`readProjection` 读到 `version !== 2`（含缺失）时**保留 `document`、清空 `steps`**
   （整份作废会让跨会话打开归档任务退回 phase 单步，R1-1）。
2. **重算路径**：`ensureDerived` 遇到 `steps` 为空的旧投影时，用**投影记录的 `session`** 重算（不是打开图的会话），
   写新投影（带 `session`）；`graph/load` 用旧 `document` 显示、**不现场重算也不写投影**（viewer 写投影会污染历史）。
3. 测试：旧格式（无 `version`）→ `document` 保留、`steps` 空；新格式 → 正常读回；`ensureDerived` 对旧投影
   用 owner 会话重算后 steps 带 `at`；`graph/load` 用旧 document 且不覆盖投影。

## Acceptance Criteria

- [ ] 旧投影（无 `version`）：`readProjection` 返回 `document`（图完整）、`steps` 为空（要重算）。
- [ ] 打开历史归档任务时，`ensureDerived` 用投影记录的 owner 会话重算，`steps` 带 `at`、甘特条非零宽。
- [ ] `graph/load` 用旧 `document` 显示且**不写投影**（viewer 不覆盖历史）。
- [ ] 新投影带 `version: 2`，再次打开走 fast path（秒开）。
- [ ] 既有 + 新增测试通过（基线 watchKit 1 + listView 2）。

## 交付物

- `projections.ts` 的 `version` 与校验
- 测试（旧格式失效、新格式读回、重算带 at）

## Out of Scope

- 投影的其他字段演进（以后加版本号按需递增）
- 历史任务的事件时间补全（事件本身没有 `time` 时仍回退 `now`）

## Open Questions

（无）
