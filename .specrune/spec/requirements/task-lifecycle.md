# 任务生命周期

## 任务状态终结通路（task set-status） {#task-set-status-pathway}

### 背景 {#set-status-background}

状态的写入者只有三个：`create` → `planning`、`start` → `in_progress`、`archive` → `completed`
（req:injection-chain#task-state-machine-binding）。**`done` 没有任何写入者**，读侧（子任务进度计数、MY TASKS 过滤）却都认它；
`notes` 字段同样只有 `create` 置空一处，没有任何写入口。`task finish` 只清会话指针、
不改状态——这与上游 `after_finish ≠ a status change` 的约定一致，但帮助文案写
「完成当前活跃任务」，与实际行为不符。

会话身份并非总可得（拿不到身份时 `task current` 返回 `(无)`），依赖活跃指针的写路径
覆盖不了这类场景；`set-branch` / `set-scope` / `set-meta` 族按任务引用写、不依赖身份，
是可对齐的先例。于是「置终态 + 记备注 + 解绑会话」此前只能手改 task.json。

### 契约 {#set-status-contract}

**命令面**

- `specrune task set-status <任务> <状态> [--note <文本>] [--json]`，**不新增其他命令**。
- 与 `set-branch` / `set-scope` / `set-meta` 同族：按任务引用解析（收敛点同为
  ResolveTaskDir），纯本地读写 task.json——~~不走守护进程 RPC~~ **已改写（本地即唯一路径，
  跨进程自调用整体塌陷，见 req:architecture#daemon-rpc-retired）**、不触发 `after_*` 钩子、
  不依赖会话身份，没有身份的终端照常可用。
- 人读输出 `✓ status = <状态>`，真有会话指针被清时追加一行提示（没清就不打印）。
- `--json` 输出 `status / completedAt / clearedPointers / notes / warnings` 五个字段
  （~~同族 `set-*` 解析了 `--json` 却不生效是已知怪癖~~ **怪癖已清除（2026-10-06）**：
  `update` / `uninstall` / `set-branch` / `set-base-branch` / `set-scope` / `set-meta`
  六处声明即死的 `--json` 全部删除，同族只余本命令的 JSON 契约；护栏已扩到声明点——
  声明 `--json` 的函数必须有读点，flags 原样下传的路由器须进具名豁免名单
  （`json_style_test.go`））。

**取值白名单**

- ~~只接受 `planning` / `in_progress` / `completed` / `done` 四值。~~ **四值**
  （`canceled` 于 req:task-lifecycle#task-cancel-and-setmeta 追记加入；本节描述当前事实，故原地更新而非改写历史）。
- ~~**五值**（含 `done`）~~ → **四值 `planning / in_progress / completed / canceled`**
  （`done` 于 req:task-lifecycle#terminal-state-done-merge 并入 `completed`、从**写入口**删除；读侧仍兼容，见该节）。
- 非法取值与缺状态参数都是 UsageError（退出码 2），且错误文本**一次列出全部四个可用值**
  （req:cli-contract#cli-discovery-contract 的自我纠错要求：一次报错即可自行纠正）。
- **不做状态转移图校验**：完成态与 `canceled` 都可直接设回 `in_progress`，可逆优先。
- 白名单只约束**写入口**；读侧仍兼容任意 status 字符串（req:injection-chain#task-state-machine-binding 原文不动）。
- `canceled` 的联动（解绑但不写 `completedAt`、归档不覆盖、MY TASKS 过滤）见 **req:task-lifecycle#task-cancel-and-setmeta**。

**备注追加**

- `--note` 追加进 task.json 的 `notes` 字段（字符串），**绝不覆盖已有内容**：
  字段已有内容时换行接续，每条形如 `- [YYYY-MM-DD] <text>`。
- `--note` 可随任意状态值使用；空文本不追加。不做 note 专用命令。

**终态即解绑**

- 写入 `completed` / `done` 后，解除**所有**指向该任务的会话指针——复用 archive 的
  同一行为（ClearTaskFromSessions），并回报被清数量。
- 写入 `planning` / `in_progress` 不触碰指针；已解绑的不会被自动恢复，需要重新绑定。
- **req:task-lifecycle#task-cancel-and-setmeta 追记**：解绑条件由 `IsTerminalStatus` 改为 `IsUnboundStatus`——写入
  `canceled` 同样解除全部指针（它不再是在手工作），但它不写 `completedAt`、不计入
  子任务进度。「解绑」与「完成」从此是两个谓词回答的两个问题（req:task-lifecycle#cancel-contract）。

**完成日期跟随状态**

- 写终态 → `completedAt` = 今天；写 `planning` / `in_progress` → `completedAt` 置空。
- 置空是为了可逆：把任务从终态拉回进行中时不留脏日期。
- **req:task-lifecycle#task-cancel-and-setmeta 追记**：写 `canceled` 与写 `planning` / `in_progress` 同归「置空」——没做完
  就不留完成日期（req:task-lifecycle#cancel-contract）。

**与 finish / archive / start 的分工**

| 命令 | status | completedAt | 会话指针 |
|---|---|---|---|
| `task finish` | ~~不改~~ **→ `completed`**（req:task-lifecycle#terminal-state-done-merge 追记；对 `canceled` 拒绝并报错） | ~~不改~~ **缺失时才写今天**（req:task-lifecycle#terminal-state-done-merge 追记） | ~~只清本会话的绑定~~ **保留绑定**（req:task-lifecycle#terminal-state-done-merge 追记：清理由 `archive` 负责） |
| `task archive` | → `completed`（`canceled` 保持原状） | → 今天，**已有值则不覆盖**（req:task-lifecycle#terminal-state-done-merge 追记） | 清全部指向该任务的指针 |
| `task set-status` | ~~四值之一~~ ~~五值之一~~ **四值之一**（req:task-lifecycle#terminal-state-done-merge 追记：`done` 并入 `completed`） | 终态→缺失时才写今天；非终态与 `canceled`→空 | ~~仅终态清全部指针~~ ~~完成态与 `canceled` 都清全部指针~~ **仅 `canceled` 清全部指针**（req:task-lifecycle#terminal-state-done-merge 追记：走收窄后的 `IsUnboundStatus`） |
| `task start` | 仅 `planning` → `in_progress` | 不改 | 绑定本会话 |

- `task start` 行为不变：对非 `planning` 状态不改写 status（与上游一致）。
  **终态任务的重启路径**是先 `set-status <任务> in_progress`，再 `task start`。
- ~~`task finish` 行为零变化，只把帮助文案改为如实描述（清除本会话的任务绑定，不改状态）。~~
  **req:task-lifecycle#terminal-state-done-merge 追记**：该裁决已被推翻——`finish` 改为转 `completed` 并**保留**绑定，
  两段式收尾（`finish` 留指针 → `archive` 清指针并移目录）是新契约，
  原文见 req:task-lifecycle#terminal-contract。
- 同步 req:cli-contract#cli-self-discovery-contract 自发现：`taskSubcommands` 与组帮助、顶层 usage 任务段同时加入 `set-status`。

### 非目标 {#set-status-non-goals}

- 不做 `note` 独立命令（备注是 `set-status` 的附带参数）；
- 不做 did-you-mean / 编辑距离近似建议（req:cli-contract#cli-discovery-non-goals 已排除，同一理由：清单与参数形态
  本身就是最短纠错路径）；
- 不做状态转移图校验；
- 不改 `task start` / `task finish` 的行为，不改 workflow.md 模板；
- ~~不新增守护进程方法 / IPC 方法~~ **已改写（2026-09-27）**：守护进程与 IPC 方法表整体删除（req:architecture#daemon-rpc-retired 墓碑），本命令纯进程内、不新增任何跨进程方法面；不迁移存量任务数据。

### 守护机制 {#set-status-guard}

- `internal/cli` 的 set-status 端到端用例：`done` 一次写全（status / completedAt /
  notes / 解绑）、`notes` 连续追加两行且首条原文完好、白名单报错（非法值与缺参各一，
  断言错误文本含五个可用值——req:task-lifecycle#task-cancel-and-setmeta 追记，`canceled` 加入词表）、裸 `--note` 拒绝
  （裸标志 / `--note=` / 后跟另一选项三态，
  UsageError + 退出码 2 + 不碰盘——吞参会静默丢备注）、`in_progress` 复原
  （completedAt 清空）、无会话身份仍可写、`--json` 五字段契约
  （status / completedAt / clearedPointers / notes / warnings，且不混人读文案）。
- `internal/cli` 的帮助一致性测试（清单驱动）：`set-status` 进入 `taskSubcommands` 后，
  「帮助覆盖全部子命令」与「未知子命令报错列出全部子命令」两类断言自动生效，
  清单加项而帮助漏改先红。
- 本节按 §N 只追加规则新增。

---

## task create 的 slug 必须显式传入：废除缺省 Slugify 推导（2026-10-02 追加） {#task-create-slug-required}

### 背景与裁决 {#slug-explicit-background}

req:architecture#disk-key-case-mapping 记录的缺省路径是：`--slug` 缺省时 `store.go` 用 `Slugify(title)` 从标题推导，
非 ASCII 标题（中文、纯希腊文等）得到空串，由空串守卫报错要求显式 `--slug`。
实践发现该路径的主要消费者是 AI agent：所有引导面（task 帮助、根帮助、workflow
模板、skill/command 资产）的 `task create` 示例**一律不写 `--slug`**，模型照抄示例，
中文标题必然触发守卫报错，产生一次可避免的失败往返；ASCII 标题虽然推导成功，
但隐式兜底让模型从未学会显式传 slug。

裁决：**slug 是必填输入，不是可推导的实现细节**。修复走引导而不是更好的推导
（不做拼音/音译），缺省推导路径整体废除。

### 契约 {#slug-explicit-contract}

- **`--slug` 必填**：`CreateTask` 删除 `Slugify(title)` 兜底；为空即报错，文案给出
  `--slug <ascii-slug>` 示例并说明「标题不用于推导（非 ASCII 推导会得到空串）」。
- **显式路径的校验全部保留**：拒绝路径分隔符 / `..`、拒绝 MM-DD 日期前缀
  （上游 #377）、校验全部发生在任何写入之前——只废推导，不动校验。
- **`io.go` 的 `Slugify` 函数随之删除**：唯一调用点消失（req:architecture#disk-key-background 表格第一行），
  `TestSlugify` / `TestSlugifyHasNoPathSeparators` 一并删除。req:architecture#disk-key-guard 对 Slugify 的
  守护对象不复存在，req:architecture#disk-key-case-mapping 其余裁决（`jscompat.LowerCase` 映射纪律、
  `SlugifyDeveloperName`）**不受影响、不回改**。
- **引导面示例一律带 `--slug`**：task 帮助（用法行 / 示例 / usagef）、根帮助
  （意图速查 + 任务节）、init 下一步提示、native 与 tdd 模板的 no_task 面包屑
  及 1.0 步骤、`assets/commands/start.md`、`assets/skills/specrune-brainstorm/SKILL.md`。
- **安装副本随模板同提交更新**：本仓 `.specrune/workflow.md` 由 native 模板生成，
  模板改动与安装副本同一提交落地（先例 dd7a5b7）。
- **req:architecture#disk-key-contract「空串守卫保持现状」与本节冲突，以本节为准**；req:architecture#disk-key-case-mapping 原文不回改。

### 非目标 {#slug-explicit-non-goals}

- 不做拼音、音译或其他非 ASCII slug 生成。
- 不改 `task rename` 的 slug 校验（`validateRenameSlug`）、目录名格式 `MM-DD-slug`、
  日期前缀规则。
- 不迁移存量任务目录。
- 不给 `--slug` 补字符集白名单校验（沿用「无路径分隔符 / 无 `..` / 无日期前缀」
  的既有约束；ASCII 与否靠引导保证，靠目录名落盘自证）。

---

## 任务取消态与 `set-meta` 参数自纠错 {#task-cancel-and-setmeta}

### 背景 {#cancel-background}

2026-10-05 用户实测两项缺陷，同批收口——它们共用「状态语义与参数校验」这一处收敛点，
拆开做会让「状态词表改到一半」的中间态被提交。

**缺陷一：任务没有取消态。** 词表只有 `planning / in_progress / completed / done`。
一个任务被放弃后只剩两条路：删任务目录，或谎称 `completed`。前者销毁历史，后者
污染「已完成」的语义——而 `completed` 是子任务进度计数与 MY TASKS 过滤的依据，
谎报会让这些数字一并失真。根因在上游：上游用「归档」表达任务了结，没有「放弃」
这个概念，本实现沿用词表时把它一并继承了。

**缺陷二：`set-meta` 的参数形态与 `task create --meta` 不一致。** 用户按 `K=V` 单串
的习惯调用 `set-meta`，实录写成了 `{"meta": {"probe_key=probe": ""}}`。成因是三处
叠加：只校验 `key == ""` 而不校验 value（缺值时 `flags.arg(2)` 返回空串）、键名允许
含 `=`（`probe_key=probe` 被整个当成键名）、错误文案只给用法形态而不说清键值怎么分。
两个缺陷都不抛异常——命令打印 `✓` 成功，数据已经错了。

### 裁决记录 {#cancel-decision-record}

| # | 决策点 | 选定 | 否决项与代价 |
|---|---|---|---|
| 1 | `canceled` 与「完成」的关系 | **独立状态，不算完成** | 算终态（进 `IsTerminalStatus`）：子任务进度 `[n/m done]` 会把取消的子任务算作已完成，数字失真 |
| 2 | 归档如何处理 `canceled` | **归档不覆盖已终止状态** | 归档仍写 `completed`：取消态只能滞留活跃树，list 噪声大；加 `--keep-status`：把「归档是否改语义」变成每次都要决策的项，agent 易漏传 |
| 3 | 未归档 `canceled` 的可见性 | **从 MY TASKS 过滤，`task list` 保留** | 两处都保留：每会话都往 agent 上下文注入已死任务；两处都过滤：取消任务在活跃树里完全隐形，只能靠 `--status canceled` 找 |

### 契约 {#cancel-contract}

**`canceled` 是独立状态**

- 写入口白名单扩为五值（req:task-lifecycle#set-status-contract 已原地更新）。
- `IsTerminalStatus` **不加** `canceled`：它继续只回答「什么算完成」，驱动
  `completedAt` 写入与子任务进度计数。
- 新增 `IsUnboundStatus`（~~`canceled ∨ completed ∨ done`~~ → **req:task-lifecycle#terminal-state-done-merge 收窄为仅 `canceled`**），
  是**唯一**管会话解绑的谓词。req:task-lifecycle#task-cancel-and-setmeta 之前解绑挂在 `IsTerminalStatus` 下兼职，一个谓词被迫
  同时表达「做完了」与「不再是在手工作」两件事。**req:task-lifecycle#terminal-state-done-merge 正式把这两件事拆开**：
  解绑的触发条件是「不会再需要上下文」= 归档或取消，完成不解绑。
  本条其余部分（`canceled` 必须清全部指针、不解绑就是半截状态）仍然有效。
- 写 `canceled` → `completedAt` 置空（没做完不留完成日期，可逆优先），但**必须清
  全部会话指针**。不解绑就是 req:task-lifecycle#set-status-contract 注释警告的半截状态：会话继续往一个已放弃的
  任务注入上下文。
- 取消原因走 `set-status --note`，**不新增 `canceledAt` 字段**（`notes` 行已带日期）。
- 非法值报错一次列出全部五个可用值（req:cli-contract#cli-discovery-contract）。

**归档不覆盖已终止状态**

- `ArchiveTask` 仅在任务**不处于已终止态**时写 `status=completed` + `completedAt=今天`
  ——判据是 `!IsUnboundStatus(status)`，不是「等于 planning / in_progress」的白名单：
  req:injection-chain#task-state-machine-binding 允许任意字符串作 status，缺失或自定义状态（如上游扩展的 `blocked`）同样是
  在手工作，归档时一律收敛成 `completed`，与 req:task-lifecycle#task-cancel-and-setmeta 之前一致。
- 已是 `completed` / `done` / `canceled` 的：保持原状态，`canceled` 的 `completedAt`
  保持空。理由：无条件写 `completed` 的初衷是「不让活跃态悬空」，而 `canceled`
  同样是合法终止态，覆盖它等于在归档这个唯一该长期保留该信息的时刻把它销毁。
- 指针清理时机不变（仍在路径移动前统一执行），与状态无关。

**MY TASKS 过滤，`task list` 保留**

- MY TASKS 的过滤条件改为 `!IsUnboundStatus(status)`。它注入给 agent，是「在手工作」
  清单，已完成与已取消的都不是。顺带修一个既有不一致：原条件只滤 `done`，
  `completed` 任务一直混在里面。
- `task list` **不过滤**——用户需要看到待归档的取消任务，否则它们会积压在活跃树里。
  `--status canceled` 是纯字符串比对（无需改代码即可用）。

**`set-meta` 参数校验**

- 缺值 / 空值 / 纯空白值 → UsageError（退出码 2）。当前静默写入空串再打印成功。
- 键名含 `=` → UsageError（退出码 2）。`K=V` 是 `task create --meta` 的形态。
- 错误文本在一次报错里说清键与值是两个独立参数，并点明 `K=V` 是 `create` 的形态
  （req:cli-contract#cli-discovery-contract 的自我纠错要求：只说「用法: …」agent 仍会在两种形态间再猜一轮）。
- 校验一律放在 `requireRepo` **之前**（与 `taskSetStatus` 同纪律）：用法错误必须以
  退出码 2 报出，不能被「这里不是 SpecRune 项目」的环境错误抢答。
- 值本身含 `=` 是合法的，只有键名不许带。

### 已知边界 {#cancel-known-limits}

**已归档的 `canceled` 子任务会被算作已完成。** `ChildrenProgress` 对「不在活跃状态
表里的子任务按已完成计」（既有约定：归档会把目录移走，不计完成会让父任务进度倒退）。
`canceled` 任务归档后离开活跃树，因此落进这条分支。

即：「`canceled` 不计入进度」只对**仍在活跃树**的取消任务成立。这与「归档即移出
范围」的既有约定一致（父任务的进度不会因归档而倒退），本节显式记下而非留给下一个
读者去猜——要改就得给状态表补归档侧的数据，那是一次独立的重构。

### 非目标 {#cancel-non-goals}

- 不做状态转移图校验（req:task-lifecycle#set-status-non-goals 已排除，可逆优先）。
- 不新增 `canceledAt` 字段——取消原因走 `--note`。
- 不新增 `task cancel` 命令——`set-status canceled` 已是通路，加命令只是别名。
- 不改 `task start` / `task finish` 行为，不改 `workflow.md` 模板。
- 不做 did-you-mean 近似建议（req:cli-contract#cli-discovery-non-goals 已排除）。
- 不让同族 `set-branch` / `set-scope` / `set-base-branch` 接受 `K=V` 形态——本节只
  修 `set-meta` 的报错文本让误用可被拦下，不扩大参数面。
- 不为 fork 客户端改代码（本仓库无其源码）；`disk-format.md` 与本节的同步是 fork 侧
  的**前置条件**（该文件反例段明写：加词表值须先改文档与规格，fork 对齐后再发版）。

### 守护机制 {#cancel-guard}

- `internal/trellis/status_predicate_test.go`：`IsTerminalStatus` 排除 `canceled`、
  `IsUnboundStatus` 覆盖 `canceled`、含 `canceled` 子任务的进度为 `1/2`、写入口白名单
  放行 `canceled` 且拒 `cancel`/`cancelled`/`CANCELED`。两个谓词的区别只能靠断言
  钉住——错并进 `IsTerminalStatus` 数字失真，错漏出 `IsUnboundStatus` 继续注入，两边
  都不报错。
- `internal/cli/task_canceled_test.go`：`set-status canceled` 一次写全（状态 /
  `completedAt` 空 / 备注 / 解绑）；归档 `canceled` 保持原状态且 `completedAt` 为空；
  **回归护栏**归档 `planning`/`in_progress` 仍写 `completed` + 今天；MY TASKS 排除
  `canceled` 与 `completed` 而 `task list` 仍列出且 `--status canceled` 可筛；`set-meta`
  六种误用（缺值/空值/空白值/`K=V` 键名/键名含=/纯空白键名）各自 UsageError + 退出码 2 +
  不碰盘 + 报错含参数形态与 `create --meta` 提示；正常写入与「值含 `=` 合法」；用法错误
  早于 `requireRepo`（含**缺值**与**含 `=` 的键名**两条路径——只测缺引用会让
  `requireRepo` 之后的校验漏网）。
- `internal/cli/task_set_status_test.go`：`assertListsAllStatuses` 改为断言五个值
  （词表在测试里写死，不复用生产清单——用被守护物断言它自己等于没断言）。
- 归档落点断言走 `trellis.ArchiveDestinationFor`，不在测试里手拼 `archive/<月>/<目录>`。

本节按 §N 只追加规则新增（req:injection-chain#task-state-machine-binding / req:task-lifecycle#set-status-contract 描述的是当前事实，
已就状态词表原地更新并标注本节）。

## 终态语义重构：`done` 并入 `completed` 与解绑解耦 {#terminal-state-done-merge}

### 背景 {#terminal-background}

2026-10-05 对 SpecRune 自身的闭环做了一次全量审计
（`.specrune/tasks/archive/2026-10/10-05-skill-loop-audit/research/`），
查出两个互为表里的缺陷，同批收口——它们共用「终态语义」这一处收敛点，
拆开做会让「谓词改到一半」的中间态被提交。

**缺陷一：`[workflow-state:completed]` 面包屑结构性不可达。**
`workflow.md` 为 Phase 3 准备的 `completed` 块是逐轮注入里**唯一**提到
「更新 spec」「提交」的通道，而它永远不会被渲染：

- 面包屑的 status **只从会话指针得出**（`active.go:1048` → `workflow.go:335-346`），
  指针为空即 `no_task`；
- status 变 `completed` 的两条写路径都在**同一次函数调用内**清掉指针：
  `ArchiveTask`（`store.go:914` 写 → `:966` 清）、`SetTaskStatus`（`ops.go:201` 写
  → `:234` 清）；`FinishTask`（`store.go:818-828`）**从不写状态**，只清指针。

于是 workflow 声明为 `[required · once]` 的 3.3（spec update）与 3.4（commit）
在正常流程里执行率为 0，而 `finish-work.md` 既不提 3.3，又明确把 commit 排除在
自身之外。

**这不是回归，是与生俱来**：`FinishTask` 自初始提交 `6974d40` 起从未改过，
`ArchiveTask` 的指针清理在初始提交即存在，且**从无任何测试断言过 `completed` 块**。

**缺陷二：`done` 是只有意图、没有实现的重复状态。**
词表里的 `done` 与 `completed` 没有任何行为差异：

| 检查点 | 证据 |
|---|---|
| 展示 | `cli.go:468` 两值折叠成同一个 `case`，都显示 `completed` |
| 算完成 | `task.go:58` `status == completed \|\| status == done` |
| 解绑 | `task.go:69` `IsTerminalStatus \|\| canceled`，两者同分支 |
| 进度计数 | `task.go:260,334` 都只问 `IsTerminalStatus` |
| 谁会写它 | **无任何生产代码**；唯一入口是用户手打 `set-status done` |
| 本仓库用量 | 47 个任务（含全部归档）**零使用** |

`82c76fb`（2026-09-26）提交信息写「补齐 `finish` 只清指针的缺口」，
可见当时已察觉该缺口，但修法是新增一条**独立的** `set-status` 命令，
而非把状态转换放回 `finish`。缺口被绕过，未被填上——`completed` 块至今够不着。

### 裁决记录 {#terminal-decision-record}

| # | 决策点 | 选定 | 否决项与代价 |
|---|---|---|---|
| 1 | `completed` 块够不着怎么办 | **修可达性，不搬家** | 把 Phase 3 指引挪进 `finish-work.md`：该命令是 session 级（一次可归档多个任务 + 写 journal），装不下 task 级的 3.3，层级错配；挪进 `in_progress` 块：把收尾提示注入整个 coding 阶段 |
| 2 | `done` 怎么处理 | **写侧删除，读侧保留** | 保留 `done` 作 `set-status` 别名映射：词表永不收敛，下一个照 CLI 帮助写 `done` 的人还会踩；直接删读侧：老仓库含 `done` 的 `task.json` 进度计数倒退 |
| 3 | 解绑的触发条件 | **归档或取消，不是「完成」** | 沿用「终态即解绑」：就是缺陷一的成因；终态不解绑且不管归档：未归档的完成任务会永久注入上下文 |
| 4 | `completedAt` 被归档覆盖 | **仅当缺失时才写** | 沿用 req:task-lifecycle#cancel-decision-record 判据 2 的 `!IsUnboundStatus(status)`：谓词收窄后，已完成任务的**首次**完成日期会被归档当天覆盖 |

### 契约 {#terminal-contract}

**核心不变量**

> 解绑的触发条件是「这个任务不会再需要上下文」= **归档或取消**，而不是「它完成了」。

由此得到的两阶段收尾：`task finish`（转 `completed`、**留指针**）→
`task archive`（清指针、移目录）。`finish-work.md:56-57` 早已是这个两段形状，
缺的只是 `finish` 少转状态那一半。

**`done` 并入 `completed`**

- 写入口白名单收为**四值**：`planning / in_progress / completed / canceled`（req:task-lifecycle#set-status-contract 已原地更新）。
- `set-status done` → UsageError（退出码 2），错误文本一次列出全部四个可用值（req:cli-contract#cli-discovery-contract）。
- `IsTerminalStatus` **保留** `done`：老仓库的 `done` 仍算完成、仍写不进度差。
- `statusLabel` **保留** `done` 分支：老文件展示仍是 `completed`，不报错。
- 读侧本就不校验（req:injection-chain#task-state-machine-binding：`status` 保留任意字符串），无需改动。

**`IsUnboundStatus` 收窄为仅 `canceled`**

- 继续是**唯一**管解绑的谓词。`completed` / `done` 写入后**不清指针**。
- req:task-lifecycle#cancel-decision-record 判据 2 写它是为了「归档不覆盖已终止状态」；该目的由判据 4 达成，
  谓词本身不再承担这层语义。
- 指针清理**时机与位置不变**（仍在路径移动前统一执行），仍与状态无关。

**新增 `IsActiveTask` 判断「在手工作」**

- 判据：`!IsTerminalStatus(s) && !IsUnboundStatus(s)`。
- MY TASKS 注入给 agent 的「在手工作」清单改用它。它**不能**继续用
  `!IsUnboundStatus`：req:task-lifecycle#terminal-state-done-merge 收窄那个谓词之后它只剩 `canceled`，而「已完成」
  同样不该出现在清单里——那正是 req:task-lifecycle#task-cancel-and-setmeta 修过的既有不一致（原条件只滤 `done`，
  `completed` 一直混在里面），让它回流等于把刚修好的 bug 原样装回去。
- 三个谓词各答一个问题，别混用：`IsTerminalStatus` 算不算完成、
  `IsUnboundStatus` 要不要清指针、`IsActiveTask` 是不是在手工作。

**`task finish` 转状态且保留指针**

- `FinishTask` 把当前任务写为 `status=completed` 并补 `completedAt`。
- **不清除会话指针**——指针存活才有 `completed` 面包屑，Phase 3 才回得来。
- **幂等**：重复调用不得覆盖已有 `completedAt`。
- 写盘失败**必须报错退出**，不静默成功（req:task-lifecycle#set-status-contract 纪律：半截状态不报错最危险）。
- 目标是 `canceled` 任务时**拒绝**并报错：`canceled` 表示已放弃，`finish` 把它翻回
  `completed` 等于销毁「这个任务被放弃了」这条信息。
- **CLI 契约变更**：`--json` 输出的字段 `cleared`（bool）改名为 `completed`（bool），
  语义随之反转——`false` 现在表示「没有活跃任务可标记」而非「没有清掉指针」。
  字段**没有**被删或新增（`previousRef` / `warnings` 不变），但取值含义变了，
  消费该输出的脚本需同步。人读文案同步改写，并**明说绑定保留**
  （`已标记完成：<ref>（绑定保留，收尾用 specrune task archive）`）——
  文案若仍说「已清除」会让人以为可以跳过 archive。

**首次完成日期不可变**

三个写入方统一为**仅当 `completedAt` 缺失或为 `null` 时才写今天**：

- `FinishTask`（新增写入）
- `ArchiveTask`（判据从 `!IsUnboundStatus(status)` 改为「非 `canceled` 且日期缺失」）
- `SetTaskStatus`（终态分支从无条件写改为缺失才写）

终态回退到 `in_progress` 时仍**置空** `completedAt`（既有行为不变），因此
「完成 → 回退 → 再完成」得到的是新日期，符合可逆优先。

### 已知边界 {#terminal-known-limits}

**未归档的 `completed` 任务会持续注入 `completed` 面包屑，直到归档。**
这是「已完成、待归档」的合法状态，指引内容（验证验收标准 → 更新 spec → 提交 → 归档）
正是此刻该做的事。代价是：完成了却不归档，会一轮轮被提醒。本节显式接受这个代价——
归档是会话收尾动作（`finish-work.md` 每次会话都会问），把它做成需人工判断的岔路
收益更低。若日后认为噪声过大，正确的收口是给 `finish-work` 一个「批量归档已完成任务」
的批量动作，而不是让已完成任务静默解绑（那会退回缺陷一）。

**手工把 `task.json` 改成 `completed` 并保留指针，同样能触发该块。**
读侧宽松（req:injection-chain#task-state-machine-binding）的副作用，不构成漏洞：能让 breadcrumb 渲染出来的路径都是真实可达的。

### 非目标 {#terminal-non-goals}

- 不改 `workflow.md` 的**内容**（补 skill 名、补 step id）——那是父任务 C3。
- 不动 `ValidateWorkflow` —— 父任务 C5。
- 不改 `finish-work.md` —— session 级命令，3.3 由恢复可达的 `completed` 面包屑承载。
- 不给 `done` 做别名映射、写入兼容层或 did-you-mean 提示（req:task-lifecycle#cancel-non-goals 已排除后者）。
- 不改 `task start` 行为（它不校验状态，终态回退路径本就可用）。
- 不动 `{task}` 占位符 —— req:injection-runtime#shell-ticket-incidental-findings 已有案底，按其原计划单独走。

### 守护机制 {#terminal-guard}

- `internal/trellis/status_predicate_test.go`：`IsTerminalStatus` 含 `done`、不含 `canceled`；
  `IsUnboundStatus` **仅**含 `canceled`（不再含 `completed` / `done`）；
  `IsActiveTask` 排除 `completed` / `done` / `canceled`。
  三个谓词的反差只能靠断言钉住——错并进 `IsTerminalStatus` 数字失真，
  错漏出 `IsUnboundStatus` 继续注入，错把 `IsUnboundStatus` 当「在手工作」
  会让已完成任务混进 MY TASKS（req:task-lifecycle#task-cancel-and-setmeta 修过的旧坑），三边都不报错。
- **端到端注入断言（本节最关键的一条）**：`task finish` 之后，必须断言
  `DeriveWorkflowStatus` 返回 `completed` **且** `BuildBreadcrumb` 产出
  `completed` 块的正文。只测 `FinishTask` 的返回值等于重犯本次缺陷——
  审计结论正是在「函数返回正确但注入仍是 `no_task`」这个缝隙里错的。
  落在 `internal/trellis/terminal_reachable_test.go`。
- `completedAt` 不可变回归测试：`finish` 连跑两次、`finish` 后再 `archive`、
  已带日期的 `completed` 任务直接 `archive`，三者日期均保持首次值。
- `set-status done` 退出码 2 + 错误文本列出四值且不含 `done`。
- 老仓库兼容：构造含 `status: "done"` 的 `task.json`，断言 `task list` 展示为
  `completed`、父任务 `[n/m done]` 计数不倒退、`set-status done` 之外仍可正常读取。
- `task finish` 对 `canceled` 任务报错（`task_set_status_test.go` 的
  `TestTaskFinishRefusesCanceled` 断言报错、状态与 `completedAt` 均未被改动）。
- **写盘失败不静默成功**：`FinishTask` 的写失败分支（`store.go`）已实现，
  报错文本明说「状态未变更，指针仍在」。**但它没有自动化测试**——
  造不出跨平台的写失败：`chmod` 在 Windows 上完全不阻止写入（实测 `dir 0555`
  下的 `os.CreateTemp` 仍成功），而 `WriteTaskJSON` 走 temp+rename，没有可注入
  的接缝。Unix 上的只读目录注入在 Windows 上会**假绿**（命令成功、断言全过），
  比没测试更坏。要补这条得先给写入层加接缝，属独立改动，不在本节偷偷做。
  在此显式记下这个缺口，而不是留给下一个读者以为「已覆盖」。
- `task_set_status_test.go` 中原有 6 处断言 `status == StatusDone` 的用例，
  按本节改写为断言 `set-status done` 被拒——它们断言的正是本节要删的行为。

本节按 §N 只追加规则新增（req:injection-chain#task-state-machine-binding / req:task-lifecycle#set-status-contract 描述的是当前事实，
已就状态词表原地更新并标注本节；req:task-lifecycle#cancel-contract 中 `IsUnboundStatus` 的定义已由本节取代，
该处保留原文并就地加注）。
