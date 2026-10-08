// Package trellis 实现与上游 Trellis 完全兼容的数据层。
//
// 兼容性是硬要求：本包读取 `.trellis/` 下的全部文件格式，且**不修改**
// 上游字段。所有自有扩展数据写入独立命名空间 `.trellis/.specrune/`。
//
// 对齐的格式（逐项来自上游源码）：
//
//	.trellis/config.yaml                     配置（session_commit_message / packages / ...）
//	.trellis/.version                        项目版本号
//	.trellis/.developer                      gitignore 的开发者身份（name=<x>）
//	.trellis/workflow.md                     工作流定义 + [workflow-state:*] 面包屑块
//	.trellis/spec/<pkg>/<layer>/index.md     规范索引（纯 markdown，无 frontmatter）
//	.trellis/spec/guides/index.md            跨包思考指南
//	.trellis/tasks/<MM-DD-slug>/task.json    任务元数据
//	.trellis/tasks/<MM-DD-slug>/prd.md       需求
//	.trellis/tasks/<MM-DD-slug>/design.md    技术设计（可选）
//	.trellis/tasks/<MM-DD-slug>/implement.md 执行计划（可选）
//	.trellis/tasks/<MM-DD-slug>/implement.jsonl  规范清单 {"file":..,"reason":..}
//	.trellis/tasks/<MM-DD-slug>/check.jsonl      同上
//	.trellis/tasks/<MM-DD-slug>/research/*.md    调研产物
//	.trellis/tasks/archive/<YYYY-MM>/...         归档
//	.trellis/sessions/<id>.md                    逐会话权威记录（需求规格 §49）
//	.trellis/workspace/<dev>/index.md            个人索引（旧，只读历史）
//	.trellis/workspace/<dev>/journal-N.md        会话日志（旧，只读历史）
//	.trellis/.runtime/sessions/<key>.json        会话级活跃任务指针
package trellis

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

// 目录与文件名常量（与上游 paths.py 逐字对齐）。
const (
	DirWorkflow  = ".trellis"
	DirWorkspace = "workspace"
	DirTasks     = "tasks"
	DirArchive   = "archive"
	DirSpec      = "spec"
	DirGuides    = "guides"
	DirDispatch  = ".dispatch"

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

	DirRuntime   = ".runtime"
	DirSessions  = "sessions"
	DirResearch  = "research"
	DirSpecrune  = ".specrune"
	DirSnapshots = "snapshots"

	// EnvDeveloper 是覆盖开发者身份的环境变量（优先级高于 .developer 文件）。
	EnvDeveloper = "TRELLIS_DEVELOPER"
	// EnvContextID 是上游用于传递会话标识的环境变量。
	EnvContextID = "TRELLIS_CONTEXT_ID"
)

// DeveloperHint 与上游保持一致，让「未初始化」的错误自带修复路径。
const DeveloperHint = "  或者设置环境变量 " + EnvDeveloper + "=<你的名字>。\n" +
	"  注意：`.trellis/.developer` 是 gitignore 的——git worktree 不会继承它。"

// FindRepoRoot 从 start 向上寻找包含 `.trellis/` 的目录。
//
// 找不到时返回 start（而不是报错），与上游一致：非 Trellis 项目下
// 各命令会各自给出更具体的提示。
//
// 两个必须守住的边界，都与上游 `paths.get_repo_root` 逐条对应：
//
//  1. **绝不返回文件系统根**。上游的循环条件是 `while current != current.parent`，
//     走到 `C:\`（或 `/`）时循环直接结束，根目录压根不作为候选参与判定，随后
//     回退到 `Path.cwd()`。早先本函数的实现是在 `parent == cur` 时 `return cur`，
//     于是「在一个还没初始化的目录里跑 init」会一路退到 `C:\` 并如实返回它——
//     init 据此把 `.trellis/` 和 `.pi/` 写进了盘根。这是个静默的破坏性缺陷：
//     命令退出码是 0，输出还写着「已初始化: C:\」。
//
//  2. **回退目标是起点，不是停下的那一层**。两者在「逐级向上找到根」的场景里
//     必然不同，写错就等于把根目录当成仓库根交给调用方。
//
// 另外做了 best-effort 的符号链接解析，对齐上游的 `Path.resolve()`：Windows 上
// 目录联接（junction）会让同一棵树有两个字面路径，进而让会话键、仓库注册表里
// 出现重复条目。解析失败就退回原路径——路径不存在时 EvalSymlinks 会报错，而
// 「不存在的路径」正是 init 的常规输入。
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

	cur := origin
	for {
		parent := filepath.Dir(cur)
		if parent == cur {
			// 到达文件系统根。上游此处不检查、直接回退到起点。
			return origin
		}
		if info, err := os.Stat(filepath.Join(cur, DirWorkflow)); err == nil && info.IsDir() {
			return cur
		}
		cur = parent
	}
}

// NormalizeRepoRoot 把仓库根归一到真实形态：EvalSymlinks 之后，在大小写
// 不敏感卷（darwin/windows）上再逐段大小写归一。EvalSymlinks 不纠正
// 大小写——以别名形态（如小写 specrune，真名 SpecRune）cd 进仓库时，
// 进入形态会原样穿透全链路，落盘路径（底单/快照）与 canonical 路径的
// 字符串对账在形态漂移时静默失配。linux 大小写敏感，跳过第二步。
// 路径段不存在时保留字面段（容忍「init 时目录还不存在」）。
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

// caseCorrectPath 逐段纠正路径大小写：每段在已归一前缀下用 ReadDir 找
// EqualFold 的真实目录名。大小写不敏感卷上不可能存在两个互为 EqualFold
// 的目录项，所以首个匹配即唯一。段缺失（不存在/父目录不可读）保留字面段。
func caseCorrectPath(p string) string {
	p = filepath.Clean(p)
	sep := string(filepath.Separator)
	vol := filepath.VolumeName(p)
	cur := vol + sep
	for _, seg := range strings.Split(strings.TrimPrefix(p, vol+sep), sep) {
		if seg == "" {
			continue
		}
		cur = filepath.Join(cur, caseLookupDir(cur, seg))
	}
	return cur
}

// caseLookupDir 在 dir 里找与 name 大小写不敏感等值的真实目录项名。
func caseLookupDir(dir, name string) string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return name
	}
	for _, e := range entries {
		if e.IsDir() && strings.EqualFold(e.Name(), name) {
			return e.Name()
		}
	}
	return name
}

// WorkflowDir 返回 `.trellis` 的绝对路径。
func WorkflowDir(repoRoot string) string { return filepath.Join(repoRoot, DirWorkflow) }

// IsFilesystemRoot 判断 p 是否为文件系统根（Windows 的 `C:\`、POSIX 的 `/`）。
//
// 存在的唯一目的是给破坏性写入加一道闸门。`FindRepoRoot` 已经不会返回根目录，
// 但「把 `.trellis/` 铺进 `C:\`」这种事的代价是不可逆的，值得用两行代码挡住第二次。
//
// 先绝对化再判断：否则 `.` 这种相对路径会被 Clean 成 `.`，而 `Dir(".") == "."`，
// 于是当前目录被误判成盘根，init 直接拒绝服务。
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

// TasksDir 返回 `.trellis/tasks`。
func TasksDir(repoRoot string) string { return filepath.Join(repoRoot, DirWorkflow, DirTasks) }

// ArchiveDir 返回 `.trellis/tasks/archive`。
func ArchiveDir(repoRoot string) string {
	return filepath.Join(TasksDir(repoRoot), DirArchive)
}

// SpecDir 返回 `.trellis/spec`（可选带包名）。
func SpecDir(repoRoot, pkg string) string {
	base := filepath.Join(repoRoot, DirWorkflow, DirSpec)
	if pkg != "" {
		return filepath.Join(base, pkg)
	}
	return base
}

// SpecruneDir 返回自有命名空间 `.trellis/.specrune`。
//
// 与上游数据物理隔开：任何时刻整目录删除都不会影响规范与任务。
func SpecruneDir(repoRoot string) string {
	return filepath.Join(repoRoot, DirWorkflow, DirSpecrune)
}

// SessionsDir 返回 `.trellis/.runtime/sessions`（会话级活跃任务指针）。
func SessionsDir(repoRoot string) string {
	return filepath.Join(repoRoot, DirWorkflow, DirRuntime, DirSessions)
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

// CountLines 统计文件行数；文件不存在返回 0。
func CountLines(path string) int {
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return 0
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return 0
	}
	if len(raw) == 0 {
		return 0
	}
	n := strings.Count(string(raw), "\n")
	if !strings.HasSuffix(string(raw), "\n") {
		n++
	}
	return n
}

// ActiveJournalFile 返回编号最大的 journal-N.md。
func ActiveJournalFile(repoRoot string) string {
	dir := WorkspaceDir(repoRoot)
	if dir == "" {
		return ""
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	best, bestNum := "", -1
	for _, e := range entries {
		if e.IsDir() || !strings.HasPrefix(e.Name(), FileJournal) || !strings.HasSuffix(e.Name(), ".md") {
			continue
		}
		stem := strings.TrimSuffix(e.Name(), ".md")
		m := journalTrailingRe.FindStringSubmatch(stem)
		if m == nil {
			continue
		}
		if n, err := strconv.Atoi(m[1]); err == nil && n > bestNum {
			bestNum, best = n, e.Name()
		}
	}
	if best == "" {
		return ""
	}
	return filepath.Join(dir, best)
}

// NormalizeTaskRef 把任务引用规范为仓库内 POSIX 相对路径。
//
// 规则（对齐上游）：去掉 `./` 前缀；裸名字补成 `.trellis/tasks/<name>`；
// 已是 `.trellis/...` 的保持原样；绝对路径原样保留。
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

// ResolveTaskRef 把任务引用解析为绝对路径，并保证不逃出仓库。
//
// 这是唯一的收敛点：所有读取活跃任务的路径都要经过这里。
// 上游在此处修过一个真实漏洞——引用会经过会话指针往返，`..` 段
// 得以存活，于是 `task.py start .trellis/tasks/../../../elsewhere`
// 既能改写外部目录的 task.json，又会把它的文件喂给模型。
func ResolveTaskRef(ref, repoRoot string) (string, error) {
	norm := NormalizeTaskRef(ref)
	if norm == "" {
		return "", fmt.Errorf("任务引用为空")
	}
	root, err := filepath.Abs(repoRoot)
	if err != nil {
		return "", err
	}

	var candidate string
	if filepath.IsAbs(norm) {
		candidate = norm
	} else if strings.HasPrefix(norm, DirWorkflow+"/") {
		candidate = filepath.Join(root, filepath.FromSlash(norm))
	} else {
		candidate = filepath.Join(TasksDir(root), filepath.FromSlash(norm))
	}

	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		realRoot = root
	}
	resolved, err := filepath.EvalSymlinks(candidate)
	if err != nil {
		// 不存在也允许（创建任务时需要），退化为字面路径（candidate 由
		// root 拼出已是绝对路径）。基准换到 realRoot：root 前缀含符号
		// 链接时（如 macOS 的 /var）字面量路径与 realRoot 分家，仓库
		// 内路径会被 within 误判成逃逸。
		resolved = candidate
		if rest, ok := strings.CutPrefix(candidate, root+string(filepath.Separator)); ok {
			resolved = filepath.Join(realRoot, rest)
		}
	}

	if within(resolved, realRoot) {
		return resolved, nil
	}
	// `.trellis` 本身可能是指向外部的符号链接（上游 #567）：
	// 此时 workflow 目录的真实位置是第二个合理的包含基准。
	realWorkflow := realRoot
	if w, err := filepath.EvalSymlinks(WorkflowDir(root)); err == nil {
		realWorkflow = w
	}
	if within(resolved, realWorkflow) {
		return resolved, nil
	}
	return "", fmt.Errorf("任务引用逃出了仓库范围: %s", ref)
}

// resolveForContainment 把路径落地成真实位置，供「包含判定」使用。
//
// 规则不是「路径包含」，而是「**先取绝对路径，再解析符号链接，最后词法包含**」：
// `.trellis` 本身可能指向仓库外的共享存储（上游 #567），不解析就等于拿
// 链接名去比真实位置，结论必错。
//
// **「Abs 先于 Eval」是契约，调换顺序就是回归。** `filepath.EvalSymlinks`
// 对相对路径会返回**相对**结果（实测 `EvalSymlinks("root/sub")` == `"root\sub"`）。
// 于是「先解析后取绝对」会把相对形态原样递给 `within`，与绝对形态的 root
// 一比必然 false——把一个真实在仓库内的路径判成越界。2026-10-06 差分实测：
// 调换前 `pathWithin("root/sub", <绝对 root>)` 为 false，调换后为 true，
// 而本函数**改之前的** `pathWithin`（Abs 先于 Eval）返回 true。
// 锁住这条的是 `TestPathWithinResolvesBeforeComparing`。
//
// `pathWithin` 与 `relWithin` 曾各写一份「Abs + EvalSymlinks 两侧」的样板，
// 是同一条规则的两次实现，故收敛到此处。
//
// 「解析不了」的退路是常态而非异常：创建任务时目标路径还没建出来，
// `EvalSymlinks` 必然报错。退化成 `Abs` 的结果（已含 `Clean`）是词法形式——
// 两侧都这么退时判定依然自洽。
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
	return a
}

// within 判定 path 是否**词法上**位于 root 之内，**不解析符号链接**。
//
// 规则：两侧各自 Clean（Windows 上折叠大小写）后，path 等于 root，
// 或以 root + 分隔符开头。纯字符串前缀判定。
//
// **它与 `withinPath` 不是同一条规则，不要合并**（判据见
// `TestWithinAndWithinPathDifferOnDotDotPrefixedSegment`）：
// 本函数把「某段以 `..` 开头」当作合法段名（`/repo/..foo` 算在 `/repo` 内），
// 而 `withinPath` 判它越界。差别真实存在且方向相反，不是写法差异——
// `managedremoval.go` 的删除授权闸门依赖 `withinPath` 的严格语义，
// 放宽它等于让一条外来清单里的 `..foo` 段获得删除授权。
//
// 调用点必须自己保证传入的是该判定该用的形态：想要「解析链接后」，
// 先过 `resolveForContainment`。
func within(path, root string) bool {
	normPath := normForCompare(path)
	normRoot := normForCompare(root)
	if normPath == normRoot {
		return true
	}
	return strings.HasPrefix(normPath, normRoot+string(filepath.Separator))
}
