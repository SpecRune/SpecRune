# Review ledger

## Findings

### F1 · minor · core/internal/cli/tracker_cred.go（credentialEnv）
Evidence: `credentialEnv()` 把 `GIT_TERMINAL_PROMPT` / `GCM_INTERACTIVE` / `GCM_GUI_PROMPT` 写进**所有**凭据子进程环境（含 `gh`、`az`）。对这两条命令没有意义，但也不改变行为；规格里用「凭据子进程」一句概括，没有按来源逐条区分。
- R1 deferred: 没有行为差异；按命令挑选只会多一个分叉和一处需要同步的清单，等真出现来源专属环境变量时再拆。

### F2 · nit · core/internal/cli/tracker_remote.go `trackerRemoteRewriteNote`
Evidence: 每次调用跑 3 条 git（`remote` / `config --get-all` / `get-url`），`init` 与 `task tracker init` 各一次（约 20–40ms），无缓存。
- R1 deferred: 都是 setup 期命令，加缓存的复杂度换不来可感知的收益。

## Rounds

### Round 1 — 2026-12-11
Diff: working tree vs HEAD (bf8f8a08) — 11 个文件改动 + 5 个新文件
Reviewer: specrune-check（inline，主会话执行；`inline: weaker freshness`）
Candidate: green
Verdict: green
New: F1, F2
Verified: none

Notes:

- 验收标准逐条对应（AC 编号取自任务 issue #163 的 prd）：
  - AC1（带 insteadOf 的仓库能自动探测出 azure-devops 坐标）→ `TestInitTrackerIgnoresInsteadOfRewrite`，并做过真 CLI 冒烟（同一仓库 `init --tracker online` 直接落盘 `azure-devops:org/proj`）。
  - AC2（auto 链不再被 host 闸拦下 + 一行改写说明）→ `TestResolveTrackerCredentialGateUsesCanonicalHost` / `TestReuseGateErrorExplainsInsteadOfRewrite`；冒烟输出实测打印「origin 的 URL 被 git 的 url.*.insteadOf 改写为 …」。
  - AC3（助手挂住时在预算内返回且不留孤儿）→ `TestExecCredentialCommandBoundsOrphanedPipe`（1s 预算，2.01s 返回，改造前 120s 不返回被测试超时打死）+ `TestCredentialCommandKillsHungCommand`；Windows 与 Linux 各跑一遍（Linux 走 `Setpgid` + `-pid` 收组）。
  - AC4（非云 base_url 下 `--token-source az` 真的发请求、失败报端点结论）→ `TestResolveTrackerCredentialAllowsExplicitAzOnSelfHosted` + `TestWarnAADOffCloud`；真 CLI 冒烟显示先打一行「非云域失败会以 401/403 回报」，随后实际执行 az。
  - AC5（测试用真 git/真进程，不是只注入替身）→ 上述用例分别起真 `git`/真子进程（`os.Args[0]` 起孙进程持有管道）。
- 自审期发现并已修（发生在本轮之前，不计入 finding）：
  1. `git config --get` 对配了多条 URL 的 remote 返回**最后**一条（push 地址），会认错平台 → 改 `--get-all` 取第一条，补 `TestGitRemoteURLPrefersFetchURLOverPushURL`。
  2. 改写提示会把 remote URL 整条打出来，含 `user:pass@` 时等于回显凭据 → 复用 `redactURLUserInfo`。
- 全量门禁：Linux 副本上 `task pr` 通过（lint 0 issues / 全部 Go 测试 / npm 单测 / 插件测试 / 构建）；`specrune specs --check` 通过。
- 设计判断（已按用户口头授权「显式 opt-in + 端点裁定」落地，记录在此供后续复查）：
  - `tracker.New` 不再按 `base_url` 拒 AAD，只保留「AAD 仅用于 azure-devops」。代价：显式 `--token-source az` 时 Entra 令牌可能发往非云主机。缓解：仅显式路径可达（auto 链仍跳过），令牌受众是 Azure DevOps 资源而非该主机，且 stderr 提前说明。
