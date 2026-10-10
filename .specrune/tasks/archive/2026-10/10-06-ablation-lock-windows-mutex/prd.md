# Windows 消融项目锁互斥：pidAlive 恒 false

## Goal

让消融项目锁在 Windows 上真正提供互斥。消融是本工具唯一会**批量移动/删除用户文件**
的操作，而当前 Windows 上两个并发 ablate 可同时进入，后写者覆盖先写者的暂存区。

## 已核实的事实

`pidAlive`（`core/internal/trellis/ablationstore.go:1121`）的 `IsWindows()` 分支
（`:1129-1137`）与非 Windows 分支（`:1138-1143`）用的是**同一个**探针
`proc.Signal(syscall.Signal(0))`。而 Go 在 Windows 上 `os.Process.Signal` 只实现 `Kill`，
其余信号一律返回 `EWINDOWS`——故该探针**永远失败**，函数恒返回 false。

源码注释 `:1130` 写着「Windows 的 FindProcess 对任何 pid 都返回一个句柄，
**必须真正探一次**」——但它选的探针在 Windows 上不可能成功，设计意图未兑现。

后果链条：`pidAlive` 恒 false → `acquireAblationLock`（`:1077`）走到 stale 回收分支，
把任何在用锁删掉重来 → `WithAblationProjectLock`（`:1068`）在 Windows 上形同虚设。

当前 `ablationstore_test.go` 的 `TestPidAliveDetectsLiveProcess` /
`TestAblationLockRefusesLiveHolder` 在 Windows 上 `t.Skip`，**该平台无覆盖**。

## Requirements

- **R1**：`pidAlive` 的 Windows 分支改用能在 Windows 上真正探测存活的手段
  （`OpenProcess` + `GetExitCodeProcess`，或 job object 句柄）。
  **不要**继续用 `Signal(0)`。
- **R2**：stale 回收另加一道「锁文件年龄」兜底——即使存活探测再次失效，
  也不直接允许并发进入。
- **R3**：解除上述两条测试的 Windows `t.Skip`，让该平台有真实覆盖。
- **R4**：修法须三平台行为一致（Linux/macOS 的 `Signal(0)` 路径保持可用）。

## Acceptance Criteria

- [ ] Windows 上 `pidAlive` 对**自身** pid 返回 true（实测，非推断）
- [ ] Windows 上活着的持锁者能挡下第二个操作（`acquireAblationLock` 返错而非删锁）
- [ ] `TestPidAliveDetectsLiveProcess` / `TestAblationLockRefusesLiveHolder`
      在 Windows 上**不再 skip**
- [ ] 反向验证：把 R1 的探测改回 `Signal(0)`，用例必红
- [ ] `cd core && go test ./... -count=1` 全过、`task lint` 零命中、
      `gofmt -l .` 空、`go vet` 干净

## 明确不做

- 不改消融的指纹体系与事务协议（`ablationstore.go:60-64`、`:172-177` 的设计论证）
- 不重构锁机制的整体形状——只修探测手段与兜底
- 不修 `InitializeHashes` 的清单归属问题（属 `manifest-ownership-scope` 任务）

## Notes

- 本条已记入 `.trellis/spec/backend/index.md` 的「本仓记录在案的疑似缺陷」表，
  修复后应更新该表指向。
- 证据行号以任务创建时的工作区为准，动手前重新 `rg` 核一遍——
  `spec/index.md` 第一节要求「从前一轮继承的引用假定已陈旧」。
- 相关 spec：`storage-guidelines.md`（消融事务状态、指纹与项目锁的契约）。