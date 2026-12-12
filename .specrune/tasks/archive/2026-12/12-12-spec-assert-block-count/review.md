# Review ledger

> 本任务的正文权威在 issue #169（online 模式）；`prd.md` 以 `specrune task doc <task> prd` 读。
> 本文件是本地评审台账，append-only。

## Findings

### F1 · major · .specrune/spec/core/workflow-templates.md:42-44
Evidence: AC「`#workflow-block-counts` 不再出现『自动化守护仍缺』」要求本节自洽，但同一块里
「**判据只能是行首开块行**」与新加的「加行首锚会得到 9」正面冲突——读者无法判断到底该数哪个。
- R1 fixed: 把「判据只能是行首开块行」改成「真值只能靠行首开块行数」，并写明那个 `rg` 必须带
  字符类 `[a-z_-]+`（`*` 不在类里），断言语言只有字面量、写不出字符类，所以改数闭块。
  该句是散文，无运行期行为可破，按读 diff 结算。

### F2 · minor · .specrune/spec/core/workflow-templates.md:84-86
Evidence: 新句写「`[workflow-state:` 在前两个文件里出现 14 / 13 次」，但本节其余各处的顺序是
scaffold.go / 安装副本 / tdd 模板，「前两个文件」指代不明；实测 14 属 scaffold.go、13 属安装副本。
- R1 fixed: 直接点名两个文件，去掉「前两个」这种要靠读者回推顺序的写法。

### F3 · major · .specrune/spec/core/workflow-templates.md:66-71
Evidence: `ff72b317`（上一轮规格体检）删掉那行掉出表外的表格行时，把紧邻的句子截断了：
「…只能手工复跑、」后面直接接空表头行，再跟「块数的自动化守护仍缺」。这句话本身也是本次要
消灭的「只能手工」结论。
- R1 fixed: 整段重写为闭块计数契约 + 三条断言；死句与悬空表格行一并消失。
  Proof: 散文改动，`specs --check` 对断句无感（改前绿、改后也绿），按读 diff 结算。

### F4 · major · .specrune/spec/core/workflow-templates.md:88 · .specrune/spec/core/disk-format.md:142
Evidence: 两处互指成环——disk-format 写「计数与块归属的唯一权威是 workflow-templates#placeholders」，
workflow-templates 写「真实计数与块归属见 disk-format#workflow-placeholders」。读者两头都拿不到数。
这也是 `ff72b317` 引入的。
- R1 fixed: 权威定在 workflow-templates（它持有数字与断言），disk-format 保持转发；
  workflow-templates 一侧改成「权威在本节，disk-format 只是转发」。

### F5 · minor · .specrune/spec/core/workflow-templates.md:43
Evidence: 我新写的句子里把文件名写成 `test.ts`、把「锚」写成「锦」，两处都是我自己的笔误。
- R1 fixed: 改为 `workflowtemplates.go` 与「行首锚」。`test.ts` 若留着，`.ts` 属已知扩展名，
  会被 `path-ref` 当场判悬空。

### F6 · minor · .specrune/spec/core/workflow-templates.md:51 · :98-99
Evidence: 散文仍写着断言已判定的数字（「依次为 10 / 10 / 8」「22 处：8 / 6 / 8」「共 8 处」），
与 AC3（散文数字不再与断言分头维护）和 req:spec-assertion#spec-assertion-authoring 的
「被迁移的散文删除具体数字」直接冲突。这条是我自己在 Round 1 里造成的：加了断言却没删散文数字。
- R2 fixed: 三处数字改为指向断言（`{task}` 行指向 breadcrumb-task-placeholder 的三条，
  `<task>` 行与块数句指向本节的六条）。保留的只有断言判不了的「7 行」与「8 个块各 1 处」的
  归属描述。散文改动，按读 diff 结算。

### F7 · blocker · core/internal/specrune/lifecycle_test.go:1317 · :1343
Evidence: `go test ./internal/specrune` 红，两条 rename-dir 迁移用例报
`rename ...\001\oldroot ...\001\newroot: Access is denied`。**与本次 diff 无关**：
1）在**干净 HEAD 的独立 worktree**（`git worktree add … HEAD`）里同样红；
2）直接 PowerShell 复现：新建 `a\child\f.txt` 后改名 `a`→`b`，在 `%TEMP%`、仓库目录、
桌面全部 `Access to the path … is denied`，而 `C:\Windows\Temp` 下同一操作成功；
3）不含子目录的目录改名全部成功。
即：本机对**含子目录的目录改名**存在文件系统级拦截（EDR / 受控文件夹访问一类），
不是 SpecRune 代码问题。
- R3 deferred: 用户当场同意（对话内裁决，2026-12-12）。
  **影响面不限于测试**：本机真实跑 `specrune update` 的 rename-dir 迁移会同样失败。
  修在机器侧，已另开任务跟进，不在本任务范围。

## Rounds

### Round 3 — 2026-12-12
Diff: working tree vs HEAD（F6 已修后的状态）
Reviewer: inline（主会话自审，无派发工具）

Candidate: green
Verdict: green

New: F7
Verified: F1, F2, F3, F4, F5, F6
Notes:
- 本轮**只写了本台账**，未编辑任何代码 / 规格 / 任务工件，符合「fresh 轮才可绿」。
- F1-F6 逐条读当前 diff 确认：两种计数口径不再互斥；「前两个文件」已点名；断句与悬空表头行
  已消失；两文件互指成环已解开（权威在 workflow-templates）；`test.ts` 与错字已无；
  散文数字已全面改为指向断言。
- 验收逐条：① `specs --check` 绿、`assertionCount` 6 → 12；② 三条块数断言在位且
  「自动化守护仍缺」零命中；③ `<task>` 三条断言在位、散文不再持有同一数字；
  ④ 变异验证有据（Round 1 Notes）；⑤ req:spec-assertion 有「数闭块」裁决段。
- F7 是本轮新发现的环境阻断，已按用户同意 deferred，不进入本任务 green 的判据。

### Round 2 — 2026-12-12
Diff: working tree vs HEAD（F1-F5 已修后的状态）
Reviewer: inline（主会话自审，无派发工具）

Candidate: red
Verdict: red

New: F6
Verified: none
Notes:
- F1-F5 逐条复核：F1/F3/F4 读当前 diff 已成立；F2 已点名两个文件；F5 的 `test.ts` 与错字已消失
  （全文匹配「锦」零命中）。
- 本轮编辑了规格（修 F6），因此本轮不可能绿，需一轮 fresh 复核。

### Round 1 — 2026-12-12
Diff: working tree vs HEAD（`feature/spec-assert-block-count`）
Reviewer: inline（本会话无子代理派发工具，主会话自审）

Candidate: red
Verdict: red

New: F1, F2, F3, F4, F5
Verified: none
Notes:
- 本轮**编辑了规格**（修 F1-F5），按判据本轮不可能绿，需一轮 fresh 复核。
- 交付物本身（六条断言）已跑过变异验证：删掉 `core/internal/specrune/scaffold.go` 里一行
  `[/workflow-state:no_task]` → `specs --check` 退出 1，报
  `断言判假：实得 9，断言 10（非重叠出现次数）`；`git restore` 后复绿、diff 与改前一致。
- `assertionCount`：改前 6 → 改后 12（+6，符合 AC1）。
- `go test ./internal/specrune`（Gate/Agent/Workflow/Assert/Spec 等）与 `./internal/cli`
  （JSON/SpecCheck/Density/Help/Parity）均 ok。
