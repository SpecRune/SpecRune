package task

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"specrune/internal/disk"
)

// StartResult 是 start 的结果。
type StartResult struct {
	TaskRef    string
	RelDir     string
	Degraded   bool
	StatusFlip bool
	// Revived 表示本次 start 把一个 canceled 任务捡回了（req:task-workflow#task-start-revives-canceled R1），
	// 翻回时会往 notes 追加留痕，调用方据此提示用户补一句进度（R3）。
	Revived bool
	Branch  string
	// Worktree 是本次 start 记录的 linked worktree 根绝对路径（req:sessions-memory#task-worktree-path-record），
	// 非空仅当本次确实写入。
	Worktree string
	Warnings []string
}

// PrepareStart 做 start 的全部只读前置解析与闸门，返回任务目录与已带引用的结果骨架。
//
// 位置即零副作用：这里只有读取，第一处写（会话指针 / task.json 状态翻转）由
// specrune 侧的编排包装在闸门通过之后按原顺序执行。
func PrepareStart(repoRoot, ref string, allowEmptyContext bool) (*StartResult, string, error) {
	taskDir, err := ResolveTaskDir(ref, repoRoot)
	if err != nil {
		return nil, "", err
	}
	if info, err := os.Stat(taskDir); err != nil || !info.IsDir() {
		return nil, "", fmt.Errorf("找不到任务: %s\n  提示：用任务名（如 'my-task'）或完整路径（如 '.specrune/tasks/01-31-my-task'）", ref)
	}
	taskDirRef := CanonicalTaskRefOrRaw(taskDir, repoRoot)

	res := &StartResult{TaskRef: taskDirRef, RelDir: taskDirRef}

	// 上下文清单闸门（上游 #573）：已播种但未整理的 implement/check 清单意味着每个
	// 子代理都在零规范上下文下运行。清单不存在不拦——create 只在子代理平台上播种它们。
	if !allowEmptyContext {
		var empty []string
		for _, name := range []string{disk.FileImplementJL, disk.FileCheckJL} {
			if n, exists := CuratedEntryCount(filepath.Join(taskDir, name)); exists && n == 0 {
				empty = append(empty, name)
			}
		}
		if len(empty) > 0 {
			return nil, "", fmt.Errorf("%s 没有未整理的条目\n"+
				"  子代理（implement/check）将在零规范上下文下运行。\n"+
				"  整理:  specrune task add-context %s implement <path> \"<原因>\"\n"+
				"  校验:  specrune task validate %s\n"+
				"  确实要留空？重跑 start 并加 --allow-empty-context",
				strings.Join(empty, " 与 "), ref, ref)
		}
	}

	// 备选章节闸门：design.md 存在却没有「否决了什么」，下一个会读的人只能看到做了什么。
	//
	// 位置即零副作用：此处之前全是只读，第一处写是下面的 recordStartState，拒绝时
	// status 仍是 planning、branch 仍是 null、SessionsDir 为空。
	//
	// 不提供旁路 flag：没有技术决策的任务根本不该有 design.md，所以「有 design.md 却
	// 缺备选段」不存在需要旁路的合法状态。
	missing, err := designMissingAlternatives(taskDir, repoRoot)
	if err != nil {
		return nil, "", fmt.Errorf("读取 %s 失败: %w", filepath.Join(taskDir, disk.FileDesign), err)
	}
	if missing {
		return nil, "", fmt.Errorf("%s%s", DesignAlternativesProblem(), DesignAlternativesGuidance(ref))
	}
	return res, taskDir, nil
}

// RecordStartState 把刚启动的任务移到 in_progress 并记录分支与 worktree 路径。
//
// revived 表示这次搬动捡回了一个 canceled 任务（req:task-workflow#task-start-revives-canceled R1）；
// 翻状态会覆盖「被放弃过」这条历史，所以走 notes 留痕。
//
// worktree 是本次写入的 linked worktree 根绝对路径（req:sessions-memory#task-worktree-path-record），
// 主检出内不写、已有值不覆盖，故非空仅代表这次真的写了。
func RecordStartState(taskJSON, repoRoot, label string) (flipped bool, revived bool, branch string, worktree string, warnings []string) {
	data, err := disk.ReadJSONMap(taskJSON)
	if err != nil {
		warnings = append(warnings, fmt.Sprintf("task.json 读取失败；task.json 未更新。%v", err))
		return
	}
	changed := false

	// planning → in_progress 是常规开工，canceled → in_progress 是捡回
	// （req:task-workflow#task-start-revives-canceled R1）。只翻 planning 会让 start 绑上指针却留着
	// canceled，随后被 FinishTask 按 req:task-lifecycle#task-cancel-and-setmeta 挡死。
	if s := str(data["status"]); s == StatusPlanning || s == StatusCanceled {
		data["status"] = StatusInProgress
		flipped, revived = true, s == StatusCanceled
		changed = true
	}

	// 留痕（req:task-workflow#task-start-revives-canceled R2）：notes 是唯一现成的追加式载体。非字符串
	// 一律不覆盖但要说出来，静默丢弃等于让「捡回过」这条历史消失。
	if revived {
		const revivedNote = "从 canceled 捡回"
		if existing, present := data["notes"]; !present || existing == nil {
			data["notes"] = noteLine(revivedNote)
		} else if old, ok := existing.(string); ok {
			data["notes"] = appendNote(old, noteLine(revivedNote))
		} else {
			warnings = append(warnings,
				fmt.Sprintf("notes 字段不是字符串，捡回的留痕未写入；请手工追加: %q", noteLine(revivedNote)))
		}
	}

	// 只填空字段：显式 set-branch 必须能挺过一次后续的 start
	// （切完分支再重新 start 是常规操作）。
	baseBranchConflict := ""
	if str(data["branch"]) == "" {
		if b := disk.CurrentBranchName(repoRoot); b != "" {
			data["branch"] = b
			branch = b
			changed = true
			if b == str(data["base_branch"]) {
				baseBranchConflict = b
			}
		} else {
			warnings = append(warnings,
				"没有检出的分支（分离头指针，或不是 git 仓库）；未记录任务分支。")
		}
	}

	// worktree_path 与 branch 同纪律：只填空。它记的是「这个任务在哪棵树开的工」
	// （req:sessions-memory#task-worktree-path-record）。判据用 MainWorktreeRoot：只在 linked worktree
	// 里返回非空，因此主检出天然不写。
	if str(data["worktree_path"]) == "" {
		if disk.MainWorktreeRoot(repoRoot) != "" {
			worktree = filepath.Clean(repoRoot)
			data["worktree_path"] = worktree
			changed = true
		}
	}

	if !changed {
		return
	}
	if err := disk.WriteTaskJSON(taskJSON, data); err != nil {
		warnings = append(warnings,
			fmt.Sprintf("写入 %s 失败；状态、分支与 worktree 未改变。%v", taskJSON, err))
		// 什么都没落盘，四个标志一并收回——报「已捡回」而盘上没有留痕比报「没捡回」更难排查。
		flipped, revived, branch, worktree = false, false, "", ""
		return
	}
	if baseBranchConflict != "" {
		// 归档会拒绝这个形状，所以现在就说，而不是等到闸门那里。
		warnings = append(warnings,
			fmt.Sprintf("%q 同时也是本任务的 base_branch；两字段相同意味着这个任务是在目标分支上建的，"+
				"base_branch 是 PR 目标、branch 是工作分支，归档会拒绝。", baseBranchConflict),
			"现在切分支仍来得及，切完运行：specrune task set-branch <task> <branch>")
	}
	return
}
