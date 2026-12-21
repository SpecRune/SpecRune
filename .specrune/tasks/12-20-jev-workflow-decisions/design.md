# 设计：将 Jev 语义判断接入 SpecRune 工作流（首节点：新请求分流）

## 目标与边界

本设计只交付核心内的可选能力与首节点 A「新请求分流」。Jev 的返回是**建议**，不是状态机的事实来源：任务状态、`workflow.md` 路由权威、必做步骤与测试门禁都不读 Jev，也不因 Jev 改变。未启用、无凭据、超时、畸形响应或审计失败时，宿主沿现有入口继续。

明确不做：B–H 其他节点、宿主专用接入、自动采集仓库/任务/规范/会话、批量判断、缓存、自动重试、跨项目阈值同步。

## 架构与模块边界

新增一个与 CLI/状态机解耦的小包 `core/internal/jev`，由 `core/internal/cli` 的 `decide` 子命令编排：

| 位置 | 职责 |
|---|---|
| `core/internal/jev/pack_request_route.go` | 不可变的 `request-route@1` 问题包：一个 `choice` 问题、三个固定标签与版本号。 |
| `core/internal/jev/client.go` | `net/http` 客户端：默认官方 endpoint，可按配置指向 System One 兼容的第三方部署；Bearer 凭据只放请求头，单次超时、响应大小上限、无重试。 |
| `core/internal/jev/evaluate.go` | 纯函数：校验回答、按概率判定 `accepted` / `escalated` / `fallback`，不读环境、不写盘。 |
| `core/internal/jev/audit.go` | `DecisionRecord` schema 与原子写 `.specrune/.state/decisions/<id>.json`。 |
| `core/internal/cli/decide.go` | `specrune decide request-route` 入口：读显式文本、读配置、查环境凭据、调用、写审计、输出 JSON/文本。 |
| `core/internal/specrune/config.go` | 新增读取 `decisions.jev` 的配置访问器与默认值；不改既有访问器行为。 |
| `core/internal/specrune/assets/skills/specrune-next/SKILL.md` | 增加可选使用说明；同批同步安装副本 `.agents/skills/specrune-next/SKILL.md`。 |

不修改 `core/internal/specrune/workflow.go` 的 `DeriveWorkflowStatus*` / `BuildBreadcrumb`，不修改 `core/internal/cli/hookserve.go` 的任何方法，不碰 `task.json`。新增代码只用 Go 标准库，不引入新依赖，也不新增插件/宿主侧接入。

## 数据流（一次入口调用）

1. 宿主动手把**本轮用户消息的显式摘录**写入 stdin（或 `--text-file <path>`）并调用 `specrune decide request-route --text-file - [--has-active-task] [--json]`。入口不扫仓库、不读 `.specrune/tasks/**`、不读会话记录、不读 PRD/规范；`--has-active-task` 是调用方提供的布尔事实，核心不据此读或改任务。
2. 入口先读配置。`decisions.jev.enabled` 缺省为 `false`：直接输出 `fallback` / `disabled`，**不读取凭据、不开网络、不写审计**。配置存在但非法：`fallback` / `invalid_config`，同样不开网络。
3. 仅在启用且配置合法时，读环境变量 `TYPESAFE_API_KEY`。空或缺失：`fallback` / `missing_credentials`，不开网络；凭据不写入配置文件、载荷、日志、审计或 stdout。
4. 校验显式文本：按原始 UTF-8 字节计，非空且 ≤ 16 KiB（含边界）；空、纯空白、非法 UTF-8、超限：`fallback` / `invalid_input`，不开网络。文本不做任何自动拼接或截断。
5. 构造单题请求：`state = {"user_message": <原文>, "has_active_task": <bool>}`，`model = 配置的固定版本（默认 jev-1.16.0）`，`questions = request-route@1` 的固定问题。除此之外不发送任何字段。
6. 向 `base_url` 对应的 System One endpoint 发一次 POST（默认 `https://api.typesafe.ai/v1/systemone`）。默认总超时 3000 ms（配置可调 100–30000 ms），不自动重试；HTTP 非 2xx、超时、网络错误、响应 > 64 KiB、非 JSON 或结构不合法都是 `fallback`，分别用可区分的 `reason`。不跟随重定向，避免把 Authorization 带离目标站点。
7. 校验 `answers.request_route`：`choice` 只能是三个标签之一；`probabilities` 恰含三标签、每个为 [0,1] 的有限数、总和在 1±0.01；`choice` 是概率最大的标签；`confidence` 为 [0,1] 有限数；返回的 `model` 必须等于请求的版本。任一不满足：`fallback` / `invalid_response`。`confidence` 只记录，**不用于路由**。
8. 用 `top = probabilities[choice]` 与阈值比较（默认 0.80，见配置）：`top >= threshold` 且上下文不矛盾 → `accepted` 并带 `suggestion=choice`；`top < threshold` → `escalated` / `below_threshold`；`suggestion=continue_task` 但 `has_active_task=false` → `escalated` / `context_conflict`。只有 `accepted` 有非 null 的 `suggestion`。
9. 对**实际发出请求**的每条路径（含 `accepted`、`escalated`、各网络/解析失败），先原子写一条审计记录，再输出结果。审计写不成：输出改为 `fallback` / `audit_error`、`suggestion=null`、`audited=false`，不采用任何自动路由。
10. 打印结果后退出 0。`--json` 只影响 stdout 编码（单行 JSON，schema 见下），不改变退出码；无 `--json` 输出同信息的可读文本。用法错误（缺子命令、缺 `--text-file`）沿用 CLI 约定退出 2；不在 repo 或输入文件读不了退出 1。这些错误不调用 Jev。

## 配置契约

`.specrune/config.yaml` 的新块（沿用现有自定义 YAML 子集的解析）：

```yaml
decisions:
  jev:
    enabled: true              # 缺省 false；只有显式 true 才可能联网
    model: jev-1.16.0          # 缺省；必须是带版本号的 ID，拒绝 jev-latest / jev-preview 等别名
    base_url: https://api.typesafe.ai  # 缺省官方地址；可填第三方 System One 兼容部署的根地址
    timeout_ms: 3000           # 缺省 3000；100–30000
    thresholds:
      request_route: 0.80      # 缺省 0.80；[0,1] 有限数，仅此项目生效
```

- 默认模型选 `jev-1.16.0`：研究时（2026-12-20）官方 Models 页把它列为 1.16 LTSafe（自 2026-12-16 起 24 个月），并建议生产固定版本 ID（<https://docs.typesafe.ai/models>）。文档会变，实现前由测试只约束「拒绝别名、返回模型必须等于请求模型」，不依赖价格表。
- 缺省值是安全默认：整块缺失即关闭；`enabled: false` 时不解析其余字段也不联网。非法类型、越界数值、非法模型格式、`enabled` 非 bool 均为 `invalid_config` 回退，不开网络。
- `base_url` 必须是不含用户名/密码、query 或 fragment 的 `http(s)` 绝对 URL；允许自托管的 `http`。可传 origin、路径前缀、以 `/v1` 结尾的版本前缀，或已包含 `/v1/systemone` 的完整 endpoint；客户端会归一化到唯一一次 `POST …/v1/systemone`。`TYPESAFE_API_KEY` 会发送到配置的地址，因此只能填写受信任的部署；内嵌凭据不得写入 URL。
- 阈值只从项目配置读，不接受本轮命令行/环境变量覆盖；同一项目内一致，首版不做跨项目同步。阈值只用于选择概率，不用于 `confidence`。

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
- 绝不写：`TYPESAFE_API_KEY`、Authorization 头、原始请求/响应体、异常堆栈或可能含原文的错误文本。固定枚举的 `reason` 足够排查，详细日志由调用方自己的宿主日志决定（不得复制凭据）。
- 先写审计、后向 stdout 发布可采用的 `accepted`：写失败就降为 `audit_error`。崩溃时可能只有审计文件而宿主没拿到输出（安全侧）；不会出现宿主拿到 accepted 而没有审计的路径。

## 失败、隐私与回滚

- 一切依赖失败**失效关闭**：不猜、不重试、不把模型部分结果当 accepted。没有请求就没有审计；实际请求后的失败要有审计或 `audit_error` 结果。启动成本为零：默认关闭不读取凭据、不联网、不创建目录。
- 只发调用方显式提供的 ≤16 KiB 文本与 bool，不隐式扩充。用户消息可能本身含敏感信息：由调用方负责选择摘录；核心不主动采集，审计不存原文，只能减少留存不能替代数据治理。响应中的任何内容都只是数据，不执行其文字。
- 兼容：新增根命令 `decide` 与 `--json` 分支须同步 `core/internal/cli/help_test.go`、`core/internal/cli/json_style_test.go` 的 checkpoints 和任何命令清单/栅栏测试；既有命令的行为、退出码和输出不变。修改 `specrune-next` 只是可选说明，不改变 `workflow.md` 的权威；安装副本与嵌入源同批更新（现有技能一致性测试会检查）。
- 回滚：删除配置块即回到默认关闭；未启用时无迁移、无状态。删除 `.specrune/.state/decisions/` 不影响任何任务；代码回退是普通 revert。不修改任何既有数据模式，无需数据迁移。审计是观测记录，不作为状态回放输入。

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

## 决策摘要

**决策（入口形态）— 核心 CLI 子命令 + `specrune-next` 共享说明**

- **选择**：新增 `specrune decide request-route`，宿主只通过显式参数调用；可选用法写进共享 skill。
- **原因**：一处实现阈值、校验、审计与降级即可跨宿主复用；skill 是可分发入口，不用写插件代码。
- **代价/权衡**：新增一个命令面/per‑call 进程开销；换来不依赖宿主、默认关闭、统一留痕。进程开销远小于超时上限且不进入 hook。
- **影响范围**：`core/internal/jev`、`core/internal/cli/decide.go`、配置访问器、`specrune-next` 技能与测试；不动任务状态机、hook、既有输出。
- **重新评估条件**：若真实调用延迟/升级率证明宿主每次新请求都调用不可接受，或宿主无法读取共享 skill，再评估更靠上的调用方式；默认关闭仍是兜底。

**决策（阈值与版本）— 默认 0.80、默认模型 jev-1.16.0**

- **选择**：仅 `probabilities[choice] >= 0.80` 自动采用；阈值放项目配置 `decisions.jev.thresholds.request_route`，不跨项目同步；默认固定 `jev-1.16.0`，超时 3000 ms、无重试。
- **原因**：用户在明确问「默认风险偏好」时选了「保守：≥ 0.80（推荐）」；偏离的误路由比多升级更贵。版本固定与官方「别名会移动，生产固定版本 ID」一致。
- **代价/权衡**：更多请求落入 `escalated`，节省的判断时间变少；换来误自动入口更少。阈值由项目自己调，首版不做一致性机制。
- **影响范围**：只影响新请求分流何时 `accepted`；不控制其他门禁、不改模型准确率、不把 `confidence` 当阈值。
- **重新评估条件**：首节点跑过真实样本后，若升级率过高或观察到误路由，按校准数据调整默认值/规则并另立任务；模型/问题包版本或文档的 LTS 状态变化时重新评估默认模型。

## 未验证与风险

- 官方 0.3 秒/例、准确率是厂商口径；未用真实 `TYPESAFE_API_KEY` 实测前，不把延迟/准确率写成保证。验收只保证确定性契约与本地自动化测试，实测是部署后的观察。
- 供应商可能限流、返回额外字段或改变模型；实现按「不认识的响应 → invalid_response 回退」处理，docs 的 schema 只按当前读取。数据是否不留训练/是否 ZDR 以实际合同为准，本设计只用最小载荷降低暴露。
- 用户消息可能含提示注入；Jev 的 `choice` 被限域到固定三标签并受阈值与上下文约束，只作建议，不把任何返回文字执行。不因模型输出扩大能力。
