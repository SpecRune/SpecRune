# 质量规范

> 覆盖依赖纪律、构建入口、静态检查（go fix / golangci-lint）、jscompat
> 铁律、分支纪律与注释约定。
> 不覆盖：测试纪律（见 [testing-guidelines.md](./testing-guidelines.md)）。
> 这些多数是**发生过事故或被明确裁决过**的规则，来源笔记都给出链接。

---

## 构建与工具链 {#build-toolchain}

- **唯一入口是仓库根 `Taskfile.yml`**：`task build` / `release`（三平台×两架构矩阵）/
  `test` / `lint` / `clean`。Go 任务统一 `dir: core`。
- 静态单二进制：`CGO_ENABLED=0 go build -trimpath`（req:engineering#go-engineering-constraints）；版本号唯一
  来源是 `git describe --tags`，经 `-ldflags -X main.version` 注入。忘打 tag
  会出 `0.0.0-dev` 产物——发版清单里打 tag 在 release 之前。
- 构建产物落仓库根 `bin/`，不进 Go module。
- **`bin/specrune.exe` 不随工作区改动更新——验 CLI 行为一律走 `go run`**：
  ```bash
  cd core && go run ./cmd/specrune specs --check   # 编译工作区，看到当前代码
  bin/specrune.exe specs --check                   # 发版产物，可能是几天前的
  ```
  `bin/` 是 `task build` 的**发版产物**，不在开发回路上。实测（2026-10-06）：
  用它验 `spec check` 拿到的是**旧行为与旧退出码**，一度把「改动已生效」误判成
  「改动没生效」——同一门检查连错两次。门禁结论只能来自当前代码的构建，
  发版产物的结论**不构成证据**。
- go-task 的 `dir` 必须写 task 级——**cmd 级 `dir` 会被静默忽略**（go-task 3.53.1
  实测）。
- **release 的扩展名必须跟 matrix 的 GOOS 走**：`Taskfile.yml:43-45` 用
  `{{if eq .ITEM.GOOS "windows"}}.exe{{end}}`，**不是 `{{exeExt}}`**——
  `{{exeExt}}` 反映的是**宿主 OS**，在 Linux runner 上会给 linux / darwin 产物
  也加 `.exe`。

## CI 与工具链版本来源 {#ci-version-source}

| 事实 | 锚点 |
|---|---|
| `.github/workflows/ci.yml` 在 **`pull_request` 与 `push: branches: [master]`** 两个事件上触发 | `.github/workflows/ci.yml:13-19` |
| `.github/workflows/release.yml` 只在 `push` 到 `v*` tag 触发 | `.github/workflows/release.yml:11-14` |
| Go 工具链**单一来源是 `core/go.mod`**（`go 1.27` + `toolchain go1.27.1`），两个工作流都用 `go-version-file` | `core/go.mod:3` / `:5`；`.github/workflows/ci.yml:41-42`；`.github/workflows/release.yml:29` |
| `golangci-lint` 在 CI **钉死 v2.14.0**（不走 `golangci-lint-action`） | `.github/workflows/ci.yml:54-61`；`.github/workflows/release.yml:45-49` |
| `.github/workflows/release.yml` **必须 `fetch-depth: 0`**（`git describe --tags` 要完整 tag 历史） | `.github/workflows/release.yml:23-25` |
| CI 跑的三步：`task test` → 装 lint → `task lint` → `task build` | `.github/workflows/ci.yml:49` / `:63` / `:68` |

> **`.github/workflows/ci.yml` 已补 master 直推触发**（2026-10-06，`10-06-ci-push-trigger`）。
> 原缺口是「分支纪律是约定、CI 是机制，而机制侧对 master 直推恰好不设防」——
> 绕过 PR 直推 master 可以合入任意红测试。现已补 `push: branches: [master]`。
>
> 两点必须一并记住，否则会对它产生错误的安全感：
>
> - **触发范围只圈 master**，不圈所有分支：开分支时每个 push 都排同一批步骤是
>   白烧配额，而分支上的门禁本来就由 `pull_request` 覆盖。
> - **门禁步骤逐字共用同一个 job**（零个 step 级与 job 级 `if`），所以 push 路径
>   不可能「少跑一步」——这是结构保证，不靠约定维持。
> - **`concurrency` 表达式在 push 下仍正确分组**：`github.event.pull_request` 为空
>   时退化为 `github.ref`（master 上即该分支的完整 ref 名，字面形式见
>   `.github/workflows/ci.yml` 注释），与 PR 的 `ci-<number>` 组不撞名。
>
> **但这只是让红测试「看得见」，不是「拦得住」**——拦不拦得住取决于
> branch protection / required checks，那是 GitHub 仓库设置，不是本仓代码能改的
> （本仓当前不可用：Free 私有库，见「分支纪律 · 合入 master 走 PR」）。

> **本地 lint 版本可能与 CI 不同**：本地靠 scoop / `go install` 装 v2，
> 装到的**未必是 v2.14.0**。`core/.golangci.yml` 是 v2 schema，
> 换小版本可能改变默认 linter 集合或去重行为。
> **判据**：本地红而 CI 绿（或反之）时，先比对 `golangci-lint version`，
> 不要先去调规则。

## 静态检查：`go fix` 必跑 {#go-fix}

本仓库工具链（go 1.27）的 `go fix`（cmd/fix）内置了 26 个现代化分析器
（rangeint、minmax、stringsseq、mapsloop、slicescontains、errorsastype、newexpr
等，全集见 `go tool fix help`）。现代化债**随工具链演进持续新增**：2d96590 一次
清扫约 40 个文件后，同一检查立刻又命中 2 处 rangeint——一次性清理追不上，必须
进常规门禁。

- **提交前必跑 `go fix -diff ./...`**：只读检查，有可现代化项时打统一补丁并以
  非零码退出。注意带 `./...`——裸 `go fix` 只作用于当前目录的包。
- **命中后的处置二选一**：
  - **应用**：`go fix ./...` 原地改写，随后**必须全量编译 + 测试**——fixer 建议
    可能编译不过（见下「已知坏建议」），盲目接受会破坏构建。
  - **拒绝**：确属误报或损害可读性时保持原样，并在现场留「为什么不能换」注释
    （范本：`internal/mem/sqlite.go` 的 `primaryCodeOf`）。拒绝类残留会让
    `-diff` 恒非零（cmd/fix 没有逐行抑制指令），属已知噪声：门禁看「每条命中
    都已处置且留痕」，不硬卡退出码。
- **已知坏建议**（拒绝前先对号）：`errorsastype` 对「非 error 接口的 `errors.As`
  目标」会给出编译不过的建议——`errors.As` 允许任意接口类型作 target，而
  `errors.AsType[E]` 约束 `E error`，cmd/fix 不识别这个差异（2026-09-27 实测：
  建议代码报 `interface{Code() int} does not satisfy error`）。
- 现代化改写**单独成 `chore:` 提交**（沿用 2d96590 形态），不与功能改动混提，
  便于回溯与还原。

## 静态检查：`golangci-lint` 必过 {#golangci-lint}

`go fix` 只覆盖工具链自带的 26 个现代化分析器。另一半静态检查——未检出的错误
返回值、无效赋值、staticcheck 规则、死代码——此前**没有任何门禁**，全靠人眼；
2026-09-27 起 `task lint` 硬卡退出码。

- **入口**：`task lint`（Taskfile.yml，`dir: core`）= `cd core && golangci-lint run ./...`。
  退出码即门禁，不做「有命中也放过」。
- **linter 集合 = v2 默认 `standard`**：errcheck / govet / ineffassign /
  staticcheck / unused。配置文件是 `core/.golangci.yml`（golangci-lint v2
  schema），只做两件事：豁免一类打印调用、关掉会截断告警的去重上限。
  除这两条外**不钉任何东西**——linter 集合跟着默认走，要加规则先改本节。
- **`max-same-issues` 与 `max-issues-per-linter` 必须都为 0**（`core/.golangci.yml:17-18`）：
  golangci-lint 默认 `max-same-issues: 3`、`max-issues-per-linter: 50`，
  同一类告警只吐 3 条、单 linter 最多 50 条——实测 268 条 errcheck 只显示出 12 条，
  「看着快修完了」是截断造成的错觉。配置里把两个上限都关掉，报出来的才是全部。
  > **2026-10-05 修正**：本节上一版只提 `max-same-issues`，漏了
  > `max-issues-per-linter`。**两个键都影响可见告警的条数**，只关一个仍然截断。
- **必须带 `./...`、必须在 `core/` 下跑**（module 边界见
  [directory-structure.md](./directory-structure.md)）。
- **工具缺失即失败**：不在 PATH 就该失败。Taskfile 的 precondition 打印安装
  命令，而不是让「没跑」长得像「通过」。
- **typecheck 先于 linter**：某包编译不过时该包所有 linter 被静默跳过，只报一条
  `[linters_context] typechecking error`。输出里只剩编译错误时先修编译，别急着调规则。
- **不配 Go 测试**：门禁本身就是执行时检查，跑一次即验证。Taskfile 属配置层，
  本仓此前无「读配置断言内容」的测试先例——2026-10-06 起有了第一例：
  `trellis/speccheck_gate_test.go` 的守护测试读 `Taskfile.yml`，锁住闸门新鲜性
  契约（见「测试纪律」的缓存条目）。新增此类测试仍须克制：只锁「删了就静默
  失效」的契约行，不锁格式。改 Taskfile 时同批核对本节与文末自查链。

### 错误矩阵

| 条件 | 现象 | 处置 |
|------|------|------|
| `golangci-lint` 不在 PATH | precondition 失败并打印安装命令 | 装完重跑 |
| 某包编译不过 | `[linters_context] typechecking error`，该包零 linter 命中 | 先修编译，再看门禁结论 |
| linter 命中 | 退出码 1，逐条 `file:line:col: message` | 修；确属无害的用显式 `_ =`，禁止整包豁免（`exclude-files` / 关 linter） |
| 干净 | 退出码 0、无输出（缓存命中约 2s） | — |

### 忽略一个错误返回值：资源 Close 写在代码里，打印豁免写在配置里

两类未检查的错误分开处置，界限是**「调用方拿它能做什么」**。

**一、资源 Close：写在代码里。** 关不掉就没法做任何补救，必须逐条显式承担
（`defer` 里静默丢 `Close` 错误是反例，规则本身与守护进程无关）：

```go
// 错：defer 里静默丢掉 Close 的错误
defer key.Close()

// 对：空白赋值 = 显式承担这个错误，不靠配置白名单藏起来
defer func() { _ = key.Close() }()
```

测试代码同样受管（`--tests` 默认开启）。2026-09-27 一次全仓清扫把这些统一成
`_ =` / `_, _ =` 写法；清扫未完成的期间门禁保持红。

**二、往 stdout/stderr 打印：豁免在配置里。** `fmt.Fprint*` 的返回值是
`(n int, err error)`，而 CLI 的输出目标（`a.Stdout` / `a.Stderr`）断了之后
**调用方没有任何可做的事**——管道关了命令只能退出，重写一遍也送不出去。给它
逐条加 `_, _ =` 是 258 处纯噪声，且每个新命令都要重复一遍样板。所以这一类
写进 `core/.golangci.yml` 的 `exclude-functions`：

```yaml
linters:
  settings:
    errcheck:
      exclude-functions:
        - fmt.Fprint
        - fmt.Fprintf
        - fmt.Fprintln
```

**判据：能补救的写代码，补救不了的写配置。** 豁免只此三项、只豁免函数本身
（不分调用点），别扩到 `os.ReadFile`、`db.Query` 之类真能重试或该报错的地方。
新增豁免必须同批改本节。

## 依赖纪律：stdlib 优先 {#dependency-discipline}

判断流程与完整选型表见 req:engineering#dependency-selection。直接依赖仅 5 个：
`charm.land/bubbletea/v2`、`charm.land/huh/v2`、`charm.land/lipgloss/v2`
（TUI 呈现）、`golang.org/x/text`（jscompat 底座）、`modernc.org/sqlite`
（纯 Go SQLite）。加新依赖必须先回答：stdlib 为什么不够、维护状态如何、
是否破坏 `CGO_ENABLED=0`。

> **2026-09-28 实测（`go mod tidy` 后）**：`fsnotify` 与 `x/sys` 从直接依赖
> 消失——前者只服务 daemon 的 watcher，后者只服务 platform 包的 peercred 探测，
> 均随守护进程删除；`x/sys` 仅因 sqlite 依赖链保留为 indirect。缓存失效改用
> 哨兵文件 mtime 比对（req:architecture#bridge-no-cache）。数字与 `core/go.mod` 的 require
> 块一一对应，改依赖先改这里。

已被否的选型（防重犯）：

| 被否方案 | 原因 |
|----------|------|
| `flag` 包做子命令解析 | 在第一个位置参数后停止解析选项，`task create <title> --slug x` 直接失败 → 手写分发（`internal/cli/cli.go`；req:engineering#dependency-selection） |
| 第三方 YAML 库 | 子集解析器约 340 行可控，不支持的形态明确报错 |

命令面未采用任何第三方框架（含 cobra 类）：手写分发已覆盖「子命令 + 位置参数 + 任意位置长选项 + 布尔短选项聚合 + 可重复选项」的现实需求；若将来替换分发器，先写决策笔记并更新本表。

## jscompat 铁律 {#jscompat-rules}

任何包需要 JS 语义（完整大小写映射、UTF-16 码元长度、ECMAScript 空白集、
ISO 毫秒时间戳、UTF-8 容错解码）**必须 import `internal/jscompat`**，禁止就地
用 `strings.ToLower` / `strings.EqualFold` / `len(s)` 近似——偏差会让 Go 读不懂
上游写下的磁盘格式，且逐处漂移无法审计。

### 自查命令与它的真实输出

```bash
cd core && rg "strings.ToLower|strings.EqualFold" internal/
```

> **2026-09-29 实测**：本命令当前**命中 30+ 处**。本节上一版声称「应只命中与磁盘
> 格式无关的纯内部展示路径」——**这是错的**，实测里既有纯展示路径，也有直接决定
> 磁盘内容的路径。正确的判据不是「命中处都是展示」，而是**逐处能说清为什么这里
> 用 `strings.ToLower` 是安全的**。

两类命中，按判据分类：

| 类别 | 判据 | 实例 |
|------|------|------|
| **ASCII-only，构造上就安全** | 值域被正则或字面量约束成 ASCII，大小写映射不可能分叉 | `session.go:624,642` 折叠 git OID（`commitTokenRe` 已限定 7-40 位十六进制）；`yaml.go:275` 解析布尔标量；`cli.go:373`（`boolFlag` 折叠 `--x=true/yes/1/on`）/ `task.go:904`（`add-context` 折叠 `action` 取值） |
| **走别的等价实现，理由在案** | 不是 `jscompat`，但同样是 full case mapping，且现场有论证 | `initbootstrap.go:54` `var lowerCaser = cases.Lower(language.Und)`（x/text）而非 `jscompat`——理由是 slug 语义要求「先小写再 NFKD 分解」，组合记号要落进非字母数字类被换成 `-` |

**真正该盯的是第二类**：它绕开了「唯一出处」这条纪律，靠现场注释自证。
新增这类实现时，注释必须写清**为什么 `jscompat` 在这里不适用**——
`initbootstrap.go:47-54`（`lowerCaser` 的注释 + 声明）是范本。

> **不要给「剩下的命中」打包票。** 上一版在这里写「其余命中……是进程内比较，
> 不落盘、不跨进程」——**已被 `platform.go` 证伪**：`DetectPlatform` 读
> `SPECRUNE_PLATFORM` / `TRELLIS_PLATFORM` 两个**任意用户输入**的环境变量，
> 结果进平台键与**会话键**（`.specrune/.runtime/sessions/<key>.json`），明确落盘。
> 它之所以一度被当成安全，是因为紧挨着 `platformProjectEnv` 那张**全 ASCII 字面量表**
> ——那张表只管**回退路径**，管不到 env 路径。**看着相邻就以为同一条路径，
> 是这个文件里第二类判断最常见的错法。**
> 逐处判定时先问「这个值的来源是什么」，再问「它下游流到哪」，两者都要落到
> 具体分支，不能靠邻近代码推断。

> **2026-09-29 修订（两处，同源同修）**：审计发现两处 `strings.ToLower` 落在
> **落盘路径**上，都不是「刻意的 ASCII 语义」而是**漏掉的完整映射**，均已改为
> `jscompat.LowerCase`：
>
> | 位置 | 落盘去向 | 分叉 |
> |------|---------|------|
> | `io.go` `Slugify`（任务目录 slug） | `.specrune/tasks/<MM-DD-slug>/` | `İstanbul` → `istanbul` / `i-stanbul` |
> | `platform.go:45,48` `DetectPlatform` 的 env 路径 | 平台键与**会话键** `.specrune/.runtime/sessions/<key>.json` | `SPECRUNE_PLATFORM=İstanbul` → `istanbul` / `i_stanbul` |
>
> 契约见 req:architecture#disk-key-case-mapping。两者都配了变异验证：退回 `strings.ToLower` 时
> `TestSlugify` / `TestDetectPlatformFullCaseMapping` 的 U+0130 子用例变红。
>
> `platform.go` 那处值得单独记：它紧挨着 `platformProjectEnv` 那张**全 ASCII
> 字面量表**，极易被当成「平台值必然是 ASCII」。**那张表只管回退路径**——
> 上面两个环境变量是任意用户输入。这就是上面「不要给剩下的命中打包票」那条的实例。
>
> **教训**：把一个 bug 归类成「刻意设计」，能让自己不必去查上游。
> 分类动作本身有**掩盖缺陷的结构性倾向**——写下「刻意的」那一刻，
> 就不再有理由去验证它是不是刻意的。本仓这次是**同族函数已经给出反证**
> （`SlugifyDeveloperName` 用 full mapping 且注释写明「差异不可接受」），
> 才没让「刻意设计」这个说法活下来。
> **判据收紧**：凡要写「刻意如此」，必须能指出**上游或某处显式决策记录**为据；
> 指不出就不许写，改成「待核实」。
>
> **2026-10-02 更新**：上表第一行的 `Slugify` 已随「缺省 slug 推导废除」整体
> 删除（req:task-lifecycle#task-create-slug-required），`TestSlugify` 变异验证随之退休——slug 一律显式传入、
> 不经程序化映射，该纪律对任务目录 slug 不再适用。第二行（`DetectPlatform`
> env 路径）仍然有效，`TestDetectPlatformFullCaseMapping` 是它现存的变异验证。

## 注释与文档约定 {#comment-doc-conventions}

- **非必要不写注释。代码本身能说清的不注释。** 判据是「删掉这行注释，读者会不会
  做出错误改动」；不会，就是噪声。类型、循环、显而易见的空值检查都属此类。
- **只在需要时注释，且只解释「为什么」而非「做了什么」**——具体是三类现场：
  复杂业务逻辑、模块限制（为什么不能那样改）、设计权衡（为什么选 A 不选 B）。
  `internal/mem/sqlite.go` 的包注释（三段式：约束→实测依据→策略）是范本。
- **「为什么」也不能兜底放行**：解释完仍不产生下一任维护者的决策（复述过程、
  自证清白、弥合不了的差异就地的抱怨），同样不写。
  「不知道能不能测」的托辞反例见 req:backend/testing-guidelines、req:backend/ui-guidelines
  的「别把『我以为测不了』写进注释当理由」。
- 引用需求规格用 `req:<file>#<slug>`（如 req:engineering#dependency-selection），指 `.specrune/spec/requirements/` 里的锚点；行为改动
  先改规格再改代码。
- 改机制必须同批写决策记录（会话记录与任务执行记录，格式沿用既有条目），
  写前先检索历史：`rg "<关键词>" .specrune/workspace .specrune/tasks`。

## 分支纪律：禁止直接在 master 上提交 {#branch-discipline}

**所有新的 Feature / bug 修复必须基于 `master` 开分支进行修改，禁止直接在
`master` 分支上提交**（2026-10-01 裁决）；**分支成果一律经 PR 合入 `master`，
禁止本地合并后推送**（2026-10-09 裁决，见下「合入 master 走 PR」）。master 是
基线与合并目标，直接提交没有主题边界——不能按分支审查、不能整体回滚，进行中
的半成品会混进基线历史。

- **开工第一步先确认不在 master 上**：

  ```bash
  git branch --show-current   # 输出 master 时先切分支，再动手改
  git switch -c feature/<主题>
  ```

- 命名沿用既有形态：`feature/<主题>`、`research/<主题>`（历史分支的主题段如
  remove-console-api、subagent-compat）。
- **改完才发现站在 master 上**：`git switch -c <branch>` 会把未提交的工作区
  改动一并带过去——先切再提交，不要先提交再搬迁。
- **spec / docs 变更跟随所在分支，不另开分支**（2026-10-05 裁决）。规范更新是
  某次实现或裁决的**后果**，不是独立主题：给它单开 `docs/...` 分支，会把一次
  行为变更的规格修订与其实现拆到两个 PR 里，评审时看不到对应关系。在 feature
  分支上改行为，就同批把需求规格（`.specrune/spec/requirements/`）与 `.specrune/spec/` 的修订提在那个
  分支上，提交信息标 `docs(spec):` 以便与功能提交区分。

### 合入 master 走 PR（2026-10-09 裁决）

分支完成后的合并动作同样受本节约束：**经 Pull Request 合入 `master`，不做本地
合并后推送**（`git switch master` → `git merge <branch>` → `git push` 一律禁止）。

- **建 PR**：`gh pr create --base master --head <branch>`。评审与 CI 都挂在 PR 上
  ——`.github/workflows/ci.yml` 的 `pull_request` 事件在 PR 上跑全套门禁。
- **建 PR 前先跑收尾（`finish-work`）**（2026-10-10 追加）：`gh pr create` 之前，本分支必须
  已经跑过收尾——`task finish`、`task archive <task>`、`session record`，两笔自动提交
  （`chore(task): archive …`、`chore: record session`）落在**这个分支**上。没跑就先补跑，
  再建 PR。
  - **为什么不能等 PR 合入后再收尾**：archive 与 session record 是本次会话的收尾产物。
    跑在 `master` 上就是直推 `master`（违反本节），另开分支则只为装这两笔提交；落在功能
    分支上，它们才随 PR 一起进基线、与工作提交同批审查。
  - **顺序**（`core/internal/trellis/assets/commands/finish-work.md:96-97`）：工作提交 →
    `chore(task): archive …` → `chore: record session`。收尾命令自身会在脏工作区上停下
    （同文件 Step 2），所以功能提交必须先于它。
  - **自查**：`git log --oneline master..HEAD | rg 'chore\(task\): archive|chore: record session'`
    两笔都能看到。
  - **实测**：sessions #64 记「archive 已过」才开 PR；#67 的 `518f6c9`（归档）、`861e135`
    （会话记录）与 `469eb32`（修复）一起随 PR #30 合入。
- **本地合并没有挂载点**：review 与 CI 前置都发生在 PR 上；先本地 merge 再 push，
  等于删掉「复核后才进基线」这一步，与本节「禁止直推 master」的目标自相矛盾——
  它只是把直推换了个写法。
- **平台侧没有强制门禁（2026-10-09 实测）**：本仓是 GitHub Free 上的私有库，
  rulesets 与 branch protection 均不可用——`gh api repos/jsfaint/SpecRune/rulesets`
  与 `gh api repos/jsfaint/SpecRune/branches/master/protection` 都返回 403，提示
  需升级 GitHub Pro 或把仓库转公开。所以「禁直推」当前是**约定 + CI 可见性**：
  绕过 PR 直推 `master` 仍会成功，只是触发 `push: branches: [master]` 的 CI 会变红
  留痕，**不会被拦**。
- **要变成平台强制只有两条路**：升级到 GitHub Pro，或把仓库转为公开。两者都动了
  账户或可见性，需单独裁决，不在本节自动执行。

## 提交前自查 {#pre-commit-checklist}

```bash
# 0. 分支闸门：站在 master 上就拒绝自查（见「分支纪律」）
[ "$(git branch --show-current)" != "master" ] || { echo "在 master 上：先 git switch -c <branch> 再动手（见「分支纪律」）"; exit 1; }
# task lint 从仓库根跑（go-task 从 cwd 向上找 Taskfile.yml），其余命令在 core/
task lint && cd core && go fix -diff ./... && gofmt -l . && go vet ./... && go test ./... -count=1
```

`go fix -diff` 因拒绝类残留恒非零时，以上一条命令的「逐条处置并留痕」为准
（见「静态检查：`go fix` 必跑」）。`task lint` 没有这种豁免：它必须零。