# 清单与模板集合的差集

清单（`.specrune/.template-hashes.json`）说「这些文件归本工具管」，模板集合说「本版本还分发哪些」。
两边的覆盖面必须一致：对不上的那一部分必须被**报告**出来，而不是静默隐形。

## 差集：清单有、模板集没有 {#manifest-diff}

`AnalyzeChanges`（`core/internal/specrune/updater.go`）的分类循环遍历的是**模板集合的 key**，
所以「清单有、模板集没有」的路径走不到任何分支——它对 `update` 完全隐形，直到 `uninstall`
按清单逐条 unlink 才第一次被碰到。

`update` 的改动扫描必须覆盖**双向**差集：

| 方向 | 归属 | 判据 |
|---|---|---|
| 模板集有、清单没有 | `CollectUnchangedFileHashRepairs` | 已有（修错值 / 补缺失） |
| **清单有、模板集没有** | **`AnalyzeChanges` 的第 6 桶 `NoLongerDistributed`** | 本契约 |

`NoLongerDistributed` 是**唯一一个不来自模板集合的桶**——其余五桶的元素都由模板集的 key 产生，
所以这个方向只能单独算。

- 差集**只报告，不自动清理**，理由与执行顺序见 req:core/manifest-diff#manifest-diff-report-only。
- `update` 的模板集合只有一处组装：`specrune.UpdateTemplateSet(cwd)`（`core/internal/specrune/managedpaths.go`）。
  守护测试读真实清单 × **这个函数**，不另拼一份——两份模板集合漂移的后果恰好就是本缺陷本身。

## 三条排除项：缺一条，报告就变成噪声 {#manifest-diff-exclusions}

差集**不等于**孤儿。三类键必须排除，各自对应一类「看起来像孤儿、实际不是」：

| 排除项 | 判据 | 不排除的后果 |
|---|---|---|
| `update.skip` 覆盖 | `pathSkipped` | 调用方已用 skip 过滤过 `templates`，「被 skip」与「不再分发」在 map 里完全同形 → 用户每加一条 skip 就凭空多一批假警报 |
| **尚未执行**的迁移，其 `From` 覆盖 | `pathUnderAnyRoot(键, pendingMigrationManifestRoots(cwd))` | 一条**还没执行**的迁移，其源本来就不在当前模板集里 → 报它是孤儿 = 叫用户去删掉 update 马上要搬走的文件 |
| 受保护路径 / 刻意不进清单的路径 | `IsProtectedPath` / `ShouldExcludeFromHash` | 按定义不是「本工具分发的资产」→ 把用户数据搅进清单差集 |

**迁移的 `To` 绝不排除。** `To` 是迁移**完成后**受管文件的当前落位，它理应在模板集合里；
不在，就说明它确实已停分发，必须被报出来。把 `To` 也豁免会在 `.agents/skills`
（v0.1.1 `rename-dir` 的目标）整棵树上开一个**永久盲区**——而那正是孤儿第一次发作
（`specrune-channel`）的目录。排除项本意是保护「待执行的源」，把已完成迁移的目标一并豁免，
等于在出事的路径上留了一个永远看不见的地方。「这条迁移是否已应用」是可复用判定
（`migrationApplied`，判据：源还在不在，与 `CollectOrphanedMigrations` 同源）。

**排除项的来源必须唯一**：迁移根与剪枝保留规则 2（`PruneOrphanManifestKeys`）读**同一个**
`pendingMigrationManifestRoots(cwd)`。两边各遍历一遍 `AllMigrations()` 看着无害，但任一侧漏掉
`safe-file-delete` 的 `From`，就会得到自相矛盾的局面——剪枝刚保留的键，在同一次运行里被
报成孤儿。**报告与剪枝对同一个键给出相反结论，是本契约最该防的次生缺陷。**

## 只报告，不自动清理 {#manifest-diff-report-only}

差集**只报告**，本身不写盘：既不写出也不删除文件，也不被计入「已经是最新的」的提前返回条件。

理由是清单的语义：它是**所有权记录**（req:core/storage-guidelines#manifest-ownership）。
删一条 = 宣称「这个文件我们不再负责」，而孤儿文件可能仍在磁盘上、且可能已被用户改过。

- 自动删**条目** → `uninstall` 不再 unlink 它，把隐形孤儿换成一个看得见却无人管的残留；
- 自动删**文件** → 可能删掉用户的东西。

两者都不可逆。处置留给两条已有路径：人或 req:cli-commands#safe-file-delete 的
`safe-file-delete`——后者用**内容哈希白名单**保证删除安全，恰恰是这里缺的东西。

**但「差集不进任何写盘路径」这句话只对 `.specrune/` 成立，必须连同执行顺序一起记，否则是假话。**
`cmdUpdate` 的顺序是：**先剪枝（`PruneOrphanManifestKeys`，落盘）→ 后分析（`AnalyzeChanges`）**，
而 `hashes = prune.Hashes` 会把剪枝结果喂给分析。剪枝保留规则 1 恒保留 `.specrune/`，规则 2
保留待执行迁移的源，规则 3 剪掉其余——于是：

- `.specrune/` 下的差集键：剪枝保留 → 分析能看到 → 出现在本报告里，且清单条目确实不受影响；
- **非 `.specrune/`**、非待执行迁移的差集键：剪枝先剪掉，**在非 dry-run 下 persist 到
  `.template-hashes.json`**（dry-run 下只在内存里剪，不写盘），分析根本看不到它们。

所以本报告**只可能包含 `.specrune/` 的键**；其余键由**剪枝自己的逐条列表**告知用户——
同一个 `App.printPrunedManifestKeys` 在 update / uninstall / ablate 三处都把每条被剪掉的路径
打出来，标记与本报告的 `·` 相同。**只报计数（「剪掉 N 条」）不成立为「告知」**：那仍然把
「是哪一条」藏起来，用户既无法判断本工具是否误认了所有权，也无法自行处置；而剪枝是**写盘**
动作（撤销 uninstall 的 unlink 授权），一个看不见的写盘动作比不写更糟。

剪枝的波及面与逐条告知规则见 req:core/storage-guidelines#manifest-prune-migration。
**不调整剪枝与 `AnalyzeChanges` 的先后**——那会牵动本契约明写要守的 uninstall 安全边界，
把上述范围差异一次抹平，代价（一条错认的 unlink 授权）远大于收益。

## 报告文案必须说清「谁不再分发」 {#manifest-diff-wording}

```
  清单登记为受管、当前版本不再分发：
    · .specrune/agents/architect.md
    （这些路径在清单里被记为受管，但当前版本的模板集合里没有它们。
      本次更新不写出、不删除，磁盘上的副本与清单条目都不受影响。）
```

四条硬约束：

1. **不得复用 `✕`**（那是「被你删除」的符号）与 `○`（「未变化 / 保留」），新用 `·`；
2. **不得写成「被你删除」**——用户会去找一个自己没做过的操作；
3. **必须点明「磁盘上的副本不受本次更新影响」**，否则会被读成故障；
4. **不得替清单断言所有权**——文案只能说「清单登记为受管、当前版本不再分发」，
   不能说「本工具曾写入 / 曾分发」。两类条目来源不同：既有「本工具写过、后来停
   分发」的，也有 `InitializeHashes` 对 `.specrune/` 无差别递归扫描
   （`core/internal/specrune/templatehash.go`）扫进去的、**本工具从没写过**的
   （`.specrune/` 下 agents 目录那 5 条即属后者，见 index.md 疑似缺陷表）。对后者说
   「曾由本工具写入」是假话，用户会去找一个自己没做过的写入操作——比「被你删除」更糟。
   扫描侧的成因见 req:core/storage-guidelines#manifest-ownership。

## 守护测试：差集必须为空 {#manifest-diff-guard}

模板集合与清单条目的差集必须为空（或落在明确白名单内），把这类问题挡在 CI 而不是下一次
人工审计。守卫读**真实清单 × 真实模板集合**：孤儿两次都发生在本仓库自己的安装副本上，
合成夹具证明不了「真实清单里没有孤儿」（`TestRepoManifestHasNoUntraceableEntries`、
`TestRepoManifestHasNoUndistributedEntries`）。

为此 `update` 的模板集合组装从 `cli` 包搬进 `specrune.UpdateTemplateSet(cwd)`，守卫与
`cmdUpdate` 共用同一个函数——**守卫若自己重拼一份模板集合，两处迟早漂移，而漂移的后果
恰好就是本缺陷本身**。

## 不做 {#manifest-diff-not-done}

- **不改 `update` 的三向合并语义**：五个既有桶的分类与消费方式一字未改，差集是独立的新桶；
- **不自动清理**差集条目（req:core/manifest-diff#manifest-diff-report-only）；
- **不批量处理差集里的其它条目**——守护测试会把它们逐条列出来，但**逐条定性是独立决策**；
- 不清洗那批已在 v0.1.2 移除的 workflow agents 资产（它们有规格交代，见 req:scope#what-is-in-scope 墓碑）。

## 附录

> 本节是来历与实测记录；判据与契约在正文，锚点未变。

### 根因：`AnalyzeChanges` 只遍历本次模板集合的 key {#manifest-diff-root-cause}

一个记在 `.specrune/.template-hashes.json` 里、但已不在模板集合中的路径，于是：

- 走不到 `ChangeUserDeleted` 分支——那条分支要求路径**先**在 `templates` 里；
- 进不了任何一桶，因此不会被写盘、不被清理；
- **不会被报告**。

清单说「这个文件归本工具管」，而 update 的代码**永远不会来看它**。这类路径对
`specrune update` 完全隐形，直到 uninstall 按清单逐条 unlink 时才第一次被碰到。

**同一根因已经发作两次**，两次都是人工清理：

| # | 孤儿 | 发现方式 | 处置 |
|---|---|---|---|
| 1 | `.agents/skills/specrune-channel/` 6 个文件 | 人工审计 | 已手工删（`f128ae9` 删 core 资产时漏了安装副本） |
| 2 | `.specrune/agents/*.md` 5 条 | 2026-10-05 审计 | 正文移除清单条目（定性见任务 design.md） |

`specrune/workflowtemplates.go` 顶部那条既有注释（「必须**移除**哈希条目——否则 update 会静默地
把用户选定的变体覆盖回 native」）记的是同一个坑的**另一种**症状：那次是「错误覆盖」，
这次是「彻底隐形」。**同一根因，两种症状。**

### 为什么单独立一份文件

差集契约原先分居两处：策略（为什么必须报、排除什么、文案怎么说）在范围文件，
机制（怎么算、怎么剪枝）在存储约定里，两边互相 `req:` 指了四次。
一个主题两个权威，读的人要跳两次才能拼出「update 到底会不会报」。合并后同一主题只有一处描述：
范围文件只留一句范围声明，存储约定只留与剪枝、认领门禁耦合的那几条。
