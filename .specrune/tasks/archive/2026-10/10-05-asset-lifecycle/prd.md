# 资产生命周期：孤儿清理与 update 差集可见

父任务 `10-05-closed-loop-fixes` 的 C2（与 C1 无依赖）。

## Goal

用**已存在但从未被使用**的 `MigrationSafeFileDelete` 机制，清掉 `specrune-channel`
孤儿 skill —— 让所有装过 v0.1.2 前版本的仓库在下次 `specrune update` 时自愈，
而不只是修好 SpecRune 自己这一个仓库。

## 调研结论（决定了设计，与最初设想不同）

初版计划是「手删 6 个文件 + 手改 `.template-hashes.json`」。查证后**否决**：

| 事实 | 位置 |
|---|---|
| `MigrationSafeFileDelete` 枚举已声明，语义为「按哈希白名单删除已废弃文件，**不需要 `--migrate`**」 | `manifestprune.go:132-137` |
| 分类 / 展示 / 执行**已完整接线** | `lifecycle.go:162` → `:169` → `:312` |
| 安全性由内容哈希白名单保证，用户改过的文件自动留下（`skip-modified`） | `updater.go:593-608` |
| 删除时连带摘清单键、清空目录 | `updater.go:625-626` `RemoveHash` + `CleanupEmptyDirs` |
| 清单里的孤儿键会被自动剪掉 | `PruneOrphanManifestKeys`，`manifestprune.go:45` |
| 但 `AllMigrations()` 里**一条 safe-file-delete 都没有** | `manifestprune.go:166-220` |

**这正是为 channel 这种情况设计的工具，从未被使用过。** 手删文件只能修好本仓库；
加迁移条目能修好每一个存量仓库 —— 这是修法与 workaround 的区别。

### 孤儿现状（已用 Go 的 `ComputeHash` 权威核验）

6 个文件的内容哈希与 `.template-hashes.json` 记录**逐条 MATCH**，即从未被用户改动，
是纯孤儿，可安全自动删除。

> 附记：PowerShell 手工算的 SHA256 全部 DIFF，是换行/BOM 处理差异所致。
> 涉及 `ComputeHash` 的判断一律以 Go 为准，不要用 PowerShell 复算。

## Requirements

### R1 加 safe-file-delete 迁移条目

覆盖**两个路径根**，因为存量用户可能停在 0.1.1 之前（`.pi/skills` → `.agents/skills`
的 rename-dir 迁移需要 `--migrate`，没跑过的用户文件仍在 `.pi/skills/`）：

- `.agents/skills/specrune-channel/` 的 6 个文件
- `.pi/skills/specrune-channel/` 的 6 个文件（同一批哈希）

`AllowedHashes` 用上面核验出的 6 个哈希。

### R2 不提升 `ScaffoldVersion`

理由沿用 `AllMigrations` 的既有注释：抬高会让新 init 的项目版本高于二进制，
触发「安装版本高于工具」的降级闸门。safe-file-delete 由哈希保证安全，
本就不属于需要版本闸门的破坏性变更。

### R3 规格先行

`docs/需求规格.md` 新增 §37（现有最大 §36），并**补上 v0.1.2 存量交代的漏账**：
`docs/需求规格.md:12` 只提了 `.trellis/workflow/agents/`，没提 `.agents/skills/`。

## Acceptance Criteria

- [ ] `AllMigrations()` 含 12 条 safe-file-delete 条目，`Version` 为 `0.1.2`
- [ ] 本仓库跑 `specrune update --dry-run` 后，`.agents/skills/specrune-channel/`
      6 个文件全部被分类为 `delete`（不是 `skip-modified`）
- [ ] 实跑 `specrune update` 后：6 个文件消失、`specrune-channel/` 与
      `references/` 空目录消失、`.template-hashes.json` 里 6 条 channel 键消失
- [ ] **反向验证**：把某个 channel 文件内容改一个字后，它被分类为 `skip-modified`
      且**不被删除**（哈希白名单真的在保护用户改动）
- [ ] `go build ./...` 与 `go test ./...` 全绿
- [ ] `docs/需求规格.md` §37 存在，且 v0.1.2 存量交代补上了 `.agents/skills/`
- [ ] `ScaffoldVersion` 未被改动

## Notes

- **不做**：不给 `AnalyzeChanges` 加差集报告。原判据「`updater.go:79-83` 只遍历
  `templates`」经查**不成立** —— `PruneOrphanManifestKeys` 已经覆盖了「清单有、
  模板集没有」这个差集并自动剪除。上一轮那个结论是基于「`manifestprune.go` 不存在」
  的误判，而它其实存在（第一份研究报告里我读到的是「它里面搜不到 channel」，
  被我记成了「没有这个文件」）。
- 本任务只动迁移清单与规格，不改 `updater.go` 的删除逻辑本身
- 「装过旧版本的仓库如何被覆盖」超出单仓库可验证范围，以 AC 的反向验证为准