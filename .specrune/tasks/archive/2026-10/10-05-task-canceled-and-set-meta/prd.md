# 任务取消态与 set-meta 用法自纠错

> 2026-10-05 用户实测反馈两项缺陷。本任务一次收口，因为它们共用同一处收敛点
> （`taskSetField` / `set-status` 的参数校验与状态语义），拆成两个任务会让
> 「状态词表改到一半」的中间态被提交。

## Goal

两件事：

1. **状态词表加 `canceled`** —— 一个任务被放弃后，当前只能删目录或谎称
   `completed`，两者都破坏可追溯性。加一个语义正确的取消态，并让「归档」
   不再抹掉它。
2. **`set-meta` 拒绝错误参数形态** —— 用户误以为键值要写成 `K=V` 单串（与
   `task create --meta K=V` 同形），结果 `probe_key=probe` 被当成键名、空值
   被静默写入，命令还打印成功。

## 事实核对（实测，非推断）

| 事实 | 位置 |
|---|---|
| 状态白名单四值，无取消态 | `core/internal/trellis/task.go:18-30` |
| `IsTerminalStatus` 同时驱动两件事：写 `completedAt` + 清会话指针 | `ops.go:202`、`ops.go:231` |
| `ArchiveTask` **无条件**写 `status=completed` + `completedAt=今天` | `store.go:909-910` |
| `MY TASKS` 只过滤 `done`（不滤 `completed`、无取消态） | `sessionctx.go:229` |
| `set-meta` 只校验 `key==""`，不校验 value，键名允许含 `=` | `cli/task.go:1021-1024`、`trellis/ops.go:151-154` |
| `create --meta` 用的是 `K=V` 单串 | `cli/task.go:162-168` |
| `statusLabel` 走兜底分支，`canceled` 原样显示，无需改 | `cli/cli.go:462-476` |
| `task list --status` 是纯字符串比对，不校验白名单 | `cli/task.go:408` |
| `status` 是 fork（Rust 客户端）直读的键，加词表值属跨语言契约 | `.trellis/spec/backend/disk-format.md:66`、反例 `:149` |

## 裁决记录（已与用户逐条对齐）

| # | 决策 | 选定 | 否决项与代价 |
|---|---|---|---|
| 1 | `canceled` 与「完成」的关系 | **独立状态，不算完成** | 否决「算终态进 `IsTerminalStatus`」：子任务进度 `[2/3 done]` 会把取消的子任务算作已完成，数字失真 |
| 2 | 归档如何处理 `canceled` | **归档不覆盖已终止状态** | 否决「归档仍写 completed」：取消态只能滞留活跃树，list 噪声大；否决「加 `--keep-status`」：把「归档是否改语义」变成每次都要决策的项，agent 易漏传 |
| 3 | 未归档 `canceled` 的可见性 | **从 `MY TASKS` 过滤，`task list` 保留** | 否决「两处都保留」：每会话都往 agent 上下文注入已死任务；否决「两处都过滤」：取消任务在活跃树里完全隐形，只能靠 `--status canceled` 找 |

## Requirements

### R1 `canceled` 是独立状态，不是完成

- `taskStatusWhitelist` 扩为五值：`planning / in_progress / completed / done / canceled`。
- `IsTerminalStatus` **不加** `canceled`——它继续只表示「完成」，驱动
  `completedAt` 写入与子任务进度计数。
- **新增** `IsUnboundStatus`（`canceled ∨ completed ∨ done`），专门驱动
  「解除全部会话指针」。这是本任务唯一的新增概念：解绑与完成是两件事，
  现在被 `IsTerminalStatus` 兼职了。
- 写 `canceled` → `completedAt` 置空（未完成就不留完成日期，可逆优先），
  但**必须清全部会话指针**。否则会话会继续往一个已取消的任务注入上下文，
  正是 `ops.go:228-230` 注释警告的半截状态。
- 取消原因走 `set-status --note`，不新增 `canceledAt` 字段（YAGNI：`notes`
  行已带日期，且 `--note` 追加语义已满足）。
- `set-status` 的非法值报错**一次列出全部五个可用值**（§14.2 自我纠错契约）。

### R2 归档不覆盖已终止状态

- `ArchiveTask` 仅在任务处于**活跃态**（`planning` / `in_progress`）时写
  `status=completed` + `completedAt=今天`。
- 已是 `completed` / `done` / `canceled` 的任务：保持原状态，`canceled`
  的 `completedAt` 保持空。
- 理由：归档强制写 `completed` 的初衷是「不让活跃态悬空」（见 `store.go:912-913`
  报错文案）。`canceled` 同样是合法终止态，覆盖它等于销毁信息。
- **不在此处清指针的时机上做文章**：指针清理仍在路径移动前统一执行
  （`store.go:960`），取消态任务归档后指针同样被清。

### R3 `MY TASKS` 过滤 `canceled`，`task list` 保留

- `sessionctx.go:229` 的过滤条件从 `t.Status != StatusDone` 改为
  `!IsUnboundStatus(t.Status)`。
- 顺带修一个既有不一致：`completed` 任务现在会出现在 MY TASKS 里（只滤了
  `done`）。改成 `IsUnboundStatus` 后与 `canceled` 待遇一致。
- `task list` 不加过滤——用户需要看到待归档的取消任务。

### R4 `set-meta` 参数校验

- **缺值报错**：只给 `<任务> <键>` 时报 UsageError（退出码 2），错误文本
  给出正确形态 + 一个例子。当前静默写入空串。
- **键名含 `=` 报错**：`K=V` 是 `task create --meta` 的形态，`set-meta` 是
  位置参数形态，两者不一致是可预期的混淆源。报错文本直接点明这个区别，
  而不是只说「非法键名」。
- 错误文本形态（§14.2：一次报错即可自我纠正）：
  ```
  用法: specrune task set-meta <任务> <键> <值>
    例: specrune task set-meta 09-26-rate-limit owner @alice
    注意: 键与值是两个独立参数；K=V 是 task create --meta 的形态
  ```
- 校验放在 `requireRepo` **之前**，与 `taskSetStatus` 一致——用法错误必须以
  退出码 2 报出，不能被「这里不是 SpecRune 项目」的环境错误抢答
  （`task.go:1035-1036` 已有此先例与理由）。

### R5 帮助与文档同步

- `task set-status` 帮助文案的状态清单加 `canceled`（`cli/task.go:125`）。
- 组帮助与根帮助的 `set-meta` 条目补参数形态说明。
- 需求规格追加 **§35**（§N 只追加、不重排；当前最大为 §34）。
  §4.2 词表与 §15.2 白名单**原地更新**并标注 §35 追记（它们描述的是当前
  事实，不是历史）。
- `disk-format.md` 的 `status` 行同步（fork 直读的跨语言契约，
  `disk-format.md:149` 的反例明确要求先改这里）。

## Acceptance Criteria

- [x] `task set-status <任务> canceled` 写入 `status=canceled`、`completedAt`
      为空、清全部会话指针、**不**影响子任务进度计数（父任务 `[2/3 done]`
      不因取消的子任务而变成 `[3/3]`）。
- [x] `task set-status <任务> <非法值>` 的报错文本含全部五个可用值，退出码 2。
- [x] 归档 `canceled` 任务：状态保持 `canceled`、`completedAt` 为空、目录移入
      `archive/<月>/`、指针被清。
- [x] 归档 `planning` / `in_progress` 任务：仍写 `completed` + 今天（既有行为不变）。
- [x] 归档已 `completed` 的任务：状态保持 `completed`（不再被无脑覆写，但值相同）。
- [x] `MY TASKS` 不含 `canceled` 与 `completed` 任务；`task list` 仍列出
      未归档的 `canceled` 任务；`task list --status canceled` 能筛出它。
- [x] `task set-meta <任务> <键>` 报 UsageError、退出码 2、**不碰盘**，错误文本
      含正确形态与 `K=V` 的区别说明。
- [x] `task set-meta <任务> <含=的键> <值>` 报 UsageError、退出码 2、不碰盘。
- [x] `task set-meta <任务> <键> <值>` 正常落盘。
- [x] `specrune task help` 含 `canceled`；帮助一致性测试（`help_test.go`）全绿。
- [x] `go test ./...` 全绿；`go vet ./...` 无告警。
- [x] 需求规格 §35 写入，`disk-format.md` 的 `status` 行同步。

## check 通道结论

查出并已修的一个**真缺陷**：初版只把「缺任务引用」前移到 `requireRepo` 之前，
`=` 键名与缺值两条校验仍留在其后——在非仓库目录下它们报的是环境错误而非退出码 2，
正是本任务要消灭的那类「环境错误抢答」。守护它的测试只测了缺引用，所以全绿通过
（PRD「风险」节预判的「测试太弱抓不住 bug」兑现了）。已把三条校验一并前移，
并补纯空白键名用例（此前落到 `ops.go` 兜底，退出码 1 而非 2）。

规格侧四处补正：§15.2 的决策表、「终态即解绑」段、「完成日期跟随状态」段与 §15.4
守护机制仍写「四值 / 仅终态解绑」，与代码直接矛盾，已按该文件既有惯例原地更新
（`~~旧~~ **新**` + §35 追记，编号未动）。§35.3 的归档判据由「等于 planning /
in_progress 的白名单」改如实描述 `!IsUnboundStatus`——§4.2 允许任意字符串作
status，`blocked` 这类自定义态同样是「在手工作」，按白名单措辞读会得出相反结论。

**R5 的根帮助项裁决为不改**：根帮助 `cli.go:219` 是纯签名块，且**从不显示
`--meta K=V`**——混淆源（K=V 形态）根本不出现在那一块，加旁注会与整块风格相斥。
组帮助已补「键与值是两个独立参数」。

## 非目标

- 不做状态转移图校验（§15.3 已排除，可逆优先）。
- 不新增 `canceledAt` 字段——取消原因走 `--note`。
- 不新增 `task cancel` 命令——`set-status canceled` 已是通路，加命令只是别名。
- 不改 `task start` / `task finish` 行为，不改 `workflow.md` 模板。
- 不做 did-you-mean 近似建议（§14.3 已排除）。
- 不为 fork 客户端改代码（本仓库无 fork 源码）；`disk-format.md` 与需求规格
  的同步是 fork 侧的**前置条件**，由 fork 侧跟进。

## 风险

- **`IsTerminalStatus` 与新谓词的语义漂移**：`IsTerminalStatus` 的注释必须
  写明它只管「完成」，且 `IsUnboundStatus` 是唯一管解绑的地方。否则下一个
  改状态词表的人会把 `canceled` 顺手加进 `IsTerminalStatus`，进度计数立刻失真。
