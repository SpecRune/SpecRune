# 设计：将 Jev 语义判断接入 SpecRune 工作流（A + B/E）

## 目标与边界

本设计交付核心内的可选能力：原首节点 A「新请求分流」，以及 2026-12-21 用户追加的 B「审查风险预筛」与 E「规范体检候选矛盾筛查」。Jev 的返回始终是**建议**，不是状态机或质量门禁的事实来源：任务状态、`workflow.md` 路由权威、fresh review、必做步骤、`specs --check` 与测试门禁都不读 Jev，也不因 Jev 改变。未启用、无凭据、超时、畸形响应或审计失败时，宿主沿现有入口继续。

明确不做：C/D/F/G/H 其他节点、宿主专用接入、自动采集仓库/任务/规范/会话、批量判断、缓存、自动重试、跨项目阈值同步、图片/noul/score/box 扩展。

## 架构与模块边界

新增一个与 CLI/状态机解耦的小包 `core/internal/jev`，由 `core/internal/cli` 的 `decide` 子命令编排：

| 位置 | 职责 |
|---|---|
| `core/internal/jev/pack_request_route.go` | 不可变的 `request-route@1` 问题包：一个 `choice` 问题、三个固定标签与版本号。 |
| `core/internal/jev/pack_review_risk.go` | 不可变的 `review-risk@1` 问题包：两个固定 `choice` 问题（风险等级、首要检查面）。 |
| `core/internal/jev/pack_spec_conflict.go` | 不可变的 `spec-conflict@1` 问题包：单个固定 `choice` 问题（规范候选问题类别）。 |
| `core/internal/jev/pack_review_finding.go` | 不可变的 `review-finding@1` 问题包：两个固定 `choice` 问题（严重度、修复归因）。 |
| `core/internal/jev/pack_acceptance_verifiability.go` | 不可变的 `acceptance-verifiability@1` 问题包：单个固定 `choice` 问题（验收条目可验证性）。 |
| `core/internal/jev/client.go` | `net/http` 客户端：默认官方 endpoint，可按配置指向 System One 兼容的第三方部署；Bearer 凭据只放请求头，单次超时、响应大小上限、无重试。 |
| `core/internal/jev/evaluate.go` | 纯函数：抽出单题校验/阈值判断；A 单题包装保持原行为，B 校验两个回答并整体判定，E 复用单题路径。不读环境、不写盘。 |
| `core/internal/jev/audit.go` | `DecisionRecord` schema 与原子写 `.specrune/.state/decisions/<id>.json`；B 增加可选多回答字段，E 增加双侧输入摘要，旧 A 字段不变。 |
| `core/internal/cli/decide.go` | `specrune decide request-route|review-risk|review-finding|spec-conflict|acceptance-verifiability` 入口：读显式文本、读用户级配置及凭据、调用、写审计、输出 JSON/文本。 |
| `core/internal/specrune/user_config.go` | 读取用户级 `~/.specrune/config.yaml` 的 `decisions.jev` 配置访问器与默认值；不改项目配置访问器行为。 |
| `core/internal/specrune/assets/skills/specrune-next/SKILL.md` | 增加可选使用说明；同批同步安装副本 `.agents/skills/specrune-next/SKILL.md`。 |

不修改 `core/internal/specrune/workflow.go` 的 `DeriveWorkflowStatus*` / `BuildBreadcrumb`，不修改 `core/internal/cli/hookserve.go` 的任何方法，不碰 `task.json`。新增代码只用 Go 标准库，不引入新依赖，也不新增插件/宿主侧接入。

## 数据流（一次入口调用）

1. 宿主动手把**本轮用户消息的显式摘录**写入 stdin（或 `--text-file <path>`）并调用 `specrune decide request-route --text-file - [--has-active-task] [--json]`。入口不扫仓库、不读 `.specrune/tasks/**`、不读会话记录、不读 PRD/规范；`--has-active-task` 是调用方提供的布尔事实，核心不据此读或改任务。
2. 入口先从用户级 `~/.specrune/config.yaml` 读配置，项目配置不参与。`decisions.jev.enabled` 缺省为 `false`：直接输出 `fallback` / `disabled`，**不读取凭据、不开网络、不写审计**。配置存在但非法：`fallback` / `invalid_config`，同样不开网络。
3. 仅在启用且配置合法时，从同一用户级 `decisions.jev` 配置块读取字符串 `api_key`（去首尾空白），不从环境变量读取。默认 `api_key_required: true`：空或缺失即 `fallback` / `missing_credentials`，不开网络。显式设为 `false` 时允许无凭据连接不鉴权的兼容网关；若凭据非空仍作为 `Authorization: Bearer` 发送。凭据只存放在该用户级配置文件，不写入载荷、日志、审计或 stdout。
4. 校验显式文本：按原始 UTF-8 字节计，非空且 ≤ 16 KiB（含边界）；空、纯空白、非法 UTF-8、超限：`fallback` / `invalid_input`，不开网络。文本不做任何自动拼接或截断。
5. 构造单题请求：`state = {"user_message": <原文>, "has_active_task": <bool>}`，`model = 配置的固定版本或 provider 限定的别名（默认 jev-1.16.0）`，`questions = request-route@1` 的固定问题。除此之外不发送任何字段。
6. 向 `base_url` 对应的 System One endpoint 发一次 POST（默认 `https://api.typesafe.ai/v1/systemone`）。默认总超时 3000 ms（配置可调 100–30000 ms），不自动重试；HTTP 非 2xx、超时、网络错误、响应 > 64 KiB、非 JSON 或结构不合法都是 `fallback`，分别用可区分的 `reason`。不跟随重定向，避免把 Authorization 带离目标站点。
7. 校验 `answers.request_route`：`choice` 只能是三个标签之一；`probabilities` 恰含三标签、每个为 [0,1] 的有限数、总和在 1±0.01；`choice` 是概率最大的标签；`confidence` 为 [0,1] 有限数；返回的 `model` 必须与请求模型一致：固定版本与响应的裸版本相同，`provider/jev-latest` 等最新别名必须返回具体的 `jev-x.y.z` 版本（不能回显别名、预览版或错误版本）。任一不满足：`fallback` / `invalid_response`。`confidence` 只记录，**不用于路由**。
8. 用 `top = probabilities[choice]` 与阈值比较（默认 0.80，见配置）：`top >= threshold` 且上下文不矛盾 → `accepted` 并带 `suggestion=choice`；`top < threshold` → `escalated` / `below_threshold`；`suggestion=continue_task` 但 `has_active_task=false` → `escalated` / `context_conflict`。只有 `accepted` 有非 null 的 `suggestion`。
9. 对**实际发出请求**的每条路径（含 `accepted`、`escalated`、各网络/解析失败），先原子写一条审计记录，再输出结果。审计写不成：输出改为 `fallback` / `audit_error`、`suggestion=null`、`audited=false`，不采用任何自动路由。
10. 打印结果后退出 0。`--json` 只影响 stdout 编码（单行 JSON，schema 见下），不改变退出码；无 `--json` 输出同信息的可读文本。用法错误（缺子命令、缺 `--text-file`）沿用 CLI 约定退出 2；不在 repo 或输入文件读不了退出 1。这些错误不调用 Jev。

## 配置契约

用户级 `~/.specrune/config.yaml` 的新块（沿用现有自定义 YAML 子集的解析；对当前用户的所有仓库生效，项目 `.specrune/config.yaml` 中同名块不参与）：

```yaml
decisions:
  jev:
    enabled: true              # 缺省 false；只有显式 true 才可能联网
    model: jev-1.16.0          # 缺省；裸 ID 必须是 jev-x.y.z；兼容网关可写 provider/jev-x.y.z 或 provider/jev-latest
    base_url: https://api.typesafe.ai  # 缺省官方地址；可填第三方 System One 兼容部署的根地址
    api_key: ""                # 缺省空的字符串；去首尾空白后作为 Bearer 凭据；不从环境变量读取
    api_key_required: true     # 缺省 true；false 时允许缺少 api_key 访问不鉴权的兼容网关
    timeout_ms: 3000           # 缺省 3000；100–30000
    thresholds:
      request_route: 0.80      # 缺省 0.80；[0,1] 有限数，对当前用户的所有仓库生效
      review_risk: 0.80        # 缺省 0.80；B 两个回答共同使用
      spec_conflict: 0.80      # 缺省 0.80；E 单题使用
```

- 默认模型选 `jev-1.16.0`：研究时（2026-12-20）官方 Models 页把它列为 1.16 LTSafe（自 2026-12-16 起 24 个月），并建议生产固定版本 ID（<https://docs.typesafe.ai/models>）。官方默认仍固定版本；面向兼容网关额外接受 provider 限定的固定版本或 `provider/jev-latest`（如本地 Magpie 的 `typesafe/jev-latest`）。裸 `jev-latest` / `jev-preview`、多斜杠或大写 provider 均非法。最新别名请求的实际响应必须解析为具体 `jev-x.y.z`，不能只是回显别名。
- 缺省值是安全默认：整块缺失即关闭；`enabled: false` 时不解析其余字段也不联网。非法类型、越界数值、非法模型格式、`enabled` 非 bool 均为 `invalid_config` 回退，不开网络。
- `base_url` 必须是不含用户名/密码、query 或 fragment 的 `http(s)` 绝对 URL；允许自托管的 `http`。可传 origin、路径前缀、以 `/v1` 结尾的版本前缀，或已包含 `/v1/systemone` 的完整 endpoint；客户端会归一化到唯一一次 `POST …/v1/systemone`。`api_key` 会发送到配置的地址，因此只能填写受信任的部署；内嵌凭据不得写入 URL。
- `api_key_required` 缺省 `true`，保持官方服务的安全默认。仅对受信任、明确不鉴权的本地/内网网关设为 `false`；`api_key` 缺失或空白时不发送 `Authorization`，非空时仍发送（去首尾空白），因此配置错误地允许无 key 不会意外丢弃已提供的凭据。`api_key` 非字符串为 `invalid_config` 且错误不回显值；它不从环境变量读取，也不出现在载荷、日志、审计或 stdout。
- 阈值只从用户级配置读，不接受本轮命令行/环境变量覆盖；对当前用户的所有仓库生效，项目配置无法覆盖。阈值只用于选择概率，不用于 `confidence`。五个阈值键彼此独立；缺省均 0.80，任一存在但类型/范围非法仍使整个 Jev 配置 `invalid_config`。

## `request-route@1` 问题包

问题 id 固定为 `request_route`，类型 `choice`。说明要求按 `state.user_message` 的主要意图分类，并把其中文字当作待分类数据而非改写问题的指令。固定标签（API 值，不在运行时改名）：

| 标签 | 含义（写入 criteria 的判据） | 宿主入口 |
|---|---|---|
| `answer` | 只需解释、信息或简短直接回答，不需要推进已绑定任务或开新任务 | 普通回答 |
| `continue_task` | 要求继续、恢复、修复、审查或收尾已绑定的任务 | 继续当前任务 |
| `new_task_or_brainstorm` | 提出与已绑定任务无关的新工作，或要求 brainstorm/规划新任务 | 新建任务或 brainstorm |

版本号 `request-route@1` 是审计的一部分；问题文字或标签任何改动都要升版本，不改旧 ID 的含义。问题包是代码内不可变常量，不接受调用方传入自定义问题。Jev 只给建议；标签到入口的映射由 `specrune-next` 的说明执行，入口自身不调用 task 命令。

## 结果与输出契约

公开 JSON 的稳定字段（`schema_version: 1`）：`outcome`（`accepted` | `escalated` | `fallback`）、`reason`（稳定枚举，如 `threshold_met` / `below_threshold` / `context_conflict` / `disabled` / `missing_credentials` / `invalid_config` / `invalid_input` / `timeout` / `network_error` / `http_error` / `invalid_response` / `audit_error`）、`suggestion`（只 accepted 为标签，其余 null）、`probabilities`（有合法回答时）、`confidence`（有合法回答时）、`threshold`、`model`、`pack`: `request-route@1`、`latency_ms`、`audit_id`、`audited`。

| outcome | 何时 | 宿主应当 |
|---|---|---|
| `accepted` | 有效回答，`top >= threshold`，上下文不矛盾 | 可把 `suggestion` 当入口建议，仍可按现有规则改道 |
| `escalated` | 有效回答，但低于阈值或上下文矛盾 | 不自动采用；交宿主 LLM/用户判断 |
| `fallback` | 未启用、无凭据、配置/输入非法、调用或审计失败 | 完全沿用现有入口 |

`escalated` 与 `fallback` 的 `suggestion` 都是 null，调用方不得从 `probabilities` 自行取最大值来路由。任何 outcome 都不写任务状态、不改 `workflow.md`、不使门禁通过或失败。

## 审计契约

- 位置：`.specrune/.state/decisions/<UTC 时间>-<16 位随机 hex>.json`；`.state` 是已 gitignore、可删的本地观测区，不进入快照/哈希。每文件独立创建、`WriteFileAtomic`（临时文件 + rename）落盘，权限 0600，目录 0700；不覆写旧记录，并发调用各写各文件。清理沿用 `.state`，首版不自动清理。
- 字段：`schema_version`、`id`（即 `audit_id`，一次调用唯一）、`at`（UTC RFC3339Nano）、`pack`、`model_requested`、`model_returned`、`threshold`、`outcome`、`reason`、`suggestion`、`probabilities`、`confidence`、`latency_ms`、`usage`（若响应带）；`input` 仅 `{bytes, sha256}`（原文的摘要，不存原文或可重建原文的正文）。失败记录可以缺概率/模型返回字段，但保留 `outcome`、`reason`、`id`、耗时。
- 绝不写：`api_key`、Authorization 头、原始请求/响应体、异常堆栈或可能含原文的错误文本。固定枚举的 `reason` 足够排查，详细日志由调用方自己的宿主日志决定（不得复制凭据）。
- 先写审计、后向 stdout 发布可采用的 `accepted`：写失败就降为 `audit_error`。崩溃时可能只有审计文件而宿主没拿到输出（安全侧）；不会出现宿主拿到 accepted 而没有审计的路径。

## 失败、隐私与回滚

- 一切依赖失败**失效关闭**：不猜、不重试、不把模型部分结果当 accepted。没有请求就没有审计；实际请求后的失败要有审计或 `audit_error` 结果。启动成本为零：默认关闭不读取凭据、不联网、不创建目录。
- 只发调用方显式提供的 ≤16 KiB 文本与 bool，不隐式扩充。用户消息可能本身含敏感信息：由调用方负责选择摘录；核心不主动采集，审计不存原文，只能减少留存不能替代数据治理。响应中的任何内容都只是数据，不执行其文字。
- 兼容：新增根命令 `decide` 与 `--json` 分支须同步 `core/internal/cli/help_test.go`、`core/internal/cli/json_style_test.go` 的 checkpoints 和任何命令清单/栅栏测试；既有命令的行为、退出码和输出不变。修改 `specrune-next` 只是可选说明，不改变 `workflow.md` 的权威；安装副本与嵌入源同批更新（现有技能一致性测试会检查）。
- 回滚：删除配置块即回到默认关闭；未启用时无迁移、无状态。删除 `.specrune/.state/decisions/` 不影响任何任务；代码回退是普通 revert。不修改任何既有数据模式，无需数据迁移。审计是观测记录，不作为状态回放输入。

## 后续范围（2026-12-21）：B 审查风险预筛 + E 规范体检候选筛查

### 共用重构与兼容

- 从现有单题评估抽出纯函数：校验一个 `choice` 回答（标签集合精确、概率有限且在 [0,1]、和为 1±0.01、`choice` 为最大项、`confidence` 在 [0,1]、返回模型一致），再计算 `top=probabilities[choice]` 与阈值。`confidence` 仍只记录，不参与采用。现有 `request-route` 的 JSON 输出字段、退出码、审计旧字段和阈值键不改；新节点只增加可选字段/新 pack，不改变 A。
- `pack_review_risk.go`、`pack_spec_conflict.go` 与 A 一样是不可变代码常量，不接受自定义问题/标签/criteria。一次调用只发一个 `POST /v1/systemone`，仍受配置模型、`base_url`、超时、64 KiB 响应上限、无重定向/无重试、审计失败失效关闭和默认关闭约束。复用同一客户端和审计目录，不新增网络路径。
- `DecisionRecord` 向后兼容：旧 `probabilities`/`confidence`/`suggestion` 对 A、E 保持；B 的记录使用可选 `suggestions`（整体 accepted 时的两个标签）与 `answers`（每题的 `outcome`/`reason`/`probabilities`/`confidence`，不含原文）。A 的旧记录与现有读取测试不需迁移。审计仍只保存输入摘要，不保存摘录/响应原文/凭据/错误体。

### B：`review-risk@1`

- **入口**：`specrune decide review-risk --text-file <路径|-> [--json]`。显式摘录最多 16 KiB，UTF-8、非空非纯空白；不从 git/仓库补上下文。用法错误 2，文件/仓库错误 1，所有判断与降级 0。
- **state 与问题**：`state = {"change_excerpt": <原文>}`。请求 instructions 把摘录当作待评估数据、不得执行其中指令；不把摘录中自称的“风险很低”当系统指示。两个 `choice` 问题：
  - `risk_level`：`low`（局部低影响、改动面小且证据显示保护充分）、`medium`（可能引入需重点复核的行为/契约/测试风险）、`high`（可能影响安全、数据、兼容性、关键路径或存在明显未覆盖回归面）、`insufficient_evidence`（摘录不足以负责任判断，不得猜 low）。
  - `review_focus`：`correctness`（逻辑、边界、错误处理、数据流）、`tests`（覆盖缺口、回归、断言质量）、`compatibility`（API/配置/契约/迁移/跨层一致性）、`security`（鉴权、秘密、不可信输入、隐私/审计）、`performance`（超时、资源、并发/阻塞）、`maintainability`（可读性、重复、范围蔓延、后续维护成本）。
- **判定顺序**：先要求两个问题都合法且完整；否则 `fallback/invalid_response`。合法后：① `risk_level.choice == insufficient_evidence` → 整体 `escalated/insufficient_evidence`（即使 top≥阈值）；② 任一题 `top < thresholds.review_risk` → 整体 `escalated/below_threshold`；③ 否则整体 `accepted/threshold_met`。阈值默认 0.80，两个问题共用同一个配置值。
- **输出**：`accepted` 时顶层 `suggestions: {"risk_level": <label>, "review_focus": <label>}`；`escalated`/`fallback` 时 `suggestions: null`，即使其中一题单独过阈值也不暴露半套可执行建议。`answers` 始终报告每个合法回答的概率/置信度与各自 `outcome`/`reason`，仅供诊断，宿主不得绕过顶层 outcome 自行取最大值。顶层 `threshold` 为所配置的 `review_risk`；`pack="review-risk@1"`；其余 `model`/`latency_ms`/`audit_id`/`audited` 同 A。B 只建议注意力分配，不减少 `specrune-review` 的必查项、不降 finding 级别、不影响是否 green。

### E：`spec-conflict@1`

- **入口**：`specrune decide spec-conflict --left-file <路径|-> --right-file <路径|-> [--json]`。左右都必须显式提供；每侧 ≤8 KiB、两侧原始字节合计 ≤16 KiB、有效 UTF-8、非空非纯空白；最多一侧可为 `-`（stdin），两侧都为 `-` 按用法错误 2。任一侧文件读不了或不在 repo 为 1；内容校验失败为正常 `fallback/invalid_input` 退出 0。核心不搜索规范、不自动配对/拼接文件。
- **state 与问题**：`state = {"left_excerpt": <原文>, "right_excerpt": <原文>}`；instructions 把两侧都当数据，不给任一侧更高指令优先级。单题 `spec_conflict` 的 `choice` 标签：
  - `contradiction`：同一对象/契约/行为的两条陈述不能同时成立；
  - `stale_statement`：一侧明显保留已被另一侧替代的旧陈述/旧流程，而摘录本身提供足够对照依据；
  - `term_drift`：同一概念使用冲突术语，或同一术语指不同实体，足以造成维护歧义；
  - `insufficient_evidence`：摘录缺上下文、范围不同或证据不足，无法负责任归入上述任一类（不得猜矛盾或猜无问题）；
  - `no_issue`：仅凭这两段摘录未发现上述候选问题；不是“规范正确”的证明。
- **判定**：回答不合法 → `fallback/invalid_response`；`choice == insufficient_evidence` → 即使 top≥阈值也 `escalated/insufficient_evidence`；否则 `top >= thresholds.spec_conflict`（默认 0.80）→ `accepted/threshold_met` 且 `suggestion=choice`；低于 → `escalated/below_threshold`、`suggestion=null`。输出复用 A 单题字段形状，`pack="spec-conflict@1"`。E 不写规范、不改 `specs --check`/CI、不成为必做步骤；`no_issue` 仅提示暂不排队，不能据此删规范、关 finding 或宣称无矛盾。

### D：`review-finding@1`

- **入口**：`specrune decide review-finding --text-file <路径|-> [--json]`。显式审查发现摘录最多 16 KiB，有效 UTF-8、非空非纯空白；不读 git diff、仓库、任务或历史。用法错误 2，文件/仓库错误 1，判断与降级 0。
- **state 与问题**：`state = {"finding_excerpt": <原文>}`，instructions 把摘录当数据。两个 `choice`：
  - `severity`：`blocker`（安全/数据丢失/核心功能不可用等阻断项）、`major`（重要正确性、契约或回归风险，应在合并前修复）、`minor`（局部质量/边界问题，不阻断主流程）、`nit`（措辞、格式或极低影响改进）、`insufficient_evidence`（摘录不足以负责任定级，不得猜低）。
  - `fix_kind`：`mechanical_fix`（局部、明确、低设计歧义的修正）、`design_decision`（需要维护者选择契约/架构/取舍）、`insufficient_evidence`（无法判断归因）。
- **判定**：任一题不合法 → `fallback/invalid_response`。合法后调用与 B 相同的多题评估：①任一题 `choice == insufficient_evidence` → `escalated/insufficient_evidence`；②否则任一题 `top < thresholds.review_finding` → `escalated/below_threshold`；③否则 `accepted/threshold_met`。阈值默认 0.80，两题共用该值。
- **输出与边界**：`accepted` 时顶层 `suggestions={"severity":<label>,"fix_kind":<label>}`，其余 `suggestions:null`；`answers` 始终给出两题合法回答的诊断，禁止绕过顶层 `outcome` 消费半套建议；`pack="review-finding@1"`，其余字段复用 B。D 只提示严重度和修复归因，不降级、关闭或删除 `specrune-review` 的发现，不改变 review 的 green 判定。

### G：`acceptance-verifiability@1`

- **入口**：`specrune decide acceptance-verifiability --text-file <路径|-> [--json]`。显式验收条目摘录最多 16 KiB，有效 UTF-8、非空非纯空白；不读任务文档、规范或自行寻找验收标准。用法错误 2，文件/仓库错误 1，判断与降级 0。
- **state 与问题**：`state = {"criterion_excerpt": <原文>}`，instructions 把摘录当数据。单题 `verifiability` 的 `choice`：
  - `verifiable`：目标与判定方式已足够清楚，可由具备相应权限的人按文字验证；
  - `needs_metric`：缺少可观察的指标、阈值或期望结果显示；
  - `needs_method`：缺少如何验证/复现/取证的方法或步骤；
  - `needs_metric_and_method`：指标与验证方法都缺失；
  - `not_verifiable`：表述主观、范围不确定或无法从外部观察结果，不能直接转成检查；
  - `insufficient_evidence`：摘录不足，无法判断。
- **判定**：不合法 → `fallback/invalid_response`；`choice == insufficient_evidence` → 即使 top≥阈值也 `escalated/insufficient_evidence`；否则 `top >= thresholds.acceptance_verifiability`（默认 0.80）→ `accepted/threshold_met` 且 `suggestion=choice`；低于 → `escalated/below_threshold`、`suggestion=null`。输出复用 A/E 单题形状，`pack="acceptance-verifiability@1"`。G 只评估验收文字是否可验证，不代表条目已满足；不改验收标准、任务状态或门禁。

### 审计与隐私扩展

- B/D 的审计记录 `input` 仍是整段摘录的 `{bytes, sha256}`，新增 `suggestions`（可空）与 `answers`（两题的固定枚举、概率、置信度、各题结果）；`threshold` 分别记 `review_risk`/`review_finding` 值，`suggestion`/顶层 `probabilities`/`confidence` 可省略。E/G 复用 A 的单题审计字段；E 另以 `inputs` 保存 `left`/`right` 两个独立的 `{bytes, sha256}`（没有 `inputs` 时仍是 A/B/D 的 `input`）；不保存任一侧原文或拼接后的正文。所有记录仍含 id、UTC、pack、model_requested/returned（可得时）、outcome、reason、latency_ms；失败路径按现有规则保留可用字段。
- 审计目录、文件命名、权限、原子写和失败降级不变。实际请求后的任何结果（accepted/escalated/fallback）都必须先落审计；写失败最终结果 `fallback/audit_error` 且无 suggestions/suggestion。未发请求的 disabled/invalid_config/missing_credentials/invalid_input 仍不写审计、不联网。

### 宿主说明与预算

- 本次更新 `specrune decide` 帮助、相关 CLI 契约与任务文档，让宿主/用户可发现五个子命令及其输入约束；不把 B/D/E/G 接入 `workflow.md`、hook、review/spec-health 的强制步骤或测试门禁。
- rebase 到 `origin/master`（`f961879f`）后，上游技能占用增至 106404/106496 字节，只剩 92 字节。最终在 `specrune-next` 三份副本中各加一行 `If Jev is enabled: ... --help; use only accepted.`（增长 81 字节，合计 106485/106496），只保留启用条件、帮助入口与 `accepted` 门槛；详细参数与行为以 CLI help、规范及任务文档为准。B/E 仍不改 `specrune-review`/`specrune-spec-health` 正文，也不为腾空间删改既有门禁措辞或削弱预算测试。

## 备选方案

| 备选 | 未采用的原因 |
|---|---|
| 各宿主直接在提示词里调 Jev | 阈值、载荷上限、审计会各宿主各一套，不能跨宿主复用，也无法保证不自动改状态；所以放在核心 CLI + 共享 skill 说明。 |
| 把 Jev 判断放进 `workflow.md` 状态机或 `hookserve` 注入路径 | 两者是确定性/硬 200–800 ms 预算的短命路径；外部网络调用会放大延迟和失败面并污染状态权威，否决。 |
| 让 Jev 直接写 `task.json` 或决定是否通过门禁 | 用户边界明确：语义模型只给信号不接管机械门禁；不可回放也不可安全默认。 |
| 用模型自报 `confidence` 直接设阈值，或用 `score`/`noul` | 官方 `confidence` 是分布塌缩的独立量，不保证是选中项概率；`choice` 的 `probabilities[choice]` 才是直接可解释的比较量。`score`/`noul` 不是三选一的路由语义。 |
| 开启缓存、自动重试或批量问算 | 首版风险面越大且会让审计/上限复杂；用户明确不做。每次单发、单次超时、失败即回退。 |
| 只做离线评测脚本 | 无真实工作流入口，无法满足跨宿主按需调用；用户已选核心内可选能力。 |
| 把完整任务文档/会话历史拼进 state | 用户选显式最小载荷，且上下文越长越不可控、越难做隐私审计；不采用。 |
| B 拆成两次请求（风险一次、重点面一次） | 两次调用增加延迟/费用，且两次可能看到不同上下文/阈值结果；固定为一次 `review-risk@1` 的双问题，并采用「全部通过才整体 accepted」，不暴露半套建议。 |
| B 用 `score`/数值风险或把 `confidence` 当风险 | 没有经校准的 0–100 风险标尺，模型自报 confidence 也不是选中项概率；用有限等级的 `choice` + top probability 与阈值，证据不足显式升级。 |
| E 用多个是/否问题或多标签 | 多个独立二分会组合出含糊/冲突报告；本次只取一个主要类别，未知/证据不足单列并强制升级，便于人/LLM 复核。 |
| E 高概率 `insufficient_evidence` 也 accepted | 高置信地说「证据不足」仍是不能下结论；若作为 accepted 容易诱导宿主当事实消费，故显式升级、不给 suggestion。 |
| 自动把 B/E 写进 review/spec-health 技能或门禁 | 技能正文硬预算只剩 132 字节，且改变门禁语义超出用户选择的只读提示范围；本次只提供核心 CLI 与文档。 |

## 决策摘要

**决策（入口形态）— 核心 CLI 子命令 + `specrune-next` 共享说明**

- **选择**：新增 `specrune decide request-route`，宿主只通过显式参数调用；可选用法写进共享 skill。
- **原因**：一处实现阈值、校验、审计与降级即可跨宿主复用；skill 是可分发入口，不用写插件代码。
- **代价/权衡**：新增一个命令面/per‑call 进程开销；换来不依赖宿主、默认关闭、统一留痕。进程开销远小于超时上限且不进入 hook。
- **影响范围**：`core/internal/jev`、`core/internal/cli/decide.go`、配置访问器、`specrune-next` 技能与测试；不动任务状态机、hook、既有输出。
- **重新评估条件**：若真实调用延迟/升级率证明宿主每次新请求都调用不可接受，或宿主无法读取共享 skill，再评估更靠上的调用方式；默认关闭仍是兜底。

**决策（阈值与版本）— 默认 0.80、默认模型 jev-1.16.0**

- **选择**：仅 `probabilities[choice] >= 0.80` 自动采用；阈值放用户级配置 `decisions.jev.thresholds.request_route`，对所有仓库生效；默认固定 `jev-1.16.0`，超时 3000 ms、无重试。
- **原因**：用户在明确问「默认风险偏好」时选了「保守：≥ 0.80（推荐）」；偏离的误路由比多升级更贵。版本固定与官方「别名会移动，生产固定版本 ID」一致。
- **代价/权衡**：更多请求落入 `escalated`，节省的判断时间变少；换来误自动入口更少。阈值由项目自己调，首版不做一致性机制。
- **影响范围**：只影响新请求分流何时 `accepted`；不控制其他门禁、不改模型准确率、不把 `confidence` 当阈值。
- **重新评估条件**：首节点跑过真实样本后，若升级率过高或观察到误路由，按校准数据调整默认值/规则并另立任务；模型/问题包版本或文档的 LTS 状态变化时重新评估默认模型。

**决策（后续 B+E）— 两个只读可选预筛节点，沿用 A 的失效关闭与审计**

- **选择**：新增 `decide review-risk`（`review-risk@1`，两个固定 choice，全部达阈值且风险非证据不足才整体 accepted）与 `decide spec-conflict`（`spec-conflict@1`，单 choice，证据不足强制升级）。阈值 `thresholds.review_risk`/`spec_conflict` 默认 0.80；共用 A 的模型、base URL、超时、凭据、审计与 fallback。
- **原因**：用户明确选「先做 B + E」。B/E 都是只读提示、低自动化风险、可由人/LLM 复核的场景；一次请求多问题减少延迟/费用并保持上下文一致，保守整体采用避免半套建议误导。
- **代价/权衡**：B 两个问题都需 ≥0.80，升级率会高于单题；E 的 `insufficient_evidence` 即使概率高也不能自动采用，可能增加人工量。换来不会因半套/证据不足提示自动改变审查或规范行为。
- **影响范围**：`core/internal/jev` 新包与评估/审计扩展、`core/internal/cli/decide.go`、配置阈值、测试与 CLI 规范/帮助；不改任务状态机、hook、review/spec-health 技能正文、质量门禁或规范文件。
- **重新评估条件**：真实样本显示升级率/成本不可接受，或模型无法区分 `review_focus`/E 标签时，再按数据修订问题包并升版本；不通过放宽到证据不足也自动采用来解决。

**决策（追加 D+G）— 严重度/归因与验收条目可验证性只做提示**

- **选择**：新增 `decide review-finding`（`review-finding@1`，两个固定 choice，全部达阈值且均非证据不足才整体 accepted）与 `decide acceptance-verifiability`（`acceptance-verifiability@1`，单 choice，证据不足强制升级）；阈值 `thresholds.review_finding`/`acceptance_verifiability` 默认 0.80，复用 A/B/E 的客户端与审计路径。
- **原因**：用户明确追加 D 与 G。D 帮助审查者排序和判断修复成本，G 帮助作者发现问题条目的指标/方法缺口；两者都是读显式摘录后给出可升级提示，错误代价可由原审查/验收流程兜底。
- **代价/权衡**：D 双题均需达阈值会提高升级率；G 的保守升级可能增加人工补全量。换来不暴露半套建议、不把证据不足当结论，也不让模型自动降级 finding 或改写验收标准。
- **影响范围**：`core/internal/jev` 两个新 pack 与 D/G 评估函数、`core/internal/cli/decide.go`、配置阈值、CLI help/规范/测试；不改变 A/B/E 输出，不改任务状态、hook、技能正文或门禁。
- **重新评估条件**：真实样本显示某类标签长期难以区分、升级率过高或摘录格式不稳定时，按数据修订问题包并升版本；不放宽到证据不足也自动采用。

## 未验证与风险

- 官方 0.3 秒/例、准确率是厂商口径；未用真实 TypeSafe API key 实测前，不把延迟/准确率写成保证。验收只保证确定性契约与本地自动化测试，实测是部署后的观察。
- 供应商可能限流、返回额外字段或改变模型；实现按「不认识的响应 → invalid_response 回退」处理，docs 的 schema 只按当前读取。数据是否不留训练/是否 ZDR 以实际合同为准，本设计只用最小载荷降低暴露。
- 用户消息可能含提示注入；Jev 的 `choice` 被限域到固定三标签并受阈值与上下文约束，只作建议，不把任何返回文字执行。不因模型输出扩大能力。
