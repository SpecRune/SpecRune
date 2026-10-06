# 质量规范

> 覆盖依赖纪律、构建入口、静态检查（go fix / golangci-lint）、测试纪律、jscompat
> 铁律、分支纪律与注释约定。
> 这些多数是**发生过事故或被明确裁决过**的规则，来源笔记都给出链接。

---

## 构建与工具链

- **唯一入口是仓库根 `Taskfile.yml`**：`task build` / `release`（三平台×两架构矩阵）/
  `test` / `lint` / `clean`。Go 任务统一 `dir: core`。
- 静态单二进制：`CGO_ENABLED=0 go build -trimpath`（需求规格 §10）；版本号唯一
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

## CI 与工具链版本来源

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
> branch protection / required checks，那是 GitHub 仓库设置，不是本仓代码能改的。

> **本地 lint 版本可能与 CI 不同**：本地靠 scoop / `go install` 装 v2，
> 装到的**未必是 v2.14.0**。`core/.golangci.yml` 是 v2 schema，
> 换小版本可能改变默认 linter 集合或去重行为。
> **判据**：本地红而 CI 绿（或反之）时，先比对 `golangci-lint version`，
> 不要先去调规则。

## 静态检查：`go fix` 必跑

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

## 静态检查：`golangci-lint` 必过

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
（~~范本 `internal/daemon/client.go:176`~~ **该范本随守护进程删除而留档**——`defer` 里
静默丢 `Close` 错误的反例本身继续是反例；终态下子进程由宿主侧管，**规则本身不变**）：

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

## 依赖纪律：stdlib 优先

判断流程与完整选型表见需求规格 §10.3。直接依赖仅 5 个：
`charm.land/bubbletea/v2`、`charm.land/huh/v2`、`charm.land/lipgloss/v2`
（TUI 呈现）、`golang.org/x/text`（jscompat 底座）、`modernc.org/sqlite`
（纯 Go SQLite）。加新依赖必须先回答：stdlib 为什么不够、维护状态如何、
是否破坏 `CGO_ENABLED=0`。

> **2026-09-28 实测（`go mod tidy` 后）**：`fsnotify` 与 `x/sys` 从直接依赖
> 消失——前者只服务 daemon 的 watcher，后者只服务 platform 包的 peercred 探测，
> 均随守护进程删除；`x/sys` 仅因 sqlite 依赖链保留为 indirect。缓存失效改用
> 哨兵文件 mtime 比对（需求规格 §26.3）。数字与 `core/go.mod` 的 require
> 块一一对应，改依赖先改这里。

已被否的选型（防重犯）：

| 被否方案 | 原因 |
|----------|------|
| `flag` 包做子命令解析 | 在第一个位置参数后停止解析选项，`task create <title> --slug x` 直接失败 → 手写分发（`internal/cli/cli.go`；需求规格 §10.3） |
| 第三方 YAML 库 | 子集解析器约 340 行可控，不支持的形态明确报错 |

命令面未采用任何第三方框架（含 cobra 类）：手写分发已覆盖「子命令 + 位置参数 + 任意位置长选项 + 布尔短选项聚合 + 可重复选项」的现实需求；若将来替换分发器，先写决策笔记并更新本表。

## jscompat 铁律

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
> 结果进平台键与**会话键**（`.trellis/.runtime/sessions/<key>.json`），明确落盘。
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
> | `io.go` `Slugify`（任务目录 slug） | `.trellis/tasks/<MM-DD-slug>/` | `İstanbul` → `istanbul` / `i-stanbul` |
> | `platform.go:45,48` `DetectPlatform` 的 env 路径 | 平台键与**会话键** `.trellis/.runtime/sessions/<key>.json` | `SPECRUNE_PLATFORM=İstanbul` → `istanbul` / `i_stanbul` |
>
> 契约见需求规格 §28。两者都配了变异验证：退回 `strings.ToLower` 时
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
> 删除（需求规格 §31），`TestSlugify` 变异验证随之退休——slug 一律显式传入、
> 不经程序化映射，该纪律对任务目录 slug 不再适用。第二行（`DetectPlatform`
> env 路径）仍然有效，`TestDetectPlatformFullCaseMapping` 是它现存的变异验证。

## 测试纪律

- **~~`go test` 下禁止拉起守护进程**：任何会触发惰性启动链路的测试包必须带
  TestMain 设置 `SPECRUNE_NO_DAEMON_SPAWN=1`~~ **已随守护进程删除（2026-09-27）**——
  注入链改为宿主 spawn **自己的子进程**、父子同生共死，递归拉起在结构上不可能
  （这正是 2026-09-25 事故的根治），闸门与 daemon 包的 server 测试一并退休。
  **留下的教训**：闸门是事故的补丁，父子同生共死才是结构上的修复。
- **~~测试不得在用户级仓库注册表留残留~~** **已随 `<userConfig>/repos.json` 与注册表删除而失效**
  （规格 §22 墓碑）。**同类纪律仍然有效**：哨兵文件与桥内缓存不得跨测试残留——
  缓存按 `(CleanPath(repoRoot), contextKey)` 分桶，临时仓库根天然隔离（规格 §26.3）。
- **`go test` 前必须剥离 `SPECRUNE_REPO`**：**继续有效，与守护进程无关**。仓库定位解析
  顺序是 `--repo` → `SPECRUNE_REPO` → 从 Cwd 向上找，而扩展拉起 CLI 时会把
  `SPECRUNE_REPO` 注入进程环境并经 `childEnv()` 全量透传——在子代理会话里跑
  `go test` 时，`t.TempDir()` 隔离全部失效，生命周期测试会对**真实仓库**
  执行 `uninstall --yes`（2026-09-26 事故，整个 dogfood `.trellis/` 被删）。
  防线是 `internal/cli/main_test.go` 的 TestMain 剥离 + 哨兵测试
  （`TestSuiteStartsWithoutRepoEnv`）；新增会消费该变量的包必须同批补同样的闸门。
- 全量套件基线约 25 秒、退出码 0、零残留进程；明显变慢先查是否有人绕过了闸门。
- **断言渲染输出的测试必须钉死终端 profile 变量**：styled 档的降级档位由
  lipgloss 在**出口处读进程环境**推导（`colorprofile.Detect`），而探测输入按平台
  分叉——Windows 看 `WT_SESSION`（无 `TERM` 时回落 Win32 版本号）、Linux 看
  `TERM`/`COLORTERM`、CI 什么都没有。同一条真彩断言在 Windows Terminal / 裸 Linux
  / GitHub Actions 三处分别落真彩 / ANSI256 / ANSI16，**本地绿而 CI 红**（2026-09-28
  `TestFeedbackLines` 的 styled 锚点子用例在 release 门禁炸出 `\x1b[91m`，
  release 卡在 `task test`）。
  - 修法：测试内 `t.Setenv("COLORTERM", "truecolor")` 把断言前提钉死，是一行，不是产品改动。
  - **不能用 `NO_COLOR` 代替**：colorprofile 处理 `NO_COLOR` 的分支带 `isatty` 前置条件，
    非 TTY 出口根本不读它——加了是空操作，**真生效时反而剥掉序列让断言变红**。
    不要为图省事换成它。
  - 验证手段：Windows 上 `go test` 过**不构成**证据。跨平台差异用 WSL 复现——
    `wsl -e bash -c "cd core && env -u COLORTERM -u WT_SESSION go test ./... -count=1"`，
    与 CI 的 Linux 环境等价。
- **断言「输出里没有 ANSI」之前，先证明 ANSI 会来**——上一条的反向坑，且**更隐蔽**：
  测试注入的 Stdout 是 `strings.Builder`（非 TTY），`ui.resolve` 因此给 `styled=false`，
  样式层在降级档**压根不渲染**，「输出不含 `\x1b`」的断言于是**恒真**：把被测代码里
  该 `return` 的那一行删掉、让它继续走样式路径，用例照样全绿。
  - 实测（2026-10-06）：`--json` 路径当时唯一那条用例 `TestJSONPathNeverTouchesStyle`
    就死在这里，**等价于零覆盖**——它锁的是「输出里没有本来就不会有的东西」。
  - 正解：`t.Setenv("CLICOLOR_FORCE", "1")` 强推 styled 档
    （`ui-guidelines.md` §3：`styled = (tty || force) && !noColor && !dumb`），
    再 `t.Setenv("COLORTERM", "truecolor")` 钉死 profile，**并另配一条**「同一环境
    下文本路径必须吐得出转义序列」的守护，证明断言的前提真的成立。
    范本：`internal/cli/json_style_test.go`，守护用例 `TestStyledPathIsObservable`。
  - 判据：负向断言要多问一句——**这条断言为真，是行为对，还是被测的机制压根没启动？**
    这与本节「把被测的那处改坏，用例必须红在断言上」同源，但**负向断言光靠变异验证
    不够**：上面那个例子里做完变异仍然全绿，变异验证只会告诉你「它抓不住」，
    而不会告诉你「它根本什么都没锁」。
- **组件交给 TUI 库后，行为测试不覆盖布局，渲染必须单独钉**：**功能全绿但画面说谎**
  是本仓 TUI 层唯一系统性存在的测试盲区，2026-09-29 已实际发生一次。
  `internal/ui` 把交互组件交给 `charm.land/huh/v2` 后，**返回值、按键语义、选项装载
  全在 huh 内部**，我们的测试只能观测它们；**渲染结果（谁可见、框多高、几行）不在任何
  既有断言里**。真机报「候选框太矮，第二个平台看不见」，而全套测试绿的——选项确实都在
  `filteredOptions` 里、按键也确实对，只是被视口裁掉了。
  - **后果**：这类 bug 靠用户看见。测试全绿不构成「交互层没问题」的证据。
  - **断言**：`prompt_test.go` 的 `drive()` 展开 `tea.BatchMsg` 后，`View()` 里
    **选项文本确实可断言**——不需要引 pty，只有「真终端接管」才需要。凡是用户能用眼睛
    发现的属性（选项是否全露、框是否过高、标题是否缺失），就要有一条 `View()` 断言。
    范本 `TestCheckboxShowsEveryOption`。
  - **交出去之前先读库源码，别读文档**：`huh v2.0.3` 的 `MultiSelect` 不显式设 `Height`
    时走自动分支（`field_multiselect.go` `updateViewportSize`），先按选项数取满高、
    再从 `yoffset` 里减一次标题行——**标题被算两遍**，2 个选项的视口只剩 1 行。
    修法是显式 `Height(len(items) + 1)`。`Select` 无此问题（自动分支不减 yoffset），
    **别拿单选正常去推断多选正常**。
  - **别把「我以为测不了」写进注释当理由**：修复前的
    `TestFormsRenderTitleAndOptions` 写着「多选选项列表不在断言范围，异步链展不开，
    硬断言只会得到假失败」——这是**没试就下的结论**。跑一遍就知道选项装载没问题，
    真问题是视口裁剪。注释里的托辞会让下一个读者以为「这里测过了」，比不写更糟。
- **断言点选行为，不选存在性**——「两侧行为要一致」的测试尤其如此。
  - 判据：**把被测的那处改坏，用例必须红在断言上**。只查「代码里有没有这个词/这个
    函数」的话，缺一整行调用点仍然全绿：Pi 侧曾有 `noteSuccess` 这个函数却没有
    任何调用点，而 `timeout → noteFailure()` 的那一行整个缺失——两者都能通过
    「函数存在」类断言。
  - **跨语言/跨进程的宿主代码，Go 测试进程加载不了它，就起子进程真跑**。
    本仓已有先例：`trellis/piplatform/extension_e2e_test.go` 与
    `trellis/ocplatform/plugin_e2e_test.go` 用 node 的 type stripping 加载真 `.ts` 资产
    装进假宿主跑；本次新增 `cli/bridge_parity_e2e_test.go` 对**两侧跑同一批场景、
    同一套断言**，这正是「一侧有、一侧无时红」的达成方式。
  - **那两个既有 harness 在 Windows 上 skip 不是本质限制**，原因是它们��假 CLI
    写成 POSIX `sh` 脚本，而 Node 的 `spawn` 在 Windows 上不能直接执行它。改成
    「假桥写成**无扩展名 CommonJS 文件** `hook-serve`，再用 `SPECRUNE_BIN=<node>`
    让 `spawn(bin, ["hook-serve"])` 变成 `node hook-serve`」即可跨平台，帧管道在
    Windows / POSIX 上完全一致（实测）。需要「按次编排桥的成败」的场景还要让假桥
    读一份 plan 文件逐次消费——一次宿主钩子会连发多次桥调用，只有逐次消费才排得出
    「失败、失败、成功」这种顺序。
  - **给子进程注入的开关要按场景收窄**：曾经把「真二进制路径」无条件下发给全部场景，
    假桥场景于是拿真二进制去跑，假工程没有 config.yaml、每次都失败，spawn 日志一条
    不写，断言读到 `spawns=0`。**换掉被测组件本身也是一种失败模式**，且症状
    （计数为 0）与「桥没被调用」几乎同形。
  - 结构性约束用测试锁死，不靠约定：单 main（`TestSingleBinaryEntrypoint`）、
  清单剪枝契约（`TestPruneKeepsMigrationDirKeys`）、~~spawn 闸门
  （`TestSpawnDaemonRefusedUnderGoTest`）~~（随守护进程删除而退休，2026-09-27）、
  平台一致性（`parity_test.go`）、
  上游行为对照（`upstream_gaps_test.go`）。**修 bug 时先加复现测试再修。**
- **改流程表面的措辞要同改 4 处，其中 1 处没有措辞守卫。** `canceled` 块的真值分三份
  （`DefaultWorkflowMD()` / `tddWorkflowMD()` + 安装副本 `.trellis/workflow.md`，
  `TestInstalledCanceledBlockMatchesTemplates` 逐字比对），但**共享命令的路由表是第四
  处独立副本**——`core/internal/trellis/assets/commands/` 下的**三个**文件
  （`core/internal/trellis/assets/commands/start.md` /
  `core/internal/trellis/assets/commands/continue.md` /
  `core/internal/trellis/assets/commands/finish-work.md`），它会被装进
  用户的仓库（`commandAsset` 读真文件而非 `assets.Commands()` 的编译期副本）。
  > **2026-10-05 修正**：上一版写「`{start,continue}.md` 两个」，漏了
  > `core/internal/trellis/assets/commands/finish-work.md`。
   > 验证：`Get-ChildItem core/internal/trellis/assets/commands`。
  **这四处只有前三处有措辞断言**：`TestTerminalStatusesHaveRoutingBranches`
  （`workflow_consistency_test.go:309`）只查 `canceled`/`done`/`completed` 三个词**是否
  出现**，不查它周围说了什么。2026-10-05 改 `task start` 捡回语义时（§41），两份共享
  命令因此原样留着「`set-status` followed by `task start`」的两步指引而无人拦下——
  行为已变、指引没变，是**静默失配**。改这类文案前先 `rg` 第四处，改完若断言只查子串，
  得补一条查措辞的断言，否则下一次照样漏。
- **`workflow.md` 里有两种占位符，形态相近而语义相反：`{task}` 要填，`<task>` 不能填。**
  - `{task}`（花括号）是**待填的模板槽位**，逐轮渲染时必须填成
    `active.BreadcrumbID(root)`（需求规格 §42）。三处副本共 16 处：native 6
    （`trellis/scaffold.go:283/296/312/325/341/351`）、tdd 4（`trellis/workflowtemplates.go:145/162/178/189`）、
    安装副本 6（`.trellis/workflow.md:139/152/168/181/197/207`），**6 个含槽位的块各 1 处**
    （`no_task` 与 `delegated` 两块**不含**槽位，见 `workflow.go:510-511`）。
  - `<task>`（尖括号）是**命令示例里的读法**——`specrune task show <task>` 这类，是上游
    写给人看的说明文字，**不填**：填了就是改写交付给模型的命令原文，与「输出格式与
    上游逐字一致」冲突；模型能从首行 `Task: <id> (<status>)` 推出该代入什么。
    安装副本实测**命中 6 行、共 7 处**（`:209` 一行 2 个）：`:202`（completed）、
    `:209`（canceled，**2 个**）、`:210`（canceled）、`:212`（canceled）、
    `:322`、`:392`。
    **其中 5 处在含槽位的块内**（202 / 209×2 / 210 / 212 = completed 1 + canceled 4），
    **另 2 处在步骤体里**（`:322` / `:392`）。
    模板侧另有 `scaffold.go:346,353,354,356,466,536` 与
    `workflowtemplates.go:184,191,192,194,230,271`。
    > **2026-10-05 修正**：上一版写「共 5 处」，那**只数了 `{task}` 块内的那 5 处**，
    > 漏掉步骤体里的 2 处。完整口径见
    > [injection-chain.md](./injection-chain.md) §8 的表。
  - **代价已经付过一次**：2026-10-05 我给检查子代理的前提是「`canceled` 块含 3 处
    `{task}`」——实为 1 处 `{task}` + 4 处 `<task>`。假前提本身无害，但它让检查去核
    「计数是否自洽」，才顺藤摸出测试注释把两种形态混为一谈。`grep -c '\-task'` 之类的
    计数会把两者算在一起，**数 `{task}` 必须带花括号**。
- ~~命令行为测试走 `call()` 的本地兜底路径（daemon 不可用时的进程内直调），
  不依赖真实守护进程。~~ **已随 `call()` 间接层删除而失效（2026-09-27）**——
  终态下命令本就只走进程内直调，「不依赖真实守护进程」从一条可选项变成默认事实，
  不再需要声明为测试纪律。
- **跳过必须先自证前提可表达**。平台可能根本表达不了场景：`filepath.EvalSymlinks`
  在 Windows 上**不解析目录联接**（junction 建得出来、原样返回），「仓库根是
  链接 + 解析后基准」这类用例在该平台上两侧同样未被解析——场景不成立，用例
  会永远绿。造完前提后必须探测它**真的生效了**（问平台实际产出了什么，不是你
  假设它产出了什么），解析不了就跳过并写明原因。同类陷阱：测试要用 `t.Chdir`
  到临时目录前，先确认祖先链上没有真实 `.trellis/`——仓库查找从 CWD 向上，
  命中就会让测试读到真实仓库。（源自 console 包契约测试的实战，2026-09-29。）
- **改 cwd 是全进程级的，用了 `t.Chdir` 的包内禁 `t.Parallel`**。两者同用会
  直接 panic——这是硬约束，不是风格偏好。`t.Chdir` 是标准库 API，该约束随之
  通用化：任何包只要用了它，整包不得并行。
- **断言「产出物 X」的用例，必须有一条走完整提交路径的**。用 `NoCommit: true`
  搭夹具**会把断言里最要紧的那一段静默清零**：它不报错，只是让「产出物是否进了
  提交」这一段从未被执行。2026-10-05 实测：决策回写的降级用例
  （`TestArchiveTaskDegradesWhenNoSpecEntries`）一度带 `NoCommit: true`，于是
  「层降级 + 自动提交」这个交叉格子零覆盖——调用点把「有告警」当成「没有产出
  文件」，降级时文件永远留在工作区，而正常路径的用例因为 `len(warns)==0` 让两个
  条件恰好等价，**全套测试照样全绿**。两个用例各自成立，交叉格子是空的。
  - **✅ 已修复（2026-10-05）**：该用例**现在刻意不设 `NoCommit`**——
    `decisionrecord_test.go:296-297` 的注释明写「覆盖降级路径**刻意不**设
    `NoCommit`，否则『层降级 + 自动提交』会被隐式耦合，覆盖不到且容易绿；
    曾经这里是 `NoCommit: true`，覆盖不到的同时还容易绿」。
    签名注释里也留了同一句（`:294-295`）。
  - 判据：夹具若关掉了某条路径的开关，而该路径正是被测行为的一部分，这个用例就
    不覆盖它。要么另加一条不关开关的，要么在用例名/注释里**写明它刻意不覆盖什么**。
    这条判据不变——修复后的做法是**把它写进注释**，让下一个人不用重新推一遍。
- **变异验证只认「红在断言上」，不认「红在编译上」**。改坏代码看用例红不红，是判断
  一个用例**有没有价值**的唯一手段（永真断言照样绿）。但变异本身必须编译通过：
  2026-10-05 第一次变异删掉了一处声明，结果是 `build failed`——那对「这个断言
  能不能抓住回归」**零信息**，等于没验。第二轮把抽取包回 `if fileExists(...)`
  （保留声明）才拿到有意义的信号：目标子用例转红，而它的兄弟子用例仍绿
  ——正是要防的那个行为差异。
  - 判据：拿到 `[build failed]` 不算验证成功，改变异直到它是**用例断言**失败。
- **闸门测试读模块外文件，新鲜性只能住在调用层**。`go test` 结果缓存只看编译输入与
  testlog 里**模块内**文件的 `open`/`stat`（Go 工具链源码 computeTestInputsID 对模块外
  条目直接 `break`）：闸门类测试（如 `trellis/speccheck_gate_test.go` 读真实
  `.trellis/spec/`）改了被读文件而没改 Go 代码，缓存照样吐旧绿——本地与 CI 同样中招
  （setup-go 缓存 GOCACHE，含测试结果）。2026-10-06 实测：往规格树写一条悬空
  `§` 引用，缓存命中输出 `(cached)` 假绿，`-count=1` 新鲜跑才红。
  - `t.Setenv` **不是**解药（go 1.27.1 源码+实验双重证伪：文档只有并行限制，无
    「结果不可缓存」机制；探针值恒为「未设置」，对缓存键零影响）。
  - 契约：闸门测试测试名统一 `TestSpecCheckGate` 前缀 + `Taskfile.yml` 的 `test` 任务
    **首行前置** `go test -run '^TestSpecCheckGate' -count=1`（恒真跑，红灯早现），
    全量 `go test ./...` 照旧吃缓存；同文件配守护测试锁「正则与测试名不脱钩」
    （`TestSpecCheckGateNamesMatchRunnerRegex`），脱钩即闸门无声熄灭。
  - 残余洞（接受）：绕过 `task test` 裸跑 `go test ./...`，纯规格改动仍可能陈旧绿——
    根因是 module 边界（仓库根无 go.mod），测试内无解。
  - 判据：新闸门测试若读模块外文件，同批补「Taskfile 前置行 + 名字落正则 + 守护测试」
    三件套；验证红绿必须 `-count=1`，缓存命中不构成证据。

## 注释与文档约定

- 注释解释**为什么**，不解释做了什么；复杂业务逻辑、模块限制、设计权衡必须注释。
  `internal/mem/sqlite.go` 的包注释（三段式：约束→实测依据→策略）是范本。
- 引用需求规格用 §N（如 §10.3），指 `docs/需求规格.md` 的节号；行为改动
  先改规格再改代码。
- 改机制必须同批写决策记录（会话 journal 与任务执行记录，格式沿用既有条目），
  写前先检索历史：`rg "<关键词>" .trellis/workspace .trellis/tasks`。

## 分支纪律：禁止直接在 master 上提交

**所有新的 Feature / bug 修复必须基于 `master` 开分支进行修改，禁止直接在
`master` 分支上提交**（2026-10-01 裁决）。master 是基线与合并目标，直接提交
没有主题边界——不能按分支审查、不能整体回滚，进行中的半成品会混进基线历史。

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
  分支上改行为，就同批把 `docs/需求规格.md` 与 `.trellis/spec/` 的修订提在那个
  分支上，提交信息标 `docs(spec):` 以便与功能提交区分。

## 提交前自查

```bash
# 0. 分支闸门：站在 master 上就拒绝自查（见「分支纪律」）
[ "$(git branch --show-current)" != "master" ] || { echo "在 master 上：先 git switch -c <branch> 再动手（见「分支纪律」）"; exit 1; }
# task lint 从仓库根跑（go-task 从 cwd 向上找 Taskfile.yml），其余命令在 core/
task lint && cd core && go fix -diff ./... && gofmt -l . && go vet ./... && go test ./... -count=1
```

`go fix -diff` 因拒绝类残留恒非零时，以上一条命令的「逐条处置并留痕」为准
（见「静态检查：`go fix` 必跑」）。`task lint` 没有这种豁免：它必须零。
