# 存储与数据契约

> 覆盖两个存储世界：**只读兼容上游格式**与**自有 `.specrune/.state` 写命名空间**；以及原子写、
> 跨进程锁、清单剪枝与迁移。

## 核心契约：读兼容，写隔离 {#read-compat-write-isolation}

- **能读（只读不改）**：`.specrune/spec|tasks|workspace/`、`config.yaml`、`workflow.md`、
  `implement.jsonl` / `check.jsonl`、各宿主本地会话记录。读路径的 JS 语义判断必须 import
  `internal/jscompat`（req:core/jscompat-primitives#full-vs-simple-mapping）。
- **自写有两个命名空间，都在仓库内**：`.specrune/.state/`（快照、装配清单等可重建派生物）与
  `.specrune/.runtime/`（会话级活跃任务指针）。两者都在 `paths.go` 收敛，都被
  `hashExcludePatterns` 排除。不存在「跨仓库自写数据」这一类
  （req:engineering#runtime-directory-retired / req:architecture#injection-bridge-process-shape）。
  例外：`.specrune/.state/decisions/` 是只追加的语义判断审计记录
  （req:core/cli-command-surface#decide-contract），不可重建，首版不自动清理。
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
- **所有权由内核文件锁表达**（`core/internal/fslock`：Unix `flock`、Windows `LockFileEx`）：
  持锁进程退出（含被杀）即释放，没有过期锁、残留回收与接管。锁文件不删除——内核锁绑在这份
  文件上，删了再建就是另一把互不相知的锁；内容记录最后一次拿到锁的 pid 与时间，只供排障、
  不参与判定。手工删除锁文件或整目录清空 `.state/` 都会让两把锁互不相知，最坏多并发一轮、
  丢一份索引条目，不丢数据；整目录清空还会丢掉 `decisions/` 审计记录。
- **与消融的 fail-fast 不同，索引写是高频热路径**：被别的进程持有时按
  `snapshotIndexLockWait = 3s`、`snapshotIndexLockPoll = 2ms` 轮询重试，超时按 fail-soft 返回
  错误（调用方不阻断注入）。
- **非 busy 的加锁错误立即返回**（如文件系统不支持文件锁），不烧满 3 秒预算；调用方同样按
  fail-soft 处理。
- **持锁范围仅限「读 → 改 → 写」**：快照正文文件名唯一，不进锁。
- **锚点**：`TestSnapshotIndexConcurrentWriters`（真起两个实例并发写，断言不丢条目）、
  `TestSnapshotIndexLockIgnoresLegacyFile`（旧内容 / 任意 mtime 不阻碍获取）、
  `TestSnapshotIndexLockFailsSoftWhenBusy`（预算耗尽后返错且不执行回调）。

## 消融项目锁（`specrune/ablationstore.go`） {#ablation-lock}

消融是本工具唯一会**批量移动/删除用户文件**的操作，所以这把锁的失败方向是不对称的：
**误放并发**（两消融同时进入、后者覆盖前者的暂存区）远比**误挡**（用户多等一会儿）贵。
**凡是不确定，一律选挡住。**

- **所有权由内核文件锁表达**（`core/internal/fslock` 的 `TryLockExclusive` / `Unlock`：Unix
  `flock(LOCK_EX|LOCK_NB)`、Windows `LockFileEx`）：谁持有由内核记录，持锁进程退出（正常结束
  或被杀死）即释放，没有过期锁、残留回收、接管或 pid 存活探测。锁文件位于项目外的 state root
  （`<stateRoot>/<key>.lock`），**不删除**——删了再建就是另一把互不相知的锁；拿锁后写入的
  pid 与时间只供排障、不参与判定。拿锁前的内容（旧格式 pid/令牌、损坏内容、任意 mtime）与
  资格无关，不看内容直接加锁。
- **被占用立即返错**，不等待：「该项目已有另一个消融操作在进行中。」内核锁下锁文件内容只是
  最后一次持有者，不报 pid，避免把陈旧信息当成此刻的持有者。
- **拿不到锁就不开始消融**：文件系统不支持文件锁等非 busy 错误原样返回（同样挡住），**不得**
  退回 O_EXCL 之类的备用模型。
- **平台差异按文件后缀分，不在同一函数里按 `IsWindows()` 分支**，实现集中在
  `core/internal/fslock`：`lock_unix.go` 用 `flock`，`lock_windows.go` 用 `LockFileEx`；Windows
  侧锁范围落在文件正文之外（偏移 `0x7fffffff` 处 1 字节），持锁期间排障的人照常能读锁文件，
  代价是依赖锁文件长不到 2 GiB；描述符经 `f.SyscallConn().Control` 取，不用 `f.Fd()`（原因见
  req:core/ui-guidelines#scope-and-boundaries：经 `f.Fd()` 取描述符会让该文件未到期的 deadline
  失效）。
- **Windows 上的互斥必须有真覆盖**，不接受「该平台不成立就 `t.Skip`」。
- **锚点**：`TestAblationLockConcurrentAcquireOnlyOneWins`（并发抢同一把旧锁恰好一个成功）、
  `TestAblationLockReleasedWhenHolderKilled`（持锁进程被杀后立刻可拿，不等任何阈值）、
  `TestAblationLockIgnoresLegacyFile`（旧格式 / 损坏 / 任意 mtime 的锁文件不阻碍获取）、
  `TestAblationLockRejectsUnsupportedLockError`（不支持文件锁时拒绝开始）。

## SQLite：只读读取器 {#sqlite-reader}

**策略细节以 req:core/memory-guidelines#sqlite-reader 为准**（三条策略、Node 前提、指纹与
三轮流程、写禁令）——`mem` 是它的归属包，这里只留跨包的判断：

- **源库只读打开，禁止 `immutable=1`**：immutable 会静默忽略 WAL 返回陈旧快照；桥接用
  `node:sqlite` 的 `DatabaseSync({readOnly: true})` 打开源库。
- **永不写源库**：不加锁、不 checkpoint、不覆写；临时副本兜底（`openViaTempCopy`）只复制、
  绝不回写。
- **SQLite 引擎不编进 Go 二进制**：经内嵌 Node 脚本（`go:embed sqlite_bridge.mjs`，
  `node:sqlite` 行级桥接）执行，保住 `CGO_ENABLED=0` 静态交叉编译矩阵；SQLite 三宿主
  需要 PATH 上的 Node 22.13+，不可用时记 `sqlite-node-unavailable` 告警并跳过，五家 JSONL
  宿主不依赖 Node。上游手写的 1149 行解析器含 WAL 重放，真引擎天然满足前两条，
  第三条（快照自洽）用文件指纹补上。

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
  req:core/manifest-diff#manifest-diff-report-only 的 uninstall 安全边界更重要。
- **剪枝的告知必须逐条，不能只有计数。** 被剪掉的孤儿走不到差集报告，剪枝的报告是它们**唯一**
  的出口；剪枝又是写盘动作，只打「剪掉 N 条」等于一个看不见的写盘。
  `App.printPrunedManifestKeys` 是三处（`cmdUpdate` / `cmdUninstall` / `cmdAblate`）唯一的出口，
  标记与差集报告一致；剪枝在 ablate 是 `Persist=false`，那处的措辞必须保留「在内存里」。
- **迁移的 `From` 按前缀保留**（`pathUnderAnyRoot`：`key == root || HasPrefix(key, root+"/")`），
  **模板 `known` 键保持精确匹配**。两套放宽度不共用——精确匹配会让 `rename-dir` 迁移的目录键被
  当孤儿剪光，症状隔了几天才在 uninstall 时暴露，而清单证据已被自己删掉。

## 清单差集：机制侧 {#manifest-diff-mechanics}

差集的契约（双向覆盖、三类排除项、文案约束、守护测试）在 req:core/manifest-diff#manifest-diff；
本节只留与剪枝、认领门禁耦合的那部分。

- **`NoLongerDistributed` 是唯一不来自模板集合的桶**，必须单独计算；差集**只报告，不自动清理**
  （清单是所有权记录，删条目等于撤销 uninstall 的删除授权，req:core/manifest-diff#manifest-diff-report-only）。
- **差集 ≠ 孤儿。** 三类键必须排除：`update.skip`
  覆盖、**待执行**迁移的 `From` 覆盖（不豁免 `To`）、受保护 / `hashExcludePatterns` 路径，
  理由与判据见 req:core/manifest-diff#manifest-diff-exclusions。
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
- **平台安装面已删除（P5）。** `BuildStructuredFileSpecs` / `mixedOwnershipMerge` 随平台
  注册表一起下线；`UpdateTemplateSet` 现在只含 `.specrune/` 与（项目技能清单存在且
  `scope=project` 时的）`.agents/skills` 纯模板文件，没有「目标 = merge(当前磁盘)」这一档。
  宿主 settings / hooks 的键级合并归 `plugins/<host>` 的安装器，见
  req:guides/platform-registry#removed-install-layer。

**留下的教训**（对新增混合所有权文件的普遍约束）：目标内容必须从**当前磁盘
内容**出发做键级合并，不能拿出厂模板整份覆盖；合并不了（非法 JSON / 结构
不可控）时该路径不进模板集，本次不写不删；序列化形态必须与安装器逐字节
一致，否则「用户什么都没改」会被判成一次假升级。

## update 目标内容与认领门禁 {#update-target-claim-gate}

三条静默数据丢失路径的共同形态：`update` 把「出厂模板」当目标内容、把「用户改过的文件」当
模板升级。三处各修一半责任，任一处单独看都自洽。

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

### rename-dir 之后同批项的路径重写 {#rename-dir-batch-remap}

`ExecuteMigrations`（`core/internal/specrune/updater.go`）按 `SortMigrationsForExecution` 执行同一批迁移：
rename-dir 成功后，必须把**后续** Auto / Confirm 项的 `From` / `To` 按「旧前缀 → 新前缀」重写。
分类发生在执行前，看不见祖先目录已被搬走；不重写时后代项仍按旧路径 `os.Rename`，ENOENT 会中断整条
update（`.pi/skills → .agents/skills` 与 `.pi/skills/specrune-continue → …-next` 同批执行即此现场）。

- **按执行顺序累积，不取第一条命中。** A→B→C 链式搬迁里，A 下的项先改写成 B/…、再改写成 C/…；
  只应用一条会把它指向已经搬走的中间根。
- **「删源保目标」分支不产生重写。** 该分支没有把源搬到新根（源已删除），记录重写会把后续项错误地
  指向新根下的同名路径，把当前模板文件当成迁移源搬走。后续项源缺失按跳过处理，不中断 update。
- **执行前的源存在性检查只吞「不存在」。** `lstatIfPresent` 返回的其它错误（权限等）必须向上抛出，
  不能吞成跳过。

### 测试锚点

`assets_install_test.go` 的 `TestUpdateTemplateSetCoversCoreAssets` 锁「模板集合 =
核心安装产物」（技能全在、且不含任何平台落位）；`TestCoreManagedPaths` 锁受管面只剩
`.specrune/` 与 `.agents/skills`。`core/internal/specrune/lifecycle_test.go` 的
`TestExecuteMigrationsRenameDirReplacesStaleTarget` /
`TestExecuteMigrationsRenameDirPreservesModifiedSource` 锁 rename-dir 的保守路径；
`TestExecuteMigrationsRemapsPathsAfterRenameDir` /
`TestExecuteMigrationsRemapsChainedRenameDirs` /
`TestExecuteMigrationsDoesNotRewriteAfterSourceDeletion` 锁同批路径重写与删源分支不重写。
`core/internal/cli/lifecycle_test.go` 的 `TestUpdateRenameDirThenRenameKeepsUpdateAlive`
锁真实存量现场（目录迁移 + 后代改名同批）。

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

## 已退役：平台装配判定的双依据 {#platform-detection}
P5 之后 CLI 不再判定「哪些平台已装配」——平台安装层整体迁到 `plugins/`，`update` 的
模板集合包含 `.specrune/` 与项目技能清单存在且 `scope=project` 时的 `.agents/skills`，
不再按平台收窄或补齐。
`ConfiguredPlatforms` / `InstalledMarker` / `PlatformShared` 与各 adapter 的标记实现
一并删除（req:guides/platform-registry#removed-install-layer）。

**留下的教训**（对任何「目录内混有他人文件」的判定仍适用）：不要把「目录存在」当
所有权证据——claude、opencode、pi、codex 各宿主目录都是宿主自己会
创建的目录，判错方向是不对称的（判成「已装」会污染别人的目录）。删除面始终只认
清单登记过的具体路径。

## 附录

> 本节是来历、权衡与实测记录；判据与契约在正文，锚点位置未变。

### 已退役：混合所有权路径（目标 = merge(当前磁盘)） {#mixed-ownership-target}

P5 把平台安装层整体迁到 `plugins/`。Claude / Pi 的 settings.json 与 Codex hooks.json
不再由 CLI 写、也不由 `update` 纳管：CLI 的模板集合里没有任何
混合所有权路径，`BuildStructuredFileSpecs` / `mixedOwnershipMerge` /
`*UpdateTemplate` 已删除。键级合并与非数组容错的契约由各插件安装器维护，
见 `plugins/<host>/README.md` 与 req:guides/platform-registry#removed-install-layer。
Pi 的 settings.json 自任务 12-07-pi-installer-drop-settings 起连安装器也不写（宿主自动
发现扩展与 prompts），见 req:guides/platform-registry#pi-auto-discovery。

## 附录

> 本节是扫描判据的来历、措辞硬约束的实测理由与守护测试说明；结论已在正文，锚点未变。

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
（req:core/storage-guidelines#claim-gate-on-write）。

#### 对外措辞的三条硬约束

- **不得断言清单条目的所有权。** 说「本工具曾分发过」对「只是躺在盘上被扫进去」的那一类是
  **假话**（req:core/manifest-diff#manifest-diff-wording 第 4 条）。
- **`.specrune/` 侧剪枝条目的后果必须单独说。** 调用点自己的注记是「磁盘上的副本原地保留」，
  那句话对 `.specrune/` 侧条目是**假的**（它们照样被整树删掉/搬走）。实现是
  `core/internal/cli/lifecycle.go` 的 `App.printPrunedManifestKeys` 的 `pruneNotes`（按内外分两组措辞，各组只在非空时出现）。
- **措辞必须区分 uninstall 的「删」与 ablate 的「搬」。** ablate 把整棵 `.specrune/` 搬进恢复
  事务、restore 能搬回来；把可逆操作说成删除，会让用户放弃 ablate。

#### 守护测试读真实清单

`TestRepoManifestHasNoUntraceableEntries`（`manifestownership_test.go`）比对真实清单 ×
`UpdateTemplateSet`，差集非空即失败；`TestRepoManifestHasNoUndistributedEntries`
（`undistributed_test.go`）同理。合成夹具只证明夹具干净，证明不了「真实清单是干净的」。
