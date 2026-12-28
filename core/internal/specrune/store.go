package specrune

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
)

// BlankChars 是判定 title / description 是否为空时要剔除的字符集合。
//
// 取 Python str.strip() 与 ECMAScript String.trim() 的并集：Python 剥 U+0085/U+001C-U+001F
// 而 JS 不剥，JS 剥 U+FEFF 而 Python 不剥；取并集才能保证在这里被接受的字符串不会被
// 另一侧 trim 成空标题。
const BlankChars = "\t\n\v\f\r\x1c\x1d\x1e\x1f \u0085\u00a0\u1680" +
	"\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a" +
	"\u2028\u2029\u202f\u205f\u3000\ufeff"

// StripBlank 剥离首尾的空白类字符。
func StripBlank(v string) string { return strings.Trim(v, BlankChars) }

// PyBlankChars 是 Python str.strip() 会剥离的字符集合，唯一差别是不含 U+FEFF。
// 需要与 Python 产物逐字节比对的地方（workflow.md 章节切分）必须用这一份。
const PyBlankChars = "\t\n\v\f\r\x1c\x1d\x1e\x1f \u0085\u00a0\u1680" +
	"\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a" +
	"\u2028\u2029\u202f\u205f\u3000"

// taskFieldOrder 是 task.json 的字段输出顺序，与上游构造字面量的顺序一致，
// 使两个实现的产物可以直接 diff。
//
// depends_on / decompose_reason 由「复杂任务拆分机制」新增（req:task-decomposition#task-decomposition-keys）：
// 前者是兄弟任务依赖（元素为完整目录名，与 parent/children 同一约定），后者是「不拆的理由」。
// 两者都只在有值时写入，老仓库缺键读成空值——白名单登记是为了让它们按固定位置落盘，
// 而不是被当成未知字段排到末尾（req:core/disk-format#task-json-keys）。
var taskFieldOrder = []string{
	"id", "name", "title", "description", "status", "dev_type", "scope",
	"package", "priority", "creator", "assignee", "createdAt", "completedAt",
	"branch", "base_branch", "worktree_path", "commit", "pr_url", "subtasks",
	"children", "parent", "depends_on", "decompose_reason", "relatedFiles", "notes", "meta",
}

func isKnownTaskField(key string) bool {
	return slices.Contains(taskFieldOrder, key)
}

// MarshalTaskJSON 按上游格式序列化 task.json：indent=2、不转义非 ASCII、无结尾换行。
// 未知字段不丢弃，排序后追加在已知字段之后，避免本实现成为「写入即降级」的工具。
func MarshalTaskJSON(data map[string]any) ([]byte, error) {
	var buf bytes.Buffer
	buf.WriteString("{\n")
	written := 0

	emit := func(key string) error {
		raw, ok := data[key]
		if !ok {
			return nil
		}
		enc, err := json.MarshalIndent(raw, "", "  ")
		if err != nil {
			return fmt.Errorf("序列化 task.json 字段 %q 失败: %w", key, err)
		}
		if written > 0 {
			buf.WriteString(",\n")
		}
		keyJSON, _ := json.Marshal(key)
		buf.WriteString("  ")
		buf.Write(keyJSON)
		buf.WriteString(": ")
		buf.WriteString(indentBlock(string(enc), 2))
		written++
		return nil
	}

	for _, key := range taskFieldOrder {
		if err := emit(key); err != nil {
			return nil, err
		}
	}
	var rest []string
	for key := range data {
		if !isKnownTaskField(key) {
			rest = append(rest, key)
		}
	}
	sort.Strings(rest)
	for _, key := range rest {
		if err := emit(key); err != nil {
			return nil, err
		}
	}

	if written == 0 {
		buf.WriteString("}")
		return buf.Bytes(), nil
	}
	buf.WriteString("\n}")
	return buf.Bytes(), nil
}

// indentBlock 把多行 JSON 的续行缩进 n 个空格，使其与「键在同一行开始」的
// 排版对齐。
func indentBlock(s string, n int) string {
	lines := strings.Split(s, "\n")
	if len(lines) == 1 {
		return s
	}
	pad := strings.Repeat(" ", n)
	for i := 1; i < len(lines); i++ {
		lines[i] = pad + lines[i]
	}
	return strings.Join(lines, "\n")
}

// WriteTaskJSON 以原子方式写入 task.json。走 Python 文本模式的行终止符语义
// （Windows 上落 CRLF）；键序、缩进与无结尾换行由 MarshalTaskJSON 保证。
func WriteTaskJSON(path string, data map[string]any) error {
	enc, err := MarshalTaskJSON(data)
	if err != nil {
		return err
	}
	return WriteTextHostNewline(path, string(enc), 0o644)
}

// SubagentConfigDirs 是「会消费 jsonl 清单」的平台配置目录。不在此列的平台
// （Kilo / Antigravity）通过 skill 加载规范。
//
// 判据只看目录存在，不看 dispatch 配置：`.codex` 在 inline 模式下仍由主会话
// 按 manifest 规划上下文，任务创建时照常生成 implement.jsonl / check.jsonl。
var SubagentConfigDirs = []string{
	".codex", // Codex
	".cursor",
	".kiro",
	".gemini",
	".opencode",
	".qoder",
	".codebuddy",
	".factory", // Factory Droid
	".github/copilot",
	".pi",        // Pi Agent
	".trae",      // Trae IDE
	".omp",       // Oh My Pi
	".kimi-code", // Kimi Code
}

// HasSubagentPlatform 判断仓库是否配置了子代理平台。
//
// dispatch.mode 不影响本判定：inline 只是不派子代理，jsonl 清单仍是规划与
// 交接的载体。
func HasSubagentPlatform(repoRoot string) bool {
	for _, d := range SubagentConfigDirs {
		if info, err := os.Stat(filepath.Join(repoRoot, filepath.FromSlash(d))); err == nil && info.IsDir() {
			return true
		}
	}
	return false
}

var taskDirNameRe = regexp.MustCompile(`^(\d{2})-(\d{2})-(.+)$`)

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
	tasksResolved, err := filepath.EvalSymlinks(TasksDir(repoRoot))
	if err != nil {
		tasksResolved = filepath.Clean(TasksDir(repoRoot))
	}
	if normForCompare(filepath.Dir(resolved)) != normForCompare(tasksResolved) {
		return false
	}
	return filepath.Base(resolved) != DirArchive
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

	tasksDir := TasksDir(repoRoot)

	var candidate string
	switch {
	case filepath.IsAbs(target):
		candidate = target
	case strings.Contains(normalized, "/") || strings.HasPrefix(normalized, DirWorkflow):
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
	tasksLexical := TasksDir(rootResolved)
	tasksResolved, err := filepath.EvalSymlinks(tasksLexical)
	if err != nil {
		tasksResolved = filepath.Clean(tasksLexical)
	}

	if normForCompare(resolved) == normForCompare(tasksResolved) {
		return "", fmt.Errorf("拒绝使用 %q：%s 是任务目录本身，不是一个任务", target, tasksResolved)
	}
	if !within(resolved, tasksResolved) {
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
	return filepath.Join(filepath.Dir(taskDir), DirArchive, ArchiveMonth(), filepath.Base(taskDir))
}

// CuratedEntryCount 统计 jsonl 清单里的真实条目数。第二个返回值表示文件是否存在：
// create 只在子代理平台上播种清单，文件不存在意味着没有子代理会读它，调用方不应据此拦人。
func CuratedEntryCount(path string) (count int, exists bool) {
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return 0, false
	}
	rows, err := ReadContextFile(path)
	if err != nil {
		return 0, true
	}
	return len(RealEntries(rows)), true
}

// CreateParams 是创建任务的输入。
type CreateParams struct {
	Title       string
	Description string
	// Slug 必填：任务目录名的主体（ASCII 字母/数字/连字符），不做标题推导（req:task-lifecycle#task-create-slug-required）
	Slug     string
	Assignee string
	Priority string
	// Parent 是父任务的目录名或引用
	Parent string
	// DependsOn 是本任务依赖的兄弟任务（目录名或引用），建任务时一次写完依赖表
	// （req:task-decomposition#task-depends-on-contract）。解析与校验发生在任何写入之前。
	DependsOn []string
	// Package 仅多仓库模式生效
	Package    string
	BaseBranch string
	// Meta 是用户自定义元数据（扁平字符串键值）
	Meta map[string]string
	// Force 允许覆盖已存在任务的 task.json
	Force bool
	// NoStart 跳过自动绑定当前会话
	NoStart bool
	// ContextKey / Platform 用于自动绑定（由调用方解析后传入）
	ContextKey string
	Platform   string
}

// CreateResult 是创建结果。
type CreateResult struct {
	DirName    string
	TaskDir    string
	TaskRef    string // .specrune/tasks/<MM-DD-slug>
	CreatedDir bool
	CreatedJL  bool
	Online     bool // 在线追踪模式：未生成 prd.md，正文在远端 issue
	Activated  bool
	Warnings   []string
}

// 供测试在创建目录后的 Git 查询期间模拟另一命令移动目录。
var createTaskBranch = CurrentBranchName

// CreateTask 创建任务，返回仓库相对引用。
//
// 所有校验都在任何写入之前（与上游一致）：被拒绝的创建必须让工作树保持原样，
// 否则一次失败的请求会留下需要人工清理的半成品。
func CreateTask(repoRoot string, p CreateParams) (*CreateResult, error) {
	title := StripBlank(p.Title)
	if title == "" {
		return nil, fmt.Errorf("标题不能为空（纯空白不算）。\n" +
			"  在这里拦住，代价是重敲一次命令。")
	}
	description := StripBlank(p.Description)
	if description == "" {
		return nil, fmt.Errorf("描述不能为空（纯空白不算）。\n" +
			"  传 --description \"<这个任务交付什么>\"。")
	}

	cfg, err := LoadConfig(repoRoot)
	if err != nil {
		return nil, err
	}

	// 在线模式：正文权威在远端 issue，本地只留身份文件（task.json + 两个清单）。
	// 这里只决定「不写 prd.md」，建 issue 由 CLI 层做——store 不认识网络。
	online := false
	if ext, ok := cfg.ExternalTracker(); ok && ext.IsOnline() {
		online = true
	}

	pkg := strings.TrimSpace(p.Package)
	var warnings []string
	if !cfg.IsMonorepo() {
		if pkg != "" {
			warnings = append(warnings, "单仓库项目：--package 已忽略")
		}
		pkg = ""
	} else if pkg != "" {
		if _, ok := cfg.Packages()[pkg]; !ok {
			avail := make([]string, 0)
			for name := range cfg.Packages() {
				avail = append(avail, name)
			}
			sort.Strings(avail)
			list := "(无)"
			if len(avail) > 0 {
				list = strings.Join(avail, ", ")
			}
			return nil, fmt.Errorf("未知的包 %q。可选：%s", pkg, list)
		}
	} else {
		pkg = cfg.DefaultPackage()
	}

	assignee := strings.TrimSpace(p.Assignee)
	if assignee == "" {
		assignee = Developer(repoRoot)
	}
	if assignee == "" {
		return nil, fmt.Errorf("没有设置开发者身份。\n" + DeveloperHint)
	}

	creator := Developer(repoRoot)
	if creator == "" {
		creator = assignee
	}

	slug := strings.TrimSpace(p.Slug)
	if slug == "" {
		return nil, fmt.Errorf("缺少 --slug（必填；标题不用于推导，非 ASCII 标题推导会得到空目录名）。\n" +
			"  传 ASCII 字母/数字/连字符的主体，例如 --slug rate-limit。")
	}
	if strings.ContainsAny(slug, `/\`) || strings.Contains(slug, "..") {
		return nil, fmt.Errorf("--slug 必须是普通名字，不能含路径分隔符或 '..': %s", slug)
	}

	datePrefix := DatePrefix()
	// 防「把完整任务目录名粘进 --slug」，否则会得到 MM-DD-MM-DD-slug（上游 #377）
	if m := taskDirNameRe.FindStringSubmatch(slug); m != nil {
		mm, _ := parseIntSafe(m[1])
		dd, _ := parseIntSafe(m[2])
		if mm >= 1 && mm <= 12 && dd >= 1 && dd <= 31 {
			gotPrefix := m[1] + "-" + m[2]
			if gotPrefix == datePrefix {
				slug = m[3]
				warnings = append(warnings,
					fmt.Sprintf("--slug 不应含 MM-DD 前缀，已规范化为 %q", slug))
			} else {
				return nil, fmt.Errorf("--slug 以日期前缀 (%s-) 开头，但 create 始终使用今天的日期 (%s)。\n"+
					"  只传 slug 主体，例如 --slug %s", gotPrefix, datePrefix, m[3])
			}
		}
	}

	// 父任务在任何写入之前解析：失败即失败的请求，不能留下「看起来成功了」的半成品关系。
	var parentDir string
	var parentData map[string]any
	if strings.TrimSpace(p.Parent) != "" {
		pd, err := ResolveTaskDir(p.Parent, repoRoot)
		if err != nil {
			return nil, fmt.Errorf("父任务无法解析: %s\n  未创建任何任务。请传一个已存在的任务目录。", p.Parent)
		}
		parentJSON := filepath.Join(pd, FileTaskJSON)
		if !fileExists(parentJSON) {
			return nil, fmt.Errorf("父任务的 task.json 不存在: %s\n  未创建任何任务。", p.Parent)
		}
		data, err := ReadJSONMap(parentJSON)
		if err != nil {
			return nil, fmt.Errorf("父任务 task.json 读取失败: %w\n  未创建任何任务。请先修好它再重试。", err)
		}
		parentDir, parentData = pd, data
	}

	// 依赖同样在任何写入之前解析：依赖表是「先后」的唯一表达，写错了要人工比对
	// 两个 task.json 才能发现（req:task-decomposition#task-depends-on-contract）。
	dependsOn, err := resolveCreateDependsOn(p.DependsOn, parentDir, repoRoot)
	if err != nil {
		return nil, err
	}

	if err := EnsureTasksDir(repoRoot); err != nil {
		return nil, err
	}

	dirName := datePrefix + "-" + slug
	taskDir := filepath.Join(TasksDir(repoRoot), dirName)
	taskJSON := filepath.Join(taskDir, FileTaskJSON)

	// 归档同名冲突检查：在任何变更之前
	if archived := findArchivedByName(TasksDir(repoRoot), dirName); archived != "" {
		return nil, fmt.Errorf("该任务已归档: %s\n  归档位置: %s\n  若要新建任务，请换一个 slug。",
			dirName, repoRel(archived, repoRoot))
	}

	createdDir := true
	if info, err := os.Stat(taskDir); err == nil && info.IsDir() {
		if !p.Force {
			return nil, fmt.Errorf("任务已存在: %s\n  已存在位置: %s\n  请换一个 --slug，或传 --force 覆盖其 task.json。",
				dirName, repoRel(taskDir, repoRoot))
		}
		warnings = append(warnings,
			fmt.Sprintf("--force：正在覆盖已存在任务的 task.json: %s", dirName))
		createdDir = false
	} else {
		if err := os.MkdirAll(taskDir, 0o755); err != nil {
			return nil, err
		}
	}

	original, err := taskDirectoryInfo(taskDir)
	if err != nil {
		return nil, err
	}
	today := Today()

	// 记录 PR 目标分支。优先用仓库真实默认分支（origin/HEAD），
	// 这样从特性分支建的任务不会把自己的分支写成 PR 目标。
	currentBranch := createTaskBranch(repoRoot)
	if currentBranch == "" {
		currentBranch = "main"
	}
	baseBranch := strings.TrimSpace(p.BaseBranch)
	if baseBranch == "" {
		if resolved := DefaultBranch(repoRoot); resolved != "" {
			baseBranch = resolved
		} else {
			baseBranch = currentBranch
			warnings = append(warnings, fmt.Sprintf(
				"无法解析仓库默认分支（未配置远端、离线等）；base_branch 暂记为当前分支 %q。传 --base-branch 可覆盖。",
				baseBranch))
		}
	}

	meta := map[string]string{}
	maps.Copy(meta, p.Meta)

	taskData := map[string]any{
		"id":            slug,
		"name":          slug,
		"title":         p.Title,
		"description":   description,
		"status":        StatusPlanning,
		"dev_type":      nil,
		"scope":         nil,
		"package":       nilIfEmpty(pkg),
		"priority":      priorityOrDefault(p.Priority),
		"creator":       creator,
		"assignee":      assignee,
		"createdAt":     today,
		"completedAt":   nil,
		"branch":        nil,
		"base_branch":   baseBranch,
		"worktree_path": nil,
		"commit":        nil,
		"pr_url":        nil,
		"subtasks":      []any{},
		"children":      []any{},
		"parent":        nil,
		"relatedFiles":  []any{},
		"notes":         "",
		"meta":          toAnyMap(meta),
	}

	// depends_on 只在有依赖时落键：空数组没有任何信息，却会让每个新 task.json
	// 多出一行，老仓库与新建任务的可读差异平白拉开。读侧两种形态都视为「无依赖」。
	if len(dependsOn) > 0 {
		taskData["depends_on"] = refsToAny(dependsOn)
	}

	// 分支查询可能访问远端。查询期间被替换的目录不属于本次创建。
	if current, err := os.Stat(taskDir); err != nil || !os.SameFile(original, current) {
		return nil, fmt.Errorf("任务目录已变更: %s", taskDir)
	}
	if err := WriteTaskJSON(taskJSON, taskData); err != nil {
		if createdDir {
			_ = os.Remove(taskDir)
		}
		return nil, fmt.Errorf("写入 task.json 失败: %w\n  未创建任何任务: %s", err, dirName)
	}

	prdPath := filepath.Join(taskDir, FilePRD)
	if !online && !fileExists(prdPath) {
		if err := WriteTextHostNewline(prdPath, DefaultPRDContent(p.Title, description), 0o644); err != nil {
			return nil, fmt.Errorf("写入 prd.md 失败: %w", err)
		}
	}

	createdJL := false
	if HasSubagentPlatform(repoRoot) {
		for _, name := range []string{FileImplementJL, FileCheckJL} {
			jl := filepath.Join(taskDir, name)
			if !fileExists(jl) {
				if err := WriteFileAtomic(jl, nil, 0o644); err != nil {
					return nil, fmt.Errorf("写入 %s 失败: %w", name, err)
				}
			}
		}
		createdJL = true
	}

	if parentDir != "" && parentData != nil {
		parentJSON := filepath.Join(parentDir, FileTaskJSON)
		children := ensureChildrenList(parentData)
		found := false
		for _, c := range children {
			if s, ok := c.(string); ok && s == dirName {
				found = true
				break
			}
		}
		if !found {
			children = append(children, dirName)
			parentData["children"] = children
			if err := WriteTaskJSON(parentJSON, parentData); err != nil {
				return nil, fmt.Errorf("写入父任务失败: %w\n"+
					"  任务已在 %s，但未与 %s 建立链接。请用 add-subtask 手动重连。",
					err, repoRel(taskDir, repoRoot), filepath.Base(parentDir))
			}
		}
		taskData["parent"] = filepath.Base(parentDir)
		if err := WriteTaskJSON(taskJSON, taskData); err != nil {
			return nil, fmt.Errorf("写入 task.json 失败: %w\n"+
				"  链接处于半写状态：%s 已把 %q 记为子任务，但新任务没有记录父任务。",
				err, filepath.Base(parentDir), dirName)
		}
	} else if len(dependsOn) > 0 {
		if err := WriteTaskJSON(taskJSON, taskData); err != nil {
			return nil, fmt.Errorf("写入 task.json 失败: %w\n  未创建任何任务: %s", err, dirName)
		}
	}

	res := &CreateResult{
		DirName:    dirName,
		TaskDir:    taskDir,
		TaskRef:    DirWorkflow + "/" + DirTasks + "/" + dirName,
		CreatedDir: createdDir,
		CreatedJL:  createdJL,
		Online:     online,
		Warnings:   warnings,
	}

	// 自动绑定到当前会话，让逐轮面包屑从 planning 态开始工作。没有会话身份时
	// 静默降级，任务照样建出来。指针是会话级的，不影响其他会话。
	if !p.NoStart && p.ContextKey != "" {
		if _, err := setActiveTask(repoRoot, res.TaskRef, ResolveOptions{
			ContextKeyOverride: p.ContextKey,
			Platform:           p.Platform,
		}, original); err == nil {
			res.Activated = true
		} else {
			res.Warnings = append(res.Warnings,
				fmt.Sprintf("会话绑定失败（指针持久化）: %v", err))
		}
	}

	if err := RunTaskHooks("after_create", taskJSON, repoRoot, cfg); err != nil {
		res.Warnings = append(res.Warnings, err.Error())
	}
	return res, nil
}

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

// 供测试在实际设计预检期间交错目录移动，不依赖平台特定的命名管道。
var checkStartDesign = designMissingAlternatives

// StartTask 绑定活跃任务，并把 planning 或 canceled 翻到 in_progress。
//
// 状态翻转与记录当前分支共用一次读写；启动时记录是 branch 在归档时可信的前提。
// task.json 坏掉不该让 start 失败（会话指针才是目的），但读写会覆盖数据，故失败不沉默。
func StartTask(repoRoot, ref, contextKey, platform string, allowEmptyContext bool) (*StartResult, error) {
	taskDir, err := ResolveTaskDir(ref, repoRoot)
	if err != nil {
		return nil, err
	}
	original, err := taskDirectoryInfo(taskDir)
	if err != nil || !original.IsDir() {
		return nil, fmt.Errorf("找不到任务: %s\n  提示：用任务名（如 'my-task'）或完整路径（如 '.specrune/tasks/01-31-my-task'）", ref)
	}
	taskDirRef := CanonicalTaskRefOrRaw(taskDir, repoRoot)
	taskJSON := filepath.Join(taskDir, FileTaskJSON)

	res := &StartResult{TaskRef: taskDirRef, RelDir: taskDirRef}

	// 上下文清单闸门（上游 #573）：已播种但未整理的 implement/check 清单意味着每个
	// 子代理都在零规范上下文下运行。清单不存在不拦——create 只在子代理平台上播种它们。
	if !allowEmptyContext {
		var empty []string
		for _, name := range []string{FileImplementJL, FileCheckJL} {
			if n, exists := CuratedEntryCount(filepath.Join(taskDir, name)); exists && n == 0 {
				empty = append(empty, name)
			}
		}
		if len(empty) > 0 {
			return nil, fmt.Errorf("%s 没有未整理的条目\n"+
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
	missing, err := checkStartDesign(taskDir, repoRoot)
	if err != nil {
		return nil, fmt.Errorf("读取 %s 失败: %w", filepath.Join(taskDir, FileDesign), err)
	}
	if missing {
		return nil, fmt.Errorf("%s%s", designAlternativesProblem(), designAlternativesGuidance(ref))
	}

	var bound workflowObservation
	if contextKey == "" {
		// 降级模式：拿不到会话身份，跳过会话级指针写入，AI 依靠对话上下文继续。
		res.Degraded = true
		res.Warnings = append(res.Warnings,
			"会话身份不可用；本次未持久化活跃任务指针（降级模式）。",
			"提示：在没有会话身份的终端里运行任务命令，或先设置 "+EnvContextID+"。")
		if !fileExists(taskJSON) {
			return res, nil
		}
	} else {
		bound, err = setActiveTask(repoRoot, taskDirRef, ResolveOptions{
			ContextKeyOverride: contextKey,
			Platform:           platform,
		}, original)
		if err != nil {
			return nil, fmt.Errorf("设置活跃任务失败: %w", err)
		}
	}
	if fileExists(taskJSON) {
		if err := writeStartStatus(repoRoot, contextKey, taskJSON, original, bound.binding, res); err != nil {
			res.Warnings = append(res.Warnings, fmt.Sprintf("task.json 未更新。%v", err))
			return res, nil
		}
		if res.Revived && contextKey != "" {
			recordWorkflowTask(repoRoot, contextKey, bound, "bind")
		}
	}
	cfg, _ := LoadConfig(repoRoot)
	if err := RunTaskHooks("after_start", taskJSON, repoRoot, cfg); err != nil {
		res.Warnings = append(res.Warnings, err.Error())
	}
	return res, nil
}

// 绑定和观察已经各自释放锁，状态写入前再次确认任务没有被移走或改绑。
func writeStartStatus(repoRoot, contextKey, taskJSON string, original os.FileInfo, binding string, res *StartResult) error {
	lock, err := lockTaskStatus(repoRoot, filepath.Dir(taskJSON), original)
	if err != nil {
		return err
	}
	defer lock.release()
	if contextKey != "" {
		// 捡回时任务仍为 canceled，不能靠要求有效状态的观察读者核对绑定。
		ctx := readSessionCompat(repoRoot, SanitizeKey(contextKey))
		if ctx[keyCurrentTask] != res.TaskRef || ctx[keyWorkflowBinding] != binding {
			return fmt.Errorf("活跃任务已变更: %s", res.TaskRef)
		}
	}
	flip, revived, branch, worktree, warns := recordStartState(taskJSON, repoRoot)
	res.StatusFlip, res.Revived, res.Branch, res.Worktree = flip, revived, branch, worktree
	res.Warnings = append(res.Warnings, warns...)
	return nil
}

// recordStartState 把刚启动的任务移到 in_progress 并记录分支与 worktree 路径。
//
// revived 表示这次搬动捡回了一个 canceled 任务（req:task-workflow#task-start-revives-canceled R1）；
// 翻状态会覆盖「被放弃过」这条历史，所以走 notes 留痕。
//
// worktree 是本次写入的 linked worktree 根绝对路径（req:sessions-memory#task-worktree-path-record），
// 主检出内不写、已有值不覆盖，故非空仅代表这次真的写了。
func recordStartState(taskJSON, repoRoot string) (flipped bool, revived bool, branch string, worktree string, warnings []string) {
	data, err := ReadJSONMap(taskJSON)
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
		if b := CurrentBranchName(repoRoot); b != "" {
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
		if MainWorktreeRoot(repoRoot) != "" {
			worktree = filepath.Clean(repoRoot)
			data["worktree_path"] = worktree
			changed = true
		}
	}

	if !changed {
		return
	}
	if err := WriteTaskJSON(taskJSON, data); err != nil {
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
		dir := filepath.Join(TasksDir(repoRoot), name)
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

// 状态更新与目录移动共用会话锁，但不需要枚举或改写指针。
// 等锁时目录可能已经被原名复用，必须在读取 task.json 前再次核对。
func lockTaskStatus(repoRoot, taskDir string, original os.FileInfo) (*kernelLock, error) {
	lock, err := lockSessions(repoRoot)
	if err != nil {
		return nil, err
	}
	if current, err := os.Stat(taskDir); err != nil || !os.SameFile(original, current) {
		lock.release()
		return nil, fmt.Errorf("任务目录已变更: %s", taskDir)
	}
	return lock, nil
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
func FinishTask(repoRoot, contextKey string, force bool) (*FinishResult, error) {
	return FinishTaskWithGoal(repoRoot, contextKey, force, nil)
}

// FinishTaskWithGoal 对受管写入额外核对一次性操作和原绑定。
func FinishTaskWithGoal(repoRoot, contextKey string, force bool, goal *GoalWrite) (*FinishResult, error) {
	active, binding := resolveActiveBinding(repoRoot, ResolveOptions{ContextKeyOverride: contextKey})
	res := &FinishResult{}
	if goal != nil && (force || active.TaskRef == "" || goal.Ref != active.TaskRef || goal.ContextKey != contextKey) {
		return nil, errGoalWrite
	}
	if active.TaskRef == "" {
		return res, nil
	}
	res.PreviousRef = active.TaskRef

	// 引用必须与 start / archive 走**同一个收敛点**。这里曾是唯一裸奔的
	// 写路径：会话指针里的 `..` 段能存活到 filepath.Join，于是一次被篡改/
	// 陈旧的指针就能让 finish 在 tasks 树之外（乃至仓库外）创建或改写
	// task.json。ResolveTaskDir 解析符号链接后要求结果严格落在
	// `.specrune/tasks/` 之内，越界引用在这里被拦下，不做任何写入。
	taskDir, rerr := ResolveTaskDir(active.TaskRef, repoRoot)
	if rerr != nil {
		return nil, fmt.Errorf("拒绝 finish %q：无法把它收敛到任务目录内（%v）。\n"+
			"  会话指针仍指向它，未做改动。要改绑别的任务：specrune task start <task>",
			active.TaskRef, rerr)
	}
	taskJSON := filepath.Join(taskDir, FileTaskJSON)
	if !fileExists(taskJSON) {
		// 指针指向的任务目录已经不在了。这是「指针陈旧」，不是一个可以顺手
		// 悄悄修好的状态——清掉指针会让「谁删了这个任务」永远查不到
		// （§Active Task：指针从不推断，坏状态要显式暴露）。
		return nil, fmt.Errorf("拒绝 finish %q：它的 task.json 不存在（任务目录已被删除或移动）。\n"+
			"  会话指针仍指向它，未做改动。要改绑别的任务：specrune task start <task>",
			active.TaskRef)
	}

	expected := observeWorkflow(repoRoot)
	var err error
	expected.workflowTask, err = writeFinishStatus(repoRoot, contextKey, taskJSON, binding, force, res, goal)
	if err != nil {
		return nil, err
	}
	res.Completed = true
	recordWorkflowTask(repoRoot, contextKey, expected, "finish")
	if goal != nil {
		return res, nil
	}

	cfg, _ := LoadConfig(repoRoot)
	if err := RunTaskHooks("after_finish", taskJSON, repoRoot, cfg); err != nil {
		res.Warnings = append(res.Warnings, err.Error())
	}
	return res, nil
}

func writeFinishStatus(repoRoot, contextKey, taskJSON, binding string, force bool, res *FinishResult, goal *GoalWrite) (workflowTask, error) {
	dir := filepath.Dir(taskJSON)
	original, err := taskDirectoryInfo(dir)
	if err != nil {
		return workflowTask{}, err
	}
	lock, err := lockTaskStatus(repoRoot, dir, original)
	if err != nil {
		return workflowTask{}, err
	}
	defer lock.release()
	active, current := resolveActiveBinding(repoRoot, ResolveOptions{ContextKeyOverride: contextKey})
	if err := goal.checkLocked(repoRoot, lock, "finish", active.TaskRef); err != nil {
		return workflowTask{}, err
	}
	if active.TaskRef != res.PreviousRef || current != binding {
		return workflowTask{}, fmt.Errorf("活跃任务已变更，未完成: %s", res.PreviousRef)
	}
	data, err := ReadJSONMap(taskJSON)
	if err != nil {
		return workflowTask{}, fmt.Errorf("读取 %s 失败: %w\n  未完成：%s 状态未变更，指针仍在。",
			taskJSON, err, active.TaskRef)
	}
	if data["status"] == StatusCanceled {
		// finish 表示「做完了」。把已放弃的任务翻成 completed 等于销毁
		// 「这个任务被放弃了」这条信息，而它恰恰只在归档时才该被长期保留。
		return workflowTask{}, fmt.Errorf("拒绝 finish %q：它已被标为 canceled（已放弃），不是「做完了」。\n"+
			"  要归档它并保留取消记录：specrune task archive %s", active.TaskRef, active.TaskRef)
	}

	// 父任务闸门（req:task-decomposition#task-parent-finish-gate）：父任务是容器，
	// 它的「完成」等于「全部子任务都收口了」。未收口时拒绝，`--force` 可越，
	// 越过必须在结果里留痕——不报错地宣告完成是最难查的那类失真。
	pending := PendingChildren(repoRoot, toStringSlice(data["children"]))
	if len(pending) > 0 {
		if !force {
			return workflowTask{}, fmt.Errorf("拒绝 finish %s：还有 %d 个子任务未完成\n"+
				"  未完成: %s\n"+
				"  父任务是容器，子任务全部进入 completed 之后才能收尾。\n"+
				"  继续推进: specrune task next %s\n"+
				"  确实要越过: specrune task finish --force（会在输出里列出被越过的子任务）",
				active.TaskRef, len(pending), strings.Join(pending, ", "), active.TaskRef)
		}
		res.Bypassed = append(res.Bypassed, pending...)
		res.Warnings = append(res.Warnings, fmt.Sprintf(
			"--force：越过了 %d 个未完成的子任务（%s）", len(pending), strings.Join(pending, ", ")))
	}

	data["status"] = StatusCompleted
	if completionDateMissing(data) {
		data["completedAt"] = Today()
	}
	if err := WriteTaskJSON(taskJSON, data); err != nil {
		return workflowTask{}, fmt.Errorf("写入 %s 失败: %w\n  未完成：%s 状态未变更，指针仍在。",
			taskJSON, err, active.TaskRef)
	}
	expected, _ := captureWorkflowBinding(repoRoot, contextKey, active.TaskRef)
	return expected, nil
}

// ArchiveParams 是归档输入。
type ArchiveParams struct {
	Goal *GoalWrite
	Ref  string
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

// ArchiveTask 归档一个已完成任务。
//
// 顺序是这里最重要的东西：**目的地冲突检查在任何状态变更之前**。
// 移动器自己也会拒绝冲突，但到那时这个命令已经把这个任务标成完成、
// 改掉了子任务的 parent——这些都得手工撤销。
func ArchiveTask(repoRoot string, p ArchiveParams) (*ArchiveResult, error) {
	if strings.TrimSpace(p.Ref) == "" {
		return nil, fmt.Errorf("必须提供任务名")
	}
	taskDir, err := ResolveTaskDir(p.Ref, repoRoot)
	if err != nil {
		return nil, err
	}
	original, err := taskDirectoryInfo(taskDir)
	if err != nil || !original.IsDir() {
		return nil, fmt.Errorf("找不到任务: %s\n%s", p.Ref, activeTasksHint(repoRoot))
	}
	// 只允许归档 `.specrune/tasks/` 的直接子目录：resolve 已经保证了在
	// tasks 树内，这里进一步收窄，免得已归档的任务被二次归档。
	if !IsWithinTasksDir(taskDir, repoRoot) {
		return nil, fmt.Errorf("拒绝归档 %q：%s 不是 %s 下的一个任务",
			p.Ref, taskDir, TasksDir(repoRoot))
	}

	dest := ArchiveDestinationFor(taskDir)
	if _, err := os.Stat(dest); err == nil {
		return nil, fmt.Errorf("拒绝归档 %q：归档目的地已存在: %s\n  任务仍在: %s\n  请先移动或重命名那个已归档的任务，再重试。",
			p.Ref, repoRel(dest, repoRoot), repoRel(taskDir, repoRoot))
	}

	cfg, _ := LoadConfig(repoRoot)
	dirName := filepath.Base(taskDir)
	taskJSON := filepath.Join(taskDir, FileTaskJSON)
	res := &ArchiveResult{DirName: dirName}
	var modifiedChildren []string
	clearRef := RelativeTaskRef(taskDir, repoRoot)
	if p.Goal != nil && (!p.NoCommit || p.SkipBranchValidation || p.Ref != clearRef) {
		return nil, errGoalWrite
	}
	change, err := beginGoalSessionChange(repoRoot, clearRef, "", original, p.Goal)
	if err != nil {
		return nil, err
	}
	defer change.release()
	observed := workflowTarget(repoRoot, clearRef)

	if fileExists(taskJSON) {
		data, err := ReadJSONMap(taskJSON)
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
				return nil, fmt.Errorf("%w\n  未归档：%s 保持原样。", vbErr, repoRel(taskDir, repoRoot))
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
					data["completedAt"] = Today()
				}
				if err := change.writeTaskJSON(taskJSON, data); err != nil {
					return nil, fmt.Errorf("写入 %s 失败: %w\n  未归档：%s 保持原样。把仍在进行中的任务归档，"+
						"会让它以错误的状态从 list 里消失。", taskJSON, err, repoRel(taskDir, repoRoot))
				}
			}

			// 归档时的子任务关系处理：把这个任务保留在父任务的 children 里，
			// 以便进度计数保持一致——不在活跃集合里的子任务按已完成计。
			children := toStringSlice(data["children"])
			for _, childName := range children {
				childDir, ferr := FindTaskByName(childName, TasksDir(repoRoot))
				if ferr != nil || childDir == "" {
					continue
				}
				childJSON := filepath.Join(childDir, FileTaskJSON)
				if !fileExists(childJSON) {
					continue
				}
				childData, cErr := ReadJSONMap(childJSON)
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
				childData["parent"] = nil
				if wErr := change.writeTaskJSON(childJSON, childData); wErr != nil {
					return nil, change.rollback(fmt.Errorf("写入子任务 %s 失败，请修好子任务后重试归档: %w",
						filepath.Base(childDir), wErr))
				}
				modifiedChildren = append(modifiedChildren, filepath.Base(childDir))
			}
		}
	}

	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return nil, change.rollback(fmt.Errorf("创建归档目录失败: %w", err))
	}
	if _, err := change.moveTaskDir(taskDir, dest, "", original); err != nil {
		return nil, fmt.Errorf("移动到归档目录失败: %w", err)
	}

	recordWorkflowClosed(repoRoot, observed, "archive")

	// dest 是 ResolveTaskDir 产物的物理前缀形态，与词法 repoRoot 直调
	// filepath.Rel 会拼出穿越乱串（macOS symlink 边界，2026-10-07 实证）；
	// repoRel 双侧物理化后归一。
	res.ArchivedRef = repoRel(dest, repoRoot)
	res.Month = filepath.Base(filepath.Dir(dest))

	// 正文缓存是活跃任务的派生物（req:external-tracker#tracker-modes）：任务一离开
	// 活跃树，注入与闸门都不再读它，留着只会和将来复用同一 slug 的任务制遣。
	// 删不掉也不改归档结果——缓存可以从 issue 重建，归档则已经不可逆地发生了。
	if cErr := RemoveCachedBody(repoRoot, dirName); cErr != nil {
		res.Warnings = append(res.Warnings,
			fmt.Sprintf("清理正文缓存失败（不影响归档，可重建）：%v", cErr))
	}

	if !p.NoCommit {
		committed, acErr := autoCommitArchive(dirName, repoRoot, modifiedChildren, cfg)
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

	if p.Goal != nil {
		return res, nil
	}
	if hErr := RunTaskHooks("after_archive", filepath.Join(dest, FileTaskJSON), repoRoot, cfg); hErr != nil {
		res.Warnings = append(res.Warnings, hErr.Error())
	}
	return res, nil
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

	if branch != "" && !BranchExistsLocally(branch, repoRoot) {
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

	if branch == "" && baseBranch != "" && HasGitRemote(repoRoot) {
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
		if cur := CurrentBranchName(repoRoot); cur != "" && cur == baseBranch {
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

// wrapupBranchConflict 报告「现在提交收尾内容会落到 base_branch 上」。
//
// 会话记录与归档都是任务那条 PR 的一部分（req:task-lifecycle#wrapup-rides-the-pr），
// 自动提交在合并后的 base 分支上补写等于绕过 review。判据与归档校验共用：任务
// 记着一个与 base_branch 不同的工作分支，而当前恰好就在 base_branch 上。
// 返回空串表示不冲突。
func wrapupBranchConflict(repoRoot, taskName string) (baseBranch, workBranch string) {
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
	if cur := CurrentBranchName(repoRoot); cur == "" || cur != base {
		return "", ""
	}
	return base, branch
}

// 依赖表的小工具（req:task-decomposition#task-depends-on-contract）

// normalizeTaskRefs 去空白、去空项、去重，保持首次出现顺序。
//
// 依赖表是集合语义：同一项写两遍不表达任何额外含义，而去重让「依赖是否满足」的
// 判定与展示都不必处理重复。
func normalizeTaskRefs(refs []string) []string {
	out := make([]string, 0, len(refs))
	seen := map[string]bool{}
	for _, r := range refs {
		r = strings.TrimSpace(r)
		if r == "" || seen[r] {
			continue
		}
		seen[r] = true
		out = append(out, r)
	}
	return out
}

func refsToAny(refs []string) []any {
	out := make([]any, 0, len(refs))
	for _, r := range refs {
		out = append(out, r)
	}
	return out
}

// resolveCreateDependsOn 把 create 收到的依赖引用收敛成完整目录名。
//
// 三条约束在写入任一文件之前判定（req:task-decomposition#task-depends-on-contract）：
//   - 依赖必须能解析到一个存在的任务；
//   - 依赖必须**已属同一父任务**——`--parent` 只在本任务一侧自动挂链，兄弟任务
//     不会跟着被改写，所以「先建父、再按顺序建子」是唯一不会留下跨父依赖的顺序；
//   - 依赖链不得成环（新任务没有后继，成环只可能由依赖之间互相指认造成）。
//
// 第三条留给 `task validate` 兜：这里的任务是新的，任何已有任务都不可能依赖它。
func resolveCreateDependsOn(refs []string, parentDir, repoRoot string) ([]string, error) {
	raw := normalizeTaskRefs(refs)
	if len(raw) == 0 {
		return nil, nil
	}
	parentName := ""
	if parentDir != "" {
		parentName = filepath.Base(parentDir)
	}
	out := make([]string, 0, len(raw))
	for _, ref := range raw {
		dir, err := ResolveTaskDir(ref, repoRoot)
		if err != nil {
			return nil, fmt.Errorf("依赖任务无法解析: %s（%v）\n  未创建任何任务。", ref, err)
		}
		if parentDir != "" && normForCompare(dir) == normForCompare(parentDir) {
			return nil, fmt.Errorf("--depends-on %s 指向父任务自己\n"+
				"  父任务是容器，不依赖自己的子任务。未创建任何任务。", ref)
		}
		name := filepath.Base(dir)
		t, lerr := LoadTask(dir)
		if lerr != nil {
			return nil, fmt.Errorf("依赖任务 %s 的 task.json 读取失败: %w\n  未创建任何任务。", name, lerr)
		}
		if t == nil {
			return nil, fmt.Errorf("依赖任务不存在: %s\n  未创建任何任务。", ref)
		}
		if parentName == "" {
			return nil, fmt.Errorf("--depends-on %s 需要同时给 --parent\n"+
				"  依赖表表达的是**同一父任务下**子任务的先后；没有父任务就没有兄弟。"+
				"无关联的切片各自独立建任务，不要加依赖。未创建任何任务。", name)
		}
		if t.Parent != parentName {
			got := t.Parent
			if got == "" {
				got = "（无父任务）"
			}
			return nil, fmt.Errorf("依赖任务 %s 的父任务是 %s，不是 %s\n"+
				"  同父依赖才能表达先后。先把它挂到 %s：specrune task add-subtask %s %s\n"+
				"  未创建任何任务。", name, got, parentName, parentName, parentName, name)
		}
		out = append(out, name)
	}
	return out, nil
}

// autoCommitArchive 暂存并提交归档相关的任务路径。
//
// 范围收得很窄：被归档任务的源路径 + 目的地路径，加上任何 task.json 被
// 编辑过的子任务目录（parent → children 关系更新）。其他活跃任务目录里的
// 脏改动**不会**被打包进这次归档提交。
//
// 返回值与错误是两个独立维度：error 只代表 git 操作本身失败（调用方
// 已有的警告路径），而 bool 必须**只**在 commit 真实成功时为 true——
// 禁用、无需提交、提交被拒等一切「没提交」的路径都必须返回 false，
// 否则上层会把它们误报成「✓ 已自动提交」（req:cli-contract#ipc-payload-contract 的诚实性契约）。
func autoCommitArchive(taskName, repoRoot string, modifiedChildren []string, cfg *Config) (bool, error) {
	if cfg == nil {
		cfg, _ = LoadConfig(repoRoot)
	}
	if !cfg.SessionAutoCommit() {
		return false, nil
	}

	sourceRel := DirWorkflow + "/" + DirTasks + "/" + taskName
	code, trackedOut, _ := RunGit([]string{"ls-files", "--", sourceRel}, repoRoot)
	sourceWasTracked := code == 0 && strings.TrimSpace(trackedOut) != ""

	archiveDestRel := DirWorkflow + "/" + DirTasks + "/" + DirArchive + "/" + ArchiveMonth() + "/" + taskName
	paths := []string{
		DirWorkflow + "/" + DirTasks + "/" + DirArchive,
		DirWorkflow + "/" + DirTasks + "/" + FileRepoIndex,
	}
	for _, child := range modifiedChildren {
		paths = append(paths, DirWorkflow+"/"+DirTasks+"/"+child)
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
	if code, _, err := RunGit(addArgs, repoRoot); err != nil {
		return false, err
	} else if code != 0 {
		return false, fmt.Errorf("git add 失败")
	}

	// 幽灵删除的保险：`git add`（不带 -A）只暂存新增/修改。源任务目录已经被
	// 移走，它的文件需要显式 `git rm --cached` 才能在同一次提交里暂存删除，
	// 否则它们会以「未提交的幽灵删除」形式一直挂在 HEAD 对比里。只在源
	// 目录确实被跟踪过时才有意义。
	if sourceWasTracked {
		_, _, _ = RunGit([]string{"rm", "-r", "--cached", "--ignore-unmatch", "--", sourceRel}, repoRoot)
	}

	diffArgs := append([]string{"diff", "--cached", "--quiet", "--"}, addPaths...)
	if sourceWasTracked {
		diffArgs = append(diffArgs, sourceRel)
	}
	code, _, _ = RunGit(diffArgs, repoRoot)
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
	code, _, err := RunGit(commitArgs, repoRoot)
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

func nilIfEmpty(s string) any {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	return s
}

func priorityOrDefault(p string) string {
	p = strings.TrimSpace(p)
	switch p {
	case "P0", "P1", "P2", "P3":
		return p
	case "":
		return "P2"
	default:
		return p
	}
}

func toAnyMap(m map[string]string) map[string]any {
	out := make(map[string]any, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

func parseIntSafe(s string) (int, bool) {
	n := 0
	if s == "" {
		return 0, false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return 0, false
		}
		n = n*10 + int(r-'0')
	}
	return n, true
}

// ensureChildrenList 返回任务的 children 列表，并在它不是列表时就地修复。
//
// `map[key]` 只在该键**缺失**时给出零值；一个携带 `"children": null` 的
// task.json（旧格式，或手工编辑过）会给出 nil，而下面每个调用方都把它
// 当列表用。在 create 里，那会发生在新的 task.json 已经写完之后，
// 留下一个父任务并不引用的任务。
func ensureChildrenList(data map[string]any) []any {
	children, ok := data["children"].([]any)
	if !ok {
		children = []any{}
		data["children"] = children
	}
	return children
}

func findArchivedByName(tasksDir, dirName string) string {
	archiveDir := filepath.Join(tasksDir, DirArchive)
	months, err := os.ReadDir(archiveDir)
	if err != nil {
		return ""
	}
	names := make([]string, 0, len(months))
	for _, m := range months {
		if m.IsDir() {
			names = append(names, m.Name())
		}
	}
	sort.Strings(names)
	for _, month := range names {
		candidate := filepath.Join(archiveDir, month, dirName)
		if info, err := os.Stat(candidate); err == nil && info.IsDir() {
			return candidate
		}
	}
	return ""
}

// repoRel 求 path 相对仓库根的 POSIX 相对路径。两侧先过 resolveForContainment
// 物理化（Abs + EvalSymlinks）：path 常来自 ResolveTaskRef/ResolveTaskDir——
// 已经 EvalSymlinks 过（macOS 的 /var → /private/var），而 repoRoot 可能还是
// 逻辑形态（t.TempDir 即如此），纯字符串 Rel 会拼出向上穿越的乱串。归档清
// 指针与 rename 的 jsonl 重写都踩过这个坑：一个 needle 匹配不上静默失效，
// 一个 needle 永不命中重写不发生。非符号链接环境下逐字节等价于直接 Rel。
func repoRel(path, repoRoot string) string {
	rel, err := filepath.Rel(resolveForContainment(repoRoot), resolveForContainment(path))
	if err != nil {
		return path
	}
	return filepath.ToSlash(rel)
}

// CanonicalTaskRefOrRaw 尽量把绝对路径转成仓库相对引用；失败时原样返回。
func CanonicalTaskRefOrRaw(taskDir, repoRoot string) string {
	if ref, err := CanonicalTaskRef(taskDir, repoRoot); err == nil {
		return ref
	}
	return filepath.ToSlash(taskDir)
}

func activeTasksHint(repoRoot string) string {
	tasks, _ := IterActiveTasks(TasksDir(repoRoot))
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

// DisplayStatus 返回 list 输出里要显示的状态标签。
//
// 一个父任务在自己被直接 start 之前，存储状态会一直停在 planning——
// 即使它的子任务正在被积极推进。这对扫列表的人来说是个误导性标签，
// 所以「至少有一个子任务越过了 planning」时改显示 active，
// 存储的 status 值保持不动（上游 #399 第 3 条）。
func DisplayStatus(t *TaskInfo, allStatuses map[string]string) string {
	if t.Status == StatusPlanning && len(t.Children) > 0 {
		for _, c := range t.Children {
			if st, ok := allStatuses[c]; ok && st != StatusPlanning {
				return "active"
			}
		}
	}
	return t.Status
}

// moveDir 移动目录，跨设备时退化为「复制 + 删除」。
func moveDir(src, dst string) error {
	// 权限拒绝和目标冲突等错误不能退化成复制后删除，否则可能覆盖
	// 已有任务，或在无权删除源目录时只留下一个空壳。
	if err := os.Rename(src, dst); !errors.Is(err, errCrossDevice) {
		return err
	}
	if err := copyTree(src, dst); err != nil {
		return err
	}
	return os.RemoveAll(src)
}

func copyTree(src, dst string) error {
	info, err := os.Stat(src)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		data, err := os.ReadFile(src)
		if err != nil {
			return err
		}
		return os.WriteFile(dst, data, info.Mode().Perm())
	}
	if err := os.MkdirAll(dst, info.Mode().Perm()); err != nil {
		return err
	}
	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if err := copyTree(filepath.Join(src, e.Name()), filepath.Join(dst, e.Name())); err != nil {
			return err
		}
	}
	return nil
}
