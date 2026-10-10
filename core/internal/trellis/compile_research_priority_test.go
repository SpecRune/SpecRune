package trellis

import (
	"fmt"
	"strings"
	"testing"
)

// compile_research_priority_test.go 锁住 req:injection-chain#research-package-priority：research 装配的
// 主题优先加权轮转。优先包每轮取 1 个、普通包每 2 轮取 1 个（吞吐×2）；
// 无优先声明时逐位退化为 req:sessions-memory#journal-to-session-conversion 纯轮转；拼错的包名必须告警而不是静默。

// compileForWithPriority 是 compileFor 的带优先包变体。
func compileForWithPriority(t *testing.T, root, taskDir string, priority []string) *CompileResult {
	t.Helper()
	res, err := CompileContext(CompileParams{RepoRoot: root, TaskRef: taskDir, Agent: "research", PriorityPkgs: priority})
	if err != nil {
		t.Fatalf("编译失败: %v", err)
	}
	return res
}

// TestInterleaveGroupsPureRoundRobin：无优先组时与 req:sessions-memory#journal-to-session-conversion 纯轮转逐位一致
// ——退化保护。加权分支再聪明，也不许改变「没声明主题」时的既有装配。
func TestInterleaveGroupsPureRoundRobin(t *testing.T) {
	file := func(name string) candidate { return candidate{Rel: name} }
	group := func(n int, prefix string) pkgGroup {
		g := pkgGroup{}
		for i := 0; i < n; i++ {
			g.files = append(g.files, file(fmt.Sprintf("%s%d", prefix, i)))
		}
		return g
	}
	groups := []pkgGroup{group(3, "b"), group(2, "d"), group(1, "f")}

	got := interleaveGroups(groups)
	want := []string{"b0", "d0", "f0", "b1", "d1", "b2"}
	if len(got) != len(want) {
		t.Fatalf("纯轮转应出 %d 条，实际 %d: %v", len(want), len(got), entryFiles(&CompileResult{Entries: snapshotEntries(got)}))
	}
	for i, w := range want {
		if got[i].Rel != w {
			t.Fatalf("纯轮转第 %d 位应为 %q，实际 %q（req:sessions-memory#journal-to-session-conversion 逐位退化被破坏）", i, w, got[i].Rel)
		}
	}
}

func snapshotEntries(cands []candidate) []SnapshotEntry {
	out := make([]SnapshotEntry, 0, len(cands))
	for _, c := range cands {
		out = append(out, SnapshotEntry{File: c.Rel})
	}
	return out
}

// TestCompileResearchPriorityThroughput：优先包声明后装配序变为加权轮转
// ——优先包每轮 1 个、普通包每 2 轮 1 个。序列逐位断言（预算放开、不裁剪，
// 装配序即 Entries 序），吞吐×2 由序列直接蕴含。
func TestCompileResearchPriorityThroughput(t *testing.T) {
	root, taskDir := compileFixture(t, "research-priority")
	pkgs := []string{"backend", "desktop", "frontend", "guides"}
	for _, pkg := range pkgs {
		writeSpecFile(t, root, ".specrune/spec/"+pkg+"/index.md", "# "+pkg+" index\n")
		for i := 1; i <= 3; i++ {
			writeSpecFile(t, root, fmt.Sprintf(".specrune/spec/%s/topic%d.md", pkg, i), "# 正文\n")
		}
	}

	res := compileForWithPriority(t, root, taskDir, []string{"backend"})

	want := []string{
		// round 0：优先包与普通包各取第 0 个（index.md 入口保底同轮进）
		".specrune/spec/backend/index.md",
		".specrune/spec/desktop/index.md",
		".specrune/spec/frontend/index.md",
		".specrune/spec/guides/index.md",
		// round 1：只有优先包取（第 1 个）
		".specrune/spec/backend/topic1.md",
		// round 2：优先包取第 2 个 + 普通包取第 1 个
		".specrune/spec/backend/topic2.md",
		".specrune/spec/desktop/topic1.md",
		".specrune/spec/frontend/topic1.md",
		".specrune/spec/guides/topic1.md",
		// round 3：只有优先包（第 3 个，恰好取尽）
		".specrune/spec/backend/topic3.md",
		// round 4/5：普通包取第 2 个；round 6/7：第 3 个
		".specrune/spec/desktop/topic2.md",
		".specrune/spec/frontend/topic2.md",
		".specrune/spec/guides/topic2.md",
		".specrune/spec/desktop/topic3.md",
		".specrune/spec/frontend/topic3.md",
		".specrune/spec/guides/topic3.md",
	}
	got := entryFiles(res)
	if len(got) != len(want) {
		t.Fatalf("应装配 %d 条，实际 %d: %v", len(want), len(got), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("第 %d 位应为 %q，实际 %q\n全序: %v", i, want[i], got[i], got)
		}
	}
}

// TestCompileResearchPriorityTypoWarns：拼错的包名进 Warnings（不静默——
// 「以为优先了实际没有」比不传更糟），合法的包照常生效。
func TestCompileResearchPriorityTypoWarns(t *testing.T) {
	root, taskDir := compileFixture(t, "research-typo")
	writeSpecFile(t, root, ".specrune/spec/backend/index.md", "# backend\n")
	writeSpecFile(t, root, ".specrune/spec/desktop/index.md", "# desktop\n")

	res := compileForWithPriority(t, root, taskDir, []string{"backend", "no-such-pkg"})

	found := false
	for _, w := range res.Warnings {
		if strings.Contains(w, "no-such-pkg") {
			found = true
		}
	}
	if !found {
		t.Fatalf("拼错的优先包应告警，实际 Warnings: %v", res.Warnings)
	}
	// 合法包仍生效：backend 的 index 在 desktop 之前没有被顶掉——
	// 两包各只有 index，轮转保底下都进；合法性以 Warnings 不含 backend 验证。
	for _, w := range res.Warnings {
		if strings.Contains(w, "backend") {
			t.Fatalf("合法包 backend 不应告警: %v", res.Warnings)
		}
	}
}

// TestCompileAdoptsLatestDispatchPriority：两本账闭环——dispatch 落了带
// 信号的底单，裸 compile（--package 未声明）自动采用该底单的优先包；
// 显式 --package 优先，底单不覆盖人的决定。Block 与「显式传同参数」
// 逐字节相等，等价性由对照锁死，不靠重新推导装配序。
func TestCompileAdoptsLatestDispatchPriority(t *testing.T) {
	root, taskDir := compileFixture(t, "adopt")
	writeSpecFile(t, root, ".specrune/spec/backend/index.md", "# backend\n")
	writeSpecFile(t, root, ".specrune/spec/desktop/index.md", "# desktop\n")

	if _, err := Dispatch(root, taskDir, "desktop-remote-terminal", nil); err != nil {
		t.Fatal(err)
	}

	// 显式优先：底单记 desktop、显式要 backend——不采用底单。
	res, err := CompileContext(CompileParams{
		RepoRoot: root, TaskRef: taskDir, Agent: "research", PriorityPkgs: []string{"backend"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if hasPrefixIn(res.Warnings, "已采用派发底单") {
		t.Fatalf("显式 --package 优先，不应采用底单: %v", res.Warnings)
	}
	if res.Block != compileForWithPriority(t, root, taskDir, []string{"backend"}).Block {
		t.Fatal("显式声明的编译不应受底单影响")
	}

	// 裸 compile：采用底单的 desktop，采用来源进 Warnings。
	res, err = CompileContext(CompileParams{RepoRoot: root, TaskRef: taskDir, Agent: "research"})
	if err != nil {
		t.Fatal(err)
	}
	if !hasPrefixIn(res.Warnings, "已采用派发底单") || !strings.Contains(strings.Join(res.Warnings, " "), "desktop") {
		t.Fatalf("裸 compile 应采用底单优先包并出声: %v", res.Warnings)
	}
	if res.Block != compileForWithPriority(t, root, taskDir, []string{"desktop"}).Block {
		t.Fatal("底单回填的编译应与显式声明同参数等价（Block 逐字节相等）")
	}

	// 无底单的任务不回填：退化为既有纯轮转，无采用告警。
	root2, taskDir2 := compileFixture(t, "adopt-none")
	writeSpecFile(t, root2, ".specrune/spec/backend/index.md", "# backend\n")
	writeSpecFile(t, root2, ".specrune/spec/desktop/index.md", "# desktop\n")
	res, err = CompileContext(CompileParams{RepoRoot: root2, TaskRef: taskDir2, Agent: "research"})
	if err != nil {
		t.Fatal(err)
	}
	if hasPrefixIn(res.Warnings, "已采用派发底单") {
		t.Fatalf("无底单不应有采用告警: %v", res.Warnings)
	}
}

// TestDispatchBlankDoesNotInheritStalePriority：派发语境的「无信号」是
// 显式结论——本单不继承上一张底单的主题加权（否则上下文加权了、底单
// 却记空，两本账反向断裂），最近无信号底单也不让后续裸 compile 回溯
// 更早的信号。
func TestDispatchBlankDoesNotInheritStalePriority(t *testing.T) {
	root, taskDir := compileFixture(t, "blank")
	writeSpecFile(t, root, ".specrune/spec/backend/index.md", "# backend\n")
	writeSpecFile(t, root, ".specrune/spec/desktop/index.md", "# desktop\n")

	if _, err := Dispatch(root, taskDir, "desktop-remote-terminal", nil); err != nil {
		t.Fatal(err)
	}
	// 连发两单，靠亚秒精度让「最新」判定确定指向后一单（曾用 Sleep 隔开）。
	rec, err := Dispatch(root, taskDir, "plain-topic", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(rec.PriorityPkgs) != 0 {
		t.Fatalf("无信号派发不应继承旧底单主题，实际 %v", rec.PriorityPkgs)
	}

	// 最近底单无信号：裸 compile 不回溯更早的 desktop 信号。
	res, err := CompileContext(CompileParams{RepoRoot: root, TaskRef: taskDir, Agent: "research"})
	if err != nil {
		t.Fatal(err)
	}
	if hasPrefixIn(res.Warnings, "已采用派发底单") {
		t.Fatalf("最近底单无信号时不应采用更早的信号: %v", res.Warnings)
	}
	if res.Block != compileForWithPriority(t, root, taskDir, []string{}).Block {
		t.Fatal("无信号裸编译应等于纯轮转形态")
	}
}
