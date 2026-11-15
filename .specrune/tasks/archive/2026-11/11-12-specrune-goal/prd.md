# specrune-goal：用显式指令驱动无人值守任务

## Goal

**只做 DSH**：新增技能 `specrune-goal` 与对应斜杠命令，把 SpecRune 工作流交给 DSH 自带的 goal 机制驱动——用户输入 `/specrune-goal` 时，模型按技能生成 objective 并调用 DSH 的 `create_goal`，此后由 DSH 的 round-driver 无人值守推进，直到任务归档或撞断路器。不重造 goal，不跨平台。

## Confirmed Facts

- 技能资产由 `assets/embed.go` 的 `//go:embed skills/**` 自动收录，新增技能目录无需改 Go 代码（`Skills()` 按目录名遍历）。
- 技能 frontmatter 只有 `name` 与 `description`；description 里写触发词是既有惯例（`specrune-next` 写 `/specrune-next or /specrune-start, 开始会话/继续/接着干`）。
- 命令模板是技能正文的精简复制，**每个宿主一份**（`plugins/pi/prompts/next.md` 33 行、`plugins/opencode/commands/next.md`、`.opencode/commands/specrune/next.md` 等），技能正文 50 行。
- 技能副本四处：仓库 `.agents/skills/`、内嵌源 `core/internal/specrune/assets/skills/`、`plugins/claude/skills/`（三者进 git），加运行时全局 `~/.agents/skills/`（由 `skills install` 落盘）。
- 副本一致性由 `TestSkillCopiesMatchEmbeddedSourceEverywhere` 等闸门锁住。
- goal 是宿主概念不是 SpecRune 概念：DSH 自带 `/goal` 命令与 `create_goal`/`update_goal`/`get_goal` 工具；claude/codex/opencode/pi 没有，CLI 也无法发起 goal。
- DSH 插件已有命令注册机制（`plugins/dsh/plugin.js:847` 的 `SPECRUNE_COMMANDS`）：每项 `{name, description, skill}`，handler 从 `.agents/skills/<skill>/SKILL.md` 读正文并以 `skill-invocation` 注入。**新增命令 = 列表加一项 + 一个技能文件**，无其他宿主成本。
- 历史数据（196 个归档任务）：仅 3.6% 走过多轮 review，63% 按形状算长任务——自动判断收益面窄，是改为显式触发的主要依据。
- 一旦立 goal，objective 跨轮持久，是驱动 Phase 2 与 Phase 3 的唯一提示源。

## Requirements

- R1：新增技能 `specrune-goal`，正文自足（不依赖本仓库独有锚点，别的项目也要能读）。
- R1a：在 `plugins/dsh/plugin.js` 的 `SPECRUNE_COMMANDS` 注册 `specrune-goal`，指向该技能。
- R2：技能只在用户主动触发时生效；不得在 `task start` 或其他流程节点自动调用。
- R3：客观描述完成门槛：验收标准满足 + `specrune task finish` 成功 + 任务归档；push/PR 不在门槛内。
- R4：写明任务状态是唯一真源，goal 只是驱动器。
- R5：写明中断与恢复：blocked 只是 goal 状态而任务仍 `in_progress`；用户喊停用 pause；resume/clear 属用户命令。
- R6：无 goal 工具的宿主上明确不可用，不模仿、不替代。
- R7：技能只落在 DSH 插件目录，不进共享技能根；既有副本一致性闸门不回归。
- R8：`/specrune-goal` 命令可发现且可用（技能在命令面可达）。自然语言触发依赖宿主发现根，已拆出跟进任务 `11-12-dsh-plugin-skill-discovery`，不在本任务范围。
- R9：只做 DSH：不改其他宿主插件，技能若进共享根需保证其他平台读到不误导（要么明说仅 DSH 可用，要么不进共享根）。

## Acceptance Criteria

- [ ] `plugins/dsh/skills/specrune-goal/SKILL.md` 存在，且只在插件目录（不进共享技能根）。
- [ ] 技能正文不含本项目独有的 `req:` 锚点。
- [ ] 无 goal 工具的宿主上，技能明确说不可用且不替代。
- [ ] `/specrune-goal` 命令注册且注入技能正文（handler 用例覆盖）。
- [ ] 既有闸门测试全绿；`go test ./...` 除两个环境固有失败外全绿。

## Out of Scope

- 不恢复 `specrune-next` 里的自动判断（已随分支回退删除）。
- 不实现 goal 与 todo/面包屑的联动规则。

## Decisions

- D1：技能放 DSH 插件自有目录 `plugins/dsh/skills/specrune-goal/`，不进共享技能根（只有 DSH 能读，其他平台零接触）。
- D2：命令注册用 `SPECRUNE_COMMANDS` 加一项，不新建命令机制。
- D3：`readSkillBody` 增加插件目录查找，**插件优先**（项目同名不可覆盖，避免重演"官方升级被用户改动挡住"）。
- D4：objective 模板写全四件事（何时用 / 模板 / 已有 goal 处置 / 中断语义），深度按 design.md 的契约。
- D5：不做自动判断，不做跨平台命令。

## Open Questions

- 无。
