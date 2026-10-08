# 调研：会话记录存储现状与上游方向

日期：2026-10-08 · 来源：仓库探索（subagent）+ 上游 #617/#562/PR #618

## 一、SpecRune 现状

### 身份解析（本期保留，不动）

- `core/internal/trellis/paths.go:192-203` `Developer()`：env `TRELLIS_DEVELOPER` → 本 checkout `.trellis/.developer` → 主 checkout 回退（worktree 读主检出）。
- `core/internal/cli/misc.go:159-176`、`init_flow.go:47-66`：init 交互采集，`git config user.name` 仅作回车建议。
- 身份用途：任务默认归属 `store.go:445-455`；workspace 路由 `paths.go:206-212`；目录 slug `initbootstrap_prd.go:214-215`（规格 §28）；MY TASKS 过滤 `sessionctx.go:236`；会话指纹 `session.go:345-346`；stage 范围 `session.go:1286-1297`。

### 正确性层已与身份解耦（上游 #617 的核心诉求已兑现）

- 活跃任务绑定走 contextKey 三通道（显式 → env → 30s shell 票据），`.trellis/.runtime/sessions/<contextKey>.json`（`core/internal/trellis/active.go`；票据唯一性 `active.go:542-544`）。
- 「无身份即无活跃任务，绝不推断」：规格 §4（`docs/需求规格.md:168`）。
- 无身份全链路优雅降级：`task current` 返回 (无)、按任务引用写、mem 不看身份、注入照常。
- task.json（`store.go:60` 键清单）+ 任务目录（prd/design/implement/check/research，`paths.go:14-20`）= 进度权威，不依赖 workspace。

### 共享存储层（本任务要换的部分）

| 文件 | 写入方式 | 并行行为 |
|---|---|---|
| `workspace/<dev>/journal-N.md` | append-only，`.gitattributes` merge=union（`scaffold.go:771-774`） | 跨 worktree 安全；编号靠 `session.go:586-600` git grep 跨分支取最大收敛 |
| `workspace/<dev>/index.md` | 每次整体重写（`session.go` AddSession/recorder） | 无合并规则（故意，`scaffold.go:771`）；跨 worktree 冲突「预期内」人工择一侧（`session.go:1353-1364` 告警）；同 worktree 并行会话 last-writer-wins，无锁 |

- 自动提交纪律：`SafeTrellisPathsToAdd`（`session.go:1286-1297`）只 stage 当前 dev 目录 + 当前任务，注释引上游 #303。
- 读取端：`RecentTimeline`/`AllTimelineEntries`/`TimelineEntryBody`（`timeline.go:80-109`）解析 journal 区块；`session log`（`core/internal/cli/session.go:141-213`）与 hook 注入段（JOURNAL / RECENT SESSIONS，`sessionctx.go`）共用。
- journal-1.md 现状 1792/2000 行，轮转在即。
- `specrune mem`（`core/internal/cli/mem.go:94-142`）按 platform/时间/cwd 过滤宿主本地会话库，与身份和 workspace 无关；分工契约规格 §33.4（`docs/需求规格.md:2174-2186`）。

### 相关规格章节

- §4 核心机制（L133，身份三通道 L168）；§6.1-1 init 身份采集（L245）；§13 `TRELLIS_DEVELOPER`（L601/631）；§28 slug 映射（L1681/1690）；§33 journal 读侧（L2110-2219）。
- 改行为先改规格：本任务落地时需追加新节号（只追加不重排）并登记 workspace 写入语义变化。

## 二、上游方向

- **#617**（issue）：退役全局开发者身份 + workspace 机制；显式所有权、任务级证据、按需历史查询；历史数据原样保留不消费不改写。
- **#562**（讨论，设计细节）：核心不变量 = 「相互独立的会话/任务各自产生权威记忆记录；跨会话索引是可再生的投影视图，不是受跟踪权威文件」。逐会话记录（`sessions/<session-id>.json|.md`），索引改为查询时输出 / gitignore 缓存 / 显式渲染；验收 = 双 worktree 双向合并（A→B、B→A）无冲突、两条记录均存活、投影同时可见。
- **PR #618**：60 commits、486 文件、来自 castbox fork，**开放未合**；后续 commits 另引入 TaskId/生命周期原语与 path-free sessions。clean-room 不可抄，只对齐方向不对齐 schema。

## 三、差距结论

- 正确性层（显式所有权、任务证据、按需历史）：SpecRune 已达成，无需改动。
- 存储层：真正的拆除对象只剩「共享 journal 追加 + index 重写 + 身份路由路径」三件；本任务换掉前两件，第三件（身份→目录）本期冻结不动。
