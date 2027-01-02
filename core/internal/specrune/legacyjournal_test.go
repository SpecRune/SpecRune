package specrune

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"specrune/internal/disk"
	"specrune/internal/session"
)

// 旧 journal → 逐会话记录的转换测试（req:sessions-memory#journal-to-session-conversion / Phase 3）。
//
// 目标是任务 AC：
//   - 迁移前后 session log 条目数与顺序逐条一致；
//   - 迁移来的条目正文与源 journal 块逐字一致；
//   - 坏块被跳过且出现在报告；
//   - 重复转换幂等（不新增/不改写）。

func readRecords(t *testing.T, root string) []session.SessionRecord {
	t.Helper()
	var out []session.SessionRecord
	for _, p := range session.SessionRecordFiles(root) {
		raw, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		rec, ok := session.ParseSessionRecord(string(raw))
		if !ok {
			t.Fatalf("迁移出的记录应可解析: %s", p)
		}
		out = append(out, rec)
	}
	return out
}

func normalizeLF(s string) string { return strings.ReplaceAll(s, "\r\n", "\n") }

// TestLegacyJournalConversionPreservesOrderAndBody 是核心用例（AC 1 + AC 2）：
// 跨天 + 同天多条目 + 多文件轮转，迁移后 AllTimelineEntries 的条目与顺序与
// 源 journal 的书写顺序逐条一致，且每条记录的正文逐字包含源 journal 块。
//
// 读侧已收敛为单代（req:sessions-memory#read-side-single-generation）：迁移前不再有「读侧从 journal 投影」这一步可对拍，
// 所以顺序基准取自源 journal 的书写顺序（journal-1 的会话一/二在前、journal-2
// 的会话三在后；会话一/二同日靠文件号定序，会话三日期更晚）。
func TestLegacyJournalConversionPreservesOrderAndBody(t *testing.T) {
	root := timelineFixture(t, "alice")
	writeJournalFile(t, root, "alice", "journal-1.md",
		timelineEntry(1, "会话一", "2026-10-01", "任务一", "master", "Completed",
			[]string{"aaaaaaa"}, []string{"接着一"})+
			timelineEntry(2, "会话二", "2026-10-01", "任务二", "feature/x", "Completed", nil, nil))
	writeJournalFile(t, root, "alice", "journal-2.md",
		timelineEntry(3, "会话三", "2026-10-02", "任务三", "master", "Completed",
			[]string{"bbbbbbb"}, nil))

	wantTitles := []string{"会话一", "会话二", "会话三"}

	rep, err := ConvertLegacyJournals(root)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Converted != 3 || rep.Existing != 0 || len(rep.BadBlocks) != 0 {
		t.Fatalf("转换报告不符: %+v", rep)
	}
	if len(rep.Removed) != 2 {
		t.Fatalf("应移除 2 个源 journal，实际 %v", rep.Removed)
	}

	after := session.AllTimelineEntries(root)
	if len(after) != len(wantTitles) {
		t.Fatalf("迁移后应有 %d 条，实际 %d: %+v", len(wantTitles), len(after), after)
	}
	for i, want := range wantTitles {
		if after[i].Num != i+1 || after[i].Title != want {
			t.Fatalf("第 %d 条应为 #%d %q，实际 %+v", i+1, i+1, want, after[i])
		}
	}

	// RecentTimeline（降序取尾部）与升序列表互为镜像。
	afterRecent := session.RecentTimeline(root, 2)
	if len(afterRecent) != 2 || afterRecent[0].Title != "会话三" || afterRecent[1].Title != "会话二" {
		t.Fatalf("RecentTimeline 顺序错: %+v", afterRecent)
	}

	// 正文逐字：每个记录文件里应原样出现对应源块的标题行与关键字段/正文。
	records := readRecords(t, root)
	if len(records) != 3 {
		t.Fatalf("应落 3 条记录，实际 %d", len(records))
	}
	for _, rec := range records {
		raw, rerr := os.ReadFile(filepath.Join(session.SessionRecordsDir(root), rec.ID+".md"))
		if rerr != nil {
			t.Fatal(rerr)
		}
		body := normalizeLF(string(raw))
		if !strings.Contains(body, "## Session ") || !strings.Contains(body, "### Git Commits") {
			t.Fatalf("记录正文未逐字保留源块结构:\n%s", body)
		}
	}

	if _, err := os.Stat(filepath.Join(root, disk.DirWorkflow, disk.DirWorkspace, "alice", "journal-1.md")); !os.IsNotExist(err) {
		t.Fatal("源 journal-1.md 应已移除")
	}
}

// TestLegacyJournalConversionVerbatimBody 单独钉正文逐字：记录文件里
// `## Session N:` 标题行与 `###` 各节原样出现，且 frontmatter 带来源键。
func TestLegacyJournalConversionVerbatimBody(t *testing.T) {
	root := timelineFixture(t, "alice")
	src := timelineEntry(7, "要保真的会话", "2026-10-03", "保真任务", "master", "Completed",
		[]string{"abc1234"}, []string{"下一步"})
	writeJournalFile(t, root, "alice", "journal-1.md", src)

	if _, err := ConvertLegacyJournals(root); err != nil {
		t.Fatal(err)
	}
	recs := readRecords(t, root)
	if len(recs) != 1 {
		t.Fatalf("应迁移 1 条，实际 %d", len(recs))
	}
	rec := recs[0]
	if rec.Developer != "alice" || rec.Title != "要保真的会话" || rec.Branch != "master" {
		t.Fatalf("frontmatter 字段映射错: %+v", rec)
	}
	if rec.LegacySource != legacySourceKey("alice", 1, 0) {
		t.Fatalf("来源键错: %q", rec.LegacySource)
	}
	raw, err := os.ReadFile(filepath.Join(session.SessionRecordsDir(root), rec.ID+".md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"## Session 7: 要保真的会话",
		"**Date**: 2026-10-03",
		"**Task**: 保真任务",
		"**Branch**: `master`",
		"### Summary",
		"### Git Commits",
		"| `abc1234` | 提交 abc1234 |",
		"### Status",
		"[OK] **Completed**",
		"### Next Steps",
		"- 下一步",
	} {
		if !strings.Contains(normalizeLF(string(raw)), want) {
			t.Fatalf("记录正文缺 %q:\n%s", want, raw)
		}
	}
	// frontmatter 是新增包头，源块保持原样（正文逐字）。
	if !strings.HasPrefix(normalizeLF(string(raw)), "---\nschema: 1\n") {
		t.Fatalf("记录应以 frontmatter 开头:\n%s", raw)
	}
}

// TestLegacyJournalConversionSkipsBadBlocks 钉坏块：`## Session 0:` 与
// 无任何 `## Session N:` 块的文件都跳过并逐条进入报告，其余条目照常转换。
func TestLegacyJournalConversionSkipsBadBlocks(t *testing.T) {
	root := timelineFixture(t, "alice")
	good := timelineEntry(1, "好块", "2026-10-01", "t", "master", "Completed", nil, nil)
	bad := "\n## Session 0: 编号为零\n**Date**: 2026-10-01\n\n### Status\n\n[OK] **Completed**\n"
	writeJournalFile(t, root, "alice", "journal-1.md", good+bad)
	writeJournalFile(t, root, "alice", "journal-readme.md", "手写说明，没有 Session 块\n")

	rep, err := ConvertLegacyJournals(root)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Converted != 1 {
		t.Fatalf("应只转换 1 条好块，实际 %d: %+v", rep.Converted, rep)
	}
	if len(rep.BadBlocks) != 2 {
		t.Fatalf("应报告 2 个坏块，实际 %d: %+v", len(rep.BadBlocks), rep.BadBlocks)
	}
	var sawNumZero, sawNoHeading bool
	for _, b := range rep.BadBlocks {
		if strings.Contains(b.Reason, "Num==0") {
			sawNumZero = true
		}
		if strings.Contains(b.Reason, "无 `## Session N:`") {
			sawNoHeading = true
		}
	}
	if !sawNumZero || !sawNoHeading {
		t.Fatalf("坏块原因应覆盖两类: %+v", rep.BadBlocks)
	}
	if got := len(readRecords(t, root)); got != 1 {
		t.Fatalf("应落 1 条记录，实际 %d", got)
	}
}

// TestLegacyJournalConversionIdempotent 钉幂等（AC 4）：重复转换不新增、不改写。
func TestLegacyJournalConversionIdempotent(t *testing.T) {
	root := timelineFixture(t, "alice")
	body := timelineEntry(1, "幂等会话", "2026-10-01", "t", "master", "Completed", nil, nil)
	writeJournalFile(t, root, "alice", "journal-1.md", body)

	rep1, err := ConvertLegacyJournals(root)
	if err != nil {
		t.Fatal(err)
	}
	if rep1.Converted != 1 {
		t.Fatalf("首次应转换 1 条: %+v", rep1)
	}
	files1 := session.SessionRecordFiles(root)
	first, _ := os.ReadFile(files1[0])

	// 模拟重入：源 journal 重新出现在现场（例如从备份回拷后再跑一次）。
	writeJournalFile(t, root, "alice", "journal-1.md", body)
	rep2, err := ConvertLegacyJournals(root)
	if err != nil {
		t.Fatal(err)
	}
	if rep2.Converted != 0 || rep2.Existing != 1 {
		t.Fatalf("重复转换应全跳过: %+v", rep2)
	}
	files2 := session.SessionRecordFiles(root)
	if len(files2) != len(files1) {
		t.Fatalf("重复转换不应新增记录: %d → %d", len(files1), len(files2))
	}
	second, _ := os.ReadFile(files2[0])
	if string(first) != string(second) {
		t.Fatal("重复转换不应改写既有记录")
	}
}

// TestLegacyJournalConversionMultipleDevelopers 覆盖多开发者目录：全部遍历，
// developer 取自来源目录名；当前开发者的相对顺序不受影响。
func TestLegacyJournalConversionMultipleDevelopers(t *testing.T) {
	root := timelineFixture(t, "alice")
	writeJournalFile(t, root, "alice", "journal-1.md",
		timelineEntry(1, "alice 会话", "2026-10-01", "t", "master", "Completed", nil, nil))
	writeJournalFile(t, root, "bob", "journal-1.md",
		timelineEntry(1, "bob 会话", "2026-10-02", "t", "master", "Completed", nil, nil))

	rep, err := ConvertLegacyJournals(root)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Converted != 2 {
		t.Fatalf("两个开发者目录都应转换，实际 %d: %+v", rep.Converted, rep)
	}
	devs := map[string]bool{}
	for _, rec := range readRecords(t, root) {
		devs[rec.Developer] = true
	}
	if !devs["alice"] || !devs["bob"] {
		t.Fatalf("developer 应取来源目录名: %+v", devs)
	}
}

// TestLegacyJournalConversionNoDateSortsFirst 覆盖无 Date 条目：legacy 读侧
// 视为最旧排在前，迁移后仍排在最前（合成的 created 落在所有真实日期之前）。
func TestLegacyJournalConversionNoDateSortsFirst(t *testing.T) {
	root := timelineFixture(t, "alice")
	body := "\n## Session 5: 无日期条目\n\n### Status\n\n[OK] **Completed**\n" +
		"\n## Session 6: 有日期条目\n**Date**: 2026-10-01\n\n### Status\n\n[OK] **Completed**\n"
	writeJournalFile(t, root, "alice", "journal-1.md", body)

	if _, err := ConvertLegacyJournals(root); err != nil {
		t.Fatal(err)
	}
	after := session.AllTimelineEntries(root)
	if len(after) != 2 || after[0].Title != "无日期条目" || after[1].Title != "有日期条目" {
		t.Fatalf("迁移后顺序应保持（无日期在前）: %+v", after)
	}
}

// TestLegacySourceHexDeterministic 钉来源 hex 的确定性（幂等 ID 的基础）。
func TestLegacySourceHexDeterministic(t *testing.T) {
	a := legacySourceHex("alice", 1, 0)
	b := legacySourceHex("alice", 1, 0)
	if a != b || len(a) != session.SessionRecordIDHexLen {
		t.Fatalf("来源 hex 应确定性且 4 位: %q vs %q", a, b)
	}
	if legacySourceHex("alice", 1, 1) == a {
		t.Fatal("不同 seq 应得到不同 hex（极大可能）")
	}
}

// TestLegacyJournalConversionIDCollisionKeepsExisting 钉 ID 碰撞兜底：迁移记录
// 的确定性 ID 若与存量记录撞名，必须换随机位而不是覆盖存量（AC 4「不改写」）。
func TestLegacyJournalConversionIDCollisionKeepsExisting(t *testing.T) {
	root := timelineFixture(t, "alice")
	// 存量记录：ID 恰为 (alice,1,0) 在 created=2026-10-01T00:00:00Z 下的确定性 ID，
	// 但不带 legacy_source（模拟一条无关的既有记录占用了该 ID）。
	collideID := "20261001T000000-" + legacySourceHex("alice", 1, 0)
	writeSessionRecord(t, root, session.SessionRecord{
		Schema: 1, ID: collideID, Created: "2026-10-01T00:00:00Z",
		Title: "存量记录", Status: "Completed",
	})
	existing, err := os.ReadFile(filepath.Join(session.SessionRecordsDir(root), collideID+".md"))
	if err != nil {
		t.Fatal(err)
	}

	writeJournalFile(t, root, "alice", "journal-1.md",
		timelineEntry(1, "迁移会话", "2026-10-01", "t", "master", "Completed", nil, nil))
	rep, cerr := ConvertLegacyJournals(root)
	if cerr != nil {
		t.Fatal(cerr)
	}
	if rep.Converted != 1 {
		t.Fatalf("应转换 1 条: %+v", rep)
	}
	after, err := os.ReadFile(filepath.Join(session.SessionRecordsDir(root), collideID+".md"))
	if err != nil {
		t.Fatal(err)
	}
	if string(existing) != string(after) {
		t.Fatal("存量记录不得被迁移覆盖")
	}
	recs := readRecords(t, root)
	if len(recs) != 2 {
		t.Fatalf("应共存 2 条记录，实际 %d", len(recs))
	}
	for _, r := range recs {
		if r.LegacySource != "" && r.ID == collideID {
			t.Fatalf("迁移记录不应复用存量 ID %s（应换随机位）", collideID)
		}
	}
}

// TestLegacyJournalConversionRetainsBadBlockFiles 钉 D1 的不变量：含坏块的源
// journal 必须**留在磁盘上**，其余已完整转换的照常删除。
//
// 旧实现不看 bad 就删掉全部 journal-*.md：坏块被「报告」了，源文件却被删了，
// 用户拿不回内容——报告 ≠ 保护。把实现改回「有坏块也照删」，本条必红。
func TestLegacyJournalConversionRetainsBadBlockFiles(t *testing.T) {
	root := timelineFixture(t, "alice")
	good := timelineEntry(1, "好块", "2026-10-01", "t", "master", "Completed", nil, nil)
	bad := "\n## Session 0: 编号为零\n**Date**: 2026-10-01\n\n### Status\n\n[OK] **Completed**\n"
	writeJournalFile(t, root, "alice", "journal-1.md", good+bad)
	writeJournalFile(t, root, "alice", "journal-2.md",
		timelineEntry(2, "干净块", "2026-10-02", "t", "master", "Completed", nil, nil))

	rep, err := ConvertLegacyJournals(root)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Converted != 2 {
		t.Fatalf("两个好块都应转换，实际 %d: %+v", rep.Converted, rep)
	}
	if len(rep.BadBlocks) != 1 {
		t.Fatalf("应报告 1 个坏块，实际 %d: %+v", len(rep.BadBlocks), rep.BadBlocks)
	}
	badPath := filepath.Join(root, disk.DirWorkflow, disk.DirWorkspace, "alice", "journal-1.md")
	if _, serr := os.Stat(badPath); serr != nil {
		t.Fatalf("含坏块的源 journal 必须保留，实际 stat err=%v", serr)
	}
	cleanPath := filepath.Join(root, disk.DirWorkflow, disk.DirWorkspace, "alice", "journal-2.md")
	if _, serr := os.Stat(cleanPath); !os.IsNotExist(serr) {
		t.Fatalf("无坏块的源 journal 应已删除，实际 stat err=%v", serr)
	}
	// 报告里逐条记保留与删除，措辞可复核。
	if len(rep.Retained) != 1 || !strings.HasSuffix(rep.Retained[0], "journal-1.md") {
		t.Fatalf("Retained 应只含 journal-1.md，实际 %v", rep.Retained)
	}
	if len(rep.Removed) != 1 || !strings.HasSuffix(rep.Removed[0], "journal-2.md") {
		t.Fatalf("Removed 应只含 journal-2.md，实际 %v", rep.Removed)
	}
}

// TestLegacyJournalConversionRetainsFileWithNoBlocks 钉另一类坏块（文件内无
// 任何 `## Session N:` 块）同样触发保留：手写说明文件不能被当垃圾清掉。
func TestLegacyJournalConversionRetainsFileWithNoBlocks(t *testing.T) {
	root := timelineFixture(t, "alice")
	writeJournalFile(t, root, "alice", "journal-1.md",
		timelineEntry(1, "好块", "2026-10-01", "t", "master", "Completed", nil, nil))
	writeJournalFile(t, root, "alice", "journal-readme.md", "手写说明，没有 Session 块\n")

	rep, err := ConvertLegacyJournals(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Retained) != 1 || !strings.HasSuffix(rep.Retained[0], "journal-readme.md") {
		t.Fatalf("无块文件应保留，实际 %v", rep.Retained)
	}
	if len(rep.Removed) != 1 || !strings.HasSuffix(rep.Removed[0], "journal-1.md") {
		t.Fatalf("干净文件应删除，实际 %v", rep.Removed)
	}
	readmePath := filepath.Join(root, disk.DirWorkflow, disk.DirWorkspace, "alice", "journal-readme.md")
	if _, serr := os.Stat(readmePath); serr != nil {
		t.Fatalf("无块的手写文件必须保留，实际 stat err=%v", serr)
	}
}
