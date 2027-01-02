package task

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"specrune/internal/disk"
)

// ValidateTask 收集单个任务目录上的结构性问题（ValidateProject 的任务侧检查）。
//
// workflow.md 校验与会话活跃任务解析属于跨上下文部分，留在 specrune 的
// ValidateProject 包装里；这里只做任务侧检查，问题文案与顺序与原实现一致。
func ValidateTask(repoRoot, ref string) []string {
	var problems []string

	taskDir, err := disk.ResolveTaskRef(ref, repoRoot)
	if err != nil {
		problems = append(problems, fmt.Sprintf("任务引用无法解析: %v", err))
		return problems
	}

	// 裸 slug 只是 `.specrune/tasks/<name>` 的字面拼接，不走 ResolveTaskDir /
	// FindTaskByName 的后缀匹配——传一个拼错的名字会拿到一个不存在的路径，
	// 而下面 LoadTask 对「目录不在」返回 (nil, nil) 被当成「没问题」。
	// 两个静默叠在一起就是「校验一个不存在的任务恒绿」：新门把用户导向
	// `task validate`，留着这个洞等于指给用户一条死路。
	//
	// 不合并两套解析：ResolveTaskRef 的字面拼接是 task.json 读取路径的
	// 既有契约，改它会波及所有按裸名读 task.json 的调用点。
	if info, serr := os.Stat(taskDir); serr != nil || !info.IsDir() {
		problems = append(problems, fmt.Sprintf("找不到任务: %s\n"+
			"  提示：用任务名（如 'my-task'）或完整路径（如 '%s/%s/01-31-my-task'）", ref, disk.DirWorkflow, disk.DirTasks))
		return problems
	}

	for _, name := range []string{disk.FileImplementJL, disk.FileCheckJL} {
		path := filepath.Join(taskDir, name)
		info, serr := os.Stat(path)
		if serr != nil || info.IsDir() {
			continue
		}
		rows, rerr := ReadContextFile(path)
		if rerr != nil {
			problems = append(problems, fmt.Sprintf("%s 读取失败: %v", name, rerr))
			continue
		}
		if len(RealEntries(rows)) == 0 {
			problems = append(problems, fmt.Sprintf("%s 没有未整理的条目（子代理会拿到零规范上下文）", name))
		}
		// 坏行在读取时被跳过；悬空引用在 compile 时被丢弃（有告警，但只出现在子代理
		// 那一侧的输出里）。两者都让子代理拿到的上下文比清单薄，validate 得在派发前说出来。
		// 存在性与 doctor 同一判据（repoFileExists），不读内容。
		if skipped := SkippedEntries(rows); len(skipped) > 0 {
			parts := make([]string, 0, len(skipped))
			for _, r := range skipped {
				parts = append(parts, fmt.Sprintf("第 %d 行：%s", r.Line, r.Skipped))
			}
			problems = append(problems, fmt.Sprintf("%s 有 %d 行被跳过（格式坏了，没有生效）：%s",
				name, len(skipped), strings.Join(parts, "；")))
		}
		for _, r := range RealEntries(rows) {
			if !repoFileExists(repoRoot, r.File) {
				problems = append(problems, fmt.Sprintf("%s 引用了不存在的文件：%s（第 %d 行）", name, r.File, r.Line))
			}
		}
	}

	// 有 design.md 却没有备选章节：只写结论等于把决策成本推给下一个会读的人。
	// archive/ 下的 design.md 豁免（IsWithinTasksDir 内建），没有 design.md 的
	// PRD-only 轻量任务同样不报。
	missing, aerr := designMissingAlternatives(taskDir, repoRoot)
	switch {
	case aerr != nil:
		problems = append(problems, fmt.Sprintf("design.md 读取失败: %v", aerr))
	case missing:
		problems = append(problems, DesignAlternativesProblem())
	}

	t, lerr := LoadTask(taskDir)
	if lerr != nil {
		problems = append(problems, fmt.Sprintf("task.json 读取失败: %v", lerr))
	} else if t != nil {
		if strings.TrimSpace(StripBlank(t.Title)) == "" || t.Title == "unknown" {
			problems = append(problems, "缺少 title（任务记录不完整）")
		}
		if StripBlank(t.Description()) == "" {
			problems = append(problems, "缺少 description（任务记录不完整）")
		}
		if t.Status == StatusInProgress {
			empty := true
			for _, name := range []string{disk.FileImplementJL, disk.FileCheckJL} {
				if n, exists := CuratedEntryCount(filepath.Join(taskDir, name)); !exists || n > 0 {
					empty = false
					break
				}
			}
			if empty {
				problems = append(problems, "任务处于 in_progress 但两个清单都是空的")
			}
		}
		problems = append(problems, dependencyProblems(repoRoot, t)...)
	}
	return problems
}

// dependencyProblems 是依赖表的三条条款（req:task-decomposition#task-depends-on-contract）：
//
//  1. 依赖指向的任务目录不存在         → problem
//  2. 依赖指向的不是同一父下的兄弟     → problem
//  3. 依赖成环（DFS）                  → problem，带环路径
//
// 三条都是「不报错就会静默失效」的形态：`task next` 会忽略坏依赖并告警，
// 于是循环照转、任务照做，只有这里能把脏数据摆到台面上。校验在**活跃树**
// 内进行——归档任务不再参与调度（`ChildrenProgress` 对它们的既有约定不变）。
func dependencyProblems(repoRoot string, t *TaskInfo) []string {
	if len(t.DependsOn) == 0 {
		return nil
	}
	active, _ := IterActiveTasks(disk.TasksDir(repoRoot))
	byName := make(map[string]*TaskInfo, len(active))
	for _, a := range active {
		byName[a.DirName] = a
	}

	var problems []string
	for _, dep := range t.DependsOn {
		dep = strings.TrimSpace(dep)
		if dep == "" {
			continue
		}
		target, ok := byName[dep]
		if !ok {
			problems = append(problems, fmt.Sprintf(
				"依赖指向不存在的任务: %s -> %s（活跃树里找不到该目录）", t.DirName, dep))
			continue
		}
		if target.Parent != t.Parent {
			got := target.Parent
			if got == "" {
				got = "（无父任务）"
			}
			problems = append(problems, fmt.Sprintf(
				"依赖不是同一父下的兄弟: %s -> %s（%s 的父任务是 %s）",
				t.DirName, dep, dep, got))
		}
	}

	// 环用**全树**邻接表算，而不是只看当前任务：环可能由三个任务串成，
	// 从其中任一节点起都该报同一条路径。
	adj := dependencyGraph(byName)
	if cycle := FindDependencyCycle(adj); cycle != nil {
		problems = append(problems, fmt.Sprintf(
			"依赖成环: %s", strings.Join(cycle, " -> ")))
	}
	return problems
}

// dependencyGraph 构造活跃任务的依赖邻接表，只保留**同父且存在**的边。
//
// 悬空边与跨父边各有自己的条款，混进图里只会让环路径出现不存在的节点。
func dependencyGraph(tasks map[string]*TaskInfo) map[string][]string {
	adj := make(map[string][]string, len(tasks))
	for name, t := range tasks {
		deps := make([]string, 0, len(t.DependsOn))
		for _, dep := range t.DependsOn {
			dep = strings.TrimSpace(dep)
			target, ok := tasks[dep]
			if !ok || dep == name || target.Parent != t.Parent {
				continue
			}
			deps = append(deps, dep)
		}
		adj[name] = deps
	}
	return adj
}
