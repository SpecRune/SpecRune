# 追踪令牌复用本地 CLI 凭据

## Goal

在线追踪模式不再要求用户手工 `export GITHUB_TOKEN`：env 未设置时自动从本机已有的
登录态（gh CLI、git credential helper、az CLI）取令牌，同时保证「已提交的 config.yaml
不能把令牌带去任意主机」。

## Confirmed Facts

- 令牌入口只有一处：`core/internal/cli/tracker.go:99` `os.Getenv(cfg.TokenEnv)`，空则
  报 `env 变量 %s 未设置`。三个平台共用这条路径，各平台只是装配不同的鉴权头
  （`github.go:52` Bearer、`gitlab.go:47` PRIVATE-TOKEN、`azure.go:52` Basic 空用户名）。
- `Config` 只存变量名（`tracker.go:177`），token 值不进 config 是既有契约
  （`.specrune/spec/external-tracker.md:115`）。
- `base_url` 无任何 host 校验：`Config.Validate`（`core/internal/tracker/tracker.go:184`）
  只查非空；`github.go:30` / `gitlab.go:26` / `azure.go:39` 有值即用。config.yaml 是入库
  文件，因此「自动取到有效令牌 + 配置可被 PR 修改」叠加后等于一条零交互的令牌外发通道。
- `DetectTrackerFromRemote`（`core/internal/cli/tracker_remote.go`）已经能从 git remote
  解析出 host，`init` 用它填 `base_url`；host 事实现成，无需新探测。
- `git credential fill`（`host=<host>&protocol=https`）覆盖三平台：GitHub/GitLab 返回 PAT，
  Azure DevOps 经 GCM 返回可用作 Basic 口令的令牌。`gh auth token --hostname <host>`
  覆盖 GitHub，多账号按 host 取 active account，且会自动刷新临近过期的令牌。
- Azure DevOps 云支持 Microsoft Entra（AAD）Bearer 令牌；本地 Azure DevOps Server 只认 PAT。
  AAD 令牌约 1 小时过期，本项目不缓存、每次重取即可，不需要刷新逻辑。
- 本机环境：`gh` 已装（scoop shim），`glab` / `az` 未装，`credential.helper=manager-core`；
  本仓库 origin 是 SSH（`git@github.com:SpecRune/SpecRune.git`）。

## Requirements

### 凭据解析顺序

1. `cfg.TokenEnv` 指向的 env 变量有值 → 用它，**行为与现状逐字一致**（含错误文案）。
2. env 为空 → 按平台尝试本地凭据：GitHub 先 `gh auth token --hostname <host>`，再
   `git credential fill`；GitLab 直接 `git credential fill`；Azure 先 `git credential fill`，
   再 `az account get-access-token`（AAD，`--resource 499b84ac-1321-427f-aa17-267ca6975798`）。
3. 全部落空 → 报错，列出**尝试过的来源**与各自失败原因，并给出下一步
   （`export <TokenEnv>=…` / `gh auth login` / `git config credential.helper`）。

子进程缺失（`exec.ErrNotFound`）与超时（5s）是可继续的失败，不是终止条件。

### host 绑定校验（安全闸）

复用本地凭据前先判定「这个 host 配不配拿到本机令牌」：

- `base_url` 为空（SaaS 平台默认 host）→ 放行。
- `base_url` 的 host 与 `git remote`（`origin` 优先）解析出的 host 一致 → 放行。
- 其余情况（`base_url` 指向别处、本仓库没有可用 remote）→ **拒绝复用**，报错要求显式
  指定来源或提供 env。宁可让人多敲一次，也不让提交进仓库的一行配置取走令牌。

显式 `--token-source env|gh|git-credential|az` 越过此闸；该旗标不写进 config.yaml。
env 路径不过闸，但 `base_url` 与 remote host 不一致时打印一行告警。

### 鉴权方式随来源变化

`azure.go` 按凭据类型分叉：PAT → `Basic`（空用户名），AAD → `Bearer`。Bearer 只对云
（`dev.azure.com` / `*.visualstudio.com` / `*.azure.com`）启用；非云 host 上不尝试 az，
并拒绝「AAD + 非云 base_url」的组合。

### 来源可见性与不落盘

- 成功取到令牌时输出一行来源（如 `令牌来源: gh CLI（octocat@github.com）`），`--json`
  载荷带 `token_source` 字段。静默换身份比报错更坏：评论作者会变成另一个人。
- 令牌值不进 stdout / stderr / 错误信息 / config / 任何缓存文件；不跨进程持久化。
- 子进程 stderr 只截断摘要进错误聚合，含 `password=` / `token=` 的行丢弃。

## Acceptance Criteria

- [x] env 有值时三个平台的行为与改动前逐字一致（现有 CLI 测试不改即通过）——env 分支逐字保留；全量
      `go test ./...` 绿（cli / tracker / specrune），鉴权头未变，仅新增 `Scheme` 默认 `pat`
- [x] env 为空且本机有 gh / git credential / az 登录态时，`task tracker push`、`comment`、
      `init` 能取到令牌并成功请求，各自输出一行来源——真机验过 `init`（`token_source=gh:github.com`，
      探测成功）与 `pull`（读到 cli/cli#1，`remote_state=closed`）；push / comment 走同一个
      `trackerPlatform`，未做写入型真机验证（会在真实仓库留痕），由单测覆盖
- [x] `base_url` 为空或 host 与 remote 一致时复用；`base_url` 指向其他 host 且本机有可用
      凭据时，命令拒绝复用并报出可执行的下一步——真机 `base_url=https://ghe.example.com/api/v3`
      被拦，文案给出 export 与 `--token-source` 两条出路；`--token-source gh` 越闸后报
      `no oauth token found for ghe.example.com`
- [x] 全部来源落空时报错里能读出「试过哪些来源、各自为什么失败」——`pull --token-source gh`
      真机输出逐条 attempts
- [x] 令牌值不出现在任何输出、日志、错误串与配置文件中（测试用哨兵字符串断言）；AAD
      来源在云 host 上用 Bearer、PAT 用 Basic——真机用随机哨兵令牌跑错路径，输出无泄漏；
      `TestAzureAADSendsBearer` / `TestCredentialStderrSummaryRedactsSecrets` 覆盖结构面

评审批次：Round 1（red，F1–F9）、Round 2（复查员被看门狗终止，未成轮）、Round 3（red，
F9 重开 + F10–F15）。全部回炉后 Round 4 自检：`gofmt -l` 干净、`go build`/`go vet`/
`go test ./...` 全绿；`task doc --refresh` 与 `tracker adopt` 的 `token_source` 真机复核通过。
祖谱见 `review.md`。

## Deliverables

1. `core/internal/cli/tracker_cred.go`：来源选择、host 闸、子进程调用、错误聚合（含单测）
2. `core/internal/tracker/credential.go` + `tracker.go` / `azure.go` 改造：`Credential` 类型与
   鉴权分叉
3. `core/internal/cli/tracker.go` 接入 + `--token-source` 旗标 + 来源输出与 `--json` 字段

## Out of Scope

- OAuth / device flow / 内置 OAuth App：不做交互式登录。
- 读取 OS 钥匙串（`security find-generic-password` 等）：只经 git credential helper 间接使用。
- 令牌缓存、刷新、过期管理：每次调用现取（gh 自身的刷新在 gh 内部发生）。
- `glab` CLI 专用兜底：GitLab 走 `git credential fill` 已覆盖，不新增第三条路径。
- 提前校验令牌账号是否就是 owner/project 所属账号：请求失败时在错误里提示来源即可。
- 改变 `local` 模式：本地模式不联网，本次改动不触碰。

## Open Questions

（无阻塞项。Azure AAD 支持范围已在 Requirements 内定下：云 host 走 Bearer，本地 Server 仍
要求 PAT。）

## Coverage taxonomy

| 类别 | 状态 | 落点 |
|---|---|---|
| Goal & scope | covered | Goal、Out of Scope：只填「env 之外的来源」，不做交互登录 |
| Domain & data | covered | `Credential{Token, Scheme, Source}`；令牌不落盘、不缓存 |
| Interaction & states | covered | 来源顺序 + host 闸的三条判定 + 落空时的聚合报错 |
| Non-functional | covered | 5s 子进程超时、graceful 降级、令牌不外泄 |
| Integration | covered | gh / git credential / az 的命令与输出格式；Azure 云 vs Server 的鉴权差异 |
| Edge & failure | covered | 可执行文件缺失、超时、helper 无条目、多账号取错、无 remote |
| Constraints | covered | env 路径逐字不变；`--token-source` 不进 config |
| Completion signals | covered | 5 条验收 + 手测脚本（真机 gh / 哨兵令牌断言） |

## Implicit requirements sweep

| 条目 | 判定 |
|---|---|
| 崩溃不丢数据、不重复 | not-applying：不写盘、无状态机 |
| 敏感数据处理 | applied：令牌只在内存，输出/日志/错误串一律排除，新增哨兵测试 |
| 权限与谁能做什么 | applied：host 闸 = 「哪个 host 配拿到本机令牌」，`--token-source` 是唯一越闸方式 |
| 审计线索 | applied：每命令打印来源（gh / git-credential / az / env），`--json` 带 `token_source` |
| 失败时用户看到什么 | applied：按来源逐行列出失败原因 + 可执行的下一步 |
| 现有行为的依赖者 | applied：env 路径、错误文案、`--json` 既有字段全不变 |
| 无障碍 / 本地化 / 合规 | not-applying：CLI 文本沿用现有中文风格，无新增合规面 |
