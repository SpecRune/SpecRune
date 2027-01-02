package specrune

import (
	"os"
	"os/exec"
	"runtime"
	"strings"
	"testing"
	"time"

	"specrune/internal/disk"
)

// orphanHolderCommand 返回两个 shell 片段，都制造「孙进程握着 stdout」：
//
//   - foreground：前台持管道命令，交给「ctx 到期只杀直接子进程」的场景；
//   - background：后台持管道 + 立刻 echo，交给「git 正常退出、孤儿握管道」的场景。
//
// 平台适配：Git for Windows 的 sh 没有 sleep，用系统 ping 持管道
// （实测在 git 的 sh 里位于 system32，ping -n N 约 N-1 秒）。
// 持管道时长（约 10s）必须显著大于测试的等待上限（约 7s），
// 否则「WaitDelay 被删掉」的回归会悄悄变成一次正常返回。
func orphanHolderCommand() (foreground, background string) {
	if runtime.GOOS == "windows" {
		return "!ping -n 11 127.0.0.1", "!ping -n 11 127.0.0.1 & echo hi"
	}
	return "!sleep 10", "!sleep 10 & echo hi"
}

// TestRunGitFullWaitDelayBoundsOrphanedPipe 钉住「孙进程握着 stdout 时有界返回」。
//
// git alias 由 sh 执行，可以起一个持管道的孙进程：EOF 不会到来，没有
// WaitDelay 时 cmd.Run() 会一直挂在读管道上——正是「超时之后继续挂起」
// 的缺陷形态。两条子用例各锁一半语义：
//
//   - git 正常退出、孤儿握管道 → Wait 以 ErrWaitDelay 收尾，必须归一成
//     超时形态（code=-1、保留已捕获输出、err=nil）；
//   - ctx 到期、只杀掉 git、孤儿握管道 → I/O 等待必须有界，返回既有
//     ExitError 形态（err=nil、code != 0）。
func TestRunGitFullWaitDelayBoundsOrphanedPipe(t *testing.T) {
	if testing.Short() {
		t.Skip("跳过 Git 孤儿管道回归：需要等待子进程超时与 WaitDelay 边界")
	}
	if _, err := exec.LookPath("git"); err != nil {
		t.Skipf("环境无 git，构造不出 alias 场景: %v", err)
	}
	// 不拿 t.TempDir() 当 CWD：持管道的孤儿孙进程会继承工作目录句柄，
	// Windows 上 t.TempDir 的清理会因「文件被另一个进程占用」失败
	// （实测）。这里只需要一个存在的工作目录，运行不写盘。
	dir := os.TempDir()
	foreground, background := orphanHolderCommand()

	t.Run("git 正常退出后孤儿仍握管道", func(t *testing.T) {
		// 超时设得远大于 git 启动，保证 alias 跑完、git 以 0 退出：
		// 这样唯一能解释「有界返回」的机制就是 WaitDelay。
		timeout := 30 * time.Second
		start := time.Now()
		code, out, _, err := disk.RunGitFull([]string{"-c", "alias.leak=" + background, "leak"}, dir, timeout)
		elapsed := time.Since(start)
		if limit := disk.GitWaitDelay + 5*time.Second; elapsed > limit {
			t.Fatalf("RunGitFull 必须在有界时间内返回（上限 %s），实际 %s——孤儿握着管道时挂住了",
				limit, elapsed)
		}
		if err != nil {
			t.Fatalf("ErrWaitDelay 必须按超时语义归一（err=nil），实际 %v", err)
		}
		if code != -1 {
			t.Fatalf("ErrWaitDelay 归一后 code 必须为 -1，实际 %d", code)
		}
		if !strings.Contains(out, "hi") {
			t.Fatalf("已捕获输出必须保留，实际 stdout=%q", out)
		}
	})

	t.Run("ctx 到期后孤儿仍握管道", func(t *testing.T) {
		timeout := 1 * time.Second
		start := time.Now()
		code, _, _, err := disk.RunGitFull([]string{"-c", "alias.hold=" + foreground, "hold"}, dir, timeout)
		elapsed := time.Since(start)
		if limit := timeout + disk.GitWaitDelay + 5*time.Second; elapsed > limit {
			t.Fatalf("RunGitFull 必须在 timeout+WaitDelay+余量（%s）内返回，实际 %s——超时后挂在孤儿管道上",
				limit, elapsed)
		}
		if err != nil {
			t.Fatalf("ctx 杀进程路径必须维持既有 ExitError 形态（err=nil），实际 %v", err)
		}
		if code == 0 {
			t.Fatalf("被超时终止的命令必须按失败返回（code != 0），实际 %d", code)
		}
	})
}
