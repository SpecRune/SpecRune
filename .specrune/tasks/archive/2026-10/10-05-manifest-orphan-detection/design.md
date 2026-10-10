# 技术设计：清单与模板集的差集检测 + `.trellis/agents` 死资产

> 本文件是 R2「定性结论」的落点（prd 要求「在 PRD 或 design 里写下结论与依据」）。
> 归档时会被 `task archive` 抽成 `decisions/` 分区的一条投影，正文以本文件为准。

---

## R2 结论：判定为 (a) 遗留，条目已移除

`.trellis/.template-hashes.json` 里的 `.trellis/agents/{architect,check,implement,plan,research}.md`
五条，**判定为本工具从未分发的遗留条目**，不是漏实现的安装目标。处置：已从清单移除
（本文件提交同批，见 `.trellis/.template-hashes.json`）。

### 我核实过的依据

prd 给的默认倾向是 (a)，下列五项是我**亲自核实**的，不是复述 prd：

| 判据 | 核实方式 | 结果 |
|---|---|---|
| 无写入方，且历史上从未有过 | `git grep -l 'trellis/agents' $(git rev-list --all)` 扫全部历史 ref | 只命中 `lifecycle_test.go`（一条 `ShouldExcludeFromHash` 表格用例）。**任何版本的 Go 生产代码都没写过这个路径** |
| 无消费方 | 在 `core/**/*.ts` 里 grep `trellis.*agents\|agents.*trellis` | 0 命中。Pi 扩展只认 `.pi/agents/`（`extension.ts:1028-1031`），OpenCode 只认 `.opencode/agents/` |
| git 从未跟踪过这些文件 | `git ls-files -- .trellis/agents` → 空；`git log --all --name-status -- ':(glob).trellis/agents/*'` → 空（200+ ref 全扫） | 没有一个 commit 曾 add/remove/modify 过该目录下的文件 |
| 无规格背书 | 在 `docs/` 下 grep `trellis/agents` | 0 命中。`需求规格.md:12` 与 `:2694` 提的是 `.trellis/workflow/agents/`（多一层 `workflow/`），**是另一个路径** |
| 磁盘上不存在 | `Test-Path .trellis\agents` | False |

### prd 未指出的一点：这些条目是怎么进来的

这条比「判定为遗留」本身更重要，因为它把机制钉死在了一个具体位置上。

它们**不是**「本工具装过、后来停分发」的资产，而是被 `InitializeHashes` 的
**`.trellis/` 无差别递归扫描**扫进去的：

- `InitializeHashes`（`templatehash.go:282`）对整个 `.trellis/` 走 `collectHashableFiles`，
  除 `hashExcludePatterns` 命中的以外一律记哈希——**不看这个文件是谁写的**。
- `.trellis/agents/` 不在 `hashExcludePatterns` 里。这不是巧合，是被断言过的：
  `lifecycle_test.go:156` 明确断言 `ShouldExcludeFromHash(".trellis/agents/architect.md") == false`。
- 于是只要这些文件在 init 那一刻**碰巧躺在磁盘上**（本仓库的 `.trellis/` 在
  `139c889` 之前不受 git 跟踪，所以外部放置完全无痕），它们就被记成了「本工具写的」。

推论有两条，都影响 R1 的措辞与 uninstall 的安全性：

1. **这不是「曾分发、已停分发」**。所以 R1 的文案只能说「清单记录本工具管理过它、
   当前版本不再分发」，不能说「本工具曾经分发过」——后者对用户是假的。
2. **清单被扫进了本工具从没写过的文件**。这类条目比孤儿更危险：uninstall 按清单逐条
   unlink（`managedremoval.go:344`），一条错认的所有权就是一次误删的授权。

### 为什么 uninstall 不需要新增清理路径

prd (a) 要求「补 `uninstall` 的清理路径」。核实后结论是**已覆盖**，因此不新增代码，
只把依据记在这里：

- `ExecuteManagedRemovalPlan` 对清单每个键做 `os.Remove`（`managedremoval.go:426`），
  所以 `.trellis/agents/x.md` 哪怕在磁盘上存在也会被删；
- 且 `RemoveWorkflow` 恒为 true，`os.RemoveAll(.trellis/)` 整棵树都会被删
  （`managedremoval.go:440-447`）。

也就是说这两条路径都与「清单里有没有这条键」无关地覆盖了该目录。**新增清理逻辑只会
是重复实现。**

反过来，R1 刻意**不自动清理**差集条目（见下），因为在这里自动删条目 = 主动放弃一条
uninstall 的删除授权。

---

## R1 设计：差集检测

### 落点

`AnalyzeChanges` 新增第 6 个桶 `NoLongerDistributed`（状态 `no-longer-distributed`），
由 `collectUndistributed` 填充。要点：

- **它是唯一一个不来自 `templates` 的桶**。其余五个桶的元素都由模板集的 key 产生，
  所以差集方向必须单独算——被删掉的模板不在 `templates` 里，分类循环永远看不见它。
- **不动既有五个桶的消费方式**（prd「明确不做」第 1 条）。`cli/lifecycle.go` 里
  New / AutoUpdate / Conflict 三处写盘循环与 UserDeleted 的语义一字未改；
  `cmdUpdate` 的「已经是最新的」提前返回条件也没有把差集算进去（它不需要任何动作）。

### 三条排除项（缺一不可）

`collectUndistributed` 排除 `update.skip` 覆盖、**尚未执行**的迁移的 `from` 覆盖、受保护 /
刻意不进清单的路径。三者缺任一条，报告就变成噪声，而噪声的代价不是「多几行字」：

| 排除项 | 不排除会怎样 |
|---|---|
| `update.skip` | 调用方已用 skip 过滤过 `templates`，所以「被 skip」与「不再分发」在 map 里完全同形。用户每加一条 skip 就凭空多一批假警报 |
| **待执行**迁移的 `from` | 一条还没执行的迁移，其**源**本来就不在当前模板集里。报它是孤儿 = 叫用户去删掉 `--migrate` 马上要搬走的文件 |
| 受保护 / `hashExcludePatterns` | 按定义不是「本工具分发的资产」，混进来会把用户数据搅进清单差集 |

迁移根与剪枝保留规则 2 读**同一个** `pendingMigrationManifestRoots(cwd)`。两边各遍历一遍
`AllMigrations()` 看着无害，但任一侧漏掉 `safe-file-delete` 的 `From`，就会得到一个
自相矛盾的局面：剪枝刚保留的键，同一次运行里被报成孤儿。

### 一处必须写清：迁移的 `To` 不得豁免

初版把迁移的 `from` / `to` **都**塞进排除根，于是 `.agents/skills`（v0.1.1
`rename-dir` `.pi/skills` → `.agents/skills` 的 `To`）整棵共享技能树被**永久豁免**——
而那正是孤儿第一次发作（`specrune-channel`）的目录。排除项本意是保护「待执行的源」，
把已完成迁移的目标也一起豁免，等于在出事的路径上留了一个永远看不见的地方。

判据已在仓内：`AllMigrations` 的注释明写这条 rename-dir 靠 `CollectOrphanedMigrations`
（**源在、目标不在**）生效。所以「这条迁移是否已应用」落成可复用判定
`migrationApplied(cwd, item)`（判据：源还在不在，与 `CollectOrphanedMigrations` 同源），
只据此保留 `From`：

- 源还在 → 迁移待执行 → 豁免其 `From`（剪枝保留规则 2 的原意）；
- 源不在 → 迁移已执行 → `To` 就是受管文件的当前落位，不在模板集里 = **确实停分发**，
  必须被报出来、也被剪枝剪掉（一条我们自己都不再负责的文件却留着 uninstall 的
  unlink 授权，比孤儿本身更糟）。

实测（真实二进制 `update --dry-run`，`.agents/skills/zzz/SKILL.md` 塞进清单）：
修复前既不进差集报告、也不被剪枝；修复后被剪枝计入「已剪掉 1 条孤立条目」。

### 为什么只报告、不自动清理

清单是**所有权记录**（`templatehash.go` 包注释：「哪些文件是本工具写的」的唯一权威记录）。
删一条 = 宣称「这个文件我们不再负责」；而 orphan 文件可能仍在磁盘上、且可能已被用户改过。

- 自动删条目 → uninstall 不再 unlink 它，把隐形孤儿换成一个看得见却无人管的残留；
- 自动删文件 → 可能删掉用户的东西。

两者都不可逆。R1 的价值在于**让差集每次运行都被说出来**；处置留给人和 §37 的
`safe-file-delete`（那条路径的删除安全性由内容哈希白名单保证，恰恰是这里缺的东西）。

**范围限制（既有交互，非本任务引入）**：`cmdUpdate` 的顺序是**先剪枝、后分析**，
`hashes = prune.Hashes` 把剪枝结果喂给 `AnalyzeChanges`。剪枝规则 1 恒保留 `.trellis/`，
规则 2 保留待执行迁移的源，规则 3 剪掉其余——所以差集报告**只可能包含 `.trellis/` 的键**，
非 `.trellis/` 的键由剪枝自己的计数告知用户，并在非 dry-run 下被 persist（= 撤销 uninstall
的 unlink 授权，方向本身是安全的）。因此 §46.4 只能写「差集只报告、不写盘」，**不能**写
「差集条目不进任何写盘路径」——后者对非 `.trellis/` 的键是假的。**不调整这个顺序**：
那会牵动 uninstall 的安全边界，代价（一条错认的 unlink 授权）大于收益。

### R4 文案

`printChangeSummary` 里输出：

```
  清单登记为受管、当前版本不再分发：
    · .trellis/agents/architect.md
    （这些路径在清单里被记为受管，但当前版本的模板集合里没有它们。
      本次更新不写出、不删除，磁盘上的副本与清单条目都不受影响。）
```

- 刻意不复用 `✕`（那是「被你删除」的符号）与 `○`（「未变化/保留」），新用 `·`；
- 刻意不写「被你删除」——用户会去找一个自己没做过的操作；
- 括号里点明「磁盘上的副本不受本次更新影响」，避免被读成故障。

**措辞只陈述清单事实，不替清单断言所有权。** 这是本节最容易写错的一处，而错的
写法恰好就是初版：初版写了「本工具曾管理」/「曾由本工具写入并登记在清单里」，
而按上文「prd 未指出的一点」，`.trellis/agents` 那 5 条正是**工具从没写过**
的情形（被 `InitializeHashes` 的递归扫描扫进去的）。对那 5 条而言，「曾由本工具
写入」是假话，于是用户会去找一个自己没做过的写入操作——比原来的「被你删除」更糟。
两类来源不同，所以措辞必须是两类都为真的那句话：清单登记为受管、当前版本不再分发。

---

## R3 守护测试

`TestRepoManifestHasNoUndistributedEntries`：真实清单 × **真实模板集合**，差集必须为空。

为保证守卫守得住被守卫的代码，把模板集合的组装从 `cli` 包的 `collectUpdateTemplates`
搬进 `trellis.UpdateTemplateSet(cwd)`，守卫与 `cmdUpdate` 共用这一个函数。若守卫自己
重拼一份模板集合，两处迟早漂移——而漂移的后果恰好就是本缺陷本身。

`core/` 是独立 module，所以测试必然越出 module 边界读仓库根的清单。找不到清单时
`t.Skip` 而非失败：core/ 可能被单独取用，而恒红的测试会训练所有人忽略它。本仓库里
该路径恒定存在，CI（`task test`）恒定执行这条断言。

正向用例 `TestAnalyzeChangesReportsUndistributedPaths` 用合成夹具，并额外断言差集条目
**不出现在既有五桶中、且不带内容**——这两条正是「三向合并语义不变」的可执行形式。

---

## 备选方案

1. **把差集合并进 `UserDeleted` 桶**（改动最小）。否决：那条分支的语义是「用户删了，
   尊重删除」，差集是「我们不再分发」。混进去会让用户把自己的文件误认成被工具判死，
   直接违反 R4。
2. **自动清理差集条目**。否决：见上，删条目等于撤销 uninstall 的删除授权，且不可逆。
3. **改 `InitializeHashes`，只记模板集合认领的 `.trellis/` 文件**。这能根除本次这 5 条的
   成因，但仍**防不住**差集检测本身要防的那类事故（删掉一个模板 → 旧仓库的清单条目变成
   孤儿）。且会削弱三向合并：`.trellis/` 下用户改过的文件需要基线哈希才能识别，
   收窄扫描范围会让 `workflow.md` / `config.yaml` 的「用户改过」判定退化。不在本任务范围内。