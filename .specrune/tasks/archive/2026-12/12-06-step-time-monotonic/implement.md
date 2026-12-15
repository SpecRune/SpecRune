# 实施：步骤事件时间按顺序校验

> 定案见 design.md：方案 A。

## 第 1 步：timesOf

- [ ] `specruneTask.ts` 的 `timesOf`：`at` 晚于后面最近步骤 → 视为无；无 `at` → `at = from = 前一步`（零宽）。
- [ ] 合并/保留 `inferred` 分支（行为一致即可）。

## 第 2 步：测试

- [ ] `specruneTask.spec`：`at` 乱序（1.1 的 at 晚于 1.3）→ 1.1 零宽、1.3 正常。
- [ ] `specruneTask.spec`：正常顺序不变（既有测试应全绿）。
- [ ] 真实数据探针：`12-04-recent-changes-stage-review` 的 1.1 不再 163 分钟。

## 第 3 步：验证

```bash
pnpm --config.verify-deps-before-run=false test
pnpm --config.verify-deps-before-run=false exec biome check src/ tests/
pnpm --config.verify-deps-before-run=false exec tsc --noEmit
```

基线：watchKit 1 + listView 2。

## 回滚

- 删单调校验，恢复「后面最近」兜底。
