# pkg：pi-subagents-lite

- npm：https://www.npmjs.org/package/pi-subagents-lite ；仓库：https://github.com/AlexParamonov/pi-subagents-lite
- 取证日期：2026-09-30（registry + GitHub main 分支克隆）
- 最新版 1.15.0（2026-09-24），自 2026-05-26 起共 **39 个版本**；周下载 545；59 stars / **0 open issues**；最近 push 2026-09-26。
- 一句话：「Schema-first, minimal token overhead」——极简工具面（工具描述只有 `.`）、隐身注册、无跨扩展接缝；设计目标就是让最挑剔的 OpenAI 兼容网关也接受它的 schema。

## Agent 定义

**有证据的事实**（src/agents/agent-discovery.ts；src/events.ts scanAndRegisterAgents；README）：

目录（优先级 project > shared > user > 内置；同名遮蔽，类型名大小写不敏感）：

| 层级 | 路径 |
|---|---|
| 用户 | `~/.pi/agent/agents/*.md` |
| 共享 | `<cwd>/.agents/agents/*.md`（项目受信后才扫） |
| 项目 | `<cwd>/.pi/agents/*.md`（项目受信后才扫） |

格式：Markdown + **自写的朴素 frontmatter 解析器**（只支持扁平 `key: value` 与 `- item` 数组，不支持嵌套 YAML；块注释明说「Does NOT parse nested YAML structures」）。正文 = system prompt。

frontmatter 字段（`AgentConfigFromMd`）：

```yaml
name / display_name / description
tools: [read, bash]        # 白名单
exclude_tools: [...]       # 拒绝列表（gotgenes 没有，nicobailon 有对应物）
extensions: true|false|[paths]   # 子会话扩展开关
exclude_extensions: [...]
skills: true|false|[names]       # 技能开关
preload_skills: [...] | false
color: ...                 # widget 颜色
model: ...
thinking: ...
max_turns: N
max_tokens: N              # 独有：输出 token 上限
hidden: true               # 从 agent 枚举隐藏（gotgenes 用 enabled:false）
output_transcript: bool
include_context_files: bool
include_system_prompt: bool
```

内置：`general-purpose`、`Explore`；可被同名自定义覆盖，也可在 `/agents` 菜单里整体禁用（禁用即时生效于新 spawn，运行中的照旧）。

## 暴露给模型的工具

**有证据的事实**（src/registration.ts）：

1. **`Agent`** — 参数（TypeBox）：
   - `prompt`（string，必填）
   - `description`（可选 string）
   - `agent`（可选 string；枚举值动态注入所有可见 agent 名，描述可 exposing 各 agent 的 Markdown description）
   - `run_in_background`（可选 bool）
   - `worktree_path`（可选 string；独有：直接给子代理指定 worktree，支持跨仓库 worktree）
   - 严格模式（`agentToolStrictMode`）下全字段进 `required`（可空联合）+ `additionalProperties:false` + `constrainedSampling: json_schema/strict:"prefer"`——这是它「schema-first」的落点。
2. **`StopAgent`** — `agent_id`（必填）。
3. **`AgentStatus`** — 无参数，列出所有 agent（类型、短 ID、状态）。
4. **隐身注册**：三个工具的 `description` 都是 `"."`，无 promptSnippet/promptGuidelines；模型参数靠 `tool_call` 监听器注入（src/index.ts 头注释）。前台 agent 不锁会话、可被父会话中断打断；后台 agent 完全自主。
5. steering/续跑走 UI：会话查看器里 `Enter` 或 `/agents` 菜单 Steer；settled agent 可从查看器手动 continue。**没有 steer 工具**。
6. `/agents` 菜单还支持不经过 LLM 的人工 spawn。

## 进程内 / 跨扩展接缝

**有证据的事实**：

1. **没有任何跨扩展 API**。全 src 检索 `pi.events` / `events.emit` 为 **0 命中**——不发生命周期事件、不发布 Symbol 服务、无 RPC 通道。
2. 完成通知是**内部 nudge**：AgentManager 的 `onComplete` → SpawnCoordinator 批量合并（NUDGE_DELAY_MS 窗口）→ 向父会话注入完成消息（`subagent-result` 自定义消息类型，注册了 renderRenderer）。首 settle 一次性 nudge，续跑 settle 也 nudge。
3. 状态不外露：`AgentStatus = "queued" | "running" | "completed" | "turn_limited" | "aborted" | "stopped" | "error"`（src/types.ts:95）只在包内/widget 用。
4. 配置在 `~/.pi/agent/subagents-lite.json`（session_start 载入），设置项含 concurrency、widget 布局、system prompt mode、watchdog（卡死 agent 检测）等。
5. 执行模型：**进程内** `createAgentSession`（pi SDK，src/agents/agent-runner.ts:13）——与 gotgenes 同类，非子进程。

## 能力矩阵

| 能力 | 支持情况 |
|---|---|
| 并行 | ✅ 并发上限可配 |
| 后台 | ✅ 前台/后台；后台确认即返、完成自动投递 |
| 进度渲染 | ✅ 常驻 widget（运行+近期完成、成本核算）+ 会话查看器（流式思考/工具调用单行状态） |
| 恢复/steer | ✅ steer（仅 UI）+ settled 后 continue（仅 UI）；无工具级 resume 参数 |
| 模型指定 | ✅ per-agent 前置 + 菜单模型设置 + scoped models（pi >=0.83）；thinking 解析 |
| 超时 | ⚠️ max_turns / max_tokens / watchdog 卡死检测；无时间超时 |
| 独有 | worktree_path（含跨仓库）、constrained sampling 严格 schema、人工 spawn、隐身注册 |

无：任何跨扩展接缝、cron、结构化验收、mission。

## 安装方式

```bash
pi install npm:pi-subagents-lite
pi install -l npm:pi-subagents-lite   # 项目级
pi -e npm:pi-subagents-lite           # 试用
```

要求 Node >= 18、pi >= 0.82.0；deps：typebox（peerDeps pi 三件套 >=0.74.0）。

## 与 SpecRune 的相关性

- **它没有可供 SpecRune 挂靠的服务或事件**。若要兼容，只能：检测其工具（`Agent`/`StopAgent`/`AgentStatus`）存在 → 说明用户装的是 lite → 走「让模型直接调 `Agent` 工具」的路径（SpecRune 自己当编排层，用工具结果而非服务回调取终态）；或读它不存在的公开状态——事实上只能靠工具调用返回值。
- 它连「spawn 了个啥」都不广播，SpecRune 无法旁听其生命周期；这是三家里唯一接缝为零的。
