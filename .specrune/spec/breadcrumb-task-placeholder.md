# 面包屑 `{task}` 槽位的填值契约

> 从 [injection-chain.md](./injection-chain.md) 拆出的**纯搬运**（该文件触达注入预算上限），判据与语义一字未改；核心机制、逐轮预算分档与主题优先装配见 req:injection-chain#injection-core-mechanisms。

## 面包屑 `{task}` 槽位的填值契约 {#breadcrumb-task-placeholder}

### 背景 {#task-placeholder-background}

req:injection-runtime#shell-ticket-incidental-findings 记的缺陷：`workflow.md` 的块正文里有字面量 `Active task: {task}`，而
渲染侧没有任何替换逻辑，于是逐轮注入给模型的是一个没被填的花括号占位符。
本节关闭它。req:injection-runtime#shell-ticket-incidental-findings 的过期锚点与错记的块数已就地更正（编号未动）。

值本来就在手上：`BreadcrumbInput.TaskID` 由唯一调用方
`internal/cli/context.go` 填成 `active.BreadcrumbID(root)`，不需要新增接线。

验证：人工审阅（背景说明）。

### 裁决记录 {#task-placeholder-decision}

| # | 决策点 | 选定 | 否决项与代价 |
|---|---|---|---|
| 1 | 填值还是删行 | **填值，模板一个字都不动** | 删掉 `Active task: {task}` 那一行同样能消掉占位符且不需要新逻辑，但会让模板偏离上游——面包屑输出格式与上游逐字一致是硬约束，而上游是 22 平台共用一份 `workflow.md`。模板一偏离，本仓库对上游行为的逐字对齐承诺就不成立了 |
| 2 | 值填进哪个位置 | **`FilterPlatform` 之后、写进 builder 之前** | 更早的位置（如取块后立刻填）会让槽位在平台标记块分切之前就消失；分切按整行处理，填值时机混进来只会多一处需要推理的耦合 |
| 3 | 空 `TaskID` 怎么办 | **原样保留 `{task}`** | 填空串会产出 `Active task: `（尾部一个空格、读起来像渲染坏了）。保留槽位与本仓库「刻意让降级可见、不猜内容、不静默跳过」的哲学一致（同 `genericBreadcrumbBody`）：让槽位自己显形，用户看得见并去修 `workflow.md` |
| 4 | 正文与首行重复怎么办 | **接受这处冗余** | 首行已有 `Task: <id> (<status>)`，正文那行讲的是同一件事。看着冗余，但裁决 1 的约束下「不填」比「重复」更糟——不填是给模型一个假槽位 |

验证：人工审阅（裁决记录）。

### 契约 {#task-placeholder-contract}

**R1 在 `BuildBreadcrumb` 里填值。** 替换发生在平台标记块分切之后、正文写进
builder 之前：`strings.ReplaceAll(body, "{task}", in.TaskID)`，仅在
`in.TaskID != ""` 时执行。**不新增参数、不改调用方**——`TaskID` 已在参数里。

**R2 模板与安装副本都不改。** 三处副本（native 模板 / tdd 模板 / 安装副本
`.specrune/workflow.md`）里的 `{task}` 字面量**逐字保留**，逐处的处数由本块的
规格断言判定（req:spec-assertion#spec-assertion）。安装副本是存量仓库的读取来源，
改它反而会让存量与模板不一致。

```assert
has-count core/internal/specrune/scaffold.go {task} 8
has-count core/internal/specrune/workflowtemplates.go {task} 6
has-count .specrune/workflow.md {task} 8
```

**R3 空 `TaskID` 时保留槽位。** 不替换、不填空串，原样输出 `{task}`（裁决 3）。
这条要有独立用例，不能靠「正常路径测不到」蒙混：`no_task` / `delegated` 两块
本身不含槽位，但用户自定义 `workflow.md` 可以写出「空 TaskID + 含槽位正文」
这个组合。

### 已知边界 {#task-placeholder-known-limits}

**填值后正文与首行讲同一件事**（裁决 4）。这是上游模板的结构决定的，本仓库
选择承担而不是改模板。

**同族的 `{developer}` 槽位不在本节范围内。** `scaffold.go` 里 workspace
`index.md` 模板的 `+-- {developer}/` 同样没被填，但它在另一条渲染路径上——
产物、渲染时机、替换值的来源全不同。并进来会把变更边界从一个渲染点扩到两个，
**记为同族欠账，另立任务**。

**`<task>` 是另一种形态，不在 R1 的替换范围内。** `completed` / `canceled` 块的
命令示例里另有 `<task>` 形态的引用（三处副本同形，逐处口径见
[workflow-templates.md](core/workflow-templates.md) 的表），R1 只替换
`{task}`，所以这些 `<task>` 填值后仍是原样交给模型。两点记录：其一，**R2 的
断言只数 `{task}`、不含 `<task>`**，`{task}` 每块恰好一处；其二，`<task>` 与
`{task}` 不是同一个东西——前者是上游命令示例里写给人看的读法（模型能从前一句的
`Task: <id>` 推出该填什么），后者是渲染槽位。本节不裁决要不要替换它，**先记为
边界**；真要替换是另一个决策（会改变交付给模型的命令原文），不在 R1/R2 内。

验证：人工审阅（已知边界）。

### 守护机制 {#task-placeholder-guard}

- **逐块而非逐状态**：`planning` / `in_progress` / `completed` / `canceled`
  与四个 inline / 混合变体各自一条用例，断言渲染产物里不含 `{task}` 且带出了真实的
  任务引用。只测一个状态正是台账 N15 记的成因：同族形态只测一个成员，其余成员漏改必然全绿。
- **模板未变的回归断言**：三处副本各自的 `{task}` 字面量**逐字未变**（逐处处数
  由本块的规格断言判定，见 R2），且槽位行原文被钉住。这条守的是**另一种修法**——
  把整行删掉同样能让渲染产物干净，但会让模板偏离上游；有了它那种修法会当场变红。
- **`no_task` / `delegated` 的反向断言**：整块渲染产物逐字等于「首行 + 模板块
  正文」，且任务引用不得进正文。刻意传非空 `TaskID`——无条件往正文插引用的
  错误写法只在这个组合下才现形。
- **空 `TaskID` 的独立用例**：槽位原样保留，且断言**不是**被填成空串
  （`Active task: ` 是反向特征）。

验证：go test ./internal/specrune（`TestSlotlessBlocksRenderUnchanged` 与逐块用例）。
