# 子代理

## 子代理运输层多扩展兼容：GG+NB 双适配器 {#subagent-transport-compat}

### 背景与裁决 {#transport-background-decision}

pi 生态存在多种互不兼容的 subagent 扩展，用户基数差异悬殊（周下载，2026-09-22~28，
api.npmjs.org）：`pi-subagents`（nicobailon，下称 NB）185,674、`@gotgenes/pi-subagents`
（下称 GG）2,757、`pi-subagents-lite`（下称 Lite）545。v0.1.1 以来的运输层只认 GG 的
`Symbol.for` 服务接缝，装 NB 的头部用户被挡在门外。本节裁决：**运输层可插拔**——扩展
内置 `SubagentTransport` 接口，GG 与 NB 各挂一个完整适配器；Lite 与裸装报错引导；
不做内建兜底运输（v0.1.1 否决过的自研 spawn 链路不复活，req:scope#confirmed-decisions）。

探测看接缝、不看工具名：NB 与 GG 的模型工具同名 `subagent`（参数还不同：`task` 对
`prompt`），工具名判别必然误判。三包同时安装会冲突（同类工具互抢），适配层按「探测到
哪个用哪个」设计，不尝试同时驱动多家。

### 探测顺序与降级（字面量契约之一） {#transport-probe-order}

每次派发现场探测（`resolveTransport`），顺序：

1. **GG**：`globalThis[Symbol.for("@gotgenes/pi-subagents:service")]` 可取且含 `spawn`
   方法 → GG 适配器。**禁止缓存探测结果**：GG 在任一 in-process 子会话关停时会
   unpublish 共享服务且无再发布路径（2026-09-30 实测，接缝在本进程内永久失效直至重启
   pi），服务可在会话中途消失。
2. **NB**：向 `pi.events` 发 `subagents:rpc:v1:request` 信封 `{version:1, requestId,
   method:"ping", params:{}}`、在 `subagents:rpc:v1:reply:<requestId>` 得 `version:1`
   回信（或此前收到过 `subagents:rpc:v1:ready` 就绪广播）→ NB 适配器。**正探测结果可按
   会话缓存**：该接缝由宿主事件总线介导，不会被模块状态拆除；负结果不缓存（NB 可能
   稍后才加载完）。缓存与 ping 广告的能力位（当前只取 `capabilities.status`，决定要不要
   做轮询兜底）同寿命，均在 `session_shutdown` 复位；非标准宿主（RPC / 长期进程）不发
   shutdown 时，能力位可能跨会话残留——它只影响「省一次轮询往返」，错判方向是少查而非
   谎报，代价可控。
3. **降级文案按成因归因**（同一个「探测不到」至少三种成因）：
   - 活动工具含 GG 专属工具（`get_subagent_result` / `steer_subagent`）而服务符号不可
     取 → 「GG 已知缺陷：本进程内有子代理结束过，服务已被撤销；重启 pi 可恢复，或改用
     NB」；
   - 活动工具含 `Agent`（Lite 的工具面）→ 「pi-subagents-lite 暂不受支持」，引导改装
     NB 或 GG；
   - 都不是 → 「未安装」，附两条安装命令：
     `pi install npm:@gotgenes/pi-subagents`、`pi install npm:pi-subagents`。

### 两适配器的接缝契约（字面量契约之二） {#transport-adapter-seam}

**GG（现状下沉，行为不变）**：

- 服务键：`Symbol.for("@gotgenes/pi-subagents:service")`；发现走 `globalThis`，不走
  动态 import（扩展在项目目录，模块解析看不到 agent 级 npm 树）。
- spawn：服务 `spawn(type, prompt, { foreground: true, description })`，立即返回 id；
  foreground 绕过并发队列、由 GG 内联渲染进度。
- 终态事件：完成走复数前缀的 `subagents:completed`，失败走 `subagents:failed`；payload
  至少 `{id, status, result?, error?}`。进度事件 `subagents:started`。终态事件订阅必须
  先于 spawn（同一轮事件循环内同步完成，事件派发不能插进中间）。
- 状态查询：服务 `getRecord(id)` 500ms 轮询兜底；中止：服务 `abort(id)`。
- **终态词表（七值全收）**：`queued|running|completed|steered|aborted|stopped|error`。
  `steered` 是终态但非错误——事件路径它走完成通道；事件丢失退化为纯轮询时，终态集合
  若漏了它，等待会悬挂到 timeout（2026-09-30 顺手修复的悬挂缝隙）。归一：`completed`
  与 `steered` → completed；`error` → failed；`aborted`/`stopped` → aborted。

**NB（新增）**：

- RPC 通道（版本化）：请求 `subagents:rpc:v1:request`，回信
  `subagents:rpc:v1:reply:<requestId>`，就绪广播 `subagents:rpc:v1:ready`。请求信封
  `{version:1, requestId, method, params}`，回信 `{version, requestId, success,
  data|error{code,message}}`。本适配器用到的方法面：`ping`（探测）、`spawn`
  （**仅异步**——前台语义由等待编排达成，不阻塞主进程）、`status`（轮询兜底）、
  `stop`（中止，即发即忘）。
- 生命周期事件（**单数**前缀，与 GG 的复数前缀相向）：`subagent:async-complete`
  （终态）、`subagent:async-started`（进度）。事件与轮询按 run id 匹配，run id 取自
  spawn 回信。
- **接缝形状（2026-09-30 实机实测；原始载荷取证见任务 `research/nb-real-shapes.md`）**：
  NB 载荷没有稳定文档，但当前版本的四处形状是确定的，按此实现并保持防御式：
  - **spawn 回信**：`data` 顶层只有 `text` 与 `details`，**run id 在
    `data.details.runId`**（顶层无 `runId`/`id`；`details.asyncId` 是异步句柄，
    与 run id 不是一回事）。初版按顶层 `data.runId` 取 id，真机上把**跑成功**的
    run 同步抛成 `spawn reply carried no run id`，成功误报为失败。
  - **终态事件 `subagent:async-complete`**：终态词在**顶层 `state`**（实测
    `"complete"`，配 `success:true`），**没有 `outcome` 字段**；run id 在 `id` 与
    `runId` 两个同值键。产出口径取 `results[].output`——顶层 `summary` 带
    `"<agent>:\n"` 前缀，只作文案兜底。
  - **status DTO**（请求参数实测用 `{runId}` 定位 run）：终态证据分散在三处，
    判定顺序即优先级——`asyncSnapshot.runs[].state`（先按 run id 匹配）→
    `details.results[]`（含 `success:false` 即 failed，否则取产出）→
    `details.lifecycleStatus.processTerminal`（进程退出证明，状态词表
    `pending|observed|unknown|not-started`）。
  - **ping 广告**：本扩展只消费 `capabilities.status`（决定要不要做 status 轮询
    兜底），其余能力位（`asyncSpawn`/`steer`/`stop`/`resume`/
    `processTerminalProof`/`cost`）与 `events` 通道自述本版不读。
- **终态判别读状态词体系**；`success:false`（run 级失败标志）与 `timedOut:true`
  （时间/轮次上限软失败）映射为 failed 并附 error 说明；`success:true` **不**作成功
  证据（它也可能只表示「这次调用成功」而非「这个 run 成功」）。判定不了终态就不判
  ——留给轮询路径在一个轮询周期内收敛，宁多等 500ms 不误判成败。
- **进程已 `observed` 但读不出任何成败词**：按 **failed** 收敛，并注明「结果不可读」。
  这是唯一允许「无成败证据也收敛」的情形：不收敛就是无限等到超时，谎报成功则把
  失败当交付——两者都不可接受。其余读不出词的情形一律不判。e2e 用例 21 钉住这条
  （删掉该支即退化为与合法超时不可区分的干等，req:subagents#transport-guard）。

**接口前提（递归闸门）**：`SubagentTransport` 的实现必须保证其子会话可被 session_start
的 `parentSession` 判据识别（GG 与 NB 的进程内子会话都经 `newSession({parentSession})`，
判据成立）；实现做不到时自行承担递归风险并在适配器内另设闸门。闸门本身（宁漏关不误关、
读失败按主会话处理）不改。

### 状态归一与结果呈现（不变量） {#transport-state-normalization}

- 接口只出口扩展自有四值词表：`completed / failed / aborted / timeout`；各包词表
  （GG 七值、NB run 工件体系）关进各自适配器。
- `timeout` 由通用等待编排自管（GG/Lite 无时间超时、NB 有但接口不同，自管是唯一公共
  项）；除 `completed` 外工具结果一律 `isError: true`（req:injection-chain#subagent-dispatch 超时语义不变）。
- 工具结果 `details` 形状不变：`{kind, state, agent, subagentId, snapshotId, task}`；
  tool_result 钩子的 isError 映射消费的仍是 `details.state`。
- **超时/中止的 250ms 抓取窗口**：到点先 `abort`，再给一轮限时回读补部分产出
  （与改造前 `getRecord` 无条件回传的行为一致）。窗口内若真实终态抢先到达，如实按真实
  终态呈现（如 `completed`）比盖 `timeout` 更准。回读必须区分「记录在但未终态」与
  「取不到记录」——用 `terminal` 标志表达，不拿 `null` 兼表两义（拿 null 判会让跑到
  一半的产出被静默丢弃，2026-09-30 质检修掉的回归）。

### agent 定义（三家交集） {#transport-agent-definition}

`.pi/agents/*.md` 与 `~/.pi/agent/agents/*.md` 是 GG/NB/Lite 三家共同的扫描位置（同名
优先级一致：项目 > 用户 > 内置），文件名即类型名。frontmatter 收敛为三家交集字段的
**扁平标量**：`name / description / tools / model / thinking / max_turns`——GG 的解析器
是真 YAML，Lite 是朴素解析器，交集字段必须保持扁平（禁用 `|` 块标量等 YAML 专有写法）；
正文即 system prompt。工具约束由所探测适配器的扩展原生加载，SpecRune 只做校验 + 缺定义
报错。Lite 虽不进本期运输，定义层不排它。

### 守护机制 {#transport-guard}

- `core/internal/cli/pi_extension_bridge_test.go` 按既有文本断言模式补：接口存在、
  接缝字面量集中在常量区（每个字面量全源恰一次，其余引用常量）、探测顺序（GG 先于
  NB）、`steered` 在终态集合、两条安装命令与 Lite 点名在场、GG 探测无缓存。
- agent 定义交集由文本断言守护：frontmatter 字段 ∈ 交集集合、无块标量写法。
- 派发编排的 e2e 模拟入库为可复现回归资产：`plugins/pi/test/` 的 Node 测试与
  `core/internal/cli/bridge_parity_e2e_test.go` 读取 `plugins/pi/src/extension.ts`，
  经 Node type-stripping 直接加载扩展源码。覆盖事件路径、纯轮询收敛、超时保留部分产出、
  三态降级、NB rpc 全链路、CLI 会话键传递。逐例清服务符号 + `session_shutdown`
  隔离防串味（缺 `SPECRUNE_BIN` 等前提即前置失败，不允许退回真 `specrune` 造成假象）。
  node 缺失或 <22.6 时跳过（版本闸门有表测防放宽）；假 CLI 是 POSIX sh，Windows 上跳过。
  历史实证：它抓出了超时丢部分产出与 `steered` 守卫假通过两个真实缺陷。
  2026-09-30 补充：假 NB 对端的夹具已按实机形状对齐（spawn 回信 run id 只在
  `data.details.runId`、`async-complete` 用 `state`+`results[].output`、status DTO 用
  `details.lifecycleStatus`/`asyncSnapshot.runs[]`、ping 广告 `capabilities.status`）。
  夹具与现实脱节等于让全绿的回归资产为错误形状背书——比没覆盖更坏。两条新断言钉住
  本次错位：19 号（run id 只在 `details` 时仍派发成功）、20 号（只有 `state` 即收敛，
  产出取 `results[].output` 而非带前缀的 `summary`）。

### 非目标 {#transport-non-goals}

- 不适配 Lite（零程序化接缝，报错引导）、`@henryqw/pi-subagent`（周下载第二梯队，
  后续候选）、上游 tintinweb 变体。
- 不做内建兜底运输（官方示例的子进程模式）；不假设可同时驱动多家扩展。
- 不动 Go core、hook-serve 桥、OpenCode 插件、ChildSessionGate 判据、ContextCompiler
  契约、`specrune context compile` CLI 契约（req:architecture#injection-bridge-process-shape 的逐轮路径与预算表不受影响）。

## 子代理主动加载角色技能 {#subagent-skill-loading}

implement / check 子代理在行动前加载各自角色技能；完整契约、主会话点名技能的
交接与守护见 req:injection-chain#subagent-skill-loading。

---

## Codex 宿主接入 {#codex-host-integration}

### 范围与资产 {#codex-scope-assets}

Codex 适配由独立 npm 包 `plugins/codex` 安装：先 `npm i -g specrune-codex`，再在项目里
执行 `specrune-codex install`，它写项目级 `.codex/hooks.json`、
`.codex/agents/specrune-{implement,check,research}.toml` 与
`.codex/specrune/bin/specrune[.exe]`（依赖里的平台二进制；解析不到时不复制该文件，
hook 回退 PATH）。npx 只适合一次性试装。
CLI 已不再识别 `init --codex` / `--platform codex`；旧 CLI 写下的 `specrune_*.toml`
需用户按 `plugins/codex/README.md` 的手工删除指引清理（CLI 不再提供平台 legacy 检测）。
技能继续只落共享根 `.agents/skills/`；Codex 原生发现该目录，不复制副本。
Codex 子代理继承当前模型与权限，不在模板里锁定模型或放宽沙箱。

`hooks.json` 只注册 `SessionStart`、`UserPromptSubmit`、`SubagentStart`，调用同一
`specrune codex-hook` 原生事件适配入口。它直接调用共享 Go 业务，不经
Pi/OpenCode 的 `HookBridge → hook-serve` 帧协议，不另起业务子进程。Hook 命令写成
`"<项目>/.codex/specrune/bin/specrune[.exe]" codex-hook`（带引号，路径含空格仍可执行）；
解析不到二进制时保留裸 `specrune codex-hook`，运行时从 PATH 寻找当前单二进制。安装结果须
明确提示用户在 Codex `/hooks` 审阅并信任项目 Hook。Codex 的信任门禁由宿主
执行，SpecRune 不代替用户修改信任状态。已有的 `hooks.json` 只增补自有 Hook，
更新只替换自有 Hook、保留用户 Hook；卸载按命令粒度只擦除裸命令与
`<项目>/.codex/specrune/bin/` 下的绝对命令，并删除 `.codex/specrune/`，保留
同组用户 Hook 及其组属性；更新将自有命令移至当前模板组，避免重复注册。已有自有 Hook 即使安装时无需改写，也须记入清单；无法解析且未装入
自有 Hook 的用户配置不认领，也不得通过 update 的哈希修复间接认领。安装幂等性按事件和模板 matcher 判定；缺少预期 matcher 时迁移自有命令，保留同组用户命令及属性，避免重复触发。
已有 agent 文件跳过写入时，仅对已有清单记录或内容与当前模板一致的文件恢复登记；同名用户文件不认领。
`codex-hook help/-h/--help` 在读取 stdin 前输出帮助并退出 0，其余非空参数仍属用法错误。
项目级文件只按模板清单认领；
`update`、`uninstall`、`ablate/restore` 不得误管 `.codex/` 下其它用户文件。

### 安装静态预检 {#codex-install-preflight}

`specrune doctor` 在清单标记已配置 Codex，或项目 hooks 文件含自有命令时，
自动检查 `.codex/hooks.json`；不以 `.codex/` 目录存在作为安装依据。
即使 tasks 目录不存在也运行此检查。未安装 Codex 且只有用户配置时静默跳过。

- 缺失、不可读、非法 JSON/必要结构，以及三个预期事件缺少
  `specrune codex-hook` 或自有 handler 的 type 不是 `command`，记 errors。
- 自有命令识别复用安装器的精确命令边界。matcher 按内嵌模板逐值比较；
  差异记 warnings，并明确是模板漂移，不宣称任意自定义正则无效或语义不等价。
  同事件重复自有命令、非预期事件中的自有命令同样告警；邻接用户命令不计入。
- 使用当前进程 PATH 静态查找 `specrune`，不可执行或不可找到记 errors；
  不执行 hooks、用户命令或探测子进程，不据此保证版本兼容或宿主 PATH 相同。
- 每次预检均提示：仅检查项目文件与当前 PATH；宿主信任/启用状态未验证，
  需在 Codex `/hooks` 审阅当前定义。不得推断已信任、读取或修改全局信任配置。
- 沿用 doctor 的 errors/warnings/fixed 输出及退出码；仅 warnings 为 0，
  errors 为 1，文本与 JSON 一致。`--fix` 对 Codex 预检仍只报不修，
  不修改项目 hooks、平台资产或清单。既有补证据卡行为保持不变。

### 会话与注入 {#codex-session-injection}

Hook stdin 为 JSON 事件，`session_id` 为身份权威，使用
`ResolveContextKeyFull(Platform="codex", AllowEnvironmentContext=false)`。
缺身份、未知事件及无关子代理安静返回，不借用环境或其它会话任务。
从进程工作目录向上查找项目；shell CLI 保留 `CODEX_THREAD_ID` / 显式 context-key 入口。
`SessionStart` 与逐轮提示不要求模型逐命令传递 context-key；普通 CLI 自动读取唯一的宿主身份。
CLI 身份优先级为显式 `--context-key` → `SPECRUNE_CONTEXT_ID` → 原生身份。
`SPECRUNE_CONTEXT_ID` 保留调用方显式覆盖语义；
Pi 的命令级注入必须压过继承的原生变量。
没有上述显式身份时，原生环境按规范平台收集，平台内保留 session → conversation → transcript
的优先层级；各平台最高可用层候选按最终 context-key 去重。不同原生身份产生明确的冲突错误，
提示清理继承环境或显式指定身份，不按变量顺序择一、退回票据或执行相关读写。
唯一原生身份自动解析；无身份保持原有契约。环境覆盖值即便来自继承也按显式契约使用，
因此不承诺自动识别任意嵌套宿主：启动内层宿主时应清理外层覆盖，或由内层执行桥重新注入。
Claude 的 `CLAUDE_ENV_FILE` 桥同时导出 `CLAUDE_CODE_SESSION_ID` 与事件确定的
`SPECRUNE_CONTEXT_ID`，安全引用两个值、替换各自旧行并保留其它环境设置；使后续 CLI
在继承其它原生变量时仍使用 Claude 当前身份。
此检查位于 CLI 会话解析边界，Hook 的权威事件身份和插件显式身份不受环境冲突影响。
不根据项目目录变量或进程名猜测嵌套宿主；Codex 适配器不修改宿主 shell 环境。
已解析的 context-key 必须贯穿 `packages` 与上下文包范围筛选；
底层不得重新读取环境选择活跃任务，显式 key 和 Hook/插件传入的身份同样适用。
`SubagentStart` 的事件身份仅用于父任务编译，不作为子代理自身 CLI 身份交付。

输出使用 JSON `hookSpecificOutput.hookEventName/additionalContext`；诊断使用
`systemMessage`，业务失败不阻断对话。独立成功内容与诊断可同时交付；
子代理无成功上下文时的模型可见诊断见 req:subagents#codex-subagent-failure-context。

- `SessionStart`：仅交付角色中立的项目入口、规范/技能路径与按需查询命令。
  startup/resume/clear/compact 同路，不扫描 git/journal，不写会话快照，
  不指示已经派出的子代理再次派发。
- `UserPromptSubmit`：仅查询本会话 workflow-state，按 `dispatch.mode`（及按阶段覆盖）
  选择基础 / inline 文案。
  跳过关键字抑制本轮面包屑；不再自动附完整易变上下文，按需通过 CLI 查询。
- `SubagentStart`：仅三种自有角色调用共享 Go `CompileContext`。
  implement/check 使用当前会话任务与对应 manifest；research 可无任务，输出精简规范导航，按问题读取正文。
  交付头包含明确角色、任务及 included/truncated/dropped/warnings 状态，
  `<!-- specrune-codex-context -->` 仅表示收到编译结果，不表示资料完整。
  截断/丢弃与快照等警告必须进入正文；不重写编译器及其预算/快照协议。

### 子代理失败诊断 {#codex-subagent-failure-context}

自有 `SubagentStart` 已识别但上下文编译失败或等待超时、没有成功内容时，
保留 `systemMessage`，并通过 `hookSpecificOutput.additionalContext` 交付
`Context status: unavailable`、同一具体错误以及向父代理索取明确任务路径的恢复指引。
不得只依赖宿主 UI 警告让模型得知失败；不得伪造 compiled 状态、交付标记、任务路径或父会话身份。
子代理不得自行绑定或猜测父任务。已有独立成功内容时原样保留，不以失败摘要覆盖。
缺身份、无关角色、无效事件继续按静默降级契约处理；失败输出仍为正常 JSON、退出码 0。

### 无任务交付标识 {#codex-empty-task-label}

编译结果无有效任务时，research 的 Active task 为 `(none; research overview only)`；
implement/check 为 `(none; required task unavailable)`，不得将这两种角色描述成 research 概览。
失效任务指针产生的编译器警告、included/truncated/dropped 状态照常交付；交付标记不代表任务资料完整。

### 输入、执行与输出等待边界 {#codex-input-execution-output}

stdin 解码最多 1 MiB、等待 500ms；收到完整 JSON 对象即可继续，不要求 EOF。
无效输入安静返回，超时输出诊断。状态调用等待 200ms；编译采用独立 20s
容错上限（与 Pi 编译调用上限一致，不是延迟目标），不套用逐轮桥默认预算。
模板宿主超时：启动/逐轮 3s，子代理 30s；真实 stdout 写出设置 1s deadline。
这些值保留宿主兜底余量，不能保证异常文件系统中的入口定位也按时返回。

等待超时丢弃迟到结果，工作线程不写 App 输出流。业务函数仍无协作式取消，
已发生的快照写入不回滚；正式 CLI 退出结束剩余 Go 工作，外部子进程清理不作保证。
不能将本接口当成长寿命进程的可取消调用服务。Pi/OpenCode 仍为按次启动的
帧协议桥；Codex 为宿主直接启动的单事件命令，不引入常驻进程。

### research 派发任务一致性 {#codex-dispatch-consistency}

Codex research 派发采用同任务规则：`dispatch <slug> --codex [--task <ref>]`
必须先确认当前 Codex 会话身份及其有效绑定任务；已解析为 Codex 的会话即使不带
`--codex` 也执行同一检查。显式 --task 不得绕过。缺身份、身份冲突、无绑定、
失效/损坏任务或目标与当前任务不同均明确失败，先于上下文编译、快照与底单写入。
有效任务须有可解析的 task.json，原始 status 是非空字符串；沿用读侧自定义/legacy
状态兼容，不把 LoadTask 的缺省 unknown 当成存在 status 的证据。
目标缺省取绑定任务；等价路径按 tasks 范围内解析后的真实目录比较，不比较原字符串
或上下文 hash。成功仍输出单行摘要，无跨任务交接 JSON；导航条目及底单的可选 kind
遵循 req:injection-chain#research-package-priority。

本操作不改父会话绑定或任务状态。错配报告当前/目标任务并提示协调会话显式切换；
`task start` 绑定并激活任务，可能推进 planning/canceled 状态，不得自动调用来消除
错误。其它平台和无宿主 shell 的显式派发保留原有行为；--codex 明确要求 Codex
身份，不接受其它平台 context-key。身份优先级沿 req:subagents#codex-session-injection。

协调技能必须在严格派发成功后才启动 research，并将确认的预期任务路径交给子代理；
派发到启动核对期间不切换父任务。子代理先恢复完整 Hook 输出，再比较 Hook Active
task 与预期任务的真实目录。有预期却无可核实 Hook 任务、任务不一致或上下文不可用
时停止任务相关读写并报告，不以父显式路径覆盖另一 Hook 任务，不借父 context-key
或自动绑定。未携带严格派发预期的普通缺上下文恢复及无任务独立 overview 仍遵循
既有契约。启动核对是角色协议；本机制不承诺宿主强制阻止任意绕过派发的 agent。

本修复不新增 context compile --dispatch、pending 队列、精确底单优先集锁定或
旧快照重放；同任务不同主题的最新优先集选择不由任务一致性检查解决。

### 子代理交付与恢复 {#codex-delivery-recovery}

代理模板必须先核对角色与任务，已经派出的角色不得按主会话工作流递归派发自己。
若宿主将长 Hook 输出落盘，先读取宿主明确给出的完整输出文件；预览中的交付标记
不代表资料完整。随后补读截断/丢弃项及任务 PRD、design、implement 和对应 manifest
引用的规范。没有注入时，使用父代理明确给出的任务路径；不得从其它会话推测任务。
research 导航条目不表示正文已提供，也不属于需要全部补读的截断/丢弃项：先根据调查问题
选择入口，再读取相关规范、关联条款、源码和测试。启动头须区别导航与正文数量，不能把
included 数量写成已读规范数；正常按需未加载不触发恢复故障。五宿主遵循同一导航协议：
Codex/Pi/DSH 使用已交付的共享编译块，Claude Code/OpenCode 原生 research 模板显式获取
`specrune context compile --role research` 的导航；任务已确认时使用该任务路径，不能从
子会话身份猜父任务。Codex 严格任务不一致仍停止，不以自取覆盖错误任务。
缺少必需任务资料时向父代理报告，research 无任务时仍可完成独立调研。
check 默认只报告，只有父代理明确要求修复才编辑。Codex research 在 Hook
交付或父代理显式路径确认任务目录后，只写该任务 `research/<slug>.md` 平铺报告，
以 `status` / `sources` / `revision` YAML 证据卡开头；先落报告，再回复路径与摘要。
不得从子会话自己的 `task current` 或继承环境推断父任务；无可核实任务但问题可独立
调查时仅返回有来源的结论，不猜目录。research 不编辑代码、规格、平台配置或任务既有
工件，也不递归派发同角色；写报告是唯一例外，不放宽宿主权限。

模板不设置 `additionalContextLimit`，沿用宿主默认溢出处理，避免替宿主制定高注入量。
Go 编译器 `max_total_bytes` 与宿主按 token 估算的交付阈值是两层独立限制。
宿主版本、信任状态、溢出提示及模型是否遵循恢复步骤须做真实宿主验收；
CLI/模板测试不能代替该验收。不生成全局 `config.toml` 或强制代理深度、模型及权限。

research 的仓库可见面收敛为任务 `research/` 下的**平铺报告 `.md`**（每个主题一个
`<slug>.md`）：不建子目录（如 `_refs/`）、不把引用到的源码复制进任务目录，参考一律用
证据卡 `sources[].path`（`file:line`）+ `revision` 溯源。`research/` 下的子目录或非
`.md` 条目属车道越界，由 `specrune doctor` 记 `errors`（退出码 1）；`doctor --fix`
只报不删，`archive/` 仍豁免。

## DSH 宿主接入 {#dsh-host-integration}

### 范围与资产 {#dsh-scope-assets}

DSH 集成由独立 npm 包 `specrune-dsh-host` 安装：先 `npm i -g specrune-dsh-host`，再
`specrune-dsh install` 把 Cordis 宿主桥与 `specrune-{implement,check,research}.md` 三份代理定义装到
**机器级中立目录** `~/.dsh/specrune/`（DSH 是唯一「宿主从机器级 profile 读
配置」的平台，项目内副本没有功能，指针跟项目走会在删项目后悬空）；技能只落
共享根 `.agents/skills/`，项目内**不写** `.dsh/`。宿主侧接线是**组合包登记**：把
`specrune-dsh-host` 追加进 `~/.dsh/profiles/<DSH_PROFILE 或 desktop>/package.json`
的 `dsh.profile.bundles`，5 条插件行住在包自带的 `cordis.patch.yml`（manifest 的
`dsh.bundle.patch` 指向它），安装器不再往 profile 的 patch 写条目（include 间接包含
在真实桌面宿主静默失效，已否决留档）。profile 的 `cordis.patch.yml` 里标记包围的
受管块只剩**迁移职责**：旧装配在重装时自动迁移——先摘旧块、再登记组合包
（反序会让同 id 在组合包层与 profile 层各插一次），不再需要手工删除。
CLI 已不再识别 `init --dsh`，也不再提供平台 legacy 检测。

### 会话与注入 {#dsh-session-injection}

- 身份：assemble 上下文的 `agent.session.id` 为权威（`dsh_<id>` 键）；宿主
  原生把 `DSH_SESSION_ID` 导出给 bash 工具——**不需要 OpenCode 的 shell
  ticket 机制**。
- 注入走同一 `hook-serve` stdio 桥（第三宿主）。稳定段注册同步占位
  `systemPrompt.section`、由 `system-prompt/assemble` waterfall **按名覆写**
  text；易变段注册 `systemPrompt.context`——DSH 的 context 快照本就逐轮整体
  替换，**无需 OpenCode 侧「messages 无条件投递」的论证**。
- **事件顺序契约**：`inbox.claim → systemPrompt.assemble → agent/pre-step`
  （dsh-agent-loop:905-917）。workflow.state 的 prompt 暂存必须挂
  `agent/inbox/claimed`（claim 时、assemble 前逐条 emit）；挂 pre-step 则每轮
  第一步拿到上一轮的 prompt，skip_keyword 两方向皆错（2026-10-15 P1 实录）。
- **子代理闸门（第三形态）**：`session.header.origin === "subagent" ||
  delegationDepth > 0`（childSessionMeta 写入；模型切换分叉的延续会话无
  origin 字段、delegationDepth 为 0，不受误伤）→ workflow.state 带
  `role:"subagent"` → Go 渲染 delegated（同 req:injection-runtime#workflow-state-decision
  语义）。三形态对照：pi=子会话注入整体关闭；OpenCode=parentID 判定 +
  role 传参；DSH=header 双判据 + role 传参，稳定段与易变段照注。

### 派发契约 {#dsh-dispatch-contract}

- **provider.start 是工具路径的必选方法**（`dsh-subagent/lib/index.js` 的 `provider.start`
  直调；只实现 prepareContinuable 的是 continuable 路径，工具派发得到
  `TypeError`）。start 编译种子后委托官方 `startInProcessRun(request,
  {seed})`——裸包名 import 从项目目录不可达，按 Electron 约定
  （`process.resourcesPath`，env `SPECRUNE_DSH_APP` 可覆盖）定位 app 后文件
  URL import。
- 种子事件三约束（`assertSessionEventEnvelope` / `SurfaceManager`）：
  `time` 必须是 epoch-毫秒**数字**；`user/message` 的 `data` 就是消息本身
  （不包 message 层）且必须带 `surfaceOp:"append"`；`session/end-seed`
  不得带 surfaceOp。
- **`/` 菜单命令**按 `skillPaths()` 的顺序读正文：先项目 `.agents/skills/<name>/SKILL.md`，
  再全局 `~/.agents/skills/<name>/SKILL.md`（项目优先；DSH 只支持 global scope，
  `specrune init` 出来的项目没有 `.agents/`，故全局档不可省）。`/name` 手势与
  skill 工具自动触发由宿主注册表解析，不读插件目录。DSH 的 dsh-commands 返回值只进
  UI 事件（设计上不产生模型消息），不要试图用命令返回值驱动模型。
- 前端技能 frontmatter 的未加引号 `: ` 会被宿主极简 YAML 解析静默丢弃
  （无日志无报错）——description 避免 `: ` 或整体加引号；安装物校验属
  req 任务 `10-16-doctor-installed-artifacts`。
- **uninstall 冒烟必须沙箱 HOME**（2026-10-16 事故留档）：卸载会取消组合包登记、
  摘遗留受管块并清中立目录——真 HOME 下手肉冒烟会把在用集成静默拆掉
  （运行中的宿主不重启无感，下次重启插件消失）。隔离测试用
  `t.Setenv("HOME", tmp)` 是对的；**测试外的人工冒烟同样必须 `HOME=$tmp`
  前缀**，跑完核对真 profile 的 `dsh.profile.bundles` 仍含 `specrune-dsh-host`
  （failure-mode §4c：「测试过了」是弱验证，真产出被改了才是事实）。

## check 子代理的 review 轮次与账本边界 {#check-review-round-boundary}

check 子代理只做**一轮** fresh 复审，循环由主会话驱动；账本格式、状态机、green 条件与
3 轮预算见 req:task-workflow#phase2-review-loop。

- 先逐条验证 `open` / `fixed` 旧 finding，再找新问题；同一问题沿用原 id，旧 finding
  由 fresh check 关闭。
- 新 finding 写入 `review.md`；角色不能写时（如 Codex 默认只报告）返回主会话落账。
- 只修 mechanical/local 并标 `fixed`（待验证）；设计/判断 finding 交主会话 fix 轮。
- 改过代码/规范/任务工件的一轮不能判绿（写 `review.md` 不算），确认修好的标
  `verified`，修不完整的标 `reopened`。
- 只报 `Candidate: green|red`：不写最终 `Verdict`、不宣布任务 green/finished、
  不运行 `specrune task finish`；主会话确认候选并负责收尾。

五宿主模板与安装副本都必须带这段边界；`specrune-review` 技能是账本格式与 green 判定的权威。
