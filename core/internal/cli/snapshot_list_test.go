package cli

import (
	"strings"
	"testing"

	"specrune/internal/specrune"
)

// TestSnapshotListLabelsLegacyRecordsAsSubagent 钉住 req:injection-runtime#per-round-session-snapshot 的类型展示（验收标准 4）：
// snapshot list 必须把 Kind=="session" 标成「会话」，其余（含升级前无 Kind 的
// 旧记录）标成「子代理」——旧记录不能在列表里变成空白或被误标类型。
func TestSnapshotListLabelsLegacyRecordsAsSubagent(t *testing.T) {
	root, app := initProject(t)

	// 旧记录：无 Kind，Latest 键按子代理命名空间。
	if err := specrune.SaveSnapshot(root, &specrune.SnapshotRecord{
		Meta: specrune.SnapshotMeta{
			ID: specrune.NewSnapshotID(), TaskRef: "t", Agent: "implement",
			CreatedAt: "2026-09-28T00:00:00Z",
		},
		Block: "legacy block",
	}); err != nil {
		t.Fatalf("落旧记录失败: %v", err)
	}
	// 会话快照：带 Kind=session。
	if _, err := specrune.SaveSessionSnapshot(root, "ctx", "stable text", "t", "任务 T"); err != nil {
		t.Fatalf("落会话快照失败: %v", err)
	}

	var out strings.Builder
	app.Stdout = &out
	if err := app.cmdSnapshot([]string{"list"}); err != nil {
		t.Fatalf("snapshot list 失败: %v", err)
	}
	got := out.String()
	if !strings.Contains(got, "会话") {
		t.Errorf("会话快照应标为「会话」:\n%s", got)
	}
	if !strings.Contains(got, "子代理") {
		t.Errorf("旧记录（无 Kind）应标为「子代理」:\n%s", got)
	}
}
