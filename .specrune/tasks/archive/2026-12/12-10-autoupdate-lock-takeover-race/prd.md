# 自动升级过期锁接管有竞态：并发下可重复拿到锁，Linux 上单测约 15% 失败

## Goal

多个宿主钩子同时发现项目需要升级时，**恰好一个**进程触发升级——不管上一个持锁的
`hook-serve` 是正常退出、还是被宿主超时杀掉。做法是把「锁文件存在 + 30 分钟过期 + 接管」
换成内核文件锁：谁持有，内核说了算，进程一退出（含被杀）锁就没了，不存在需要清理的残留，
也就没有「判过期 → 删 → 重建」这段可以被插队的空档。顺带让 Go 全量测试不再被这条竞态
随机打红。

**跑通也算失败**：

- 只修「锁文件不存在也算过期」这一处，或再叠一层令牌文件：竞态窗口变小，但「先判、后删、
  再重建」的结构还在，换一种调度时序又会回来——这把锁已经这样补过一次（`.takeover`
  令牌），这次是漏掉的第二个窗口。
- 改测试让它变绿：放宽断言、加重试、`t.Skip`，或把并发数降到触发不了。
- 给锁加等待、退避或轮询，把竞态「让」过去：`hook-serve` 有 800 ms 预算，等锁不是出路，
  而且等待治的是症状。
- 顺手把消融项目锁、快照索引锁也改掉：它们的协议各有规范条款和报错文案，属于另一个任务。
- 为了保住「过期」模型而引入第三方锁库、常驻看护进程或新的状态字段。

## 与既有决策的关系

- **兑现** `req:upgrade-contract#auto-update-actions`「每项目每 CLI 版本最多触发一次」：
  锁是这条承诺的并发保障，现在保障不住。
- **修订** 同一节的锁条款：`.specrune/.state/auto-update.lock` 不再「30 分钟过期」，
  改为内核文件锁；文件内容仍记录 pid / 版本 / 时间，但只供排障，不参与判定。
- **遵守** `req:core/storage-guidelines#ablation-lock` 里两条通用的锁纪律：平台差异分文件、
  不在一个函数里按 `IsWindows()` 分支；Windows 上的互斥必须有真覆盖，不 skip。
- **不动** `req:core/storage-guidelines#ablation-lock` 与 `#snapshot-index-lock` 两把锁的协议。
- **遵守** `req:engineering#go-engineering-constraints`：Unix 侧用标准库 `syscall.Flock`；
  Windows 侧标准库没有 `LockFileEx`，用已是直接依赖的 `golang.org/x/sys/windows`——规范
  本来就把它定位成平台差异收敛点。不新增依赖。

## Confirmed Facts

行号写于 `e498d23e`（master，2026-12-10）。

### 现状：锁的所有权靠文件是否存在来表达

- `core/internal/cli/autoupdate.go:568-593` `acquireAutoUpdateLock`：`O_EXCL` 建锁；建不上
  （`fs.ErrExist`）就看 `autoUpdateLockExpired`（`:657-671`，超过 30 分钟算过期，**文件不存在
  也算过期**，`:659-661`）；过期则 `takeOverExpiredAutoUpdateLock`（`:623-639`），成功后回循环
  再建一次。
- `:623-639` 的接管用 `<lock>.takeover` 这个 `O_EXCL` 文件当令牌，把「判定 + 删除」串行化；
  令牌自己也有 1 分钟过期和「判过期 → 删」（`autoUpdateTakeoverExpired`，`:641-647`）。
- `release`（`:673-686`）读锁文件、比对 token、再删——同样是先判后删。
- 调用点 `:199-200`：`lock, ok := acquireAutoUpdateLock(...)`，`defer lock.release()`。
  持锁期间会写状态、写日志并 detached spawn，然后随 `hook-serve` 退出释放。
- 规范 `upgrade-contract.md:141-144` 只写了「`.state/auto-update.lock`（记录 pid/版本/时间）
  防并发，30 分钟过期」，没有描述接管协议。

### 竞态：后来者拿到令牌时，看到的是「锁不在」

初始状态：锁文件是过期锁 L0（持锁的 `hook-serve` 被杀后留下的就是它）。

| 时刻 | 进程 A | 进程 B |
|---|---|---|
| T1 | 建锁失败（L0 在）→ 判过期 | 建锁失败 → 判过期 |
| T2 | 拿到令牌 → 判 L0 过期 → 删 L0 → 删令牌 → 接管成功 | |
| T3 | | 拿到令牌（A 已释放）→ 再判：锁文件**不存在** → 算过期 |
| T4 | 回循环建新锁 L_A → **A 持锁** | |
| T5 | | 删「过期锁」，删掉的其实是 **L_A** → 接管成功 |
| T6 | | 回循环建新锁 L_B → **B 持锁** |

A、B 都认为自己持锁，各写一次状态、各 spawn 一轮 `update --yes` 与 npx 安装器。PRD 里
「3 个」的失败是三方按同样方式交错。令牌挡住了「两个人同时删同一把旧锁」，挡不住
「删完之后、重建之前」这一段。

### 复现数据

- WSL2（Arch，Go 1.27.4），`cd core && go test ./internal/cli/ -run
  'TestAutoUpdateConcurrentTakeoverOnlyOneWins$' -count=300`：`e498d23e` 失败 47 次
  （「实际 2 个」45 次、「3 个」2 次），13.5 秒。立任务时的记录是 `7d550d5a` 45/300、
  分支 `feature/update-yes-non-tty-hang` 52/300。
- Windows 上不易触发（立任务时的记录；原因没有量化，结构与平台无关）。
- 真实场景不是压测才有：宿主给 `hook-serve` 的预算是 800 ms，超时就销毁子进程
  （`req:core/error-handling#degradation-contract`），被杀时锁文件留下；30 分钟后同一项目的
  多个宿主钩子并发触发，就是这张表。

### 只补判定不够

把「不存在也算过期」改掉之后还剩两个窗口，都要靠「持锁者恰好诈尸」才触发，但结构上存在：

- 令牌过期清理（`:641-647`）也是先判后删：两个进程同时清理一枚残留令牌，后删的那个删掉的
  可能是第三人刚建的令牌，于是出现两个并发接管者。
- `release` 的「比对 token → 删」之间，旧锁若已被接管并重建，删掉的是别人的新锁。

只要所有权还是「文件在不在」，每一步都是先判后做，补不完。

### 内核文件锁可行（2026-12-10 临时探针实测，探针文件已删）

| 事实 | Windows 11 + Go 1.27.5（`LockFileEx`，独占 + 立即失败，锁偏移 0x7FFFFFFF 处 1 字节） | WSL2 + Go 1.27.4（`flock`，独占 + 非阻塞） |
|---|---|---|
| 同进程第二个句柄 | 被挡（`ERROR_LOCK_VIOLATION`） | 被挡（`EWOULDBLOCK`） |
| 关掉那个失败句柄后开第三个 | 仍被挡（没有「关别的句柄会放锁」的行为） | 仍被挡 |
| 持锁期间别的句柄读文件正文 | 成功 | 成功 |
| 第二个子进程来抢 | 被挡（退出码 3） | 被挡 |
| 杀掉持锁子进程后第三个子进程 | 21 ms 内拿到 | 5 ms 内拿到 |

- WSL 的 `/mnt/c` 是 fuse/drvfs，家目录是 ext4，两处 `flock -n` 命令都互斥；锁文件在
  两种文件系统上都能用。
- 描述符经 `os.File.SyscallConn().Control` 取，不用 `f.Fd()`（后者的副作用见
  `req:core/ui-guidelines#scope-and-boundaries` 的终端判定一段）。
- `os.OpenFile` 的句柄带 close-on-exec（Unix）且不可继承（Windows），持锁期间 spawn 的
  detached 子进程不会把锁带走。
- Windows 的标准库 `syscall` 没有 `LockFileEx`；`golang.org/x/sys/windows` 有，且已是直接
  依赖（`core/go.mod:16`，进程存活探测在用）。

### 规范与代码现状

| 位置 | 现在的说法 |
|---|---|
| `.specrune/spec/upgrade-contract.md:141-144` | `.state/auto-update.lock` 记录 pid/版本/时间，防并发，30 分钟过期 |
| `.specrune/spec/core/storage-guidelines.md:59-92` | 消融锁纪律：平台分文件、Windows 互斥必须有真覆盖、pid + 令牌 + 年龄闸门 |
| `.specrune/spec/core/storage-guidelines.md:42-56` | 快照索引锁沿用消融锁纪律 |
| `.specrune/spec/engineering.md:50`、`:67`、`:87` | stdlib 优先；`x/sys` 供平台差异收敛点；`O_EXCL` 用于原子创建互斥 |
| `core/internal/cli/autoupdate_unix.go`、`autoupdate_windows.go` | 自动升级的平台差异已按 `!windows` / `windows` 分文件 |
| `core/internal/cli/autoupdate_test.go:190-217`、`:685-704`、`:970-996`、`:1001-1042` | 四条用例依赖旧模型：过期内容、token 比对、「释放后锁文件应消失」 |
| 锁文件的其他读者 | 没有：插件只读 `auto-update.json`（`req:upgrade-contract#auto-update-visibility`）；`.state/` 在 `.specrune/.gitignore:34` |

### 仓库里另外两把锁，结构相同

`core/internal/specrune/ablationstore.go:1093-1145` `acquireLockFile`（消融项目锁与快照索引锁
共用）也是「判残留 → `os.Remove` → 重试 `O_EXCL`」，同一个先判后删的窗口。它们的并发形态
不同（消融是用户手动触发的串行操作；快照锁要残留超过 2 分钟才可回收），本任务不碰，
在 Out of Scope 里登记。

## 拆分决定

单任务，不拆理由写在 `task.json` 的 `decompose_reason`。

## Requirements

### R1 所有权由内核锁表达

1. `acquireAutoUpdateLock` 打开 `.specrune/.state/auto-update.lock`（路径不变）后立刻加锁：
   Unix 用 `syscall.Flock(LOCK_EX | LOCK_NB)`，Windows 用
   `windows.LockFileEx(LOCKFILE_EXCLUSIVE_LOCK | LOCKFILE_FAIL_IMMEDIATELY)`。平台差异按
   `autoupdate_unix.go` / `autoupdate_windows.go` 分文件。
2. 被别人持有 → 归一化成一个哨兵错误并按「抢锁失败」处理（本轮跳过，与现状一致，不写状态、
   不 spawn、不写日志）。
3. 其他加锁错误（文件系统不支持 advisory 锁等）→ 同样跳过本轮，但往 `auto-update.log`
   追加一行，写明路径与系统错误（`req:core/error-handling#degradation-contract`：降级也要
   留日志）。这种错误会每轮出现一次，写之前照常轮转，日志不会无限长。

### R2 进程退出即释放，没有任何「过期」

- 删除 `autoUpdateLockTTL`、`autoUpdateLockExpired`、`takeOverExpiredAutoUpdateLock`、
  `autoUpdateTakeoverExpired`、`createAutoUpdateLockFile`、`newAutoUpdateLockToken` 与
  `release` 里的 token 比对。
- 持锁进程被杀后，下一个进程**立即**能拿到锁，不需要等任何时长，也不需要有人来清理。

### R3 锁文件保留，内容只供排障

- 拿到锁之后把本次的 pid / CLI 版本 / 时间写进锁文件（格式沿用现有 JSON，去掉 `token`）。
- 释放时不删除锁文件：内核锁绑在文件这一份 inode 上，删了再建就是另一把锁。锁文件的内容与
  修改时间都不参与任何判定。

### R4 规范同步

- `upgrade-contract.md#auto-update-actions` 的锁条款改成 R1–R3 的语义，并写明锁文件不得
  删除、文件系统不支持文件锁时的表现。`guides/logging-guidelines.md#two-output-streams` 里
  `auto-update.log` 一段补上「加锁失败留一行」。两处的轮转时机都改成「下一次写日志之前」
  （原来只说「触发时」）。锚点不动，`specrune specs --check` 通过。

### R5 测试

- 改写依赖旧模型的四条用例；新增：
  1. 并发抢占只有一个赢家（同进程多句柄，两平台都真跑）。
  2. 持锁的**子进程**被杀后立即可获取（测试二进制自己当辅助进程，沿用
     `core/internal/specrune/snapshot_concurrent_test.go` 的写法）。
  3. 换一个进程持锁时，本进程抢锁失败（跨进程互斥的真覆盖）。
  4. 加锁返回非「被占用」错误时：不 spawn、不写状态、日志有一行；这一行同样走日志轮转。
  5. 锁文件里有「过期」内容时照常获取，且拿锁后内容被改写成本次的。
  6. 显式解锁本身生效：解锁之后、句柄还没关，另一个句柄就能拿到锁（`release` 忽略解锁的
     返回值，关句柄也会放锁，解锁范围与加锁对不上时只有这条用例看得见）。
- 修 bug 先加复现测试：实现前，现有并发用例在 WSL 上仍按 15% 左右失败，作为红侧证据。

## Acceptance Criteria

- [x] WSL 干净环境下 `cd core && go test ./internal/cli/ -run 'AutoUpdate' -count=1000
  -timeout 180m` 全绿（`go test` 给一个包的默认超时是 10 分钟，上千次重复不加会假红）；
  Windows 原生同一命令 `-count=200 -timeout 180m` 全绿。其中包含「N 个并发竞争者只有一个
  拿到锁」。
- [x] 新增用例证明持锁的子进程被杀后，本进程无需等待即可拿到锁并触发升级；以及换一个进程
  持锁时本进程抢锁失败。两条在 Windows 与 Linux 上都真跑，不 skip。
- [x] 源码里不再有 `autoUpdateLockTTL`、`.takeover`、锁 token；锁文件在释放后保留，旧锁文件
  （含过期内容）不阻塞触发。
- [x] 加锁遇到非「被占用」的错误时本轮不触发、不写状态，`auto-update.log` 有一行说明；
  `req:core/error-handling#degradation-contract` 的落点有测试。
- [x] `req:upgrade-contract#auto-update-actions` 的锁条款与实现一致，`specrune specs --check`
  通过；`cd core && go test ./... -count=1`、`go vet ./...`、`task lint` 在 Windows 与 WSL 全过。

### 验收证据（2026-12-11，工作提交 `32bdff2d`）

- 第 1 条：WSL 干净环境 `-run 'AutoUpdate' -count=1000 -timeout 180m` → `ok 1808.585s`；
  Windows 原生 `-count=200 -timeout 180m` → `ok 1042.770s`。压测前后四个 Go 文件的 SHA-256
  一致。修复前 `e498d23e` 同机 WSL `-count=300` 失败 47 次。
- 第 2 条：`TestAutoUpdateLockReleasedWhenHolderKilled`——辅助进程持锁时本进程抢不到；杀掉它
  之后 `maybeTriggerAutoUpdate` 立即触发。Windows 与 WSL 都真跑通过。
- 第 3 条：`git grep` 旧符号在 cli 包零命中；`TestAutoUpdateConcurrentAcquireOnlyOneWins`（预置
  旧锁文件，释放后可立即再拿）、`TestAutoUpdateLockFileRecordsLastHolder`（旧内容被改写）。
- 第 4 条：`TestAutoUpdateLockUnavailableIsLogged`、`TestAutoUpdateLockFailureLogRotatesWhenOversize`。
- 第 5 条：两平台 `go test ./... -count=1`（Windows 373 s、WSL 75 s，7 个包 ok）、`go vet ./...`、
  `gofmt -l .` 空、`task lint`（`go fix -diff` 无命中、`golangci-lint` 0 issues）、六个发布
  目标交叉 vet、`specrune specs --check`、`TestSpecCheckGate*` 全过。评审三轮的账本见
  `review.md`。`task pr` 的其余四段（npm 单测、插件测试、构建）也分别跑通，两处已知的红
  与本任务无关，详见 `implement.md` S6。
- 未实测：macOS、WSL1 的 `/mnt/c`、真实不支持文件锁的文件系统（用接缝替身覆盖）。

## 交付物

1. 锁实现：`core/internal/cli/autoupdate.go`（获取、释放、内容写入、日志）与
   `autoupdate_unix.go` / `autoupdate_windows.go`（加锁、解锁）。
2. 测试：`core/internal/cli/autoupdate_test.go` 的改写与新增用例。
3. 规范：`.specrune/spec/upgrade-contract.md` 的锁条款，`guides/logging-guidelines.md` 的
   `auto-update.log` 一段。

## Out of Scope

- 消融项目锁与快照索引锁迁移到内核锁（`acquireLockFile`，同类结构）：另立任务。
- 新旧 CLI 混用期间的锁互通：旧版 CLI 遇到 30 分钟前的锁文件仍会按它的规则接管并删文件。
- 清理旧版 CLI 留下的 `.takeover` 残留文件：在 `.state/` 里，无害。
- 自动升级的去重状态机、`started → completed` 判定、日志轮转、spawn 方式：都不变。
- macOS 的运行验证：CI 只有 ubuntu，本机没有 macOS；darwin 与 linux 走同一份 `flock` 代码。
- WSL1 的 `/mnt/c`：本机是 WSL2，无法实测。

## Open Questions

无阻塞项。路线选择（内核锁而不是继续给「过期 + 接管」打补丁）和两个默认值写在 `design.md`
的决策摘要里，用户可在批准时改：

1. 文件系统不支持文件锁时：跳过本轮并写一行日志（不回退到旧的锁文件协议）。
2. Windows 的锁范围：偏移 0x7FFFFFFF 处 1 字节，不锁正文。

## Risks

- **锁文件不能删**：内核锁绑在 inode 上。用户手删、`git clean -X`、旧版 CLI 接管时删文件，
  或按 `req:architecture#data-contract` 清空 `.state/`，都会让「已持锁的进程」和「之后新建
  文件的进程」各持一把互不相知的锁。旧模型的竞态每次并发都可能撞上，这里需要恰好有人在
  那几毫秒里删文件，后果是最多多触发一轮升级，不丢数据；规范会写明。
- **不支持 advisory 锁的文件系统**（部分 NFS 挂载、个别 FUSE）：自动升级在该项目上不触发，
  日志持续可见。旧模型在这种文件系统上能工作但带竞态。
- **Windows 上同进程内的其他句柄**：实测关闭同进程内别的句柄不会放锁，生产路径也只有加锁的那
  一个句柄；并发用例靠这个事实在两平台用 goroutine 写，换平台语义时该用例会先红。
- **darwin 未实测**：与现状相同（现状在 darwin 上也只有交叉编译，没有运行验证）。

## Coverage taxonomy

| 类别 | 状态 | 落点 |
|---|---|---|
| Goal & scope | covered | Goal、反目标、Out of Scope |
| Domain & data | covered | 锁文件路径 / 内容 / 生命周期（R3），状态文件与日志不变 |
| Interaction & states | covered | 抢锁成功、被占用、不支持三种结果的处置（R1.2–1.3） |
| Non-functional quality | covered | 无等待、无轮询、无残留；代码净减少；hook 预算内 |
| Integration & dependencies | covered | `syscall.Flock`、`x/sys/windows.LockFileEx`、exec 句柄继承、规范条款 |
| Edge cases & failure handling | covered | 持锁者被杀、旧锁文件残留、不支持文件锁、锁文件被外部删除（Risks） |
| Constraints & trade-offs | covered | 单任务理由、不改另两把锁、不引入依赖 |
| Completion signals | covered | Acceptance Criteria 五条、R5 测试清单 |

## Implicit requirements sweep

| 项 | 判定 | 说明 |
|---|---|---|
| 崩溃时不丢不重的数据 | applied | 持锁者崩溃后锁自动消失；去重状态仍先落盘再 spawn（不变） |
| 敏感 / 个人数据 | not-applying | 锁文件内容只有 pid / 版本 / 时间；日志新增一行含路径与系统错误 |
| 权限 | applied | 不新增写盘目录；`.state/` 仍被忽略；锁文件权限 0644 不变 |
| 审计痕迹 | applied | 锁文件留下最后一次持有者的 pid / 版本 / 时间；不支持文件锁时有日志 |
| 失败时用户看到什么 | applied | 被占用：静默，下一轮再来（现状）；不支持：日志一行（R1.3） |
| 谁依赖现状 | applied | 只有 `autoupdate.go` 与它的测试读锁文件；插件不读。旧版 CLI 混用见 Out of Scope |
| 无障碍 / 本地化 / 合规 | not-applying | 没有新增界面或用户文案 |
