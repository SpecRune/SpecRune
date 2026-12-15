# 实施：投影缓存格式版本化

> 定案见 design.md：方案 A。

## 第 1 步：版本字段

- [x] `projections.ts`：`PROJECTION_VERSION = 2`；`DerivedProjection` 加 `version: number`。
- [x] `saveProjection` 写入 `version: PROJECTION_VERSION`（内部补，调用方不改）。
- [x] `readProjection`：`version !== PROJECTION_VERSION` → `document` 保留、`steps: []`；`DerivedProjection` 加 `session?: string`。
- [x] `ensureDerived`：`steps` 空时用 `projection.session ?? session` 重算（读会话/游标/子代理都用它），写投影带 `session`。
- [x] `rpc/graph.ts`：用投影 `document`（不管版本），删掉现场生成后写投影那段。

## 第 2 步：测试

- [x] 旧格式（无 `version` 字段）→ `readProjection` 返回 `null`。
- [x] 新格式（save 后读回）→ `version === 2`、`steps`/`document` 正常。
- [x] `ensureDerived` 对旧投影：重算出的 `steps` 带 `at`（用带 `time` 的事件构造）。

## 第 3 步：验证

```bash
cd /Users/dae/Downloads/codes/dsh-workflow-lite
pnpm --config.verify-deps-before-run=false test
pnpm --config.verify-deps-before-run=false exec biome check src/ tests/
pnpm --config.verify-deps-before-run=false exec tsc --noEmit
```

基线：watchKit 1 + listView 2。

## 回滚

- 去掉版本校验；旧投影重新可用。
