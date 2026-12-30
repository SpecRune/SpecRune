---
status: VERIFIED
sources:
  - path: core/internal/cli/workflow.go
    lines: 165-173
  - path: core/internal/cli/context.go
    lines: 44-258
  - path: core/internal/cli/workflow_receipts.go
    lines: 13-89
  - path: core/internal/specrune/workflow.go
    lines: 98-197
  - path: core/internal/specrune/workflow_receipts.go
    lines: 12-391
  - path: core/internal/specrune/workflow_store.go
    lines: 17-262
  - path: core/internal/specrune/workflow_binding.go
    lines: 45-299
  - path: core/internal/specrune/workflow_integrity.go
    lines: 39-69
  - path: core/internal/specrune/workflow_ledger.go
    lines: 128-214
  - path: core/internal/specrune/scaffold.go
    lines: 556-606
  - path: core/internal/specrune/workflowtemplates.go
    lines: 276-316
  - path: .specrune/spec/phase2-review.md
    lines: 115-130
revision: 2110745b8979a2fb97c0e74101101daf5e70d3bb
---

# 工作流进度的四处缺口

1. **步骤与指南**　`core/internal/cli/workflow.go:165-173` 调用 `core/internal/specrune/workflow.go:98-105,151-197` 的完整定义解析，校验 UTF-8、全篇编号唯一性，以原始字节计算修订。手动 `phase --step` 用首个匹配渲染，缺步提示后成功退出，JSON 和缺步都不记指南。见 `core/internal/cli/context.go:44-88,247-258`。
   `core/internal/specrune/workflow_receipts.go:154-163,220-225` 在输出成功后重读文件，和带步骤的开始事件一样只查首个匹配，未核对重号或编码，可能读到另一版本。编号超过 24 字节和步骤不存在返回同一错误。`core/internal/specrune/workflow_store.go:17-22,82-103` 还把 512 KiB 的回执上限用于指南文件。

2. **修订归属**　`core/internal/cli/workflow_receipts.go:13-19,65-89` 严格解码，读取只收 `repoRoot`、`epoch`、`after`。`core/internal/specrune/workflow_receipts.go:12-52` 的 v1 输入、事件和窗口都没有修订字段，无法区分改版前后的同号步骤。
   `core/internal/specrune/workflow_store.go:116-158,193-207` 拒绝未知成员、非 v1 文件及不合法的事件关联。空或不匹配的 epoch、越界游标触发重置，否则仅返回游标后的事件，空增量不反映指南改版。

3. **评审结论**　`core/internal/specrune/workflow_ledger.go:128-214` 在 Reviewer 后依次读取 Operation、Candidate、同色 Verdict，核对可选摘要、旧前缀、连续轮次、唯一操作及遗留问题。插入 Mode 或视角行会导致解析失败。
   默认 2.2（`core/internal/specrune/scaffold.go:556-606`）和 TDD 2.4（`core/internal/specrune/workflowtemplates.go:276-316`）都要求主会话记录 `Mode: fan-out (requirements, engineering)` 和两个视角结果，再写 Candidate、Verdict。`.specrune/spec/phase2-review.md:115-130` 要求两个 LensCandidate 均绿才可判绿，未规定 Operation 的行位。

4. **在途配对**　`core/internal/specrune/workflow_binding.go:45-87,228-299` 核对观察窗口、会话指针、任务和绑定。`core/internal/specrune/workflow_receipts.go:54-57,278-313,334-391` 仅从窗口倒查同会话操作，已绑定请求须同一运行，显式评审成功还需开始时保存的账本基线。
   `core/internal/specrune/workflow_store.go:17-22,149-189,250-262` 将窗口限制为 256 条、24 小时，裁掉起点时删除基线并清理失去引用的代次和绑定。另一会话写入 256 条后，即使未满 30 分钟也无法配对。`core/internal/specrune/workflow_integrity.go:39-69` 允许读取起点早于 first 的合法结束记录。
