# update 默认应用路径迁移

## Goal

`specrune update` 默认执行待处理路径迁移，移除 `--migrate` 必需参数；保留确认、备份、逐项选择与 dry-run 语义，更新帮助、测试和规格。

## Confirmed Facts

- 当前迁移只在 `--migrate` 下执行；破坏性版本无该旗标时直接报错退出，要求用户重跑（`core/internal/cli/lifecycle.go:308-340`）。
- 迁移项逐条询问，选项为备份执行 / 直接执行 / 跳过；非交互回落备份执行（`core/internal/cli/lifecycle.go:427-452`）。
- `safe-file-delete` 不需要 `--migrate`，由哈希白名单控制。
- 帮助与测试中仍有 `--migrate` 文案（`core/internal/cli/cli.go:313`、`core/internal/cli/lifecycle.go:82/90`、`core/internal/cli/help_test.go:321`）。
- `--migrate` 不在 `parseArgs` 的布尔名单时，也会被解析成布尔值；因此移除后传入不会报错，可作为废弃 no-op。

## Requirements

- `update` 始终把待处理迁移纳入计划并执行；不再要求或提示 `--migrate`。
- 保留现有安全语义：总确认、逐项三选一、非交互备份执行、`--force` / `--skip-all`、`--dry-run`。
- 移除破坏性版本的硬闸门报错；破坏性版本同样在确认后继续。
- `--migrate` 不再出现在帮助中；传入时按废弃 no-op 处理，行为与省略一致。
- 更新 prompt 文案、根帮助、update 帮助、测试与相关规格。

## Acceptance Criteria

- [x] 未传 `--migrate` 时，`update` 会分类并执行待处理迁移，项目不再残留旧路径。
- [x] 破坏性版本升级不再报「必须加 --migrate」，而是在确认后继续。
- [x] `update --dry-run` 仍只展示迁移计划，不写盘、不建备份。
- [x] 交互式逐项选择、非交互备份执行、`--force` / `--skip-all` 行为保持不变。
- [x] 帮助中不再出现 `update --migrate`；传入 `--migrate` 不报错且行为与省略一致。

## Verification

- `go test ./internal/cli -run 'Test(UpdateAppliesPendingMigrationsWithoutFlag|UpdateDryRunShowsPendingMigrationsWithoutWriting|UpdateMigrationNonInteractiveFallsBackToBackup|UpdateAcceptsDeprecatedMigrateFlag|UpdateMigrationBatchFlagsPreserveSemantics|HelpOmitsMigrateFlag)$' -count=1` → 8 passed。
- `specrune-check`：`go test ./internal/cli ./internal/specrune -count=1` → 1565 passed；`go vet ./...`、`golangci-lint run ./...` 通过。

## Deliverables

- `core/internal/cli/lifecycle.go` / `prompt.go`：默认迁移与文案。
- `core/internal/cli/cli.go` / `help_test.go`：帮助与测试。
- `.specrune/spec/scope.md` / `.specrune/spec/cli-commands.md`：规格同步。

## Out of Scope

- 不改 `skills migrate` 子命令。
- 不新增 `--no-migrate` 逃生口（如后续需要单独决定）。
- 不改迁移分类算法与具体迁移条目。

## Open Questions

- 无。
