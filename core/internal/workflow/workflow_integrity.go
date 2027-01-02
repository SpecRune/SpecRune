package workflow

// 窗口校验和在途保留使用同一组终止条件。无绑定请求可能恰好
// 执行 task start，允许其在原作用域闭合。
type workflowActivity struct {
	ended   map[uint64]bool
	stopped map[string]uint64
	closed  map[string]uint64
	current map[string]string
}

func newWorkflowActivity() workflowActivity {
	return workflowActivity{map[uint64]bool{}, map[string]uint64{}, map[string]uint64{}, map[string]string{}}
}

func (a workflowActivity) observe(e WorkflowEvent) {
	switch e.Kind {
	case "cancel", "archive":
		a.closed[e.Generation] = e.Seq
	case "stop":
		a.stopped[e.Session] = e.Seq
	case "end", "review":
		a.ended[e.BeginSeq] = true
		if e.Outcome == "revoked" {
			a.stopped[e.Session] = e.Seq
		}
	}
	if e.Session != "" && (e.Kind != "end" || e.TaskRef != "") {
		a.current[e.Session] = e.Run
	}
}

func (a workflowActivity) open(e WorkflowEvent, seq uint64) bool {
	run := a.current[e.Session]
	return !a.ended[seq] && a.stopped[e.Session] < seq && a.closed[e.Generation] < seq &&
		(e.TaskRef == "" || run == "" || run == e.Run)
}

// 只查仍然看得见的因果链。beginSeq 落在 first 之前表示原请求已裁掉，
// 不能仅凭它缺席拒绝合法后缀，也不能放过仍可核对的矛盾。
func (w *WorkflowWindow) validLinks() bool {
	operations := map[[2]string]uint64{}
	reviews := map[[2]string]uint64{}
	activity := newWorkflowActivity()
	for i, e := range w.Events {
		if e.Operation != "" {
			req := e.BeginSeq
			if e.Kind == "begin" {
				req = e.Seq
			}
			key := [2]string{e.Session, e.Operation}
			if old, ok := operations[key]; ok && old != req {
				return false
			}
			operations[key] = req
			if e.Action == "review" {
				for _, ledger := range [...]string{e.Generation, e.TaskRef} {
					key := [2]string{ledger, e.Operation}
					if old, ok := reviews[key]; ok && old != req {
						return false
					}
					reviews[key] = req
				}
			}
		}
		switch e.Kind {
		case "end":
			n := e.BeginSeq
			if n >= e.Seq || !activity.open(e, n) {
				return false
			}
			if n >= w.First {
				p := w.Events[n-w.First]
				if p.Kind != "begin" || !p.ExpiresAt.After(e.At) || !p.SameAttempt(e) {
					return false
				}
			}
		case "review":
			// 账本结论和成功的 end 总是同一次原子替换中的相邻事件。
			if e.BeginSeq >= e.Seq-1 {
				return false
			}
			if i > 0 {
				p := w.Events[i-1]
				if p.Kind != "end" || p.Outcome != "succeeded" || p.BeginSeq != e.BeginSeq || !p.At.Equal(e.At) || !p.SameAttempt(e) {
					return false
				}
			}
		}
		activity.observe(e)
	}
	return true
}

func (e WorkflowEvent) SameAttempt(other WorkflowEvent) bool {
	return e.Host == other.Host && e.Session == other.Session && e.Run == other.Run &&
		e.TaskRef == other.TaskRef && e.Generation == other.Generation &&
		e.Operation == other.Operation && e.Action == other.Action &&
		e.Step == other.Step && e.Attempt == other.Attempt
}
