---
name: specrune-workflow-canvas
description: 把 SpecRune 任务**预编排**成 dsh-workflow-lite 的画布工作流：人定步骤顺序、在画布上看着跑。Use when the user says 画成工作流 / 画成画布 / 预编排 / 流程图可视化, and wants to arrange the steps themselves rather than have the agent self-route.
---
# 把 SpecRune 任务预编排成画布工作流

> **Project gate**: stop if the repository root lacks `.specrune/` or contains `.specrune-disabled`; do not run any step of this skill.

需要 `workflow_lite` 工具（插件 `@xiaoso/dsh-workflow-lite`）。没有时告诉用户：
`dsh plugin --profile <profile> add @xiaoso/dsh-workflow-lite`，装完重启。

## 先确认这是不是你要的模式

SpecRune 任务有三种跑法，**选错了画出来就白画**：

| 你要的 | 用哪个 | 谁决定顺序 |
|---|---|---|
| **人定步骤顺序，画布上看着跑** | 本技能（预编排） | **你**（图里的边） |
| agent 自己读状态、自己路由、无人值守 | `specrune-goal` | agent（每轮读 `specrune-next`） |
| 跟着真实任务进度自动长 | workflow-lite 的「跟随任务」（派生图） | SpecRune 任务本身 |

**本技能与 `specrune-goal` 是互斥的**：goal 每轮自己路由，图里写死顺序就把它变成了「按图走」。
但如果执行时人也去睡觉，那是「画布 + goal」的组合用法 —— 图仍按本技能画，goal 由用户另外开口。

## 1. 读材料（不要猜）

```bash
specrune task show <task> --json     # 状态、描述、产物
cat .specrune/workflow.md            # #### N.M 标题 是步骤定义
```

## 2. 建图

`workflow_lite` 的 `create`，图名 `specrune-<taskDir>`（如 `specrune-12-10-derived-source-decoupling`）。
同名已存在时先 `read` 看是不是要改它，别重复建。

## 3. 画节点（每个步骤一个 `wfNode`）

`label` 用 `N.M 标题`，**节点 id 也用 `N.M`**（和 SpecRune 步骤号对齐，状态与上下文好对照）。

`content` 写这一步真正要跑的事，**开头点名对应的 skill** —— 模型会先加载技能再照做，
比在这里复述技能全文可靠（技能会随仓库更新，复述的副本只会过期）。

| 步骤 | 点名 | 默认画不画 |
|---|---|---|
| 1.0 创建任务 | `specrune-next` | 画 |
| 1.1 需求探索 | `specrune-brainstorm` | 画 |
| 1.2 调研 | 无对应 skill | **不画**（`[optional]`） |
| 1.3 配置上下文 | `specrune-before-dev` | 画 |
| 1.4 激活 | 直接 `specrune task start <task>`（可能被三道闸门拒绝，读报错逐条补） | 画 |
| 2.1 实现 | `specrune-before-dev` + 本仓库检查命令 | 画 |
| 2.2 审查 | `specrune-review`（账本、findings、变异证据） | 画 |
| 2.3 修复 | 按 2.2 的 findings 修，必要时重跑 2.2 | 画 |
| 2.4 回滚 | — | **不画**（`[on demand]`，画了每个任务都带一条没人走的边） |
| **3.1 调试复盘** | **`specrune-break-loop`** | **按下面的判据决定** |
| 3.2 更新规范 | `specrune-update-spec` | 画 |
| 3.3 提交 | — | 画 |
| 3.4 收尾 | `specrune-finish-work` | 画 |

### 3.1 调试复盘：加不加、加在哪

`3.1` 在 `workflow.md` 里是 `[on demand]`，图里也应当如此 —— 但它一旦加，**位置是固定的**。

**位置**：`2.2 --pass--> 3.1` → `3.1 → 3.2`

不能放别处，两个原因：

- **语义**：3.1 是「这个任务为什么代价这么大」，3.2 是「把教训写进规范」。先复盘才知道写什么；
  反过来（先写规范再复盘）等于没复盘就写结论。
- **结构**：`2.2 --pass--> 3.1` 这条**条件边同时是 `2.1 → 2.2 → 2.3 → 2.1` 那个环的出口**。
  去掉它环就没有出口，`validateDocument` 会直接报 `loop_without_exit`。

**加不加**（默认不加，只在下面两种情况加）：

| 加 | 判据 |
|---|---|
| ✅ | **长线 / 大重构**：分阶段、预计反复（如「把某层解耦」这类 2-3 周的任务） |
| ✅ | **同类问题反复出现过**：上一个任务刚复盘过同一个坑，这次又踩 |
| ❌ | 一次 pass、改动集中在一个文件 —— 复盘写不出新东西，只是走过场 |

**加了以后，节点 `content` 必须自带判据**，否则每轮都强制复盘：

> 先判断这个任务是否「代价超出应有」：2.2 反复 fail 过（环走过 2 圈以上）/ 同一类问题出现两次以上
> → 跑完整复盘；一次 pass → 写一句为什么不需要，直接进下一步。

**复盘要落盘**：写进 `review.md` 的 `## 复盘` 一节或任务目录的 `retrospective.md`。
skill 的原话是「只留在对话里的分析等于没做」。

### 决策点：什么时候停、怎么停（不设微停时）

图里**没有「运行时问用户」的节点类型**。能停的只有三种，选错就会「看着还在跑，其实在等人」：

| 机制 | 谁决定停 | 画布看到 | 适合 |
|---|---|---|---|
| `pause_after: true` | **图** | `waiting`（框架自己置，不会漏） | 预设检查点：prd 定稿、方案定案 |
| `ask_user_question` | agent | 卡在工具调用，同一轮内拿到答案就继续 | 要个具体答案就能往下走 |
| **结束回合 + 自己置 `waiting`** | agent | `waiting`（**靠 agent 记得**） | skill 本身要求「结束回合提问」时（见下） |

**规则**：不设微停时，停下来问之前必须先用 `state` 把这一步和整体置 `waiting`、`note` 写清等什么，再结束回合。
只把问题写进回复而不置 `waiting`，图的 `status` 还是 `running`——用户不知道你在等他。
（`workflow-run-state` 的「什么时候记」表里已写明「微停的步骤做完 / **要等用户**」，后者是通用条件，不是微停专属。）

**哪些 skill 会「结束回合提问」**：`specrune-brainstorm` 的 Planning contract 要求
「end the turn with exactly one highest-value question」。把它放进图里时，节点 `content` 必须提醒
**先置 `waiting` 再结束回合** —— 它不会自动这么做。

**在节点 `content` 里写判据，不要写「关键时问」**：判据要具体到 agent 一眼能判。

```text
需要停下来问（先 state 置 waiting 再结束回合）：
  ① 有 2 个以上方案且代价明显不同
  ② 要改用户没提过的公开接口
  ③ 要跨仓库动手（改会话工作区以外的仓库）
其余（命名、文件落位、循环写法、测试怎么组织）自己定，不要问。
```

**两条容易踩的**：

- **跨仓库任务要先设权限**：执行会话默认 `workspace-write`，只能改工作区。任务要改另一个仓库时，
  `configure` 给 `permission`，或者接受「执行时弹审批」——没人点就 fail closed。
- **微停在等用户时，触发卡片会一直跳过或排队**：整体 `waiting` 不算结束（结束只认
  `done` / `failed` / `cancelled`）。挂着「上次执行未结束时跳过 / 排队」的卡片，微停期间不会启动。

**判断类节点要有明确判定词**：2.2 的 `content` 末行写「回复最后一行必须是 `VERDICT: pass` 或
`VERDICT: fail`」，否则分支边没有依据。

**不要写 `specrune flow`**：该命令不存在（任务流是面板端点 `GET /specrune/flow`）。

## 4. 连线

- 顺序：上一步 → 下一步。
- 分支：`2.2 --pass--> 3.2`、`2.2 --fail--> 2.3`（`when` 字段）。**同一步的出边要么都带条件、要么都不带**，混用会报 `mixed_conditional_edges`。
- 回环：`2.3 → 2.1`（`)无条件`，2.3 只有一条出边就不会混用）。
- 环必须有**带条件的出口**（`2.2 --pass--> 3.2` 就是），否则报 `loop_without_exit`。

## 5. 资源节点（`wfResource`）——**用绝对路径**

prd / design / implement / review 各一张卡，按读写关系连（步骤 → 资源 = 写；资源 → 步骤 = 读）。

**`items[].value` 必须写绝对路径**（如 `/Users/.../.specrune/tasks/<taskDir>/prd.md`）。

> **坑（实测）**：`file` 类型的**相对路径会被拼到 `output_root` 下面**。
> `output_root` 设成任务目录时 → `…/任务目录/…/任务目录/prd.md`（拼两遍）；
> 清空 `output_root` 时 → `.workflow-lite/runs/{instance}/out/…/prd.md`（拼默认的）。
> **绝对路径原样使用**，是唯一可靠的写法。

## 6. 设置

`configure`：

- `run_state: true` —— 不开就没有状态文件，画布上看不到进度、改不了状态。
- `mode: "serial"` —— 顺序执行的软约束。
- **`output_root` 只影响「产出」，不影响「资源」**。本技能的节点一般不用 `output`，
  所以留空（默认 `.workflow-lite/runs/{instance}/out`）即可；别指望它把资源指到任务目录。

## 7. 自检（建完必做）

```json
{"action":"compile","workflow":"specrune-<taskDir>","full":true}
```

看 `problems` 与 `warnings` 是否都为空。这是**唯一**的图自检手段 —— 不做的话，
资源路径错、分支未穷尽、孤立节点都只有打开画布才看得见。

## 8. 交回用户

告诉用户：会话页顶部「工作流」标签选这张图 → 自己检查/编排 → 右上角「执行」。
执行时模型按节点 `content` 跑真实的 `specrune` 命令，进度在画布上随 `state` 更新。

## 陷阱清单

- **资源相对路径被拼 `output_root`** —— 用绝对路径（第 5 节实测）。
- **`output_root` 只管产出，不管资源** —— 两者语义不同，别用一个配置同时满足两个目的。
- **`data.output` 在图里不产生产出** —— 产出用 `wfResource` + 步骤→资源的边。
- **`run_state` 默认关** —— 不写 `true` 就没有进度。
- **执行是软执行** —— 节点 `content` 靠模型遵守，没有引擎强制；关键 gate（测试、审查）要写成
  明确命令与判定词。
- **判定词必须写进 `content`** —— 不然 `when` 分支没有依据，模型只能猜。
- **不要画全部任务** —— 一次只画当前任务。
- **节点 `content` 点名 skill，不复述技能全文**。
- **`specrune flow` 不存在**。
- **建完跑 `compile full=true`**，别等打开画布才发现问题。
