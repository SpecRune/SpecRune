# DSH 插件的易变上下文注入位置导致前缀缓存全废

## Goal

specrune 的 DSH 宿主插件把易变上下文放进了 prompt 前缀区，加上
`RenderSessionStable` 里含会变的 `RECENT SESSIONS`，导致每次 git 操作或会话记录后
整段前缀缓存失效。实测 oMLX 上 29 万 token 对话改一个字符即全量重算（cached=0，
111 秒）；把易变段移到末尾后复用率 98.5%（重算 5,000 token，3-5 秒）。

本任务：把会话时间线移出稳定段，让 DSH 的易变 context 排在运行时快照最后，并用
回归闸门钉住这两条性质。

## Confirmed Facts

### 缓存为什么按前缀失效

宿主（oMLX / Anthropic / OpenAI）的 prompt cache 从序列开头逐块比对，遇第一个不同
块即截断，顺序固定为 `tools → system → messages`。Anthropic 官方文档
（Prompt caching, "Structuring your prompt"）：

> Place static content (tool definitions, system instructions, context, examples)
> at the beginning of your prompt.

### 问题 1：`RenderSessionStable` 含会变的会话时间线（核心源码）

`core/internal/specrune/sessionctx.go:347` 的 `RenderSessionStable` 在 `:356` 调用
`appendTimelineSection`（定义于 `:641`），把 `## RECENT SESSIONS` 渲染进稳定段；
数据源是 `BuildSessionContext` 的 `ctx.Timeline`（`:318` → `RecentTimeline`），
**每执行一次 `specrune session record` 就会变**。

规范自己的硬约束列的是「身份 / 包 / 路径」，不含时间线：
`.specrune/spec/injection-chain.md:39-48` 要求注入 systemPrompt 的内容逐字节稳定、
易变状态一律走 append-only 消息。

### 问题 2：DSH 插件的易变段位置（插件）

`plugins/dsh/plugin.js:622-627`：

```javascript
order: ctx.systemPrompt.getContextOrder("SUBAGENT_DELEGATION"),   // 具名位置中间
```

DSH 的 `CONTEXT_ORDERS` 只有 6 个具名位置（`WORKING_DIRECTORY:100` /
`SANDBOX_POLICY:110` / `APPROVAL_POLICY:115` / `SUBAGENT_DELEGATION:120` /
`HARNESS_SOURCE:200` / `WEB_SURFACE:210`，见
`@deepseek-ai/dsh-system-prompt/src/index.ts:167-188`），没有「末尾」这个名字；
`context.order` 是任意 finite number、按升序排列。

### 本次核实：DSH 的实际注入面

- DSH NEXT（2026-11-19 构建）里 `ctx.systemPrompt.context()` 是**缓存安全的
  user-role 快照**：`renderContextSections` 按 order 排序后，由
  `RuntimeContextProjection.project` 合成一条 `<system-reminder>` user 消息，
  内容不变则不重发（`dsh-agent-loop/src/runtime-context.ts`、
  `dsh-agent-loop/src/agent.ts:440-500`）。
- 本会话实测（`~/.dsh/sessions/.../session.v4.jsonl.zstd`）：
  `system/message`（seq 14，12,753 字节）含 `SESSION CONTEXT (STABLE)` 与
  `## RECENT SESSIONS`（偏移 769），**不含** VOLATILE；VOLATILE 在
  `user/message` 的 runtime-context 快照里（seq 18，1,762 字节，偏移 901）。

结论：**问题 1 是确定的破坏源**（`RECENT SESSIONS` 在 system prompt 里）；
问题 2 的 order 在当前机制下只决定快照内部顺序，但「易变内容排最后」对任何
前缀式缓存都更安全，且作者实测把 order 移到末尾后复用率 98.5%——两处都改。

### 其他宿主（对照组）

| 宿主 | 注入方式 | 废不废 system 前缀 |
|---|---|---|
| codex | `plugins/codex/hooks.json` 的 `UserPromptSubmit`（user 上下文） | 否 |
| opencode | stable → `ev.system`（`plugin.ts:857-861`），volatile → messages（`:895-905`，注释「绝不进 system」） | 时间线在 stable，理论上有风险 |
| pi | stable → 结构化 prompt 段（`extension.ts:1002-1037`），volatile → append-only 消息（`:1039-1065`）；stable 有进程内缓存 | 否（缓存吸收） |
| claude | `hook-claude`：SessionStart 注入 stable、UserPromptSubmit 每轮注入 volatile | 否（hook 输出是 user 上下文） |
| dsh | stable → `systemPrompt.section`，volatile → runtime-context user 快照 | **是**（时间线在 stable） |

### 现有测试的盲点

`core/internal/specrune/injection_invariants_test.go:113` 的
`TestStableSegmentSurvivesVolatileChangesWithoutByteDrift` 只验证「新增任务」，
注释写明「只动易变事实：新增一个活跃任务」。**没验证「新增会话记录」**——而时间线
恰在 STABLE 段。把变化动作换成 `writeSessionRecord(...)`，该测试必然失败，说明
问题 1 是测试覆盖的空白，不是「已知并接受」的设计。

### 实测影响（oMLX，M3 Ultra + M5 Max helper）

改前（易变内容在 system 前缀区，GIT STATUS "3 changes" → "4 changes"）：

```
cached=0，重算 164,960 token，111 秒
```

改后（易变段在末尾，同一处改动）：

```
cached=163,840，重算 1,113 token，5 秒
```

真实 DSH 会话（改 order 后）：

```
12:33:11  重算 4,431 / 共 294,418   reused=289,987   → 98.5%
12:35:17  重算 7,262 / 共 297,249   reused=289,987   → 97.6%
```

## Requirements

1. **R1**：`RenderSessionStable` 只含会话内不变的事实（身份 / 包 / 路径），时间线
   移出；`--mode stable` 输出因此少一段。
2. **R2**：时间线仍在逐轮注入面可见（只留最近一条），「上次做到哪」不丢。
3. **R3**：DSH 的易变 context 排在运行时快照所有 context 之后，且不依赖「具名位置表
   里恰好没有更靠后的名字」。
4. **R4**：两条回归闸门——新增会话记录后稳定段逐字节不变；DSH 注册的 order 大于
   所有具名位置。
5. **R5**：规范与实现同步，不再有「时间线只在 stable」的陈述（`injection-chain-impl.md`、
   `sessions-memory.md`）。

## Acceptance Criteria

- [ ] `appendTimelineSection` 不再出现在 `RenderSessionStable` 中；`RenderSessionVolatile`
      含最近一条摘要（Go 测试覆盖）。
- [ ] 新增一条会话记录后，同一上下文构建出的 `RenderSessionStable` 逐字节不变
      （新测试；在旧实现上该断言失败）。
- [ ] `plugins/dsh/plugin.js` 注册的易变 context `order === Number.MAX_SAFE_INTEGER`，
      node 测试断言它大于所有具名位置。
- [ ] `go test ./...`（core）与 `npm --prefix plugins/dsh test` 全绿。
- [ ] `injection-chain-impl.md` 与 `sessions-memory.md` 不再声称时间线属于 stable。
- [ ] （用户环境）真实长会话验证：`specrune session record` 后与 git 操作后，prompt
      cache 复用率保持 95% 以上。

## Out of Scope

- 各宿主自身的 prompt cache 实现。
- 方案 C（易变内容整体改走宿主 messages）：DSH 的易变段本来就是 user-role 快照，
  opencode/pi/codex 各有 messages 通道；重写四条注入路径不在本任务。
- 方案 D（注入位置做成配置项）。
- opencode / pi / codex / claude 插件的代码改动（审查结论：行为正确或影响可忽略）。
- 时间线内容本身的取舍与条数上限（`TimelineDefaultLimit`）。
- 注入体量上限（`maxInjectedBytes` 闸门不改）。
- `tauri-revive/`（已废弃、gitignore 的旧目录）。

## Open Questions

（无。analysis.md 已逐条解决：时间线走 B1 进 volatile；DSH 的易变段是 user-role
快照，不需要 `appendMessage`；`RenderSessionStable` 只被 CLI `context` 消费；claude
经 `hook-claude` 注入 user 上下文（SessionStart→stable、UserPromptSubmit→volatile），
不废 system 前缀；`RenderSessionText` 的 default 输出不受影响。）
