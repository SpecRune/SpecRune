# Review ledger

## Findings

### F1 · major · core/internal/cli/tracker.go:trackerInit
Evidence: spec/core/error-handling.md 顺序契约——"命令体固定形态：解析 flags 后立刻跑完所有 usagef 分支，再调 requireRepo"。trackerInit 把 "首次配置需要 --type / --owner / --project" 的 usagef 放在 requireRepo 之后：非仓库目录 + 缺旗标时，用户拿到普通 error（退出码 1，"当前目录不是一个 SpecRune 项目"）而不是 usage error（退出码 2），且报的是环境而不是用法。
- R1 open: ...
- R2 closed: usagef 移到 requireRepo 之前（tracker.go:101-107），新增 TestTrackerInitUsageBeatsEnvironmentError 锁定三个缺旗标形态（errors.As *UsageError + exit 2 + Cwd 无 .specrune）

### F2 · major · core/internal/cli/tracker.go:trackerLink
Evidence: URL 的 owner/project 与 config 不一致时，代码 warn 并继续——meta.tracker 写 URL 的 owner/project，push/pull 的 API 调用却走 config 的 owner/project。push 会去更新**错仓库**的 issue（如 URL 是 gitlab/g/p 而 config 是 github/o/r）。且 warn 条件 `cfg.Owner != owner && cfg.Project != project` 只在两者都不同时触发（应为 ||），部分错位静默放行。design.md 对 mismatch 行为无覆盖。
- R1 open: ...
- R2 closed: warn 改为硬错（tracker.go:281-285，|| 条件，错误消息点名两侧仓库），新增 TestTrackerLinkRejectsMismatchedRepo；顺带把 trackerLink 的 jsonMode 读法/gate 精简为单点（移除多余 checkpoint，cli-command-surface.md 44→43）

### F3 · major · core/internal/cli/tracker.go:taskBody
Evidence: task.PRDPath() = filepath.Join(t.Directory, "prd.md")，t.Directory 是绝对路径（如 /mnt/c/Users/jiasui/Documents/Repos/.../prd.md）。body 把本机绝对路径写进远端 issue——泄露用户名与仓库布局。design.md 要求 body = 任务描述 + PRD 路径链接（Markdown），本意是可读链接，而非本机绝对路径。
- R1 open: ...
- R2 closed: taskBody 改用 filepath.Rel(root, p) + ToSlash，绝对路径仅作 fallback，新增 TestTrackerPushBodyUsesRepoRelativePRDPath（body 不得含 /mnt/c/ 或 C:\，必须含 .specrune/tasks/）

### F4 · minor · core/internal/cli/tracker_test.go
Evidence: SetExternalTracker 的"段已存在则拒绝覆盖"路径（config.go:382）没有测试。init 测试只覆盖写段路径。
- R1 open: ...
- R2 closed: 新增 TestTrackerInitRefusesToOverwriteExistingSection（第二次 init 同类型不同 owner → 拒绝覆盖，原 owner 不变）

## Rounds

### Round 1 — 2026-11-30
Diff: working tree vs HEAD (uncommitted; 5 modified + untracked tracker package)
Reviewer: specrune-check (inline — sub-agent spawn unavailable in this environment)
Candidate: red
Verdict: red
New: F1, F2, F3, F4
Verified: none
Notes: inline check （弱 freshness——无独立 sub-agent）。全量 go test ./... 通过、gofmt/go vet 干净；三个平台走 httptest fixture 验证；Azure 路径仅 fixture 验证（无真实 Azure 实例）。四条 finding 均可机械修复，由主会话在 fix round 处理。

### Round 2 — 2026-12-01
Diff: working tree vs HEAD（fix round：F1/F2/F3/F4 的修复 + 测试）
Reviewer: specrune-check (inline — sub-agent spawn unavailable in this environment)
Candidate: green
Verdict: green
New: none
Closed: F1（usagef 前置 + 三形态测试）、F2（硬错 + mismatch 测试）、F3（相对路径 + 不泄露本机路径的 body 测试）、F4（拒绝覆盖测试）
Notes: 全量 go test ./... 通过（含 12 个 tracker 新测试）、gofmt/go vet 干净、JSON checkpoint 计数同步（44→43）。inline 检查仍弱 freshness——无独立 sub-agent。Azure 路径仍仅 fixture 验证。

## Acceptance criteria — 3.4 逐条核验（2026-12-01）
- [x] init 读配置、探测平台、写 meta.tracker — TestTrackerInitWritesConfigAndProbes / TestTrackerInitWithFlagsWritesConfigSection + 端到端 smoke test
- [x] link 关联已存在的外部 issue — TestTrackerLinkWritesMetaAndPRURL（+ mismatch 拒绝测试）
- [x] push 推本地状态（completed→closed / canceled→closed+not_planned / in_progress→open）— TestTrackerPushCreatesIssue / TestTrackerPushUpdatesExistingIssue / TestTrackerPushCanceledMapsToClosedNotPlanned / TestTrackerPushPlanningKeepsOpen
- [x] pull 读回远端状态并写入 meta.tracker — TestTrackerPullReadsRemoteState + smoke test
- [x] 三平台 httptest 测试 — internal/tracker/tracker_test.go（GitHub/GitLab/Azure fixture）
- [x] token 只从 env 读取 — initTrackerTestProject 设置 TRACKER_TEST_TOKEN；泄漏断言 config 不含 token 值；Authorization header = Bearer s3cr3t-value-xyz
- [x] meta.tracker = platform:owner/repo#number；pr_url = web URL — link/push 测试断言
- [x] 现有 task 子命令行为不变 — go test ./... 全绿（含既有 task/spec/skill 测试）
- 缺口（记录不阻断）：Azure 路径仍仅 fixture 验证，无真实 Azure 实例；GitHub/GitLab 同为 fixture 验证。
