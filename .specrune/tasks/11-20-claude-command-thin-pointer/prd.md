# 收口 issue #119：命令薄指针与技能落位对齐

## Goal

issue #119 的正文收敛（命令改成薄指针）已落地但未提交，复审又指出四处不一致。本任务把那四处对齐：
命令里给的兜底路径改成 Claude 真正的技能落位、包内 README 不再自相矛盾、K11 收窄到与守护测试同一条判据、
spec 对守护测试的描述改成实现真正断言的东西。

## Confirmed Facts

- 命令与技能同名并列时，Claude Code 把两份都列进 `/` 列表；正文复制两份必然分叉（issue #119 正文）。
- claude 的技能安装根：`specrune skills install --adapter claude` 写 `.claude/skills`（全局是 `~/.claude/skills`），
  见 `core/internal/specrune/skillsinstall.go` 的 `addExtra`；`.agents/skills` 是跨宿主根，见
  `core/internal/specrune/assets_install_test.go` 的三根清单。
- 守卫测试按「正文含 `SKILL.md` 字面」筛薄指针命令（`core/internal/specrune/command_pointer_test.go`
  的 `TestClaudeThinPointerCommandDescriptionsMatchSkill`），而 `specrune-next` 命令正文不指技能文件，
  因此自然被跳过——K11 原先「命令与技能同名并列时 description 必须逐字一致」写得比判据宽。

## Requirements

1. `plugins/claude/commands/specrune-finish-work.md` 的兜底路径改为 `.claude/skills/specrune-finish-work/SKILL.md`
   （项目）/ `~/.claude/skills/...`（全局），`.agents/skills/...` 只作为「该副本缺失时」的兜底，并说明它并非
   每个项目都有。
2. `plugins/claude/README.md` 的开发段改成「agents、settings 是权威副本；commands 是入口，finish-work 的正文在技能里」，
   与后面「命令因此只做薄指针」一段不冲突。
3. `.specrune/spec/guides/skill-docs-package.md` 的 K11 收窄：只约束**薄指针**命令（正文给出 `<skills-root>/<name>/SKILL.md`），
   正文自带步骤的 `specrune-next` 明确排除；同时写明 claude 的技能根是 `.claude/skills`。
4. 同文件 §6 的 `TestClaudeFinishWorkCommandIsThinPointer` 行改成描述实现真正断言的内容
   （`.claude/skills/specrune-finish-work/SKILL.md` 这个落位，而不是「<skills-root> 兜底路径」）；
   守护测试同步加断言，钉住 claude 自己的技能根。

## Acceptance Criteria

- [ ] 命令正文先给 `.claude/skills/...`，`.agents/skills/...` 只作为兜底出现，且仍保留
      `specrune skills install --adapter claude` 的补救指引。
- [ ] README 不再同时说 commands 是权威副本、又说是薄指针。
- [ ] K11 与 `TestClaudeThinPointerCommandDescriptionsMatchSkill` 的判据一致（薄指针才受 description 逐字一致约束）。
- [ ] §6 对 `TestClaudeFinishWorkCommandIsThinPointer` 的描述与 `command_pointer_test.go` 的断言逐项对得上。
- [ ] `go test ./...`（core）与 `node --test npm/ plugins/claude/ ...` 全绿。

## Out of Scope

- 不改 `specrune-next` / `specrune-start` 两个命令的形态。
- 不动包内 `plugins/claude/skills/` 这份旧版兼容副本。
- 不改 issue #119 之外的 `specrune-claude status` 行为。
