package specrune

import (
	"bytes"
	json "encoding/json/v2"
	"os"
	"path/filepath"
	"time"

	"specrune/internal/disk"
)

// 只读兼容其他版本留下的会话变更记录。指针未确认期间，不能将它
// 当作当前任务，也不能用另一个会话的变更遮住已确认的指针。
func sessionPending(path string, raw []byte) (bool, error) {
	pending := filepath.Dir(path) + ".pending.json"
	if _, err := os.Lstat(pending); os.IsNotExist(err) {
		return false, nil
	}
	// 普通 CLI 可以由包含 /var 等别名的目录进入。
	dir, err := filepath.EvalSymlinks(filepath.Dir(path))
	if err != nil {
		return false, errWorkflow
	}
	body, err := workflowBytes(dir + ".pending.json")
	var state struct {
		Schema   int             `json:"schema"`
		Versions map[string]bool `json:"versions"`
	}
	if err != nil || json.Unmarshal(body, &state, json.RejectUnknownMembers(true)) != nil || state.Schema != 1 || len(state.Versions) == 0 {
		return false, errWorkflow
	}
	for id, marked := range state.Versions {
		if !marked || !receiptID.MatchString(id) {
			return false, errWorkflow
		}
	}
	path = filepath.Join(dir, filepath.Base(path))
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return false, errWorkflow
	}
	id := workflowFileID(path, info)
	current, err := workflowBytes(path)
	if id == "" || err != nil || !bytes.Equal(current, raw) {
		return false, errWorkflow
	}
	return state.Versions[disk.HashValue(id+"/"+info.ModTime().UTC().Format(time.RFC3339Nano)+"/"+string(raw))], nil
}
