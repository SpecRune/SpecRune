# 磁盘格式契约（`.trellis/` 落盘形态）

> 覆盖 Go 写盘 / fork（52mzd）Rust 直读共用的磁盘格式：目录布局、`task.json`
> 键集、任务目录命名、产物文件、快照结构与 spec frontmatter。
> 不覆盖：读取语义与 JS 兼容原语（见 storage-guidelines.md、quality-guidelines.md
> 的 jscompat 铁律）、CLI 行为（见 `docs/需求规格.md`）。
> **HTTP API 已随 v0.4.0 删除，不存在 API 契约**——本文件只覆盖磁盘形态。

> **2026-10-01（需求规格 v0.4.0）**：fork 客户端改为 Rust 直读 `.trellis/` 文件，
> 不再消费 `/api/*`；本文件取代已删除的 console-api.md，成为**跨语言契约的唯一锚点**。

---

## 为什么这份规范是 code-spec

Go 写盘、Rust 读盘，两侧无任何编译期或类型级检查——键名或布局一漂移，破坏在
fork 运行时才暴露（解析出空值、文件找不到），Rust 不会替 Go 报错。所以每个键
逐字记录，改动必须走流程：

**纪律：Go 侧改下列任何键名 / 布局，必须先改本文件**，fork 按语义化版本感知
（`specrune --version` / release notes）后对齐。

---

## 1. 目录布局

权威出处 `trellis/paths.go` 包注释（与上游 paths.py 逐字对齐）：

```
.trellis/config.yaml                     配置（session_commit_message / packages / ...）
.trellis/.version                        项目版本号
.trellis/.developer                      gitignore 的开发者身份（name=<x>）
.trellis/workflow.md                     工作流定义 + [workflow-state:*] 面包屑块
.trellis/spec/<pkg>/<layer>/index.md     规范索引（纯 markdown，无 frontmatter）
.trellis/spec/<layer>/decisions/<slug>-<YYYY-MM-DD>.md  归档时自动提取的决策留痕（§44）
.trellis/spec/guides/index.md            跨包思考指南
.trellis/tasks/<MM-DD-slug>/task.json    任务元数据
.trellis/tasks/<MM-DD-slug>/prd.md       需求
.trellis/tasks/<MM-DD-slug>/design.md    技术设计（可选）
.trellis/tasks/<MM-DD-slug>/implement.md 执行计划（可选）
.trellis/tasks/<MM-DD-slug>/implement.jsonl  规范清单 {"file":..,"reason":..}
.trellis/tasks/<MM-DD-slug>/check.jsonl      同上
.trellis/tasks/<MM-DD-slug>/research/*.md    调研产物
.trellis/tasks/archive/<YYYY-MM>/...     归档
.trellis/workspace/<dev>/index.md        个人索引
.trellis/workspace/<dev>/journal-N.md    会话日志
.trellis/.runtime/sessions/<key>.json    会话级活跃任务指针
.trellis/.specrune/                      本仓自有命名空间（快照等，见 §5）
```

- `<MM-DD-slug>` 是**创建当天日期**（`DatePrefix()`），不是创建者自己拼的
  前缀——`--slug` 带日期前缀会被规范化或拒绝（上游 #377）。
- `record.md` 也是合法产物名（常量 `FileRecord`），枚举时与 prd / design /
  implement 并列，缺失不算错误。
- 归档是**整目录搬移**到 `archive/<YYYY-MM>/`，**不新增任何键**。归档引用形如
  `archive/<月>/<目录>`。
- **但 task.json 会被写**：任务不是 `canceled` 时，归档写 `status=completed`，
  并**仅当 `completedAt` 缺失时**补 `<当天>`（`trellis/store.go` `ArchiveTask`）。
  状态判据是「**不等于 `canceled`**」，不是「status 等于 planning / in_progress
  的白名单」——§4.2 允许任意字符串作 status，`blocked` 这类自定义态同样是在手
  工作；按白名单措辞读会得出相反结论。
- **`completedAt` 是首次完成日期，归档不得覆盖它**（§36）。首次完成日期表达的是
  「做完的那天」，不是「归档的那天」；§35 曾用 `!IsUnboundStatus(status)` 表达
  「不覆盖已终止状态」，§36 把该谓词收窄到仅 `canceled` 之后，那条判据会连
  `completed` 一起放过，于是归档一个已完成任务会把日期刷新成今天。判据因此改为
  「非 `canceled` 且日期缺失」，与 `task finish`、`set-status` 共用
  `completionDateMissing`（`task.go`）。
- `canceled` 的任务归档时**保持原状态**且 `completedAt` 保持空（§35）。覆盖
  `canceled` 等于在归档这个唯一该长期保留「这个任务被放弃了」的时刻把它销毁。
- 归档在搬移前统一清全部会话指针（`ClearTaskFromSessions`），与状态无关。
  解绑条件是「不会再需要上下文」= **归档或取消**，不是「完成」——完成之后恰恰
  还需要指针，`[workflow-state:completed]` 块靠它渲染（§36）。

## 2. `task.json` 键集

`CreateTask`（`store.go`）写入的初始键集：

| 键 | 初始值 | 说明 |
|---|---|---|
| `id` / `name` | slug | 二者相同；读侧回退链 name → id → 目录名 |
| `title` | `--title` | |
| `description` | `--description` | 必填，纯空白视为空，缺失拒绝创建 |
| `status` | `"planning"` | 写入口白名单：`planning` / `in_progress` / `completed` / `canceled`（§15.2）。`done` 已于 §36 从**写入口**删除——它与 `completed` 无行为差异，读侧仍认（老仓库兼容）。完成态 = `completed` ∨ `done`，写完成态**不清**会话指针（§36：解绑 = 归档或取消，不是完成）；`completedAt` 仅在缺失时写（首次完成日期不可变）；`canceled` 是「放弃」——**解绑**、不写 `completedAt`、不计入子任务进度，见 §35 |
| `dev_type` / `scope` / `branch` / `worktree_path` / `commit` / `pr_url` / `parent` | `null` | 上游字段占位 |
| `package` | 包名或 `null` | |
| `priority` | P2 缺省 | |
| `creator` / `assignee` | 开发者身份 | |
| `createdAt` | `YYYY-MM-DD` | |
| `completedAt` | `null` | |
| `base_branch` | 仓库默认分支 | PR 目标，非工作分支 |
| `subtasks` / `children` / `relatedFiles` | `[]` | |
| `notes` | `""` | |
| `meta` | `{}` | 自定义元数据 map |

**改状态词表时问三个问题，不是问一个。** 这三个问题由三个独立谓词回答，
合并会让词表加项必然漏改一半（`trellis/task.go` `IsTerminalStatus` /
`IsUnboundStatus` / `IsActiveTask`，各自带注释说明边界）：

| 问题 | 谓词 | 决定 |
|---|---|---|
| **算完成吗？** | `IsTerminalStatus` | 写 `completedAt`；子任务进度 `[n/m done]` 计入 |
| **该解绑吗？** | `IsUnboundStatus` | 清全部会话指针 |
| **是在手工作吗？** | `IsActiveTask` | 进 MY TASKS 注入清单 |

§35 之前解绑挂在 `IsTerminalStatus` 下兼职，一个谓词被迫同时表达两件事；
加 `canceled` 时就出现了「要解绑、但不能算完成」这个两者都不能独立回答的组合。
**禁止把 `canceled` 加进 `IsTerminalStatus`**——取消的子任务会算作已完成，进度数字失真。
反之，**任何新增的解绑判据一律加进 `IsUnboundStatus`**，它是唯一管解绑的地方。

§36 又拆出第三个：把「终态即解绑」收窄成「仅 `canceled` 解绑」，因为完成之后
还需要上下文——`[workflow-state:completed]` 块靠指针存活才渲染得出，而它是逐轮注入里
唯一提到「更新 spec」「提交」的通道。**MY TASKS 因此不能用 `!IsUnboundStatus` 表达**
（那会让 `completed` 混回清单，正是 §35 修过的旧坑），改用 `IsActiveTask`。
（`cli.go` 的 `statusLabel` 是**展示**映射（`done` 显示为 `completed`），语义不同，
刻意不收敛到这三个谓词里；`done` 只剩读侧兼容这一个用途。）

**两条读取纪律**：

1. **键集不封死**：读侧 `LoadTask` 把整个文件读进 `Raw map[string]any`，所有
   取值走键查找 + 容忍缺失——未知键必须原样保留并在写回时保住，不得假设键集
   固定。上游或未来版本新增字段时，按本表**追加**，不改既有键。
2. **`__archiveMonth` 不是磁盘键**：读侧加载归档任务列表时在内存里注入
   （`task.go` 归档遍历，供看板分组与汇总），**从不写盘**——fork 读到的
   task.json 里永远不会有它。

## 3. 任务目录命名与 slug

- 形态 `<MM-DD>-<slug>`。slug 一律由用户显式 `--slug` 传入（约定 ASCII
  `[a-z0-9-]`），**不做标题推导**——推导已于 2026-10-02 废除（需求规格 §31，
  非 ASCII 标题推导会得到空目录名）；缺 `--slug` 直接报错并引导传 slug。
- **落盘键的大小写映射纪律**（`jscompat.LowerCase` 完整映射，禁
  `strings.ToLower`，分叉面与实测依据见需求规格 §28）如今只剩平台/会话键与
  `SlugifyDeveloperName` 两处适用；任务目录 slug 不经过任何程序化映射。
- 开发者工作区目录 `<dev>` 走 `SlugifyDeveloperName`：NFKD 分解 +
  保留 Unicode 字母数字 + 同样的完整大小写映射。

## 4. 产物文件与清单

- `prd.md` 在 create 时必写；`design.md` / `implement.md` / `record.md` 可选。
- `implement.jsonl` / `check.jsonl`：装了子代理平台的项目在 create 时建空文件。
- **jsonl 行格式**：每行一个 JSON 对象，写侧只写
  `{"file": "<路径>", "reason": "<原因>"}`（路径仓库相对）。
  解析侧容忍别名（`file`∨`path`、`reason`∨`description`），**写侧不使用别名**
  ——别名是容错，不是第二种规范形态。
- 变体行（如 research 代理的示例行）可能带额外键：解析侧**保留并如实标注**，
  不静默过滤；fork 同理不要丢弃未知键的行。

## 5. 快照（`.trellis/.specrune/snapshots/`）

自有命名空间，与上游数据物理隔离；整目录可删并自动重建。

- 一份快照一个 `<id>.json`（`id` 时间可排序），外加一个 `index.json` 轻量索引。
- **`SnapshotMeta` 键**：`id`、`kind`（`subagent`∨`session`，旧记录缺失按
  subagent 处理）、`repoRoot`、`taskRef`、`taskName`、`agent`、`contextKey`、
  `createdAt`、`bytes`、`entryCount`、`droppedCount`、`stable`、`hash`（注入块
  sha256，跨会话比较字节稳定性）。
- **`SnapshotRecord` 键**：`meta`、`block`（注入正文）、`entries`、`dropped`
  （被裁候选 + 原因）、`warnings`（本次编译的告警，缺失即无告警）、
  `limits`（生效预算，复算用）。
- **`stable` 的两种语义**（同一个键，按 `kind` 分）：`kind=subagent` 时是「本次注入块与
  上一轮**同任务同角色**逐字节相同」；`kind=session` 时是「这条记录（变化点）在之后的
  某一轮被逐字节复现过」——会话路径在稳定段未变时**不新建记录**，只把既有记录就地
  标成 `true`，所以同一会话里最新那份通常为 `false`、更早那份为 `true`。
  读侧不能把会话记录当子代理语义直接用。
- **`index.json` 键**：`version`、`latest`（`latestKey → snapshotID` 映射）、
  `items`（`SnapshotMeta[]`）。

## 6. spec frontmatter 键

规范文件是纯 markdown + 可选 frontmatter。frontmatter 键全部可选，缺失时
行为与上游一致（路径推导兜底）：

| 键 | 类型 | 说明 |
|---|---|---|
| `scope` | string | |
| `globs` | string[] | |
| `tags` | string[] | |
| `priority` | int | |
| `always` | bool | |

路径布局 `.trellis/spec/<pkg>/<layer>/<file>.md` 同时是包名与层的推导来源。

---

## 反例

```text
错：Go 侧把 status 词表加一个 "done2" 就发版——fork 的终态判定（completed ∨ done）
    会把它当未知态悬挂；先改本文件与需求规格 §15.2，fork 对齐后再发版。

错：读侧假设 task.json 键集固定、遇到未知键丢弃——Raw 透传原则下这是数据损失，
    写回时会把别人加的字段抹掉。
```
