package specrune

// 只查仍然看得见的因果链。beginSeq 落在 first 之前表示原请求已裁掉，
// 不能仅凭它缺席拒绝合法后缀，也不能放过仍可核对的矛盾。
func (w *WorkflowWindow) validLinks() bool {
	operations := map[[2]string]uint64{}
	reviews := map[[2]string]uint64{}
	ended := map[uint64]bool{}
	stopped := map[string]uint64{}
	closed := map[string]uint64{}
	current := map[string]string{}
	for i, e := range w.Events {
		switch e.Kind {
		case "cancel", "archive":
			closed[e.Generation] = e.Seq
		case "stop":
			stopped[e.Session] = e.Seq
		case "begin", "end", "review":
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
			if n >= e.Seq || ended[n] || stopped[e.Session] >= n || closed[e.Generation] >= n {
				return false
			}
			// 无绑定请求可能恰好执行 task start，允许其在原作用域闭合。
			if run := current[e.Session]; e.TaskRef != "" && run != "" && run != e.Run {
				return false
			}
			if n >= w.First {
				p := w.Events[n-w.First]
				if p.Kind != "begin" || !p.ExpiresAt.After(e.At) || !p.sameAttempt(e) {
					return false
				}
			}
			ended[n] = true
			if e.Outcome == "revoked" {
				stopped[e.Session] = e.Seq
			}
		case "review":
			// 账本结论和成功的 end 总是同一次原子替换中的相邻事件。
			if e.BeginSeq >= e.Seq-1 {
				return false
			}
			if i > 0 {
				p := w.Events[i-1]
				if p.Kind != "end" || p.Outcome != "succeeded" || p.BeginSeq != e.BeginSeq || !p.At.Equal(e.At) || !p.sameAttempt(e) {
					return false
				}
			}
			ended[e.BeginSeq] = true
		}
		if e.Session != "" && (e.Kind != "end" || e.TaskRef != "") {
			current[e.Session] = e.Run
		}
	}
	return true
}

func (e WorkflowEvent) sameAttempt(other WorkflowEvent) bool {
	return e.Host == other.Host && e.Session == other.Session && e.Run == other.Run &&
		e.TaskRef == other.TaskRef && e.Generation == other.Generation &&
		e.Operation == other.Operation && e.Action == other.Action &&
		e.Step == other.Step && e.Attempt == other.Attempt
}
