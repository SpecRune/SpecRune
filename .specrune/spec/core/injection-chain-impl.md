# 注入链实现（`internal/specrune`）

> 讲会话上下文三个 mode 的区块组成与字节预算、子代理上下文候选的构造与裁剪、快照的
> `stable` 判定、`[workflow-state:*]` 面包屑的状态推导与渲染分支。
> **行为契约**见 [injection-chain.md](../injection-chain.md)（根目录散文）。
> 
> 2026-10-24：本文件是从 `../injection-chain.md` 按**纯搬运**拆出的实现半边（触达 32768 B
> 上限，判据与语义一字未改）。锚点全部保留，故 `req:injection-chain#<slug>` 与带层前缀的旧写法
> `req:backend/injection-chain#<slug>` 都仍可解析（后者靠前缀回退到根目录）。

---


## 实现藏在哪里 {#signatures}

三处：会话构建与三个渲染器在 `core/internal/specrune/sessionctx.go`；候选构造、裁剪与预算记账在
`core/internal/specrune/context.go`；快照与 `stable` 判定在 `core/internal/specrune/snapshot.go`。
签名、常量与默认值都以那些文件为准——本文件不复述一份必然过期的副本。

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

### 三个 mode 各自出什么

区块顺序读渲染函数（`core/internal/specrune/sessionctx.go`：`RenderSessionText` /
`RenderSessionStable` / `RenderSessionVolatile`）。**三处差异才是契约**，顺序本身是源码事实：

- **default**：会话启动快照，与上游逐字对齐，含身份、git（根 + 每个包各一份）、任务、
  包与路径。`PACKAGES` 非空才追加。
- **stable**：身份、包、路径。只放会话内逐字节不变的事实——stable 进宿主的结构化 prompt
  段（system prompt），一变就让其后全部前缀缓存失效（issue #199：29 万 token 的会话因一次
  `session record` 全量重算）。
- **volatile**：每轮都付的增量，**刻意比 default 短**——列 git 状态（脏时最多 5 条改动）但
  **不列最近提交**（会话内基本不变，逐轮重发是浪费）；当前任务描述截断到 200 字符（按 rune，
  UTF-8 安全；截断写在 volatile 的渲染分支里，不是共享段函数，所以 default 保留全文）；
  **最近一条会话摘要**（记录会被并行会话收尾或手动 record 写入，长会话中途会变）；
  任务清单把 ACTIVE / 本人任务合并成一段（本人任务行尾 `@me`，最多 10 条，超出 `...N more`）；
  尾部多一行 `====` 与 header 的收尾分隔线配对——改渲染时**两处要一起改**。

两者差异是预算决定，不是格式漂移。

### 三条不可调换的顺序纪律

1. **`DEVELOPER` 缺失即整块截断**（default `:266` / stable `:288`）。它是权威身份段，缺失时
   继续渲染后面的块等于把没有主人的上下文塞给模型。`RenderSessionVolatile` **不含**它——
   身份已给过。
2. **`RECENT SESSIONS` 只在 volatile 段**：记录会被并行会话收尾或手动 `session record` 写入，
   长会话中途就会变；放进 stable 等于让 system prompt 的前缀随一次 record 全废（issue #199
   实测 29 万 token 全量重算）。每轮多付约 300 字节换前缀稳定。
3. **`volatile` 不重复 `PATHS`**，且尾部多一行 `====` 与 header 的收尾分隔线配对。改渲染函数时
   **两处分隔线要一起改**。

## 字节预算 {#byte-budget-table}

三个上限（单文件 / 单产物 / 单次注入总量）与目录展开条数、快照保留数都在
`core/internal/specrune/config.go` 与 `context.go` / `snapshot.go` 的常量里；逐轮注入体量闸门在
`core/internal/specrune/injection_invariants_test.go`。

**闸门与实测差一个数量级**。这不是「可以放心放大」，而是说明**回归会立刻被测试抓住**。放大预算
前先想清楚：是内容变多了，还是「以防万一」预留的？后者会永久抬高中位数 prompt 的字节数。

---

## 候选构造与裁剪 {#candidate-selection}

### 构造顺序（`CompileContext`，`core/internal/specrune/context.go`）

| 条件 | 候选来源 |
|---|---|
| `agent == "research"` | 研究专用导航装配；递归发现 spec 根目录及嵌套 Markdown，根公共规范在前，主题组按 `interleaveGroups` 加权；只交付路径和简短主题，`Source:"scope"`、`Kind:"navigation"` |
| 否则且 `taskDir != ""` | 先 `readManifest`（读 `<taskDir>/<agent>.jsonl`），后 `artifactCandidates`（prd → design → implement）；清单坏行（不是 JSON 对象、没有 `file`/`path`）不进候选，各出一条「清单 `<agent>.jsonl` 第 k 行未生效」进 `res.Warnings`——不进 `manifestWarnings`，prompt 不会被冠以「规范清单未能读取」 |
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

`dedupeCandidates`（`:592`）按规范化 `Rel` 去重、保留首次出现，但 `IsArtifact` 取**并集**。
理由：产物身份决定走 64 KB 还是 32 KB 上限，取交集会让「清单先选中、产物后出现」的路径落回
32 KB，**无声地把大产物截断**。

### implement/check 正文裁剪：先到先得，**无优先级**

| 候选形态 | 行为 | `Inlined` | 进 `Dropped` |
|---|---|---|---|
| 二进制 | 只写一行索引 | false | 是 |
| 超单文件上限 | `TruncateUTF8` 截断 | **true**（截断了也算「注入了」） | 否 |
| 预算不足（含块间分隔符） | 换索引行（自身仍过 `HasRoom`） | false | 是 |
| 索引行也放不下 | **该候选无块**，事实进 `res.Warnings` | false | 是（「预算已耗尽」） |
| 物化失败 | **无块**，`Dropped.Reason` 由 `materializeFailureReason` 给出，同一原因文本也进 `res.Warnings` | false | 是（`:398-404`） |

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
| 子代理 | `sha256(res.Block)`（`core/internal/specrune/context.go`） | 与**上一轮同任务同角色**的 `hash` 比：`prev.Hash == res.Hash`（`:447`） | **无条件落盘**，失败只加 Warning（`:481`） |
| 会话 | `sha256(stableText)`（`core/internal/specrune/snapshot.go`） | hash 相同 → **不新建记录**，改调 `markSnapshotStable` 就地标 `true`（`:420`） | 在 `SaveSessionSnapshot` 内部 |

> **不要把子代理的落盘语义套到会话路径上。** `SaveSessionSnapshot`（`core/internal/specrune/snapshot.go`）：
> `contextKey == ""` 直接返回，hash 相同走 `markSnapshotStable` **不新建**，只有 hash 变化才
> `SaveSnapshot`。

- **新记录 `Stable` 恒 false。** 会话路径同一会话里最新那份通常 `false`、更早那份 `true`——读侧
  不能把会话记录当子代理语义直接用（req:core/disk-format#snapshot 已记）。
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
ResolveActiveTask(root, contextKey)            // cli/context.go
  → DeriveWorkflowStatusForRole(active, role)  // workflow.go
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
> 各平台各自的 `workflow.md` 与 req:core/disk-format#workflow-placeholders 的逐字契约漂移。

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

> 本节已拆到 req:core/workflow-templates#workflow-templates——触达注入预算上限后的**纯搬运**。

---

## 降级与可观测 {#validation-error-matrix}

失败一律**降级不中断**，代价是注入块变短或退化——所以判据不是「有没有报错」，而是「退化的
时候，哪一段会缺」。四条反直觉的：

- **`DEVELOPER` 缺失整块截断**（stable / default），只留 header；症状是注入块异常短。
- **清单零条目**只进 `Warnings`，`Entries` 仍非空——「没内容」和「没注入」是两个状态。
- **子代理落盘失败**只加 Warning，编译结果照常返回；失败在 stderr，不在返回值。
- **`contextKey == ""`** 的会话静默不记快照（`SaveSessionSnapshot`），不报错也不补键。

其余降级（`git` 不可用、`workflow.md` 缺失、块缺 `*-inline`、超单文件上限、总预算耗尽）见
`core/internal/specrune/context.go` 的编译路径：共有的一条纪律是**先换更短的形态（索引行、基础
块、兜底块），放不下才丢**，丢了的记进 `Dropped` 并在 stderr 说明。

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
})   // context.go
```

**反例**——为 `stable` 单独跑一次构建：

```go
// 错：BuildSessionContext 每次都跑 git（status/for-each-ref/log），
//     两次调用把 git 成本翻倍，而逐轮预算只有 200ms
ctxStable, _ := specrune.BuildSessionContext(root, key, specrune.SessionBuildOptions{SkipGit: true})
ctxVol, _ := specrune.BuildSessionContext(root, key, specrune.SessionBuildOptions{}) // 又一次 git

// 对：一次构建，split 分两路渲染（cli/context.go）
//     split 是渲染 stable + volatile 的唯一实现（`sessionModes`），没有第二条路径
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

## 断言点在哪 {#test-assertions}

`core/internal/specrune/` 下 `injection_invariants_test.go`（总量闸门与 stable 段逐字节稳定）、
`sessionctx_budget_test.go`（逐轮瘦身预算）、`sessionctx_render_test.go`（stable 不含 volatile、
volatile 不重复身份）、`breadcrumb_*_test.go`（槽位、内容、兜底）、`compile_*_test.go`（准入、去重、
过期标注）、`research_navigation_test.go`（导航与沙箱）各锁一块。

> **同族形态必须逐条列全**：豁免 1（`task create` 内容）与豁免 2（未知阶段）**各要一个用例**。
> 只测其中一条时，漏改的那条**必然全绿**——漏改的正是没被断言的那条。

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

## 附录
> 本节是来历、权衡与实测记录；判据与契约在正文，锚点位置未变。

### 为什么 stable / volatile 拆开

稳定段进宿主 systemPrompt 段（**前缀缓存安全**），易变段走 append-only 消息
（req:injection-chain#injection-pipeline-hard-constraints）。**刷新动作会打断 prompt-cache 前缀，
缓存从 byte 0 失效**——症状表现为「成本上升」，与「内容陈旧」毫无关联
（`core/internal/specrune/injection_invariants_test.go` 记录）。

自动升级提示遵守同一条分界：宿主插件读 `.specrune/.state/auto-update.json`，把
「升级已启动 / 需重启宿主 / 手工命令」追加到易变段的 append-only 消息；它不参与
Go 的 volatile 渲染，也不得进入稳定段（req:upgrade-contract#auto-update-contract）。

`split` 是渲染 `stable` + `volatile` 的**唯一实现**（`core/internal/cli/context.go` 的 `sessionModes`）：一次
`BuildSessionContext` 后分两路渲染。**不要**为 stable 单独跑一次构建再调
`BuildSessionContext`——每次都要跑 git（status / for-each-ref / log），两次调用等于把 git 成本
翻倍，而逐轮注入超时预算只有 200ms（req:architecture#bridge-budget-tiers）。

`SessionBuildOptions.SkipGit`（`core/internal/specrune/sessionctx.go`）就是为此存在：`RenderSessionStable` 根本不读
git，采了也是白采。

---
