# 设计：派生图来源解耦

> 1.2 定稿。方案 A（核心只认只读图 + 事件流，三路都做来源），**分两阶段**：先纯搬迁（零行为变化），
> 再抽接口。证据见 `research.md`。

## 一、核心接口（实现后的形状）

> 2026-12-10 按实现回填（F4）：原稿写的是 `snapshot()` / `GraphSourceRegistry`，实际落地是
> `list()` + `graphOf()` + `GraphRegistry`，`readonly` 也从字面量 `true` 变成 `boolean`
>（文件图来源要回 `false`）。契约文件 `src/shared/graphSource.ts`。

```ts
/** 一张只读图：核心需要的全部信息，不含任何业务语义。 */
interface ReadonlyGraph {
  key: string            // 稳定身份（缓存键、布局键、设置键）
  title: string          // 展示名
  document: WorkflowDocument  // 就是普通图；核心不解析内容
  readonly: boolean      // true = 核心禁用改图 / 执行 / 触发器
  sourceId: string       // 来源身份
  sourceLabel: string    // 来源给的展示名（i18n 不写死）
  version?: string       // 变更标识（触发卡片按它缓存；含义归来源）
  problems?: ValidationProblem[]  // 读入阶段的保存级问题
  warnings?: GraphWarning[]       // 算完之后的形状提示
}

/** 一个事件：告诉核心「这张图变了」。已定义、未接线（见 review.md F2）。 */
interface GraphEvent { key: string; graph: ReadonlyGraph; at?: number }

/** 一个来源：核心暴露给外部的唯一入口。 */
interface GraphSource {
  id: string
  apiVersion: number
  list(query?: GraphQuery): Promise<readonly WorkflowEntry[]>
  readonlyOf?(name: string): boolean | undefined   // 轻量：不读图
  graphOf(name: string, query?: GraphQuery): Promise<ReadonlyGraph | undefined>
  subscribe?(listener: (event: GraphEvent) => void): () => void
  // 实例（可选，跟随外部任务的那种来源才给）
  instances?(session: string | undefined, all: boolean): Promise<InstanceSummary[]>
  instance?(id: string): InstanceView | undefined
  instanceSourceOf?(id: string): GraphInstanceSource | undefined
  instanceSessionOf?(id: string): string | undefined
  instanceRestoredOf?(id: string): boolean
  instanceIdOf?(name: string): string | undefined
  removeInstance?(id: string): boolean
  ensureInstance?(name: string, session: string | undefined): Promise<string | undefined>
  instanceClosedOf?(id: string): boolean
  workflowClosedOf?(name: string): Promise<boolean>
  hintOf?(name: string, session: string): Promise<string | undefined>
}
```

**核心侧注册表**（`src/host/sources/registry.ts` 的 `GraphRegistry`）：
`register` / `all` / `list` / `graphOf` / `isReadonly` / `labelOf` / `subscribe` /
实例那一组转发 / `ensureInstance` / `removeInstance`。经 `ctx.provide('readonly-graph-source', …)` 对外。

**演进规则**：`GRAPH_SOURCE_API` 只升不降、字段只增不删；来源报出更高版本时不订阅它的
事件，只做只读展示（`tests/host/graphSource.spec.ts` 钉住）。

## 二、现有三路怎么接

| 路径 | 改造 |
|---|---|
| **文件图**（`graphs/<name>.json`） | 变成**内置来源**：`snapshot` 读文件，`subscribe` 挂文件监听；`graph/load` / `graph/save` 的仓储路径保留（文件图仍是「有文件可写」的那一种） |
| **触发器** | `triggers/graphs.ts` 不再 `stat(workflowFile(...))`，改成向 registry 要图（含 `readonly` 判断）；`launcher.ts` / `service.ts` 的 `isFollow` 换成 `graph.readonly` |
| **SpecRune** | 独立适配器：`snapshot` 读任务事实算图，`subscribe` 挂任务事件；实例走 `instances` / `instanceOf`；暂停/继续用 `GraphInstance.session` + 核心的 `SessionPort`（`restored` 挡住） |

**关键**：**图生成（`deriveDocument`）从核心搬到「来源」这一侧**。核心不再有「步骤预设」「分支边」
「资源边」这些业务规则；`assertGraphShape` 与 `stepsFromDocument` / `mergeSteps` 这类**图形状规则**留核心。

**三路统一后的调用**（核心侧）：

- `graph/load`：`registry.byKey(name)?.snapshot()` → 有图就直接用；没有才 `repository.load`（文件图来源兜底）。
- `plan/build`：`registry.byKey(name)?.snapshot()?.document` → 有就用；没有走 `compileWorkflow`（仓储）。
- `triggers/graphs.ts`：`registry.byKey(workflow)?.snapshot()` → 有图就按 `document` 找触发卡片；`readonly` 的来源跳过投递。
- `run/load` / `run/latest`：`registry.instanceOf(id)` / `registry.instances()` 先查；没有才 `RunService`（磁盘实例）。
- `follow/control`：`registry.instanceOf(id)?.session` → 用核心 `SessionPort.stop/send`；`restored` 挡住。

## 三、SpecRune 适配器的构成

```
src/sources/specrune/            （先同仓子目录，验证后再考虑独立包）
  index.ts            GraphSource 实现（snapshot + subscribe + instances）
  taskFacts.ts        读 .specrune/ 的任务事实（现 specruneTask.ts 的一半 + followTasks.ts）
  steps.ts            多信号步骤识别（现 workflowSteps.ts + stepSignals.ts 的业务部分）
  graph.ts            由步骤 + 阶段算图（现 deriveGraph.ts 的业务部分）
  presets.ts          14 步预设与分支边规则（现 SPECRUNE_STEP_PRESETS / STEP_BRANCHES 等）
  instances.ts        实例（现 runs/derived.ts 的 DerivedRuns 实现 GraphInstance）
  cache.ts            投影缓存（现 projections.ts 的格式，写进 graph-cache/<key>.json）
  settings.ts         派生图设置（现 store/derivedSettings.ts）
```

**核心保留**：`document` 规范、渲染、实例（`RunService` 与 `RunState` 形状）、甘特、布局、设置、校验、
`SessionPort`（暂停/继续的通用能力）。

**适配器与 SpecRune 的接线**：仍是 `ctx.inject(['specrune-task'])` 订阅 `onTaskChange`（服务契约见
SpecRune 仓的 `workflow-lite-bridge.md`）；适配器 `register` 到 registry，核心不再知道
`specrune-task` 这个名字。

## 四、投影缓存与实例的归属

- **投影缓存**：格式与版本（`PROJECTION_VERSION` / `SIGNALS_REV`）**归适配器**；核心提供
  `graph-cache/<key>.json` 的目录与原子写。`projectionSlug` 的 `.specrune/tasks/` 解析也归适配器。
- **实例**：`DerivedRuns` 的**状态与视图**（`sessionOf` / `restoredOf` / `sourceOf`）**归适配器**；
  核心提供 `GraphInstance` 形状与 `run/load` / `run/latest` / `follow/control` 的通用处理。
- **布局 / 设置**：`layouts/<key>.json` 与 `graph-cache` 同级、按 `key` 归属，核心管；
  `derived-settings/` 变成通用 `graph-settings/<key>.json`（来源可读可写，核心只做合并）。

## 五、风险与缓解

| 风险 | 缓解 |
|---|---|
| 抽接口时大量改核心 → 与上游一次大冲突 | **分两阶段**：阶段 1 只做目录搬迁（零行为变化、全量测试），阶段 2 才抽接口；每阶段独立提交 |
| 接口覆盖不全（实例 / 投影 / 暂停继续 / 触发器取图） | 接口先按本设计的 `GraphInstance` / `graph-cache` 覆盖；用一次真实 merge 验证稳定性 |
| 现有触发器行为退化 | 落地顺序：先让**文件图**走新接口 → 跑通全量 → 再切 SpecRune（design 原建议保留） |
| 15 个测试文件需改 import 与断言 | 阶段 1 搬迁时**只改 import 路径**（断言不动），阶段 2 再按接口更新断言；`derivedInvariants` 的四条不变量必须全绿 |

## 备选方案

| 方案 | 内容 | 结构变化 | 改动面 | 风险 | 对上游合并 |
|---|---|---|---|---|---|
| **A（推荐）** | 核心只认 `ReadonlyGraph` + 事件流，三路都做来源；适配器独立目录 | 核心瘦身（去掉 `RpcDeps` 3 字段与 15 处 `deps.derived` 分支），适配器 +~2500 行 | 31 个文件（13 host / 13 client / 5 shared）+ 新目录 | 接口覆盖不全；一次性抽完会与上游大冲突 | 核心改动集中到「注册表 + 三路收敛」，适配器新文件不冲突 |
| B | 只把 SpecRune 逻辑搬出核心（目录搬迁 + 适配器），核心保留 `source: 'specrune'` 与 `follow/*` | 核心仍懂「派生」；`RpcDeps` 仍带 3 字段 | 约 15 个 import + 5 处 RpcDeps | 上游建议 1 前半句未满足；`rpc/run.ts` 15 处分支继续冲突 | 仍会与上游在 `rpc/run`、`RpcDeps` 上冲突 |
| C | 维持现状 | 无 | 0 | 每次合并 5-19 冲突（待复核）；后续抽取代价递增 | 最差 |

**推荐 A**，因为：上游建议 1 明确「核心只认只读图」**且**「现有行为也走该扩展点」；A 同时满足两条。
**为什么不选 B**：B 只搬不抽，核心仍懂 `source: 'specrune'` 与 `deps.derived`，下次合并照样在
`rpc/run.ts`（15 处）与 `RpcDeps`（3 字段）上冲突；「对外扩展点」也不存在，Linear / Jira 接不进来。
**为什么不选 C**：C 是已证代价（80 M / 37 A 的合并面），越拖越深。

## 决策摘要

- **选择**：方案 A，分两阶段（1 纯搬迁 → 2 抽接口）。
- **原因**：上游明确指出「核心只认只读图」，且要求现有路径也走同一扩展点；A 是唯一同时满足两条的方案。
- **代价**：适配器变胖（+~2500 行），核心变瘦（`RpcDeps` 去掉 3 字段、`rpc/run.ts` 去掉 15 处派生分支）；
  15 个测试文件要改 import / 断言。
- **影响范围**：`src/host/deriveGraph.ts`、`specruneTask.ts`、`workflowSteps.ts`、`stepSignals.ts`、
  `followTasks.ts`、`runs/derived.ts`、`projections.ts`、`store/derivedSettings.ts`、`rpc/*`、
  `triggers/graphs.ts` / `launcher.ts` / `service.ts`、`src/shared/wire/graph.ts` / `types.ts` / `runState.ts`、
  `src/client` 13 个文件。
- **重新评估条件**：若上游 DSH 自己提供「只读图来源」服务（当前 0.2.1-rc.2 没有，见 `research.md` 六.1），
  直接对齐它的接口；若上游 `main` 已重构 `RpcDeps` / `rpc/run`，A 的接口按新结构重做。
