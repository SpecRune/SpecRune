package specrune

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"specrune/internal/disk"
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

// taskStatusWhitelist 是**写入口**唯一接受的状态值（req:task-set-status-pathway#set-status-contract）。
//
// 读侧（req:injection-chain#task-state-machine-binding）仍兼容任意字符串——上游与自定义扩展写下的状态不能被本实现
// 拒之门外；白名单只收窄本工具自己要写下去的值。
//
// `canceled` 是 req:task-lifecycle#task-cancel-and-setmeta 新增——任务被放弃，与「做完」是两件事，此前只能删目录
// 或谎称 completed，两者都破坏可追溯性。
//
// `done` 已于 req:task-lifecycle#terminal-state-done-merge 从白名单**移除**：它与 `completed` 没有任何行为差异（展示层
// 折叠成同一个 case、所有谓词同分支、无任何生产代码写它），是个只有意图没有
// 实现的重复值。留着它等于词表永远不收敛——下一个照 CLI 帮助写 `done` 的人
// 还会再踩一次。读侧仍认它（见 IsTerminalStatus），所以老仓库不受影响。
var taskStatusWhitelist = []string{StatusPlanning, StatusInProgress, StatusCompleted, StatusCanceled}

// TaskStatusValues 返回白名单的稳定顺序副本。
// 报错要**一次列出全部可用值**（req:cli-contract#cli-discovery-contract：一次报错即可自我纠错），
// 复制一份是防止调用方就地改动词表。
func TaskStatusValues() []string {
	return append([]string(nil), taskStatusWhitelist...)
}

// ValidTaskStatus 判断 status 是否在写入白名单内。
func ValidTaskStatus(status string) bool {
	return slices.Contains(taskStatusWhitelist, status)
}

// IsTerminalStatus 判断「完成」：写入会写 completedAt，且被读侧当作子任务
// 已完成计数（req:task-set-status-pathway#set-status-contract、req:task-lifecycle#task-cancel-and-setmeta）。
//
// 这是「什么算完成」的唯一规则：写侧（SetTaskStatus）与读侧的子任务进度
// 计数（ChildrenProgress / countDone）共用它——各写一遍
// `== completed || == done` 的话，词表加一项必然漏改。
// cli.go 的 statusLabel 是**展示**映射（done 显示为 completed），语义不同，
// 刻意不用本谓词，别顺手收敛。
//
// ⚠ `canceled` 不在这里，且不得加进来（req:task-lifecycle#task-cancel-and-setmeta）：取消的任务没做完，
// 加进来会让父任务的 [n/m done] 把取消的子任务算作已完成。
func IsTerminalStatus(status string) bool {
	return status == StatusCompleted || status == StatusDone
}

// IsUnboundStatus 判断「写入后要解除全部会话指针」（req:task-lifecycle#task-cancel-and-setmeta、req:task-lifecycle#terminal-state-done-merge）。它是**唯一**管解绑的地方。
//
// 判据是「这个任务不会再需要上下文」，而不是「它完成了」——完成之后恰恰**还需要**
// 上下文：`[workflow-state:completed]` 块是逐轮注入里唯一提到「更新 spec」「提交」
// 的通道，它靠指针存活才能渲染。req:task-lifecycle#terminal-state-done-merge 之前这里判 `IsTerminalStatus`，于是 status 一变
// completed 指针就在同一次调用里被清掉，那个块从来没能出现过。
//
// 完成后的解绑由 `task archive` 负责（清指针 + 移目录），那是会话收尾动作。
// `canceled` 仍立即解绑：被放弃的任务不需要收尾指引，继续往里注入是噪声。
//
// 与 IsTerminalStatus 分开是因为这两个谓词回答的是不同问题：
// 取消的任务确实不该再往里注入上下文（要解绑），但它确实没做完
// （不算完成、不写 completedAt、不计入进度）。req:task-lifecycle#task-cancel-and-setmeta 之前解绑挂在
// IsTerminalStatus 下兼职，一个谓词被迫同时表达两件事。
func IsUnboundStatus(status string) bool {
	return status == StatusCanceled
}

// completionDateMissing 报告 completedAt 是否**尚未填写**（req:task-lifecycle#terminal-state-done-merge）。
//
// 首次完成日期是任务的历史事实：归档当天不是「做完的那天」，`finish` 重跑也不是。
// 三个写入方（FinishTask / ArchiveTask / SetTaskStatus）共用这一个判据，
// 各写一遍内联判断的话，改规则那天必然漏改一处——而漏改的那处不会报错，
// 只会让某个日期悄悄变掉。
//
// 空串与 nil 都算「未填写」：手工编辑过的 task.json 可能留着 ""。
func completionDateMissing(data map[string]any) bool {
	return StripBlank(str(data["completedAt"])) == ""
}

// IsActiveTask 判断「在手工作」：既没做完，也没被放弃（req:task-lifecycle#terminal-state-done-merge）。
//
// MY TASKS 注入给 agent 的就是这张清单。已完成的与已取消的都不是「现在该做什么」
// ——两者都在等归档。
//
// 它**不能**用 `!IsUnboundStatus` 表达：req:task-lifecycle#terminal-state-done-merge 把那个谓词收窄成「写后须清指针」
// 之后，它只剩 `canceled`，而「已完成」同样不该出现在清单里。req:task-lifecycle#task-cancel-and-setmeta 修过一次这个
// 既有不一致（原条件只滤 `done`，`completed` 一直混在里面），req:task-lifecycle#terminal-state-done-merge 若再让它回流，
// 就是把刚修好的 bug 原样装回去。
//
// 三个谓词各答一个问题，别混用：`IsTerminalStatus` 算不算完成、
// `IsUnboundStatus` 要不要清指针、`IsActiveTask` 是不是在手工作。
func IsActiveTask(status string) bool {
	return !IsTerminalStatus(status) && !IsUnboundStatus(status)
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
	// DependsOn 是本任务依赖的兄弟任务目录名（req:task-decomposition#task-depends-on-contract）。
	// 老仓库没有该键时为空切片——「无依赖」。
	DependsOn []string
	// DecomposeReason 是「不拆的理由」，空串表示尚未做过拆分判定（req:task-decomposition#task-decomposition-keys）。
	DecomposeReason string
	Raw             map[string]any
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
func (t *TaskInfo) PRDPath() string       { return filepath.Join(t.Directory, disk.FilePRD) }
func (t *TaskInfo) DesignPath() string    { return filepath.Join(t.Directory, disk.FileDesign) }
func (t *TaskInfo) ImplementPath() string { return filepath.Join(t.Directory, disk.FileImplement) }

// LoadTask 从任务目录加载 task.json。
//
// 目录存在但没有 task.json 时返回 (nil, nil)——「没有 task.json 的目录
// 不是一个任务」，静默跳过即可。但 task.json 存在却读不出来是另一回事：
// 那个任务会从列表和所有上下文里消失，所以这里返回错误让调用方能告警。
func LoadTask(taskDir string) (*TaskInfo, error) {
	path := filepath.Join(taskDir, disk.FileTaskJSON)
	if _, err := os.Stat(path); err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	raw, err := disk.ReadJSONMap(path)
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
	// 缺键读成空值：老仓库没有这两个字段，行为必须与改动前一致
	// （req:task-decomposition#task-decomposition-keys）。
	t.DependsOn = toStringSlice(raw["depends_on"])
	t.DecomposeReason = str(raw["decompose_reason"])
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
		if !e.IsDir() || e.Name() == disk.DirArchive {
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
	return IterArchivedTasksAt(disk.ArchiveDir(repoRoot))
}

// IterArchivedTasksAt 遍历指定 archive 根下的归档任务（旧根迁移检测用）。
func IterArchivedTasksAt(archiveRoot string) ([]*TaskInfo, error) {
	root := archiveRoot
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
	abs, err := disk.ResolveTaskRef(ref, repoRoot)
	if err != nil {
		return nil, err
	}
	if t, err := LoadTask(abs); err == nil && t != nil {
		return t, nil
	}
	// 允许只给目录名或 slug
	name := filepath.Base(disk.NormalizeTaskRef(ref))
	for _, base := range []string{disk.TasksDir(repoRoot), disk.ArchiveDir(repoRoot)} {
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
	// manifest 一趟读双用：contextCnt（生效行数：坏行没有生效不计，种子行
	// 照旧计入以保持看板口径）与 specRefs（指向规范层的条目，看板「共享规范」
	// 关联组的数据锚）。
	implRows, _ := ReadContextFile(filepath.Join(dir, disk.FileImplementJL))
	checkRows, _ := ReadContextFile(filepath.Join(dir, disk.FileCheckJL))
	implMD := ""
	if b, err := os.ReadFile(filepath.Join(dir, disk.FileImplement)); err == nil {
		implMD = string(b)
	}
	implDone, implTotal := CountChecklist(implMD)
	summary := map[string]any{
		"dir":       t.DirName,
		"name":      t.Name(),
		"title":     t.Title,
		"status":    t.Status,
		"priority":  t.Priority,
		"assignee":  t.Assignee,
		"children":  t.Children,
		"childDone": countDone(t.Children, statuses),
		"dependsOn": t.DependsOn,
		"createdAt": t.CreatedAt(),
		// implement.md 勾选进度：有子任务时消费方优先 childDone/children，
		// 这两个键是无子任务任务的进度来源（total==0 即「无进度数据」）。
		"implDone":   implDone,
		"implTotal":  implTotal,
		"hasPrd":     disk.FileExists(filepath.Join(dir, disk.FilePRD)),
		"hasDesign":  disk.FileExists(filepath.Join(dir, disk.FileDesign)),
		"hasImpl":    disk.FileExists(filepath.Join(dir, disk.FileImplement)),
		"path":       dir,
		"active":     t.DirName == activeRef,
		"contextCnt": countEffectiveRows(implRows) + countEffectiveRows(checkRows),
	}
	specSet := map[string]bool{}
	for _, r := range append(implRows, checkRows...) {
		if strings.HasPrefix(r.File, ".specrune/spec/") {
			specSet[r.File] = true
		}
	}
	if len(specSet) > 0 {
		refs := make([]string, 0, len(specSet))
		for p := range specSet {
			refs = append(refs, p)
		}
		sort.Strings(refs) // 确定性输出，parity 对照要求逐元素一致
		summary["specRefs"] = refs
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
	// WorktreePath 只在有值时进 summary（req:sessions-memory#task-worktree-path-record）：未用 worktree 的任务键集不变，
	// 看板/列表的既有输出逐字节保持。
	if wp := str(t.Raw["worktree_path"]); wp != "" {
		summary["worktreePath"] = wp
	}
	return summary
}

// CountChecklist 统计 markdown 勾选行（done, total）。``` 围栏内不算、
// 行首缩进与三种列表符（-*+）都认，不追求全文解析——续行并入上一条对
// 计数无影响。
func CountChecklist(md string) (done, total int) {
	fence := false
	for line := range strings.SplitSeq(md, "\n") {
		trimmed := strings.TrimLeft(line, " \t")
		if strings.HasPrefix(trimmed, "```") {
			fence = !fence
			continue
		}
		if fence {
			continue
		}
		rest := strings.TrimLeft(trimmed, "-*+")
		if len(rest) == len(trimmed) {
			continue // 不是列表行
		}
		rest = strings.TrimLeft(rest, " \t")
		if len(rest) < 3 || rest[0] != '[' || rest[2] != ']' {
			continue
		}
		total++
		if rest[1] == 'x' || rest[1] == 'X' {
			done++
		}
	}
	return done, total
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

// ReadContextFile 读取 implement.jsonl / check.jsonl。
//
// 兼容三种形态：
//   - 正常行 `{"file":..,"reason":..}`
//   - 上游的种子行 `{"_example": ...}` —— 标记为 Example 并跳过消费
//   - 研究代理写出的 `{"path":..,"description":..}` 变体（research.md 里的示例）
//
// 坏行（不是 JSON 对象、没有 file/path）不让整个清单失效，但也不静默丢弃：
// 以 Skipped 非空的行带出原因（req:core/disk-format#artifacts-and-manifest）。
// 空行不占位。
func ReadContextFile(path string) ([]ContextEntryRow, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var out []ContextEntryRow
	lineNo := 0
	// 剥掉开头的 BOM：PowerShell 5.1 的 `>` / `Out-File -Encoding UTF8` 会写它，
	// 不剥的话第 1 行会被当成坏行。
	for line := range strings.SplitSeq(strings.TrimPrefix(string(raw), "\ufeff"), "\n") {
		lineNo++
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		out = append(out, parseManifestRow(lineNo, line))
	}
	return out, nil
}

// ContextEntryRow 是 jsonl 里的一行：合法条目（File + Reason）、种子行（Example），
// 或没有生效的坏行（Skipped 非空）。
type ContextEntryRow struct {
	File    string `json:"file"`
	Reason  string `json:"reason"`
	Example bool   `json:"-"`

	// Kind 是条目行的 type 修饰（file / artifact，缺省 file），readManifest 消费；
	// 体检路径不关心它。
	Kind string `json:"-"`

	// Line 是该行在文件里的行号（从 1 起）：validate / doctor / list-context 的输出
	// 都要说清「第几行」，否则手改清单的人只能自己数。
	Line int `json:"-"`

	// Skipped 非空表示这一行没有生效，值是原因（不含行号，行号在 Line）。
	// 不进 JSON：add-context 只写合法行，坏行只来自手改。
	Skipped string `json:"-"`
}

// RealEntries 过滤掉种子行与坏行，只留真实条目。
func RealEntries(rows []ContextEntryRow) []ContextEntryRow {
	out := make([]ContextEntryRow, 0, len(rows))
	for _, r := range rows {
		if r.Example || r.Skipped != "" || r.File == "" {
			continue
		}
		out = append(out, r)
	}
	return out
}

// SkippedEntries 只留没有生效的坏行，保持文件里的行序。
func SkippedEntries(rows []ContextEntryRow) []ContextEntryRow {
	out := make([]ContextEntryRow, 0)
	for _, r := range rows {
		if r.Skipped == "" {
			continue
		}
		out = append(out, r)
	}
	return out
}

// countEffectiveRows 数生效的行：坏行（Skipped 非空）没有生效，不算条目；
// 种子行照旧计入——它改动前就在计数里，看板口径不变。
func countEffectiveRows(rows []ContextEntryRow) int {
	n := 0
	for _, r := range rows {
		if r.Skipped == "" {
			n++
		}
	}
	return n
}

// parseManifestRow 把 jsonl 的一行（已去空白）分类成条目行 / 种子行 / 坏行。
// ReadContextFile 与 readManifest 共用同一套判据与原因字面量：同一行在「体检」
// 与「注入」两条路径下必须给出同一种说法，否则手改清单的人会看到两套口径。
func parseManifestRow(lineNo int, line string) ContextEntryRow {
	var obj map[string]any
	if err := json.Unmarshal([]byte(line), &obj); err != nil || obj == nil {
		// null 之类非对象的合法 JSON 值同样不是清单条目，归到这一支。
		return ContextEntryRow{Line: lineNo, Skipped: skippedRowReason("不是合法的 JSON 对象", line, err)}
	}
	if _, isExample := obj["_example"]; isExample {
		return ContextEntryRow{Example: true, Line: lineNo}
	}
	// 兼容 `file` 与旧版的 `path`。
	file := firstNonEmpty(str(obj["file"]), str(obj["path"]))
	if file == "" {
		return ContextEntryRow{Line: lineNo, Skipped: skippedRowReason("没有 file/path 键", line, nil)}
	}
	return ContextEntryRow{
		File:   file,
		Reason: firstNonEmpty(str(obj["reason"]), str(obj["description"])),
		Kind:   firstNonEmpty(str(obj["type"]), "file"),
		Line:   lineNo,
	}
}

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

// skippedRawRunes 是坏行原因里保留的原文长度上限：原因要进 validate / doctor 的单行输出，
// 整行照搬会把真正有用的行号淹没在长文本里。
const skippedRawRunes = 40

// skippedRowReason 拼出坏行的原因：「<为什么没生效>：「<原文前 40 字>」」。解析错误只在
// JSON 坏时才有，附在括号里。ReadContextFile 与 readManifest 共用它，两条路径对同一行的说法一致。
func skippedRowReason(why, raw string, err error) string {
	reason := fmt.Sprintf("%s：「%s」", why, truncateRunes(raw, skippedRawRunes))
	if err != nil {
		reason += fmt.Sprintf("（%v）", err)
	}
	return reason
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

// pathExists 报告 p 是否存在（文件或目录皆可）。
func pathExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}
