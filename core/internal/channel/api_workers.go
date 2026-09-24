package channel

import (
	"fmt"
	"strings"
	"time"

	"specrune/internal/jscompat"
)

// =============================================================================
// provider 注入的 worker 运行时契约
// =============================================================================
//
// Core 拥有事件写入、状态投影与生命周期约定。它**不得**导入 CLI 的 provider
// 适配器，也不得知道任何具体 shell / 进程的细节——那层由调用方（CLI 适配器
// 注册表，或外部守护进程）实现 WorkerRuntime 并注入进来。
//
// 这条边界不是洁癖：一旦 core 直接 spawn 进程，core 的单元测试就再也没法在
// 不启真进程的前提下跑，而 worker 的语义（谁先落盘、终态怎么合成）恰恰是
// 最需要被测试的部分。

// InterruptReason 是「为什么请求打断」。
type InterruptReason string

const (
	InterruptReasonUser       InterruptReason = "user"
	InterruptReasonSystem     InterruptReason = "system"
	InterruptReasonTimeout    InterruptReason = "timeout"
	InterruptReasonSuperseded InterruptReason = "superseded"
)

// InterruptMethod 是「用什么手段打断」。
type InterruptMethod string

const (
	InterruptMethodProvider InterruptMethod = "provider"
	InterruptMethodStdin    InterruptMethod = "stdin"
	InterruptMethodSignal   InterruptMethod = "signal"
	InterruptMethodNone     InterruptMethod = "none"
)

// InterruptOutcome 是打断的结果。
type InterruptOutcome string

const (
	InterruptOutcomeInterrupted  InterruptOutcome = "interrupted"
	InterruptOutcomeQueued       InterruptOutcome = "queued"
	InterruptOutcomeUnsupported  InterruptOutcome = "unsupported"
	InterruptOutcomeNoActiveTurn InterruptOutcome = "no-active-turn"
	InterruptOutcomeFailed       InterruptOutcome = "failed"
)

// WorkerStartInput 是启动一个 worker 的输入。
type WorkerStartInput struct {
	Channel      Ref
	WorkerID     string
	Cwd          string
	SystemPrompt string
	Model        string
	Resume       string
	Env          map[string]string
}

// WorkerRuntimeHandle 是 runtime 启动后的句柄。
type WorkerRuntimeHandle struct {
	WorkerID  string
	Provider  string
	Pid       int
	StartedAt string
}

// WorkerInterruptInput / Result 是打断的输入输出。
type WorkerInterruptInput struct {
	WorkerID string
	TurnID   string
	Reason   InterruptReason
	Message  string
}

// WorkerInterruptResult 是 runtime 报告的打断结果。
type WorkerInterruptResult struct {
	Method  InterruptMethod
	Outcome InterruptOutcome
	Message string
}

// WorkerStopInput / Result 是停止的输入输出。
type WorkerStopInput struct {
	WorkerID string
	Reason   string // explicit-kill | timeout | crash | shutdown
	Signal   string
	Force    bool
}

// WorkerStopResult 是停止的结果。
type WorkerStopResult struct {
	Outcome string // stopped | already-stopped | failed
	Signal  string
	Message string
}

// WorkerRuntime 是 provider 注入的运行时。
type WorkerRuntime interface {
	Start(input WorkerStartInput) (WorkerRuntimeHandle, error)
	// Interrupt 可选：不实现时 core 记为 method=none / outcome=unsupported。
	Interrupt(input WorkerInterruptInput) (WorkerInterruptResult, bool, error)
	// Stop 可选。
	Stop(input WorkerStopInput) (WorkerStopResult, bool, error)
}

// =============================================================================
// spawn
// =============================================================================

// SpawnWorkerInput 是通过 runtime 启动 worker 的输入。
type SpawnWorkerInput struct {
	Address
	By           string
	WorkerID     string
	Provider     string
	Agent        string
	SystemPrompt string
	Model        string
	Resume       string
	InboxPolicy  InboxPolicy
	TimeoutMs    float64
	Cwd          string
	Meta         map[string]any
}

// SpawnWorker 通过注入的 runtime 启动 worker：让 runtime 起进程，然后由 core
// 落盘那条持久的 `spawned`（带上 runtime 元数据与选中的收件箱策略），最后
// 返回投影出的 WorkerState。
//
// 「进程归 runtime、事件归 core」这个切分是为了让 `spawned` 永远只可能由
// 一个地方写出。若两边都写，重放日志时就会出现两条 seq 相邻的 spawned。
func SpawnWorker(input SpawnWorkerInput, runtime WorkerRuntime) (WorkerState, error) {
	ref, err := input.Address.Resolve()
	if err != nil {
		return WorkerState{}, err
	}
	handle, err := runtime.Start(WorkerStartInput{
		Channel:      ref,
		WorkerID:     input.WorkerID,
		Cwd:          input.Cwd,
		SystemPrompt: input.SystemPrompt,
		Model:        input.Model,
		Resume:       input.Resume,
	})
	if err != nil {
		return WorkerState{}, err
	}

	policy := input.InboxPolicy
	if policy == "" {
		policy = DefaultInboxPolicy
	}
	p := NewPartial(KindSpawned, input.By)
	p["as"] = input.WorkerID
	p["inboxPolicy"] = string(policy)
	provider := input.Provider
	if provider == "" {
		provider = handle.Provider
	}
	if provider != "" {
		p["provider"] = provider
	}
	if handle.Pid != 0 {
		p["pid"] = handle.Pid
	}
	if input.Agent != "" {
		p["agent"] = input.Agent
	}
	if input.Meta != nil {
		p["meta"] = input.Meta
	}
	if _, err := AppendEvent(ref, p); err != nil {
		return WorkerState{}, err
	}

	events, err := ReadEvents(ref, nil)
	if err != nil {
		return WorkerState{}, err
	}
	reg := ReduceWorkerRegistry(events, &ref)
	if state, ok := reg.FindWorker(input.WorkerID); ok {
		return state, nil
	}
	// 理论上不可能——刚刚才落盘了 spawned。
	return WorkerState{}, fmt.Errorf("spawnWorker: worker '%s' missing from registry after spawn", input.WorkerID)
}

// =============================================================================
// interrupt
// =============================================================================

// InterruptWorkerInput 是打断一个 worker 的输入。
type InterruptWorkerInput struct {
	Address
	Mutation
	WorkerID string
	Message  string
	Reason   InterruptReason
}

// InterruptDelivery 描述打断最终落在哪里。
type InterruptDelivery string

const (
	InterruptDeliveryCurrentTurn InterruptDelivery = "interrupted-current-turn"
	InterruptDeliveryNoActive    InterruptDelivery = "no-active-turn"
	InterruptDeliveryTerminal    InterruptDelivery = "worker-terminal"
	InterruptDeliveryUnknown     InterruptDelivery = "worker-unknown"
)

// InterruptWorkerResult 是打断的返回。
type InterruptWorkerResult struct {
	// Event 是最后一条落盘的持久事件：尝试过就是 `interrupted`，否则是
	// `interrupt_requested`。
	Event       Event
	Interrupted bool
	Delivery    InterruptDelivery
}

// RequestInterrupt 只落盘一条 `interrupt_requested`，不碰任何运行时。
//
// 这条命令被刻意做成「纯声明」：请求打断的人（往往是另一个 Agent）与真正
// 持有 worker 进程的人可能不在同一台机器上，把意图写进日志让后者自己去看，
// 比要求双方建立一条直接的控制通道要可靠得多。
func RequestInterrupt(input InterruptWorkerInput) (Event, error) {
	ref, err := input.Address.Resolve()
	if err != nil {
		return nil, err
	}
	p := NewPartial(KindInterruptRequested, input.Mutation.By)
	p["worker"] = input.WorkerID
	if input.Reason != "" {
		p["reason"] = string(input.Reason)
	}
	if input.Message != "" {
		p["message"] = input.Message
	}
	input.Mutation.applyTo(p)
	return AppendEvent(ref, p)
}

// InterruptWorker 是编排式的打断：先落盘 `interrupt_requested`，再让注入的
// runtime 去真的打断，最后落盘 `interrupted`（带上 runtime 报的 method /
// outcome）。
//
// worker 在持久注册表里不存在或已是终态时**跳过** runtime 调用与
// `interrupted` 事件：对一个已经死掉的进程发信号，只会让日志多一条无法兑现
// 的承诺。
func InterruptWorker(input InterruptWorkerInput, runtime WorkerRuntime) (InterruptWorkerResult, error) {
	ref, err := input.Address.Resolve()
	if err != nil {
		return InterruptWorkerResult{}, err
	}
	events, err := ReadEvents(ref, nil)
	if err != nil {
		return InterruptWorkerResult{}, err
	}
	reg := ReduceWorkerRegistry(events, &ref)
	worker, found := reg.FindWorker(input.WorkerID)

	p := NewPartial(KindInterruptRequested, input.Mutation.By)
	p["worker"] = input.WorkerID
	if found && worker.ActiveTurnID != nil {
		p["turnId"] = *worker.ActiveTurnID
	}
	if input.Reason != "" {
		p["reason"] = string(input.Reason)
	}
	if input.Message != "" {
		p["message"] = input.Message
	}
	input.Mutation.applyTo(p)
	requestEvent, err := AppendEvent(ref, p)
	if err != nil {
		return InterruptWorkerResult{}, err
	}
	if !found {
		return InterruptWorkerResult{Event: requestEvent, Delivery: InterruptDeliveryUnknown}, nil
	}
	if worker.Terminal {
		return InterruptWorkerResult{Event: requestEvent, Delivery: InterruptDeliveryTerminal}, nil
	}

	in := WorkerInterruptInput{WorkerID: input.WorkerID, Reason: input.Reason, Message: input.Message}
	if worker.ActiveTurnID != nil {
		in.TurnID = *worker.ActiveTurnID
	}
	var result WorkerInterruptResult
	if runtime != nil {
		if r, ok, err := runtime.Interrupt(in); err != nil {
			return InterruptWorkerResult{}, err
		} else if ok {
			result = r
		}
	}
	if result.Method == "" {
		result.Method = InterruptMethodNone
		result.Outcome = InterruptOutcomeUnsupported
	}

	turnID := ""
	if worker.ActiveTurnID != nil {
		turnID = *worker.ActiveTurnID
	}
	p2 := NewPartial(KindInterrupted, input.Mutation.By)
	p2["worker"] = input.WorkerID
	p2["method"] = string(result.Method)
	p2["outcome"] = string(result.Outcome)
	if turnID != "" {
		p2["turnId"] = turnID
	}
	if input.Reason != "" {
		p2["reason"] = string(input.Reason)
	}
	if result.Message != "" {
		p2["message"] = result.Message
	}
	input.Mutation.applyTo(p2)
	interruptedEvent, err := AppendEvent(ref, p2)
	if err != nil {
		return InterruptWorkerResult{}, err
	}

	delivery := InterruptDeliveryNoActive
	if worker.Activity == ActivityMidTurn {
		delivery = InterruptDeliveryCurrentTurn
	}
	return InterruptWorkerResult{
		Event:       interruptedEvent,
		Interrupted: result.Outcome == InterruptOutcomeInterrupted,
		Delivery:    delivery,
	}, nil
}

// =============================================================================
// list / watch
// =============================================================================

// ListWorkersInput 是列出 worker 的输入。
type ListWorkersInput struct {
	Address
	// IncludeTerminal 为 true 时连 done / error / killed / crashed 一起返回。
	IncludeTerminal bool
}

// ListWorkers 投影出 channel 的持久 worker 注册表。
//
// 这是 CLI 的 list / status、守护进程的 runtime 卡片、以及测试的唯一真相源——
// 不要在任何别处重新解析事件日志。
func ListWorkers(input ListWorkersInput) ([]WorkerState, error) {
	ref, err := input.Address.Resolve()
	if err != nil {
		return nil, err
	}
	events, err := ReadEvents(ref, nil)
	if err != nil {
		return nil, err
	}
	reg := ReduceWorkerRegistry(events, &ref)
	if input.IncludeTerminal {
		return reg.Workers, nil
	}
	out := make([]WorkerState, 0, len(reg.Workers))
	for _, w := range reg.Workers {
		if !w.Terminal {
			out = append(out, w)
		}
	}
	return out, nil
}

// WatchWorkersInput 是观察 worker 注册表的输入。
type WatchWorkersInput struct {
	ListWorkersInput
	SinceSeq *Seq
	Signal   <-chan struct{}
}

// WatchWorkers 观察持久 worker 注册表，每当有 worker 相关事件落盘就交出一份
// 新快照。第一次交出的是当前快照。
func WatchWorkers(input WatchWorkersInput, emit func([]WorkerState) bool) error {
	ref, err := input.Address.Resolve()
	if err != nil {
		return err
	}
	events, err := ReadEvents(ref, nil)
	if err != nil {
		return err
	}
	snapshot := func() []WorkerState {
		reg := ReduceWorkerRegistry(events, &ref)
		if input.IncludeTerminal {
			return reg.Workers
		}
		out := make([]WorkerState, 0, len(reg.Workers))
		for _, w := range reg.Workers {
			if !w.Terminal {
				out = append(out, w)
			}
		}
		return out
	}
	if !emit(snapshot()) {
		return nil
	}

	last := Seq(0)
	if len(events) > 0 {
		last = events[len(events)-1].SeqOr0()
	}
	since := last
	if input.SinceSeq != nil {
		since = *input.SinceSeq
	}
	return WatchEvents(ref, EventFilter{IncludeNonMeaningful: true}, WatchOptions{
		SinceSeq: &since,
		Signal:   input.Signal,
	}, func(ev Event) bool {
		events = append(events, ev)
		return emit(snapshot())
	})
}

// =============================================================================
// 宿主机本地观察（非持久真相）
// =============================================================================

// WorkerRuntimeObservation 是对一个 worker 的宿主机本地观察。
//
// 这不是 channel 的持久真相——`ReduceWorkerRegistry` 绝不能读 pid 文件。它
// 只在**拥有 supervisor 文件的那台机器**上有效。
type WorkerRuntimeObservation struct {
	WorkerID        string `json:"workerId"`
	Pid             *int   `json:"pid,omitempty"`
	WorkerPid       *int   `json:"workerPid,omitempty"`
	SupervisorAlive *bool  `json:"supervisorAlive,omitempty"`
	WorkerAlive     *bool  `json:"workerAlive,omitempty"`
	ObservedAt      string `json:"observedAt"`
	Source          string `json:"source"`
}

// ProbeWorkerRuntime 读 `<worker>.pid` / `<worker>.worker-pid` 并检查 OS 存活。
func ProbeWorkerRuntime(input Address) ([]WorkerRuntimeObservation, error) {
	ref, err := input.Resolve()
	if err != nil {
		return nil, err
	}
	events, err := ReadEvents(ref, nil)
	if err != nil {
		return nil, err
	}
	reg := ReduceWorkerRegistry(events, &ref)
	observedAt := jscompat.ISOFromTime(time.Now())
	out := make([]WorkerRuntimeObservation, 0, len(reg.Workers))
	for _, w := range reg.Workers {
		obs := WorkerRuntimeObservation{
			WorkerID:   w.WorkerID,
			ObservedAt: observedAt,
			Source:     "local-pid-files",
		}
		if p, err := ref.WorkerFilePath(w.WorkerID, "pid"); err == nil {
			if pid, ok := ReadPidFile(p); ok {
				obs.Pid = &pid
				alive := PidAlive(pid)
				obs.SupervisorAlive = &alive
			}
		}
		if p, err := ref.WorkerFilePath(w.WorkerID, "worker-pid"); err == nil {
			if pid, ok := ReadPidFile(p); ok {
				obs.WorkerPid = &pid
				alive := PidAlive(pid)
				obs.WorkerAlive = &alive
			}
		}
		out = append(out, obs)
	}
	return out, nil
}

// ReconcileWorkerLivenessInput 是对账的输入。
type ReconcileWorkerLivenessInput struct {
	Address
	// Now 注入当前时间，便于测试。
	Now func() time.Time
	// AppendTerminalEvents 为 true 时才真的落盘。默认不改日志。
	AppendTerminalEvents bool
}

// ReconcileWorkerLivenessResult 是对账的结果。
type ReconcileWorkerLivenessResult struct {
	Observations   []WorkerRuntimeObservation
	ProposedEvents []Event
	Appended       []Event
}

// ReconcileWorkerLiveness 把持久 worker 状态与宿主机 pid 文件对账。
//
// 一个「非终态但 supervisor pid 已经没了」的 worker 就是一次没来得及写终态
// 事件的崩溃。默认只报告不写盘——对账常常在只读的诊断路径上跑，静默改写
// 日志会让「我只是看一眼」变成「我改了历史」。
func ReconcileWorkerLiveness(input ReconcileWorkerLivenessInput) (ReconcileWorkerLivenessResult, error) {
	ref, err := input.Address.Resolve()
	if err != nil {
		return ReconcileWorkerLivenessResult{}, err
	}
	events, err := ReadEvents(ref, nil)
	if err != nil {
		return ReconcileWorkerLivenessResult{}, err
	}
	reg := ReduceWorkerRegistry(events, &ref)
	observations, err := ProbeWorkerRuntime(input.Address)
	if err != nil {
		return ReconcileWorkerLivenessResult{}, err
	}
	byID := map[string]WorkerRuntimeObservation{}
	for _, o := range observations {
		byID[o.WorkerID] = o
	}
	now := time.Now()
	if input.Now != nil {
		now = input.Now()
	}
	ts := jscompat.ISOFromTime(now)

	var proposed []Event
	for _, w := range reg.Workers {
		if w.Terminal {
			continue
		}
		obs, ok := byID[w.WorkerID]
		if !ok || obs.SupervisorAlive == nil || *obs.SupervisorAlive {
			continue
		}
		proposed = append(proposed, Event{
			"seq":         0,
			"ts":          ts,
			"kind":        string(KindError),
			"by":          "supervisor:" + w.WorkerID,
			"worker":      w.WorkerID,
			"message":     "supervisor process not alive (reconciled)",
			"synthesized": true,
		})
	}

	result := ReconcileWorkerLivenessResult{Observations: observations, ProposedEvents: proposed}
	if input.AppendTerminalEvents {
		for _, ev := range proposed {
			partial := Partial{}
			for k, v := range ev {
				if k == "seq" || k == "ts" {
					continue
				}
				partial[k] = v
			}
			appended, err := AppendEvent(ref, partial)
			if err != nil {
				return result, err
			}
			result.Appended = append(result.Appended, appended)
		}
	}
	return result, nil
}

// =============================================================================
// worker 收件箱
// =============================================================================

// WorkerInboxErrorCode 是收件箱错误码。
type WorkerInboxErrorCode string

const (
	WorkerInboxNotFound   WorkerInboxErrorCode = "WORKER_INBOX_WORKER_NOT_FOUND"
	WorkerInboxTerminated WorkerInboxErrorCode = "WORKER_INBOX_WORKER_TERMINAL"
)

// WorkerInboxError 是收件箱错误。
type WorkerInboxError struct {
	Code     WorkerInboxErrorCode
	Channel  string
	WorkerID string
	Message  string
}

func (e *WorkerInboxError) Error() string {
	if e.Message != "" {
		return e.Message
	}
	switch e.Code {
	case WorkerInboxNotFound:
		return fmt.Sprintf("Worker '%s' not found in channel '%s'", e.WorkerID, e.Channel)
	case WorkerInboxTerminated:
		return fmt.Sprintf("Worker '%s' in channel '%s' is terminal", e.WorkerID, e.Channel)
	}
	return "worker inbox error"
}

// WorkerInboxMessage 是收件箱里的一条消息。
type WorkerInboxMessage struct {
	WorkerID string
	Event    Event
	Seq      Seq
	Cursor   Seq
}

// ReadWorkerInboxInput 是读收件箱的输入。
type ReadWorkerInboxInput struct {
	Address
	WorkerID        string
	AfterSeq        Seq
	Limit           *int
	IncludeTerminal bool
}

// ReadWorkerInbox 读一个 worker 的持久收件箱。
//
// 过滤用的策略取的是该 worker **最新** 的 inboxPolicy：策略是在 spawned 事件
// 里记录的，而 spawned 本身就在日志里，所以「读一遍日志就知道该怎么投递」。
func ReadWorkerInbox(input ReadWorkerInboxInput) ([]WorkerInboxMessage, error) {
	ref, err := input.Address.Resolve()
	if err != nil {
		return nil, err
	}
	events, err := ReadEvents(ref, nil)
	if err != nil {
		return nil, err
	}
	reg := ReduceWorkerRegistry(events, &ref)
	worker, found := reg.FindWorker(input.WorkerID)
	if !found {
		return nil, &WorkerInboxError{Code: WorkerInboxNotFound, Channel: input.Channel, WorkerID: input.WorkerID}
	}
	if worker.Terminal && !input.IncludeTerminal {
		return nil, &WorkerInboxError{Code: WorkerInboxTerminated, Channel: input.Channel, WorkerID: input.WorkerID}
	}
	if input.Limit != nil {
		if *input.Limit < 0 || float64(*input.Limit) != float64(int(*input.Limit)) {
			return nil, fmt.Errorf("readWorkerInbox: limit must be a non-negative integer")
		}
		if *input.Limit == 0 {
			return nil, nil
		}
	}

	var out []WorkerInboxMessage
	for _, ev := range events {
		if ev.SeqOr0() <= input.AfterSeq {
			continue
		}
		if !MatchesInboxPolicy(ev, input.WorkerID, worker.InboxPolicy) {
			continue
		}
		out = append(out, WorkerInboxMessage{
			WorkerID: input.WorkerID,
			Event:    ev,
			Seq:      ev.SeqOr0(),
			Cursor:   ev.SeqOr0(),
		})
		if input.Limit != nil && len(out) >= *input.Limit {
			break
		}
	}
	return out, nil
}

// WatchWorkerInboxInput 是观察收件箱的输入。
type WatchWorkerInboxInput struct {
	Address
	WorkerID  string
	SinceSeq  *Seq
	FromStart bool
	Signal    <-chan struct{}
}

// WatchWorkerInbox 观察一个 worker 未来的收件箱消息。
//
// 遇到该 worker 的终态事件就结束——不跨过终态去看同 id 的下一次 respawn。
// 「同一个名字重新起来」在语义上是另一个 worker，把两代的收件箱混在一条流
// 里会让调用方以为旧消息还有效。
func WatchWorkerInbox(input WatchWorkerInboxInput, emit func(WorkerInboxMessage) bool) error {
	ref, err := input.Address.Resolve()
	if err != nil {
		return err
	}
	events, err := ReadEvents(ref, nil)
	if err != nil {
		return err
	}
	reg := ReduceWorkerRegistry(events, &ref)
	worker, found := reg.FindWorker(input.WorkerID)
	if !found {
		return &WorkerInboxError{Code: WorkerInboxNotFound, Channel: input.Channel, WorkerID: input.WorkerID}
	}
	if worker.Terminal {
		return &WorkerInboxError{Code: WorkerInboxTerminated, Channel: input.Channel, WorkerID: input.WorkerID}
	}
	policy := worker.InboxPolicy

	last := Seq(0)
	if len(events) > 0 {
		last = events[len(events)-1].SeqOr0()
	}
	floor := findGenerationFloorSeq(events, input.WorkerID)
	since := last
	switch {
	case input.FromStart:
		since = floor
	case input.SinceSeq != nil:
		since = *input.SinceSeq
		if floor > since {
			since = floor
		}
	}

	return WatchEvents(ref, EventFilter{IncludeNonMeaningful: true}, WatchOptions{
		SinceSeq: &since,
		Signal:   input.Signal,
	}, func(ev Event) bool {
		if isTerminalForWorker(ev, input.WorkerID) {
			return false
		}
		if !MatchesInboxPolicy(ev, input.WorkerID, policy) {
			return true
		}
		return emit(WorkerInboxMessage{
			WorkerID: input.WorkerID,
			Event:    ev,
			Seq:      ev.SeqOr0(),
			Cursor:   ev.SeqOr0(),
		})
	})
}

// isTerminalForWorker 判断这条事件是不是「该 worker 的终态」。
//
// `error` 只有在 synthesized 或来自 supervisor 时才算终态——一个 worker 自己
// 报的可恢复错误（比如工具调用失败）不该让收件箱流断掉。
func isTerminalForWorker(ev Event, workerID string) bool {
	switch ev.Kind() {
	case KindKilled:
		return resolveWorkerID(ev) == workerID
	case KindDone:
		if !ev.Bool("synthesized") {
			return false
		}
		return resolveWorkerID(ev) == workerID
	case KindError:
		if !ev.Bool("synthesized") && !strings.HasPrefix(ev.By(), "supervisor:") {
			return false
		}
		return resolveWorkerID(ev) == workerID
	}
	return false
}

// findGenerationFloorSeq 算出「当前这一代 worker 的起点」。
//
// 最后一次终态之后那次 spawned 之前的事件，都属于上一代，不该被这一代的
// 收件箱看到。
func findGenerationFloorSeq(events []Event, workerID string) Seq {
	var lastTerminal, floor Seq
	for _, ev := range events {
		if isTerminalForWorker(ev, workerID) {
			lastTerminal = ev.SeqOr0()
			continue
		}
		if isSpawnedForWorker(ev, workerID) {
			floor = lastTerminal
		}
	}
	return floor
}

func isSpawnedForWorker(ev Event, workerID string) bool {
	return ev.Kind() == KindSpawned && ev.Str("as") == workerID
}

// resolveWorkerID 从事件里取 worker id：显式字段优先，否则从 `by` 上剥掉
// `supervisor:` 前缀。
func resolveWorkerID(ev Event) string {
	if v, ok := ev.StrOK("worker"); ok && v != "" {
		return v
	}
	if v, ok := ev.StrOK("as"); ok && v != "" {
		return v
	}
	return strings.TrimPrefix(ev.By(), "supervisor:")
}
