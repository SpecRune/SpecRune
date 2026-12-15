# 派生图来源解耦：核心只认只读图

> **1.2 调研后定稿**（证据见 `research.md`）。推荐方案 A，分两阶段：先纯搬迁（零行为变化），再抽接口。

## Goal

把「SpecRune 任务」从 dsh-workflow-lite 核心层移出去：核心只接收**一张只读图 + 事件流**，
SpecRune 变成外部适配器，使合并上游更新不再冲突，并让其他任务系统（Linear / Jira / GitHub
Issues）能接同一套机制。

**一句话**：核心只认只读图，SpecRune 退成适配器。

**这个目标解决的问题**（来自上游维护者 xiaoso456 在 PR #7 的评价，PR 已关闭）：

> 目前这个写法和 specrune 耦合似乎有点严重，如果接受外部来源，核心层也应该只认「一张只读图」，
> 不该认识「SpecRune 任务」，但是现在代码处处掺杂着 specrune 的特殊判断和逻辑

> 1. 建议只 workflow-lite 提供通用扩展点，对外订阅或被动接收外部事件，提供工作流图呈现相关能力。
>    **且 workflow-lite 现有相关行为也要通过该扩展点实现，防止对内对外不一致**。同时还要考虑后续版本兼容性维护
> 2. 外部服务独有的命令结果解析等逻辑，不要耦合到 workflow-lite 核心代码中，应该独立实现

**现状证据**（1.2 实测，HEAD `feat/specrune-derived-graph` 774186a）：

| 层 | 掺了什么 |
|---|---|
| `src/host/deriveGraph.ts` | `TaskFact`（38-52）、`FOLLOW_SOURCE`（55）、`SPECRUNE_STEP_PRESETS` 14 步（93-108）、`STEP_BRANCHES`/`STEP_SUBSTITUTE`/`RESOURCE_EDGES`（337-360, 538-540）、`deriveDocument`（542-657） |
| `src/host/workflowSteps.ts` | 解析 `--step 2.1`（90-109）、`specrune_implement` 派发（140-147）、`task create/start` 边界（122-139, 174-223） |
| `src/host/stepSignals.ts` | `fileStepOf` 认 `prd.md`/`review.md`/`implement.jsonl`（215-249）、`skillStepOf` 认 `specrune-*`（375-384） |
| `src/host/specruneTask.ts` | 整个文件：`followPatch`（125-192）、`ensureDerived`（221-360）、`registerSpecruneFollow`（369-434） |
| `src/host/followTasks.ts` | 扫 `.specrune/tasks`（133, 164, 171）、`phase` 映射（108） |
| `src/host/runs/derived.ts` | `DerivedRuns` 内存实例（36-50, 66-...） |
| `src/host/projections.ts` | 投影格式 + `projectionSlug` 解析 `.specrune/tasks/`（75-80） |
| `src/host/rpc/shared.ts` | `RpcDeps` 的 3 个 SpecRune 依赖：`derived` / `follow` / `sessionQuery`（32-38） |
| `src/host/rpc/graph.ts` / `run.ts` / `plan.ts` / `follow.ts` | 派生图分支（`graph/load` 164-244、`run/load` 121-122、`plan/build` 74-84、`follow/control` 31-85） |
| `src/host/triggers/graphs.ts` | 直接 `stat(workflowFile(...))` 取图（117-129）；`launcher.ts`/`service.ts` 的 `isFollow`（40, 79, 163） |
| `src/client/**`（13 文件） | `source === 'specrune'` 的只读 / 跟随标 / 分组 / 文案（`useWorkflow.ts:493`、`workflowList.ts:79,110`、`WorkflowRow.tsx:45` 等） |
| `src/shared/**`（5 文件） | `source?: 'specrune'`（`wire/graph.ts:66-67`、`types.ts:836-837`）、`runState.ts:714`、`appearance.ts:76,88`、`wire/follow.ts:2` |

**耦合面**：**31 个文件**（host 13 / client 13 / shared 5），`src/host` 123 行出现 `specrune` 字样。

**冲突代价**：`git diff --name-status upstream/main...HEAD` = **80 M / 37 A**（117 文件、+15543 行）；
prd 预判的「两次合并 19 个冲突文件」待按 `148c218` / `fcc1c84` 的解决记录复核（见 `review.md`）。

## Requirements

1. **核心提供通用扩展点**：注册「只读图来源」（`readonly-graph-source`），核心只认它，
   不出现 `specrune` 字样；**现有三路（文件图 / 触发器 / 派生图）也走同一扩展点**。
2. **适配器独立**：`specruneTask` / `workflowSteps` / `stepSignals` / 图生成 / 跟随扫描 / 投影缓存里的
   SpecRune 知识，移到独立目录（`src/sources/specrune/`，先同仓子目录）。
3. **实例与暂停/继续**：`DerivedRuns` 的实例视图、`follow/control` 的暂停/继续，经**来源的实例**能力
   接回核心（`ReadonlyGraph` 只覆盖图，覆盖不了实例）。
4. **版本兼容**：扩展点接口标 `@experimental` + `apiVersion`，字段只增不删；用一次真实上游 merge
   验证演进稳定性（上游明确提了「后续版本兼容性维护」）。

## Acceptance Criteria

- [ ] 适配器目录外零命中：`grep -ri specrune src/host src/client src/shared --include="*.ts" --include="*.tsx" | grep -v "src/sources/specrune"` 输出为空。
- [ ] 三路走同一注册表：`grep -n "deps.follow\|deps.derived" src/host/rpc/graph.ts src/host/rpc/run.ts src/host/rpc/plan.ts` 为空；`grep -n "stat(workflowFile" src/host/triggers/graphs.ts` 为空（改为向 registry 取图）；三条路径（文件图 / 触发器 / 适配器）各有单测覆盖。
- [ ] 功能不退化：`pnpm test` 全绿（全量 160 个测试文件，含 15 个涉及本改动的）；`pnpm exec tsc --noEmit` 与 `pnpm exec biome check src/ tests/` 通过；`grep -ri specrune src/host | grep -v "sources/specrune"` 为空。
- [ ] **核心对适配器只剩类型依赖**：`tests/architecture.spec.ts` 断言 `src/host → src/sources` 的边
      全部是 `import type`，出现值依赖即红（已实现；变异验证：在 `rpc/graph.ts` 加一行
      `import { deriveDocument } from 'sources/specrune/graph.ts'` → 该例红）。
      **这是「合并上游不改核心文件」的可测前置条件**：核心不再有 SpecRune 特判，
      上游改核心时撞到的是通用代码。
- [ ] **合并面可枚举**：`grep -n "deps.follow\|deps.derived" src/host/rpc/*.ts` 为空、
      `grep -n "stat(workflowFile" src/host/triggers/graphs.ts` 为空、`RpcDeps` 不含 SpecRune 专属字段。
- [ ] **merge 动作本身可执行**：`git merge upstream/main` 成功且 `git status` 干净。
      上游当前无新提交，「零冲突」要等上游下次发版后按同一命令复核——
      原写法「用一次真实 merge 验证零冲突」在无新提交时不可检验，
      2026-12-10 按用户决定改为上面三条（见 `review.md` F5）。
- [ ] 版本兼容：`GraphSource` 接口标 `@experimental` 且带 `apiVersion: 1`；单测覆盖「快照 `undefined` / 事件缺 `at` / 未知 `apiVersion` 降级」三种情况。
- [ ] 实例与暂停/继续不退化：`run/load`、`run/latest`、`follow/control` 对适配器实例仍工作；`tests/host/derivedInvariants.spec.ts` 全绿。

## 交付物

- 核心扩展点（`ReadonlyGraph` / `GraphEvent` / `GraphSource` / `GraphSourceRegistry` + 注册表 + 文档）
- SpecRune 适配器（`src/sources/specrune/`，含实例与投影缓存）
- 现有三路改造（`graph/load`、`triggers/graphs.ts`、`plan/build`、`run/load`、`follow/control`、`RpcDeps` 瘦身）
- 测试与迁移说明（15 个测试文件 + 一次真实 merge 验证）

## Out of Scope

- 不向上游提 PR（维护者已说明收益不大；本次重构是为了**自己**的合并成本与可扩展性）。
- 不接其他任务系统（只留出接口，不实现 Linear/Jira 适配器）。
- 不改 SpecRune 仓库。
