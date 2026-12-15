# 实施：工作流中心派生实例状态与生命周期修复

> 定案见 design.md：方案 A。按调研报告顺序修：P0-3+P1-1 → P0-2 → P0-1 → P1-2~P1-7 → P2。

## 第 0 步：验证前提

- [x] `DerivedRuns.view()` 的 summary 缺 `statePath`（P0-1 复现）。
- [x] `apply()` 的 done 节点缺 `round`/`startedAt`、无 `log`（P0-2 复现）。
- [x] `followPatch` 在「最后 --step 2.1 + 子代理完成 2.2」下产出 2.1 running/2.2 pending（P0-3 复现）。
- [x] `taskBoundary` 旧 create + 新 start（P1-1 复现）。

## 第 1 步：步骤时序（P0-3 + P1-1）

- [x] `TriggeredStep`/`readCurrentStep` 带事件时间 `at`。
- [x] `followPatch` 用证据时间判定 current；旧 `--step` 不压过更晚的触发证据。
- [x] `taskBoundary(events, taskRef)` 按任务身份匹配；旧 create 不串新 start。
- [x] 测试：子代理完成 2.2 → 2.2 done、2.1 done；旧 create + 新 start 不串。

## 第 2 步：状态形状（P0-2）

- [x] `DerivedRuns.apply()` 复用 `statusFields()`（round/startedAt/finishedAt）+ 合成 `RunLogEntry`。
- [x] `takenEdges()` 的 `started()` 放宽；`runSpans`/`runCursor` fallback。
- [x] 测试：全部 done 的派生实例画布有已走边、甘特非零、最后一步正确、时间轴有事件。

## 第 3 步：tracked 契约（P0-1）

- [x] `InstanceSummary.tracked`；`DerivedRuns.view()` 标记；`summarize()` 标记。
- [x] 客户端判据统一 `tracked`（runBucket/KindMark/RunHead/InfoTab/RunTopBar/RunView/RunDelete）。
- [x] 测试：runBucket 派生实例为 tracked；进度 5/11 显示；分组正确。

## 第 4 步：多路径与生命周期（P1-2~P1-7）

- [x] `ensureDerived` 统一入口；`graph/load`/`run/latest` 走它；viewer/owner session 分离。
- [x] `GraphListRequest.session` + `graph/list` 算 nodeCount；HubWorkflows/refreshCatalog 传 session。
- [x] 每 workflow 串行队列 + generation；任务切换/改名清理旧实例；`removeById`。
- [x] `useHubRun.stampOf` 加 `total`；document 增长更新 `updatedAt`。
- [x] 测试：graph/list 带 session=4 步；跨会话 owner；清理；新增步骤刷新。

## 第 5 步：P2 配套

- [ ] `graph/versionSave`/`graph/rename`/`run/bind`/`run/delete` 派生守卫；UI 隐藏操作（P2，未做）。
- [ ] `run/history` 派生分支（P2，未做）。
- [ ] phase 占位不标 done（P2，未做）。

## 第 6 步：验证

```bash
cd /Users/Dae/Downloads/codes/dsh-workflow-lite
pnpm --config.verify-deps-before-run=false test
pnpm --config.verify-deps-before-run=false exec biome check src/ tests/
pnpm --config.verify-deps-before-run=false exec tsc --noEmit
```

基线：watchKit 1 + listView 2。

## 回滚

- revert 各文件；`tracked` 对旧 summary 缺省兼容。
