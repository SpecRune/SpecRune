package fslock

import (
	"bufio"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestTryLockExclusiveConflictsAcrossHandles(t *testing.T) {
	path := filepath.Join(t.TempDir(), "lock")
	first, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = first.Close() }()
	if err := TryLockExclusive(first); err != nil {
		t.Fatalf("首次加锁失败: %v", err)
	}

	second, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = second.Close() }()
	if err := TryLockExclusive(second); !errors.Is(err, ErrBusy) {
		t.Fatalf("同一文件第二个句柄应得到 ErrBusy，实际: %v", err)
	}

	if err := Unlock(first); err != nil {
		t.Fatalf("解锁失败: %v", err)
	}
	if err := TryLockExclusive(second); err != nil {
		t.Fatalf("解锁后第二个句柄应能拿到锁: %v", err)
	}
	if err := Unlock(second); err != nil {
		t.Fatalf("解锁失败: %v", err)
	}
}

// fslockHolderEnv 让本测试二进制的副本充当持锁者：拿锁后打印 ready 并挂起。
const fslockHolderEnv = "SPECRUNE_TEST_FSLOCK_HOLDER"

func TestHelperProcessHoldFsLock(t *testing.T) {
	if os.Getenv(fslockHolderEnv) != "1" {
		t.Skip("只在被 TestLockReleasedWhenHolderProcessDies 拉起时运行")
	}
	path := os.Getenv(fslockHolderEnv + "_PATH")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		os.Exit(2)
	}
	if err := TryLockExclusive(f); err != nil {
		os.Exit(1)
	}
	_, _ = os.Stdout.WriteString("locked\n")
	select {}
}

// TestLockReleasedWhenHolderProcessDies 钉住内核锁的核心契约：持锁进程被杀，
// 锁随进程退出释放，不需要任何过期阈值或人工清理。
func TestLockReleasedWhenHolderProcessDies(t *testing.T) {
	path := filepath.Join(t.TempDir(), "lock")
	cmd := exec.Command(os.Args[0], "-test.run=^TestHelperProcessHoldFsLock$")
	cmd.Env = append(os.Environ(), fslockHolderEnv+"=1", fslockHolderEnv+"_PATH="+path)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatalf("起辅助进程失败: %v", err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	})
	line, err := bufio.NewReader(stdout).ReadString('\n')
	if err != nil || strings.TrimSpace(line) != "locked" {
		t.Fatalf("辅助进程未就绪: line=%q err=%v", line, err)
	}

	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	if err := TryLockExclusive(f); !errors.Is(err, ErrBusy) {
		t.Fatalf("持锁进程活着时必须 ErrBusy，实际: %v", err)
	}

	if err := cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = cmd.Wait()

	deadline := time.Now().Add(time.Second)
	for {
		err = TryLockExclusive(f)
		if err == nil {
			break
		}
		if !errors.Is(err, ErrBusy) || time.Now().After(deadline) {
			t.Fatalf("持锁进程被杀后锁必须释放，实际: %v", err)
		}
		time.Sleep(5 * time.Millisecond)
	}
	if err := Unlock(f); err != nil {
		t.Fatalf("解锁失败: %v", err)
	}
}
