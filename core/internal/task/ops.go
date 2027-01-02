package task

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"specrune/internal/disk"
)

// 本文件承载「单个任务上的原子操作」

// AppendContextEntry 向某个上下文的 jsonl 清单追加一条条目。去重由调用方负责。
func AppendContextEntry(taskDir, jsonlName, file, reason string) error {
	if jsonlName != disk.FileImplementJL && jsonlName != disk.FileCheckJL {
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

	childJSON := filepath.Join(childDir, disk.FileTaskJSON)
	childData, err := disk.ReadJSONMap(childJSON)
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
	if err := disk.WriteTaskJSON(childJSON, childData); err != nil {
		return "", "", err
	}

	parentJSON := filepath.Join(parentDir, disk.FileTaskJSON)
	parentData, err := disk.ReadJSONMap(parentJSON)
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
	if err := disk.WriteTaskJSON(parentJSON, parentData); err != nil {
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
	path := filepath.Join(taskDir, disk.FileTaskJSON)
	data, err := disk.ReadJSONMap(path)
	if err != nil {
		return err
	}
	data[field] = strings.TrimSpace(value)
	return disk.WriteTaskJSON(path, data)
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
	path := filepath.Join(taskDir, disk.FileTaskJSON)
	data, err := disk.ReadJSONMap(path)
	if err != nil {
		return err
	}
	data["decompose_reason"] = reason
	return disk.WriteTaskJSON(path, data)
}

// SetTaskMeta 设置一条自定义元数据。
func SetTaskMeta(taskDir, key, value string) error {
	if strings.TrimSpace(key) == "" {
		return fmt.Errorf("meta 需要一个键")
	}
	path := filepath.Join(taskDir, disk.FileTaskJSON)
	data, err := disk.ReadJSONMap(path)
	if err != nil {
		return err
	}
	meta, _ := data["meta"].(map[string]any)
	if meta == nil {
		meta = map[string]any{}
	}
	meta[key] = value
	data["meta"] = meta
	return disk.WriteTaskJSON(path, data)
}

// SetStatusResult 是 set-status 的结构化结果（req:task-set-status-pathway#set-status-contract），人读与 --json 输出共用。
type SetStatusResult struct {
	Status          string   `json:"status"`
	CompletedAt     string   `json:"completedAt"`
	ClearedPointers int      `json:"clearedPointers"`
	Notes           string   `json:"notes"`
	Warnings        []string `json:"warnings"`
}

// SetTaskStatus 写任务状态，并按状态值联动完成日期与备注追加
// (req:task-set-status-pathway#set-status-contract)。联动关系由状态值决定而不由调用方
// 传参，否则迟早出现「状态写了、指针没清」的半截状态。
//
// 写盘成功之后的会话指针清理与工作流账本收口由 specrune 侧的同名包装负责。
func SetTaskStatus(taskDir, status, note string) (*SetStatusResult, error) {
	if !ValidTaskStatus(status) {
		return nil, fmt.Errorf("不允许的状态值 %q（可用：%s）",
			status, strings.Join(TaskStatusValues(), " / "))
	}
	path := filepath.Join(taskDir, disk.FileTaskJSON)
	data, err := disk.ReadJSONMap(path)
	if err != nil {
		return nil, err
	}

	res := &SetStatusResult{Status: status, Warnings: []string{}}
	data["status"] = status
	if IsTerminalStatus(status) {
		// 首次完成日期不可变（req:task-lifecycle#terminal-state-done-merge）。
		if completionDateMissing(data) {
			res.CompletedAt = disk.Today()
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

	if err := disk.WriteTaskJSON(path, data); err != nil {
		return nil, err
	}
	return res, nil
}

// noteLine 生成一条备注行（req:task-set-status-pathway#set-status-contract 的 `- [YYYY-MM-DD] <text>` 形态）。
func noteLine(note string) string {
	return fmt.Sprintf("- [%s] %s", disk.Today(), strings.TrimSpace(note))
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
