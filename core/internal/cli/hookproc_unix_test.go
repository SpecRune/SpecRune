//go:build !windows

package cli

import (
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"specrune/internal/config"
	"specrune/internal/disk"
)

// TestDetachHookProcessSetsSetpgid 钉住「Start 之前调用即生效」。
//
// 旧实现有一道 cmd.Process == nil 守卫（为「Start 之后调用」这个错误顺序
// 而设），使 Start 前的调用静默变成 no-op——隔离从未生效，超时对 -pgid
// 发信号等于自杀。守卫已移除，本用例锁住这个回归。
func TestDetachHookProcessSetsSetpgid(t *testing.T) {
	cmd := &exec.Cmd{}
	disk.DetachHookProcess(cmd)
	if cmd.SysProcAttr == nil || !cmd.SysProcAttr.Setpgid {
		t.Fatal("Start 前调用 detachHookProcess 必须设置 Setpgid")
	}
}

// TestKillHookTreeSparesOwnProcessGroup 钉住自组保护。
//
// 构造一个**未隔离**的子进程（与本进程同组）。killHookTree 若直接向
// -pgid 发 SIGKILL，杀的首先是测试进程自己——缺保护时本用例会随测试
// 进程一起消失（判别力内建）。正确行为是退回只杀直接子进程。
func TestKillHookTreeSparesOwnProcessGroup(t *testing.T) {
	sleepPath, err := exec.LookPath("sleep")
	if err != nil {
		t.Skipf("环境无 sleep，构造不出未隔离的持管子进程，跳过: %v", err)
	}
	cmd := exec.Command(sleepPath, "30")
	if err := cmd.Start(); err != nil {
		t.Skipf("无法起 sleep 子进程，跳过: %v", err)
	}

	// 前提探测：子进程必须真的与本进程同组（未隔离），否则测的不是这条路径。
	childPGID, err := syscall.Getpgid(cmd.Process.Pid)
	if err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		t.Skipf("读不到子进程 pgid（可能已退出），场景不成立: %v", err)
	}
	ownPGID, err := syscall.Getpgid(0)
	if err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		t.Fatalf("读不到本进程 pgid: %v", err)
	}
	if childPGID != ownPGID {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		t.Skipf("子进程 pgid %d 与本进程 %d 不同，未隔离场景不成立", childPGID, ownPGID)
	}

	disk.KillHookTree(cmd)

	// 测试进程必须活着走到这里：向自己的进程组发 SIGKILL 会让本进程
	// 直接消失，`go test` 报 signal: killed——正是这条用例要抓的回归。
	if err := cmd.Wait(); err == nil {
		t.Fatal("子进程必须被终止")
	}
}

// TestRunHookCommandIsolatesProcessGroup 从**行为侧**钉住「钩子真的被隔离」。
//
// 上面两条断言的都是 SysProcAttr 的字段值，锁不住「runHookCommand 走了
// 这条路径」：把 prepareHookCmd 换回 Start 之后再设 SysProcAttr，全部结构
// 测试照样全绿，而隔离从未生效——那正是本任务缺陷本身的形态。所以这里不看
// 字段，改看钩子实际落在哪个进程组：
//
//   - 隔离生效：钩子（sh）自成一组，后台子进程继承它的 pgid ≠ 本进程 pgid。
//   - 隔离失效：两者同组，断言变红。
//
// 手法让钩子起一个后台进程并打印其 pid：钩子退出后该进程仍在，pgid 仍可读。
// 后台进程重定向到 /dev/null，否则它会握着继承来的 stdout 管道，cmd.Wait
// 要等它退出才返回（那正是「孙进程握管道」的形态，不该混进这条用例）。
func TestRunHookCommandIsolatesProcessGroup(t *testing.T) {
	for _, bin := range []string{"sh", "sleep"} {
		if _, err := exec.LookPath(bin); err != nil {
			t.Skipf("环境无 %s，构造不出钩子子进程，跳过: %v", bin, err)
		}
	}
	stdout, _, timedOut, err := config.RunHookCommand("sleep 10 >/dev/null 2>&1 & echo $!", t.TempDir(), nil)
	if timedOut {
		t.Fatalf("钩子不该走到超时路径（后台进程已重定向 stdout）")
	}
	if err != nil {
		t.Fatalf("执行钩子失败: %v", err)
	}
	child, convErr := strconv.Atoi(strings.TrimSpace(stdout))
	if convErr != nil {
		t.Fatalf("钩子未打印后台进程 pid: %q", stdout)
	}
	defer func() { _ = syscall.Kill(child, syscall.SIGKILL) }()

	pgid, pgErr := syscall.Getpgid(child)
	if pgErr != nil {
		t.Fatalf("读不到钩子后台进程的 pgid（可能已退出）: %v", pgErr)
	}
	own, ownErr := syscall.Getpgid(0)
	if ownErr != nil {
		t.Fatalf("读不到本进程 pgid: %v", ownErr)
	}
	if pgid == own {
		t.Fatalf("钩子仍在 specrune 自己的进程组里（pgid=%d）：隔离未生效，超时 killHookTree 会自杀", pgid)
	}
}
