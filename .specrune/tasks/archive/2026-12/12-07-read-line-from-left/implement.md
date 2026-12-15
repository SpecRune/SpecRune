# 实施：资源读线从卡片左边出

> 定案见 design.md：方案 A。

## 第 1 步：routeFileLink

- [x] `read` 分支：`fileRight = file.x > step.x + step.w`，`file: fileRight ? 'outLeft' : 'out'`。

## 第 2 步：测试

- [x] `route.spec`：资源在右（x=400）→ `file: 'outLeft'`；资源在左（x=-260）→ `file: 'out'`（既有断言保留）。
- [x] 真实投影探针：`12-04-omlx-steer-console` 三条读线起点 x=520（卡片左边缘）、横段不再 x>824。

## 第 3 步：验证

```bash
pnpm --config.verify-deps-before-run=false test
pnpm --config.verify-deps-before-run=false exec biome check src/ tests/
pnpm --config.verify-deps-before-run=false exec tsc --noEmit
```

基线：watchKit 1 + listView 2。

## 回滚

- `file: fileRight ? 'outLeft' : 'out'` → 恒 `'out'`。
