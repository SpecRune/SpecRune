# 闭环漏洞综合报告

三份切面合并：`skill-reachability.md`（skill 层）、`workflow-consistency.md`（流程层）、
`asset-drift-and-orphans.md`（资产层，本文件作者的切面）。

---

## 结论

**`specrune-update-spec` 不主动，不是 skill 的问题，也不只是「workflow 少写一行路由」的问题。
是三层同时断了，而其中最致命的一条让任何「补提示词」的修法都失效。**

| 层 | 断点 | 严重度 |
|---|---|---|
| 触发层 | workflow.md 与 7 个面包屑块**零 skill 名、零 step id** | 🔴 系统性 9/9 |
| 状态层 | `[workflow-state:completed]` **结构性不可达** → Phase 3 无自动引导 | 🔴🔴 致命 |
| 资产层 | `specrune-channel` 幽灵 skill 仍可加载，69 处命令引用全失效 | 🔴🔴 |

---

## 一、🔴🔴 致命：`[workflow-state:completed]` 结构性不可达

**这一条推翻了「往 Phase 3 面包屑补 spec 提示」这个修法。**

### 写入路径穷举

`IsUnboundStatus`（`task.go:68-70`）= `IsTerminalStatus || canceled` = `completed || done || canceled`。

| 命令 | 写 status | 清指针 | 代码位置 |
|---|---|---|---|
| `task finish` | **不写** | ✅ | `store.go:828` `ClearActiveTask`；`:818` 注释明说「不改任务状态」 |
| `task set-status completed` | ✅ | ✅ | `ops.go:201` 写 / `ops.go:234-236` `IsUnboundStatus` 为真 → `ClearTaskFromSessions` |
| `task archive` | ✅ | ✅ | `store.go:914` 写 / `store.go:966` `ClearTaskFromSessions` |

后两者是**同一次函数调用内**先写后清，中间不存在一轮注入。

### 为什么致命

面包屑的 status 由 `ResolveActiveTaskFull`（`active.go:1048-1059`）读**会话指针**的
`keyCurrentTask` 得出，`DeriveWorkflowStatus`（`workflow.go:335-346`）在 `TaskRef == ""`
时直接返回 `StatusNoTask`。

> **status 变 `completed` 的那一刻，会话指针必然已经没了**（CLI 写入路径；手改
> `task.json` 保留指针不在此列）。
> 于是没有任何一轮注入能看到 `[workflow-state:completed]` 块。

### 连带死掉的东西

`.trellis/workflow.md:180-188` 的 `completed` 块是**整个 Phase 3 唯一的逐轮引导**：

```
Phase 3 — Finish. Active task: {task}
Verify every acceptance criterion in prd.md. Update any spec this change made
stale. Then commit and archive:
  specrune task archive <task>
```

3.3（spec update，`[required · once]`）和 3.4（commit，`[required · once]`）
**两个 gate 的自动触发路径全部寄生在这个不可达的块上。**

### 与 `finish-work.md` 的叠加

用户实际执行的收尾命令 `finish-work.md`：
- `:51-63` Step 3 直接「verify → `task finish` → `task archive`」，**完全不提 3.3**
- `:4-5` 明确把 commit 排除在自己之外（「Code commits are NOT done here」）
- `:40-45` 唯一强制 3.4 的地方是**反向检查**（发现脏代码就 bail out），bail 之后
  面包屑/skill 表/三个 command 里**没有任何一处把 commit 列为当前动作**

> **跑完 `/specrune-finish-work` 的任务，3.3 与 3.4 的执行率是 0，而它们都标着 `[required]`。**

---

## 二、🔴 系统性：workflow 层整层不参与 skill 路由（9/9）

| 判据 | 计数 | 说明 |
|---|---|---|
| `workflow.md` 全文出现 `specrune-` | **0** | 唯一沾边的 `:148` 是泛指 "loaded through skills" |
| 7 个面包屑块内出现 skill 名 | **0** | `\b[123]\.[0-9]\b` 匹配数也是 **0** |
| 面包屑内出现字面量 `required` | **0** | |
| 不在 `start.md` 常驻路由表内 | 4/9 | session-insight / spec-bootstrap / meta / channel |
| 全仓 0 处名字点名 | 2/9 | `specrune-meta`、`specrune-channel` |

**逐轮通道能按编号驱动的 step：0 个。** 唯一路径是
`specrune context --mode phase --step N.N`，而它要求调用方**已经知道 N.N**。

### update-spec 为什么最弱（已知结论的补强）

它的 step 锚 `Phase 3 step 3.3` 被错放进**正文** `SKILL.md:12`，而 description
`SKILL.md:3` 无 step 号、无命令锚。宿主自动唤醒只扫 description，看不见正文。

对比：`specrune-check` description 有 `at Phase 2 step 2.2`，
`specrune-before-dev` 有 `when starting Phase 2 step 2.1`。

而它 5 处提及里：1 处是路由表**末行**（`start.md:91`），4 处是 skill 互引（弱触发）。

---

## 三、🔴🔴 `specrune-channel` 幽灵 skill

已删除特性留下的 skill 尸体，**当前可被模型加载**。

| 检查 | 结果 |
|---|---|
| `.agents/skills/specrune-channel/` | 6 文件存在 |
| `core/internal/trellis/assets/skills/` | **无此目录**（只有 8 个） |
| `grep -r specrune-channel core/` | **0 命中** |
| `specrune channel --help` | **「未知命令: channel」** |
| 模型 `<available_skills>` | **在列** |
| `.template-hashes.json:7-12` | 仍留 6 条受管 hash |

6 个文件共 **69 处** `specrune channel` 命令引用全部失效（forum.md 19 / workflows.md 18 /
progress-debugging.md 14 / workers.md 9 / SKILL.md 7 / command-reference.md 2）。
`SKILL.md:75` 的 `$TRELLIS_CHANNEL_ROOT`、`:56` 的 `channel.trusted_context_dirs`
在 `config.yaml` 里 0 命中。

**杀伤点**：description 第一句就是 `Use SpecRune channel for live multi-agent collaboration…`，
精准命中「派一个 agent」「跨 agent 评审」这类**真实高频**意图 —— 会抢占本该由
`specrune-check` / 子代理派发处理的意图，把会话带进死路。

### 为什么 `specrune update` 永远看不见它

```go
// core/internal/trellis/updater.go:79-83
for p := range templates {   // ← 只遍历本次模板集合
```

清单里有、模板集里没有的路径，永远不会被分类、不会被清理、不会被报告。
**清单声称管它，代码从不看它。**

同一根因团队踩过一次 —— `workflowtemplates.go:13` 注释：「必须**移除**哈希条目——
否则 update 会静默地把用户选定的变体覆盖回 native」。那次症状是错误覆盖，这次是彻底隐形。

**规格漏账**：`docs/需求规格.md:12`（v0.1.2）的存量交代只提了
`.trellis/workflow/agents/`，没提 `.agents/skills/`。

---

## 四、🟠 `ValidateWorkflow` 的注释描述了一张不存在的网

```go
// core/internal/trellis/workflow.go:550-554
// 校验的是上游用测试钉死的那条不变量：每个 `[required · once]`
// 步骤都必须在其所属阶段的面包屑块里被提到——面包屑是唯一的逐轮通道，
// 没提到的必做步骤会被 AI 静默跳过。
func ValidateWorkflow(w *Workflow) []string {
```

函数体（`:555-575`）只检查 4 项：`## Phase Index` 存在、有状态块、`#### 1.0` 存在、
状态块正文非空。**「required step 必须被面包屑提到」这条检查一行都没有。**

> 这条注释描述的不变量，恰好就是能提前抓住第一节和第二节的那张网。
> 注释让维护者相信有网，实际没有 —— 比缺检查更糟。

---

## 五、🟠 编号断裂与模板冲突

### native 缺 3.1

```
1.0 1.1 1.2 1.3 1.4 1.5 | 2.1 2.2 2.3 | 3.2 3.3 3.4 3.5
```

`git log -S "#### 3.1"` 无输出，首版就带。解析器 `Workflow.Step()` 是逐字等值匹配，
CLI 侧 `context.go:177-181` 不判空 → `specrune context --mode phase --step 3.1`
**静默成功、退出码 0、stdout 空**。

### 🔴 tdd 模板与 native 编号冲突（比 3.1 空洞更严重）

| 模板 | Phase 3 编号 |
|---|---|
| native | `3.2 Debug retrospective` / **`3.3` Spec update** / **`3.4` Commit** / `3.5` Wrap-up` |
| tdd（`workflowtemplates.go:230-242`） | **`3.1` Spec update** / **`3.2` Commit** / `3.3` Wrap-up` |

而 `continue.md:34-35` 的路由写死：

```
- `in_progress` + check passed → step **3.3** (spec update) → **3.4** (commit)
  → **3.5** (wrap up / archive)
```

**若 tdd 模板被启用，这条路由指向的 3.3 是 Wrap-up、3.4 不存在** ——
spec update 与 commit 两个 gate 被静默跳过，且无任何报错。

旁证：native 缺 3.1 而 tdd 有 3.1，说明 native 的 Phase 3 是**在 tdd 编号基础上插入了一个
步骤却没重排**。

---

## 六、🟡 其余确认项

| # | 问题 | 位置 |
|---|---|---|
| 1 | `start.md:93` 死链：指向 workflow.md 的 anti-rationalization 表，全文 `rational` 零匹配。**它是整张 skill 路由表的页脚，污染 5/5 skill 的可信度** | `assets/commands/start.md:93` + 2 副本 |
| 2 | `start.md:34` 半死引用：声称 `--mode phase` 给「step list」，但 PhaseIndex 输出段（`:84-228`）内 `####` 数为 **0** | 同上 |
| 3 | `done` / `canceled` 是合法 status 但**无面包屑块**，落零信息兜底；`start.md`/`continue.md` 的路由分支也全缺这三个状态 | `task.go:19-23` vs `workflow.md` 7 块 |
| 4 | `in_progress-inline` 块把 2.2 唯一锚点 `check.jsonl` 整个删掉，inline 模式下 check 阶段无存在依据 | `workflow.md:169-173` |
| 5 | `start.md:76-79` 对 `in_progress` 硬编码 `--step 2.1`，会把已实现完的用户打回重新实现；`continue.md:32-35` 恰恰正确区分了三个子状态却无人导向它 | — |
| 6 | 「激活任务前先问用户确认」这条门槛**只活在 `continue.md:30-31`，不在 workflow.md** —— 只读 breadcrumb 的 AI 永远学不到 | — |
| 7 | agent 与 skill 同名 `specrune-check`：`.opencode/agents/specrune-check.md` 与 `.agents/skills/specrune-check/SKILL.md` 并存。`extension.ts:1014` 把该名映射到 **agent**，`start.md:89` 指向 **skill** | 见下 |
| 8 | `{task}` 占位符从未被替换，5 个块 + 2 个模板全是字面量。**已有案底**：需求规格 §24.3 明确记载「不在本任务修」 | 本轮注入可见 |

### 关于第 7 条（同名冲突）

实测本轮上下文：`<available_subagents>` 与 `<available_skills>` 各有一个 `specrune-check`。
宿主按工具类型（`subagent` vs `skill`）分开列举，**不会误路由**。

但两个 artifact 承载的闭环职责不同：

| artifact | 是否含 update-spec 交棒 |
|---|---|
| skill `.agents/skills/specrune-check/SKILL.md:57-60` | ✅ 「If this change taught something non-obvious, load `specrune-update-spec`」 |
| agent `.opencode/agents/specrune-check.md` | ❌ 全文 0 次 `update-spec`，0 次 `.trellis/spec` |

**而 workflow 2.2 正文（`:317`）说「Dispatch the check sub-agent」—— 走的是 agent 路径，
恰好是丢掉交棒那一半的路径。** 模型按 workflow 正文办事，就永远看不到那句交棒。

这是「闭环在收口处断开」的第二个独立机制，且与第一节（completed 不可达）叠加。

---

## 七、闭环断点定位

```
学到 ──→ 捕获 ──→ 落 spec ──→ 回灌
  │        │         │           │
  │        │         │           └─ before-dev（唯一读者，唯一被 start.md:88 一点名）
  │        │         └─ update-spec ① description 无 step 锚 ② 常驻曝光仅路由表末行
  │        │            ③ 唯一常驻通道（completed 块）不可达 ④ finish-work 完全不提
  │        └─ check skill:60 有交棒 —— 但 agent 版没有，而 workflow 正文指向 agent
  └─ session-insight / break-loop —— 不在路由表，全靠 skill 互引
```

**三处独立断点，任意一处都足以让闭环断开：**

1. **状态层断点**（最致命）：Phase 3 无自动引导，3.3/3.4 执行率 0
2. **触发层断点**：workflow 整层零 skill 名，update-spec 的 step 锚错放在正文
3. **载体层断点**：workflow 2.2 指向 check **agent**，而交棒只写在 check **skill** 里

而实际产出里 spec 更新**确实在发生**（`9cb8760` / `618bd83` / `edd42d4` 三条 `docs(spec):`
提交，质量不差）。**说明闭环靠的是模型自发的判断力，不是制度。** 制度保证的是
「不写检查也能过」——`ValidateWorkflow` 那张不存在的网就是这个保证的终点。

---

## 八、修复优先级建议（本任务只调研，不执行）

| 优先级 | 动作 | 解决 |
|---|---|---|
| **P0** | 删 `.agents/skills/specrune-channel/` + 清 `.template-hashes.json` 6 条 | 三 |
| **P0** | `AnalyzeChanges` 覆盖「清单有、模板集没有」的差集，至少报告——**与上一条同根因**（删了 core 资产没清安装副本），孤儿已产生一次，机制缺口还在 | 三（防复发） |
| **P0** | **Phase 3 引导改挂 `in_progress` 块**（唯一可达的收尾态），而不是往 `completed` 块补 | 一 |
| **P0** | `finish-work.md` Step 3 补 3.3，并让 bail-out 文案指向具体命令而非只说「回 3.4」 | 一 |
| **P1** | 7 个面包屑块补 skill 名 + 关键 step id | 二 |
| **P1** | workflow 2.2 正文与 check skill 对齐（交棒搬进 agent，或正文改指 skill） | 六.7 |
| **P1** | `ValidateWorkflow` 补上注释宣称的那条检查，或删掉注释 | 四 |
| **P1** | 统一 tdd 与 native 的 Phase 3 编号；`continue.md` 路由改为按标题匹配 | 五 |
| **P1** | `start.md:76-79` 的 `in_progress` 分支别硬编码 `--step 2.1`；或明确写「已实现完请改用 `/specrune-continue`」 | 六.5 |
| **P2** | 修 `start.md:93` 死链、`:34` 半死引用 | 六.1-2 |
| **P2** | 补 `done`/`canceled` 面包屑块与路由分支 | 六.3 |
| **P2** | 「激活前先问用户确认」的门槛从 `continue.md` 搬进 workflow.md 真值层 | 六.6 |
| **P3** | `{task}` 占位符（§24.3 已有案底，按原计划单独走） | 六.8 |

**关于 P0 第二条的技术说明**：不建议改为「终态不清指针」——
`IsUnboundStatus` 的解绑是 §35 的刻意裁决（取消的任务不该再往里注入上下文），
改它要动需求规格。把 Phase 3 引导前移到 `in_progress` 块是零规格代价的解法。

---

*本任务只调研。三份 research 文件 + 本综合报告，未修改任何 skill / workflow / 资产文件。*