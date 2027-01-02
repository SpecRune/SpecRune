package specrune

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"specrune/internal/disk"
	"specrune/internal/fslock"
)

// snapshot_concurrent_test.go 钉住快照索引的**跨进程**互斥（req:injection-runtime#per-round-session-snapshot）。
//
// snapshotMu 只在进程内生效：两个 specrune 进程并发编译同一仓库时，索引的
// read-modify-write 会互相覆盖整份索引，后写者丢掉前写者的 Items/Latest 条目。
// 单进程内并发测不出这个缺陷，所以这里**真起两个实例**并发写、断言不丢条目。

// snapshotWriterEnv 是「让本测试二进制的副本充当并发写入者」的环境开关。
const snapshotWriterEnv = "SPECRUNE_TEST_SNAPSHOT_WRITER"

// TestHelperProcessSnapshotWriter 不是用例，是被 TestSnapshotIndexConcurrentWriters
// 拉起的辅助进程。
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
	for i := range count {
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
	for w := range writers {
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
	for w := range writers {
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
	for w := range writers {
		for i := range perWriter {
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

// TestSnapshotIndexLockIgnoresLegacyFile 钉住旧模型留下的锁文件不再挡路：
// 不看内容、不看 mtime，直接加内核锁。
func TestSnapshotIndexLockIgnoresLegacyFile(t *testing.T) {
	root := t.TempDir()
	lockPath := snapshotIndexLockPath(root)
	if err := os.MkdirAll(filepath.Dir(lockPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(lockPath, []byte("12345\nold-token\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-24 * time.Hour)
	if err := os.Chtimes(lockPath, old, old); err != nil {
		t.Fatal(err)
	}

	ran := false
	if err := withSnapshotIndexLock(root, func() error {
		ran = true
		return nil
	}); err != nil {
		t.Fatalf("旧内容 / 任意 mtime 的锁文件不得阻碍获取: %v", err)
	}
	if !ran {
		t.Fatal("拿到锁后必须执行回调")
	}
	if _, err := os.Stat(lockPath); err != nil {
		t.Fatalf("释放不得删除锁文件: %v", err)
	}
}

// TestSnapshotIndexLockFailsSoftWhenBusy 钉住被占用时在预算内重试、超时返回
// ErrBusy（调用方按 fail-soft 处理），且回调不被执行。
func TestSnapshotIndexLockFailsSoftWhenBusy(t *testing.T) {
	root := t.TempDir()
	lock, err := disk.TryAcquireKernelLock(snapshotIndexLockPath(root))
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Release()

	start := time.Now()
	ran := false
	err = withSnapshotIndexLock(root, func() error {
		ran = true
		return nil
	})
	elapsed := time.Since(start)
	if !errors.Is(err, fslock.ErrBusy) {
		t.Fatalf("被占用超时应返回 ErrBusy，实际: %v", err)
	}
	if ran {
		t.Fatal("没拿到锁不得执行回调")
	}
	if elapsed < snapshotIndexLockWait || elapsed > snapshotIndexLockWait+5*time.Second {
		t.Fatalf("重试预算应约等于 %s，实际 %s", snapshotIndexLockWait, elapsed)
	}
}

// TestSnapshotIndexLockRejectsUnsupportedFs 钉住非 busy 的加锁错误立刻返回，
// 不烧满重试预算。
func TestSnapshotIndexLockRejectsUnsupportedFs(t *testing.T) {
	oldLock := disk.TryLockFile
	t.Cleanup(func() { disk.TryLockFile = oldLock })
	disk.TryLockFile = func(*os.File) error { return errors.New("operation not supported") }

	root := t.TempDir()
	start := time.Now()
	ran := false
	err := withSnapshotIndexLock(root, func() error {
		ran = true
		return nil
	})
	if err == nil || !strings.Contains(err.Error(), "operation not supported") {
		t.Fatalf("非 busy 加锁错误应原样返回，实际: %v", err)
	}
	if ran {
		t.Fatal("没拿到锁不得执行回调")
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("非 busy 错误应立即返回，实际耗时 %s", elapsed)
	}
}
