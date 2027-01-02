package task

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"specrune/internal/config"
	"specrune/internal/disk"
)

// ArchiveParams 是归档输入。
type ArchiveParams struct {
	Ref string
	// SkipBranchValidation 跳过分支元数据校验。它放行归档但不改元数据：自相矛盾或
	// 缺失的分支字段仍原样记录。
	SkipBranchValidation bool
	// NoCommit 跳过 git 自动提交
	NoCommit bool
}

// ArchiveResult 是归档结果。
type ArchiveResult struct {
	DirName     string
	ArchivedRef string
	Month       string
	Committed   bool
	Warnings    []string
}

// ArchivePlan 是归档在移动之前的全部状态：目录校验、状态落盘、子任务解链（含回滚记录）。
//
// 会话指针清理与工作流账本收口属于跨上下文副作用，由 specrune 侧的归档包装在
// Move 前后按原顺序执行。
type ArchivePlan struct {
	TaskDir          string
	Dest             string
	DirName          string
	Res              *ArchiveResult
	ModifiedChildren []string
	unlinked         map[string]any
}

// PrepareArchive 归档一个已完成任务：目的地冲突检查在任何状态变更之前。
//
// 顺序是这里最重要的东西：**目的地冲突检查在任何状态变更之前**。
// 移动器自己也会拒绝冲突，但到那时这个命令已经把这个任务标成完成、
// 改掉了子任务的 parent——这些都得手工撤销。
func PrepareArchive(repoRoot string, p ArchiveParams) (*ArchivePlan, error) {
	if strings.TrimSpace(p.Ref) == "" {
		return nil, fmt.Errorf("必须提供任务名")
	}
	taskDir, err := ResolveTaskDir(p.Ref, repoRoot)
	if err != nil {
		return nil, err
	}
	if info, err := os.Stat(taskDir); err != nil || !info.IsDir() {
		return nil, fmt.Errorf("找不到任务: %s\n%s", p.Ref, activeTasksHint(repoRoot))
	}
	// 只允许归档 `.specrune/tasks/` 的直接子目录：resolve 已经保证了在
	// tasks 树内，这里进一步收窄，免得已归档的任务被二次归档。
	if !IsWithinTasksDir(taskDir, repoRoot) {
		return nil, fmt.Errorf("拒绝归档 %q：%s 不是 %s 下的一个任务",
			p.Ref, taskDir, disk.TasksDir(repoRoot))
	}

	dest := ArchiveDestinationFor(taskDir)
	if _, err := os.Stat(dest); err == nil {
		return nil, fmt.Errorf("拒绝归档 %q：归档目的地已存在: %s\n  任务仍在: %s\n  请先移动或重命名那个已归档的任务，再重试。",
			p.Ref, disk.RepoRel(dest, repoRoot), disk.RepoRel(taskDir, repoRoot))
	}

	dirName := filepath.Base(taskDir)
	taskJSON := filepath.Join(taskDir, disk.FileTaskJSON)
	res := &ArchiveResult{DirName: dirName}
	var modifiedChildren []string
	// childJSON -> 原始 parent 值。声明在 if 之外是为了让**移动阶段**的失败
	// 分支也能回滚：移动在子任务解除之后、目录搬走之前，那里的失败同样
	// 必须把链接放回去。
	unlinked := map[string]any{}

	if disk.FileExists(taskJSON) {
		data, err := disk.ReadJSONMap(taskJSON)
		if err != nil {
			// task.json 坏掉的任务仍然应该被归档——但要说出来，
			// 否则缺失的 "completed" 状态看起来像归档只干了一半。
			res.Warnings = append(res.Warnings,
				fmt.Sprintf("task.json 读取失败，归档时不更新状态/子任务：%v", err))
		} else {
			// 在任何变更之前：任务一旦离开活跃树，分支元数据就不可重建。
			// 「branch 已记录但本地不存在」是信息性告警（合并后分支通常会被
			// 删除），必须经由 ArchiveResult.Warnings 让用户看见——它此前被
			// 丢弃，归档成功输出里读不到任何痕迹。
			warns, vbErr := validateBranchMetadata(data, p.Ref, repoRoot, p.SkipBranchValidation)
			res.Warnings = append(res.Warnings, warns...)
			if vbErr != nil {
				return nil, fmt.Errorf("%w\n  未归档：%s 保持原样。", vbErr, disk.RepoRel(taskDir, repoRoot))
			}

			// 归档把在手工作收敛成 completed（req:task-lifecycle#cancel-decision-record 判据 2），但**不覆盖已有的
			// completedAt**（req:task-lifecycle#terminal-state-done-merge）：首次完成日期是任务的历史事实，归档当天不是
			// 那一天。req:task-lifecycle#cancel-decision-record 曾用 `!IsUnboundStatus(status)` 表达「不覆盖已终止状态」，
			// 而 req:task-lifecycle#terminal-state-done-merge 把该谓词收窄到仅 canceled —— 那条判据会连 completed/done 一起
			// 放过，于是归档一个已完成任务会把它的日期刷新成今天。谓词收窄引入的
			// 回归，判据因此改为「非 canceled 且日期缺失」。
			if str(data["status"]) != StatusCanceled {
				data["status"] = StatusCompleted
				if completionDateMissing(data) {
					data["completedAt"] = disk.Today()
				}
				if err := disk.WriteTaskJSON(taskJSON, data); err != nil {
					return nil, fmt.Errorf("写入 %s 失败: %w\n  未归档：%s 保持原样。把仍在进行中的任务归档，"+
						"会让它以错误的状态从 list 里消失。", taskJSON, err, disk.RepoRel(taskDir, repoRoot))
				}
			}

			// 归档时的子任务关系处理：把这个任务保留在父任务的 children 里，
			// 以便进度计数保持一致——不在活跃集合里的子任务按已完成计。
			children := ToStringSlice(data["children"])
			for _, childName := range children {
				childDir, ferr := FindTaskByName(childName, disk.TasksDir(repoRoot))
				if ferr != nil || childDir == "" {
					continue
				}
				childJSON := filepath.Join(childDir, disk.FileTaskJSON)
				if !disk.FileExists(childJSON) {
					continue
				}
				childData, cErr := disk.ReadJSONMap(childJSON)
				if cErr != nil {
					res.Warnings = append(res.Warnings,
						fmt.Sprintf("子任务 %s 的 task.json 读取失败；它保留父任务引用。%v", filepath.Base(childDir), cErr))
					continue
				}
				// 只解除**指向本任务**的父链接。children 是一份可能陈旧的缓
				// 存：子任务曾被改挂到别的父任务时，旧父的列表里仍留着它。
				// 无条件清 parent 会把那条真实指向新父的指针一起抹掉，而归档
				// 旧父恰恰是唯一会做这件事的时刻。
				if str(childData["parent"]) != dirName {
					continue
				}
				firstVisit := true
				if _, ok := unlinked[childJSON]; ok {
					firstVisit = false
				}
				if firstVisit {
					unlinked[childJSON] = childData["parent"]
				}
				childData["parent"] = nil
				if wErr := disk.WriteTaskJSON(childJSON, childData); wErr != nil {
					// 在移动之前停下：子任务指向一个已经离开 .specrune/tasks/ 的
					// 父任务，是一个之后没有任何东西会修复的悬空引用。
					if firstVisit {
						delete(unlinked, childJSON)
					}
					restoreChildLinks(unlinked)
					return nil, fmt.Errorf("写入子任务 %s 失败: %w\n"+
						"  未归档：%s 已被标为 completed，但因无法解除子任务链接而留在原地。请修好子任务后重跑归档。",
						filepath.Base(childDir), wErr, disk.RepoRel(taskDir, repoRoot))
				}
				modifiedChildren = append(modifiedChildren, filepath.Base(childDir))
			}
		}
	}

	return &ArchivePlan{
		TaskDir:          taskDir,
		Dest:             dest,
		DirName:          dirName,
		Res:              res,
		ModifiedChildren: modifiedChildren,
		unlinked:         unlinked,
	}, nil
}

// Move 创建归档月份目录并把任务目录搬过去；失败时回滚已解除的子任务链接。
func (plan *ArchivePlan) Move(repoRoot string) error {
	if err := os.MkdirAll(filepath.Dir(plan.Dest), 0o755); err != nil {
		// 移动还没发生，先把已解除的子任务链接放回去，会话指针保持不动：
		// 归档失败必须是「什么都没发生」。留下子任务指向一个已经离开
		// .specrune/tasks/ 的父任务，是一条没有任何命令能修好的悬空引用。
		restoreChildLinks(plan.unlinked)
		return fmt.Errorf("创建归档目录失败: %w\n  未归档：%s 保持原样。", err, disk.RepoRel(plan.TaskDir, repoRoot))
	}
	if err := disk.MoveDir(plan.TaskDir, plan.Dest); err != nil {
		restoreChildLinks(plan.unlinked)
		return fmt.Errorf("移动到归档目录失败: %w\n  未归档：%s 保持原样。", err, disk.RepoRel(plan.TaskDir, repoRoot))
	}
	// dest 是 ResolveTaskDir 产物的物理前缀形态，与词法 repoRoot 直调
	// filepath.Rel 会拼出穿越乱串（macOS symlink 边界，2026-10-07 实证）；
	// RepoRel 双侧物理化后归一。
	plan.Res.ArchivedRef = disk.RepoRel(plan.Dest, repoRoot)
	plan.Res.Month = filepath.Base(filepath.Dir(plan.Dest))
	return nil
}

// validateBranchMetadata 在任务离开活跃树之前检查分支元数据。
//
// 「有 PR 支撑」的判定刻意务实：在一个有远端的仓库里带着 base_branch 的
// 任务，创建时就是奔着 PR 去的，因此缺失 `branch` 意味着元数据从未被记录，
// 而不是这份工作没有分支。纯本地仓库、以及没有 base_branch 的任务不受影响。
//
// 已记录但本地已不存在的分支只给警告：合并之后特性分支通常会被删除，
// 那时拒绝归档是反过来的。警告经由返回值交给调用方收进
// `ArchiveResult.Warnings`——只算不报等于没算。
func validateBranchMetadata(data map[string]any, taskName, repoRoot string, skip bool) (warnings []string, err error) {
	branch := StripBlank(str(data["branch"]))
	baseBranch := StripBlank(str(data["base_branch"]))

	if branch != "" && !disk.BranchExistsLocally(branch, repoRoot) {
		warnings = append(warnings, fmt.Sprintf(
			"branch %q 已记录但本地不存在（合并后通常会被删除）；归档继续。", branch))
	}

	if skip {
		return warnings, nil
	}

	if branch != "" && baseBranch != "" && branch == baseBranch {
		return warnings, fmt.Errorf("拒绝归档 %q：branch 与 base_branch 都是 %q。"+
			"两字段相同意味着这个任务是在目标分支上建的：base_branch 是 PR 目标，"+
			"branch 是工作分支，这份元数据描述不了被合并的工作。\n"+
			"  两条出路：\n"+
			"    git switch -c feature/<主题> && specrune task set-branch %s feature/<主题>\n"+
			"    specrune task archive %s --skip-branch-validation   # 不记录 PR，只归档",
			taskName, branch, taskName, taskName)
	}

	if branch == "" && baseBranch != "" && disk.HasGitRemote(repoRoot) {
		return warnings, fmt.Errorf("拒绝归档 %q：没有记录分支，但该任务在一个有远端的仓库里"+
			"以 base_branch %q 为目标——它所在的分支从未被写下来。\n"+
			"  两条出路：\n"+
			"    specrune task set-branch %s <branch>\n"+
			"    specrune task archive %s --skip-branch-validation   # 不记录分支，只归档",
			taskName, baseBranch, taskName, taskName)
	}

	// 收尾提交不能落到 base 分支上（req:task-lifecycle#wrapup-rides-the-pr）。
	// 判据要窄：任务必须记着一个与 base_branch 不同的工作分支；纯本地仓库、直提
	// 仓库（branch == baseBranch）早已被上一条拦住。命中这条通常意味着「已经合并、
	// 在 master 上补收尾」，而那两笔提交于是绕过了这条任务的 PR。
	if branch != "" && baseBranch != "" && branch != baseBranch {
		if cur := disk.CurrentBranchName(repoRoot); cur != "" && cur == baseBranch {
			return warnings, fmt.Errorf("拒绝归档 %q：当前在 base_branch %q 上，而任务的工作分支是 %q。\n"+
				"收尾提交（会话记录 / 归档）属于任务的那条 PR，必须在合并前、在任务分支上完成；"+
				"在合并后的 %q 上补提等于绕过 review。\n"+
				"  两条出路：\n"+
				"    git switch %s && specrune session record … && specrune task archive %s\n"+
				"    specrune task archive %s --skip-branch-validation   # 明确不要这条约束时",
				taskName, baseBranch, branch, baseBranch, branch, taskName, taskName)
		}
	}
	return warnings, nil
}

// WrapupBranchConflict 报告「现在提交收尾内容会落到 base_branch 上」。
//
// 会话记录与归档都是任务那条 PR 的一部分（req:task-lifecycle#wrapup-rides-the-pr），
// 自动提交在合并后的 base 分支上补写等于绕过 review。判据与归档校验共用：任务
// 记着一个与 base_branch 不同的工作分支，而当前恰好就在 base_branch 上。
// 返回空串表示不冲突。
func WrapupBranchConflict(repoRoot, taskName string) (baseBranch, workBranch string) {
	taskDir, err := ResolveTaskDir(taskName, repoRoot)
	if err != nil {
		return "", ""
	}
	task, err := LoadTask(taskDir)
	if err != nil || task == nil {
		return "", ""
	}
	branch := StripBlank(str(task.Raw["branch"]))
	base := StripBlank(str(task.Raw["base_branch"]))
	if branch == "" || base == "" || branch == base {
		return "", ""
	}
	if cur := disk.CurrentBranchName(repoRoot); cur == "" || cur != base {
		return "", ""
	}
	return base, branch
}

// restoreChildLinks 把这次归档尝试已经移除的父链接放回去。
func restoreChildLinks(unlinked map[string]any) {
	for childJSON, original := range unlinked {
		data, err := disk.ReadJSONMap(childJSON)
		if err != nil {
			continue
		}
		data["parent"] = original
		_ = disk.WriteTaskJSON(childJSON, data)
	}
}

// AutoCommitArchive 暂存并提交归档相关的任务路径。
//
// 范围收得很窄：被归档任务的源路径 + 目的地路径，加上任何 task.json 被
// 编辑过的子任务目录（parent → children 关系更新）。其他活跃任务目录里的
// 脏改动**不会**被打包进这次归档提交。
//
// 返回值与错误是两个独立维度：error 只代表 git 操作本身失败（调用方
// 已有的警告路径），而 bool 必须**只**在 commit 真实成功时为 true——
// 禁用、无需提交、提交被拒等一切「没提交」的路径都必须返回 false，
// 否则上层会把它们误报成「✓ 已自动提交」（req:cli-contract#ipc-payload-contract 的诚实性契约）。
func AutoCommitArchive(taskName, repoRoot string, modifiedChildren []string, cfg *config.Config) (bool, error) {
	if cfg == nil {
		cfg, _ = config.LoadConfig(repoRoot)
	}
	if !cfg.SessionAutoCommit() {
		return false, nil
	}

	sourceRel := disk.DirWorkflow + "/" + disk.DirTasks + "/" + taskName
	code, trackedOut, _ := disk.RunGit([]string{"ls-files", "--", sourceRel}, repoRoot)
	sourceWasTracked := code == 0 && strings.TrimSpace(trackedOut) != ""

	archiveDestRel := disk.DirWorkflow + "/" + disk.DirTasks + "/" + disk.DirArchive + "/" + disk.ArchiveMonth() + "/" + taskName
	paths := []string{
		disk.DirWorkflow + "/" + disk.DirTasks + "/" + disk.DirArchive,
		disk.DirWorkflow + "/" + disk.DirTasks + "/" + disk.FileRepoIndex,
	}
	for _, child := range modifiedChildren {
		paths = append(paths, disk.DirWorkflow+"/"+disk.DirTasks+"/"+child)
	}
	paths = append(paths, archiveDestRel)

	// git 对 add/commit 的 pathspec 只要有一个不匹配就整体 fatal（exit 128），
	// 一个文件都处理不了。tasks/index.md 这类可选工件可能从未生成，
	// 不过滤会让自动提交在所有仓库里永久失败（req:cli-contract#ipc-payload-contract）；archiveDestRel
	// 刚在磁盘上生成，存在性恒真。
	addPaths := make([]string, 0, len(paths))
	for _, p := range paths {
		if pathExists(filepath.Join(repoRoot, filepath.FromSlash(p))) {
			addPaths = append(addPaths, p)
		}
	}

	addArgs := append([]string{"add", "--"}, addPaths...)
	if code, _, err := disk.RunGit(addArgs, repoRoot); err != nil {
		return false, err
	} else if code != 0 {
		return false, fmt.Errorf("git add 失败")
	}

	// 幽灵删除的保险：`git add`（不带 -A）只暂存新增/修改。源任务目录已经被
	// 移走，它的文件需要显式 `git rm --cached` 才能在同一次提交里暂存删除，
	// 否则它们会以「未提交的幽灵删除」形式一直挂在 HEAD 对比里。只在源
	// 目录确实被跟踪过时才有意义。
	if sourceWasTracked {
		_, _, _ = disk.RunGit([]string{"rm", "-r", "--cached", "--ignore-unmatch", "--", sourceRel}, repoRoot)
	}

	diffArgs := append([]string{"diff", "--cached", "--quiet", "--"}, addPaths...)
	if sourceWasTracked {
		diffArgs = append(diffArgs, sourceRel)
	}
	code, _, _ = disk.RunGit(diffArgs, repoRoot)
	if code == 0 {
		return false, nil
	}

	msg := "chore(task): archive " + taskName
	// 带显式 pathspec 提交：裸 `git commit` 会把开发者归档前已暂存的无关
	// 条目一起卷进这个 chore 提交（上游 #579）。源目录从未被跟踪时不进
	// pathspec——commit 对 HEAD 与暂存区都不存在的路径会整体 fatal。
	commitPaths := append([]string{}, addPaths...)
	if sourceWasTracked {
		commitPaths = append(commitPaths, sourceRel)
	}
	commitArgs := append([]string{"commit", "-m", msg, "--"}, commitPaths...)
	code, _, err := disk.RunGit(commitArgs, repoRoot)
	if err != nil {
		return false, err
	}
	if code != 0 {
		if !sourceWasTracked {
			// 源目录从未被跟踪：提交没有实际产物，按「未提交」如实回报，
			// 不能把非零退出吞成成功（req:cli-contract#ipc-payload-contract）。
			return false, nil
		}
		return false, fmt.Errorf("git commit 退出码 %d", code)
	}
	return true, nil
}

func activeTasksHint(repoRoot string) string {
	tasks, _ := IterActiveTasks(disk.TasksDir(repoRoot))
	if len(tasks) == 0 {
		return "活跃任务： (无)"
	}
	var b strings.Builder
	b.WriteString("活跃任务：")
	for _, t := range tasks {
		b.WriteString("\n  - " + t.DirName + "/")
	}
	return b.String()
}
