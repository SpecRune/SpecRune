# design — workspace 时间线读回（注入指针 + `session log` 下钻）

## 0. 裁决与边界

用户五项裁决：角色=跨会话时间线；机制=注入指针 + 下钻命令；字段=读侧 + 补写侧；
路由=分流表 + 两处钩子；注入面=只进 stable。

修改面：新增 `core/internal/trellis/timeline.go`（解析 + 摘要渲染）、`sessionctx.go`
（`SessionContext` 增字段 + stable 增段）、`internal/cli/session.go`（`log` 子命令
+ help 重写）、模板 ×5、安装副本同批、测试 ×3。

**不改磁盘格式**：渲染 `### Next Steps` 的代码早已存在（`session.go:1085` 的
`renderBulletSection` + `:1104` 追加进 Status 段），本任务只是让 `finish-work.md`
开始传 `--next-step`，落盘形态不变。故不动 `disk-format.md`，也不向
`docs/需求规格.md` 追加偏差登记。

`index.md` 的摘要表（`| # | Date | Title | Commits | Branch |`，丢了 `Task` / `Status`
两列）**不改**：改它是磁盘格式变更（须先改 `disk-format.md`），且对注入零帮助——
摘要从 journal 解析，不读 index。人类可读性收益不抵契约变更成本。

## 1. 数据结构与解析（新增 `timeline.go`）

`session.go` 已 1150 行且职责是「写」，读侧另立文件，两侧不混。

```go
type TimelineEntry struct {
    Num      int      `json:"num"`
    Title    string   `json:"title"`
    Date     string   `json:"date"`
    Task     string   `json:"task"`
    Branch   string   `json:"branch,omitempty"`
    Status   string   `json:"status,omitempty"`
    Commits  []string `json:"commits,omitempty"`
    NextStep string   `json:"nextStep,omitempty"`
}
```

- **条目边界**：复用 `sessionHeadingRe`（`session.go:93`，`^## Session (\d+):`）切分，
  标题取标题行剩余部分。不另写正则——编号推导是这个正则的既有消费者，形状是契约。
- **字段抽取**：`^\*\*Date\*\*: ` / `^\*\*Task\*\*: ` / `^\*\*Branch\*\*: `；
  commit 取 `### Git Commits` 段表格行 `` | `oid` | msg | ``；
  Status 取 `### Status` 段的 `[OK] **Completed**`；
  `NextStep` 取 `### Next Steps` 段第一条 `- ` 条目。
- **`### Next Steps` 的坑**：它由 `renderBulletSection`（`session.go:1032`）产出
  `"\n\n### Next Steps\n\n- …"`，虽在**代码里**追加在 `[OK] **Completed**` 之后（`session.go:1104`），
  落到文本里却是一个与 `### Status` **同级的 `###` 标题**。
  ~~原判：它不是 Status 的兄弟段，解析要靠「Status 段结束」定位~~ ——**该判已被测试
  证伪**（`TestTimelineParsesFullEntry` 首跑红），按兄弟段处理才对。
- **降级方向**：单条解析不出就跳过该条，**不整体失败**。journal 是用户数据，可能被
  手改；一条畸形条目不该让整条时间线消失。字段缺失按缺省省略，不报错不占位。

## 2. 排序：复用 `journalFiles()`，不重写

`journalFiles()`（`session.go:514-541`）已按 `journalTrailingRe` 解析出的**数字**升序排，
正确处理 `journal-10` 排在 `journal-2` 之后。`session log` 的跨文件顺序直接建立在它
之上。

判据来自 quality-guidelines.md「代码复用」：排序逻辑已存在且已正确，重写等于引入
第二份可能分叉的实现。测试用变异验证锁死——把排序改回字典序，跨文件用例必须变红。

- `RecentTimeline(repoRoot, limit)`：从**最新文件往回**扫，文件内从**尾部往前**收集，
  取够 limit，返回按编号**降序**（新的在前）。
- `AllTimelineEntries(repoRoot)`：`--grep` 用，编号升序。

## 3. 注入点：stable，位置在 `## PATHS` 之前

- `SessionContext` 增 `Timeline []TimelineEntry`（`json:"timeline,omitempty"`），
  `BuildSessionContext` 填充（limit=3）。走 context 而非渲染期现读文件：渲染函数保持
  纯函数、可单测，且 `--json` 顺带白得这份数据。
- `RenderSessionStable` 在 `## PATHS` 前插 `## RECENT SESSIONS`。无条目时**整段省略**，
  不输出空标题。
- **不进 default**：`TestRenderSessionTextDefaultByteStable` 逐字节锁死且注明与上游
  `get_context.py` 对齐，改它需登记规格偏差——不值得。
- **不进 volatile**：stable 的定义是「会话内不变」，journal 条目只在 finish-work 写一次，
  会话中途永不变。放进逐轮面是白付每轮字节。
- 摘要行格式：`#<编号> <日期> · <标题> · task=<任务> · <状态> · <最近 commit 短 hash>`，
  有 NextStep 时追加 ` · next: <第一条>`。
- **不进 `### Summary` 正文**：实测最长的 Summary 是一整面墙，无条件注入挤爆预算。

## 4. 体积预算：实测 462 字节（验收线 300–500）

初版按估算定 300–500 字节，dogfood 实测却是 **822**。三处修正，每处都先站得住、
顺带省字节——不是为凑自己定的数字而砍：

| 修正 | 省 | 站得住的理由 |
|---|---|---|
| `task=` 只在与标题不同时输出 | ~216 B | 写入侧把 `**Task**` 写成标题副本（`session.go:1092`），打两遍是纯浪费；本仓标题全中文，一个字 3 字节 |
| `next:` 只挂最新一条 | ~90 B | 更早的 Next Steps 是历史事实而非待办，显示它会诱导模型执行已过期动作 |
| 两行提示语合并为一行且不复述选项 | ~78 B | 注入的职责是指路；选项形式在 `session log --help` 里 |

**踩过的坑（都留了注释在代码里）**：

1. 去重一度**完全失效**：我拿**截断后**的两个串比较，而标题与任务的 rune 上限不同
   （28 / 24），截断后长度必然不等。判据必须是**原文**相等，截断只用于显示。
   症状是字节数从 775 怎么都降不下来。
2. `**Task**` 并非**恒等于**标题——「按构造相同」只对当前写入侧成立。Session 34 的
   标题与 Task 实测不同。写成「刻意如此」而拿不出覆盖历史条目的依据，是把一个待
   核实的事实当成已确认（quality-guidelines 明令：指不出依据就写「待核实」）。

若将来仍超上限，**减条数**而非加字段——字段是有信息量的，条数边际收益递减。

## 5. CLI：`specrune session log`

`session` 族加第二个子命令。该族注释（`cli/session.go:14-19`）已说明「读」与「写」
分立是有意的：读失败只是没显示，写失败留半条记录，后果不同。

选项：`-n <条数>`（默认 3）/ `--grep <关键词>`（跨全部 journal 按编号升序扫条目）/
`--session <编号>`（输出该条完整正文）/ `--json`。复用现有 `parseArgs`，
不引新依赖（quality-guidelines.md「stdlib 优先」已否 `flag` 包）。

退出码（error-handling.md）：

| 情形 | 退出码 | 理由 |
|---|---|---|
| 正常输出 | 0 | — |
| 无 journal 文件 | 0 + 明确提示 | 查询无结果不是失败，脚本友好 |
| `--session N` 未找到 | 1 + 中文错误 | 履行不了请求 = 执行失败，非用法错误 |
| `-n 0` / 非法值 | 2 | 走 `usagef()` |

**help 文本必须重写**：现有 help 只讲 `record`（`cli/session.go:29-50`），加子命令后
两个都要列出，否则 `specrune session` 裸调用把 log 藏起来。

## 6. 模板改动 ×5 与安装副本

| 文件 | 改动 |
|---|---|
| `assets/commands/finish-work.md` | 第 4 步加 `--next-step`；说明用途（供下次会话接续）+ 旧条目不补写、缺失属正常 |
| `assets/commands/start.md` | 手动平台（无 hook）在 Step 1 后补一步 `specrune session log -3` |
| `assets/skills/specrune-session-insight/SKILL.md` | 重写：journal / mem 分流表 + 先后顺序 |
| `assets/skills/specrune-brainstorm/SKILL.md` | 规划流程第 2 步（现只有 `specrune mem search`，`:51`）补 journal 一行 |
| `assets/skills/specrune-break-loop/SKILL.md` | 第 2 节「Why earlier fixes failed」补一行 |

后三处均以「一行指回 `specrune-session-insight`」为限，不复制其内容——单一出处。

**验收判据修正**：Windows 上安装副本是 CRLF、仓库内资产是 LF，字节哈希**必然不等**
（scaffold 的「宿主换行」分组就是这么分的）。因此 R6 的判据不是哈希相等，而是
`git diff --no-index --ignore-cr-at-eol` 对每个安装副本无差异。
（另记：`.trellis/.template-hashes.json` 里 brainstorm / start.md / plugin.ts /
pi extension / workflow.md 五处哈希在本次开工前**已经陈旧**，与安装副本实际内容不符；
是历史遗留，非本任务造成。）

## 7. 测试策略

- `timeline_test.go`：解析（含字段缺失、无 Next Steps、多条）；**跨 11+ journal 文件的
  数字序**（造 `journal-1` … `journal-12`，断言输出编号严格升序——这是 `--grep` 的核心
  风险点）；`--grep` 命中与未命中。
- `sessionctx_render_test.go`：**只新增** stable 含 `## RECENT SESSIONS` 的断言。
  既有 golden（`:13-49`）与 forbidden 列表（`:74`）**一字不改**——段名不在禁用词表内，
  不改即通过，这正是选 stable 的收益之一。
- CLI 行为测试：`session log` 默认 / `-n` / `--grep` / `--session` / `--json`，
  以及上表四个退出码。
- 变异验证：排序改回字典序 → 跨文件用例必须变红。

## 8. 权衡与回滚

- **解析 journal 而非读 index.md**：index 表丢了 `Task` / `Status`，且改它是磁盘格式
  变更（须先改 `disk-format.md`，fork 直读）。从 journal 解析是零契约变更路径。
- **stable 而非 volatile**：stable = 会话内不变，摘要符合该定义；volatile 是逐轮面。
- **不加「注入几条」配置开关**：一个常量够，等真有第二个消费者再上 config.yaml。
- **不加缺失告警**：旧条目 25/36 无 Next Steps，加告警会长期刷噪声，倒逼不了已经
  写完的条目。靠写侧修正后自然收敛。
- **回滚**：新增文件 + 少量函数插入，无磁盘格式变更、无 RPC 契约变更（`session.context`
  的 `mode=split` 与 stable/volatile 的划分不动）、无常驻面。步骤化提交，单步 revert
  即回现状。