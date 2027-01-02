# 注入链实现（`internal/session` 与 `internal/cli`）

> 讲会话上下文三个 mode 的区块组成与字节预算、子代理上下文候选的构造与裁剪、快照的 `stable` 判定、`[workflow-state:*]` 面包屑的状态推导与渲染分支。**行为契约**见 [injection-chain.md](../injection-chain.md)。

---

## 实现藏在哪里 {#signatures}

三处：会话构建与三个渲染器在 `core/internal/session/sessionctx.go`；候选构造、裁剪与预算记账在 `core/internal/session/context.go`；快照与 `stable` 判定在 `core/internal/session/snapshot.go`。签名、常量与默认值以源码为准，本文件不复述。

验证：go test ./internal/cli ./internal/session（会话上下文渲染与编译契约测试）。

## 三个 mode 与区块组成顺序 {#modes-and-blocks}

渲染分发在 `core/internal/cli/context.go` 的 `renderSessionMode`。合法 mode 表只有一份（`sessionModes`），渲染分发与用法校验读同一张表，因此「加了 mode 却没进报错清单」不可能发生。**六个显式 mode + default**：`stable`（稳定段）、`volatile`（易变段）、`split`（两字段都填）、`record`（记录模式文本）、`packages`（包文本）、`phase`（按 step 或阶段索引）、`default`（缺省，与上游逐字对齐）。

**未知 mode 的两道闸**：CLI 路径在仓库定位之前校验，未知值返用法错 2 并列出全部合法 mode（非项目目录里拼错值，用户要的是「这个值不合法」而不是「这里不是项目」）；渲染层保留 default 兜底——桥的 `session.context` 直调渲染不经 CLI 校验，让它报错等于把桥侧拼错的 mode 变成整个请求失败。

**三个 mode 各自出什么**（顺序是源码事实，差异才是契约）：default 是会话启动快照（身份、git 根与每包、任务、包与路径）；stable 只放会话内逐字节不变的事实（身份、包、路径），一变就让其后全部前缀缓存失效（一次记录写入让 29 万 token 会话全量重算）；volatile 刻意比 default 短——列 git 状态但**不列最近提交**，当前任务描述截断到 200 字符（按 rune，截断只在 volatile 分支，default 保留全文），**最近一条会话摘要**，任务清单把 ACTIVE 与本人任务合并（本人任务标 `@me`，最多 10 条，超出省略），尾部多一行分隔线。

**三条不可调换的顺序纪律**：① `DEVELOPER` 缺失即整块截断（只留 header，否则把无主上下文塞给模型）；volatile 不含它（身份已给过）。② `RECENT SESSIONS` 只在 volatile 段（记录会被并行会话或手动写入改动，进 stable 等于让前缀随一次记录全废）。③ volatile 不重复 `PATHS`，尾部与 header 两处分隔线要一起改。

验证：go test ./internal/cli ./internal/session（`sessionctx_render_test.go` 的 stable/volatile 差异断言与未知 mode 两道闸断言）。

## 字节预算 {#byte-budget-table}

三个上限（单文件 / 单产物 / 单次注入总量）与目录展开条数、快照保留数都在 `core/internal/config/config.go` 与 `core/internal/session/context.go` / `snapshot.go` 的常量里；逐轮注入体量闸门在 `core/internal/session/injection_invariants_test.go`。闸门与实测差一个数量级，说明回归会立刻被测试抓住；放大预算前先想清楚是内容变多了还是「以防万一」预留的。

验证：go test ./internal/session（`injection_invariants_test.go` 的总量闸门）。

---

## 候选构造与裁剪 {#candidate-selection}

### 构造顺序（`CompileContext`，`core/internal/session/context.go`）

| 条件 | 候选来源 |
|---|---|
| research 角色 | 研究专用导航装配：递归发现规范根及嵌套 Markdown，根公共规范在前，主题组按加权轮转（req:injection-chain#research-package-priority）；只交付路径和简短主题，条目带 `Kind:"navigation"` |
| 否则且有任务目录 | 先读清单，后加任务产物（prd → design → implement）；清单坏行（不是 JSON 对象、没有 file/path）不进候选，各出一条「第 k 行未生效」进警告（不冠以「清单未能读取」） |
| 无任务目录 | 只留一条警告 |

### Research 导航与记录

导航递归覆盖规范根及深层目录，不继承清单目录的 20 文件上限；每组 index.md 提前，其余路径稳定排序，无入口文件时仍可枚举。标题只提供定位主题、不代替条款正文；读取沿用包含检查（保留合法外置 workflow，越界链接不得泄漏正文或标题）。快照条目与底单条目的 `kind` 可选：`navigation` 表示入口，缺失表示既有正文；实际字节为导航行字节数而非源文件体积；被裁与底单丢弃记录同样带可选 kind，旧条目省略字段的语义不变。正常未预加载正文不进 Dropped；只有导航本身未交付才记原因，预算遗漏或真实读取故障用块内摘要与警告汇总。导航协议与遗漏摘要先预留预算；必需说明放不下时编译失败（无成功空块），结果块始终受总预算约束。CLI/Hook/看板展示必须区分导航与正文；快照与底单只能证明启动交付，报告证据卡才列结论所依据的来源。

行为矩阵：普通规范正文很大仍仅交付导航；根/深层/无 index.md 仍可定位且重复编译字节稳定；导航超预算记真实遗漏并在块内汇总；必需说明放不下则编译错误；空/缺失规范树块内明确暂无规范；规范根是悬空符号链接记 unavailable 及汇总诊断（不误报 absent/empty）；旧快照条目缺 kind 按正文读取、不改写历史。

验证：go test ./internal/cli ./internal/session（`research_navigation_test.go` 与 `compile_*_test.go`）。

### 去重：`IsArtifact` 取并集

去重按规范化相对路径保留首次出现，但产物标记取并集：产物身份决定走单产物上限还是单文件上限，取交集会让「清单先选中、产物后出现」的路径落回较小上限、无声地截断大产物。

验证：go test ./internal/session（`compile_*_test.go` 的去重与预算断言）。

### implement/check 正文裁剪：先到先得，无优先级

| 候选形态 | 行为 | 算注入 | 进 Dropped |
|---|---|---|---|
| 二进制 | 只写一行索引 | 否 | 是 |
| 超单文件上限 | 截断（UTF-8 安全） | 是（截断了也算注入） | 否 |
| 预算不足（含块间分隔符） | 换索引行（自身仍过预算检查） | 否 | 是 |
| 索引行也放不下 | 该候选无块，事实进警告 | 否 | 是（预算已耗尽） |
| 物化失败 | 无块，原因由物化失败函数给出且同文本进警告 | 否 | 是 |

记账口径与度量对齐：每块按块长加分隔符计账，结果字节数由最终块长度得出，故已用量不超总预算即蕴含结果字节数小于总预算。先到先得意味着清单书写顺序决定谁被裁掉——这是现状不是 bug，但改清单顺序会改变注入内容，属行为变更。

验证：go test ./internal/session（候选裁剪与预算记账断言）。

### `DroppedEntry` 的字段不变式

字段为文件 / 原因 / 来源（清单 ∣ 产物 ∣ scope ∣ 目录 ∣ 指南）/ 字节数。**不变式**：不可复用清单里声明的 reason（那是「为什么选中它」）作为丢弃原因——丢弃的 reason 是「为什么没注入」，两个语义同名不同值域，改字段时不要合流。

验证：go test ./internal/session（`compile_*_test.go` 的丢弃原因断言）。

### research 报告的过期标注

物化成功的 research 报告（不问来源）多一道版本核对：卡内 revision 与当前 HEAD 不符 → 在注入块标题行之后插入过期警告（含锚定 rev、当前 HEAD、消费规则，rev 用短缩写）。相符判定容忍卡侧短缩写（等值或 HEAD 前缀都算当前）；警告字节计入预算、字节数与警告同步增长、快照 Hash/Stable 相应变化；预算放不下这条警告时不插入块内、降级为单独一条警告（fail-visible 但不破顶）。fail-soft 三分支（无卡、非 git / 解析失败、rev 相符）返回空串不标注；为什么是标注不是拦截：报告落后 HEAD 是常态，硬闸等于禁止消费任何早于最新提交的报告。

验证：go test ./internal/session（`compile_*_test.go` 的过期标注断言）。

---

## 快照的 `stable` 判定 {#snapshot-stable}

| 路径 | hash 来源 | stable 怎么来 | 落盘 |
|---|---|---|---|
| 子代理 | 注入块 sha256 | 与上一轮同任务同角色的 hash 比 | 无条件落盘，失败只加警告 |
| 会话 | 稳定段文本 sha256 | hash 相同不新建记录，就地标 true | 在会话快照保存内部 |

不要把子代理的落盘语义套到会话路径上：会话快照在 `contextKey == ""` 时直接返回，hash 相同走就地标记不新建，只有 hash 变化才保存。新记录 stable 恒 false；会话路径同一会话里最新那份通常 false、更早那份 true，读侧不能把会话记录当子代理语义直接用（req:core/disk-format#snapshot）。无会话身份的轮次不记。

验证：go test ./internal/session（`snapshot_test.go` 与 `injection_invariants_test.go`）。

### 索引里的 `Latest`：既有 ID 就地更新

保存时把最近索引指向新 ID，而条目按 ID 匹配后就地替换、不顶到最前：连续 stable 轮次走就地标记路径而非新建，每次都顶到最前会把「变化点在哪」这个唯一信息冲掉。超 50 时删文件并清掉指向已淘汰文件的最近键。

验证：go test ./internal/session（`snapshot_test.go` 的索引就地更新与淘汰断言）。

### Latest 键的命名空间

会话键为 `session|` 前缀 + 会话键；子代理键为任务引用 + 分隔符 + 角色（任务引用为空时归一成占位符）。两个命名空间不交叉。

验证：go test ./internal/session（最近键命名空间断言）。

---

## `[workflow-state:*]` 面包屑 {#workflow-state-breadcrumb}

### 取值链（`core/internal/cli/context.go` 的 `App.cmdInject`）

解析活跃任务 → 按角色派生状态 → 跳过逃生口判定 → 加载 workflow（失败时按角色退回兜底面包屑）→ 构建面包屑。

验证：go test ./internal/cli（注入取值链与兜底断言）。

### 状态推导（`core/internal/session/workflowstatus.go`）

| 条件 | 状态 |
|---|---|
| 无指针 | `no_task` |
| 指针存在但目录不在 | 带来源的 stale 状态 |
| 状态提示为空（记录坏了） | `task_error` |
| 其余 | 直接采用任务自身的 status，不折进固定枚举 |
| 子代理角色 × `no_task` | `delegated` |

只折 `no_task` 一档是有意的：其余每档的动作指引（去修任务、修指针、任务自身）指向不变，折了会连「去修什么」一起丢掉；delegated 替代 no_task 是因为 no_task 的建任务引导对在岗子代理结构上到不了（req:injection-runtime#workflow-state-decision）。

验证：go test ./internal/cli（状态派生与 delegated 断言）。

### 渲染分支（`BuildBreadcrumb`，`core/internal/workflow/workflow.go`）

按顺序：workflow 为空返回空；按阶段派发方式选块（planning 跟随 research 轴；in_progress 由 implement / check 两轴决定基础块或 inline 变体）；该 key 对应的块为空且 key ≠ status 时退回基础状态块；仍为空时 delegated 用内置兜底、其余用通用兜底；有平台时过滤平台分支标记（模型看不到平台名列表）；`{task}` 在任务 id 非空时替换；header 按任务 id 有无选 `Task: <id> (<status>)` 或 `Status: <status>`；最后用 `<workflow-state>` 包裹。

为什么任务 id 为空时保留槽位：填空串会产出尾随空格；**填值而非删行**是 req:breadcrumb-task-placeholder#breadcrumb-task-placeholder 的 R2——模板一个字不动，删行会让各平台模板与逐字契约漂移（req:core/disk-format#workflow-placeholders）。

验证：go test ./internal/cli（`breadcrumb_*_test.go`）。

### 刻意不加哨兵注释

面包屑不加注入哨兵：那是子代理上下文注入的约定，面包屑另加一份会让存在性判定互相干扰——宿主契约测试按哨兵判定注入是否发生，并断言三份宿主资产与 Go 侧哨兵逐字相等（识别只认新值）。

验证：go test ./internal/cli（注入哨兵一致性与面包屑无哨兵断言）。

### 跳过关键字的匹配面

`ShouldSkipBreadcrumb`：匹配大小写不敏感，且两侧必须不是词字符（含连字符，所以 `xno-specrune` / `no-specrunex` 都不命中）。生效词只有配置的那一个：未配置时是默认词 `no-specrune`，显式改了配置就只认自己的词，显式空串禁用逃生口。

验证：go test ./internal/cli（`TestShouldSkipBreadcrumbExplicitKeyword` 与边界用例）。

### prompt 的取值来源按宿主分列——两侧不同源，且都不可省

逃生口能不能生效取决于宿主有没有把本轮 prompt 原文送进 `workflow.state` 的 params。两侧取法不同：OpenCode 的 prompt 事件与注入事件不同源，必须用有界 Map 缓存（上限 64）；Pi 的 prompt 与注入在同一次事件里，当场取当场用，不需要缓存。

三条纪律：① Pi 侧不得传空串充数，宿主没给 prompt 时让该键不进 JSON（空串与没给在 Go 侧行为一致，但传空串会让链路看起来是接通的、掩盖真正断点）；这条只约束 Pi——OpenCode 侧刻意按空串兜底、面包屑照发、不告警。② 改这条链时断言点要落在帧上真的带了这个值，而不是「代码里出现了 prompt 这个词」：桥 parity 的 `prompt` 场景用假桥核对 params，`e2e` 场景用真二进制跑通「含关键字不注入、否则照常注入」。③ 宿主给 prompt 的形态要逐个跑：裸字符串与对象形态各跑一次真帧，缺失形态断言的是该键不进 params（不是值为空）。

验证：go test ./internal/cli（`bridge_parity_e2e_test.go` 的 prompt / promptshape / e2e 场景）。

---

## workflow 模板两变体与两种占位符

> 已拆到 req:core/workflow-templates#workflow-templates。

---

## 降级与可观测 {#validation-error-matrix}

失败一律降级不中断，代价是注入块变短或退化——判据不是有没有报错，而是退化时哪一段会缺。四条反直觉的：`DEVELOPER` 缺失整块截断只留 header（症状是注入块异常短）；清单零条目只进警告而条目仍非空（「没内容」与「没注入」是两个状态）；子代理落盘失败只加警告、编译结果照常返回；无会话身份的会话静默不记快照，不报错也不补键。其余降级（git 不可用、模板缺失、缺 inline 块、超单文件上限、总预算耗尽）的共同纪律是**先换更短的形态（索引行、基础块、兜底块），放不下才丢**，丢了的记进丢弃清单并在 stderr 说明。

验证：go test ./internal/cli（降级路径与可观测断言）。

## 正例 / 基例 / 反例 {#examples}

- **正例**：新增注入块写在内容归属的那一段渲染函数里，并同批改体量闸门。```
  // 对：新块属于 volatile 就加进 RenderSessionVolatile，不塞进 stable
  ```
- **基例**：预算耗尽时仍保留丢弃记录（不删），模型仍知道「这份规范存在、没读」。
- **反例**：为 stable 单独再跑一次上下文构建（每次都要跑 git，两次调用把成本翻倍，而逐轮预算只有 200ms）；正确做法是一次构建、split 分两路渲染（split 是渲染 stable+volatile 的唯一实现，没有第二条路径）。**反例**：给面包屑加注入哨兵（存在性判定会同时被两处命中）。

验证：人工审阅（示例说明）。

---

## 断言点在哪 {#test-assertions}

`core/internal/session/` 下 `injection_invariants_test.go`（总量闸门与 stable 段逐字节稳定）、`sessionctx_budget_test.go`（逐轮瘦身预算）、`sessionctx_render_test.go`（stable 不含 volatile、volatile 不重复身份）、`compile_*_test.go`（准入、去重、过期标注）、`research_navigation_test.go`（导航与沙箱）各锁一块；`core/internal/cli/` 下 `breadcrumb_*_test.go`（槽位、内容、兜底），`core/internal/project/` 下 `workflow_consistency_test.go` 锁模板面。同族形态必须逐条列全（只测其中一条，漏改的那条必然全绿）。

验证：go test ./internal/cli ./internal/session ./internal/project（上述测试文件）。

## Wrong vs Correct：`Dropped` 的两个 `reason` {#dropped-reasons}

错：把「为什么没注入」写进清单声明的 reason，或把两者合流成一个字段——两者的值域不同。对：丢弃记录的 reason 用物化失败原因（为什么没注入），条目记录的 reason 用清单声明的理由（为什么选中它）；字段名同、语义不同。**判据**：新增一个 reason 取值前先问「这是回答为什么选中还是为什么没选中」，两处答案不同就不该共用一个枚举。

验证：go test ./internal/session（丢弃原因不变式断言）。

## 附录

> 来历、权衡与实测记录；判据与契约在正文，锚点位置未变。

### 为什么 stable / volatile 拆开

稳定段进宿主 systemPrompt 段（前缀缓存安全），易变段走 append-only 消息（req:injection-chain#injection-pipeline-hard-constraints）。刷新动作会打断 prompt-cache 前缀、缓存从 byte 0 失效，症状表现为成本上升而非内容陈旧。自动升级提示遵守同一条分界：追加到易变段，不参与 Go 的 volatile 渲染，也不得进入稳定段（req:upgrade-contract#auto-update-contract）。split 是渲染 stable + volatile 的唯一实现：一次构建后分两路渲染；`SkipGit` 就是为此存在——稳定段渲染根本不读 git，采了也是白采。

验证：人工审阅（历史记录）。
