package channel

import (
	"sort"
	"strings"

	"specrune/internal/jscompat"
)

// =============================================================================
// worker 投影
// =============================================================================

// WorkerLifecycle 是 worker 的进程生命周期。
//
// 它与 WorkerActivity 是**两件事**：lifecycle 回答「这个进程活过没有、怎么
// 结束的」，activity 回答「它现在正在跑一轮吗」。把它们合成一个枚举会让
// 「已经退出但最后一轮被中断」这种状态无处安放。
type WorkerLifecycle string

const (
	LifecycleStarting WorkerLifecycle = "starting"
	LifecycleRunning  WorkerLifecycle = "running"
	LifecycleDone     WorkerLifecycle = "done"
	LifecycleError    WorkerLifecycle = "error"
	LifecycleKilled   WorkerLifecycle = "killed"
	LifecycleCrashed  WorkerLifecycle = "crashed"
)

// TerminalLifecycles 是「不会再有下一轮」的生命周期。
var TerminalLifecycles = map[WorkerLifecycle]bool{
	LifecycleDone:    true,
	LifecycleError:   true,
	LifecycleKilled:  true,
	LifecycleCrashed: true,
}

// IsTerminalLifecycle 判断是否是终态。
func IsTerminalLifecycle(l WorkerLifecycle) bool { return TerminalLifecycles[l] }

// WorkerActivity 是 worker 的轮次活动。
type WorkerActivity string

const (
	ActivityIdle    WorkerActivity = "idle"
	ActivityMidTurn WorkerActivity = "mid-turn"
)

// WorkerState 是一个 worker 的当前状态，完全由持久化事件投影出来。
type WorkerState struct {
	WorkerID string
	// Channel 是 worker 所属的 channel，由 API 层盖章。
	Channel  *Ref
	Agent    *string
	Provider *string

	Lifecycle WorkerLifecycle
	Terminal  bool
	Activity  WorkerActivity

	ActiveTurnID        *string
	ActiveTurnStartedAt *string

	// PendingMessageCount 是「符合收件箱投递策略、且 seq 大于最近一次
	// `turn_started.inputSeq`」的消息条数。只从持久化事件推导，绝不来自
	// 宿主机本地游标。终态 worker 永远为 0。
	PendingMessageCount int

	InboxPolicy InboxPolicy
	SpawnedAt   *string
	UpdatedAt   string
	StartedBy   *string
	ExitCode    *float64
	Signal      *string
	Reason      *string
	Error       *string
	// IdleSince 是最近一次让 worker 进入 idle 的持久事件时间戳（派发、
	// 轮次结束、被中断）。mid-turn 期间与终态下都没有值。
	IdleSince *string
	// LastSeq 是最后一条应用到该 worker 的事件的 seq。
	LastSeq Seq
}

// MarshalJSON 按上游的字段顺序与存在性输出。
func (w WorkerState) MarshalJSON() ([]byte, error) {
	o := newOrderedObject()
	o.Set("workerId", w.WorkerID)
	if w.Channel != nil {
		o.Set("channel", w.Channel)
	}
	if w.Agent != nil {
		o.Set("agent", *w.Agent)
	}
	if w.Provider != nil {
		o.Set("provider", *w.Provider)
	}
	o.Set("lifecycle", string(w.Lifecycle))
	o.Set("terminal", w.Terminal)
	o.Set("activity", string(w.Activity))
	if w.ActiveTurnID != nil {
		o.Set("activeTurnId", *w.ActiveTurnID)
	}
	if w.ActiveTurnStartedAt != nil {
		o.Set("activeTurnStartedAt", *w.ActiveTurnStartedAt)
	}
	o.Set("pendingMessageCount", w.PendingMessageCount)
	o.Set("inboxPolicy", string(w.InboxPolicy))
	if w.SpawnedAt != nil {
		o.Set("spawnedAt", *w.SpawnedAt)
	}
	o.Set("updatedAt", w.UpdatedAt)
	if w.StartedBy != nil {
		o.Set("startedBy", *w.StartedBy)
	}
	if w.ExitCode != nil {
		o.Set("exitCode", *w.ExitCode)
	}
	if w.Signal != nil {
		o.Set("signal", *w.Signal)
	}
	if w.Reason != nil {
		o.Set("reason", *w.Reason)
	}
	if w.Error != nil {
		o.Set("error", *w.Error)
	}
	if w.IdleSince != nil {
		o.Set("idleSince", *w.IdleSince)
	}
	o.Set("lastSeq", w.LastSeq)
	return o.Bytes(), nil
}

// WorkerRegistry 是全部 worker 的注册表。
type WorkerRegistry struct {
	Workers []WorkerState
}

// workerAcc 是带内部字段的累加器。
type workerAcc struct {
	WorkerState
	// consumedInputSeq 是该 worker 已消费的最大 turn_started.inputSeq。
	consumedInputSeq Seq
}

// IdentifyWorker 解析一条事件指向哪个 worker，以及这个种类是否有资格
// **创建**一个 worker 条目。
//
// 只有 `spawned` 与明确带 worker 标识的终态事件能创建——否则一条 `by`
// 恰好等于某个别名的 message 就会凭空造出一个不存在的 worker，而它还会
// 出现在 `channel workers` 里。
func IdentifyWorker(ev Event) (string, bool, bool) {
	switch ev.Kind() {
	case KindSpawned:
		id := ev.Str("as")
		return id, true, id != ""
	case KindTurnStarted, KindTurnFinished, KindInterruptRequested, KindInterrupted:
		id := ev.Str("worker")
		return id, false, id != ""
	case KindKilled, KindDone, KindError:
		explicit := ev.Str("worker")
		if explicit == "" {
			explicit = ev.Str("as")
		}
		if explicit != "" {
			return explicit, true, true
		}
		by := ev.By()
		if strings.HasPrefix(by, "supervisor:") {
			return by[len("supervisor:"):], true, true
		}
		return by, false, by != ""
	default:
		return "", false, false
	}
}

func blankWorker(id string, ev Event) *workerAcc {
	return &workerAcc{
		WorkerState: WorkerState{
			WorkerID:    id,
			Lifecycle:   LifecycleRunning,
			Terminal:    false,
			Activity:    ActivityIdle,
			InboxPolicy: DefaultInboxPolicy,
			UpdatedAt:   ev.TS(),
			LastSeq:     ev.SeqOr0(),
		},
		consumedInputSeq: 0,
	}
}

// ReduceWorkerRegistry 把持久化事件投影成 worker 注册表。
//
// 纯函数——只有事件日志进入这个投影（没有 pid 文件、没有收件箱游标）。
// 这一点是刻意的：pid 会被复用，游标是宿主本地的；让「某个 worker 还在不在」
// 取决于本机文件，跨机观测同一个 channel 就会得到不同答案。
func ReduceWorkerRegistry(events []Event, channel *Ref) WorkerRegistry {
	acc := map[string]*workerAcc{}
	order := make([]string, 0, 8)

	for _, ev := range events {
		id, canCreate, ok := IdentifyWorker(ev)
		if !ok {
			continue
		}
		w, exists := acc[id]
		if !exists {
			if !canCreate {
				continue
			}
			w = blankWorker(id, ev)
			acc[id] = w
			order = append(order, id)
		}
		w.UpdatedAt = ev.TS()
		w.LastSeq = ev.SeqOr0()

		switch ev.Kind() {
		case KindSpawned:
			w.Lifecycle = LifecycleRunning
			w.Terminal = false
			w.Activity = ActivityIdle
			w.ActiveTurnID = nil
			w.ActiveTurnStartedAt = nil
			w.ExitCode = nil
			w.Signal = nil
			w.Reason = nil
			w.Error = nil
			ts := ev.TS()
			w.SpawnedAt = &ts
			w.IdleSince = &ts
			by := ev.By()
			w.StartedBy = &by
			if v, ok := ev.StrOK("provider"); ok {
				v2 := v
				w.Provider = &v2
			}
			if v, ok := ev.StrOK("agent"); ok {
				v2 := v
				w.Agent = &v2
			}
			// 不校验取值：上游是把字段直接断言成 InboxPolicy，任何字符串都会
			// 被接受。校验发生在 CLI 旗标那一层；在这里额外拒绝会让一份由未来
			// 版本写下的日志（新增了策略取值）在今天读起来变成「没有策略」，
			// 而「没有策略」意味着 explicitOnly——一条广播消息会被静默漏投。
			if v, ok := ev.StrOK("inboxPolicy"); ok {
				w.InboxPolicy = InboxPolicy(v)
			}

		case KindTurnStarted:
			w.Activity = ActivityMidTurn
			if v, ok := ev.StrOK("turnId"); ok {
				v2 := v
				w.ActiveTurnID = &v2
			} else {
				w.ActiveTurnID = nil
			}
			ts := ev.TS()
			w.ActiveTurnStartedAt = &ts
			w.IdleSince = nil
			if n, ok := ev.Num("inputSeq"); ok && n > w.consumedInputSeq {
				w.consumedInputSeq = n
			}

		case KindTurnFinished:
			w.Activity = ActivityIdle
			w.ActiveTurnID = nil
			w.ActiveTurnStartedAt = nil
			ts := ev.TS()
			w.IdleSince = &ts

		case KindInterrupted:
			// 一次中断会终止进行中的轮次。
			w.Activity = ActivityIdle
			w.ActiveTurnID = nil
			w.ActiveTurnStartedAt = nil
			ts := ev.TS()
			w.IdleSince = &ts

		case KindInterruptRequested:
			// 只是持久化的意图，不改生命周期与活动状态——真正生效要等
			// runtime 回一条 `interrupted`。

		case KindDone:
			w.Activity = ActivityIdle
			w.ActiveTurnID = nil
			w.ActiveTurnStartedAt = nil
			if ev.Bool("synthesized") {
				w.Lifecycle = LifecycleDone
				w.Terminal = true
				if n, ok := ev.Num("exit_code"); ok {
					v := n
					w.ExitCode = &v
				}
				w.IdleSince = nil
			} else {
				ts := ev.TS()
				w.IdleSince = &ts
			}

		case KindError:
			w.Activity = ActivityIdle
			w.ActiveTurnID = nil
			w.ActiveTurnStartedAt = nil
			if v, ok := ev.StrOK("message"); ok {
				v2 := v
				w.Error = &v2
			}
			// 只有合成的错误或 supervisor 自己发的错误才算「这个 worker
			// 死了」。worker 自己在轮次里报的一个错只是那一轮失败——它还能
			// 继续跑下一轮，把它标成终态会让后续消息全部投递失败。
			if ev.Bool("synthesized") || strings.HasPrefix(ev.By(), "supervisor:") {
				w.Lifecycle = LifecycleError
				w.Terminal = true
				if n, ok := ev.Num("exit_code"); ok {
					v := n
					w.ExitCode = &v
				}
				if v, ok := ev.StrOK("exit_signal"); ok {
					v2 := v
					w.Signal = &v2
				}
				w.IdleSince = nil
			} else {
				ts := ev.TS()
				w.IdleSince = &ts
			}

		case KindKilled:
			reason := ev.Str("reason")
			if reason == "crash" {
				w.Lifecycle = LifecycleCrashed
			} else {
				w.Lifecycle = LifecycleKilled
			}
			w.Terminal = true
			w.Activity = ActivityIdle
			w.ActiveTurnID = nil
			w.ActiveTurnStartedAt = nil
			w.IdleSince = nil
			if reason != "" {
				v := reason
				w.Reason = &v
			}
			if v, ok := ev.StrOK("signal"); ok {
				v2 := v
				w.Signal = &v2
			}
		}
	}

	// 第二遍：待办消息数只从持久事件算。
	for _, id := range order {
		w := acc[id]
		if w.Terminal {
			w.PendingMessageCount = 0
			continue
		}
		pending := 0
		for _, ev := range events {
			if ev.SeqOr0() <= w.consumedInputSeq {
				continue
			}
			if MatchesInboxPolicy(ev, w.WorkerID, w.InboxPolicy) {
				pending++
			}
		}
		w.PendingMessageCount = pending
	}

	workers := make([]WorkerState, 0, len(order))
	for _, id := range order {
		w := acc[id]
		if channel != nil {
			ref := *channel
			w.Channel = &ref
		}
		workers = append(workers, w.WorkerState)
	}
	sort.SliceStable(workers, func(i, j int) bool {
		return jscompat.LocaleCompare(workers[i].WorkerID, workers[j].WorkerID) < 0
	})
	return WorkerRegistry{Workers: workers}
}

// FindWorker 在注册表里按 id 找 worker。
func (r WorkerRegistry) FindWorker(id string) (WorkerState, bool) {
	for _, w := range r.Workers {
		if w.WorkerID == id {
			return w, true
		}
	}
	return WorkerState{}, false
}

// WorkerIDs 返回注册表里全部 worker id（已排序）。
func (r WorkerRegistry) WorkerIDs() []string {
	out := make([]string, 0, len(r.Workers))
	for _, w := range r.Workers {
		out = append(out, w.WorkerID)
	}
	return out
}
