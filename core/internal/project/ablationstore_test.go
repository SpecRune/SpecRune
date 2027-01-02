package project

import (
	"bufio"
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
	"specrune/internal/install"
)

// 消融是本工具唯一会**批量移动/删除用户文件**的操作，而它的项目锁、指纹形态
// 区分与回滚协议此前只有经由 lifecycle 的间接覆盖。断言钉行为，不钉存在性
// （quality-guidelines.md）：把被测的那处改坏，用例必须红在断言上。
//
// 平台纪律：造完前提先探测它真的成立，平台表达不了就跳过并写明原因，
// 不用一条永远绿的断言假装覆盖。

// mustSymlink 造一个符号链接；造不出来就跳过并写明原因。
//
// 前提必须探测而不是假设：Windows 未开开发者模式、也不是管理员运行时，
// os.Symlink 直接失败（"A required privilege is not held by the client"）。
// 这说明该平台当前根本表达不了这个场景，跳过并留原因，
// 而不是让整条用例红掉或假装覆盖。
func mustSymlink(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("当前平台无法创建符号链接，跳过符号链接用例: %v", err)
	}
}

func TestFingerprintDistinguishesFourShapes(t *testing.T) {
	dir := t.TempDir()

	file := filepath.Join(dir, "file.txt")
	if err := os.WriteFile(file, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	sub := filepath.Join(dir, "sub")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link.txt")
	mustSymlink(t, file, link)

	absent, err := FingerprintPath(filepath.Join(dir, "nope"))
	if err != nil {
		t.Fatal(err)
	}
	fileFp, err := FingerprintPath(file)
	if err != nil {
		t.Fatal(err)
	}
	dirFp, err := FingerprintPath(sub)
	if err != nil {
		t.Fatal(err)
	}
	linkFp, err := FingerprintPath(link)
	if err != nil {
		t.Fatal(err)
	}

	want := map[PathKind]PathFingerprint{
		PathAbsent:    absent,
		PathFile:      fileFp,
		PathDirectory: dirFp,
		PathSymlink:   linkFp,
	}
	got := map[PathKind]PathFingerprint{
		absent.Kind: absent,
		fileFp.Kind: fileFp,
		dirFp.Kind:  dirFp,
		linkFp.Kind: linkFp,
	}
	if len(got) != 4 {
		t.Fatalf("四种形态必须各自得到不同的 Kind，实际 %#v", got)
	}
	for kind, fp := range want {
		if fp.Kind != kind {
			t.Errorf("%s 形态的指纹 Kind 不对: %#v", kind, fp)
		}
	}

	// 形态两两之间不得相等——这是「还原时不能把链接还原成普通文件」的前提。
	kinds := []PathKind{PathAbsent, PathFile, PathDirectory, PathSymlink}
	for i := range kinds {
		for j := range kinds {
			if i == j {
				continue
			}
			if FingerprintsEqual(want[kinds[i]], want[kinds[j]]) {
				t.Errorf("%s 与 %s 的指纹不得判为相等", kinds[i], kinds[j])
			}
		}
	}
}

// TestFingerprintEmptyFileDiffersFromAbsent 钉住「不存在」与「空」必须能区分。
//
// 代码注释里写明用指纹而不是哈希的原因之一就是「只记哈希会把『不存在』和
// 『空』混在一起」。
func TestFingerprintEmptyFileDiffersFromAbsent(t *testing.T) {
	dir := t.TempDir()
	empty := filepath.Join(dir, "empty.txt")
	if err := os.WriteFile(empty, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	emptyFp, err := FingerprintPath(empty)
	if err != nil {
		t.Fatal(err)
	}
	absentFp, err := FingerprintPath(filepath.Join(dir, "absent.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if emptyFp.Kind != PathFile || emptyFp.Size != 0 || emptyFp.SHA256 == "" {
		t.Fatalf("空文件的指纹不对: %#v", emptyFp)
	}
	if FingerprintsEqual(emptyFp, absentFp) {
		t.Fatal("空文件与不存在的路径必须判为不同")
	}
}

// TestFingerprintSymlinkRecordsTarget 钉住「链接身份是被管理对象的一部分」。
//
// 链接的指纹必须记目标路径而不是目标文件的内容：两个指向不同目标的链接
// 内容可能相同，但它们是两个不同的受管对象。
func TestFingerprintSymlinkRecordsTarget(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "a.txt")
	b := filepath.Join(dir, "b.txt")
	for _, p := range []string{a, b} {
		if err := os.WriteFile(p, []byte("same content"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	linkA := filepath.Join(dir, "linkA")
	linkB := filepath.Join(dir, "linkB")
	mustSymlink(t, a, linkA)
	mustSymlink(t, b, linkB)

	fpA, err := FingerprintPath(linkA)
	if err != nil {
		t.Fatal(err)
	}
	fpB, err := FingerprintPath(linkB)
	if err != nil {
		t.Fatal(err)
	}
	if fpA.Kind != PathSymlink || fpA.Target != a {
		t.Fatalf("符号链接指纹必须记目标路径而非目标内容: %#v", fpA)
	}
	// 叶子不跟随：链接的指纹不得等于它所指文件的指纹。
	targetFp, err := FingerprintPath(a)
	if err != nil {
		t.Fatal(err)
	}
	if FingerprintsEqual(fpA, targetFp) {
		t.Fatal("符号链接与其目标文件必须判为不同")
	}
	// 指向不同目标的链接即使内容相同也必须判为不同。
	if FingerprintsEqual(fpA, fpB) {
		t.Fatal("指向不同目标的符号链接不得判为相等")
	}

	// 改指向必须改变指纹。
	if err := os.Remove(linkA); err != nil {
		t.Fatal(err)
	}
	mustSymlink(t, b, linkA)
	movedFp, err := FingerprintPath(linkA)
	if err != nil {
		t.Fatal(err)
	}
	if FingerprintsEqual(fpA, movedFp) {
		t.Fatal("改指向后符号链接指纹必须变化")
	}
}

// TestFingerprintTracksNestedContent 钉住目录指纹把子项内容算进去。
//
// 代码注释写明：只哈希文件名的实现会把「某个文件被改了」判成「目录没变」。
// 所以用例必须改**嵌套**文件的内容——只改顶层文件会绕开这条。
func TestFingerprintTracksNestedContent(t *testing.T) {
	dir := t.TempDir()
	nested := filepath.Join(dir, "a", "b", "deep.md")
	if err := os.MkdirAll(filepath.Dir(nested), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(nested, []byte("v1"), 0o644); err != nil {
		t.Fatal(err)
	}
	before, err := FingerprintPath(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(nested, []byte("v2-changed"), 0o644); err != nil {
		t.Fatal(err)
	}
	after, err := FingerprintPath(dir)
	if err != nil {
		t.Fatal(err)
	}
	if FingerprintsEqual(before, after) {
		t.Fatal("嵌套文件内容变化后目录指纹必须变化")
	}
}

func TestExpectedFileFingerprintMatchesFileOnDisk(t *testing.T) {
	dir := t.TempDir()
	content := "line1\nline2\n"
	path := filepath.Join(dir, "written.txt")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	actual, err := FingerprintPath(path)
	if err != nil {
		t.Fatal(err)
	}
	expected := ExpectedFileFingerprint(content, actual.Mode)
	if !FingerprintsEqual(actual, expected) {
		t.Fatalf("按内容推出的指纹必须等于落盘后取到的指纹:\n实际 %#v\n期望 %#v", actual, expected)
	}
	if expected.Size != int64(len(content)) || expected.Kind != PathFile {
		t.Fatalf("推出的指纹形态/大小不对: %#v", expected)
	}

	// 权限位参与相等性：同一份内容、不同权限不是同一个受管对象。
	if FingerprintsEqual(expected, ExpectedFileFingerprint(content, expected.Mode^0o111)) {
		t.Fatal("权限位不同的文件指纹不得判为相等")
	}
	// 内容不同也不是同一个受管对象。
	if FingerprintsEqual(expected, ExpectedFileFingerprint(content+"x", expected.Mode)) {
		t.Fatal("内容不同的文件指纹不得判为相等")
	}
}

// TestFingerprintModeParticipatesInEquality 只在 POSIX 上有意义。
//
// ModeBits 在 Windows 上恒为 0（无 POSIX 权限位），所以权限位的可观测性
// 只能断言 POSIX；这是平台事实，不是覆盖缺口。
func TestFingerprintModeParticipatesInEquality(t *testing.T) {
	if install.IsWindows() {
		t.Skip("Windows 无 POSIX 权限位，ModeBits 恒为 0")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "script.sh")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	before, err := FingerprintPath(path)
	if err != nil {
		t.Fatal(err)
	}
	if before.Mode != 0o644 {
		t.Fatalf("权限位应被读入指纹，实际 %#o", before.Mode)
	}
	if err := os.Chmod(path, 0o755); err != nil {
		t.Fatal(err)
	}
	after, err := FingerprintPath(path)
	if err != nil {
		t.Fatal(err)
	}
	if FingerprintsEqual(before, after) {
		t.Fatal("权限位变化后文件指纹必须变化")
	}
}

// ablationTestPaths 造一组指向项目外的临时事务路径。
func ablationTestPaths(t *testing.T, projectRoot string) TransactionPaths {
	t.Helper()
	paths, err := GetTransactionPaths(projectRoot, t.TempDir())
	if err != nil {
		t.Fatalf("算事务路径失败: %v", err)
	}
	return paths
}

// TestAblationLockConcurrentAcquireOnlyOneWins 钉住同一时刻只有一个持锁者。
//
// 预置的锁文件是老实现会当成「持锁者已死且够老」然后回收的那种：旧实现
// 「判死 → 删 → 建」三步之间能被插队，8 路并发抢同一把老锁时会出现多于一个
// 成功者。内核锁下只有一个能拿到。
func TestAblationLockConcurrentAcquireOnlyOneWins(t *testing.T) {
	const rounds = 100
	const racers = 8
	for range rounds {
		paths := ablationTestPaths(t, t.TempDir())
		if err := os.WriteFile(paths.LockFile, []byte("999999\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		old := time.Now().Add(-2 * time.Hour)
		if err := os.Chtimes(paths.LockFile, old, old); err != nil {
			t.Fatal(err)
		}
		start := make(chan struct{})
		locks := make(chan *disk.KernelLock, racers)
		var wg sync.WaitGroup
		for range racers {
			wg.Go(func() {
				<-start
				lock, err := acquireAblationLock(paths)
				if err == nil {
					locks <- lock
				}
			})
		}
		close(start)
		wg.Wait()
		close(locks)
		var winners []*disk.KernelLock
		for lock := range locks {
			winners = append(winners, lock)
		}
		for _, lock := range winners {
			lock.Release()
		}
		if len(winners) != 1 {
			t.Fatalf("同一把锁应恰好一个持有者，实际 %d 个", len(winners))
		}
	}
}

// TestAblationLockBusyThenReleaseAndKeepFile 钉住互斥、文案与「释放不删文件」。
func TestAblationLockBusyThenReleaseAndKeepFile(t *testing.T) {
	paths := ablationTestPaths(t, t.TempDir())
	lock, err := acquireAblationLock(paths)
	if err != nil {
		t.Fatalf("首次加锁失败: %v", err)
	}
	second, err := acquireAblationLock(paths)
	if err == nil {
		second.Release()
		lock.Release()
		t.Fatal("锁被持有时第二个调用必须被拒绝")
	}
	if !strings.Contains(err.Error(), "已有另一个消融操作在进行中") {
		t.Fatalf("拒绝文案应指出已有操作在进行中，实际: %v", err)
	}
	if got := readFile(t, paths.LockFile); !strings.HasPrefix(got, strconv.Itoa(os.Getpid())+"\n") {
		t.Fatalf("被拒时不得改写锁文件，实际 %q", got)
	}

	lock.Release()
	again, err := acquireAblationLock(paths)
	if err != nil {
		t.Fatalf("释放后必须能立刻再拿: %v", err)
	}
	again.Release()
	if _, err := os.Stat(paths.LockFile); err != nil {
		t.Fatalf("释放不得删除锁文件: %v", err)
	}
}

// TestAblationLockIgnoresLegacyFile 钉住旧模型留下的锁文件不再挡路：
// 不看内容、不看 mtime，直接加内核锁。
func TestAblationLockIgnoresLegacyFile(t *testing.T) {
	cases := map[string]string{
		"legacy":  strconv.Itoa(os.Getpid()) + "\nold-token\n",
		"garbage": "not-a-pid",
		"empty":   "",
	}
	for name, content := range cases {
		t.Run(name, func(t *testing.T) {
			paths := ablationTestPaths(t, t.TempDir())
			if err := os.WriteFile(paths.LockFile, []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
			old := time.Now().Add(-24 * time.Hour)
			if err := os.Chtimes(paths.LockFile, old, old); err != nil {
				t.Fatal(err)
			}
			lock, err := acquireAblationLock(paths)
			if err != nil {
				t.Fatalf("旧内容 / 任意 mtime 的锁文件不得阻碍获取: %v", err)
			}
			lock.Release()
		})
	}
}

// TestAblationLockRejectsUnsupportedLockError 钉住「凡是不确定，一律选挡住」：
// 文件系统不支持文件锁时拒绝开始消融，不放行、不退回 O_EXCL。
func TestAblationLockRejectsUnsupportedLockError(t *testing.T) {
	oldLock := disk.TryLockFile
	t.Cleanup(func() { disk.TryLockFile = oldLock })
	disk.TryLockFile = func(*os.File) error { return errors.New("operation not supported") }

	paths := ablationTestPaths(t, t.TempDir())
	if _, err := acquireAblationLock(paths); err == nil {
		t.Fatal("文件系统不支持文件锁时必须拒绝开始消融")
	} else {
		if !strings.Contains(err.Error(), "operation not supported") {
			t.Fatalf("系统错误应原样带出，实际: %v", err)
		}
		if strings.Contains(err.Error(), "在进行中") {
			t.Fatalf("不支持文件锁不是「被占用」，不得报成进行中: %v", err)
		}
	}

	_, err := WithAblationProjectLock(paths, func() (struct{}, error) {
		t.Error("加锁失败时不得执行操作")
		return struct{}{}, nil
	})
	if err == nil {
		t.Fatal("加锁失败时 WithAblationProjectLock 必须返回错误")
	}
}

// ablationLockHolderEnv 让本测试二进制的副本充当持锁者：拿锁后打印 ready 并挂起。
const ablationLockHolderEnv = "SPECRUNE_TEST_ABLATION_LOCK_HOLDER"

func TestHelperProcessAblationLockHolder(t *testing.T) {
	if os.Getenv(ablationLockHolderEnv) != "1" {
		t.Skip("只在被 TestAblationLockReleasedWhenHolderKilled 拉起时运行")
	}
	project := os.Getenv(ablationLockHolderEnv + "_PROJECT")
	paths, err := GetTransactionPaths(project, GetAblationStateRoot())
	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	lock, err := acquireAblationLock(paths)
	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer lock.Release()
	_, _ = fmt.Println("locked")
	select {}
}

// TestAblationLockReleasedWhenHolderKilled 钉住内核锁的核心收益：持锁进程被杀，
// 锁随进程退出释放，下一个消融立刻能开始，不需要等任何过期阈值。
func TestAblationLockReleasedWhenHolderKilled(t *testing.T) {
	project := t.TempDir()
	stateRoot := t.TempDir()
	paths, err := GetTransactionPaths(project, stateRoot)
	if err != nil {
		t.Fatal(err)
	}

	cmd := exec.Command(os.Args[0], "-test.run=^TestHelperProcessAblationLockHolder$")
	cmd.Env = append(os.Environ(),
		ablationLockHolderEnv+"=1",
		ablationLockHolderEnv+"_PROJECT="+project,
		AblationStateRootEnv+"="+stateRoot,
	)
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

	if lock, err := acquireAblationLock(paths); err == nil {
		lock.Release()
		t.Fatal("持锁进程活着时第二个调用必须被拒绝")
	}

	if err := cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = cmd.Wait()

	deadline := time.Now().Add(time.Second)
	for {
		lock, err := acquireAblationLock(paths)
		if err == nil {
			lock.Release()
			break
		}
		if !errors.Is(err, fslock.ErrBusy) || time.Now().After(deadline) {
			t.Fatalf("持锁进程被杀后锁必须立刻可拿: %v", err)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestWithAblationProjectLockReleasesOnError(t *testing.T) {
	paths := ablationTestPaths(t, t.TempDir())

	_, err := WithAblationProjectLock(paths, func() (struct{}, error) {
		return struct{}{}, os.ErrPermission
	})
	if !errors.Is(err, os.ErrPermission) {
		t.Fatalf("操作失败必须把错误原样返回，实际: %v", err)
	}
	if _, err := os.Stat(paths.LockFile); err != nil {
		t.Fatalf("锁文件必须保留: %v", err)
	}
	lock, err := acquireAblationLock(paths)
	if err != nil {
		t.Fatalf("操作失败后锁必须已释放: %v", err)
	}
	lock.Release()

	got, err := WithAblationProjectLock(paths, func() (string, error) {
		return "value", nil
	})
	if err != nil || got != "value" {
		t.Fatalf("泛型包装必须把结果与错误都带出来: %q / %v", got, err)
	}
	again, err := acquireAblationLock(paths)
	if err != nil {
		t.Fatalf("操作成功后锁必须已释放: %v", err)
	}
	again.Release()
}

// TestRollbackRestoresMidAblationState 覆盖 R4 的回滚后状态。
//
// 这条用例针对的是 :948-950 那条注释描述的场景：回滚过程中父目录可能暂时
// 既不等于消融前也不等于消融后（子项已删、父目录还在）。用还原的冲突预检
// 规则去卡回滚，会让回滚在自己制造的中间态上失败。
//
// 所以用例先断言**同样的状态下正常还原会被冲突预检拒绝**——这一步保证本
// 用例没有走成「什么都没发生」的平凡路径——再断言回滚仍然能完成还原。
func TestRollbackRestoresMidAblationState(t *testing.T) {
	project := t.TempDir()
	stateRoot := t.TempDir()
	t.Setenv(AblationStateRootEnv, stateRoot)

	secret := "# my private spec\n"
	writeFile(t, filepath.Join(project, ".specrune/spec/backend/index.md"), secret)
	writeFile(t, filepath.Join(project, ".pi/agents/a.md"), "agent")

	absent := PathFingerprint{Kind: PathAbsent}
	entryFor := func(rel string) AblationEntry {
		t.Helper()
		pre, err := FingerprintPath(filepath.Join(project, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("取 %s 的指纹失败: %v", rel, err)
		}
		if pre.Kind == PathAbsent {
			t.Fatalf("%s 在暂存前必须存在", rel)
		}
		return AblationEntry{
			RelativePath:    rel,
			Pre:             pre,
			ExpectedAblated: absent,
			BackupPath:      "backup/" + rel,
		}
	}

	entries := []AblationEntry{
		entryFor(".specrune"),
		entryFor(".specrune/spec/backend/index.md"),
		entryFor(".pi/agents/a.md"),
	}

	tx, err := StageAblationTransaction(StageAblationInput{
		ProjectRoot: project,
		Manifest: install.TemplateHashes{
			".specrune/spec/backend/index.md": install.ComputeHash(secret),
			".pi/agents/a.md":                 install.ComputeHash("agent"),
		},
		Entries: entries,
	}, StageAblationOptions{Version: "0.1.0"})
	if err != nil {
		t.Fatalf("暂存失败: %v", err)
	}
	if err := TransitionAblationState(tx, AblationApplied); err != nil {
		t.Fatal(err)
	}

	// 制造消融中途的中间态：受管文件已删，但 `.specrune` 这个父目录条目还在，
	// 且它的内容已经不等于消融前（嵌套文件没了）。
	if err := os.Remove(filepath.Join(project, ".specrune/spec/backend/index.md")); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(project, ".pi/agents/a.md")); err != nil {
		t.Fatal(err)
	}

	// 同样状态下，正常还原必须被冲突预检拦下（`.specrune` 目录既不是前也不是后）。
	reloaded, err := LoadAblationTransaction(project)
	if err != nil || reloaded == nil {
		t.Fatalf("加载事务失败: %v", err)
	}
	conflicts, err := CollectRestoreConflicts(reloaded)
	if err != nil {
		t.Fatalf("冲突预检失败: %v", err)
	}
	if len(conflicts) == 0 {
		t.Fatal("中间态必须被冲突预检拦下，否则本用例没有测到回滚与还原的差别")
	}

	// 回滚必须在这个自造的中间态上完成。
	if err := RollbackAblationTransaction(reloaded, false); err != nil {
		t.Fatalf("回滚失败: %v", err)
	}

	if got := readFile(t, filepath.Join(project, ".specrune/spec/backend/index.md")); got != secret {
		t.Fatalf("回滚后用户数据必须逐字节还原，实际 %q", got)
	}
	if got := readFile(t, filepath.Join(project, ".pi/agents/a.md")); got != "agent" {
		t.Fatalf("回滚后受管文件必须还原，实际 %q", got)
	}
	if _, err := os.Stat(reloaded.Paths.TransactionDir); !os.IsNotExist(err) {
		t.Fatal("回滚成功后事务必须被删除")
	}
	if _, err := os.Stat(reloaded.Paths.LockFile); err != nil {
		t.Fatalf("回滚后锁文件必须保留（内核锁不删文件）: %v", err)
	}
	lock, err := acquireAblationLock(reloaded.Paths)
	if err != nil {
		t.Fatalf("回滚后项目锁必须已释放，否则该项目再也回滚不了: %v", err)
	}
	lock.Release()
}

// TestRollbackRejectsForeignTransaction 钉住「事务必须属于这个项目」。
//
// 这条守的是失败关闭：状态文件里的项目根对不上当前项目时必须拒绝加载，
// 而不是拿着别人的备份去覆盖当前项目。
func TestRollbackRejectsForeignTransaction(t *testing.T) {
	project := t.TempDir()
	t.Setenv(AblationStateRootEnv, t.TempDir())

	// 项目 B 的事务目录塞进项目 A 的 state root 不现实（键由项目根哈希决定），
	// 这里直接验更根本的一层：项目根被篡改后加载必须失败关闭。
	paths, err := GetTransactionPaths(project, GetAblationStateRoot())
	if err != nil {
		t.Fatal(err)
	}
	state := AblationState{
		SchemaVersion:   AblationSchemaVersion,
		Status:          AblationApplied,
		ProjectRoot:     filepath.Join(project, "somewhere-else"),
		ProjectKey:      ProjectKey(filepath.Join(project, "somewhere-else")),
		SpecruneVersion: "0.1.0",
		Manifest:        map[string]string{},
		Entries: []AblationEntry{{
			RelativePath:    ".pi/agents/a.md",
			Pre:             PathFingerprint{Kind: PathFile, SHA256: "x", Size: 1, Mode: 0644},
			ExpectedAblated: PathFingerprint{Kind: PathAbsent},
			BackupPath:      "backup/.pi/agents/a.md",
		}},
	}
	if err := os.MkdirAll(paths.TransactionDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := writeAblationState(paths, state); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadAblationTransaction(project); err == nil {
		t.Fatal("状态文件里的项目根对不上时必须拒绝加载")
	}
}

// 硬切：只认新名的消融状态

// TestParseAblationStateRejectsLegacyRecord 钉住硬切的预期行为：只带非权威
// 版本键的存量消融记录解析后因缺 specruneVersion 被 validateAblationState
// 拒绝，且错误信息可读（说得出缺什么），而不是一个裸 JSON 错误或静默当空记录。
func TestParseAblationStateRejectsLegacyRecord(t *testing.T) {
	raw := fmt.Sprintf(`{
  "schemaVersion": 1,
  "status": "applied",
  "projectRoot": "/tmp/project",
  "projectKey": "key",
  %q: "0.1.0",
  "capabilities": [%q],
  "createdAt": "2026-01-01T00:00:00Z",
  "configuredPlatforms": [],
  "manifest": {},
  "entries": [{
    "relativePath": ".pi/agents/a.md",
    "pre": {"kind": "absent"},
    "expectedAblated": {"kind": "absent"}
  }]
}`, "legacyVersion", "legacy.full")

	state, err := ParseAblationState([]byte(raw))
	if err == nil {
		t.Fatal("只带旧版本键的存量消融记录应被拒绝（缺 specruneVersion，硬切预期行为）")
	}
	if !strings.Contains(err.Error(), "缺少必要字段") {
		t.Fatalf("错误信息应可读（指明缺少必要字段），得到 %q", err)
	}
	_ = state
}
