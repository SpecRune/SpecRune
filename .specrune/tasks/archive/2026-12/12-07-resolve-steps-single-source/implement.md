# 实施：resolveSteps 单一入口

- [x] 新增 `resolveSteps`（并集 + shownSteps + 产物证据 + 按 defs 排序）。
- [x] `graph/load` 改用 `resolveSteps`。
- [x] `restoreDerived` 改用 `resolveSteps`。
- [x] `ensureDerived` 改用 `resolveSteps`。
- [x] `plan/build` 改用 `resolveSteps`。
- [x] `SIGNALS_REV` + 投影写入 + `readProjection` 判定。
- [x] 不变量测试（真实投影：顺序单调 + 无孤立；CI 无数据跳过）。
- [x] `assertGraphShape` + 单测。

## 验证

```bash
pnpm --config.verify-deps-before-run=false test
pnpm --config.verify-deps-before-run=false exec tsc --noEmit
pnpm --config.verify-deps-before-run=false exec biome check src/ tests/
pnpm --config.verify-deps-before-run=false build
```

## 回滚

- 保留 `resolveSteps` 但让四处改回原实现（不推荐）。
