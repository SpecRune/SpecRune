package channel

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// 锁参数。25ms / 5000ms 与上游一致：重试间隔要够小，让「两个 CLI 同时
// 追一条消息」这种真实竞争不需要用户重跑；上限要够大，覆盖一次写盘被
// 杀毒软件拦住的抖动，但又不能大到让卡死的持锁者把调用方一起拖死。
const (
	defaultLockRetryInterval = 25 * time.Millisecond
	defaultLockMaxWait       = 5 * time.Second
)

// LockOptions 覆盖默认的锁等待参数。
type LockOptions struct {
	RetryInterval time.Duration
	MaxWait       time.Duration
}

func (o LockOptions) interval() time.Duration {
	if o.RetryInterval > 0 {
		return o.RetryInterval
	}
	return defaultLockRetryInterval
}

func (o LockOptions) maxWait() time.Duration {
	if o.MaxWait > 0 {
		return o.MaxWait
	}
	return defaultLockMaxWait
}

// AcquireLock 用 O_EXCL 创建锁文件，跨进程原子。
//
// 锁文件里存持锁者的 pid，一是事后取证，二是僵尸锁回收：锁文件在、但
// 里面的 pid 已经不存在时，下一次 AcquireLock 会把它抢过来。
//
// 只支持本地文件系统。NFS 不在此列——channel 存在 ~/.trellis/channels，
// 那不该是网络盘。
func AcquireLock(lockFile string, opts LockOptions) error {
	if err := os.MkdirAll(filepath.Dir(lockFile), 0o755); err != nil {
		return err
	}
	deadline := time.Now().Add(opts.maxWait())
	for {
		f, err := os.OpenFile(lockFile, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if err == nil {
			_, werr := f.WriteString(strconv.Itoa(os.Getpid()))
			cerr := f.Close()
			if werr != nil || cerr != nil {
				// 写不进 pid 等于放弃取证能力；宁可让调用方重试也不要留一个
				// 无法判定持有者的锁——那会让所有后来者都卡到超时。
				_ = removeLockFile(lockFile)
				if werr != nil {
					return werr
				}
				return cerr
			}
			return nil
		}
		// 「创建失败」有两种含义，必须分开：锁被占用（重试），或者路径根本
		// 不可写（立刻报错）。
		//
		// 不能只看 os.IsExist：Windows 上对一个**已被别人打开**的文件做
		// `O_CREATE|O_EXCL` 会返回 ERROR_ACCESS_DENIED 而不是 ERROR_FILE_EXISTS
		// ——独占创建与「删除后重建」在 Windows 上都要先拿到删除权，而删除权
		// 与别人的读写句柄互斥。按 EEXIST 判断会让所有并发写入在 Windows 上
		// 立刻失败（实测：32 个并发写有 2 个直接报 Access is denied）。
		//
		// 判据改成「探测文件是否存在」：存在就是被占用，不存在才是真错误。
		// 这条规则与平台无关，也顺带覆盖了 ERROR_SHARING_VIOLATION。
		if !os.IsExist(err) && !fileExists(lockFile) {
			return err
		}

		// 锁已存在——先看持锁者是否还活着。
		if stealStaleLock(lockFile) {
			continue
		}

		if !time.Now().Before(deadline) {
			return fmt.Errorf("Failed to acquire lock %s within %s", lockFile, opts.maxWait())
		}
		time.Sleep(opts.interval())
	}
}

// ReleaseLock 释放锁。
//
// 纵深防御：只在自己的 pid 仍写在文件里时才删除。一次并发的僵尸锁窃取
// 会用别人的 pid 重建这个文件，此时删掉它就等于把别人的锁解了。
func ReleaseLock(lockFile string) {
	data, err := os.ReadFile(lockFile)
	if err != nil {
		return // 已经没了，正常
	}
	if strings.TrimSpace(string(data)) != strconv.Itoa(os.Getpid()) {
		return
	}
	if err := removeLockFile(lockFile); err != nil {
		// 删不掉自己刚持有的锁是最坏的一种失败：锁文件里写着一个**活着的**
		// pid，于是后面每个调用方都会等到超时。这里必须留下痕迹。
		Logf("[channel lock] failed to release %s: %v\n", lockFile, err)
	}
}

// removeLockFile 删除锁文件，容忍「别人正拿着句柄」造成的短暂失败。
//
// Windows 上删除一个正被读取的文件会被拒绝，而「检查持锁者是否存活」这一步
// 恰好要读它——两个进程在毫秒级窗口里撞上就会让释放失败。重试几十毫秒即可
// 覆盖，因为对方的读句柄生命周期只有一次 ReadFile。
func removeLockFile(path string) error {
	var lastErr error
	for attempt := 0; attempt < 20; attempt++ {
		err := os.Remove(path)
		if err == nil || os.IsNotExist(err) {
			return nil
		}
		lastErr = err
		time.Sleep(5 * time.Millisecond)
	}
	return lastErr
}

// WithLock 在锁保护下执行 fn。
func WithLock(lockFile string, opts LockOptions, fn func() error) error {
	if err := AcquireLock(lockFile, opts); err != nil {
		return err
	}
	defer ReleaseLock(lockFile)
	return fn()
}

// stealStaleLock 在锁的持有者已死时删掉锁文件并报告「已抢到」。
//
// 返回 false 有两层含义：持锁者还活着，或者文件在我们检查的过程中消失
// 了（后一种情况应让外层循环重试创建，所以也返回 false）。
func stealStaleLock(lockFile string) bool {
	data, err := os.ReadFile(lockFile)
	if err != nil {
		return false
	}
	holder, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil || holder <= 0 || pidAlive(holder) {
		return false
	}
	if err := os.Remove(lockFile); err != nil {
		return false
	}
	Logf("[channel lock] stale lock from dead pid %d stolen at %s\n", holder, lockFile)
	return true
}
