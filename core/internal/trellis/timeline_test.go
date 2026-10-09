package trellis

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// timelineFixture 建一个带开发者身份的临时仓库，返回仓库根。
func timelineFixture(t *testing.T, dev string) string {
	t.Helper()
	// Developer() 的第一顺位是环境变量，测试机若恰好设了它就会盖掉 .developer
	// 文件，让用例读到别人的身份。显式清空把优先级压回文件路径。
	t.Setenv(EnvDeveloper, "")
	root := t.TempDir()
	dir := filepath.Join(root, DirWorkflow, DirWorkspace, dev)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	body := "name=" + dev + "\ninitialized_at=2026-09-24T00:00:00\n"
	if err := os.WriteFile(filepath.Join(root, DirWorkflow, FileDeveloper), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// timelineEntry 按 generateSessionContent 的真实形状拼一条 journal 条目。
//
// 用真实形状而不是随手编的简写：解析器要是对标题行、字段锚或段落边界有误解，
// 只有喂真实形状的用例才拦得住。
func timelineEntry(num int, title, date, task, branch, status string, commits []string, next []string) string {
	var b strings.Builder
	b.WriteString("\n## Session " + strconv.Itoa(num) + ": " + title + "\n")
	b.WriteString("<!-- trellis-session: v=2 fp=deadbeefdeadbeef -->\n\n")
	b.WriteString("**Date**: " + date + "\n")
	b.WriteString("**Task**: " + task + "\n")
	if branch != "" {
		b.WriteString("**Branch**: `" + branch + "`\n")
	}
	b.WriteString("\n### Summary\n\n摘要正文。\n\n")
	b.WriteString("### Git Commits\n\n")
	if len(commits) == 0 {
		b.WriteString("(No commits - planning session)\n")
	} else {
		b.WriteString("| Hash | Message |\n|------|---------|\n")
		for _, c := range commits {
			b.WriteString("| `" + c + "` | 提交 " + c + " |\n")
		}
	}
	b.WriteString("\n### Status\n\n[OK] **" + status + "**\n")
	if len(next) > 0 {
		b.WriteString("\n### Next Steps\n\n")
		for _, n := range next {
			b.WriteString("- " + n + "\n")
		}
	}
	return b.String()
}

func writeJournalFile(t *testing.T, root, dev, name, body string) {
	t.Helper()
	dir := filepath.Join(root, DirWorkflow, DirWorkspace, dev)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestTimelineParsesFullEntry 覆盖字段齐全的常规条目。
func TestTimelineParsesFullEntry(t *testing.T) {
	root := timelineFixture(t, "alice")
	body := timelineEntry(7, "补齐 slug 派生缺口", "2026-10-02", "补齐 slug 缺口",
		"feature/slug", "Completed",
		[]string{"053edd6d0aa", "9f376cd1bb"},
		[]string{"把 --slug 改为必填"})
	writeJournalFile(t, root, "alice", "journal-1.md", body)

	entries := AllTimelineEntries(root)
	if len(entries) != 1 {
		t.Fatalf("应解析出 1 条，实际 %d 条", len(entries))
	}
	e := entries[0]
	// Num 是**投影序**（§49.5），不是 journal 原文的 `## Session 7:`。单文件
	// 单条目时投影为 1；原文编号只在正文里，读侧不再当序号用。
	if e.Num != 1 || e.Title != "补齐 slug 派生缺口" {
		t.Errorf("标题行解析错: %+v", e)
	}
	if e.Date != "2026-10-02" || e.Task != "补齐 slug 缺口" || e.Branch != "feature/slug" {
		t.Errorf("头部字段解析错: %+v", e)
	}
	if e.Status != "Completed" {
		t.Errorf("Status 应为 Completed，实际 %q", e.Status)
	}
	if len(e.Commits) != 2 || e.Commits[0] != "053edd6d0aa" {
		t.Errorf("commit 解析错: %+v", e.Commits)
	}
	if e.NextStep != "把 --slug 改为必填" {
		t.Errorf("NextStep 解析错: %q", e.NextStep)
	}
}

// TestTimelineToleranceForMissingFields 覆盖「旧条目字段不齐」这一现实。
//
// 实测 36 条历史里 Next Steps 只有 11 条有——缺字段是常态，不该报错，更不该整条丢弃。
func TestTimelineToleranceForMissingFields(t *testing.T) {
	root := timelineFixture(t, "alice")
	// 只有标题与 Date：没有 Task / Branch / Status / commits / Next Steps。
	writeJournalFile(t, root, "alice", "journal-1.md",
		"\n## Session 3: 早期条目\n**Date**: 2026-09-20\n\n### Status\n\n[OK] **Completed**\n")

	entries := AllTimelineEntries(root)
	if len(entries) != 1 {
		t.Fatalf("缺字段的条目也该被解析出来，实际 %d 条", len(entries))
	}
	e := entries[0]
	if e.Num != 1 || e.Title != "早期条目" || e.Date != "2026-09-20" {
		t.Errorf("已有字段不该丢: %+v", e)
	}
	if e.Task != "" || e.Branch != "" || e.NextStep != "" || len(e.Commits) != 0 {
		t.Errorf("缺失字段应留空而非编造: %+v", e)
	}
	if e.Status != "Completed" {
		t.Errorf("Status 应仍能解析: %q", e.Status)
	}
}

// TestTimelineCRLFJournal 是 CRLF 回归锚。
//
// 本仓在 Windows 上写 journal 是 CRLF。若 commit oid 被尾随 `\r` 粘住，
// 下游任何 `git show <oid>` 都会失败——且症状在注入摘要里完全看不出来。
func TestTimelineCRLFJournal(t *testing.T) {
	root := timelineFixture(t, "alice")
	body := timelineEntry(5, "换行符回归", "2026-10-01", "CRLF",
		"master", "Completed", []string{"abc1234def"}, nil)
	writeJournalFile(t, root, "alice", "journal-1.md",
		strings.ReplaceAll(body, "\n", "\r\n"))

	entries := AllTimelineEntries(root)
	if len(entries) != 1 {
		t.Fatalf("CRLF 文件也应解析出 1 条，实际 %d", len(entries))
	}
	e := entries[0]
	if len(e.Commits) != 1 {
		t.Fatalf("commit 应解析出 1 条: %+v", e.Commits)
	}
	if got := e.Commits[0]; got != "abc1234def" {
		t.Errorf("commit 被 CRLF 污染: %q（含回车 = %v）", got, strings.ContainsAny(got, "\r\n"))
	}
	if strings.ContainsAny(e.Title+e.Status+e.Date, "\r\n") {
		t.Errorf("标题/状态/日期含行尾残留: %+v", e)
	}
}

// TestTimelineNumericOrderAcrossRotation 是本文件最重要的用例。
//
// 轮转后文件名是 journal-10、journal-11……字典序会把 journal-10 排到 journal-2 前面，
// 于是「最近 3 条」变成 1、10、11——**看起来完全正常，错误只在编号层面不可见**。
func TestTimelineNumericOrderAcrossRotation(t *testing.T) {
	root := timelineFixture(t, "alice")
	for n := 1; n <= 12; n++ {
		writeJournalFile(t, root, "alice", "journal-"+strconv.Itoa(n)+".md",
			timelineEntry(n, "会话"+strconv.Itoa(n), "2026-10-01", "任务"+strconv.Itoa(n),
				"master", "Completed", nil, nil))
	}

	all := AllTimelineEntries(root)
	if len(all) != 12 {
		t.Fatalf("应解析出 12 条，实际 %d", len(all))
	}
	for i, e := range all {
		if e.Num != i+1 {
			t.Fatalf("AllTimelineEntries 必须严格升序，第 %d 位是 Session %d", i+1, e.Num)
		}
	}

	recent := RecentTimeline(root, 3)
	if len(recent) != 3 {
		t.Fatalf("limit=3 应得 3 条，实际 %d", len(recent))
	}
	if recent[0].Num != 12 || recent[1].Num != 11 || recent[2].Num != 10 {
		t.Errorf("RecentTimeline 应取最新 3 条且降序，实际 %d,%d,%d",
			recent[0].Num, recent[1].Num, recent[2].Num)
	}
}

// TestTimelineIgnoresNonJournalFiles 确认 index.md 这类文件不参与时间线。
//
// 顺带记录一个既有判据：`journalFiles()` 的收录条件是 `journal-` 前缀
// （session.go:525），尾部数字只用于排序。所以手写的 `journal-readme.md` 会被收录
// 并以 num=0 排到最旧位。读侧**刻意不另立过滤规则**——与写侧共用同一个
// 「什么算 journal 文件」的定义，两侧各判一次必然分叉。
func TestTimelineIgnoresNonJournalFiles(t *testing.T) {
	root := timelineFixture(t, "alice")
	writeJournalFile(t, root, "alice", "journal-1.md",
		timelineEntry(1, "正式条目", "2026-10-01", "t", "master", "Completed", nil, nil))
	writeJournalFile(t, root, "alice", "index.md", "索引不含条目\n")

	all := AllTimelineEntries(root)
	if len(all) != 1 || all[0].Num != 1 {
		t.Fatalf("index.md 不该被解析成条目，实际 %+v", all)
	}
}

// TestTimelineEntryBodyLookup 覆盖 --session 的命中与未命中。
func TestTimelineEntryBodyLookup(t *testing.T) {
	root := timelineFixture(t, "alice")
	writeJournalFile(t, root, "alice", "journal-1.md",
		timelineEntry(4, "要查的会话", "2026-10-01", "t4", "master", "Completed", nil, []string{"接着做 X"}))

	// 单条时投影序号为 1；正文仍是 journal 原文（含 `## Session 4:`）。
	body, ok := TimelineEntryBody(root, 1)
	if !ok {
		t.Fatal("投影序号 1 应命中")
	}
	if !strings.Contains(body, "## Session 4: 要查的会话") {
		t.Errorf("正文应含标题行，实际: %q", body)
	}
	if !strings.Contains(body, "接着做 X") {
		t.Errorf("正文应含 Next Steps 内容，实际: %q", body)
	}
	if _, ok := TimelineEntryBody(root, 99); ok {
		t.Error("不存在的序号不该命中")
	}
}

// writeSessionRecord 写一条记录到 `.specrune/sessions/<id>.md`。
func writeSessionRecord(t *testing.T, root string, rec SessionRecord) {
	t.Helper()
	dir := SessionRecordsDir(root)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, rec.ID+".md"),
		[]byte(renderSessionRecord(rec)), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestTimelineMergesRecordsAndLegacy 锁住双代合并（R4）：新记录与旧 journal 按
// 时间混排，投影序号连续（旧→新）。
func TestTimelineMergesRecordsAndLegacy(t *testing.T) {
	root := timelineFixture(t, "alice")
	// legacy：2026-10-01 的两条（同日，靠文件号+条目序打破）。
	writeJournalFile(t, root, "alice", "journal-1.md",
		timelineEntry(1, "旧会话一", "2026-10-01", "t1", "master", "Completed", nil, nil)+
			timelineEntry(2, "旧会话二", "2026-10-01", "t2", "master", "Completed", nil, nil))
	// 新记录：2026-10-08、2026-10-09 各一条。
	writeSessionRecord(t, root, SessionRecord{
		Schema: 1, ID: "20261008T000000-aaaa", Created: "2026-10-08T00:00:00+08:00",
		Title: "记录一", Status: "Completed",
	})
	writeSessionRecord(t, root, SessionRecord{
		Schema: 1, ID: "20261009T000000-bbbb", Created: "2026-10-09T00:00:00+08:00",
		Title: "记录二", Status: "Completed",
	})

	all := AllTimelineEntries(root)
	if len(all) != 4 {
		t.Fatalf("应合并出 4 条，实际 %d: %+v", len(all), all)
	}
	for i, want := range []string{"旧会话一", "旧会话二", "记录一", "记录二"} {
		if all[i].Num != i+1 || all[i].Title != want {
			t.Fatalf("第 %d 位应为 #%d %q，实际 %+v", i+1, i+1, want, all[i])
		}
	}

	recent := RecentTimeline(root, 2)
	if len(recent) != 2 || recent[0].Num != 4 || recent[1].Num != 3 {
		t.Fatalf("最近两条应为 #4 #3（降序），实际 %+v", recent)
	}

	// 记录正文按投影位置可取回（文件全文）。
	body, ok := TimelineEntryBody(root, 3)
	if !ok || !strings.Contains(body, "title: 记录一") {
		t.Fatalf("投影 3 应取回记录一原文，实际 ok=%v body=%q", ok, body)
	}
}

// TestTimelineRecordsOnly 无 journal 时纯记录也能投影。
func TestTimelineRecordsOnly(t *testing.T) {
	root := timelineFixture(t, "alice")
	writeSessionRecord(t, root, SessionRecord{
		Schema: 1, ID: "20261008T000000-aaaa", Created: "2026-10-08T00:00:00+08:00",
		Title: "只有记录", Status: "Completed",
	})
	all := AllTimelineEntries(root)
	if len(all) != 1 || all[0].Num != 1 || all[0].Title != "只有记录" {
		t.Fatalf("纯记录应投影为 #1，实际 %+v", all)
	}
}

// TestTimelineNoJournalOrIdentity 覆盖两个空态：没有 journal、没有开发者身份。
func TestTimelineNoJournalOrIdentity(t *testing.T) {
	root := timelineFixture(t, "alice") // 有身份、无 journal 文件
	if got := AllTimelineEntries(root); len(got) != 0 {
		t.Errorf("无 journal 时应为空，实际 %+v", got)
	}
	if got := RecentTimeline(root, 3); len(got) != 0 {
		t.Errorf("无 journal 时 RecentTimeline 应为空，实际 %+v", got)
	}
	if _, ok := TimelineEntryBody(root, 1); ok {
		t.Error("无 journal 时不该命中任何条目")
	}

	// 未初始化：Developer() 返回空，WorkspaceDir 返回空串。
	t.Setenv(EnvDeveloper, "")
	if got := RecentTimeline(t.TempDir(), 3); len(got) != 0 {
		t.Errorf("无身份时 RecentTimeline 应为空且不 panic，实际 %+v", got)
	}
}

// TestBuildSessionContextCarriesTimeline 锁住「磁盘 → 注入」的接线本身。
//
// 本文件其余用例都只测解析与渲染，两端各自为政：解析用例直接调 RecentTimeline，
// 渲染用例手工构造 SessionContext{Timeline: ...}。**中间那一行接线没人测**——
// 变异验证：把 BuildSessionContext 里的 ctx.Timeline 赋值注释掉，全套测试照样绿，
// 而真实仓库的注���里会静悄悄地少掉整段 RECENT SESSIONS。
//
// 这正是 quality-guidelines 记的那类失败：每个函数都绿，结论是假的。
// 所以这里必须从磁盘出发、走真实入口，而不是再拼一个 struct。
func TestBuildSessionContextCarriesTimeline(t *testing.T) {
	// SPECRUNE_REPO 会盖过 repoRoot（仓库定位顺序：--repo → 环境变量 → CWD 向上找），
	// 开发机上恰好设了它就会让用例读到真实仓库。压回空串让定位只认显式入参。
	t.Setenv("SPECRUNE_REPO", "")
	root := timelineFixture(t, "alice")
	writeJournalFile(t, root, "alice", "journal-1.md",
		timelineEntry(9, "接线用例", "2026-10-02", "接线任务", "master", "Completed",
			[]string{"abc1234def"}, []string{"接着接线"}))

	ctx, err := BuildSessionContext(root, "", SessionBuildOptions{})
	if err != nil {
		t.Fatalf("BuildSessionContext: %v", err)
	}
	if len(ctx.Timeline) != 1 {
		t.Fatalf("ctx.Timeline 应有 1 条，实际 %d 条（接线没生效？）", len(ctx.Timeline))
	}
	if ctx.Timeline[0].Num != 1 || ctx.Timeline[0].Title != "接线用例" {
		t.Errorf("接进来的条目不对: %+v", ctx.Timeline[0])
	}

	// 再走一步渲染：注入面确实能看到它，而 default 面看不到。
	stable := RenderSessionStable(ctx, &Config{})
	if !strings.Contains(stable, "## RECENT SESSIONS") || !strings.Contains(stable, "#1 ") {
		t.Errorf("stable 段应含磁盘上的最近会话:\n%s", stable)
	}
	if strings.Contains(RenderSessionText(ctx, &Config{}), "RECENT SESSIONS") {
		t.Error("default 段不该出现时间线（逐字节对齐上游）")
	}
}

// TestBuildSessionContextEmptyTimelineWhenNoJournal 无 journal 时接线产出空切片，
// 渲染面据此整段省略——接线存在但没数据，与接线不存在是两回事。
func TestBuildSessionContextEmptyTimelineWhenNoJournal(t *testing.T) {
	t.Setenv("SPECRUNE_REPO", "")
	root := timelineFixture(t, "alice") // 有身份、无 journal 文件

	ctx, err := BuildSessionContext(root, "", SessionBuildOptions{})
	if err != nil {
		t.Fatalf("BuildSessionContext: %v", err)
	}
	if len(ctx.Timeline) != 0 {
		t.Errorf("无 journal 时 ctx.Timeline 应为空，实际 %+v", ctx.Timeline)
	}
	if stable := RenderSessionStable(ctx, &Config{}); strings.Contains(stable, "RECENT SESSIONS") {
		t.Errorf("无条目时不该输出空标题:\n%s", stable)
	}
}

// TestRenderTimelineLinesShape 锁住摘要行的字段与截断。
func TestRenderTimelineLinesShape(t *testing.T) {
	lines := RenderTimelineLines([]TimelineEntry{
		{Num: 12, Title: "短标题", Date: "2026-10-02", Task: "补齐写侧",
			Status: "Completed", Commits: []string{"9f376cd1bb"}, NextStep: "跑一次真实 record"},
		{Num: 11, Title: "只有标题的条目"},
	})
	if len(lines) != 2 {
		t.Fatalf("应渲染 2 行，实际 %d", len(lines))
	}
	l := lines[0]
	for _, want := range []string{"#12", "2026-10-02", "短标题", "task=补齐写侧", "Completed", "9f376cd", "next: 跑一次真实 record"} {
		if !strings.Contains(l, want) {
			t.Errorf("摘要行缺 %q: %s", want, l)
		}
	}
	// 无字段的条目不该渲染出空的 `task=` / ` · ` 尾巴。
	if strings.Contains(lines[1], "task=") || strings.HasSuffix(lines[1], " ·") {
		t.Errorf("缺字段时不该留下空占位: %q", lines[1])
	}
}

// TestRenderTimelineTruncatesByRune 是中文截断的回归锚。
//
// 按字节截断会把 UTF-8 汉字切成乱码，而本仓 journal 的标题与任务名全是中文。
func TestRenderTimelineTruncatesByRune(t *testing.T) {
	long := strings.Repeat("会", 60)
	line := RenderTimelineLines([]TimelineEntry{{
		Num: 1, Title: long, Task: long, NextStep: long, Status: "Completed",
	}})[0]

	if strings.Contains(line, "�") {
		t.Errorf("截断产生了非法 UTF-8: %q", line)
	}
	if n := len([]rune(strings.TrimPrefix(line, "#1 "))); n > 220 {
		t.Errorf("截断后仍过长（%d rune）: %q", n, line)
	}
	if !strings.Contains(line, "…") {
		t.Errorf("超长字段应带省略号: %q", line)
	}
}

// TestRenderTimelineSearchMatchesRenderedLine 覆盖 --grep 的判定口径。
func TestRenderTimelineSearchMatchesRenderedLine(t *testing.T) {
	entries := []TimelineEntry{
		{Num: 2, Title: "修好了 slug 缺口", Status: "Completed", NextStep: "改文档"},
		{Num: 1, Title: "无关会话", Status: "Completed"},
	}
	got := RenderTimelineSearch(entries, "slug")
	if len(got) == 0 || !strings.Contains(got[0], "#2") {
		t.Fatalf("关键词应命中标题含 slug 的条目: %+v", got)
	}
	if strings.Contains(strings.Join(got, "\n"), "#1") {
		t.Errorf("不该命中无关条目: %+v", got)
	}
	if len(RenderTimelineSearch(entries, "")) != 0 {
		t.Error("空关键词不该产出结果")
	}
}
