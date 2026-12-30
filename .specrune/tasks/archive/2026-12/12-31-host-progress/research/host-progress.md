---
status: VERIFIED
sources:
  - path: .specrune/spec/core/ipc-protocol.md
  - path: core/internal/cli/hookserve.go
  - path: core/internal/cli/workflow_receipts.go
  - path: core/internal/specrune/workflow_binding.go
  - path: core/internal/cli/codex_hook.go
  - path: plugins/codex/hooks.json
  - path: .codex/hooks.json
  - path: plugins/dsh/plugin.js
  - path: plugins/opencode/src/plugin.ts
  - path: plugins/pi/src/extension.ts
  - path: core/internal/specrune/agents_consistency_test.go
  - path: core/internal/cli/codex_hook_test.go
  - path: core/internal/cli/workflow_receipts_test.go
  - path: core/internal/cli/bridge_parity_e2e_test.go
  - path: plugins/codex/test/package.test.mjs
  - path: plugins/dsh/test/hook-bridge.test.mjs
revision: 2110745b8979a2fb97c0e74101101daf5e70d3bb
---
# 四端事件与桥接现状

仅核对本版仓库注册的事件。四端均未接入宿主回执。现有工具前置回调不能证明完成，宿主 SDK 的其他事件未在本次验证。
- Codex 的 `plugins/codex/hooks.json:4-37` 与 `.codex/hooks.json:4-37` 均注册三事件。`core/internal/cli/codex_hook.go:61-124,209-229` 只信事件 session_id，直接调用 Go。SessionStart 给入口，UserPromptSubmit 查状态，SubagentStart 按父会话为自有三角色编译。无身份或禁用时静默，失败给诊断，子代理另获不可用说明。
- DSH 的 `plugins/dsh/plugin.js:501-503,634-685,717-848,926-949` 在 agent/inbox/claimed 暂存用户文本，system-prompt/assemble 按会话目录并发取两段和状态。dsh_ 键去 session- 前缀，缺 ID 退至环境或进程。origin=subagent 或深度为正时传子角色，subagent/start 给角色正文。稳定段可回退缓存，易变段按会话供回调重读。
- OpenCode 的 `plugins/opencode/src/plugin.ts:618-630,666-670,841-928,972-1058` 在 prompt 暂存，context 用 opencode_ 加 sessionID，parentID 标记子角色，查询异常按主会话注入。稳定段进 system，易变段每轮进 messages。execute.before 做审计和 30 秒 shell 票据，声明未含调用号。
- Pi 的 `plugins/pi/src/extension.ts:635-696,966-1129` 优先 pi_ 加 getSessionId，缺失再查事件、上下文、环境或进程。session_start 按 parentSession 关闭子会话逐轮注入。before_agent_start 缓存稳定段、按变化追加易变消息。tool_call 仍给子会话 shell 带身份，session_shutdown 清缓存。
- 协议 1 由 session.context 声明 workflowReceipts=1。workflow.record 核对当前工作树和显式 contextKey，严格解码 active、stop、begin、end，核心明令排除 pi_process_。见 `.specrune/spec/core/ipc-protocol.md:43-60`、`core/internal/cli/hookserve.go:62-88,279-286`、`core/internal/cli/workflow_receipts.go:48-74`、`core/internal/specrune/workflow_binding.go:196-202`。
- 三个脚本桥按次启动，只消费上下文和状态。超预算退出码 3 不计熔断，启动失败或等待超时连续三次冷却 30 秒，成功清零。见 `plugins/dsh/plugin.js:16-53,147-251`、`plugins/opencode/src/plugin.ts:237-238,388-511`、`plugins/pi/src/extension.ts:53-54,405-526`。
- 镜像检查 `core/internal/specrune/agents_consistency_test.go:449-469` 逐字比较 Pi 和 OpenCode 插件源与 `.pi/extensions/specrune/index.ts`、`.opencode/plugins/specrune.ts`。本次比对均一致。
- 测试入口有 `core/internal/cli/codex_hook_test.go:17`、`core/internal/cli/workflow_receipts_test.go:31`、`core/internal/cli/bridge_parity_e2e_test.go:74`（Pi 和 OpenCode）、`plugins/codex/test/package.test.mjs:44`、`plugins/dsh/test/hook-bridge.test.mjs:94`。本次未运行测试。
