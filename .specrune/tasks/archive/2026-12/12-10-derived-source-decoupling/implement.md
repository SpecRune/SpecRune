# 实施：派生图来源解耦

> 定案见 design.md：方案 A。**分两段做**：先纯搬迁（零行为变化），再抽接口。
> 提交：阶段 1 `7509cec`、阶段 2 `6ac4548`（分支 `feat/specrune-derived-graph`）。
> 两阶段合计 **57 文件 / +1425 / -647**（核心层 40、适配器 8）。

## 阶段 1 · 纯搬迁（不改行为）— 7509cec

- [x] 新建 `src/sources/specrune/`（**不是** `src/host/sources/specrune/`：与 design 与验收命令一致），
      把 `specruneTask.ts` / `workflowSteps.ts` / `stepSignals.ts` / `deriveGraph.ts` / `followTasks.ts`
      移进去（`task.ts` / `steps.ts` / `signals.ts` / `graph.ts` / `tasks.ts`），更新 import。
- [x] `deriveGraph.ts` 的 SpecRune 专属部分（`TaskFact`、`SPECRUNE_STEP_PRESETS`、`STEP_BRANCHES`、
      `shownSteps` 的阶段规则）随之进 `sources/specrune/graph.ts`（阶段 2 未把通用函数提回核心——
      它们仍留在适配器，属可接受的下一步）。
- [x] 全量测试通过（零行为变化：仍只有基线 3 例失败）。`architecture.spec.ts` 登记新层
      「`sources` 与 `host` 双向依赖」——阶段 2 后应收紧为「host 不依赖 sources」的只剩
      `import type`，见下方备注。

## 阶段 2 · 抽扩展点 — 6ac4548

- [x] 定义 `ReadonlyGraph` / `GraphEvent` / `GraphSource` / `GraphQuery`（`src/shared/graphSource.ts`，
      `GRAPH_SOURCE_API = 1`，标 `@experimental`，字段只增不删）。
- [x] 核心提供 `ctx.provide('readonly-graph-source', registry)`（`src/host/sources/registry.ts`）。
- [x] 文件图改成内置来源（`src/host/sources/files.ts`，`readonlyOf` 走 `existsSync`、`graphOf` 走仓储）。
- [x] SpecRune 适配器实现 `GraphSource`（`src/sources/specrune/index.ts`：`list` / `graphOf` /
      `instances` / `instance` / `instanceSourceOf` / `instanceSessionOf` / `instanceRestoredOf` /
      `instanceIdOf` / `ensureInstance` / `removeInstance` / `instanceClosedOf` / `workflowClosedOf` / `hintOf`）。
- [x] `graph/list`、`graph/load`、`plan/build`、`run/*`、`follow/control`、`pack/*`、触发器读图全部收敛到注册表；
      `RpcDeps` 删掉 `derived` / `follow` 两个 SpecRune 专属字段。
- [x] 客户端判断改成 `readonly === true`；来源展示名由来源给（`sourceLabel`）；
      步骤库的「SpecRune 步骤」一节改名「任务流步骤」。

## 阶段 3 · 缓存与验证

- [x] **投影缓存**：结论是**不改名目录**。`src/host/projections.ts` 已整体搬成
      `src/sources/specrune/cache.ts`——格式、版本号（`PROJECTION_VERSION` / `SIGNALS_REV`）、
      slug 解析（`.specrune/tasks/`）、目录全在适配器内，**核心一行不解析**。
      做成通用 `graph-cache/<key>.json` 只会带来用户存量投影的迁移成本，收益是零
      （核心本来就不读它）。设计意图「核心不解析缓存内容」已达成。
- [x] **真实上游 merge**：`git merge upstream/main` → `Already up to date.`，
      `git status` 干净（0 条）。**上游当前没有新提交（`HEAD..upstream/main` = 0），
      所以「零冲突」这一条无法真正验证**，只能确认合并动作本身无副作用。
      真正的冲突面要等上游有新提交时再看；可复核的替代指标见下。
- [x] `grep -rn -i specrune src/host src/client src/shared | grep -v sources/specrune` → **空**。

**合并面的诚实结论**：本次改动**没有**让「与上游 diff 的文件数」变小
（774186a 时 80 M / 37 A → 现在 85 M / 42 A，因为适配器搬迁改了不少 import），
它降低的是**语义耦合**：`rpc/run.ts` 的 15 处派生分支、`RpcDeps` 的 2 个专属字段、
触发器对图文件的 `stat` 全部消失。上游若改这些文件，撞的是「通用代码」，不再是「SpecRune 特判」。

**架构约束已收紧**（f900c8f）：`architecture.spec.ts` 现在规定**核心（`src/host`）对 `src/sources`
只允许 `import type`**，值依赖一律报红。核心对适配器剩下的唯一依赖是 `rpc/shared.ts` 的
`import type { SessionQueryLike }`（纯类型，运行时不存在）。这条就是「核心只认注册表」的防回归；
下次谁在核心直接调适配器的函数，测试会当场红。

## 验证

> 1.5 定稿：每条验收标准 → 一条可执行命令 + 预期输出。工作目录 `/Users/dae/Downloads/codes/dsh-workflow-lite`。

| # | 命令 | 预期输出 |
|---|---|---|
| 1 | `grep -ri specrune src/host src/client src/shared --include="*.ts" --include="*.tsx" \| grep -v "src/sources/specrune"` | **空**（0 行）。当前基线：host 13 + client 13 + shared 5 = 31 个文件命中，须降到 0 |
| 2 | `grep -n "deps.follow\|deps.derived" src/host/rpc/graph.ts src/host/rpc/run.ts src/host/rpc/plan.ts` | **空**。当前基线：`rpc/run.ts` 15 处、`rpc/graph.ts` 8 处、`rpc/plan.ts` 3 处 |
| 3 | `grep -n "stat(workflowFile" src/host/triggers/graphs.ts` | **空**（触发器改为向 registry 取图）。当前基线：1 处（第 120 行） |
| 4 | `grep -rn "registry.snapshot\|registry.byKey\|registry.instanceOf" src/host/` | 三路各至少 1 处：`rpc/graph.ts`（图加载）、`triggers/graphs.ts`（触发取图）、`rpc/plan.ts` 或 `rpc/run.ts`（计划 / 实例） |
| 5 | `pnpm --config.verify-deps-before-run=false test` | 全绿；全量 160 个测试文件，含 15 个涉及本改动的。**基线：`tests/host/watchKit.spec.ts` 1 例 + `tests/client/listView.spec.ts` 2 例**（这两个文件存在；改完后这两处不得新增失败） |
| 6 | `pnpm --config.verify-deps-before-run=false exec tsc --noEmit` | 0 error |
| 7 | `pnpm --config.verify-deps-before-run=false exec biome check src/ tests/` | 0 diagnostic（阶段 1 搬迁后 import 顺序会触发 `organizeImports`，用 `biome check --write src/` 修，再复跑） |
| 8 | `pnpm --config.verify-deps-before-run=false build` | 生成 `lib/index.mjs` / `lib/client.js`，无报错 |
| 9 | `git merge upstream/main` → 成功；`git status --short` | 合并成功、工作区干净（当前 `Already up to date`——上游无新提交） |
| 9b | `tests/architecture.spec.ts` 的「核心对 sources 只能 import type」 | 绿；变异（核心加一行值 import）→ 红。**这是验收 #5 的可测替代指标** |
| 9c | `grep -n "deps.follow\|deps.derived" src/host/rpc/*.ts` + `grep -n "stat(workflowFile" src/host/triggers/graphs.ts` | 均为空（合并面可枚举） |
| 10 | `grep -c "@experimental" src/shared/graphSource.ts` + `grep -c "apiVersion" src/shared/graphSource.ts` | 各 ≥ 1（接口标 experimental、带版本号） |
| 11 | `grep -rn "GraphInstance" src/sources/specrune/ src/host/rpc/run.ts src/host/rpc/follow.ts` | 适配器实现 + 核心两处消费（`run/load`、`follow/control`） |

**落地顺序（方案 A，两阶段）**：
1. 阶段 1 纯搬迁 → 跑 #1（应只剩 `src/sources/specrune/`）+ #5~#8 全绿 → 提交。
2. 阶段 2 抽接口 → 跑 #1~#4、#10、#11 全绿 → 提交。
3. 阶段 3 缓存与 merge 验证 → #9。

**前置阻塞（1.5 发现）**：本会话的 DSH 文件沙箱是 `workspace-write`（仅 `/Users/Dae/Downloads/codes/SpecRune`），
而实现目标仓库 `/Users/dae/Downloads/codes/dsh-workflow-lite` 在工作区之外——**写入与 `pnpm test` 均被拒**
（实测 `touch` 报 `Operation not permitted`，`vitest` 报 `EPERM: vitest.config.ts.timestamp-*.mjs`）。
**必须先取得该路径的写权限（danger-full-access 或把该仓库纳入工作区），否则 2.1 无法执行。**

## 回滚

阶段 1、2 各自独立提交；任一阶段出问题回退该提交，不影响另一段。
