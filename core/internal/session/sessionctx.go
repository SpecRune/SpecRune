package session

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"specrune/internal/config"
	"specrune/internal/disk"
	"specrune/internal/task"
)

// sessionctx.go 生成与上游 get_context.py 逐字对齐的 SESSION CONTEXT 文本。
//
// 逐字对齐是刻意的：这是注入给模型的内容，任何格式差异都会改变它对项目的理解。
//
// 唯一登记偏差：PATHS 段的 Archive 行（req:sessions-memory#archive-path-self-discovery）。归档路径
// 不进注入文本，agent 就会从「Tasks: .specrune/tasks/」外推出不存在的
// `.specrune/tasks-archive`——一行静态路径换掉一类反复的路径幻觉。
//
// default 模式保持与上游逐字一致；逐轮注入面（volatile）另行刻意瘦身：不列最近提交、
// 改动最多 5 条、ACTIVE/MY TASKS 合并成一段。每轮都付的字节与「会话启动快照」不是
// 同一个预算（req:consistency#breadcrumb-routing R6 的同一判据）。
const (
	volatileStatusLimit = 5
	// volatileTaskLimit 是 TASKS 段最多列出的任务条数，其余以 `...N more` 概括。
	volatileTaskLimit = 10
	// currentTaskDescriptionRunes 是 CURRENT TASK 段 Description 的字符上限。
	currentTaskDescriptionRunes = 200
)

type GitInfo struct {
	Name               string        `json:"name,omitempty"`
	Path               string        `json:"path,omitempty"`
	IsRepo             bool          `json:"isRepo"`
	Branch             string        `json:"branch"`
	IsClean            bool          `json:"isClean"`
	UncommittedChanges int           `json:"uncommittedChanges"`
	StatusShort        []string      `json:"statusShort,omitempty"`
	RecentCommits      []disk.Commit `json:"recentCommits"`
}

// collectWorktreeGitInfo 采集单个工作树的 git 快照。ok=false 表示 status 取不到
// （不是工作树、索引被锁、git 缺失），调用方据此决定是降级还是跳过。
//
// `status --porcelain` 与 `status --short` 是同一份输出的两个稳定别名，只跑一次，
// 同一份结果同时喂 `StatusShort`。`rev-parse --is-inside-work-tree` 也不预跑——
// 它在成功路径上是一次纯浪费，只在 status 失败时才补跑一次来判断「是不是仓库」。
func collectWorktreeGitInfo(dir, name, rel string) (GitInfo, bool) {
	code, out, _ := disk.RunGit([]string{"status", "--porcelain"}, dir)
	if code != 0 {
		return GitInfo{}, false
	}
	status := disk.NonEmptyLines(out)
	return GitInfo{
		Name:               name,
		Path:               rel,
		IsRepo:             true,
		Branch:             disk.GitBranch(dir),
		IsClean:            len(status) == 0,
		UncommittedChanges: len(status),
		StatusShort:        status,
		RecentCommits:      disk.GitLogOneline(dir, 5),
	}, true
}

// CollectRootGitInfo 收集仓库根的 git 状态。
//
// 非 git 仓库时不假装「干净」——上游特意区分了这三种情况，
// 因为把「不是仓库」显示成「无改动」会误导模型。
func CollectRootGitInfo(repoRoot string) GitInfo {
	if info, ok := collectWorktreeGitInfo(repoRoot, "", ""); ok {
		return info
	}
	if !disk.IsGitWorktree(repoRoot) {
		return GitInfo{IsRepo: false}
	}
	// 是工作树但 status 取不到：沿用「仓库、零改动」的既有语义，不改判定。
	return GitInfo{
		IsRepo:        true,
		Branch:        disk.GitBranch(repoRoot),
		IsClean:       true,
		RecentCommits: disk.GitLogOneline(repoRoot, 5),
	}
}

// CollectPackageGitInfo 收集标记为独立仓库的包的 git 状态。
func CollectPackageGitInfo(repoRoot string, cfg *config.Config) []GitInfo {
	return collectPackageGitInfos(repoRoot, cfg)
}

// collectSessionGit 并发采集根仓与各包子仓库，返回 (根, 包子仓库)。
//
// 串行时 volatile 段的 git 成本是「根 + Σ包子仓库」：有 N 个独立包子仓库就慢 N 倍，
// 而预算只有 800ms。并发后降到 max(根, 最慢的包子仓库)，与包子仓库数量无关
// （req:architecture#bridge-budget-tiers）。
func collectSessionGit(repoRoot string, cfg *config.Config) (GitInfo, []GitInfo) {
	var root GitInfo
	var pkgs []GitInfo
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		root = CollectRootGitInfo(repoRoot)
	}()
	go func() {
		defer wg.Done()
		pkgs = collectPackageGitInfos(repoRoot, cfg)
	}()
	wg.Wait()
	return root, pkgs
}

// collectPackageGitInfos 并发采集各包子仓库。各 goroutine 只写自己那格，无锁。
func collectPackageGitInfos(repoRoot string, cfg *config.Config) []GitInfo {
	type pkgTarget struct{ name, rel, dir string }

	var targets []pkgTarget
	if cfg != nil {
		gitPkgs := cfg.GitPackages()
		names := make([]string, 0, len(gitPkgs))
		for name := range gitPkgs {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			rel := gitPkgs[name]
			dir := filepath.Join(repoRoot, rel)
			if _, err := os.Stat(filepath.Join(dir, ".git")); err != nil {
				continue
			}
			targets = append(targets, pkgTarget{name: name, rel: rel, dir: dir})
		}
	}
	if len(targets) == 0 {
		return nil
	}

	pkgOK := make([]bool, len(targets))
	pkgInfos := make([]GitInfo, len(targets))
	var wg sync.WaitGroup
	for i, t := range targets {
		wg.Go(func() {
			pkgInfos[i], pkgOK[i] = collectWorktreeGitInfo(t.dir, t.name, t.rel)
		})
	}
	wg.Wait()

	var out []GitInfo
	for i := range targets {
		if pkgOK[i] {
			out = append(out, pkgInfos[i])
		}
	}
	return out
}

// SessionContext 是会话上下文的完整数据（对应 --json 模式）。
type SessionContext struct {
	// ContextKey 仅用于后续渲染，沿用入口身份，不改变 JSON 格式。
	ContextKey   string          `json:"-"`
	Developer    string          `json:"developer"`
	Git          GitInfo         `json:"git"`
	PackageGit   []GitInfo       `json:"packageGit,omitempty"`
	Tasks        ContextTasks    `json:"tasks"`
	Timeline     []TimelineEntry `json:"timeline,omitempty"`
	CurrentTask  *CurrentTask    `json:"currentTask,omitempty"`
	MyTasks      []MyTask        `json:"myTasks,omitempty"`
	Source       string          `json:"source"`
	Status       string          `json:"status"`
	NotInit      bool            `json:"notInitialized,omitempty"`
	RepoRoot     string          `json:"repoRoot"`
	ProjectVer   string          `json:"projectVersion,omitempty"`
	SchemaMarker string          `json:"schema,omitempty"`
}

// ContextTasks 是任务聚合信息。
type ContextTasks struct {
	Active    []TaskBrief `json:"active"`
	Directory string      `json:"directory"`
}

// TaskBrief 是上下文里的任务精简形式。
type TaskBrief struct {
	Dir      string   `json:"dir"`
	Name     string   `json:"name"`
	Status   string   `json:"status"`
	Assignee string   `json:"assignee,omitempty"`
	Children []string `json:"children"`
	Parent   string   `json:"parent,omitempty"`
}

// CurrentTask 是活跃任务信息。
type CurrentTask struct {
	Path        string `json:"path"`
	Name        string `json:"name"`
	Title       string `json:"title,omitempty"`
	Status      string `json:"status"`
	CreatedAt   string `json:"createdAt,omitempty"`
	Description string `json:"description,omitempty"`
	Source      string `json:"source"`
	ContextKey  string `json:"contextKey,omitempty"`
	Stale       bool   `json:"stale,omitempty"`
	HasPRD      bool   `json:"hasPrd"`
	// Online 表示任务正文在远端 issue（external_tracker.mode: online）：此时
	// HasPRD 看的是正文缓存里的 prd 分节，读正文的命令也不是 cat prd.md。
	Online bool `json:"online,omitempty"`
	// WorktreePath 是任务开工所在的 linked worktree 根绝对路径（req:sessions-memory#task-worktree-path-record）；
	// 主检出内为空、不展示，故空值省键。
	WorktreePath string `json:"worktreePath,omitempty"`
}

// MyTask 是「分配给我」的任务。
type MyTask struct {
	Dir       string         `json:"dir"`
	Title     string         `json:"title"`
	Status    string         `json:"status"`
	Priority  string         `json:"priority"`
	Children  []string       `json:"children"`
	ChildDone int            `json:"childrenDone"`
	Parent    string         `json:"parent,omitempty"`
	Meta      map[string]any `json:"meta,omitempty"`
}

// SessionBuildOptions 是 BuildSessionContext 的采集开关。
type SessionBuildOptions struct {
	// SkipGit 不采集 git 状态（仓库根 status/branch/log 与包子仓库）。
	//
	// 稳定段渲染（RenderSessionStable）根本不读 git——易变内容禁入稳定段是前缀稳定的前提
	// （req:injection-chain#injection-pipeline-hard-constraints）——但 git 采集发生在构建阶段、
	// 与渲染模式无关，于是 mode=stable 会白跑一遍最贵的 git 调用
	// （req:architecture#bridge-budget-tiers）。
	SkipGit bool
}

// BuildSessionContext 收集会话上下文数据。
//
// 只有渲染稳定段且不需要完整 JSON 时才应传 SkipGit：完整 JSON 输出要给人看完整快照，
// 仍需 git，拿不准就别开这个开关。
func BuildSessionContext(repoRoot, contextKey string, opts SessionBuildOptions) (*SessionContext, error) {
	cfg, err := config.LoadConfig(repoRoot)
	if err != nil {
		return nil, err
	}
	dev := disk.Developer(repoRoot)
	ctx := &SessionContext{
		ContextKey: contextKey,
		Developer:  dev,
		RepoRoot:   repoRoot,
		ProjectVer: config.ReadProjectVersion(repoRoot),
		NotInit:    dev == "",
		Tasks: ContextTasks{
			Directory: disk.DirWorkflow + "/" + disk.DirTasks,
		},
		SchemaMarker: "specrune/1",
	}
	if !opts.SkipGit {
		ctx.Git, ctx.PackageGit = collectSessionGit(repoRoot, cfg)
	}

	tasks, err := task.IterActiveTasks(disk.TasksDir(repoRoot))
	if err != nil {
		return nil, err
	}
	statuses := task.StatusMap(tasks)
	for _, t := range tasks {
		ctx.Tasks.Active = append(ctx.Tasks.Active, TaskBrief{
			Dir:      t.DirName,
			Name:     t.Name(),
			Status:   t.Status,
			Assignee: t.Assignee,
			Children: t.Children,
			Parent:   t.Parent,
		})
	}

	active := ResolveActiveTask(repoRoot, contextKey)
	ctx.Source = active.Describe()
	if active.TaskRef != "" {
		if t, loadErr := task.LoadTask(mustAbs(repoRoot, active.TaskRef)); loadErr == nil && t != nil {
			ctx.CurrentTask = &CurrentTask{
				Path:         disk.NormalizeTaskRef(active.TaskRef),
				Name:         t.Name(),
				Title:        t.Title,
				Status:       t.Status,
				CreatedAt:    t.CreatedAt(),
				Description:  t.Description(),
				Source:       active.Describe(),
				ContextKey:   active.ContextKey,
				Stale:        active.Stale,
				HasPRD:       task.TaskHasPRD(repoRoot, t),
				Online:       config.IsOnlineTracker(repoRoot),
				WorktreePath: str(t.Raw["worktree_path"]),
			}
		}
	}

	for _, t := range tasks {
		// MY TASKS 是注入给 agent 的「在手工作」：已完成与已取消的都不是。必须用
		// IsActiveTask 而不是 !IsUnboundStatus——后者在 req:task-lifecycle#terminal-state-done-merge
		// 收窄后只剩 canceled，completed 会重新混进来——那正是 req:task-lifecycle#task-cancel-and-setmeta 修掉的既有不一致。task list 不过滤，用户仍能看到待归档的
		// 取消任务。
		if dev != "" && t.Assignee == dev && task.IsActiveTask(t.Status) {
			ctx.MyTasks = append(ctx.MyTasks, MyTask{
				Dir:       t.DirName,
				Title:     t.Title,
				Status:    t.Status,
				Priority:  t.Priority,
				Children:  t.Children,
				ChildDone: task.CountDone(t.Children, statuses),
				Parent:    t.Parent,
				Meta:      t.Meta(),
			})
		}
	}

	// 最近会话摘要（volatile 段消费，见 appendTimelineSection）。条数用包内缺省，
	// 不走配置：只有一个消费者时，常量比配置项少一条需要同步的路径。
	ctx.Timeline = RecentTimeline(repoRoot, TimelineDefaultLimit)

	ctx.Status = DeriveWorkflowStatus(active)
	return ctx, nil
}

// RenderSessionText 生成与上游逐字对齐的 SESSION CONTEXT 文本。
func RenderSessionText(ctx *SessionContext, cfg *config.Config) string {
	lines := sessionHeader("SESSION CONTEXT")
	lines, ok := appendDeveloperSection(lines, ctx)
	if !ok {
		return strings.Join(lines, "\n")
	}
	lines = appendGitSection(lines, ctx)
	lines = AppendCurrentTaskSection(lines, ctx, false)
	lines = appendActiveTasksSection(lines, ctx)
	lines = appendMyTasksSection(lines, ctx)
	if section := RenderPackagesSection(ctx.RepoRoot, cfg, ctx.ContextKey); section != "" {
		lines = append(lines, section, "")
	}
	lines = appendPathsSection(lines, ctx)
	return strings.Join(lines, "\n")
}

// RenderSessionStable 只渲染会话内不变的上下文：身份、包布局、路径。
//
// 与 RenderSessionVolatile 配对使用：稳定部分进宿主的结构化 prompt 段（前缀
// 缓存安全），易变部分按变化走 append-only 消息（req:injection-chain#injection-pipeline-hard-constraints）。default 模式
// 的 RenderSessionText 仍逐字节保留既有输出，本函数不改变它。
//
// 时间线不在这里：会话记录会被并行会话或收尾写入，长会话中途就会变；放进稳定段等于
// 让 system prompt 的前缀随一次 `session record` 全废（本仓 issue #199 的实测）。
func RenderSessionStable(ctx *SessionContext, cfg *config.Config) string {
	lines := sessionHeader("SESSION CONTEXT (STABLE)")
	lines, ok := appendDeveloperSection(lines, ctx)
	if !ok {
		return strings.Join(lines, "\n")
	}
	if section := RenderPackagesSection(ctx.RepoRoot, cfg, ctx.ContextKey); section != "" {
		lines = append(lines, section, "")
	}
	lines = appendPathsSection(lines, ctx)
	return strings.Join(lines, "\n")
}

// RenderSessionVolatile 只渲染会随会话推进变化的上下文：git 状态、当前任务、
// 活跃任务清单与本会话之前最近一次记录的摘要。供逐轮增量注入使用。
//
// 与 default 的差别是刻意的：volatile 每轮都付一次，最近提交整段不要、改动行截到
// 5 条、任务清单一段说完。default 是与上游对齐的会话启动快照，不受此影响。
func RenderSessionVolatile(ctx *SessionContext, cfg *config.Config) string {
	lines := sessionHeader("SESSION CONTEXT (VOLATILE)")
	if ctx.NotInit {
		return strings.Join(lines, "\n")
	}
	lines = appendGitStatusSection(lines, ctx)
	lines = AppendCurrentTaskSection(lines, ctx, true)
	lines = appendTimelineSection(lines, ctx)
	lines = appendTasksSection(lines, ctx)
	lines = append(lines, "========================================")
	return strings.Join(lines, "\n")
}

// RenderSessionCurrent 只渲染「当前任务 + 状态」（`context --mode current`）。
//
// 这是给「我只需要知道自己在哪个任务上」的 agent 的最小答案：不含 git、包、
// 任务树与会话时间线。无活跃任务时也明确说 none——退出码仍是 0，
// 「没有任务」是正常状态，不是命令失败。
func RenderSessionCurrent(ctx *SessionContext) string {
	if ctx.CurrentTask == nil {
		return "Task: (none)"
	}
	t := ctx.CurrentTask
	line := "Task: " + t.Path + " (" + t.Status + ")"
	if t.Title != "" {
		line += " — " + t.Title
	}
	return line
}

func sessionHeader(title string) []string {
	return []string{
		"========================================",
		title,
		"========================================",
		"",
	}
}

// appendDeveloperSection 追加开发者身份段。第二返回值为 false 表示未初始化，
// 调用方应立即收尾返回（与上游在 ERROR 行后截断文本一致）。
func appendDeveloperSection(lines []string, ctx *SessionContext) ([]string, bool) {
	lines = append(lines, "## DEVELOPER")
	if ctx.NotInit {
		lines = append(lines,
			"ERROR: Not initialized. Run: specrune init --developer <name>")
		return lines, false
	}
	lines = append(lines, "Name: "+ctx.Developer, "")
	return lines, true
}

func appendGitSection(lines []string, ctx *SessionContext) []string {
	lines = appendGitContext(lines, ctx.Git, "")
	for _, pkg := range ctx.PackageGit {
		lines = appendGitContext(lines, pkg, fmt.Sprintf(" (%s: %s)", pkg.Name, pkg.Path))
	}
	return lines
}

// appendGitStatusSection 是 volatile 专用的紧凑 git 段：只要 branch 与变更数，
// 脏时最多列 volatileStatusLimit 条改动，最近提交整段不要。
//
// 最近提交在会话内基本不变，逐轮重发是纯浪费；default 模式仍走 appendGitSection
// 以保持与上游逐字一致。
func appendGitStatusSection(lines []string, ctx *SessionContext) []string {
	lines = appendGitStatusLine(lines, ctx.Git, "")
	for _, pkg := range ctx.PackageGit {
		lines = appendGitStatusLine(lines, pkg, fmt.Sprintf(" (%s: %s)", pkg.Name, pkg.Path))
	}
	return lines
}

func appendGitStatusLine(lines []string, g GitInfo, suffix string) []string {
	lines = append(lines, "## GIT STATUS"+suffix)
	if !g.IsRepo {
		lines = append(lines,
			"Root is not a Git repository.",
			"Run Git commands from the package repository paths listed below.")
		lines = append(lines, "")
		return lines
	}
	if g.IsClean {
		lines = append(lines, "Branch: "+g.Branch+" · clean")
	} else {
		// 变更计数与 branch 同一行：脏工作区的每轮注入只该多出「有多少改动 +
		// 至多 5 条路径」，不该为一行标题再付一次。
		lines = append(lines, fmt.Sprintf("Branch: %s · %d change(s)", g.Branch, g.UncommittedChanges))
		limit := min(len(g.StatusShort), volatileStatusLimit)
		lines = append(lines, g.StatusShort[:limit]...)
	}
	lines = append(lines, "")
	return lines
}

// clip 为 true 时把 Description 截到 currentTaskDescriptionRunes。只有 volatile 传 true：
// default 是与上游逐字对齐的会话启动快照，截断它属格式漂移，不是预算决策。
func AppendCurrentTaskSection(lines []string, ctx *SessionContext, clip bool) []string {
	lines = append(lines, "## CURRENT TASK")
	if ctx.CurrentTask != nil {
		cur := ctx.CurrentTask
		lines = append(lines, "Path: "+cur.Path)
		lines = append(lines, "Source: "+cur.Source)
		if cur.WorktreePath != "" {
			// 只在有值时才增行：未用 worktree 的任务输出必须逐字节不变（req:sessions-memory#task-worktree-path-record）。
			lines = append(lines, "Worktree: "+cur.WorktreePath)
		}
		lines = append(lines, "Name: "+cur.Name)
		lines = append(lines, "Status: "+cur.Status)
		if cur.CreatedAt != "" {
			lines = append(lines, "Created: "+cur.CreatedAt)
		} else {
			lines = append(lines, "Created: unknown")
		}
		if cur.Description != "" {
			// Description 可能是一整段 PRD 摘录；逐轮注入只给识别任务所需的前 200 字符
			// （rune 粒度，UTF-8 安全）。完整内容在 prd.md，紧跟其后的提示行指向它。
			desc := cur.Description
			if clip {
				desc = clipDescription(desc, currentTaskDescriptionRunes)
			}
			lines = append(lines, "Description: "+desc)
		}
		if cur.Stale {
			lines = append(lines, "[!] 该任务目录已不存在（指针失效），请用 task start 重新绑定")
		}
		if cur.HasPRD {
			lines = append(lines, "")
			if cur.Online {
				lines = append(lines, "[!] This task's PRD lives in the tracker issue - read it with `specrune task doc "+cur.Name+" prd`")
			} else {
				lines = append(lines, "[!] This task has prd.md - read it for task details")
			}
		} else if cur.Online {
			lines = append(lines, "")
			lines = append(lines, "[!] 在线模式：正文缓存缺失，先跑 `specrune task doc "+cur.Name+" --refresh`")
		}
	} else {
		lines = append(lines, "(none)")
	}
	lines = append(lines, "")
	return lines
}

// taskIndex 由活跃任务清单建立按目录名的状态索引，供 ACTIVE / MY TASKS 两段共用。
func taskIndex(ctx *SessionContext) (map[string]string, map[string]TaskBrief) {
	statuses := map[string]string{}
	byDir := map[string]TaskBrief{}
	for _, t := range ctx.Tasks.Active {
		statuses[t.Dir] = t.Status
		byDir[t.Dir] = t
	}
	return statuses, byDir
}

func appendActiveTasksSection(lines []string, ctx *SessionContext) []string {
	lines = append(lines, "## ACTIVE TASKS")
	statuses, byDir := taskIndex(ctx)
	dirs := make([]string, 0, len(byDir))
	for d := range byDir {
		dirs = append(dirs, d)
	}
	sort.Strings(dirs)

	count := 0
	var printTree func(dir string, indent int)
	printTree = func(dir string, indent int) {
		t, ok := byDir[dir]
		if !ok {
			return
		}
		progress := task.ChildrenProgress(t.Children, statuses)
		lines = append(lines, fmt.Sprintf("%s- %s/ (%s)%s @%s",
			strings.Repeat("  ", indent), dir, t.Status, progress, dashIfEmpty(t.Assignee)))
		count++
		for _, child := range t.Children {
			printTree(child, indent+1)
		}
	}
	for _, d := range dirs {
		if byDir[d].Parent == "" {
			printTree(d, 0)
		}
	}
	if count == 0 {
		lines = append(lines, "(no active tasks)")
	}
	lines = append(lines, fmt.Sprintf("Total: %d active task(s)", count), "")
	return lines
}

func appendMyTasksSection(lines []string, ctx *SessionContext) []string {
	lines = append(lines, "## MY TASKS (Assigned to me)")
	if len(ctx.MyTasks) == 0 {
		lines = append(lines, "(no tasks assigned to you)")
	} else {
		statuses, _ := taskIndex(ctx)
		for _, t := range ctx.MyTasks {
			progress := task.ChildrenProgress(t.Children, statuses)
			lines = append(lines, fmt.Sprintf("- [%s] %s (%s)%s", t.Priority, t.Title, t.Status, progress))
		}
	}
	lines = append(lines, "")
	return lines
}

// appendTasksSection 是 volatile 专用的合并任务段：ACTIVE TASKS 与 MY TASKS 各列
// 一遍同一批任务，在多数项目里两份清单几乎重合，每轮为此付双份字节。
//
// 合并后只列一次，把「分配给我」降级为行尾 `@me` 标记；空状态一行说完；
// 超过 volatileTaskLimit 条的任务用 `...N more` 概括（父任务进度已给出比例，
// 不列全也不丢「还有多少」）。
func appendTasksSection(lines []string, ctx *SessionContext) []string {
	lines = append(lines, "## TASKS")
	statuses, byDir := taskIndex(ctx)
	dirs := make([]string, 0, len(byDir))
	for d := range byDir {
		dirs = append(dirs, d)
	}
	sort.Strings(dirs)

	var entries []string
	var walk func(dir string, indent int)
	walk = func(dir string, indent int) {
		t, ok := byDir[dir]
		if !ok {
			return
		}
		progress := task.ChildrenProgress(t.Children, statuses)
		entries = append(entries, fmt.Sprintf("%s- %s/ (%s)%s %s",
			strings.Repeat("  ", indent), dir, t.Status, progress, assigneeMarker(t.Assignee, ctx.Developer)))
		for _, child := range t.Children {
			walk(child, indent+1)
		}
	}
	for _, d := range dirs {
		if byDir[d].Parent == "" {
			walk(d, 0)
		}
	}
	if len(entries) == 0 {
		lines = append(lines, "(no active tasks)", "")
		return lines
	}
	limit := min(len(entries), volatileTaskLimit)
	lines = append(lines, entries[:limit]...)
	if rest := len(entries) - limit; rest > 0 {
		lines = append(lines, fmt.Sprintf("...%d more", rest))
	}
	lines = append(lines, "")
	return lines
}

// assigneeMarker 把「分配给我」压成 `@me`：合并后的任务段不再单列 MY TASKS，
// 归属只能靠行尾标记辨别。无归属仍走 `@-`，与既有输出一致。
func assigneeMarker(assignee, developer string) string {
	if developer != "" && assignee == developer {
		return "@me"
	}
	return "@" + dashIfEmpty(assignee)
}

// clipDescription 把描述截到至多 limit 个字符（rune）。省略号计入上限：
// 「200 字符」是硬上限，不是「200 再加一个省略号」。按 rune 不按字节，
// 截断点不会落在 UTF-8 汉字中间。
func clipDescription(s string, limit int) string {
	r := []rune(s)
	if len(r) <= limit {
		return s
	}
	if limit <= 1 {
		return "…"
	}
	return strings.TrimRight(string(r[:limit-1]), " ") + "…"
}

// appendTimelineSection 追加最近会话摘要段（volatile 专用）。
//
// 放 volatile 而非 stable：会话记录会在并行会话收尾或用户手动 record 时写入，长会话
// 中途就会变。stable 是 system prompt 的一部分，那里一变，其后全部前缀缓存失效
// （issue #199：29 万 token 的会话因一次 record 全量重算）。放进逐轮面每轮多付约
// 300 字节，远小于一次全量重算。
//
// 只留最近一条：回答「上次做到哪」一行就够，更早的条目是历史事实而非待办，列出来
// 只会诱导模型执行已过期的动作（与 `session log` 的默认 3 条不同——那个是给人看的
// 查询结果）。完整历史走 `specrune session log`。
//
// 无条目时整段省略，不输出空标题。
func appendTimelineSection(lines []string, ctx *SessionContext) []string {
	if len(ctx.Timeline) == 0 {
		return lines
	}
	entries := ctx.Timeline
	if len(entries) > 1 {
		entries = entries[:1]
	}
	lines = append(lines, "## RECENT SESSIONS")
	lines = append(lines, RenderTimelineLines(entries)...)
	// 一行说完两条路由，不复述选项形式（那些在 `session log --help` 里）：这段每轮
	// 都注入，元信息本身就是成本——dogfood 初版两行提示语占 130 字节，约为整段 1/6。
	lines = append(lines,
		"Detail: specrune session log | decision rationale: specrune mem",
		"")
	return lines
}

func appendPathsSection(lines []string, ctx *SessionContext) []string {
	lines = append(lines, "## PATHS")
	lines = append(lines, "Workspace: "+disk.DirWorkflow+"/"+disk.DirWorkspace+"/"+ctx.Developer+"/")
	lines = append(lines, "Tasks: "+disk.DirWorkflow+"/"+disk.DirTasks+"/")
	lines = append(lines, "Spec: "+disk.DirWorkflow+"/"+disk.DirSpec+"/")
	// req:sessions-memory#archive-path-self-discovery（登记偏差）：上游 PATHS 段没有归档路径，agent 冷启动只能凭
	// 上面的 Tasks 行猜，实测猜出 `.specrune/tasks-archive`。静态行，不影响前缀缓存。
	lines = append(lines, "Archive: "+disk.DirWorkflow+"/"+disk.DirTasks+"/"+disk.DirArchive+"/<YYYY-MM>/")
	lines = append(lines, "")
	lines = append(lines, "========================================")
	return lines
}

func appendGitContext(lines []string, g GitInfo, suffix string) []string {
	lines = append(lines, "## GIT STATUS"+suffix)
	if !g.IsRepo {
		lines = append(lines, "Root is not a Git repository.")
		lines = append(lines, "Run Git commands from the package repository paths listed below.")
	} else {
		lines = append(lines, "Branch: "+g.Branch)
		if g.IsClean {
			lines = append(lines, "Working directory: Clean")
		} else {
			lines = append(lines, fmt.Sprintf("Working directory: %d uncommitted change(s)", g.UncommittedChanges))
			lines = append(lines, "", "Changes:")
			limit := min(len(g.StatusShort), 10)
			lines = append(lines, g.StatusShort[:limit]...)
		}
	}
	lines = append(lines, "")

	lines = append(lines, "## RECENT COMMITS"+suffix)
	switch {
	case !g.IsRepo:
		lines = append(lines, "Root has no Git commit history because it is not a Git repository.")
	case len(g.RecentCommits) > 0:
		for _, c := range g.RecentCommits {
			lines = append(lines, strings.TrimSpace(c.Hash+" "+c.Message))
		}
	default:
		lines = append(lines, "(no commits)")
	}
	lines = append(lines, "")
	return lines
}

// RenderRecordModeText 生成与上游 record 模式对齐的文本。
//
// 用途：会话收尾时提醒「哪些任务该归档了」。
func RenderRecordModeText(ctx *SessionContext, statuses map[string]string) string {
	lines := []string{
		"========================================",
		"SESSION CONTEXT (RECORD MODE)",
		"========================================",
		"",
	}
	if ctx.NotInit {
		lines = append(lines,
			"ERROR: Not initialized. Run: specrune init --developer <name>")
		return strings.Join(lines, "\n")
	}

	lines = append(lines, fmt.Sprintf("## [!!!] MY ACTIVE TASKS (Assigned to %s)", ctx.Developer))
	lines = append(lines, "[!] Review whether any should be archived before recording this session.")
	lines = append(lines, "")
	if len(ctx.MyTasks) == 0 {
		lines = append(lines, "(no active tasks assigned to you)")
	} else {
		for _, t := range ctx.MyTasks {
			progress := task.ChildrenProgress(t.Children, statuses)
			lines = append(lines, fmt.Sprintf("- [%s] %s (%s)%s — %s", t.Priority, t.Title, t.Status, progress, t.Dir))
		}
	}
	lines = append(lines, "")

	lines = appendGitContext(lines, ctx.Git, "")
	for _, pkg := range ctx.PackageGit {
		lines = appendGitContext(lines, pkg, fmt.Sprintf(" (%s: %s)", pkg.Name, pkg.Path))
	}

	lines = append(lines, "## CURRENT TASK")
	if ctx.CurrentTask != nil {
		lines = append(lines, "Path: "+ctx.CurrentTask.Path)
		lines = append(lines, "Source: "+ctx.CurrentTask.Source)
		lines = append(lines, "Name: "+ctx.CurrentTask.Name)
		lines = append(lines, "Status: "+ctx.CurrentTask.Status)
	} else {
		lines = append(lines, "(none)")
	}
	lines = append(lines, "")
	lines = append(lines, "========================================")
	return strings.Join(lines, "\n")
}

func dashIfEmpty(s string) string {
	if strings.TrimSpace(s) == "" {
		return "-"
	}
	return s
}

func mustAbs(repoRoot, ref string) string {
	abs, err := disk.ResolveTaskRef(ref, repoRoot)
	if err != nil {
		return filepath.Join(repoRoot, filepath.FromSlash(disk.NormalizeTaskRef(ref)))
	}
	return abs
}

// str 取 JSON 值里的字符串，非字符串返回空串（会话侧自用的小助手）。
func str(v any) string {
	s, _ := v.(string)
	return s
}
