# 面包屑路由层

> 从 [consistency.md](./consistency.md) 拆出的**纯搬运**（该文件触达 32768 B 注入预算上限），
> 判据与语义一字未改。引用方仍用 req:consistency#breadcrumb-routing 系列锚点（指路段保留同名锚点）。

## 面包屑路由层：块内容要能驱动 step、唤醒 skill {#breadcrumb-routing}

验证：go test ./internal/specrune（`workflow_test.go` 面包屑块内容断言）。



### 背景 {#breadcrumb-background}



2026-10-05 的闭环审计（`.specrune/tasks/archive/2026-10/10-05-skill-loop-audit/research/`）

对 7 个 `[workflow-state:*]` 块做了逐块统计，得到三个 0：



| 统计项 | 匹配数 |

|---|---|

| `specrune-[a-z]+` 形式的 skill 名 | **0** |

| `\b[123]\.[0-9]\b` 形式的 step id | **0** |

| 字面量 `required` | **0** |



面包屑是**唯一的逐轮注入面**，块里没有 skill 名，宿主就没有稳定触发词可匹配；

块里没有 step id，模型就无法知道「我现在在 2.1」，因而无法自主决定调

`specrune context --mode phase --step N.N`。那条命令要求调用方**已经知道 N.N**——

于是逐轮通道能按编号驱动的 step 数为 **0**。



`workflow.md` 承担着 `specrune-meta/SKILL.md` 自己宣称的

「local workflow source of truth」，却不提及它管辖的任何 skill。



**已确认的连带缺陷**（块与 step 正文内容重复导致各自漂移）：



- `completed` 块把 3.3 的两条判断规则压成一句口号。照块字面执行 = 无条件改

  spec，而 3.3 正文（`:339-344`）明确禁止——**块在教一件正文禁止的事**。

- `in_progress` 块丢掉了 2.1 最关键的一句：「上下文不够就加进 `implement.jsonl`

  重新派发，不要手工把 spec 粘进 prompt——下一次派发不会有」。

- `in_progress-inline` 把 2.2 唯一的锚点 `check.jsonl` 整个删掉，inline 模式下

  check 阶段失去存在依据。

- `done` 随 req:task-lifecycle#terminal-state-done-merge 并入 `completed` 后，唯一无块的状态是 `canceled`，落

  `genericBreadcrumbBody` 零信息兜底。



**req:task-lifecycle#terminal-state-done-merge 补上可达性之后仍缺一步**：没有任何一处告诉模型怎么从 Phase 2 走进

Phase 3。`in_progress` 块只说「before moving to Phase 3」，不说什么是那个动作。

`task finish` 是 `completed` 块的唯一入口，不点名它，Phase 3 就没有自动入口。

验证：人工审阅（背景统计与分析）。



### 裁决记录 {#breadcrumb-decision}



| # | 决策点 | 选定 | 否决项与代价 |

|---|---|---|---|

| 1 | 块里放多少 | **只放与本状态相关的 skill/step，每块 ≤ 6 行** | 放全集：逐轮注入是每轮都付的成本，塞满等于把 `start.md` 路由表搬进上下文 |

| 2 | 块与 step 正文的关系 | **块给判断与路由，正文给全文** | 把正文全文搬进块：块会变成第二份真值，两份各自漂移——这正是本节要修的病因 |

| 3 | step 怎么给 | **块内出现编号 + 一行 `--step N.N` 取全文命令** | 不给编号：`--step` 是唯一可用的 step 路径，却没人知道编号 |

| 4 | `canceled` 块写什么 | **说明「没有收尾指引」+ 三个命令** | 复用 `no_task` 正文：会误导模型去建新任务，而 canceled 任务的正确动作是 `show`/`start`/`archive` |

| 5 | `delegated` | **逐字不动** | 补 step id：它按设计不对应任何 step（纯禁令），硬塞编号是造假 |

验证：人工审阅（裁决记录）。



### 契约 {#breadcrumb-contract}



**R1 每个块点名它该用的 skill**



| 块 | 点名 |

|---|---|

| `no_task` | `specrune-brainstorm`（需求不清或新特性时） |

| `planning` / `planning-inline` | `specrune-brainstorm` |

| `in_progress` / `in_progress-inline` / `in_progress-implement-inline` / `in_progress-check-inline` | `specrune-before-dev`（回灌 spec 的那一环） |

| `completed` | `specrune-update-spec` |

| `canceled` | 无 workflow skill——它不对应任何 step |

| `delegated` | 不变（纯禁令） |



**R1b 派发变体由 `dispatch` 配置选择，与宿主无关**



| 阶段 | 条件 | 块 |

|---|---|---|

| planning | research subagent / inline | `planning` / `planning-inline` |

| in_progress | implement 与 check 都 subagent | `in_progress` |

| in_progress | 两者都 inline | `in_progress-inline` |

| in_progress | 仅 implement inline | `in_progress-implement-inline` |

| in_progress | 仅 check inline | `in_progress-check-inline` |



`completed` / `canceled` 不涉及派发，保持原块。变体块缺失时 `BuildBreadcrumb` 退回

基础状态块，旧 `workflow.md` 不会拿到空面包屑。

**tdd 只有 check 侧的两个变体**（`in_progress-inline` / `in_progress-check-inline`）：

check inline 时命中 `in_progress-check-inline`，全 inline 命中 `in_progress-inline`。

仅 implement `inline` 或仅 research `inline` 时，因 tdd 没有 `in_progress-implement-inline` /

`planning-inline` 而回退基础块——tdd 的 2.1-2.3 本来由主会话执行，Phase 1 没有

research 派发。两个 inline 块的 2.4 明确不派 `specrune-check` 子代理，主会话自己跑完整 check；

2.5 的 fix 轮按 `dispatch.implement` 决定，全 inline 时同样由主会话执行。



**R2 给出 step id 与取全文命令**



块内出现 `1.1` / `3.3` 之类编号，并给出

`specrune context --mode phase --step N.N`。这是让 `--step` 路径可被自主发现的

唯一办法。



三块**刻意豁免**，豁免本身是设计的一部分：



| 块 | 豁免理由 |

|---|---|

| `delegated` | 纯禁令，按设计不对应任何 step（判据 5） |

| `no_task` | 还在 Phase 1 **之前**，没有任务可对应；它给的是建任务命令本身 |

| `canceled` | 已**出流程**（被放弃），没有下一步可指向 |



给这三块硬塞编号等于造假——那会让人去找一个不存在的步骤。



**R3 `in_progress` 点名 `task finish` 作为进入 Phase 3 的入口**



req:task-lifecycle#terminal-state-done-merge 之后 `task finish` 转 `completed` 且保留指针，`completed` 块才会渲染。

不说它 = Phase 3 无自动入口。



**R4 `completed` 块必须带上 3.3 的两条判断规则**



1. 编辑前先读目标 spec 文件——重复小节比缺失更糟；

2. typo 级改动就别更新——那类噪声会让真更新更难找。



块在教一件正文禁止的事，比没有块更糟。



**R5 新增 `canceled` 块**



说明这是已放弃而非做完的任务、没有收尾指引，并给出 `task show`（看）/

`task archive`（归档以保留「被放弃」这条记录）/ `task start`（捡回：单跑即翻状态并留痕）。



> **2026-10-21 更新（A 级冲突收口）。** 原文此处给的是 `set-status in_progress` +

> `task start` **两条都要**，理由是「`recordStartState` 只翻 `planning`」。该前提已不成立：

> `recordStartState` 增加了 `canceled → in_progress` 分支并自动追加留痕

> （req:task-workflow#start-revives-contract R1/R2）。**为什么当初判错**见

> `.specrune/tasks/archive/2026-10/10-05-start-revives-canceled/research/why-two-commands-was-wrong.md`。



这条块的主要价值是**阻止模型对 canceled 任务跑 `finish`**——

`FinishTask` 已有守卫（req:task-lifecycle#terminal-state-done-merge），块是注入层的第二道。



**R6 每块 ≤ 6 行**



逐轮注入，每块都付成本。常驻不等于塞满：面包屑只提供当前状态所需的

skill / step 指路；完整流程和步骤正文由项目自己的 `.specrune/workflow.md`

承载，入口技能与命令不复制一份状态路由表。



**R7 双份同步**



`core/internal/specrune/scaffold.go` 的 `DefaultWorkflowMD()` 与

`.specrune/workflow.md` 安装副本**必须逐字一致**——新装走模板、存量走文件，

两条路不同步会分裂成两种行为。



**R8 `workflow sync` 只追加缺失块**



`specrune workflow sync` 按当前文件匹配的内置模板（native / tdd）补齐缺失的

`[workflow-state:*]` 块。已有块一个字不动，重复运行不重复追加。

`--check` 缺块时退出码 1，`--dry-run` 只打印不写盘。



`update` 自动调用同一函数；`--skip-all` / `--create-new` / `update.skip` / `--force`

命中时不落盘。tdd 项目只补 tdd 自己的块，不注入 native 的 inline / mixed 块。

验证：go test ./internal/specrune ./internal/cli（R1–R8 逐条断言：skill 名、step id、task finish、completed 判断规则、canceled 块、每块行数、双份同步、sync 幂等）。



### 已知边界 {#breadcrumb-known-limits}



**块里的 skill 名不保证宿主一定唤醒。** 它提供的是稳定的匹配词，提高命中率，

但宿主是否扫 description、以及扫不扫，仍取决于宿主实现。本节只保证

「逐轮上下文里有这个名字」，不声称「skill 一定会被加载」。



**入口技能/命令与本节的 `completed` 块不再各自维护项目路由。**

入口只提示读取当前项目 `.specrune/workflow.md`；`completed` 块由该文件提供，
因此用户修改项目流程后不会留下第二份旧路由。入口通用性由流程一致性测试守护。

验证：go test ./internal/specrune（流程一致性测试）。



### 非目标 {#breadcrumb-non-goals}



- 不改 `BuildBreadcrumb` 的渲染逻辑，也不改 `DeriveWorkflowStatus`。req:task-lifecycle#terminal-state-done-merge 的

  `terminal_reachable_test.go` 已钉住可达性，本节只改**块的内容**。

- 不动 `delegatedBreadcrumbBody`（缺块时的内建兜底）——与块内容是两回事。

- 不把 `start.md` 的整张 skill 路由表搬进面包屑（见判据 1）。

- 不补 `done` 块——req:task-lifecycle#terminal-state-done-merge 已把它并入 `completed`。

- 不动 step 正文。本节改的是「块指向正文」的质量，不是正文本身。

验证：人工审阅（边界声明，不可机械判定）。



### 守护机制 {#breadcrumb-guard}



- `internal/specrune/workflow_test.go`：逐块断言 skill 名 / step id 存在，

  `completed` 块含两条判断规则，`in_progress` 块含 `task finish`，

  `canceled` 块存在且非空，每块 ≤ 6 行。

- `delegated` 块**逐字未改**的断言——它是刻意豁免的，防止后续顺手「统一风格」。

- 双份同步断言：`DefaultWorkflowMD()` 的块集合与 `.specrune/workflow.md` 一致。

- 实跑快照：`DeriveWorkflowStatus` + `BuildBreadcrumb` 对 8 个状态各自产出预期块正文。

  只测「块里有没有这个词」不够——要断言渲染出来的**产物**含它。

验证：go test ./internal/specrune（`workflow_test.go` 逐块断言与 `terminal_reachable_test.go`）。
