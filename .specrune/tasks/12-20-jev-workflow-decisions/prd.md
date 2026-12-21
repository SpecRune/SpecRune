# 将 Jev 语义判断接入 SpecRune 工作流

## Goal

让 SpecRune 工作流可以在指定的语义判断节点按需调用 TypeSafe Jev，把结构化的选择、概率或评分作为状态机分支或宿主 LLM 路由的信号，在不破坏确定性骨架、离线可用性和可回放性的前提下降低判断耗时。

## Confirmed Facts

- 讨论中确认的产品方向：Jev 用于状态机里的语义判断节点或 LLM 语义判断，不用于替代编码模型，也不接管机械性的状态转换、任务状态或测试门禁。
- Jev 是 System One 模型，不生成代码或对话；输入 `state` 与一组带类型的 `questions`，返回 `choice` / `score` / `noul` / `box` 及概率。（[Jev with coding agents](https://docs.typesafe.ai/introduction/coding-agents)、[System One](https://docs.typesafe.ai/concepts/system-one)）
- 官方 HTTP 接口为 `POST https://api.typesafe.ai/v1/systemone`，使用 Bearer API key，`model` 指定模型，响应包含答案与 `usage`。（[Quick start](https://docs.typesafe.ai/introduction/quickstart)）
- 官方文档当前列出：默认单请求上下文 64k tokens、单问题 32k tokens；输入按 token 计费（标价 $42 / Btok，即 $0.042 / Mtok，输出不计费）；别名会移动，生产建议固定版本 ID。（[Models](https://docs.typesafe.ai/models)）
- `confidence` 是概率分布塌缩程度的量，不等于选中项概率；按概率阈值路由时应直接比较 `answer.probabilities[answer.choice]`。（[Confidence](https://docs.typesafe.ai/confidence)、[Confidence routing](https://docs.typesafe.ai/patterns/confidence-routing)）
- 官方用例文档称结构化 Jev 工作流约 0.3 秒/例，而对照的前沿模型约 3.4–66 秒/例；这是厂商公开评测口径，本机到 API 的实际延迟与 SpecRune 场景准确率仍需实测。（[Use cases](https://docs.typesafe.ai/concepts/use-case-map)）
- 第三方资料将 Jev Review 描述为代码变更的“风险预筛/优先级排序”，输入是抽取后的 PR、文件、补丁与测试信息；这只能支持“给审查分配注意力”，不能作为跳过审查或质量门禁的依据。（[Semantic Scholar 页面](https://www.semanticscholar.org/reader/0cc4a79faaea6017047c317d6d2817636dd5c7fd)、[Jev Agentic Engineering Playbook](https://stevekinney.com/courses/agentic-engineering-playbook/jev)）
- SpecRune 的状态由 `task.json` 决定，`workflow.md` 是路由权威，逐轮面包屑由 `BuildBreadcrumb` / `DeriveWorkflowStatus` 生成；机械状态不依赖外部模型。（[workflow.go](core/internal/specrune/workflow.go)、[specrune-next/SKILL.md](core/internal/specrune/assets/skills/specrune-next/SKILL.md)）
- 逐轮注入桥有自己的硬预算：`session.context` 800ms，其余方法默认 200ms；桥是每次调用现起的短命进程、无常驻状态，失败必须降级且不阻塞 Agent。（[hookserve.go](core/internal/cli/hookserve.go)、[architecture.md](.specrune/spec/architecture.md) 中注入链契约）
- SpecRune 的配置由 `.specrune/config.yaml` 解析，现有配置读取集中在 `core/internal/specrune/config.go`。
- 范围决策：用户选择 **A. 核心内可选能力**——在 SpecRune 核心中提供默认关闭、独立按需调用的语义判断入口，先打通一个判断节点，包含阈值路由、降级与审计记录，之后可由不同宿主调用；不做单宿主试点，也不止步于离线评测工具。
- 数据边界决策：用户选择 **A. 显式最小载荷**——调用方只提交本次判断所需的文本摘录与结构化问题；核心不自动收集或附带仓库文件、PRD、规范或会话历史。
- 首节点与范围决策：用户选择 **A. 新请求分流**作为唯一要打通的语义判断节点，并明确「先做 A，其他保留候选」。审查风险预筛（B）与收尾规范沉淀判断（C）等后续候选只保留在本 PRD 的候选清单中，本任务不实现、不建子任务。
- 阈值决策：用户选择「保守：≥ 0.80（推荐）」——仅当所选选项的概率达到 0.80 才自动采用建议；阈值在项目 `.specrune/config.yaml` 的 `decisions.jev.thresholds.request_route` 配置，首版不做跨项目同步。低于阈值交宿主 LLM/用户，不自动路由。
- 本任务尚未开工；当前仅为规划，未调用过真实 Jev API，也未编写产品代码。

## Requirements

### 能力边界

- **R1 默认关闭、核心所有、跨宿主复用。** SpecRune 核心提供独立可调用的入口，默认关闭；宿主通过同一核心入口按需调用，不把 Jev 逻辑写死在某个宿主里。未启用或未配置时不读凭据、不联网、不建审计目录，现有工作流行为不变。
- **R2 显式最小载荷。** 调用方只提交本轮判断所需的文本摘录与结构化问题（含一个调用方提供的 `has_active_task` 布尔）；核心不得隐式读取仓库、任务文档、规范、PRD 或会话记录来扩充发给 TypeSafe 的载荷。凭据只经环境变量提供，不进入载荷。
- **R3 只给建议，不改确定性。** 只允许在明确的语义判断节点调用。任务状态、`workflow.md` 路由权威、必做步骤与编译/测试等硬门禁都不因 Jev 改变；不修改 `task.json`，不在 hook 注入路径发起网络请求。

### 首节点 A：新请求分流

- **R4 入口与输入。** 核心入口为 `specrune decide request-route --text-file <path|-> [--has-active-task] [--json]`。只读这一份显式文本（≤16 KiB，非空），不读其他文件；入口不接受自定义问题、阈值或模型参数。所有可正常给出的判断结果都以退出码 0 返回；用法错误按 CLI 契约退出 2。
- **R5 固定问题包与模型。** 使用带版本的不可变 `request-route@1` 单题 `choice` 问题，标签固定为 `answer` / `continue_task` / `new_task_or_brainstorm`；默认固定版本模型 `jev-1.16.0`，并核对响应模型与请求模型一致。任何标签、问题或模型变更都要可追溯。
- **R6 概率阈值与三步结果。** 输出 `outcome` 只能是 `accepted` / `escalated` / `fallback`。只有回答合法、`probabilities[choice] >= 阈值`（默认 0.80，按项目配置可调）且上下文不矛盾（`continue_task` 须 `has_active_task=true`）才是 `accepted`，也只有它带非空 `suggestion`。置信不足或上下文矛盾（`escalated`）交宿主 LLM/用户；未启用、无凭据、配置/输入非法、超时、网络/API/解析错误、审计写失败（`fallback`）完全沿用现有入口。`confidence` 只记录，不作为阈值。
- **R7 失败可区分且不阻断。** 超时（默认 3000 ms，可配置）、网络/HTTP 错误、畸形/不合法响应均返回可区分 `reason` 的 `fallback`，不返回自动采用的路由；单次调用不自动重试，默认关闭时不联网。
- **R8 审计先于采用。** 每次实际发出对外请求的调用都写一条本地审计记录（以唯一 id 关联）：模型版本、问题包版本、输入字节数与哈希（不存原文）、概率、`confidence`、阈值、结果、耗时。记录用原子写落在 `.specrune/.state/decisions/`，不写凭据或原文。审计写失败时输出改为 `fallback/audit_error` 且 `suggestion=null`。

### 宿主接入

- **R9 `specrune-next` 可选说明。** 只在 `.specrune/config.yaml` 的 `decisions.jev.enabled: true` 时才尝试调用；只把本轮用户消息原文送入口；只消费 `outcome=accepted` 的 `suggestion` 映射到「普通回答 / 继续当前任务 / 新建任务或 brainstorm」；`escalated` 交宿主 LLM/用户，`fallback` 或命令失败沿用现有入口。入口自身不绑定任务、不改任务状态，不在 hook 路径联网。

## 验收标准

- [x] 未配置或未启用 Jev 时，`specrune decide request-route` 不发起网络请求、不读凭据也不写审计，返回可识别的 `fallback/disabled`，现有工作流行为不变。
- [x] 启用后，该入口只把调用方显式提交的 ≤16 KiB 摘录发给固定版本模型并由 `request-route@1` 得到结构化选择；自动化测试覆盖 `probabilities[choice] == 阈值` 的接受边界、低于阈值的 `escalated`、上下文矛盾及畸形响应。
- [x] 凭据缺失、超时、网络/HTTP 错误、响应不可解析或审计写失败时，`suggestion` 为空且结果可区分 `escalated` 或 `fallback`（`reason` 可定位），宿主可以继续用现有路径，不自动采用路由。
- [x] 每次实际外部调用都在采用结果前留下可关联审计记录，含模型版本、问题包版本、输入摘要而非原文、概率、阈值、结果和耗时；审计写入失败时绝不返回 `accepted`。
- [x] `specrune-next` 的共享说明让宿主仅在启用时按需调用该入口、只消费 `accepted` 的 `suggestion`；入口本身不改任务状态，hook 注入路径不发起网络请求；嵌入源与安装副本同步一致。

## 交付物

- SpecRune 核心配置、`core/internal/jev` 的 Jev 客户端、`request-route@1` 问题包与 `specrune decide request-route` 按需 CLI 入口（含单元/集成测试）。
- 可原子落盘、无原文的调用审计记录，以及阈值边界、失败降级与审计失败测试。
- `specrune-next` 的宿主使用说明更新与人工可执行的验证步骤；不新增插件专用的 Jev 接入代码。

## Out of Scope

- 用 Jev 替代宿主编码 LLM、生成代码或自然语言回复。
- 用 Jev 决定任务状态转换、测试/类型检查通过与否等机械门禁。
- 未经用户确认默认把仓库或会话内容发送给第三方。
- 本任务不交付 B–H 任何后续判断节点，不建子任务；它们只登记为候选，未来另立任务评估。也不做通用问题编辑器、批量判断、结果缓存、自动重试或跨项目阈值同步。
- 在本规划阶段实现产品代码或调用真实 Jev API。
- **交付失败判据（anti-goals）**：启用前就联网或读凭据；隐式采集并发送任务文档/规范/会话；任何 Jev 输出直接改任务状态或使门禁通过/失败；采用 `confidence` 而非选中概率作阈值；把原文、API key 或完整错误体写进审计；未经用户同意把默认关闭改成开启。

## Candidate follow-up nodes

以下为讨论中提出的后续候选，均不属于首个可交付范围，不改变首节点 A 的最小上下文与低风险边界：

- **B. 审查风险预筛**：按显式变更摘录给出风险等级/重点检查面；只能用于分配审查注意力，不能跳过必做审查或质量门禁。
- **C. 收尾规范沉淀判断**：预筛本次工作是否产生跨任务、长期、可验证、当前有效的规范；不能自动写规范。
- **D. 审查发现的严重度与归因预筛**：按 `specrune-review` 现有四级规则（blocker / major / minor / nit）建议严重度，或区分机械修复与设计判断；只能影响核查优先级，不能自动降级或关闭发现。
- **E. 规范体检的候选矛盾筛查**：对成对规范片段判断是否存在矛盾、过期陈述、术语漂移或证据不足；`specrune-spec-health` 本就不是 CI 门禁，适合只读、可批量、由人/LLM 复核的预筛。
- **F. 收尾脏路径归属预筛**：结合显式任务范围与变更路径列表，建议「本任务 / 无关 / 不确定」；误判会阻止或错误推进收尾，必须默认不确定并只作提示。
- **G. Brainstorm 验收条目可验证性评分**：对每条验收标准给出「可观察、可测试」的评分或缺失项；只提示修改，不替用户决定验收标准或推进状态。
- **H. 资料与引用筛选**：对研究子代理的显式摘录判断是否相关、是否支持/反驳某条主张；适合高频小判断，但只能降权/排序，不能删除唯一证据。

优先级建议：先交付核心能力 + A；验证实际延迟、校准与升级率后，优先评估 B（审查风险）与 E（规范矛盾筛查）——二者是只读/提示型、错误代价可控且调用频繁。D、G 属于轻量补充；C、F、H 需要更严格的默认保守与人工复核设计，放在后批。

## Open Questions

- 无阻塞的开放问题；默认阈值 0.80、项目级配置与保守回退已在 Confirmed Facts 中确认。
- 待验证但不阻塞本任务：真实 API 的延迟、准确率、校准与升级率，以及 B–H 何时解锁；首节点交付后另议。

## Coverage taxonomy

| 类别 | 状态 | 说明 |
|---|---|---|
| Goal & scope | covered | 本任务只做核心内可选能力 + 首节点 A；B–H 仅为后续候选，明确不在范围内；anti-goals 已列 |
| Domain & data | covered | `state` 只有 `user_message` 与 `has_active_task`；`request-route@1` 三标签；审计 schema 见 design |
| Interaction & states | covered | 只有 `accepted` 可消费建议；`escalated` 交宿主；`fallback` 走原入口；不改任务状态 |
| Non-functional quality | covered | 默认关闭、16 KiB 上限、默认 3 s 超时、无重试、凭据不入载荷；延迟/准确率待实测 |
| Integration & dependencies | covered | 核心 CLI 子命令 + 共享 `specrune-next` 说明；标准库 HTTP；依赖失败回退；不进 hook |
| Edge cases & failure handling | covered | 阈值相等边界、上下文矛盾、空/超长/非法文本、超时、HTTP/解析失败、审计写失败均定义 |
| Constraints & trade-offs | covered | 不改确定性门禁、默认关闭与显式最小载荷；阈值保守会提高升级率，见 design 决策摘要 |
| Completion signals | covered | 5 条验收标准均为可观察结果并有对应自动化测试与验证步骤 |

## Implicit requirements sweep

| 检查项 | 处理 |
|---|---|
| 必须无丢失/重复地跨崩溃保存的数据 | applied：没有必须跨崩溃保留的业务数据；审计是 `.state` 可丢失的观测记录，采用原子写一调用一文件、先写后输出，写失败不自动采用 |
| 敏感/个人数据处理规则 | applied：只发调用方显式提供的最小摘录与结构化问题；核心不自动收集；审计仅存字节数与哈希，不存原文或凭据 |
| 权限与调用授权 | applied：默认关闭；`TYPESAFE_API_KEY` 只从环境变量读，不入库、不入载荷/审计；只有显式 enabled 才可能联网 |
| 审计记录 | applied：模型版本、问题包版本、输入摘要、概率、阈值、结果、耗时；原子写 `.specrune/.state/decisions/`；审计失败降级 |
| 失败时用户看到什么 | applied：返回可区分 reason 的 escalated/fallback 且 suggestion 为空，宿主沿用现有入口或交用户，不阻断 |
| 依赖当前行为的调用方 | applied：默认关闭不改现有行为；新增命令不改旧命令；workflow 路由权威与状态机不变 |
| 可访问性/本地化/合规 | not-applying：无 UI 改动；文案沿用仓库中文；数据合规以最小载荷与可关闭为准 |
