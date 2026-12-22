# 实施清单：Jev 语义判断节点（A + B/E）

## 开始前检查

- [x] 读 `prd.md`、`design.md` 与 `task list-context jev-workflow-decisions`；确认状态仍为 planning，未 `task start` 不写产品代码。
- [x] 确认基线：`cd core` 后 `go test ./internal/cli ./internal/specrune`（只读基线）。当前仓库可构建后再改；不要用真实 `TYPESAFE_API_KEY` 跑测试。
- [x] 查 `core/internal/cli/cli.go:98` 的 `App.Run` 分派与相邻 `case`、`help_test.go` / `json_style_test.go` 的登记方式，再按现有模式接入；新增的每条 `--json` 声明都要有 reader 且早返回 `printJSON`。在所有 `requireRepo` 之前做用法校验（缺 `--text-file` 等归 2）。
- [x] 确认本任务不改 `workflow.md`、`workflow.go` 的 `DeriveWorkflowStatus*` / `BuildBreadcrumb`、`hookserve.go`、`task.json`、插件目录；不要新建子任务。

## 实施顺序

### 1. 配置与默认值（先写测试）

- [x] 在 `core/internal/specrune/config.go` 的新增访问器读取 `decisions.jev.{enabled,model,timeout_ms,thresholds.request_route}`，默认分别 `false`、`jev-1.16.0`、`3000`、`0.80`。整块缺失等于默认关闭；`enabled:false` 时不因其他字段非法而开网络。模型必须是 `jev-x.y.z` 版本 ID（拒绝 `jev-latest`/`jev-preview` 别名）；timeout 100–30000；阈值 [0,1] 有限数；仅接受明确布尔、integer/Number 与 number。非法配置返回可区分的 invalid_config，不 panic、不泄漏值。
- [x] 不改已有访问器/配置解析语义；为缺失、全默认、显式值、错类型、越界、别名各加表驱动测试（建议 `core/internal/specrune/jev_config_test.go`）。

### 2. 纯评估与问题包

- [x] 新建 `core/internal/jev/pack_request_route.go`：导出常量 pack/version `request-route@1` 和三个标签 `answer` / `continue_task` / `new_task_or_brainstorm`；构造的 `questions.request_route` 是单题 `choice`，criteria 按 design 的中文判据或等价英文，instructions 把 `state.user_message` 视作数据。包内构建不可变，不接受外部 criteria。
- [x] 新建 `core/internal/jev/evaluate.go` 的纯函数（输入已解析的 answer、threshold、has_active_task）。实现：`top=probabilities[choice]`，`>=` 接受；`<` 为 escalated/below_threshold；choice=continue_task 且 has_active_task=false 为 escalated/context_conflict；invalid_response 的校验都在这里枚举（标签集合精确、有限数、和为 1±0.01、choice 最大、confidence [0,1]、model 等）。`confidence` 绝不参与阈值判断。
- [x] 单测必须覆盖：恰好 `top==threshold` 的 accepted 边界、`top<threshold`、0/1、和容差边界、缺/多标签、NaN/负值、choice 非最大、context conflict（即使 top>=阈值也 escalate）、低置信但 top 高仍按 top 走、没有 accepted 的 escalated/fallback 均 `suggestion=null`。

### 3. HTTP 客户端与请求

- [x] 新建 `core/internal/jev/client.go`：常量 endpoint `https://api.typesafe.ai/v1/systemone`，一次 POST，body 仅 `state`（`user_message` 原文 + `has_active_task` bool）、`model`、`questions`。头只加 `Authorization: Bearer <TYPESAFE_API_KEY>` 与 Content-Type；不让凭据落进 URL/body。`http.Client` 设上下文总超时（配置值）、`CheckRedirect` 返回 `http.ErrUseLastResponse`、读响应体 `io.LimitReader` 64 KiB、非 2xx 与超时/网络错误分类，无重试（一个请求仅一次）。
- [x] 测试用 `httptest.NewServer` 或注入 `RoundTripper`，不要真实联网：断言请求方法/固定路径/headers/请求 JSON 只有允许字段且文本逐字节不变；401/429/500、超时（server 阻塞并 `ctx.Done`）、无效 JSON、超出大小、model 回包不等、缺答案都只产生对应 fallback reason；请求次数始终 1（无重试）。

### 4. 审计

- [x] 新建 `core/internal/jev/audit.go`：`DecisionRecord` 字段与 design 审计契约一致，`id` = UTC 时间戳 + 16 hex 随机串；用 `core/internal/specrune` 的 `WriteFileAtomic` 写 `.specrune/.state/decisions/<id>.json`（先确保目录 0700）；一次一文件不覆盖，权限 0600 尽力设置。
- [x] 只存 `input: {bytes, sha256}`，绝不把原文或 `TYPESAFE_API_KEY` 写入。失败的响应也写 outcome/reason/id/latency；若写文件返回错误，编排层必须把最终输出改 `fallback/audit_error`、`suggestion:null`、`audited:false`。
- [x] 测试：序列化后搜不到原文、key、Authorization；JSON 可反解；两次调用有不同 id 且都保留；写失败注入返回 audit_error 且 cannot accepted；确认目录位于 `.specrune/.state`（已忽略，不碰任务 docs）。

### 5. CLI 入口与编排

- [x] 新建 `core/internal/cli/decide.go`，按 `core/internal/cli/cli.go:98` 的 `App.Run` switch 相邻 case 模式加根命令 `decide` 和其子命令 `request-route`（未知子命令/缺 `--text-file` 用法错误 2）。参数只有 `--text-file <path|->`、`--has-active-task`、`--json`；不接受命令行阈值/模型/endpoint/文本内容参数。`--text-file -` 读 stdin；以原始字节读，先做 UTF-8、非空白、≤16 KiB，超限/空为 fallback invalid_input 且不联网。缺文件/非 repo 走常规 1。退出码：所有 accepted/escalated/fallback 为 0；用法 2。
- [x] 编排顺序严格按 design 10 步：配置（enabled 早退）→ 凭据 → 输入校验 → 请求 → 回答校验 → 阈值 → 审计 → 输出。不得提前读 env 或建 `.state`。可注入 clock/reader/env/client/audit 用于测试；默认从 `os.Getenv("TYPESAFE_API_KEY")`、`specrune.LoadConfig(repoRoot)` 取。`--json` 走 `printJSON`（不调 `a.ui()`），文本分支输出同样字段的可读版；两种模式同 outcome。
- [x] 补 `core/internal/cli/decide_test.go`：临时 repo `.specrune/config.yaml` + 假 server/注入 client；覆盖 disabled 无网络无凭据无审计、missing key、invalid config、invalid input 边界（16 KiB 含，多1字节回退）、high accepted 带 suggestion、below threshold escalated 无 suggestion、context conflict、timeout/http/invalid/audit_error、文本/json 等价、退出码。断言 accepted 前已有审计文件。
- [x] 更新 `core/internal/cli/cli.go` 的帮助文本与根命令清单/常量；在 `core/internal/cli/help_test.go` 和 `core/internal/cli/json_style_test.go` 的 checkpoints 增对应条目（只增不改旧条目）。若命令清单/指针栅栏测试要求新行，按测试指定的名登记 `decide`。

### 6. 宿主说明（`specrune-next`）

- [x] 改 `core/internal/specrune/assets/skills/specrune-next/SKILL.md`，同批同步 `.agents/skills/specrune-next/SKILL.md`（内容必须一致）。在既有路由说明前/旁加短的「可选的 Jev 新请求分流（仅在 `.specrune/config.yaml` 的 `decisions.jev.enabled` 为 true 时尝试）」小节：
  - 仅用本轮用户消息原文（不附仓库/任务/会话），以 stdin 调 `specrune decide request-route --text-file - --json`，已有绑定任务才传 `--has-active-task`。
  - 只有 `outcome=accepted` 可把 `suggestion` 映射到 `answer`→普通回答、`continue_task`→继续当前任务、`new_task_or_brainstorm`→新建任务或 brainstorm；`escalated` 交宿主 LLM/用户，`fallback`/命令失败沿用现有入口。都不自动改任务状态。
  - 不在 hook 注入路径、不自行调用 Jev HTTP、不读/发规范或任务文档。`workflow.md` 仍是路由权威，此段不重写已有编号序列。
- [x] 不新增宿主插件文件；跑 `workflow_consistency_test` / 技能资产一致性相关测试，确认嵌入源与安装副本相同且既有断言未破。

### 7. 收尾验证

- [x] 在 `core`：`gofmt -l ./internal/jev ./internal/cli ./internal/specrune` 无输出；`go test ./internal/jev ./internal/cli ./internal/specrune`；`go test ./...` 全绿（若环境有 `go vet` 也跑）。
- [x] 手工可观察验证（不填真实 key）：临时 repo `tmp/.specrune/config.yaml`，默认配置运行 `specrune decide request-route --text-file - --json` 应 exit 0 + `outcome:"fallback"` `reason:"disabled"`，无 `.state/decisions` 文件、无网络；仅配置 `enabled:true` 且不设 `TYPESAFE_API_KEY` 得 `missing_credentials` 且无审计文件。
- [x] 用假 HTTP server 的集成测试证明成功路径与审计可读（不要为了手工验证加 endpoint flag）；如要真实冒烟，先确认环境有用户自己的 `TYPESAFE_API_KEY`，只发送非敏感示例，不把输出 key 写入任何文件。没有凭据就记录未执行，不跳过自动化测试。
- [x] 自查验收 5 项逐项有测试证据；`git diff --stat` 确认不含 `.specrune/.state`、凭据、临时文件；更新任务记录但不改状态为 done（等待用户/宿主流程）。

## 高风险文件、回滚点

- `core/internal/cli/cli.go` 的 `App.Run` switch 与 `help_test.go` / `json_style_test.go` 的 checkpoint 表：改错会让所有 CLI 帮助/JSON 栅栏大面积红。只按相邻模式加一个 case 与一条 checkpoint，不改旧条目；失败就 revert 此文件再照新测试重做。
- `core/internal/specrune/assets/skills/specrune-next/SKILL.md` 与其安装副本：现有 `workflow_consistency_test.go` 对编号与固定措辞有断言；新增小节不要增加/改动已有编号步骤，两个副本同批改，否则技能一致性测试红。
- 新配置访问器/路径：不改旧 config 默认；不要对调用方可控字符串拼接任意路径。审计目录只由 repoRoot + `.specrune/.state/decisions` 得到；文本只读用户显式给的 path 或 stdin，不读其他文件。
- 网络测试：永远注入假 server/transport，禁止测试读取真实环境变量 `TYPESAFE_API_KEY`；超时测试用 context/阻塞 channel，不用长 sleep。若 env 污染导致间歇失败，测试显式清空 env。
- 回滚：整体 revert 上述新增文件与两处文本改动即可，无数据迁移、无 schema 变更。运行后回滚只需把 `decisions.jev.enabled` 置 false 或删该块；`.specrune/.state/decisions/` 可安全删除，不影响任务。

## Follow-up（2026-12-21）：第三方 System One 兼容部署

- [x] `core/internal/specrune/jev_config.go` 的 `JevSettings` 增加 `BaseURL`，读取可选 `decisions.jev.base_url`，默认 `https://api.typesafe.ai`；只接受不含 userinfo/query/fragment 的 `http(s)` 绝对 URL，统一去掉末尾 `/`。`enabled:false` 时仍忽略其余字段，非法值返回 `invalid_config` 且不泄漏原值。
- [x] `core/internal/jev/client.go` 增加 `EndpointForBaseURL` 与 `NewClientForBaseURL`，兼容 origin、路径前缀、`/v1` 结尾及完整 `/v1/systemone`；`core/internal/cli/decide.go` 把 `settings.BaseURL` 注入生产客户端，测试注入仍可覆盖。保留单次 POST、无重定向、64 KiB 上限和 Bearer 仅入 Authorization。
- [x] 扩展 `jev_config_test.go`、`client_test.go`、`decide_test.go`：合法 HTTP(S) origin/路径/trailing slash/version/full endpoint，非法 scheme/相对地址/userinfo/query/fragment 无副作用，配置路径前缀后 CLI 实际请求目标路径且审计成功。

## Follow-up（2026-12-21）：B 审查风险预筛 + E 规范体检候选筛查（已实施）

### 1. 配置与兼容（先写测试）

- [x] `core/internal/specrune/jev_config.go`：`JevSettings` 增加 `ReviewRiskThreshold`、`SpecConflictThreshold`，读取 `thresholds.review_risk`、`thresholds.spec_conflict`，缺省均 0.80、各自 [0,1] 有限数；错误归到对应字段的 `invalid_config` 且不泄漏值。`enabled:false` 仍忽略全部其他字段；现有 `request_route` 阈值与 base_url/model/timeout 行为不变。
- [x] `jev_config_test.go` 表驱动覆盖：只配置旧 request_route 时两新阈值默认 0.80；分别显式覆盖；负数/>1/非数/字符串/布尔拒绝；disabled 下非法新阈值仍忽略；三个阈值互不影响；现有配置测试不回归。

### 2. 评估重构与问题包

- [x] `core/internal/jev/evaluate.go`：抽出可复用的单题回答校验/阈值评估纯函数，保持 A 的 `EvaluateRequestRoute` 行为、错误分类、边界（top==threshold 接受、confidence 不参与、概率和容差）不变。新增 B 的多回答评估与 E 的单题调用路径；模型一致性/结构非法仍 `fallback/invalid_response`，不 panic。
- [x] `pack_review_risk.go`：不可变 `review-risk@1`，`state` 只含 `change_excerpt`；两题 `risk_level`（low/medium/high/insufficient_evidence）与 `review_focus`（correctness/tests/compatibility/security/performance/maintainability），criteria 与 design 一致，instructions 将摘录视为数据。`pack_spec_conflict.go`：不可变 `spec-conflict@1`，`state` 只含 `left_excerpt`/`right_excerpt`；单题 `spec_conflict`（contradiction/stale_statement/term_drift/insufficient_evidence/no_issue），两侧都视作数据。不接受调用方自定义问题/标签。
- [x] 评估单测覆盖：B 两题均恰好等于阈值 accepted；任一低于阈值整体 escalated/below_threshold 且无 suggestions；risk_level=insufficient_evidence 即使概率高仍 escalated/insufficient_evidence；缺一题/多标签/概率非法/confidence 非法/model 不符 invalid_response；合法但低 confidence 且两题 top 高仍 accepted。E top==threshold 接受；低阈值升级；insufficient_evidence 高概率也升级；no_issue 达阈值 accepted；非法回答/标签全部拒绝。

### 3. 审计与输出

- [x] `core/internal/jev/audit.go`：`DecisionRecord` 增加向后兼容可选字段，B 记录保存 `suggestions`（整体 accepted 才有）与 `answers`（两题 outcome/reason/probabilities/confidence，无原文），`threshold` 为 review_risk；E 保存可选 `inputs.left/right` 两个独立 `{bytes,sha256}`（及 A 的单题旧字段），不写两侧正文/响应/凭据/错误体。A 旧审计 JSON 形状不变。更新序列化/失败注入测试，确保 B/E 的原文/key/Authorization 都不出现在审计。
- [x] `core/internal/cli/decide.go` 输出：A 完全不变；B accepted 时顶层 `suggestions` 两标签，escalated/fallback 为 null，且任何情况都带合法 `answers` 诊断（无回答则省略/null）；E 复用 A 的 `suggestion`/`probabilities`/`confidence` 单题形状。`pack` 分别 `review-risk@1`/`spec-conflict@1`，audit_error 必须清空所有建议。文本与 `--json` 展示同结果。

### 4. CLI 入口与测试

- [x] `decide.go` 增加 `review-risk --text-file <path|-> [--json]`：原始字节校验 ≤16 KiB、有效 UTF-8、非空非纯空白；不接受阈值/model/base_url 命令行覆盖。`spec-conflict --left-file <path|-> --right-file <path|-> [--json]`：两侧必填，每侧 ≤8 KiB、总字节 ≤16 KiB、有效 UTF-8、非空非纯空白；两侧都为 `-` 用法错误 2，只有一侧 `-` 合法；缺文件/非 repo 退出 1，内容校验失败 fallback/invalid_input 退出 0。
- [x] `decide_test.go` 用临时 repo + httptest 覆盖：B/E disabled、missing key、invalid config、invalid input（含 B 16 KiB+1、E 单侧 8 KiB+1/合计 16 KiB+1/空白/非法 UTF-8/双 stdin）零网络零审计；B accepted 输出两个 suggestions 且审计两回答无原文；B 一题低阈值/风险证据不足 escalated 无 suggestions；E contradiction/no_issue accepted，insufficient_evidence 高概率 escalated 无 suggestion；非法响应 fallback；超时/HTTP/审计失败；配置 base_url 路径前缀实际命中 `/prefix/v1/systemone`；文本/json/退出码。始终清理 `TYPESAFE_API_KEY`，不调用真实 Jev。

### 5. 文档、帮助与契约

- [x] 更新 `core/internal/cli/cli.go` 的 decide 帮助、`help_test.go`/`json_style_test.go` 相关 checkpoint（只加不删旧）；同步 `.specrune/spec/core/cli-command-surface.md`、`.specrune/spec/cli-contract.md` 中 decide 子命令/参数/退出码/JSON 形状与配置阈值示例；如目录/资产测试有登记再同步对应结构文档。
- [x] **不改** `.agents/skills/**/SKILL.md` 正文（全局硬预算仅余 132 字节）且不删既有门禁规则；记录这是明确取舍。B/E 仍仅只读提示，不改 workflow/hook/task/specs，也不新增插件代码。
- [x] 更新任务 `prd.md`/`design.md`/`implement.md` 勾选与验证记录；不要用真实 key 或把临时文件/`.state` 纳入提交。

### 6. 验证与交付

- [x] 在 `core` 运行 `gofmt -l ./internal/jev ./internal/cli ./internal/specrune` 无输出、`go vet ./...`、`go test ./internal/jev ./internal/cli ./internal/specrune`、最终 `go test ./... -count=1 -timeout 20m`；运行 `go run ./cmd/specrune specs --check` 与 `git diff --check`。
- [x] 自查 PRD 新增 3 条验收及 A 旧行为均有自动化证据；确认技能文档总字节未变且一致性测试绿；检查 `git status` 只含本任务文件。
- [x] 提交 B/E 与规划文档（中文 conventional commit），push `feat/12-20-jev-workflow-decisions`，更新 PR #204 描述（新增 B/E、验证、未真实调用与技能预算取舍），向用户报告；不合并 PR。

## 后续：本地 Magpie 兼容性修复（2026-12-21）

- [x] 复现并定位本地 Magpie 实测阻塞：网关不接受默认裸版本 `jev-1.16.0`，只接受 provider 限定的 `typesafe/jev-latest` 并返回具体 `jev-1.14.0`；原配置正则拒绝别名、原评估器要求返回模型与请求字面相同、原 CLI 在无 key 时提前回退。
- [x] `decisions.jev` 新增 `api_key_required`（缺省 `true`，保持官方服务安全默认）；仅显式 `false` 时允许缺少/空白 `TYPESAFE_API_KEY`，此时不发送 `Authorization`，非空凭据仍发送 Bearer。模型接受裸固定版本及 provider 限定的固定版本或 `latest` 别名；最新别名必须由响应解析为具体 `jev-x.y.z`，固定版本仍须同版本，错误版本、别名回显、预览版或畸形模型名回退 `invalid_response`。审计同时记录请求别名与实际返回版本。
- [x] 增补配置、客户端无凭据请求、A/B/E 模型匹配与 CLI 三子命令兼容测试；同步 `decide` 帮助、Jev 配置契约、环境变量契约、`design.md` 与本记录。未改技能文档，未新增依赖。
- [x] 验证：gofmt 无输出、`go vet ./...`、`golangci-lint run ./...` 0 issues、`go run ./cmd/specrune specs --check`（57 文件 / 789.1 KB / 87 示例）、`git diff --check`、`go test ./... -count=1 -timeout 20m`（3045 passed / 11 packages）。
- [x] 构建临时二进制对本地 Magpie（`http://127.0.0.1:3425/v1`，`model: typesafe/jev-latest`，`api_key_required: false`，未设置 `TYPESAFE_API_KEY`）实测：A 三例均 accepted（answer / continue_task / new_task_or_brainstorm）；B 高风险变更 accepted（high + security），低风险文案 accepted（low + maintainability）；E 认证矛盾 accepted（contradiction 0.87），一致文本为 escalated/below_threshold（no_issue 0.74，保守不采用）。7 次调用全部 exit 0、audited=true，审计请求模型为 `typesafe/jev-latest`、实际返回 `jev-1.14.0`。临时目录已清理，未调用需付费的真实 key。

## Follow-up（2026-12-21）：D 审查发现严重度/归因 + G 验收条目可验证性（已实施）

### 1. 配置、问题包与评估

- [x] `core/internal/specrune/jev_config.go`：新增 `DefaultJevReviewFindingThreshold`/`DefaultJevAcceptanceVerifiabilityThreshold=0.80`，`JevSettings` 增加 `ReviewFindingThreshold`/`AcceptanceVerifiabilityThreshold`，解析独立可选阈值 `thresholds.review_finding`/`thresholds.acceptance_verifiability`（[0,1] 有限数，非法使配置失效且不回显值，disabled 下忽略）。`jev_config_dg_test.go` 覆盖默认、显式、独立、边界、非法与关闭状态。
- [x] `core/internal/jev/pack_review_finding.go`：不可变 `review-finding@1`，`state` 仅 `finding_excerpt`，两个 `choice`：`severity`（blocker/major/minor/nit/insufficient_evidence）与 `fix_kind`（mechanical_fix/design_decision/insufficient_evidence）；instructions 将摘录视为数据。导出 `ReviewFindingSeverityLabels()`/`ReviewFindingFixKindLabels()`/`NewReviewFindingRequest`。
- [x] `core/internal/jev/pack_acceptance_verifiability.go`：不可变 `acceptance-verifiability@1`，`state` 仅 `criterion_excerpt`，单题 `verifiability`（verifiable/needs_metric/needs_method/needs_metric_and_method/not_verifiable/insufficient_evidence）；只评估文字是否可验证。导出 `AcceptanceVerifiabilityLabels()`/`NewAcceptanceVerifiabilityRequest`。
- [x] `core/internal/jev/evaluate.go`：抽 `evaluateMultiChoiceResponse`（B/D：任一题 `insufficient_evidence` → `escalated/insufficient_evidence`；否则任一题低于阈值 → `escalated/below_threshold`；全部通过 → `accepted/threshold_met` + `suggestions`）与 `evaluateSingleSuggestionResponse`（E/G）；新增 `EvaluateReviewFindingResponse`/`EvaluateAcceptanceVerifiabilityResponse`，保留 A/B/E 行为与 API。`evaluate_dg_test.go` 覆盖两题阈值边界、低置信、任一证据不足、provider 别名解析、非法响应与 G 全部标签。

### 2. CLI、审计与文档

- [x] `core/internal/cli/decide.go`：增加 `review-finding --text-file <path|-> [--json]` 与 `acceptance-verifiability --text-file <path|-> [--json]`；新增子命令注册、usage/help、switch 与 `cmdDecideReviewFinding`/`cmdDecideAcceptanceVerifiability`；复用原 runner 的不可用/输入/凭据/网络/审计降级与退出码。D 输出 `suggestions`（全部通过才非空）+ `answers` 诊断，按 pack 选择标签映射；G 输出单题 `suggestion`/`probabilities`/`confidence`；`decideProbabilityLabels` 增加 G。
- [x] `core/internal/cli/cli.go` 根帮助与 `decide` 帮助同步五条命令；`json_style_test.go` 登记两个新 `--json` 分支并把 `jsonGate` 计数更新为 49、`jsonRead` 6、总 55；`help_test.go`/`decide_test.go` 增补 help 与用法错误断言。
- [x] 测试：`core/internal/cli/decide_dg_test.go` 覆盖 D/G accepted 请求形状与审计、无原文无 key、低阈值/证据不足/非法响应/审计失败、disabled/missing-key/invalid-input 零网络零审计、文本输出；`decide_compat_test.go` 扩展 provider 别名无 key 场景到 D/G。始终用 httptest/假 server，不读取真实 `TYPESAFE_API_KEY`。
- [x] 同步 `.specrune/spec/core/cli-command-surface.md`（在 24576 B 预算内，24571 B）、`.specrune/spec/cli-contract.md`、`core/internal/cli/cli.go` 帮助及任务 `prd.md`/`design.md`/`implement.md`；不改技能正文、workflow/hook/任务状态或机械门禁。

### 3. 验证与交付

- [x] 定向测试：`go test ./internal/jev ./internal/specrune ./internal/cli -run 'Test(JevSettings|Evaluate|Client|Decide|ReviewFinding|Acceptance|JSONCheckpoint|Every.*Help|Root)' -count=1`（524 passed in 3 packages）；`go test ./internal/specrune -count=1`（1330 passed）。
- [x] 最终质量门禁（2026-12-21）：`gofmt -l` 无输出、`go vet ./...` 通过、`golangci-lint run ./...` 0 issues、`go test ./... -count=1 -timeout 20m` 全部 package ok、`specs --check` 通过（57 文件 / 789.1 KB / 11422 行 / 87 示例，无悬空引用）、`git diff --check` 无输出。
- [x] 本地 Magpie（`http://127.0.0.1:3425/v1`，0.1.6157）无 `TYPESAFE_API_KEY`、配置 `enabled: true` / `model: typesafe/jev-latest` / `api_key_required: false` 的临时二进制真实调用 D/G（2026-12-21 16:59）：
  - D `review-finding`：拼写错误摘录 → `accepted/threshold_met`，`severity=nit`（0.97）、`fix_kind=mechanical_fix`（1.00），CLI latency 1834 ms；JWT 签名绕过摘录 → `accepted`，`severity=blocker`（1.00）、`fix_kind=mechanical_fix`（0.88），latency 312 ms；信息不足摘录 → `escalated/insufficient_evidence`，`suggestions=null`，latency 366 ms。均退出 0。
  - G `acceptance-verifiability`：可测量登录验收条目 → `accepted/threshold_met`，`verifiable`（0.98），latency 472 ms；模糊“fast and user-friendly” → `escalated/below_threshold`，最高 `not_verifiable` 0.52，latency 311 ms；“See the attached design document…” → `escalated/below_threshold`，最高 `not_verifiable` 0.46，latency 291 ms。均退出 0。
  - 6 次调用均生成 `.specrune/.state/decisions/*.json` 审计（`model_requested=typesafe/jev-latest`、`model_returned=jev-1.14.0`，仅输入 bytes/sha256，不含原文或凭据）；Magpie `/v1/magpie/usage/requests` 对应 6 条 `provider=typesafe`、`req=typesafe/jev-latest`、`served=jev-1.14.0`、`status=200` 记录，证实请求经 Magpie 转发。临时目录在仓库外，测试后清理。
- [x] 已提交并推送实现（`48e0b9a1`），更新 PR #204 描述，向用户报告；不合并 PR。

### 4. Jev 配置改为仅用户全局（2026-12-22）

- [x] `core/internal/specrune/user_config.go`：新增 `UserConfig`、`UserConfigPath`（`os.UserHomeDir()/.specrune/config.yaml`）和 `LoadUserConfig`（缺文件返回空配置，读取/解析失败返回含路径的错误）；不读取项目配置。
- [x] `core/internal/specrune/jev_config.go`：`JevSettings` 改为 `*UserConfig` 方法，继续使用共享 YAML 子集和原有默认值/校验；项目 `Config` 不再解析或提供 Jev 设置。
- [x] `core/internal/cli/decide.go`：五个 `decide` 入口统一通过 `App.decideSettings` 读取用户级配置；项目 `.specrune/config.yaml` 中的 `decisions.jev`（即使写成 `enabled: true`）不参与、不覆盖、不合并。帮助明确配置归属，审计仍写当前仓库 `.specrune/.state/decisions/`。
- [x] 测试：`user_config_test.go` 覆盖用户主目录、缺文件默认关闭、坏 YAML；`decide_test.go` 覆盖五条子命令忽略项目 Jev 设置，以及全局配置优先且实际无凭据请求、低阈值生效；既有 Jev/decide 测试夹具改用隔离的临时用户主目录。
- [x] 同步 `specrune-next` 技能的生成源与 `plugins/claude` 副本、CLI/目录规范及任务 PRD/design/implement；技能总字节预算不超限。
- [x] 最终质量门禁（2026-12-22）：`gofmt -l ./internal/jev ./internal/cli ./internal/specrune ./cmd` 无输出；`go vet ./...`、`golangci-lint run ./...` 0 issues、`git diff --check` 无输出；`go test ./... -count=1 -timeout 20m` 3142 passed / 11 packages；`go run ./cmd/specrune specs --check` 通过（57 文件 / 789.1 KB / 11423 行 / 88 示例）。
- [x] 重建临时二进制，在隔离 HOME/USERPROFILE 下只放用户级配置（`enabled: true` / `model: typesafe/jev-latest` / `base_url: http://127.0.0.1:3425/v1` / `api_key_required: false` / 五个阈值 0.80），项目 `.specrune/config.yaml` 故意放冲突的 Jev 设置（`enabled: false`、`model: jev-latest`、`base_url: http://127.0.0.1:9`、`api_key_required: true`、`timeout_ms: 1`、阈值 0.99），且不设 `TYPESAFE_API_KEY`。真实 CLI 10 次全部 exit 0、accepted 或 escalated、audited=true；输出 threshold=0.8、model=typesafe/jev-latest，证明项目配置被忽略且全局配置生效：
  - A 三例 accepted/threshold_met：answer、continue_task（`--has-active-task`）、new_task_or_brainstorm，confidence 均为 1；B 高风险摘录 accepted（security + high 均 1）与低风险摘录 accepted（maintainability 0.83 + low 1）；D accepted（design_decision 0.98、blocker 0.99）；G 具体可测验收条目 accepted（verifiable 0.99），泛化条目 escalated/below_threshold（verifiable 0.62）。
  - E 模糊的认证矛盾 escalated/below_threshold（contradiction 0.66、confidence 0.57），更直接的互斥陈述 accepted（contradiction 1、confidence 1）；低分保守回退符合设计。
  - `.specrune/.state/decisions/` 生成 10 份审计，每个 `model_requested=typesafe/jev-latest`、`model_returned=jev-1.14.0`、`pack` 对应五类、`threshold=0.8`、仅输入 bytes/sha256 无原文或凭据。Magpie `/v1/magpie/usage/requests` 同时段 10 条 `provider=typesafe`、`req=typesafe/jev-latest`、`served=jev-1.14.0`、`status=200` 记录（Go-http-client）。临时目录在仓库外，验证后已清理。
- [x] 提交并推送全局配置改动，更新 PR #204 描述与验证记录；向用户报告结果，不合并 PR。

### 5. rebase 到 origin/master（2026-12-22）

- [x] 将分支 rebase 到 `origin/master`（`f961879f`）；9 个分支提交全部保留，无冲突。上游把 `.agents/skills/**/SKILL.md` 总占用提高到 106404/106496 字节，本分支原来的 11 行技能小节使总计达到 107089，`TestAgentTextBudgets` 报超限 593 字节。
- [x] 三份 `specrune-next/SKILL.md` 副本统一压成一行 `If Jev is enabled: \`specrune decide request-route --help\`; use only \`accepted\`.`；三份 SHA256 相同，当前总占用 106485 字节（余 11 字节）。详细语义仍在 CLI help/规范和任务文档，不放宽预算测试。
- [x] 重跑 rebase 后的门禁：`gofmt -l ./internal/jev ./internal/cli ./internal/specrune ./cmd` 无输出；`go vet ./...` 通过；`golangci-lint run ./...` 0 issues；`go run ./cmd/specrune specs --check` 通过（57 文件 / 792.1 KB / 11444 行 / 87 示例）；修复后 `go test ./... -count=1 -timeout 20m` 3142 passed / 11 packages。

### 6. API key 移入用户全局配置（2026-12-22）

本节取代此前「`TYPESAFE_API_KEY` 从环境变量读取」的实现记录；旧章节仅保留当时的变更历史。

- [x] `core/internal/specrune/jev_config.go`：`JevSettings` 新增 `APIKey string`，在 `enabled:true` 后读取用户级 `decisions.jev.api_key` 字符串并去首尾空白；非字符串返回 `invalid_config`（字段 `api_key`，不回显值）。保留 `api_key_required`（默认 `true`）的安全默认与显式无鉴权兼容网关行为。
- [x] `core/internal/cli/decide.go`：删除 `decideAPIKey`、测试注入的 `getenv` 与环境变量读取；五条 `decide` 入口统一使用 `settings.APIKey`，更新帮助说明凭据只从同一全局配置块读取。旧的 `TYPESAFE_API_KEY` 即使仍在进程环境中也不会被读取。
- [x] 测试：更新 `jev_config_test.go`、`user_config_test.go` 覆盖 API key 缺省/显式去空白/非字符串不泄露/disabled 忽略；`decide_test.go` 新增加载全局配置 key 的请求鉴权测试，既有 A/B/D/E/G 测试改为在全局配置中提供 key；兼容测试覆盖无 key 网关与配置 key；`env_contract_test.go` 与规范移除 `TYPESAFE_API_KEY` 登记。所有早期返回/path 用例仍断言零网络零审计。
- [x] 同步 `.specrune/spec/cli-contract.md`、`.specrune/spec/core/cli-command-surface.md`、任务 `prd.md`/`design.md`；兼容配置示例为 `api_key` + `api_key_required`。
- [x] 本地 Magpie 冒烟（隔离临时 HOME，配置 `api_key` 为测试占位值、未设置环境变量）：`request-route` 返回 `accepted/threshold_met`、`model=typesafe/jev-latest`、`audited=true`，耗时约 510 ms；生成 1 条审计且不含 key/Authorization/Bearer。反向对照：仅在环境中设置占位 key、配置没有 `api_key` 时返回 `fallback/missing_credentials`，无审计文件、未联网。临时目录已清理。
- [x] 最终质量门禁（2026-12-22）：`gofmt -l ./internal/jev ./internal/cli ./internal/specrune ./cmd` 无输出；`go vet ./...` 通过；`golangci-lint run ./...` 0 issues；`go run ./cmd/specrune specs --check` 通过（57 文件 / 791.7 KB / 11443 行 / 87 示例）；`git diff --check` 无输出；`go test ./... -count=1 -timeout 20m` 3146 passed / 11 packages（首次全量因 `cli-command-surface.md` 增 234 B 超注入预算 232 B 失败，压缩 Jev 契约段至正好 24576 B 后通过；`TestHookServeBudgetMissExitsWithDedicatedCode` 曾偶发失败，独立重跑 5 次均通过）。

## 完成定义

`prd.md` 的 11 条验收标准（A 5 条 + B/E 3 条 + D/G 3 条）均有自动化测试与命令输出可复核；设计中的结果枚举、配置默认值、审计字段与 CLI 契约一致；没有 C/F/H、hook 网络、任务状态或规范/门禁改动。交付物是代码、测试、文档和验证步骤，未提交的临时产物不存在。
