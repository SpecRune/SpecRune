# Review ledger — 派生图来源解耦

> 结论（Round 1）：**Candidate: red**。实现本身三阶段已落地并提交（7509cec / 6ac4548 / f900c8f），
> 6 条验收里 4 条通过；卡住的是**扩展点契约没有单测**（F1）、**事件流是死代码**（F2）、
> 以及**验收 #5「真实 merge 零冲突」无法检验**（F5）。

## Findings

### F1 · major · src/host/sources/registry.ts / src/shared/graphSource.ts
Evidence: `GraphRegistry` 的契约行为没有任何直接测试——`grep -rn "apiVersion\|GraphRegistry" tests/`
只命中「在测试里构造一个实例当依赖」（`graphDerived.spec.ts:106,159`、`projections.spec.ts:94`），
没有一条断言 `register` / 注销 / 多来源优先级 / `readonlyOf` 未命中回退 / `apiVersion` 降级不订阅。
而 `prd.md` 验收 #5 明确要求「单测覆盖「快照 `undefined` / 事件缺 `at` / 未知 `apiVersion` 降级」三种情况」。
- R1 open: 新增 ~120 行的对外契约（`graphSource.ts` + `registry.ts` + `files.ts`）只有间接覆盖，
  上游合并或后续改来源注册逻辑时没有回归网。
- Fix1 fixed (d8fb37f): 新增 `tests/host/graphSource.spec.ts`（12 例）：先注册先认领 / 注销交棒 /
  无来源认领 / `readonlyOf` 命中不读图 / 版本高于核心不订阅 / 事件原样转发（`at` 缺省不改写）/
  未实现 `subscribe` 照常工作 / 实例那一组全转发 / 无实例能力回空不抛 / 文件图来源的
  「有·没有·坏文件」三态。**变异验证**：去掉 `register` 的 `apiVersion` 判断 →
  「版本高于核心…不订阅」红；去掉 `isReadonly` 的 `readonlyOf` 快路径 → 「readonlyOf 给了就优先用」红。
  等 Round 2 复核。

### F2 · major · src/shared/graphSource.ts: GraphEvent / GraphSource.subscribe
Evidence: `grep -rn "graphs.subscribe\|registry.subscribe" src/` → 空；两个来源（`files.ts`、
`specrune/index.ts`）都没实现 `subscribe`。`GraphEvent` 与 `subscribe` 是公开契约的一部分
（design 一「事件流」、上游建议 2「对外订阅或被动接收外部事件」），但**既没有实现者也没有消费者**。
- R1 open: 要么接上（适配器 `subscribe` 接 `specrune-task` 的 `onTaskChange`，核心转发给画布刷新），
  要么在接口上明确标「预留、未接线」并让 F1 的测试把「未实现 subscribe 的来源照常工作」钉住。
- Fix1 fixed (d8fb37f): 选第二条——`GraphEvent` / `GraphSource.subscribe` / `GraphRegistry.subscribe`
  的文档都写明「已定义、未接线」（核心还没有订阅者、两个内置来源都没实现，画布走 RPC 轮询；
  留契约是因为上游建议 2 要求「对外订阅或被动接收外部事件」），并由
  `tests/host/graphSource.spec.ts` 的「没实现 subscribe 的来源照常工作」钉住。
  等 Round 2 复核（prose + 行为测试两半）。

### F3 · minor · src/host/rpc/graph.ts:107-113
Evidence: `graph/list` 先 `await deps.repository.list()`，紧接着 `deps.graphs.list()` 里
文件图来源（`files.ts` 的 `list`）又调了一次 `repository.list()`——每次列表读两遍仓储。
- R1 open: 文件图条目本来就要从仓储拿（`triggers` / `versions` / `tags` 全在那里），
  注册表那次的返回值被 `known` 过滤掉了一半用途。
- R1 deferred: 要消掉双读得让 `GraphSource.list` 接收「核心已取的文件图条目」，为这点性能把契约
  拧弯不值得；`repository.list()` 内部有 `facts` 缓存兜底，第二次扫描基本是内存操作。
  下次真觉得列表慢再看。

### F4 · minor · design.md 一（核心接口）vs 实现
Evidence: design 的接口名是 `snapshot()` / `GraphSourceRegistry`，实现是 `list()` / `graphOf()` /
`GraphRegistry`；`ReadonlyGraph.readonly` 在 design 写成字面量 `true`，实现是 `boolean`
（文件图来源要返回 `false`）。文档与代码已经漂移。
- R1 open: 3.2 更新规范时按实现改写 design 的接口一节。
- R1 deferred → 3.2：接口改名属于「文档与实现对齐」，归 3.2 更新规范那一步，不在修复轮里改 design。
- R2 已处理（收尾时补做）：3.2 改的是 `.specrune/spec/`，没动 `design.md`；3.4 按实现回填了
  `design.md` 的「一、核心接口」——改成 `list()` / `graphOf()` / `GraphRegistry` / `readonly: boolean`
  的真实形状，并注明「已定义、未接线」与演进规则。doc-only，不影响代码。

### F5 · major（验收无法检验）· 验收标准 #5
Evidence: `git merge upstream/main` → `Already up to date.`；`git rev-list --count HEAD..upstream/main` = 0。
上游当前没有新提交，**「真实 merge 零冲突」这一条没有可检验的对象**。
- R1 open: 需要用户决定——接受「合并动作已跑通、工作区干净」作为弱验证并推迟真验证，
  还是把这条验收改成可测的替代指标（如「本次改动对 `src/host` 的净新增行数」）。
- R2 rejected（用户裁决 2026-12-10）：**用户选「改验收标准为可测的替代指标」**。原写法
  「用一次真实 merge 验证零冲突」在「上游无新提交」时不可检验，已换成三条可测指标
  （`prd.md` 验收 #4/#5/#6）：
  ① `architecture.spec.ts` 断言 `src/host → src/sources` 只有 `import type`（含变异验证）；
  ② 合并面可枚举：`deps.follow|deps.derived` 与 `stat(workflowFile)` 均为空、`RpcDeps` 无 SpecRune 字段；
  ③ `git merge upstream/main` 成功且 `git status` 干净。
  三条在 Round 2 逐条跑过（结果见下）。上游下次发版时按 ③ 的原命令复核「零冲突」。

### F6 · minor · src/sources/specrune/index.ts:readonlyOf
Evidence: `readonlyOf` 用 30 秒的名字缓存；缓存为空时一律回 `undefined`，注册表据此退回 `graphOf`
（对派生图 = 扫任务目录 + 读投影）。判只读是保存 / 执行 / 触发器投递前的热路径。
- R1 open: 功能正确（`graphOf` 兜得住），只是首次调用多一次扫描。
- R1 deferred: 首次调用多一次扫描（有 30 秒名字缓存 + 任务目录 mtime 缓存兜底），
  改它要动 `readonlyOf` 的同步契约（现在是同步，热路径要的就是这个）。不值得。

### F7 · blocker · src/index.ts（装配处）
Evidence: 阶段 2 把适配器写好、也 `import` 了 `createSpecruneSource`，但 `index.ts` 里只
`graphs.register(createFileSource(...))`，**没有注册 SpecRune 来源**。结果注册表里只有文件图，
`graph/list` 只返回文件图——用户工作流中心里「跟随任务」那一整组（本机 343 个任务）全部消失。
所有单测都是绿的：它们各自 `new GraphRegistry()` 再手动注册两个来源，**没有一条测真实装配**。
- R2 open（脚本化验证时发现，非对话发现）：起因为「适配器写好了但没接上」。
- Fix1 fixed (7be44be): 在 `registerSpecruneFollow` 之后 `graphs.register(createSpecruneSource({…}))`；
  新增两条**源码断言**（`tests/host/graphSource.spec.ts` 的「装配：来源都要接上」）：
  文件图与 SpecRune 都 `graphs.register(...)`、`ctx.provide(GRAPH_SOURCE_SERVICE, ...)` 真的调了。
- R3 verified: 变异「把 SpecRune 注册那行改成恒不执行的表达式」（先 grep 确认落地）
  → `graphSource.spec.ts`「文件图与 SpecRune 都注册成了来源」**红**；还原后绿。

### F8 · minor · src/shared/graphSource.ts:17,28
Evidence: 69c105e 删掉订阅逻辑后，契约模块文档里还写着「未知版本降级为『只读展示、**不订阅**』」
与「核心只用 `list` / `graphOf` 做只读展示，**不订阅**它的事件」——描述的是已经不存在的分支。
- R3 open → Fix1 fixed (2507033): 改成「高版本来源照常注册并供图，多出来的字段旧核心忽略，
  所以不需要降级分支」。
- R3 verified (prose): 同一轮重读该文件全文，`grep -n "降级\|不订阅"` 只剩新写的
  「不需要降级这类分支」一句，其余描述与实现一致。

## Rounds

### Round 0 — 2026-12-10（规划，未开工）

Diff: 无（任务刚建）
Reviewer: —
Candidate: —
Notes:

- 本任务**尚未开始实施**。四件套已写，用于流程可视化试验：
  用 workflow-lite 把「长线任务」画成画布工作流，检查模板图能否承载多阶段任务。
- 阶段 1（纯搬迁）与阶段 2（抽扩展点）分开提交，便于回滚与分轮核查。

### Round 0.5 — 2026-12-10（1.2 调研后重写 prd/design）

Diff: 无代码改动（只改 prd.md / design.md，新增 research.md）
Reviewer: 1.2 调研（本会话）
Notes:

- **调研推翻了 prd 现状表的范围**：原表只列 6 个文件，实测 31 个（host 13 / client 13 / shared 5，
  host 123 行 `specrune` 字样），且漏了 `RpcDeps` 的 3 个依赖、`triggers/graphs.ts` 直接
  `stat` 文件、`rpc/run.ts` 的 15 处派生分支。理由是逐文件 `grep` 与 `RpcDeps` 读取（见
  `research.md` 一/二/四）。**prd 已按实测重写**。
- **调研推翻了 design 的三概念**：`ReadonlyGraph` / `GraphEvent` / `GraphSourceRegistry` 覆盖不了
  **实例**（`DerivedRuns` 状态、暂停/继续）与**投影缓存**（`projections/`）。**design 已补**
  `GraphInstance` 与通用 `graph-cache`。
- **「两次合并 19 个冲突文件」待复核**：本次用 `git diff --name-status upstream/main...HEAD`
  （80 M / 37 A）作合并成本上界；19 这个数需按 `148c218` / `fcc1c84` 的解决记录复核。

### Round 1 — 2026-12-10（实现后首次审查）

Diff: `774186a..HEAD`（7509cec 阶段 1、6ac4548 阶段 2、f900c8f 阶段 3）；
工作区干净（`git status` 0 条）
Mutations:
- `registry.isReadonly` 恒返回 `false` → `tests/host/graphDerived.spec.ts` **24 例红**
- 触发器把 `idOf` 移回 `readGraph` **之后**（复现竞态）→ `tests/host/store/workflowIdentity.spec.ts` **1 例红**
- 核心 `rpc/graph.ts` 直接 `import { deriveDocument } from 'sources/specrune/graph.ts'`（值依赖）
  → `tests/architecture.spec.ts` **1 例红**（已确认变异落地后才跑）
Reviewer: 主会话（串行模式，未派 `specrune-check`）
Candidate: **red**
New: F1, F2, F3, F4, F5, F6
Verified: —

**验收逐条**（prd 的 6 条）：

| # | 验收 | 结果 | 证据 |
|---|---|---|---|
| 1 | 适配器目录外零 `specrune` | **通过** | `grep -rn -i specrune src/host src/client src/shared \| grep -v sources/specrune` → 空 |
| 2 | 三路走同一注册表 | **通过** | `graph/load`+`graph/list` → `deps.graphs.graphOf/list`（rpc/graph.ts:136,109）；`plan/build` → `readonlyDocument`（rpc/plan.ts）；触发器 → `createTriggerGraphs(stored, (name) => graphs.graphOf(name))`（index.ts:163）；`run/*` → `deps.graphs.instance/instances/instanceSourceOf`；`follow/control` → `graphIdOf`/`workflowClosedOf`/`hintOf`；`pack/*` → `deps.graphs.isReadonly` + `graphOf` |
| 3 | 功能不退化 | **通过** | `test` 1211 passed / **3 failed**（watchKit 1 + listView 2，与改动前基线逐例一致）；`tsc --noEmit` 0 error；`biome check` 0 error；`build` ✔ |
| 4 | 版本兼容 | **部分** | 接口标 `@experimental`、`GRAPH_SOURCE_API = 1`、`register` 对更高版本不订阅——**但无测试**（F1） |
| 5 | merge 零冲突 | **无法检验** | `git merge upstream/main` → `Already up to date`（F5） |
| 6 | 实例与暂停/继续不退化 | **通过** | `graphDerived.spec.ts` 111 例全绿（含恢复、owner 归属、restored、hint 文案）；`derivedInvariants` 全绿 |

**候选判定**：存在 2 条 major（F1 契约无单测、F2 事件流死代码）+ 1 条无法检验的验收（F5），
按「green 需要没有新 blocker/major 且所有 finding 终结」→ **red**。
F3/F4/F6 为 minor，可在同一轮修复里一并处理或记 deferred。

### Round 1 修复轮 — 2026-12-10（2.3）

Diff: `d8fb37f`（新增 `tests/host/graphSource.spec.ts` + 事件流标注「未接线」）
Reviewer: 主会话（串行模式）
状态: **F1 / F2 已 fixed，等 Round 2 复核**；F3 / F4 / F6 deferred（理由见各条）；
F5 **等用户裁决**（defer 一条 major 需要用户同意）

修复轮的数字对比（基线 1211 / 3）：

| 项 | 修复前 | 修复后 |
|---|---|---|
| 测试 | 1211 passed / 3 failed | **1223 passed** / 3 failed（新增 12 例） |
| 测试文件 | 157 | 158 |
| 失败用例 | watchKit 1 + listView 2 | 同一组，逐例一致 |
| `tsc --noEmit` | 0 error | 0 error |
| `biome check` | 0 error | 0 error |
| `build` | ✔ | ✔ |

变异记录（本轮）：
- 去掉 `register` 的 `apiVersion` 判断 → `graphSource.spec.ts`「版本高于核心…不订阅」红
- 去掉 `isReadonly` 的 `readonlyOf` 快路径 → `graphSource.spec.ts`「readonlyOf 给了就优先用」红
  （两次都先 `grep` 确认变异落地才跑）

### Round 2 — 2026-12-10（修复后复核）

Diff: `d8fb37f`（Round 1 的修复）+ SpecRune 侧的 `prd.md` / `implement.md` 验收改写（F5 的用户裁决）
工作区: `dsh-workflow-lite` 干净（0 条未提交）；本轮**没有改任何代码**
Mutations:
- 去掉 `isReadonly` 的 `readonlyOf` 快路径（本轮重做，先 `grep` 确认落地）
  → `tests/host/graphSource.spec.ts`「readonlyOf 给了就优先用」**红** → 已还原（`git status` 0 条）
- （沿用 Round 1 修复轮）去掉 `register` 的 `apiVersion` 判断 → 同文件「版本高于核心…不订阅」红
Reviewer: 主会话（串行模式）
Candidate: **green**
New: —（本轮没有新 finding）
Verified: F1, F2
Rejected: F5（验收已按用户裁决替换）
Deferred: F3, F4, F6

**旧 finding 复核**（每条都在当前代码上重验过）：

| id | 状态 | 复核方式 |
|---|---|---|
| F1 · major | **verified** | `graphSource.spec.ts` 12 例全绿；变异（去掉 `readonlyOf` 快路径）红。覆盖了验收要求的「快照 undefined / 事件缺 `at` / 未知 `apiVersion` 降级」三种情况 |
| F2 · major | **verified** | 事件流三处文档均写「已定义、未接线」；「没实现 `subscribe` 的来源照常工作」这条测试绿（prose + 行为两半都成立） |
| F3 · minor | deferred | 理由见该条（消双读要把 `list` 契约拧弯，`repository.list()` 有 facts 缓存兜底） |
| F4 · minor | deferred → 3.2 | 接口名漂移归「更新规范」那一步改 |
| F5 · major | **rejected** | 用户裁决改验收；三条可测指标在下面逐条跑过 |
| F6 · minor | deferred | 理由见该条（改它要动 `readonlyOf` 的同步契约） |

**改写后的验收 #4/#5/#6 实跑**：

| # | 命令 | 结果 |
|---|---|---|
| 4 | `vitest run tests/architecture.spec.ts` | **6 passed**；变异（核心加一行值 import）→ 红 |
| 5 | `grep -n "deps.follow\|deps.derived" src/host/rpc/*.ts` / `grep -n "stat(workflowFile" src/host/triggers/graphs.ts` | **均为空** |
| 6 | `git merge upstream/main` → `Already up to date.`；`git status --short` | 合并成功；**0 条**未提交 |

**全量复跑**（Round 2）：

```
Test Files  2 failed | 156 passed (158)
Tests       3 failed | 1223 passed (1226)
```

3 例失败与改动前基线**逐例一致**（watchKit 1 + listView 2），未新增。

**候选判定**：本轮是 fresh check、没有改代码/规格/任务产物（只写本账本）、没有新 blocker/major、
账本里所有 finding 都已终结（verified / rejected / deferred），故 **Candidate: green**。
按 `specrune-review`，最终 `Verdict` 由主会话记。

## 复盘

**要不要复盘**：要，但不是因为功能 bug。2.2 只走了 **1 圈**（Round 1 fail → 修复 → Round 2 pass），
按 `3.1` 的判据「反复 fail 2 圈以上」不成立。真正值得复盘的是**同一类问题出现了两次**——
不是代码错，是**验证动作本身没被验证**。这类问题的代价是「假绿」：测试通过、结论写进账本，
但证据是空的。

### 两次实例

| # | 现象 | 当时的错误结论 |
|---|---|---|
| 1 | 变异 C（给 `rpc/graph.ts` 加一行值 import）用 python 替换锚点时锚点不匹配，**文件没变**，跑 `architecture.spec.ts` 全绿 | 差点记成「分层测试抓不住值依赖」。`grep` 确认落地后重做，才红 |
| 2 | 新写的 `graphSource.spec.ts` 里 `expect(promise).resolves.toBeX()` **漏了 `await`**，Vitest 只往 stderr 打了一行，测试报 12 passed | 差点记成「12 例全绿」。改成 `await expect(...)` 后才真断言 |

### 根因分类

- **D. Test Coverage Gap（变体）**：被「测」的不是产品代码，而是**验证判据**——
  变异有没有落地、断言有没有执行。产品测试有覆盖，验证步骤没有。
- **E. Implicit Assumption**（两条都是同一句假设）：
  1. 「我改了文件」= 文件真的变了（替换失败静默）；
  2. 「跑绿」= 断言真的执行了（浮空 promise 不算失败）。

### 为什么之前的规范没拦住

`specrune-review` 的 Mutation proof 第 3 步**已经写了**「Confirm the mutation landed
（`grep` / `git diff` the changed lines）——a multi-line replace that silently matched nothing
produces a fake green」。规则存在，**执行时漏了**。所以问题不在缺规范，在缺「不靠记性」的执行机制。

### 预防机制（强 → 弱）

| # | 机制 | 具体动作 | 状态 |
|---|---|---|---|
| 1 | 测试 | 断言必须 `await`：`grep -rn "expect(.*)\.resolves\." tests/ \| grep -v "await expect"` 加入验证命令，输出须为空 | **DONE**（本仓当前为空，已记进 `quality-guidelines`） |
| 2 | 审查清单 | 变异步骤必须**先 `grep -c <新片段>` 拿到非零、再跑测试**；拿到 0 说明变异没落地，不许下结论 | **DONE**（`specrune-review` 已有此条；本轮起把它当硬门槛执行，Round 1/2 的变异记录都带 `grep` 确认） |
| 3 | 文档 | 把「验证动作本身要自检」写进 `.specrune/spec/guides/quality-guidelines.md`（变异落地确认 + 断言 await 两条） | **TODO → 3.2** |
| 4 | 工具 | 把变异做成脚本 `scripts/mutate.mjs`（替换 + 断言 diff 非空 + 跑窄套件 + 还原） | TODO（超出本任务范围，记在复盘里） |

### 系统性扩展

- **同仓库有没有同类残留**：`grep` 过一遍，本仓 `tests/` 里**没有**未 `await` 的 `resolves` 断言。
- **流程上**：SpecRune 的 `specrune-review` 把「变异验证」作为 finding 从 `fixed` 走到 `verified`
  的必经之路——这条链一旦假绿，整轮审查的可信度归零。所以「验证的自检」值得写进跨任务的规范，
  而不是只留在本任务的账本里。
- **设计上**：本次的功能改动没有反复（一次通过），说明「先搬迁、再抽接口」的两阶段拆法是有效的；
  下次同类重构沿用。

### 知识沉淀（真正的交付物）

- [x] 回归测试：`tests/host/graphSource.spec.ts`（12 例）已存在（F1）；
- [ ] `.specrune/spec/guides/quality-guidelines.md` 补「验证动作自检」两条 → **交给 3.2**；
- [ ] `scripts/mutate.mjs` 是本仓（workflow-lite）的工具，超出本任务范围，留作后续。

### Round 3 — 2026-12-10（归档后：装配修复 + 删事件流 + 整体复查）

Diff: `d8fb37f..2507033`（7be44be 装配修复 / 69c105e 删事件流 / 2507033 文档残留），
SpecRune 侧 `e0b03237`（spec 同步）。工作区两仓均干净。
Mutations:
- 「SpecRune 注册失效」→ `tests/host/graphSource.spec.ts`「文件图与 SpecRune 都注册成了来源」**红**
  （先 `grep` 确认变异落地才跑；已还原，`git status` 0 条）
Reviewer: 主会话（inline，`inline: weaker freshness`）
Candidate: **green**
New: F7（blocker，已修并验证）、F8（minor，已修并 prose 验证）
Verified: F1, F2（沿用 Round 2）、F7、F8

**本轮复查内容**：

| 项 | 结果 |
|---|---|
| `tsc --noEmit` | 0 error |
| `biome check src/ tests/` | 0 error |
| `build` | ✔ |
| `test` | **1223 passed / 3 failed**（watchKit 1 + listView 2，与最初基线逐例一致） |
| 调试日志 / 断点残留 | 无（`console.log` 只命中 `commandTemplates.ts` 里的命令模板字符串） |
| 同层一致性：只读判定 | 全部走 `deps.graphs.isReadonly`，`grep "source === 'specrune'"` 为空 |
| 读路径 `graph/load` | 先问来源（只读来源就用它算的 document + 布局），文件图走仓储原路径 |
| 写路径 `graph/save` | 先判 `isReadonly`，只读图只写布局与设置，整图不落盘 |
| 跨层 import | 架构测试绿：核心对 `src/sources` 只有 `import type` |
| spec 同步 | `e0b03237` 已写；`grep GraphEvent .specrune/spec/` 为空 |

**F2 的最终裁决（事件流）**：Round 1 标 major、修成「保留 + 标注预留」；Round 2 按当时证据判 verified。
归档后重新核实：上游 `upstream/main` 全仓没有「图来源 → 核心」的事件机制（命中的 `subscribe` 全是
客户端本地 store），旧实现里「任务变了」一直走 `specrune-task` 的 `onTaskChange`（那条至今未动）。
**结论：`GraphEvent` / `GraphSource.subscribe` 是本次新加的空壳，既不继承旧实现、也没让任何东西更实时**
（核心到客户端没有推送通道，接了也停在宿主内部）。按用户决定删除（`69c105e`），spec 同步（`e0b03237`）。
这是对 Round 2「保留」结论的推翻，记录在此。

**候选判定**：本轮是 fresh check、没有改产品代码（F8 的文档修正在本轮开始前已提交，见 Fix 记录）、
没有新 blocker/major、账本里所有 finding 已终结 → **Candidate: green**。

**Verdict: green** — 主会话确认（2026-12-10）。6 条验收逐条通过，finding 全部终结
（F1/F2/F7 verified，F3/F4/F6 deferred 有理由，F5 按用户裁决换成了可测指标，F8 verified (prose)）。
