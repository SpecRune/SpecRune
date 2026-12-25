# 注入运行时

## 引导任务的脚手架指令 {#bootstrap-instruction-removal}

`init` 每层只铺一份 `index.md`，不预铺主题文件；引导任务 PRD 必须告诉子代理：脚手架是起点不是契约（换成项目真实约束，本项目没有答案的节连同其 assert 一起删）、默认不扩树，并含一条 "Delete spec sections this project has no answer for" 清单项。

验证：go test ./internal/specrune（initbootstrap 脚手架与清单断言）。

### 契约 {#bootstrap-instruction-contract}

不要把示例块或空节当成项目事实留着——子代理会把未替换的示例当契约，代价是一次基于虚构规则的实现。

验证：go test ./internal/specrune（引导任务 PRD 渲染断言）。

### 层名只有一个出口 {#bootstrap-layer-single-source}

层集合只由一处（`SpecLayersForType`）决定，层 index、清单项、`relatedFiles` 与 PRD 段落全从它推导；再列一遍层名会让某类型拿到与被铺目录不一致的引导任务，而 `specs --check` 只查已存在文件，查不出这种不一致。

验证：go test ./internal/specrune（层集合单源性断言）。

### 非目标 {#bootstrap-instruction-non-goals}

不改 create/join 任务的 PRD 形态与 req:scope#what-is-in-scope 的判据；join 任务不涉填规范，不加此指令。注入链路不读 `specrune-setup` 技能。

验证：人工审阅（边界声明，不可机械判定）。

### 守护机制 {#bootstrap-instruction-guard}

清单文案只认一个常量来源；PRD 渲染测试断言其中出现起点声明、删除指令与 `index.md`。

验证：go test ./internal/specrune（initbootstrap 清单与渲染断言）。

---

## OpenCode 逐轮注入的接线 {#opencode-rpc-injection}

> 本节载体已随守护进程废弃，但两条判断仍有效：逐轮注入只能走 stable / volatile 二分；「不对称不是回归」的来历见 req:injection-runtime#rpc-injection-background。

### 契约 {#rpc-injection-contract}

逐轮 `context` 钩子只做两件事：stable 段追加到 system（逐字节稳定，前缀缓存安全），volatile 段与 workflow 面包屑合成一条消息追加到 `ev.messages`。易变内容不得进稳定段；`ev.messages` 改动只影响当次调用，不进持久历史，因此不得对易变段去重。任一步失败都沿既有降级链处理，不阻断本轮。

验证：node --test plugins/opencode/test/package.test.mjs（逐轮注入与 stable/volatile 断言）；go test ./internal/cli ./internal/specrune。

### 非目标 {#rpc-injection-non-goals}

不改 Pi 侧行为；不给 OpenCode 补子代理派发工具；不动 req:injection-chain#injection-pipeline-hard-constraints 的 stable / volatile 二分原则。

验证：人工审阅（边界声明，不可机械判定）。

### 守护机制 {#rpc-injection-guard}

内嵌 TS 文本断言插件源码不再出现已删除的调用；端到端经调试开关确认 stable 字节数与面包屑状态。

验证：node --test plugins/opencode/test/package.test.mjs。

---

## shell 票据的 Windows 调用形态 {#windows-shell-ticket}

### 契约 {#shell-ticket-contract}

票据匹配正则允许可选路径前缀与 `.exe`，覆盖 `task start|current|finish` 与 `session record`；边界保持词边界，`foo-specrune task start` 之类不得匹配。票据其余字段与 TTL 不变（req:cli-contract#env-extension-side-notes）。判据是「这条命令需不需要会话身份」，不是「它属不属于 task」：漏认 `session record` 会让该命令结构上读不到票据，OpenCode 上会话身份恒空。

验证：go test ./internal/cli（TestCLISessionRecordReadsShellTicket）；node --test plugins/opencode/test/package.test.mjs。

### 顺带发现、未修 {#shell-ticket-incidental-findings}

`workflow.md` 的 `[workflow-state:*]` 块含字面量 `{task}`，渲染侧没有替换逻辑，逐轮面包屑交出去的是未填的槽位；两宿主同病。修法直接，单独走任务，不混入接线改动。

验证：人工审阅（已知缺口，独立任务处置）。

### 守护机制 {#shell-ticket-guard}

只有文本断言不够：写端正则认了而 Go 侧白名单没加时，两侧各自单测都绿而票据照样读不到——跨语言边界两侧没有编译期检查。故 Go 侧须有行为断言，TS 正则另靠端到端跑一次确认票据文件落下且 `task current` 能读回。

验证：go test ./internal/cli ./internal/specrune；node --test plugins/opencode/test/package.test.mjs。

---

## 逐轮会话快照 {#per-round-session-snapshot}

### 契约 {#round-snapshot-contract}

- **对象与触发**：只记逐轮注入的稳定段（`mode ∈ {stable, split}`）；稳定段哈希与同一会话上一份快照相同则不写盘。
- **位置与额度**：与子代理快照共用索引和最近 50 份额度；目录可整删。
- **类型**：快照带 `Kind`（会话 `session` / 子代理 `subagent`），无该字段的旧记录按子代理处理。
- **身份**：会话快照以 `contextKey` 命名（`session|<key>`），与子代理命名空间分开。
- **两宿主一致**：在共用 Go 路径生成，宿主 TS 不感知。
- **best-effort**：落盘失败静默吞掉，不改变返回值、不阻塞推理、不刷 stderr。

验证：go test ./internal/specrune ./internal/cli（逐轮快照与 hook-serve 往返断言）。

### 与既有契约的关系 {#round-snapshot-relation}

req:injection-runtime#rpc-injection-contract 的「逐轮路径不产生注入快照」改为「默认不落盘；稳定段字节变化时落一份」；子代理快照语义只补 `Kind` 标记；req:architecture#bridge-non-goals 的 carve-out 认可本领域函数。热路径仍受 `session.context` 800ms 与降级契约支配。

验证：go test ./internal/specrune ./internal/cli。

### 非目标 {#round-snapshot-non-goals}

不改宿主 TS；不给 OpenCode 补子代理派发（维持 req:injection-runtime#rpc-injection-non-goals）；不记录 volatile 段；不引入分类保留额度或跨进程文件锁。

验证：人工审阅（边界声明，不可机械判定）。

### 守护机制 {#round-snapshot-guard}

同稳定段两次只落一份、变化后再落一份；`hook-serve` 往返后索引出现会话条目、再调不增；既有子代理快照测试不回归；文本断言不出现已删除调用。

验证：go test ./internal/specrune ./internal/cli。

---

## 子代理会话的注入口径一致性 {#workflow-state-consistency}

### 问题 {#workflow-state-problem}

问题归因保留为边界说明：子代理会话键可能没有任务指针，而全局任务表仍有任务；处置见契约。

验证：人工审阅（背景说明，不可机械判定）。

### 契约 {#workflow-state-contract}

- **块内自洽**：逐轮注入不得同时说「本会话无任务」与「全局任务表有派给本会话开发者的任务」。
- **no_task 引导的例外**：建任务引导不得到达在岗子代理——其指令所指任务的会话指针存在。
- **子代理角色指引**：注入应表明角色与「任务上下文来自 curated prompt、create/finish 不归它管」。
- **主会话语义不变**：无任务主会话仍收 no_task 引导（req:injection-runtime#opencode-rpc-injection），`--slug` 示例要求不变（req:task-lifecycle#task-create-slug-required）。

验证：go test ./internal/specrune ./internal/cli（delegated 渲染与子代理判定断言）；node --test plugins/dsh/test/volatile-context.test.mjs。

### 适用面 {#workflow-state-applicability}

OpenCode 受累，按 req:injection-runtime#workflow-state-decision 修复；Pi 子会话逐轮注入整体关闭，无矛盾块，无需修复；DSH 以宿主 `origin`/`delegationDepth` 判定子代理并传 `role:"subagent"` 走 delegated 渲染，两位面照注，只换面包屑角色（req:subagents#dsh-host-integration）。

验证：node --test plugins/dsh/test/volatile-context.test.mjs plugins/opencode/test/package.test.mjs。

---

## 注入链缺陷修复 {#injection-defect-fixes}

本节的判据与断言是对注入链全面复核后的行为变更，下列各锚点与原文不动，只在需要时回指；误判过程见 req:injection-runtime#injection-defect-fixes-background。

验证：人工审阅（索引说明，不可机械判定）。

### 逐轮易变段的去重服从持久化语义，不服从两宿主的对称（req:injection-chain#injection-pipeline-hard-constraints、req:subagent-dispatch#subagent-dispatch） {#volatile-dedup-persistence}

两宿主写法相同、语义相反：Pi 的消息进 transcript 历史，去重正确；OpenCode 的 `ev.messages` 只影响当次调用，**禁止去重**——未变不投递等于该轮丢失易变段与面包屑。判据：改注入前先答「这份内容下一轮还在不在」，不在就不能去重。哨兵两宿主都要有，但不得加在 `<workflow-state>` 面包屑上。反向断言要求 OpenCode 侧不存在去重代码且易变段组装到 push 之间无分支。

验证：go test ./internal/specrune（TestHostDedupFollowsPersistenceNotSymmetry）。

### 熔断必须覆盖「桥卡死」，且成功要清零（req:architecture#bridge-degradation-contract） {#circuit-breaker-covers-bridge}

超时是瞬时故障，须计入连续失败；成功路径必须清零连续计数，否则偶发超时会把健康桥打进冷却。告警文案须区分「无法启动」与「已启动但不回话」，写错会把排障引向 PATH。

验证：node --test plugins/dsh/test/bridge-timeout-count.test.mjs plugins/dsh/test/hook-bridge.test.mjs。

### 会话快照的 stable 是正面事实，不是「没有新快照」（req:injection-runtime#per-round-session-snapshot） {#snapshot-stable-positive-fact}

未变时不新建记录，只把既有记录标 `stable: true`；新建会让 50 份额度被同一内容填满、淹没「哪一轮变了」。就地更新不打乱索引顺序；淘汰时同步清 `Latest`，否则「基准被淘汰」与「首次编译」无法区分，稳定性比较悄悄从头开始。

验证：go test ./internal/specrune（快照 stable 与淘汰断言）。

### 降级必须说真话（req:injection-chain#injection-snapshot） {#degradation-truthful}

降级报告要能回答「为什么某条规范没被注入」：manifest 告警不得丢弃并要进 prompt 正文（stderr 子代理读不到）；丢弃原因不得沿用清单声明的理由；目录上限截断必须留裁决；研究导航已交付不得再记 `Dropped`，其遗漏或读取故障须块内可见，必需说明放不下则编译失败；候选按路径去重且产物身份取并集，丢了产物标记会把大 `prd.md` 截半而条目数、体积断言全绿。

验证：go test ./internal/specrune ./internal/cli（manifest 与降级报告断言）。

### 稳定段不采集 git（req:injection-chain#injection-pipeline-hard-constraints、req:architecture#bridge-budget-tiers） {#stable-segment-no-git}

`RenderSessionStable` 不读 git；仅在 `mode == "stable"` 且不输出完整 JSON 时跳过 git 采集——JSON 路径缺 git 是数据错误不是省时间。跳过使 stable 从 ~466ms 降到 ~33ms，预算分档（`session.context` 800ms）继续有效但不再贴顶。

验证：go test ./internal/specrune（stable 渲染与 SkipGit 断言）。

### 两条防回归闸门 {#regression-gates}

宿主对注入的截断阈值不透明且静默，故用断言钉住两条：split 两段合计上限 15KB（实测留约 8 倍余量）；只动易变事实时稳定段必须逐字节不变。两条都经变异验证会红。

验证：go test ./internal/specrune ./internal/cli（注入体量与稳定段不变断言）。

### `delegated` 的两份文案是规格要求，不得对齐 {#delegated-wording-not-aligned}

Go 内建兜底文案与 `workflow.md` 模板块不得对齐成逐字一致：用户改过 `workflow.md` 后不再拿到模板块，只有内建兜底能覆盖；对齐会让这批用户失去兜底。来历见 req:injection-runtime#injection-defect-fixes-background。

验证：go test ./internal/specrune（内建兜底与模板哈希断言）。

---

## 附录

> 来历、权衡与实测记录；判据与契约在正文，锚点位置未变。

### 背景 {#bootstrap-instruction-background}

历史记录留在任务/会话；现行要求见 req:injection-runtime#bootstrap-instruction-contract。

验证：人工审阅（历史记录指针）。

### 背景 {#rpc-injection-background}

调查与提交历史留在任务/会话；现行宿主行为见 req:injection-runtime#rpc-injection-contract。

验证：人工审阅（历史记录指针）。

### 背景 {#shell-ticket-background}

Windows 票据故障的调查留在任务/会话；现行匹配边界见 req:injection-runtime#shell-ticket-contract。

验证：人工审阅（历史记录指针）。

### 背景 {#round-snapshot-background}

快照缺口的调查留在任务/会话；现行触发、格式和失败语义见 req:injection-runtime#round-snapshot-contract。

验证：人工审阅（历史记录指针）。

### 背景：11 个缺陷的复核与误判记录 {#injection-defect-fixes-background}

两次误判留档：① 去重对称性误判——把「OpenCode 无去重」当缺陷修，引入的去重本身是 bug，撤销理由是三处独立证据（插件合同、e2e 每轮新 `ev`、`context` 协议语义）；② `delegated` 文案误判——内建兜底是模板块的浓缩版，模板哈希机制使改过 `workflow.md` 的用户拿不到模板；`Depth` 半实现字段选择删除而非接上排序。另有 stable 实测量级（466ms → 33ms）与两条闸门的变异验证记录。

验证：人工审阅（误判记录）。

### 采 (b) 的候选与依据：父指针镜像为何否决 {#workflow-state-decision}

裁决用 delegated 中性状态块：判定用宿主持久化的 parentID（agent 名单会漂移，只作辅助），TS 只做事实判定并显式传参（语义在 Go/模板侧，符合 req:injection-chain#injection-pipeline-hard-constraints）。否决父指针镜像的三条缺陷：主会话正文诱导子代理做主线活；主会话 finish 后父键被删、镜像退化回 no_task 把建任务引导还给在岗子代理；volatile 块误读。硬约束：用户 `workflow.md` 缺 delegated 块时落 Go 内建兜底。

验证：人工审阅（裁决记录）。
