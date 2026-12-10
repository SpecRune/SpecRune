# Phase 2 review 闭环：账本、fresh 复审与 green

## 契约 {#phase2-review-contract}

**R1 轮次与账本**

Phase 2 的 review 不是一次性的 check，而是由主会话驱动的循环：fresh check →
fix → fresh check。每轮 findings 记入任务目录的 `review.md`（`<task>/review.md`），
它是跨轮唯一交接物；不新增 CLI 命令，不改 task schema。

- finding 字段：id（`F1`、`F2`… 跨轮稳定、单调递增）、severity（`blocker` /
  `major` / `minor` / `nit`）、`file:line`、证据、状态。
- 状态机：`open` → `fixed`（已改，未验证）→ `verified`（fresh 轮确认）；或
  `rejected` / `deferred`（记录理由）。`reopened` 视为 `open`。`open` / `fixed`
  都不算关闭。
- 只追加：旧事件不删不改；finding 的当前状态 = 最后一条事件。`Round N` 是一次
  fresh check，fix 记录挂在 finding 下，不单独算轮。
- 账本经 `task add-context` 进入 `implement.jsonl` / `check.jsonl` 后，与其它清单文件一样受
  注入预算（req:guides/quality-guidelines 的篇幅预算节；
  `go test -run TestSpecCheckGate ./internal/specrune/`）。账本只增不减，多轮之后要把已到终态的
  finding 整段移入文件末尾的 `## 附录`，`## Findings` 只留未结案的；事件原文与顺序不变，
  只挪位置，否则门禁必红、注入时被截断（来历：任务 12-10-agent-text-budget-generic）。
- 角色不允许写文件时（如 Codex check 默认只报告），由子代理把账本内容返回主会话
  落账。

**R2 fresh 复审**

每轮先验证旧 finding（`open` / `fixed`）再找新问题；同一问题引用原 id，不新开。
finding 必须能追溯到 (a) `prd.md` 的验收标准/需求、(b) `check.jsonl` 里的规范/
指南、(c) `specrune-review` 的固定清单；追溯不到的只能是 nit，不能阻断 green。

**R3 green 判定**

一轮同时满足才算 green：

1. 是 fresh check（新派发；inline 模式为从账本出发的独立一遍）；
2. 本轮没有编辑代码、规范、任务工件或模板——`review.md` 是唯一允许的写入，写账本不使该轮
   变红；就地修过 mechanical/local 的一轮 verdict 必须为 red 并标注待下轮验证；
3. 本轮没有新的 blocker/major；
4. 账本里所有 finding 都处于终态（`verified` / `rejected` / `deferred`）；
5. check 子代理在 `Round N` 记 `Candidate: green`；主会话确认后在 `Round N`
   记最终 `Verdict: green`。check 子代理从不写最终 verdict，也不宣布任务
   green/finished。

只有主会话写最终 `Verdict` 并决定运行 `specrune task finish`。check 子代理可以
宣布某轮 red；在条件 1-4 成立时可以报 green candidate。

minor/nit 可由 reviewer 记录理由后直接 `deferred`；blocker/major 的
`rejected` / `deferred` 需用户确认。

**R4 fix 轮由 implement 执行**

fix 轮默认由 implement 子代理执行：读 `review.md` 的 open findings，逐条修复并追加
fix 记录，不自行把 finding 标为 closed；`dispatch.implement=inline` 时由主会话就地
修。下一轮 fresh check 才能关闭。check 子代理只修 mechanical/local 并标 `fixed`
（待验证），设计/判断 finding 交主会话的 fix 轮；子代理不互相派发，也不自行宣布
green；check 子代理只报 `Candidate: green|red`，最终 `Verdict` 与 `task finish`
由主会话决定。

**R5 轮次上限**

默认最多 **3 轮**。第 3 轮仍 red，主会话停止并把账本交给用户：追加预算、接受/延期剩余项、
或拆 follow-up——上限是熔断不是永久禁止。inline 模式的 fresh 新鲜度较弱，账本要标
`inline: weaker freshness`，最终 green 最好切回子代理再确认一次。

**R6 模板落地**

两套模板（native / tdd）的 Phase 编号与面包屑变体名是源码事实（`core/internal/specrune/` 的
`DefaultWorkflowMD` 与 tdd 模板），本文件不抄。要守的是三条：每个 Phase 2 面包屑变体都必须
表达 **fresh → fix → repeat**；基础块 ≤ 6 行，必做步用 `Steps 2.x-2.y` 或单点引用保证可达；
`dispatch.implement=inline` 时 fix 轮由主会话就地执行，其余由 implement 子代理执行。文案权威
在 `specrune-review` 技能，模板只承载流程与账本位置。

## 已知边界 {#phase2-review-known-limits}

**没有硬闸门。** `task finish` 不检查 `review.md`；模型仍可能跳过循环。缓解是
面包屑的「repeat until」、技能/agent 双契约、账本可审计与测试锁关键句。若实测
仍失效，再加 `task finish` 闸门（需 task schema/CLI 改动，本契约不做）。

**轮次成本。** 每轮两次派发（check + fix），3 轮上限兜底；minor/nit 可 defer，
避免 nit 绑架收尾。

**inline 新鲜度弱。** 同一会话无法获得全新上下文；账本标注 weaker freshness，
最终 green 优先切回 subagent。

## 非目标 {#phase2-review-non-goals}

- 不改 `task finish` / task schema / CLI；不做硬闸门。
- 不新增 review 专用 CLI 命令；`review.md` 是普通 markdown。
- 不新增 Spec/Standards 双轴并行 review 子代理。
- 不由 check 子代理自动派发下一轮；循环由主会话驱动。

## 守护机制 {#phase2-review-guard}

- `workflow_consistency_test.go` 的 `TestPhase2ReviewLoopContract`：
  两份模板的 review/fix 步骤正文必须含 `review.md`、fresh、green、
  `only permitted write` / `does not make the round red`、
  `no new blocker/major`、`3 review rounds`、`Candidate:`/`Verdict:`、
  状态词与「does not close」。
- `TestPhase2BreadcrumbsCarryReviewLoop`：native 四个 / tdd 三个 Phase 2
  面包屑变体都含账本、fresh、green、closed 与 `task finish`，且 ≤ 6 行。
- `breadcrumb_content_test.go` 的 `TestImplementInlineBlockFixesInSession`：
  implement-inline 块的 2.3 由主会话就地修，且块内不得再出现
  `dispatch specrune-implement`。
- `agents_consistency_test.go` 的 `TestCheckAgentsCarryReviewLoopContract`：
  五宿主源与安装副本都含账本/轮次边界，且锁定 `Candidate:`/`Verdict:` 分工
  （check 不写最终 verdict、不运行 `task finish`）；Codex 保持「默认只报告」。
- `specrune-review` 三份副本逐字节一致（现有技能副本测试）。

## 兼容与迁移 {#phase2-review-migration}

`workflow sync` 只补缺失块、不改已有块正文；存量项目通过 `specrune update` 的
三向合并（文件未被用户改过时）或 `specrune workflow --template native --force`
拿到新 Phase 2。本仓库的 `.specrune/workflow.md` 是安装副本，同批刷新并更新
`.template-hashes.json` 的 workflow 哈希（不手改哈希）。未跑过 check 的旧任务没有
`review.md`；第一轮 check 创建它，trivial 任务不受影响。
