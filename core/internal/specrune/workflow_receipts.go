package specrune

import (
	"crypto/rand"
	"errors"
	"regexp"
	"slices"
	"time"

	"specrune/internal/disk"
)

// WorkflowSchema 是 protocol 1 上独立探测的可选回执能力。
const WorkflowSchema = 1

// WorkflowInput 只接受宿主能观察到的事实，不能指定任务、代次、结论或时间戳。
type WorkflowInput struct {
	Kind      string `json:"kind"`
	Operation string `json:"operation,omitempty"`
	Action    string `json:"action,omitempty"`
	Step      string `json:"step,omitempty"`
	Outcome   string `json:"outcome,omitempty"`
}

// WorkflowEvent 的标识在同一个窗口内使用。活动过期不表示动作成功或失败。
type WorkflowEvent struct {
	Seq        uint64    `json:"seq"`
	BeginSeq   uint64    `json:"beginSeq,omitempty"`
	At         time.Time `json:"at"`
	ExpiresAt  time.Time `json:"expiresAt,omitzero"`
	Source     string    `json:"source"`
	Host       string    `json:"host,omitempty"`
	Session    string    `json:"session,omitempty"`
	Run        string    `json:"run,omitempty"`
	TaskRef    string    `json:"taskRef,omitempty"`
	Generation string    `json:"generation,omitempty"`
	Attempt    int       `json:"attempt,omitempty"`
	Round      int       `json:"round,omitempty"`
	Verdict    string    `json:"verdict,omitempty"`
	WorkflowInput
}

// WorkflowWindow 既是快照也是增量。每次都应丢弃 first 以前的缓存。
type WorkflowWindow struct {
	workflowWindowHeader
	Events []WorkflowEvent `json:"events"`
}

type workflowWindowHeader struct {
	Schema   int    `json:"schema"`
	Epoch    string `json:"epoch"`
	Repo     string `json:"repo"`
	Worktree string `json:"worktree"`
	Seq      uint64 `json:"seq"`
	First    uint64 `json:"first"`
	Reset    bool   `json:"reset"`
}

const (
	activityTTL  = 90 * time.Second
	operationTTL = 30 * time.Minute
)

var errWorkflow = errors.New("工作流回执不可用")

var (
	workflowEpoch = regexp.MustCompile(`^[A-Z2-7]{26}$`)
	operationID   = regexp.MustCompile(`^[0-9a-f]{32}$`)
	receiptID     = regexp.MustCompile(`^[0-9a-f]{24}$`)
	receiptStep   = regexp.MustCompile(`^[0-9]+\.[0-9]+$`)
)

func validOutcome(outcome string) bool {
	switch outcome {
	case "succeeded", "failed", "canceled", "unknown", "revoked":
		return true
	}
	return false
}

func (i WorkflowInput) validHostInput() bool {
	switch i.Kind {
	case "active", "stop":
		return i == (WorkflowInput{Kind: i.Kind})
	case "begin":
		return operationID.MatchString(i.Operation) && (i.Action == "tool" || i.Action == "review" && i.Step != "") && i.Outcome == ""
	case "end":
		return operationID.MatchString(i.Operation) && i.Action == "" && i.Step == "" && validOutcome(i.Outcome)
	}
	return false
}

func (e WorkflowEvent) valid() bool {
	result := e.Kind == "end" || e.Kind == "review"
	if result != (e.BeginSeq != 0) || e.Action == "review" && (e.Step == "" || e.TaskRef == "") {
		return false
	}

	switch e.Kind {
	case "active":
		if !e.ExpiresAt.Equal(e.At.Add(activityTTL)) {
			return false
		}
	case "begin":
		if !e.ExpiresAt.Equal(e.At.Add(operationTTL)) {
			return false
		}
	default:
		if !e.ExpiresAt.IsZero() {
			return false
		}
	}
	if e.Kind != "review" && (e.Verdict != "" || e.Round != 0) || e.Attempt < 0 || (e.Operation != "") != (e.Attempt > 0) {
		return false
	}
	if e.TaskRef != "" && (!validTaskReference(e.TaskRef) || !receiptID.MatchString(e.Generation)) ||
		e.TaskRef == "" && e.Generation != "" || e.Step != "" && (len(e.Step) > 24 || !receiptStep.MatchString(e.Step)) {
		return false
	}
	if e.Kind == "cancel" || e.Kind == "archive" {
		return e.Source == "cli" && e.TaskRef != "" && e.Host == "" && e.Run == "" && e.Session == "" && e.WorkflowInput == (WorkflowInput{Kind: e.Kind}) && e.Verdict == ""
	}
	if !disk.KnownPlatforms[e.Host] || !receiptID.MatchString(e.Session) || !receiptID.MatchString(e.Run) {
		return false
	}
	switch e.Kind {
	case "bind", "guide", "finish":
		return e.Source == "cli" && (e.Kind == "guide") == (e.Step != "") && e.WorkflowInput == (WorkflowInput{Kind: e.Kind, Step: e.Step}) && (e.TaskRef != "" || e.Kind == "guide")
	case "active", "stop", "begin":
		return e.Source == "host" && e.validHostInput() && (e.Kind != "begin" || e.Attempt > 0)
	case "end", "review":
		if !operationID.MatchString(e.Operation) || e.Attempt < 1 || !validOutcome(e.Outcome) || e.Action != "review" && e.Action != "tool" {
			return false
		}
		if e.Kind == "review" {
			return e.Source == "ledger" && e.Action == "review" && e.Outcome == "succeeded" && (e.Verdict == "red" || e.Verdict == "green") && e.Round > 0 && e.TaskRef != ""
		}
		return e.Source == "host"
	}
	return false
}

// RecordWorkflowEvent 仅接收来自宿主的生命周期信息。没有显式身份时
// 连活动信号也不能发送，更不能借用当前进程继承的会话。
func RecordWorkflowEvent(root, contextKey string, input WorkflowInput) error {
	if input.Kind == "begin" && input.Action == "" {
		input.Action = "tool"
	}
	if !input.validHostInput() {
		return errWorkflow
	}
	expected, err := observeWorkflowSession(root, contextKey)
	if err != nil {
		return err
	}
	return writeWorkflow(root, contextKey, "host", expected, input, nil)
}

// PrepareWorkflowGuide 在读取阶段指南之前固定归属，输出成功后才调用返回的函数。
func PrepareWorkflowGuide(root, key, step string) func(*Workflow) {
	expected, err := observeWorkflowSession(root, key)
	return func(rendered *Workflow) {
		if err == nil && step != "" && rendered != nil {
			_ = writeWorkflow(root, key, "cli", expected, WorkflowInput{Kind: "guide", Step: step}, rendered)
		}
	}
}

// 手动命令仍可显示首个同号步骤，回执只能引用整份定义中唯一的步骤。
func workflowRevision(root, step string, rendered *Workflow) (string, error) {
	if len(step) > 24 {
		return "", errors.New("workflow_step_too_long: 工作流回执的步骤编号不能超过 24 字节")
	}
	if rendered == nil {
		w, err := LoadWorkflow(root)
		if err != nil {
			return "", errWorkflow
		}
		rendered = w
	}
	def, err := rendered.Definition()
	if err != nil || step != "" && !slices.ContainsFunc(def.Steps, func(s WorkflowStep) bool { return s.ID == step }) {
		return "", errWorkflow
	}
	return def.Revision, nil
}

// 已经成功的 CLI 操作不受可选回执失败影响。传入实际写入时的绑定，
// 若另一条命令已改绑，宁可不记，也不归到后来者。
func recordWorkflowTask(root, key string, expected workflowObservation, kind string) {
	if expected.id == "" || expected.binding == "" {
		return
	}
	_ = writeWorkflow(root, key, "cli", expected, WorkflowInput{Kind: kind}, nil)
}

// 归档与取消对整项任务生效，不能借某个会话身份来代写。
func recordWorkflowClosed(root string, task workflowTask, kind string) {
	if task.id == "" {
		return
	}
	_ = updateWorkflow(root, func(root string, s *workflowStore, now time.Time) error {
		gen := s.Generations[task.instance]
		if gen == "" || kind == "cancel" && !task.stillCanceled(root) {
			return nil
		}
		if kind == "archive" {
			delete(s.Generations, task.instance)
			delete(s.Generations, task.id)
		}
		for _, e := range s.history() {
			if e.Generation == gen {
				delete(s.Baselines, e.Seq)
			}
		}
		s.add(WorkflowEvent{At: now, Source: "cli", TaskRef: task.ref, Generation: gen, Kind: kind})
		return nil
	})
}

func writeWorkflow(root, key, source string, expected workflowObservation, input WorkflowInput, rendered *Workflow) error {
	host := workflowHost(key)
	if host == "" || expected.before == nil {
		return errWorkflow
	}
	session := disk.HashValue(key)
	return updateWorkflow(root, func(root string, s *workflowStore, now time.Time) error {
		if !expected.current(s, session, input) {
			return errWorkflow
		}
		task, err := workflowBinding(root, key)
		if err != nil || (input.Kind == "begin" || input.Kind == "active") && task.ref != "" && task.binding == "" {
			return errWorkflow
		}
		// 仅无绑定请求允许跨越绑定变化，由 end 按原请求确认。
		if task != expected.workflowTask && input.Kind != "end" {
			return errWorkflow
		}
		if input.Kind == "stop" {
			s.stop(session, now)
			return nil
		}
		if input.Step != "" {
			revision, err := workflowRevision(root, input.Step, rendered)
			if err != nil {
				return err
			}
			s.setRevision(s.Seq+1, revision)
		}
		e := WorkflowEvent{At: now, Source: source, Host: host, Session: session, TaskRef: task.ref, Generation: s.generation(task.instance), WorkflowInput: input}
		e.Run = s.runFor(e, task.binding)
		for _, p := range s.history() {
			if p.Session == e.Session && (p.Run != e.Run || e.Outcome == "revoked") {
				delete(s.Baselines, p.Seq)
			}
		}
		switch e.Kind {
		case "active":
			e.ExpiresAt = now.Add(activityTTL)
		case "begin":
			return s.begin(root, e)
		case "end":
			return s.end(root, e, task == expected.workflowTask)
		}
		s.add(e)
		return nil
	})
}

// 停止作用于会话。无绑定工具可能在此期间绑定、取消或归档任务，
// 必须从仍在途的原始请求或活动取回运行，不能用当前指针新建运行。
func (s *workflowStore) stop(session string, now time.Time) {
	var stop WorkflowEvent
	history, activity := s.activity()
	for _, p := range slices.Backward(history) {
		if p.Session != session || !p.ExpiresAt.After(now) || !activity.open(p, p.Seq) {
			continue
		}
		delete(s.Baselines, p.Seq)
		if stop.Run == "" {
			stop = WorkflowEvent{Kind: "stop", Source: "host", At: now, Host: p.Host, Session: session,
				Run: p.Run, TaskRef: p.TaskRef, Generation: p.Generation}
		}
	}
	if stop.Run != "" {
		s.add(stop)
	}
}

// 一次会话可依次操作多项任务。停止后再次活动得到新的 run。
// 无绑定工具的结果可能跨越绑定和解绑才到达，只补齐原请求，不能决定当前运行。
func (s *workflowStore) runFor(e WorkflowEvent, binding string) string {
	// 只读回退绑定只能记录单次事实，不接续旧运行。无任务时发起
	// 的请求仍由 end 按原始作用域配对。
	if e.TaskRef != "" && binding == "" {
		return disk.HashValue(rand.Text())
	}
	for _, p := range slices.Backward(s.history()) {
		if p.Generation == e.Generation && (p.Kind == "archive" || p.Kind == "cancel") {
			break
		}
		if p.Session != e.Session {
			continue
		}
		// 撤权作用于整个会话，哪怕被撤销的操作发起时尚未绑定任务。
		if p.Kind == "stop" || p.Outcome == "revoked" {
			break
		}
		if p.Kind == "end" && p.TaskRef == "" {
			continue
		}
		// 指针已变而窗口写入失败时，前后两次观察可能恰好都是同一任务。
		// 旧窗口没有绑定依据也必须另开运行，不能追认旧请求。
		if p.Generation != e.Generation || p.TaskRef != e.TaskRef || s.Bindings[p.Run] != binding {
			break
		}
		return p.Run
	}
	run := disk.HashValue(rand.Text())
	// end 只能补齐原请求，不能用抵达时的指针替原运行登记绑定。
	if binding != "" && e.Kind != "end" {
		if s.Bindings == nil {
			s.Bindings = map[string]string{}
		}
		s.Bindings[run] = binding
	}
	return run
}

func (s *workflowStore) begin(root string, e WorkflowEvent) error {
	for _, r := range s.progress.Reserved {
		if r.conflicts(e) {
			return errWorkflow
		}
	}
	e.Attempt = 1
	history := s.history()
	for _, p := range history {
		if p.reservation().conflicts(e) {
			if p.Session == e.Session && p.Kind == "begin" && p.WorkflowInput == e.WorkflowInput && p.Run == e.Run {
				return nil
			}
			return errWorkflow
		}
		if p.Run == e.Run && p.Action == e.Action && p.Step == e.Step {
			e.Attempt = max(e.Attempt, p.Attempt+1)
		}
	}
	e.ExpiresAt = e.At.Add(operationTTL)
	if e.Action == "review" {
		if e.TaskRef == "" {
			return errWorkflow
		}
		// 两个回合共用一本账本时，无法把同一行结论可靠地归给其中之一。
		for _, p := range history {
			if _, ok := s.Baselines[p.Seq]; ok && p.Generation == e.Generation && p.ExpiresAt.After(e.At) {
				return errWorkflow
			}
		}
		base, err := readReview(root, e.TaskRef)
		if err != nil {
			return err
		}
		if s.Baselines == nil {
			s.Baselines = make(map[uint64]reviewBaseline)
		}
		s.Baselines[s.Seq+1] = reviewBaseline{Size: len(base), Digest: disk.HashValue(string(base))}
	}
	s.add(e)
	return nil
}

// 找到唯一的在途请求才允许闭合。重复终态幂等，冲突、迟到或跨会话
// 的结果均不记，不能把未知状态改写成成功。
func (s *workflowStore) end(root string, e WorkflowEvent, sameBinding bool) error {
	for _, p := range slices.Backward(s.history()) {
		if p.Session != e.Session {
			continue
		}
		if p.Kind == "stop" || p.Outcome == "revoked" && p.Operation != e.Operation {
			break
		}
		if p.Operation != e.Operation || p.Kind == "review" {
			continue
		}
		if p.Kind == "end" && p.Outcome == e.Outcome {
			return nil
		}
		if p.Kind != "begin" || !p.ExpiresAt.After(e.At) || p.TaskRef != "" && (!sameBinding || p.Run != e.Run) {
			break
		}
		end := p
		end.BeginSeq = p.Seq
		end.At, end.ExpiresAt, end.Kind, end.Outcome = e.At, time.Time{}, "end", e.Outcome
		s.add(end)
		if base, ok := s.Baselines[p.Seq]; ok {
			delete(s.Baselines, p.Seq)
			if e.Outcome == "succeeded" {
				if review, ok := base.verdict(root, end); ok {
					s.add(review)
				}
			}
		}
		return nil
	}
	return errWorkflow
}
