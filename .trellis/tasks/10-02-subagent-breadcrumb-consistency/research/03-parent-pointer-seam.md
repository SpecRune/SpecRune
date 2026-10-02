# 03 — (a) 父指针解析的接缝（RQ3）

结论先行：**(a) 在 Go 侧的接缝为零**——`workflow.state` / `session.context` 本来就
接受任意 `contextKey`，插件把键换成 `opencode_<parentID>` 即完成「按父键查」。
真正的缺口不在 RPC 形状，在语义：主会话 finish 后镜像退化为 no_task（建任务引导
回归），以及 in_progress 正文按主会话流程撰写（§32.3 已列的诱导风险）。

## 1. 会话表现在怎么存指针（RQ3-1）

- 存储形态：每会话一个 JSON 文件 `.trellis/.runtime/sessions/<contextKey>.json`
  （`core/internal/trellis/active.go:804` `SessionPath`；§4.2 单一绑定源）。
- 写入：`SetActiveTask`（`active.go:871-898`）——`ctx[keyCurrentTask] = canonical`
  （`:890`），原子写（`writeSessionRaw`，`:825`）。
- 读取：`ResolveActiveTaskFull`（`active.go:1048-1060`）——按 contextKey 读文件取
  `keyCurrentTask`，`activeFromRef`（`:1063-1080`）构造 ActiveTask（目录不在 →
  `Stale: true`）；`ResolveActiveTask(repoRoot, contextKey)`（`:1107-1112`）是
  「已知键直查」的简版入口。
- 键无任何父子概念：文件名就是 contextKey，内容无 parent 字段、无反向索引。

## 2. RPC 形状：现状即够用（RQ3-1 续）

`core/internal/cli/hookserve.go`：

- `workflow.state` 参数：`{ repoRoot, contextKey, prompt }`（`:173-188`）；
- `session.context` 参数：`{ repoRoot, mode, contextKey }`（`:154-172`）；
- 两者对 contextKey 无校验、无归属检查——传什么键查什么键。

⇒ 「workflow.state 传 parent contextKey」**不需要新方法、不需要改参数结构**。
插件侧改动（依赖 RQ1 结论）：

```
① ctx.session.get({ sessionID }) → parentID（每会话一次，缓存）
② injectContext 内 effectiveKey = parentID ? `opencode_${parentID}` : 自身键
③ session.context 与 workflow.state 都用 effectiveKey（否则 volatile 段的
   CURRENT TASK 仍是 (none)，块内矛盾只解决一半——CURRENT TASK 在 volatile，
   见 context.go:79 与 01 附录 A 活体块）
```

新方法方案（如 `workflow.state` 加 `parentKey` 参数让 Go 侧代查）没有必要：
Go 侧不做任何它现在做不了的事，多一个参数只是把字符串拼接从 TS 挪到 Go。

## 3. 主会话 finish 之后子代理再查会发生什么（RQ3-2）

时间线（`task finish` 在主会话键上执行后）：

1. `ClearActiveTask`（`active.go:925-934`）**删除**主会话键的会话文件；
2. `ClearTaskFromSessions`（`active.go:940-979`）扫描 sessions 目录，删除**所有**
   `keyCurrentTask` 指向该任务的会话文件（返回删除数）；
3. 此后子代理持父键查询 → 文件不存在 → `ResolveActiveTaskFull` 走
   `ActiveTask{Source: SourceNone}`（`:1059`）→ `DeriveWorkflowStatus` 返回
   `no_task`（`workflow.go:320-331` 的 `active.TaskRef == ""` 分支）。

**结论：finish 后镜像退化为 no_task，建任务引导原样回归。** 此刻子代理多半也已
收尾，危害窗口小；但「主会话 finish 了、子代理还在跑最后一两轮」完全可能——(a)
在这个窗口把 PRD R2 要挡的引导又送了回去。stale 路径（指针在、目录没了，例如
archive 未 finish）则被既有语义覆盖：`StaleStatusPrefix + Source` → `stale_session`
（`workflow.go:302-306`、`:324-325`），`workflow.md` 无该状态块时 BuildBreadcrumb
落 `genericBreadcrumbBody` 兜底（`workflow.go:394-396`，见 04 §1 的兜底链）——
不空、不崩，文案无指引但方向无害。

## 4. (a) 的完整风险清单（裁决输入）

| # | 风险 | 锚点 |
|---|---|---|
| 1 | in_progress 块正文是主会话流程（dispatch/check/合并），镜像给子代理 = 诱导它做主会话的活 | `scaffold.go:293-297`、`workflowtemplates.go:144-148`；§32.3 已列 |
| 2 | finish 后退化 no_task，毒性引导回归（上文 §3） | `active.go:925-934/:940-979` |
| 3 | 子代理看到父会话的 CURRENT TASK 指着同一个任务，可能读成「我来做验证/归档」 | volatile 段内容，context.go:79 |
| 4 | 每轮多一次 `ctx.session.get`（可按会话缓存为一次） | 01 §5 |

其中 1、3 是方向性缺陷——(a) 即便实现完美，也只能做到「子代理知道父会话在干嘛」，
做不到「子代理知道自己是干嘛的」。这正是 PRD Q1 倾向 (b) 的结构原因。
