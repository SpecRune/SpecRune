# 设计：自动升级的锁换成内核文件锁

## 结论

竞态的根子不在某一行判断，而在模型：锁的所有权靠「文件在不在、内容新不新」来表达，于是
「判过期 → 删 → 重建」天然是三步，任何两步之间都能被插队。`.takeover` 令牌把前两步串了起来，
第三步露在外面——后来者拿到令牌时锁文件恰好不在，被当成过期，删掉的是接管者刚建的新锁。

换成内核锁，「过期」这个状态就不存在了：谁持有由内核记录，进程一退出（正常结束或被杀）立即
释放。没有 TTL、没有令牌、没有清理，也就没有可以插队的空档。代码是净减少的。

```
现在                                           改后
hook-serve A ─┐                                hook-serve A ─┐
hook-serve B ─┤ 看到同一把过期锁 L0             hook-serve B ─┤ 打开同一个锁文件
              ▼                                               ▼
   A: 判过期 → 拿令牌 → 删 L0 → 放令牌 → 建 L_A          A: flock / LockFileEx ✔ 持锁
   B:            拿令牌 → 锁不在=过期 → 删 L_A → 建 L_B  B: 加锁 ✔ 被挡（内核说 A 在持有）
              ▼                                               ▼
   A、B 都持锁，各 spawn 一轮                        只有 A 往下走；A 退出，锁自动消失
```

## 架构与边界

| 层 | 改动 | 不变 |
|---|---|---|
| `core/internal/cli/autoupdate.go` | `acquireAutoUpdateLock` 改成「打开 → 加内核锁 → 写内容」；`release` 改成「解锁 → 关闭」；删除 TTL、过期判定、接管、令牌、token 比对 | 锁文件路径、`maybeTriggerAutoUpdate` 的调用方式（`lock, ok := …; defer lock.release()`）、状态文件、去重、日志轮转、spawn |
| `core/internal/cli/autoupdate_unix.go` | 新增 `lockAutoUpdateFile` / `unlockAutoUpdateFile`（`flock`） | `prepareDetachedAutoUpdate`、`setAutoUpdateCommandLine` |
| `core/internal/cli/autoupdate_windows.go` | 新增同名两个函数（`LockFileEx` / `UnlockFileEx`） | 同上 |
| `core/internal/cli/autoupdate_test.go` | 四条用例改写或删除，新增五条 | 其余用例不动 |
| 规范 | `upgrade-contract.md` 锁条款、`logging-guidelines.md` 的 `auto-update.log` 一段 | 锚点；另两把锁的条款 |
| `core/go.mod` | 不动（`golang.org/x/sys` 已是直接依赖） | — |

边界没有移动：锁只在 `maybeTriggerAutoUpdate` 一处获取，持锁范围仍是「重读状态 → 写状态 →
写日志 → spawn」。不改状态机的任何转移。

## 加锁与释放

下面是规划时的草案。实现经评审收敛了三处，以代码为准：加锁失败那一行写之前先轮转
（评审 F1）；描述符样板抽成 `withAutoUpdateLockFd`，`cmp.Or(err, cerr)` 的次序只出现一次；
注释按 `req:guides/quality-guidelines#comment-doc-conventions` 删掉了复述名字与行为的部分。

```go
// core/internal/cli/autoupdate.go

// errAutoUpdateLockBusy 表示锁正被别的进程持有。
var errAutoUpdateLockBusy = errors.New("auto-update lock held by another process")

type autoUpdateLock struct {
	file *os.File
}

// lockAutoUpdateFile / unlockAutoUpdateFile 按平台分文件；lock 是测试接缝。
var tryLockAutoUpdateFile = lockAutoUpdateFile

// acquireAutoUpdateLock 打开锁文件并加内核排他锁：谁持有由内核记录，持锁进程一退出
// （含被宿主超时杀掉）就释放，不存在过期锁，也没有接管。
//
// 锁文件不删除——内核锁绑在这份文件上，删了再建就是另一把互不相知的锁。被占用直接
// 放弃本轮；文件系统不支持文件锁时同样放弃，但留一行日志。
func acquireAutoUpdateLock(repoRoot, cliVersion string) (*autoUpdateLock, bool) {
	path := autoUpdateLockPath(repoRoot)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, false
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, false
	}
	if err := tryLockAutoUpdateFile(file); err != nil {
		_ = file.Close()
		if errors.Is(err, errAutoUpdateLockBusy) {
			return nil, false
		}
		rotateAutoUpdateLog(repoRoot)
		appendAutoUpdateLog(repoRoot, func(w io.Writer) {
			fmt.Fprintf(w, "  ! lock: %s (%v)\n", path, err)
		})
		return nil, false
	}
	writeAutoUpdateLockInfo(file, cliVersion)
	return &autoUpdateLock{file: file}, true
}

func (l *autoUpdateLock) release() {
	if l == nil {
		return
	}
	_ = unlockAutoUpdateFile(l.file)
	_ = l.file.Close()
}
```

- 调用方一行都不用改：签名与返回形态不变，`ok == false` 仍表示「本轮跳过」。
- 不再有重试循环：加锁是一次系统调用，成与不成立刻知道。
- 测试接缝只有一个（`tryLockAutoUpdateFile`），用途是造出「文件系统不支持」这种本机造不出来
  的错误；与文件顶部已有的 `startAutoUpdateProcess` 等接缝同一写法。

## 平台实现

同样以代码为准：两个平台各只剩加锁、解锁两个小函数，取描述符与错误次序在
`withAutoUpdateLockFd`（上一节）；注释只留「为什么」。下面保留草案里的依据表。

```go
// core/internal/cli/autoupdate_unix.go

// lockAutoUpdateFile 加排他 advisory 锁，不等：被别的进程（或本进程的另一个句柄）
// 持有时返回 errAutoUpdateLockBusy。描述符经 SyscallConn 取，不改 poller 状态。
func lockAutoUpdateFile(f *os.File) error {
	var err error
	conn, cerr := f.SyscallConn()
	if cerr != nil {
		return cerr
	}
	cerr = conn.Control(func(fd uintptr) {
		err = syscall.Flock(int(fd), syscall.LOCK_EX|syscall.LOCK_NB)
	})
	if errors.Is(err, syscall.EWOULDBLOCK) {
		return errAutoUpdateLockBusy
	}
	return cmp.Or(err, cerr)
}
```

```go
// core/internal/cli/autoupdate_windows.go

// autoUpdateLockOffset 是 Windows 字节范围锁的偏移：落在 2 GiB − 1 处、只锁 1 字节。
// 正文永远到不了那里，排障的人照常能读锁文件内容。
const autoUpdateLockOffset = 0x7fffffff

func lockAutoUpdateFile(f *os.File) error {
	var err error
	conn, cerr := f.SyscallConn()
	if cerr != nil {
		return cerr
	}
	cerr = conn.Control(func(fd uintptr) {
		ov := windows.Overlapped{Offset: autoUpdateLockOffset}
		err = windows.LockFileEx(windows.Handle(fd),
			windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY, 0, 1, 0, &ov)
	})
	if errors.Is(err, windows.ERROR_LOCK_VIOLATION) {
		return errAutoUpdateLockBusy
	}
	return cmp.Or(err, cerr)
}
```

| 事实 | 依据 |
|---|---|
| `flock` 绑在打开的文件描述上，进程退出或最后一个引用关闭即释放 | `flock(2)`；2026-12-10 WSL2 实测：杀掉持锁子进程后 5 ms 内可获取 |
| `LockFileEx` 绑在句柄上，句柄关闭或进程结束即释放 | MSDN「LockFileEx」；同日 Windows 11 实测：杀掉持锁子进程后 21 ms 内可获取 |
| 同进程开第二个句柄也会被挡 | 两平台实测；并发用例因此可以在同进程内用 goroutine 写 |
| Windows 上关闭同进程内**别的**句柄不会放锁 | 实测：关掉加锁失败的句柄后，第三个句柄仍被挡 |
| 锁范围落在正文之外，正文可读 | 实测：持锁期间 `ReadAll` 读到完整 JSON |
| 描述符经 `SyscallConn().Control` 取 | `f.Fd()` 会让同一个文件之后的 deadline 失效（`req:core/ui-guidelines#scope-and-boundaries`），虽然锁文件不做带 deadline 的 I/O，仓库惯例是不碰它 |
| 子进程不会把锁带走 | `os.OpenFile` 的句柄 Unix 带 close-on-exec、Windows 不可继承；detached 的 `update --yes` 与 npx 安装器拿不到它，`hook-serve` 退出即释放 |
| `Control` 的回调没执行时 `err` 仍为 nil | 回调只在 `Control` 成功时运行，所以用 `cmp.Or(err, cerr)`：回调内的错误优先，其次 `Control` 自己的错误 |
| 不新增依赖 | `syscall.Flock` 是标准库；Windows 的标准库没有 `LockFileEx`，`golang.org/x/sys/windows` 已是直接依赖（`req:engineering#go-engineering-constraints` 把 `x/sys` 定位为平台差异收敛点） |

`unlockAutoUpdateFile` 是同一形状的反向调用（`LOCK_UN` / `UnlockFileEx`，范围与加锁一致），
显式解锁再关闭：MSDN 建议不要依赖关闭句柄时释放的时机。

## 锁文件内容

```go
// writeAutoUpdateLockInfo 在拿到锁之后改写锁文件内容：只供排障，不参与任何判定。
func writeAutoUpdateLockInfo(file *os.File, cliVersion string) {
	payload, err := json.Marshal(autoUpdateLockFile{
		PID:       os.Getpid(),
		Version:   cliVersion,
		CreatedAt: time.Now().UTC().Format(time.RFC3339),
	})
	if err != nil {
		return
	}
	if _, err := file.Write(payload); err != nil {
		return
	}
	_ = file.Truncate(int64(len(payload)))
}
```

- `autoUpdateLockFile` 去掉 `Token` 字段，其余不变。读到它的人看到的是「最后一次拿到锁的
  进程」，不代表此刻有人在持有——规范里写明。
- 写失败一律忽略：内容不影响正确性。

## 失败模式

| 条件 | 行为 |
|---|---|
| 锁被别的进程持有 | 不写状态、不 spawn、不写日志（与现状的「活锁」分支一致）；下一轮 hook 再来 |
| 文件系统不支持文件锁（部分 NFS 挂载、个别 FUSE） | 不写状态、不 spawn；`auto-update.log` 追加 `  ! lock: <路径> (<系统错误>)`，写之前照常轮转 |
| `.state/` 建不出来或锁文件打不开 | 与现状一致：放弃本轮，静默（现状也是静默） |
| 锁文件里有旧版 CLI 留下的「过期」内容或 `.takeover` 残留 | 不读内容，直接在原文件上加锁；`.takeover` 无害 |
| 持锁期间写内容失败 | 忽略，锁仍在 |
| `Control` 没能执行回调 | 返回它的错误，按上一行「不支持」处理，不会误判成持锁成功 |

日志行只在异常路径出现，被占用这个常态不打日志。异常持续时每轮一行，所以这一行之前同样调用
`rotateAutoUpdateLog`：轮转原本只在触发时发生，而加锁失败根本走不到触发，不补这一下日志就
没有上限（评审第一轮发现）。

## 兼容与迁移

| 场景 | 结果 |
|---|---|
| 旧版留下的过期锁文件 | 不再是障碍：内容不参与判定，直接加锁 |
| 旧版留下的 `.takeover` 文件 | 新版不读不删，`.state/` 已被 `.gitignore` 忽略 |
| 新旧 CLI 对同一项目混用 | 新版持锁时锁文件存在且内容新鲜，旧版读到后按活锁放弃。旧版仍会在锁文件超过 30 分钟时接管并删文件；新版此后重新打开的是新文件，与仍握着旧文件的进程互不相知——窗口是「旧版删文件」到「新版下一次打开」之间的几毫秒，且要求此刻恰有新版进程持锁。CLI 升级后旧版不再被调用 |
| 状态文件、`started → completed`、日志轮转、spawn | 不变 |
| 发布矩阵 | 三平台都支持：Linux / macOS 原生 `flock`，Windows `LockFileEx`；CI 的 ubuntu runner 原生支持 |
| 按 `req:architecture#data-contract` 清空 `.state/` | 承诺不变。删的那一刻恰好有进程持锁时，新旧两份文件上的锁互不相知，最多多触发一轮升级（安装命令幂等、`update --yes` 冲突跳过），不丢数据 |
| 开发环境 WSL2 的 `/mnt/c`（fuse/drvfs） | `flock` 实测互斥 |

## 权衡

- **内核锁 vs 继续给「过期 + 接管」打补丁**：补丁只能把窗口压小。令牌过期清理、`release` 的
  比对后删，都还是先判后做；这把锁已经补过一次，这次是漏掉的第二个窗口。内核锁把这一类
  问题整个拿掉。
- **锁文件保留 vs 用完删除**：保留换来 inode 稳定，代价是 `.state/` 里常驻一个约 100 字节的
  文件。删除看似干净，却正是双锁的来源。
- **锁正文之外的 1 字节 vs 锁第 0 字节**：排障的人能用任何工具读锁文件；代价只是常量里多
  一个偏移。
- **异常时写日志 vs 全静默**：被占用是常态，静默；不支持是环境故障，静默会让自动升级
  「无声失效」，日志持续可见比干净重要。
- **只改这一把锁 vs 三把锁一起迁**：另两把锁（消融、快照索引）各有规范条款、报错文案与
  并发形态，一起改是把三种语义搅进一个任务。它们有同类的先判后删结构，另立任务。

## 回滚

一个提交整体 revert。没有持久状态需要迁移：锁文件是可删的诊断文件，旧实现在锁文件不存在
时直接 `O_EXCL` 建锁。revert 后竞态原样恢复。

## 规范

| 文件 | 改动 |
|---|---|
| `.specrune/spec/upgrade-contract.md` `#auto-update-actions`（`:141-144`） | 锁条款改为：`.specrune/.state/auto-update.lock` 上的内核文件锁（Unix `flock`、Windows `LockFileEx`）防并发，持锁进程退出（含被宿主超时杀掉）即释放，没有过期锁与接管；锁文件不删除，内容记录最后一次持有者的 pid / 版本 / 时间，只供排障；被占用时本轮跳过、不写状态，文件系统不支持文件锁时同样跳过并在日志留一行。后半句（`disabled` 也在锁内写入、抢到锁后重读状态）不动 |
| 同文件，日志一条 | 轮转时机从「下一次触发在写摘要之前」改为「下一次写日志之前（触发的摘要，或加锁失败的那一行）」 |
| `.specrune/spec/guides/logging-guidelines.md` `#two-output-streams` 的 `auto-update.log` 一段 | 补一句：加锁失败且不是「被占用」时也写一行（路径与系统错误），同样走轮转 |

动手前重读目标文件原文。`core/storage-guidelines.md` 的两把锁条款、`engineering.md` 的
「原子创建互斥」行都不动：`O_EXCL` 仍是另两把锁与「原子创建」的手段，本任务只是不再用它
表达自动升级锁的所有权。

## 决策摘要

| 决策 | 选择 | 原因 | 代价 / 权衡 | 影响范围 | 重新评估条件 |
|---|---|---|---|---|---|
| D1 所有权模型 | 内核文件锁（Unix `flock`、Windows `LockFileEx`），不再有 TTL、过期判定与接管 | 所有权靠「文件在不在」表达，判、删、建就是三步，任何两步之间都能被插队；内核锁下「过期」不存在，进程退出即释放 | 不支持 advisory 锁的文件系统上不触发（写日志）；锁文件不得删除 | `autoupdate.go`、两份平台文件、测试、`upgrade-contract.md` | 目标项目普遍落在不支持 `flock` 的文件系统上时 |
| D2 抢锁失败的处置 | 被占用：静默跳过；其他错误：跳过并写一行日志 | 被占用是并发钩子的常态，不该刷日志；不支持是环境故障，静默等于无声失效 | 异常环境下每轮一行，靠 256 KiB 轮转兜底 | `autoupdate.go`、`upgrade-contract.md`、`logging-guidelines.md` | 出现需要重试的暂时性加锁错误时 |
| D3 锁文件保留，内容只供排障 | 释放时不删文件；拿锁后改写内容 | 删除会换 inode，两把锁互不相知；内容一旦参与判定就回到先判后做 | 磁盘上常驻一个小文件；内容可能陈旧（规范写明） | `autoupdate.go`、`upgrade-contract.md` | — |
| D4 Windows 的锁范围 | 偏移 `0x7FFFFFFF` 处 1 字节 | 正文不被锁，排障照常可读；解锁范围与加锁一一对应 | 依赖锁文件不会长到 2 GiB | `autoupdate_windows.go` | — |
| D5 范围 | 只改自动升级这一把锁 | 另两把锁有各自的规范、文案与并发形态，合在一起是把三种语义搅进一个任务 | 仓库里暂时两种锁纪律并存 | 无 | 另两把锁出现同类失败时立任务迁移 |

## 备选方案

| 方案 | 结论 | 放弃原因 |
|---|---|---|
| 接管路径上「锁不存在就放弃」，并在令牌保护内完成「删旧锁 + 建新锁」 | 不采用 | 令牌过期清理与 `release` 仍是先判后删，窗口变小但结构还在；这把锁已经这样补过一次 |
| 判过期时加 pid 存活探测（复用 `processAlive`） | 不采用 | 它解决「持锁者还活着却被接管」，不是这次失败的窗口（接管者之间互删）；pid 会被复用，还得再叠启动令牌 |
| Windows 用命名互斥量、Unix 用 `flock` | 不采用 | 互斥量名字要从路径派生，大小写、短名、符号链接、会话命名空间都会让同一项目得到不同名字；文件锁天然没有这个问题 |
| 缩短 TTL、被占用时轮询等锁 | 不采用 | 等待不消除竞态，只是让它更难撞上；`hook-serve` 只有 800 ms 预算 |
| 第三方库（`gofrs/flock`） | 不采用 | 两个平台各十来行；规范是标准库优先 |
| 把锁文件换成目录锁（`mkdir` 原子） | 不采用 | 进程被杀同样留残留，还得「判残留 → 删」，回到同一个结构 |
| 三把锁一起迁到内核锁 | 另立任务 | 见 D5 |

## 验证方式

- 压测：WSL 干净环境 `-run 'AutoUpdate' -count=1000`，Windows 原生 `-count=200`。
- 并发：8 个 goroutine 同时 `acquireAutoUpdateLock`，只有一个成功；释放后可立即再拿。
- 跨进程：测试二进制自己当辅助进程（写法同 `core/internal/specrune/snapshot_concurrent_test.go`）
  拿到锁后挂起；父进程抢锁失败；杀掉它之后父进程触发升级。
- 解锁：解锁之后、句柄还没关，另一个句柄就能拿到锁。
- 残留：预置含「过期」内容的锁文件与 `.takeover` 文件，照常触发。
- 内容：触发后锁文件 JSON 是本次 pid / CLI 版本。
- 日志：接缝返回任意错误 → 不 spawn、无状态文件、日志含 `lock` 与错误文本，超限时这一行之前
  照常轮转；接缝返回 `errAutoUpdateLockBusy` → 没有这一行。
- 变异（已杀）：去掉加锁失败路径上的轮转、把解锁改成空操作（两平台）——各有一条用例转红。
- 红侧证据：实现之前，现有并发用例在 WSL 上按 15% 左右失败（`e498d23e`：47/300）。
- 门禁：`specrune specs --check`、`go test -run '^TestSpecCheckGate' -count=1 ./internal/specrune/`、
  `cd core && go test ./... -count=1`（Windows 与 WSL）、`go vet ./...`、`task lint`。
