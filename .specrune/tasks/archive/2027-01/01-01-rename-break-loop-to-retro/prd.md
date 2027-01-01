# 技能 break-loop 更名为 specrune-retro

## Goal

把 `specrune-break-loop` 改名为更直白的 `specrune-retro`，让用户和 Agent 从名字就能认出这是「修完 bug 后的复盘」，并让已有安装升级后不再同时发现旧名。

## Confirmed Facts

- 技能源在 `core/internal/specrune/assets/skills/specrune-break-loop/SKILL.md`，frontmatter 的 `name` 与一级标题都是旧名；description 现用 "Deep post-mortem of a fixed bug..."。
- 仓库自带安装副本在 `.agents/skills/specrune-break-loop/`；本机 DSH 全局目录 `~/.dsh/skills/` 也装有旧名技能。
- 旧名被 `specrune-review`（第 3 轮仍红时加载）、`specrune-goal`（卡住或重复同类 bug 时加载）、工作流模板、脚手架文案、`task-workflow.md`、`phase2-review.md`、README 入口图和 `projectdisabled_skills_test.go` 引用。
- `docs/specrune-goal-breakloop-selfref.md` 是历史复盘文档，`retiredskills.go` 里是冻结的退役技能正文；两者提到旧名属于历史记录。
- 现有改名机制是 `.agents/skills` 与 `.pi/skills` 两个根各登记一条 `MigrationRenameDir`，由 `TestSkillRenameCoversAllInstallRoots` 守护；退役登记簿只负责删除，不提供别名。
- `specrune skills install` 只遍历当前嵌入资产写入或更新文件，不清理清单里旧技能留下的目录；DSH 插件激活时以 `--adapter dsh --scope global --skills-dir <DSH_HOME>/skills` 调用它。
- 现有技能名统一为 `specrune-` 前缀加一个单词。

## Requirements

- 将技能目录、frontmatter `name` 与一级标题改为 `specrune-retro`。description 改用直白英文，保留「修完顽固或复发 bug 后使用」「分析此前修复为何失败」的触发语义，不再使用 `post-mortem`。
- 更新所有现行引用：review 与 goal 技能的加载指令、工作流模板与脚手架文案、README 入口图、相关规范和禁用技能测试。历史文档与冻结的退役正文保持原样。
- 为 `.agents/skills/specrune-break-loop` 与 `.pi/skills/specrune-break-loop` 各登记一条 `MigrationRenameDir` 到新名。
- 全局技能安装升级后不能留下可被发现的旧名受管副本：`skills install` 对清单中属于旧名、且内容未被用户改动的文件执行迁移或清理；用户改过的副本保留并明确告警，不静默删除。
- 补充或更新守护测试，覆盖新名与描述、现行引用、两个项目根的迁移，以及 DSH 全局目录升级后旧名不残留。

## 交付物

- 改名后的嵌入技能资产与 `.agents` 安装副本
- 全量现行引用与规范更新
- 旧名迁移/清理实现及守护测试

## Acceptance Criteria

- [ ] 嵌入资产与 `.agents` 副本的目录名、frontmatter `name`、一级标题均为 `specrune-retro`；description 不含 `post-mortem`，并保留修完顽固/复发 bug、分析此前修复为何失败的使用场景。
- [ ] 现行资产、模板、技能正文、README 和规范不再把 `specrune-break-loop` 当作可用技能名引用，相关加载路径全部指向 `specrune-retro`；历史复盘文档与退役登记正文未被改写。
- [ ] `.agents/skills` 与 `.pi/skills` 的旧目录都有 rename-dir 迁移到 `specrune-retro`；使用 `--skills-dir` 的 DSH 全局安装升级后，未改动的旧名受管技能不再残留，用户改过的副本保留并告警。
- [ ] 守护测试覆盖改名后的技能签名与现行引用、两个项目根的迁移、DSH 全局旧名清理，且 `go test ./internal/specrune` 通过。

## Out of Scope

- 不重写技能里的复盘方法步骤，只改名称、标题和 description 措辞。
- 不保留 `specrune-break-loop` 兼容别名，不改写历史文档、归档会话或退役登记里的冻结正文。
- 不调整其他技能名，不改变 DSH 的技能发现机制。

## Open Questions

- 无
