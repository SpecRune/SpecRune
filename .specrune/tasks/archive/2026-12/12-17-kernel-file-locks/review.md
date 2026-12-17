# Review ledger

## Findings

（无）

## Rounds

### Round 1 — 2026-12-17

Diff: `142ddf7c`（工作树干净，任务目录除外）
Reviewer: main session（inline: weaker freshness）
Candidate: green
Verdict: green
New: none
Verified: none

核对：
- 验收 1：`acquireLockFile` / `processalive_*` / `processstart_*` / `errLockYoung` / 两处 StaleAge 常量已删，`rg` 无残留；`go build ./...` 通过。
- 验收 2：三处锁共用 `core/internal/fslock`（`cli/autoupdate.go`、`specrune/filelock.go` 均调用它）；自动升级锁既有用例全绿。
- 验收 3：`TestAblationLockConcurrentAcquireOnlyOneWins`、`TestAblationLockReleasedWhenHolderKilled`、`TestLockReleasedWhenHolderProcessDies`、`TestAblationLockIgnoresLegacyFile`、`TestSnapshotIndexLockIgnoresLegacyFile` 通过；两平台压测 Windows `-count=50`、WSL `-count=100` 全绿。
- 验收 4：`TestAblationLockBusyThenReleaseAndKeepFile`（文案+不删文件）、`TestSnapshotIndexLockFailsSoftWhenBusy`（3s 预算后返 ErrBusy）、`TestAblationLockRejectsUnsupportedLockError`、`TestSnapshotIndexLockRejectsUnsupportedFs`、自动升级 `! lock:` 用例通过。
- 验收 5：`task lint` 0 issues；`specrune specs --check` 通过；Windows `go test ./... -count=1` 与 WSL 原生副本 `go test ./... -count=1` 全绿（含 `TestSpecCheckGate`）。
- 变异：`TryLockExclusive` 恒返 nil 打红 fslock 与 specrune 四条；`kernelLock.release` 改空操作打红「释放后可重拿」两条。
- 无 Promote（规范已在同一工作提交同步）。
