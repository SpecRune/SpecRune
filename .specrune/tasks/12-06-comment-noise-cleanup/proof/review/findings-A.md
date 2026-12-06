# deletions-A.log 评审：81 个文件、248 条删除（整行删 224 行，其中 11 行是空的 `//` 分隔行；行内删改 24 处）

判据：design.md §1「删掉这行注释，读者会不会做出错误改动」。日志 579 行逐行读完；每条拿不准的都用 `git show master:<路径>` 看了旧文件的上下文，再看 HEAD 剩下的句子读不读得通。

## 开项

级别 | 路径 | master 行号 | 被删的文字 | 为什么不该删（或哪里不对） | 建议动作
---|---|---|---|---|---
major | core/internal/specrune/injection_host_contract_test.go | 190 | （行内只改数字）`plugin.ts:538 真有一行这种形状（\`${cond ? \`…\` : ""}\`）` → `plugin.ts:536 …` | 指针指错了。仓库里唯一的 plugin.ts 是 `plugins/opencode/src/plugin.ts`，第 536 行是一句 debug 模板串；`plugins/pi/src/extension.ts` 第 536 行是空行。这个形状实际在 `plugins/opencode/src/plugin.ts:915`（master 上是 919）的 `injectContext` 里。master 上的 538 本来就指错，重锚后的 536 仍是一句假话 | 只需改字：按 quality-guidelines「引用别处写符号名不写 file.go:N」，写成「OpenCode 插件 `injectContext` 里真有一行这种形状」
minor | core/internal/specrune/archive_branch_wording_test.go | 145 | 口径与归档同源：说事实，给下一步，不评判动机。 | 文件头和归档侧用例保留了「说事实、给下一步、不替用户判断」，但开工侧警告这条用例没有禁用词清单（归档侧 L123-127 有），「不评判动机」在开工侧已没有任何断言或文字承载 | 还原从句「不评判动机」
minor | core/internal/specrune/io_test.go | 35 | `既有目标（目录）必须原样还在——`（留下的半句是「旧实现会 os.Remove 掉它再重试成功。」） | 删掉的是契约，留下的是历史；留下的句子没有主语，要读到下面的 `os.Stat` 才知道在说什么。契约在 Fatal 文案里有（「替换失败后既有目标必须仍在」），两可，但按设计规则更该留前半句 | 还原从句「既有目标（目录）必须原样还在——」

## 硬伤核对（非注释代码行改动）

- 按「不以 //、/*、*、# 开头且不含 //」的口径，日志里**没有**非注释代码行改动（`-`/`+` 各 0 条）。
- 有 2 处是代码行尾的注释被摘掉，代码词法不变，不算硬伤，不需要还原；请主会话的 P1 词法等价证明把它们覆盖到：
  - `core/internal/specrune/specfix_test.go:160`：`if got := gitCommitCount(t, root); got != 4 { // init + touch + rot-commit(在 run 前? 无) …`
  - `core/internal/specrune/start_worktree_test.go:118`：``const malformed = `{"title": "broken", ` // 截断的 JSON``

## 特别核对过的类别

- `req:` 行：日志所有 `-` 行里一条都没有（grep `req:` 为 0）；`req:cli-contract#ipc-payload-contract`（store.go）等引用都在保留的句子里。
- 刻意不测 / 刻意不做：`-` 行里没有「刻意」「跳过」字样；各测试里「四类跳过」「isolateHome 理由」「同族漏测成员」的说明都在 HEAD。
- 导出符号 doc：用脚本把每条被删的 doc 注释和它下面一行声明对了一遍，全部挂在未导出的小写符号上，且只删了「把名字翻译一遍」的首句，后面的「为什么」都在；`ops.go:265` 删的是导出常量 `AlternativesHeadings` 上方的横幅，它的 doc 完整。
- jscompat 例外、空 catch/分支、TODO/FIXME、ponytail、nolint：本日志不含这些内容的删除。
- 半句删除（24 处行内改）：逐处对过剩下的半句。`injection_host_contract_test.go:60`「失效模式是本任务里最阴的一类：」→「失效模式：」、`sessionrecord.go:65`「写入路径恒为空，行为不变。」→「写入路径恒为空。」、`compile_research_priority_test.go:196` 去掉「（曾用 Sleep 隔开）」等都更干净；除上表三处外没有变味的。
- 历史类删除（「旧实现正是这么删的…」specfix_test.go:559-564、:637-639；「这条约定此前只对 Pi 成立」；「那两个文件正被其它任务改动」task_lifecycle_fix_test.go:18）：都是变更历史或过时的任务状态，删得对，保留的句子仍自洽。
- `store.go:1310-1311`：删的是一个叠了两层的 doc 里重复的第二段首句，第一段与「返回值与错误是两个独立维度…（req:…）」都在。

## 评审重点

- `core/internal/specrune/injection_host_contract_test.go`：唯一的 major。`plugin.ts:538→536` 这条重锚在 master 上就是错的，重锚后还是错的；建议主会话把其余 34 处行号重锚也用「指向的那一行真的含被引内容」核一遍，别只按行数偏移改。
- `core/internal/specrune/specfix_test.go`：本日志里删除最多的非测试噪音文件（F16-1、F16-2、F20 三段长理由 + 一处代码行尾注释）。F16 两段是旧实现的历史，删对了；F20 删掉的两行是「修之前为什么是红的」，保留部分靠上文「同一行里的另一个活链接」仍然读得通，可以不动。
- `core/internal/specrune/io_test.go`、`core/internal/specrune/archive_branch_wording_test.go`：两处 minor，都是两可，还原一个从句成本为零。
- `core/internal/specrune/ablationstore.go`：`pidAlive` 的 doc 现在以「之所以需要它：」开头，先行词只剩函数名，能读，但不合 Go doc「以名字开头」的习惯，顺手看一眼即可。
