# 规格断言：让 specs --check 校验规格对代码的断言

## Goal

SpecRune 的 `specs --check` 只验**引用图完整性**（锚点、路径、索引收录），从不断言
「规格声称的代码事实是否还成立」。规格里大量关于代码的事实（字面量计数、行号、符号
位置）当前只由散文承载，部分由 Go 测试事后守护——这正是
`.specrune/spec/requirements/consistency.md:372` 记的「改了模板就要记得改另一处」
在文档层的同构问题。

本任务给契约块加一种可选的**可机器判定断言**，把 `specs --check` 从「验图」扩到
「验断言」，让规格漂移在提交前可见，而不是等几个月后靠人回忆发现。

用户价值：规格里写下的代码事实获得机器守护。改代码时立刻知道自己欠了规格什么，
而不是靠下一个读规格的人发现它在说谎。

方法来源：`rodolfo-mendes/breadcrumb-sdd`（MIT，7 star，pre-1.0）。它不是 SDD 方法，
是 SDD 之上的可追溯性层，三原语 link（只断言）/ claim（可检验）/ verdict（三态）。
本任务采纳其三条原则：Detection not prevention（让断裂可见，不重构去根除漂移）、
Prefer evidence over assertion（claim 要挑）、新含义是新 kind（不改旧 kind 语义）。

**明确不采纳**：ADR 一决策一文件（SpecRune 已选契约块 + 裁决记录表）、全量 front matter、
把 `bcr` 当依赖（pre-1.0，作者声明命令与 flag 仍会变）。

## Confirmed Facts

### 名称冲突（已识别）

SpecRune 的「面包屑」= `BuildBreadcrumb` 渲染的注入上下文块，与 breadcrumb-sdd 的
breadcrumb（文档 front matter 里的可追溯记录）**毫无关系**。SpecRune 文档里「面包屑」
指代前者（`consistency.md:120`、各模板 `Step N.M`）。**新概念不得复用该词。**

### 现有实现结构

- 五类检查全在单包 `core/internal/trellis/speccheck.go`（`RefKindIndex` / `RefKindPath` /
  `RefKindAnchor` / `RefKindPathExample` / `RefKindIndexOrphan`，见 `speccheck.go:55-67`）。
  **加一类是同包扩展，不动 CLI 表面。**
- 扫描面：`.specrune/spec/**/*.md` 与 `core/**/*.go`（含 `_test.go`，只认注释）；显式排除
  `.specrune/{tasks,sessions,.state}` 与 `.git`（`speccheck.go:44-51`）。
- 退出码：真错误 = 1，干净 = 0，用法错误 = 2；`path-example` 逐条输出但**不计退出码**
  （req:consistency#example-classification-exit-code）。house rule：退出码只由判定结果
  决定，与输出形态无关，`--json` 不豁免。
- 契约块锚点形态：`## <标题> {#<slug>}`，引用写 `req:<file>#<slug>`。

### 迁移目标实测（重要更正）

| 对象 | 实测 | 判定 |
|---|---|---|
| `{task}` 字面量计数 | `scaffold.go`=6、`workflowtemplates.go`=4、`.specrune/workflow.md`=6，与 `breadcrumb-task-placeholder.md:31` 的「6 / 4 / 6」逐个吻合 | **干净目标**：手写事实，当前为真 |
| `Step N.M` 解析守护 | `workflow_consistency_test.go:207` `TestBreadcrumbStepIdsResolveInTheirOwnTemplate` 从模板块**算出**引用再解析，非手写清单 | **不是迁移目标**：搬进规格层等于手抄算出的结论，制造第二真相源。留 Go 测试 |
| `cli-command-inventory.md` | 带行内行号标注的 Go 代码块（`:26-37`、`:41`） | **不可判**：行号是最脆的一类事实，断言它等于造行号漂移警报器 |
| `ArchiveTask` 行号（`consistency.md:296` D9） | `store.go:951` | 不迁（同上） |

**更正**：立项讨论时曾把 `Step N.M` 与 `cli-command-inventory` 列为候选，实测后均撤回。

### 现状取证

| 事实 | 证据 | 影响 |
|---|---|---|
| `specs --check` **已接进 CI** | `speccheck_gate_test.go` 拿真实规格树跑 `CheckSpecRefs`；`docs/功能对比-与上游Trellis.md:209` 称其为「两个真阻断的校验」之一 | D1 拦截语义**自动生效**，无需新增 CI 接线 |
| `specs --check` 已是阻塞闸门 | `docs/功能对比-与上游Trellis.md:48` 称「退出码 0/1/2、`--json` 不豁免」 | D1 的「计数/退出码」要求在既有约定内，不是新规则 |

## Requirements

### D1 断言判假 = 退出码 1（已决）

与既有五类真错误同权，计入退出码 1。依据 breadcrumb-sdd 的 "Prefer the false alarm"：
漏报的漂移几个月后无人发现，误报今天可见。

连带三条要求：

- **R1.1 可追溯**：判假输出定位到规格 `specPath` + `line`，与既有五类字段一致，并带
  被断言的目标路径。
- **R1.2 可统计**：断言总数机械可数（供审计「断言被批量删除」）。不设「计数不得下降」
  的独立闸门——那会在合法删除断言时误报；只保证数字可读可 diff。
- **R1.3 不新增静默路径**：断言**不设**「输出但不计退出码」的等价物。`path-example`
  那条通道是给「判不出这是不是路径引用」用的（占位模式、机器本地路径），语义是
  「无法判定」，与「判定为假」不同，不套用。

### D2 反向博弈的对冲（由 D1 派生）

D1 的唯一净风险是「改代码时顺手改规格迎合代码」。hedge：

- 断言判假时输出带上**目标文件的当前实测值**（如「实得 7，断言 6」），不只是「不匹配」。
  让人看出**代码动了**而非**规格错了**。
- 首批断言只从**当前实测为真**的事实迁移，不引入任何需要判假才能发现的历史漂移。

### D3 断言取代散文里的数字；内联于契约块（已决）

- **D3.1 单一真相**：被迁移的散文里**删除**具体数字，改为定性陈述 + 指向断言。
  散文不得保留任何机器可判的具体值。
- **D3.2 落位**：断言写在**契约块内**，紧邻它所断言的散文。理由是 D3.1——只有同处，
  才谈得上「取代」；断言与散文分处两地时，散文里的数字就永久脱离校验，退回「并存」形态。
- **D3.3 作者规矩**：定性写散文，机械写断言。新契约块的断言可省（逐块 opt-in），但
  **不得**为了不写断言而把数字塞回散文。

样本改写（`breadcrumb-task-placeholder.md:31`，实测 6/4/6 为真）：

- 改前：「三处副本共 16 处字面量逐字保留：native 6 处（`scaffold.go` 的 6 个块）、
  tdd 4 处（`workflowtemplates.go`）、安装副本 `.specrune/workflow.md` 6 处。」
- 改后：散文只留「三处副本的字面量逐字保留，逐处计数见本块断言」，三个数字移入断言。

### D4 首版只有 `has-count`（已决）

首版**只实现一个 kind**：判定「某文件的全文或某分节内，某字面量出现 N 次」。

- **D4.1 不预支**：`has-symbol` / `has-heading` / `has-cli` / `has-line` 一律不上。
  依据 breadcrumb-sdd 的 "Decide a format with its first reader"——不先于读者定形状。
  `has-symbol` 是长期主力（取代行号型断言），但今天零首批用户；在 D1 的拦截语义下发布
  一条**未验证的阻断规则**，误报会直接打红 CI。第二个 kind 随第二个迁移目标出现。
- **D4.2 可扩展性由设计保证**：kind 是开集，新增 kind 只加分支不改旧 kind 语义
  （breadcrumb-sdd ADR-0020）。首版**不为未知 kind 预留占位符**——未知即报错。
- **D4.3 首版只支持全文计数**。首批三个目标（`scaffold.go`=6、`workflowtemplates.go`=4、
  `.specrune/workflow.md`=6）实测**全是全文计数**，无一需要区域选择器。块内计数
  （`<task>` 的「各 1 处与 4 处」）需要额外的区域界定机制，是独立能力。
  **记为已知边界**，叫回条件：出现第一个真实的块内计数目标。

### D5 「判不出」的两条处置（仓库既有先例裁决，未问）

- **D5.1 目标文件不存在 = 退出 1**。等价于既有 `path-ref` 悬空。`path-example` 的豁免
  是给「判不出这是不是路径引用」用的，而断言由人显式书写，不存在占位歧义。此处**不套用**
  `path-example`。
- **D5.2 未知 kind = 退出 1**。否则拼错 kind 会让断言静默失效，输出干净、退出 0，而守护
  根本不存在——breadcrumb-sdd 的 "No vacuous checks" 反对的正是这个。
- **D5.3 不引入三态**（Confirmed / Refuted / Undecided）。breadcrumb-sdd 的 Undecided
  解决的是「声明了面包屑却无任何可检验断言」；SpecRune 的断言是**逐块 opt-in**，「没有
  断言」不是「有待验证的断言」，Undecided 无对应物。**记为已知边界**，若日后引入
  「每块必须声明断言」时再重议三态。

## Known Limits / Deferred（触发条件已命名）

| 延后项 | 叫回来的条件 |
|---|---|
| 第二个 kind（`has-symbol` 取代行号型断言） | 出现一个「不用绑行号也能判」的真实迁移目标，且 `has-count` 已被实际用过一轮 |
| 三态判定（Confirmed/Refuted/Undecided） | 引入「每块必须声明断言」的强制要求时 |
| 「断言计数不得下降」闸门 | 出现「断言被批量删除以消除红」的实例 |
| `has-heading` / `has-cli` | 出现对应的干净首批目标（`Step N.M` 已确认是派生性质，不算） |

## Acceptance Criteria

| # | 判据 | 验证 |
|---|---|---|
| AC1 | `breadcrumb-task-placeholder.md` 的 R2 契约块内有 3 条 `has-count` 断言（`scaffold.go`=6、`workflowtemplates.go`=4、`.specrune/workflow.md`=6） | 读文件 |
| AC2 | 同块散文中**不再出现** `16 处` / `6 处` / `4 处` 三个数字（数字只在断言里） | `rg '6 处\|4 处\|16 处'` 该文件无命中 |
| AC3 | 故意改动 `scaffold.go` 使 `{task}` 计数变为 7，`specs --check` **退出码 1** | 实跑 |
| AC4 | AC3 输出同时含：断言的 `specPath`+`line`、目标路径、**实测值与断言值两个数字** | 实跑读输出 |
| AC5 | 还原代码后退出码回 0 | 实跑 |
| AC6 | 断言指向不存在的文件 → 退出 1，输出指名该路径 | 临时夹具 |
| AC7 | 断言写未知 kind → 退出 1（**不是**静默通过） | 临时夹具 |
| AC8 | `--json` 模式下判假的退出码与文本模式**一致**（守 house rule：`--json` 不豁免） | 实跑两条 |
| AC9 | 断言总数在 `--json` 输出中可读（R1.2 可统计） | 实跑读 JSON |
| AC10 | 既有五类行为逐字节不变：`speccheck_gate_test.go` 与 `spec_check_test.go` 全绿 | `go test ./internal/trellis` |
| AC11 | 干净仓上 `specs --check` 退出 0，无新增悬空 | 实跑 |

## Coverage taxonomy

| 类 | 状态 | 备注 |
|---|---|---|
| 1 Goal & scope | covered | 「验图 → 验断言」；不重构防漂移 |
| 2 Domain & data | covered | 断言落位（D3.2）、kind 集合（D4）、字段（R1.1）均已定 |
| 3 Interaction & states | covered | D1 定判假 exit 1；D5 定判不出两条处置；D5.3 不引入三态 |
| 4 Non-functional | covered | 无新依赖；同包扩展；扫描面性能增量为文件级 |
| 5 Integration | covered | 不动 CLI 表面；`specs --check` 已接 CI，无需新增接线 |
| 6 Edge cases | covered | D5.1 目标缺失 / D5.2 未知 kind 均判 exit 1 |
| 7 Constraints & trade-offs | covered | 误报容忍度=D1；作者成本=D3.3；反博弈=D2 |
| 8 Completion signals | covered | AC1–AC11 全为可观察结果 |

## Implicit requirements sweep

| 行 | 判定 | 说明 |
|---|---|---|
| 崩溃不丢数据 | not-applying | 只读校验，无写入 |
| 敏感/个人数据 | not-applying | 读仓库文件，无 PII 面 |
| 权限 | not-applying | 沿用既有文件读权限 |
| 审计轨迹 | applied | R1.1 定位到 `specPath`+`line`+目标路径；R1.2 断言总数可统计 |
| 失败时用户看到什么 | applied | D2：判假输出同时带实测值与断言值 |
| 谁依赖现有行为 / 兼容保证 | applied | AC10：既有五类行为逐字节不变 |
| 可访问性 / 本地化 / 合规 | not-aplying | CLI 文本输出，既有约定已覆盖 |

## Out of Scope

- 不重构防漂移（`consistency.md:376` 记的「块内容抽成共享数据源」是独立重构）。
- 不迁移 `Step N.M` 解析守护——派生性质，留 Go 测试。
- 不迁移行号型事实（`store.go:951`、`cli-command-inventory` 的 `:26-37`）——行号太脆。
- 不引入 `bcr` 或任何新依赖。
- 不做 breadcrumb-sdd 的 report / Mermaid 图。
- 不改 ADR 制度。
- 不引入三态判定（D5.3）。
- 不设「断言计数不得下降」闸门（见 Known Limits）。

## Anti-goals

即使功能跑起来，以下任一即为失败：

- **规格可被改写成迎合错误代码**。若判假后唯一的绿灯手段是编辑断言/规格，且流程鼓励
  这么做，本任务净损害规格完整性——它要减少漂移，不是增加改规格的动机。
- 误报淹没真错误：`specs --check` 输出里 `path-example` 式的噪声占比过高，团队开始
  忽略整体输出。
- 为迁就断言而制造第二真相源（`Step N.M` 迁移即此形态，已识别并回避）。

## Open Questions

（无阻塞项。全部产品决策已解：D1 拦截 / D3 取代式内联 / D4 只做 has-count / 命名禁「面包屑」。）