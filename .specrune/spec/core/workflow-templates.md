# workflow 模板两变体与两种占位符（`internal/specrune`）

> 覆盖 workflow.md 的两个模板变体、`{task}` / `<task>` 两种形态相近但语义相反的占位符，以及
> `ValidateWorkflow` 的结构自检与必做步可达性。
> 三个 mode 与区块顺序、候选裁剪、快照 stable 判定见 req:core/injection-chain-impl#modes-and-blocks。

---

## 两变体 {#workflow-templates}

| | native | tdd |
|---|---|---|
| 构造函数 | `DefaultWorkflowMD()`（`core/internal/specrune/scaffold.go`） | `tddWorkflowMD()`（`core/internal/specrune/workflowtemplates.go`） |
| 来源文件 | `core/internal/specrune/scaffold.go` **10**、安装副本 `.specrune/workflow.md` **10** | `core/internal/specrune/workflowtemplates.go` **8** |
| 状态块数 | **10**（含 4 个 `*-inline`） | **8**（含 2 个 `*-inline`） |
| 字符串字面量 | 需要拼接转义 | 全文件 `~~~`，不含反引号字符，是干净的 Go 原始字符串 |

三处副本的权威块数、计数命令与 `has-count` 断言见
req:core/workflow-templates#workflow-block-counts。

### 三处副本的块数与计数纪律 {#workflow-block-counts}

**权威数字**（2026-10-21 实测，命令见下）：

| 副本 | 块数 | 含 `*-inline` |
|---|---|---|
| `scaffold.go` 的 `DefaultWorkflowMD()`（native） | **10** | 是（`planning-inline` / `in_progress-inline` / `in_progress-implement-inline` / `in_progress-check-inline`） |
| 安装副本 `.specrune/workflow.md`（native 生成物） | **10** | 是 |
| `workflowtemplates.go` 的 `tddWorkflowMD()`（tdd） | **8** | 是（`in_progress-inline` / `in_progress-check-inline`） |

**数块不能数行。** 字面量 `[workflow-state:*]` 在模板里以三种形态出现，**只有行首开块行算一个块**：

| 形态 | 计不计 | 例 |
|---|---|---|
| **开块**（行首） | **计** | 行首 `` `[workflow-state:<状态>]` `` |
| **闭块** | 不计 | `[/workflow-state:<状态>]` |
| **正文引用**（行内代码） | 不计 | 讲「面包屑会落到哪个状态」的 `` `[workflow-state:planning]` `` |

不带行首锚点的 `rg -c` 会把后两种一起算上，实测得到 **14 / 13 / 12**（按上表顺序：
scaffold.go / 安装副本 / tdd 模板）——那是「含前缀的行数」，不是块数。**两者没有固定倍数关系**：
闭块数恒等于开块数，正文引用数则随模板措辞漂移，所以「行数 ÷ 2」也不是判据。规格里曾据此写出
6 / 4 与 7 两组错误数字。**真值只能靠行首开块行数**——那个 `rg` 必须带字符类 `[a-z_-]+`：
它把 `workflowtemplates.go` 里那行行首散文 `[workflow-state:*]` 排除在外，才得到 8；只写前缀
`[workflow-state:` 加行首锚则会得到 9。

```bash
cd core && rg -n '^\[workflow-state:[a-z_-]+' internal/specrune/scaffold.go \
  ../.specrune/workflow.md internal/specrune/workflowtemplates.go
```

三个文件的块数由本节末尾的三条 `has-count` 断言判定；改完模板后跑上面那条命令，
应该复现同一组数。

**为什么单列成契约**：这份表被 `ValidateWorkflow`、`.specrune/spec/core/disk-format.md` 的
占位符契约与 req:consistency#breadcrumb-routing 的块级断言同时引用。三处数字不一致时，读取方
无从判断哪个是真值——这正是本节存在的理由。

**守护是三条 `has-count` 断言**（判据见 req:spec-assertion#spec-assertion）：每个文件里
`[workflow-state:no_task]` 的**非重叠出现次数**必须恰为 1。三条断言一起钉住三处副本都恰好
含一个 `no_task` 开块——**只断言上表的「块数」没有意义**：本节正文自己就写着 `no_task` 与
「10 / 10 / 8」，任何拿块数当字面量的断言都会数到规格文本自己，永远为真。

```assert
has-count core/internal/specrune/scaffold.go [workflow-state:no_task] 1
has-count core/internal/specrune/workflowtemplates.go [workflow-state:no_task] 1
has-count .specrune/workflow.md [workflow-state:no_task] 1
```

`has-count` 数的是**整文件字节里的非重叠子串**，没有「行首锚点」概念。所以它数不了「行首开块行」，
但**能数闭块**——每个块恰好有一条 `[/workflow-state:` 收尾，而正文引用从不带那个斜杠
（实测三份副本 10 / 10 / 8，散文里零命中）。块数就由下面三条断言钉住：

```assert
has-count core/internal/specrune/scaffold.go [/workflow-state: 10
has-count core/internal/specrune/workflowtemplates.go [/workflow-state: 8
has-count .specrune/workflow.md [/workflow-state: 10
```

**它守什么、不守什么**：加 / 删 / 改名一个块都会红（计数只看前缀，块名不参与）；而
**只开不闭**那一个位会漏——闭块数没变。那一侧由 `ValidateWorkflow` 的「每个状态块非空」
与 `workflow_consistency_test.go` 的块内容断言兜。

**为什么不干脆数开块行**：断言的语言只有字面量，写不出 `[a-z_-]+` 那种字符类。
退一步只写字面量前缀 `[workflow-state:`：在 `scaffold.go` 与安装副本里它出现 **14 / 13** 次
（多出的全是正文引用）；而 `workflowtemplates.go` 还有一行行首散文 `[workflow-state:*] blocks, …`，
前缀 + 行首锚会把它数进去得到 **9**——那个数既不是块数也不是行数。要数的对象必须
**只有它自己**（req:spec-assertion#spec-assertion-authoring）。

**模板切换契约**（`core/internal/specrune/workflowtemplates.go`）：native 写入后**必须刷新哈希**；非 native 写入后
**必须移除哈希条目**——否则 update 会静默把用户选定的变体覆盖回 native。

---

## 提示面量测与面包屑体量 {#prompt-surface-measurement}

`specrune doctor` 的 `promptSurface` 报告三类只读体量：逐轮面包屑（每个唯一
`[workflow-state:*]` 块正文去首尾空白的字节和与最大块）、受管技能主文档
（项目清单相对项目根、全局清单相对共享根）与 `.specrune/spec/**/*.md`。
口径与实现唯一落在 `core/internal/specrune/prompt_surface.go` 的 `BuildPromptSurface`；
缺失文件按零值降级，不影响 doctor 的 errors / warnings / 退出码。

面包屑是唯一每轮都注入的文本，native 三份副本（两个模板源 + 安装副本）的 10 块正文合计
上限 **3700 字节**（2026-12-17 由 4629 压到 3429，`delegated` 仍逐字锁定）；新增或改写
块文案不得回涨过上限。守护为 `TestBreadcrumbSurfaceBudget`（`prompt_surface_test.go`）。

技能主文档（11 份技能入口文档）按需加载进上下文，合计上限 **54000 字节**（2026-12-17 由
59975 压到 53183）；`.agents/skills` 全部 `.md` 的总量棘轮同步下调到 106496 字节。
守护为 `TestSkillMainDocsBudget`（`prompt_surface_test.go`）与 `TestAgentTextBudgets`
（`agenttext_gate_test.go`）；三处副本逐字节一致由既有技能副本测试守护。

验证：go test ./internal/specrune（`TestBreadcrumbSurfaceBudget`、`TestSkillMainDocsBudget`、`TestAgentTextBudgets`）。

---

## 两种占位符：形态相近，语义相反 {#placeholders}

| 占位符 | 语义 | 处理 | 计数 |
|---|---|---|---|
| `{task}` | **待填的模板槽位** | 逐轮渲染填成 `TaskID`（`core/internal/specrune/workflow.go`，req:breadcrumb-task-placeholder#breadcrumb-task-placeholder）。**`TaskID` 为空时保留槽位原文** | 处数由 req:breadcrumb-task-placeholder#task-placeholder-contract 的三条断言判定。**8 个含槽位的块各 1 处**——`no_task` 与 `delegated` **不含**槽位（`TestSlotlessBlocksRenderUnchanged` 钉住） |
| `<task>` | **命令示例里的读法** | **不填** | 安装副本 **命中 7 行**；处数由本节末尾的三条断言判定。**5 处在含槽位的块内**（completed 1 + canceled 4），**另 3 处在步骤体里**（含 `no_task` 块 1 处） |

**`<task>` 不填的理由**：填了就是改写**交付给模型的命令原文**，与「输出格式逐字一致」冲突；
模型能从首行 `Task: <id> (<status>)` 推出该代入什么。**计数与块归属的权威在本节**，
req:core/disk-format#workflow-placeholders 只是转发，不再各存一份。

处数由下面三条断言判定（`<task>` 与 `{task}` 的命中行不重合，字面量带上括号即可分开）：

```assert
has-count core/internal/specrune/scaffold.go <task> 8
has-count core/internal/specrune/workflowtemplates.go <task> 9
has-count .specrune/workflow.md <task> 8
```

> **计数纪律**：`grep -c '\-task'` 之类的计数会把两者算在一起。**数 `{task}` 必须带花括号**，
> 数 `<task>` 必须带尖括号——两者命中行不重合，但 `task` 单词计数重合。

---

## `ValidateWorkflow` {#validate-workflow}

`ValidateWorkflow(w *Workflow) []string`（`core/internal/specrune/workflow.go`）。**唯一消费方是
`ValidateProject`**（`core/internal/specrune/ops.go` 的同名函数），结果**原样打印给人看，不驱动任何自动修复**。

结构自检 4 项：`## Phase Index` / 至少一个状态块 / `#### 1.0` / 每个状态块非空。

### 必做步可达性（`requiredStepReachability`，`core/internal/specrune/workflow.go` 的 `Workflow.requiredStepReachability`）

req:task-workflow#validate-workflow-contract R1。

| 判据 | 行为 | 锚点 |
|---|---|---|
| `[required]` 识别 | 判据是**前缀** `[required` 而非整个字面量——native 把它包在反引号里、tdd 裸写 | `requiredStepRe`，`core/internal/specrune/workflow.go` |
| 豁免 1 | 正文含 `specrune task create` 的步骤跳过——它结构上不可能出现在自己阶段的块里。**判据是内容不是编号**：写死 `1.0` 同样错 | `requiredStepReachability` 内 |
| 豁免 2 | 阶段不在 `phaseStatuses` 表里（`:598`）→ 无判据，`continue`。方向是**漏报，可接受**；硬报假阳性会让用户学会忽略整条检查 | 同上 |
| 引用识别 | 三种写法都认：单点 / 并列（`, & and then`）/ 区间（`- – — to through`） | `core/internal/specrune/workflow.go` |
| `rangeCites` | 端点按**字面**计入，**插值只在同阶段**做（跨阶段 `2.1-3.1` 会造出没人写过的 `3.0`） | `core/internal/specrune/workflow.go` |

**校验与错误矩阵**

| 条件 | 结果 | 谁发现 |
|---|---|---|
| 缺 `## Phase Index` | issue 文本进返回值 | `ValidateProject` 打印 |
| 状态块为空 | issue 文本 | 同上 |
| `[required]` 步骤无人引用 | issue 文本，指向该步骤 | 同上 |
| 阶段不在 `phaseStatuses` | 跳过，不报 | 同上（漏报） |

**必测项**：每条豁免各有一个用例（**同族形态逐条列全**）——只测其中一条时，漏改的那条**必然
全绿**。见 `terminal_reachable_test.go`；模板三处副本逐字一致由 `workflow_consistency_test.go` 的
`TestInstalledCanceledBlockMatchesTemplates` 锁住。

验证：go test ./internal/specrune（`ValidateWorkflow` 必测项、`terminal_reachable_test.go` 与 `workflow_consistency_test.go`）。
