# 追踪令牌复用本地 CLI 凭据 — 设计

## 架构与边界

凭据解析属于**装配层**，不属于 HTTP 客户端层：它要读 git remote，要起子进程，而
`core/internal/tracker` 的既定职责是「纯 HTTP + 平台差异」。因此拆成两层：

| 层 | 位置 | 职责 |
|---|---|---|
| 解析 | 新增 `core/internal/cli/tracker_cred.go` | 来源选择、host 闸、子进程调用、错误聚合、来源展示 |
| 表达 | 新增 `core/internal/tracker/credential.go` | `Credential{Token, Scheme, Source}` 与 `Scheme` 常量（`pat` / `aad`） |
| 消费 | `core/internal/tracker/{github,gitlab,azure}.go` | 只按 `Scheme` 挑鉴权头 |

`tracker.New(cfg, token string, client)` 改为 `tracker.New(cfg, cred Credential, client)`。
改动点在 `core/internal/tracker/tracker.go:268`，生产调用点只有 `core/internal/cli/tracker.go:99`
一处，其余是 `tracker_test.go` 里的直接构造（那些用结构体字面量，不受影响）。

## 数据流

```
trackerPlatform(cfg)
  ├─ os.Getenv(cfg.TokenEnv) 有值 ──→ Credential{pat, "env:<VAR>"}   ← 现有行为，逐字不变
  └─ 空
      ├─ host 闸：reuseAllowed(cfg, remoteHost)?
      │    否 → 返回 HOST_REFUSED 错误（附「怎么显式指定」）
      └─ 是 → 按平台顺序尝试：
            github:  gh auth token --hostname <host>
                     git credential fill (host=<host>, protocol=https)
            gitlab:  git credential fill
            azure:   git credential fill  →  az account get-access-token（Bearer）
      取到 → Credential{pat|aad, "gh" | "git-credential" | "az"}
      全空 → 聚合错误：每个来源一行「失败原因」
```

`Credential.Source` 只用于展示与 `--json` 的 `token_source`，**不含令牌值**。

## 契约细节

### host 闸

```
reuseAllowed =
    cfg.BaseURL == ""                                  // SaaS 默认 host
 || remoteHost != "" && equalFold(urlHost(cfg.BaseURL), remoteHost)
```

`remoteHost` 复用 `DetectTrackerFromRemote` 的解析产物（`core/internal/cli/tracker_remote.go`），
不新增探测。拿不到 remote（无 origin、URL 认不出）一律视为不允许。

env 路径不过闸，但 `cfg.BaseURL != ""` 且与 remote host 不一致时打一行告警——用户显式
export 了令牌，责任在用户，静默才是问题。

显式 `--token-source env|gh|git-credential|az`（默认 `auto`）越过 host 闸，供自托管实例
与「remote 不是本仓库却想用它」的少数场景使用。**不写进 config.yaml**：凭据是机器级事实，
入库配置里不该出现。

### 子进程调用

| 来源 | 命令 | 解析 |
|---|---|---|
| gh | `gh auth token --hostname <host>` | stdout 去空白；非 GitHub 不尝试 |
| git | `git credential fill`，stdin `protocol=https\nhost=<host>\n\n` | 取 `password=`；`username=` 进展示 |
| az | `az account get-access-token --resource 499b84ac-1321-427f-aa17-267ca6975798 --query accessToken -o tsv` | stdout 去空白；仅 azure-devops 且 host 属云（`base_url` 为空、`dev.azure.com`、`*.visualstudio.com`、`*.azure.com`） |

统一约束：

- `exec.CommandContext` + 5s 超时，**不经 shell**（Windows 上是 scoop shim，`exec` 直接能起）。
- 可执行文件不存在（`exec.ErrNotFound`）与超时都是**可继续的失败**，进入下一个来源。
- 子进程 stderr 收成一行（截前 300 字符）进错误聚合：`password=` / `x-access-token=` / `token=` /
  `Authorization:` 这类行整行丢弃，保留行里 URL 的用户信息段抹成 `***@`。

### Azure 鉴权分叉

`azure.go:52` 现在固定 `SetBasicAuth("", token)`。按 `Scheme` 分叉：

```go
if a.scheme == SchemeAAD { req.Header.Set("Authorization", "Bearer "+a.token) } else { req.SetBasicAuth("", a.token) }
```

约束：AAD Bearer 只对 **Azure DevOps Services（云）**有效，Azure DevOps Server（本地
`base_url`）必须走 PAT —— 解析器在非云 host 上不尝试 az，`tracker.New` 也拒绝
`SchemeAAD + 非云 base_url` 的组合，避免上线后才在请求里 401。

AAD 令牌默认 1 小时过期，本项目不缓存、每次重取，正好不需要刷新逻辑。

## 决策摘要

| 决策 | 内容 |
|---|---|
| **选择** | env 优先；env 空时按 gh → git credential → az 兜底，且复用前做 host 绑定校验 |
| **原因** | 用户已经为了 git push / gh 操作登录过一次，要求再 export 一遍令牌是纯重复劳动；但 `base_url` 无校验 + config 入库，自动取令牌会把恶意 PR 升级成零交互令牌外发 |
| **代价/权衡** | 每次命令多一次子进程（50–200ms）；多账号场景下 gh 取到 active account 可能与 owner 不符，只能靠请求失败 + 来源提示暴露，不做提前校验 |
| **影响范围** | `tracker.New` 签名、azure 鉴权分叉、三个在线命令与 `init` 探测的输出各多一行来源；local 模式零影响 |
| **重新评估条件** | 若 `--token-source` 显式指定成为常态（>30% 场景），说明 host 闸太紧；或 gh/az 引入稳定的 `--json` 身份输出，值得提前校验账号归属 |

## 备选方案

1. **把解析放进 `core/internal/tracker`** —— 否决：该包要能纯 HTTP 单测，塞进 `os/exec` 与
   git remote 事实会破坏边界，也让 `tracker_test.go` 变成进程级测试。
2. **用 go-keyring 直读 OS 钥匙串** —— 否决：跨平台依赖、且钥匙串条目与「哪个 host / 哪个
   账号」的映射由 credential helper 定义，绕过 helper 等于自造一套多账号猜测逻辑。
3. **只在 `init` 时取一次令牌写进 `.env`** —— 否决：把凭证落到工作目录，滚回泄漏面。
4. **完全不校验 host、只打印来源** —— 否决：`base_url` 在入库文件里，等于把「跑一条命令」
   变成「交出令牌」；这正是本次要堵的洞。

## 兼容与迁移

- env 路径的代码路径、错误文案、`--json` 字段全部不变，现有 CLI 测试应原样通过。
- `tracker.New` 是内部 API，无外部消费者；一次签名变更不产生迁移成本。
- 已有 `external_tracker` 段无需改动：`token_env` 仍是「首选来源名」，只是不再是唯一来源。

## 回滚

改动集中在两个新文件 + `tracker.go` 一处调用 + `azure.go` 一处鉴权分叉。回滚 = revert 单
commit，配置与数据零残留（不写盘、不缓存）。
