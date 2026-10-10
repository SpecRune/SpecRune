# 决策留痕（`.specrune/spec/decisions/` 分区，req:task-workflow#design-alias-convention/req:task-workflow#decision-writeback）

> 覆盖归档时从 `design.md` 抽取决策并回写到 `.specrune/spec/decisions/` 的完整契约：
> 投影原则、抽取规则、两段式与降级、层推断、四种告警、以及与清单 / 提交 / `speccheck`
> 的联动。
> 不覆盖：spec 目录布局与 frontmatter 键集（见 [disk-format.md](./disk-format.md)）、
> 归档的目录搬移与 status 改写（同上）。
> **本文描述现状，不是愿望清单。**

---

## 为什么这份规范是 code-spec {#why-code-spec}

`.specrune/spec/decisions/` 是**机器生成的规范文件**，它同时被四个系统读：`specrune specs`
列表、注入链的候选来源、`specs --check` 的引用校验、fork Rust 直读。
任何一处漂移的症状都是「看起来对」：文件存在、内容合理、只是**指向已不存在的东西**。
所以「不创建 index.md」「不加 frontmatter」「不进清单」这三条否定式契约，
必须连**为什么**一起记死。

---

## 1. 范围与触发 {#scope-and-triggers}

| 何时读本文 | 典型动作 |
|---|---|
| 改归档链路 | 动 `store.go` 的 `ArchiveTask` |
| 改抽取规则 | 动 `decisionrecord.go` 的标题匹配 |
| 改落点/文件名 | 动 `decisionsDirFor` / `writeDecisionRecord` |
| 归档后 `specs --check` 报出 decisions 的悬空引用 | 读 req:task-workflow#writeback-decisions-exempt 的豁免契约 |
| `.specrune/spec/decisions/` 文件没进 git | 读 req:task-workflow#writeback-autocommit-files 的 `extraPaths` 联动 |

---

## 2. 签名 {#signatures}

```go
// trellis/decisionrecord.go
const specDecisionsDir = "decisions"                    // :29
var decisionHeadings = []string{"决策", "Decision"}     // :35
const specEntriesPrefix = DirWorkflow + "/" + DirSpec + "/" // :38

func extractDecision(taskDir string) (decision, alternatives string, ok bool) // :47
func inferLayer(taskDir string) (layer string, ok bool)   // :83
func sortedKeys(m map[string]int) []string                // :117
func decisionsDirFor(repoRoot string) string              // :130

type decisionRecord struct{ body, layer string }         // :138
func prepareDecisionRecord(repoRoot, taskDir, taskName string)
    (rec decisionRecord, notes []string, ok bool)         // :151
func writeDecisionRecord(repoRoot, taskName string, rec decisionRecord)
    (relPath string, err error)                           // :185
func decisionRecordBody(taskName, taskDir, repoRoot, layer,
    decision, alternatives string) string                 // :206

// trellis/store.go
func autoCommitArchive(taskName, repoRoot string,
    modifiedChildren, extraPaths []string, cfg *Config) (bool, error) // :1194
```

---

## 3. 契约：投影不是真相源 {#projection-not-source-of-truth}

**核心不变式**（`decisionrecord.go:10-12` 原文）：

> 本包的本质是**「decisions/ 是从既有工件提取的投影，而不是第二个真相源」**。
> 有利益冲突时以设计文档里模型和 CLI 实现者的选择为准，规范目录里的投影会漂移，
> 而 `archive/<YYYY-MM>/` 里那些由 LLM 与 CLI 生成的设计文档不会。

**判据**：见 req:task-workflow#writeback-contract——`.specrune/spec/decisions/` 只提取、不生成，每个字节都必须能从 `design.md` 重新算出。

---

## 4. 契约：抽取规则 {#extraction-rules}

| 环节 | 规则 | 锚点 |
|---|---|---|
| 源文件 | **只有** `<taskDir>/design.md` | `:48` |
| 抽两段 | 决策段 + 备选段，**不抽整篇** | `:52-64` |
| 决策段标题 | `{"决策", "Decision"}` | `:35` |
| 备选段标题 | 复用 `ops.go` 的 `AlternativesHeadings`，**不重定义** | `:14-15` / `ops.go:278` |
| 空正文跳过 | `body == ""` 的段不参与匹配 | `:53-55` |
| **ok 判据** | **`alternatives != ""`**。**缺决策段不阻断** | `:65` |

**为什么 `ok` 判据是「有备选段」而不是「有决策段」**（`:33-34` 原文）：
缺决策段**不阻断**，只要备选段在就行——它只少一个「决策」章节，
仍是一份有效的留痕（模型与 CLI 实现者当时面临的选择、放弃了什么）。

**章节识别复用不重定义**（`:14-15`）：`headingIsAlternatives` 与
`scanMarkdownSections` 都来自 `ops.go`。**理由**：`design.md` 里标题写法有变体，
真正的字段名与真实来源在 `ops.go` 变化时自动跟随——**在这里重定义一份会让两份规则
从那天起漂移**。

---

## 5. 契约：层推断（`inferLayer`，`:83-115`） {#layer-inference}

| 步骤 | 行为 |
|---|---|
| 数据源 | **只读两份 jsonl**：`implement.jsonl` / `check.jsonl` |
| 过滤 | **只筛 `.specrune/spec/` 前缀的条目**，取真实条目 `file` 字段的值 |
| 层范围 | 权威层（`.specrune/spec/requirements/`）与实现层（`.specrune/spec/backend/`）**一视同仁**：权威层自 2026-10-10 起在规范树内，两层都按段名计数。归属由清单**实际读了哪些层文件**决定，不由层名决定（req:consistency#ref-coverage-rulings 裁决 5） |
| 段名 | `.specrune/spec/` 之后**到下一个 `/` 之前**，即 `.specrune/spec/<layer>/…` |
| 缺失该段 | `.specrune/spec/<file>`（规范根目录）**不计入**任何层（`:98-100`） |
| 计数 | 按层名累加 |
| 取层 | **计数最多的层**；并列时**取字典序首**（`sortedKeys` + 严格 `>`，`:108-113`） |
| 零命中 | `ok = false` —— **绝不猜层** |

> **为什么不用 `task.json` 的 `package` 键**：实测 **46 个 task.json 无一有该键**
> （`:82`）。用一个不存在的键做推断，等于让降级路径默认命中。

> **为什么不信任取值只做 `TrimSpace`**（`:74-78`）：`ReadContextFile` 逐条 Trim，
> 而 `ContainsContextEntry`（`ops.go`）做**带引号**的「从整行文本找字面量」匹配。
> 两者不一致，而不一致时**摘出来的层名会分叉**，分层对不齐。

---

## 6. 契约：两段式（抽取 → 落盘）与降级 {#two-phase-and-degradation}

`store.go` 的 `ArchiveTask` 里，两个动作**位置不同、失败后果不同**。

| 段 | 位置 | 为什么在这个位置 |
|---|---|---|
| **抽取**（纯读，无副作用） | `:997`，**刻意放在 `if fileExists(taskJSON)` 之外** | `task.json` 缺失/坏掉的任务**仍然应该被归档**，把抽取关在 `else` 里会让这类任务**静默零留痕且零告警**（`:991-994`） |
| **落盘**（有副作用） | `:1097-1103`，**排在 `moveDir` 成功之后** | 绝不留下指向**未归档**任务的孤儿记录（`:1090-1093`）。落盘函数只做 `mkdirAll` + `WriteFileAtomic` + `filepath.Rel`，三者都不会把 archive 失败变成假成功 |
| **落盘失败** | 只进 `res.Warnings`，**归档继续** | req:task-workflow#decision-writeback D4：任务已经归档时「记录失败不该让摘要丢失」——摘要留在会话记录，退出前提示 |

> **抽取必须无修改副作用**（`decisionrecord.go:145-148`）：`prepareDecisionRecord`
> 跑在整段复制、拼装新 `task.json`、`validateBranchMetadata` **之前**。
> 把任何写操作提到它前面，就等于在归档失败时**先删掉了规范目录里的东西**，
> 且用户**没法从目录里看出来**。

---

## 7. 契约：落点、文件名、正文 {#output-location}

| 项 | 规则 | 锚点 |
|---|---|---|
| 落点 | `.specrune/spec/decisions/`（**跨层分区**，不带层段） | `:134` |
| 文件名 | `<任务目录名>-<Today()>.md`，**同日重跑覆盖** | `:187` |
| 写入方式 | `WriteFileAtomic(path, body, 0o644)` | `:188` |

> **同日重跑覆盖是刻意的**（`:181-184`）：重复归档是**完全可以恢复**的失败，
> 而持久冲突**永远无法自动解决**。按设计，维护规范目录不该跟冲突共存。
> 同一任务不同日期归档则写两份，**语义上是最新的那一份生效**。

### 绝不创建 `.specrune/spec/decisions/` 分区下的 `index.md`（`:178-179`）

`IsIndex` 的判据是 `Base == "index.md"`——**一旦创建，就会被当作 Guidelines
Index 被列进去，并产生虚假的 `index-ref`**。

### 绝不写 frontmatter（`:200-204`）

规范文件是「**强制**写成不带 frontmatter 的纯 markdown」。

**理由**：加 frontmatter 的 `scope` / `globs` 会把文件接入 **glob 自动注入**。
一份机器投影**不该以「权威规范」的身份注入每个会话**。

### 正文骨架（`:206-225`）

下面是**逐字**的真实模板（`decisionrecord.go:209-223` 逐行对应）：

```markdown
# 决策记录：<任务目录名>

- 来源任务：`<仓库相对的 archive 路径>`
- 归档日期：<YYYY-MM-DD>
- 提取方式：`specrune task archive` 自动提取，正文逐字来自上面那份 design.md。
- 归属层：`<layer>`（按 implement.jsonl / check.jsonl 里的 `.specrune/spec/` 条目计数推断）。

本文件是任务 design.md 的**投影**，不是第二份判断。判断在任务目录里，规范树只存副本。

## 决策

<决策段正文，可缺>

## 备选方案

<备选段正文，必有>
```

**四条必须记死的细节**（`disk-format.md` §7 抄了同一份骨架）：

| 细节 | 现状 | 锚点 |
|---|---|---|
| 第 2 行标签是 **`来源任务`** 不是「源自」 | 值是 `repoRel(ArchiveDestinationFor(taskDir))`，**仓库相对**路径 | `:210` |
| 第 4 行标签是 **`提取方式`**，正文是「**正文逐字来自上面那份 design.md**」 | 不是「抽取方式 / 人工修订请改源文档」 | `:212` |
| 层为空时第 5 行是 **`- 归属层：未归属（清单里没有 `.specrune/spec/` 条目）。`** | 走 `if layer == ""` 分支，**不写反引号** | `:213-214` |
| 投影句逐字为「**本文件是任务 design.md 的投影，不是第二份判断。判断在任务目录里，规范树只存副本。**」 | 模板**每份都写** | `:218` |

`## 决策` 段仅在 `strings.TrimSpace(decision) != ""` 时输出（`:220-222`）；
`## 备选方案` **恒有**（`:223`）。

### 分区名不需要注册或白名单（`:25-29`）

`ListSpecs` 的 `WalkDir` **递归不限层数**，所以 `.specrune/spec/decisions/` **自动**被纳入规范列表。
**`speccheck` 对它也不做特殊判据**（`:118-120`：只有 `"/decisions/"` 段级匹配才走豁免，
文件名叫 `<name>.md`、目录名叫 `mydecisions` 的都**不是**分区）。

---

## 8. 契约：四种 Warnings {#four-warnings}

| # | 告警 | 触发 | 是否仍落盘 |
|---|---|---|---|
| 1 | `design.md 无备选段` | `extractDecision` 的 `ok == false`（`decisionrecord.go:153-157`） | **否**（`recOK == false`，`store.go:1097`） |
| 2 | `清单零 spec 条目` | `inferLayer` 的 `ok == false`（`decisionrecord.go:160-164`） | **是**（落到 `.specrune/spec/decisions/`） |
| 3 | `写盘失败` | `WriteFileAtomic` 出错（`decisionrecord.go:188-190`，经 `store.go:1099`） | 否 |
| 4 | `已写入但算不出仓库相对路径` | `filepath.Rel` 出错（`decisionrecord.go:192-195`） | **是**（文件已在，只是没进提交 pathspec） |

> **告警与产出是两个正交维度**（`error-handling.md` 已立此纪律）：
> 有告警只说明「不完整」，不说明「没有」。
> 第 2、4 种告警**都是「写了文件」之后才有的**——
> 判据必须取**产物的实际返回值**，不取告警条数。
> 2026-10-05 实录：调用点一度写成 `if len(warns) > 0 { 只记告警 } else { 收集产物 }`，
> 于是**降级路径成功写了文件、也发了告警，产物却被丢掉**、文件永远留在工作区。

---

## 9. 契约：三个联动 {#integration-contracts}

### 9.1 提交：`extraPaths` 是**单独参数**

`autoCommitArchive(dirName, repoRoot, modifiedChildren, decisionFiles, cfg)`
（`store.go:1106`）。

`extraPaths` **不能并进 `modifiedChildren`**（`store.go:1191-1193` 原文）：
`modifiedChildren` 的每一项都被**强制加 `.specrune/tasks/` 前缀**
（`store.go:1212`），而 decisions 文件在 `.specrune/spec/...` 下——并进去会指向
不存在的路径。

`extraPaths` 在 `store.go:1217` 被 append 进 pathspec，且 `store.go:1223-1225`
在 `git add` 前**逐条过滤不存在的路径**（git 的 pathspec 只要有一条不匹配就
`fatal` exit 128）。

### 9.2 清单：**不进** `.template-hashes.json`

`hashExcludePatterns`（`templatehash.go:210-220`）含 `.specrune/spec/`：

```go
var hashExcludePatterns = []string{
    ".template-hashes.json", ".version", ".gitignore", ".developer",
    "workspace/", "tasks/", ".current-task", ".specrune/spec/", ".backup-",
}
```

清单的语义不是缓存而是**所有权边界**（uninstall 按清单逐条 unlink）。
`.specrune/spec/decisions/` 是**投影产物**、可随时从 `design.md` 重算，**不能成为所有物**。

### 9.3 `speccheck`：**段级豁免** path-ref 与 anchor-ref

`speccheck.go:203`：

```go
skipRefs := strings.Contains("/"+filepath.ToSlash(sf.Path), "/"+specDecisionsDir+"/")
```

命中时**整段跳过 path-ref 与 anchor-ref 检查**（`:209-211`）。

**理由**（`:191-202` 原文）：`.specrune/spec/decisions/` 的引用**描述的是「当时发生了什么」**。
源 `design.md` 通篇引用 §N，这些 §N **只描述**了当时的编号体系；而每次归档，
`.specrune/spec/decisions/` 的内容都生成于**另一个时点的 §N 编号下**。

**判据**：只能按**路径段匹配**，不能按内容匹配——文件名叫 `<name>.md`、目录名叫
`mydecisions` 的**都不是**分区，必须照常检查。

---

## 10. 校验与错误矩阵 {#validation-error-matrix}

| 阶段 | 条件 | 结果 | 归档是否继续 |
|---|---|---|---|
| 抽取 | `design.md` 不存在或读不出 | `ok = false` + Warning 1 | **继续**（归档不依赖 design.md） |
| 抽取 | 有备选段、无决策段 | `ok = true`，正文**省掉** `## 决策` 段 | 继续 |
| 抽取 | 无备选段 | `ok = false` + Warning 1 | 继续，**不落盘** |
| 推断 | 两份 jsonl 都缺失 | `ok = false` + Warning 2，落到 `.specrune/spec/decisions/` | 继续 |
| 推断 | 清单有 `.specrune/spec/<file>`（无层段） | **不计入任何层** → 等价于零命中 | 继续 |
| 推断 | 多层并列 | 取**字典序首** | 继续 |
| 落盘 | `mkdirAll` / `WriteFileAtomic` 失败 | Warning 3 | **继续** |
| 落盘 | `filepath.Rel` 失败 | Warning 4，文件已在但**不进提交** | 继续 |
| 提交 | decisions 文件不在 pathspec 覆盖内 | `store.go:1223-1225` 过滤掉不存在的，**不 fatal** | 继续 |
| 检查 | `specs --check` 扫到 `.specrune/spec/decisions/` 下的文件 | **整段豁免** path-ref + anchor-ref | — |

---

## 11. 正例 / 基例 / 反例 {#examples}

**正例**——新增一类要抽的章节：

```go
// 对：复用 ops.go 的标题表，不在 decisionrecord.go 重定义
var AlternativesHeadings = []string{"备选方案", "Alternatives considered"} // ops.go:278
var decisionHeadings = []string{"决策", "Decision"}                        // decisionrecord.go:35
```

**基例**——层推不出来时**降级而不是猜**：

```go
// 基例：零命中 → ok=false → 落 .specrune/spec/decisions/ + Warning（decisionrecord.go:160-164）
if !layered {
    notes = append(notes, fmt.Sprintf(
        "%s 的 implement.jsonl / check.jsonl 没有 .specrune/spec/ 条目，归档到根 decisions/", taskName))
}
```

**反例**——把 decisions 文件并进 `modifiedChildren`：

```go
// 错：modifiedChildren 的每一项被强制加 .specrune/tasks/ 前缀（store.go:1212）
//     → .specrune/tasks/.specrune/spec/decisions/xxx.md 不存在
//     → git pathspec 有一条不匹配就 fatal exit 128（store.go:1219）
autoCommitArchive(dirName, repoRoot, append(modifiedChildren, decisionFiles...), cfg)

// 对：走单独的 extraPaths 参数（store.go:1106 / :1217）
autoCommitArchive(dirName, repoRoot, modifiedChildren, decisionFiles, cfg)
```

**反例**——写 frontmatter：

```markdown
---
scope: backend
globs: ["core/**/*.go"]
---

# 决策记录：xxx
```

错在：`globs` 把这份**机器投影**接入自动注入，让它以「权威规范」的身份
进入**每个**会话（`decisionrecord.go:200-204`）。

**反例**——在 `.specrune/spec/decisions/` 分区下建一个 `index.md`「让它看起来规范一点」：

```text
错：IsIndex 判据是 Base == "index.md" → 被当作 Guidelines Index 列出，
    并产生虚假的 index-ref（decisionrecord.go:178-179）
对：不建。要列全部规范用 `specrune specs`
```

---

## 12. 必测项与断言点 {#test-assertions}

| 测试 | 断言点 | 文件 |
|---|---|---|
| 有备选段 | 落盘 + 两条 jsonl 有 spec 条目 → 落 `.specrune/spec/decisions/` | `decisionrecord_test.go` |
| **降级用例不关开关** | `TestArchiveTaskDegradesWhenNoSpecEntries` **刻意不设 `NoCommit`**（`decisionrecord_test.go:296-297` 注释明说「曾经这里是 `NoCommit: true`，**刻意不设**，因为那会与『层降级 + 自动提交』交叉成隐式耦合，覆盖不到且容易绿」） | 同上 |
| 层降级 | jsonl 零 spec 条目 → Warning 2 **且**文件落 `.specrune/spec/decisions/` **且进了提交** | 同上 |
| 缺决策段不阻断 | 只有备选段 → 落盘，正文**无** `## 决策` 段 | 同上 |
| 无备选段不落盘 | `ok = false` + Warning 1，归档仍完成 | 同上 |
| `task.json` 坏掉仍留痕 | 抽取在 `fileExists(taskJSON)` **之外** → 坏掉的任务仍有 decisions 文件 | 同上 |
| 不创建 index | `.specrune/spec/decisions/` 下**无** `index.md` | 同上 |
| 无 frontmatter | 首行是 `# 决策记录：`，**无** `---` | 同上 |
| 提交覆盖 | decisions 文件在 `git show --name-only` 里可见（`extraPaths` 生效） | 同上 |
| 豁免精确 | `speccheck` 对 `decisions/<name>.md` 豁免；**对** `<name>.md` / `mydecisions/<name>.md` **不豁免** | `decisionrecord_test.go:405` `TestCheckSpecRefsExemptsDecisionsOnly` |
| 豁免含 anchor-ref | 段级豁免**同时**覆盖 `anchor-ref`，不只是 path-ref | `decisionrecord_test.go:428` `TestCheckSpecRefsExemptsDecisionsFromAnchorRefs` |
| 同日重跑覆盖 | 同日两次归档 → **一个**文件，内容为第二版 | `decisionrecord_test.go` |

> **断言「产出物 X」的用例必须走完整提交路径**（`quality-guidelines.md` 已立）：
> 用 `NoCommit: true` 搭夹具**会把断言里最要紧的那一段静默清零**。
> 2026-10-05 实测就是这个坑——降级用例带 `NoCommit: true`，
> 于是「层降级 + 自动提交」这个**交叉格子零覆盖**。
> **判据**：夹具若关掉了某条路径的开关，而该路径正是被测行为的一部分，
> 这个用例就不覆盖它。要么另加一条不关开关的，要么在用例名/注释里写明它**刻意不覆盖什么**。

---

## 13. Wrong vs Correct：告警 ≠ 没有产出 {#warning-vs-output}

```go
// 错：把告警当成「没有产出」——降级路径成功写了文件、也发了告警，
//     于是产物被丢掉、文件永远留在工作区（2026-10-05 实录）
if len(warns) > 0 {
    res.Warnings = append(res.Warnings, warns...)
} else {
    decisionFiles = append(decisionFiles, rel)   // 只有「零告警」才收产物
}

// 对：判据取产物的实际返回值，告警只进 Warnings（store.go:1097-1103）
if recOK {
    if rel, werr := writeDecisionRecord(repoRoot, dirName, rec); werr != nil {
        res.Warnings = append(res.Warnings, werr.Error())     // Warning 3
    } else if rel != "" {
        decisionFiles = append(decisionFiles, rel)           // Warning 4 也照样收
    }
}
```

**判据**：任何「有 X 就当没有 Y」的写法都要拆开问——**X 与 Y 是正交维度吗？**
本仓已付出两次代价：一次是「有告警 = 没有产出」（本节），一次是
「可观测的抽取关在 `else` 分支里」（`error-handling.md` 降级可观测那条）。

---

## 14. 待裁决 {#open-questions}

| 项 | 现状 | 证据 |
|---|---|---|
| 同日重跑覆盖 | 不可恢复冲突 vs 可恢复失败的取舍已定，**但同日多任务同名会互相覆盖** | `decisionrecord.go:187` 用 `taskName` 而非任务 id |
| `.specrune/spec/decisions/` 分区名无注册 | 靠 `ListSpecs` 的 WalkDir 递归兜住 | `decisionrecord.go:25-29` |
| 层并列取字典序首 | 计数相同时的裁决靠 `sortedKeys` 的稳定性 | `decisionrecord.go:108-113` |

**本文件只记录，不裁决。** 新裁决走同一流程：先写进 `design.md`，
归档时自动投影到这里——**不要直接手改本文件下的 `.specrune/spec/decisions/`**（会破坏 req:backend/decision-writeback#projection-not-source-of-truth 的不变式）。