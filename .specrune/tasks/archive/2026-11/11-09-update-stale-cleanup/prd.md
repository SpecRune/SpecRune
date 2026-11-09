# update 清理历史改名、退役与 unknown 版本残留

## Goal

修复 `specrune update` 对历史删除/改名文件的遗漏：迁移在目标已存在时仍能补跑并清理安全旧副本；bootstrap 改名覆盖 `.agents` / `.pi` / `.claude` 三个技能根；退役技能清理覆盖 `.claude/skills`；unknown 版本也检查历史迁移；补回归测试。

## Confirmed Facts

- `CollectOrphanedMigrations`（`core/internal/specrune/updater.go:1152`）只在「源存在、目标不存在」时补跑迁移。
- `cmdUpdate` 会无条件写出模板里的新文件（`core/internal/cli/lifecycle.go:487-497`）。
- 迁移被跳过、冲突或 `--skip-all` 后，版本戳仍会推进（`core/internal/cli/lifecycle.go:578-581`）。
- 下一轮 `MigrationsForVersion(projectVersion, cliVersion)` 为空，`CollectOrphanedMigrations` 又因目标存在而跳过；旧路径永久留下。
- `MigrationsForVersion` 对 `unknown` 版本返回空（`updater.go:1124-1127`），`cmdUpdate` 也不会调用 `CollectOrphanedMigrations`（`lifecycle.go:310-313`）。
- `pendingMigrationManifestRoots` 仍把迁移源算作待执行（`manifestprune.go:37-48`），剪枝保留它们，差集报告又排除它们（`updater.go:176`）；unknown 版本下旧路径完全不可见。
- `safe-file-delete` 只认显式条目（`manifestprune.go:297-303`），清理根只有 `.agents/skills` 与 `.pi/skills`（`manifestprune.go:400-403`）。
- 旧版 Claude 安装层实际写过 `.claude/skills/<name>/…`（`c491347^:core/internal/specrune/ccplatform_install.go`）。
- `specrune-spec-bootstrap` 改名迁移是 `MigrationRename`，只登记 `.agents/skills` 一个根；源是目录，目标存在时会被判成冲突。
- `specrune-check` 改名迁移只登记 `.agents/skills` 与 `.pi/skills`，没有 `.claude/skills`。
- `TestRetiredSkillRegistryMatchesAssets` 的「另一方向」只验证登记簿条目能产出条目，没有验证「资产消失但登记簿漏写」。

## Requirements

- R1：每次 update 对全部历史 rename / rename-dir / delete 迁移做一次「源仍存在」检查，不再要求目标不存在。
- R2：目标已存在且源可安全丢弃时，清理源（文件或目录）并移除对应清单条目；目标内容不动。
- R3：源被用户改过时不得删除；保持 Conflict 或 Confirm，并在每次 update 继续报告，直到用户处理。
- R4：`specrune-spec-bootstrap` 改名改为目录迁移，覆盖 `.agents/skills`、`.pi/skills`、`.claude/skills`。
- R5：`specrune-check` 补 `.claude/skills` 改名条目；`specrune-continue` 已有的 `.claude/skills` 条目保持。
- R6：退役技能清理根补 `.claude/skills`，`.claude/skills/specrune-start`、`specrune-session-insight` 等未改动副本可被清理。
- R7：`projectVersion == unknown` 时仍执行历史迁移源检查，并明确提示版本未知。
- R8：新增回归测试，覆盖 bootstrap 双目录、跳过后重试、`.claude/skills` 退役副本、unknown 版本、用户改动保护。
- R9：`go test ./...`、`go vet ./...`、`gofmt`、`specrune specs --check` 全部通过。

## Acceptance Criteria

- [ ] `.agents/skills/specrune-spec-bootstrap` 与 `.agents/skills/specrune-setup` 同时存在时，update 删除旧目录，保留并更新新目录。
- [ ] 同样的 bootstrap 双目录场景在 `.pi/skills` 与 `.claude/skills` 下也清理旧目录。
- [ ] `.agents/skills/specrune-check` 与 `specrune-review` 同时存在、旧目录未改动时，旧目录被清理；旧目录被改动时保留并报告冲突。
- [ ] `.claude/skills/specrune-start`、`.claude/skills/specrune-session-insight` 的未改动副本被清理；改过的不删。
- [ ] 迁移被跳过或冲突后，下一次 update 仍会重新发现源；目标已存在且源安全时清理源，而不是永久跳过。
- [ ] `projectVersion == unknown` 时输出提示，并仍检查、清理安全的历史迁移源。
- [ ] 新增测试在旧实现上会失败；实现后全部通过。
- [ ] 全量 Go 测试、vet、gofmt 与 specs 检查通过。

## Out of Scope

- 不自动删除用户改过的旧副本；只报告并保留。
- 不把宿主插件文件（`.opencode` / `.pi` / `.claude` / `.codex` 的运行时文件）重新纳入 CLI 管理；平台安装层仍归 `plugins/`。
- 不清理全局技能根 `~/.agents/skills`；只处理项目内路径。
- 不引入基于 git tag 的资产差异 CI 守卫；本轮用测试覆盖已知历史路径。

## Open Questions

- 无。修复范围由用户明确要求：发现的遗漏 + bootstrap 改名残留。
