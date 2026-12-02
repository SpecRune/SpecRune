# Review ledger

## Findings

### F1 · blocker · core/internal/cli/tracker_pr.go:418,493,528
Evidence: `parseArgs(args, "pr", "issue", "stdin", "list", "json", "help", "h")` 把 `pr` 登记成**布尔**旗标，`parseArgs`（`core/internal/cli/cli.go:396-399`）对布尔旗标直接 `continue`、永不消费下一个 token。于是 `--pr 12` → `bools["pr"]=true`、`12` 变位置参数：`flags.flag("pr")` 拿到 `""`（`tracker_pr.go:493`）落点退回 issue，`commentBody` 的 `flags.arg(1)`（`tracker_pr.go:528`）把 `"12"` 当文件读。实测 `comment <任务> --pr 9 --stdin` → `读取 9 失败: open 9: no such file or directory`；`--pr=9` 才可用；`--pr --stdin` 静默发到 issue。文档全用 `--pr <号码>` 形式（`tracker_pr.go:23`、`core/internal/cli/task.go:163-166`、`.specrune/spec/external-tracker.md:45`、prd 验收标准第 2 条），即写进验收标准的入口形式是坏的。
- R1 open: 全部新用例只走 `meta.pr_ref` / `--issue` 两条路（`core/internal/cli/tracker_mode_test.go:155-232`），删掉 `--pr` 分支测试照样全绿。
- Fix1 fixed: `tracker_pr.go:418` 把 `"pr"` 从 `parseArgs` 的 boolSet 里去掉（只剩 `issue/stdin/list/json/help/h`），`--pr 9 --stdin` 的 `9` 不再掉进位置参数；`TestTrackerCommentExplicitPRNumber` 走 `--pr 12 --stdin` 打到 `/repos/o/r/issues/12/comments`，删掉该分支或把它放回 boolSet 都会红。根因就是 `parseArgs`（`cli.go:396-399`）遇布尔旗标直接 `continue`、永不消费下一个 token。
- R2 verified: `tracker_pr.go:421-422` 的 `parseArgs` 已无 `"pr"`；`commentPRNumber`（`tracker_pr.go:506-519`）用 `raw`/`boolFlag` 分流。独立复现：把 `"pr"` 拼回 boolSet，`TestTrackerCommentExplicitPRNumber` 立刻红（`--pr 需要正整数（--pr 后缺号码）`）；用旧实现（`flag("pr")` 空即未设置）替换 `commentPRNumber`，6 个用例红（`读取 12 失败: open 12: no such file or directory`）。另写临时 GitLab 夹具（GitLab MR 与 issue 是两条路径）实跑 `comment <任务> --pr 7 --stdin` → `merge_requests/7/notes` 命中 1 次、`issues/7/notes` 0 次，即 `--pr` 真的打到 PR 而不是 issue。

### F2 · major · core/internal/cli/tracker_pr.go:426,493
Evidence: 互斥判断与分流都用 `flag("pr")`，而 `flag()` 把「没写」与「写成空」折叠成 `""`（`cli.go:454-462`）。实测 `comment <任务> --pr --stdin`（漏号码）→ `err=nil`，评论落到 issue #5。`core/internal/cli/cli_input_surface_test.go:3-6` 把「旗标被吞、缺值静默回退」明确列为要钉死的回归类型，这里正是同一类。
- R1 open: 无用例覆盖 `--pr` 缺值形态。
- Fix1 fixed: 新增 `commentPRNumber(flags *argSet) (num int, set bool, err error)`（`tracker_pr.go:461` 上方），用 `flags.raw("pr")` 区分「没写」与「写了空」，裸 `--pr` 走 `flags.boolFlag("pr")`；裸出现/`--pr=`/`abc`/`0`/负数全部 `usagef("--pr 需要正整数…")`，互斥判断与落点分流改由返回的 `set/num` 驱动。`TestTrackerCommentPRFlagUsageErrors` 逐形态断言 `*UsageError` 且 `fx.writeCount()==0`（不许发任何请求）。
- R2 verified: `tracker_pr.go:506-519` 区分「没写」（`raw` 无此键、`boolFlag` 也假 → `set=false`）与「写了但非法」（`Atoi` 失败或 `<= 0` → `UsageError`）。`tracker_mode_test.go:291-318` 的五形态（缺值/`--pr=`/`abc`/`0`/`-3`）都走 `app.cmdTask` 真路径，各自断言 `*UsageError` 且 `fx.writeCount()==0`。实测把 `commentPRNumber` 换回旧实现后五条全红且报 `<nil> <nil>`，说明它们真的在钉这条行为而不是同义重复。

### F3 · major · core/internal/cli/tracker_mode_test.go:155-232
Evidence: 验收标准第 2 条「给了 `--pr <n>` 时请求打到 PR 端点」没有任何 CLI 级断言；`--pr` 与 `--issue` 互斥（`tracker_pr.go:426`）无测试，且因 F1 只有 `--pr=9 --issue` 形态能触发。已覆盖的只有 `meta.pr_ref` 优先、`--issue` 压过 `pr_ref`、回退到 issue 三条。整个 `--pr` 分支是测试盲区，F1 就是从这个洞漏出去的。
- R1 open: 无 `--pr <n>` 用例。
- Fix1 fixed: `tracker_mode_test.go` 补三条——`TestTrackerCommentExplicitPRNumber`（任务 `meta.pr_ref` 先写 `github:o/r#9`，再 `--pr 12 --stdin`，断言 `fx.commentsOn("12")` 拿到正文且 `fx.commentsOn("5")` 为空，同时钉住「`--pr` 压过 `pr_ref`」）、`TestTrackerCommentPRAndIssueAreExclusive`（`--pr 9 --issue` 报互斥）、`TestTrackerCommentPRFlagUsageErrors`（坏形态零写入）。夹具 `/repos/o/r/issues/{n}/comments` 本就按号码记账，无需改桩。
- R2 verified: 三条 CLI 级用例都在（`tracker_mode_test.go:268-287` 显式 `--pr 12`、`:321-332` `--pr`+`--issue` 互斥、`:291-318` 坏形态零写入），删掉 `commentTarget` 的 `prSet` 分支或把 `--pr` 放回 boolSet 都会红。但断言只到「号码对、别处为空」——GitHub issue/PR 同路径，故它抓不住「PR 落点被翻成 issue」；该残留另立 F12。

### F4 · minor · .agents/skills/specrune-review/SKILL.md:155-166
Evidence: Cloud mirror 让主会话执行 `specrune task tracker comment <task> review.md`，但 `review.md` 是 append-only 累积台账（同文件 `:103-105` 要求 `Append Round N`）——第 3 轮照做会把第 1、2 轮整段再贴一遍。prd 要求「按一轮一条评论推到云端，与 review.md 的 append-only 结构同构」，`.specrune/spec/external-tracker.md:83-86` 同义。
- R1 open: 文档无处被测试断言。
- Fix1 fixed: `.agents/skills/specrune-review/SKILL.md` 的 Cloud mirror 段改成「只推本轮那一节」，示例 `awk '/^### Round 3 /{f=1} f' review.md | specrune task tracker comment <task> --stdin`，写明 `review.md` 是 append-only 台账、整份重贴会在 PR 上留下递增副本，「一轮一条评论」写成硬要求，纠错另发一条评论而不是改旧评论。三份副本（`.agents/`、`core/internal/specrune/assets/skills/`、`plugins/claude/skills/`）用 Copy-Item 覆盖后 SHA256 均为 `AB7656B223036F17B72AEACD2C564BB40BE8BC534E32BD784A4C3681CED46921`，逐字一致。
- R2 verified: `.agents/skills/specrune-review/SKILL.md:153-171` 已改成「只推本轮 + awk 示例 + 一轮一条是硬要求 + 纠错另发一条」。三份副本用 `Get-FileHash -Algorithm SHA256` 实测同为 `AB7656B2…6921`（`.agents/`、`core/internal/specrune/assets/skills/`、`plugins/claude/skills/`），逐字一致。

### F5 · minor · core/internal/tracker/gitlab.go:155
Evidence: GitLab issue 走 `/projects/%s/issues/%d/notes`，但唯一用例是 MR 路径（`core/internal/tracker/tracker_test.go:296-333` 的桩只挂 `merge_requests/7/notes`）。prd 验收第 1 条要求三平台均可列评论，issue 分支是「改回旧实现仍绿」的缺口。
- R1 open.
- Fix1 fixed: `tracker_test.go` 的 `TestGitLabAddAndListCommentsOnMR` 同一 mux 加挂 `POST/GET /api/v4/projects/g%2Fp/issues/7/notes`，用 `issuePosted/issueListed` 断言两个端点确实被调用，并校验 `per_page=100` 与 `sort=asc`；调用侧用不带 PR 的 `CommentRef{Number: 7}` / `CommentInput{Number: 7}` 走 issue 分支。把 issue 分支改回 MR 路径该用例即红。
- R2 verified: `gitlab.go:153-160` 的 `notesPath` issue/MR 两分支；`tracker_test.go:297-368` 的 `issuePosted/issueListed` 在同一 mux 上真断言（`:310`、`:330` 校验 `per_page=100` 与 `sort=asc`）。反证：把 issue 分支改成 MR 路径后用例红，错误含 `issue notes 端点未被调用（posted=false listed=false）`——删掉 issue 分支不会静默通过。

### F6 · minor · core/internal/tracker/azure.go:167,189-206
Evidence: 声明了 `azureCommentList.TotalCount` 却从未读取，`ListComments` 也不带 `$top` / `continuationToken`；GitHub（`github.go:186`）与 GitLab（`gitlab.go:169`）都显式 `per_page=100` 并写了理由注释，只有 Azure 静默依赖服务端默认分页。
- R1 open.
- Fix1 fixed: `azure.go` 的 `ListComments` 带 `$top=100`，读响应 `TotalCount`，未取满时用响应头 `X-MS-ContinuationToken` 的 `continuationToken` 参数追页；没有可继续的 token 就报错 `Azure DevOps 只返回了 %d/%d 条评论（没有可继续的 continuation token）——无法保证台账完整`，不假装全量。为拿响应头把 `do` 拆出 `roundTrip`。测试：`TestAzureListCommentsPaginates`（两页追完 3 条、两页都断言 `$top=100`）、`TestAzureListCommentsRefusesPartialWithoutToken`（totalCount 5 只回 2 条且无 token → 错误含 `2/5`），原列表用例的桩也加了 `$top` 断言。
- R2 verified: `azure.go:206-245` 的 `$top=%d`（100）、`TotalCount` 读取、`X-MS-ContinuationToken` 追页、无 token 报 `只返回了 %d/%d 条`。反证：把 `ListComments` 换回「单次 GET、无 `$top`、无追页」的旧实现，`TestAzureCommentsOnWorkItemAndPRAttempt` 报 `$top = "", want 100`、`TestAzureListCommentsPaginates` 报 `应追两页，实际 1 页`、`TestAzureListCommentsRefusesPartialWithoutToken` 报 `缺 continuation token 时应报错`，三条全红。

### F7 · minor · core/internal/cli/tracker_mode_test.go:267
Evidence: 两次编辑拼到同一行，第二条用例被行内注释吞掉：
```go
{url: "https://example.com/o/r/pull/9", ...}, // GHE 域名任意		{url: "https://github.com/o/r/pulls", wantErr: true},
```
`{.../pulls, wantErr: true}` 从未执行；gofmt 不管注释，门禁查不出。
- R1 open.
- Fix1 fixed: `tracker_mode_test.go` 该处两条用例拆成两行，`{url: "https://github.com/o/r/pulls", wantErr: true}` 现在真正执行。合回一行即失去这条覆盖。
- R2 verified: `tracker_mode_test.go:453-454` 已是两行（`:454` = `{url: "https://github.com/o/r/pulls", wantErr: true},`）。反证：把该行 `wantErr` 改成 `false`，`TestParsePullURL` 红（`无法识别的 PR/MR URL（GitHub / GitLab）: https://github.com/o/r/pulls`），证明它真在执行；把两条合回一行（行内注释吞掉）则测试变绿——这正是旧的失效形态。

### F8 · minor · .specrune/spec/core/disk-format.md:202-206, .specrune/spec/core/cli-command-surface.md:35,353
Evidence: `disk-format.md` 列举 `meta` 的外部追踪键（`tracker`、`tracker_remote_state`）却没登记本次新增的 `pr_ref`；`cli-command-surface.md:35`（「不计进 38」）与 `:353`（「38 处 token」）仍是旧数字，本次只改了 `:33`。实测 `jsonCheckpoints` = 43 gate + 7 read = 50，新数字对。
- R1 open.
- Fix1 fixed: `disk-format.md:202-209` 的 `meta` 外部追踪键清单补上 `pr_ref`（形态 `<platform>:<owner>/<project>#<number>`，指向 PR/MR，唯一消费者是 `task tracker comment` 的落点选择，与 `tracker` 同形，同为缓存非权威）；`cli-command-surface.md:35` 与 `:353` 的 38 改成 50，与 `:33` 的「50 = 43 出口 + 7 非出口」一致。
- R2 verified: `disk-format.md:202-209` 已登记 `pr_ref`（形态与「缓存非权威」语义都在）；`cli-command-surface.md:33`/`:35`/`:353` 三处数字已是 50 = 43 + 7，与实测源码 50 处 `boolFlag("json")`、表 43 gate + 7 read 一致。同一文件另有两处数字未跟改，作为新 finding F11 记，不并入本条。

### F9 · nit · core/internal/cli/tracker_mode_test.go:213-232, core/internal/cli/tracker_pr.go:445-452
Evidence: 空正文用例只断言 `err != nil`，prd 写的是「空正文是 **UsageError**，不发请求」——若返回普通 `fmt.Errorf`，退出码从 2 掉到 1 仍绿。`trackerLoadConfig` 的「未配置 tracker」分支无用例，现有用例走的是 `commentTarget` 的「无关联」。
- R1 open.
- Fix1 fixed: 空正文用例（`TestTrackerCommentRejectsEmptyAndUnlinked`）改成 `errors.AsType[*UsageError]` 断言类型并加 `fx.writeCount()==0`；新增 `TestTrackerCommentWithoutTrackerConfig` 断言 `config.yaml 缺少 external_tracker 段` 文案且零请求。
- R2 verified: `tracker_mode_test.go:225-244` 用 `errors.AsType[*UsageError]` 断言类型并断言零写入（`:237`）；`:251-264` `TestTrackerCommentWithoutTrackerConfig` 断言 `缺少 external_tracker 段` 文案，走的确实是 `trackerLoadConfig` 分支（`:251` 用无 external_tracker 的项目，先过 `requireRepo`）。

### F10 · nit · 多处
Evidence:
- (a) `tracker_pr.go:570-580`：升序列表截断取**最旧** 20 条，评审台账最该看最新几轮。
- (b) `tracker_pr.go:577`、`azure.go:203`：`CreatedAt` 零值时打印 `0001-01-01 00:00`。
- (c) `tracker.go:225`：`time.RFC3339Nano` 已覆盖 7 位小数，第三条 layout 是死代码。
- (d) `tracker_pr.go:365`：注释称 `pr_ref` 供「看板展示」，全仓无人读。
- (e) `tracker_pr.go:585-590`：`firstLine` 只按 `\n` 切，CRLF 的 `review.md` 会留 `\r`。
- (f) `tracker_pr.go:501-509`：解析 `meta.pr_ref` 后丢弃 platform/owner/project，与 `:391` 的 link-pr 校验、`external-tracker.md:94` 的纪律不一致。
- (g) `tracker_pr.go:452-465`：`comment <任务> somefile --list` 静默忽略 `somefile`。
- R1 open.
- Fix1 fixed: (a) `printComments` 截断改为保留最新 `commentListLimit` 条并打印 `… 已省略更早的 N 条（--json 拿全量）`，`TestPrintCommentsKeepsLatestWindowAndDashesZeroTime` 用 25 条断言出现 `c24`、不出现 `c0`、提示省略 5 条；(b) 新增 `commentTimestamp(t, layout)`，零值打 `-`，文本与 `--json` 两条路都走它，同一用例分别断言文本含 ` - ` 与 JSON 含 `"created_at": "-"` 且无 `0001-01-01`；(c) `tracker.go` 删掉死的第三条 layout（`TestParseCommentTimestamp` 仍绿）；(d) `trackerLinkPR` 的注释改成实话——`pr_ref` 唯一消费者是 `comment` 的落点选择；(e) `firstLine` 先把 `\r\n`、裸 `\r` 归一成 `\n`，`TestFirstLineHandlesCRLF` 覆盖；(f) `commentTarget` 解析 `meta.pr_ref` 后比 platform/owner/project 与 config，不一致即报错并提示 `specrune task tracker link-pr <任务> <PR URL>`，`TestTrackerCommentRejectsForeignPRRef` 用 `github:other/repo#9` 与 `gitlab:o/r#9` 两种形态断言提示与零写入；(g) `comment <任务> <文件> --list` 现在报 `--list 不接受正文文件（列评论与发评论互斥）`，`TestTrackerCommentListRejectsFileArg` 覆盖。
- R2 verified: (a) `tracker_pr.go:600-612` 保留最新 20 条并打印 `… 已省略更早的 %d 条`；(b) `commentTimestamp`（`:626-631`）零值打 `-`，文本与 `--json` 都走它；(c) `tracker.go:228` 只剩 `RFC3339Nano`/`RFC3339` 两条 layout；(d) `tracker_pr.go:366-367` 注释已改成「唯一消费者是 comment 的落点选择」；(e) `firstLine`（`:635-642`）先归一 `\r\n` 与裸 `\r`；(f) `commentTarget`（`:537-543`）比对 platform/owner/project，不一致报错并指路 link-pr；(g) `tracker_pr.go:439-440` `--list` 带文件参数报 usage 错。反证：(f) 把比对改成 `if false` → `TestTrackerCommentRejectsForeignPRRef` 两形态红；(g) 删掉该分支 → `TestTrackerCommentListRejectsFileArg` 红；(a) 保留最旧 20 条则 `TestPrintCommentsKeepsLatestWindowAndDashesZeroTime` 的 ` c24` 断言红。


### F11 · minor · `.specrune/spec/core/cli-command-surface.md:38`、`core/internal/cli/json_style_test.go:84-86`
Evidence: 同一次修复只改了一半的计数。`cli-command-surface.md:33` 已写「50 处 = 43 处出口 + 7 处非出口读法」，但隔三行的 `:38` 仍是「**4 处**非出口读法：`cmdContext`…、`cmdInit` 两处、`trackerInit`」——实测非出口读法是 7 处（`context.go:47`、`misc.go:125`、`misc.go:193`、`tracker.go:110`、`tracker_pr.go:477`、`taskdoc.go:89`、`tracker_mode.go:64`），新加的三处（`tracker_pr.go:477`、`taskdoc.go:89`、`tracker_mode.go:64`）没进清单。`json_style_test.go:84-86` 同样还是「全部 **47** 处：**41** 处 gate 加 **6** 处 read」，而它正下方的表已是 43 + 7 —— 一段注释与它标注的常量自相矛盾，且这两处都是「数字即契约」的地方（该文件自己的注释写着「总数由 `TestJSONCheckpointTableMatchesSource` 与源码双向比对锁死」，但那段是 AST 比对，不比对注释里的数字，门禁抓不到）。
Impact: 读者照 `:38` 补一个读法会以为少写了一处；按注释 47 处核对表会以为表多写了两行。
Fix: `:38` 改成「7 处」并按上列 `file:line` 重写清单；`json_style_test.go:84-85` 改成与同文件表格一致的「50 处 = 43 处 gate + 7 处 read」。
Traceability: check.jsonl 指定核对 `.specrune/spec/core/cli-command-surface.md` 的「json 检查点计数」（规范准确性，标准 (b)）。
改回旧实现会不会红: 不适用（纯文档/注释）；但注意没有任何测试断言这两个数字，所以它们只能靠评审发现。
- Fix1 fixed: `.specrune/spec/core/cli-command-surface.md:38` 由「4 处」改成「7 处」，并按实测 `file:line` 重写清单（`context.go:47`、`misc.go:125`、`misc.go:193`、`tracker.go:110`、`taskdoc.go:89`、`tracker_mode.go:98`、`tracker_pr.go:477`；注意评审证据里的 `tracker_mode.go:64` 实为 gate——它的 if 分支以 `return nil, nil` 结尾，真正的 read 在 `:98` 的 `interactive :=`）；`core/internal/cli/json_style_test.go:84-85` 的表头注释由「47 处 = 41 gate + 6 read」改成「50 处 = 43 gate + 7 read」，同文件另两处 stale 的「spec §3 的 38 处」（`:678`、`:782`）一并改成 50。实测复核：非测试 `.go` 文件里 `boolFlag("json")` 共 50 处，按 `jsonCheckpoints` 同一套 AST 判据（条件内且分支以 `return` 结尾 → gate）扫出 43 gate + 7 read，逐处 read 行号与上面清单一致（`context.go:47`、`misc.go:125`、`misc.go:193`、`taskdoc.go:89`、`tracker.go:110`、`tracker_mode.go:98`、`tracker_pr.go:477`）；表身 `jsonCheckpoints` 也正好 43 行 `jsonGate` + 7 行 `jsonRead`。门禁不做注释/规范数字比对，故这条仍只能靠评审 -- `TestJSONCheckpointTableMatchesSource` 只比 AST 锚点与 `kind`。
- R3 verified: 自写 AST 扫描器（判据同 `jsonCheckpoints`：调用落在 `if` 条件内且分支以 `return` 收尾 = gate，其余 = read）扫 `core/internal/cli/` 全部非测试 `.go`，实测 `total=50 gate=43 read=7`，7 处 read 逐条为 `context.go:47`、`misc.go:125`、`misc.go:193`、`taskdoc.go:89`、`tracker.go:110`、`tracker_mode.go:98`、`tracker_pr.go:477`。`tracker_mode.go:64` 的 `if hasSection || !a.stdinInteractive() || flags.boolFlag("json") {` 分支以 `return nil, nil` 收尾，确为 gate；`:98` 的 `interactive := a.stdinInteractive() && !flags.boolFlag("json")` 才是第 7 处 read——原证据的 `:64` 是误标，Fix1 的更正成立。规范侧：`cli-command-surface.md:38` 的 7 条清单与实测逐条一致，`:33`（50 = 43 + 7）、`:35`（不计进 50）、`:355`（50 处 token）三处数字齐全；测试侧：`json_style_test.go:84-85` = 50 处 / 43 gate / 7 read，全文件已无 47 / 41 / 38 / 「6 处」残留（`:79` 的「33 行全是 true」是历史叙述，不是计数）。表身 `grep -c 'kind: jsonGate'`=43、`grep -c 'kind: jsonRead'`=7，与源码对得上。`TestJSONCheckpointTableMatchesSource`（`json_style_test.go:608-640`）只比锚点、`kind` 与长度，不解析散文里的数字——两个数仍无门禁，与 F11 的判断一致。

### F12 · minor · `core/internal/cli/tracker_pr.go:527`、`core/internal/cli/tracker_mode_test.go:268-287`
Evidence: `commentTarget` 里 `--pr` 的落点由一行 `return tracker.CommentRef{Number: prNum, PR: true}, nil` 决定（`tracker_pr.go:527`）。把这里的 `PR: true` 改成 `false`（`--pr` 静默变成「发到同号 issue」），实测 `go test ./internal/cli/ -run 'TestTrackerComment|TestPrintComments|TestJSONCheckpoint' -count=1` **70 个用例全绿**。原因是现有 CLI 级 `--pr` 用例全用 GitHub 夹具，而 GitHub 的 issue 与 PR 共用 `/repos/{o}/{r}/issues/{n}/comments`（`github.go:171-187`），号码对即绿，`PR` 标志观察不到。可用 GitLab 夹具（issue 与 MR 是两条路径，`gitlab.go:153-160`）一击即中：本轮用临时夹具跑同一命令，`PR: true` 时 `merge_requests/7/notes` 命中 1 次，改 `false` 后立刻变成 `issues/7/notes` 命中 1 次。`core/internal/tracker/tracker_test.go:297-368` 只覆盖平台层（直接构造 `CommentRef{PR:true}`），接不到这条 CLI 映射。
Impact: prd 验收标准第 2 条写的是「给了 `--pr 12` 时请求打到 **PR 端点**；（httptest 断言**路径**）」——在 GitHub 上路径相同，真正能「断言路径」的只有 GitLab；该断言缺席，未来任何一次落点重构（例如把 `PR` 标志换掉、或在 `commentTarget` 里改判据）都会静默回归而全绿。
Fix: 在 `tracker_mode_test.go` 增一条 GitLab CLI 用例（`SetExternalTracker` 用 `Type: "gitlab", Owner: "g", Project: "p"` 指向 httptest，任务 `meta.tracker = gitlab:g/p#5`），跑 `comment <任务> --pr 7 --stdin`，断言 `/api/v4/projects/g%2Fp/merge_requests/7/notes` 命中且 `/issues/7/notes` 未命中；再加一条不带 `--pr` 的反向断言。本轮验证该形态可跑通（临时用例通过）。
Traceability: prd 验收标准第 2/3 条（标准 (a)）。
改回旧实现会不会红: 现在不会（70 用例全绿）；补上 GitLab 用例后，把 `PR: true` 改回 `false` 会红（本轮实测 `mr=0 issue=1`）。
- Fix1 fixed: `core/internal/cli/tracker_mode_test.go` 新增 `TestTrackerCommentPRFlagHitsMREndpointOnGitLab`（GitLab 桩 `newGitLabCommentsFixture`，只挂 `POST /api/v4/projects/g%2Fp/merge_requests/7/notes` 与 `POST /api/v4/projects/g%2Fp/issues/{7,5}/notes` 并分别计数；`gitlabOnlineProject` 用 `Type: gitlab / Owner: g / Project: p` + `meta.tracker = gitlab:g/p#5`），跑 `tracker comment <任务> --pr 7 --stdin` 断言 MR 端点命中 1 次、issue 端点 0 次，再补一条不带 `--pr` 的反向断言（issue 1 次、MR 0 次）证明夹具能分辨两条路径。`tracker_pr.go:527` 仍为 `CommentRef{Number: prNum, PR: true}`。反证：把该行 `PR: true` 改成 `false`，用例红并报 `--pr 7 应命中 MR 端点 1 次、issue 端点 0 次，实际 MR=0 issue=1`，已还原。
- R3 verified: 本轮自跑反证。把 `tracker_pr.go:527` 的 `CommentRef{Number: prNum, PR: true}` 改成 `PR: false` → `TestTrackerCommentPRFlagHitsMREndpointOnGitLab` 红：`tracker_mode_test.go:348: --pr 7 应命中 MR 端点 1 次、issue 端点 0 次，实际 MR=0 issue=1`。还原后 `md5sum core/internal/cli/tracker_pr.go` = `12afa94aa92996a1b33d64e1dba36466`（与改前同）、`git diff -- core/internal/cli/tracker_pr.go` 空、`git status --short` 与改前一致、`go build ./...` 通过。夹具（`tracker_mode_test.go:363-404`）只挂 `POST …/merge_requests/7/notes`、`…/issues/7/notes`、`…/issues/5/notes` 三处并分别计数，反向断言（`:351-360`）拿到 issue=1 / MR=0，证明它真能分辨两条路径——改回旧实现必红，绿色不再依赖 GitHub 同路径的巧合。`go test ./internal/cli/ -run TestTrackerComment -count=1` → 18 passed。

### F13 · nit · `.specrune/spec/external-tracker.md:45`、`core/internal/cli/tracker_pr.go:18-20`
Evidence:
- (a) 规格写「`--list` 列已有评论，默认打 20 条，超出只报计数」，但实现是**保留最新 20 条、全部打印，并另起一行报出被省略的较早条数**（`tracker_pr.go:600-612`：`… 已省略更早的 %d 条（--json 拿全量）` 之后再逐条打印 20 行）。「超出只报计数」读起来是「不打印正文、只报个数」，与实际输出不符；F10a 定下的语义正是「保留最新 + 报省略数」，规格该照实写。
- (b) `trackerPRHelp` 的注释写「打印 PR 身份与评论**两条**子命令的用法」，函数体只打了 `comment` 一行（`tracker_pr.go:22-29`）；`link-pr` 的用法只出现在 `tracker.go:63` 的 `trackerHelp` 清单里。注释与实现不符，属 F10(d) 同一类「注释得说实话」。
Impact: 读者据规格预期「20 条以上看不到正文」，实际看得到最新 20 条；维护者据注释以为 `link-pr` 有自己的用法块。
Fix: (a) 规格改「默认保留并打印最新 20 条，超出另报被省略的较早条数」；(b) 注释改成「打印评论子命令的用法」，或把 `link-pr` 一行补进 `trackerPRHelp`。
Traceability: 标准 (b)（`.specrune/spec/external-tracker.md` 是本任务明文同步的规范文件）。
改回旧实现会不会红: 不适用（文案类）；`TestPrintCommentsKeepsLatestWindowAndDashesZeroTime` 只断言行为，不断言规格文字。
- Fix1 fixed: (a) `.specrune/spec/external-tracker.md:45` 的 `--list` 语义改成「按时间正序全部打印；超过 20 条时打印**最新**窗口的 20 条，并在开头另报被省略的较早条数（`--json` 拿全量）」，与 `tracker_pr.go:600-612` 的实现一致；顺手把 `tracker_pr.go:585-587` 的 `commentListLimit` 注释从「超过则只报计数」改成「保留最新 20 条 + 报省略数」。(b) `tracker_pr.go:18` 的 `trackerPRHelp` 注释改成「打印评论子命令的用法（`link-pr` 的用法行在 trackerHelp 的清单里）」，输出格式未动。
- R3 verified: (a) `external-tracker.md:45` 现写「按时间正序全部打印；超过 20 条时打印**最新**窗口的 20 条，并在开头另报被省略的较早条数（`--json` 拿全量）」，与 `tracker_pr.go:590-620` 逐句对得上：`commentListLimit`（`:588`）= 20，`omitted = len(shown) - 20` 后先打 `… 已省略更早的 %d 条（--json 拿全量）`（`:617`）再逐条打窗口内的行，`--json` 分支（`:591-598`）不经截断、返回全量；`commentListLimit` 的注释（`:583-587`）是同一语义。(b) `trackerPRHelp` 的注释（`tracker_pr.go:18`）只声明「打印评论子命令的用法（`link-pr` 的用法行在 trackerHelp 的清单里）」，函数体只打 `comment` 一行（`:29-36`），`link-pr <任务> <PR URL> [--json]` 的用法行确在 `tracker.go:60` 的清单里——注释与实现一致，不再声称有第二个用法块。

## Rounds

### Round 1 — 2026-12-01
Diff: working tree vs HEAD（`feature/external-task-tracker`，28 项改动）
Reviewer: specrune-check（acp_delegate reviewer，runId del_mx4musid_cm2y）
Candidate: red
Verdict: red
New: F1, F2, F3, F4, F5, F6, F7, F8, F9, F10
Verified: none
Notes:
- 三平台评论端点、落点优先级结构、只留言不提交 review 状态、GitHub/Azure/GitLab(MR) 端点与 `per_page=100`、在线夹具真实性、json 检查点与帮助文本按文件分域 —— 均 verified（详见下方 Verified 表）。
- 空测试「改回旧实现仍绿」发现 3 处（F1、F3、F5）。
- 门禁未复跑（主会话已跑全绿：go build / vet / gofmt / go fix -diff / golangci-lint 0 issues / go test ./internal/... / specs --check）。
- 评审轮未编辑任何文件；`git status --short` 与评审前一致。

### Round 1 · Verified 明细
| 验收项 | 结论 | 证据 |
|---|---|---|
| 落点优先级结构 | 结构正确，`--pr` 分支不可达（F1） | `tracker_pr.go:492-519` |
| 只留言不提交 review 状态 | verified | 全仓 `REQUEST_CHANGES\|APPROVE` 仅注释；`Platform` 只有 `AddComment`/`ListComments`（`tracker.go:39-43`） |
| GitHub 评论端点 + `per_page=100` + PR 同路径 | verified | `github.go:171,184-186`；`tracker_test.go:253-295` |
| GitLab MR notes | verified（issue 侧见 F5） | `gitlab.go:151-175`；`tracker_test.go:296-333` |
| Azure 只有 work item 评论、`--pr` 报错 | verified | `azure.go:180-183,191-193`；`tracker_test.go:335-380` |
| 评论用例真跑在线路径 | verified | `tracker_mode_test.go:129-134` 显式 `Mode: tracker.ModeOnline`；`tracker_doc_test.go:445-448` |
| 三处 review skill 逐字同步 | verified（内容冲突见 F4） | `git diff` 三文件 |
| json 检查点与帮助文本登记 | verified | `json_style_test.go:340-362`；`tracker_pr.go:22-29`；实测 43 gate + 7 read = 50 |

### Round 1 · Fix1 — 2026-12-01
Diff: Round 1 之后的工作树（修复 F1..F10，未提交）
Actor: specrune-implement（本会话）
Fix round — 只记录修复，不改 finding 状态；F1..F10 的 `R1 open` 保持原样，待下一轮 fresh check 判定。
门禁实跑（`cd core`）：
- `go build ./...` → 无输出（成功）
- `go vet ./internal/...` → 无输出（成功）
- `gofmt -l ./internal` → 无输出（无未格式化文件）
- `go fix -diff ./...` → 无输出（无需现代化改动）
- `golangci-lint run ./...` → `0 issues.`
- `go test ./internal/... -count=1` → 全量通过：`ok specrune/internal/cli 228.890s` / `ipc 0.047s` / `jscompat 0.039s` / `mem 2.110s` / `specrune 99.527s` / `tracker 0.085s` / `ui 0.078s`，exit=0
仓库根 `dist/specrune.exe specs --check` → `规格引用校验通过：没有悬空引用，也没有未被 index 收录的孤儿规范文件。文档示例 80 条。spec 体积：54 文件 / 719.0 KB / 10708 行`，exit=0
反证：把 `"pr"` 重新拼回 `parseArgs` 的 boolSet 后，`TestTrackerCommentExplicitPRNumber` 报 `--pr 需要正整数（--pr 后缺号码）` 变红，已还原。

### Round 2 — 2026-12-01
Diff: working tree vs HEAD（`feature/external-task-tracker`，25 文件，+1244/−741），评审面 = 本轮 12-01-tracker-review-comments 的改动（`core/internal/cli/tracker_pr.go`、`core/internal/cli/tracker_mode_test.go`、`core/internal/tracker/{gitlab,azure}.go`、`core/internal/tracker/tracker_test.go`、`.agents/skills/specrune-review/SKILL.md` 三份副本、`.specrune/spec/{external-tracker,core/disk-format,core/cli-command-surface}.md`）。工作树里另有 12-01-tracker-pr145-review 的改动（`context.go`/`decompose.go`/`store.go`/`taskdoc.go`/`specrune-spec-health` 等），不属本任务验收面，本轮不评。
Reviewer: specrune-check（inline，无 sub-agent dispatch 工具；本轮为全新独立评审，未参照 Round 1 结论，逐条重跑）
Candidate: red（新增 F11 minor、F12 minor、F13 nit；无新 blocker/major；F1–F10 全部 terminal）
Verdict: 未写（按角色约束，最终判定留给主会话）
New: F11, F12, F13
Verified: F1, F2, F3, F4, F5, F6, F7, F8, F9, F10
Notes:
- 所有判定证据都是本轮自己跑出来的：`go test ./internal/tracker/ -count=1`（24 passed）、`go test ./internal/cli/ -run 'Tracker|Comment' -count=1`（47 passed）、以及在仓库副本（`~/r2probe/core`，仓库外）上逐条做的反证实验。未引用 Round 1 或 Fix1 的自述。
- 反证清单（改回旧实现会不会红）：把 `"pr"` 拼回 boolSet → `TestTrackerCommentExplicitPRNumber` 红；`commentPRNumber` 换回 `flag("pr")` 旧实现 → 6 用例红；GitLab `notesPath` 砍掉 issue 分支 → `TestGitLabAddAndListCommentsOnMR` 红；Azure `ListComments` 换回无 `$top`/无追页 → 3 个 Azure 用例红；`parsePullURL` 的 `pulls` 用例 `wantErr` 翻转 → 红；`commentTarget` 的仓库比对改成 `if false` → `TestTrackerCommentRejectsForeignPRRef` 红；`--list` 文件参数分支删掉 → `TestTrackerCommentListRejectsFileArg` 红。**唯一没红的是把 `commentTarget` 的 `PR: true` 改成 `false`** —— 见 F12。
- F1 的真复现：临时 GitLab 夹具下 `comment <任务> --pr 7 --stdin` 打 `/projects/g%2Fp/merge_requests/7/notes`（命中 1 次），`/projects/g%2Fp/issues/7/notes` 0 次。F2 的五形态（裸 `--pr`/`--pr=`/`abc`/`0`/`-3`）经 `app.cmdTask` 真路径全部落到 `*UsageError` 且桩零写入。
- 文档数字：`grep -c` 实测源码 50 处 `boolFlag("json")`、表 43 `jsonGate` + 7 `jsonRead`，与 `cli-command-surface.md:33/35/353` 一致；但同文件 `:38` 与 `json_style_test.go:84-86` 仍是旧计数（F11）。
- 三份 review skill 副本 `Get-FileHash -Algorithm SHA256` 实测同值 `AB7656B223036F17B72AEACD2C564BB40BE8BC534E32BD784A4C3681CED46921`。
- 台账标签：本文件已有 `### Round 2 (fix)` 一节，与本节（第 2 轮 check）同名前缀。SKILL 的 Cloud mirror 用 `awk '/^### Round 3 /{f=1} f'` 这类模式取单轮，若照此取 `^### Round 2 ` 会同时匹配 fix 段与本节，与「一轮一条评论」冲突。建议主会话把 fix 段改名为 `### Round 1 · Fix1`（本轮只追加，不改历史段落）。
- 只读约束已遵守：本轮唯一写过的文件是 `review.md`；临时测试写在仓库外的 `~/r2probe/core`，`git status --short` 与评审前一致（25 modified + 4 untracked，均为既有改动）。

### Round 2 · Fix1 — 2026-12-01
Diff: Round 2 之后的工作树（修复 F11/F12/F13）
Actor: specrune-implement（本会话）
Fix round — 只记录修复，不改 finding 状态；F11/F12/F13 的 `R2` 状态行保持原样，待下一轮 fresh check 判定。

改了什么：
- F11：`.specrune/spec/core/cli-command-surface.md:38` 由「4 处非出口读法」改成「7 处」并按实测 `file:line` 重写清单（`context.go:47`、`misc.go:125`、`misc.go:193`、`tracker.go:110`、`taskdoc.go:89`、`tracker_mode.go:98`、`tracker_pr.go:477`）；`core/internal/cli/json_style_test.go:84-85` 表头注释改成「50 处 = 43 处 gate + 7 处 read」，同文件 `:678` / `:782` 两处 stale 的「spec §3 的 38 处」一并改成 50。注意评审证据里的 `tracker_mode.go:64` 是 gate（if 分支以 `return nil, nil` 结尾），真正的第 7 个 read 在 `:98` 的 `interactive := a.stdinInteractive() && !flags.boolFlag("json")`。
- 实测复核（不靠注释里的数）：用与 `jsonCheckpoints` 同一套 AST 判据（调用在 if 条件内且分支以 `return` 结尾 → gate，其余 read）扫 `core/internal/cli` 全部非测试 `.go`：`total=50 gate=43 read=7`。7 处 read 逐条为 `context.go:47`、`misc.go:125`、`misc.go:193`、`taskdoc.go:89`、`tracker.go:110`、`tracker_mode.go:98`、`tracker_pr.go:477`；表身计数同为 43 行 `jsonGate` + 7 行 `jsonRead`。按文件分布：task.go 16、context.go 6、tracker_pr.go 6、mem.go 5、misc.go 5、session.go 4、taskdoc.go 2、tracker.go 2、tracker_mode.go 2、doctor.go 1、skills.go 1。
- F12：`core/internal/cli/tracker_mode_test.go` 新增 `TestTrackerCommentPRFlagHitsMREndpointOnGitLab`，夹具 `newGitLabCommentsFixture`（只挂 `POST /api/v4/projects/g%2Fp/merge_requests/7/notes`、`POST /api/v4/projects/g%2Fp/issues/7/notes`、`POST /api/v4/projects/g%2Fp/issues/5/notes`，MR/issue 分别计数）+ `gitlabOnlineProject`（`Config{Mode: online, Type: gitlab, Owner: g, Project: p, BaseURL: httptest}`，任务 `meta.tracker = gitlab:g/p#5`）。断言行 `--pr 7` 时 MR=1/issue=0，另加一条不带 `--pr` 的反向断言 issue=1/MR=0（证明夹具能分辨两条路径）。`tracker_pr.go:527` 仍是 `CommentRef{Number: prNum, PR: true}`。
- F13：(a) `.specrune/spec/external-tracker.md:45` 的 `--list` 语义改成「按时间正序全部打印；超过 20 条时打印**最新**窗口的 20 条，并在开头另报被省略的较早条数（`--json` 拿全量）」；`tracker_pr.go:585-587` 的 `commentListLimit` 注释同步改成同一语义。(b) `tracker_pr.go:18` 的 `trackerPRHelp` 注释改成「打印评论子命令的用法（`link-pr` 的用法行在 `trackerHelp` 的清单里）」，输出格式未动。

F12 反证（必做，已还原）：把 `tracker_pr.go:527` 的 `PR: true` 改成 `PR: false` →
```
=== RUN   TestTrackerCommentPRFlagHitsMREndpointOnGitLab
    tracker_mode_test.go:348: --pr 7 应命中 MR 端点 1 次、issue 端点 0 次，实际 MR=0 issue=1
--- FAIL: TestTrackerCommentPRFlagHitsMREndpointOnGitLab (0.83s)
```
还原后 `go test ./internal/cli/ -run 'TestTrackerComment' -count=1` → `ok specrune/internal/cli 7.429s`。

门禁实跑（`cd core`）：
- `go build ./...` → 无输出（成功）
- `go vet ./internal/...` → 无输出（成功）
- `gofmt -l ./internal` → 无输出（无未格式化文件）
- `go fix -diff ./...` → 无输出（无需现代化改动）
- `golangci-lint run ./...` → `0 issues.`
- `go test ./internal/... -count=1` → `ok specrune/internal/cli 225.728s` / `ipc 0.033s` / `jscompat 0.040s` / `mem 1.732s` / `specrune 96.678s` / `specrune/internal/specrune/assets [no test files]` / `tracker 0.072s` / `ui 0.067s`，exit=0
仓库根 `dist/specrune.exe specs --check` → `规格引用校验通过：没有悬空引用，也没有未被 index 收录的孤儿规范文件。文档示例 87 条（--verbose 逐条查看）。spec 体积：54 文件 / 719.3 KB / 10710 行（退役块 72 行，最大 .specrune/spec/cli-contract.md 25.5 KB）`，exit=0

约束：未 `git add` / `git commit`；未碰 `.specrune/tasks/12-01-tracker-pr145-review/`；临时扫描器写在仓库外（`%TEMP%\jsonscan`），仓库内无残留夹具。

### Round 3 — 2026-12-01
Diff: working tree vs HEAD（`feature/external-task-tracker`，25 modified + 4 untracked）。评审面 = 本任务改动：`core/internal/cli/tracker_pr.go`（新增未跟踪文件，`tracker.go` 的 link/push/pull/link-pr/comment 抽到这里）、`core/internal/cli/tracker.go`、`tracker_mode_test.go`、`tracker_test.go`、`core/internal/tracker/{github,gitlab,azure,tracker}.go`、`core/internal/tracker/tracker_test.go`、`core/internal/cli/json_style_test.go`、`.agents/skills/specrune-review/SKILL.md` 三份副本、`.specrune/spec/{external-tracker,core/disk-format,core/cli-command-surface}.md`。工作树里 12-01-tracker-pr145-review 的改动（`context.go`/`decompose.go`/`store.go`/`taskdoc.go`/`specrune-spec-health`）不属本任务验收面，不评。
Reviewer: specrune-check（inline，本会话无 sub-agent dispatch 工具 = 弱新鲜度；本轮从台账重新起步，不引用 Round 1/2 自述，全部证据自己重跑重读）
Candidate: green
Verdict: green（主会话确认：本轮是从台账重新起步的独立 dispatch；除 `review.md` 外未写仓库文件；无新 blocker/major；F1–F13 的最新事件均为 `verified`，无 `open`/`fixed` 残留）
New: none
Verified: F11, F12, F13（本轮新判 `verified`）；F1–F10 的终点状态仍是 `R2 verified`，本轮抽读复核未发现被 Round 2·Fix1 破坏的点（见 Notes）
Notes:
- **F11 复核方式**：不数注释，自写 AST 扫描器（仓库外 `/tmp/jsonscan`）按 `jsonCheckpoints` 同一判据扫 `core/internal/cli/` 非测试 `.go`：`total=50 gate=43 read=7`，7 处 read 与规范 `:38` 的清单逐条相同；`tracker_mode.go:64` 确认是 gate（`return nil, nil` 收尾），`:98` 才是 read。规范 `:33`/`:35`/`:355` 与测试 `:84-85` 均已是 50/43/7，无 47/41/38 残留。
- **F12 复核方式（反证实跑）**：`PR: true` → `false` 后 `TestTrackerCommentPRFlagHitsMREndpointOnGitLab` 红（`实际 MR=0 issue=1`）；还原后该文件 md5 `12afa94aa92996a1b33d64e1dba36466` 与改前一致、`git diff` 空、`go build ./...` 通过。至此 prd 验收第 2 条「断言路径」在 GitLab 侧真正落钉。
- **F13 复核方式**：把 `external-tracker.md:45` 的文字与 `tracker_pr.go:588/590-620`（`omitted` 先打、窗口后打、`--json` 全量）逐句对照；`trackerPRHelp` 注释与函数体、`tracker.go:60` 的 `link-pr` 行对照。
- **F7 复跑反证（顺带）**：`tracker_mode_test.go:557` 的 `{url: "https://github.com/o/r/pulls", wantErr: true}` 翻成 `false` → `TestParsePullURL` 红（`无法识别的 PR/MR URL（GitHub / GitLab）: https://github.com/o/r/pulls`）；还原后该文件 md5 `d4944b7f293f2bc12c7f70a267a730e0` 与改前一致。它确实在执行，不是被行内注释吞掉的那一条。（该行在 R2 记录里写作 `:453-454`，因 Fix1 新增用例后行号下移。）
- **F1–F10 抽读**：F1 `tracker_pr.go:422` 的 `parseArgs` 仍无 `"pr"`；F2 `commentPRNumber:506-519` 仍区分没写/非法；F5 `gitlab.go:153-160` 的 issue/MR 两分支在；F6 `azure.go:206-245` 的 `$top=100`+追页+无 token 报错在；F8 `disk-format.md:204` 的 `pr_ref` 与 `cli-command-surface.md` 三处数字在；F9 `tracker_mode_test.go:232-234` 的 `errors.AsType[*UsageError]` 与 `tracker.go:88` 的「缺少 external_tracker 段」在；F10 (a) `:617` 省略行、(b) `:627-631` 零值打 `-`、(c) `tracker.go:228` 两条 layout、(d) `:366-367` 注释、(e) `:636-641` CRLF 归一、(f) `:537-543` 仓库比对、(g) `:439-440` `--list` 拒文件全在。Round 2·Fix1 只动了两个文件的注释块、一段规范文字、`json_style_test.go` 的散文数字，并新增一条用例，未触碰上述行为。
- **台账结构**：`### Round 1 · Fix1` 与 `### Round 2 —` 前缀已不同；`### Round 2 · Fix1` 与 `### Round 3` 亦不同。F1–F13 的**最新**事件现在是 `R2 verified` / `R3 verified`，全部终态，无 `open`/`fixed` 作为最后一条（各 finding 里更早的 `R1 open`、`Fix1 fixed` 是 append-only 历史，按 skill 规定「当前状态 = 最后一条事件」）。
- 本轮实跑：`go build ./...`（OK）、`go test ./internal/cli/ -run 'TestTrackerComment' -count=1`（18 passed）、`-run 'TestJSONCheckpoint|TestJSON'`（53 passed）、`-run 'TestJSONCheckpointTableMatchesSource|TestJSONFlagDeclarationsHaveReaders|TestHelp|TestFlag'`（18 passed）、`go test ./internal/tracker/ -count=1`（24 passed）、`dist/specrune.exe context compile --role check --task 12-01-tracker-review-comments --json`（拿到 context）、`dist/specrune.exe specs --check`（exit=0）。全量门禁由 fix round 跑过，本轮未重跑。
- **写入边界**：仓库文件只写了本 `review.md`。为做 F12/F7 反证临时改过 `core/internal/cli/tracker_pr.go` 与 `tracker_mode_test.go`，两次都用 `md5sum` 证明确已逐字节还原（`12afa94a…` / `d4944b7f…`），`git status --porcelain` 的内容哈希在评审前后同为 `fb82d83b5724cd018363df60394060ad`（任务目录整目录未跟踪，故本文件的追加不改变该列表——它与评审前逐字相同，说明没有别的文件被留下改动）。未 `git add`/`git commit`，未改代码 / 规范 / 任务产物 / 模板，未发云端评论。
- 三点仍需主会话注意（不是 finding，不阻塞）：① `### Round 2 · Fix1` 存在，用 `awk '/^### Round 2 /{f=1} f'` 取第 2 轮会把 fix 段一起带上，推第 3 轮时用 `^### Round 3 ` 即可；② 三轮上限已到，若主会话要再修任何东西就得显式延期；③ 本轮是 inline 评审（无 dispatch 工具），按 skill「inline 新鲜度较弱」的说明，最终绿由主会话判定。
