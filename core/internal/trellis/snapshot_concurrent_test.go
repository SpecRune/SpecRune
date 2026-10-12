package trellis

import (
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// snapshot_concurrent_test.go 钉住快照索引的**跨进程**互斥（req:injection-runtime#per-round-session-snapshot）。
//
// snapshotMu 只在进程内生效：两个 specrune 进程并发编译同一仓库时，索引的
// read-modify-write 会互相覆盖整份索引，后写者丢掉前写者的 Items/Latest 条目。
// 单进程内并发测不出这个缺陷，所以这里**真起两个实例**并发写、断言不丢条目。

// snapshotWriterEnv 是「让本测试二进制的副本充当并发写入者」的环境开关。
const snapshotWriterEnv = "SPECRUNE_TEST_SNAPSHOT_WRITER"

// TestHelperProcessSnapshotWriter 不是用例，是被 TestSnapshotIndexConcurrentWriters
// 拉起的辅助进程：向指定仓库根写 N 份快照后退出。没人拉起时立刻跳过。
func TestHelperProcessSnapshotWriter(t *testing.T) {
	if os.Getenv(snapshotWriterEnv) != "1" {
		t.Skip("只在被 TestSnapshotIndexConcurrentWriters 拉起时运行")
	}
	root := os.Getenv(snapshotWriterEnv + "_ROOT")
	prefix := os.Getenv(snapshotWriterEnv + "_PREFIX")
	count, _ := strconv.Atoi(os.Getenv(snapshotWriterEnv + "_COUNT"))
	if root == "" || prefix == "" || count <= 0 {
		fmt.Fprintln(os.Stderr, "并发写入者缺少环境变量")
		os.Exit(2)
	}
	for i := 0; i < count; i++ {
		rec := &SnapshotRecord{
			Meta: SnapshotMeta{
				ID:        fmt.Sprintf("%s-%04d", prefix, i),
				CreatedAt: "2026-01-01T00:00:00Z",
				Hash:      "h",
			},
			Block: "b",
		}
		if err := SaveSnapshot(root, rec); err != nil {
			fmt.Fprintf(os.Stderr, "写入 %s 失败: %v\n", rec.Meta.ID, err)
			os.Exit(1)
		}
	}
}

// TestSnapshotIndexConcurrentWriters 真起两个进程并发写索引，断言两边的条目
// **一条不丢**。把跨进程锁去掉（退回到只有 snapshotMu），本条会因丢条目变红。
func TestSnapshotIndexConcurrentWriters(t *testing.T) {
	root := t.TempDir()
	const writers = 2
	const perWriter = 20

	var wg sync.WaitGroup
	errs := make([]error, writers)
	outs := make([]string, writers)
	for w := 0; w < writers; w++ {
		wg.Add(1)
		go func(w int) {
			defer wg.Done()
			prefix := fmt.Sprintf("w%d", w)
			cmd := exec.Command(os.Args[0], "-test.run=^TestHelperProcessSnapshotWriter$")
			cmd.Env = append(os.Environ(),
				snapshotWriterEnv+"=1",
				snapshotWriterEnv+"_ROOT="+root,
				snapshotWriterEnv+"_PREFIX="+prefix,
				snapshotWriterEnv+"_COUNT="+strconv.Itoa(perWriter),
			)
			out, err := cmd.CombinedOutput()
			outs[w] = string(out)
			errs[w] = err
		}(w)
	}
	wg.Wait()
	for w := 0; w < writers; w++ {
		if errs[w] != nil {
			t.Fatalf("写入者 %d 失败: %v\n%s", w, errs[w], outs[w])
		}
	}

	// 磁盘上必须落满两边的正文文件。
	entries, err := os.ReadDir(snapshotsDir(root))
	if err != nil {
		t.Fatal(err)
	}
	bodyFiles := 0
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".json") && e.Name() != "index.json" {
			bodyFiles++
		}
	}
	if bodyFiles != writers*perWriter {
		t.Fatalf("磁盘应落 %d 份快照正文，实际 %d", writers*perWriter, bodyFiles)
	}

	// 索引必须收录两边的全部条目——丢条目正是跨进程竞态的症状。
	seen := map[string]bool{}
	for _, m := range ListSnapshots(root) {
		seen[m.ID] = true
	}
	var missing []string
	for w := 0; w < writers; w++ {
		for i := 0; i < perWriter; i++ {
			id := fmt.Sprintf("w%d-%04d", w, i)
			if !seen[id] {
				missing = append(missing, id)
			}
		}
	}
	if len(missing) > 0 {
		t.Fatalf("并发写后索引丢了 %d 条条目（跨进程竞态）: %v", len(missing), missing)
	}
}
