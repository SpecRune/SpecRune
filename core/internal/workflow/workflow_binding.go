package workflow

import (
	"crypto/rand"
	json "encoding/json/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"specrune/internal/disk"
	"specrune/internal/task"
)

// 仅供短期回执使用。零值表示无可核对的任务。
type workflowTask struct {
	Ref           string
	ID            string // 物理目录摘要，也用于核对会话指针
	Instance      string // 窗口查找代次的键，只有同目录重建时才与 id 不同
	binding       string
	CancelVersion string // 只在取消时核对本次写出的 task.json
}

// 绑定号无法区分同一指针上的停止和撤权。只在本次投递期间保留操作前
// 的有界只读窗口。
type workflowObservation struct {
	workflowTask
	Before *Store
}

func ObserveWorkflowSession(root, key string) (workflowObservation, error) {
	if workflowHost(key) == "" {
		return workflowObservation{}, errWorkflow
	}
	resolved, id, err := workflowRoot(root)
	if err != nil {
		return workflowObservation{}, err
	}
	s, err := loadWorkflowStore(resolved, id)
	if err != nil {
		return workflowObservation{}, err
	}
	ti, err := workflowBinding(resolved, key)
	return workflowObservation{workflowTask: ti, Before: s}, err
}

// 等锁时最后一条活动可能被裁掉。核对前后同一请求，不能用最后活动的
// 运行号排除绑定前就已开始的工具。绑定与运行仍由写入路径核对。
func (o workflowObservation) retained(w *Store, session string, input WorkflowInput) bool {
	if input.Kind != "end" && input.Kind != "stop" {
		return false
	}
	before := o.Before.history()
	for _, p := range w.progress.Pending {
		if p.Session == session &&
			(input.Kind == "stop" || input.Operation == p.Operation) && slices.Contains(before, p) {
			return true
		}
	}
	return false
}

func (o workflowObservation) current(w *Store, session string, input WorkflowInput) bool {
	b := o.Before
	if b == nil || b.Worktree != w.Worktree || b.Repo != w.Repo || b.Epoch != "" && b.Epoch != w.Epoch ||
		b.Seq > w.Seq || b.Seq+1 < w.First {
		return false
	}
	// 即使游标后的增量完整，原运行的最后一项依据或同号请求也可能已被裁掉。
	// 等锁期间移到窗口外的起点必须与先前观察到的整条记录相同。
	if b.First < w.First {
		foundRun := false
		for _, p := range slices.Backward(b.Events) {
			if p.Session != session {
				continue
			}
			lost := p.Seq < w.First && !slices.Contains(w.progress.Pending, p)
			if !foundRun && (p.Kind != "end" || p.TaskRef != "" || p.Outcome == "revoked") {
				if lost && !o.retained(w, session, input) {
					return false
				}
				foundRun = true
			}
			if lost && input.Operation != "" && p.Operation == input.Operation {
				return false
			}
		}
	}
	for _, p := range w.Events[b.Seq+1-w.First:] {
		if p.Session != session {
			continue
		}
		// 同一撤权的重复投递仍由 end 幂等确认，不能再切断一次运行。
		if p.Kind == "stop" || p.Outcome == "revoked" && (input.Kind != "end" || p.Operation != input.Operation) {
			return false
		}
		// 结束不能认领等锁期间才出现的请求。既有无绑定请求仍可跨越改绑。
		if input.Kind == "end" {
			if p.Kind == "begin" && p.Operation == input.Operation {
				return false
			}
		} else if o.Ref == "" && p.TaskRef != "" {
			// 从无绑定切到任务再解绑时，指针前后都为空。
			return false
		}
	}
	return true
}

// 旧会话文件必须逐字节同名。任务优先精确查找，目录项拼写不同时
// 由当前卷确认别名，包括大小写和组合字符差异。
func workflowEntry(path string, ti os.FileInfo) string {
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		return ""
	}
	base := filepath.Base(path)
	for _, entry := range entries {
		if entry.Name() == base {
			return base
		}
	}
	if ti != nil {
		for _, entry := range entries {
			if entry.IsDir() {
				if info, err := entry.Info(); err == nil && os.SameFile(info, ti) {
					return entry.Name()
				}
			}
		}
	}
	return ""
}

// 任务目录跨重命名保持身份，task.json 则在每次写入时都会换文件。
// 查不到可信身份时不记录，绝不能反过来让任务操作失败。
func ResolveTarget(root, ref string) (workflowTask, string) {
	if !validTaskReference(ref) {
		return workflowTask{}, ""
	}
	if parent, err := os.Lstat(disk.TasksDir(root)); err != nil || !parent.IsDir() {
		return workflowTask{}, ""
	}
	dir := filepath.Join(root, filepath.FromSlash(ref))
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() {
		return workflowTask{}, ""
	}
	name := workflowEntry(dir, info)
	actual := disk.DirWorkflow + "/" + disk.DirTasks + "/" + name
	current, err := os.Lstat(dir)
	if !validTaskReference(actual) || err != nil || !os.SameFile(current, info) {
		return workflowTask{}, ""
	}
	id := FileID(dir, info)
	if id == "" {
		return workflowTask{}, ""
	}
	hash := disk.HashValue(id)
	ti := workflowTask{Ref: actual, ID: hash, Instance: hash}
	// 取消、归档可能经由 /var 等别名进入，与窗口读者使用同一真实根。
	resolved, err := filepath.EvalSymlinks(root)
	if err != nil {
		return workflowTask{}, ""
	}
	// 从同一份 task.json 取状态和实例号，避免跨越原地覆盖拼出错误的绑定。
	body, err := workflowBytes(filepath.Join(resolved, filepath.FromSlash(actual), disk.FileTaskJSON))
	var data map[string]any
	if err != nil || json.Unmarshal(body, &data) != nil {
		return workflowTask{}, ""
	}
	if value, ok := data["instance_id"]; ok {
		instance, _ := value.(string)
		if !ReceiptID.MatchString(instance) {
			return workflowTask{}, ""
		}
		ti.Instance = disk.HashValue(hash + "/" + instance)
	}
	return ti, disk.StringValue(data["status"])
}

// 只继承同一会话仍然有效的绑定，读取前与观察路径一样核对物理根目录。
// 捡回时 status 还是 canceled，即使遗留旧指针也不能当成连续的 start。
func StartBinding(root, key, ref string, ctx map[string]any) workflowObservation {
	delete(ctx, disk.KeyContextHash)
	delete(ctx, disk.KeyWorkflowTaskHash)
	delete(ctx, disk.KeyWorkflowBinding)
	if host := workflowHost(key); host == "" || ctx[disk.KeyPlatform] != host {
		return workflowObservation{}
	}
	resolved, id, err := workflowRoot(root)
	if err != nil {
		return workflowObservation{}
	}
	target, _ := ResolveTarget(resolved, ref)
	if target.ID == "" {
		return workflowObservation{}
	}
	s, loadErr := loadWorkflowStore(resolved, id)
	previous, err := workflowBinding(resolved, key)
	if err == nil && previous.binding != "" && previous.Instance == target.Instance && previous.Ref == target.Ref &&
		(target.Instance == target.ID || loadErr == nil && s.Generations[target.Instance] != "") {
		target.binding = previous.binding
	} else {
		target.binding = disk.HashValue(rand.Text())
	}
	ctx[disk.KeyContextHash] = disk.HashValue(key)
	ctx[disk.KeyWorkflowTaskHash] = target.ID
	ctx[disk.KeyWorkflowBinding] = target.binding
	if loadErr != nil {
		return workflowObservation{}
	}
	return workflowObservation{workflowTask: target, Before: s}
}

func workflowHost(key string) string {
	host := disk.PlatformFromContextKey(key)
	if host == "" || key == host || disk.SanitizeKey(key) != key || strings.HasPrefix(key, "pi_process_") {
		return ""
	}
	return host
}

func FileVersion(path string) string {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return ""
	}
	id := FileID(path, info)
	if id == "" {
		return ""
	}
	return disk.HashValue(id + "/" + info.ModTime().UTC().Format(time.RFC3339Nano))
}

// 同一任务捡回后可以再次取消。即使状态又是 canceled，也只能投递本次写入。
func (t workflowTask) stillCanceled(root string) bool {
	current, status := ResolveTarget(root, t.Ref)
	if current.Instance != t.Instance || current.Ref != t.Ref || t.CancelVersion == "" {
		return false
	}
	path := filepath.Join(root, filepath.FromSlash(t.Ref), disk.FileTaskJSON)
	return task.IsUnboundStatus(status) && FileVersion(path) == t.CancelVersion
}

// 会话归属与任务名称无关。新指针核对写入时的键，旧指针必须能按
// 原名找到目录项，不能用大小写别名认领另一个会话。
func readWorkflowPointer(path, key string) (map[string]any, error) {
	raw, err := workflowBytes(path)
	if err != nil {
		return nil, err
	}
	var binding map[string]any
	if pending, err := SessionPending(path, raw); err != nil || pending {
		return nil, errWorkflow
	}
	if json.Unmarshal(raw, &binding) != nil || binding == nil {
		return nil, errWorkflow
	}
	if host, ok := binding[disk.KeyPlatform]; ok && host != workflowHost(key) {
		return nil, errWorkflow
	}
	owner, ok := binding[disk.KeyContextHash]
	if ok && owner != disk.HashValue(key) || !ok && workflowEntry(path, nil) == "" {
		return nil, errWorkflow
	}
	return binding, nil
}

// 与原有会话和任务读者一样按精确键取值。结构体的 JSON 解码会将
// CURRENT_TASK、STATUS 等扩展字段误当成 current_task、status。
func workflowBinding(root, key string) (workflowTask, error) {
	path := disk.SessionPath(root, key)
	binding, err := readWorkflowPointer(path, key)
	fallback := false
	if legacy, ok := strings.CutPrefix(key, "dsh_"); ok && os.IsNotExist(err) {
		fallback = true
		path = disk.SessionPath(root, "dsh_session-"+legacy)
		binding, err = readWorkflowPointer(path, key)
	}
	if os.IsNotExist(err) {
		return workflowTask{}, nil
	}
	if err != nil {
		return workflowTask{}, errWorkflow
	}
	ref := str(binding[disk.KeyCurrentTask])
	if ref == "" {
		if v := binding[disk.KeyCurrentTask]; v != nil && v != "" {
			return workflowTask{}, errWorkflow
		}
		return workflowTask{}, nil
	}
	target, status := ResolveTarget(root, ref)
	if id, ok := binding[disk.KeyWorkflowTaskHash]; target.ID == "" || ok && id != target.ID {
		return workflowTask{}, errWorkflow
	}
	if status == "" || task.IsUnboundStatus(status) {
		return workflowTask{}, errWorkflow
	}
	// DSH 只读回退键会在新键被移除后再次出现。即使旧文件没有变动，
	// 也只能证明此刻的任务，不能证明仍是同一次绑定。
	if fallback {
		return target, nil
	}
	if id, ok := binding[disk.KeyWorkflowBinding]; ok {
		target.binding, _ = id.(string)
		if !ReceiptID.MatchString(target.binding) {
			return workflowTask{}, errWorkflow
		}
	} else {
		// 旧指针只读兼容，以该文件本身辨认连续性。后续显式重复绑定
		// 会把此标识随指针写入，观察路径不改动会话文件。
		target.binding = FileVersion(path)
		if target.binding == "" {
			return workflowTask{}, errWorkflow
		}
	}
	return target, nil
}

// str 取 JSON 值里的字符串，非字符串返回空串（工作流侧自用的小助手）。
func str(v any) string {
	s, _ := v.(string)
	return s
}
