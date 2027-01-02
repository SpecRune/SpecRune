package session

// 本文件是注入层的**防回归闸门**（PRD R9）。它们不测某次改动的对错，而是测
// 「以后任何人再改动注入时必须继续成立」的性质——这些性质都是被事故换来的结论，
// 值得用断言钉住而不靠口头纪律。
//
// 前两条源于上游的真实教训（issue #154 / #595），第三条来自本仓 issue #199：
//注入体量会被「没人测就慢慢烂」地长上去，而前缀一断整段缓存从头失效。

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"specrune/internal/config"
	"specrune/internal/disk"
)

// maxInjectedBytes 是逐轮注入（stable + volatile 两段合计）的体量上限。
//
// 15KB 这个数不是我拍的：上游维护者在 #154 里明确要求过「vanilla 安装下
// session-start 输出 < 15KB」的断言，理由是宿主对注入有**不透明且静默**的截断
// 阈值（该 issue 里 29–35KB 被截到约 2KB，ACTIVE TASKS / CURRENT TASK 全部
// 不可见且零报错）。
//
// 实测现状：split 两段合计约 1.8KB（2026-10-02），留了约 8 倍余量。定这个上限
// 不是为了卡住今天的实现，是为了让「悄悄长 10 倍」在下一次提交就红掉。
const maxInjectedBytes = 15 * 1024

// TestInjectedVolumeStaysUnderSilentTruncationThreshold 钉住逐轮注入体量上限。
//
// 失效模式：有人给注入段加内容（多列几个任务目录、给时间线加条目）时没有人在意，
// 而宿主会在某个不透明阈值上静默截断——表现为「注入时灵时不灵」，没有任何报错。
// 这条断言让那种增长在提交时就失败。
func TestInjectedVolumeStaysUnderSilentTruncationThreshold(t *testing.T) {
	t.Setenv(disk.EnvDeveloper, "")
	root := t.TempDir()

	// 制造真实的体量压力：时间线（volatile，数据源为逐会话记录单代，req:sessions-memory#read-side-single-generation）与
	// 任务清单都是易变段里随推进增长的部分。空 fixture 会让这条断言变成永远绿的
	// 摆设，所以这里刻意把它们填起来。
	if err := os.MkdirAll(filepath.Join(root, disk.DirWorkflow), 0o755); err != nil {
		t.Fatal(err)
	}
	dev := filepath.Join(root, disk.DirWorkflow, disk.FileDeveloper)
	if err := os.WriteFile(dev, []byte("name=tester\ninitialized_at=2026-10-02T00:00:00\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	for i := range 12 {
		writeSessionRecord(t, root, SessionRecord{
			Schema: 1, ID: "20261002T00" + pad2(i+1) + "00-aaaa",
			Created: "2026-10-02T00:" + pad2(i+1) + ":00+08:00",
			Title:   "一次推进注入链的历史会话", Task: "injection-guard", Branch: "feature/x",
			Status:    "Completed",
			Commits:   []CommitEvidence{{OID: "abc1234def"}, {OID: "beef123456"}},
			NextSteps: []string{"继续注入链"},
		})
	}

	ctx, err := BuildSessionContext(root, "volumeguard", SessionBuildOptions{})
	if err != nil {
		t.Fatalf("BuildSessionContext: %v", err)
	}
	cfg := &config.Config{}
	stable := RenderSessionStable(ctx, cfg)
	volatile := RenderSessionVolatile(ctx, cfg)

	total := len(stable) + len(volatile)
	if total > maxInjectedBytes {
		t.Errorf("逐轮注入 %d 字节，超过上限 %d 字节\n%s",
			total, maxInjectedBytes, injectVolumeDiagnostics(stable, volatile))
	}
	if stable == "" || volatile == "" {
		t.Fatal("两段都必须非空：空段说明 fixture 没造出内容，这条断言会变成摆设")
	}
	t.Logf("注入体量：stable=%d volatile=%d 合计=%d 字节（上限 %d）",
		len(stable), len(volatile), total, maxInjectedBytes)
}

// TestStableSegmentSurvivesVolatileChangesWithoutByteDrift 钉住前缀稳定的**成因**：
// 稳定段只由「会话内不变」的事实构成。
//
// 上游在这件事上赔了两次回归：#533 报「上下文不随文件刷新」，#541 修好了它，
// 结果 #595——刷新动作打断了 prompt cache 前缀。结论是：易变内容一旦漏进稳定段，
// 缓存就从 byte 0 失效，而且症状表现为「成本上升」，与「内容陈旧」毫无关联，
// 极难归因。
//
// 本用例从**另一侧**钉同一条不变量：只动易变事实（活跃任务清单）时，稳定段必须
// 逐字节不变。比「跑两轮比相等」更强——它排除了「两轮恰好都没变」这种假绿。
func TestStableSegmentSurvivesVolatileChangesWithoutByteDrift(t *testing.T) {
	t.Setenv(disk.EnvDeveloper, "")
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, disk.DirWorkflow), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, disk.DirWorkflow, disk.FileDeveloper),
		[]byte("name=tester\ninitialized_at=2026-10-02T00:00:00\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// 一条起点记录：它只进 volatile 的时间线，给易变段一条有内容的时间线可比。
	writeSessionRecord(t, root, SessionRecord{
		Schema: 1, ID: "20261002T000000-dddd", Created: "2026-10-02T00:00:00+08:00",
		Title: "起始会话", Task: "drift-guard", Branch: "master", Status: "Completed",
		Commits: []CommitEvidence{{OID: "abc1234def"}}, NextSteps: []string{"继续"},
	})

	cfg := &config.Config{}
	before, err := BuildSessionContext(root, "driftguard", SessionBuildOptions{SkipGit: true})
	if err != nil {
		t.Fatalf("BuildSessionContext: %v", err)
	}
	stableBefore := RenderSessionStable(before, cfg)
	volatileBefore := RenderSessionVolatile(before, cfg)

	// 只动易变事实：新增一个活跃任务，它只进 ## TASKS（volatile），
	// 稳定段里没有任何读者。
	taskDir := filepath.Join(disk.TasksDir(root), "10-02-drift")
	if err := os.MkdirAll(taskDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(taskDir, disk.FileTaskJSON),
		[]byte(`{"id":"drift","name":"drift","title":"易变任务","status":"in_progress"}`), 0o644); err != nil {
		t.Fatal(err)
	}

	after, err := BuildSessionContext(root, "driftguard", SessionBuildOptions{SkipGit: true})
	if err != nil {
		t.Fatalf("BuildSessionContext: %v", err)
	}
	stableAfter := RenderSessionStable(after, cfg)
	volatileAfter := RenderSessionVolatile(after, cfg)

	if stableAfter != stableBefore {
		t.Errorf("稳定段随易变事实发生字节偏移——这会让 prompt 前缀缓存从 byte 0 失效（上游 #595）\n--- before ---\n%s\n--- after ---\n%s",
			stableBefore, stableAfter)
	}
	if volatileAfter == volatileBefore {
		t.Error("易变段理应随活跃任务清单变化；若两者相等说明 fixture 没造出易变事实，" +
			"这条用例就只剩「跑两轮比相等」的空断言")
	}
}

// TestStableSegmentSurvivesSessionRecordWithoutByteDrift 钉住 issue #199 的成因：
// 会话时间线不构成稳定段的一部分。
//
// 上面那条 drift 闸门只动「活跃任务」。会话记录是另一条从未被测过的漂移源：它会被
// 并行会话收尾或用户手动 record 写入，长会话中途就会变。时间线一旦进稳定段，一次
// record 就让 system prompt 从 byte 0 全废——29 万 token 的会话实测重算 111 秒。
//
// 这里从磁盘出发写真实记录（而不是再拼一个 struct），走的正是生产路径。
func TestStableSegmentSurvivesSessionRecordWithoutByteDrift(t *testing.T) {
	t.Setenv(disk.EnvDeveloper, "")
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, disk.DirWorkflow), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, disk.DirWorkflow, disk.FileDeveloper),
		[]byte("name=tester\ninitialized_at=2026-10-02T00:00:00\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	writeSessionRecord(t, root, SessionRecord{
		Schema: 1, ID: "20261002T000000-aaaa", Created: "2026-10-02T00:00:00+08:00",
		Title: "起始会话", Task: "record-guard", Branch: "master", Status: "Completed",
		Commits: []CommitEvidence{{OID: "abc1234def"}}, NextSteps: []string{"继续"},
	})

	cfg := &config.Config{}
	before, err := BuildSessionContext(root, "recordguard", SessionBuildOptions{SkipGit: true})
	if err != nil {
		t.Fatalf("BuildSessionContext: %v", err)
	}
	stableBefore := RenderSessionStable(before, cfg)
	volatileBefore := RenderSessionVolatile(before, cfg)

	// 只动易变事实：写一条更晚的会话记录，它只进 volatile 的时间线。
	writeSessionRecord(t, root, SessionRecord{
		Schema: 1, ID: "20261002T010000-bbbb", Created: "2026-10-02T01:00:00+08:00",
		Title: "并行的另一次收尾", Task: "record-guard", Branch: "master", Status: "Completed",
		Commits: []CommitEvidence{{OID: "beef123456"}}, NextSteps: []string{"接着做"},
	})

	after, err := BuildSessionContext(root, "recordguard", SessionBuildOptions{SkipGit: true})
	if err != nil {
		t.Fatalf("BuildSessionContext: %v", err)
	}
	stableAfter := RenderSessionStable(after, cfg)
	volatileAfter := RenderSessionVolatile(after, cfg)

	if stableAfter != stableBefore {
		t.Errorf("稳定段随会话记录发生字节偏移——这会让 prompt 前缀缓存从 byte 0 失效（issue #199）\n--- before ---\n%s\n--- after ---\n%s",
			stableBefore, stableAfter)
	}
	if volatileAfter == volatileBefore {
		t.Error("易变段理应随会话记录变化；若两者相等说明 fixture 没造出易变事实，" +
			"这条用例就只剩「跑两轮比相等」的空断言")
	}
}

// injectVolumeDiagnostics 在断言失败时指出体量到底花在哪一段，
// 避免只看到一个总数还要再手工二分。
func injectVolumeDiagnostics(stable, volatile string) string {
	var b strings.Builder
	for _, sec := range []struct {
		name  string
		block string
	}{
		{"stable", stable},
		{"volatile", volatile},
	} {
		b.WriteString("\n--- " + sec.name + " (" + strconv.Itoa(len(sec.block)) + " 字节) ---\n")
		for line := range strings.SplitSeq(sec.block, "\n") {
			if strings.HasPrefix(line, "## ") {
				b.WriteString(line + "\n")
			}
		}
	}
	return b.String()
}

// pad2 两位补零（会话侧自备小夹具）。
func pad2(n int) string {
	if n < 10 {
		return "0" + strconv.Itoa(n)
	}
	return strconv.Itoa(n)
}

// writeSessionRecord 按真实渲染路径把一条记录落进会话目录。
func writeSessionRecord(t *testing.T, root string, rec SessionRecord) {
	t.Helper()
	dir := SessionRecordsDir(root)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, rec.ID+".md"),
		[]byte(RenderSessionRecord(rec)), 0o644); err != nil {
		t.Fatal(err)
	}
}
