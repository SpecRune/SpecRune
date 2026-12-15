# 实施：运行实例列表按投影恢复

> 定案见 design.md：方案 A。

## 第 1 步：恢复

- [x] `projections.ts`：导出 `listProjectionSlugs(dataDir): Promise<Set<string>>`（读 `projections/` 目录，去掉 `.json`）。
- [x] `rpc/run.ts`：`restoreDerived(deps, session)`——新旧 slug 都匹配，对「无内存实例」的任务
  `readProjection` → `derived.ensure({ document, session?, restored? })`，串行 + 30 秒节流，每个包 `try/catch`。
- [x] `run/list` 在返回前调用它（有 `session` 时；没 session 不恢复）。

## 第 2 步：测试

- [x] 有投影 + 无内存实例 → `run/list` 返回该派生实例（变异：去掉恢复调用 → 红）。
- [ ] 无投影的任务不出现。
- [ ] 恢复失败（任务已删）只跳过它，其余照常。
- [ ] 恢复用 viewer：不写投影（文件 `version` 不变）。

## 第 3 步：验证

```bash
pnpm --config.verify-deps-before-run=false test
pnpm --config.verify-deps-before-run=false exec biome check src/ tests/
pnpm --config.verify-deps-before-run=false exec tsc --noEmit
```

基线：watchKit 1 + listView 2。

## 回滚

- 删 `restoreDerived` 调用。
