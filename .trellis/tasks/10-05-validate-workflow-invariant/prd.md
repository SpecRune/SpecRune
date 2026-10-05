# ValidateWorkflow 落实面包屑必做步不变量并纠正失实注释

父任务 `10-05-closed-loop-fixes` 的 C5（依赖 C3、C4，两者均已完成）。

## Goal

`ValidateWorkflow` 的注释宣称它在校验「每个 `[required]` 步骤都必须在其所属阶段的
面包屑块里被提到」，实际函数里**没有任何一行代码做这件事**。注释说谎比没有注释更糟：
读者（和后续维护者）会以为这条不变量有人守着，于是新加 `[required]` 步骤时不再考虑
逐轮通道能不能驱动到它。本任务让注释与实现对齐——要么真正实现这条不变量，要么把它
从注释里删掉，不能留着一句空话。

## 已核实的事实

### F1 注释宣称的不变量完全未实现

`core/internal/trellis/workflow.go:555` 的 `ValidateWorkflow` 只检查 4 件事：

| 检查 | 判据 |
|---|---|
| `## Phase Index` 存在 | `strings.Contains(w.Text, ...)` |
| 有 `[workflow-state:*]` 块 | `len(w.AvailableStates()) == 0` |
| 有 `#### 1.0` 步骤 | `w.Step("1.0") == ""` |
| 每个块非空 | `strings.TrimSpace(w.StateBlockText(s)) == ""` |

函数体内**没有任何代码**解析 `[required]` 标记，也没有把步骤与面包屑块做比对。
注释（`:550-554`）说的却是「校验的是上游用测试钉死的那条不变量：每个
`[required · once]` 步骤都必须在其所属阶段的面包屑块里被提到」。

### F2 注释提到的消费方已不存在

注释首句写「供控制台展示」。HTTP API 已随 v0.4.0 删除，仓库内无 `console` 相关代码。
`ValidateWorkflow` 的唯一调用方是 `ValidateProject`（`ops.go:274`），后者由
`specrune task validate`（`cli/task.go:948`）调用。

### F3 零测试覆盖

`ValidateWorkflow` 与 `ValidateProject` 均无任何测试。C4 新写的
`workflow_consistency_test.go` 断言的是**模板正文**满足 §38 标准，并没有调用这两个
校验函数——即「校验器自己没被校验过」。

### F4 naive 实现会产生假阳性（关键）

注释那句不变量的字面表述**直接实现是错的**。实测两份模板：

| 步骤 | 标记 | 逐轮通道 | 面包屑块提及？ |
|---|---|---|---|
| `#### 1.0 Create task` | `[required · once]` | 建任务**之前** | ❌ 两份模板的 `planning` 块都没提它 |
| `#### 1.1` / `1.3` / `1.4`（native） | required | Phase 1 | ✅ `planning` 块 |
| `#### 2.1` / `2.2`（native） | required | Phase 2 | ✅ `in_progress` 块 |
| `#### 3.2` / `3.3`（native） | required | Phase 3 | ✅ `completed` 块 |

`1.0` 是 `[required · once]`，但它**结构上不可能**出现在 `planning` 块里：那一刻任务
还不存在，逐轮通道给的是 `no_task` 块（那里才写 `specrune task create`）。任何
「required 步骤必须出现在其阶段块内」的检查都会把 `1.0` 报成缺陷——**对两份模板都是
假阳性**。这正是「注释里的不变量没有经过实现检验」的典型后果：它听起来合理，实际
自相矛盾。

### F5 tdd 用区间写法引用步骤

native 逐个写 `Step 2.1` / `Step 2.2`；tdd 写 `Steps 2.1-2.3`（区间，`:163`）外加
单列的 `Step 2.4`。匹配器必须处理区间展开，否则 tdd 的 2.2/2.3 会被漏掉。

### F6 `#### 1.0` 硬编码不是跨模板缺陷（更正台账预期）

台账写「检查 `#### 1.0` 硬编码单模板编号」。实测两份模板**都有** `#### 1.0 Create
task`（native `:258`、tdd `:211`），Phase 1 起点编号一致，所以这不构成 C4 那类跨模板
冲突。它是**对具体编号的脆弱假设**：模板若重编 Phase 1 编号，检查会误报。不是本次的
主要缺陷，一并说明以免被当成 C4 同类问题。

## Requirements

### R1 先定契约，再定实现

「每个 required 步骤必须被提到」这条不变量**需要一个能站得住的表述**，否则实现即错。
候选表述（需裁决，见 Open Questions）：

- **A（推荐）**：每个 `[required]` 步骤必须被**某块**提到，且该块对应的状态与步骤所属
  阶段一致；**建任务步（1.0）豁免**，理由是它执行时任务尚不存在，逐轮通道是 `no_task`。
- B：只检查 `[required · once]`（注释原文的字面范围），不管 repeatable。
- C：承认这条不变量不可实现，删掉注释里的宣称，改为如实描述现有的 4 项检查。

### R2 按模板参数化，不复制两份断言

`ValidateWorkflow` 跑在**用户实际的 `workflow.md`** 上（`LoadWorkflow` 读盘），而用户
可能装的是 native 或 tdd。所以：

- 守护测试必须**按模板参数化**跑两份，不能只测 native——C4 的 D1 就是只测一份漏掉的。
- 匹配器必须同时处理单点引用（`Step 2.1`）与区间引用（`Steps 2.1-2.3`，F5）。

### R3 纠正两处失实描述

- 注释的「供控制台展示」改为如实描述消费方：`specrune task validate`。
- 注释宣称的未实现不变量按 R1 裁决改写。

### R4 给校验器自己加测试

`ValidateWorkflow` / `ValidateProject` 目前零覆盖（F3）。至少要有：四类现有检查各一
条、豁免项在两份模板上都不报、真实缺陷能被报出（F4 的假阳性用例**必须**在测试里钉
住，否则这条豁免会被后人「顺手删掉」）。

### R5 规格先行

`docs/需求规格.md` 新增 §40。这是行为变更（校验器会新增/移除一类检查），必须先改规格。

## Acceptance Criteria

- [x] R1 的表述已裁决并写进 §40；实现与该表述逐条对应
- [x] `1.0`（建任务步）在两份模板上都不被报成缺陷，且这条豁免有测试钉住
- [x] 区间写法（`Steps 2.1-2.3`）被正确展开——tdd 的 2.2/2.3 不漏
- [x] 同一份断言跑过 native 与 tdd 两份模板（参数化，非复制）
- [x] 一条**真实**的「required 步骤未被提到」能被报出来（不能只有豁免的正例）
- [x] 注释不再提「控制台」，改为如实描述 `specrune task validate`
- [x] `go build ./...`、`go test ./...`、`task lint` 全绿
- [x] `docs/需求规格.md` §40 存在

实施中新增（同属「注释说谎」这一类，故并入 AC）：

- [x] **并列写法** `steps 2.1 and 2.2` 能被识别（native 的 `in_progress-inline` 块
      的实际写法）。初版只认 `step`/`steps` 后紧跟的第一个编号，两份模板当时都绿
      是因为 base 块恰好单独写了 `Step 2.2` 兜住——**偶然耦合**，与 C4 的 D1 同形
- [x] 引用形态有**独立**守护，不依赖「两份模板恰好都绿」
- [x] 未知阶段（Phase 4+）不被误报成缺陷（初版 `phaseStatuses` 返回 nil，
      `slices.Contains(nil, …)` 恒 false ⇒ 必然误报）
- [x] `ValidateProject` 有端到端用例——证明新检查**真的到达** `specrune task validate`
      的输出，而不只是函数内部自洽

## Non-Goals

- 不改 `BuildBreadcrumb` / `DeriveWorkflowStatus`——§36/§38 已钉住
- 不改 `PhaseIndex()` 输出结构（§39 已裁决）
- 不重编号模板——§39 R2 已定「两个模板步骤数不同是设计使然」

## Open Questions（需裁决）

**Q1：这条不变量按哪种表述落地（R1 的 A / B / C）？**

我的推荐是 **A**：它是唯一既覆盖真正会出事的场景（`[required]` 步骤在逐轮通道里
不可达）、又不产生假阳性的表述。代价是要维护一条豁免规则，且「阶段 ↔ 状态」的映射
（Phase 1 ↔ `planning`、Phase 2 ↔ `in_progress`、Phase 3 ↔ `completed`）要写进代码——
而 C4 刚证明硬编码编号/映射是缺陷源头，所以这张映射表需要写明理由与失效时的症状。

选 C（删注释）成本最低、零风险，但放弃一条对 C4 成果（面包屑路由层）真正有价值的守护。

## Notes

- 本任务曾用 `--allow-empty-context` 跳过 Phase 1 激活，属流程违规，已退回补齐。
- C4 的教训直接适用：**注释里的断言必须先验证再写进代码**。F4 就是没验证的下场。