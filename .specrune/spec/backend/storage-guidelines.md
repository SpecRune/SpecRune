# 存储与数据契约

> 覆盖两个存储世界：**只读兼容上游格式**与**自有 `.specrune/.state` 写命名空间**，
> 以及 SQLite 读取器、清单剪枝与 YAML 子集解析的约定。

---

## 核心契约：读兼容，写隔离 {#read-compat-write-isolation}

- **能读（只读不改）**：`.specrune/spec|tasks|workspace/`、`config.yaml`、
  `workflow.md`、`implement.jsonl` / `check.jsonl`、各宿主本地会话记录。
  上游是 Node 实现，磁盘格式由 JS 语义塑形——读路径的语义判断必须 import
  `internal/jscompat`（见 quality-guidelines.md 的铁律）。
- **自写（每仓库）**：统一进 `.specrune/.state/`（快照、索引、任务运行时状态、
  日志），写路径全部经 `trellis/paths.go` 收敛。整目录可删并自动重建。
- **「自写不进 `.specrune/spec/`」有例外，且依据是代码不是直觉**：`specrune init` 本就
  往 `.specrune/spec/` 写工具生成的 index 与指南模板。依据：
  ① `manifestprune.go` 的 `ProtectedPaths` 已把 `.specrune/spec` 列为**用户数据**，
  模板更新与迁移都不得触碰——它本来就是被保护的一等公民，不是「上游的地盘」；
  ② `.specrune/spec/` 正是 `specrune specs` / `add-context` 的发现范围。
  **判据**：写进去的东西是「可重建的派生物」（缓存、快照 → `.state/`）还是
  「用户资产、且必须被检索到」（规范树 → 可写）。派生物丢了能再生，规范树丢了
  就真的没了。混淆这两类是本节最常见的误读。
- ~~**自写（跨仓库）**：套接字、pid、令牌、注册表落用户级目录，不进任何仓库。~~
  **已随守护进程删除（2026-09-27）**——「跨仓库自写数据」这一整类不存在了：写路径只剩
  仓库内 `.specrune/.state/` 一层（req:engineering#runtime-directory-retired 墓碑 / req:architecture#injection-bridge-process-shape）。
  ~~外加 `.specrune/.runtime/` 下的缓存失效哨兵文件~~ **该哨兵也随 per-call 改写删除**
  （req:architecture#bridge-no-cache：无进程内缓存、无 TTL、无哨兵失效）。
  > **2026-10-05 修正**：本条上一版把哨兵文件列为**现存**的第二条写路径。
  > 实测 `rg "哨兵" core/internal -g '!*_test.go'` 的**全部命中都是注入哨兵注释**
  > （`trellis/context.go:186` 的 `InjectionSentinel`、`trellis/workflow.go:469-470`），
  > **没有任何缓存失效哨兵文件**。`directory-structure.md` 的运行时落盘表早已把它
  > 标为「已随 per-call 改写删除」，两处本该一致。
- **上游文件的更替只走 `update` 命令的三向合并**，绝不直接覆写。

反例（曾在评审中被否）：为迁移省事直接写上游文件与字段——格式从此与上游
0.7.x 锁死，且 ablate（抹掉全部痕迹）无法区分哪些文件是本工具写的。

## 原子写：替换语义，失败不销毁目标 {#atomic-write}

`WriteFileAtomic`（`trellis/io.go`）是全仓写入热点：init / update / uninstall /
ablate / 快照 / 任务工件都经它落盘。它用「临时文件 + 原子替换」实现，替换直接走
**`os.Rename`**——它在两个平台上都是替换语义（Unix 的 `rename(2)`；Windows 的
`syscall.Rename` 就是 `MoveFileEx(..., MOVEFILE_REPLACE_EXISTING)`），覆盖已存在
目标即成功。

- **替换失败只清临时文件，绝不 `os.Remove` 目标。** 首次替换失败的常见原因是
  目标被占用（杀毒/索引器/编辑器）、权限不足、跨卷——**这些恰恰说明目标存在且
  可能完好**。旧实现「先删目标再改名」会在二次失败时把完好内容永久销毁，与
  「一次截断的写入就是用户数据丢失」直接矛盾。
- **不给 `Remove` 加 `lstat` 条件判断**：目标「存在」正是最不能删的情形，条件
  判断救不了这条路径，还引入 TOCTOU。直接用 `os.Rename` 让删除动作根本不存在。
- **不要自己拼 `windows.MoveFileEx`**：`os.Rename` 自带 Go 的 `\\?\` 长路径处理，
  裸 `MoveFileEx` 反而会让 >MAX_PATH 的路径从可用变失败。旧实现「Windows 上
  rename 到已存在文件会失败」的前提**是错的**（实测覆盖已存在目标返回 `nil`），
  平台分支纯属多余。
- **锚点**：`TestWriteFileAtomicReplaceFailureKeepsTarget`（构造可移植的替换失败，
  断言目标仍在、返回错误、临时文件被清理）。

## 快照索引的跨进程互斥 {#snapshot-index-lock}

`.specrune/.state/snapshots/index.json` 的更新是 read-modify-write：`snapshotMu`
（`trellis/snapshot.go`）只在**进程内**互斥，两个 specrune 进程并发编译同一仓库时，
后写者会覆盖前写者整份索引，丢掉 `Items`/`Latest` 条目——`Latest` 残留键的后果是
「稳定性比较悄悄从头开始」的静默误判。

- **整段 read-modify-write 纳入跨进程互斥**（`withSnapshotIndexLock`），锁文件
  `.state/snapshots/index.json.lock`。
- **沿用消融项目锁的纪律**（req:backend/storage-guidelines#ablation-lock：O_EXCL 建锁 +
  pid/令牌身份 + 年龄闸门），**不另造更弱的协议**。与消融的 fail-fast 不同，索引写
  是高频热路径，被活进程持有时短暂重试（有界），超时按 fail-soft 返回错误。
- **残留阈值单列、比消融短**（`snapshotIndexLockStaleAge = 2 分钟`）：年龄只**挡**
  回收，它唯一决定的量是「崩溃后残留锁多久才能回收」。消融的正常时长是分钟级，
  故取 1 小时；快照索引写是毫秒级，沿用 1 小时会让崩溃后最长一小时里每次写盘都
  空等 2 秒预算再失败。2 分钟相对正常持锁时长仍有百倍余量，且存活探测正常时
  永远轮不到年龄触发回收。
- **持锁范围仅限「读 → 改 → 写」**：快照正文文件名唯一，不进锁。
- **锚点**：`TestSnapshotIndexConcurrentWriters`（真起两个实例并发写，断言不丢条目）。

## 消融项目锁（`trellis/ablationstore.go`） {#ablation-lock}

消融是本工具唯一会**批量移动/删除用户文件**的操作，所以这把锁的失败方向是
不对称的：**误放并发**（两消融同时进入、后者覆盖前者的暂存区）远比
**误挡**（用户多等一会儿）贵。凡是不确定，一律选挡住。

- **存活探测必须按平台分文件**，不得用 `IsWindows()` 在同一函数里分支：
  `processalive_windows.go` 走 `OpenProcess` + `WaitForSingleObject(0)`，
  `processalive_unix.go` 保留 `Signal(0)`，跨平台入口是 `pidAlive`。
  理由是两者的信号语义不可通约——Windows 的 `os.Process.Signal` 只实现
  `Kill`，`Signal(0)` 恒返 `EWINDOWS`，把它写成同一个函数里的一个分支，
  只会让错探针在两个平台各留一份、看起来像「两边都处理了」。
- **Windows 侧不得回退到「退出码 == `STILL_ACTIVE`(259) 即视为存活」**。
  259 同时是合法退出码，撞上就不可区分，而**这个误判的失败方向最坏**：判成
  「还活着」时 `acquireAblationLock` 走的是持锁者存活那条分支、直接返错，
  压根到不了年龄闸门 → 这把锁被**永久**活锁，正是 `pidAlive` 存在要消灭的
  那种活锁。句柄的信号状态无此歧义。锚点：
  `TestPidAliveTreatsStillActiveExitCodeAsDead`（真起一个以 259 退出的进程）。
- **存活判定要求 pid 存活且身份一致，缺一不可**：锁文件除 pid 外还记一个进程
  身份令牌（启动时刻指纹，`processStartToken` 按平台分文件：linux 取
  `/proc/<pid>/stat` 的 starttime、windows 取 `GetProcessTimes` 的 CreationTime、
  其它平台返回空串）。只按 pid 判会被 pid 复用骗过——持锁者崩溃后系统把 pid
  回收给一个无关的活进程，锁就被**永久**判成在用，正是上一条那个最坏失败方向
  的另一种形态。令牌让「同一个 pid」不再等于「同一个进程」。
- **令牌不可得一律按「持锁者还在」处理**：旧格式的锁、不支持令牌的平台、
  读不到当前指纹，三者都回到本节开头那条「凡是不确定，一律选挡住」。判据是
  失败方向——误放并发的代价远高于误挡，所以宁可停在「可能有人在跑」。
- **解析必须同时容忍两种格式**（「pid + 令牌」与旧格式的「只有 pid」）：
  否则一次升级就把所有**在用**的锁读成「读不出 pid」，锁虽仍被年龄闸门挡住，
  报给用户的却是「崩溃残留」——归因全错，还要白等一小时的阈值。锚点：
  `TestAblationLockRefusesLegacyHolderWithoutToken`（旧格式 + 活 pid → 拒绝）。
- **回收 stale 锁要求两条同时成立**：存活探测判持锁者已死，**且**锁文件
  已老过 `ablationLockStaleAge`。年龄只**挡**回收、从不**触发**回收——
  这一条是不变量而非实现细节：它让「一条运行很久的长消融被误判成 stale」
  在结构上不可能发生，同时在探测再次失效时仍不放并发。
- **阈值宁宽勿窄**，但要说明量级：取 1 小时是因为一次消融正常在秒级到分钟级
  收敛，1 小时有十倍以上余量；崩溃之后最坏只多挡一小时，不会把项目永久锁死。
- **年龄闸门顺带修掉一个竞态**：锁文件是 `O_EXCL` 创建后再写 pid，另一个
  进程可能读到尚未写完的空文件（读出空 → `holderPid` 为 0 → 跳过存活判定），
  或读到半个 pid；年龄闸门挡住了「读不出持锁者就删锁」。读出半个 pid 时若那串
  数字碰巧是个活着的 pid，失败方向同样是「挡住」而非「放并发」，且持锁者自己
  退出时会删掉锁，所以这一支自愈。
- **「不回收」有两种事实、两种措辞**：年龄读不出来（`lockFileAge` 返回
  `!ok`）与年龄不够老是不同的事，错误信息必须分开说——混成一句就会对用户谎报
  「才 0s 前创建」。两者都**不**回收（`!ok` 时年龄按不可信处理）。
- **Windows 上的互斥必须有真覆盖**，不接受「该平台不成立就 `t.Skip`」——
  曾经正是靠两条 `t.Skip` 让 `pidAlive` 恒为 false 的缺陷在 Windows 上长期
  隐形（记录在案的经过见 [index.md](./index.md) 疑似缺陷表）。

## SQLite：只读读取器（`internal/mem/sqlite.go`） {#sqlite-reader}

**策略细节以 [memory-guidelines.md](./memory-guidelines.md) §5 为准**
（三条策略、DSN 转义、指纹与三轮流程、写禁令）——`mem` 是它的归属包，
这里只留跨包的判断。

- **一律 `mode=ro`，禁止 `immutable=1`**：immutable 会静默忽略 WAL 返回陈旧快照
  （实测：同一时刻 `mode=ro` 读到 2 行，`immutable=1` 直接报「表不存在」）。
- **永不写源库**：不加锁、不 checkpoint、不覆写；临时副本兜底
  （`openViaTempCopy`）只复制、绝不回写。
- **驱动是 `modernc.org/sqlite`（纯 Go，无 CGO）**，保住 `CGO_ENABLED=0`
  静态交叉编译矩阵。换成现代驱动是刻意决定：上游手写的 1149 行文件格式解析器
  含 WAL 重放，真引擎天然满足前两条，第三条（快照自洽）用文件指纹补上。

> **2026-10-05 去重**：本节原先自带一份三条策略的完整复述，与
> `memory-guidelines.md` §5 内容重叠。**归属包是 `mem`**，规范只留一份；
> 跨包读者从本节跳过去。留在这里的唯一独有事实是驱动选型与 CGO 约束。

## 清单剪枝与迁移（`trellis/manifestprune.go`、`trellis/rename.go`） {#manifest-prune-migration}

- **迁移的 `From` / `To` 按前缀保留**（`key == root || strings.HasPrefix(key, root+"/")`）；
  **模板 `known` 键保持精确匹配**。两套放宽度不共用——2026-09-24 的教训：
  精确匹配让 `rename-dir` 迁移的目录键被当孤儿剪光，症状隔了几天才在
  uninstall 时暴露，而清单证据已被自己删掉。
- 剪枝跑在 update / uninstall 的自愈阶段，症状与原因往往隔着多次执行——
  改剪枝逻辑必须带对照断言测试。
- **剪枝与差集报告必须共用 `pendingMigrationManifestRoots(cwd)`**（一个机制两个消费者：
  「这个键是不是一条还没搬完的家」）。各自遍历一遍 `AllMigrations()` 时，任一侧漏掉
  `safe-file-delete` 的 `From`，就会让剪枝刚保留的键在同一次运行里被报成孤儿——
  **对同一个键给出相反结论，比两个方向都缺更糟**。
- **迁移豁免只认「尚未执行的源」，绝不认 `To`。** 判据是可复用判定 `migrationApplied`
  （源还在不在，与 `CollectOrphanedMigrations` 同源）。豁免 `To` 会在
  `.agents/skills`（v0.1.1 `rename-dir` 的目标）整棵树上开永久盲区，而那正是孤儿
  第一次发作的目录；迁移完成后 `To` 就是受管文件的当前落位，不在模板集合里就说明
  **确实停分发**，该被报出来、也该被剪掉（一条自己都不再负责的文件却留着 uninstall
  的 unlink 授权，比孤儿本身更糟）。
- **剪枝先于 `AnalyzeChanges`，所以差集报告只看得到 `.specrune/` 的键。** `cmdUpdate`
  先剪枝（落盘）再分析，`hashes = prune.Hashes` 把剪枝结果喂给分析；剪枝规则 1 恒保留
  `.specrune/`。于是「差集不进任何写盘路径」这句话**只对 `.specrune/` 成立**——非
  `.specrune/` 的键被剪枝 persist 掉（撤销 uninstall 的 unlink 授权，方向安全）。
  这是既有交互，不要为了「让报告覆盖更全」去调顺序：req:scope#manifest-diff-report-only 的 uninstall 安全边界比那点
  覆盖面重要。
- **剪枝的告知必须逐条，不能只有计数。** 非 `.specrune/` 的孤儿走不到差集报告，剪枝的报告
  是它们**唯一**的出口；剪枝又是写盘动作，所以只打「剪掉 N 条」等于一个看不见的写盘。
  `App.printPrunedManifestKeys` 是三处（`cmdUpdate` / `cmdUninstall` / `cmdAblate`）唯一的
  出口，标记 `·` 与差集报告一致；剪枝在 ablate 是 `Persist=false`，所以那处的措辞必须
  保留「在内存里」。

## 差集：清单有、模板集没有（`trellis/updater.go`） {#manifest-diff}

**清单与模板集合的覆盖面必须一致。** `AnalyzeChanges` 的分类循环遍历的是模板集合的
key，所以「清单有、模板集没有」的路径走不到任何分支——它对 update 完全隐形，直到
uninstall 按清单逐条 unlink 才第一次被碰到。该缺陷已发作两次（`specrune-channel` 孤儿、
`.specrune/` 下 agents 目录的 5 条死清单条目——该目录磁盘上不存在，故此处刻意不写
完整路径，否则 speccheck 会把不存在的反引号路径判为悬空引用），两次都靠人工审计发现。

- **`NoLongerDistributed` 是唯一不来自模板集合的桶**，必须单独计算；差集**只报告，
  不自动清理**（清单是所有权记录，删条目等于撤销 uninstall 的删除授权，req:scope#manifest-diff-report-only）。
- **差集 ≠ 孤儿。** 三类键必须排除，理由与后果见 req:scope#manifest-diff-exclusions：`update.skip` 覆盖、
  **待执行**迁移的 `from` 覆盖（不豁免 `to`，见上）、受保护 / `hashExcludePatterns` 路径。
- **`update` 的模板集合只有一处组装**：`trellis.UpdateTemplateSet(cwd)`。守护测试
  （差集必须为空）读真实清单 × **这个函数**，不另拼一份——两份模板集合漂移的后果
  恰好就是本缺陷本身。

### 清单归属：判据、边界与对外措辞（2026-10-06 定案）

**本节此前记的是一条「疑似缺陷」，2026-10-06 已定案落地；下面是契约本身。**
降级理由必须一并记住，否则下一个读者会以为这里还留着一个更大的风险：
原表述是「一条清单条目 = 一次常驻 unlink 授权，故可能有权删除本工具从没写过的
用户文件」。**那个前提不成立**——`BuildManagedRemovalPlan` 恒设
`RemoveWorkflow: true`，`ExecuteManagedRemovalPlan` 据此 `os.RemoveAll` 整个
`.specrune/`；ablate 同样无条件整树处置。`.specrune/` 下任何文件**在不在清单都会
被删**，清单条目并未带来额外删除权。原表述引用的证据（本仓库清单里那几条
agents 目录条目，位于 `.specrune/` 之下）也早已不存在：该目录磁盘上无、git 未跟踪，
清单里 0 条。

真实存在、也确实被修掉的两个问题：

1. **清单认不出归属。** `InitializeHashes`（`core/internal/trellis/templatehash.go`）
   对整个 `.specrune/` 走 `collectHashableFiles` 无差别递归扫描，从不问「谁写的」。
   于是用户自己放进 `.specrune/` 的文件会被登记成受管条目，而清单本身无法回答
   「这个文件是我们写的吗」。实测一次 init 就能扫进多条：`hashExcludePatterns`
   原先不含 `.state/` 与 `.runtime/`（注入快照、宿主会话票据），7 条里 3 条。
2. **dry-run 措辞误导。** 卸载计划把那种文件列成「将删除」，读起来像是本工具生成的。

#### 归属判据只有一个来源

`core/internal/trellis/manifestprune.go` 的 `manifestWriteSources` 是判据的**唯一**
形态：**分发资产登记表 `UpdateTemplateSet(cwd)` ∪ 尚未执行的迁移的源路径**。
剪枝保留、对外措辞、守护测试三方都读它——一个机制两处各写一遍，症状就是对同一个
键给出相反结论（与 `pendingMigrationManifestRoots` 是同一条纪律）。

- **不用 `WriteRecorder.TrackedPaths`**：它是进程内的写入记录，init 一返回就不存在，
  而清单是跨进程、跨版本的数据文件。拿一个活不过一次调用的来源去判定长期记录的归属，
  判据会在最需要它的那一时刻是空的。
- **不用 `BuildStructuredFileSpecs`**：它只登记 `.pi/settings.json` 一个条目——那是
  「混合所有权文件的擦除器注册表」，不是资产清单。照它判会把其余全部资产判成不可追溯。

#### 递归扫描保留，判据补在别处

`.specrune/` 的无差别递归扫描**故意保留**——但保住它的理由必须写准，写错会让下一个
读者顺着错的前提把豁免区重新扩大。

错的说法：「盲扫整体是三向合并的基线」。`AnalyzeChanges` 的分类循环只遍历 templates
的 key，`.specrune/` 下不在模板集合里的键永远进不了三向合并。

对的理由：`InitializeHashes` 的 TrackedPaths 分支显式跳过 `.specrune/`，所以
`workflow.md` / `config.yaml` 的清单条目**只可能**来自这次扫描，而这两条正是三向合并
的基线（条目没了，用户改过的 workflow.md 只能落 ChangeConflict 而非 ChangeAutoUpdate）。
要保的是**这两个条目的存在**，不是整棵树的扫描。

**2026-10-11 起这条论证已经收窄**：`Merge`（重跑 init）侧不再盲扫，那两个条目改由「合并
已有清单」保住（req:backend/storage-guidelines#claim-gate-on-write）。盲扫**本身不是基线**，
别再拿「保住基线」当保留无差别递归扫描的理由——真正的理由是上面那条。

真正补上的不是「别扫」，而是「谁写的」这个缺失的答案。

#### 剪枝规则 1 从「`.specrune/` 恒保留」收窄为「按归属判」

原规则「`.specrune/` 下的条目恒保留」，注释的理由是「update 靠它做三向合并」。这个
前提经不起推敲：`AnalyzeChanges` 的分类循环遍历的是**模板集合的 key**，而
`UpdateTemplateSet` 在 `.specrune/` 侧只有 `config.yaml` 与 `workflow.md`；一条不在
模板集合里的键永远进不了三向合并，被剪掉不损失任何合并精度。

所以 `.specrune/` 不再是豁免区。剪掉一条 `.specrune/` 下的键，撤掉的只是「这是本工具
生成的」这句声明——**文件照样会被整树处置**，这不改变任何删除结果。三向合并的基线
（`config.yaml` / `workflow.md`）由「在模板集合里」这条正面判据保住，不再依赖目录前缀。

#### 对外措辞的三条硬约束

- **不得断言清单条目的所有权。** 说「本工具曾分发过」对「只是躺在盘上被扫进去」的
  那一类是**假话**（req:scope#manifest-diff-wording 第 4 条）。
- **`.specrune/` 侧剪枝条目的后果必须单独说。** 调用点自己的注记是「磁盘上的副本原地
  保留」，那句话对 `.specrune/` 侧条目是**假的**（它们照样被整树删掉/搬走）。用户读
  dry-run 正是为了判断「哪些东西我得先抢救」，一句假话足以让他错过唯一一次警告。
  实现是 `core/internal/cli/lifecycle.go` 的 `pruneNotes`（按 `.specrune/` 内外分两组
  组措辞，各组只在非空时出现）。
- **措辞必须区分 uninstall 的「删」与 ablate 的「搬」。** ablate 把整棵 `.specrune/`
  搬进恢复事务、restore 能搬回来；把可逆操作说成删除，会让用户放弃 ablate。

#### 守护测试读真实清单

`core/internal/trellis/manifestownership_test.go` 的
`TestRepoManifestHasNoUntraceableEntries` 比对真实清单 × `UpdateTemplateSet`，差集非空
即失败。与差集守护（`TestRepoManifestHasNoUndistributedEntries`）同理：合成夹具只证明
夹具干净，证明不了「真实清单是干净的」。反向验证（塞一条不可追溯条目进清单必红）是
这条测试有效的前提。


## update 目标内容与认领门禁：用户配置默认不被覆盖 {#update-target-claim-gate}

**2026-10-11 修掉的三条静默数据丢失路径**，共同形态是：`update` 把「出厂模板」当目标内容、
把「用户改过的文件」当模板升级。三处各修一半责任，任一处单独看都自洽。

#### 混合所有权路径：目标 = merge(当前磁盘) {#mixed-ownership-target}

`<项目根>/.claude/settings.json`、`<项目根>/.pi/settings.json`、codex hooks 是用户与本工具
**共写一份**的文件。
`UpdateTemplateSet`（`core/internal/trellis/managedpaths.go`）对它们的目标内容不是出厂模板，
而是「当前磁盘内容」过一遍键级合并：

| 路径 | 合并函数 | 归属方 |
|---|---|---|
| `codexplatform.HooksPath` | `CodexHooksUpdateTemplate` | codex hooks |
| `ccplatform.SettingsPath` | `ClaudeSettingsUpdateTemplate` | cc hooks / env |
| `piplatform.SettingsPath` | `PiSettingsUpdateTemplate` | pi extensions / prompts |

- **合并不了 → 该路径不进模板集。** 非法 JSON，或 `hooks` / `env` / `extensions` / `prompts`
  的结构不是我们能安全改写的形态时返回 `ok=false`，`UpdateTemplateSet` 直接 `continue`：
  本次 update 对它**不写、不删**，磁盘原样保留。代价是本轮静默放过它，换来的是绝不用模板
  盖掉用户数据——与 req:scope#manifest-diff-report-only 同一条纪律（宁可少写，不可错删）。
- **合并内核与 init 写盘同源。** 两个 `*UpdateTemplate*` 与 init 的 `mergeClaudeSettingsDoc` /
  `mergePiSettingsDoc` 共用同一个 `doc` 级内核，只有「读盘 + 是否落盘」的壳不同。各写一遍的
  症状就是 init 写出的字节和 update 期望的目标不一致，于是每次 update 都判出一次假升级。
- **序列化形态必须逐字节一致**：`json.MarshalIndent(doc, "", "  ")` + 末尾 `"\n"`，与 init
  写盘完全相同。否则「用户什么都没改」也会因空白差异被判成 `AutoUpdate` 而白写一次。

#### 认领门禁：写不出来就不登记 {#claim-gate-on-write}

`WriteRecorder.Record`（`core/internal/trellis/templatehash.go`）只登记两种情形：

1. **真正写出**（`created` / `updated`）；
2. **跳过，但磁盘内容与本次目标逐字节相同**——纯模板文件即等于模板本身，混合所有权文件则
   是按当前磁盘合并后无需改动的那个结果。

内容不同 = 用户改过它，**不登记**。旧行为「文件已存在就重记哈希」把用户的改动刷成基线，下
一次 update 判成模板升级、静默覆盖——这是本组缺陷里最贵的一条。同理，`cc` / `pi` / `oc` /
`assets` 的 `writeGenerated`、codex agents、`scaffold.go` 的写盘分支都改走这条判据；
codex 侧原来的 `owned || hash == template` 里的 `owned` 会因「文件早已存在」而误记。

#### 重跑 init 的扫描收窄（`InitializeHashes` 的 Merge 分支）

`Merge`（重跑 init / 补装平台）时，`.specrune/` 的递归扫描**收窄到 `TrackedPaths` 命中的
路径**（`core/internal/trellis/templatehash.go`），不再重读全部命中文件写哈希：未认领的路径
要么被用户改过（认领门禁已拒收）、要么不是我们的模板，重读磁盘写哈希只会把前者的改动刷成
基线。**历史条目由 `LoadHashes` 保留**，不因本次不认领而丢失。

#### rename-dir 迁移删源前的第二道闸

`applyRenameDir`（`core/internal/trellis/updater.go`）执行「目标已持有当前模板内容 ⇒ 删源保
目标」之前，还要判**源能不能删**：清单里有源条目时要求 `dirSafeToReplace`（源内每个文件都
记过且未被用户改动）；判据缺失时退回保守路径——把源搬进目标，保住用户改动，目标的内容本来
就能由模板重建。只判目标不判源，会在「目标恰好是当前模板、源被用户改过」时删掉用户的改动。

#### 测试锚点

`ccplatform_install_test.go`、`piplatform_install_test.go`、`ocplatform_test.go`、
`assets_install_test.go` 锁认领门禁；`TestClaudeSettingsUpdateTemplateToleratesNonObjectArrayElements`
锁畸形数组元素下的不 panic（合并内核接进 `UpdateTemplateSet` 后，只读命令也会走它）；
`lifecycle_test.go` 锁「init → 用户改动 → update 不覆盖」「重跑 init 不复活旧基线」；
`TestExecuteMigrationsRenameDirPreservesModifiedSource` 与
`...DeletesSourceWithoutManifestJudgement` 锁 rename-dir 的两条路径。

## YAML：自写子集解析器（`trellis/yaml.go`） {#yaml-parser}

config.yaml 与 frontmatter 只用到注释、标量、缩进嵌套、块/内联序列、引号字符串、
布尔整数。**不支持的形态（多行标量、锚点别名、标签）明确报错而非静默出错**。
禁止引入第三方 YAML 库——`gopkg.in/yaml.v3` 维护不活跃，已裁决不用。

## 模板与清单的落盘格式 {#template-manifest-format}

- 模板内容有 hash 登记（`trellis/templatehash.go`），update 靠它做三向合并——
  改模板落盘格式先动这里。
- 新增落盘文件必须登记进清单（manifest），否则 uninstall / ablate 留孤儿。