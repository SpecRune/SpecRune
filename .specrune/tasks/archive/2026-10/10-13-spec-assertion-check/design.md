# Design：规格断言（`has-count`）

## 目标与边界

把 `specs --check` 从「验引用图」扩到「验规格声称的代码事实」。首版**只有一个 kind**：
`has-count`，判定「某文件的全文里，某字面量出现 N 次」。

**不改**：CLI 命令面、退出码分层逻辑、既有五类检查的行为、新依赖。
**新增**：一个断言解析器 + 一个 `RefKind` 常量 + 一处汇总文案 + 一个 JSON 字段。

## 语法

断言写在契约块内的 ` ```assert ` 围栏代码块里，一行一条：

````
```assert
has-count core/internal/trellis/scaffold.go {task} 6
has-count core/internal/trellis/workflowtemplates.go {task} 4
has-count .specrune/workflow.md {task} 6
```
````

**为什么用围栏块而不是行内标记或 front matter**：

| 候选 | 否决理由 |
|---|---|
| 行内 `{{assert: ...}}` | 与 `{#slug}` 锚点、`req:` 引用一起挤在正文里，散文可读性受损；且 `inject-chain` 已记录过行内槽位（`{task}`/`{developer}`）填值失效的教训 |
| YAML front matter | breadcrumb-sdd 的做法，但 SpecRune 的契约是**块级**而非文件级；一个文件里多个契约块各有各的断言，front matter 表达不了 |
| 独立台账文件 | 用户已否决（OQ2 选「取代」而非「并存」）——断言与散文分处两地时，散文里的数字永久脱离校验 |
| **` ```assert ` 围栏** | **选中**：块级作用域与契约块对齐；围栏内容对散文渲染不可见，不干扰阅读；`go` / `yaml` / `gherkin` 已是既有围栏用法，加一个 tag 是同构扩展；解析只需找 ```assert 开闭行 |

### 词法

```
assertion := "has-count" SP path SP literal SP integer
path      := 仓库根起算的相对路径，分隔符 "/"
literal   := 其余原样，不支持引号与转义；不得为空
integer   := 十进制正整数，允许 0
```

- 字段以**单个空格**分隔，**不得**有前导/尾随空白（`strings.Fields` 不够，必须逐条拒）。
- `literal` 不支持引号 ⇒ 首版**不能断言含空格的字面量**。这是已知边界，见下。
- 行首缩进允许（规格正文有缩进习惯），但字段间空白必须恰为一个空格。

## 数据流

```
CheckSpecRefs(root)                       core/internal/trellis/speccheck.go:155
  ├─ 既有五类检查                          ← 一行不改
  └─ + collectAssertions(root)            specassert.go（新文件，同包）
       ├─ 走既有扫描面（.specrune/spec/**/*.md，req:consistency#check-scope-classes）
       ├─ 逐文件找 ```assert 围栏
       ├─ 逐行解析 → Assertion{Kind, Path, Literal, Want, Line}
       └─ 逐条求值 → []RefProblem（Kind = RefKindAssertion）
  ↓
specsCheck()                              core/internal/cli/context.go:349
  ├─ real = !IsExampleRef(p) 的条数        ← 零改动：新 kind 自动计入真错误
  ├─ code = real > 0 ? 1 : 0               ← 零改动
  ├─ 文本输出：每条照打，汇总行改三分类
  └─ --json：CheckOutput 加 AssertionCount
```

**关键：退出码逻辑一行不改。** `specsCheck` 用 `!trellis.IsExampleRef(p)` 判真错误
（context.go:363-366），新 kind 只要不叫 `path-example`，自动 `real++`，D1 免费成立，
`--json` 也不豁免（context.go:374-379）——house rule 自动守住。

## 契约

### 求值（`has-count`）

1. `path` 按**仓库根**解析。分隔符统一为 `/`。
2. 目标**不存在 / 不是普通文件** → 报一条 `RefKindAssertion`，`Ref` 记该路径，
   `Message` 指名它。**退出 1**（D5.1：不套用 `path-example`）。
3. 计数口径：目标文件**全部字节**中 `literal` 的**非重叠出现次数**。
   换行归一化（`\r\n` 与 `\n` 不影响 `literal` 匹配，除非 `literal` 自带 `\r`，
   此时首版直接判该条为**写法错误**）。
4. `got != want` → 报一条，`Message` **必须同时含 `got` 与 `want` 两个数字**（D2）。

### 写法错误（同样退出 1）

| 情形 | 处置 |
|---|---|
| ` ```assert ` 围栏未闭合 | 报一条，指明起始行 |
| 行字段数 ≠ 4 | 报一条，指明该行 |
| 字段间空白 ≠ 单个空格 | 报一条 |
| `literal` 为空 | 报一条 |
| `want` 非正整数 | 报一条 |
| **未知 kind**（如 `has-foo`） | 报一条，指名未知 kind（D5.2） |
| `literal` 含空白（作者想引号） | 报一条，明说首版不支持引号 |

未知 kind **必须报错**而非跳过：跳过的后果是「守护看起来在，实际不存在且退出 0」。

### 汇总文案（context.go:389）

现状：`共 N 个问题：真错误 M、文档示例 N-M。` 改为三分类：

```
共 N 个问题：真错误 M（其中断言判假 A）、文档示例 E。
```

`E` 改为**数 `IsExampleRef` 的条数**，`M` 仍为 `real`，`A` 数 `Kind == RefKindAssertion`。

**更正（check 阶段实测）**：立项时把「减法算的 E 会把断言落进『文档示例』桶、标签
说谎」写成理由，**该理由不成立**——`real` 就是 `IsExampleRef` 的补集，`N - M` 在算术
上恒等于示例条数，断言不会落错桶（同理 `speccheck_gate_test.go` 的减法也不用改）。
真正值得写进契约的是**判据同源**：显示值与退出码取自同一个 `IsExampleRef`，而不是
依赖「问题集恰好被二分」这个隐含不变式。这是健壮性取舍，不是修 bug——记在这里是为了
不让下一个人照着一条假理由去改本来正确的代码。

**风险已排除**：全仓无既有测试断言这句文案（`rg '文档示例|处问题|真错误'` 仅命中
context.go 的 `Fprintf`），改它不破坏任何既有断言。**check 阶段已补**一条端到端用例
（`TestSpecsCheckAssertionRefutedSameExitCodeInBothModes`）把三分类与两条通道的
退出码钉住——AC8/AC9 原本只有「实跑」，无自动化守护。

### JSON（AC9 / R1.2）

`CheckOutput` 加一个字段：

```go
type CheckOutput struct {
    Problems       []RefProblem `json:"problems"`
    AssertionCount int          `json:"assertionCount"`
}
```

**加字段而非改结构**：既有测试无 `--json` 逐字节断言（`rg CheckOutput|printJSON` 在三个
spec check 测试文件里零命中），加字段不破坏任何消费者。

## 兼容性

| 面 | 影响 |
|---|---|
| 既有五类 kind 的行为 | **零**（新检查是独立的第 6 类，不改既有分支） |
| 退出码分层 | **零**（新 kind 自动计入 `real`） |
| 文本输出 | 汇总行文案变（无测试钉住）；有断言判假时多出 N 行问题 |
| `--json` | **加字段**，向后兼容 |
| 干净仓 | 零断言 ⇒ 零新问题 ⇒ 退出码不变（AC11） |
| CI | **零改动**。`speccheck_gate_test.go` 拿真实规格树跑 `CheckSpecRefs`，新 kind 自动进门 |

## 备选方案

本任务否决了哪些做法、为什么。

### A. 断言语法放哪

| 候选 | 否决理由 |
|---|---|
| 行内 `{{assert: ...}}` | 与 `{#slug}` 锚点、`req:` 引用一起挤在正文里，散文可读性受损；且 `req:injection-chain` 已记录过行内槽位（`{task}` / `{developer}`）填值失效的教训——`breadcrumb-task-placeholder.md` 整个契约块就是为修这类槽位而存在的 |
| YAML front matter | breadcrumb-sdd 的做法。否决：SpecRune 的契约是**块级**不是文件级；一个 spec 文件里多个契约块各有各的断言，front matter 表达不了 |
| 独立台账文件 | 用户已否决（OQ2 选「取代」而非「并存」）。技术上它最省事，但断言与散文分处两地时，散文里的数字永久脱离校验——本任务要消灭的东西换个位置继续存在 |
| **` ```assert ` 围栏** | **选中**。理由见上节「为什么用围栏块」 |

### B. 作用域：全文 vs 块内

- **块内计数**：需要区域界定机制（模板里的面包屑块是标记注释分隔的，规格里的契约块是 `{#slug}` 锚点）。首批三个目标实测**全是全文计数**，块内计数的唯一候选是 `<task>` 的「各 1 处与 4 处」。
- **只做全文（选中）**：块内计数是独立能力，跟着第二个迁移目标一起做。
- **否决「两个都做」**：会引入区域选择器语法（`@block-slug` 还是行区间？），而它今天零用户。按 D4.1 的最小化原则砍掉。

### C. 字面量要不要引号

- **支持引号**：能断言含空格的字面量。代价：引号转义规则、解析分支、以及一个「作者写了引号但实现不支持」的失败模式。
- **不支持（选中）**：词法塌到 4 字段按单空格切，`strings.Fields` 之外只需拒首尾空白。实测首批三个目标都是 `{task}`，无空格。
- **失败模式必须显式**：含空格的字面量**报写法错误并退出 1**，不静默跳过——否则作者以为断言生效了。

### D. 求值放在哪一层

| 候选 | 否决理由 |
|---|---|
| 新建 `internal/specassert` 包 | 多一个包 = 多一条导入边界；且它要复用 `speccheck.go` 的扫描面与路径解析，拆开等于把既有逻辑复制一份 |
| 在 `cli` 层做 | 否决：违反 `req:architecture#daemon-rpc-retired` 之后的分层——判定逻辑属于 `trellis`，CLI 只负责呈现 |
| **`speccheck.go` 同包（选中）** | 该包变大是代价；换来零新依赖、零 CLI 改动、零既有逻辑复制 |

### E. 退出码怎么落地

- **改 `specsCheck` 的退出码逻辑**：显式，但要在 `context.go` 里加第二套判定，破坏「退出码只由 `IsExampleRef` 决定」这条 house rule 的单点性。
- **自动计入（选中）**：`specsCheck` 用 `!IsExampleRef(p)` 判真错误，新 kind 只要不叫 `path-example` 就自动 `real++`。**退出码逻辑一行不改**，D1 与 `--json` house rule 一并白拿。
- 代价：这条「免费」依赖一个隐式约定——新 kind 的名字不能碰 `path-example`。写进步骤 1 的常量注释里。

### F. 问题走新 kind 还是复用 `path-ref`

- **复用 `path-ref`**：不新增 `RefKind`。否决：断言判假与引用悬空是**不同性质**的问题，混在一个 kind 里，输出无法区分「规格写错了路径」与「代码漂移了」。`RefKind` 多一个值是便宜代价。
- **新 kind（选中）**。

### G. 汇总文案的文档示例数

- **维持减法 `N-M`（否决）**：算术上与数 `IsExampleRef` 恒等（见上节的更正），否决它
  的理由不是「算错」而是「判据不同源」——减法依赖「问题集恰好被二分」这个隐含不变式，
  一旦将来引入第三类不计退出码的条目，减法立刻错算且标签仍然言之凿凿。
- **数 `IsExampleRef` 的条数（选中）**：改几行，`speccheck_gate_test.go` 的同形减法
  不动（它是测试内的对照文案，算术恒等，改它无收益）。

### H. kind 集合：开集还是闭合

- **闭合集合（只有 `has-count`）**：实现最简。否决：第二个 kind 落地时要改语法与解析器，且旧断言的语义可能被顺手改动。
- **开集 + 未知 kind 报错（选中）**：新增 kind 只加分支不改旧语义（breadcrumb-sdd ADR-0020）。**关键是未知必须报错而非跳过**——跳过的话，「守护看起来在、实际不存在且退出 0」是最坏的失败模式，正中 breadcrumb-sdd "No vacuous checks" 反对的靶心。

## 已知边界

- **块内计数不支持**（D4.3）。叫回条件：出现第一个真实的块内计数目标。
- **含空格的字面量不支持**。叫回条件：出现第一个此类目标。
- **第二个 kind 未实现**（D4.1）。叫回条件：`has-count` 实际用过一轮，且出现一个
  「不绑行号也能判」的迁移目标。
- **「断言计数不得下降」闸门不做**。只保证 `assertionCount` 可读可 diff。
- **断言的作者纪律靠约定，无机制强制**。D3.3 的「不得把数字塞回散文」无法自动检出——
  检测「散文里出现了本该在断言里的数字」需要 NLP，代价远超收益。这是本任务最大的
  残余风险，靠 SKILL/AGENTS 文档与 code review 兜。

## 回滚

分三处，可独立回退：

1. `specassert.go` 整个删除 + `CheckSpecRefs` 去掉一行调用 → 回到现状。
2. 规格侧：把 `breadcrumb-task-placeholder.md` 的 R2 块散文改回原句、删掉围栏块。
3. `CheckOutput` 的 `AssertionCount` 字段与汇总文案 → 各自独立。

`specrune specs --check` 的命令面**任何时候不变**，回滚不涉及迁移。