# 子代理

## 子代理派发归宿主工具 {#subagent-host-dispatch}

### 背景与裁决 {#host-dispatch-background}

宿主面上同时存在两类语义不同的派发模型工具（固定角色集、不读项目 agent 定义的一家；以及以 agent 定义文件名作角色名的一家）。旧版扩展自带双适配器运输层，代价三条：任一家改接缝即断；与宿主自带 delegate 工具互斥（两套派发并存时两段提示互相打架）；而派发本来只是模型的一次普通工具调用，扩展却在替它做。

裁决：**SpecRune 不注册任何模型工具，也不自带运输层**——派发交给宿主提供的模型工具，扩展只负责识别本会话有没有、叫什么，把角色语义与纪律写进 prompt；角色定义与技能由 agent 定义承载（req:subagent-dispatch#subagent-skill-loading）。明确代价：curated context 改由子代理自己跑 `specrune context compile` 编译（req:subagents#host-dispatch-agent-definition），快照、字段、落盘位置不变，变的是记录者。

验证：go test ./internal/cli（`TestPiExtensionHasNoSubagentTransport`）。

### 识别与降级 {#host-dispatch-detection}

每次 `before_agent_start` 现探宿主活跃工具列表，按固定顺序（`acp_delegate` → `subagent` → `Agent`）取第一个命中的名字，不缓存（工具集随会话与安装变化，取活跃列表的代价远小于缓存错判）；`session_start` 的探测只用于开场提示文案，不用于注入。列表元素可能是字符串或 `{name}` 对象，两种都归一成名字再比（只认字符串会把「有工具」读成「没工具」）。

角色实参两种形态（实证不可一句话抹平）：固定角色集一家的参数只接受宿主自己的角色名且不读项目 agent 定义，传法为宿主角色 + 任务前缀「先读项目/全局 agent 定义并按它执行」；以 agent 定义文件名作角色名的一家直接传 `specrune-implement` / `specrune-check` / `specrune-research`。只看工具名不看内部接缝（不 import 宿主模块、不读服务符号——进程内状态本来就不该进契约）。

探测不到任何一家时明说「本会话没有派发工具，implement / check / research 就地做并在报告里说明」，并禁止声称派发过子代理——幻觉一个不存在的工具比不派发更坏。

验证：go test ./internal/cli（识别层与两套角色实参文本断言）。

### 派发指引的载体 {#host-dispatch-brief}

载体是 prompt 稳定段独立 sections 键 `specrune-dispatch`（与上下文段并列不合并：派发纪律与仓库上下文各自成段、互不连坐；宿主无 sections 时并入整段 system prompt——但拿不到宿主原 prompt 时只投消息不做整体替换，否则会清掉宿主指令）。**无论桥是否可用都必须注入**——派发指引不依赖二进制在场，它失效时子代理仍会自己去编译上下文并如实报缺口。

内容（语义以 req:subagent-dispatch#subagent-dispatch 为准，措辞可随载体不同）：角色映射与任务前缀；research 触发线；拆大调查、可并行；大改动且宿主支持并发时可用 fan-out 只读 check（两个 lens 并发，不能并发或小改动/inline 则单 check），同任务多 implement 与可写多 check 仍禁止；research 派发前落 dispatch slip（无绑定任务时用 `--task <ref>`，报告证据卡回指它）；传任务号不贴文件内容；点名主会话技能；宿主回报失败或超时时读产物、如实转述，未完成的检查不得说成通过。固定角色集的角色定义前缀要同时给出项目安装与全局安装两处路径（只写前者在全局安装下指向空文件）。

验证：go test ./internal/cli（指引正文与 sections 键文本断言）。

### agent 定义契约 {#host-dispatch-agent-definition}

项目与全局 agent 定义仍是角色定义的唯一载体（同名优先级：项目 > 用户 > 内置），文件名即类型名。frontmatter 收敛为两家解析器交集字段的扁平标量（`name` / `description` / `tools` / `model` / `thinking` / `max_turns`，禁用块标量）；正文即 system prompt，必须自带「先编译自己的上下文」这一步：`specrune context compile --role <implement|check|research> --task <ref> --json`，单行 JSON 的 `context` 字段即 curated context、`snapshotId` 记下交了什么；命令失败、CLI 缺失或 `context` 为空时先报缺口、不要靠猜补上下文。research 无任务时走规范目录树概览（req:injection-chain#injection-snapshot 的快照契约不变）。

验证：go test ./internal/cli ./internal/specrune（`TestPiAgentDefinitionsIntersectionFrontmatter`、`TestAgentInstallCopiesMatchPluginSources`、`TestSkillCopiesMatchEmbeddedSourceEverywhere`）。

### 守护机制 {#host-dispatch-guard}

- `TestPiExtensionHasNoSubagentTransport` 反向钉住删除：源码出现注册工具、旧运输层包名、服务符号、事件前缀、安装提示、运输接口字面量任一即红——接缝字面量回来必是运输层被搬回来了；事件前缀整体禁而不是只钉几个事件名（换个事件名搬回来也算）。
- 同一测试正向钉住识别层与指引内容：探测表与函数、sections 键、无工具时的明说文案、两套角色实参分支、三条角色编译指示、无 sections 时的退化分支（只删不添等于把派发指引一起删掉，主会话会退回自己干或幻觉工具）。
- agent 定义交集与安装副本：frontmatter 字段 ∈ 交集且无块标量；项目 agent/扩展/技能安装副本必须与源字节一致。
- `plugins/pi/test/package.test.mjs` 在包层只钉包内形状（不得出现注册工具、必须出现探测表常量）；反向清单权威只有 Go 守卫一份，包层不重复枚举。

验证：go test ./internal/cli（`TestPiExtensionHasNoSubagentTransport`）；node --test plugins/pi/test/package.test.mjs。

### 非目标 {#host-dispatch-non-goals}

不做内建兜底运输（不复活自研 spawn 链路，进程内子会话方案依赖模块解析风险更高）；不接管宿主的超时、取消、并发与失败标注（失败语义归宿主工具结果承载）；不依赖任何一家的服务符号或 RPC 信封；不动 Go core、hook-serve 桥、OpenCode 插件、子会话闸门判据、上下文编译契约与编译 CLI 契约。

验证：人工审阅（边界声明，不可机械判定）。

## 子代理主动加载角色技能 {#subagent-skill-loading}

implement / check 子代理在行动前加载各自角色技能；完整契约、主会话点名技能的交接与守护见 req:subagent-dispatch#subagent-skill-loading。

验证：go test ./internal/specrune（`TestSubagentDispatchInjectsRoleSkill`）。

---

## DSH 宿主接入 {#dsh-host-integration}

### 范围与资产 {#dsh-scope-assets}

DSH 集成是标准组合包：经插件管理器装进 profile 的 node_modules，只挂载宿主桥与 implement / check / research 委派工具（任务管理由独立 App 提供）。包 manifest 的 `engines.dsh` 声明插件支持的 DSH 版本范围（当前 `^0.4.0-rc.1`），插件管理器据此在安装与激活时判定兼容性。角色定义与技能随包发布，技能由宿主注册（bundled 来源）。升级保留历史状态目录；旧自定义安装器的副本首次激活时隔离到带时间戳的备份目录。共享技能只落共享根，项目内不写平台目录。CLI 不再识别平台专属 init 旗标，也不提供平台 legacy 检测。

验证：node --test plugins/dsh/test/package.test.mjs。

### 会话与注入 {#dsh-session-injection}

- 身份：宿主上下文的 `agent.session.id` 为权威（带 `dsh_` 前缀的键）；宿主原生把会话 id 导出给 bash 工具，**不需要 shell 票据机制**。
- 注入走同一 `hook-serve` stdio 桥（第三宿主）：稳定段注册同步占位、由 system-prompt 组装 waterfall 按名覆写；易变段注册 context 快照——本就逐轮整体替换，无需「messages 无条件投递」类论证。
- **事件顺序契约**：`inbox.claim → systemPrompt.assemble → agent/pre-step`。workflow.state 的 prompt 暂存必须挂 claim 事件（在 assemble 前逐条 emit）；挂 pre-step 会每轮第一步拿到上一轮的 prompt，skip_keyword 两方向皆错。
- **子代理闸门（第三形态）**：`origin === "subagent" || delegationDepth > 0`（模型切换分叉的延续会话无 origin 且深度为 0，不受误伤）→ workflow.state 带 `role:"subagent"` → Go 渲染 delegated（同 req:injection-runtime#workflow-state-decision）。三形态对照：pi 子会话注入整体关闭；OpenCode parentID 判定 + role 传参；DSH header 双判据 + role 传参，两段照注。

验证：node --test plugins/dsh/test/volatile-context.test.mjs plugins/dsh/test/hook-bridge.test.mjs。

### 派发契约 {#dsh-dispatch-contract}

- provider 是本地 continuable provider（声明 agentOptions / depthLimit 能力、agentPreset 为 false，`inheritsParentContext: false`，不实现 start——manager 自己建子代理）；DSH 0.4 的 provider 能力只有 agentOptions / agentPreset / depthLimit，旧的 start / prepare / compileSeed / toolFilter / persona 已删。
- 角色正文用 subagent/start 事件注入：按事件的 provider 取包内角色定义正文（前置角色技能指示），在该子代理的 system prompt 段落注册；不配 agentPreset（persona-only 会丢文件/shell 工具），由父组合继承。
- `/` 菜单命令按 skillPaths 顺序读正文：先项目技能根，再全局技能根（项目优先；DSH 只支持 global scope，且 init 出来的项目没有项目技能根，故全局档不可省）。`/name` 手势与技能工具自动触发由宿主注册表解析，不读插件目录；命令返回值只进 UI 事件，不产生模型消息。
- 前端技能 frontmatter 的未加引号 `: ` 会被宿主极简 YAML 解析静默丢弃——description 避免 `: ` 或整体加引号。
- **uninstall 冒烟必须沙箱 HOME**：卸载会取消组合包登记、摘遗留受管块并清中立目录——真 HOME 下手肉冒烟会把在用集成静默拆掉（运行中的宿主不重启无感，下次重启插件消失）。隔离测试与测试外的人工冒烟都必须把 HOME 指到临时目录，跑完核对真 profile 仍含该组合包。

验证：node --test plugins/dsh/test/*.mjs（含 goal-host-contract）。

## check 子代理的 review 轮次与账本边界 {#check-review-round-boundary}

check 子代理只做**一轮** fresh 复审，循环由主会话驱动并自动跑到底（不再把账本交给用户）；账本格式、状态机、green 条件与策略检查点见 req:phase2-review#phase2-review-contract。派发与并发归宿主工具：同任务多 implement、可写多 check 并发仍禁止，只有同一冻结 diff 上的两个只读 check 视角可并发。

**单 check 模式**（默认，派发未点名 lens）：

- 先逐条验证 `open` / `fixed` 旧 finding，再找新问题；同一问题沿用原 id，旧 finding 由 fresh check 关闭。
- 新 finding 写入 `review.md`；角色不能写时返回主会话落账。
- 只修 mechanical/local 并标 `fixed`（待验证）；设计/判断 finding 交主会话 fix 轮。
- 改过代码/规范/任务工件的一轮不能判绿（写 `review.md` 不算），确认修好的标 `verified`——修复改变了运行时行为的 blocker/major 还要核对修复方留下的 `Proof:` 行（先红或变异，见 req:phase2-review#phase2-review-contract R7），check 只读证据不重做变异；修不完整的标 `reopened`。
- 只报 `Candidate: green|red`：不写最终 `Verdict`、不宣布任务 green/finished、不运行 `specrune task finish`；主会话确认候选并负责收尾。

**fan-out 只读模式**（派发点名 `fan-out read-only` 与 lens `requirements` 或 `engineering`）：

- 按 `phase2-review` R8 的视角职责工作（经 `check.jsonl` 读取），只复验主会话分配给本视角的旧 finding；`engineering` 默认执行检查命令，`requirements` 仅必要时运行针对性的只读命令。
- 严格只读：不改源码、测试、规范、任务工件、模板或 `review.md`，不执行任何修复；只返回含 `Lens`、`Coverage`、`Existing findings`、`Findings`、`Checks` 与 `LensCandidate: green|red` 的视角报告。
- 不写最终 `Candidate` / `Verdict`，不宣布 green/finished，不运行 `specrune task finish`，不互相派发；冻结 diff 变化、覆盖缺口、缺上下文或写文件时不得报 green，由主会话唯一写账本、合并冲突并裁决。

四宿主模板与安装副本都必须带这段边界；`specrune-review` 技能保留单 check 的账本格式、候选与 green 规则，fan-out 的视角职责、报告与判定权威在 `phase2-review` R8。

验证：go test ./internal/specrune（`TestReviewSkillSupportsCheckSubagent`）。
