# 设计：隔离时序、有界等待、身份令牌

## D1 隔离在 Start 之前

- 抽 helper（如 `prepareHookCmd(command, dir string, env []string) *exec.Cmd`）：构造 cmd → 设 `Dir`/`Env` → `detachHookProcess(cmd)`；`runHookCommand` 只调 helper 再 `Start()`。顺序成为单点，测试可在 Start 前断言。
- Unix（`hookproc_unix.go`）：去掉 `cmd.Process == nil` 守卫（它是「Start 后调用」错误设计的遗迹）；函数只负责设置 `SysProcAttr.Setpgid`。
- Windows（`hookproc_windows.go`）：函数不变（本就无守卫），调用点前移后两个标志才真正生效。
- 测试：`hookproc_unix_test.go`（`//go:build !windows`）新增 Setpgid 前置断言；Windows 既有 flags 测试继续覆盖。

## D2 killHookTree 的自组保护

- Unix：`pgid := Getpgid(child)`；`own, _ := Getpgid(0)`；`pgid == own` → 直接 `cmd.Process.Kill()`（隔离未生效的回归保护；向自己进程组发 SIGKILL = 自杀）；否则 `kill(-pgid, SIGKILL)`。
- Windows 不变（`taskkill /F /T` 按 PID 遍历，不涉组语义）。
- 测试（Unix 构建标签）：起一个**不隔离**的 sleep 子进程，调用 `killHookTree`：测试进程必须存活、子进程终止。缺守卫时该测试会随测试进程一起被杀——判别力内建。

## D3 并发安全缓冲

- `syncBuffer{mu sync.Mutex; b strings.Builder}`，`Write`/`String` 加锁；`runHookCommand` 用它替换裸 `strings.Builder`。
- 保留「宽限到期即返回、放弃残余输出」的等待语义：逃过终止的孤儿仍握管道是已声明的取舍；这里只修竞争。
- 测试：并发写读压力（writer 持续写、reader 循环 `String()`），本地以 `-race` 复跑。

## D4 git 有界等待

- `cmd.WaitDelay = gitWaitDelay`（常量，2s）。ctx 到期 → 默认 Cancel 杀直接子进程 → I/O 最多再等 WaitDelay → 关管道、`Wait` 返回 `ErrWaitDelay`。
- 归一：`errors.Is(err, exec.ErrWaitDelay)` 按超时形态返回（`code = -1`，保留已捕获输出；与杀进程路径一致）。其余非 `ExitError` 路径不变。
- 测试：git alias 制造孙进程持有 stdout（`git -c alias.leak='!sleep N & echo hi' leak`，N 远大于 timeout），断言在 `timeout + gitWaitDelay + 余量` 内返回。若某平台 git-bash 环境造不出该场景，允许平台标记降级并在测试注释写明原因——不得静默跳过。

## D5 锁的身份令牌

- 锁文件格式：`<pid>\n<token>\n`（token 可空/可缺；解析容忍旧格式，先取首个数字为 pid，第二行为 token）。
- `processStartToken(pid) string` 按平台分文件：`processstart_linux.go`（`/proc/<pid>/stat` 第 22 字段 starttime；解析按**最后一个 `)`** 后切分，避免 comm 里的空格/括号）、`processstart_windows.go`（`OpenProcess(PROCESS_QUERY_LIMITED_INFORMATION)` + `GetProcessTimes` CreationTime）、`processstart_other.go`（返回 ""）。任何失败/不可得 → ""（不确定方向）。
- `holderAlive(pid, token) bool`：`!pidAlive(pid)` → false；`token == ""` → true（旧格式/不支持平台：保持现状「挡住」）；`cur := processStartToken(pid)`；`cur == ""` → true；`cur == token`。
- `acquireAblationLock`：解析 pid+token 后改用 `holderAlive`；stale 路径与年龄闸门**原样**（判死 + 够老才回收）。拒绝文案保持 `（pid %d）`。
- 创建锁时写入自身 pid + `processStartToken(os.Getpid())`（空串时写空行）。

## 测试落点

- `hookproc_unix_test.go`（新增，`!windows`）：Setpgid 前置断言、killHookTree 自组保护。
- hooks 相邻测试：helper 前置隔离结构测试、syncBuffer 并发测试；超时路径既有测试保持。
- git 相邻测试（新增或就近）：WaitDelay 有界返回。
- `ablationstore_test.go`：令牌正/反用例；既有用例回归。
- 跨平台编译：`GOOS=linux|darwin|windows go build ./...`（在 core/）。

## 备选方案

（否决了哪些做法 + 为什么）

1. **锁改 OS 文件锁（flock/LockFileEx）整体替换 pid 协议** —— 否决（本轮）：语义最干净（内核在进程死亡时自动释放，无 pid 复用面），但要重写已测试的 O_EXCL/年龄闸门/文案协议，并把句柄生命周期穿过 acquire/release；对「低概率永久活锁」而言收益/风险比不划算。记为后续可选升级。
2. **锁只加「年龄超阈值即回收」** —— 否决：打破规范不变量「年龄只挡、从不触发回收」，运行中的长消融可被误判。
3. **git 只加超时后的主动树杀（Cancel 覆盖）** —— 否决（本轮）：需要给 git 也做进程组隔离与平台分叉，热路径上引入新的自组信号风险；WaitDelay 以 stdlib 语义修掉「挂死」这一实质缺陷，孙进程残余与钩子侧同类取舍。
4. **hook 缓冲改用带锁缓冲并加 WaitDelay** —— 否决：WaitDelay 在无 ctx 的手工超时路径起算语义不同（子进程退出后才起算），解决不了「宽限后读取」的窗口；互斥缓冲直接命中竞争点。
5. **detach 保持 Start 后、只修 killHookTree 自杀** —— 否决：隔离本身（Windows 防 Ctrl-C 穿透/防闪黑框、Unix 组语义）仍全部失效；根因在顺序。
