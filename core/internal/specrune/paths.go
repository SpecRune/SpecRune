// Package specrune 实现与上游完全兼容的数据层。
//
// 兼容性是硬要求：本包读取 `.specrune/` 下的全部文件格式，且**不修改**
// 上游字段。所有自有扩展数据写入独立命名空间 `.specrune/.state/`。
//
// 对齐的格式（逐项来自上游源码）：
//
//	.specrune/config.yaml                     配置（session_commit_message / packages / ...）
//	.specrune/.version                        项目版本号
//	.specrune/.developer                      gitignore 的开发者身份（name=<x>）
//	.specrune/workflow.md                     工作流定义 + [workflow-state:*] 面包屑块
//	.specrune/spec/<pkg>/<layer>/index.md     规范索引（纯 markdown，无 frontmatter）
//	.specrune/tasks/<MM-DD-slug>/task.json    任务元数据
//	.specrune/tasks/<MM-DD-slug>/prd.md       需求
//	.specrune/tasks/<MM-DD-slug>/design.md    技术设计（可选）
//	.specrune/tasks/<MM-DD-slug>/implement.md 执行计划（可选）
//	.specrune/tasks/<MM-DD-slug>/implement.jsonl  规范清单 {"file":..,"reason":..}
//	.specrune/tasks/<MM-DD-slug>/check.jsonl      同上
//	.specrune/tasks/<MM-DD-slug>/research/*.md    调研产物
//	.specrune/tasks/archive/<YYYY-MM>/...         归档
//	.specrune/sessions/<id>.md                    逐会话权威记录（req:sessions-memory#session-record-authoritative）
//	.specrune/.runtime/sessions/<key>.json        会话级活跃任务指针
//	.specrune/.runtime/workflow-v1.json           工作流回执短期窗口
//
// `.specrune/workspace/`（旧 index + journal）与 `.specrune/scripts/`（上游 Python
// 运行时）是上游遗留：journal 由 import 一次性转换为记录后，两者整树清理，不再
// 存在于正常仓库中（req:sessions-memory#journal-to-session-conversion）。
package specrune

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// 目录与文件名常量（与上游 paths.py 逐字对齐）。
const (
	DirWorkflow  = ".specrune"
	DirWorkspace = "workspace"
	// DirScripts 是上游的 Python 运行时常量目录名；本 CLI 已实现其全部
	// 语义，import 后整树清理，不再有读者。
	DirScripts  = "scripts"
	DirTasks    = "tasks"
	DirArchive  = "archive"
	DirSpec     = "spec"
	DirGuides   = "guides"
	DirDispatch = ".dispatch"

	FileDeveloper   = ".developer"
	FileCurrentTask = ".current-task"
	FileTaskJSON    = "task.json"
	FileJournal     = "journal-"
	FilePRD         = "prd.md"
	FileDesign      = "design.md"
	FileImplement   = "implement.md"
	FileImplementJL = "implement.jsonl"
	FileCheckJL     = "check.jsonl"
	FileVersion     = ".version"
	FileConfig      = "config.yaml"
	FileWorkflowMD  = "workflow.md"
	FileRepoIndex   = "index.md"

	// FileProjectDisabled 是项目根目录下的本地禁用标记：存在即关闭本项目的
	// 自动注入与宿主插件，删除即恢复。空文件即可。
	FileProjectDisabled = ".specrune-disabled"

	DirRuntime   = ".runtime"
	DirSessions  = "sessions"
	DirReports   = "reports"
	DirResearch  = "research"
	DirState     = ".state"
	DirSnapshots = "snapshots"

	// LegacyDirWorkflow 是分叉前的元数据根目录名（req:engineering#metadata-root-rename）。运行期不再
	// 识别它；只有 `import` 的统一迁移入口会读它一次。
	LegacyDirWorkflow = ".trellis"
	// LegacyDirInternal 是旧根下的内部状态子目录名。Phase 1 起新的内部状态
	// 子目录改名 DirState（`.state`），旧根里的仍是这个值。
	LegacyDirInternal = ".specrune"

	// EnvDeveloper 是覆盖开发者身份的环境变量（优先级高于 .developer 文件）。
	EnvDeveloper = "SPECRUNE_DEVELOPER"
	// EnvContextID 是用于传递会话标识的环境变量。
	EnvContextID = "SPECRUNE_CONTEXT_ID"
	// EnvPlatform 是覆盖平台检测的环境变量（优先于各宿主 *_PROJECT_DIR 探测）。
	EnvPlatform = "SPECRUNE_PLATFORM"
)

// DeveloperHint 与上游保持一致，让「未初始化」的错误自带修复路径。
const DeveloperHint = "  或者设置环境变量 " + EnvDeveloper + "=<你的名字>。\n" +
	"  注意：`.specrune/.developer` 是 gitignore 的——git worktree 不会继承它。"

// FindRepoRoot 从 start 向上寻找包含 `.specrune/workflow.md` 的已初始化项目根，
// 找不到时返回 start。只看 `.specrune/` 目录会把用户全局目录或缓存误判成项目；
// 家目录也不作为隐式祖先命中。
//
// 两个必须守住的边界（对应上游 paths.get_repo_root）：绝不返回文件系统根，且
// 走到根时回退到起点而非根。二者写错都曾让 init 把 `.specrune/` 写进盘根。
// 另做 best-effort 的符号链接解析，避免 Windows junction 产生重复的会话键。
func FindRepoRoot(start string) string {
	if start == "" {
		start, _ = os.Getwd()
	}
	origin, err := filepath.Abs(start)
	if err != nil {
		origin = start
	}
	origin = filepath.Clean(origin)
	if resolved, rerr := filepath.EvalSymlinks(origin); rerr == nil {
		origin = resolved
	}

	home := ""
	if h, herr := os.UserHomeDir(); herr == nil && h != "" {
		if abs, aerr := filepath.Abs(h); aerr == nil {
			home = filepath.Clean(abs)
			if resolved, rerr := filepath.EvalSymlinks(home); rerr == nil {
				home = resolved
			}
		}
	}

	cur := origin
	for {
		parent := filepath.Dir(cur)
		if parent == cur {
			return origin
		}
		if !samePath(cur, home) && HasWorkflow(cur) {
			return cur
		}
		cur = parent
	}
}

func samePath(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

// NormalizeRepoRoot 把仓库根归一到真实形态，并在大小写不敏感卷上逐段纠正大小写。
// EvalSymlinks 不纠正大小写，别名形态 cd 进来会让落盘路径与 canonical 路径静默失配。
func NormalizeRepoRoot(root string) string {
	if root == "" {
		return root
	}
	resolved, err := filepath.EvalSymlinks(root)
	if err != nil {
		resolved = root
	}
	if runtime.GOOS != "darwin" && runtime.GOOS != "windows" {
		return resolved
	}
	return caseCorrectPath(resolved)
}

// caseCorrectPath 逐段纠正路径大小写，段缺失时保留字面段。
func caseCorrectPath(p string) string {
	p = filepath.Clean(p)
	sep := string(filepath.Separator)
	vol := filepath.VolumeName(p)
	cur := vol + sep
	for seg := range strings.SplitSeq(strings.TrimPrefix(p, vol+sep), sep) {
		if seg == "" {
			continue
		}
		cur = filepath.Join(cur, caseLookupDir(cur, seg))
	}
	return cur
}

func caseLookupDir(dir, name string) string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return name
	}
	// 同一系统可以同时挂载大小写敏感和不敏感的卷。优先精确命中，
	// 其他拼写只有在原路径确实指向同一目录时才是别名。
	for _, e := range entries {
		if e.Name() == name {
			return name
		}
	}
	want, err := os.Stat(filepath.Join(dir, name))
	if err != nil || !want.IsDir() {
		return name
	}
	for _, e := range entries {
		if e.IsDir() && strings.EqualFold(e.Name(), name) {
			if info, err := e.Info(); err == nil && os.SameFile(want, info) {
				return e.Name()
			}
		}
	}
	return name
}

// WorkflowDir 返回 `.specrune` 的绝对路径。
func WorkflowDir(repoRoot string) string { return filepath.Join(repoRoot, DirWorkflow) }

// IsFilesystemRoot 判断 p 是否为文件系统根。必须在 Clean 之前绝对化，
// 否则 `.` 会被误判成盘根。
func IsFilesystemRoot(p string) bool {
	abs, err := filepath.Abs(p)
	if err != nil {
		abs = p
	}
	clean := filepath.Clean(abs)
	if clean == "" {
		return false
	}
	return filepath.Dir(clean) == clean
}

// TasksDir 返回 `.specrune/tasks`。
func TasksDir(repoRoot string) string { return filepath.Join(repoRoot, DirWorkflow, DirTasks) }

// ArchiveDir 返回 `.specrune/tasks/archive`。
func ArchiveDir(repoRoot string) string {
	return filepath.Join(TasksDir(repoRoot), DirArchive)
}

// SpecDir 返回 `.specrune/spec`（可选带包名）。
func SpecDir(repoRoot, pkg string) string {
	base := filepath.Join(repoRoot, DirWorkflow, DirSpec)
	if pkg != "" {
		return filepath.Join(base, pkg)
	}
	return base
}

// SpecruneDir 返回自有命名空间 `.specrune/.state`。
//
// 与上游数据物理隔开：任何时刻整目录删除都不会影响规范与任务。
func SpecruneDir(repoRoot string) string {
	return filepath.Join(repoRoot, DirWorkflow, DirState)
}

// SessionsDir 返回 `.specrune/.runtime/sessions`（会话级活跃任务指针）。
func SessionsDir(repoRoot string) string {
	return filepath.Join(repoRoot, DirWorkflow, DirRuntime, DirSessions)
}

// ReportsDir 返回 `.specrune/.runtime/reports`（超出输出预算的完整文本落盘处）。
//
// 与 sessions 同属 `.runtime/` 自写命名空间：整个目录可删、自动重建，
// 不进受管清单，也不被 git 跟踪（`.specrune/.gitignore` 的 `.runtime/` 规则）。
func ReportsDir(repoRoot string) string {
	return filepath.Join(repoRoot, DirWorkflow, DirRuntime, DirReports)
}

// ReadDeveloperFile 从 `.developer` 文件里读出 `name=` 字段。
func ReadDeveloperFile(path string) string {
	raw, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	for line := range strings.SplitSeq(string(raw), "\n") {
		line = strings.TrimRight(line, "\r")
		if after, ok := strings.CutPrefix(line, "name="); ok {
			return strings.TrimSpace(after)
		}
	}
	return ""
}

// Developer 解析当前开发者名。
//
// 顺序（与上游一致）：环境变量 → 本 checkout 的 .developer → 主 checkout 的
// .developer（worktree 场景）。
func Developer(repoRoot string) string {
	if v := strings.TrimSpace(os.Getenv(EnvDeveloper)); v != "" {
		return v
	}
	if v := ReadDeveloperFile(filepath.Join(WorkflowDir(repoRoot), FileDeveloper)); v != "" {
		return v
	}
	if main := MainWorktreeRoot(repoRoot); main != "" {
		return ReadDeveloperFile(filepath.Join(WorkflowDir(main), FileDeveloper))
	}
	return ""
}

// WorkspaceDir 返回当前开发者的工作区目录。
func WorkspaceDir(repoRoot string) string {
	dev := Developer(repoRoot)
	if dev == "" {
		return ""
	}
	return filepath.Join(repoRoot, DirWorkflow, DirWorkspace, dev)
}

// NormalizeTaskRef 把任务引用规范为仓库内 POSIX 相对路径。
//
// 规则（对齐上游）：去掉 `./` 前缀；裸名字补成 `.specrune/tasks/<name>`；
// 已是 `.specrune/...` 的保持原样；绝对路径原样保留。
func NormalizeTaskRef(ref string) string {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return ""
	}
	if filepath.IsAbs(ref) {
		return ref
	}
	ref = strings.ReplaceAll(ref, "\\", "/")
	for strings.HasPrefix(ref, "./") {
		ref = ref[2:]
	}
	if strings.HasPrefix(ref, DirTasks+"/") {
		return DirWorkflow + "/" + ref
	}
	return ref
}

func taskRefCandidate(norm, root string) string {
	if filepath.IsAbs(norm) {
		return norm
	}
	if strings.HasPrefix(norm, DirWorkflow+"/") {
		return filepath.Join(root, filepath.FromSlash(norm))
	}
	return filepath.Join(TasksDir(root), filepath.FromSlash(norm))
}

// ResolveTaskRef 把任务引用解析为绝对路径，并保证不逃出仓库。所有读取活跃任务的
// 路径都要经过这里：引用会经会话指针往返，`..` 段得以存活。
func ResolveTaskRef(ref, repoRoot string) (string, error) {
	norm := NormalizeTaskRef(ref)
	if norm == "" {
		return "", fmt.Errorf("任务引用为空")
	}
	root, err := filepath.Abs(repoRoot)
	if err != nil {
		return "", err
	}

	candidate := taskRefCandidate(norm, root)

	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		realRoot = root
	}
	resolved, err := filepath.EvalSymlinks(candidate)
	if err != nil {
		// 不存在也允许（创建任务时需要）。基准换到 realRoot，否则含符号链接的
		// root 前缀会让仓库内路径被误判成逃逸。
		resolved = filepath.Clean(candidate)
		if rest, ok := strings.CutPrefix(candidate, root+string(filepath.Separator)); ok {
			resolved = filepath.Join(realRoot, rest)
		}
	}

	if within(resolved, realRoot) {
		return resolved, nil
	}
	// `.specrune` 本身可能是指向外部的符号链接（上游 #567）：此时 workflow
	// 目录的真实位置是第二个合理的包含基准。
	realWorkflow := realRoot
	if w, err := filepath.EvalSymlinks(WorkflowDir(root)); err == nil {
		realWorkflow = w
	}
	if within(resolved, realWorkflow) {
		return resolved, nil
	}
	return "", fmt.Errorf("任务引用逃出了仓库范围: %s", ref)
}

// resolveForContainment 把路径落地成真实位置供包含判定：先 Abs，再 EvalSymlinks，
// 最后才做词法比较。
//
// Abs 必须先于 Eval：EvalSymlinks 对相对路径返回相对结果，先解析会把相对形态递给
// within，导致仓库内的路径被判成越界。锁住这条的是 TestPathWithinResolvesBeforeComparing。
//
// 解析失败（目标尚未创建）时递归解析最深的存在祖先，剩余尾段原样拼回。
func resolveForContainment(p string) string {
	a, err := filepath.Abs(p)
	if err != nil {
		// `Abs` 仅在取不到 CWD 时失败（绝对路径不会失败）。此时没有可靠
		// 基准可言，退回 `Clean` 让两侧至少在同一形态上比较。
		return filepath.Clean(p)
	}
	if r, err := filepath.EvalSymlinks(a); err == nil {
		return r
	}
	// 递归到根必有出口：`EvalSymlinks("/")` 恒成功。
	return filepath.Join(resolveForContainment(filepath.Dir(a)), filepath.Base(a))
}

// within 判定 path 是否词法上位于 root 之内，不解析符号链接。
//
// 不要与 withinPath 合并：本函数允许「以 .. 开头」的段名（`/repo/..foo` 算在内），
// withinPath 判它越界。managedremoval.go 的删除授权闸门依赖后者更严的语义。
// 需要「解析链接后」的语义请先过 resolveForContainment。
func within(path, root string) bool {
	normPath := normForCompare(path)
	normRoot := normForCompare(root)
	if normPath == normRoot {
		return true
	}
	return strings.HasPrefix(normPath, normRoot+string(filepath.Separator))
}
