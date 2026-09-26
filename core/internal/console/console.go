// Package console 实现只读控制台。
//
// 「只读」是设计约束而不是尚未实现的功能：控制台的职责是**观察**，
// 一旦它能改状态，它就必须自己回答权限、并发与冲突问题，而这些问题的
// 正确答案都在守护进程那边。把写操作留在 CLI 与 IPC 上，控制台就永远
// 不可能成为「另一个真相来源」。
package console

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"specrune/internal/daemon"
	"specrune/internal/ipc"
	"specrune/internal/platform"
	"specrune/internal/trellis"
)

// webroot 是 web/ 项目的构建产物（经 `npm run build` 落盘）。
//
// 看板前端由 TS + Vite 维护，构建后内嵌进二进制，因此 `go build ./...`
// 不需要本机装 npm 也能编译——前提是 webroot 目录已存在（提交进仓库）。
// 构建产物缺失时 handleIndex 回退到 pageHTML 内联常量，保证二进制永远
// 不会吐出一个坏页面。
//
//go:embed all:webroot
var webrootFS embed.FS

// DefaultAddr 是控制台默认监听地址。
//
// 固定端口而不是随机端口：看板地址会被用户记进书签、贴进 IM。每次重启
// 换端口的看板等于每次都要重新找地址。落在 127.0.0.1 上是因为控制台
// 没有任何鉴权——它不该被局域网里的其他人看到。
const DefaultAddr = "127.0.0.1:7717"

// Options 是控制台配置。
type Options struct {
	Addr    string
	Version string
	Logger  io.Writer
	// NoDaemon 为 true 时只读磁盘，不尝试连守护进程。
	// 用于「守护进程没起来也想看看」的场景。
	NoDaemon bool
}

// sseEvent 是一条待推送给浏览器的 SSE 消息。
type sseEvent struct {
	event string
	data  string
}

// Server 是控制台 HTTP 服务。
type Server struct {
	opts Options
	http *http.Server
	ln   net.Listener

	// stopNotify 停止订阅守护进程通知的那个 goroutine。
	// 与 http.Server 分开管：它们是一条生命周期里的两件东西，少了这个
	// cancel，关掉控制台会留下一条永远退不出去的订阅 goroutine。
	stopNotify context.CancelFunc

	mu       sync.Mutex
	clients  map[chan sseEvent]struct{}
	lastSeen map[string]time.Time
}

// New 构造控制台服务。
func New(opts Options) (*Server, error) {
	if opts.Addr == "" {
		opts.Addr = DefaultAddr
	}
	if opts.Logger == nil {
		opts.Logger = io.Discard
	}
	s := &Server{
		opts:     opts,
		clients:  map[chan sseEvent]struct{}{},
		lastSeen: map[string]time.Time{},
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/", s.handleIndex)
	mux.HandleFunc("/api/status", s.handleStatus)
	mux.HandleFunc("/api/tasks", s.handleTasks)
	mux.HandleFunc("/api/task", s.handleTask)
	mux.HandleFunc("/api/snapshots", s.handleSnapshots)
	mux.HandleFunc("/api/snapshot", s.handleSnapshot)
	mux.HandleFunc("/api/specs", s.handleSpecs)
	mux.HandleFunc("/api/sessions", s.handleSessions)
	mux.HandleFunc("/api/subagents", s.handleSubagents)
	mux.HandleFunc("/api/events", s.handleEvents)

	// 内嵌前端构建产物的静态资源（web/ 构建后落盘于 webroot/assets/）。
	// index.html 由 handleIndex 直接读取；其引用的 ./assets/* 走这里。
	// 注意：目录层级是 webroot/assets，因此子文件系统要切成 webroot/assets，
	// 再 StripPrefix("/assets/")，否则路径会多一层 /assets 导致 404。
	if assetsSub, err := fs.Sub(webrootFS, "webroot/assets"); err == nil {
		mux.Handle("/assets/", http.StripPrefix("/assets/", http.FileServer(http.FS(assetsSub))))
	}

	// 只读：任何写方法直接 405。落在 handler 层而不是仅靠文档约定，
	// 因为「文档说不写」拦不住一个手滑的 curl。
	s.http = &http.Server{
		Addr:              opts.Addr,
		Handler:           readOnly(mux),
		ReadHeaderTimeout: 5 * time.Second,
	}
	return s, nil
}

// Serve 启动服务并阻塞。
func (s *Server) Serve() error {
	ln, err := net.Listen("tcp", s.opts.Addr)
	if err != nil {
		return fmt.Errorf("监听 %s 失败: %w\n  用 --addr 指定其他地址。", s.opts.Addr, err)
	}
	s.ln = ln
	s.startNotifyWatch()
	defer s.stopNotifyWatch()

	err = s.http.Serve(ln)
	if err == http.ErrServerClosed {
		return nil
	}
	return err
}

// Shutdown 停止服务。
func (s *Server) Shutdown() {
	s.stopNotifyWatch()
	if s.http != nil {
		_ = s.http.Close()
	}
}

// logf 写控制台日志。Logger 缺省为 io.Discard，因此这里不必判空。
func (s *Server) logf(format string, args ...any) {
	fmt.Fprintf(s.opts.Logger, "控制台: "+format+"\n", args...)
}

// startNotifyWatch 起一条到守护进程的常驻订阅连接。
//
// 这条线是看板实时性的真正来源：守护进程在任务/会话/快照被改写时广播
// state.changed，这里收到后转成一次 SSE 推送。它断了也不致命——
// handleEvents 里留了 5s 兜底 tick，看板退化成轮询而不是停住。
//
// NoDaemon 模式不自连：那种模式的语义就是「直接读盘看一眼」，拉一条
// 守护进程连接等于把它悄悄改成了「需要守护进程」。
func (s *Server) startNotifyWatch() {
	if s.opts.NoDaemon {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.mu.Lock()
	s.stopNotify = cancel
	s.mu.Unlock()

	go func() {
		// 先等守护进程就绪再看订阅结果：内嵌看板的场景下套接字比控制台
		// 端口晚一点点才绑上，那不是故障。
		_ = daemon.WaitForDaemon(daemon.DefaultSocketWait)
		err := daemon.WatchNotifications(ctx, s.logf, s.onDaemonEvent)
		// ctx 取消是 Shutdown 的正常退出路径，不是故障。
		if err != nil && !errors.Is(err, context.Canceled) {
			s.logf("守护进程通知订阅结束: %v", err)
		}
	}()
}

func (s *Server) stopNotifyWatch() {
	s.mu.Lock()
	cancel := s.stopNotify
	s.stopNotify = nil
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// onDaemonEvent 把守护进程的通知翻译成 SSE 事件。
func (s *Server) onDaemonEvent(ev daemon.NotifyEvent) {
	switch ev.Method {
	case ipc.NotifySubagentEvent:
		// 子代理事件原样转发：它是流式进度，让前端自己决定怎么画，
		// 比在后端把它压平成一句「变了」信息量大得多。
		s.publish(sseEvent{event: "subagent", data: string(ev.Params)})
	default:
		// state.changed 以及将来新增的通知一律走 changed。
		// 宁可多刷一次，也不要因为不认识新方法就停在旧画面上。
		s.publish(sseEvent{event: "changed", data: string(ev.Params)})
	}
}

// publish 把一条事件推给所有 SSE 客户端。
//
// 队列满时丢弃而不是阻塞：一个卡住的浏览器标签页不该反过来拖住广播者，
// 漏掉的那次下一次兜底 tick 会自己补上。
func (s *Server) publish(ev sseEvent) {
	if ev.data == "" {
		ev.data = "{}"
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for ch := range s.clients {
		select {
		case ch <- ev:
		default:
		}
	}
}

// readOnly 把非 GET/HEAD 请求挡在路由之外。
func readOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet, http.MethodHead:
			next.ServeHTTP(w, r)
		default:
			w.Header().Set("Allow", "GET, HEAD")
			writeJSON(w, http.StatusMethodNotAllowed, map[string]any{
				"error": "控制台是只读的；状态变更请用 specrune CLI",
			})
		}
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	// 优先服务内嵌的构建产物（web/ 产出的 index.html）。
	if data, err := webrootFS.ReadFile("webroot/index.html"); err == nil && len(data) > 0 {
		_, _ = w.Write(data)
		return
	}
	// 兜底：构建产物缺失时仍提供一个可用的页面（极少见，保证二进制不坏）。
	// 用占位符替换而不是 printf 模板：CSS 里到处都是 `%`，走 printf 就得
	// 把它们全部写成 `%%`，而漏掉一个就是一个「页面能打开但样式坏掉」的 bug。
	_, _ = io.WriteString(w, strings.ReplaceAll(pageHTML, "{{VERSION}}", s.opts.Version))
}

// Snapshot 描述控制台看到的一份状态。
type Snapshot struct {
	Daemon     ipc.StatusResult       `json:"daemon"`
	DaemonUp   bool                   `json:"daemonUp"`
	Repos      []ipc.RepoStatus       `json:"repos"`
	Snapshots  []trellis.SnapshotMeta `json:"snapshots"`
	ServerTime string                 `json:"serverTime"`
	Error      string                 `json:"error,omitempty"`
}

// collect 汇总一次状态快照。
//
// 优先从守护进程取（它有跨仓库的实时视图），守护进程不可用时退回磁盘
// 直读。两条路径都失败时也返回一个结构化的结果而不是 5xx——看板应该
// 显示「守护进程没在跑」，而不是一个白屏。
func (s *Server) collect() Snapshot {
	out := Snapshot{ServerTime: time.Now().Format(time.RFC3339)}

	if !s.opts.NoDaemon {
		client, err := daemon.Connect()
		if err == nil {
			defer func() { _ = client.Close() }()
			var st ipc.StatusResult
			callErr := client.Call(ipc.MethodDaemonStatus, map[string]any{}, &st)
			if callErr == nil {
				out.Daemon = st
				out.DaemonUp = true
				repos := st.Repos
				if repos == nil {
					repos = []ipc.RepoStatus{}
				}
				out.Repos = repos
				for _, r := range repos {
					if r.Missing {
						continue
					}
					out.Snapshots = append(out.Snapshots, trellis.ListSnapshots(r.Root)...)
					break
				}
				return out
			}
			out.Error = "守护进程响应异常: " + callErr.Error()
		} else {
			out.Error = "守护进程未运行（显示的是磁盘直读结果）"
		}
	}

	// 磁盘直读兜底：至少让用户看到当前仓库
	root := trellis.FindRepoRoot("")
	if info, err := os.Stat(trellis.WorkflowDir(root)); err == nil && info.IsDir() {
		snap := localRepoStatus(root)
		out.Repos = []ipc.RepoStatus{snap}
		out.Snapshots = trellis.ListSnapshots(root)
	}
	if out.Repos == nil {
		out.Repos = []ipc.RepoStatus{}
	}
	if out.Snapshots == nil {
		out.Snapshots = []trellis.SnapshotMeta{}
	}
	return out
}

func localRepoStatus(root string) ipc.RepoStatus {
	st := ipc.RepoStatus{Root: root, Developer: trellis.Developer(root)}
	tasks, _ := trellis.IterActiveTasks(trellis.TasksDir(root))
	st.TaskCount = len(tasks)
	st.SpecCount = len(trellis.ListSpecs(root, nil, ""))
	active := trellis.ResolveActiveTask(root, "")
	if active.TaskRef != "" && !active.Stale {
		st.ActiveTask = active.TaskRef
		if abs, err := trellis.ResolveTaskRef(active.TaskRef, root); err == nil {
			if t, lerr := trellis.LoadTask(abs); lerr == nil && t != nil {
				st.ActiveTaskName = t.Title
				st.ActiveStatus = t.Status
			}
		}
	}
	return st
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.collect())
}

func (s *Server) handleTasks(w http.ResponseWriter, r *http.Request) {
	root := strings.TrimSpace(r.URL.Query().Get("root"))
	if root == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "缺少 root 参数"})
		return
	}
	if info, err := os.Stat(trellis.WorkflowDir(root)); err != nil || !info.IsDir() {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "不是一个 SpecRune 项目: " + root})
		return
	}

	tasks, _ := trellis.IterActiveTasks(trellis.TasksDir(root))
	statuses := trellis.StatusMap(tasks)
	active := trellis.ResolveActiveTask(root, "")
	activeRef := ""
	if active.TaskRef != "" {
		activeRef = filepath.Base(active.TaskRef)
	}

	// 展开子任务进度：看板上「父任务 3/5 完成」是扫一眼就能懂的信号，
	// 而一个停在 planning 的父任务底下有 3 个子任务在跑，是看板上最需要
	// 被看见的状态。
	type row struct {
		ipc.TaskSummary
		ChildDone int `json:"childDone"`
	}
	rows := make([]row, 0, len(tasks))
	for _, t := range tasks {
		sum := taskSummary(t, statuses, activeRef)
		rows = append(rows, row{TaskSummary: sum, ChildDone: sum.ChildDone})
	}
	archived, _ := trellis.IterArchivedTasks(root)
	archiveRows := make([]row, 0, len(archived))
	for _, t := range archived {
		sum := taskSummary(t, statuses, activeRef)
		archiveRows = append(archiveRows, row{TaskSummary: sum, ChildDone: sum.ChildDone})
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"root":    root,
		"tasks":   rows,
		"archive": archiveRows,
		"active":  activeRef,
	})
}

func taskSummary(t *trellis.TaskInfo, statuses map[string]string, activeRef string) ipc.TaskSummary {
	raw := trellis.TaskSummaryOf(t, statuses, activeRef)
	s := ipc.TaskSummary{
		Dir: t.DirName, Name: t.Name(), Title: t.Title,
		Status: trellis.DisplayStatus(t, statuses), Priority: t.Priority,
		Assignee: t.Assignee, Package: t.Package, Children: t.Children, Parent: t.Parent,
		CreatedAt: t.CreatedAt(), CompletedAt: t.CompletedAt(),
		Path: t.Directory, Active: t.DirName == activeRef,
	}
	if v, ok := raw["hasPrd"].(bool); ok {
		s.HasPRD = v
	}
	if v, ok := raw["hasDesign"].(bool); ok {
		s.HasDesign = v
	}
	if v, ok := raw["hasImpl"].(bool); ok {
		s.HasImplement = v
	}
	if v, ok := raw["contextCnt"].(int); ok {
		s.ContextCount = v
	}
	if v, ok := raw["childDone"].(int); ok {
		s.ChildDone = v
	}
	if v, ok := raw["archived"].(bool); ok {
		s.Archived = v
	}
	if v, ok := raw["archiveMonth"].(string); ok {
		s.ArchiveMonth = v
	}
	return s
}

func (s *Server) handleSnapshots(w http.ResponseWriter, r *http.Request) {
	root := strings.TrimSpace(r.URL.Query().Get("root"))
	if root == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "缺少 root 参数"})
		return
	}
	snaps := trellis.ListSnapshots(root)
	if snaps == nil {
		snaps = []trellis.SnapshotMeta{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"snapshots": snaps})
}

func (s *Server) handleSnapshot(w http.ResponseWriter, r *http.Request) {
	root := strings.TrimSpace(r.URL.Query().Get("root"))
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	if root == "" || id == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "需要 root 与 id 参数"})
		return
	}
	rec, err := trellis.LoadSnapshot(root, id)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, rec)
}

func (s *Server) handleSpecs(w http.ResponseWriter, r *http.Request) {
	root := strings.TrimSpace(r.URL.Query().Get("root"))
	if root == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "缺少 root 参数"})
		return
	}
	cfg, _ := trellis.LoadConfig(root)
	specs := trellis.ListSpecs(root, cfg, r.URL.Query().Get("package"))
	if specs == nil {
		specs = []trellis.SpecFile{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"specs": specs})
}

func (s *Server) handleSessions(w http.ResponseWriter, r *http.Request) {
	root := strings.TrimSpace(r.URL.Query().Get("root"))
	if root == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "缺少 root 参数"})
		return
	}
	sessions := trellis.ListSessions(root)
	if sessions == nil {
		sessions = []map[string]any{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"sessions": sessions})
}

func (s *Server) handleSubagents(w http.ResponseWriter, r *http.Request) {
	client, err := daemon.Connect()
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"subagents": []any{}, "error": "守护进程未运行"})
		return
	}
	defer func() { _ = client.Close() }()
	var out struct {
		Subagents []ipc.SubagentEntry `json:"subagents"`
	}
	if err := client.Call(ipc.MethodSubagentList, map[string]any{}, &out); err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"subagents": []any{}, "error": err.Error()})
		return
	}
	if out.Subagents == nil {
		out.Subagents = []ipc.SubagentEntry{}
	}
	writeJSON(w, http.StatusOK, out)
}

// handleEvents 是 SSE 端点。
//
// 为什么不轮询：看板的价值在于「变化立刻可见」。轮询要么慢（用户觉得
// 卡）要么频繁（每个打开的标签页都在打磁盘）。SSE 让服务端决定何时推送，
// 而推送的触发源现在是守护进程的通知广播——同一个真相来源。
//
// changed 有两个来源：守护进程通知（秒以下的延迟），以及下面那个 5s
// 兜底 tick（通知连接不可用时的保底）。前端对两者一视同仁。
func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "当前连接不支持流式响应"})
		return
	}
	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)

	ch := make(chan sseEvent, 8)
	s.mu.Lock()
	s.clients[ch] = struct{}{}
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		delete(s.clients, ch)
		s.mu.Unlock()
	}()

	fmt.Fprint(w, ": connected\n\n")
	flusher.Flush()

	// 心跳：代理与某些杀软会掐掉长时间静默的连接，而一个「看起来连着
	// 但收不到更新」的看板比明确断开更难排查。
	heartbeat := time.NewTicker(25 * time.Second)
	defer heartbeat.Stop()
	// 兜底 tick：通知连接可能不可用（守护进程没跑、AF_UNIX 被禁、
	// 或 NoDaemon 模式），此时定期推送仍能让看板自己刷新。
	fallback := time.NewTicker(5 * time.Second)
	defer fallback.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case ev := <-ch:
			fmt.Fprintf(w, "event: %s\ndata: %s\n\n", ev.event, ev.data)
			flusher.Flush()
		case <-fallback.C:
			fmt.Fprintf(w, "event: changed\ndata: %s\n\n", time.Now().Format(time.RFC3339))
			flusher.Flush()
		case <-fallback.C:
			fmt.Fprintf(w, "event: tick\ndata: %s\n\n", time.Now().Format(time.RFC3339))
			flusher.Flush()
		case <-heartbeat.C:
			fmt.Fprint(w, ": ping\n\n")
			flusher.Flush()
		}
	}
}

// Addr 返回实际监听地址。
func (s *Server) Addr() string {
	if s.ln != nil {
		return s.ln.Addr().String()
	}
	return s.opts.Addr
}

// openBrowser 尝试打开系统浏览器。
func openBrowser(url string) error { return platform.OpenURL(url) }

// itoa 供模板拼接使用。
func itoa(n int) string { return strconv.Itoa(n) }
