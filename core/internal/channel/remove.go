package channel

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// =============================================================================
// pid 文件
// =============================================================================

// PidAlive 判断一个 pid 是否仍对应一个活着的进程。
//
// 语义等于 Node 的 `process.kill(pid, 0)`：只看「能不能给它发信号」，不做
// 任何投递。它被用于三处判断——僵尸锁回收、`prune` 跳过活着的 channel、
// 以及 `list` 的 workers 存活计数。
func PidAlive(pid int) bool { return pidAlive(pid) }

// TerminateProcess 发一个优雅终止信号（SIGTERM，Windows 上等价物）。
func TerminateProcess(pid int) { terminateProcess(pid) }

// KillProcess 发一个强制终止信号（SIGKILL，Windows 上等价物）。
func KillProcess(pid int) { killProcess(pid) }

// ReadPidFile 读出 pid 文件里的 pid。
//
// 「文件不存在」「内容不是数字」「是 0 或负数」三种情况一律折叠成
// ok=false：它们对调用方是同一件事——这里没有可用的 pid。用 error 区分
// 只会把三种「没有」摊成三处判断。
func ReadPidFile(path string) (int, bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0, false
	}
	pid, err := strconv.Atoi(trimJS(string(data)))
	if err != nil || pid <= 0 {
		return 0, false
	}
	return pid, true
}

// WorkerPid 读出某个 worker 的附属 pid 文件。
//
// suffix 通常是 "pid"（supervisor 自己）或 "worker-pid"（被 supervisor 托管
// 的那个内层进程）。两者分开是因为杀 supervisor 不一定能带走内层进程——
// 强杀路径要单独处理它，否则会留下孤儿。
func WorkerPid(name, worker, suffix, project string) (int, bool) {
	path, err := WorkerFile(name, worker, suffix, project)
	if err != nil {
		return 0, false
	}
	return ReadPidFile(path)
}

// =============================================================================
// kill
// =============================================================================

// 与上游一致的进程终止节奏。宽限期给得比 supervisor 自己的（约 6s）长一点，
// 让它有机会走完 onShutdown 并把 `killed` 事件写进日志。
const (
	killPollInterval = 100 * time.Millisecond
	killGrace        = 8 * time.Second
)

// KillOptions 是 KillWorker 的参数。
type KillOptions struct {
	Address
	// Worker 是要停掉的 worker 名。
	Worker string
	// Force 为真时跳过优雅关停，直接 SIGKILL。
	Force bool
}

// KillWorker 停掉 channel 里的一个 worker。
//
// 整段操作在 worker 级锁（`<worker>.spawnlock`）里执行，这样 kill 与 spawn
// 不会互相踩：spawn 不会在我们拆 pid 文件的过程中把它认领成自己的，我们
// 也不会去杀一个 pid 文件正在被创建的 worker。
func KillWorker(opts KillOptions) error {
	ref, err := opts.Address.Resolve()
	if err != nil {
		return err
	}
	lockFile, err := ref.WorkerLockPath(opts.Worker)
	if err != nil {
		return err
	}
	// 锁等待上限要比自己的宽限期长：前一个持有者可能正在做同一件慢事。
	return WithLock(lockFile, LockOptions{MaxWait: killGrace + 2*time.Second}, func() error {
		return killWorkerLocked(ref, opts)
	})
}

func killWorkerLocked(ref Ref, opts KillOptions) error {
	pidPath, err := ref.WorkerFilePath(opts.Worker, "pid")
	if err != nil {
		return err
	}
	if !fileExists(pidPath) {
		return fmt.Errorf("Worker '%s' not running in channel '%s'", opts.Worker, ref.Name)
	}
	supervisorPid, ok := ReadPidFile(pidPath)
	if !ok || !pidAlive(supervisorPid) {
		// supervisor 已经不在了，但日志里仍是「运行中」。写一条 error 留下
		// 痕迹，然后清掉附属文件——不清的话下一次 spawn 会以为它还占着名字。
		if _, err := AppendEvent(ref, Partial{
			"kind":    string(KindError),
			"by":      "cli:kill",
			"message": fmt.Sprintf("supervisor lost (pid %d)", supervisorPid),
			"worker":  opts.Worker,
		}); err != nil {
			return err
		}
		cleanupWorkerFiles(ref, opts.Worker)
		return nil
	}

	if opts.Force {
		// 强杀 supervisor 会跳过它的 onShutdown，所以那句 `killed` 永远写不
		// 进去。由 CLI 代写，让事后读日志的人看得见「是谁杀的、怎么杀的」。
		if workerPid, ok := WorkerPid(ref.Name, opts.Worker, "worker-pid", ref.Project); ok && pidAlive(workerPid) {
			killProcess(workerPid)
		}
		killProcess(supervisorPid)
		if _, err := AppendEvent(ref, Partial{
			"kind":   string(KindKilled),
			"by":     "cli:kill",
			"worker": opts.Worker,
			"reason": "explicit-kill",
			"signal": "SIGKILL",
		}); err != nil {
			return err
		}
	} else {
		terminateProcess(supervisorPid)
	}

	deadline := time.Now().Add(killGrace)
	for pidAlive(supervisorPid) && time.Now().Before(deadline) {
		time.Sleep(killPollInterval)
	}

	if pidAlive(supervisorPid) {
		// 宽限期用完还没走：onShutdown 要么没跑成，要么死锁了。这里补一句
		// 带 detail 的 `killed`，把「不是正常退出」这件事留在日志里。
		killProcess(supervisorPid)
		if _, err := AppendEvent(ref, Partial{
			"kind":   string(KindKilled),
			"by":     "cli:kill",
			"worker": opts.Worker,
			"reason": "explicit-kill",
			"signal": "SIGKILL",
			"detail": "grace expired, supervisor SIGKILL'd by CLI",
		}); err != nil {
			return err
		}
	}

	cleanupWorkerFiles(ref, opts.Worker)
	return nil
}

// workerCleanupSuffixes 是 kill 之后要清掉的附属文件。
//
// 保留 `log`（取证）与 `session-id` / `thread-id`（好让下一次 spawn 能
// `--resume`）。`system-prompt.md` 可能很大，而它在 Windows 上不会被已经
// 被强杀的 supervisor 自己清掉——这里无条件删，顺带覆盖「上一次超大声的
// 派发留下了残留」这种情况。
var workerCleanupSuffixes = []string{"pid", "worker-pid", "config", "system-prompt.md", "spawnlock"}

func cleanupWorkerFiles(ref Ref, worker string) {
	for _, suffix := range workerCleanupSuffixes {
		path, err := ref.WorkerFilePath(worker, suffix)
		if err != nil {
			continue
		}
		_ = os.Remove(path)
	}
}

// =============================================================================
// rm
// =============================================================================

// RemoveChannel 结束 channel 里还活着的 worker，然后删掉整个 channel 目录。
//
// 名字先过 AssertSafeName（由 Address.Resolve 完成）再落到递归删除上：这道
// 顺序是安全边界——`../../x` 这种名字如果先被 Join 成路径，后面的 RemoveAll
// 就会去删存储目录之外的东西。
func RemoveChannel(addr Address) error {
	ref, err := addr.Resolve()
	if err != nil {
		return err
	}
	if !isDir(ref.Dir) {
		return fmt.Errorf("Channel '%s' not found at %s", addr.Channel, ref.Dir)
	}
	killLiveWorkersIn(ref.Dir)
	if err := os.RemoveAll(ref.Dir); err != nil {
		return err
	}
	return nil
}

// killLiveWorkersIn 按目录里的 `*.pid` 结束还活着的 worker。
//
// 顺序是先 SIGTERM、等 1.5s、再 SIGKILL：给 supervisor 一个写 `killed`
// 事件的机会，但不等它走完完整的宽限期——rm 的用户要的是立刻消失。
func killLiveWorkersIn(dir string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), ".pid") {
			continue
		}
		pid, ok := ReadPidFile(filepath.Join(dir, entry.Name()))
		if !ok || !pidAlive(pid) {
			continue
		}
		terminateProcess(pid)
		deadline := time.Now().Add(1500 * time.Millisecond)
		for pidAlive(pid) && time.Now().Before(deadline) {
			time.Sleep(50 * time.Millisecond)
		}
		if pidAlive(pid) {
			killProcess(pid)
		}
	}
}

// HasLiveWorker 判断一个 channel 目录里是否还有活着的 worker。
//
// prune 用它来跳过——把一个还有活着的 worker 的 channel 目录删掉，那个
// worker 之后每次写事件都会失败且会一直重试，比留着它吵得多。
func HasLiveWorker(dir string) bool {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), ".pid") {
			continue
		}
		if pid, ok := ReadPidFile(filepath.Join(dir, entry.Name())); ok && pidAlive(pid) {
			return true
		}
	}
	return false
}
