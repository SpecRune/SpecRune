package trellis

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// 本文件承载「单个任务上的原子操作」。
//
// 它们被两个调用方共用：守护进程的方法处理器，以及守护进程不可用时的
// CLI 直调兜底。**两条路径必须调用同一份实现**——如果降级路径是另写一遍
// 逻辑，就会出现「守护进程在跑时是对的、退出后是错的」这类最难发现的
// 行为差异，而它只在特定时刻出现，几乎不可能靠测试覆盖到。

// AppendContextEntry 向某个上下文的 jsonl 清单追加一条条目。
//
// 去重由调用方负责（它在拿到 rows 时顺手就能判断），这里只做追加，
// 因为「重复条目该不该报错」是策略，而策略属于上层。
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

	// 已有内容且不以换行结尾时要先补一个换行。否则新条目会接在上一行
	// 尾部，把两行合成一行——那一行随后会被 JSON 解析失败静默跳过，
	// 而用户看到的是「我明明加进去了却没生效」。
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

// LinkSubtask 建立或解除父子任务关系。
//
// 写入顺序：先改子任务、再改父任务。中断时留下的是「子指向父，而父还没
// 列出子」，这种状态重跑同一条命令就能收敛；反过来的孤儿列表无法自动修好。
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
		// 已有**不同**的父任务时拒绝，而不是静默改挂。改挂要同时写两个父任务
		// 的 children（清旧、加新），是一次跨文件的非原子写：任一步失败都会留下
		// 一条指向已归档父任务的悬空引用，而那种引用没有命令能自动修好。
		// 拒绝 + 明确的两步指引把「换父」收敛成单一写路径。
		if existing := str(childData["parent"]); existing != "" && existing != parentName {
			return "", "", fmt.Errorf("拒绝挂载：子任务 %s 已属于父任务 %s，不能直接改挂到 %s。\n"+
				"  先解除旧链接：specrune task remove-subtask %s %s\n"+
				"  再挂到新父：  specrune task add-subtask %s %s",
				childName, existing, parentName, existing, childName, parentName, childName)
		}
		// 同父重复挂载（existing == parentName）保持幂等成功。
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

// SetTaskField 设置任务的一个字符串字段。
//
// 只允许显式列出的字段：一个「能写任意字段」的接口会让任务格式
// 从「有契约的数据结构」退化成「一个可以塞任何东西的袋子」。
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

// SetTaskStatus 写任务状态，并按状态值联动完成日期、会话指针与备注追加。
//
// 与 SetTaskField 的差别是这三件事都由**状态值本身**决定，而不是让调用方
// 逐个传参：终态即解绑、completedAt 跟随状态、备注只追加不覆盖（req:task-set-status-pathway#set-status-contract）。
// 让调用方自己组合这三步，迟早会出现「状态写了、指针没清」的半截状态——
// 那种状态不会报错，只会让某个会话一直往一个已完成的任务上注入上下文。
//
// taskDir 由调用方经 ResolveTaskDir 解析（与 set-* 族同一收敛点）；
// repoRoot 只用于清指针——会话文件在仓库内。
func SetTaskStatus(repoRoot, taskDir, status, note string) (*SetStatusResult, error) {
	if !ValidTaskStatus(status) {
		// 白名单的权威列表在 taskStatusWhitelist；CLI 层把这条错误转成
		// UsageError（退出码 2），这里兜底拦截绕过 CLI 的调用方。
		return nil, fmt.Errorf("不允许的状态值 %q（可用：%s）",
			status, strings.Join(TaskStatusValues(), " / "))
	}
	path := filepath.Join(taskDir, FileTaskJSON)
	data, err := ReadJSONMap(path)
	if err != nil {
		return nil, err
	}

	res := &SetStatusResult{Status: status, Warnings: []string{}}
	data["status"] = status
	if IsTerminalStatus(status) {
		// 首次完成日期不可变（req:task-lifecycle#terminal-state-done-merge）：已有 completedAt 时不覆盖。它表达的是
		// 「做完的那天」，不是「今天你又敲了一遍这个命令」。
		if completionDateMissing(data) {
			res.CompletedAt = Today()
			data["completedAt"] = res.CompletedAt
		} else {
			res.CompletedAt = str(data["completedAt"])
		}
	} else {
		// 置空而不是留着旧日期：终态 → 进行中的回退要能逆干净，
		// 否则 list 里会出现「状态在跑、完成日期已填」的自相矛盾（req:task-set-status-pathway#set-status-contract）。
		data["completedAt"] = nil
	}

	if strings.TrimSpace(note) != "" {
		if existing, present := data["notes"]; !present || existing == nil {
			data["notes"] = noteLine(note)
		} else if old, ok := existing.(string); ok {
			data["notes"] = appendNote(old, noteLine(note))
		} else {
			// notes 不是字符串（手工改成数组之类）：绝不覆盖，但也别假装写成功了。
			res.Warnings = append(res.Warnings,
				fmt.Sprintf("notes 字段不是字符串，--note 未写入；请手工合并: %q", noteLine(note)))
		}
	}
	res.Notes = str(data["notes"])

	if err := WriteTaskJSON(path, data); err != nil {
		return nil, err
	}

	// 写盘成功**之后**才清指针：反过来（先清后写）一旦写失败，会话已经
	// 丢了绑定而状态没变，那是没有任何命令能自动收敛的半截状态。
	// 清指针与 archive 同一行为，绝不在此处另写一份遍历逻辑。
	//
	// 解绑条件是 IsUnboundStatus 而非 IsTerminalStatus（req:task-lifecycle#task-cancel-and-setmeta）：取消的任务
	// 没做完，但同样不该再往里注入上下文——留着指针就是那种半截状态。
	if IsUnboundStatus(status) {
		res.ClearedPointers = ClearTaskFromSessions(repoRoot, CanonicalTaskRefOrRaw(taskDir, repoRoot))
	}
	return res, nil
}

// noteLine 生成一条备注行（req:task-set-status-pathway#set-status-contract 的 `- [YYYY-MM-DD] <text>` 形态）。
func noteLine(note string) string {
	return fmt.Sprintf("- [%s] %s", Today(), strings.TrimSpace(note))
}

// appendNote 把新行接到已有 notes 之后：已有内容**逐字节保留**，
// 只在缺结尾换行时补一个分隔换行。用 TrimRight 去尾再拼会改写历史内容，
// 与「绝不覆盖」相悖——手写的老条目、缺换行的旧文件都要原样留着。
func appendNote(existing, line string) string {
	if existing == "" {
		return line
	}
	if !strings.HasSuffix(existing, "\n") {
		existing += "\n"
	}
	return existing + line
}

// =============================================================================
// design.md 的备选章节：别名、判据与问题文案
// =============================================================================

// AlternativesHeadings 是 design.md 里「备选方案」章节的合法标题。
//
// 只认两个别名是刻意的：本仓 12 篇 design.md 里 8 篇有取舍内容，标题却各写各的
// （「权衡记录」「取舍」「权威约束 / 取舍」「关键决策与权衡」「权衡与回滚」…）。
// 立两个共同锚点而不是放宽匹配——再多认一种写法就回到「标题各写各的」原点，
// 而一个认不出的门会让人立刻学会绕过它。
var AlternativesHeadings = []string{"备选方案", "Alternatives considered"}

// 章节编号前缀，如 `## 6. 备选方案` 的 `6. `。
//
// 本仓 design.md 一律带章节编号，硬要求裸标题会把自家写法判红——
// 那是会让人立刻学会绕过的误报，而一个能被绕过的门等于没有门。
var sectionNumPrefixRe = regexp.MustCompile(`^\d+(\.\d+)*[.)]?[ \t]+`)

// 尾部括号注记，如 `备选方案 (Alternatives considered)` 的 `(Alternatives considered)`。
//
// 贪婪前缀 `(.*)` 让左括号取**最靠右**的那个（从右往左找最近的左括号），注记段
// `[^()（）]*` 不含任何括号（不做嵌套）——于是 `备选方案 (X) (Alternatives considered)`
// 拆成基础 `备选方案 (X)` 与注记 `Alternatives considered`，基础不是别名，照样判红。
// 左 `(` 配右 `）` 也认：括号配对不严格，多认的只是手抄混用，没有歧义，
// 换更严的配对检查不值一行代码。
var trailingParenRe = regexp.MustCompile(`^(.*)[（(]([^()（）]*)[)）]$`)

// sectionHeading 归一化一行二级 ATX 标题：剥掉 `## ` 与开头的章节编号，
// 返回标题正文。不是二级标题或标题为空时 ok=false。
//
// 只认 `## ` 起（带空格）：`### 更深层` 不算顶层章节，把它算进来会把子节
// 误判成顶层——那正是本判据要避免的「两份实现都不明显错」的漂移。
// 不做代码围栏状态机（speccheck.go 里有一份，那是别的关注点）：围栏内的标题
// 只会让门**放过**一节，不会拦下一次合法启动，方向上安全。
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
//
// 章节正文止于**下一个同级或更高级**的标题；更深层（`###` 及以下）留在章节内——
// 它们是该章节的子节，剥掉会让抽取器静默丢掉一半内容。
//
// 这是章节识别的唯一实现：hasAlternativesSection 走它，因此判据只有一份。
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

// headingMatchesAny 判断一个二级标题是否命中别名表中的某一项。
//
// 正文必须**相等**而非包含：`## 备选方案与风险` 不认——放回包含匹配就等于
// 回到「启发式会腐烂」的模糊匹配。大小写不敏感（英文别名）。
//
// 备选章节的匹配规则只有这一份。
//
// jscompat 留痕（quality-guidelines.md 的自查命令会命中这一处）：
// 这里用 `strings.EqualFold` 是安全的，值域是进程内的 markdown 标题文本与两张
// 常量别名表，**不读也不写任何磁盘格式**——jscompat 铁律约束的是「要与上游
// 互相认得对方写下的磁盘格式」的那些比较，标题匹配不在其列。规则若扩到规范文件
// 路径或 frontmatter 键的比较，这一行必须换成 jscompat。
func headingMatchesAny(heading string, aliases []string) bool {
	for _, alias := range aliases {
		if strings.EqualFold(heading, alias) {
			return true
		}
	}
	return false
}

// splitTrailingParen 把一个标题拆成「基础部分」与「尾部括号注记」两段。
//
// `备选方案 (Alternatives considered)` → (`备选方案`, `Alternatives considered`)。
// 标题不以 `)`/`）` 结尾或找不到左括号时 ok=false。注记段内不再含括号（不做嵌套），
// 因此基础部分可以留着括号。两侧空白 TrimSpace 掉。
func splitTrailingParen(heading string) (base, note string, ok bool) {
	m := trailingParenRe.FindStringSubmatch(heading)
	if m == nil {
		return "", "", false
	}
	return strings.TrimSpace(m[1]), strings.TrimSpace(m[2]), true
}

// headingIsAlternatives 判断一个二级标题是否命中备选章节别名。
//
// 除完全相等外，再认一种形态：**基础部分命中别名 ∧ 尾部括号注记命中另一个别名**
// （双语双锚，`## 备选方案 (Alternatives considered)`）。
//
// 为什么这不是「包含匹配」：包含匹配让「标题里出现过关键词」就过，
// `## 备选方案与风险`、`## 关于备选方案的说明` 都会被放过——那正是 2026-10-05
// 刻意堵掉的模糊匹配。这条分支要求**两个合法锚点同时出现**，而前者连括号都没有，
// 走不到这里。放宽也只到「注记本身是另一个别名」为止：`## 备选方案（补充）` 判红。
//
// 「另一个」是字面要求：同一锚点重复（`## 备选方案 (备选方案)`）不算双锚，
// 它既不是任何人的写法，也不是翻译——不加这一行，注释与代码就说两套话。
//
// jscompat 留痕：这条分支不引入新的比较原语——仍走 headingMatchesAny 的 EqualFold，
// 值域同样是进程内的 markdown 标题文本与常量别名表，不读也不写磁盘格式，
// 与上面那条留痕同一结论。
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

// hasAlternativesSection 判断 design.md 正文里有没有备选章节。
func hasAlternativesSection(markdown string) bool {
	for _, sec := range scanMarkdownSections(markdown) {
		if headingIsAlternatives(sec.Heading) {
			return true
		}
	}
	return false
}

// designMissingAlternatives 判断一个任务目录的 design.md 是否缺备选章节。
//
// 只在 design.md **存在**时返回 true：PRD-only 的轻量任务完全合法，
// 不该被这道门拦下。archive/ 下豁免——为一个一个月前的决策补写
// 「当时否掉了什么」是编造，豁免由 IsWithinTasksDir 零代码内建。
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

// designAlternativesProblem 是「有 design.md 却缺备选章节」的问题文案。
//
// ValidateProject 与 StartTask 共用同一句：两处措辞漂移会让用户以为是两个
// 不同的问题，而它们判的是同一件事。不带任务引用——调用方已经在校验或启动
// 那个任务，把它写进文案里只会挤掉首行。
func designAlternativesProblem() string {
	return "design.md 缺少备选方案章节（## 备选方案 / ## Alternatives considered）——只写结论等于把决策成本推给下一个会读"
}

// designAlternativesGuidance 是 task start 拒绝时补的三行修复指引。
//
// 与既有清单闸门同形：首行说问题，其余每行 `\n  ` 缩进，末段给校验命令。
//
// **「写什么」不许进标题，也不许以括号注记的形态留在说明行。** 指引一度给出
// `## 备选方案（否决了哪些做法 + 为什么）`，而闸门对尾部括号的唯一放宽是「注记本身
// 也是另一个别名」（双语双锚）——这个注记不是别名，照抄指引写出来的标题会被同一道
// 闸门判红：agent 改写成裸标题通过，下一个人又从指引抄回括号形态，于是标题在两种
// 写法之间来回翻。
//
// 4eec1f2 把括号挪进说明行（`（正文写清：否决了哪些做法、为什么否决）`），往复只是
// 换了个位置：括号被当成可抄的内容抄进备选段正文，成了空句——归档里多篇 design.md
// 的正文行就是这么来的，2026-10-14 第三次撞见。所以标题行**只有标题**（「标题逐字写
// X」），说明行必须是**不构成标题成分**的陈述句（「标题不加括号注记」）：两处都不再
// 提供可抄的括号。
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
// workflow.md 坏掉会让逐轮面包屑静默消失。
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
	}
	return problems
}

// =============================================================================
// 会话记录
// =============================================================================

// 会话记录的读写集中在 session.go（写）与 timeline.go（读）。
//
// 这里曾经住着一个 `AppendJournal`：它自己判断「活跃文件是否已达行数上限」，
// 达了就轮转。journal 写入随 req:sessions-memory#session-record-authoritative 的逐会话记录改造整体退役——不再追加、不再
// 轮转；旧 journal 由 import 一次性迁移为记录（req:sessions-memory#journal-to-session-conversion），运行期读路径不再读它。
