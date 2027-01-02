package specrune

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"specrune/internal/disk"
)

// renameIdentityFields 是 task.json 里承载任务自身 slug 的字段。
//
// 目录名也承载 slug（带创建日期前缀）；其他任何地方（别的任务里的
// parent / children / subtasks、jsonl 路径）存的都是**完整目录名**。
var renameIdentityFields = []string{"id", "name"}

var jsonlNames = []string{disk.FileImplementJL, disk.FileCheckJL}

// splitDatePrefix 把 `MM-DD-slug` 拆成 `("MM-DD", "slug")`。
//
// 没有可信日期前缀时返回 `("", dirName)`，于是手工造的无前缀目录名
// 会被重命名成裸 slug。
func splitDatePrefix(dirName string) (string, string) {
	m := taskDirNameRe.FindStringSubmatch(dirName)
	if m != nil {
		mm, ok1 := parseIntSafe(m[1])
		dd, ok2 := parseIntSafe(m[2])
		if ok1 && ok2 && mm >= 1 && mm <= 12 && dd >= 1 && dd <= 31 {
			return m[1] + "-" + m[2], m[3]
		}
	}
	return "", dirName
}

// validateRenameSlug 返回要重命名到的 slug 主体。
//
// 与 create 的 `--slug` 处理保持一致：不含路径分隔符或 `..`（slug 会被拼
// 进目录名），粘进来的日期前缀被规范化去掉而不是叠成两遍——但重命名保留
// 任务**原本的**创建日期，不是今天。
func validateRenameSlug(slug, datePrefix string) (string, []string, error) {
	if strings.TrimSpace(slug) == "" {
		return "", nil, fmt.Errorf("必须提供新的 slug")
	}
	if strings.ContainsAny(slug, `/\`) || strings.Contains(slug, "..") {
		return "", nil, fmt.Errorf("<new-slug> 必须是普通名字，不能含路径分隔符或 '..': %s", slug)
	}
	prefix, body := splitDatePrefix(slug)
	if prefix == "" {
		return slug, nil, nil
	}
	if prefix == datePrefix {
		return body, []string{fmt.Sprintf("<new-slug> 不应含 MM-DD 前缀，已规范化为 %q", body)}, nil
	}
	return "", nil, fmt.Errorf("<new-slug> 以日期前缀 (%s-) 开头，但重命名保留任务自身的创建日期 (%s)。\n"+
		"  只传 slug 主体，例如 %s", prefix, datePrefix, body)
}

// jsonlRewrite 是一条待写入的 jsonl 内容。
type jsonlRewrite struct {
	Path    string
	Lines   []int
	Content string
}

// planJSONLRewrites 规划指向旧任务目录下的上下文条目重写。
//
// 匹配 `<旧路径>/` 而不是裸路径，这样「名字只是以它开头」的兄弟任务
// 不会被卷进重写。
func planJSONLRewrites(taskDir, oldRel, newRel string) ([]jsonlRewrite, error) {
	needle := oldRel + "/"
	replacement := newRel + "/"
	var out []jsonlRewrite

	for _, name := range jsonlNames {
		path := filepath.Join(taskDir, name)
		raw, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		lines := strings.SplitAfter(string(raw), "\n")
		var changed []int
		for i, line := range lines {
			if strings.Contains(line, needle) {
				lines[i] = strings.ReplaceAll(line, needle, replacement)
				changed = append(changed, i+1)
			}
		}
		if len(changed) > 0 {
			out = append(out, jsonlRewrite{Path: path, Lines: changed, Content: strings.Join(lines, "")})
		}
	}
	return out, nil
}

// backrefChange 是另一个任务里需要改写的引用。
type backrefChange struct {
	Path   string
	Data   map[string]any
	Labels []string
}

// planBackrefs 规划其他活跃任务里的反向引用改写。
//
// `subtasks` 是 `children` 的历史拼法，老 task.json 里仍然带着，两个列表
// 都要重写。
//
// `depends_on` 必须进同一个循环：它存的是**完整目录名**（与 parent/children
// 同一约定），漏掉它，重命名后依赖会静默悬空——`task validate` 报「依赖不存在」，
// 而没有任何东西提示是重命名造成的（req:task-decomposition#task-depends-on-contract）。
func planBackrefs(tasksDir, taskDir, oldName, newName string) ([]backrefChange, []string) {
	var changes []backrefChange
	var unreadable []string

	entries, err := os.ReadDir(tasksDir)
	if err != nil {
		return nil, nil
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() && e.Name() != disk.DirArchive {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)

	for _, name := range names {
		candidate := filepath.Join(tasksDir, name)
		if disk.NormForCompare(candidate) == disk.NormForCompare(taskDir) {
			continue
		}
		jsonPath := filepath.Join(candidate, disk.FileTaskJSON)
		if !disk.FileExists(jsonPath) {
			continue
		}
		data, err := disk.ReadJSONMap(jsonPath)
		if err != nil {
			unreadable = append(unreadable, jsonPath)
			continue
		}

		var labels []string
		if str(data["parent"]) == oldName {
			data["parent"] = newName
			labels = append(labels, "parent")
		}
		for _, field := range []string{"children", "subtasks", "depends_on"} {
			values, ok := data[field].([]any)
			if !ok {
				continue
			}
			for i, v := range values {
				if s, ok := v.(string); ok && s == oldName {
					values[i] = newName
					labels = append(labels, fmt.Sprintf("%s[%d]", field, i))
				}
			}
		}
		if len(labels) > 0 {
			changes = append(changes, backrefChange{Path: jsonPath, Data: data, Labels: labels})
		}
	}
	return changes, unreadable
}

// ReportedRef 是旧任务名在 `.specrune/` 下其他位置的残留提及。
type ReportedRef struct {
	Path string
	Line int
}

// planReportedRefs 找出 `.specrune/` 下其他地方对旧任务名的残留提及。
//
// 这些只**报告**、绝不改写：journal 条目与工作流正文是在自由文本里引用
// 任务的，在那里盲替换就是把一次重命名变成一份没人要的 diff。
// 边界锚定的模式让「只是包含它的更长任务名」不被卷进来。
//
// 运行时会话指针被排除：它们不是自由文本，而且它们**会**被改写
// ——见 RepointTaskInSessions。把它们列在这里说「未改写」，
// 是对「唯一一个真会破坏下一条命令的文件」的错误陈述。
func planReportedRefs(repoRoot, taskDir string, rewritten map[string]bool, oldName string) []ReportedRef {
	// 边界锚定用非捕获组改写：Go 的 RE2 没有 lookbehind/lookahead（上游
	// Python re 有——这是移植陷阱），照搬写法 Compile 当场 panic，任何
	// rename 都过不去。MatchString 是布尔判定，边界字符并入匹配不改变
	// 接受/拒绝结果。
	pattern := regexp.MustCompile(
		`(?:^|[^0-9A-Za-z_-])` + regexp.QuoteMeta(oldName) + `(?:[^0-9A-Za-z_-]|$)`)

	workflowDir := disk.WorkflowDir(repoRoot)
	if info, err := os.Stat(workflowDir); err != nil || !info.IsDir() {
		return nil
	}
	sessionsDir := disk.SessionsDir(repoRoot)

	var hits []ReportedRef
	_ = filepath.Walk(workflowDir, func(path string, info os.FileInfo, err error) error {
		if err != nil || info == nil {
			return nil
		}
		if info.IsDir() {
			base := filepath.Base(path)
			if base == "__pycache__" || strings.HasPrefix(base, ".backup-") {
				return filepath.SkipDir
			}
			return nil
		}
		if rewritten[path] {
			return nil
		}
		if disk.NormForCompare(path) == disk.NormForCompare(taskDir) || disk.Within(path, taskDir) {
			return nil
		}
		if disk.NormForCompare(filepath.Dir(path)) == disk.NormForCompare(sessionsDir) {
			return nil
		}
		raw, readErr := os.ReadFile(path)
		if readErr != nil {
			return nil
		}
		for i, line := range strings.Split(string(raw), "\n") {
			if pattern.MatchString(line) {
				hits = append(hits, ReportedRef{Path: path, Line: i + 1})
			}
		}
		return nil
	})
	sort.Slice(hits, func(i, j int) bool {
		if hits[i].Path == hits[j].Path {
			return hits[i].Line < hits[j].Line
		}
		return hits[i].Path < hits[j].Path
	})
	return hits
}

// RenameParams 是重命名输入。
type RenameParams struct {
	Ref string
	// NewSlug 是新的 slug（不含日期前缀）
	NewSlug string
	// DryRun 只打印变更集，不写任何东西
	DryRun bool
}

// RenameResult 是重命名结果。
type RenameResult struct {
	OldName       string
	NewName       string
	OldRel        string
	NewRel        string
	Identity      [][3]string // (字段, 旧值, 新值)
	JSONL         []string    // 被重写的 jsonl 路径
	Backrefs      []string    // 被重写的其他 task.json 路径
	Reported      []ReportedRef
	Unreadable    []string
	Applied       bool
	Warnings      []string
	SessionsMoved int
}

// RenameTask 重命名任务并同步所有引用。
//
// 目录移动**放在最后**是有意的：它之前的每一步都是在原地的编辑，重跑一遍
// 同一条命令会被重新计算为「已完成」，所以中途中断留下的树，同一条命令
// 能把它跑完；先移动则会留下一个旧名字无法解析、剩余编辑只能手工做的局面。
func RenameTask(repoRoot string, p RenameParams) (*RenameResult, error) {
	taskDir, err := ResolveTaskDir(p.Ref, repoRoot)
	if err != nil {
		return nil, err
	}
	if info, err := os.Stat(taskDir); err != nil || !info.IsDir() {
		return nil, fmt.Errorf("找不到任务: %s", p.Ref)
	}
	if !IsWithinTasksDir(taskDir, repoRoot) {
		return nil, fmt.Errorf("拒绝重命名 %q：只有 .specrune/tasks/ 下的活跃任务可以被重命名", p.Ref)
	}

	oldName := filepath.Base(taskDir)
	datePrefix, _ := splitDatePrefix(oldName)

	newSlug, warns, err := validateRenameSlug(p.NewSlug, datePrefix)
	if err != nil {
		return nil, err
	}
	newName := newSlug
	if datePrefix != "" {
		newName = datePrefix + "-" + newSlug
	}
	if newName == oldName {
		return nil, fmt.Errorf("新 slug 与当前一致: %s", newName)
	}

	tasksDir := disk.TasksDir(repoRoot)
	newDir := filepath.Join(tasksDir, newName)
	if _, err := os.Stat(newDir); err == nil {
		return nil, fmt.Errorf("目标目录已存在: %s", repoRel(newDir, repoRoot))
	}

	oldRel := repoRel(taskDir, repoRoot)
	newRel := repoRel(newDir, repoRoot)
	taskJSON := filepath.Join(taskDir, disk.FileTaskJSON)

	res := &RenameResult{
		OldName:  oldName,
		NewName:  newName,
		OldRel:   oldRel,
		NewRel:   newRel,
		Warnings: warns,
	}

	taskData, err := disk.ReadJSONMap(taskJSON)
	if err != nil {
		return nil, fmt.Errorf("读取 %s 失败: %w", taskJSON, err)
	}
	for _, field := range renameIdentityFields {
		if cur, ok := taskData[field]; ok && cur != nil && str(cur) != newSlug {
			res.Identity = append(res.Identity, [3]string{field, str(cur), newSlug})
		}
	}

	jsonlPlans, err := planJSONLRewrites(taskDir, oldRel, newRel)
	if err != nil {
		return nil, err
	}
	backrefs, unreadable := planBackrefs(tasksDir, taskDir, oldName, newName)
	res.Unreadable = unreadable

	rewritten := map[string]bool{}
	for _, j := range jsonlPlans {
		rewritten[j.Path] = true
		res.JSONL = append(res.JSONL, repoRel(j.Path, repoRoot))
	}
	for _, b := range backrefs {
		rewritten[b.Path] = true
		res.Backrefs = append(res.Backrefs, repoRel(b.Path, repoRoot))
	}
	res.Reported = planReportedRefs(repoRoot, taskDir, rewritten, oldName)

	if p.DryRun {
		return res, nil
	}

	// 1. task.json 的身份字段
	if len(res.Identity) > 0 {
		for _, f := range res.Identity {
			taskData[f[0]] = f[2]
		}
		if err := WriteTaskJSON(taskJSON, taskData); err != nil {
			return nil, fmt.Errorf("写入 %s 失败: %w\n  未做任何重命名。", taskJSON, err)
		}
	}

	// 2. jsonl 里的路径
	for _, j := range jsonlPlans {
		if err := disk.WriteTextHostNewline(j.Path, j.Content, 0o644); err != nil {
			return nil, renameInterrupted(res, fmt.Errorf("写入 %s 失败: %w", repoRel(j.Path, repoRoot), err))
		}
	}

	// 3. 其他任务里的反向引用
	for _, b := range backrefs {
		if err := WriteTaskJSON(b.Path, b.Data); err != nil {
			return nil, renameInterrupted(res, fmt.Errorf("写入 %s 失败: %w", repoRel(b.Path, repoRoot), err))
		}
	}

	// 4. 移动目录
	if err := os.Rename(taskDir, newDir); err != nil {
		if mvErr := moveDir(taskDir, newDir); mvErr != nil {
			return nil, renameInterrupted(res, fmt.Errorf("移动 %s -> %s 失败: %w", oldRel, newRel, mvErr))
		}
	}

	// 5. 最后，且在移动之后：指向旧路径的会话指针现在会解析到一个不存在的
	//    目录，于是 `current` 会报告任务已失效、上下文钩子什么都注入不了，
	//    直到用户重新 start。归档清掉这些指针是因为任务要离开；重命名则是
	//    移动它们，因为任务仍然是正在被推进的那一个。
	res.SessionsMoved = RepointTaskInSessions(repoRoot, oldRel, newRel)
	res.Applied = true
	return res, nil
}

func renameInterrupted(res *RenameResult, cause error) error {
	return fmt.Errorf("%w\n"+
		"  重命名被中断。已完成的改动是幂等的：重跑同一条 rename 命令即可把它跑完。\n"+
		"  当前状态: %s -> %s（磁盘上可能尚未移动）", cause, res.OldName, res.NewName)
}
