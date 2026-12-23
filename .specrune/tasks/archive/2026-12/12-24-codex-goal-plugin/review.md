# Review ledger

## Findings

### F1 · blocker · plugins/codex/goal-runtime/guard.go:171
Evidence: 在隔离任务中，先写一行绿色终审，接着写一个波浪号围栏的 HTML 示例，示例只含注释起始符，围栏外最后一行给出红色候选。调用已打包程序的 `finish` 实际返回 `phase=finished`。先对全文删除注释会吞掉真正的最后一行，错误地沿用旧终审。
- R1 open: 解析评审时区分代码围栏和注释，补回归用例，证明末尾红色候选能阻止收尾。

### F2 · major · plugins/codex/src/native-command.mjs:78
Evidence: 在临时项目运行包入口 `goal install`。写入单一 running 回执后，`goal uninstall` 正确拒绝。改成 `{"phase":"running","phase":"released"}` 后却退出 0 并删除技能和 Hook。转义重复键 `ph\u0061se` 也会通过预检。Go 的 main.go:78 会拒绝同一份含重复键的回执，安装器直接用 JSON.parse 取了末值，无法确定该任务是否已释放。
- R1 open: 对歧义回执停止安装及卸载，保留原有文件。覆盖重复键和转义键。

### F3 · blocker · plugins/codex/goal-runtime/guard.go:216
Evidence: 在不区分大小写的 macOS 测试卷，两个会话分别绑定 `01-01-item` 和 `01-01-ITEM`，两路径的 samefile 为真。隔离项目使用真实 CLI 和包内 Go 程序，两次 `pin` 都返回 `phase=running`，生成两份指向同一任务的活动回执。仅比较 taskRef 字符串无法互斥。
- R1 open: 按实际任务目录身份排除重复占用，保留区分大小写卷上不同目录的独立性，增加平台适配的回归用例。

## Rounds

### Round 1 — 2026-12-24
Diff: git diff --cached 95674eae
Reviewer: specrune-check
Candidate: red
New: F1, F2, F3
Verified: none
Notes: 检查原生市场、项目安装、旧版迁移、Hook 来源、任务保护及打包路径。git diff --cached --check、Go vet、Go test 通过。Node 定向测试 134 项，131 通过，3 跳过。三项问题均已在隔离项目复现。
Verdict: red

## Fix 1

- F1 fixed. 评审改为按行跟踪围栏与注释，拒绝拼接绿灯和未闭合的标记。
  Proof: 修前 `TestGuardFinalReviewDecisionComments` 对围栏中的注释起始符吞掉末尾红色候选、注释两侧文本拼出绿色结论的反例失败。修后同组测试及 Go 竞态检测通过，合法注释仍可用。
- F2 fixed. 安装器在解析回执时校验 UTF-8、层级及每个对象内解码后的键名。
  Proof: 新增五种歧义输入，旧版 `goal uninstall` 均错误退出 0。修复后五种输入的安装及卸载都被拒，程序、Hook 和回执字节不变。合法同名字段分别属于不同对象的对照通过。
- F3 fixed. 取得工作树锁后核对已记录的目录身份，并复核占用前后任务目录没有被替换。
  Proof: 在同一 macOS 卷上，`test_case_alias_cannot_pin_another_sessions_task` 修前第二次 pin 退出 0，修后拒绝且原记录不变。Go 测试另覆盖五种非终态。

## R2 复核

- F1 reopened · blocker · `plugins/codex/goal-runtime/guard.go:178`。Fix 1 的 Proof 对应 `plugins/codex/goal-runtime/guard_test.go:132`。实际执行确认原围栏、围栏后有注释闭合符、拼接终审三种输入都拒绝收尾，任务和回执不变。另在一份隔离项目中先 pin，再将下列五行写进评审记录。两处行内代码各自展示分隔符，中间有独立的红色候选。运行本树新编的程序和 CLI，finish 仍退出 0，回执为 `phase=finished`。解析器将行内代码的注释起始符当成真实跨行注释，沿用了失效的终审。需补行内代码的反例，并在不能确定注释边界时拒绝收尾。

```markdown
Verdict: green

Evidence: Markdown opening delimiter `<!--`.

Candidate: red

Evidence: closing delimiter `-->`.
```

- F2 verified · `plugins/codex/src/native-command.mjs:65`。Fix 1 的 Proof 对应 `plugins/codex/test/native-command.test.mjs:296`。重跑五类歧义回执，项目安装及卸载均拒绝，Hook、程序和回执逐字节不变。不同对象各用同名字段的合法对照通过。
- F3 verified · `plugins/codex/goal-runtime/guard.go:248`。Fix 1 的 Proof 对应 `plugins/codex/test/goal/test_isolation.py:195` 和 `plugins/codex/goal-runtime/guard_test.go:89`。本机大小写别名指向同一目录，第二个会话的 pin 被拒，原记录不变。重跑五种占用阶段及多任务并发用例均通过。

### Round 2 — 2026-12-24
Diff: git diff --cached 95674eae，暂存树 84ebea1aded55ba686f2256a03b93442b255ea6e
Reviewer: specrune-check
Candidate: red
New: none
Reopened: F1
Verified: F2, F3
Notes: git diff --cached --check、task lint、Goal 的 go vet 和 go test -race -count=1 均通过。Codex Node 测试 140 项，137 通过，3 跳过。隔离测试 20 项全部通过，包含并发归档、保留用户暂存和未暂存修改、进程中断与恢复。额外的行内代码反例复现 F1。

R2 勘误：F1 反例由四行文字和三行空行组成，复现时以围栏中的原文为准。
Verdict: red

## Fix 2

- F1 fixed. 在正文里出现未闭合、被转义或与反引号混用的注释起始符时撤销旧终审。注释闭合符后拼出的绿灯无效。仍支持独占行的多行注释、结论后的普通单行注释及后续独立终审。
  Proof: `plugins/codex/goal-runtime/guard_test.go:153` 的行内示例、双反引号、转义、同一行包含候选、正文后跨行五例在修复前均得到空错误，另测闭合符后拼接结论也曾误通过。修复后上述反例全部被拒，合法注释和新终审通过。
  Proof: `plugins/codex/test/goal/test_isolation.py:280` 使用第二轮复现的原文。修复前的包执行 finish 退出 0 并写入 finished，修复后退出非零，任务、会话、回执和工作树清单与调用前一致。
- 补记 Fix 1 的回归位置。
  Proof: F1 `plugins/codex/goal-runtime/guard_test.go:132`，F2 `plugins/codex/test/native-command.test.mjs:296`，F3 `plugins/codex/test/goal/test_isolation.py:195` 及 `plugins/codex/goal-runtime/guard_test.go:89`。首次修复前后的行为和复审见上。

## R3 复核

- F1 verified · `plugins/codex/goal-runtime/guard.go:167`。复查两次修复的 Proof 和 `plugins/codex/goal-runtime/guard_test.go:153`、`plugins/codex/test/goal/test_isolation.py:280`。以最终预览包内的 macOS arm64 程序和当前 CLI 在隔离项目中依次输入首轮围栏例、第二轮行内示例以及尚未获准的本任务账本，三次 finish 均被拒绝，任务、会话和回执均未改变。补入全新评审与独立终审的合成对照通过。另测新候选即使为绿色，仍需协调者确认。
- F2 verified · `plugins/codex/src/native-command.mjs:65`。重跑 `plugins/codex/test/native-command.test.mjs:296` 起六项回执测试，五种歧义输入均拒绝修改，合法对照通过。
- F3 verified · `plugins/codex/goal-runtime/guard.go:261`。重跑 `plugins/codex/test/goal/test_isolation.py:195`，本机两个大小写别名确实指向同一目录，第二次绑定被拒且状态不变。Go 回归覆盖其余非终态。

### Round 3 — 2026-12-24
Diff: git diff --cached 95674eae，暂存树 dc089e0cd195bab26cb36794ac0321cd0636afad
Reviewer: specrune-check
Candidate: green
New: none
Verified: F1, F2, F3
Notes: 已复核 PRD、检查清单、安装范围和资产归属、独立模块、打包、异常恢复与验收证据。按仓库所定工具链运行 task lint、Goal go vet 和 go test -race -count=1 均通过。所有改动的 mjs 语法检查、两份集成脚本的 Ruff 检查、六项 Node 回执测试、三项定向隔离测试及额外对照通过。未发现新的阻塞项。
Verdict: green
