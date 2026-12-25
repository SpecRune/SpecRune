# Codex 宿主接入

## 范围与资产 {#codex-scope-assets}

由独立 npm 包 `specrune-codex` 的 install、status、uninstall 管理两个范围，遵循共享安装器的范围选择与冲突保护。

- 首次运行 `specrune-codex` 或 `specrune-codex install` 默认使用用户级原生插件。`-g` / `--scope global` 显式指定用户级。全局宿主根依次取显式 `--dir`、绝对路径 `CODEX_HOME`、`~/.codex`。清单位于宿主根下的 `specrune-install.json`。
- `--scope project` 安装项目宿主。全新安装未指定范围但给出 `--dir`、`--developer` 或追踪参数时仍按项目处理，`--dir` 指项目根。宿主根为项目下的 `.codex/`，清单位于 `.specrune/.state/plugins/codex.json`。
- `--hooks plugin` 仅支持 global。`-g --hooks file` 和项目安装按条目合并宿主根的 `hooks.json`。每次安装只选择一个来源。两种范围都在宿主根安装 `agents/specrune-{implement,check,research}.toml`，技能随安装范围落到项目或用户的 `.agents/skills/`。
- 自动选择范围时安装优先沿用项目，其次全局。重装、查询和卸载按清单的 `hookMode` 选择 `plugin` 或 `file`，缺少该字段的旧清单按 `file` 处理。切换来源前须先卸载。显式全局安装不初始化项目，无参数重装全局插件也不初始化项目。自动沿用全局文件模式时保留原有项目初始化行为。
- `status --json` 返回 `hookMode` 和 `hooks.hook`，插件模式还报告 `hooks.incomplete`。这些字段只描述安装与配置，不推断宿主信任。
- 全局清单以 `host: codex`、协议版本与受管子代理路径、哈希确认归属。不得跨宿主认领清单，也不得通过目录链接跨范围清理同一组资产。合并或擦除 Hook 不得放宽已有文件权限。
- 自动选取范围只看清单是否存在，选定后再校验。两处都有清单时，即使一侧清单损坏或配置是链接，未指定范围的查询和卸载也必须停止并提示选择范围，不能改动文件和技能。

CLI 已不再识别 `init --codex` / `--platform codex`；旧 CLI 写下的 `specrune_*.toml`
需用户按 `plugins/codex/README.md` 的手工删除指引清理（CLI 不再提供平台 legacy 检测）。
Codex 子代理继承当前模型与权限，不在模板里锁定模型或放宽沙箱。

两种模式共用包内 `hooks.json` 会话模板，模板只注册 `SessionStart`、`UserPromptSubmit`、`SubagentStart`，调用同一
`specrune codex-hook` 原生事件适配入口。它直接调用共享 Go 业务，不经
Pi/OpenCode 的 `HookBridge → hook-serve` 帧协议，不另起业务子进程。Hook 命令写成
`"<全局 CLI>" codex-hook`（带引号，路径含空格仍可执行）；
文件模式保留裸 `specrune codex-hook` 的兼容路径，原生插件必须使用共享 CLI 绝对路径。安装结果须
明确提示用户在 Codex `/hooks` 审阅并信任对应范围的 Hook。Codex 的信任门禁由宿主
执行，SpecRune 不代替用户修改信任状态。已有的 `hooks.json` 只增补自有 Hook，
更新只替换自有 Hook、保留用户 Hook；卸载按命令粒度只擦除裸命令和自有 CLI 命令。
仅项目级兼容旧 `.codex/specrune/bin/` 命令。卸载只清理旧版二进制及空目录，不递归删除、不跟随链接，保留嵌套用户配置。保留
同组用户 Hook 及其组属性；更新将自有命令移至当前模板组，避免重复注册。已有自有 Hook 即使安装时无需改写，也须记入清单；无法解析且未装入
自有 Hook 的用户配置不认领，也不得通过 update 的哈希修复间接认领。安装幂等性按事件和模板 matcher 判定；缺少预期 matcher 时迁移自有命令，保留同组用户命令及属性，避免重复触发。
已有 agent 文件跳过写入时，仅对已有清单记录或内容与当前模板一致的文件恢复登记；同名用户文件不认领。
`codex-hook help/-h/--help` 在读取 stdin 前输出帮助并退出 0，其余非空参数仍属用法错误。
两种范围的文件均只按模板清单认领；
`update`、`uninstall`、`ablate/restore` 不得误管 `.codex/` 下其它用户文件。

## 原生 Hooks 插件 {#codex-native-plugin}

全局宿主默认通过 Codex CLI 注册和移除 `specrune@specrune-local`。市场源位于
`<Codex 根>/specrune-marketplace`，三个事件保留模板的 matcher 和超时，不向宿主根
`hooks.json` 写入相同命令。共享技能与子代理仍由宿主安装器管理。Codex 专属的 Goal 技能由原生插件随包提供。
插件的浅色、深色图标和标志共用 `assets/specrune.svg`，与 DSH 组合包的图标一致。
图标纳入市场源和缓存校验。旧版无图标的受管安装可重装升级或直接卸载。
独立的 `specrune-codex plugin install|status|uninstall` 只管理此插件，
不初始化项目，也不操作共享技能或子代理。安装器不得替用户信任 Hooks。

安装、卸载支持 `--dry-run`，状态支持 `--json`。查询与预览不写配置。
安装前检查用户和可见项目配置中的其他 SpecRune 插件、内联 Hooks 与 `hooks.json` 命令。
以目标项目目录或实际调用目录为起点检查到 Git 根，避免嵌套的 `.specrune/` 遮住父层配置。
文件模式同样拒绝与已登记的原生插件并存。即使指定 `--force`，也须在初始化项目或
改写宿主资产之前阻止重复注入。检查范围不包括其他项目。
重复安装不叠加，插件停用或受管文件缺失时可显式重装。检测到目录归属不明或文件被改写时
停止覆盖。先执行插件操作，再改子代理和技能，防止插件操作失败留下部分变更。
注册失败应回退本次写入，遇到并发编辑保留现场并指出需要核对的文件。

支持的 macOS、Linux 平台通过原生插件或项目安装器提供 `specrune-goal`。会话模板仍只有三个事件。
Goal 另加 Bash 的 `PreToolUse`，运行随包的 Go 程序。用户级文件兼容模式及不支持的平台保留原宿主能力。
原生插件使用带命名空间的技能名，按受管清单验证技能、可执行文件与缓存；旧版三事件插件可直接升级。
项目安装在改动共享资产前检查已有组件、用户修改和待恢复的任务。导出本地市场目录不等同于注册插件。

首次绑定还没有回执，单独扫描文件不能证明工作树空闲。支持 Goal 的平台在项目和可见全局插件
变更期间须与运行时互斥，从回执和资产检查持续到写入或回滚结束。锁不可用时停止，不能靠
重复检查放行。自动沿用全局安装时，显式项目目录不能遮住调用目录里的活动任务。
这两处不可见的仓库仍需用户另行确认。
混合所有权的 `hooks.json` 若含解码后重名的键，安装和卸载须保留原文并失败。
独立 `goal install` 没有迁移会话 Hook 的职责，只允许与项目清单及模板一致的会话命令共存。
回归见 `plugins/codex/test/goal/test_isolation.py` 和 `plugins/codex/test/goal-install.test.mjs`
（来源 12-25-codex-goal-install-review）。

Goal 与 Persistent 都需要本轮明确授权。检查同一会话、任务和工作树，分别核对实施、收尾、提交及归档权限。
先复核验收和评审证据，归档后核对实际提交。中断或撤权时保留现场。Bash 前置检查只覆盖宿主交给它的命令，
不承担通用系统隔离。使用本机可执行的插件无需安装 Python 或 Go。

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
CLI/模板测试不能代替该验收。子代理模板不要求全局 `config.toml`，不强制代理深度、模型及权限。

research 的仓库可见面收敛为任务 `research/` 下的**平铺报告 `.md`**（每个主题一个
`<slug>.md`）：不建子目录（如 `_refs/`）、不把引用到的源码复制进任务目录，参考一律用
证据卡 `sources[].path`（`file:line`）+ `revision` 溯源。`research/` 下的子目录或非
`.md` 条目属车道越界，由 `specrune doctor` 记 `errors`（退出码 1）；`doctor --fix`
只报不删，`archive/` 仍豁免。仅为兼容旧任务而保留任务根的 `research-<slug>.md`。
