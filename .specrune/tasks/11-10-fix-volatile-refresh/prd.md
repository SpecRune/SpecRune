# 修复 DSH 易变段被 refreshContext 刷掉

## Goal

修复 SpecRune DSH 插件逐轮面包屑从未到达模型的 bug：`plugin.js` 的易变段贡献点注册静态空 `text`，waterfall 里覆写 `entry.text`，但 DSH 的 `systemPrompt.refreshContext()` 在每步请求准入前对已注册 provider 的 context 重读 provider 文本（waterfall-added 才保留），静态空串把覆写值刷掉。改为 provider `text` 回调 + per-session 缓存。

## Confirmed Facts

- 症状实测：audit 会话（session-8bb7caca）模型自报上下文无 `<workflow-state>` 块；稳定段 `<session-context>`（sections 路径）正常到达。本会话同样如此——断裂长期存在，非新近回归。
- 桥正常：用 audit 会话的 contextKey 手工按 LSP 帧调 `specrune hook-serve` 的 `workflow.state`，返回完整面包屑（Task 指针、Phase 3 正文都正确）。
- DSH 侧机制（app.asar 解包 `@deepseek-ai/dsh-system-prompt/lib/index.js`）：
  - `assemble()` 先 `resolveContext(provider)` 生成 contexts 初值，再跑 `system-prompt/assemble` waterfall，waterfall 值权威；
  - `agent-loop` 每步 `prepareRequest` 调 `refreshContext(assembly, ...)`：对每个已接纳 context **重读 provider**（`resolveContext(provider, context)`）；源码注释明示 "Contexts added **only by** the assembly waterfall retain their accepted values"；
  - `resolveContext` 对 `typeof text === "function"` 调用回调取当前值，静态串直接用。
  - sections 无 refresh 重读（"Sections ... retain the accepted assembly"）——这解释了稳定段活着、易变段死亡。
- plugin.js 现状（`~/.dsh/specrune/plugin.js`，真源 `plugins/dsh/plugin.js`，两份逐字一致）：`ctx.systemPrompt.context({ name: VOLATILE_CONTEXT, ..., text: "" })` 静态空串 + waterfall 监听器里 `result.contexts.find(...).text = ...` 覆写。
- 后果：DSH 宿主上逐轮面包屑（Step 2.1/2.2 派发指令、todo 跟踪指令、任务/阶段状态）从未进入模型上下文；模型只靠 `specrune context` 主动查询获得的索引级信息自由发挥。

## Requirements

- R1：`plugins/dsh/plugin.js`（真源）易变段改为 provider 回调模式：注册 `text: (context) => ...` 回调，回调从 per-session 缓存读最新文本；waterfall 监听器算好后写入缓存（不再依赖对 `entry.text` 的覆写存活）。
- R2：per-session 键正确：多会话并行时回调必须取到本会话/本 scope 的文本；缓存需有上限与清理（对齐现有 `stableCache`/`lastPrompt` 的规模惯例），不得跨会话串台。
- R3：稳定段路径不动（sections 写法在当前 DSH 版本工作正常）。
- R4：回调是同步的：桥调用仍留在 waterfall（异步），回调只读缓存；无缓存时返回空串（首次 assemble 前），不得在回调里做 IO。
- R5：`plugins/dsh/test/` 补回归测试：模拟「waterfall 覆写后 refreshContext 重读 provider」序列，断言静态 text 写法会丢、回调写法保留（测试以现有 node --test 组织为准；若无法直接模拟 DSH 内部类，则以最小 spy 验证回调被 refresh 路径调用并返回缓存值）。
- R6：`task plugins:test` 全绿（已知 3 个 opencode 环境固有失败除外）；`task npm:test` 不回归。
- R7：安装链同步：`plugins/dsh/plugin.js` 改动经 `node plugins/dsh/bin/specrune-dsh.mjs install`（SPECRUNE_BIN 指向本地构建）落到中立目录 `~/.dsh/specrune/plugin.js`；安装后 diff 确认一致。
- R8：端到端验证（主会话执行）：重装插件后，用新 contextKey 手工调 hook-serve 确认桥不受影响；真实新会话验证由用户择机执行（记录为手动验证项，不阻塞 task finish）。

## Acceptance Criteria

- [ ] plugin.js 回调模式实现，per-session 缓存有上限与清理。
- [ ] 回归测试覆盖「refresh 重读后文本仍在」的行为。
- [ ] `task plugins:test` 除已知环境固有 3 个失败外全绿。
- [ ] 中立目录已同步新 plugin.js。
- [ ] review.md 至少一轮 fresh check green。

## Out of Scope

- 不改 DSH 上游。
- 不改稳定段（sections）写法。
- 不做 OpenCode/Pi 宿主同等机制排查（它们的易变段是每轮投递消息，机制不同，未见症状）。

## Open Questions

- 无：refresh 语义已从 DSH 源码确认。
