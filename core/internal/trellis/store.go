package trellis

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
)

// =============================================================================
// 空白判定
// =============================================================================

// BlankChars 是判定 title / description 是否为空时要剔除的字符集合。
//
// 取 Python `str.strip()` 与 ECMAScript `String.trim()` 的**并集**：
// 两者并不一致——Python 剥离 U+0085(NEL) 与 U+001C-U+001F，JS 不剥离；
// JS 剥离 U+FEFF(BOM)，Python 不剥离。剥离并集意味着「在这里被接受」
// 的字符串在任何一侧 trim 之后都不会变成空，于是不会出现「创建通过、
// 归档时被另一个实现判为空标题」这种跨实现不一致。
const BlankChars = "\t\n\v\f\r\x1c\x1d\x1e\x1f \u0085\u00a0\u1680" +
	"\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a" +
	"\u2028\u2029\u202f\u205f\u3000\ufeff"

// StripBlank 剥离首尾的空白类字符。
func StripBlank(v string) string { return strings.Trim(v, BlankChars) }

// PyBlankChars 是 Python `str.strip()` 会剥离的字符集合。
//
// 与 BlankChars 的差别只有一项：不含 U+FEFF（BOM）。需要与 Python 产物
// 逐字节比对的地方（workflow.md 的章节切分）必须用这一份，否则一个
// 结尾的 BOM 会让我们的输出比上游少一行。
const PyBlankChars = "\t\n\v\f\r\x1c\x1d\x1e\x1f \u0085\u00a0\u1680" +
	"\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a" +
	"\u2028\u2029\u202f\u205f\u3000"

// =============================================================================
// task.json 序列化
// =============================================================================

// taskFieldOrder 是 task.json 的字段输出顺序，与上游构造字面量的顺序一致。
//
// 在意顺序的原因很实际：两个实现的产物要能直接 `diff`。JSON 对象本无序，
// 但字段顺序不同会让人误以为数据结构不同，从而去查一个不存在的兼容问题。
var taskFieldOrder = []string{
	"id", "name", "title", "description", "status", "dev_type", "scope",
	"package", "priority", "creator", "assignee", "createdAt", "completedAt",
	"branch", "base_branch", "worktree_path", "commit", "pr_url", "subtasks",
	"children", "parent", "relatedFiles", "notes", "meta",
}

func isKnownTaskField(key string) bool {
	return slices.Contains(taskFieldOrder, key)
}

// MarshalTaskJSON 按上游格式序列化 task.json：indent=2、不转义非 ASCII、
// 无结尾换行（`json.dumps(indent=2, ensure_ascii=False)` 的等价物）。
//
// 未知字段不会被丢弃——排序后追加在已知字段之后。丢掉未知字段等于
// 让本实现成为「写入即降级」的工具，那是兼容性的反面。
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

// WriteTaskJSON 以原子方式写入 task.json。
//
// 走 Python 换行语义：上游的 task.json 由 `common/io.py` 的 `write_json`
// 写出，那条路径是 Python 文本模式，Windows 上落 CRLF。编码本身仍然与
// `json.dumps(indent=2, ensure_ascii=False)` 逐字节对齐——键序、缩进、
// 以及**没有结尾换行**这三件事都由 MarshalTaskJSON 保证，这里只改行终止符。
func WriteTaskJSON(path string, data map[string]any) error {
	enc, err := MarshalTaskJSON(data)
	if err != nil {
		return err
	}
	return WriteTextHostNewline(path, string(enc), 0o644)
}

// =============================================================================
// 子代理平台探测
// =============================================================================

// SubagentConfigDirs 是「会消费 jsonl 清单」的平台配置目录。
//
// 不在此列的平台（Kilo / Antigravity / Devin）通过 skill 加载规范，
// 不读 jsonl；Codex 单独判断，因为它的 inline 模式同样不读 jsonl。
var SubagentConfigDirs = []string{
	".claude",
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
	".zcode",     // ZCode
	".grok",      // Grok Build
	".kimi-code", // Kimi Code
}

// HasSubagentPlatform 判断仓库是否配置了子代理平台。
func HasSubagentPlatform(repoRoot string, cfg *Config) bool {
	for _, d := range SubagentConfigDirs {
		if info, err := os.Stat(filepath.Join(repoRoot, filepath.FromSlash(d))); err == nil && info.IsDir() {
			return true
		}
	}
	if info, err := os.Stat(filepath.Join(repoRoot, ".codex")); err == nil && info.IsDir() {
		if cfg == nil {
			cfg, _ = LoadConfig(repoRoot)
		}
		if cfg != nil {
			return cfg.CodexDispatchMode() == "auto"
		}
	}
	return false
}

// =============================================================================
// 路径解析与收敛
// =============================================================================

var taskDirNameRe = regexp.MustCompile(`^(\d{2})-(\d{2})-(.+)$`)

// FindTaskByName 在 tasks 目录下按目录名查找任务。
//
// 语义（对齐上游）：
//   - 精确匹配优先；
//   - 否则按 `-<name>` 后缀匹配，且**必须唯一**——同一天/不同天复用同名
//     slug 是常见意外，而 `ReadDir` 的顺序是文件系统顺序，静默取第一个
//     等于「换台机器就选到另一个任务」；
//   - 名字里带路径分隔符或 `.`/`..` 直接拒绝，不进入拼接。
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

// IsWithinTasksDir 判断路径是否是 tasks 目录的**直接**子目录。
//
// 这一条比「在 tasks 树内」更严：`archive/<YYYY-MM>/<task>` 也在 tasks 树内，
// 但把已归档的任务再归档一次会在归档目录里套出一层同名子目录，最终打印出
// 一个任务并不在那里的路径。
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

// ResolveTaskDir 把任务引用解析为 tasks 目录内的绝对路径。
//
// 这是所有接受「任务目录」参数的命令的**唯一收敛点**：候选路径解析符号
// 链接后必须严格落在 `.specrune/tasks/` 之内。`../victim`、仓库外的绝对
// 路径、被软链到任务树之外的目录、以及 tasks 目录自身，都在这里被拒。
// 包含基准取 tasks 目录自身的真实位置，因此 `.specrune` 本身是指向外部
// 共享存储的软链时（上游 #567）依然工作。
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

	// 用 tasks 目录的**词法**形式拼回，而不是 resolved：
	// `.specrune` 可能是指向仓库外共享存储的软链（#567），此时 resolved
	// 位于仓库外，而任务本身完全合法；调用方把它转成仓库相对引用时会被拒。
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

// CuratedEntryCount 统计 jsonl 清单里的真实条目数。
//
// 第二个返回值表示文件是否存在：`create` 只在子代理平台上播种清单，
// 文件不存在意味着没有子代理会读它，调用方不应据此拦人。真实条目是
// 带非空 `file`（或旧版 `path`）的 JSON 行——与注入钩子物化的是同一批行。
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

// =============================================================================
// 创建
// =============================================================================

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
	Activated  bool
	Warnings   []string
}

// CreateTask 创建任务，返回仓库相对引用。
//
// 顺序刻意与上游一致：**所有校验都在任何写入之前**。被拒绝的创建必须
// 让工作树保持原样——先建目录再校验会把「一次失败的请求」变成一个
// 需要人工清理的半成品。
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

	// 包校验：单仓库忽略 --package，多仓库必须命中已定义的包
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

	// 父任务在任何写入之前解析：显式指定的父任务解析失败是一次失败的请求，
	// 不是一条警告——照样把任务建出来会留下一个「看起来成功了」的半成品关系。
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

	today := Today()

	// 记录 PR 目标分支。优先用仓库真实默认分支（origin/HEAD），
	// 这样从特性分支建的任务不会把自己的分支写成 PR 目标。
	currentBranch := CurrentBranchName(repoRoot)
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

	if err := WriteTaskJSON(taskJSON, taskData); err != nil {
		if createdDir {
			_ = os.Remove(taskDir)
		}
		return nil, fmt.Errorf("写入 task.json 失败: %w\n  未创建任何任务: %s", err, dirName)
	}

	prdPath := filepath.Join(taskDir, FilePRD)
	if !fileExists(prdPath) {
		if err := WriteTextHostNewline(prdPath, DefaultPRDContent(p.Title, description), 0o644); err != nil {
			return nil, fmt.Errorf("写入 prd.md 失败: %w", err)
		}
	}

	createdJL := false
	if HasSubagentPlatform(repoRoot, cfg) {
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
	}

	res := &CreateResult{
		DirName:    dirName,
		TaskDir:    taskDir,
		TaskRef:    DirWorkflow + "/" + DirTasks + "/" + dirName,
		CreatedDir: createdDir,
		CreatedJL:  createdJL,
		Warnings:   warnings,
	}

	// 自动绑定到当前会话，让逐轮面包屑从 planning 态开始工作。
	// 尽力而为：没有会话身份（在 AI 会话之外跑 CLI）时静默降级——
	// 任务照样建出来，用户可以稍后手动 start。指针是会话级的，不会影响其他会话。
	if !p.NoStart && p.ContextKey != "" {
		if err := SetActiveTask(repoRoot, res.TaskRef, ResolveOptions{
			ContextKeyOverride: p.ContextKey,
			Platform:           p.Platform,
		}); err == nil {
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

// =============================================================================
// 启动 / 完成
// =============================================================================

// StartResult 是 start 的结果。
type StartResult struct {
	TaskRef    string
	RelDir     string
	Degraded   bool
	StatusFlip bool
	// Revived 表示本次 start 把一个 canceled 任务捡回了（req:task-workflow#task-start-revives-canceled R1）。翻回时会
	// 自动往 notes 追加一条留痕，所以调用方据此提示用户补一句进度（R3）。
	Revived bool
	Branch  string
	// Worktree 是本次 start 记录的 linked worktree 根绝对路径（req:sessions-memory#task-worktree-path-record）。非空
	// 仅当本次确实写入；已有值时保持原样、不在此返回。
	Worktree string
	Warnings []string
}

// StartTask 绑定活跃任务，并把 planning 或 canceled 翻到 in_progress。
//
// 两处更新共用一次读写：状态翻转，以及在 `branch` 仍为空时记录当前分支。
// 「在启动时记录」是 `branch` 在归档时可信的前提——只靠手工设置的分支，
// 到归档时往往是 `null`。
//
// 宽容是刻意的：task.json 坏掉不该让 start 失败，因为会话指针才是这个
// 命令的目的。但读写会覆盖刚读到的文件，所以任何失败都不能沉默。
func StartTask(repoRoot, ref, contextKey, platform string, allowEmptyContext bool) (*StartResult, error) {
	taskDir, err := ResolveTaskDir(ref, repoRoot)
	if err != nil {
		return nil, err
	}
	if info, err := os.Stat(taskDir); err != nil || !info.IsDir() {
		return nil, fmt.Errorf("找不到任务: %s\n  提示：用任务名（如 'my-task'）或完整路径（如 '.specrune/tasks/01-31-my-task'）", ref)
	}
	taskDirRef := CanonicalTaskRefOrRaw(taskDir, repoRoot)
	taskJSON := filepath.Join(taskDir, FileTaskJSON)

	res := &StartResult{TaskRef: taskDirRef, RelDir: taskDirRef}

	// 上下文清单闸门（上游 #573）：一个「已播种但未整理」的 implement/check
	// 清单意味着为这个任务派发的每个子代理都在零规范上下文下运行，而且
	// 下游没有任何地方会把这件事暴露给主会话。清单**不存在**不拦——
	// create 只在子代理平台上播种它们，不存在就等于没有子代理会读它。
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

	// 备选章节闸门：design.md 存在却没有「否决了什么」，下一个会读的人只能看到
	// 做了什么，看不到为什么不是别的做法。
	//
	// 位置即零副作用：此处之前全是只读与纯内存（ResolveTaskDir / os.Stat /
	// CanonicalTaskRefOrRaw / &StartResult{}），第一处写是下面的 recordStartState，
	// 再往后是 RunTaskHooks 与 SetActiveTask。新门插在这里就继承这一性质——
	// 拒绝发生时 status 仍是 planning、branch 仍是 null、SessionsDir 为空。
	//
	// 不提供旁路 flag：workflow.md 的纪律是「Add design.md when there is a real
	// technical decision to make」，没有技术决策的任务根本不该有 design.md，
	// 所以「有 design.md 却缺备选段」不存在需要旁路的合法状态。加 flag 等于
	// 承认这个状态合法。
	missing, err := designMissingAlternatives(taskDir, repoRoot)
	if err != nil {
		return nil, fmt.Errorf("读取 %s 失败: %w", filepath.Join(taskDir, FileDesign), err)
	}
	if missing {
		return nil, fmt.Errorf("%s%s", designAlternativesProblem(), designAlternativesGuidance(ref))
	}

	if contextKey == "" {
		// 降级模式：拿不到会话身份（钩子未注入 TRELLIS_CONTEXT_ID、
		// --continue 恢复路径、fork 分发、钩子被禁用等）。跳过会话级指针写入，
		// AI 依靠对话上下文继续。
		res.Degraded = true
		res.Warnings = append(res.Warnings,
			"会话身份不可用；本次未持久化活跃任务指针（降级模式）。",
			"提示：在没有会话身份的终端里运行任务命令，或先设置 "+EnvContextID+"。")
		if fileExists(taskJSON) {
			flip, revived, branch, worktree, warns := recordStartState(taskJSON, repoRoot, "（降级）")
			res.StatusFlip, res.Revived = flip, revived
			res.Branch, res.Worktree = branch, worktree
			res.Warnings = append(res.Warnings, warns...)
			cfg, _ := LoadConfig(repoRoot)
			if err := RunTaskHooks("after_start", taskJSON, repoRoot, cfg); err != nil {
				res.Warnings = append(res.Warnings, err.Error())
			}
		}
		return res, nil
	}

	if err := SetActiveTask(repoRoot, taskDirRef, ResolveOptions{
		ContextKeyOverride: contextKey,
		Platform:           platform,
	}); err != nil {
		return nil, fmt.Errorf("设置活跃任务失败: %w", err)
	}
	if fileExists(taskJSON) {
		flip, revived, branch, worktree, warns := recordStartState(taskJSON, repoRoot, "")
		res.StatusFlip, res.Revived, res.Branch, res.Worktree = flip, revived, branch, worktree
		res.Warnings = warns
	}
	cfg, _ := LoadConfig(repoRoot)
	if err := RunTaskHooks("after_start", taskJSON, repoRoot, cfg); err != nil {
		res.Warnings = append(res.Warnings, err.Error())
	}
	return res, nil
}

// recordStartState 把刚启动的任务移到 in_progress 并记录分支与 worktree 路径。
//
// 返回的 revived 表示这次搬动是**捡回**一个 canceled 任务（req:task-workflow#task-start-revives-canceled R1）——它与
// 常规启动的差别不在结果状态，而在「这个任务被放弃过」这条历史：翻状态会覆盖
// 它，所以走留痕而不是让它消失。调用方据此提示用户补一句当前进度（R3）。
//
// worktree 是本次写入的 linked worktree 根绝对路径（req:sessions-memory#task-worktree-path-record）；主检出内不写、
// 已有值不覆盖，故非空仅代表「这次真的写了」。
func recordStartState(taskJSON, repoRoot, label string) (flipped bool, revived bool, branch string, worktree string, warnings []string) {
	data, err := ReadJSONMap(taskJSON)
	if err != nil {
		warnings = append(warnings, fmt.Sprintf("task.json 读取失败；task.json 未更新。%v", err))
		return
	}
	changed := false

	// 两条路径共用同一次读写，不为捡回另开旁路：planning → in_progress 是常规
	// 开工，canceled → in_progress 是把放弃的任务捡回来（req:task-workflow#task-start-revives-canceled R1）。此前只翻
	// planning，于是 start 一个 canceled 任务会绑上指针却留着 canceled，随后
	// FinishTask 按 req:task-lifecycle#task-cancel-and-setmeta 把它挡死——捡回要两条命令，而那个组合没人记得住。
	if s := str(data["status"]); s == StatusPlanning || s == StatusCanceled {
		data["status"] = StatusInProgress
		flipped, revived = true, s == StatusCanceled
		changed = true
	}

	// 留痕（req:task-workflow#task-start-revives-canceled R2）：notes 是唯一现成的追加式载体，appendNote 保证已有内容
	// 逐字节保留。非字符串的 notes 一律不覆盖，但要说出来——静默丢弃等于让
	// 「捡回过」这条历史凭空消失，那正是 req:task-lifecycle#task-cancel-and-setmeta 立 canceled 时要保住的东西。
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

	// worktree_path 与 branch 并列、同一纪律：只填空。它记的是「这个任务在哪棵树
	// 开的工」——branch 只记分支名，切树不改它，所以两者不是一回事（req:sessions-memory#task-worktree-path-record）。
	// 判据用 MainWorktreeRoot：它只在 linked worktree 里返回非空（主检出返回空），
	// 因此主检出天然不写；返回的主检出根只作探测器，写入的值是 repoRoot 本身。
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
		// 什么都没落盘，四个标志一并收回——报「已捡回」而盘上没有留痕，
		// 比报「没捡回」更难排查。
		flipped, revived, branch, worktree = false, false, "", ""
		return
	}
	if baseBranchConflict != "" {
		// 值是真的，只是无法描述一个 PR——归档会拒绝这个形状，
		// 所以现在就说，而不是等到闸门那里。
		warnings = append(warnings,
			fmt.Sprintf("%q 同时也是本任务的 base_branch；PR 无法以自身分支为目标，归档会拒绝。", baseBranchConflict),
			"切出特性分支后运行：specrune task set-branch <task> <feature-branch>")
	}
	return
}

// FinishResult 是 finish 的结果。
type FinishResult struct {
	PreviousRef string
	Completed   bool
	Warnings    []string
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
func FinishTask(repoRoot, contextKey string) (*FinishResult, error) {
	active := ResolveActiveTask(repoRoot, contextKey)
	res := &FinishResult{}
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

	data, err := ReadJSONMap(taskJSON)
	if err != nil {
		return nil, fmt.Errorf("读取 %s 失败: %w\n  未完成：%s 状态未变更，指针仍在。",
			taskJSON, err, active.TaskRef)
	}
	if data["status"] == StatusCanceled {
		// finish 表示「做完了」。把已放弃的任务翻成 completed 等于销毁
		// 「这个任务被放弃了」这条信息，而它恰恰只在归档时才该被长期保留。
		return nil, fmt.Errorf("拒绝 finish %q：它已被标为 canceled（已放弃），不是「做完了」。\n"+
			"  要归档它并保留取消记录：specrune task archive %s", active.TaskRef, active.TaskRef)
	}

	data["status"] = StatusCompleted
	if completionDateMissing(data) {
		data["completedAt"] = Today()
	}
	if err := WriteTaskJSON(taskJSON, data); err != nil {
		return nil, fmt.Errorf("写入 %s 失败: %w\n  未完成：%s 状态未变更，指针仍在。",
			taskJSON, err, active.TaskRef)
	}
	res.Completed = true

	cfg, _ := LoadConfig(repoRoot)
	if err := RunTaskHooks("after_finish", taskJSON, repoRoot, cfg); err != nil {
		res.Warnings = append(res.Warnings, err.Error())
	}
	return res, nil
}

// =============================================================================
// 归档
// =============================================================================

// ArchiveParams 是归档输入。
type ArchiveParams struct {
	Ref string
	// SkipBranchValidation 跳过分支元数据校验（任务从未以 PR 形式落地时用）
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
// 改掉了子任务的 parent、清空了指向它的会话指针——这些都得手工撤销。
func ArchiveTask(repoRoot string, p ArchiveParams) (*ArchiveResult, error) {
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
	// childJSON -> 原始 parent 值。声明在 if 之外是为了让**移动阶段**的失败
	// 分支也能回滚：移动在子任务解除之后、目录搬走之前，那里的失败同样
	// 必须把链接放回去。
	unlinked := map[string]any{}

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
				if err := WriteTaskJSON(taskJSON, data); err != nil {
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
				firstVisit := true
				if _, ok := unlinked[childJSON]; ok {
					firstVisit = false
				}
				if firstVisit {
					unlinked[childJSON] = childData["parent"]
				}
				childData["parent"] = nil
				if wErr := WriteTaskJSON(childJSON, childData); wErr != nil {
					// 在移动之前停下：子任务指向一个已经离开 .specrune/tasks/ 的
					// 父任务，是一个之后没有任何东西会修复的悬空引用。
					if firstVisit {
						delete(unlinked, childJSON)
					}
					restoreChildLinks(unlinked)
					return nil, fmt.Errorf("写入子任务 %s 失败: %w\n"+
						"  未归档：%s 已被标为 completed，但因无法解除子任务链接而留在原地。请修好子任务后重跑归档。",
						filepath.Base(childDir), wErr, repoRel(taskDir, repoRoot))
				}
				modifiedChildren = append(modifiedChildren, filepath.Base(childDir))
			}
		}
	}

	// 引用必须在**移动之前**归一：CanonicalTaskRefOrRaw 要求目录真实存在，
	// 移走之后它只会退回绝对路径形态，而会话文件里存的是仓库相对引用，
	// 两者词法不同、匹配不上——清指针会静默失效。归一同时处理符号链接
	// 边界（taskDir 经过 EvalSymlinks，macOS 的 /var → /private/var），
	// 否则同样拼不出能命中的引用（ops.go 的清指针同此形态）。
	clearRef := CanonicalTaskRefOrRaw(taskDir, repoRoot)

	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		// 移动还没发生，先把已解除的子任务链接放回去，会话指针保持不动：
		// 归档失败必须是「什么都没发生」。留下子任务指向一个已经离开
		// .specrune/tasks/ 的父任务，是一条没有任何命令能修好的悬空引用。
		restoreChildLinks(unlinked)
		return nil, fmt.Errorf("创建归档目录失败: %w\n  未归档：%s 保持原样。", err, repoRel(taskDir, repoRoot))
	}
	if err := moveDir(taskDir, dest); err != nil {
		restoreChildLinks(unlinked)
		return nil, fmt.Errorf("移动到归档目录失败: %w\n  未归档：%s 保持原样。", err, repoRel(taskDir, repoRoot))
	}

	// 指针清理排在移动**成功之后**：移动是不可逆动作，把它排到最前、成功后
	// 再做可重复的清理，失败路径就不必回滚指针——指针从未被动过。
	// 清指针与状态无关（req:task-lifecycle#task-cancel-and-setmeta）。
	ClearTaskFromSessions(repoRoot, clearRef)

	// dest 是 ResolveTaskDir 产物的物理前缀形态，与词法 repoRoot 直调
	// filepath.Rel 会拼出穿越乱串（macOS symlink 边界，2026-10-07 实证）；
	// repoRel 双侧物理化后归一。
	res.ArchivedRef = repoRel(dest, repoRoot)
	res.Month = filepath.Base(filepath.Dir(dest))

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
			"PR 无法以自身分支为目标，因此这份元数据无法描述被合并的工作。\n"+
			"  修好其中出错的那个字段：\n"+
			"    specrune task set-branch %s <feature-branch>\n"+
			"    specrune task set-base-branch %s <target-branch>\n"+
			"    specrune task archive %s --skip-branch-validation   # 仅当这个任务从未以 PR 形式落地",
			taskName, branch, taskName, taskName, taskName)
	}

	if branch == "" && baseBranch != "" && HasGitRemote(repoRoot) {
		return warnings, fmt.Errorf("拒绝归档 %q：没有记录分支，但该任务在一个有远端的仓库里"+
			"以 base_branch %q 为目标——它所在的分支从未被写下来。\n"+
			"  修复：\n"+
			"    specrune task set-branch %s <branch>\n"+
			"    specrune task archive %s --skip-branch-validation   # 仅当这份工作没有自己的分支",
			taskName, baseBranch, taskName, taskName)
	}
	return warnings, nil
}

// restoreChildLinks 把这次归档尝试已经移除的父链接放回去。
func restoreChildLinks(unlinked map[string]any) {
	for childJSON, original := range unlinked {
		data, err := ReadJSONMap(childJSON)
		if err != nil {
			continue
		}
		data["parent"] = original
		_ = WriteTaskJSON(childJSON, data)
	}
}

// autoCommitArchive 暂存并提交归档相关的任务路径。
//
// 范围收得很窄：被归档任务的源路径 + 目的地路径，加上任何 task.json 被
// 编辑过的子任务目录（parent → children 关系更新）。其他活跃任务目录里的
// 脏改动**不会**被打包进这次归档提交。
// autoCommitArchive 在 session_auto_commit 开启时把归档移动提交进 git，
// 返回「是否真的发生了 commit」。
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

// =============================================================================
// 小工具
// =============================================================================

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
	if err := os.Rename(src, dst); err == nil {
		return nil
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
