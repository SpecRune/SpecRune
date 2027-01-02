package specrune

import (
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"errors"
	"maps"
	"path/filepath"
	"slices"
	"time"

	"specrune/internal/disk"
)

// 新字段仅存在于显式请求的响应，主文件仍由原 v1 类型严格解码。
type WorkflowProgress struct {
	workflowWindowHeader
	WorkflowRevision string                  `json:"workflowRevision,omitempty"`
	Events           []workflowProgressEvent `json:"events"`
}

type workflowProgressEvent struct {
	WorkflowEvent
	WorkflowRevision string `json:"workflowRevision,omitempty"`
}

func ReadWorkflowWindow(root, epoch string, after uint64, schema int) (*WorkflowProgress, error) {
	if schema != WorkflowSchema && schema != 2 {
		return nil, errors.New("工作流窗口仅支持 schema 1 或 2")
	}
	s, err := readWorkflowStore(root, epoch, after)
	if err != nil {
		return nil, err
	}
	w := WorkflowProgress{workflowWindowHeader: s.workflowWindowHeader, Events: make([]workflowProgressEvent, len(s.Events))}
	var revisions map[uint64]string
	if schema == 2 {
		// 定义不可核对时仍可展示历史，但不把旧事件归到当前步骤。
		w.Schema = schema
		w.WorkflowRevision, _ = workflowRevision(root, "", nil)
		revisions = s.progress.Revisions
	}
	for i, e := range s.Events {
		w.Events[i] = workflowProgressEvent{e, revisions[e.Seq]}
	}
	return &w, nil
}

const workflowProgressFile = "workflow-progress.json"

type workflowEvidence struct {
	Checksum  string                `json:"checksum,omitempty"`
	Revisions map[uint64]string     `json:"revisions,omitempty"`
	Pending   []WorkflowEvent       `json:"pending,omitempty"`
	Reserved  []workflowReservation `json:"reserved,omitempty"`
	workflowLinks
}

// 失效后仅防止同号重投把迟到结果挂到新请求，不能再用于闭合操作。
type workflowReservation struct {
	Operation  string    `json:"operation"`
	Session    string    `json:"session"`
	ExpiresAt  time.Time `json:"expiresAt"`
	Generation string    `json:"generation,omitempty"`
	TaskRef    string    `json:"taskRef,omitempty"`
}

func (e WorkflowEvent) reservation() workflowReservation {
	r := workflowReservation{Operation: e.Operation, Session: e.Session, ExpiresAt: e.ExpiresAt}
	if e.Action == "review" {
		r.Generation, r.TaskRef = e.Generation, e.TaskRef
	}
	return r
}

func (r workflowReservation) conflicts(e WorkflowEvent) bool {
	return r.Operation == e.Operation && (r.Session == e.Session ||
		e.Action == "review" && r.TaskRef != "" && (r.Generation == e.Generation || r.TaskRef == e.TaskRef))
}

func (s *workflowStore) setRevision(seq uint64, revision string) {
	if revision == "" {
		return
	}
	if s.progress.Revisions == nil {
		s.progress.Revisions = map[uint64]string{}
	}
	s.progress.Revisions[seq] = revision
}

// 同时校验主文件原字节和辅助内容，旧写者、两次替换之间的读取或
// 单边损坏都只会失去额外依据。主文件包含工作树、epoch 和完整序列。
func (p workflowEvidence) checksum(window []byte) string {
	p.Checksum = ""
	body, err := json.Marshal(p)
	if err != nil {
		return ""
	}
	return disk.HashValue(string(window) + string(body))
}

func (s *workflowStore) loadEvidence(root string, window []byte, now time.Time) {
	raw, err := workflowBytes(filepath.Join(disk.WorkflowDir(root), disk.DirRuntime, workflowProgressFile))
	var p workflowEvidence
	if err != nil || jsonv2.Unmarshal(raw, &p, jsonv2.RejectUnknownMembers(true)) != nil ||
		p.Checksum == "" || p.Checksum != p.checksum(window) || len(p.Pending)+len(p.Reserved) > eventLimit || len(p.Revisions) > 2*eventLimit {
		return
	}
	var prev uint64
	for _, e := range p.Pending {
		if e.Kind != "begin" || !e.valid() || e.Seq <= prev || e.Seq >= s.First || e.At.After(now) {
			return
		}
		prev = e.Seq
	}
	if len(p.Pending)+len(p.Reserved)+len(p.Revisions) == 0 {
		return
	}
	p.Pending = slices.DeleteFunc(p.Pending, func(e WorkflowEvent) bool { return !e.ExpiresAt.After(now) })
	p.Reserved = slices.DeleteFunc(p.Reserved, func(r workflowReservation) bool { return !r.ExpiresAt.After(now) })
	p.workflowLinks = p.linksFor(p.Pending, p.Reserved, now)
	maps.Copy(s.Baselines, p.Baselines)
	maps.Copy(s.Generations, p.Generations)
	maps.Copy(s.Bindings, p.Bindings)
	s.progress = p
}

func (s *workflowStore) saveEvidence(root string, window []byte) {
	p := s.progress
	if p.Checksum == "" && len(p.Revisions)+len(p.Pending)+len(p.Reserved) == 0 {
		return
	}
	kept := make(map[uint64]bool, len(p.Pending))
	for _, e := range p.Pending {
		kept[e.Seq] = true
	}
	for seq := range p.Revisions {
		if seq < s.First && !kept[seq] {
			delete(p.Revisions, seq)
		}
	}
	p.Checksum = p.checksum(window)
	raw, err := json.Marshal(p)
	if err == nil && len(raw) <= receiptLimit {
		_ = disk.WriteFileAtomic(filepath.Join(disk.WorkflowDir(root), disk.DirRuntime, workflowProgressFile), raw, 0o600)
	}
}

func (s *workflowStore) history() []WorkflowEvent {
	if len(s.progress.Pending) == 0 {
		return s.Events
	}
	return slices.Concat(s.progress.Pending, s.Events)
}

func (s *workflowStore) activity() ([]WorkflowEvent, workflowActivity) {
	history := s.history()
	activity := newWorkflowActivity()
	for _, e := range history {
		activity.observe(e)
	}
	return history, activity
}

func (s *workflowStore) retainPending(now time.Time, first uint64) {
	history, activity := s.activity()
	var pending []WorkflowEvent
	reserved := s.progress.Reserved
	for _, e := range history {
		if e.Seq >= first {
			break
		}
		if e.Kind != "begin" || !e.ExpiresAt.After(now) {
			continue
		}
		if activity.open(e, e.Seq) {
			pending = append(pending, e)
		} else {
			reserved = append(reserved, e.reservation())
		}
	}
	s.progress.Pending = pending[max(0, len(pending)-eventLimit):]
	free := eventLimit - len(s.progress.Pending)
	s.progress.Reserved = reserved[max(0, len(reserved)-free):]
	s.progress.workflowLinks = s.linksFor(s.progress.Pending, s.progress.Reserved, now)
}
