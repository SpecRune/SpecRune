# 子代理

## 子代理派发归宿主工具 {#subagent-host-dispatch}

### 背景与裁决 {#host-dispatch-background}

pi 内核没有内建 subagent（v1.6.0 仍然只有官方示例扩展 `examples/extensions/subagent`，见
req:subagents#codex-host-integration 的对照），能力全在第三方扩展里。宿主面上同时存在两类
模型工具，语义还不一样：

- pi-subagents 家族（GG `@gotgenes/pi-subagents` 2,757 周下载、NB `pi-subagents` 185,674、
  Lite `pi-subagents-lite` 545，2026-09-22~28 api.npmjs.org）：模型工具名 `subagent`（Lite 是
  `Agent`），角色来源是 `.pi/agents/<type>.md`，文件名即角色名。
- billion-context 的 `acp_delegate` / `acp_delegate_wait` / `acp_delegate_cancel`：pi 里没有
  `/acp` 这个命令，那是 bili 自己的；它的角色是写死的固定集合，不读 `.pi/agents`。

v0.1.1~v0.11.x 的运输层自己带 GG 与 NB 双适配器（约九百行裸接缝字面量 + 事件订阅 + 轮询兜底
编排），代价三条：任一家改接缝即断；与宿主的 delegate 工具互斥（bili 见到 `pi-subagents`
安装即自行 stand-down，两套派发并存时两段 prompt 互相打架）；而派发本来只是模型的一次普通
工具调用，扩展却在替它做。

裁决：**SpecRune 不注册任何模型工具，也不自带运输层**——派发交给宿主提供的模型工具，扩展
只负责「识别本会话有没有、叫什么，把角色语义与纪律写进 prompt」（本节），角色定义与技能由
agent 定义承载（req:injection-chain#subagent-skill-loading）。

明确接受的代价：curated context 不再由扩展编译后交给子代理，改由子代理自己跑
`specrune context compile` 编译（req:subagents#host-dispatch-agent-definition）。快照、字段、落盘位置
都不变，变的是记录者；换来零接缝耦合与与宿主工具共存。

### 识别与降级 {#host-dispatch-detection}

每次 `before_agent_start` 现探 `pi.getActiveTools()`，按固定顺序取第一个命中的名字（不缓存：
工具集随会话与安装变化，一次取活跃列表的代价远小于缓存错判）。`session_start` 也探一次，
只为给出会话开场提示（此时工具可能还没注册完，所以那次结论只用于提示文案、不用于注入）。
列表元素可能是字符串也可能是 `{name}` 对象，两种情况都归一成名字再比；只认字符串会把
「有工具」读成「没工具」。

| 顺序 | 工具名 | 角色来源 | 传给它的角色实参 |
| --- | --- | --- | --- |
| 1 | `acp_delegate` | 宿主自己的固定角色（reviewer / worker / researcher / planner / oracle） | 宿主角色 + 任务前缀「先读 `.pi/agents/specrune-<role>.md` 并按它执行」 |
| 2 | `subagent` | `.pi/agents/<type>.md` | `specrune-implement` / `specrune-check` / `specrune-research` |
| 3 | `Agent` | `.pi/agents/<type>.md` | 同上 |

只看工具名，不看内部接缝：工具在不在由宿主决定，SpecRune 不 import 宿主模块、不读任何服务
符号（GG 的 `Symbol.for` 服务会在任一 in-process 子会话关停时被撤销且无再发布路径，这类进程
内状态本来就不该进契约）。

枚举理由（实证，二者不可用一句话抹平）：`acp_delegate` 的参数声明是
`agent: "Role of the delegate. One of: reviewer, worker, researcher, planner, oracle"`，其
`AGENTS` 是写死的对象、`AGENT_NAMES = Object.keys(AGENTS)`，传 `specrune-implement` 会被拒，
而且它不读 `.pi/agents`（它的 `pi.subagents.agents` 配置只给 per-role 的 `{model,
thinkingLevel}` 默认值）；pi-subagents 家族相反，`<type>` 就是 `.pi/agents/<type>.md` 的
文件名。→ 派发指引按探测结果给两套措辞，不做「一家之言」的折中。

探测不到任何一家时明说「本会话没有派发工具，implement / check / research 就地做并在报告里
说明」，并禁止声称派发过子代理——幻觉一个不存在的工具比不派发更坏。

### 派发指引的载体 {#host-dispatch-brief}

载体是 prompt 稳定段，独立 `options.sections` 键 `specrune-dispatch`（与 `specrune-context`
并列而不合并：派发纪律与仓库上下文各自成段、互不连坐，派发段每轮重算、不缓存；宿主无 sections
时并入整段 systemPrompt——但拿不到宿主原 prompt 时只投消息，不做整体替换，否则会清掉宿主的
指令）。**无论桥是否可用都必须注入**——派发指引不依赖 SpecRune 二进制在场，它失效时
子代理仍会自己去编译上下文（并如实报缺口）。

内容（语义以 req:injection-chain#subagent-dispatch 为准，措辞可随载体不同）：角色映射与任务
前缀；research 三条触发线；拆大调查、可并行；Research 派发前落 dispatch slip
（`specrune dispatch <slug>`，无绑定任务时改用 `--task <ref>`；报告的证据卡要回指它）；传任务
号、不贴文件内容（子代理自己读）；点名主会话技能；宿主回报失败或超时时读产物、如实转述，
未完成的检查不得说成通过。`acp_delegate` 分支的任务前缀要同时给出两处角色定义路径（项目安装
`.pi/agents/`、全局安装 `~/.pi/agent/agents/`），只写前者在 `-g` 安装下会指向空文件。

### agent 定义契约 {#host-dispatch-agent-definition}

`.pi/agents/specrune-{implement,check,research}.md` 与 `~/.pi/agent/agents/*.md` 仍是角色定义的
唯一载体（同名优先级：项目 > 用户 > 内置），文件名即类型名。frontmatter 收敛为三家交集字段
的**扁平标量**：`name / description / tools / model / thinking / max_turns`——GG 的解析器是真
YAML、Lite 是朴素解析器，交集字段必须保持扁平（禁用 `|`、`>` 块标量）；正文即 system prompt。

正文必须自带「先编译自己的上下文」这一步（扩展不再代劳）：

```
specrune context compile --role <implement|check|research> --task <ref> --json
```

单行 JSON 的 `context` 字段即 curated context，`snapshotId` 记下「交给了你什么」；命令失败、
CLI 缺失或 `context` 为空时先报缺口，不要靠猜补上下文。research 无 task 时走规范目录树
概览（req:injection-chain#injection-snapshot 的快照契约不变）。

### 守护机制 {#host-dispatch-guard}

- `TestPiExtensionHasNoSubagentTransport`（`core/internal/cli/pi_extension_bridge_test.go`）
  反向钉住删除：源码出现 `registerTool`、`specrune_subagent`、`@gotgenes/pi-subagents`、
  `pi-subagents-lite`、`SUBAGENTS_SERVICE_KEY`、`Symbol.for`、事件前缀 `subagents:` /
  `subagent:async-`、`pi install npm:pi-subagents`、`interface SubagentTransport` 任一即红
  ——接缝字面量回来，必是运输层被搬回来了。前缀整体禁而不是只钉几个事件名：GG 用
  `subagents:started/completed/failed`、NB 用 `subagents:rpc:v1:*`，只钉后者会留出「换个事件名
  搬回来」的口子。
- 同一测试正向钉住识别层与指引内容：`DELEGATE_TOOL_HINTS`、`detectDelegateTool`、
  `DISPATCH_SECTION`、`options.sections[DISPATCH_SECTION] = dispatch;`、无工具时的明说文案；
  两套角色实参（`agent: "worker"` / `"reviewer"` / `"researcher"` 与直接传角色名的分支）、
  三条 `--role implement|check|research` 编译指示、无 sections 时的 `systemPrompt:` 退化分支。
  只删不添等于把派发指引一起删掉，主会话会退回「自己干」或者幻觉出一个工具。
- agent 定义交集与安装副本：frontmatter 字段 ∈ 交集集合、无块标量写法
  （`TestPiAgentDefinitionsIntersectionFrontmatter`）；`.pi/agents`、`.pi/extensions`、`.agents/skills`
  的安装副本必须与源字节一致（`TestAgentInstallCopiesMatchPluginSources`、
  `TestSkillCopiesMatchClaudePlugin`）。
- `plugins/pi/test/package.test.mjs` 在包层只钉包内形状：不得出现 `registerTool`、必须出现
  `DELEGATE_TOOL_HINTS`。反向清单的权威只有 Go 守卫一份，包层不重复枚举，免得两份清单各自漂移。

### 非目标 {#host-dispatch-non-goals}

- 不做内建兜底运输：官方示例的子进程模式不引进来（v0.1.1 否决过的自研 spawn 链路不复活，
  req:scope#confirmed-decisions）；进程内 `createAgentSession` 依赖
  `@earendil-works/pi-coding-agent` 的模块解析，而项目扩展旁没有 node_modules，风险更高。
- 不接管宿主的超时、取消、并发与失败标注：`acp_delegate` 有 `acp_delegate_wait` /
  `acp_delegate_cancel` 与 `syncTimeoutMinutes` / `asyncTimeoutMinutes` / `maxConcurrent`，
  pi-subagents 有自己的轮次与账本。扩展不再把 `details.state !== "completed"` 映射成
  `isError`（随工具删除）——失败语义归宿主工具自己的结果承载。
- 不依赖 bili 的 stand-down 判据（它只认 `.pi/extensions/<dir>/package.json` 里
  `name === "pi-subagents"` 与 `npm/node_modules/pi-subagents`，SpecRune 目录两者都不命中），
  也不依赖任何一家的服务符号或 RPC 信封。
- 不动 Go core、hook-serve 桥、OpenCode 插件、ChildSessionGate 判据、ContextCompiler 契约、
  `specrune context compile` CLI 契约（req:architecture#injection-bridge-process-shape 的逐轮
  路径与预算表不受影响）。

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
