package channel

// MeaningfulEventKinds 是「普通消费者会关心」的事件种类。
//
// 它存在的意义是让 `channel wait` / `messages` 这类命令默认不被噪音唤醒：
// `progress`、`waiting`、`awake` 是心跳，`supervisor_warning` 是预警，
// `undeliverable` 是一条关于投递的元信息。它们都值得写进日志、也值得在
// 明确要求时看到（`--kind supervisor_warning`），但不该让「等一条消息」的
// 调用提前返回。
var MeaningfulEventKinds = map[EventKind]bool{
	KindCreate:    true,
	KindJoin:      true,
	KindLeave:     true,
	KindMessage:   true,
	KindThread:    true,
	KindContext:   true,
	KindChannel:   true,
	KindSpawned:   true,
	KindKilled:    true,
	KindRespawned: true,
	KindDone:      true,
	KindError:     true,
}

// EventFilter 是事件过滤器。
//
// 可选字段用指针（Thread / Action）而不是「空串即不限制」：上游的判据是
// `!== undefined`，也就是显式传一个空串**是**一道限制（且这道限制什么都
// 匹配不上）。把两者合并会让「显式要求一个不存在的 thread」悄悄退化成
// 「列出全部」。
type EventFilter struct {
	From []string
	// Kind 空切片表示不限种类（上游里 `kind: []` 与 `kind: undefined` 等价）。
	Kind []EventKind
	// To 为空表示不限；特殊值 "exclusive" 表示「只要定向消息」。
	To                   string
	Self                 string
	IncludeProgress      bool
	IncludeNonMeaningful bool
	Thread               *string
	Action               *ThreadAction
}

// MatchesEventFilter 判断一条事件是否通过过滤器。
func MatchesEventFilter(ev Event, f EventFilter) bool {
	// 自己不消费自己的消息。
	if f.Self != "" && ev.By() == f.Self {
		return false
	}

	// 显式的 kind 约束本身就是调用方「我知道我要什么」的信号——它绕过默认
	// 的 meaningful 闸门，好让 `supervisor_warning` 这类非 meaningful 的
	// 种类在明确要求时仍然能匹配上。
	hasExplicitKind := len(f.Kind) > 0

	if !f.IncludeNonMeaningful && !hasExplicitKind && !MeaningfulEventKinds[ev.Kind()] {
		return false
	}
	if !f.IncludeProgress && ev.Kind() == KindProgress {
		return false
	}
	if hasExplicitKind && !containsKind(f.Kind, ev.Kind()) {
		return false
	}

	if f.Thread != nil {
		if !IsThreadEvent(ev) {
			return false
		}
		if ev.Str("thread") != *f.Thread {
			return false
		}
	}

	if f.Action != nil {
		if !IsThreadEvent(ev) {
			return false
		}
		if ev.Str("action") != string(*f.Action) {
			return false
		}
	}

	if len(f.From) > 0 && !containsString(f.From, ev.By()) {
		return false
	}

	if f.To != "" {
		targets := ev.Targets()
		if f.To == "exclusive" {
			if len(targets) == 0 {
				return false
			}
		} else {
			// 广播消息（没有 to）对定向过滤始终可见——这是上游的规则，
			// 也是「订阅某人发给我的消息」该有的行为：广播本来就该被所有人
			// 看到。
			if len(targets) == 0 {
				return true
			}
			if !containsString(targets, f.To) {
				return false
			}
		}
	}

	return true
}

func containsKind(list []EventKind, v EventKind) bool {
	for _, k := range list {
		if k == v {
			return true
		}
	}
	return false
}

func containsString(list []string, v string) bool {
	for _, s := range list {
		if s == v {
			return true
		}
	}
	return false
}

// FilterEvents 返回通过过滤器的事件。
func FilterEvents(events []Event, f EventFilter) []Event {
	out := make([]Event, 0, len(events))
	for _, ev := range events {
		if MatchesEventFilter(ev, f) {
			out = append(out, ev)
		}
	}
	return out
}
