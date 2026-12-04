# 注入运行时

## 引导任务的脚手架指令 {#bootstrap-instruction-removal}

### 契约 {#bootstrap-instruction-contract}

`init` 每层只铺一份 `index.md`（不预铺 `spec/guides/`，不铺主题文件），引导任务
prd.md 必须包含：

- **脚手架是起点不是契约**：示例块要换成本项目真实依赖的约束；本项目没有答案的
  节、以及被替换掉的示例块，连同指向它的 assert 一起删除。一句描述项目不做之事的
  约束会被子代理当成项目事实；
- **默认不扩树**：一层放不下才加第二个文件；加了就更新该层 index.md 的文件表，
  只列真实存在的文件；
- **清单项**：各类型与 monorepo 逐包路径的清单均含一条 Delete spec sections this
  project has no answer for，位置在 Fill 与 Add code examples 之间（即建议的执行顺序）。

### 层名只有一个出口 {#bootstrap-layer-single-source}

层集合由 `SpecLayersForType` 独占决定，层 index 正文、清单项、`relatedFiles` 与 PRD
层段落全从它推导——再列一遍层名的代价不是重复而是漂移：某类型会拿到与被铺目录不一致的
引导任务，而 `specs --check` 只看已存在文件，查不出这种不一致。

### 非目标 {#bootstrap-instruction-non-goals}

不改 create/join 任务的 PRD 形态与 req:scope#what-is-in-scope 的用户领地判据；join 任务
prd 不涉及填规范，不加此指令。`specrune-setup` 技能里的层选型与改名指引不归本节管：
注入链路不读它（层模板本身的判据见 req:injection-runtime#bootstrap-layer-single-source）。

### 守护机制 {#bootstrap-instruction-guard}

`initbootstrap_test.go` 的清单断言只认 `trimSpecItem` 这一个常量（改文案就一处），PRD 渲染
测试断言其中出现 `starting shape, not a contract`、`delete a ` 与 `index.md`。

---

## OpenCode 逐轮注入的 RPC 接线 {#opencode-rpc-injection}

> **本节标废弃（2026-09-27）**——本节修的「OpenCode 走套接字 JSON-RPC 逐轮接线」
> 随守护进程一起不存在了：OpenCode 现在经**常驻 `specrune hook-serve` 子进程的 stdio
> 桥**注入，与 Pi 完全同构（req:architecture#injection-bridge-process-shape）。**但本节的两条判断仍然有效且必须保留**：
> ① 逐轮注入只能走 `session.context` 的 stable / volatile 二分（契约本体仍有效，
> 只是载体换了）；② **「不是回归」**的判断（来历见 req:injection-runtime#rpc-injection-background）——那是花了 `git log --follow`
> 才排除掉的一个错误假设，不能随节一起埋掉。

### 契约 {#rpc-injection-contract}

逐轮 `context` 钩子只做两件事，与 Pi 的 stable / volatile 二分对齐：

1. `session.context` mode=**stable** → 追加到 `ev.system`。逐字节稳定，前缀缓存安全（req:injection-chain#injection-pipeline-hard-constraints）。
2. `session.context` mode=**volatile** + `workflow.state` → 合成**一条** message 追加到 `ev.messages`。
   - `workflow.state` 需要用户 prompt 判定跳过关键字，但 `context` 钩子不携带 prompt；prompt 文本由 `prompt` 钩子暂存。
   - `Message` 形状实测为 `{ id, role, content: [{type,text}], metadata }`——**字段是 `content`，不是 `parts`**。push 无运行时校验，写错字段不报错但内容不会到达模型，属静默失效。
   - `ev.messages` 的改动只影响当次模型调用，不进持久历史。与 Pi 的 append-only 消息语义不同，但都满足「易变内容不进 system」这一硬约束。
3. **删除 `context.compile` 调用。** 它在 OpenCode 插件里只有这一个用途，而该用途是错的。OpenCode 侧不做子代理派发（本就没有 `ctx.tool.transform` 注册），删除不带来能力损失。
4. 任一子步骤失败都不阻断本轮：沿用既有降级链（微缓存 → 跳过 → 子进程不可用告警），**其对象是 stdio 桥**（req:architecture#bridge-degradation-contract），与宿主运行时无关。
5. 快照语义：逐轮路径默认不落盘；稳定段字节变化时落一份会话快照（`Kind=session`，req:injection-runtime#per-round-session-snapshot）。

### 非目标 {#rpc-injection-non-goals}

- 不改 Pi 侧任何行为（实测正确，本次是照它对齐）；不给 OpenCode 补子代理派发工具；不动
  req:injection-chain#injection-pipeline-hard-constraints 的 stable / volatile 二分原则本身。

### 守护机制 {#rpc-injection-guard}

- 内嵌 TS 的文本断言：插件源码不再出现 `context.compile`；`process.env` 扫描契约不新增读取点。
- 端到端：`SPECRUNE_PLUGIN_DEBUG=1 opencode run --standalone --print-logs` 打印 stable 注入
  字节数与面包屑状态；无活跃任务时模型可见 `task create` 引导。

---

## shell 票据的 Windows 调用形态 {#windows-shell-ticket}

### 契约 {#shell-ticket-contract}

- 正则改为 `/\b(?:[^\s;&|]*[\\/])?specrune(?:\.exe)?\s+(?:task\s+(start|current|finish)|session\s+(record))\b(?:\s+([^\s;&|]+))?/g`：可选路径前缀 + 可选 `.exe`。
- 边界不可放宽到「命令里出现 specrune 就算」：`\b` 保留，`foo-specrune task start` 之类仍不匹配。
- 票据其余字段与 TTL 不变（req:cli-contract#env-extension-side-notes）。

> **2026-10-13 追加（`10-13-session-record-metadata-wiring`）**：正则的 alternation 增补
> `session record`，Go 侧白名单（`TicketBridgedCommands`，原名 `TaskSessionCommands`）
> 同步增补 `record`，`cmdSessionRecord` 改走 `sessionWithTicket("record", …)`。
>
> **理由**：会话记录 frontmatter 的 `session` / `platform` / `task` 三项全靠会话身份，
> 而 `session record` 此前用 `a.session(flags)`——**结构上读不到票据**。Pi 扩展往 bash
> 命令注入 `SPECRUNE_CONTEXT_ID` 故 Pi 上正常，
> OpenCode 不注入、走票据通道，于是
> 「OpenCode 恒无身份」（实测 65/66 条记录 `session` 为空）。同一个缺口在两个宿主上
> 表现不同，最容易被误读成宿主 bug。
>
> **判据是「这条命令需不需要会话身份」，不是「它属不属于 task」**：名字叫
> `TaskSessionCommands` 时，`record` 加进去会让那个名字变成谎话，故一并改名。

### 顺带发现、未修（留给后续任务） {#shell-ticket-incidental-findings}

`workflow.md` 的 `[workflow-state:*]` 块正文里含字面量 `Active task: {task}`，而**渲染侧没有
`{task}` 替换逻辑**，于是逐轮面包屑交给模型的是一个没被填上的模板槽位——两个宿主都受影响
（同一 `workflow.state`）。块数这类计数不写在这里：现行数字与计数命令见
req:core/workflow-templates#workflow-block-counts（**数块用行首锚点**，否则数进「含前缀的行」）。

不在本任务修的理由：它改的是两宿主共用的面包屑渲染与模板，混进「OpenCode 注入接线」的 diff 会让边界失焦；修法直接，应单独走一次任务。

### 守护机制 {#shell-ticket-guard}

`plugins/opencode/src/plugin.ts` 的文本断言：正则含
`(?:[^\s;&|]*[\\/])?specrune(?:\.exe)?`、旧形态 `\bspecrune\s+task` 已不存在、含
`session\s+(record)`。**只有文本断言不够**：写端正则认了 `session record` 而 Go 侧白名单没加，
两侧各自单测都绿、票据照样读不到——跨语言边界两侧没有编译期检查，最典型的形态就是这个。
Go 侧行为断言因此也要有（`internal/cli` 的 `TestCLISessionRecordReadsShellTicket`）；TS 正则用
`\b`（RE2 不支持）无法在 Go 侧求值，其余靠 e2e：跑一次 `opencode run`，确认
`.specrune/.runtime/shell-tickets/` 落下以 `opencode_<sessionID>` 命名的文件，且随后的
`task current` 能读回任务。

---

## 逐轮会话快照 {#per-round-session-snapshot}

### 契约 {#round-snapshot-contract}

- **对象**：逐轮注入的**稳定段**（`RenderSessionStable`）；仅 `mode ∈ {stable, split}` 记录，
  `volatile` 与其它 mode 不记。
- **触发**：渲染后算稳定段 `sha256`，与「同一会话上一份会话快照」相同则**不写盘**。稳定段通常
  整会话不变，故写盘低频（每会话基线 + 变化点）。
- **位置**：`.specrune/.state/snapshots/`，与子代理快照**共用索引与最近 50 份额度**；
  `.specrune/.state/` 仍可整目录删除。
- **类型标记**：`SnapshotMeta.Kind`——会话 `"session"`、子代理 `"subagent"`；升级前的记录无此
  字段，按 `subagent` 处理，不重写旧文件。
- **身份与索引键**：会话快照以 `contextKey` 标识，与子代理**分命名空间**（会话键
  `session|<contextKey>`，子代理键沿用 `<taskRef>|<agent>`），互不覆盖。
- **内容**：`Block` 为稳定段全文、`Hash` 为其 sha256、`Bytes` 为长度、`TaskRef` / `TaskName`
  取当轮活跃任务（可空）、`Entries` / `Dropped` / `Limits` 空、`Stable = false`——记录本身即
  「相对上一份变了」，语义诚实。
- **两宿主一致**：在共用的 Go `session.context` 里生成，OpenCode（split）与 Pi（stable）同时
  获得，宿主 TS 不感知。
- **best-effort**：落盘失败静默吞掉，绝不改变返回值、绝不阻塞推理循环；也不在逐轮热路径写
  stderr（变化门失败会每轮重复，避免刷屏）。

### 与既有契约的关系 {#round-snapshot-relation}

req:injection-runtime#rpc-injection-contract 的「逐轮路径不产生注入快照」改写为「默认不落盘；稳定段字节变化
时落一份会话快照」。子代理 `context.compile` 快照语义不变，仅补 `Kind="subagent"` 标记；
req:architecture#bridge-non-goals 的 carve-out 认可本节的会话快照领域函数属授权范围。热路径仍受
`session.context` 800ms 与降级契约支配：每轮一次索引读、仅变化时一次原子写，都是小文件。

### 非目标 {#round-snapshot-non-goals}

- 不改宿主 TS（`plugins/opencode/src/plugin.ts` / `plugins/pi/src/extension.ts`）。
- 不给 OpenCode 补子代理派发（req:injection-runtime#rpc-injection-non-goals 维持）。
- 不记录 volatile 段；不引入分类保留额度或跨进程文件锁。

### 守护机制 {#round-snapshot-guard}

同稳定段两次只落一份会话快照、变化后再落一份（`Kind="session"`、`Hash`、`Block` 正确，
`ListSnapshots` 可见）；`hook-serve` 往返后索引出现 `Kind=session` 条目、再调不增；既有子代理
快照测试不回归，文本断言不出现 `context.compile`。

---

## 子代理会话的注入口径一致性：workflow-state 不得与全局任务表同块矛盾 {#workflow-state-consistency}

### 问题 {#workflow-state-problem}

问题归因保留为边界说明：子代理会话键可能没有任务指针，而全局任务表仍有任务；当前处置见契约。

### 契约 {#workflow-state-contract}

- **块内自洽**：任何会话收到的逐轮注入，不得同时出现「本会话无任务」与「全局任务表
  有在册任务且派给本会话开发者」两种口径而无所指。
- **no_task 引导的作用域例外**：建任务引导不得到达在岗子代理——其指令所指任务的
  会话指针存在（无论绑在哪个会话键下）。
- **子代理角色指引**：子代理会话的注入应表明其角色：任务上下文来自 curated prompt
  （req:subagent-dispatch#subagent-dispatch 哨兵块），create/finish 等任务生命周期操作不归它管。
- **主会话语义不变**：req:injection-runtime#opencode-rpc-injection 的修复意图（无任务的主会话仍收到 no_task 引导）与 req:task-lifecycle#task-create-slug-required 的
  `--slug` 示例要求不受本节影响。

### 适用面 {#workflow-state-applicability}

OpenCode 插件确认受累，按 req:injection-runtime#workflow-state-decision 修复。pi 侧**不同病**：pi 子会话的逐轮注入整体关闭
（`plugins/pi/src/extension.ts` 子会话 `before_agent_start` 返回 undefined），任务上下文
唯一来源是 curated prompt（req:subagent-dispatch#subagent-dispatch）——没有矛盾块，只有静默，无需修复。残留风险
（宿主派发不触发 session_start 时递归闸门失效）登记为观察项，随
req:subagents#host-dispatch-detection 的真机行为跟踪，不在本节展开。

**DSH 侧第三形态（2026-10-15）**：判定用 `session.header.origin === "subagent" ||
delegationDepth > 0`（宿主 `childSessionMeta` 写入的权威事实，与 OpenCode 的
parentID 同构；模型切换分叉的延续会话无 origin 且 depth 为 0，不受误伤），判定成立
同样传 `role:"subagent"` 走 Go 的 delegated 渲染；与 pi 不同，稳定段与易变段对子代理
照注（git/任务状态对在岗子代理有用），变的只是面包屑角色。实测前症状：research
子代理调查中途被灌「Status: no_task，去 task create」——正是本节裁决要防的毒性引导。
完整契约见 req:subagents#dsh-host-integration。


## 注入链缺陷修复 {#injection-defect-fixes}

起因链：一次针对注入链的全面复核（逐行读码 + 实测）修掉 11 个缺陷，行为变更集中在本节。
req:injection-chain#injection-pipeline-hard-constraints / req:injection-chain#injection-snapshot /
req:subagent-dispatch#subagent-dispatch / req:architecture#bridge-budget-tiers /
req:architecture#bridge-degradation-contract / req:injection-runtime#per-round-session-snapshot
的**编号与原文不动**，只在需要时回指本节；误判过程见 req:injection-runtime#injection-defect-fixes-background。

### 逐轮易变段的去重服从**持久化语义**，不服从两宿主的对称（req:injection-chain#injection-pipeline-hard-constraints、req:subagent-dispatch#subagent-dispatch） {#volatile-dedup-persistence}

> **本节 2026-10-03 已更正：初版把「OpenCode 侧无去重」当缺陷修，引入的去重本身是 bug。**
> **不得**再把「不对称」当缺陷修回去；那次误判的过程见
> req:injection-runtime#injection-defect-fixes-background。

逐轮易变段在两宿主上的**写法相同、语义相反**：

| 宿主 | 注入载体 | 是否跨轮留存 | 去重是否正确 |
|---|---|---|---|
| Pi | `before_agent_start` 返回 `{ message }`，append-only 消息 | **进 transcript 历史** | **正确**——历史已有一份，再发是噪声 |
| OpenCode | `session/context` 的 `ev.messages` | **不进持久历史**（只影响当次模型调用） | **禁止去重**——未变不投递 = 该轮丢失易变段与面包屑 |

三处独立证据确立 OpenCode 侧语义：插件 `:20` 与 `injectContext` 内注释的显式声明、
`testdata/e2e/harness.mjs` 每轮构造全新 `ev = { messages: [] }`、
`session.hook("context")` 语义即「每轮注入」。

- **判据（改动注入前先答）**：**这份内容下一轮还在不在？** 在 → 可以去重；不在 →
  去重就是丢信息。后者不是省 token——模型会突然失去 `GIT STATUS`、当前任务与 workflow
  引导，且无任何报错，「注入偶尔不生效」正是最难归因的症状。
- **Pi 侧 `lastTurn` 继续保留**，其键按「会话 + 仓库根」复合（`scopedKey`）。
- **注入哨兵两宿主都要有**。`InjectionSentinel` 标记「以下内容由 specrune 注入」；
  此前只有 Pi 发出，跨宿主约定只对一半宿主成立。**哨兵刻意不加在 `<workflow-state>`
  面包屑上**（沿用 req:injection-runtime#workflow-state-decision 既有裁决：面包屑有自己格式，哨兵会让两处的存在性判定互相干扰）。
- **反向断言**：`TestHostDedupFollowsPersistenceNotSymmetry` 要求 OpenCode 侧**不存在**
  去重代码，且易变段组装到 push 之间不得出现条件分支——挡住「两宿主要对齐」的直觉再次
  把它加回来。该断言经变异验证（加回去重即变红）。

> 教训：「两宿主同构」是**写法**层面的对齐。持久化语义不同时，同一写法在一侧是优化、
> 在另一侧是信息丢失。跨宿主改动必须先确认语义，再对齐写法。

### 熔断必须覆盖「桥卡死」，且成功要清零（req:architecture#bridge-degradation-contract） {#circuit-breaker-covers-bridge}

req:architecture#bridge-degradation-contract 声称熔断防的是「桥卡死」。但超时路径此前不计入熔断，只有 spawn 失败计数——
**恰好漏掉了它声明要防的那一类**。卡死每轮都重试、永不冷却。

- **超时计入失败**：超时是瞬时故障，长驻插件进程里偶发超时会逐轮累积，早晚凑满三次
  把一个健康的桥打进冷却。故**成功路径必须清零连续计数**——否则「连续 3 次」与事实
  相反。真正卡死的桥每轮都超时、无成功可清，三次后照常冷却。
- **告警文案必须说清两类失败**：超时路径桥**已经启动**、只是不回话。文案写「无法启动
  注入桥」会把排障第一步引向错误方向（查 PATH），而超时的排查方向完全不同。

### 会话快照的 stable 是正面事实，不是「没有新快照」（req:injection-runtime#per-round-session-snapshot） {#snapshot-stable-positive-fact}

req:injection-runtime#round-snapshot-contract 原先记「落一份即 Stable=false」，未变时不落盘。结果是：**唯一真正依赖 prompt
前缀缓存的路径，恰恰是唯一无法记录「本次稳定」的路径**，只能靠「有没有新快照」反推。

- 未变时**不新建记录**，只把既有记录就地标 `stable: true`。新建会让 50 份额度被同一份
  内容迅速填满，看板上真正要回答的「哪一轮变了」被标记轮次淹没——那正是变化门要保住的
  信息。
- **就地更新不打乱索引顺序**：既有 ID 只替换条目、不顶到最前。同理，标记轮次若顶到
  最前，时序会被冲成一串标记。
- **淘汰时必须同步清 `Latest`**。残留指针的后果不是报错而是**静默误判**：
  `loadLatestSnapshotMeta` 读不到文件时返回 `(nil, nil)`，调用方据此认定「没有基准」——
  「基准被淘汰」与「首次编译」在返回值上无法区分，稳定性比较于是悄悄从头开始。

### 降级必须说真话（req:injection-chain#injection-snapshot） {#degradation-truthful}

req:injection-chain#injection-snapshot 的差异化承诺是「回答为什么某条规范没被注入」。以下四处让它答不出来或答错：

- **manifest 告警不得丢弃**：`readManifest` 刻意区分「清单不存在」与「读取失败」，
  丢弃返回值等于把两者一起丢进地板。**告警要进 prompt 正文**——stderr 子代理读不到。
- **丢弃原因不得沿用清单声明的 reason**：那是「为什么选中它」，不是「为什么没注入」。
  路径打错时沿用声明理由，会把一次故障显示成「精心挑选」。
- **目录上限截断必须留裁决**：被砍掉的文件既不在 `Entries` 也不在 `Dropped`，读者无从
  区分「目录里只有这么多规范」与「还有，但被上限砍了」。
- **研究导航不是正文裁剪**：`Entries[].kind == "navigation"` 表示入口实际已交付，不能因普通
  正文未预加载而再记 `Dropped` 或逐文件预算警告。研究导航本身因预算遗漏或读取故障时，
  块内汇总须可见；必需说明放不下则编译失败，不能只依赖宿主可能忽略的 warnings 字段。
- **候选按路径去重，且产物身份取并集**：同一份文件被收进来两次会双份注入并双倍计费。
  **去重保留首条时必须并上 `IsArtifact`**——该字段决定单文件上限走 `max_artifact_bytes`
  还是 `max_file_bytes`，丢失它会让大 `prd.md` 被截到一半而条目数、体积断言全绿。

### 稳定段不采集 git（req:injection-chain#injection-pipeline-hard-constraints、req:architecture#bridge-budget-tiers） {#stable-segment-no-git}

`BuildSessionContext` 在构建阶段无条件跑 git，而 `RenderSessionStable` **根本不读 git**
（易变内容禁入稳定段是前缀稳定的前提）。三个 mode 实测同档（~466ms）就是这个原因。

- 新增 `SessionBuildOptions.SkipGit`，**仅当 `mode == "stable"` 且不输出完整 JSON 时**
  开启。JSON 路径要的是给人看的完整快照，缺 git 是**数据错误**而非省时间。
- 实测：stable **466ms → 33ms**（同机 5 次平均），三档分离为 33/457/454。req:architecture#bridge-budget-tiers 的预算
  分档（`session.context` 800ms）继续有效，但不再因白跑 git 而长期贴顶。

### 两条防回归闸门 {#regression-gates}

注入体量会被「没人测就慢慢烂」地长上去，而宿主对注入的截断阈值**不透明且静默**（上游
#154：29–35KB 被截到约 2KB，任务清单与当前任务全部不可见且零报错）。故两条性质用断言
钉住：

- **体量上限 15KB**（split 两段合计）。实测 1338 字节，留约 8 倍余量。阈值取自上游维护者
  的明确要求，不是自拟。
- **稳定段不随易变事实漂移**：只动易变事实（journal 行数）时稳定段必须逐字节不变。比
  「跑两轮比相等」更强——排除了「两轮恰好都没变」这种假绿。

两条均经变异验证会红（把易变内容搬进稳定段 / 往易变段塞 56KB 填充）。

### `delegated` 的两份文案是规格要求，**不得对齐** {#delegated-wording-not-aligned}

`workflow.go` 的 Go 常量与 `workflow.md` 模板块**不得**对齐成逐字一致：内建兜底正文**就是**
模板块正文的浓缩版，因为 `.template-hashes.json` 机制决定了用户改过 `workflow.md` 之后就永远
拿不到模板块（`update` 不覆盖被改过的生成文件），这类用户只有内建兜底能覆盖。对齐会让这批用户
失去兜底。误判过程与 `Depth` 字段的删除理由见 req:injection-runtime#injection-defect-fixes-background。


---

## 附录

> 本节是来历、权衡与实测记录；判据与契约在正文，锚点位置未变。

### 背景 {#bootstrap-instruction-background}

模板误导的历史记录留在引导任务；现行要求见正文 `### 契约 {#bootstrap-instruction-contract}`。

### 背景 {#rpc-injection-background}

接线缺陷的调查与提交历史留在任务/会话；现行宿主行为见正文 `### 契约 {#rpc-injection-contract}`。

### 背景 {#shell-ticket-background}

Windows 票据故障的调查留在任务/会话；现行匹配边界见正文 `### 契约 {#shell-ticket-contract}`。

### 背景 {#round-snapshot-background}

快照缺口的调查留在任务/会话；现行触发、格式和失败语义见正文 `### 契约 {#round-snapshot-contract}`。

### 背景：11 个缺陷的复核与误判记录 {#injection-defect-fixes-background}

正文 `## 注入链缺陷修复` 只留判据与断言；这里留下当初的判定过程，尤其是两次**误判**——
它们说明「看起来不对称 / 看起来漂移」不能直接当缺陷修。

- **去重对称性误判（2026-10-03 更正）**：初版把「OpenCode 侧无去重」写成缺陷，
  据此引入的 `lastTurn` 去重本身是一个 bug（`10-02-injection-confirmed-defects` W1 引入，
  `10-03-revert-oc-volatile-dedupe` 撤销）。撤销的理由是三处独立证据：插件 `:20` 与
  `injectContext` 内注释的显式声明、`testdata/e2e/harness.mjs` 每轮构造全新
  `ev = { messages: [] }`、`session.hook("context")` 语义即「每轮注入」。
- **`delegated` 文案误判**：复核初稿把 `workflow.go` 的 Go 常量与 `workflow.md` 模板块列为
  「文案漂移」。实际内建兜底正文**就是**模板块正文的浓缩版——`.template-hashes.json` 机制
  决定了用户改过 `workflow.md` 之后就永远拿不到模板块，这类用户只有内建兜底能覆盖。
  同类地，`Depth` 字段（4 处写入、0 处读取的半实现状态）选择**删除**而非接上排序：
  真正排序会改变既有注入顺序，而 `candidate` 不参与序列化，故删除对下游零影响。
- **`SkipGit` 的实测**：新增前 stable 模式 466ms（同机 5 次平均），开启后 33ms，
  三档分离为 33/457/454。
- **防回归闸门的变异验证**：两条断言都实际改红过——把易变内容搬进稳定段、往易变段塞
  56KB 填充；体量上限 15KB 取自上游维护者明确要求，实测 1338 字节。

### 采 (b) 的候选与依据：父指针镜像为何否决 {#workflow-state-decision}

研究证实两条候选在 OpenCode 侧均无宿主能力缺口：宿主持久化 `session_v2.parent_id`（opencode.db
第一手实证），插件 SDK 可取 `parentID`，子会话创建时写死不变。

- **裁决：(b) delegated 中性状态块。** 判定用 parentID（宿主持久化的权威事实，可按 sessionID
  无限缓存；agent 名单会漂移，只配辅助信号）。RPC 增加可选参数标记子代理形态：会话无指针 ⇒
  渲染 `delegated`（**替代** no_task，建任务引导到不了子代理）；有指针 ⇒ 现行为；缺省 ⇒ 逐字节
  现行为。判定放 TS 侧不违反 req:injection-chain#injection-pipeline-hard-constraints 的「TS 侧不含业务
  逻辑」——TS 只做「parentID 有无」的事实判定并显式传参（与传 contextKey 同构），语义在
  Go/模板侧。
- **(a) 父指针镜像否决留档**：技术上 Go 侧零改动，但三条方向性缺陷——① `in_progress` 块正文按
  主会话流程撰写（派发/验证/合并），镜像诱导子代理做主会话的活；② 主会话 finish 后父键被删，
  镜像退化回 no_task，把建任务引导还给可能还在收尾的子代理；③ volatile 块 CURRENT TASK 误读。
- **(b) 硬约束：Go 内建兜底文案。** 用户 workflow.md 缺 `[workflow-state:delegated]` 块时落
  `genericBreadcrumbBody`（「Refer to workflow.md」对子代理零信息）；模板哈希机制使迁移只覆盖
  新装与未改过的存量安装，改过 workflow.md 的用户只有内建兜底能覆盖。兜底正文即角色宣告的
  浓缩版，与「上游刻意让降级可见」不冲突。
