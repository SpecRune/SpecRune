package specrune

import (
	"errors"
	"os"
	"path/filepath"
)

// GoalWrite 是可信宿主在单步 begin 后传给会话记录、finish 或 archive 的附加写入条件。
// 只收紧手动命令的要求，不产生许可，也不替宿主确认结果。
type GoalWrite struct {
	Operation, ContextKey, Ref string
}

var errGoalWrite = errors.New("拒绝 Goal 写入，原任务、绑定或操作已改变，或配置含收尾钩子")

func (g *GoalWrite) checkLocked(root string, lock *kernelLock, action, ref string) error {
	if g == nil {
		return nil
	}
	if lock == nil || !operationID.MatchString(g.Operation) || g.Ref != ref || workflowHost(g.ContextKey) == "" {
		return errGoalWrite
	}
	root, tree, err := workflowRoot(root)
	if err != nil {
		return errGoalWrite
	}
	dir := filepath.Join(WorkflowDir(root), DirRuntime)
	if _, err := os.Lstat(filepath.Join(dir, "codex-goal")); !os.IsNotExist(err) {
		return errGoalWrite
	}
	state, ok := loadGoal(filepath.Join(dir, "goal-v1.json"))
	if !ok || state.Tree != tree || state.Owner != HashValue(g.ContextKey) || state.Ref != ref ||
		state.Next != action || state.Pending != action || state.Operation != g.Operation ||
		!state.bound(root, g.ContextKey) {
		return errGoalWrite
	}
	// confirm 可核对已完成的任务，执行时不能再次完成同一任务。
	if action == "finish" && workflowTaskStatus(filepath.Join(root, filepath.FromSlash(ref), FileTaskJSON)) != StatusInProgress {
		return errGoalWrite
	}
	cfg, err := LoadConfig(root)
	if err != nil || len(cfg.Hooks("after_"+action)) != 0 {
		return errGoalWrite
	}
	return nil
}

// 受管记录与 finish 共用同一次操作。原任务由锁内的守卫状态核对，
// 记录使用既有幂等键，不能重写同会话内的手动记录或重复生成同一步骤的记录。
func (g GoalWrite) checkRecord(root string, lock *kernelLock, idempotencyKey string) error {
	g.Ref = ResolveActiveTask(root, g.ContextKey).TaskRef
	if err := g.checkLocked(root, lock, "finish", g.Ref); err != nil {
		return err
	}
	dir := SessionRecordsDir(root)
	info, err := os.Lstat(dir)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil || !info.IsDir() {
		return errGoalWrite
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if filepath.Ext(entry.Name()) != ".md" {
			continue
		}
		file := filepath.Join(dir, entry.Name())
		info, err := entry.Info()
		if err != nil || !info.Mode().IsRegular() {
			return errGoalWrite
		}
		raw, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		if rec, ok := parseSessionRecord(string(raw)); ok && rec.IdempotencyKey == idempotencyKey {
			return errGoalWrite
		}
	}
	return nil
}
