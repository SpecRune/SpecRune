# workflow 模板两变体与两种占位符（`internal/trellis`）

> 从 [injection-chain.md](./injection-chain.md) 拆出的**纯搬运**（该文件触达注入预算上限），判据与语义一字未改；三个 mode 与区块顺序、候选裁剪、快照 stable 判定见 req:backend/injection-chain#modes-and-blocks。

## 8. 契约：workflow 模板两变体与两种占位符 {#workflow-templates}

### 两变体

| | native | tdd |
|---|---|---|
| 构造函数 | `DefaultWorkflowMD()` `scaffold.go:144` | `tddWorkflowMD()` `workflowtemplates.go:71` |
| 状态块数 | **8**（含 2 个 `*-inline`） | **6**（无 `*-inline`） |
| 字符串字面量 | — | 全文件 `~~~`，不含反引号字符，是干净的 Go 原始字符串 |

**模板切换契约**（`workflowtemplates.go:9-13`）：native 写入后**必须刷新哈希**；
非 native 写入后**必须移除哈希条目**——否则 update 会静默把用户选定的变体
覆盖回 native。

### 两种占位符：形态相近，语义相反

| 占位符 | 语义 | 处理 | 计数 |
|---|---|---|---|
| `{task}` | **待填的模板槽位** | 逐轮渲染填成 `active.BreadcrumbID(root)`（`workflow.go:516-518`，req:breadcrumb-task-placeholder#breadcrumb-task-placeholder） | 三处副本共 **16 处**：native **6**（`trellis/scaffold.go:283/296/312/325/341/351`）、tdd **4**（`trellis/workflowtemplates.go:145/162/178/189`）、安装副本 **6**（`.specrune/workflow.md:139/152/168/181/197/207`）。**6 个含槽位的块各 1 处**——`no_task` 与 `delegated` **不含**（`workflow.go:510-511` 明写「`no_task` / `delegated` 两块不含槽位」） |
| `<task>` | **命令示例里的读法** | **不填** | 安装副本实测**命中 6 行、共 7 处**（`:209` 一行 2 个）：`:202`（completed）、`:209`（canceled，2 个）、`:210`（canceled）、`:212`（canceled）、`:322`、`:392`。**5 处在含槽位的块内**（202 / 209×2 / 210 / 212 = completed 1 + canceled 4），**另 2 处在步骤体里**（`:322` / `:392`）。模板侧另有 `scaffold.go:346,353,354,356,466,536` 与 `workflowtemplates.go:184,191,192,194,230,271` |

**`<task>` 不填的理由**：填了就是改写**交付给模型的命令原文**，与「输出格式与上游
逐字一致」冲突；模型能从首行 `Task: <id> (<status>)` 推出该代入什么。

> **计数纪律**：`grep -c '\-task'` 之类的计数会把两者算在一起。
> **数 `{task}` 必须带花括号**，数 `<task>` 必须带尖括号——两者命中行不重合，
> 但 `task` 单词计数重合。
>
> **代价已经付过一次**：2026-10-05 给检查子代理的前提是「`canceled` 块含 3 处
> `{task}`」——实为 1 处 `{task}` + 4 处 `<task>`。假前提本身无害，但它让检查去核
> 「计数是否自洽」，才顺藤摸出测试注释把两种形态混为一谈。

### `ValidateWorkflow`（`workflow.go:636`）

**唯一消费方是 `ValidateProject`（`ops.go:429-433`）**，结果**原样打印给人看，
不驱动任何自动修复**。

结构自检 4 项：`## Phase Index` / 至少一个状态块 / `#### 1.0` / 每个状态块非空。

`requiredStepReachability`（`:662`，req:task-workflow#validate-workflow-contract R1「必做步可达性」）：

| 判据 | 行为 | 锚点 |
|---|---|---|
| `[required]` 识别 | 判据是**前缀** `[required` 而非整个字面量 —— native 把它包在反引号里、tdd 裸写 | `:27` |
| 豁免 1 | 正文含 `specrune task create` 的步骤跳过 —— 它结构上不可能出现在自己阶段的块里。**判据是内容不是编号**：写死 `1.0` 同样错（req:consistency#workflow-surface-consistency R2 刚重编过 Phase 3 编号） | `:668-670` |
| 豁免 2 | 阶段不在 `phaseStatuses` 表里 → 无判据，`continue`。方向是**漏报，可接受**；硬报假阳性会让用户学会忽略整条检查 | `:671-677` |
| 引用识别 | 三种写法都认：单点 / 并列（`, & and then`）/ 区间（`- – — to through`） | `:46-53` |
| `rangeCites` | 端点按**字面**计入，**插值只在同阶段**做（跨阶段 `2.1-3.1` 会造出没人写过的 `3.0`） | `:766` |
