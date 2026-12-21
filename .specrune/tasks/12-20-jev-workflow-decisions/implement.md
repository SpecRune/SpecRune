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

## 完成定义

`prd.md` 的 8 条验收标准（A 的 5 条 + B/E 的 3 条）均有自动化测试与命令输出可复核；设计中的结果枚举、配置默认值、审计字段与 skill 文案一致；没有 C/D/F/G/H、hook 网络、任务状态或规范/门禁改动。交付物是代码、测试、文档和验证步骤，未提交的临时产物不存在。
