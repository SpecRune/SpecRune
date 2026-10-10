# 修复 workflow 模板与 CLI 命令面不一致

## Goal

消除 workflow 模板与 CLI 命令面之间已核实的四处不一致：根帮助意图速查两条映射指错命令；`workflow`/`platforms` 既不走仓库根也不认 `--repo`，与「`--repo` 影响全部命令」的契约相悖；模板正文、`task validate` 与 `task create` 的报错声称「归档拒绝空 title/description」，但 `ArchiveTask` 从未实现该判据。第 4 条按已定方向**改文档对齐代码**（零行为变更）。

## Confirmed Facts

- 根帮助 `cli.go:192` = 「看当前工作流阶段 → `workflow --list`」、`cli.go:194` = 「切工作流模板 → `workflow --list`」；而 `--list` 只调用 `printWorkflowListing()`（`workflow.go:160-172`）列出模板，既不显示当前阶段也不切换。
- `help_test.go:86-97` 的 `rootIntents` 只做「意图文本 && 命令文本都作为子串出现」断言，且**没有**「切工作流模板」这一条，故两处长期漏检。
- `cmdWorkflow` 路径写死 `filepath.Join(a.Cwd, …)`（`workflow.go:76`、`:92`、`:123`、`:127`）；其 FlagSet（`workflow.go:30-35`）不登记 `--repo`。`cmdPlatforms` 同样用 `a.Cwd`（`platforms.go:23`）。
- 契约：`cli-commands.md:395` 明写 `--repo`（读点 `repoRoot`，cli.go）**影响全部命令**；根帮助通用段（`cli.go:285`）也把 `--repo <路径>` 列为通用参数。
- 失实文案共 6 文件 9 行：`scaffold.go:370-371`、`.specrune/workflow.md:224-225`（安装副本）、`ops.go:490`、`ops.go:493`、`store.go:400`、`assets/skills/specrune-brainstorm/SKILL.md:39`、`.agents/skills/specrune-brainstorm/SKILL.md:39`。
- `ArchiveTask`（`store.go:964-1093`）判据仅：Ref 非空、路径在 tasks 下、目的地不冲突、分支元数据；无 title/description 空值检查。全仓空值检查只在 `CreateTask`（`store.go:397-406`，挡创建）与 `ValidateProject`（`ops.go:489-494`，只报）。
- `git log -S "归档时会被拒绝"` 只命中初始提交——该承诺自始未实现，不存在被回退的实现。
- 复现命令（用于验证 R3）：从仓库子目录运行 `specrune workflow --template native` 会写 `<子目录>/.specrune/workflow.md` 而非仓库根。

## Requirements

- **R1** 根帮助意图速查两条映射改为真实能完成该意图的命令：「看当前工作流阶段」→ `context --mode phase`；「切工作流模板」→ `workflow --template <id>`。
- **R2** `help_test.go` 的 `rootIntents` 与帮助文本同步：「看当前工作流阶段」命令改为 `context --mode phase`，新增「切工作流模板 → workflow --template」条目。
- **R3** `workflow` 与 `platforms` 通过统一仓库根解析（`--repo` → `SPECRUNE_REPO` → 从 Cwd 向上寻找）定位项目，替代写死的 `a.Cwd`；两个命令各自登记 `--repo`。
- **R4** 删除/改写上述 9 行「归档拒绝空 title/description」的失实表述，改为与实现一致（不承诺归档期硬拒绝）的措辞；`.agents/skills` 与 `assets/skills` 两份副本保持一致。

## Acceptance Criteria

- [ ] 根帮助文本中「看当前工作流阶段」映射到 `context --mode phase`、「切工作流模板」映射到 `workflow --template`。
- [ ] `help_test.go` 的 `rootIntents` 覆盖上述两条映射，`TestRootHelpIntentRouting` 通过。
- [ ] 从仓库子目录运行 `specrune workflow --template native` 写到仓库根的 `.specrune/workflow.md`；`specrune workflow --template native --repo <root>` 在非 cwd 仓库上生效。
- [ ] `specrune platforms --repo <root>` 报告目标仓库的已装配平台。
- [ ] 源码/规格/技能/模板文件里 grep 不再命中 `归档时会被拒绝`、`归档时同样会被拒绝`、`refuses it late`、`refuses an empty record`（任务记录 prd.md 内的引用除外）。
- [ ] `go build ./...` 与 `go test ./...`（`core/`）全绿。
- [ ] 相关规格（`cli-commands.md`、`consistency.md` 等）与本改动一致，`specs --check` 无新增悬空引用。

## Out of Scope

- 不给 `ArchiveTask` 补空 title/description 硬拒绝（本任务明确选择「改文档对齐代码」，见 Open Questions 的历史裁决）。
- 不改 `upgrade`/`uninstall` 等与仓库无关的命令。
- 不做块内容抽成共享数据源的重构（`consistency.md` 已知边界）。

## Open Questions

- 无。第 4 条方向已由用户在 2026-10-10 明确裁决为「改文档对齐代码」。
