# Review — tracker-credential-reuse

## Findings

### F1 · blocker · core/internal/cli/tracker_cred.go:259
Evidence: `az` 兜底与显式 `--token-source az` 都不看 `IsAzureCloudBaseURL`，自托管 Azure DevOps Server 会白跑一条注定失败的命令，最终在 `tracker.New` 才报错；违反 `.specrune/spec/external-tracker.md#tracker-credentials` 表格「az → Azure DevOps 云」与 design「非云 host 上不尝试 az」。
- R1 open: 链里无条件追加 az，显式来源也不校验云判据。
- Fix1 fixed: `resolveTrackerCredential` 先算 `azUsable := tracker.IsAzureCloudBaseURL(cfg.BaseURL)`，非云时不追加 az 并在 attempts 里留「跳过」一行；显式 `--token-source az` 且非云时直接报「只覆盖 Azure DevOps 云…只认 PAT」且不跑命令。`TestResolveTrackerCredentialSkipsAzOnSelfHostedAzure`、`TestResolveTrackerCredentialRejectsExplicitAzOnSelfHosted` 覆盖。
- R3 verified: 云判据在 CLI 侧先过一次——显式 `az` 且非云直接报错（`core/internal/cli/tracker_cred.go:255-258`），`auto` 链只在 `azUsable` 时追加 `az`、否则记 `azSkipped`（`core/internal/cli/tracker_cred.go:329-333`、`350-352`）。`TestResolveTrackerCredentialSkipsAzOnSelfHostedAzure` / `...RejectsExplicitAzOnSelfHosted` PASS。

### F2 · major · core/internal/cli/tracker_cred.go:202
Evidence: `credentialCommandTimeout = 5s` 被当成整链预算，`execCredentialCommand` 没有单次 5s 超时；后续命令因 ctx 取消被误记为自身失败，attempts 诊断失真；违反 spec「每次调用 5 秒超时」与 prd 的「超时 5s」验收。
- R1 open: 单个 ctx 覆盖整条链，无每次派生的 deadline。
- Fix1 fixed: `execCredentialCommand` 内 `context.WithTimeout(ctx, credentialCommandTimeout)` 派生每次调用的 ctx；链预算单独用 `credentialChainBudget`，循环里先查 `ctx.Err()` 记「链预算耗尽，未执行」。`TestExecCredentialCommandHonorsContext` 覆盖已取消 ctx。
- R3 verified: 单次与整链预算已分离——`core/internal/cli/tracker_cred.go:30-34`（Fix2 起由 `const` 改 `var`，仅为测试可缩短）、每次派生 `context.WithTimeout(ctx, credentialCommandTimeout)`（`:49`）、整链 `credentialChainBudget`（`:270`）、耗尽记「链预算耗尽，未执行」（`:342-345`）。Fix2 补了 `TestCredentialCommandKillsHungCommand` 与 `TestResolveTrackerCredentialChainBudgetExhausted`。

### F3 · minor · core/internal/cli/tracker_cred.go:112
Evidence: `api.` 前缀无条件剥离；自托管站点本身以 `api.` 开头（`api.gitlab.corp`）时取错凭据、host 闸误拒，报错文案还把 host 说错。
- R1 open: 剥离不分平台。
- Fix1 fixed: 只在 `type == github` 时剥 `api.`（GitLab 的 API 与站点同 host）。`TestCredentialHost` 用 7 例覆盖默认值、`api.github.com`、GHE、`api.gitlab.corp`、缺 scheme。
- R3 verified: `credentialHost` 只在 `typ == "github"` 时 `TrimPrefix(host, "api.")`（`core/internal/cli/tracker_cred.go:155-158`）；`TestCredentialHost` 7 例覆盖。

### F4 · minor · core/internal/cli/tracker.go:163
Evidence: `remote == ""` 时直接跳过警告，无 remote 的仓库上入库的 `base_url` 指向他处 + 用户已 export token = 令牌静默外发，与 spec「env 只警告不拦截」的承诺不符。
- R1 open: 只有 host 不一致才提醒。
- Fix1 fixed: `warnCredentialHostMismatch` 改成三分支 switch，无 remote 也提示「无法确认同源」。
- R3 verified: 三分支齐了（`core/internal/cli/tracker.go:158-176`），且走 `fmt.Fprintf(a.Stderr, "! %s\n", msg)` 明文；Fix2 补了 `TestWarnCredentialHostMismatch` 四例（含无 ANSI 断言）。

### F5 · minor · core/internal/cli/tracker_cred.go:62
Evidence: stderr 脱敏只按行首 `password=` / `username=` / `token=` / `authorization:` 匹配；`url=` 前缀或 `Authentication failed for` 句子里回显的内嵌密码 URL 会整行保留，比 spec 承诺窄。
- R1 open: 无 URL userinfo 兜底。
- Fix1 fixed: `isSecretAssignment`（按 `=` 切 key）替代行首前缀；新增 `redactURLUserinfo` 把保留行里的 `scheme://user:pass@host` 抹成 `scheme://***@host`。`TestCredentialStderrSummaryRedactsInlineURL` 覆盖。
- R3 verified: `isSecretAssignment` 按 `=` 切 key（`core/internal/cli/tracker_cred.go:67-78`）；Fix2 起 `redactURLUserinfo` 不再要求冒号（F13），并补 `x-access-token` / `authorization`。

### F6 · minor · core/internal/cli/taskdoc.go:349
Evidence: `task doc` 默认读路径与 `init --no-probe` 都不消费 `--token-source`，取值既不生效也不报错。
- R1 open: 静默忽略。
- Fix1 fixed: `task doc` 在非 `--refresh` / `--set` 时报用法错「只对 --refresh / --set 生效（读路径只读本地缓存与 md，不联网）」；`trackerInit` 开头先 `normalizeTokenSource`，`--no-probe` 也拦非法取值。
- R3 verified: 读路径报用法错（`core/internal/cli/taskdoc.go:106-111`；Fix2 起先过 `tokenSourceFlag`，裸旗标同样被拦）；`init --no-probe` 在早返回前校验取值（`core/internal/cli/tracker.go:189`）。

### F7 · minor · core/internal/cli/tracker_pr.go:300
Evidence: 三处帮助与 `normalizeTokenSource` 的取值列表口径不一致：错误串顺序是 `auto|gh|git-credential|az|env`，`trackerPRHelp` / `taskDocHelp` 漏 `auto`。
- R1 open: 文案漂移。
- Fix1 fixed: `tokenSourceChoices` 定为 `env, gh, git-credential, az`，`tokenSourceList()` 前置 `auto` 统一生成错误串；三处帮助统一成 `auto（缺省）/ env / gh / git-credential / az`。
- R3 verified: `tokenSourceChoices` 单点定义（`core/internal/cli/tracker_cred.go:37-42`），help 与错误文案同序同集合；闸拒绝提示再按平台/云过滤（`usableTokenSources`，`core/internal/cli/tracker_cred.go:201-215`，`TestUsableTokenSources` 5 例）。仅剩分隔符风格差异（help 用 `/`、错误用 ` | `）。

### F8 · nit · core/internal/cli/tracker_cred.go:185
Evidence: `tokenSourceEnv` 分支从 `trackerPlatform` 走不到（env 未设时上游已用旧文案提前返回），读起来像有两处 env 语义。
- R1 open: 不可达分支。
- Fix1 fixed: 保留分支但注释与上游文案对齐（env 命中即用、落空由 `trackerPlatform` 报旧文案），不再暗示第二条路径。
- R3 verified: 分支文案与上游一致（`core/internal/cli/tracker_cred.go:246-248` 对 `core/internal/cli/tracker.go:135`），仍是生产不可达的死代码，语义无害，留档备查。

### F9 · minor · core/internal/cli/tracker_cred_test.go:1
Evidence: `credentialHost` 零单测；无单次超时/ctx 语义测试；`--token-source env` 无 CLI 级测试；`fakeCredExec` 收到 stdin 却不断言 `git credential fill` 的请求体。
- R1 open: 测试缺口。
- Fix1 fixed: 补 `TestCredentialHost`（7 例）、`TestExecCredentialCommandHonorsContext`、`TestResolveTrackerCredentialGitRequestCarriesHost`（断言 stdin 含 `host=github.com` 且以空行收尾）、`TestResolveTrackerCredentialRejectsExplicitAzOnSelfHosted`；`fakeCredExec` 改记录 `credCall{cmd, stdin}`。
- R3 reopened: 只有 `credentialHost` 与 stdin 两项真补齐。剩余三项：① 零个 CLI 级用例把 `--token-source` 传进任何命令（`grep -rn -- "--token-source" --include=*_test.go core` 无命中），「显式值不写 config」「读路径用法错」「`--token-source env` 落空报错不降级」三条契约没有回归网；② `TestExecCredentialCommandHonorsContext` 只喂已 cancel 的 ctx，没验单次 5s deadline 的派生，也没碰「链预算耗尽，未执行」；③ `warnCredentialHostMismatch` 三分支与明文 stderr 零断言。
- Fix2 fixed: 补 `TestCredentialCommandKillsHungCommand`（`credentialCommandTimeout` 缩到 200ms，用 `os.Args[0] -test.run=TestCredentialHelperProcess -- sleep` 自调子进程，跨平台）、`TestResolveTrackerCredentialChainBudgetExhausted`（`credentialChainBudget`=50ms，断言第二条记「链预算耗尽，未执行」）、`TestTrackerPlatformExplicitEnvSource`（env 落空报未设置、有值时原值直发、来源 `env:<VAR>`）、`TestWarnCredentialHostMismatch`（无 remote／异 host／同 host 静默／无 base_url 静默，并断言无 `\x1b[`）、`TestTokenSourceFlagRejectsBareAndUnknown`、`TestTaskDocReadPathRejectsTokenSource`。为让超时可注入，`credentialCommandTimeout` / `credentialChainBudget` 由 `const` 改为 `var`。

### F10 · major · core/internal/cli/taskdoc.go:466
Evidence: 取到令牌却不露出处。`task tracker adopt`（`core/internal/cli/taskdoc.go:408` 传入 source，`:466` 的 JSON 无 `token_source`、人读输出无后缀）、`task doc --refresh`（JSON `:240-243`、OKf `:246`）、`task doc --set`（JSON `:292`、OKf `:295`）、`task create` 建 issue（`core/internal/cli/tracker.go:296` 直接传 `""`）全都没有来源可见性，只有 push / pull / comment / init 有。
- 撞 `prd.md:126`「每命令打印来源」与 `external-tracker.md:167-168` 的通条可见性约束；`doc --set`／`adopt`／`create` 恰是**以令牌身份写**的三条路径。
- Fix2 fixed: `taskTrackerPlatform` 改为返回 `trackerConn`（不再只回 `tracker.Platform`），四条路径补齐——`taskDocRefresh` / `taskDocSet` 的 JSON 加 `token_source`、OKf 加 `sourceSuffix()`；`trackerAdopt` 的 JSON 与两处 OKf 同补；`createRemoteIssue` 改收 source 并回传来源，`task create` 的 JSON 带 `token_source`。真机验证：`task doc 01-01-smoke --refresh --json` → `"token_source": "gh:github.com"`；`task tracker adopt 01-01-smoke --json` → `"token_source": "env:GITHUB_TOKEN"`。

### F11 · minor · core/internal/cli/tracker.go:124
Evidence: `strings.TrimSpace(os.Getenv(...))` 改了「旧行为原值直发」——带首尾空白的令牌以前原样发出，现在被修剪；「值非空但全是空白」的诊断也从 401 变成「未设置」。
- Fix2 fixed: 改回 `rawToken := os.Getenv(cfg.TokenEnv)`，只用 `strings.TrimSpace(rawToken) != ""` 判断是否存在，发送用原值。

### F12 · minor · core/internal/cli/cli.go:405
Evidence: `parseArgs` 对「未知旗标且下一个参数是旗标/没有下一个」走 `out.bools[name] = true`，于是裸 `--token-source` 让 `flags.flag(...) == ""`、`normalizeTokenSource("")` 静默落 auto。
- Fix2 fixed: 新增 `tokenSourceFlag(flags *argSet) (string, error)`（`core/internal/cli/tracker_cred.go`），裸旗标报 `--token-source 需要一个取值（auto | env | gh | git-credential | az）`（退出码 2）；接入 `tracker init` / `push` / `pull` / `comment` / `tracker adopt` / `task create` / `task doc`。真机验证：`task tracker push 01-01-smoke --token-source`、`task doc 01-01-smoke --token-source` 均 exit 2 并给出该文案。

### F13 · minor · core/internal/cli/tracker_cred.go:90
Evidence: 脱敏只认「白名单形态」——`redactURLUserinfo` 要求 userinfo 含冒号，`https://<token>@host`（CI 常见写法）漏；`isSecretAssignment` 只认 5 个 key，`x-access-token=` / `authorization=Basic ...` 整行保留。命中路径真实存在：`git credential fill` 失败时 git 会回显 remote URL。
- Fix2 fixed: `redactURLUserinfo` 改为「URL 里第一段 userinfo（到 `@` 为止，且 `@` 前不出现 `/`、空格、引号）」一律抹成 `***@`，不要求冒号；`isSecretAssignment` 白名单补 `x-access-token` 与 `authorization`。spec 段同步（`external-tracker.md:164-167`）。

### F14 · nit · core/internal/cli/tracker.go:153
Evidence: `// warnCredentialHostMismatch ...` 注释连续出现两行，第二段是同一句的重复。
- Fix2 fixed: 删除重复段。

### F15 · nit · .specrune/spec/external-tracker.md:165
Evidence: 「…也抹成 `***`」在行尾截断，下一行又起一句，一句话被拆成两行且谓语重复。
- Fix2 fixed: 合并为「保留行里 URL 的用户信息段（`user:pass@`，或令牌当用户名的 `<token>@`——CI 里常见）整体抹成 `***@`」。

## Rounds

### Round 1 — 2026-12-04
Diff: working tree vs HEAD
Reviewer: specrune-check（acp_delegate reviewer, `del_mx8o75ge_r7am`）
Candidate: red
Verdict: red
New: F1, F2, F3, F4, F5, F6, F7, F8, F9
Verified: none
Notes: 单轮 9 条，F1/F2 为契约级。F1–F9 全部回炉修完，全量 `go build`/`go vet`/`go test ./...` 通过（cli 255.5s、specrune 98.4s）。

### Round 2 — 2026-12-04（未成轮）
Diff: working tree vs HEAD
Reviewer: specrune-check（acp_delegate reviewer, `del_mx8pg2t8_lp90`）
Candidate: none（运行被看门狗 SIGTERM，只在输出里留了一句开场白）
Verdict: red（延续 Round 1，F1–F9 仍为 fixed 未验证）
New: none
Verified: none
Notes: 复查员在 WSL 里跑全量 `go test ./...`，5 分钟无输出被判挂起后终止，没产出台账。另：本轮运行期间主会话又改了代码（`usableTokenSources`：闸拒绝的出路提示按平台与云判据过滤，新增 `TestUsableTokenSources`），因此即便它跑完也不覆盖最终 diff。改为 Round 3 重派，并要求分步跑测试。

### Round 3 — 2026-12-04
Diff: working tree vs HEAD（含未跟踪：`core/internal/tracker/credential.go`、`core/internal/cli/tracker_cred.go`、`core/internal/cli/tracker_cred_test.go`、任务目录）
Reviewer: specrune-check（acp_delegate reviewer, `del_mx8q3nuu_c6tk`）
Candidate: red
Verdict: red
New: F10, F11, F12, F13, F14, F15；Reopened: F9
Verified: F1, F2, F3, F4, F5, F6, F7, F8
Notes: 判红的两条腿是 F9 只关了 1/3、F10 属「每命令打印来源」部分未落。F1–F8 的 Fix1 与代码逐条对上（F8 声称的注释未落地，仅此一项与记录有出入，语义无差）。另记一处文档漂移：design.md 写 stderr 摘要截断 200 字、代码是 300——已把 design.md 改成 300 并写明脱敏规则。本轮未跑全量 `go test ./...`，只跑分步项（build/vet/gofmt/tracker/cli 过滤/JSONCheckpoints/Help 全 ok）。

### Round 4 — 2026-12-04（Fix2 后自检）
Diff: working tree vs HEAD
Reviewer: 主会话（未派子代理）
Candidate: green
Verdict: pending → 见下
New: none
Verified: F9（三项缺口补齐）、F10、F11、F12、F13、F14、F15
Notes: F9–F15 逐条回炉；`gofmt -l` 干净、`go build ./...`、`go vet ./...`、`go test ./...` 全绿（cli 254.1s、specrune 106.3s、tracker/ipc/jscompat/mem/ui ok）。新增 `token-source` 的域豁免（`help_flags_test.go`：`tokenSourceFlag` 是共享 helper，帮助散在各命令域），否则 `TestFlagHelpParity` 报「静默生效」。真机复核 `task doc --refresh` / `tracker adopt` 的 `token_source` 与裸旗标 exit 2。
