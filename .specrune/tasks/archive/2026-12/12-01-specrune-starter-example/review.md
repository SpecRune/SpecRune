# Review ledger

## Findings

### R1-1 · major · tests/client/library.spec.ts:156-160
Evidence: 新增的「默认示例仍是原来那条主线，注册表不改它」断言 `example.build(t)` 等于
`starterGraph(t)`，而 `STARTERS` 的 `default.build` 就是 `starterGraph` 本身
（library.ts:451-452；上文初稿误写 445），断言恒真。变异验证：把 `starterGraph` 的 `scan` 坐标从 `[x(1), 120]` 改成 `[x(1), 121]`
后，`vitest run tests/client/library.spec.ts` 仍是 18/18 通过；既有默认示例测试只断言节点 id
列表（`示例流程只摆主线`）、边端点存在与资源卡内容，没有任何坐标断言。任务必查项 2 要求
「改默认示例的一个坐标/节点 → 默认示例测试必须红」，坐标变异实测为绿。默认示例本身的行为经
`git diff` 确认未变（只改了返回类型注解），但测试无法防住后续坐标回归。
- R1 open: 建议把默认示例的节点/边/坐标钉成显式期望值（或快照），不要与 `starterGraph` 自比。

### R1-2 · nit · src/client/ui/run/RunView.tsx:577
Evidence: `CanvasProps.onStarter` 改为必需 `(id: StarterId) => void`（Canvas.tsx:96），RunView 仍传
`() => {}`。TypeScript 允许少参数赋值，类型兼容；运行视图空态现在会展开两项菜单，点任何一项
都无反应——改动前单按钮同样无反应，不是回归。任务必查项 3 的「空 `onStarter` 兼容」在类型层满足。
- R1 deferred: 不影响验收，属既有空回调的交互表现；后续可在运行视图隐藏或禁用入口。

### R1-3 · minor · tests/client/library.spec.ts:146-153
Evidence: 验收 1「画布空态可看到至少两个选项，选择后插入对应图」只有数据层测试（`STARTERS` 两项 +
`build` 非空）；Canvas 菜单与 WorkflowView 的 `find → build → addGraph` 没有自动化覆盖。仓库没有
Canvas 组件测试（tests/client 下无 Canvas spec），`tests/cdp-ui.mjs:182` 只断言 `wl-starter` 存在、
不点击。implement.md 第 5 步的入口测试是条件句（「如现有 Canvas 测试可覆盖」）。
- R1 deferred: 无现成组件测试基础设施，不阻塞验收；建议后续补一条 cdp 用例覆盖选择后插入。

### R1-4 · nit · src/client/model/library.ts:395
Evidence: `const { output: _template, ...data } = presetData(preset, t)` 剥掉了所有预设的 `output`
（含 `output: false` 的显式声明），变量名 `_template` 实际是 output。design.md 第 59 行只说用
`presetData` 生成 label/description/prompt，没记录剥离 output 的理由；实现与资源卡承载产出的设计
一致（测试也断言 `output` 为 undefined），但该偏离未写进 design/implement。
- R1 deferred: 行为合理且测试钉住；建议变量改名 `_output` 并在 design/implement 补一句理由。

### R1-5 · minor · tests/client/library.spec.ts:184-186
Evidence: 验收 3「节点不重叠」由坐标断言（x=80/520、y 间隔 132/256）间接保证，测试没有绑定节点
尺寸（`NODE_W=216`、`NODE_H=96`、`RES_H=56`）。当前几何成立（列间距 440 > 216，行间距 132 > 96，
资源行间距 256 > 资源卡高度），但未来尺寸变化时坐标测试不会红。
- R1 deferred: 当前实现满足验收；后续可补一条几何断言（列/行间距 > 尺寸）。

## Rounds

### Round 1 — 2026-12-01
Diff: `/Users/Dae/Downloads/codes/dsh-workflow-lite` 工作区 vs HEAD（分支 `feat/specrune-derived-graph`，未提交）：
`src/client/model/library.ts`、`src/client/ui/canvas/Canvas.tsx`、`src/client/ui/shell/WorkflowView.tsx`、
`src/client/i18n/library.ts`、`tests/client/library.spec.ts`（5 个文件，+350/−27）。
Reviewer: specrune-check（独立核查，未采信实施代理自我报告）
Candidate: red
New: R1-1, R1-2, R1-3, R1-4, R1-5
Verified: none

**核查范围**

- 任务产物：prd.md、design.md、implement.md、implement.jsonl/check.jsonl、task.json。
- check.jsonl 规范：`.specrune/spec/guides/quality-guidelines.md`（新函数必须有单测）、
  `.specrune/spec/plugins/workflow-lite-bridge.md`（派生图不落盘、只读）、
  `.specrune/spec/plugins/dsh-plugin-conventions.md`（逻辑优先放对方端）。
- 对照源：SpecRune `.specrune/workflow.md` 的 1.0–3.4 顺序与标题；fork 的 `src/host/deriveGraph.ts`
  预设映射（SPECRUNE_STEP_PRESETS）、布局常量（STEP_X=80/STEP_GAP=132、RESOURCE_X=520/RESOURCE_GAP=256）、
  分支/回环/资源读写规则；`src/client/model/layout.ts` 的 NODE_W/NODE_H/RES_H。
- 代码路径：`STARTERS`/`StarterGraph`/`specruneStarterGraph`；Canvas 空态 `StarterMenu`（Popover +
  useRadioMenu + 两项）；WorkflowView 的 `STARTERS.find → build → wf.edit(addGraph) → fitSoon`；
  RunView 的空 `onStarter`；i18n zh/en 两表。

**命令结果**

- `pnpm --config.verify-deps-before-run=false test`：`2 failed | 141 passed (143)` 文件，
  `3 failed | 1952 passed (1955)` 测试。失败恰为基线：`tests/host/watchKit.spec.ts` 1 条 +
  `tests/client/listView.spec.ts` 2 条。`tests/client/library.spec.ts` 18/18 通过（含新增 6 条）。
- `pnpm --config.verify-deps-before-run=false exec biome check src/ tests/`：
  `Checked 1073 files in 458ms. No fixes applied.` exit 0。
- `pnpm --config.verify-deps-before-run=false exec tsc --noEmit`：exit 0，无输出。
- core 隔离：`git diff --name-only upstream/master..HEAD -- core/` →
  `fatal: bad revision 'upstream/master..HEAD'`——fork 没有 `upstream/master` 分支（远端分支是
  `upstream/main`）。改用 `git diff --name-only upstream/main..HEAD -- core/` 输出为空；
  `git status --porcelain core/` 输出为空（fork 无 `core/` 目录）。
- SpecRune 仓库 `git status --porcelain`：仅 `?? .specrune/tasks/12-01-specrune-starter-example/`，
  无代码改动。

**变异验证**（每次临时改 `src/client/model/library.ts`，跑 `vitest run tests/client/library.spec.ts`，随后恢复）

| 变异 | 结果 | 结论 |
|---|---|---|
| A：默认示例 `scan` y `120 → 121` | 18/18 通过（未红） | R1-1：默认示例坐标无测试保护 |
| B：SpecRune `SPECRUNE_STEP_GAP 132 → 133` | 1 failed（14 步坐标） | 红，坐标有保护 |
| C：删 `['3.4', 'report']` | 3 failed（14 步、边端点、validate save） | 红，步骤数/边/可执行性有保护 |
| D：`2.2→2.3#fail` 改成 `2.3→2.2#fail` | 2 failed（边断言、validate warning） | 红，分支方向有保护 |
| E：默认示例 `STARTER_STEPS` 的 `scan → research` | 3 failed（既有主线/边端点/资源卡） | 红，默认示例节点变化有保护；坐标没有 |

恢复后 5 个文件 sha256 与变异前逐一一致：
`library.ts 5c70743e…`、`Canvas.tsx 1cc92a33…`、`WorkflowView.tsx 7aee6474…`、
`i18n/library.ts 8d739097…`、`tests/client/library.spec.ts 5f99d408…`；
`git diff --stat` 与初始相同（5 files, +350/−27）。

**验收逐条**

1. 多示例入口：Canvas 空态 `StarterMenu` 渲染 `STARTERS` 两项（default/specrune，testid
   `wl-starter-default`/`wl-starter-specrune`），选中回调带 id；WorkflowView `find → build →
   addGraph → fitSoon` 正确，未知 id 直接 return。代码层满足；UI 层无自动化（R1-3）。
2. SpecRune 示例：14 步（1.0–3.4，与 workflow.md 顺序一致）+ 4 资源（task-prd/design/implement/review）
   + 20 条边（12 步骤链/分支/回环 + 8 资源读写）。中文名/icon/color 来自 `presetData`（zh 词典与
   design 表格逐项一致）；`2.2→2.3#fail`、`2.2→3.2#pass`、`2.3→2.1` 回环、资源写（步骤→资源）/
   读（资源→步骤）方向均正确；2.4/3.1 无连线（design 未要求）。通过。
3. 布局：步骤 x=80、y=80+index*132；资源 x=520、y=80+index*256（与 deriveGraph 常量一致）。
   几何不重叠：列间距 440 > NODE_W 216；步骤行间距 132 > NODE_H 96；资源行间距 256 > 资源卡高度。
   通过（测试未绑定尺寸，R1-5）。
4. 可编辑/可执行：`specruneStarterGraph` 返回普通文件图数据，`addGraph` 生成可编辑图；测试用
   `validateDocument` 断言 `save`/`warning`/`compile` 均为空（20 条边无悬空、无 misplaced、
   资源可写、步骤提示词非空）。通过；测试未走真实 `addGraph`（uniqueNodeId/newEdge），风险低。
5. 测试：既有失败 3 条与基线（watchKit 1 + listView 2）一致，其余 1952 通过；新增 6 条全过。通过。

**i18n**：7 个新键（`starter.example.default`、`starter.example.specrune`、
`starter.specrune.prd/design/implement/review`、`starter.specrune.resourceNote`）中英文各一次，
无重复、无缺失；`en` 的 `Record<keyof typeof zh, string>` 与词典测试保证键集一致。

**未验证项**

- 浏览器实际渲染（空态菜单展开、点选后插入的视觉效果）：未启动 GUI/浏览器；仓库无 Canvas 组件测试。
- `upstream/master` 命令无法按原样执行（分支不存在），已用 `upstream/main` 等价检查 core/ 隔离。
- 默认示例与改动前行为的逐字节等价未做运行时对比；依据是 `git diff` 显示 `starterGraph` 函数体
  只有返回类型注解与 `edges` 类型别名变化，逻辑行未动。

## Fix record

### Round 1 fix — 2026-12-01

#### R1-1 · major · fixed

- `tests/client/library.spec.ts` 的「默认示例仍是原来那条主线，注册表不改它」删除自反断言
  `expect(example.build(t)).toEqual(starterGraph(t))`，改为「默认示例的步骤与资源位置钉住（改坐标会红）」：
  对 `scan / implement / review / report / fix`、`res-scan-notes / res-changes / res-review /
  res-fix-notes / res-context / res-rules`、`ask-goal / ask-strict` 共 13 个节点逐一断言具体坐标。
- 变异验证：把 `starterGraph` 的 `scan` 坐标 `[x(1), 120]` 改为 `[x(1), 121]`，`vitest run
  tests/client/library.spec.ts` → `1 failed | 18 passed`，失败恰为「默认示例的步骤与资源位置钉住
  （改坐标会红）」；恢复为 `[x(1), 120]` 后 `19 passed`。

#### R1-2 · nit · fixed

- `CanvasProps.onStarter` 改为可选 `onStarter?(id: StarterId): void`；空态只在提供回调时渲染
  `StarterMenu`。`RunView.tsx` 删除 `onStarter={() => {}}`——运行视图空态不再出现可展开却无响应的
  「插入示例流程」入口；模板视图（WorkflowView）行为不变。

#### R1-3 · minor · deferred

- 仓库无 Canvas 组件测试基础设施：`tests/client` 全是纯函数测试，`tests/cdp-ui.mjs:182` 只断言
  `wl-starter` 存在、不点击。补 cdp 用例需启动 GUI/浏览器，超出本任务验证范围（implement.md 第 5 步
  为条件句「如现有 Canvas 测试可覆盖」）。
- 现有覆盖：`STARTERS` 注册表测试（两项、id、中英文案、build 非空）+ WorkflowView 的
  `find → build → addGraph → fitSoon` 3 行逻辑人工核查。建议后续补一条 cdp 用例。

#### R1-4 · nit · fixed

- `src/client/model/library.ts` 的 `const { output: _template, ...data }` 改名 `_output`。
- `design.md` 第 3 节补一句：「步骤节点不声明 `output`：`presetData` 的 `output` 一律剥离（变量名
  `_output`），产出由资源卡承载，避免与 1.1 / 2.2 的写边重复。」

#### R1-5 · minor · fixed

- `tests/client/library.spec.ts` 新增「布局不重叠：列间距放得下步骤卡与资源卡，行间距放得下卡高」：
  列间距 `resourceX - stepX` > `Math.max(NODE_W, RES_W)`（216 / 200）；步骤行间距 > `NODE_H`（96）；
  资源行间距 > `RES_H`（56）。常量从 `src/client/model/layout.ts` 引入，尺寸变化时测试会红。

#### 验证结果

- `pnpm --config.verify-deps-before-run=false test`：`2 failed | 141 passed (143)` 文件，
  `3 failed | 1953 passed (1956)` 测试。失败仍为基线：`tests/host/watchKit.spec.ts` 1 条 +
  `tests/client/listView.spec.ts` 2 条；`tests/client/library.spec.ts` 19/19 通过（新增几何断言 1 条）。
- `pnpm --config.verify-deps-before-run=false exec biome check src/ tests/`：
  `Checked 1073 files. No fixes applied.` exit 0。
- `pnpm --config.verify-deps-before-run=false exec tsc --noEmit`：exit 0，无输出。

#### 改动文件

- workflow-lite（6 个）：`src/client/model/library.ts`、`src/client/ui/canvas/Canvas.tsx`、
  `src/client/ui/run/RunView.tsx`、`src/client/ui/shell/WorkflowView.tsx`、
  `src/client/i18n/library.ts`、`tests/client/library.spec.ts`。
- SpecRune 任务产物：`design.md`（R1-4 补一句）。prd.md 未改。
- 未 commit / push。

### Round 2 — 2026-12-01

Diff: `/Users/Dae/Downloads/codes/dsh-workflow-lite` 工作区 vs HEAD（分支 `feat/specrune-derived-graph`，未提交）：
`src/client/model/library.ts`、`src/client/ui/canvas/Canvas.tsx`、`src/client/ui/run/RunView.tsx`、
`src/client/ui/shell/WorkflowView.tsx`、`src/client/i18n/library.ts`、`tests/client/library.spec.ts`
（6 个文件，+383/−28；与 Round 1 fix record 的 6 文件一致）。
Reviewer: specrune-check（独立核查，未采信实施代理自我报告与 Round 1 结论）
Candidate: green
New: none
Verified: R1-1, R1-2, R1-4, R1-5；R1-3 维持 deferred

**核查范围**

- 任务产物：prd.md、design.md（含 R1-4 补句）、implement.md、check.jsonl/implement.jsonl、task.json、
  review.md（Round 1 + Fix record）。
- check.jsonl 规范：`.specrune/spec/guides/quality-guidelines.md`、`.specrune/spec/plugins/workflow-lite-bridge.md`、
  `.specrune/spec/plugins/dsh-plugin-conventions.md`；另对照 `.specrune/spec/guides/testing-guidelines.md#assertion-choice`
  （断言点选行为不选存在性）与 `#same-family-members`。
- 对照源：SpecRune `.specrune/workflow.md` 的 1.0–3.4 标题与顺序；fork 的 `src/host/deriveGraph.ts`
  （`SPECRUNE_STEP_PRESETS`、STEP_X=80/STEP_GAP=132、RESOURCE_X=520/RESOURCE_GAP=256、artifactId、资源 label）；
  `src/client/model/layout.ts`（NODE_W=216/NODE_H=96/RES_W=200/RES_H=56、`COL_STEP=BLOCK_W+LAYER_GAP=348`）；
  `src/client/model/editor.ts` 的 `addGraph`/`newEdge`/`makeEdgeId`/`readSettings`。
- 代码路径：`StarterGraph`/`StarterId`/`StarterExample`/`STARTERS`/`specruneStarterGraph`；
  Canvas 空态 `StarterMenu`（Popover + useRadioMenu，与 KindMenu 同构）；WorkflowView 的
  `STARTERS.find → build → wf.edit(addGraph) → fitSoon`；RunView 删除空回调；i18n zh/en 7 个新键。

**命令结果**

- `pnpm --config.verify-deps-before-run=false test`：`2 failed | 141 passed (143)` 文件，
  `3 failed | 1953 passed (1956)` 测试。失败恰为基线：`tests/host/watchKit.spec.ts` 1 条
  （kit/watch.mjs 轮询）+ `tests/client/listView.spec.ts` 2 条（分组排序）；两个文件均不在 diff 中。
  `tests/client/library.spec.ts` 19/19 通过（7 条新增：148/157/197/218/235/258/291 行）。
- `pnpm --config.verify-deps-before-run=false exec biome check src/ tests/`：
  `Checked 1073 files in 279ms. No fixes applied.` exit 0。
- `pnpm --config.verify-deps-before-run=false exec tsc --noEmit`：exit 0，无输出。
- `cd /Users/Dae/Downloads/codes/SpecRune && git status --porcelain core/`：空（exit 0）。
  SpecRune 全仓 `git status --porcelain` 仅 `?? .specrune/tasks/12-01-specrune-starter-example/`。
- workflow-lite `git status --porcelain`：6 个 M，无 untracked；`git diff --stat` 6 files, +383/−28。

**变异验证**（临时改文件 → 跑 `vitest run tests/client/library.spec.ts` → 恢复）

| 变异 | 结果 | 结论 |
|---|---|---|
| R1-1 必查：默认示例 `scan` 坐标 `[x(1), 120] → [x(1), 121]`（library.ts:240） | `1 failed \| 18 passed`；失败恰为「默认示例的步骤与资源位置钉住（改坐标会红）」，`expected { x: 428, y: 121 } to deeply equal { x: 428, y: 120 }` | R1-1 修复真实有效：默认示例坐标回归现在会红 |
| 额外：`RES_W 200 → 500`（layout.ts:50） | `2 failed \| 17 passed`；「布局不重叠」`expected 440 to be greater than 500`，另「默认示例坐标」因 `COL_STEP = RES_DX + RES_W + LAYER_GAP` 随之变红 | R1-5 几何断言绑定尺寸常量，不是恒真 |

恢复后 6 个变更文件 sha256 与变异前逐一一致：
`library.ts b0329a4a…`、`Canvas.tsx 21d2e8ac…`、`RunView.tsx e8bd9b03…`、
`WorkflowView.tsx 7aee6474…`、`i18n/library.ts 8d739097…`、`tests/client/library.spec.ts 9801473b…`；
`layout.ts` 恢复为 `ae26c932…`，`git status --porcelain src/client/model/layout.ts` 为空；
`git diff --stat` 仍为 6 files, +383/−28。

**R1 逐条复核**

- R1-1 · major → verified：`tests/client/library.spec.ts:157-176` 已无 `expect(example.build(t)).toEqual(starterGraph(t))`
  （`grep "toEqual(starterGraph(t))"` 无匹配），改为 13 个节点的具体坐标：scan/implement/review/report/fix
  （163-167）、6 张资源卡（168-173）、ask-goal/ask-strict（174-175）。坐标值与 `starterGraph` 的
  `at` 映射、`COL_STEP=348`、`NODE_W/2` 逐一吻合；节点缺失时 `at()` 返回 undefined 也会失败。
  变异 A 见上表：红，且失败断言正是该测试。
- R1-2 · nit → verified：`CanvasProps.onStarter?(id: StarterId): void`（Canvas.tsx:96）；空态只在
  `props.onStarter !== undefined` 时渲染 `StarterMenu`（Canvas.tsx:575）；`RunView.tsx` 的
  `onStarter={() => {}}` 已删除（diff −1 行）。`grep -rn onStarter src/ tests/` 只剩 WorkflowView 传参与
  Canvas 声明，无其他空回调。运行视图空态不再出现可展开却无响应的入口；模板视图行为不变。
- R1-3 · minor → deferred 维持：`tests/client/` 79 个 spec 均为纯函数测试，无 Canvas 组件测试；
  `tests/cdp-ui.mjs:182` 仍只断言 `wl-starter` 存在（不点击）；`grep -rn wl-starter` 仅 cdp-ui.mjs:182
  与 Canvas.tsx:617/635。defer 理由（无组件测试基础设施、补 cdp 需起 GUI/浏览器）成立，不新开 finding。
- R1-4 · nit → verified：`library.ts:395` 已是 `const { output: _output, ...data }`；design.md 第 59-61 行
  补了「步骤节点不声明 `output`：`presetData` 的 `output` 一律剥离（变量名 `_output`），产出由资源卡承载，
  避免与 1.1 / 2.2 的写边重复」。备注：既有默认示例 `library.ts:310` 仍叫 `_template`（同一概念两种变量名），
  属 R1-4 范围外的既有代码、不在本任务 diff，未新开 finding。
- R1-5 · minor → verified：`tests/client/library.spec.ts:218-233` 用 `NODE_W/RES_W/NODE_H/RES_H`
  （layout.ts 导入）断言列间距 > `max(NODE_W, RES_W)`、步骤行间距 > `NODE_H`、资源行间距 > `RES_H`；
  额外变异 RES_W=500 时该测试红，证明断言绑定尺寸而非恒真。

**回归复核**

- SpecRune 示例：`SPECRUNE_STARTER_STEPS` 14 项（1.0 create-task … 3.4 report）与 `.specrune/workflow.md`
  的 14 个 `#### N.N` 标题逐项对应；4 张资源卡（task-prd/design/implement/review）路径
  `.specrune/tasks/<task>/{prd,design,implement,review}.md` 与 deriveGraph 的 ARTIFACTS 一致；
  20 条边（12 步骤链/分支/回环 + 8 资源读写）与 design 第三节逐条一致；坐标 x=80/520、
  y=80+index*132/256 与 deriveGraph 常量一致。测试 197/235/258 行分别钉住步骤、资源、边。
- 默认示例：`git diff src/client/model/library.ts` 中 `starterGraph` 只有返回类型注解
  （`StarterGraph`、`StarterGraph['edges']`）变化，`at` 映射、节点、边逻辑行未动；`STARTERS.default.build`
  仍是 `starterGraph` 本身。
- `validateDocument`：新增测试（291 行）对 SpecRune 示例断言 `save/warning/compile` 均为空；
  document 的 edges 用真实 `makeEdgeId` 与 `newEdge` 同形（sourceHandle/targetHandle null、data 同构），
  `settings` 经 `readSettings({runState:true})` 等价为 `{runState:true}`。
- 既有测试：全量 1953 passed，3 条失败为基线（watchKit 1 + listView 2），两个失败文件均不在 diff 中。

**验收逐条（prd.md）**

1. 多示例入口：通过（代码层）。`STARTERS` 两项（default/specrune），Canvas 空态 `StarterMenu` 渲染
   `wl-starter-default`/`wl-starter-specrune`，点选回调带 id；WorkflowView `find → build → addGraph → fitSoon`，
   未知 id 直接 return。UI 层仍无自动化（R1-3 deferred）。
2. SpecRune 示例：通过。14 步 + 4 资源 + 20 边；label/icon/color 来自 `presetData`/`presetAppearance`
   （与 i18n zh 词典、deriveGraph 的硬编码 label 逐项一致）。
3. 布局：通过。步骤 x=80、资源 x=520，y 间隔 132/256；几何不重叠（列 440 > 216/200，步骤行 132 > 96，
   资源行 256 > 56），测试用 layout 常量钉住。
4. 可编辑/可执行：通过。返回普通文件图数据，`addGraph` 生成可编辑图；`validateDocument` 无 save/warning/compile。
5. 测试：通过。1953 passed + 3 基线失败；`library.spec.ts` 19/19。

**新 finding**

无（R2-N 无）。以下为记录在案但不新开 finding 的观察：
- 同层命名：既有 `_template`（library.ts:310）与新增 `_output`（395）不一致，nit 级，既有代码不在 diff。
- 跨层重复：`SPECRUNE_STEP_PRESETS`/布局常量在 host `deriveGraph.ts` 与 client `library.ts` 各一份；
  design 选择 client 层自持（deriveGraph 不在本任务范围），未来需人工同步。
- 2.4/3.1 无连线：design 未要求，`validateDocument` 也不告警；执行语义由用户插入后自行连接。

**未验证项**

- 浏览器实际渲染：空态菜单展开、点选后插入的视觉与焦点行为未启动 GUI/浏览器验证。
- 真实 `wf.edit(addGraph)` 端到端插入未在测试中走；测试用 `validateDocument` 直接校验图数据，
  `addGraph` 本身有既有测试（tests/client/editor.spec.ts:115-144）。
- 基线 3 条失败未在改动前复跑对照；依据是失败文件不在 diff、失败内容（定时器轮询、分组排序）与本任务无关，
  且 implement.md 与 Round 1 记录同为这 3 条。

## Verdict

**Round 2 — Verdict: green**（主会话确认，2026-12-01）。R1-1 已 verified（13 节点坐标断言，变异红）；R1-2/R1-4/R1-5 verified，R1-3 deferred；无新 blocker/major。真机渲染（空态菜单、插入 SpecRune 示例）待宿主重启后验证。

## 真机验证 — 2026-12-01 18:49 重启后

宿主重启（PID 87295，18:49），新 lib 已加载。尝试真机验证「插入示例」下拉：

- 代码/测试层：`STARTERS` 两项、`specruneStarterGraph` 14 步/4 资源/20 边/坐标、`validateDocument` 可保存/编译、默认示例坐标断言——均由 check Round 2 验证（含变异）。
- UI 渲染层（空态菜单展开/点选插入）：**未能自动化验证**。原因：DSH NEXT 重启后窗口焦点与会话切换在自动化下不可靠（多次点击命中 WPS 或新会话页面，无法回到目标任务会话/空画布）；仓库无 Canvas 组件测试（R1-3 deferred）。
- 手动验证步骤（用户在场时 30 秒）：工作流中心新建空图 → 空态「插入示例流程」→ 应有两项「默认流程 / SpecRune 流程」→ 选 SpecRune → 14 步 + 4 资源 + 连线。

结论：验收 1 的代码层（两项注册、find→build→addGraph）通过；UI 渲染与插入的视觉结果待用户手动确认。其余验收 2-5 由测试覆盖。

## 真机 UI 验证通过 — 2026-12-01 19:16

用户手动确认：工作流中心新建空图 → 空态「插入示例流程」→ 看到「默认流程 / SpecRune 流程」两项 → 选 SpecRune 后生成 14 步 + 4 资源 + 连线，**全部正常**。

验收 1 的 UI 层由此关闭；此前「未自动化验证」的限制解除。
