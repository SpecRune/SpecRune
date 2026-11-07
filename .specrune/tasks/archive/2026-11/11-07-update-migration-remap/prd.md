# update 迁移批处理路径重映射与元数据清理

## Goal

修复迁移批处理里「祖先 rename-dir 先搬、后代 rename 后改」导致的 ENOENT 中断；删除已无调用方的迁移元数据 API；在「无事可做」出口明确提示未处理的迁移冲突。

## Confirmed Facts

- `SortMigrationsForExecution` 先执行 rename-dir，再执行文件级迁移；`ExecuteMigrations` 不重写后续项的路径。
- `CollectOrphanedMigrations` 会把 `.pi/skills → .agents/skills`（v0.1.1）与 `.pi/skills/specrune-continue → .pi/skills/specrune-next`（v0.7.5）放进同一批；目录先搬后，文件项仍按旧路径执行 `os.Rename`，报 ENOENT 并中断整条 update。commit `8aa4395` 的两个新测试就是此现场。
- `MigrationMetadataFor` / `RecommendMigrate` 在生产代码已无调用方，仅测试引用。
- `hasPendingMigrations` 不计 `Conflict`；只剩冲突时 update 会走「无需改动任何文件」出口并推进版本戳。

## Requirements

- `ExecuteMigrations` 在执行 rename-dir 后，把后续 Auto / Confirm 项的 `From` / `To` 按已搬目录前缀重映射；链式重映射按执行顺序生效。
- rename-dir 走「删源保目标」分支时不产生重映射；后续项源已不存在时按跳过处理，不中断 update。
- 删除 `MigrationMetadataFor`、`MigrationMetadata`、`RecommendMigrate` 与 `MigrationGuide`（无其他调用方），同步改测试与注释。
- `cmdUpdate` 的「无事可做」出口若存在 `classified.Conflict`，打印「仍有迁移冲突需手工处理」提示。

## Acceptance Criteria

- [x] 单元测试覆盖 rename-dir + 后代 rename 同批执行，最终落点在新根下。
- [x] CLI 测试覆盖 `.pi/skills` 存量 + 0.7.5 改名同批执行不再报错，旧根消失，目标落在 `.agents/skills`。
- [x] `MigrationMetadataFor` / `RecommendMigrate` 不再存在，相关测试改为断言 `MigrationsForVersion` 的行为。
- [x] 仅有冲突迁移时，退出输出包含「仍有迁移冲突需手工处理」。
- [x] `go test ./internal/cli ./internal/specrune`、`go vet ./...`、`golangci-lint run ./...` 通过。

## Out of Scope

- 不改迁移分类算法与具体迁移条目。
- 不改变版本戳推进语义（冲突场景仍推进，仅增加提示）。
- 不新增 `--no-migrate` 等逃生口。

## Open Questions

- 无。
