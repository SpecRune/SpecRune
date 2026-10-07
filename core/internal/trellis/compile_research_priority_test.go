package trellis

import (
	"fmt"
	"strings"
	"testing"
)

// compile_research_priority_test.go 锁住需求规格 §57：research 装配的
// 主题优先加权轮转。优先包每轮取 1 个、普通包每 2 轮取 1 个（吞吐×2）；
// 无优先声明时逐位退化为 §54 纯轮转；拼错的包名必须告警而不是静默。

// compileForWithPriority 是 compileFor 的带优先包变体。
func compileForWithPriority(t *testing.T, root, taskDir string, priority []string) *CompileResult {
	t.Helper()
	res, err := CompileContext(CompileParams{RepoRoot: root, TaskRef: taskDir, Agent: "research", PriorityPkgs: priority})
	if err != nil {
		t.Fatalf("编译失败: %v", err)
	}
	return res
}

// TestInterleaveGroupsPureRoundRobin：无优先组时与 §54 纯轮转逐位一致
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
			t.Fatalf("纯轮转第 %d 位应为 %q，实际 %q（§54 逐位退化被破坏）", i, w, got[i].Rel)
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
		writeSpecFile(t, root, ".trellis/spec/"+pkg+"/index.md", "# "+pkg+" index\n")
		for i := 1; i <= 3; i++ {
			writeSpecFile(t, root, fmt.Sprintf(".trellis/spec/%s/topic%d.md", pkg, i), "# 正文\n")
		}
	}

	res := compileForWithPriority(t, root, taskDir, []string{"backend"})

	want := []string{
		// round 0：优先包与普通包各取第 0 个（index.md 入口保底同轮进）
		".trellis/spec/backend/index.md",
		".trellis/spec/desktop/index.md",
		".trellis/spec/frontend/index.md",
		".trellis/spec/guides/index.md",
		// round 1：只有优先包取（第 1 个）
		".trellis/spec/backend/topic1.md",
		// round 2：优先包取第 2 个 + 普通包取第 1 个
		".trellis/spec/backend/topic2.md",
		".trellis/spec/desktop/topic1.md",
		".trellis/spec/frontend/topic1.md",
		".trellis/spec/guides/topic1.md",
		// round 3：只有优先包（第 3 个，恰好取尽）
		".trellis/spec/backend/topic3.md",
		// round 4/5：普通包取第 2 个；round 6/7：第 3 个
		".trellis/spec/desktop/topic2.md",
		".trellis/spec/frontend/topic2.md",
		".trellis/spec/guides/topic2.md",
		".trellis/spec/desktop/topic3.md",
		".trellis/spec/frontend/topic3.md",
		".trellis/spec/guides/topic3.md",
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
	writeSpecFile(t, root, ".trellis/spec/backend/index.md", "# backend\n")
	writeSpecFile(t, root, ".trellis/spec/desktop/index.md", "# desktop\n")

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
