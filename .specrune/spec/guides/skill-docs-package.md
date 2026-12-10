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

**本节不覆盖**：`core/internal/specrune/assets/skills/specrune-board/assets/specrune-board.html`
（资产不是指令），以及宿主插件包里的斜杠命令——三平台命令一致收成**薄指针**，正文一律
回到技能，命令的文件形态归 K11，本节只讲技能正文怎么攒。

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
| K7 | 技能里不硬编码 workflow 的 step 编号（`Phase 2 step 2.2` 之类） | req:workflow-surface-consistency#contract；编号由模板决定，`--step` 对不存在的编号返回空且退出 0 |
| K8 | **项目状态路由的唯一权威在项目 `.specrune/workflow.md`**；`specrune-next` 技能与同名命令只提供通用加载指引，不复制状态表、步骤编号或项目流程正文 | SpecRune 资产会被复制到外部项目；项目可自定义状态、阶段和步骤，入口副本不得形成第二份真值 |
| K9 | 改名必须为**每个安装落位**登记迁移：技能目录用 `MigrationRenameDir`，覆盖 `<project>/.agents/skills`、`<project>/.claude/skills`、历史 `<project>/.pi/skills`；命令文件用 `MigrationRename`，覆盖 `<project>/.opencode/commands/specrune`、`<project>/.pi/prompts`、`<project>/.claude/commands`。漏一条不会让现有测试变红，只会让用户侧旧名残留 | 本仓加：10-28-rename-continue-to-next；守护 `TestContinueRenameMigrationsRegistered`（命令文件六个落位）与 `TestSkillRenameCoversAllInstallRoots`（技能目录三个根） |
| K10 | 子代理角色技能的 description 不得排除该子代理；agent 模板必须点名加载技能，并给出宿主 skill 工具优先、直接读 `<skills-root>/<name>/SKILL.md` 兜底、不可用即停的路径 | req:subagent-dispatch#subagent-skill-loading；守护 `TestSubagentTemplatesLoadRoleSkill` |
| K11 | **claude / opencode / pi 的每条命令都是薄指针**（claude 把技能按同名并列进 `/` 列表；pi 另注册 `/skill:<name>`；opencode 用 `specrune/` 命名空间）。正文点名目标技能并给出技能落位（claude 先给 `<项目>/.claude/skills/<name>/SKILL.md` 与 `~/.claude/skills/...`，跨宿主的 `.agents/skills` 只作兜底；opencode 与 pi 直接给 `.agents/skills` / `~/.agents/skills`）、技能缺失时给出本宿主的 `specrune skills install --adapter <claude\|opencode\|pi>`、不复制正文步骤。`start` 与 `next` 都指向 `specrune-next`（`specrune-start` 技能于 10-24 删除），`finish-work` 指向 `specrune-finish-work`。**每个薄指针命令**的 `description` 必须与目标技能逐字一致 | issue #119：命令由插件安装器落盘、技能由 `specrune skills install` 落盘，两条升级路径各自漂移；`--force` 还会把用户收敛过的副本覆盖回旧全文。守护 `TestCommandsAreThinPointers`、`TestClaudeFinishWorkCommandIsThinPointer`、`TestRepoInstalledCommandsMatchPluginSources` |
| K12 | 嵌入技能的 .md（SKILL.md 与 references）**不得点名只存在于 SpecRune 源仓库的路径**：`core/internal/`、以 `_test.go` 结尾的路径 token、`cmd/specrune/`、`.specrune-ablation`。规则、方法与「由哪条检查守住」可以下发；「去读本仓库某个文件」的指针不行——技能装进下游项目后那个路径不存在，也无从查到。清单只收机器判得定、存量零误报的片段；`.specrune/tasks/` 是下游合法路径，不在其中 | 本仓加：技能资产会被复制到外部项目（K8 的前提）；出自任务 12-08-agent-text-audit 的文本审核，它守护的三条预算规则以入库的预注册与评分卡为凭据（见附录）。守护 `TestAgentTextHasNoSourceRepoPaths`；判定函数的反例由 `TestAgentTextSourceRepoPathsDetectsViolations` 锁住 |

**K7 的边界**：说的是**引用 workflow 步号**，不是技能自己的 Steps 1..N。技能内部
流程可以编号；`--step <X.X>` 这种占位符也不算违规。

**K12 对维护者的提醒**（只记在这里，不下发）：别往
`core/internal/specrune/assets/skills/specrune-meta/references/agent-text-budget.md` 加回某个仓库的
实现路径和实验计数——技能随二进制进任何仓库，那些东西在下游不存在。「实现路径」这一面
由 K12 的守护测试判定，不必再写成散文；实验计数留在下面的附录。

## 4. 校验与错误矩阵

| 条件 | 结果 | 谁负责发现 |
|---|---|---|
| `description` 超 1024 字节 | 宿主截断，触发词可能被切掉 | `TestSkillDescriptionsFitHostBudget` |
| `description` 含未加引号冒号加空格 | DSH 宿主静默丢弃整个技能 | `specrune doctor`（`doctor_skills.go`） |
| SKILL.md 指向不存在的 reference | 读了 404，细节层形同虚设 | `TestSkillReferencesResolve` |
| references 嵌套第二层 | 模型可能只读前半截 | `TestSkillReferencesStayOneLevelDeep` |
| 技能正文改了而安装副本没跟 | 用户拿到旧版 | `TestSpecCheckGateRepoInstalledSkillsMatchEmbeddedSource` |
| 命令改了而仓库安装副本没跟 | 本仓 dogfood 敲到的还是旧命令 | `TestRepoInstalledCommandsMatchPluginSources` |
| 技能正文点名了只存在于 SpecRune 源仓库的路径 | 下游 agent 照着去找，文件不存在；规则等于没下发 | `TestAgentTextHasNoSourceRepoPaths` |

## 5. 正例 / 基例 / 反例

- **正例**（拆 references）：把「只在某一分支才需要」的细节段原文搬到
  `references/<topic>.md`，SKILL.md 留一句指向 + 触发条件。例：
  `core/internal/specrune/assets/skills/specrune-brainstorm/references/coverage-checklists.md`、
  `core/internal/specrune/assets/skills/specrune-update-spec/references/code-spec-shape.md`。
- **基例**（不拆）：`specrune-before-dev` 约 60 行全是要用的契约，没有可下沉的
  分支——不拆是对的，别为凑行数而拆。
- **反例**（借拆分藏内容）：把「触发即要用」的步骤顺序或闸门搬进 reference，
  等于让模型多一次读盘才拿到必须知道的东西，违反 progressive disclosure 的本意。

## 6. 守护机制与必测项

技能契约相关的守护测试：

| 测试 | 断言点 |
|---|---|
| `TestSkillDescriptionsFitHostBudget` | 每个 SKILL.md 的 description 逐条 ≤1024 字节、非空、无尖括号。**现行份数只从这条命令取**：`Get-ChildItem -Recurse -Filter SKILL.md core/internal/specrune/assets/skills \| Measure-Object`（2026-10-24 实测 11，10-24 删除 specrune-start 与 specrune-session-insight 后；安装副本 `.agents/skills` 同为 11） |
| `TestSkillReferencesResolve` | 每处 references 链接在同技能下存在 |
| `TestSkillReferencesStayOneLevelDeep` | references 目录下不出现更深路径 |
| `TestBrainstormSkillDeclaresCoverageTaxonomy` | 覆盖清单在 SKILL.md **或其引用的 reference** 中（读取面拼接） |
| `TestFinishWorkRecordsBeforeArchive` | `specrune-finish-work` 技能里 record 早于 archive（技能 + `.agents` 安装副本；命令是薄指针，不再持有步骤） |
| `TestRecapOrderAcrossSurfaces` | 同一顺序在其余受管文本里一致：next 技能（assets + `.agents`）、`quality-guidelines.md` 的「顺序」条、joiner PRD 的 Completion 块；check 技能只断言交回 `specrune-finish-work`。**必读样本（assets 与 spec）缺失即红，安装副本缺失才跳过**——整体跳过会让守护静默变绿，看起来还在、实际从未跑过 |
| `TestContinueRenameMigrationsRegistered` | 0.7.5 六个安装落位的 `From → To` 精确匹配且 `Version` 为 `0.7.5`：三个技能根用 `MigrationRenameDir`、三个命令落位用 `MigrationRename`；类型错或漏一条即红 |
| `TestSkillRenameCoversAllInstallRoots` | 每个 live 技能改名都在 `.agents` / `.claude` / `.pi` 三个技能根各有一条目录迁移；漏一个根即红（K9） |
| `TestSubagentTemplatesLoadRoleSkill` | 五平台 implement / check 模板都点名加载 `specrune-before-dev` / `specrune-review`，含 `.agents/skills/` 兜底与 `skill unavailable` 停止指令；漏一条即红 |
| `TestCommandsAreThinPointers` | 三平台每条命令：三份文件必须齐、目标技能真实存在（`start`/`next` → `specrune-next`，`finish-work` → `specrune-finish-work`）、正文给出本宿主技能根与 `specrune skills install --adapter <host>`、不出现别的 adapter 或别的宿主根、CLI 调用只允许 `skills install`、frontmatter `description` 与目标技能逐字一致（K11）；检查条数必须等于三宿主 × 三命令。`.agents` 兜底只对 claude 断言，`~` 全局路径不校验 |
| `TestClaudeFinishWorkCommandIsThinPointer` | Claude Code 的 `plugins/claude/commands/specrune-finish-work.md` 指向技能正文：正文出现技能名与 `<项目>/.claude/skills/specrune-finish-work/SKILL.md` 这个落位、不含 `specrune context --mode record` / `specrune session record` / `specrune task archive`、技能缺失时给出 `specrune skills install --adapter claude`（K11） |
| `TestRepoInstalledCommandsMatchPluginSources` | 仓库 dogfood 安装副本 `.opencode/commands/specrune/*.md`、`.pi/prompts/specrune-*.md` 与 `plugins/` 对应源逐字节一致；缺失或不一致即红 |
| `TestAgentTextHasNoSourceRepoPaths` | 嵌入技能的每个 .md 不含 K12 的源仓库路径片段；命中即红，报错点名文件、行号、片段与改法；一个文件都没检查到也红。判定函数 `sourceOnlyPaths` 的反例由 `TestAgentTextSourceRepoPathsDetectsViolations` 锁住：四类片段各一条必须被抓到，`.specrune/tasks/` 下的证据路径、用户项目自己的示例路径与裸后缀必须放过（K12） |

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

## 附录

### K12 与 agent 文本规则的凭据

`core/internal/specrune/assets/skills/specrune-meta/references/agent-text-budget.md` 的三条规则
（能由检查判定的不写成散文、按需查阅的 skill 不进默认注入、删明显冗余）不是口味，来自任务
12-08-agent-text-audit 的一次盲评对照实验。判定规则写定在任何一次正式运行之前，此后只允许追加
偏离记录：

| 凭据 | 内容 | 路径 |
|---|---|---|
| 预注册 | 问题、条件、运行协议、评分、判定规则、泄漏审计 | `.specrune/tasks/archive/2026-12/12-08-agent-text-audit/eval/preregistration.md` |
| 最终评分卡 | 盘点、可强制面、主结果、泄漏审计、处置 | `.specrune/tasks/archive/2026-12/12-08-agent-text-audit/eval/scorecard-final.md` |

实测要点（口径、单值与局限以评分卡为准）：

- 177 个文件、约 1.8 MB 文本盘出 1,582 条主张：782 条重复、221 条可强制、579 条判断。
  221 条可强制主张迁入 14 个守护测试与 lint，179 行被接管的散文删除；这一半不依赖实验结果。
- 实验：2 个历史任务 × 3 种条件（A 全量 / B 领域 / C 最小根指令），每个条件按预注册跑
  3 次隔离重复，盲评打分。所有「更大文本集」的收益都未达预先定下的 +2 分门槛（最大
  +1.72，p≥0.33）。精简版是另跑的复现条件 A′（只在 A 的种子上替换被删改的文本文件），
  与完整版 A 对比，在两个任务上都不劣于它（−0.53 / +0.23）。有效重复只有 2–3 例（A′ 在
  T2 是 2/3，另一次因泄漏判无效），结论是低置信的。
- 泄漏审计：按需文本几乎不被打开——一个条件下 47 个 agent 文本文件一次都没被读；
  被稳定打开的是入口型文本（根指令、入口索引、`specrune-meta` 技能）。

这两份凭据随任务归档入库（`.specrune/.gitignore` 只放行这两个文件名）；装置脚本、中间数据与
逐条台账体积大且可复现，不入库。它们一旦被删，本页的路径引用会让 `specrune specs --check` 变红。

K12 守的是同一份审核里机器判得定的「路径」一面。`core/internal/specrune/agenttext_gate_test.go`
里的其余四个门禁同出自任务 12-08-agent-text-audit：`TestAgentTextBudgets`（体积棘轮）、
`TestAgentTextHasNoLiveLineAnchors`（裸行号）、`TestAgentTextHasNoAbsenceSelfReports`（缺席自述）、
`TestAgentTextHasNoPlaceholders`（占位符条目与空标题）。
