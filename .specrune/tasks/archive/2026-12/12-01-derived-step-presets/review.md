# Review ledger

## Findings

### R1-1 · blocker · src/host/workflowSteps.ts:173-183（配合 src/host/specruneTask.ts:149）
Evidence: `readTriggeredSteps` 以「最近一次 `specrune task start` 之后」为扫描边界。真实 SpecRune 工作流顺序是 1.1 → 1.2 → 1.3 → **1.4 `task start`** → 2.1（`.specrune/workflow.md` 的 `#### 1.1` / `#### 1.3` / `#### 1.4`），所以 1.1/1.3 的 `specrune context --mode phase --step` 调用发生在 `task start` **之前**，被边界整段排除。用真实顺序复现（脚本 `/tmp/probe-boundary.mts`，events = `task create` → `--step 1.1` → `--step 1.3` → `task start` → `--step 1.4` → `--step 2.1`）：
- `readTriggeredSteps` 返回 `['1.4','2.1']`，`shownSteps` 得到 `['1.4','2.1']`；
- 同一会话在 `task start` 之前（planning）返回 `['1.1','1.3']`。

即 1.4 一执行，已显示的 1.1/1.3 节点从派生图消失（图从 3 步缩回 2 步），且验收 1 要求的「只触发 1.1/1.3/1.4/2.1 时只出现这 4 步」在真实顺序下必然失败：实际只会出现 1.4/2.1（若 `--step 1.4` 在 `task start` 之前则更糟，`task start` 之后无 step → 回退 phase 第一步 2.1）。同时违反需求 2「已显示节点不丢失」。
测试为什么没抓住：`tests/host/specruneTask.spec.ts:161-180` 的 `readSession` 把 `task start` 放在所有 fired 步骤**之前**，`tests/host/workflowSteps.spec.ts:294-307` 也把新任务的 1.1/2.1 放在 `task start` 之后——两处都与真实顺序相反，等于把边界行为锁成「新任务步骤都在 task start 之后」。
修复方向（judgment，留给 fix round / 主会话定）：边界改用 1.0 `task create`，或按 `task start <task>` 的任务名与当前任务匹配后再切边界，或 `readTriggeredSteps` 不切边界（旧任务步骤靠 `task create` 区分）。修完必须补一条「1.1/1.3 在 task start 之前触发」的测试。
- R1 open: 2026-12-01

### R1-2 · minor · src/host/followTasks.ts:225（经 src/host/rpc/graph.ts:78 的 followEntry）
Evidence: `nodeCount: steps.length` 仍是 workflow.md 的步骤总数（14），但派生图现在只画已触发步骤。`graph/list` 的条目会让列表显示「14 步」，打开图却只有 4 步（实测 `shownSteps` 输出 4 步）。改动前图就是 14 步，nodeCount 正确；本任务把图改成按触发集合生成后该字段未同步。客户端 `src/client/ui/shell/WorkflowView.tsx:795`、`switcherFace.tsx:35` 直接显示这个数。
- R1 deferred: 元数据一致性，不影响验收 1-5；建议下一轮把 nodeCount 改为派生图实际节点数（需要图上下文）或列表侧标注「任务步骤数」。

### R1-3 · minor · src/host/rpc/graph.ts:95-105
Evidence: `documentOf(name) ?? deriveDocument({... readTriggeredSteps(..., deps.derived.sessionOf(name)) ...})`。`documentOf` 与 `sessionOf` 查同一张 `instances` 表：`documentOf(name) === undefined` 时实例必然不存在，`sessionOf(name)` 必然 `undefined`，`readTriggeredSteps(undefined, undefined)` 必然返回 `[]`。所以 fallback 里的 `readTriggeredSteps` 调用是死逻辑，永远走 `shownSteps(..., [], phase)` 的 phase 回退；注释「重启后实例还没建时现场生成」成立，但代码读起来像会读会话。建议 fallback 直接写 `shownSteps(task.steps, [], task.fact.phase)`，或给 `graph/load` 传入会话 id 后再读。
- R1 deferred: 不影响行为，属于死代码/误导性注释。

### R1-4 · minor · tests/host/workflowSteps.spec.ts:315-324
Evidence: 变异 1（把 `commandText` 的 `COMMAND_TOOLS` 过滤去掉）后，变红的是 `readCurrentStep` 的 R5-1 用例（`expected '9.9' to be '2.1'`），`readTriggeredSteps` 自己的「消息类工具与别的命令不误判」仍绿——因为该用例的消息文本 `请按 --step 2.3 处理` 不含完整的 `specrune context --mode phase` 命令，即使不过滤工具也不会误判。也就是说 `readTriggeredSteps` 对「消息类工具里带完整 specrune 命令」的防护没有独立测试；门禁整体仍会红（R5-1 用例），但这条用例的强度不足以单独锁住 `readTriggeredSteps` 的工具过滤。建议在 `readTriggeredSteps` 用例里加一条 `send_message` / `subagent` 携带完整 `specrune context --mode phase --step 9.9` 的事件。
- R1 deferred: 测试强度问题，不影响当前行为。

### R1-5 · minor · tests/host/deriveGraph.spec.ts:124-148
Evidence: 「14 个 SpecRune 步骤都映射到认得出的预设」只断言 label/description 非空、`presetAppearance(...).icon !== 'blank'`、id 形如 `N.N`；没有逐条断言 14 步的中文 label / icon / color 与 design.md 的映射表一致。具体 label 只在 1.0/1.1/1.2/2.1 四个节点上断言（`:105-117`、`:264-275`），其余 10 步（1.3/1.4/1.5/2.2/2.3/2.4/3.1/3.2/3.3/3.4）的文案或颜色写错时测试不会红。建议用 `Object.entries(SPECRUNE_STEP_PRESETS)` 与期望表逐条 `toMatchObject({ label, icon, color })`。
- R1 deferred: 测试强度问题；映射表人工核对与 design.md 一致（见 Round 1 验收逐条）。

### R1-6 · nit · src/host/specruneTask.ts:126
Evidence: `advance` 改成接收已读好的 `step` 后函数体内不再有 `await`，但仍声明为 `async`；调用处 `await advance(...)` 无害。可去掉 `async`/`await` 让同步语义更清楚。
- R1 deferred: 风格。

### R1-7 · nit · tests/host/specruneTask.spec.ts:200-202、331
Evidence: `setStep` 改成追加式后，`setStep(null)` 是空操作；「阶段变化：整张图标 done」里的 `env.setStep(null)` 已无意义（测试仍因 fired 里已有 1.1 而有效）。要么删掉这次调用，要么恢复「清空 fired」的语义。
- R1 deferred: 测试可读性。

### R1-8 · nit · src/host/deriveGraph.ts:61-67
Evidence: 实现 y 起点 120（步骤与资源），旧图 `~/.dsh/workflow-lite/workflows/specrune-12-01-specrune-workflow-bridge.json` 的 y 起点是 80（步骤 80/212/344…，资源 80/336/592/848）。design.md 第五节写的是 `y=120`，PRD 验收 4 只要求 x 与「1.0 不再出现在左下角」，所以按 design.md 判通过；若要求逐像素对齐旧图，需要把两个 Y 常量改成 80。记录差异，不阻塞。
- R1 deferred: design.md 与旧图的 40px 起点差异，视觉无影响。

### R1-9 · nit · src/host/deriveGraph.ts:223-246
Evidence: 资源节点位置用 `ARTIFACTS` 全表的 index（prd=0/design=1/implement=2/review=3），中间产物缺失时留空洞：实测只有 prd.md 与 implement.md 时，implement 的 y=632（prd 与 implement 实际间隔 512），不是「相邻资源间隔 256」。旧图是固定槽位（同样留空洞），所以与旧图一致；但验收 4「资源一列间隔 256」在缺产物时字面不成立。若要严格按「已存在资源连续排」，需把 `artifactNodes` 的 index 改为已存在资源的序号。
- R1 deferred: 与旧图一致的固定槽位，属设计选择。

## Rounds

### Round 1 — 2026-12-01
Diff: workflow-lite fork `feat/specrune-derived-graph` 工作区 vs `d42e181`（14 个文件，未提交）；SpecRune `feat/workflow-interface` 工作区只有任务目录（未跟踪），`core/` 与 `plugins/` 零改动。
Reviewer: specrune-check（derived-check-1）
Candidate: red
Verdict: （未记录；由主会话裁决）
New: R1-1, R1-2, R1-3, R1-4, R1-5, R1-6, R1-7, R1-8, R1-9
Verified: none（首轮）

**核查范围**

- 任务工件：`prd.md`、`design.md`、`implement.md`、`implement.jsonl`、`check.jsonl`、`task.json`。
- 规范：`.specrune/spec/plugins/workflow-lite-bridge.md`、`guides/quality-guidelines.md`、`guides/agent-plugin-contract.md`、`architecture.md`、`plugins/dsh-plugin-conventions.md`。
- 代码：`src/host/workflowSteps.ts`、`deriveGraph.ts`、`specruneTask.ts`、`runs/derived.ts`、`rpc/graph.ts`、`rpc/follow.ts`、`followTasks.ts`、`src/client/model/library.ts`、`src/client/i18n/library.ts`、`src/shared/appearance.ts`、`src/index.ts` 接线；测试 6 个文件。
- 旧图对照：`~/.dsh/workflow-lite/workflows/specrune-12-01-specrune-workflow-bridge.json`（节点坐标、资源中文名、边集合）。

**命令结果**

| 命令 | 结果 |
|---|---|
| `cd /Users/Dae/Downloads/codes/dsh-workflow-lite && pnpm --config.verify-deps-before-run=false test` | 143 文件：141 通过 / 2 失败；1942 用例：1939 通过 / 3 失败。失败恰为基线：`watchKit.spec.ts` 1 + `client/listView.spec.ts` 2（记忆页/工作流页分组顺序），与本任务改动文件无关。 |
| `pnpm --config.verify-deps-before-run=false exec biome check src/ tests/` | 通过（Checked 1073 files, No fixes applied） |
| `pnpm --config.verify-deps-before-run=false exec tsc --noEmit` | 通过（无输出） |
| `cd /Users/Dae/Downloads/codes/SpecRune && node --test plugins/dsh/test/` | 142 用例：141 通过 / 1 失败；失败为基线 `locate.js 的状态档`（macOS `/private` 前缀差异），与本任务无关。 |
| `git diff --name-only upstream/master..HEAD -- core/` | 空 |
| `git status --porcelain core/` | 空 |
| `git status --porcelain`（SpecRune） | 仅 `?? .specrune/tasks/12-01-derived-step-presets/` |

**变异验证**（临时注入，全部已恢复，`sha256sum -c` 三个文件 OK）

1. `workflowSteps.ts`：去掉 `commandText` 的 `COMMAND_TOOLS` 过滤 → `readCurrentStep` 的 R5-1 用例变红（`expected '9.9' to be '2.1'`）；`readTriggeredSteps` 自己的消息类用例仍绿（见 R1-4）。恢复后 sha256 `36fa0913…` 一致。
2. `deriveGraph.ts` 的 `shownSteps`：`return [...steps]` 忽略触发集合（画全部）→ `deriveGraph.spec.ts` 与 `specruneTask.spec.ts` 共 4 个用例变红（只画已触发、验收 1、R1-1 同 phase、document 更新等）。恢复后 sha256 `e5042496…` 一致。
3. `deriveGraph.ts` 的资源边：去掉 `!stepIds.has(rule.step)`（只留「产物存在」）→ `deriveGraph.spec.ts` 与 `graphDerived.spec.ts` 共 3 个用例变红（资源边只连已触发、现场生成边集合）。恢复后 sha256 一致。

**验收逐条**

1. **只触发 1.1/1.3/1.4/2.1 时只画这 4 步；触发 2.2 后实时出现** —— **不通过（R1-1）**。单测里把 `task start` 放在 fired 之前时通过；按真实工作流顺序（1.1/1.3 在 1.4 `task start` 之前）实测只剩 `['1.4','2.1']`，1.1/1.3 被边界排除且从已显示图中消失。
2. **14 步全部映射预设（5 复用 + 9 新增），中文名/icon/color 正确** —— 通过。逐条人工核对 `SPECRUNE_STEP_PRESETS` 与 design.md 映射表：14 条 id 齐全；label/description 与 `i18n/library.ts` 的 zh 文案一致；icon/color 与 `KIND_LOOK` 一致且都在 `STEP_ICONS` / `STEP_COLORS` 内；复用 scan/implement/review/fix/report、新增 9 个 id 齐全。测试只部分锁住（R1-5）。
3. **资源读写边按旧图规则且只连已触发** —— 通过。真实任务目录（prd/design/implement 存在）实测：1.1→task-prd/design/implement、task-prd/design/implement→2.1；review.md 不存在时不画 2.2→review；2.2/2.3 触发且 review.md 存在时画写/读边（单测覆盖）。变异 3 证明测试能抓住「只连已触发」条件被去掉。
4. **布局 x=80/520、间隔 132/256，1.0 排第一** —— 通过。实测触发 [1.1,1.3,1.4,2.1]：步骤 x=80、y=120/252/384/516；资源 x=520、y=120/376/632；[1.0,1.1] 时 1.0 y=120 排第一。y 起点与旧图差 40（R1-8）；资源缺产物时留槽位（R1-9）。
5. **既有 + 新增测试通过（基线除外）** —— 通过。3 个失败均为任务说明的基线（watchKit 1 + listView 2；SpecRune locate.js 1），无新增失败。

**未验证项**

- 真机 DSH 画布打开派生图的渲染（颜色/图标在浏览器里的实际效果）未验证：本会话没有可操作的 DSH 画布实例，只有 RPC 与纯函数层证据。
- 历史真实会话中没有找到 1.1/1.3 的 `--step` 调用实例（找到的 `--step` 多为 2.1/2.2），R1-1 的复现基于 `workflow.md` 的步骤顺序（1.1/1.3 在 1.4 `task start` 之前）与构造事件；建议 fix round 用真实顺序的测试锁住。
- 归档任务/跨工作区场景的派生图未做端到端验证（代码路径与既有 `followTasks` 测试覆盖，不在本任务验收内）。

## Fix Round 1 — 2026-12-01

修复者：specrune-implement（derived-impl）。prd.md 未改；SpecRune 代码零改动；未 commit/push。

### R1-1 · blocker · 已修复
- 边界改为**最近一次 `specrune task create`（1.0）**；会话里没有 create 时退回最近一次 `specrune task start`（恢复已有任务）。
- 不再把 1.4 的 `task start` 当边界：真实顺序（create → 1.1 → 1.3 → start → 1.4 → 2.1）下返回四步，1.4 执行后 1.1/1.3 不消失。
- 实现：`src/host/workflowSteps.ts` 的 `readTriggeredSteps`（新增 `isTaskCreate`，先反向找边界再正向收集）。
- 测试：`tests/host/workflowSteps.spec.ts` 新增「真实顺序 … 四步都在（R1-1）」；`tests/host/specruneTask.spec.ts` 的 `readSession` 改为真实顺序（`task create` → 1.1/1.3 → `task start` → 1.4/2.1），验收 1 用例同时断言 1.4 前后 1.1/1.3 都在。
- 变异验证：把 `edge = create >= 0 ? create : start` 改回 `start` 优先 → 「真实顺序」用例变红（1 failed / 18 passed）；已恢复（sha256 `ac8db1a6…`）。

### R1-2 · minor · 已修复
- `graph/list` 的 `nodeCount` 改为**图里实际画出的步骤数**：有派生实例用实例 document 的步骤节点数，没有实例用 `shownSteps(task.steps, [], phase)` 的数目（阶段回退第一步 = 1）。
- `followEntry(task, nodeCount = task.nodeCount)` 增加可选参数，其他调用点行为不变。
- 测试：`tests/host/graphDerived.spec.ts` 的 `graph/list` 用例断言 `nodeCount: 1`（无实例）；新增「派生图的步数按实际画出的图算（R1-2）」断言实例图 2 步 → `nodeCount: 2`。

### R1-3 · minor · 已修复
- 删掉 `graph/load` fallback 里的死逻辑（`readTriggeredSteps(..., sessionOf(name))`）：实例不存在时 `sessionOf` 必 `undefined`。
- fallback 直接 `shownSteps(task.steps, [], task.fact.phase)`，注释写明「实例还没建时没有会话可读，按阶段回退第一步」。`readTriggeredSteps` 从 `graph.ts` 的 import 中移除。

### R1-4 · minor · 已修复
- `readTriggeredSteps` 的消息类用例改为携带**完整命令**：`send_message` / `subagent` 各一条 `specrune context --mode phase --step 9.9 / 8.8`，断言只收录真正的 `2.1`。
- 变异验证：去掉 `commandText` 的 `COMMAND_TOOLS` 过滤 → `readTriggeredSteps` 的消息用例与 `readCurrentStep` 的 R5-1 用例同时变红（2 failed / 17 passed）；已恢复（sha256 同上）。

### R1-5 · minor · 已修复
- `tests/host/deriveGraph.spec.ts` 的映射测试改为表驱动：14 条逐条断言 `preset`、中文 `label`、`presetAppearance(...)` 的 `icon`/`color`（与 design.md 映射表一致），并断言键集合完全相同；写错任一条文案或颜色都会红。

### R1-6 · nit · 已修复
- `specruneTask.ts` 的 `advance` 去掉 `async`/`Promise`，调用处去掉 `await`（函数体内已无 await）。

### R1-7 · nit · 已修复
- 删掉「阶段变化：整张图标 done」里无意义的 `env.setStep(null)`（`setStep` 已是追加式）。

### R1-8 · nit · 已修复
- 步骤与资源的 y 起点由 120 改为 **80**，与旧图逐像素一致（步骤 80/212/344…；资源 80/336/592…）。
- 注意：`design.md` 第五节仍写 `y=120`，本次按 review 建议对齐旧图；文档未改，需主会话决定是否同步 design.md。
- 测试坐标同步更新（`deriveGraph.spec.ts`）。

### R1-9 · nit · 已修复
- `artifactNodes` 改用**存在产物的连续序号**：只有 prd.md 与 implement.md 时 implement 的 y=336（相邻间隔 256），不再留缺失产物的空槽位。
- 测试：资源节点坐标断言改为 `{520,80}` / `{520,336}`，并注明「只排存在的产物」。

### 命令结果（Fix Round 1）
| 命令 | 结果 |
|---|---|
| `cd /Users/Dae/Downloads/codes/dsh-workflow-lite && pnpm --config.verify-deps-before-run=false test` | 143 文件：141 通过 / 2 失败；1945 用例：**1942 通过 / 3 失败**。失败恰为基线：`watchKit.spec.ts` 1 + `client/listView.spec.ts` 2，与 R1 基线相同。 |
| `pnpm --config.verify-deps-before-run=false exec biome check src/ tests/` | 通过（Checked 1073 files, No fixes applied） |
| `pnpm --config.verify-deps-before-run=false exec tsc --noEmit` | 通过（无输出） |
| `cd /Users/Dae/Downloads/codes/SpecRune && node --test plugins/dsh/test/` | 142 用例：141 通过 / 1 失败；失败为基线 `locate.js 的状态档`（macOS `/private` 前缀差异）。 |
| `git status --porcelain`（SpecRune） | 仅 `?? .specrune/tasks/12-01-derived-step-presets/`；`core/`、`plugins/` 零改动。 |

### 变异验证（Fix Round 1）
1. `workflowSteps.ts` 边界改回 `task start` 优先 → `readTriggeredSteps > 真实顺序 …（R1-1）` 变红；恢复后 sha256 `ac8db1a6d25441eecd3f32b13c76ee2d122b6f64952b3cc6584e001455a352c7` 一致。
2. `workflowSteps.ts` 去掉 `COMMAND_TOOLS` 过滤 → `readTriggeredSteps > 消息类工具里的完整 specrune 命令不误判` 与 `readCurrentStep > R5-1` 同时变红；恢复后 sha256 一致。

### 未修复 / 说明
- 无。R1-8 的 `design.md` 文档差异（120 → 80）按上条说明留给主会话。

### Round 2 — 2026-12-01
Diff: workflow-lite fork `feat/specrune-derived-graph` 工作区 vs `d42e181`（15 个文件，+959/−113，未提交）；SpecRune `feat/workflow-interface` 工作区只有任务目录（未跟踪），`core/`、`plugins/` 零改动。
Reviewer: specrune-check（derived-check-2）
Candidate: red
Verdict: （未记录；由主会话裁决）
New: R2-1（major）、R2-2（minor）、R2-3（nit）
Verified: R1-1、R1-3、R1-4、R1-5、R1-6、R1-7、R1-8、R1-9；R1-2 代码正确但专用测试不敏感（见 R2-2）

**核查范围**

- 任务工件：`prd.md`、`design.md`、`implement.md`、`implement.jsonl`、`check.jsonl`、`task.json`、`review.md`（Round 1 + Fix Round 1）。
- 规范：`check.jsonl` 三条（`plugins/workflow-lite-bridge.md`、`guides/quality-guidelines.md`、`guides/agent-plugin-contract.md`）+ `implement.jsonl` 的 `architecture.md`、`plugins/dsh-plugin-conventions.md`。
- 代码：15 个改动文件全读（src 9 + tests 6）；另读 `runs/derived.ts`、`rpc/follow.ts`、`shared/appearance.ts`、`client/ui/kit/stepIcons.ts`、`client/model/library.ts` 的 `starterGraph`、旧图 `~/.dsh/workflow-lite/workflows/specrune-12-01-specrune-workflow-bridge.json`。
- 真实会话：父会话（`session-adeeeea0…`）事件顺序；本任务 `task create` 之后父会话没有调用过 `--step`（真实派生图会走 phase 回退），验收 1 的复现按父代理给定的真实顺序构造。

**命令结果**

| 命令 | 结果 |
|---|---|
| `cd /Users/Dae/Downloads/codes/dsh-workflow-lite && pnpm --config.verify-deps-before-run=false test` | 143 文件：141 通过 / 2 失败；1945 用例：**1942 通过 / 3 失败**（exit 1）。失败恰为基线：`tests/host/watchKit.spec.ts` 1（轮询程序）+ `tests/client/listView.spec.ts` 2（记忆页分组、标签分组）。与 Fix Round 1 记录一致。 |
| `pnpm --config.verify-deps-before-run=false exec biome check src/ tests/` | 通过（Checked 1073 files, No fixes applied） |
| `pnpm --config.verify-deps-before-run=false exec tsc --noEmit` | 通过（无输出，exit 0） |
| `cd /Users/Dae/Downloads/codes/SpecRune && node --test plugins/dsh/test/` | 142 用例：141 通过 / 1 失败（基线 `locate.js 的状态档`，macOS `/private` 前缀），exit 1 |
| `git diff --name-only upstream/master..HEAD -- core/` | 空 |
| `git status --porcelain core/ plugins/` | 空 |
| `git status --porcelain`（SpecRune） | 仅 `?? .specrune/tasks/12-01-derived-step-presets/` |
| 聚焦 5 个测试文件（workflowSteps / deriveGraph / specruneTask / graphDerived / client library） | 91/91 通过 |

**变异验证**（临时注入，全部恢复，sha256 一致）

1. **R1-1**：`edge = create >= 0 ? create : start` → `start >= 0 ? start : create`（task start 优先）→ `workflowSteps.spec.ts` **1 failed / 18 passed**，正是「真实顺序 …（R1-1）」（期望 4 步、实际只剩 `1.4/2.1`）。恢复后 sha256 `ac8db1a6d25441eecd3f32b13c76ee2d122b6f64952b3cc6584e001455a352c7`（与 Fix Round 1 记录一致）。
2. **R1-4**：`commandText` 去掉 `COMMAND_TOOLS` 过滤 → `readCurrentStep` R5-1 与 `readTriggeredSteps` 消息类用例同时红（2 failed / 17 passed）。恢复后 sha256 同上。
3. **R1-5**：`SPECRUNE_STEP_PRESETS['1.5'].label` 改成「完成标准X」→ 表驱动用例红（1 failed / 20 passed）。
4. **R1-8**：`STEP_Y` 改回 120 → 3 个坐标用例红（3 failed / 18 passed）。
5. **R1-9**：资源 y 改用 `ARTIFACTS.indexOf(artifact)`（固定槽位）→ 资源坐标用例红（1 failed / 20 passed）。
6. **R1-3**：`graph/load` 忽略实例 document（总是现场生成）→「跟随实例已存在…」用例红（1 failed / 22 passed）。
7. **R1-2**：`graph/list` 的 `followEntry(task, nodeCount)` 改回 `followEntry(task)` → 只有既有「文件图照旧…」用例红（期望 nodeCount 1）；**R1-2 专用用例（实例 2 步 → nodeCount 2）仍绿**，因为 fixture 的 `task.nodeCount` 也是 2（见 R2-2）。

每次恢复后 sha256：`workflowSteps.ts` `ac8db1a6…`、`deriveGraph.ts` `5b99567d…`、`rpc/graph.ts` `48e6724d…`；`git status` 仍是 15 个改动文件、diffstat +959/−113 不变。

**R1 逐条复核**

- **R1-1 · verified**：边界确为「最近一次 `task create`，无 create 退回最近一次 `task start`」（`workflowSteps.ts:184-199`）。按父代理给定真实顺序实测：`readTriggeredSteps` → `['1.1','1.3','1.4','2.1']`，`shownSteps` 同；再加 `--step 2.2` → 5 步；1.4 之后 1.1/1.3 不消失。规划阶段（create→1.1→1.3，未 start）→ `['1.1','1.3']`。新用例 `tests/host/workflowSteps.spec.ts:295-306` 锁住；`specruneTask.spec.ts` 的 readSession 也改成真实顺序。变异 1 证明用例能抓住回退。
- **R1-2 · verified（代码）**：`graph/list` 有实例用 `document.nodes.filter(isStep).length`，无实例用 `shownSteps(..., [], phase).length`（`rpc/graph.ts:82-87`）；`graph/load` 优先实例 document（`:107-113`）。无实例时列表与打开图一致（1 步）。但 R1-2 的专用测试对「实例分支」不敏感 → R2-2。
- **R1-3 · verified**：fallback 已无 `readTriggeredSteps` 死调用，直接 `shownSteps(task.steps, [], phase)`；`graph.ts` 不再 import `readTriggeredSteps`。变异 6 证明用例能抓住。
- **R1-4 · verified**：消息类用例带完整 `specrune context --mode phase --step 9.9/8.8`（`workflowSteps.spec.ts:338-350`）；变异 2 红。
- **R1-5 · verified**：14 条逐条断言 preset/label/icon/color + 键集合完全相同（`deriveGraph.spec.ts:124-151`）；变异 3 红。
- **R1-6 · verified**：`advance` 同步（无 async/await，`specruneTask.ts:126-136`）；但同一次改动把当前步骤来源换成 `triggered.at(-1)` → R2-1。
- **R1-7 · verified**：`setStep(null)` 已删；`env.setStep` 只追加非 null；用例通过。
- **R1-8 · verified**：`STEP_Y`/`RESOURCE_Y` 都是 80，与旧图逐像素一致（旧图 80/212/344…、80/336/592…）；变异 4 红。`design.md` 第五节仍写 y=120（Fix Round 1 已注明），属文档漂移，留给主会话。
- **R1-9 · verified**：资源节点按「存在的产物」连续编号（`deriveGraph.ts:223-248`），只有 prd+implement 时 y=80/336；变异 5 红。

**验收逐条（prd.md）**

1. **只触发 1.1/1.3/1.4/2.1 时只出现这 4 步；触发 2.2 后实时出现** —— **通过（结构层）**。真实顺序探针：4 步；加 2.2 → 5 步；1.1/1.3 不消失。但**当前步骤高亮在重复步骤/回环时错位**（R2-1），属状态层，不改变本条的节点集合结论。
2. **14 步全部映射（5 复用 + 9 新增），中文名/icon/color 正确** —— **通过**。表驱动用例逐条断言；人工对照 design.md 映射表 14 条一致；9 个新预设都在 `PRESETS`/`i18n`/`KIND_LOOK`，图标在 `STEP_ICONS` 且客户端 `stepIcons.ts` 有笔画。
3. **资源读写边按旧图规则且只连已触发** —— **通过**。真实任务目录（prd/design/implement/review 都在）实测：1.1→prd/design/implement、prd/design/implement→2.1；2.2/2.3 未触发时没有 review 边；触发 2.2/2.3 后 `2.2->task-review`、`task-review->2.3` 出现。旧图的边集合（1.1→3 资源、3 资源→2.1、2.2→review、review→2.3）全部覆盖。
4. **布局 x=80/520、间隔 132/256，1.0 不再左下角** —— **通过**。实测 1.1/1.3/1.4/2.1 → x=80、y=80/212/344/476；资源 x=520、y=80/336/592/848；1.0 触发时 y=80 排第一。与旧图坐标一致（旧图 y 起点 80）。
5. **既有 + 新增测试通过（基线除外）** —— **通过**。全量 1942/1945，3 个失败均为 `implement.md` 列出的基线；SpecRune 141/142，1 个基线。

**新 finding**

#### R2-1 · major · `src/host/specruneTask.ts:162`（配合 `src/host/workflowSteps.ts:176-216`）
Evidence: `advance` 的当前步骤从「会话里最后一次 `--step` 调用」变成「`readTriggeredSteps` 的最后一个**首次**触发步骤」（`triggered.at(-1)`）。`readTriggeredSteps` 去重后按首次触发顺序返回，重复触发的步骤不会移到末尾，所以 `at(-1)` 是「最远/最新出现过的步骤」，不是「当前步骤」。SpecRune 的 2.2 `Review — fresh check`、2.3 `Fix findings and re-review` 都是 `[required · repeatable]`，且派生图自己画了 `2.3→2.1` 回环（`deriveGraph.ts:140`），重复进入是正常流程：
- 事件 create→1.1→1.3→start→1.4→2.1→2.2→2.3→**2.2**（第二轮 fresh check）：`triggered=[1.1,1.3,1.4,2.1,2.2,2.3]`，`at(-1)=2.3`，而 `readCurrentStep`（旧行为）返回 **2.2**；`followPatch` 新行为把 2.2 标 done、2.3 标 running，旧行为把 2.2 标 running。
- 事件 …→2.2→2.3→**2.1**（修完回到实现，图上的回环）：`at(-1)=2.3`，旧行为 **2.1**，高亮停在「修复」而不是「实现」。
`d42e181` 的 `advance` 用的是 `readCurrentStep`（最后一次 `--step`），`design.md:24` 也写「advance()（状态高亮，沿用）」；Fix Round 1 的 R1-6 只声称去掉 async/await，但实际把当前步骤来源换了，且没有测试锁住重复步骤。影响：图结构正确，但「当前步骤」高亮在 review/fix 循环里错位（用户看到的进度停在上一步）。建议：在同一次扫描里同时返回「边界内最后一次 `--step`」作为 current（或让 `advance` 继续用 `readCurrentStep`），并补一条「真实顺序 + 2.2→2.3→2.2 / 2.3→2.1」断言 2.2（或 2.1）是 running 的用例。
- R2 open: 2026-12-01

#### R2-2 · minor · `tests/host/graphDerived.spec.ts:51、138-158`
Evidence: R1-2 的专用用例断言实例图 2 步 → `nodeCount: 2`，但 fixture `followTask().nodeCount` 也是 2，两个来源数值相同，用例区分不了「实例图步数」与「workflow.md 步骤总数」。变异验证：把 `graph/list` 的 `followEntry(task, nodeCount)` 改回 `followEntry(task)`（即 R1-2 原 bug），该用例仍绿，只有既有「文件图照旧…」用例（无实例、期望 nodeCount 1）变红。也就是说实例分支的修复没有被独立锁住。建议把 fixture 的 `nodeCount` 改成与实例步数不同的值（如 14 或 6），或断言 `nodeCount !== task.nodeCount`。
- R2 deferred: 测试强度问题，当前代码行为正确；建议下一轮顺手加强，不单独阻塞。

#### R2-3 · nit · `src/host/specruneTask.ts:10`
Evidence: 模块注释仍写「步骤集合来自会话事件里的 `--step`（以本任务的 `task start` 为边界）」，R1-1 修复后边界已是 `task create`；与 `readTriggeredSteps` 的 JSDoc 和实现矛盾。建议改成「最近一次 task create（无 create 时 task start）」。
- R2 deferred: 纯注释，建议与 R2-1 同文件一起改。

**未验证项**

- 真机 DSH 画布渲染（新图标/颜色、重复步骤高亮）未验证：本会话没有可操作的画布实例；图标名已在客户端 `stepIcons.ts` 找到笔画，颜色在 `STEP_COLORS` 内。
- 本任务真实父会话在 `task create` 之后没有调用过 `--step`（父会话日志核对），所以真实派生图当前会走 phase 回退（只画 2.1）；验收 1 的复现按父代理给定的真实顺序构造，不是该会话的实际事件。这是流程约定（`workflow.md` 让 agent 调 `--step`）未被执行，不是本实现缺陷，但真机上「图停在 2.1」可能被误认为功能没生效。
- 同一会话先 create 任务 A、再 `task start` 任务 B（B 不是本会话 create 的）时，边界仍是 A 的 create，A 的步骤会带进 B 的图；这是 create 优先规则的残余风险，父代理指定的边界即如此，未作为 finding。
- `readTriggeredSteps` 对「bash 命令里 heredoc 含 `specrune context --mode phase --step N.N` 文本」仍会误判为触发（与旧 `readCurrentStep` 同源，R5-1 只过滤了工具名）；本任务父会话 create 之后没有这类命令，未复现。

## Fix Round 2 — 2026-12-01

修复者：specrune-implement（derived-impl）。prd.md 未改；SpecRune 代码零改动；未 commit/push。

### R2-1 · major · 已修复
- `ensure` 恢复**两条独立的数据线**：图结构用 `readTriggeredSteps`（已触发集合，经 `shownSteps` 过滤/回退），状态高亮用 `readCurrentStep`（最后一次 `--step`）。不再用 `triggered.at(-1)` 替代后者。
- 实现：`src/host/specruneTask.ts` 的 `ensure` 末尾 `const step = await readCurrentStep(deps.sessionQuery?.(), sessionId)`；模块注释同步说明两者为什么不能互替（R2-3）。
- 测试：`tests/host/specruneTask.spec.ts` 新增两条：
  - 「重复触发同一步：高亮最后一次 --step（2.2 → 2.3 → 2.2）」→ 2.1 done、**2.2 running**、2.3 pending；
  - 「2.3→2.1 回环：高亮回到 2.1」→ **2.1 running**、2.2/2.3 pending。
  - `make()` 的事件顺序同步修正：没触发 1.4 时 `task start` 放在步骤之前（执行阶段步骤都在 1.4 之后），否则 `readCurrentStep` 会先撞到边界。
  - 「任务出现」用例的 `reads.length` 从 2 改为 4：每轮读两次会话（触发集合 + 当前步骤），这是 R2-1 的显式代价。
- 变异验证：把 `advance(..., step)` 改回 `advance(..., triggered.at(-1) ?? null)` → 两条 R2-1 用例同时变红（2 failed / 16 passed）；已恢复。

### R2-2 · minor · 已修复
- `tests/host/graphDerived.spec.ts` 的 R1-2 用例把 fixture 的 `nodeCount` 改成 9（与实例的 2 步不同），并覆盖模块级 `index`。
- 变异验证：把 `graph/list` 退回 `followEntry(task)`（不读实例）→ 该用例与第一个 `graph/list` 用例同时变红（2 failed / 21 passed）；已恢复。

### R2-3 · nit · 已修复
- `src/host/specruneTask.ts` 模块注释从「以 `task start` 为边界」改为「以 `task create` 为边界；没有 create 时退回 `task start`」，并补一句「状态高亮另读最后一次 `--step`，两者互不替代」。

### 命令结果（Fix Round 2）
| 命令 | 结果 |
|---|---|
| `cd /Users/Dae/Downloads/codes/dsh-workflow-lite && pnpm --config.verify-deps-before-run=false test` | 连续 2 次：143 文件 141 通过 / 2 失败；**1947 用例 1944 通过 / 3 失败**，失败恰为基线（`watchKit.spec.ts` 1 + `client/listView.spec.ts` 2）。另有 1 次运行多出 `tests/host/triggerSources.spec.ts > 监听：启动后跑 poke…`（真实进程 + 时序），单独跑该文件 41/41 通过，判定为并发 flaky，与本任务改动无关。 |
| `pnpm --config.verify-deps-before-run=false exec biome check src/ tests/` | 通过（Checked 1073 files, No fixes applied） |
| `pnpm --config.verify-deps-before-run=false exec tsc --noEmit` | 通过（无输出） |
| `cd /Users/Dae/Downloads/codes/SpecRune && node --test plugins/dsh/test/` | 142 用例：141 通过 / 1 失败；失败为基线 `locate.js 的状态档`。 |
| `git status --porcelain`（SpecRune） | 仅 `?? .specrune/tasks/12-01-derived-step-presets/`；`core/`、`plugins/` 零改动。 |

### 未修复 / 说明
- 无。R1-8 的 `design.md` 文档差异（120 → 80）仍留给主会话。

### Round 3 — 2026-12-01
Diff: workflow-lite fork `feat/specrune-derived-graph` 工作区 vs `d42e181`（15 个文件，+1006/−114，未提交）；SpecRune `feat/workflow-interface` 工作区只有任务目录（未跟踪），`core/`、`plugins/` 零改动。
Reviewer: specrune-check（derived-check-3）
Candidate: red
Verdict: （未记录；由主会话裁决）
New: R3-1（major）
Verified: R1-1、R1-2、R1-3、R1-4、R1-5、R1-6、R1-7、R1-8、R1-9、R2-1、R2-2、R2-3

**核查范围**

- 任务工件：`prd.md`、`design.md`、`implement.md`、`implement.jsonl`、`check.jsonl`、`task.json`、`review.md`（Round 1 / Fix Round 1 / Round 2 / Fix Round 2）。
- 规范：`check.jsonl` 三条（`plugins/workflow-lite-bridge.md`、`guides/quality-guidelines.md`、`guides/agent-plugin-contract.md`）+ `implement.jsonl` 的 `architecture.md`、`plugins/dsh-plugin-conventions.md`。
- 代码：15 个改动文件全读（src 9 + tests 6）；另读 `runs/derived.ts`、`followTasks.ts`、`shared/appearance.ts`、`client/ui/kit/stepIcons.ts`、`client/model/library.ts`、旧图 `~/.dsh/workflow-lite/workflows/specrune-12-01-specrune-workflow-bridge.json`、`.specrune/workflow.md`（1.4 的调用顺序）、父会话日志（`session-adeeeea0…` 的真实 `--step` 顺序）。
- 真实链路探针（`/tmp/probe-r3.mts`、`/tmp/probe-r3-window.mts`，直接 import 仓库源码、不写仓库）：`registerSpecruneFollow → ensure → readTriggeredSteps / readCurrentStep / shownSteps / deriveDocument / advance`。

**命令结果**

| 命令 | 结果 |
|---|---|
| `cd /Users/Dae/Downloads/codes/dsh-workflow-lite && pnpm --config.verify-deps-before-run=false test`（第 1 次） | 143 文件：141 通过 / 2 失败；1947 用例：**1944 通过 / 3 失败**，失败恰为基线：`tests/host/watchKit.spec.ts` 1 + `tests/client/listView.spec.ts` 2。 |
| 同上（第 2 次） | 143 文件：140 通过 / 3 失败；1947 用例：**1943 通过 / 4 失败**：基线 3 + `tests/host/triggerSources.spec.ts > 监听：启动后跑 poke 制造事件…`（真实进程 + 3 秒窗口，全量并发下的 flaky；单独连跑 3 次 41/41 通过；该文件不 import 本任务任何改动文件）。 |
| 同上（第 3 次） | 143 文件：141 通过 / 2 失败；1947 用例：**1944 通过 / 3 失败**，失败回到基线 3。 |
| `pnpm --config.verify-deps-before-run=false exec biome check src/ tests/` | 通过（Checked 1073 files, No fixes applied，exit 0） |
| `pnpm --config.verify-deps-before-run=false exec tsc --noEmit` | 通过（无输出，exit 0） |
| `cd /Users/Dae/Downloads/codes/SpecRune && node --test plugins/dsh/test/` | 142 用例：141 通过 / 1 失败；失败为基线 `locate.js 的状态档`（macOS `/private` 前缀），exit 1。 |
| 聚焦 5 个测试文件（workflowSteps / deriveGraph / specruneTask / graphDerived / client library） | 5 文件 93/93 通过 |
| `git diff --name-only upstream/master..HEAD -- core/` | 空 |
| `git status --porcelain core/ plugins/` | 空 |
| `git status --porcelain`（SpecRune） | 仅 `?? .specrune/tasks/12-01-derived-step-presets/` |

**变异验证**（临时注入，全部已恢复；恢复后 8 个文件 sha256 与注入前逐一相同，`git status` 与 diffstat +1006/−114 不变）

| # | 变异 | 结果 |
|---|---|---|
| 1 | **R2-1**：`advance({ ...follow, steps }, step)` → `advance({ ...follow, steps }, triggered.at(-1) ?? null)` | `specruneTask.spec.ts` **2 failed / 16 passed**，恰为两条 R2-1 用例（重复 2.2、回环 2.1）。恢复后 `specruneTask.ts` sha256 `ec468a4a…` 一致。 |
| 2 | **R2-2/R1-2**：`graph/list` 的 `followEntry(task, nodeCount)` → `followEntry(task)` | `graphDerived.spec.ts` **2 failed / 21 passed**：R1-2 专用用例（fixture nodeCount=9、实例 2 步）与既有「文件图照旧」用例同时红。恢复后 `graph.ts` sha256 `48e6724d…` 一致。 |
| 3 | **R1-1**：`const edge = create >= 0 ? create : start` → `start >= 0 ? start : create` | `workflowSteps.spec.ts` 的「真实顺序 …（R1-1）」与 `specruneTask.spec.ts` 的「验收 1」同时红（2 failed / 35 passed）。恢复后 `workflowSteps.ts` sha256 `ac8db1a6…` 一致。 |
| 4 | **R1-4**：`commandText` 去掉 `COMMAND_TOOLS` 过滤 | `readCurrentStep` 的 R5-1 用例与 `readTriggeredSteps` 的消息类用例同时红。恢复后 sha256 一致。 |
| 5 | **R1-5**：`SPECRUNE_STEP_PRESETS['1.5'].label` → 「完成标准X」 | 14 步表驱动用例红。恢复后 `deriveGraph.ts` sha256 `5b99567d…` 一致。 |
| 6 | **R1-8**：`STEP_Y = 80` → `120` | 3 个坐标用例红。恢复后 sha256 一致。 |
| 7 | **R1-9**：资源 y 改回 `ARTIFACTS.findIndex(...)`（固定槽位） | 资源坐标用例红。恢复后 sha256 一致。 |
| 8 | **R1-3**：`graph/load` 忽略实例 document | 「跟随实例已存在」用例红。恢复后 sha256 一致。 |

**R2-1 专项复核（两条独立数据线）**

- 代码：`src/host/specruneTask.ts:151` 图结构用 `readTriggeredSteps` + `shownSteps`；`:166` 状态高亮用 `readCurrentStep`；`:167` 用 `step`（不再用 `triggered.at(-1)`）。模块注释 `:10-13` 已说明两者不能互替（R2-3）。确认。
- 真实链路探针（事件：create → 1.1 → 1.3 → task start → 1.4 → 2.1 → 2.2 → 2.3 → **2.2**）：
  - `triggered = ["1.1","1.3","1.4","2.1","2.2","2.3"]`；`readCurrentStep = "2.2"`；
  - 图节点 `["1.1","1.3","1.4","2.1","2.2","2.3"]`；状态 `1.1/1.3/1.4/2.1 done、2.2 running、2.3 pending`。**通过**。
- 回环（create → task start → 2.1 → 2.2 → 2.3 → **2.1**）：`triggered = ["2.1","2.2","2.3"]`；`readCurrentStep = "2.1"`；状态 `2.1 running、2.2/2.3 pending`。**通过**。
- 变异 1：改回 `triggered.at(-1)` → 两条用例同时红；恢复后 sha256 一致。**R2-1 verified**。
- 但 R2-1 的修复在「task start 之后、下一个 `--step` 之前」这个真实窗口仍不成立 → **R3-1**。

**R2-2 / R2-3 复核**

- R2-2：`tests/host/graphDerived.spec.ts:140` fixture `nodeCount: 9`，实例 2 步；变异 2 证明「退回 `followEntry(task)`」时该用例红 → 实例分支已被独立锁住。**verified**。
- R2-3：`src/host/specruneTask.ts:10-13` 模块注释已改为「以 `task create` 为边界；没有 create 时退回 `task start`」，并补「状态高亮另读最后一次 `--step`，两者互不替代」。**verified**。

**R1 逐条回归**

- **R1-1 verified**：边界确为 create 优先、无 create 退回 start（`workflowSteps.ts:184-199`）；真实顺序探针 `readTriggeredSteps = ["1.1","1.3","1.4","2.1"]`，1.4 之后 1.1/1.3 不消失；变异 3 红。
- **R1-2 verified**：`graph/list` 有实例用 `document.nodes.filter(isStep).length`，无实例用 `shownSteps(..., [], phase).length`（`rpc/graph.ts:82-88`）；R2-2 用例已能独立锁住实例分支（变异 2 红）。
- **R1-3 verified**：`graph/load` fallback 无 `readTriggeredSteps` 死调用，直接 `shownSteps(task.steps, [], phase)`（`rpc/graph.ts:107-113`）；变异 8 红。
- **R1-4 verified**：消息类用例携带完整 `specrune context --mode phase --step 9.9/8.8`（`workflowSteps.spec.ts:338-350`）；变异 4 红。
- **R1-5 verified**：14 条逐条断言 preset/label/icon/color + 键集合完全相同（`deriveGraph.spec.ts:124-151`）；变异 5 红；另用脚本逐条比对 design.md 映射表与 `i18n/library.ts` 中文 label，14 条全部一致。
- **R1-6 verified**：`advance` 同步（`specruneTask.ts:128-138`），无 async/await。
- **R1-7 verified**：`setStep(null)` 已删，`setStep` 只追加非 null（`specruneTask.spec.ts:199-201`）。
- **R1-8 verified**：`STEP_Y`/`RESOURCE_Y` = 80；探针坐标步骤 80/212/344/476、资源 80/336/592/848，与旧图逐像素一致；变异 6 红。`design.md` 第五节仍写 `y=120`，属文档漂移（R1-8 已注明），不影响代码。
- **R1-9 verified**：资源节点按存在的产物连续编号（`deriveGraph.ts:223-248`）；探针 4 个产物 80/336/592/848；变异 7 红。

**验收逐条（prd.md）**

1. **只触发 1.1/1.3/1.4/2.1 时只出现这 4 步；触发 2.2 后实时出现** —— **通过**。真实链路探针：4 步 + 资源；追加 `--step 2.2` 后图变 5 步（`["1.1","1.3","1.4","2.1","2.2"]`），1.1/1.3 不消失。状态高亮在「task start 之后、2.1 之前」的窗口另有 R3-1。
2. **14 步全部映射（5 复用 + 9 新增），中文名/icon/color 正确** —— **通过**。脚本逐条比对 `SPECRUNE_STEP_PRESETS` ↔ design.md ↔ `i18n/library.ts` zh label：14 条全一致；9 个新预设都在 `PRESETS`/`i18n`/`KIND_LOOK`，图标在 `STEP_ICONS` 且 `stepIcons.ts` 有笔画，颜色在 `STEP_COLORS`。design.md 的「产出」列：8 个 `output:false`、`research` → `research-notes.md`，实现一致（PRD 的「产出」按 output 声明理解）。
3. **资源读写边按旧图规则且只连已触发** —— **通过**。探针（prd/design/implement/review 都在）：`1.1->task-prd/design/implement`、`task-prd/design/implement->2.1`、`2.2->task-review`、`task-review->2.3`；未触发 2.2/2.3 时没有 review 边。旧图 17 条边按节点对应关系全部重现；新代码按 implement.md 的「相邻已触发步骤连成链」额外生成 `2.3->3.2`（旧图没有这条直连，实现计划明确要求，未作为 finding）。
4. **布局与旧图一致：x=80/520、1.0 不再左下角** —— **通过**。探针步骤 x=80、y=80/212/344/476；资源 x=520、y=80/336/592/848，与旧图 JSON 逐节点一致；1.0 触发时 y=80 排第一（`deriveGraph.spec.ts:269-281`）。
5. **既有 + 新增测试通过（基线除外）** —— **通过**。3 次全量：基线失败稳定为 watchKit 1 + listView 2；第 2 次多出的 `triggerSources` listen/poke 是并发 flaky（单独 3 次全绿、不 import 本任务改动文件）；SpecRune 端 141/142，1 个基线。

**新 finding**

#### R3-1 · major · `src/host/specruneTask.ts:166-167`（配合 `src/host/workflowSteps.ts:142-164` 的 `task start` 边界、`specruneTask.ts:67-76` 的 `phaseStep`）
Evidence: R2-1 修复后状态高亮改回 `readCurrentStep`（最后一次 `--step`），但 `readCurrentStep` 的边界仍是**最近一次 `task start`**（`workflowSteps.ts:157-158`），而图结构的边界已改为 `task create`（`workflowSteps.ts:184-199`）。真实工作流顺序是 create → `--step 1.1` → `--step 1.3` → `--step 1.4` → `task start`（`.specrune/workflow.md` 1.4 的 bash 是 `task start`，`--step 1.4` 是读步骤文本、在它之前）：`task start` 之后到下一个 `--step`（2.1）之前，`readCurrentStep` 从末尾反向扫到 `task start` 即返回 `null`。此时 `advance({ ...follow, steps }, null)` 用**已触发子集**调 `followPatch`；`phaseStep(ids, 'execute')` 找不到 2.x，落到 `ids[0]`，于是：
- 探针 `/tmp/probe-r3-window.mts`（真实函数链路）事件 = create → 1.1 → 1.3 → 1.4 → task start，task phase = execute：图 `["1.1","1.3","1.4"]`，状态 `{"1.1":"running","1.3":"pending","1.4":"pending"}`。
- 即任务刚激活（1.4）后，画布把**1.1 侦察**标成当前、1.3/1.4 还 pending；直到下一轮 assemble（下一个用户回合，通常是实现回合结束后）才纠正。这是用户可见的进度回退。
- 对照：`d42e181` 的 `advance` 传完整 14 步步骤表，同一事件下 `followPatch(..., null)` 选中 **2.1**（execute 阶段第一步）；Fix Round 1 的 `triggered.at(-1)` 会选中 **1.4**。两者都不是 1.1。
- 为什么测试没抓住：`tests/host/specruneTask.spec.ts` 的 `make()` 在没触发 1.4 时把 `task start` 放在步骤**之前**（`:168-178`），而「真实顺序」用例都带 2.1（`:249-274`），所以没有「task start 之后、下一个 --step 之前」的事件顺序；R2-1 的两条用例也都在 `task start` 之后有 `--step`。
修复方向（judgment）：让 `readCurrentStep` 与 `readTriggeredSteps` 用同一套边界（优先 `task create`、无 create 退回 `task start`），或在 `followPatch`/`advance` 里用完整步骤表解析 phase 回退、只把结果限制在图里已有的节点上。补一条「create → 1.1 → 1.3 → 1.4 → task start（无后续 --step）→ 高亮不是 1.1」的用例。
- R3 open: 2026-12-01

**未验证项**

- 真机 DSH 画布渲染（新图标/颜色、R3-1 的激活窗口高亮）未验证：本会话没有可操作的画布实例；图标名已在客户端 `stepIcons.ts` 找到笔画，颜色在 `STEP_COLORS` 内，状态链路用真实函数探针验证。
- 本任务真实父会话（`session-adeeeea0…`）在 `task create`（seq 2284）/`task start`（seq 2346）之后没有调用过 `--step`（父会话日志核对），所以真实派生图当前走 phase 回退（只画 2.1）；验收 1 与 R3-1 的复现按 `workflow.md` 的真实顺序构造，不是该会话的实际事件。
- 同一会话先 create 任务 A、再 `task start` 任务 B（B 不是本会话 create 的）时，`readTriggeredSteps` 仍以 A 的 create 为边界，A 的步骤会带进 B 的图（Round 2 已记，父代理指定的边界如此，未作为 finding）。
- `readTriggeredSteps` 对 bash heredoc 里含 `specrune context --mode phase --step N.N` 文本仍会误判（与 `readCurrentStep` 同源）；本会话未复现，未作为 finding。
- 每轮 `ensure` 读两次 `readSession`（图结构 + 当前步骤）：两次读之间若有新事件，图与高亮可能来自不同快照，下一轮通知会纠正；R2-1 的显式代价，未作为 finding。

Candidate: red

## 用户决定 — 2026-12-01（Round 3 后）

主会话按 3 轮断路器停下询问，用户选择：**延长 1 轮**（review 预算 → 4 轮），修 R3-1（激活窗口高亮错位）后开第 4 轮 fresh check。此授权即第 4 轮的依据。

## Fix Round 3 — 2026-12-01

修复者：specrune-implement（derived-impl）。prd.md 未改；SpecRune 代码零改动；未 commit/push。
依据：R3-1（major）+「用户决定」段的延长 1 轮授权。

### R3-1 · major · 已修复（方向 1：统一边界）
- 抽出 `taskBoundary(events)`（`src/host/workflowSteps.ts`）：最近一次 `task create`；没有 create 时退回最近一次 `task start`；`-1` = 从会话开头算。
- `readCurrentStep` 与 `readTriggeredSteps` 都用它，不再各自维护边界：**状态高亮与图结构看到同一个「本任务范围」**。
- 效果：真实顺序 create → `--step 1.1` → `1.3` → `1.4` → `task start`（之后没有下一个 `--step`）时，`readCurrentStep` 返回 `1.4`（不再因 `task start` 返回 `null`），高亮落在 1.4，不再退回已触发子集的 `ids[0]`（1.1）。
- 附带修复：`rpc/follow.ts` 的「继续」消息在同一窗口也会带 `1.4`，不再丢步骤。
- 测试：
  - `tests/host/workflowSteps.spec.ts` 新增「task create 边界：激活窗口（--step 1.4 在 task start 之前）仍读到最后一次 --step（R3-1）」→ 断言 `1.4`；
  - `tests/host/specruneTask.spec.ts` 的 `make()` 增加 `startAfter` 选项（把 `task start` 插到指定步骤之后），新增「激活窗口 … 高亮 1.4，不是 1.1（R3-1）」→ 断言 1.1/1.3 done、**1.4 running**。
- 变异验证：`taskBoundary` 改回 `start` 优先 → 4 条用例同时变红（R3-1 两条新用例 + R1-1 的真实顺序、验收 1 两条回归用例）；已恢复（sha256 `3d6b5be24fcac85fce1449a367d9c6e5bbb9da42962fc4a2735cf58cf02e4993`）。
- 说明：review 给出的方向 2（`followPatch` 用完整步骤表做 phase 回退）未采用——方向 1 让两条数据线共用同一套边界，语义更一致；`followPatch` 的 phase 回退保持原样（仅在完全没有 `--step` 时生效）。

### 命令结果（Fix Round 3）
| 命令 | 结果 |
|---|---|
| `cd /Users/Dae/Downloads/codes/dsh-workflow-lite && pnpm --config.verify-deps-before-run=false test`（连续 2 次） | 143 文件：141 通过 / 2 失败；**1949 用例：1946 通过 / 3 失败**，失败恰为基线：`tests/host/watchKit.spec.ts` 1 + `tests/client/listView.spec.ts` 2。 |
| `pnpm --config.verify-deps-before-run=false exec biome check src/ tests/` | 通过（Checked 1073 files, No fixes applied，exit 0） |
| `pnpm --config.verify-deps-before-run=false exec tsc --noEmit` | 通过（无输出，exit 0） |
| `cd /Users/Dae/Downloads/codes/SpecRune && node --test plugins/dsh/test/` | 142 用例：141 通过 / 1 失败；失败为基线 `locate.js 的状态档`。 |
| `git status --porcelain`（SpecRune） | 仅 `?? .specrune/tasks/12-01-derived-step-presets/`；`core/`、`plugins/` 零改动。 |

### 未修复 / 说明
- 无。R1-8 的 `design.md` 文档差异（120 → 80）仍留给主会话。

## Round 4 — 2026-12-01

Diff: workflow-lite fork `feat/specrune-derived-graph` 工作区 vs `d42e181`（15 个文件，+1092/−128，未提交）；SpecRune `feat/workflow-interface` 工作区只有任务目录（未跟踪），`core/`、`plugins/` 零改动。
Reviewer: specrune-check（derived-check-4）
Candidate: green
Verdict: （未记录；由主会话裁决）
New: R4-1（minor）
Verified: R1-1、R1-2、R1-3、R1-4、R1-5、R1-6、R1-7、R1-8、R1-9、R2-1、R2-2、R2-3、R3-1

**核查范围**

- 任务工件：`prd.md`、`design.md`、`implement.md`、`implement.jsonl`、`check.jsonl`、`task.json`、`review.md`（Round 1 / Fix Round 1 / Round 2 / Fix Round 2 / Round 3 / 用户决定 / Fix Round 3）。
- 规范：`check.jsonl` 三条（`plugins/workflow-lite-bridge.md`、`guides/quality-guidelines.md`、`guides/agent-plugin-contract.md`）+ `implement.jsonl` 的 `architecture.md`、`plugins/dsh-plugin-conventions.md`。
- 代码：15 个改动文件全读；另读 `runs/derived.ts`、`followTasks.ts`、`rpc/follow.ts`、`shared/appearance.ts`、`client/model/library.ts`、`client/i18n/library.ts`、`tests/shared/inputs.spec.ts` 的既有测试改动、`.specrune/workflow.md`、旧图 `~/.dsh/workflow-lite/workflows/specrune-12-01-specrune-workflow-bridge.json`、父会话日志（`session-adeeeea0…`，2488 行）的真实 `task create` / `task start` / `--step` 事件。
- 独立探针（`/tmp/r4-probe.mts`、`/tmp/r4-real.mts`，直接 import 仓库源码、不写仓库）：`registerSpecruneFollow → ensure → readTriggeredSteps / readCurrentStep / shownSteps / deriveDocument / advance`，以及 `dispatchFollow('follow/control', resume)`；真实任务目录 `.specrune/tasks/12-01-derived-step-presets` + 真实 `workflow.md` + 旧图 JSON 对照。

**命令结果**

| 命令 | 结果 |
|---|---|
| `cd /Users/Dae/Downloads/codes/dsh-workflow-lite && pnpm --config.verify-deps-before-run=false test`（第 1 次） | 143 文件：141 通过 / 2 失败；1949 用例：**1946 通过 / 3 失败**。失败恰为基线：`tests/host/watchKit.spec.ts` 1 + `tests/client/listView.spec.ts` 2。 |
| 同上（第 2 次） | 143 文件：141 通过 / 2 失败；**1946 通过 / 3 失败**，失败与第 1 次逐条相同（watchKit 1 + listView 2）。 |
| `pnpm --config.verify-deps-before-run=false exec biome check src/ tests/` | 通过（Checked 1073 files, No fixes applied，exit 0） |
| `pnpm --config.verify-deps-before-run=false exec tsc --noEmit` | 通过（无输出，exit 0） |
| `cd /Users/Dae/Downloads/codes/SpecRune && node --test plugins/dsh/test/` | 142 用例：141 通过 / 1 失败（基线 `locate.js 的状态档`，macOS `/private` 前缀），exit 1 |
| 聚焦 6 个测试文件（workflowSteps / deriveGraph / specruneTask / graphDerived / client library / followTasks） | 6 文件 103/103 通过 |
| `git diff --name-only upstream/master..HEAD -- core/` | 空 |
| `git status --porcelain core/ plugins/` | 空 |
| `git status --porcelain`（SpecRune） | 仅 `?? .specrune/tasks/12-01-derived-step-presets/` |
| workflow-lite `git status` / `git diff --shortstat d42e181` | 15 个改动文件，+1092/−128（与 Round 3 记录一致） |

**变异验证**（临时注入，全部已恢复；恢复后 15 个改动文件 `sha256sum -c` 全部 OK，`git status` 与 diffstat 不变）

| # | 变异 | 结果 |
|---|---|---|
| 1 | **R3-1**：`return create >= 0 ? create : start` → `return start >= 0 ? start : create`（`workflowSteps.ts:112`） | 4 红 / 35 绿，恰为：`workflowSteps.spec.ts > readCurrentStep > task create 边界：激活窗口…（R3-1）`、`workflowSteps.spec.ts > readTriggeredSteps > 真实顺序…（R1-1）`、`specruneTask.spec.ts > 激活窗口…高亮 1.4，不是 1.1（R3-1）`、`specruneTask.spec.ts > 只触发 1.1/1.3/1.4/2.1…（验收 1）`。恢复后 `workflowSteps.ts` sha256 `3d6b5be24fcac85fce1449a367d9c6e5bbb9da42962fc4a2735cf58cf02e4993`（与注入前一致）。 |
| 2 | **R1-4**：`commandText` 去掉 `COMMAND_TOOLS` 过滤 | `readCurrentStep > 消息类工具里的 --step / task start 不误判（R5-1）` 与 `readTriggeredSteps > 消息类工具里的完整 specrune 命令不误判` 同时红（2 failed / 18 passed）。恢复后 sha256 一致。 |
| 3 | **R1-5**：`SPECRUNE_STEP_PRESETS['1.5'].label` → 「完成标准X」 | 14 步表驱动用例红（1 failed / 20 passed）。恢复后 sha256 一致。 |
| 4 | **R1-8**：`STEP_Y = 80` → `120` | 3 个坐标用例红。恢复后 sha256 一致。 |
| 5 | **R1-9**：资源 y 改回 `ARTIFACTS.findIndex(...)`（固定槽位） | 「资源节点用中文名，排一列」用例红（1 failed / 20 passed）。恢复后 sha256 一致。 |
| 6 | **R1-3**：`graph/load` 的 `current ??` → `undefined ??`（忽略实例 document） | 「跟随实例已存在：用实例里最新的图」用例红（1 failed / 22 passed）。恢复后 sha256 一致。 |
| 7 | **R1-2/R2-2**：`graph/list` 的 `followEntry(task, nodeCount)` → `followEntry(task)` | 2 红：R1-2 专用用例（fixture nodeCount=9、实例 2 步）与既有「文件图照旧」用例。恢复后 sha256 一致。 |
| 8 | **R2-1**：`advance({ ...follow, steps }, step)` → `advance({ ...follow, steps }, triggered.at(-1) ?? null)` | 2 红：两条 R2-1 用例（重复 2.2、回环 2.1）。恢复后 sha256 一致。 |

**R3-1 专项复核（本轮重点）**

- **共享边界**：`taskBoundary(events)` 在 `src/host/workflowSteps.ts:98-113`（最近一次 `task create`；无 create 退回最近一次 `task start`；`-1` = 会话开头）；`readCurrentStep`（`:174`）与 `readTriggeredSteps`（`:207`）都调用它，不再各自维护边界。确认。
- **真实场景**（探针 `/tmp/r4-probe.mts`，事件 = create → `--step 1.1` → `1.3` → `1.4` → `task start`，之后没有下一个 `--step`；phase=execute）：
  - `readTriggeredSteps = ["1.1","1.3","1.4"]`；`readCurrentStep = "1.4"`；
  - 图步骤 `["1.1","1.3","1.4"]`；状态 `{"1.1":"done","1.3":"done","1.4":"running"}`——**高亮 1.4，不是 1.1**。通过。
- **`follow/control` 的「继续」消息**（同一激活窗口，`dispatchFollow` 真实链路）：`ok: true`，正文 `继续。当前任务 .specrune/tasks/12-01-demo，进行到步骤 1.4（Activate task）。（来自工作流画布）`——带 1.4。通过。
- **变异 1**：`taskBoundary` 改回 start 优先 → 上述 4 条用例同时红；恢复后 sha256 一致。通过。
- 对照：`d42e181` 的 `advance` 传完整步骤表、同一事件下 phase 回退到 2.1；Fix Round 1 的 `triggered.at(-1)` 选中 1.4 但丢了 1.1/1.3 的图结构。当前实现同时满足图结构与高亮。

**R1 / R2 回归复核（本轮逐条重新验证）**

- **R1-1 verified**：边界确为 create 优先、无 create 退回 start（`workflowSteps.ts:98-113`）；真实顺序探针 4 步、1.4 后 1.1/1.3 不消失；变异 1 红。
- **R1-2 verified**：`graph/list` 有实例用 `document.nodes.filter(isStep).length`，无实例用 `shownSteps(..., [], phase).length`（`rpc/graph.ts:82-88`）；变异 7 红。
- **R1-3 verified**：`graph/load` fallback 无 `readTriggeredSteps` 死调用，直接 `shownSteps(task.steps, [], task.fact.phase)`（`rpc/graph.ts:107-113`）；变异 6 红。
- **R1-4 verified**：消息类用例携带完整 `specrune context --mode phase --step 9.9/8.8`（`workflowSteps.spec.ts:377-389`）；变异 2 红。
- **R1-5 verified**：14 条逐条断言 preset/label/icon/color + 键集合完全相同（`deriveGraph.spec.ts:124-151`）；变异 3 红；另用真实数据探针逐条对照 design.md 映射表，14 条一致。
- **R1-6 verified**：`advance` 同步（`specruneTask.ts:128`，无 async/await）。
- **R1-7 verified**：`setStep(null)` 已删（全仓 grep 无残留），`setStep` 只追加非 null。
- **R1-8 verified**：`STEP_Y`/`RESOURCE_Y` = 80；真实目录探针坐标 80/212/344/476、资源 80/336/592/848，与旧图 JSON 逐节点一致；变异 4 红。
- **R1-9 verified**：资源节点按存在的产物连续编号（`deriveGraph.ts:223-248`）；只有 prd+implement 时 y=80/336；变异 5 红。
- **R2-1 verified**：图结构用 `readTriggeredSteps`（`:151`）、状态高亮用 `readCurrentStep`（`:166`）、`advance(..., step)`（`:167`）；变异 8 红；探针重复（2.2→2.3→2.2 → 2.2 running）与回环（2.3→2.1 → 2.1 running）正确。
- **R2-2 verified**：`graphDerived.spec.ts` fixture `nodeCount: 9`、实例 2 步；变异 7 红。
- **R2-3 verified**：模块注释 `:10-13` 已写「create 优先、无 create 退回 start」+「状态高亮另读最后一次 `--step`，两者互不替代」。

**验收逐条（prd.md）**

1. **只触发 1.1/1.3/1.4/2.1 时只出现这 4 步；触发 2.2 后实时出现** —— **通过**。真实顺序探针：图 `["1.1","1.3","1.4","2.1"]`；追加 `--step 2.2` 后 `["1.1","1.3","1.4","2.1","2.2"]`，1.1/1.3 不消失。真实任务目录（prd/design/implement/review 都在）同样 4 步 + 4 资源。
2. **14 步全部映射（5 复用 + 9 新增），中文名/icon/color 正确** —— **通过**。表驱动用例逐条断言；真实数据探针逐条对照 design.md 映射表：`preset`/`label`/`icon`/`color` 14 条全一致；9 个新预设都在 `PRESETS`、`i18n/library.ts`（中英）、`KIND_LOOK`，label 与 design.md 中文名一致。
3. **资源读写边按旧图规则且只连已触发** —— **通过**。真实目录探针：`1.1->task-prd/design/implement`、`task-prd/design/implement->2.1`；触发 2.2/2.3 后出现 `2.2->task-review`、`task-review->2.3`；无触发（phase 回退 2.1）时只有 3 条读边、没有写边。旧图 17 条边按节点对应关系全部重现（资源 id 前缀 `task-` 是实现选择）。
4. **布局与旧图一致：x=80/520、间隔 132/256，1.0 不再左下角** —— **通过**。真实目录探针：步骤 x=80、y=80/212/344/476/608/740；资源 x=520、y=80/336/592/848；与旧图 JSON 逐节点坐标相同；1.0 触发时 y=80 排第一（`deriveGraph.spec.ts:269-281`）。
5. **既有 + 新增测试通过（基线除外）** —— **通过**。两次全量均为 1946/1949、失败恰为基线 3 条；SpecRune 141/142（基线 `locate.js`）；聚焦 6 文件 103/103。

**新 finding**

#### R4-1 · minor · `tests/host/graphDerived.spec.ts:353-415`
Evidence: Fix Round 3 声称「`rpc/follow.ts` 的『继续』消息在同一窗口也会带 1.4」，行为本身已由本轮真实链路探针验证正确（消息正文带「进行到步骤 1.4（Activate task）」），但 `follow/control` 的测试没有锁住这个窗口：既有 3 条 continue 用例分别是「默认 fixture（start → 2.1）」「无 create、start 后无 step → 降级」「完全无步骤 → 降级」，没有「有 create、`--step 1.4` 在 `task start` 之前、之后没有 step」的断言。底层 `readCurrentStep` 的 R3-1 用例已锁住同一函数，缺的只是这一层的回归断言；把边界改回 start 优先时该层不会独立变红（变红的是 readCurrentStep / specruneTask 用例）。建议补一条与 R3-1 同窗口的 `dispatchFollow` 用例，断言消息含 `1.4`。
- R4 deferred: 行为正确、底层已锁；补集成断言属可选加强，不影响验收 1-5，不阻塞本轮。

**未验证项**

- 真机 DSH 画布渲染（新图标/颜色、激活窗口高亮）未验证：本会话没有可操作的画布实例；图标名已在客户端 `stepIcons.ts` 找到笔画，颜色在 `STEP_COLORS` 内，状态链路用真实函数探针验证。
- 父会话真实事件已核对（`session-adeeeea0…`）：本任务 `task create` 在 seq 2284、`task start` 在 seq 2346，两者之间与之后都没有 `--step` 调用（create 之前的 `--step 1.2/3.2/3.3/3.4` 属于旧任务，被 create 边界正确排除）。所以真机派生图当前走 phase 回退（只画 2.1）；R3-1 与验收 1 的激活窗口按 `workflow.md` 的真实顺序构造，不是该会话的实际事件。这是流程约定（`workflow.md` 让 agent 每步调 `--step`）未被执行，不是本实现缺陷。
- 同一会话先 create 任务 A、再 `task start` 任务 B（B 不是本会话 create 的）时，边界仍是 A 的 create，A 的步骤会带进 B 的图（Round 2 已记，父代理指定的边界如此，未作为 finding）。
- `readTriggeredSteps` / `readCurrentStep` 对 bash heredoc 或 echo 里含 `specrune context --mode phase --step N.N` / `specrune task create` 文本仍会误判（与旧 `readCurrentStep` 同源，R5-1 只过滤了工具名）；本轮未在真实事件里复现，未作为 finding。
- 每轮 `ensure` 读两次 `readSession`（图结构 + 当前步骤），两次读之间若有新事件，图与高亮可能来自不同快照，下一轮通知会纠正（Round 3 已记）。
- `design.md` 第五节仍写 `y=120`，实现为 80（R1-8 已记录，按旧图对齐；文档未改，留给主会话决定）。

## Verdict

**Round 4 — Verdict: green**（主会话确认，2026-12-01）。R3-1 已 verified（共享 `taskBoundary`，激活窗口高亮 1.4）；R1-1~R1-9、R2-1~R2-3 全部 verified；无新 blocker/major；R4-1 为 minor deferred。真机渲染待宿主重启加载新 lib 后验证。

## 真机验证 — 2026-12-01 16:46 重启后

宿主重启（PID 69250，16:46:14），`specrune-task 服务已注册`。画布（工作流 tab → 工作流中心 → 当前任务图「派生图实时跟随进度与步骤库预设映射」）：

1. **只画已触发步骤**：当前会话 create/start 后没有 `--step` 调用，图只显示 **2.1 实现** 一个步骤节点（phase 回退），不是 14 步全画——符合验收 1 与需求「不预绘」。
2. **中文名 + 图标/颜色**：步骤节点显示「实现」（绿色 + 图标），右侧属性面板显示预设文案「按计划动手改 / 按上游的计划实现。改完自己跑一遍验证命令并把结果贴出来。」——14 步映射生效。
3. **资源读写边**：资源节点「任务 PRD」「设计文档」「实施计划」「审查报告」（中文名 + 文件），与「实现」之间有虚线连接（1.1 写 / 2.1 读的边按已触发步骤生成）。
4. **布局**：步骤一列（左）、资源一列（右），与旧图一致；1.0 不再在左下角。
5. **步骤库新增预设**：左侧「常用步骤 14」可见 侦察/实现/审查/修复/汇总 + 创建任务/调研/配置上下文/激活任务/完成标准/回滚/调试复盘/更新规范/提交——9 个新预设全部出现。

待验证：触发 `--step 2.2` 后下一轮 assemble，图上应实时增加「审查」节点（已在本轮执行命令，等下一轮）。

## 真机验证补充 — 2026-12-01 18:16 重启后

宿主重启（PID 74840，18:16:04）。画布（工作流 tab）显示：

- 触发集合 `['2.2']`（会话里本任务边界后的唯一 `--step` 调用）→ 图上只出现 **「审查」** 节点（2.2，amber 色 + 图标），不是 14 步全画，也不是之前的「实现」（2.1 phase 回退）。
- **实时增长生效**：重启前实例是 phase 回退的 2.1（实现），触发 `--step 2.2` 后重启第一轮 ensure 读到触发集合，图更新为 2.2（审查）——符合「对话进行到哪画到哪」。
- 资源节点：任务 PRD / 设计文档 / 实施计划 / 审查报告（中文名）；「审查」与「审查报告」有黄色连线（2.2 写 review 的边），其余资源无连线（2.2 不读它们）——只连已触发的读写边。
- 布局：步骤一列（左）、资源一列（右），与旧图一致；1.0 不在左下角。
- 步骤库「常用步骤 14」：侦察/实现/审查/修复/汇总 + 创建任务/调研/配置上下文/激活任务/完成标准/回滚/调试复盘/更新规范/提交，9 个新增全部出现。

结论：验收 1-5 真机全部通过；此前「重启前图不更新」是实例已缓存 phase 回退图、重启后重建即恢复，不是逻辑缺陷。
