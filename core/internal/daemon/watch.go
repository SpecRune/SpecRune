package daemon

import (
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"

	"specrune/internal/ipc"
	"specrune/internal/platform"
	"specrune/internal/trellis"
)

// WatchDebounce 是文件事件的合并窗口。
//
// 一次 `git checkout` 或 `task.py archive` 会在一瞬间产生几十个事件。
// 不合并的话看板会被刷屏，而刷新本身又要读磁盘——于是文件变化变成
// 磁盘负载。200ms 是「人感觉不到延迟」与「一批操作合成一次」的折中。
const WatchDebounce = 200 * time.Millisecond

// watcherDirs 是每个仓库下要监听的子目录（相对 `.trellis/`）。
//
// fsnotify 不递归，所以新出现的子目录要在收到 CREATE 事件时补挂。
// `.specrune` 被刻意排除：快照是本进程自己写的，监听它会让
// 「写快照 → 事件 → 广播 → 读状态」形成一个自反馈回路。
var watcherDirs = []string{
	DirTasks,
	DirSpec,
	DirWorkspace,
	filepath.Join(DirRuntime, DirSessions),
}

const (
	DirTasks     = "tasks"
	DirSpec      = "spec"
	DirWorkspace = "workspace"
	DirRuntime   = ".runtime"
	DirSessions  = "sessions"
	dirSpecrune  = ".specrune"
)

// Watcher 监视已注册仓库的 `.trellis/` 目录并广播变更。
//
// 它的定位是**加速器**而非真相来源：所有状态永远从磁盘读。因此
// fsnotify 初始化失败、监听丢事件、目录添加失败，都只降级为
// 「看板刷新慢一点」，绝不影响任何命令的正确性。
type Watcher struct {
	logger *log.Logger
	notify func(ipc.StateChangedEvent)

	mu      sync.Mutex
	watched map[string]bool // 规范化的绝对路径
	w       *fsnotify.Watcher
	ready   bool
}

// NewWatcher 构造一个监听器（尚未启动）。
func NewWatcher(logger *log.Logger, notify func(ipc.StateChangedEvent)) *Watcher {
	return &Watcher{logger: logger, notify: notify, watched: map[string]bool{}}
}

// Run 运行事件循环，直到 stop 被关闭。
func (w *Watcher) Run(stop <-chan struct{}) {
	fsw, err := fsnotify.NewWatcher()
	if err != nil {
		// 降级：没有监听器，看板靠手动刷新与轮询。这是可接受的，
		// 所以这里只记一条日志，不返回错误。
		if w.logger != nil {
			w.logger.Printf("文件监听不可用（降级为手动刷新）: %v", err)
		}
		<-stop
		return
	}
	defer func() { _ = fsw.Close() }()

	w.mu.Lock()
	w.w = fsw
	w.ready = true
	w.mu.Unlock()

	timer := time.NewTimer(time.Hour)
	if !timer.Stop() {
		<-timer.C
	}
	pending := map[string]bool{}

	for {
		select {
		case <-stop:
			return

		case ev, ok := <-fsw.Events:
			if !ok {
				return
			}
			w.handleEvent(ev)
			kind := classifyEvent(ev.Name)
			if kind == "" {
				continue
			}
			pending[kind] = true
			timer.Reset(WatchDebounce)

		case <-timer.C:
			for kind := range pending {
				w.emit(kind, "")
			}
			pending = map[string]bool{}

		case err, ok := <-fsw.Errors:
			if !ok {
				return
			}
			if w.logger != nil {
				w.logger.Printf("文件监听错误: %v", err)
			}
		}
	}
}

// WatchRepo 开始监听一个仓库。可以重复调用。
func (w *Watcher) WatchRepo(root string) {
	w.mu.Lock()
	fsw, ready := w.w, w.ready
	w.mu.Unlock()

	if !ready || fsw == nil {
		return
	}
	for _, sub := range watcherDirs {
		dir := filepath.Join(root, trellis.DirWorkflow, sub)
		w.addDir(dir)
	}
	// 任务目录下的每个任务子目录也挂上，这样 prd.md 的编辑能被立刻看到
	tasksDir := filepath.Join(root, trellis.DirWorkflow, DirTasks)
	entries, err := os.ReadDir(tasksDir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.IsDir() {
			w.addDir(filepath.Join(tasksDir, e.Name()))
		}
	}
}

func (w *Watcher) addDir(dir string) {
	key := platform.NormalizePath(dir)
	w.mu.Lock()
	if w.watched[key] {
		w.mu.Unlock()
		return
	}
	w.watched[key] = true
	fsw := w.w
	w.mu.Unlock()

	if fsw == nil {
		return
	}
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		// 目录还不存在是正常的（很多仓库没有 workspace/），
		// 记下来避免反复 stat，等它出现时靠父目录的 CREATE 事件补挂。
		return
	}
	if err := fsw.Add(dir); err != nil && w.logger != nil {
		w.logger.Printf("添加监听失败 %s: %v", dir, err)
	}
}

func (w *Watcher) handleEvent(ev fsnotify.Event) {
	if classifyEvent(ev.Name) == "" {
		return
	}
	// 新建目录要补挂监听——fsnotify 不递归，漏掉这一步会让
	// 归档后新建的月份目录、新建任务的目录都变成监听盲区。
	if ev.Op&(fsnotify.Create|fsnotify.Rename) == 0 {
		return
	}
	if info, err := os.Stat(ev.Name); err == nil && info.IsDir() {
		w.addDir(ev.Name)
	}
}

// classifyEvent 把文件路径归类，返回空串表示这个事件不关心。
func classifyEvent(path string) string {
	slashed := filepath.ToSlash(path)
	switch {
	case strings.Contains(slashed, "/.trellis/"+dirSpecrune+"/"):
		// 自反馈防护：快照是我们自己写的，忽略
		return ""
	case strings.Contains(slashed, "/.trellis/"+DirRuntime+"/"):
		return "session"
	case strings.Contains(slashed, "/.trellis/"+DirTasks+"/"):
		return "task"
	case strings.Contains(slashed, "/.trellis/"+DirSpec+"/"):
		return "spec"
	case strings.Contains(slashed, "/.trellis/"+DirWorkspace+"/"):
		return "journal"
	case strings.HasSuffix(slashed, "/.trellis/config.yaml"),
		strings.HasSuffix(slashed, "/.trellis/workflow.md"):
		return "config"
	default:
		return ""
	}
}

func (w *Watcher) emit(kind, detail string) {
	if w.notify != nil {
		w.notify(ipc.StateChangedEvent{Kind: kind, Detail: detail})
	}
}

// WatcherActive 表示文件监听是否真的在运行。
func (w *Watcher) WatcherActive() bool {
	if w == nil {
		return false
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.ready
}
