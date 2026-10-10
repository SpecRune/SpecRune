# 设计：规范闸门加固（引用校验覆盖面 + 孤儿检测）

## 背景

本任务合并两个 tracking 主题，落在同一个闸门 `core/internal/trellis/speccheck.go`
与同一份 `requirements/consistency.md`：

1. PR #17 引用体系重构**自己留下的** 5 项覆盖面缺口；
2. llmwiki 的 Lint 思路：一条机械孤儿检测进 CI（`index-orphan`），一套按需语义体检
   做成 skill（不进 CI）。

现状（2026-10-10 实测）：`specrune specs --check` 干净仓退出 0，输出 79 条
`path-example`、0 真错误；四类检查全是「引用存在性」，孤儿与语义层无机制。

## 决策

### 决策一：Go 注释扫描从「整行 `//`」扩到「块注释 + 行尾注释」（做）

**现状**：`checkGoSourceAnchors` 逐行调 `goCommentLine`，后者只认 `strings.HasPrefix(trim, "//")`。
块注释 `/* … */` 与行尾注释 `x := 1 // …` 里的 `req:` 抓不到。

**做法**：改用标准库 `go/scanner`（`scanner.ScanComments`）抽取一个 `.go` 文件里的**全部注释**，
再在注释正文里匹配 `req:`。理由：

- 扫描器天然**跳过字符串 / 字符 / 原始字符串字面量**——这正是必须保持的判据
  「字符串字面量里的 `req:` 是夹具数据，不是活引用」。逐行切 `//` 做不到这一点
  （会把 `http://` 当注释，也无法区分注释与字符串）。
- 覆盖三种注释形态：整行 `//`、行尾 `//`、`/* … */`（含多行块）。
- 多行块注释里命中的行号按注释内换行数换算，仍精确到行。

**负例优先**：新增用例先钉住「字符串字面量里的悬空 `req:` 不得报红」（含普通字符串与
原始字符串），再钉「块注释 / 行尾注释里的悬空 `req:` 必须报红」。后端测试消息、
帮助文本 raw string 里大量出现 `req:`（夹具数据），是这条反向验证的真实来源。

### 决策二：`requirements/` 层继续豁免 `path-ref`（不做，明示写进规范）

**实测**：把 `proseLayer` 短路去掉（临时探针），对当前干净仓 `specs --check` 立即退 1、
报出约 150 条 `path-ref`。逐类看，**没有一条是应该被修的悬空引用**：

- 退役/历史路径（`.trellis/` 家族、`internal/console`、`web/`、`daemon/*.go`）；
- 以**其它基准**书写的裸文件名（`start.md` / `continue.md` / `decisions/` /
  `error-handling.md`，实际落在 `assets/commands/` 或同层姊妹文件）；
- 外部标识（`@scoped/package`、`golang.org/x/...` 之外的模块路径片段、`/api/...` 路由）；
- 面向「上游曾是什么」的事实陈述。

权威层是**散文**，反引号 token 多为描述性引用；对形态套路径存在性判据，约 150 条里
真错误 0 条。整体豁免是**正确的**，且与旧单体规格文档时代「该内容本就不在扫描面内」
一致。

**裁决**：保持豁免；把它从「一句解释」升格为**有实测规模的裁决**写进
`requirements/consistency.md`（引本设计）。**不**引入 `path-example` 式分类：分类的前提是
「解析不出是应该的，并能给出结构判据」，而这里绝大多数 token 形态完全合法、只是**不属于
仓库路径引用**——给不出既窄又能证伪的判据，放宽只会把真悬空一起放过。

### 决策三：不把子节内编号提升为标题（不做，明示写进规范）

`§4.3-1` / `§6.1-1` 这类是**编号列表项**，不是标题，锚点精度只到所辖节。**不做**
提升，理由：

- 把列表项改成标题要重排整篇、影响全部既有锚点与引用面，收益（一个更细的锚）与代价
  （一次全文件重排 + 引用重写）严重不成比例；
- `req:` 契约的粒度本来就到「契约块」，列表项是块内的**枚举**，不是独立契约。

**裁决**：把「精度只到节」写进 `requirements/consistency.md`（`check-scope-classes` 的
限定说明），作为已知并接受的边界。

### 决策四：把「文档限定」的裸 `§N` 收敛为 `req:backend/...`（做，限定 Go 侧明确命名文档者）

backend 规范的顶层节已是 `## N. 标题 {#slug}` 形态，`§N` 与 `{#slug}` 一一对应。

**范围**：只改 **Go 注释**里**明确命名了某份 backend 规范文档**的裸 `§N`：
`cli-command-surface.md §13`、`ui-guidelines §3`、`ui-guidelines.md §6`、
`disk-format.md §5`、以及缩写 `cli.go §5/§6`（按内容映射到 cli-command-surface 的
对应节锚）。收敛后它们进入闸门，`§N` 漂移被机械拦住。

**不做的部分（明示写进规范）**：

- `design.md §N`、`research/NN §N`、`任务 design §N`、`需求规格 §N`——指向**任务工件 /
  历史文档 / 已删单体文档**，无稳定锚点；
- spec 正文里 `doc.md §N`（backend/index.md、sessions-memory.md 等处）——属**另一侧**，
  本任务的 prd 把缺口限定为「Go 侧」；不在本次范围，留档。

缩写映射（按节内容核对，非按旧编号照抄——旧编号本身已漂移）：

| 原引用 | 节内容 | 新锚 |
|---|---|---|
| `cli.go §5 判定 7` | `silentExit` 语义（退出码判定 7） | `req:backend/cli-command-surface#exit-code-table` |
| `cli.go §6`（parseArgs 位置语义 / boolFlag / 未知 flag） | `parseArgs` 判定表 | `req:backend/cli-command-surface#parse-args` |
| `cli-command-surface.md §13` | `--package` 传参对称 | `req:backend/cli-command-surface#package-symmetry` |
| `cli-command-surface.md §3` / `spec §3` | 退出码映射全表 | `req:backend/cli-command-surface#exit-code-table` |
| `spec §11` | Wrong vs Correct | `req:backend/cli-command-surface#usage-error-reporting` |
| `ui-guidelines §3` | 降级矩阵 | `req:backend/ui-guidelines#degradation-matrix` |
| `ui-guidelines.md §6` | 必测项与断言点 | `req:backend/ui-guidelines#test-assertions` |
| `disk-format.md §5` | 快照 | `req:backend/disk-format#snapshot` |

### 决策五：接受「权威层参与层推断」现状，补规范与测试（显式决策）
`inferLayer` 只按 `.specrune/spec/<layer>/` 前缀计数，`requirements/` 自 2026-10-10 起就在
规范树内，于是与 `backend/` **一视同仁**参与计数（`decisionrecord.go:74-76` 已如此注释）。

**裁决**：接受现状。给 `requirements/` 加「不参与层推断」是**多一条特例**；层归属由
清单里实际读了哪些层文件决定，不由层名决定（决策记录现已提升到根级 `spec/decisions/`
分区，本就不属于任何层）。做法：把这条定义性后果补进
`backend/decision-writeback.md` §5 契约表，并加一条 `inferLayer` 表驱动用例钉住
「清单指向 requirements 文件 → layer=requirements」，使它成为被测试的**显式**行为而非偶然。

### 决策六：`consistency.md` 触顶 → 判据⑤ 纯搬运到独立文件（做）

加入本任务内容后 `consistency.md` 达 35834 B，超过注入预算上限 32768 B
（`TestSpecCheckGateSpecFilesFitMaxFileBytes`）；根因是该文件原已 31960 B、几乎顶格，只剩约 800 B 余量。

处置：把**无任何外部 `req:` 引用**的「判据⑤：运行期产物目录」子节（2433 B）**逐字搬运**到新文件
`requirements/runtime-artifact-example.md`（锚点 `{#runtime-artifact-example-rule}` 不变），
`consistency.md` 留一行指针。选它是因为它 0 外部引用、搬运**零引用面改动**；不选拆
`spec-ref-check` / `breadcrumb-routing` / `workflow-surface-consistency`，那三节各有 14–33 处外部引用，
churn 与风险不成比例。**是纯搬运，不改判据语义**；新文件已登记进 `requirements/index.md`（否则被孤儿检测报出）。

## 孤儿检测（`index-orphan`，进 CI）

**判据**：某层目录里有 `index.md`、且该 index 的「文件清单 / Guidelines Index」表解析出了
子文件列表时，**该目录下的直接子 `.md`**（不含 `index.md` 自身）必须都在清单里；缺则报
`index-orphan`。

- **只判直接子文件**：`decisions/` 是子目录，天然排除——决策记录是投影，故意不进清单，
  报它就是误报。`guides/index.md` 用的标题不在识别表内（见下），本任务范围内不判。
- **有清单才判**：`IndexRefs` 为空说明该 index 没有可对的权威清单，跳过（不猜）。
- **零误报基础**：判据纯机械、与现有闸门同源；干净仓实测 requirements 12、backend 15 个
  文件全部在清单内。

**前置修**：`parseIndexRefs`（`spec.go`）的表头识别原先只认含
`index`/`指南`/`guidelines` 的小节标题，而 `backend/index.md` 用的是
`## 文件清单 {#file-inventory}`——于是 backend 的 `IndexRefs` **一直是空的**，
`index-ref` 检查对 backend 从未生效。补认 `文件清单`：孤儿检测才拿得到 backend 的清单，
顺带把 backend 的 index 断链也纳入 `index-ref`。

## 退出码归属

`index-orphan` 是**真错误**：与 `index-ref`/`path-ref`/`anchor-ref` 同归退出码 1。
`IsExampleRef` 只认 `path-example`，故 `index-orphan` 天然计入退出码（无需改判据函数）。
CLI 汇总文案从「悬空引用」改为中性的「问题」，因为孤儿不是「悬空引用」。

## 语义体检 skill（不进 CI）

新增共享技能 `specrune-spec-health`（`.agents/skills/specrune-spec-health/SKILL.md` + 嵌入源
`core/internal/trellis/assets/skills/specrune-spec-health/SKILL.md`）。内容为**按需**的 LLM
体检清单：同一契约多处措辞不一致；被后续决策取代却未标废弃的段落；反复出现的 gotcha
却没有对应 guide；提到却无独立页面的概念；缺失的交叉引用；可联网补的数据缺口。

**不进 CI**：语义判断必有假阳，进了门禁就会被人学会绕过——skill 产出的是**逐条供人审计的
观察**，不改任何退出码，也不被任何闸门执行。

## 校验与错误矩阵

| 条件 | 结果 | 退出码 | 谁发现 |
|---|---|---|---|
| 某层 `.md` 未进本层 index 清单 | `index-orphan` | 1 | `specs --check` / `TestSpecCheckGateIsGreen` |
| Go 注释里 `req:` 悬空（含块/行尾） | `anchor-ref` | 1 | 同上 |
| Go 字符串字面量里 `req:` | 不报 | — | 扫描器跳过字符串 |
| requirements 层反引号 token 解析不出 | 不报 | — | 该层豁免 path-ref（决策二） |
| 语义层疑似矛盾/过时 | skill 观察，非闸门 | — | 人跑 skill |

## 备选方案

| 备选 | 为什么否决 |
|---|---|
| 用逐行 `//` 切分 + 手工剔字符串来扩面 | 手写状态机要覆盖 `"`、`'`、`` ` `` 三种字面量与转义，易错；`go/scanner` 就绪且行为是 Go 的真值 |
| `requirements/` 引入 `path-example` 式分类 | 150 条里真错误 0，且给不出「既窄又可证伪」的判据——放宽会连真悬空一起放过（决策二） |
| 把 `§4.3-1` 列表项提升为标题 | 全文件重排 + 引用重写，收益与代价不成比例；契约粒度本就到块（决策三） |
| 全量（含 spec 正文、任务工件、research）收敛 `§N` | 目标文档无稳定锚点或已删；改 `decisions/` 更是篡改历史（决策四） |
| 给 `inferLayer` 加「requirements 不参与」特例 | 多一条无收益的特例；两层归属都合法（决策五） |
| 孤儿检测按目录递归扫全部 `.md` | 会把 `decisions/` 投影全部误报为孤儿，违反「零误报」前提 |
| 另写一个独立 index 表解析器做孤儿检测 | 与 `parseIndexRefs` 两套清单来源必然漂移；正确做法是补认 `文件清单` 走同一份 |
| 语义体检接进门禁（如独立 `specs --health` 退出码） | 语义判断必有假阳，恒红门禁会被学会绕过（prd 明确不进 CI） |

## 已知边界 / 遗留

- spec 正文里 `doc.md §N`（非 Go 侧）本次不动，留作后续；本任务只收口「Go 侧」缺口。
- `guides/index.md` 的「Available Guides」表不在孤儿判据内（标题不在识别表），其文件
  暂不做孤儿检测。
- 语义体检的质量取决于执行 agent 的阅读，无机械保证；它只提供结构化观察清单。
