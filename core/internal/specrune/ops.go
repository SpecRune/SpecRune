package specrune

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// 本文件承载「单个任务上的原子操作」

// AppendContextEntry 向某个上下文的 jsonl 清单追加一条条目。去重由调用方负责。
func AppendContextEntry(taskDir, jsonlName, file, reason string) error {
	if jsonlName != FileImplementJL && jsonlName != FileCheckJL {
		return fmt.Errorf("未知的上下文清单: %s", jsonlName)
	}
	path := filepath.Join(taskDir, jsonlName)
	file = filepath.ToSlash(strings.TrimSpace(file))
	if file == "" {
		return fmt.Errorf("清单条目的 file 不能为空")
	}
	if strings.TrimSpace(reason) == "" {
		reason = "-"
	}

	entry := map[string]string{"file": file, "reason": reason}
	line, err := json.Marshal(entry)
	if err != nil {
		return err
	}

	// 已有内容且不以换行结尾时先补一个换行，否则新条目会接在上一行尾部，
	// 合成一行后 JSON 解析失败被静默跳过。
	if raw, rerr := os.ReadFile(path); rerr == nil && len(raw) > 0 && raw[len(raw)-1] != '\n' {
		line = append([]byte{'\n'}, line...)
	}

	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	_, err = f.Write(append(line, '\n'))
	return err
}

// ContainsContextEntry 判断清单里是否已有该文件（忽略种子行）。
func ContainsContextEntry(taskDir, jsonlName, file string) (bool, int) {
	rows, err := ReadContextFile(filepath.Join(taskDir, jsonlName))
	if err != nil {
		return false, 0
	}
	real := RealEntries(rows)
	target := filepath.ToSlash(strings.TrimSpace(file))
	for _, r := range real {
		if filepath.ToSlash(r.File) == target {
			return true, len(real)
		}
	}
	return false, len(real)
}

// LinkSubtask 建立或解除父子任务关系。先改子任务再改父任务：中断只会留下
// 「子指向父、父未列出子」，重跑即可收敛；反过来留下的是孤儿子，修不回来。
func LinkSubtask(repoRoot, parentRef, childRef string, link bool) (parent string, child string, err error) {
	parentDir, err := ResolveTaskDir(parentRef, repoRoot)
	if err != nil {
		return "", "", err
	}
	childDir, err := ResolveTaskDir(childRef, repoRoot)
	if err != nil {
		return "", "", err
	}
	parentName, childName := filepath.Base(parentDir), filepath.Base(childDir)

	childJSON := filepath.Join(childDir, FileTaskJSON)
	childData, err := ReadJSONMap(childJSON)
	if err != nil {
		return "", "", err
	}
	if link {
		// 已有**不同**的父任务时拒绝而不是静默改挂：改挂要跨文件改两个 children，
		// 非原子写失败会留下指向已归档父任务的悬空引用。
		if existing := str(childData["parent"]); existing != "" && existing != parentName {
			return "", "", fmt.Errorf("拒绝挂载：子任务 %s 已属于父任务 %s，不能直接改挂到 %s。\n"+
				"  先解除旧链接：specrune task remove-subtask %s %s\n"+
				"  再挂到新父：  specrune task add-subtask %s %s",
				childName, existing, parentName, existing, childName, parentName, childName)
		}
		childData["parent"] = parentName
	} else if str(childData["parent"]) == parentName {
		childData["parent"] = nil
	}
	if err := WriteTaskJSON(childJSON, childData); err != nil {
		return "", "", err
	}

	parentJSON := filepath.Join(parentDir, FileTaskJSON)
	parentData, err := ReadJSONMap(parentJSON)
	if err != nil {
		return "", "", err
	}

	// children 可能因手工编辑而不是列表；ensureChildrenList 会就地修复。
	children := ensureChildrenList(parentData)
	next := make([]any, 0, len(children)+1)
	found := false
	for _, c := range children {
		if s, ok := c.(string); ok && s == childName {
			found = true
			if !link {
				continue
			}
		}
		next = append(next, c)
	}
	if link && !found {
		next = append(next, childName)
	}
	parentData["children"] = next
	if err := WriteTaskJSON(parentJSON, parentData); err != nil {
		return "", "", err
	}
	return parentName, childName, nil
}

// SetTaskField 设置任务的一个字符串字段。只允许白名单内的字段。
func SetTaskField(taskDir, field, value string) error {
	switch field {
	case "branch", "base_branch", "scope", "worktree_path", "commit", "pr_url", "dev_type":
	default:
		return fmt.Errorf("不允许通过该命令设置字段 %q", field)
	}
	path := filepath.Join(taskDir, FileTaskJSON)
	data, err := ReadJSONMap(path)
	if err != nil {
		return err
	}
	data[field] = strings.TrimSpace(value)
	return WriteTaskJSON(path, data)
}

// SetTaskDecomposeReason 写「不拆的理由」（req:task-decomposition#task-decomposition-keys）。
//
// 与 SetTaskField 分开而不是并进白名单：这个字段写空串等于「未判定」，而
// `task start` 的闸门正是按非空判定放行——把空值当合法输入会让闸门放行一个
// 从没做过判定的任务。
func SetTaskDecomposeReason(taskDir, reason string) error {
	reason = StripBlank(reason)
	if reason == "" {
		return errors.New("decompose_reason 不能为空：空值等于没有做过拆分判定")
	}
	path := filepath.Join(taskDir, FileTaskJSON)
	data, err := ReadJSONMap(path)
	if err != nil {
		return err
	}
	data["decompose_reason"] = reason
	return WriteTaskJSON(path, data)
}

// SetTaskMeta 设置一条自定义元数据。
func SetTaskMeta(taskDir, key, value string) error {
	if strings.TrimSpace(key) == "" {
		return fmt.Errorf("meta 需要一个键")
	}
	path := filepath.Join(taskDir, FileTaskJSON)
	data, err := ReadJSONMap(path)
	if err != nil {
		return err
	}
	meta, _ := data["meta"].(map[string]any)
	if meta == nil {
		meta = map[string]any{}
	}
	meta[key] = value
	data["meta"] = meta
	return WriteTaskJSON(path, data)
}

// SetStatusResult 是 set-status 的结构化结果（req:task-set-status-pathway#set-status-contract），人读与 --json 输出共用。
type SetStatusResult struct {
	Status          string   `json:"status"`
	CompletedAt     string   `json:"completedAt"`
	ClearedPointers int      `json:"clearedPointers"`
	Notes           string   `json:"notes"`
	Warnings        []string `json:"warnings"`
}

// SetTaskStatus 写任务状态，并按状态值联动完成日期、会话指针与备注追加
// (req:task-set-status-pathway#set-status-contract)。联动关系由状态值决定而不由调用方
// 传参，否则迟早出现「状态写了、指针没清」的半截状态。
func SetTaskStatus(repoRoot, taskDir, status, note string) (*SetStatusResult, error) {
	if !ValidTaskStatus(status) {
		return nil, fmt.Errorf("不允许的状态值 %q（可用：%s）",
			status, strings.Join(TaskStatusValues(), " / "))
	}
	var change *sessionChange
	var observed workflowTask
	original, err := taskDirectoryInfo(taskDir)
	if err != nil {
		return nil, err
	}
	if IsUnboundStatus(status) {
		ref := RelativeTaskRef(taskDir, repoRoot)
		change, err = beginSessionChange(repoRoot, ref, "", original)
		if err != nil {
			return nil, err
		}
		defer change.release()
		observed = workflowTarget(repoRoot, ref)
	} else {
		lock, err := lockTaskStatus(repoRoot, taskDir, original)
		if err != nil {
			return nil, err
		}
		defer lock.release()
	}
	path := filepath.Join(taskDir, FileTaskJSON)
	data, err := ReadJSONMap(path)
	if err != nil {
		return nil, err
	}

	res := &SetStatusResult{Status: status, Warnings: []string{}}
	data["status"] = status
	if IsTerminalStatus(status) {
		// 首次完成日期不可变（req:task-lifecycle#terminal-state-done-merge）。
		if completionDateMissing(data) {
			res.CompletedAt = Today()
			data["completedAt"] = res.CompletedAt
		} else {
			res.CompletedAt = str(data["completedAt"])
		}
	} else {
		// 置空而不是保留旧日期，否则 list 会出现「状态在跑、完成日期已填」
		// (req:task-set-status-pathway#set-status-contract)。
		data["completedAt"] = nil
	}

	if strings.TrimSpace(note) != "" {
		if existing, present := data["notes"]; !present || existing == nil {
			data["notes"] = noteLine(note)
		} else if old, ok := existing.(string); ok {
			data["notes"] = appendNote(old, noteLine(note))
		} else {
			res.Warnings = append(res.Warnings,
				fmt.Sprintf("notes 字段不是字符串，--note 未写入；请手工合并: %q", noteLine(note)))
		}
	}
	res.Notes = str(data["notes"])

	// 只有取消才需要解绑。先确认能处理会话，状态落盘后才清指针。
	if change == nil {
		if err := WriteTaskJSON(path, data); err != nil {
			return nil, err
		}
	} else {
		if err := change.writeTaskJSON(path, data); err != nil {
			return nil, err
		}
		observed.cancelVersion = workflowFileVersion(path)
		res.ClearedPointers, err = change.apply("")
		if err != nil {
			return nil, change.rollback(err)
		}
		recordWorkflowClosed(repoRoot, observed, "cancel")
	}
	return res, nil
}

// noteLine 生成一条备注行（req:task-set-status-pathway#set-status-contract 的 `- [YYYY-MM-DD] <text>` 形态）。
func noteLine(note string) string {
	return fmt.Sprintf("- [%s] %s", Today(), strings.TrimSpace(note))
}

// appendNote 把新行接到已有 notes 之后。已有内容逐字节保留，只在缺结尾换行时补分隔换行。
func appendNote(existing, line string) string {
	if existing == "" {
		return line
	}
	if !strings.HasSuffix(existing, "\n") {
		existing += "\n"
	}
	return existing + line
}

// AlternativesHeadings 是 design.md 里备选方案章节的合法标题。
//
// 只认两个别名是刻意的：放宽匹配就回到「标题各写各的」原点。
var AlternativesHeadings = []string{"备选方案", "Alternatives considered"}

// 章节编号前缀，如 `## 6. 备选方案` 的 `6. `。
var sectionNumPrefixRe = regexp.MustCompile(`^\d+(\.\d+)*[.)]?[ \t]+`)

// 尾部括号注记，如 `备选方案 (Alternatives considered)` 的 `(Alternatives considered)`。
// 注记段不含任何括号（不嵌套），左 `(` 配右 `）` 也认。
var trailingParenRe = regexp.MustCompile(`^(.*)[（(]([^()（）]*)[)）]$`)

// sectionHeading 归一化一行二级 ATX 标题，返回标题正文；非二级标题或空标题时 ok=false。
// 只认 `## ` 起（带空格），`###` 更深层不算顶层章节。
func sectionHeading(line string) (heading string, ok bool) {
	if !strings.HasPrefix(line, "## ") {
		return "", false
	}
	body := strings.TrimSpace(strings.TrimPrefix(line, "## "))
	body = strings.TrimSpace(sectionNumPrefixRe.ReplaceAllString(body, ""))
	if body == "" {
		return "", false
	}
	return body, true
}

// markdownSection 是一个二级章节：归一化后的标题正文 + 该章节的正文。
type markdownSection struct {
	Heading string
	Body    string
}

// scanMarkdownSections 扫描 markdown 里的二级章节，按出现顺序返回。
// 章节正文止于下一个同级或更高级标题，更深层的子节留在章节内。
func scanMarkdownSections(markdown string) []markdownSection {
	lines := strings.Split(markdown, "\n")
	type span struct {
		heading string
		start   int // 正文起始行
		end     int // 正文结束行（不含）
	}
	var spans []span
	for i, line := range lines {
		heading, ok := sectionHeading(line)
		if !ok {
			continue
		}
		if n := len(spans); n > 0 {
			spans[n-1].end = i
		}
		spans = append(spans, span{heading: heading, start: i + 1, end: len(lines)})
	}
	out := make([]markdownSection, 0, len(spans))
	for _, s := range spans {
		out = append(out, markdownSection{Heading: s.heading, Body: strings.Join(lines[s.start:s.end], "\n")})
	}
	return out
}

// headingMatchesAny 判断一个二级标题是否命中别名表。正文必须相等而非包含，
// 大小写不敏感（英文别名）。
func headingMatchesAny(heading string, aliases []string) bool {
	for _, alias := range aliases {
		if strings.EqualFold(heading, alias) {
			return true
		}
	}
	return false
}

// splitTrailingParen 把标题拆成基础部分与尾部括号注记；不以 `)` 结尾或找不到左括号时 ok=false。
func splitTrailingParen(heading string) (base, note string, ok bool) {
	m := trailingParenRe.FindStringSubmatch(heading)
	if m == nil {
		return "", "", false
	}
	return strings.TrimSpace(m[1]), strings.TrimSpace(m[2]), true
}

// headingIsAlternatives 判断一个二级标题是否命中备选章节别名。
//
// 除完全相等外，再认「基础部分命中别名且尾部括号注记命中另一个别名」的双语双锚
// 形态（`## 备选方案 (Alternatives considered)`）。这不是包含匹配：两个合法锚点
// 必须同时出现，`## 备选方案与风险` 仍然判红。
func headingIsAlternatives(heading string) bool {
	if headingMatchesAny(heading, AlternativesHeadings) {
		return true
	}
	base, note, ok := splitTrailingParen(heading)
	if !ok {
		return false
	}
	return headingMatchesAny(base, AlternativesHeadings) &&
		headingMatchesAny(note, AlternativesHeadings) &&
		!strings.EqualFold(base, note)
}

func hasAlternativesSection(markdown string) bool {
	for _, sec := range scanMarkdownSections(markdown) {
		if headingIsAlternatives(sec.Heading) {
			return true
		}
	}
	return false
}

// designMissingAlternatives 判断任务目录的 design.md 是否缺备选章节。
// 只在 design.md 存在时返回 true（PRD-only 任务合法），archive/ 下由 IsWithinTasksDir 豁免。
func designMissingAlternatives(taskDir, repoRoot string) (bool, error) {
	if !IsWithinTasksDir(taskDir, repoRoot) {
		return false, nil
	}
	path := filepath.Join(taskDir, FileDesign)
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return false, nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return false, err
	}
	return !hasAlternativesSection(string(raw)), nil
}

// designAlternativesProblem 是「有 design.md 却缺备选章节」的问题文案，ValidateProject 与 StartTask 共用。
func designAlternativesProblem() string {
	return "design.md 缺少备选方案章节（## 备选方案 / ## Alternatives considered）——只写结论等于把决策成本推给下一个会读"
}

// designAlternativesGuidance 是 task start 拒绝时补的修复指引，与既有清单闸门同形：
// 首行说问题，其余每行 `\n  ` 缩进，末段给校验命令。
//
// 指引里的标题行只能写裸标题，说明行不得带可抄的括号注记：闸门只认别名或双语双锚，
// 括号形态的标题会被判红，而写成括号又会被 agent 抄进正文变成空句。
func designAlternativesGuidance(ref string) string {
	return "\n" +
		"  有 design.md 说明这个任务有真实技术决策；只写结论，下一个会读的人\n" +
		"  只能看到做了什么，看不到为什么不是别的做法。\n" +
		"  修复:  在 " + ref + "/" + FileDesign + " 加一节，标题逐字写 ## 备选方案\n" +
		"        这一节的正文写清否决了什么、为什么否决；标题不加括号注记\n" +
		"  校验:  specrune task validate " + ref
}

// ValidateProject 收集一个仓库的结构性问题。
//
// 返回空切片表示通过。检查项刻意是「会导致静默失效」的那些：
// 缺 title/description 会让任务记录不完整，空清单会让子代理在零上下文下运行，
// workflow.md 坏掉会让逐轮面包屑静默消失，清单里的坏行与悬空引用会让子代理
// 拿到比清单更薄的上下文（req:task-validate-contract#task-validate-contract）。
func ValidateProject(repoRoot, taskRef, contextKey string) []string {
	var problems []string

	if w, err := LoadWorkflow(repoRoot); err != nil {
		problems = append(problems, fmt.Sprintf("workflow.md 无法读取: %v", err))
	} else if issues := ValidateWorkflow(w); len(issues) > 0 {
		problems = append(problems, issues...)
	}

	ref := strings.TrimSpace(taskRef)
	if ref == "" {
		ref = ResolveActiveTask(repoRoot, contextKey).TaskRef
	}
	if ref == "" {
		return problems
	}

	taskDir, err := ResolveTaskRef(ref, repoRoot)
	if err != nil {
		problems = append(problems, fmt.Sprintf("任务引用无法解析: %v", err))
		return problems
	}

	// 裸 slug 只是 `.specrune/tasks/<name>` 的字面拼接，不走 ResolveTaskDir /
	// FindTaskByName 的后缀匹配——传一个拼错的名字会拿到一个不存在的路径，
	// 而下面 LoadTask 对「目录不在」返回 (nil, nil) 被当成「没问题」。
	// 两个静默叠在一起就是「校验一个不存在的任务恒绿」：新门把用户导向
	// `task validate`，留着这个洞等于指给用户一条死路。
	//
	// 不合并两套解析：ResolveTaskRef 的字面拼接是 task.json 读取路径的
	// 既有契约，改它会波及所有按裸名读 task.json 的调用点。
	if info, serr := os.Stat(taskDir); serr != nil || !info.IsDir() {
		problems = append(problems, fmt.Sprintf("找不到任务: %s\n"+
			"  提示：用任务名（如 'my-task'）或完整路径（如 '%s/%s/01-31-my-task'）", ref, DirWorkflow, DirTasks))
		return problems
	}
	if invalidArchiveRef(repoRoot, ref, taskDir) {
		return append(problems, fmt.Sprintf("归档引用含链接或指向其他目录，无法核实依赖: %s", ref))
	}

	for _, name := range []string{FileImplementJL, FileCheckJL} {
		path := filepath.Join(taskDir, name)
		info, serr := os.Stat(path)
		if serr != nil || info.IsDir() {
			continue
		}
		rows, rerr := ReadContextFile(path)
		if rerr != nil {
			problems = append(problems, fmt.Sprintf("%s 读取失败: %v", name, rerr))
			continue
		}
		if len(RealEntries(rows)) == 0 {
			problems = append(problems, fmt.Sprintf("%s 没有未整理的条目（子代理会拿到零规范上下文）", name))
		}
		// 坏行在读取时被跳过；悬空引用在 compile 时被丢弃（有告警，但只出现在子代理
		// 那一侧的输出里）。两者都让子代理拿到的上下文比清单薄，validate 得在派发前说出来。
		// 存在性与 doctor 同一判据（repoFileExists），不读内容。
		if skipped := SkippedEntries(rows); len(skipped) > 0 {
			parts := make([]string, 0, len(skipped))
			for _, r := range skipped {
				parts = append(parts, fmt.Sprintf("第 %d 行：%s", r.Line, r.Skipped))
			}
			problems = append(problems, fmt.Sprintf("%s 有 %d 行被跳过（格式坏了，没有生效）：%s",
				name, len(skipped), strings.Join(parts, "；")))
		}
		for _, r := range RealEntries(rows) {
			if !repoFileExists(repoRoot, r.File) {
				problems = append(problems, fmt.Sprintf("%s 引用了不存在的文件：%s（第 %d 行）", name, r.File, r.Line))
			}
		}
	}

	// 有 design.md 却没有备选章节：只写结论等于把决策成本推给下一个会读的人。
	// archive/ 下的 design.md 豁免（IsWithinTasksDir 内建），没有 design.md 的
	// PRD-only 轻量任务同样不报。
	missing, aerr := designMissingAlternatives(taskDir, repoRoot)
	switch {
	case aerr != nil:
		problems = append(problems, fmt.Sprintf("design.md 读取失败: %v", aerr))
	case missing:
		problems = append(problems, designAlternativesProblem())
	}

	t, lerr := LoadTask(taskDir)
	if lerr != nil {
		problems = append(problems, fmt.Sprintf("task.json 读取失败: %v", lerr))
	} else if t != nil {
		if strings.TrimSpace(StripBlank(t.Title)) == "" || t.Title == "unknown" {
			problems = append(problems, "缺少 title（任务记录不完整）")
		}
		if StripBlank(t.Description()) == "" {
			problems = append(problems, "缺少 description（任务记录不完整）")
		}
		if t.Status == StatusInProgress {
			empty := true
			for _, name := range []string{FileImplementJL, FileCheckJL} {
				if n, exists := CuratedEntryCount(filepath.Join(taskDir, name)); !exists || n > 0 {
					empty = false
					break
				}
			}
			if empty {
				problems = append(problems, "任务处于 in_progress 但两个清单都是空的")
			}
		}
		problems = append(problems, dependencyProblems(repoRoot, t)...)
	}
	return problems
}

// 只认 archive/<月>/<任务> 这一级。仅比较归档根解析后的路径，会把
// archive 反指的活跃树也当作历史记录。大小写别名还须核对文件系统身份。
func archivedTaskDir(root, dir string) bool {
	archive := filepath.Dir(filepath.Dir(dir))
	return strings.EqualFold(filepath.Base(archive), DirArchive) && sameDirectory(archive, ArchiveDir(root))
}

func sameDirectory(a, b string) bool {
	left, err := os.Stat(a)
	if err != nil {
		return false
	}
	right, err := os.Stat(b)
	return err == nil && os.SameFile(left, right)
}

// 链接后接 .. 时，词法清理与 ResolveTaskRef 可能落在不同目录。
// 任一侧涉及归档，都要核对实际身份，再逐层检查原引用中的链接。
func invalidArchiveRef(root, ref, resolved string) bool {
	dir := filepath.Clean(taskRefCandidate(NormalizeTaskRef(ref), root))
	if !archivedTaskDir(root, dir) && !archivedTaskDir(root, resolved) {
		return false
	}
	if !sameDirectory(dir, resolved) {
		return true
	}
	month := filepath.Dir(dir)
	for _, path := range []string{dir, month, filepath.Dir(month)} {
		if info, err := os.Lstat(path); err != nil || !info.IsDir() {
			return true
		}
	}
	return false
}

// dependencyProblems 是依赖表的三条条款（req:task-decomposition#task-depends-on-contract）：
//
//  1. 依赖不在活跃树且无法核实已完成的同父归档 → problem
//  2. 依赖指向的不是同一父下的兄弟     → problem
//  3. 依赖成环（DFS）                  → problem，带环路径
//
// 归档只用来证明前项已完成，不加入活跃树的环检测。
func dependencyProblems(repoRoot string, t *TaskInfo) []string {
	archivedChild := archivedTaskDir(repoRoot, t.Directory)
	if len(t.DependsOn) == 0 {
		// 宽松读取可能丢弃无效成员，或让后一个空数组覆盖同名字段。
		if _, present := t.Raw["depends_on"]; archivedChild && present {
			if _, err := readDependencyRecord(t.Directory, true); err != nil {
				return []string{fmt.Sprintf("归档任务的依赖记录无效: %s（%v）", t.DirName, err)}
			}
		}
		return nil
	}
	active, _ := IterActiveTasks(TasksDir(repoRoot))
	byName := make(map[string]*TaskInfo, len(active))
	for _, a := range active {
		byName[a.DirName] = a
	}

	var problems []string
	lookup := dependencyLookup{root: repoRoot, validatingArchive: archivedChild}
	activeParent := byName[t.Parent]
	parent := activeParent
	if archivedChild {
		// 待验项本身也必须是唯一的归档记录，才能借父清单证明兄弟关系。
		child := lookup.validationRecord(t.DirName, false)
		parent = nil
		if child != nil && sameDirectory(child.Directory, t.Directory) && t.Parent != t.DirName {
			parent = lookup.validationRecord(t.Parent, activeParent != nil)
		}
	}
	listed := parent != nil && slices.Contains(parent.Children, t.DirName)
	for _, dep := range t.DependsOn {
		if strings.TrimSpace(dep) == "" {
			if archivedChild {
				problems = append(problems, fmt.Sprintf("归档任务 %s 的依赖表含空白目录名", t.DirName))
			}
			continue
		}
		target, ok := byName[dep]
		if !ok || archivedChild {
			if listed && dep != t.DirName && dep != t.Parent && slices.Contains(parent.Children, dep) {
				prior := lookup.validationRecord(dep, ok && activeParent != nil)
				if prior != nil && prior.Parent == t.Parent && IsTerminalStatus(prior.Status) {
					continue
				}
			}
			if archivedChild {
				problems = append(problems, fmt.Sprintf("无法核实同父且已完成的依赖: %s -> %s", t.DirName, dep))
			} else {
				problems = append(problems, fmt.Sprintf(
					"依赖指向不存在的任务: %s -> %s（活跃树里找不到该目录，也无法核实已完成的同父归档）", t.DirName, dep))
			}
			continue
		}
		if target.Parent != t.Parent {
			got := target.Parent
			if got == "" {
				got = "（无父任务）"
			}
			problems = append(problems, fmt.Sprintf(
				"依赖不是同一父下的兄弟: %s -> %s（%s 的父任务是 %s）",
				t.DirName, dep, dep, got))
		}
	}

	// 环用**全树**邻接表算，而不是只看当前任务：环可能由三个任务串成，
	// 从其中任一节点起都该报同一条路径。
	adj := dependencyGraph(byName)
	if cycle := FindDependencyCycle(adj); cycle != nil {
		problems = append(problems, fmt.Sprintf(
			"依赖成环: %s", strings.Join(cycle, " -> ")))
	}
	return problems
}

// 后继可以先于父任务和已完成的前项归档。核实后继时已建立归档索引，
// 只有其中没有同名目录，才能采信仍在活跃树的父任务或前项。
func (l *dependencyLookup) validationRecord(name string, allowActive bool) *TaskInfo {
	record, archived, err := l.read(name)
	if err != nil {
		return nil
	}
	if _, conflict := l.archives[name]; !archived && (!allowActive || conflict) {
		return nil
	}
	return record
}

// dependencyGraph 构造活跃任务的依赖邻接表，只保留**同父且存在**的边。
//
// 悬空边与跨父边各有自己的条款，混进图里只会让环路径出现不存在的节点。
func dependencyGraph(tasks map[string]*TaskInfo) map[string][]string {
	adj := make(map[string][]string, len(tasks))
	for name, t := range tasks {
		deps := make([]string, 0, len(t.DependsOn))
		for _, dep := range t.DependsOn {
			dep = strings.TrimSpace(dep)
			target, ok := tasks[dep]
			if !ok || dep == name || target.Parent != t.Parent {
				continue
			}
			deps = append(deps, dep)
		}
		adj[name] = deps
	}
	return adj
}

// 会话记录的读写集中在 session.go（写）与 timeline.go（读）。
//
// 这里曾经住着一个 `AppendJournal`：它自己判断「活跃文件是否已达行数上限」，
// 达了就轮转。journal 写入随 req:sessions-memory#session-record-authoritative 的逐会话记录改造整体退役——不再追加、不再
// 轮转；旧 journal 由 import 一次性迁移为记录（req:sessions-memory#journal-to-session-conversion），运行期读路径不再读它。
