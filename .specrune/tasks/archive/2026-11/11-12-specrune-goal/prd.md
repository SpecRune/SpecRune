# specrune-goal：用显式指令驱动无人值守任务

## Goal

**只做 DSH**：新增技能 `specrune-goal`（**无斜杠命令**），把 SpecRune 工作流交给 DSH 自带的 goal 机制驱动——用户用自然语言说出「要离开 / 无人值守」时，模型按技能生成 objective 并调用 DSH 的 `create_goal`，此后由 DSH 的 round-driver 无人值守推进，直到任务归档或撞断路器。不重造 goal，不跨平台。

## Confirmed Facts

- 技能资产由 `assets/embed.go` 的 `//go:embed skills/**` 自动收录，新增技能目录无需改 Go 代码（`Skills()` 按目录名遍历）。
- 技能 frontmatter 只有 `name` 与 `description`；description 里写触发词是既有惯例（`specrune-next` 写 `/specrune-next or /specrune-start, 开始会话/继续/接着干`）。
- 命令模板是技能正文的精简复制，**每个宿主一份**（`plugins/pi/prompts/next.md` 33 行、`plugins/opencode/commands/next.md`、`.opencode/commands/specrune/next.md` 等），技能正文 50 行。
- 技能副本四处：仓库 `.agents/skills/`、内嵌源 `core/internal/specrune/assets/skills/`、`plugins/claude/skills/`（三者进 git），加运行时全局 `~/.agents/skills/`（由 `skills install` 落盘）。
- 副本一致性由 `TestSkillCopiesMatchEmbeddedSourceEverywhere` 等闸门锁住。
- goal 是宿主概念不是 SpecRune 概念：DSH 自带 `/goal` 命令与 `create_goal`/`update_goal`/`get_goal` 工具；claude/codex/opencode/pi 没有，CLI 也无法发起 goal。
- DSH 插件已有命令注册机制（`plugins/dsh/plugin.js:847` 的 `SPECRUNE_COMMANDS`）：每项 `{name, description, skill}`，handler 从 `.agents/skills/<skill>/SKILL.md` 读正文并以 `skill-invocation` 注入。**新增命令 = 列表加一项 + 一个技能文件**，无其他宿主成本；但本任务不加命令（见 D2）。
- 历史数据（196 个归档任务）：仅 3.6% 走过多轮 review，63% 按形状算长任务——自动判断收益面窄，是改为显式触发的主要依据。
- 一旦立 goal，objective 跨轮持久，是驱动 Phase 2 与 Phase 3 的唯一提示源。

## Requirements

- R1：新增技能 `specrune-goal`，正文自足（不依赖本仓库独有锚点，别的项目也要能读）。
- R1a：**不注册 `SPECRUNE_COMMANDS`**——命令注入是 `skill-invocation`，而 `create_goal` 需要人类轮，同一轮里会被拒；技能靠安装器建的发现链接（`<home>/skills/<name>` → 中立目录）被宿主发现根收录。
- R2：技能只在用户主动触发时生效；不得在 `task start` 或其他流程节点自动调用。
- R3：客观描述完成门槛：验收标准满足 + `specrune task finish` 成功 + 任务归档；push/PR 不在门槛内。
- R4：写明任务状态是唯一真源，goal 只是驱动器。
- R5：写明中断与恢复：blocked 只是 goal 状态而任务仍 `in_progress`；用户喊停用 pause；resume/clear 属用户命令。
- R6：无 goal 工具的宿主上明确不可用，不模仿、不替代。
- R7：技能源只落在 DSH 插件目录（安装时复制进 DSH 中立目录并建发现链接），不进 `.agents/skills` 共享技能根；既有副本一致性闸门不回归。
- R8：技能可被宿主发现根收录：安装器把插件自带的 `skills/` 落进中立目录，再在 `<home>/skills/<name>` 建指向它的发现链接；模型经 `description` 的触发词自然语言触发，**不提供斜杠命令**。
- R9：只做 DSH：不改其他宿主插件，技能若进共享根需保证其他平台读到不误导（要么明说仅 DSH 可用，要么不进共享根）。

## Acceptance Criteria

- [x] `plugins/dsh/skills/specrune-goal/SKILL.md` 存在；技能源只在插件目录，安装时复制进 DSH 中立目录并建发现链接，不进 `.agents/skills` 共享技能根。
- [x] 技能正文不含本项目独有的 `req:` 锚点。
- [x] 无 goal 工具的宿主上，技能明确说不可用且不替代。
- [x] 无斜杠命令：安装器建 `<home>/skills/<name>` → 中立目录的发现链接（`install.test.mjs` 覆盖），技能靠 `description` 触发词自然语言触发。
- [x] 既有闸门测试全绿；`go test ./...` 除两个环境固有失败外全绿。

## Out of Scope

- 不恢复 `specrune-next` 里的自动判断（已随分支回退删除）。
- 不实现 goal 与 todo/面包屑的联动规则。

## Decisions

- D1：技能源放 DSH 插件自有目录 `plugins/dsh/skills/specrune-goal/`；安装时复制进 DSH 中立目录并建 `<home>/skills` 发现链接，不进 `.agents/skills` 共享技能根（只有 DSH 能读，其他平台零接触）。
- D2：**不加斜杠命令**：`SPECRUNE_COMMANDS` 不动，技能靠发现链接被宿主发现根收录，经 `description` 触发词自然语言触发。
- D3：~~`readSkillBody` 增加插件目录查找~~——**最终未实现**：命令路径已放弃，技能靠发现链接被宿主发现根收录，`plugin.js` 不读插件技能。
- D4：objective 模板写全四件事（何时用 / 模板 / 已有 goal 处置 / 中断语义），深度按 design.md 的契约。
- D5：不做自动判断，不做跨平台命令。

## Open Questions

- 无。
