# 修复 hook 进程管理：隔离时序与超时清理

## 目标

修复进程管理五处缺陷：

1. `detachHookProcess` 在 `cmd.Start()` **之后**调用——SysProcAttr 只在 Start 时被读取，隔离实际从未生效（Windows 的 `CREATE_NEW_PROCESS_GROUP`/`CREATE_NO_WINDOW`、Unix 的 `Setpgid` 全是死设置）；
2. 连带后果（Unix）：钩子留在本进程的进程组里，超时 `killHookTree` 对 `-pgid` 发 SIGKILL 会**杀掉 specrune 自己**；
3. `runHookCommand` 超时宽限到期后读 `strings.Builder`，此时 os/exec 的复制协程可能仍在写（孙进程握着管道）——数据竞争；
4. `RunGitFull` 超时只杀直接子进程；孙进程（凭据助手等）握着继承管道时 `cmd.Run()` 在超时之后继续挂起；
5. 消融项目锁只按 pid 判存活：持锁者崩溃后 pid 被系统回收给无关进程时，锁被**永久**判成在用（规范点名的「最坏失败方向」）。

## 确认事实（2026-10-10 审计 + 2026-10-11 复核）

- `core/internal/trellis/hooks.go:104-107`：`cmd.Start()` 之后才 `detachHookProcess(cmd)`；`hookproc_unix.go:15-17` 的 `if cmd.Process == nil { return }` 守卫使「Start 前调用」变成 no-op（修复时必须同步去掉）；`hookproc_windows.go:21-32` 无守卫但同样太晚。
- `hookproc_unix.go:28-39` `killHookTree`：隔离未生效时 `Getpgid(子进程)` 返回**本进程组**，`kill(-pgid, SIGKILL)` 即自杀（机制由代码路径确定）。
- `hooks.go:100-124`：`outBuf/errBuf` 是 `strings.Builder`；超时 + 5s 宽限后直接 `String()`，而 `go func(){ done <- cmd.Wait() }()` 的复制协程可能仍在写 → 竞争。
- `git.go:39-66`：`exec.CommandContext` + `cmd.Run()`，未设 `WaitDelay`；ctx 到期只杀直接子进程。
- `ablationstore.go:1079-1127`：`holderPid > 0 && pidAlive(holderPid)` → 直接返错；年龄闸门（:1112-1122）只在「判死」方向可达。`processalive_windows.go` 的长注释与 `storage-guidelines.md:51-55` 都把「判活→直接返错→永久活锁」列为最坏失败方向。
- 规范锚点：`storage-guidelines.md` {#ablation-lock}（:39-73：探测按平台分文件、失败方向不对称、年龄只挡不触发、Windows 必须有真覆盖）；`architecture.md`（父子同生共死、不做 detached）。

## 需求

1. 隔离必须在 `Start` **之前**设置：`runHookCommand` 先构造（含 detach）再 Start；Unix 侧去掉 `cmd.Process == nil` 守卫。抽可测试接缝：helper（如 `prepareHookCmd`）单点完成「构造 + 设 Dir/Env + detach」，测试在 Start 前断言 SysProcAttr（Windows：两个标志；Unix：Setpgid）。
2. `killHookTree` 不得向**自己所在进程组**发信号：子进程 pgid 与本进程 pgid（`Getpgid(0)`）相等（隔离未生效的回归保护）时退回 `cmd.Process.Kill()`，绝不 `kill(-ownPGID)`。
3. 钩子输出缓冲改为并发安全（互斥保护的 writer）：宽限后的读取不再与复制协程竞争；超时/警告文案与既有行为不变。
4. `RunGitFull` 设 `cmd.WaitDelay`：ctx 到期杀掉直接子进程后 I/O 等待有界；`ErrWaitDelay` 按超时语义归一（不得挂起、不得升级为 panic），调用方按既有「code != 0」约定判失败。
5. 消融锁：锁文件记录 `pid + 进程身份令牌`（启动时刻指纹）；存活判定 = pid 存活 **且** 令牌一致。令牌不可得（旧格式/不支持平台）时按「不确定 → 挡住」保持现状。回收 stale 的两条要件（判死 + 年龄够老）不变。令牌按平台分文件：linux `/proc/<pid>/stat` starttime、windows `GetProcessTimes` CreationTime、其它平台返回空串。
6. 测试：五处各有回归测试；现有套件不回归；跨平台编译检查（`GOOS=linux`、`GOOS=darwin`、`GOOS=windows` 的 `go build ./...`）。

## 验收标准（可复核）

- [ ] Windows 既有 `TestDetachHookProcessCreationFlags` 继续通过；新增 Unix 构建标签测试：Start 前调用 detach 即设置 `Setpgid`（锁住守卫移除）。
- [ ] 新增「Start 前隔离已就位」的结构测试：helper 返回的 cmd 在 `Process == nil` 时 SysProcAttr 已按平台设置；`runHookCommand` 使用该 helper（顺序由单点保证）。
- [ ] Unix 构建标签测试：对**未隔离**（与本进程同组）的子进程调用 `killHookTree`，测试进程存活、子进程被终止（缺守卫时该测试会自杀，判别力即在此）。
- [ ] 新增并发缓冲测试：writer 协程持续写入 + 循环读取 String()，断言不 panic、内容完整；本地以 `-race` 复跑（zig cc 配方）。
- [ ] 新增 git 超时测试：制造「孙进程持有 stdout」场景（平台适配，如 git alias `!sleep N & echo`），`RunGitFull` 必须在 `timeout + WaitDelay + 余量` 内返回且不挂死；返回码/错误按归一约定断言。
- [ ] 新增锁测试：① 当前 pid + 正确令牌 → 拒绝（「已有另一个消融操作在进行中」）；② 当前 pid + 错误令牌 → 平台有令牌时走 stale 路径（错误含「阈值/不足」且**不含**「在进行中」），无令牌平台按旧语义拒绝；③ 既有 malformed/stale/释放用例全过。
- [ ] `cd core && go test ./...` 全绿；`golangci-lint run ./...` 0 issue；三个 GOOS 的 `go build ./...` 通过。
- [ ] 规范同步（收尾时做）：{#ablation-lock} 增补「身份令牌」条目（判活 = pid 存活且身份一致；不确定 → 挡住）。

## 不在范围

- 用 OS 级文件锁（flock/LockFileEx）整体替换 pid 文件协议（备选方案，见 design）
- 钩子的进程树**隔离边界**（setsid 逃逸者仍是已声明的取舍）
- git 孙进程的主动树杀（只保证有界等待）

## 开放问题

（无）
