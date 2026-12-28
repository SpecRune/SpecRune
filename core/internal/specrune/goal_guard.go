package specrune

import (
	"crypto/rand"
	"encoding/hex"
	jsonv2 "encoding/json/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// GoalGuard 是可信宿主的单步协调器。它不能替宿主取得用户同意、拦截工具或执行动作。
// 每个工作树至多一个运行。一次 begin 只返回一次 allow，丢失应答时只能查证或撤权。
type GoalInput struct {
	Command   string   `json:"command"`
	TaskRef   string   `json:"taskRef"`
	Scope     string   `json:"scope,omitempty"`
	Grants    []string `json:"grants,omitempty"`
	Run       string   `json:"run,omitempty"`
	Revision  uint64   `json:"revision,omitempty"`
	Action    string   `json:"action,omitempty"`
	Step      string   `json:"step,omitempty"`
	Operation string   `json:"operation,omitempty"`
	Evidence  string   `json:"evidence,omitempty"`
}

type GoalDecision struct {
	Allow     bool   `json:"allow"`
	Reason    string `json:"reason"`
	Scope     string `json:"scope,omitempty"`
	Run       string `json:"run,omitempty"`
	Revision  uint64 `json:"revision,omitempty"`
	Next      string `json:"next,omitempty"`
	Step      string `json:"step,omitempty"`
	Pending   string `json:"pending,omitempty"`
	Operation string `json:"operation,omitempty"`
	Round     int    `json:"round,omitempty"`
}

type goalState struct {
	Tree, Owner, Ref, Task, Binding, Plan, Template string
	Run, Next, Pending, Operation, Evidence         string
	Grants                                          []string
	Revision                                        uint64
	Round                                           int
	Ledger                                          reviewBaseline
}

func goalStop(reason string) GoalDecision { return GoalDecision{Reason: reason} }

// 原子替换以外还核对完整性，损坏的记录不能降级成「从未发放过」。
type goalRecord struct {
	State  goalState
	Digest string
}

func loadGoal(path string) (goalState, bool) {
	b, err := workflowBytes(path)
	if os.IsNotExist(err) {
		return goalState{}, true
	}
	var r goalRecord
	if err != nil || jsonv2.Unmarshal(b, &r, jsonv2.RejectUnknownMembers(true)) != nil || r.State.Run == "" {
		return goalState{}, false
	}
	raw, err := jsonv2.Marshal(r.State)
	return r.State, err == nil && r.Digest == HashValue(string(raw))
}

func (s *goalState) decision(reason string) GoalDecision {
	return GoalDecision{Reason: reason, Run: s.Run, Revision: s.Revision, Next: s.Next, Step: s.step(s.Next), Pending: s.Pending, Operation: s.Operation, Round: s.Round}
}

func (s *goalState) save(path, reason string) GoalDecision {
	s.Revision++
	raw, err := jsonv2.Marshal(s)
	if err != nil {
		return goalStop("storage")
	}
	data, err := jsonv2.Marshal(goalRecord{State: *s, Digest: HashValue(string(raw))})
	if err != nil || WriteFileAtomic(path, data, 0o600) != nil {
		return goalStop("storage")
	}
	return s.decision(reason)
}

func (s *goalState) step(action string) string {
	// 只解释随 CLI 一起验证过的模板，不能把自定义步骤号猜成有相同含义。
	if s.Template == "tdd" {
		return map[string]string{"test": "2.1", "implement": "2.2", "review": "2.4", "fix": "2.5", "commit": "3.2", "external": "3.2", "finish": "3.3", "archive": "3.3"}[action]
	}
	return map[string]string{"implement": "2.1", "review": "2.2", "fix": "2.3", "commit": "3.3", "external": "3.3", "finish": "3.4", "archive": "3.4"}[action]
}

func (s *goalState) validGrants(grants []string) bool {
	if !slices.Contains(grants, s.Next) {
		return false
	}
	for i, g := range grants {
		if s.step(g) == "" || slices.Contains(grants[:i], g) {
			return false
		}
	}
	return true
}

func GoalGuard(root, key string, in GoalInput) GoalDecision {
	root, tree, err := workflowRoot(root)
	if err != nil || !validTaskReference(in.TaskRef) || workflowHost(key) == "" {
		return goalStop("identity")
	}
	// 与手动切换、改名和归档共享会话锁。这里绝不等待长时间或自行恢复别人的操作。
	lock, err := acquireRuntimeLock(SessionsDir(root)+".lock", time.Now())
	if err != nil {
		return goalStop("busy")
	}
	defer lock.release()
	runtime := filepath.Join(WorkflowDir(root), DirRuntime)
	path := filepath.Join(runtime, "goal-v1.json")
	s, ok := loadGoal(path)
	if !ok {
		return goalStop("corrupt")
	}
	if s.Run != "" && s.Tree != tree {
		return goalStop("identity")
	}
	owner := HashValue(key)
	same := s.Run != "" && s.Ref == in.TaskRef && s.Owner == owner
	if in.Command == "revoke" {
		// 撤权不要求尚可读取原任务。延迟的撤权也绝不指向另一运行。
		if !same || in.Run != s.Run {
			return goalStop("identity")
		}
		if s.Next == "revoked" || s.Next == "done" {
			return s.decision(s.Next)
		}
		s.Next = "revoked"
		return s.save(path, "revoked")
	}
	if _, err := os.Lstat(filepath.Join(runtime, "codex-goal")); !os.IsNotExist(err) {
		return goalStop("legacy")
	}
	// 第一次探测写入随机种子。丢失整份记录后，旧授权请求连同旧运行号一起失效。
	if s.Run == "" {
		if in.Command != "inspect" {
			return goalStop("consent")
		}
		s = goalState{Tree: tree, Next: "idle", Run: rand.Text()}
		if result := s.save(path, "idle"); result.Reason != "idle" {
			return result
		}
	}
	if s.Next == "idle" || s.Next == "done" || s.Next == "revoked" {
		if same && in.Run == s.Run {
			return s.decision(s.Next)
		}
		if s.Pending != "" {
			return goalStop("unresolved")
		}
		return openGoal(root, tree, key, path, s.Run, in)
	}
	if !same {
		return goalStop("busy")
	}
	if in.Command == "inspect" {
		if !s.current(root, key) {
			return s.decision("changed")
		}
		return s.decision("active")
	}
	if in.Run != s.Run || in.Revision != s.Revision {
		return s.decision("stale")
	}
	if !s.current(root, key) {
		return s.decision("changed")
	}
	switch in.Command {
	case "begin":
		if s.Pending != "" {
			return s.decision("pending")
		}
		if !slices.Contains(s.Grants, in.Action) || in.Action != s.Next || in.Step != s.step(in.Action) {
			return s.decision("denied")
		}
		var id [16]byte
		_, _ = rand.Read(id[:])
		s.Pending, s.Operation = in.Action, hex.EncodeToString(id[:])
		out := s.save(path, "reserved")
		out.Allow = out.Reason == "reserved"
		return out
	case "confirm":
		if s.Pending == "" || in.Action != s.Pending || in.Operation != s.Operation || in.Step != s.step(s.Pending) {
			return s.decision("mismatch")
		}
		if !s.confirm(root, key, in.Evidence) {
			return s.decision("evidence")
		}
		s.Pending, s.Operation = "", ""
		return s.save(path, "confirmed")
	default:
		return s.decision("denied")
	}
}

// 授权覆盖明确确认的任务、物理目录、会话绑定和规划材料。上一运行号使旧授权不能在撤权后重放。
func openGoal(root, tree, key, path, previous string, in GoalInput) GoalDecision {
	task, err := workflowBinding(root, key, in.TaskRef)
	if err != nil || task.ref != in.TaskRef || task.binding == "" {
		return goalStop("binding")
	}
	s := goalState{Owner: HashValue(key), Tree: tree, Ref: task.ref, Task: task.id, Binding: task.binding, Next: "implement", Ledger: goalBaseline(nil)}
	s.Plan, s.Template = goalPlan(root, s.Ref)
	if s.Template == "tdd" {
		s.Next = "test"
	}
	if s.Plan == "" {
		return goalStop("plan")
	}
	raw, err := readReview(root, s.Ref)
	if err != nil || len(raw) != 0 {
		return goalStop("ledger")
	}
	if !s.current(root, key) {
		return goalStop("binding")
	}
	scope := HashValue(strings.Join([]string{tree, s.Owner, s.Ref, s.Task, s.Binding, s.Plan, previous}, "/"))
	if in.Command == "inspect" {
		d := s.decision("consent")
		d.Scope = scope
		return d
	}
	if in.Command != "authorize" || in.Scope != scope || !s.validGrants(in.Grants) {
		return goalStop("denied")
	}
	s.Run = rand.Text()
	s.Grants = in.Grants
	return s.save(path, "authorized")
}
