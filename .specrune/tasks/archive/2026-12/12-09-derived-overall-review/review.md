# Review ledger — 派生图与实例视图整体复核

## Findings

### F1 · major · .specrune/spec/plugins/workflow-lite-bridge.md:167-170
Evidence: 规范仍写「旧格式（无 `version`，`stale`）投影先尝试用**当前会话**重算」与「当前格式（`PROJECTION_VERSION`=3）不重算；`version < 3` 一律 stale 重算」。实现已在本轮改掉这两处：① `src/host/rpc/run.ts:463` 与 `src/host/rpc/graph.ts:186` 都是 `projection.session ?? session`（优先投影记录的 owner 会话，正是 `427ed29`/`f70a0b2` 修的东西）；② `src/host/projections.ts:32` 是 `PROJECTION_VERSION = 4`，`:123` 的判据是 `version !== PROJECTION_VERSION || signals !== SIGNALS_REV`。真实数据即可证伪：`~/.dsh/workflow-lite/projections` 里有 **2 份 `version: 4` 且没有 `signals`** 的投影——按规范字面「当前格式不重算」会被信任，按实现是 stale 重算。prd Requirement 4 要求规范与实现一致；`1594e770`（12-07 23:24，晚于 `427ed29` 12:08 与 `fda3e57` 12:00）改过这份规范的状态表，却没改这段。**这是复发**：同一句在归档任务 `12-07-projection-version-3` 的 F1 里被指出并修过一次（「新格式（version: 2）」→「当前格式（PROJECTION_VERSION=3）」），本轮把常量升到 4 又没同步。另：状态表 L256/L271 的「四个调用点」现在实际是 8 个 `resolveSteps` 调用点。
- R1 open: 主会话用 `specrune-update-spec` 把该段改成「优先用投影记录的 owner 会话重算；版本判据 = `version !== PROJECTION_VERSION || signals !== SIGNALS_REV`」，并把「四个调用点」改成实际数量。check 代理不改规范。
- R2 verified: 三条断言逐句对上——L170「`projection.session ?? 打开图的会话`」= `run.ts:463` / `graph.ts:186`；L172「`version !== PROJECTION_VERSION || signals !== SIGNALS_REV`」= `projections.ts:126`；L167「`stale` 投影先重算（`readTriggeredSteps` + `requireScoped`，认不出返回空）」= 两处调用的 `skipChildren + requireScoped`。调用点数量改成了「实测 7 处」，但 `resolveSteps` 实际 8 处（7 是 `deriveDocument` 的）→ F8。同一段「重算为空才退回…」仍未描述非空时的并集 → F7。

### F2 · minor · src/host/rpc/graph.ts:230-234
Evidence: `graph/load` 现在返回 `derived_shape` warning，但全仓没有消费者读它：`grep -rn "warnings" src/client` 只命中 `ui/chrome/Issues.tsx` 的同名局部变量；`useWorkflow.ts:252/358/473/644`、`useVersions.ts:267` 读的都是 `document`/`problems`/`hash`。所以「顺序不单调」这类违例在生产里不会出现在任何面板（孤立节点还会被客户端自己的 `validateDocument` 报成 `stray_entry` hint）。同一条件在 host 是 `level: 'warning'`、在 `validateDocument` 是 `hint`，两处级别也不一致。
- R1 deferred: 规范只要求「违例出 `derived_shape` warn」，warn 已按约定输出；接不接到检查面板是产品取舍，不在本任务验收标准内。建议后续任务接入时顺手对齐级别。
- R2 verified: 级别已改 `hint`（`graph.ts:229-235`），与 `validateDocument` 的 `stray_entry` 一致；`types.ts:721` 本来就把它列在「提示」组，现在两处对齐。「客户端不展示 warnings」已如实写进 spec（L264，含「真正起作用的是测试里的不变量断言」）。无消费端这一半按 R1 的 defer **接受**——它是规范里明说的已知现状，不是偷偷漏掉。

### F3 · nit · src/host/deriveGraph.ts:241
Evidence: `export interface StepSeed` 全仓零引用（`grep -rn StepSeed src tests` 只命中定义本身），是 `60e50a3` 收敛时留下的死类型。
- R1 open: 删掉（机械改动）。
- R2 verified: `StepSeed` 已删，`grep -rn StepSeed src tests` 无命中。

### F4 · minor · src/host/projections.ts:27-42
Evidence: 两个版本号的注释责任重叠：`PROJECTION_VERSION` 的注释把「3 修了归档任务的文件类步骤信号」「4 bash 重定向按 `cd` 前缀解析」记成格式版本的原因，而 `SIGNALS_REV` 的注释说「改了『哪一步做过』的判定就 +1」。运行时两者是同一个判据（`:123` 用 `||` 并联），行为无差异，但「该升哪个」在文档上矛盾——下次改识别逻辑的人按 `PROJECTION_VERSION` 的注释升版本，`SIGNALS_REV` 就永远停在 1，而这正是本轮「修了看不到变化」的根因类型。
- R1 open: 把 `PROJECTION_VERSION` 的注释限定为「格式（字段形状 / 时间语义）」，历史里那两条信号改动移到 `SIGNALS_REV` 的历史下；代码行为不动。
- R2 verified: 注释已改成「投影**文件格式**版本：只在字段/结构变化时 +1」并显式写「判定逻辑变化**不**升这个号，升 `SIGNALS_REV`」；与 spec 新增的「两个版本号」一节（L266-274）规则一致，**不冲突**。遗留：注释历史只剩「2 起 `steps` 带 `at`」，常量却是 4（3/4 是历史上按识别逻辑升的），见 F9。

### F5 · nit · tests/host/deriveGraph.spec.ts:716
Evidence: 注释写「`2.4 回滚` 的前置是 `2.3 修复`：没有它就不画（见 `STEP_PREREQ`）」，但 `STEP_PREREQ` 不存在（全仓无此标识符；实际机制是 `STEP_SUBSTITUTE`，且 2.3 不在时 2.4 挂到 2.2 的 fail 分支，并不是「不画」）。
- R1 open: 改成 `STEP_SUBSTITUTE` 并写清「2.3 不在时挂 2.2 的 fail」。
- R2 verified: 注释已改成「2.4 的正常入边是 2.3 的 fail 分支；这里放上 2.3 才走那条边（见 `STEP_BRANCHES`）」，与 `STEP_BRANCHES` / `STEP_SUBSTITUTE` 的实现一致。

### F6 · minor · .specrune/tasks/archive/2026-12/12-06-derived-settings-and-plan/review.md:34
Evidence: prd AC 4 要求「已归档任务里的 finding 都有终态」。其余 7 个归档任务的 `review.md` 用 ledger 格式、finding 的最后一个事件都是 `verified`/`deferred`（或由「归档前收尾」fix record 覆盖）；只有 12-06 的 8 条 finding 至今是 `Status: open`（L34/39/44/49/54/58/62/67），闭环证据在另一节「Fix record — 主会话（R1-1 ~ R1-5 / R1-8）」+「Round 4 — Verdict: green」，没有回写到 finding 上。实质已修，字面上没有终态。
- R1 deferred: 归档文件 append-only，且 Fix record + Round 4 green 已覆盖；不改历史。以后归档时把 status 写回 finding。
- R2: 仍 deferred（归档文件 append-only，本轮未动，闭环证据不变）。

### F7 · minor · .specrune/spec/plugins/workflow-lite-bridge.md:168-169
Evidence: 「重算为空才退回『图 ∪ 投影 `steps`』（图里有的都画），`via`/`inferred`/`at` 以投影 `steps` 为准」只描述了重算为空那条路。重算非空时 `resolveSteps` 走的是 `unionSteps(投影 steps, 重算)`（`deriveGraph.ts:267`），且 `unionSteps` 的 `{ ...map.get(step.id), ...step }`（`:236`）让**重算字段优先**——与「以投影 `steps` 为准」相反。按 ① 字面实现会复现 `7591d97` 的「有重算就丢投影」。同一文件 L260「合并永远 `union(投影, 重算, 产物证据)`」、L285「合并步骤永远并集，绝不允许替换」已把正确规则写成硬纪律，所以这是 ① 描述不完整，不是规范自相矛盾。
- R2 deferred: 句面为真（确实只在为空时走 `mergeSteps`），且并集规则在同文件两处已写明；建议下次 spec pass 补一句「重算非空时与投影 `steps` 取并集，重算字段优先」。
- R3 verified: 核心语义已与实现一致——L169「拿到重算结果就与投影取并集（`union(投影, 重算)`）」= `resolveSteps` 的 `unionSteps(projection.steps, fresh)`（`deriveGraph.ts:267`）；L170「重算为空才只用『图 ∪ 投影 `steps`』」= `mergeSteps`（`:265`）。残留两处精度（`inferred` 不真优先、定义外 id 被过滤）→ F10。

### F8 · nit · .specrune/spec/plugins/workflow-lite-bridge.md:259
Evidence: 「全部调用点（看图加载 / 实例恢复 / 跟随缓存 / 派发计划 + 各处的 phase 兜底，实测 7 处）」——`resolveSteps` 实际 **8** 个调用点（`specruneTask.ts:259/302`、`rpc/graph.ts:139/197/215`、`rpc/plan.ts:43`、`rpc/run.ts:358/473`）；7 是 `deriveDocument` 的调用点数。数字是说明性的，不影响「唯一入口」这个结论。
- R2 deferred: 改一个数字即可，不阻塞。
- R3 verified: 自己数过——`resolveSteps` **8** 处（`specruneTask.ts:259/302`、`rpc/graph.ts:139/197/215`、`rpc/plan.ts:43`、`rpc/run.ts:358/473`）、`deriveDocument` **7** 处（`specruneTask.ts:267/325`、`rpc/graph.ts:195/213`、`rpc/plan.ts:41`、`rpc/run.ts:365/480`），与 spec L259 一致。

### F9 · nit · .specrune/spec/plugins/workflow-lite-bridge.md:270 / src/host/projections.ts:27-35
Evidence: ① 「两个版本号」表里「旧文件按旧格式解析 → `stale`」与实现不符：`readProjectionAt` 不做版本化解析，只校验最小形状，版本不符时**保留 `document`/`steps` 并标 `stale`**（`projections.ts:121-127`），不存在「按旧格式解析」。② `PROJECTION_VERSION` 注释现在只解释「2 起 `steps` 带 `at`」，常量却是 **4**；3/4 是历史上把识别逻辑变化记到了格式版本上，注释没交代，读者会问「3、4 哪来的」。
- R2 deferred: 都是一句话的措辞/历史补充；「格式 vs 识别逻辑」的规则本身已一致，不阻塞。
- R3 verified: ① 「旧文件仍按可用字段读回，但标 `stale` → 触发重算」与 `readProjectionAt` 一致——只校验最小形状，版本/信号不符时返回 `{ ...parsed, stale: true }`（`projections.ts:116-128`），内容保留、三个消费方按 `stale` 重算。② 历史说明与提交对得上：v3 是归档文件信号（`12-07-projection-version-3`）、v4 是 cd 前缀（`fda3e57`）、`SIGNALS_REV` 由 `60e50a3` 引入。
### F10 · minor · .specrune/spec/plugins/workflow-lite-bridge.md:169-170
Evidence: ① 「重算的 `via`/`inferred`/`at` 优先」对 `inferred` **不成立**：`unionSteps` 是 `{ ...投影, ...重算 }` 的 spread（`deriveGraph.ts:236`），重算没带 `inferred` 键时投影的 `inferred: true` 会留下。实测 `unionSteps([{id:'2.4',via:'main',inferred:true,at:111}], [{id:'2.4',via:'main',at:222}])` → `{"id":"2.4","via":"main","inferred":true,"at":222}`。可达序列：投影先按回滚命令标了 2.4「（可能回滚）」→ 之后用户显式 `--step 2.4` 重算（不带 `inferred`）→ 卡片仍是「（可能回滚）」，且会随投影写回一直留着（1.5 同理）。② 「两条路都不丢投影已有的步骤」对**定义外的历史 id** 不成立：重算路径 `shownSteps(defs, …)` 只留 `defs` 里的 id（实测：投影 `1.0,9.9` + 重算 `2.1` → `1.0,2.1`，`9.9` 丢），空重算路径 `mergeSteps` 保留（→ `1.0,9.9`）；代码注释也只承诺「没重算」时保留定义外 id（`deriveGraph.ts:264`）。
- R3 deferred: ① 只影响卡片上的「（推断）/（可能回滚）」后缀，② 只在 workflow.md 换过版本、投影留有旧 id 时出现；步骤集合 / 连线 / 状态都不受影响。修法二选一：改 spec 措辞（「重算带了该字段就以重算为准」「定义外的 id 只在没重算时保留」），或让 `unionSteps` 在重算不带 `inferred` 时清掉它（代码改动需要新的一轮验证，本轮已是第 3 轮 cap）。建议记为后续小任务。


## Rounds

### Round 0 — 2026-12-09（主会话自查）

Diff: `e27c204..d8b577e`（16 commit / 18 文件）
Reviewer: 主会话
Candidate: 待定
Notes:

- `tsc --noEmit` 0
- `biome check src/ tests/` 0 error（168 warning，与基线同量）
- `pnpm test` 1185 passed / 3 failed（= 基线 watchKit 1 + listView 2）
- `pnpm build` 0
- 工作区干净（fork 与 SpecRune 都无未提交改动）

已归档任务的 finding 终态（各自 review.md 里都是 green）：
- `12-06-derived-settings-and-plan`（设置持久化、派发计划）
- `12-07-derived-branch-edges`（分支边语义、资源终态、stale 重算）
- `12-07-archived-task-file-signals`（归档文件信号按目录名）
- `12-07-projection-version-3`（版本 3）
- `12-07-bash-cd-redirect-signals`（cd 前缀）
- `12-07-graph-load-owner-session`（owner 会话）
- `12-07-resolve-steps-single-source`（resolveSteps 收口）
- `12-09-run-draft-bleed-and-last-mark`（最后执行、草稿串台）

### Round 1 — 2026-12-09（独立核查）

Diff: `e27c204..d8b577e`（16 commit / 18 文件，`git diff --stat` 与提交列表逐条对上）
Reviewer: overall-check-1（specrune-check，独立核查，未信主会话自报）
Candidate: red
Verdict: —（留给主会话）
New: F1, F2, F3, F4, F5, F6
Verified: 无（Round 0 没有 finding，本轮是首次核查）
Edits: 只写本 ledger；代码、规范、任务工件、模板都未改

**范围核对**：`git log e27c204..d8b577e` 16 条与 prd 表一致；`git diff --stat` 18 文件
（src 11 / tests 7）。fork 工作区干净（`git status --porcelain` 0 行），HEAD `d8b577e`。

**必查项 1 · 整体一致性（逐条判断）**

- `resolveSteps` 的「并集」与「按 defs 排序」**不冲突**：并集只决定**集合**（`unionSteps` 用 Map，
  与顺序无关），顺序随后由 `shownSteps(defs, …)` 或 `withArtifactEvidence` 统一按 `defs` 给。
- 「尊重投影已有顺序」与「按定义排序」的边界**自洽且已写明**：只在「没有重算且没有要补的产物
  证据」时原样返回（`withArtifactEvidence` 的 `extra.length === 0` 早返回）；一旦补了步骤就整份按
  `defs` 重排（`deriveGraph.ts:331-341`）。用 56 份真实投影 + 16383 个步骤子集验证，顺序异常 0。
- `SIGNALS_REV` / `PROJECTION_VERSION` 不会被**误用出行为差异**（`:123` 用 `||` 并联，两者任一不符
  都是 stale），但注释责任重叠 → F4。
- `assertGraphShape` 与 `validateDocument`：孤立节点**重复**（`derived_shape` warning vs
  `stray_entry` hint，级别不一致），顺序检查在 `validateDocument` 里没有对应项；两者不矛盾（都非阻塞），
  但 `derived_shape` 没有任何消费端 → F2。
- `STEP_BRANCHES` / `STEP_SUBSTITUTE` / 补链**不打架**：穷举 14 步的全部 16383 个非空子集，
  `mixed_conditional_edges` 0、重复前驱 0、孤立步骤 0、顺序异常 0（`branch_not_exhaustive` 4416 个，
  是 hint 且属预期）。三条护栏（分支目标都不在时回落相邻链、2.4 已有入边就不加替代边、
  补链给分支步骤补边时带互补条件）互相覆盖，没有留下混合边。

**必查项 2 · 遗漏的入口**

- 算 steps：`deriveDocument` 的 7 个调用点（`specruneTask.ts:267/325`、`rpc/graph.ts:195/213`、
  `rpc/plan.ts:41`、`rpc/run.ts:365/480`）**全部**经 `resolveSteps`；`shownSteps` / `mergeSteps` /
  `unionSteps` / `withArtifactEvidence` / `artifactEvidence` 在 `resolveSteps` 之外**零调用**。
  `readTriggeredSteps` 的 3 个调用点（`specruneTask.ts:299`、`rpc/graph.ts:189/210`、`rpc/run.ts:466`）
  都把结果喂给 `resolveSteps`。`rpc/follow.ts:68` 只用当前 `--step` 拼「继续」文案，不参与步骤集合。
- 状态推断：`runCursor` 只有 `shared/runCursor.ts` 一份实现，6 个调用点（`runs/runProgress.ts:241`、
  `runs/runEdits.ts:170/397`、`runs/prompts.ts:160`、`RunView.tsx:295`、`RunDetail.tsx:62`）
  都调它，没有第二份「最后执行 / 下一步」的实现。
- 草稿读写：实例草稿只有 `useRuns.ts`（`readDraft`/`writeDraft`/`draftTarget`/`writeDraftFor`）；
  另一个按实例存本地的 `useRunGraph.ts`（`workflow-lite.run-graph.<id>`）在换 id 时
  `current = base?.id === id ? base : null` → `doc` 为 null、写 effect 直接早返回，且 `pagehide`
  flush 用的是旧闭包的旧 id，**不串实例**；`usePlacedSnapshot` 用 `id:planId` 作键，也不串。

**必查项 3 · 6 类关键修复的变异（7 个变异；/tmp 副本，fork 未动；副本已校验与原文件同 sha）**

| 变异 | 结果 |
|---|---|
| `underTasks` 恒 false | 红：`fileStepOf > 归档任务…按目录名兜底` 1 条 |
| `effectiveCwd` 直接 `return base` | 红：`effectiveCwd：bash 的 cd 前缀` + `collectStepSignals：bash cd 前缀的重定向` 2 条 |
| `graph/load` 用 `session`（去掉 `projection.session ??`） | 红：`graph/load：…用 owner 重算（补回 1.1）` 1 条 |
| `restoreDerived` 同上 | 红：`run/list 恢复：…用 owner 重算（补回 1.1）` 1 条 |
| `resolveSteps` 不做并集（`union = fresh`） | 红：`deriveGraph.spec` 并集用例 + `graphDerived.spec` run/list 并集用例 2 条 |
| `last` 不取链尾（`tails = [...sameTime]`） | 红：`runCursor` 同一次调用多步 2 条 |
| effect 改回裸 `writeDraft(id, draft, note)` | 红：`useRun 的草稿 effect 必须走 writeDraftFor` 1 条 |

**必查项 4 · 真实数据**

- `~/.dsh/workflow-lite/projections` 共 **56** 份（prd 写 54，是后来新增的两份任务），56 份都有
  `task` 且能读到 `workflow.md` 定义（跳过 0 份）。逐份 `resolveSteps` → `deriveDocument` →
  `validateDocument`：顺序不单调 **0**、孤立步骤 **0**、`mixed_conditional_edges` **0**、
  重复前驱 **0**、步骤退化成单步 **0**、`resolveSteps` 与图双向不一致 **0**。
  分布：`version` 2×31 / 3×1 / 4×4（其中 2 份没有 `signals`）/ 无版本×20。
- `12-04-omlx-steer-085-core`（8 步，全部同一时刻、phase finish）：`followPatch` →
  `DerivedRuns.apply` → `runCursor.last` = **只有 `3.4`**；`next` 为空。与「每张卡都挂最后执行」的
  修复一致。
- 不变量测试 `tests/host/derivedInvariants.spec.ts` 在本机**真跑**（不是 skip），通过。

**必查项 5 · 规范同步**

状态表 6 条全部 DONE 且逐条与实现对得上（单一函数 / 并集 / 顺序由定义 / 信号版本 / 不变量测试 /
图完整性自检）。过时表述见 F1（owner 会话、版本号、调用点数量）。

**必查项 6 · 回归（在 fork 上跑，未改工作区）**

- `npx vitest run`：**1185 passed / 3 failed**，3 条与基线一致且与本轮无关——
  `tests/host/watchKit.spec.ts > poll 自适应节奏…`、`tests/client/listView.spec.ts` 两条
  （记忆页分组计数、工作流页分桶）；这两个文件都不在本轮 18 个文件里。
- `npx tsc --noEmit`：**0**。
- `npx biome check src/ tests/`：**0 error / 168 warning**（与 Round 0 同量）。
- `npx tsdown`（副本里跑，fork 的 `lib/` 是 gitignored）：**build 0**。
- `specrune specs --check`：**真错误 5**（其中断言判假 0）、文档示例 90，与基线一致。

**结论**

本轮 8 类修复彼此一致、没有遗漏的入口、每个修复都有能抓住回归的测试，真实数据与全量回归都干净。
唯一的 major 是 F1（规范仍描述修复前的会话选择与版本号，prd Requirement 4 未满足）；
F2~F6 是局部问题。按「无新 major」的判据，本轮 **Candidate: red**，等 F1（及机械项 F3/F4/F5）修完
再开新一轮核查。

## Fix pass（F1–F5）

- **F1（major，已修）**：bridge spec 的「重启后按投影恢复」① 改为
  「`stale` 投影先重算（`readTriggeredSteps` + `requireScoped`）→ **用 `projection.session ?? 打开图的会话`**」，
  并写清 `stale = version !== PROJECTION_VERSION || signals !== SIGNALS_REV`；
  「四个调用点」改为「全部调用点（看图加载 / 实例恢复 / 跟随缓存 / 派发计划 + 各处 phase 兜底，实测 7 处）」。
  **这是复发**（`12-07-projection-version-3` 的 F1 修过同一句，升到 4 又没同步）——已把两个版本号的分工单列一节。
- **F2（minor，deferred + 部分修）**：`derived_shape` 的级别从 `warning` 改成 `hint`（与 `stray_entry` 一致）。
  客户端不展示 `warnings` 这点**如实写进 spec**（「生产路径的这段输出暂时无人消费，真正起作用的是测试里的
  不变量断言」），没有假装接上了 UI。
- **F3（nit，已修）**：删零引用的 `StepSeed` 接口。
- **F4（minor，已修）**：`PROJECTION_VERSION` 注释只讲**格式**；新增 spec 一节「两个版本号（别升错）」
  说明「改识别逻辑只升 `SIGNALS_REV`」。
- **F5（nit，已修）**：测试注释引用的 `STEP_PREREQ` 已不存在，改为 `STEP_BRANCHES`。
- **F6（minor，deferred）**：归档任务 `12-06-derived-settings-and-plan` 的 8 条 finding 是 `open`
  （闭环记在另一节 Fix record + Round 4 green）。归档目录 append-only，不改历史记录。

**门禁**：全量 1185/3（基线）、tsc 0、biome 0 error、build 0、`specs --check` 真错误 5。
fork `f2dc7ff`（本轮 17 个提交）。

## Rounds（续）

### Round 2 — 2026-12-09（独立核查，fresh）

Diff: fork `e27c204..f2dc7ff`（17 commit / 18 文件）+ SpecRune `14b6d6d8`（规范）；`658e12f7` 只是把任务工件入库
Reviewer: overall-check-1（specrune-check，未信主会话自报）
Candidate: green
Verdict: —（留给主会话）
New: F7, F8, F9
Verified: F1, F2, F3, F4, F5（F6 保持 deferred）
Edits: 只写本 ledger；代码、规范、任务工件、模板都未改

**F1 逐句核对（本轮重点）**

| spec 句子（修后） | 实现 | 结论 |
|---|---|---|
| L167「`stale` 投影先重算一次（`readTriggeredSteps` + `requireScoped`，认不出任务就返回空）」 | `graph.ts:187-193` / `run.ts:464-471`：`projection.stale === true` + `skipChildren` + `requireScoped` | 一致 |
| L170「重算必须用投影记录的 owner 会话（`projection.session ?? 打开图的会话`）」 | `graph.ts:186` / `run.ts:463` 同式 | 一致 |
| L172「`stale` 的判据是 `version !== PROJECTION_VERSION \|\| signals !== SIGNALS_REV`」 | `projections.ts:126` 逐字符相同 | 一致 |
| L168「重算为空才退回『图 ∪ 投影 `steps`』…`via`/`inferred`/`at` 以投影 `steps` 为准」 | 空 → `mergeSteps`（对）；非空 → `unionSteps(投影, 重算)` 且重算字段优先（没写、且与「以投影为准」相反） | **不完整 → F7** |
| L259「全部调用点…实测 7 处」 | `resolveSteps` 8 处；7 是 `deriveDocument` 的调用点数 | **数字 → F8** |

**「两个版本号」一节 vs `projections.ts` 注释**

- 规则**不冲突**：spec（L266-274）与代码注释（`projections.ts:27-46`）都是「格式变升 `PROJECTION_VERSION`、
  识别逻辑变升 `SIGNALS_REV`、两者独立」，判据式也一致。
- 残留两处措辞/历史：表里「旧文件按旧格式解析」与实现（只标 `stale`、`document`/`steps` 照用）不符；
  `PROJECTION_VERSION` 注释历史只剩「2 起 `steps` 带 `at`」而常量是 4（3/4 是历史上按识别逻辑升的）→ F9。

**F2 的 defer 判断：可接受**

- 级别已从 `warning` 改成 `hint`，与 `validateDocument` 的 `stray_entry` 对齐（`types.ts:721` 本来就在「提示」组）；
- 「客户端只读 `document`/`problems`/`hash`、不展示 `warnings`」已**如实**写进 spec（L264），并点明真正起作用的是
  不变量测试——没有假装接上 UI；
- 它不在 prd 的任何验收标准里，接 UI 是产品取舍。结论：defer 合理，F2 记 verified（级别修了 + 现状如实记录）。

**回归（当前树，fork 未改）**

- `npx vitest run`：**1185 passed / 3 failed**，与基线一致（watchKit 1 + listView 2，两文件都不在本轮改动里）。
- `npx tsc --noEmit`：**0**；`npx biome check src/ tests/`：**0 error / 168 warning / 1 info**。
- `npx tsdown`（/tmp 副本）：**build 0**。
- `specrune specs --check`：**真错误 5**（断言判假 0）、文档示例 90，与基线相同——规范新增内容没有引入新的
  path-ref / 断言错误。
- `tests/host/derivedInvariants.spec.ts`：**真跑**（不是 skip）通过，56 份真实投影的不变量仍然成立。

**变异复跑（新树上确认测试还抓得住）**

- `graph/load` 改回 `const source = session` → 红 1 条（`graph/load：…用 owner 重算（补回 1.1）`）。
- `resolveSteps` 改回 `union = fresh` → 红 1 条（`重算只认出 1 步时与投影取并集`）。
- 其余 4 类变异涉及的文件（`stepSignals.ts` / `run.ts` / `runCursor.ts` / `useRuns.ts`）在 `f2dc7ff` 里**没改**，
  R1 的变异结论继续有效。

**新 finding 面**

`f2dc7ff` 只动 4 个文件：删零引用类型、两处注释、一处 `level`。没有行为变化；`derived_shape` 既无测试断言
也无消费端，改级别不影响任何判据。规范改动是 `14b6d6d8`，新增内容与实现逐句核对见上。

**结论**

F1 的三条实质断言（owner 会话、stale 判据、重算入口）已与实现逐句一致；F2–F5 都已落地；F6 维持 deferred。
新增的 F7（spec ① 的并集描述不完整）、F8（调用点数字）、F9（版本号措辞/历史）都是**文档润色**，
同文件 L260/L285 已把并集写成硬纪律，不构成实现与契约的冲突。无新 blocker/major，所有 finding 终态 →
**Candidate: green**。

## Fix pass 2（F7–F9）

核查 Round 2 是 green，但指出三处 spec 表述不准确。**F7 是「与实现相反」**——这正是这半个月反复出问题的
根源（spec 说 A、代码做 B），不 defer：

- **F7**：原句「重算为空才退回『图 ∪ 投影 steps』…`via`/`inferred`/`at` 以投影 `steps` 为准」
  与实现相反。改为「**拿到重算结果就与投影取并集**（`union(投影, 重算)`，重算的
  `via`/`inferred`/`at` **优先**——它带事件时间，投影可能是旧的）；重算为空才只用「图 ∪ 投影 steps」。
  两条路都不丢投影已有的步骤。」
- **F8**：调用点数字 `7` → 「`resolveSteps` 实测 8 处；`deriveDocument` 7 处」（7 是 `deriveDocument` 的调用点数）。
- **F9**：① 版本表「旧文件按旧格式解析」→「旧文件仍按可用字段读回，但标 `stale` → 触发重算」；
  ② 补历史说明：`PROJECTION_VERSION` 现在是 4，但 3、4 是历史上按「识别逻辑变了」升的，
  `SIGNALS_REV` 引入后识别逻辑一律走它。

**门禁**：`specs --check` 真错误 5（未变）。这一轮改了 spec，按 skill 规则**需要新一轮核查**才能 green。

## Rounds（续 2）

### Round 3 — 2026-12-09（独立核查，fresh；第 3 轮 cap）

Diff: SpecRune `d6641ea3`（bridge spec 的 F7/F8/F9）；fork **未变**（HEAD `f2dc7ff`、`git status --porcelain` 0 行）
Reviewer: overall-check-1（specrune-check，未信主会话自报）
Candidate: green
Verdict: —（留给主会话）
New: F10
Verified: F7, F8, F9（F1–F6 维持 R2 终态：F1–F5 `verified`、F6 `deferred`）
Edits: 只写本 ledger；代码、规范、任务工件、模板都未改

**F7 逐句核对（本轮重点）**

| spec 句子（`d6641ea3` 后） | 实现 | 结论 |
|---|---|---|
| L169「拿到重算结果就与投影取并集（`union(投影, 重算)`）」 | `resolveSteps` 的 `unionSteps(projection.steps ?? [], fresh)`（`deriveGraph.ts:267`） | 一致 |
| L169「重算的 `via` / `at` 优先」 | `unionSteps` 的 `{ ...投影, ...重算 }`（`:236`）：`via` 必在、`at` 有则覆盖（实测 `at:111` → `at:222`） | 一致 |
| L169「重算的 `inferred` 优先」 | 重算没带 `inferred` 键时，投影的 `inferred: true` **留下**（实测 `{"id":"2.4","via":"main","inferred":true,"at":222}`） | **不成立 → F10①** |
| L170「重算为空才只用『图 ∪ 投影 `steps`』」 | `mergeSteps(projection.document, projection.steps)`（`:265`） | 一致 |
| L170「两条路都不丢投影已有的步骤」 | 空路径保留定义外 id（实测 `1.0,9.9`）；重算路径被 `shownSteps(defs, …)` 过滤（实测 `1.0,9.9` + 重算 `2.1` → `1.0,2.1`） | **过强 → F10②** |

结论：F7 要修的**核心**（并集、`at`/`via` 以重算为准、空重算才退回图∪投影）已逐句对上；剩下两处是同一句的精度问题，
不影响步骤集合 / 连线 / 状态，记 F10。

**F8：数字自己数过，对**

- `resolveSteps` **8** 处：`specruneTask.ts:259/302`、`rpc/graph.ts:139/197/215`、`rpc/plan.ts:43`、`rpc/run.ts:358/473`。
- `deriveDocument` **7** 处：`specruneTask.ts:267/325`、`rpc/graph.ts:195/213`、`rpc/plan.ts:41`、`rpc/run.ts:365/480`。
- 与 spec L260「`resolveSteps` 实测 8 处；`deriveDocument` 7 处」一致。

**F9：两处措辞都准确**

- ① `readProjectionAt` 只校验最小形状（document.nodes/edges、cursor、steps），版本或 `signals` 不符时返回
  `{ ...parsed, stale: true }`（`projections.ts:116-128`）——内容保留，所以「仍按可用字段读回，但标 `stale`」
  是准确的；「触发重算」也对：`graph/load`、`restoreDerived`、`ensureDerived` 三处都按 `stale` 重算。
- ② 历史说明与提交对得上：v3 = 归档任务文件类信号（`12-07-projection-version-3`）、v4 = bash `cd` 前缀
  （`fda3e57`）、`SIGNALS_REV` 由 `60e50a3` 引入。

**F1–F6：维持原终态**

fork 未变（HEAD `f2dc7ff`、工作区干净），`d6641ea3` 只改了并集句、调用点数、版本表与历史注（该文件 +8 / −4）——F1 的三条断言（L167 / L171 / L173）与 F2 的 spec 说明（L265）都**原样未动**，所以 F1–F5 维持
`verified`、F6 维持 `deferred`。

**回归**

- fork 未变（无代码改动）：全量 `npx vitest run` **1185 passed / 3 failed**（= 基线 watchKit 1 + listView 2）；
  `npx tsc --noEmit` **0**；`npx biome check src/ tests/` **0 error / 168 warning / 1 info**。
  `build` 在 Round 2 对同一棵树（`f2dc7ff`）是 0，本轮没有代码改动，不需要重跑。
- SpecRune 侧：`specrune specs --check` **真错误 5**（断言判假 0）、文档示例 90，与基线完全相同——
  新增的并集句、调用点数字、版本号历史注都没有引入新的 path-ref / 断言错误。

**结论**

F7/F8/F9 都按报告修好，F1–F6 维持终态；新增 F10 是同一句的两处精度问题（`inferred` 标记、定义外 id），
minor 且不影响任何验收标准，已 defer 并给出两种修法。无新 blocker/major、所有 finding 终态 → **Candidate: green**。
第 3 轮 cap 到，无 red 阻塞项。

## Verdict

**Verdict: green**（主会话确认，2026-12-09，第 3 轮 cap）。

### 复核结论

本轮（`e27c204..f2dc7ff`，17 个提交 / 18 个文件）8 类修复**彼此一致、没有遗漏入口、每个修复都有能抓回归的测试**。

**核查代理独立验证的关键数据**：
- 7 个变异全部变红（`underTasks` / `effectiveCwd` / 两处 owner 会话 / `resolveSteps` 并集 / `last` 链尾 / 草稿 effect 接线）；
- 穷举 14 步全部 **16383** 个子集：`mixed_conditional_edges` 0、重复前驱 0、孤立步骤 0、顺序异常 0；
- 56 份真实投影经 `resolveSteps`→`deriveDocument`→`validateDocument`：六类违例全 0；
- `12-04-omlx-steer-085-core`（8 步同一时刻）：`runCursor.last` 只有 `3.4`；
- 入口收口：7 个 `deriveDocument` 调用点、8 个 `resolveSteps` 调用点，`shownSteps`/`mergeSteps`/`unionSteps`/`withArtifactEvidence` 在它之外零调用。

**门禁**：全量 1185/3（基线 watchKit 1 + listView 2）、tsc 0、biome 0 error、build 0、`specs --check` 真错误 5。

### 遗留（不阻塞，已记录）

- **F6**（deferred）：归档任务 `12-06-derived-settings-and-plan` 的 8 条 finding 是 `open`
  （闭环记在 Fix record + Round 4 green）。归档目录 append-only，不改历史记录。
- **F10**（deferred，minor）：spec 的「重算的 `inferred` 优先」只在重算**带** `inferred` 时成立；
  不带时投影的 `inferred: true` 会留下（影响卡片「（推断）/（可能回滚）」后缀，不影响步骤集合/连线/状态）。
  修法二选一：改 spec 措辞为「带 `inferred` 时优先，不带则保留投影的」，或让 `unionSteps` 在重算不带时清掉它。
  **建议**：下次动这块时顺手改措辞（代码行为本身合理——推断标记属于历史证据，重算认不出不代表它不存在）。

### 这一轮暴露的模式（写给以后）

1. **规范比代码慢一拍**：同一句 spec 在 `12-07-projection-version-3` 的 F1 修过，升到 4 又没同步（本轮 F1）。
   改行为的同一提交里就该改 spec。
2. **「接上生产路径」不等于「有用」**：`derived_shape` 接上了 `graph/load`，但客户端不展示 `warnings`
   （F2）。真正守住这条线的是不变量测试——已在 spec 里如实写明。
3. **测试抓不住「接线」**：纯函数测试测不到 effect 是否调了那个函数（`runDraftTarget` 的 F1）。
   源码断言（零依赖）是当前项目条件下的可行替代。
