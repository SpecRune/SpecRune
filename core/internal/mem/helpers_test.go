package mem

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// =============================================================================
// 纯函数对照测试
// =============================================================================
//
// 断言逐条对译自上游 `packages/core/test/mem/helpers.test.ts`。用上游自己的
// 期望值而不是我自己推出来的值——这些函数的「正确」定义就在那些断言里，
// 自推一遍等于把同一个理解写两遍。
//
// 另外补了几组上游没覆盖、但本实现特意处理过的输入（中文、星形字符、
// 段落对齐的码元边界）。

// -----------------------------------------------------------------------------
// relevanceScore / relevanceDensity
// -----------------------------------------------------------------------------

func TestRelevanceScore(t *testing.T) {
	t.Run("广度 = 3*user + asst，总轮数为 0 也得该值", func(t *testing.T) {
		// 广度不是密度：不除以总轮数，所以 TotalTurns 为 0 不影响它。
		if got := relevanceScore(Hit{}); got != 0 {
			t.Fatalf("relevanceScore(零命中) = %v, want 0", got)
		}
		if got := relevanceScore(Hit{UserCount: 6, AsstCount: 8}); got != 26 {
			t.Fatalf("relevanceScore = %v, want 26 (3*6+8)", got)
		}
	})

	t.Run("用户命中按 ×3 计", func(t *testing.T) {
		oneUser := relevanceScore(Hit{UserCount: 1})
		oneAsst := relevanceScore(Hit{AsstCount: 1})
		if oneUser != 3 || oneAsst != 1 {
			t.Fatalf("oneUser=%v oneAsst=%v, want 3/1", oneUser, oneAsst)
		}
		if !(oneUser > oneAsst) {
			t.Fatalf("oneUser(%v) 应大于 oneAsst(%v)", oneUser, oneAsst)
		}
	})

	t.Run("广度不随总轮数变化（密度才是）", func(t *testing.T) {
		// 旧版把两者都除以总轮数，短而密的会压过长而泛的。广度优先后
		// 同总轮数无关：命中轮多者广度大，排在前面。
		short := relevanceScore(Hit{UserCount: 18, TotalTurns: 30})
		long := relevanceScore(Hit{UserCount: 58, TotalTurns: 200})
		if short != 54 || long != 174 {
			t.Fatalf("short=%v long=%v, want 54/174", short, long)
		}
		if !(long > short) {
			t.Fatalf("广度优先下 long(%v) 应大于 short(%v)", long, short)
		}
	})
}

func TestRelevanceDensity(t *testing.T) {
	t.Run("totalTurns 为 0 时得 0（避免除零）", func(t *testing.T) {
		if got := relevanceDensity(Hit{UserCount: 6}); got != 0 {
			t.Fatalf("relevanceDensity(TotalTurns=0) = %v, want 0", got)
		}
	})

	t.Run("密度 = 广度 / 总轮数", func(t *testing.T) {
		h := Hit{UserCount: 6, AsstCount: 8, TotalTurns: 40}
		want := 26.0 / 40.0
		if got := relevanceDensity(h); got != want {
			t.Fatalf("relevanceDensity = %v, want %v", got, want)
		}
	})

	t.Run("同广度下短而密的密度高于长而泛的", func(t *testing.T) {
		tight := relevanceDensity(Hit{UserCount: 10, TotalTurns: 30})
		sprawling := relevanceDensity(Hit{UserCount: 10, TotalTurns: 200})
		if !(tight > sprawling) {
			t.Fatalf("tight(%v) 应大于 sprawling(%v)", tight, sprawling)
		}
	})
}

// -----------------------------------------------------------------------------
// inRange
// -----------------------------------------------------------------------------

// mustTime 把 ISO 串转成 *time.Time，供构造 Filter 用。
func mustTime(t *testing.T, s string) *time.Time {
	t.Helper()
	ms, ok := parseISOMillis(s)
	if !ok {
		t.Fatalf("无法解析时间 %q", s)
	}
	v := time.UnixMilli(int64(ms)).UTC()
	return &v
}

func TestInRange(t *testing.T) {
	f := Filter{
		Since: mustTime(t, "2026-04-01T00:00:00.000Z"),
		Until: mustTime(t, "2026-04-30T23:59:59.999Z"),
	}

	if !inRange("", f) {
		t.Fatal("空时间戳应放行")
	}
	if !inRange("2026-04-15T12:00:00Z", f) {
		t.Fatal("区间内应命中")
	}
	if inRange("2026-03-31T23:59:59Z", f) {
		t.Fatal("早于 since 应排除")
	}
	if !inRange("2026-04-30T23:59:59.500Z", f) {
		t.Fatal("until 当日最后一刻应命中（含端点）")
	}
	if !inRange("not-a-date", f) {
		t.Fatal("不可解析应放行，而不是排除")
	}
}

// -----------------------------------------------------------------------------
// isBootstrapTurn
// -----------------------------------------------------------------------------

func TestIsBootstrapTurn(t *testing.T) {
	cases := []struct {
		name           string
		cleaned        string
		originalLength int
		want           bool
	}{
		{"AGENTS.md 前言整轮丢弃", "# AGENTS.md instructions for /repo\n\nblah", 200, true},
		{"纯 INSTRUCTIONS 大块（Codex 的首条用户消息）", "<INSTRUCTIONS>\nblah blah blah\n</INSTRUCTIONS>", 5000, true},
		{"短轮次即使以 INSTRUCTIONS 开头也不丢", "<INSTRUCTIONS>fine</INSTRUCTIONS>", 100, false},
		{"普通用户轮次", "hey can you help me debug this", 30, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := isBootstrapTurn(tc.cleaned, tc.originalLength); got != tc.want {
				t.Fatalf("isBootstrapTurn(%q, %d) = %v, want %v", tc.cleaned, tc.originalLength, got, tc.want)
			}
		})
	}
}

// -----------------------------------------------------------------------------
// stripInjectionTags
// -----------------------------------------------------------------------------

func TestStripInjectionTags(t *testing.T) {
	t.Run("移除 system-reminder 块", func(t *testing.T) {
		got := stripInjectionTags("before<system-reminder>secret</system-reminder>after")
		if got != "beforeafter" {
			t.Fatalf("= %q, want %q", got, "beforeafter")
		}
	})

	t.Run("大小写不敏感地移除多个已知标签", func(t *testing.T) {
		got := stripInjectionTags("x<INSTRUCTIONS>foo</INSTRUCTIONS>y<workflow-state>bar</workflow-state>z")
		if got != "xyz" {
			t.Fatalf("= %q, want %q", got, "xyz")
		}
	})

	t.Run("移除 AGENTS.md 前言，保留后续真实内容", func(t *testing.T) {
		got := stripInjectionTags("# AGENTS.md instructions for /repo\nrules rules rules\n\nReal user content here.")
		if !strings.Contains(got, "Real user content here.") {
			t.Fatalf("应保留真实内容，得到 %q", got)
		}
		if strings.Contains(got, "AGENTS.md") {
			t.Fatalf("应移除前言，得到 %q", got)
		}
	})

	t.Run("不含注入标签的普通文本原样返回", func(t *testing.T) {
		text := "hello, this is a normal user turn about <regular> markdown"
		if got := stripInjectionTags(text); got != text {
			t.Fatalf("= %q, want %q", got, text)
		}
	})

	t.Run("连续 3 个以上换行折叠成一个空行", func(t *testing.T) {
		if got := stripInjectionTags("a\n\n\n\nb"); got != "a\n\nb" {
			t.Fatalf("= %q, want %q", got, "a\n\nb")
		}
	})
}

// -----------------------------------------------------------------------------
// chunkAround
// -----------------------------------------------------------------------------

func TestChunkAround(t *testing.T) {
	t.Run("返回命中所在的自然段（段落对齐）", func(t *testing.T) {
		text := "para A\n\npara B with hit\n\npara C"
		hitIdx := strings.Index(text, "hit")
		start, end, truncated := chunkAround(text, byteToUnit(text, hitIdx), 400)
		if got := unitSlice(text, start, end); got != "para B with hit" {
			t.Fatalf("片段 = %q, want %q", got, "para B with hit")
		}
		if truncated {
			t.Fatal("不应标记截断")
		}
	})

	t.Run("没有空行时返回全文", func(t *testing.T) {
		text := "single paragraph with the hit inside it"
		hitIdx := strings.Index(text, "hit")
		start, end, _ := chunkAround(text, byteToUnit(text, hitIdx), 400)
		if start != 0 {
			t.Fatalf("start = %d, want 0", start)
		}
		if want := utf16Length(text); end != want {
			t.Fatalf("end = %d, want %d", end, want)
		}
	})

	t.Run("自然段超过 maxChars 时退回居中定长窗口", func(t *testing.T) {
		huge := strings.Repeat("x", 1000) + "HIT" + strings.Repeat("x", 1000)
		hitIdx := byteToUnit(huge, strings.Index(huge, "HIT"))
		start, end, truncated := chunkAround(huge, hitIdx, 100)
		if !truncated {
			t.Fatal("应标记截断")
		}
		if end-start > 100 {
			t.Fatalf("窗口宽度 = %d, 应 <= 100", end-start)
		}
		if hitIdx < start || hitIdx >= end {
			t.Fatalf("命中位置 %d 应落在窗口 [%d,%d) 内", hitIdx, start, end)
		}
	})

	// 下面两例是上游没有的：它们钉住「偏移量单位是 UTF-16 码元」这件事。
	// 用字节当单位时，一段中文的 400 会缩成 133 个字，摘录长度直接差三倍。

	t.Run("中文段落按码元而不是字节计算预算", func(t *testing.T) {
		// 200 个汉字，无空行；码元数 200，字节数 600。
		text := strings.Repeat("汉", 200)
		start, end, truncated := chunkAround(text, 100, 400)
		if truncated {
			t.Fatalf("码元数 200 <= 预算 400，不应截断（start=%d end=%d）", start, end)
		}
		if start != 0 || end != 200 {
			t.Fatalf("窗口 = [%d,%d), want [0,200)", start, end)
		}
	})

	t.Run("星形字符占两个码元", func(t *testing.T) {
		// 100 个 emoji = 200 码元 = 400 字节。
		text := strings.Repeat("😀", 100)
		start, end, truncated := chunkAround(text, 10, 200)
		if truncated {
			t.Fatalf("码元数 200 <= 预算 200，不应截断（start=%d end=%d）", start, end)
		}
		if start != 0 || end != 200 {
			t.Fatalf("窗口 = [%d,%d), want [0,200)", start, end)
		}
	})
}

// -----------------------------------------------------------------------------
// searchInDialogue
// -----------------------------------------------------------------------------

func TestSearchInDialogue(t *testing.T) {
	t.Run("空关键词：零命中且摘录为空", func(t *testing.T) {
		turns := []Turn{{Role: RoleUser, Text: "hello world"}}
		r := SearchInDialogue(turns, "")
		if r.Count != 0 {
			t.Fatalf("count = %d, want 0", r.Count)
		}
		if len(r.Excerpts) != 0 {
			t.Fatalf("excerpts = %v, want 空", r.Excerpts)
		}
		if r.TotalTurns != 1 {
			t.Fatalf("totalTurns = %d, want 1", r.TotalTurns)
		}
	})

	t.Run("大小写不敏感地统计用户与助手两侧的子串命中", func(t *testing.T) {
		turns := []Turn{
			{Role: RoleUser, Text: "I want to discuss MEMORY usage"},
			{Role: RoleAssistant, Text: "Memory is allocated on heap."},
			{Role: RoleUser, Text: "no relevant content here"},
		}
		r := SearchInDialogue(turns, "memory")
		if r.UserCount != 1 || r.AsstCount != 1 || r.Count != 2 {
			t.Fatalf("user=%d asst=%d count=%d, want 1/1/2", r.UserCount, r.AsstCount, r.Count)
		}
	})

	t.Run("多 token 之间是 AND 关系", func(t *testing.T) {
		turns := []Turn{
			{Role: RoleUser, Text: "memory leak in heap allocator"},
			{Role: RoleUser, Text: "memory only, no other word"},
			{Role: RoleUser, Text: "kombucha only, off-topic"},
		}
		r := SearchInDialogue(turns, "memory leak")
		// 轮级计数：只有第 1 轮两个 token 同时出现，算 1 个命中轮
		// （旧版按 token 出现次数会得到 2）。
		if r.Count != 1 || r.UserCount != 1 {
			t.Fatalf("count=%d user=%d, want 1/1", r.Count, r.UserCount)
		}
	})

	t.Run("同一轮内关键词重复出现只计 1（轮级计数）", func(t *testing.T) {
		turns := []Turn{
			{Role: RoleUser, Text: "zebra zebra zebra zebra"},
			{Role: RoleAssistant, Text: "unrelated reply"},
		}
		r := SearchInDialogue(turns, "zebra")
		if r.UserCount != 1 || r.AsstCount != 0 || r.Count != 1 {
			t.Fatalf("user=%d asst=%d count=%d, want 1/0/1（同轮只计 1）",
				r.UserCount, r.AsstCount, r.Count)
		}
		if r.TotalTurns != 2 {
			t.Fatalf("totalTurns = %d, want 2", r.TotalTurns)
		}
	})

	t.Run("用户摘录排在助手摘录之前", func(t *testing.T) {
		turns := []Turn{
			{Role: RoleAssistant, Text: "FOO appears here"},
			{Role: RoleUser, Text: "FOO appears here too"},
		}
		r := SearchInDialogue(turns, "FOO")
		if len(r.Excerpts) == 0 {
			t.Fatal("应有摘录")
		}
		if r.Excerpts[0].Role != RoleUser {
			t.Fatalf("首条摘录角色 = %q, want user", r.Excerpts[0].Role)
		}
	})

	t.Run("摘录条数受 maxExcerpts 限制", func(t *testing.T) {
		turns := make([]Turn, 10)
		for i := range turns {
			turns[i] = Turn{Role: RoleUser, Text: "turn " + string(rune('0'+i)) + " contains FOO"}
		}
		r := SearchInDialogueOpts(turns, "FOO", 3, DefaultChunkChars)
		if len(r.Excerpts) > 3 {
			t.Fatalf("摘录条数 = %d, want <= 3", len(r.Excerpts))
		}
	})

	t.Run("压缩标记既不计数也不计入 totalTurns", func(t *testing.T) {
		turns := []Turn{
			{Role: RoleUser, Text: "FOO said by the user"},
			{Role: RoleAssistant, Text: "[compaction boundary] FOO appears in the summary", Marker: true},
		}
		r := SearchInDialogue(turns, "FOO")
		if r.Count != 1 {
			t.Fatalf("count = %d, want 1（标记里的 FOO 不计）", r.Count)
		}
		if r.TotalTurns != 1 {
			t.Fatalf("totalTurns = %d, want 1（分母不含标记）", r.TotalTurns)
		}
	})

	t.Run("中文摘录在对齐的码元边界上截断", func(t *testing.T) {
		// 单段 300 字，命中在正中；chunkChars=100 必然触发居中窗口。
		text := strings.Repeat("汉", 150) + "命中点" + strings.Repeat("汉", 150)
		turns := []Turn{{Role: RoleUser, Text: text}}
		r := SearchInDialogueOpts(turns, "命中点", 3, 100)
		if len(r.Excerpts) != 1 {
			t.Fatalf("摘录条数 = %d, want 1", len(r.Excerpts))
		}
		snippet := r.Excerpts[0].Snippet
		if !strings.Contains(snippet, "命中点") {
			t.Fatalf("摘录应包含命中词，得到 %q", snippet)
		}
		if !strings.HasPrefix(snippet, "…") || !strings.HasSuffix(snippet, "…") {
			t.Fatalf("两侧都应标记截断，得到 %q", snippet)
		}
		// 「…」是 1 个码元，两端各一个；正文 100 个码元。若误用字节做单位，
		// 正文只剩 33 个汉字。
		if got := utf16Length(snippet); got != 102 {
			t.Fatalf("摘录码元长度 = %d, want 102（正文 100 + 两个省略号）", got)
		}
	})
}

// -----------------------------------------------------------------------------
// SelectContextTurns
// -----------------------------------------------------------------------------

func TestSelectContextTurns(t *testing.T) {
	turns := []Turn{
		{Role: RoleUser, Text: "alpha"},
		{Role: RoleAssistant, Text: "bravo with TARGET"},
		{Role: RoleUser, Text: "charlie"},
		{Role: RoleAssistant, Text: "delta"},
		{Role: RoleUser, Text: "echo TARGET TARGET"},
	}

	t.Run("无 grep 时返回开头 nTurns 轮", func(t *testing.T) {
		got := SelectContextTurns(turns, "", 2, 0, 6000)
		if len(got.Turns) != 2 {
			t.Fatalf("轮数 = %d, want 2", len(got.Turns))
		}
		if got.Turns[0].Text != "alpha" || got.Turns[1].Text != "bravo with TARGET" {
			t.Fatalf("取到的轮次 = %v", got.Turns)
		}
	})

	t.Run("grep 命中按用户优先、其次密度排序", func(t *testing.T) {
		got := SelectContextTurns(turns, "TARGET", 1, 0, 6000)
		if len(got.Turns) != 1 {
			t.Fatalf("轮数 = %d, want 1", len(got.Turns))
		}
		// 用户轮（idx 4）优先于助手轮（idx 1）。
		if got.Turns[0].Idx != 4 {
			t.Fatalf("命中轮下标 = %d, want 4", got.Turns[0].Idx)
		}
		if !got.Turns[0].IsHit {
			t.Fatal("该轮应标记为命中")
		}
		if got.TotalHitTurns != 2 {
			t.Fatalf("命中轮总数 = %d, want 2", got.TotalHitTurns)
		}
	})

	t.Run("around 向两侧扩展并去重", func(t *testing.T) {
		got := SelectContextTurns(turns, "TARGET", 2, 1, 6000)
		// 命中 idx 1 与 4；各扩 1 轮后并集为 {0,1,2,3,4}。
		if len(got.Turns) != 5 {
			t.Fatalf("轮数 = %d, want 5", len(got.Turns))
		}
		for i, turn := range got.Turns {
			if turn.Idx != i {
				t.Fatalf("第 %d 项下标 = %d, 应按下标升序", i, turn.Idx)
			}
		}
	})

	t.Run("超长轮次截断到预算一半以内", func(t *testing.T) {
		long := strings.Repeat("x", 500)
		got := SelectContextTurns([]Turn{{Role: RoleUser, Text: long}}, "", 1, 0, 100)
		if len(got.Turns) != 1 {
			t.Fatalf("轮数 = %d, want 1", len(got.Turns))
		}
		if !strings.Contains(got.Turns[0].Text, "[+450 chars]") {
			t.Fatalf("应报告截断字符数，得到 %q", got.Turns[0].Text)
		}
	})

	t.Run("全空白 grep 输出空窗口", func(t *testing.T) {
		got := SelectContextTurns(turns, "   ", 3, 1, 6000)
		if len(got.Turns) != 0 {
			t.Fatalf("轮数 = %d, want 0", len(got.Turns))
		}
	})
}

// -----------------------------------------------------------------------------
// BuildChildIndex
// -----------------------------------------------------------------------------

func TestBuildChildIndex(t *testing.T) {
	sessions := []Session{
		{ID: "p", Platform: SourceOpencode},
		{ID: "c1", Platform: SourceOpencode, ParentID: "p"},
		{ID: "c2", Platform: SourceOpencode, ParentID: "p"},
		{ID: "gc1", Platform: SourceOpencode, ParentID: "c1"},
		{ID: "other", Platform: SourceOpencode},
	}
	idx := BuildChildIndex(sessions)

	got := []string{}
	for _, s := range idx["p"] {
		got = append(got, s.ID)
	}
	// LIFO 展开：先取末尾的 c2，再取 c1 并展开出 gc1。
	want := []string{"c2", "c1", "gc1"}
	if len(got) != len(want) {
		t.Fatalf("后代 = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("后代 = %v, want %v", got, want)
		}
	}
	if len(idx["other"]) != 0 {
		t.Fatalf("无子会话的条目不建键，得到 %v", idx["other"])
	}
}

// TestBuildChildIndexCycle 覆盖 parent_id 互指（外部可写的会话数据）：无 visited
// 的传递展开会在这类输入上死循环，且 flat 无界增长。断言函数终止、结果无重复、
// 环外后代仍收敛到祖先，且根不会被当成自己的后代重复计入。
func TestBuildChildIndexCycle(t *testing.T) {
	sessions := []Session{
		{ID: "A", Platform: SourceOpencode, ParentID: "B"},
		{ID: "B", Platform: SourceOpencode, ParentID: "A"},
		{ID: "D", Platform: SourceOpencode, ParentID: "A"}, // 环外后代
	}
	idx := BuildChildIndex(sessions)

	assertIDs := func(key string, want []string) {
		t.Helper()
		got := make([]string, 0, len(idx[key]))
		for _, s := range idx[key] {
			got = append(got, s.ID)
		}
		if len(got) != len(want) {
			t.Fatalf("idx[%q] = %v, want %v", key, got, want)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("idx[%q] = %v, want %v", key, got, want)
			}
		}
	}
	// B 展开（LIFO）：弹 A → flat=[A]，压入 A 的子 [B,D]；B 是根，跳过；
	// 弹 D → flat=[A,D]。环外的 D 收敛到 B。
	assertIDs("B", []string{"A", "D"})
	// A 展开：弹 D → flat=[D]；弹 B → flat=[D,B]，压入 B 的子 [A]；A 是根，跳过。
	assertIDs("A", []string{"D", "B"})
}

// -----------------------------------------------------------------------------
// applyLimit / sliceTurns
// -----------------------------------------------------------------------------

func TestApplyLimitAndSliceTurns(t *testing.T) {
	items := []int{1, 2, 3}
	if got := applyLimit(items, 2); len(got) != 2 || got[1] != 2 {
		t.Fatalf("applyLimit(...,2) = %v", got)
	}
	if got := applyLimit(items, 0); len(got) != 0 {
		t.Fatalf("applyLimit(...,0) = %v, want 空", got)
	}
	if got := applyLimit(items, 10); len(got) != 3 {
		t.Fatalf("applyLimit(...,10) = %v, want 全部", got)
	}
	// 负数按 0 处理：JS 的 slice(0,-3) 会从尾部保留，那是 slice 的语义，
	// 不是「限制条数」的语义；这里选择返回空而不是越界。
	if got := applyLimit(items, -1); len(got) != 0 {
		t.Fatalf("applyLimit(...,-1) = %v, want 空", got)
	}

	turns := []Turn{{Text: "a"}, {Text: "b"}, {Text: "c"}}
	if got := sliceTurns(turns, 0, 2); len(got) != 2 || got[1].Text != "b" {
		t.Fatalf("sliceTurns(0,2) = %v", got)
	}
	if got := sliceTurns(turns, 2, 99); len(got) != 1 || got[0].Text != "c" {
		t.Fatalf("sliceTurns(2,99) = %v", got)
	}
	if got := sliceTurns(turns, 2, 1); len(got) != 0 {
		t.Fatalf("sliceTurns(2,1) = %v, want 空", got)
	}
}

// -----------------------------------------------------------------------------
// UTF-16 偏移量换算
// -----------------------------------------------------------------------------

func TestUTF16OffsetConversion(t *testing.T) {
	cases := []struct {
		text       string
		units      int
		wantByteAt int
	}{
		{"abc", 3, 3},
		{"汉字", 2, 6},
		{"a😀b", 4, 6}, // a(1) + 😀(2) + b(1)
		{"", 0, 0},
	}
	for _, tc := range cases {
		t.Run(tc.text, func(t *testing.T) {
			if got := utf16Length(tc.text); got != tc.units {
				t.Fatalf("utf16Length = %d, want %d", got, tc.units)
			}
			if got := unitToByte(tc.text, tc.units); got != tc.wantByteAt {
				t.Fatalf("unitToByte(全量) = %d, want %d", got, tc.wantByteAt)
			}
			if got := unitToByte(tc.text, 0); got != 0 {
				t.Fatalf("unitToByte(0) = %d, want 0", got)
			}
		})
	}

	// 边界落在代理对中间时向前取整到完整字符：Go 字符串表示不了孤立代理，
	// 这是本包与 JS 之间唯一不可避免的偏差。
	if got := unitToByte("a😀b", 2); got != 1 {
		t.Fatalf("unitToByte 落在代理对中间 = %d, want 1（取到星形字符之前）", got)
	}

	if got := unitSlice("汉字", 0, 1); got != "汉" {
		t.Fatalf("unitSlice = %q, want 汉", got)
	}
	if got := unitSlice("汉字", 1, 99); got != "字" {
		t.Fatalf("unitSlice 越界夹取 = %q, want 字", got)
	}
	if got := unitSlice("汉字", 2, 1); got != "" {
		t.Fatalf("unitSlice 空区间 = %q, want 空", got)
	}
}

// -----------------------------------------------------------------------------
// jsTrim
// -----------------------------------------------------------------------------

func TestJSTrimCoverage(t *testing.T) {
	// JS 的 WhiteSpace 含 U+FEFF（BOM），不含 U+0085；Go 的 unicode.IsSpace
	// 恰好相反。会话文件里 BOM 真的会出现。
	if got := jsTrim("\ufeff  hi  \ufeff"); got != "hi" {
		t.Fatalf("jsTrim = %q, want hi", got)
	}
	if got := jsTrim("\u3000hi\u3000"); got != "hi" {
		t.Fatalf("jsTrim（全角空格）= %q, want hi", got)
	}
	if got := jsTrim("\u0085hi\u0085"); got != "\u0085hi\u0085" {
		t.Fatalf("jsTrim 不应把 NEL 当作空白，得到 %q", got)
	}
}

// -----------------------------------------------------------------------------
// 路径编码
// -----------------------------------------------------------------------------

func TestClaudeProjectDirEscaping(t *testing.T) {
	got := claudeProjectDirFromCwd("/tmp/mem-api-project")
	want := filepath.Join(claudeProjectsDir(), "-tmp-mem-api-project")
	if absClean(got) != absClean(want) {
		t.Fatalf("= %q, want %q", got, want)
	}
}

func TestGrokCwdRoundTrip(t *testing.T) {
	cwd := "/Users/me/my project/子目录"
	dir := grokProjectDirFromCwd(cwd)
	if got := grokCwdFromProjectDir(filepath.Base(dir)); got != absClean(cwd) {
		t.Fatalf("往返 = %q, want %q", got, absClean(cwd))
	}
}

func TestGrokCwdFromInvalidDirName(t *testing.T) {
	if got := grokCwdFromProjectDir("bad%zz"); got != "" {
		t.Fatalf("非法百分号编码应返回空串，得到 %q", got)
	}
}

func TestExpandHome(t *testing.T) {
	home := homeDir()
	cases := map[string]string{
		"~":          home,
		"~/x":        filepath.Join(home, "x"),
		"~user/x":    "~user/x",
		"/abs/path":  "/abs/path",
		"relative/p": "relative/p",
	}
	for in, want := range cases {
		if got := expandHome(in); got != want {
			t.Fatalf("expandHome(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestHomeDirHonoursEnv 确认测试可以靠改环境变量把「家目录」挪到临时目录。
// 这层能力是所有端到端测试的前提。
func TestHomeDirHonoursEnv(t *testing.T) {
	fake := t.TempDir()
	t.Setenv("HOME", fake)
	if isWindows() {
		t.Setenv("USERPROFILE", fake)
	}
	if got := homeDir(); got != fake {
		t.Fatalf("homeDir() = %q, want %q", got, fake)
	}
	if got := claudeProjectsDir(); got != filepath.Join(fake, ".claude", "projects") {
		t.Fatalf("claudeProjectsDir() = %q", got)
	}
}
