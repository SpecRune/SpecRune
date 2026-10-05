# 清单只登记本工具写入的文件，收敛 unlink 授权面

## Goal

让一条清单条目不再等于「对任意磁盘文件持有删除授权」。当前 `InitializeHashes`
把 `.trellis/` 下**任何**存在的文件登记成受管，而清单条目是 `uninstall`
逐条 unlink 的依据——于是我们可能有权删一个本工具从未写过的用户文件。

## 已核实的事实

`InitializeHashes`（`core/internal/trellis/templatehash.go:238`）对 `.trellis/`
递归扫描（`collectHashableFiles`）、**不问「谁写的」**；而 `hashExcludePatterns`
（`:210-220`）不含 agents 目录，且 `lifecycle_test.go` 显式断言它为 `false`。

实测后果：本仓库那 5 条 `.trellis/agents/*.md` 清单条目即由此而来，
`git log --all` 全 ref 扫过**无任何 commit 碰过它们**——它们是「碰巧躺在
`.trellis/` 下」被登记的，不是本工具写的。

放大器：一条清单条目 = 一次常驻 unlink 授权（`BuildManagedRemovalPlan` 按清单
逐条 unlink）。本条已记入 `storage-guidelines.md` 的「疑似缺陷」小节。

## Requirements

- **R1**：`InitializeHashes` 只登记**本工具写入**的文件。具体手段（收窄扫描来源 /
  按平台模板集派生 / 显式声明受管前缀）由 design 决定，但判据是
  「这个文件是我们写的吗」，不是「它躺在受管目录下吗」。
- **R2**：已存在的误登记条目（存量项目的脏清单）要有明确处置路径——
  报告、清理、或两者，**不得静默保留**。
- **R3**：不得因此让 `uninstall` 漏删本工具**确实**写入的文件——
  R1 收窄后，真受管文件的授权必须仍然完整。
- **R4**：加守护测试：清单条目必须能追溯到本工具的写入来源。

## Acceptance Criteria

- [ ] 构造「一个躺在 `.trellis/` 下、但非本工具写入」的文件，
      `InitializeHashes` **不**把它登记进清单（须实测）
- [ ] 本工具真实写入的模板文件**仍然**全部登记（回归：不得漏）
- [ ] 存量脏条目的处置路径有测试覆盖
- [ ] 守护测试会在「清单出现不可追溯条目」时红
- [ ] `cd core && go test ./... -count=1` 全过、`task lint` 零命中、
      `gofmt -l .` 空、`specrune spec check` 过

## 明确不做

- 不改消融项目锁的 Windows 互斥（属 `ablation-lock-windows-mutex` 任务）
- 不做 12 处 `.trellis/tasks/` 拼接的全面收敛
- 不动 `.trellis/agents/` 相关的清单逻辑（属已归档的 `manifest-orphan-detection`
  任务的差集报告，本条是**归属**问题，不是差集问题）

## Notes

- 本条已记入 `storage-guidelines.md` 与 `index.md` 的疑似缺陷表，
  修复后应更新该表指向。
- 证据行号以任务创建时为准，动手前重新 `rg` 核一遍。
- 相关 spec：`storage-guidelines.md`（消融事务与项目锁）、`disk-format.md`
  （模板受管文件与哈希清单的磁盘格式契约）。