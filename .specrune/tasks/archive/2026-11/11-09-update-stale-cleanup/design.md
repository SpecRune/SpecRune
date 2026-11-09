# 设计：update 清理历史改名、退役与 unknown 版本残留

## 变更边界

- 行为改动集中在 `core/internal/specrune/updater.go`、`core/internal/specrune/manifestprune.go` 与 `core/internal/cli/lifecycle.go`。
- 不把宿主插件文件重新纳入 CLI 管理；只清理 `AllMigrations()` 已登记的历史路径。
- 不删除用户改过的旧副本；这类路径持续以 Conflict 报告。

## 1. 迁移重试

### 现状

`CollectOrphanedMigrations` 只在目标不存在时补跑；目标一旦被模板写出或插件写出，源就永久不可见。

### 目标

每次 update 都检查全部历史 rename / rename-dir / delete 迁移的源；源还在就进入分类。

### 实现

- `CollectOrphanedMigrations` 去掉「目标不存在」条件，只要求：
  - `From != ""`；
  - 源仍存在；
  - 类型是 `MigrationRename`、`MigrationRenameDir` 或 `MigrationDelete`（`safe-file-delete` 不进版本区间，保持现状）；
  - 尚未在 `pending` 里。
- `ClassifiedMigrations` 新增 `DropSource []MigrationItem`：目标已存在，源是未改动的旧副本，执行时只删源，不碰目标。
- **删除安全只由源决定**：`MigrationRename` 的源必须是普通文件且哈希校验为未改动；
  `MigrationRenameDir` 的源必须通过 `dirSafeToReplace`（目录里只有模板文件或清单记过且
  未改动的文件，且不含扫描器会跳过的符号链接、特殊文件与备份排除目录）。任一条不满足
  → `Conflict`，保留源并每轮报告。
- **目标内容永不触碰**，只在受管目标上额外要求可识别为当前模板，防止把用户改过的目标
  当成模板升级：
  - 受管目标（`.agents` / `.specrune`）：`MigrationRename` 要求逐字节等于当前模板；
    `MigrationRenameDir` 要求等于当前模板或清单记过且未改动。不满足 → `Conflict`（不替
    用户二选一），`DropSource` 也不会写目标。
  - 非受管历史宿主根（`.opencode` / `.pi` / `.claude`）：目标文件/目录已不由 CLI 分发，
    模板集里没有它们，无法判定「改没改」；不判定目标内容，保留即可。
- `ClassifyMigrations`：
  - `MigrationRename`：
    - 目标不存在：保持现有 Auto / Confirm。
    - 目标存在：源是普通文件且未改动，且受管目标等于当前模板或目标非受管 → `DropSource`；
      否则 `Conflict`。
  - `MigrationRenameDir`：
    - 目标存在：源可安全丢弃，且受管目标等于当前模板/清单未改动或目标非受管 → `DropSource`；
      否则 `Conflict`。
    - 目标不存在：保持现有 Auto / Skip。
  - `MigrationDelete`：保持现有 Auto / Confirm。
- `ExecuteMigrations` 先处理 `DropSource`：`os.RemoveAll` 源，删除清单里源前缀下的键，`CleanupEmptyDirs`，返回 `Dropped` 计数。
- CLI：
  - `printMigrationSummary` 增加「将清理旧副本（目标已存在）」。
  - `printMigrationResult` 增加「清理旧副本 N」。
  - `hasPendingMigrations` 计入 `DropSource`。

## 2. bootstrap 改名

- `specrune-spec-bootstrap` 的迁移从 `MigrationRename` 改为 `MigrationRenameDir`。
- 登记三个安装落位：
  - `.agents/skills/specrune-spec-bootstrap` → `.agents/skills/specrune-setup`
  - `.pi/skills/specrune-spec-bootstrap` → `.pi/skills/specrune-setup`
  - `.claude/skills/specrune-spec-bootstrap` → `.claude/skills/specrune-setup`
- 现有技能目录改名统一改成 `MigrationRenameDir`：check → review、continue → next（`.agents` / `.pi` / `.claude`）。
- 补 `.claude/skills/specrune-check` → `.claude/skills/specrune-review`。
- 命令文件改名保持 `MigrationRename`；目标已存在时由 `DropSource` 清理旧文件。

## 3. 退役技能清理根

- `channelSkillRoots` 扩为 `.agents/skills`、`.claude/skills`、`.pi/skills`，同时服务 `specrune-channel` 与退役技能登记簿。
- 更新 `TestChannelSkillDeleteEntriesAreWellFormed` 与 `TestRetiredSkillDeletesKeepPublishedShape` 的根数、路径顺序与期望条目。
- 新增 `TestRetiredSkillDeletesCoverClaudeRoot`：`.claude/skills/specrune-start/SKILL.md` 原样写入 → delete；改一字 → skip-modified。

## 4. unknown 版本

- `cmdUpdate` 不再用 `projectVersion != "unknown"` 跳过 `CollectOrphanedMigrations`。
- `MigrationsForVersion("unknown", ...)` 仍返回空；只靠 `CollectOrphanedMigrations` 检查源。
- 版本未知时打印一行警告：`.version` 缺失，跳过版本区间迁移，但仍检查历史迁移源。

## 5. 测试

- `TestCollectOrphanedMigrationsIncludesSourceWhenTargetExists`：源与目标同时存在，仍返回该迁移。
- `TestClassifyRenameTargetExistsDropsUnmodifiedSource`：目标当前模板、源未改动 → DropSource。
- `TestClassifyRenameTargetExistsKeepsModifiedSource`：源改过 → Conflict。
- `TestUpdateCleansBootstrapAfterRename`：端到端，三个根各一份旧 bootstrap + 新 setup → update 后旧目录消失、新目录保留。
- `TestUpdateUnknownVersionChecksOrphanedMigrations`：`.version` 缺失，旧源存在 → 被清理或报告。
- `TestSkillRenameCoversAllInstallRoots`：对每个 live 技能改名，断言 `.agents` / `.pi` / `.claude` 三个根都有条目。这个测试直接钉 K9，并覆盖 bootstrap 遗漏。
- 更新现有 `TestUpdateReportsMigrationConflictAtNoopExit` 的预期：冲突现在每轮都会重新出现，不再只出现一次。

## 6. 验收命令

```bash
cd core
gofmt -w ./internal
go test ./...
go vet ./...
cd ..
./bin/specrune.exe specs --check
```
