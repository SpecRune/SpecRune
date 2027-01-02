package session

import (
	"strings"

	"specrune/internal/workflow"
)

// DeriveWorkflowStatus 从活跃任务推导面包屑状态标识，顺序对齐上游 get_active_task：
//
//	无指针            → no_task
//	指针存在但目录不在 → stale_<source>
//	任务记录读不出来   → task_error
//	其余              → 直接采用 task.json 里的 status
//
// 最后一步不折进固定枚举：workflow.md 允许用户定义任意状态块（blocked、in-review…），
// 把未知状态映射成 in_progress 会让自定义流程静默失效。
func DeriveWorkflowStatus(active ActiveTask) string {
	if active.TaskRef == "" {
		return workflow.StatusNoTask
	}
	if active.Stale {
		return workflow.StaleStatusPrefix + active.Source
	}
	if strings.TrimSpace(active.StatusHint) == "" {
		return workflow.StatusTaskError
	}
	return active.StatusHint
}

// DeriveWorkflowStatusForRole 在 DeriveWorkflowStatus 之上叠加「子代理角色」修正
// （req:injection-runtime#workflow-state-decision，design D2）：
//
//	subagent × 无指针            → delegated
//	subagent × 有指针/指针坏      → 现行为
//	role 缺省                    → 现行为（主会话路径零改动，req:injection-runtime#opencode-rpc-injection/req:task-lifecycle#task-create-slug-required 锁定）
//
// 只折 no_task 一档：其余各档的动作指引（修 task.json / 修指针）对子代理同样成立，
// 替换它们反而会掩盖真实的坏状态。
func DeriveWorkflowStatusForRole(active ActiveTask, role string) string {
	status := DeriveWorkflowStatus(active)
	if role == workflow.RoleSubagent && status == workflow.StatusNoTask {
		return workflow.StatusDelegated
	}
	return status
}
