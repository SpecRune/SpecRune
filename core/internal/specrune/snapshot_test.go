package specrune

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestSnapshotRetentionMatchesSpec 锁住 req:architecture#daemon-lifecycle-retired / req:engineering#risk-and-open-items 的「单仓库保留最近
// 50 份」。
//
// 这个数字曾经是 500：既不符合规格，也让「回首 Fifty 轮」这件事在 UI 上
// 变得不可能——真正有价值的永远是最近几轮。这里把常量一起钉住，避免它
// 再次被随手改大。
func TestSnapshotRetentionMatchesSpec(t *testing.T) {
	if MaxSnapshotIndex != 50 || MaxSnapshotFiles != 50 {
		t.Fatalf("规格要求上限为 50，实际 %d / %d", MaxSnapshotIndex, MaxSnapshotFiles)
	}

	root := t.TempDir()
	base := time.Now().UTC().Add(-time.Hour)
	for i := range MaxSnapshotIndex + 12 {
		rec := &SnapshotRecord{
			Meta: SnapshotMeta{
				// 后缀保证字典序 == 时间序，即使 NewSnapshotID 在同一秒内重复
				ID:        NewSnapshotID() + fmt.Sprintf("-%03d", i),
				CreatedAt: base.Add(time.Duration(i) * time.Second).Format(time.RFC3339),
				Hash:      "hash",
			},
			Block: "注入块正文",
		}
		if err := SaveSnapshot(root, rec); err != nil {
			t.Fatalf("第 %d 份快照落盘失败: %v", i, err)
		}
	}

	if got := len(ListSnapshots(root)); got != MaxSnapshotIndex {
		t.Fatalf("索引应裁到 %d 条，实际 %d", MaxSnapshotIndex, got)
	}

	// 磁盘才是真正的账本：只裁索引不删文件会留下看不见的孤儿。
	entries, err := os.ReadDir(snapshotsDir(root))
	if err != nil {
		t.Fatalf("读取快照目录失败: %v", err)
	}
	files := 0
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") || e.Name() == "index.json" {
			continue
		}
		files++
	}
	if files > MaxSnapshotFiles {
		t.Fatalf("磁盘上的快照文件应不超过 %d，实际 %d", MaxSnapshotFiles, files)
	}
	if files == 0 {
		t.Fatalf("快照正文一个都没落盘，测试本身失效")
	}

	// 保留下来的必须是最新的那批：裁-name-oldest 的方向写反会让「最近 50 份」
	// 变成「最早 50 份」，而那正是用户最不可能回头去看的。
	latest := ListSnapshots(root)[0]
	if latest.ID[0:len(latest.ID)-4] == "" {
		t.Fatalf("快照 ID 异常: %q", latest.ID)
	}
	want := NewSnapshotID()
	if latest.CreatedAt < base.Add(time.Duration(12)*time.Second).Format(time.RFC3339) {
		t.Fatalf("保留下来的不是最新的快照: %v（对照 %v）", latest.CreatedAt, want)
	}
}

// TestSaveSnapshotCreatesIndex 顺手确认索引文件被写出来了：
// 上面的用例依赖 ListSnapshots 读索引，而索引缺失时它只会安静地返回空——
// 那种「测试通过但什么都没验证」的假绿最费时间。
func TestSaveSnapshotCreatesIndex(t *testing.T) {
	root := t.TempDir()
	if err := SaveSnapshot(root, &SnapshotRecord{
		Meta:  SnapshotMeta{ID: NewSnapshotID(), Hash: "h"},
		Block: "b",
	}); err != nil {
		t.Fatalf("SaveSnapshot 失败: %v", err)
	}
	if _, err := os.Stat(filepath.Join(snapshotsDir(root), "index.json")); err != nil {
		t.Fatalf("索引文件未生成: %v", err)
	}
}
