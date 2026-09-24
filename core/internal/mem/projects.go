package mem

import "sort"

// =============================================================================
// 项目聚合
// =============================================================================

// emptyByPlatform 给出每个平台都记 0 的计数表。
//
// 预先填满而不是按需添加：输出里每个平台都出现，读者才能一眼看出「这个项目
// 在哪些平台上没有会话」，而不是自己去数少了哪几个 key。
func emptyByPlatform() map[SourceKind]int {
	out := make(map[SourceKind]int, len(SourceKinds))
	for _, kind := range SourceKinds {
		out[kind] = 0
	}
	return out
}

// ListMemProjects 按项目目录聚合出不同的 cwd，带上最后活跃时间与各平台会话数。
//
// 恒定全局扫描（丢弃 cwd 限定）——这个函数回答的问题就是「有哪些项目」，
// 用当前目录去限定它会让答案永远只有一个。since / until / platform 仍然生效。
// 结果按 last_active 倒序；是否截断展示由调用方决定。
func ListMemProjects(f Filter, onWarning func(Warning)) []ProjectSummary {
	f = f.Resolve()
	w := &Warnings{}
	wide := f.withLimit(WideLimit)
	wide.Cwd = ""
	all := ListAll(wide, w)
	if onWarning != nil {
		for _, item := range w.List() {
			onWarning(item)
		}
	}

	byCwd := map[string]*ProjectSummary{}
	order := []string{}
	for _, s := range all {
		if s.Cwd == "" {
			continue
		}
		ts := recency(s)
		agg, ok := byCwd[s.Cwd]
		if !ok {
			agg = &ProjectSummary{Cwd: s.Cwd, LastActive: ts, ByPlatform: emptyByPlatform()}
			byCwd[s.Cwd] = agg
			order = append(order, s.Cwd)
		}
		agg.Sessions++
		agg.ByPlatform[s.Platform]++
		if ts > agg.LastActive {
			agg.LastActive = ts
		}
	}

	out := make([]ProjectSummary, 0, len(order))
	for _, cwd := range order {
		out = append(out, *byCwd[cwd])
	}
	sort.SliceStable(out, func(i, j int) bool {
		return jsLocaleCompare(out[i].LastActive, out[j].LastActive) > 0
	})
	return out
}
