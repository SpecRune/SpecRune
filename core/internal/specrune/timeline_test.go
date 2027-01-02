package specrune

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"specrune/internal/config"
	"specrune/internal/disk"
	"specrune/internal/project"
	"specrune/internal/session"
)

// timelineFixture 建一个带开发者身份的临时仓库，返回仓库根。
func timelineFixture(t *testing.T, dev string) string {
	t.Helper()
	// Developer() 的第一顺位是环境变量，测试机若恰好设了它就会盖掉 .developer
	// 文件，让用例读到别人的身份。显式清空把优先级压回文件路径。
	t.Setenv(disk.EnvDeveloper, "")
	root := t.TempDir()
	dir := filepath.Join(root, disk.DirWorkflow, disk.DirWorkspace, dev)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	body := "name=" + dev + "\ninitialized_at=2026-09-24T00:00:00\n"
	if err := os.WriteFile(filepath.Join(root, disk.DirWorkflow, disk.FileDeveloper), []byte(body), 0o644); err != nil {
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
	b.WriteString("<!-- " + disk.LegacyJournalMarker + " v=2 fp=deadbeefdeadbeef -->\n\n")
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
	dir := filepath.Join(root, disk.DirWorkflow, disk.DirWorkspace, dev)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestTimelineParsesRecordFields 覆盖字段齐全的常规记录。
func TestTimelineParsesRecordFields(t *testing.T) {
	root := timelineFixture(t, "alice")
	writeSessionRecord(t, root, session.SessionRecord{
		Schema: 1, ID: "20261002T000000-aaaa", Created: "2026-10-02T00:00:00+08:00",
		Title: "补齐 slug 派生缺口", Task: "补齐 slug 缺口", Branch: "feature/slug",
		Status:    "Completed",
		Commits:   []session.CommitEvidence{{OID: "053edd6d0aa"}, {OID: "9f376cd1bb"}},
		NextSteps: []string{"把 --slug 改为必填"},
	})

	entries := session.AllTimelineEntries(root)
	if len(entries) != 1 {
		t.Fatalf("应解析出 1 条，实际 %d 条", len(entries))
	}
	e := entries[0]
	// Num 是**投影序**（req:sessions-memory#read-side-single-generation），不是记录文件名。单条时投影为 1。
	if e.Num != 1 || e.Title != "补齐 slug 派生缺口" {
		t.Errorf("标题解析错: %+v", e)
	}
	if e.Date != "2026-10-02" || e.Task != "补齐 slug 缺口" || e.Branch != "feature/slug" {
		t.Errorf("frontmatter 字段解析错: %+v", e)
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

// TestTimelineToleranceForMissingFields 覆盖「字段不齐」这一现实。
//
// 实测 36 条历史里 Next Steps 只有 11 条有——缺字段是常态，不该报错，更不该整条丢弃。
func TestTimelineToleranceForMissingFields(t *testing.T) {
	root := timelineFixture(t, "alice")
	// 只有标题与 created：没有 Task / Branch / commits / Next Steps。
	writeSessionRecord(t, root, session.SessionRecord{
		Schema: 1, ID: "20260920T000000-bbbb", Created: "2026-09-20T00:00:00+08:00",
		Title: "早期条目", Status: "Completed",
	})

	entries := session.AllTimelineEntries(root)
	if len(entries) != 1 {
		t.Fatalf("缺字段的记录也该被解析出来，实际 %d 条", len(entries))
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

// TestTimelineCRLFRecord 是 CRLF 回归锚。
//
// 本仓在 Windows 上写记录是 CRLF。若 commit oid 被尾随 `\r` 粘住，下游任何
// `git show <oid>` 都会失败——且症状在注入摘要里完全看不出来。
func TestTimelineCRLFRecord(t *testing.T) {
	root := timelineFixture(t, "alice")
	rec := session.SessionRecord{
		Schema: 1, ID: "20261001T000000-cccc", Created: "2026-10-01T00:00:00+08:00",
		Title: "换行符回归", Task: "CRLF", Branch: "master", Status: "Completed",
		Commits: []session.CommitEvidence{{OID: "abc1234def"}},
	}
	dir := session.SessionRecordsDir(root)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	body := strings.ReplaceAll(session.RenderSessionRecord(rec), "\n", "\r\n")
	if err := os.WriteFile(filepath.Join(dir, rec.ID+".md"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}

	entries := session.AllTimelineEntries(root)
	if len(entries) != 1 {
		t.Fatalf("CRLF 记录也应解析出 1 条，实际 %d", len(entries))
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

// TestTimelineOrdersRecordsByCreated 是单代排序的核心用例。
//
// 记录文件名是 UTC 时间戳，但投影序由 `created` 稳定排序决定（同刻以记录 ID
// 兜底）。这里刻意让写入顺序与时间序相反，保证排序真的在看 `created`。
func TestTimelineOrdersRecordsByCreated(t *testing.T) {
	root := timelineFixture(t, "alice")
	for i := 12; i >= 1; i-- {
		writeSessionRecord(t, root, session.SessionRecord{
			Schema:  1,
			ID:      "20261001T00" + pad2(i) + "00-" + pad2(i) + "00",
			Created: "2026-10-01T00:" + pad2(i) + ":00+08:00",
			Title:   "会话" + pad2(i), Task: "任务" + pad2(i), Branch: "master", Status: "Completed",
		})
	}

	all := session.AllTimelineEntries(root)
	if len(all) != 12 {
		t.Fatalf("应解析出 12 条，实际 %d", len(all))
	}
	for i, e := range all {
		want := "会话" + pad2(i+1)
		if e.Num != i+1 || e.Title != want {
			t.Fatalf("AllTimelineEntries 必须按 created 严格升序：第 %d 位是 %q（want %q）", i+1, e.Title, want)
		}
	}

	recent := session.RecentTimeline(root, 3)
	if len(recent) != 3 {
		t.Fatalf("limit=3 应得 3 条，实际 %d", len(recent))
	}
	if recent[0].Num != 12 || recent[1].Num != 11 || recent[2].Num != 10 {
		t.Errorf("RecentTimeline 应取最新 3 条且降序，实际 %d,%d,%d",
			recent[0].Num, recent[1].Num, recent[2].Num)
	}
}

func pad2(n int) string {
	if n < 10 {
		return "0" + strconv.Itoa(n)
	}
	return strconv.Itoa(n)
}

// TestTimelineIgnoresMalformedFiles 确认会话目录里无法解析的文件不参与时间线。
// 读侧只认「能解析成记录」的文件（缺闭合 frontmatter / 缺 id 的跳过，见
// sessionrecord.go）；`index.md` 这类非记录文件因此被自然排除。
func TestTimelineIgnoresMalformedFiles(t *testing.T) {
	root := timelineFixture(t, "alice")
	writeSessionRecord(t, root, session.SessionRecord{
		Schema: 1, ID: "20261001T000000-aaaa", Created: "2026-10-01T00:00:00+08:00",
		Title: "正式记录", Status: "Completed",
	})
	dir := session.SessionRecordsDir(root)
	if err := os.WriteFile(filepath.Join(dir, "index.md"), []byte("索引不含 frontmatter\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	all := session.AllTimelineEntries(root)
	if len(all) != 1 || all[0].Num != 1 || all[0].Title != "正式记录" {
		t.Fatalf("非记录文件不该被解析成条目，实际 %+v", all)
	}
}

// TestTimelineEntryBodyLookup 覆盖 --session 的命中与未命中。
func TestTimelineEntryBodyLookup(t *testing.T) {
	root := timelineFixture(t, "alice")
	writeSessionRecord(t, root, session.SessionRecord{
		Schema: 1, ID: "20261001T000000-dddd", Created: "2026-10-01T00:00:00+08:00",
		Title: "要查的会话", Task: "t4", Status: "Completed",
		NextSteps: []string{"接着做 X"},
	})

	body, ok := session.TimelineEntryBody(root, 1)
	if !ok {
		t.Fatal("投影序号 1 应命中")
	}
	if !strings.Contains(body, "title: 要查的会话") {
		t.Errorf("正文应含记录 frontmatter，实际: %q", body)
	}
	if !strings.Contains(body, "接着做 X") {
		t.Errorf("正文应含 Next Steps 内容，实际: %q", body)
	}
	if _, ok := session.TimelineEntryBody(root, 99); ok {
		t.Error("不存在的序号不该命中")
	}
}

// TestTimelineOrdersRecordsAcrossDates 覆盖跨天排序：早期记录排在前，最新在尾。
func TestTimelineOrdersRecordsAcrossDates(t *testing.T) {
	root := timelineFixture(t, "alice")
	writeSessionRecord(t, root, session.SessionRecord{
		Schema: 1, ID: "20261008T000000-aaaa", Created: "2026-10-08T00:00:00+08:00",
		Title: "记录一", Status: "Completed",
	})
	writeSessionRecord(t, root, session.SessionRecord{
		Schema: 1, ID: "20261009T000000-bbbb", Created: "2026-10-09T00:00:00+08:00",
		Title: "记录二", Status: "Completed",
	})

	all := session.AllTimelineEntries(root)
	if len(all) != 2 {
		t.Fatalf("应解析出 2 条，实际 %d: %+v", len(all), all)
	}
	for i, want := range []string{"记录一", "记录二"} {
		if all[i].Num != i+1 || all[i].Title != want {
			t.Fatalf("第 %d 位应为 #%d %q，实际 %+v", i+1, i+1, want, all[i])
		}
	}

	recent := session.RecentTimeline(root, 1)
	if len(recent) != 1 || recent[0].Num != 2 {
		t.Fatalf("最近一条应为 #2（降序），实际 %+v", recent)
	}
}

// TestTimelineRecordsOnly 无 journal 时纯记录也能投影。
func TestTimelineRecordsOnly(t *testing.T) {
	root := timelineFixture(t, "alice")
	writeSessionRecord(t, root, session.SessionRecord{
		Schema: 1, ID: "20261008T000000-aaaa", Created: "2026-10-08T00:00:00+08:00",
		Title: "只有记录", Status: "Completed",
	})
	all := session.AllTimelineEntries(root)
	if len(all) != 1 || all[0].Num != 1 || all[0].Title != "只有记录" {
		t.Fatalf("纯记录应投影为 #1，实际 %+v", all)
	}
}

// TestTimelineIgnoresUnconvertedJournal 钉住读侧已收敛为单代：未迁移的旧 journal
// 对读侧完全不可见，只有经转换器变成记录后才出现。
//
// 这是「读侧只读记录」最直接的证据：源 journal 还在盘上时条目数为 0。
func TestTimelineIgnoresUnconvertedJournal(t *testing.T) {
	root := timelineFixture(t, "alice")
	writeJournalFile(t, root, "alice", "journal-1.md",
		timelineEntry(1, "未迁移会话", "2026-10-01", "t", "master", "Completed", nil, nil))

	if got := session.AllTimelineEntries(root); len(got) != 0 {
		t.Fatalf("读侧不该读未迁移的旧 journal，实际 %+v", got)
	}
	if _, err := project.ConvertLegacyJournals(root); err != nil {
		t.Fatal(err)
	}
	got := session.AllTimelineEntries(root)
	if len(got) != 1 || got[0].Title != "未迁移会话" {
		t.Fatalf("转换后应出现 1 条，实际 %+v", got)
	}
	if _, err := os.Stat(filepath.Join(root, disk.DirWorkflow, disk.DirWorkspace, "alice", "journal-1.md")); !os.IsNotExist(err) {
		t.Fatal("转换成功后源 journal 应移除")
	}
}

// TestTimelineEmptyRepo 覆盖空态：没有任何记录。
func TestTimelineEmptyRepo(t *testing.T) {
	root := timelineFixture(t, "alice") // 有身份、无记录文件
	if got := session.AllTimelineEntries(root); len(got) != 0 {
		t.Errorf("无记录时应为空，实际 %+v", got)
	}
	if got := session.RecentTimeline(root, 3); len(got) != 0 {
		t.Errorf("无记录时 RecentTimeline 应为空，实际 %+v", got)
	}
	if _, ok := session.TimelineEntryBody(root, 1); ok {
		t.Error("无记录时不该命中任何条目")
	}

	// 未初始化目录同样为空且不 panic。
	if got := session.RecentTimeline(t.TempDir(), 3); len(got) != 0 {
		t.Errorf("空目录 RecentTimeline 应为空且不 panic，实际 %+v", got)
	}
}

// writeSessionRecord 写一条记录到 `.specrune/sessions/<id>.md`。
func writeSessionRecord(t *testing.T, root string, rec session.SessionRecord) {
	t.Helper()
	dir := session.SessionRecordsDir(root)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, rec.ID+".md"),
		[]byte(session.RenderSessionRecord(rec)), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestBuildSessionContextCarriesTimeline 锁住「磁盘 → 注入」的接线本身。
//
// 本文件其余用例都只测解析与渲染，两端各自为政：解析用例直接调 RecentTimeline，
// 渲染用例手工构造 SessionContext{Timeline: ...}。**中间那一行接线没人测**——
// 变异验证：把 BuildSessionContext 里的 ctx.Timeline 赋值注释掉，全套测试照样绿，
// 而真实仓库的注入里会静悄悄地少掉整段 RECENT SESSIONS。
//
// 这正是 quality-guidelines 记的那类失败：每个函数都绿，结论是假的。
// 所以这里必须从磁盘出发、走真实入口，而不是再拼一个 struct。
func TestBuildSessionContextCarriesTimeline(t *testing.T) {
	// SPECRUNE_REPO 会盖过 repoRoot（仓库定位顺序：--repo → 环境变量 → CWD 向上找），
	// 开发机上恰好设了它就会让用例读到真实仓库。压回空串让定位只认显式入参。
	t.Setenv("SPECRUNE_REPO", "")
	root := timelineFixture(t, "alice")
	writeSessionRecord(t, root, session.SessionRecord{
		Schema: 1, ID: "20261002T000000-eeee", Created: "2026-10-02T00:00:00+08:00",
		Title: "接线用例", Task: "接线任务", Branch: "master", Status: "Completed",
		Commits: []session.CommitEvidence{{OID: "abc1234def"}}, NextSteps: []string{"接着接线"},
	})

	ctx, err := session.BuildSessionContext(root, "", session.SessionBuildOptions{})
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
	volatile := session.RenderSessionVolatile(ctx, &config.Config{})
	if !strings.Contains(volatile, "## RECENT SESSIONS") || !strings.Contains(volatile, "#1 ") {
		t.Errorf("volatile 段应含磁盘上的最近会话:\n%s", volatile)
	}
	if strings.Contains(session.RenderSessionText(ctx, &config.Config{}), "RECENT SESSIONS") {
		t.Error("default 段不该出现时间线（逐字节对齐上游）")
	}
}

// TestBuildSessionContextEmptyTimeline 无记录时接线产出空切片，渲染面据此整段省略
// ——接线存在但没数据，与接线不存在是两回事。
func TestBuildSessionContextEmptyTimeline(t *testing.T) {
	t.Setenv("SPECRUNE_REPO", "")
	root := timelineFixture(t, "alice") // 有身份、无记录文件

	ctx, err := session.BuildSessionContext(root, "", session.SessionBuildOptions{})
	if err != nil {
		t.Fatalf("BuildSessionContext: %v", err)
	}
	if len(ctx.Timeline) != 0 {
		t.Errorf("无记录时 ctx.Timeline 应为空，实际 %+v", ctx.Timeline)
	}
	if volatile := session.RenderSessionVolatile(ctx, &config.Config{}); strings.Contains(volatile, "RECENT SESSIONS") {
		t.Errorf("无条目时不该输出空标题:\n%s", volatile)
	}
}

// TestRenderTimelineLinesShape 锁住摘要行的字段与截断。
func TestRenderTimelineLinesShape(t *testing.T) {
	lines := session.RenderTimelineLines([]session.TimelineEntry{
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
	line := session.RenderTimelineLines([]session.TimelineEntry{{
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
	entries := []session.TimelineEntry{
		{Num: 2, Title: "修好了 slug 缺口", Status: "Completed", NextStep: "改文档"},
		{Num: 1, Title: "无关会话", Status: "Completed"},
	}
	got := session.RenderTimelineSearch(entries, "slug")
	if len(got) == 0 || !strings.Contains(got[0], "#2") {
		t.Fatalf("关键词应命中标题含 slug 的条目: %+v", got)
	}
	if strings.Contains(strings.Join(got, "\n"), "#1") {
		t.Errorf("不该命中无关条目: %+v", got)
	}
	if len(session.RenderTimelineSearch(entries, "")) != 0 {
		t.Error("空关键词不该产出结果")
	}
}

// TestRenderTimelineCompactLinesShape 锁住紧凑时间线的字段与顺序。
//
// 与 TestRenderTimelineLinesShape 是两套契约：摘要行给人读（含 task=/commit/next:），
// 紧凑行给管道读（固定字段序、不截断）。这里钉的是后者不被动摇。
func TestRenderTimelineCompactLinesShape(t *testing.T) {
	lines := session.RenderTimelineCompactLines([]session.TimelineEntry{
		{Num: 12, Title: "短标题", Date: "2026-10-02", Task: "补齐写侧",
			Status: "Completed", Commits: []string{"9f376cd1bb"}, NextStep: "跑一次真实 record"},
		{Num: 13, Title: "只有标题的条目"},
	})
	if len(lines) != 2 {
		t.Fatalf("应渲染 2 行，实际 %d", len(lines))
	}
	if lines[0] != "2026-10-02 #12 Completed 短标题" {
		t.Errorf("字段序应为 <日期> <#编号> <状态> <标题>，实际 %q", lines[0])
	}
	// 紧凑视图不含摘要栏；空字段省略但不留空占位。
	for _, bad := range []string{"补齐写侧", "9f376cd", "next:", "task="} {
		if strings.Contains(lines[0], bad) {
			t.Errorf("紧凑行不该含摘要栏 %q: %q", bad, lines[0])
		}
	}
	if lines[1] != "#13 只有标题的条目" {
		t.Errorf("缺日期时省略该栏、不留空占位，实际 %q", lines[1])
	}
}

// TestRenderTimelineCompactNoTruncation 钉住紧凑行不截断标题：截断会切掉 grep 要找的词。
func TestRenderTimelineCompactNoTruncation(t *testing.T) {
	long := strings.Repeat("会", 60)
	line := session.RenderTimelineCompactLines([]session.TimelineEntry{{Num: 1, Title: long}})[0]
	if !strings.Contains(line, long) {
		t.Errorf("紧凑行不该截断标题（会影响 grep）: %q", line)
	}
}

// TestFilterTimelineMatchesRenderedLine 钉住时间线过滤与 --grep 同一判定。
func TestFilterTimelineMatchesRenderedLine(t *testing.T) {
	entries := []session.TimelineEntry{
		{Num: 2, Title: "修好了 slug 缺口", Task: "任务二", Status: "Completed", NextStep: "改文档"},
		{Num: 1, Title: "无关会话", Status: "Completed"},
	}
	// 标题命中。
	if got := session.FilterTimeline(entries, "slug"); len(got) != 1 || got[0].Num != 2 {
		t.Errorf("关键词应命中标题含 slug 的条目: %+v", got)
	}
	// task= 栏命中——判定复用富摘要行，故任务名可检索（紧凑行本身不含它）。
	if got := session.FilterTimeline(entries, "任务二"); len(got) != 1 || got[0].Num != 2 {
		t.Errorf("关键词应命中 task 栏（与 --grep 同判定）: %+v", got)
	}
	// 空关键词 = 无过滤（原样返回），与 RenderTimelineSearch 的「零结果」不同。
	if got := session.FilterTimeline(entries, ""); len(got) != len(entries) {
		t.Errorf("空关键词应原样返回全部，实际 %+v", got)
	}
	if got := session.FilterTimeline(entries, "不存在的关键词"); len(got) != 0 {
		t.Errorf("零命中应返回空，实际 %+v", got)
	}
}
