# 会话记忆读取（`internal/mem`）

> 覆盖八宿主适配器矩阵、JSONL 解析契约、SQLite 只读读取器的三策略与 DSN 转义。
> 不覆盖：JS 语义原语本身（见 req:backend/jscompat-primitives）、注入链与会话上下文编译
> （见 req:backend/injection-chain）。

---

## 为什么这份规范是 code-spec {#why-code-spec}

`mem` 的输入**全部是别人的磁盘格式**：Node 侧的会话日志（JSONL）与 Python 侧的会话库
（SQLite/WAL）。三条属性坏了都不会报错：

1. **路径推错** → 列出 0 条会话，用户以为「没聊过天」；
2. **时间解析错** → 会话被 `--since` 过滤掉，且两边都对；
3. **schema 读错** → 抽出半截对话，看起来像「工具坏了」。

核心是**写禁令**：这个包**永不写源库**。这是唯一一条被违反后果不可逆的纪律。

---

## 范围与触发 {#scope-and-triggers}

| 何时读本文 | 典型动作 |
|---|---|
| 加一个新宿主 | 改 4 个必需文件，见 req:backend/memory-guidelines#adding-a-host |
| 改 JSONL 读取 | 改分块、解码、提前停止 |
| 改 SQLite 打开 | 改 DSN、重试次数、指纹 |
| 排查「`mem list` 少了几条 / 列不出来」 | 先查路径解析，再查 `--since` 过滤 |
| 排查「`mem` 报 schema 不匹配」 | 对照 req:backend/memory-guidelines#adapter-matrix 的必需列 |

**边界外**：CLI 层的 `--json` 输出形态（见 req:backend/cli-command-surface）。

---

## 签名 {#signatures}

```go
// mem/platforms.go —— 抽象是「函数字段结构体」，不是 interface
type TurnsAndEvents struct{ Turns []Turn; Events []TaskEvent }     // :19
type PlatformAdapter struct {
    List    func(f Filter, w *Warnings) []Session
    Extract func(s Session, w *Warnings) []Turn
    Search  func(s Session, kw string, w *Warnings) Hit
    Collect func(s Session, w *Warnings) TurnsAndEvents
    PhaseSupported bool                                             // :34
    Prepare func(dbPath string, w *Warnings)                        // :41  只 SQLite 平台有
    Release func()                                                  // :42  与 Prepare 成对
}
func collectAdapter(fn func(Session, *Warnings) ([]Turn, []TaskEvent))
    func(Session, *Warnings) TurnsAndEvents                         // :53
var Platforms = map[SourceKind]PlatformAdapter{...}                 // :77

// mem/mem.go —— 八个 SourceKind，顺序见 req:backend/memory-guidelines#source-kinds-order
const ( SourceClaude SourceKind = "claude" ... SourceZcode SourceKind = "zcode" )  // :36-45
var SourceKinds = []SourceKind{ ... }                               // :51

// mem/jsonl.go
const jsonlChunkSize    = 256 * 1024                                // :23
const jsonlMaxLeftover  = 64 * jsonlChunkSize                       // :31
const jsonlOpenBrace    = 0x7b                                      // :38
type JSONLVisitor func(obj map[string]any) bool                     // :43
func ReadJSONL(file string, visit JSONLVisitor)                     // :51
func ReadJSONLFirst(file string) (map[string]any, bool)             // :137
func FindInJSONL(file string, pred func(map[string]any) bool,
    maxLines int) (map[string]any, bool)                            // :149
func ReadJSONFile(file string) (any, bool)                          // :170

// mem/sqlite.go
type SQLiteReadOnly struct{ ... }                                   // :181
type sqliteStamp struct{ size int64; modTime time.Time; info os.FileInfo } // :155
func (s sqliteStamp) sameAs(o sqliteStamp) bool                     // :169
var sqliteDSNEscaper = strings.NewReplacer("%","%25","?","%3F","#","%23") // :197
func sqliteReadOnlyDSN(mainPath string) string                      // :203
func OpenSQLiteReadOnly(mainPath string) (*SQLiteReadOnly, error)   // :216
func (db *SQLiteReadOnly) readStable(read func() error) error       // :431
func (db *SQLiteReadOnly) ScanTableWhere(table string,
    pred func(SQLiteRow) bool) ([]SQLiteRow, error)                 // :512

// mem/filter.go
func inRange(iso string, f Filter) bool                             // :91
func inRangeOverlap(start, end string, f Filter) bool               // :116
func sameProject(sessionCwd, target string) bool                    // :159
```

---

## 八宿主适配器矩阵 {#adapter-matrix}

| 宿主 | 路径 | 格式 | 关键 schema | 过滤与特例 |
|---|---|---|---|---|
| **Claude** | `~/.claude/projects/<cwd-escaped>/<id>.jsonl`；转义把 `/ \ : _ .` 全换成 `-`（`claudeCwdEscapeRe`） | JSONL | `type`=user/assistant；user 需 `content` 是**字符串**、assistant 需**数组**只取 `text` 块；`isCompactSummary` 标记压缩 | `--cwd` 快路径，**推出的目录不存在则退回全量扫描**（绝不静默返 0 条）；只取 `*.jsonl` 且 `IsFile`（**符号链接为假**，刻意不顺着读）；`sameProject`；`inRangeOverlap` |
| **Codex** | `~/.codex/sessions/**/rollout-<ts>-<id>.jsonl` | JSONL | 首事件 `payload` 取元数据；事件 `payload.type` = message / function_call / agent_message / compacted | `walkDir` **用栈不用递归**（按日期分层、深度不可控）；文件名 regex 解析 UTC 时间戳；id 三级兜底，**只在取不到时下沉**，故用 `idTaken` 布尔区分「没取到」与「取到空串」 |
| **Devin CLI** | Unix `$XDG_DATA_HOME/devin/cli/sessions.db`，未设则 `~/.local/share/devin/cli`；Windows `%APPDATA%\devin\cli`（**不是 XDG 下**）；覆盖 `DEVIN_DB_PATH` | SQLite WAL | `sessions{id,working_directory,created_at}` + `{last_activity_at,title,main_chain_id,hidden}`；`message_nodes{session_id,node_id,parent_node_id,chat_message}`，**`created_at` 不在必需列**（缺它按 0 而非报 schema 不匹配） | `hidden != 0` 跳过；`sameProject`；**message_nodes 是森林**——从 `main_chain_id` 沿父指针回溯才能丢掉分叉侧枝；**tip 缺失不猜**（不退而取 `max(node_id)`，那通常是被放弃的分叉），返回 `missingTip` + 告警；秒/毫秒自动判别（cutoff `1e12`）；`ScanTableWhere` 逐行解析，**原始 JSON 从不留在堆上** |
| **DSH** | `~/.dsh/sessions/<munged-cwd>/<session-id>/session.v4.jsonl.zstd`；cwd 转义与 Pi 同规则（`/ \ :` → `-`，外层包成 `--<x>--`） | **zstd 压缩的 JSONL** | 事件 `{type, seq, time, data}`；首条必须 `type=="session"`；只认 v4 文件名（不读旧的 `session.jsonl.zstd`） | 用户发言必须 `data.source.kind == "user"`——runtime-context / skill-catalog / agent-instructions 都由宿主以 user 角色注入，不筛就把它们当成用户发言；任务事件取工具调用的 bash/shell；`--cwd` 走快路径，否则全树 walk 后按文件名过滤 |
| **Grok CLI** | `~/.grok/sessions/<url-encoded-cwd>/<id>/chat_history.jsonl` | JSONL | 同级的会话摘要文件取 `info.id` / `info.cwd`；**`synthetic_reason` 判键是否存在**（JSON null 在 JS 里 `!== undefined` 也为真，同样要丢）；`compaction_meta` → 压缩边界；**同级 `session_search.sqlite` 是它自己的检索索引，刻意不读** | 目录名即 cwd 的快路径；**必须存在**该文件；`updated` 空则退回文件 mtime；目录名非法百分号编码返空串**不抛错** |
| **OpenCode v2** | `$XDG_DATA_HOME/opencode` 或 `~/.local/share/opencode`（**所有平台都遵循 XDG，Windows 上落 `%USERPROFILE%\.local\share`**）；DB 解析顺序 `OPENCODE_DB` → `opencode.db` → 按 mtime 取最新 `opencode-<channel>.db` | SQLite | `session_v2{id,directory,time_created,time_updated}`（title/parent_id 宽松读取、**不进契约**）；`session_message{id,session_id,type,seq,time_created,data}`。**v2 把 v1 三表迁成两张**，本适配器只认 v2；分片不再有独立 part 表，assistant 分片内联在 `data.content`；压缩是独立消息类型 `type='compaction'` | `dbPath` 空或不存在 → **返回 nil 且不报任何告警**（没装 OpenCode 的机器上列出空列表不是问题）；只认 user/assistant/compaction，其余类型直接丢弃；**`PhaseSupported: false`** |
| **Pi Agent** | 默认 `~/.pi/agent/sessions/--<cwd>--/<ts>_<id>.jsonl`；覆盖 `PI_CODING_AGENT_DIR` / `PI_CODING_AGENT_SESSION_DIR` + 全局/项目 `.pi/settings.json` 的 `sessionDir` | JSONL | 首条必须 `type=="session"`；条目通过 `id` / `parentId` 构成**树**（回退/分叉过就不止一条链），提取走「最后一个条目所在的那条活跃分支」；`compaction` 条目**指名它保留下来的第一个条目**（更早的都还在活跃路径上，所以提取**不做截断**） | **多个会话根**（默认 + env + 全局 + 项目）按规范化绝对路径去重；同一文件可能从两个根被列出，**必须去重否则同一会话占两个结果位次**；`piActivePath` 有 `seen` 集合兜住**环形 parentId**（日志被截断或手工改过时可能成环，没有这道防线就是死循环） |
| **ZCode（智谱）** | `~/.zcode/cli/db/db.sqlite`；**刻意不读**旧 `~/.zcode/v2/sessions/*.json`（已弃用）与 `~/.zcode/cli/rollout/*.jsonl`（会被定期清理的非持久化 IO 流） | SQLite WAL | `session{id,directory,time_created,time_updated}` + `{title,task_type}`；`message{id,session_id,data}`；`part{message_id,data}`。压缩写**两个**标记 | **`task_type === "subagent_child"` 一律排除**（在 `List` 处过滤，search/extract 走的是已列出的 `Session`，结构上继承这条排除）；**没有「schema 不支持」告警档**（注释明写「别顺手补上——那会让告警的 code 与上游不一致」）；**不跳过空 id**；part 表**没有 `session_id`**，单会话读取要「先收出消息 id 再据此过滤」；`zcodeToISO` 比上游多一个上界判断（Infinity 会让 `toISOString()` 抛 RangeError 带崩命令，本实现退化成「没有时间戳」，理由是「一条荒谬的时间戳不该有中止整条命令的权力」） |

### 三条不对称性

| 不对称 | 现状 | 理由（代码注释） |
|---|---|---|
| `PhaseSupported` | **只有 OpenCode 是 false**（`platforms.go:111`），其余七个为 true | 会话表里没有等价于 task.py 事件的东西，part 表记的是子智能体内部工具调用；硬凑窗口只会给出「看起来像 brainstorm 边界、实际不是」的下标 |
| 告警档位 | ZCode **刻意没有**「schema 不支持」档 | 「别顺手补上——那会让告警的 code 与上游不一致」 |
| 缺失时间戳 | ZCode 多一个上界判断，其余不判 | Infinity 会让上游 `toISOString()` 抛 RangeError 带崩整条命令 |

### `SourceKinds` 顺序有语义 {#source-kinds-order}

`SourceKinds`（`mem.go:51`）的顺序**与 `Platforms` map 字面量顺序不同**（map 里 Devin 排最后）。
`ListAll`（`sessions.go:45`）按 `SourceKinds` 迭代，所以**扇出顺序影响排序相同时结果的稳定性**。
**加平台时 `SourceKinds` 与 `Platforms` 两处都要改，而顺序不同是允许的**——只有
`SourceKinds` 的顺序被依赖。

> **锚点纪律**：`mem.go:57` 那处 `range SourceKinds` 在 **`IsSourceKind`** 里，是**集合成员
> 判定**，不是扇出。真正的扇出在 `sessions.go:47` 与 `projects.go:13`（`emptyByPlatform`）。

### `TurnsAndEvents` 必须一起取

`platforms.go:15-22`：**事件里的轮次下标是相对于同一次提取得到的对话数组的**。分两次取再拼，
下标会指向错的轮次。`collectAdapter`（`:53`）把双返回值适配器装成它，并把 **nil 归一到空切片**
——`[]` 才是「边界没找到」的正确表达，`null` 不然。

### 为什么是函数字段结构体而不是 interface

`platforms.go:3-13`：每个平台一个 `platform_<name>.go`，函数签名全部对齐，差异收进
`Prepare` / `Release`；跨平台公共逻辑走 `sessions.go` 的统一读取框架。**签名一律带
`*Warnings`**——「给这个平台加一条警告」不需要改表、不需要改调用方，**只改适配器自己**。

### 命中统计与排序

`SearchInDialogueOpts`（`search.go:126`）的 `Hit.UserCount` / `AsstCount` / `Count` 单位是
**命中轮数**（每命中轮按角色计 1，同轮内 token 重复不计），不是 token 出现次数。排序主键
`Match.Score = relevanceScore`（`search.go:22`）= `3*UserCount + AsstCount`（广度）；同广度按
`relevanceDensity`（`search.go:31`）= 广度 ÷ 总轮数 破平，再按 `Recency`（`sessions.go:29`，
`sort.SliceStable` 调用在 `:60` / `:381`）。摘录排序仍用 token 位置/词频，**不参与**命中计数。

`sameProject`（`filter.go:159`）在 `GOOS == darwin || windows`（`caseInsensitiveFS`，
`filter.go:148`）时先对两侧路径 `strings.ToLower` 再比较；linux 保持逐字节敏感。这是
**宿主文件系统**的形态归一，不是 JS `toLowerCase` 语义，故不用 `jscompat`；也不使用
`EvalSymlinks`（后者不纠正大小写）。行为权威见 req:mem-search-scoring#mem-search-scoring。

---

## JSONL 解析 {#jsonl-parsing}

### 包头两条性质（`jsonl.go:10-21`）

1. **有界内存**：256 KB 窗口推进（`jsonlChunkSize`）+ 跨块 leftover 拼接（上限
   `jsonlMaxLeftover` = 64 块，超长行重同步）。
2. **可提前停止**：要文件头信息时访问器返 `true` 即收手。

**0x7b 快速拒绝**：事件行几乎都以 `{` 开头，首字节不是它的行直接跳过，**不付 JSON 解析代价**
（banner 行 / 日志前缀 / 续行）。判据是**字节**而非 rune：0x7b 作为 UTF-8 首字节只能来自
ASCII 的 `{`。

> **为什么是逐块解码、而不是整体解码**：每读一块就**单独**做一次有损解码再与 leftover 拼接
> （`chunk := leftover + decodeUTF8Lossy(...)`）。这不是实现细节而是与上游对齐的语义：跨块切在
> 多字节字符中间时，逐块解码会产出**两个** U+FFFD，整体解码只会产出一个。**分块方式与解码
> 算法必须一起对齐**——见 req:backend/jscompat-primitives#utf8-lossy-decode。

### 一句话契约：**JSONL 层永不返回错误**

一切畸形输入静默跳过。这是「会话文件动辄几十 MB、且可能正被平台写入」的必然结果。
`ReadJSONFile` 读/解析失败都返 `(nil, false)`，**调用方负责校验形状**。顶层必须**对象**。
**JSONL 层不校验任何字段**——字段级校验全在各适配器。

### 三个读取器

| 函数 | 语义 |
|---|---|
| `ReadJSONL` | 逐个访问对象，返回 `true` 提前停止 |
| `ReadJSONLFirst` | 只读**第一个**可解析对象 |
| `FindInJSONL` | 最多扫 `maxLines` 行，`maxLines <= 0` 走默认 **200** |

### 时间戳三来源

| 来源 | 处理 |
|---|---|
| ISO 字符串 | 走 `ParseISOMillis` → **JS 时区分叉**（req:backend/jscompat-primitives#timezone-fork） |
| epoch 数字 | **必须先做类型判断再做值域裁剪**，否则 RangeError 会抛出行循环。范围 `(0, 8.64e15]` —— **epoch 0 被判为「没有时间戳」而不是 1970** |
| 文件名内嵌 | **解析不出来返回空串** —— 上游在这里会抛 RangeError 带崩命令，畸形文件名不该有这种权力 |

### 区间过滤的两个原语

| 原语 | 语义 |
|---|---|
| `inRange`（单点） | **iso 为空或不可解析时放行** |
| `inRangeOverlap`（**会话列表实际用这个**） | 跨天长会话 created 早于 `--since` 但仍活跃于窗口内，按单点判断会被丢掉——而这恰恰是最该被找回来的那种会话 |

`inRange` 的放行语义来自上游：`Number.isNaN(+t)` 为真时直接 `return true`。
**「时间戳坏了」在这里的表达是「不过滤」不是「过滤掉」。**

---

## SQLite 只读读取器 {#sqlite-reader}

### 包头三段式（`sqlite.go:3-28`）

**前提事实**：四个平台的会话库是 SQLite 且都跑 WAL、通常**还开着写连接**。

**三条策略**：

1. **必须能看到未 checkpoint 的数据。** `immutable=1` 会**静默忽略 WAL** 返回陈旧快照。
   实测：同一时刻 `mode=ro` 读到 2 行，`immutable=1` 报「表不存在」。
2. **必须永不写源库**：不加锁、不 checkpoint、不覆写。
3. **快照必须自洽**：读前后各取指纹，不一致整轮重来（最多 **3** 次，`sqliteSnapshotAttempts`），
   再不行报「快照不稳定」。**这与「文件损坏」是两种失败**，调用方要给不同提示。

**实现取舍**：上游是手写 SQLite 解析器（含 WAL 重放，1149 行），本仓换现代驱动——真引擎天然
满足前两点，第三点用文件指纹补上。

**唯一能力落差**：源库目录不可写且无 `-shm` 时，只读连接无法自建 `-shm` 从而读不了 WAL
（上游进程内重放没这个限制）→ `openViaTempCopy`（`sqlite.go:323`）兜底，**只复制、绝不回写**。

### DSN 与转义（`sqliteReadOnlyDSN`，`sqlite.go:203`）

```go
var sqliteDSNEscaper = strings.NewReplacer("%", "%25", "?", "%3F", "#", "%23")

func sqliteReadOnlyDSN(mainPath string) string {
    slashed := strings.ReplaceAll(mainPath, "\\", "/")
    return "file:" + sqliteDSNEscaper.Replace(slashed) + "?mode=ro"
}
```

`file:` 开头的 DSN 被**原样交给 SQLite 自己的 URI 解析器**（驱动只是透传），而 SQLite 会对路径
做百分号解码、把 `?` 当查询分隔符、`#` 当路径终止符。

| 字符 | 不转义的后果 |
|---|---|
| `#` | **实测 `hash#tag.db` 会静默打开一个叫 `hash` 的空库并报「表不存在」** |
| `%` | 百分号解码吃掉路径里合法的 `%` 序列 |
| `?` | 被当查询分隔符，后半截变成查询参数 |
| 空格 / `&` | **实测无需转义** |

### 指纹与三轮流程

`sqliteStamp{size, modTime, info}`，`sameAs` 比 size + mtime + `os.SameFile`。对应上游比较
`(size, mtimeMs, ctimeMs, dev, ino)`：Go 没有可移植 ctime，但 `os.SameFile` 覆盖了「文件被同名
替换」这一类，**比单纯比 size+mtime 更严**。

`OpenSQLiteReadOnly`（`sqlite.go:216`）：

1. 取主库指纹 → `size < 100` 拒（不是 SQLite 库的最小尺寸）
2. 验头（`validateSQLiteHeader`：魔数 `SQLite format 3` + 页大小）
3. 取 `-wal` 指纹（**可选**）
4. 开句柄；CANTOPEN 且 `-wal` 存在 → 临时副本兜底
5. 探测读 —— **真正碰到库页，把结构性损坏暴露出来**
6. 重取指纹比对 → 不一致则重来，**最多 3 次**

失败两类消息**固定**，会原样出现在用户告警里：

| 错误 | 消息 |
|---|---|
| `SQLiteSnapshotUnstableError`（`newSQLiteUnstable`，`:118`） | `SQLite main/WAL files changed while capturing a read snapshot: ` + path |
| `SQLiteParseError`（`classifySQLiteOpenError`，`:391`） | `cannot capture SQLite snapshot: ` + path |

`readStable`（`:431`）在读**之后**重新取指纹，与该句柄打开时记录的指纹比较；不一致时报「快照
不稳定」而不是「读失败」，因为两种情况**处置完全不同**。

### 写禁令（硬约束）

`mem` 包**任何位置**都不得写源库：

| 机制 | 位置 |
|---|---|
| DSN 恒带 `mode=ro` | `sqliteReadOnlyDSN` |
| 不加锁、不 checkpoint、不覆写 | 全包 |
| 临时副本**只复制不回写** | `openViaTempCopy` |
| Devin 用 `ScanTableWhere` 逐行解析 | **原始 JSON 从不留在堆上**——在跑的库光 `chat_message` 一列就有几百 MB TEXT |

---

## 新增一个宿主要改哪几个文件 {#adding-a-host}

| # | 文件 | 必改？ |
|---|---|---|
| 1 | `mem/platform_<name>.go`（新建，含 SQLite 时的 `Prepare` / `Release` 与 prepared store） | ✅ |
| 2 | `mem/mem.go`：`Source<Name>` 常量 + 加进 `SourceKinds`（**改变扇出顺序**）+ 根目录解析函数 + cwd 编码函数 | ✅ |
| 3 | `mem/platforms.go`：`Platforms` map 增一项 | ✅ |
| 4 | `mem/api_test.go`：`isolateHome` **必须显式清掉新增的环境覆盖变量**（若该平台有） | 有覆盖变量时必改 |
| 5-9 | `dialogue.go` / `phase.go` / 各 `platform_<name>.go` / `sqlite_test.go` / `search.go` / CLI 层 | 条件 |

DSH 是第 4 项的反例：它只读 `homeDir()`、没有环境覆盖变量，`isolateHome` 因此无需改动。

> 第 4 项不是形式主义。`api_test.go:26-30` 的注释原文：漏一个就会让测试去读**开发机真实存在**
> 的那个平台的会话库，测试结果取决于**跑测试的机器上装了什么**，而失败信息只会说「多了一条匹配」。

---

## 校验与错误矩阵 {#validation-error-matrix}

| 阶段 | 条件 | 结果 | 可观测 |
|---|---|---|---|
| 路径 | 覆盖环境变量未设 + 默认根不存在 | 列出空列表 | 静默（正常） |
| 路径 | OpenCode `dbPath` 空或不存在 | **返回 nil，不告警** | 静默（正常） |
| 路径 | `--cwd` 快路径推出的目录不存在 | **退回全量扫描**，不返 0 | — |
| 路径 | 目录名非法百分号编码 | **返空串不抛错** | 静默 |
| JSONL | 行首字节非 `{` | 跳过，**不付 JSON 解析代价** | — |
| JSONL | 顶层不是对象 | 跳过 | — |
| JSONL | 字段形状不符 | 适配器各自处理 | 视适配器 |
| JSONL | 单行超过 64 块 | 重同步到下一行 | 静默 |
| 时间 | ISO 串无时区且是日期形 | 按 **UTC** | req:backend/jscompat-primitives#timezone-fork |
| 时间 | epoch 数字为 `0` | 判为「**没有时间戳**」而非 1970 | — |
| 时间 | 文件名时间戳解析失败 | 返空串，**不抛错** | — |
| 过滤 | 时间戳坏/缺 | **放行**（不过滤） | — |
| SQLite | 主库 `size < 100` | 拒 | `SQLiteParseError` |
| SQLite | 魔数 / 页大小不对 | 拒 | `SQLiteParseError` |
| SQLite | 目录不可写且无 `-shm` | 临时副本兜底 | 静默 |
| SQLite | 指纹三轮都不一致 | `SQLiteSnapshotUnstableError` | stderr |
| Devin | `main_chain_id` 的 tip 缺失 | **不猜**，返 `missingTip` | 告警 |
| Pi | `parentId` 成环 | `seen` 集合截断 | 静默（防死循环） |
| ZCode | `task_type == "subagent_child"` | 排除 | 静默（正常） |

---

## 正例 / 基例 / 反例 {#examples}

**正例**——加宿主时先落三处必改：

```go
// mem/mem.go
const SourceNew SourceKind = "new"
var SourceKinds = []SourceKind{ ..., SourceNew }   // 顺序被 ListAll 依赖

// mem/platforms.go
var Platforms = map[SourceKind]PlatformAdapter{
    SourceNew: {
        PhaseSupported: true,
        List:    NewListSessions,
        Extract: NewExtractDialogue,
        Search:  NewSearch,
        Collect: collectAdapter(CollectNewTurnsAndEvents),
    },
}
```

**基例**——时间戳坏了怎么办：**放行**，不是丢弃：

```go
// 基例：「不过滤」（filter.go:91，与上游 Number.isNaN(+t) 为真时 return true 一致）
func inRange(iso string, f Filter) bool {
    if iso == "" { return true }   // 「时间戳坏了」= 不过滤
    ...
}
```

**反例**——用 `immutable=1` 打开源库：

```text
错：file:/path/to/db?immutable=1  —— 静默忽略 WAL，返回陈旧快照。
    实测同一时刻 mode=ro 读到 2 行、immutable=1 报「表不存在」。
对：file:/path/to/db?mode=ro（sqliteReadOnlyDSN）
```

**反例**——不转义 DSN 里的 `#`：

```text
错：file:/data/hash#tag.db?mode=ro  → 静默打开一个叫 hash 的空库，报「表不存在」
对：sqliteReadOnlyDSN 先把 % ? # 转义再拼 DSN
```

---

## 必测项与断言点 {#test-assertions}

| 测试 | 断言点 | 文件 |
|---|---|---|
| 家目录隔离 | `isolateHome` **显式清掉每个覆盖变量**（新增有覆盖变量的宿主必须同步补） | `api_test.go:31` |
| SQLite 三轮 | 快照不稳定时重试 ≤ 3 次并返回 `SQLiteSnapshotUnstableError` | `sqlite_test.go` |
| DSN 转义 | 路径含 `%` / `?` / `#` 时打开的是**正确文件** | `sqlite_test.go` |
| 写禁令 | 全程无写：`mode=ro` + 指纹不变 + 临时副本不回写 | `sqlite_test.go` |
| JSONL 分块 | 跨块多字节字符按**逐块解码**产出 2×U+FFFD（与上游一致，非 0） | `jsonl_test.go:170` `TestReadJSONLCrossChunkMultibyte` |
| JSONL 提前停止 | 访问器返 `true` 后**不再读文件** | `jsonwire_test.go` |
| 0x7b 快速拒绝 | 非 `{` 开头的行不进入 JSON 解析 | `jsonwire_test.go` |
| `FindInJSONL` 上限 | `maxLines <= 0` 走默认 **200** | `jsonwire_test.go` |
| `inRange` 放行 | 时间戳缺失/不可解析时**返回 true** | `helpers_test.go` 的 `TestInRange` |
| `collectAdapter` nil 归一 | 返回的 `Turns` / `Events` **非 nil**（是 `[]` 不是 `null`） | 适配器用例 |
| 抽取前后逐字节对照 | 各平台 `Collect` 输出与 `testdata/parity/*.golden` **逐字节相同** | `parity_dump_test.go` |

### 为什么要有 golden 对照，而不是只看测试绿不绿

`parity_dump_test.go` 把各平台的提取结果渲染成一份确定性文本，与 `testdata/parity/*.golden`
逐字节比对。**基线是用「抽取之前」的代码生成的**（`git stash` 掉生产代码后跑 `-update-parity`），
所以「重构后仍然通过」就等于「一个字节都没变」。

这不能靠「测试没红」代替：这些分支在归并前几乎**没有断言**——例如「ZCode 无条件收录清洗后为空
的文本分片」这条差异，改错了照样全绿。夹具（`parity_fixture_test.go`）刻意只放**能区分实现**
的形态：

- 一条消息里多个 text 分片，中间夹一个**清洗后为空**的分片 → ZCode 输出 `a\n\n\n\nb`，其余
  平台输出 `a\n\nb`；
- 清洗后很短、但**原始长度 > 4000** 且以 `<INSTRUCTIONS>` 开头的注入 → 区分「按原始长度判引导
  轮次」与「按清洗后长度判」；
- `text` 不是字符串 / 键缺失 / 分片不是对象 / 空串分片；
- 一条命令里同时含 `task.py create` 与 `start`（走 `AppendTaskEvents` 两支）；
- **ZCode 的一条压缩摘要消息，它的唯一文本分片清洗后为空串** → 区分「按收录到的**分片数**丢弃」
  与「按 `merged == ""` 丢弃」。两种写法在这一条上给出不同结果，因为摘要分支排在末尾空白判定
  **之前**。

> **golden 覆盖面不等于平台数**：`core/internal/mem/testdata/parity/` 现有 7 份基线，DSH 尚无
> 对照。给 DSH 补夹具前，它的抽取行为只由 `platform_dsh_test.go` 单独兜住。

#### 怎么重建基线

基线必须由**抽取前**的代码产出，所以先退回生产代码、只留测试：

```bash
git stash push -- core/              # 只 stash 已跟踪的生产代码，未跟踪的测试文件原地保留
mv core/internal/mem/textparts.go /tmp/   # 新增的生产文件是未跟踪的，stash 不管它，必须手工移开
go test ./internal/mem -run TestParityDump -count=1 -update-parity
git diff --stat -- core/internal/mem/testdata    # 期望：无输出
mv /tmp/textparts.go core/internal/mem/textparts.go && git stash pop
```

**期望无输出是这一步的全部要害**：它同时证明「基线来自抽取前」（相同）与「抽取后没改行为」
（重写不出差异）。若有差异，先弄清是哪个平台的哪一行，再决定是基线过期还是改动真的变了行为。

改完实现若**确认输出应当变化**，用 `-update-parity` 重写基线，并在提交信息里写明变化点。

#### 变异验证：确认基线真的有判别力

golden 全绿**不等于**基线覆盖了每条差异。改动实现后按下面的表逐个验一遍，要求对应用例**红在
断言上**（红在编译上不算——那种变异只证明代码互相引用）：

| 变异 | 期望红在 |
|---|---|
| ZCode 的 `keepEmpty` 由 `true` 改 `false` | `zcode` 子用例：`\n\n\n\n` → `\n\n` |
| `rawLength` 改用清洗**后**的长度 | codex / grok / opencode / zcode：多出 `<INSTRUCTIONS>tail` 一轮 |
| ZCode 丢弃判定改判 `merged == ""` | `zcode` 子用例：压缩边界轮次消失 |

> 第三条曾**测不出来**——压缩摘要消息当时不在夹具里，变异后仍全绿。加判别点时把夹具与这张表
> 一起更新，否则下一个人会重复踩同一个空覆盖。

---

## Wrong vs Correct：告警 vs 静默 {#warning-vs-silent}

```go
// 错：给「没装这个平台」发告警 —— 没装 OpenCode 的机器上列表为空不是问题
if dbPath == "" || !exists(dbPath) {
    w.Add("opencode", "找不到会话库")
    return nil, nil
}

// 对：静默返回 nil（platform_opencode.go）；把告警留给「装了但读不动」——
//     后者才是需要用户动手的情况
```

**判据**：告警的门槛是「**用户能做什么**」。「没装 X」→ 用户要么装要么不用，都不是错误；
「装了但 schema 不匹配」→ 用户可能需要升级 X 或清缓存，值得告警。
