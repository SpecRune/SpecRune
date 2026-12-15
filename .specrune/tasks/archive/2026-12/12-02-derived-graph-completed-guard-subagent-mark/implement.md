# 实施：派生图完成态保护与子代理标记

> 定案见 design.md：方案 A。

## 第 0 步：验证前提

- [ ] `follow/control` 的检查顺序与 `task.fact.status`。
- [ ] `WorkflowEntry`/`followEntry`/`WorkflowRow` 的按钮条件。
- [ ] `readTriggeredSteps` 的返回结构与子代理聚合。

## 第 1 步：完成态保护

- [ ] `rpc/follow.ts`：`task.fact.status === 'completed'` → `fail('blocked', '任务已完成/已归档，无需继续')`（pause/resume 都拒绝）。
- [ ] `WorkflowEntry` 加 `status?: string`；`followEntry` 填 `task.fact.status`。
- [ ] `WorkflowRow`：移除 follow 按钮（暂停/继续）与相关 props/样式；行上只保留名称/步数/时间/标签。
- [ ] 测试：完成态 `follow/control` 返回 blocked；entry 带 status；UI 条件（纯函数/渲染测试）。

## 第 1.5 步：按会话状态启用按钮

- [ ] `SessionPort` 加 `running(session): Promise<boolean>`（`AgentLike` 加 `status?: string`；`resolveAgent` → `status === 'running'`）。
- [ ] `graph/list` 派生分支：`session = derived.sessionOf(name)`，`running = session ? await deps.sessions.running(session) : false`，entry 带 `running`。
- [ ] 画布顶栏（`Launch`）：暂停 `disabled={!running}`、继续 `disabled={running === true}`；完成态不渲染；无会话时都禁用。
- [ ] 测试：running/idle/无会话/完成态四种按钮条件（纯函数或渲染测试）。

## 第 2 步：子代理标记

- [ ] `readTriggeredSteps` 返回 `{ id, via }[]`（main 优先、去重）。
- [ ] `deriveDocument`：`via === 'subagent'` 的节点 description 前加「[子代理] 」，`data.via = 'subagent'`。
- [ ] 测试：子代理步骤带标记、主会话步骤无标记、同一步两处都有时 main。

## 第 3 步：验证

```bash
cd /Users/Dae/Downloads/codes/dsh-workflow-lite
pnpm --config.verify-deps-before-run=false test
pnpm --config.verify-deps-before-run=false exec biome check src/ tests/
pnpm --config.verify-deps-before-run=false exec tsc --noEmit
```

基线：watchKit 1 + listView 2。

## 回滚

- revert 两处改动；主会话步骤图不变。
