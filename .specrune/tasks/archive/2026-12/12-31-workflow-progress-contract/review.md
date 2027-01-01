# Review ledger

## Findings

### F1 · blocker · core/internal/specrune/workflow_progress_test.go:58

Evidence: R1 增量 golangci-lint 返回 QF1003，要求用带判断值的 switch。

- R1 open: 调整测试分支，保持两种操作号位置和红绿结论的覆盖。

### F2 · blocker · core/internal/specrune/workflow_binding.go:59-62

Evidence: R1 两个视角独立发现。会话 A 绑定、开始评审并上报活动。会话 B 发送 255 次活动。A 观察窗口后至加锁前，B 再发送一次。临时测试中 first 从 3 到 4，起点仍有依据，结束和停止均被拒绝。停止失败后，迟到结果仍以 beginSeq=2、seq=260 成功写入。

- R1 open: 核对确切在途请求，不能因为中间的活动被裁掉就拒绝正常结束或漏掉停止。保留跨绑定、换代、迟到投递的阻断。

### F3 · major · core/internal/specrune/workflow_progress.go:119,183

Evidence: R1 代码核对。停止评审 X 后，另一会话挤出旧记录，防重仍有操作号和代次，但只按在途起点保留实例与代次的对应。有效期内原任务更名并由另一会话绑定，可能使用新代次接纳同一个 X。

- R1 open: 验证更名路径。防重依据有效期内，同一任务不能跨会话复用同一个评审号。其他任务或新的操作号不受影响。

## Rounds

### Round 1 — 2026-12-31

Diff: staged against 2110745b, tree 9e8db46f
Reviewer: specrune-check
Mode: fan-out (requirements, engineering)
LensCandidate: requirements red
LensCandidate: engineering red
Candidate: red
Verdict: red
New: F1, F2, F3
Verified: none

两个视角的窗口边界问题合并为 F2。复核了冻结的 16 个文件和任务输入，未发生变化。

### F1

- Fix1 fixed: 改为 switch i，保留单视角和两种双视角顺序。
  Proof: core/internal/specrune/workflow_progress_test.go:58 原先增量检查失败 QF1003。修复后定向 lint 无问题，测试仍验证三轮的最终结论。

### F2

- Fix1 fixed: 在等待期间保留先前已观察的、有界的操作依据。最后一条活动被裁掉时，只有同一会话、前后均可核对的原请求才允许配对。停止还须重新核对观察时的任务，避免误停新的运行。
  Proof: core/internal/specrune/workflow_progress_test.go:378 TestWorkflowReceiptClippedActivity 修前原任务的结束和停止均报不可用，随后迟到的评审仍能报绿。额外用未绑定工具起步、之后绑定的对照，第一次修复仍拒绝停止和正常结束，停止后的迟到结果仍被接受。中间版本在换绑后仍允许旧停止影响新工具。修后两种起点、正常结束、停止和换绑均逐一核对。未绑定的结果保留原范围，停止后的结果被拒绝，换绑后新操作独立完成。

### F3

- Fix1 fixed: 清理代次对照时，保留有效评审防重项涉及的任务映射。已结束的操作不保留绑定和账本内容。
  Proof: core/internal/specrune/workflow_progress_test.go:442 TestWorkflowReceiptReservedReviewRename 及独立 CLI 用例。更名前开始评审、停止、另一会话写入 257 次活动，重命名后换会话重发同号。修复前同号被接收、代次不同。修后保持同代次、拒收旧号，其他任务同号或当前任务用新号仍可正常操作。

### F1

- R2 verified: 工程视角复验三轮结果及两种位置。增量 lint 无问题。

### F2

- R2 verified: 需求视角复核先前失败及修复依据。裁去最后一条活动与锁间移动起点均有测试，已绑定评审和先启动后绑定的普通工具六组通过，停止及换绑后不会写错。

### F3

- R2 verified: 工程视角核实防重期间只保留必要的任务代次对应。重命名后跨会话同号被拒绝，其他任务同号和当前任务新号均能使用。

### Round 2 — 2026-12-31

Diff: staged against 2110745b, tree 0dcb7b88
Reviewer: specrune-check
Mode: fan-out (requirements, engineering)
LensCandidate: requirements green
LensCandidate: engineering green
Candidate: green
Verdict: green
New: none
Verified: F1, F2, F3
Promote: 可选工作流修订及双视角结果 → core/ipc-protocol#workflow-receipts

复核两个视角、全部旧问题、16 个文件及任务清单均未变化。五组对照已完成。保留默认 v1 和旧读写能力。

### Round 3 — 2026-12-31

Diff: 0dcb7b88 to 6cab0ede, documentation only
Reviewer: specrune-check
Candidate: green
Verdict: green
New: none
Verified: none

收尾时规格检查把单独的文件名识别为仓库根路径。完整运行路径改为 .runtime/workflow-progress.json 后，定向检查通过。独立复核确认只有 disk-format.md 第 29 行路径说明有变化，和核心读写、工作树范围一致。第二轮的三项复验有效。
