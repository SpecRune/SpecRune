# todo 面包屑指令的宿主到达路径与工具兼容性

---
status: VERIFIED
sources:
  - path: core/internal/specrune/workflowtemplates.go
    lines: 157-188
  - path: core/internal/specrune/scaffold.go
    lines: 337-385
  - path: plugins/claude/settings.json
    lines: 5-38
  - path: core/internal/cli/hookclaude.go
    lines: 79-96
  - path: plugins/codex/hooks.json
    lines: 3-27
  - path: core/internal/cli/codex_hook.go
    lines: 71-107
  - path: plugins/opencode/src/plugin.ts
    lines: 598-690, 811-818
  - path: plugins/pi/src/extension.ts
    lines: 1512-1581
  - path: plugins/dsh/plugin.js
    lines: 494-630
  - path: core/internal/specrune/sessionctx_budget_test.go
    lines: 16-88
  - path: core/internal/specrune/injection_invariants_test.go
    lines: 18-78
  - path: core/internal/specrune/breadcrumb_content_test.go
    lines: 259-334
revision: 0773214d
---

## 结论一览

| 宿主 | 面包屑消费路径 | 注入频率 | 模型侧 todo 工具 | 兼容性结论 |
|---|---|---|---|---|
| claude | `settings.json` UserPromptSubmit → `specrune hook-claude` → stdout 注入块（hookclaude.go:85-96 走 `workflow.state`） | 每轮 | `TodoWrite`（宿主内建，主会话） | ✅ 指令点名命中 |
| codex | `<项目>/.codex/hooks.json` UserPromptSubmit → `specrune codex-hook` → `additionalContext`（codex_hook.go:99-107） | 每轮 | 无 todo_write/TodoWrite（有功能近似的 `update_plan`） | ⚠️ 靠 "when it has one" 条件式跳过，点名名单未覆盖 |
| dsh | `plugin.js` `ctx.systemPrompt.context` 中间件每轮组态时调 `workflow.state`（plugin.js:494-630） | 每轮（runtime context 逐轮整体替换） | `todo_write`（宿主内建） | ✅ 指令点名命中 |
| opencode | `plugin.ts` `ctx.session.hook("context")` → `injectContext` → `ev.messages`（plugin.ts:610-690, 816-818） | 每轮（无去重，每轮无条件投递） | `todowrite`（宿主内建，无下划线；本机二进制权限键 `settings.permissions.tool.todowrite` 实证） | ⚠️ 名字差一个下划线，靠模型模糊匹配 |
| pi | `extension.ts` `pi.on("before_agent_start")` → append-only 消息（extension.ts:1521-1581） | 每轮取，但**逐字节相同不重复送达**（1563 行） | 无（bundle 全目录搜 todo_write/todowrite 仅命中 CC 兼容映射表，非原生工具） | ✅ 条件式自然跳过，措辞不误导 |

## 逐问回答

### 1. 消费路径是否全宿主覆盖

是，5 个宿主全部把面包屑注入主会话上下文，无遗漏：

- **claude**：`plugins/claude/settings.json` 配 SessionStart(startup/clear/compact) + UserPromptSubmit 两个事件，都 spawn `specrune hook-claude`。UserPromptSubmit 分支在 `core/internal/cli/hookclaude.go:85-96` 拼 volatile + `workflow.state` 面包屑写 stdout。
- **codex**：`plugins/codex/hooks.json` 配 SessionStart/UserPromptSubmit/SubagentStart。UserPromptSubmit 在 `core/internal/cli/codex_hook.go:99-107` 调 `localWorkflowState` 取面包屑，经 `hookSpecificOutput.additionalContext` 送达。注意安装器只写项目级 `.codex/hooks.json` 且需用户在 Codex `/hooks` 里手动信任（`plugins/codex/README.md:5-7`）——未信任时整条链静默缺席。
- **dsh**：`plugins/dsh/plugin.js:494-630`，`ctx.systemPrompt.context` 中间件在每轮 runtime context 组装时调 `workflow.state`，面包屑进 volatile 段（616-624 行）。
- **opencode**：`plugins/opencode/src/plugin.ts:816-818` 注册 `session.hook("context")`，`injectContext`（610 行起）把 `workflow.state` 块推入 `ev.messages`（663-690 行），每轮**无条件**投递、不去重。
- **pi**：`plugins/pi/src/extension.ts:1521` `before_agent_start` 每轮取面包屑，与 volatile 合并成 append-only 消息（1559-1569 行）。

### 2. 各宿主 todo 工具

- **DSH**：`todo_write`，宿主内建（本会话自身即有该工具，运行时实证）。
- **Claude Code**：`TodoWrite`，主会话内建（已知；agents/*.md 子代理的 tools 列表不含它，但 todo 指令只出现在主会话消费的 in_progress 面包屑里——子代理走 delegated 块，无 todo 句，无冲突）。
- **opencode**：本机 `~/.opencode/bin/opencode` 二进制字符串实证存在内建 todo 工具，权限键为 `settings.permissions.tool.todowrite`（"Update the todo list"）——工具名是 **`todowrite`，无下划线**，与指令点名的 `todo_write` 差一个字符。括号举例而非硬性指令，模型大概率能对上，但这是名单上的一个小空隙。
- **codex**：无 `todo_write`/`TodoWrite`；Codex 有功能近似的 `update_plan`（计划工具）。指令点名的两个名字都不命中。
- **pi**：无任何 todo 工具（`/opt/homebrew/lib/node_modules/@earendil-works/pi-coding-agent/dist` 全目录 grep，仅 `anthropic-messages-*.js` 里的 Claude Code 工具名兼容映射表含 TodoWrite，非 pi 原生工具；agent frontmatter tools 也只有 read/write/edit/bash/find/grep）。

**措辞是否会误导无工具的宿主**：`Track these steps with the host's todo tool when it has one (todo_write / TodoWrite)`——"when it has one" 是前置条件，括号是举例。codex/pi 的模型看到自己工具列表里没有这两个名字，自然跳过，不会幻觉调用不存在的工具（工具列表是硬事实）。风险仅为"损失了 codex 上 update_plan 的等价收益"，非错误行为。

### 3. 注入层：每轮还是一次性

**五个宿主全部是每轮**，"at each dispatch and each completion" 的约束有保障：

- claude/codex：UserPromptSubmit 钩子，每条用户 prompt 一次。
- dsh：runtime context 每轮整体替换。
- opencode：每次模型调用的 context 组装都注入，且明确不去重（plugin.ts:685 注释"每轮无条件投递"）。
- pi：每轮取，但 1563 行 `combined !== lastTurn.get(scoped)` —— 面包屑文本在任务状态不变时逐轮相同，**pi 不会重复送达**。指令在 in_progress 首轮进 transcript 后一直可见（append-only 历史），但不是"每轮新鲜注入"。这是五宿主中唯一的弱化点：pi 上模型每轮都能在历史里看到该指令，约束力弱于其他宿主的逐轮重申，可接受。

### 4. 长度/预算机制

两层闸门（都是测试门，非运行时截断）：

- **15KB 静默截断上限**（`injection_invariants_test.go:27`，上限源于上游 issue #154 的宿主静默截断教训）——管 stable+volatile，不含面包屑。当前约 1.8KB，余量 8 倍。
- **逐轮 token 预算**（`sessionctx_budget_test.go:16-23`）：no_task ≤200 tok（720 字节）、active task ≤350 tok（1260 字节），volatile+面包屑合计。**实测（本机跑过，全 PASS）：**
  - no_task：704/720 字节（面包屑 463，无 todo 句）
  - active：**1247/1260 字节，仅剩 13 字节余量**（面包屑 701）
- 6 行契约（`breadcrumb_content_test.go:263-269`）PASS；模板/安装副本逐字一致（R7，309 行起）PASS。

注入层没有运行时字节预算或截断逻辑——面包屑多长就送多长；风险全在测试门。新句子（约 176 字节）把 active 预算闸门的余量吃光：**下一次给 in_progress 面包屑或 volatile 模板加任何内容都会红掉 `TestActiveTaskInjectionStaysUnderBudget`**。

## 风险点汇总

1. **active 预算余量 13 字节**（sessionctx_budget_test.go:82 实测 1247/1260）：todo 句吃掉了几乎全部余量。后续要么提 `activeTaskInjectionTokens`，要么先给面包屑瘦身，否则下一个加字的人会莫名其妙撞墙。建议在任务收尾时把预算常量上调（如 350→400 tok）或在面包屑模板注释里注明余量已尽。
2. **opencode 工具名 `todowrite` 与指令举例 `todo_write` 不完全一致**：靠模型模糊匹配，建议括号里补成 `(todo_write / TodoWrite / todowrite)` 或改成泛化措辞 "the host's todo tool (e.g. todo_write, TodoWrite)"。
3. **codex 点名名单未覆盖 `update_plan`**：不算 bug（条件式措辞安全），但 codex 宿主拿不到 todo 进度 UI 收益；若在意可加 "or the host's plan tool"。
4. **codex hooks 需手动信任**（README:5-7）：未信任用户上面包屑整链缺席，与本句无关但同路径，顺带确认。
5. **pi 逐字节去重**：指令非每轮重申，仅首轮入 transcript；约束力弱化，可接受，无需改动。
