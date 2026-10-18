---
status: VERIFIED
sources:
  - path: core/internal/cli/dispatch.go
  - path: core/internal/trellis/dispatch.go
  - path: core/internal/cli/codex_hook.go
  - path: core/internal/trellis/context.go
  - path: core/internal/trellis/paths.go
  - path: core/internal/trellis/snapshot.go
revision: 1ec404f807d65b64559df0786281515281c3e123
---

# 显式派发与 Hook 输入

> 这是方案一讨论阶段的基线调查；最终采用方案二，当前行为以 prd.md/design.md 和严格派发报告为准。本文仅保留原时点的源码与实验事实。

研究代理只读调查，协调会话汇总。dispatch 显式 task 时跳过 session 解析（cli/dispatch.go:38-56）；共享 Dispatch 给 CompileContext 传显式 TaskRef 和非 nil 优先集（trellis/dispatch.go:69-97）。Codex SubagentStart 仅传父 ContextKey（cli/codex_hook.go:109-118）。本地输入 struct 无 task/底单字段（:28-33）。

NormalizeTaskRef 不会把裸名变 canonical；ResolveTaskRef 检查 repo/workflow 范围，不是 tasks-only（paths.go:245-315）。比较任务必须解析真实位置。底单有 task/agent/slug/hash/priorityPkgs，没有 snapshotId 或正文（dispatch.go:22-51）。hash 仅正文，research 候选来自全仓规范，不代表任务身份（context.go:308-339,444-445）。快照最多保留50份且写失败可降级，因此不能依赖 latest 快照恢复某张底单（snapshot.go:31-42；context.go:482-488）。

PriorityPkgs nil 会读取任务最新底单；非 nil 空 slice 表示本单无信号（context.go:308-332）。仅重新编译 B 不足以区分同任务并发的不同主题。

协调会话在临时项目用实际 CLI 复现：父绑定 A、dispatch --task B 后，底单 task 是 B，模拟 SubagentStart(session_id=父) 交付 Active task A，父绑定仍 A。此处是本地事件模拟，不冒称真实宿主运行。

[官方 Hook 文档](https://learn.chatgpt.com/docs/hooks) 本轮核对：SubagentStart 事件字段有父 session_id、agent_type/agent_id 等，没有本次派发 task/底单路径；按显式交接恢复可避免猜测。
