# init --tracker 从 git remote 探测平台与 owner/repo

## Goal

`init --tracker` 不再让人手打平台 / owner / repo：从本仓库的 git remote 解析出这三项直接采用，
并顺手修掉 `--tracker` 在已有 `external_tracker` 段时静默什么都不做的问题。

## Confirmed Facts

**触发这次改动的现场**（`C:\Users\jiasui\Documents\Repos\msime-rust` 的非 git 父目录里跑 init，
终端问答依次出现「该项目已初始化。要做什么？ / 任务追踪用本地文件还是在线平台？ / 用哪个平台？ /
owner / group / organization: 不能为空。 / repo / project:」——同一个仓库的 `origin` 里
`owner/repo` 早就有了，却要人再抄一遍）。

**交互问答的位置**：`core/internal/cli/tracker_mode.go:213` 平台菜单（GitHub / GitLab / Azure
DevOps 三选）、`:230` `askValue("owner / group / organization")`、`:242` `askValue("repo / project")`，
三者都在 `if cfg.X == "" && interactive` 下，显式旗标给了就跳过。

**现场复查（先按上述判断写了 prd，再跑真实二进制核过，改正两处）**：

- 用 `bin/specrune.exe` 实测 `init --tracker`（裸用）→ **退出码 2**，报 `--tracker 需要一个值（local / online）`
  （`tracker_mode.go:118` 的 `trackerFlagGiven(flags) && mode == ""` 分支），且已有测试
  `TestInitTrackerRejectsEmptyModeValue`（`core/internal/cli/tracker_doc_test.go:314`）专门锁这个行为、注释写着
  「写了但写错，不能被推断成 online 吞掉」。→ **不改成 online**，本任务不碰这条。
- 用同一二进制实测「先 local 再 `init --tracker online`」：`SetTrackerMode` 正常把 `mode:` 从 local 改
  online，`type/owner/project/token_env` 逐字保留（`tracker_mode.go` 的 `plan.Switch` 分支已工作）。
- 所以现场那三问的真实原因是：**init 根目录没有 `external_tracker` 段，走的是新建段的交互路径**。

**现场根目录的确切形状**（决定「探测」在哪个目录做）：`C:\Users\jiasui\Documents\Repos\msime-rust`
本身**不是 git 仓库**（`git rev-parse --show-toplevel` 报 not a git repository），它下面只有 `msime/` 是
仓库，其 `origin` = `https://github.com/metasequoiaime/msime.git`——**仓库名是 `msime`，而
`msime-rust/.specrune/config.yaml:150` 记的是 `project: msime-windows`**。所以「向下找个 git 仓库」这种
猜测在这里会猜错，本任务不做（见 Out of Scope）。

**唯一真正的缺口**：新建 `external_tracker` 段的路径要三个答案（平台、owner、project），而这三个答案就在
`git remote get-url origin` 里。

**另一半缝隙**：`plan.Switch` 只改 `mode` 一行，若段内 owner/project 原本为空（手写段、迁移来的段），
切到 online 会得到一个过不了 `tracker.Config.Validate` 的段——`tracker_mode.go:185-200`。

**已有的可复用件**：
- `core/internal/specrune/git.go:139 func HasGitRemote(dir string) bool`（`git remote` 非空）、
  `:115 func RunGit(args []string, dir string) (code int, out string, err error)`。**没有**「取 remote
  URL」的封装，需新增。
- `core/internal/cli/tracker_pr.go:325 func parsePullURL(rawURL string) (platform, owner, project
  string, number int, err error)`：已能按 URL 形状判 github / gitlab / azure 并取 owner（GitLab 含
  `g/sub` 多级 group）——但只认 `.../pull/N` 与 `.../-/merge_requests/N` 形态，不是 remote URL 形态。
- `tracker.DefaultTokenEnv(platform)`（`core/internal/tracker/tracker.go`）：github→`GITHUB_TOKEN`、
  gitlab→`GITLAB_TOKEN`、azure-devops→`AZURE_DEVOPS_TOKEN`，`resolveTrackerInit` 已在 `TokenEnv` 为空时调它。
- `specrune.SetTrackerMode(repoRoot, mode string) error`（`core/internal/specrune/config.go`）：只改
  `mode:` 一行，注释与其余字段逐字保留，`fileEOL()` 保持行尾风格；段不存在时报错指向 init。
- `specrune.SetExternalTracker(repoRoot, tracker.Config) error`：段已存在时**拒绝**覆盖（报错要求手改）——
  所以「切 mode + 补在线字段」不能靠它，得按字段分开写。

**本仓现状**：`origin` = `git@github.com:SpecRune/SpecRune.git`（SSH 形态，无 `.git` 之外的怪癖），
`git remote get-url origin` 可用；非 git 目录（如 `msime-rust` 的父目录）必须安静退化为现有交互。

**测试现状**：`core/internal/cli/tracker_mode_test.go` 已覆盖裸 `--tracker` 的解析、`--tracker local`
菜单绕过、`--json` 非交互报用法错、`trackerFlagsMatchSection` 不一致报错、段已存在时只改 mode。
尚无 remote 探测相关用例；`parsePullURL` 有表驱动 `TestParsePullURL`（`tracker_mode_test.go:543`）。

## Requirements

**探测（只读，不发网络请求）**

1. 新增 `specrune.GitRemoteURL(dir, name string) (string, error)`：`git remote get-url <name>`，非 git
   仓库或该 remote 不存在时返回错误（调用方据此静默退化）。
2. 新增 `func DetectTrackerFromRemote(url string) (tracker.Config, bool)`（放 `core/internal/cli/`，
   与 `parsePullURL` 同层），支持：
   - SSH scp 形态 `git@github.com:o/r.git`、`git@ssh.dev.azure.com:v3/org/project/repo`
   - SSH URL 形态 `ssh://git@host:port/o/r.git`
   - HTTPS 形态 `https://host/o/r.git`、带 userinfo、带端口、末尾 `/`、有/无 `.git`
3. 平台判定按 host，且**只认能确定的**：
   - `github.com` → `github`；`gitlab.com` → `gitlab`；`dev.azure.com` / `*.visualstudio.com` → `azure-devops`（路径取 `/_git/<repo>` 前两段为 org/project）
   - host 名含 `github` / `gitlab`（自托管）→ 对应平台，并把 `base_url` 写成
     `https://<host>/api/v3`（GitHub Enterprise）/ `https://<host>`（GitLab）
   - 其余 host → `false`，不探测
4. remote 选择：优先 `origin`；没有 `origin` 取 `git remote` 列出的第一个，并把实际用的名字带进提示语。
5. 显式旗标优先：任一平台字段由旗标给出就以旗标为准，探测只补空位；旗标已给全时连探测都不做。
6. 探测失败（无 remote / 认不出平台 / 路径段数不对）→ **完全退化成现状**（该问什么问什么），不新增错误。

**不动的既有行为**

7. 裸 `--tracker` / `--tracker=` 继续报用法错（退出 2）——`TestInitTrackerRejectsEmptyModeValue` 锁着，
   本任务不改。`plan.Switch`（段已存在→只改 mode）的既有行为也不改。
8. 未给任何 `--tracker` 旗标且段已存在 → 行为完全不变（不写、不报错）。

**切 online 时补空字段（唯一的写入扩展）**

9. `plan.Switch` 的目标是 online、且段内 `type`/`owner`/`project` 有空位时，按「旗标 → 探测 → 留空」补；
   只往段里追加/回填空位，已有值逐字不动。全都有值时不写第二遍（保持现在「只改 mode 一行」）。

**可见性**

10. 非 `--json` 时在 `applyTrackerInit` 成功的 OK 行之后补一行来源说明：
    `追踪配置来自 git remote origin（github:o/r）`；`--json` 输出里加
    `"tracker": {"source": "git-remote:origin", "type": "github", "owner": "o", "project": "r"}`。
11. 探测被跳过（根目录不是 git 仓库 / 没有 remote / 认不出 host）且本次要写新段时，非 `--json` 打一行
    说明：`当前目录不在 git 仓库里（或 remote 认不出平台），平台与 owner/repo 未自动探测`。
    这不是错误，退出码不变。
12. 探测**不能**改变 `--no-probe` / 联网探测的现有语义——探测是纯本地字符串解析。

**规格**

13. `.specrune/spec/external-tracker.md` 里 `init --tracker` 的段落补「平台/owner/repo 缺省从 git remote
    探测，旗标优先」；`cli-commands.md` 的 `init` 段落已有 349 行把追踪面部指到
    `req:external-tracker#tracker-command-surface`，不在此重复。

## Acceptance Criteria

- [x] 在 `origin = git@github.com:o/r.git` 的仓库里跑 `init --tracker online`（含交互终端，不给平台旗标），
      不再出现「用哪个平台？ / owner / group / organization / repo / project」三问，`config.yaml` 得到
      `mode: online`、`type: github`、`owner: o`、`project: r`、`token_env: GITHUB_TOKEN`，终端有一行
      `追踪配置来自 git remote origin（github:o/r）`。（裸 `--tracker` 不带值仍退出 2，那是上一任务的
      既定契约、本任务不改；现场那三问走的是 `init` 菜单选 online 或 `--tracker online` 这条路径。）
- [x] GitLab（`https://gitlab.com/g/sub/p.git`，owner 取 `g/sub`）、自托管（`git@github.corp.example:team/repo.git`
      → 按 host 名判平台、`base_url` 写 `https://<host>/api/v3`）、Azure（`https://dev.azure.com/org/proj/_git/repo` 与
      `git@ssh.dev.azure.com:v3/org/proj/repo`）各自解析正确；无 remote / `git@example.com:a/b.git`
      这类认不出的 host / 非 git 目录三种情况退回现有交互且不报错。
- [x] 给 `--tracker-owner` 时以旗标为准、探测只补 `type`/`project`；三个平台字段都由旗标给全时
      完全不调 `git`（用 PATH 里放一个会写标记文件的假 `git` 来断言）。
- [x] 段已存在且 `mode: local` 时 `init --tracker online` 把 mode 切到 online 并保留段内原字段（`token_env`
      等逐字不变）；段内 owner/project 为空时用探测值补上，非空时逐字不动。裸 `--tracker` 仍然退出 2。
- [x] 根目录不是 git 仓库（或 remote 认不出 host）时行为与今天一致：三个问题照旧弹，额外多一行「未自动探测」
      说明，退出码与今天相同。
- [x] 门禁全绿：`cd core && gofmt -l ./internal` 无输出、`go vet ./...` exit 0、`go test ./...` 全绿。

实现期发现并一并修掉的缺陷：段存在但缺 `type`（如手写的 `external_tracker:\n  mode: local`）时，
`Config.ExternalTracker()` 因「type 为空即视为未配置」返回 false，`resolveTrackerInit` 于是走新建段分支，
`SetExternalTracker` 报「段已存在，拒绝覆盖」——老仓库切 online 直接走不通。新增
`Config.ExternalTrackerSection()`（只回答「段在不在」）后，这条路径改走「只补空位」。

## Out of Scope

- `origin` 之外的 remote 优先级策略、多 remote 时让人选（只做「origin → 列表第一个」）。
- **向下/向上寻找 git 仓库**：`msime-rust` 本身不是仓库、其 `msime/` 的 remote 是 `metasequoiaime/msime`，
  而 `msime-rust/.specrune/config.yaml` 要的是 `msime-windows`——按目录猜会猜错，宁可不猜。
- 非 git 仓库的其他线索（目录名、`package.json` 的 `repository` 字段、`.git/config` 里的 `url` 之外的
  信息）。
- 探测后联网校验（列仓库、验 token、确认 issue 功能开启）——`--no-probe` 的语义保持现状。
- `specrune task tracker init` 的同类探测：本任务只动 `init --tracker`，tracker 子命令的问答维持原样。
- `SetExternalTracker` 的「段已存在就拒绝」策略本身（本任务用 `SetTrackerMode` + 缺键补齐绕开，
  不改那条拒绝语义）。
- 交互式 init 在 config.yaml 损坏时先弹追踪菜单的问题（已记在上一轮会话的 next-step，另行处理）。

## Open Questions

- 无。用户已在「探测结果直接采用、不弹问」与「预填待确认」「全静默」之间选择了前者
  （「本地文件还是在线平台」这一问保留：remote 存在不等于要用 GitHub Issues）。
- 留档（不阻塞本任务）：`msime-rust` 那一层理论上不该有 `.specrune/`（它是多个仓库的父目录，不是仓库）；
  而它下面的 `msime/` 才是仓库。在那层配追踪等于把 SpecRune 当跨仓库工具用，属另一件事。
