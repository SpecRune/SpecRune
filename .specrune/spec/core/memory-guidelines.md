# 会话记忆读取（`internal/mem`）

> 覆盖跨宿主抽象与总览（宿主一览、三条不对称性、加宿主流程、命中统计与排序）。JSONL 五宿主详表与解析契约在 req:core/memory-hosts-jsonl#jsonl-hosts，SQLite 三宿主详表在 req:core/memory-hosts-sqlite#sqlite-hosts；SQLite 的签名、桥接协议、校验矩阵、反例与必测项在 req:core/sqlite-reader#signatures，实现侧判据留在本文 `#sqlite-reader`。不覆盖 JS 语义原语（req:core/jscompat-primitives#scope-and-triggers）与注入链（req:core/injection-chain-impl#modes-and-blocks）。

---

## 为什么这份规范是 code-spec {#why-code-spec}

`mem` 的输入全部是别人的磁盘格式（JSONL 会话日志与 SQLite/WAL 会话库）：路径推错、时间解析错、schema 读错都不报错，只表现为「没聊过天」「被过滤掉」「抽出半截对话」。核心是**写禁令**：这个包永不写源库——唯一一条被违反后果不可逆的纪律。

验证：人工审阅（定位说明，不可机械判定）。

---

## 范围与触发 {#scope-and-triggers}

加新宿主、改 JSONL 读取、改 SQLite 打开、排查列表缺失或 schema 不匹配时读本文；边界外是 CLI 层的 `--json` 输出形态（req:core/cli-command-surface#json-bypass-discipline）。

验证：人工审阅（阅读触发说明，不可机械判定）。

---

## 签名 {#signatures}

抽象是「函数字段结构体」而非 interface（每个平台一个文件、函数签名全部对齐，差异收进 `Prepare` / `Release`，跨平台公共逻辑走统一读取框架；签名一律带警告收集器——给平台加一条警告不需要改表改调用方）。八个 SourceKind 的顺序有语义（见 req:core/memory-guidelines#source-kinds-order）。具体签名以 `core/internal/mem/platforms.go`、`core/internal/mem/mem.go`、`core/internal/mem/filter.go` 源码为准，JSONL 与 SQLite 的签名另见 req:core/memory-hosts-jsonl#jsonl-signatures 与 req:core/sqlite-reader#signatures。

验证：go test ./internal/mem（平台抽象与适配器签名断言）。

---

## 八宿主适配器矩阵 {#adapter-matrix}

八宿主按存储格式分两组，宿主详表落在两份文件：JSONL 五家（Claude、Codex、DSH、Grok CLI、Pi Agent）见 req:core/memory-hosts-jsonl#jsonl-hosts；SQLite 三家（Devin CLI、OpenCode v2、ZCode）见 req:core/memory-hosts-sqlite#sqlite-hosts。

### 三条不对称性

`PhaseSupported` 只有 OpenCode 为 false（其余为 true，会话表里没有等价事件，硬凑窗口只会给出看起来像实际不是的下标）；告警档位 ZCode 刻意没有「schema 不支持」一档；缺失时间戳 ZCode 多一个上界判断（Infinity 会让上游时间转换抛错带崩命令）。

验证：go test ./internal/mem（三平台适配器断言）。

### `SourceKinds` 顺序有语义 {#source-kinds-order}

`SourceKinds` 的顺序与 `Platforms` map 字面量顺序不同是允许的，但只有 `SourceKinds` 的顺序被依赖：全量列举按它迭代，扇出顺序影响排序相同时结果的稳定性；加平台时两处都要改。集合成员判定里的 range 不是扇出——真正扇出在全量列举与项目聚合两处。

验证：go test ./internal/mem（SourceKinds 顺序与扇出稳定性断言）。

### `TurnsAndEvents` 必须一起取

事件里的轮次下标是相对于同一次提取得到的对话数组的，分两次取再拼下标会指向错的轮次；适配器包装把双返回值装成它，并把 nil 归一到空切片——`[]` 才是「边界没找到」的正确表达，`null` 不然。

验证：go test ./internal/mem（`collectAdapter` nil 归一断言）。

### 为什么是函数字段结构体而不是 interface

每个平台一个文件、签名对齐、差异收进 Prepare / Release，公共逻辑走统一读取框架；签名一律带警告收集器，加警告只改适配器自己。

验证：人工审阅（设计说明）。

### 命中统计与排序

命中统计的单位是命中轮数（每命中轮按角色计 1，同轮内 token 重复不计），不是 token 出现次数。排序主键是广度（用户轮计 3、助手轮计 1）；同广度按密度破平，再按最近活跃（稳定排序）。摘录排序仍用 token 位置与词频，不参与命中计数。行为权威见 req:mem-search-scoring#mem-search-scoring。

验证：go test ./internal/mem（命中统计与排序三键断言）。

---

## JSONL 解析

包头两条性质、快速拒绝、三个读取器、时间戳三来源、区间过滤两原语：req:core/memory-hosts-jsonl#jsonl-parsing。

验证：go test ./internal/mem（JSONL 解析与 `TestInRange` 断言）。

---

## SQLite 只读读取器 {#sqlite-reader}

> 签名在 req:core/sqlite-reader#signatures，校验矩阵、反例与必测项也在该文件。本节只留实现侧判据与理由。

### 三条策略（`core/internal/mem/sqlite.go`）

前提事实：三个平台的会话库是 SQLite 且都跑 WAL、通常还开着写连接。① **必须能看到未 checkpoint 的数据**（`immutable=1` 会静默忽略 WAL 返回陈旧快照）；② **必须永不写源库**（不加锁、不 checkpoint、不覆写）；③ **快照必须自洽**（读前后各取指纹，不一致整轮重来最多 3 次，再不行报「快照不稳定」——这与「文件损坏」是两种失败，调用方要给不同提示）。

实现取舍：引擎放进内嵌 Node 脚本（`sqlite_bridge.mjs` + `node:sqlite` 行级桥接）——真引擎天然满足前两点，核心 Go 二进制不链接 SQLite 驱动；第三条用文件指纹补上。Go 侧保留全部适配器、schema 校验、行解析与对拍夹具，JS 只做打开/表清单/流式扫描。

Node 前提与降级：SQLite 宿主需要 PATH 上有 Node.js 22.13+（含 `node:sqlite`）；探测经一次缓存并做特性检查（加载模块 + 语句具备流式迭代），缺失/不可用时记一条去重的 `sqlite-node-unavailable` 告警并跳过这三家；五家 JSONL 宿主不依赖 Node。

唯一能力落差：源库目录不可写且无 `-shm` 时只读连接读不了 WAL → 临时副本兜底（只复制、绝不回写；副本以读写模式交给驱动，源库始终只读打开）。

验证：go test ./internal/mem（`TestSQLiteSeesUncheckpointedWAL`、`TestSQLiteSnapshotDriftDetected`、`TestWithSQLiteDBDegradesAndWarnsOnce`）。

### 路径与标识符（签名见 req:core/sqlite-reader#signatures）

不构造 `file:` DSN：原始路径字符串直接交给驱动，避免 URI 把 `#` 当片段终止、`%` 做百分号解码、`?` 当查询分隔符；表名由桥接按双引号规则转义；路径含特殊字符由 `core/internal/mem/sqlite_test.go` 的路径用例兜住。

验证：go test ./internal/mem（`TestSQLiteBridgePathSpecialCharacters`、`TestSQLiteBridgeQuotesIdentifiers`）。

### 指纹与三轮流程

指纹比 size + mtime + `os.SameFile`（覆盖「文件被同名替换」，比单纯比 size+mtime 更严）。打开流程：取主库指纹（过小即拒）→ 验头（魔数 + 页大小）→ 取 WAL 指纹（可选）→ 启动桥接并以只读模式打开（不可打开且有 WAL 时走临时副本；Node 不可用直接返回不可用错误）→ 探测读真正碰到库页把结构性损坏暴露出来 → 重取指纹比对，不一致则重来最多 3 次。两类失败消息固定并原样出现在用户告警里（快照不稳定 / 无法捕获快照）；读之后再取指纹，不一致时报「快照不稳定」而不是「读失败」，因为两种情况处置完全不同。

验证：go test ./internal/mem（重试次数、快照不稳定与损坏两类失败断言）。

### 写禁令（硬约束）

`mem` 包任何位置都不得写源库：源库以只读模式打开；不加锁、不 checkpoint、不覆写（桥接只执行查询）；临时副本只复制不回写；逐行扫描流式输出，原始 JSON 从不留在堆上（在跑的库光一列就有几百 MB 文本）。

验证：go test ./internal/mem（写禁令：源库只读、指纹不变、临时副本不回写断言）。

---

## 新增一个宿主要改哪几个文件 {#adding-a-host}

必改三处：新建平台适配器文件（含 SQLite 时的准备与释放）；常量 + 加进 `SourceKinds`（改变扇出顺序）+ 目录解析与 cwd 编码函数；注册进平台表。有环境覆盖变量的平台还必须在测试隔离里显式清掉该变量（否则测试会去读开发机真实存在的会话库，结果取决于跑测试的机器装了什么）；DSH 是反例（只读 home，无覆盖变量，隔离无需改）。

验证：go test ./internal/mem（`isolateHome` 覆盖与新增宿主注册断言）。

---

## 校验与错误矩阵 {#validation-error-matrix}

| 阶段 | 条件 | 结果 | 可观测 |
|---|---|---|---|
| 路径 | 覆盖变量未设 + 默认根不存在 | 列出空列表 | 静默（正常） |
| 路径 | OpenCode 库路径空或不存在 | 返回 nil，不告警 | 静默（正常） |
| 路径 | cwd 快路径目录不存在 | 退回全量扫描，不返 0 | — |
| 路径 | 目录名非法百分号编码 | 返空串不抛错 | 静默 |
| JSONL | 行首非对象起始字节 / 顶层不是对象 | 跳过（不付完整解析代价） | — |
| JSONL | 单行超长 | 重同步到下一行 | 静默 |
| 时间 | ISO 串无时区且是日期形 | 按 UTC（req:core/jscompat-primitives#timezone-fork） | — |
| 时间 | epoch 为 0 | 判为没有时间戳而非 1970 | — |
| 过滤 | 时间戳坏或缺 | 放行（不过滤） | — |
| Devin | 主链 tip 缺失 | 不猜，报缺失提示 | 告警 |
| Pi | 父指针成环 | 已见集合截断 | 静默 |
| ZCode | 子代理任务类型 | 排除 | 静默（正常） |

验证：go test ./internal/mem（错误矩阵与过滤边界断言）。

---

## 正例 {#examples}

加宿主时先落三处必改（平台适配器文件、常量加进顺序表、注册进平台表）。反例（SQLite 三条：immutable、拼 `file:` URI、把适配器翻译进 JS）在 req:core/sqlite-reader#examples；基例随 JSONL 契约在 req:core/memory-hosts-jsonl#jsonl-examples。

验证：人工审阅（示例说明）。

---

## 必测项与断言点 {#test-assertions}

SQLite 必测见 req:core/sqlite-reader#test-assertions；JSONL 侧见 req:core/memory-hosts-jsonl#jsonl-test-assertions。本文件层面：家目录隔离显式清掉每个覆盖变量（新增有覆盖变量的宿主必须同步补）；适配器包装的 nil 归一（返回非 nil 的空切片）；抽取前后逐字节对照（各平台输出与 `testdata/parity/*.golden` 逐字节相同）。

### 为什么要有 golden 对照，而不是只看测试绿不绿

golden 把各平台提取结果渲染成确定性文本逐字节比对，基线用抽取之前的代码生成——重构后仍然通过就等于一个字节都没变。这不能靠测试没红代替：这些分支归并前几乎没有断言（例如某平台无条件收录清洗后为空的文本分片，改错照样全绿）。夹具刻意只放能区分实现的形态（空分片、原始长度超长的注入、非字符串 text、同一条命令里两种事件、压缩摘要消息的唯一空文本分片）；golden 覆盖面不等于平台数（DSH 尚无对照，其抽取行为只由平台单测兜住）。

验证：go test ./internal/mem（`parity_dump_test.go` golden 对照与 `TestInRange`）。

#### 怎么重建基线

基线必须由抽取前的代码产出：先退回生产代码、只留测试（已跟踪的 stash 掉，新增的未跟踪生产文件手工移开），跑 `-update-parity` 重写基线，再核对 `git diff --stat -- core/internal/mem/testdata` **无输出**——这同时证明基线来自抽取前与抽取后没改行为。改完实现若确认输出应当变化，用 `-update-parity` 重写基线并在提交信息里写明变化点。

验证：人工审阅（基线重建流程；由 `go test ./internal/mem -run TestParityDump` 实际执行）。

#### 变异验证：确认基线真的有判别力

golden 全绿不等于基线覆盖了每条差异。三个已知变异都要红在断言上（红在编译上不算）：把某平台保留空分片改关、把引导轮次判据改用清洗后长度、把某平台丢弃判定改判合并结果为空。第三条曾测不出来（压缩摘要消息当时不在夹具里，变异后仍全绿）——加判别点时把夹具与这张表一起更新。

验证：go test ./internal/mem（变异表所列断言）。

---

## Wrong vs Correct：告警 vs 静默 {#warning-vs-silent}

错：给「没装这个平台」发告警——没装 OpenCode 的机器上列表为空不是问题。对：静默返回 nil，把告警留给「装了但读不动」——后者才是需要用户动手的情况。**判据**：告警的门槛是「用户能做什么」。

验证：go test ./internal/mem（缺失库静默与不可读告警断言）。
