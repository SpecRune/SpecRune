# 任务状态终结通路（task set-status）

> 从 [task-lifecycle.md](./task-lifecycle.md) 拆出的**纯搬运**（该文件触达注入预算上限），判据与语义一字未改；slug 必填、取消态与 set-meta、终态语义见 req:task-lifecycle#task-cancel-and-setmeta。

## 任务状态终结通路（task set-status） {#task-set-status-pathway}

验证：go test ./internal/cli ./internal/specrune（set-status 命令面与状态断言）。

### 背景 {#set-status-background}

> **本节是 2026-10-05 的现状描述，已被 req:task-lifecycle#terminal-state-done-merge 与 req:task-lifecycle#task-cancel-and-setmeta 改变**：
> `task finish` 现在写 `completed` 并**保留**指针（第四个写入者），解绑只由 `IsUnboundStatus`
> （当前仅 `canceled`）决定。以下正文保留为历史，现行契约见 req:task-set-status-pathway#set-status-contract。

状态的写入者只有三个：`create` → `planning`、`start` → `in_progress`、`archive` → `completed`
（req:injection-chain#task-state-machine-binding）。**`done` 没有任何写入者**，读侧（子任务进度计数、MY TASKS 过滤）却都认它；
`notes` 字段同样只有 `create` 置空一处，没有任何写入口。`task finish` 只清会话指针、
不改状态——这与上游 `after_finish ≠ a status change` 的约定一致，但帮助文案写
「完成当前活跃任务」，与实际行为不符。

会话身份并非总可得（拿不到身份时 `task current` 返回 `(无)`），依赖活跃指针的写路径
覆盖不了这类场景；`set-branch` / `set-scope` / `set-meta` 族按任务引用写、不依赖身份，
是可对齐的先例。于是「置终态 + 记备注 + 解绑会话」此前只能手改 task.json。

验证：人工审阅（背景说明）。

### 契约 {#set-status-contract}

**命令面**

- `specrune task set-status <任务> <状态> [--note <文本>] [--json]`，**不新增其他命令**。
- 与 `set-branch` / `set-scope` / `set-meta` 同族：按任务引用解析（收敛点同为
  ResolveTaskDir），纯本地读写 task.json、不触发 `after_*` 钩子、
  不依赖会话身份，没有身份的终端照常可用。
- 人读输出 `✓ status = <状态>`，真有会话指针被清时追加一行提示（没清就不打印）。
- `--json` 输出 `status / completedAt / clearedPointers / notes / warnings` 五个字段
  （`update` / `uninstall` / `set-branch` / `set-base-branch` / `set-scope` / `set-meta`
  六处「声明即死」的 `--json` 已删除，同族只余本命令的 JSON 契约；护栏已扩到声明点——
  声明 `--json` 的函数必须有读点，flags 原样下传的路由器须进具名豁免名单
  （`json_style_test.go`））。

**取值白名单**

- **取值白名单：`planning` / `in_progress` / `completed` / `canceled` 四值**
  （`canceled` 于 req:task-lifecycle#task-cancel-and-setmeta 追记加入；`done` 于
  req:task-lifecycle#terminal-state-done-merge 并入 `completed`、从**写入口**删除，读侧仍兼容）。
- 非法取值与缺状态参数都是 UsageError（退出码 2），且错误文本**一次列出全部四个可用值**
  （req:cli-contract#cli-discovery-contract 的自我纠错要求：一次报错即可自行纠正）。
- **不做状态转移图校验**：完成态与 `canceled` 都可直接设回 `in_progress`，可逆优先。
- 白名单只约束**写入口**；读侧仍兼容任意 status 字符串（req:injection-chain#task-state-machine-binding 原文不动）。
- `canceled` 的联动（解绑但不写 `completedAt`、归档不覆盖、MY TASKS 过滤）见 **req:task-lifecycle#task-cancel-and-setmeta**。

**备注追加**

- `--note` 追加进 task.json 的 `notes` 字段（字符串），**绝不覆盖已有内容**：
  字段已有内容时换行接续，每条形如 `- [YYYY-MM-DD] <text>`。
- `--note` 可随任意状态值使用；空文本不追加。不做 note 专用命令。

**解绑只由 `IsUnboundStatus` 决定**

- 解绑条件是「这个任务不会再需要上下文」，**不是「它完成了」**：写入 `canceled` 时解除
  **所有**指向该任务的会话指针，按 req:task-lifecycle#cancel-contract 处理解绑失败，并回报被清数量；
  写入 `completed` **不清指针**——`completed` 面包屑靠指针存活才渲染得出来
  （req:task-lifecycle#terminal-contract、req:task-lifecycle#terminal-state-done-merge）。
- 写入 `planning` / `in_progress` 不触碰指针；已解绑的不会被自动恢复，需要重新绑定。
- **req:task-lifecycle#task-cancel-and-setmeta 追记**：解绑条件由 `IsTerminalStatus` 改为 `IsUnboundStatus`——写入
  `canceled` 同样解除全部指针（它不再是在手工作），但它不写 `completedAt`、不计入
  子任务进度。「解绑」与「完成」从此是两个谓词回答的两个问题（req:task-lifecycle#cancel-contract）。

**完成日期跟随状态**

- 写终态 → `completedAt` = 今天，**已有值不覆盖**（首次完成日期不可变，
  req:task-lifecycle#terminal-state-done-merge）；写 `planning` / `in_progress` → `completedAt` 置空。
- 置空是为了可逆：把任务从终态拉回进行中时不留脏日期。
- **req:task-lifecycle#task-cancel-and-setmeta 追记**：写 `canceled` 与写 `planning` / `in_progress` 同归「置空」——没做完
  就不留完成日期（req:task-lifecycle#cancel-contract）。

**与 finish / archive / start 的分工**

| 命令 | status | completedAt | 会话指针 |
|---|---|---|---|
| `task finish` | → `completed`（对 `canceled` 拒绝并报错） | 缺失时才写今天 | 保留绑定（清理由 `archive` 负责） |
| `task archive` | → `completed`（`canceled` 保持原状） | → 今天，**已有值则不覆盖**（req:task-lifecycle#terminal-state-done-merge 追记） | 清全部指向该任务的指针 |
| `task set-status` | 四值之一（`done` 并入 `completed`） | 终态→缺失时才写今天；非终态与 `canceled`→空 | 仅 `canceled` 清全部指针（走收窄后的 `IsUnboundStatus`） |
| `task start` | `planning` 与 `canceled` → `in_progress`（后者自动追加留痕） | 不改 | 绑定本会话 |

- `task start` 对**其它**状态不改写 status（与上游一致）。**`canceled` 的捡回是唯一例外**：单跑
  `task start` 即把状态翻回 `in_progress` 并往 `notes` 追加 `- [YYYY-MM-DD] 从 canceled 捡回`
  （req:task-workflow#start-revives-contract R1/R2）。
- **重启路径按目标状态分两种**：`canceled` **不需要** `set-status`，直接 `task start`——
  这正是回收窄前那条「先 `set-status … in_progress` 再 `task start`」组合的取代者。
  `completed` 尚无捡回分支，仍需先 `set-status <任务> in_progress` 再 `task start`；它是
  折中路径而非契约的一部分（`set-status` 不绑指针，单跑后面包屑仍落 `no_task`），
  要不要把 `completed` 也纳入捡回另开任务裁决。
- `task finish` 转 `completed` 并**保留**绑定；两段式收尾（`finish` 留指针 → `archive` 清指针并移目录）
  是新契约（req:task-lifecycle#terminal-state-done-merge、req:task-lifecycle#terminal-contract）。
- 同步 req:cli-contract#cli-self-discovery-contract 自发现：`taskSubcommands` 与组帮助、顶层 usage 任务段同时加入 `set-status`。

验证：go test ./internal/cli（`task_set_status_test.go` 与 `task_canceled_test.go` 的契约矩阵断言）。

### 非目标 {#set-status-non-goals}

- 不做 `note` 独立命令（备注是 `set-status` 的附带参数）；
- 不做 did-you-mean / 编辑距离近似建议（req:cli-contract#cli-discovery-non-goals 已排除，同一理由：清单与参数形态
  本身就是最短纠错路径）；
- 不做状态转移图校验；
- **不改 `task finish` 的行为，不新增 `task start` 的入口**——`canceled` 捡回已在
  req:task-workflow#start-revives-contract 落地，本节只描述它、不重新定义；不改 workflow.md 模板；
- 本命令纯进程内、不新增任何跨进程方法面；不迁移存量任务数据。

验证：人工审阅（边界声明，不可机械判定）。

### 守护机制 {#set-status-guard}

- `internal/cli` 的 set-status 端到端用例：`completed` 一次写全（status / completedAt /
  notes）且**不解绑**、`canceled` 一次写全（含解绑）、`notes` 连续追加两行且首条原文完好、
  白名单报错（非法值与缺参各一，断言错误文本含全部四个可用值——
  req:task-lifecycle#task-cancel-and-setmeta 追记后词表为 `planning` / `in_progress` / `completed` / `canceled`）、裸 `--note` 拒绝
  （裸标志 / `--note=` / 后跟另一选项三态，
  UsageError + 退出码 2 + 不碰盘——吞参会静默丢备注）、`in_progress` 复原
  （completedAt 清空）、无会话身份仍可写、`--json` 五字段契约
  （status / completedAt / clearedPointers / notes / warnings，且不混人读文案）。
- `internal/cli` 的帮助一致性测试（清单驱动）：`set-status` 进入 `taskSubcommands` 后，
  「帮助覆盖全部子命令」与「未知子命令报错列出全部子命令」两类断言自动生效，
  清单加项而帮助漏改先红。

验证：go test ./internal/cli（端到端用例与帮助一致性测试）。
