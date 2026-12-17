package specrune

import (
	"os"
	"strings"
	"testing"
)

// 本文件锁住 req:injection-runtime#per-round-session-snapshot 的会话快照契约：新建记录只在**字节变化时**发生；未变不新建
// 文件，只把既有记录标记成 stable，使前缀稳定性成为**可正面查询**的事实而不是
// 靠「没有新快照」反推。会话快照与子代理快照的 Latest 键分命名空间，互不覆盖。

func TestSaveSessionSnapshotCreatesRecordOnlyOnChange(t *testing.T) {
	root := t.TempDir()
	const key = "opencode_sess1"
	const stable = "SESSION CONTEXT (STABLE)\n## DEVELOPER\nName: alice\n"

	first, err := SaveSessionSnapshot(root, key, stable, "task-a", "Task A")
	if err != nil {
		t.Fatalf("首次落会话快照失败: %v", err)
	}
	if first == nil {
		t.Fatal("首次稳定段应落一份会话快照")
	}
	if first.Kind != SnapshotKindSession {
		t.Errorf("会话快照 Kind 应为 %q，实际 %q", SnapshotKindSession, first.Kind)
	}
	if first.ContextKey != key {
		t.Errorf("会话快照 ContextKey 应为 %q，实际 %q", key, first.ContextKey)
	}
	if first.Hash == "" {
		t.Error("会话快照必须带稳定段 hash")
	}
	if first.Stable {
		t.Error("变化点本身是变化事件，首次落盘时 Stable 应为 false")
	}

	// 同内容：变化门必须拦住——**不新建记录**（50 份额度与「哪一轮变了」的
	// 时序都要保住），但必须把既有记录标成 stable，让前缀稳定可正面查询。
	again, err := SaveSessionSnapshot(root, key, stable, "task-a", "Task A")
	if err != nil {
		t.Fatalf("第二次落会话快照失败: %v", err)
	}
	if again == nil {
		t.Fatal("稳定段未变时必须返回既有记录（Stable=true），不得返回 nil——" +
			"否则前缀稳定性只能靠「没有新快照」反推，而这正是唯一真正依赖前缀缓存的路径")
	}
	if again.ID != first.ID {
		t.Errorf("稳定段未变不得新建记录：期望沿用 %s，实际 %s", first.ID, again.ID)
	}
	if !again.Stable {
		t.Error("稳定段未变时 Stable 应为 true——它是前缀缓存仍然命中的正面对照")
	}
	if got := len(ListSnapshots(root)); got != 1 {
		t.Fatalf("稳定段未变后索引应仍只有 1 条，实际 %d", got)
	}
	// 磁盘上同样不得多出文件：索引条数对上还不够，文件数也要对上。
	if n := countSnapshotFiles(t, root); n != 1 {
		t.Fatalf("稳定段未变不得新增快照文件（额度会被同一份内容填满），实际 %d 个", n)
	}
	// 落盘的记录必须真的带上 Stable=true——返回值与磁盘一致才算可查询。
	onDisk, err := LoadSnapshot(root, first.ID)
	if err != nil || onDisk == nil {
		t.Fatalf("读取既有快照失败: %v", err)
	}
	if !onDisk.Meta.Stable {
		t.Error("磁盘上的记录未标记 stable=true，可观测性只在返回值里等于没做")
	}
	if onDisk.Meta.Hash != first.Hash {
		t.Error("就地更新不得改动 hash：stable 标记的是「与上一份相同」，不是重新计算")
	}

	changed := stable + "Name: bob\n"
	third, err := SaveSessionSnapshot(root, key, changed, "task-a", "Task A")
	if err != nil {
		t.Fatalf("变化后落会话快照失败: %v", err)
	}
	if third == nil {
		t.Fatal("稳定段变化后应再落一份会话快照")
	}
	if third.Hash == first.Hash {
		t.Error("变化后的 hash 不应与上一份相同")
	}
	if got := len(ListSnapshots(root)); got != 2 {
		t.Fatalf("变化后索引应有 2 条，实际 %d", got)
	}
}

// countSnapshotFiles 数磁盘上真实存在的快照文件数（排除 index.json 与
// index.json.lock）。
//
// 单看索引条数不够：索引写错一个就会让「未变不新增记录」这条约束假绿，
// 而这条约束护的是 50 份保留额度——额度被同一份内容填满时，看板上
// 「哪一轮变了」就没法看了。
func countSnapshotFiles(t *testing.T, root string) int {
	t.Helper()
	entries, err := os.ReadDir(snapshotsDir(root))
	if err != nil {
		t.Fatalf("读取快照目录失败: %v", err)
	}
	n := 0
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") || e.Name() == "index.json" {
			continue
		}
		n++
	}
	return n
}

func TestSaveSessionSnapshotWithoutContextKeySkips(t *testing.T) {
	root := t.TempDir()
	got, err := SaveSessionSnapshot(root, "", "stable", "", "")
	if err != nil {
		t.Fatalf("无 contextKey 不应报错: %v", err)
	}
	if got != nil {
		t.Fatalf("无 contextKey 不应落盘，实际落了 %s", got.ID)
	}
	if n := len(ListSnapshots(root)); n != 0 {
		t.Fatalf("无 contextKey 时索引应空，实际 %d 条", n)
	}
}

// TestLegacySnapshotWithoutKindReadsAsSubagent 钉住向后兼容（req:injection-runtime#round-snapshot-contract / 验收标准 4）：
// 升级前落下的记录没有 Kind 字段，Latest 索引仍必须按子代理命名空间可达，
// 且不得被会话命名空间命中——否则旧记录会在升级后从「上一份」比较基准里消失。
func TestLegacySnapshotWithoutKindReadsAsSubagent(t *testing.T) {
	root := t.TempDir()
	// 旧记录：Kind 为空，Latest 键形（taskRef|agent）未变。
	if err := SaveSnapshot(root, &SnapshotRecord{
		Meta:  SnapshotMeta{ID: NewSnapshotID(), TaskRef: "t", Agent: "implement", Hash: "legacy"},
		Block: "legacy block",
	}); err != nil {
		t.Fatalf("落旧记录失败: %v", err)
	}

	sub, err := LoadLatestSnapshotMeta(root, "t", "implement")
	if err != nil {
		t.Fatalf("读旧记录失败: %v", err)
	}
	if sub == nil || sub.Hash != "legacy" || sub.Kind != "" {
		t.Fatalf("旧记录（无 Kind）必须仍按子代理 Latest 键可达: %+v", sub)
	}

	// 旧记录不得被会话命名空间命中：否则会话变化门会拿一份子代理记录当基准。
	sess, err := LoadLatestSessionSnapshotMeta(root, "t|implement")
	if err != nil {
		t.Fatalf("读会话命名空间失败: %v", err)
	}
	if sess != nil {
		t.Fatalf("旧记录不得被会话命名空间命中: %+v", sess)
	}
}

// TestSessionAndSubagentLatestKeysAreSeparate 钉住两类快照的 Stable/Hash 比较基准
// 互不串味：会话键故意构造成与子代理键字面相同，仍必须各取各的「上一份」。
func TestSessionAndSubagentLatestKeysAreSeparate(t *testing.T) {
	root := t.TempDir()

	// 子代理快照：键为 "t|implement"。
	if err := SaveSnapshot(root, &SnapshotRecord{
		Meta:  SnapshotMeta{ID: NewSnapshotID(), Kind: SnapshotKindSubagent, TaskRef: "t", Agent: "implement", Hash: "sub-hash"},
		Block: "subagent block",
	}); err != nil {
		t.Fatalf("落子代理快照失败: %v", err)
	}

	// 会话快照：contextKey 字面就是 "t|implement"，旧键形下会撞车。
	if _, err := SaveSessionSnapshot(root, "t|implement", "session block", "", ""); err != nil {
		t.Fatalf("落会话快照失败: %v", err)
	}

	sub, err := LoadLatestSnapshotMeta(root, "t", "implement")
	if err != nil {
		t.Fatalf("读子代理上一份失败: %v", err)
	}
	if sub == nil || sub.Kind != SnapshotKindSubagent || sub.Hash != "sub-hash" {
		t.Fatalf("子代理 Latest 键被会话快照污染: %+v", sub)
	}

	sess, err := LoadLatestSessionSnapshotMeta(root, "t|implement")
	if err != nil {
		t.Fatalf("读会话上一份失败: %v", err)
	}
	if sess == nil || sess.Kind != SnapshotKindSession {
		t.Fatalf("会话 Latest 键被取错: %+v", sess)
	}
}
