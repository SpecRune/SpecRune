package channel

// ReduceChannelMetadata 从事件流投影出 channel 元数据。
//
// 这是「一个 channel 长什么样」的唯一真相来源，覆盖：
//   - create 事件里的 type / description / labels / context
//   - create 与 thread 事件上的历史字段 `linkedContext`
//   - 历史取值 `type:"thread"` / `"threads"` **不**升级成 forum，
//     而是投影成 chat，于是 forum/thread 相关 API 会拒绝这批老 channel
//   - `kind:"context", target:"channel"` 的 add/delete
//   - `kind:"channel", action:"title"` 的设置与清除
func ReduceChannelMetadata(events []Event) Metadata {
	typ := TypeChat
	var description *string
	var labels []string
	var title *string
	contextMap := map[string]ContextEntry{}

	addEntries := func(entries []ContextEntry) {
		for _, entry := range entries {
			contextMap[entry.Key()] = entry
		}
	}
	deleteEntries := func(entries []ContextEntry) {
		for _, entry := range entries {
			delete(contextMap, entry.Key())
		}
	}

	for _, ev := range events {
		if IsCreateEvent(ev) {
			typ = normalizeChannelType(ev.Raw("type"))
			if s, ok := ev.StrOK("description"); ok {
				v := s
				description = &v
			}
			if list := ev.List("labels"); list != nil {
				labels = list
			}
			// 初始 context 来自 `context`（新）或历史字段 `linkedContext`。
			// 新条目整体替换既有状态——create 永远是 seq 1。
			initial := ev.Entries("context")
			if initial == nil {
				initial = ev.Entries("linkedContext")
			}
			contextMap = map[string]ContextEntry{}
			addEntries(initial)
			continue
		}

		if IsContextEvent(ev) && ev.Str("target") == string(TargetChannel) {
			entries := ev.Entries("context")
			switch ev.Str("action") {
			case string(ContextAdd):
				addEntries(entries)
			case string(ContextDelete):
				deleteEntries(entries)
			}
			continue
		}

		if IsChannelMetadataEvent(ev) && ev.Str("action") == "title" {
			// 三条分支必须与上游逐条对应，**包括字段缺失这一支**：
			//   非空字符串 → 设置
			//   null 或空串  → 清除
			//   字段缺失 / 数字 / 对象 → 保持原值
			//
			// 「缺失」与「显式 null」在 Go 的 map 里都是 nil，必须靠 Has 区分。
			// 合并两者的后果是 `{action:"title"}`（没带 title 字段）会把标题
			// 清掉——而这个形状恰恰是「只声明动作、值待定」的写法。
			if ev.Has("title") {
				switch next := ev.Raw("title").(type) {
				case string:
					if next != "" {
						v := next
						title = &v
					} else {
						title = nil
					}
				case nil:
					title = nil
				}
			}
			continue
		}
	}

	out := Metadata{Type: typ}
	if title != nil {
		out.Title = title
	}
	if description != nil {
		out.Description = description
	}
	if len(contextMap) > 0 {
		out.Context = orderedContext(contextMap)
	}
	if labels != nil {
		out.Labels = labels
	}
	return out
}

// orderedContext 按插入顺序展开 context。
//
// Go 的 map 迭代是随机的，而 context 的顺序在输出里可见（`channel context list`
// 逐条打印），随机顺序会让同一个 channel 每次打印的次序都不同。这里按 Key
// 排序而不是记录插入顺序：Map 语义下本来就没有稳定顺序，选一个确定的规则
// 比维护一个顺序链表更省事，也比随机顺序更不像 bug。
func orderedContext(m map[string]ContextEntry) []ContextEntry {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sortStrings(keys)
	out := make([]ContextEntry, 0, len(m))
	for _, k := range keys {
		out = append(out, m[k])
	}
	return out
}

// MetadataFromCreateEvent 把单个 create 事件投影成元数据。
//
// 保留这个入口是为了兼容只看第一条事件的调用方；新代码应当对完整事件流
// 调用 ReduceChannelMetadata，这样 context 的增删、标题的设置与清除、
// 以及历史 `linkedContext` 才会被算进去。
func MetadataFromCreateEvent(create Event) Metadata {
	if create == nil || !IsCreateEvent(create) {
		return Metadata{Type: TypeChat}
	}
	return ReduceChannelMetadata([]Event{create})
}

// normalizeChannelType 把事件里的 type 值投影成规范类型。
//
// 历史的 `"thread"` / `"threads"` 被**有意**不升级成 forum——它们退回 chat，
// 于是 forum / thread 相关 API 会拒绝这批改名之前建出来的 channel。这听起来
// 像是在拒绝自己的老数据，但另一条路更糟：把它们当成 forum 的后果是
// 「一个时间线 channel 突然开始按话题分组」，用户看到的是自己的消息换了
// 组织方式。
func normalizeChannelType(value any) Type {
	if s, ok := value.(string); ok && s == string(TypeForum) {
		return TypeForum
	}
	return TypeChat
}
