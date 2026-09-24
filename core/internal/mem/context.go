package mem

import (
	"sort"
	"strconv"
	"strings"
)

// =============================================================================
// 对话窗口下钻
// =============================================================================
//
// 解析一个会话、可选地合并子智能体、然后在预算内选出「最少量但够用」的轮次。
// 这里的原则是：宁可少给几轮高命中密度的对话，也不要把整个会话倒出来——
// 后者的有效信息密度会被淹没。

// ContextDefaults 是 readMemContext 各参数缺省值。
const (
	DefaultContextTurns    = 3
	DefaultContextAround   = 1
	DefaultContextMaxChars = 6000
)

// selectedContext 是 SelectContextTurns 的结果。
type selectedContext struct {
	Turns         []ContextTurn
	TotalHitTurns int
	BudgetUsed    int
}

// SelectContextTurns 纯选取：按 grep 给轮次排序（用户角色优先，其次命中密度），
// 取前 nTurns 轮，各自向两侧扩 around 轮，再在 maxChars 预算内输出——单个轮次
// 超过预算一半时头部截断。没有 grep 时返回开头的 nTurns 轮。
func SelectContextTurns(turns []Turn, grep string, nTurns, around, maxChars int) selectedContext {
	hitIndices := []int{}
	totalHitTurns := 0

	if grep != "" {
		tokens := splitTokens(grep)
		// 一轮命中当且仅当每个 token 都出现；命中数是各 token 出现次数之和。
		matchCount := func(text string) int {
			hay := jsLowerCase(text)
			for _, tok := range tokens {
				if !strings.Contains(hay, tok) {
					return 0
				}
			}
			n := 0
			for _, tok := range tokens {
				from := 0
				for {
					idx := strings.Index(hay[from:], tok)
					if idx == -1 {
						break
					}
					n++
					from += idx + len(tok)
				}
			}
			return n
		}

		type rankedTurn struct {
			idx  int
			role Role
			hits int
		}
		ranked := []rankedTurn{}
		for i, turn := range turns {
			// tokens 为空（grep 全是空白）时命中数一律 0 —— 上游同样如此，
			// 于是这类 grep 会输出空窗口而不是全部轮次。
			h := 0
			if len(tokens) > 0 {
				h = matchCount(turn.Text)
			}
			if h > 0 {
				ranked = append(ranked, rankedTurn{idx: i, role: turn.Role, hits: h})
			}
		}
		totalHitTurns = len(ranked)

		// 全部用户命中排在全部助手命中之前，而不是「用户命中加权重」。用户
		// 自己提起这件事的轮次，就是这次下钻要找的锚点；助手的展开是它的
		// 下游。同一角色内再按命中数、最后按下标让结果稳定。
		sort.SliceStable(ranked, func(i, j int) bool {
			a, b := ranked[i], ranked[j]
			if a.role != b.role {
				return a.role == RoleUser
			}
			if a.hits != b.hits {
				return a.hits > b.hits
			}
			return a.idx < b.idx
		})
		if nTurns < 0 {
			nTurns = 0
		}
		ranked = applyLimit(ranked, nTurns)
		for _, r := range ranked {
			hitIndices = append(hitIndices, r.idx)
		}
	} else {
		limit := nTurns
		if limit > len(turns) {
			limit = len(turns)
		}
		for i := 0; i < limit; i++ {
			hitIndices = append(hitIndices, i)
		}
	}

	// 每个命中向两侧各扩 around 轮；用 set 去重，多个命中常常共享上下文。
	display := map[int]bool{}
	for _, idx := range hitIndices {
		lo := idx - around
		if lo < 0 {
			lo = 0
		}
		hi := idx + around
		if hi > len(turns)-1 {
			hi = len(turns) - 1
		}
		for j := lo; j <= hi; j++ {
			display[j] = true
		}
	}
	ordered := make([]int, 0, len(display))
	for idx := range display {
		ordered = append(ordered, idx)
	}
	sort.Ints(ordered)

	hitSet := map[int]bool{}
	for _, idx := range hitIndices {
		hitSet[idx] = true
	}

	// cap 用 maxChars 的一半：一个超长轮次（整段代码、整份日志）如果不截断
	// 就会独占预算，把周围真正提供语境的几轮全挤出去。
	cap := maxChars / 2
	if cap < 0 {
		cap = 0
	}

	out := []ContextTurn{}
	used := 0
	for _, i := range ordered {
		t := turns[i]
		text := t.Text
		if n := utf16Length(text); n > cap {
			// 截断提示里的数字是「按 JS 码元算丢掉了多少」，与预算同一单位。
			// 截断本身按完整字符对齐，因此实际丢掉的字符数在星形字符恰好
			// 落在边界上时可能多一个。
			text = unitSlice(text, 0, cap) + "\n…[+" + strconv.Itoa(n-cap) + " chars]"
		}
		if used+utf16Length(text) > maxChars && len(out) > 0 {
			break
		}
		out = append(out, ContextTurn{Idx: i, Role: t.Role, Text: text, IsHit: hitSet[i]})
		used += utf16Length(text)
	}

	return selectedContext{Turns: out, TotalHitTurns: totalHitTurns, BudgetUsed: used}
}

// ContextOptions 是 ReadMemContext 的入参。
//
// 三个数值字段用指针，为了把「没写」和「写了 0」分开——`--turns 0` 是有意义
// 的输入（不要命中轮次）。
type ContextOptions struct {
	SessionID string
	Filter    Filter
	// Grep 用于排序与锚定命中轮次；为空时返回会话开头。
	Grep string
	// Turns 是要展示的命中轮次数（默认 3）。
	Turns *int
	// Around 是每个命中两侧的上下文轮数（默认 1）。
	Around *int
	// MaxChars 是总字符预算（默认 6000）。
	MaxChars *int
	// IncludeChildren 为真时把子智能体会话的对话合并进来。
	IncludeChildren bool
}

// ReadMemContext 下钻单个会话：命中密度最高的若干轮加上下文，按字符预算截断。
// 没有 grep 时返回会话开头。
func ReadMemContext(opt ContextOptions) (ContextResult, error) {
	f := opt.Filter.Resolve()
	w := &Warnings{}

	s, ok := FindSessionByID(opt.SessionID, f, w)
	if !ok {
		return ContextResult{}, &NotFoundError{SessionID: opt.SessionID, Warnings: nonNilWarnings(w.List())}
	}

	grep := opt.Grep
	nTurns := DefaultContextTurns
	if opt.Turns != nil {
		nTurns = *opt.Turns
	}
	around := DefaultContextAround
	if opt.Around != nil {
		around = *opt.Around
	}
	maxChars := DefaultContextMaxChars
	if opt.MaxChars != nil {
		maxChars = *opt.MaxChars
	}

	turns := extractDialogue(s, w)
	mergedChildren := 0
	if opt.IncludeChildren {
		// 这里与检索路径不同：检索路径按 parent_id 建立索引后合并，而下钻
		// 只要这个会话的直接后代链条。两者都从全量列表出发，因为子会话可能
		// 属于另一个项目目录，按 cwd 限定会漏。
		wide := f.withLimit(WideLimit)
		wide.Cwd = ""
		all := ListAll(wide, w)
		kids := BuildChildIndex(all)[s.ID]
		mergedChildren = len(kids)
		for _, c := range kids {
			turns = append(turns, extractDialogue(c, w)...)
		}
	}

	selected := SelectContextTurns(turns, grep, nTurns, around, maxChars)

	return ContextResult{
		Session:        s,
		Query:          grep,
		TotalTurns:     len(turns),
		TotalHitTurns:  selected.TotalHitTurns,
		MergedChildren: mergedChildren,
		BudgetUsed:     selected.BudgetUsed,
		MaxChars:       maxChars,
		Turns:          nonNilContextTurns(selected.Turns),
		Warnings:       nonNilWarnings(w.List()),
	}, nil
}

// nonNilContextTurns 把 nil 归一到空切片，避免输出里出现 null。
func nonNilContextTurns(items []ContextTurn) []ContextTurn {
	if items == nil {
		return []ContextTurn{}
	}
	return items
}
