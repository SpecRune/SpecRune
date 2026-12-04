# 追踪令牌复用本地 CLI 凭据 — 实施清单

## 开工前检查

- [x] `cd core && go build ./...` 与 `go test ./...` 基线全绿
- [x] 确认 `testdata` 或 CLI 夹具里没有把 `token_env` 指向真环境变量——CLI 测试全部走假执行器，
      不碰真 gh；现有夹具的 `token_env` 只作字段存在性断言
- [x] 本机 `gh auth status` 可用（手测兜底路径），CI 不依赖它

## 实现顺序

1. **类型先行** `core/internal/tracker/credential.go`
   - `Scheme`（`pat` / `aad`）、`Credential{Token, Scheme, Source}`
   - `New` 校验：`SchemeAAD` + 非云 `base_url` → 直接报错
2. **改装配层签名** `core/internal/tracker/tracker.go:268`
   - `New(cfg Config, cred Credential, client *http.Client)`
   - 三个平台结构体存 `cred`，`azure.go:52` 按 `Scheme` 分叉 Bearer / Basic
   - 同步 `tracker_test.go` 里的 `GitHub{...}` / `GitLab{...}` / `Azure{...}` 字面量
3. **解析器** `core/internal/cli/tracker_cred.go`
   - `resolveTrackerCredential(ctx, cfg, opts) (tracker.Credential, error)`
   - `opts`: 显式来源、remote host、是否允许复用、子进程执行器（测试注入）
   - host 闸 `reuseAllowed(cfg, remoteHost)` 单独成函数并单测
   - 三个取令牌函数：`tokenFromGh`、`tokenFromGitCredential`、`tokenFromAz`
   - 错误聚合类型 `credentialErrorf`：每个来源一行原因
4. **接进命令** `core/internal/cli/tracker.go:96`
   - `trackerPlatform` 改调解析器，env 命中时仍走原分支
   - `--token-source` 是**取值旗标**，**不得**登记进 `parseArgs` 的 `boolFlags`：登记后
     `--token-source gh` 的 `gh` 落进 positional、来源静默变空（真机复现过）；不登记就走通用
     取值分支，与 `--pr` 同理
   - 输出一行来源；`--json` 载荷加 `token_source`
5. **文档与规范** 更新 `.specrune/spec/external-tracker.md` 的「token 只从 env 读」条目为
   完整来源链，并补 host 闸与 `--token-source` 的命令面表格行

## 实施偏差记录

- `resolveTrackerCredential` 不带 `ctx` 参数：5s 超时在 `execCredentialCommand` 内部
  `context.WithTimeout`，执行器通过 `credExec` 注入
- `New` 实际签名为 `New(cfg Config, creds Credential, client *http.Client)`；平台结构体保留
  `token string`，只为 `Azure` 增 `scheme Scheme`，把 `tracker_test.go` 的改动压到最小
- env 路径的 host 偏离提醒写 **stderr**（`fmt.Fprintf(a.Stderr, "! %s\n", msg)`）：`ui.Warn` 走
  stdout 会污染 `--json`，`uiErr().Warn` 会带 ANSI 色码，故直接用明文
- `credentialCommandTimeout` / `credentialChainBudget` 声明为 `var` 而非 `const`：仅为让测试把
  超时缩到毫秒级，生产值不变
- 评审回炉后 `taskTrackerPlatform` 返回 `trackerConn`（含来源）而非裸 `tracker.Platform`：
  `task doc --refresh|--set`、`tracker adopt`、`task create` 也要露出处
- 裸 `--token-source` 报用法错由共享 `tokenSourceFlag` 承担；因帮助散在各命令域，
  `help_flags_test.go` 给它登记了域豁免
- 显式 `--token-source az` 也过 `IsAzureCloudBaseURL`：自托管 Server 直接报错，不白跑命令

## 验证记录（2026-12-04）

```text
# Round 1 后
go build ./...              OK
go vet ./...                OK
go test ./internal/cli      250.5s ok
go test ./internal/tracker  ok
go test ./internal/specrune 96.7s ok

# Round 3 回炉后（Fix2）
gofmt -l .                  无输出
go build ./...              OK
go vet ./...                OK
go test ./...               全绿（cli 254.1s、specrune 106.3s，其余 ok）
```

真机验证在临时仓库 `%TEMP%\cred-smoke`（origin=git@github.com:cli/cli.git，任务指向公网
`cli/cli#1`），全部只读，不产生真实写入：

| 场景 | 结果 |
|---|---|
| `GITHUB_TOKEN` 空、base_url 空 | `pull --json` 成功，`token_source=gh:github.com` |
| 同上，`init --json` | `probed=true`，`token_source=gh:github.com` |
| base_url=`https://ghe.example.com/api/v3` | 拒绝复用，给出 export / `--token-source` 两条出路 |
| 同上 + `--token-source gh` | 越闸，报 `no oauth token found for ghe.example.com` |
| 同上 + `--token-source env` | 报旧文案「env 变量 GITHUB_TOKEN 未设置…」 |
| 哨兵令牌 + 错 host | 错误串与 `--json` 输出均无哨兵残留 |
| 错 host + env 令牌 | 提醒只在 stderr，stdout 干净 |
| `--token-source bogus` | 报「不支持 bogus（可选：auto | env | gh | git-credential | az）」exit 1 |
| `task doc <ref> --token-source gh` | 报「只对 --refresh / --set 生效」exit 2 |
| 自托管 Azure + `--token-source az` | 报「只覆盖 Azure DevOps 云…只认 PAT」exit 1 |
| 自托管 Azure + auto | 被闸拦，出路提示只列 `env|git-credential` |
| `task doc <ref> --refresh --json` | `token_source=gh:github.com`，人读行带「令牌来源: …」 |
| `task tracker adopt <ref> --json` | `token_source=env:GITHUB_TOKEN` |
| 裸 `--token-source`（push/doc） | exit 2，报「需要一个取值」 |

## 风险文件与回滚点

| 文件 | 风险 |
|---|---|
| `core/internal/tracker/tracker.go` | `New` 签名变更会连带改测试；用编译器兜住，不留兼容层 |
| `core/internal/tracker/azure.go` | 鉴权分叉写错会让 PAT 用户直接 401；分叉前先跑现有 azure 测试 |
| `core/internal/cli/tracker.go` | env 路径必须逐字不变；先跑旧的 CLI 测试再改逻辑 |
| `core/internal/cli/tracker_cred.go`（新） | 出错只影响兜底，不会拖垮 env 路径 |

回滚点：每一步完成即提交可编译状态；整体回滚 = revert 该 commit，配置/数据零残留。

## 测试要点

- host 闸：`base_url` 空 / 与 remote 同 host / 与 remote 异 host / 无 remote 四种输入
- 来源顺序：gh 命中即不跑 git；gh 缺失（`ErrNotFound`）继续跑 git
- 超时：每次调用 5s、链预算 15s；预算耗尽记「未执行」而不是记为来源失败
- 哨兵：把 `token` 设为 `SENTINEL-TOKEN`，断言它不出现在任何错误串与 `--json` 输出里
- Azure 分叉：`SchemeAAD` → `Authorization: Bearer`；`SchemePAT` → `Basic`；非云 + AAD →
  构造期错误；自托管 Azure 不追加 `az`

## 复核（Round 1 → 回炉）

Round 1（评审 2026-12-04）查出 9 条（F1–F9，含 2 条契约级：az 未按云门控、5s 是整链预算），
全部修完，逐条记录在 `review.md`。回炉后全量验证：

| 命令 | 结果 |
|---|---|
| `cd core; go build ./...` | 通过 |
| `cd core; go vet ./...` | 通过 |
| `cd core; go test ./...` | cli 255.5s / specrune 98.4s / tracker 通过 |
| `go test ./internal/cli -run TestJSONCheckpointsNeverTouchStyle` | 通过（stderr 无 ANSI） |

关键回炉点：环境变量令牌的 host 偏离提醒改用**明文 stderr**（`fmt.Fprintf(a.Stderr, ...)`）——
`ui.Warn` 经样式层会带 ANSI，而 `--json` 检查点连 stderr 的转义序列都不允许有。
