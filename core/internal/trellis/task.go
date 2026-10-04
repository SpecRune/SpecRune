package trellis

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
)

// 任务状态取值。
//
// 上游用 planning / in_progress / completed，另有自定义状态的能力
// （见 workflow.md 的 status 扩展章节）。这里保留任意字符串，
// 只对已知值做语义判断。
const (
	StatusPlanning   = "planning"
	StatusInProgress = "in_progress"
	StatusCompleted  = "completed"
	StatusDone       = "done"
	StatusCanceled   = "canceled"
)

// taskStatusWhitelist 是**写入口**唯一接受的状态值（§15.2）。
//
// 读侧（§4.2）仍兼容任意字符串——上游与自定义扩展写下的状态不能被本实现
// 拒之门外；白名单只收窄本工具自己要写下去的值。其中 `done` 此前读得到、
// 写不到（§15.1）；`canceled` 是 §35 新增——任务被放弃，与「做完」是两件事，
// 此前只能删目录或谎称 completed，两者都破坏可追溯性。
var taskStatusWhitelist = []string{StatusPlanning, StatusInProgress, StatusCompleted, StatusDone, StatusCanceled}

// TaskStatusValues 返回白名单的稳定顺序副本。
// 报错要**一次列出全部可用值**（§14.2：一次报错即可自我纠错），
// 复制一份是防止调用方就地改动词表。
func TaskStatusValues() []string {
	return append([]string(nil), taskStatusWhitelist...)
}

// ValidTaskStatus 判断 status 是否在写入白名单内。
func ValidTaskStatus(status string) bool {
	return slices.Contains(taskStatusWhitelist, status)
}

// IsTerminalStatus 判断「完成」：写入会写 completedAt，且被读侧当作子任务
// 已完成计数（§15.2、§35）。
//
// 这是「什么算完成」的唯一规则：写侧（SetTaskStatus）与读侧的子任务进度
// 计数（ChildrenProgress / countDone）共用它——各写一遍
// `== completed || == done` 的话，词表加一项必然漏改。
// cli.go 的 statusLabel 是**展示**映射（done 显示为 completed），语义不同，
// 刻意不用本谓词，别顺手收敛。
//
// ⚠ `canceled` 不在这里，且不得加进来（§35）：取消的任务没做完，
// 加进来会让父任务的 [n/m done] 把取消的子任务算作已完成。
func IsTerminalStatus(status string) bool {
	return status == StatusCompleted || status == StatusDone
}

// IsUnboundStatus 判断「不再是在手工作」：写入后要解除全部会话指针
// （§35）。它是**唯一**管解绑的地方。
//
// 与 IsTerminalStatus 分开是因为这两个谓词回答的是不同问题：
// 取消的任务确实不该再往里注入上下文（要解绑），但它确实没做完
// （不算完成、不写 completedAt、不计入进度）。§35 之前解绑挂在
// IsTerminalStatus 下兼职，一个谓词被迫同时表达两件事。
func IsUnboundStatus(status string) bool {
	return IsTerminalStatus(status) || status == StatusCanceled
}

// TaskInfo 是一个已加载任务的不可变视图。
//
// Raw 保留 task.json 的完整原始 map：写回时必须用它，
// 否则会丢掉本实现不认识的新字段。
type TaskInfo struct {
	DirName   string
	Directory string
	Title     string
	Status    string
	Assignee  string
	Priority  string
	Children  []string
	Parent    string
	Package   string
	Raw       map[string]any
}

// Name 返回任务的 name（回退到 id，再回退到目录名）。
func (t *TaskInfo) Name() string {
	if v, ok := t.Raw["name"].(string); ok && v != "" {
		return v
	}
	if v, ok := t.Raw["id"].(string); ok && v != "" {
		return v
	}
	return t.DirName
}

// Description 返回任务描述。
func (t *TaskInfo) Description() string {
	v, _ := t.Raw["description"].(string)
	return v
}

// Branch 返回任务分支。
func (t *TaskInfo) Branch() string {
	v, _ := t.Raw["branch"].(string)
	return v
}

// CreatedAt 返回创建日期。
func (t *TaskInfo) CreatedAt() string {
	v, _ := t.Raw["createdAt"].(string)
	return v
}

// CompletedAt 返回完成日期。
func (t *TaskInfo) CompletedAt() string {
	v, _ := t.Raw["completedAt"].(string)
	return v
}

// Meta 返回任务的自定义元数据。
func (t *TaskInfo) Meta() map[string]any {
	if v, ok := t.Raw["meta"].(map[string]any); ok {
		return v
	}
	return map[string]any{}
}

// PRDPath / DesignPath / ImplementPath 返回任务产物路径。
func (t *TaskInfo) PRDPath() string       { return filepath.Join(t.Directory, FilePRD) }
func (t *TaskInfo) DesignPath() string    { return filepath.Join(t.Directory, FileDesign) }
func (t *TaskInfo) ImplementPath() string { return filepath.Join(t.Directory, FileImplement) }

// LoadTask 从任务目录加载 task.json。
//
// 目录存在但没有 task.json 时返回 (nil, nil)——「没有 task.json 的目录
// 不是一个任务」，静默跳过即可。但 task.json 存在却读不出来是另一回事：
// 那个任务会从列表和所有上下文里消失，所以这里返回错误让调用方能告警。
func LoadTask(taskDir string) (*TaskInfo, error) {
	path := filepath.Join(taskDir, FileTaskJSON)
	if _, err := os.Stat(path); err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	raw, err := ReadJSONMap(path)
	if err != nil {
		return nil, err
	}
	t := &TaskInfo{DirName: filepath.Base(taskDir), Directory: taskDir, Raw: raw}
	t.Title = firstNonEmpty(str(raw["title"]), str(raw["name"]), "unknown")
	t.Status = firstNonEmpty(str(raw["status"]), "unknown")
	t.Assignee = str(raw["assignee"])
	t.Priority = firstNonEmpty(str(raw["priority"]), "P2")
	t.Parent = str(raw["parent"])
	t.Package = str(raw["package"])
	t.Children = toStringSlice(raw["children"])
	return t, nil
}

// IterActiveTasks 遍历所有未归档任务，按目录名排序。
func IterActiveTasks(tasksDir string) ([]*TaskInfo, error) {
	entries, err := os.ReadDir(tasksDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var out []*TaskInfo
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if !e.IsDir() || e.Name() == DirArchive {
			continue
		}
		names = append(names, e.Name())
	}
	sort.Strings(names)
	for _, name := range names {
		t, err := LoadTask(filepath.Join(tasksDir, name))
		if err != nil {
			// 保持宽容：一个坏文件不该让整个列表失败
			continue
		}
		if t != nil {
			out = append(out, t)
		}
	}
	return out, nil
}

// IterArchivedTasks 遍历归档任务，按月目录分组。
func IterArchivedTasks(repoRoot string) ([]*TaskInfo, error) {
	root := ArchiveDir(repoRoot)
	months, err := os.ReadDir(root)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var out []*TaskInfo
	monthNames := make([]string, 0, len(months))
	for _, m := range months {
		if m.IsDir() {
			monthNames = append(monthNames, m.Name())
		}
	}
	sort.Strings(monthNames)
	for _, month := range monthNames {
		dir := filepath.Join(root, month)
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		names := make([]string, 0, len(entries))
		for _, e := range entries {
			if e.IsDir() {
				names = append(names, e.Name())
			}
		}
		sort.Strings(names)
		for _, name := range names {
			t, err := LoadTask(filepath.Join(dir, name))
			if err != nil || t == nil {
				continue
			}
			// 记住它来自哪个月份，供看板分组
			t.Raw["__archiveMonth"] = month
			out = append(out, t)
		}
	}
	return out, nil
}

// StatusMap 返回 {目录名: 状态} 映射。
func StatusMap(tasks []*TaskInfo) map[string]string {
	out := make(map[string]string, len(tasks))
	for _, t := range tasks {
		out[t.DirName] = t.Status
	}
	return out
}

// ChildrenProgress 生成形如 " [2/3 done]" 的子任务进度串。
//
// 不在活跃状态表里的子任务按「已完成」计——归档会把目录移走，
// 若不计为完成，父任务的进度会在子任务归档时倒退。
func ChildrenProgress(children []string, statuses map[string]string) string {
	if len(children) == 0 {
		return ""
	}
	done := 0
	for _, c := range children {
		st, ok := statuses[c]
		if !ok || IsTerminalStatus(st) {
			done++
		}
	}
	return fmt.Sprintf(" [%d/%d done]", done, len(children))
}

// FindTask 按引用在活跃任务与归档任务里查找。
func FindTask(repoRoot, ref string) (*TaskInfo, error) {
	abs, err := ResolveTaskRef(ref, repoRoot)
	if err != nil {
		return nil, err
	}
	if t, err := LoadTask(abs); err == nil && t != nil {
		return t, nil
	}
	// 允许只给目录名或 slug
	name := filepath.Base(NormalizeTaskRef(ref))
	for _, base := range []string{TasksDir(repoRoot), ArchiveDir(repoRoot)} {
		if t, err := LoadTask(filepath.Join(base, name)); err == nil && t != nil {
			return t, nil
		}
	}
	// 归档目录按月分组，再扫一层
	archived, _ := IterArchivedTasks(repoRoot)
	for _, t := range archived {
		if t.DirName == name || t.Name() == name {
			return t, nil
		}
	}
	return nil, fmt.Errorf("找不到任务: %s", ref)
}

// TaskSummaryOf 构造任务的精简视图。
func TaskSummaryOf(t *TaskInfo, statuses map[string]string, activeRef string) map[string]any {
	dir := t.Directory
	summary := map[string]any{
		"dir":       t.DirName,
		"name":      t.Name(),
		"title":     t.Title,
		"status":    t.Status,
		"priority":  t.Priority,
		"assignee":  t.Assignee,
		"children":  t.Children,
		"childDone": countDone(t.Children, statuses),
		"createdAt": t.CreatedAt(),
		"hasPrd":    fileExists(filepath.Join(dir, FilePRD)),
		"hasDesign": fileExists(filepath.Join(dir, FileDesign)),
		"hasImpl":   fileExists(filepath.Join(dir, FileImplement)),
		"path":      dir,
		"active":    t.DirName == activeRef,
		"contextCnt": countContextEntries(filepath.Join(dir, FileImplementJL)) +
			countContextEntries(filepath.Join(dir, FileCheckJL)),
	}
	if t.Package != "" {
		summary["package"] = t.Package
	}
	if t.Parent != "" {
		summary["parent"] = t.Parent
	}
	if t.CompletedAt() != "" {
		summary["completedAt"] = t.CompletedAt()
	}
	if m, ok := t.Raw["__archiveMonth"].(string); ok {
		summary["archived"] = true
		summary["archiveMonth"] = m
	}
	return summary
}

func countDone(children []string, statuses map[string]string) int {
	done := 0
	for _, c := range children {
		st, ok := statuses[c]
		if !ok || IsTerminalStatus(st) {
			done++
		}
	}
	return done
}

func countContextEntries(path string) int {
	entries, err := ReadContextFile(path)
	if err != nil {
		return 0
	}
	return len(entries)
}

// ReadContextFile 读取 implement.jsonl / check.jsonl。
//
// 兼容三种形态：
//   - 正常行 `{"file":..,"reason":..}`
//   - 上游的种子行 `{"_example": ...}` —— 标记为 Example 并跳过消费
//   - 研究代理写出的 `{"path":..,"description":..}` 变体（research.md 里的示例）
func ReadContextFile(path string) ([]ContextEntryRow, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var out []ContextEntryRow
	for line := range strings.SplitSeq(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var obj map[string]any
		if err := json.Unmarshal([]byte(line), &obj); err != nil {
			// 坏行跳过而不是让整个清单失效
			continue
		}
		if _, isExample := obj["_example"]; isExample {
			out = append(out, ContextEntryRow{Example: true})
			continue
		}
		file := firstNonEmpty(str(obj["file"]), str(obj["path"]))
		if file == "" {
			continue
		}
		reason := firstNonEmpty(str(obj["reason"]), str(obj["description"]))
		out = append(out, ContextEntryRow{File: file, Reason: reason})
	}
	return out, nil
}

// ContextEntryRow 是 jsonl 里的一行。
type ContextEntryRow struct {
	File    string `json:"file"`
	Reason  string `json:"reason"`
	Example bool   `json:"-"`
}

// RealEntries 过滤掉种子行，只留真实条目。
func RealEntries(rows []ContextEntryRow) []ContextEntryRow {
	out := make([]ContextEntryRow, 0, len(rows))
	for _, r := range rows {
		if r.Example || r.File == "" {
			continue
		}
		out = append(out, r)
	}
	return out
}

// --- 小工具 ---

func str(v any) string {
	s, _ := v.(string)
	return s
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func toStringSlice(v any) []string {
	list, ok := v.([]any)
	if !ok {
		if ss, ok := v.([]string); ok {
			return ss
		}
		return nil
	}
	out := make([]string, 0, len(list))
	for _, item := range list {
		if s, ok := item.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

func fileExists(p string) bool {
	info, err := os.Stat(p)
	return err == nil && !info.IsDir()
}
