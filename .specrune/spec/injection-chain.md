# 注入链与上下文编译

## 核心机制设计 {#injection-core-mechanisms}

### 规范分层与清单注入 {#spec-layering-and-injection}

规范文件位于 `.specrune/spec/**/*.md`，按目录分层：`.specrune/spec/<package>/<layer>/<file>.md`，包与层从路径推导。规范选取**沿用上游机制，不做自动匹配**：

- **显式清单优先**：每个任务有 `implement.jsonl` / `check.jsonl` 两份清单（`task create` 时创建为空，由 AI 在规划阶段逐条填充「文件 + 选中原因」）。子代理注入时按清单逐条物化，受单文件上限与总字节预算裁剪
- **任务产物**：任务的 `prd.md` / `design.md` / `implement.md` 存在即注入，顺序固定（prd → design → implement）
- **研究代理**：不要求任务目录，先交付精简规范导航，再按调查问题读取正文。导航覆盖 `.specrune/spec/` 根目录和嵌套 Markdown，使用路径及简短标题定位，无 index.md 时仍须可发现；不自动预加载普通规范正文。根目录公共规范在前，主题目录按 req:injection-chain#research-package-priority 排序。
- **研究导航的预算与失败**：正常未预加载正文不记淘汰、不逐文件报警；只有导航本身遗漏或真实读取故障才记诊断，并在块内给出一条汇总及规范根路径。必需说明无法装入预算时编译失败，不返回看似完整的空块。标题读取与正文读取采用相同路径沙箱，稳定输入产生稳定块。
- **零条目门控**（上游原版语义）：清单为零条目时 `task start` 报错拒绝，确要留空须显式 `--allow-empty-context`——堵住上游 #573「大量任务在无规范上下文下运行」的主路径

```yaml
---
scope: backend            # 领域分类（可选，仅展示）
globs: ["src/api/**"]     # 路径匹配（可选，仅展示）
tags: [zod, validation]   # 检索标签（可选，仅展示）
priority: 10              # 排序权重（可选，仅展示）
always: false             # 是否无条件注入（可选，仅展示）
---
```

> **v0.1.1 备注（已裁决，2026-09-24）**：曾规划「任务 touch × 规范 scope 求交集、按 priority 排序」的自动匹配机制，经核查**上游没有这套机制**——上游规范文件没有 frontmatter，选取完全靠人工清单。本项目以「尽可能与上游一致」为原则，裁决不做自动匹配。上例 frontmatter 字段在实际实现中**已解析并透传给控制台展示，但不参与注入选择**；缺失时按路径推导兜底，行为与上游一致。

**与上游的差异**：上游清单为空时任务会在无规范上下文下运行（#573）。本方案沿用上游的零条目门控 + 显式 bypass，把「静默地没有规范」变成「显式地选择没有规范」；其余选取机制与上游逐字对齐。

### 任务状态机与显式绑定 {#task-state-machine-binding}

状态取值在上游词表 `planning / in_progress / completed / done` 之外增加 `canceled`（放弃该任务，**req:task-lifecycle#task-cancel-and-setmeta**）：task.json 的 `status` 保留任意字符串（读兼容上游与自定义扩展），已知值做语义判断，「工作流阶段」语义由 `workflow.md` 承载。

> **req:task-lifecycle#terminal-state-done-merge 就地更新**：`done` 与 `completed` 无行为差异，已并入 `completed`。
> **写入口**四值为 `planning / in_progress / completed / canceled`；
> **读侧**仍认 `done`（老仓库兼容），本段「保留任意字符串」的读宽松约定不变。

- **单一绑定源（每会话一份）**：`.specrune/.runtime/sessions/<contextKey>.json` 存当前任务引用，原子写入（temp+rename，崩溃不留半截文件）。
- **绑定必须显式**：切换任务通过 `task start`。解析**禁用**上游真正的病灶——「会话目录里只有一个文件，那它就是活跃任务的」single-session fallback 不存在。
- **会话身份三通道（按可靠度排序）**：扩展/调用方显式传入 → 环境变量（`SPECRUNE_CONTEXT_ID` 与经审计的平台原生变量表）→ 30 秒 shell 票据（钩子写给紧随其后的命令，须「新鲜 + 属本仓库 + 匹配当前子命令」三条件同时成立且唯一命中）。无身份即无活跃任务，绝不推断。CLI 无显式覆盖且原生身份候选冲突时明确报错，不按变量顺序择一或退回票据（req:subagents#codex-session-injection）。
- **worktree 天然隔离**：会话文件位于各自 worktree 的 `.specrune/.runtime/` 内，多窗口各持独立指针，互不覆盖。

上游的 `#549`（会话 ID 跨嵌套继承）、`#608`（single-session fallback 导致跨会话误绑定）、`#511`（静默覆盖进行中任务）、`#415`（多 worktree 合并时 Session 冲突）全部源自「靠会话身份推断 active 任务」。本方案取消了 single-session fallback 与「无身份时猜归属」的全部路径：身份解析不出，就明确返回「无活跃任务」，误绑定在结构上不再出现。

> **v0.1.1 备注（已裁决，2026-09-24）**：曾规划旧根的 `tasks/.active` 单文件 + `task setActive`。经裁决采纳**每会话文件模型**：同一 worktree 开多窗口时 `.active` 单文件会互相覆盖指针（#511 形态换门而入），会话文件天然规避；且与上游 `active_task.py` 的会话指针语义对齐，符合「尽可能一致」原则。

### 注入管线与硬约束 {#injection-pipeline-hard-constraints}

1. **前缀逐字节稳定**：注入到 systemPrompt 的内容必须逐字节稳定，否则 provider 的 prefix cache 会从 byte 0 失效。稳定内容（身份/包/路径）写进宿主的结构化 prompt 段——Pi 侧即 `before_agent_start` 事件的 `systemPromptOptions.sections`，由宿主按段名 diff 后只向 transcript 追补 delta，逐字节稳定由宿主保证；返回 `systemPrompt` 是「整体替换该 run 的 prompt」的重手段，只在宿主无 sections 时退化使用。易变状态（git/任务进度/计数/时间戳）一律走 append-only 消息，禁止进入 systemPrompt。自动升级提示同理属于易变状态，只能走 append-only 消息（req:cli-commands#auto-update-contract）。会话上下文按此拆成两半：`session.context --mode stable` 供稳定段，`--mode volatile` 供逐轮增量。
2. **注入幂等**：注入块用哨兵标记包裹，重复注入可被识别去重，且需在 compaction 后依然存活。主会话的两条注入（稳定段与逐轮消息）同样以哨兵起头，不只子代理 prompt。
3. ~~**每轮禁止创建进程**：上下文获取必须走**已建立的**常驻子进程（stdio 帧管道一次往返），**逐轮不得 spawn**~~ **已废弃（2026-09-28，req:architecture#bridge-no-cache）**：常驻的前提被实测推翻（缓存 TTL 1s 而轮次间隔秒到分钟，永远命中不了），**进程形态以 req:architecture#bridge-no-cache 为准——每次调用现开进程**，不再是「已建立的」子进程。（上游用 Python 逐轮 spawn 并靠 1500ms 缓存打补丁）。单次往返需设硬超时，超时即降级，不得阻塞推理循环。传输层由「本地套接字一次往返」改为**宿主与~~常驻~~ `specrune hook-serve` 子进程之间的 stdio 帧管道**（req:architecture#injection-bridge-process-shape）。
    - **超时必须真正终止本次调用，不能只靠 `context` + 协程竞速。** per-call 桥超时后结束当前 `hook-serve` 子进程；宿主侧也必须杀掉未响应的子进程并降级，不能在坏流上继续读。预算按方法分档（req:injection-chain#budget-tier-contract / req:architecture#bridge-budget-tiers），下一次调用自然创建新进程。
    > **v0.1.3 勘误（2026-09-27，req:injection-chain#injection-budget-tiers）**：上面「单次取上下文 200ms」这条约定**对 `session.context` 从未成立过**，该数字已由 req:injection-chain#injection-budget-tiers 取代为**按方法分档**（`session.context` 800ms，其余 200ms）。失效机制：`BuildSessionContext` 每次要跑 git（status / for-each-ref / log），本机实测净成本 **372ms**（常驻 `hook-serve` 进程内 11 次请求减去 1 次的启动成本，摊到单次），而 200ms 正是为它定的。两个宿主逐轮都套用这条 deadline，于是一直在超时——Pi 的稳定段/易变段因此每轮静默丢失，只有不跑 git 的 `workflow.state` 面包屑能到。本节其余内容（超时必须真正取消 I/O、不得靠 `context` 竞速）**继续有效**。~~两个宿主（Pi 的 hook-serve 桥、OpenCode 的套接字）~~ 的这处分叉随本次退役消失：**两个宿主共用同一座 stdio 桥**（req:architecture#injection-bridge-process-shape），此前「只有 Bun（OpenCode）能直连套接字、Node（Pi）不能」的分叉不再是设计变量。
    - **两个宿主共用一座桥**：逐轮 `session.context`（stable / volatile）与 `workflow.state` 均由宿主每次调用 `specrune hook-serve`，经 stdin/stdout 帧管道完成一次往返后退出；不复用常驻进程。子代理的 `context.compile` 非逐轮，仍走异步 CLI 直调进程内实现。完整契约见 req:architecture#injection-bridge-percall。
    - 传输层只保留跨宿主均可用的 stdio 帧管道；已退役的 AF_UNIX、命名管道和通用传输层方案不属于当前实现，追溯见 `req:engineering#transport-af-unix-retired`。
   - **DSH 为第三座桥上宿主（2026-10-15）**：DSH 插件（2026-10-16 起住机器级 ~/.dsh/specrune/plugin.js，见 req:subagents#dsh-scope-assets）同样 spawn 逐轮
     `hook-serve` 帧管道，分档 deadline 与熔断复用同一套（与 Pi 侧逐字同源的
     HookBridge）。硬约束 1 的 DSH 实现形状：稳定段注册同步占位
     `systemPrompt.section`、由 `system-prompt/assemble` waterfall 按名覆写
     text（宿主保证段级稳定）；易变段走 `systemPrompt.context` 且**必须注册
     `text` 回调 + 进程内 per-session 缓存**（2026-11-10 修正：DSH 的
     `refreshContext` 在每次请求准入前对已注册 provider 的 context **重读
     provider 文本**，只有 waterfall 新增的 context 保留覆写值——静态 text
     加 waterfall 覆写的姿势会被空串刷掉，面包屑因此从未到达模型；回归测试
     `plugins/dsh/test/volatile-context.test.mjs` 锁两种姿势的差别）。会话身份/
     事件顺序/子代理闸门/派发契约全集见 req:subagents#dsh-host-integration。
4. **不污染用户可见输入**：禁止通过改写 bash 命令传递上下文标识（上游做法），改用扩展侧内存键与核心侧会话表。
5. **单实现**：上下文编译逻辑只存在于 Go 一处，TS 侧不含任何业务逻辑，从结构上消除双实现不一致。

### 注入快照（可观测性） {#injection-snapshot}

每次 `context.compile` 成功时落一份快照，内容包括：

- 注入块全文
- 实际交付的条目清单，逐条附「为何被选中」；条目 `kind: "navigation"` 表示仅交付入口，不能解释为已注入正文或代理已阅读；旧记录缺 kind 沿用既有正文语义
- 因字节预算被裁掉的候选，逐条附「被裁原因」
- 本次任务与 agent 标识

存储于 `.specrune/.state/snapshots/`，默认保留最近 50 份；`.state/` 默认写入 `.gitignore`，不污染仓库。

**记录时机在编译成功处**（v0.1.1 起编译与派发解耦，见 req:injection-chain#subagent-dispatch）：`context.compile` 返回的 `snapshotId` 经扩展透传进工具结果的 `details`，让「子代理实际收到的上下文」永远可以反查；派发方崩溃或子代理未跑完，快照与原因分析也已经在磁盘上。

~~控制台 API 支持读取任意两份快照（回放与 diff 的呈现由消费端完成，v0.1.4 起前端在社区 fork）。~~ **已改写（v0.4.0，控制台删除）**：任意两份快照的读取与 diff 由 `specrune snapshot diff` CLI 与 fork 直读 `.specrune/.state/`（disk-format.md §5）承担。**这是上游完全缺失的能力**——上游的注入过程是黑盒，前缀缓存失效、规范未命中这类问题只能靠猜。

> **2026-09-28 追加**：除 `context.compile` 的子代理快照外，逐轮注入的**稳定段**在字节变化时也会落一份「会话快照」（`Kind=session`），与前者共用同一索引与保留额度——见 req:injection-runtime#per-round-session-snapshot。

### 子代理派发 {#subagent-dispatch}

**编译—派发两步模型（v0.1.1 裁决，2026-09-26）**：~~上下文编译归守护进程~~ → **改写**：上下文编译归 Go 侧的进程内实现（随守护进程删除，req:architecture#daemon-rpc-retired）；~~运输层归 pi-subagents 的进程内派发（`SubagentsService`）~~ → **再改写（2026-09-30，req:subagents#subagent-transport-compat）**：运输层可插拔（`SubagentTransport` 接口，GG/NB 双适配器，探测顺序见 req:subagents#transport-probe-order），两者经 `context.compile` 与所选运输层各自的终态通道对接：

```
specrune_subagent（扩展）
  ① execFile 异步调 specrune context compile --role <r> --task <ref> --json
     → 单行 JSON：{"role","task","context","snapshotId"}（快照已在编译成功处落盘，req:injection-chain#injection-snapshot）
  ② transport.spawn("specrune-<role>", context + 用户 prompt, { description })
     → GG：进程内子会话（foreground，绕过并发队列）；NB：RPC spawn（仅异步，
       前台语义由等待编排达成）。两家子会话同为 newSession({parentSession}) 机制
  ③ 通用等待编排（运输无关）：先订阅该运输层的终态事件再 spawn（避免竞态），
     另以各自的状态查询 500ms 轮询兜底；按 agent id 等待终态后取 result 返回
```

- **`context compile` 契约**：stdout 恒为单行 JSON（扩展侧直接解析，不做人读排版）；`--task` 省略时 research 走规范目录树概览（req:injection-chain#spec-layering-and-injection），其余角色报错提示绑定任务。~~走 CLI 直连 daemon RPC~~ → **改写：走 CLI 异步直调进程内实现，预期耗时毫秒级**（该路径非逐轮，故不经 stdio 桥，req:architecture#injection-bridge-process-shape）；编译失败即派发中止，不产生半截快照。
- **超时语义**：`timeout` 参数到点调所选运输层的 `abort(id)`，结果标注 `state: "timeout"`；终态取值 `completed / failed / aborted / timeout`，除 `completed` 外工具结果一律 `isError: true`——子代理的失败必须如实标出，否则模型会基于「检查过了」继续走。
- **递归闸门（parentSession）**：子会话经 `newSession({parentSession})` 创建（pi-subagents 与 `/fork` / `/clone` 同一机制），会话头首行含 `parentSession` 字段。扩展初始化时读自己会话的该字段判定：是子会话则不注册 `specrune_subagent`、不做工作流上下文注入。判定**宁漏关不误关**：读失败按非子会话处理并告警——误关会让主会话失去派发能力，漏关的后果（子会话多一个不可能被调用的工具）轻得多。旧环境变量闸门随进程内化失效（子父共享环境），不保留。
- ~~**服务缺失降级**：`getSubagentsService()` 不可用时（新环境未装 pi-subagents）工具返回含安装指引的错误，绝不静默失败~~ → **改写（2026-09-30，req:subagents#transport-probe-order）**：探测不到任何运输层时按成因归因报可操作错误（GG 装了但服务被子会话关停撤销 / Lite 不受支持 / 未安装），绝不静默失败，安装指引附两条命令（GG 与 NB 各一）。
- **research 触发契约**：research 角色满足任一量化触发线即应派发——① 调查预计要读 ≥5 个文件，或需要重建一个大子系统/历史模块的脉络；② 答案在仓库外（依赖行为、外部 API、协议文档）且结论会影响需求；③ 调查的阅读量本身会挤占主会话上下文，即结论写下来之后细节不再需要的那类阅读。本条款是三处消费文案的权威依据：workflow 模板 req:scope#why-rewrite-not-fork（`DefaultWorkflowMD()`）、brainstorm skill 的 planning flow、扩展 `specrune_subagent` 的 promptGuidelines——措辞可因载体不同，语义必须一致。research 只描述现状、不做建议；产物是**平铺的报告 `.md`**（每个主题一个 `<slug>.md`）落任务 `research/` 目录，不建子目录、不把引用到的源码复制进任务目录——参考一律用证据卡 `sources[].path`（`file:line`）+ `revision` 经 `git show <rev>:<path>` 重放，报告再经 manifest 引用进入后续阶段。
- **派发参数做类型化校验**，非工作流角色直接拒绝并给出可操作提示；工具约束与角色定义经 `.pi/agents/specrune-*.md` frontmatter 声明（字段收敛为三家交集的扁平标量，req:subagents#transport-agent-definition），由所探测运输层的扩展按 type 名原生加载，本仓库不重复维护一份角色定义。
- **不用 `inheritContext`**：子代理的上下文由 curated context 显式给定，继承父对话会引入噪音且绕过清单机制；也不用 GG 服务独占席位性质的 `registerWorkspaceProvider`（全局唯一席位，不应被工作流占用）。
- **技能加载兜底**：子代理不继承父上下文，模板可能落后于工具版本；派发路径在 curated context 前注入角色技能加载指令（req:subagents#subagent-skill-loading）。模板负责常规路径，派发侧负责旧模板/自定义模板的兜底。
- **运输层多扩展兼容（2026-09-30 裁决，req:subagents#subagent-transport-compat）**：pi 生态存在多种互不兼容的 subagent 扩展，运输层不再绑定单一包——`SubagentTransport` 接口 + GG/NB 双完整适配器，探测顺序 GG 服务符号 → NB ping/ready，Lite 与裸装报错引导，不做内建兜底运输。接缝字面量契约（服务符号、RPC 通道名、事件名单复数前缀、终态词表）钉在 req:subagents#subagent-transport-compat。

## 子代理技能加载 {#subagent-skill-loading}

### 背景与裁决 {#subagent-skill-background}

子代理不继承主会话对话历史，任务上下文由 curated context 显式给定
（req:injection-chain#subagent-dispatch）。模板里的 "Your context has copies"
只在清单完整时成立；`specrune-before-dev` / `specrune-review` 含模板没有完整
复制的约束。`specrune-review` 旧 description 的 "main session only" 会让
check 子代理回避加载。裁决：implement / check 子代理在行动前主动加载各自角色
技能；技能正文同时服务主会话与子代理，子代理边界写进技能。

### 契约 {#subagent-skill-load-contract}

- implement 模板必须点名 `specrune-before-dev`；check 模板必须点名
  `specrune-review`。加载发生在读代码/审查之前。
- 宿主有 skill 工具时优先使用；没有时直接读 `<skills-root>/<name>/SKILL.md`
  （项目 `.agents/skills/`，全局 `~/.agents/skills/`）。两者都不可用 →
  报告 `<name> skill unavailable` 并停止，不得凭记忆继续。
- 主会话加载的其它技能，如需在子代理侧生效，由主会话在派发 prompt 中点名
  （Pi 也可用 `specrune_subagent` 的 `skills` 参数显式传递）；子代理加载角色
  技能后继续加载这些点名技能，任一不可用即报告并停止。宿主不暴露「主会话
  已加载技能列表」是已知边界，父代理必须显式交接。
- `specrune-review` 的 description 不得排除 check 子代理。正文必须有 check
  子代理边界：任务路径来自父代理或 curated context；不建/不切/不结任务、
  不 commit、不改 spec（报 drift）；机械/局部问题在角色允许编辑时就地修，
  design/judgment 停下报告；上下文缺失先报告。
- `specrune-before-dev` 正文必须有 implement 子代理边界：任务路径来自父代理
  或 curated context，不靠 `task current` 推断；不建/不切/不结任务、
  不 commit；上下文缺失先报告。
- 五平台（Pi / OpenCode / Claude Code / Codex / DSH）同义；文案可因载体不同，
  角色名与技能名必须一致。
- 派发路径另有兜底：Pi `specrune_subagent`、Codex `SubagentStart`、DSH 角色
  prompt / system prelude、OpenCode 子代理 system 段在派发或首轮注入同一技能名
  与不可用停止指令。旧模板或用户自定义模板不会让约束静默消失。Claude Code
  没有 SubagentStart hook，模板是它的唯一落点。

### 守护机制 {#subagent-skill-guard}

- `agents_consistency_test.go` 锁五平台 implement / check 模板都含技能名、
  `.agents/skills/` 文件兜底与 `skill unavailable` 停止指令；任一平台漏掉即红。
- `agents_consistency_test.go` 与 `codex_hook_test.go` 锁派发路径的兜底注入
  （Pi / OpenCode / DSH 源码、Codex 渲染结果），并锁 `skills` 参数/点名技能
  的交接文案。
- 技能三处副本（embedded / `.agents` / Claude plugin）逐字节一致；
  `specrune-review` description 不含 `main session only`。
- 现有 `TestSpecCheckGateRepoInstalledSkillsMatchEmbeddedSource` 继续锁
  embedded 与 `.agents`；新增断言覆盖 Claude plugin 副本与 agent 模板
  源/安装副本。

---

## 逐轮注入的预算分档与会话上下文缓存 {#injection-budget-tiers}

### 背景 {#budget-tier-background}

预算数字由历史实测校准；现行分档、缓存与守护见下方契约及 `architecture.md`，完整测量记录留在任务/会话。

### 契约 {#budget-tier-contract}

**预算按方法分档**，依据是「这个方法要付多少钱」，不是「一个数管全部」：

| 方法 | 预算 | 依据 |
|---|---|---|
| `session.context` | 800ms | 实测 372ms 的 2 倍余量 |
| 其余（`workflow.state` 等纯读盘方法） | 200ms | 不跑 git，短到「子进程卡死」不拖慢调用。~~`session.handshake`~~ 已随守护进程删除（req:architecture#daemon-rpc-retired） |

800ms 仍远小于「Agent 推理循环不可阻塞」能接受的量级；高预算只在缓存失效的那一轮兑现。

> **2026-09-27 改写**：**预算分档的数字不变，但生效点从「两个 TS 侧各写一份常数」移到桥这一侧**（req:architecture#bridge-budget-tiers）——两个宿主即将共用同一个 `hook-serve`，预算只能有一个来源。TS 侧不再自带 deadline 常数，只保留「等不到响应就降级」的超时兜底。这顺带修掉一个活 bug：Pi 侧至今只用了单一 200ms 常数（`extension.ts` 的 `send()` 对所有方法统一使用），故 Pi 的 `session.context` 从未吃到过 800ms 档。

逐轮桥**不缓存上下文**：每次调用现开一个 `hook-serve` 子进程并在响应后退出，因此没有 TTL、哨兵失效、缓存上限或跨调用状态。每次调用都重新读取当前状态；桥不可用时只能按 req:architecture#bridge-degradation-contract 降级到宿主微缓存或跳过注入。

### 性能账本 {#injection-performance-ledger}

性能观测是进程内诊断数据，不进入默认 IPC 响应、stdout、快照格式或预算裁决。样本可记录方法、总耗时、启动、构建、渲染、快照、预算与结果；结果至少区分 `success`、`fallback` 和 `timeout`。

- 观测失败不得阻塞或改变注入结果；debug 输出走 stderr，测试可通过进程内 sink 读取。
- 统计使用 nearest-rank 规则计算 p50/p95；空样本返回明确的 empty 结果，统计前复制并排序，不修改调用方样本。
- 样本收集有固定上限并淘汰最旧记录，不形成跨调用的无界历史；per-call 进程退出后样本自然消失。
- p50/p95 只用于预算校准与后续任务定位，不根据单机单次测量自动修改 800ms/200ms 数值。

### 非目标 {#budget-tier-non-goals}

- 不改 req:injection-chain#injection-pipeline-hard-constraints 的其余内容（超时必须真正取消 I/O、不得靠 `context` 竞速）——那条继续有效（载体由 `net.Conn` 改为 `os.File`，req:injection-chain#injection-pipeline-hard-constraints）。
- 不给 `context.compile` 恢复预算（该调用已随 req:injection-runtime#opencode-rpc-injection 删除）。
- 不追求缓存命中率指标；它只是让 800ms 预算不必每轮兑现。
- **不优化 `BuildSessionContext` 本身的 372ms**——缓存解决的是重复付，不是首次付。首次那一轮仍要付满 800ms 档。

### 守护机制 {#budget-tier-guard}

- `TestHookServeRoundTrip` 及 per-call 用例必须覆盖：每次调用独立、子进程退出后下一次调用可用；不再保留已退役的 TTL、哨兵或进程内缓存断言。
- ~~`ocplatform` 文本断言：两个预算常量存在、`session.context` 调用点显式传高档预算、旧单档常量名 `COMPILE_BUDGET_MS` 已消失。~~ **已改写（2026-09-27）**：预算移到桥侧后，**TS 侧不应再存在预算常数**——断言方向反转：插件源码中不得再出现 `BUDGET_MS` 一类常数，档位表只存在于 Go 侧（req:architecture#bridge-budget-tiers）。断言现读 `plugins/opencode/src/plugin.ts`（原 `plugin_contract_test.go` 随平台包删除）。
- 端到端：`SPECRUNE_PLUGIN_DEBUG=1 opencode run --standalone --print-logs` 必须出现「注入 STABLE N 字节」与「注入易变段 N 字节」两行，而不再只有面包屑。

本节按 §N 只追加规则新增。

---

## 面包屑 `{task}` 槽位的填值契约

> 本节已拆到 req:breadcrumb-task-placeholder#breadcrumb-task-placeholder——本文件触达注入预算上限后的**纯搬运**，判据与语义一字未改。

---

## 主题优先装配（--package / slug 提升） {#research-package-priority}

research 的主题目录导航采用**加权轮转**：主题优先包每轮各取 1 个、普通包每 2 轮取 1 个（吞吐 ×2）；无优先声明时退化为纯轮转。根目录公共规范先于主题组，组内涵盖嵌套 Markdown、index.md 优先，其余按路径稳定排序。权重只影响导航顺序，不要求预加载正文，也不排除其它主题。

- **两个主题信号源**：① `dispatch --package` 与 `context compile --role research --package` 的显式声明（两命令同 flag 同语义）；② slug 的分隔段（`-` / `_` / `.` 切开）恰为规范包名时自动提升（`desktop-remote-terminal` → `desktop`）。两源合并去重（保持首次出现序）后生效。
- **优先信号必须落在真实规范包上**：优先包与实际 spec 目录取交集，拼错的包名**告警不静默**——「以为优先了实际没有」比不传更糟；`dispatch` 打 stderr，`context compile` 进单行 JSON 的 `warnings` 键。
- **两本账闭环**：`dispatch` 落底单时把有效优先集记入 `priorityPkgs`（`omitempty`，无信号不落字段）；裸 `context compile`（`--package` 未显式声明）自动采用本任务最近一张**带信号**底单的有效集，并在 `Warnings` 标出来源——显式声明优先，底单不覆盖人的决定；最近底单无信号时不回溯更早的信号。派发语境的「无信号」是显式结论：本单不继承上一张底单的主题。
- **装配序**：`round=0` 时优先包与普通包各取第 0 个（`index.md` 入口保底同轮进）；循环上限**预先算定**——优先包先取尽时奇数轮天然为空，那不是「全部取尽」，按空轮提前退出会静默截断尾部条目。
- **落账形状**：`dispatch` stdout 为单行摘要「底单已落: <path>（导航 N 条 | 无裁剪）」或「导航 N 条 | 导航未交付 M 条: <包> k/…」；明细保留在底单 JSON 与快照里。导航已交付和导航未交付须明确区分；Codex 同任务校验见 req:subagents#codex-dispatch-consistency。
- **底单的边界**：底单记录的是**编译出的上下文清单**（`context` 条目、`priorityPkgs` 与被裁候选），不含调用方提示词或后续文件读取日志。`context.entries[].kind: "navigation"` 和实际导航字节数必须从快照同源透传；列出入口不等于交付全文。启动交付看底单，结论依据看报告证据卡；两者均不能替代完整的实际读取审计。

---

## 实现约定

Go 侧的签名、区块顺序、字节预算表、候选构造与裁剪、快照判定、面包屑渲染分支、必测项与
反例：见 [backend/injection-chain-impl.md](./backend/injection-chain-impl.md)。

> 2026-10-24：这部分原先是并列的 ackend/injection-chain.md。两层合并为单层时一度并入本文，
> 随即因本文件触达 32768 B 注入预算上限而按**纯搬运**拆回独立文件——判据与语义一字未改。
> 拆到子目录的文件不参与 path-ref 校验（散文层豁免的判据是「根目录下的 .md」）。
