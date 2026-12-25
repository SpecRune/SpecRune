# 规格断言（`has-count`）

> 从 [consistency.md](./consistency.md) 拆出的**纯搬运**（该文件触达注入预算上限），
> 判据与语义一字未改；`specs --check` 的退出码分层与扫描面见
> req:consistency#spec-ref-check 与 req:consistency#example-classification-exit-code。

验证：go test ./internal/specrune ./internal/cli（断言求值与退出码分层断言）。

## 规格断言（`has-count`） {#spec-assertion}

### 背景 {#spec-assertion-background}

`specs --check` 只验**引用图完整性**（锚点、路径、index 收录），从不断言「规格声称的
代码事实是否还成立」。规格里大量关于代码的事实（字面量计数、行号、符号位置）当前只
由散文承载，部分由 Go 测试事后守护——这是 req:workflow-surface-consistency#known-limits
记的「改了模板就要记得改另一处」在文档层的同构问题。

本节是 `specs --check` 的**第六类**检查：把契约块内的代码事实变成机器判定，判假即
退出 1，让规格漂移在提交前可见。

验证：go test ./internal/specrune（CheckSpecRefs 断言引擎用例）。

### 语法与词法 {#spec-assertion-syntax}

断言写在**契约块内**的 `assert` 围栏里，一行一条：

```text
has-count <仓库根相对路径> <字面量> <期望次数>
has-symbol <仓库根相对路径> <符号名> <期望次数>
```

- 字段以**单个空格**分隔，行首缩进允许；前导 / 尾随空白与多空格一律拒
  （`strings.Fields` 不够，逐条拒）。
- **行尾先归一化再进词法**（`\r\n` → `\n`）。否则 CRLF 文件的每一条断言都带尾随
  `\r`，会被「行尾有多余空白」逐条判红——写文件的是 Windows 上人的编辑器，判红的是
  跨平台仓库。归一化同时也让 `literal` 不可能自带 `\r`，故不另设「字面量含 \r」的
  写法错误分支。
- 字面量**原样取用**，不支持引号与转义 → 首版**不能断言含空格的字面量**。
- 期望次数是十进制正整数，允许 0。
- **本规格演示语法时不得用 `assert` 标签的围栏**——闸门会把它当真实断言求值。

**`has-symbol` 的第三字段是符号名，不是字面量**（req:spec-assertion#spec-assertion-symbol）：
形态是 Go 标识符，或 `Recv.Method` 形式的接收者限定名。字段数、词法与 `has-count` 完全相同。

验证：go test ./internal/specrune（断言词法与字段数拒绝用例）。

### 符号断言（`has-symbol`） {#spec-assertion-symbol}

`has-symbol` 数的是**具名声明**的次数，用 `go/ast` + `go/parser` 解析目标文件得出：

| 声明形态 | 计入的名字 |
|---|---|
| `func Foo()` | `Foo` |
| `func (r *Recv) Foo()` | `Recv.Foo`（剥掉指针、括号与泛型实例参数） |
| `type Foo struct{}` | `Foo` |
| `var a, b int` / `const a, b = 1, 2` | `a`、`b` 各计一次 |

**不计入**：方法名裸写在别的接收者上（`A.Foo` 与 `B.Foo` 是两个符号）、调用处、
字符串与注释里的同名文本。**解析失败报错而非跳过**——目标指到非 Go 文件时，跳过
等于把写错的断言变成绿灯。

**为什么用它取代行号型断言**：行号偏移一行、指到隔壁函数、指向已删符号，都不会有
任何输出；符号名改名或挪走时则判假。这正是 req:spec-assertion#spec-assertion-noline
把裸行号定为警告的理由——两者是同一条迁移的两端。

判假输出必须**同时含符号名、目标路径与「实得 N，断言 M」**：一条规格文件里常有
多个符号断言，只说数字时读者还得回头数行。

验证：go test ./internal/specrune（`has-symbol` 声明计数与判假输出断言）。

### 求值 {#spec-assertion-eval}

路径按**仓库根**解析，分隔符统一 `/`。计数是目标文件**全部字节**里字面量的
**非重叠出现次数**。`实测 != 断言` 时输出**必须同时含两个数字**（如「实得 7，断言 6」）——
让人看出是**代码动了**而非**规格错了**。

**判假即退出码 1**，与既有五类真错误同权。不设「输出但不计退出码」的等价物：
`path-example` 那条通道（req:consistency#example-classification-exit-code）是给「判不出
这是不是路径引用」用的（占位模式、机器本地路径），语义是**无法判定**，与**判定为假**
不同，不套用。

验证：go test ./internal/specrune（断言求值与退出码 1 用例）。

### 写法错误与判不出的处置 {#spec-assertion-errors}

以下每一种都记一条 `assertion` 问题、**退出 1**，逐条指名所在行：

| 情形 | 处置 |
|---|---|
| `assert` 围栏未闭合 | 报一条，指明起始行 |
| **围栏标签错拼**（` ```assertion` / ` ```Assert` / ` ```assert ` ） | 报一条，点名未知围栏标签 |
| 行字段数 ≠ 4 | 报一条，指明该行 |
| 字段间空白 ≠ 单个空格 | 报一条 |
| 字面量为空 | 报一条 |
| 期望次数非十进制整数 | 报一条 |
| **未知 kind** | 报一条，点名未知 kind |
| 字面量含空白（作者想引号） | 报一条，明说首版不支持引号 |
| **目标文件不存在或不是普通文件** | 报一条，指名该路径 |

**未知 kind 与目标缺失必须报错而非跳过**：跳过的后果是「守护看起来在、实际不存在且
退出 0」——这是最坏的失败形态，看起来有门禁，实际没有。断言由人**显式**书写、无占位
歧义，不适用 `path-example` 的「无法判定」豁免。

验证：go test ./internal/specrune（各类写法错误逐条报错的断言）。

### 作者规矩 {#spec-assertion-authoring}

- **定性写散文，机械写断言**。被迁移的散文**删除**具体数字、改为指向断言；
  **不得**为了不写断言而把数字塞回散文。新契约块的断言可省（逐块 opt-in）。
- **数的对象必须「只有它自己」**。同一件事在文件里有三种写法时（开块行、闭块行、正文里的
  同类字样），选那个别处不会出现的：闭块 `[/workflow-state:` 一条块恰好一次、散文从不带
  那个斜杠，所以它能代表块数（req:core/workflow-templates#workflow-block-counts）；开块前缀
  会撞正文引用，加行首限定后仍会命中散文。参照物不唯一时宁可换字面量，也**不要**给断言加
  「行首」「跳过某行」这类修饰——修饰一多，断言就变成一段没人复核的规则。
- 断言写在**契约块内**、紧邻它所断言的散文——分处两地时散文里的数字就永久脱离校验，
  退回「并存」形态。
- kind 是**开集**：新增 kind 只加分支，**不改旧 kind 语义**。
- 首批迁移只从**实测为真**的事实里挑，不引入任何需要判假才能发现的历史漂移——
  在阻断语义下发布一条未验证的规则，误报直接打红 CI。

验证：人工审阅（书写规矩，不可机械判定）。

### 汇总与统计 {#spec-assertion-reporting}

判假输出定位到 `specPath` + `line`，并带被断言的目标路径，字段与既有五类一致。
断言总数在 `--json` 里可读（`assertionCount`），供审计「断言被批量删除」；不设
「计数不得下降」的独立闸门——那会在合法删除断言时误报。

文本汇总行是三分类（真错误 / 其中断言判假 / 文档示例），`--json` 与文本模式的退出码
**必须一致**（req:task-validate-contract#house-rule-exit-code）。

**「文档示例」数 `IsExampleRef` 的条数，不写「总数减真错误」的减法。** 两者今天给出
同一个数——`real` 就是 `IsExampleRef` 的补集，减法在算术上恒等。改写是为了让显示值
与退出码**取自同一个判据**，而不是依赖「问题集恰好被二分」这个隐含不变式：将来若
引入第三类「输出但不计退出码」（警告级），减法会立刻把那一类错算进「文档示例」桶，
而标签仍然言之凿凿。判据同源是这里唯一值得写进契约的东西，减法本身不是 bug。

验证：go test ./internal/cli ./internal/specrune（文本与 JSON 汇总及退出码一致断言）。

### 已知边界 {#spec-assertion-limits}

- **只支持全文计数**，不做块内计数。叫回条件：出现第一个真实的块内计数目标。
- **`has-symbol` 只认文件顶层的具名声明**，不做块内作用域解析（结构体字段、局部变量、
  匿名函数都不算）。`Recv.Method` 只解析接收者类型名，不校验该类型是否真在本包里定义。
  叫回条件：出现「要断言某个结构体字段还在」的实际目标。
- **不引入三态**（Confirmed / Refuted / Undecided）：断言是逐块 opt-in，「没有断言」
  不是「有待验证的断言」，Undecided 无对应物。叫回条件：引入「每块必须声明断言」时。
- **行号型事实只在没有符号可指时保留**（req:spec-assertion#spec-assertion-noline）：正文
  允许降到文件级引用，但**不再写行号**——行号是最脆的一类事实，写它就是造行号漂移警报器，
  且这种警报**不会响**（path-ref 只判文件存在性）。
- **不迁派生性质**（`Step N.M` 解析守护）——它从模板块**算出**引用再解析，搬进规格层
  等于手抄算出的结论，制造第二真相源。留 Go 测试。
- **散文不得保留具体数字这条无机制强制**——检测它需要 NLP，代价远超收益。这是最大
  残余风险，靠 SKILL / AGENTS 文档与 code review 兜。

验证：人工审阅（已知边界，不可机械判定）。

### 裸行号引用（`line-anchor`） {#spec-assertion-noline}

`specs --check` 把**正文反引号内**形如 `<path>:<行号锚>` 的 token 报为 `line-anchor`，
行号锚是 `N` / `N-M` / `N/M`。path 段**语言无关**（TS / Python / Markdown 的行号引用
同样报警），但必须先像文件路径：含 `/`，或带 specKnownExt 里的已知扩展名
（`core/internal/specrune/speccheck.go` 的 `isLineAnchorPath`）——否则 `localhost:8080`
这类「冒号后纯数字」的端口写法会被误报。围栏内的代码片段不算——那是引用它的原文，
改它的行号没有意义。

**警告级，不计退出码**：与 `path-example` / `retired-budget` 同为 `IsExampleRef` 认的桶，
照样逐条输出。理由是存量可能仍有残留，做成阻断会让门禁恒红，而恒红的门禁训练所有人忽略它。

**为什么独立成一类**：`path-ref` 问的是「这个文件在不在」，`<path>.go:<行号>` 的基路径
通常存在，于是行号部分从来没被任何人看过；判据④甚至把它明确归成 `path-example` 放过。
行号偏一行、指到隔壁函数、指到已删符号，**全部静默通过**。

**替代写法**：正文写符号名（`store.go` 的 `Slugify`），需要机器判定时用
req:spec-assertion#spec-assertion-symbol 的断言。断言的定位手段是符号名，符号改名/挪走
会判假——这才是「腐化时能被机械判出」的形态。

验证：go test ./internal/specrune（`line-anchor` 警告级归类与围栏豁免断言）。

### 守护机制 {#spec-assertion-guard}

- 首批三条断言迁到 req:breadcrumb-task-placeholder#task-placeholder-contract 的 R2 契约块内，
  散文的计数改为指向断言——散文与断言同处，才谈得上「取代」。
- `speccheck_gate_test.go` 拿**真实规格树**跑 `CheckSpecRefs`，断言检查随既有闸门自动进门，
  CI 无需新增接线。

验证：go test ./internal/specrune（`TestSpecCheckGateRepoGoCommentsAreGreen` 等真实规格树闸门用例）。