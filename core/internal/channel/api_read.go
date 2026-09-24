package channel

import "fmt"

// =============================================================================
// 读取
// =============================================================================

// ReadEvents 按地址读取事件。
func (a Address) ReadEvents(p *Pagination) ([]Event, error) {
	ref, err := a.Resolve()
	if err != nil {
		return nil, err
	}
	return ReadEvents(ref, p)
}

// ReadMetadata 按地址读取 channel 元数据。
func (a Address) ReadMetadata() (Metadata, error) {
	events, err := a.ReadEvents(nil)
	if err != nil {
		return Metadata{}, err
	}
	return ReduceChannelMetadata(events), nil
}

// ReadEventsRaw 返回事件与已解析的 Ref——需要同时拿到两者时用，免得解析
// 两遍（解析要扫盘）。
func (a Address) ReadEventsRaw(p *Pagination) ([]Event, Ref, error) {
	ref, err := a.Resolve()
	if err != nil {
		return nil, Ref{}, err
	}
	events, err := ReadEvents(ref, p)
	return events, ref, err
}

// ReadForumChannelEvents 读取事件，并断言这个 channel 是 forum。
//
// 断言放在读取之后：只有先读出事件才知道 type。而 type 是投影出来的（create
// 事件加上后续的变更），所以「是不是 forum」这个问题本身就需要完整事件流。
func ReadForumChannelEvents(ref Ref, operation string) ([]Event, error) {
	events, err := ReadEvents(ref, nil)
	if err != nil {
		return nil, err
	}
	metadata := ReduceChannelMetadata(events)
	if metadata.Type != TypeForum {
		return nil, fmt.Errorf(
			"Channel '%s' is type '%s'. '%s' requires a forum channel.",
			ref.Name, metadata.Type, operation)
	}
	return events, nil
}

// ListForumThreads 列出 forum channel 的全部话题。
func (a Address) ListForumThreads() ([]ThreadState, error) {
	ref, err := a.Resolve()
	if err != nil {
		return nil, err
	}
	events, err := ReadForumChannelEvents(ref, "forum")
	if err != nil {
		return nil, err
	}
	return ReduceThreads(events), nil
}

// ShowThread 返回某个话题（含改名前的别名）的时间线事件。
func (a Address) ShowThread(thread string) ([]Event, error) {
	ref, err := a.Resolve()
	if err != nil {
		return nil, err
	}
	events, err := ReadForumChannelEvents(ref, "thread")
	if err != nil {
		return nil, err
	}
	key, err := NormalizeThreadKey(thread)
	if err != nil {
		return nil, err
	}
	return CollectThreadTimeline(events, key), nil
}

// ListContext 返回 channel 级上下文。
func (a Address) ListContext() ([]ContextEntry, error) {
	meta, err := a.ReadMetadata()
	if err != nil {
		return nil, err
	}
	if meta.Context == nil {
		return []ContextEntry{}, nil
	}
	return meta.Context, nil
}

// ListThreadContext 返回某个话题的上下文。
//
// 找不到该话题时返回空列表而不是报错：查询一个不存在的话题与「这个话题
// 目前没有挂上下文」在用户看来是一回事，而把前者变成错误会让人以为
// `context list --thread` 是个易碎的命令。
func (a Address) ListThreadContext(thread string) ([]ContextEntry, error) {
	ref, err := a.Resolve()
	if err != nil {
		return nil, err
	}
	events, err := ReadForumChannelEvents(ref, "context list")
	if err != nil {
		return nil, err
	}
	key, err := NormalizeThreadKey(thread)
	if err != nil {
		return nil, err
	}
	for _, state := range ReduceThreads(events) {
		if state.Thread == key || containsString(state.Aliases, key) {
			if state.Context == nil {
				return []ContextEntry{}, nil
			}
			return state.Context, nil
		}
	}
	return []ContextEntry{}, nil
}
