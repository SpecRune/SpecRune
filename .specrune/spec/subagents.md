# 子代理

## 子代理派发归宿主工具 {#subagent-host-dispatch}

### 背景与裁决 {#host-dispatch-background}

pi 内核没有内建 subagent（v1.6.0 仍然只有官方示例扩展 `examples/extensions/subagent`，见
req:codex-host#codex-scope-assets 的对照），能力全在第三方扩展里。宿主面上同时存在两类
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
agent 定义承载（req:subagent-dispatch#subagent-skill-loading）。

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

内容（语义以 req:subagent-dispatch#subagent-dispatch 为准，措辞可随载体不同）：角色映射与任务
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
交接与守护见 req:subagent-dispatch#subagent-skill-loading。

---

## DSH 宿主接入 {#dsh-host-integration}

### 范围与资产 {#dsh-scope-assets}

DSH 集成是**标准组合包** `specrune-dsh-host`：经 DSH 插件管理器（Plugins 页，或
`dsh plugin --profile <profile> add specrune-dsh-host`）装进 profile 的
`node_modules/specrune-dsh-host/`。同一个包兼四角色：`dsh.bundle.patch`
（`cordis.patch.yml`，5 条插件行，含 `specrune-{implement,check,research}` 三个角色
工具）、根 `./plugin.js` 宿主桥、`./panel` 面板 Host 半侧、`dsh.client` + `./client`
的 Web Client 半侧。角色定义与技能随包发布（`agents/specrune-<role>.md`、
`skills/specrune-goal`）；`specrune-goal` 由 `ctx.skills.register` 注册（source: bundled）。
运行时状态在 `<DSH_HOME>/specrune/state/`（与包目录解耦）；旧自定义安装器的
`~/.dsh/specrune/` 副本首次激活时由 `quarantineLegacy` 隔离到 `backup-<时间戳>/`。
共享技能只落共享根 `.agents/skills/`，项目内**不写** `.dsh/`。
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

- **provider 是 0.3 的本地 continuable provider**：`{ name: 'specrune-<role>',
  capabilities: { agentOptions: true, agentPreset: false, outputSchema: true,
  depthLimit: true }, inheritsParentContext: false, continuable: true }`——**不实现
  start**（manager.startLocal 自己建子 Agent）。旧的 `provider.start` /
  `prepareContinuable` / `compileSeed` / `toolFilter` / `persona` 已删。
- **角色正文用 `subagent/start` 注入**：按事件的 `provider` 取包内
  `agents/specrune-<role>.md` 正文（前置 roleSkillInstruction），在该子代理的
  `agent.ctx.systemPrompt.section({ name: 'specrune:role', order:
  getSectionOrder('DEPLOYMENT_PERSONA_PREFIX'), text })` 注册；不配 agentPreset
  （preset 是独立挂载的子树，persona-only 会丢文件/shell 工具），由
  `composeFrom(parent)` 继承父 composition。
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
3 轮预算见 req:phase2-review#phase2-review-contract。

- 先逐条验证 `open` / `fixed` 旧 finding，再找新问题；同一问题沿用原 id，旧 finding
  由 fresh check 关闭。
- 新 finding 写入 `review.md`；角色不能写时（如 Codex 默认只报告）返回主会话落账。
- 只修 mechanical/local 并标 `fixed`（待验证）；设计/判断 finding 交主会话 fix 轮。
- 改过代码/规范/任务工件的一轮不能判绿（写 `review.md` 不算），确认修好的标
  `verified`——修复改变了运行时行为的 blocker/major 还要核对修复方留下的 `Proof:` 行（先红或变异，见
  req:phase2-review#phase2-review-contract R7），check 只读证据、不重做变异；修不完整的标 `reopened`。
- 只报 `Candidate: green|red`：不写最终 `Verdict`、不宣布任务 green/finished、
  不运行 `specrune task finish`；主会话确认候选并负责收尾。

五宿主模板与安装副本都必须带这段边界；`specrune-review` 技能是账本格式与 green 判定的权威。
