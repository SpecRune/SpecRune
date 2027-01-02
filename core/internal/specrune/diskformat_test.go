package specrune

import (
	"bytes"
	"encoding/hex"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"specrune/internal/disk"
	"specrune/internal/session"
	"specrune/internal/task"
)

// TestCreateTaskInitialKeys 钉 task.json 的初始键集与缺省值（req:core/disk-format#task-json-keys）：
// Go 写盘、fork 直读，键名或缺省值一漂移只有 fork 运行时才暴露。
func TestCreateTaskInitialKeys(t *testing.T) {
	root := t.TempDir()
	initTaskRepo(t, root)
	res, err := CreateTask(root, task.CreateParams{Title: "t", Slug: "keys", Description: "d", NoStart: true})
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	data, err := disk.ReadJSONMap(filepath.Join(res.TaskDir, disk.FileTaskJSON))
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"assignee", "base_branch", "branch", "children", "commit", "completedAt", "createdAt",
		"creator", "description", "dev_type", "id", "meta", "name", "notes", "package", "parent", "pr_url",
		"priority", "relatedFiles", "scope", "status", "subtasks", "title", "worktree_path"}
	if got := slices.Sorted(maps.Keys(data)); !slices.Equal(got, want) {
		t.Fatalf("初始键集变了：\n得到 %v\n期望 %v（depends_on / decompose_reason 应缺键）", got, want)
	}
	for k, want := range map[string]any{"id": "keys", "name": "keys", "title": "t", "description": "d",
		"status": task.StatusPlanning, "priority": "P2", "notes": "", "createdAt": disk.Today(), "completedAt": nil,
		"creator": "tester", "assignee": "tester", "dev_type": nil, "scope": nil, "branch": nil, "commit": nil,
		"pr_url": nil, "parent": nil, "worktree_path": nil, "package": nil} {
		if data[k] != want {
			t.Errorf("%s = %#v，期望 %#v", k, data[k], want)
		}
	}
	if _, err := time.Parse("2006-01-02", data["createdAt"].(string)); err != nil {
		t.Errorf("createdAt 应为 YYYY-MM-DD，实际 %q", data["createdAt"])
	}
	for k, want := range map[string]any{"subtasks": []any{}, "children": []any{}, "relatedFiles": []any{}, "meta": map[string]any{}} {
		if !reflect.DeepEqual(data[k], want) {
			t.Errorf("%s 初始应为空值，实际 %#v", k, data[k])
		}
	}
}

// TestArchiveMonthIsNotPersisted 钉「__archiveMonth 不是磁盘键」（req:core/disk-format#task-json-keys）：
// 它只在读侧注入内存；一旦落盘就成了 fork 与看板都对不上的幽灵键。
func TestArchiveMonthIsNotPersisted(t *testing.T) {
	root := t.TempDir()
	initTaskRepo(t, root)
	res, err := CreateTask(root, task.CreateParams{Title: "t", Slug: "am", Description: "d", NoStart: true})
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	arch, err := ArchiveTask(root, task.ArchiveParams{Ref: res.TaskRef, SkipBranchValidation: true, NoCommit: true})
	if err != nil {
		t.Fatalf("ArchiveTask: %v", err)
	}
	tasks, err := task.IterArchivedTasks(root)
	if err != nil || len(tasks) != 1 {
		t.Fatalf("归档后应恰有 1 个归档任务：err=%v n=%d", err, len(tasks))
	}
	if got := tasks[0].Raw["__archiveMonth"]; got != arch.Month {
		t.Fatalf("读侧注入的 __archiveMonth = %v，期望 %q", got, arch.Month)
	}
	raw, err := os.ReadFile(filepath.Join(disk.ArchiveDir(root), arch.Month, filepath.Base(res.TaskDir), disk.FileTaskJSON))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(raw, []byte("__archiveMonth")) {
		t.Fatalf("__archiveMonth 不得写盘：%s", raw)
	}
}

// TestSnapshotDiskKeys 钉快照文件与索引的键集（req:core/disk-format#snapshot）：
// 看板按这些键直读，键名一改它就静默显示空数据，而全套测试仍绿。
func TestSnapshotDiskKeys(t *testing.T) {
	root := t.TempDir()
	err := session.SaveSnapshot(root, &session.SnapshotRecord{
		Meta: session.SnapshotMeta{ID: "s1", Kind: "session", RepoRoot: root, TaskRef: "t", TaskName: "t",
			Agent: "check", ContextKey: "k", CreatedAt: "c", Bytes: 3, EntryCount: 1, DroppedCount: 1, Stable: true, Hash: "h"},
		Block: "b", Warnings: []string{"w"}, Limits: map[string]int{"maxEntries": 1},
	})
	if err != nil {
		t.Fatalf("SaveSnapshot: %v", err)
	}
	rec, err := disk.ReadJSONMap(filepath.Join(session.SnapshotsDir(root), "s1.json"))
	if err != nil {
		t.Fatal(err)
	}
	idx, err := disk.ReadJSONMap(filepath.Join(session.SnapshotsDir(root), "index.json"))
	if err != nil {
		t.Fatal(err)
	}
	keys := func(m map[string]any) []string { return slices.Sorted(maps.Keys(m)) }
	wantMeta := []string{"agent", "bytes", "contextKey", "createdAt", "droppedCount", "entryCount", "hash",
		"id", "kind", "repoRoot", "stable", "taskName", "taskRef"}
	meta, _ := rec["meta"].(map[string]any)
	items, _ := idx["items"].([]any)
	// 1 写死而不是引用 SnapshotIndexVersion：要钉的正是文档里那个字面值。
	if len(items) != 1 || idx["version"] != float64(1) {
		t.Fatalf("索引应有 1 条且 version = 1，实际 %d 条 / %v", len(items), idx["version"])
	}
	item, _ := items[0].(map[string]any)
	for _, c := range []struct {
		name      string
		got, want []string
	}{
		{"快照文件", keys(rec), []string{"block", "dropped", "entries", "limits", "meta", "warnings"}},
		{"meta", keys(meta), wantMeta},
		{"索引", keys(idx), []string{"items", "latest", "version"}},
		{"索引条目", keys(item), wantMeta},
	} {
		if !slices.Equal(c.got, c.want) {
			t.Errorf("%s 键集 = %v，期望 %v", c.name, c.got, c.want)
		}
	}
}

// TestNewSnapshotIDIsUTCTimestampPrefixed 钉快照 ID 的形态（req:core/disk-format#snapshot）：
// <UTC 时刻>-<6 位十六进制>，字典序即时间序；换成本地时间，跨时区的机器各写各的。
func TestNewSnapshotIDIsUTCTimestampPrefixed(t *testing.T) {
	before := time.Now().Add(-2 * time.Minute).UTC()
	id := session.NewSnapshotID()
	after := time.Now().Add(2 * time.Minute).UTC()
	prefix, suffix, ok := strings.Cut(id, "-")
	if !ok {
		t.Fatalf("快照 ID 应为 <UTC 时间戳>-<随机后缀>，实际 %q", id)
	}
	stamp, err := time.Parse("20060102T150405Z", prefix)
	if err != nil || stamp.Before(before) || stamp.After(after) {
		t.Errorf("快照 ID 前缀应是当前 UTC 时刻，实际 %q（解析 %v）", prefix, err)
	}
	if _, err := hex.DecodeString(suffix); err != nil || len(suffix) != 6 {
		t.Errorf("快照 ID 后缀应是 6 位十六进制，实际 %q（%v）", suffix, err)
	}
}

// TestReadContextFileAcceptsPathDescriptionAlias 钉解析侧容忍别名
// （req:core/disk-format#artifacts-and-manifest）：别名是手改清单的容错，不生效就该在这里红。
func TestReadContextFileAcceptsPathDescriptionAlias(t *testing.T) {
	rows, err := task.ReadContextFile(writeBadRowManifest(t, "{\"path\":\"docs/x.md\",\"description\":\"别名\"}\n"))
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].File != "docs/x.md" || rows[0].Reason != "别名" || rows[0].Skipped != "" {
		t.Fatalf("path/description 别名应被读成 file/reason 的合法条目：%+v", rows)
	}
}

// TestAppendContextEntryWritesCanonicalKeys 钉写侧只用规范键
// （req:core/disk-format#artifacts-and-manifest）：别名是容错，不是第二种规范形态。
func TestAppendContextEntryWritesCanonicalKeys(t *testing.T) {
	dir := t.TempDir()
	if err := task.AppendContextEntry(dir, disk.FileImplementJL, "a.md", "why"); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, disk.FileImplementJL))
	if err != nil {
		t.Fatal(err)
	}
	if got, want := strings.TrimSpace(string(raw)), `{"file":"a.md","reason":"why"}`; got != want {
		t.Fatalf("写侧只写规范键：\n得到 %s\n期望 %s", got, want)
	}
}

// TestGenerateSessionRecordIDUsesUTCInstant 钉「记录文件名是 UTC 时刻」
// （req:core/disk-format#session-record-file）：用本地时间，同一时刻在不同时区的机器上
// 会得到不同文件名，文件名序不再是时间序。
func TestGenerateSessionRecordIDUsesUTCInstant(t *testing.T) {
	now := time.Date(2026, 10, 8, 1, 30, 45, 0, time.FixedZone("UTC+8", 8*3600)) // UTC 是前一天 17:30:45
	if id := session.GenerateSessionRecordID(now, func(string) bool { return false }); !strings.HasPrefix(id, "20261007T173045-") {
		t.Fatalf("ID 应取 UTC 时刻 20261007T173045，实际 %q", id)
	}
}

// writeBadRowManifest 在临时目录写一份 implement.jsonl 夹具（task 包测试有同名夹具，各自持有）。
func writeBadRowManifest(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), disk.FileImplementJL)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}
