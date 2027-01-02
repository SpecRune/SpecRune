package specrune

import (
	"specrune/internal/session"
	"specrune/internal/task"
)

// RenameTask 重命名任务并同步所有引用。
//
// 任务目录内的身份字段、jsonl 与反向引用改写、残留提及报告与目录移动都在
// task.RenameTask；这里只补移动之后的会话指针改指——指向旧路径的指针现在会
// 解析到一个不存在的目录，于是 `current` 会报告任务已失效、上下文钩子什么都
// 注入不了，直到用户重新 start。归档清掉这些指针是因为任务要离开；重命名则是
// 移动它们，因为任务仍然是正在被推进的那一个。
func RenameTask(repoRoot string, p task.RenameParams) (*task.RenameResult, error) {
	res, err := task.RenameTask(repoRoot, p)
	if err != nil {
		return nil, err
	}
	if !p.DryRun {
		res.SessionsMoved = session.RepointTaskInSessions(repoRoot, res.OldRel, res.NewRel)
		res.Applied = true
	}
	return res, nil
}
