# 文档原文摘录（逐字，不改写）

## 11. 需求规格 #597 那一行 + 表格完整形态

### 事实纠正：#597 在 §7，不在 §8

| 节 | 标题 | 锚点 |
|---|---|---|
| `## 7.` | 上游缺陷的正面修复清单 | `docs/需求规格.md:343` |
| `## 8.` | 风险与未决项 | `docs/需求规格.md:361` |

`docs/需求规格.md:356` 落在 §7 区间内（343–357）。PRD 写作「§8 待办表 #597」，**节号指称有误**，行号正确。

### §7 表格完整原文 —— `docs/需求规格.md:343-357`

```markdown
## 7. 上游缺陷的正面修复清单

| 上游 issue | 问题 | 本方案对策 |
|---|---|---|
| #549 / #608 | 会话身份跨嵌套继承导致任务误绑定 | 取消身份推断，绑定必须显式 |
| #511 | 创建任务时静默覆盖进行中任务 | 冲突检测并报错 |
| #415 | 多 worktree 合并时 Session 冲突 | 会话绑定文件按 worktree 天然隔离（各自 worktree 内的 `.trellis/.runtime/sessions/`） |
| #503 | 跨 OS 下 Python 命令探测结果写死进文件 | 无 Python 依赖，Go 交叉编译静态单二进制 |
| #595 | 注入导致 prompt-cache 前缀不稳定 | 字节稳定硬约束 + 快照可验证 |
| #573 | 大量任务在无规范上下文下运行 | 零条目清单门控 + 显式 bypass（与上游同构，把静默缺规范变成显式选择）；scope 自动匹配经裁决不做（上游无此机制，见 §4.1） |
| #537 | 子代理派发被误用为 Skill | 派发接口类型化校验 |
| #625 / #626 | 子进程退出码 0 但实际失败被误判成功 | 子代理生命周期由所探测运输层的终态体系判定并归一为扩展四值词表（GG 七值含 `steered`；NB 读顶层 `state` 与结果集、进程退出证明作底，§30.3-30.4），非 `completed` 一律映射 `isError`；进程内化后不再存在「退出码会说谎」的层 |
| #627 | 子代理默认不开放搜索工具 | 工具集由 `.pi/agents/*.md` frontmatter 按角色声明，pi-subagents 原生加载 |
| #597 | 任务归档后知识丢失 | 归档时生成任务摘要并回写规范 |
| #193 | 中文支持不足 | 全中文优先，文档与模板本地化 |
```

**§7 表只有 3 列，没有状态列；全表 12 行无任何完成标记。**

### §8 表头与既有「已兑现」类标记先例

`docs/需求规格.md:361-364` 表头：

```markdown
## 8. 风险与未决项

| 项 | 说明 | 应对 |
|---|---|---|
```

`grep 已兑现 docs/需求规格.md` → **0 命中**。既有标记形态是「已消解」「已废弃」「已随 vX 删除」，共两种句式：

**句式 A — 删除线 + 粗体（§8 表内，4 处先例）**

- `docs/需求规格.md:365`

```markdown
| ~~二进制分发~~ | **已消解**：`CGO_ENABLED=0 GOOS=... GOARCH=... go build` 一条命令出静态产物，`go tool dist list` 共 47 个 target | 发布期挂 GitHub Releases，或用 `goreleaser` 出多平台归档 |
```

- `docs/需求规格.md:366`

```markdown
| ~~语言版本颠簸~~ | **已消解**：Go 1 兼容性承诺覆盖语言与 stdlib，不存在 Zig 那种小版本破坏性变更 | 只需锁补丁版（`toolchain go1.27.1`）；详见 §10.1 |
```

- `docs/需求规格.md:368`

```markdown
| ~~开发环境未就位~~ | **已消解**：本机已装 `go1.27.1 windows/amd64`（scoop），实测可用 | 见 §10.1 |
```

- `docs/需求规格.md:374`（含「§N」与日期的最完整形态）

```markdown
| ~~**守护进程是单点故障**~~ | ~~它挂掉则全部会话失去注入~~ **已消解（2026-09-27，§26）**：注入链是宿主各自的子进程，**父子同生共死**——不存在「另一个进程挂掉、全局失去注入」这个状态。取而代之的降级面是**本进程内的桥不可用**（子进程异常退出），仍由微缓存 + 预算 + 熔断兜底（§26.5） | 微缓存 + 按方法分档预算，降级而非阻塞；熔断 3 次 / 冷却 30s |
```

- `docs/需求规格.md:381`

```markdown
| ~~名称不可独占~~ | **已消解**：改用 `SpecRune`，三平台无同域撞名 | 见 §11 |
```

**句式 B — 括注式（§9 里程碑表内，2 处先例）**

- `docs/需求规格.md:389`（节选）

```markdown
| M0 骨架 | ~~Go module 就位，守护进程支持惰性启动 / 单例 / 崩溃自愈，TS 扩展能连接并握手~~ **已废弃（2026-09-27，里程碑已过，编号保留）** | ...
```

- `docs/需求规格.md:392`

```markdown
| ~~M3 控制台~~ **已随 v0.4.0 删除** | ~~只读看板 + 快照回放与 diff~~ | 能解释「上一轮注入了什么、为何」（该职责由注入快照 + fork 直读承担） |
```

另有一处「改写」形态，`docs/需求规格.md:379`：

```markdown
| Windows 仓库路径大小写 | 路径大小写不敏感，同一仓库可能被识别成两个 | **改写（2026-09-27）**：~~同一仓库可能被注册两次~~ → 注册表随 D1 删除，比对对象改为**缓存键**（`filepath.Clean(repoRoot) + "\x00" + contextKey`，§26.3）与会话文件路径（§4.2）。**大小写折叠纪律继续有效**——子进程缓存按仓库根分桶，Windows 上 `C:\Repo` 与 `c:\repo` 若不折叠会各占一份缓存 | 路径比较统一做 `filepath.Abs` / `Clean` + 大小写折叠（`jscompat` 的 JS 语义，§10.3） |
```

**结论：§7 表内没有可沿用的同表先例。** 可沿用的句式来自 §8/§9，即 `~~原措辞~~ **已消解（YYYY-MM-DD，§N）**：说明`，或简写 `**已随 vX 删除**` / `**已兑现**`。§7 是「上游缺陷的正面修复清单」，语义是承诺而非进度跟踪，全表无一条被标记完成。

### 另一处引用 #597 的文档

`docs/功能对比-与上游Trellis.md:256`：

```markdown
| 归档时生成任务摘要并回写规范（§7 #597） | `ArchiveTask` 无摘要回写路径 | 中：#597 未真正闭环 |
```

`docs/功能对比-与上游Trellis.md:300`：

```markdown
| #597 | 任务归档后知识丢失 | 归档由 `task archive` 执行；知识回写靠 `workflow.md` Phase 3 + `specrune-update-spec` 技能——**是提示词约束，不是机制约束** | `.trellis/workflow.md` Phase 3 |
```

PRD 正文引作 `docs/功能对比-与上游Trellis.md:256`，与实测一致。

## 12. `disk-format.md` §1「目录布局」代码块原文全文

文件：`.trellis/spec/backend/disk-format.md`，节标题在 `:25`，引言 `:27`，代码块 `:29`–`:48`。

```markdown
## 1. 目录布局

权威出处 `trellis/paths.go` 包注释（与上游 paths.py 逐字对齐）：

```
.trellis/config.yaml                     配置（session_commit_message / packages / ...）
.trellis/.version                        项目版本号
.trellis/.developer                      gitignore 的开发者身份（name=<x>）
.trellis/workflow.md                     工作流定义 + [workflow-state:*] 面包屑块
.trellis/spec/<pkg>/<layer>/index.md     规范索引（纯 markdown，无 frontmatter）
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
```

块后紧跟的散列列表 `:50-71`（逐字）：

```markdown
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
```

实测确认：**代码块内无 `decisions/` 行，散列列表内亦无 `decisions/` 提及**（与 PRD 表格一致）。另注 `:54-55`「归档是**整目录搬移**……**不新增任何键**」——本任务将在归档之外向 `.trellis/spec/` 写入新文件，属于该节描述范围之外的新增行为。

## 13. Phase 3 三处原文（项目实例 + native 模板 + tdd 模板）

模板注册表：`core/internal/trellis/workflowtemplates.go:36-51`，native → `DefaultWorkflowMD()`（`:42`），tdd → `tddWorkflowMD()`（`:48`）。文件头注释 `workflowtemplates.go:15-16` 明确：**全文件不使用反引号，代码围栏一律用 `~~~`**。

### ① 项目实例 `.trellis/workflow.md`

**Phase Index 段 —— `.trellis/workflow.md:190-215`**

```markdown
### Phase 3: Finish

Verify, update the specs that the change made stale, commit, and archive.

<!-- Per-turn breadcrumb: Phase 3 (status='completed') -->
```
[workflow-state:completed]
Phase 3 — Finish. Active task: {task}
Step 3.2 spec update — load the specrune-update-spec skill. Read the target spec
file before editing it (a duplicate section is worse than a missing one), and skip
typo-level changes: that noise buries the real updates.
Step 3.3 commit code and spec updates together.
Step 3.4 verify every acceptance criterion in prd.md, then: specrune task archive <task>
Full text of any step: specrune context --mode phase --step N.N
[/workflow-state:completed]

[workflow-state:canceled]
Task {task} was canceled — abandoned, not finished. There is no wrap-up to do, and
it must not be flipped back to completed: that would erase the record of why.
To look at it: specrune task show <task>. To close the record: specrune task archive <task>.
To really pick it up again you need both, in either order — task start alone leaves it
canceled and task finish then refuses it:
  specrune task set-status <task> in_progress
  specrune task start <task>
[/workflow-state:canceled]
```
```

**正文段 —— `.trellis/workflow.md:366-401`**

```markdown
## Phase 3: Finish

#### 3.1 Debug retrospective `[on demand]`

If this task cost more than it should have, write down why while it is still
fresh. A retrospective that names a specific cause ("the spec said X but the code
did Y") is worth keeping; one that says "more testing needed" is not.

#### 3.2 Spec update `[required · once]`

If this change introduced a pattern, contract or convention that the specs do not
describe, update them now. Read the target spec file before editing it — a
duplicate section is worse than a missing one.

Skip this for changes that introduce nothing new. Updating specs for a typo fix
is noise that makes the real spec changes harder to find.

#### 3.3 Commit changes `[required · once]`

Commit the code and the spec updates together. A spec change without the code it
describes cannot be reviewed.

#### 3.4 Wrap-up reminder

Verify every acceptance criterion in `prd.md` before archiving. Then:

```bash
specrune task archive <task>
```

Archive flips the status to `completed`, unlinks children, clears the session
pointers aimed at it, moves the directory to `.trellis/tasks/archive/<YYYY-MM>/`,
and commits. Two details are deliberate: a `canceled` task keeps its status and
its empty completion date (archiving it as finished would erase the record of
why), and an already-set `completedAt` is never overwritten — that date is the
day the work finished, not the day it was filed away.
```

### ② native 模板 `core/internal/trellis/scaffold.go`

**Phase Index 段 —— `scaffold.go:334-359`**（与 ① 的 `.trellis/workflow.md:190-215` 逐字相同，仅代码围栏写成 `+ "\`\`\`" +`）

```go
### Phase 3: Finish

Verify, update the specs that the change made stale, commit, and archive.

<!-- Per-turn breadcrumb: Phase 3 (status='completed') -->
` + "```" + `
[workflow-state:completed]
Phase 3 — Finish. Active task: {task}
Step 3.2 spec update — load the specrune-update-spec skill. Read the target spec
file before editing it (a duplicate section is worse than a missing one), and skip
typo-level changes: that noise buries the real updates.
Step 3.3 commit code and spec updates together.
Step 3.4 verify every acceptance criterion in prd.md, then: specrune task archive <task>
Full text of any step: specrune context --mode phase --step N.N
[/workflow-state:completed]

[workflow-state:canceled]
Task {task} was canceled — abandoned, not finished. There is no wrap-up to do, and
it must not be flipped back to completed: that would erase the record of why.
To look at it: specrune task show <task>. To close the record: specrune task archive <task>.
To really pick it up again you need both, in either order — task start alone leaves it
canceled and task finish then refuses it:
  specrune task set-status <task> in_progress
  specrune task start <task>
[/workflow-state:canceled]
` + "```" + `
```

**正文段 —— `scaffold.go:510-545`**（与 ① 的 `.trellis/workflow.md:366-401` 逐字相同，反引号包内容转义为 `+ "\`x\`" +`）

```go
## Phase 3: Finish

#### 3.1 Debug retrospective ` + "`[on demand]`" + `

If this task cost more than it should have, write down why while it is still
fresh. A retrospective that names a specific cause ("the spec said X but the code
did Y") is worth keeping; one that says "more testing needed" is not.

#### 3.2 Spec update ` + "`[required · once]`" + `

If this change introduced a pattern, contract or convention that the specs do not
describe, update them now. Read the target spec file before editing it — a
duplicate section is worse than a missing one.

Skip this for changes that introduce nothing new. Updating specs for a typo fix
is noise that makes the real spec changes harder to find.

#### 3.3 Commit changes ` + "`[required · once]`" + `

Commit the code and the spec updates together. A spec change without the code it
describes cannot be reviewed.

#### 3.4 Wrap-up reminder

Verify every acceptance criterion in ` + "`prd.md`" + ` before archiving. Then:

` + "```bash" + `
specrune task archive <task>
` + "```" + `

Archive flips the status to ` + "`completed`" + `, unlinks children, clears the session
pointers aimed at it, moves the directory to ` + "`.trellis/tasks/archive/<YYYY-MM>/`" + `,
and commits. Two details are deliberate: a ` + "`canceled`" + ` task keeps its status and
its empty completion date (archiving it as finished would erase the record of
why), and an already-set ` + "`completedAt`" + ` is never overwritten — that date is the
day the work finished, not the day it was filed away.
```

### ③ tdd 模板 `core/internal/trellis/workflowtemplates.go`

**Phase Index 段 —— `workflowtemplates.go:172-197`**（围栏为 `~~~`）

```go
### Phase 3: Finish

Verify every acceptance criterion, update stale specs, commit, archive.

~~~ Per-turn breadcrumb: Phase 3 (status='completed')
[workflow-state:completed]
Phase 3 — Finish. Active task: {task}
Step 3.1 spec update — load the specrune-update-spec skill. Read the target spec
file before editing it (a duplicate section is worse than a missing one), and skip
typo-level changes: that noise buries the real updates.
Step 3.2 commit code and spec updates together.
Step 3.3 confirm every acceptance criterion in prd.md is backed by a passing test,
then: specrune task archive <task>
Full text of any step: specrune context --mode phase --step N.N
[/workflow-state:completed]

[workflow-state:canceled]
Task {task} was canceled — abandoned, not finished. There is no wrap-up to do, and
it must not be flipped back to completed: that would erase the record of why.
To look at it: specrune task show <task>. To close the record: specrune task archive <task>.
To really pick it up again you need both, in either order — task start alone leaves it
canceled and task finish then refuses it:
  specrune task set-status <task> in_progress
  specrune task start <task>
[/workflow-state:canceled]
~~~
```

**正文段 —— `workflowtemplates.go:258-277`**

```go
## Phase 3: Finish

#### 3.1 Spec update [required · once]

If the change introduced a contract the specs do not describe, update them now.

#### 3.2 Commit changes [required · once]

Commit code and spec updates together.

#### 3.3 Wrap-up

Verify every acceptance criterion in prd.md is backed by a passing test, then:

    specrune task archive <task>

Archive flips the status to completed and moves the directory to
.trellis/tasks/archive/<YYYY-MM>/. A canceled task keeps its status and its
empty completion date, and an already-set completedAt is never overwritten —
that date is the day the work finished, not the day it was filed away.
```

### 三处不同步的具体差异（模板不同步导致新项目行为不一致的落点）

| # | 差异 | ① workflow.md | ② native (scaffold.go) | ③ tdd (workflowtemplates.go) |
|---|---|---|---|---|
| 1 | Phase Index 段一句话摘要 | `:192` `Verify, update the specs that the change made stale, commit, and archive.` | `:336` 同左（一致） | `:174` `Verify every acceptance criterion, update stale specs, commit, archive.` |
| 2 | Phase 3 步骤编号 | 3.2 / 3.3 / 3.4（`:342`/`:345`/`:346`） | 同 ①（`:342`/`:345`/`:346`） | 3.1 / 3.2 / 3.3（`:179`/`:182`/`:183`）——**无 retrospective，整体错位一位** |
| 3 | archive 行为详略 | `:396-401` 含 `unlinks children, clears the session pointers aimed at it` | `:540-545` 同左（一致） | `:274-277` **无**「unlinks children / clears the session pointers」句 |
| 4 | 代码块围栏 | ` ```bash ` | `+ "\`\`\`bash" +` | 4 空格缩进（`:272`） |
| 5 | Step 3.4/3.3 措辞 | `verify every acceptance criterion in prd.md` | 同左 | `confirm every acceptance criterion in prd.md is backed by a passing test` |
| 6 | 正文段是否含 retrospective | 有（`:368-372`） | 有（`:512-516`） | **无** |

已有跨模板一致性测试可作回归闸门：

| 文件 | 说明 |
|---|---|
| `core/internal/trellis/workflow_consistency_test.go` | `:26-28` `func allTemplates(t *testing.T) []WorkflowTemplate { ... tpls := WorkflowTemplates() ... }` —— 遍历全部模板跑同一套断言 |
| `core/internal/trellis/validate_workflow_test.go` | `:19` 注释：「遍历 `WorkflowTemplates()`，而不是把同一套断言复制成两份。」；`:31` `ResolveWorkflowTemplate(id)` |
| `core/internal/trellis/workflowtemplates_notask_test.go` | `:21` `for _, tpl := range WorkflowTemplates()` |

`.trellis/spec/backend/index.md` 之外的 `docs/需求规格.md` §39（`:2868`）是「流程表面一致性：跨模板路由与失实描述」的专节，本任务改三处模板时需与该节口径一致。

## 14. `docs/需求规格.md` 的 §N 编号现状

- 顶层节标题正则：`^## N\.`，共 **40** 个。
- **最大节号 = 40**：`docs/需求规格.md:3026` `## 40. ValidateWorkflow 落实面包屑必做步不变量`。
- 编号 1–40 **连续无空洞**。
- 完整顶层节号清单（锚点）：

| 节 | 标题 | 行 |
|---|---|---|
| 1 | 背景与目标 | 28 |
| 2 | 已确认的关键决策 | 61 |
| 3 | 系统架构 | 86 |
| 4 | 核心机制设计 | 210 |
| 5 | 数据契约 | 307 |
| 6 | v0.1 功能范围 | 318 |
| 7 | 上游缺陷的正面修复清单 | 343 |
| 8 | 风险与未决项 | 361 |
| 9 | 里程碑 | 385 |
| 10 | Go 工程约束与依赖选型 | 397 |
| 11 | 命名核查记录（2026-09-23 实测） | 517 |
| 12 | 规格引用校验（specs --check） | 571 |
| 13 | 环境变量继承契约 | 610 |
| 14 | CLI 用法自发现契约 | 698 |
| 15 | 任务状态终结通路（task set-status） | 777 |
| 16 | IPC 参数完整性与自动提交的如实报告 | 880 |
| 17 | 注入上下文的归档路径自发现（PATHS Archive 行） | 956 |
| 18 | 控制台详情视图（任务 / 规范 / 子代理与会话） | 992 |
| 19 | 引导任务的去模板指令（2026-09-27 追加） | 1091 |
| 20 | CLI 交互样式体系（2026-09-27 追加） | 1133 |
| 21 | 控制台视觉系统与板块导航（2026-09-27 追加） | 1199 |
| 22 | 失效仓库条目的一键清理（repo prune，2026-09-27 追加） | 1245 |
| 23 | OpenCode 逐轮注入的 RPC 接线（2026-09-27 追加） | 1291 |
| 24 | shell 票据的 Windows 调用形态（2026-09-27 追加） | 1340 |
| 25 | 逐轮注入的预算分档与会话上下文缓存（2026-09-27 追加） | 1387 |
| 26 | 注入链终态：per-call stdio 子进程桥（2026-09-27 追加，2026-09-28 改写为 per-call） | 1449 |
| 27 | 逐轮会话快照（2026-09-28 追加） | 1634 |
| 28 | 落盘键的大小写映射：任务目录 slug 与平台/会话键（2026-09-29 追加） | 1687 |
| 29 | `upgrade` 命令：从 GitHub Release 自更新二进制（2026-09-30 追加） | 1794 |
| 30 | 子代理运输层多扩展兼容：GG+NB 双适配器（2026-09-30 追加） | 1853 |
| 31 | task create 的 slug 必须显式传入：废除缺省 Slugify 推导（2026-10-02 追加） | 2009 |
| 32 | 子代理会话的注入口径一致性：workflow-state 不得与全局任务表同块矛盾（2026-10-02 追加） | 2051 |
| 33 | workspace 会话 journal 的读侧：时间线注入 + `session log`（2026-10-02 追加） | 2116 |
| 34 | 注入链缺陷修复（2026-10-03 修订，§4.3 / §4.4 / §4.5 / §26.2 / §26.5 / §27 补记） | 2229 |
| 35 | 任务取消态与 `set-meta` 参数自纠错 | 2343 |
| 36 | 终态语义重构：`done` 并入 `completed` 与解绑解耦 | 2461 |
| 37 | 废弃资产自愈：`safe-file-delete` 首次投入使用 | 2628 |
| 38 | 面包屑路由层：块内容要能驱动 step、唤醒 skill | 2727 |
| 39 | 流程表面一致性：跨模板路由与失实描述 | 2868 |
| 40 | `ValidateWorkflow` 落实面包屑必做步不变量 | 3026 |

**按「只追加不重排」，本任务新增节应为 §41。**

节标题的追加日期标注惯例（供 §41 沿用）：`## 22. 失效仓库条目的一键清理（repo prune，2026-09-27 追加）`（`:1245`）、`## 35. 任务取消态与 set-meta 参数自纠错`（`:2343`，无日期）、`## 37. 废弃资产自愈：safe-file-delete 首次投入使用`（`:2628`，无日期）——两种形态都存在，后者更常见。
