# 注入链与上下文编译

## 核心机制设计 {#injection-core-mechanisms}

### 规范分层与清单注入 {#spec-layering-and-injection}

规范文件位于 `.specrune/spec/**/*.md`，按目录分层：`.specrune/spec/<package>/<layer>/<file>.md`，包与层从路径推导。规范选取**沿用上游机制，不做自动匹配**：

- **显式清单优先**：每个任务有 `implement.jsonl` / `check.jsonl` 两份清单（`task create` 时创建为空，由 AI 在规划阶段逐条填充「文件 + 选中原因」）。子代理注入时按清单逐条物化，受单文件上限与总字节预算裁剪
- **任务产物**：任务的 `prd.md` / `design.md` / `implement.md` 存在即注入，顺序固定（prd → design → implement）
- **研究代理**：不要求任务目录，注入规范目录树概览，先看清项目有哪些规范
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
- **会话身份三通道（按可靠度排序）**：扩展/调用方显式传入 → 环境变量（`TRELLIS_CONTEXT_ID` 与经审计的平台原生变量表）→ 30 秒 shell 票据（钩子写给紧随其后的命令，须「新鲜 + 属本仓库 + 匹配当前子命令」三条件同时成立且唯一命中）。无身份即无活跃任务，绝不推断。CLI 无显式覆盖且原生身份候选冲突时明确报错，不按变量顺序择一或退回票据（req:subagents#codex-session-injection）。
- **worktree 天然隔离**：会话文件位于各自 worktree 的 `.specrune/.runtime/` 内，多窗口各持独立指针，互不覆盖。

上游的 `#549`（会话 ID 跨嵌套继承）、`#608`（single-session fallback 导致跨会话误绑定）、`#511`（静默覆盖进行中任务）、`#415`（多 worktree 合并时 Session 冲突）全部源自「靠会话身份推断 active 任务」。本方案取消了 single-session fallback 与「无身份时猜归属」的全部路径：身份解析不出，就明确返回「无活跃任务」，误绑定在结构上不再出现。

> **v0.1.1 备注（已裁决，2026-09-24）**：曾规划 `.trellis/tasks/.active` 单文件 + `task setActive`。经裁决采纳**每会话文件模型**：同一 worktree 开多窗口时 `.active` 单文件会互相覆盖指针（#511 形态换门而入），会话文件天然规避；且与上游 `active_task.py` 的会话指针语义对齐，符合「尽可能一致」原则。

### 注入管线与硬约束 {#injection-pipeline-hard-constraints}

1. **前缀逐字节稳定**：注入到 systemPrompt 的内容必须逐字节稳定，否则 provider 的 prefix cache 会从 byte 0 失效。稳定内容（身份/包/路径）写进宿主的结构化 prompt 段——Pi 侧即 `before_agent_start` 事件的 `systemPromptOptions.sections`，由宿主按段名 diff 后只向 transcript 追补 delta，逐字节稳定由宿主保证；返回 `systemPrompt` 是「整体替换该 run 的 prompt」的重手段，只在宿主无 sections 时退化使用。易变状态（git/任务进度/计数/时间戳）一律走 append-only 消息，禁止进入 systemPrompt。会话上下文按此拆成两半：`session.context --mode stable` 供稳定段，`--mode volatile` 供逐轮增量。
2. **注入幂等**：注入块用哨兵标记包裹，重复注入可被识别去重，且需在 compaction 后依然存活。主会话的两条注入（稳定段与逐轮消息）同样以哨兵起头，不只子代理 prompt。
3. ~~**每轮禁止创建进程**：上下文获取必须走**已建立的**常驻子进程（stdio 帧管道一次往返），**逐轮不得 spawn**~~ **已废弃（2026-09-28，req:architecture#bridge-no-cache）**：常驻的前提被实测推翻（缓存 TTL 1s 而轮次间隔秒到分钟，永远命中不了），**进程形态以 req:architecture#bridge-no-cache 为准——每次调用现开进程**，不再是「已建立的」子进程。（上游用 Python 逐轮 spawn 并靠 1500ms 缓存打补丁）。单次往返需设硬超时，超时即降级，不得阻塞推理循环。传输层由「本地套接字一次往返」改为**宿主与~~常驻~~ `specrune hook-serve` 子进程之间的 stdio 帧管道**（req:architecture#injection-bridge-process-shape）。
   - **超时必须用真正的 I/O deadline 实现，不能只靠 `context` + 协程竞速（2026-09-27 复核：本条继续有效，只换载体）。** 被放弃的 `Read` 仍会阻塞在系统调用上直到对端有数据或流关闭，**那个 goroutine 会一直挂着并占住一条管道**——竞速写法只是让调用方提前返回，并没有真正取消 I/O。**载体变更**：原表述点名 `net.Conn.SetDeadline` / `SetReadDeadline`（AF_UNIX 套接字专用）；stdio 管道侧对应 `*os.File.SetReadDeadline` / `SetWriteDeadline`（Go 1.20+ 起 `os.File` 提供，对 pollable 的管道 fd 生效）。**「取消是真实的」这个理由原样成立**，超时后同样必须**销毁并重起子进程**，而不是在坏流上继续猜（既有口径见 `cli/hookserve.go`：出现不可恢复的解帧错误即结束服务，让宿主重起新桥）。~~约定：单次取上下文 200ms deadline。~~ → 按方法分档（req:injection-chain#budget-tier-contract / req:architecture#bridge-budget-tiers）。
    > **v0.1.3 勘误（2026-09-27，req:injection-chain#injection-budget-tiers）**：上面「单次取上下文 200ms」这条约定**对 `session.context` 从未成立过**，该数字已由 req:injection-chain#injection-budget-tiers 取代为**按方法分档**（`session.context` 800ms，其余 200ms）。失效机制：`BuildSessionContext` 每次要跑 git（status / for-each-ref / log），本机实测净成本 **372ms**（常驻 `hook-serve` 进程内 11 次请求减去 1 次的启动成本，摊到单次），而 200ms 正是为它定的。两个宿主逐轮都套用这条 deadline，于是一直在超时——Pi 的稳定段/易变段因此每轮静默丢失，只有不跑 git 的 `workflow.state` 面包屑能到。本节其余内容（超时必须真正取消 I/O、不得靠 `context` 竞速）**继续有效**。~~两个宿主（Pi 的 hook-serve 桥、OpenCode 的套接字）~~ 的这处分叉随本次退役消失：**两个宿主共用同一座 stdio 桥**（req:architecture#injection-bridge-process-shape），此前「只有 Bun（OpenCode）能直连套接字、Node（Pi）不能」的分叉不再是设计变量。
   - **两个宿主共用一座桥（2026-09-27 裁决）**：逐轮 `session.context`（stable / volatile）与 `workflow.state` 由宿主 spawn ~~常驻~~ `specrune hook-serve` 子进程，经 stdin/stdout 帧管道复用（~~一次建立、逐轮复用~~**每次调用现开进程**，超时销毁子进程后带熔断重起；**进程形态以 req:architecture#bridge-no-cache 为准**）。~~为何不用套接字：Pi 由 Node 启动，Node 在 Windows 上不支持 AF_UNIX（实测 EACCES），直连套接字只在 Bun 宿主（OpenCode）可行。~~ **这处分叉已消失**——stdio 管道在 Node 与 Bun 上行为一致，运行时差异不再是设计变量，Pi 侧原为绕开它而建的桥成为**两个宿主共同的唯一路径**。子代理的 `context.compile` 非逐轮（一次派发一次调用），仍走异步 CLI 并带进程内兜底。完整契约见 req:architecture#injection-bridge-percall。
   - **机制前史（2026-09-27 补记，避免重复试错）**：这不是第一次撞墙。`36ccd9c` 曾引入 `pi-extension/`——一份 Node 直连 AF_UNIX 的 TS 扩展，其 README 已逐字记下「libuv 在部分 Windows 机器上直接报 `EACCES`，连 `net.createServer().listen({ path })` 都不行」；`114d35b` 因「无人加载的平行实现」将其整体删除，Pi 回落逐轮 CLI，这堵墙随之被遗忘。同批删掉的 `client.ts` 还带一个可注入的传输层（`RpcClientOptions.dial`，README 称「协议逻辑跟传输层无关，换成什么流都能跑」）——即后来被反复提议的「通用传输层」，它建过、没人用、删了。两条结论：① Windows 上不要重提「Node 直连套接字」；② 通用传输层属 YAGNI，真正缺的是「一条在每个宿主运行时都真能用的传输」，而不是抽象。另：req:engineering#transport-af-unix-retired 已明确否决 Win32 命名管道（选 AF_UNIX 的收益就是「命名管道工作量归零」），若要重启该路线须先解释为何当年判它不值。
4. **不污染用户可见输入**：禁止通过改写 bash 命令传递上下文标识（上游做法），改用扩展侧内存键与核心侧会话表。
5. **单实现**：上下文编译逻辑只存在于 Go 一处，TS 侧不含任何业务逻辑，从结构上消除双实现不一致。

### 注入快照（可观测性） {#injection-snapshot}

每次 `context.compile` 成功时落一份快照，内容包括：

- 注入块全文
- 命中的规范清单，逐条附「为何被选中」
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
- **运输层多扩展兼容（2026-09-30 裁决，req:subagents#subagent-transport-compat）**：pi 生态存在多种互不兼容的 subagent 扩展，运输层不再绑定单一包——`SubagentTransport` 接口 + GG/NB 双完整适配器，探测顺序 GG 服务符号 → NB ping/ready，Lite 与裸装报错引导，不做内建兜底运输。接缝字面量契约（服务符号、RPC 通道名、事件名单复数前缀、终态词表）钉在 req:subagents#subagent-transport-compat。

---

## 逐轮注入的预算分档与会话上下文缓存（2026-09-27 追加） {#injection-budget-tiers}

### 背景 {#budget-tier-background}

req:injection-runtime#opencode-rpc-injection / req:injection-runtime#windows-shell-ticket 修好接线之后，逐轮注入仍只送进来面包屑，稳定段与易变段每轮静默超时。根因不是接线，是**预算与实现成本不匹配**：

`req:injection-chain#injection-pipeline-hard-constraints` 定的「单次取上下文 200ms deadline」就是为 `session.context` 定的，而 `BuildSessionContext` 每次都要跑 git（`status` / `for-each-ref` / `log`）。本机实测：

| 测法 | 结果 |
|---|---|
| `specrune context` 冷启动（含进程启动） | 523ms |
| `specrune context` 热 | 447ms |
| 常驻 `hook-serve` 内 11 次请求总耗时 | 4167ms |
| 常驻 `hook-serve` 内 1 次请求总耗时 | 443ms |
| **单次净成本**（(4167−443)/10） | **372ms** |

即这条 deadline 从写下那天起就没成立过。两个宿主逐轮都套用它：~~Pi 走 `hook-serve` 桥、OpenCode 走套接字~~ **（测量时的形态；2026-09-27 起两个宿主共用同一座 stdio 桥，req:architecture#injection-bridge-process-shape）**，于是**两个宿主的稳定段与易变段都在每轮静默超时**，只有不跑 git 的 `workflow.state` 面包屑能送达。面包屑恰好含 no_task 引导（req:injection-runtime#rpc-injection-background），所以「无任务时零引导」那个最要命的症状被掩盖成「只有一点引导」。

这也解释了为什么 req:injection-chain#injection-pipeline-hard-constraints 选了 200ms 却从没被质疑过：超时是静默的（req:architecture#daemon-lifecycle-retired 要求显式暴露，但那段代码路径当时还没有把失败说出来）。

> **上表是新节的设计依据，不可删**（2026-09-27 注）：372ms 这个实测净成本直接决定了 req:architecture#bridge-budget-tiers 的 800ms 档位与 req:architecture#bridge-no-cache 缓存的必要性。**测量在常驻 `hook-serve` 子进程内完成这一事实本身就是「缓存要搬进子进程而非跨进程共享」的先例依据**。

### 契约 {#budget-tier-contract}

**预算按方法分档**，依据是「这个方法要付多少钱」，不是「一个数管全部」：

| 方法 | 预算 | 依据 |
|---|---|---|
| `session.context` | 800ms | 实测 372ms 的 2 倍余量 |
| 其余（`workflow.state` 等纯读盘方法） | 200ms | 不跑 git，短到「子进程卡死」不拖慢调用。~~`session.handshake`~~ 已随守护进程删除（req:architecture#daemon-rpc-retired） |

800ms 仍远小于「Agent 推理循环不可阻塞」能接受的量级；高预算只在缓存失效的那一轮兑现。

> **2026-09-27 改写**：**预算分档的数字不变，但生效点从「两个 TS 侧各写一份常数」移到桥这一侧**（req:architecture#bridge-budget-tiers）——两个宿主即将共用同一个 `hook-serve`，预算只能有一个来源。TS 侧不再自带 deadline 常数，只保留「等不到响应就降级」的超时兜底。这顺带修掉一个活 bug：Pi 侧至今只用了单一 200ms 常数（`extension.ts` 的 `send()` 对所有方法统一使用），故 Pi 的 `session.context` 从未吃到过 800ms 档。

**~~守护进程侧~~桥侧加会话上下文缓存**，让稳态不必付这 372ms：

- 键：`(CleanPath(repoRoot), contextKey)`，以 NUL 分隔（NUL 不可能出现在路径里，避免 `/repo` 清缓存时误清 `/repo-two`）。**继续有效**（req:architecture#bridge-no-cache 沿用）。
- 失效两条路，缺一不可：
  - ~~**事件失效（快路径）**：所有状态变更都经 `broadcastStateChanged` 收口（watcher 事件与任务写操作都在那里汇流），按仓库清空该仓库全部条目。~~ **已废弃**——`broadcastStateChanged`（9 个调用点）与 `daemon/watch.go`（fsnotify，226 行）随守护进程删除。**改写为哨兵文件 mtime 比对**（req:architecture#bridge-no-cache）：写操作在 `.specrune/.runtime/` 落一个带 mtime 的哨兵文件，桥每次请求 `os.Stat` 一次（约 0.1ms）比对。**为何更简单也更全**：现有 watcher 恰恰**看不见 CLI 写操作**（那正是它需要 broadcast 漏斗的原因），哨兵方案下 CLI 写操作天然被覆盖，**没有漏斗可漏**。
  - **TTL 失效（兜底）**：1s。**继续有效**。理由不变：volatile 段含 GIT STATUS，**改源码文件不触发任何事件**，没有 TTL 的话「工作区有未提交改动」会一直停在缓存那一刻。1s 的取舍：一次模型调用内部可能触发多次 context 请求（工具循环），1s 足以收敛成一次 git；跨轮次（秒级）大多自然过期，保证「刚刚改了什么」不晚于一轮进上下文。
- 条目上限 256，超限按插入序号淘汰最旧。**继续有效**（req:architecture#bridge-no-cache）；~~守护进程跨仓库常驻~~ → **桥只服务单个宿主，但缓存按仓库根分桶，单仓库下 N=1**（req:architecture#bridge-no-resident-state）。不封顶就是 req:engineering#risk-and-open-items「长跑后无界增长」的又一个实例。
- **命中与未命中必须渲染出完全一致的结果**：两种路径共用同一个 `splitResult`，两份渲染逻辑分叉就等于缓存变成「有时新有时旧」。
- 缓存是加速器：nil / 未命中 / 失效都只是退回「现算」，不影响正确性。

### 非目标 {#budget-tier-non-goals}

- 不改 req:injection-chain#injection-pipeline-hard-constraints 的其余内容（超时必须真正取消 I/O、不得靠 `context` 竞速）——那条继续有效（载体由 `net.Conn` 改为 `os.File`，req:injection-chain#injection-pipeline-hard-constraints）。
- 不给 `context.compile` 恢复预算（该调用已随 req:injection-runtime#opencode-rpc-injection 删除）。
- 不追求缓存命中率指标；它只是让 800ms 预算不必每轮兑现。
- **不优化 `BuildSessionContext` 本身的 372ms**——缓存解决的是重复付，不是首次付。首次那一轮仍要付满 800ms 档。

### 守护机制 {#budget-tier-guard}

- `sessionctxcache_test.go`（**随守护进程删除后迁入 `hook-serve` 桥**，req:architecture#bridge-no-cache）：往返、TTL 过期且过期条目被删、按仓库清空的范围、**前缀相同仓库不被误清**（NUL 分隔的回归闸门）、条目上限、nil 缓存零值安全。**新增**：哨兵 mtime 变化后失效、未变化时命中（req:architecture#bridge-no-cache 契约要求）。
- ~~`ocplatform` 文本断言：两个预算常量存在、`session.context` 调用点显式传高档预算、旧单档常量名 `COMPILE_BUDGET_MS` 已消失。~~ **已改写（2026-09-27）**：预算移到桥侧后，**TS 侧不应再存在预算常数**——断言方向反转：插件源码中不得再出现 `BUDGET_MS` 一类常数，档位表只存在于 Go 侧（req:architecture#bridge-budget-tiers）。`plugin_contract_test.go` 相应调整。
- 端到端：`SPECRUNE_PLUGIN_DEBUG=1 opencode run --standalone --print-logs` 必须出现「注入 STABLE N 字节」与「注入易变段 N 字节」两行，而不再只有面包屑。

本节按 §N 只追加规则新增。

---

## 面包屑 `{task}` 槽位的填值契约（2026-10-05 追加） {#breadcrumb-task-placeholder}

### 背景 {#task-placeholder-background}

req:injection-runtime#shell-ticket-incidental-findings 记的缺陷：`workflow.md` 的块正文里有字面量 `Active task: {task}`，而
渲染侧没有任何替换逻辑，于是逐轮注入给模型的是一个没被填的花括号占位符。
本节关闭它。req:injection-runtime#shell-ticket-incidental-findings 的过期锚点与错记的块数已就地更正（编号未动）。

值本来就在手上：`BreadcrumbInput.TaskID` 由唯一调用方
`internal/cli/context.go` 填成 `active.BreadcrumbID(root)`，不需要新增接线。

### 裁决记录 {#task-placeholder-decision}

| # | 决策点 | 选定 | 否决项与代价 |
|---|---|---|---|
| 1 | 填值还是删行 | **填值，模板一个字都不动** | 删掉 `Active task: {task}` 那一行同样能消掉占位符且不需要新逻辑，但会让模板偏离上游——面包屑输出格式与上游逐字一致是硬约束，而上游是 22 平台共用一份 `workflow.md`。模板一偏离，本仓库对上游行为的逐字对齐承诺就不成立了 |
| 2 | 值填进哪个位置 | **`FilterPlatform` 之后、写进 builder 之前** | 更早的位置（如取块后立刻填）会让槽位在平台标记块分切之前就消失；分切按整行处理，填值时机混进来只会多一处需要推理的耦合 |
| 3 | 空 `TaskID` 怎么办 | **原样保留 `{task}`** | 填空串会产出 `Active task: `（尾部一个空格、读起来像渲染坏了）。保留槽位与本仓库「刻意让降级可见、不猜内容、不静默跳过」的哲学一致（同 `genericBreadcrumbBody`）：让槽位自己显形，用户看得见并去修 `workflow.md` |
| 4 | 正文与首行重复怎么办 | **接受这处冗余** | 首行已有 `Task: <id> (<status>)`，正文那行讲的是同一件事。看着冗余，但裁决 1 的约束下「不填」比「重复」更糟——不填是给模型一个假槽位 |

### 契约 {#task-placeholder-contract}

**R1 在 `BuildBreadcrumb` 里填值。** 替换发生在平台标记块分切之后、正文写进
builder 之前：`strings.ReplaceAll(body, "{task}", in.TaskID)`，仅在
`in.TaskID != ""` 时执行。**不新增参数、不改调用方**——`TaskID` 已在参数里。

**R2 模板与安装副本都不改。** 三处副本共 16 处字面量逐字保留：native 6 处
（`scaffold.go` 的 6 个块）、tdd 4 处（`workflowtemplates.go`）、安装副本
`.specrune/workflow.md` 6 处。安装副本是存量仓库的读取来源，改它反而会让存量
与模板不一致。

**R3 空 `TaskID` 时保留槽位。** 不替换、不填空串，原样输出 `{task}`（裁决 3）。
这条要有独立用例，不能靠「正常路径测不到」蒙混：`no_task` / `delegated` 两块
本身不含槽位，但用户自定义 `workflow.md` 可以写出「空 TaskID + 含槽位正文」
这个组合。

### 已知边界 {#task-placeholder-known-limits}

**填值后正文与首行讲同一件事**（裁决 4）。这是上游模板的结构决定的，本仓库
选择承担而不是改模板。

**同族的 `{developer}` 槽位不在本节范围内。** `scaffold.go` 里 workspace
`index.md` 模板的 `+-- {developer}/` 同样没被填，但它在另一条渲染路径上——
产物、渲染时机、替换值的来源全不同。并进来会把变更边界从一个渲染点扩到两个，
**记为同族欠账，另立任务**。

**`<task>` 是另一种形态，不在 R1 的替换范围内。** `completed` / `canceled` 块的
命令示例里另有 `<task>` 形态的引用（各 1 处与 4 处，三处副本同形），R1 只替换
`{task}`，所以这些 `<task>` 填值后仍是原样交给模型。两点记录：其一，**16 处的
计数不含 `<task>`**，`{task}` 每块恰好 1 处；其二，`<task>` 与 `{task}` 不是同
一个东西——前者是上游命令示例里写给人看的读法（模型能从前一句的 `Task: <id>` 推出
该填什么），后者是渲染槽位。本节不裁决要不要替换它，**先记为边界**；真要替换
是另一个决策（会改变交付给模型的命令原文），不在 R1/R2 内。

### 守护机制 {#task-placeholder-guard}

- **逐块而非逐状态**：`planning` / `in_progress` / `completed` / `canceled`
  与两个 inline 变体各自一条用例，断言渲染产物里不含 `{task}` 且带出了真实的
  任务引用。只测一个状态正是台账 N15 记的成因（test-thinking §3b）。
- **模板未变的回归断言**：三处副本各自的 `{task}` 字面量处数（6 / 4 / 6）与
  槽位行原文逐字钉住。这条守的是**另一种修法**——把整行删掉同样能让渲染产物
  干净，但会让模板偏离上游；有了它那种修法会当场变红。
- **`no_task` / `delegated` 的反向断言**：整块渲染产物逐字等于「首行 + 模板块
  正文」，且任务引用不得进正文。刻意传非空 `TaskID`——无条件往正文插引用的
  错误写法只在这个组合下才现形。
- **空 `TaskID` 的独立用例**：槽位原样保留，且断言**不是**被填成空串
  （`Active task: ` 是反向特征）。

---

## 主题优先装配（--package / slug 提升） {#research-package-priority}

research 角色的规范装配从**纯轮转**升级为**加权轮转**：主题优先包每轮各取 1 个、普通包每 2 轮取 1 个（吞吐 ×2）；无优先声明时逐位退化为既有的纯轮转装配（req:injection-chain#spec-layering-and-injection 研究代理的目录树概览）。

- **两个主题信号源**：① `dispatch --package` 与 `context compile --role research --package` 的显式声明（两命令同 flag 同语义）；② slug 的分隔段（`-` / `_` / `.` 切开）恰为规范包名时自动提升（`desktop-remote-terminal` → `desktop`）。两源合并去重（保持首次出现序）后生效。
- **优先信号必须落在真实规范包上**：优先包与实际 spec 目录取交集，拼错的包名**告警不静默**——「以为优先了实际没有」比不传更糟；`dispatch` 打 stderr，`context compile` 进单行 JSON 的 `warnings` 键。
- **两本账闭环**：`dispatch` 落底单时把有效优先集记入 `priorityPkgs`（`omitempty`，无信号不落字段）；裸 `context compile`（`--package` 未显式声明）自动采用本任务最近一张**带信号**底单的有效集，并在 `Warnings` 标出来源——显式声明优先，底单不覆盖人的决定；最近底单无信号时不回溯更早的信号。派发语境的「无信号」是显式结论：本单不继承上一张底单的主题。
- **装配序**：`round=0` 时优先包与普通包各取第 0 个（`index.md` 入口保底同轮进）；循环上限**预先算定**——优先包先取尽时奇数轮天然为空，那不是「全部取尽」，按空轮提前退出会静默截断尾部条目。
- **落账形状**：`dispatch` stdout 不再逐条列裁剪，改为单行摘要「底单已落: <path>（进 N 条 | 仅索引行 M 条: <包> k/…）」；逐条明细仍在底单 JSON 与快照里。
