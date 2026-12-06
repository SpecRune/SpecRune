# deletions-B.log 评审：100 个文件、528 条删除（整行 490 + 行内 38），另核对 19 条行号重锚

> 评审子代理（runId `del_mxbetr21_6oqb`，续跑 `del_mxb8hma3_oh1i`）的会话被限定为只读，没能落盘；下面是它回复里的 findings 原文，由主会话代录。处置见任务目录 `review.md`。

| 级别 | 路径 | master 行号 | 被删的文字 | 为什么不该删（或哪里不对） | 建议动作 |
|---|---|---|---|---|---|
| major | `core/internal/cli/session.go` | 34 | 处理是同一条纪律（`task.go:45,49` 收别名，`task.go:17-22` 的清单不收）。 | 重锚行。新行写成 `task.go:44,49`：45 挪了，49 没挪，同一行两个指针自相矛盾。而且这两个数在 master 上就已指错（45 是 `case "create":`，49 是 `case "current":`）。收别名的分支真身在 HEAD `task.go:54`（`case "list", "ls":`）和 `task.go:58`（`case "show", "get":`）。 | 只需改字：`task.go:54,58` |
| minor | `core/internal/cli/lifecycle.go` | 464 | 交互环境逐条三选一（备份执行 / 直接执行 / 跳过），与上游一致； | 「与上游一致」是迁移三选一这条交互唯一的上游对齐说明：master 全文件只此一处提上游，`parity_test.go`、`upstream_gaps_test.go` 都不覆盖迁移项。删掉后读者可以放心改选项集而不自知。剩下的半句（拿不到交互落回「先备份再执行」）本身通顺。 | 还原从句：保留句前补「交互三选一与上游一致；」 |
| minor | `core/internal/cli/autoupdate.go` | 586-587 | 用 O_EXCL 抢锁；活锁直接返回 false，超过 30 分钟的锁视为崩溃残留并接管一次。 | 保留段只讲接管的竞态。「30 分钟的锁 = 崩溃残留」这个阈值含义无处可查：`autoUpdateLockTTL`（master:41）和 `autoUpdateLockExpired`（master:683-697）都没有注释。「接管一次」对应函数体里的 `for range 2`（master:601）。 | 还原从句：挂到常量上，如「超过 autoUpdateLockTTL 的锁按崩溃残留处理，可接管一次」 |

特别核对过、没有命中的类别：
- **`req:` / `ponytail:` / TODO / `//go:` 等受保护行**：0 条被删。
- **「刻意不测 / 不覆盖」的说明、空 catch / 空分支的原因、jscompat 例外的理由**：0 条被删。`jscompat_test.go` 只删了 4 个期望值标签，断言代码里都有同一个值。
- **挂在导出 Go 符号上的 doc 注释**：0 条整段被删。`ipc/frame.go:37-38`、`mem/phase.go:104`、`tracker/tracker.go:144` 删的都是导出符号 doc 的第二段，首句保留，删掉的内容被函数体或别处的 doc 完整覆盖。
- **非注释代码行改动**：0 条。日志里仅有的两行代码（`task.go:608` 的 `bare = base[6:]`、`task_validate_test.go:121` 的 `app := newHelpApp(t)`）只是去掉了行尾注释，代码本身没变。

评审重点：
1. `core/internal/cli/session.go:34`（HEAD 第 33 行）是本次唯一确凿的错误，见上表。
2. `lifecycle.go:464` 和 `autoupdate.go:586-587` 两条 minor 属两可，请主会话定夺。
3. 19 条重锚行里 18 条平移正确，但其中 5 处指针在 master 上就已经指错，重锚只是把错地址平移了。不在本次删除评审范围内，顺带记录：
   - `core/internal/cli/help_test.go`（HEAD:59）`cli.go:221-224`：落在根帮助「项目：」文案上，想指的是 `cli.go:212`、`cli.go:301` 的 `session record`。
   - `core/internal/cli/json_style_test.go`（HEAD:826）`task.go:1154`：落在 `raw["worktreePath"]` 上，想指的是 `taskSetStatus` 里的 `flags.bools["note"]`（HEAD `task.go:1858`）。
   - `core/internal/cli/parity_test.go`（HEAD:70）`help_test.go:43-44`：那条 ponytail 实际在 HEAD `help_test.go:45-46`。
   - `core/internal/cli/parity_test.go`（HEAD:179）`task.go:44 / task.go:48`：别名分支在 HEAD `task.go:54`、`:58`。
   - `core/internal/cli/parity_test.go`（HEAD:183）`misc.go:324 / misc.go:354`：两处都落在 `}` 上。
4. 工作区里有一处未提交的 `.specrune/spec/guides/quality-guidelines.md` 改动（不是本会话所为），新增了「代码注释引用别处代码写符号名，不写 file.go:N」。按这条，上面这些指针与其下次再重锚，不如直接改成符号名。

---

未验证：只做静态评审，没有跑 `go build` / `go test`；不过 diff 扫描确认本日志范围内没有代码改动。
