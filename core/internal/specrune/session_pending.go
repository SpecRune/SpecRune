package specrune

import (
	jsonv2 "encoding/json/v2"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// 任务和多个指针不能在一次原子替换中提交。先公布旧版本，在任务写入、
// 回滚或目录移动途中退出时，读者也能排除尚未处理的绑定。只记摘要，
// 不记会话名、任务路径或指针正文。该文件独立于内核锁和可选回执窗口。
type pendingSessions struct {
	Schema   int             `json:"schema"`
	Versions map[string]bool `json:"versions"`
}

const pendingSuffix = ".pending.json"

func (p sessionPointer) version() string {
	return HashValue(p.fileID + "/" + p.modified.UTC().Format(time.RFC3339Nano) + "/" + p.raw)
}

func sessionBackupName(version string) string {
	return ".session-" + version + ".tmp"
}

func savePendingSessions(dir string, plan []sessionPointer) error {
	if len(plan) == 0 {
		return nil
	}
	pending := pendingSessions{Schema: 1, Versions: make(map[string]bool, len(plan))}
	for _, p := range plan {
		pending.Versions[p.version()] = true
	}
	raw, err := jsonv2.Marshal(pending)
	if err != nil {
		return err
	}
	path := dir + pendingSuffix
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		return fmt.Errorf("上一次会话变更尚未恢复，请检查 %s", path)
	}
	return WriteFileAtomic(path, raw, 0o600)
}

func loadPendingSessions(dir string) (map[string]bool, error) {
	path := dir + pendingSuffix
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("会话变更记录不是普通文件: %s", path)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var pending pendingSessions
	if jsonv2.Unmarshal(raw, &pending, jsonv2.RejectUnknownMembers(true)) != nil ||
		pending.Schema != 1 || len(pending.Versions) == 0 {
		return nil, fmt.Errorf("会话变更记录损坏或版本不受支持: %s", path)
	}
	for id, matched := range pending.Versions {
		if !matched || !receiptID.MatchString(id) {
			return nil, fmt.Errorf("会话指针版本无效: %s", path)
		}
	}
	return pending.Versions, nil
}

// 读侧不加锁、不恢复。文件被替换或无法核实期间也不能使用之前读出的内容。
func sessionUnconfirmed(path string, raw []byte) bool {
	versions, err := loadPendingSessions(filepath.Dir(path))
	if err != nil || versions == nil {
		return err != nil
	}
	p, err := readSessionPointer(path)
	return err != nil || p.raw != string(raw) || versions[p.version()]
}

// 拿到同一把内核锁后才可以断定前一个写入者已退出。原目录可能早已
// 被复用，只按指针版本解除绑定。恢复本身中止，下次还可重试。
func recoverPendingSessions(root string, locked bool) error {
	dir := SessionsDir(root)
	versions, err := loadPendingSessions(dir)
	if err != nil || versions == nil {
		return err
	}
	if !locked {
		return fmt.Errorf("无法确认上次会话变更是否结束，请检查 %s", dir+pendingSuffix)
	}
	entries, err := os.ReadDir(dir)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	for _, entry := range entries {
		name := entry.Name()
		// 旧指针的回滚硬链接也可能残留。名称和文件版本必须同时相符。
		backup := strings.TrimSuffix(strings.TrimPrefix(name, ".session-"), ".tmp")
		isPointer := strings.HasSuffix(name, ".json")
		if entry.IsDir() || !isPointer && (!versions[backup] || name != sessionBackupName(backup)) {
			continue
		}
		p, err := readSessionPointer(filepath.Join(dir, name))
		if err != nil {
			return err
		}
		version := p.version()
		if versions[version] && (isPointer || backup == version) {
			if err := os.Remove(p.path); err != nil {
				return err
			}
		}
	}
	return os.Remove(dir + pendingSuffix)
}
