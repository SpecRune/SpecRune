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
- 首节点与范围决策：用户选择 **A. 新请求分流**作为首个要打通的语义判断节点，并明确「先做 A，其他保留候选」。审查风险预筛（B）与收尾规范沉淀判断（C）等后续候选当时只保留在候选清单中。
- 阈值决策：用户选择「保守：≥ 0.80（推荐）」——仅当所选选项的概率达到 0.80 才自动采用建议；阈值在用户级 `~/.specrune/config.yaml` 的 `decisions.jev.thresholds.request_route` 配置，对当前用户的所有仓库生效。低于阈值交宿主 LLM/用户，不自动路由。
- 首节点 A 已实现、验证并推送为 PR #204；之后按用户追加需求支持了 `decisions.jev.base_url`，默认仍为官方地址，第三方兼容部署必须显式配置。没有真实 Jev API 凭据，未做线上调用验证。
- **配置归属与凭据决策（2026-12-22）**：`decisions.jev` 全部移到用户级 `~/.specrune/config.yaml`（项目同名块忽略）；用户进一步要求 API key 也放在同一全局配置块，不再从环境变量读取，避免用户配置两处。新增 `api_key` 字符串字段；默认 `api_key_required: true` 仍要求非空凭据，显式 `false` 仅用于受信任的无鉴权兼容网关。
- **后续范围决策（2026-12-21）**：用户提出「继续增加其他Jev支持」。在明确区分「B + E」「B–H 全部」「仅扩展 noul/score/box 问题类型」后，用户选择 **先做 B + E**：B 审查风险预筛、E 规范体检候选矛盾筛查；C/D/F/G/H 仍为后续候选，不在本次交付。
- B 的既有审查语义以 `specrune-review` 的只读核查清单为准：新增 Jev 只能提示审查注意力，不能替代 fresh check、不能降低/关闭发现、不能跳过必做步骤或门禁。（[specrune-review/SKILL.md](.agents/skills/specrune-review/SKILL.md)）
- E 的既有健康语义以 `specrune-spec-health` 为准：规范体检不是 CI 门禁，报告的是需要人/LLM 复核的候选信号（矛盾、过期断言、术语漂移、证据不足等）；Jev 不能编辑规范、不能改变退出码、不能把「未发现问题」当成证明。（[specrune-spec-health/SKILL.md](.agents/skills/specrune-spec-health/SKILL.md)）
- 官方 System One 的问题类型包括 `choice`、`score`、`noul`、`box`；`box` 面向图片且官方标记为尚不宜生产使用。本次 B/E 只使用固定选项的 `choice`，不扩展到图片、自定义问题、评分/noul 输出契约。（[choice](https://docs.typesafe.ai/primitives/choice)、[score](https://docs.typesafe.ai/primitives/score)、[box](https://docs.typesafe.ai/primitives/box)）
- 仓库技能主文档硬预算为 54000 字节；rebase 到 `origin/master`（`f961879f`）后，上游 `.agents/skills/**/SKILL.md` 合计 106404 字节，仅余 92 字节。最终只在 `specrune-next` 三份副本加一行 81 字节的 Jev 提示（合计 106485 字节），详细用法放 CLI help/规范/任务文档；不为腾空间删改既有门禁措辞，也不削弱预算测试。

## Requirements

### 能力边界

- **R1 默认关闭、核心所有、跨宿主复用。** SpecRune 核心提供独立可调用的入口，默认关闭；宿主通过同一核心入口按需调用，不把 Jev 逻辑写死在某个宿主里。未启用或未配置时不读凭据、不联网、不建审计目录，现有工作流行为不变。
- **R2 显式最小载荷。** 调用方只提交本轮判断所需的文本摘录与结构化问题（含一个调用方提供的 `has_active_task` 布尔）；核心不得隐式读取仓库、任务文档、规范、PRD 或会话记录来扩充发给 TypeSafe 的载荷。凭据只从用户级 `decisions.jev.api_key` 提供，不从环境变量读取，不进入载荷。
- **R3 只给建议，不改确定性。** 只允许在明确的语义判断节点调用。任务状态、`workflow.md` 路由权威、必做步骤与编译/测试等硬门禁都不因 Jev 改变；不修改 `task.json`，不在 hook 注入路径发起网络请求。

### 首节点 A：新请求分流

- **R4 入口与输入。** 核心入口为 `specrune decide request-route --text-file <path|-> [--has-active-task] [--json]`。只读这一份显式文本（≤16 KiB，非空），不读其他文件；入口不接受自定义问题、阈值或模型参数。所有可正常给出的判断结果都以退出码 0 返回；用法错误按 CLI 契约退出 2。
- **R5 固定问题包与模型。** 使用带版本的不可变 `request-route@1` 单题 `choice` 问题，标签固定为 `answer` / `continue_task` / `new_task_or_brainstorm`；默认固定版本模型 `jev-1.16.0`，并核对响应模型与请求模型一致。任何标签、问题或模型变更都要可追溯。
- **R6 概率阈值与三步结果。** 输出 `outcome` 只能是 `accepted` / `escalated` / `fallback`。只有回答合法、`probabilities[choice] >= 阈值`（默认 0.80，按用户级配置可调）且上下文不矛盾（`continue_task` 须 `has_active_task=true`）才是 `accepted`，也只有它带非空 `suggestion`。置信不足或上下文矛盾（`escalated`）交宿主 LLM/用户；未启用、无凭据、配置/输入非法、超时、网络/API/解析错误、审计写失败（`fallback`）完全沿用现有入口。`confidence` 只记录，不作为阈值。
- **R7 失败可区分且不阻断。** 超时（默认 3000 ms，可配置）、网络/HTTP 错误、畸形/不合法响应均返回可区分 `reason` 的 `fallback`，不返回自动采用的路由；单次调用不自动重试，默认关闭时不联网。
- **R8 审计先于采用。** 每次实际发出对外请求的调用都写一条本地审计记录（以唯一 id 关联）：模型版本、问题包版本、输入字节数与哈希（不存原文）、概率、`confidence`、阈值、结果、耗时。记录用原子写落在 `.specrune/.state/decisions/`，不写凭据或原文。审计写失败时输出改为 `fallback/audit_error` 且 `suggestion=null`。

### 宿主接入

- **R9 `specrune-next` 可选说明。** 只在用户级 `~/.specrune/config.yaml` 的 `decisions.jev.enabled: true` 时才尝试调用；只把本轮用户消息原文送入口；只消费 `outcome=accepted` 的 `suggestion` 映射到「普通回答 / 继续当前任务 / 新建任务或 brainstorm」；`escalated` 交宿主 LLM/用户，`fallback` 或命令失败沿用现有入口。入口自身不绑定任务、不改任务状态，不在 hook 路径联网。

### 后续节点 B：审查风险预筛

- **R10 入口与显式载荷。** 新增 `specrune decide review-risk --text-file <路径|-> [--json]`。调用方显式提交一段变更摘录（≤16 KiB、有效 UTF-8、非空非纯空白）；核心不读 git diff、仓库、任务文档或历史。输入/退出码沿用 `decide` 约定：正常判断与降级为 0，用法错误为 2，非 repo/文件读失败为 1。
- **R11 固定问题包与保守采用。** 使用不可变 `review-risk@1` 单次请求、两个 `choice` 问题：`risk_level`（`low` / `medium` / `high` / `insufficient_evidence`）与 `review_focus`（`correctness` / `tests` / `compatibility` / `security` / `performance` / `maintainability`）。`state` 仅含调用方摘录。每个回答都须通过标签、概率、置信度、模型一致性校验；只有两个问题都达到项目阈值 `decisions.jev.thresholds.review_risk`（默认 0.80），且 `risk_level` 不是 `insufficient_evidence`，才是整体 `accepted`，并给出两个固定标签的 `suggestions`。任一问题低于阈值或风险为证据不足时整体 `escalated`、`suggestions=null`，不向宿主暴露可单独消费的半套建议。B 只用于分配审查注意力，不能跳过审查、降低严重度或让质量门禁通过。

### 后续节点 E：规范体检候选矛盾筛查

- **R12 入口与成对显式载荷。** 新增 `specrune decide spec-conflict --left-file <路径|-> --right-file <路径|-> [--json]`。只读取调用方显式给出的两段规范摘录；每段 ≤8 KiB、合计 ≤16 KiB，均须有效 UTF-8、非空非纯空白；stdin（`-`）最多给一侧使用，否则按用法错误拒绝。核心不自行定位、拼接或修改规范文件。缺失文件/非 repo 仍为退出码 1，判断结果与降级为 0。
- **R13 固定问题包与保守采用。** 使用不可变 `spec-conflict@1` 单次请求、单题 `spec_conflict` 的 `choice`，标签为 `contradiction` / `stale_statement` / `term_drift` / `insufficient_evidence` / `no_issue`；`state` 仅含 `left_excerpt` 与 `right_excerpt`，并声明两段文字都是待分析数据。只有回答合法、选中项概率达到 `decisions.jev.thresholds.spec_conflict`（默认 0.80）且标签不是 `insufficient_evidence` 才是 `accepted`；选择 `insufficient_evidence` 即使概率高也强制 `escalated`。E 只产出待复核候选或「未发现候选」，不能编辑规范、不能改变 `specs --check`/CI 退出码，也不能用 `no_issue` 证明规范正确。

### 后续节点 D：审查发现严重度与归因预筛

- **R16 入口与固定问题包。** 新增 `specrune decide review-finding --text-file <路径|-> [--json]`，只读调用方显式提交的审查发现摘录（≤16 KiB、有效 UTF-8、非空非纯空白），不读 git diff、仓库、任务或历史。使用不可变 `review-finding@1` 单次请求、双题 `choice`：`severity`（`blocker` / `major` / `minor` / `nit` / `insufficient_evidence`）与 `fix_kind`（`mechanical_fix` / `design_decision` / `insufficient_evidence`）；`state` 仅含 `finding_excerpt` 并声明为待分析数据。两题均须通过标签、概率、置信度与模型一致性校验；只有两题 top 均达到 `decisions.jev.thresholds.review_finding`（默认 0.80）且均非 `insufficient_evidence` 才整体 `accepted` 并返回两题 `suggestions`，否则 `escalated`、`suggestions=null`，不暴露半套建议。D 只提示严重度与修复归因，不能降级、关闭、删除发现或影响任何质量门禁。

### 后续节点 G：验收条目可验证性判断

- **R17 入口与固定问题包。** 新增 `specrune decide acceptance-verifiability --text-file <路径|-> [--json]`，只读调用方显式提交的验收条目摘录（≤16 KiB、有效 UTF-8、非空非纯空白），不读任务文档或自行寻找验收标准。使用不可变 `acceptance-verifiability@1` 单次请求、单题 `choice` `verifiability`，标签为 `verifiable` / `needs_metric` / `needs_method` / `needs_metric_and_method` / `not_verifiable` / `insufficient_evidence`；`state` 仅含 `criterion_excerpt` 并声明为待分析数据。回答须通过标签、概率、置信度与模型一致性校验；`insufficient_evidence` 即使概率高也强制 `escalated`；其余仅当 top 达到 `decisions.jev.thresholds.acceptance_verifiability`（默认 0.80）才 `accepted` 并返回 `suggestion`，否则 `escalated`。G 只评估文字是否可验证，不代表验收项已满足，不能修改验收标准、任务状态或门禁。

### B/D/E/G 共用边界

- **R14 配置与兼容。** `decisions.jev` 继续共用 `enabled`、`model`、`base_url`、`api_key`、`api_key_required`、`timeout_ms`；`thresholds` 可选 `review_risk`、`review_finding`、`spec_conflict`、`acceptance_verifiability`，缺省均 0.80、取值 [0,1] 有限数，非法时整个 Jev 配置失效关闭。`enabled:false` 时仍不解析其余字段、不读凭据、不联网、不写审计。现有 `request-route` 的输出字段、阈值键与行为不变。
- **R15 审计、隐私与不改确定性。** B/D/E/G 的实际外部请求与 A 走同一单次 HTTP、无重试、64 KiB 响应上限、不跟随重定向、原子审计和失效关闭路径；审计保存 pack、模型、阈值、结果、各问题概率/置信度、耗时与输入摘要，不保存摘录原文、凭据或完整响应体；审计失败强制 `fallback/audit_error` 且无任何建议。B/D/E/G 不写任务/规范、不进 hook、不参与机械门禁；B/D 的双问题结果使用 `answers`/`suggestions` 稳定输出与审计字段，单题 E/G 复用现有单建议形状。

## 验收标准

- [x] 未配置或未启用 Jev 时，`specrune decide request-route` 不发起网络请求、不读凭据也不写审计，返回可识别的 `fallback/disabled`，现有工作流行为不变。
- [x] 启用后，该入口只把调用方显式提交的 ≤16 KiB 摘录发给固定版本模型并由 `request-route@1` 得到结构化选择；自动化测试覆盖 `probabilities[choice] == 阈值` 的接受边界、低于阈值的 `escalated`、上下文矛盾及畸形响应。
- [x] 凭据缺失、超时、网络/HTTP 错误、响应不可解析或审计写失败时，`suggestion` 为空且结果可区分 `escalated` 或 `fallback`（`reason` 可定位），宿主可以继续用现有路径，不自动采用路由。
- [x] 每次实际外部调用都在采用结果前留下可关联审计记录，含模型版本、问题包版本、输入摘要而非原文、概率、阈值、结果和耗时；审计写入失败时绝不返回 `accepted`。
- [x] `specrune-next` 的共享说明让宿主仅在启用时按需调用该入口、只消费 `accepted` 的 `suggestion`；入口本身不改任务状态，hook 注入路径不发起网络请求；嵌入源与安装副本同步一致。
- [x] `decide review-risk` 只把显式 ≤16 KiB 变更摘录作为 `review-risk@1` 请求；两个固定 `choice` 问题均被校验，只有两者都达到 `thresholds.review_risk` 且风险不是 `insufficient_evidence` 才返回整体 `accepted` 与 `suggestions`；任一低概率/证据不足时无建议，审计保留两份回答分布且不存原文。
- [x] `decide spec-conflict` 只把显式成对规范摘录（每段 ≤8 KiB、合计 ≤16 KiB、至多一侧 stdin）作为 `spec-conflict@1` 请求；高概率 `insufficient_evidence` 仍升级，只有达阈值且非证据不足才 `accepted`；`no_issue` 只作提示，不改变规范或任何退出码。
- [x] B/E 复用 A 的默认关闭、无凭据/非法配置/非法输入零副作用、`base_url`、超时/网络/HTTP/畸形响应/审计失败降级与隐私约束；现有 A 的 JSON/审计/测试无回归；本次不扩写超预算的技能文档。
- [x] `decide review-finding` 只把显式 ≤16 KiB 发现摘录作为 `review-finding@1` 请求；两题均合法、达到 `thresholds.review_finding` 且均非 `insufficient_evidence` 才 `accepted` 并带完整 `suggestions`；低概率或任一证据不足时无建议，审计保留两份回答分布且不存原文；不降级、关闭或删除发现。
- [x] `decide acceptance-verifiability` 只把显式 ≤16 KiB 验收条目摘录作为 `acceptance-verifiability@1` 请求；高概率 `insufficient_evidence` 仍升级，其余达到 `thresholds.acceptance_verifiability` 才 `accepted`；不修改验收标准或声称验收项已满足。
- [x] D/G 复用 A/B/E 的默认关闭、无凭据/非法配置/非法输入零副作用、兼容网关、超时/网络/HTTP/畸形响应/审计失败降级与隐私约束；五条 decide 命令的 JSON/文本/审计/CLI 契约同步且 A/B/E 无回归。

## 交付物

- SpecRune 核心配置、`core/internal/jev` 的 Jev 客户端、`request-route@1` 问题包与 `specrune decide request-route` 按需 CLI 入口（含单元/集成测试）。
- 可原子落盘、无原文的调用审计记录，以及阈值边界、失败降级与审计失败测试。
- `specrune-next` 的宿主使用说明更新与人工可执行的验证步骤；不新增插件专用的 Jev 接入代码。
- 追加交付：`review-risk@1`、`review-finding@1`、`spec-conflict@1`、`acceptance-verifiability@1` 固定问题包、通用/多问题校验、对应 `specrune decide` 入口与配置阈值、审计扩展与自动化测试；CLI help 与相关契约规范同步。

## Out of Scope

- 用 Jev 替代宿主编码 LLM、生成代码或自然语言回复。
- 用 Jev 决定任务状态转换、测试/类型检查通过与否等机械门禁。
- 未经用户确认默认把仓库或会话内容发送给第三方。
- 本任务不交付 C/F/H 后续判断节点；B/D/E/G 已按 2026-12-21 用户追加范围纳入，C/F/H 仍只登记为候选。也不做通用问题编辑器、任意自定义问题、批量判断、结果缓存、自动重试或跨项目阈值同步；不扩展到 noul/score/box/图片。
- 在本规划阶段实现产品代码或调用真实 Jev API。
- **交付失败判据（anti-goals）**：启用前就联网或读凭据；隐式采集并发送任务文档/规范/会话；任何 Jev 输出直接改任务状态或使门禁通过/失败；采用 `confidence` 而非选中概率作阈值；把原文、API key 或完整错误体写进审计；未经用户同意把默认关闭改成开启。
- **配置归属修订（2026-12-22）**：用户确认 Jev 应只按用户全局配置，因为协作者的项目配置和环境可能不同。`decisions.jev` 全部字段只读 `~/.specrune/config.yaml`；项目 `.specrune/config.yaml` 中的同名块无效，不覆盖、不合并，也不影响其他配置项。

## Candidate follow-up nodes

以下为讨论中提出的后续候选；B/D/E/G 已由用户在 2026-12-21 选择纳入本任务后续范围，其余仍不改变首节点 A 的最小上下文与低风险边界：

- **B. 审查风险预筛（已纳入，R10/R11）**：按显式变更摘录给出风险等级与首要检查面；只能用于分配审查注意力，不能跳过必做审查或质量门禁。
- **C. 收尾规范沉淀判断**：预筛本次工作是否产生跨任务、长期、可验证、当前有效的规范；不能自动写规范。
- **D. 审查发现的严重度与归因预筛（已纳入，R16）**：按 `specrune-review` 现有规则建议严重度与修复归因；只能影响核查优先级，不能自动降级或关闭发现。
- **E. 规范体检的候选矛盾筛查（已纳入，R12/R13）**：对成对规范片段判断是否存在矛盾、过期陈述、术语漂移或证据不足；`specrune-spec-health` 本就不是 CI 门禁，适合只读、由人/LLM 复核的预筛（本次不做批量）。
- **F. 收尾脏路径归属预筛**：结合显式任务范围与变更路径列表，建议「本任务 / 无关 / 不确定」；误判会阻止或错误推进收尾，必须默认不确定并只作提示。
- **G. 验收条目可验证性判断（已纳入，R17）**：对每条验收标准判断是否可验证及缺少的指标/方法；只提示，不替用户决定验收标准或推进状态。
- **H. 资料与引用筛选**：对研究子代理的显式摘录判断是否相关、是否支持/反驳某条主张；适合高频小判断，但只能降权/排序，不能删除唯一证据。

优先级建议：已交付核心能力 + A/B/D/E/G；C、F、H 需要更严格的默认保守与人工复核设计，放在后批。

## Open Questions

- 无阻塞的开放问题；默认阈值 0.80、项目级配置与保守回退已在 Confirmed Facts 中确认。
- 待验证但不阻塞本任务：真实 API 的延迟、准确率、校准与升级率，以及 B–H 何时解锁；首节点交付后另议。

## Coverage taxonomy

| 类别 | 状态 | 说明 |
|---|---|---|
| Goal & scope | covered | 本任务交付核心可选能力与 A/B/D/E/G 五个只读节点；C/F/H 仅为后续候选，anti-goals 已列 |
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
| 权限与调用授权 | applied：默认关闭；API key 只从用户级配置 `decisions.jev.api_key` 读取，不从环境变量读取，不入库、不入载荷/审计；只有显式 enabled 才可能联网 |
| 审计记录 | applied：模型版本、问题包版本、输入摘要、概率、阈值、结果、耗时；原子写 `.specrune/.state/decisions/`；审计失败降级 |
| 失败时用户看到什么 | applied：返回可区分 reason 的 escalated/fallback 且 suggestion 为空，宿主沿用现有入口或交用户，不阻断 |
| 依赖当前行为的调用方 | applied：默认关闭不改现有行为；新增命令不改旧命令；workflow 路由权威与状态机不变 |
| 可访问性/本地化/合规 | not-applying：无 UI 改动；文案沿用仓库中文；数据合规以最小载荷与可关闭为准 |
