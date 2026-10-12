package mem

import (
	"fmt"
	"sort"
	"strings"

	"specrune/internal/jscompat"
)

// =============================================================================
// 会话编排
// =============================================================================
//
// 平台扇出、平台分发、子智能体会话合并、会话查找、phase 切片，以及三个对外
// 入口：ListMemSessions / SearchMemSessions / ExtractMemDialogue。

// WideLimit 是内部宽上限。
//
// `limit` 只限制**展示**——检索召回和按 id 查找会话必须扫全量。用展示用的
// limit 去限制查找，会让「会话确实存在但排在 51 位」表现为「查无此会话」，
// 而错误信息完全指不出真实原因。
const WideLimit = 1_000_000

// Recency 是会话的排序键：updated 优先，缺失时退回 created。
//
// 导出是为了让 CLI 的会话列表用**同一个**函数取排序键。CLI 曾自己复刻一份，
// 于是 mem 里改了兜底顺序、CLI 还按旧顺序渲染，同一批会话在两处的先后不同。
func Recency(s Session) string {
	if s.Updated != "" {
		return s.Updated
	}
	return s.Created
}

// jsLocaleCompare 等价于 `a.localeCompare(b)` 的符号。
//
// 用码点序近似，理由与已知差异记录在 jscompat.LocaleCompare。本包喂给它的
// 取值全部是 ISO 时间戳（`.000Z` 结尾）或空串，这一集合里两种比较完全一致。
func jsLocaleCompare(a, b string) int { return jscompat.LocaleCompare(a, b) }

// ListAll 扇出到每个在范围内的平台，按时间倒序合并，截断到 f.Limit。
//
// f 必须已 Resolve（Limit 非 nil）。
func ListAll(f Filter, w *Warnings) []Session {
	all := []Session{}
	for _, kind := range SourceKinds {
		if !f.inScope(kind) {
			continue
		}
		p, ok := platformOf(kind)
		if !ok {
			continue
		}
		all = append(all, p.List(f, w)...)
	}
	// 稳定排序：时间完全相同时保持扇出顺序（SourceKinds 的固定顺序 +
	// 各平台自己的扫描顺序），两次运行才会给出同样的列表。
	sort.SliceStable(all, func(i, j int) bool {
		return jsLocaleCompare(Recency(all[i]), Recency(all[j])) > 0
	})
	return applyLimit(all, f.limitOr(DefaultLimit))
}

// applyLimit 等价于 JS 的 `arr.slice(0, n)`。
//
// 负的 n 按 0 处理。上游在 JS 里 `slice(0, -3)` 会**从尾部保留**，那是
// `slice` 的语义而不是「限制条数」的语义；把负数当条数用是调用方的错，这里
// 选择返回空而不是让 Go 切片越界崩溃。
func applyLimit[T any](items []T, n int) []T {
	if n < 0 {
		n = 0
	}
	if n < len(items) {
		return items[:n]
	}
	return items
}

// sliceTurns 等价于 JS 的 `turns.slice(start, end)`（两端都会夹取）。
func sliceTurns(turns []Turn, start, end int) []Turn {
	if start < 0 {
		start = 0
	}
	if end > len(turns) {
		end = len(turns)
	}
	if start >= end {
		return []Turn{}
	}
	return turns[start:end]
}

// extractDialogue 通过适配器取清洗后的对话。
func extractDialogue(s Session, w *Warnings) []Turn {
	p, ok := platformOf(s.Platform)
	if !ok {
		return []Turn{}
	}
	return p.Extract(s, w)
}

// searchSession 通过适配器在单个会话内检索。
func searchSession(s Session, kw string, w *Warnings) Hit {
	p, ok := platformOf(s.Platform)
	if !ok {
		return Hit{Excerpts: []Excerpt{}}
	}
	return p.Search(s, kw, w)
}

// collectTurnsAndEvents 通过适配器同时取对话与任务事件。
func collectTurnsAndEvents(s Session, w *Warnings) TurnsAndEvents {
	p, ok := platformOf(s.Platform)
	if !ok {
		return TurnsAndEvents{Turns: []Turn{}, Events: []TaskEvent{}}
	}
	return p.Collect(s, w)
}

// prepareSQLiteStores 为出现在候选集里的 SQLite 平台各预热一次，返回释放函数。
//
// 按平台去重，不按会话去重：预热的结果是整库缓存，同一个平台的第二个会话
// 复用第一份。这也是为什么释放函数可能少于候选会话数。
func prepareSQLiteStores(candidates []Session, w *Warnings) []func() {
	seen := map[SourceKind]bool{}
	releases := []func(){}
	for _, s := range candidates {
		if seen[s.Platform] {
			continue
		}
		seen[s.Platform] = true
		p, ok := platformOf(s.Platform)
		if !ok || p.Prepare == nil || p.Release == nil {
			continue
		}
		p.Prepare(s.FilePath, w)
		releases = append(releases, p.Release)
	}
	return releases
}

// BuildChildIndex 建立「父会话 → 全部后代」的索引（传递展开），用于 OpenCode
// 的子智能体链。其余平台没有原生的 parent_id，因此索引为空。
func BuildChildIndex(sessions []Session) map[string][]Session {
	direct := map[string][]Session{}
	order := []string{}
	for _, s := range sessions {
		if s.ParentID == "" {
			continue
		}
		if _, seen := direct[s.ParentID]; !seen {
			order = append(order, s.ParentID)
		}
		direct[s.ParentID] = append(direct[s.ParentID], s)
	}

	out := map[string][]Session{}
	for _, pid := range order {
		stack := append([]Session{}, direct[pid]...)
		flat := []Session{}
		// visited 切断环：parent_id 来自被解析的会话文件，A.parent=B、B.parent=A
		// 这类互指会让无 visited 的传递展开永不终止且 flat 无界增长。把根自身
		// 也预先记入，免得环走回根时把根当成自己的后代重复计入。
		visited := map[string]bool{pid: true}
		for len(stack) > 0 {
			// 从尾部取（LIFO）。后代顺序会直接决定合并进父会话的轮次顺序，
			// 进而影响摘录里的上下文；换成 FIFO 会得到一份读起来不一样、
			// 但同样「合理」的对话。
			//
			// visited 只过滤重复项，不动首次访问的相对次序——重复项本就在原
			// 实现里被再次展开，这里改为跳过，首次弹出的位置不变。
			cur := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if visited[cur.ID] {
				continue
			}
			visited[cur.ID] = true
			flat = append(flat, cur)
			stack = append(stack, direct[cur.ID]...)
		}
		out[pid] = flat
	}
	return out
}

// searchSessionWithChildren 把会话自身与全部后代的对话拼在一起再检索。
func searchSessionWithChildren(s Session, kw string, childIndex map[string][]Session, w *Warnings) Hit {
	children := childIndex[s.ID]
	if len(children) == 0 {
		return searchSession(s, kw, w)
	}
	merged := append([]Turn{}, extractDialogue(s, w)...)
	for _, c := range children {
		merged = append(merged, extractDialogue(c, w)...)
	}
	return SearchInDialogue(merged, kw)
}

// FindSessionByID 按 id 精确匹配或前缀匹配，扫描所有项目。
//
// 两遍扫描而不是一遍：精确匹配必须压过前缀匹配，否则一个短 id 恰好是另一个
// 会话 id 的前缀时，会返回那个更早出现的、用户并没有指名的会话。
func FindSessionByID(id string, f Filter, w *Warnings) (Session, bool) {
	wide := f.withLimit(WideLimit)
	wide.Cwd = ""
	all := ListAll(wide, w)
	for _, s := range all {
		if s.ID == id {
			return s, true
		}
	}
	for _, s := range all {
		if strings.HasPrefix(s.ID, id) {
			return s, true
		}
	}
	return Session{}, false
}

// phaseSlice 是 sliceMemPhase 的结果。
type phaseSlice struct {
	Groups     []Group
	Windows    []Window
	TotalTurns int
}

// sliceMemPhase 按 phase 切片。
//
// phaseSupported 为 false 的平台（OpenCode）退化成「全量对话 + 一条警告」，
// 而不是猜一组边界：猜出来的窗口会带着标签出现在输出里，读的人无法分辨
// 它是真的 task.py 边界还是一段硬凑的下标。
func sliceMemPhase(s Session, phase Phase, w *Warnings) phaseSlice {
	p, _ := platformOf(s.Platform)

	if phase == PhaseAll || !p.PhaseSupported {
		if phase != PhaseAll && !p.PhaseSupported {
			w.Add(
				string(s.Platform)+"-phase-unsupported",
				fmt.Sprintf("--phase %s on platform=%s is not yet supported; returning full dialogue.", phase, s.Platform),
			)
		}
		turns := extractDialogue(s, w)
		return phaseSlice{Groups: []Group{{Turns: turns}}, Windows: []Window{}, TotalTurns: len(turns)}
	}

	collected := collectTurnsAndEvents(s, w)
	turns := collected.Turns
	windows := BuildBrainstormWindows(collected.Events, len(turns))
	if windows == nil {
		windows = []Window{}
	}

	if phase == PhaseBrainstorm {
		if len(windows) == 0 {
			w.Add("no-brainstorm-boundary",
				"no task.py create/start boundary found in session — returning full dialogue.")
			return phaseSlice{Groups: []Group{{Turns: turns}}, Windows: []Window{}, TotalTurns: len(turns)}
		}
		groups := make([]Group, 0, len(windows))
		for _, win := range windows {
			groups = append(groups, Group{Label: win.Label, Turns: sliceTurns(turns, win.StartTurn, win.EndTurn)})
		}
		return phaseSlice{Groups: groups, Windows: windows, TotalTurns: len(turns)}
	}

	// phase == implement：保留**不在**任何 brainstorm 窗口内的轮次。
	if len(windows) == 0 {
		w.Add("no-brainstorm-boundary",
			"no task.py create/start boundary found in session — implement phase is empty.")
		return phaseSlice{Groups: []Group{{Turns: []Turn{}}}, Windows: []Window{}, TotalTurns: len(turns)}
	}
	covered := map[int]bool{}
	for _, win := range windows {
		for i := win.StartTurn; i < win.EndTurn; i++ {
			covered[i] = true
		}
	}
	implementTurns := []Turn{}
	for i, t := range turns {
		if !covered[i] {
			implementTurns = append(implementTurns, t)
		}
	}
	return phaseSlice{Groups: []Group{{Turns: implementTurns}}, Windows: windows, TotalTurns: len(turns)}
}

// =============================================================================
// 对外入口
// =============================================================================

// ListMemSessions 列出所有 mem 平台上的会话元数据，按时间倒序并在 limit
// （默认 50）处截断。
//
// onWarning 可为 nil。它存在的原因是保持「返回一个数组」这个形状，同时让
// 来源侧的降级提示有地方去——把警告塞进返回值会让这个函数在 6 个调用点里
// 有 5 个要拆包再丢掉。
func ListMemSessions(f Filter, onWarning func(Warning)) []Session {
	w := &Warnings{}
	sessions := ListAll(f.Resolve(), w)
	if onWarning != nil {
		for _, item := range w.List() {
			onWarning(item)
		}
	}
	if sessions == nil {
		sessions = []Session{}
	}
	return sessions
}

// SearchMemSessions 在所有匹配会话的清洗后对话上做多 token AND 检索，
// 按加权讨论广度排序（同广度按密度破平）。Matches 截断到 limit，
// TotalMatches 是完整命中数。
func SearchMemSessions(keyword string, f Filter, includeChildren bool) SearchResult {
	f = f.Resolve()
	w := &Warnings{}

	candidates := ListAll(f.withLimit(WideLimit), w)

	var childIndex map[string][]Session
	if includeChildren {
		childIndex = BuildChildIndex(candidates)
	} else {
		childIndex = map[string][]Session{}
	}

	candidateIDs := map[string]bool{}
	for _, s := range candidates {
		candidateIDs[s.ID] = true
	}
	// 已经被父会话吸收的子会话不再单独出结果：合并进父会话之后它自己那条
	// 会给出同一批轮次的、分数相近但分母不同的另一个分数，读起来像是两个
	// 不同的话题。
	isAbsorbedChild := func(s Session) bool {
		return includeChildren && s.ParentID != "" && candidateIDs[s.ParentID]
	}

	matches := []Match{}
	releases := prepareSQLiteStores(candidates, w)
	func() {
		defer func() {
			for _, release := range releases {
				release()
			}
		}()
		for _, s := range candidates {
			if isAbsorbedChild(s) {
				continue
			}
			var hit Hit
			if includeChildren {
				hit = searchSessionWithChildren(s, keyword, childIndex, w)
			} else {
				hit = searchSession(s, keyword, w)
			}
			if hit.Count == 0 {
				continue
			}
			matches = append(matches, Match{
				Session:           s,
				Hit:               hit,
				Score:             relevanceScore(hit),
				DescendantsMerged: len(childIndex[s.ID]),
			})
		}
	}()

	// 三级降序：先比广度（讨论该主题的轮数越多越靠前），同广度再比密度
	// （更聚焦的会话靠前），最后比最近活跃。三级都是为了「同一批结果里
	// 哪个更值得先看」，全部降序。密度从旧版的主排序键降为破平信号——
	// 旧版实测让 2 轮 100% 命中的注入型压过 40 轮 35% 命中的真讨论（issue #9）。
	sort.SliceStable(matches, func(i, j int) bool {
		a, b := matches[i], matches[j]
		if a.Score != b.Score {
			return a.Score > b.Score
		}
		if da, db := relevanceDensity(a.Hit), relevanceDensity(b.Hit); da != db {
			return da > db
		}
		return jsLocaleCompare(Recency(a.Session), Recency(b.Session)) > 0
	})

	total := len(matches)
	return SearchResult{
		Matches:      applyLimit(matches, f.limitOr(DefaultLimit)),
		TotalMatches: total,
		Warnings:     nonNilWarnings(w.List()),
	}
}

// ExtractOptions 是 ExtractMemDialogue 的入参。
type ExtractOptions struct {
	SessionID string
	Filter    Filter
	// Phase 为空时等价于 all。
	Phase Phase
	// Grep 为空串时不施加过滤（空串是任意字符串的子串）。
	Grep string
}

// ExtractMemDialogue 导出单个会话的清洗后对话，可选按 brainstorm phase 切片
// 并按多 token AND grep 过滤。
func ExtractMemDialogue(opt ExtractOptions) (ExtractResult, error) {
	f := opt.Filter.Resolve()
	phase := opt.Phase
	if phase == "" {
		phase = PhaseAll
	}
	w := &Warnings{}

	s, ok := FindSessionByID(opt.SessionID, f, w)
	if !ok {
		return ExtractResult{}, &NotFoundError{SessionID: opt.SessionID, Warnings: nonNilWarnings(w.List())}
	}

	slice := sliceMemPhase(s, phase, w)

	// 与上游一致：先把 grep 折叠成小写，再与折叠后的轮次文本做子串匹配。
	// 不这么做的话，`--grep İ` 这类带条件映射的字符会与文本折叠结果对不上。
	grepLc := jsLowerCase(opt.Grep)
	groups := make([]Group, 0, len(slice.Groups))
	flat := []Turn{}
	for _, g := range slice.Groups {
		turns := g.Turns
		if grepLc != "" {
			filtered := []Turn{}
			for _, t := range turns {
				if strings.Contains(jsLowerCase(t.Text), grepLc) {
					filtered = append(filtered, t)
				}
			}
			turns = filtered
		}
		if turns == nil {
			turns = []Turn{}
		}
		groups = append(groups, Group{Label: g.Label, Turns: turns})
		flat = append(flat, turns...)
	}

	return ExtractResult{
		Session:    s,
		Phase:      phase,
		Windows:    nonNilWindows(slice.Windows),
		TotalTurns: slice.TotalTurns,
		Groups:     groups,
		Turns:      flat,
		Warnings:   nonNilWarnings(w.List()),
	}, nil
}

// nonNilWarnings 把 nil 归一到空切片：返回 JSON 时是 `[]` 而不是 `null`。
func nonNilWarnings(items []Warning) []Warning {
	if items == nil {
		return []Warning{}
	}
	return items
}

// nonNilWindows 同上，针对 windows 字段。
func nonNilWindows(items []Window) []Window {
	if items == nil {
		return []Window{}
	}
	return items
}
