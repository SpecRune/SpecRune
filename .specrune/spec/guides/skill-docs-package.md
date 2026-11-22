# 技能包契约：按 Agent Skills 规范攒 `specrune-*` 技能

> 权威出处：Anthropic Agent Skills 的
> [overview](https://platform.claude.com/docs/en/agents-and-tools/agent-skills/overview)
> 与
> [authoring best practices](https://platform.claude.com/docs/en/agents-and-tools/agent-skills/best-practices)。
> 本文件只登记**本仓自己加的判据**与**已发生的偏离**；官方原文仍是上位依据，
> 措辞以官方站点为准。

## 1. 范围与触发

改动 `core/internal/specrune/assets/skills/` 下任何技能正文之前读本节。新加技能、
拆 references、改 description、合并技能职责都触发。

**不覆盖**：宿主插件包里的斜杠命令正文（`plugins/{opencode/commands,pi/prompts,claude/commands}/`，不是技能）与
`core/internal/specrune/assets/skills/specrune-board/assets/specrune-board.html`
（资产不是指令）。

## 2. 签名

```go
// core/internal/specrune/assets/embed.go
func Skills() []SkillFile   // fs.WalkDir("skills")；Rel 可以是 references/<name>.md
type SkillFile struct { Name, Rel, Content string }
```

宿主发现面只有 `name` 与 `description` 两个键（`core/internal/specrune/doctor_skills.go`
的 `skillFrontmatter`）；正文与 references 由 `specrune init` / `update` 落盘。

## 3. 契约

| # | 契约 | 判据来源 |
|---|---|---|
| K1 | `description` 非空、≤ **1024 字节**、不含 `<` `>` 标签形态 | 官方 1024 characters；取字节数是更保守的一端 |
| K2 | `description` = 「做什么」+「何时用」两要素，第三人称 | 官方 |
| K3 | 触发词（`/` 手势、中文触发词、`NOT for` 边界）不得在压缩描述时丢失 | 本仓加：描述是唯一的自动唤醒面 |
| K4 | 正文里提到的 references 目录下文件必须真实存在 | 官方 progressive disclosure；本仓加闸门 |
| K5 | references 只允许一层（一个文件直接放在 references 目录下，不再套子目录） | 官方 "Keep references one level deep" |
| K6 | 技能正文 < 500 行；超出才拆 | 官方 |
| K7 | 技能里不硬编码 workflow 的 step 编号（`Phase 2 step 2.2` 之类） | req:consistency#workflow-surface-consistency；编号由模板决定，`--step` 对不存在的编号返回空且退出 0 |
| K8 | **项目状态路由的唯一权威在项目 `.specrune/workflow.md`**；`specrune-next` 技能与同名命令只提供通用加载指引，不复制状态表、步骤编号或项目流程正文。**宿主命令不得复述同名技能的正文**：两者同名时宿主执行技能（见 §5 反例），命令副本永不执行却会独立漂移 | SpecRune 资产会被复制到外部项目；项目可自定义状态、阶段和步骤，入口副本不得形成第二份真值；命令复述正文则是第二份死副本，issue SpecRune/SpecRune#119 |
| K9 | 改名必须为**每个安装落位**登记迁移：技能目录用 `MigrationRenameDir`，覆盖 `<project>/.agents/skills`、`<project>/.claude/skills`、历史 `<project>/.pi/skills`；命令文件用 `MigrationRename`，覆盖 `<project>/.opencode/commands/specrune`、`<project>/.pi/prompts`、`<project>/.claude/commands`。漏一条不会让现有测试变红，只会让用户侧旧名残留 | 本仓加：10-28-rename-continue-to-next；守护 `TestContinueRenameMigrationsRegistered`（命令文件六个落位）与 `TestSkillRenameCoversAllInstallRoots`（技能目录三个根） |
| K10 | 子代理角色技能的 description 不得排除该子代理；agent 模板必须点名加载技能，并给出宿主 skill 工具优先、直接读 `<skills-root>/<name>/SKILL.md` 兜底、不可用即停的路径 | req:injection-chain#subagent-skill-loading；守护 `TestSubagentTemplatesLoadRoleSkill` |

**K7 的边界**：说的是**引用 workflow 步号**，不是技能自己的 Steps 1..N。技能内部
流程可以编号；`--step <X.X>` 这种占位符也不算违规。

## 4. 校验与错误矩阵

| 条件 | 结果 | 谁负责发现 |
|---|---|---|
| `description` 超 1024 字节 | 宿主截断，触发词可能被切掉 | `TestSkillDescriptionsFitHostBudget` |
| `description` 含未加引号冒号加空格 | DSH 宿主静默丢弃整个技能 | `specrune doctor`（`doctor_skills.go`） |
| SKILL.md 指向不存在的 reference | 读了 404，细节层形同虚设 | `TestSkillReferencesResolve` |
| references 嵌套第二层 | 模型可能只读前半截 | `TestSkillReferencesStayOneLevelDeep` |
| 命令正文丢了终态分支 | 会话开始时无从路由 | `TestTerminalStatusesHaveRoutingBranches` |
| 技能正文改了而安装副本没跟 | 用户拿到旧版 | `TestSpecCheckGateRepoInstalledSkillsMatchEmbeddedSource` |
| 命令正文改了而安装副本没跟 | 用户敲到的还是旧命令 | `TestSpecCheckGateRepoInstalledCommandsMatchEmbeddedSource` |

## 5. 正例 / 基例 / 反例

- **正例**（拆 references）：把「只在某一分支才需要」的细节段原文搬到
  `references/<topic>.md`，SKILL.md 留一句指向 + 触发条件。例：
  `core/internal/specrune/assets/skills/specrune-brainstorm/references/coverage-checklists.md`、
  `core/internal/specrune/assets/skills/specrune-update-spec/references/code-spec-shape.md`。
- **基例**（不拆）：`specrune-before-dev` 约 60 行全是要用的契约，没有可下沉的
  分支——不拆是对的，别为凑行数而拆。
- **反例**（借拆分藏内容）：把「触发即要用」的步骤顺序或闸门搬进 reference，
  等于让模型多一次读盘才拿到必须知道的东西，违反 progressive disclosure 的本意。
- **反例**（命令复述技能正文）：`plugins/claude/commands/specrune-finish-work.md`
  曾把 `core/internal/specrune/assets/skills/specrune-finish-work/SKILL.md` 的 65 行正文抄进同名命令，
  两份只差 frontmatter、一行 Project gate 与一句 update-spec 指引
  （issue SpecRune/SpecRune#119，0.10.0 与 0.10.1 均如此）。Claude Code 的官方
  规则是同名时执行技能（`A skill and a file in .claude/commands/` → the skill），
  所以命令那份**永不执行**，却会在每次改技能时作为第二份副本独立漂移。命令正确
  的形态是指向技能，并交代技能缺失时如何安装（`specrune skills install
  --adapter claude --scope <scope>`）。

## 宿主命令与同名技能的优先级 {#host-command-vs-skill}

两者同名时宿主执行**技能**，命令被遮蔽。由此推出两条判据：

- 命令正文若与技能重复，重复部分永不执行——它不是冗余的保险，是死副本。
- 命令仍有存在价值，但只剩两种：在技能未安装时让 `/` 菜单里能看到这个入口名，
  以及告诉用户怎么把技能装上。因此命令应写成指针，并覆盖「技能缺失」这一状态，
  而不是重构流程本身（半途收尾——归档了却没记录——比不做更糟）。

## 6. 守护机制与必测项

技能契约相关的守护测试：

| 测试 | 断言点 |
|---|---|
| `TestSkillDescriptionsFitHostBudget` | 每个 SKILL.md 的 description 逐条 ≤1024 字节、非空、无尖括号。**现行份数只从这条命令取**：`Get-ChildItem -Recurse -Filter SKILL.md core/internal/specrune/assets/skills \| Measure-Object`（2026-10-24 实测 11，10-24 删除 specrune-start 与 specrune-session-insight 后；安装副本 `.agents/skills` 同为 11） |
| `TestSkillReferencesResolve` | 每处 references 链接在同技能下存在 |
| `TestSkillReferencesStayOneLevelDeep` | references 目录下不出现更深路径 |
| `TestBrainstormSkillDeclaresCoverageTaxonomy` | 覆盖清单在 SKILL.md **或其引用的 reference** 中（读取面拼接） |
| `TestFinishWorkRecordsBeforeArchive` | 命令正文里 record 早于 archive（finish-work 模板 + `.pi` / `.opencode` 副本） |
| `TestRecapOrderAcrossSurfaces` | 同一顺序在其余受管文本里一致：next 技能（assets + `.agents`）、`quality-guidelines.md` 的「顺序」条、joiner PRD 的 Completion 块；check 技能只断言交回 `specrune-finish-work`。**必读样本（assets 与 spec）缺失即红，安装副本缺失才跳过**——整体跳过会让守护静默变绿，看起来还在、实际从未跑过 |
| `TestContinueRenameMigrationsRegistered` | 0.7.5 六个安装落位的 `From → To` 精确匹配且 `Version` 为 `0.7.5`：三个技能根用 `MigrationRenameDir`、三个命令落位用 `MigrationRename`；类型错或漏一条即红 |
| `TestSkillRenameCoversAllInstallRoots` | 每个 live 技能改名都在 `.agents` / `.claude` / `.pi` 三个技能根各有一条目录迁移；漏一个根即红（K9） |
| `TestSubagentTemplatesLoadRoleSkill` | 五平台 implement / check 模板都点名加载 `specrune-before-dev` / `specrune-review`，含 `.agents/skills/` 兜底与 `skill unavailable` 停止指令；漏一条即红 |

**故意不做的**：真模型 eval（触发是否命中只能靠宿主行为观察）。结构断言只保证
「合规且含触发词」，不保证「会唤醒」。

## 7. Wrong vs Correct

```markdown
<!-- Wrong：把 workflow 编号写进技能描述，模板一换就指向别处 -->
description: ... Use at Phase 2 step 2.2, when asked to review ...

<!-- Correct：写角色，不写编号 -->
description: ... Use when asked to review or verify recent changes, when the
task's implementation is done but unverified, or before committing.
```

判据：**技能里出现 `Phase N step N.N` 就是错的**，除非它是在说明「这些编号因模板
而异」——`specrune-next` 的那一段正是唯一的例外。
