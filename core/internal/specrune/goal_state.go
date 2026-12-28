package specrune

import (
	jsonv2 "encoding/json/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"specrune/internal/tracker"
)

// 与计划一起固定派发设置、钩子和追踪方式。只读同一次有界取样，
// 不依赖网络或可能滞后的远端正文缓存。
func goalConfig(root string, task *TaskInfo) string {
	raw, err := workflowBytes(filepath.Join(WorkflowDir(root), FileConfig))
	if os.IsNotExist(err) {
		return "-"
	}
	if err != nil {
		return ""
	}
	settings, err := ParseYAMLSubset(string(raw))
	if err != nil {
		return ""
	}
	cfg := Config{Root: root, Raw: settings}
	if ext, ok := cfg.ExternalTrackerSection(); ok {
		switch strings.ToLower(strings.TrimSpace(ext.Mode)) {
		case "", tracker.ModeLocal:
		case tracker.ModeOnline:
			if taskHasTrackerIssue(task) {
				return ""
			}
		default:
			return ""
		}
	}
	return HashValue(string(raw))
}

// PRD 必需，其他材料可选。缺件和空文件不同，按文件边界分别取摘要。
func goalPlan(root, ref string) (string, string) {
	raw, err := workflowBytes(filepath.Join(WorkflowDir(root), FileWorkflowMD))
	if err != nil {
		return "", ""
	}
	var template string
	for _, t := range WorkflowTemplates() {
		if strings.ReplaceAll(string(raw), "\r\n", "\n") == t.Content {
			template = t.ID
			break
		}
	}
	if template == "" {
		return "", ""
	}
	// 只剔除 finish 和 archive 负责更新的字段。任务元数据改动要求重新确认。
	b, err := workflowBytes(filepath.Join(root, filepath.FromSlash(ref), FileTaskJSON))
	var meta map[string]any
	if err != nil || jsonv2.Unmarshal(b, &meta) != nil || stringValue(meta["id"]) == "" {
		return "", ""
	}
	delete(meta, "completedAt")
	delete(meta, "status")
	stable, err := jsonv2.Marshal(meta, jsonv2.Deterministic(true))
	if err != nil {
		return "", ""
	}
	config := goalConfig(root, &TaskInfo{Raw: meta})
	if config == "" {
		return "", ""
	}
	hashes := []string{HashValue(string(raw)), HashValue(string(stable)), config}
	for _, file := range []string{FilePRD, FileDesign, FileImplement, FileImplementJL, FileCheckJL} {
		b, err := workflowBytes(filepath.Join(root, filepath.FromSlash(ref), file))
		if os.IsNotExist(err) && file != FilePRD {
			hashes = append(hashes, "-")
			continue
		}
		if err != nil || file == FilePRD && strings.TrimSpace(string(b)) == "" {
			return "", ""
		}
		hashes = append(hashes, HashValue(string(b)))
	}
	return HashValue(strings.Join(hashes, "/")), template
}

func goalBaseline(raw []byte) reviewBaseline { return reviewBaseline{len(raw), HashValue(string(raw))} }

func (s *goalState) current(root, key string) bool {
	// 归档本身会移走任务并清除指针，确认时查目标目录。
	return s.Pending == "archive" || s.bound(root, key)
}

// 归档写入前仍须验证原绑定。只有确认结果时才允许任务已搬走。
func (s *goalState) bound(root, key string) bool {
	task, err := workflowBinding(root, key, s.Ref)
	if err != nil || task.ref != s.Ref || task.id != s.Task || task.binding != s.Binding {
		return false
	}
	plan, template := goalPlan(root, s.Ref)
	if plan != s.Plan || template != s.Template {
		return false
	}
	status := workflowTaskStatus(filepath.Join(root, filepath.FromSlash(s.Ref), FileTaskJSON))
	if s.Next == "archive" {
		if status != StatusCompleted {
			return false
		}
	} else if status != StatusInProgress && (s.Pending != "finish" || status != StatusCompleted) {
		return false
	}
	b, err := readReview(root, s.Ref)
	if err != nil || len(b) < s.Ledger.Size || s.Ledger.Size < 0 {
		return false
	}
	if s.Pending == "review" || s.Pending == "fix" {
		b = b[:s.Ledger.Size]
	}
	return goalBaseline(b) == s.Ledger
}

// 仅可信前台能证明无工具提议已完整返回且未应用。清除副本上的 Pending 后，
// bound 会比较整份账本，连 review 或 fix 已追加但未确认的内容也不能丢弃。
func (s *goalState) pause(root, key, path string, in GoalInput) GoalDecision {
	if !s.matches(in) || s.Pending != s.Next {
		return s.decision("mismatch")
	}
	switch s.Pending {
	case "test", "implement", "review", "fix":
	default:
		return s.decision("denied")
	}
	if !operationID.MatchString(in.Evidence) || in.Evidence == s.Evidence {
		return s.decision("evidence")
	}
	paused := *s
	paused.Pending, paused.Operation, paused.Evidence = "", "", in.Evidence
	if !paused.bound(root, key) {
		return s.decision("changed")
	}
	return paused.save(path, "paused")
}

func (s *goalState) confirm(root, key, evidence string) bool {
	switch s.Pending {
	case "review":
		b, err := readReview(root, s.Ref)
		n, verdict, ok := goalReview(b, s.Ledger, s.Operation, s.Round)
		if err != nil || !ok {
			return false
		}
		s.Round, s.Ledger = n, goalBaseline(b)
		s.Next = "fix"
		if verdict == "green" {
			s.afterReview("review")
		}
	case "finish":
		if workflowTaskStatus(filepath.Join(root, filepath.FromSlash(s.Ref), FileTaskJSON)) != StatusCompleted {
			return false
		}
		s.Next = "archive"
	case "archive":
		if !s.archived(root, key) {
			return false
		}
		s.Next = "done"
	default:
		// 实施、修复、测试、提交和外部结果由宿主查证，CLI 不调用模型、Git 或网络。
		if !operationID.MatchString(evidence) || evidence == s.Evidence {
			return false
		}
		s.Evidence = evidence
		switch s.Pending {
		case "test":
			s.Next = "implement"
		case "implement":
			s.Next = "review"
		case "fix":
			b, err := readReview(root, s.Ref)
			if err != nil {
				return false
			}
			s.Ledger = goalBaseline(b)
			s.Next = "review"
		case "recheck":
			// 无论测试通过或失败，仅确认命令已返回，不推进工作流。
			return s.mayRecheck()
		case "commit", "external":
			s.afterReview(s.Pending)
		default:
			return false
		}
	}
	return true
}

func (s *goalState) afterReview(action string) {
	switch {
	case action == "review" && slices.Contains(s.Grants, "commit"):
		s.Next = "commit"
	case action != "external" && slices.Contains(s.Grants, "external"):
		s.Next = "external"
	default:
		s.Next = "finish"
	}
}

// 同月内及跨月恢复均按原物理目录核对；同名新任务、跨卷复制、旧指针均需人工核实。
func (s *goalState) archived(root, key string) bool {
	if _, err := os.Lstat(filepath.Join(root, filepath.FromSlash(s.Ref))); !os.IsNotExist(err) {
		return false
	}
	task, err := workflowBinding(root, key, "")
	if err != nil || task.ref != "" {
		return false
	}
	if stat, err := os.Lstat(ArchiveDir(root)); err != nil || !stat.IsDir() {
		return false
	}
	months, err := os.ReadDir(ArchiveDir(root))
	if err != nil {
		return false
	}
	for _, month := range months {
		if !month.IsDir() || len(month.Name()) != 7 {
			continue
		}
		ref := filepath.Join(DirWorkflow, DirTasks, DirArchive, month.Name(), filepath.Base(s.Ref))
		dir := filepath.Join(root, ref)
		info, err := os.Lstat(dir)
		if err != nil || !info.IsDir() || HashValue(workflowFileID(dir, info)) != s.Task {
			continue
		}
		plan, template := goalPlan(root, ref)
		b, err := readReview(root, ref)
		return err == nil && goalBaseline(b) == s.Ledger && plan == s.Plan && template == s.Template && workflowTaskStatus(filepath.Join(dir, FileTaskJSON)) == StatusCompleted
	}
	return false
}
