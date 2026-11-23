# JS 兼容原语（`internal/jscompat`）

> 覆盖与 JS 运行时逐位等价的原语清单、时区分叉、UTF-8 有损解码规则、仓内重复实现。
> 不覆盖：各自的消费者（见 req:backend/memory-guidelines#sqlite-reader、req:backend/injection-chain#modes-and-blocks）。

---

## 为什么这个包不做顺手优化 {#why-code-spec}

本仓有**两个上游**：`mem` 对译 Node，`specrune` 对译 Python（req:architecture#disk-key-background）。
两边都要求磁盘格式、比较规则、时间格式互相认得出对方写下的东西。

这些规则里有一小撮是**语言语义**而不是业务逻辑：无法从「看起来对」推出来（只有跑分歧用例
才知道错了），且必须只有一份实现——同一转换两种行为会出现「同一份日志两处投影不同」的
幽灵 bug，而**每处单独看都自洽**。

因此这里的函数**不做顺手优化**，每条偏离上游的可疑之处都写在注释里并附判定依据。

---

## 范围与触发 {#scope-and-triggers}

| 何时读本文 | 典型动作 |
|---|---|
| 任何包要做大小写折叠 / UTF-16 长度 / JS 空白集 / ISO 毫秒时间戳 / UTF-8 容错解码 | **先确认已有原语**，别写近似 |
| `rg "strings.ToLower\|strings.EqualFold"` 命中 | 逐处判「为什么这里是安全的」，判据见 req:backend/jscompat-primitives#full-vs-simple-mapping |
| 加一个 JS 语义原语 | 附上游等价表达式 + 分歧用例 |
| 发现「本可以用近似」 | 别改；先问「磁盘格式上落不落盘」 |

---

## 签名 {#signatures}

大小写折叠用 `cases.Lower(language.Und)`（`core/internal/jscompat/jscompat.go`，包级 `lowerCaser`）。**`language.Und`
因为 JS 的 `toLowerCase` 也语言无关**（带语言的是 `toLocaleLowerCase`）。

### 字符串与偏移原语

| 函数 | 签名 | 锚点 | 为什么不能用近似 |
|---|---|---|---|
| `LowerCase` | `func(string) string` | `core/internal/jscompat/jscompat.go` | Go 用 Unicode **简单**映射，JS 用**完整**映射。U+0130 上分歧：`"İstanbul"` → JS `i̇stanbul`（i + U+0307）、Go `istanbul`。**后果不是「两边都匹配不上」而是「一边匹配、另一边不匹配」** |
| `UTF16Length` | `func(string) int` | `core/internal/jscompat/jscompat.go` | JS 数 UTF-16 码元。`len()` 把中文按 3 倍算；`RuneCountInString` 又把 emoji 少算一半 |
| `RuneUnits` | `func(rune) int` | `core/internal/jscompat/jscompat.go` | `utf16.RuneLen` 对代理码元返 -1，兜成 1 避免原地打转 |
| `ByteToUnit` | `func(text string, byteOff int) int` | `core/internal/jscompat/jscompat.go` | 字节偏移 → UTF-16 单元偏移。偏移落在字符之间时**向前取整** |
| `UnitToByte` | `func(text string, unitOff int) int` | `core/internal/jscompat/jscompat.go` | 反向。取 n 个单元所涉字符的**首字节** |
| `UnitSlice` | `func(text string, start, end int) string` | `core/internal/jscompat/jscompat.go` | **声明了一处已知偏差**：单元偏移可能落在代理对中间，JS 切出孤立代理、Go 无法表示，向前取整到完整字符，**最多少一个字符** |
| `Trim` | `func(string) string` | `core/internal/jscompat/jscompat.go` | JS 空白集与 Go `unicode.IsSpace` **不同**：JS 多 U+FEFF(BOM)、少 U+0085。cutset 是 `jsSpaceCutset` |
| `IsSpace` | `func(rune) bool` | `core/internal/jscompat/jscompat.go` | 同一个 cutset 的**逐字符判定形式**，给 `strings.FieldsFunc` 这类调用点用 |
| `LocaleCompare` | `func(a, b string) int` | `core/internal/jscompat/jscompat.go` | 码点序近似 `localeCompare`。**两处已知差异**：标点相对顺序（ICU 按 DUCET，`+` 在 `.` 前）、同字母大小写（ICU `z` < `Z`，码点序 `Z` < `z`）。**两处调用点的字符集都让差异显不出来** |
| `DecodeUTF8Lossy` | `func([]byte) string` | `core/internal/jscompat/utf8lossy.go` | 见 req:backend/jscompat-primitives#utf8-lossy-decode |

### 时间原语

| 函数 / 值 | 签名 / 值 | 锚点 | 为什么不能用近似 |
|---|---|---|---|
| `ISOMillisFormat` | `"2006-01-02T15:04:05.000Z"` | `core/internal/jscompat/time.go` | **不能用 `time.RFC3339Nano`**：它对整数秒省略小数、对非整毫秒输出 6/9 位，而**排序与去重都建立在这些字符串上** |
| `MaxTimeMillis` | `8.64e15` | `core/internal/jscompat/time.go` | JS Date 范围 |
| `ToISOString` | `func(ms float64) (string, bool)` | `core/internal/jscompat/time.go` | 年份落在 0..9999 外时 JS 用**扩展年份**形（`+275760-09-13T…`，至少 6 位），Go `Format` 不自动这么写，**手工拼** |
| `ISOFromTime` | `func(t time.Time) string` | `core/internal/jscompat/time.go` | `t.UTC().Format(ISOMillisFormat)` |
| `ISODatePrefix` | `func(t time.Time) string` | `core/internal/jscompat/time.go` | `toISOString().slice(0, 10)`；不足 10 字节原样返回 |
| `ParseISOMillis` | `func(string) (float64, bool)` | `core/internal/jscompat/time.go` | 先试 `time.RFC3339Nano`（带 `Z` / `±HH:MM`），再按本地布局，最后按 UTC 日期形 |
| `ParseDate` | `func(string) (time.Time, bool)` | `core/internal/jscompat/time.go` | 转调 `ParseISOMillis` 后取 UTC `time.Time` |

> **`ok == false` 是 NaN，不是「解析失败」**。调用方据此区分「用户给的时间串写错了」
> （报错退出）与「数据里的时间戳坏了」（放行），**所以这里不做任何兜底**——加兜底会把这两个
> 语义合并掉。

---

## 时区分叉 {#timezone-fork}

| 形态 | 按哪个时区 |
|---|---|
| **仅日期形**（`2026-09-24` / `2026-09` / `2026`） | **UTC**（`utcISOLayouts`，`core/internal/jscompat/time.go`） |
| **带时间的无时区形**（`2026-09-24T01:00:00`） | **本地**（`localISOLayouts`，`core/internal/jscompat/time.go`） |

**同一份日志在 UTC+8 与 UTC 机器上解析成不同时刻。不是缺陷，是 JS 既定规则**（`core/internal/jscompat/time.go`
原文：「这不是缺陷而是 JS 的既定规则，上游继承了它，所以这里也照做」）。

**可观测后果**：跨机器比较 `--since` 过滤结果会不一致。**判据不是「这条时间戳看起来对吗」，
而是「它是日期形还是日期时间形」。**

---

## UTF-8 有损解码 {#utf8-lossy-decode}

遵循 Unicode「**最大子部分**」规则（对照 Node 的 `Buffer.prototype.toString("utf8")`）：

| 字节序列 | 结果 | 原因 |
|---|---|---|
| `E4 B8` | **一个** U+FFFD | 截断的合法头，两个字节已到最大子部分 |
| `E4 B8 2D 41` | U+FFFD + `-A` | `0x2D` 不是合法后继，**回退到头部之后** |
| `FF FE FD` | **三个** U+FFFD | 每个都不是合法头起始，**逐字节前进** |
| `E4 B8 E4 B8` | **两个** U+FFFD | 同上 |

**Go 标准库两个候选都不等价**：

| 候选 | 为什么不行 |
|---|---|
| `utf8.DecodeRune` | 对每个非法起始字节**只消费 1 字节** → 一个截断序列被拆成多个 U+FFFD，**多报** |
| `strings.ToValidUTF8` | 把**连续**非法字节折叠成一个 → **少报** |

> **为什么这个差别可观测**：会话文件**按块读取**，块边界可能落在多字节字符中间，于是
> 「每块单独解码」与「整个文件一起解码」结果不同。**分块方式与解码算法都得对齐**。
> 这条同时约束 `mem/jsonl.go` 的 256 KB 窗口：它是**逐块解码**再与 leftover 拼接
> （`jsonl.go` 的读循环：`chunk := leftover + decodeUTF8Lossy(...)`），不是把原始字节拼起来
> 整体解码——跨块切在字符中间时前者产出**两个** U+FFFD、后者产出零个；只有前者与上游一致。

首字节的合法性区间是**显式表**（`core/internal/jscompat/utf8lossy.go` 的 `DecodeUTF8Lossy`）：`0xC2..0xDF` / `0xE0`（首后继限
`0xA0`）/ `0xE1..0xEC` / `0xED`（限 `0x9F`）/ `0xEE..0xEF` / `0xF0`（限 `0x90`）/
`0xF1..0xF3` / `0xF4`（限 `0x8F`）。`0x80..0xC1` 与 `0xF5..0xFF` 直接进 `default` →
一个 U+FFFD、前进 1 字节。

---

## 仓内重复实现清单 {#duplicate-implementations}

「必须只有一份实现」是这个包存在的理由。**清单现状：`mem` 侧全部收敛为转发，无第二份实现。**

| jscompat 原语 | `mem` 侧现状 |
|---|---|
| `LowerCase` | `mem.Lower`（`core/internal/mem/casefold.go`）→ `jsLowerCase`（`core/internal/mem/casefold.go`）→ `jscompat.LowerCase` |
| `Trim` | `jsTrim`（`core/internal/mem/dialogue.go`）转发 |
| `UTF16Length` | `utf16Length`（`core/internal/mem/dialogue.go`）转发 |
| `ByteToUnit` / `UnitToByte` / `UnitSlice` | `core/internal/mem/utf16.go` / `:27` / `:30` 三个转发 |
| `MaxTimeMillis` / `ToISOString` | `core/internal/mem/mem.go` 常量引用 / `jsToISOString`（`core/internal/mem/mem.go`）转发 |
| `ParseISOMillis` | `parseISOMillis`（`core/internal/mem/mem.go`）转发 |
| `ParseDate` | `mem.ParseDate`（`core/internal/mem/mem.go`）转发；`ISOString`（`:423`）、`ISODatePrefix`（`:426`）同 |
| `IsSpace` | 直接调用（`core/internal/mem/phase.go`、`core/internal/mem/search.go`） |
| `LocaleCompare` | `jsLocaleCompare`（`core/internal/mem/sessions.go`）转发 |
| `DecodeUTF8Lossy` | `decodeUTF8Lossy`（`core/internal/mem/utf8lossy.go`）转发 |

**转发 ≠ 重复。** 这些包装各是一行 `return jscompat.XXX(...)`，**不持有任何实现**。保留它们是
因为 `mem` 是对外 API 出口（`internal/cli` 在用）；删掉会把 CLI 推向 `jscompat`，那是另一个决定。

**非 JS 原语但同样只该有一份**：

| 项 | 现状 |
|---|---|
| `mem.Recency`（平台排序键） | `core/internal/mem/sessions.go` 单一实现，CLI 复用 |
| `ui.PadRight`（UI 宽度补齐） | `core/internal/ui/feedback.go` 单一实现；宽度按 **rune** 计 |

**不属于本清单**：`mem.isTrue` / `mem.isFiniteNumber` 仍留在 `mem`，但仓内只有这一份
（`jscompat.Truthy` / `jscompat.Number` 已删除），没有可对照的第二实现。若将来恢复那两个原语，
应让 `mem` 改调 `jscompat`，而不是就地再写一遍。

### 调用点分布

| 包 | 处数 | 性质 |
|---|---|---|
| `mem` | **17 处引用** | 15 处一层转发 + 2 处直接调用（`core/internal/mem/phase.go`、`core/internal/mem/search.go`）；另有 1 行注释（`core/internal/mem/sessions.go`）不算 |
| `specrune` | **5 处调用** | `core/internal/specrune/platform.go`、`:60`、`core/internal/specrune/timeline.go`、`:348`、`:375`；另有 2 行注释（`core/internal/specrune/platform.go`、`core/internal/specrune/timeline.go`）不算 |

> **计数纪律**：`rg "jscompat\." core/internal/<pkg>` 会把**注释里提到**的行也算进去。
> 把注释算成调用点，会让「还有没有第二份实现」这个问题彻底查不清。

---

## 校验与错误矩阵 {#validation-error-matrix}

| 函数 | 输入 | 返回 | 依据 |
|---|---|---|---|
| `LowerCase` | ASCII-only | 快路径，直接字节改写 | 值域被构造约束成 ASCII |
| `LowerCase` | 含非 ASCII | `lowerCaser.String`（完整映射） | — |
| `ByteToUnit` | `byteOff <= 0` / `>= len` | `0` / `UTF16Length(text)` | 夹紧 |
| `UnitToByte` | `unitOff <= 0` | `0` | 夹紧 |
| `UnitSlice` | `start < 0` / `end > n` / `start >= end` | 夹紧 / 夹紧 / `""` | 同 `String.prototype.slice` |
| `LocaleCompare` | 标点 / 同字母大小写 | **码点序**（与 ICU 不同） | 两处调用点字符集让差异显不出来 |
| `UnitSlice` | 单元偏移落在代理对中间 | **向前取整，少一个字符** | 已声明偏差 |
| `ToISOString` | 年份 < 0 或 > 9999 | **扩展年份形** `±YYYYYY-…` | 手工拼 |
| `ToISOString` | `|ms| > MaxTimeMillis` 或 NaN | `("", false)` | 对应 JS RangeError |
| `ParseISOMillis` / `ParseDate` | 空串或无法解析 | `(0/false)` / `(零值/false)` | 等于 NaN，不做兜底 |
| `ParseISOMillis` | 日期形无时区 | 按 **UTC** | req:backend/jscompat-primitives#timezone-fork |
| `ParseISOMillis` | 日期时间形无时区 | 按**本地** | req:backend/jscompat-primitives#timezone-fork |
| `DecodeUTF8Lossy` | 截断的多字节头 | **一个** U+FFFD，吃掉已消费的合法前缀 | 最大子部分 |
| `DecodeUTF8Lossy` | 非法首字节 | 一个 U+FFFD，**前进 1** | 逐字节 |

---

## 正例 / 基例 / 反例 {#examples}

**正例**——需要折叠时：

```go
// 对：落盘键、会话键、检索关键词
key := jscompat.LowerCase(raw)
if strings.Contains(jscompat.LowerCase(line), kw) { continue }   // timeline.go:375
```

**基例**——值域被构造约束成 ASCII 时，`strings.ToLower` 是安全的（**要写清理由**）：

```go
// 基例：commitTokenRe 已限定 7-40 位十六进制 → 大小写映射不可能分叉
oid := strings.ToLower(oidPart)   // session.go:266
```

**反例**——用近似：

```go
// 错：Go 的简单映射。SPECRUNE_PLATFORM=İstanbul 会落成两个不同的键
k := strings.ToLower(os.Getenv("SPECRUNE_PLATFORM"))

// 对：完整映射（platform.go:57）
k := jscompat.LowerCase(os.Getenv("SPECRUNE_PLATFORM"))
```

**反例**——用 `time.RFC3339Nano`：

```text
错：2026-09-24T01:00:00Z          （省略小数，Go 与 JS 不一致）
    2026-09-24T01:00:00.123456789Z（9 位小数，JS 只到 3 位）
    → 排序结果不同、去重漏判
对：jscompat.ISOMillisFormat = "2006-01-02T15:04:05.000Z"（time.go:13）
```

---

## 必测项与断言点 {#test-assertions}

`core/internal/jscompat/` 有自己的测试文件（`jscompat_test.go`，45 个用例）。下表列出判据与
**当前承载它的用例**——判据是祈使句，不要读成「只要现有的绿就行」。

| 测试 | 断言点 | 现状 |
|---|---|---|
| 完整大小写映射 | U+0130（`İstanbul`）→ i + U+0307，**不是** `istanbul` | `core/internal/jscompat/jscompat_test.go` `TestLowerCaseTurkishI`；间接：`mem/casefold_test.go`、`core/internal/specrune/platform_test.go` |
| slug 折叠的 U+0130 子用例 | 同上，slug 路径 | `core/internal/specrune/initbootstrap_test.go` `TestSlugifyDeveloperName`（**函数名不是 `TestSlugify`**） |
| UTF-16 长度 | emoji 算 **2**、中文算 **1** | `core/internal/jscompat/jscompat_test.go` |
| 单元/字节互转 | 偏移落在多字节字符内部时向前取整 | `core/internal/jscompat/jscompat_test.go` |
| `UnitSlice` 代理对边界 | 已声明偏差**被锁死**（不修，因为 Go 无法表示） | `core/internal/jscompat/jscompat_test.go` |
| ISO 毫秒格式 | 整数秒**保留 `.000`**、非整毫秒**恰好 3 位** | `core/internal/jscompat/jscompat_test.go` / `:295` |
| 扩展年份 | 年份 275760 → `+275760-…`，**至少 6 位** | `core/internal/jscompat/jscompat_test.go` / `:349` |
| 时区分叉 | 日期形按 UTC、日期时间形按本地，**两条各一个用例** | `core/internal/jscompat/jscompat_test.go` / `:409`；`core/internal/mem/time_test.go` / `:87` |
| 有损解码 | `E4 B8` → **1** 个 U+FFFD；`FF FE FD` → **3** 个 | `core/internal/jscompat/jscompat_test.go`；`mem/utf8lossy_test.go` |
| 跨块解码 | 多字节字符被块边界切开时产出 **2×U+FFFD** | `core/internal/mem/jsonl_test.go` `TestReadJSONLCrossChunkMultibyte` |
| 变异验证 | 退回 `strings.ToLower` 时 U+0130 子用例**变红** | 见 req:backend/testing-guidelines#assertion-choice |

> **时区分叉必须两条各一个用例。** 两条形态只测一条时，另一条退回单一时区时**全绿通过**——
> 漏改的正是没被断言的那条。

---

## Wrong vs Correct：完整映射 vs 简单映射 {#full-vs-simple-mapping}

```go
// 错：strings.ToLower 走 Unicode 简单映射
fmt.Println(strings.ToLower("İstanbul"))
// 输出：istanbul

// 对：jscompat.LowerCase 走完整映射
fmt.Println(jscompat.LowerCase("İstanbul"))
// 输出：i̇stanbul（i + U+0307），与 JS toLowerCase 一致
```

**判据**：问三个问题，缺一不可。

1. **这个值的来源是什么？** —— 任意用户输入（环境变量、标题、路径）才需要完整映射；
   正则/字面量约束出的 ASCII 不需要。
2. **它下游流到哪？** —— 落盘键、会话键、跨进程比较面就需要；纯进程内展示就不需要。
3. **偏离上游的后果是什么？** —— 不是「两边都匹配不上」，而是「**一边匹配、另一边不匹配**」——
   后者更难查，因为它在**两边各自的测试里都是绿的**。

---

## 待裁决 {#open-questions}

| 项 | 现状 |
|---|---|
| `LocaleCompare` 的两处已知差异 | 标点相对顺序、同字母大小写（`core/internal/jscompat/jscompat.go`） |
| `UnitSlice` 代理对边界偏差 | 最多少一个字符（`core/internal/jscompat/jscompat.go`） |

**本文件只记录，不裁决。**
