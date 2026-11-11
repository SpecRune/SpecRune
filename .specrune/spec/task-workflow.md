# 任务工作流契约

## `ValidateWorkflow` 落实面包屑必做步不变量 {#validate-workflow-invariant}

### 背景 {#validate-workflow-background}

历史背景与调查记录见任务 `10-31-workflow-routing-source`；本块只保留可执行不变量、边界和守护。

### 裁决记录 {#validate-workflow-decision}

裁决已落实于下方契约；完整取舍见任务 `10-31-workflow-routing-source`，不在现行规格重复。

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
| 单点 `Step 2.1` | `Step 2.2 dispatch a fresh specrune-check; findings go to review.md` | 两份模板的 base 块 |
| **并列 `steps 2.1 and 2.2`** | `do steps 2.1 and 2.2 yourself`（小写） | native 的 `in_progress-inline` 块 |
| 区间 `Steps 2.1-2.3` | `Steps 2.1-2.3 per requirement` | tdd 的 `in_progress` 块 |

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
`Step 2.x` → `{in_progress, in_progress-inline, in_progress-implement-inline, in_progress-check-inline}`；
`Step 3.x` → `{completed}`。
模板没有的变体（如 tdd 无 `planning-inline` / `in_progress-implement-inline`）不进集合，因此不会误报。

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

历史缺口与两命令事故记录见任务 `10-05-closed-loop-fixes`；现行行为以本块契约为准。

### 裁决记录 {#start-revives-decision}

裁决已落实于下方契约；完整取舍见任务 `10-05-closed-loop-fixes`，不在现行规格重复。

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
`workflow.md` 说一条命令、而装到别人项目里的命令资产说两条，自相矛盾。原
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

## design.md 备选章节：别名约定与执法点 {#design-alias-convention}

### 两个别名 {#design-two-aliases}

`## 备选方案` 与 `## Alternatives considered`。**只认这两个**，不多认。

立共同锚点而不是放宽匹配：本仓 12 篇 design.md 里 8 篇有取舍内容，标题却各写各的
（「权衡记录」「取舍」「权威约束 / 取舍」「关键决策与权衡」「权衡与回滚」…）。再多认一种
写法就回到「标题各写各的」原点，而一个认不出的门会让人立刻学会绕过它。

判据（`hasAlternativesSection`，实现在 `internal/specrune/ops.go`）四条：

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
`splitTrailingParen`（`internal/specrune/ops.go`）实现，判据仍只有 `headingIsAlternatives` 一份。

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

**守护机制**：`core/internal/specrune/ops_alternatives_test.go` 断言提示里承载标题的那一行
不含括号注记，且提示里每个 `##` 字面量都能过闸；`brainstormcoverage_test.go` 断言 skill
声明的标题字面量能过 `hasAlternativesSection`，并断言嵌入源
（`core/internal/specrune/assets/skills/`）与安装副本（`.agents/skills/`）逐字节一致——
skill 与闸门分家、或两份 skill 只改一份时即红。

**存量不翻旧账**：归档的 design.md 及其中的括号正文行一律不改——为一个月前的决策补写
「当时否掉了什么」是编造（req:task-workflow#design-active-tasks-only），本节只在写入时生效。

---

## 任务 prd.md 骨架的三处对齐 {#prd-skeleton-alignment}

`task create` 落地的 prd.md 骨架、workflow §1.1 的写作指引、brainstorm skill 的 Artifact
rules 三处必须同说一套章节集——**以 brainstorm skill 的 Artifact rules 为唯一权威**。

**契约**：

- **骨架**（`specrune.DefaultPRDContent`）产出且仅产出六个二级标题，顺序固定：`## Goal`、
  `## Confirmed Facts`、`## Requirements`、`## Acceptance Criteria`、`## Out of Scope`、
  `## Open Questions`；除 `## Goal`（承自任务 description）外各带一个 `- TBD` 占位。
- **不输出 `## Notes`**：那三条是给作者的写作说明，不属于任务内容；相关指引由 workflow §1.1
  与 skill 承载。
- **workflow §1.1**（native 与 tdd 两份模板，以及安装副本 `.specrune/workflow.md`）必须
  列出同一章节集；措辞可因模板不同，语义必须一致。
- 骨架同时是**宿主换行契约**（Windows 下 CRLF），见 `core/internal/specrune/io.go` 头注。

**判据与锚点**：

| 面 | 判据 / 锚点 |
|---|---|
| 骨架 | `specrune.DefaultPRDContent`（`core/internal/specrune/io.go`） |
| workflow 指引 | `DefaultWorkflowMD()` §1.1（`core/internal/specrune/scaffold.go`）、tdd 模板 §1.1（`core/internal/specrune/workflowtemplates.go`）、安装副本 `.specrune/workflow.md` §1.1 |
| 唯一权威 | `.agents/skills/specrune-brainstorm/SKILL.md` 的 Artifact rules |
| 磁盘语义 | `req:backend/disk-format#artifacts-and-manifest` |

**守护机制**：`core/internal/specrune/prdskeleton_test.go` 断言骨架的二级标题集合与顺序、
两份 workflow 模板的 §1.1 均点名六章节、brainstorm skill 的 Artifact rules 含同一章节集
（大小写不敏感）——三处任一改动而其余未跟即红。

**为什么单列成契约**：三处曾各说各话（骨架四段、native §1.1 只列前三、skill 要求六段），
每份新 prd 都在 Phase 1 被按 skill 形态重排。完整来龙去脉见任务记录
`10-10-prd-skeleton-align-skill`。

---

## Phase 2 review 闭环：账本、fresh 复审与 green {#phase2-review-loop}

### 契约 {#phase2-review-contract}

**R1 轮次与账本**

Phase 2 的 review 不是一次性的 check，而是由主会话驱动的循环：fresh check →
fix → fresh check。每轮 findings 记入任务目录的 `review.md`（`<task>/review.md`），
它是跨轮唯一交接物；不新增 CLI 命令，不改 task schema。

- finding 字段：id（`F1`、`F2`… 跨轮稳定、单调递增）、severity（`blocker` /
  `major` / `minor` / `nit`）、`file:line`、证据、状态。
- 状态机：`open` → `fixed`（已改，未验证）→ `verified`（fresh 轮确认）；或
  `rejected` / `deferred`（记录理由）。`reopened` 视为 `open`。`open` / `fixed`
  都不算关闭。
- 只追加：旧事件不删不改；finding 的当前状态 = 最后一条事件。`Round N` 是一次
  fresh check，fix 记录挂在 finding 下，不单独算轮。
- 角色不允许写文件时（如 Codex check 默认只报告），由子代理把账本内容返回主会话
  落账。

**R2 fresh 复审**

每轮先验证旧 finding（`open` / `fixed`）再找新问题；同一问题引用原 id，不新开。
finding 必须能追溯到 (a) `prd.md` 的验收标准/需求、(b) `check.jsonl` 里的规范/
指南、(c) `specrune-review` 的固定清单；追溯不到的只能是 nit，不能阻断 green。

**R3 green 判定**

一轮同时满足才算 green：

1. 是 fresh check（新派发；inline 模式为从账本出发的独立一遍）；
2. 本轮没有编辑代码、规范、任务工件或模板——`review.md` 是唯一允许的写入，
   写账本不使该轮变红；修了 mechanical/local 的一轮 verdict 必须为 red，
   并标注待下轮验证；**改过代码或工件的一轮不能判绿**；
3. 本轮没有新的 blocker/major；
4. 账本里所有 finding 都处于终态（`verified` / `rejected` / `deferred`）；
5. check 子代理在 `Round N` 记 `Candidate: green`；主会话确认后在 `Round N`
   记最终 `Verdict: green`。check 子代理从不写最终 verdict，也不宣布任务
   green/finished。

只有主会话写最终 `Verdict` 并决定运行 `specrune task finish`。check 子代理可以
宣布某轮 red；在条件 1-4 成立时可以报 green candidate。

minor/nit 可由 reviewer 记录理由后直接 `deferred`；blocker/major 的
`rejected` / `deferred` 需用户确认。

**R4 fix 轮由 implement 执行**

fix 轮默认由 implement 子代理执行：读 `review.md` 的 open findings，逐条修复并追加
fix 记录，不自行把 finding 标为 closed；`dispatch.implement=inline` 时由主会话就地
修。下一轮 fresh check 才能关闭。check 子代理只修 mechanical/local 并标 `fixed`
（待验证），设计/判断 finding 交主会话的 fix 轮；子代理不互相派发，也不自行宣布
green；check 子代理只报 `Candidate: green|red`，最终 `Verdict` 与 `task finish`
由主会话决定。

**R5 轮次上限**

默认最多 **3 轮 review**。第 3 轮仍 red，主会话停止并把账本交给用户：显式追加
预算、接受/延期剩余项、或拆 follow-up 任务。上限是熔断，不是永久禁止。
inline 模式的 fresh 新鲜度较弱：账本标注 `inline: weaker freshness`，最终 green
最好切回 subagent 再确认一次。

**R6 模板落地**

- native：Phase 2 为 `2.1 Implement` / `2.2 Review — fresh check` /
  `2.3 Fix findings and re-review` / `2.4 Rollback [on demand]`；四个 Phase 2
  面包屑变体（base / inline / implement-inline / check-inline）都表达
  fresh → fix → repeat，基础块 ≤ 6 行，`Steps 2.2-2.3` 或单点引用保证必做步可达。
  `dispatch.implement=inline` 时 2.3 的 fix 由主会话就地执行，其余由 implement
  子代理执行。
- tdd：Phase 2 为 `2.1 Red` / `2.2 Green` / `2.3 Refactor [on demand]` /
  `2.4 Review — fresh check` / `2.5 Fix findings and re-review`；三个 Phase 2
  面包屑变体都引用 `2.4-2.5`，inline 块保留 `no specrune-check sub-agent` 与
  `check.jsonl` 锚点；2.5 的 fix 轮按 `dispatch.implement` 决定。
- 文案权威仍在 `specrune-review` 技能；模板只承载流程与账本位置。

### 已知边界 {#phase2-review-known-limits}

**没有硬闸门。** `task finish` 不检查 `review.md`；模型仍可能跳过循环。缓解是
面包屑的「repeat until」、技能/agent 双契约、账本可审计与测试锁关键句。若实测
仍失效，再加 `task finish` 闸门（需 task schema/CLI 改动，本契约不做）。

**轮次成本。** 每轮两次派发（check + fix），3 轮上限兜底；minor/nit 可 defer，
避免 nit 绑架收尾。

**inline 新鲜度弱。** 同一会话无法获得全新上下文；账本标注 weaker freshness，
最终 green 优先切回 subagent。

### 非目标 {#phase2-review-non-goals}

- 不改 `task finish` / task schema / CLI；不做硬闸门。
- 不新增 review 专用 CLI 命令；`review.md` 是普通 markdown。
- 不新增 Spec/Standards 双轴并行 review 子代理。
- 不由 check 子代理自动派发下一轮；循环由主会话驱动。

### 守护机制 {#phase2-review-guard}

- `workflow_consistency_test.go` 的 `TestPhase2ReviewLoopContract`：
  两份模板的 review/fix 步骤正文必须含 `review.md`、fresh、green、
  `only permitted write` / `does not make the round red`、
  `no new blocker/major`、`3 review rounds`、`Candidate:`/`Verdict:`、
  状态词与「does not close」。
- `TestPhase2BreadcrumbsCarryReviewLoop`：native 四个 / tdd 三个 Phase 2
  面包屑变体都含账本、fresh、green、closed 与 `task finish`，且 ≤ 6 行。
- `breadcrumb_content_test.go` 的 `TestImplementInlineBlockFixesInSession`：
  implement-inline 块的 2.3 由主会话就地修，且块内不得再出现
  `dispatch specrune-implement`。
- `agents_consistency_test.go` 的 `TestCheckAgentsCarryReviewLoopContract`：
  五宿主源与安装副本都含账本/轮次边界，且锁定 `Candidate:`/`Verdict:` 分工
  （check 不写最终 verdict、不运行 `task finish`）；Codex 保持「默认只报告」。
- `specrune-review` 三份副本逐字节一致（现有技能副本测试）。

### 兼容与迁移 {#phase2-review-migration}

`workflow sync` 只补缺失块、不改已有块正文；存量项目通过 `specrune update` 的
三向合并（文件未被用户改过时）或 `specrune workflow --template native --force`
拿到新 Phase 2。本仓库的 `.specrune/workflow.md` 是安装副本，同批刷新并更新
`.template-hashes.json` 的 workflow 哈希（不手改哈希）。未跑过 check 的旧任务没有
`review.md`；第一轮 check 创建它，trivial 任务不受影响。

## in_progress 的 goal 驱动契约 {#in-progress-goal-driver}

入口技能 `specrune-next` 在任务转 `in_progress` 时，可用宿主的 goal 机制做无人值守驱动。
以下是契约，措辞可因载体不同，语义不变。宿主无 goal 工具即静默回落面包屑，不拿
todo / reminder / plan 工具顶替。

**时点与豁免**：`task start` 成功、加载具体步骤之前。默认立——请求已经过 Request Triage
才成为任务，存疑即立；仅当整件事是一个文件的纯文案（立 goal 纯属仪式）时豁免。豁免只对
「还没有 goal」生效，已绑定本任务的 goal 一律复用。

**复用与替换**：先读 goal 状态再决定要不要新建。以下分支以**本任务**的 goal 为主语；属于
另一任务的 goal 不论状态一律改指（见下条）。本任务：active → 复用；disarmed → 请用户 rearm；
completed → 新建；paused → 用户 resume 或 clear（多数宿主两者都是用户命令），无论选哪个都回读
状态、按本表走到落定（复用或新建）——resume 落在复用、clear 落在新建。本任务分支内的新建在已有 goal 存在时
会报错，所以复用判定必须在新建立之前。

**切换任务**：唯一路径是改指——先改 objective 里的任务路径，再用读工具核对旧路径已消失
（改需要当前 revision）。改指即完成归位，旧任务照常各自收尾；旧任务未归档不阻碍改指。不 clear
后裸跑（会丢掉驱动能力），也不复用（一个 goal 不驱动两个任务）。

**状态不翻**：任务状态是唯一真源，goal 只是驱动者；goal 状态变化不得回写任务状态。

**block 与 pause 的边界**：普通红轮不 block，还有修复预算就继续。撞 review 轮次上限由模型
自己调 blocked（宿主没有自动触发）；硬阻塞（凭证、权限、真歧义）或只能由用户做的决定同理，
reason 带失败项。能 pause 就 pause，不能才 block；用户喊停即 pause，不 clear。blocked 只是
goal 的状态，任务仍是 `in_progress`，两者都要用户 resume 才能动。

**完成门槛**：验收标准全满足、`specrune task finish` 成功、任务已归档，三者同时成立才可
complete，落在核验它的那一轮或其后的 goal 轮。Phase 3 的 spec 更新、commit、会话记录、归档
任一步未完成都算早。blocked 轮与红轮不得 complete。push / PR 不在门槛内——对外操作仍归用户裁决，goal 的完成
不等于已推送。

**守护机制**：`projectdisabled_skills_test.go` 的 `TestProjectDisableSkillGate` 断言
`specrune-next` 正文含 `req:task-workflow#in-progress-goal-driver`，删掉整段 goal 步骤即红。
