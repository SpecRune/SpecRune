# 一致性校验

## 规格引用校验（specs --check） {#spec-ref-check}

### 目标 {#check-goal}

规格文件大量引用仓库内实体（决策笔记、源码路径、本规格的 `req:` 锚点）。引用一旦悬空，
规格就从「权威」退化为「误导」。本机制提供机械化的引用存在性校验，作为 CI 闸门。

### 命令面 {#check-command-surface}

`specrune specs --check [--package PKG] [--json]`

- **进程内实现**：检查无状态、纯只读、面向 CI，直接调进程内实现，无跨进程方法面（req:architecture#daemon-rpc-retired 已标废弃）。
- 退出码：发现**真错误**（`index-ref` / `path-ref` / `anchor-ref` / `index-orphan` / `assertion`）= 1；干净 = 0；用法错误 = 2（既有约定）。`path-example` 是归类的文档示例，**不计入退出码**（req:consistency#example-classification-exit-code）——「分类」而不是「隐藏」。
- `--json`：单行 JSON `{"problems": [...]}`，每项含
  `specPath / line / kind / ref / message`；无问题时 `problems` 为空数组。

### 检查范围（六类问题） {#check-scope-classes}

| 类型 | 来源 | 判定 |
|---|---|---|
| `index-ref` | index.md「Guidelines Index」表内链接（既有 IndexRefs 解析） | 目标文件必须存在 |
| `path-ref` | 正文反引号 token 与行内 markdown 链接中形如仓库路径者 | 按「规格所在目录 → 仓库根 → `core/` → `core/internal/` → `.specrune/`」顺序解析，全部未命中**且不满足 req:consistency#example-classification-exit-code 分类判据**才记悬空；任务标准工件名（`prd.md`、`design.md`、`implement.md`、`implement.jsonl`、`check.jsonl`、`task.json`）按「任意任务中存在」解析，**活跃任务与归档任务都算**（归档在 `tasks/archive/<YYYY-MM>/<任务>/`，比活跃任务深两级） |
| `path-example` | 同上，但**解析不出是应该的**（占位模式、机器本地路径、Go 包路径、行号锚点、运行期产物目录） | 分类判据见 req:consistency#example-classification-exit-code；照样逐条输出，**不计入退出码** |
| `anchor-ref` | 正文与 Go 注释里的显式标记 `req:<file>#<slug>`；历史写法 `req:<layer>/<file>#<slug>` | 不带层前缀的命中 `spec/<file>.md`（散文在根目录）；带层前缀的先找 `spec/<layer>/<file>.md`，再找同层 `<stem>-*.md`，最后回退 `spec/<file>.md` |
| `index-orphan` | 某层 `index.md` 的文件清单（Guidelines Index / `文件清单` 表）未收录的**本层直接子 `.md`** | 文件存在但无人收录（孤儿）；只判直接子文件、只判**已有清单**的层（req:consistency#index-orphan） |
| `anchor-duplicate` | 同一文件里同一 `{#slug}` 在**标题行**上被声明两次以上 | 真错误；报第二次及以后的位置，`message` 给首次声明行号（req:consistency#anchor-duplicate） |
| `retired-budget` | 单文件退役块行数占非空行比例 ≥ 10% | **警告级，不计退出码**；判据只认「标题含关键词」与「`> 已被` / `> 墓碑` 开头的行」，不认「行内包含」（req:spec-health#retired-budget） |

扫描面是 `.specrune/spec/**/*.md` 与 `core/**/*.go`（含 `_test.go`——测试里的引用同属活引用面，但只认**注释**：整行 `//`、行尾 `//` 与块 `/* … */` 一视同仁（req:consistency#ref-coverage-rulings 裁决 1）；字符串字面量里的 `req:` 是夹具数据，不是活引用）。后者是 **R5 漂移根因**的修复：此前只扫 `.specrune/spec/**`，Go 注释里的 `req:injection-chain#research-package-priority` / `req:mem-search-scoring#mem-search-scoring` 长期无人校验，静默漂移了数个任务周期。`.specrune/tasks/**`、`.specrune/sessions/**`、`.specrune/.state/**`、`.git/**` 是**显式排除**的历史/运行期树（R8 历史冻结）。

行为权威层 `requirements/**` 只查 index-ref 与 anchor-ref，**不查 path-ref**：该层是散文，反引号 token 多为描述性引用与 req:consistency#example-classification-exit-code 的反例（`archive/2099-99/`、`core/generated/` 之类**故意不存在**的示例），path-ref 在此只制造误报；该内容在旧单体规格文档时代本就不在扫描面内。

**裁决（2026-10-10 实测，req:consistency#ref-coverage-rulings 裁决 2）**：临时打开该层的 `path-ref` 校验，当前干净仓立即退 1、报出约 150 条，逐类核对**真错误 0 条**——退役/历史路径（`.trellis/` 家族、`internal/console`、`web/`、`daemon/*.go`）、以**其它基准**书写的裸文件名（`start.md`、`continue.md`）、外部标识（`@scoped/pkg`、`/api/...` 路由）与「上游曾是什么」的事实陈述。整体豁免**正确且必须**；**不**引入分类规则：这些 token 形态完全合法、只是不属于仓库路径引用，给不出既窄又能证伪的判据，放宽只会把真悬空一起放过。

**子节编号的锚点精度只到节（req:consistency#ref-coverage-rulings 裁决 3）**：`§4.3-1` / `§6.1-1` 这类是契约块内的**编号列表项**，不是标题，没有独立锚点。**不**提升为标题——那要重排整篇并重写全部引用面，收益与代价不成比例；`req:` 契约的粒度本来就到「契约块」，列表项是块内枚举。

path-ref 的 token 过滤规则**宁漏报不误报**：排除 URL、**首段是域名且其后必有 `/`**者
（`golang.org/x/sys`、`modernc.org/sqlite` 是模块路径）、锚点、含空格/通配符/`..`/`|` 者；
**含 `:` 且冒号后不是行号锚**（`^\d+([/-]\d+)*$`）者——CSS 的 `position:absolute/z-index`
类文本不是路径；**以 `+` 开头者**——diff 装饰前缀（`-` 开头既有）；
不带 `/` 的裸文件名只认文档与配置后缀（`.md`/`.yaml`/`.yml`/`.json`/`.jsonl`），带 `/` 的才检查
全部已知后缀。同一目标已被 index-ref 报告过时不重复报。

域名判据**要求后面有斜杠**，这条是承重的：写成「首段是域名即可」会把 `prd.md` /
`index.md` / `config.yaml` / `task.json` 全部当裸域名跳过（`prd` 匹配首段、`md` 匹配
两字母以上字母、行尾匹配结尾），于是上面「裸文件名只认文档与配置后缀」那道门对**任何正常
裸文件名都不可达**，一个真实不存在的裸文件名也不会被报出来。放行裸文件名不会把裸域名变成
误报——`golang.org` / `example.com` 的真后缀（`.org` / `.com`）不在文档后缀表内，仍由
那道门滤掉。

frontmatter `globs` 不校验：无权威文件清单可对，req:injection-chain#spec-layering-and-injection 维持人工清单决策。

### 孤儿检测（`index-orphan`） {#index-orphan}

某层目录里有 `index.md`、且它的「Guidelines Index / 文件清单」表解析出了子文件清单时，
**该目录下的直接子 `.md`**（不含 `index.md` 自身）必须都在清单里；缺一项即报
`index-orphan`。它是**真错误**（计退出码），与引用存在性无关——报的是「文件存在但无人收录」。

两条防误报的承重墙：

- **只判直接子文件**：子目录里的文件不属于本层清单的收录范围，递归扫会把它们全部误报成孤儿；
- **有清单才判**：`IndexRefs` 为空说明这份 index 没有可对的权威清单（如 `guides/index.md` 的标题不在识别表），跳过而不是乱猜。

清单标题的识别面包含 `index` / `指南` / `guidelines` / **`文件清单`**。中文层
（`backend/index.md` 的 `## 文件清单 {#file-inventory}`）曾因漏认「文件清单」导致该层
`IndexRefs` 恒空——`index-ref` 与孤儿检测双双静默失效；补认后 backend 的 index 断链
才重新纳入 `index-ref`。

### 锚点重复声明（`anchor-duplicate`） {#anchor-duplicate}

同一文件里同一个 `{#slug}` 被**声明了两次以上**即报 `anchor-duplicate`，**真错误**（计退出码）。

判据只认**标题行**上的 `{#slug}`，与 `req:` 解析同源：散文里提到的字面量不是锚点，
重复提及也就不算重复声明；代码围栏内的伪标题同样跳过。报在**第二次及以后**的出现位置，
`message` 给出首次声明的行号。

**为什么它必须独立成一类真错误**：重复声明**不破坏解析**——`req:` 解析命中第一个就返回
true，所以 `anchor-ref` 对它完全无感，五类引用检查全绿。它坏在别处：

- 两份正文并排放着，引用方永远只看到其中一份；
- 删掉任一份都可能让另一个引用方的语义悄悄改变；
- 它只由「复制粘贴」产生，**没有合法场景**。

**产生自真实事故**：2026-10-24 两层规格树合并时，`engineering.md` 里 `transport-af-unix-retired`
与 `runtime-directory-retired` 各被写了两遍（第 68-76 行与第 96-104 行逐字相同），
而当时 `specs --check` 报 0 真错误。这类错误在合并、迁移、拆文件时最容易发生。

### 引用校验覆盖面裁决 {#ref-coverage-rulings}

PR #17 重构**自己留下的**五项覆盖面缺口，逐项裁决（做 / 不做 / 后续）。**不做**的也在此
记明原因，不留暗箱：

| # | 缺口 | 裁决 | 说明 |
|---|---|---|---|
| 1 | Go 注释只扫整行 `//` | **做** | 扫描面扩到整行、行尾与块注释三形态；字符串字面量里的 `req:` 仍不是活引用（req:consistency#check-scope-classes 扫描面） |
| 2 | `requirements/` 层豁免 `path-ref` | **不做（保持豁免）** | 实测打开后报约 150 条、真错误 0 条；见 req:consistency#check-scope-classes 的裁决段 |
| 3 | 子节内编号无独立锚点 | **不做** | 编号列表项不提升为标题，精度只到节（req:consistency#check-scope-classes） |
| 4 | Go 侧「文档限定」的裸 `§N` | **做（限定 Go 侧）** | 注释里明确命名 backend 规范的裸 `§N` 收敛为 `req:backend/<file>#<slug>`；spec 正文一侧与任务工件 / research 引用不动（无稳定锚点或属另一侧） |

### 非目标 {#check-non-goals}

- 不校验引用的**内容**正确性（路径存在 ≠ 语义未过时）；
- 不修复悬空引用，只暴露；
- 不检查网络引用。

### 示例的分类与退出码 {#example-classification-exit-code}

`path-ref` 的 token 抽取对**形态**过滤，文档里的举例于是被一并当成断言来校验：
占位模式（`archive/<YYYY-MM>/`）、Go 包路径（`os/exec`）、机器本地路径
（`~/.local/share/opencode`）、协议片段（`</workflow-state>`）。这些解析不出是**应该**的。
按已测比例，悬空清单里约 57% 是这类误报——门禁恒红，于是「恒红的测试会训练所有人忽略它」。

**决定：分两类。** 满足下列五条判据之一的 token 归为 `path-example`：它**照样逐条输出**
（`kind` 字段与文本行都带 `path-example`），但**不计入退出码**——退出码只由真错误决定。

| # | 判据 | 反例（必须仍报为真错误） |
|---|---|---|
| ① | 含 `<` / `>` 占位标记 | `archive/2099-99/` |
| ② | 以 `~/` 起头，或以 `$VAR` / `%VAR%` 起头 | `.specrune/config.yaml` |
| ③ | 无扩展名、无尾斜杠、末段是合法 Go 标识符，且首段是标准库一级包名或 `x`（`internal` **刻意不在表内**） | `internal/daemon`、`os/exec.go`、`archive/` |
| ④ | 行号锚点形态（`:12` / `:139/152` / `:10-12`）且**基路径可解析** | `trellis/ghost.go:12` |
| ⑤ | **运行期产物目录**：token 写成目录形态（带尾斜杠）**且**路径被**目录型** gitignore 规则圈住（规则尾斜杠）**且**整条基准链上都当前不存在 | 被 `.gitignore` 误收的源文件（`.specrune/generated.md`）；非 gitignored 的缺失路径；与某目录型规则同名的文件引用（`.specrune/probe`） |

四条判据都刻意**窄**：判据是「结构上不可能是仓库内真实引用」而不是「含 `<` 就放过」。
反例一栏由测试反向验证——这些 token 与正例形似，规则一旦放宽就全被放过，门禁就此失去
唯一的价值。`message` 字段逐条给出归类理由，否则「已分类」会退化成不可审计的豁免。

**已知并接受的代价**：退出码转绿后，「靠 spec check 发现文档里写错的示例路径名」这条
能力消失，只能靠人读输出。选另一条路（静默跳过）会让它消失得更彻底——连输出都没有。
因此**输出必须继续列出这些示例**：文本模式给出「共 N 个问题：真错误 X、文档示例 Y」
的汇总，`--json` 的 `problems` 数组同样包含它们。

#### 判据⑤：运行期产物目录

判据⑤已拆到 req:runtime-artifact-example#runtime-artifact-example-rule——本文件触达注入预算上限后的**纯搬运**，判据与语义一字未改。

**第六类 `assertion`**（判定规格**对代码的声称**，不判引用存在性）同样因本文件触达注入
预算上限而拆到 req:spec-assertion#spec-assertion——本文件保留它在退出码分类里的位置
（真错误，非 `path-example`）。

---

## 面包屑路由层：块内容要能驱动 step、唤醒 skill {#breadcrumb-routing}

### 背景 {#breadcrumb-background}

2026-10-05 的闭环审计（`.specrune/tasks/archive/2026-10/10-05-skill-loop-audit/research/`）
对 7 个 `[workflow-state:*]` 块做了逐块统计，得到三个 0：

| 统计项 | 匹配数 |
|---|---|
| `specrune-[a-z]+` 形式的 skill 名 | **0** |
| `\b[123]\.[0-9]\b` 形式的 step id | **0** |
| 字面量 `required` | **0** |

面包屑是**唯一的逐轮注入面**，块里没有 skill 名，宿主就没有稳定触发词可匹配；
块里没有 step id，模型就无法知道「我现在在 2.1」，因而无法自主决定调
`specrune context --mode phase --step N.N`。那条命令要求调用方**已经知道 N.N**——
于是逐轮通道能按编号驱动的 step 数为 **0**。

`workflow.md` 承担着 `specrune-meta/SKILL.md:41-43` 自己宣称的
「local workflow source of truth」，却不提及它管辖的任何 skill。

**已确认的连带缺陷**（块与 step 正文内容重复导致各自漂移）：

- `completed` 块把 3.3 的两条判断规则压成一句口号。照块字面执行 = 无条件改
  spec，而 3.3 正文（`:339-344`）明确禁止——**块在教一件正文禁止的事**。
- `in_progress` 块丢掉了 2.1 最关键的一句：「上下文不够就加进 `implement.jsonl`
  重新派发，不要手工把 spec 粘进 prompt——下一次派发不会有」。
- `in_progress-inline` 把 2.2 唯一的锚点 `check.jsonl` 整个删掉，inline 模式下
  check 阶段失去存在依据。
- `done` 随 req:task-lifecycle#terminal-state-done-merge 并入 `completed` 后，唯一无块的状态是 `canceled`，落
  `genericBreadcrumbBody` 零信息兜底。

**req:task-lifecycle#terminal-state-done-merge 补上可达性之后仍缺一步**：没有任何一处告诉模型怎么从 Phase 2 走进
Phase 3。`in_progress` 块只说「before moving to Phase 3」，不说什么是那个动作。
`task finish` 是 `completed` 块的唯一入口，不点名它，Phase 3 就没有自动入口。

### 裁决记录 {#breadcrumb-decision}

| # | 决策点 | 选定 | 否决项与代价 |
|---|---|---|---|
| 1 | 块里放多少 | **只放与本状态相关的 skill/step，每块 ≤ 8 行** | 放全集：逐轮注入是每轮都付的成本，塞满等于把 `start.md` 路由表搬进上下文 |
| 2 | 块与 step 正文的关系 | **块给判断与路由，正文给全文** | 把正文全文搬进块：块会变成第二份真值，两份各自漂移——这正是本节要修的病因 |
| 3 | step 怎么给 | **块内出现编号 + 一行 `--step N.N` 取全文命令** | 不给编号：`--step` 是唯一可用的 step 路径，却没人知道编号 |
| 4 | `canceled` 块写什么 | **说明「没有收尾指引」+ 三个命令** | 复用 `no_task` 正文：会误导模型去建新任务，而 canceled 任务的正确动作是 `show`/`start`/`archive` |
| 5 | `delegated` | **逐字不动** | 补 step id：它按设计不对应任何 step（纯禁令），硬塞编号是造假 |

### 契约 {#breadcrumb-contract}

**R1 每个块点名它该用的 skill**

| 块 | 点名 |
|---|---|
| `no_task` | `specrune-brainstorm`（需求不清或新特性时） |
| `planning` / `planning-inline` | `specrune-brainstorm` |
| `in_progress` | `specrune-before-dev`（回灌 spec 的那一环） |
| `completed` | `specrune-update-spec` |
| `canceled` | 无 workflow skill——它不对应任何 step |
| `delegated` | 不变（纯禁令） |

**R2 给出 step id 与取全文命令**

块内出现 `1.1` / `3.3` 之类编号，并给出
`specrune context --mode phase --step N.N`。这是让 `--step` 路径可被自主发现的
唯一办法。

三块**刻意豁免**，豁免本身是设计的一部分：

| 块 | 豁免理由 |
|---|---|
| `delegated` | 纯禁令，按设计不对应任何 step（判据 5） |
| `no_task` | 还在 Phase 1 **之前**，没有任务可对应；它给的是建任务命令本身 |
| `canceled` | 已**出流程**（被放弃），没有下一步可指向 |

给这三块硬塞编号等于造假——那会让人去找一个不存在的步骤。

**R3 `in_progress` 点名 `task finish` 作为进入 Phase 3 的入口**

req:task-lifecycle#terminal-state-done-merge 之后 `task finish` 转 `completed` 且保留指针，`completed` 块才会渲染。
不说它 = Phase 3 无自动入口。

**R4 `completed` 块必须带上 3.3 的两条判断规则**

1. 编辑前先读目标 spec 文件——重复小节比缺失更糟；
2. typo 级改动就别更新——那类噪声会让真更新更难找。

块在教一件正文禁止的事，比没有块更糟。

**R5 新增 `canceled` 块**

说明这是已放弃而非做完的任务、没有收尾指引，并给出 `task show`（看）/
`task archive`（归档以保留「被放弃」这条记录）/ `task start`（捡回：单跑即翻状态并留痕）。

> **2026-10-21 更新（A 级冲突收口）。** 原文此处给的是 `set-status in_progress` +
> `task start` **两条都要**，理由是「`recordStartState` 只翻 `planning`」。该前提已不成立：
> `recordStartState` 增加了 `canceled → in_progress` 分支并自动追加留痕
> （req:task-workflow#start-revives-contract R1/R2）。**为什么当初判错**见
> `.specrune/tasks/archive/2026-10/10-05-start-revives-canceled/research/why-two-commands-was-wrong.md`。

这条块的主要价值是**阻止模型对 canceled 任务跑 `finish`**——
`FinishTask` 已有守卫（req:task-lifecycle#terminal-state-done-merge），块是注入层的第二道。

**R6 每块 ≤ 8 行**

逐轮注入，每块都付成本。常驻不等于塞满：全集罗列是 `specrune-continue` 技能
路由表的职责，而那张表只在用户手动跑 `/specrune-start` 或 `/specrune-continue`
时出现（10-24 起两条命令读同一份技能正文）。

**R7 双份同步**

`core/internal/trellis/scaffold.go` 的 `DefaultWorkflowMD()` 与
`.specrune/workflow.md` 安装副本**必须逐字一致**——新装走模板、存量走文件，
两条路不同步会分裂成两种行为。

### 已知边界 {#breadcrumb-known-limits}

**块里的 skill 名不保证宿主一定唤醒。** 它提供的是稳定的匹配词，提高命中率，
但宿主是否扫 description、以及扫不扫，仍取决于宿主实现。本节只保证
「逐轮上下文里有这个名字」，不声称「skill 一定会被加载」。

**`start.md` 的 skill 路由表与本节的 `completed` 块会同时存在。**
这是有意的重复：`start.md` 只在手动跑 `/specrune-start` 时出现，
`completed` 块每轮都在，两条路都得通。两者内容一致性靠人工同步，
**尚无守护**——`start.md` 不在 `ValidateWorkflow` 的检查范围内。

### 非目标 {#breadcrumb-non-goals}

- 不改 `BuildBreadcrumb` 的渲染逻辑，也不改 `DeriveWorkflowStatus`。req:task-lifecycle#terminal-state-done-merge 的
  `terminal_reachable_test.go` 已钉住可达性，本节只改**块的内容**。
- 不动 `delegatedBreadcrumbBody`（缺块时的内建兜底）——与块内容是两回事。
- 不把 `start.md` 的整张 skill 路由表搬进面包屑（见判据 1）。
- 不补 `done` 块——req:task-lifecycle#terminal-state-done-merge 已把它并入 `completed`。
- 不动 step 正文。本节改的是「块指向正文」的质量，不是正文本身。

### 守护机制 {#breadcrumb-guard}

- `internal/trellis/workflow_test.go`：逐块断言 skill 名 / step id 存在，
  `completed` 块含两条判断规则，`in_progress` 块含 `task finish`，
  `canceled` 块存在且非空，每块 ≤ 8 行。
- `delegated` 块**逐字未改**的断言——它是刻意豁免的，防止后续顺手「统一风格」。
- 双份同步断言：`DefaultWorkflowMD()` 的块集合与 `.specrune/workflow.md` 一致。
- 实跑快照：`DeriveWorkflowStatus` + `BuildBreadcrumb` 对 8 个状态各自产出预期块正文。
  只测「块里有没有这个词」不够——要断言渲染出来的**产物**含它。

## 流程表面一致性：跨模板路由与失实描述 {#workflow-surface-consistency}

### 背景 {#workflow-surface-background}

req:consistency#breadcrumb-routing 给 native 模板的 8 个面包屑块补上了 skill 名、step id 与判断规则。收尾时逐条核对其余流程表面，发现**流程表面之间互相矛盾**，其中一条会静默吞掉两个必做步骤。

**核心缺陷：共享命令硬编码了单模板的编号。** `continue.md` 是**所有模板共用**的命令，它的路由表写死 `3.3 (spec update) → 3.4 (commit) → 3.5 (wrap up)`。而 tdd 模板的 Phase 3 是 `3.1 Spec update / 3.2 Commit changes / 3.3 Wrap-up`。于是启用 tdd 时：

- `3.3` 指向的是 **Wrap-up**，不是 spec update
- `3.4` / `3.5` **根本不存在**（`Workflow.Step()` 是逐字等值匹配，返回空串，
  且 `context.go:177-181` 不判空 → **静默成功、退出码 0、stdout 空**）

结果：spec update 与 commit 两个 `[required]` 步骤被静默跳过，**没有任何报错**。

**D1 是 req:consistency#breadcrumb-routing 的范围缺口**：tdd 有自己的一整套面包屑块，req:consistency#breadcrumb-routing 只改了 native
（`scaffold.go` 的 `DefaultWorkflowMD()` 与安装副本），tdd
（`workflowtemplates.go` 的 `tddWorkflowMD()`）的块仍是旧形式——无 skill 名、
无 step id，且仍写着「Update any spec this change made stale」，
即 req:consistency#breadcrumb-routing R4 修掉的「块在教一件正文禁止的事」那个缺陷。**两份模板内容重复，
改一处忘另一处。**

**编号空洞**：native 的 Phase 3 从 `3.2` 开始，没有 `3.1`。
`git log -S "#### 3.1"` 无输出——它从首版就是这样。成因可推断：tdd 的
`3.1/3.2/3.3` 是原始编号，native 在其 Phase 3 插入了一个「Debug retrospective」
却没重排，把后面整体推到 3.2–3.5，留下 3.1 的空洞。

**两处失实描述**（D8/D9）——**初稿这两条的前提是错的，实施时按代码纠正**：

- D8：`workflow.md` 的 step 1.0 声称「建任务即激活，面包屑切到 planning」。
  N1 的实测（建完 breadcrumb 仍是 `no_task`）**不能推出「不绑」**：`CreateTask`
  确实调用 `SetActiveTask`，但条件是 `!NoStart && ContextKey != ""`
  （`store.go:650`）。裸 shell 里没有会话身份，条件不成立，于是静默降级。
  真缺陷是**措辞把条件说没了**——「建任务即激活」读起来是无条件的。
  应如实写明绑定是**尽力而为**，且 `--no-start` 与无会话身份两条都会跳过。
- D9：初稿称「req:task-lifecycle#terminal-state-done-merge 之后 archive 不再翻状态」。**这与实现相反**：`ArchiveTask`
  仍然写 `status=completed`（`store.go:951`），req:task-lifecycle#terminal-state-done-merge 改的是 **`completedAt` 仅在
  缺失时才写**，不是状态不翻。真缺陷是 workflow.md 的描述漏了 `canceled` 例外
  （`canceled` 归档**保持原状态**）与「日期不覆盖」这一条。

> **教训**：两条「失实描述」都是从父任务的二手观察推出来的，核实一手代码后**两条
> 前提都错**。写「某处描述与实现不符」之前必须先读实现——否则会把错误描述按原样
> 再抄一遍，且因为措辞更讲究而更难被察觉。

其余（`start.md` 的一处死链与一处半死引用、三个终态缺路由分支、
「激活前先问用户确认」只活在 `continue.md` 而不在真值层）见 req:consistency#workflow-surface-contract。

### 裁决记录 {#workflow-surface-decision}

| # | 决策点 | 选定 | 否决项与代价 |
|---|---|---|---|
| 1 | 编号空洞往哪补 | **给 native 补 `3.1`**，重编为 `3.1–3.4` | 让 tdd 迁就 native：tdd 没有 Debug retrospective，凑数等于造假 |
| 2 | 跨模板怎么路由 | **`continue.md` 去掉硬编码编号，改按步骤职责描述** | 让每个模板各带一份 `continue.md`：命令不再是共享资产，三份副本必然各自漂移（D1 就是这么来的） |
| 3 | 编号由谁提供 | **各模板自己的面包屑**（per-template，可以不同） | 统一编号：两个模板的步骤**数量**本就不同（tdd 把 Phase 2 压成 TDD 循环 `2.1–2.4`，native 是 `2.1–2.3`），强行对齐要造假 |
| 4 | `PhaseIndex()` 要不要输出 step 列表 | **不改**，改掉 `start.md` 的措辞 | 改渲染：它的消费者只有 `start.md` 一处，为一句措辞扩大每轮注入体积不划算 |

### 契约 {#workflow-surface-contract}

**R1 tdd 模板的块对齐 req:consistency#breadcrumb-routing 标准**

tdd 的 **6** 个块（`no_task` / `delegated` / `planning` / `in_progress` / `completed` /
`canceled`；`completed` 内含 `Step 3.1/3.2/3.3`）补上与 native 同等的 skill 名 / step id /
`task finish` 入口 / 判断规则，编号用 **tdd 自己的**（`3.1` spec update / `3.2` commit / `3.3` wrap-up）。
tdd 的 `delegated` 块同样豁免（req:consistency#breadcrumb-routing 判据 5）。三处副本的权威块数见
req:backend/workflow-templates#workflow-block-counts。

**R2 native Phase 3 重编号为 `3.1–3.4`**

`3.1 Debug retrospective` / `3.2 Spec update` / `3.3 Commit changes` /
`3.4 Wrap-up`。连带更新 req:consistency#breadcrumb-routing R2 写进面包屑的编号（`3.3/3.4/3.5` → `3.2/3.3/3.4`）
与任何引用了旧编号的正文。

**R3 `continue.md` 不再硬编码 step 编号**

改为按步骤职责指路（「spec update 那步」/「commit 那步」/「归档那步」）。
编号由当前模板的面包屑提供——这是 per-template / shared 的正确分工。

**R4 `start.md` 两处引用**

- `:93` 的 anti-rationalization 死链：改指真实存在的 `## Phase Index`。
  它是整张 skill 路由表的**页脚**，一处死链污染 5/5 skill 的可信度。
- `:34` 声称 `--mode phase` 给「step list」，而 PhaseIndex 输出段内 `####` 数为 0：
  改掉措辞（见判据 4）。

**R5 补 `done` / `canceled` 路由分支**

三个合法 status 中这两个此前无分支，落零信息兜底。`done` 已由 req:task-lifecycle#terminal-state-done-merge 并入
`completed`，路由上两者同归。

**R6 确认门槛进真值层**

「激活任务前先问用户确认」写进 `workflow.md` step 1.4 正文；
`continue.md` 改为引用而非独持。此前只读 breadcrumb + workflow.md 的 AI
永远学不到这条。

**R7 两处失实描述**（按 req:consistency#workflow-surface-background 纠正后的事实）

- step 1.0 如实写明：绑定是**尽力而为**——`task create` 在有会话身份且未传
  `--no-start` 时调 `SetActiveTask` 把面包屑切到 planning；裸 shell 里没有会话
  身份，条件不成立则**静默降级**（任务照样建出来，稍后用 `task start` 补）。
  可靠入口始终是 step 1.4。
- Phase 3 归档描述如实写明：archive **仍把非 `canceled` 的任务翻成 `completed`**
  （req:task-lifecycle#cancel-decision-record 判据未随 req:task-lifecycle#terminal-state-done-merge 变），`canceled` 归档**保持原状态**；`completedAt` **仅在
  缺失时**补当天，已有值不覆盖（req:task-lifecycle#terminal-state-done-merge）；随后清全部会话指针并移目录。

**R8 双份同步**

`scaffold.go` 的 `DefaultWorkflowMD()` 与 `.specrune/workflow.md` 块正文逐字一致。
tdd 模板是第三份内容，但它是**另一个模板**而非同一模板的副本——只要求它自身
满足 req:consistency#breadcrumb-routing 标准，不要求与 native 逐字相同。

### 已知边界 {#workflow-surface-known-limits}

**「改了模板就要记得改另一处」这个风险没有被机制消除。** R1 之所以能补上，
是因为 req:consistency#breadcrumb-routing 收尾时逐条核对了流程表面；但没有任何守护会主动提醒
「你改了 native，tdd 还没跟」。能加的只有**事后**断言（两份模板的块都满足
req:consistency#breadcrumb-routing 标准），它能在测试阶段暴露不一致，不能在提交前拦截。真正的根治需要
把块内容抽成共享数据源，那是独立的重构。

**`continue.md` 改成按职责描述后，模型仍需自己找到编号。** 正常情况下同状态
的面包屑就带着编号；但若 breadcrumb 与 continue 同时出现且状态不同步
（例如模型刚 `task finish`、面包屑已是 `completed`，而用户问的是上一个任务），
编号可能对不上。这是「共享命令 + per-template 编号」分工的固有代价，
接受。

### 非目标 {#workflow-surface-non-goals}

- 不改 `PhaseIndex()` 的输出结构（判据 4）。
- 不改 `BuildBreadcrumb` / `DeriveWorkflowStatus`——req:task-lifecycle#terminal-state-done-merge 已钉住可达性。
- 不动 `{task}` 占位符——req:injection-runtime#shell-ticket-incidental-findings 已有案底，按其原计划单独走。
- 不把两份模板的块内容抽成共享数据源（req:consistency#workflow-surface-known-limits 已说明是独立重构）。
- 不删 `done` 状态的路由支持：req:task-lifecycle#terminal-state-done-merge 只把它从**写入口**删除，读侧仍认。

### 守护机制 {#workflow-surface-guard}

- **双向断言**：req:consistency#breadcrumb-routing 的 `breadcrumb_content_test.go` 只测 native。本节必须把
  同样的断言**施加于 tdd**——只测一份正是 D1 漏掉的成因。测试要按模板参数化，
  而不是复制两份断言（`workflow_consistency_test.go` 遍历 `WorkflowTemplates()`）。
- **共享命令不含粗体 step 绑定** `→ step **N.N**`（跨模板路由的回归护栏）。
  断言**刻意收窄到绑定式**，不写成「全文不含 `\b[123]\.[1-5]\b`」：`continue.md`
  的说明段必须举例 native 与 tdd 的编号差异（native `3.1–3.4` / tdd `3.1–3.3`），
  否则读者无从理解这个反直觉的设计，反而会去「补上」编号。回归的形态是绑定，
  不是说明文字。
- 说明段必须指出编号的**实际来源**（per-turn breadcrumb）与两份模板的具体差异，
  否则「这里不写编号」会被读成疏漏。
- 两份模板 Phase 3 编号均**连续无洞**。
- **每条面包屑里的 `Step N.M` 引用必须在本模板正文中存在对应标题**。编号由
  各模板自己的块提供，改号时改一处漏一处会让块指向别的步骤——与 D3 同类，
  只是从共享命令搬进了模板内部。
- `scaffold.go` 与 `.specrune/workflow.md` 块正文逐字一致（沿用 req:consistency#breadcrumb-routing 的断言）。
- `start.md` 不再出现 `anti-rationalization`，也不再声称 `--mode phase` 给
  「step list」。
- `done` / `canceled` 在 `start.md` 与 `continue.md` 均有路由分支，且都提到
  `completed`（`done` 已并入它）。
- 「先问用户确认」出现在**两份模板**的激活步正文（native 1.4 / tdd 1.3）与安装副本。
- 模板不含「建任务必然绑定会话」的说法，且写明无会话身份时静默降级；
  归档描述带 `canceled` 例外。
  > 比对前**剥掉反引号**再断言：native 正文用行内代码的 `canceled`，而 tdd 模板是
  > Go 原始字符串、一个反引号都不能有。断言写死反引号等于逼 tdd 违反字符串约束
  > ——**断言不能反过来给实现设障**。