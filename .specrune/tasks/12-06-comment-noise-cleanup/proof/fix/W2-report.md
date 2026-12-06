# W2 报告 · core/internal/cli 非测试（追加范围：与代码对不上的注释）

范围：`proof/fix/W2.txt` 的 7 个文件；清单 `proof/fix/W2.md` 10 条，行号一律按内容重新定位。

## 结论

- 10 条里 **5 条有删除**，共 6 行整行删除 + 2 处行内删从句 / 词，分布在 5 个文件（taskdoc.go、tracker_pr.go、mem.go、autoupdate.go、task.go）。
- **4 条核实成立保留**（#1 `repoRoot` doc、#6 上游引用、#7 `design.md §1`、#9 `buildAblationEntries`），**1 条注释侧无可删**（#10）。
- 守卫 prove 通过：P4 片段命中 0。预检发现 `tracker_pr.go` 的一句与规范同文，未删，见「被规范 / 文档引用」。
- 代码一行未动；没有 git commit。

## 逐条处置

| # | 文件（当前行号） | 注释声称 | 代码实际 | 处置 |
|---|---|---|---|---|
| 1 | `core/internal/cli/cli.go:549-555` `repoRoot` doc | 显式 `--repo` → 环境变量 → 向上找 `.specrune/`；找不到返回当前目录；出口过 `NormalizeRepoRoot` | 三级查找在 `repoRootFrom`（`cli.go:560` 起）里，`repoRoot(flags)` 只转发 `flags.flag("repo")`。但返回值契约（三级顺序、找不到回退 `Cwd`、归一化）对 `repoRoot` 同样成立 | **保留（f）**：doc 写的是该函数对外的返回值契约，转发不改变契约；「实现在 `repoRootFrom`」只是不够精确，不算假。该段同时被 `.specrune/spec/core/cli-command-surface.md:158-163` 以同义句引用（P4 会挡） |
| 2 | `core/internal/cli/taskdoc.go`（原 :136） | 默认（含 `--show`）：读正文 | 不给文档名走 `taskDocStatus`（显示正文存放位置与状态）；给了文档名才 `taskDocContent` 读正文。注释对紧贴的分支说反 | **删整行** `// 默认（含 --show）：读正文。`（a） |
| 3 | `core/internal/cli/tracker_pr.go:618-619` | 超限时保留末尾（最新）的 `commentListLimit` 条，并在开头报出被省略的较早条数 | 代码确实如此；但同一规则 `commentListLimit` 的 doc（:594-596）已写过一遍 | **删 :618 的重复从句**「，超限时保留末尾（最新）的 commentListLimit 条，」，留 `// 台账语义：最新的几轮最该看`（d；这个 why 从句 const doc 没有，不算重复）。:619 `// 并在开头报出被省略的较早条数。` **保留**：与 `.specrune/spec/external-tracker.md:45` 同文，P4 会挡，见下 |
| 4a | `core/internal/cli/mem.go`（原 :193，现 :190） | `printWarnings` 把提示写到 stderr | 方法名是 `print`；全文件无 `printWarnings` 符号 | **删假名字** `printWarnings `，留 `// 把提示写到 stderr（与结果流分开，便于 \`--json\` 管道干净）。`（a；why 留下且通顺） |
| 4b | `core/internal/cli/mem.go`（原 :21-23） | 这个命令没有本项目状态要共享，所以不走 IPC——绕一趟要把整份对话序列化两遍 | 守护进程与 daemon RPC 已于 2026-09-27 退役（`.specrune/spec/architecture.md:41`、`.specrune/spec/cli-contract.md:111`），没有 IPC 可「不走」 | **删两行正文及其后的 `//` 空行**（c） |
| 5 | `core/internal/cli/autoupdate.go`（原 :249） | 排序让状态文件在同样输入下逐字节稳定（挂在 `outdatedAutoUpdatePlugins` 上） | `outdatedAutoUpdatePlugins` 只按 `autoUpdateNeeded` 过滤；排序在 `installedAutoUpdatePlugins`（:262-292）末尾 `slices.SortFunc` | **删整行**（b，挂错位置；不挪动） |
| 6 | `core/internal/cli/task.go:996-1003` | 上游 task.py 不校验月份；`taskListArchive` 与上游 task.py 同名命令对齐 | 「上游」是本仓对 mindfold-ai/Trellis 的统一称呼（归档任务 `11-02-purge-upstream-mentions` 裁决），其 `.trellis/scripts/task.py` 在上游仓库里，注释从未声称它在本仓。2026-12-06 抓取该文件核实：Usage 与子解析器都有 `list-archive [month]`；`cmd_list_archive` 直接 `archive_dir / month`，不校验；不带月份列各月与任务数，带月份列任务目录 | **保留（f）**：两处都成立。清单的「仓库里没有这个文件」判据对上游文件不适用 |
| 6′ | `core/internal/cli/task.go`（原 :1003，同 doc 块） | 刻意不走守护进程：纯本地目录读取，同 task list-context 的处理 | 守护进程已退役，与 4b 同类 | **删整行**（c；清单条目 6 行号范围内的同块顺带） |
| 7 | `core/internal/cli/task.go:1073-1074` | `priorityCell`：P1 落注意色（design.md §1），其余素面；定宽补齐在着色前完成 | `cell := fmt.Sprintf("%-4s", prio)` 先定宽；`prio == "P1"` → `u.WarnText`，其余素 cell。所指为归档任务 `.specrune/tasks/archive/2026-09/09-27-cli/design.md` §1 色板表第 24 行「注意 warn … 警告、P1、planning」（由提交 `1e6b947f` 引入） | **保留（f）**：代码与引用内容逐项吻合，只是没写全路径（不够精确） |
| 8 | `core/internal/cli/task.go:379` | — | `_ = filepath.Separator` 上方无注释；`filepath` 在本文件另有 10 处使用（:604、:1024、:1029 …），这一行连「留住 import」的作用都没有，是纯死代码 | 注释侧无动作；死代码进「不是注释问题」 |
| 9 | `core/internal/cli/lifecycle.go:1336-1380` `buildAblationEntries` | 为每条计划项建立「前 / 期望后」指纹对 | `ManagedRemovalPlan`（`core/internal/specrune/managedremoval.go:151-155`）只有 `Deletions` / `RemoveWorkflow` / `AllPosixPaths`，没有擦除项；函数对 Deletions、prunable、`.workflow` 目录各建条目；函数体内没有其他注释 | **保留（f）**：doc 成立（计划项都建了，另加两类是超集）；这一带没有声称处理擦除项的话 |
| 10 | `core/internal/cli/mem.go:541-545、:643-647` | （两处代码旁没有注释） | `context` / `extract` 遇 `*mem.NotFoundError` 返回 `usagef("会话不存在: %s", id)` → 退出码 2 | 注释侧无可删。`mem.go:79-80`「校验失败一律返回 UsageError（退出码 2）」只说 `memBuildFilter` 的参数校验，成立。退出码口径冲突进「疑似代码缺陷」 |

## 疑似代码缺陷

1. **`mem` 把「会话不存在」报成用法错（退出码 2）**——`core/internal/cli/mem.go:544` 与 `:646`。
   - 注释声称：无（两处没有注释）。
   - 代码实际：`return usagef("会话不存在: %s", id)`，`App.Run` 判为 `*UsageError` → 2；`core/internal/cli/mem_test.go:508` 把它和「缺会话 id」「未知 phase」并列锁成 2。
   - 对面口径：`core/internal/cli/skills_test.go:429`「用法错误的退出码是 2，环境/执行错误是 1」；task 系列同类「找不到任务」（`taskdoc.go:85`、`:386`，`tracker_pr.go:120`、`:281`、`:461`）全是 `fmt.Errorf` → 1。规范退出码表（`.specrune/spec/core/cli-command-surface.md:82-95`）只规定 UsageError → 2、其他 → 1，没有点名「目标不存在」。
   - 判断：mem 这侧更可能不对——id 给了但查不到是数据 / 环境错误，全仓同类都报 1，`mem_test.go:508` 的 2 像是建表时顺手沿用。改它会翻一条测试断言和一个用户可见退出码，需要裁决。
2. **`task doc --show` 是空旗标，帮助文案与实际不符**——`core/internal/cli/taskdoc.go`。
   - `show` 只参与互斥检查（:99、:101），之后无处读取。
   - 帮助字符串 :33 `--show  读正文（默认行为，显式写出也可）` 与 :102 `--show 与 --set 互斥（默认就是读正文）`：不带文档名时实际是 `taskDocStatus`（显示正文存放位置与状态），帮助 :25 自己也是这么写的。
   - 判断：文案侧错的可能性大（`--show` 可能是想做而没做完的「强制读正文」）。

## 不是注释问题

- `core/internal/cli/task.go:379` `_ = filepath.Separator`：纯死代码（见 #8）。
- `core/internal/cli/cli.go:4` 文件头「曾经的「远程优先 / 本地兜底」两跳已随守护进程…」：历史叙述，仍在成立（是「已退役」的说明，不是「不走 IPC」的理由），不在清单，未动。

## 被规范 / 文档引用

- `core/internal/cli/tracker_pr.go:619` `// 并在开头报出被省略的较早条数。` ↔ `.specrune/spec/external-tracker.md:45`「…超过 20 条时打印**最新**窗口的 20 条，并在开头另报被省略的较早条数（`--json` 拿全量）」。8 字片段「被省略的较早条数」同文，`quoted-allow.txt` 为空，删了必触 P4，故原样保留。它现在是 `printComments` 截断规则在函数内的唯一一句（前一句的重复从句已删），「并」字略悬空但可读；要不要连同规范那句一起处理，由主会话定。
- `core/internal/cli/cli.go:549-555` `repoRoot` doc ↔ `.specrune/spec/core/cli-command-surface.md:158-163`。本轮判为成立未删；列出仅供知悉：日后若改这句需同步规范。

## 拿不准

- `task.go:1074`「（design.md §1）」：引用成立，但指向归档任务目录且没写路径，读者不翻 git 历史定位不到。补全路径属于改写，超出本轮「只删不改」。
- `autoupdate.go`：被删的那句是「为什么要排序」的唯一记录，而正确位置 `installedAutoUpdatePlugins`（:262）没有任何 doc。是否在那里补一句，由主会话定（本轮不新增）。
- `mem.go:190` 现为 `// 把提示写到 stderr（…）。`，挂在非导出方法 `print` 上、不以方法名开头。非导出符号 lint 不管，读得通，没动。
- #1 `repoRoot` doc 要不要算「挂错位置」：我按「不够精确」保留。如果主会话认定该挂在 `repoRootFrom`，那是改写不是删除。

## 清单外发现（未动）

- `core/internal/specrune/lifecycle_test.go:1686-1687` `buildEntriesForTest` 的 doc：「重新实现一遍：删除项 → 期望 absent；擦除项 → 期望擦除后的文件指纹。」——实现里没有擦除项分支，`ManagedRemovalPlan` 也没有擦除项概念，「擦除项 → …」是假的。清单条目 9 说的「擦除项」出处在这里。
- `taskdoc.go` 帮助文案与 `--show` 空旗标，见「疑似代码缺陷」2。

## 自检结果

- `gofmt -l`（七个范围文件）：无输出，exit 0。
- `go build ./internal/cli/`、`go vet ./internal/cli/`：exit 0。
- 聚焦测试 `go test ./internal/cli/ -run 'TaskDoc|ListArchive|TrackerComment|Mem|AutoUpdate|Outdated|Archive' -count=1`：`ok specrune/internal/cli 30.737s`。
- `node --check`：不适用，本轮未改 JS / MJS / TS 文件。
- `node .specrune/tasks/12-06-comment-noise-cleanup/proof/prove.mjs --files .specrune/tasks/12-06-comment-noise-cleanup/proof/fix/W2.txt`：exit 0；`范围：…W2.txt（7 个文件）；已改动 7 个；整行删除 87 行；P4 片段命中 0`；末行 `通过（2.8s）→ deletions.log`。（「已改动 7 个 / 整行删除 87 行」是整分支累计，本轮新增 6 行整行删除 + 2 处行内删。）
