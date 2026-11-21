# 命令收敛为薄指针：claude、opencode、pi 统一以技能为唯一正文

## Goal

三个宿主插件包各自带一份与技能近逐字重复的命令正文（start / next / finish-work）。
两份正文各自升级必然分叉，`--force` 重装还会把用户收敛过的副本覆盖回去。
本任务把 **claude / opencode / pi 的九条命令全部收成薄指针**：正文只负责加载同名或指定技能，
技能成为流程、闸门与提交边界的唯一真值。`start` 与 `next` 都指向 `specrune-next` 技能
（`specrune-start` 技能已于 10-24 删除，`specrune-next` 的 description 已声明覆盖
`/specrune-start`）；`finish-work` 指向 `specrune-finish-work` 技能。

## Confirmed Facts

- 技能落点（`core/internal/specrune/skillsinstall.go` 的 `addExtra`）：共享根是
  `<项目>/.agents/skills`（project）与 `~/.agents/skills`（global）；只有 claude 额外写
  `.claude/skills` / `~/.claude/skills`。opencode 与 pi 没有额外根。
- 命令落点：claude `plugins/claude/commands/specrune-<name>.md` → `.claude/commands/`；
  opencode `plugins/opencode/commands/<name>.md` → `commands/specrune/`；
  pi `plugins/pi/prompts/<name>.md` → `.pi/prompts/specrune-<name>.md`
  （前缀见 `plugins/pi/src/install.mjs` 的 `listMarkdown(..., "specrune-")`）。
- pi 的 `settings.json` 带 `enableSkillCommands: true`，技能本身也进 `/` 列表；
  `specrune-next` / `specrune-finish-work` 与同名 prompt 形成双入口，和 issue #119 同构。
  opencode 的命令名带 `specrune/` 命名空间，不构成同名双入口，但同样是重复正文。
- 现有 claude 薄指针判据在 `core/internal/specrune/command_pointer_test.go`，helper
  `claudeCommands` 写死 `plugins/claude/commands`；`TestClaudeFinishWorkCommandIsThinPointer`
  钉住 `.claude/skills/specrune-finish-work/SKILL.md` 落位与 `--adapter claude` 补救指引。
- 读命令正文的既有断言（`core/internal/specrune/workflow_consistency_test.go`）：
  `TestFinishWorkRecordsBeforeArchive`（命令 + `.pi`/`.opencode` 副本）、
  `TestFinishWorkExplainsRecordBeforeArchive`、`TestSharedCommandsDoNotHardcodeStepNumbers`、
  `TestSharedEntriesAreWorkflowOnly`、`TestSharedCommandsCiteOnlyRealStepNumbering`、
  `TestStartHasNoDeadReferences`。命令收成指针后这些断言会变空转或直接失败，必须改读技能真值层。
- `.specrune/spec/guides/skill-docs-package.md` 现在把 opencode/pi 的命令显式排除在 K11 外
  （§1「各自独立命名空间，不在此列」）；`TestSpecCheckGateRepoInstalledCommandsMatchEmbeddedSource`
  与 `TestTerminalStatusesHaveRoutingBranches` 在代码里都不存在，是陈旧行。
- `.specrune/spec/backend/testing-guidelines.md` §surface-wording 仍把命令路由表当第四份独立副本；
  `.specrune/spec/guides/quality-guidelines.md` 的「顺序」条与 `.specrune/spec/task-lifecycle.md`
  仍把 `finish-work.md` 当顺序/步骤真值。收成指针后这些描述失实。

## Requirements

1. 九条命令改为薄指针，正文结构统一：
   - frontmatter `description` 与目标技能逐字一致（`start`/`next` → `specrune-next`，
     `finish-work` → `specrune-finish-work`）；
   - 点名要加载的技能，并给出该技能在 project / global 的落位；
     claude 先给 `<项目>/.claude/skills/<skill>/SKILL.md` / `~/.claude/skills/...`，
     `.agents/skills` 只作缺失时兜底；opencode 与 pi 直接给 `.agents/skills` / `~/.agents/skills`；
   - 技能缺失时给出 `specrune skills install --adapter <claude|opencode|pi>`；
   - 不复制任何步骤、命令序列或闸门正文。
2. 仓库内的安装副本同步：`.opencode/commands/specrune/{start,next,finish-work}.md`、
   `.pi/prompts/specrune-{start,next,finish-work}.md` 与插件源逐字节一致。
3. `command_pointer_test.go` 泛化到三个根：
   - 每个指针命令点名的技能必须真实存在（`assets.Skills()`）；
   - 每条命令只能出现本宿主的安装命令（`--adapter claude|opencode|pi`）；
   - 正文出现 `specrune context --mode record` / `specrune session record` /
     `specrune task archive` / `specrune context --mode phase --step` 等步骤命令即红；
   - 命令名与技能同名时 description 必须逐字一致（`specrune-next`、`specrune-finish-work`）；
   - `found == 0` 继续判红。
4. 新增安装副本对齐守卫：仓库 `.opencode/commands/specrune/*.md` 与 `.pi/prompts/specrune-*.md`
   必须与 `plugins/` 对应源逐字节一致（补上 §4 里那条悬空行指向的能力）。
5. `workflow_consistency_test.go` 中读命令正文的断言改读技能真值层（`specrune-next` /
   `specrune-finish-work`），保留原意，不得改为恒真断言；`.agents/skills` 安装副本可选样本的路子不变。
6. 规范与 README 同步：
   - `skill-docs-package.md`：§1 覆盖范围、K11 改成覆盖三个平台并写明 start/next→specrune-next 映射、
     §4/§6 删除不存在的测试行并登记新守卫；
   - `testing-guidelines.md` §surface-wording：第四份独立副本不再是命令路由表；
   - `quality-guidelines.md`「顺序」条、`task-lifecycle.md` 的 finish-work 真值指向技能；
   - `plugins/{claude,opencode,pi}/README.md`：命令/prompts 是薄指针，正文在技能里。

## Acceptance Criteria

- [x] 九条命令都含目标技能的 `SKILL.md` 落位、对应 `--adapter` 的安装提示，且不含被禁的步骤命令；
      description 与目标技能逐字一致（`TestCommandsAreThinPointers` 逐条断言）。
- [x] `.opencode` / `.pi` 安装副本与 `plugins/` 源逐字节相同，新守卫能抓到漂移
      （`TestRepoInstalledCommandsMatchPluginSources`）。
- [x] `workflow_consistency_test.go` 的相关断言改读技能且语义等价，全部通过
      （`TestFinishWorkRecordsBeforeArchive`、`TestFinishWorkExplainsRecordBeforeArchive`、
      `TestSharedCommandsDoNotHardcodeStepNumbers`、`TestSharedEntriesAreWorkflowOnly`、
      `TestSharedCommandsCiteOnlyRealStepNumbering`、`TestNextSkillHasNoDeadReferences`）。
- [x] 规范四处（skill-docs-package、testing-guidelines、quality-guidelines、task-lifecycle）
      与三个 README 不再把命令正文当真值，且不再引用不存在的测试；复核后另修
      `consistency.md` 的路由表主语与 `task-workflow.md` 的时间标注。
- [x] 在 worktree 内按包 `go test` 全绿（specrune 1065、cli 861、ipc 11、jscompat 46、mem 216、ui 49），
      `node --test npm/ plugins/*/test` 174 全绿。**`go test ./...` 在本机 WSL 无法完成**：
      只输出 `? specrune/cmd/specrune [no test files]` 后挂死至超时，主检出基线 526a8cc 同样如此，
      属既有环境问题，需在 CI 或其它环境复核。

## Out of Scope

- 不改任何技能正文与技能落点（`specrune-next` / `specrune-finish-work` 保持原样）。
- 不改安装器逻辑、命令文件名、安装路径或迁移表。
- 不改 codex / dsh（它们没有命令文件）。
- 不重写 spec 里的历史裁决段落；只改仍作为现状断言的部分。
- 不新增 `specrune-start` 技能，也不删除 `/specrune-start` 入口。
