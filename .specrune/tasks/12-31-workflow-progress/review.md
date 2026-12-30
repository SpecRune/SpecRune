# Review ledger

## Findings

### F1 · major · core/internal/specrune/workflow_receipts.go:228

Evidence: R1 通过已有桥发送 stop、stop、active、stop、stop，产生 5 项和 4 次运行。重复停止不应新建运行。

- R1 open: 无对应运行或已停止时不新增记录。已有工具请求和会话仍可被停止。

### F2 · blocker · core/internal/specrune/active.go:762

Evidence: R1 两个视角独立复现，取消操作调用的清理函数也读了过滤后的指针，清理计数为零。移除待确认标记后已取消任务重新出现。归档后同名重建还可能误认旧绑定。

- R1 open: 区分当前任务确认与原始指针清理。取消、归档和重命名不得因旧待确认标记而遗漏指针。

### F3 · blocker · core/internal/specrune/session_pending.go:28

Evidence: R1 损坏的待确认文件会让随后显式重绑的任务也消失，手动完成返回未完成。可选观察数据失效不应截断原有任务命令。

- R1 open: 区分能核实的未确认版本与不可读取的运行数据。无法核对的回执保持未知，原手工作流应能用。

### F4 · blocker · core/internal/specrune/workflow_binding.go:158

Evidence: R1 用 task create --force 在原目录覆盖任务后，已开始的评审仍能把旧操作的结果写到重新建立的任务。带或不带 --no-start 都能复现。

- R1 open: 重建后不接续旧任务的操作。保留普通同任务重复绑定的行为。

## Rounds

### Round 1 — 2026-12-31

Diff: staged against aa8d63d5, tree e17c7872
Reviewer: specrune-check
Mode: fan-out (requirements, engineering)
LensCandidate: requirements red
LensCandidate: engineering red
Candidate: red
Verdict: red
New: F1, F2, F3, F4
Verified: none

### F1

- Fix1 fixed: stop 只能复用仍然匹配的已有运行。尚未开始或已经停止时不写事件，仅有在途工具请求时仍可停止。
  Proof: core/internal/specrune/workflow_receipts_test.go:460 TestWorkflowReceiptPairedStop 修复前连续投递得到 5 条，修复后只保留同一运行的 active 和 stop 两条，停止后的在途请求也不能补成功。

### F2

- Fix1 fixed: 取消、归档和重命名从原指针取得引用。可见性判断只作用于会话查询和回执读取。
  Proof: core/internal/specrune/workflow_receipts_test.go:478 TestWorkflowReceiptPendingCleanup 修复前取消清理数为 0，归档后同名目录重新取得绑定，改名后指针仍为旧路径。修复后三个用例均通过。

### F3

- Fix1 fixed: 待确认文件按精确命中、未命中和无法核实区分。手动命令只排除命中的版本，回执遇到损坏文件拒收。
  Proof: core/internal/specrune/workflow_receipts_test.go:513 TestWorkflowReceiptBrokenPending 修复前显式绑定后手动完成仍返回 Completed=false，修复后完成成功且回执窗口为空。

### F4

- Fix1 fixed: create --force 成功覆盖 task.json 后只清除原代次及其评审基线、运行绑定。锁内复核原代次，不追加取消或归档。若覆盖时写锁不可用，操作开始后改写且仍为 planning 的任务不接收旧结果。普通规划元数据编辑也会留下未知结果，避免误认同名重建。手动命令与指针写入流程不变。
  Proof: core/internal/specrune/workflow_receipts_test.go:526 TestWorkflowReceiptForcedReplacement 修复前自动绑定与 --no-start 两种路径均接受了旧评审结果，修复后都拒收，普通重复绑定保留原运行。第 566 行 TestWorkflowReceiptForcedReplacementBusy 修复前持锁覆盖后旧工具结果仍获确认，修复后拒收，同窗口另一任务进入 in_progress 后仍能完成原操作。

### F1

- R2 reopened: 无绑定工具开始后绑定再取消，此时停止会漏掉此前在途请求，仍能补报成功。旧 DSH 回退指针下活动没有连续标识，重复停止也无法结束这类活动。

### F2

- R2 verified: 已复验取消、归档重建和改名对真实指针的清理，移除标记后没有残留。

### F3

- R2 verified: 已复验坏标记下显式重绑与手动完成仍有效，无法核实的回执保持未知。

### F4

- R2 reopened: 只在强制覆盖期间持有窗口锁，随后启动新任务，再接收旧操作结果。两种绑定方式都接受了旧评审。规划状态无法单独证明任务身份。

### Round 2 — 2026-12-31

Diff: staged against aa8d63d5, tree 91992cf0
Reviewer: specrune-check
Mode: fan-out (requirements, engineering)
LensCandidate: requirements red
LensCandidate: engineering red
Candidate: red
Verdict: red
New: none
Reopened: F1, F4
Verified: F2, F3

### F1

- Fix2 fixed: 停止从会话内仍有效的活动或在途请求取回原运行，跨绑定和解绑也能生效。已停止、撤权、过期或已关闭的活动不能再触发停止。旧 DSH 回退指针无法证明绑定连续时拒收活动。
  Proof: core/internal/specrune/workflow_receipts_test.go:598 TestWorkflowReceiptStopAfterUnbind 修复前取消和归档后停止均漏掉在途工具，修复后两次停止只写一条原运行事件并拒收旧结果。第 627 行 TestWorkflowReceiptLegacyDSHActivity 修复前接受了无法追溯的活动，修复后拒收且保留手动读取旧指针的行为。

### F4

- Fix2 fixed: create --force 成功原地覆盖时独立原子替换本地实例标记，窗口按实例区分代次。指针保留物理目录摘要，移除以规划状态和修改时间推断重建的逻辑。
  Proof: core/internal/specrune/workflow_receipts_test.go:641 TestWorkflowReceiptForcedRestart 修复前持锁覆盖后再启动，两种绑定方式均接受旧工具和旧评审结果。修复后拒收旧结果及延迟指南，新操作可跨重复绑定完成，归档关闭新代次并清理标记。第 711 行 TestWorkflowReceiptPlanningEdit 修复前普通规划编辑丢失结果，修复后正常闭合。第 722 行 TestWorkflowReceiptBrokenInstance 确认坏标记不影响手动完成。

### F1

- R3 verified: 单次、重复停止、解绑前的在途请求、取消及归档对照均通过。旧 DSH 回退不显示无法停止的活动，手动读取可用。

### F4

- R3 reopened: 窗口锁例已通过。但在项目临时禁用或运行目录只读时仍可显式重建任务，单独写入的标识会丢失。重新启用和启动后旧评审再次被接受。

### F5 · major · core/internal/specrune/workflow_receipts_test.go:656

Evidence: macOS 默认临时目录可使用 /var 别名。新测试直接调用只接受真实路径的内部函数，强制重建和无效实例两例失败。走实际观察入口时不应依赖临时目录的拼写。

- R3 open: 用生产入口核对相同断言，默认临时目录与物理路径分别验证。

### Round 3 — 2026-12-31

Diff: staged against aa8d63d5, tree 5f4b6fa8
Reviewer: specrune-check
Mode: fan-out (requirements, engineering)
LensCandidate: requirements red
LensCandidate: engineering red
Candidate: red
Verdict: red
New: F5
Reopened: F4
Verified: F1

### Strategy checkpoint

目录存在不代表任务仍是同一实例。窗口锁、项目启用状态与手动命令是三个独立条件。依靠第二次写入更新实例标识会把可选上报的失败传导到下一次读取。改为只在同目录覆盖时随任务文件原子更新实例号，去掉额外文件与时间判断。补齐禁用、只读、窗口忙和相同内容覆盖的组合对照。

### F4

- Fix3 fixed: 仅原地强制覆盖时把顶层 instance_id 与任务内容一次写入 task.json，删除独立标记文件及清理逻辑。回执从同一份任务内容读取实例号和状态，沿用指针的物理目录摘要。无效实例号仅阻止观察。
  Proof: core/internal/specrune/workflow_receipts_test.go:569 TestWorkflowReceiptForcedRestart 修复前项目禁用并使用 --no-start 或运行目录只读时，恢复后再启动仍接收旧操作和旧评审。修复后相同内容在正常、锁忙、禁用、只读四种条件及两种绑定方式下均隔离，保留自定义 meta、其他任务与新操作。第 703 行 TestWorkflowReceiptBrokenInstance 验证无效实例号不影响手动完成。

### F5

- Fix1 fixed: 测试从生产观察入口获取绑定，统一处理临时目录别名。无效实例直接通过任务文件及实际回执操作验证。
  Proof: core/internal/specrune/workflow_receipts_test.go:569 TestWorkflowReceiptForcedRestart 与第 703 行 TestWorkflowReceiptBrokenInstance 修复前使用 macOS 默认 /var 临时目录均报回执不可用。修复后默认路径及解析后的 /private/var 真实路径分别运行 TestWorkflowReceipt 全部通过。

### F5

- R4 verified: 生产观察入口与真实任务文件用例在 macOS 默认临时目录和物理路径下均通过，两包回执定向用例全绿。

### F4

- R4 reopened: Fix3 的八组覆盖和坏实例用例通过。两个视角分别复现了另一个同名重建的组合。会话 A 发起评审 X，B 原地重建并用相同评审号发起操作，只有 A 写入绿色账本。A 的结束确实被拒，B 只报工具成功却得到属于 A 的评审。两种绑定方式均复现。workflow_receipts.go:327 和 workflow_integrity.go:29 只按代次排除跨会话同号评审，两个代次仍会共享同一账本路径。已有窗口内应同时核对相同路径或相同代次，保留普通工具和不同任务的原语义。

### Round 4 — 2026-12-31

Diff: staged against aa8d63d5, tree 673ad3af
Reviewer: specrune-check
Mode: fan-out (requirements, engineering)
LensCandidate: requirements red
LensCandidate: engineering red
Candidate: red
Verdict: red
New: none
Reopened: F4
Verified: F5

### F4

- Fix4 fixed: 在现有窗口内，任务路径或代次相同的评审不能由另一个请求复用评审号。写入时拒收冲突请求，读取时拒绝同类矛盾记录。普通工具及不同任务的编号规则保持不变。
  Proof: core/internal/specrune/workflow_receipts_test.go:725 TestWorkflowReceiptReplacedReview 修复前自动绑定与 --no-start 后显式绑定都接受另一会话的旧评审号。修复后均拒收，使用新编号的评审可正常取得对应结论。第 760 行 TestWorkflowReceiptReviewLinks 修复前读取同路径不同代次的同号冲突窗口仍成功，修复后同路径或同代次冲突均拒收，不同任务仍可同号。

### F4

- R5 verified: 复核 Fix3 和 Fix4 反例及正常对照。窗口内同路径或同一代次的两个评审不能共用编号，旧结果在两种绑定方式下都无法写成新结论。新评审用自己的编号和账本能正常通过，普通工具和不同任务维持原有规则。新旧读取器双向读写通过。

### Round 5 — 2026-12-31

Diff: staged against aa8d63d5, tree 9c160623
Reviewer: specrune-check
Mode: fan-out (requirements, engineering)
LensCandidate: requirements green
LensCandidate: engineering green
Candidate: green
Verdict: green
New: none
Verified: F4
Promote: 可选回执、来源和窗口内的归属约束 → core/ipc-protocol#workflow-receipts
Promote: 同目录覆盖时的可选实例号 → core/disk-format#task-json-keys

两位复审覆盖相同的 21 个文件，差异和任务材料经复核未变。全部五项发现均有独立复验。
