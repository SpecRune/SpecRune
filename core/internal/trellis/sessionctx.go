package trellis

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// 本文件生成与上游 `get_context.py` 逐字对齐的 SESSION CONTEXT 文本。
//
// 逐字对齐是刻意的：这是注入到 AI 上下文里的内容，任何格式差异都会
// 改变模型对项目的理解。上游用户切过来时，看到的应当是同一份上下文。
//
// 唯一登记偏差：PATHS 段的 Archive 行（规格 §17）。归档路径不进注入文本，
// agent 就拿「Tasks: .trellis/tasks/」外推出不存在的 `.trellis/tasks-archive`
// （2026-09-26 实录）——一行静态路径换掉一类反复的路径幻觉，收益大于逐字一致。

// GitInfo 是一个仓库的 git 状态快照。
type GitInfo struct {
	Name               string   `json:"name,omitempty"`
	Path               string   `json:"path,omitempty"`
	IsRepo             bool     `json:"isRepo"`
	Branch             string   `json:"branch"`
	IsClean            bool     `json:"isClean"`
	UncommittedChanges int      `json:"uncommittedChanges"`
	StatusShort        []string `json:"statusShort,omitempty"`
	RecentCommits      []Commit `json:"recentCommits"`
}

// CollectRootGitInfo 收集仓库根的 git 状态。
//
// 非 git 仓库时不假装「干净」——上游特意区分了这三种情况，
// 因为把「不是仓库」显示成「无改动」会误导模型。
func CollectRootGitInfo(repoRoot string) GitInfo {
	if !IsGitWorktree(repoRoot) {
		return GitInfo{IsRepo: false}
	}
	status := GitStatusPorcelain(repoRoot)
	return GitInfo{
		IsRepo:             true,
		Branch:             GitBranch(repoRoot),
		IsClean:            len(status) == 0,
		UncommittedChanges: len(status),
		StatusShort:        GitStatusShort(repoRoot),
		RecentCommits:      GitLogOneline(repoRoot, 5),
	}
}

// CollectPackageGitInfo 收集标记为独立仓库的包的 git 状态。
func CollectPackageGitInfo(repoRoot string, cfg *Config) []GitInfo {
	gitPkgs := cfg.GitPackages()
	if len(gitPkgs) == 0 {
		return nil
	}
	names := make([]string, 0, len(gitPkgs))
	for name := range gitPkgs {
		names = append(names, name)
	}
	sort.Strings(names)

	var out []GitInfo
	for _, name := range names {
		rel := gitPkgs[name]
		dir := filepath.Join(repoRoot, rel)
		if _, err := os.Stat(filepath.Join(dir, ".git")); err != nil {
			continue
		}
		status := GitStatusPorcelain(dir)
		if status == nil {
			continue
		}
		out = append(out, GitInfo{
			Name:               name,
			Path:               rel,
			IsRepo:             true,
			Branch:             GitBranch(dir),
			IsClean:            len(status) == 0,
			UncommittedChanges: len(status),
			RecentCommits:      GitLogOneline(dir, 5),
		})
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
	Journal      ContextJournal  `json:"journal"`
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

// ContextJournal 是 journal 文件信息。
type ContextJournal struct {
	File      string `json:"file"`
	Lines     int    `json:"lines"`
	NearLimit bool   `json:"nearLimit"`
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
	// WorktreePath 是任务开工所在的 linked worktree 根绝对路径（§49）；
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
	// 为什么需要这个开关：稳定段渲染（RenderSessionStable）根本不读 git——易变
	// 内容禁入稳定段是前缀稳定的前提（§4.3-1）——但 git 采集发生在构建阶段，
	// 与渲染模式无关，于是 `mode=stable` 白跑一遍实测约 372ms 的 git 调用
	// （§26.2 预算表自己记着这个数）。三个 mode 实测同档（~466ms）就是这个原因。
	SkipGit bool
}

// BuildSessionContext 收集会话上下文数据。
//
// 一次遍历收集任务、状态与进度，避免像上游那样在多个函数里重复扫描。
//
// 只有渲染稳定段且不需要完整 JSON 时才应传 SkipGit：git 是构建阶段最贵的一步，
// 而它在稳定段里没有任何读者。完整 JSON 输出仍需 git（那是要给人看的完整快照，
// 不是渲染结果），拿不准就别开这个开关。
func BuildSessionContext(repoRoot, contextKey string, opts SessionBuildOptions) (*SessionContext, error) {
	cfg, err := LoadConfig(repoRoot)
	if err != nil {
		return nil, err
	}
	dev := Developer(repoRoot)
	ctx := &SessionContext{
		ContextKey: contextKey,
		Developer:  dev,
		RepoRoot:   repoRoot,
		ProjectVer: ReadProjectVersion(repoRoot),
		NotInit:    dev == "",
		Tasks: ContextTasks{
			Directory: DirWorkflow + "/" + DirTasks,
		},
		SchemaMarker: "specrune/1",
	}
	if !opts.SkipGit {
		ctx.Git = CollectRootGitInfo(repoRoot)
		ctx.PackageGit = CollectPackageGitInfo(repoRoot, cfg)
	}

	tasks, err := IterActiveTasks(TasksDir(repoRoot))
	if err != nil {
		return nil, err
	}
	statuses := StatusMap(tasks)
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
		if t, loadErr := LoadTask(mustAbs(repoRoot, active.TaskRef)); loadErr == nil && t != nil {
			ctx.CurrentTask = &CurrentTask{
				Path:         NormalizeTaskRef(active.TaskRef),
				Name:         t.Name(),
				Title:        t.Title,
				Status:       t.Status,
				CreatedAt:    t.CreatedAt(),
				Description:  t.Description(),
				Source:       active.Describe(),
				ContextKey:   active.ContextKey,
				Stale:        active.Stale,
				HasPRD:       fileExists(t.PRDPath()),
				WorktreePath: str(t.Raw["worktree_path"]),
			}
		}
	}

	for _, t := range tasks {
		// MY TASKS 是注入给 agent 的「在手工作」：已完成与已取消的都不是。
		// 用 IsActiveTask 而不是 !IsUnboundStatus——§36 收窄后者之后它只剩
		// canceled，completed 会重新混进来，那正是 §35 修掉的既有不一致。
		// task list 不过滤，用户仍能看到待归档的取消任务。
		if dev != "" && t.Assignee == dev && IsActiveTask(t.Status) {
			ctx.MyTasks = append(ctx.MyTasks, MyTask{
				Dir:       t.DirName,
				Title:     t.Title,
				Status:    t.Status,
				Priority:  t.Priority,
				Children:  t.Children,
				ChildDone: countDone(t.Children, statuses),
				Parent:    t.Parent,
				Meta:      t.Meta(),
			})
		}
	}

	if journal := ActiveJournalFile(repoRoot); journal != "" {
		lines := CountLines(journal)
		rel := filepath.ToSlash(filepath.Join(DirWorkflow, DirWorkspace, dev, filepath.Base(journal)))
		ctx.Journal = ContextJournal{
			File:      rel,
			Lines:     lines,
			NearLimit: lines > 1800,
		}
	}

	// 最近会话摘要（stable 段消费，见 appendTimelineSection）。条数用包内缺省，
	// 不走配置：只有一个消费者时，常量比配置项少一条需要同步的路径。
	ctx.Timeline = RecentTimeline(repoRoot, TimelineDefaultLimit)

	ctx.Status = DeriveWorkflowStatus(active)
	return ctx, nil
}

// RenderSessionText 生成与上游逐字对齐的 SESSION CONTEXT 文本。
func RenderSessionText(ctx *SessionContext, cfg *Config) string {
	lines := sessionHeader("SESSION CONTEXT")
	lines, ok := appendDeveloperSection(lines, ctx)
	if !ok {
		return strings.Join(lines, "\n")
	}
	lines = appendGitSection(lines, ctx)
	lines = appendCurrentTaskSection(lines, ctx)
	lines = appendActiveTasksSection(lines, ctx)
	lines = appendMyTasksSection(lines, ctx)
	lines = appendJournalSection(lines, ctx, cfg)
	if section := RenderPackagesSection(ctx.RepoRoot, cfg, ctx.ContextKey); section != "" {
		lines = append(lines, section, "")
	}
	lines = appendPathsSection(lines, ctx)
	return strings.Join(lines, "\n")
}

// RenderSessionStable 只渲染会话内不变的上下文：身份、包布局、路径。
//
// 与 RenderSessionVolatile 配对使用：稳定部分进 pi 的 systemPrompt 段（前缀
// 缓存安全），易变部分按变化走 append-only 消息（规格 §4.3-1）。default 模式
// 的 RenderSessionText 仍逐字节保留既有输出，本函数不改变它。
func RenderSessionStable(ctx *SessionContext, cfg *Config) string {
	lines := sessionHeader("SESSION CONTEXT (STABLE)")
	lines, ok := appendDeveloperSection(lines, ctx)
	if !ok {
		return strings.Join(lines, "\n")
	}
	if section := RenderPackagesSection(ctx.RepoRoot, cfg, ctx.ContextKey); section != "" {
		lines = append(lines, section, "")
	}
	lines = appendTimelineSection(lines, ctx)
	lines = appendPathsSection(lines, ctx)
	return strings.Join(lines, "\n")
}

// RenderSessionVolatile 只渲染会随会话推进变化的上下文：git 状态、当前任务、
// 活跃任务清单、journal 行数。供逐轮增量注入使用。
func RenderSessionVolatile(ctx *SessionContext, cfg *Config) string {
	lines := sessionHeader("SESSION CONTEXT (VOLATILE)")
	if ctx.NotInit {
		return strings.Join(lines, "\n")
	}
	lines = appendGitSection(lines, ctx)
	lines = appendCurrentTaskSection(lines, ctx)
	lines = appendActiveTasksSection(lines, ctx)
	lines = appendMyTasksSection(lines, ctx)
	lines = appendJournalSection(lines, ctx, cfg)
	lines = append(lines, "========================================")
	return strings.Join(lines, "\n")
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

func appendCurrentTaskSection(lines []string, ctx *SessionContext) []string {
	lines = append(lines, "## CURRENT TASK")
	if ctx.CurrentTask != nil {
		cur := ctx.CurrentTask
		lines = append(lines, "Path: "+cur.Path)
		lines = append(lines, "Source: "+cur.Source)
		if cur.WorktreePath != "" {
			// 只在有值时才增行：未用 worktree 的任务输出必须逐字节不变（§49）。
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
			lines = append(lines, "Description: "+cur.Description)
		}
		if cur.Stale {
			lines = append(lines, "[!] 该任务目录已不存在（指针失效），请用 task start 重新绑定")
		}
		if cur.HasPRD {
			lines = append(lines, "")
			lines = append(lines, "[!] This task has prd.md - read it for task details")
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
		progress := ChildrenProgress(t.Children, statuses)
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
			progress := ChildrenProgress(t.Children, statuses)
			lines = append(lines, fmt.Sprintf("- [%s] %s (%s)%s", t.Priority, t.Title, t.Status, progress))
		}
	}
	lines = append(lines, "")
	return lines
}

// appendTimelineSection 追加最近会话摘要段（stable 专用）。
//
// 放 stable 而非 volatile：journal 条目只在 finish-work 写一次，会话中途永不变，
// 符合 stable「会话内不变」的定义；放进逐轮面是白付每轮字节。
//
// 段名不叫 `JOURNAL FILE` —— 那个字样属于 volatile（`appendJournalSection`，说的是
// 「日志文件在哪、写到第几行」），且被 `TestRenderSessionStableExcludesVolatile`
// 列为 stable 的禁用词。这里要说的是「已发生过什么」，不是「文件在哪」。
//
// 无条目时整段省略，不输出空标题。
func appendTimelineSection(lines []string, ctx *SessionContext) []string {
	if len(ctx.Timeline) == 0 {
		return lines
	}
	lines = append(lines, "## RECENT SESSIONS")
	lines = append(lines, RenderTimelineLines(ctx.Timeline)...)
	// 一行说完两条路由，不复述选项形式（那些在 `session log --help` 里）：这段每轮
	// 都注入，元信息本身就是成本——dogfood 初版两行提示语占 130 字节，约为整段 1/6。
	lines = append(lines,
		"Detail: specrune session log | decision rationale: specrune mem",
		"")
	return lines
}

func appendJournalSection(lines []string, ctx *SessionContext, cfg *Config) []string {
	lines = append(lines, "## JOURNAL FILE")
	if ctx.Journal.File != "" {
		lines = append(lines, "Active file: "+ctx.Journal.File)
		lines = append(lines, fmt.Sprintf("Line count: %d / %d", ctx.Journal.Lines, cfg.MaxJournalLines()))
		if ctx.Journal.NearLimit {
			lines = append(lines, "[!] WARNING: Approaching "+itoa(cfg.MaxJournalLines())+" line limit!")
		}
	} else {
		lines = append(lines, "No journal file found")
	}
	lines = append(lines, "")
	return lines
}

func appendPathsSection(lines []string, ctx *SessionContext) []string {
	lines = append(lines, "## PATHS")
	lines = append(lines, "Workspace: "+DirWorkflow+"/"+DirWorkspace+"/"+ctx.Developer+"/")
	lines = append(lines, "Tasks: "+DirWorkflow+"/"+DirTasks+"/")
	lines = append(lines, "Spec: "+DirWorkflow+"/"+DirSpec+"/")
	// 规格 §17（登记偏差）：上游 PATHS 段没有归档路径，agent 冷启动只能凭
	// 上面的 Tasks 行猜，实测猜出 `.trellis/tasks-archive`。静态行，不影响前缀缓存。
	lines = append(lines, "Archive: "+DirWorkflow+"/"+DirTasks+"/"+DirArchive+"/<YYYY-MM>/")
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
			progress := ChildrenProgress(t.Children, statuses)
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
	abs, err := ResolveTaskRef(ref, repoRoot)
	if err != nil {
		return filepath.Join(repoRoot, filepath.FromSlash(NormalizeTaskRef(ref)))
	}
	return abs
}
