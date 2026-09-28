package trellis

import "testing"

// 本文件锁住 §27 的会话快照契约：逐轮稳定段**字节变化时**才落一份，
// 未变不写盘；会话快照与子代理快照的 Latest 键分命名空间，互不覆盖。

func TestSaveSessionSnapshotWritesOnlyOnChange(t *testing.T) {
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
		t.Error("会话快照是变化事件，Stable 应恒为 false")
	}

	// 同内容：变化门必须拦住，不写盘。
	again, err := SaveSessionSnapshot(root, key, stable, "task-a", "Task A")
	if err != nil {
		t.Fatalf("第二次落会话快照失败: %v", err)
	}
	if again != nil {
		t.Fatalf("稳定段未变不应再落盘，实际落了 %s", again.ID)
	}
	if got := len(ListSnapshots(root)); got != 1 {
		t.Fatalf("稳定段未变后索引应仍只有 1 条，实际 %d", got)
	}

	// 变化：再落一份，hash 必须不同。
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

// TestLegacySnapshotWithoutKindReadsAsSubagent 钉住向后兼容（§27.2 / 验收标准 4）：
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
