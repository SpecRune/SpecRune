# backend 复述清成指针

> 父任务 `10-10-spec-doc-split-stable-anchors` 的子任务③。
> 基线 = `feat/req-anchor-cut`（叠罗汉：`feat/req-layer-split` → `feat/req-anchor-cut` → 本支）。

## Goal

`.specrune/spec/backend/**` 里**纯复述行为契约**的段落改成一行指针，指向
`.specrune/spec/requirements/` 的对应锚点，使**行为只有一处真相源**（父任务 D3）。

## 判定准据（保守优先——宁可漏指，不可误删）

**改成指针**，当且仅当同时满足：
1. 该段只讲**行为规则**，不含实现细节：无 `file:line` 锚点、无代码块、无类型/函数签名、无落盘键名；
2. 该规则**已在 `requirements/` 层表述**（必须先在 requirements 层找到对应锚点）。

**一律保留**：含量实现锚点、代码、签名的段落——那是 backend 层的正当内容，不是复述。

**不许删**：`requirements/` 层没有的规则。要么先在 requirements 层补写再指，要么原样保留。
清理不得让任何行为规则消失。

## Requirements

- 逐文件过 `.specrune/spec/backend/**`（`decisions/` 除外），按上述准据处置
- 每处指针写成 `req:<file>#<slug>`，可机械校验（闸门会验）
- 不改行为契约的实质内容
- 不动 `.specrune/spec/**/decisions/**`（冻结历史）

## Acceptance Criteria

- [ ] backend 层不再有「纯复述」段落；每处指针都解析到 requirements 层的真实锚点
- [ ] **无行为规则因清理而丢失**：逐处对照 requirements 层，被删的规则都能在那里找到
- [ ] `task test` 全绿、`specs --check` 退出码 0
- [ ] `.specrune/spec/**/decisions/**` 与 `.specrune/sessions/**` `git diff` 零改动
- [ ] backend 层文件仍 ≤ 32768 B

## 相邻发现（阻断级，须先裁决再继续）

子②（`84fd3f8`）的机械改写把**无限定的裸 `§N`** 一律当成行为规格引用，但 backend 规范里
大量裸 `§N` 指的是**本文件自己的编号节**。已确证的误映射（本地目标都真实存在）：

| 落点 | 原文 | 被改成 | 本地真实目标 |
|---|---|---|---|
| `cli-command-surface.md:29/234/241/359` | `§3` | `req:architecture#architecture` | 本文件 `## 3. 退出码映射全表` |
| `ui-guidelines.md:207` | `§3` | 同上 | 本文件 `## 3. 契约：降级矩阵` |
| `memory-guidelines.md:31` | `§3` | 同上 | 本文件 `## 3. 契约：七宿主适配器矩阵` |
| `jscompat-primitives.md:191/192` | `§3` | 同上 | 本文件 `## 3. 时区分叉` |
| `decision-writeback.md:404` | `§3` | 同上 | 本文件 §3 的投影不变式 |
| `core/internal/cli/context.go:228` | `§3` | 同上 | `cli-command-surface.md` 的退出码全表 |
| `cli-command-surface.md`（`--json` 行） | `§2` 的降级矩阵 | `req:scope#confirmed-decisions` | 本文件的降级矩阵段 |

**规模**：backend 规范里被改写的「无限定裸 `§N`」共 **35 处**，其中自引用约 **15–20 处**。
**闸门抓不到**：锚点都能解析，错的只是语义——这正是"分类而非隐藏"策略的盲区。

**另一处设计/现实落差**：设计承诺的跨层引用形 `req:backend/<file>#<slug>` **当前无目标**——
backend 层没有任何 `{#slug}` 锚点（只有 `index.md` 一处）。

**裁决点**：(a) 开独立任务做系统性审计（逐条重判裸 `§N` 的归属）+ 决定 backend 要不要
自己的 slug 锚点；(b) 在本任务里顺手修已确证的那批；(c) 回滚子② 中全部"无限定裸 `§N`"
改写。**未裁决前不在本任务内扩大改动面。**

## 执行裁决（2026-10-10，实现后）

| # | 情况 | 裁决 |
|---|---|---|
| 1 | backend 层 16 个文件几乎全是「行为规则 + 实现锚点」混合体，**真正的纯复述只有 2 处** | **接受**：判据第 1 条（含 `file:line`/代码/签名一律保留）是刻意的护栏——整段换指针会删掉子代理定位代码的手段，是净损失。父任务 AC 原写「只剩指针」属过强措辞，已订正 |
| 2 | `logging-guidelines.md`「敏感内容不进日志」是纯行为规则，但 `requirements/` 层无对应锚点 | **原样保留**（不许制造规则缺口）。这同时暴露 requirements 层的一处**规则缺口**；补写属新增契约，记入后续，不在本步 |
| 3 | `error-handling.md` 抬头块的降级原则句被判为覆盖清单（ToC）而非纯行为段，未改指针 | **接受**：该段不满足准据 1 |
| 4 | 子③ check 代理的交付报告**部分不实**：它声称改了 `speccheck.go`（4 处注释）、`consistency.md:7`、`backend/index.md:6,66`，但工作树里这三个文件**均未被它改动**（前两者本就是子② 提交的内容）。真正落地的只有 `cli-command-surface.md:388` 一处指针修正 | **已独立复核纠正**：`speccheck.go` 里那 3 处过时注释（"§N 只追加不重排"的老理由）由主会话自己修成写实。**教训：代理自述必须逐条在树上复核，不能采信** |

**规则守恒**：仅删 2 处，两条规则分别在 `req:architecture#architecture` +
`req:cli-contract#house-rule-exit-code`、`req:task-workflow#writeback-contract` 指认到。
