# 注入链与上下文编译（`internal/trellis`）

> 覆盖会话注入块的组成与字节预算、子代理上下文候选的构造与裁剪、快照的
> `stable` 判定、`[workflow-state:*]` 面包屑的状态推导与渲染分支、workflow 模板两变体
> 与两种占位符的语义。
> 不覆盖：帧协议与桥的预算分档（见 [ipc-protocol.md](./ipc-protocol.md)）、
> 磁盘结构与键集（见 [disk-format.md](./disk-format.md)）、
> CLI 命令面（见 [cli-command-surface.md](./cli-command-surface.md)）。
> **本文描述现状，不是愿望清单。** 每条事实带 `文件:行号`。

---

## 为什么这份规范是 code-spec {#why-code-spec}

注入链有四个**只有运行时才暴露**的耦合面：字节预算（超了 prompt 被截，症状是
「规范没注入」）、候选裁剪（顺序依赖，无优先级）、`stable` 判定（错了快照语义
反了）、面包屑分支（模板一个字改错，逐轮注入就少一条指引）。它们都没有编译期
检查，全靠**本文件逐条记死**。

---

## 1. 范围与触发 {#scope-and-triggers}

| 何时读本文 | 典型动作 |
|---|---|
| 改 `SESSION CONTEXT` 的区块顺序或增删 | 加一个注入块 |
| 改字节预算默认值或配置键 | 调 `max_file_bytes` / `max_total_bytes` |
| 改候选构造顺序或裁剪规则 | 加一类候选来源 |
| 改 workflow 模板 | 加状态块、加步骤、改措辞 |
| 排查「注入内容缺一块 / 超预算」 | 先查预算表，再查裁剪分支 |

**边界外**：`ValidateWorkflow` 的必做步可达性判据细节（本文件第 7 节只记触发与豁免）。

---

## 2. 签名 {#signatures}

```go
// trellis/sessionctx.go
type SessionBuildOptions struct{ SkipGit bool }                     // :149
func BuildSessionContext(repoRoot, contextKey string,
    opts SessionBuildOptions) (*SessionContext, error)              // :166
func RenderSessionText(ctx *SessionContext, cfg *Config) string     // :251
func RenderSessionStable(ctx *SessionContext, cfg *Config) string   // :273
func RenderSessionVolatile(ctx *SessionContext, cfg *Config) string // :289
func RenderRecordModeText(ctx *SessionContext,
    statuses map[string]string) string                              // :493

// trellis/context.go
const InjectionSentinel = "<!-- trellis-hook-injected -->"          // :217
const maxDirectoryFiles = 20                                        // :220
func readManifest(repoRoot, taskDir, agent string) ([]candidate, []string) // :445
func dedupeCandidates(cands []candidate) []candidate                 // :506
func artifactCandidates(repoRoot, taskDir string) []candidate        // :622

// trellis/snapshot.go
const SnapshotIndexVersion = 1                                      // :32
const MaxSnapshotIndex  = 50                                        // :39
const MaxSnapshotFiles  = 50                                        // :41
type DroppedEntry struct{ File, Reason, Source string; Bytes int }  // :67
func latestKey(kind, taskRef, agent, contextKey string) string      // :161
func SaveSessionSnapshot(repoRoot, contextKey, stableText,
    taskRef, taskName string) (*SnapshotMeta, error)                // :329
func markSnapshotStable(repoRoot, id string) (*SnapshotMeta, error) // :374

// trellis/workflow.go
func DeriveWorkflowStatus(active ActiveTask) string                  // :366
func DeriveWorkflowStatusForRole(active ActiveTask, role string) string // :390
func ResolveBreadcrumbKey(status, platform string, cfg *Config) string    // :404
func BuildBreadcrumb(w *Workflow, in BreadcrumbInput, cfg *Config) (string, bool) // :472
func ShouldSkipBreadcrumb(prompt, keyword string) bool              // :542
func ValidateWorkflow(w *Workflow) []string                         // :636

// trellis/scaffold.go / workflowtemplates.go
func DefaultWorkflowMD() string                                     // scaffold.go:144
func tddWorkflowMD() string                                         // workflowtemplates.go:71
```

---

## 3. 契约：三个 mode 与区块组成顺序 {#modes-and-blocks}

`renderSessionMode`（`cli/context.go`）。合法 mode 表见 `sessionModes`
（`cli/context.go`）——**渲染分发与用法校验读同一张表**，因此「加了 mode 却
没进报错清单」不可能发生。**六个显式 mode + default**：

| mode | 渲染 | 锚点 |
|---|---|---|
| `stable` | `RenderSessionStable` | `sessionModes` 表 |
| `volatile` | `RenderSessionVolatile` | `sessionModes` 表 |
| `split` | **两个字段都填**（`Stable` + `Volatile`） | `sessionModes` 表 |
| `record` | `RenderRecordModeText` | `sessionModes` 表 |
| `packages` | `GetPackagesText` | `sessionModes` 表 |
| `phase` | `w.Step(step)`，无 step 则 `w.PhaseIndex()` | `sessionModes` 表 |
| `default` | `RenderSessionText`（缺省值） | `sessionModes` 表 |

> **未知 mode 的两道闸**（2026-10-06 修，取代原「静默兜底」记法）：
>
> 1. **CLI 路径**：`cmdContext` 在 `requireRepo` **之前**调 `validateSessionMode`，
>    未知值返 `UsageError`（退出码 2）并列出全部合法 mode。用法校验先于环境
>    校验是本仓硬约束——非 SpecRune 目录里拼错 `--mode` 的用户要的是「这个值
>    不合法」，不是「这里不是 SpecRune 项目」。
> 2. **渲染层仍保留 default 兜底**：hook-serve 桥的 `session.context`
>    （`hookserve.go`）直调 `localSessionContext`、**不经 CLI 校验**。让它在此
>    报错等于把桥侧一个拼错的 mode 变成整个请求失败——桥没有退出码契约可退回，
>    代价（宿主会话丢上下文）远大于回退到 default 渲染。
>
> 修前的形态：拼错的 `--mode` 不报错，只是多付一次 `BuildSessionContext` 的
> git 采集（约 372ms）并返回全量块，退出码 **0**——一个「看似正常实则错误」的
> 结果，正是 req:cli-contract#ipc-payload-contract 反对的谎报成功。

### 三个 mode 各自的区块顺序

**default（`RenderSessionText`，`sessionctx.go:251-266`）**：

```
SESSION CONTEXT          ← sessionHeader(:302)
## DEVELOPER             ← appendDeveloperSection(:313)
## GIT STATUS            ┐
## RECENT COMMITS        ┘ appendGitSection —— 根 + 每个包各一份
## CURRENT TASK
## ACTIVE TASKS
## MY TASKS
## PACKAGES              ← 非空才追加(:261-263)
## PATHS                 ← appendPathsSection
```

**stable（`RenderSessionStable`，`:273-285`）**：

```
SESSION CONTEXT (STABLE)
## DEVELOPER
## PACKAGES              ← 非空才追加
## RECENT SESSIONS       ← appendTimelineSection(:430-441)，无条目整段省略(:431-433)
                          （数据源：逐会话记录 `.specrune/sessions/<id>.md` 单代，req:sessions-memory#read-side-single-generation）
## PATHS
```

**volatile（`RenderSessionVolatile`，`:289-300`）**：

```
SESSION CONTEXT (VOLATILE)
## GIT STATUS / ## RECENT COMMITS
## CURRENT TASK
## ACTIVE TASKS
## MY TASKS
========================================   ← 收尾分隔线(:298)
```

### 三条不可调换的顺序纪律

1. **`DEVELOPER` 缺失即整块截断**（`:253-256` / `:275-278`）。它是权威身份段，
   缺失时继续渲染后面的块等于把没有主人的上下文塞给模型。
   `RenderSessionVolatile` **不含**它——volatile 段在稳定段之后补，身份已给过。
2. **`RECENT SESSIONS` 只在 stable 段**（`:430-441`）：记录**会话中途永不变**
   （在收尾写一次），符合 stable 定义；放进逐轮面是白付每轮字节。
3. **`volatile` 不重复 `PATHS`**，且尾部多一行 `====`（`:298`）与
   `sessionHeader` 的收尾分隔线配对。改渲染函数时**两处分隔线要一起改**。

### 为什么 stable / volatile 拆开

`sessionctx.go:268-272` 原文：稳定段进宿主 systemPrompt 段（**前缀缓存安全**），
易变段走 append-only 消息（req:injection-chain#injection-pipeline-hard-constraints）。上游为此赔过 #533 → #541 → **#595**：
刷新动作打断了 prompt cache 前缀，缓存从 byte 0 失效。**症状表现为「成本上升」，
与「内容陈旧」毫无关联**（`injection_invariants_test.go:80-89` 记录）。

`split` 是渲染 `stable` + `volatile` 的**唯一实现**（`cli/context.go:186-192`）：
一次 `BuildSessionContext` 后分两路渲染。**不要**为 stable 单独跑一次构建再调
`BuildSessionContext`——每次都要跑 git（status / for-each-ref / log），两次调用
等于把 git 成本翻倍，而逐轮注入超时预算只有 200ms（req:injection-chain#injection-pipeline-hard-constraints）。

`SessionBuildOptions.SkipGit`（`:149-157`）就是为此存在：`mode=stable` 时 git 采集
发生在**构建阶段**，白跑约 372ms。**代价必须记清**：开着它时默认 mode 实测约
**466ms**（`:155`）。

---

## 4. 字节预算表 {#byte-budget-table}

| 项 | 值 | 锚点 |
|---|---|---|
| `max_file_bytes` 默认 | **32768** | `trellis/config.go:18` |
| `max_artifact_bytes` 默认 | **65536** | `trellis/config.go:19` |
| `max_total_bytes` 默认 | **131072** | `trellis/config.go:20` |
| 配置键路径 | `context_injection.max_file_bytes` 等 | `trellis/config.go:124` / `:129` / `:134` |
| 目录型条目最多展开 | **20** | `trellis/context.go:220` |
| 快照索引保留上限 | **50** | `trellis/snapshot.go:39` |
| 磁盘快照文件保留上限 | **50** | `trellis/snapshot.go:41` |
| 逐轮注入体量测试闸门 | **15360** | `injection_invariants_test.go:18-27` |
| 注入体量实测（stable+volatile） | 约 **1.8KB** | 同上 `:25-26` |
| git 最近提交条数 | **5** | `trellis/sessionctx.go:47` / `:81` |

**闸门与实测差一个数量级**（15360 vs 1.8KB）。这不是「可以放心放大」，
而是说明**回归会立刻被测试抓住**。放大预算前先想清楚：是内容变多了，还是
「以防万一」预留的？后者会永久抬高中位数 prompt 的字节数。

---

## 5. 契约：候选构造与裁剪 {#candidate-selection}

### 构造顺序（`trellis/context.go:299-318`）

| 条件 | 候选来源 |
|---|---|
| `agent == "research"` | `researchCandidates(repoRoot)` —— `.specrune/spec/` 下**每个子目录各成一条** `Kind:"directory"` |
| 否则且 `taskDir != ""` | 先 `readManifest(repoRoot, taskDir, agent)`（读 `<taskDir>/<agent>.jsonl`），后 `artifactCandidates`（prd → design → implement，`:313`） |
| `taskDir == ""` | 只留一条 Warning：`res.Warnings`（`:315-316`） |

### 去重：`IsArtifact` 取**并集**

`dedupeCandidates`（`:506-521`）按规范化 `Rel` 去重、保留首次出现，但 `IsArtifact`
取**并集**。理由：产物身份决定走 64KB 还是 32KB 上限，取交集会让
「清单先选中、产物后出现」的路径落回 32KB，**无声地把大产物截断**。

### 裁剪：先到先得，**无优先级**（`:332-380`）

| 候选形态 | 行为 | `Inlined` | 进 `Dropped` |
|---|---|---|---|
| 二进制 | 只写一行索引 | false | 是 |
| 超单文件上限 | `TruncateUTF8` 截断 | **true**（截断了也算「注入了」） | 否 |
| `!budget.HasRoom(len(block)+blockSep)` | 换索引行（索引行自身仍要过 `HasRoom`） | false | 是（`:922-937`） |
| 索引行/notice 自身也放不下 | **该候选无块**，事实进 `res.Warnings` | false | 是（原因含「预算已耗尽」） |
| 物化失败 | 只留索引行 | false | 是（`:337-347`） |

**记账口径必须与真实度量对齐**（2026-10-11）：每个进入 `parts` 的块按
`len(block)+blockSep` 计账，`blockSep = 2` 是块间分隔符 `"\n\n"` 的字节数
（`context.go:240-247`）；`res.Bytes = len(strings.Join(parts, "\n\n"))`。设 N 个块，
`Budget.Used = Σlen(block)+2N` 而 `res.Bytes = Σlen(block)+2(N-1) = Used-2`，于是
`Used ≤ max_total_bytes` 严格蕴含 `res.Bytes < max_total_bytes`。不记分隔符时块数一多
就会顶穿上限——2 字节 × N 不是可忽略量，而 `max_total_bytes` 约束的是**整个块**。

**先到先得意味着 `implement.jsonl` 的书写顺序会决定谁被裁掉。** 这是现状，
不是 bug 也不是特性——但**改清单顺序**会改变注入内容，属于行为变更。

### `DroppedEntry` 的字段不变式

`DroppedEntry`（`snapshot.go:67-72`）：`File` / `Reason` / `Source`
（`manifest`∣`artifact`∣`scope`∣`directory`∣`guide`）/ `Bytes`。

> **不变式（`context.go:338-341`）**：不可复用清单里声明的 `reason` 是
> 「**为什么选中它**」，而 `Dropped` 里的 `reason` 是「**为什么没注入**」。
> 两个语义的字段名相同、值域不同。改字段时不要把它们合流。

### research 报告的过期标注（2026-10-07 加）

物化成功的 research 报告（路径在 `.trellis/tasks/<task>/research/` 下的
.md，**不问来源**——manifest / scope / 目录展开一视同仁）多一道版本核对：
卡内 `revision` 与当前 HEAD 不相符 → 注入块**标题行之后**插入过期警告
（含锚定 rev、当前 HEAD、消费规则三要素，rev 用 12 位缩写，
`researchStaleNotice`）。相符的判定容忍**卡侧短缩写**：等值或 HEAD 的
前缀都算锚定当前——手写卡、外部工具落盘常见 7~12 位短 rev，全量比对
会把它们永久误标过期。警告字节计入 `budget`，`Bytes` 同步增长，
`Warnings` 记一条，快照 Hash/Stable 相应变化——过期状态本身就是内容；
预算放不下这条警告时**不插入块内**，降级为 `Warnings` 单独一条（警告
是物化判定之后加的账，无条件插入会顶穿 `max_total_bytes`——fail-visible
但不破顶）。**三类 notice（二进制索引行、候选索引行、目录超限裁决）自 2026-10-11 起同此
规则**：`HasRoom` 不过就不进块，事实由 `materialized.Warning` 字段带到 `res.Warnings`
（`context.go:888`/`:925`/`:977`）。同一条纪律的另一种失败方向——`res.Warnings` 是给宿主的
stderr 事实，子代理读不到它，所以「降级过」这件事必须同时留在 `Dropped` 或快照里。

**fail-soft 三分支**（返回空串，不标注）：无卡（旧格式，doctor 的账）、
非 git / rev-parse 失败（环境问题不是过期）、rev 相符（常态）。二进制与
预算耗尽的索引行不注入（没有正文可标）。**为什么是标注不是拦截**：
报告 rev 落后 HEAD 是常态，硬闸等于禁止消费任何早于最新提交的报告。

---

## 6. 契约：快照的 `stable` 判定 {#snapshot-stable}

| 路径 | hash 来源 | `stable` 怎么来 | 落盘 |
|---|---|---|---|
| 子代理 | `sha256(res.Block)`（`context.go:409-410`） | 与**上一轮同任务同角色**的 `hash` 比：`prev.Hash == res.Hash`（`:412-417`） | **无条件落盘**，失败只加 Warning（`:447-449`） |
| 会话 | `sha256(stableText)`（`snapshot.go:333-334`） | hash 相同 → **不新建记录**，改调 `markSnapshotStable` 就地标 `true`（`snapshot.go:339-341`） | 同上 |

> **两条路径的「落盘」列都指子代理那一侧**（`SaveSnapshot` 的无条件落盘 + 失败只加
> Warning）。会话路径的落盘在 `SaveSessionSnapshot`（`snapshot.go:329-362`）内部完成：
> `contextKey == ""` 直接返回，hash 相同走 `markSnapshotStable` **不新建**，
> 只有 hash 变化才 `SaveSnapshot`。**不要把子代理的落盘语义套到会话路径上。**

- **新记录 `Stable` 恒 false。** 会话路径同一会话里最新那份通常 `false`、更早那份
  `true`——读侧不能把会话记录当子代理语义直接用（`disk-format.md` §5 已记）。
- **`contextKey == ""` 不记**（`snapshot.go:330-332` 返回 `(nil, nil)`）：无会话身份的
  轮次不参与「同一会话」判据。

### 快照索引 index.json（路径由 `core/internal/trellis/snapshot.go:153-155` 拼出）的 `Latest`：**既有 ID 就地更新**

`snapshot.go:195` 把 `Latest[latestKey(...)] = rec.Meta.ID` 指向新 ID，而 `Items`
按 ID 匹配后**就地替换、不顶到最前**（`:202-214`）。理由写在 `:197-201`：
连续 stable 轮次走的是 `markSnapshotStable` 路径而非新建，所以每次都会顶到最前的话，
时序会被冲成一串标记轮次、把「变化点在哪」这个唯一信息冲掉。

超 50 时删文件并 `pruneLatestKeys` 清掉指向已淘汰文件的键（`:216` / `:258`）。

### Latest 键的命名空间

`snapshot.go:161-169`：会话 = `"session|" + contextKey`；子代理 = `taskRef + "|" + agent`
（`taskRef` 为空时归一成 `-`）。**两个命名空间不交叉**——`session|abc` 与 `abc|implement`
是不同的桶。

---

## 7. 契约：`[workflow-state:*]` 面包屑 {#workflow-state-breadcrumb}

### 取值链（`cli/context.go:426-469`）

```
ResolveActiveTask(root, contextKey)          // :431  trellis/active.go:1107
  → DeriveWorkflowStatusForRole(active, role) // :432  workflow.go:390
  → 跳过逃生口 ShouldSkipBreadcrumb(prompt, keyword)  // :434-439
  → LoadWorkflow(root)                        // :441
      失败 → StatusDelegated ? DelegatedFallbackBreadcrumb() : "[workflow-state:<status>]"
  → BuildBreadcrumb(w, {TaskID, Status, Source, Platform}, cfg) // :457-462
```

### 状态推导（`workflow.go:354-396`）

| 条件 | 状态 |
|---|---|
| 无指针 | `no_task`（`StatusNoTask`，`:324`） |
| 指针存在但目录不在 | `stale_<source>`（`StaleStatusPrefix`，`:352`） |
| `StatusHint` 为空（记录坏了） | `task_error`（`StatusTaskError`，`:330`） |
| 其余 | **直接采用 `task.json` 的 status**，不折进固定枚举 |
| `role == "subagent"` × `no_task` | `delegated`（`StatusDelegated`，`:333`） |

**只折 `no_task` 一档是有意的**（`:388`）：其余每档的动作指引（去修 `task.json` /
修指针 / 任务自身）**指向不变**，折了会把「去修什么」也丢掉。
`delegated` 替代 `no_task` 是因为 `no_task` 的建任务引导对在岗子代理**结构上到不了**
（req:injection-runtime#workflow-state-decision）。

### 渲染分支（`BuildBreadcrumb`，`workflow.go:472-533`）

按顺序：

1. `w == nil` → `("", false)`（`:473-475`）
2. `ResolveBreadcrumbKey(status, platform, cfg)`（`:476`）。**只有 Codex** 在
   `dispatch_mode: inline` 时才落 `<status>-inline`（`:404`）
3. 该 key 对应的块为空**且** key ≠ status → 退回基础状态块（`:478-481`）
4. 仍为空 → `StatusDelegated` 用 `delegatedBreadcrumbBody`，其余用
   `genericBreadcrumbBody`（`:482-491`）
5. `ResolveEffectivePlatform` 非空 → `FilterPlatform`（`:495-499`）。**平台分支在
   渲染期被删掉，模型看不到 `[Claude Code, Cursor]` 这类标记**
6. **填 `{task}`**（`:516-518`）
7. header：`TaskID != ""` → `Task: <id> (<status>)`，否则 `Status: <status>`（`:520-523`）
8. `<workflow-state>` … `</workflow-state>` 包裹（`:527-531`）

> **为什么 TaskID 为空时保留槽位**（`:506-518`）：填空串会产出 `Active task: ` 尾随
> 空格。**填值而非删行**是 req:injection-chain#breadcrumb-task-placeholder 的 R2：模板一个字都不动，删行会让 22 个
> 平台各自的 `workflow.md` 与 `disk-format.md` 的逐字契约漂移。

### 刻意不加哨兵注释

`workflow.go:469-471` 原文：面包屑**不加** `<!-- trellis-hook-injected -->`
（`context.go:217` 的 `InjectionSentinel`）。那是子代理上下文注入的约定，
面包屑另加一份会让两处的**存在性判定互相干扰**——`injection_host_contract_test.go`
按哨兵判定注入是否发生。

### 跳过关键字的匹配面

`ShouldSkipBreadcrumb`（`workflow.go:535+`）：匹配**大小写不敏感**，且**两侧必须不是
词字符**（含连字符，`:542-588`）。默认关键字 `no-trellis`
（`config.go:22`，配置键读取在 `config.go:144-151`）。

### prompt 的取值来源按宿主分列——**两侧不同源，且都不可省**

逃生口能不能生效，完全取决于宿主有没有把**本轮 prompt 原文**送进
`workflow.state` 的 params。两侧的取法**不一样**，因为两个宿主的「注入事件」与
「prompt 事件」是否同源不同：

| 宿主 | prompt 来源 | 注入发生在 | 形态 |
|---|---|---|---|
| OpenCode | `session` 的 `prompt` 钩子 → `stashPrompt` 存进 `lastPrompt` Map（`plugin.ts:330-340`），注入时按 `sessionID` 取（`:558`） | `session` 的 `context` 钩子 | **与 prompt 事件不同源**，所以必须缓存；Map 上限 64（`LAST_PROMPT_LIMIT`） |
| Pi | `before_agent_start` 事件载荷自带的 `prompt` 字段，当场取当场用（`extension.ts` 的 `currentPrompt`，调用点 `:1376`） | 同一个 `before_agent_start` 事件 | **与 prompt 事件同源**，不需要缓存 |

> **为什么值得单独记一条**：Pi 侧此前**根本不传 prompt**，于是
> `ShouldSkipBreadcrumb("", "no-trellis")` 恒为 false——用户在 Pi 侧配了
> `skip_keyword` 不会关掉面包屑，且**没有任何报错**（配置项存在、Go 侧匹配逻辑
> 存在、只有一端没接线）。这类失效从宿主日志里完全看不出来。
>
> **三条纪律**：
> 1. **Pi 侧不得传空串充数**，宿主没给 prompt 时让该键不进 JSON。`""` 与「宿主没给
>    prompt」在 Go 侧行为一致（都不跳过），但传空串会让链路**看起来**是接通的、
>    掩盖真正的断点——本次修的就是这种断点。
>    **这条只约束 Pi 侧**：OpenCode 侧 `:558` 的 `lastPrompt.get(...) ?? ""` 是
>    **刻意**的（理由见 `plugin.ts:327` 的注释：取不到就按空串传、面包屑照发、
>    不是故障故不告警）。那边的链路本来就是通的，`""` 是「本轮没缓存到」的忠实
>    编码，不是拿哨兵值冒充接线——两者不可混为一谈，故须分侧写。
> 2. 改这条链时，断言点要落在**帧上真的带了这个值**，而不是「代码里出现了 prompt
>    这个词」。实测见 `core/internal/cli/bridge_parity_e2e_test.go` 的 `prompt`、
>    `promptshape` 与 `e2e` 三个场景：`prompt` 用假桥核对 `workflow.state` 的 params
>    （能同时抓住「传空串」与「压根没传」）；`e2e` 用**真 specrune 二进制**跑通
>    「含关键字不注入、否则照常注入」的完整链路。
> 3. **宿主给 prompt 的形态要逐个跑**，不能只测字符串那一种。`currentPrompt` 同时
>    接受裸字符串与 `{text}` 对象，删掉 `{text}` 那条分支时只测字符串的用例**照样全绿**
>    （mutation 验证实测过）——`promptshape` 场景三种形态各跑一次真帧，才轮得到
>    「宿主换一种给法」被抓住。缺失形态断言的是**该键不进 params**（`!("prompt" in p)`）
>    而不是「值为 undefined」：Go 侧两者行为一致，只有断言键的存在性才钉得住上面
>    第 1 条纪律。

---

## 8. 契约：workflow 模板两变体与两种占位符 {#workflow-templates}

### 两变体

| | native | tdd |
|---|---|---|
| 构造函数 | `DefaultWorkflowMD()` `scaffold.go:144` | `tddWorkflowMD()` `workflowtemplates.go:71` |
| 状态块数 | **8**（含 2 个 `*-inline`） | **6**（无 `*-inline`） |
| 字符串字面量 | — | 全文件 `~~~`，不含反引号字符，是干净的 Go 原始字符串 |

**模板切换契约**（`workflowtemplates.go:9-13`）：native 写入后**必须刷新哈希**；
非 native 写入后**必须移除哈希条目**——否则 update 会静默把用户选定的变体
覆盖回 native。

### 两种占位符：形态相近，语义相反

| 占位符 | 语义 | 处理 | 计数 |
|---|---|---|---|
| `{task}` | **待填的模板槽位** | 逐轮渲染填成 `active.BreadcrumbID(root)`（`workflow.go:516-518`，req:injection-chain#breadcrumb-task-placeholder） | 三处副本共 **16 处**：native **6**（`trellis/scaffold.go:283/296/312/325/341/351`）、tdd **4**（`trellis/workflowtemplates.go:145/162/178/189`）、安装副本 **6**（`.specrune/workflow.md:139/152/168/181/197/207`）。**6 个含槽位的块各 1 处**——`no_task` 与 `delegated` **不含**（`workflow.go:510-511` 明写「`no_task` / `delegated` 两块不含槽位」） |
| `<task>` | **命令示例里的读法** | **不填** | 安装副本实测**命中 6 行、共 7 处**（`:209` 一行 2 个）：`:202`（completed）、`:209`（canceled，2 个）、`:210`（canceled）、`:212`（canceled）、`:322`、`:392`。**5 处在含槽位的块内**（202 / 209×2 / 210 / 212 = completed 1 + canceled 4），**另 2 处在步骤体里**（`:322` / `:392`）。模板侧另有 `scaffold.go:346,353,354,356,466,536` 与 `workflowtemplates.go:184,191,192,194,230,271` |

**`<task>` 不填的理由**：填了就是改写**交付给模型的命令原文**，与「输出格式与上游
逐字一致」冲突；模型能从首行 `Task: <id> (<status>)` 推出该代入什么。

> **计数纪律**：`grep -c '\-task'` 之类的计数会把两者算在一起。
> **数 `{task}` 必须带花括号**，数 `<task>` 必须带尖括号——两者命中行不重合，
> 但 `task` 单词计数重合。
>
> **代价已经付过一次**：2026-10-05 给检查子代理的前提是「`canceled` 块含 3 处
> `{task}`」——实为 1 处 `{task}` + 4 处 `<task>`。假前提本身无害，但它让检查去核
> 「计数是否自洽」，才顺藤摸出测试注释把两种形态混为一谈。

### `ValidateWorkflow`（`workflow.go:636`）

**唯一消费方是 `ValidateProject`（`ops.go:429-433`）**，结果**原样打印给人看，
不驱动任何自动修复**。

结构自检 4 项：`## Phase Index` / 至少一个状态块 / `#### 1.0` / 每个状态块非空。

`requiredStepReachability`（`:662`，req:task-workflow#validate-workflow-contract R1「必做步可达性」）：

| 判据 | 行为 | 锚点 |
|---|---|---|
| `[required]` 识别 | 判据是**前缀** `[required` 而非整个字面量 —— native 把它包在反引号里、tdd 裸写 | `:27` |
| 豁免 1 | 正文含 `specrune task create` 的步骤跳过 —— 它结构上不可能出现在自己阶段的块里。**判据是内容不是编号**：写死 `1.0` 同样错（req:consistency#workflow-surface-consistency R2 刚重编过 Phase 3 编号） | `:668-670` |
| 豁免 2 | 阶段不在 `phaseStatuses` 表里 → 无判据，`continue`。方向是**漏报，可接受**；硬报假阳性会让用户学会忽略整条检查 | `:671-677` |
| 引用识别 | 三种写法都认：单点 / 并列（`, & and then`）/ 区间（`- – — to through`） | `:46-53` |
| `rangeCites` | 端点按**字面**计入，**插值只在同阶段**做（跨阶段 `2.1-3.1` 会造出没人写过的 `3.0`） | `:766` |

---

## 9. 校验与错误矩阵 {#validation-error-matrix}

| 阶段 | 条件 | 结果 | 是否可观测 |
|---|---|---|---|
| 构建 | 未初始化仓库 | `NotInit` 标记，volatile 段只出 header（`sessionctx.go:291-293`） | 注入块缺内容 |
| 构建 | 无活跃任务指针 | `## CURRENT TASK` 显示 `(none)` | 用户看得见 |
| 构建 | `git` 不可用 | `GitInfo.IsRepo = false`，GIT STATUS 段不出 | — |
| 渲染 | `DEVELOPER` 缺失 | **整块截断**（stable/default），只留 header | 注入块异常短 |
| 渲染 | stable 且无会话条目 | `## RECENT SESSIONS` **整段省略** | 正常 |
| 渲染 | 无 `*-inline` 块 | 退回基础状态块 | 正常 |
| 渲染 | workflow.md 缺失 | `delegated` 走专用兜底，其余退回 `[workflow-state:<status>]`（`cli/context.go:363-378`） | 注入内容明显退化 |
| 面包屑 | 命中跳过关键字 | `Skipped = true` + `Reason`，**不返回块** | 宿主 `debug()` |
| 编译 | 清单零条目 | Warning，**但 `Entries` 仍非空**（`context.go:394-404`） | stderr |
| 编译 | 目录型候选 > 20 | 只展开前 20 条 | `Dropped` |
| 编译 | 超单文件上限 | 截断且 `Inlined = true` | `SnapshotEntry.Truncated` |
| 编译 | 总预算耗尽 | 换索引行，`Inlined = false` | `Dropped` |
| 编译 | 索引行/notice 自身也放不下 | 该候选无块，事实进 `res.Warnings` | `Dropped` + stderr |
| 快照 | 子代理落盘失败 | 只加 Warning，**结果照常返回**（`context.go:447-450`） | stderr |
| 快照 | 会话 `contextKey == ""` | 静默不记（`snapshot.go:330-332`） | 不可见 |

---

## 10. 正例 / 基例 / 反例 {#examples}

**正例**——加一个注入块：写在**内容归属**的那一段渲染函数里，并同批改
`injection_invariants_test.go` 的体量闸门。

```go
// 对：新块属于 volatile 就加进 RenderSessionVolatile，不塞进 stable
func RenderSessionVolatile(ctx *SessionContext, cfg *Config) string {
    lines := sessionHeader("SESSION CONTEXT (VOLATILE)")
    lines = append(lines, appendNewVolatileSection(lines, ctx)...)  // :305-317
    return strings.Join(lines, "\n")
}
```

**基例**——预算耗尽时的索引行，**保留而不是丢弃**：

```go
// 基例：没有预算也不删，模型仍然知道「这份规范存在、没读」
res.Dropped = append(res.Dropped, DroppedEntry{
    File: m.Rel, Reason: m.DropReason, Source: m.Source, Bytes: m.Original,
})   // context.go:351-356
```

**反例**——为 `stable` 单独跑一次构建：

```go
// 错：BuildSessionContext 每次都跑 git（status/for-each-ref/log），
//     两次调用把 git 成本翻倍，而逐轮预算只有 200ms
ctxStable, _ := trellis.BuildSessionContext(root, key, trellis.SessionBuildOptions{SkipGit: true})
ctxVol, _ := trellis.BuildSessionContext(root, key, trellis.SessionBuildOptions{}) // 又一次 git

// 对：一次构建，split 分两路渲染（cli/context.go:186-192）
ctx, _ := trellis.BuildSessionContext(root, key, opts)
res.Stable = trellis.RenderSessionStable(ctx, cfg)
res.Volatile = trellis.RenderSessionVolatile(ctx, cfg)
```

**反例**——给面包屑加注入哨兵：

```go
// 错：面包屑里塞 InjectionSentinel —— 注入存在性判定会同时被两处命中，
//     宿主与测试互相误判（workflow.go:469-471）
block = "<!-- trellis-hook-injected -->\n" + block
```

---

## 11. 必测项与断言点 {#test-assertions}

| 测试 | 断言点 | 文件 |
|---|---|---|
| 注入体量闸门 | stable+volatile 合计 ≤ **15360** 字节 | `injection_invariants_test.go:18-27` |
| stable 不含 volatile | `RenderSessionStable` 输出**不含** `GIT STATUS` / `MY TASKS` | `sessionctx_render_test.go` |
| JOURNAL 段已删 | 三个 mode（default/stable/volatile）都**不含** `JOURNAL FILE` | `sessionctx_render_test.go` |
| volatile 不重复身份 | `RenderSessionVolatile` 输出**不含** `DEVELOPER` / `RECENT SESSIONS` | `sessionctx_render_test.go` |
| 前缀缓存 | stable 段在两轮之间**逐字节相同**（缓存安全的实际判据） | `injection_invariants_test.go:80-89` |
| 注入哨兵契约 | 注入块**恰好一处** `InjectionSentinel` | `injection_host_contract_test.go` |
| 面包屑槽位 | `{task}` 渲染后**不留 `{task}`**、不产生尾随空格 | `breadcrumb_taskslot_test.go` |
| 面包屑内容 | 分支回退（inline → 基础块 → 兜底）逐条断言 | `breadcrumb_content_test.go` |
| `delegated` 角色 | `role=subagent` × `no_task` → `StatusDelegated` | `workflow_delegated_test.go` |
| 模板一致性 | `TestInstalledCanceledBlockMatchesTemplates` 逐字比对三处副本 | `workflow_consistency_test.go` |
| 必做步可达性 | 每条豁免各有一个用例（**同族形态逐条列全**） | `terminal_reachable_test.go` |
| 快照 stable | 子代理 hash 相同 → `Stable=true`（含首次基线、变化段、角色分桶隔离）；会话 hash 相同 → **记录数不变**、`latest` 指向未变 | `compile_stable_test.go` / `session_snapshot_test.go` |
| 去重并集 | 同一文件被清单与产物同时选中 → `IsArtifact` 为真 | `trellis/compile_admission_test.go:103` `TestDedupeKeepsArtifactIdentity`（**不在** `context_budget_test.go`——那个文件在 `cli/` 包且只测预算） |
| research 过期标注 | 过期 → 警告在**标题行之后正文之前**且含两个 rev 缩写；rev 相符 / 无卡 / 非 git 三分支**逐条**不标注 | `trellis/compile_research_stale_test.go` |

> **同族形态必须逐条列全**：豁免 1（`task create` 内容）与豁免 2（未知阶段）**各要
> 一个用例**。只测其中一条时，漏改的那条**必然全绿**——漏改的正是没被断言的那条。

---

## 12. Wrong vs Correct：`Dropped` 的两个 `reason` {#dropped-reasons}

```go
// 错：把「为什么没注入」写进不可复用清单的 reason，
//     或把两者合流成一个字段 —— 两者的值域不同
res.Dropped = append(res.Dropped, DroppedEntry{Reason: c.Reason})

// 对：Dropped.reason = materializeFailureReason(...)（为什么没注入）；
//     Entries.reason  = c.Reason（为什么选中它）。字段名同、语义不同（context.go:338-341）
res.Dropped = append(res.Dropped, DroppedEntry{Reason: materializeFailureReason(repoRoot, c)})
```

**判据**：新增一个 `reason` 取值前，先问「这是回答『为什么选中』还是
『为什么没选中』」。两处答案不同，就不该共用一个枚举。