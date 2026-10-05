# 面包屑路由层：补 skill 名与 step id

父任务 `10-05-closed-loop-fixes` 的 C3（依赖 C1）。

## Goal

让逐轮注入真正能**驱动 step** 与**唤醒 skill**。现状（已核实）：7 个
`[workflow-state:*]` 块里，`specrune-[a-z]+` 匹配数 **0**、`\b[123]\.[0-9]\b`
匹配数 **0**、字面量 `required` 匹配数 **0**。

后果：宿主没有任何稳定触发词可匹配；模型无法从面包屑得知「我现在在 2.1」，
因而无法自主决定调 `--step 2.1`。唯一可用的 step 驱动路径是
`specrune context --mode phase --step N.N`，而它要求调用方**已经知道 N.N**。

## 前置：C1 已把 `completed` 变可达

C1 之后 `completed` 块真的会渲染。但**没有任何一处告诉模型怎么走到那里** ——
`in_progress` 块不说 `task finish`，于是 Phase 3 仍然只能靠用户手动跑命令进入。
本任务要补上这条转换。

## Requirements

### R1 每个块点名它该用的 skill

| 块 | 应点名 |
|---|---|
| `no_task` | `specrune-brainstorm`（无任务且需求不清时） |
| `planning` / `planning-inline` | `specrune-brainstorm` |
| `in_progress` / `in_progress-inline` | `specrune-before-dev`；agent 侧指向 implement / check |
| `completed` | `specrune-update-spec` |
| `canceled`（新增） | 无 workflow skill |

`delegated` **不改**：它是纯禁令，按设计不对应任何 step。

### R2 每个块给出 step id

块内出现形如 `1.1` / `3.3` 的编号，并给出取全文的命令
（`specrune context --mode phase --step N.N`）。这是让 `--step` 路径可被自主发现
的唯一办法。

### R3 `in_progress` 说明如何进入 Phase 3

必须点名 `task finish`——C1 之后它是 `completed` 块的唯一入口，不说就等于
Phase 3 没有自动入口。

### R4 `completed` 块必须带上 3.3 的两条判断规则

现状是块里只说「Update any spec this change made stale」，**照字面执行等于无条件改
spec**，而 3.3 正文（`:339-344`）明确禁止。必须带上前两条规则：

1. 先读目标 spec 文件，重复小节比缺失更糟
2. typo 级改动就别更新——那类噪声会让真更新更难找

（该缺陷由 `.trellis/spec/guides/test-thinking-guide.md` 的「变异不红时诊断顺序」
一路追到过，属已确认项。）

### R5 新增 `canceled` 块

C1 把 `done` 并入 `completed` 后，唯一无块的状态是 `canceled`，落
`genericBreadcrumbBody = "Refer to workflow.md for current step."` 零信息兜底。
块要说明：这是已放弃的任务，没有收尾指引；要看它用 `task show`，要开工用
`task start`（`recordStartState` 只翻 `planning`，所以 `start` 一个 canceled
任务会保留 canceled 状态）。

### R6 块要短

逐轮注入，每块控制在 ~6 行以内。**只点名与本状态相关的 skill/step**，
不做全集罗列——那是 `start.md` 路由表的职责，而那张表只在用户手动跑
`/specrune-start` 时出现。面包屑是唯一的常驻面，但常驻不等于塞满。

### R7 规格先行

`docs/需求规格.md` 新增 §38（**不扩 §36**——§36 是《终态语义重构》，把注入
契约塞进去是错位；且 §N 只追加不重排）。台账原写「扩 §36」，此处修正。

## Acceptance Criteria

> 下面两条最初写成「8 个块匹配数 > 0」，与 R2 的三块豁免**自相矛盾**
> （两条不可能同时满足）。已按 §38 R2 豁免表改准：实现与测试都以 §38 为准。

- [x] `specrune-[a-z]+` 匹配数 > 0 的块：`no_task` / `planning` /
      `planning-inline` / `in_progress` / `in_progress-inline` / `completed` 共 6 块。
      （`canceled` 只有 `specrune task show` 这类空格分隔的命令名，不匹配该正则；
      `delegated` 是纯禁令）
- [x] `\b[123]\.[0-9]\b` 匹配数 > 0 的块：`planning` / `planning-inline` /
      `in_progress` / `in_progress-inline` / `completed` 共 5 块。
      豁免 `delegated`（纯禁令）、`no_task`（Phase 1 之前）、`canceled`（已出流程），
      理由见 §38 R2 豁免表
- [x] `completed` 块含「先读目标文件」与「typo 别更新」两条规则
- [x] `in_progress` 块点名 `task finish` 作为进入 Phase 3 的入口
- [x] `canceled` 块存在且非空，且**不含**会让用户走进死路的指引
- [x] `in_progress-inline` 保留 `check.jsonl` 锚点（现状被删，inline 模式下
      check 阶段失去唯一存在依据）
- [x] 每块 ≤ 8 行
- [x] `delegated` 块逐字未改
- [ ] **双份同步**：`core/internal/trellis/scaffold.go` 模板与 `.trellis/workflow.md`
      安装副本逐字一致（新装走模板、存量走文件，两条路）
- [ ] `go build ./...` 与 `go test ./...` 全绿
- [ ] `docs/需求规格.md` §38 存在
- [ ] 面包屑实跑快照：8 个状态各自渲染出预期块

## Notes

- **不改** `BuildBreadcrumb` 的渲染逻辑与 `DeriveWorkflowStatus`。C1 的
  `terminal_reachable_test.go` 已钉住可达性，本任务只改**块的内容**。
- `delegated` 的内建兜底正文（`delegatedBreadcrumbBody`）不动——它是缺块时的
  降级，与本任务无关。
- 不把 `start.md` 的整张路由表搬进面包屑，见 R6。