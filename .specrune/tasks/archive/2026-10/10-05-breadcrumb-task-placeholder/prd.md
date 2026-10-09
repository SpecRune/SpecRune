# 面包屑 `{task}` 占位符渲染

父任务 `10-05-closed-loop-fixes` 的 C6，案底见 `docs/需求规格.md` §24.3。

## Goal

逐轮面包屑给模型的正文里有一行没被填的模板槽位：`Active task: {task}`。渲染侧
没有替换逻辑，于是模型每轮读到的都是一个花括号占位符。把它填成真实的活跃任务引用。

## 已核实的事实

### F1 `{task}` 是纯字面量，全仓无替换逻辑

`grep '\{[a-z_]+\}'` 在 `core/internal/trellis/` 下只命中模板正文里的字面量，
**没有任何一处 `ReplaceAll` 处理 `{task}`**。三处副本共 16 处：

| 位置 | 处数 | 行号 |
|---|---|---|
| `scaffold.go`（native 模板） | 6 | `283/296/312/325/341/351` |
| `workflowtemplates.go`（tdd 模板） | 4 | `145/162/178/189` |
| `.trellis/workflow.md`（安装副本） | 6 | `139/152/168/181/197/207` |

### F2 §24.3 记的行号已过期，且块数记错

§24.3 写「五个 `[workflow-state:*]` 块」与 `scaffold.go:269/280/294/303/316`、
`workflowtemplates.go:132/145/157`。实际 native 是 **6 块**（多了 `in_progress-inline`
与 `planning-inline` 两个 inline 变体），行号全部位移（`283/296/312/325/341/351`、
`145/162/178/189`）。按 §N 只追加规则不改编号，但**锚点要就地更正**——错的锚点
比没锚点更糟，它读起来像已验证过。

### F3 渲染点唯一，且值已在手上

`BuildBreadcrumb`（`workflow.go:472`）是唯一渲染点，唯一调用方是
`cli/context.go:379`。而 `BreadcrumbInput.TaskID`（`workflow.go:447`）已经由调用方
填成 `active.BreadcrumbID(root)`。**不需要新增任何接线**——值早就在参数里。

### F4 修法是「填值」而不是「删行」，由上游对齐强制

删掉 `Active task: {task}` 那一行能同样消掉占位符，且不需要新逻辑。但那会让模板
偏离上游：本仓库把面包屑**输出格式与上游逐字一致**当硬约束（`workflow.go:458`），
且上游是 22 个平台共用一份 `workflow.md`（`workflow.go:217`）。模板偏离上游后，
本仓库对上游行为的「逐字对齐」承诺就不成立了。

**唯一自洽的修法是在渲染时填值**，模板一个字都不动。

### F5 填值后正文会与首行重复，但那是上游的重复

`BuildBreadcrumb` 首行已经输出 `Task: <id> (<status>)`（`workflow.go:501-504`）。
填了 `{task}` 之后，正文那行与首行讲的是同一件事。看着冗余，但 §F4 的约束下
「不填」比「重复」更糟——不填是给模型一个假槽位。**接受这处冗余**，不为它删行。

### F6 `TaskID` 为空时不能填空串

`no_task` / `delegated` 两个块本身不含 `{task}`，正常路径不会走到「空 TaskID +
含槽位正文」。但用户自定义 `workflow.md` 可以写出这个组合，存量仓库里就可能有。

填空串会产出 `Active task: `（尾部一个空格、读起来像渲染坏了）；留下 `{task}`
则与本条要修的缺陷同形。**取后者**：本仓库的降级哲学是「刻意让降级可见，不猜内容、
不静默跳过」（`workflow.go:415`）。空 `TaskID` 时原样保留槽位，让它自己显形。

### F7 `{developer}` 是同族不同产物，本任务不碰

`scaffold.go:575` 的 `+-- {developer}/` 同样是没被填的槽位，同样没有替换逻辑。
但它在 **workspace `index.md` 模板**里，不在面包屑渲染路径上，产物、渲染时机、
替换值的来源全不同。把它并进来会让变更边界从一个渲染点扩到两个。

**记为同族欠账**，不在本任务修。

## Requirements

### R1 在 `BuildBreadcrumb` 里填值

渲染正文时把 `{task}` 替换成 `in.TaskID`。替换发生在 `FilterPlatform` 之后、
写进 builder 之前（`workflow.go:511` 附近），这样平台标记块的分切不会把槽位带回来。

**不新增参数、不改调用方**（F3）——`TaskID` 已在参数里。

### R2 三处副本都不改

模板一个字都不动（F4）。16 处字面量保持原样，只在渲染时填值。`.trellis/workflow.md`
的安装副本同理——它是存量仓库的读取来源，改它反而会让存量与模板不一致。

### R3 空 `TaskID` 时保留槽位

`in.TaskID == ""` 时不做替换，原样输出 `{task}`（F6）。这条要有独立用例，不能靠
「正常路径测不到」蒙混。

### R4 更正 §24.3 的过期锚点

F2 那批行号就地改对，块数从「五块」改成「6 块（native）/ 4 块（tdd）」。
**不改 §N 编号**——更正事实不是重排。

### R5 规格先行

`docs/需求规格.md` 新增 §42：记录填值契约、空 `TaskID` 的选择及其理由、接受
首行冗余的裁决。

### R6 守护测试

一条断言：**渲染结果里不含 `{task}`**。这是本缺陷的直接反面，按状态逐块跑
（`planning` / `in_progress` / `completed` / `canceled` 与两个 inline 变体），
而不是只跑一个状态——只测一个正是 D1 漏掉的成因（台账 N15）。

## Acceptance Criteria

- [ ] 有活跃任务时，六个状态块与两个 inline 变体的渲染结果都不含字面量 `{task}`，
      正文里的任务引用是真实的 `active.BreadcrumbID(root)` 值
- [ ] 模板与安装副本的 16 处字面量**逐字未变**（R2 的回归断言）
- [ ] 空 `TaskID` 时 `{task}` 原样保留，有独立用例（R3）
- [ ] `no_task` 与 `delegated` 的渲染结果逐字不变（F6 的反向断言）
- [ ] §24.3 锚点已更正为实际行号，块数写对（R4）
- [ ] `docs/需求规格.md` §42 存在（R5）
- [ ] `go build ./...`、`go test ./...`、`task lint` 全绿

## Non-Goals

- 不删模板里的 `Active task: {task}` 行（F4：破坏上游逐字对齐）
- 不改 `BuildBreadcrumb` 的输出格式与首行（F5：接受冗余）
- 不动 `{developer}` 槽位（F7：同族不同产物，另立欠账）
- 不碰 `scaffold.go:575` 所在的 workspace `index.md` 生成链路
- 不改 `docs/需求规格.md` §24.3 的编号与结论方向（只更正事实性锚点）

## Notes

- 本任务与台账 N15–N18 无交集，那四条已在 C5（`13798ab`）内修掉。
- C6 是台账里最后一行未完成项（C1–C5 均已完成），修完台账 AC「C1–C6 全部完成」
  才成立。
- 上一任务 `10-05-start-revives-canceled` 的分支是
  `feature/start-revives-canceled`。本任务**不要**续用那个分支——那条已归档，
  按分支纪律另开 `feature/breadcrumb-task-placeholder`。
