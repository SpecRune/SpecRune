package daemon

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"specrune/internal/ipc"
	"specrune/internal/platform"
	"specrune/internal/trellis"
)

// handler 处理一条连接上的请求。
type handler struct {
	server *Server
	conn   *ipc.Conn
}

// decodeParams 把请求参数解析成具体类型。
//
// 参数缺失时返回零值而不是报错：本项目几乎所有方法的参数都是「取默认值
// 也能工作」的形状，强制要求客户端传全字段只会让契约更难用。
func decodeParams[T any](req *ipc.Request) (T, *ipc.Error) {
	var out T
	if len(req.Params) == 0 || string(req.Params) == "null" {
		return out, nil
	}
	if err := json.Unmarshal(req.Params, &out); err != nil {
		return out, ipc.NewError(ipc.CodeInvalidParams, "参数解析失败: %v", err)
	}
	return out, nil
}

func internalErr(err error) *ipc.Error {
	if err == nil {
		return nil
	}
	return ipc.NewError(ipc.CodeInternalError, "%s", err.Error())
}

// Handle 分发一条请求。
func (h *handler) Handle(req *ipc.Request) (any, *ipc.Error) {
	switch req.Method {
	case ipc.MethodDaemonPing:
		return h.ping()
	case ipc.MethodDaemonStatus:
		return h.status()
	case ipc.MethodDaemonReload:
		return map[string]any{"ok": true}, nil
	case ipc.MethodDaemonShutdown:
		go h.server.Shutdown()
		return map[string]any{"ok": true}, nil

	case ipc.MethodSessionHandshake:
		return h.handshake(req)
	case ipc.MethodSessionContext:
		return h.sessionContext(req)
	case ipc.MethodSessionRecord:
		return h.sessionRecord(req)

	case ipc.MethodContextCompile:
		return h.contextCompile(req)
	case ipc.MethodContextPackages:
		return h.contextPackages(req)
	case ipc.MethodContextSpecList:
		return h.contextSpecList(req)

	case ipc.MethodWorkflowPhase:
		return h.workflowPhase(req)
	case ipc.MethodWorkflowState:
		return h.workflowState(req)

	case ipc.MethodTaskList:
		return h.taskList(req)
	case ipc.MethodTaskGet:
		return h.taskGet(req)
	case ipc.MethodTaskCreate:
		return h.taskCreate(req)
	case ipc.MethodTaskStart:
		return h.taskStart(req)
	case ipc.MethodTaskCurrent:
		return h.taskCurrent(req)
	case ipc.MethodTaskFinish:
		return h.taskFinish(req)
	case ipc.MethodTaskArchive:
		return h.taskArchive(req)
	case ipc.MethodTaskRename:
		return h.taskRename(req)
	case ipc.MethodTaskAddContext:
		return h.taskAddContext(req)
	case ipc.MethodTaskListContext:
		return h.taskListContext(req)
	case ipc.MethodTaskValidate:
		return h.taskValidate(req)
	case ipc.MethodTaskAddSubtask:
		return h.taskLinkSubtask(req, true)
	case ipc.MethodTaskRmSubtask:
		return h.taskLinkSubtask(req, false)
	case ipc.MethodTaskSetBranch:
		return h.taskSetField(req, "branch")
	case ipc.MethodTaskSetScope:
		return h.taskSetField(req, "scope")
	case ipc.MethodTaskSetMeta:
		return h.taskSetField(req, "meta")

	case ipc.MethodSnapshotList:
		return h.snapshotList(req)
	case ipc.MethodSnapshotGet:
		return h.snapshotGet(req)
	case ipc.MethodSnapshotDiff:
		return h.snapshotDiff(req)

	case ipc.MethodRepoRegister:
		return h.repoRegister(req)
	case ipc.MethodRepoList:
		return h.repoList()
	case ipc.MethodRepoUnregister:
		return h.repoUnregister(req)

	case ipc.MethodSubagentSpawn:
		return h.subagentSpawn(req)
	case ipc.MethodSubagentCancel:
		return h.subagentCancel(req)
	case ipc.MethodSubagentList:
		return map[string]any{"subagents": h.server.agents.List()}, nil
	}
	return nil, ipc.NewError(ipc.CodeMethodNotFound, "未知方法: %s", req.Method)
}

// =============================================================================
// 守护进程
// =============================================================================

func (h *handler) ping() (any, *ipc.Error) {
	return ipc.PingResult{
		OK:              true,
		DaemonVersion:   h.server.Version,
		ProtocolVersion: ipc.ProtocolVersion,
		Uptime:          h.server.Uptime().Truncate(time.Second).String(),
	}, nil
}

func (h *handler) status() (any, *ipc.Error) {
	entries := h.server.repos.Entries()
	repos := make([]ipc.RepoStatus, 0, len(entries))
	for _, e := range entries {
		snap := RepoStatusOf(e)
		repos = append(repos, ipc.RepoStatus{
			Root:           snap.Root,
			Alias:          snap.Alias,
			Developer:      snap.Developer,
			ActiveTask:     snap.ActiveTask,
			ActiveTaskName: snap.ActiveTaskName,
			ActiveStatus:   snap.ActiveStatus,
			TaskCount:      snap.TaskCount,
			SpecCount:      snap.SpecCount,
			LastActive:     snap.LastActive,
			Missing:        snap.Missing,
		})
	}

	snapCount := 0
	for _, e := range entries {
		if !RepoStatusOf(e).Missing {
			snapCount += trellis.CountSnapshots(e.Root)
		}
	}

	return ipc.StatusResult{
		DaemonVersion:   h.server.Version,
		ProtocolVersion: ipc.ProtocolVersion,
		PID:             os.Getpid(),
		SocketPath:      h.server.SocketPath(),
		RuntimeDir:      mustRuntimeDir(),
		StartedAt:       h.server.StartedAt().UTC().Format(time.RFC3339),
		UptimeSeconds:   h.server.Uptime().Seconds(),
		Repos:           repos,
		SnapshotCount:   snapCount,
		Subagents:       h.server.agents.List(),
		WatcherActive:   h.server.watch.WatcherActive(),
		TokenEnforced:   h.server.Token() != "",
		ConsoleAddr:     h.server.consoleAddress(),
	}, nil
}

func mustRuntimeDir() string {
	dir, err := platform.RuntimeDir()
	if err != nil {
		return ""
	}
	return dir
}

// =============================================================================
// 会话
// =============================================================================

func (h *handler) handshake(req *ipc.Request) (any, *ipc.Error) {
	p, rpcErr := decodeParams[ipc.HandshakeParams](req)
	if rpcErr != nil {
		return nil, rpcErr
	}
	repoRoot := p.RepoRoot
	if repoRoot == "" {
		repoRoot, _ = os.Getwd()
	}

	res := ipc.HandshakeResult{
		RepoRoot:        repoRoot,
		DaemonVersion:   h.server.Version,
		ProtocolVersion: ipc.ProtocolVersion,
	}

	// 协议版本不一致时请求客户端重启守护进程：这是守护进程架构最经典的
	// 坑——升级后旧实例还在跑，新客户端与旧协议对不上，症状是随机失败。
	if p.ProtocolVersion != 0 && p.ProtocolVersion != ipc.ProtocolVersion {
		res.NeedsRestart = true
		res.RestartReason = fmt.Sprintf("协议版本不一致：客户端 %d，守护进程 %d",
			p.ProtocolVersion, ipc.ProtocolVersion)
		return res, nil
	}

	if _, err := ensureTrellisRepo(repoRoot); err != nil {
		return res, nil
	}
	res.RepoRegistered = true
	res.Developer = trellis.Developer(repoRoot)

	h.server.repos.Register(repoRoot, "")
	h.server.watch.WatchRepo(repoRoot)
	return res, nil
}

func (h *handler) sessionContext(req *ipc.Request) (any, *ipc.Error) {
	p, rpcErr := decodeParams[ipc.SessionContextParams](req)
	if rpcErr != nil {
		return nil, rpcErr
	}
	cfg, err := ensureTrellisRepo(p.RepoRoot)
	if err != nil {
		return nil, internalErr(err)
	}

	ctx, err := trellis.BuildSessionContext(p.RepoRoot, p.ContextKey)
	if err != nil {
		return nil, internalErr(err)
	}

	res := ipc.SessionContextResult{Mode: p.Mode, Source: ctx.Source, Status: ctx.Status}
	if res.Mode == "" {
		res.Mode = "default"
	}
	switch res.Mode {
	case "record":
		tasks, _ := trellis.IterActiveTasks(trellis.TasksDir(p.RepoRoot))
		res.Text = trellis.RenderRecordModeText(ctx, trellis.StatusMap(tasks))
	case "packages":
		res.Text = trellis.GetPackagesText(p.RepoRoot, cfg)
	default:
		res.Text = trellis.RenderSessionText(ctx, cfg)
	}
	if p.WantJSON {
		res.JSON = ctx
	}
	return res, nil
}

// sessionRecord 记录一次会话（对齐上游 add_session.py）。
//
// 它是工作流的收尾动作：把「这一轮干了什么」落到 workspace 的 journal 与
// index.md 上。日志文本随结果一起返回，而不是写进守护进程的 stderr——
// 调用方（CLI 或扩展）才知道该把它展示给谁。
func (h *handler) sessionRecord(req *ipc.Request) (any, *ipc.Error) {
	p, rpcErr := decodeParams[ipc.SessionRecordParams](req)
	if rpcErr != nil {
		return nil, rpcErr
	}
	if _, err := ensureTrellisRepo(p.RepoRoot); err != nil {
		return nil, internalErr(err)
	}
	res, err := trellis.AddSession(p.RepoRoot, p.Options())
	if err != nil {
		return nil, internalErr(err)
	}
	h.server.broadcastStateChanged(ipc.StateChangedEvent{
		RepoRoot: p.RepoRoot, Kind: "session", Detail: res.Journal,
	})
	return res, nil
}

// =============================================================================
// 上下文
// =============================================================================

func (h *handler) contextCompile(req *ipc.Request) (any, *ipc.Error) {
	p, rpcErr := decodeParams[ipc.CompileParams](req)
	if rpcErr != nil {
		return nil, rpcErr
	}
	repoRoot := p.RepoRoot
	if repoRoot == "" {
		repoRoot, _ = os.Getwd()
	}
	h.server.repos.Register(repoRoot, "")

	compiled, err := trellis.CompileContext(trellis.CompileParams{
		RepoRoot:   repoRoot,
		TaskRef:    p.TaskRef,
		Agent:      p.Agent,
		ContextKey: p.ContextKey,
		Budget:     p.Budget,
	})
	if err != nil {
		return nil, internalErr(err)
	}

	snapshotID := ""
	if compiled.Snapshot != nil {
		snapshotID = compiled.Snapshot.Meta.ID
	}
	h.server.broadcastStateChanged(ipc.StateChangedEvent{RepoRoot: repoRoot, Kind: "snapshot", Detail: snapshotID})

	return ipc.CompileResult{
		Block:              compiled.Block,
		SnapshotID:         snapshotID,
		TaskRef:            compiled.TaskRef,
		TaskName:           compiled.TaskName,
		Agent:              compiled.Agent,
		Bytes:              compiled.Bytes,
		Budget:             compiled.Budget,
		Entries:            compiled.Entries,
		Dropped:            compiled.Dropped,
		Stable:             compiled.Stable,
		PreviousSnapshotID: compiled.PreviousSnapshotID,
		CompileMillis:      compiled.CompileMillis,
	}, nil
}

func (h *handler) contextPackages(req *ipc.Request) (any, *ipc.Error) {
	p, rpcErr := decodeParams[ipc.SpecListParams](req)
	if rpcErr != nil {
		return nil, rpcErr
	}
	cfg, err := ensureTrellisRepo(p.RepoRoot)
	if err != nil {
		return nil, internalErr(err)
	}
	return map[string]any{"text": trellis.GetPackagesText(p.RepoRoot, cfg)}, nil
}

func (h *handler) contextSpecList(req *ipc.Request) (any, *ipc.Error) {
	p, rpcErr := decodeParams[ipc.SpecListParams](req)
	if rpcErr != nil {
		return nil, rpcErr
	}
	cfg, err := ensureTrellisRepo(p.RepoRoot)
	if err != nil {
		return nil, internalErr(err)
	}
	specs := trellis.ListSpecs(p.RepoRoot, cfg, p.Package)

	res := ipc.SpecListResult{Entries: make([]ipc.SpecEntry, 0, len(specs))}
	if cfg != nil {
		if pkgs := cfg.Packages(); pkgs != nil {
			res.Packages = map[string]string{}
			for name, pc := range pkgs {
				res.Packages[name] = pc.Path
			}
		}
		res.DefaultPkg = cfg.DefaultPackage()
	}
	layerSet := map[string]bool{}
	for _, s := range specs {
		res.Entries = append(res.Entries, ipc.SpecEntry{
			Path:           s.Path,
			Package:        s.Package,
			Layer:          s.Layer,
			Title:          s.Title,
			IsIndex:        s.IsIndex,
			Scope:          s.Scope,
			Globs:          s.Globs,
			Tags:           s.Tags,
			Priority:       s.Priority,
			Always:         s.Always,
			Bytes:          s.Bytes,
			HasFrontmatter: s.HasFrontmatter,
			IndexRefs:      s.IndexRefs,
		})
		if s.Layer != "" {
			layerSet[s.Layer] = true
		}
	}
	for l := range layerSet {
		res.Layers = append(res.Layers, l)
	}
	sort.Strings(res.Layers)
	return res, nil
}

// =============================================================================
// 工作流
// =============================================================================

func (h *handler) workflowBreadcrumb(repoRoot, contextKey, platform, prompt string) (status, breadcrumb string, skipped bool, reason string, err error) {
	cfg, cerr := ensureTrellisRepo(repoRoot)
	if cerr != nil {
		return "", "", false, "", cerr
	}
	if cfg.PromptInjectionSkipKeyword() != "" && trellis.ShouldSkipBreadcrumb(prompt, cfg.PromptInjectionSkipKeyword()) {
		return "", "", true, "提示里包含跳过关键字 " + cfg.PromptInjectionSkipKeyword(), nil
	}
	w, werr := trellis.LoadWorkflow(repoRoot)
	if werr != nil {
		// workflow.md 缺失不是致命错误：面包屑可以退化成纯状态串
		active := trellis.ResolveActiveTask(repoRoot, contextKey)
		status = trellis.DeriveWorkflowStatus(active)
		return status, fmt.Sprintf("[workflow-state:%s]", status), false, "workflow.md 不存在，已退化为纯状态标记", nil
	}
	active := trellis.ResolveActiveTask(repoRoot, contextKey)
	status = trellis.DeriveWorkflowStatus(active)
	block, ok := trellis.BuildBreadcrumb(w, trellis.BreadcrumbInput{
		TaskID:   active.BreadcrumbID(repoRoot),
		Status:   status,
		Source:   active.Describe(),
		Platform: platform,
	}, cfg)
	if !ok {
		return status, "", false, "workflow.md 里没有该状态的标记块", nil
	}
	return status, block, false, "", nil
}

func (h *handler) workflowPhase(req *ipc.Request) (any, *ipc.Error) {
	p, rpcErr := decodeParams[ipc.PhaseParams](req)
	if rpcErr != nil {
		return nil, rpcErr
	}
	if _, err := ensureTrellisRepo(p.RepoRoot); err != nil {
		return nil, internalErr(err)
	}
	w, err := trellis.LoadWorkflow(p.RepoRoot)
	if err != nil {
		return nil, internalErr(err)
	}

	res := ipc.PhaseResult{}
	if p.Step != "" {
		res.Text = w.Step(p.Step)
	} else {
		res.Text = w.PhaseIndex()
	}

	status, breadcrumb, _, _, berr := h.workflowBreadcrumb(p.RepoRoot, p.ContextKey, p.Platform, "")
	if berr != nil {
		return nil, internalErr(berr)
	}
	res.Status = status
	res.Breadcrumb = breadcrumb
	res.Phase = phaseOf(status)
	return res, nil
}

func phaseOf(status string) string {
	switch status {
	case "no_task":
		return "planning"
	case "planning":
		return "planning"
	case "in_progress":
		return "implement"
	case "completed":
		return "finish"
	default:
		return "planning"
	}
}

func (h *handler) workflowState(req *ipc.Request) (any, *ipc.Error) {
	p, rpcErr := decodeParams[ipc.WorkflowStateParams](req)
	if rpcErr != nil {
		return nil, rpcErr
	}
	status, block, skipped, reason, err := h.workflowBreadcrumb(p.RepoRoot, p.ContextKey, p.Platform, p.Prompt)
	if err != nil {
		return nil, internalErr(err)
	}
	return ipc.WorkflowStateResult{Status: status, Block: block, Skipped: skipped, Reason: reason}, nil
}

// =============================================================================
// 任务
// =============================================================================

func (h *handler) taskList(req *ipc.Request) (any, *ipc.Error) {
	var p struct {
		RepoRoot   string `json:"repoRoot"`
		ContextKey string `json:"contextKey"`
	}
	if rpcErr := decodeRequired(req, &p); rpcErr != nil {
		return nil, rpcErr
	}
	if _, err := ensureTrellisRepo(p.RepoRoot); err != nil {
		return nil, internalErr(err)
	}

	active := trellis.ResolveActiveTask(p.RepoRoot, p.ContextKey)
	activeRef := ""
	if active.TaskRef != "" && !active.Stale {
		activeRef = filepath.Base(active.TaskRef)
	}

	activeTasks, _ := trellis.IterActiveTasks(trellis.TasksDir(p.RepoRoot))
	statuses := trellis.StatusMap(activeTasks)

	res := ipc.TaskListResult{
		Tasks:       make([]ipc.TaskSummary, 0, len(activeTasks)),
		TotalActive: len(activeTasks),
	}
	for _, t := range activeTasks {
		res.Tasks = append(res.Tasks, toTaskSummary(t, statuses, activeRef))
	}

	archived, _ := trellis.IterArchivedTasks(p.RepoRoot)
	res.Archive = make([]ipc.TaskSummary, 0, len(archived))
	for _, t := range archived {
		res.Archive = append(res.Archive, toTaskSummary(t, statuses, activeRef))
	}
	return res, nil
}

func toTaskSummary(t *trellis.TaskInfo, statuses map[string]string, activeRef string) ipc.TaskSummary {
	raw := trellis.TaskSummaryOf(t, statuses, activeRef)
	summary := ipc.TaskSummary{
		Dir:          t.DirName,
		Name:         t.Name(),
		Title:        t.Title,
		Status:       trellis.DisplayStatus(t, statuses),
		Priority:     t.Priority,
		Assignee:     t.Assignee,
		Package:      t.Package,
		Children:     t.Children,
		Parent:       t.Parent,
		CreatedAt:    t.CreatedAt(),
		CompletedAt:  t.CompletedAt(),
		HasPRD:       boolOf(raw["hasPrd"]),
		HasDesign:    boolOf(raw["hasDesign"]),
		HasImplement: boolOf(raw["hasImpl"]),
		ContextCount: intOf(raw["contextCnt"]),
		Path:         t.Directory,
		Active:       t.DirName == activeRef,
	}
	if done, ok := raw["childDone"].(int); ok {
		summary.ChildDone = done
	}
	if archived, ok := raw["archived"].(bool); ok {
		summary.Archived = archived
	}
	if month, ok := raw["archiveMonth"].(string); ok {
		summary.ArchiveMonth = month
	}
	return summary
}

func decodeRequired(req *ipc.Request, out any) *ipc.Error {
	if len(req.Params) == 0 {
		return ipc.NewError(ipc.CodeInvalidParams, "缺少参数")
	}
	if err := json.Unmarshal(req.Params, out); err != nil {
		return ipc.NewError(ipc.CodeInvalidParams, "参数解析失败: %v", err)
	}
	return nil
}

func boolOf(v any) bool { b, _ := v.(bool); return b }

func intOf(v any) int {
	switch t := v.(type) {
	case int:
		return t
	case int64:
		return int(t)
	case float64:
		return int(t)
	}
	return 0
}

func (h *handler) taskGet(req *ipc.Request) (any, *ipc.Error) {
	p, rpcErr := decodeParams[ipc.TaskMutateParams](req)
	if rpcErr != nil {
		return nil, rpcErr
	}
	if _, err := ensureTrellisRepo(p.RepoRoot); err != nil {
		return nil, internalErr(err)
	}
	t, err := trellis.FindTask(p.RepoRoot, p.TaskRef)
	if err != nil {
		return nil, internalErr(err)
	}
	activeTasks, _ := trellis.IterActiveTasks(trellis.TasksDir(p.RepoRoot))
	active := trellis.ResolveActiveTask(p.RepoRoot, p.ContextKey)
	activeRef := ""
	if active.TaskRef != "" {
		activeRef = filepath.Base(active.TaskRef)
	}
	return toTaskSummary(t, trellis.StatusMap(activeTasks), activeRef), nil
}

func (h *handler) taskCreate(req *ipc.Request) (any, *ipc.Error) {
	p, rpcErr := decodeParams[ipc.TaskCreateParams](req)
	if rpcErr != nil {
		return nil, rpcErr
	}
	if _, err := ensureTrellisRepo(p.RepoRoot); err != nil {
		return nil, internalErr(err)
	}

	contextKey := p.ContextKey
	if contextKey == "" {
		contextKey = trellis.ResolveContextKey(trellis.ContextKeyParams{Platform: p.Platform})
	}

	res, err := trellis.CreateTask(p.RepoRoot, trellis.CreateParams{
		Title:       p.Title,
		Slug:        p.Slug,
		Description: p.Description,
		Assignee:    p.Assignee,
		Priority:    p.Priority,
		Parent:      p.Parent,
		Package:     p.Package,
		BaseBranch:  p.BaseBranch,
		ContextKey:  contextKey,
		Platform:    p.Platform,
	})
	if err != nil {
		return nil, internalErr(err)
	}
	h.server.repos.Register(p.RepoRoot, "")
	h.server.broadcastStateChanged(ipc.StateChangedEvent{RepoRoot: p.RepoRoot, Kind: "task", Detail: res.DirName})

	return map[string]any{
		"taskRef":   res.TaskRef,
		"dirName":   res.DirName,
		"taskDir":   res.TaskDir,
		"activated": res.Activated,
		"createdJl": res.CreatedJL,
		"warnings":  res.Warnings,
	}, nil
}

// startParams 是 task.start 的入参（比通用变更参数多一个逃生口）。
type startParams struct {
	ipc.TaskMutateParams
	AllowEmptyContext bool `json:"allowEmptyContext,omitempty"`
}

func (h *handler) taskStart(req *ipc.Request) (any, *ipc.Error) {
	p, rpcErr := decodeParams[startParams](req)
	if rpcErr != nil {
		return nil, rpcErr
	}
	if _, err := ensureTrellisRepo(p.RepoRoot); err != nil {
		return nil, internalErr(err)
	}

	contextKey := p.ContextKey
	if contextKey == "" {
		contextKey = trellis.ResolveContextKey(trellis.ContextKeyParams{Platform: p.Platform})
	}

	res, err := trellis.StartTask(p.RepoRoot, p.TaskRef, contextKey, p.Platform, p.AllowEmptyContext)
	if err != nil {
		return nil, internalErr(err)
	}
	h.server.broadcastStateChanged(ipc.StateChangedEvent{RepoRoot: p.RepoRoot, Kind: "task", Detail: res.TaskRef})

	return map[string]any{
		"taskRef":    res.TaskRef,
		"degraded":   res.Degraded,
		"statusFlip": res.StatusFlip,
		"branch":     res.Branch,
		"warnings":   res.Warnings,
	}, nil
}

func (h *handler) taskCurrent(req *ipc.Request) (any, *ipc.Error) {
	p, rpcErr := decodeParams[ipc.TaskMutateParams](req)
	if rpcErr != nil {
		return nil, rpcErr
	}
	contextKey := p.ContextKey
	if contextKey == "" {
		contextKey = trellis.ResolveContextKey(trellis.ContextKeyParams{Platform: p.Platform})
	}
	active := trellis.ResolveActiveTask(p.RepoRoot, contextKey)

	res := ipc.CurrentTaskResult{
		TaskRef:    active.TaskRef,
		Source:     active.Describe(),
		ContextKey: active.ContextKey,
		Stale:      active.Stale,
	}
	if active.TaskRef != "" && !active.Stale {
		abs, err := trellis.ResolveTaskRef(active.TaskRef, p.RepoRoot)
		if err == nil {
			if t, lerr := trellis.LoadTask(abs); lerr == nil && t != nil {
				res.TaskPath = active.TaskRef
				res.TaskName = t.Name()
				res.Title = t.Title
				res.Status = t.Status
			}
		}
	}
	return res, nil
}

func (h *handler) taskFinish(req *ipc.Request) (any, *ipc.Error) {
	p, rpcErr := decodeParams[ipc.TaskMutateParams](req)
	if rpcErr != nil {
		return nil, rpcErr
	}
	contextKey := p.ContextKey
	if contextKey == "" {
		contextKey = trellis.ResolveContextKey(trellis.ContextKeyParams{Platform: p.Platform})
	}
	res, err := trellis.FinishTask(p.RepoRoot, contextKey)
	if err != nil {
		return nil, internalErr(err)
	}
	h.server.broadcastStateChanged(ipc.StateChangedEvent{RepoRoot: p.RepoRoot, Kind: "session", Detail: res.PreviousRef})
	return map[string]any{
		"previousRef": res.PreviousRef,
		"cleared":     res.Cleared,
		"warnings":    res.Warnings,
	}, nil
}

// archiveParams 是 task.archive 的入参。
type archiveParams struct {
	ipc.TaskMutateParams
	SkipBranchValidation bool `json:"skipBranchValidation,omitempty"`
	NoCommit             bool `json:"noCommit,omitempty"`
}

func (h *handler) taskArchive(req *ipc.Request) (any, *ipc.Error) {
	p, rpcErr := decodeParams[archiveParams](req)
	if rpcErr != nil {
		return nil, rpcErr
	}
	if _, err := ensureTrellisRepo(p.RepoRoot); err != nil {
		return nil, internalErr(err)
	}
	res, err := trellis.ArchiveTask(p.RepoRoot, trellis.ArchiveParams{
		Ref:                  p.TaskRef,
		SkipBranchValidation: p.SkipBranchValidation,
		NoCommit:             p.NoCommit,
	})
	if err != nil {
		return nil, internalErr(err)
	}
	h.server.broadcastStateChanged(ipc.StateChangedEvent{RepoRoot: p.RepoRoot, Kind: "task", Detail: res.DirName})
	return map[string]any{
		"dirName":     res.DirName,
		"archivedRef": res.ArchivedRef,
		"month":       res.Month,
		"committed":   res.Committed,
		"warnings":    res.Warnings,
	}, nil
}

// renameParams 是 task.rename 的入参。
type renameParams struct {
	ipc.TaskMutateParams
	NewSlug string `json:"newSlug"`
	DryRun  bool   `json:"dryRun,omitempty"`
}

func (h *handler) taskRename(req *ipc.Request) (any, *ipc.Error) {
	p, rpcErr := decodeParams[renameParams](req)
	if rpcErr != nil {
		return nil, rpcErr
	}
	if _, err := ensureTrellisRepo(p.RepoRoot); err != nil {
		return nil, internalErr(err)
	}
	res, err := trellis.RenameTask(p.RepoRoot, trellis.RenameParams{
		Ref:     p.TaskRef,
		NewSlug: p.NewSlug,
		DryRun:  p.DryRun,
	})
	if err != nil {
		return nil, internalErr(err)
	}
	reported := make([]map[string]any, 0, len(res.Reported))
	for _, r := range res.Reported {
		reported = append(reported, map[string]any{"path": shortenRepoPath(r.Path, p.RepoRoot), "line": r.Line})
	}
	if res.Applied {
		h.server.broadcastStateChanged(ipc.StateChangedEvent{RepoRoot: p.RepoRoot, Kind: "task", Detail: res.NewName})
	}
	return map[string]any{
		"oldName":       res.OldName,
		"newName":       res.NewName,
		"oldRef":        res.OldRel,
		"newRef":        res.NewRel,
		"identity":      res.Identity,
		"jsonl":         res.JSONL,
		"backrefs":      res.Backrefs,
		"reported":      reported,
		"unreadable":    res.Unreadable,
		"applied":       res.Applied,
		"sessionsMoved": res.SessionsMoved,
		"warnings":      res.Warnings,
	}, nil
}

func shortenRepoPath(path, repoRoot string) string {
	if rel, err := filepath.Rel(repoRoot, path); err == nil {
		return filepath.ToSlash(rel)
	}
	return path
}

func (h *handler) taskAddContext(req *ipc.Request) (any, *ipc.Error) {
	p, rpcErr := decodeParams[ipc.AddContextParams](req)
	if rpcErr != nil {
		return nil, rpcErr
	}
	if _, err := ensureTrellisRepo(p.RepoRoot); err != nil {
		return nil, internalErr(err)
	}

	action := strings.ToLower(strings.TrimSpace(p.Action))
	var file string
	switch action {
	case "implement":
		file = trellis.FileImplementJL
	case "check":
		file = trellis.FileCheckJL
	default:
		return nil, ipc.NewError(ipc.CodeInvalidParams, "action 必须是 implement 或 check，收到 %q", p.Action)
	}

	taskDir, err := trellis.ResolveTaskDir(p.TaskRef, p.RepoRoot)
	if err != nil {
		return nil, internalErr(err)
	}

	// 去重在这里判断而不是在 AppendContextEntry 里：重复条目该不该算失败
	// 是策略，而策略属于调用方。
	exists, count := trellis.ContainsContextEntry(taskDir, file, p.File)
	if exists {
		return map[string]any{
			"added":   false,
			"already": true,
			"file":    filepath.ToSlash(p.File),
			"count":   count,
		}, nil
	}
	if err := trellis.AppendContextEntry(taskDir, file, p.File, p.Reason); err != nil {
		return nil, internalErr(err)
	}

	h.server.broadcastStateChanged(ipc.StateChangedEvent{RepoRoot: p.RepoRoot, Kind: "task", Detail: p.TaskRef})
	return map[string]any{"added": true, "file": filepath.ToSlash(p.File), "reason": p.Reason}, nil
}

func (h *handler) taskListContext(req *ipc.Request) (any, *ipc.Error) {
	p, rpcErr := decodeParams[ipc.TaskMutateParams](req)
	if rpcErr != nil {
		return nil, rpcErr
	}
	taskDir, err := trellis.ResolveTaskDir(p.TaskRef, p.RepoRoot)
	if err != nil {
		return nil, internalErr(err)
	}
	out := map[string]any{}
	for _, name := range []string{trellis.FileImplementJL, trellis.FileCheckJL} {
		rows, rerr := trellis.ReadContextFile(filepath.Join(taskDir, name))
		if rerr != nil {
			out[name] = map[string]any{"error": rerr.Error()}
			continue
		}
		real := trellis.RealEntries(rows)
		entries := make([]map[string]string, 0, len(real))
		for _, r := range real {
			entries = append(entries, map[string]string{"file": r.File, "reason": r.Reason})
		}
		out[name] = map[string]any{
			"entries": entries,
			"count":   len(real),
			"seeded":  len(real) == 0 && len(rows) > 0,
		}
	}
	return out, nil
}

func (h *handler) taskValidate(req *ipc.Request) (any, *ipc.Error) {
	p, rpcErr := decodeParams[ipc.TaskMutateParams](req)
	if rpcErr != nil {
		return nil, rpcErr
	}
	problems := trellis.ValidateProject(p.RepoRoot, p.TaskRef, p.ContextKey)
	return map[string]any{"ok": len(problems) == 0, "problems": problems}, nil
}

// subtaskParams 是 add/remove subtask 的入参。
type subtaskParams struct {
	RepoRoot string `json:"repoRoot"`
	Parent   string `json:"parent"`
	Child    string `json:"child"`
}

func (h *handler) taskLinkSubtask(req *ipc.Request, link bool) (any, *ipc.Error) {
	p, rpcErr := decodeParams[subtaskParams](req)
	if rpcErr != nil {
		return nil, rpcErr
	}
	if _, err := ensureTrellisRepo(p.RepoRoot); err != nil {
		return nil, internalErr(err)
	}
	parent, child, err := trellis.LinkSubtask(p.RepoRoot, p.Parent, p.Child, link)
	if err != nil {
		return nil, internalErr(err)
	}
	h.server.broadcastStateChanged(ipc.StateChangedEvent{RepoRoot: p.RepoRoot, Kind: "task", Detail: parent})
	return map[string]any{"ok": true, "linked": link, "parent": parent, "child": child}, nil
}

// setFieldParams 是 task.setBranch / task.setScope / task.setMeta 的入参。
type setFieldParams struct {
	RepoRoot string `json:"repoRoot"`
	TaskRef  string `json:"taskRef"`
	Value    string `json:"value"`
	Key      string `json:"key"`
}

func (h *handler) taskSetField(req *ipc.Request, field string) (any, *ipc.Error) {
	p, rpcErr := decodeParams[setFieldParams](req)
	if rpcErr != nil {
		return nil, rpcErr
	}
	if _, err := ensureTrellisRepo(p.RepoRoot); err != nil {
		return nil, internalErr(err)
	}
	taskDir, err := trellis.ResolveTaskDir(p.TaskRef, p.RepoRoot)
	if err != nil {
		return nil, internalErr(err)
	}

	switch field {
	case "branch", "scope":
		if err := trellis.SetTaskField(taskDir, field, p.Value); err != nil {
			return nil, internalErr(err)
		}
	default: // meta
		if strings.TrimSpace(p.Key) == "" {
			return nil, ipc.NewError(ipc.CodeInvalidParams, "meta 需要一个 key")
		}
		if err := trellis.SetTaskMeta(taskDir, p.Key, p.Value); err != nil {
			return nil, internalErr(err)
		}
	}
	return map[string]any{"ok": true, "field": field}, nil
}

// =============================================================================
// 快照
// =============================================================================

// snapshotParams 是快照类方法的入参。
type snapshotParams struct {
	RepoRoot string `json:"repoRoot"`
	ID       string `json:"id"`
	From     string `json:"from"`
	To       string `json:"to"`
}

func (h *handler) snapshotList(req *ipc.Request) (any, *ipc.Error) {
	p, rpcErr := decodeParams[snapshotParams](req)
	if rpcErr != nil {
		return nil, rpcErr
	}
	if _, err := ensureTrellisRepo(p.RepoRoot); err != nil {
		return nil, internalErr(err)
	}
	return map[string]any{"snapshots": trellis.ListSnapshots(p.RepoRoot)}, nil
}

func (h *handler) snapshotGet(req *ipc.Request) (any, *ipc.Error) {
	p, rpcErr := decodeParams[snapshotParams](req)
	if rpcErr != nil {
		return nil, rpcErr
	}
	if p.ID == "" {
		return nil, ipc.NewError(ipc.CodeInvalidParams, "缺少 id")
	}
	rec, err := trellis.LoadSnapshot(p.RepoRoot, p.ID)
	if err != nil {
		return nil, internalErr(err)
	}
	return rec, nil
}

func (h *handler) snapshotDiff(req *ipc.Request) (any, *ipc.Error) {
	p, rpcErr := decodeParams[snapshotParams](req)
	if rpcErr != nil {
		return nil, rpcErr
	}
	if p.From == "" || p.To == "" {
		return nil, ipc.NewError(ipc.CodeInvalidParams, "需要 from 与 to 两个快照 id")
	}
	from, err := trellis.LoadSnapshot(p.RepoRoot, p.From)
	if err != nil {
		return nil, internalErr(err)
	}
	to, err := trellis.LoadSnapshot(p.RepoRoot, p.To)
	if err != nil {
		return nil, internalErr(err)
	}
	return trellis.DiffSnapshots(from, to), nil
}

// =============================================================================
// 仓库
// =============================================================================

func (h *handler) repoRegister(req *ipc.Request) (any, *ipc.Error) {
	p, rpcErr := decodeParams[ipc.RepoRegisterParams](req)
	if rpcErr != nil {
		return nil, rpcErr
	}
	if _, err := ensureTrellisRepo(p.Root); err != nil {
		return nil, internalErr(err)
	}
	entry := h.server.repos.Register(p.Root, p.Alias)
	h.server.watch.WatchRepo(p.Root)
	return map[string]any{"root": entry.Root, "alias": entry.Alias}, nil
}

func (h *handler) repoList() (any, *ipc.Error) {
	entries := h.server.repos.Entries()
	repos := make([]ipc.RepoStatus, 0, len(entries))
	for _, e := range entries {
		snap := RepoStatusOf(e)
		repos = append(repos, ipc.RepoStatus{
			Root:           snap.Root,
			Alias:          snap.Alias,
			Developer:      snap.Developer,
			ActiveTask:     snap.ActiveTask,
			ActiveTaskName: snap.ActiveTaskName,
			ActiveStatus:   snap.ActiveStatus,
			TaskCount:      snap.TaskCount,
			SpecCount:      snap.SpecCount,
			LastActive:     snap.LastActive,
			Missing:        snap.Missing,
		})
	}
	return ipc.RepoListResult{Repos: repos}, nil
}

func (h *handler) repoUnregister(req *ipc.Request) (any, *ipc.Error) {
	p, rpcErr := decodeParams[ipc.RepoRegisterParams](req)
	if rpcErr != nil {
		return nil, rpcErr
	}
	removed := h.server.repos.Unregister(p.Root)
	return map[string]any{"removed": removed}, nil
}

// =============================================================================
// 子代理
// =============================================================================

func (h *handler) subagentSpawn(req *ipc.Request) (any, *ipc.Error) {
	p, rpcErr := decodeParams[ipc.SubagentSpawnParams](req)
	if rpcErr != nil {
		return nil, rpcErr
	}
	if _, err := ensureTrellisRepo(p.RepoRoot); err != nil {
		return nil, internalErr(err)
	}

	// 上下文由守护进程编译，而不是由调用方拼好再传进来：
	// 注入块的字节稳定性是可观测性的一部分，把它放在一处编译，
	// 才能保证「看板看到的快照」和「子代理实际收到的上下文」是同一份。
	compiled, err := trellis.CompileContext(trellis.CompileParams{
		RepoRoot: p.RepoRoot,
		TaskRef:  p.TaskRef,
		Agent:    p.Role,
	})
	if err != nil {
		return nil, internalErr(err)
	}

	prompt := p.Prompt
	if strings.TrimSpace(prompt) == "" {
		prompt = "（未提供任务描述；请依据上下文中的任务产物执行你的角色职责。）"
	}
	full := trellis.RenderAgentPrompt(p.Role, compiled.Block, prompt)

	h.server.agents.SetNotifier(h.server.broadcastSubagentEvent)
	res, err := h.server.agents.Spawn(contextBackground(), p, full)
	if err != nil {
		return nil, internalErr(err)
	}
	if compiled.Snapshot != nil {
		res.SnapshotID = compiled.Snapshot.Meta.ID
	}

	// 同步派发：工具调用方要的是一个结果，而不是一个还在跑的句柄。
	if p.Wait {
		timeout := time.Duration(p.WaitTimeoutMS) * time.Millisecond
		outcome, aerr := h.server.agents.Await(contextBackground(), res.ID, timeout)
		if aerr != nil {
			return nil, internalErr(aerr)
		}
		return outcome, nil
	}
	return res, nil
}

func (h *handler) subagentCancel(req *ipc.Request) (any, *ipc.Error) {
	var p struct {
		ID string `json:"id"`
	}
	if rpcErr := decodeRequired(req, &p); rpcErr != nil {
		return nil, rpcErr
	}
	if err := h.server.agents.Cancel(p.ID); err != nil {
		return nil, internalErr(err)
	}
	return map[string]any{"ok": true}, nil
}
