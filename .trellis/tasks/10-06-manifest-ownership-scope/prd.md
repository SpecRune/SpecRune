# 清单归属可追溯 + dry-run 诚实性

## Goal

让清单条目能追溯到本工具的写入来源，并让 uninstall / ablate 的 dry-run 计划
**不把用户自己的文件谎称成本工具生成的文件**。

**不**再声称收敛 unlink 授权面——见下方「前提已失效」。

## 前提已失效（原 PRD 的删除授权论据不成立）

原 PRD 称「一条清单条目 = 一次常驻 unlink 授权，故我们可能有权删除一个本工具
从未写过的用户文件」。2026-10-06 实测，该前提已被现有机制消解：

- `BuildManagedRemovalPlan` 恒设 `RemoveWorkflow: true`（`managedremoval.go:301`），
  `ExecuteManagedRemovalPlan` 据此 `os.RemoveAll(整个 .trellis/)`
  （`managedremoval.go:420-427`）。
- ablate 同理：`applyAblationPlan` 无条件 `os.RemoveAll(.trellis/)`
  （`lifecycle.go:1203-1216`）。

即 `.trellis/` 下任何文件**无论在不在清单都会被整树删掉**，清单条目并未带来
额外删除权。原 PRD 引用的证据「本仓库 5 条 `.trellis/agents/*.md` 清单条目」
也已不存在：清单共 31 条，`.trellis/agents/` 条目 **0 条**，该目录磁盘上无、
git 未跟踪。

盲扫仍然存在的两个真实问题（就是本任务要解决的）：

1. **dry-run 撒谎**：计划把一个用户自建的 `.trellis/notes.md` 列为「将删除」，
   而它是本工具从未生成过的文件。用户读 dry-run 正是为了判断风险。
2. **清单认领来路不明**：条目无法回答「这个文件是我们写的吗」，三向合并与
   orphan 剪枝都缺一个可靠判据。

## 已核实的其余事实

- `InitializeHashes`（`core/internal/trellis/templatehash.go:238`）对 `.trellis/`
  走 `collectHashableFiles`（`:279-300`）递归盲扫，**不问谁写的**；
  平台/根级文件则已走 `TrackedPaths`（`:244-261`），那部分**有**写入来源。
- 盲扫的第二职责（`templatehash.go:235-237` 注释）：`.trellis/` 递归扫描是为了让
  update 的三向合并能识别用户改过的 `workflow.md` / `config.yaml`。
  **收窄扫描源会动到这条链**，故本任务不动它。
- `PruneOrphanManifestKeys`（`core/internal/trellis/manifestprune.go`）已存在，
  剪掉「不是当前版本分发的资产」的清单键。存量不可追溯条目的处置沿用它。

## Requirements

- **R1**：清单条目必须能追溯到本工具的写入来源。判据要有一个明确来源
  （分发资产登记表 / `WriteRecorder` 的 `TrackedPaths` / 两者合并），
  并有守护测试在「出现不可追溯条目」时变红。
- **R2**：uninstall / ablate 的 dry-run 计划必须区分「本工具生成」与
  「碰巧躺在 `.trellis/ 下」。后者不得被呈现为本工具的文件；它仍会被整树删掉
  （这是既有行为，不在本任务改变），但**措辞不许误导**。
- **R3**：存量不可追溯条目沿用 `PruneOrphanManifestKeys` 剪枝，**不得静默保留**；
  剪掉时须有面向用户的说明（现有 `printPrunedManifestKeys` 已负责展示）。
- **R4**：不得回归 update 三向合并精度——`.trellis/` 的递归扫描源保持不动。

## Acceptance Criteria

- [ ] 构造一个躺在 `.trellis/` 下、非本工具写入的文件，守护测试能把它识别为
      **不可追溯**（须实测）
- [ ] 本工具真实写入的模板文件（`workflow.md` / `config.yaml` / 平台技能等）
      全部仍可追溯（回归：不得误判成不可追溯）
- [ ] dry-run 输出里该用户文件**不被**呈现为本工具生成的文件
- [ ] 存量不可追溯条目的剪枝路径有测试覆盖
- [ ] 守护测试在「清单出现不可追溯条目」时红（反向验证：塞一条进去必红）
- [ ] update 三向合并相关测试全过（R4 无回归）
- [ ] `cd core && go test ./... -count=1` 全过、`task lint` 零命中、
      `gofmt -l .` 空、`go vet` 干净

## 明确不做

- **不收窄 `.trellis/` 的递归扫描源**（三向合并基线依赖它，见 R4）
- 不改消融项目锁的 Windows 互斥（属已归档的 `ablation-lock-windows-mutex`）
- 不做 12 处 `.trellis/tasks/` 拼接的全面收敛
- 不动 `.trellis/agents/` 相关的 orphan 差集报告（属已归档的
  `manifest-orphan-detection`；本条是**归属**问题，不是差集问题）
- 不改变「整树删除 `.trellis/`」这一既有行为

## Notes

- 本条在 `.trellis/spec/backend/index.md` 与 `storage-guidelines.md` 的疑似缺陷
  表中都有记录；降级后措辞须同步更新——**删除授权面那一说已经不成立**，
  照抄会让下一个读者以为那里有风险。
- 相关 spec：`storage-guidelines.md`（消融事务与清单契约）、`disk-format.md`
  （模板受管文件与哈希清单的磁盘格式契约）、`quality-guidelines.md`（测试纪律）。
