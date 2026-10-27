# 会话记忆：JSONL 五宿主与解析契约（`internal/mem`）

> 范围：Claude / Codex / DSH / Grok / Pi 五个 JSONL 宿主的详表，JSONL 解析契约
> （包头两条性质、0x7b 快速拒绝、一句话契约、三个读取器、时间戳三来源、区间过滤两原语），
> jsonl.go 签名、JSONL 侧必测项与 inRange 基例。
> 跨宿主总览、三条不对称性、加宿主流程、校验与错误矩阵全表、必测项跨宿主行与 golden 方法论
> 见 req:backend/memory-guidelines#adapter-matrix（必测项见 req:backend/memory-guidelines#test-assertions）。

---

## 范围与触发 {#jsonl-scope}

| 何时读本文件 | 典型动作 |
|---|---|
| 新增或修改 Claude / Codex / DSH / Grok / Pi 适配器 | 对照下表「路径 / 关键 schema / 过滤与特例」三列 |
| 改 JSONL 读取本身（分块、解码、提前停止） | 见下方 JSONL 解析节 |
| 排查「宿主装了但 `mem list` 列不出」 | 先对照下表路径列，再查 req:backend/memory-guidelines#validation-error-matrix |
| 排查「会话被 `--since` 丢掉 / 多出来」 | 区间过滤两原语见 JSONL 解析节；会话列表实际用的是 `inRangeOverlap` |
| 新增一个读 JSONL 的新宿主 | 加宿主四件套见 req:backend/memory-guidelines#adding-a-host |

---

## 五个 JSONL 宿主 {#jsonl-hosts}

| 宿主 | 路径 | 格式 | 关键 schema | 过滤与特例 |
|---|---|---|---|---|
| **Claude** | `~/.claude/projects/<cwd-escaped>/<id>.jsonl`；转义把 `/ \ : _ .` 全换成 `-`（`claudeCwdEscapeRe`） | JSONL | `type`=user/assistant；user 需 `content` 是**字符串**、assistant 需**数组**只取 `text` 块；`isCompactSummary` 标记压缩 | `--cwd` 快路径，**推出的目录不存在则退回全量扫描**（绝不静默返 0 条）；只取 `*.jsonl` 且 `IsFile`（**符号链接为假**，刻意不顺着读）；`sameProject`；`inRangeOverlap` |
| **Codex** | `~/.codex/sessions/**/rollout-<ts>-<id>.jsonl` | JSONL | 首事件 `payload` 取元数据；事件 `payload.type` = message / function_call / agent_message / compacted | `walkDir` **用栈不用递归**（按日期分层、深度不可控）；文件名 regex 解析 UTC 时间戳；id 三级兜底，**只在取不到时下沉**，故用 `idTaken` 布尔区分「没取到」与「取到空串」 |
| **DSH** | `~/.dsh/sessions/<munged-cwd>/<session-id>/session.v4.jsonl.zstd`；cwd 转义与 Pi 同规则（`/ \ :` → `-`，外层包成 `--<x>--`） | **zstd 压缩的 JSONL** | 事件 `{type, seq, time, data}`；首条必须 `type=="session"`；只认 v4 文件名（不读旧的 `session.jsonl.zstd`） | 用户发言必须 `data.source.kind == "user"`——runtime-context / skill-catalog / agent-instructions 都由宿主以 user 角色注入，不筛就把它们当成用户发言；任务事件取工具调用的 bash/shell；`--cwd` 走快路径，否则全树 walk 后按文件名过滤 |
| **Grok CLI** | `~/.grok/sessions/<url-encoded-cwd>/<id>/chat_history.jsonl` | JSONL | 同级的会话摘要文件取 `info.id` / `info.cwd`；**`synthetic_reason` 判键是否存在**（JSON null 在 JS 里 `!== undefined` 也为真，同样要丢）；`compaction_meta` → 压缩边界；**同级 `session_search.sqlite` 是它自己的检索索引，刻意不读** | 目录名即 cwd 的快路径；**必须存在**该文件；`updated` 空则退回文件 mtime；目录名非法百分号编码返空串**不抛错** |
| **Pi Agent** | 默认 `~/.pi/agent/sessions/--<cwd>--/<ts>_<id>.jsonl`；覆盖 `PI_CODING_AGENT_DIR` / `PI_CODING_AGENT_SESSION_DIR` + 全局/项目 `.pi/settings.json` 的 `sessionDir` | JSONL | 首条必须 `type=="session"`；条目通过 `id` / `parentId` 构成**树**（回退/分叉过就不止一条链），提取走「最后一个条目所在的那条活跃分支」；`compaction` 条目**指名它保留下来的第一个条目**（更早的都还在活跃路径上，所以提取**不做截断**） | **多个会话根**（默认 + env + 全局 + 项目）按规范化绝对路径去重；同一文件可能从两个根被列出，**必须去重否则同一会话占两个结果位次**；`piActivePath` 有 `seen` 集合兜住**环形 parentId**（日志被截断或手工改过时可能成环，没有这道防线就是死循环） |

---

## JSONL 解析 {#jsonl-parsing}

### 包头两条性质（`core/internal/mem/jsonl.go`）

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

## 签名 {#jsonl-signatures}

```go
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
```

---

## 必测项与断言点 {#jsonl-test-assertions}

| 测试 | 断言点 | 文件 |
|---|---|---|
| JSONL 分块 | 跨块多字节字符按**逐块解码**产出 2×U+FFFD（与上游一致，非 0） | `core/internal/mem/jsonl_test.go` `TestReadJSONLCrossChunkMultibyte` |
| JSONL 提前停止 | 访问器返 `true` 后**不再读文件** | `jsonwire_test.go` |
| 0x7b 快速拒绝 | 非 `{` 开头的行不进入 JSON 解析 | `jsonwire_test.go` |
| `FindInJSONL` 上限 | `maxLines <= 0` 走默认 **200** | `jsonwire_test.go` |
| `inRange` 放行 | 时间戳缺失/不可解析时**返回 true** | `helpers_test.go` 的 `TestInRange` |

---

## 基例 {#jsonl-examples}

**基例**——时间戳坏了怎么办：**放行**，不是丢弃：

```go
// 基例：「不过滤」（filter.go:91，与上游 Number.isNaN(+t) 为真时 return true 一致）
func inRange(iso string, f Filter) bool {
    if iso == "" { return true }   // 「时间戳坏了」= 不过滤
    ...
}
```
