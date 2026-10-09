package mem

import (
	"sort"
	"strings"

	"specrune/internal/jscompat"
)

// =============================================================================
// 检索
// =============================================================================

// relevanceScore 是加权讨论广度得分：`3*userCount + asstCount`。
//
// 用户命中权重 ×3：用户自己的措辞才是「他真正关心什么」的锚点，助手的展开
// 是下游噪音。计数单位是**命中轮数**（不是 token 出现次数，见
// SearchInDialogueOpts）——所以广度就是「真正讨论了该主题多少轮」。
//
// 它作为 Match.Score 主导排序：讨论该主题的轮数越多越靠前。密度只用来给
// 同广度的会话破平（见 relevanceDensity），避免短而密的词频灌爆型会话霸榜。
func relevanceScore(h Hit) float64 {
	return float64(3*h.UserCount + h.AsstCount)
}

// relevanceDensity 是广度相对总轮数的密度：`relevanceScore(h)/totalTurns`。
//
// 旧版本把它当作主排序键，实测会让「2 轮 100% 命中的注入型」压过「40 轮
// 35% 命中的真讨论」（issue #9）。现在它降为同广度时的破平信号：广度相同，
// 更聚焦（密度高）的会话靠前。总轮数为 0 时得 0，而不是除零。
func relevanceDensity(h Hit) float64 {
	if h.TotalTurns == 0 {
		return 0
	}
	return relevanceScore(h) / float64(h.TotalTurns)
}

// chunkAround 找出命中位置附近的段落对齐片段。
//
// 「片段」是由最近的空行界定的连续文本。如果自然段落超过 maxChars，退回
// 以命中位置为中心的定长窗口，并报告发生了截断（调用方据此加省略号）。
//
// hitIdx 与返回的 start/end 都是 **UTF-16 码元**偏移量（JS 的字符串下标）。
// 内部的空行查找走字节——`\n\n` 是 ASCII，而 UTF-8 自同步，两种单位下的匹配
// 集合完全相同——只有报告的偏移量需要换回码元。
func chunkAround(text string, hitIdx, maxChars int) (start, end int, truncated bool) {
	hitB := unitToByte(text, hitIdx)

	startB := 0
	if i := jsLastIndexOf(text, "\n\n", hitB); i != -1 {
		startB = i + 2
	}
	endB := len(text)
	if i := strings.Index(text[hitB:], "\n\n"); i != -1 {
		endB = hitB + i
	}
	start = byteToUnit(text, startB)
	end = byteToUnit(text, endB)

	if end-start > maxChars {
		start = max(hitIdx-maxChars/2, 0)
		end = hitIdx + (maxChars+1)/2
		if n := utf16Length(text); end > n {
			end = n
		}
		truncated = true
	}
	return start, end, truncated
}

// jsLastIndexOf 等价于 JS 的 `String.prototype.lastIndexOf(sub, fromIndex)`。
//
// 语义是「最后一个起始位置 <= fromIndex 的匹配」，允许匹配跨越 fromIndex。
// 所以搜索范围是 `text[:fromIndex+len(sub)]`——在这个前缀里做 LastIndex，
// 得到的起始位置必然 <= fromIndex。
//
// 负的 fromIndex 按 JS 规则夹到 0（而不是返回 -1）：`lastIndexOf(sub, -5)`
// 会在 `text[:len(sub)]` 里找，因此文本正好以 sub 开头时仍会返回 0。
//
// 这里 from 与返回值都是**字节**偏移量。调用方（chunkAround）只用它做 ASCII
// 分隔符的定位，之后立即换算回码元；把换算压在这一层会让每次比较都多一次
// 扫描。
func jsLastIndexOf(text, sub string, from int) int {
	if from < 0 {
		from = 0
	}
	end := min(from+len(sub), len(text))
	return strings.LastIndex(text[:end], sub)
}

type hitPos struct {
	// idx 是**字节**偏移量，指向 hay（小写折叠后的文本）。
	idx int
	tok string
}

type excerptCandidate struct {
	start, end int
	truncated  bool
	coverage   int
	rarity     float64
}

// 摘录数量的默认值。命中密集时只留前几条，避免一份输出被同一个会话灌满。
const (
	DefaultMaxExcerpts = 3
	DefaultChunkChars  = 400
)

// SearchInDialogue 用默认参数在清洗后的对话上做多 token AND 检索。
func SearchInDialogue(turns []Turn, kw string) Hit {
	return SearchInDialogueOpts(turns, kw, DefaultMaxExcerpts, DefaultChunkChars)
}

// SearchInDialogueOpts 与 SearchInDialogue 相同，但可以指定摘录条数与片段
// 字符数；非正数时回落到默认值。
//
// 规则：按空白切 token，一轮命中当且仅当**每个** token（大小写不敏感）都
// 出现在这轮里。命中轮按角色计 1 次——count 是命中**轮数**，不是 token
// 出现次数；同轮内关键词重复出现只算一轮。
//
// 压缩边界标记既不参与计数也不计入 totalTurns：池子里已经有压缩前的那些轮次
// 本身了，标记里的平台摘要在复述它们——两边都算等于同一个话题被计两次。
// 真正的重复对话在产生处（适配器）去重，不在这里：用户确实发过的两次相同
// 内容就是两轮。
func SearchInDialogueOpts(turns []Turn, kw string, maxExcerpts, chunkChars int) Hit {
	if maxExcerpts <= 0 {
		maxExcerpts = DefaultMaxExcerpts
	}
	if chunkChars <= 0 {
		chunkChars = DefaultChunkChars
	}

	dialogue := make([]Turn, 0, len(turns))
	for _, t := range turns {
		if !t.Marker {
			dialogue = append(dialogue, t)
		}
	}

	tokens := splitTokens(kw)
	if len(tokens) == 0 {
		return Hit{TotalTurns: len(dialogue), Excerpts: []Excerpt{}}
	}

	var userCount, asstCount int
	var userExcerpts, asstExcerpts []Excerpt

	for _, t := range dialogue {
		hay := jsLowerCase(t.Text)
		allPresent := true
		for _, tok := range tokens {
			if !strings.Contains(hay, tok) {
				allPresent = false
				break
			}
		}
		if !allPresent {
			continue
		}

		var positions []hitPos
		tokenFreq := map[string]int{}
		for _, tok := range tokens {
			// tokens 已过滤掉空串，但空 token 会让下面的循环原地打转，
			// 留一道防线。
			if tok == "" {
				continue
			}
			n := 0
			from := 0
			for from <= len(hay) {
				idx := strings.Index(hay[from:], tok)
				if idx == -1 {
					break
				}
				abs := from + idx
				n++
				positions = append(positions, hitPos{abs, tok})
				from = abs + len(tok)
			}
			tokenFreq[tok] = n
		}
		// 轮级计数：这一轮命中了，就按角色记 1 次，与本轮内 token 出现
		// 次数无关。positions/tokenFreq 仍按每次出现收集，它们只服务摘录
		// 排序（覆盖率与稀有度），不参与命中计数。
		if t.Role == RoleUser {
			userCount++
		} else {
			asstCount++
		}
		// 用稳定排序：不同 token 可能落在同一个下标（一个 token 是另一个的
		// 前缀），JS 的 sort 是稳定的，保持一致。
		sort.SliceStable(positions, func(i, j int) bool { return positions[i].idx < positions[j].idx })

		var candidates []excerptCandidate
		seenStarts := map[int]bool{}
		for _, p := range positions {
			// p.idx 是 hay 上的字节偏移量；chunkAround 要的是码元偏移量。
			// hay 与原文的码元数在小写折叠后可能不同（`İ` → `i̇`），这里
			// 与上游一样按「位置可直接套用」处理：差异需要文本里既有会改变
			// 码元数的字符、又恰好在片段边界上，才会显现。
			start, end, truncated := chunkAround(t.Text, byteToUnit(hay, p.idx), chunkChars)
			if seenStarts[start] {
				continue
			}
			seenStarts[start] = true
			slice := unitSlice(hay, start, end)
			coverage := 0
			for _, tk := range tokens {
				if strings.Contains(slice, tk) {
					coverage++
				}
			}
			freq := tokenFreq[p.tok]
			if freq == 0 {
				freq = 1
			}
			candidates = append(candidates, excerptCandidate{
				start: start, end: end, truncated: truncated,
				coverage: coverage, rarity: 1 / float64(freq),
			})
		}
		// 覆盖率高的片段信息量大；同样覆盖时，命中越罕见的 token 越说明
		// 这个片段是「专门讲这件事」的那一段；最后按位置让输出稳定。
		sort.Slice(candidates, func(i, j int) bool {
			a, b := candidates[i], candidates[j]
			if a.coverage != b.coverage {
				return a.coverage > b.coverage
			}
			if a.rarity != b.rarity {
				return a.rarity > b.rarity
			}
			return a.start < b.start
		})

		for _, c := range candidates {
			snippet := jsTrim(unitSlice(t.Text, c.start, c.end))
			if c.truncated {
				if c.start > 0 {
					snippet = "…" + snippet
				}
				if c.end < utf16Length(t.Text) {
					snippet += "…"
				}
			}
			e := Excerpt{Role: t.Role, Snippet: snippet}
			if t.Role == RoleUser {
				userExcerpts = append(userExcerpts, e)
			} else {
				asstExcerpts = append(asstExcerpts, e)
			}
		}
	}

	// 用户摘录排在助手之前：命中内容里「用户自己怎么说的」信息密度最高。
	excerpts := append(append([]Excerpt{}, userExcerpts...), asstExcerpts...)
	if len(excerpts) > maxExcerpts {
		excerpts = excerpts[:maxExcerpts]
	}
	if excerpts == nil {
		excerpts = []Excerpt{}
	}

	return Hit{
		Count:      userCount + asstCount,
		UserCount:  userCount,
		AsstCount:  asstCount,
		TotalTurns: len(dialogue),
		Excerpts:   excerpts,
	}
}

// splitTokens 按空白切分关键词，丢弃空串，并做 JS 语义的小写折叠。
func splitTokens(kw string) []string {
	lowered := jsLowerCase(kw)
	parts := strings.FieldsFunc(lowered, jscompat.IsSpace)
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}
