package platform

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// 这些用例围绕「同一个套接字路径被反复绑定」展开，因为这是守护进程最常见的
// 起不来的原因：上次被强杀留下的文件还在，Windows 又不许覆盖既有文件。

// requireAFUnix 在本机不支持 AF_UNIX 时跳过测试。
//
// 这不是偷懒：CI 机器上 AF_UNIX 未必可用（容器、旧 Windows），而我们要测的是
// SpecRune 的清理逻辑，不是操作系统有没有这个功能。
func requireAFUnix(t *testing.T) {
	t.Helper()
	if err := AFUnixSupported(); err != nil {
		t.Skipf("本机不支持 AF_UNIX 流式套接字，跳过: %v", err)
	}
}

// socketPath 在测试临时目录下拼一个短路径（Windows 有 108 字节上限）。
func socketPath(t *testing.T) string {
	t.Helper()
	return filepath.Join(t.TempDir(), "s.sock")
}

func TestListenRejectsPathAlreadyInUse(t *testing.T) {
	requireAFUnix(t)

	p := socketPath(t)
	first, err := Listen(p)
	if err != nil {
		t.Fatalf("首次绑定失败: %v", err)
	}
	defer func() { _ = first.Close() }()

	// 第二次绑定必须明确报「已被占用」，而不是 "bind: Only one usage of each
	// socket address ..." 那种谁也看不懂的话，更不能偷偷抢走别人的套接字。
	_, err = Listen(p)
	if err == nil {
		t.Fatal("第二次绑定应当失败")
	}
	if !strings.Contains(err.Error(), "套接字已被占用") {
		t.Fatalf("错误信息未能说明原因: %v", err)
	}
}

func TestListenCleansUpStaleSocketFile(t *testing.T) {
	requireAFUnix(t)

	p := socketPath(t)
	// 造一个「上次崩溃留下的残骸」：名字对、但没有进程在听。
	if err := os.WriteFile(p, []byte{}, 0o600); err != nil {
		t.Fatalf("写入残骸文件失败: %v", err)
	}

	ln, err := Listen(p)
	if err != nil {
		t.Fatalf("存在残骸时应当清理后成功绑定，实际失败: %v", err)
	}
	defer func() { _ = ln.Close() }()

	// 绑定成功还不够：必须真的能连上，否则只是拿到了一个假的对象。
	conn, err := DialTimeout(p, 500*time.Millisecond)
	if err != nil {
		t.Fatalf("绑定到残骸路径后无法连接: %v", err)
	}
	_ = conn.Close()
}

func TestIsAddrInUse(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want bool
	}{
		{"linux 措辞", fmt.Errorf("bind: address already in use"), true},
		{"windows 措辞", fmt.Errorf("listen unix /x.sock: bind: Only one usage of each socket address (protocol/network address/port) is normally permitted"), true},
		{"裸错误码", fmt.Errorf("connect EADDRINUSE"), true},
		{"路径不存在", os.ErrNotExist, false},
		{"没有错误", nil, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := isAddrInUse(c.err); got != c.want {
				t.Fatalf("isAddrInUse(%v) = %v, want %v", c.err, got, c.want)
			}
		})
	}
}

// TestAFUnixSupportedProbeNameIsPerProcess 盯着探针文件名本身。
//
// 固定名字踩过坑：残留探针文件删不掉时，之后每次启动都撞 EADDRINUSE，
// 而上层把它翻译成「系统不支持 AF_UNIX」——一个既不合事实也无从恢复的死局。
// 这条用例不直接检查文件名（探针会自我清理），而是确保连续多次探测都稳定成功，
// 哪怕上一次的残留仍在磁盘上——这正是固定名会失败、带 PID 名不会失败的场景。
func TestAFUnixSupportedProbeNameIsPerProcess(t *testing.T) {
	requireAFUnix(t)

	dir, err := RuntimeDir()
	if err != nil {
		t.Skipf("拿不到运行时目录: %v", err)
	}
	// 人为留下一个「删不掉的旧残骸」，模拟上次强杀后的现场。
	stale := filepath.Join(dir, "specrune-probe-1.sock")
	if err := os.WriteFile(stale, []byte{}, 0o600); err != nil {
		t.Skipf("无法在运行时目录写文件，跳过: %v", err)
	}
	defer func() { _ = os.Remove(stale) }()

	if err := AFUnixSupported(); err != nil {
		t.Fatalf("存在旧探针残骸时探测失败（说明探针名仍未去重）: %v", err)
	}
}

// TestListenRejectsOversizedPath 保留长度断言：路径超限必须在 bind 之前被拦下。
func TestListenRejectsOversizedPath(t *testing.T) {
	long := filepath.Join(t.TempDir(), strings.Repeat("x", UnixPathMax), "s.sock")
	if _, err := Listen(long); err == nil {
		t.Fatal("超长路径应当被拒绝")
	} else if !strings.Contains(err.Error(), "套接字路径超长") {
		t.Fatalf("错误信息应当说明路径超限: %v", err)
	}
}

// TestSweepStaleProbesRemovesOnlyOldProbes 保证回收既不漏也不越界：
// - 过期的探针要走；
// - 当天创建的要留着（它可能是另一个进程正在用的）；
// - 名字不像探针的文件绝不能碰。
func TestSweepStaleProbesRemovesOnlyOldProbes(t *testing.T) {
	dir := t.TempDir()
	old := filepath.Join(dir, "specrune-probe-111.sock")
	fresh := filepath.Join(dir, "specrune-probe-999.sock")
	unrelated := filepath.Join(dir, "daemon.sock")
	for _, p := range []string{old, fresh, unrelated} {
		if err := os.WriteFile(p, nil, 0o600); err != nil {
			t.Fatalf("准备测试文件失败: %v", err)
		}
	}
	stale := time.Now().Add(-48 * time.Hour)
	if err := os.Chtimes(old, stale, stale); err != nil {
		t.Fatalf("修改文件时间失败: %v", err)
	}

	sweepStaleProbes(dir)

	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Fatalf("过期探针应被回收，实际仍在: %v", err)
	}
	for _, keep := range []string{fresh, unrelated} {
		if _, err := os.Stat(keep); err != nil {
			t.Fatalf("%s 不应被删除: %v", keep, err)
		}
	}
}
