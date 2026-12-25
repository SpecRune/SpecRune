# 外部任务追踪

> 覆盖任务正文的两种归属（本地 md / 在线 issue）、`task tracker` 与 `task doc` 的命令面、
> issue body 的分节与漂移判据。磁盘侧 `meta` 键见 req:core/disk-format#task-json-keys。

---

## 两种模式 {#tracker-modes}

任务正文的权威只有一处，由 `.specrune/config.yaml` 的 `external_tracker.mode` 选定：

| 模式 | 正文权威 | 本地产物 | 缺省 |
|---|---|---|---|
| `local` | 任务目录下的 `prd.md` / `design.md` / `implement.md` | 与引入模式前**逐文件相同** | 是 |
| `online` | 远端 issue 的 body（分节见下） | `task.json` + `implement.jsonl` + `check.jsonl`（入库）+ 正文缓存（不入库） | 否 |

- **缺省 `local`**，且 `external_tracker` 段存在但没写 `mode` 时也按 `local` 读：老仓库里配了镜像的
  项目不会被静默换成语义（req:external-tracker#tracker-modes）。
- 在线模式下 `task create` 不再生成三份 md，只留身份文件；正文缓存写
  `.specrune/.runtime/tasks/<任务>/body.md`——`.runtime/` 整体可删、gitignored、自动重建；
  归档时顺手清掉该任务的缓存（任务离开活跃树后没东西读它，留着只会和复用同一 slug 的
  新任务相撞），清不掉只告警、不影响归档。
- 缓存带 front matter（`source` / `fetched` / `hash`）。注入、拆分闸门等**只读缓存，绝不联网**：
  注入每个 prompt 跑一次且 fail-open，联网会把延迟与失败带进主流程。
- 缓存缺失时：注入**不退化成注入本地 md**，而是空手并在**注入块开头**说明「正文缓存缺失 + 恢复命令」
  （stderr 的告警子代理看不见），拆分判据按 0 计（宁可漏拆也不阻塞）。
- 模式参与注入与闸门判定：本地模式不读缓存（残留缓存不得污染），在线模式优先缓存（残留 md 不得压过权威）。
- 注入的 SESSION CONTEXT 也跟着模式走：在线任务的「有 PRD」判据是缓存里的 prd 分节，
  提示行指向 `specrune task doc <任务> prd`（缓存缺失则指向 `--refresh`）——否则 hook 会对
  代理说「这个任务没有 PRD」，而正文其实在 issue 里。派发出去的 implement / check / research
  角色文件同样给 `task doc` 的读法。
- 回滚 = 把 `mode` 改回 `local`（`specrune init --tracker local` 只改这一行）；
  `task doc --refresh` 或 `task tracker adopt --remove` 之后本地 md 可随时由缓存重建。

验证：go test ./internal/cli ./internal/tracker（两种模式与文档缓存断言）。

## 命令面 {#tracker-command-surface}

`task tracker` 自成一级子命令族，清单只有 `trackerSubcommands`
（`core/internal/cli/tracker.go`）一张——`taskSubcommands` 里只登记 `tracker` 这一项。

| 形态 | 读点 | 语义 |
|---|---|---|
| `task tracker init [<任务>] [--type --owner --project --token-env --base-url --work-item-type] [--no-probe] [--token-source <来源>]` | `trackerInit` | 带配置旗标 = 首次配置，写 `external_tracker` 段，段已存在则**拒绝覆盖**（不做迁移）；不带旗标 = 读配置 + 探测平台，给了任务就写仓级引用。缺旗标的 usage 判定在 `requireRepo` 之前。`--no-probe` 写完段就停，不要求 token、不联网——setup 阶段只落「用哪种追踪」这个项目级决定，token 是机器级凭证；不带它时默认路径要拿到令牌（`env` → 本机已登录凭据的兜底链，见 [令牌来源与 host 闸](#tracker-credentials)）。`--json` 载荷的 `probed` 如实反映是否探测过，探测过时还带 `token_source` |
| `task tracker link <任务> <issue URL>` | `trackerLink` | 从 URL 解析平台 / owner / project / 号码；与 config 不一致时**硬错**而不是警告——错位时 `meta.tracker` 记 URL 侧、push/pull 走 config 侧，push 会去更新**错仓库**的 issue。Azure 的 work item URL 例外：owner/project 由 config 裁定（见 [ADO URL 形态](#ado-url-shapes)） |
| `task tracker link-pr <任务> <PR/MR URL>` | `trackerLinkPR` | 记 `meta.pr_ref = 平台:owner/project#号码`，供 `comment` 选落点；URL 的平台或仓库与 config 不一致时硬错（评论会发到别处的号码上）。Azure 的 PR URL 与平台评论端点直接拒绝 |
| `task tracker comment <任务> [<文件>] [--pr <号码>\|--issue] [--stdin] [--list] [--token-source <来源>]` | `trackerComment` | 落点优先级：显式 `--pr` > 显式 `--issue` > `meta.pr_ref` > `meta.tracker`；都没关联则报错（不建野 issue）。正文来自文件或 `--stdin`，**空正文是用法错**；`--pr` 与 `--issue` 互斥。只追加留言，**不提交 review 状态**（REQUEST_CHANGES / APPROVE）——用个人 token 冒充批准会把「agent 评审」记成「用户批准」，且只有 GitHub 有原生 review 状态（GitLab 要 Premium、Azure 只有投票）。`--list` 列已有评论，按时间正序全部打印；超过 20 条时打印**最新**窗口的 20 条，并在开头另报被省略的较早条数（`--json` 拿全量） |
| `task tracker push <任务> [--token-source <来源>]` | `trackerPush` | 无 issue 号码 → 创建 issue 并把号码写回 `meta.tracker`；有号码 → 更新。状态映射：`completed` → closed，`canceled` → closed + not_planned，其余 → open。Azure DevOps 只推 title/body，不推状态（`System.State` 依赖 process）。**在线模式不推 body**：issue body 就是正文权威，用「描述 + PRD 路径」那份覆盖它等于一次收尾推送抹掉 prd/design/implement 三节；push 只推标题与状态，顺手把响应里的正文写进缓存。本地模式反之——issue 是 md 的镜像，body 跟着 md 走 |
| `task tracker pull <任务> [--token-source <来源>]` | `trackerPull` | 只读远端状态写 `meta.tracker_remote_state`，**不改本地 `status`**——本地状态只有 `task set-status` 写 |
| `task tracker adopt <任务> [--remove] [--token-source <来源>]` | `trackerAdopt` | 把本地三份 md 迁进远端分节后删本地；`--remove` 只删本地不写远端，因此逐节确认远端确有该分节才删，否则本地保留并告警。仅在线模式可用 |
| `task doc <任务> [<prd\|design\|implement>] [--show\|--set --stdin\|--refresh] [--token-source <来源>]` | `taskDoc`（`internal/cli/taskdoc.go`） | 在线模式读 / 写 / 刷新分节；本地模式读 / 写 md。`--set` 空输入是 UsageError；`--refresh` 不接受文档名，`--show` 与 `--set` 互斥（都报 usage 错，不静默取一个） |

`specrune init` 的追踪选项：`--tracker local\|online`、`--tracker-type`、`--tracker-owner` /
`--tracker-project`（GitHub 的 owner/repo 同此）、`--tracker-work-item-type`（仅 Azure DevOps，
对应 `external_tracker.work_item_type`，空值缺省 `Task`）；无旗标且是终端时按同一顺序问，`--json` 视为
非交互（缺字段报 usage 错，不弹问、不写半截配置）。只给平台字段（`--tracker-type` /
`-owner` / `-project`）而不给 `--tracker` 时同样视为 online，不弹问——非交互入口只有这些字段可给。
推断的前提是 `--tracker` **本体没出现**：`--tracker=` 与裸 `--tracker` 报
`--tracker 需要一个值（local / online）` 的用法错。判断「给了追踪旗标」用
`trackerInitFlagNames()` 一张表，与一屏预览的放行判据（`hasAnyExplicitInitIntent`）共用。

平台字段**写成空值**（`--tracker-owner=`）或**裸用**（被解析成布尔）同样是用例错，报
`--tracker-owner 需要一个值`。`--tracker local` 配上平台字段也是矛盾用法，无段时报用法错。
`trackerPlatformFlagGiven()` 只回答「平台字段出现过没」，与「是否该据此推断 online」
（`hasTrackerPlatformFlags()`，还要 `--tracker` 本体没出现）是两件事。

`external_tracker` 段已存在时，平台字段**总是**先做一致性校验且排在「mode 为空就返回」之前。
`init --tracker <local\|online>` 只改 `mode` 这一行（其余内容逐字保留）；同时给出的平台旗标
必须与段内一致，否则报错——`init` 不覆盖已有段。切到 online 时若段内 `type` / `owner` /
`project` / `token_env` / `base_url` 有空位，`FillExternalTrackerFields()` 只补空位
（已有值、注释、键序逐字不动）。

段内字段有空位时就补，不必先切 online：裸 `init`（不给 `--tracker`）发现段里 `owner:` 空着
也会补上，否则手写段只能靠手改。补不出任何东西时不写盘、不打成功行——退出码 0、零字节变化
却被报成「已补齐」比不说更贵。一样的道理，`base_url` 也算空位（自托管实例漏了它会拿 SaaS 的
API 地址），但 SaaS 平台的 `base_url` 本来就该空，所以「空位」只决定要不要再看一眼探测，
最终写不写由实际补出来的值决定。

平台与 owner/repo 的缺省值**从 git remote 探测**：`DefaultRemoteName()` 取 `origin`（没有就取
列表第一个），`GitRemoteURL()` 读 URL，`DetectTrackerFromRemote()`（`internal/cli/tracker_remote.go`）
做纯字符串解析——认 `git@host:path`、`ssh://`、`https://` 三种形态（`.git`、末尾斜杠、userinfo、
端口均可），按 host 判平台：`github.com` / `gitlab.com` / `dev.azure.com` /
`*.visualstudio.com` / `ssh.dev.azure.com` / `vs-ssh.visualstudio.com`，以及 host 名含 `github`
或 `gitlab` 的自托管实例（这两种同时填 `base_url`：GitHub 写 `https://<host>/api/v3`，GitLab
写 `https://<host>`，因为 GitLab 客户端自己会拼 `/api/v4`）。GitLab 的 owner 取完整 group
路径（`g/sub`），Azure 的 `project` 取 project 段而非仓库名。三朵云之外的 `_git` 形态（自托管 ADO Server）见 [ADO URL 形态](#ado-url-shapes)。host 同时含两个品牌名
（`github-gitlab.corp`）时不猜，返回 false 让人来选；`www.` 前缀归一后不算自托管，否则会写出
一个不存在的 `https://www.github.com/api/v3`。

探测的三条边界：

- **显式旗标优先**，探测只补空位；三个平台字段都由旗标给全时连 `git` 都不跑。
- **认错比不认坏**：host 认不出、路径段数不对、`file://` 与本地路径一律返回 false，调用方
  退回原来的交互问答/用法错，不新增错误。显式平台与探测平台不一致时也不混填
  owner/repo——那属于另一个平台，拼起来过不了 `Validate`。
- 探测纯本地，不发网络请求、不向上或向下搜索其他 git 仓库（父目录不是
  仓库时猜子目录会猜错），`--no-probe` 的语义不受影响。坐标读的是 `.git/config` 里的
  **原始** `remote.<名>.url`，不是 `git remote get-url` 的输出：后者会应用
  `url.<base>.insteadOf`，公司环境把 `dev.azure.com` 指到本机镜像/网关是常见做法，
  用改写后的 host 当坐标会让平台认不出、宿主闸把已登录的凭据判成外发。一个 remote 配了
  多条 URL 时取第一条（fetch 那条，与 `git remote get-url` 的缺省同一条；`git config --get`
  返回的反而是最后一条，即 push 地址）。两者不同时
  输出一行「origin 的 URL 被 git 的 url.*.insteadOf 改写为 X」，改写后的值只用于诊断。

探测静默生效，所以结果必须可见：非 `--json` 时在 OK 行后打一行
`追踪配置来自 git remote origin（github:o/r）`；`--json` 的输出多一个
`tracker` 对象（`source` / `type` / `owner` / `project`），`source` 三种取值：
`git-remote:<remote 名>`（坐标来自 remote）、`flags`（坐标全由命令行旗标给出）、
`default`（只把 `token_env` 按平台缺省名补齐，坐标一项未动）；没动追踪段时整个键省缺。
探测落空且即将进入交互问答时多打一行
`未从 git remote 自动探测到平台，下面几项需要手填：`——不是错误，退出码不变。

两条跨命令约束：

- **token 不落 config**，config 里只存变量名（`external_tracker.token_env`）。
  `.specrune/config.yaml` 是入库文件，写进 token 值等于把凭证提交进 git；
  令牌的取得顺序与 host 闸见 [令牌来源与 host 闸](#tracker-credentials)。
- **issue body 里的 PRD 链接用仓库相对路径**（`filepath.Rel` 后转斜杠），不是本机绝对路径：
  body 发到远端，绝对路径会泄露用户名与本地目录布局。
- **在线模式的 CLI 级测试必须显式写 `mode: online`**（夹具里 `Config.Mode = ModeOnline`，或 `SetTrackerMode`）。
  只写 `external_tracker` 段而漏 `mode:` 时，命令静默走本地分支——push 不联网、comment 报「没有 external_tracker 段」
  以外的错，测试看上去全绿却一条在线路径也没跑。同理，断言「请求打到 issue 还是 PR」要用 issue/PR **路径不同**的平台
  （GitLab），GitHub 的 issue 与 PR 共用 `comments` 端点，号码对就绿。
- **在线模式下 `pr_url` 记 issue URL**：看板拿它做可点链接，`meta.tracker` 是结构化身份
  （`平台:owner/project#号码`）。两者同源，`pr_url` 不再是「PR 专用」。

验证：go test ./internal/cli ./internal/tracker（命令面、平台判定与在线模式断言）。

## Azure DevOps 的 URL 形态 {#ado-url-shapes}

`external_tracker.base_url` 的语义只有一条：**到 collection 之前为止的前缀**。

| 站点 | `base_url` | owner 在哪儿 | 请求路径 |
|---|---|---|---|
| 云 | 空（缺省） | 路径 | `/{owner}/{project}/_apis/...` |
| 旧域名 | `https://{org}.visualstudio.com` | 主机名 | `/{project}/_apis/...` |
| Server | `https://{server}[:port][/tfs]` | 路径（collection） | `/{owner}/{project}/_apis/...` |

- 旧域名不拼 owner：`{org}` 已在主机名里。所有端点共用同一个前缀函数。
- `tracker.New` 拒绝路径至少两段、末段等于 `owner` 的 `base_url`；以两段为前提，`https://server/tfs` 配同名的 collection 不误判。
- 自托管 remote 探测：`_git` 前至少两段 → owner 取前第二段、project 取前一段、base_url 取 `_git` 之前；scheme 与端口保留（内网 http:8080），scp 按 https。
- work item URL 按 config 解：`{base_url 路径}/[{owner}/]{project}/_workitems/edit/{id}`，错位时报错并给出期望形态——`/tfs/{project}/…` 与 `/{collection}/{project}/…` 同形，猜最后两段会打到别处。
- `external_tracker.work_item_type` 只决定 Create 的工单类型（路径段 URL 转义，含空格如 `User Story`），
  空值缺省 `Task`；非 `azure-devops` 平台非空即硬错，空值不写盘。Probe / Get / Update / 评论不看该字段，
  也不校验类型是否存在（由端点回答）。`tracker init --work-item-type` 首写，`specrune init --tracker-work-item-type`
  对已有段只能补空位 / 校验一致，不能覆盖已有值。
- 交互式 `init` 会追问空 `base_url`（回车 = 云）。

验证：go test ./internal/tracker（ADO URL 形态断言）。
## 令牌来源与 host 闸 {#tracker-credentials}

令牌只来自两处，**永远不读 `config.yaml`**：`external_tracker.token_env` 指向的环境变量，
以及本机已登录的 CLI 凭据。类型只有一个：`tracker.Credential{Token, Scheme, Source}`
（`core/internal/tracker/credential.go`，`Scheme` = `pat` | `aad`）。取令牌是 CLI 的职责
（`core/internal/cli/tracker_cred.go`），把 `Credential` 变成鉴权头才是平台的职责——
`tracker.New` 的入参因此是 `Credential` 而不是裸字符串。

| 来源 | 拿令牌的命令 | 平台 | Scheme |
|---|---|---|---|
| `env` | — | 全部 | `pat` |
| `gh` | `gh auth token --hostname <host>` | GitHub | `pat` |
| `glab` | `glab config get token --host <host>`（再用 `is_oauth2` 判 scheme） | GitLab | `pat` / `oauth` |
| `git-credential` | `git credential fill`（stdin 给 `protocol=https` + `host`） | 全部（https 凭据） | `pat` / `oauth`（GitLab 的 `username=oauth2`） |
| `az` | `az account get-access-token --resource 499b84ac-1321-427f-aa17-267ca6975798` | Azure DevOps | `aad` |

- **顺序**：`env` 命中即用（旧行为，优先级不变）；`auto` 兜底依次试 `gh`（仅 GitHub）/
  `glab`（仅 GitLab）/ `git-credential`（全部）/ `az`（仅 Azure DevOps）。
- **GitLab 的鉴权头**：`oauth` scheme 发 `Authorization: Bearer`，PAT / 项目 / 组令牌继续发
  `PRIVATE-TOKEN`；`oauth` scheme 只允许 GitLab（`tracker.New` 拒绝其它平台）。glab 浏览器
  登录是 OAuth2（access token 默认 2 小时过期），`glab config get token` 只读持久化值、不触发
  刷新；auto 链用 `glab config get is_oauth2 --host <host>` 判 scheme，OAuth 令牌再看
  `glab config get oauth2_expiry_date --host <host>`，距过期不足 5 分钟或读不到过期时间时
  跑一次 `glab api --hostname <host> user` 触发 glab 自己的刷新并持久化，然后重读令牌。
  `glab` 的 stdout 就是令牌本身，失败诊断只允许 stderr 摘要，绝不把 stdout 拼进错误。
  git-credential 在 GitLab 上返回 `username=oauth2`（glab 作为 git credential helper 的记录）
  时同样按 `oauth` 处理。
- **host 闸**：`base_url` 为空（SaaS 默认）→ 本机凭据直接可用；`base_url` 有值 → 只有它的 host
  与本仓库 git remote 的 host 相同才自动复用，否则报错并给两条出路（`export <token_env>`，或
  `--token-source` 显式越闸）。取令牌用的 host 是**站点** host（`github.com`），
  `base_url` 的 `api.` 前缀只在 `github` 上剥掉——`api.gitlab.corp` 这类自托管站点里 `api.`
  是主机名的一部分，剥了就去错主机要凭据、闸也会误判不同源。
- **`--token-source`**：`auto|env|gh|git-credential|az`。显式值跳过 host 闸、**不写** config；
  来源与平台不匹配（`gh` 对 GitLab、`az` 对 GitHub）在跑命令前就报错。`init --no-probe` 不取
  令牌也要先校验取值，`task doc` 只在 `--refresh` / `--set` 上认它（读路径不联网）。闸拒绝时
  提示的「可显式指定的来源」只按平台过滤（GitLab 不列 `gh`），`az` 对 Azure 总是列出。
- **AAD 与「云」的判据**：PAT 走 `SetBasicAuth("", token)`、AAD 走 `Authorization: Bearer`，二选一不混发；`tracker.New` 只校验「AAD 仅用于 azure-devops」，不按 `base_url` 拒 AAD。自动兜底链对非云 `base_url` 不追加 `az`（attempts 记一行「按 host 判据推断可能只认 PAT；要强制尝试请加 --token-source az」），显式 `--token-source az` **真的会跑**并在 stderr 警告「非云域失败会以 401/403 回报」。裁定权交给端点；理由见附录。
- **`--token-source env`** 要求 env 已设置，落空直接报错，不退化到兜底——显式指定就是不许
  别的来源顶上。
- **不缓存**：每次命令现取。`az` 的 Entra 令牌约 1 小时过期，缓存它等于自带一个过期时钟。
- **子进程**：每次调用 5 秒超时、不经 shell、链预算 `3 × 5s`（hang 住的助手不能拖死整个命令）；预算耗尽记「链预算耗尽，未执行」，不让后面没跑的命令背锅。每次调用设 `WaitDelay`、按进程树收尾（Unix 新进程组 `-pid`，Windows `taskkill /F /T`），子进程环境强制 `GIT_TERMINAL_PROMPT=0` / `GCM_INTERACTIVE=never` / `GCM_GUI_PROMPT=false` / `GLAB_NO_PROMPT=1`。stderr 摘要里形如 `password=` / `x-access-token=` / `username=` / `token=` / `Authorization:` 的行一律丢弃；保留行里 URL 的用户信息段（`user:pass@` 或 `<token>@`）抹成 `***@`。理由见附录。
- **可见性**：来源不是 `env` 时人读输出补 `（令牌来源: gh:github.com）`；`--json` 载荷带
  `token_source`（`env` 形态是 `env:<变量名>`），覆盖所有需要令牌的命令：`tracker init`、
  `push` / `pull` / `comment` / `adopt`、`doc --refresh` / `--set`、`task create`（在线模式建
  issue 时）。错误里只出现来源名与变量名，绝不含令牌值。
- **裸 `--token-source`**：漏写取值是用法错，不落 `auto`。
- **env 只警告不拦截**：env 是用户显式导出，`base_url` 与 remote host 不一致时往 stderr 打
  一行警告（连「没有可用 remote、无法确认同源」也警告）；硬闸只对自动兜底生效——否则一条
  `--base-url` 打错就会把人挡在门外。警告走明文 stderr、不经样式层：`--json` 的检查点连
  stderr 里的 ANSI 都不允许有。
- **空令牌直接拒绝**：`Credential.normalize` 不接受空令牌，不悄悄退化成匿名请求
  （匿名访问私有 issue 只会得到 404，诊断成本远高于提前报错）。

验证：go test ./internal/tracker ./internal/cli（令牌来源顺序与 host 闸断言）。

## 正文分节与漂移 {#tracker-body-sections}

在线模式下三份正文按固定顺序拼在一个 issue body 里，每节以 marker 开头：

```
<!-- specrune:prd -->
…prd 正文…
<!-- specrune:design -->
…design 正文…
<!-- specrune:implement -->
…implement 正文…
```

- **分节而不是评论**：三平台评论 API 语义不一（Azure work item 评论历史是 HTML），
  分节只需一次 `Update`，单一路径可测；偏离 design.md 原案的理由记在该任务 design.md。
  唯一例外是 `review`（评审台账）：它是 PR/issue 产生之后的评审结果，不是任务正文——走
  `task tracker comment` 追加评论。评论天生 append-only，与「一轮一条」的台账结构同构，
  也不会把台账塞进 `prd`/`design`/`implement` 的注入白名单。台账本体仍是本地 `review.md`
  （review 一轮只允许写它），云端评论是主会话另起的显式动作，评审轮本身不联网。
- 首个 marker 之前的文本只在**没有** prd 分节时算 prd（兼容 11-30 的纯描述 body 与手写 body）；
  已有 prd 分节时它只是 issue 自己的描述，`--set prd` 只改分节、不吞掉这段描述。
- 渲染顺序固定为「无主文本 → prd → design → implement」；未知 marker 的文本留在原位不动，
  既不重排也不丢（判据是 marker 行本身，不是节名白名单）。
- 漂移 = 缓存 front matter 的 `hash`（规范化后 sha256）与远端当前 body 不等。
  `task doc --refresh` 重新拉取并报告**哪几节**变了；`task show` 在能联网时也判定一次、报一行
  漂移（不改写缓存——读命令无副作用），抓不到远端就打缓存并说明，退出码仍是 0。
  缓存 `source` 与 `meta.tracker` 不符（任务 re-link 过）时视为无缓存：旧 issue 的正文不得冒充新 issue。
- `--set` 以**远端当前 body** 为基底（不是缓存）：远端可能已被别人改过，拿缓存当基底会整份覆盖掉。
- 在线任务残留的 `prd.md` 等文件不参与注入，`task show` 单独列一行「本地残留」，`adopt` 负责迁走。
  判据是「该任务已关联具体 issue 号码」：仓库切到 online 但还没关联 issue 的老任务，本地 md
  仍是它的正文，照旧注入、照旧计数。
- Azure DevOps 的 `System.Description` 是 HTML 字段：marker 写成 HTML 注释因此不会显示、
  往返不丢内容，但 Markdown 在 Azure 侧只能渲染成一段流水。第一版接受这个渲染差异。
- `task create` 建 issue 失败**不回滚任务**：只追加 warning，并同时给出 `task tracker push`（新建）
  与 `task tracker link`（认领已建好的 issue）两条补建路径——否则重试会留下孤儿 issue。
  补建走的是同一形态的正文（prd 分节 + 需求骨架），因此建号后即可注入，不必再手工 `--set prd`。
- `task archive` 在在线模式下若本地记的 `tracker_remote_state` 是平台侧的「还没收尾」状态
  （GitHub/GitLab 的 `open`/`opened`、Azure 的 `New`/`Active`/…，判据是「不在已收尾黑名单里」），
  追加一条「收尾请跑 `task tracker push`」warning；归档**不联网**，也不自动推状态。

验证：go test ./internal/tracker ./internal/cli（正文分节与漂移判定断言）。

## 附录 {#tracker-credentials-appendix}

- **AAD 与「云」的判据（来历）**：`base_url` 的 host 后缀（`dev.azure.com` / `*.visualstudio.com` / `*.azure.com`）只是「是不是云」的推断，不是事实：云 ADO 走公司网关时 host 不是云域，内网 Server 本来就只认 PAT——两种都不是 host 名能裁定的，所以裁定权交给端点。
- **子进程收尾（来历）**：只杀直接子进程不够——凭据助手的孙进程握着继承来的 stdout 管道时 `cmd.Run` 会一直挂在读管道上，5 秒预算形同虚设。git 缺凭据时直接读 `/dev/tty`（重定向 stdin 拦不住），GCM 还会弹 GUI，在 agent 里那等于永久挂起；凭据助手出错时常把整条 URL 回显进诊断句，所以用户信息段要抹掉。
- **host 闸与裸旗标（来历）**：`config.yaml` 是入库文件，一条 PR 就能把 `base_url` 改到任意主机，本机已登录的令牌不该跟着走。裸 `--token-source` 静默落 `auto` 等于按兜底链换来源，正是该旗标要消灭的事（与裸 `--pr` 同一处置）。

验证：人工审阅（凭据来源背景记录）。
