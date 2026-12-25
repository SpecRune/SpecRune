# 一致性校验

## 规格引用校验（specs --check） {#spec-ref-check}

### 目标 {#check-goal}

规格文件大量引用仓库内实体（决策笔记、源码路径、本规格的 `req:` 锚点）。引用一旦悬空，
规格就从「权威」退化为「误导」。本机制提供机械化的引用存在性校验，作为 CI 闸门。

验证：go test ./internal/specrune ./internal/cli（规格引用校验闸门用例）。

### 命令面 {#check-command-surface}

`specrune specs --check [--package PKG] [--verbose] [--json]` / `specrune specs --fix [--package PKG]`

- `specrune specs --impact [--since REV] [--files a,b] [--json]` 是只读报告面：把变更文件与活规格里的路径引用匹配，列出受影响规格块（路径、行、标题/锚点、token）及未被任何活规格引用的变更文件。它只作警告/影响提示，不修改文件、不改变退出码；默认以 HEAD 为基准并包含未跟踪文件。
- `specrune specs --verify [--strict] [--json]` 是只读验证关联报告：对每个带锚点的契约块检查是否存在 `assert` 围栏或「验证：/验证方式：/Verified by:」指针，列出缺失块。默认只报告、退出码 0；`--strict` 或 `spec_check.strict: true` 时缺失验证退 1。
- **进程内实现**：检查无状态、纯只读、面向 CI，直接调进程内实现，无跨进程方法面（req:architecture#daemon-rpc-retired 已标废弃）。
- 退出码：**警告级**（`IsExampleRef` 认的桶——归类为文档示例、退役块预算、裸行号引用，
  且无其他问题）= 0；其余一律**真错误** = 1；用法错误 = 2（既有约定）。
  **本节不列 kind 名单**：分档的唯一判据是 `core/internal/specrune/speccheck.go` 的
  `IsExampleRef`，名单抄一次就会漏一个新加的类型（`anchor-duplicate` 曾因此不在退出码
  清单里）。「分类」而不是「隐藏」——默认只报计数，`--verbose` 逐条输出，`--json`
  始终包含全部条目（req:consistency#example-classification-exit-code）。
- `--json`：单行 JSON `{"problems": [...]}`，每项含
  `specPath / line / kind / ref / message`；无问题时 `problems` 为空数组。
  来自 markdown 链接检查的条目另带可选 `prose: true` 标记——这类 Ref 的
  解析基准是链接所在文件目录，`--fix` 据此跳过（见下）。
- `--fix` 是检查的**修复侧**（`specrune/specfix.go` 的 `RunSpecFix`），只修机械可判的三类：
  index-ref（清单行移除）、path-ref（git 改名记录可判定前身时改写为新路径）、
  index-orphan（孤儿收录）。悬空锚点判不出正确目标、assertion 判假是代码错了、
  line-anchor / path-example / retired-budget 是警告级——全部只报告不修。
  **散文 markdown 链接的 path-ref 同样只报告不修**：链接按所在文件目录解析，
  而自愈器的改名前身查找与行定位都按仓库根解释——基准错位会改错行、报「已修」
  而复检仍红；报告逐条标「散文链接需手工修」。
- **自愈受 git 时序判据约束**：spec 最后改动**晚于**目标才修（spec 有机会跟上却没跟上）；
  目标更晚一律报「疑似代码 bug」不改，附两侧 commit 与时间——把 bug 写成规格比腐化更糟。
  **孤儿收录是例外**：索引漏收是索引过期，与文件新旧无关，因此无条件收录、不查证据。
- **移除清单行不丢内容**：`index-ref` 只在**该行除目标外没有其它 markdown 链接、也不含行内
  代码**时删整行，否则降级为「未修」（req:consistency#index-orphan）。
- **收敛**：连跑两次 `--fix` 第二次必须零改动，否则每轮 CI 都产 commit 且复检不可信。
  守护 `TestSpecFixConvergesOnOrphanWithSpaceInName`。
- **自愈不触碰 `assert` 围栏**：断言是人声明的意图，改它等于让「代码与 spec 一起改错」
  合法化（req:spec-assertion#spec-assertion）——这是挡两边一起错的唯一机制。
- 自愈默认产生独立 commit（`chore(spec): 自愈 N 处腐化`，只 add 本次改动的 spec 文件）；
  `spec_check.auto_commit: false` 关闭供 CI（只报告不提交）。非 git 仓库降级为只报告。
  修复后剩余真错误 > 0 退 1，干净退 0——CI 可 `--fix` 后直接续闸门。

验证：go test ./internal/cli ./internal/specrune（`TestSpecFixConvergesOnOrphanWithSpaceInName` 与命令面断言）。

### 检查范围（按类） {#check-scope-classes}

> 下表只列**有自有语义**的类型；`assertion` 见 req:spec-assertion#spec-assertion，
> `line-anchor` 见 req:spec-assertion#spec-assertion-noline。不在这里再列一份总表——
> 表名曾经写死一个类数，加一类就成了错数。

| 类型 | 来源 | 判定 |
|---|---|---|
| `index-ref` | index.md 表行内的 `.md` 链接（结构判据，标题文字不参与；req:consistency#index-orphan） | 目标文件必须存在；指向子目录与上层的链接同样检查 |
| `path-ref` | 正文反引号 token 与行内 markdown 链接中形如仓库路径者 | 反引号 token 按「规格所在目录 → 仓库根 → `core/` → `core/internal/` → `.specrune/`」顺序解析，全部未命中**且不满足 req:consistency#example-classification-exit-code 分类判据**才记悬空；任务标准工件名（`prd.md`、`design.md`、`implement.md`、`implement.jsonl`、`check.jsonl`、`task.json`）按「任意任务中存在」解析，**活跃与归档都算**（归档在 `tasks/archive/<YYYY-MM>/<任务>/`）。markdown 链接另有口径：**跳过围栏代码块与行内反引号段内的链接**（示例不是活引用）、跳过外链与绝对路径、目标**先剥 `?query` 再剥 `#fragment`**、剥完为空则跳过、**先按链接所在文件目录解析，未命中才回退上述基准链**；覆盖面为散文文件全查、非散文文件（含子目录 index）只查含 `..` 的相对链接（不含 `..` 的目标已被 token 检查覆盖）。**已知限制**：缩进 4 空格的缩进代码块不在跳过范围，其中的链接会被报；目标若在 spec 树之外（如技能名 `start.md` 指 `.agents/skills/` 下的文件）仍报——散文里的裸文件名链接请写清相对路径。token 的形态过滤（域名、协议片段、CSS 属性、diff 前缀等）在 `core/internal/specrune/speccheck.go`，判据「宁漏报不误报」，本文件不复述 |
| `path-example` | 同上，但**解析不出是应该的**（占位模式、机器本地路径、Go 包路径、行号锚点、运行期产物目录） | 分类判据见 req:consistency#example-classification-exit-code；默认只报计数，`--verbose` 逐条输出（`--json` 始终包含），**不计入退出码** |
| `anchor-ref` | 规范正文里的显式标记 `req:<file>#<slug>`；历史写法 `req:<layer>/<file>#<slug>`；只指文件的 `req:<file>` 同属本类 | 不带层前缀的命中 `spec/<file>.md`（散文在根目录）；带层前缀的先找 `spec/<layer>/<file>.md`，再找同层 `<stem>-*.md`，最后回退 `spec/<file>.md`。无锚点者没有块可指，退化为**文件存在性**判定（同一张候选表，`..` 同样拒绝）；`<` `>` 占位形态不校验。标记必须单行完整书写：行尾截断的 `req:<file>#`（`#` 后只剩空白或闭合定界符）报本类，不按无锚点文件引用静默放过 |
| `index-orphan` | 某层 `index.md` 的**表行**（围栏外连续的 `|` 行里指向同层 `.md` 的链接；结构判据，标题层级与文字都不参与）未收录的**本层直接子 `.md`** | 文件存在但该层任何表行都没链接到它（孤儿）；收录取**全部表行链接的并集**，不区分清单表与导航表；只判直接子文件、且整份 index 无任何表行链接同层 `.md` 时跳过（req:consistency#index-orphan） |
| `anchor-duplicate` | 同一文件里同一 `{#slug}` 在**标题行**上被声明两次以上 | 真错误；报第二次及以后的位置，`message` 给首次声明行号（req:consistency#anchor-duplicate） |
| `retired-budget` | 单文件退役块行数占非空行比例 ≥ 10% | **警告级，不计退出码**；判据只认「标题含关键词」与「`> 已被` / `> 墓碑` 开头的行」，不认「行内包含」（req:spec-health#retired-budget） |

扫描面是 `.specrune/spec/**/*.md`。Go 源码注释里的 `req:` 标记**不属于产品扫描面**——SpecRune 作为通用工具不假设下游使用 Go，也不假设注释里写 `req:`；本仓库自己的 Go 注释校验由 `TestSpecCheckGateRepoGoCommentsAreGreen` 等测试守护。`.specrune/tasks/**`、`.specrune/sessions/**`、`.specrune/.state/**`、`.git/**` 是**显式排除**的历史/运行期树（R8 历史冻结）。

行为权威层（今 `spec/` 根散文）的反引号 token 不查 path-ref，只查 index-ref 与 anchor-ref：
这些 token 多为描述性引用与 req:consistency#example-classification-exit-code 的反例；markdown
链接照查（口径见上表 path-ref 行的散文分支），但**不进自动修复**（见 `--fix` 条目）。

**裁决（2026-10-10 实测，req:consistency#ref-coverage-rulings 裁决 2）**：临时打开该层的 `path-ref` 校验，当前干净仓立即退 1、报出约 150 条，逐类核对**真错误 0 条**——退役/历史路径（旧根家族、`internal/console`、`web/`、`daemon/*.go`）、以**其它基准**书写的裸文件名（`start.md`、`continue.md`）、外部标识（`@scoped/pkg`、`/api/...` 路由）与「上游曾是什么」的事实陈述。整体豁免**正确且必须**；**不**引入分类规则：这些 token 形态完全合法、只是不属于仓库路径引用，给不出既窄又能证伪的判据，放宽只会把真悬空一起放过。

**子节编号的锚点精度只到节（req:consistency#ref-coverage-rulings 裁决 3）**：`§4.3-1` / `§6.1-1` 这类是契约块内的**编号列表项**，不是标题，没有独立锚点。**不**提升为标题——那要重排整篇并重写全部引用面，收益与代价不成比例；`req:` 契约的粒度本来就到「契约块」，列表项是块内枚举。

path-ref 的 token 过滤规则**宁漏报不误报**：排除 URL、**首段是域名且其后必有 `/`**者
（`golang.org/x/sys`、`github.com/klauspost/compress` 是模块路径）、锚点、含空格/通配符/`..`/`|` 者；
**含 `:` 且冒号后不是行号锚**（`^\d+([/-]\d+)*$`）者——CSS 的 `position:absolute/z-index`
类文本不是路径；**以 `+` 开头者**——diff 装饰前缀（`-` 开头既有）；
不带 `/` 的裸文件名只认文档与配置后缀（`.md`/`.yaml`/`.yml`/`.json`/`.jsonl`），带 `/` 的才检查
全部已知后缀。同一目标已被 index-ref 报告过时不重复报——markdown 链接检查同守此约。

域名判据**要求后面有斜杠**，这条是承重的：写成「首段是域名即可」会把 `prd.md` /
`index.md` / `config.yaml` / `task.json` 全部当裸域名跳过（`prd` 匹配首段、`md` 匹配
两字母以上字母、行尾匹配结尾），于是上面「裸文件名只认文档与配置后缀」那道门对**任何正常
裸文件名都不可达**，一个真实不存在的裸文件名也不会被报出来。放行裸文件名不会把裸域名变成
误报——`golang.org` / `example.com` 的真后缀（`.org` / `.com`）不在文档后缀表内，仍由
那道门滤掉。

frontmatter `globs` 不校验：无权威文件清单可对，req:injection-chain#spec-layering-and-injection 维持人工清单决策。

验证：go test ./internal/specrune（检查范围分类与豁免断言）。

### 围栏判定只有一份实现 {#fence-state-single-source}

`core/internal/specrune/speccheck.go` 的 `fenceState` / `fencedLines` 是围栏代码块的**唯一**状态机，链接扫描、`fileHasAnchor`、`checkDuplicateAnchors`、`checkLineAnchors`、`retiredBlockLines` 五处共用。重审前的实现是每个消费者各写一份「行首是三个反引号或三个波浪线就翻转」的布尔——带信息串的开栏、短于开栏的标记、`~~~` 围栏里的反引号行、缩进 4 格的缩进代码块，四类同根 bug 随五份复制各留一份（缩进代码块现在不再被当围栏，但其中的链接仍不跳过，见上表已知限制）。

两条调用约束：

- **先判围栏，再加工行内容**：围栏行整行跳过，围栏外的行才做反引号剥离等处理。反过来先剥反引号会把围栏行自己剥坏——行内 `` `x` `` 被剥成两个空反引号后，行首不再是围栏标记。
- **新增围栏感知检查必须复用 `fencedLines`**，回调拿到的是 1 基行号；不要另写状态机，两份实现必然在边界形态上分叉。

守护：`TestFenceContentCloseFormDoesNotClose`、`TestFenceShorterMarkerIsContent`、`TestTildeFenceSwallowsBacktickLines`、`TestFenceLinesSurviveBacktickStripping`、`TestIndentedFenceIsCodeBlock`、`TestFencedReqMarkerNotReported`、`TestFileHasAnchorSharesFenceState`（`core/internal/specrune/speccheck_test.go`）。

验证：go test ./internal/specrune（`TestFenceContentCloseFormDoesNotClose`、`TestTildeFenceSwallowsBacktickLines`、`TestFenceLinesSurviveBacktickStripping` 等围栏状态机用例）。

### 孤儿检测（`index-orphan`） {#index-orphan}

某层有 `index.md` 且它**至少有一张表行链接了同层 `.md`** 时，该目录下**直接子 `.md`**（不含
`index.md`）必须**至少被任一表行链接一次**，否则报 `index-orphan`（真错误）——报的是「文件
存在但从 index 走不到」。

**表 = 围栏外连续以 `|` 开头的行**（非 `|` 行结束当前表）；表行**任意位置**指向**与本 `index.md`
同目录**的 `.md` 即收录，标题文字与层级不参与判定。判据只有一份实现（`core/internal/specrune/spec.go`
的 `eachIndexTable` / `indexListRows`），`parseIndexRefs`、`parseIndexList`、`indexAppendAnchor`、
`findIndexRowToRemove` 共用，否则「查得出、修不动」；围栏内伪表格由唯一围栏状态机剔除
（req:consistency#fence-state-single-source）。缩进 4 空格的代码块不在围栏口径内，其中示例表格按
现状被当表。

**收录 = 全部表行 `listed` 的并集，不区分「清单表」与「导航表」**：`## 何时读` 那类导航表与
文件清单表一起算——检查回答的是**可达性**（读者能否从 index 找到该文件），不是作者把哪张表
当权威。**代价**：只在导航表出现的文件不会被催进清单表；但比按「哪张表权威」分类便宜得多。

抽取口径两份别合并：`parseIndexRefs` 取表内**全部仓库内 `.md`**（含子目录与上层）；
`parseIndexList` 只认同目录目标。两条承重墙：**只判直接子文件**（递归会把子目录文件全误报）；
**有表行链接才判**（空集 = 整份 index 无任何表行链接同层 `.md` 即跳过；纯散文 index 合法，
空集只可能是真没有）。

追加落点（`specs --fix`）：候选表 = 有数据行且至少一行链接同层 `.md`，或只有表头 + 分隔行的
空表壳。**候选恰好一张**才落它的末条数据行（空表壳取分隔行）；零张或多张都报未修、列出候选头行
与原文——`--fix` 是便利不是权威。不猜「哪张是清单表」：本仓 `## 何时读` 导航表 7 条同层链接排在
22 条文件清单之后，按位置/条数/标题猜都会把新行插进两列的表。

**移除行不丢内容**：`--fix` 修 `index-ref` 只在**该行除这条断链外没有任何别的链接、且不含行内
代码**时删整行；否则标「未修」——删整行会连活引用、说明或写法示例一起丢，而自愈默认 commit。
链接枚举与抽取侧同一份（`lineLinkTargets`）：行内反引号里的示例不算引用，含它的行却不自动删。

验证：go test ./internal/specrune（index-orphan 收录与移除行断言）。

**历史教训**：判「哪张表才是清单表」换过三种（标题词表 → 任意 `|` 行 → `## ` 切段），每种都在
另一方向静默失效一次；结论是删掉问题，按可达性取并集。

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

验证：go test ./internal/specrune（`anchor-duplicate` 判定断言）。

### 引用校验覆盖面裁决 {#ref-coverage-rulings}

PR #17 重构**自己留下的**五项覆盖面缺口，逐项裁决（做 / 不做 / 后续）。**不做**的也在此
记明原因，不留暗箱：

| # | 缺口 | 裁决 | 说明 |
|---|---|---|---|
| 1 | Go 注释只扫整行 `//` | **已退役** | Go 注释扫描整体移出产品 `specs --check`（通用工具不假设下游是 Go 项目）；本仓库由测试守护，见 req:consistency#check-scope-classes 扫描面 |
| 2 | `requirements/` 层豁免 `path-ref` | **不做（保持豁免）** | 实测打开后报约 150 条、真错误 0 条；见 req:consistency#check-scope-classes 的裁决段 |
| 3 | 子节内编号无独立锚点 | **不做** | 编号列表项不提升为标题，精度只到节（req:consistency#check-scope-classes） |
| 4 | Go 侧「文档限定」的裸 `§N` | **本仓库书写约定** | 注释里明确命名某份规范的裸 `§N` 收敛为 `req:<layer>/<file>#<slug>`；仅由本仓库测试守护，不进产品 `specs --check` 扫描面；spec 正文一侧与任务工件 / research 引用不动 |

验证：go test ./internal/specrune（覆盖面裁决与扫描面断言）。

### 非目标 {#check-non-goals}

- 不校验引用的**内容**正确性（路径存在 ≠ 语义未过时）；
- 不修复悬空引用，只暴露；
- 不检查网络引用。

验证：人工审阅（边界声明，不可机械判定）。

### 示例的分类与退出码 {#example-classification-exit-code}

`path-ref` 的 token 抽取对**形态**过滤，文档里的举例于是被一并当成断言来校验：占位模式
（`archive/<YYYY-MM>/`）、Go 包路径（`os/exec`）、机器本地路径（`~/.local/share/opencode`）、
协议片段（`</workflow-state>`）。这些解析不出是**应该**的——按已测比例，悬空清单里约 57% 是
这类误报，而「恒红的测试会训练所有人忽略它」。

**决定：分两类。** 满足判据的 token 归为 `path-example`：**默认只报计数**，`--verbose` 逐条
输出，`--json` 始终包含，**不计入退出码**——退出码只由真错误决定。五条判据（占位标记 /
`~/` 与变量前缀 / 标准库包路径 / 行号锚点 / 被目录型 gitignore 圈住的运行期产物目录）都在
`core/internal/specrune/speccheck.go` 的 `pathExampleReason`，**判据刻意窄**：是「结构上不可能
是仓库内真实引用」，不是「含 `<` 就放过」；反例（`archive/2099-99/`、`core/internal/specrune/ghost.go`
这类形似真引用的）由测试反向钉住，规则一放宽门禁就失去唯一价值。

**已知并接受的代价**：退出码转绿后，「靠 spec check 发现文档里写错的示例路径名」这条能力消
失，只能靠人读输出。因此示例**必须仍然可审计**：默认给「文档示例 N 条（--verbose 逐条查看）」
计数，`--json` 的 `problems` 始终包含它们。

#### 判据⑤：运行期产物目录

判据⑤已拆到 req:runtime-artifact-example#runtime-artifact-example-rule——本文件触达注入预算上限后的**纯搬运**，判据与语义一字未改。

**第六类 `assertion`**（判定规格**对代码的声称**，不判引用存在性）同样因本文件触达注入
预算上限而拆到 req:spec-assertion#spec-assertion——本文件保留它在退出码分类里的位置
（真错误，非 `path-example`）。

验证：go test ./internal/specrune（`IsExampleRef` 分档与退出码断言）。

---

## 面包屑路由层 {#breadcrumb-routing}

> 本节已拆到 req:breadcrumb-routing#breadcrumb-routing——本文件触达注入预算上限后的**纯搬运**，
> 判据与语义一字未改。块级契约、守护机制与非目标见该文件。
>
> 指路段保留同名锚点，是因为代码注释与文档里有引用仍写 `req:consistency#breadcrumb-routing`；
> 锚点重复检测只扫**带 `{#slug}` 声明**的标题，指路段不带声明，故不会触发。

验证：go test ./internal/specrune（面包屑路由契约断言，见 req:breadcrumb-routing#breadcrumb-routing）。
