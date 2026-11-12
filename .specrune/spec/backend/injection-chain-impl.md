# 注入链实现（`internal/specrune`）

> 讲会话上下文三个 mode 的区块组成与字节预算、子代理上下文候选的构造与裁剪、快照的
> `stable` 判定、`[workflow-state:*]` 面包屑的状态推导与渲染分支。
> **行为契约**见 [injection-chain.md](../injection-chain.md)（根目录散文）。
> 
> 2026-10-24：本文件与根目录的 `../injection-chain.md` 曾是两个同名的并列文件（一个行为契约、
> 一个 Go 实现）。两层合并为单层时先并成一份，随即因触达 32768 B 注入预算上限而按**纯搬运**
> 拆回独立文件——判据与语义一字未改，只是换了位置。锚点全部保留，故
> `req:injection-chain#<slug>` 与历史写法 `req:backend/injection-chain#<slug>` 都仍可解析。

---


## 签名 {#signatures}

```go
// specrune/sessionctx.go
type SessionBuildOptions struct{ SkipGit bool }                     // :162
func BuildSessionContext(repoRoot, contextKey string,
    opts SessionBuildOptions) (*SessionContext, error)              // :178
func RenderSessionText(ctx *SessionContext, cfg *Config) string     // :264
func RenderSessionStable(ctx *SessionContext, cfg *Config) string   // :286
func RenderSessionVolatile(ctx *SessionContext, cfg *Config) string // :305
func RenderRecordModeText(ctx *SessionContext,
    statuses map[string]string) string                              // :633

// specrune/context.go
const InjectionSentinel = "<!-- specrune-hook-injected -->"         // :217
const maxDirectoryFiles = 20                                        // :220
const blockSep = 2                                                  // :227
func CompileContext(p CompileParams) (*CompileResult, error)         // :233
func readManifest(repoRoot, taskDir, agent string) ([]candidate, []string) // :509
func dedupeCandidates(cands []candidate) []candidate                 // :562
func artifactCandidates(repoRoot, taskDir string) []candidate        // :672
func materializeFile(repoRoot string, c candidate, budget *Budget,
    maxFile, maxArtifact int) *materialized                          // :782
func materializeDirectory(...) []materialized                        // :864
func researchStaleNotice(repoRoot string, m materialized, head func() string) string // :929
func resolveContained(repoRoot, full string) (string, error)         // :981

// specrune/research_navigation.go
const EntryKindNavigation = "navigation"                             // :14
func compileResearchNavigation(repoRoot string, priority map[string]bool,
    maxTotal int) (string, []SnapshotEntry, []DroppedEntry, []string, error) // :24
func researchNavigationCandidates(repoRoot string,
    priority map[string]bool) ([]candidate, []DroppedEntry)           // :97

// specrune/snapshot.go
const SnapshotIndexVersion = 1                                      // :33
const MaxSnapshotIndex  = 50                                        // :40
const MaxSnapshotFiles  = 50                                        // :42
type SnapshotEntry struct { Kind, File, Reason, Source string; Bytes int; Truncated bool } // :54
type DroppedEntry struct{ Kind, File, Reason, Source string; Bytes int } // :70
func latestKey(kind, taskRef, agent, contextKey string) string      // :232
func SaveSessionSnapshot(repoRoot, contextKey, stableText,
    taskRef, taskName string) (*SnapshotMeta, error)                // :411
func markSnapshotStable(repoRoot, id string) (*SnapshotMeta, error) // :456

// specrune/workflow.go
const ( StatusNoTask = "no_task"; StatusTaskError = "task_error"
        StatusDelegated = "delegated" )                             // :327-337
const RoleSubagent   = "subagent"                                   // :343
const StaleStatusPrefix = "stale_"                                  // :346
func DeriveWorkflowStatus(active ActiveTask) string                  // :357
func DeriveWorkflowStatusForRole(active ActiveTask, role string) string // :379
func ResolveBreadcrumbKey(status string, cfg *Config) string         // :394
func DelegatedFallbackBreadcrumb() string                            // :429
func BuildBreadcrumb(w *Workflow, in BreadcrumbInput, cfg *Config) (string, bool) // :456
func ShouldSkipBreadcrumb(prompt, keyword string) bool              // :510
func ValidateWorkflow(w *Workflow) []string                         // :573
```

---

## 三个 mode 与区块组成顺序 {#modes-and-blocks}

`renderSessionMode`（`core/internal/cli/context.go`）。合法 mode 表是 `sessionModes`
（`core/internal/cli/context.go` 的 `sessionModes`）——**渲染分发与用法校验读同一张表**，因此「加了 mode 却没进报错清单」
不可能发生。**六个显式 mode + default**：

| mode | 渲染 |
|---|---|
| `stable` | `RenderSessionStable` |
| `volatile` | `RenderSessionVolatile` |
| `split` | **两个字段都填**（`Stable` + `Volatile`） |
| `record` | `RenderRecordModeText` |
| `packages` | `GetPackagesText` |
| `phase` | `w.Step(step)`，无 step 则 `w.PhaseIndex()` |
| `default` | `RenderSessionText`（缺省值） |

> **未知 mode 的两道闸**：
>
> 1. **CLI 路径**：`cmdContext` 在 `requireRepo` **之前**调 `validateSessionMode`，未知值返
>    `UsageError`（退出码 2）并列出全部合法 mode。非 SpecRune 目录里拼错 `--mode` 的用户要的
>    是「这个值不合法」，不是「这里不是 SpecRune 项目」。
> 2. **渲染层仍保留 default 兜底**（`core/internal/cli/context.go` 的 `renderSessionMode`）：hook-serve 桥的 `session.context`
>    直调 `localSessionContext`、**不经 CLI 校验**。让它在此报错等于把桥侧一个拼错的 mode 变成
>    整个请求失败——桥没有退出码契约可退回，代价（宿主会话丢上下文）远大于回退到 default。

### 三个 mode 各自的区块顺序

**default（`RenderSessionText`，`core/internal/specrune/sessionctx.go`）**：

```
SESSION CONTEXT          ← sessionHeader(:317)
## DEVELOPER             ← appendDeveloperSection(:328)
## GIT STATUS            ┐
## RECENT COMMITS        ┘ appendGitSection —— 根 + 每个包各一份
## CURRENT TASK
## ACTIVE TASKS
## MY TASKS
## PACKAGES              ← 非空才追加
## PATHS                 ← appendPathsSection(:584)
```

**stable（`RenderSessionStable`，`:286`）**：

```
SESSION CONTEXT (STABLE)
## DEVELOPER
## PACKAGES              ← 非空才追加
## RECENT SESSIONS       ← appendTimelineSection(:566)，无条目整段省略(:567)
                          （数据源：逐会话记录 `.specrune/sessions/<id>.md` 单代，
                            req:sessions-memory#read-side-single-generation）
## PATHS
```

**volatile（`RenderSessionVolatile`，`:305`）**：

```
SESSION CONTEXT (VOLATILE)
## GIT STATUS            ← appendGitStatusSection：branch + 变更数；脏时最多 5 条改动，
                          不列 ## RECENT COMMITS（会话内基本不变，逐轮重发是浪费）
## CURRENT TASK          ← Description 截断到 200 字符（rune，UTF-8 安全；仅 volatile，
                          default 保留全文——截断写在 volatile 的渲染分支里，不是共享段函数）
## TASKS                 ← ACTIVE / MY TASKS 合并：本人任务行尾 `@me`，
                          最多 10 条，超出 `...N more`；空状态一行
========================================   ← 收尾分隔线(:313)
```

**volatile 刻意比 default 短**：default 是会话启动快照（与上游逐字对齐），volatile 是每轮
都付的增量。两者的差异是预算决定，不是格式漂移——最近提交在 volatile 整段不出现，
任务清单也只列一遍。

### 三条不可调换的顺序纪律

1. **`DEVELOPER` 缺失即整块截断**（default `:266` / stable `:288`）。它是权威身份段，缺失时
   继续渲染后面的块等于把没有主人的上下文塞给模型。`RenderSessionVolatile` **不含**它——
   身份已给过。
2. **`RECENT SESSIONS` 只在 stable 段**：记录**会话中途永不变**（在收尾写一次），符合 stable
   定义；放进逐轮面是白付每轮字节。
3. **`volatile` 不重复 `PATHS`**，且尾部多一行 `====` 与 header 的收尾分隔线配对。改渲染函数时
   **两处分隔线要一起改**。

### 为什么 stable / volatile 拆开

稳定段进宿主 systemPrompt 段（**前缀缓存安全**），易变段走 append-only 消息
（req:injection-chain#injection-pipeline-hard-constraints）。**刷新动作会打断 prompt-cache 前缀，
缓存从 byte 0 失效**——症状表现为「成本上升」，与「内容陈旧」毫无关联
（`core/internal/specrune/injection_invariants_test.go` 记录）。

自动升级提示遵守同一条分界：宿主插件读 `.specrune/.state/auto-update.json`，把
「升级已启动 / 需重启宿主 / 手工命令」追加到易变段的 append-only 消息；它不参与
Go 的 volatile 渲染，也不得进入稳定段（req:cli-commands#auto-update-contract）。

`split` 是渲染 `stable` + `volatile` 的**唯一实现**（`core/internal/cli/context.go` 的 `sessionModes`）：一次
`BuildSessionContext` 后分两路渲染。**不要**为 stable 单独跑一次构建再调
`BuildSessionContext`——每次都要跑 git（status / for-each-ref / log），两次调用等于把 git 成本
翻倍，而逐轮注入超时预算只有 200ms（req:architecture#bridge-budget-tiers）。

`SessionBuildOptions.SkipGit`（`core/internal/specrune/sessionctx.go`）就是为此存在：`RenderSessionStable` 根本不读
git，采了也是白采。

---

## 字节预算表 {#byte-budget-table}

| 项 | 值 | 锚点 |
|---|---|---|
| `max_file_bytes` 默认 | **32768** | `core/internal/specrune/config.go` |
| `max_artifact_bytes` 默认 | **65536** | `core/internal/specrune/config.go` |
| `max_total_bytes` 默认 | **131072** | `core/internal/specrune/config.go` |
| 配置键读取 | `ContextInjectionLimits` | `core/internal/specrune/config.go` |
| 目录型条目最多展开 | **20** | `core/internal/specrune/context.go` |
| 块间分隔符记账 | **2**（`"\n\n"`） | `core/internal/specrune/context.go` |
| 快照索引保留上限 | **50** | `core/internal/specrune/snapshot.go` |
| 磁盘快照文件保留上限 | **50** | `core/internal/specrune/snapshot.go` |
| 逐轮注入体量测试闸门 | **15360** | `core/internal/specrune/injection_invariants_test.go` |
| git 最近提交条数 | **5**（仅 default / record 渲染；volatile 不列） | `core/internal/specrune/sessionctx.go`（根）/ `:78`（包） |

**闸门与实测差一个数量级**。这不是「可以放心放大」，而是说明**回归会立刻被测试抓住**。放大预算
前先想清楚：是内容变多了，还是「以防万一」预留的？后者会永久抬高中位数 prompt 的字节数。

---

## 候选构造与裁剪 {#candidate-selection}

### 构造顺序（`CompileContext`，`core/internal/specrune/context.go`）

| 条件 | 候选来源 |
|---|---|
| `agent == "research"` | 研究专用导航装配；递归发现 spec 根目录及嵌套 Markdown，根公共规范在前，主题组按 `interleaveGroups` 加权；只交付路径和简短主题，`Source:"scope"`、`Kind:"navigation"` |
| 否则且 `taskDir != ""` | 先 `readManifest`（读 `<taskDir>/<agent>.jsonl`），后 `artifactCandidates`（prd → design → implement） |
| `taskDir == ""` | 只留一条 Warning 进 `res.Warnings`（`:340`） |

### Research 导航与记录

**范围**：research 的启动规范交付；不适用于 implement/check 的正文物化。

- 导航递归覆盖规范根及深层目录，不继承 manifest 目录的 20 文件上限。每组 index.md 提前，其余路径稳定排序；无入口文件时仍可枚举。
- 标题只提供定位主题，不代替条款正文；读取采用现有 repoReal/workflowReal 包含检查，保留合法外置 workflow，越界链接不得泄漏正文或标题。
- `SnapshotEntry.Kind` 的可选 JSON 键为 `kind`；`navigation` 表示入口，缺失表示既有正文。`DispatchEntry` 同字段透传，Bytes 为实际导航行字节数，不是源文件正文体积。
- `DroppedEntry` / `DispatchDrop` 也携带可选 kind，导航遗漏与原正文裁剪在读取和展示时保持可区分；旧条目省略字段的语义不变。
- 正常未预加载正文不进入 Dropped。只有导航本身未交付时记录原因，预算遗漏/真实读取故障用块内摘要及 warning 汇总，不按所有未预加载正文逐条报警。
- 导航协议与遗漏摘要先预留预算；必需说明放不下时编译失败。结果块始终受 max_total_bytes 约束；后续宿主工具读取不属于该块预算。
- CLI、Hook、看板展示必须区分导航与正文；快照/底单只能证明启动交付，报告证据卡才列结论所依据的来源，不宣称采集了实际工具读取审计。

| 条件 | 结果 | 检测点 |
|---|---|---|
| 普通规范正文很大 | 仍仅交付导航，不因正文大小淘汰 | research 编译回归 |
| 根/深层/无 index.md | 文件仍可定位，重复编译字节稳定 | research 导航回归 |
| 导航超过预算 | 记真实遗漏并在块内汇总 | 编译块、Dropped 和 warning |
| 必需说明无法装入预算 | 编译错误，无成功空块 | CLI/Hook 编译失败处理 |
| 空/缺失规范树 | 块内明确暂无规范 | research 编译 |
| 规范根是悬空 symlink | 记 unavailable 及汇总诊断，不误报 absent/empty | 根 Lstat / research 回归 |
| 旧快照条目缺 kind | 按正文读取与展示，不改写历史 | 快照兼容回归 |

### 去重：`IsArtifact` 取**并集**

`dedupeCandidates`（`:555`）按规范化 `Rel` 去重、保留首次出现，但 `IsArtifact` 取**并集**。
理由：产物身份决定走 64 KB 还是 32 KB 上限，取交集会让「清单先选中、产物后出现」的路径落回
32 KB，**无声地把大产物截断**。

### implement/check 正文裁剪：先到先得，**无优先级**

| 候选形态 | 行为 | `Inlined` | 进 `Dropped` |
|---|---|---|---|
| 二进制 | 只写一行索引 | false | 是 |
| 超单文件上限 | `TruncateUTF8` 截断 | **true**（截断了也算「注入了」） | 否 |
| 预算不足（含块间分隔符） | 换索引行（自身仍过 `HasRoom`） | false | 是 |
| 索引行也放不下 | **该候选无块**，事实进 `res.Warnings` | false | 是（「预算已耗尽」） |
| 物化失败 | **无块**，`Dropped.Reason` 由 `materializeFailureReason` 给出 | false | 是（`:363`） |

**记账口径与度量对齐**：每块按 `len(block)+blockSep` 计账（`budget.Add(len(block)+blockSep)`），
`res.Bytes` 由 `len(res.Block)` 得出，故 `Used ≤ max_total_bytes` 蕴含
`res.Bytes < max_total_bytes`。

**先到先得意味着 `implement.jsonl` 的书写顺序会决定谁被裁掉。** 这是现状，不是 bug——但
**改清单顺序**会改变注入内容，属于行为变更。

### `DroppedEntry` 的字段不变式

`DroppedEntry`（`core/internal/specrune/snapshot.go`）：`File` / `Reason` / `Source`
（`manifest`∣`artifact`∣`scope`∣`directory`∣`guide`）/ `Bytes`。

> **不变式**：不可复用清单里声明的 `reason` 是「**为什么选中它**」，而 `Dropped` 里的 `reason`
> 是「**为什么没注入**」（`materializeFailureReason`，`core/internal/specrune/context.go`）。两个语义的字段名相同、
> 值域不同。改字段时不要把它们合流。

### research 报告的过期标注

物化成功的 research 报告（`isResearchDoc`，`core/internal/specrune/context.go`，**不问来源**——manifest / scope /
目录展开一视同仁）多一道版本核对：卡内 `revision` 与当前 HEAD 不相符 → 注入块**标题行之后**插入
过期警告（含锚定 rev、当前 HEAD、消费规则三要素，rev 用 12 位缩写，`researchStaleNotice`）。
相符的判定容忍**卡侧短缩写**：等值或 HEAD 的前缀都算锚定当前——手写卡、外部工具落盘常见 7~12 位
短 rev，全量比对会把它们永久误标过期。警告字节计入 `budget`、`Bytes` 同步增长、`Warnings` 记一条，
快照 Hash/Stable 相应变化——过期状态本身就是内容；预算放不下这条警告时**不插入块内**，降级为
`Warnings` 单独一条（fail-visible 但不破顶）。

**fail-soft 三分支**（返回空串，不标注）：无卡（旧格式）、非 git / rev-parse 失败（环境问题不是
过期）、rev 相符（常态）。**为什么是标注不是拦截**：报告 rev 落后 HEAD 是常态，硬闸等于禁止消费
任何早于最新提交的报告。

---

## 快照的 `stable` 判定 {#snapshot-stable}

| 路径 | hash 来源 | `stable` 怎么来 | 落盘 |
|---|---|---|---|
| 子代理 | `sha256(res.Block)`（`core/internal/specrune/context.go`） | 与**上一轮同任务同角色**的 `hash` 比：`prev.Hash == res.Hash`（`:448`） | **无条件落盘**，失败只加 Warning（`:482`） |
| 会话 | `sha256(stableText)`（`core/internal/specrune/snapshot.go`） | hash 相同 → **不新建记录**，改调 `markSnapshotStable` 就地标 `true`（`:421`） | 在 `SaveSessionSnapshot` 内部 |

> **不要把子代理的落盘语义套到会话路径上。** `SaveSessionSnapshot`（`core/internal/specrune/snapshot.go`）：
> `contextKey == ""` 直接返回，hash 相同走 `markSnapshotStable` **不新建**，只有 hash 变化才
> `SaveSnapshot`。

- **新记录 `Stable` 恒 false。** 会话路径同一会话里最新那份通常 `false`、更早那份 `true`——读侧
  不能把会话记录当子代理语义直接用（req:backend/disk-format#snapshot 已记）。
- **`contextKey == ""` 不记**：无会话身份的轮次不参与「同一会话」判据。

### 索引里的 `Latest`：**既有 ID 就地更新**

保存时把 `Latest[latestKey(...)]` 指向新 ID，而 `Items` 按 ID 匹配后**就地替换、不顶到最前**
（`core/internal/specrune/snapshot.go` 的 `SaveSnapshot`）。连续 stable 轮次走的是 `markSnapshotStable` 路径而非新建，所以每次都顶到
最前的话，时序会被冲成一串标记轮次、把「变化点在哪」这个唯一信息冲掉。

超 50 时删文件并 `pruneLatestKeys` 清掉指向已淘汰文件的键。

### Latest 键的命名空间

`latestKey`（`core/internal/specrune/snapshot.go`）：会话 = `"session|" + contextKey`；子代理 =
`taskRef + "|" + agent`（`taskRef` 为空时归一成 `-`）。**两个命名空间不交叉**——`session|abc` 与
`abc|implement` 是不同的桶。

---

## `[workflow-state:*]` 面包屑 {#workflow-state-breadcrumb}

### 取值链（`localWorkflowState`，`core/internal/cli/context.go` 的 `App.cmdInject`）

```
ResolveActiveTask(root, contextKey)            // cli/context.go:467
  → DeriveWorkflowStatusForRole(active, role)  // :468  workflow.go:379
  → 跳过逃生口 ShouldSkipBreadcrumb(prompt, keyword)  // :470
  → LoadWorkflow(root)                         // :477
      失败 → StatusDelegated ? DelegatedFallbackBreadcrumb() : "[workflow-state:<status>]"
  → BuildBreadcrumb(w, {TaskID, Status, Source, Platform}, cfg) // :456
```

### 状态推导（`core/internal/specrune/workflow.go`）

| 条件 | 状态 |
|---|---|
| 无指针 | `no_task`（`StatusNoTask`） |
| 指针存在但目录不在 | `stale_<source>`（`StaleStatusPrefix`） |
| `StatusHint` 为空（记录坏了） | `task_error`（`StatusTaskError`） |
| 其余 | **直接采用 `task.json` 的 status**，不折进固定枚举 |
| `role == "subagent"` × `no_task` | `delegated`（`StatusDelegated`，`DeriveWorkflowStatusForRole`） |

**只折 `no_task` 一档是有意的**：其余每档的动作指引（去修 `task.json` / 修指针 / 任务自身）**指向
不变**，折了会把「去修什么」也丢掉。`delegated` 替代 `no_task` 是因为 `no_task` 的建任务引导对在
岗子代理**结构上到不了**（req:injection-runtime#workflow-state-decision）。

### 渲染分支（`BuildBreadcrumb`，`core/internal/specrune/workflow.go`）

按顺序：

1. `w == nil` → `("", false)`
2. `ResolveBreadcrumbKey(status, cfg)`——按阶段派发方式选块，与宿主无关：
   planning 跟随 `dispatch.research`；in_progress 由 `dispatch.implement` /
   `dispatch.check` 两轴决定基础块、`<status>-inline`、`<status>-implement-inline`
   或 `<status>-check-inline`
3. 该 key 对应的块为空**且** key ≠ status → 退回基础状态块
4. 仍为空 → `StatusDelegated` 用 `delegatedBreadcrumbBody`，其余用 `genericBreadcrumbBody`
5. `ResolveEffectivePlatform` 非空 → `FilterPlatform`。**平台分支在渲染期被删掉，模型看不到
   `[Claude Code, Cursor]` 这类标记**
6. **填 `{task}`**：`TaskID != ""` 才替换
7. header：`TaskID != ""` → `Task: <id> (<status>)`，否则 `Status: <status>`
8. `<workflow-state>` … `</workflow-state>` 包裹

> **为什么 TaskID 为空时保留槽位**：填空串会产出 `Active task: ` 尾随空格。**填值而非删行**是
> req:breadcrumb-task-placeholder#breadcrumb-task-placeholder 的 R2：模板一个字都不动，删行会让
> 各平台各自的 `workflow.md` 与 req:backend/disk-format#workflow-placeholders 的逐字契约漂移。

### 刻意不加哨兵注释

面包屑**不加** `<!-- specrune-hook-injected -->`（`InjectionSentinel`）。那是子代理上下文注入的
约定，面包屑另加一份会让两处的**存在性判定互相干扰**——`injection_host_contract_test.go` 按哨兵
判定注入是否发生，并断言三份宿主资产与 Go 侧 `InjectionSentinel` **逐字相等**（识别只认新值）。

### 跳过关键字的匹配面

`ShouldSkipBreadcrumb`（`core/internal/specrune/workflow.go`）：匹配**大小写不敏感**，且**两侧必须不是词字符**
（`isWordCharStr`，含连字符——所以 `xno-specrune` / `no-specrunex` 都不算命中）。生效词只有配置的
那一个（`PromptInjectionSkipKeywords`）：未配置时是默认词 `no-specrune`（`core/internal/specrune/config.go`
的 `DefaultPromptInjectionSkipKeyword`），显式改了 `skip_keyword` 就只认自己的词，显式空串禁用逃生口。

### prompt 的取值来源按宿主分列——**两侧不同源，且都不可省**

逃生口能不能生效，完全取决于宿主有没有把**本轮 prompt 原文**送进 `workflow.state` 的 params。
两侧的取法**不一样**，因为两个宿主的「注入事件」与「prompt 事件」是否同源不同：

| 宿主 | prompt 来源 | 注入发生在 | 形态 |
|---|---|---|---|
| OpenCode | `session` 的 `prompt` 钩子 → `stashPrompt` 存进 `lastPrompt` Map（`plugins/opencode/src/plugin.ts` 的 `stashPrompt`），注入时按 `sessionID` 取（同文件的 `lastPrompt.get`） | `session` 的 `context` 钩子 | **与 prompt 事件不同源**，所以必须缓存；Map 上限 64（`LAST_PROMPT_LIMIT`） |
| Pi | `before_agent_start` 事件载荷自带的 `prompt` 字段，当场取当场用（`plugins/pi/src/extension.ts` 的 `currentPrompt`） | 同一个 `before_agent_start` 事件 | **与 prompt 事件同源**，不需要缓存 |

**三条纪律**：

1. **Pi 侧不得传空串充数**，宿主没给 prompt 时让该键不进 JSON。`""` 与「宿主没给 prompt」在 Go
   侧行为一致（都不跳过），但传空串会让链路**看起来**是接通的、掩盖真正的断点。**这条只约束
   Pi 侧**：OpenCode 侧 `lastPrompt.get(...) ?? ""` 是**刻意**的（取不到就按空串传、面包屑照发、
   不是故障故不告警），那边的链路本来就是通的。
2. 改这条链时，断言点要落在**帧上真的带了这个值**，而不是「代码里出现了 prompt 这个词」。
   `core/internal/cli/bridge_parity_e2e_test.go` 的 `prompt`、`promptshape` 与 `e2e` 三个场景：
   `prompt` 用假桥核对 `workflow.state` 的 params（能同时抓住「传空串」与「压根没传」）；`e2e`
   用**真 specrune 二进制**跑通「含关键字不注入、否则照常注入」的完整链路。
3. **宿主给 prompt 的形态要逐个跑**，不能只测字符串那一种。`currentPrompt` 同时接受裸字符串与
   `{text}` 对象，删掉 `{text}` 那条分支时只测字符串的用例**照样全绿**——`promptshape` 场景三种
   形态各跑一次真帧。缺失形态断言的是**该键不进 params**，不是「值为 undefined」：Go 侧两者行为
   一致，只有断言键的存在性才钉得住第 1 条纪律。

---

## workflow 模板两变体与两种占位符

> 本节已拆到 req:backend/workflow-templates#workflow-templates——触达注入预算上限后的**纯搬运**。

---

## 校验与错误矩阵 {#validation-error-matrix}

| 阶段 | 条件 | 结果 | 是否可观测 |
|---|---|---|---|
| 构建 | 未初始化仓库 | `NotInit` 标记，volatile 段只出 header（`core/internal/specrune/sessionctx.go`） | 注入块缺内容 |
| 构建 | `git` 不可用 | `GitInfo.IsRepo = false`，GIT STATUS 段给出「不是 Git 仓库」说明 | — |
| 渲染 | `DEVELOPER` 缺失 | **整块截断**（stable/default），只留 header | 注入块异常短 |
| 渲染 | stable 且无会话条目 | `## RECENT SESSIONS` **整段省略** | 正常 |
| 渲染 | 无 `*-inline` 块 | 退回基础状态块 | 正常 |
| 渲染 | workflow.md 缺失 | `delegated` 走专用兜底，其余退回 `[workflow-state:<status>]`（`core/internal/cli/context.go`） | 注入内容明显退化 |
| 面包屑 | 命中跳过关键字 | `Skipped = true` + `Reason`，**不返回块** | 宿主 `debug()` |
| 编译 | 清单零条目 | Warning，**但 `Entries` 仍非空**（`:421`） | stderr |
| 编译 | 目录型候选 > 20 | 只展开前 20 条 | `Dropped` |
| 编译 | 超单文件上限 | 截断且 `Inlined = true` | `SnapshotEntry.Truncated` |
| 正文编译 | 总预算耗尽 | 换索引行；索引行也放不下则无块 + `res.Warnings` | `Dropped` |
| 研究导航 | 总预算耗尽 | 导航遗漏汇总；必需说明放不下则错误 | 块内摘要 / 编译错误 |
| 快照 | 子代理落盘失败 | 只加 Warning，**结果照常返回**（`core/internal/specrune/context.go` 的 `CompileContext`） | stderr |
| 快照 | 会话 `contextKey == ""` | 静默不记（`core/internal/specrune/snapshot.go` 的 `SaveSessionSnapshot`） | 不可见 |

---

## 正例 / 基例 / 反例 {#examples}

**正例**——加一个注入块：写在**内容归属**的那一段渲染函数里，并同批改
`injection_invariants_test.go` 的体量闸门。

```go
// 对：新块属于 volatile 就加进 RenderSessionVolatile，不塞进 stable
func RenderSessionVolatile(ctx *SessionContext, cfg *Config) string {
    lines := sessionHeader("SESSION CONTEXT (VOLATILE)")
    lines = append(lines, ctx.NotInit)          // 身份与路径已在 stable 给过
    ...
}
```

**基例**——预算耗尽时的索引行，**保留而不是丢弃**：

```go
// 基例：没有预算也不删，模型仍然知道「这份规范存在、没读」
res.Dropped = append(res.Dropped, DroppedEntry{
    File: m.Rel, Reason: m.DropReason, Source: m.Source, Bytes: m.Original,
})   // context.go:377
```

**反例**——为 `stable` 单独跑一次构建：

```go
// 错：BuildSessionContext 每次都跑 git（status/for-each-ref/log），
//     两次调用把 git 成本翻倍，而逐轮预算只有 200ms
ctxStable, _ := specrune.BuildSessionContext(root, key, specrune.SessionBuildOptions{SkipGit: true})
ctxVol, _ := specrune.BuildSessionContext(root, key, specrune.SessionBuildOptions{}) // 又一次 git

// 对：一次构建，split 分两路渲染（cli/context.go:183）
ctx, _ := specrune.BuildSessionContext(root, key, opts)
res.Stable = specrune.RenderSessionStable(ctx, cfg)
res.Volatile = specrune.RenderSessionVolatile(ctx, cfg)
```

**反例**——给面包屑加注入哨兵：

```go
// 错：面包屑里塞 InjectionSentinel —— 注入存在性判定会同时被两处命中，
//     宿主与测试互相误判
block = "<!-- specrune-hook-injected -->\n" + block
```

---

## 必测项与断言点 {#test-assertions}

| 测试 | 断言点 | 文件 |
|---|---|---|
| 注入体量闸门 | stable+volatile 合计 ≤ **15360** 字节 | `core/internal/specrune/injection_invariants_test.go` |
| 逐轮瘦身预算 | volatile + 面包屑 ≤ 720 B（no_task）/ ≤ 1260 B（有任务），按 3.6 字符/token 折算 | `core/internal/specrune/sessionctx_budget_test.go` |
| stable 不含 volatile | `RenderSessionStable` 输出**不含** `GIT STATUS` / `## TASKS` | `sessionctx_render_test.go` |
| volatile 不重复身份 | `RenderSessionVolatile` 输出**不含** `DEVELOPER` / `RECENT SESSIONS` | `sessionctx_render_test.go` |
| 前缀缓存 | stable 段在两轮之间**逐字节相同** | `core/internal/specrune/injection_invariants_test.go` |
| 注入哨兵契约 | 注入块**恰好一处** `InjectionSentinel` | `injection_host_contract_test.go` |
| 面包屑槽位 | `TaskID != ""` 时渲染后**不留 `{task}`**、不产生尾随空格 | `breadcrumb_taskslot_test.go` |
| 无槽位块 | `no_task` / `delegated` 两块渲染后**原样不变** | `core/internal/specrune/breadcrumb_taskslot_test.go` |
| 面包屑内容 | 分支回退（inline → 基础块 → 兜底）逐条断言 | `breadcrumb_content_test.go` |
| `delegated` 角色 | `role=subagent` × `no_task` → `StatusDelegated` | `workflow_delegated_test.go` |
| 模板一致性 | `TestInstalledCanceledBlockMatchesTemplates` 逐字比对三处副本 | `workflow_consistency_test.go` |
| 必做步可达性 | 每条豁免各有一个用例（**同族形态逐条列全**） | `terminal_reachable_test.go` |
| 快照 stable | 子代理 hash 相同 → `Stable=true`（含首次基线、变化段、角色分桶隔离）；会话 hash 相同 → **记录数不变**、`latest` 指向未变 | `compile_stable_test.go` / `session_snapshot_test.go` |
| 去重并集 | 同一文件被清单与产物同时选中 → `IsArtifact` 为真 | `core/internal/specrune/compile_admission_test.go` |
| research 过期标注 | 过期 → 警告在**标题行之后正文之前**且含两个 rev 缩写；rev 相符 / 无卡 / 非 git 三分支**逐条**不标注 | `compile_research_stale_test.go` |
| research 导航 | 根目录/深层/无入口均可定位，正文哨兵不进入块；仅正文变更 hash 不变；真实导航超限一条汇总、极小预算失败 | `research_navigation_test.go` |
| 导航沙箱与记录 | 外置 workflow 合法；目录逃逸/循环和不可读文件可见；kind 贯通快照/派发，旧 JSON 正常读取 | `research_navigation_test.go` |
| 导航展示 | snapshot show 区分导航与旧正文，Codex Hook 明确导航交付数量 | `cli/research_navigation_test.go` |

> **同族形态必须逐条列全**：豁免 1（`task create` 内容）与豁免 2（未知阶段）**各要一个用例**。
> 只测其中一条时，漏改的那条**必然全绿**——漏改的正是没被断言的那条。

---

## Wrong vs Correct：`Dropped` 的两个 `reason` {#dropped-reasons}

```go
// 错：把「为什么没注入」写进不可复用清单的 reason，
//     或把两者合流成一个字段 —— 两者的值域不同
res.Dropped = append(res.Dropped, DroppedEntry{Reason: c.Reason})

// 对：Dropped.reason = materializeFailureReason(...)（为什么没注入）；
//     Entries.reason  = c.Reason（为什么选中它）。字段名同、语义不同
res.Dropped = append(res.Dropped, DroppedEntry{Reason: materializeFailureReason(repoRoot, c)})
```

**判据**：新增一个 `reason` 取值前，先问「这是回答『为什么选中』还是『为什么没选中』」。两处答案
不同，就不该共用一个枚举。
