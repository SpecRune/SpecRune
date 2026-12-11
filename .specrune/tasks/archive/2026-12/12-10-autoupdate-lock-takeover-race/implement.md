# 实施计划：自动升级的锁换成内核文件锁

契约以 `prd.md`（R1–R5）与 `design.md`（D1–D5）为准；本文件只管顺序、验证和回滚。行号写于
规划时（`e498d23e`），动手前按符号名重新定位。

## 开工前检查

- [x] 基线红侧证据：WSL 干净环境下
  `cd core && go test ./internal/cli/ -run 'TestAutoUpdateConcurrentTakeoverOnlyOneWins$' -count=300`，
  记下失败次数（规划时 `e498d23e` 为 47/300）。
- [x] `golangci-lint` 在 PATH 上（`task lint` 缺它即失败）。
- [x] 写 Go 前按 `use-modern-go` 的当前版本指引（`core/go.mod`：`go 1.27`）。规划时已核对适用项：
  `cmp_or`、`errors_is`、`sync_waitgroup_go`；锁内容沿用现有 `encoding/json` 调用，不新增 JSON 代码。
- [x] 读 `design.md`「规范」表里两个目标文件的原文，确认落点没有重复段落。

## 顺序清单

每步结束都要能编译、相关测试全绿，再进下一步。

### S1 先写红（TDD）：两条不依赖新符号的用例

- [x] 改写 `core/internal/cli/autoupdate_test.go` 的 `TestAutoUpdateConcurrentTakeoverOnlyOneWins`
  （`:1001`）为 `TestAutoUpdateConcurrentAcquireOnlyOneWins`：保留「预置一把过期锁文件」的前提
  （内容直接写 JSON 字符串，不再引用 `autoUpdateLockTTL`），8 个 goroutine 并发
  `acquireAutoUpdateLock`，断言只有一个成功；收尾把赢家的锁释放后再断言能立即再次拿到。
  用例注释写明它刻意不覆盖「跨进程」——那一半在下一条。
- [x] 新增 `TestAutoUpdateLockHelperProcess`（辅助进程，写法同
  `core/internal/specrune/snapshot_concurrent_test.go` 的 `TestHelperProcessSnapshotWriter`）：
  环境变量给出项目根时 `acquireAutoUpdateLock`，成功后打印一行并等 stdin 到 EOF。
- [x] 新增 `TestAutoUpdateLockReleasedWhenHolderKilled`：拉起辅助进程并读到它已持锁；
  本进程 `acquireAutoUpdateLock` 必须失败；`Kill` 并 `Wait` 之后本进程调用
  `maybeTriggerAutoUpdate` 必须立即触发升级。这就是 PRD 的真实场景（持锁的 `hook-serve` 被杀）。
- [x] 跑红并留证据：
  - 并发用例在旧实现下按 15% 左右失败（基线数据即可）。
  - 被杀用例在旧实现下**确定性**失败：辅助进程留下的是新鲜锁文件，30 分钟内本进程抢不到。
  `cd core && go test ./internal/cli/ -run 'TestAutoUpdateLockReleasedWhenHolderKilled$' -count=1 -v`。

### S2 实现：内核锁

- [x] `core/internal/cli/autoupdate.go`（按 `design.md`「加锁与释放」「锁文件内容」两段的代码）：
  - `acquireAutoUpdateLock` 改为「打开 → `tryLockAutoUpdateFile` → 写内容」；被占用静默，其他
    错误写一行 `  ! lock: <路径> (<错误>)`，写之前先 `rotateAutoUpdateLog`（这种错误每轮一次，
    不轮转日志就没有上限）。
  - `autoUpdateLock` 只留 `file`；`release` 改为解锁后关闭。
  - 新增 `errAutoUpdateLockBusy`、`tryLockAutoUpdateFile` 接缝、`writeAutoUpdateLockInfo`。
  - 删除 `autoUpdateLockTTL`、`createAutoUpdateLockFile`、`takeOverExpiredAutoUpdateLock`、
    `autoUpdateTakeoverExpired`、`newAutoUpdateLockToken`、`autoUpdateLockExpired`；
    `autoUpdateLockFile` 去掉 `Token`。
  - import：去掉 `crypto/rand`、`encoding/hex`、`io/fs`（先确认文件内别处没在用），加 `cmp`。
- [x] `core/internal/cli/autoupdate_unix.go`：`lockAutoUpdateFile` / `unlockAutoUpdateFile`
  （`syscall.Flock`，`LOCK_EX|LOCK_NB` / `LOCK_UN`；`EWOULDBLOCK` 归一化为 `errAutoUpdateLockBusy`）。
- [x] `core/internal/cli/autoupdate_windows.go`：同名两个函数
  （`windows.LockFileEx` / `UnlockFileEx`，独占 + 立即失败，偏移 `autoUpdateLockOffset = 0x7fffffff`
  处 1 字节；`ERROR_LOCK_VIOLATION` 归一化为 `errAutoUpdateLockBusy`）。
- [x] 验证：S1 两条转绿（Windows 与 WSL 各跑一次）；
  `git grep -n -E "autoUpdateLockTTL|\.takeover|newAutoUpdateLockToken" core/internal/cli` 零命中；
  `cd core && go build ./... && go vet ./internal/cli/`。

### S3 其余用例：改写、删除、补齐

- [x] 改写 `TestAutoUpdateLiveLockBlocksAndExpiredLockIsTakenOver`（`:190`）为
  `TestAutoUpdateLiveLockBlocksAndStaleLockFileDoesNot`：先在本进程内持锁（活锁）并调用
  `maybeTriggerAutoUpdate`，断言不 spawn，然后释放；预置一段「过期」的锁文件内容再触发，断言
  照常 spawn；结尾断言之后能立即再次拿到锁（不再断言「锁文件消失」）。
- [x] `TestAutoUpdateDoesNotSpawnWhenStateCannotBeWritten`（`:685`）：结尾从「锁文件不存在」改为
  「锁可立即再次获取」。
- [x] 删除 `TestAutoUpdateReleaseOnlyRemovesOwnLock`（`:970`）：token 概念消失，所有权由内核保证，
  跨进程互斥已由 S1 的被杀用例覆盖。
- [x] 新增 `TestAutoUpdateLockUnavailableIsLogged`：把 `tryLockAutoUpdateFile` 换成返回任意错误的
  桩（`t.Cleanup` 还原），触发后断言未 spawn、没有状态文件、`auto-update.log` 含 `lock` 与错误文本；
  再把桩换成返回 `errAutoUpdateLockBusy`，断言日志没有这一行。
- [x] 新增 `TestAutoUpdateLockFileRecordsLastHolder`：预置旧内容的锁文件，触发后读回 JSON，
  pid 是 `os.Getpid()`、版本是本次 CLI 版本。
- [x] 新增 `TestAutoUpdateUnlockMakesLockAvailableBeforeClose`：直接调平台函数，解锁之后、句柄
  没关，另一个句柄能拿到锁（`release` 忽略解锁的返回值，范围对不上时只有这条看得见）。
- [x] 新增 `TestAutoUpdateLockFailureLogRotatesWhenOversize`：预置超限日志，加锁失败那一行写进去
  之前先轮转。
- [x] 验证：`cd core && go test ./internal/cli/ -run 'AutoUpdate|HookServe' -count=1`（Windows 与 WSL）。

### S4 压测

`go test` 给一个包的默认超时是 10 分钟，上千次重复一定超时后假红，必须显式给 `-timeout`。

- [x] WSL 干净环境：
  `cd /mnt/c/Users/jiasui/Documents/Repos/SpecRune/core && env -i HOME="$HOME" PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin go test ./internal/cli/ -run 'AutoUpdate' -count=1000 -timeout 180m`。
  `/tmp` 是 2 GB 的 tmpfs，先把 `TMPDIR` 与 `GOTMPDIR` 指到家目录下的临时目录。
- [x] Windows 原生：`cd core && go test ./internal/cli/ -run 'AutoUpdate' -count=200 -timeout 180m`。

### S5 规范

- [x] `.specrune/spec/upgrade-contract.md#auto-update-actions`（`:141-144`）：按 `design.md`
  「规范」表改锁条款；标题与锚点不动。
- [x] `.specrune/spec/guides/logging-guidelines.md#two-output-streams`：`auto-update.log` 一段补
  「加锁失败且不是被占用时写一行」。
- [x] 验证：`specrune specs --check`；
  `cd core && go test -run '^TestSpecCheckGate' -count=1 ./internal/specrune/`。

### S6 收口

- [x] 全量门禁：`cd core && go test ./... -count=1`、`go vet ./...`、`task lint`（Windows 与 WSL；
  Windows 上偶发 `Access is denied` 时单独重跑那个包）。
- [x] `task pr` 的五段在最终代码上分别跑通：lint（Windows、WSL）；Go 全量（两平台 `-count=1`）；
  npm 单测与本机构建（Windows）；插件测试的 opencode / pi / dsh 组在 Windows、DSH 面板 +
  claude + codex 组在 WSL 干净环境（204/204）。两处红都不是本任务引入的：WSL 里整条
  `task pr` 的 `go test ./...` 被一次 9p（`/mnt/c`）请求卡死后终止，同一命令单独跑通；
  Windows 上 `task test` 被 import 目录搬迁的既有偶发 `Access is denied` 打红一次（单独
  重跑即过，12 次重复出现 1 次），DSH 面板测试在 Windows 原生本来就跑不了。
- [x] 逐条核对 `prd.md` 的 Acceptance Criteria 并写验收证据。

## 风险文件

| 文件 | 风险 | 处置 |
|---|---|---|
| `core/internal/cli/autoupdate.go` | 误把锁文件在释放时删掉，或加锁失败路径上漏关句柄 | S3 用「释放后可立即再拿」作断言；`lockUnavailable` 用例覆盖失败路径；`go vet` 查泄漏的句柄 |
| `core/internal/cli/autoupdate_windows.go` | `Overlapped.Offset` 写成锁正文，排障读不了内容 | 偏移是具名常量；`TestAutoUpdateLockFileRecordsLastHolder` 在持锁之外读内容，Windows 上必须真跑 |
| `core/internal/cli/autoupdate_test.go` | 辅助进程被留下成孤儿 | `t.Cleanup` 里 `Kill` + `Wait`；辅助进程 stdin 管道随测试结束关闭 |
| `.specrune/spec/upgrade-contract.md` | 被 `req:` 引用的锚点 | 只改条目文字，标题与 `{#…}` 不动；改完 `specrune specs --check` |

## 回滚点

- 整体一个提交，revert 即回滚；没有持久状态需要迁移。
- S2 是独立的可提交单元：单独 revert 后竞态原样恢复。
- S1、S3 只动测试，随 S2 一起提交才有意义。
