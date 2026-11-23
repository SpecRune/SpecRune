# 流程表面一致性：跨模板路由与失实描述

## 背景 {#background}

req:consistency#breadcrumb-routing 给 native 模板的 8 个面包屑块补上了 skill 名、step id 与判断规则。收尾时逐条核对其余流程表面，发现**流程表面之间互相矛盾**，其中一条会静默吞掉两个必做步骤。

**核心缺陷：共享命令硬编码了单模板的编号。** `continue.md` 是**所有模板共用**的命令，它的路由表写死 `3.3 (spec update) → 3.4 (commit) → 3.5 (wrap up)`。而 tdd 模板的 Phase 3 是 `3.1 Spec update / 3.2 Commit changes / 3.3 Wrap-up`。于是启用 tdd 时：

- `3.3` 指向的是 **Wrap-up**，不是 spec update
- `3.4` / `3.5` **根本不存在**（`Workflow.Step()` 是逐字等值匹配，返回空串，
  且 `core/internal/cli/context.go` 的 `sessionModes` 不判空 → **静默成功、退出码 0、stdout 空**）

结果：spec update 与 commit 两个 `[required]` 步骤被静默跳过，**没有任何报错**。

**D1 是 req:consistency#breadcrumb-routing 的范围缺口**：tdd 有自己的一整套面包屑块，req:consistency#breadcrumb-routing 只改了 native
（`scaffold.go` 的 `DefaultWorkflowMD()` 与安装副本），tdd
（`workflowtemplates.go` 的 `tddWorkflowMD()`）的块仍是旧形式——无 skill 名、
无 step id，且仍写着「Update any spec this change made stale」，
即 req:consistency#breadcrumb-routing R4 修掉的「块在教一件正文禁止的事」那个缺陷。**两份模板内容重复，
改一处忘另一处。**

**编号空洞**：native 的 Phase 3 从 `3.2` 开始，没有 `3.1`。
`git log -S "#### 3.1"` 无输出——它从首版就是这样。成因可推断：tdd 的
`3.1/3.2/3.3` 是原始编号，native 在其 Phase 3 插入了一个「Debug retrospective」
却没重排，把后面整体推到 3.2–3.5，留下 3.1 的空洞。

**两处失实描述**（D8/D9）——**初稿这两条的前提是错的，实施时按代码纠正**：

- D8：`workflow.md` 的 step 1.0 声称「建任务即激活，面包屑切到 planning」。
  N1 的实测（建完 breadcrumb 仍是 `no_task`）**不能推出「不绑」**：`CreateTask`
  确实调用 `SetActiveTask`，但条件是 `!NoStart && ContextKey != ""`
  （`core/internal/specrune/store.go` 的 `CreateTask`）。裸 shell 里没有会话身份，条件不成立，于是静默降级。
  真缺陷是**措辞把条件说没了**——「建任务即激活」读起来是无条件的。
  应如实写明绑定是**尽力而为**，且 `--no-start` 与无会话身份两条都会跳过。
- D9：初稿称「req:task-lifecycle#terminal-state-done-merge 之后 archive 不再翻状态」。**这与实现相反**：`ArchiveTask`
  仍然写 `status=completed`（`core/internal/specrune/store.go` 的 `FinishTask`），req:task-lifecycle#terminal-state-done-merge 改的是 **`completedAt` 仅在
  缺失时才写**，不是状态不翻。真缺陷是 workflow.md 的描述漏了 `canceled` 例外
  （`canceled` 归档**保持原状态**）与「日期不覆盖」这一条。

> **教训**：两条「失实描述」都是从父任务的二手观察推出来的，核实一手代码后**两条
> 前提都错**。写「某处描述与实现不符」之前必须先读实现——否则会把错误描述按原样
> 再抄一遍，且因为措辞更讲究而更难被察觉。

其余（`start.md` 的一处死链与一处半死引用、三个终态缺路由分支、
「激活前先问用户确认」只活在 `continue.md` 而不在真值层）见 req:workflow-surface-consistency#contract。

## 契约 {#contract}

**R1 tdd 模板的块对齐 req:consistency#breadcrumb-routing 标准**

tdd 的 **8** 个块（`no_task` / `delegated` / `planning` / `in_progress` /
`in_progress-inline` / `in_progress-check-inline` / `completed` / `canceled`；
`completed` 内含 `Step 3.1/3.2/3.3`）补上与 native 同等的 skill 名 / step id /
`task finish` 入口 / 判断规则，编号用 **tdd 自己的**（`3.1` spec update / `3.2` commit / `3.3` wrap-up）。
tdd 的 `delegated` 块同样豁免（req:consistency#breadcrumb-routing 判据 5）。三处副本的权威块数见
req:backend/workflow-templates#workflow-block-counts。

**R2 native Phase 3 重编号为 `3.1–3.4`**

`3.1 Debug retrospective` / `3.2 Spec update` / `3.3 Commit changes` /
`3.4 Wrap-up`。连带更新 req:consistency#breadcrumb-routing R2 写进面包屑的编号（`3.3/3.4/3.5` → `3.2/3.3/3.4`）
与任何引用了旧编号的正文。

**R3 `continue.md` 不再硬编码 step 编号**

改为按步骤职责指路（「spec update 那步」/「commit 那步」/「归档那步」）。
编号由当前模板的面包屑提供——这是 per-template / shared 的正确分工。

**R4 `start.md` 两处引用**

- `:93` 的 anti-rationalization 死链：改指真实存在的 `## Phase Index`。
  它是整张 skill 路由表的**页脚**，一处死链污染 5/5 skill 的可信度。
- `:34` 声称 `--mode phase` 给「step list」，而 PhaseIndex 输出段内 `####` 数为 0：
  改掉措辞——失实的一侧是文档，不是实现。

**R5 补 `done` / `canceled` 路由分支**

三个合法 status 中这两个此前无分支，落零信息兜底。`done` 已由 req:task-lifecycle#terminal-state-done-merge 并入
`completed`，路由上两者同归。

**R6 确认门槛进真值层**

「激活任务前先问用户确认」写进 `workflow.md` step 1.4 正文；
`continue.md` 改为引用而非独持。此前只读 breadcrumb + workflow.md 的 AI
永远学不到这条。

**R7 两处失实描述**（按 req:workflow-surface-consistency#background 纠正后的事实）

- step 1.0 如实写明：绑定是**尽力而为**——`task create` 在有会话身份且未传
  `--no-start` 时调 `SetActiveTask` 把面包屑切到 planning；裸 shell 里没有会话
  身份，条件不成立则**静默降级**（任务照样建出来，稍后用 `task start` 补）。
  可靠入口始终是 step 1.4。
- Phase 3 归档描述如实写明：archive **仍把非 `canceled` 的任务翻成 `completed`**
  （req:task-lifecycle#cancel-decision-record 判据未随 req:task-lifecycle#terminal-state-done-merge 变），`canceled` 归档**保持原状态**；`completedAt` **仅在
  缺失时**补当天，已有值不覆盖（req:task-lifecycle#terminal-state-done-merge）；随后清全部会话指针并移目录。

**R8 双份同步**

`scaffold.go` 的 `DefaultWorkflowMD()` 与 `.specrune/workflow.md` 块正文逐字一致。
tdd 模板是第三份内容，但它是**另一个模板**而非同一模板的副本——只要求它自身
满足 req:consistency#breadcrumb-routing 标准，不要求与 native 逐字相同。

## 已知边界 {#known-limits}

**「改了模板就要记得改另一处」这个风险没有被机制消除。** R1 之所以能补上，
是因为 req:consistency#breadcrumb-routing 收尾时逐条核对了流程表面；但没有任何守护会主动提醒
「你改了 native，tdd 还没跟」。能加的只有**事后**断言（两份模板的块都满足
req:consistency#breadcrumb-routing 标准），它能在测试阶段暴露不一致，不能在提交前拦截。真正的根治需要
把块内容抽成共享数据源，那是独立的重构。

**路由正文按职责描述后，模型仍需自己找编号。** 正常情况下同状态的面包屑就带编号；
但面包屑与技能出现且状态不同步时（模型刚 `task finish`、面包屑已是 `completed`，
用户问的却是上一个任务），编号可能对不上。这是「共享入口 + 每模板编号」的固有代价。

## 非目标 {#non-goals}

- 不改 `PhaseIndex()` 的输出结构——失实的一侧是文档，不是实现。
- 不改 `BuildBreadcrumb` / `DeriveWorkflowStatus`——req:task-lifecycle#terminal-state-done-merge 已钉住可达性。
- 不动 `{task}` 占位符——req:injection-runtime#shell-ticket-incidental-findings 已有案底，按其原计划单独走。
- 不把两份模板的块内容抽成共享数据源（req:workflow-surface-consistency#known-limits 已说明是独立重构）。
- 不删 `done` 状态的路由支持：req:task-lifecycle#terminal-state-done-merge 只把它从**写入口**删除，读侧仍认。

## 守护机制 {#guard}

- **双向断言**：req:consistency#breadcrumb-routing 的 `breadcrumb_content_test.go` 只测 native。本节必须把
  同样的断言**施加于 tdd**——只测一份正是 D1 漏掉的成因。测试要按模板参数化，
  而不是复制两份断言（`workflow_consistency_test.go` 遍历 `WorkflowTemplates()`）。
- **共享命令不含粗体 step 绑定** `→ step **N.N**`（跨模板路由的回归护栏）。
  断言**刻意收窄到绑定式**，不写成「全文不含 `\b[123]\.[1-5]\b`」：`continue.md`
  的说明段必须举例 native 与 tdd 的编号差异（native `3.1–3.4` / tdd `3.1–3.3`），
  否则读者无从理解这个反直觉的设计，反而会去「补上」编号。回归的形态是绑定，
  不是说明文字。
- 说明段必须指出编号的**实际来源**（per-turn breadcrumb）与两份模板的具体差异，
  否则「这里不写编号」会被读成疏漏。
- 两份模板 Phase 3 编号均**连续无洞**。
- **每条面包屑里的 `Step N.M` 引用必须在本模板正文中存在对应标题**。编号由
  各模板自己的块提供，改号时改一处漏一处会让块指向别的步骤——与 D3 同类，
  只是从共享命令搬进了模板内部。
- `scaffold.go` 与 `.specrune/workflow.md` 块正文逐字一致（沿用 req:consistency#breadcrumb-routing 的断言）。
- `specrune-next` 技能（`start` 与 `next` 共用正文）不再出现 `anti-rationalization`，
  也不再声称 `--mode phase` 给「step list」（`TestNextSkillHasNoDeadReferences`）。
  命令收成薄指针后，这条守的是技能正文。
- `done` / `canceled` 在 `specrune-next` 技能与两份模板里都有路由分支，且都提到
  `completed`（`done` 已并入它）。
- 「先问用户确认」出现在**两份模板**的激活步正文（native 1.4 / tdd 1.3）与安装副本。
- 模板不含「建任务必然绑定会话」的说法，且写明无会话身份时静默降级；
  归档描述带 `canceled` 例外。
  > 比对前**剥掉反引号**再断言：native 正文用行内代码的 `canceled`，而 tdd 模板是
  > Go 原始字符串、一个反引号都不能有。断言写死反引号等于逼 tdd 违反字符串约束
  > ——**断言不能反过来给实现设障**。

## 附录

> 本节是来历、权衡与实测记录；判据与契约在正文，锚点位置未变。

### 裁决记录 {#decision}

| # | 决策点 | 选定 | 否决项与代价 |
|---|---|---|---|
| 1 | 编号空洞往哪补 | **给 native 补 `3.1`**，重编为 `3.1–3.4` | 让 tdd 迁就 native：tdd 没有 Debug retrospective，凑数等于造假 |
| 2 | 跨模板怎么路由 | **`continue.md` 去掉硬编码编号，改按步骤职责描述** | 让每个模板各带一份 `continue.md`：命令不再是共享资产，三份副本必然各自漂移（D1 就是这么来的） |
| 3 | 编号由谁提供 | **各模板自己的面包屑**（per-template，可以不同） | 统一编号：两个模板的步骤**数量**本就不同（tdd 把 Phase 2 压成 TDD 循环 `2.1–2.5`，native 是 `2.1–2.4`），强行对齐要造假 |
| 4 | `PhaseIndex()` 要不要输出 step 列表 | **不改**，改掉 `start.md` 的措辞 | 改渲染：它的消费者只有 `start.md` 一处，为一句措辞扩大每轮注入体积不划算 |
