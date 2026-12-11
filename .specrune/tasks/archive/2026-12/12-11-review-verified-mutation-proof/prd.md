# specrune-review：verified 要有变异证据（接手 PR #157）

## Goal

把「`verified` 需要变异证据」做进 SpecRune 的 review 闭环，并让所有复述这条规则的地方保持一致：技能（含
`references/`）、规范、两套 workflow 模板与安装副本、五宿主 check 子代理定义。规则范围是**修复改变了运行时行为的
blocker/major**：fresh 轮确认之外，还要把修复改坏一次、看到用例红在断言上；没有变异证据的修复停在 `fixed`。变异并
逐字节还原不算编辑；只读角色把变异交回主会话；不新增终态词。结果：下游项目的 review 不再「测试绿着就判 verified」，
本仓库的技能、规范、模板说的是同一件事。

## Confirmed Facts

行号与字节以 master `562be18d`（2026-12-11）为准。

### 来源与已定方向

- PR #157（`52mzd`，提交 `41e60761`，基线 `55b81bbc`，2026-12-08）改了三份 `specrune-review/SKILL.md`：`verified` 收紧为
  「fresh 轮确认 + 变红的变异」，没有变异证据停在 `fixed`，纯文字修复例外 `verified (prose)`，Round 模板加 `Mutations:` 行。
  issue #155（同一作者，OPEN，无评论）是它的提问版。
- 维护者评审意见（`jsfaint`，2026-12-11T00:38Z，PR #157 评论）已定方向：**接线要做，先不合并**。六点：
  (1) 变异由 fresh 轮亲手做，与 Green 第 2 条「唯一允许写 `review.md`」及 check 边界冲突——要写明变异-还原不计入编辑，
  条件是轮末工作区 diff 与开始时一致；只读角色把变异交回主会话；(2) 一刀切会让没有行为可改坏的修复永远收不了口——
  变异只要求**修复改变了运行时行为的 blocker/major**，其余靠 fresh 轮读 diff；(3) 去掉 `(prose)`：规则收窄后不需要，
  且模板面包屑的终态枚举是 `verified / rejected / deferred`；(4) 对 `testing-guidelines` 的引用是悬空的——技能给下游用，
  判据一句话直接写进技能；(5) 补操作细节：谁做、怎么还原（不能冲掉未提交的修复）、还原后 diff 逐字节一致，
  `Mutations:` 带 `file:line`；(6) 案例打折只影响 PR 描述。另列同步点：`phase2-review.md:13/:40`、`subagents.md:208`、
  `scaffold.go:568`、`workflowtemplates.go:281`、`.specrune/workflow.md:399`。分工原为「作者改技能，我们接规范与模板」；
  作者在评论后无新提交。用户 2026-12-11 决定：全部由本仓库接手做对。
- **作者 13:08（`05:08Z`）重做了一版**（`0c0ec2eb`）：范围收到行为类 blocker/major、去掉 `(prose)`、判据不再引用
  `testing-guidelines`，但把「谁做变异」改成「只有主会话在两轮之间做」，证据挂轮级 `Mutations:` 且不带 `file:line`，对照用
  `git status` 而非 diff；SKILL.md ≈ 13348 B 仍超预算；第 6 条（规范与模板同步）按他所说交给我们。13:20 以用户账号留言
  告知连技能一起接手（`pull/157#issuecomment-7610849558`）。**用户裁决（2026-12-11）：修复方自证**——
  implement 子代理或 inline 的主会话修完行为类 blocker/major 后，拿出「测试能抓到这个 bug」的证据：修复前测试因预期
  原因红，或事后改坏一次看到用例红在断言上，二选一，写进该 finding 的 fix 记录；fresh 轮读到证据才标 `verified`。
  check 轮因此保持零写入，不需要「变异不算编辑」的豁免，五宿主 check 定义不用改。
- 账本统计（维护者意见，63 份归档 `review.md` / 453 条 finding / 152 条 `verified`）：代码·blocker+major 35、代码·minor+nit 66
  （过半没有可改坏的断言）、纯文字 51。本会话粗数现为 65 份 / 501 条 finding 标题 / 189 条 `- R<n> verified` 事件（口径不同，
  量级一致）。

### 为什么 PR 不能直接合

- PR 基线没有 `TestAgentTextBudgets`（#153 之后才有）。在临时 worktree 上把 master 试合并进 `41e60761`：
  `--- FAIL: TestAgentTextBudgets/skills  .agents/skills/specrune-review/SKILL.md 12702 字节，超出单文件上限 12288`
  （`core/internal/specrune/agenttext_gate_test.go`，`agentTextClasses.skills.perFile = 12288`）。master 现状 12131 B，**余量 157 B**；
  skills 总量 106891 / 112640。`classDocs` 递归 `.agents/skills` 下全部 `.md`，`references/` 也计入。
- 三个被改文件在基线与 master 是同一 blob（`4dcd4a03`），无文本冲突；`specs --check` 在试合并树上通过。
- 技能包契约 `req:guides/skill-docs-package`：K4 references 必须真实存在、K5 只一层、K6 正文 < 500 行、K12 不得点名只存在于
  SpecRune 源仓库的路径。PR 文本里「the general rule at the top of `testing-guidelines`」对下游是悬空指针（守护测试不判它，K12 的
  维护者提醒同样适用）。

### 复述这条规则的面（都要同步）

| 面 | 位置 | 现状 |
|---|---|---|
| 技能（三份逐字节一致） | `.agents/skills/specrune-review/SKILL.md`、`core/internal/specrune/assets/skills/specrune-review/SKILL.md`、`plugins/claude/skills/specrune-review/SKILL.md` | Status 规则 L89-92；Every round L98-104；Green L110-125；Sub-agent boundaries L19-27；Cloud mirror 节约 1.3 KB |
| 规范（权威） | `.specrune/spec/phase2-review.md:13`（R1 状态机）、`:40`（R3 第 4 条，枚举不变）；`.specrune/spec/subagents.md:207-208` | 「verified（fresh 轮确认）」「确认修好的标 verified」 |
| 模板正文 | `core/internal/specrune/scaffold.go:571-582`（native 2.2 review）、`:590-600`（native 2.3 fix）；`core/internal/specrune/workflowtemplates.go:279-293`（tdd 2.4 review）、`:295-300`（tdd 2.5 fix） | review 写「the next fresh round verifies the fix」；fix 写「修复方修并追加 fix 记录，不关闭 finding」——不说留证据；终态枚举 L568 / L280-281 不变 |
| 安装副本 | `.specrune/workflow.md:390-413`（2.2）、`:421-431`（2.3） | 见下「现存状态」 |
| check 子代理定义 | 源 `plugins/{pi,opencode,claude,dsh}/agents/specrune-check.md`、`plugins/codex/agents/specrune-check.toml`；安装副本 `.pi/agents/`、`.opencode/agents/`、`.codex/agents/` | 复述「writing `review.md` is the only permitted write」——check 零写入不变，**不改** |
| 面包屑块 | 两套模板的 `[workflow-state:in_progress*]` | 不含 verified 定义，不动（≤ 6 行约束） |

### 守护测试现状

- `TestPhase2ReviewLoopContract`（`workflow_consistency_test.go`）：两套模板 review 步骤正文必须含 16 个关键句。
- `TestCheckAgentsCarryReviewLoopContract`（`agents_consistency_test.go`）：五宿主源与三份安装副本必须含 13 个关键句；
  `TestAgentInstallCopiesMatchPluginSources` 锁安装副本与源逐字节一致。
- `agents_consistency_test.go`：`specrune-review` 文本必须含 check 子代理边界短语（含 `verified`）与 description 关键词。
- 技能副本：`TestSkillCopiesMatchClaudePlugin`、`TestSpecCheckGateRepoInstalledSkillsMatchEmbeddedSource`。
- 技能资产：`TestSkillReferencesResolve`、`TestSkillReferencesStayOneLevelDeep`；文本闸门 `TestAgentText*`（预算、裸行号、占位符、
  缺席自述、源仓库路径）。
- 「技能与规范钉在一起」的先例：`TestSpecCheckGateWriteTimeConflictConventionMatchesSkill`（`speccheck_gate_test.go:654`）——
  只锁稳定 token，不锁逐字措辞；技能不点名本仓契约锚点。

### 先例与现存状态

- 任务 `11-08-review-fix-loop` 是上一次同批改这条规则：技能源 → 两套模板 → 安装副本 → 五宿主 check agent → 守护测试 → 规范
  （其 `implement.md` 步骤 1–7）；安装副本「通过 `specrune workflow --template native --force` 或等价写入刷新哈希，不手改」。
- references 拆分先例：`specrune-update-spec/references/code-spec-shape.md`、`specrune-brainstorm/references/coverage-checklists.md`、
  #153 的 `specrune-meta/references/agent-text-budget.md`——三处同步，`assets.Skills()` 用 `fs.WalkDir` 自动收集，无额外登记点。
- **安装副本现存状态**：`.template-hashes.json` 记的 workflow 哈希（`8724dfc7…`）= 当前 CLI 模板渲染结果的 sha256；安装副本比模板
  **多 3 行**（`bdea3375`，2026-12-06，只改了 `.specrune/workflow.md` 与 `quality-guidelines.md`，没改模板源）——「归档提交随 PR
  一起合并」。所以哈希不一致是如实状态，工具据此把它当用户改过的文件保护。刷新安装副本**不能 `--force`**，只同步新增的一句；
  `workflow sync --check` 现在通过。

## Requirements

1. **规则定稿**（技能源与规范是同一规则的两侧，措辞一致）：
   - `verified`：fresh 轮确认修复成立；修复改变了运行时行为的 blocker/major 还要有**修复方留下的证据**——修复前测试因预期
     原因红（test-first），或事后把修复改坏一次、看到用例红在断言上（红在编译上不算），**二选一**。证据写进该 finding 的
     fix 记录下一行 `Proof:`。没有证据的这类修复停在 `fixed`。
   - 其余 finding（minor/nit；没有行为可改坏的修复，如改名、注释、文案、规范句子）fresh 轮读 diff 确认即可。
   - 终态枚举不变（`verified / rejected / deferred`），不新增 `(prose)`。
   - 谁是修复方：主会话派发的 implement 子代理，或 inline 模式的主会话。check 轮零写入不变：读证据（测试存在、`file:line`
     确是修复处、套件现在绿），可重跑测试，不重做变异；证据不足则 reopen 并说明。
   - 修复方的还原纪律（事后变异时）：只还原自己改的那一处，不得用会冲掉未提交修复的方式（`git checkout -- .`、`git stash`、
     `git reset --hard`）；中途失败先还原再继续；还原后 `git diff` 与 `--cached` 和变异前**逐字节一致**。
   - `Proof:` 行带 `file:line`、测试名与红在哪个断言。
2. **技能**：规则本体留在 `SKILL.md`（Status、Every round 第 1 步、Fix rounds、账本示例的 `Proof:` 行）；操作细节下沉
   `references/mutation-proof.md`；为腾预算把 Cloud mirror 节**纯搬运**到 `references/cloud-mirror.md`，SKILL.md 留一句触发条件。
   在作者 `0c0ec2eb` 的文本基础上改：保留他「绿着不等于修好」的解释段，补判据句、`file:line`、逐字节对照。
   `SKILL.md` ≤ 11788 B；不点名 `testing-guidelines` 与 SpecRune 源仓库路径；三份副本逐字节一致。
3. **规范同步**：`phase2-review.md` R1 状态机改写、新增 R7「变异证据」（谁做、怎么算、只读角色、成本边界）、守护机制节登记；
   `subagents.md:207-208` 改写；`index.md` 的 phase2-review 行覆盖范围补「变异证据」。
4. **流程面同步**：两套模板各加两处半句——review 步骤（native 2.2 / tdd 2.4）：行为类 blocker/major 的修复有 `Proof:` 行
   才能标 `verified`；fix 步骤（native 2.3 / tdd 2.5）：修复方修完这类 finding 后记下 `Proof:` 行（先红或变异），仍不关闭
   finding。安装副本 `.specrune/workflow.md` 同步这两处、保留 `bdea3375` 的 3 行定制、不手改哈希；五宿主 check 子代理定义不动。
5. **守护**：新增 Go 测试把技能源、references、规范、两套模板与安装副本钉在一起，只锁稳定 token；先看它在故意移除 token
   时变红。
6. **对外**：本任务的 PR 合并后，回复 PR #157（致谢、指向本 PR、关闭或请作者关闭）与 issue #155，内容经用户过目后以用户账号发出。
7. 全程不手改 `.template-hashes.json`；不改 `task finish`、task schema、CLI。

## Acceptance Criteria

- [x] 技能：三份副本逐字节一致；`.agents/skills/specrune-review/SKILL.md` ≤ 11788 B；`references/mutation-proof.md` 与
      `references/cloud-mirror.md` 在三处存在且只一层；两份 references 与 SKILL.md 均不含 `testing-guidelines`、`core/internal/`、
      `_test.go`、`cmd/specrune/`。
- [x] 规则文本：技能源与 `phase2-review.md` 都能 grep 到 `Proof:`、`file:line`、`red on an assertion`、`build does not count`、
      `byte-for-byte`、`blocker/major`；技能源、规范、两套模板、安装副本都不出现 `(prose)`。
- [x] 同步面：两套模板的 review 与 fix 步骤正文、`.specrune/workflow.md` 的对应两处都含 `Proof:` 规则（fix 步骤含 `mutation`）；
      安装副本仍保留「归档提交随 PR 一起合并」3 行；五宿主 check 定义与其安装副本逐字节未动；`specrune workflow sync --check` 通过。
- [x] 守护与闸门：新守护测试在任一处 token 被移除时变红（负例实测并记入 review.md）；`go test ./internal/specrune/` 全过
      （含 `TestAgentText*`、`TestSkillReferences*`、`TestPhase2*`、`TestCheckAgents*`）；`task pr` 全链通过。
- [x] 对外：PR #157 与 issue #155 的回复草稿经用户过目定稿（发出需要本任务的 PR 链接，放在归档之后；合并后关闭二者）。

## Out of Scope

- 给 `task finish` 加硬闸门、改 task schema 或新增 CLI（`req:phase2-review#phase2-review-non-goals`）。
- 把变异要求扩到 minor/nit 或没有行为可改坏的修复。
- 把安装副本里的 3 行本仓库定制提升进模板源（另议）。
- PR #157 描述层面的「案例打折」讨论（留给对外回复一句话带过）。
- 其他技能的同类规则；`.template-hashes.json` 的手工修改。

## Open Questions

无。合并前是否先留言告知作者——已答并已发（13:20）。谁拿出变异证据——已答：修复方自证，先红或变异二选一。

## 覆盖清单（规划自检）

| 类别 | 状态 | 落点 |
|---|---|---|
| 目标与范围 | 覆盖 | Goal / Out of Scope |
| 领域与数据 | 覆盖 | 复述这条规则的面（技能、规范、模板、agent、安装副本） |
| 交互与状态 | 覆盖 | 账本状态机不新增终态；变异-还原与「编辑」的边界；只读角色交回主会话 |
| 非功能质量 | 覆盖 | 技能单文件 ≤ 12288 且余量 ≥ 500 B；agent 定义 ≤ 4096 |
| 集成与依赖 | 覆盖 | 技能随 CLI 下发；本仓库安装副本在新 CLI 装上前会被 `update` 刷回旧文本（dogfood 时序） |
| 边界与失败处理 | 覆盖 | 还原不得冲掉未提交修复；中途失败先还原；只读角色路径 |
| 约束与取舍 | 覆盖 | 范围收窄到行为类 blocker/major；去 `(prose)`；Cloud mirror 下沉腾预算；修复方自证、check 零写入 |
| 完成信号 | 覆盖 | Acceptance Criteria |

隐式需求逐行：崩溃不丢数据——不适用（文本改动，git 管理）；敏感数据——不适用；权限——覆盖（只读角色不越权写，交回主会话）；
审计轨迹——覆盖（`Mutations:` 行带 `file:line` 进 append-only 账本）；失败时用户看到什么——覆盖（守护测试点名缺 token 的文件；
技能写明还原失败先还原再继续）；谁依赖现有行为——覆盖（终态枚举不变，存量账本与模板面包屑不受影响；技能随 CLI 下发）；
可访问性、本地化与合规——不适用（技能英文、规范中文，沿用现状）。
