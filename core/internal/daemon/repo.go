package daemon

import (
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"specrune/internal/platform"
	"specrune/internal/trellis"
)

// RepoEntry 是注册表里的一条仓库记录。
type RepoEntry struct {
	Root      string `json:"root"`
	Alias     string `json:"alias,omitempty"`
	FirstSeen string `json:"firstSeen"`
	LastSeen  string `json:"lastSeen"`
}

// RepoRegistry 是守护进程的仓库名单。
//
// 存在的理由是把「看板需要知道有哪些仓库」这件事从「扫描磁盘」变成
// 「读一份名单」。扫描磁盘的版本要在每次启动时猜用户的项目在哪，
// 猜错了就是静默漏掉一个仓库。
type RepoRegistry struct {
	path   string
	logger *log.Logger

	mu    sync.Mutex
	repos map[string]RepoEntry
}

// NewRepoRegistry 加载或新建仓库注册表。
func NewRepoRegistry(path string, logger *log.Logger) *RepoRegistry {
	r := &RepoRegistry{path: path, logger: logger, repos: map[string]RepoEntry{}}
	raw, err := os.ReadFile(path)
	if err != nil {
		return r
	}
	var stored struct {
		Repos []RepoEntry `json:"repos"`
	}
	if err := json.Unmarshal(raw, &stored); err != nil {
		if logger != nil {
			logger.Printf("仓库注册表解析失败（将按空名单继续）: %v", err)
		}
		return r
	}
	for _, e := range stored.Repos {
		if e.Root == "" {
			continue
		}
		r.repos[platform.NormalizePath(e.Root)] = e
	}
	return r
}

func nowISO() string {
	return time.Now().UTC().Truncate(time.Second).Format("2006-01-02T15:04:05Z")
}

// Register 登记一个仓库（幂等）。
func (r *RepoRegistry) Register(root, alias string) RepoEntry {
	r.mu.Lock()
	defer r.mu.Unlock()

	key := platform.NormalizePath(root)
	entry, ok := r.repos[key]
	if !ok {
		entry = RepoEntry{Root: root, FirstSeen: nowISO()}
	}
	if strings.TrimSpace(alias) != "" {
		entry.Alias = alias
	}
	entry.Root = root
	entry.LastSeen = nowISO()
	r.repos[key] = entry
	r.persistLocked()
	return entry
}

// Unregister 移除一个仓库，返回是否真的移除了。
func (r *RepoRegistry) Unregister(root string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()

	key := platform.NormalizePath(root)
	if _, ok := r.repos[key]; !ok {
		return false
	}
	delete(r.repos, key)
	r.persistLocked()
	return true
}

// PruneMissing 剪除全部失效条目（项目标记目录不在了），返回被剪除的根路径。
//
// 判定复用 repoMissing，与 `repo list` 的 `[路径不存在]`、看板的「路径失效」
// 同一口径（规格 §22.2）：剪掉的必须是用户已经看得见的那批失效项。
//
// 不设交互确认也不需要回滚方案：失效条目迟早会回来——在该项目里再跑任何
// specrune 命令，握手就会重新注册，剪除只损失 firstSeen / lastSeen 与别名。
// 无可剪条目时不重写文件：这份注册表是用户级常驻状态，没必要为一次空操作
// 换掉 inode 与 mtime。
func (r *RepoRegistry) PruneMissing() []string {
	r.mu.Lock()
	defer r.mu.Unlock()

	var removed []string
	for key, e := range r.repos {
		if !repoMissing(e.Root) {
			continue
		}
		removed = append(removed, e.Root)
		delete(r.repos, key)
	}
	if len(removed) == 0 {
		return nil
	}
	sort.Strings(removed)
	r.persistLocked()
	return removed
}

// Entries 返回全部注册记录，按根路径排序。
func (r *RepoRegistry) Entries() []RepoEntry {
	r.mu.Lock()
	defer r.mu.Unlock()

	out := make([]RepoEntry, 0, len(r.repos))
	for _, e := range r.repos {
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Root < out[j].Root })
	return out
}

func (r *RepoRegistry) persistLocked() {
	list := make([]RepoEntry, 0, len(r.repos))
	for _, e := range r.repos {
		list = append(list, e)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Root < list[j].Root })

	payload := map[string]any{"version": 1, "repos": list}
	enc, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return
	}
	if err := os.MkdirAll(filepath.Dir(r.path), 0o700); err != nil {
		return
	}
	if err := trellis.WriteFileAtomic(r.path, append(enc, '\n'), 0o600); err != nil {
		if r.logger != nil {
			r.logger.Printf("仓库注册表写入失败: %v", err)
		}
	}
}

// repoMissing 判定一个注册条目是否已失效：项目标记目录 `.trellis/` 不在了
// （Stat 失败，或在但不是目录）。
//
// RepoStatusOf 的 Missing 与 PruneMissing 的剪除判定共用它，两个口径因此不会
// 分叉——「list 说不失效、prune 却剪掉」是这类命令最难查的一类不一致。
func repoMissing(root string) bool {
	info, err := os.Stat(trellis.WorkflowDir(root))
	return err != nil || !info.IsDir()
}

// RepoStatusOf 收集一个仓库的实时状态，供看板与 daemon.status 使用。
//
// 任何一项失败都降级为「该项为空」而不是整体失败：看板的职责是展示，
// 一个坏掉的 task.json 不该让整个仓库从看板上消失。
func RepoStatusOf(entry RepoEntry) RepoStatusSnapshot {
	snap := RepoStatusSnapshot{Root: entry.Root, Alias: entry.Alias}
	if repoMissing(entry.Root) {
		snap.Missing = true
		return snap
	}

	snap.Developer = trellis.Developer(entry.Root)
	if v := trellis.ReadProjectVersion(entry.Root); v != "" {
		snap.ProjectVersion = v
	}

	tasks, _ := trellis.IterActiveTasks(trellis.TasksDir(entry.Root))
	snap.TaskCount = len(tasks)

	if specs := trellis.ListSpecs(entry.Root, nil, ""); len(specs) > 0 {
		snap.SpecCount = len(specs)
	}

	// 活跃任务：取所有会话指针里最近活动的那一个。
	// 这是看板上「现在在做什么」的唯一来源，也是取消推断的直接结果——
	// 没有指针就是没有活跃任务，不猜。
	for _, sess := range trellis.ListSessions(entry.Root) {
		last, _ := sess["lastSeenAt"].(string)
		if last >= snap.LastActive {
			snap.LastActive = last
		}
		taskRef, _ := sess["taskRef"].(string)
		if taskRef == "" {
			continue
		}
		if snap.ActiveTask == "" || last >= snap.LastActive {
			abs, rerr := trellis.ResolveTaskRef(taskRef, entry.Root)
			if rerr != nil {
				continue
			}
			t, lerr := trellis.LoadTask(abs)
			if lerr != nil || t == nil {
				continue
			}
			snap.ActiveTask = trellis.NormalizeTaskRef(taskRef)
			snap.ActiveTaskName = t.Title
			snap.ActiveStatus = t.Status
		}
	}
	return snap
}

// RepoStatusSnapshot 是一个仓库的状态快照。
type RepoStatusSnapshot struct {
	Root           string
	Alias          string
	Developer      string
	ActiveTask     string
	ActiveTaskName string
	ActiveStatus   string
	TaskCount      int
	SpecCount      int
	LastActive     string
	ProjectVersion string
	Missing        bool
}
