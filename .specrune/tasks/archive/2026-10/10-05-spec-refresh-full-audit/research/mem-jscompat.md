# internal/mem 与 internal/jscompat 事实清单

> 基线 `96e8726`。每条带 `文件:行号`。**纠正两处常见误述**：仓内无 `NewFilter`
> （等价物是 `Filter` 结构体 + `Filter.Resolve()`）；`mem` 没有 `Platform` **接口**，
> 抽象是「函数字段结构体 + map 描述符表」。

## 1. jscompat 为什么存在（`jscompat.go:1-18` 原文）

本仓有**两个上游**：`mem` 对译 Node（基准 `packages/core/test/mem/*.test.ts`），
`trellis` 对译 Python（需求规格 §28.1）。两边都要求磁盘格式、比较规则、时间格式
互相认得出对方写下的东西。这些规则里有一小撮是**语言语义**而不是业务逻辑，
**无法从「看起来对」推出来**，且必须**只有一份实现**——同一转换在两个包里有两种行为，
就会出现「同一份日志两处投影不同」的幽灵 bug，且每处单独看都自洽。

因此这里的函数**不做顺手优化**，每条偏离上游的可疑之处都写在注释里并附判定依据。

## 2. 公开 API 表

大小写折叠用 `golang.org/x/text/cases.Lower(language.Und)`（`jscompat.go:38`），
缓存于包级 `lowerCaser`。`language.Und` 因为 JS 的 `toLowerCase` 也语言无关
（带语言的是 `toLocaleLowerCase`，`:35-37`）。`LowerCase` 有 ASCII 快路径（`:51-68`）。

| 函数 | 签名 | 锚点 | 为什么不能用近似 |
|------|------|------|-----------------|
| `LowerCase` | `func(string) string` | `:50` | Go 用 Unicode **简单**映射，JS 用**完整**映射。U+0130 上分歧：`"İstanbul"` → JS `i̇stanbul`（i+U+0307）、Go `istanbul`。**后果不是「两边都匹配不上」而是「一边匹配另一边不匹配」** |
| `UTF16Length` | `func(string) int` | `:81` | JS 数 UTF-16 码元。`len()` 把中文按 3 倍算；`RuneCountInString` 又把 emoji 少算一半。**本包可观测**：`chunkChars` 默认 400，一段中文按字节只剩 133 字 |
| `RuneUnits` | `func(rune) int` | `:97` | `utf16.RuneLen` 对代理码元返 -1，兜一下避免原地打转 |
| `ByteToUnit` / `UnitToByte` / `UnitSlice` | — | `:108`/`:128`/`:149` | `UnitSlice` **声明了一处已知偏差**：码元偏移可能落在代理对中间，JS 切出孤立代理、Go 无法表示，向前取整到完整字符，最多少一个字符 |
| `Trim` / `TrimEnd` | — | `:175`/`:182` | JS 空白集与 Go `unicode.IsSpace` **不同**：JS 多 U+FEFF(BOM)、少 U+0085。`TrimEnd` **只去尾部**：正文里行首缩进是有意义的 |
| `Number` | `func(any) (float64,bool)` | `:189` | 拒绝 NaN/±Inf，**也拒绝字符串**——上游确实依赖这个区别（`seq` 写成字符串的日志被当成「没有 seq」） |
| `String` | `func(any) string` | `:217` | 只覆盖 JSON 能出现的标量。⚠️ 注释说「走 json 编码作为兜底」但 `default:` 分支实际 `return ""`（`:231-232`）——**注释与代码不一致，待核实** |
| `Truthy` | `func(any) bool` | `:240` | 刻意只接受真正的 bool `true`：上游用 `=== true`，把 `"true"`/1 当真会改变 lifecycle 投影结果 |
| `LocaleCompare` | `func(a,b string) int` | `:257` | 码点序近似 `localeCompare`。**两处已知差异**：标点相对顺序（ICU 按 DUCET，`+`(0x2B) 在 `.`(0x2E) 前）与同字母大小写。两处调用点字符集都让差异显不出来 |
| `ISOMillisFormat` | `"2006-01-02T15:04:05.000Z"` | `time.go:15` | **不能用 `time.RFC3339Nano`**：它对整数秒省略小数、对非整毫秒输出 6/9 位，而**排序与去重都建立在这些字符串上** |
| `MaxTimeMillis` | `8.64e15` | `time.go:18` | JS Date 范围 |
| `ToISOString` / `NowISO` / `ISOFromTime` / `ISODatePrefix` | — | `time.go:26/52/118/121` | 年份落在 0..9999 外时 JS 用**扩展年份**形（`+275760-09-13T…`，至少 6 位），Go `Format` 不自动这么写，手工拼 |
| `ParseISOMillis` / `ParseDate` | — | `time.go:84/109` | ok=false = NaN。**调用方据此区分「用户给的时间串写错了」（报错退出）与「数据里的时间戳坏了」（放行），所以这里不做任何兜底** |
| `DecodeUTF8Lossy` | `func([]byte) string` | `utf8lossy.go:23` | 见下 |

### 时区分叉（最易踩，`jscompat/time.go:54-61`）

- **仅日期形**（`2026-09-24` / `2026-09` / `2026`）→ 按 **UTC**
- **带时间的无时区形**（`2026-09-24T01:00:00`）→ 按 **本地**

同一份日志在 UTC+8 与 UTC 机器上解析成不同时刻。**不是缺陷，是 JS 既定规则**。

### UTF-8 有损解码（`utf8lossy.go:5-22` 原文）

遵循 Unicode「最大子部分」规则：`E4 B8` → 一个 U+FFFD；`E4 B8 2D 41` → U+FFFD + `-A`；
`FF FE FD` → 三个 U+FFFD。Go 标准库两个候选都不等价（`DecodeRune` 恒返 size=1 会多报，
`ToValidUTF8` 把连续非法字节折叠成一个会少报）。

**差别可观测**：会话文件按块读取，块边界可能落在多字节字符中间，于是「每块单独解码」
与「整个文件一起解码」结果不同。**分块方式与解码算法都得对齐**。

### 调用点（19 处）

`mem` 10 处全是薄包装（`casefold.go`、`dialogue.go`、`mem.go`、`sessions.go`、
`utf8lossy.go`、`utf16.go`）；`trellis` 3 处直接调用（`platform.go:56,59`、
`timeline.go:354,363`）。

**⚠️ 仓内重复实现**（与「必须只有一份实现」的立意相悖，应在 spec 记录并裁决）：
`Truthy`↔`mem.isTrue`、`ParseDate`↔`mem.ParseDate`、`ISOFromTime`↔`mem.isoFromTime`、
`ISODatePrefix`↔`mem.ISODatePrefix`、`Number`↔`mem.isFiniteNumber` ——
其中前四个**逐字符等价**。另有 ECMAScript 空白集在 `phase.go:194-200` 的
`isJSSpace` 里**内联重写**（cutset 未导出）。

## 3. mem 平台适配器矩阵

抽象是 `PlatformAdapter`（`platforms.go:25-43`）的函数字段：
`List` / `Extract` / `Search` / `Collect` / `PhaseSupported` / `Prepare` / `Release`。
签名一律带 `*Warnings`（`platforms.go:3-13` 原文：让「给这个平台加一条警告」
不需要改表、不需要改调用方，只改适配器自己）。

`TurnsAndEvents{ Turns; Events }`（`:19-22`）：**必须一起取** —— 事件里的轮次下标是
相对于同一次提取得到的对话数组的，分两次取再拼，下标会指向错的轮次。
`collectAdapter` 把双返回值适配器装成它，**nil 归一到空切片**（`[]` 才是「边界没找到」
的正确表达，`null` 不然）。

`Platforms` map（`:77-139`）7 项：**只有 OpenCode 的 `PhaseSupported` 是 false**
（会话表里没有等价于 task.py 事件的东西，part 表记的是子智能体内部工具调用；
硬凑窗口只会给出「看起来像 brainstorm 边界、实际不是」的下标）。
**这个不对称性没有任何文档记录。**

`SourceKinds` 顺序（`mem.go:50-53`）与 map 字面量顺序**不同**（Devin/Grok 互换），
`ListAll` 按 `SourceKinds` 迭代 → 扇出顺序影响排序相同时的稳定性，
注释明确要求固定它（`mem.go:46-49`）。

| 宿主 | 路径 | 格式 | 关键 schema | 过滤 |
|------|------|------|------------|------|
| Claude | `~/.claude/projects/<cwd-escaped>/<id>.jsonl` | JSONL | `type`=user/assistant；user 需 `content` 是字符串、assistant 需数组只取 `text` 块；`isCompactSummary` 标记压缩 | `--cwd` 快路径，**推出的目录不存在则退回全量扫描**（绝不静默返 0 条）；只取 `.jsonl` 且 `IsFile`（**符号链接为假**，刻意不顺着读）；`sameProject`；`inRangeOverlap` |
| Codex | `~/.codex/sessions/**/rollout-<ts>-<id>.jsonl` | JSONL | 首事件 `payload` 取元数据；事件 `payload.type` = message/function_call/agent_message/compacted | `walkDir` **用栈不用递归**（按日期分层、深度不可控）；文件名 regex 解析 UTC 时间戳；id 三级兜底 `??`，**只在 null/undefined 时下沉**，故用 `idTaken` 布尔区分「没取到」与「取到空串」 |
| Devin CLI | Unix `$XDG_DATA_HOME/devin/cli/sessions.db`；Windows `%APPDATA%\devin\cli\sessions.db`（**不是 XDG 下**）；覆盖 `DEVIN_DB_PATH` | SQLite WAL | `sessions{id,working_directory,created_at}`+`{last_activity_at,title,main_chain_id,hidden}`；`message_nodes{session_id,node_id,parent_node_id,chat_message}`，**`created_at` 不在必需列**（缺它按 0 而非报 schema 不匹配） | `hidden != 0` 跳过；`sameProject`；**message_nodes 是森林** —— 从 `main_chain_id` 沿父指针回溯才能丢掉分叉侧枝；**tip 缺失不猜**（不退而取 `max(node_id)`，那通常是被放弃的分叉），返回 `missingTip` + 告警；秒/毫秒自动判别（cutoff `1e12`）；`ScanTableWhere` 逐行解析，**原始 JSON 从不留在堆上** |
| Grok CLI | `~/.grok/sessions/<url-encoded-cwd>/<id>/chat_history.jsonl` | JSONL | `summary.json` 取 `info.id`/`info.cwd`；**`synthetic_reason` 判键是否存在**（JSON null 在 JS 里 `!== undefined` 也为真，同样要丢）；`compaction_meta` → 压缩边界；**同级 `session_search.sqlite` 是它自己的检索索引，刻意不读** | 目录名即 cwd 的快路径；必须存在 `chat_history.jsonl`；`updated` 空则退回文件 mtime；目录名非法百分号编码返空串不抛错 |
| OpenCode v2 | `$XDG_DATA_HOME/opencode` 或 `~/.local/share/opencode`（**所有平台都遵循 XDG，Windows 上落 `%USERPROFILE%\.local\share`**）；DB 解析顺序 `OPENCODE_DB` → `opencode.db` → 按 mtime 取最新 `opencode-<channel>.db` | SQLite | `session_v2{id,directory,time_created,time_updated}`（title/parent_id 宽松读取、**不进契约**）；`session_message{id,session_id,type,seq,time_created,data}`。**v2 把 v1 三表迁成两张**，本适配器只认 v2；分片不再有独立 part 表，assistant 分片内联在 `data.content`；压缩是独立消息类型 `type='compaction'` | `dbPath` 空或不存在 → **返回 nil 且不报任何告警**（没装 OpenCode 的机器上列出空列表不是问题）；只认 user/assistant/compaction，其余类型直接丢弃；`PhaseSupported: false` |
| Pi Agent | 默认 `~/.pi/agent/sessions/--<cwd>--/<ts>_<id>.jsonl`；覆盖 `PI_CODING_AGENT_DIR`/`PI_CODING_AGENT_SESSION_DIR` + 全局/项目 `settings.json` 的 `sessionDir` | JSONL | 首条必须 `type=="session"`；条目通过 `id`/`parentId` 构成**树**（回退/分叉过就不止一条链），提取走「最后一个条目所在的那条活跃分支」；`compaction` 条目**指名它保留下来的第一个条目**（更早的都还在活跃路径上，所以提取**不做截断**） | **多个会话根**（默认 + env + 全局 + 项目）按规范化绝对路径去重；同一文件可能从两个根被列出，**必须去重否则同一会话占两个结果位次**；`piActivePath` 有 `seen` 集合兜住**环形 parentId**（日志被截断或手工改过时可能成环，没有这道防线就是死循环） |
| ZCode（智谱） | `~/.zcode/cli/db/db.sqlite`；**刻意不读**旧 `~/.zcode/v2/sessions/*.json`（已被弃用）与 `~/.zcode/cli/rollout/*.jsonl`（会被定期清理的非持久化 IO 流） | SQLite WAL | `session{id,directory,time_created,time_updated}`+`{title,task_type}`；`message{id,session_id,data}`+`time_created`；`part{message_id,data}`+`time_created`。压缩写**两个**标记 | **`task_type === "subagent_child"` 一律排除**（list/search/extract 三处）；**没有「schema 不支持」告警档**（注释明写「别顺手补上——那会让告警的 code 与上游不一致」）；**不跳过空 id**；part 表**没有 `session_id`**，单会话读取要「先收出消息 id 再据此过滤」；`zcodeToISO` 比上游多一个上界判断（Infinity 会让 `toISOString()` 抛 RangeError 带崩命令，本实现退化成「没有时间戳」，理由是「一条荒谬的时间戳不该有中止整条命令的权力」） |

### 新增一个宿主要改哪几个文件

| # | 文件 | 必改？ |
|---|------|--------|
| 1 | `mem/platform_<name>.go`（新建，含 SQLite 时的 `Prepare`/`Release` 与 prepared store） | ✅ |
| 2 | `mem/mem.go`：`Source<Name>` 常量 + 加进 `SourceKinds`（**改变扇出顺序**）+ 根目录解析函数 + cwd 编码函数 | ✅ |
| 3 | `mem/platforms.go`：`Platforms` map 增一项 | ✅ |
| 4 | `mem/api_test.go`：`isolateHome` **必须显式清掉新增的覆盖变量**（原文：漏一个就会让测试去读**开发机真实存在**的那个平台的会话库，测试结果取决于跑测试的机器上装了什么，而失败信息只会说「多了一条匹配」） | ✅ |
| 5-9 | `dialogue.go` / `phase.go` / `sqlite_test.go` / `search.go` / CLI 层 | 条件 |

## 4. JSONL 解析契约

包头约束（`jsonl.go:9-20`）：**有界内存**（256KB 窗口推进、跨块 leftover 拼接）
+ **可提前停止**（要文件头信息时访问器返 true 即收手）。0x7b 快速拒绝：事件行几乎都以
`{` 开头，首字节不是它的行直接跳过，不付 JSON 解析代价。

**一句话契约：JSONL 层永不返回错误**，一切畸形输入静默跳过。这是「会话文件动辄几十 MB、
且可能正被平台写入」的必然结果。`ReadJSONFile` 读/解析失败都返 `(nil,false)`，
**调用方负责校验形状**。

顶层必须对象（能走到这里的行首字节都是 `{`，而只有对象能长这样，`jsonl.go:33`），
**JSONL 层不校验任何字段**——字段级校验全在各适配器。

三个读取器：`ReadJSONL` / `ReadJSONLFirst`（只读第一个可解析对象）/
`FindInJSONL`（最多扫 `maxLines` 行，`<=0` 走默认 **200**）。

时间戳三来源：ISO 字符串（走 `ParseISOMillis` → JS 时区分叉） / epoch 数字
（**必须先做类型判断再做值域裁剪**，否则 RangeError 会抛出行循环；范围 `(0, 8.64e15]`，
**epoch 0 被判为「没有时间戳」而不是 1970**） / 文件名内嵌（**解析不出来返回空串**——
上游在这里会抛 RangeError 带崩命令，畸形文件名不该有这种权力）。

区间过滤两个原语（`filter.go`）：
- `inRange`（单点）：**iso 为空或不可解析时放行** ——「时间戳坏了」在这里的表达是
  「不过滤」不是「过滤掉」（上游 `Number.isNaN(+t)` 为真时直接 return true）
- `inRangeOverlap`（**会话列表实际用这个**）：跨天长会话 created 早于 `--since`
  但仍活跃于窗口内，按单点判断会被丢掉，而这恰恰是最该被找回来的那种会话

## 5. SQLite 只读读取器

包头三段式（`sqlite.go:3-28`）：

1. **前提事实**：三个平台的会话库是 SQLite 且都跑 WAL、通常**还开着写连接**
2. **三条策略**：
   - 必须能看到未 checkpoint 的数据 —— `immutable=1` 会静默忽略 WAL 返回陈旧快照
     （实测：同一时刻 `mode=ro` 读到 2 行，`immutable=1` 报「表不存在」）
   - 必须永不写源库（不加锁、不 checkpoint、不覆写）
   - 快照必须自洽 —— 读前后各取指纹，不一致整轮重来（最多 **3** 次），再不行报
     「快照不稳定」；**这与「文件损坏」是两种失败**，调用方要给不同提示
3. **实现取舍**：上游是手写 SQLite 解析器（含 WAL 重放，1149 行），本仓换现代驱动
   —— 真引擎天然满足前两点，第三点用文件指纹补上。
   **唯一能力落差**：源库目录不可写且无 `-shm` 时只读连接无法自建 `-shm` 从而读不了
   WAL（上游进程内重放没这个限制）→ `openViaTempCopy` 兜底，**只复制、绝不回写**

### DSN 与转义（`sqlite.go:190-206`）

```go
var sqliteDSNEscaper = strings.NewReplacer("%", "%25", "?", "%3F", "#", "%23")
func sqliteReadOnlyDSN(mainPath string) string {
    slashed := strings.ReplaceAll(mainPath, "\\", "/")
    return "file:" + sqliteDSNEscaper.Replace(slashed) + "?mode=ro"
}
```

`file:` 开头的 DSN 被原样交给 SQLite 自己的 URI 解析器（驱动只是透传），而 SQLite
会对路径做百分号解码、把 `?` 当查询分隔符、`#` 当路径终止符。不转义则含这些字符的
路径会指向别的文件 —— **实测 `hash#tag.db` 不转义时会静默打开一个叫 `hash` 的空库
并报「表不存在」**。**空格与 `&` 实测无需转义**。

### 指纹与三轮流程

`sqliteStamp{size, modTime, info}`，`sameAs` 比 size + mtime + `os.SameFile`
（`sqlite.go:150-174`）。对应上游比较 `(size, mtimeMs, ctimeMs, dev, ino)`；Go 没有可移植
ctime，但 `os.SameFile` 覆盖了「文件被同名替换」这一类，比单纯比 size+mtime 更严。

`OpenSQLiteReadOnly`（`:216-273`）：取主库指纹 → `size < 100` 拒 → 验头（魔数
`SQLite format 3` + 页大小） → 取 `-wal` 指纹（**可选**） → 开句柄（CANTOPEN 且
`-wal` 存在 → 临时副本兜底） → 探测读 `SELECT count(*) FROM sqlite_master`
（**真正碰到库页，把结构性损坏暴露出来**） → 重取指纹比对 → 不一致则重来，**最多 3 次**。

失败两类消息固定、会原样出现在用户告警里：
`SQLiteSnapshotUnstableError` = `"SQLite main/WAL files changed while capturing a read snapshot: "`+path（`:118-122`）
/ `newSQLiteParse("cannot capture SQLite snapshot: "+path)`（`:272`）。

`readStable`（`:434-451`）在**每一次**读取前后各校验一次指纹；读失败时先看文件是不是变了
—— 是的话报「快照不稳定」而不是「读失败」，因为两种情况处置完全不同。

### 写禁令

`mem` 包任何位置都不得写源库：DSN 恒带 `mode=ro`、不加锁、不 checkpoint、
临时副本只复制不回写、Devin 用 `ScanTableWhere` 逐行解析（原始 JSON 从不留在堆上，
在跑的库光 `chat_message` 一列就有几百 MB TEXT）。