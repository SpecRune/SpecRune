# workflow 模板两变体与两种占位符（`internal/trellis`）

> 覆盖 workflow.md 的两个模板变体、`{task}` / `<task>` 两种形态相近但语义相反的占位符，以及
> `ValidateWorkflow` 的结构自检与必做步可达性。
> 三个 mode 与区块顺序、候选裁剪、快照 stable 判定见 req:backend/injection-chain#modes-and-blocks。

---

## 两变体 {#workflow-templates}

| | native | tdd |
|---|---|---|
| 构造函数 | `DefaultWorkflowMD()`（`scaffold.go:141`） | `tddWorkflowMD()`（`workflowtemplates.go:71`） |
| 状态块数 | **8**（含 2 个 `*-inline`） | **6**（无 `*-inline`） |
| 字符串字面量 | 需要拼接转义 | 全文件 `~~~`，不含反引号字符，是干净的 Go 原始字符串 |

**模板切换契约**（`workflowtemplates.go:9-13`）：native 写入后**必须刷新哈希**；非 native 写入后
**必须移除哈希条目**——否则 update 会静默把用户选定的变体覆盖回 native。

---

## 两种占位符：形态相近，语义相反 {#placeholders}

| 占位符 | 语义 | 处理 | 计数 |
|---|---|---|---|
| `{task}` | **待填的模板槽位** | 逐轮渲染填成 `TaskID`（`workflow.go:442`，req:breadcrumb-task-placeholder#breadcrumb-task-placeholder）。**`TaskID` 为空时保留槽位原文** | 三处副本共 **16 处**：native **6**、tdd **4**、安装副本 **6**。**6 个含槽位的块各 1 处**——`no_task` 与 `delegated` **不含**槽位（`TestSlotlessBlocksRenderUnchanged` 钉住） |
| `<task>` | **命令示例里的读法** | **不填** | 安装副本 **命中 6 行、共 7 处**。**5 处在含槽位的块内**（completed 1 + canceled 4），**另 2 处在步骤体里** |

**`<task>` 不填的理由**：填了就是改写**交付给模型的命令原文**，与「输出格式逐字一致」冲突；
模型能从首行 `Task: <id> (<status>)` 推出该代入什么。真实计数与块归属见
req:backend/disk-format#workflow-placeholders。

> **计数纪律**：`grep -c '\-task'` 之类的计数会把两者算在一起。**数 `{task}` 必须带花括号**，
> 数 `<task>` 必须带尖括号——两者命中行不重合，但 `task` 单词计数重合。

---

## `ValidateWorkflow` {#validate-workflow}

`ValidateWorkflow(w *Workflow) []string`（`workflow.go:526`）。**唯一消费方是
`ValidateProject`**（`ops.go:398`），结果**原样打印给人看，不驱动任何自动修复**。

结构自检 4 项：`## Phase Index` / 至少一个状态块 / `#### 1.0` / 每个状态块非空。

### 必做步可达性（`requiredStepReachability`，`workflow.go:552`）

req:task-workflow#validate-workflow-contract R1。

| 判据 | 行为 | 锚点 |
|---|---|---|
| `[required]` 识别 | 判据是**前缀** `[required` 而非整个字面量——native 把它包在反引号里、tdd 裸写 | `requiredStepRe`，`workflow.go:25` |
| 豁免 1 | 正文含 `specrune task create` 的步骤跳过——它结构上不可能出现在自己阶段的块里。**判据是内容不是编号**：写死 `1.0` 同样错 | `requiredStepReachability` 内 |
| 豁免 2 | 阶段不在 `phaseStatuses` 表里（`:598`）→ 无判据，`continue`。方向是**漏报，可接受**；硬报假阳性会让用户学会忽略整条检查 | 同上 |
| 引用识别 | 三种写法都认：单点 / 并列（`, & and then`）/ 区间（`- – — to through`） | `workflow.go:35` |
| `rangeCites` | 端点按**字面**计入，**插值只在同阶段**做（跨阶段 `2.1-3.1` 会造出没人写过的 `3.0`） | `workflow.go:639` |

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
