package disk

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"
)

// TaskFieldOrder 是 task.json 的字段输出顺序，与上游构造字面量的顺序一致，
// 使两个实现的产物可以直接 diff。
//
// depends_on / decompose_reason 由「复杂任务拆分机制」新增（req:task-decomposition#task-decomposition-keys）：
// 前者是兄弟任务依赖（元素为完整目录名，与 parent/children 同一约定），后者是「不拆的理由」。
// 两者都只在有值时写入，老仓库缺键读成空值——白名单登记是为了让它们按固定位置落盘，
// 而不是被当成未知字段排到末尾（req:core/disk-format#task-json-keys）。
var TaskFieldOrder = []string{
	"id", "name", "title", "description", "status", "dev_type", "scope",
	"package", "priority", "creator", "assignee", "createdAt", "completedAt",
	"branch", "base_branch", "worktree_path", "commit", "pr_url", "subtasks",
	"children", "parent", "depends_on", "decompose_reason", "relatedFiles", "notes", "meta",
}

func isKnownTaskField(key string) bool {
	return slices.Contains(TaskFieldOrder, key)
}

// MarshalTaskJSON 按上游格式序列化 task.json：indent=2、不转义非 ASCII、无结尾换行。
// 未知字段不丢弃，排序后追加在已知字段之后，避免本实现成为「写入即降级」的工具。
func MarshalTaskJSON(data map[string]any) ([]byte, error) {
	var buf bytes.Buffer
	buf.WriteString("{\n")
	written := 0

	emit := func(key string) error {
		raw, ok := data[key]
		if !ok {
			return nil
		}
		enc, err := json.MarshalIndent(raw, "", "  ")
		if err != nil {
			return fmt.Errorf("序列化 task.json 字段 %q 失败: %w", key, err)
		}
		if written > 0 {
			buf.WriteString(",\n")
		}
		keyJSON, _ := json.Marshal(key)
		buf.WriteString("  ")
		buf.Write(keyJSON)
		buf.WriteString(": ")
		buf.WriteString(indentBlock(string(enc), 2))
		written++
		return nil
	}

	for _, key := range TaskFieldOrder {
		if err := emit(key); err != nil {
			return nil, err
		}
	}
	var rest []string
	for key := range data {
		if !isKnownTaskField(key) {
			rest = append(rest, key)
		}
	}
	sort.Strings(rest)
	for _, key := range rest {
		if err := emit(key); err != nil {
			return nil, err
		}
	}

	if written == 0 {
		buf.WriteString("}")
		return buf.Bytes(), nil
	}
	buf.WriteString("\n}")
	return buf.Bytes(), nil
}

// indentBlock 把多行 JSON 的续行缩进 n 个空格，使其与「键在同一行开始」的
// 排版对齐。
func indentBlock(s string, n int) string {
	lines := strings.Split(s, "\n")
	if len(lines) == 1 {
		return s
	}
	pad := strings.Repeat(" ", n)
	for i := 1; i < len(lines); i++ {
		lines[i] = pad + lines[i]
	}
	return strings.Join(lines, "\n")
}

// WriteTaskJSON 以原子方式写入 task.json。走 Python 文本模式的行终止符语义
// （Windows 上落 CRLF）；键序、缩进与无结尾换行由 MarshalTaskJSON 保证。
func WriteTaskJSON(path string, data map[string]any) error {
	enc, err := MarshalTaskJSON(data)
	if err != nil {
		return err
	}
	return WriteTextHostNewline(path, string(enc), 0o644)
}
