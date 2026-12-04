# 设计：init --tracker 的 remote 探测与 mode 切换

## 边界

三处改动，各自独立可测：

| 落点 | 新增/修改 | 职责 |
|---|---|---|
| `core/internal/specrune/git.go` | 新增 `GitRemoteURL(dir, name string) (string, error)`，`DefaultRemoteName(dir string) (string, error)` | 只负责调 `git remote get-url` / `git remote`，不解析、不判平台 |
| `core/internal/cli/tracker_remote.go`（新文件） | `DetectTrackerFromRemote(url string) (tracker.Config, bool)` | 纯字符串解析：URL 形态 → 平台/owner/project/base_url。零 IO、零网络 |
| `core/internal/cli/tracker_mode.go` | 改 `resolveTrackerInit` 的 `mode == ""`、`plan.Switch` 两条分支；新增 `trackerInitPlan.Source string` / `Fill bool`、`trackerGapFill()` | 决定「问 / 探 / 报错」的顺序，并记录来源与落盘方式（追加新段 vs 只补空位） |
| `core/internal/specrune/config.go` | 新增 `Config.ExternalTrackerSection()`、`FillExternalTrackerFields()` | 区分「段在不在」与「段可不可用」，并提供只补空位的写入 |

`applyTrackerInit` 增加 `Source != ""` 时的提示行；`--json` 分支补 `tracker` 对象。

## URL 形态与解析规则

先归一化成 `host + path`，再按 host 判平台：

```
git@github.com:o/r.git              → host=github.com             path=o/r
ssh://git@host:2222/o/r.git         → host=host                  path=o/r
https://user:pw@host/o/r.git/       → host=host                  path=o/r
git@ssh.dev.azure.com:v3/o/p/r      → host=ssh.dev.azure.com      path=o/p/r（Azure SSH 前缀）
https://dev.azure.com/o/p/_git/r    → host=dev.azure.com         path=o/p/_git/r
https://o.visualstudio.com/p/_git/r → host=o.visualstudio.com    path=p/_git/r
file:///c:/repos/x/.git             → 无 host → false（不探测）
```

| host 模式 | type | owner | project | base_url |
|---|---|---|---|---|
| `github.com` | github | 第 1 段 | 第 2 段 | 空（用内置 API） |
| `gitlab.com` | gitlab | 除末段外全部（`g/sub`） | 末段 | 空 |
| `dev.azure.com` | azure-devops | 第 1 段 | 第 2 段，仓库名在第 4 段（`_git` 之后） | 空 |
| `*.visualstudio.com` | azure-devops | host 首段（`o`） | 第 1 段，仓库在第 3 段 | `https://{host}` |
| host 含 `github` | github | 第 1 段 | 第 2 段 | `https://{host}/api/v3` |
| host 含 `gitlab` | gitlab | 除末段外全部 | 末段 | `https://{host}` |
| 其他 | — | — | — | → `false` |

段数不够或出现 `:` 之外的怪形态一律 `false`，绝不猜。

`TokenEnv` 由 `tracker.DefaultTokenEnv(type)` 填，和现有 `resolveTrackerInit` 一致。

## 决策

### 决策 1：探测结果直接采用，不弹问

**选择**：remote 能解析出平台/owner/project 时，这三项静默写入，「本地文件还是在线平台」这一问保留。

**原因**：三项都是可验证的事实（就是 remote 里写的），再问一遍是让人抄自己仓库的地址；而「要不要用在线
追踪」是产品选择，remote 存在不代表想要 GitHub Issues，所以那一问必须留。

**代价/权衡**：认错平台时用户看不见（只有一个来源提示行）。缓解办法是提示行显式写出 `github:o/r` 和
remote 名，跑 `init --tracker` 时一眼能看到；写错了改 `.specrune/config.yaml` 即可，且 `task tracker
init` 仍可覆盖。

**影响范围**：`resolveTrackerInit` 的三个 `askValue`/`chooseOption` 分支；非 git 仓库完全不受影响。

**重新评估条件**：如果出现「探测对了但用户不想要」的反馈多于「手填烦」，说明该改成预填确认。

### 决策 2：裸 `--tracker` 保持报错，不动

**选择**：`--tracker` 裸用 / `--tracker=` 继续退出 2，回到「`--tracker online` 必须写全」。

**原因**：这是已有行为且被 `TestInitTrackerRejectsEmptyModeValue` 锁着，测试注释明确写了「写了但写错，不能
被推断成 online 吞掉」——改成 online 等于把一个故意设计的栅栏拆掉。而且它是现场问题的无关项：现场根目录
根本没有 `external_tracker` 段，走的是新建段的交互路径。

**代价/权衡**：裸 `--tracker` 仍然不能用，得写 `--tracker online`。一行字的事。

**影响范围**：无代码改动。

**重新评估条件**：若出现「想一键配追踪但不想背 online 这个词」的高频反馈。

### 决策 3：段已存在时只回填空字段，不重写段

**选择**：`plan.Switch` 分支不再提前 `return`，改成：`SetTrackerMode(root, "online")` → 读回段 → 缺字段
（type/owner/project/token_env）按「旗标 → 探测 → 交互/用法错」补齐 → 只追加缺失键。

**原因**：`SetExternalTracker` 对已有段是拒绝覆盖（报错要求手改），直接复用它会把「切到 online」变成一条
错误提示。而整段重写会抹掉用户手写的 `base_url`、注释。

**代价/权衡**：多一个写路径（模式行 + 缺键），要多测「字段已全 / 缺一部分」两种形状。比让用户手改
config.yaml 便宜。

**影响范围**：`tracker_mode.go` 的 `plan.Switch` 分支、`config.go` 里需要一个只写空位的写入函数
（`SetTrackerMode` 是「只改 mode 一行」的特例，回填键的对应物是 `FillExternalTrackerFields`）。

**实现时发现的前提错误**：原以为「段已存在」靠 `Config.ExternalTracker()` 就能判定，但它在 `type` 为空时
返回 false（「半成品段 = 未配置」），于是半成品段会走到新建段分支、被 `SetExternalTracker` 报
「段已存在，拒绝覆盖」——老仓库切 online 直接走不通。修法是把两者拆开：新增
`Config.ExternalTrackerSection()` 只回答「磁盘上有没有这条段」（不看字段完整性），`ExternalTracker()`
改成它的严格包装（保留原来「type 为空即未配置」的对外语义，既有调用点行为不变）。
`resolveTrackerInit` 改用宽松版判定 `hasSection`，`trackerInitPlan.Fill` 标记「只补空位」，
`applyTrackerInit` 据此在 `SetExternalTracker` 与 `FillExternalTrackerFields` 之间选路。

**重新评估条件**：如果 config.yaml 的合并语义（上一任务 `MergeConfigForForce`）能覆盖「追加缺失键」，就改
复用它，不再维护第二套。

### 决策 4：探测是纯本地字符串解析

**选择**：只解析 `git config` 里已有的 URL，不发请求、不列仓库。

**原因**：`init` 不该在配追踪时先联网；`--no-probe` 的语义只针对写段后的验证探测，不能被这条新逻辑影响。

**代价/权衡**：`dev.azure.com` 的仓库名在 URL 第 4 段才出现，而 `tracker.Config.Project` 要的是 project
名——两者不同（project 是第 2 段）。已经按表中的段位取 project，仓库名不进配置。

**影响范围**：无网络路径。

**重新评估条件**：如果出现「remote 指向 fork、真仓库在别处」的常见场景，再考虑加一次只读 API 校验。

## 备选方案

| 方案 | 做法 | 为什么不选 |
|---|---|---|
| A. 复用 `parsePullURL` | 把 remote URL 拼成假 PR URL 再解析 | 拼字符串的转换层比直接解析更脆；Azure SSH/HTTPS 两种形态都得额外处理，反正要写新代码 |
| B. 读 `.git/config` 文件 | 自己解析 git 配置文件 | 要处理 include、`insteadOf` 重写、worktree 的 `commondir`；`git remote get-url` 一行就对了 |
| C. 探测后联网确认仓库存在 | 调平台 API 验 owner/repo | `init` 配追踪不该依赖网络；`--no-probe` 之外再引入一个失败点 |
| D. 平台菜单预填而不是静默采用 | 三问都保留，默认值来自 remote | 用户明确选了「直接采用、不弹问」；三次回车在业务上仍是三次 |
| E. 把模式一起静默定为 online | 探测到就配 online，不问 | 会让不想用在线追踪的仓库莫名配上 online，且没有旗标阻止 |
| F. 裸 `--tracker` 改成等同 online | 把 `mode == ""` 那条当成 online | 推翻了被测试锁住的「写了但写错」语义，且跟现场问题无关（现场是无段路径） |
| G. 在非 git 目录里向下找仓库 | 递归找最近的 `.git` | `msime-rust` 下的 `msime/` remote 是 `metasequoiaime/msime`，而要配的是 `msime-windows`——猜错比不猜更坏 |
| H. 探测改为退回改 `specrune init --dir` 的提示语 | 只打一行「请先 cd 进仓库」 | 治不了问题：仓库里也会有同一个三问 |

## 实现要点（给实施者）

1. `core/internal/specrune/git.go`：加
   `func GitRemoteURL(dir, name string) (string, error)`（`RunGit([]string{"remote", "get-url", name}, dir)`，
   code≠0 或输出空 → error）与 `func DefaultRemoteName(dir string) (string, error)`（`git remote` 列表，
   有 `origin` 用它，否则第一个，空列表 → error）。**`RunGit` 已有的注意点**：它在非 git 目录返回非 0，
   调用方必须当成「没探测到」而不是错误上报。
2. `core/internal/cli/tracker_remote.go`（新）：`DetectTrackerFromRemote(url string) (tracker.Config, bool)`。
   先归一化成 `host` + `path`（去 `.git` / 末尾 `/` / userinfo / 端口；`git@host:path` 的冒号当分隔符；
   `ssh://` 形态用 `net/url`），再按上表 branch。返回的 `Config` 只填 Mode/Type/Owner/Project/TokenEnv/BaseURL，
   不 Code 任何 IO。
3. `core/internal/cli/tracker_mode.go`：`trackerInitPlan` 加 `Source string`（形如 `git-remote:origin`，空
   = 没探测）；新建段路径在 `interactive` 且字段为空时先试探测，拿到就不调 `a.askValue`。
4. `core/internal/specrune/config.go`：新增
   `func FillExternalTrackerFields(repoRoot string, cfg tracker.Config) (changed bool, err error)`——只往
   已有段的空字段回填（存在的不动），`WriteFileAtomic` + `fileEOL` 保行尾；与 `SetTrackerMode` 并列，
   共用它的 `externalTrackerSection()` 行范围扫描（段尾的尾随空行不算插入点，否则新键与已有键之间
   会空出一块）。同时把 `ExternalTracker()` 拆成宽松的 `ExternalTrackerSection()` + 严格包装。
5. 输出：`applyTrackerInit` 里 `Source != ""` 时打一行来源说明；`--json` 分支补 `tracker` 对象；
   探测失败且要新建段时打「未自动探测」说明。
6. 测试落点：`core/internal/cli/tracker_remote_test.go`（新，表驱动：上面六种 URL × 预期/拒绝，另加
   探测落盘、旗标优先、`--json` 的 `tracker` 对象、假 `git` 断言不调用、段内补空位五条端到端），
   `core/internal/specrune/fill_tracker_test.go`（新，`FillExternalTrackerFields` 的空/满两种形状）。
7. 不得做的事：不改 `TestInitTrackerRejectsEmptyModeValue`、不动 `SetExternalTracker` 的拒绝策略、不读
   `.git/config`、不做目录向上/向下搜索、不加网络请求。

## 兼容与回滚

- 无 remote、认不出 host、非 git 目录：行为与现在完全一致（三个问题照旧弹）。
- 显式旗标优先，脚本化的 init 调用（安装器、CI）行为不变。
- 回滚为单 commit revert：新文件删掉、`tracker_mode.go` 两条分支还原即可，config.yaml 的写入是加性
  （补缺失键 / 改一行 mode），不会留下不可解析的状态。
