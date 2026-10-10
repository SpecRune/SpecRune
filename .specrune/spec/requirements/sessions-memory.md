# 会话记录与记忆检索

## 注入上下文的归档路径自发现（PATHS Archive 行） {#archive-path-self-discovery}

### 背景 {#archive-path-background}

2026-09-26 实录：agent 要读已归档任务的 `task.json`，从注入上下文的
「Tasks: .specrune/tasks/」外推出 `.specrune/tasks-archive/2026-09/<task>/task.json`
——路径不存在，命令失败。归档真实位置 `.specrune/tasks/archive/<YYYY-MM>/`
只写在 workflow.md 与 specrune-meta 技能文档里；每会话必达的注入文本没有它，
`task list-archive` 帮助也只说「列出已归档任务」不给位置。agent 冷启动时
没有任何高可见度信号，只能猜——与 req:cli-contract#cli-self-discovery-contract 同类，自我纠错的第一跳踏空。

### 契约 {#archive-path-contract}

- SESSION CONTEXT 文本 `## PATHS` 段在 Spec 行后追加静态一行：
  `Archive: .specrune/tasks/archive/<YYYY-MM>/`。静态文本不触碰 req:injection-chain#injection-pipeline-hard-constraints 的
  前缀逐字节稳定约束。
- **登记偏差**：这是对「SESSION CONTEXT 与上游 get_context.py 逐字对齐」
  约定的显式偏离，先例为 v0.1.2「上游一致性让位于零使用事实」——一行静态
  路径消灭一类反复出现的路径幻觉，收益大于逐字一致的边际价值。
  sessionctx.go 头注同步标注，防止后人当对齐缺口「修」回去。
- 仅改文本渲染（`RenderSessionText`）；`--json` 模式不动（~~与控制台~~ 控制台已
  随 v0.4.0 删除），二者本就经 `ArchiveDir` 自行定位。

### 非目标 {#archive-path-non-goals}

- 不改 workflow.md 与技能文档（路径已写对）。
- 不给 `task list-archive` 帮助文本加路径——注入块覆盖高频场景，CLI 帮助
  属 req:cli-contract#cli-self-discovery-contract 范畴，按需另行处理。
- 不在注入文本里列归档内容（易变状态禁入注入块）。

### 守护机制 {#archive-path-guard}

`internal/trellis` 渲染测试：最小 SessionContext 渲染全文，断言 PATHS 段
Workspace / Tasks / Spec / Archive 四行齐备，Archive 行逐字符等于契约文本。
四行缺一即红——Archive 行被当「对齐缺口」删掉时，测试负责拦下。

## workspace 会话 journal 的读侧：时间线注入 + `session log`（2026-10-02 追加） {#workspace-session-journal-read}

### 背景：journal 此前只写不读 {#journal-read-background}

`.specrune/workspace/<dev>/journal-N.md` 是会话日志，但**从未进入任何后续会话的上下文**。
逐处核实（2026-10-02）：

- **注入只给路径与行数**：`sessionctx.go` 的 `appendJournalSection` 输出 `## JOURNAL
  FILE` + `Active file` + `Line count`，default / stable / volatile 三个渲染面都调它。
- **全仓零处读正文**：`workspace` 仅出现在 `specrune-meta`（讲目录结构）与
  `finish-work`（写）。唯一跨会话回忆机制 `specrune-session-insight` 全文只指向
  `specrune mem`，而 mem 读的是宿主本地会话库（Pi JSONL / OpenCode SQLite）。
- **上游同款缺口，非 fork 所致**：上游 `common/session_context.py` 的
  `get_context_text` 同样在该段收尾。而上游文档写着 "the AI knows what you did
  yesterday"，架构图把 session history 画进输入端——宣传与实现不符。
- **代价是白付的**：每场会话为这份没人读的文件付一次自动提交、一次索引重生成、
  一次轮转判断；`journal-1.md` 已 1026 行 / 40KB。

### 角色定位与机制 {#journal-read-role}

**角色：跨会话时间线**——回答「做过什么、属于哪个任务、结果如何、接到哪」。与
`.specrune/spec/`（该怎么做，规范化）、`tasks/`（这次做什么）三者语域不重叠。

**机制：注入指针 + 下钻命令**，两者缺一不可——只注入则轮转后的跨文件拼接留给
模型；只加命令则重蹈「写了没人叫它读」的覆辙（本节 33.1 即其后果）。

- **注入面只取 stable**。依据：OpenCode 插件发 `session.context` + `mode: "split"`
  （`plugin_contract_test.go` 断言死），pi 走 hook-serve 同理——两条 hook 路径都
  **不经过 default**。stable 的定义是「会话内不变」，journal 条目只在 finish-work
  写一次，符合该定义；放 volatile 是白付每轮字节。
- **default 逐字节不变**：`TestRenderSessionTextDefaultByteStable` 锁死且注明与上游
  `get_context.py` 对齐，因此**不登记本节为上游偏差**。
- **段名不叫 `JOURNAL FILE`**：那个字样属于 volatile，且被
  `TestRenderSessionStableExcludesVolatile` 列为 stable 禁用词。用 `## RECENT SESSIONS`。
- **`specrune session log`**：`session` 族第二个子命令。排序**复用 `journalFiles()`**
  （已按数字后缀升序）——重写等于引入第二份可能分叉的实现。选项 `-n` / `--grep` /
  `--session` / `--json`。

### 字段取舍与体积（2026-10-02 dogfood 实测） {#journal-read-fields}

实测注入段 **462 字节**（验收线 300–500）。初版实测 **822 字节**，三处修正，每处先
站得住、顺带省字节：

| 修正 | 省 | 依据 |
|---|---|---|
| `task=` 只在与标题不同时输出 | ~216 B | 写入侧 `generateSessionContent` 写的是 `"**Task**: " + title`（`session.go:1092`），同一字符串打两遍是纯浪费；本仓标题全中文，一个字 3 字节 |
| `next:` 只挂最新一条 | ~90 B | 更早的 Next Steps 是历史事实而非待办，显示它会诱导模型执行已过期动作 |
| 提示语合并为一行、不复述选项 | ~78 B | 注入职责是指路；选项形式在 `session log --help` |

两条实测教训（均已落进代码注释）：

1. **去重一度完全失效**：拿**截断后**的两个串比较，而标题与任务的 rune 上限不同
   （28 / 24），截断后长度必然不等。判据必须是**原文**相等，截断只用于显示。
   症状是字节数从 775 怎么都降不下来。
2. **`**Task**` 并非恒等于标题**：「按构造相同」只对**当前写入侧**成立。实测
   Session 34 的标题是「删除 console API（fork 改 Rust 直…」，其 Task 是「删除
   console API（52mzd fork 改 Rust 直读磁盘…」。写成「刻意如此」而拿不出覆盖历史
   条目的依据，是把待核实的事实当成已确认（quality-guidelines 明令：指不出依据就写
   「待核实」）。据此，任务归属实际由**标题**承载，`task=` 栏在多数条目上不提供
   额外信息。

摘要**不注入 `### Summary` 正文**（实测最长的能占一整屏）。`Next Steps` 缺失静默
省略，不告警——36 条历史里 25 条没有，回填成本高于收益。

### 与 `mem` 的分工 {#journal-read-vs-mem}

写侧同步补 `--next-step`（`finish-work.md` 第 4 步此前只传 title/commit/summary，
该 flag 存在却从不传；实测填充率仅 11/36 是**写侧缺口**不是数据缺失）。跨会话回忆
形成分工，顺序不可颠倒：

- **`session log`**（已蒸馏 / 进版本库 / 跨机器跨宿主）：做过什么、属于哪个任务、
  结果如何、接到哪。
- **`specrune mem`**（原始对话 / 单机 / 宿主私有 / 可被清理）：当初**为什么**那么定。

顺序错了两边都拿不到最优答案：journal 摘要有损，mem 跨库搜索常捞出无关会话。
路由落在 `specrune-session-insight` 的分流表，`brainstorm` 第 2 步与 `break-loop`
第 2 节各加一行指回它（单一出处，不复制内容）。

### 磁盘格式未变 {#journal-read-disk-format}

`### Next Steps` 段落的渲染代码早已存在（`renderBulletSection`），本节只是让命令
文档开始传值，落盘形态不变；`index.md` 的摘要表（`| # | Date | Title | Commits |
Branch |`，丢 `Task` / `Status` 两列）**不改**——改它是磁盘格式变更（fork 直读），
且对注入零帮助（摘要从 journal 解析，不读 index）。故**不动 `disk-format.md`**。

模板改动 ×5 与安装副本 ×7 同批（内容一致，字节差为 Windows CRLF）。
`.template-hashes.json` **有意不刷新**：改资产时同步手改安装副本会让哈希记录陈旧
（既有现象——`.specrune/workflow.md` 早就在 update 的「被你改过」列表里），而
`specrune update --yes` 会连带重写本节不涉及的 `workflow.md`，代价不对等。

### 守护机制 {#journal-read-guard}

- **接线必须有测试**：解析层与渲染层各自为政时，**中间那行 `ctx.Timeline = …` 没人
  测**——变异验证（注释掉该行）曾使 `./internal/trellis/` 与 `./internal/cli/` 全套
  仍绿，而真实注入里会静悄悄地少掉整段。`TestBuildSessionContextCarriesTimeline` 从
  磁盘出发走真实入口钉死它，并断言 stable 有、default 无。
- **轮转顺序变异验证**：`journalFiles()` 改回字典序 → `TestTimelineNumericOrder…`
  与 `TestSessionLogNumericOrderAcrossRotation` 双双变红。实测字典序输出为
  `… #2 #12 #11 #10 #1`——条数齐全、每条字段完整，**看起来完全正常而顺序全错**。
- **skill frontmatter 必须宿主可解析**：`description` 是 YAML plain scalar，出现
  `: `（冒号加空格）会让宿主解析失败并**静默不注册该技能**（2026-10-02 实测：
  `specrune-session-insight` 直接从宿主技能列表消失，而全套测试全绿——原
  `TestAssetsAreNonEmpty` 只查文件非空）。`TestSkillFrontmatterIsHostLoadable` 钉住
  该约束并校验 `name` 与目录名一致（宿主以 name 注册，不一致会加载成另一个 ID）。
- **退出码契约**：无 journal = 0 + 提示（查询无结果不是失败）；`--session` 未命中 = 1
  （履行不了请求，非用法错误）；`-n 0` / `--session x` / `--grep`+`--session` = 2
  （`usagef`）。三条均有断言。
- **`--json` 空值形状统一**：零命中时列表与检索两个分支都归一成 `[]` 而非 `null`。

### 写侧已废弃（2026-10-08，见 req:sessions-memory#session-record-authoritative） {#journal-write-side-retired}

本节 33.1–33.6 描述的**写侧**已废弃：`workspace/<dev>/journal-N.md` 不再追加、
`<dev>/index.md` 不再生成、journal 轮转与跨分支取号一并删除。会话收尾改写全局
逐会话记录 `.specrune/sessions/<id>.md`（req:sessions-memory#session-record-authoritative）。既有 `journal-*.md` 原样冻结为
只读历史，本节的**读侧**（`session log` / 注入段）继续有效，只是改为双代合并
（记录 + 旧 journal）后按时间投影显示序号；接口与输出形状不变。完整契约见 req:sessions-memory#session-record-authoritative。

> **2026-10-09 更新（req:sessions-memory#read-side-single-generation）：** 上文「既有 `journal-*.md` 原样冻结为只读历史」与
> 「读侧双代合并」两项口径已被 req:sessions-memory#read-side-single-generation 取代——journal 由 req:sessions-memory#journal-to-session-conversion 一次性迁移为记录，运行期
> 读侧收敛为单代、只认记录；接口与输出形状仍不变。

### JOURNAL FILE 注入段已删（2026-10-08，`10-08-journal-residue-cleanup`） {#journal-injection-removed}

req:sessions-memory#journal-read-background 记的 `appendJournalSection`（输出 `## JOURNAL FILE` + `Active file` +
`Line count`）已随 req:sessions-memory#session-record-authoritative 的存储改造删除：journal 不再追加、不再轮转，注入「写到第几
行」既无意义（`Line count: 1792 / 2000` 是轮转预算，对逐会话记录不适用），也不再有
读者。删除后 default / stable / volatile 三个渲染面都不再出现该段；
`## RECENT SESSIONS` 读侧不受影响（数据源仍是逐会话记录 + 旧 journal 双代合并）。
`ActiveJournalFile` / `CountLines` 随之成为孤儿，一并删除。工程契约见
`.specrune/spec/backend/injection-chain.md` §3。

> **2026-10-09 更新（req:sessions-memory#read-side-single-generation）：** 上文 `## RECENT SESSIONS` 的「记录 + 旧 journal 双代
> 合并」数据源已由 req:sessions-memory#read-side-single-generation 取代（读侧收敛为单代，journal 由 req:sessions-memory#journal-to-session-conversion 迁移后不再参与读取）。

本节按 §N 只追加规则新增。

---

## 任务记录 worktree 路径（2026-10-09 追加） {#task-worktree-path-record}

来源 issue #12 的收敛版：只做「记录 + 展示」，**不**建树、不清场、不设门禁。
本仓的 workflow 约定「所有修改新开 worktree」，但开完之后没有任何工具记得住
「这个任务在哪棵树」；三天后回来只能翻 shell 历史或逐个 `git worktree list`。
任务单上的 `worktree_path` 字段本就存在且恒为 `null`，把它用起来是一次启动
写入就能拿到的信息。

### 行为 {#worktree-path-behavior}

- **写入**：`specrune task start` 时，若当前 checkout 是 linked git worktree
  且该任务 `worktree_path` 为空，则写入**当前 worktree 根的绝对路径**
  （`filepath.Clean` 兜底）。
- **不写**：在主检出内 `start` 不动该字段，保持 `null`。
- **不覆盖**：字段非空时绝不改写，与 `branch` 同纪律——手工或先前写下的值
  必须挺过后续 `start`。
- **宽容失败**：写入失败不得让 `start` 失败（退出码仍为 0），以 `Warnings`
  如实报告；此时 `worktree_path` 未被改动，与分支写失败同一形态。
- **展示**：`context`（default / volatile / split 的 `CURRENT TASK` 段）、
  `task show`、`task start` 人读输出在有值时各增一行；`context --json` 的
  `CurrentTask` 与 `task show --json` / `task list --json` 的 `TaskSummary`
  增加 `worktreePath` 键，空值省键（`omitempty`）。**无值时所有输出与改动前
  逐字节相同**。

### 判据与锚点 {#worktree-path-criteria}

| 项 | 判据 / 锚点 |
|---|---|
| 是否 linked worktree | `MainWorktreeRoot(repoRoot) != ""`（`trellis/worktree.go`）。它返回主检出根，只作**探测器**；写入的值是 `repoRoot` 本身 |
| 是否需写 | `str(data["worktree_path"]) == ""`（只填空） |
| 唯一写入点 | `recordStartState`（`trellis/store.go`），与 `branch` 同一次读写、同一个容错 |
| 值 | `repoRoot`（`requireRepo`/`FindRepoRoot` 已保证绝对且 Clean），再 `filepath.Clean` 兜底 |
| 契约字段 | `trellis.CurrentTask.WorktreePath`、`ipc.TaskSummary.WorktreePath`（均 `json:"worktreePath,omitempty"`） |
| 展示源 | `BuildSessionContext` 读 `t.Raw["worktree_path"]`；`TaskSummaryOf` 在值非空时加 `worktreePath` |
| 磁盘语义 | `.specrune/spec/backend/disk-format.md` §2 的 `worktree_path` 行（规范先行） |

### 明确不做（Out of Scope） {#worktree-path-out-of-scope}

- CLI 开 / 删 git worktree。
- 归档时自动清场，或报告「worktree 仍在 / 分支未合并」。
- `start` 时检测「另一 worktree 已占用同一任务」并提示或阻止（无锁，不做门禁）。
- 相对路径 / 便携化 / 跨机器路径解析（owner 已选绝对路径）。
- 新增 CLI 子命令或开放 `task set-field worktree_path`（只由 `start` 自动写）。

### 风险与留痕 {#worktree-path-risks}

- **可见性**：记录写进「发起 `start` 的那个 checkout」的 `task.json`。任务在
  worktree 内创建时，主检出于合并前看不到该记录——依赖「`start` 在 worktree
  内执行、记录随之提交」这一使用假设。
- **绝对路径含机器本地信息**（用户名 / 盘符），进 git 后对他人无意义；与
  `creator` / `assignee` 已是本地信息同量级，用户已接受。
- 回滚：纯新增字段值，老代码读 `task.json` 忽略该键；`worktree_path` 是既有
  键、无需迁移。回滚后已写入的值成为「无人读的占位」，无数据损坏。

## `mem search` 评分与作用域契约（2026-10-09 追加） {#mem-search-scoring}

修复 issue #9 的三处缺陷后固定下来的对外契约。四条都是**行为语义**，
`--json` 键集与文本渲染格式不变（req:sessions-memory#search-external-shape）。

### 命中计数轮级化 {#hit-count-per-round}

`Hit.UserCount` / `Hit.AsstCount` / `Hit.Count` 的单位是**有命中的轮数**，不是
token 出现次数。一轮命中当且仅当**每个**关键词 token（大小写不敏感）都出现在
该轮里；命中时该轮按角色计 1 次：用户轮 `UserCount++`，否则 `AsstCount++`，
与该轮内 token 重复出现多少次无关。`Hit.Count = UserCount + AsstCount`。

同一轮内关键词出现 N 次只计 1。摘录排序仍使用 token 每次出现的位置与词频
（覆盖率、稀有度），它不参与命中计数。

### 排序：广度优先、密度破平 {#sort-breadth-first-density}

```
breadth(h) = 3*h.UserCount + h.AsstCount            // 加权讨论广度，即 Match.Score
density(h) = h.TotalTurns==0 ? 0 : breadth(h)/h.TotalTurns
```

`SearchMemSessions` 按三级降序排列（保持稳定排序）：先比 `Score`（广度），
同分再比密度，最后比最近活跃 `Recency`。语义是「真正讨论该主题的轮数越多越
靠前；广度相同时更聚焦（密度高）的靠前」——密度从旧版的主排序键降为破平信号，
避免词频灌爆的注入型会话霸榜。

### cwd 大小写归一（darwin / windows） {#cwd-case-normalization}

`sameProject` 在比较前对两侧路径做大小写归一，但**仅限大小写不敏感的文件系统**：
`GOOS == "darwin" || GOOS == "windows"`。linux 保持逐字节大小写敏感不变。

这是**宿主文件系统**的形态归一（同一物理目录的不同大小写形态应命中），不是
JS 的 `toLowerCase` 语义，因此用 `strings.ToLower` 而非 `jscompat`，也不使用
`EvalSymlinks`（后者不纠正大小写）。仅改检索作用域判定的 `sameProject`；
`ListMemProjects` 聚合键等其它比较点不在范围内。

### `--cwd all` 保留字 {#cwd-all-reserved}

未给 `--global` 时，`--cwd all` 视为跨项目检索，等价于 `--global`：不按项目
限定（内部 `Filter.Cwd == ""`，scope 显示 `global`），不再被 `filepath.Abs`
拼成 `<cwd>/all`。`specrune mem help` 提示这一等价。`--global` 旗标本身早已
存在，不新增。

### 对外形状不变 {#search-external-shape}

`--json` 的键集与顺序、字段名（`score` / `hit_count` / `user_count` /
`asst_count` / `total_turns`）不变；文本渲染字段位置与分隔符不变。变更的只是
计数单位与排序语义：`score` 由旧版密度 `(3*u+a)/turns` 变为广度 `3*u+a`，
`hit_count` 等由 token 次数变为轮级次数。

## 逐会话权威记录与派生读取投影（2026-10-08 追加） {#session-record-authoritative}

### 背景与定位 {#record-background-positioning}

旧存储层把一次会话收尾写进共享的 `workspace/<dev>/journal-N.md`（追加）与
`workspace/<dev>/index.md`（整体重写）。前者有轮转上限，后者无合并规则、跨
worktree 靠人工择一侧；同 worktree 多会话并行时 index 是 last-writer-wins。
本节以**逐会话独立记录**取代这两者：每条记录是一个可稳定寻址的文件，并行会话
与 worktree 合并退化为「合并两个不同的文件集合」，冲突面归零。

- **记录是权威记忆**；不再有索引文件，浏览/检索走 `specrune session log`，
  机器上下文走注入段。
- **显示序号 `#N` 是投影视图**，不是存储值：读取端把记录与旧 journal 条目按时间
  合并排序后派生。稳定 ID 才是唯一寻址。
- **身份降为记录内元数据**：记录路径不含开发者名；无身份时 `developer` 字段为空，
  记录照常可写（延续 req:injection-chain#injection-core-mechanisms 的无身份优雅降级）。

本节按 §N 只追加规则新增；req:sessions-memory#workspace-session-journal-read 的写侧表述已标废弃（req:sessions-memory#journal-write-side-retired）。

> **2026-10-09 更新（req:sessions-memory#read-side-single-generation）：** 本节读侧相关的 req:sessions-memory#record-background-positioning 末条（读取端合并旧 journal 条目）、
> req:sessions-memory#record-read-dual-generation「双代聚合」与 req:sessions-memory#record-init-migration「无回填」表述已被 req:sessions-memory#read-side-single-generation 取代——迁移（req:sessions-memory#journal-to-session-conversion）落地后读侧收敛
> 为单代、只认记录。记录契约（req:sessions-memory#record-contract）、无索引（req:sessions-memory#record-no-index-file）、写侧（req:sessions-memory#record-write-flow-retry）、身份（req:sessions-memory#record-identity-metadata）
> 仍然有效。

### 记录契约 {#record-contract}

路径：`.specrune/sessions/<id>.md`，`<id>` = `YYYYMMDDTHHMMSS-<4hex>`（UTC；
文件名排序即时间序；同秒冲突靠 4hex 随机位，写入前查重，存在则换随机位重生成）。

记录 = YAML 风格 frontmatter + 与 journal 同构的正文章节：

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

- frontmatter 是**键值子集**（无嵌套、无引号语义）：`key: value`，值里的第一个
  冒号是分隔符，其余原样保留。未知键读侧保留、不整体丢弃（键集不封死）。
- 正文章节名与 journal 条目同构（`Git Commits` / `Summary` / `Main Changes` /
  `Testing` / `Next Steps`），读侧的字段抽取规则原样复用；`Status` 取自
  frontmatter（正文可缺 `### Status`）。
- 结构版本 `schema` 不兼容变更时递增；读侧对未知版本仍尽力解析。
- 畸形记录（缺闭合 `---`、缺 `id`）在读取时**跳过该条**，不整体失败——记录是
  可能被手改的用户数据。

### 无索引文件 {#record-no-index-file}

**不生成任何索引文件**。旧 `workspace/<dev>/index.md` 与工作区总索引
`workspace/index.md` 一并解除跟踪：追加 gitignore 规则 `workspace/index.md` 与
`workspace/*/index.md`（前者覆盖总索引，后者覆盖按开发者索引）+ `git rm --cached`
（先 `git ls-files` 判在跟踪中），本地文件与 git 历史保留。理由：index 是 journal 的派生投影、无脚本消费，信息源
全部保留，删除跟踪零信息损失。不新建任何缓存；浏览/查询直接读记录与旧 journal。

### 写侧流程与重试收敛 {#record-write-flow-retry}

会话收尾（`session record`）：

1. 组记录内容（复用 `SessionRecordOptions` 的字段提取）。
2. **重试收敛**：记录头带 `session`（宿主会话标识 / contextKey 派生，可空）。
   已有同 `session` 的记录 → 覆盖同一条文件（沿用原 `id` 与 `created`）；否则新
   生成 ID。替代原 journal 内指纹标记机制。
3. `MkdirAll .specrune/sessions/`，原子写 `<id>.md`。首次写入才建目录，init 不预建。
4. 自动提交只 stage **新记录文件 + 当前任务目录**（`SafeTrellisPathsToAdd` 扩展
   sessions 路径、移除 workspace 路径），提交与「无改动即跳过」幂等机制照旧。
5. 记录默认 `status: Completed`；自动提交被 gitignore 挡住或失败时改写为
   `status: Pending`（记录已落盘但未提交），重跑同 session 覆盖并重试提交。

不再：追加 journal、生成 index、跨分支取号、并行 worktree 告警。

### 读侧双代聚合与投影序 {#record-read-dual-generation}

> **已废弃（2026-10-09，req:sessions-memory#read-side-single-generation）：** 本节的双代聚合方案由 req:sessions-memory#read-single-generation 取代——`collectTimeline`
> 只聚合 `.specrune/sessions/<id>.md`，不再读旧 journal。下方为历史留档。

`RecentTimeline` / `AllTimelineEntries` / `TimelineEntryBody` **签名不变**：

- 聚合两代：记录用 `created` 作时间键；legacy 条目用 `**Date**:` 解析，失败回退
  journal 文件号 + 条目序。
- 稳定排序后按时间升序投影 `#N`（`Num = 位置`）。`TimelineEntry.Num` 语义变为
  投影序，**不再等于 journal 原文的 `Session N` 字样**（`grep` 原文不受影响）。
- `RecentTimeline` 返回最新 limit 条（降序）；`AllTimelineEntries` 升序。
- `TimelineEntryBody(repoRoot, num)` 在合并投影里按位置定位后返回原文（记录返回
  文件全文，legacy 返回区块原文）。

代价：投影 `#N` 随新会话插入漂移；每次读取需聚合全部条目（不再能只扫尾部）。

### init 与迁移 {#record-init-migration}

> **已废弃（2026-10-09，req:sessions-memory#read-side-single-generation）：** 「无回填、读取端双代合并」的既有仓库口径已由 req:sessions-memory#journal-to-session-conversion
> （迁移）与 req:sessions-memory#read-side-single-generation（读侧单代）取代；下方「既有仓库」一条为历史留档。

- **fresh 安装**不再铺设 journal/index 模板，不再写 `.gitattributes` 的 journal
  `merge=union` 规则；不预建 `.specrune/sessions/`（首次写入 `MkdirAll`）。
- **既有仓库**：无回填（旧 journal 只读兼容），首个新记录落到 `.specrune/sessions/`，
  读取端自动双代合并；旧 index 按 req:sessions-memory#record-no-index-file 解除跟踪。
- ~~`import` / `update` 对既有上游仓库仍可补 `.gitattributes` 归并规则（老 journal
  仍需 union 合并），不属 fresh init 路径。~~ **已废弃（2026-10-09，req:engineering#legacy-merge-union-removed）**：journal
  不再写入，该规则已由 `import` / `update` 撤除，本工具不再分发任何 `.gitattributes` 规则。

### 身份元数据化 {#record-identity-metadata}

`Developer()` 职责收窄为：记录内 `developer` 元数据、任务 assignee 默认值、
MY TASKS 过滤。**不再路由任何写入路径**——记录目录全局、与开发者名无关。
清空 `.specrune/.developer` 且无 `TRELLIS_DEVELOPER` 时，finish-work 仍能写记录，
`developer` 字段为空。

---

## 旧 journal → 逐会话记录的一次性转换（2026-10-09 追加） {#journal-to-session-conversion}

### 定位 {#conversion-positioning}

结构化搬迁（req:engineering#import-structured-migration）之后、幂等补缺之前，`import` 把旧 journal 逐块转成逐会话
记录（记录格式见 req:sessions-memory#record-contract / `disk-format.md` §1.1）。这是「保留历史 + 硬切新格式」
（req:sessions-memory#record-init-migration 原「无回填」表述由本节取代）的落地：journal 语料的解析知识只留在这次
一次性转换里，运行期读路径不再需要它。

### 契约 {#conversion-contract}

- **来源**：枚举 `.specrune/workspace/*/journal-*.md`（多开发者目录全部遍历）；
  `developer` 取来源目录名。解析复用读侧的 `journalFiles` / `splitTimelineEntries` /
  `parseTimelineEntry`，条目定义与迁移前读侧完全一致。
- **逐字保留**：每个可解析块转成 `<id>.md`，正文是该块的**原文**（含
  `## Session N:` 标题行与头部字段），不做摘要或改写；`title` / `Task` / `Branch` /
  `Status` 映射进 frontmatter，`Date` 派生 `created`（无 `Date` 时合成 `1970-01-01`），
  commits 保留在正文（读侧从 `### Git Commits` 解析，与正文同源）。
- **保序**：合成的 `created` 严格递增，使迁移后读侧的排序与迁移前逐条一致——
  跨天按 `Date`，同天按文件号 + 块序（同天条目在 `00:00:00` 基础上按序递增秒）。
  无 `Date` 的块视为最旧（合成日期 `1970-01-01`），与 legacy 读侧「无日期者排前」一致。
- **ID**：`YYYYMMDDTHHMMSS-<4hex>`（UTC）；4hex 由 `(developer, fileNum, seq)`
  确定性派生，写入前查重，碰撞换随机位。
- **幂等**：记录 frontmatter 记来源键 `legacy_source: <developer>|<fileNum>|<seq>`；
  已存在该来源键的块跳过。重复转换不新增、不改写。
- **坏块**：无 `## Session N:` 标题（`Num==0`）或文件内无任何块的，跳过并**逐条**
  计入 import 报告（来源 + 块序 + 原因）；个别坏块不让整批失败。
- **源 journal 移除**：转换成功后移除源 `journal-*.md`（原件已在 req:engineering#import-structured-migration 的全量备份
  中），工作区旧 journal 因此为空，运行期不会读到两份。
- **触发条件**：仅在存在 `.trellis` 的旧根路径（`cmdImportLegacy`）执行一次。

### `--dry-run` {#conversion-dry-run}

旧根 `--dry-run` 在既有报告外追加「将转换 N 条 journal 记录；将跳过 M 个坏块」，
不落盘。

---

## 读侧收敛为单代 + 补齐 sessions 保护（2026-10-09 追加） {#read-side-single-generation}

### 读路径只认逐会话记录 {#read-single-generation}

迁移（req:sessions-memory#journal-to-session-conversion）落地后，运行期读路径**不再读旧 journal**：`collectTimeline` 只聚合
`.specrune/sessions/<id>.md`，按 `created` 稳定排序投影 `#N`（记录缺 `created`
时视为最旧，同刻以记录 ID 兜底）。`RecentTimeline` / `AllTimelineEntries` /
`TimelineEntryBody` 签名不变；`TimelineEntryBody` 恒返回记录文件全文（不再有
legacy 区块原文这一支）。legacy journal 的解析（`journalFiles` /
`splitTimelineEntries` / `parseTimelineEntry` 等）**只保留在一次性转换器
`legacyjournal.go` 内**，读侧不再引用。

### `.specrune` 仓库的转换入口 {#specrune-repo-conversion}

req:sessions-memory#conversion-contract 的触发条件（仅在旧根 `cmdImportLegacy`）**由本节取代**：任何已是 `.specrune`
的仓库跑 `import`，也在备份之后、补缺之前执行**幂等**的 journal→记录转换——
只要 `.specrune/workspace/*/journal-*.md` 还在（例如已硬切 `.specrune` 但尚未迁移
历史的仓库，含本仓自身）。幂等判据仍是记录 frontmatter 的 `legacy_source`；已转换
条目跳过，源 journal 仍移除（原件在 import 全量备份中）。新根路径的 `--dry-run`
同样追加「将转换 N 条 / 将跳过 M 个坏块」预览，不落盘。

### `sessions/` 的保护与清单排除 {#sessions-protection-manifest-exclusion}

`.specrune/sessions/` 是**用户数据**（权威记忆），与 `workspace/` / `tasks/` / `spec/`
同级，必须：

- 进 `ProtectedPaths`：`update` 的任何模板/迁移动作都不得触碰；
- 进 `hashExcludePatterns`：不进 `.template-hashes.json`，因而 `update` 的
  「不再分发」差集不会把记录误报为孤儿（修 R7 缺口）。

---

## session log 时间线视图：`--timeline`（2026-10-10 追加） {#timeline-view-contract}

`specrune session log --timeline` 是同一批会话条目的**升序（旧→新）**视图：一记录一行，
行格式 `<日期> <#编号> <状态> <标题>`，空字段省略、标题**不截断**（截断会切掉 grep 要找的词）。

- **默认全部条数**（列表默认 3 条）；显式 `-n N` 取**最近 N 条**，仍正序。
- `--grep` 命中集与既有 `--grep` **相同**（判据同为富摘要行含关键词），只换渲染；
  零命中仍是查询结果（0 + 提示）。
- `--json` 输出 `[]TimelineEntry`（升序），复用列表的 `--json` 检查点
  （req:backend/cli-command-surface#json-bypass-discipline 计数不变）。
- `--timeline` 与 `--session` 用法错（2）；`-n` 非法 2；无记录 0；非 TTY / `--json` 零 ANSI。

**不引入存储侧「首行前缀契约」**：记录首行是 frontmatter 定界 `---`（req:sessions-memory#record-contract），
前缀与它冲突、且会造出平行的第二格式。可 grep 的稳定形态落在**视图**上（`#N` 同为投影，
req:sessions-memory#session-record-authoritative），磁盘格式零改动。裁决与备选见
`.specrune/tasks/10-10-session-log-timeline/design.md`。

