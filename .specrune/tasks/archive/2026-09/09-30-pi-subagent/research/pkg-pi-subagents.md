# pkg：pi-subagents（nicobailon）

- npm：https://www.npmjs.org/package/pi-subagents ；仓库：https://github.com/nicobailon/pi-subagents
- 取证日期：2026-09-30（registry + GitHub main 分支克隆）
- 最新版 0.73.1（2026-09-27），自 2026-01-24 起共 **142 个版本**；周下载 185,674；3,789 stars / 7 open issues；最近 push 2026-09-30。
- 一句话：全家桶式子代理系统——单工具 + 动作面、脚本化工作流、后台分离进程、任务(mission)/定时/验收门/看门狗，生态里功能最重的一个。

## Agent 定义

**有证据的事实**（来源 docs/agents.md「Where agents live」「Frontmatter reference」；src/agents/agents.ts）：

目录（优先级从低到高）：

| 层级 | 路径 |
|---|---|
| 内置 | `~/.pi/agent/extensions/subagent/agents/` |
| 已安装包 | 包清单 `pi-subagents.agents` 或 `pi.subagents.agents` 指向的目录 |
| 用户 | `~/.pi/agent/agents/**/*.md`（递归） |
| 项目 | 项目配置目录 `agents/**/*.md`（标准 Pi 即 `.pi/agents/**/*.md`），另兼容读 legacy `.agents/**/*.md`，同名时项目配置目录赢 |
| 额外 | 设置 `subagents.agentScanDirs` 增加递归扫描根、`subagents.agentExcludeDirs` 剪枝；`agentScope: user/project/both` 控制发现范围 |

格式：Markdown + YAML frontmatter，正文为 system prompt（`systemPromptMode: replace` 默认替换 Pi 基础 prompt，`append` 保留）。

frontmatter 字段（完整示例见 docs/agents.md，共 25+ 字段）：

```yaml
name: scout            # 必填标识
package: code-analysis # 可选命名空间 → 注册为 code-analysis.scout
description: ...
advertise: true        # 是否把该 agent 放进父 prompt 的工具说明
aliases: explorer, code-scout
tools: read, grep, find, ls, bash, mcp:chrome-devtools   # 严格白名单，支持 mcp: 前缀
excludeTools: bash     # 拒绝列表
extensions: ...        # ambient 扩展：缺省继承/空=不加载/列表=精确加载
subagentOnlyExtensions: ./tools/child-only-search.ts     # 仅子会话加载的扩展
model: claude-haiku-4-5
thinking: high         # 运行时拼成 model:level 后缀
systemPromptMode: replace
inheritProjectContext / inheritGlobalContext / inheritSkills: false
defaultContext: fresh | fork
skills / skillPath: ...
output: context.md    / defaultReads / defaultProgress
async: true            # 缺省前台还是后台
timeoutMs: 900000 / toolTimeoutMs: 600000
acceptance: {"level":"none","reason":"..."} / acceptanceRole: read-only|writer
interactive: true      # 仅解析、未强制
maxSubagentDepth: 1 / allowNestedSubagents: true / allowedAgents: scout, reviewer
memory: ...            # 角色级持久记忆
```

内置 7 角色：scout / researcher / evidence-auditor / worker / reviewer / oracle / delegate（Claude Code 兼容别名 advisor）。

## 暴露给模型的工具

**有证据的事实**（docs/tool-reference.md；src/extension/tool-activation.ts、schemas.ts）：

1. **`subagents_enable`（加载器）**：全新会话初始只暴露这个小工具；模型获「当前请求或项目指令授权」后调用它，下一轮才换取完整 `subagent` schema。目的是省 token + 防止模型乱委派。
2. **`subagent`（单工具 + 巨型参数面）**，关键参数：
   - `agent`（目标 agent 名）、`task`（直接子任务文本）
   - `action`（几十个管理动作：list / guide / status / steer / stop / resume / children.list / mission.* / schedule.* / lane.* / inspector.* / doctor / worktree.* …）
   - `context: fresh | fork | profile`
   - `model: "provider/id:thinking"`（后缀覆盖 thinking）
   - `async`（默认 true=后台；false 阻塞父会话）
   - 工作流：内联 `workflowScript`（`runs.run` / `runs.all` API）或 `workflowScriptPath`，支持 chain/parallel/scatter-gather
   - 预算/超时：`timeoutMs`/`maxRuntimeMs`、`toolTimeoutMs`、`toolBudget`、`usageBudget`、`checkpointBeforeDeadlineMs`
   - 隔离：`isolation: none | worktree`、`baseRef`、`cwd`、`machine`（Herdr 远程机）
   - 验收：`acceptance` / `gate`（宿主跑验证命令，JSON 输出可成 structuredOutput）
3. **`bg_wait`**：等待无原生通知的后台/分离作业，同轮拿结果。

## 进程内 / 跨扩展接缝

**有证据的事实**（docs/extension-api.md；src/api/*、src/shared/types.ts:2408-2414、src/integrations/herdr-status.ts）：

接缝风格是「**版本化事件总线 RPC + 子路径导出的类型化模块**」，**没有**简单的 Symbol 服务对象：

1. **事件总线 RPC**：`subagents:rpc:v1:ready` / `subagents:rpc:v1:request` / `subagents:rpc:v1:reply:<requestId>`。方法：`ping, status, manage, spawn, steer, interrupt, stop, resume, cost`。请求信封 `{version:1, requestId, method, params}`，回信 `{version, requestId, success, data|error{code,message}}`。`ping.capabilities` 广告能力键（`events.asyncComplete`、`managementActions`、`fleetStatus:{version:1}`、`cost:{version:1}`、`resume`、`nonRecoveringSteer` 等）。spawn 仅异步。
2. **生命周期事件**（`pi.events`，注意是单数 `subagent:` 前缀）：
   - `subagent:async-started`、`subagent:async-complete`、`subagent:process-terminal`、`subagent:control-event`、`subagent:steering-notice`
   - 结构化委派走 `prompt-template:subagent:*` 事件族（`SUBAGENT_DELEGATION_REQUEST_EVENT` / `_RESPONSE_EVENT`）
3. **运行时注册 agent**：向 `pi-subagents:runtime-agent-register:v1` 同步 emit `{version:1, name, definition:{description, systemPrompt, tools?}}`，handler 把结果写回 `request.result`（`{ok:true, registration:{dispose}}|{ok:false, error}`）。亦有子路径导出 `pi-subagents/agents` 提供同契约。
4. **Symbol.for 注册表**（全部版本化+畸形校验，主要给自家子模块/受信宿主用，不是给第三方当简单服务用的）：
   - `pi-subagents.workflow-resources.v1`（受信工作流资源）
   - `pi-subagents.completion-send-registry.v1`
   - runtime-agent registry、background-work registry、external-job-provider registry、external-run registry、capability-ceiling registry（键名常量各自定义）
5. **子路径导出**（需要把 pi-subagents 作为可解析依赖）：`pi-subagents/workflow-resources`、`pi-subagents/external-runs`、`pi-subagents/preflight`、`pi-subagents/delegation`、`pi-subagents/agents`、`pi-subagents/required-child-extensions`、`pi-subagents/intercom-bridge`。文档明说：「A separately installed Pi package is not automatically a Node dependency of another package」，此时应直接用事件契约。
6. **状态/工件是文件**：async run 有 lifecycle/status/result/event/process-terminal 工件路径（FleetView、`status` 动作、`data.fleet` DTO 都以它为准）；`pi.events` 明确 in-process only，跨进程用文件工件或 pi-intercom。
7. 有一个 `Symbol.for("@earendil-works/pi-coding-agent:theme")` 的宿主主题读取（child-session.ts），说明读宿主符号是惯例。

## 能力矩阵

| 能力 | 支持情况 |
|---|---|
| 并行 | ✅ 并行 lane、脚本化 fan-out、`maxSubagentSpawnsPerRun`（默认 64）+ 并发/会话累计预算 |
| 后台 | ✅ 默认后台；后台子跑在**分离 runner 进程**（宿主 SDK），前台子跑在父进程内 |
| 进度渲染 | ✅ 会话内流式 + FleetView 常驻面板 + `/subagents-fleet` inspector + chat live-card |
| 恢复/steer | ✅ steer 3 模式（steer/follow_up/auto）、`resume` 复活（含 exclusive session lease、file-only 输出） |
| 模型指定 | ✅ per-agent/launch/fuzzy/id 精确、`:thinking` 后缀、model scope 允许列表 |
| 超时 | ✅ run 级（默认前台 30min）、tool 级硬超时、deadline 前 checkpoint |
| 独有 | missions、cron/interval 调度、acceptance gates、watchdog、worktree 隔离、外部 CLI agent（Herdr）、跨机、成本核算、structuredOutput |

## 安装方式

```bash
pi install npm:pi-subagents
```

背景子进程用宿主 SDK：官方 0.86.1+ 独立发行版经内嵌 SDK 加载同一 runner（docs/standalone-background.md）。

## 与 SpecRune 的相关性

- SpecRune 想兼容它，唯一进程内途径是 `subagents:rpc:v1:*` 事件 RPC（spawn 仅异步、按 runId 领结果），或消费 `subagent:async-complete` 等单数前缀事件；**没有** `getRecord` 式同步轮询 API（`status` RPC 可查但形状完全不同）。
- 它的 agent 名空间、状态、完成通知与另两家无互认。
