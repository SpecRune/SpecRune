# 实施：派生图从工具调用推断步骤

> 定案见 design.md：方案 A。

## 第 0 步：验证前提

- [x] `tool/call`/`tool/result` 的 `file_path`/`meta.path` 形状（真实会话抽样）。
- [x] `readTriggeredSteps`/`mainStepsFrom` 的扩展点；`followTasks` 的 taskDir 读取。
- [x] prd.md 的「验收标准」标题与非 TBD checkbox 判据（`decompose.go:28-29`）。

## 第 1 步：stepSignals.ts

- [x] 新增 `src/host/stepSignals.ts`：
  - `fileStepOf(path, taskDir)`：prd.md→1.1（首次）、jsonl→1.3、review.md→2.2、`.specrune/spec/**`→3.2；
  - `skillStepOf(name)`：specrune-brainstorm→1.1；
  - `commandStepOf(cmd)`：task add-context→1.3（其余走已有命令表）；
  - 处理 `write`/`edit`/`apply_patch` 的路径（`arguments.file_path` 优先，`meta.path` 兜底），相对路径用会话 cwd 解析。
- [x] 合并进 `readTriggeredSteps`：主会话 + 子代理都扫；去重（main 优先）；边界过滤。

## 第 2 步：1.5 推断

- [x] `stepSignals.ts` 读 taskDir 的 prd.md + jsonl：验收标准 + 非 TBD checkbox + manifests 非空 → 1.5（`inferred: true`）。
- [x] `deriveGraph` 的 1.5 节点 description 加「（推断）」。

## 第 3 步：2.3 与 2.4/3.1

- [x] 2.3：2.2 后再次 implement 派发 → 2.3（已有 reviewed 逻辑，补测试）。
- [x] 2.4 组合信号（`rollbackStepOf`）：`git revert`/`git reset --hard`/`git restore <path>`/`git checkout -- <path>`/`git stash`（无 pop），要求 task start 后、task finish 前、之前有 implement 或源码 write/edit；排除 `checkout -b`/`stash pop`/`reset HEAD`；命中 → 2.4（inferred）。
- [x] 3.1：`skill specrune-break-loop` 调用 → 3.1（测试：调用出现、不调用不出现）。

## 第 4 步：测试

- [x] `tests/host/stepSignals.spec.ts`：文件路径映射（prd/jsonl/review/spec）、首次写入、相对/绝对路径、skill、add-context、边界。
- [x] `tests/host/deriveGraph.spec.ts`：1.5「推断」标记；2.4/3.1 不出现。
- [x] `tests/host/workflowSteps.spec.ts`：多信号合并、main 优先。

## 第 5 步：验证

```bash
cd /Users/Dae/Downloads/codes/dsh-workflow-lite
pnpm --config.verify-deps-before-run=false test
pnpm --config.verify-deps-before-run=false exec biome check src/ tests/
pnpm --config.verify-deps-before-run=false exec tsc --noEmit
```

基线：watchKit 1 + listView 2。

## 回滚

- revert `stepSignals.ts` 与合并点；原有信号不变。
