# Codex 宿主接入

## 范围与资产 {#codex-scope-assets}

Codex 适配由独立 npm 包 `plugins/codex` 安装：经 `npx specrune-codex install`（或先 `npm i -g specrune-codex` 再在项目里
执行 `specrune-codex install`），它写项目级 `.codex/hooks.json`、
`.codex/agents/specrune-{implement,check,research}.toml` 与
`.codex/specrune/bin/specrune[.exe]`（依赖里的平台二进制；解析不到时不复制该文件，
hook 回退 PATH）。想把安装器常驻时才用 `npm i -g specrune-codex`。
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

## 可选的原生插件 {#codex-native-plugin}

`specrune-codex plugin install|status|uninstall` 只管理当前用户本地市场的
`specrune@specrune-local`。用已安装的共享 CLI 绝对路径和包内同一份
`hooks.json` 生成三个事件，保留原 matcher 和超时。插件不分发技能、子代理或二进制，
不初始化项目。用户从 Codex 审阅并信任插件 Hooks，安装器不写信任记录。

通过 Codex CLI 注册或移除。市场源位于 `$CODEX_HOME/specrune-marketplace`，
未设置时使用 `~/.codex` 为用户根。安装、卸载支持 `--dry-run`，状态支持
`--json`，查询与预览不写配置。安装前检查当前项目及用户的同名事件和其他来源的
SpecRune 插件。项目宿主安装也拒绝和已登记的原生插件并存。检查范围不包括其他项目。
重复安装不叠加，插件停用或受管文件缺失时可显式重装。检测到目录归属不明或文件被改写时
停止覆盖。注册失败应回退本次写入，遇到并发编辑保留现场并指出需要核对的文件。

## 安装静态预检 {#codex-install-preflight}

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

## 会话与注入 {#codex-session-injection}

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
子代理无成功上下文时的模型可见诊断见 req:codex-host#codex-subagent-failure-context。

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

## 子代理失败诊断 {#codex-subagent-failure-context}

自有 `SubagentStart` 已识别但上下文编译失败或等待超时、没有成功内容时，
保留 `systemMessage`，并通过 `hookSpecificOutput.additionalContext` 交付
`Context status: unavailable`、同一具体错误以及向父代理索取明确任务路径的恢复指引。
不得只依赖宿主 UI 警告让模型得知失败；不得伪造 compiled 状态、交付标记、任务路径或父会话身份。
子代理不得自行绑定或猜测父任务。已有独立成功内容时原样保留，不以失败摘要覆盖。
缺身份、无关角色、无效事件继续按静默降级契约处理；失败输出仍为正常 JSON、退出码 0。

## 无任务交付标识 {#codex-empty-task-label}

编译结果无有效任务时，research 的 Active task 为 `(none; research overview only)`；
implement/check 为 `(none; required task unavailable)`，不得将这两种角色描述成 research 概览。
失效任务指针产生的编译器警告、included/truncated/dropped 状态照常交付；交付标记不代表任务资料完整。

## 输入、执行与输出等待边界 {#codex-input-execution-output}

stdin 解码最多 1 MiB、等待 500ms；收到完整 JSON 对象即可继续，不要求 EOF。
无效输入安静返回，超时输出诊断。状态调用等待 200ms；编译采用独立 20s
容错上限（与 Pi 编译调用上限一致，不是延迟目标），不套用逐轮桥默认预算。
模板宿主超时：启动/逐轮 3s，子代理 30s；真实 stdout 写出设置 1s deadline。
这些值保留宿主兜底余量，不能保证异常文件系统中的入口定位也按时返回。

等待超时丢弃迟到结果，工作线程不写 App 输出流。业务函数仍无协作式取消，
已发生的快照写入不回滚；正式 CLI 退出结束剩余 Go 工作，外部子进程清理不作保证。
不能将本接口当成长寿命进程的可取消调用服务。Pi/OpenCode 仍为按次启动的
帧协议桥；Codex 为宿主直接启动的单事件命令，不引入常驻进程。

## research 派发任务一致性 {#codex-dispatch-consistency}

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
身份，不接受其它平台 context-key。身份优先级沿 req:codex-host#codex-session-injection。

协调技能必须在严格派发成功后才启动 research，并将确认的预期任务路径交给子代理；
派发到启动核对期间不切换父任务。子代理先恢复完整 Hook 输出，再比较 Hook Active
task 与预期任务的真实目录。有预期却无可核实 Hook 任务、任务不一致或上下文不可用
时停止任务相关读写并报告，不以父显式路径覆盖另一 Hook 任务，不借父 context-key
或自动绑定。未携带严格派发预期的普通缺上下文恢复及无任务独立 overview 仍遵循
既有契约。启动核对是角色协议；本机制不承诺宿主强制阻止任意绕过派发的 agent。

本修复不新增 context compile --dispatch、pending 队列、精确底单优先集锁定或
旧快照重放；同任务不同主题的最新优先集选择不由任务一致性检查解决。

## 子代理交付与恢复 {#codex-delivery-recovery}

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
只报不删，`archive/` 仍豁免。任务根 `research-<slug>.md` 为历史兼容，不是新产物形态
（面板可读、新任务不用）。
