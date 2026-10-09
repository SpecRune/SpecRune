# 流程表面一致性：编号、跨模板路由、死链、门槛归属

父任务 `10-05-closed-loop-fixes` 的 C4（依赖 C1、C3）。

## Goal

修掉流程表面之间**互相矛盾**的地方。核心是一个跨模板缺陷：`continue.md` 是**共享
命令**，却硬编码了只有 native 才成立的 step 编号。

## 现状（已核实）

| # | 缺陷 | 位置 | 后果 |
|---|---|---|---|
| D1 | **tdd 的面包屑块是旧形式** —— 无 skill 名、无 step id、写着「Update any spec this change made stale」 | `workflowtemplates.go` 的 `tddWorkflowMD()` | **C3 的范围缺口**。C3 只改了 native 模板。tdd 仍存在「块教一件正文禁止的事」这个缺陷 |
| D2 | native Phase 3 编号 `3.2/3.3/3.4/3.5`，**缺 3.1** | `scaffold.go` | `--step 3.1` 静默返回空串、退出码 0 |
| D3 | **`continue.md` 硬编码 native 编号** `3.3 → 3.4 → 3.5` | `assets/commands/continue.md:34-35` | 启用 tdd 时，3.3 是 Wrap-up、3.4/3.5 不存在 → **spec update 与 commit 两个 gate 被静默跳过，且不报错** |
| D4 | `start.md:93` 指向 workflow.md 里不存在的 anti-rationalization 小节 | `assets/commands/start.md:93` | 死链，且它是整张 skill 路由表的**页脚**，污染 5/5 skill 的可信度 |
| D5 | `start.md:34` 声称 `--mode phase` 给「step list」，但 PhaseIndex 输出段（`:84-228`）内 `####` 数为 **0** | `assets/commands/start.md:34` | 半死引用 |
| D6 | `done`/`canceled` 是合法 status 但三个 command 的路由分支全缺 | `assets/commands/{start,continue}.md` | 落零信息兜底 |
| D7 | 「激活任务前先问用户确认」只活在 `continue.md:30-31`，**不在 workflow.md 真值层** | — | 只读 breadcrumb + workflow.md 的 AI 永远学不到 |
| D8 | `workflow.md` step 1.0 声称「建任务即激活」——**绑定是尽力而为**，裸 shell 无会话身份时不绑（`store.go:650` 的 `!NoStart && ContextKey != ""`）。⚠️ 初稿据 N1 判为「不绑」，**该前提已按一手代码证伪** | `scaffold.go` step 1.0 | 措辞把条件说没了；模型会以为建完必有指针 |
| D9 | `workflow.md` 归档描述漏 `canceled` 例外与「日期不覆盖」。⚠️ 初稿判为「C1 后 archive 不再翻状态」，**与实现相反**——`store.go:951` 仍写 `completed`（`canceled` 除外），§36 改的是 `completedAt` 仅缺失时才写 | `.trellis/workflow.md` + `finish-work.md` | 陈旧描述；`finish-work.md` 最可能归档 canceled 任务，教错代价最大 |

## Decisions（已定）

**编号策略：给 native 补 3.1，而不是让 tdd 迁就 native。**
native Phase 3 改为 `3.1 Debug retrospective / 3.2 Spec update / 3.3 Commit /
3.4 Wrap-up`——两个模板都连续无洞。native 之所以缺 3.1，是因为它在 tdd 的
`3.1/3.2/3.3` 基础上插入了一个步骤却没重排。**两个模板的步骤数不同是设计使然**
（tdd 把 Phase 2 压成 TDD 循环 2.1-2.4，native 是 2.1-2.3），因此：

**跨模板路由策略：`continue.md` 不再硬编码编号，改为按步骤标题/职责描述。**
编号由**各模板自己的面包屑**提供（per-template，可以不同）；共享命令按标题
指路（template-agnostic）。这是唯一自洽的分工。

## Requirements

### R1 同步 tdd 模板的面包屑块到 §38 标准

tdd 的 7 个块补上与 native 同等的 skill 名 / step id / `task finish` 入口 /
判断规则。**这是 C3 的缺口，由本任务补齐**（§38 已声明「delegated 豁免」，
tdd 的 delegated 同样豁免）。

tdd 的编号用它自己的：`3.1 Spec update / 3.2 Commit / 3.3 Wrap-up`。

### R2 native Phase 3 重编号为 3.1–3.4

连带更新：`scaffold.go` + `.trellis/workflow.md` 的 Phase 3 正文、面包屑块里
C3 写的 `Step 3.3/3.4/3.5`、以及 `finish-work.md` 里若有的编号引用。
`#### 3.1` 补上 Debug retrospective。

### R3 `continue.md` 改为按标题路由

把 `3.3 (spec update) → 3.4 (commit) → 3.5 (wrap up)` 改为不含编号的描述
（「spec update 那步」/「commit 那步」/「归档那步」）。编号由当前模板的面包屑提供。

### R4 修 `start.md` 两处引用

- `:93` 死链：改指真实存在的内容（`## Phase Index` 或删掉该句）。
- `:34` 半死引用：要么让 PhaseIndex 真的输出 step 列表，要么改掉「step list」这个
  说法。**取后者**（改 `PhaseIndex()` 输出会扩大注入体积，而它的消费者只有
  这一个命令——为一句措辞改渲染逻辑不划算）。

### R5 补 `done`/`canceled` 路由分支

`start.md` / `continue.md` 的路由表加上这两个状态。注意 C1 已把 `done` 并入
`completed`，所以路由上 `done` 应与 `completed` 同归。

### R6 确认门槛搬进真值层

「激活任务前先问用户确认」写进 `workflow.md` 的 step 1.4 正文，`continue.md`
改为引用而非独持。

### R7 修 D8 / D9 两处失实描述

- `workflow.md:237` 改为如实描述 `task create` **不**绑定会话（绑定靠 `task start`）。
- `workflow.md:381` 改为如实描述 C1 之后的 archive 行为。

### R8 规格先行

`docs/需求规格.md` 新增 §39。编号重排属于行为变更，**必须先改规格**。

## Acceptance Criteria

- [ ] tdd 的 7 个块含 skill 名与 step id（编号用 tdd 自己的）
- [ ] native Phase 3 编号连续无洞：`3.1/3.2/3.3/3.4`
- [ ] `scaffold.go` 与 `.trellis/workflow.md` 块正文逐字一致（8/8）
- [x] `continue.md` 路由表**不含旧式绑定** `→ step **N.N**`（实测 0 处）
      > 初版 AC 写成「全文不含 `N.N`」，与实现冲突：说明段必须举例说明
      > 「为什么去编号」（native `3.2-3.5` vs tdd `3.1-3.3`），否则读者
      > 无从理解这个反直觉的设计。回归的形态是**粗体绑定**不是说明文字，
      > 故断言收窄到绑定式。
- [x] `start.md` 不再引用 anti-rationalization
- [x] `start.md` 不再声称 `--mode phase` 给 step list
- [x] `done`/`canceled` 在 `start.md` 与 `continue.md` 均有路由分支
- [x] 「先问用户确认」出现在**两份模板**的激活步正文（native 1.4 / tdd 1.3）
- [x] 模板不再声称「建任务必然绑定会话」，且写明无会话身份时静默降级
      > 初稿 AC 写成「不再声称绑定会话」——**前提已证伪**：`CreateTask` 确实
      > 绑（`store.go:650`），只是尽力而为。照原 AC 改会把条件从描述里删掉。
- [x] 归档描述带 `canceled` 例外与「`completedAt` 不覆盖」
      > 初稿 AC 写成「不再声称 archive 翻状态为 completed」——**与实现相反**
      > （`store.go:951` 仍翻，§36 只改了日期规则）。真缺陷是漏了例外与日期。
- [ ] `go build ./...` 与 `go test ./...` 全绿
- [x] `docs/需求规格.md` §39 存在
- [x] 每个模板的每条 `Step N.M` 引用在本模板正文有对应标题（§39.6 新增）
- [ ] `task lint` 零、`go fix -diff` 无未处置命中

## Notes

- **不改** `PhaseIndex()` 的输出结构（见 R4 取舍）
- **不改** `BuildBreadcrumb` / `DeriveWorkflowStatus` —— §36 已钉住可达性
- 不动 `{task}` 占位符（C6 范围，§24.3 已有案底）
- tdd 的 `delegated` 块同样豁免，与 native 一致（§38 判据 5）
- **D8/D9 两条前提是错的**（读一手代码后纠正，见 §39.1 的教训）。后续任务再从
  父台账的二手观察直接抄「某处描述与实现不符」时，先读实现。
- 断言比对前**剥掉反引号**：native 正文用行内代码，tdd 模板是 Go 原始字符串、
  一个反引号都不能有——断言写死反引号等于逼实现违反约束。