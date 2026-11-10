---
status: VERIFIED
sources:
  - path: .agents/skills/specrune-next/SKILL.md
    lines: 52-82
  - path: core/internal/specrune/assets/skills/specrune-next/SKILL.md
    lines: 1-50
  - path: .specrune/workflow.md
    lines: 166-236
  - path: core/internal/specrune/workflowtemplates.go
    lines: 66-211
  - path: core/internal/specrune/projectdisabled_skills_test.go
    lines: 20-86
  - path: plugins/claude/skills/specrune-next/SKILL.md
  - path: "/Applications/DSH NEXT.app/Contents/Resources/app.asar"
    lines: 0
revision: 7a1431fb046139ac9aa3f20a60b99207e8229157
---

# Step 4（host goal 自动判断）边缘场景矩阵

对象：`.agents/skills/specrune-next/SKILL.md:52-82` 的 Step 4（当前仅存在于两份安装副本；
内嵌源 `core/internal/specrune/assets/skills/specrune-next/SKILL.md` 无此段）。
DSH goal 语义证据来自本机 DSH 客户端包 `app.asar` 内嵌 JS（strings 提取），关键原文附在各节。

## 场景 1：inline dispatch 模式 — 判定：缺陷

objective 模板写死 `follow .specrune/workflow.md Phase 2 (dispatch specrune-implement →
specrune-check → fix loop)`（SKILL.md:62-63）。而 dispatch.mode=inline 时面包屑是
`do steps 2.1-2.3 yourself in this session — no sub-agents`（workflow.md:180-182，
含 implement-inline / check-inline 两个半 inline 变体 workflow.md:192-211）。

误导是真实的：goal 的 objective 在无人值守续行轮里就是驱动指令本身（DSH goal round
prompt "names the JSON-quoted objective"），模型会照着 objective 去 dispatch 一个
本该主会话自做的步骤。这是运行时行为偏差，不是措辞瑕疵。

修法：模板改为工作流无关措辞，例如
`follow .specrune/workflow.md Phase 2 as its current breadcrumb routes it (dispatch or inline)`。
与 PRD Q1 的推荐方向一致。

## 场景 2：tdd 工作流 — 判定：缺陷（与场景 1 同根同修）

tdd 模板 Phase 2 是 2.1-2.3 red/green/refactor、2.4 fresh check、2.5 fix
（workflowtemplates.go:157-176）。objective 里的
"dispatch specrune-implement → specrune-check → fix loop" 在 tdd 项目里既不匹配步骤号
也不匹配 red/green/refactor 语义。修法同场景 1：让 objective 引用面包屑路由而不是具体链。

## 场景 3：任务切换 — 判定：缺陷（措辞在无 clear 权限宿主上不可执行）

SKILL.md:72-73：`Switching tasks: edit the objective or clear the goal first.`

DSH 侧事实（app.asar 提取 + 本会话工具面）：
- 模型侧 update_goal 没有 clear 动作（动作集 edit/pause/resume/complete/blocked）；
  `/goal clear` 是用户命令。所以 "or clear the goal" 对模型是半个不可执行分支——
  下一条 stale-goal 规则（SKILL.md:74-79）其实已经覆盖了"清不掉就请用户清"，
  但切换规则本身仍把 clear 并列为模型可选项。
- edit 需要精确 `goal_id + revision`（须先 get_goal 取当前 revision），措辞未提。

修法：改为 `edit the objective (read the current revision via the host's goal-read
tool first) or ask the user to clear it`——与既有 stale 规则的降级路径对齐。

## 场景 4：canceled 任务复活 — 判定：缺陷（缺一条"匹配即复用"规则）

`task start` 复活 canceled 任务翻回 in_progress（workflow.md:233-234），Step 4 触发条件
"Right after a task flips to in_progress"（SKILL.md:54-55）再次成立。此时旧 goal 的几种形态：

- 旧 goal active 且 objective 已指向本任务（取消前创建的）：语义完全成立，应复用而非新建。
  但 Step 4 的规则只覆盖 completed（重建）/ paused / foreign active（请用户清），没有
  "own matching active → reuse" 这一条，模型只能靠猜。
- DSH 校验原文（app.asar）：`state.goal !== void 0 && state.goal.phase !== "complete"` 时
  `goal create requires a fresh active revision-one goal with zero rounds` 直接抛错——
  即匹配的 active goal 存在时 create 不是"会被去重"而是"会失败"。
- 旧 goal blocked（取消前 block 的）：blocked → resume（用户或人类回合）。

修法：补一句规则：`A goal whose objective already names this task is reused, not
recreated (create would be rejected while it is live); if it is paused/blocked,
ask the user to resume or clear it and continue without a goal meanwhile.`
（与既有降级路径同款。）

## 场景 5：会话 fork/恢复后 goal disarmed — 判定：缺陷（真实缺口，最高优先）

DSH 语义（app.asar 提取，均为原文）：
- goal 有独立的 `activation: "armed" | "disarmed"`，且
  `"Process-local continuation eligibility; never persisted."` —— resume/fork 后
  active goal 变 disarmed，UI 显示 "Awaiting continuation"。
- `/goal resume` 描述：`Resume and arm a stopped goal, or rearm an active goal after
  a session-start edge, while its round budget still has capacity.`
- create 校验（见场景 4）在 disarmed（phase 仍为 active）goal 存在时同样抛错。

即：恢复会话后任务仍 in_progress、goal 仍存在但 disarmed，此时模型若照 Step 4
"create exactly one goal" 再 create 会直接被拒；正确动作是（在用户表达了继续意愿的
回合）resume/`/goal resume` 重新武装，objective 未变则无需 edit。Step 4 完全没提
disarmed 状态，也没有"create 被拒时先读现有 goal 再决定"的分支。

修法：stale-goal 规则里加一类：`a disarmed (awaiting-continuation) goal whose
objective names this task → rearm it via the host's resume operation when the user
has asked to continue; do not create a second goal.`

## 场景 6：宿主无 goal 机制 — 判定：无缺陷（可选微调）

"check whether this host has a goal/continuation mechanism (`/goal` command,
`create_goal`-style tool). … It does not → skip this step silently."
（SKILL.md:54-57）检测线索具体（命令名 + 工具命名式），claude/codex/pi 无同名机制，
误判概率低；"silently" 也对——这是内部驱动优化，不值得向用户汇报。
可选微调：补半句 `do not emulate it with the todo tool or reminders`，堵住把
todo/reminder 当 goal 的边缘误判。不修也不构成缺陷。

## 场景 7：与面包屑 todo 指令重叠 — 判定：设计如此

objective 里的 "mirroring steps into the host's todo tool"（SKILL.md:63-64）与
in_progress 面包屑的 todo 指令（workflow.md:174、186 等）确实重复。但两者生命周期
不同：面包屑逐轮注入，objective 跨续行轮持久——无人值守轮里面包屑照样在上下文中
（goal round 也是一轮），而 objective 保证即使面包屑缺失 todo 也不丢。KV/一致性成本
可忽略（十几词）。判定：冗余是有意的双保险，保留；两处措辞不需逐字同步。

## 场景 8：goal blocked 与修复循环 — 判定：缺陷（语义边界不清，需收紧措辞）

模板：`when a check cannot pass, block with the failing finding instead of
retrying blindly`（SKILL.md:65-66）。而 SpecRune 2.3/2.5 本身就是"红→修→再查"的
循环，且自带断路器：默认 3 轮 red 后交给用户（workflow.md:419-432）。

问题在 "cannot pass" 没有判据：一轮普通 red（还有修复预算）算不算 "cannot pass"？
若模型把普通 red 当 blocked，goal 翻 blocked（app.asar：blocked 状态下续行停止，
需 resume），无人值守驱动就停了——修复循环失去执行者，与"goal 只是无值守驱动器"
的定位（SKILL.md:70-71）自相矛盾。模板意图显然是"确认修不动/需要用户裁决时才 block"，
但文本没说。

修法：改为 `block only when the workflow's own circuit breaker trips (review-round
cap reached, or a finding needs a user decision); an ordinary red round with fix
budget left is the loop working normally, not a blocker.`

## 场景 9：技能结构回归 — 判定：无缺陷

对 specrune-next 的既有断言只有两条（projectdisabled_skills_test.go:42-48）：
- 正文须含 `specrune-setup` 指路 —— Step 4 追加在文末，未动第 7 行，仍满足；
- 正文不得含 `projectGateRule`（完整停止规则，:20）—— Step 4 文本不含该句，仍满足。

setupskill_test.go 只断言 specrune-setup 自身 description，与 specrune-next 无关。
description 首行（SKILL.md:3）未被改动。追加式修改无测试回归；唯一红的是三副本闸门，
归场景 10。

## 场景 10：三副本现状 — 判定：缺陷（闸门当前红，claude 包需同步）

实测（rev 7a1431f）：
- `go test ./internal/specrune/ -run TestSkillCopiesMatchEmbeddedSourceEverywhere`
  **FAIL**：`.agents/skills/specrune-next/SKILL.md` 与嵌入源不一致
  （Step 4 共 32 行只在前者，见 diff）。
- 闸门覆盖两处副本：`SharedSkillDir`（= `.agents/skills`，managedpaths.go:39）与
  `plugins/claude/skills`（projectdisabled_skills_test.go:61-66）。
- `plugins/claude/skills/specrune-next/SKILL.md` 目前与嵌入源逐字一致（即无 Step 4），
  本次不红；但嵌入源一旦补上 Step 4（修订版），claude 包副本必须同批同步，否则闸门
  换它红。
- 全局 `~/.agents/skills/specrune-next/SKILL.md` 与项目副本逐字一致（闸门不查它，
  R3 要求手动同步）。

修法：按 R2 修订 Step 4 文本后，四处同批逐字同步：内嵌源、`.agents/skills`、
`plugins/claude/skills`、`~/.agents/skills`，闸门重跑至绿。

---

## 汇总

### 需修复清单

| # | 场景 | 判定 | 修法要点 |
|---|------|------|----------|
| 1 | inline dispatch | 缺陷 | objective 改工作流无关措辞（按面包屑路由） |
| 2 | tdd 工作流 | 缺陷 | 同上（同根） |
| 3 | 任务切换 | 缺陷 | 去掉模型侧 clear 选项；edit 前先读 revision |
| 4 | canceled 复活 | 缺陷 | 补"匹配 active goal 复用，create 会被拒"规则 |
| 5 | fork/恢复 disarmed | 缺陷 | 补 disarmed→resume 规则（优先级最高：create 必撞错） |
| 8 | goal blocked 边界 | 缺陷 | "cannot pass" 收紧为断路器触发/需用户裁决 |
| 10 | 三副本 | 缺陷 | 修订文本后四处同步，闸门当前红 |

### 无需修复清单

| # | 场景 | 判定 | 理由 |
|---|------|------|------|
| 6 | 无 goal 机制宿主 | 无缺陷 | 检测线索具体；可选加一句"别拿 todo 冒充" |
| 7 | todo 指令重叠 | 设计如此 | 面包屑逐轮、objective 跨轮，双保险；成本可忽略 |
| 9 | 结构回归 | 无缺陷 | 仅有的两条断言均不受追加影响 |
