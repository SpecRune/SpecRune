package specrune

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

// 本文件补 ablationstore.go 的直接测试。
//
// 消融是本工具唯一会**批量移动/删除用户文件**的操作，而它的项目锁、指纹形态
// 区分与回滚协议此前只有经由 lifecycle 的间接覆盖。断言钉行为，不钉存在性
// （quality-guidelines.md）：把被测的那处改坏，用例必须红在断言上。
//
// 平台纪律：造完前提先探测它真的成立，平台表达不了就跳过并写明原因，
// 不用一条永远绿的断言假装覆盖。

// =============================================================================
// 指纹：四种形态必须能区分
// =============================================================================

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
// 『空』混在一起」——空文件与不存在必须得到不同结论。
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

// TestExpectedFileFingerprintMatchesFileOnDisk 锁死 lifecycle_test 依赖的契约。
//
// lifecycle_test.go 的 buildEntriesForTest 用 ExpectedFileFingerprint 推出
// 「消融后应当呈现的指纹」。若两者对不上，那个期望值就是假的——而一份假的
// 期望值会让还原的冲突预检在正确状态下误报、或在错误状态下漏报。
// 这个契约此前没有任何测试直接锁住。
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
// modeBits 在 Windows 上恒为 0（无 POSIX 权限位），所以权限位的可观测性
// 只能断言 POSIX；这是平台事实，不是覆盖缺口。
func TestFingerprintModeParticipatesInEquality(t *testing.T) {
	if IsWindows() {
		t.Skip("Windows 无 POSIX 权限位，modeBits 恒为 0")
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

// =============================================================================
// 跨平台进程存活判定
// =============================================================================

// spawnExitedProcess 起一个立刻退出的子进程并返回它的 pid。
//
// 用真进程而不是编一个「看起来没人用的 pid」：pid 会被复用，随便编一个大数
// 有可能撞上一个活着的进程，那条断言就成了永远绿的假覆盖。
func spawnExitedProcess(t *testing.T) int {
	t.Helper()
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.Command("cmd", "/c", "exit")
	} else {
		cmd = exec.Command("sh", "-c", "exit")
	}
	if err := cmd.Start(); err != nil {
		t.Skipf("无法起一个短命子进程，跳过: %v", err)
	}
	pid := cmd.Process.Pid
	if err := cmd.Wait(); err != nil {
		t.Fatalf("等待子进程失败: %v", err)
	}
	return pid
}

func TestPidAliveRejectsNonPositive(t *testing.T) {
	// 非正 pid 不对应任何进程——直接判死，否则锁文件被写坏时会误判成
	// 「有活人在操作」，项目被永久锁住。
	if pidAlive(0) {
		t.Fatal("pid 0 必须判为已死")
	}
	if pidAlive(-1) {
		t.Fatal("负 pid 必须判为已死")
	}
}

func TestPidAliveDetectsExitedProcess(t *testing.T) {
	pid := spawnExitedProcess(t)
	if pidAlive(pid) {
		t.Fatalf("已退出的进程 %d 必须判为已死", pid)
	}
}

// TestPidAliveDetectsLiveProcess 断言「活着的进程判为活」，全平台一致。
//
// 这条用例此前在 Windows 上是 skip 的，因为当时的探测用的是
// proc.Signal(syscall.Signal(0))，而 Windows 的 os.Process.Signal 只实现
// Kill，对 Signal(0) 一律返回 EWINDOWS——连对自己都判成 false。现在
// Windows 走 OpenProcess + WaitForSingleObject，跳解禁掉：这条正是「Windows
// 上的互斥真的成立」的锚点，跳过它就等于该平台无覆盖。
func TestPidAliveDetectsLiveProcess(t *testing.T) {
	if !pidAlive(os.Getpid()) {
		t.Fatalf("当前进程（pid %d）必然活着，pidAlive 必须为真", os.Getpid())
	}
}

// exitStillActiveCodeEnv 是「让本测试二进制的副本以 259 退出」的环境开关，
// 见 TestPidAliveTreatsStillActiveExitCodeAsDead。
const exitStillActiveCodeEnv = "SPECRUNE_TEST_EXIT_STILL_ACTIVE_CODE"

// win32StillActiveCode 是 Win32 的 STILL_ACTIVE。它同时是一个**合法**的进程
// 退出码——这正是 Windows 侧存活探测不能拿「GetExitCodeProcess == 259」当
// 判据的原因，见 processalive_windows.go。
const win32StillActiveCode = 259

// TestHelperProcessExitStillActiveCode 不是用例，是被下面那条拉起来的辅助
// 进程：被拉起时以 259 退出，没人拉起时立刻跳过，不污染正常跑批。
func TestHelperProcessExitStillActiveCode(t *testing.T) {
	if os.Getenv(exitStillActiveCodeEnv) != "1" {
		t.Skip("只在被 TestPidAliveTreatsStillActiveExitCodeAsDead 拉起时运行")
	}
	os.Exit(win32StillActiveCode)
}

// TestPidAliveTreatsStillActiveExitCodeAsDead 钉住「退出码撞上 STILL_ACTIVE
// 的进程必须判为已死」。
//
// 没有这条，「Windows 侧用退出码判存活」这个写法可以被任何人以「更简单」为名
// 换回去而全绿：上面的 spawnExitedProcess 退出的码是 0，撞不上 259。这条把它
// 唯一的漏洞补上——它同时是那个写法的**失败方向**的证据：判成「还活着」时
// acquireAblationLock 直接返错、到不了年龄闸门，这把锁会被永久活锁。
//
// 造的是真进程（重起本测试二进制），不是手编一个 pid：只有真跑起来才能保证
// 退出码逐字是 259。
func TestPidAliveTreatsStillActiveExitCodeAsDead(t *testing.T) {
	cmd := exec.Command(os.Args[0], "-test.run=^TestHelperProcessExitStillActiveCode$")
	cmd.Env = append(os.Environ(), exitStillActiveCodeEnv+"=1")
	if err := cmd.Start(); err != nil {
		t.Skipf("无法重起本测试二进制，跳过: %v", err)
	}
	pid := cmd.Process.Pid
	// 等它真的退掉（Run 覆盖 Start+Wait），否则探到的是半路状态。
	_ = cmd.Wait()
	if runtime.GOOS == "windows" && cmd.ProcessState.ExitCode() != win32StillActiveCode {
		t.Fatalf("辅助进程应以退出码 %d 退出，实际 %d——下面这条断言的前提不成立",
			win32StillActiveCode, cmd.ProcessState.ExitCode())
	}
	if pidAlive(pid) {
		t.Fatalf("以退出码 %d 退出的进程 %d 必须判为已死", win32StillActiveCode, pid)
	}
}

// =============================================================================
// 项目锁
// =============================================================================

// ablationTestPaths 造一组指向项目外的临时事务路径。
func ablationTestPaths(t *testing.T, projectRoot string) TransactionPaths {
	t.Helper()
	paths, err := GetTransactionPaths(projectRoot, t.TempDir())
	if err != nil {
		t.Fatalf("算事务路径失败: %v", err)
	}
	return paths
}

// writeLockFile 按当前格式写锁文件（pid + 令牌），令牌为空时保留空行。
func writeLockFile(t *testing.T, path string, pid int, token string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(fmt.Sprintf("%d\n%s\n", pid, token)), 0o600); err != nil {
		t.Fatal(err)
	}
}

// lockHolderPid 读出锁文件里记录的持锁 pid。
//
// 锁文件格式是「pid\n令牌\n」，「锁没被删掉」类断言不该逐字节比对整份
// 内容（令牌随平台/进程而变），只关心第一行的 pid 还是不是原来那个。
func lockHolderPid(t *testing.T, lockFile string) int {
	t.Helper()
	pid, _ := parseLockHolder(readFile(t, lockFile))
	return pid
}

// TestAblationLockRejectsMalformedHolder 钉住「锁文件内容读不出 pid」的处理。
//
// 锁内容坏掉时我们无法证明持锁者是谁，同样不许删——回收权只给「确认已死」，
// 不给「说不清」。年龄兜底在这里生效：内容损坏的锁也要等够老才被回收。
func TestAblationLockRejectsMalformedHolder(t *testing.T) {
	paths := ablationTestPaths(t, t.TempDir())
	if err := os.WriteFile(paths.LockFile, []byte("not-a-pid"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := acquireAblationLock(paths); err == nil {
		t.Fatal("刚创建、内容又损坏的锁必须被拒绝回收")
	}
	if got := readFile(t, paths.LockFile); got != "not-a-pid" {
		t.Fatalf("拒绝回收时锁必须原样保留，实际锁里是 %q", got)
	}
}

// TestAblationLockRefusesLiveHolder 断言互斥，全平台一致。
//
// 锁被自己持有（pid 就是活着的当前进程）：第二个操作必须被挡住，而且
// **不得删掉锁**——删掉就等于放并发进来，而这正是 Windows 上曾经发生的事。
// 理由同 TestPidAliveDetectsLiveProcess：存活探测修好之前这条在 Windows 上
// 根本无法成立，故当时是 skip 的。
func TestAblationLockRefusesLiveHolder(t *testing.T) {
	paths := ablationTestPaths(t, t.TempDir())
	if err := acquireAblationLock(paths); err != nil {
		t.Fatalf("首次加锁失败: %v", err)
	}
	defer releaseAblationLock(paths)

	// 锁被自己持有（pid 就是活着的当前进程）：第二个操作必须被挡住。
	if err := acquireAblationLock(paths); err == nil {
		t.Fatal("锁被活着的进程持有时，第二个操作必须被拒绝")
	}
	// 被拒的同时锁必须原样还在：acquireAblationLock 的 stale 回收分支会
	// 删掉锁再重建，只断言「返错」分不出「拒绝了」与「删锁后成功」。
	if got := lockHolderPid(t, paths.LockFile); got != os.Getpid() {
		t.Fatalf("拒绝并发时不得删掉在用锁，实际锁里的 pid 是 %d", got)
	}
}

// TestAblationLockRefusesHolderWithMatchingToken 钉住「pid 存活 + 令牌一致 → 拒绝」。
//
// 显式构造锁文件（而不是靠 acquire 自己写）是为了把「pid 对、令牌也对」
// 这一输入钉死：令牌判定若被实现成恒 false，锁会被当残留删掉，两个消融
// 并发进入——正是这把锁要防的最贵失败。
func TestAblationLockRefusesHolderWithMatchingToken(t *testing.T) {
	paths := ablationTestPaths(t, t.TempDir())
	writeLockFile(t, paths.LockFile, os.Getpid(), processStartToken(os.Getpid()))

	err := acquireAblationLock(paths)
	if err == nil {
		t.Fatal("持锁进程活着且令牌一致时必须拒绝")
	}
	if !strings.Contains(err.Error(), "在进行中") {
		t.Fatalf("拒绝文案应指出已有操作在进行中，实际: %v", err)
	}
	if got := lockHolderPid(t, paths.LockFile); got != os.Getpid() {
		t.Fatalf("拒绝并发时不得删掉在用锁，实际锁里的 pid 是 %d", got)
	}
}

// TestAblationLockRefusesLegacyHolderWithoutToken 钉住旧格式锁文件的兼容。
//
// 锁文件加上令牌行之后，旧版本写下的锁只有一个 pid。解析若不容忍它，一次升级
// 就会把所有**在用**的锁读成「读不出 pid」：锁虽然仍被年龄闸门挡住，但报给
// 用户的是「崩溃残留」而不是「有人在跑」，归因全错，还要白等一小时的闸门。
//
// 这里显式写出旧格式（单行 pid、无换行无令牌）且 pid 指向活进程，钉住它仍走
// 「已有另一个消融操作在进行中」这条拒绝路径。
func TestAblationLockRefusesLegacyHolderWithoutToken(t *testing.T) {
	paths := ablationTestPaths(t, t.TempDir())
	if err := os.WriteFile(paths.LockFile, []byte(strconv.Itoa(os.Getpid())), 0o600); err != nil {
		t.Fatal(err)
	}

	err := acquireAblationLock(paths)
	if err == nil {
		t.Fatal("旧格式的在用锁（只有 pid、无令牌行）必须被挡住")
	}
	if !strings.Contains(err.Error(), "在进行中") {
		t.Fatalf("旧格式在用锁必须按「有人在跑」措辞拒绝，实际: %v", err)
	}
	if got := lockHolderPid(t, paths.LockFile); got != os.Getpid() {
		t.Fatalf("拒绝并发时不得删掉在用锁，实际锁里的 pid 是 %d", got)
	}
}

// TestAblationLockRejectsReusedPIDWithWrongToken 钉住「pid 被回收」的判死方向。
//
// 锁里的 pid 现在指向一个无关的活进程（用当前进程模拟）：令牌不符时必须
// 走「持锁者已不在」这条分支，而不是误报「已有操作在进行中」——后者正是
// pid 复用造成的永久活锁的形态。锁不够老时仍然挡住（年龄只挡、不触发）。
//
// 平台不支持令牌（processStartToken 恒空）时场景不可表达：任何令牌都按
// 「不可得」处理，维持旧语义「挡住」，这里断言这一支而不是静默跳过。
func TestAblationLockRejectsReusedPIDWithWrongToken(t *testing.T) {
	paths := ablationTestPaths(t, t.TempDir())
	const deadToken = "token-of-a-process-that-is-gone"
	writeLockFile(t, paths.LockFile, os.Getpid(), deadToken)

	err := acquireAblationLock(paths)
	if err == nil {
		t.Fatal("令牌不符但锁不够老时必须拒绝回收")
	}
	if processStartToken(os.Getpid()) == "" {
		if !strings.Contains(err.Error(), "在进行中") {
			t.Fatalf("无令牌平台必须维持旧语义「挡住」，实际: %v", err)
		}
		return
	}
	if strings.Contains(err.Error(), "在进行中") {
		t.Fatalf("令牌不符必须走「持锁者已不在」方向，不能误报成进行中: %v", err)
	}
	if !strings.Contains(err.Error(), "不足") && !strings.Contains(err.Error(), "阈值") {
		t.Fatalf("令牌不符 + 锁不够老应报年龄不足，实际: %v", err)
	}
	if got := readFile(t, paths.LockFile); got != fmt.Sprintf("%d\n%s\n", os.Getpid(), deadToken) {
		t.Fatalf("拒绝回收时锁必须原样保留，实际锁里是 %q", got)
	}
}

// TestAblationLockReclaimsOldLockWithReusedPID 钉住 pid 复用造成的永久活锁被解开。
//
// 与上一条同一构造，只把 mtime 拨老：pid 存活 + 令牌不符 + 够老 → 回收。
// 这是 D5 要消灭的那个「最坏失败方向」的直接用例——缺令牌判定时，锁会被
// 永久判成在用，用户每次重试都只看到「已有另一个操作在进行中」。
func TestAblationLockReclaimsOldLockWithReusedPID(t *testing.T) {
	paths := ablationTestPaths(t, t.TempDir())
	writeLockFile(t, paths.LockFile, os.Getpid(), "token-of-a-process-that-is-gone")
	old := time.Now().Add(-2 * ablationLockStaleAge)
	if err := os.Chtimes(paths.LockFile, old, old); err != nil {
		t.Fatal(err)
	}

	err := acquireAblationLock(paths)
	if processStartToken(os.Getpid()) == "" {
		// 无令牌平台：令牌不可得 → 「不确定」挡住，年龄不构成回收理由。
		if err == nil {
			t.Fatal("无令牌平台必须维持旧语义：存活 pid 挡住回收")
		}
		return
	}
	if err != nil {
		t.Fatalf("pid 复用 + 锁够老必须回收，否则锁被永久活锁: %v", err)
	}
	defer releaseAblationLock(paths)

	pid, token := parseLockHolder(readFile(t, paths.LockFile))
	if pid != os.Getpid() || token != processStartToken(os.Getpid()) {
		t.Fatalf("回收后锁必须记当前进程的 pid+令牌，实际 pid=%d token=%q", pid, token)
	}
}

// TestAblationLockKeepsOldLockWhileHolderAlive 钉住「年龄只挡回收、不触发回收」。
//
// 这是 R2 设计的核心不变量，也是让互斥断言真正压在存活探测上的那条用例：
// 把锁文件 mtime 拨到阈值之外，再让持锁 pid 指向一个**活着**的进程。
//
//   - 探测正常：探测先说「活着」→ 拒绝，与年龄无关。
//   - 探测失效（Windows 上曾经恒返回 false）：探测说「死了」，此时若年龄
//     闸门被写成 OR 条件就会删锁重建——消融于是并发进入，本条用例变红。
//
// 年长本身永远不构成回收理由，所以一条运行了很久的长消融不可能被误判成 stale。
func TestAblationLockKeepsOldLockWhileHolderAlive(t *testing.T) {
	paths := ablationTestPaths(t, t.TempDir())
	if err := acquireAblationLock(paths); err != nil {
		t.Fatalf("首次加锁失败: %v", err)
	}
	defer releaseAblationLock(paths)

	// 拨到阈值之外：此刻若实现只看年龄，这把锁就会被当成残留删掉。
	old := time.Now().Add(-10 * ablationLockStaleAge)
	if err := os.Chtimes(paths.LockFile, old, old); err != nil {
		t.Fatal(err)
	}
	if err := acquireAblationLock(paths); err == nil {
		t.Fatal("锁再老也不能回收——持锁进程活着，年龄本身不构成回收理由")
	}
	if got := lockHolderPid(t, paths.LockFile); got != os.Getpid() {
		t.Fatalf("拒绝并发时不得删掉在用锁，实际锁里的 pid 是 %d", got)
	}
}

// TestAblationLockKeepsYoungUnverifiedHolder 钉住 R2 的年龄兜底。
//
// 场景：存活探测说「持锁者已死」，但锁文件刚创建。回收它就等于把「探测失效」
// 直接变成并发进入——而消融是本工具唯一会批量移动/删除用户文件的操作。
// 所以年龄不够老的锁一律不回收，代价是刚崩的进程要等阈值过去才能消融。
func TestAblationLockKeepsYoungUnverifiedHolder(t *testing.T) {
	paths := ablationTestPaths(t, t.TempDir())

	// 持锁 pid 指向一个已退出的进程（存活探测会说它死了），锁文件保持「刚创建」。
	stalePID := spawnExitedProcess(t)
	if err := os.WriteFile(paths.LockFile, []byte(strconv.Itoa(stalePID)), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := acquireAblationLock(paths); err == nil {
		t.Fatal("锁文件不够老时必须拒绝回收，否则探测一失效就放并发进来")
	}
	if got := readFile(t, paths.LockFile); got != strconv.Itoa(stalePID) {
		t.Fatalf("拒绝回收时锁必须原样保留，实际锁里是 %q", got)
	}
}

// TestAblationLockReclaimsOldUnverifiedHolder 钉住 R2 兜底不反过来变成活锁。
//
// 与上一条同一构造，只把锁文件的修改时间往回拨：够老就必须回收，否则一次崩溃
// 会把这个项目永久锁死，用户看到的提示却是「已有另一个操作在进行中」。
// 时间的来源是锁文件自身的 mtime（用 os.Chtimes 设），不引入可注入的时钟——
// 被测代码读的就是 mtime，测试改它等于直接控制那道闸门的输入。
func TestAblationLockReclaimsOldUnverifiedHolder(t *testing.T) {
	paths := ablationTestPaths(t, t.TempDir())

	stalePID := spawnExitedProcess(t)
	if err := os.WriteFile(paths.LockFile, []byte(strconv.Itoa(stalePID)), 0o600); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-2 * ablationLockStaleAge)
	if err := os.Chtimes(paths.LockFile, old, old); err != nil {
		t.Fatal(err)
	}
	if err := acquireAblationLock(paths); err != nil {
		t.Fatalf("够老的残留锁必须被回收，实际: %v", err)
	}
	defer releaseAblationLock(paths)

	if got := lockHolderPid(t, paths.LockFile); got != os.Getpid() {
		t.Fatalf("回收后锁里必须是当前 pid，实际 %d", got)
	}
}

// TestAblationLockReclaimsStaleHolder 走完整路径：崩溃的持锁者留下自己的锁。
//
// 崩溃可能发生在任何时刻，包括刚加锁就崩，所以这里也把 mtime 拨老——
// 否则它测的其实是 R2 的年龄闸门（见 TestAblationLockKeepsYoungUnverifiedHolder），
// 而不是「回收崩溃残留」这件事本身。
func TestAblationLockReclaimsStaleHolder(t *testing.T) {
	paths := ablationTestPaths(t, t.TempDir())

	// 一个已退出的进程留下的锁：必须被回收，否则一次崩溃就让这个项目
	// 永久无法再消融，而用户看到的提示是「已有另一个操作在进行中」。
	stalePID := spawnExitedProcess(t)
	if err := os.WriteFile(paths.LockFile, []byte(strconv.Itoa(stalePID)), 0o600); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-2 * ablationLockStaleAge)
	if err := os.Chtimes(paths.LockFile, old, old); err != nil {
		t.Fatal(err)
	}
	if err := acquireAblationLock(paths); err != nil {
		t.Fatalf("stale 锁必须被回收，实际: %v", err)
	}
	defer releaseAblationLock(paths)

	got := readFile(t, paths.LockFile)
	if pid, _ := parseLockHolder(got); pid != os.Getpid() {
		t.Fatalf("回收后锁里必须是当前 pid，实际 %q", got)
	}
}

func TestReleaseLockKeepsForeignLock(t *testing.T) {
	paths := ablationTestPaths(t, t.TempDir())
	other := strconv.Itoa(os.Getpid() + 1)
	if err := os.WriteFile(paths.LockFile, []byte(other), 0o600); err != nil {
		t.Fatal(err)
	}
	releaseAblationLock(paths)
	if _, err := os.Stat(paths.LockFile); err != nil {
		t.Fatalf("释放时不得删掉别人的锁（实际删了，err=%v）", err)
	}
}

func TestWithAblationProjectLockReleasesOnError(t *testing.T) {
	paths := ablationTestPaths(t, t.TempDir())

	// 失败路径也必须释放锁：漏掉的话一次失败的 ablate 就把这个项目锁死。
	_, err := WithAblationProjectLock(paths, func() (struct{}, error) {
		return struct{}{}, os.ErrPermission
	})
	if err == nil {
		t.Fatal("操作失败必须把错误原样返回")
	}
	if _, statErr := os.Stat(paths.LockFile); !os.IsNotExist(statErr) {
		t.Fatalf("操作失败后锁必须被释放，实际 stat err=%v", statErr)
	}

	// 成功路径同样释放。
	got, err := WithAblationProjectLock(paths, func() (string, error) {
		return "value", nil
	})
	if err != nil || got != "value" {
		t.Fatalf("泛型包装必须把结果与错误都带出来: %q / %v", got, err)
	}
	if _, statErr := os.Stat(paths.LockFile); !os.IsNotExist(statErr) {
		t.Fatalf("操作成功后锁必须被释放，实际 stat err=%v", statErr)
	}
}

// =============================================================================
// 回滚
// =============================================================================

// TestRollbackRestoresMidAblationState 覆盖 R4 的回滚后状态。
//
// 这条用例针对的是 :974-978 那条注释描述的场景：回滚过程中父目录可能暂时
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
		Manifest: TemplateHashes{
			".specrune/spec/backend/index.md": ComputeHash(secret),
			".pi/agents/a.md":                 ComputeHash("agent"),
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
	if _, err := os.Stat(reloaded.Paths.LockFile); !os.IsNotExist(err) {
		t.Fatal("回滚后项目锁必须被释放，否则该项目再也回滚不了")
	}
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

// =============================================================================
// 硬切：只认新名的消融状态
// =============================================================================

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
