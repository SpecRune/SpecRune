# 兼容性接口对比矩阵：三包 + 宿主

取证日期：2026-09-30。对象：`pi-subagents`（nicobailon，下称 **NB**）、`@gotgenes/pi-subagents`（下称 **GG**）、`pi-subagents-lite`（下称 **Lite**）、pi 宿主 0.99.1（下称 **Host**）。逐包证据见同目录 pkg-*.md 与 pi-native-subagents.md。

## 0. 一图总览

| 维度 | NB | GG | Lite | Host |
|---|---|---|---|---|
| 执行模型 | 前台：父进程内会话；后台：分离 runner 进程 | 进程内 `createAgentSession` | 进程内 `createAgentSession` | （示例）独立 pi 子进程 |
| 模型工具 | `subagents_enable` + `subagent`（action 面）+ `bg_wait` | `subagent` + `get_subagent_result` + `steer_subagent` | `Agent` + `StopAgent` + `AgentStatus` | 无 |
| 跨扩展接缝 | 版本化事件 RPC（v1）+ 单数前缀生命周期事件 + 子路径导出 | `Symbol.for` 类型化服务 + 复数前缀生命周期事件 + `subagents:record` 会话条目 | **无** | 仅通用原语（pi.events / appendEntry / SDK） |
| 完成通知 | 原生 async 完成唤醒 + `subagent:async-complete` 事件 | `<task-notification>` XML 注入 + `subagents:completed/failed` 事件 | 内部 nudge 注入消息，**无事件** | — |
| 状态词表 | run/lifecycle 工件（文件），异步 runId 体系 | queued/running/completed/steered/aborted/stopped/error | queued/running/completed/turn_limited/aborted/stopped/error | — |

## 1. Agent 定义格式

### 1.1 目录

| 层级 | NB | GG | Lite |
|---|---|---|---|
| 项目 | `.pi/agents/**/*.md`（= 项目配置 agents 目录）+ legacy `.agents/**`（同名时项目配置赢） | `.pi/agents/*.md` | `.pi/agents/*.md` |
| 共享/工作区 | `.agents/**`（legacy） | — | `.agents/agents/*.md` |
| 用户 | `~/.pi/agent/agents/**/*.md` | `$PI_CODING_AGENT_DIR/agents/*.md`（默认 `~/.pi/agent/agents/`） | `~/.pi/agent/agents/*.md` |
| 包/内置 | 包清单 `pi.subagents.agents`；内置 `~/.pi/agent/extensions/subagent/agents/` | 编译进包 | 编译进包（可禁用） |
| 递归子目录 | ✅ | ❌（一层） | ❌（一层） |

**判定：目录高度可对齐。** `.pi/agents/*.md` + `~/.pi/agent/agents/*.md` 三家都扫，同名优先级都是「项目 > 用户 > 内置」。SpecRune 把 agent 定义放这两个位置即可被三家发现。⚠️ 注意 Lite 出于项目信任只在受信项目里扫项目目录（GG/NB 无此门禁——NB 有 trust 相关回归测试 #8261 于宿主侧，需实测）。

### 1.2 frontmatter 字段

| 字段 | NB | GG | Lite | 可对齐？ |
|---|---|---|---|---|
| `name` | ✅（可加 `package:` 命名空间、`aliases`） | ✅（=文件名） | ✅（=文件名，可覆盖） | ✅ 三家同义 |
| `description` | ✅（`advertise` 控制是否进父 prompt） | ✅（缺省=文件名） | ✅（可经 exposeDescriptions 进工具描述） | ✅ |
| `tools` | ✅ 白名单 + `mcp:` 前缀 + `excludeTools` | ✅ 白名单（`none`/空=无） | ✅ 白名单 + `exclude_tools` | ✅（语义同=allowlist；注意 GG 语法 `tools: a, b` 或 `[a,b]`，Lite 朴素解析两种也收） |
| `model` | ✅ | ✅（可 `inherit`） | ✅ | ✅ |
| `thinking` | ✅（运行时拼 `:level` 后缀） | ✅ 七档 | ✅ | ✅（枚举取交集 off/low/medium/high 保守安全） |
| `max_turns` | ✅ | ✅（0=无限） | ✅ | ✅ |
| 正文=system prompt | ✅ + `systemPromptMode` | ✅ + `prompt_mode` | ✅ | ✅ |
| 上下文继承 | `inheritProjectContext/GlobalContext/Skills`、`defaultContext: fresh\|fork` | `inherit_context` | `include_context_files`、`include_system_prompt` | ⚠️ 名同义不同，只能按包映射 |
| 扩展/技能 | `extensions`、`subagentOnlyExtensions`、`skills`、`skillPath` | —（子进程内全继承父） | `extensions`、`exclude_extensions`、`skills`、`preload_skills` | ❌ NB/Lite 方向相反（白/黑名单），GG 无此概念 |
| 输出/验收 | `output`、`defaultReads`、`defaultProgress`、`acceptance`、`acceptanceRole`、`maxOutput` | — | `output_transcript` | ❌ NB 独有体系 |
| 超时 | `timeoutMs`、`toolTimeoutMs` | —（无时间超时） | —（max_tokens/watchdog） | ❌ |
| 嵌套/隔离 | `maxSubagentDepth`、`allowNestedSubagents`、`allowedAgents`、`isolation: worktree` | —（嵌套交由宿主/子会话） | `worktree_path`（spawn 参数而非 frontmatter） | ❌ |
| 杂项 | `interactive`（解析不强制）、`memory` | `locked`、`enabled`、`display_name`、`prompt_mode`、`run_in_background`（默认值） | `hidden`、`color`、`display_name`、`max_tokens`、`run_in_background` 由调用参数定 | GG `enabled:false` ≈ Lite `hidden:true`；`locked` 为 GG 独有 |

**判定：核心五件套（name/description/tools/model/正文）可对齐**，写「交集 frontmatter」即三家通吃；扩展字段必须按包分叉。GG 的 `parseFrontmatter` 是真 YAML，Lite 是朴素解析器——**交集字段务必保持扁平标量/一层数组**，避免 Lite 解析失败。

## 2. Spawn 面

| 概念 | NB | GG | Lite | 对齐难度 |
|---|---|---|---|---|
| 工具名 | `subagent`（先 `subagents_enable` 解锁） | `subagent` | `Agent` | 低（探测即知） |
| 任务文本参数 | `task` | `prompt` | `prompt` | 低 |
| agent 选择参数 | `agent` | `subagent_type` | `agent` | 低 |
| 后台运行 | `async`（默认 true） | `run_in_background` | `run_in_background` | 低（语义注意 NB 反默认） |
| 模型覆盖 | `model`（支持 `:thinking` 后缀） | `model`（模糊名） | `model` | 中（模糊名解析各家不同） |
| 上下文继承 | `context: fresh\|fork\|profile` | `inherit_context` | —（frontmatter 才有） | 中 |
| 同步等待结果 | `async:false` 阻塞 | 前台即阻塞（工具内 await） | 前台即阻塞（不锁会话） | 低 |
| 程序化 spawn（无 LLM） | RPC `spawn`（仅异步） | 服务 `spawn()` 立即返 id | ❌ 只能经 LLM 工具或 `/agents` 人工 | **高（Lite 无解）** |
| 轮询查状态 | RPC `status`（DTO 形状完全不同） | 服务 `getRecord(id)` | `AgentStatus` 工具（LLM 面，非程序 API） | **高** |
| 中止 | RPC `stop` / action | 服务 `abort(id)` / `StopAgent` 类比 | `StopAgent` 工具 | 中（Lite 只能经 LLM 工具） |
| steer | RPC `steer`（3 模式） | `steer_subagent` 工具 / 服务 `steer()` | 仅 UI（查看器 Enter / 菜单） | **高（Lite 无程序通道）** |
| 恢复/续跑 | RPC `resume`（复活管线） | `resume` 参数 / 服务 `resume()` | 仅 UI continue | **高（Lite 无程序通道）** |
| worktree | `isolation: worktree` | 伴生包 | `worktree_path` | 低（可选增强，各自映射） |

## 3. 完成/终态事件

| 通道 | NB | GG | Lite |
|---|---|---|---|
| 事件前缀 | `subagent:`（**单数**） | `subagents:`（**复数**） | — |
| 成功 | `subagent:async-complete`（伴随 runId 体系） | `subagents:completed` payload `{id,type,description,result?,error?,status,toolUses,durationMs,tokens{input,output,total}}` | — |
| 失败 | `subagent:async-complete` + process-terminal 工件判别 | `subagents:failed`（同 payload） | — |
| 开始 | `subagent:async-started` | `subagents:started` / `created` | — |
| steer/压缩/其他 | `subagent:steering-notice`、`control-event` | `subagents:steered/compacted/resuming/resumed/update`、子会话 `subagents:child:*` | — |
| 持久化 | 文件工件（lifecycle/status/result/event JSON） | `pi.appendEntry("subagents:record", …)` 会话条目 | 无外露；只在自己 widget/查看器 |
| 同步轮询兜底 | RPC `status` | 服务 `getRecord` | ❌ |

**判定：事件层完全对不上，但 GG 与 NB 都「有事件可听」**——SpecRune 现有「订阅完成事件 + 轮询兜底」的双保险结构在 GG 与 NB 上都能保留，只是通道名、payload 形状、查询方法要各写一套适配器。**Lite 两样都没有**：唯一可靠信号是「SpecRune 自己发起的工具调用返回值」（若 SpecRune 走模型直接调 `Agent` 工具的路径），或等 Lite 未来的公开接缝（无迹象）。

## 4. 状态枚举映射

SpecRune 现有映射：`completed→成功；error/aborted/stopped→失败`（TERMINAL_STATES）。

| 语义 | GG status | Lite status | NB 对应物 |
|---|---|---|---|
| 排队 | `queued` | `queued` | async run 排队（工件/DTO） |
| 运行中 | `running` | `running` | async run active |
| 成功 | `completed` | `completed` | run ok / acceptance 通过 |
| 被打断（体面） | `stopped` | `stopped` | stop 生命周期 |
| 中止（信号） | `aborted` | `aborted` | abort |
| 出错 | `error` | `error` | run error |
| turn 上限 | —（grace 收尾后并入 completed/aborted） | `turn_limited`（**独立终态**） | timeout / turn 上限（terminal，`timedOut:true`） |

**判定：可对齐但有两个坑**——(1) Lite 的 `turn_limited` 是终态，SpecRune 的「非 completed 即失败」策略能容住它，但语义上「到轮次上限但已有部分产出」更像软失败，值得单独呈现；(2) NB 的成败不是状态枚举而是 run 工件里的 outcome/acceptance 体系，映射要读文件/DTO。

## 5. 能力矩阵（SpecRune 视角）

| 能力 | NB | GG | Lite | SpecRune 现依赖（GG） |
|---|---|---|---|---|
| 并行子代理 | ✅ | ✅（并发 4+队列） | ✅ | 未直接用（spawn 串行） |
| 后台 | ✅（默认） | ✅ | ✅ | ❌（用 `foreground:true`） |
| 进度渲染 | ✅ FleetView | ✅ widget + started 事件 | ✅ widget | ✅ `subagents:started` → onUpdate |
| steer / resume | ✅ | ✅ | 仅 UI | ❌（超时直接 abort） |
| 模型指定 | ✅ | ✅ | ✅ | ❌（用 agent 文件默认） |
| 时间超时 | ✅ run+tool 级 | ❌（自管 timer+abort——SpecRune 现在自己做） | ❌（watchdog） | SpecRune 自管 |
| 结构化输出 | ✅ structuredOutput/typed gate | ❌ | ❌ | ❌ |
| 工作流/链式 | ✅ workflowScript | ❌ | ❌ | ❌ |

## 6. SpecRune 若要同时兼容：对齐点与死点清单

**可对齐（一个适配层能吃三家）：**

1. **Agent 定义放置**：统一写 `.pi/agents/*.md` + `~/.pi/agent/agents/`，frontmatter 只用交集字段（扁平 name/description/tools/model/thinking/max_turns + 正文）。三家原生发现，零注册代码。
2. **「spawn→等终态→取结果」的骨架**：三家都有「发起」与「终态信号」，适配器接口可以定成 SpecRune 自己的 `SubagentPort`（spawn/wait/abort/onProgress），下面按包各挂一个实现。
3. **状态归一**：所有包的终态都能映射进 SpecRune 现有 `{completed, failed, aborted, timeout}` 四值；`turn_limited` 建议映射成 failed 并附说明。
4. **超时与取消**：维持 SpecRune 自管 timer + abort 的做法——GG/Lite 无时间超时，NB 有但接口不同，自管是唯一公共项。

**根本对不上（必须按包分叉或放弃）：**

1. **接缝本体**：GG=Symbol 服务、NB=版本化事件 RPC、Lite=无。三者连「拿同一个东西」的方式都不同，不存在一个公共查询调用。Lite 是死点：任何「程序化 spawn/查询/steer/resume」需求在 Lite 上无解，只能降级为「让模型调它的 `Agent` 工具、SpecRune 从工具结果拿终态」。
2. **事件名与 payload**：单复数前缀都不同、payload 字段不同、Lite 无事件。适配器必须各写订阅与 payload 归一。
3. **工具名/参数**：`subagent(task)` vs `subagent(prompt)` vs `Agent(prompt)`——若 SpecRune 需要「指示模型用哪个工具」，工具面探测（`subagents_enable` 存在=NB；`@gotgenes` 服务符号存在=GG；`Agent` 工具注册且无 GG 符号=Lite）是唯一可靠判别。⚠️ NB 与 GG 工具同名 `subagent`，**不能只看工具名**，要看接缝符号或 NB 的 `subagents:rpc:v1:ready` 事件。
4. **互斥安装假设**：三包都注册同类工具/部件，同时安装会工具名冲突或双 widget（NB 靠 `--exclude-tools subagents_enable` 的说明侧面印证了抢占式共存的问题）。SpecRune 适配层应按「探测到哪个用哪个」设计，不要假设可同时驱动多家。
5. **child 会话扩展装载语义**：GG 的子会话走 `bindExtensions`（会重载同进程扩展，GG 专门处理了「子会话重入」）；Lite 子代理内 `isInsideSubagentSpawn()` 直接惰性退出；NB 后台子进程装不装父的 ambient 扩展由 `extensions` 字段决定。SpecRune 的递归闸门（子会话摘除自身派发工具）在三家下的触发时机不同，需逐包实测。

**建议的探测顺序（从强信号到弱信号）：**

1. `globalThis[Symbol.for("@gotgenes/pi-subagents:service")]` 可取 → GG 适配器（现有路径）。
2. `pi.events` 上 `subagents:rpc:v1:ready` 出现（或 emit ping 得 version:1 回信）→ NB 适配器。
3. 注册工具列表含 `Agent` 且上述皆否 → Lite 降级适配器（模型工具直调）。
4. 全无 → SpecRune 内建兜底（官方示例模式：spawn pi 子进程 + `.pi/agents/*.md`）或明确报「未装 subagent 扩展」。

## 7. 风险与未决问题

- **证据时效**：NB/GG 都在取证当日仍在发版（GG 21.8.1 当天发布），接缝可能随时演进；GG 的 `SubagentRecord` 注释明说「new field is a minor release」，字段只增不改——对 SpecRune 是良性；NB 的 RPC 标榜 v1 + 能力广告，也是防破坏设计。Lite 无接缝所以无破坏面。
- **未实测项**（本调研为静态取证）：NB RPC spawn 仅异步的 round-trip 延迟；三包同装的冲突实况；Lite 在不受信项目下 `.pi/agents` 不扫描对 SpecRune agent 分发的影响。
- **推测**：`@henryqw/pi-subagent`（周下载 17.9k，第二梯队头部）未深挖；若 SpecRune 追求覆盖面，它是下一个适配候选，预计需要独立调研。
