// Package console 实现只读控制台。
//
// 「只读」是设计约束而不是尚未实现的功能：控制台的职责是**观察**，
// 一旦它能改状态，它就必须自己回答权限、并发与冲突问题，而这些问题的
// 正确答案都在守护进程那边。把写操作留在 CLI 与 IPC 上，控制台就永远
// 不可能成为「另一个真相来源」。
package console

import (
	"embed"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"specrune/internal/ipc"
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
}

// Server 是控制台 HTTP 服务。
type Server struct {
	opts Options
	http *http.Server
	ln   net.Listener
}

// New 构造控制台服务。
func New(opts Options) (*Server, error) {
	if opts.Addr == "" {
		opts.Addr = DefaultAddr
	}
	if opts.Logger == nil {
		opts.Logger = io.Discard
	}
	s := &Server{opts: opts}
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

	err = s.http.Serve(ln)
	if err == http.ErrServerClosed {
		return nil
	}
	return err
}

// Shutdown 停止服务。
func (s *Server) Shutdown() {
	if s.http != nil {
		_ = s.http.Close()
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
	serveIndex(w, s.opts.Version, webrootFS)
}

// serveIndex 输出索引页：优先回内嵌构建产物，缺失时回退到内联 pageHTML。
//
// 为什么从 handleIndex 抽出来：//go:embed 在编译期固化，测试没法真的造出
// 「构建产物缺失」——想覆盖回退分支只能写一个永远为真的假测试。把文件系统
// 作为参数注入，回退路径才可被真正走到（见 console_contracts_test.go）。
func serveIndex(w http.ResponseWriter, version string, webroot fs.FS) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	// 优先服务内嵌的构建产物（web/ 产出的 index.html）。
	if data, err := fs.ReadFile(webroot, "webroot/index.html"); err == nil && len(data) > 0 {
		_, _ = w.Write(data)
		return
	}
	// 兜底：构建产物缺失时仍提供一个可用的页面（极少见，保证二进制不坏）。
	// 用占位符替换而不是 printf 模板：CSS 里到处都是 `%`，走 printf 就得
	// 把它们全部写成 `%%`，而漏掉一个就是一个「页面能打开但样式坏掉」的 bug。
	_, _ = io.WriteString(w, strings.ReplaceAll(pageHTML, "{{VERSION}}", version))
}

// Snapshot 描述控制台看到的一份状态。
type Snapshot struct {
	Repos      []ipc.RepoStatus       `json:"repos"`
	Snapshots  []trellis.SnapshotMeta `json:"snapshots"`
	ServerTime string                 `json:"serverTime"`
}

// collect 汇总一次状态快照：纯磁盘直读。
//
// 守护进程删除后看板只剩这一条路径，「从哪读」不再是运行时选择而是结构
// 事实——看板显示的就是当前仓库在磁盘上的样子。
func (s *Server) collect() Snapshot {
	out := Snapshot{ServerTime: time.Now().Format(time.RFC3339)}

	// 至少让用户看到当前仓库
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
	// 自研 spawn 链路与守护进程都已删除（§4.5：运输层在 pi-subagents 进程内），
	// 看板不再有子代理实例可列——返回恒空集合而不是 404，前端契约保持不变。
	writeJSON(w, http.StatusOK, map[string]any{"subagents": []any{}})
}

// handleEvents 是 SSE 端点。
//
// 为什么不轮询：看板的价值在于「变化立刻可见」。轮询要么慢（用户觉得
// 卡）要么频繁（每个打开的标签页都在打磁盘）。SSE 让服务端决定何时推送。
//
// 推送内容只有两类：下面那个 5s tick（事件名 tick，前端对它整页刷新）
// 与心跳。守护进程的 state.changed 广播已随守护进程删除，5s tick 从
// 降级分支升为唯一刷新路径（console.go 注释明写这是设计好的降级形态）。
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

	fmt.Fprint(w, ": connected\n\n")
	flusher.Flush()

	// 心跳：代理与某些杀软会掐掉长时间静默的连接，而一个「看起来连着
	// 但收不到更新」的看板比明确断开更难排查。
	heartbeat := time.NewTicker(25 * time.Second)
	defer heartbeat.Stop()
	// 刷新 tick：看板的唯一推送源，定期让前端重读磁盘状态。
	tick := time.NewTicker(5 * time.Second)
	defer tick.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case <-tick.C:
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
