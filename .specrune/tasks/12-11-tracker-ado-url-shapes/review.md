# Review ledger

## Findings

### F1 · minor · core/internal/cli/tracker.go `parseADOWorkItemURL`
Evidence: 只比对 host 与路径段，不比对 scheme。`http://tfs.corp/tfs/...` 的 URL 配上 `https://tfs.corp/tfs` 的 config 会通过校验；实际请求走 config 的 scheme，所以只是「URL 与 config 在协议上不一致」没被点出来。
- R1 deferred: 主机与路径都已核过同源，协议差异不会把请求打到别处；补 scheme 比对会多一种必然要解释的失败（内网 http 反代很常见），收益低于噪音。

### F2 · minor · core/internal/cli/tracker_remote.go ADO Server 分支
Evidence: 判定要求路径里有 `_git` 段。TFVC / Mercurial 仓库（无 `_git`）探测不出，退回交互问答。这是有意的保守：URL 里没有 `_git` 就没有可确认的证据。
- R1 deferred: 与既有「认错比不认坏」的边界一致；真要支持 TFVC 需要新的判据，属于另一个任务。

## Rounds

### Round 1 — 2026-12-11
Diff: working tree vs HEAD (8ad812b2) — 7 个改动文件 + 2 个新测试文件
Reviewer: specrune-check（inline，主会话执行；`inline: weaker freshness`）
Candidate: green
Verdict: green
New: F1, F2
Verified: none

Notes:

- 验收标准逐条对应（编号取自任务 issue #164 的 prd）：
  - AC1（旧域名路径里 org 只出现一次）→ `TestAzureProjectPathBySiteShape`（三种站点的前缀）+ `TestAzureRequestPathsBySiteShape`（Probe/Get/ListComments 的真实请求串；旧域名是 `org.visualstudio.com/proj/_apis/...`，org 只在主机名里一次）。
  - AC2（三种 Server remote 形态可探测、落盘后 Probe 路径正确）→ `TestDetectTrackerFromRemoteAzureServer`（https+/tfs、内网 http+端口、无 /tfs、scp 四种）。真 CLI 冒烟：本地假 ADO（127.0.0.1:8099）上 `init --tracker online` 探测出 `base_url: http://127.0.0.1:8099/tfs`，随后 `task tracker init` 发出一条 `GET /tfs/DefaultCollection/proj/_apis/wit/workitemtypes?api-version=7.1`（`/tfs` 与 collection 各一次）。
  - AC3（交互式 init 会问 base_url，跳问有明确旗标）→ `TestShouldAskTrackerBaseURL`（4 种组合）+ `TestAskTrackerBaseURL`（回车=云、非法 URL 报用法错）+ 真控制台冒烟：隐藏控制台的 pwsh 里跑 `init --tracker online --tracker-type azure-devops --tracker-owner … --tracker-project …`，输出停在「自托管实例的 API base（云上留空直接回车；例 https://tfs.corp/tfs、https://ado.corp）: 」并等待输入。
  - AC4（四个 work item URL 形态给出与 config 一致的 owner/project）→ `TestParseADOWorkItemURLShapes`（云 / 旧域名 / Server 带 /tfs / 无 /tfs）+ `TestParseADOWorkItemURLRejectsMismatch`（少 collection、project 不符、host 异源、旧域名重复 org）+ `TestTrackerLinkAzureServerWorkItemURL`（整条 link 落 `meta.tracker`，错位 URL 报错并给出按 config 期望的形态）。
  - 附加：`TestNewRejectsBaseURLWithCollection` 钉住「base_url 写到 collection 之前」这条约定与「单段 tfs 不误判」。
- 自审期发现并已修（发生在本轮之前，不计入 finding）：
  1. Server 的 base_url 最初把端口丢了（`http://tfs:8080/tfs` 变成 `http://tfs/tfs`）→ 改为 Server 分支保留 `host[:port]`；品牌分支（GHE/GitLab）仍不保留端口，因为那里的 2222 通常是 SSH 端口。既有回归 `TestDetectTrackerFromRemoteSelfHostedGitlab` 当场红掉，改完转绿。
  2. 新契约让 `external-tracker.md` 超出注入预算（25172 B > 24576 B），`TestSpecCheckGate*` 变红 → 压缩新章节到 24563 B，门禁转绿。
- 全量门禁：Linux 副本 `task pr` 通过（lint 0 issues / 全部 Go 测试 / npm / 插件 / 构建）；`specrune specs --check` 通过。
- 设计判断（记录供复查）：
  - `base_url` 语义定为「到 collection 之前为止」，旧域名是唯一不拼 owner 的例外——由 `Azure.projectPath()` 一处产生，六个端点共用。
  - work item URL 的 owner/project 判据来自 config 而不是 URL：`/tfs/{project}/…` 与 `/{collection}/{project}/…` 同形，猜最后两段会打到别处（prd 第 3 条事实）。
  - `tracker.New` 对「路径 ≥2 段且末段等于 owner」硬错：此前没有任何 Server 配置能工作，不存在需要兼容的存量，静默双写只会得到更难的 404。
