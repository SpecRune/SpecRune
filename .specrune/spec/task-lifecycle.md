# 任务生命周期

## 任务状态终结通路（task set-status）

> 已拆到 req:task-set-status-pathway#task-set-status-pathway。

---

## task create 的 slug 必须显式传入：废除缺省 Slugify 推导 {#task-create-slug-required}

### 契约 {#slug-explicit-contract}

- `--slug` 必填：删掉「从标题推导 slug」的兜底；为空即报错，文案给出 `--slug <ascii-slug>` 示例并说明标题不用于推导（非 ASCII 推导会得空串）。
- 显式路径的校验全部保留（拒绝路径分隔符 / `..` / MM-DD 日期前缀，且校验发生在任何写入之前）——只废推导，不动校验。
- 推导函数随之删除（唯一调用点消失），req:architecture#disk-key-guard 对它的守护对象不复存在；req:architecture#disk-key-case-mapping 其余裁决（小写映射纪律等）不受影响、不回改。
- 引导面示例一律带 `--slug`：task 帮助、根帮助、init 下一步提示、两份模板的 no_task 面包屑与 1.0 步骤、start 命令资产、brainstorm 技能。
- 安装副本随模板同提交更新（本仓 `.specrune/workflow.md` 由 native 模板生成）。
- req:architecture#disk-key-contract 的「空串守卫保持现状」与本节冲突时以本节为准；req:architecture#disk-key-case-mapping 原文不回改。

验证：go test ./internal/cli ./internal/specrune（`TestTaskCreateSlugRequired` 与引导面示例断言）。

### 非目标 {#slug-explicit-non-goals}

不做拼音/音译等非 ASCII slug 生成；不改 `task rename` 校验、目录名格式与日期前缀规则；不迁移存量任务目录；不给 `--slug` 补字符集白名单校验。

验证：人工审阅（边界声明，不可机械判定）。

---

## 任务取消态与 `set-meta` 参数自纠错 {#task-cancel-and-setmeta}

### 裁决记录 {#cancel-decision-record}

| # | 决策点 | 选定 | 否决项与代价 |
|---|---|---|---|
| 1 | `canceled` 与「完成」的关系 | **独立状态，不算完成** | 算终态会让子任务进度把取消算作完成，数字失真 |
| 2 | 归档如何处理 `canceled` | **归档不覆盖已终止状态** | 归档仍写完成会让取消态消失；加 flag 把「归档是否改语义」变成每次要决策的项，易漏传 |
| 3 | 未归档 `canceled` 的可见性 | **从 MY TASKS 过滤，`task list` 保留** | 两处都保留则每会话注入已死任务；都过滤则只能靠 `--status canceled` 找 |

验证：人工审阅（裁决记录）。

### 契约 {#cancel-contract}

**`canceled` 是独立状态**

- 写入口白名单为五值（req:task-set-status-pathway#set-status-contract）。
- `IsTerminalStatus` 不含 `canceled`（它只回答「什么算完成」，驱动完成日期与子任务进度计数）。
- `IsUnboundStatus` **仅 `canceled`**，是唯一管会话解绑的谓词。解绑触发条件是「不会再需要上下文」= 归档或取消，完成不解绑（req:task-lifecycle#terminal-state-done-merge）。
- 写 `canceled` → 完成日期置空（没做完不留完成日期，可逆优先），但必须清全部会话指针（否则会话继续往已放弃任务注入上下文）。
- 取消原因走 `set-status --note`，不新增 `canceledAt` 字段；非法值报错一次列出全部五个可用值（req:cli-contract#cli-discovery-contract）。

**归档不覆盖已终止状态**

- 归档仅在任务不处于 `canceled` 时写 `completed`，且仅在完成日期缺失时写今天——状态判据与日期判据分开。不是「等于 planning / in_progress」的白名单：任意字符串都算在手工作，归档时一律收敛成 `completed`，缺失或自定义状态（如 `blocked`）同理。
- 已是 `completed` / `done` / `canceled` 的保持原状态，`canceled` 的完成日期保持空——归档是唯一该长期保留该信息的时刻，覆盖它等于销毁信息。
- `core/internal/specrune/store.go` 归档与 `core/internal/specrune/rename.go` 改名都在移动前核实会话指针指向的实际目录，移动成功后再处理这些指针。归档清除绑定，改名让绑定跟随原任务。移动失败时保留原指针，核实后另行改绑的指针不能被覆盖。
- 旧指针也要核对。目录拼写大小写不同，只有在指向同一物理目录时才视为别名。另一任务复用原名后，原会话不得因此绑定到新任务。可选回执的规则见 req:core/disk-format#workflow-receipts。
- 取消、归档和改名必须能处理关联的会话指针。无法枚举会话、读取指针、获得必要的互斥或更新绑定时，操作必须报告失败。否则其他会话恢复任务或复用旧目录名时，先前的操作可能记到新绑定上。单独丢失可选观察记录不阻止这些操作。来源为 `12-26-workflow-receipts`。

**MY TASKS 过滤，`task list` 保留**

- MY TASKS 过滤条件为 `IsActiveTask`（非终态且非未绑定状态）——它是「在手工作」清单，已完成与已取消的都不是；顺带修掉原条件只滤 `done` 导致 `completed` 混入的不一致。不能用「非未绑定状态」——那会把 `completed` 混回清单。
- `task list` 不过滤（用户要看到待归档的取消任务）；`--status canceled` 是纯字符串比对。

**`set-meta` 参数校验**

- 缺值 / 空值 / 纯空白值 → 用法错 2；键名含 `=` → 用法错 2（`K=V` 是 `task create --meta` 的形态）。错误文本一次说清键与值是两个独立参数并点明 `K=V` 属 create 形态（req:cli-contract#cli-discovery-contract）。
- 校验一律放在仓库定位之前（与 set-status 同纪律）：用法错误必须退出码 2，不能被环境错误抢答。值本身含 `=` 合法，只有键名不许带。

验证：go test ./internal/cli ./internal/specrune（`TestTaskSetStatusCanceledUnbindsWithoutCompleting`、`TestTaskArchivePreservesCanceled`、`TestMyTasksExcludesCanceledAndCompleted`、`TestSetMetaRejectsAmbiguousForms`）。

### 已知边界 {#cancel-known-limits}

已归档的 `canceled` 子任务会被算作已完成：子任务进度对「不在活跃状态表里的子任务」（即已归档）按已完成计，这是既有约定（归档移出范围不让父任务进度倒退）；要改需给状态表补归档侧数据，属独立重构。

验证：人工审阅（边界声明，不可机械判定）。

### 非目标 {#cancel-non-goals}

不做状态转移图校验（req:task-set-status-pathway#set-status-non-goals）；不新增 `canceledAt`；不新增 `task cancel`；不改 `start` / `finish` 行为与 workflow 模板；不做近似建议（req:cli-contract#cli-discovery-non-goals）；不让同族 setter 接受 `K=V` 形态；不为 fork 客户端改代码（`disk-format.md` 同步是 fork 侧前置条件）。

验证：人工审阅（边界声明，不可机械判定）。

### 守护机制 {#cancel-guard}

两个谓词的区别只能靠断言钉住（错并进前者数字失真，错漏出后者继续注入，两边都不报错）；`set-status canceled` 一次写全（状态 / 完成日期空 / 备注 / 解绑）、归档保持原状态、回归护栏让归档 planning / in_progress 仍写完成日期；断言 MY TASKS 排除而 `task list` 仍列出；`set-meta` 的六种误用各一条用例且用法错误早于仓库定位（只测缺值会让另一条路径漏网）；状态词表在测试里写死不复用生产清单；归档落点断言走 `ArchiveDestinationFor` 不手拼路径。

验证：go test ./internal/specrune/status_predicate_test.go 与 go test ./internal/cli/task_canceled_test.go（`TestTaskSetStatusCanceledUnbindsWithoutCompleting` 等）。

## 终态语义重构：`done` 并入 `completed` 与解绑解耦 {#terminal-state-done-merge}

### 裁决记录 {#terminal-decision-record}

| # | 决策点 | 选定 | 否决项与代价 |
|---|---|---|---|
| 1 | `completed` 块够不着怎么办 | **修可达性，不搬家** | 把 Phase 3 指引挪进会话级技能或 coding 阶段块：前者层级错配、后者把收尾提示注入整个实施期 |
| 2 | `done` 怎么处理 | **写侧删除，读侧保留** | 保留作别名：词表永不收敛；直接删读侧：老仓库含 `done` 的任务进度计数倒退 |
| 3 | 解绑的触发条件 | **归档或取消，不是「完成」** | 沿用「终态即解绑」正是缺陷成因；终态不解绑且不管归档：未归档的完成任务永久注入上下文 |
| 4 | 完成日期被归档覆盖 | **仅当缺失时才写** | 用「非未绑定状态」判日期会把首次完成日期覆盖成归档当天 |

验证：人工审阅（裁决记录）。

### 契约 {#terminal-contract}

**核心不变量**：解绑的触发条件是「这个任务不会再需要上下文」= **归档或取消**，而不是「它完成了」。由此得两阶段收尾：`task finish`（转 `completed`、**留指针**）→ `task archive`（移目录成功后清指针）。收尾技能早已是这个两段形状，缺的只是 `finish` 少转状态那一半；且模板把 `session record` 放在 `task archive` 之前（归档会清掉会话指针，记录写入时便解析不到活跃任务）。

**`done` 并入 `completed`**：写入口白名单四值（planning / in_progress / completed / canceled）；`set-status done` → 用法错 2，错误文本一次列出四值；`IsTerminalStatus` 保留 `done`（老仓库仍算完成）、展示仍折叠成 completed；读侧本就不校验任意字符串状态。

**`IsUnboundStatus` 收窄为仅 `canceled`**：继续是唯一管解绑的谓词；`completed` / `done` 写入后不清指针；归档清理按 req:task-lifecycle#cancel-contract 执行，与任务状态无关。

**三个谓词各答一个问题**：`IsTerminalStatus` 算不算完成、`IsUnboundStatus` 要不要清指针、`IsActiveTask`（非终态且非未绑定）是不是在手工作，别混用。

**`task finish` 转状态且保留指针**：写 `status=completed` 并补完成日期；不清会话指针（指针存活才有 completed 面包屑，Phase 3 才回得来）；幂等（重复调用不覆盖已有完成日期）；写盘失败必须报错退出，不静默成功（req:task-set-status-pathway#set-status-contract）；目标为 `canceled` 时拒绝并报错（finish 把它翻回 completed 等于销毁「被放弃」的信息）。CLI 契约变更：`--json` 字段 `cleared` 改名为 `completed` 且语义反转（`false` 表示没有活跃任务可标记），`previousRef` / `warnings` 不变，消费脚本需同步；默认人读文案压成一行，保留指针的提示移到 `--verbose` 与 help，行为不变，文案不得说「已清除」。

**首次完成日期不可变**：三个写入方（`FinishTask`、`ArchiveTask`、`SetTaskStatus`）统一为仅当完成日期缺失或为空时才写今天；终态回退到 in_progress 时仍置空（可逆优先），因此「完成 → 回退 → 再完成」得到新日期。

验证：go test ./internal/specrune ./internal/cli（`TestFinishMakesCompletedBreadcrumbReachable`、`terminal_reachable_test.go` 与 `status_predicate_test.go`）。

### 已知边界 {#terminal-known-limits}

未归档的 `completed` 任务会持续注入 completed 面包屑直到归档——这是「已完成、待归档」的合法状态，指引正是此刻该做的事；显式接受该代价，若噪声过大正确收口是批量归档而不是让已完成任务静默解绑（那会退回缺陷）。手工把 `task.json` 改成 completed 并保留指针同样能触发该块，是读侧宽松的副作用，不构成漏洞。

验证：人工审阅（边界声明，不可机械判定）。

### 非目标 {#terminal-non-goals}

不改 workflow 模板内容、不动面包屑校验、不改收尾技能；不给 `done` 做别名映射、写入兼容层或近似建议；不改 `task start`；不动面包屑占位符（req:injection-runtime#shell-ticket-incidental-findings）。

验证：人工审阅（边界声明，不可机械判定）。

### 守护机制 {#terminal-guard}

三个谓词的反差靠断言钉住（两边都不报错）；**端到端注入断言是最关键一条**：`task finish` 后必须断言状态派发返回 completed **且**面包屑产出 completed 块正文——只测函数返回值等于重犯缺陷（函数返回正确但注入仍是 no_task），落在 `core/internal/specrune/terminal_reachable_test.go`；完成日期不可变回归（finish 两次、finish 后 archive、已带日期直接 archive 三者保持首次值）；`set-status done` 退出码 2 且错误文本列四值不含 done；老仓库 `status: "done"` 读成 completed、父任务进度计数不倒退；写盘失败分支（`core/internal/specrune/store.go`）已实现但**没有自动化测试**（跨平台造不出写失败，chmod 在 Windows 不阻止写入，假绿比没测更坏），此缺口显式记下，要补得先给写入层加接缝。

验证：go test ./internal/specrune ./internal/cli（`terminal_reachable_test.go`、`status_predicate_test.go`）。

## 收尾提交随任务 PR 落地 {#wrapup-rides-the-pr}

收尾的三笔提交（工作提交、会话记录、归档）属于同一条任务分支、同一份 PR，在它**合并之前**完成。合并是人的动作：代理最多 push 与开 PR，不执行合并、不向 base 合并或 push。

### 契约 {#wrapup-contract}

- **归档**：当前分支 == 任务的 `base_branch` 而任务记着另一工作分支 → `task archive` 拒绝（收尾提交会直接进 base）。两条出路：切回工作分支，或 `--skip-branch-validation` 明确放弃约束。分支已删除不改变判据——那正是要拦的形状。
- **会话记录**：同一条件 → 不自动提交：记录落盘、`status` 改成 `Pending`、命令非零退出（与「被 gitignore 拦住」同一处置）；回到工作分支重跑同一 session 即收敛。
- **归档提醒**：任务有 `meta.pr_ref` 时不提示 `task tracker push`（issue 由 PR body 的 `Closes` 在合并时关闭，收尾时远端必然还开着）。
- **工作流文本**：`workflow.md` 的 Phase 3 与收尾技能必须写出上述顺序；没有远端 / PR 流程的项目省略 push 与开 PR，收尾提交仍在任务分支上。

验证：go test ./internal/cli ./internal/specrune（归档分支拒绝与记录 Pending 断言）。

### 已知边界 {#wrapup-known-limits}

判据只看 `branch` / `base_branch` 两个字段（任务从未记录分支时由 `task start` 的既有校验提醒）；纯本地直提仓库（两字段相同）由既有拒绝处理，不属本节范围。

验证：人工审阅（边界声明，不可机械判定）。

## 附录

> 来历、权衡与实测记录；判据与契约在正文，锚点位置未变。

### 背景与裁决 {#slug-explicit-background}

旧默认路径由标题推导 slug，非 ASCII 标题得空串再由守卫报错；而所有引导面示例都不写 `--slug`，模型照抄示例，中文标题必然多一次失败往返。裁决：slug 是必填输入，修复走引导而不是更好的推导，缺省推导整体废除。

验证：人工审阅（历史记录）。

### 背景 {#cancel-background}

2026-10-05 实测两项缺陷：任务没有取消态（放弃只能删目录或谎称完成，污染进度与过滤数字）；`set-meta` 的参数形态与 `create --meta` 不一致（缺值静默写空、键名可含 `=`、文案不说清键值分界），命令打印成功而数据已错。同批收口。

验证：人工审阅（历史记录）。

### 背景 {#terminal-background}

2026-10-05 闭环审计查出两缺陷：`completed` 面包屑结构性不可达（状态只从会话指针得出，而两条写 completed 的路径都在同一次调用内清指针，`finish` 从不写状态），使必做的 spec 更新与提交步骤在正常流程里执行率为 0；`done` 是与 completed 无任何行为差异的重复状态（零使用）。同批收口以终态语义为收敛点。

验证：人工审阅（历史记录）。
