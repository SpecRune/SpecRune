# 磁盘格式契约（`.specrune/` 落盘形态）

> 覆盖 Go 写盘 / fork（52mzd）Rust 直读共用的磁盘格式：目录布局、`task.json` 键集、
> 任务目录命名、产物文件、快照结构、spec frontmatter。
> 不覆盖：读取语义与 JS 兼容原语（见 req:core/jscompat-primitives#scope-and-triggers）、CLI 行为
> （见 `.specrune/spec/` 根目录下的散文文件）。
> **HTTP API 已随 v0.4.0 删除，不存在 API 契约**——本文件只覆盖磁盘形态。

**为什么这份规范是 code-spec**：Go 写盘、Rust 读盘，两侧无任何编译期或类型级检查——
键名或布局一漂移，破坏在 fork 运行时才暴露（解析出空值、文件找不到），Rust 不会替 Go
报错。**纪律：Go 侧改下列任何键名 / 布局，必须先改本文件**，fork 按语义化版本感知后对齐。

---

## 目录布局 {#directory-layout}

权威出处 `specrune/paths.go` 包注释：

```
.specrune/config.yaml                     配置（session_commit_message / packages / ...）
.specrune/.version                        项目版本号
.specrune/.developer                      gitignore 的开发者身份（name=<x>）
.specrune/workflow.md                     工作流定义 + [workflow-state:*] 面包屑块
.specrune/spec/<pkg>/<layer>/index.md     规范索引（纯 markdown，无 frontmatter）
.specrune/tasks/<MM-DD-slug>/task.json    任务元数据
.specrune/tasks/<MM-DD-slug>/prd.md       需求
.specrune/tasks/<MM-DD-slug>/design.md    技术设计（可选）
.specrune/tasks/<MM-DD-slug>/implement.md 执行计划（可选）
.specrune/tasks/<MM-DD-slug>/implement.jsonl  规范清单 {"file":..,"reason":..}
.specrune/tasks/<MM-DD-slug>/check.jsonl      同上
.specrune/tasks/<MM-DD-slug>/research/*.md    调研产物
.specrune/tasks/archive/<YYYY-MM>/...     归档
.specrune/sessions/<id>.md                逐会话权威记录
.specrune/.runtime/sessions/<key>.json    会话级活跃任务指针
.specrune/.runtime/reports/<cmd>-<ts>.txt 超预算输出全文（可删，自动重建）
.specrune/.state/                         自有命名空间（快照等，见 req:core/disk-format#snapshot）
```

### 调研文件可显示性 {#research-file-visibility}

调研产物有三种落点，DSH 面板任务详情的读取面如下：

| 落点 | 地位 | 面板读取 |
|---|---|---|
| `research/<slug>.md`（平铺，不建子目录） | **唯一标准落点**，新任务只写这里 | 读 |
| 任务根 research.md | 单报告兼容形态 | 读；与 research/ 目录并存时两者都进清单，不遮蔽 |
| `research-<slug>.md`（任务根，历史旧命名） | 历史兼容，**不是新产物形态** | 读，供存量展示；`doctor` 对活跃任务给 warning 提示迁移到 `research/<slug>.md` |

任务目录之外的旧版 workspace 目录、`docs/` 等调研文件没有任务归属，面板不读。

**工作区目录与脚本目录是上游遗留，import 后不再存在**：上游根下的
工作区目录（总 index、按开发者的 index 与 journal-N）与脚本目录（Python 运行时）
随新旧根改名落到新根下。`import` 在 journal→记录转换完成后把两者
**整树删除**（原件在全量备份里，`import --restore` 回拷）；唯一例外是存在坏块导致源
journal 被保留时，整个工作区保留不删并如实报告。`init` 与 `import` 都不再补建
它们（req:sessions-memory#journal-to-session-conversion）。

**两个自写命名空间**：`.state/`（快照、装配清单）与 `.runtime/`（会话指针）。运行期
只认 `.specrune` 根，不再识别旧根 `.trellis`（req:engineering#metadata-root-rename）；旧树仅由
`import` 一次性识别并迁移（req:engineering#import-unified-migration、req:sessions-memory#journal-to-session-conversion）。

**输出报告是 `.runtime/` 的一次性产物**：检索/列表类命令的文本输出超过 4KB 时，
全文原子写入 `.runtime/reports/<command>-<UTC 时间戳>.txt`，stdout 只留摘要与路径；
`--json` 与 `--full` 绕过预算；`task list --all` 与 `specs --verbose` 是显式展开出口，同样绕过。
目录可整删、自动重建，不进受管清单，也没有读取方依赖。

**会话读侧只认记录**：工作区目录在 `import` 之后不再存在（其 journal 已被转换为
`.specrune/sessions/<id>.md`）；`collectTimeline` 按 `created` 稳定排序投影 `#N`，legacy
journal 解析只留在一次性转换器 `legacyjournal.go` 内。`.specrune/sessions/` 同时进
`ProtectedPaths` 与 `hashExcludePatterns`（req:sessions-memory#sessions-protection-manifest-exclusion）。
工作区目录刻意**不**进 `ProtectedPaths`：它是 import 的清理对象，不是需要长期保护的
用户数据。

### `init` 生成的 spec 模板自带护栏 {#spec-template-guards}

模板是下游规范树的**唯一初始形态**，所以它必须自己示范「可被校验的规范」。
`spectemplates.go` 的产出受两条测试锁定：

| 约束 | 具体形态 | 守护 |
|---|---|---|
| 锚点 | 层 index.md 的示例契约块带 `{#spec-hygiene}` 一类锚点 | `TestSpecTemplatesCarryGuards` |
| 活引用 | 层 index.md 里有一条指向该锚点的 `req:` 引用 | 同上 |
| 断言 | 层 index.md 的 assert 围栏用 `has-count` 计数同一个锚点字面量 | `TestFreshInitPassesSpecCheck` |
| 开箱干净 | backend / frontend / fullstack / monorepo 四种形态 init 后真错误 0 且 assertionCount > 0 | 同上 |
| 自愈落点 | 层 index.md 带唯一一张空文件表，`specs --fix` 能把新文件追加进去 | `TestSpecFixAppendsIntoEmptyTemplateShell` |

**锚点必须被引用**：只声明 `{#slug}` 而不写 `req:` 时，`anchor-ref` 永远不会解析它，
锚点写错也没有任何输出——「看起来有护栏、实际没有」是最坏的失败形态。

断言目标与锚点都落在 `init` **无条件生成**的层 index.md 上：示例契约块是演示值，
不是本项目事实，下游必须替换或删除；删掉示例块时那条 assert 要一起删，否则计数永远
对不上。空文件表同样是刻意的：`index-orphan` 只在 index 有文件表（含空表壳）时才判，
没有表壳的散文 index 不判孤儿——模板必须提供落点，`specs --fix` 才有地方追加。

spec 目录已存在时 `init` 整块跳过，用户改过的 index.md 不会被模板覆盖
（req:injection-runtime#bootstrap-instruction-contract 的「起点不是契约」）。

### 版本戳 `.specrune/.version` 的写入口径 {#version-stamp}

版本戳只表达「本工具写到了哪一代」，**不带结尾换行**（与 init / update 同一写入口
`specrune.WriteInstalledVersion`）。三个写入方，口径刻意不同：

| 写入方 | 写入值 | 说明 |
|---|---|---|
| `init` | `ScaffoldVersion` 常量 | 新项目的起点 |
| `update` | `a.Version`，占位符构建不写 | 版本号唯一来源是 git tag（`IsPlaceholderVersion`） |
| `import` | `a.Version`，**强制改写、不做降级闸门** | 见下 |

- **import 必须改写，且不比大小。** 接管前 `.version` 是上游的版本号
  （如 `v0.6.6-26-g98948c1`），与 SpecRune 版本不在同一坐标系；若照搬 `update`
  的降级闸门，接管版本号更大的上游项目会直接失败，而 import 的主要用途正是接管。
  上游版本只留在操作日志的 `版本 → <上游> → <SpecRune>` 一行里作 origination。
- **占位符构建不写**（`IsPlaceholderVersion` 为真）：把 `-dev` 写进版本戳会污染
  版本坐标，依赖版本戳做升降级判定的后续命令全部失真。
- **改写前的值要从正确的根读**：新根读 `.specrune/.version`；旧根读
  旧根 `.version`（**不是** `.specrune/.version`）。合并场景（旧根 + 已有
  `.specrune`）里两者可能不同，日志须分行说明。
- **`import --restore` 回拷备份里的上游值**：恢复语义是「回到导入前」，不需要特判。

### 逐会话记录文件 `.specrune/sessions/<id>.md` {#session-record-file}

`<id>` = `YYYYMMDDTHHMMSS-<4hex>`（**UTC**；文件名排序即时间序，同秒冲突靠 4hex 随机位，
写入前查重）。记录 = YAML 风格 frontmatter + 与 journal 同构的正文章节：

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

- frontmatter 是**键值子集**（无嵌套、无引号语义）：`key: value`，值里第一个冒号是分隔符。
  未知键读侧保留（键集不封死）。可选附加键 `idempotency_key`（非空才写）。
- 正文章节名与 journal 同构；`Status` 取自 frontmatter（正文可缺 `### Status`）。
- **畸形记录（缺闭合 `---`、缺 `id`）读取时跳过该条**，不整体失败。
- 记录文件是权威记忆；`#N` 显示序号是读侧投影，**不落盘**。

### `workflow.md` 里的两种占位符 {#workflow-placeholders}

`.specrune/workflow.md` 既是磁盘格式又是**逐轮注入模板**，fork 直读它，因此「哪些字节会
被替换」属于本文件职责。

| 占位符 | 语义 | 处理 | 计数 |
|---|---|---|---|
| `{task}` | 待填槽位 | 逐轮渲染填成 `in.TaskID`（`core/internal/specrune/workflow.go`，req:breadcrumb-task-placeholder#breadcrumb-task-placeholder）。**`TaskID` 为空时保留槽位原文** | native **8**、tdd **6**、安装副本 **8**，共 22 处。**8 个含槽位的块各 1 处**——`no_task` 与 `delegated` 不含槽位（`TestSlotlessBlocksRenderUnchanged` 钉住） |
| `<task>` | 命令示例里的读法 | **不填** | 安装副本 6 行共 7 处。模板侧另有 `scaffold.go` 与 `workflowtemplates.go` 各 6 处 |

**`<task>` 不填的理由**：填了就是改写**交付给模型的命令原文**，与「输出格式逐字一致」
冲突；模型能从首行 `Task: <id> (<status>)` 推出该代入什么。**fork 侧注意：Rust 直读
`workflow.md` 时不得对 `<task>` 做替换。**

> **计数纪律**：`grep -c '\-task'` 会把两者算在一起。**数 `{task}` 必须带花括号**，
> 数 `<task>` 必须带尖括号——两者命中行不重合，但 `task` 单词计数重合。

渲染契约见 req:core/workflow-templates#workflow-templates。

---

## `task.json` 键集 {#task-json-keys}

`CreateTask`（`core/internal/specrune/store.go` 的 `CreateResult`）写入的初始键集：

| 键 | 初始值 | 说明 |
|---|---|---|
| `id` / `name` | slug | 二者相同；读侧回退链 name → id → 目录名 |
| `title` | `--title` | |
| `description` | `--description` | 必填，纯空白视为空，缺失拒绝创建 |
| `status` | `"planning"` | 写入口白名单：`planning` / `in_progress` / `completed` / `canceled`（req:task-set-status-pathway#set-status-contract）。`done` 已从**写入口**删除，读侧仍认（老仓库兼容） |
| `dev_type` / `scope` / `branch` / `commit` / `pr_url` / `parent` | `null` | 上游字段占位 |
| `worktree_path` | `null` | 任务开工时所在的 linked worktree 根**绝对路径**（req:sessions-memory#task-worktree-path-record）。`start` 在 linked worktree 内且该键为空时写入；主检出内保持 `null`；**非空时绝不覆盖**；写失败不阻断 `start`，走 `Warnings`。判定与写入在 `recordStartState`（`core/internal/specrune/store.go`），与分支同一次读写 |
| `package` | 包名或 `null` | |
| `priority` | `P2` 缺省 | |
| `creator` / `assignee` | 开发者身份 | |
| `createdAt` | `YYYY-MM-DD` | |
| `completedAt` | `null` | |
| `base_branch` | 仓库默认分支 | PR 目标，非工作分支。解析不出时记为当前分支并附 Warning |
| `subtasks` / `children` / `relatedFiles` | `[]` | |
| `depends_on` | 缺键 = 无依赖 | 本任务依赖的**兄弟任务目录名**列表（`parent` / `children` 同一约定，不是 slug）。`create --parent X --depends-on Y` 是唯一写入口；只在有依赖时落键。判据见 req:task-decomposition#task-depends-on-contract |
| `decompose_reason` | 缺键 = 未判定 | 「不拆的理由」。空串或缺键 = 没做过拆分判定，`task start` 会拒；只有 `task set-decompose` 写非空值 |
| `notes` | `""` | |
| `meta` | `{}` | 自定义元数据 map |

**`meta` 的外部追踪键**（req:external-tracker#tracker-command-surface）：`tracker` 存
`<platform>:<owner>/<project>#<number>`，尚未关联具体 issue 时只到
`<platform>:<owner>/<project>`（仓级引用）；`pr_ref` 同形（`<platform>:<owner>/<project>#<number>`），
指向 PR/MR，唯一消费者是 `task tracker comment` 的落点选择；`tracker_remote_state` 存最近一次
push/pull 读到的远端状态。三者都是**缓存，不是权威**——本地 `status` 只由
`task set-status` 写，远端状态回写不得改它。

**父子链接：一个子任务同一时刻只有一个父。** `task add-subtask <父> <子>` 在子任务已属于
**其它**父任务时**拒绝**（报错指路 `task remove-subtask <旧父> <子>`）——静默改挂留下的是
双写不一致：`a` 的 `children` 里还挂着 `c`，而 `c` 的 `parent` 已指向 `b`。`parent` 写的是
**父目录名**；同父重复挂载幂等。

**改状态词表时问三个问题，不是问一个**（`specrune/task.go`，三个独立谓词，各自带注释）：

| 问题 | 谓词 | 决定 |
|---|---|---|
| **算完成吗？** | `IsTerminalStatus`（`completed` ∨ `done`） | 写 `completedAt`；子任务进度 `[n/m done]` 计入 |
| **该解绑吗？** | `IsUnboundStatus`（仅 `canceled`） | 清全部会话指针 |
| **是在手工作吗？** | `IsActiveTask`（前两者都假） | 进 MY TASKS 注入清单 |

**禁止把 `canceled` 加进 `IsTerminalStatus`**——取消的子任务会算作已完成，进度数字失真。
**任何新增的解绑判据一律加进 `IsUnboundStatus`**，它是唯一管解绑的地方。**MY TASKS 不能用
`!IsUnboundStatus` 表达**（那会让 `completed` 混回清单），必须用 `IsActiveTask`。
`cli.go` 的 `statusLabel` 是**展示**映射（`done` 显示为 `completed`），刻意不收敛到这三个
谓词里。

**两条读取纪律**：

1. **键集不封死**：读侧 `LoadTask` 把整个文件读进 `Raw map[string]any`，取值走键查找 +
   容忍缺失——未知键必须原样保留并在写回时保住。新增字段按本表**追加**，不改既有键。
2. **`__archiveMonth` 不是磁盘键**：读侧加载归档任务列表时在内存里注入，**从不写盘**。

### 归档写什么 {#archive-writes}

- 归档是**整目录搬移**到 `archive/<YYYY-MM>/`，**不新增任何键**。
- **但 task.json 会被写**：任务不是 `canceled` 时写 `status=completed`，并**仅当
  `completedAt` 缺失时**补当天（`ArchiveTask`，`core/internal/specrune/store.go` 的 `FinishTask`）。两个判据各答一件事：状态判据是
  「**不等于 `canceled`**」，不是「status 属于 planning / in_progress 的白名单」——req:injection-chain#task-state-machine-binding
  允许任意字符串作 status，`blocked` 这类自定义态同样是在手工作；日期判据是 `completionDateMissing`。
  **日期判据不走 `IsUnboundStatus`**：该谓词已收窄为仅 `canceled`，用它会把「首次完成日期不可变」丢掉。
- **`completedAt` 是首次完成日期，归档不得覆盖它**（req:task-lifecycle#terminal-state-done-merge）。
  判据「非 `canceled` 且日期缺失」与 `task finish`、`set-status` 共用 `completionDateMissing`。
- `canceled` 的任务归档时**保持原状态**且 `completedAt` 保持空——覆盖 `canceled` 等于在归档
  这个唯一该长期保留「这个任务被放弃了」的时刻把它销毁。
- 归档在搬移前统一清全部会话指针（`ClearTaskFromSessions`），与状态无关。**解绑条件是
  「不会再需要上下文」= 归档或取消，不是「完成」**——完成之后还需要指针
  （req:task-lifecycle#terminal-state-done-merge）。

---

## 任务目录命名与 slug {#task-dir-naming}

- 形态 `<MM-DD>-<slug>`。slug 一律由用户显式 `--slug` 传入（约定 ASCII `[a-z0-9-]`），
  **不做标题推导**（req:task-lifecycle#task-create-slug-required）；缺 `--slug` 直接报错。
- `<MM-DD>` 是**创建当天日期**（`DatePrefix()`），不是创建者自己拼的——`--slug` 带日期前缀
  会被规范化或拒绝。
- **落盘键的大小写映射纪律**（`jscompat.LowerCase` 完整映射，禁 `strings.ToLower`，见
  req:architecture#disk-key-case-mapping）如今只剩平台/会话键与 `SlugifyDeveloperName` 两处
  适用；任务目录 slug 不经过任何程序化映射。
- 开发者工作区目录 `<dev>` 走 `SlugifyDeveloperName`：NFKD 分解 + 保留 Unicode 字母数字 +
  同样的完整大小写映射。

---

## 产物文件与清单 {#artifacts-and-manifest}

- 产物名枚举只有 prd / design / implement **三项**；`prd.md` 在 create 时必写，
  `design.md` / `implement.md` 可选。
- **`prd.md` 章节骨架固定**：`## Goal` / `## Confirmed Facts` / `## Requirements` /
  `## Acceptance Criteria` / `## Out of Scope` / `## Open Questions`。唯一权威是
  `.agents/skills/specrune-brainstorm/SKILL.md` 的 Artifact rules；`task create` 按此骨架落地，
  workflow §1.1（native / tdd / 安装副本）列出同一章节集。
- `implement.jsonl` / `check.jsonl`：装了子代理平台的项目在 create 时建空文件。
- **jsonl 行格式**：每行一个 JSON 对象，写侧只写 `{"file": "<路径>", "reason": "<原因>"}`
  （路径仓库相对）。解析侧容忍别名（`file`∨`path`、`reason`∨`description`），**写侧不使用
  别名**——别名是容错，不是第二种规范形态。
- 变体行可能带额外键：解析侧**保留并如实标注**，不静默过滤；fork 同理不要丢弃未知键的行。
- **坏行被跳过，但不静默**（不是 JSON 对象、没有 `file`/`path` 的行；`_example` 种子行与空行不算）：
  读取方 `ReadContextFile` 把它们带成 `ContextEntryRow.Skipped`（行号在 `Line`，从 1 起），`RealEntries`
  不算它们；`task validate` 逐清单报「有 N 行被跳过」、compile 把「清单 `<agent>.jsonl` 第 k 行未生效」
  写进 `res.Warnings`（不进 prompt 正文）、`task list-context` 的 `skipped` 数组逐行列出、`doctor` 按行报 error；
  看板 `specrune-board.html` 的 `parseJsonl` 按同一套行分类读取：坏行逐行列出原因、`_example` 种子行单列，两者都不计入条目数。
  它不重放 Go 的解析错误文本（跨语言无法复现），但分类结果与取值（非字符串或纯空格的值不算文件/原因）一致。
- **产物正文是 GFM markdown，任务清单是常态**：写侧会把步骤写成 `- [ ]` / `- [x]`，读侧
  必须认识这个语法。新增读取方时把任务清单写进必认语法（看板侧的 `li` 渲染器是证据）。

---

## 快照（`.specrune/.state/snapshots/`） {#snapshot}

自有命名空间，与上游数据物理隔离；整目录可删并自动重建。

- 一份快照一个 `<id>.json`（`id` 时间可排序），外加轻量索引文件。路径由
  `snapshotsDir()` / `snapshotIndexPath()`（`core/internal/specrune/snapshot.go` / `:154`）拼出（运行期产物，
  `path-ref` 因此**不引用那条路径**：整个快照目录被 gitignore 排除）。
- **保留上限**：索引条目 `MaxSnapshotIndex = 50`、磁盘文件 `MaxSnapshotFiles = 50`
  （`core/internal/specrune/snapshot.go` 的 `MaxSnapshotIndex` / `:42`）。索引格式版本 `SnapshotIndexVersion = 1`。
- **`SnapshotMeta` 键**：`id`、`kind`（`subagent`∨`session`，旧记录缺失按 subagent 处理）、
  `repoRoot`、`taskRef`、`taskName`、`agent`、`contextKey`、`createdAt`、`bytes`、
  `entryCount`、`droppedCount`、`stable`、`hash`（注入块 sha256）。
- **`SnapshotRecord` 键**：`meta`、`block`（注入正文）、`entries`、`dropped`（被裁候选 +
  原因）、`warnings`（本次编译的告警，缺失即无告警）、`limits`（生效预算，复算用）。
- **交付条目形态**：`entries[].kind` 是可选字段，`navigation` 表示只交付规范路径/主题入口，
  缺失时按既有正文条目解释。条目 `bytes` 是实际交付字节，不代表文件全文大小或已阅读量；
  `source` 继续表示来源。派发底单 `context.entries[]` 同步该字段；旧 JSON 无需重写。
  正常未预加载正文不属于 `dropped`，导航入口本身未交付才记遗漏原因；`dropped[].kind`
  及底单 `context.dropped[].kind` 同样可选，导航遗漏写 `navigation`。
- **`stable` 的两种语义**（同一个键，按 `kind` 分）：
  - `kind=subagent`：「本次注入块与上一轮**同任务同角色**逐字节相同」。
  - `kind=session`：「这条记录（变化点）在之后的某一轮被逐字节复现过」——会话路径在稳定段
    未变时**不新建记录**，只把既有记录就地标成 `true`（`markSnapshotStable`），所以同一会话
    里最新那份通常为 `false`、更早那份为 `true`。读侧不能把会话记录当子代理语义直接用。
- **索引文件的键**：`version`、`latest`（`latestKey → snapshotID` 映射）、`items`
  （`SnapshotMeta[]`）。

---

## spec frontmatter 键 {#spec-frontmatter}

规范文件是纯 markdown + 可选 frontmatter。五个键全部可选，缺失时行为与上游一致：

| 键 | 类型 |
|---|---|
| `scope` | string |
| `globs` | string[] |
| `tags` | string[] |
| `priority` | int |
| `always` | bool |

路径布局 `.specrune/spec/<pkg>/<layer>/<file>.md` 同时是包名与层的推导来源。

---

## 读取方登记（无闸门） {#readers}

本文件是跨语言契约，**每个读取方都要各自对齐**；除了 CLI 与 fork（Rust 直读），
`specrune-board` 是第三个读取方，也是最容易漏掉的那个：

- **读盘面**：`spec/<pkg>/<layer>/*.md`（`{#slug}` 契约块与 `req:<file>#<slug>` 引用图）、
  `tasks/<MM-DD-slug>/` 与 `tasks/archive/<YYYY-MM>/`（`task.json`、三份产物、`research/*.md`、
  两个 jsonl 清单）、`sessions/<id>.md`。
- **刻意不读**：`.state/` 快照与遗留的 `workspace/*/journal-*.md`——读取侧与 CLI 同为
  单代际，只认 `sessions/`。
- **不是写方**：看板只读，目录句柄记忆存在浏览器本地（IndexedDB，按看板自身文件路径分桶），
  **不落盘、不回写仓库**。
- **没有闸门**：看板是 HTML 资产，只有资产闸门扫它的文本，而那条闸门只查
  `` `specrune <命令>` `` 令牌、**不校验解析正确性**。磁盘格式或资产路径一变，看板静默显示
  空数据／缺数据，而全套测试仍绿。**纪律：改本文件的键名 / 布局 / 资产路径时，把看板过一遍。**

行为、限制与范围的唯一权威是 `.agents/skills/specrune-board/SKILL.md`——本文件不复制它。

---

## 反例 {#counterexamples}

```text
错：Go 侧把 status 词表加一个 "done2" 就发版——fork 的终态判定（completed ∨ done）
    会把它当未知态悬挂；先改本文件与 req:task-set-status-pathway#set-status-contract，
    fork 对齐后再发版。

错：读侧假设 task.json 键集固定、遇到未知键丢弃——Raw 透传原则下这是数据损失，
    写回时会把别人加的字段抹掉。
```
