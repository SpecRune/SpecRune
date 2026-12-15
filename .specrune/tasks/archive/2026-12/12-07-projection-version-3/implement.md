# 实施：投影版本 3

- [x] `PROJECTION_VERSION` 2 → 3（注释写明原因）。
- [x] 测试 fixture 的 `version: 2` 改成 `PROJECTION_VERSION`；`projections.spec` 断言用常量。
- [x] 新增用例：`version: 2` 的投影 → `stale: true` 且 steps 保留。
- [x] 端到端：`12-05-console-bind-host` 重算后步骤含 2.2、有 `2.2 → task-review` 边。

## 验证

```bash
pnpm --config.verify-deps-before-run=false test     # 1157/3（基线）
pnpm --config.verify-deps-before-run=false exec tsc --noEmit    # 0
pnpm --config.verify-deps-before-run=false exec biome check src/ tests/  # 0 error
pnpm --config.verify-deps-before-run=false build    # 0
```

## 回滚

- 版本改回 2。
