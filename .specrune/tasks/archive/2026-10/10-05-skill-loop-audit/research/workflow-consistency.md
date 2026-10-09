# 流程表面一致性审计（workflow + command + agent）

审计范围：`.trellis/workflow.md`（安装副本）、`core/internal/trellis/assets/commands/`（生成侧真值）与其安装副本（`.opencode/commands/specrune/`、`.pi/prompts/`）、`.opencode/agents/` 与 `.pi/agents/` 的 3 个 agent。
**不含** skill 层内部（另一个 agent 负责）。

前置事实核对：三份 command 的 asset ↔ opencode ↔ pi 三方逐字节一致（`Get-FileHash` 全 True），`.trellis/workflow.md` 与 `scaffold.go:144 DefaultWorkflowMD()` 逐字一致（`## Phase Index` 到文末的模板体与安装副本同一文本）。**所以本报告里每个问题在「生成侧」和「安装侧」同时成立，不存在副本漂移。** 唯一的有意差异：`.pi/agents/*.md` 的 frontmatter（`+name: specrune-implement` / `-mode: subagent` / `+tools: read, write, edit, bash, find, grep`），来自 `piplatform/agents/`，正文逐字相同。

---

## 一、step 全表

`required` 标记列取自 `.trellis/workflow.md` 的 `#### N.M` 标题。触发路径分三档：**逐轮**＝面包屑块（`workflow.md:110-188`）里出现该步的命令/动作文字；**命令**＝某个 command 明确路由到该步；**仅手动**＝只有 `specrune context --mode phase --step N.N` 这一条路。

| step | 标题 | required 标记 | 触发路径 | 缺口 |
|---|---|---|---|---|
| 1.0 | Create task `:231` | `[required · once]` | 逐轮（`:112` 内嵌 `specrune task create`）+ 命令（`start.md:65-67`） | 面包屑给的是裸命令，不是 step id；1.0 正文（"commit point" 语义）永远不会被加载 |
| 1.1 | Requirement exploration `:241` | `[required · repeatable]` | 逐轮（`:137-139` 散文提 prd.md / design.md）+ 命令（`start.md:68-69`、`continue.md:24,26`） | 面包屑**不点名 `specrune-brainstorm` skill**，也不给 step id |
| 1.2 | Research `:254` | `[optional · repeatable]` | **仅手动** | 全文没有任何一处触发线把「该派 research 子代理」送到眼前。唯一的 research 入口是 `start.md` 的 skill 表（`:86-91` 里也没有 research 行）与 agent 文件本身 |
| 1.3 | Configure context `:269` | `[required · once]` | 逐轮（`:138-139` 提 `implement.jsonl` / `check.jsonl`）+ 命令（`continue.md:28-29`） | 面包屑不点名 `specrune task add-context`，不给 step id |
| 1.4 | Activate task `:288` | `[required · once]` | 命令（`continue.md:30-31`、`start.md:73-75`）；逐轮仅一个弱提示「before activating」 | 面包屑没有给出 `specrune task start` 命令，也没说「本阶段结束时要激活」 |
| 1.5 | Completion criteria `:297` | 无标记 | **仅手动**（散文） | 无标记 = 解析器与人都不会当它是 gate |
| 2.1 | Implement `:305` | `[required · repeatable]` | 逐轮（`:162-163` "Implement following the specs"）+ 命令（`start.md:76-79`、`continue.md:32`） | 面包屑不点名 implement agent、不提 jsonl 清单名 |
| 2.2 | Quality check `:315` | `[required · repeatable]` | 逐轮（`:163` "Then run the check pass against check.jsonl"）+ 命令（`continue.md:33`） | 面包屑不点名 `specrune-check` skill |
| 2.3 | Rollback `:324` | `[on demand]` | **仅手动** | on demand，可接受 |
| 3.2 | Debug retrospective `:331` | `[on demand]` | **仅手动** | 见第二节：编号从 3.2 起，3.1 空洞；本步在三个 command 里一次都没出现 |
| 3.3 | Spec update `:337` | `[required · once]` | 逐轮弱（`:184-185` "Update any spec this change made stale"）+ 命令（**仅** `continue.md:34`） | **`finish-work.md` 完全不提这一步**；面包屑与正文规则不同步（详见第二节） |
| 3.4 | Commit changes `:346` | `[required · once]` | 逐轮弱（`:185` "Then commit and archive"）+ 命令（`continue.md:34`） | **`finish-work.md` 明确把 commit 排除在自己之外**（`:4-5`），只在「回去做 3.4」的文字里引用它 |
| 3.5 | Wrap-up reminder `:351` | 无标记 | 逐轮（`:186` `specrune task archive <task>`）+ 命令（`finish-work.md:53-58`、`continue.md:35`） | Phase 3 唯一有真实命令路径的 step |

**关键统计（已验证，非推断）**：7 个面包屑块（`workflow.md:110-188`）里，`\b[123]\.[0-9]\b` 的匹配数 = **0**；`specrune-[a-z]+` 形式的 skill 名匹配数 = **0**；字面量 `required` 匹配数 = **0**。逐轮通道里唯一出现的命令是 `specrune task create`（`:112`）与 `specrune task archive`（`:186`）。

---

## 二、五类问题

### 1. step 编号断裂

**已确认。** `.trellis/workflow.md` Phase 3 的第一个 step 是 `#### 3.2 Debug retrospective`（`:331`），没有 `#### 3.1`。`git log -S "#### 3.1" -- .trellis/workflow.md` 无输出；`git show 6974d40:.trellis/workflow.md` 里也没有——3.1 从未存在，是首版就带着的编号错误（`scaffold.go:475` 同样从 `#### 3.2 Debug retrospective` 起头）。

编号序列（`scaffold.go:375-495` 与安装副本逐字一致）：

```
1.0 1.1 1.2 1.3 1.4 1.5 | 2.1 2.2 2.3 | 3.2 3.3 3.4 3.5
```

**还有没有别的空洞？** 没有。Phase 1 的 1.0–1.5、Phase 2 的 2.1–2.3 连续；Phase 3 只有 3.1 一个空洞。（1.5 和 3.5 存在「无 required 标记」的另一种不一致，见第一节表格末列。）

**解析器读到空洞会怎样？** 什么都不发生，且不可见：

- `Workflow.Step()`（`core/internal/trellis/workflow.go:129-154`）是**逐字等值匹配** + 从下一条 `####`/`##`/`---` 截断。它对 `3.1` 返回空串，对 `3.2` 照常返回正文。编号不是连续的这件事，解析器完全不关心。
- CLI 侧 `core/internal/cli/context.go:177-181` 是 `res.Text = w.Step(step)`，**没有任何空值检查**。所以 `specrune context --mode phase --step 3.1` 会**静默成功、退出码 0、stdout 空**。模型拿到空串不会报错，只会以为「这一步没内容」。
- `ValidateWorkflow`（`workflow.go:555-575`）只检查 4 项：缺 `## Phase Index`、无任何状态块、缺 `#### 1.0`、状态块正文为空。**编号连续性不在检查项里。**
- `ValidateProject`（`core/internal/trellis/ops.go:266-270`）只是把上面的结果转发成控制台提示，同样漏掉编号。

**证据：**

```go
// core/internal/cli/context.go:177-181
if step != "" {
    res.Text = w.Step(step)      // 空串照样返回，调用方不判空
} else {
    res.Text = w.PhaseIndex()
}
```

```go
// core/internal/trellis/workflow.go:567-569
if w.Step("1.0") == "" {
    issues = append(issues, "缺少 `#### 1.0` 步骤：上游的 Phase 1 起点")
}
```

**同类问题（查全）：** `ValidateWorkflow` 的注释（`:550-554`）宣称校验的是「每个 `[required · once]` 步骤都必须在其所属阶段的面包屑块里被提到」，但**函数体里一行这种检查都没有**。注释描述的不变量与实现的能力不符——这比 3.1 空洞更值得修：注释让维护者相信有这张网，实际没有。

**旁证（说明 3.1 是笔误而非设计）：** 另一个内置模板 tdd（`core/internal/trellis/workflowtemplates.go:230-242`）的 Phase 3 是 `3.1 Spec update` / `3.2 Commit changes` / `3.3 Wrap-up`，**从 3.1 连续编号**。也就是说两个模板对「spec update 是 Phase 3 的第几步」给出不同答案，而所有 command 里的 step 引用都是按 native 写的。

### 2. 面包屑与 step 正文脱节

**已确认，且是系统性的。** 7 个状态块全部只写动作、不写 step id；其中 3 个块的动作与 step 正文存在**内容重复 + 详略不同**：

| 状态块 | 块内文字 | 对应 step 正文 | 差异 |
|---|---|---|---|
| `completed` | `:184-185` "Update any spec this change made stale." | 3.3 `:339-344`（含「先读目标 spec 文件，重复小节比缺失更糟」「typo fix 就别更新」两条硬规则） | 块里**丢掉了全部两条判断规则**，只剩一句口号。模型照块执行 = 无条件改 spec，正是 3.3 正文明确禁止的行为 |
| `in_progress` | `:162-163` "Implement following the specs and the task artifacts. Then run the check pass against check.jsonl." | 2.1 `:307-313` / 2.2 `:317-322` | 块里**丢掉了 2.1 最关键的一句**：「上下文不够就加进 `implement.jsonl` 重新派发，不要手工把 spec 粘进 prompt——下一次派发不会有」。这条规则的动机正是防止模型走捷径，块里一个字都没有 |
| `planning` | `:137-139` "Fill prd.md ... Curate implement.jsonl / check.jsonl before activating" | 1.1 `:241-252` / 1.3 `:269-286` / 1.4 `:288-295` | 块把三个 required step 压成一句散文，**没有给出任何一条命令**（`task add-context`、`task start` 都不在块里） |

**哪个是准的？** 按 `workflow.md:220-227` 自己的声明，step 正文才是可按需加载的「full body」，块只是逐轮摘要——所以**step 正文是准的，块是准的这件事的残缺副本**。但问题在于：**没有任何机制保证 AI 会去加载正文**。`workflow.md:220-227` 的 `Loading Step Detail` 只给了一条命令：

```markdown
### Loading Step Detail
This file carries the index and the phase summaries. The full body of a single
step is loaded on demand:
specrune context --mode phase --step 1.1
```

而这个「Loading Step Detail」小节位于 `## Phase Index` 段内（`:220`，段范围 `:84`–`:228`），**恰好是 `specrune context --mode phase` 会吐出来的内容**（`workflow.go:101-124` 的 PhaseIndex 取 `## Phase Index` 到 `## Phase 1: Plan`，并剥掉状态块）。所以逐轮用户至少知道有这条命令——但知道的人不会自己编号，也没有任何机制提示「你正处在 X.N，现在去加载」。

**查全 7 个块：** `no_task` / `delegated` / `planning` / `planning-inline` / `in_progress` / `in_progress-inline` / `completed` —— 7 个块的 step-id 匹配数全为 0。`no_task`（`:111-113`）内嵌了完整命令，可接受；`delegated`（`:120-124`）是纯禁令，无对应 step（按设计，`delegated` 不对应任何 step，属正常）；`planning-inline` / `in_progress-inline`（`:146-151`、`:169-173`）是 native 块的缩写版，丢的信息更多——`in_progress-inline` 把 2.2 的 `check.jsonl` 整个删掉了，只剩「Read the relevant spec files directly」，**inline 模式下 check 阶段失去唯一的存在依据**。

### 3. command 与 workflow 步骤的对应关系断裂

**已确认。** `finish-work.md` 是用户实际执行的收尾命令，它的 Step 3（`:51-63`）原文：

```markdown
## Step 3: Finish and archive

Verify every acceptance criterion in `prd.md`, then:

specrune task finish
specrune task archive <task>
```

**没有 spec 更新这一步**，而 3.3 标着 `[required · once]`（`:337`）。`finish-work.md` 的 Step 2 会检查 dirty 路径并把用户**弹回 3.4**（`:40-45`），唯独对 3.3 一言不发——不是「检查并拦下」，是**完全不知道 3.3 存在**。

而 breadcrumb 的 `completed` 块（`:182-187`）是唯一提到 spec 更新的逐轮通道，它在 `:184-185` 说了「Update any spec this change made stale」。于是形成死锁式的错位：

- 想被提醒做 3.3 → 需要 breadcrumb 是 `completed`；
- breadcrumb 是 `completed` → 意味着 `task.json` 的 status 已经是 `completed`；
- 但 status 变 `completed` 的路径是 `task archive`（`store.go:913-914`）或 `task set-status completed`（`core/internal/cli/task.go:1077-1128`）；
- 而 `task archive` 会**移动目录并清掉会话指针**（`workflow.md:359-361` 文档、`store.go:866+` 实现），`task set-status completed` 也会清指针（`ops.go:235` `res.ClearedPointers = ClearTaskFromSessions(...)`）。

**结论（重要）：`[workflow-state:completed]` 在正常流程里几乎不可达。** `task finish` 也不改状态——`store.go:818-819` 注释写明「FinishTask 清除当前会话的活跃任务（不改任务状态）」，它只是 `ClearActiveTask`。`finish-work.md:56-57` 里 `task finish` 紧接 `task archive` 的写法是对的（finish 只是先断指针），但代价是**指针在 archive 之前就已经没了**，面包屑会从 `in_progress` 直接掉到 `no_task`，中间没有任何一轮能看到 `completed` 块。

于是 Phase 3 的实际执行路径是：面包屑 `in_progress`（`:160-164`，只说「Fix what it finds before moving to Phase 3」，不说什么是 Phase 3）→ 用户自行运行 `/specrune-finish-work` → 直接跳到 3.5。**3.3 和 3.4 在这条真实路径上都没有任何自动驱动力。**

**逐个列出「声明为 required 但无触发路径」的 step**（见第三节清单）。

### 4. 死链

**已确认。** `core/internal/trellis/assets/commands/start.md:93`（及其 2 份安装副本 `.opencode/commands/specrune/start.md:93`、`.pi/prompts/specrune-start.md:93`）：

```markdown
Full rules and anti-rationalization table in `.trellis/workflow.md`.
```

`.trellis/workflow.md` 全文 `rational` 零匹配（大小写不敏感），全仓库 `rationaliz` 只有这 3 行 command 本身命中。**指向一个不存在的小节。**

**查全部小节级交叉引用**（command ↔ workflow.md）：

| 引用出处 | 原文 | 目标是否存在 |
|---|---|---|
| `start.md:93` | "anti-rationalization table in `.trellis/workflow.md`" | **不存在**（死链） |
| `start.md:34` | "The phase index, request triage rules, and step list parsed from `.trellis/workflow.md`" | **半死**：`## Phase Index`（`:84`）与 `### Request Triage`（`:90`）确实在 PhaseIndex 输出范围内，但「**step list**」不在——该段（`:84`–`:228`）内 `####` 标题匹配数为 **0**，所有 step 标题都在 `:229` 之后。`specrune context --mode phase` 的输出里根本没有 step list |
| `start.md:41` | "The full guide lives in `.trellis/workflow.md` (read on demand)" | 存在（泛指，无小节级） |
| `continue.md:4` | "pick up at the right step of `.trellis/workflow.md`" | 存在（泛指） |
| `continue.md:38` | "Phase rules (full detail in `.trellis/workflow.md`)" | 存在（泛指）；`### Rules` 在 `:190`，**在 PhaseIndex 输出范围外**，所以 `--mode phase` 的用户看不到它指的那三条规则 |
| `continue.md:61` | "The canonical guidance lives in `.trellis/workflow.md`" | 存在（泛指） |
| `finish-work.md:5/42/45/87` | "workflow step 3.4" | 存在（`#### 3.4` 在 `:346`），数字正确 |
| `agents/*.md:14`（3 个 agent 里 2 个） | "If the workflow breadcrumb or `workflow.md` tells you to dispatch an implement or check agent…" | 存在（泛指） |

**待查：** `start.md:93` 的这句是上游原文照搬还是自撰。从 `scaffold.go` 的 DefaultWorkflowMD 不含此句（command 是独立的 asset），无法从生成侧判断意图。无论哪种，它都是死链。

### 5. 命令之间的矛盾

**已确认三处不一致。**

**(a) `in_progress` 状态下走哪条路，三个来源给三个答案。**

| 来源 | 原文 | 指向 |
|---|---|---|
| `start.md:76-79` | "**Status `in_progress`** → resume at the right step: `specrune context --mode phase --step 2.1`" | **硬编码 2.1**。不管实现做没做完、不管 check 过没过 |
| `continue.md:32-35` | "`in_progress` + implementation not started → step **2.1**"；"+ implementation done, not yet checked → step **2.2**"；"+ check passed → step **3.3** → **3.4** → **3.5**" | 三分支路由，**正确区分了三种 in_progress 子状态** |
| `workflow.md:160-164`（逐轮） | "Implement following the specs and the task artifacts. Then run the check pass against check.jsonl." | **不分状态，每次都把 2.1+2.2 整段重念** |

`start.md` 的做法在一个真实场景下必然出错：用户已经实现完、check 也过了，`/specrune-start` 会把他打回 `--step 2.1` 重新实现。而 `continue.md` 恰恰是**唯一**处理了这个分支的 command（`:33-35`），却没有任何东西把用户导向它——`start.md:76-79` 只说了 `in_progress` 就给命令，不提「要不要改用 `/specrune-continue`」。

**(b) `planning` + 有 prd.md 的下一步，三处不一致。**

| 来源 | 原文 |
|---|---|
| `start.md:70-75` | "stay in Phase 1 ... Curate the manifests, then activate after the user confirms: `specrune task start <task>`" —— **把 1.3 和 1.4 压成一句话，跳过了 1.3** |
| `continue.md:26-31` | 有独立分支："+ `prd.md` only → decide lightweight vs complex"；"+ artifacts complete + jsonl empty → **1.3**"；"+ manifests curated → **1.4**（ask for confirmation…）" —— **分得最细** |
| `workflow.md:137-140`（逐轮） | "Fill prd.md … Add design.md … Curate implement.jsonl / check.jsonl before activating" —— 有 1.3 的**语义**但无命令 |

三处的**共同点**是 `continue.md:30-31` 的「ask for confirmation; only run `specrune task start` after the user confirms」。这一条在 workflow.md 里**不存在**——`1.4` 的正文（`:288-295`）只说 `specrune task start <task>` 会翻转状态，没有「必须等用户确认」这一层。**确认门槛只活在 command 层，不在真值层。** 换句话说：一个只读 breadcrumb + workflow.md 的 AI（没有任何 command）永远学不到「激活任务前要先问用户」。

**(c) 3.4 commit 有没有任何机制保证被执行？——没有。**

`finish-work.md:4-5` 原文：

```markdown
Wrap up the current session: verify the tree, archive the finished task(s),
and record the session journal. Code commits are NOT done here — they happen
in workflow step 3.4 and must already be in history before you start.
```

`:40-45` 会在发现本任务的 dirty 代码时 bail out：

```markdown
- **Looks like this task's work** — bail out with:
  > "Working tree has uncommitted code changes from this task: `<list>`.
  > Commit them (workflow step 3.4) before running finish-work."
  Do NOT run `git commit` here. Do NOT prompt the user to commit. Go back to
  step 3.4 and drive the batched commit there.
```

**这是唯一的强制点，而它是个反向检查**：它保证「不带着本任务的脏代码去归档」，**不保证「commit 会发生」**。bail out 的文案把「去 3.4 提交」的责任交给模型，模型接下来面对的是：

- 面包屑仍是 `in_progress`（因为 status 没变），`:160-164` 对 commit 只字不提；
- 用户手里的 command 里，唯一提到 3.4 的是 `continue.md:34`（`check passed → 3.3 → 3.4 → 3.5`），但这要求用户主动去跑 `/specrune-continue`，而 finish-work 的文案没提这个命令；
- `start.md:83-91` 的 skill 路由表（5 行）里也**没有一行对应「commit」**——`specrune-update-spec` 对应 spec，`specrune-check` 对应 check，没有 commit 对应项。

**结论：3.4 的唯一触发路径是模型自己读 finish-work.md 的一句引用，然后自己决定去加载 `--step 3.4`。三处自动通道（面包屑、start 路由、skill 表）全都不含 commit。** finish-work.md 自己也知道这点，所以 `:87` 才有那句「Final git log order: `<work commits from 3.4>` → `chore(task): archive ...`」——**它在事后假设 3.4 发生过**。

**查全其它命令矛盾：**

- `finish-work.md:53` 说「Verify every acceptance criterion in `prd.md`」，`workflow.md:353`（3.5 正文）和 `:184`（completed 块）说同样的话 —— 三处一致，无矛盾。
- `finish-work.md:61-63` 说 archive「flips the status to `completed`, moves the directory…, clears session pointers aimed at it, and commits」，`workflow.md:359-361` 同样措辞 —— 一致。
- **但 `finish-work.md` 漏了一个 `task finish` 的语义说明**：`:56` 跑 `specrune task finish`，而 `task finish` 实际是 `ClearActiveTask`（`store.go:818-828`），**不改 status**。command 通篇没说它做什么，只把它夹在 verify 和 archive 之间。`:87` 的 "Final git log order" 也暗示 archive 只产生一个 commit，但没解释 `task finish` 的作用。
- **status 白名单与面包屑不匹配**：`task.go:19-23` 的合法 status 有 5 个 —— `planning` / `in_progress` / `completed` / `done` / `canceled`。workflow.md 只为 `planning`、`in_progress`、`completed` 准备了块。**`done`、`canceled` 两个状态没有任何面包屑块** → 落 `workflow.go:387` 的 `genericBreadcrumbBody = "Refer to workflow.md for current step."`，零信息。而 `start.md` / `continue.md` 的路由分支里也**没有 `completed` / `done` / `canceled` 任何一支**（`start.md:62-79` 只覆盖 no-task/planning×2/in_progress；`continue.md:24-36` 只覆盖 planning×4/in_progress×3/no-task）。**三个状态、五处分支表，全部缺位。**

---

## 三、逐轮注入到底能驱动多少个 step？

**答案：13 个 step 里，逐轮通道能驱动的只有 1 个半，且没有一个是按 step id 驱动的。**

逐轮通道的全部内容就是 7 个状态块（`workflow.md:110-188`）。逐块拆解它们能触发的 step：

| 状态块 | 何时出现 | 块内文字能触发的 step | 判定 |
|---|---|---|---|
| `no_task` | 无指针 | 1.0（内嵌 `specrune task create` 完整命令，`:112`） | ✅ 真驱动 |
| `delegated` | 子代理无指针 | 无（纯禁令） | — 设计如此 |
| `planning` | `status=planning` | 1.1 / 1.3 / 1.4 的**语义**（散文），无命令、无 step id | ⚠️ 半驱动 |
| `planning-inline` | codex inline | 同 `planning`，更简 | ⚠️ 半驱动 |
| `in_progress` | `status=in_progress` | 2.1 / 2.2 的**语义**（散文），无 agent 名、无 skill 名 | ⚠️ 半驱动 |
| `in_progress-inline` | codex inline | 2.1 / 2.2，且**删掉了 2.2 唯一的锚点 `check.jsonl`** | ⚠️ 半驱动，且 inline 更弱 |
| `completed` | `status=completed` | 3.3 / 3.4 / 3.5 的**语义**（散文），唯一命令是 `specrune task archive`（`:186`）→ 3.5 | ⚠️ 半驱动，且几乎不可达（见第二节问题 3） |

**结论要点：**

1. **0 个 step 能被逐轮通道「按编号」驱动。** 7 个块里 `\b[123]\.[0-9]\b` 匹配数为 0。AI 无法从 breadcrumb 知道「我现在在 2.1」，因此无法自主决定调 `--step 2.1`。
2. **0 个 skill 名出现在任何块里。** `specrune-brainstorm` / `specrune-before-dev` / `specrune-check` / `specrune-break-loop` / `specrune-update-spec` 这 5 个 skill 在 `.trellis/workflow.md` 全文里**一次都没出现**（只在 `start.md:86-91` 的路由表里）。唯一提到 skill 概念的是两个 inline 块（`:148`、`:171`）的泛指「loaded through skills」。
3. **因此唯一的 step 驱动路径就是 `specrune context --mode phase --step N.N`，而它要求调用方已经知道 N.N。** 能提供 N.N 的只有 3 个 command：`start.md`（提供 1.1、2.1 两个）、`continue.md`（提供 1.1/1.3/1.4/2.1/2.2/3.3/3.4/3.5 八个）、`finish-work.md`（提到 3.4，且是反向引用）。**不在这三个 command 里的 step，只能靠 AI 通读 workflow.md 发现。**
4. **「Reading Step Detail」小节本身在 `## Phase Index` 段内**（`:220-227`，段界 `:84`–`:228`），所以 `specrune context --mode phase` 的使用者至少看得见这条命令的存在——这是当前设计里唯一的兜底，但它不告诉任何人「什么时候该用」。
5. **模型侧的两个 agent 有一半的 step 靠 `continue.md` 单点支撑。** `.opencode/agents/specrune-implement.md:11-16` 与 `specrune-check.md:11-16` 都写着「If the workflow breadcrumb or `workflow.md` tells you to dispatch an implement or check agent, read that as an instruction addressed to the main session — your own role already satisfies it」——**这说明作者已经意识到 breadcrumb 里会重复出现派发指令**，并预先给子代理打了预防针。但这只是承认症状，没有解决「breadcrumb 不点名 agent」的问题（`:162-163` 只说 "the check pass"，不说 `specrune-check` agent）。三个 agent 的 frontmatter 一致（`.opencode/agents/*.md:2` description 三份 + `mode: subagent`），`.pi/agents/*.md` 仅 frontmatter 平台差异（`name:` / `tools:`），正文逐字相同。

---

## 四、required-but-unreachable 清单

判定口径：**「无自动触发路径」＝ 该 step 既不出现在任何逐轮面包屑块里（7 个块 step-id 匹配数为 0），也不被任何 command 的路由分支直接点名，只靠「模型自发通读 workflow.md」才可能执行。**

| step | 标记 | 逐轮面包屑 | command 触发 | 判定 |
|---|---|---|---|---|
| **1.0** Create task | `[required · once]` `:231` | ✅ `:112` 内嵌完整命令 | ✅ `start.md:65-67` | **可达** |
| **1.1** Requirement exploration | `[required · repeatable]` `:241` | ⚠️ 语义有（`:137`） | ✅ `start.md:68-69`、`continue.md:24,26` | **可达** |
| 1.2 Research | `[optional · repeatable]` `:254` | ❌ | ❌ | 缺口（optional，非 gate） |
| **1.3** Configure context | `[required · once]` `:269` | ⚠️ 语义有（`:138-139`），**无命令** | ✅ `continue.md:28-29` | **可达（依赖 `/specrune-continue`）** |
| **1.4** Activate task | `[required · once]` `:288` | ❌ 仅 "before activating" 一词（`:139`），**无命令** | ✅ `continue.md:30-31`、`start.md:73-75` | **可达（依赖 command）** |
| 1.5 Completion criteria | 无标记 `:297` | ❌ | ❌ | 缺口（无标记，不算 gate） |
| **2.1** Implement | `[required · repeatable]` `:305` | ⚠️ 语义有（`:162`），**不点名 implement agent** | ✅ `start.md:76-79`、`continue.md:32` | **可达** |
| **2.2** Quality check | `[required · repeatable]` `:315` | ⚠️ 语义有（`:163`），**不点名 check agent/skill** | ✅ `continue.md:33` | **可达** |
| 2.3 Rollback | `[on demand]` `:324` | ❌ | ❌ | 缺口（on demand） |
| 3.2 Debug retrospective | `[on demand]` `:331` | ❌ | ❌ | 缺口（on demand，**且编号空洞 3.1 使其更难被引用**） |
| **3.3** Spec update | `[required · once]` `:337` | ⚠️ `:184-185` 一句口号，**丢了正文全部判断规则**；且该块几乎不可达 | ⚠️ **仅** `continue.md:34`；**`finish-work.md` 完全不提** | **required 但无可靠路径** ⛔ |
| **3.4** Commit changes | `[required · once]` `:346` | ⚠️ `:185` "Then commit and archive" 一词带过 | ⚠️ `continue.md:34` 提及；**`finish-work.md` 明确排除 commit**（`:4-5`），只在 bail-out 文案（`:42,45`）与事后假设（`:87`）里引用 | **required 但无可靠路径** ⛔ |
| **3.5** Wrap-up reminder | 无标记 `:351` | ✅ `:186` `specrune task archive <task>` | ✅ `finish-work.md:53-58`、`continue.md:35` | **可达**（无标记） |

**真正的 required-but-unreachable 只有 2 个：3.3 Spec update 与 3.4 Commit changes。**

两者的失效机制不同，需分别处理：

- **3.3**：不是「无人触发」，而是**唯一提到它的逐轮通道（`completed` 块）在正常流程里不可达**，且它的正文（`:339-344` 的两条判断规则）在块里被压缩掉。加上 `finish-work.md` 整条路径不提它 —— 于是**跑完 `/specrune-finish-work` 的任务，spec 更新 100% 不会被做**，而 3.3 标着 `[required · once]`。
- **3.4**：触发条件是 finish-work 的**反向检查**（`:40-45` 发现脏代码就 bail out），bail 后交给模型自行决定下一步，而面包屑 / skill 表 / 三个 command 里**没有任何一处把「commit」列为当前动作**。结果是 3.4 只有一条触发路径：模型读了 finish-work 的一句引用后主动去 `--step 3.4`。

**次生问题：Phase 3 的两个 gate（3.3、3.4）都在 `finish-work` 之前，而 `finish-work` 是唯一有真实命令路径的 Phase 3 入口。** 无论怎么修，`completed` 面包屑不可达这一点都必须先解决 —— 否则任何「往 breadcrumb 里补 spec 更新提示」的努力都落不了地：status 变 `completed` 的那一刻，会话指针已经被 `archive`（`store.go:913-914`）或 `set-status`（`ops.go:235`）清掉了。

---

## 五、待查（未下结论）

1. **`start.md:93` 的 "anti-rationalization table" 是上游原文还是自撰。** 生成侧（`scaffold.go` DefaultWorkflowMD）不含此句，command 是独立 asset，无法从仓库内判断来源。但无论来源，它都是死链（workflow.md 全文零匹配 `rational`）。
2. **`[workflow-state:completed]` 在存量用户项目里是否真的不可达。** 本报告基于 `store.go:913-914`（archive 置 completed + 清指针）与 `ops.go:235`（set-status 清指针）推断。存量项目的 workflow.md 若被手改过、额外写了别的块或别的 status 流转路径，结论可能不成立。**建议实机验证一次**：造一个 `status=in_progress` 的任务，跑 `specrune task archive` 前抓一轮 breadcrumb。
3. **`docs/需求规格.md` 是否对 3.1 空洞与 breadcrumb 内容缺失有正式条款。** 需求规格是行为权威（见仓库 AGENTS.md），若有条款则修复要按「先改规格」走。本轮未系统核对规格全文。
4. **tdd 模板（`workflowtemplates.go:186-242`）与 native 的 Phase 3 编号不同（3.1/3.2/3.3 vs 3.2/3.3/3.4/3.5）是有意还是笔误。** 若 tdd 模板被启用，`continue.md:34-35` 的 `3.3 → 3.4 → 3.5` 路由会**指向错误的步骤**（tdd 里 3.3 是 Wrap-up，3.4 不存在）。这可能比 native 的 3.1 空洞更严重，但需要先确认 tdd 模板的定位（是否仍在支持面内）才能定性。
