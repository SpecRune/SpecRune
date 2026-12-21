# 实施清单：Jev 语义判断节点（首节点 A）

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

## 完成定义

`prd.md` 的 5 条验收标准均有自动化测试与命令输出可复核；设计中的结果枚举、配置默认值、审计字段与 skill 文案一致；没有 B–H、hook 网络、任务状态改动。交付物是代码、测试、技能说明和验证步骤，未提交的临时产物不存在。
