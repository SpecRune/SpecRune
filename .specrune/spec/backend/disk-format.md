# 磁盘格式契约（`.specrune/` 落盘形态）

> 覆盖 Go 写盘 / fork（52mzd）Rust 直读共用的磁盘格式：目录布局、`task.json`
> 键集、任务目录命名、产物文件、快照结构与 spec frontmatter。
> 不覆盖：读取语义与 JS 兼容原语（见 storage-guidelines.md、quality-guidelines.md
> 的 jscompat 铁律）、CLI 行为（见 `.specrune/spec/requirements/`）。
> **HTTP API 已随 v0.4.0 删除，不存在 API 契约**——本文件只覆盖磁盘形态。

> **2026-10-01（需求规格 v0.4.0）**：fork 客户端改为 Rust 直读 `.specrune/` 文件，
> 不再消费 `/api/*`；本文件取代已删除的 console-api.md，成为**跨语言契约的唯一锚点**。

---

## 为什么这份规范是 code-spec {#why-code-spec}

Go 写盘、Rust 读盘，两侧无任何编译期或类型级检查——键名或布局一漂移，破坏在
fork 运行时才暴露（解析出空值、文件找不到），Rust 不会替 Go 报错。所以每个键
逐字记录，改动必须走流程：

**纪律：Go 侧改下列任何键名 / 布局，必须先改本文件**，fork 按语义化版本感知
（`specrune --version` / release notes）后对齐。

---

## 1. 目录布局 {#directory-layout}

权威出处 `trellis/paths.go` 包注释（与上游 paths.py 逐字对齐）：

```
.specrune/config.yaml                     配置（session_commit_message / packages / ...）
.specrune/.version                        项目版本号
.specrune/.developer                      gitignore 的开发者身份（name=<x>）
.specrune/workflow.md                     工作流定义 + [workflow-state:*] 面包屑块
.specrune/spec/<pkg>/<layer>/index.md     规范索引（纯 markdown，无 frontmatter）
.specrune/spec/<layer>/decisions/<slug>-<YYYY-MM-DD>.md  归档时自动提取的决策留痕（req:task-workflow#decision-writeback）
.specrune/spec/guides/index.md            跨包思考指南
.specrune/tasks/<MM-DD-slug>/task.json    任务元数据
.specrune/tasks/<MM-DD-slug>/prd.md       需求
.specrune/tasks/<MM-DD-slug>/design.md    技术设计（可选）
.specrune/tasks/<MM-DD-slug>/implement.md 执行计划（可选）
.specrune/tasks/<MM-DD-slug>/implement.jsonl  规范清单 {"file":..,"reason":..}
.specrune/tasks/<MM-DD-slug>/check.jsonl      同上
.specrune/tasks/<MM-DD-slug>/research/*.md    调研产物
.specrune/tasks/archive/<YYYY-MM>/...     归档
.specrune/sessions/<id>.md                逐会话权威记录（req:sessions-memory#session-record-authoritative）
.specrune/workspace/index.md              工作区总索引（旧，只读历史；解除跟踪）
.specrune/workspace/<dev>/index.md        个人索引（旧，只读历史；解除跟踪）
.specrune/workspace/<dev>/journal-N.md    会话日志（旧；由 import 迁移为记录 req:sessions-memory#journal-to-session-conversion）
.specrune/.runtime/sessions/<key>.json    会话级活跃任务指针
.specrune/.state/                      本仓自有命名空间（快照等，见 req:backend/disk-format#snapshot）
```

> **2026-10-09（req:engineering#metadata-root-rename）——元数据根改名（breaking）：** 元数据根目录由
> `.trellis` 改为 `.specrune`；原 `.trellis` 下名为 `.specrune` 的内部状态子目录改名
> `.state`（避免顶层改名后出现同名子目录内嵌的撞车形态）。运行期硬切只认 `.specrune`，
> 不再识别 `.trellis`；旧树仅由 `import` 一次性识别并迁移，迁完只存于全量备份。本节
> 以下所有路径已按新根书写。
>
> **2026-10-09（req:engineering#import-unified-migration）——`import` 统一迁移入口：** `import` 识别旧根
> `<root>/.trellis/workflow.md` 后：全量备份（落在 `.trellis/.backup-import-<ts>`，随搬迁
> 移到 `.specrune/.backup-import-<ts>`）→ `.trellis` 整树搬迁到 `.specrune`（git 仓库
> `git mv`，否则 `os.Rename`；目标已存在则逐条合并、不覆盖）→ 内部 `.trellis/.specrune`
> 改名 `.specrune/.state` → 随迁改写根 `.gitignore`/`.gitattributes` 内的 `.trellis/...`
> 规则、受管平台文件里的 `.trellis/...` 引用、`.specrune/.runtime/` 下的 `.trellis`
> 指针。已是 `.specrune` 且无 `.trellis` → 退回原「幂等补缺」。`--dry-run` 只报告不落盘；
> `--restore` 回拷 `.trellis` 整树并移除 `.specrune` 搬迁/补缺产物。
>
> **2026-10-09（req:sessions-memory#journal-to-session-conversion）——旧 journal → 逐会话记录转换：** 搬迁之后、补缺之前，
> `import` 把 `.specrune/workspace/<dev>/journal-*.md` 的每个 `## Session N:` 块逐字转成
> `.specrune/sessions/<id>.md`（正文原样，含标题行；`title`/`task`/`branch`/`status` 映射进
> frontmatter、`Date` 进 `created`，commits 留在正文由读侧解析）。合成的 `created` 严格递增
> 以保持迁移前后的读侧顺序；记录 frontmatter
> 记来源键 `legacy_source: <developer>|<fileNum>|<seq>` 供幂等重入；坏块跳过并逐条报告；
> 转换成功后移除源 journal（原件在全量备份中）。旧根 `--dry-run` 追加「将转换 N 条 /
> 将跳过 M 个坏块」。详见 req:sessions-memory#journal-to-session-conversion。
>
> **2026-10-09（req:engineering#legacy-merge-union-removed）——撤除已废弃的 journal `merge=union`：** journal 不再写入，
> 该规则失去对象。本工具不再向 `.gitattributes` 分发任何规则；`import`（两条路径）与
> `update` 撤除根 `.gitattributes` 里已废弃的 journal `merge=union` 规则及其紧邻注释
> （`RemoveJournalMergeRule`），文件清空到只剩空白则删除。用户其它规则不受影响。

> **2026-10-08（req:sessions-memory#session-record-authoritative）**：会话收尾改写全局 `.specrune/sessions/<id>.md`，
> `workspace/<dev>/` 下的旧索引与 journal 文件**停止生成、冻结为只读历史**。
> 读侧（`session log` / 注入段）双代合并（记录 + 旧 journal）后投影显示序号。
> **（此读侧「双代合并」口径已废弃，由下方 req:sessions-memory#read-side-single-generation 注记取代。）**
> fork 直读记录时的磁盘契约见 req:backend/disk-format#directory-layout。
>
> **2026-10-09（req:sessions-memory#read-side-single-generation）——读侧收敛为单代：** 迁移（req:sessions-memory#journal-to-session-conversion）落地后运行期
> **只读** `.specrune/sessions/<id>.md`：`collectTimeline` 不再聚合旧 journal，
> 按 `created` 稳定排序投影 `#N`，legacy journal 解析只留在一次性转换器
> `legacyjournal.go` 内。任何 `.specrune` 仓库跑 `import` 都触发**幂等**的
> journal→记录转换（req:sessions-memory#specrune-repo-conversion）。`.specrune/sessions/` 同时进 `ProtectedPaths` 与
> `hashExcludePatterns`（req:sessions-memory#sessions-protection-manifest-exclusion / 本节「不进 `.template-hashes.json`」）。
>
> **旧 journal 回填评估结论（2026-10-08，`10-08-journal-residue-cleanup`）：不实施回填。**
> **已废弃（2026-10-09，req:sessions-memory#read-side-single-generation）：** 本结论的前提「读侧双代合并」已被 req:sessions-memory#read-side-single-generation 取代——journal
> 改由 req:sessions-memory#journal-to-session-conversion 一次性迁移为记录、运行期读侧只认记录。下方原文留档，仅作历史依据。
> 读侧已把逐会话记录与旧 journal 双代合并、按时间投影出统一序号（`session log` /
> `## RECENT SESSIONS`），回填不带来任何可观测功能收益。反过来，回填要改写用户数据
> ——journal 是自由文本、可被手改，段落解析有损（`### Summary` 正文不注入、`Task`
> 与标题的差异均已在 req:sessions-memory#journal-read-fields 记为已知不精确），且会在 git 历史里制造一次
> 不可逆的大规模重写。legacy journal 因此**永久只读兼容**，与 req:sessions-memory#record-init-migration「既有
> 仓库无回填」一致。若将来确有统一存储诉求，作为独立任务按「保守、可重复、可逆、
> 不丢信息」重开评估并加测试。

### 1.1 逐会话记录文件 `.specrune/sessions/<id>.md`

`<id>` = `YYYYMMDDTHHMMSS-<4hex>`（**UTC**；文件名排序即时间序，同秒冲突靠 4hex
随机位，写入前查重）。记录 = YAML 风格 frontmatter + 与 journal 同构的正文章节：

```markdown
---
schema: 1
id: 20261008T073045-a1b2
session: <宿主会话标识，可空>
created: 2026-10-08T15:30:45+08:00
developer: Jia Sui          ← 可空
platform: opencode          ← 可空
branch: master
task: 10-08-session-record-store   ← 可空
status: Completed           ← Completed | Pending
title: 会话记录存储改造
---

### Git Commits

| Commit | Message |
|--------|---------|
| `2a2eb25` | ... |

### Summary
### Main Changes
### Testing
### Next Steps
```

- frontmatter 是**键值子集**（无嵌套、无引号语义）：`key: value`，值里第一个冒号
  是分隔符。未知键读侧保留（键集不封死）。可选附加键 `idempotency_key`（非空才写）。
- 正文章节名与 journal 同构；`Status` 取自 frontmatter（正文可缺 `### Status`）。
- **畸形记录（缺闭合 `---`、缺 `id`）读取时跳过该条**，不整体失败。
- 记录文件是权威记忆；`#N` 显示序号是读侧投影，**不落盘**。写侧与读侧实现见
  `trellis/sessionrecord.go` / `trellis/timeline.go`，行为契约见 req:sessions-memory#session-record-authoritative。

- `<MM-DD-slug>` 是**创建当天日期**（`DatePrefix()`），不是创建者自己拼的
  前缀——`--slug` 带日期前缀会被规范化或拒绝（上游 #377）。
- ~~第四个产物名（常量 `File<Artifact>`，枚举时与 prd / design /
  implement 并列，缺失不算错误）~~ **已失效（2026-10-05，`10-05-dead-code-cleanup`）**。
  该常量零调用方、已删除；产物名枚举只有 prd / design / implement
  三项（`context.go:629-631`、`task.go:347-349`），该产物名在 `core/` 内
  **零出现**。本项目不生成、也不识别该产物名。
- 归档是**整目录搬移**到 `archive/<YYYY-MM>/`，**不新增任何键**。归档引用形如
  `archive/<月>/<目录>`。
- **但 task.json 会被写**：任务不是 `canceled` 时，归档写 `status=completed`，
  并**仅当 `completedAt` 缺失时**补 `<当天>`（`trellis/store.go` `ArchiveTask`）。
  状态判据是「**不等于 `canceled`**」，不是「status 等于 planning / in_progress
  的白名单」——req:injection-chain#task-state-machine-binding 允许任意字符串作 status，`blocked` 这类自定义态同样是在手
  工作；按白名单措辞读会得出相反结论。
- **`completedAt` 是首次完成日期，归档不得覆盖它**（req:task-lifecycle#terminal-state-done-merge）。首次完成日期表达的是
  「做完的那天」，不是「归档的那天」；req:task-lifecycle#task-cancel-and-setmeta 曾用 `!IsUnboundStatus(status)` 表达
  「不覆盖已终止状态」，req:task-lifecycle#terminal-state-done-merge 把该谓词收窄到仅 `canceled` 之后，那条判据会连
  `completed` 一起放过，于是归档一个已完成任务会把日期刷新成今天。判据因此改为
  「非 `canceled` 且日期缺失」，与 `task finish`、`set-status` 共用
  `completionDateMissing`（`task.go`）。
- `canceled` 的任务归档时**保持原状态**且 `completedAt` 保持空（req:task-lifecycle#task-cancel-and-setmeta）。覆盖
  `canceled` 等于在归档这个唯一该长期保留「这个任务被放弃了」的时刻把它销毁。
- 归档在搬移前统一清全部会话指针（`ClearTaskFromSessions`），与状态无关。
  解绑条件是「不会再需要上下文」= **归档或取消**，不是「完成」——完成之后恰恰
  还需要指针，`[workflow-state:completed]` 块靠它渲染（req:task-lifecycle#terminal-state-done-merge）。

### `workflow.md` 里的两种占位符

`.specrune/workflow.md` 既是磁盘格式又是**逐轮注入模板**，fork 直读它，因此
「哪些字节会被替换」属于本文件职责。

| 占位符 | 语义 | 处理 | 安装副本实测计数 |
|---|---|---|---|
| `{task}` | 待填槽位 | 逐轮渲染填成 `active.BreadcrumbID(root)`（`trellis/workflow.go:516-518`，req:injection-chain#breadcrumb-task-placeholder） | **6 处**：`:139` / `:152` / `:168` / `:181` / `:197` / `:207`，**6 个含槽位的块各 1 处**——`no_task` 与 `delegated` **不含**槽位（`workflow.go:510-511`） |
| `<task>` | 命令示例里的读法 | **不填** | **6 行、共 7 处**（`:209` 该行 2 个）：`:202`（completed）、`:209`（canceled，**该行 2 个**）、`:210`（canceled）、`:212`（canceled）、`:322`、`:392`。**5 处在含槽位的块内**（= completed 1 + canceled 4），**另 2 处在步骤体里** |

三处副本的 `{task}` 合计 **16 处**：native 6（`trellis/scaffold.go:283/296/312/325/341/351`）、
tdd 4（`trellis/workflowtemplates.go:145/162/178/189`）、安装副本 6（上表）。
`<task>` 在模板侧另有 `trellis/scaffold.go:346,353,354,356,466,536` 与
`trellis/workflowtemplates.go:184,191,192,194,230,271`。

**fork 侧注意**：Rust 直读 `workflow.md` 时**不得对 `<task>` 做替换**——
它是写给人看的说明文字，不是槽位。渲染契约见
[injection-chain.md](./injection-chain.md) §8。

## 2. `task.json` 键集 {#task-json-keys}

`CreateTask`（`store.go`）写入的初始键集：

| 键 | 初始值 | 说明 |
|---|---|---|
| `id` / `name` | slug | 二者相同；读侧回退链 name → id → 目录名 |
| `title` | `--title` | |
| `description` | `--description` | 必填，纯空白视为空，缺失拒绝创建 |
| `status` | `"planning"` | 写入口白名单：`planning` / `in_progress` / `completed` / `canceled`（req:task-lifecycle#set-status-contract）。`done` 已于 req:task-lifecycle#terminal-state-done-merge 从**写入口**删除——它与 `completed` 无行为差异，读侧仍认（老仓库兼容）。完成态 = `completed` ∨ `done`，写完成态**不清**会话指针（req:task-lifecycle#terminal-state-done-merge：解绑 = 归档或取消，不是完成）；`completedAt` 仅在缺失时写（首次完成日期不可变）；`canceled` 是「放弃」——**解绑**、不写 `completedAt`、不计入子任务进度，见 req:task-lifecycle#task-cancel-and-setmeta |
| `dev_type` / `scope` / `branch` / `commit` / `pr_url` / `parent` | `null` | 上游字段占位 |
| `worktree_path` | `null` | 任务开工时所在的 linked worktree 根**绝对路径**（req:sessions-memory#task-worktree-path-record）。`start` 在 linked worktree 内且该键为空时写入；主检出内保持 `null`；非空时绝不覆盖（只填空，与 `branch` 同纪律）；写失败不阻断 `start`，走 `Warnings`。判定与写入在 `recordStartState`（`trellis/store.go`），与分支同一次读写 |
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

req:task-lifecycle#task-cancel-and-setmeta 之前解绑挂在 `IsTerminalStatus` 下兼职，一个谓词被迫同时表达两件事；
加 `canceled` 时就出现了「要解绑、但不能算完成」这个两者都不能独立回答的组合。
**禁止把 `canceled` 加进 `IsTerminalStatus`**——取消的子任务会算作已完成，进度数字失真。
反之，**任何新增的解绑判据一律加进 `IsUnboundStatus`**，它是唯一管解绑的地方。

req:task-lifecycle#terminal-state-done-merge 又拆出第三个：把「终态即解绑」收窄成「仅 `canceled` 解绑」，因为完成之后
还需要上下文——`[workflow-state:completed]` 块靠指针存活才渲染得出，而它是逐轮注入里
唯一提到「更新 spec」「提交」的通道。**MY TASKS 因此不能用 `!IsUnboundStatus` 表达**
（那会让 `completed` 混回清单，正是 req:task-lifecycle#task-cancel-and-setmeta 修过的旧坑），改用 `IsActiveTask`。
（`cli.go` 的 `statusLabel` 是**展示**映射（`done` 显示为 `completed`），语义不同，
刻意不收敛到这三个谓词里；`done` 只剩读侧兼容这一个用途。）

**两条读取纪律**：

1. **键集不封死**：读侧 `LoadTask` 把整个文件读进 `Raw map[string]any`，所有
   取值走键查找 + 容忍缺失——未知键必须原样保留并在写回时保住，不得假设键集
   固定。上游或未来版本新增字段时，按本表**追加**，不改既有键。
2. **`__archiveMonth` 不是磁盘键**：读侧加载归档任务列表时在内存里注入
   （`task.go` 归档遍历，供看板分组与汇总），**从不写盘**——fork 读到的
   task.json 里永远不会有它。

## 3. 任务目录命名与 slug {#task-dir-naming}

- 形态 `<MM-DD>-<slug>`。slug 一律由用户显式 `--slug` 传入（约定 ASCII
  `[a-z0-9-]`），**不做标题推导**——推导已于 2026-10-02 废除（req:task-lifecycle#task-create-slug-required，
  非 ASCII 标题推导会得到空目录名）；缺 `--slug` 直接报错并引导传 slug。
- **落盘键的大小写映射纪律**（`jscompat.LowerCase` 完整映射，禁
  `strings.ToLower`，分叉面与实测依据见 req:architecture#disk-key-case-mapping）如今只剩平台/会话键与
  `SlugifyDeveloperName` 两处适用；任务目录 slug 不经过任何程序化映射。
- 开发者工作区目录 `<dev>` 走 `SlugifyDeveloperName`：NFKD 分解 +
  保留 Unicode 字母数字 + 同样的完整大小写映射。

## 4. 产物文件与清单 {#artifacts-and-manifest}

- `prd.md` 在 create 时必写；`design.md` / `implement.md` 可选（曾存在的第四个产物名
  已随 `10-05-dead-code-cleanup` 删除，见本节上一条墓碑）。
- **`prd.md` 章节骨架固定**（需求规格 §57）：`## Goal` / `## Confirmed Facts` /
  `## Requirements` / `## Acceptance Criteria` / `## Out of Scope` /
  `## Open Questions`。唯一权威是 `.agents/skills/specrune-brainstorm/SKILL.md`
  的 Artifact rules；`task create` 按此骨架落地，workflow §1.1（native / tdd /
  安装副本 `.specrune/workflow.md`）列出同一章节集。
- `implement.jsonl` / `check.jsonl`：装了子代理平台的项目在 create 时建空文件。
- **jsonl 行格式**：每行一个 JSON 对象，写侧只写
  `{"file": "<路径>", "reason": "<原因>"}`（路径仓库相对）。
  解析侧容忍别名（`file`∨`path`、`reason`∨`description`），**写侧不使用别名**
  ——别名是容错，不是第二种规范形态。
- 变体行（如 research 代理的示例行）可能带额外键：解析侧**保留并如实标注**，
  不静默过滤；fork 同理不要丢弃未知键的行。

## 5. 快照（`.specrune/.state/snapshots/`） {#snapshot}

自有命名空间，与上游数据物理隔离；整目录可删并自动重建。

- 一份快照一个 `<id>.json`（`id` 时间可排序），外加一个轻量索引 index.json。
  索引文件名与所在目录由 `core/internal/trellis/snapshot.go:145-155` 的
  `snapshotsDir()` / `snapshotIndexPath()` 拼出（运行期产物，`path-ref` 因此**不
  引用那条路径**：整个快照目录被 `.specrune/.gitignore` 排除，只在跑过注入的机器上存在）。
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
- **索引 index.json 键**（路径同上，由 `snapshotIndexPath()` 拼出）：
  `version`、`latest`（`latestKey → snapshotID` 映射）、
  `items`（`SnapshotMeta[]`）。

## 6. spec frontmatter 键 {#spec-frontmatter}

规范文件是纯 markdown + 可选 frontmatter。frontmatter 键全部可选，缺失时
行为与上游一致（路径推导兜底）：

| 键 | 类型 | 说明 |
|---|---|---|
| `scope` | string | |
| `globs` | string[] | |
| `tags` | string[] | |
| `priority` | int | |
| `always` | bool | |

路径布局 `.specrune/spec/<pkg>/<layer>/<file>.md` 同时是包名与层的推导来源。

## 7. `decisions/` 分区（req:task-workflow#decision-writeback） {#decisions-partition}

`.specrune/spec/**/decisions/` 是**机器生成的投影**，不是第二个真相源。
抽取与落盘的完整机制见 [decision-writeback.md](./decision-writeback.md)；
本节只记**落盘形态**（fork 直读这些文件）。

### 落点与文件名

| 项 | 规则 | 锚点 |
|---|---|---|
| 分区名 | `decisions` | `trellis/decisionrecord.go:29` |
| 落点（层为空） | `.specrune/spec/<layer>/decisions/` **省略 `<layer>` 段** | `:132` |
| 落点（有层） | `.specrune/spec/<layer>/decisions/` | `:134` |
| 文件名 | `<任务目录名>-<YYYY-MM-DD>.md`，**同日重跑覆盖** | `:187` |
| 权限 | `0o644` | `:188` |
| 写入方式 | `WriteFileAtomic` | `:188` |

**层不需要注册或白名单**：`ListSpecs` 的 `WalkDir` **递归不限层数**
（`decisionrecord.go:25-29`），所以新分区**自动**进入规范列表。

### 三条否定式契约

| 不做什么 | 为什么 | 锚点 |
|---|---|---|
| **绝不创建 `.specrune/spec/<layer>/decisions/index.md`** | `IsIndex` 判据是 `Base == "index.md"`，一旦创建就被当作 Guidelines Index 列出并产生**虚假的 `index-ref`** | `:178-179` |
| **绝不写 frontmatter** | `scope` / `globs` 会把文件接入 **glob 自动注入**；机器投影**不该以「权威规范」的身份注入每个会话** | `:200-204` |
| **绝不手工编辑** | 每次归档会从 `design.md` 重算并覆盖（尤其同日重跑）；手改内容会在下次归档时**静默丢失** | `:181-184` |

### 正文骨架（`:206-225`）

下面是**逐字**的真实模板（fork 按此解析；`decisionrecord.go:209-223` 逐行对应）：

```markdown
# 决策记录：<任务目录名>

- 来源任务：`<仓库相对的 archive 路径>`
- 归档日期：<YYYY-MM-DD>
- 提取方式：`specrune task archive` 自动提取，正文逐字来自上面那份 design.md。
- 归属层：`<layer>`（按 implement.jsonl / check.jsonl 里的 `.specrune/spec/` 条目计数推断）。

本文件是任务 design.md 的**投影**，不是第二份判断。判断在任务目录里，规范树只存副本。

## 决策

<决策段正文，可缺>

## 备选方案

<备选段正文，必有>
```

- 第 2 行的标签是 **`来源任务`**（值取 `repoRel(ArchiveDestinationFor(taskDir))`，仓库相对路径，`:210`）。
- 第 4 行的标签是 **`提取方式`**，正文是「**正文逐字来自上面那份 design.md**」（`:212`）。
- **层为空时**第 5 行是 `- 归属层：未归属（清单里没有 .specrune/spec/ 条目）。`——**不带反引号**（`:213-214`）。
- `## 决策` **可缺**——缺决策段**不阻断**（`:33-34` / `:220-222`）。
- `## 备选方案` **必有**——`ok` 判据是「备选段非空」（`:65` / `:223`）。
- 「本文件是投影」那句由模板**每份都写**（`:218`），因为读者就是注入它的模型。

> **2026-10-05 修正**：上一版把 4 行元数据的标签与措辞写成「源自 / 抽取方式 /
> 人工修订请改源文档 / 由…推断而来」，投影句也写成「不承载独立信息；规范目录以源文档
> 为准」——**全部与代码不符**。本节是 fork 直读的落盘形态，必须逐字。
> 校验：`Get-Content .specrune/spec/backend/decisions/*.md`（真实产物）。

### 不进 `.template-hashes.json`

`hashExcludePatterns`（`trellis/templatehash.go:210-220`）含 `.specrune/spec/`，
所以 `decisions/` **不进清单**。清单的语义是**所有权边界**（uninstall 按清单
逐条 unlink），而投影可随时从 `design.md` 重算——**不能成为所有物**。

### `specs --check` 段级豁免

`trellis/speccheck.go:203` 对路径含 `/decisions/` 段的 spec 文件**整段跳过**
path-ref 与 anchor-ref 检查（`:209-211`）。豁免的**只是引用检查**，
文件本身仍被 `specs` 正常列出。

**豁免按路径段匹配，不按内容**：文件名叫 `<name>.md`、目录名叫 `mydecisions`
的**都不是**分区，必须照常检查（`:118-120`）。

---

## 反例 {#counterexamples}

```text
错：Go 侧把 status 词表加一个 "done2" 就发版——fork 的终态判定（completed ∨ done）
    会把它当未知态悬挂；先改本文件与 req:task-lifecycle#set-status-contract，fork 对齐后再发版。

错：读侧假设 task.json 键集固定、遇到未知键丢弃——Raw 透传原则下这是数据损失，
    写回时会把别人加的字段抹掉。
```