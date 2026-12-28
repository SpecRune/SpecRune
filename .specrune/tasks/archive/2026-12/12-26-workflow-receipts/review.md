# Review ledger

## Findings

### F1 · blocker · core/internal/specrune/workflow_review.go:31
Evidence: PRD 要求真实结论可追溯至对应尝试。隔离项目中，Pi A 开始评审后 stop，OpenCode B 对同代任务开始评审，随后 A 的迟到回合写入 review.md，明确含 A 的 Operation、Reviewer 及候选和最终绿色结论。A 的迟到 end 被拒，但 B 未写入账本，只上报自己的 end succeeded，workflow.read 即返回属于 B 的绿色 review（seq 5）。workflow_receipts.go:203-206 清理旧基线后，workflow_review.go:31-92 只检查新增正文与回合格式，无法区分实际写入者。
- R1 open: 让新增回合与具体尝试存在可核验的唯一关联，归属不明时保留普通工具终态且不产生评审结论。增加停止后旧回合迟到、跨会话交错与真实复审通过的正反例，更新消费者和宿主约定。

### F2 · blocker · core/internal/specrune/workflow_store.go:232
Evidence: PRD 要求同项目多会话不串线。在本机大小写不敏感的临时卷只创建 pi_reviewA.json 指针，使用另一个显式键 pi_reviewa 发送 active，实际写出了新 session、原 A 的 taskRef 和同一个 generation。workflowBinding 直接使用文件系统解析的名称，workflow_receipts.go:201 则按请求键原始大小写生成身份。
- R1 open: 在名称存在别名的文件系统核实会话指针与传入身份完全匹配，无法确认时不得借用另一键的任务。用大小写变体以及正常独立会话验证，并保持原会话指针兼容。

### F3 · major · core/internal/specrune/workflow_store.go:100
Evidence: 设计要求损坏记录退回未知，失败不能被消费为成功。在隔离窗口中只将同一评审的 seq 4 end.outcome 从 succeeded 改成 failed，真实 workflow.read 仍同时交付 seq 4 failed 与 seq 5 同一 operation 的绿色 review。workflow_receipts.go:88-130 仅检查每条事件自身，未校验可见的关联事实。
- R1 open: 校验同一窗口内可核对的请求、终态和评审之间的矛盾，发现冲突则只读降级，保留源文件。覆盖失败后仍绿、关联错配及合法的保留窗口前缀裁剪。

### F4 · major · docs/workflow-receipts/read.mjs:40
Evidence: PRD 要求重复及乱序时可确定恢复且增量与快照一致。使用随附 v1.json 得到 current = mergeWindow(snapshot, delta) 后，mergeWindow(current, snapshot) 在同一 epoch 从 seq 22 的 archive 倒退到 seq 5 的 guide。另一复现为复制 current 并设 reset=true，仅改同序号的一条红色 review 为绿色，mergeWindow 也接受了冲突结论。reset 分支绕过了已有游标与重叠内容的核对。
- R1 open: 区分真正换代、正常缺口重置与同代倒序或冲突的响应。旧响应不能覆盖较新状态，同代同序号内容冲突应明确降级。补充重放、重置、裁剪与换代的消费示例验证。

## Rounds

### Round 1 — 2026-12-26
Diff: git diff --cached HEAD (9198029a)
Reviewer: specrune-check
Candidate: red
New: F1, F2, F3, F4
Verified: none
Checks: git diff --cached --check、task lint 和两个 Go 包聚焦测试通过。用隔离下游临时项目、真实 hook-serve 帧和 Node 只读消费夹具复现上述问题。主会话并行全量预检另计。
Operation: a0aae49f2780d7180e44c9ebfe95db93
Verdict: red

## 第一次修复记录

### F1 · 评审结论归属

- Fix1 fixed: 新回合须有唯一且匹配的 `Operation` 行。拒绝窗口中同代任务跨会话复用评审号，历史账本中同号的回合也不能再次认领。迟到或归属不明时只保留实际工具终态。覆盖停止后的跨会话交错及使用新操作号的正常复审。
  Proof: red first — 修复点 `core/internal/specrune/workflow_review.go:72`、`core/internal/specrune/workflow_receipts.go:256`。修复前 `TestWorkflowReceiptDelayedReview` 在 `core/internal/specrune/workflow_integrity_test.go:34` 报 `late Pi verdict assigned to OpenCode`，修复后通过。

### F2 · 会话文件名

- Fix1 fixed: 对已经打开的会话指针，再按目录项逐字节核对文件名。无法核实时拒绝记录，保留独立的正常会话和原有指针格式。
  Proof: red first — 修复点 `core/internal/specrune/workflow_store.go:264`。修复前 `TestWorkflowReceiptSessionCase` 在大小写不敏感卷上于 `core/internal/specrune/workflow_integrity_test.go:57` 报 `case alias borrowed another session's task`，修复后通过。

### F3 · 窗口内的因果关系

- Fix1 fixed: 结果和评审用核心生成的 `beginSeq` 指向请求。校验可见链中的作用域、尝试、终态、有效期及改绑记录。只允许成功终态紧接同一次操作的账本结论。保留裁剪后的合法后缀，遇到冲突拒绝读写并保留原文件。
  Proof: red first — 修复点 `core/internal/specrune/workflow_integrity.go:63`、`core/internal/specrune/workflow_integrity.go:43`。修复前 `TestWorkflowReceiptVisibleChain/failed_end` 在 `core/internal/specrune/workflow_integrity_test.go:124` 报 `contradictory review chain was accepted`。补测改绑后旧结果时，`TestWorkflowReceiptVisibleChain` 在该文件第 154 行报 `stale result accepted after binding change, cut = 0`，两项修复后均通过。

### F4 · 重放与重置

- Fix1 fixed: 同代响应即使带重置标志也要检查序号、窗口起点及重叠事件内容。对象键顺序不影响比较。覆盖重复响应、旧前缀、同序号红绿冲突、合法裁剪、跨缺口重置及换代。
  Proof: red first — 修复点 `docs/workflow-receipts/read.mjs:43`、`docs/workflow-receipts/read.mjs:55`。修复前 `TestWorkflowReceiptConsumer` 在 `core/internal/cli/testdata/e2e/workflow_receipts.mjs:26` 报 `Missing expected exception: same epoch reset rolled back a newer window`，修复后通过。

## 第二轮复核与新增发现

### F1 · 评审结论归属

- R2 verified: 已核对 Fix1 的失败断言与 `workflow_review.go:63-76`、`workflow_receipts.go:256-257`。停止后旧回合迟到、缺失或重复 Operation 和有效重试的回归均通过。同一物理任务被拆成两代的问题另见 F6。

### F2 · blocker · core/internal/specrune/workflow_store.go:264

- R2 reopened: 已核对单次写入的 Fix1 Proof，原用例通过。真实大小写不敏感卷上两次写入仍串线。设 `SPECRUNE_CONTEXT_ID=pi_caseA` 执行 `task start test-host`，再以 `pi_casea` 执行 `task start other-host`，两次均成功。`active.go:834` 的原子替换留下首个文件名 `pi_caseA.json` 与第二个绑定。此后以首个键投递 begin 和 end succeeded，读回同一 session 的 seq 1 bind 为 test-host，seq 2 与 3 的操作和成功结果却都落在 other-host。只核对目录项无法证明最后写入的会话身份。需保证两次写入后也不会把 B 的任务给 A，无法证明时按未知处理，覆盖有无大小写别名的卷并保持既有指针兼容。

### F3 · 窗口内的因果关系

- R2 verified: 已核对 Fix1 的失败断言与 `workflow_integrity.go:37-67`。`TestWorkflowReceiptVisibleChain` 通过，失败终态、旧绑定、关联冲突被拒绝，合法裁剪后缀仍可取回。

### F4 · 重放与重置

- R2 verified: 已核对 Fix1 的失败断言与 `docs/workflow-receipts/read.mjs:42-56`。`TestWorkflowReceiptConsumer` 通过，同代重置水位倒退、重叠冲突与已裁剪记录重现均被拒绝，换代和缺口恢复通过。

### F5 · major · core/internal/specrune/workflow_store.go:261-278

Evidence: 会话和任务的权威读者按原始键取值，观察路径的结构体反序列化却接受大小写别名。隔离指针按顺序写入 `current_task` 指向 test-host 和 `CURRENT_TASK` 指向 other-host，真实 `task current --json` 仍指向前者，workflow.read 却把该会话的 begin 与 end succeeded 交给后者。只保留大写键时，前者退出 1、source 为 none，回执仍能绑定 other-host。另在 `task.json` 的 `status: canceled` 后追加 `STATUS: in_progress`，回执继续携带已取消的任务。
- R2 open: 按既有磁盘键语义确认真实绑定及状态。冲突时不能借非权威字段把事实归给其他任务或恢复已取消的任务。补充正常未知字段、大小写别名、无权威字段的正反例。

### F6 · blocker · core/internal/specrune/workflow_store.go:287-292

Evidence: macOS 隔离项目内分别以 pi_one 和 opencode_two 执行 `task start test-host` 与 `task start .specrune/tasks/12-26-TEST-host`。两条路径的 samefile 结果为真，但原始 ref 参与哈希使窗口出现两个 generation。两会话使用不同操作号时，两个 review begin 均获准，共用同一本账本。另一次重放使用相同操作号，两次 begin 也均获准，仅追加一个匹配的绿色 Round 1 后分别上报 end succeeded，seq 6 与 8 均返回 green。归档 test-host 只关闭其中一代。违反同代任务仅一个可核验评审及 PRD 对尝试归属的要求。
- R2 open: 在绑定和关闭路径一致地识别真实任务目录及引用，无法辨认别名时保守降级。补测同目录别名的并发、重复操作号和归档，大小写敏感卷上不同物理目录仍应独立。

### Round 2 — 2026-12-26
Diff: git diff --cached HEAD (9198029a), 27 files
Reviewer: specrune-check
Operation: c8c3c44ba316296b233349c4c7c93803
Candidate: red
New: F5, F6
Reopened: F2
Verified: F1, F3, F4
Checks: git diff --cached --check、task lint、两个 Go 包的 Workflow / Receipt / WriteFileAtomic / HookServe 聚焦用例通过，共 74 个顶层测试，无跳过。使用本轮源码构建真实 CLI，在临时 HOME 和独立下游仓库执行 task 命令及 hook-serve 帧，复现 F2、F5、F6。
Verdict: red

## 第二次修复记录

### F2 · 大小写别名下的再次绑定

- Fix2 fixed: 显式绑定时将精确会话键摘要与原指针原子写入。回执按摘要核对最后写入者。旧指针按真实目录项的精确拼写兼容读取，兼容 DSH 存量键。重命名不以枚举到的文件名重签原身份。
  Proof: red first — 修复点 `core/internal/specrune/active.go:834`、`core/internal/specrune/workflow_binding.go:87`。修复前 `TestWorkflowReceiptWriterCase` 在 `core/internal/specrune/workflow_binding_test.go:31` 报 `first session borrowed the second writer's binding`。修复后两次绑定、工具结束和重命名均通过。

### F5 · 精确的 JSON 键

- Fix2 fixed: 依照既有会话和任务读者用 map 取准确的 `current_task`、`status`。不接受大写扩展字段替代权威值，缺失和取消状态不能恢复任务归属。
  Proof: red first — 修复点 `core/internal/specrune/workflow_binding.go:90`、`core/internal/specrune/workflow_binding.go:109`。修复前 `TestWorkflowReceiptExactKeys/wrong_task` 在 `core/internal/specrune/workflow_binding_test.go:91` 报 `receipt task ".specrune/tasks/02-03-other" differs from task current ".specrune/tasks/02-03-test"`，同测试的 `canceled` 在第 82 行报 `accepted an unverifiable or canceled binding`。修复后全部子项通过。

### F6 · 真实目录与任务代次

- Fix2 fixed: 按任务目录物理身份与真实目录项核对引用。同目录的大小写别名共用代次和评审约束。取消以同样规则解析，归档前取原标识、移动成功后关代。任务改名保留原目录身份并更换运行标识，重建后只接受重新绑定的匹配摘要。旧指针无摘要时保持兼容。
  Proof: red first — 修复点 `core/internal/specrune/workflow_binding.go:33`、`core/internal/specrune/workflow_binding.go:101`、`core/internal/specrune/store.go:1113`、`core/internal/specrune/active.go:961`。修复前 `TestWorkflowReceiptPhysicalTask` 的同号和异号两项都在 `core/internal/specrune/workflow_binding_test.go:121` 报 `one physical ledger accepted two concurrent reviews`。补测 `TestWorkflowReceiptStalePointerAfterRename` 在第 212 行报 `rename reassigned a stale pointer to the recreated task`。修复后上述测试及改名、别名取消测试通过。

## 第三轮复核与新增发现

### F2 · 大小写别名下的再次绑定

- R3 verified: 核对 Fix2 的失败断言与原日志。显式绑定同步写入精确会话键摘要，观察时核对最后写入者，旧指针查真实目录项。两次写入后首键不能借用后者的任务，改名不会重签错误身份。`TestWorkflowReceiptWriterCase`、`TestWorkflowReceiptSessionCase`、`TestWorkflowReceiptLegacyDSH` 均通过。工作树根路径的别名问题另记 F7。

### F5 · 精确的 JSON 键

- R3 verified: 核对 Fix2 的失败断言与原日志。`workflow_binding.go:90-109` 对照原有读者，分别用准确的 `current_task` 和 `status` 查表。`TestWorkflowReceiptExactKeys` 的八个子用例均通过，旧指针未知字段保留兼容，错拼字段不能改变实际归属或恢复取消状态。

### F6 · 真实目录与任务代次

- R3 verified: 核对 Fix2 的失败断言与补测改名的原日志。`workflow_binding.go:33-63` 复核目录项与物理身份，归档前保存原标识，移动成功才关代。`TestWorkflowReceiptPhysicalTask` 两种操作号、`TestWorkflowReceiptRenamedTask` 和 `TestWorkflowReceiptStalePointerAfterRename` 通过，覆盖目录别名、并发认领、取消、重建与旧指针改名。

### F7 · blocker · core/internal/specrune/workflow_store.go:35

Evidence: PRD 要求跨工作树隔离，协议要求只允许读写实际 cwd 所属的项目。`core/internal/cli/workflow_receipts.go:27-31` 用 `os.SameFile` 确认传入项目后，`workflowRoot` 又执行 `NormalizeRepoRoot`。在 macOS / Windows 上，`core/internal/specrune/paths.go:157-166` 逐段选择第一个 `EqualFold` 匹配的目录，未确认它是原物理目录。已核对主会话的隔离 APFSX 复现程序和真实 CLI 实测日志。分别为同层 `case` 与 `CASE` 创建独立项目，验证二者 `samefile` 为假。在各自 cwd 以自身为 repoRoot 上报 Pi 与 OpenCode 活动。两个 `workflow.read` 返回相同的 worktree ID 且均含两条活动，只有 `CASE` 存在窗口。把仅大小写不同的一层放在祖先目录也会触发多个回执测试失败。
- R3 open: 路径大小写纠正必须保留原目录的物理身份。优先实际精确项，别名需核实指向同一目录，不能确认时拒绝观察。工作树和仓库标识也要区分物理不同的大小写相近目录。在支持大小写敏感和不敏感的文件系统分别验证同层工作树、祖先目录差异和同目录别名，断言真实写入位置、活动归属及快照隔离。

### Round 3 — 2026-12-26
Diff: git diff --cached HEAD (9198029a), 29 files
Reviewer: specrune-check
Operation: a5f68ea9f80ad9b9ad0e5f8e54ed004d
Candidate: red
New: F7
Verified: F2, F5, F6
Checks: git diff --cached --check、task lint、两个 Go 包的 go vet 和 90 个聚焦顶层测试通过，连同子用例共 150 项，无跳过。另核对相同物理目录的别名路径及两个 APFSX 独立目录的真实 CLI 证据，后者未能隔离。
Verdict: red

## 复审预算

2026-12-26，本任务获准追加两轮本地复审。先核实修复，再接入 Pi 和 OpenCode。

## 第三次修复记录

### F7 · 大小写敏感卷上的项目隔离

- Fix3 fixed: 逐段归一优先保留精确目录项，只有物理身份相同才接受其他拼写。回执核对归一前后的实际目录，按物理目录身份生成仓库和工作树标识。缺失或无法确认的项目不建运行目录。关联工作树共享主检出的仓库标识，各自保留独立窗口。
  Proof: red first — 修复点 `core/internal/specrune/paths.go:165`、`core/internal/specrune/paths.go:175`、`core/internal/specrune/workflow_store.go:40` 和 `core/internal/specrune/workflow_store.go:43`。修复前在临时大小写敏感 APFS 卷运行 `TestWorkflowReceiptRootCase/siblings` 和 `TestWorkflowReceiptRootCase/ancestor`，两项均在 `core/internal/specrune/workflow_root_test.go:31` 报 `receipt not written in the requested physical worktree`。`TestWorkflowReceiptUnknownRoot` 在第 71 行报 `missing segment redirected to a different physical directory`。修复后两种卷均通过，敏感卷上 22 个回执顶层测试无跳过，真实 CLI 的同层、祖先、独立及关联工作树四种组合均已隔离。

## 第四轮复核与新增发现

### F7 · 大小写敏感卷上的项目隔离

- R4 verified: 核对 Fix3 的 Proof 与原始失败日志，确认同层和祖先目录两例在 `workflow_root_test.go:31` 写错物理位置，缺失目录在第 71 行被重定向。`paths.go:165-175` 优先精确项并核实别名指向，`workflow_store.go:33-66,99-108` 核实归一前后与主检出的物理身份。本轮本地重跑项目根回归通过。核对 APFSX 修复前后的真实 CLI 记录，独立目录的两个读取结果已从相同标识及混合活动变为不同标识和各自的宿主，祖先目录差异、关联工作树和未知目录也符合隔离要求。

### F8 · blocker · core/internal/cli/workflow_receipts.go:18-20

Evidence: PRD 要求身份有歧义时不伪造归属，撤权或未知不得消费为成功，损坏或未知版本不得覆盖。`core/internal/cli/hookserve.go:51-52` 的帧、上述参数与 `core/internal/specrune/workflow_store.go:118-120` 的磁盘对象都按结构体解码，未拒绝大小写别名或重复键。`DisallowUnknownFields` 仍允许后一个值替换前一个。独立真实 CLI 实测，同一帧 `contextKey=pi_test001` 与 `CONTEXTKEY=opencode_test002` 被确认为后者的 job-b 活动。外层 `params` 与 `PARAMS` 也会切换归属。重复同名 `outcome` 将 unknown 改成 succeeded。已有匹配新增账本时，`outcome=revoked` 加 `OUTCOME=succeeded` 得到成功终态与绿色评审。磁盘事件相同歧义被读为成功，窗口 `schema=2` 加 `SCHEMA=1` 被读为版本 1，下次活动将原窗口覆写为 1。另核对隔离脚本对转义后重名键及外层 id、method 重复的复现。
- R4 open: 对工作流方法核实帧、参数以及落盘窗口和嵌套记录中字段的精确拼写和唯一性，拒绝歧义且不更改原始窗口，保留原有方法与正常新帧的兼容性。补充真实原始 JSON 帧、未知版本保护和撤权不产生成功结论的回归。

### F9 · major · core/internal/specrune/workflow_receipts.go:230-234

Evidence: PRD 要求正确关联运行、重试与撤权，`docs/workflow-receipts/README.md:38` 明确撤权后再活动使用新 run。独立真实 CLI 实测，同一会话未绑定时 begin A，执行 task start，active，发起评审 B，A 的 end 返回 revoked，随后 active 并发起同一步骤的新评审 C。两次 active 沿用同一 run，C 的 attempt 为 2。B 的迟到成功会被拒绝。已绑定时开始的普通操作撤权后确实换 run。这里 runFor 在判断撤权之前跳过了无任务的 end，而 `workflow_receipts.go:205-208,290-292` 仍把撤权作为当前会话的中止边界。
- R4 open: 同会话的撤权先切断原 run，再处理未绑定操作的普通终态。保留 A 的原始无绑定归属，验证后续活动获得新 run、重试重新计数、旧尝试无法闭合，普通未绑定操作成功时不打断新的绑定。

### Round 4 — 2026-12-26
Diff: git diff --cached HEAD (9198029a), 30 files
Reviewer: specrune-check
Operation: 25c1491cd91d6d3a4e81db3570491a04
Candidate: red
New: F8, F9
Verified: F7
Checks: git diff --cached --check、specrune specs --check、task lint、两个 Go 包的 go vet 与 170 个聚焦顶层测试通过，含子用例共 257 项，无跳过。独立构建真实 CLI，隔离下游双会话重放确认 9.9 不记进度，2.2 产生指南访问，两次匹配的评审依次记录红绿，重复终态幂等，快照加增量与完整窗口一致。同一二进制复现 F8、F9。
Verdict: red

## 第四次修复记录

### F8 · 回执帧、参数和磁盘窗口中的歧义字段

- Fix4 fixed: 对 `workflow.record`、`workflow.read` 的原始帧和参数使用 Go 标准库 JSON v2 严格解码。磁盘窗口、嵌套事件和评审基线使用同样的规则。拒绝重复键、转义后重名、大小写别名和未知字段，保留旧方法的解码行为。
  Proof: red first — 修复点 `core/internal/cli/hookserve.go:68`、`core/internal/cli/workflow_receipts.go:16`、`core/internal/cli/workflow_receipts.go:27` 和 `core/internal/specrune/workflow_store.go:116`。用修复前源码重放，`TestWorkflowReceiptStrictFrames` 在 `core/internal/cli/workflow_receipts_test.go:224` 报 `ambiguous frame accepted: revoked` 等 17 项，在 `core/internal/cli/workflow_receipts_test.go:233` 报 `invalid frames changed the receipt window`。`TestWorkflowReceiptStrictWindow/future_case` 等 9 项在 `core/internal/specrune/workflow_integrity_test.go:197` 和 `core/internal/specrune/workflow_integrity_test.go:200` 分别报 `ambiguous window was accepted` 和 `damaged window was not preserved`。修复后全部通过，异常输入不改变原窗口，旧方法和后续合法评审通过。

### F9 · 绑定前发起的动作撤权后切断当前运行

- Fix4 fixed: 回查同一会话时先判断停止和撤权，再跳过无任务的普通终态。保留原请求的无绑定归属，拒绝撤权前评审的迟到成功，后续活动获得新运行编号，重试从 1 开始。
  Proof: red first — 修复点 `core/internal/specrune/workflow_receipts.go:234` 和 `core/internal/specrune/workflow_receipts.go:237`。修复前 `TestWorkflowReceiptUnboundEnd/revoked` 在 `core/internal/specrune/workflow_integrity_test.go:227` 报 `only revocation in the same session must start a new run`，在 `core/internal/specrune/workflow_integrity_test.go:242` 报 `next review attempt = 2, want 1 in current run`。修复后五种终态全部通过，另一会话的撤权和本会话的普通终态均不打断当前绑定。

## 第五轮复核与新增发现

### F8 · 回执帧、参数和磁盘窗口中的歧义字段

- R5 verified: 已核对 Fix4 的 Proof 和原始失败日志。修复前 17 个歧义帧在 `workflow_receipts_test.go:224` 被接受，9 个歧义窗口在 `workflow_integrity_test.go:197,200` 被接受并改写。现有 `hookserve.go:68`、`cli/workflow_receipts.go:16,27` 与 `workflow_store.go:116` 对原始帧、参数、窗口及嵌套记录严格解码。本轮重跑两组回归及隔离 CLI 原始帧重放均通过。重复字段、转义重名、大小写别名与未知字段不能更改窗口、冒领活动或把撤权写成成功。旧接口和后续合法评审仍可用。

### F9 · 绑定前发起的动作撤权后切断当前运行

- R5 verified: 已核对 Fix4 的 Proof 和修复前 `workflow_integrity_test.go:227,242` 的两条失败断言。`workflow_receipts.go:234-237` 在跳过无绑定终态前检查停止与撤权。本轮五种终态的回归和隔离 CLI 撤权重放均通过。撤权后活动换运行、重试计数从 1 开始、旧评审不能闭合。普通终态不会打断仍存在的绑定。后来再次解绑的情形另见 F10。

### F10 · major · core/internal/specrune/workflow_receipts.go:237-243

Evidence: PRD 要求运行与重试正确关联、重复和乱序有确定处理，`docs/workflow-receipts/README.md:40` 约定切换任务后使用新运行。隔离下游项目中以当前源码构建 CLI。Pi 未绑定时发起工具 A，接着绑定任务，OpenCode 将该任务取消。Pi 随后上报 active、begin B、begin C，三项同属新运行，尝试为 1 和 2，重放 C 幂等。此时收到 A 的迟到 succeeded，下一次 active 却回到 A 的旧运行，再重放 C 返回帧内错误，新工具 D 得到旧运行的 attempt 2。收到 B 的 failed 再 active 又回到新运行。三个 active 分别在 seq 4、8、11，期间没有再次切换、停止或撤权。把取消替换为归档也得到相同结果。`runFor` 仅在当前仍有任务时跳过无绑定 end，而 `workflow_integrity.go:69-70` 不将无绑定 end 视为当前运行更新。
- R5 open: 无绑定操作的普通迟到终态应保持原尝试归属，不能在解绑后重新选中旧运行。覆盖取消和归档后收到早期结果、同一 begin 重放及下一次尝试计数，保留 F9 的停止和撤权行为。

### Round 5 — 2026-12-26
Diff: git diff --cached HEAD (9198029a), 30 files
Reviewer: specrune-check
Operation: 3bcc86ed3924832c13e8b90a3fe4dc99
Candidate: red
New: F10
Verified: F8, F9
Checks: git diff --cached --check、specrune specs --check、task lint、两个 Go 包的 go vet 与 177 个聚焦顶层测试通过，含子用例共 295 项，无跳过。独立构建真实 CLI，隔离 HOME 和下游项目重放先前边界脚本通过，另以两种跨会话解绑路径复现 F10。
Verdict: red

## 追加复审授权

2026-12-26，workflow-receipts 获准追加第六、第七轮本地复审。协调会话另以真实 CLI 在十个隔离样例中复核，取消及归档后各有四种普通结果会触发 F10，两组撤权对照符合预期。

## 第五次修复记录

### F10 · 解绑后迟到的普通结果与当前运行

- Fix5 fixed: 回查当前运行时，先处理同一会话的停止和撤权，再跳过无任务的普通终态，与读取侧一致。任务取消或归档后，迟到的结果仍指向原请求。当前运行的重复请求保持幂等，下一次尝试按原顺序计数。
  Proof: red first — 修复点 `core/internal/specrune/workflow_receipts.go:237`。修复前 `TestWorkflowReceiptUnboundEndAfterClose` 在取消和归档后的八组普通结果中均触发 `core/internal/specrune/workflow_integrity_test.go:284` 的 `late result selected the wrong run after unbinding`、第 287 行的 `unexpected begin replay` 和第 297 行的 `next tool attempt = 2, want 3 in current run`。修复后八组和两组撤权对照均通过。修复前后 `task lint` 均通过，修复后回执聚焦测试及竞态检查各通过 25 个顶层测试，含子用例共 89 项，无跳过。

## 第六轮复核与新增发现

### F10 · 解绑后迟到的普通结果与当前运行

- R6 verified: 已核对 Fix5 的 Proof、修复前 Go 与 CLI 失败日志。八组普通结果都曾在 `workflow_integrity_test.go:284,287,297` 触发运行切换、重复请求被拒及下一次尝试降至 2。`workflow_receipts.go:234-238` 在处理停止和撤权后跳过所有无任务普通终态，与 `workflow_integrity.go:69-70` 一致。本轮重跑 `TestWorkflowReceiptUnboundEndAfterClose` 十组及 `TestWorkflowReceiptUnboundEnd` 五组全部通过。核对隔离 CLI 记录，普通结果保留原始归属，当前请求重放幂等，下一次尝试为 3。撤权对照换运行并从 1 重新计数。

### F11 · blocker · core/internal/specrune/workflow_receipts.go:225-245

Evidence: PRD 要求真实结论可追溯到对应尝试，并发写入或可选记录不可用时可确定地恢复或降级。`docs/workflow-receipts/README.md:38-40` 规定切换任务后获得新运行。用当前源码构建真实 CLI，在隔离项目内由 Pi 绑定 A 并发起评审。仅在 OpenCode 执行 `task set-status A canceled` 期间持有 `workflow-v1.json.lock` 的内核排他锁。命令成功，task.json 已取消，指针已解除。释放锁后 Pi 执行 `task start A`，明确报告从 canceled 捡回，窗口却仍沿用原 run。此时追加关联旧操作号的迟到回合并上报旧 end succeeded，seq 5 得到绿色评审。把取消改成同一 Pi 会话切到 B 再返回 A，结果相同。两条路径分别对照四种时序，仅离开时持锁和往返都持锁均产生旧绿色结论，下一次新评审为旧 run 的 attempt 2。无锁和仅返回时持锁均拒绝旧结果，下一次评审为新 run 的 attempt 1。`active.go:831-843` 的两项摘要回到 A 时与原值相同，`store.go:735-736` 在已知捡回时仍写普通绑定。`runFor` 仅查可能遗漏中间转换的窗口，`workflow_receipts.go:306-317` 继而允许旧尝试闭合。
- R6 open: 让任务实际切换、取消后捡回在中间观察事件缺失时仍能与旧绑定区分。无法确认连续性时拒绝旧操作闭合及账本认领，保持原任务命令的退出语义。补测上述两种路径的持锁与正常对照，兼顾同一绑定的正常重放和无绑定操作迟到结果。

### Round 6 — 2026-12-26
Diff: git diff --cached HEAD (9198029a), 30 files
Reviewer: specrune-check
Operation: 6a70adb10a1409212ac314a6f3fe89ac
Candidate: red
New: F11
Verified: F10
Checks: git diff --cached --check、task lint、specrune specs --check、两个 Go 包的 go vet 通过。specrune、cli、ipc 的 256 个聚焦顶层测试通过，含子用例共 471 项，无跳过。核对 APFSX、跨进程、裁剪重放和多种完成顺序的记录。独立构建真实 CLI，在临时 HOME 和独立下游仓库复现 F11。
Verdict: red

## 第六次修复记录

### F11 · 中间记录缺失时的绑定连续性

- Fix6 fixed: 会话指针原子保存 `workflow_binding_id`。连续启动同一有效绑定沿用标识，切换任务、取消后捡回及改名换新。私有 `bindings` 表按运行核对并随窗口裁剪。缺少依据时拒绝旧任务结果，迟到的无任务结果只补齐原请求。按物理目录核实大小写别名，避免误动独立目录。DSH 旧键只读回退仍能提供活动和指南事实，显式启动写入新键后恢复任务操作配对。
  Proof: red first — 修复点 `core/internal/specrune/active.go:839`、`core/internal/specrune/workflow_binding.go:88`、`core/internal/specrune/workflow_receipts.go:247` 和 `core/internal/specrune/workflow_store.go:178`。修复前 `TestWorkflowReceiptBindingContinuity` 的切换、取消和改名在离开持锁与往返持锁的六组中均于 `core/internal/specrune/workflow_continuity_test.go:85` 接受旧结果，第 89 行发现窗口被改写，第 101 行报 `same run=true, attempt=2`。同文件第 185、218 行分别复现残留取消指针及缺少映射的旧窗口接受旧结果。修复后 16 组时序、旧数据兼容、终态及请求重放均通过。
  Proof: red first — 别名修复点 `core/internal/specrune/active.go:909`、`core/internal/specrune/active.go:971` 和 `core/internal/specrune/workflow_binding.go:90`。修复前 `TestWorkflowReceiptBindingAlias` 在 `core/internal/specrune/workflow_continuity_test.go:147` 漏改指针，第 161 行接受旧结果。补测 `TestWorkflowReceiptLegacyAliasRename` 在第 309 行报 `old end=<nil>`，`TestWorkflowReceiptBindingRootAlias` 在第 323 行丢失同一项目符号链接下的连续运行。
  Proof: red first — DSH 修复点 `core/internal/specrune/workflow_binding.go:146`、`core/internal/specrune/workflow_receipts.go:194`、`core/internal/specrune/workflow_receipts.go:228` 和 `core/internal/specrune/active.go:973`。修复前 `TestWorkflowReceiptLegacyDSHRoundTrip` 在 `core/internal/specrune/workflow_continuity_test.go:376` 报 `legacy DSH fallback allowed old end, verdict=green`，`TestWorkflowReceiptLegacyDSHAlias` 在第 400 行发现歧义改名改写旧键。修复前后 `task lint` 均通过。修复后回执聚焦与竞态检查各通过 34 个顶层测试，含子用例共 117 项，无跳过。

## 第七轮复核与新增发现

### F11 · 中间记录缺失时的绑定连续性

- R7 verified: 已核对 Fix6 的三组 Proof 和原始失败日志。`workflow_continuity_test.go:85,89,101,185,218` 曾接受旧结果或沿用旧运行，`active.go:839`、`workflow_binding.go:88-97`、`workflow_receipts.go:247-259` 与 `workflow_store.go:178-182` 现在共同核实并裁剪绑定。重跑切换、取消、改名和连续启动的 16 组时序及旧窗口、残留指针、重复终态均通过。核对隔离 CLI 的 96 组组合，修复前 60 组通过，修复后全部通过。
- R7 verified: 核对 `workflow_continuity_test.go:147,161,309,323` 的别名回归。原目录改名往返后无法再用旧请求补记成功，同一项目通过符号链接重复启动仍沿用运行。核对第 376、400 行的旧 DSH 回退回归，旧键不承接绑定内的操作结果，活动和指南仍可读，现代键恢复配对。另一任务占用原名后发起新操作的归属另见 F12。

### F12 · blocker · core/internal/specrune/active.go:909,963-978

Evidence: PRD 要求多会话与归档后复用任务名均不串线。大小写不敏感卷上，先用基线 CLI 为 Pi 创建绑定 test-host 的旧指针。后续全部使用本轮构建。Pi 上报活动，OpenCode 绑定 second，以 `.specrune/tasks/12-26-Test-host` 归档 test-host，再执行 `task rename second test-host`。Pi 从未重新绑定，`task current --json` 却返回标题 second。真实 `workflow.read` 的 seq 3 已归档原代，seq 5 的 Pi 活动、6 的新评审请求、7 的成功终态、8 的绿色结论却都归给 seq 2 的 OpenCode 任务代次。改为先把 test-host 移到另一个名字再让 second 占用原名，同样产生跨任务的绿色结论。将大小写别名放在初始绑定端也能复现。独立重放 12 组，4 组旧指针串线，精确拼写对照正确。另核对协调会话持锁和正常写入共 24 组，其中 8 组旧指针串线，4 组新指针归档后残留但目录摘要挡住了误写。

`store.go:1122-1131` 在移动后清理指针，`workflow_binding.go:20-29` 此时已无法对原路径核实同一目录。改名路径中，无目录摘要的别名旧指针仅更换绑定号，仍指向原路径。`workflow_binding.go:132-135` 允许没有目录摘要的旧指针按复用后的路径认领另一任务。
- R7 open: 在移动前核实各会话指针与待移动目录的物理对应关系，移动成功后清理归档指针或将改名指针指向原任务的新位置。无法确认时阻止旧指针认领后来占用原名的任务。覆盖新旧指针、两端别名、持锁和正常写入、原名复用后的新操作及评审，保留大小写敏感卷上独立目录的绑定和移动失败时的原指针。

### Round 7 — 2026-12-26
Diff: git diff --cached HEAD (9198029a), 31 files
Reviewer: specrune-check
Operation: 1fb8f56bde8fe493ade029abd7801340
Candidate: red
New: F12
Verified: F11
Checks: git diff --cached --check、task lint、specrune specs --check 和 specrune、cli、ipc 三个 Go 包的 go vet 通过。聚焦测试通过 258 个顶层用例，含子用例共 422 项，无跳过。核对 APFSX、跨进程、真实 CLI 与 npm 入口的 31 个窗口及 814 个增量分界记录。独立构建 CLI，在隔离 HOME 和下游仓库复现 F12。
Verdict: red

## 第八、第九轮授权

2026-12-26，workflow-receipts 获准追加第八、第九轮本地复审。

## 第七次修复记录

### F12 · 目录移动与原名复用

- Fix7 fixed: 归档和改名在移动前按物理目录核对新旧会话指针，移动成功后只处理文件身份、修改时间和内容仍相符的版本。归档清除指针，改名保留原归属并更换绑定号，DSH 旧键不额外生成会话。显式绑定与目录移动共用独立会话锁，释放后才写回执。锁不可用时仍检查指针版本。仅真实跨设备错误允许复制后删除。
  Proof: red first — 修复点 `core/internal/specrune/session_move.go:77`、`core/internal/specrune/store.go:1124`、`core/internal/specrune/rename.go:369`。修前 `TestWorkflowReceiptMoveNameReuse` 的 24 组中有 12 组失败，`core/internal/specrune/workflow_move_test.go:85` 报 `archived pointer survived the move`，第 92 行发现原名复用后任务错位，第 113 行有 8 组报 `wrong task after name reuse` 且结论为绿。修后普通及回执持锁两种时序全部通过。
  Proof: red first — 修复点 `core/internal/specrune/session_move.go:49`、`core/internal/specrune/session_move.go:136` 和 `core/internal/specrune/store.go:1569`。修前 `TestWorkflowReceiptMoveAPIs` 在 `core/internal/specrune/workflow_move_test.go:199` 报 `late repoint captured a new task`，`TestWorkflowReceiptMoveLegacyDSH` 在第 169 行发现多出的旧文件名绑定，`TestMoveDirRefusesConflict` 在第 148、151 行发现冲突后复制并改写任务。修后均通过。
  Proof: mutation — 用临时 Go overlay 将 `core/internal/specrune/session_move.go:121` 的指针版本比较缩为只比路径，并去掉 `core/internal/specrune/active.go:846` 等锁后的物理身份比较。`TestWorkflowReceiptMoveRecheck` 在 `core/internal/specrune/workflow_move_test.go:238` 报 `wrong set of applied pointers: 3`，`TestWorkflowReceiptMoveWhileBinding` 在第 268 行报 `bound another task after waiting for the move`。不带 overlay 重跑通过。修复前后 `task lint` 通过，修后两个 Go 包的聚焦测试与竞态检查各通过 77 个顶层测试，含子用例共 194 项，无跳过。

## 第八轮复核

### F12 · blocker · core/internal/specrune/session_move.go:29,56,125,134-141

- R8 reopened: 核对 Fix7 三组 Proof 与原始失败和变异日志。复跑 `workflow_move_test.go:85,92,113,148,151,169,199,238,268` 所在用例通过。正常移动、回执锁占用、指针被改写及移动本身失败的原问题已修复。指针无法读取、删除或更新时仍会串线，违反 PRD 第二条验收标准和 req:task-lifecycle#cancel-contract。
  Evidence: 独立构建本轮 CLI。在临时下游项目中，Pi 和 OpenCode 的旧指针分别指向 first、second。Pi 上报 active，仅在归档 first 或把 first 改名为 moved 期间，让 `.runtime/sessions` 不可写（0555）、不可列（0311），或仅使 Pi 指针不可读（0000）。恢复权限后以 OpenCode 执行 `task rename second first`。六组移动均成功，Pi 未重新绑定，`task current --json` 却返回标题 second。随后 Pi 上报 active、begin review，追加匹配的绿色回合并上报 end succeeded。归档路径中 seq 2 已关闭 first，seq 4 至 7 全部落在 seq 3 的 OpenCode 代次，改名路径中 seq 3 至 6 落在 seq 2 的 OpenCode 代次。两个可读写对照分别正确解绑和跟随原任务。换成带摘要的新指针，六组的 current 仍误指 second，但 `workflow_binding.go:119-121` 拒绝了回执。
  目录枚举、单个指针读取及移动后的删除或改写失败被当成无指针或无更改。请确保无法完成指针处理时，旧会话不能在原名复用后认领另一任务，兼顾新旧指针、失败后的任务状态和正常移动。

### F11 · blocker · core/internal/specrune/session_move.go:160

- R8 reopened: 取消清理也会吞掉指针锁超时和清理失败。`ops.go:235-245` 已写入 canceled，未能清指针仍返回成功。此时若可选窗口忙碌，旧尝试可在另一会话恢复任务后补记成功，违反 req:core/disk-format#workflow-receipts。
  Evidence: 在独立临时项目中由 Pi 发起评审，仅在 OpenCode 执行 `task set-status first canceled` 时同时持有 `sessions.lock` 和 `workflow-v1.json.lock`。命令退出 0，返回 `clearedPointers=0` 且无警告。释放锁后 OpenCode 执行 `task set-status first in_progress`。Pi 没有重新绑定，追加原操作号的绿色回合并上报 end succeeded，读回 seq 1 begin、seq 2 end、seq 3 绿色 review。将会话锁占用替换为上面的 0555 或 0311 同样复现。八组时序中仅这三组误认，正常权限仅回执持锁以及回执可写的四组均拒绝旧结果。请确保实际取消切断所有旧绑定，即使未能清指针且可选窗口也未写入。

### Round 8 — 2026-12-26
Diff: git diff --cached HEAD (9198029a), 38 files
Reviewer: specrune-check
Operation: 8bb834df08839e61f11336e8683b5895
Candidate: red
New: none
Reopened: F11, F12
Verified: none
Checks: git diff --cached --check、task lint、specrune specs --check 和三个 Go 包的 go vet 通过。specrune、cli 聚焦测试及 ipc 全包通过 272 个顶层用例，含子用例共 454 项，无跳过。独立构建真实 CLI，在隔离 HOME、临时下游项目中用实际命令与 hook-serve 帧重放 14 组移动及 8 组取消时序。
Verdict: red

## 第八次修复记录

### F11 · 取消时的会话锁与清理失败

- Fix8 fixed: 取消在首次写任务前取得会话锁并核对所有指针。锁忙超时、锁路径异常、无法枚举或读取、关联指针目录不可写均报错。取消写盘成功才清指针，清理失败则回滚。确认解绑并释放会话锁后才尝试投递可选回执。
  Proof: red first — 修复点 `core/internal/specrune/filelock.go:77`、`core/internal/specrune/ops.go:209`、`core/internal/specrune/ops.go:259`。修前 `TestWorkflowReceiptSessionPreflight/cancel` 的五组故障全部在 `core/internal/specrune/workflow_move_test.go:369`（修前第 363 行）报 `cancel reported success despite session … failure`，包括双锁占用，且 task.json 已改变。修后五组通过。恢复权限或释放会话锁后，仅持回执锁重试取消会清除两个指针，另一会话恢复任务也无法补记旧审查结论（第 387 至 400 行）。
  Proof: mutation — 在第二条指针清理时报错，用临时 Go overlay 跳过 `core/internal/specrune/session_move.go:161` 的回滚循环，`TestWorkflowReceiptSessionPreflight/cancel/apply` 在 `core/internal/specrune/workflow_move_test.go:375` 检出 task.json 变化和 pi_legacy.json 丢失。撤去 overlay 重跑通过。

### F12 · 目录移动时的会话读写失败

- Fix8 fixed: 归档、改名共用上述预检，先验证物理目录与会话，再写任务状态、身份和引用。移动后重新核对各指针版本，处理失败时将原目录移回并回滚已改指针与任务文件。原名已被占用或跨卷后无法确认原目录身份时，报告无法安全移回和两个路径，不覆盖新任务。
  Proof: red first — 修复点 `core/internal/specrune/session_move.go:66`、`core/internal/specrune/session_move.go:115`、`core/internal/specrune/store.go:1020`、`core/internal/specrune/rename.go:344`。修前 `TestWorkflowReceiptSessionPreflight` 归档和改名各四组故障均在 `core/internal/specrune/workflow_move_test.go:369`（修前第 363 行）误报成功，且目标目录已出现。修后八组通过，原任务、子任务、清单、新旧指针、无关会话和回执窗口均保持原文。
  Proof: mutation — 同一 overlay 跳过 `core/internal/specrune/session_move.go:161` 的回滚循环，第二个指针处理失败时，`TestWorkflowReceiptSessionPreflight/archive/apply` 和 `rename/apply` 在 `core/internal/specrune/workflow_move_test.go:375` 检出任务与旧指针发生变化，改名还改动了 implement.jsonl。撤去 overlay 重跑两组均通过。目录回移与原名检查见 `core/internal/specrune/session_move.go:291`。

检查覆盖修前和修后的 `task lint`，最终版 `git diff --check HEAD -- core/internal/specrune` 和 `go test -count=1 ./internal/specrune ./internal/cli -run 'WorkflowReceipt|TaskSetStatus|Archive|Rename|MoveDir|SessionChange'` 通过，103 个顶层测试，含子用例 236 项，无跳过。变异只使用临时 overlay，撤去后重跑三个 apply 用例均通过。

## 第九轮复核与新增发现

### F11 · blocker · core/internal/specrune/ops.go:256-263

- R9 reopened: 核对 Fix8 的修前失败、回滚变异和恢复日志。重跑 `TestWorkflowReceiptSessionPreflight` 通过。会话锁忙、锁路径异常、权限不足及返回错误时的回滚均已覆盖。进程在状态落盘和指针处理之间中止时，仍可续接原评审，违反 PRD 第三、四条验收标准及 req:core/disk-format#workflow-receipts。
  Evidence: 用当前源码构建真实 CLI，在隔离项目中以新、旧两种指针分别验证。Pi 的 pi_zzlast 绑定 test-host，OpenCode 绑定 second。另用当前 CLI 让 pi_added00 至 pi_added19 绑定 test-host。pi_zzlast 发起评审后，OpenCode 取消 test-host，观察到 pi_added00.json 刚删除就对该次取消的子进程发 SIGKILL。此时 task.json 已为 canceled，pi_zzlast 指针仍在。`session_move.go:248-276` 逐个处理，进程中止时无法执行内存中的回滚或后续关闭记录。OpenCode 以 `task set-status test-host in_progress` 恢复任务后，Pi 没有重新绑定，追加匹配原操作号的回合并报旧 end succeeded。新指针读回 seq 23 begin、24 end、25 绿色 review，旧指针在 seq 24 得到绿色 review。改用另一会话 `task start test-host` 捡回，两组同样误认。请让进程中止后无法确认连续性的旧绑定停止接收原操作结果。

### F12 · blocker · core/internal/specrune/session_move.go:283-298

- R9 reopened: 核对 Fix8 归档、改名的修前失败和回滚变异，锁与读写故障均已按预期拒绝或回滚。但目录移动成功后、全部指针更新前中止进程，仍可把另一任务归给旧会话，违反 PRD 第二、四条验收标准及 req:task-lifecycle#cancel-contract。
  Evidence: 沿用上述隔离步骤，分别归档 test-host 和改名为 moved-test。归档时看到 pi_added00.json 消失、改名时看到原目录消失，立即对相应子进程发 SIGKILL。随后 OpenCode 执行 `task rename second test-host`。两种操作的新旧指针共四组，Pi 均未重新绑定，`task current --json` 却返回标题 second。新指针的目录摘要挡住了误记。旧指针两组均接受全新评审号，在 seq 24 至 26 产生 begin、end 和绿色 review，代次与 seq 1 的 OpenCode 任务一致。另将中止后的 moved-test 改回原名，新旧指针均可用改名前的操作号补记绿色评审。请覆盖中断后原名复用与原任务改回两条路径，不能把未处理的指针继续当成已确认绑定。

### F13 · blocker · core/internal/specrune/rename.go:312,344,355

Evidence: PRD 第四条要求并发写入可确定恢复或降级，req:task-set-status-pathway#set-status-contract 要求保存状态与追加的备注。改名在等会话锁前读取 task.json，拿锁后仍用旧数据写回整个文件。`session_move.go:177-194` 读取的新内容只用于失败回滚，改名成功时反而丢失其他命令已确认的更改。
- R9 open: 隔离项目中 Pi 绑定 test-host，另让 25 个会话绑定 second。仅用当前 CLI 将 second 改名为 former，观察到新目录后启动 `task rename test-host moved --json`。两次改名仍在运行时执行 `task set-status test-host completed --note confirmed-observation --json`，退出 0 且磁盘状态为 completed、备注已保存。两次改名都成功后，moved/task.json 退回 in_progress，备注和完成日期均为空。另一对照直接持有 sessions.lock，让改名等待 0.4 秒，在等待期间执行同一状态更新或 `task finish --json` 后释放锁，两组也复现。后者窗口留有同代 seq 2 finish、seq 3 bind，任务状态却已退回。请核实拿锁后写入计划仍然有效，保留期间已经确认的更改，或在冲突时明确失败并保留原文。

### Round 9 — 2026-12-26
Diff: git diff --cached HEAD (9198029a), 39 files
Reviewer: specrune-check
Operation: e5ec256b645ba42d992b706081fb1961
Candidate: red
New: F13
Reopened: F11, F12
Verified: none
Checks: git diff --cached --check、specrune specs --check、specrune / cli / ipc 三个 Go 包的 go vet 通过。聚焦测试 215 个顶层用例，含子用例共 397 项，无跳过。核对当前 task lint 和修复证据。独立构建 CLI，在临时 HOME 和下游项目中重跑第八轮 36 组对照全部通过。另以新旧指针复现上述进程中止及并发改名问题。仅追加本账本。
Verdict: red

## 第十、第十一轮授权

2026-12-26，workflow-receipts 获准追加第十、第十一轮本地复审。

## 第九次修复记录 · 中止恢复

### F11 · 取消中止后的绑定隔离

- Fix9 fixed: 在任务首次写入前持会话锁，将涉及的指针版本摘要原子写入工作树内独立的 `sessions.pending.json`。当前任务、会话列表和回执读取都屏蔽尚未处理的旧版本。下次获得会话锁时核对版本，只解除仍匹配的绑定。正常成功或完整回滚后清理记录。没有相关指针时不创建记录。记录不保存路径、指针内容、提示或操作正文。
  Proof: red first — 修复点 `core/internal/specrune/session_move.go:149`、`core/internal/specrune/active.go:762`、`core/internal/specrune/workflow_binding.go:102` 和 `core/internal/specrune/filelock.go:97`。修前 `TestWorkflowReceiptSessionInterrupted` 的子进程在取消落盘且第一个指针已删除时直接退出。新旧指针各用 set-status 和 start 恢复，四组都在 `core/internal/specrune/session_pending_test.go:107` 报 `accepted pre-interruption review`，第 78、82 行还能读到中止前绑定。修后四组通过，显式重新绑定能正常活动且不续接原审查。

### F12 · 移动中止后的原名复用

- Fix9 fixed: 归档与改名使用同一份待处理记录。恢复依据为指针文件身份、修改时间和原文的组合摘要，不依赖原任务目录仍存在或可选回执成功写入。已更新或另行改绑的指针保留。无法解析记录、无法完成恢复或无法取得内核锁时，保留原记录并报告错误。
  Proof: red first — 修复点 `core/internal/specrune/session_pending.go:79`、`core/internal/specrune/session_pending.go:90`。修前 `TestWorkflowReceiptSessionInterrupted` 在第一个指针处理后退出，归档、改名后复用原名及改回原名各测两种指针，六组均在 `core/internal/specrune/session_pending_test.go:102` 检出原绑定复活。旧指针复用原名时第 110 行还能发起新评审，改回原名时两种指针都在第 107 行接受旧评审。修后六组通过。
  Proof: red first — 修复点 `core/internal/specrune/session_move.go:225` 和 `core/internal/specrune/session_pending.go:105`。修前 `TestWorkflowReceiptSessionRecovery` 在 `core/internal/specrune/session_pending_test.go:177` 报 `wrong session files after recovery`，多出旧指针的临时硬链接。修后按名称和文件版本共同核对并清理，保留无关临时文件和已改绑会话。无锁不得接管已有记录、损坏记录不覆盖也均通过。

本次修前及修后 `task lint` 通过。聚焦命令 `go test -count=1 ./internal/specrune ./internal/cli -run 'WorkflowReceipt|TaskSetStatus|Archive|Rename|MoveDir|SessionChange'` 通过 108 个顶层测试，含子用例共 255 项，无跳过。

### F13 · 改名与任务状态并发写入

- Fix9 fixed: 改名取得会话锁后再检查目标目录，按此时的任务、上下文清单和其他任务的反向引用生成写入内容。只读提及扫描留在锁外，预览不加锁。启动、完成和更改状态共用同一把锁保护任务状态的读写。等待后核对物理目录，启动和完成还核对当前绑定，发现目标改变时不写入。任务钩子和观察投递均在锁外。
  Proof: red first — 修复点 `core/internal/specrune/rename.go:315`、`core/internal/specrune/rename.go:325`。修前 `TestWorkflowReceiptRenameAfterStatus` 在改名申请锁时让 finish 或 set-status 先完成。两组均在 `core/internal/specrune/workflow_rename_test.go:66` 报 `rename lost confirmed status: got in_progress, want completed`，完成日期也丢失，set-status 组还丢失追加备注。第 71、74 行检出关联任务状态回退及清单追加项丢失。修后两组均通过。
  Proof: red first — 修复点 `core/internal/specrune/store.go:742`、`core/internal/specrune/store.go:893`、`core/internal/specrune/store.go:964` 和 `core/internal/specrune/ops.go:216`。修前 `TestWorkflowReceiptStartAfterMove` 在 `core/internal/specrune/workflow_rename_test.go:137` 检出启动更新误将复用原名的另一任务翻为 in_progress。修后保留另一任务的 planning 并告警。
  Proof: mutation — 临时 Go overlay 恢复锁前改名计划并放松目录身份和绑定比较。`TestWorkflowReceiptStatusAfterRebind` 在 `core/internal/specrune/workflow_rename_test.go:103`、`core/internal/specrune/workflow_rename_test.go:108` 检出 finish 改绑、set-status 原名复用后仍写入完成状态，前述改名和启动断言也再次变红。撤去 overlay 后三个测试以 `-race -count=2` 重跑均通过。

修复前后 `task lint` 通过。修复后 `go test -count=1 ./internal/specrune ./internal/cli -run 'WorkflowReceipt|TaskSetStatus|Finish|Archive|Rename|MoveDir|SessionChange|Start'` 通过 149 个顶层测试，含子用例共 321 项，无跳过。

### Round 10 — 2026-12-26
Diff: git diff --cached HEAD (9198029a), 42 files
Reviewer: specrune-check
Operation: 672811ea29f845ead0d590ac9ee4e455
Candidate: red
New: F14, F15, F16
Verified: F11, F12, F13
Checks: git diff --cached --check、specrune specs --check、specrune / cli / ipc 三个 Go 包的 go vet 通过。聚焦测试 273 个顶层用例，含子用例 487 项，无跳过。核对本版 lint、修复前失败和变异日志。另以当前 CLI、隔离 HOME、独立下游项目和真实 hook-serve 帧复测 22 组交错和对照。

- F11 R10 verified: 核对 Fix9 的 Proof 和 `session_pending_test.go:78,82,102,107` 原始失败。取消后中止，旧、新指针各经 start 或 set-status 恢复，四组均不再暴露中止前绑定或接纳旧评审。`session_move.go:149` 在首次写入前保存待处理版本，`active.go:762`、`workflow_binding.go:102` 拒绝旧版本，`filelock.go:97` 在新写入前恢复。
- F12 R10 verified: 核对 Fix9 的两组 Proof 和 `session_pending_test.go:102,107,110,177` 原始失败。`session_pending.go:79-122` 核实旧指针与备份版本。重跑归档、改名后复用原名和改回原名的六组中止用例，以及新绑定、无锁、损坏记录和临时硬链接恢复用例均通过。核对实测的十组进程强制中止，均未认领遗留评审。
- F13 R10 verified: 核对 Fix9 的原失败和变异日志。`workflow_rename_test.go:66,71,74,103,108,137` 对应的回归均通过。`rename.go:315,325` 取锁后再读任务，已确认的状态、日期、备注、关联任务和清单更新得到保留。`store.go:742,893,964`、`ops.go:216` 在锁内核对状态写入目标。启动时在绑定之前发生目录替换另见 F15。

**F14 · blocker · core/internal/specrune/store.go:943、workflow_receipts.go:151-162,192-204、workflow_binding.go:109-122**

Evidence: PRD 第二至四条要求任务代次、真实完成和并发归属一致。Pi 绑定 first，OpenCode 绑定 second。仅为固定执行顺序，持有 workflow-v1.json.lock，Pi 执行 task finish，见 first 已写 completed 后暂停这个子进程并释放窗口锁。OpenCode 归档 first、把 second 改名为 first，Pi 显式启动复用原名的新任务。恢复原进程后，workflow.read 的 seq 1 Pi 绑定代次 A，seq 2 OpenCode 绑定 B，seq 3 归档 A，seq 4、5 绑定 B，seq 6 却把 A 的 finish 归给 B 的 Pi 新运行。task current 及磁盘上 second 仍是 in_progress。把归档换成改名，或把原任务取消后重新启动，均错误记入新运行。直接切到不同路径时没有误投。

- R10 open: 核对事实发生时的物理任务和连续绑定。仅比路径无法排除原名复用或同一任务重新绑定。延迟投递的显式启动和改名也会向新绑定多写一条 bind（`active.go:835`、`session_move.go:289-292`）。`cli/context.go:78-82` 在 2.2 指南已输出后才投递，切至另一任务、原名复用、取消捡回或从无绑定转为有绑定时，均把旧 guide 归给新运行。应在归属不明时跳过可选记录，保留原命令行为，覆盖正常与延迟对照。

**F15 · blocker · core/internal/specrune/store.go:666,718-726、active.go:839-852**

Evidence: PRD 第二条要求归档后复用任务名不能串线。用临时命名管道控制 design.md 读取完成时间。在 Pi 启动 first 且已进入设计预检时，OpenCode 归档 first 并将 second 改名为 first。让原读取返回带备选章节的内容。Pi 启动命令退出 0，告警任务目录已变更、task.json 未更新，task current 却已指向标题 second。读回的 seq 3 Pi bind 与 OpenCode 的 second 同代。StartTask 在预检前取得的原目录身份没有传到绑定写入处，bindSession 又以复用后的目录作为比较基准。

- R10 open: 在写指针前核对最初预检的任务目录。目标改变时不得绑定替换任务或为其投递 bind。保留目标未变时的正常启动。

**F16 · blocker · core/internal/specrune/ops.go:265-269、workflow_receipts.go:169-182,231-234**

Evidence: PRD 第三、四条要求真实评审归属和乱序恢复。以 F14 的窗口锁方式，在取消 first 已解除指针、尚未投递 cancel 时暂停取消进程。Pi 重新启动 first，新运行的 seq 3 bind、seq 4 begin review 均已确认，并写入匹配操作号的新绿色回合。恢复取消进程后，seq 5 迟到的 cancel 清掉了新评审的基线，新操作的 end succeeded 返回「工作流回执不可用」，seq 6 active 又切换运行，实际任务一直为 in_progress。延迟归档及另一任务复用原名的对照中，关闭只涉及原代次，新评审可以正常闭合。

- R10 open: 迟到的取消不能终止已经捡回的运行或清除其中的新评审。无法确认关闭仍适用时应降级，保留正常取消切断旧尝试和归档后新代次独立的行为。
Verdict: red

## 第十次修复记录 · 回执投递

### F14 · 窗口写入、阶段指南与宿主事件

- Fix10 fixed: 在回执锁内复核物理任务目录、实际引用和连续绑定。读取指南前也捕获无绑定状态，只有成功输出有效正文后才投递。宿主事件在等锁期间改绑时拒绝误投，已在无绑定时发起的工具仍可补齐原请求。
  Proof: red first — 修复点 `core/internal/cli/context.go:47,86` 和 `core/internal/specrune/workflow_receipts.go:161,213`。修前 `TestWorkflowReceiptGuideDuringOutput` 的首次绑定和取消捡回两组均在 `core/internal/cli/workflow_receipts_test.go:296` 报 `guide attributed to a later binding`。修后两组和始终无绑定的对照通过。
  Proof: red first — 修复点 `core/internal/specrune/workflow_receipts.go:147,213,340`。修前 `TestWorkflowReceiptLateObservation` 在 `core/internal/specrune/workflow_late_test.go:86,90` 检出改绑后仍接纳旧活动、停止、工具请求和指南访问。`TestWorkflowReceiptLateEnd` 在第 125 行报 `an early end closed a request from a later binding`。修后拒绝误投，无绑定请求仍可在绑定后结束。
  Proof: mutation — 用临时 Go overlay 将 `core/internal/specrune/workflow_receipts.go:213` 改为仅比较路径，移除第 340 行的绑定比较。`TestWorkflowReceiptDeferredDelivery` 在 `core/internal/specrune/workflow_delivery_test.go:113` 检出十组旧 finish 或 bind 进入新运行。上述三项测试的捡回或延迟投递断言也再次失败。去掉 overlay 后复测通过。

### F16 · 迟到取消

- Fix10 fixed: 在会话锁内记录本次取消写出的 task.json 文件身份和修改时间摘要。释放会话锁后，在回执窗口锁内核实目录、引用、状态和文件版本。无法确认仍为本次取消时保留窗口和评审基线。归档仍按原目录身份关代。
  Proof: red first — 修复点 `core/internal/specrune/ops.go:265`、`core/internal/specrune/workflow_binding.go:131-137` 和 `core/internal/specrune/workflow_receipts.go:186`。修前 `TestWorkflowReceiptLateCancel` 的捡回和捡回后再次取消两组均在 `core/internal/specrune/workflow_late_test.go:42` 报 `late cancellation changed the window`，捡回组第 51 行的新评审结束回报「工作流回执不可用」。修后新评审可以得到关联的绿色结论，活动沿用新运行，正常取消仍切断尝试。
  Proof: mutation — 同一临时 overlay 去掉 `core/internal/specrune/workflow_receipts.go:186` 的取消复核，`core/internal/specrune/workflow_late_test.go:42,51` 再次出现上述失败。撤去后复测通过。变异前后的六个相关文件摘要、工作区和暂存差异一致。

本组修前与修后 `task lint` 通过。两个 Go 包的 `go vet`、聚焦测试 156 个顶层用例（含子用例共 358 项）通过。撤去 overlay 后以 `-race -count=2` 复测延迟投递、指南、DSH 和无绑定终态等九个顶层用例，两次合计 102 项通过，均无跳过。

### F14 · 指南与 JSON 输出检查点

- Fix10 fixed: 读取阶段指南和构建会话上下文共用一次 JSON 选项读取，保留原有输出分支，检查点表与规范未改动。
  Proof: red first — 修复点 `core/internal/cli/context.go:44,46,50`。全量运行时 `TestJSONCheckpointTableMatchesSource` 在 `core/internal/cli/json_style_test.go:651,648` 报第二处从 gate 变为 read 且多出第三处 gate。修后 `task lint`、该测试单跑、检查点计数、JSON 输出样式、context 和指南聚焦用例均通过，无跳过。

### F14 · 绑定和完成回执的任务归属

- Fix10 fixed: 显式启动和创建任务沿用写入指针时的物理任务与绑定号，改名保存各指针实际写出的新绑定号。完成写入在会话锁内取到本次可确认的归属，锁外投递时再核对。观察不可用时不影响完成命令。启动和完成操作在更新状态前还要核实绑定没有切走再切回。
  Proof: red first — 修复点 `core/internal/specrune/active.go:848`、`core/internal/specrune/session_move.go:256`、`core/internal/specrune/session_move.go:301`、`core/internal/specrune/store.go:748` 和 `core/internal/specrune/store.go:1028`。修前 `TestWorkflowReceiptDeferredDelivery` 的新旧指针 finish、启动、改名、创建五种操作分别在同名复用和切回原任务时，于 `core/internal/specrune/workflow_delivery_test.go:113` 报 `delayed finish credited to a new binding` 或 `delayed bind credited to a new binding`。五个正常对照均通过。另一次中间版本将观察不可用误判为改绑，`TestWorkflowReceiptStatusContinuity/finish-unobserved` 在第 146 行报 `optional observation blocked finish`。改为从同一份业务指针读取绑定号后均通过。
  Proof: mutation — 临时 Go overlay 去掉 `core/internal/specrune/store.go:768` 和 `core/internal/specrune/store.go:987` 的绑定号复核，并将 `core/internal/specrune/workflow_receipts.go:213` 缩为仅比路径。`core/internal/specrune/workflow_delivery_test.go:136`、`core/internal/specrune/workflow_delivery_test.go:141` 分别检出旧 start 误写状态及旧 finish 被接受，第 113 行的十组延迟投递再次失败。撤去 overlay 后重跑通过。

### F15 · 启动预检与创建时的目录身份

- Fix10 fixed: 启动把设计和清单预检前取得的目录身份一直传至会话锁内，写指针前拒绝已替换的目录。创建任务在 Git 查询前保存目录身份，首次写 task.json 之前和自动绑定之前都要核实。
  Proof: red first — 修复点 `core/internal/specrune/store.go:680`、`core/internal/specrune/store.go:734`、`core/internal/specrune/active.go:854`。修前 `TestWorkflowReceiptStartPreflightReuse` 在设计检查期间归档并重建同名目录，`core/internal/specrune/workflow_delivery_test.go:47` 报 `start bound the replacement task after preflight`。修后拒绝旧请求，原绑定和回执不变，重新启动新任务成功。
  Proof: red first — 修复点 `core/internal/specrune/store.go:500`、`core/internal/specrune/store.go:561`。修前 `TestWorkflowReceiptCreateDirectoryReuse` 在 `core/internal/specrune/workflow_delivery_test.go:178` 发现 Git 查询期间复用目录的新任务已被覆盖。修后保留替换任务和原绑定。同一临时 overlay 去掉首次写入校验并让启动按预检后的目录绑定，两个用例都再次失败，撤去后通过。

修前、修后 `task lint` 通过。修后 `go test -count=1 ./internal/specrune ./internal/cli -run 'WorkflowReceipt|SetActiveTask|Finish|Start|Rename|MoveDir|CreateTask|TaskSetStatus|Archive'` 通过 162 个顶层测试，含子用例共 364 项，无跳过。四个新增回归以 `-race -count=2` 通过，两次合计 44 项。使用真实 CLI 在独立下游项目对照十组时序，持回执锁且确认会话锁已释放后再暂停子进程。修前六组延迟回执误记且预检绑定替换任务。修后六组不再误投，三组正常回执各一条，预检冲突明确报错并保留无绑定状态。

### Round 11 — 2026-12-26
Diff: git diff --cached HEAD (9198029a), 44 files
Reviewer: specrune-check
Operation: 0d83c2423a8cd18987707c2dba188bb9
Candidate: red
New: none
Reopened: F14
Verified: F15, F16
Checks: git diff --cached --check、specrune specs --check、specrune / cli / ipc 三包的 go vet 通过。独立聚焦测试通过 235 个顶层用例，含子用例共 517 项，无跳过。核对当前 lint、修复前断言和变异日志。修复前 27 组真实 CLI 对照中 14 组失败，修复后 27 组通过。另从本轮源码构建 CLI，在隔离下游项目重放 16 组停止、撤权与活动对照。

- F15 R11 verified: 核对 Fix10 Proof，修复前及变异时 `workflow_delivery_test.go:47,178` 分别检出启动错误绑定和创建覆盖替换任务。重跑两项均通过。`store.go:500,561,680,734` 和 `active.go:854` 保留并核实预检前的目录身份。真实设计读取期间复用原名的案例中，启动返回 1，未产生替换任务的 Pi 绑定。
- F16 R11 verified: 核对 Fix10 Proof，修复前及变异时 `workflow_late_test.go:42,51` 检出迟到取消改变窗口且新评审无法闭合。`ops.go:265`、`workflow_binding.go:131-137` 和 `workflow_receipts.go:186` 核对取消版本。重跑捡回、再取消及普通取消均通过。真实捡回后迟到取消未改写窗口，新评审仍闭合到对应运行。
- F14 R11 reopened · blocker · `core/internal/specrune/workflow_binding.go:13-18`、`core/internal/specrune/workflow_receipts.go:147,161,213,223,258`、`core/internal/specrune/store.go:966,1028`。核对 Fix10 中 `workflow_delivery_test.go:113,136,141,146`、`workflow_late_test.go:86,90,125`、`cli/workflow_receipts_test.go:296` 和 JSON 检查点的原始失败及相关变异。原有目录复用、改绑、取消捡回及无绑定对照通过。尚有同一绑定跨运行的迟到误投。PRD 要求按运行关联真实完成、对停止和撤权及乱序确定降级，`.specrune/spec/guides/agent-plugin-contract.md:187,189` 要求撤权切断当前运行，绑定、完成和指南按操作发生时归属。当前取样只保存任务及绑定，投递时再用最新窗口选择运行，停止或撤权时绑定号并未改变。

  Evidence: Pi 启动 first，OpenCode 启动 second。持有工作流窗口锁，Pi 执行 `task finish`，观察 first 已写 completed 且会话锁已释放，暂停该进程并释放窗口锁。Pi 报 stop，OpenCode 执行 `task set-status first in_progress`，Pi 报 active，恢复先前的 finish。读回 seq 1 bind 和 3 stop 均属旧运行 920406，seq 4 active 和 5 finish 却同属新运行 96d6c3（均为前缀）。磁盘和 current 仍为 in_progress。省去状态回退或改用同会话另一操作的 revoked 也产生跨运行 finish。延迟的 bind、已输出的 2.2 guide 同样进入新运行。仅 active 对照保持原运行。

  Evidence: 另一组在持窗口锁时发出 Pi 的 `begin review`，确认该桥进程已打开锁文件后暂停，释放锁。先投递同会话的 stop 或另一工具的 revoked，再投递 active，恢复原 begin。两组桥分别在 182 ms 和 169 ms 确认受理。向该任务追加匹配操作号的回合并上报 end succeeded，seq 6 或 7 出现属于新运行的绿色评审。操作号匹配，失真的是发起请求所属的运行。普通工具的撤权组也出现跨运行成功，停止组超出响应预算但窗口仍写入。仅 active 的对照归属正常。建议在确认事实时保留运行边界并在投递时核实，无法确认时跳过可选记录，同时保留原命令和普通无绑定结果语义。
Verdict: red

### 第十一轮后的授权

第十一轮仍存在阻塞项，获准继续修复和复审。本组任务继续修复、独立复审，直至通过后依次接入 Pi、OpenCode 并完成本地验收。所有工作只在本地进行。

## 第十一次修复记录

### F14 · 相同绑定内停止或撤权后的迟到投递

- Fix11 fixed: 在操作前读取有界观察窗口。写回执时核对原项目、窗口代次、水位及本会话期间发生的停止和撤权。增量有缺口、原运行依据被裁剪，或无绑定期间出现任务再解绑时，放弃无法归属的投递。原有无绑定工具仍能补齐结果。普通活动和其他会话的停止不会切断本会话。改名更新多个会话时共用一次取样。没有新增落盘字段或锁，观察失败不改变业务命令结果。
  Proof: red first — 取样点 `core/internal/specrune/active.go:844`、`store.go:961`、`session_move.go:277`、`workflow_receipts.go:147,161`，复核点 `core/internal/specrune/workflow_receipts.go:209` 和 `workflow_binding.go:72`。修前 `TestWorkflowReceiptDelayedRun` 在 `core/internal/specrune/workflow_run_test.go:71` 检出完成、绑定、改名、指南、活动、停止、工具、评审与两种无绑定操作共 20 组在停止或撤权后写入新运行。第 82 行还检出两组错归属的绿色评审。修后上述反例与 20 组普通活动、另一会话停止的对照均通过。
  Proof: red first — 修复点 `core/internal/specrune/workflow_binding.go:45-62,80`。修前 `TestWorkflowReceiptDelayedWindow` 在 `core/internal/specrune/workflow_run_test.go:123` 对换代、增量缺口、仅原运行依据被裁剪、无绑定往返四组均报 `lost run evidence replaced by a new guide`，修后通过。
  Proof: red first — 修复点 `core/internal/specrune/workflow_binding.go:72,77`。修前 `TestWorkflowReceiptEarlyEnd` 的有无绑定及成功、撤权四组在 `core/internal/specrune/workflow_run_test.go:146` 报 `old end claimed a later request`。一版中间实现拒绝了同一次撤权的重复投递，`TestWorkflowReceiptDelayedRevocation/replay` 在第 186 行报 `unexpected delayed revocation`。修后拒绝旧结果误领新请求，允许幂等重放，后续新评审正常得到匹配结论。
  Proof: mutation — 临时 Go overlay 移除 `core/internal/specrune/workflow_receipts.go:209` 的锁内复核，`core/internal/specrune/workflow_run_test.go:71,82,123,146` 的 28 组原失败全部重现。变异前后的六个文件摘要、工作区和暂存差异一致。

### Round 12 — 2026-12-26
Diff: git diff --cached HEAD (9198029a), 46 files
Reviewer: specrune-check
Operation: e37b8ff5666777a9aad3533b635aae7b
Candidate: green
New: F17 (nit, deferred)
Verified: F14
Checks: git diff --cached --check、specrune specs --check、specrune / cli / ipc 三包的 go vet 通过。独立重跑前两包聚焦测试和 ipc 全包，265 个顶层用例，含子用例共 592 项通过，无跳过。核对本版 task lint、27 组延迟投递与 6 组并发写入记录。macOS 假 npx 启动探测不记调用，200 ms 预算及原有断言保留，去除延迟与遗漏第二次调用两项变异分别在 upgrade_installchannel_test.go:408,411 触发失败。

- F14 R12 verified: 核对 Fix11 的修前、变异及中间版本原始失败记录。去掉锁内复核时，`workflow_run_test.go:71,82,123,146` 的 28 组原失败重现，第 186 行另检出同号撤权重放被拒。当前 `workflow_receipts.go:147,161,209` 和 `workflow_binding.go:43-85` 在写入前复核操作取样后的窗口连续性、同会话停止及撤权，拒绝旧结果认领后来的请求。独立用本轮 CLI 在临时下游项目重跑 18 组真实帧和命令交错，修前失败的 11 组均不再跨运行写入，普通活动和其他会话停止的对照保持正确归属。另测有无绑定的 10 组提前结束、迟到撤权及重复投递，窗口均未被误改，后续真实失败或新评审结论均指向原请求。人为暂停造成其中 8 组桥响应超预算，按实际读回的窗口判断，幂等响应另由 Go 回归验证。
- F17 R12 deferred · nit · `core/internal/specrune/rename.go:197-220`、`core/internal/cli/task.go:1422-1426`。隔离项目先执行 `task rename first moved --dry-run` 无引用提示，`task start first` 后预演与实际改名均把 `.specrune/.runtime/workflow-v1.json:1` 列入旧名人工确认清单。该项是应当保留的历史记录。改名退出 0，旧事件逐条不变，新绑定保持原代次并使用新运行，未影响回执或任务归属。仅属提示噪声，留待改名提示调整时排除该短期窗口。
Verdict: green
