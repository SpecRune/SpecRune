# 第 2 轮评审：只审第 1 轮之后的回修（43b47a1d、7811e0b7、e6105f21）

结论：blocker 0 / major 0 / minor 1（两可）。候选 green。

范围与方法：三个提交逐行读 diff；27 处改正的指针逐条打开 HEAD 被引行核对内容（`codecites-audit.mjs` 的 T 段按 master 基线行号显示，新数字另开 HEAD 文件核）；两处「不动」的处置回到 master 与 2026-10-05 的历史版本核对；五处还原拿 master 原文逐字比对；三个提交触及的 17 个文件做了「diff vs master 无非注释行改动」、`gofmt -l`、`node --check`。只读评审，没改任何文件。`specrune context compile` 在本机 shell 下缺 linux 二进制跑不起来，按要求跳过。

## 开项

| 级别 | 路径 | 行号 | 问题 | 为什么 | 建议动作 |
|---|---|---|---|---|---|
| minor（两可） | core/internal/cli/parity_test.go | 163 | `help_test.go:59-62` 按「所引段落仍在原处」没动，但这个括号在 master 上（当时写 60-63）就括歪了：HEAD help_test.go:59 是 2026-10-05 那句「实测的正是这个形态」，60 是空 `//` 行；真正「为何生产代码里至今没有这份清单」在 63-65（「session 组原先在此处另抄一份 test 侧字面量，只因为 session.go 至今没有子命令清单；那份清单已随…修复补上，字面量随之退役」）。括号只压住段落的前两行（61-62）。 | 「仍在原处」说得对（段落只整体上移 1 行，59aca89a 已平移），但没回答「指得准不准」。同一提交把 `help_test.go:39-44` 收成 `41-43` 用的是「按被引内容」的标准，这一处按同一标准应是 61-65。危害很小：落点离段落只差两行，顺着读就看得到，所以标两可。 | 改成 `help_test.go:61-65`（只动数字）；或维持不动、在 review.md 记 deferred。 |

## 「不动」的 8 处处置

| 指针 | 主会话理由 | 独立核对 | 结论 |
|---|---|---|---|
| core/internal/cli/help_test.go:59 `cli.go:221-224` | 2026-10-05 当时的历史行号 | 回到修复提交 `0cf095eb`（2026-10-05「16 条命令补 --help 短路，根帮助与实现对齐」）的父版本：当时 cli.go:221-225 = 空行 / `会话:` / `session record …` / 两行续行，即 221-224 确实「只写了 session record」。今天的会话段在 HEAD cli.go:300-305，record 与 log 都在，按当前行号重锚会让「只写了 session record」变成假话。 | 站得住。句子带日期，行号是快照引用；不改写就只能不动。nit：master 原值 222-225（`会话:` 到最后一行续行）才是快照的精确括号，59aca89a 按偏移平移成 221-224 后起点落在空行上，无害；要精确就改回 222-225，不改也行。 |
| core/internal/cli/parity_test.go:163 `help_test.go:59-62` | 所引段落仍在原处 | 段落确实只上移 1 行，但括号本来就歪（见开项）。 | 部分站得住：偏移没错，准确度没核。 |
| json_style_test.go:87 / 190 / 239 / 261 / 288（「task.go：16 处」类 5 处）、core/internal/mem/utf8lossy_test.go:56（「gen.js：4000 组」） | 是计数不是行号 | 全角冒号 + 「处 / 组」；audit 把它们当指针解析后落点分别是 `)`、`"fmt"`、`"math"`、`import (`、`"fmt"`，证实不是行号。 | 站得住。 |

## 27 处改正逐条核对（全部通过）

| # | 引用方（HEAD） | 新指针 | HEAD 被引行是什么 | 判定 |
|---|---|---|---|---|
| 7 | core/internal/cli/json_style_test.go:771 | cli.go:471-484 | `func (s *argSet) boolFlag` 到 `}`，含 `case "true", "yes", "1", "on"` | ✓ |
| 8 | core/internal/cli/json_style_test.go:826 | task.go:1858 | `if strings.TrimSpace(note) == "" \|\| (notePresent \|\| flags.bools["note"])` 一行 | ✓ |
| 9 | core/internal/cli/parity_test.go:60 | cli.go:105-173 | `switch command {` 到 `}` | ✓ |
| 10 | core/internal/cli/parity_test.go:70 | help_test.go:45-46 | `ponytail: 根治盲区需分发与帮助共用的命令注册表…本任务明确不做。` | ✓ |
| 12 | core/internal/cli/parity_test.go:179 | task.go:54 | `case "list", "ls":` | ✓ |
| 13 | core/internal/cli/parity_test.go:179 | task.go:58 | `case "show", "get":` | ✓ |
| 14 | core/internal/cli/parity_test.go:181 | session.go:53 | `"add": "record",`（sessionAliasSubcommands） | ✓ |
| 15 | core/internal/cli/parity_test.go:183 | misc.go:468 | `case "list", "ls":`（snapshot 族） | ✓ |
| 16 | core/internal/cli/parity_test.go:183 | misc.go:500 | `case "show", "get":`（snapshot 族） | ✓ |
| 17 | core/internal/cli/session.go:33 | task.go:54,58 | 同 #12 / #13 | ✓ |
| 18 | core/internal/cli/session.go:33 | task.go:19-24 | `var taskSubcommands = []string{` 到 `}` | ✓ |
| 19 | core/internal/cli/session_routing_test.go:301 | active.go:984 | `if contextKey != "" {`（ResolveActiveTaskFull 982 起，空的直接跳过查指针） | ✓ |
| 20 | core/internal/cli/task_decompose_test.go:107 | cli.go:72 | `func (a *App) uiErr() *ui.Env {` | ✓ |
| 21 | core/internal/cli/task_decompose_test.go:170 | cli.go:56 | `func (a *App) ui() *ui.Env {` | ✓ |
| 22 | core/internal/cli/task_decompose_test.go:323 | cli.go:72 | 同 #20 | ✓ |
| 23 | core/internal/cli/task_decompose_test.go:371 | cli.go:56 | 同 #21 | ✓ |
| 24 | core/internal/cli/task_decompose_text_test.go:12 | cli.go:72 | 同 #20 | ✓ |
| 25 | core/internal/cli/task_decompose_text_test.go:75 | cli.go:56 | 同 #21 | ✓ |
| 26 | core/internal/cli/task_validate_test.go:48 | cli.go:186-188 | `if se, ok := errors.AsType[*silentExit](err); ok { return se.code }` | ✓ |
| 27 | core/internal/cli/task_validate_test.go:122 | task.go:30 | `sub, rest := args[0], args[1:]` | ✓ |
| 28 | core/internal/cli/usage_error_test.go:17 | help_test.go:41-43 | rootCommands 的 doc；43「清单加项而根帮助漏改会先红；switch 加命令而清单漏更是盲区」 | ✓ |
| 30 | core/internal/specrune/injection_host_contract_test.go:189 | plugin.ts:915 | `debug(\`跳过 STABLE：${split.reason}${split.reason === "error" ? \`（…）\` : ""}\`)`——仓库唯一的 plugin.ts 是 plugins/opencode/src/plugin.ts，全文件唯一一处 `${cond ? \`…\` : ""}` 形状 | ✓ |
| 31 | core/internal/specrune/speccheck_gate_test.go:204 | config.go:19 | `DefaultContextInjectionMaxFileBytes = 24576` | ✓ |
| 32 | plugins/dsh/panel/lib/client.js:3567 | lifecycle.go:404 | 「无事可做」提前返回块（383 起）内的 `if cmp == 0 { 已经是最新的。return nil }`，紧接 408-412 写版本戳、414 `return nil`；CreateBackup 在 437 | ✓（nit：块入口 383、出口 414，404 是块内「纯刷版本戳」与「已经最新」的分叉点，可读） |
| 33 | plugins/dsh/panel/test/source.test.mjs:272 | updater.go:1119 | `if i := strings.Index(trimmed, "-"); i >= 0 { trimmed = trimmed[:i] }`（versionSegments；CompareVersions 在 1090 调它） | ✓ |
| 34 | plugins/dsh/panel/test/source.test.mjs:286 | lifecycle.go:232 | `if devBuild {`（跳过降级判定）。同行裸数字（368/471）→（408/576）：408 `if !dryRun && !devBuild {` → WriteInstalledVersion | ✓；nit：576 是解释行「保留原戳…」，577 才是 `if !devBuild {`，与 408 更对仗；master 的 368 / 471 本来落在 `}` 和 `return act` 上 |
| 35 | plugins/dsh/panel/test/source.test.mjs:311 | lifecycle.go:404 | 同 #32；CreateBackup（437）`backupDir, berr := specrune.CreateBackup(root)` | ✓ |

提交说明「27 处在 master 上就已指错」属实：抽核 master 行 365（parseArgs doc）、1154（worktreePath）、81（New）、1035（空行）、49 / 42（输入 reader / hookPerformanceSink）、144（snapshot 分支）、59（taskShow）、18（空行）、356（`case skipAll:`）、922（oldPath）、228（Fprintln）全部与注释所称无关。

## 五处还原（7811e0b7、e6105f21）

| 文件 | HEAD 行 | 与 master 比对 |
|---|---|---|
| core/internal/specrune/io_test.go | 35 | 与 master:35 逐字相同，位置相同（Fatal 之后、`os.Stat` 之前） |
| core/internal/cli/lifecycle.go | 457 | 与 master:464 逐字相同，仍夹在「拿不到交互（管道 / CI）落回…」前 |
| core/internal/cli/autoupdate.go | 568-570 | 与 master:586-588 逐字相同（两句 + `//` 分隔行），正上方即 `func acquireAutoUpdateLock` |
| plugins/dsh/locate.js | 1 | 与 master:1 逐字相同 |
| plugins/pi/src/install.mjs | 308 | 与 master:310 逐字相同，紧跟 `function installedAt(root)` |

`git diff master -- <五个文件>` 里这五句已不再出现；两个提交的 diff 只有这 5 行（含 1 行 `//`），没有夹带别的改动。R3「只删不改」：还原的是 master 原文，净效果等于没动，P2 子序列自然成立。

## A 的 minor「archive_branch_wording_test.go 不评判动机」不还原——站得住

- HEAD core/internal/specrune/archive_branch_wording_test.go:146-150 的禁用词循环（「修好其中出错的那个字段」「从未以 PR 形式落地」「仅当」）禁的正是评判动机的措辞，是这条口径的结构性承载：加回评判措辞会被它抓红。
- 文件头 11-12「不是用户『写错』了某个字段……不替用户判断」；归档侧 119「不再假定用户写错了字段，也不再替用户判断这份工作有没有以 PR 落地」。
- 开工侧 doc 135-136「同一条事实要在开工时说出来，并给出『现在切分支』这个还能补救的下一步」；正向循环 141 断言的就是事实 + 下一步（`base_branch`、`现在切分支`、`specrune task set-branch`）。
- 按 design §1 第 2 步：说不出删掉这句后读者会做错什么改动。
- 更正一处引用：主会话说的「文件头第 136 行」其实是 TestStartBranchCollisionWarning 的 doc 行，文件头在 11-12；两处都在，不影响结论。丢掉的只有「与归档同源」这个交叉引用，内容上由文件头兜住。

## 特别核对过、无开项的类别

- 三个提交触及的 17 个文件：`git diff -U0 master` 里非注释行改动 0。唯一的「代码行」是 parity_test.go 三行行尾指针（代码 token 不变）和 task_validate_test.go:122 第 1 轮已接受的行尾注释摘除。
- `gofmt -l` 对 12 个 Go 文件无输出；`node --check` 对 locate.js、client.js、source.test.mjs、install.mjs 通过。
- 工作区与 HEAD 在这些文件上一致（`git status` 为空），核对的行号就是提交里的行号。
- 43b47a1d 只动数字：24 对 -/+ 行逐对看过，差异全在数字。
- `req:` / `ponytail:` / TODO / `//go:`：三个提交没碰。
- 第 1 轮 A 的 major（injection_host_contract_test.go 的 plugin.ts 指针）、B 的 major（session.go 的 `task.go:45,49`）：已改正且核过，见上表 #30、#17。
- 35 = 27 改正 + 6 计数 + 1 历史行号 + 1 段落未挪，数目对得上。

## 顺带发现（master 即如此，不属于本轮回修）

- core/internal/cli/parity_test.go:160-163「只剩 session 组是 test 侧字面量（help_test.go:59-62 说明为何生产代码里至今没有这份清单）」整句已过时：HEAD help_test.go:71 的 session 组用的是生产清单 `sessionSubcommandNames()`，help_test.go:63-64 自己写着「字面量随之退役」。这是 master 带来的旧话，不是这次删除或重锚造成的。处置是把「只剩 session 组…清单）」这个从句删掉（R3 允许的删除），由主会话定夺。
- 工作区未提交的 .specrune/spec/guides/quality-guidelines.md 新增「代码注释引用别处代码写符号名，不写 file.go:N」：按它，这 27 处指针的终局是改成符号引用，prd Out of Scope 已明确不在本任务做。

未验证：没跑 `go test` / `go vet` / `task pr`（三个提交只动注释与行尾数字，`gofmt -l` 与 `node --check` 已过；全量门禁由主会话在合并前跑）。
