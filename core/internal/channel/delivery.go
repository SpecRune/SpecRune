package channel

// =============================================================================
// 收件箱策略
// =============================================================================

// ToList 把事件的 `to` 归一化成数组（缺失即空数组）。
func ToList(ev Event) []string { return ev.Targets() }

// MatchesInboxPolicy 判断一条事件是否应当投进某个 worker 的收件箱。
//
// 这是「一条消息算不算这个 worker 的待办」的唯一真相来源，被 worker 注册表
// 投影、投递校验与 supervisor 的收件箱 watcher 共用。三处各写一遍的话，
// 「待办数」与「实际会看到的条数」迟早会对不上。
//
//   - explicitOnly：只有 `to` 指向该 worker 才投。
//   - broadcastAndExplicit：额外投递广播消息（没有 `to` 的）。
//
// worker 永远不消费自己发出的消息——否则「派活给自己」会变成一个自我维持
// 的循环。
func MatchesInboxPolicy(ev Event, workerID string, policy InboxPolicy) bool {
	if ev.Kind() != KindMessage {
		return false
	}
	if ev.By() == workerID {
		return false
	}
	targets := ToList(ev)
	if len(targets) > 0 {
		return containsString(targets, workerID)
	}
	// 广播（没有 to）。
	return policy == PolicyBroadcastAndExplicit
}

// =============================================================================
// 投递校验
// =============================================================================

// DeliveryMode 是定向 sendMessage 的校验模式。
type DeliveryMode string

const (
	// DeliveryAppendOnly 是默认行为：追加消息，永不发信号。
	// 保留「先派活后起进程」这种预约式用法。
	DeliveryAppendOnly DeliveryMode = "appendOnly"
	// DeliveryRequireKnownWorker 对**从未存在于**worker 注册表里的目标发
	// undeliverable。
	DeliveryRequireKnownWorker DeliveryMode = "requireKnownWorker"
	// DeliveryRequireRunningWorker 对未知或已终止的目标发 undeliverable。
	DeliveryRequireRunningWorker DeliveryMode = "requireRunningWorker"
)

// DeliveryModes 是全部合法取值。
var DeliveryModes = []DeliveryMode{
	DeliveryAppendOnly, DeliveryRequireKnownWorker, DeliveryRequireRunningWorker,
}

// ParseDeliveryMode 解析投递模式。空输入返回空。
func ParseDeliveryMode(v string) (DeliveryMode, error) {
	if v == "" {
		return "", nil
	}
	for _, m := range DeliveryModes {
		if m == DeliveryMode(v) {
			return m, nil
		}
	}
	return "", errInvalidDeliveryMode(v)
}

func errInvalidDeliveryMode(v string) error {
	return &unknownValueError{what: "delivery mode", got: v, allowed: deliveryModeNames()}
}

func deliveryModeNames() []string {
	out := make([]string, len(DeliveryModes))
	for i, m := range DeliveryModes {
		out[i] = string(m)
	}
	return out
}

// UndeliverableTarget 是一个投递失败的目标。
type UndeliverableTarget struct {
	TargetWorker string
	Reason       string // "worker-terminal" | "worker-unknown"
}

// 投递失败的原因码。
const (
	ReasonWorkerTerminal = "worker-terminal"
	ReasonWorkerUnknown  = "worker-unknown"
)

// ClassifyDelivery 分类出哪些定向目标收不到这条消息。
//
// 纯函数——只看持久化的 worker 注册表，绝不去问操作系统的进程是否还在。
// 「进程还在不在」与「这个 worker 在事件流里是否已终止」是两个独立的问题，
// 把它们混在一起会让一次 pid 复用把已终止的 worker 判成活的。
//
// appendOnly 永远返回空列表；广播（没有目标）永远不产生投递失败信号。
func ClassifyDelivery(reg WorkerRegistry, targets []string, mode DeliveryMode) []UndeliverableTarget {
	if mode == DeliveryAppendOnly || len(targets) == 0 {
		return nil
	}
	byID := make(map[string]WorkerState, len(reg.Workers))
	for _, w := range reg.Workers {
		byID[w.WorkerID] = w
	}
	var failed []UndeliverableTarget
	for _, target := range targets {
		worker, ok := byID[target]
		if !ok {
			failed = append(failed, UndeliverableTarget{TargetWorker: target, Reason: ReasonWorkerUnknown})
			continue
		}
		if mode == DeliveryRequireRunningWorker && worker.Terminal {
			failed = append(failed, UndeliverableTarget{TargetWorker: target, Reason: ReasonWorkerTerminal})
		}
	}
	return failed
}

// unknownValueError 是「枚举值非法」的统一错误形状，好让所有解析器的文案
// 都长一样（`invalid X 'v'. Must be one of: a, b`）。
type unknownValueError struct {
	what    string
	got     string
	allowed []string
}

func (e *unknownValueError) Error() string {
	out := "Invalid " + e.what + " '" + e.got + "'. Must be one of: "
	for i, a := range e.allowed {
		if i > 0 {
			out += ", "
		}
		out += a
	}
	return out
}
