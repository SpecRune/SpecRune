# pkg：@gotgenes/pi-subagents

- npm：https://www.npmjs.org/package/@gotgenes/pi-subagents ；仓库：https://github.com/gotgenes/pi-packages（packages/pi-subagents）
- 取证日期：2026-09-30（registry + GitHub main 分支克隆）
- 最新版 21.8.1（2026-09-30），自 2026-05-12 起共 **189 个版本**；周下载 2,757；monorepo 236 stars / 113 open issues；最近 push 2026-09-30。SpecRune 当前硬耦合对象。
- 一句话：tintinweb/pi-subagents 的独立硬分叉，自我定位「最小、可组合的核心 + 类型化服务接缝」，是三家里唯一把跨扩展服务当头等公开 API 的。

## Agent 定义

**有证据的事实**（src/config/custom-agents.ts；src/types.ts AgentConfig）：

目录（优先级：项目 > 全局；同名可覆盖内置）：

| 层级 | 路径 |
|---|---|
| 项目 | `<cwd>/.pi/agents/*.md` |
| 全局 | `$PI_CODING_AGENT_DIR/agents/*.md`（默认 `~/.pi/agent/agents/*.md`） |

格式：Markdown + YAML frontmatter（用 pi SDK 的 `parseFrontmatter`，真 YAML 解析器），正文 = system prompt；`prompt_mode: replace|append` 决定是否保留 Pi 基础 prompt。

frontmatter 字段（加载器逐字段解析）：

```yaml
display_name: ...        # UI 展示名
description: ...         # 缺省用文件名
tools: read, grep        # 白名单；"none"/空 = 无工具；缺省 = 全部内置
model: ...               # provider/modelId 或模糊名
thinking: off|minimal|low|medium|high|xhigh|max   # 无法识别→回落继承父级并 debugLog
max_turns: N             # 0 = 无限
prompt_mode: replace|append
inherit_context: true|false   # spawn 缺省：fork 父会话
run_in_background: true|false # spawn 缺省：后台
locked: [model, tools]   # 声明调用者不可覆盖的字段（true = 全锁）
enabled: false           # 隐藏出注册表
```

内置：`general-purpose`（通用）、`Explore`（只读探索）等；agent 类型名大小写不敏感，未知类型回落 general-purpose 并附说明。

## 暴露给模型的工具

**有证据的事实**（src/tools/agent-tool.ts:184-230；src/tools/get-result-tool.ts、steer-tool.ts；README）：

1. **`subagent`** — 参数（TypeBox schema）：
   - `prompt`（string，必填）
   - `description`（string，必填，3-5 词，UI 用）
   - `subagent_type`（string，必填，类型列表动态拼进描述）
   - `model`（可选；`provider/modelId` 或模糊 `"haiku"`/`"sonnet"`）
   - `thinking`（可选；off…max）
   - `max_turns`（可选，≥1）
   - `run_in_background`（可选 bool；true=立即返回 ID）
   - `resume`（可选；agent ID，续会话）
   - `inherit_context`（可选 bool；fork 父对话）
   - 工具调用参数优先于 agent 文件；被 `locked` 的字段以 agent 文件为准并在结果里点名忽略。
2. **`get_subagent_result`** — `agent_id`（必填）、`wait`（bool，可选）、`verbose`（bool，可选，带完整会话日志）。
3. **`steer_subagent`** — `agent_id`、`message`（当前工具执行完后注入）。
4. 子代理侧工具：`ask_parent`（子代理向用户提问并结束回合，结果里带精确 resume 调用）、`notify_parent`（子代理运行中发实质性更新）。SpecRune 环境里能看到这两个工具正是来自此包。

## 进程内 / 跨扩展接缝（SpecRune 现依赖）

**有证据的事实**（src/service/service.ts 全文；src/observation/subagent-events-observer.ts；src/observation/notification.ts:166-185；src/index.ts:199）：

1. **类型化服务**（代码注释明说「Typed service published via Symbol.for() for cross-extension access」）：
   - 键：`Symbol.for("@gotgenes/pi-subagents:service")`，挂在 `globalThis`
   - 发布/取回/撤销：`publishSubagentsService` / `getSubagentsService` / `unpublishSubagentsService`（可从包 import，也可直接按符号取）
   - `SubagentsService` 接口：
     ```ts
     spawn(type, prompt, options?: SpawnOptions): string   // 立即返回 id
     getRecord(id): SubagentRecord | undefined
     listAgents(): SubagentRecord[]
     abort(id): boolean
     steer(id, message): Promise<boolean>
     resume(id, prompt, options?: ResumeOptions): Promise<ResumeResult>  // {kind:"resumed"|"refused"}
     waitForAll(): Promise<void>
     hasRunning(): boolean
     registerWorkspaceProvider(provider): () => void       // 单槽，重复注册抛错
     ```
   - `SpawnOptions`: `{description?, model?, maxTurns?, thinkingLevel?, inheritContext?, foreground?, bypassQueue?}`
   - `SubagentRecord`: `{id, type, description, status, isBackground, result?, pendingQuestion?, error?, toolUses, turnCount, maxTurns?, startedAt, completedAt?, lifetimeUsage, compactionCount, outputFile?}`
   - `SubagentStatus` = `"queued" | "running" | "completed" | "steered" | "aborted" | "stopped" | "error"`（isTerminalError = error/stopped/aborted）
2. **生命周期事件**（`pi.events`，复数 `subagents:` 前缀；常量 `SUBAGENT_EVENTS`）：
   - `subagents:created`（后台、入队前；payload 含 isBackground）
   - `subagents:started`（含从队列转 running）
   - `subagents:completed` / `subagents:failed`（同一 payload 结构）
   - `subagents:resuming` / `subagents:resumed`（续跑；resumed 事件用 status/error 区分成败，订阅者保持「每 run 一次」语义）
   - `subagents:steered` / `subagents:compacted`（含 reason、tokensBefore、compactionCount）
   - `subagents:update`（运行中子代理 notify_parent 的消息，{id,type,description,message}）
   - **completed/failed payload**（`buildEventData`）：`{id, type, description, result?, error?, status, toolUses, durationMs, tokens?: {input, output, total}}`
3. **会话持久化**：终态时 `pi.appendEntry("subagents:record", {id,type,description,status,result,error,startedAt,completedAt})`——跨扩展历史重建应读会话条目而不是仅靠内存事件。
4. **子会话生命周期事件**（fork 特有，`subagents:child:*`）：`spawning` / `session-created`（同步、先于 `bindExtensions`，可确定性注册子会话扩展）/ `bound` / `completed` / `disposed`。
5. **文档位置**：README「Event bus」一节；docs/decisions/0005（record 字段准入策略）、ADR 0002/0006/0008/0009（generative seam、prompt 继承）。

## 能力矩阵

| 能力 | 支持情况 |
|---|---|
| 并行 | ✅ 并发上限可配（默认 4）自动排队；`bypassQueue` 插队 |
| 后台 | ✅ 前台阻塞内联渲染 / 后台立即返回 + 完成通知框（模型收 `<task-notification>` XML） |
| 进度渲染 | ✅ 编辑器上方常驻 widget（spinner、token、上下文占用%、压缩次数）+ `/subagents:sessions` 只读会话查看器 |
| 恢复/steer | ✅ 中途 steer；resume 续会话（隔离 workspace 存活期内可续）；ask-back 问答回路 |
| 模型指定 | ✅ 精确 + 模糊名；thinking 七档 |
| 超时 | ⚠️ 仅 max_turns + 5 宽限回合的「体面收尾」，无时间超时 |
| 独有 | WorkspaceProvider 生成式接缝（worktree 由伴生包 `@gotgenes/pi-subagents-worktrees` 提供）、权限由 `@gotgenes/pi-permission-system` 伴生包处理、`<active_agent>` system-prompt 标签 |

无：cron 调度、内建 worktree、持久记忆、skill 预载（对比文档明确列为「上游有而本 fork 无」）。

## 安装方式

```bash
pi install npm:@gotgenes/pi-subagents
# 开发直载
pi -e ./src/index.ts
```

peerDeps：`@earendil-works/pi-ai`、`pi-tui`、`pi-coding-agent` 均 >=0.74.0；deps：croner、nanoid、typebox。

## 与 SpecRune 的相关性

- SpecRune 的 `core/internal/trellis/piplatform/extension.ts` 消费面：`Symbol.for("@gotgenes/pi-subagents:service")` 取服务 → `spawn(type, prompt, {foreground:true, description})` + `getRecord(id)` 500ms 轮询兜底 + `abort(id)`；事件订阅 `subagents:completed`/`failed`（按 id 过滤 payload）与 `subagents:started`（进度回调）。
- 这套用法与服务契约逐字对上；迁移其他包时的缺口清单见 compat-matrix.md。
