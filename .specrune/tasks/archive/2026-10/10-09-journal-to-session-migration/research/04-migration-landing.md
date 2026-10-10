# 迁移落点候选

## 0. 先澄清：`upgrade.go` 不是 `update`

- `core/internal/cli/upgrade.go:83` `cmdUpgrade` 是**二进制自更新**（GitHub Release
  下载 + 校验 + rename 链替换，`upgrade.go:102-158`）。
- `update` 命令的流程在 `core/internal/cli/lifecycle.go:181` `cmdUpdate`。
- 分发点：`core/internal/cli/cli.go:125-128`（`update`→`cmdUpdate`，`upgrade`→`cmdUpgrade`）。

## 1. 现有迁移机制的语义与限制

定义在 `core/internal/trellis/manifestprune.go`：

- `MigrationKind`：`manifestprune.go:249-265`
  - `MigrationRename` / `MigrationRenameDir` / `MigrationDelete` / `MigrationSafeFileDelete`。
- `MigrationItem`：`manifestprune.go:267-282`。字段：`Type/From/To/Version/Description/
  Reason/AllowedHashes`。**只是「路径从 A 到 B / 删 A」的静态条目**，没有内容生成能力。
- `AllMigrations`：`manifestprune.go:293-350`（当前 7 条 rename + 12 条 safe-file-delete）。
- `ProtectedPaths`：`manifestprune.go:402-408` = `workspace` / `tasks` / `spec` /
  `.developer` / `.current-task`；`IsProtectedPath` 411-418。
  **注意：`.trellis/sessions` 不在其中**（见 §5 已知缺口）。
- `ChannelSkillDeletes` / `channelSkillFiles`：`manifestprune.go:352-396`（safe-file-delete
  逐文件列，不递归目录）。

分类与执行在 `core/internal/trellis/updater.go`：

- `ClassifyMigrations`：`updater.go:536-607`
  - `MigrationSafeFileDelete` 直接跳过（540-542），单独处理。
  - `From` 是受保护路径 → `Skip`（543-547）。
  - `To` 是受保护路径且类型非 rename/rename-dir → `Skip`（548-554）。
  - `From` 不存在 → `Skip`（556-560）。
  - `MigrationRename`：目标已存在且无法安全替换 → `Conflict`；源被改过 → `Confirm`；
    否则 `Auto`（563-577）。
  - `MigrationRenameDir`：目标已存在时按安全替换判定；目标不存在时**必须清单里记过该
    目录**（`dirHasManifestEntries`，592-595）才 `Auto`，否则 `Skip`——防止搬走用户目录。
  - `MigrationDelete`：被改过 → `Confirm`，否则 `Auto`（598-603）。
- `SortMigrationsForExecution`：`updater.go:665-684`（深目录先，目录级先于文件级）。
- `ClassifySafeFileDeletes`：`updater.go:697-741`。安全性由**内容哈希白名单**保证；
  受保护路径 → `skip-protected`（715-718）；`update.skip` → `skip-update-skip`（719-722）。
- `ExecuteMigrations`：`updater.go:762-816`；`applyRename` 818-846；`applyRenameDir` 848+。
- `MigrationsForVersion(from,to)`：`updater.go:1129-1160`，按 `Version ∈ (from,to]` 取，
  显式排除 safe-file-delete（1148-1150）。
- `CollectOrphanedMigrations`：`updater.go:1166-1196`，只收 rename/rename-dir，
  条件「源在、目标不在」。
- `MigrationMetadataFor`：`updater.go:1202+`，非空即 `Breaking:true, RecommendMigrate:true`。

**限制结论（对迁移 journal→记录 的直接含义）：**
- 机制只做**静态路径 rename/delete**，不能把 1 个 journal 文件展开成 N 个记录文件，
  不能合成 ID/时间。journal→记录是「解析 + 生成 + 写多文件」，**不匹配** `MigrationItem`
  的模型。
- rename-dir 需要清单条目佐证；rename 对被改文件走 `Confirm`。
- safe-file-delete 需要**已知历史内容的哈希**，journal 是用户自由文本，不适合。

## 2. `update` 命令流程（挂载点参考）

`core/internal/cli/lifecycle.go:181` `cmdUpdate`，相关阶段：

- 清单自愈 `PruneOrphanManifestKeys`：`lifecycle.go:231`。
- 模板集合 / `update.skip`：`lifecycle.go:258-260`。
- safe-file-delete 分类（总是做，不需 `--migrate`）：`lifecycle.go:262-274`。
- pending 迁移：`lifecycle.go:281-311`（`MigrationsForVersion` + `CollectOrphanedMigrations`，
  `ClassifyMigrations`，破坏性硬闸门要求 `--migrate`）。
- 增加 `.gitattributes` 规则（增量，先于「无事可做」提前返回）：`lifecycle.go:324-330`。
- 备份：`lifecycle.go:379` `CreateBackup`。
- 执行迁移：`lifecycle.go:389-414` `ExecuteMigrations`。
- 执行 safe deletes：`lifecycle.go:416-422`。
- 模板写入：`lifecycle.go:428+`；版本戳：`lifecycle.go:501` `WriteInstalledVersion`。

## 3. `import` 流程（挂载点参考）

`core/internal/cli/import_flow.go:87` `cmdImport`：

- 幂等补缺、**明说不做规范化**（注释 `import_flow.go:15-20`）。
- 备份 `CreateFullBackup`：`import_flow.go:173`。
- `importEnsureDirs`：`import_flow.go:186` / 定义 300-318。
- `.gitignore` 行级合并：`import_flow.go:187` / 定义 323-354。
- `EnsureGitattributes`：`import_flow.go:188-194`。
- `.developer`：`import_flow.go:195-216`。
- 老装配清理 + 装配：`import_flow.go:221-239`。
- restore 反向流程：`import_flow.go:394-504`（文件级回拷，不删备份后新增的文件）。

## 4. 一次性迁移的既有先例

- `migrateLegacyWorkspaceIndex`：`core/internal/trellis/scaffold.go:628-671`。
  一次性动作：补 `.gitignore` 规则 + `git ls-files` 判跟踪 + `git rm --cached`；
  非 git 仓库静默跳过。这是「一次性迁移」而非 `update` 迁移清单的现成先例。
- 规则常量 `legacyWorkspaceIndexRules`：`scaffold.go:624-626`。

## 5. 已知缺口（PRD R7）

- `.trellis/sessions/` 不在 `ProtectedPaths`（`manifestprune.go:402-408`），也不在
  `hashExcludePatterns`（`templatehash.go:199-211`，该列表含 `workspace/`/`tasks/`/
  `.specrune/`/`.runtime/` 但无 `sessions/`）。
- 因此 `collectUndistributed`（`updater.go:183-215`，判据 `IsProtectedPath`/`ShouldExcludeFromHash`
  在第 203 行）会把已跟踪的 `.trellis/sessions/*.md` 当成「不再分发」的孤儿上报。
- 本仓 `.trellis/sessions/` 已被 git 跟踪（现 3 个文件），故该缺口真实存在。

## 6. ops.go

- `core/internal/trellis/ops.go:520-524` 只有注释：会话记录读写集中在 session.go/timeline.go；
  `AppendJournal` 已删除。ops.go **不承载**迁移机制。
