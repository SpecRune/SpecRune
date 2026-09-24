package channel

import (
	"sort"

	"specrune/internal/jscompat"
)

// =============================================================================
// thread 投影
// =============================================================================

// ThreadState 是一个话题的当前状态。
type ThreadState struct {
	Thread      string
	Title       *string
	Status      string
	Labels      []string
	Assignees   []string
	Description *string
	Context     []ContextEntry
	Summary     *string
	OpenedAt    *string
	UpdatedAt   *string
	LastSeq     Seq
	Comments    int
	// Aliases 是 rename 之前用过的键。按旧键来查历史的消费方靠它把
	// rename 之前的发言也捞出来。
	Aliases []string
}

// MarshalJSON 按上游的字段顺序与存在性输出。
func (t ThreadState) MarshalJSON() ([]byte, error) {
	o := newOrderedObject()
	o.Set("thread", t.Thread)
	if t.Title != nil {
		o.Set("title", *t.Title)
	}
	o.Set("status", t.Status)
	o.Set("labels", orEmptyStrings(t.Labels))
	o.Set("assignees", orEmptyStrings(t.Assignees))
	if t.Description != nil {
		o.Set("description", *t.Description)
	}
	if t.Context != nil {
		o.Set("context", t.Context)
	}
	if t.Summary != nil {
		o.Set("summary", *t.Summary)
	}
	if t.OpenedAt != nil {
		o.Set("openedAt", *t.OpenedAt)
	}
	if t.UpdatedAt != nil {
		o.Set("updatedAt", *t.UpdatedAt)
	}
	o.Set("lastSeq", t.LastSeq)
	o.Set("comments", t.Comments)
	o.Set("aliases", orEmptyStrings(t.Aliases))
	return o.Bytes(), nil
}

func orEmptyStrings(in []string) []string {
	if in == nil {
		return []string{}
	}
	return in
}

// ThreadAliasResolver 把任意（当前的或历史的）thread 键解析成当前的规范键。
type ThreadAliasResolver struct {
	// aliasToCurrent 是「任意历史键 → 当前键」，链已压平。
	aliasToCurrent map[string]string
	// aliasesByCurrent 是反向索引：当前键 → 历史别名集合（不含自身）。
	aliasesByCurrent map[string]map[string]bool
}

// BuildThreadAliasResolver 在事件流上解析 thread 别名。
//
// 之所以要单独走一遍：rename 是一条普通事件，而**在它之前**发生的评论属于
// 旧键。如果只在「遇到 rename 时改写状态对象」，那些评论会留在旧键的桶里
// 永远查不到。
func BuildThreadAliasResolver(events []Event) *ThreadAliasResolver {
	r := &ThreadAliasResolver{
		aliasToCurrent:   map[string]string{},
		aliasesByCurrent: map[string]map[string]bool{},
	}

	// currentFor 每次调用都从当前的表状态重新压链。链只有在同一键被改名
	// 多次时才可能出现，而那时中间键也是别名——所以压平是必要的，而不是
	// 干净起见。
	currentFor := func(key string) string {
		cur := key
		if next, ok := r.aliasToCurrent[key]; ok {
			cur = next
		}
		seen := map[string]bool{}
		for {
			next, ok := r.aliasToCurrent[cur]
			if !ok || seen[cur] {
				return cur
			}
			seen[cur] = true
			cur = next
		}
	}

	for _, ev := range events {
		if !IsThreadEvent(ev) || ev.Str("action") != string(ThreadRename) {
			continue
		}
		newKeyRaw, ok := ev.StrOK("newThread")
		newKey := ""
		if ok {
			newKey = trimThreadKey(newKeyRaw)
		}
		oldKey := ev.Str("thread")
		if newKey == "" || oldKey == "" || newKey == oldKey {
			continue
		}

		oldCurrent := currentFor(oldKey)
		targetCurrent := currentFor(newKey)
		if oldCurrent == targetCurrent {
			continue
		}

		// 把以 oldCurrent 为根的整组别名搬到 targetCurrent 上。
		moving := r.aliasesByCurrent[oldCurrent]
		if moving == nil {
			moving = map[string]bool{}
		}
		moving[oldCurrent] = true
		delete(r.aliasesByCurrent, oldCurrent)

		target := r.aliasesByCurrent[targetCurrent]
		if target == nil {
			target = map[string]bool{}
		}
		for alias := range moving {
			if alias != targetCurrent {
				target[alias] = true
			}
			r.aliasToCurrent[alias] = targetCurrent
		}
		r.aliasesByCurrent[targetCurrent] = target
	}
	return r
}

// Resolve 把键解析成当前规范键。
func (r *ThreadAliasResolver) Resolve(key string) string {
	cur := key
	if next, ok := r.aliasToCurrent[key]; ok {
		cur = next
	}
	seen := map[string]bool{}
	for {
		next, ok := r.aliasToCurrent[cur]
		if !ok || seen[cur] {
			return cur
		}
		seen[cur] = true
		cur = next
	}
}

// AliasesFor 返回某个当前键的历史别名（不含自身，排序后）。
func (r *ThreadAliasResolver) AliasesFor(currentKey string) []string {
	set := r.aliasesByCurrent[currentKey]
	if len(set) == 0 {
		return []string{}
	}
	out := make([]string, 0, len(set))
	for alias := range set {
		out = append(out, alias)
	}
	sortStrings(out)
	return out
}

func trimThreadKey(s string) string {
	return trimJS(s)
}

// ReduceThreads 从事件流投影出全部话题状态，按 updatedAt 倒序。
func ReduceThreads(events []Event) []ThreadState {
	resolver := BuildThreadAliasResolver(events)

	type internal struct {
		ThreadState
		contextMap map[string]ContextEntry
	}
	states := map[string]*internal{}

	ensure := func(key string, seq Seq) *internal {
		if s, ok := states[key]; ok {
			return s
		}
		s := &internal{
			ThreadState: ThreadState{
				Thread:    key,
				Status:    "open",
				Labels:    []string{},
				Assignees: []string{},
				LastSeq:   seq,
				Aliases:   []string{},
			},
			contextMap: map[string]ContextEntry{},
		}
		states[key] = s
		return s
	}

	for _, ev := range events {
		if IsThreadEvent(ev) {
			current := resolver.Resolve(ev.Str("thread"))
			s := ensure(current, ev.SeqOr0())
			if ts, ok := ev.StrOK("ts"); ok {
				v := ts
				s.UpdatedAt = &v
				if s.OpenedAt == nil {
					s.OpenedAt = &v
				}
			}
			s.LastSeq = ev.SeqOr0()
			applyThreadAction(&s.ThreadState, s.contextMap, ev)
			continue
		}

		if IsContextEvent(ev) && ev.Str("target") == string(TargetThread) && ev.Str("thread") != "" {
			current := resolver.Resolve(ev.Str("thread"))
			s, ok := states[current]
			if !ok {
				continue
			}
			entries := ev.Entries("context")
			if entries == nil {
				continue
			}
			switch ev.Str("action") {
			case string(ContextAdd):
				for _, entry := range entries {
					s.contextMap[entry.Key()] = entry
				}
			case string(ContextDelete):
				for _, entry := range entries {
					delete(s.contextMap, entry.Key())
				}
			}
			if ts, ok := ev.StrOK("ts"); ok {
				v := ts
				s.UpdatedAt = &v
			}
			s.LastSeq = ev.SeqOr0()
			continue
		}
	}

	out := make([]ThreadState, 0, len(states))
	for currentKey, s := range states {
		s.Aliases = resolver.AliasesFor(currentKey)
		if len(s.contextMap) > 0 {
			s.Context = orderedContext(s.contextMap)
		}
		out = append(out, s.ThreadState)
	}
	// 按 updatedAt 倒序；缺时间戳的排在最后。
	sort.SliceStable(out, func(i, j int) bool {
		return compareOptionalDesc(out[i].UpdatedAt, out[j].UpdatedAt) < 0
	})
	return out
}

// applyThreadAction 把一个 thread 事件应用到状态上。
//
// rename 在这里什么也不做——它已经由别名解析器处理掉了。剩下的动作里，
// 只有 `opened` 会整体替换 context，其余都是「有值才覆盖」，因为一条
// `{action:"status"}` 不该把标题清空。
func applyThreadAction(s *ThreadState, contextMap map[string]ContextEntry, ev Event) {
	switch ev.Str("action") {
	case string(ThreadOpened):
		if st, ok := ev.StrOK("status"); ok {
			s.Status = st
		} else {
			s.Status = "open"
		}
		if title, ok := ev.StrOK("title"); ok {
			v := title
			s.Title = &v
		}
		if desc, ok := ev.StrOK("description"); ok {
			v := desc
			s.Description = &v
		}
		initial := ev.Entries("context")
		if initial == nil {
			initial = ev.Entries("linkedContext")
		}
		if initial != nil {
			for k := range contextMap {
				delete(contextMap, k)
			}
			for _, entry := range initial {
				contextMap[entry.Key()] = entry
			}
		}
		if list := ev.List("labels"); list != nil {
			s.Labels = list
		}
		if list := ev.List("assignees"); list != nil {
			s.Assignees = list
		}
	case string(ThreadComment):
		s.Comments++
	case string(ThreadStatus):
		if st, ok := ev.StrOK("status"); ok {
			s.Status = st
		}
	case string(ThreadLabels):
		if list := ev.List("labels"); list != nil {
			s.Labels = list
		}
	case string(ThreadAssignees):
		if list := ev.List("assignees"); list != nil {
			s.Assignees = list
		}
	case string(ThreadSummary):
		if sum, ok := ev.StrOK("summary"); ok {
			v := sum
			s.Summary = &v
		}
	case string(ThreadProcessed):
		if st, ok := ev.StrOK("status"); ok {
			s.Status = st
		} else {
			s.Status = string(ThreadProcessed)
		}
	case string(ThreadRename):
		// 改名由别名解析器处理；这里无事可做。
	}
}

// CollectThreadTimeline 返回属于某个 thread（含其改名前的别名）的时间线
// 事件，按 seq 顺序。包含 thread 事件与指向 thread 的 context 事件。
func CollectThreadTimeline(events []Event, threadKey string) []Event {
	resolver := BuildThreadAliasResolver(events)
	current := resolver.Resolve(threadKey)
	aliases := map[string]bool{current: true}
	for _, alias := range resolver.AliasesFor(current) {
		aliases[alias] = true
	}

	var out []Event
	for _, ev := range events {
		if IsThreadEvent(ev) {
			if aliases[ev.Str("thread")] {
				out = append(out, ev)
			}
			continue
		}
		if IsContextEvent(ev) && ev.Str("target") == string(TargetThread) && ev.Str("thread") != "" {
			if aliases[ev.Str("thread")] {
				out = append(out, ev)
			}
		}
	}
	return out
}

// compareOptionalDesc 比较两个可选时间戳，倒序（a 更新时返回负）。
func compareOptionalDesc(a, b *string) int {
	av, bv := "", ""
	if a != nil {
		av = *a
	}
	if b != nil {
		bv = *b
	}
	return -jscompat.LocaleCompare(av, bv)
}
