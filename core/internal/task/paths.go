package task

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"specrune/internal/disk"
)

// FindTaskByName 在 tasks 目录下按目录名查找任务（语义对齐上游）：精确匹配优先；
// 否则按 `-<name>` 后缀匹配且必须唯一（ReadDir 顺序即文件系统顺序，静默取首个
// 等于换台机器就选到另一个任务）；名字里带路径分隔符或 `.`/`..` 直接拒绝。
func FindTaskByName(name, tasksDir string) (string, error) {
	if name == "" || tasksDir == "" {
		return "", fmt.Errorf("任务名为空")
	}
	if info, err := os.Stat(tasksDir); err != nil || !info.IsDir() {
		return "", fmt.Errorf("任务目录不存在: %s", tasksDir)
	}
	if strings.ContainsAny(name, `/\`) || name == "." || name == ".." {
		return "", fmt.Errorf("非法任务名: %s", name)
	}

	exact := filepath.Join(tasksDir, name)
	if info, err := os.Stat(exact); err == nil && info.IsDir() {
		return exact, nil
	}

	entries, err := os.ReadDir(tasksDir)
	if err != nil {
		return "", err
	}
	var matches []string
	for _, e := range entries {
		if e.IsDir() && strings.HasSuffix(e.Name(), "-"+name) {
			matches = append(matches, e.Name())
		}
	}
	sort.Strings(matches)
	switch len(matches) {
	case 0:
		return "", fmt.Errorf("在 %s 下找不到任务 %q", tasksDir, name)
	case 1:
		return filepath.Join(tasksDir, matches[0]), nil
	default:
		return "", fmt.Errorf("任务名 %q 有歧义，匹配到多个目录: %s\n  请传完整的任务目录名。",
			name, strings.Join(matches, ", "))
	}
}

// IsWithinTasksDir 判断路径是否是 tasks 目录的直接子目录。比「在 tasks 树内」更严：
// 把已归档任务再归档会在 archive/<YYYY-MM>/ 里再套一层同名子目录。
func IsWithinTasksDir(taskDir, repoRoot string) bool {
	resolved, err := filepath.EvalSymlinks(taskDir)
	if err != nil {
		resolved = filepath.Clean(taskDir)
	}
	tasksResolved, err := filepath.EvalSymlinks(disk.TasksDir(repoRoot))
	if err != nil {
		tasksResolved = filepath.Clean(disk.TasksDir(repoRoot))
	}
	if disk.NormForCompare(filepath.Dir(resolved)) != disk.NormForCompare(tasksResolved) {
		return false
	}
	return filepath.Base(resolved) != disk.DirArchive
}

// ResolveTaskDir 把任务引用解析为 tasks 目录内的绝对路径，是所有接受任务目录参数的
// 命令的唯一收敛点：候选路径解析符号链接后必须严格落在 `.specrune/tasks/` 之内，
// 越界引用、tasks 目录自身都在这里被拒。基准取 tasks 目录的真实位置，因此
// `.specrune` 指向外部共享存储（上游 #567）时依然工作。
func ResolveTaskDir(target, repoRoot string) (string, error) {
	if strings.TrimSpace(target) == "" {
		return "", fmt.Errorf("任务目录不能为空")
	}
	normalized := strings.ReplaceAll(target, "\\", "/")
	for strings.HasPrefix(normalized, "./") {
		normalized = normalized[2:]
	}

	tasksDir := disk.TasksDir(repoRoot)

	var candidate string
	switch {
	case filepath.IsAbs(target):
		candidate = target
	case strings.Contains(normalized, "/") || strings.HasPrefix(normalized, disk.DirWorkflow):
		candidate = filepath.Join(repoRoot, filepath.FromSlash(normalized))
	default:
		found, err := FindTaskByName(target, tasksDir)
		if err != nil {
			return "", err
		}
		candidate = found
	}

	rootResolved, err := filepath.EvalSymlinks(repoRoot)
	if err != nil {
		rootResolved = repoRoot
	}
	resolved, err := filepath.EvalSymlinks(candidate)
	if err != nil {
		// 不存在也放行（预检、尚未创建的路径），退化为字面路径。基准
		// 换到 rootResolved：root 前缀含符号链接时（如 macOS 的 /var）
		// 字面 candidate 与解析后的 tasksResolved 分家，仓库内目录会
		// 被误报成「不在 tasks 之内」（ResolveTaskRef 同病）。
		resolved = filepath.Clean(candidate)
		if rest, ok := strings.CutPrefix(candidate, repoRoot+string(filepath.Separator)); ok {
			resolved = filepath.Join(rootResolved, rest)
		}
	}
	tasksLexical := disk.TasksDir(rootResolved)
	tasksResolved, err := filepath.EvalSymlinks(tasksLexical)
	if err != nil {
		tasksResolved = filepath.Clean(tasksLexical)
	}

	if disk.NormForCompare(resolved) == disk.NormForCompare(tasksResolved) {
		return "", fmt.Errorf("拒绝使用 %q：%s 是任务目录本身，不是一个任务", target, tasksResolved)
	}
	if !disk.Within(resolved, tasksResolved) {
		return "", fmt.Errorf("拒绝使用 %q：%s 不在 %s 之内", target, resolved, tasksResolved)
	}

	// 用 tasks 目录的词法形式拼回而非 resolved：`.specrune` 可能软链到仓库外，
	// 此时 resolved 位于仓库外，调用方转仓库相对引用时会被拒。
	rel, err := filepath.Rel(tasksResolved, resolved)
	if err != nil {
		return "", err
	}
	return filepath.Join(tasksLexical, rel), nil
}

// ArchiveDestinationFor 返回任务将被归档到的路径
// `<tasks>/archive/<YYYY-MM>/<name>`。
func ArchiveDestinationFor(taskDir string) string {
	return filepath.Join(filepath.Dir(taskDir), disk.DirArchive, disk.ArchiveMonth(), filepath.Base(taskDir))
}

// RefsMatch 比较两个任务引用是否指向同一个目录。
//
// 先尝试路径比较（能吸收 `./` 与符号链接差异），失败再退化为字符串比较
// ——rename 场景下会有一侧不存在，路径解析不出来。
func RefsMatch(left, right, repoRoot string) bool {
	if left == "" || right == "" {
		return false
	}
	lp, lerr := disk.ResolveTaskRef(left, repoRoot)
	rp, rerr := disk.ResolveTaskRef(right, repoRoot)
	if lerr == nil && rerr == nil {
		return sameFileish(lp, rp)
	}
	return disk.NormalizeTaskRef(left) == disk.NormalizeTaskRef(right)
}

func sameFileish(a, b string) bool {
	if a == b {
		return true
	}
	ra, ea := filepath.EvalSymlinks(a)
	rb, eb := filepath.EvalSymlinks(b)
	if ea == nil && eb == nil {
		return ra == rb
	}
	return false
}

// CanonicalTaskRef 把任务引用规范成仓库内相对 POSIX 路径。
//
// 与 RelativeTaskRef 的区别是**要求目录真实存在**：它要经过文件系统解析，
// 因此一个已被移走的目录会返回错误。这正是我们想要的——会话指针里存的
// 必须是当前有效的引用；存储一个指向已消失目录的绝对路径，就是让那个
// 坏指针在之后的每一轮里被重放。
func CanonicalTaskRef(taskRef, repoRoot string) (string, error) {
	norm := disk.NormalizeTaskRef(taskRef)
	if norm == "" {
		return "", fmt.Errorf("任务引用为空")
	}
	full, err := disk.ResolveTaskRef(norm, repoRoot)
	if err != nil {
		return "", err
	}
	if info, serr := os.Stat(full); serr != nil || !info.IsDir() {
		return "", fmt.Errorf("任务目录不存在: %s", taskRef)
	}
	rel, err := disk.RelWithin(full, repoRoot)
	if err != nil {
		// ResolveTaskRef 已经拒绝了一切越界引用，理论上到不了这里。
		// 到了也不能退化成绝对路径——那条退化路径正是「越界引用写进
		// 会话指针」的成因。
		return "", err
	}
	return rel, nil
}

// RelativeTaskRef 返回仓库内相对 POSIX 引用；**不要求路径存在**。
//
// rename 需要同时命名移动的两侧，而其中一侧必然已经不存在。
func RelativeTaskRef(taskRef, repoRoot string) string {
	norm := disk.NormalizeTaskRef(taskRef)
	if norm == "" {
		return ""
	}
	if !filepath.IsAbs(norm) {
		return norm
	}
	if rel, err := disk.RelWithin(norm, repoRoot); err == nil {
		return rel
	}
	// `.specrune` 是指向外部的符号链接时，它的真实位置是第二个合理基准；
	// 落在两个基准之外的引用一律拒绝，而不是存成绝对路径。
	workflowReal := disk.WorkflowDir(repoRoot)
	if w, err := filepath.EvalSymlinks(workflowReal); err == nil {
		workflowReal = w
	}
	resolved := norm
	if r, err := filepath.EvalSymlinks(norm); err == nil {
		resolved = r
	}
	rel, err := filepath.Rel(workflowReal, resolved)
	if err != nil || strings.HasPrefix(rel, "..") {
		return ""
	}
	return filepath.ToSlash(filepath.Join(disk.DirWorkflow, rel))
}

// CanonicalTaskRefOrRaw 尽量把绝对路径转成仓库相对引用；失败时原样返回。
func CanonicalTaskRefOrRaw(taskDir, repoRoot string) string {
	if ref, err := CanonicalTaskRef(taskDir, repoRoot); err == nil {
		return ref
	}
	return filepath.ToSlash(taskDir)
}
