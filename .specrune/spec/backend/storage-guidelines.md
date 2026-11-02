# 存储与数据契约

> 覆盖两个存储世界：**只读兼容上游格式**与**自有 `.specrune/.state` 写命名空间**，以及
> 原子写、跨进程锁、清单剪枝与迁移、YAML 子集解析。

---

## 核心契约：读兼容，写隔离 {#read-compat-write-isolation}

- **能读（只读不改）**：`.specrune/spec|tasks|workspace/`、`config.yaml`、`workflow.md`、
  `implement.jsonl` / `check.jsonl`、各宿主本地会话记录。读路径的 JS 语义判断必须 import
  `internal/jscompat`（req:backend/jscompat-primitives#full-vs-simple-mapping）。
- **自写有两个命名空间，都在仓库内**：`.specrune/.state/`（快照、装配清单等可重建派生物）与
  `.specrune/.runtime/`（会话级活跃任务指针）。两者都在 `paths.go` 收敛，都被
  `hashExcludePatterns` 排除。不存在「跨仓库自写数据」这一类
  （req:engineering#runtime-directory-retired / req:architecture#injection-bridge-process-shape）。
- **「自写不进 `.specrune/spec/`」有例外**：`specrune init` 本就往 `.specrune/spec/` 写工具
  生成的 index 与指南模板。依据：① `ProtectedPaths`（`core/internal/specrune/manifestprune.go` 的同名变量）已把
  `.specrune/spec` 列为**用户数据**，模板更新与迁移都不得触碰；② `.specrune/spec/` 正是
  `specs` / `add-context` 的发现范围。**判据**：写进去的是「可重建的派生物」（缓存、快照 →
  `.state/`）还是「用户资产、且必须被检索到」（规范树 → 可写）。
- **上游文件的更替只走 `update` 的三向合并**，绝不直接覆写。

反例：为迁移省事直接写上游文件与字段——格式从此与上游 0.7.x 锁死，且 ablate（抹掉全部痕迹）
无法区分哪些文件是本工具写的。

## 原子写：替换语义，失败不销毁目标 {#atomic-write}

`WriteFileAtomic`（`core/internal/specrune/io.go`）是全仓写入热点：init / update / uninstall / ablate /
快照 / 任务工件都经它落盘。它用「临时文件 + `os.Rename`」实现——`os.Rename` 在两个平台上都是
替换语义（Unix 的 `rename(2)`；Windows 的 `syscall.Rename` 就是
`MoveFileEx(..., MOVEFILE_REPLACE_EXISTING)`），覆盖已存在目标即成功。

- **替换失败只清临时文件，绝不 `os.Remove` 目标。** 首次替换失败常见于目标被占用（杀毒/索引器/
  编辑器）、权限不足、跨卷——**这些恰恰说明目标存在且可能完好**。「先删目标再改名」会在二次
  失败时把完好内容永久销毁。
- **不给 `Remove` 加 `lstat` 条件判断**：目标「存在」正是最不能删的情形，条件判断救不了这条
  路径，还引入 TOCTOU。
- **不要自己拼 `windows.MoveFileEx`**：`os.Rename` 自带 Go 的 `\\?\` 长路径处理，裸
  `MoveFileEx` 反而会让 >MAX_PATH 的路径从可用变失败。
- **锚点**：`TestWriteFileAtomicReplaceFailureKeepsTarget`（构造可移植的替换失败，断言目标仍在、
  返回错误、临时文件被清理）。

## 快照索引的跨进程互斥 {#snapshot-index-lock}

快照索引的更新是 read-modify-write：`snapshotMu`（`specrune/snapshot.go`）只在**进程内**互斥，
两个 specrune 进程并发编译同一仓库时，后写者会覆盖前写者整份索引，丢掉 `Items` / `Latest`
条目——`Latest` 残留键的后果是「稳定性比较悄悄从头开始」的静默误判。

- **整段 read-modify-write 纳入跨进程互斥**（`withSnapshotIndexLock`），锁文件与索引同目录、
  名字带 `.lock` 后缀（`pruneSnapshotFiles` 只认快照文件后缀，不会误删它）。
- **沿用消融项目锁的纪律**（req:backend/storage-guidelines#ablation-lock：O_EXCL 建锁 + pid/令牌
  身份 + 年龄闸门），**不另造更弱的协议**。与消融的 fail-fast 不同，索引写是高频热路径，被活
  进程持有时短暂重试（`snapshotIndexLockWait = 3s`），超时按 fail-soft 返回错误。
- **残留阈值单列、比消融短**（`snapshotIndexLockStaleAge = 2 分钟` vs 消融 1 小时）：年龄只**挡**
  回收，它唯一决定的量是「崩溃后残留锁多久才能回收」。快照索引写是毫秒级，沿用 1 小时会让
  崩溃后最长一小时里每次写盘都空等 3 秒预算再失败。
- **持锁范围仅限「读 → 改 → 写」**：快照正文文件名唯一，不进锁。
- **锚点**：`TestSnapshotIndexConcurrentWriters`（真起两个实例并发写，断言不丢条目）。

## 消融项目锁（`specrune/ablationstore.go`） {#ablation-lock}

消融是本工具唯一会**批量移动/删除用户文件**的操作，所以这把锁的失败方向是不对称的：
**误放并发**（两消融同时进入、后者覆盖前者的暂存区）远比**误挡**（用户多等一会儿）贵。
**凡是不确定，一律选挡住。**

- **存活探测必须按平台分文件**，不得用 `IsWindows()` 在同一函数里分支：
  `processalive_windows.go` 走 `OpenProcess` + `WaitForSingleObject(0)`，
  `processalive_unix.go` 保留 `Signal(0)`，跨平台入口是 `pidAlive`。两者的信号语义不可通约——
  Windows 的 `os.Process.Signal` 只实现 `Kill`，`Signal(0)` 恒返 `EWINDOWS`。
- **Windows 侧不得回退到「退出码 == `STILL_ACTIVE`(259) 即视为存活」**。259 同时是合法退出码，
  撞上就不可区分，而这个误判的失败方向最坏：判成「还活着」时 `acquireAblationLock` 走持锁者
  存活那条分支、直接返错，压根到不了年龄闸门 → 这把锁被**永久**活锁。锚点：
  `TestPidAliveTreatsStillActiveExitCodeAsDead`（真起一个以 259 退出的进程）。
- **存活判定要求 pid 存活且身份一致，缺一不可**：锁文件除 pid 外还记一个进程身份令牌（启动
  时刻指纹，`processStartToken` 按平台分文件：linux 取 `/proc/<pid>/stat` 的 starttime、windows
  取 `GetProcessTimes` 的 CreationTime、其它平台返回空串）。只按 pid 判会被 pid 复用骗过。
- **令牌不可得一律按「持锁者还在」处理**：旧格式的锁、不支持令牌的平台、读不到当前指纹，三者
  都回到「凡是不确定，一律选挡住」。
- **解析必须同时容忍两种格式**（「pid + 令牌」与旧格式「只有 pid」）：否则一次升级就把所有
  **在用**的锁读成「读不出 pid」，报给用户的却是「崩溃残留」——归因全错。锚点：
  `TestAblationLockRefusesLegacyHolderWithoutToken`（旧格式 + 活 pid → 拒绝）。
- **回收 stale 锁要求两条同时成立**：存活探测判持锁者已死，**且**锁文件已老过
  `ablationLockStaleAge`（1 小时）。年龄只**挡**回收、从不**触发**回收——这让「一条运行很久的
  长消融被误判成 stale」在结构上不可能发生，同时在探测再次失效时仍不放并发。
- **年龄闸门顺带修掉一个竞态**：锁文件是 `O_EXCL` 创建后再写 pid，另一个进程可能读到尚未写完
  的空文件（读出空 → `holderPid` 为 0 → 跳过存活判定），或读到半个 pid；年龄闸门挡住了
  「读不出持锁者就删锁」。
- **「不回收」有两种事实、两种措辞**：年龄读不出来（`lockFileAge` 返回 `!ok`）与年龄不够老是
  不同的事，错误信息必须分开说——混成一句就会对用户谎报「才 0s 前创建」。
- **Windows 上的互斥必须有真覆盖**，不接受「该平台不成立就 `t.Skip`」——曾经正是靠两条
  `t.Skip` 让 `pidAlive` 恒为 false 的缺陷在 Windows 上长期隐形。

## SQLite：只读读取器 {#sqlite-reader}

**策略细节以 req:backend/memory-guidelines#sqlite-reader 为准**（三条策略、DSN 转义、指纹与
三轮流程、写禁令）——`mem` 是它的归属包，这里只留跨包的判断：

- **一律 `mode=ro`，禁止 `immutable=1`**：immutable 会静默忽略 WAL 返回陈旧快照。
- **永不写源库**：不加锁、不 checkpoint、不覆写；临时副本兜底（`openViaTempCopy`）只复制、
  绝不回写。
- **驱动是 `modernc.org/sqlite`（纯 Go，无 CGO）**，保住 `CGO_ENABLED=0` 静态交叉编译矩阵。
  上游手写的 1149 行解析器含 WAL 重放，真引擎天然满足前两条，第三条（快照自洽）用文件指纹补上。

## 清单剪枝与迁移 {#manifest-prune-migration}

**归属判据只有一个来源**：`core/internal/specrune/manifestprune.go` 的 `manifestWriteSources` = **分发资产登记表
`UpdateTemplateSet(cwd)` ∪ 尚未执行的迁移的源路径**。剪枝保留、对外措辞、守护测试三方都读它——
一个机制两处各写一遍，症状就是对同一个键给出相反结论。

- **剪枝与差集报告共用 `pendingMigrationManifestRoots(cwd)`**（一个机制两个消费者：「这个键
  是不是一条还没搬完的家」）。各自遍历一遍 `AllMigrations()` 时，任一侧漏掉 `safe-file-delete`
  的 `From`，就会让剪枝刚保留的键在同一次运行里被报成孤儿。
- **迁移豁免只认「尚未执行的源」，绝不认 `To`。** 判据是可复用判定 `migrationApplied`（源还在
  不在，与 `CollectOrphanedMigrations` 同源）。豁免 `To` 会在 `.agents/skills`（`rename-dir` 的
  目标）整棵树上开永久盲区，而那正是孤儿第一次发作的目录；迁移完成后 `To` 就是受管文件的当前
  落位，不在模板集合里就说明**确实停分发**，该被报出来、也该被剪掉。
- **剪枝的路径判据是「归属」，不是目录前缀。** `PruneOrphanManifestKeys`（`core/internal/specrune/manifestprune.go`）
  对每个键只问 `sources.traces(key)`：是就留，不是就剪——`.specrune/` 下的键同样适用。
  三向合并的基线（`config.yaml` / `workflow.md`）由「在模板集合里」这条正面判据保住；
  剪掉一条 `.specrune/` 下的键撤掉的只是「这是本工具生成的」这句声明，**文件照样会被整树处置**，
  不改变任何删除结果。
- **剪枝先于 `AnalyzeChanges`，所以差集报告只看得到模板集合内的键。** `cmdUpdate` 先剪枝
  （落盘）再分析，`hashes = prune.Hashes` 把剪枝结果喂给分析。于是「差集不进任何写盘路径」
  这句话**只对被保留的键成立**。不要为了「让报告覆盖更全」去调顺序：
  req:scope#manifest-diff-report-only 的 uninstall 安全边界更重要。
- **剪枝的告知必须逐条，不能只有计数。** 被剪掉的孤儿走不到差集报告，剪枝的报告是它们**唯一**
  的出口；剪枝又是写盘动作，只打「剪掉 N 条」等于一个看不见的写盘。
  `App.printPrunedManifestKeys` 是三处（`cmdUpdate` / `cmdUninstall` / `cmdAblate`）唯一的出口，
  标记与差集报告一致；剪枝在 ablate 是 `Persist=false`，那处的措辞必须保留「在内存里」。
- **迁移的 `From` 按前缀保留**（`pathUnderAnyRoot`：`key == root || HasPrefix(key, root+"/")`），
  **模板 `known` 键保持精确匹配**。两套放宽度不共用——精确匹配会让 `rename-dir` 迁移的目录键被
  当孤儿剪光，症状隔了几天才在 uninstall 时暴露，而清单证据已被自己删掉。

## 差集：清单有、模板集没有 {#manifest-diff}

**清单与模板集合的覆盖面必须一致。** `AnalyzeChanges` 的分类循环遍历的是模板集合的 key，所以
「清单有、模板集没有」的路径走不到任何分支——它对 update 完全隐形，直到 uninstall 按清单逐条
unlink 才第一次被碰到。

- **`NoLongerDistributed` 是唯一不来自模板集合的桶**，必须单独计算；差集**只报告，不自动清理**
  （清单是所有权记录，删条目等于撤销 uninstall 的删除授权，req:scope#manifest-diff-report-only）。
- **差集 ≠ 孤儿。** 三类键必须排除，理由见 req:scope#manifest-diff-exclusions：`update.skip`
  覆盖、**待执行**迁移的 `From` 覆盖（不豁免 `To`）、受保护 / `hashExcludePatterns` 路径。
- **`update` 的模板集合只有一处组装**：`specrune.UpdateTemplateSet(cwd)`（`core/internal/specrune/managedpaths.go`）。
  守护测试读真实清单 × **这个函数**，不另拼一份——两份模板集合漂移的后果恰好就是本缺陷本身。

### 清单归属：谁写的 {#manifest-ownership}

**`InitializeHashes`**（`core/internal/specrune/templatehash.go` 的 `InitializeHashesOptions`）对整个 `.specrune/` 走 `collectHashableFiles`
无差别递归扫描，从不问「谁写的」。于是用户自己放进 `.specrune/` 的文件会被登记成受管条目，而
清单本身无法回答「这个文件是我们写的吗」。实测一次 init 就能扫进多条：`hashExcludePatterns`
现含 `.state/` 与 `.runtime/`（注入快照、宿主会话票据）。

- **不用 `WriteRecorder.TrackedPaths`**：它是进程内的写入记录，init 一返回就不存在，而清单是
  跨进程、跨版本的数据文件。拿一个活不过一次调用的来源判定长期记录的归属，判据会在最需要它的
  那一刻是空的。
- **`BuildStructuredFileSpecs` 不是资产清单**：它按平台注册表逐项登记「混合所有权文件的擦除器
  规范」（当前三项：Pi 设置、Claude 设置、Codex hooks），照它判会把其余全部资产判成不可追溯。

`UpdateTemplateSet`（`core/internal/specrune/managedpaths.go`）对混合所有权路径的目标内容不是出厂模板，而是
「当前磁盘内容」过一遍键级合并（`mixedOwnershipMerge`，`:152`）。

#### 递归扫描保留，判据补在别处

`.specrune/` 的无差别递归扫描**故意保留**——但保住它的理由必须写准。

错的说法：「盲扫整体是三向合并的基线」。`AnalyzeChanges` 的分类循环只遍历 templates 的 key，
`.specrune/` 下不在模板集合里的键永远进不了三向合并。

对的理由：`InitializeHashes` 的 TrackedPaths 分支**显式跳过 `.specrune/`**，所以 `workflow.md` /
`config.yaml` 的清单条目**只可能**来自这次扫描，而这两条正是三向合并的基线（条目没了，用户改过
的 workflow.md 只能落 ChangeConflict 而非 ChangeAutoUpdate）。要保的是**这两个条目的存在**，
不是整棵树的扫描。

**`Merge`（重跑 init）侧不再盲扫**：未认领的路径要么被用户改过（认领门禁已拒收）、要么不是
我们的模板，重读磁盘写哈希只会把前者的改动刷成基线；历史条目由 `LoadHashes` 保留
（req:backend/storage-guidelines#claim-gate-on-write）。

#### 对外措辞的三条硬约束

- **不得断言清单条目的所有权。** 说「本工具曾分发过」对「只是躺在盘上被扫进去」的那一类是
  **假话**（req:scope#manifest-diff-wording 第 4 条）。
- **`.specrune/` 侧剪枝条目的后果必须单独说。** 调用点自己的注记是「磁盘上的副本原地保留」，
  那句话对 `.specrune/` 侧条目是**假的**（它们照样被整树删掉/搬走）。实现是
  `core/internal/cli/lifecycle.go` 的 `App.printPrunedManifestKeys` 的 `pruneNotes`（按内外分两组措辞，各组只在非空时出现）。
- **措辞必须区分 uninstall 的「删」与 ablate 的「搬」。** ablate 把整棵 `.specrune/` 搬进恢复
  事务、restore 能搬回来；把可逆操作说成删除，会让用户放弃 ablate。

#### 守护测试读真实清单

`TestRepoManifestHasNoUntraceableEntries`（`manifestownership_test.go`）比对真实清单 ×
`UpdateTemplateSet`，差集非空即失败；`TestRepoManifestHasNoUndistributedEntries`
（`undistributed_test.go`）同理。合成夹具只证明夹具干净，证明不了「真实清单是干净的」。

## update 目标内容与认领门禁 {#update-target-claim-gate}

三条静默数据丢失路径的共同形态：`update` 把「出厂模板」当目标内容、把「用户改过的文件」当
模板升级。三处各修一半责任，任一处单独看都自洽。

### 混合所有权路径：目标 = merge(当前磁盘) {#mixed-ownership-target}

三个宿主设置面（Claude / Pi 的 settings 与 Codex hooks）是用户与本工具**共写一份**的文件。

| 路径 | 合并函数 | 归属方 |
|---|---|---|
| `codexplatform.HooksPath` | `CodexHooksUpdateTemplate` | codex hooks |
| `ccplatform.SettingsPath` | `ClaudeSettingsUpdateTemplate` | cc hooks / env |
| `piplatform.SettingsPath` | `PiSettingsUpdateTemplate` | pi extensions / prompts |

- **合并不了 → 该路径不进模板集。** 非法 JSON，或 `hooks` / `env` / `extensions` / `prompts` 的
  结构不是我们能安全改写的形态时返回 `ok=false`，`UpdateTemplateSet` 直接 `continue`：本次
  update 对它**不写、不删**，磁盘原样保留。宁可少写，不可错删。
- **合并内核与 init 写盘同源。** 两个 `*UpdateTemplate*` 与 init 的 `mergeClaudeSettingsDoc` /
  `mergePiSettingsDoc` 共用同一个 `doc` 级内核，只有「读盘 + 是否落盘」的壳不同。各写一遍的症状
  就是 init 写出的字节和 update 期望的目标不一致，于是每次 update 都判出一次假升级。
- **序列化形态必须逐字节一致**：`json.MarshalIndent(doc, "", "  ")` + 末尾 `"\n"`，与 init 写盘
  完全相同。否则「用户什么都没改」也会因空白差异被判成 `AutoUpdate` 而白写一次。

### 认领门禁：写不出来就不登记 {#claim-gate-on-write}

`WriteRecorder.Record`（`core/internal/specrune/templatehash.go` 的 `collectHashableFiles`）只登记两种情形：

1. **真正写出**（`created` / `updated`）；
2. **跳过，但磁盘内容与本次目标逐字节相同**——纯模板文件即等于模板本身，混合所有权文件则是
   按当前磁盘合并后无需改动的那个结果。

内容不同 = 用户改过它，**不登记**。「文件已存在就重记哈希」会把用户的改动刷成基线，下一次
update 判成模板升级、静默覆盖——这是本组缺陷里最贵的一条。同理，`cc` / `pi` / `oc` / `assets`
的 `writeGenerated`、codex agents、`scaffold.go` 的写盘分支都走这条判据。

**重跑 init 的扫描收窄**：`Merge` 时 `.specrune/` 的递归扫描收窄到 `TrackedPaths` 命中的路径，
不再重读全部命中文件写哈希。

### rename-dir 迁移删源前的第二道闸

`applyRenameDir`（`core/internal/specrune/updater.go`）执行「目标已持有当前模板内容 ⇒ 删源保目标」之前，还要判
**源能不能删**：清单里有源条目时要求 `dirSafeToReplace`（`core/internal/specrune/updater.go` 的 `fileSafeToReplace`，源内每个文件都记过
且未被用户改动）；判据缺失时退回保守路径——把源搬进目标，保住用户改动，目标的内容本来就能由
模板重建。只判目标不判源，会在「目标恰好是当前模板、源被用户改过」时删掉用户的改动。

### 测试锚点

`ccplatform_install_test.go`、`piplatform_install_test.go`、`ocplatform_test.go`、
`assets_install_test.go` 锁认领门禁；`TestClaudeSettingsUpdateTemplateToleratesNonObjectArrayElements`
锁畸形数组元素下的不 panic（合并内核接进 `UpdateTemplateSet` 后，只读命令也会走它）；
`core/internal/specrune/lifecycle_test.go` 的 `TestExecuteMigrationsRenameDirReplacesStaleTarget` `TestExecuteMigrationsRenameDirPreservesModifiedSource` 锁 rename-dir 的
保守路径。

## YAML：自写子集解析器 {#yaml-parser}

`ParseYAMLSubset`（`core/internal/specrune/yaml.go`）。config.yaml 与 frontmatter 只用到注释、`key: value`
标量、缩进嵌套、块序列（`- item`）、内联序列（`[a, b]`）、单双引号字符串、布尔整数。

**不支持的形态明确报错而非静默出错**：多行标量（`|` / `>`）、锚点别名（`&` / `*`）、标签（`!!`）。

> **例外，别照注释写死**：`LoadUpdateSkipPaths`（`core/internal/specrune/updater.go` 的 `configLineIter`）只解析 `update.skip` 一节，
> 走的是通用解析器，而通用解析器**对标量锚点别名不报错**——它把 `&x 1` 与 `*x` 当字面量读进
> 结果。所以在 `update.skip` 里写这两个形态不会得到「明确报错」，会得到一条看起来像路径的字面量。

禁止引入第三方 YAML 库——`gopkg.in/yaml.v3` 维护不活跃，已裁决不用。

## 模板与清单的落盘格式 {#template-manifest-format}

- 模板内容有 hash 登记（`specrune/templatehash.go`，文件 `.template-hashes.json`，
  `hashesSchemaVersion = 2`），update 靠它做三向合并——改模板落盘格式先动这里。
- 新增落盘文件必须登记进清单（manifest），否则 uninstall / ablate 留孤儿。

## 清单读取的三态：不可用 ≠ 空 {#manifest-read-states}

清单有两个读者，对「读不到」的解释方向相反：**空清单对 uninstall 是安全信号**（没有
unlink 授权），**对 update / 装配判定是危险信号**（会被读成「本工具没装任何东西」）。
把它压成同一个空表，等于让危险的方向假扮成安全的方向。

契约：

1. `LoadManifest` 必须返回可观测的三态：`ManifestOK` / `ManifestAbsent`（文件不存在）/
   `ManifestCorrupt`（存在但 JSON 非法或 `__version != hashesSchemaVersion`）。
   「存在但解析不了」不得降级成「不存在」。
2. **消费者必须显式选择失效语义**，不得依赖空表：
   - uninstall / ablate：`Absent` / `Corrupt` 一律拒绝执行并要求先跑 `update`
     （现状已是此行为，见 `cmdUninstall` / `cmdAblate` 的空表闸门）；
   - update：`Corrupt` 下**不得**产生 `ChangeUserDeleted`——「清单登记过、磁盘没了」
     这个结论需要清单作为证据，清单不可用时没有证据。撞不上的文件进冲突队列（保守），
     磁盘上缺失的文件判 `New` 补齐；
   - `.specrune/workflow.md` 的改动判定（`workflowModified`）：三态下都是「没有基线
     ⇒ 不算改动」，与现状一致。
3. 旧扁平格式（无 `__version`）按 `Corrupt` 报，不再静默丢弃——它同样是「存在但不是
   我能懂的清单」，静默丢弃正是本缺陷的成因。
4. `update` 在 `Corrupt` 下重建清单前必须留下备份，并在输出中点明这件事；不给出提示的
   重建等于让用户无法解释随后出现的冲突队列。

## 平台装配判定的双依据 {#platform-detection}

「哪些平台已装配」的判据原先只有一条：清单里有该平台的模板键。这让**清单本身成为
装配状态的唯一存储**，于是清单缺条目就等于「平台没装」，连带的后果是 `UpdateTemplateSet`
把该平台的模板（含共享技能）整批排除，缺失文件永远补不回来。

契约：

1. 判据是**析取**：清单登记过该平台 **或** 该平台自己申报的**我方痕迹**存在
   （`InstalledMarker.InstalledByMarker`，各 adapter 在注册点实现）。
   - **为什么放弃裸目录判据**：`<project>/.claude/`、`<project>/.opencode/`、`<project>/.pi/`、
     `<project>/.codex/` 都是宿主自己
     与其它工具都会创建的目录。拿「目录存在」当装配证据，等于把别人的目录判成本工具的
     领地；而 `WriteFileAtomic` 会先 `MkdirAll` 目录，于是「判成已装」的净效果就是**在
     别人仓库里凭空建目录、铺配置**，不可逆。
   - 痕迹只用本工具独占的东西：命令文件的 `specrune-` 命名空间前缀（`--pi` / `--claude` 把
     前缀加在文件名上，`--opencode` 改用一个 `<project>/.opencode/commands/specrune/` 子目录
     作命名空间）、本工具写死的插件/扩展落位、用户 settings / hooks 里本工具专属的命令
     字符串（`HookCommand`、`specrune codex-hook`）、按 `Agents()` 登记名逐个查的 agent 落位。
   - **挂载配置本身不算痕迹**：`<project>/.pi/settings.json` 里的 `prompts` / `extensions`
     数组值是宿主约定俗成的路径写法，用户手工挂自己的目录可能写出同一个值。它们只在
     我方文件真的落在目标目录时才可能成立，而那时落位判据已命中，不必单列。把挂载当
     证据等于把误装重新引进来，只是概率更低。
2. **误判的失效方向是不对称的**：判成「已装」→ 污染别人的目录（不可逆）；判成「未装」→
   只是不自动补齐，显式 `init --<platform>` 即可恢复。所以痕迹判定一律容错为 false：
   目录不存在、文件读不到、JSON 非法都返回 false，不返回 error、不 panic、不写盘——
   装配判定不该因为一个坏文件让整个 update 失败。
3. **代价**：用户若把该平台的我方文件**全部**删光（命令、插件/扩展、hook 条目都清掉），
   痕迹消失，update 不再自动补回。这是有意接受的取舍——「他确实不想要了」比「他误删了
   想找回」更可能，且显式 `init --<platform>` 立即恢复。清单里仍登记过该平台的旧项目不受
   影响：清单判据优先于痕迹判据。
4. 共享技能根 `.agents/skills/` 归属 `PlatformShared`，只在「任一真实平台已装配」时纳入
   ——保持 req:backend/platform-registry 第 4 条不变。四个平台都没痕迹时它也不被认领，
   否则空仓库的 update 会往 `.agents/skills/` 铺技能。
5. **删除面不受影响**：`BuildManagedRemovalPlan` 仍只删清单里登记过的路径。装配判定
   只影响 update 会纳管哪些模板，不放宽 uninstall / ablate 的 unlink 授权。
6. 该判据必须只读磁盘与注册表，**不得读清单内容以外的进程内状态**——`UpdateTemplateSet`
   与剪枝守卫共用它，两处漂移的后果就是本缺陷本身。

锚点：`platform_marker_test.go`（空仓库不认领、只有他人内容不认领、每种痕迹单独认领、
清单有键无痕迹仍认领、空仓库模板集合无平台路径），各 adapter 的 `*InstalledByMarker`
测试（坏 JSON / 畸形数组元素容错）。
