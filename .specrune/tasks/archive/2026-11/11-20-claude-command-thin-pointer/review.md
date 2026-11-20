# 审查记录：issue #119 收口四处

问题来源：issue #119 返工后的四个复审意见（本文件逐条记录处置与验证）。
本任务只动文档与一条守护测试，不涉及运行时逻辑。

## Findings

| # | 级别 | 问题 | 处置 | 验证 |
|---|---|---|---|---|
| 1 | major | 命令兜底只给 `.agents/skills/...`，而 Claude 的技能落位是 `.claude/skills/<name>/SKILL.md`；`.agents/skills` 是跨宿主共享根，单独装 Claude 的项目里可能没有 | 正文改为先给 `<项目>/.claude/skills/specrune-finish-work/SKILL.md` 与 `~/.claude/skills/...`，`.agents/skills` 降为"该副本缺失时"的兜底，并写明理由 | 命令正文实读；守护测试新增 `.claude/skills/specrune-finish-work/SKILL.md` 字面断言 |
| 2 | major | `plugins/claude/README.md` 同一页既说"agents、commands、settings 是权威副本"，又说"命令因此只做薄指针" | 改成"agents、settings 是权威副本；`commands/` 是入口，不是正文"，与后面的薄指针段落衔接 | 通读 §开发 两段 |
| 3 | minor | K11 写成"命令与技能同名并列时 description 必须逐字一致"，比守护测试的判据宽：`specrune-next` 的 description 与技能完全不同，只因为它正文不指技能文件才被跳过 | K11 收窄到**薄指针**命令（正文给出 `<skills-root>/<name>/SKILL.md`），并点名 `specrune-next` 不在约束内 | 与 `TestClaudeThinPointerCommandDescriptionsMatchSkill` 的筛选条件逐字对齐 |
| 4 | minor | spec §6 说该测试断言"技能名与 `<skills-root>/<name>/SKILL.md` 这个落位"，实现只断言正文含 `SKILL.md` 字面；按第 1 点改成 `.claude/skills` 后描述更不符 | §6 行改成描述实际内容与新的具体落位；同时把守护测试从"含 `SKILL.md` 字面"加强为"含 `.claude/skills/specrune-finish-work/SKILL.md`"，让 spec 与测试互为锁定 | `go test ./internal/specrune -run TestClaude.*ThinPointer` |

## 附带修正

首版改写里把 `.claude/skills` 与 `.claude/skills/specrune-finish-work/SKILL.md` 直接写进 spec，
`spexcheck` 把它们当仓库内路径引用，报 3 条 `[path-ref] 引用的路径不存在`，`TestSpecCheckGateIsGreen` 转红。
改为 `<项目>/.claude/skills/...`、`~/.claude/skills` 与 `<skills-root>/<name>/SKILL.md` 的占位形态后，
该闸门恢复绿——与既有 spec 的写法一致（占位标记与机器本地路径按 `文档示例` 分类豁免）。

## 验证

- `cd core && go build ./... && go vet ./... && go test ./...` → 全绿（`internal/specrune` 1051 pass，`internal/cli` 861 pass）
- `node --test npm/ plugins/claude/ plugins/codex/ plugins/dsh/ plugins/opencode/ plugins/pi/` → 430 tests / 427 pass / 0 fail / 3 skipped

## 结论：绿
