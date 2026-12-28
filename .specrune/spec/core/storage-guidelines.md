# 存储与数据契约

> 读写函数、锁实现、状态常量与测试位置以 `core/internal/specrune`、`core/internal/fslock` 源码为准；本文只保留数据所有权与失败方向契约。

## 核心契约：读兼容，写隔离 {#read-compat-write-isolation}

只读兼容上游格式（`.specrune/spec|tasks|workspace`、配置、工作流、清单、宿主会话），读路径的 JS 语义必须走 `core/internal/jscompat`。工具自写只落在仓库内 `.specrune/.state/` 与 `.specrune/.runtime/`；`.state/decisions/` 是只追加、不可重建的判断审计例外。`.specrune/spec/` 属于用户资产，除 `init` 创建模板外不由更新/迁移流程写入，且必须继续被 `specs` 检索。上游文件更替只走 `update` 的三向合并，绝不直接覆写。判据是文件属于可重建派生数据还是用户资产/需检索内容。

项目根路径纠正大小写时，精确目录项优先。其他拼写只有在指向同一物理目录时才能替代。规则逐段生效，含祖先目录。避免将区分大小写卷上的相邻工作树合并。回执读写要核对归一前后的实际身份，无法确认时放弃观察。

验证：go test ./internal/specrune ./internal/cli（数据根与写隔离断言）。

## 原子写：替换语义，失败不销毁目标 {#atomic-write}

`core/internal/specrune/store.go` 与 `core/internal/specrune/rename.go` 移动任务目录时，只在系统明确报告跨设备移动时改用复制。权限不足或目标冲突应返回原错误。若将这些错误也当成跨设备，复制完成后删除源目录可能只删掉其中的任务文件。指针的处理时机见 req:task-lifecycle#cancel-contract。

会话指针写入和目录移动使用工作树内独立的 `.specrune/.runtime/sessions.lock`。核实指针及目标目录后，移动成功才更新仍指向原任务且未被改写的指针。该锁与可选回执窗口分开，释放指针锁后再投递观察。已被占用时短暂等待，不能绕过仍在持锁的进程。只有文件系统确实不支持锁时才退回核实文件版本和原子替换。打开锁文件失败或锁超时不能视作不支持锁。旧版程序及手工写入不参与互斥，不能保证与这些写入严格串行。

启动预检与写入会话指针必须指向同一物理任务目录。预检期间若原名被复用，拒绝绑定替换任务。完成任务、更改状态与改名共用会话锁保护相关读写。归档与改名等待会话锁期间，其他会话可能已经完成任务或追加备注。拿到锁后须按最新状态生成写入内容，或在发现冲突时保留新内容并报错。仅核对目录身份不足以防止旧副本覆盖同一任务的更新。进程中止时的解绑边界见 req:core/disk-format#workflow-receipts。

`WriteFileAtomic` 用同目录临时文件 + 原子替换。替换失败只能清理临时文件，绝不能先删目标再改名；目标存在且可能完好，失败时保留原内容。不要自行拼平台重命名调用绕过 Go 的长路径处理。由 `core/internal/specrune/io_test.go` 的替换失败测试守护。可丢弃的工作流观察窗口复用同一原子替换路径，但允许关闭临时文件后直接替换，避免在写锁内等待设备刷盘。断电可以丢失短期观察，任务、会话指针和其他原子写路径仍要求同步刷盘（req:core/disk-format#workflow-receipts）。

验证：go test ./internal/specrune（io_test.go 的替换失败测试）。

## 快照索引的跨进程互斥 {#snapshot-index-lock}

快照索引是 read-modify-write，必须整段纳入跨进程内核文件锁：Unix 用文件锁、Windows 用系统锁，持锁进程退出即释放。锁文件与索引同目录且不删除；文件内容是排障信息，不参与锁所有权判定。索引写属热路径，被持有时可按 bounded wait 轮询并 fail-soft 返回错误，非 busy 的加锁错误立即返回；锁只覆盖索引读写，不覆盖快照正文写入。见 `core/internal/specrune/snapshot.go` 与相关并发测试。

验证：go test ./internal/specrune ./internal/fslock（快照索引并发与锁断言）。

## 消融项目锁（`specrune/ablationstore.go`） {#ablation-lock}

消融唯一会批量移动/删除用户文件，失败方向不对称：**不确定就挡住并发**，不能误放第二个消融。所有权由内核独占文件锁表达（Unix `flock`、Windows `LockFileEx`），持锁进程死亡自动释放；锁文件位于项目外 state root 且不删除。被占用时立即报错不等待；文件系统不支持锁等非 busy 错误同样必须挡住，不得退回 O_EXCL 备用模型。平台差异放独立后缀文件，统一在 `core/internal/fslock` 实现；Windows 互斥必须有真实测试覆盖，不能用 Skip 代替。见 `core/internal/fslock` 与消融锁测试。

验证：go test ./internal/fslock ./internal/specrune（消融锁占用与错误分支断言）。

## SQLite：只读读取器 {#sqlite-reader}

`mem` 的 SQLite 源库只读打开，禁止 `immutable=1`（会忽略 WAL 返回陈旧快照）；永不写源库、不加锁 checkpoint、不覆写，临时副本只读不回写。SQLite 引擎不编进 Go 二进制，经可选 Node 脚本桥接以保住静态交叉编译矩阵；Node 不可用时记录告警并跳过，JSONL 宿主不依赖 Node。详细策略在 req:core/memory-guidelines#sqlite-reader。

验证：go test ./internal/mem（`TestSQLiteSeesUncheckpointedWAL` 等只读读取器断言）。

## 清单剪枝与迁移 {#manifest-prune-migration}

清单归属判据唯一来源是分发资产模板集合 ∪ 尚未执行迁移的源路径；剪枝与差集报告共用同一待执行迁移根集合。迁移豁免只认尚未执行的 `From`，不认 `To`；已完成迁移的旧路径应进入差集/剪枝。剪枝按归属而非目录前缀判断，且必须在差集分析之前执行；被剪枝的孤儿走不到后续报告，必须逐条告知不能只报数量。剪枝落盘是写操作，但对 `.specrune/` 键只撤销分发声明，文件仍按整树策略处置。完整差集契约见 req:core/manifest-diff#manifest-diff。

验证：go test ./internal/specrune ./internal/cli（剪枝归属与迁移根断言）。

## 清单差集：机制侧 {#manifest-diff-mechanics}

`NoLongerDistributed` 是唯一不来自模板集合的桶，差集只报告不自动清理（清单是所有权记录，删条目等于撤销删除授权）。差集不是孤儿集合：必须排除 `update.skip`、待执行迁移的 `From`、受保护/哈希排除路径。模板集合只由 `specrune.UpdateTemplateSet` 组装，所有消费者与守护测试读同一函数。见 req:core/manifest-diff#manifest-diff-exclusions。

验证：go test ./internal/specrune（差集桶与排除项断言）。

### 清单归属：谁写的 {#manifest-ownership}

清单登记不能靠进程内写入记录存活到跨版本；只有实际写出、或磁盘内容与当前目标逐字节相同的跳过模板文件才可登记为受管，用户改过的文件不得重新刷成基线。平台安装层归各插件安装器所有，CLI 只管理 `.specrune/` 与项目技能根中的纯模板文件。对混合所有权文件，目标内容必须从当前磁盘做键级合并，结构不可控时不写不删；宿主目录存在本身不是所有权证据。

验证：go test ./internal/specrune（清单归属与键级合并断言）。

## update 目标内容与认领门禁 {#update-target-claim-gate}

只登记真正写出或与目标完全一致的模板文件；未登记路径让 update 将其视为用户改动，不能静默覆盖。迁移删除源前必须确认源内每个文件均已登记且未被改动；目标恰好是当前模板不足以证明源可删，不确定时走保守路径保留用户改动。

验证：go test ./internal/specrune（认领门禁与保守路径断言）。

### rename-dir 之后同批项的路径重写 {#rename-dir-batch-remap}

同一批迁移按排序执行；rename-dir 成功后必须把后续项的 `From`/`To` 按累积的旧前缀→新前缀重写，链式搬迁也要逐次应用。若走删源保目标分支（源已删除），不得为后续项产生该重写；后续源缺失可跳过，非缺失类 lstat 错误必须上抛。守护见 `core/internal/specrune/updater.go` 与迁移测试。

验证：go test ./internal/specrune（同批路径重写与链式搬迁断言）。

## YAML：自写子集解析器 {#yaml-parser}

配置与 frontmatter 只支持注释、键值标量、缩进嵌套、块/内联序列、引号字符串和布尔整数；不支持的形态必须明确报错而不是静默出错（`update.skip` 标量别名按现有实现记录为已知边界）。不引入第三方 YAML 库。实现见 `core/internal/specrune/yaml.go`。

验证：go test ./internal/specrune（YAML 子集边界与报错断言）。

## 模板与清单的落盘格式 {#template-manifest-format}

模板哈希与清单格式有版本号，`update` 依赖它做三向合并；改动落盘格式必须先处理版本兼容。新增落盘文件必须登记进清单，否则卸载/消融会留下孤儿。见 `core/internal/specrune/templatehash.go`。

验证：go test ./internal/specrune（模板哈希与清单版本断言）。

## 清单读取的三态：不可用 ≠ 空 {#manifest-read-states}

`LoadManifest` 必须区分 `ManifestOK` / `ManifestAbsent` / `ManifestCorrupt`；存在但非法或版本不符不得降级为不存在，旧扁平格式也按 `Corrupt` 报告。消费者必须显式选择失效语义：卸载/消融遇缺席或损坏拒绝执行并要求先 `update`；`update` 在损坏下不得推断用户删文件，冲突进入保守队列，重建前必须备份并提示。`workflowModified` 无基线不算改动。历史扁平格式不得静默丢弃。

验证：go test ./internal/specrune（清单三态与消费者失效语义断言）。

## 已退役：平台装配判定的双依据 {#platform-detection}

平台安装层迁到 `plugins/`，CLI 不再根据宿主目录判断安装状态；不要以目录存在作为所有权证据，删除面只认清单登记的具体路径。其余退役记录保留在 git 历史，不再作为现行契约。

验证：人工审阅（退役记录）。
