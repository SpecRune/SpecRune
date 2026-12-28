# 任务工作流契约

## `ValidateWorkflow` 落实面包屑必做步不变量 {#validate-workflow-invariant}

### 背景 {#validate-workflow-background}

历史背景与调查记录见任务 `10-31-workflow-routing-source`；本块只保留可执行不变量、边界和守护。

验证：人工审阅（背景指针）。

### 裁决记录 {#validate-workflow-decision}

裁决已落实于下方契约；完整取舍见任务 `10-31-workflow-routing-source`，不在现行规格重复。

验证：人工审阅（裁决指针）。

### 契约 {#validate-workflow-contract}

**R1 不变量**：对 `workflow.md` 中每个标记 `[required]` 的步骤标题 `#### N.M`：必须能在至少一个面包屑块的正文里找到对该步骤的引用；该块的状态必须与步骤所属阶段一致（阶段由 `N` 决定，允许状态 = 模板实际存在的块 ∩ 该阶段的状态类）；建任务步（正文含建任务命令）豁免——它执行时任务尚不存在，逐轮通道是 `no_task` 块。

引用识别必须支持单点（`Step 2.1`）、并列（`steps 2.1 and 2.2`，小写也算）、区间（`Steps 2.1-2.3`）三种写法，缺任一种都会把已被引用的步骤报成无人引用，假缺陷会教用户忽略整项检查。区间展开成端点间每个步骤号；跨阶段区间拒绝插值（只按字面计入两端点），否则等于让 Phase 2 的块替 Phase 3 背书。「块状态与阶段是否相符」不在本条判，是调用方按块名过滤的职责，两件事分层。

**R2 豁免按内容而非编号**：判据是「步骤正文含建任务命令」而非「编号等于 1.0」——编号已被重编过一次（req:workflow-surface-consistency#contract R2），按编号豁免等于再开一个口子。豁免方向是漏报，可接受。

**R3 阶段↔状态映射按阶段数字取**：允许块 = 模板实际存在的块 ∩ 该阶段的状态类；不写死变体表，模板调整无需改检查。

**R5 校验器自己要有测试**：现有各项检查各至少一条用例；豁免正例（两份模板的建任务步不被报出）；真实缺陷反例（删掉某必做步引用必须报出）；同一套断言参数化跑过 native 与 tdd。只有正例没有反例的测试恒真。

验证：go test ./internal/specrune（`TestValidateWorkflow_CleanOnEveryShippedWorkflow`、`TestValidateWorkflow_ReportsTheFourStructuralDefects`、`TestValidateWorkflow_RequiredStepReachability`、`TestCitesStepRecognizesEveryCitationForm`）。

### 已知边界 {#validate-workflow-known-limits}

校验的是「引用」不是「语义」；豁免按内容识别可能被散文误伤（方向是漏报，可接受）；`#### 1.0` 那项检查仍假设 Phase 1 起点是 `1.0`，模板重编 Phase 1 编号时会误报，届时按判据 4 处理。

验证：人工审阅（边界声明，不可机械判定）。

### 非目标 {#validate-workflow-non-goals}

不改面包屑构建与状态派生（req:task-lifecycle#terminal-state-done-merge / req:consistency#breadcrumb-routing 已钉住）；不改 Phase 索引输出结构（req:workflow-surface-consistency#contract 判据 4）；不重编号模板（req:workflow-surface-consistency#contract R2）；不给校验器加新 CLI 选项或输出格式。

验证：人工审阅（边界声明，不可机械判定）。

### 守护机制 {#validate-workflow-guard}

同一套断言参数化跑过 native 与 tdd 两份模板（只测一份会漏）；豁免正例与真实缺陷反例成对（反例真删引用并断言变红）；区间引用展开有独立用例（tdd 依赖它，漏了不会在 native 上暴露）。

验证：go test ./internal/specrune（`TestValidateWorkflow_CleanOnEveryShippedWorkflow`、`TestCitesStepRecognizesEveryCitationForm`、`TestCitationFormsSurviveWithoutTheRescuingBlock`）。

---

## `task start` 直接捡回 `canceled` 任务并留痕 {#task-start-revives-canceled}

### 背景 {#start-revives-background}

历史缺口与事故记录见任务 `10-05-closed-loop-fixes`；现行行为以本块契约为准。

验证：人工审阅（背景指针）。

### 裁决记录 {#start-revives-decision}

裁决已落实于下方契约；完整取舍见任务 `10-05-closed-loop-fixes`。

验证：人工审阅（裁决指针）。

### 契约 {#start-revives-contract}

**R1 翻状态**：`task start` 遇 `canceled` 翻为 `in_progress`，与 `planning → in_progress` 同一写入路径（一次读写，不新开旁路）。

**R2 自动留痕**：翻回时往 `notes` 追加 `- [YYYY-MM-DD] 从 canceled 捡回`；`notes` 非字符串时不覆盖但必须说清（沿用既有降级形态）——静默丢弃等于让「捡回过」凭空消失；已有 notes 逐字节保留。

**R3 提示补进度指引**：`task start` 输出补 `--note` 指引，不自动推断进度；状态翻转提示必须写明真实来源状态，不得沿用硬编码的 `planning → in_progress`。正常路径与降级模式（拿不到会话身份）都要打这句——降级只表示没绑会话指针，捡回同样已发生，且提示措辞不得依赖面包屑（降级路径不渲染 in_progress 块）。少任一条，捡回就能走但静默走错。

**R4 流程表面同步**：两份模板（工作区 `workflow.md` 与 tdd 模板）的 `canceled` 块改写为一条命令 + 留痕说明，并与脚手架块正文逐字一致；共享命令（start/continue 路由表）同改——自 2026-11-21 起三平台命令统一收成薄指针，路由正文只在 `specrune-next` 技能里。

验证：go test ./internal/cli ./internal/specrune（`TestTaskSetStatusCanceledUnbindsWithoutCompleting` 与 start 捡回/提示断言）。

### 已知边界 {#start-revives-known-limits}

翻回后不知道 Phase 内进度（第 4 层无记录机制），R3 的 `--note` 提示是唯一补救入口，这是裁决明确接受的代价；留痕只有一行，记录的是「发生过捡回」不是「捡回到哪一步」；`canceled` 块仍禁止翻回 `completed`——只放开经 `task start` → 干活 → `task finish` 的正常路径。

验证：人工审阅（边界声明，不可机械判定）。

### 非目标 {#start-revives-non-goals}

不给 `task.json` 加 resume / lastStep 字段；不改 `FinishTask` 对 `canceled` 的拒绝；不改父任务进度统计（canceled 与 in_progress 都不计入 done）。

验证：人工审阅（边界声明，不可机械判定）。

### 守护机制 {#start-revives-guard}

状态分支逐条独立用例（`planning → in_progress` 无回归、`canceled → in_progress` 新行为、`completed` 不被翻的反向断言）——只测同族的一个成员，其余漏改必然全绿；「保活提示在每条成功路径上输出一次」是承重断言（降级分支 / 默认非 verbose / verbose 三处调用点各自断言一次输出，不只断言状态），实现收进一个共享函数而非复制提示串；`start → 干活 → finish` 全程畅通有端到端用例；`notes` 追加而非覆盖单独断言（预置手写内容且末行缺换行的旧 notes）；父任务进度数字不因翻回变化有断言；流程表面一致性按模板参数化，`canceled` 块指引不再出现「需要两条命令」措辞。

验证：go test ./internal/cli ./internal/specrune（状态三分支、提示三路径、notes 追加与端到端断言）。

---

## 激活后自动闭环（human-on-the-loop） {#autonomous-after-start}

### 契约 {#autonomous-after-start-contract}

**R1 唯一人工闸门是 `task start`**：Phase 1 的「Ask the user before running」确认保留
（req:workflow-surface-consistency#contract R6）。用户确认并激活后，Phase 2（implement →
fresh check → fix 直到 green）与 Phase 3（update spec → commit/push/PR → session record →
finish → archive）不再停下询问；merge 仍归用户、禁止 push base
（req:task-lifecycle#wrapup-rides-the-pr）。

**R2 review 不停，3 轮换思路**：blocker/major 只能修复并由 fresh 轮标 `verified`，agent
不得 rejected/deferred；minor/nit 可带理由 deferred。第 3 轮仍 red 是策略检查点（重读
需求/规范/账本、加载 `specrune-break-loop`、换方案/回滚自己改坏的形状/补 manifest），然后
继续 fresh 轮，不得交账本给用户。只有硬死锁（互斥验收标准、缺凭据/权限）才结束运行：
证据写入 `review.md` 与会话记录并报告；不得改验收标准强行变绿
（req:phase2-review#phase2-review-contract）。

**R3 收尾不停**：spec 更新以「现有 spec 句子会不会因此变错」为可判定触发；跳过时在会话
记录写「no spec sentence goes stale」。决策摘要/`Promote:` 候选提升条件不清时留在任务
记录并写会话记录，不再 prompt。`specrune-finish-work` 不再 ask once：只归档绑定任务，
其它已完成任务列在会话记录；不确定 dirty path 按无关处理并记录。

**R4 DSH goal 与默认对齐**：在 DSH 原生目标模式中，`specrune-goal` 技能在 `task start` 确认的同一人类轮创建
goal（该确认即授权），默认无人值守到归档；`ask_user_question` 只留给硬死锁或用户自有
决策；评审策略检查点与 `specrune-review` 一致。

### 非目标 {#autonomous-after-start-non-goals}

不改 `task start` 闸门与 Phase 1 交互；不改 merge 归属；不改 task schema/CLI、不加
`task finish` 的 review 硬闸门；不改 DSH 宿主实现；不引入新的循环机制。

### 守护机制 {#autonomous-after-start-guard}

`TestAutonomousAfterStartContract` 锁两套模板与共享技能：必须含自动闭环与策略检查点
token，禁止旧停点（`hands the ledger to the user`、`needs the user's agreement`、
`otherwise prompt`、`ask once`、`stop and prompt`）回流；
`TestConfirmationGateLivesInTruthLayer` 继续锁 `task start` 确认；
`TestPhase2ReviewLoopContract`/`TestPhase2BreadcrumbsCarryReviewLoop` 锁 Phase 2；
DSH `goal-host-contract.test.mjs` 的 H 与 `specrune-review` 的策略检查点轮次一致。

验证：go test ./internal/specrune（工作流/技能/agent 一致性）；node --test plugins/dsh/test/*.mjs。

---

## 任务决策摘要的受控提升 {#decision-summary-promotion}

任务 design.md 的结构化决策摘要（选择、原因、代价/权衡、影响范围、重新评估条件）才是提升候选的输入。review/finish 逐条检查跨任务、长期有效、可验证、当前仍有效四项条件，且目标 spec、冲突结果、取代关系必须明确。合格摘要通过 `specrune-update-spec` 以最小补丁写入现行 spec，保留来源任务及 `取代：req:<file>#<slug>`；不安全或写入失败只提示并保留任务记录，不阻断归档。不得复制或过滤整份 design、创建独立决策目录、写 session/mem，或回溯已归档任务。——来源任务：`11-27-decision-promotion-loop`。

验证：go test ./internal/specrune（`TestWorkflowDecisionPromotionGuidanceConsistent`、`TestFinishDecisionPromotionChecklist`）。

## design.md 备选章节：别名约定与执法点 {#design-alias-convention}

### 两个别名 {#design-two-aliases}

只认 `## 备选方案` 与 `## Alternatives considered` 两个别名，不多认；立共同锚点而不是放宽匹配（多认一种会回到标题各写各的原点，认不出的门会被绕过）。判据（唯一实现 `headingIsAlternatives`）四条：ATX 二级标题（更深层不算）；剥掉开头章节编号前缀；标题正文与别名相等（非包含），或基础部分与尾部括号注记各命中一个不同别名（双语双锚）；英文别名大小写不敏感。放宽只到这四处：`## 备选方案与风险`、`## 备选方案（补充）`、重复同一别名的注记、注记后还有正文、基础部分被括号切开的写法均判红。不做第二套围栏状态机，复用唯一实现（req:consistency#fence-state-single-source）——方向上围栏内标题只会让门放过，不会错拦合法启动。

验证：go test ./internal/specrune（`TestValidateProject_AcceptsAlternativesAliases`、`TestValidateProject_RejectsNonExactHeading`）。

### 只查活跃任务 {#design-active-tasks-only}

`archive/` 下的 design.md 一律豁免（为一个月前的决策补写「当时否掉了什么」是编造）；活跃任务判定复用既有「活跃任务非归档」的落点（不另造第二套定义，接受它与「必须有 task.json」的既有细微分歧）。

验证：go test ./internal/specrune（`TestValidateProject_ExemptsArchivedTasks`）。

### 执法点 {#design-enforcement-points}

| 面 | 行为 |
|---|---|
| `specrune task validate` | 追加一条 problem，与 `task start` 共用同一句文案（文案漂移会让人以为是两个问题） |
| `specrune task start` | 前置拒绝，插在上下文清单闸门之后、降级分支之前 |
| `archive/` 与无 design.md 的任务 | 豁免 |

零副作用由位置保证：插入点之前的动作全是只读或纯内存，第一处写在其后；CLI 测试断言被拒后 status 仍是 `planning`、branch 仍为 `null`、会话目录为空。不提供旁路 flag（有 design.md 却缺备选段没有合法状态）。

验证：go test ./internal/specrune ./internal/cli（`TestValidateProject_FlagsDesignWithoutAlternatives`、`TestValidateProject_StartTaskRejectSameAsValidate`、`TestStartTask_GateHasNoSideEffect`、`TestValidateProject_UnknownBareSlugIsNotGreen`）。

### 顺带修掉「`task validate` 对拼错任务名恒绿」 {#task-validate-typo-fix}

`task validate` 走的是字面路径拼接而非后缀匹配，传裸 slug 会去校验不存在的路径而被当成没问题。修法：解析出的目录不存在时报 problem，不合并两套解析（字面拼接是所有按裸名读 task.json 的调用点既有契约）。副作用须知：修好后 `task validate <裸 slug>` 会如实报错，规范引用是完整目录名（`task start` 仍接受 slug，它走后缀匹配）——两侧接受的形式本来就不同。

验证：go test ./internal/specrune（`TestValidateProject_UnknownBareSlugIsNotGreen`）。

### 写入侧：标题形态的唯一权威是 skill 的 Artifact rules {#design-alternatives-write-side}

判据只在判据函数一处，写入侧权威只在 brainstorm skill 的 Artifact rules 一处：design.md 条目点名 `## 备选方案`（可接受英文别名），写明标题只承载锚点、理由写在该节正文里；workflow 指引引用权威不另立措辞；拒绝提示是第二现场，措辞必须逐字可过闸。禁止第二套说法；标题带括号注记仍判红，写入侧不放宽；提示里不留可抄的括号说明（会被抄进标题或正文）。存量归档不翻旧账，本节只在写入时生效。

验证：go test ./internal/specrune（`TestAlternativesGuidanceTitleEntryHasNoParenthetical`、`TestAlternativesGuidanceHeadingPassesGate`、`TestBrainstormSkillDesignHeadingPassesGate`）。

---

## 任务 prd.md 骨架的三处对齐 {#prd-skeleton-alignment}

`task create` 落地的 prd.md 骨架、workflow §1.1 的写作指引、brainstorm skill 的 Artifact rules 三处必须同说一套章节集，以 brainstorm skill 的 Artifact rules 为唯一权威：

- 骨架产出且仅产出六个二级标题，顺序固定：`## Goal`、`## Confirmed Facts`、`## Requirements`、`## Acceptance Criteria`、`## Out of Scope`、`## Open Questions`；除 Goal 承自任务描述外各带一个占位。
- 不输出写作说明节；指引由 workflow §1.1 与 skill 承载。
- workflow §1.1（native 与 tdd 模板及安装副本）必须列出同一章节集，措辞可因模板不同、语义一致。
- 骨架同时是宿主换行契约，见 `core/internal/specrune/io.go` 头注。

判据与锚点：骨架 `DefaultPRDContent`（`core/internal/specrune/io.go`）；workflow 指引 `core/internal/specrune/scaffold.go` 与 `core/internal/specrune/workflowtemplates.go`、安装副本 `.specrune/workflow.md` §1.1；唯一权威 `.agents/skills/specrune-brainstorm/SKILL.md` 的 Artifact rules；磁盘语义 req:core/disk-format#artifacts-and-manifest。

守护：`TestWorkflowTemplatesListSkeletonSections` 断言骨架二级标题集合与顺序、两份模板 §1.1 均点名六章节、skill 的 Artifact rules 含同一章节集（大小写不敏感）——三处任一改动其余未跟即红。三处曾各说各话导致每份新 prd 都被重排，来历见任务记录 `10-10-prd-skeleton-align-skill`。

验证：go test ./internal/specrune（`TestWorkflowTemplatesListSkeletonSections`）。
