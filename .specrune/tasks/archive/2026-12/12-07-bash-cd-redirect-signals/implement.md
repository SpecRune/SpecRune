# 实施：bash 的 cd 前缀

- [x] `stepSignals.ts` 加 `effectiveCwd`（开头连续 `cd`，`&&`/`;`/换行分隔）。
- [x] `collectStepSignals` 的 bash 分支用 `effectiveCwd(commandText(event.data), log.cwd)`，`fileStepOf` 与 `isTaskDoc` 都用它。
- [x] `workflowSteps.ts` 再导出 `effectiveCwd`。
- [x] 测试：`effectiveCwd` 单测（绝对/相对/换行/分号/无 cd）+ `collectStepSignals` 的 `cd <任务目录>\ncat > prd.md` → 1.1。
- [x] 真实数据：`12-05-console-bind-host` 的 `readTriggeredSteps` 含 1.1。

## 验证

```bash
pnpm --config.verify-deps-before-run=false test    # 1159/3（基线）
pnpm --config.verify-deps-before-run=false exec tsc --noEmit   # 0
pnpm --config.verify-deps-before-run=false exec biome check src/ tests/  # 0 error
pnpm --config.verify-deps-before-run=false build   # 0
```

## 回滚

- 调用处 `cmdCwd` 改回 `log.cwd`。
