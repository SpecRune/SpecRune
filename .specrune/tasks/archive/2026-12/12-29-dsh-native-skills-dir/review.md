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

### F5 · major · .specrune/spec/scope.md:60
Evidence: 根规范仍写「global 落 `~/.agents/skills`，project 落项目 `.agents/skills`，DSH 的额外落点链接优先、复制回退」，与本 PR 更新的 `skills-commands.md`（global 按宿主原生目录、新安装不再产生额外落点）和实际实现直接冲突。PRD 验收标准第 5 条要求同步更新 `.specrune/spec/`；该文件未在本 PR 修改。
- R4 open: 同步 `.specrune/spec/scope.md` 的 global 落点与 DSH 额外落点描述。
- Fix1 fixed: `.specrune/spec/scope.md:60` 已改为按宿主列出原生 global 目录、project 统一 `.agents/skills`，并删除旧的 DSH 额外落点描述。
- R5 verified: 当前规范与 `skills-commands.md` 及实现一致。

### F6 · major · core/internal/specrune/scaffold.go:1213
Evidence: `init`/`update` 的 global 提示仍固定输出「技能在 ~/.agents/skills」。在隔离 HOME 中先执行 `skills install --adapter pi --scope global`，再对项目重跑 `specrune init --dir <项目> --developer Tester --yes`，实际输出该提示；Pi 的技能已装在 `~/.pi/agent/skills`，提示内容是错误的。
- R4 open: 改用按宿主解析的当前 native global 落点，或输出不带旧固定路径的通用说明。
- Fix1 fixed: `core/internal/specrune/scaffold.go:1213` 改为提示技能在各宿主原生 global 技能目录。Proof: CLI — 隔离 HOME 修复前 `HAS_STALE_NOTE=True`，修复后 `INIT_STALE=False` 且输出新提示。
- R5 verified: 隔离 HOME CLI 输出新提示且不再包含旧固定路径。

### F7 · major · core/internal/specrune/assets/skills/specrune-meta/references/platform-files.md:71
Evidence: 随技能安装的参考文档仍把 global 共享技能写成 `~/.agents/skills/`，并在第 77 行把 global 清单固定写成 `~/.agents/skills/.specrune-managed.json`。新布局下 Pi/OpenCode/DSH 的 global 落点与清单都在各自原生目录；模型按该文档会检查或修改错误目录。
- R4 open: 按宿主列出原生 global 目录与各自 manifest，并区分 Codex 的 `~/.agents/skills`。
- Fix1 fixed: 嵌入源 `core/internal/specrune/assets/skills/specrune-meta/references/platform-files.md` 与仓库安装副本 `.agents/skills/specrune-meta/references/platform-files.md` 均改为按宿主列出 native global 根与各自 manifest；`git diff --no-index` 确认两份逐字节一致。
- R5 verified: 两份文档逐字节一致，并压缩到 `TestAgentTextBudgets/skills` 预算内。

### F8 · blocker · core/internal/specrune/skillsmigrate_native.go:102
Evidence: `migrateGlobalToProject` 枚举 source 时只调用 `skillsGlobalRootForAdapter(adapter)`，没有把 `opts.SkillsDir` 应用到 dsh 的全局根。复现（隔离 HOME）：`skills install --adapter dsh --scope global --skills-dir <custom> --json` 退出 0 并写入 custom 目录；随后 `skills migrate --scope project --dir <项目> --skills-dir <custom> --json` 退出 1，报「没有可迁移的受管技能：global scope 的清单不存在或不含技能。」；项目清单未生成，custom 全局清单和技能仍在。命令契约明确接受 `--skills-dir`，这违反 DSH 自定义全局目录可迁移到 project 的契约。
- R4 open: source 发现与幂等结果检查都要用 dsh 的 `opts.SkillsDir` 覆盖目录，并补对应回归测试。
- Fix1 fixed: 新增 `skillsGlobalRootForAdapterWithDir`，迁移 source 发现与幂等结果检查均使用 `opts.SkillsDir`；新增 `TestMigrateGlobalToProjectDshCustomDir`。Proof: mutation — 将 `skillsmigrate_native.go:103` 改回旧调用，`TestMigrateGlobalToProjectDshCustomDir` 红在「没有可迁移的受管技能」；恢复后定向测试通过，隔离 CLI 迁移退出 0/0、项目清单生成、自定义全局清单删除。
- R5 verified: 当前 `skillsmigrate_native.go:103`/`:221` 均使用覆盖目录 helper，定向回归与隔离 CLI 复现通过。

### F9 · major · core/internal/specrune/skillsinstall.go:501
Evidence: scope 冲突错误提示先运行 `specrune skills remove --adapter <adapter> --scope global`，但旧全局布局下 `RemoveSkills` 只读取该 adapter 的新 native 清单，不会碰 `~/.agents/skills`。复现：隔离 HOME 的 `~/.agents/skills/.specrune-managed.json` 记录 adapter pi；project install 退出 1 并提示 remove；照提示执行 remove 退出 0 并告警「没有受管技能清单，未删除任何文件」，旧清单仍在，重跑 project install 仍退出 1。DSH 自定义 `--skills-dir` 场景下该提示还漏了 `--skills-dir`，同样不会移除触发拒绝的目录。
- R4 open: 让提示与触发冲突的根一致（旧布局提示可执行的 migrate 或先迁移再 remove；DSH 提示带上 `--skills-dir`），并覆盖提示路径。
- Fix1 fixed: `projectScopeOverlapError` 现按冲突根分支提示：旧全局指向可执行的 `skills migrate --scope project`（或先迁到原生目录再移除），DSH 自定义目录的 remove 提示带上 `--skills-dir`；两条提示路径均有测试实际执行验证。Proof: mutation — 移除自定义提示中的 `--skills-dir`（`skillsinstall.go:521` 分支），`TestProjectInstallRefusesDshCustomGlobal` 红在提示断言；恢复后定向测试通过，隔离 CLI 的旧全局提示只给 migrate 且迁移退出 0。
- R5 verified: 旧全局提示只给可执行的 migrate，DSH 自定义提示带 `--skills-dir`，两条后续命令均有测试与 CLI 验证。

### F10 · major · plugins/pi/agents/specrune-check.md:18
Evidence: PRD 第 23、30 行要求 DSH/Pi/OpenCode 的命令与角色提示在项目 `.agents/skills` 与各自 native global 之外，保留旧全局 `.agents/skills` 读取兜底。更新后的 Pi/OpenCode 角色、命令模板及 `.pi`/`.opencode` 对应模板只列项目根与新 native 根；DSH 派发角色提示 `plugins/dsh/plugin.js:459` 和 DSH 角色模板只列 `.agents/skills` 与硬编码 `~/.dsh/skills`，既没有旧全局兜底，也不支持自定义 `DSH_HOME`。DSH 命令 handler 的 `skillPaths` 虽保留了兜底，但角色直接读取指令仍会漏掉旧安装或自定义 home。
- R4 open: 所有宿主提示补回旧全局 `.agents/skills` 的最后兜底，并让 DSH 提示不再硬编码默认 home。
- Fix1 fixed: Pi/OpenCode/DSH 的角色、命令与插件内提示均补上旧全局 `.agents/skills` 兜底；DSH 角色提示改用 `DSH_HOME` 动态路径与默认说明，Pi/OpenCode/DSH 包测试覆盖。Proof: mutation — 从 `plugins/dsh/plugin.js:463` 删去旧全局兜底，`roleSkillInstruction` 测试红在「应保留旧全局 .agents/skills 作为兜底」；恢复后 DSH/Pi/OpenCode 包测试通过。
- R5 verified: Pi/OpenCode/DSH 模板与运行期提示均含旧全局兜底，DSH 使用 `DSH_HOME`；三包 Node 测试通过。

### F11 · minor · README.md:2
Evidence: PR 同时删除了 README 的深色主题 logo `<source>`，与技能目录、迁移或文档同步无关，属于未要求的改动。
- R4 deferred: 纯外观改动，可随文档修正一起恢复；不阻塞本任务。
- Fix1 fixed: 已恢复 README 深色主题 logo `<source>`。
- R5 verified: `git diff main -- README.md` 仅剩技能目录相关改动。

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

### Round 4 — 2026-12-29
Diff: main...HEAD (PR #228, head fc041b0a)
Reviewer: specrune-review (main session)
Candidate: red
Verdict: red
New: F5, F6, F7, F8, F9, F10, F11
Verified: F1, F2, F3, F4
Open: F5, F6, F7, F8, F9, F10
Deferred: F11
Checks: `go test ./... -count=1`（core）全部通过；`go vet ./...` 通过；Node 插件测试 171 项中 166 通过、5 项环境跳过、0 失败。F8、F9、F6 已用隔离 HOME 的临时二进制复现；F5/F7/F10 经最终 diff 与需求逐条核对。旧 F1-F4 的实现与回归测试均在当前 head，标为 verified。

### Round 5 — 2026-12-29
Diff: working tree vs HEAD (F5–F11 fixes)
Reviewer: specrune-review (main session, inline: weaker freshness)
Candidate: green
Verdict: green
New: none
Verified: F5, F6, F7, F8, F9, F10, F11
Open: none
Checks: `go test ./... -count=1`（core）全部通过；`go vet ./...` 通过；Node 插件测试 175 项中 170 通过、5 项环境跳过、0 失败；`TestAgentTextBudgets/skills` 通过；`git diff --no-index` 确认嵌入技能源与 `.agents/skills` 副本逐字节一致；隔离 HOME CLI 验证自定义 DSH 迁移、旧全局提示与新 init 提示。
