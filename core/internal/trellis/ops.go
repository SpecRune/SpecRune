package trellis

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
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

// SetStatusResult 是 set-status 的结构化结果（§15.2），人读与 --json 输出共用。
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
// 逐个传参：终态即解绑、completedAt 跟随状态、备注只追加不覆盖（§15.2）。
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
		// 首次完成日期不可变（§36）：已有 completedAt 时不覆盖。它表达的是
		// 「做完的那天」，不是「今天你又敲了一遍这个命令」。
		if completionDateMissing(data) {
			res.CompletedAt = Today()
			data["completedAt"] = res.CompletedAt
		} else {
			res.CompletedAt = str(data["completedAt"])
		}
	} else {
		// 置空而不是留着旧日期：终态 → 进行中的回退要能逆干净，
		// 否则 list 里会出现「状态在跑、完成日期已填」的自相矛盾（§15.2）。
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
	// 解绑条件是 IsUnboundStatus 而非 IsTerminalStatus（§35）：取消的任务
	// 没做完，但同样不该再往里注入上下文——留着指针就是那种半截状态。
	if IsUnboundStatus(status) {
		res.ClearedPointers = ClearTaskFromSessions(repoRoot, CanonicalTaskRefOrRaw(taskDir, repoRoot))
	}
	return res, nil
}

// noteLine 生成一条备注行（§15.2 的 `- [YYYY-MM-DD] <text>` 形态）。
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

// ValidateProject 收集一个仓库的结构性问题。
//
// 返回空切片表示通过。检查项刻意是「会导致静默失效」的那些：
// 缺 title/description 会在归档时才被拒，空清单会让子代理在零上下文下运行，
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

	t, lerr := LoadTask(taskDir)
	if lerr != nil {
		problems = append(problems, fmt.Sprintf("task.json 读取失败: %v", lerr))
	} else if t != nil {
		if strings.TrimSpace(StripBlank(t.Title)) == "" || t.Title == "unknown" {
			problems = append(problems, "缺少 title（归档时会被拒绝）")
		}
		if StripBlank(t.Description()) == "" {
			problems = append(problems, "缺少 description（归档时会被拒绝）")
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
// 记录模式（journal）
// =============================================================================

// journal 的读写集中在 session.go。
//
// 这里曾经住着一个 `AppendJournal`：它自己判断「活跃文件是否已达行数上限」，
// 达了就轮转。那个判断与上游的规则**不一样**——上游是在「追加这一条之后
// 会不会超过上限」时才轮转（`current_lines + content_lines > max_lines`）。
// 于是同一个仓库里，用旧入口记一笔会在第 2000 行处切开，用新入口记一笔会
// 在 2001 行处切开，而两份实现都没有明显错误。
//
// 那种「两个都对、但不一样」的实现是这一层最贵的一类缺陷：它不会报错，
// 只会在某一天让两份 journal 的编号对不上。所以它被删掉了，而不是留着
// 「以防有人还要用」——要写 journal 就走 AddSession。
