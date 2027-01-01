# Review ledger

## Findings

### F1 · major · core/internal/specrune/skillsinstall.go:998
Evidence: `.specrune/spec/skills-commands.md:57-58` 规定「删除/覆盖只认清单内且哈希匹配的文件；用户改过的保留并告警，`--force` 才删/覆盖」，`core/internal/cli/skills.go:243` 的帮助也写 `--force 覆盖用户改过的文件 / 删除用户改过的受管文件`。新增的 `pruneStaleManagedSkillFiles` 只接收 `dryRun`，未接收 `opts.Force`；清单内旧名/已停分发文件的哈希与基线不一致时（skillsinstall.go:998-1003）无条件保留并提示「请自行移除」，即使执行 `skills install --force` 也永远不会清理用户改过的旧名受管文件。PRD 验收第 3 条要求的「用户改过的副本保留并明确告警」满足，但既有 skills 契约的 `--force` 删除路径漏掉了，也没有对应测试。
- R1 open: 新发现；未修改产品代码，由主会话 fix 轮处理。建议把 `opts.Force` 传入 `pruneStaleManagedSkillFiles`：默认保留并告警（告警文案补上 `--force`），`--force` 时删除（行为对齐 `RemoveSkills`）并记入 `Removed`，同时补一条 `--force` 删除测试。
- R2 verified (fixed): `pruneStaleManagedSkillFiles` 现接收 `opts.Force`（skillsinstall.go:889、958-1019）：未改动（哈希等于清单基线，项目级回退 `legacyHashes`）直接删除；改动过的在 `force=false` 时保留、记入 `Skipped`/`Kept`、告警文案含「保留；--force 才删除」并继续留在清单里；`force=true` 时删除并记入 `Removed`、从清单移除；`dryRun` 只报告计划删除不落盘不写清单；清单外用户技能与缺失/非普通文件路径处理正确。新增 `TestInstallSkillsForcePrunesModifiedStaleManagedFiles` 与 `TestInstallSkillsDryRunWithForcePlansWithoutDeleting` 覆盖 `--force` 删除与 `--force --dry-run` 计划路径。

### F2 · minor · core/internal/specrune/skills_probe_test.go:24
Evidence: `skills_probe_test.go:24-25` 与 `prompt_surface_test.go:24-26,118-120` 只隔离 `HOME`/`USERPROFILE`，未隔离 `DSH_HOME`；而 `skillsGlobalRootForAdapter("dsh")`（skillsinstall.go:192-196）优先读 `DSH_HOME`。在本 DSH 会话环境（`DSH_HOME=C:\Users\jiasui\.dsh`，真实全局目录存在技能清单）下 `go test ./internal/specrune -count=1` 有 4 个既有测试失败（`TestBuildPromptSurfaceCounts`、`TestBuildPromptSurfaceDegradesToZero`、`TestInstalledSkillsAdaptersEmptyManifests`、`TestInstalledSkillsAdaptersUnionOfScopes`）；清空 `DSH_HOME` 后整包通过。与本次 diff 无关，但 PRD 验收写明 `go test ./internal/specrune` 通过，本机直接跑会红。
- R1 open: 新发现（既有测试隔离问题，非本次改动引入）；建议这些测试补 `t.Setenv("DSH_HOME", filepath.Join(home, ".dsh"))`（`skillsTestHome` 已有先例），或验收命令显式清空 `DSH_HOME`。可 deferred 为既有问题。
- R2 verified (fixed): `skills_probe_test.go:26,38` 与 `prompt_surface_test.go:26,57,120` 均补 `t.Setenv("DSH_HOME", filepath.Join(home, ".dsh"))`（含 `TestDoctorAttachesPromptSurface`）。在真实 `DSH_HOME=C:\Users\jiasui\.dsh` 下运行 `go test ./internal/specrune -count=1` 整包通过，无需清空环境变量。

### F3 · minor · core/internal/specrune/retro_rename_test.go:57
Evidence: `TestRetroSkillIdentityAndDescription` 只断言 5 个二级标题字符串存在（retro_rename_test.go:57-67），没有守护「不重写技能里的复盘方法步骤」这条 PRD Out of Scope 约束；若有人改写步骤正文但保留标题，测试仍绿。当前 diff 实际只改了 frontmatter 的 name/description 与 H1（`git diff` 确认正文未动），所以不是现存行为缺陷，而是守护偏弱。
- R1 open: 新发现；建议把 H1 之后的正文与固定基线逐字比较（或至少断言与上一版一致），让「方法步骤未改写」有回归守护。
- R2 verified (fixed): `retro_rename_test.go:68-70,88-103` 新增 `retroMethodBody` + `retroMethodBodySHA256` 基线（`c015be75…d78d5`），对去 frontmatter 与 H1 后的正文做 SHA-256 逐字守护；已独立核算该哈希与当前正文一致，且当前正文与 HEAD 旧文件去掉 H1 后逐字相同。

## Rounds

### Round 1 — 2027-01-01
Diff: working tree vs HEAD（14 个已跟踪改动，含 2 个 rename + 未跟踪 `core/internal/specrune/retro_rename_test.go` 与本任务 4 个文件）
Reviewer: specrune-check
Candidate: red
New: F1, F2, F3
Verified: none
Notes: 本轮只写入本账本，未修改代码/规范/任务工件。核对结果：嵌入资产与 `.agents/skills/specrune-retro/SKILL.md` 逐字一致，目录、frontmatter `name`、H1 均为 `specrune-retro`，description 无 `post-mortem` 且保留 stubborn/recurring bug 与 why earlier fixes failed 触发语义，复盘方法正文未改；全仓 tracked 文件检索无遗漏的现行旧名引用（剩余仅历史文档 `docs/specrune-goal-breakloop-selfref.md`、归档/会话、冻结正文 `retiredskills.go:92`、迁移条目与测试），`manifestprune.go:285-300` 两条 `MigrationRenameDir` 的 From/To/Version/Type 正确，未被退役清理剔除；`pruneStaleManagedSkillFiles` 默认只删清单内且哈希等于基线的普通文件、保留用户改动并告警、dry-run 不删文件不写清单、不碰清单外用户技能、目录仅在清空后移除。验证命令与结果：`go test ./internal/specrune -run 'TestRetro|TestInstallSkillsPrunes|TestInstallSkillsDryRun' -v -count=1` 全过；`go test ./internal/specrune -run 'TestActiveSkillSurfacesUseRetroName' -v -count=1` 通过；清空 `DSH_HOME` 后 `go test ./internal/specrune -count=1` ok（204.781s）；`go test ./internal/cli -run 'Test.*Skill' -count=1` ok（20.309s）；`go vet ./internal/specrune` 通过；`gofmt -l` 无输出。未清空 `DSH_HOME` 时整包 4 个既有测试因 F2 失败。

### Round 2 — 2027-01-01
Diff: working tree vs HEAD（16 个已跟踪改动，含 2 个 rename + 未跟踪 `core/internal/specrune/retro_rename_test.go` 与本任务 4 个文件）
Reviewer: specrune-check
Candidate: green
Verdict: green
New: none
Verified: F1, F2, F3
Notes: 本轮只写入本账本，未修改代码/规范/任务工件。逐项复核：F1 `--force` 删除路径已接入且行为对齐既有删除契约（默认保留告警、`--force` 删除并记入 `Removed`、`--force --dry-run` 只计划不落盘不改清单、清单外用户技能不受影响、用户改过的旧文件留在清单等待后续 `--force`）；F2 三处测试隔离 `DSH_HOME`，真实 `DSH_HOME=C:\Users\jiasui\.dsh` 下整包通过；F3 复盘正文有 SHA-256 基线守护且与 HEAD 正文一致。完整重查验收标准：嵌入资产与 `.agents/skills/specrune-retro/SKILL.md` 逐字一致，目录/frontmatter `name`/H1 均为 `specrune-retro`，description 无 `post-mortem` 且含 stubborn/recurring/why earlier fixes failed/prevent it from happening again 触发语义；`.agents/skills` 旧目录已消失；全仓 tracked 检索仅剩迁移条目（manifestprune.go:285-300）、冻结退役正文（retiredskills.go:92）与历史文档 `docs/specrune-goal-breakloop-selfref.md` 提及旧名，符合例外；`manifestprune.go:285-300` 两条 `MigrationRenameDir`（`.agents` 与 `.pi`，Version 0.21.0）未被退役清理剔除，测试实跑迁移后旧目录不残留；`pruneStaleManagedSkillFiles` 仅处理清单内且非当前分发的普通文件，目录仅在清空后移除，extra roots 走既有 `installSkillsExtraRoot` 逻辑未受影响。验证命令与结果：`go test ./internal/specrune -run 'TestRetro|TestActiveSkillSurfacesUseRetroName|TestInstallSkillsPrunes|TestInstallSkillsDryRun|TestInstallSkillsForce|TestProjectDisableSkillGate|TestBuildPromptSurface|TestInstalledSkillsAdapters' -v -count=1` 全过；真实 `DSH_HOME` 下 `go test ./internal/specrune -count=1` ok（138.549s）；清空 `DSH_HOME` 后 `go test ./internal/specrune -count=1` ok（139.756s）；`go test ./internal/cli -run 'Test.*Skill' -count=1` ok（15.960s）；`go vet ./internal/specrune` 通过；`gofmt -l internal/specrune` 无输出；独立核算 `retroMethodBody` 哈希为 `c015be756376aa767410a6fe45ca52e72cde361b2be71bb2f7947fa0268d78d5`，与测试基线一致且正文与 HEAD 去 H1 后逐字相同。
