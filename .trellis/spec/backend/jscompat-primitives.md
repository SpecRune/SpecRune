# JS 兼容原语（`internal/jscompat`）

> 覆盖与 JS 运行时逐位等价的原语清单、时区分叉、UTF-8 有损解码规则，
> 以及**仓内与之重复的实现**。
> 不覆盖：它们各自的消费者（见 [memory-guidelines.md](./memory-guidelines.md)、
> [injection-chain.md](./injection-chain.md)）。
> **本文描述现状，不是愿望清单。**

---

## 为什么这个包**不做顺手优化**

本仓有**两个上游**：`mem` 对译 Node（基准 `packages/core/test/mem/*.test.ts`），
`trellis` 对译 Python（需求规格 §28.1）。两边都要求磁盘格式、比较规则、时间格式
互相认得出对方写下的东西。

这些规则里有一小撮是**语言语义**而不是业务逻辑：

- **无法从「看起来对」推出来** —— 只有跑分歧用例才知道错了；
- **必须只有一份实现** —— 同一转换在两个包里有两种行为，就会出现
  「同一份日志两处投影不同」的幽灵 bug，且**每处单独看都自洽**。

因此这里的函数**不做顺手优化**，每条偏离上游的可疑之处都写在注释里并附判定依据
（`jscompat.go:1-18` 包注释）。

---

## 1. 范围与触发

| 何时读本文 | 典型动作 |
|---|---|
| 任何包要做大小写折叠 / UTF-16 长度 / JS 空白集 / ISO 毫秒时间戳 / UTF-8 容错解码 | **先确认已有原语**，别写近似 |
| `rg "strings.ToLower\|strings.EqualFold"` 命中 | 逐处判「为什么这里是安全的」 |
| 加一个 JS 语义原语 | 附上游等价表达式 + 分歧用例 |
| 发现「本可以用近似」 | 别改；先问「磁盘格式上落不落盘」 |

---

## 2. 签名与「为什么不能用近似」

大小写折叠用 `golang.org/x/text/cases.Lower(language.Und)`（`jscompat.go:38`），
缓存于包级 `lowerCaser`。**`language.Und` 因为 JS 的 `toLowerCase` 也语言无关**
（带语言的是 `toLocaleLowerCase`，`jscompat.go:35-37`）。
`LowerCase` 有 ASCII 快路径（`:51-68`）。

| 函数 | 签名 | 锚点 | 为什么不能用近似 |
|---|---|---|---|
| `LowerCase` | `func(string) string` | `jscompat.go:50` | Go 用 Unicode **简单**映射，JS 用**完整**映射。U+0130 上分歧：`"İstanbul"` → JS `i̇stanbul`（i + U+0307）、Go `istanbul`。**后果不是「两边都匹配不上」而是「一边匹配、另一边不匹配」**（`:45-49`） |
| `UTF16Length` | `func(string) int` | `:81` | JS 数 UTF-16 码元。`len()` 把中文按 3 倍算；`RuneCountInString` 又把 emoji 少算一半。**本包可观测**：`chunkChars` 默认 400，一段中文按字节只剩 133 字 |
| `RuneUnits` | `func(rune) int` | `:97` | `utf16.RuneLen` 对代理码元返 -1，兜一下避免原地打转 |
| `ByteToUnit` | `func(text string, byteOff int) int` | `:108` | 字节偏移 → UTF-16 单元偏移。偏移落在字符之间时**向前取整** |
| `UnitToByte` | `func(text string, unitOff int) int` | `:128` | 反向。取 n 个单元所涉字符的**首字节**，其余截掉 |
| `UnitSlice` | `func(text string, start, end int) string` | `:149` | **声明了一处已知偏差**（`:145-148`）：单元偏移可能落在代理对中间，JS 切出**孤立代理**、Go 无法表示，向前取整到完整字符，**最多少一个字符** |
| `Trim` | `func(string) string` | `:175` | JS 空白集与 Go `unicode.IsSpace` **不同**：JS 多 U+FEFF(BOM)、少 U+0085 |
| `TrimEnd` | `func(string) string` | `:182` | **只去尾部**：正文里行首缩进是有意义的。YAML 片段要**保留**行首缩进，直接整体 trim 会糊掉 |
| `Number` | `func(any) (float64, bool)` | `:189` | 拒绝 NaN/±Inf，**也拒绝字符串**——上游确实依赖这个区别（`seq` 写成字符串的日志被当成「没有 seq」，`:186-188`） |
| `String` | `func(any) string` | `:217` | 只覆盖 JSON 能出现的标量 |
| `Truthy` | `func(any) bool` | `:240` | 刻意**只接受真正的 bool `true`**：上游用 `=== true`，把 `"true"` / 1 当真会改变 lifecycle 投影结果 |
| `LocaleCompare` | `func(a, b string) int` | `:257` | 码点序近似 `localeCompare`。**两处已知差异**：① 标点相对顺序（ICU 按 DUCET，`+`(0x2B) 在 `.`(0x2E) 前）② 同字母大小写（ICU `z` < `Z`，码点序 `Z` < `z`，`:248-250`）。**两处调用点的字符集都让差异显不出来** |
| `DecodeUTF8Lossy` | `func([]byte) string` | `utf8lossy.go:23` | 见 §4 |

> **`String` 的一处不一致（待裁决）**：注释说「走 json 编码作为兜底」
> （`jscompat.go:216`），但 `default:` 分支**实际 `return ""`**
> （`jscompat.go:231-232`）。注释与代码不一致。现状记录在此，**改动属另一次裁决**。

### 时间原语

| 函数 | 签名 / 值 | 锚点 | 为什么不能用近似 |
|---|---|---|---|
| `ISOMillisFormat` | `"2006-01-02T15:04:05.000Z"` | `time.go:15` | **不能用 `time.RFC3339Nano`**：它对整数秒省略小数、对非整毫秒输出 6/9 位，而**排序与去重都建立在这些字符串上**（`time.go:12-14`） |
| `MaxTimeMillis` | `8.64e15` | `time.go:18` | JS Date 范围 |
| `ToISOString` | `func(ms float64) (string, bool)` | `time.go:26` | 年份落在 0..9999 外时 JS 用**扩展年份**形（`+275760-09-13T…`，至少 6 位），Go `Format` 不自动这么写，**手工拼**（`:24-25`） |
| `NowISO` | `func() (string, bool)` | `time.go:52` | `new Date().toISOString()` |
| `ISOFromTime` | `func(t time.Time) string` | `time.go:118` | `t.UTC().Format(ISOMillisFormat)` |
| `ISODatePrefix` | `func(t time.Time) string` | `time.go:121` | 日期前缀，供目录名/键使用 |
| `ParseISOMillis` | `func(string) (float64, bool)` | `time.go:84` | ok=false **等于 NaN** |
| `ParseDate` | `func(string) (time.Time, bool)` | `time.go:109` | 同上 |
| `TrimLines` | `func(string) []string` | `time.go:130` | JS `.split("\n")` 等价 |

> **`ok == false` 是 NaN，不是「解析失败」**（`time.go:21-22`）。**调用方据此区分**
> 「用户给的时间串写错了」（报错退出）与「数据里的时间戳坏了」（放行），
> **所以这里不做任何兜底**。加兜底会把这两个语义合并掉。

---

## 3. 时区分叉（最易踩，`time.go:54-61`）

| 形态 | 按哪个时区 |
|---|---|
| **仅日期形**（`2026-09-24` / `2026-09` / `2026`） | **UTC** |
| **带时间的无时区形**（`2026-09-24T01:00:00`） | **本地** |

`localISOLayouts`（`time.go:62-70`）是「按本地时区解析」的布局表。

**同一份日志在 UTC+8 与 UTC 机器上解析成不同时刻。不是缺陷，是 JS 既定规则**
（`time.go:54-61` 原文：「也不是缺陷——JS 两种形态都按**时间戳即真值**处理」）。

**可观测后果**：跨机器比较 `--since` 过滤结果会不一致。**判据不是「这条时间戳
看起来对吗」，而是「它是日期形还是日期时间形」。**

---

## 4. UTF-8 有损解码（`utf8lossy.go:5-22`）

遵循 Unicode「**最大子部分**」规则（对照 Node 的 `Buffer.prototype.toString("utf8")`）：

| 字节序列 | 结果 | 原因 |
|---|---|---|
| `E4 B8` | **一个** U+FFFD | 截断的合法头，两个字节已到最大子部分 |
| `E4 B8 2D 41` | U+FFFD + `-A` | `0x2D` 不是合法后继，**回退到头部之后** |
| `FF FE FD` | **三个** U+FFFD | 每个都不是合法头起始，**逐字节前进** |
| `E4 B8 E4 B8` | **两个** U+FFFD | 同上 |

**Go 标准库两个候选都不等价**（`utf8lossy.go:17-19`）：

| 候选 | 为什么不行 |
|---|---|
| `utf8.DecodeRune` | 恒返 `size = 1` → **多报** U+FFFD |
| `strings.ToValidUTF8` | 把**连续**非法字节折叠成一个 → **少报** |

> **为什么这个差别可观测**：会话文件**按块读取**，块边界可能落在多字节字符中间。
> 于是「每块单独解码」与「整个文件一起解码」结果不同。
> **分块方式与解码算法都得对齐**（`utf8lossy.go:20-22`）。
> 这条同时约束 `mem/jsonl.go` 的 256KB 窗口：leftover 必须按**原始字节**拼接，
> 解码在拼接之后做（`jsonl.go:39-41`）。

实现里**首字节的合法性区间是显式表**（`utf8lossy.go:42-64`）：
`0xC2..0xDF` / `0xE0`（首后继限 `0xA0`）/ `0xE1..0xEC` / `0xED`（限 `0x9F`）/
`0xEE..0xEF` / `0xF0`（限 `0x90`）/ `0xF1..0xF3` / `0xF4`（限 `0x8F`）。
`0x80..0xC1` 与 `0xF5..0xFF` 直接进 `default` → 一个 U+FFFD、前进 1 字节。

---

## 5. 仓内重复实现清单（**与立意相悖，待裁决**）

「必须只有一份实现」是这个包存在的理由，但仓内**确实有第二份**。
本节**只记录现状并给出证据**，不写裁决结论。

| jscompat 原语 | 仓内重复实现 | 等价性 |
|---|---|---|
| `Truthy` | `mem.isTrue` `mem/mem.go:802` | 逐字符等价 |
| `ParseDate` | `mem.ParseDate` `mem/mem.go:419` | 逐字符等价 |
| `ISOFromTime` | `mem.isoFromTime` `mem/mem.go:394` | 逐字符等价 |
| `ISODatePrefix` | `mem.ISODatePrefix` `mem/mem.go:434` | 逐字符等价 |
| `Number` | `mem.isFiniteNumber` `mem/mem.go:809` | 签名不同（收 `float64` 而非 `any`），语义近似 |
| ECMAScript 空白集 | `mem/phase.go:194` 的 `isJSSpace` **内联重写**（`jsSpaceCutset` 未导出） | 值域一致但**是两份代码** |

**前四个逐字符等价。** 任何一侧修 bug 都会让另一侧静默漂移——
这正是本包要防的那类幽灵 bug，只是发生在仓内而不是跨上游。

### 调用点分布

| 包 | 处数 | 性质 |
|---|---|---|
| `mem` | **13** | **全是薄包装**（`casefold.go` / `dialogue.go` / `mem.go` / `sessions.go` / `utf8lossy.go` / `utf16.go`） |
| `trellis` | **4** | **直接调用**：`platform.go:56`、`:59`、`timeline.go:354`、`:363` |

> **计数纪律**：两条数法不一样，**不要混**。`mem` 的 13 是「`jscompat.` 出现次数」
> （全是调用）；`trellis` 的 4 是**调用点**——`rg "jscompat\." core/internal/trellis`
> 得 6 条命中，其中 `platform.go:46` 与 `timeline.go:349` 是**注释里提到**的，
> 不是调用。写「trellis 6 处」会把两条注释算成调用点。

**判据**：在 `mem` 里重复定义原语的理由是「不 import 也要用」；但 `mem` **本来就
import `jscompat`**（13 处调用）。**这不是技术约束，是历史分层残留。**

---

## 6. 校验与错误矩阵

| 函数 | 输入 | 返回 | 依据 |
|---|---|---|---|
| `LowerCase` | ASCII-only | 快路径，直接字节改写（`:60-68`） | 值域被构造约束成 ASCII |
| `LowerCase` | 含非 ASCII | `lowerCaser.String`（完整映射） | — |
| `Number` | `float64` NaN/±Inf | `(0, false)` | 对应 JS `Number.isFinite` |
| `Number` | `string` | `(0, false)` | **刻意**：上游区分 typeof |
| `String` | `nil` | `"null"`（`:219-220`） | 对齐 `String(null)` |
| `String` | 非标量（对象/数组） | **`""`**（`:231-232`） | ⚠️ 与注释不一致，见 §2 |
| `Truthy` | `"true"` / `1` | **`false`** | 对齐 `=== true` |
| `LocaleCompare` | 标点 / 同字母大小写 | **码点序**（与 ICU 不同） | 两处调用点字符集让差异显不出来 |
| `UnitSlice` | 单元偏移落在代理对中间 | **向前取整，少一个字符** | 已声明偏差 |
| `ToISOString` | 年份 < 0 或 > 9999 | **扩展年份形** `+YYYYYY-…` | 手工拼 |
| `ToISOString` | `|ms| > MaxTimeMillis` 或 NaN | `("", false)` | 对应 JS RangeError |
| `ParseISOMillis` / `ParseDate` | 无法解析 | `(0/零值, false)` | **等于 NaN，不做兜底** |
| `ParseISOMillis` | 日期形无时区 | 按 **UTC** | 见 §3 |
| `ParseISOMillis` | 日期时间形无时区 | 按**本地** | 见 §3 |
| `DecodeUTF8Lossy` | 截断的多字节头 | **一个** U+FFFD | 最大子部分 |
| `DecodeUTF8Lossy` | 非法首字节 | 一个 U+FFFD，**前进 1** | 逐字节 |

---

## 7. 正例 / 基例 / 反例

**正例**——需要折叠时：

```go
// 对：落盘键、会话键、检索关键词
key := jscompat.LowerCase(raw)
if !strings.Contains(jscompat.LowerCase(line), kw) { continue }  // timeline.go:363
```

**基例**——值域被构造约束成 ASCII 时，`strings.ToLower` 是安全的（**要写清理由**）：

```go
// 基例：commitTokenRe 已限定 7-40 位十六进制 → 大小写映射不可能分叉
oid := strings.ToLower(tok)   // session.go:624,642
```

**反例**——用近似：

```go
// 错：Go 的简单映射。SPECRUNE_PLATFORM=İstanbul 会落成两个不同的键
k := strings.ToLower(os.Getenv("SPECRUNE_PLATFORM"))

// 对：完整映射（platform.go:56）
k := jscompat.LowerCase(os.Getenv("SPECRUNE_PLATFORM"))
```

**反例**——用 `time.RFC3339Nano`：

```text
错：2026-09-24T01:00:00Z      （省略小数，Go 与 JS 不一致）
    2026-09-24T01:00:00.123456789Z （9 位小数，JS 只到 3 位）
    → 排序结果不同、去重漏判
对：jscompat.ISOMillisFormat = "2006-01-02T15:04:05.000Z"（time.go:15）
```

---

## 8. 必测项与断言点

> **⚠️ 先读这条**：`core/internal/jscompat/` **一个测试文件都没有**（只有 `jscompat.go`、
> `time.go`、`utf8lossy.go` 三个源文件）。下表右列写「**无覆盖**」的行**当前没有任何
> 用例**——本包的行为全靠消费者（`mem` / `trellis`）的用例间接兜住，而**间接覆盖
> 依赖消费者的取值集合**：一旦调用点不再传那个字符，原语就静默失去唯一的回归网。
> 「必测项」一节天然是**祈使句**（应该测什么），但**不要**把「无覆盖」读成「已覆盖」。

| 测试 | 断言点 | 现状 |
|---|---|---|
| 完整大小写映射 | U+0130（`İstanbul`）→ i + U+0307，**不是** `istanbul` | 间接：`mem/casefold_test.go`（`TestJSLowerCaseMatchesNode` / `TestStringToLowerWouldDiverge`）、`trellis/platform_test.go:12`（`TestDetectPlatformFullCaseMapping`） |
| slug 折叠的 U+0130 子用例 | 同上，slug 路径 | `trellis/initbootstrap_test.go:16` `TestSlugifyDeveloperName`（**函数名不是 `TestSlugify`**） |
| Final_Sigma | **词尾** `ς`（U+03C2）而非常见的 `σ`（U+03C3） | **无覆盖** |
| UTF-16 长度 | emoji 算 **2**、中文算 **1** | **无覆盖**（`UTF16Length` / `RuneUnits` 全仓零测试引用） |
| 单元/字节互转 | 偏移落在多字节字符内部时向前取整 | **无覆盖**（`ByteToUnit` / `UnitToByte` / `UnitSlice` 零测试引用） |
| `UnitSlice` 代理对边界 | 已声明偏差**被锁死**（不修，因为 Go 无法表示） | **无覆盖** |
| ISO 毫秒格式 | 整数秒**保留 `.000`**、非整毫秒**恰好 3 位** | **无覆盖**（`ISOMillisFormat` 零测试引用） |
| 扩展年份 | 年份 275760 → `+275760-…`，**至少 6 位** | 间接：`mem/time_test.go` `TestToISOFromEpoch` |
| 时区分叉 | 日期形按 UTC、日期时间形按本地，**两条各一个用例** | 有：`mem/time_test.go` `TestJSISOStringLocalRules` / `TestParseISOMillisMatchesNode` |
| `Truthy` | `"true"` / `1` / `true` 三态分别断言 | **无覆盖** |
| `Number` | 字符串被拒（对应「`seq` 是字符串 = 没有 seq」） | **无覆盖** |
| 有损解码 | `E4 B8` → **1** 个 U+FFFD；`FF FE FD` → **3** 个 | 有：`mem/utf8lossy_test.go`（`TestDecodeUTF8LossyFixed` / `TestDecodeUTF8LossyCorpus`） |
| 分块一致性 | 同一文件按不同块大小解码，结果**逐字节相同** | `mem/jsonwire_test.go` |
| 变异验证 | 退回 `strings.ToLower` 时 `TestSlugifyDeveloperName` / `TestDetectPlatformFullCaseMapping` 的 U+0130 子用例**变红** | 见 quality-guidelines.md |

> **时区分叉必须两条各一个用例。** 两条形态只测一条时，另一条退回单一时区时
> **全绿通过**——漏改的正是没被断言的那条（同族形态逐条列全，见
> `quality-guidelines.md`「测试纪律」）。

---

## 9. Wrong vs Correct：完整映射 vs 简单映射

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
3. **偏离上游的后果是什么？** —— 不是「两边都匹配不上」，而是
   「**一边匹配、另一边不匹配**」（`jscompat.go:48-49`）——后者更难查，
   因为它在**两边各自的测试里都是绿的**。

---

## 10. 待裁决

| 项 | 现状 | 证据 |
|---|---|---|
| `String` 的注释与代码不一致 | 注释说「json 编码兜底」，`default:` 实际 `return ""` | `jscompat.go:216` vs `:231-232` |
| `mem` 里的四份逐字符等价副本 | `isTrue` / `ParseDate` / `isoFromTime` / `ISODatePrefix` | 见 §5 |
| `mem/phase.go` 内联重写 ECMAScript 空白集 | `isJSSpace`（cutset 未导出） | `mem/phase.go:194-200` |
| `LocaleCompare` 的两处已知差异 | 标点相对顺序、同字母大小写 | `jscompat.go:245-250` |
| `UnitSlice` 代理对边界偏差 | 最多少一个字符 | `jscompat.go:145-148` |

**本文件只记录，不裁决。** 裁决要走 `decisions/` 流程（见
[decision-writeback.md](./decision-writeback.md)）。
