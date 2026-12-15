# 实施：归档任务的步骤信号按目录名兜底

> 定案见 design.md：方案 A。

## 第 1 步：fileStepOf

- [x] 加 `taskName` + `underTasks(file)` 辅助（路径以 `<taskName>/<file>` 结尾且含 `.specrune`、`tasks` 两段）。
- [x] `prd.md` / `implement.jsonl` / `check.jsonl` / `review.md` 四处都加兜底判断（精确优先）。

## 第 2 步：测试

- [x] `stepSignals.spec`：归档 taskDir + 活跃路径的 `prd.md`/`review.md`/`implement.jsonl` → 1.1/2.2/1.3。
- [x] 反例：`/tmp/other/prd.md`（没有 `.specrune/tasks/`）→ null。
- [x] 活跃 taskDir 精确匹配仍正确（既有用例全绿）。

## 第 3 步：验证

```bash
pnpm --config.verify-deps-before-run=false test
pnpm --config.verify-deps-before-run=false exec biome check src/ tests/
pnpm --config.verify-deps-before-run=false exec tsc --noEmit
```

基线：watchKit 1 + listView 2。

## 回滚

- 删 `underTasks` 兜底。
