package task

import (
	"fmt"
	"path/filepath"
	"strings"

	"specrune/internal/disk"
)

// FinishResult 是 finish 的结果。
type FinishResult struct {
	PreviousRef string
	Completed   bool
	Warnings    []string
	// Bypassed 是本次 --force 越过的未完成子任务（req:task-decomposition#task-parent-finish-gate）。
	// 非空只在「确实有东西被越过」时出现，调用方据此在输出里说明越过了什么——
	// 静默越过等于让「父任务做完了」这句话变得不可信。
	Bypassed []string
}

// FinishParams 是 finish 的输入。
type FinishParams struct {
	ContextKey string
	// Force 越过「子任务未全部完成」的闸门。越过是显式的，且会在 Bypassed 里留痕。
	Force bool
}

// PendingChildren 返回父任务下**未完成**的子任务目录名。
//
// 判据是 IsTerminalStatus：`canceled` 不算完成（放弃的切片不算做完，
// req:task-decomposition#task-parent-finish-gate）。这与 ChildrenProgress 把已归档
// canceled 计为完成是两条不同的谓词，别收敛到一处。
//
// 已在活跃树里找不到的子任务（已归档、目录被删）不阻塞：归档是会话收尾动作，
// 它搬走的那一刻进度就该收敛，否则父任务会永远等一个不会再被碰的孩子。
func PendingChildren(repoRoot string, children []string) []string {
	if len(children) == 0 {
		return nil
	}
	var pending []string
	for _, name := range children {
		dir := filepath.Join(disk.TasksDir(repoRoot), name)
		t, err := LoadTask(dir)
		if err != nil || t == nil {
			continue
		}
		if !IsTerminalStatus(t.Status) {
			pending = append(pending, name)
		}
	}
	return pending
}

// CompleteTask 是 finish 的写盘核心：校验取消态与父任务闸门，然后把状态落成 completed。
//
// 会话指针读取、工作流回执与 after_finish 钩子由 specrune 侧的同名包装负责，
// 错误文案与副作用顺序与原实现逐字一致。
func CompleteTask(repoRoot, taskDir, ref string, force bool) (bypassed []string, warnings []string, err error) {
	taskJSON := filepath.Join(taskDir, disk.FileTaskJSON)
	if !disk.FileExists(taskJSON) {
		// 指针指向的任务目录已经不在了。这是「指针陈旧」，不是一个可以顺手
		// 悄悄修好的状态——清掉指针会让「谁删了这个任务」永远查不到
		// （§Active Task：指针从不推断，坏状态要显式暴露）。
		return nil, nil, fmt.Errorf("拒绝 finish %q：它的 task.json 不存在（任务目录已被删除或移动）。\n"+
			"  会话指针仍指向它，未做改动。要改绑别的任务：specrune task start <task>",
			ref)
	}

	data, err := disk.ReadJSONMap(taskJSON)
	if err != nil {
		return nil, nil, fmt.Errorf("读取 %s 失败: %w\n  未完成：%s 状态未变更，指针仍在。",
			taskJSON, err, ref)
	}
	if data["status"] == StatusCanceled {
		// finish 表示「做完了」。把已放弃的任务翻成 completed 等于销毁
		// 「这个任务被放弃了」这条信息，而它恰恰只在归档时才该被长期保留。
		return nil, nil, fmt.Errorf("拒绝 finish %q：它已被标为 canceled（已放弃），不是「做完了」。\n"+
			"  要归档它并保留取消记录：specrune task archive %s", ref, ref)
	}

	// 父任务闸门（req:task-decomposition#task-parent-finish-gate）：父任务是容器，
	// 它的「完成」等于「全部子任务都收口了」。未收口时拒绝，`--force` 可越，
	// 越过必须在结果里留痕——不报错地宣告完成是最难查的那类失真。
	pending := PendingChildren(repoRoot, ToStringSlice(data["children"]))
	if len(pending) > 0 {
		if !force {
			return nil, nil, fmt.Errorf("拒绝 finish %s：还有 %d 个子任务未完成\n"+
				"  未完成: %s\n"+
				"  父任务是容器，子任务全部进入 completed 之后才能收尾。\n"+
				"  继续推进: specrune task next %s\n"+
				"  确实要越过: specrune task finish --force（会在输出里列出被越过的子任务）",
				ref, len(pending), strings.Join(pending, ", "), ref)
		}
		bypassed = append(bypassed, pending...)
		warnings = append(warnings, fmt.Sprintf(
			"--force：越过了 %d 个未完成的子任务（%s）", len(pending), strings.Join(pending, ", ")))
	}

	data["status"] = StatusCompleted
	if completionDateMissing(data) {
		data["completedAt"] = disk.Today()
	}
	if err := disk.WriteTaskJSON(taskJSON, data); err != nil {
		return nil, nil, fmt.Errorf("写入 %s 失败: %w\n  未完成：%s 状态未变更，指针仍在。",
			taskJSON, err, ref)
	}
	return bypassed, warnings, nil
}
