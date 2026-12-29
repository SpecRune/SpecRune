package specrune

import (
	"crypto/rand"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// 仅供短期回执使用。零值表示无可核对的任务。
type workflowTask struct {
	ref           string
	id            string
	binding       string
	cancelVersion string // 只在取消时核对本次写出的 task.json
}

// 绑定号无法区分同一指针上的停止和撤权。只在本次投递期间保留操作前
// 的有界只读窗口；改名涉及多个会话时共享同一次取样。
type workflowObservation struct {
	workflowTask
	before *WorkflowWindow
}

func observeWorkflow(root string) workflowObservation {
	w, _ := ReadWorkflowEvents(root, "", 0)
	return workflowObservation{before: w}
}

func observeWorkflowSession(root, key string) (workflowObservation, error) {
	if workflowHost(key) == "" {
		return workflowObservation{}, errWorkflow
	}
	o := observeWorkflow(root)
	task, err := captureWorkflowBinding(root, key, "")
	o.workflowTask = task
	return o, err
}

func (o workflowObservation) current(w *WorkflowWindow, session string, input WorkflowInput) bool {
	b := o.before
	if b == nil || b.Worktree != w.Worktree || b.Repo != w.Repo || b.Epoch != "" && b.Epoch != w.Epoch ||
		b.Seq > w.Seq || b.Seq+1 < w.First {
		return false
	}
	// 即使游标后的增量完整，原运行的最后一项依据或同号请求也可能已被裁掉。
	if b.First < w.First {
		foundRun := false
		for _, p := range slices.Backward(b.Events) {
			if p.Session != session {
				continue
			}
			if !foundRun && (p.Kind != "end" || p.TaskRef != "" || p.Outcome == "revoked") {
				if p.Seq < w.First {
					return false
				}
				foundRun = true
			}
			if p.Seq < w.First && input.Operation != "" && p.Operation == input.Operation {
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
		} else if o.ref == "" && p.TaskRef != "" {
			// 从无绑定切到任务再解绑时，指针前后都为空。
			return false
		}
	}
	return true
}

// 按目录项辨认真实拼写。旧会话文件必须逐字节同名；任务允许不同拼写，
// 但必须再用文件系统身份判定，大小写敏感卷上的两个目录不能合并。
func workflowEntry(path string, task os.FileInfo) string {
	dir, err := os.Open(filepath.Dir(path))
	if err != nil {
		return ""
	}
	defer func() { _ = dir.Close() }()
	base := filepath.Base(path)
	for {
		names, err := dir.Readdirnames(128)
		for _, name := range names {
			if task == nil && name == base {
				return name
			}
			if task != nil && strings.EqualFold(name, base) {
				info, err := os.Lstat(filepath.Join(dir.Name(), name))
				if err == nil && os.SameFile(info, task) {
					return name
				}
			}
		}
		if err != nil {
			return ""
		}
	}
}

// 任务目录跨重命名保持身份，task.json 则在每次写入时都会换文件。
// 查不到可信身份时不记录，绝不能反过来让任务操作失败。
func workflowTarget(root, ref string) workflowTask {
	if !validTaskReference(ref) {
		return workflowTask{}
	}
	if parent, err := os.Lstat(TasksDir(root)); err != nil || !parent.IsDir() {
		return workflowTask{}
	}
	dir := filepath.Join(root, filepath.FromSlash(ref))
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() {
		return workflowTask{}
	}
	name := workflowEntry(dir, info)
	actual := DirWorkflow + "/" + DirTasks + "/" + name
	if !validTaskReference(actual) {
		return workflowTask{}
	}
	id := workflowFileID(dir, info)
	if id == "" {
		return workflowTask{}
	}
	return workflowTask{ref: actual, id: HashValue(id)}
}

// 只继承同一会话仍然有效的绑定，读取前与观察路径一样核对物理根目录。
// 捡回时 status 还是 canceled，即使遗留旧指针也不能当成连续的 start。
func workflowStartBinding(root, key, ref string) workflowTask {
	target := workflowTarget(root, ref)
	if resolved, _, err := workflowRoot(root); err == nil && target.id != "" {
		previous, err := workflowBinding(resolved, key, "")
		if err == nil && previous.binding != "" && previous.id == target.id && previous.ref == target.ref {
			return previous
		}
	}
	target.binding = HashValue(rand.Text())
	return target
}

func workflowHost(key string) string {
	host := platformFromContextKey(key)
	if host == "" || key == host || SanitizeKey(key) != key || strings.HasPrefix(key, "pi_process_") {
		return ""
	}
	return host
}

// 锁外取样和窗口锁内复核使用同一物理根目录。无绑定也是一个确定的结果，
// 不可把身份不明、指针损坏或项目禁用视为无绑定。
func captureWorkflowBinding(root, key, ref string) (workflowTask, error) {
	if workflowHost(key) == "" {
		return workflowTask{}, errWorkflow
	}
	resolved, _, err := workflowRoot(root)
	if err != nil {
		return workflowTask{}, err
	}
	return workflowBinding(resolved, key, ref)
}

func workflowFileVersion(path string) string {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return ""
	}
	id := workflowFileID(path, info)
	if id == "" {
		return ""
	}
	return HashValue(id + "/" + info.ModTime().UTC().Format(time.RFC3339Nano))
}

func workflowTaskStatus(path string) string {
	body, err := workflowBytes(path)
	var data map[string]any
	if err != nil || json.Unmarshal(body, &data) != nil {
		return ""
	}
	return stringValue(data["status"])
}

// 同一任务捡回后可以再次取消。即使状态又是 canceled，也只能投递本次写入。
func (task workflowTask) stillCanceled(root string) bool {
	current := workflowTarget(root, task.ref)
	if current.id != task.id || current.ref != task.ref || task.cancelVersion == "" {
		return false
	}
	path := filepath.Join(root, filepath.FromSlash(task.ref), FileTaskJSON)
	return IsUnboundStatus(workflowTaskStatus(path)) && workflowFileVersion(path) == task.cancelVersion
}

// 会话归属与任务名称无关。新指针核对写入时的键，旧指针必须能按
// 原名找到目录项，不能用大小写别名认领另一个会话。
func readWorkflowPointer(path, key string) (map[string]any, error) {
	raw, err := workflowBytes(path)
	if err != nil {
		return nil, err
	}
	var binding map[string]any
	if sessionUnconfirmed(path, raw) || json.Unmarshal(raw, &binding) != nil || binding == nil {
		return nil, errWorkflow
	}
	owner, stamped := binding[keyContextHash]
	if stamped && owner != HashValue(key) || !stamped && workflowEntry(path, nil) == "" {
		return nil, errWorkflow
	}
	return binding, nil
}

// 与原有会话和任务读者一样按精确键取值。结构体的 JSON 解码会将
// CURRENT_TASK、STATUS 等扩展字段误当成 current_task、status。
func workflowBinding(root, key, expected string) (workflowTask, error) {
	path := SessionPath(root, key)
	binding, err := readWorkflowPointer(path, key)
	fallback := false
	if legacy, ok := strings.CutPrefix(key, "dsh_"); ok && os.IsNotExist(err) {
		fallback = true
		path = SessionPath(root, "dsh_session-"+legacy)
		binding, err = readWorkflowPointer(path, key)
	}
	if os.IsNotExist(err) && expected == "" {
		return workflowTask{}, nil
	}
	if err != nil {
		return workflowTask{}, errWorkflow
	}
	ref := stringValue(binding[keyCurrentTask])
	if expected != "" && expected != ref {
		return workflowTask{}, errWorkflow
	}
	if ref == "" {
		if v := binding[keyCurrentTask]; v != nil && v != "" {
			return workflowTask{}, errWorkflow
		}
		return workflowTask{}, nil
	}
	task := workflowTarget(root, ref)
	if id, ok := binding[keyWorkflowTaskHash]; task.id == "" || ok && id != task.id {
		return workflowTask{}, errWorkflow
	}
	status := workflowTaskStatus(filepath.Join(root, filepath.FromSlash(task.ref), FileTaskJSON))
	if status == "" || IsUnboundStatus(status) {
		return workflowTask{}, errWorkflow
	}
	// DSH 只读回退键会在新键被移除后再次出现。即使旧文件没有变动，
	// 也只能证明此刻的任务，不能证明仍是同一次绑定。
	if fallback {
		return task, nil
	}
	if id, ok := binding[keyWorkflowBinding]; ok {
		task.binding, _ = id.(string)
		if !receiptID.MatchString(task.binding) {
			return workflowTask{}, errWorkflow
		}
	} else {
		// 旧指针只读兼容，以该文件本身辨认连续性。后续显式重复绑定
		// 会把此标识随指针写入，观察路径不改动会话文件。
		task.binding = workflowFileVersion(path)
		if task.binding == "" {
			return workflowTask{}, errWorkflow
		}
	}
	return task, nil
}
