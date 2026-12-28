package specrune

import (
	"os"
	"path/filepath"
	"time"
)

// RecordGoalWorkflowEvent 只观察守卫已发放的单步操作。运行号仅作核对，
// 不进入工作流窗口。确认后用普通 end 配对，归档只由 CLI 记录。
func RecordGoalWorkflowEvent(root, key, run string, input WorkflowInput) error {
	if run == "" || input.Kind != "begin" || input.Step == "" || !input.validHostInput() {
		return errWorkflow
	}
	root, _, err := workflowRoot(root)
	if err != nil {
		return err
	}
	expected, err := observeWorkflowSession(root, key)
	if err != nil || expected.before == nil || expected.binding == "" {
		return errWorkflow
	}
	lock, err := acquireRuntimeLock(SessionsDir(root)+".lock", time.Now())
	if err != nil {
		return errWorkflow
	}
	ok := matchesWorkflowGoal(root, key, run, expected, input)
	lock.release()
	if !ok {
		return errWorkflow
	}
	// 等待窗口锁时可能已经撤权、确认或改绑，投递时再核对一次。
	return writeWorkflow(root, key, "host", expected, input, run)
}

func matchesWorkflowGoal(root, key, run string, expected workflowObservation, input WorkflowInput) bool {
	dir := filepath.Join(WorkflowDir(root), DirRuntime)
	if _, err := os.Lstat(filepath.Join(dir, "codex-goal")); !os.IsNotExist(err) {
		return false
	}
	s, ok := loadGoal(filepath.Join(dir, "goal-v1.json"))
	return ok && s.Tree == expected.before.Worktree && s.Owner == HashValue(key) && s.Run == run &&
		s.Ref == expected.ref && s.Task == expected.id && s.Binding == expected.binding &&
		s.Pending == s.Next && s.Pending != "archive" && s.Operation == input.Operation &&
		s.step(s.Pending) == input.Step && (s.Pending == "review") == (input.Action == "review") &&
		s.bound(root, key)
}
