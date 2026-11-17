# Design — specrune-goal（DSH 专属）

## 架构与边界

只做 DSH 一个宿主。三件东西：

| 件 | 位置 | 职责 |
|---|---|---|
| 技能正文 | `plugins/dsh/skills/specrune-goal/SKILL.md` | 教模型怎么把 SpecRune 任务交给 DSH 的 goal |
| 发现链接 | `plugins/dsh/src/install.mjs` 在 `<DSH_HOME>/skills/<name>` 建相对 symlink | 让宿主发现根扫到技能，支持自然语言触发（**无 slash command**） |
| 安装落盘 | `plugins/dsh/src/install.mjs` 的 `templateFiles()` 加技能目录 | 把正文送到中立目录 `<home>/specrune/skills/specrune-goal/SKILL.md`（`<home>/skills` 只是发现链接） |

不进共享技能根 `.agents/skills/`：那是五宿主共读的资产，DSH 专属内容放进去会让 Claude/Codex/OpenCode/Pi 读到无法执行的指令。

## 数据流

```
用户一句自然语言（「我睡了，按 specrune-goal 跑完这个任务」）
  → 宿主 skill-filesystem 扫 <DSH_HOME>/skills
  → 经发现链接读到 <中立目录>/skills/specrune-goal/SKILL.md
  → 以技能正文注入（skill 工具的 <skill_content>）
  → 模型按正文：读 task current、生成 objective、调 create_goal
  → DSH round-driver 无人值守推进
```

> 命令路径（`/specrune-goal` + `SPECRUNE_COMMANDS`）在最终实现里被放弃：命令注入的
> source 是 `skill-invocation`，而 `create_goal` 需要人类轮，同 turn 内必被拒。改用发现链接
> 后，用户那句自然语言本身就是人类轮，授权问题自然解决。

## 工作流整合（技能正文的动作序列）

用户说一句自然语言（或历史上敲 `/specrune-goal` 命令）后，模型按以下顺序执行；每一步都点名调用的 SpecRune 原语：

| # | 动作 | 调什么 | 失败时 |
|---|---|---|---|
| 1 | 确认有绑定任务 | `specrune task current` | 无任务 → 让用户先 `task create` 或 `task start`，不立 goal |
| 2 | 确认任务在 `in_progress` | `specrune task current` 的状态 | `planning` → 提示先 `specrune task start`；`completed` → 提示先归档 |
| 3 | 读本轮面包屑 | 已在上下文（逐轮注入），不需命令 | 面包屑缺失 → 读 `.specrune/workflow.md` 的 Phase Index |
| 4 | 检查已有 goal | 宿主的 `get_goal`（或 `/goal`） | 按 D4 的分支处置（复用/改指/请用户 rearm） |
| 5 | 立 goal | 宿主 `create_goal`，objective 用模板；把 objective 打进回复让用户看到（透明度，不是授权闸门） | 宿主无 goal 工具 → 明说不可用，不替代 |
| 6 | 被拒时等确认 | 仅当 `create_goal` 被拒（非人类轮）才要用户把 objective 粘贴到 `/goal ` 后 | 用户改主意 → 停止 |
| 7 | 之后每轮 | **只跟随面包屑**：面包屑说派发就派发（`specrune_implement`/`specrune_check` 或 inline 自己做），说收尾就收尾 | 面包屑与任务状态冲突 → 以任务状态为准并报告 |

### 全流程覆盖（Phase 1 / 2 / 3）

goal 可能在任何阶段被立起来，技能必须说明每个阶段做什么、哪些不做：

| 阶段 | 步骤 | goal 驱动下做什么 |
|---|---|---|
| **Phase 1** | 1.0 建任务 / 1.1 需求探索 / 1.2 研究 / 1.3 配置上下文 / 1.4 激活 | **不接管**。若 goal 在 planning 期被立（用户提前离开），技能提示先完成 1.1-1.4；`task start` 之后 goal 才真正有意义 |
| **Phase 2** | 2.1 实现 | ✅ 按面包屑派发 `specrune_implement`（或 inline 自己做） |
| | 2.2 检查（fresh check） | ✅ 每轮**新派** `specrune_check`，不复用上轮记忆；findings 进 `review.md` 台账 |
| | 2.3 修复循环 | ✅ 派 `specrune_implement` 修 open findings，然后**回到 2.2 再派一轮新检查**；修过代码的轮不能算绿 |
| | 2.4 回滚 `[on demand]` | 仅当最后一步把树弄坏且无法前修时；无人值守下**默认不回滚**，blocked 交给用户 |
| **Phase 3** | 3.1 调试复盘 `[on demand]` | 仅当成本明显超预期（反复红、多轮返工）；不写"还需更多测试"这类空话 |
| | 3.2 规格更新 `[required]` | ✅ **必做**：本次引入新契约就更新对应 spec；纯 typo 改动跳过 |
| | 3.3 提交 | ✅ 代码与 spec 一起提交 |
| | 3.4 收尾（record + archive） | ✅ `specrune session record` → `specrune task archive` |

### 为什么必须有一次人类确认（F1，宿主硬约束）

DSH 的 `create_goal` 要求当前 turn 内存在 `source.kind === "user"` 的用户消息（`requireDirectHuman` → `hasDirectHumanInput`，宿主源码注释：「non-human producers must supply their own source rather than inheriting this authority」）。**若走命令路径**（`/specrune-goal`），命令 handler 注入的正文 source 是 `skill-invocation`，只写 `command/run`/`command/done`，不产生用户消息——所以同一 turn 内调 `create_goal` 必然被拒。这正是最终放弃命令、改走发现链接 + 自然语言触发的原因。

三条路只有一条对：

| 方案 | 判定 |
|---|---|
| 把注入 source 改成 `user` | ❌ 语义撒谎，且会让所有命令（start/next/finish-work）都获得人类授权，扩大越权面 |
| handler 内部直接建 goal | ❌ 跨包边界，handler 不在 agent 执行上下文里 |
| **技能要求一次确认轮** | ✅（**仅命令路径下**）用户敲命令 → 模型打印 objective → 用户回一句 → 下一 turn `create_goal`。改用自然语言触发后这一轮不再需要（见下） |

**副产品**：确认轮让"无人值守"变成一次显式承诺，而不是模型自作主张——正好补上回退前那套自动判断缺的东西。

**最终实现的简化（无命令后）**：既然放弃命令路径、改走发现链接 + 自然语言触发，用户那句
「我睡了，按 specrune-goal 跑完这个任务」本身就是 `source.kind === "user"` 的人类轮，
`create_goal` 可在同一 turn 直接调，**不再需要独立的命令确认轮**。`SKILL.md` 仍要求把
objective 打在回复里让用户看到，但那是透明度，不是授权闸门。

**门槛与 Phase 3 的关系**：objective 的完成门槛是「验收全满足 + `task finish` 成功 + **已归档**」。3.1/3.2/3.3 都在归档之前，所以门槛天然逼着它们完成——但技能正文要**点名**这三步，否则模型只看到"归档"会跳过前置。

**break-loop 与 update-spec 的调用方式**：两者都是技能，不是命令。goal round 里模型按需加载：
- 3.1 → `specrune-break-loop` 技能（有 `[on demand]` 判据）
- 3.2 → `specrune-update-spec` 技能

技能正文要写清"这两步在归档前必须走一遍判断"，而不是笼统说"按流程收尾"。

### review 循环在无人值守下的五条硬约束

这五条是 goal 驱动最容易破坏的地方，技能正文必须逐条点名（不是"按流程 review"一句带过）：

1. **每轮必须 fresh**：2.2 每轮新派 `specrune_check`，不得复用上一轮结论或自己"记得刚查过"。
2. **3 轮上限是断路器**：第 3 轮仍红 → **停，交给用户**（blocked 或直接结束本轮等用户），不得自行开第 4 轮。
3. **改过东西的轮不能算绿**：修了代码/spec/工件，该轮 verdict 必须是 red，由下一轮 fresh check 验证。
4. **Candidate 与 Verdict 分离**：check 子代理只写 `Candidate: green|red`；最终 `Verdict` 由主会话在确认后写。
5. **blocker/major 不得自行处置**：defer 或 reject 一个 blocker/major 需要用户同意——无人值守时这一条最容易被违反（模型可能 defer 掉 blocker 来"完成"任务）。遇到这种情况：block，把 finding 写进 blocker reason。

第 5 条与完成门槛的联动：**只要台账里还有非 terminal 的 blocker/major，就不许 `task finish`**。

### 验收清单的勾选纪律

`prd.md` 的 `- [ ]` 是完成的凭据，但**`task finish` 不检查它**（`FinishTask` 只看 status 与指针，无 checkbox 校验）。无人值守下这是最容易糊弄的一处：模型可以一次全勾然后 finish。

技能正文要立三条：

1. **一条验收标准 ↔ 一处可指认的证据**：勾选前必须能说出证据（测试名、命令输出、文件行号）。说不出的不勾。
2. **禁止批量勾选**：不得在收尾时一次性把剩余项全勾掉；每勾一条都要有对应的验证动作（跑测试、看 diff）。
3. **勾选不是 `task finish` 的前置条件，但它是自查清单**：技能要求"finish 前逐条读一遍验收标准，未勾的项要么补齐证据、要么在 blocked reason 里说明为什么没做到"。

另外，验收标准本身可能被悄悄改窄（把没做到的那条删掉）。技能要写：**不得为了让清单全绿而修改 `## Acceptance Criteria` 的条目**——改条目属于规划变更，要用户同意。

### todo 清单 ≠ 验收清单（不可互相替代）

DSH 的 `todo_write` 是会话级临时清单（turn 边界清空、UI 卡片、可随意改），`prd.md` 的 `- [ ]` 是任务级验收凭据（跟任务走、归档才消失、禁止改窄）。两者**没有数据关联**——`todo_write` 不读写 `prd.md`，goal round 的提示词里也一个字都没提 todo。

无人值守下最容易发生的是概念替换：

| 错误做法 | 后果 |
|---|---|
| "todo 全勾了，所以任务完成" | 验收标准可能一条都没验证 |
| "验收清单没勾完，但 todo 都绿了" | 同一个错误的反向表述 |
| 用 todo 的条目代替验收证据 | todo 条目是可改的，不构成凭据 |

技能正文要写死一条：**完成判定只看 `prd.md` 的验收标准与 `review.md` 的台账，todo 卡片的状态不作为任何凭据**。todo 只用于让用户看到进度。

**UI 层面的澄清**（易误判）：goal 条带与 Todo 卡片是 composer 上下文堆栈里**并列**的两张卡片（Todo → Goal → Queue），各自读各自的投影（`todos` / `goal`）。用 goal 时看到 Todo 卡片，是因为模型那轮调了 `todo_write`，不是因为 goal 拉起了 todo。设计上要避免把"两张卡片同时出现"当成"goal 与 todo 联动"。

关键设计：

- **第 7 步不写死"自己干"还是"派子代理"**——那由 `dispatch.mode` 与面包屑决定。技能只负责"把控制权交给面包屑"。
- **goal 不接管流程**：goal 只保证"agent 空闲时再给一轮"，每一轮做什么由面包屑说。这是回退前那套自动判断最缺的一条。
- **完成门槛**由 objective 承载，不靠模型每轮记得——objective 跨轮持久，是唯一可靠的载体。

## 契约

**技能正文必须自足**（不引用本仓库独有锚点），且必须写清四件事：

1. **何时用**：用户明确要离开 / 要无人值守时；不做自动判断。
2. **objective 模板**：任务路径 + 跟面包屑路由 + 完成门槛（验收全满足 + `task finish` 成功 + 已归档）+ push/PR 不在门槛内。
3. **已有 goal 的处置**：同任务 active → 复用；disarmed → 请用户 rearm；completed → 新建；paused → 用户 resume 或 clear；别的任务 → 改指。
4. **中断语义**：blocked 只是 goal 状态、任务仍 `in_progress`；用户喊停即 pause；resume/clear 是用户命令。

**无 goal 工具时**：技能明确说不可用，不拿 todo/reminder/plan 顶替。

## 兼容与迁移

- ~~`readSkillBody` 增加第一个查找位置，**插件目录优先**~~：**最终未实现**——命令路径已放弃，
  `plugin.js` 不读插件技能（`install.mjs` 注释明说「plugin.js 不读它」），技能改由发现链接
  被宿主发现根收录。
- 中立目录新增 `skills/` 子目录：`templateFiles()` 加一项，卸载时随清单清理。
- 不影响其他宿主：它们不装这个插件包。

## 机制清单与 goal 的交互（逐条判定）

SpecRune 不止 workflow 的 14 个步骤，还有一批横切机制。逐个判定在 goal 驱动下要不要用、怎么用：

| 机制 | 是什么 | goal 驱动下的判定 |
|---|---|---|
| `specrune task current` | 当前绑定任务 + 状态 | ✅ 立 goal 前必读（步骤 1-2） |
| `specrune context --mode phase` | 阶段索引 | ✅ 步骤 3 面包屑缺失时的兜底 |
| `specrune context --mode phase --step N.N` | 单步正文 | ✅ 模型需要细节时读；但**不必每轮读**（面包屑已给步骤摘要） |
| `specrune context compile --role <r>` | 子代理上下文编译 | ⛔ **不用**。派发工具内部会做；技能调它等于绕过派发契约 |
| `specrune dispatch <slug>` | research 派发底单 | ⚠️ 只在 Phase 1.2 派 research 时用。goal 通常在 Phase 2 之后才立，**正常不会碰**；若 goal 覆盖了 Phase 1，技能要求照 1.2 的规则落底单 |
| `specrune mem search/list/context` | 历史会话检索（跨 8 个平台） | ✅ **只读**，可安全使用；但**禁止在 goal round 里做大范围 mem 检索**——那是上下文成本黑洞，且与"推进当前任务"无关。技能要求：只在需要查"上次怎么解的"时用 `search` 的 brief 模式 |
| `specrune snapshot list/show` | 注入快照回放 | ⛔ 可观测性工具，不属于执行流程；技能不调用 |
| `specrune session record` | 逐会话记录（**同会话二次调用会覆盖同一文件**） | ⚠️ **只在 Phase 3.4 调一次**。goal 下多轮容易重复调——技能要写明"一轮只记一次，重复调会覆盖" |
| `specrune session log` | 读会话时间线 | ✅ 只读，需要回顾时用 |
| `specrune specs --check` | 规格引用校验 | ✅ **Phase 3 提交前必跑**（与 3.2 规格更新配套） |
| `specrune skills install` | 技能安装 | ⛔ 与任务执行无关，goal 下禁止（会改全局环境） |
| `specrune workflow --template` | 切工作流模板 | ⛔ 规划期决策，goal 下禁止 |
| `specrune platforms` | 宿主识别 | ⛔ 诊断用，技能不调 |
| `specrune task add-context` | 清单增补 | ✅ Phase 2 派发前发现上下文缺失时用（2.1 的既有要求） |
| `specrune task next [<父>]` | 找下一个可做的子任务 | ✅ **父任务场景必用**：见下节 |
| `specrune task add-subtask` | 建立父子关联 | ⛔ 规划期决策，goal 下禁止 |
| `specrune task set-status` / `set-meta` / `set-branch` | 改任务元数据 | ⛔ 除 blocked 说明外不动；改状态属于用户决策 |
| `specrune task validate` | 清单校验 | ✅ 派发前可跑，低成本 |
| 面包屑（逐轮注入） | 每轮状态块 | ✅ **每轮的主要依据**，不需命令 |
| todo 工具（宿主） | 会话级清单 | ✅ 用于展示进度；**不作为完成凭据** |
| 子代理（`specrune_implement`/`specrune_check`） | 派发 | ✅ 按 `dispatch.mode` 与面包屑 |

### 任务被切走：goal 的处置

goal round 里任务可能被切走（用户 `task start` 另一个任务）。此时 objective 里的路径失效，必须当场改指或 complete：

- 新任务 → 改指（retarget），旧任务各自收尾
- 用户 `task clear` 或取消 → 请用户决定 complete 还是 pause，不要自作主张

技能要写：**每轮开始先读 `task current`**，路径与 objective 不一致就当场处置，不要带着错的 objective 继续干。

### 父子任务：goal 驱动哪个？

任务是父任务时（有 children），**goal 不能直接驱动父任务**——父任务没有可执行的步骤，它的进度是子任务计数的投影。规则：

1. 立 goal 前用 `specrune task current` 看是否父任务（`task next <父>` 报"既不是父任务也没有父任务"即不是）。
2. 是父任务 → 用 `specrune task next <父>` 取下一个未完成子任务，**对子任务立 goal**，objective 写子任务路径。
3. 子任务归档后，goal 的完成门槛不满足（父任务还没完）——这时按 `task next` 取下一个子任务，**改指 goal**（retarget），而不是 complete。
4. 所有子任务完成 → 父任务才能 finish + archive，goal 才 complete。

技能要写清这条链，否则无人值守会在父任务上空转。

### 运维类命令：goal 下一律禁止

`init`、`update`、`upgrade`、`uninstall`、`ablate`、`restore`、`doctor`、`import`、`platforms`、`inject`、`hook-serve` 全部禁止在 goal 驱动下调用。它们改的是**安装/环境/注入链**，不是任务产物；无人值守时改动这些，出问题没人能立刻发现，且会把"任务失败"与"环境坏了"混在一起排查。

（`inject` 与 `hook-serve` 是宿主钩子调用的内部命令，模型本来也不该碰。）

### 三条"禁止"的共同理由

`context compile`、`skills install`、`workflow --template` 三个在 goal 下禁止，理由一致：**它们改动的是"执行环境"而不是"任务产物"**。无人值守时改环境，出错没人能立刻发现；而 goal 的职责是推进任务，不是重配环境。

### mem 的使用边界

mem 是跨 8 个平台的历史会话检索，能力很强但成本高（一次 `search` 可能吐出多个会话的摘录）。goal 下要限制：

- **允许**：`mem search "<关键词>"` 的 brief 模式（默认），用于回答"这个坑上次怎么解的"
- **禁止**：`--full`、`context <id>` 下钻、`extract`（导出完整对话）——这些会瞬间吃掉上下文，且与当前任务无直接关系
- 判断标准：**查 mem 是为了解除当前阻塞，不是为了学习**。解不了阻塞就 block，不要漫游

## 备选方案

| 方案 | 为什么不选 |
|---|---|
| 技能放共享根 `.agents/skills/` | 五宿主共读；其他平台无 goal 机制，读到无法执行的指令，还要在正文写"仅 DSH 可用"的免责声明 |
| 命令 handler 内联技能正文（不建文件） | 违背"技能是文本资产"的既有结构，模型无法通过技能工具直接读，且改一句话要改 JS |
| 复用现有 `specrune-next` 命令加分支 | `specrune-next` 是路由权威，混入 goal 会把两件事绑死；回退前的自动判断正是这么失败的 |
| 做跨平台命令模板（claude/opencode/pi） | 与本次目标无关；Codex 与 DSH 无命令机制，覆盖不全 |

## 回滚

三处改动各自独立，`git revert` 单提交即可；中立目录的 `skills/` 在下次 `install --force` 时随清单移除。
