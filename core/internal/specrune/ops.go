package specrune

import (
	"fmt"
	"path/filepath"
	"strings"

	"specrune/internal/disk"
	"specrune/internal/session"
	"specrune/internal/task"
	"specrune/internal/workflow"
)

// 本文件承载「单个任务上的原子操作」中仍需跨上下文编排的两个入口：
// set-status 的会话指针清理与工作流账本收口、validate 的 workflow 校验与活跃任务解析。
// 其余字段/清单/链接/依赖图与备选章节判据都在 internal/task。

// SetTaskStatus 写任务状态，并按状态值联动完成日期、会话指针与备注追加
// (req:task-set-status-pathway#set-status-contract)。联动关系由状态值决定而不由调用方
// 传参，否则迟早出现「状态写了、指针没清」的半截状态。
func SetTaskStatus(repoRoot, taskDir, status, note string) (*task.SetStatusResult, error) {
	res, err := task.SetTaskStatus(taskDir, status, note)
	if err != nil {
		return nil, err
	}

	// 写盘成功之后才清指针：反过来写失败会留下会话已解绑、状态未变的半截状态。
	// 解绑条件是 IsUnboundStatus 而非 IsTerminalStatus（req:task-lifecycle#task-cancel-and-setmeta）：
	// 取消的任务没做完，但同样不该再被注入上下文。
	if task.IsUnboundStatus(status) {
		ref := task.CanonicalTaskRefOrRaw(taskDir, repoRoot)
		observed, _ := workflow.ResolveTarget(repoRoot, ref)
		observed.CancelVersion = workflow.FileVersion(filepath.Join(taskDir, disk.FileTaskJSON))
		res.ClearedPointers = session.ClearTaskFromSessions(repoRoot, ref)
		workflow.RecordWorkflowClosed(repoRoot, observed, "cancel")
	}
	return res, nil
}

// ValidateProject 收集一个仓库的结构性问题。
//
// 返回空切片表示通过。检查项刻意是「会导致静默失效」的那些：
// 缺 title/description 会让任务记录不完整，空清单会让子代理在零上下文下运行，
// workflow.md 坏掉会让逐轮面包屑静默消失，清单里的坏行与悬空引用会让子代理
// 拿到比清单更薄的上下文（req:task-validate-contract#task-validate-contract）。
func ValidateProject(repoRoot, taskRef, contextKey string) []string {
	var problems []string

	if w, err := workflow.LoadWorkflow(repoRoot); err != nil {
		problems = append(problems, fmt.Sprintf("workflow.md 无法读取: %v", err))
	} else if issues := workflow.ValidateWorkflow(w); len(issues) > 0 {
		problems = append(problems, issues...)
	}

	ref := strings.TrimSpace(taskRef)
	if ref == "" {
		ref = session.ResolveActiveTask(repoRoot, contextKey).TaskRef
	}
	if ref == "" {
		return problems
	}

	return append(problems, task.ValidateTask(repoRoot, ref)...)
}
