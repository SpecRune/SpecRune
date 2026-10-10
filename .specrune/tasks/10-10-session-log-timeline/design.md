# design — session log 时间线视图（`--timeline`）

## 0. 裁决与边界

llmwiki 的 `log.md` 靠**一致前缀**（`## [2026-04-02] ingest | Title`）把 append-only
事件记录做成 unix 可解析的形态。本仓的对应物是 `.specrune/sessions/<id>.md` +
`specrune session log`。缺的不是素材（§51 的 frontmatter + 同构正文章节已经齐了），
是**视图**：一个升序、一记录一行、能被 `grep`/`tail` 消费的紧凑形态。

修改面：
- `core/internal/trellis/timeline.go`：新增紧凑行渲染与过滤（读侧，纯函数）。
- `core/internal/cli/session.go`：`--timeline` 分支 + help 登记。
- `core/internal/cli/session_log_test.go`、`core/internal/trellis/timeline_test.go`：测试。
- 规范：`requirements/sessions-memory.md`（新增视图契约）、`backend/cli-command-inventory.md`（选项登记）。

**不改**：会话记录的存储格式与既有字段（req:sessions-memory#record-contract 保持不变）；
既有 `--grep` / `--session` / 默认列表三条路径的输出**逐字节不变**；注入段
（`RenderTimelineLines`）不动。

## 决策

### D1：不引入存储侧「首行前缀契约」，可 grep 的形态落在视图上

llmwiki 把前缀写进**文件首行**；本仓不能照抄，理由三条：

1. **首行已被占用**。记录首行是 frontmatter 定界 `---`（req:sessions-memory#record-contract），
   加前缀要么与 YAML frontmatter 冲突，要么要求改写整个写侧——直接越过「不改存储格式」的边界。
2. **平行的第二格式就是分叉源**。§51 已经定义了记录结构。再定一条首行前缀 = 同一个仓库里
   两种「一条记录长什么样」，读侧要同时认识它们。llmwiki 能用首行前缀，是因为它**没有**
   frontmatter，log.md 本身就是为 grep 设计的存储；我们已经有更结构化的存储，再叠一层是倒退。
3. **视图才是可版本演进的契约**。`#N` 是投影而非存储值（§51 明写）。时间线行同理：
   它是从权威记录派生的只读投影，改视图不动用户数据。把可 grep 的形态放进视图，既满足
   llmwiki 的用例，又不冻结磁盘格式。

结论：**首行前缀契约落在 `--timeline` 的输出行上**，磁盘格式零改动。

### D2：`--timeline` 行格式 = `<日期> <#编号> <状态> <标题>`（升序，空字段省略）

- 日期在首位：`grep '^2026-10'` 按月筛、`sort` 天然有序。
- `#编号` 与既有摘要行同形（`#3`），是记录在投影里的稳定寻址（§51）。
- **不截断**标题：时间线的消费方是 grep，截断会切掉要找的词。「紧凑」来自
  「一记录一行 + 去掉 commit/next/task= 等可选栏」，不是来自截断。
- 空字段（畸形/手改记录可能缺 date/status/title）省略而非占位，与既有渲染同口径。

### D3：默认全部，`-n` 显式限制为「最近 N 条」

时间线视图存在的意义是被管道消费（`| grep`、`| tail`）。默认 3 条（默认列表的屏预算）
在这里是反效果：`| tail -5` 至多拿到 3 行。故 `--timeline` 默认**全部**；显式 `-n N`
时取**最近 N 条**（与默认列表 `-n` 同义，只是显示顺序为正序）。`-n` 非法值仍是用法错（2）。

### D4：`--grep` 复用既有命中规则，`--timeline` 只换渲染

`--timeline --grep KW` 的命中集**与 `--grep KW` 完全相同**——判据都是「条目的富摘要行含
关键词」（`timelineEntryHits`，与 `RenderTimelineSearch` 同一处）。两个视图对同一关键词
必须给出同一批会话，否则同一个 `--grep` 在加不加 `--timeline` 时答案不同，用户得先知道
内部实现才能预测结果。时间线只是把命中的条目改渲染成紧凑行（去掉 `next:`/`commits:` 上下文行——
它们会破坏「一记录一行」）。

### D5：`--json` 形状独立且不破既有契约

`--timeline --json` 输出 `[]TimelineEntry`（**升序**结构化条目）。同结构体 → 既有 JSON
消费方不陌生、零破坏；升序 + 默认全部 → 是时间线自己的数据（区别于既有列表 JSON 的
降序 + 默认 3 条）。`--json` 出口与默认列表**共用同一个 `boolFlag("json")` 检查点**
（见 D6），因此不新增检查点、不动规范里「33 处」的计数。

### D6：与默认列表共用 JSON 出口，「用法错」在取数前判完

实现上不把 `--timeline` 做成 `cmdSessionLog` 里的早返回分支，而是把「选定条目」抽成
`compact ? 升序全部 : 最近 limit 条降序`，与默认列表**共用**同一个 `--json` 出口、同一个
「无记录」提示、同一处 `-n` 校验。好处是既有三条路径的字节形状与退出码天然不变，且
`--json` 检查点数量不变（`json_style_test.go` 的 AST 双向比对与规范 §3 的「33 处」都不用动）。

互斥：`--timeline` 与 `--session` = 用法错（2），与既有 `--grep`+`--session` 同形。

## 退出码（与既有命令一致）

| 情形 | 退出码 |
|---|---|
| `--timeline` 正常输出 / 零 `--grep` 命中 / 无记录 | 0 |
| `--timeline --session` / `-n 0` / `-n abc` | 2（`usagef`） |

非 TTY / `--json` 路径**零 ANSI**：紧凑行与 JSON 出口只走 `fmt.Fprintln` / `printJSON`，
不碰 `a.ui()` 样式层（与默认列表同一条纪律）。

## 实现面

```go
// timeline.go
func RenderTimelineCompactLines(entries []TimelineEntry) []string
func FilterTimeline(entries []TimelineEntry, keyword string) []TimelineEntry
func timelineEntryHits(e TimelineEntry, foldedKeyword string) bool // 与 RenderTimelineSearch 共用

// session.go：cmdSessionLog 的尾部把 entries 按 compact 选定后共用出口
```

## 备选方案

- **给会话记录定存储侧首行前缀（`## [date] #N status title`）** ↔ 否决。见 D1：
  与 frontmatter 定界冲突、造平行第二格式、冻结磁盘格式。
- **`--timeline` 默认沿用 3 条** ↔ 否决。`| tail -5` 至多 3 行，与「配合 tail」的动机冲突（D3）。
- **`--timeline --grep` 在紧凑行上匹配（grep 到什么打印什么）** ↔ 否决。会让
  `--timeline --grep 任务3` 查不到任务名只出现在 `task=` 栏的条目——同一个 `--grep`
  在时间线模式下「看起来坏了」。命中集与既有 `--grep` 一致更重要（D4）。
- **标题截断到 28 rune（复用摘要行的 `truncateRunes`）** ↔ 否决。截断会切掉 grep 要找的词；
  时间线的紧凑来自去掉可选栏，不是来自截断（D2）。
- **`--timeline` 做成 `cmdSessionLog` 的早返回分支，`--json` 另起检查点** ↔ 否决。
  多一处 `boolFlag("json")` 检查点 = 改 `json_style_test.go` 表与规范「33 处」计数，
  为一件纯视图的事付规范面代价；共用出口零代价拿到同样的形状与退出码保证（D6）。
- **`--timeline --json` 输出 `{"timeline": [...]}` 之类新结构** ↔ 否决。既有
  `[]TimelineEntry` 已经含 num/date/status/title，新结构对消费方只是多一层壳（D5）。
