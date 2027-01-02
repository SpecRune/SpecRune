package specrune

import (
	"fmt"
	"path/filepath"

	"specrune/internal/config"
	"specrune/internal/disk"
	"specrune/internal/session"
	"specrune/internal/task"
	"specrune/internal/workflow"
)

// 本文件是任务生命周期（创建 / 启动 / 完成 / 归档）的跨上下文编排包装。
//
// 任务状态机、任务文档与磁盘读写都在 internal/task；这里只保留与 specrune
// 上下文相关的副作用：会话指针绑定与清理、工作流账本回执、task 钩子调用顺序，
// 以及它们之间的回滚语义。导出名与行为与迁包前逐字一致。

// CreateTask 创建任务，返回仓库相对引用。
//
// 核心动作（校验、目录与 task.json/prd/清单写入、父子与依赖链接）在
// task.CreateTask；成功后依次做会话自动绑定与 after_create 钩子。
func CreateTask(repoRoot string, p task.CreateParams) (*task.CreateResult, error) {
	res, err := task.CreateTask(repoRoot, p)
	if err != nil {
		return nil, err
	}

	// 自动绑定到当前会话，让逐轮面包屑从 planning 态开始工作。没有会话身份时
	// 静默降级，任务照样建出来。指针是会话级的，不影响其他会话。
	if !p.NoStart && p.ContextKey != "" {
		if err := session.SetActiveTask(repoRoot, res.TaskRef, session.ResolveOptions{
			ContextKeyOverride: p.ContextKey,
			Platform:           p.Platform,
		}); err == nil {
			res.Activated = true
		} else {
			res.Warnings = append(res.Warnings,
				fmt.Sprintf("会话绑定失败（指针持久化）: %v", err))
		}
	}

	cfg, _ := config.LoadConfig(repoRoot)
	if err := config.RunTaskHooks("after_create", filepath.Join(res.TaskDir, disk.FileTaskJSON), repoRoot, cfg); err != nil {
		res.Warnings = append(res.Warnings, err.Error())
	}
	return res, nil
}

// StartTask 绑定活跃任务，并把 planning 或 canceled 翻到 in_progress。
//
// 前置解析与只读闸门在 task.PrepareStart；状态翻转与分支/worktree 记录在
// task.RecordStartState。绑定顺序保持原样：先写会话指针（session.BindActiveTask），
// 再翻任务状态，然后投递工作流回执（recordBinding），最后跑 after_start 钩子。
func StartTask(repoRoot, ref, contextKey, platform string, allowEmptyContext bool) (*task.StartResult, error) {
	res, taskDir, err := task.PrepareStart(repoRoot, ref, allowEmptyContext)
	if err != nil {
		return nil, err
	}
	taskJSON := filepath.Join(taskDir, disk.FileTaskJSON)

	if contextKey == "" {
		// 降级模式：拿不到会话身份，跳过会话级指针写入，AI 依靠对话上下文继续。
		res.Degraded = true
		res.Warnings = append(res.Warnings,
			"会话身份不可用；本次未持久化活跃任务指针（降级模式）。",
			"提示：在没有会话身份的终端里运行任务命令，或先设置 "+disk.EnvContextID+"。")
		if disk.FileExists(taskJSON) {
			flip, revived, branch, worktree, warns := task.RecordStartState(taskJSON, repoRoot, "（降级）")
			res.StatusFlip, res.Revived = flip, revived
			res.Branch, res.Worktree = branch, worktree
			res.Warnings = append(res.Warnings, warns...)
			cfg, _ := config.LoadConfig(repoRoot)
			if err := config.RunTaskHooks("after_start", taskJSON, repoRoot, cfg); err != nil {
				res.Warnings = append(res.Warnings, err.Error())
			}
		}
		return res, nil
	}

	recordBinding, err := session.BindActiveTask(repoRoot, res.TaskRef, session.ResolveOptions{
		ContextKeyOverride: contextKey,
		Platform:           platform,
	})
	if err != nil {
		return nil, fmt.Errorf("设置活跃任务失败: %w", err)
	}
	if disk.FileExists(taskJSON) {
		flip, revived, branch, worktree, warns := task.RecordStartState(taskJSON, repoRoot, "")
		res.StatusFlip, res.Revived, res.Branch, res.Worktree = flip, revived, branch, worktree
		res.Warnings = warns
	}
	recordBinding()
	cfg, _ := config.LoadConfig(repoRoot)
	if err := config.RunTaskHooks("after_start", taskJSON, repoRoot, cfg); err != nil {
		res.Warnings = append(res.Warnings, err.Error())
	}
	return res, nil
}

// FinishTask 把当前会话的活跃任务标记为完成，并**保留**会话指针（req:task-lifecycle#terminal-state-done-merge）。
//
// 保留指针是刻意的。`[workflow-state:completed]` 块是逐轮注入里唯一提到
// 「更新 spec」「提交」的通道，而它只在 status=completed **且指针存活**时渲染
// ——面包屑的 status 只从指针得出。req:task-lifecycle#terminal-state-done-merge 之前这里只清指针、不改状态，于是
// completed 块从来没能出现过，workflow 声明为 required 的 3.3/3.4 执行率为 0。
//
// 指针的最终清理由 `task archive` 负责（清指针 + 移目录），两步构成两段式收尾。
//
// 重复调用是幂等的：已有 completedAt 时不覆盖，首次完成日期因此不会被刷新。
func FinishTask(repoRoot, contextKey string, force bool) (*task.FinishResult, error) {
	expected, _ := workflow.ObserveWorkflowSession(repoRoot, contextKey)
	active := session.ResolveActiveTask(repoRoot, contextKey)
	res := &task.FinishResult{}
	if active.TaskRef == "" {
		return res, nil
	}
	res.PreviousRef = active.TaskRef

	// 引用必须与 start / archive 走**同一个收敛点**。这里曾是唯一裸奔的
	// 写路径：会话指针里的 `..` 段能存活到 filepath.Join，于是一次被篡改/
	// 陈旧的指针就能让 finish 在 tasks 树之外（乃至仓库外）创建或改写
	// task.json。ResolveTaskDir 解析符号链接后要求结果严格落在
	// `.specrune/tasks/` 之内，越界引用在这里被拦下，不做任何写入。
	taskDir, rerr := task.ResolveTaskDir(active.TaskRef, repoRoot)
	if rerr != nil {
		return nil, fmt.Errorf("拒绝 finish %q：无法把它收敛到任务目录内（%v）。\n"+
			"  会话指针仍指向它，未做改动。要改绑别的任务：specrune task start <task>",
			active.TaskRef, rerr)
	}

	bypassed, warns, err := task.CompleteTask(repoRoot, taskDir, active.TaskRef, force)
	if err != nil {
		return nil, err
	}
	res.Bypassed = append(res.Bypassed, bypassed...)
	res.Warnings = append(res.Warnings, warns...)
	res.Completed = true
	if active.TaskRef == expected.Ref {
		workflow.RecordWorkflowTask(repoRoot, contextKey, expected, "finish")
	}

	taskJSON := filepath.Join(taskDir, disk.FileTaskJSON)
	cfg, _ := config.LoadConfig(repoRoot)
	if err := config.RunTaskHooks("after_finish", taskJSON, repoRoot, cfg); err != nil {
		res.Warnings = append(res.Warnings, err.Error())
	}
	return res, nil
}

// ArchiveTask 归档一个已完成任务。
//
// 纯任务侧（目的地冲突、分支元数据校验、状态落盘、子任务解链与回滚、目录移动）
// 在 task.PrepareArchive / ArchivePlan.Move；这里负责移动前后的会话指针清理、
// 工作流账本收口、正文缓存清理、git 自动提交与 after_archive 钩子。
func ArchiveTask(repoRoot string, p task.ArchiveParams) (*task.ArchiveResult, error) {
	cfg, _ := config.LoadConfig(repoRoot)
	plan, err := task.PrepareArchive(repoRoot, p)
	if err != nil {
		return nil, err
	}

	// 引用必须在**移动之前**归一：CanonicalTaskRefOrRaw 要求目录真实存在，
	// 移走之后它只会退回绝对路径形态，而会话文件里存的是仓库相对引用，
	// 两者词法不同、匹配不上——清指针会静默失效。归一同时处理符号链接
	// 边界（taskDir 经过 EvalSymlinks，macOS 的 /var → /private/var），
	// 否则同样拼不出能命中的引用（ops.go 的清指针同此形态）。
	clearRef := task.CanonicalTaskRefOrRaw(plan.TaskDir, repoRoot)
	observed, _ := workflow.ResolveTarget(repoRoot, clearRef)

	if err := plan.Move(repoRoot); err != nil {
		return nil, err
	}

	// 指针清理排在移动**成功之后**：移动是不可逆动作，把它排到最前、成功后
	// 再做可重复的清理，失败路径就不必回滚指针——指针从未被动过。
	// 清指针与状态无关（req:task-lifecycle#task-cancel-and-setmeta）。
	session.ClearTaskFromSessions(repoRoot, clearRef)
	workflow.RecordWorkflowClosed(repoRoot, observed, "archive")

	res := plan.Res
	// 正文缓存是活跃任务的派生物（req:external-tracker#tracker-modes）：任务一离开
	// 活跃树，注入与闸门都不再读它，留着只会和将来复用同一 slug 的任务制遣。
	// 删不掉也不改归档结果——缓存可以从 issue 重建，归档则已经不可逆地发生了。
	if cErr := task.RemoveCachedBody(repoRoot, plan.DirName); cErr != nil {
		res.Warnings = append(res.Warnings,
			fmt.Sprintf("清理正文缓存失败（不影响归档，可重建）：%v", cErr))
	}

	if !p.NoCommit {
		committed, acErr := task.AutoCommitArchive(plan.DirName, repoRoot, plan.ModifiedChildren, cfg)
		if acErr != nil {
			res.Warnings = append(res.Warnings,
				fmt.Sprintf("归档已在磁盘上移动，但 git 自动提交未完成：%v。继续之前请先处理 git status。", acErr))
			res.Committed = false
		} else {
			// 只有真实 commit 成功才可为 true；禁用/无需提交/边缘未提交
			// 都必须落在这里，否则 CLI 会打印「✓ 已自动提交」的假报告（req:cli-contract#ipc-payload-contract）。
			res.Committed = committed
		}
	}

	if hErr := config.RunTaskHooks("after_archive", filepath.Join(plan.Dest, disk.FileTaskJSON), repoRoot, cfg); hErr != nil {
		res.Warnings = append(res.Warnings, hErr.Error())
	}
	return res, nil
}
