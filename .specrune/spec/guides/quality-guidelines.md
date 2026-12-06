# 质量规范

> 覆盖构建与工具链、发布流水线与工具链版本来源、静态检查（`go fix` / `golangci-lint`）、依赖纪律、
> jscompat 铁律、注释约定、分支纪律、提交前自查，以及规范文件本身的篇幅预算。
> 不覆盖：测试纪律（req:guides/testing-guidelines#assertion-choice）。

---

## 规范文件的篇幅预算 {#spec-file-budget}

每个规范文件有两道按字节计算的荒关门，**超了就是红**，不分文件类型：

| 荒门 | 算的是什么 | 上限 |
|---|---|---|
| `TestSpecCheckGateSpecFilesFitMaxBytes` | 文件**正文**（`## 附录` 及以后不计） | `DefaultContextInjectionMaxFileBytes`（24576 B） |
| `TestSpecCheckGateActiveManifestsFitBudget` | 任务清单注入的每份文件同样按正文算 | 同上 |

预算不是建议值——它是下游项目每轮注入能否装下这份规范的天花板。因此两条规则：

- **结论写正文，来历写 `## 附录`。** 事故复盘、当初的误判、实测数字、被否决的方案，
  对「今天该怎做」没有约束力；它们对**下次不要再踩**才有价值。附录仍被索引、`req:` 仍可解析，
  只是不进注入预算。正文里只留判据、契约与指向附录的锚点。
- **贴顶（剩不到 1 KB）本身就是一次待处理信号。** 下一个改动很可能只需要两句就被荒门拦下，
  而那一刻往往会选择删掉真正有用的判据。开工前先看 `spec check` 顶部的字节数，
  再决定新内容写在哪。

超限时的处置顺序（从便宜到贵）：

1. **把来历搬进附录**——零信息损失，最常用的第一步；
2. **修重复**：同一判据在两个文件各写一份时，选一个权威文件，另一侧只留 `req:` 指针；
3. **拆主题**：以上都不够才开新文件，且拆口要按**主题**切（例如「差集契约」与「剪枝机制」
   是两个消费者视角），不按篇幅对半切。

预算只靠 `spec check` 与 Go 测试两道荒门兑现，不靠人记——所以写好之后直接跑一次
`go test ./internal/specrune -run TestSpecCheckGate` 比目测字节数可靠。

---

## 构建与工具链 {#build-toolchain}

- **唯一入口是仓库根 `Taskfile.yml`**：`task build` / `release`（三平台×两架构矩阵）/
  `test` / `lint` / `clean`。Go 任务统一 `dir: core`，产物落仓库根 `bin/`（不进 Go module）。
- 静态单二进制：`CGO_ENABLED=0 go build -trimpath -ldflags`；版本号唯一来源是
  `git describe --tags`，经 `-ldflags -X main.version` 注入（req:engineering#go-engineering-constraints）。
  忘打 tag 会出 `0.0.0-dev` 产物——发版清单里打 tag 在 release 之前。
- **`bin/specrune.exe` 不随工作区改动更新——验 CLI 行为一律走 `go run`**：

  ```bash
  cd core && go run ./cmd/specrune specs --check   # 编译工作区，看到当前代码
  bin/specrune.exe specs --check                   # 发版产物，可能是几天前的
  ```

  `bin/` 是 `task build` 的**发版产物**，不在开发回路上。用发版产物验门禁拿到的是**旧行为与旧
  退出码**，「改动已生效」会被误判成「改动没生效」。**门禁结论只能来自当前代码的构建，发版产物
  的结论不构成证据。**
- go-task 的 `dir` 必须写 **task 级**——cmd 级 `dir` 会被静默忽略。
- **release 的扩展名必须跟 matrix 的 GOOS 走**：`{{if eq .ITEM.GOOS "windows"}}.exe{{end}}`，
  **不是** `{{exeExt}}`——后者反映**宿主 OS**，在 Linux runner 上会给 linux / darwin 产物也加
  `.exe`。

---

## 发布流水线与工具链版本来源 {#ci-version-source}

> **门禁只有一条命令：`task pr`。** `.github/workflows/ci.yml`（PR 与 master 直推）与
> `.github/workflows/release.yml`（`v*` tag）都调它，`task release:check` 也是它。
> 命令清单只在 `Taskfile.yml` 的 `pr` 任务里出现一次——复制清单正是「本机跑过、
> CI 漏跑一步」的成因（#76 的 modernize 就是这么漏的）。

| 事实 | 锚点 |
|---|---|
| `.github/workflows/ci.yml` 在 `pull_request` 与 `push: branches: [master]` 触发 | `.github/workflows/ci.yml` 的 `on` 段 |
| `.github/workflows/release.yml` 只在 `push` 到 `v*` tag 触发 | `.github/workflows/release.yml` 的 `on` 段 |
| 门禁顺序：`lint` → `test` → `npm:test` → `plugins:test` → `build` | `Taskfile.yml` 的 `pr` 任务 |
| Go 工具链**单一来源是 `core/go.mod`**，工作流用 `go-version-file` | `.github/actions/setup/action.yml` 的 `setup-go` 步 |
| `golangci-lint` **钉死 v2.14.0**（官方安装脚本，不走 `golangci-lint-action`），且**只钉在这一个文件** | `.github/actions/setup/action.yml` 的「安装 golangci-lint」步 |
| 发布工作流**必须 `fetch-depth: 0`**（`git describe --tags` 要完整 tag 历史） | `.github/workflows/release.yml` 的 checkout 步 |
| 发布流水线顺序：`task pr` → `task release` → GitHub Release → npm 发布 | `.github/workflows/release.yml` 的 step |

**required checks 仍然没有。** 本仓是 GitHub Free 私有库，rulesets 与 branch protection 不可用，
所以 CI 只负责**在 PR 上留红绿痕迹**，不能阻止合并。门禁结论以本机对**要推的那份提交**跑出的
`task pr` 为准（req:guides/quality-guidelines#pre-commit-checklist）。

**fork PR 默认不跑。** 仓库 Settings → Actions → Fork pull request workflows 要求维护者 approve
后才执行；没 approve 就没有 checks。这是 #76 的原始形状——**不能把「等 PR 上的 CI」当成检查手段**。

**红叉不一定是代码问题。** 账户欠费或 spending limit 用完时，`.github/workflows/ci.yml` 的 job
会在几秒内失败、steps 全空，annotation 原文是「The job was not started because recent account
payments have failed or your spending limit needs to be increased」。判断方法：看耗时与 steps——
3 秒内失败且一个 step 都没跑，就是没跑，不是没过。处置：去仓库 Billing & plans 处理额度，以本机
`task pr` 的结果为准；**不要为了这个红叉去改代码**。反过来说，在额度恢复之前，PR 上的绿叉也证明不了
任何事——它同样可能根本没执行。

**本地 lint 版本可能与发布流水线不同**：本地装到的未必是 v2.14.0。本地红而发布绿（或反之）时，
**先比对 `golangci-lint version`**，不要先去调规则。

### 本地发布 {#local-release}

> npm 侧的 Node 版本、`npm-smoke` 的取舍、`TAG` 与 stage/publish 的幂等语义
> 都不在这里复述——见 req:npm/npm-distribution#stage-contract。

Actions 额度耗尽或不可用时，用 Taskfile 在同一台机器按发布流水线的顺序手工发版。
**tag 的创建与推送仍由人完成**，Taskfile 不执行 `git tag` / `git push`。

| 任务 | 作用 | 是否不可逆 |
|---|---|---|
| `task release:check` | 发布前门禁（= `task pr`）：`lint` → `test` → `npm:test` → `plugins:test` → `build` | 否 |
| `task release:build` | `task clean` → `task release` → 复制 `LICENSE` → 生成 `bin/checksums.txt` | 否（覆盖 `bin/`） |
| `task release:github` | `gh release create` 上传 6 个产物、`LICENSE`、`checksums.txt` | **是**，需 `CONFIRM=yes` |
| `task release:npm:stage` | 生成 `dist/npm/` 并打印 publish dry-run 计划 | 否（覆盖 `dist/npm/`） |
| `task release:npm:publish` | 把 stage 产物发布到 npm | **是**，需 `CONFIRM=yes` |
| `task release:local` | 按 check → build → GitHub Release → npm 顺序串联以上步骤 | **是**，需 `CONFIRM=yes`，另有交互确认 |

- 预发布同时传 `PRERELEASE=1`（GitHub 预发布）与 `DIST_TAG=next`（npm 不移动 `latest`）；
  只建草稿 Release 传 `DRAFT=1`。
- 推 tag 会触发 `.github/workflows/release.yml`。要完全走本地发布，先 `gh workflow disable release`，
  发布完成后 `gh workflow enable release`。

---

## 静态检查：`go fix` 必过 {#go-fix}

`go fix` 与 `golangci-lint` 是 `task lint` 的两步。工具链内置一组现代化分析器（rangeint、minmax、
stringsseq、mapsloop、slicescontains、errorsastype、newexpr 等，全集见 `go tool fix help`）。现代化
债**随工具链演进持续新增**，一次性清理追不上，所以每次门禁都跑。

- **入口**：`task lint` 的第一步 = `cd core && go fix -diff ./...`（`task lint` 从仓库根跑）。只读，
  有可现代化项时打统一补丁并**以非零码退出**——退出码即门禁，不做「有命中也放过」。
- **必须带 `./...`**：裸 `go fix` 只作用于当前目录的包。
- **命中即应用**：`go fix ./...` 原地改写，随后**必须全量编译 + 测试**——fixer 建议不保证编译通过。
- **命中只能应用或改写**：cmd/fix 不支持逐行抑制，`ignore_error` / 删掉这一步只会让门禁变装饰。
  `-diff` 的补丁编译不过或语义变了就不要应用：改写触发模式使其不命中，并在现场留「为什么不能换」
  的注释（范本：`primaryCodeOf` 用非 error 接口接住 `errors.As`）。
- **工具链下限 1.27.3**：`errorsastype` 在 1.27.1 会对非 error 的 `errors.As` 目标给出编译不过的
  建议（`errors.AsType[interface{ Code() int }]` 不满足 `E error`），而 cmd/fix 无抑制手段——门禁
  在旧工具链上恒红。1.27.3 起分析器先判目标类型是否实现 `error`，不再误报。所以 `core/go.mod` 的
  `toolchain` 钉 1.27.3；红绿与预期不符时先 `go version` 比对。
- 现代化改写**单独成 `chore:` 提交**，不与功能改动混提。

## 静态检查：`golangci-lint` 必过 {#golangci-lint}

- **入口**：`task lint` 的最后一步 = `cd core && golangci-lint run ./...`（第一步是 `go fix -diff`，
  req:guides/quality-guidelines#go-fix）。**退出码即门禁**，不做「有命中也放过」。
- **linter 集合 = v2 默认 `standard`**：errcheck / govet / ineffassign / staticcheck / unused。
  `core/.golangci.yml` 只做两件事：豁免打印调用、关掉会截断告警的去重上限。除这两条外**不钉任何
  东西**——要加规则先改本节。
- **`max-same-issues` 与 `max-issues-per-linter` 必须都为 0**（`.golangci.yml` 的 `issues` 段）：默认值分别
  是 3 与 50，同一类告警只吐 3 条、单 linter 最多 50 条——实测 268 条 errcheck 只显示出 12 条，
  「看着快修完了」是截断造成的错觉。**两个键都影响可见告警的条数，只关一个仍然截断。**
- **必须带 `./...`、必须在 `core/` 下跑**（module 边界见 req:core/directory-structure#module-layout）。
- **工具缺失即失败**：Taskfile 的 precondition 打印安装命令，而不是让「没跑」长得像「通过」。
- **typecheck 先于 linter**：某包编译不过时该包所有 linter 被静默跳过，只报一条
  `[linters_context] typechecking error`。输出里只剩编译错误时先修编译。

**错误矩阵**

| 条件 | 现象 | 处置 |
|---|---|---|
| `golangci-lint` 不在 PATH | precondition 失败并打印安装命令 | 装完重跑 |
| 某包编译不过 | `[linters_context] typechecking error`，该包零 linter 命中 | 先修编译，再看门禁结论 |
| linter 命中 | 退出码 1，逐条 `file:line:col: message` | 修；确属无害的用显式 `_ =`，**禁止整包豁免**（`exclude-files` / 关 linter） |
| 干净 | 退出码 0、无输出 | — |

### 忽略一个错误返回值：资源 Close 写在代码里，打印豁免写在配置里

界限是**「调用方拿它能做什么」**。

**一、资源 Close：写在代码里。** 关不掉就没法做任何补救，必须逐条显式承担：

```go
// 错：defer 里静默丢掉 Close 的错误
defer key.Close()

// 对：空白赋值 = 显式承担这个错误，不靠配置白名单藏起来
defer func() { _ = key.Close() }()
```

测试代码同样受管（`--tests` 默认开启）。

**二、往 stdout/stderr 打印：豁免在配置里。** CLI 的输出目标断了之后**调用方没有任何可做的事**
——管道关了命令只能退出，重写一遍也送不出去。逐条加 `_, _ =` 是纯噪声，且每个新命令都要重复
一遍样板。所以这一类写进 `core/.golangci.yml` 的 `exclude-functions`（`fmt.Fprint` /
`fmt.Fprintf` / `fmt.Fprintln`）。

**判据：能补救的写代码，补救不了的写配置。** 豁免只此三项、只豁免函数本身（不分调用点），别扩到
`os.ReadFile`、`db.Query` 之类真能重试或该报错的地方。新增豁免必须同批改本节。

---

## 依赖纪律：stdlib 优先 {#dependency-discipline}

判断流程与完整选型表见 req:engineering#dependency-selection。直接依赖仅 6 个：
`charm.land/bubbletea/v2`、`charm.land/huh/v2`、`charm.land/lipgloss/v2`（TUI 呈现）、
`golang.org/x/sys`、`golang.org/x/text`（jscompat 底座）、`modernc.org/sqlite`（纯 Go SQLite）。
加新依赖必须先回答：stdlib 为什么不够、维护状态如何、是否破坏 `CGO_ENABLED=0`。

已被否的选型（防重犯）：

| 被否方案 | 原因 |
|---|---|
| `flag` 包做子命令解析 | 在第一个位置参数后停止解析选项，`task create <title> --slug x` 直接失败 → 手写分发（req:core/cli-command-surface#parse-args） |
| 第三方 YAML 库 | 子集解析器可控；`gopkg.in/yaml.v3` 维护不活跃（req:core/storage-guidelines#yaml-parser） |
| cobra 类命令框架 | 手写分发已覆盖「子命令 + 位置参数 + 任意位置长选项 + 布尔短选项聚合 + 可重复选项」；若将来替换分发器，先写决策笔记并更新本表 |

---

## jscompat 铁律 {#jscompat-rules}

任何包需要 JS 语义（完整大小写映射、UTF-16 码元长度、ECMAScript 空白集、ISO 毫秒时间戳、UTF-8
容错解码）**必须 import `internal/jscompat`**，禁止就地用 `strings.ToLower` / `strings.EqualFold` /
`len(s)` 近似——偏差会让 Go 读不懂上游写下的磁盘格式，且逐处漂移无法审计。

### 自查命令与它的真实输出

```bash
cd core && rg "strings.ToLower|strings.EqualFold" internal/
```

**命中很多是常态**。正确的判据不是「命中处都是展示路径」，而是**逐处能说清为什么这里用
`strings.ToLower` 是安全的**（三问判据见 req:core/jscompat-primitives#full-vs-simple-mapping）。

| 类别 | 判据 | 实例 |
|---|---|---|
| **ASCII-only，构造上就安全** | 值域被正则或字面量约束成 ASCII，大小写映射不可能分叉 | `core/internal/specrune/session.go` 折叠 git OID（`commitTokenRe` 已限定 7-40 位十六进制）；`core/internal/specrune/yaml.go` 解析布尔标量；`cli.go` 的 `boolFlag` 折叠 `--x=true/yes/1/on` |
| **走别的等价实现，理由在案** | 不是 `jscompat`，但同样是 full case mapping，且现场有论证 | `core/internal/specrune/initbootstrap.go` 附近 `var lowerCaser = cases.Lower(language.Und)`（x/text）——理由是 slug 语义要求「先小写再 NFKD 分解」，组合记号要落进非字母数字类被换成 `-` |

**真正该盯的是第二类**：它绕开了「唯一出处」这条纪律，靠现场注释自证。新增这类实现时，注释必须
写清**为什么 `jscompat` 在这里不适用**。

> **不要给「剩下的命中」打包票。** 曾经写过「其余命中都是进程内比较，不落盘、不跨进程」——已被
> `platform.go` 证伪：`DetectPlatform` 读 `SPECRUNE_PLATFORM` 这个**任意用户
> 输入**的环境变量，结果进平台键与**会话键**（`.specrune/.runtime/sessions/<key>.json`），明确
> 落盘。它一度被当成安全，是因为紧挨着 `platformProjectEnv` 那张**全 ASCII 字面量表**——那张表
> 只管**回退路径**，管不到 env 路径。**看着相邻就以为同一条路径，是第二类判断最常见的错法。**
> **凡要写「刻意如此」，必须能指出上游或某处显式决策记录为据**；指不出就不许写。把一个 bug 归类
> 成「刻意设计」，能让自己不必去查上游——分类动作本身有**掩盖缺陷的结构性倾向**。

---

## 注释与文档约定 {#comment-doc-conventions}

- **非必要不写注释。代码本身能说清的不注释。** 判据是「删掉这行注释，读者会不会做出错误改动」；
  不会，就是噪声。类型、循环、显而易见的空值检查都属此类。
- **只在需要时注释，且只解释「为什么」而非「做了什么」**——具体是三类现场：复杂业务逻辑、模块
  限制（为什么不能那样改）、设计权衡（为什么选 A 不选 B）。`internal/mem/sqlite.go` 的包注释
  （三段式：约束→实测依据→策略）是范本。
- **「为什么」也不能兜底放行**：解释完仍不产生下一任维护者的决策（复述过程、自证清白、弥合不了
  的差异就地的抱怨），同样不写。
- **变更历史不进注释**：「之前 / 原来 / 不再 / 改成」的叙述和日期括注只写仍然成立的当前契约，过程归
  git log。被删的旧行为读者会以为还在，这是误导而不是解释。
- **注释与代码对不上，比废话更糟，一定删**：先对代码核实，确属对不上就删到句子 / 从句级，剩下的仍要
  通顺；核实后其实成立的保留并写明理由；挂错位置但为真的 doc 搬回所属函数，不删了之。规范引用了被删
  句子时同批改规范——假话不能只剩规范在说。
- **代码注释引用别处代码写符号名，不写 `file.go:N`**：行号在下一轮注释清理后整体错位，且没有任何
  门禁会报——规范正文有 `line-anchor` 警告（req:spec-assertion#spec-assertion-noline），代码注释没有。
- 引用需求规格用 `req:<file>#<slug>`，指 `.specrune/spec/` 根目录散文文件里的锚点；**行为改动先改
  规格再改代码**。
- 改机制必须同批写决策记录，写前先检索历史：`rg "<关键词>" .specrune/tasks`。

---

### `ponytail:` 标记 {#ponytail-marker}

同一个文件里保留一处**刻意的简化**时，用 `// ponytail:` 写清三件事：省掉了什么、代价上限在哪、
什么条件下升级（例：「单文件够用，多文件并行时再上锁」）。它不是待办清单，是给下一位读者的决策
记录——没有这段话，简化会在评审时被当成疏漏反复重提。

## 分支纪律：禁止直接在 master 上提交 {#branch-discipline}

**所有新的 Feature / bug 修复必须基于 `master` 开分支进行修改，禁止直接在 `master` 上提交**；
**分支成果一律经 PR 合入 `master`，禁止本地合并后推送**。master 是基线与合并目标，直接提交没有
主题边界——不能按分支审查、不能整体回滚。

- **开工第一步先确认不在 master 上**：

  ```bash
  git branch --show-current   # 输出 master 时先切分支，再动手改
  git switch -c feature/<主题>
  ```

- 命名沿用既有形态：`feature/<主题>`、`research/<主题>`、`fix/<主题>`。
- **改完才发现站在 master 上**：`git switch -c <branch>` 会把未提交的工作区改动一并带过去——
  先切再提交，不要先提交再搬迁。
- **spec / docs 变更跟随所在分支，不另开分支**：规范更新是某次实现或裁决的**后果**，不是独立
  主题。在 feature 分支上改行为，就同批把规范修订提在那个分支上，提交信息标 `docs(spec):` 以便
  与功能提交区分。

### 合入 master 走 PR {#merge-via-pr}

**经 Pull Request 合入 `master`，不做本地合并后推送**（`git switch master` → `git merge <branch>`
→ `git push` 一律禁止）。

- **建 PR**：`gh pr create --base master --head <branch>`。评审挂在 PR 上；`.github/workflows/ci.yml`
  会在 PR 上跑 `task pr`（req:guides/quality-guidelines#ci-version-source），但 fork PR 需维护者
  approve 才执行，且没有 required checks，所以建 PR 前必须在本机跑完全部检查。
- **建 PR 前先跑收尾（`finish-work`）**：本分支必须已经跑过 `task finish`、`session record`、
  `task archive <task>`，两笔自动提交（`chore: record session`、`chore(task): archive …`）落在**这个
  分支**上。没跑就先补跑，再建 PR。
  - **为什么不能等 PR 合入后再收尾**：archive 与 session record 是本次会话的收尾产物。跑在
    `master` 上就是直推，另开分支则只为装这两笔提交；落在功能分支上，它们才随 PR 一起进基线。
  - **顺序**（`specrune-finish-work` 技能）：工作提交 →
    `chore: record session` → `chore(task): archive …`。记录头的 `task:` 靠活跃任务指针解析，归档会
    清掉指向该任务的会话指针，归档在前则 `task:` 恒为空且命令仍退出码 0；收尾命令自身又会在脏工作区
    上停下，所以功能提交必须先于它。
  - **自查**：`git log --oneline master..HEAD | rg 'chore\(task\): archive|chore: record session'`。
- **建 PR 前必须通过全部静态检查，任何一项红都不许建**。全集就是「提交前自查」里的静态检查部分：

  ```bash
  task lint                                   # 仓库根：go fix -diff ./... + golangci-lint run ./...
  cd core && gofmt -l . && go vet ./...       # 格式与 vet
  ```

  `gofmt -l` **有文件名输出就是红**（它本身退出码仍为 0），必须输出为空；其余命令以退出码为准。
  **CI 门禁跑的是 `task pr`，其中静态检查只有 `task lint`**，`gofmt` / `go vet` 不在里面——不能拿
  「tag 发布会跑 lint」替代本地全量检查，也不能以「发布时会跑」为由先建 PR 后补。
- **静态检查必须对着「要推的那份提交」绿**：`go fix -diff` 读的是**工作区**而不是提交。本地跑过
  `go fix ./...` 却没提交时，`task lint` 本机绿、推上去的提交在发布流水线里照样红——「打 tag 后
  才发现 lint 失败」多半就是这么来的。所以建 PR 前先 `git status --short` 确认工作区干净（或改动
  都已提交），再跑上面的检查；已经建了才发现红，把 `go fix` 的改写单独提一个 `chore:` 提交推上去
  （req:guides/quality-guidelines#go-fix），别把红留到发版。
- **本地合并没有挂载点**：review 发生在 PR 上；先本地 merge 再 push，等于删掉「复核后才进基线」
  这一步。
- **平台侧没有强制门禁，CI 只留痕迹**：本仓是 GitHub Free 上的私有库，rulesets 与 branch
  protection 均不可用（相关 API 返回 403）；`.github/workflows/ci.yml` 会在 PR 上跑 `task pr`，
  但 fork PR 需维护者 approve，且没有 required checks——红绿记录不阻止合并。绕过 PR 直推
  `master` 仍会成功。要变成平台强制只有两条路：升级到 GitHub Pro，或把仓库转为公开——两者
  都动了账户或可见性，需单独裁决。

---

## 提交前自查 {#pre-commit-checklist}

```bash
# 0. 分支闸门：站在 master 上就拒绝自查（见「分支纪律」）
[ "$(git branch --show-current)" != "master" ] || { echo "在 master 上：先 git switch -c <branch> 再动手"; exit 1; }
# task pr 从仓库根跑（go-task 从 cwd 向上找 Taskfile.yml）：
#   lint → Go 全量 → npm 单测 → 插件测试 → 本机构建
task pr
# 格式与 vet 的明细（task lint 只跑 go fix 与 golangci-lint，不单独列出这两项）
cd core && gofmt -l . && go vet ./...
```

`task pr` 串起的五步都硬卡退出码，**没有豁免**；`task lint` 命中处置见上文两节。
**这份清单同时是建 PR 的前置门禁**，且必须对着要推的那份提交——见 req:guides/quality-guidelines#merge-via-pr。
