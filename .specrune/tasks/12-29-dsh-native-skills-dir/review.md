# Review ledger

## Findings

### F1 · blocker · core/internal/specrune/skillsinstall.go:484
Evidence: `projectScopeOverlapError` 只读取该 adapter 新原生根下的 `.specrune-managed.json`，不检查旧共享全局 `~/.agents/skills` 的受管清单，也不考虑 DSH 的 `--skills-dir` 覆盖。复现：在隔离 HOME 的 `~/.agents/skills/.specrune-managed.json` 写入 `adapters:["pi"]` 与一个受管文件，再运行 `go run ./cmd/specrune skills install --adapter pi --scope project --dir <项目>`，退出码 0 并写入项目 `.agents/skills`，没有拒绝或警告。这违反 PRD「同一宿主 global 已受管时 project 安装默认拒绝」与验收标准第 2 条。
- R1 open: 旧全局布局下 project 安装仍会与 global 并存；需检查旧共享清单并补回归测试。
- R2 verified: `projectScopeOverlapError` 现同时检查 adapter 原生根、旧 `~/.agents/skills` 共享清单及 DSH 自定义 `--skills-dir`；新增 `TestProjectInstallRefusesLegacyGlobalOwner`、`TestProjectInstallRefusesDshCustomGlobal` 且定向运行通过。

### F2 · blocker · core/internal/specrune/skillsmigrate_native.go:100
Evidence: `migrateGlobalToProject` 按新原生根枚举全局清单，但 codex 的根仍是 `~/.agents/skills`，因此旧共享清单会被当作 codex 源，其它 adapter 不会被识别。复现：在隔离 HOME 的 `~/.agents/skills` 放入 `adapters:["pi"]` 的旧清单和一个匹配哈希的 `specrune-next/SKILL.md`，运行 `go run ./cmd/specrune skills migrate --scope project --dir <项目> --json`，退出码 0；输出 warning `清单里没有 adapter "codex" 的记录`，项目清单只记录 `["codex"]`，旧清单和旧 `specrune-next/SKILL.md` 都保留。违反 PRD 旧全局 `.agents/skills` 安装迁移要求及规格「migrate 搬的是整份清单」。
- R1 open: 旧共享清单未迁移 pi/opencode/dsh，并残留 global 安装；需兼容旧清单并按实际 adapter 迁移。
- R2 verified: `migrateGlobalToProject` 现从旧共享清单按实际 owner adapter 收集迁移源，并对旧源执行 extra 清理与 manifest 摘除；新增 `TestMigrateGlobalToProjectLegacyOwner` 通过。

### F3 · major · core/internal/specrune/skillsinstall.go:668
Evidence: 新增的 project 互斥拒绝、宿主私有项目目录同名告警、旧 DSH extra 链接/副本清理均缺少回归测试；`skillsextra_test.go` 反而给 13 个旧 extra 测试加了 `t.Skip`，现有测试只通过 `AllowScopeOverlap: true` 绕过互斥来搭环境，没有任何测试断言默认 project 安装会拒绝。PRD 验收标准要求互斥和迁移安全，属于新逻辑无有效测试。
- R1 open: 为互斥拒绝（含旧全局与 `--skills-dir` 场景）、私有同名告警、旧 DSH extra 链接/副本及 dry-run 补测试。
- R2 open: 新测试已覆盖旧全局互斥、DSH 自定义目录互斥、私有同名告警、迁移旧 owner，以及未修改旧 DSH 副本的清理；但仍缺旧 DSH extra 为链接时的安全清理、`--dry-run` 不写盘、用户改动旧 extra/旧全局文件保留并告警的回归测试，且删除了 557 行既有 extra 测试。PRD 验收要求“链接/副本和 `--dry-run` 安全、用户改动保留并告警”，覆盖仍不完整。
- R3 verified: 新增 `TestLegacyDshExtraLinkIsRemovedWithoutTouchingTarget`（含 Windows junction）与 `TestLegacyMigrationDryRunAndUserModifiedPreserved`，分别验证链接清理、dry-run 不写盘/不删源、用户改动旧额外文件与旧全局文件保留、告警及旧清单保留 adapter；两测试定向运行通过。`prepareLegacyGlobalExtra` 现用 `os.SameFile` 识别 junction。过时 extra 测试已移除，当前验收覆盖完整。

### F4 · major · core/internal/specrune/skillsinstall.go:527
Evidence: `prepareLegacyGlobalExtra` 只在旧 extra 根与本次 `t.SharedRoot` 相同时清理；`cleanupLegacyGlobalAdapter` 随后无条件从旧清单移除该 adapter 的 Extra 记录，却不删除不匹配的旧 extra 根。使用旧默认 `<DSH_HOME>/skills` 安装后改用 `--skills-dir <新目录>` 安装全局时，旧 extra（可能是链接或副本）仍留在原处并成为孤立落点，违反 PRD「旧 DSH 额外落点是链接或副本时先安全清理」。
- R1 open: 清理该 adapter 的所有旧 extra 落点，而不是只清理与目标根相同的那个；至少对不匹配根保留清单记录或安全移除并告警。
- R2 verified: `prepareLegacyGlobalExtra` 现遍历清理该 adapter 的全部旧 extra，`cleanupLegacyGlobalAdapter` 仅保留仍存在且非本次目标的 extra 记录；`TestLegacyDshExtraCleanedWhenUsingCustomSkillsDir` 通过。

## Rounds

### Round 1 — 2026-12-29
Diff: working tree vs HEAD
Reviewer: specrune-check
Candidate: red
New: F1, F2, F3, F4
Verified: none
Checks: `go test -count=1 ./internal/specrune ./internal/cli` passed; Node plugin tests passed (166 pass, 5 skipped); F1/F2 reproduced with isolated HOME via `go run ./cmd/specrune`.

### Round 2 — 2026-12-29
Diff: working tree vs HEAD
Reviewer: specrune-check
Candidate: red
New: none
Verified: F1, F2, F4
Open: F3
Checks: 定向运行 5 个新增回归测试通过（`go test -count=1 ./internal/specrune -run 'Test(ProjectInstallRefusesLegacyGlobalOwner|ProjectInstallRefusesDshCustomGlobal|ProjectInstallWarnsPrivateProjectSkill|LegacyDshExtraCleanedWhenUsingCustomSkillsDir|MigrateGlobalToProjectLegacyOwner)$'`）；本轮按 lead 说明未重跑全量长测。

### Round 3 — 2026-12-29
Diff: working tree vs HEAD
Reviewer: specrune-check
Candidate: green
New: none
Verified: F3
Open: none
Checks: 定向运行 `TestLegacyDshExtraLinkIsRemovedWithoutTouchingTarget`、`TestLegacyMigrationDryRunAndUserModifiedPreserved` 通过；本轮按 lead 说明未重跑全量长测。
