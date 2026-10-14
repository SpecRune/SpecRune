# 任务工作流契约

## `ValidateWorkflow` 落实面包屑必做步不变量 {#validate-workflow-invariant}

### 背景 {#validate-workflow-background}

父任务 C5 的台账写「`ValidateWorkflow` 补上注释宣称的不变量」。实施时读一手代码，
发现台账描述低估了问题：**注释宣称的不变量根本没有实现**，不是「实现得不完整」。

`internal/trellis/workflow.go` 的 `ValidateWorkflow` 函数注释写着「校验的是上游用测试
钉死的那条不变量：每个 `[required · once]` 步骤都必须在其所属阶段的面包屑块里被
提到——面包屑是唯一的逐轮通道，没提到的必做步骤会被 AI 静默跳过」。函数体里却
**没有任何一行代码**解析 `[required]` 标记或比对步骤与面包屑块。实际只做 4 项结构
检查：`## Phase Index` 存在、有 `[workflow-state:*]` 块、有 `#### 1.0`、块非空。

**注释说谎比没有注释更糟**：它让读者以为这条不变量有人守着，于是新加 `[required]`
步骤时不再考虑逐轮通道能否驱动到它。req:consistency#breadcrumb-routing 把面包屑变成真正的路由层之后，这条不变量
从「锦上添花」变成了「C4 成果的守护」，缺口此时才要紧。

三处与现实不符的描述：

| # | 描述 | 事实 |
|---|---|---|
| D1 | 注释首句「供控制台展示」 | HTTP API 已随 v0.4.0 删除，仓库内无 `console` 代码。唯一调用方是 `ValidateProject` → `specrune task validate` |
| D2 | 注释宣称校验 required 步骤可达性 | 完全未实现 |
| D3 | 台账：「检查 `#### 1.0` 硬编码单模板编号」 | **更正**：两份模板都有 `#### 1.0 Create task`，Phase 1 起点编号一致，不构成 req:consistency#workflow-surface-consistency 那类跨模板冲突。它只是对具体编号的脆弱假设 |

`ValidateWorkflow` / `ValidateProject` 目前**零测试覆盖**。req:consistency#breadcrumb-routing/req:consistency#workflow-surface-consistency 新写的
`workflow_consistency_test.go` 断言的是**模板正文**满足标准，从不调用校验器——
「校验器自己没被校验过」。

**这条不变量的字面表述直接实现会产生假阳性。** 实测两份模板：`#### 1.0 Create task`
标记为 `[required · once]`，但它**结构上不可能**出现在 `planning` 块里——执行它时任务
还不存在，逐轮通道给的是 `no_task` 块（那里才有 `specrune task create`）。任何
「required 步骤必须出现在其阶段块内」的检查都会把 `1.0` 报成缺陷，且对两份模板都报。

这正是「注释里的不变量未经实现检验」的下场：它听起来合理，实际自相矛盾。**注释里的
断言必须先验证再写进代码**——与 req:consistency#workflow-surface-background 那条教训同源。

### 裁决记录 {#validate-workflow-decision}

| # | 决策点 | 选定 | 否决项与代价 |
|---|---|---|---|
| 1 | 这条不变量怎么表述 | **A：每个 `[required]` 步骤必须被某块提到，且该块对应状态与步骤所属阶段一致；建任务步豁免** | B（只管 `required · once`）：字面照抄注释，但 repeatable 步骤同样是必做的，漏检。C（删掉宣称）：零风险零成本，但放弃一条对 req:consistency#breadcrumb-routing 成果真正有价值的守护 |
| 2 | 建任务步怎么豁免 | **按内容豁免**（步骤正文含建任务命令），不按编号 | 按编号豁免（`1.0`）：换模板或重编 Phase 1 编号即失效——req:consistency#workflow-surface-consistency 已证明硬编码编号是缺陷源头 |
| 3 | 阶段↔状态映射怎么表达 | **按步骤编号的首位数字取阶段**，状态集合随模板实际存在的块取交集 | 写死「Phase 1 ↔ planning」全表：tdd 没有 `planning-inline` 等变体时会产生误报 |
| 4 | `#### 1.0` 那项检查 | **保留不动**，在注释里写明它假设的是「Phase 1 起点为 `1.0`」 | 改成「Phase 1 至少有一个步骤」：多改一处解析逻辑，收益仅是让一条当前正确的检查更宽容 |

### 契约 {#validate-workflow-contract}

**R1 不变量的正式表述**

对 `workflow.md` 中每个标记 `[required]`（含 `· once` 与 `· repeatable`）的步骤标题
`#### N.M`：

1. 必须能在**至少一个**面包屑块的正文里找到对该步骤的引用；
2. 该块的状态必须与步骤所属阶段一致——阶段由 `N` 决定，允许的状态集合是该模板
   **实际存在**的块与 `{planning 类, in_progress 类, completed}` 的交集；
3. **建任务步豁免**：正文含建任务命令的步骤（Phase 1 的第一步）不参与检查。理由是
   它执行时任务尚不存在，其逐轮通道是 `no_task` 块。

引用识别必须支持三种写法，缺任一种都会把**已被引用的必做步**报成「无人引用」——
这条检查自己制造假缺陷，而假缺陷会教用户忽略整项检查：

| 写法 | 实例 | 实际出处 |
|---|---|---|
| 单点 `Step 2.1` | `Step 2.2 dispatch the specrune-check agent` | 两份模板的 base 块 |
| **并列 `steps 2.1 and 2.2`** | `do steps 2.1 and 2.2 yourself`（小写） | native 的 `in_progress-inline` 块 |
| 区间 `Steps 2.1-2.3` | `Steps 2.1-2.3, for each requirement` | tdd 的 `in_progress` 块 |

区间要展开成端点之间的每个步骤号，否则 tdd 的 2.2 / 2.3 会被漏掉。跨阶段区间
（`2.1-3.1`）**拒绝插值**——凭空造出没人写过的 `2.2` 等于让 Phase 2 的块替 Phase 3
背书；但两个端点是文本里明写的编号，**按字面计入**，不因跨阶段而丢弃。

**「块状态与阶段是否相符」不在本条里判**——那是调用方按块名过滤的职责
（`stepReferencedInPhase` 先筛块、再问引用）。两件事分层，混在一起会让任一层被改坏
都看不出来。

**R2 豁免按内容而非编号**

豁免判据是**步骤正文含建任务命令**，不是「编号等于 1.0」。req:consistency#workflow-surface-consistency R2 已经重编过一次
Phase 3 编号，按编号豁免等于给同一种错误再开一个口子。

豁免只压掉一条告警，判错方向是**漏报**而非误报，可接受。

**R3 阶段↔状态映射按阶段数字取，不写死全表**

`Step 1.4` 的阶段是 1，允许块 = 模板里存在的块 ∩ `{planning, planning-inline}`；
`Step 2.x` → `{in_progress, in_progress-inline}`；`Step 3.x` → `{completed}`。
模板没有的变体（如 tdd 无 `*-inline`）不进集合，因此不会误报。

**R4 纠正两处注释**

- 「供控制台展示」→ 如实写明唯一消费方是 `specrune task validate`；
- 宣称的未实现不变量 → 按 R1 的表述改写，并写明建任务步为什么豁免。

**R5 校验器自己要有测试**

`ValidateWorkflow` / `ValidateProject` 零覆盖是本节的一半问题。守护要求：

- 现有 4 项检查各至少一条用例；
- **豁免正例**：两份模板的建任务步都不被报出；
- **真实缺陷反例**：把某 `[required]` 步骤的引用从块里删掉，必须被报出；
- **参数化**：同一套断言跑过 native 与 tdd，不复制两份。

只有豁免正例而没有反例的测试是恒真的——删掉整个检查它照样绿。

### 已知边界 {#validate-workflow-known-limits}

**校验的是「引用」不是「语义」。** 一个块写了 `Step 2.1` 却给出错误指令，这条不变量
查不出来。它守护的是「必做步骤在逐轮通道里不可达」这一类结构缺陷，不是指令正确性。

**豁免按内容识别，可能被散文误伤。** 若某个 `[required]` 步骤的正文恰好提到建任务
命令，它会被豁免。方向是漏报，可接受。

**`#### 1.0` 那项检查仍假设 Phase 1 起点是 `1.0`**（D3）。两份模板当前都满足，
故本节不改；模板重编 Phase 1 编号时它会误报，届时按判据 4 处理。

### 非目标 {#validate-workflow-non-goals}

- 不改 `BuildBreadcrumb` / `DeriveWorkflowStatus`——req:task-lifecycle#terminal-state-done-merge / req:consistency#breadcrumb-routing 已钉住。
- 不改 `PhaseIndex()` 输出结构——req:consistency#workflow-surface-consistency 判据 4 已定。
- 不重编号任何模板——req:consistency#workflow-surface-consistency R2 已定「两模板步骤数不同是设计使然」。
- 不给校验器加新的 CLI 选项或输出格式——本节只补检查项与测试。

### 守护机制 {#validate-workflow-guard}

- 同一套 `ValidateWorkflow` 断言**参数化跑过 native 与 tdd 两份模板**（C4 的 D1
  正是只测一份漏掉的）。
- **豁免正例 + 真实缺陷反例成对**。反例必须真删掉引用并断言变红；只有正例则整项检查
  可被删掉而测试仍绿。
- 区间引用（`Steps 2.1-2.3`）的展开须有独立用例——tdd 依赖它，漏了不会在 native 上
  暴露。
- 注释不得再出现「控制台」，也不得宣称任何未实现的检查。

## `task start` 直接捡回 `canceled` 任务并留痕 {#task-start-revives-canceled}

### 背景 {#start-revives-background}

父任务 `10-05-closed-loop-fixes` 的 N10。捡回一个被放弃的任务，此前需要两条命令的
特定组合，而那个组合**没人记得住**。

组合之所以必需，是两处实现各缺一半：

| # | 缺口 | 位置 |
|---|---|---|
| D1 | `recordStartState` 只翻一个状态（`planning`），`canceled` 落不进分支 → **绑了指针但状态仍是 `canceled`** | `internal/trellis/store.go` |
| D2 | `FinishTask` 对 `canceled` 直接报错「已被标为 canceled，不是『做完了』」 | `internal/trellis/store.go` |

于是 `task start` 打在 canceled 任务上会绑上指针却不翻状态，随后 `task finish` 被 D2
挡死——`start` → 干活 → `finish` 这条自然路径被封死。这就是总账记的「主动有害」。

**只补 `set-status in_progress` 也不够**：翻成 `in_progress` 不触发解绑，但它**只改
状态不绑指针**，而面包屑状态是从指针读出来的（`DeriveWorkflowStatus`），结果仍是
`no_task`。两条命令各解决一半，缺一不可。

**翻转不等于销毁取消记录。** req:task-lifecycle#task-cancel-and-setmeta 立 `canceled` 时刻意要保的是「这个任务被放弃过」
这条信息；直接翻状态会覆盖它。上下文因此分四层，第 4 层**无任何记录机制**：

| 层 | 存在哪 | cancel 时 | 翻回后 |
|---|---|---|---|
| 会话指针 | `.runtime/sessions/*.json` | 被清 | ✅ `task start` 本就绑 |
| MY TASKS 清单 | 逐轮注入 | 消失 | ✅ 翻回即自动回来 |
| 任务产物文件 | `prd.md` / jsonl / `research/` | **从不删** | ✅ 一直在 |
| **Phase 内进度** | **无字段** | 无记录 | ❌ 恢复不了 |

`notes` 是唯一现成的追加式载体：`appendNote` 只往后追加、已有内容逐字节保留。

**两份模板的 `canceled` 块此时会主动有害**：它们写着「需要两条命令，任一顺序」并列出
两条命令，R1 落地后那段指引把用户领去执行一条多余的命令。

### 裁决记录 {#start-revives-decision}

| # | 决策点 | 选定 | 否决项与代价 |
|---|---|---|---|
| 1 | 用什么方式捡回 | **B：`task start` 直接翻状态 + 自动追加一条 `notes` 留痕** | A（仅翻状态、不留痕）：代码更小，但 `notes` 是唯一现成的追加式载体，翻状态就覆盖了 req:task-lifecycle#task-cancel-and-setmeta 想保的那条记录——「放弃过、又捡回来了」这条历史会丢 |
| 2 | 进度怎么恢复 | **不自动推断，改为提示用 `--note` 说明** | 自动猜测：必然不准，且不准时不报错——这正是 req:consistency#workflow-surface-consistency 修掉的 D3 那类缺陷。少了这条提示 B 会退化成 A：能走，但静默走错 |
| 3 | 是否改 `FinishTask` 对 `canceled` 的拒绝 | **不改** | 取消后不做 finish 仍然是对的。本节只解决「捡回」，不解决「假装做完」 |

### 契约 {#start-revives-contract}

**R1 `task start` 翻状态**

`recordStartState` 增加一条分支：状态为 `canceled` 时翻到 `in_progress`，与
`planning → in_progress` **同一个写入路径**（共用一次读写，不新开旁路）。

**R2 自动追加一条留痕**

翻回时自动往 `notes` 追加一行 `- [YYYY-MM-DD] 从 canceled 捡回`。`notes` 字段非字符串
时**不覆盖**，但必须说清楚（沿用 `SetTaskStatus` 的既有降级形态）——静默丢弃等于让
「捡回过」这条历史凭空消失。已有 notes 内容逐字节保留。

**R3 提示补一句进度**

`task start` 输出补一句 `--note` 指引。**不自动推断进度**（裁决 2）。状态翻转的提示
必须写明真实的来源状态（`canceled → in_progress`），不得沿用硬编码的
`planning → in_progress`。

**两条输出路径都要打这句**：正常路径与**降级模式**（拿不到会话身份，`contextKey` 为
空）。降级只表示没绑会话指针——`recordStartState` 照样把 `canceled` 翻成
`in_progress`、照样写留痕，因此捡回在这条路径上**同样已经发生**。提示措辞也不得
依赖面包屑：降级路径压根不渲染 `in_progress` 块，在那里说「面包屑只会说 Phase 起点」
是在讲一个不存在的东西。少任何一条，捡回就是 R3 明令要防的「能走，但静默走错」。

**R4 更新流程表面的 `canceled` 指引**

两份模板（`.specrune/workflow.md` 与 `tddWorkflowMD()`）的 `canceled` 块改写为**一条
命令 + 留痕说明**，并与 `scaffold.go` 的块正文逐字一致。

**共享命令 `start.md` / `continue.md` 的路由表同改**（2026-10-05 裁决：子代理初版以
「那属 C4 的改动面」为由回滚，用户裁定一并改）。原措辞「`set-status … in_progress`
followed by `task start`」并非失实——它没说单跑 `task start` 不够——而是 R1 落地后
**多余**：会让人白跑一条命令。两个文件是装进每个新项目的共享命令，留着不改就让本仓库
`workflow.md` 说一条命令、而装到别人项目里的 `specrune-start` 说两条，自相矛盾。原
Non-Goal「不改 C4 的任何文件」的撞车理由此时已消失（C4 已合入 `0367e8f`）。

### 已知边界 {#start-revives-known-limits}

**翻回后不知道 Phase 内进度。** 面包屑说的是 Phase 起点（如 `Step 2.1`），而第 4 层
无记录机制。R3 的提示是**唯一**的补救入口：用户不说，AI 就只能从 Phase 起点开始。
这是裁决 2 明确接受的代价。

**留痕只有一行。** `- [YYYY-MM-DD] 从 canceled 捡回` 记录的是「发生过捡回」，不是
「捡回到哪一步」。后者靠 R3 的 `--note`。

**`canceled` 块仍禁止翻回 `completed`。** req:task-workflow#task-start-revives-canceled 只放开「捡回」，那要经
`task start` → 干活 → `task finish` 的正常路径，不是把放弃直接改写成完成。

### 非目标 {#start-revives-non-goals}

- 不给 `task.json` 加 resume / lastStep 一类字段——那是独立设计，且需要更多用户输入。
- 不改 `FinishTask` 对 `canceled` 的拒绝（裁决 3）。
- 不改 `ChildrenProgress`：`canceled` 不是终态（`IsTerminalStatus` = completed ∨ done），
  仍在活跃树里的 canceled 子任务本来就不计入 done，翻成 `in_progress` 后同样不计入。

### 守护机制 {#start-revives-guard}

- **状态分支逐条独立用例**：`planning → in_progress`（无回归）、`canceled → in_progress`
  （新行为）、`completed` 不被翻（反向断言）——三者是同一分支的同族形态，只测一条
  时漏改的那条必然绿（test-thinking §3b）。
- **`start → 干活 → `finish` 全程畅通**要有一条端到端用例：`finish` 不再报「已被标为
  canceled」。这是本节要消除的那个症状，只断言状态不够。
- **`notes` 追加而非覆盖**：已有内容逐字节保留要单独断言（预置一条含手写内容、末行
  缺换行的旧 notes）。
- **父任务进度数字不因翻回而变化**要有一条断言（F7：canceled 与 in_progress 都不计入
  done，方向是漏报，不是误报）。
- 流程表面的一致性断言按模板参数化跑过两份模板；`canceled` 块的指引不得再出现
  「需要两条命令」类措辞。


---

## design.md 备选章节：别名约定与执法点（2026-10-05 追加） {#design-alias-convention}

### 两个别名 {#design-two-aliases}

`## 备选方案` 与 `## Alternatives considered`。**只认这两个**，不多认。

立共同锚点而不是放宽匹配：本仓 12 篇 design.md 里 8 篇有取舍内容，标题却各写各的
（「权衡记录」「取舍」「权威约束 / 取舍」「关键决策与权衡」「权衡与回滚」…）。再多认一种
写法就回到「标题各写各的」原点，而一个认不出的门会让人立刻学会绕过它。

判据（`hasAlternativesSection`，实现在 `internal/trellis/ops.go`）四条：

1. ATX 标题 `## ` 起（2 级）——`###` 更深层不算，避免把子节误判成顶层章节；
2. 剥掉开头章节编号前缀（`## 6. 备选方案` 认）；
3. 标题正文与别名**相等**（非包含），或**基础部分与尾部括号注记各命中一个不同的别名**
   （双语双锚，`## 备选方案 (Alternatives considered)` 认）——`## 备选方案与风险` 不认、
   `## 备选方案（补充）` 不认、同一锚点重复的 `## 备选方案 (备选方案)` 不认；
4. 英文别名大小写不敏感。

**放宽只有编号前缀、大小写与双语双锚三处。** 本仓 design.md 一律带章节编号，硬要求裸标题会把
自家写法判红；那是会让人立刻学会绕过的误报，而一个能被绕过的门等于没有门。第三处同理：
`## 备选方案 (Alternatives considered)` 是**无损的书写变体**——两个锚点同时在场，语义未变，
不是「标题各写各的」。放宽也只到「尾部注记**本身**是另一个别名」为止：注记不是别名的
`## 备选方案（补充）`、注记不在末尾的 `## 备选方案 (Alternatives considered) 与风险`、
基础部分被括号切开的 `## 备选方案 (X) (Alternatives considered)` 仍判红。拆尾部括号由
`splitTrailingParen`（`internal/trellis/ops.go`）实现，判据仍只有 `headingIsAlternatives` 一份。

**不做代码围栏状态机。** `speccheck.go` 里有现成一份（子任务 A 的产物），复制一份
等于制造「两份实现都没有明显错误」的那类分歧。方向上安全：围栏内的标题只会让门
**放过**一节，不会拦下一次合法启动。

### 只查活跃任务 {#design-active-tasks-only}

`archive/` 下的 design.md 一律豁免，**零新增代码**——`IsWithinTasksDir`
（`store.go`）已内建两道判定：父目录必须等于 `TasksDir`，且 `Base != DirArchive`。

理由：为一个月前的决策补写「当时否掉了什么」是编造。

「活跃任务」判定复用 `IsWithinTasksDir`——它已是 `ArchiveTask` 判定「这是活跃任务不是
归档」的同一落点。已知与 `IterActiveTasks` 有一处细微分歧：后者额外要求 `task.json`
存在，前者不要求，即一个躺在 `.specrune/tasks/` 下、有 design.md 但没有 task.json 的
畸形目录会被检查。**裁决：不另造第二套定义，接受该分歧**——收紧到「必须有 task.json」
虽是一行，但会让这道门在畸形目录上静默失效。

### 执法点 {#design-enforcement-points}

| 面 | 行为 |
|---|---|
| `specrune task validate` | `ValidateProject` 追加一条 problem，**与 `StartTask` 共用同一句文案**（`designAlternativesProblem()`）。文案漂移会让用户以为是两个不同的问题，而它们判的是同一件事 |
| `specrune task start` | 前置拒绝，插在上下文清单闸门之后、`if contextKey == ""` 降级分支之前 |
| `archive/` 与无 design.md 的任务 | 豁免 |

**零副作用由位置保证，不靠额外检查。** `StartTask` 在该点之前的动作全是只读或纯内存
（`ResolveTaskDir`、`os.Stat`、`CanonicalTaskRefOrRaw`、`&StartResult{}`）；第一处写是
`recordStartState`，其后是 `RunTaskHooks` 与 `SetActiveTask`。新门插在这里就**继承**这一
性质。CLI 层测试直接断言三项物证：被拒后 `status` 仍是 `planning`、`branch` 仍为
`null`、`SessionsDir` 为空。

**不提供旁路 flag。** workflow.md 的纪律是「Add `design.md` when there is a real
technical decision to make」——没有技术决策的任务根本不该有 design.md，所以「有
design.md 却缺备选段」不存在需要旁路的合法状态。加 flag 等于承认这个状态合法。

### 顺带修掉「`task validate` 对拼错任务名恒绿」 {#task-validate-typo-fix}

`ValidateProject` 走 `ResolveTaskRef`，裸名只是 `.specrune/tasks/<name>` 的字面拼接，
不走 `ResolveTaskDir` / `FindTaskByName` 的后缀匹配。传 `my-task` 会去校验一个不存在
的路径，`LoadTask` 返回 `(nil, nil)` 被当成「没问题」。

纳入范围的理由是 req:task-workflow#design-enforcement-points：闸门的拒绝文案明确把用户导向 `specrune task validate <ref>`。
**一个对拼错任务名恒绿的校验器不是校验器**——留着这个洞，新门的报错就指给用户一条死路。

修法：解析出的目录不存在时报 problem，**不合并两套解析**——`ResolveTaskRef` 的字面拼接
是 `task.json` 读取路径的既有契约，改它会波及所有按裸名读 task.json 的调用点，那是独立任务。

> **副作用须知**：修好之后，`specrune task validate <裸 slug>`（不带日期前缀）会**报错**
> 而不是校验通过，因为 `.specrune/tasks/<slug>` 这个目录确实不存在。这是如实的：validate 的
> 规范引用是**完整目录名**（与 `task list` / `CanonicalTaskRef` 一致）。`task start` 仍接受
> slug（它走 `ResolveTaskDir`，支持后缀匹配）。两侧接受的形式本来就不同，这是既有形态。

### 写入侧：标题形态的唯一权威是 skill 的 Artifact rules {#design-alternatives-write-side}

（2026-10-14 追加）req:task-workflow#design-two-aliases 定的是**判据**（认哪两个标题），
本节定的是**谁说给写作者听**。二者分开：判据只在 `headingIsAlternatives` 一处，写入侧
的权威只在 brainstorm skill 的 `## Artifact rules` 一处。

| 现场 | 角色 |
|---|---|
| `.agents/skills/specrune-brainstorm/SKILL.md` 的 `## Artifact rules` | **唯一权威**——`design.md` 条目点名 `## 备选方案`（可接受 `## Alternatives considered`），并写明标题只承载锚点、理由写在这一节的正文里 |
| workflow §1.1 的 design.md 指引 | 引用权威，不另立一套措辞 |
| `designAlternativesGuidance()` 的拒绝提示 | **第二现场**——只在闸门拒绝后出现，措辞必须逐字可过闸 |

**禁止第二套说法。** 「多处同说一套、以 skill 的 Artifact rules 为唯一权威」的先例是
req:task-workflow#prd-skeleton-alignment（prd 骨架 / workflow §1.1 / skill）。design.md 没有
`DefaultPRDContent` 那样的骨架，能同说一套的只有 skill 与 workflow §1.1，权威因此落在
skill。两处各写一套必然漂移，而漂移的代价由写作者承担：按一套写、被另一套判红。

**判红只由判据决定，写入侧不放宽。** 标题带括号注记（`## 备选方案（否决记录）`）仍按
req:task-workflow#design-two-aliases 判红。写入侧点名标题是让规划 agent **在写 design.md 的
那一刻**知道写什么，不是给闸门加白名单——提示教一种写法、闸门认另一种，正是本节要
消灭的往复。

**提示里不留可抄的括号说明。** 拒绝提示的标题行只说标题，说明行必须是**不构成标题
成分**的陈述句。括号说明会被当成可抄的内容：它折进标题
（`## 备选方案（否决了哪些做法 + 为什么）`，闸门判红后又被改写成裸标题），或抄进备选段
正文（归档里多篇 design.md 的正文行是 `（否决了哪些做法 + 为什么）`）。提示是第二现场，
它自己也必须过闸。

**守护机制**：`core/internal/trellis/ops_alternatives_test.go` 断言提示里承载标题的那一行
不含括号注记，且提示里每个 `##` 字面量都能过闸；`brainstormcoverage_test.go` 断言 skill
声明的标题字面量能过 `hasAlternativesSection`，并断言嵌入源
（`core/internal/trellis/assets/skills/`）与安装副本（`.agents/skills/`）逐字节一致——
skill 与闸门分家、或两份 skill 只改一份时即红。

**存量不翻旧账**：归档的 design.md 及其中的括号正文行一律不改——为一个月前的决策补写
「当时否掉了什么」是编造（req:task-workflow#design-active-tasks-only），本节只在写入时生效。

---

## 任务 prd.md 骨架的三处对齐 {#prd-skeleton-alignment}

`task create` 落地的 prd.md 骨架、workflow §1.1 的写作指引、brainstorm skill 的 Artifact
rules 三处必须同说一套章节集——**以 brainstorm skill 的 Artifact rules 为唯一权威**。

**契约**：

- **骨架**（`trellis.DefaultPRDContent`）产出且仅产出六个二级标题，顺序固定：`## Goal`、
  `## Confirmed Facts`、`## Requirements`、`## Acceptance Criteria`、`## Out of Scope`、
  `## Open Questions`；除 `## Goal`（承自任务 description）外各带一个 `- TBD` 占位。
- **不输出 `## Notes`**：那三条是给作者的写作说明，不属于任务内容；相关指引由 workflow §1.1
  与 skill 承载。
- **workflow §1.1**（native 与 tdd 两份模板，以及安装副本 `.specrune/workflow.md`）必须
  列出同一章节集；措辞可因模板不同，语义必须一致。
- 骨架同时是**宿主换行契约**（Windows 下 CRLF），见 `core/internal/trellis/io.go` 头注。

**判据与锚点**：

| 面 | 判据 / 锚点 |
|---|---|
| 骨架 | `trellis.DefaultPRDContent`（`core/internal/trellis/io.go`） |
| workflow 指引 | `DefaultWorkflowMD()` §1.1（`core/internal/trellis/scaffold.go`）、tdd 模板 §1.1（`core/internal/trellis/workflowtemplates.go`）、安装副本 `.specrune/workflow.md` §1.1 |
| 唯一权威 | `.agents/skills/specrune-brainstorm/SKILL.md` 的 Artifact rules |
| 磁盘语义 | `req:backend/disk-format#artifacts-and-manifest` |

**守护机制**：`core/internal/trellis/prdskeleton_test.go` 断言骨架的二级标题集合与顺序、
两份 workflow 模板的 §1.1 均点名六章节、brainstorm skill 的 Artifact rules 含同一章节集
（大小写不敏感）——三处任一改动而其余未跟即红。

**为什么单列成契约**：三处曾各说各话（骨架四段、native §1.1 只列前三、skill 要求六段），
每份新 prd 都在 Phase 1 被按 skill 形态重排。完整来龙去脉见任务记录
`10-10-prd-skeleton-align-skill`。
