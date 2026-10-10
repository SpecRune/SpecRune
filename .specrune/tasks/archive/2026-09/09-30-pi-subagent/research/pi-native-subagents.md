# pi 宿主原生机制与生态走向

取证日期：2026-09-30。宿主：`@earendil-works/pi-coding-agent` 0.99.1（npm latest；本地文档与 GitHub main 分支 docs/ 完全一致，仓库 https://github.com/earendil-works/pi ，monorepo 路径 packages/coding-agent）。

## 结论

1. **pi 核心没有内建 subagent 工具，也没有内建的自定义 agent 机制。** 本地全套 40 个文档中 `subagent`/`sub-agent` 命中为 **0**（`rg -i "subagent" docs/*.md`，2026-09-30 验证）。
2. 官方的态度是：**给原语 + 给示例，把 subagent 留给扩展生态。** 原语 = SDK（ExtensionAPI：registerTool/events/appendEntry、`getAgentDir`、`parseFrontmatter`、`createAgentSession`、包系统）；示例 = `examples/extensions/subagent/`。
3. 官方示例确立的事实约定被生态广泛继承：**agent 目录（`.pi/agents/` 项目级、`~/.pi/agent/agents/` 用户级）+ Markdown/YAML frontmatter（name/description/tools/model）+ 正文即 system prompt**。这是全生态唯一接近统一的接缝。
4. 没有发现宿主收编 subagent 或颁布统一接缝标准的计划性文档/issue（有证据的缺席；截至取证日）。

## 原语清单（宿主确实提供了什么）

**有证据的事实**（docs：packages.md、extensions.md、sdk 相关文档；示例源码）：

| 原语 | 说明 | subagent 扩展怎么用 |
|---|---|---|
| pi packages | settings.json packages 字段；`pi install npm:...`；`pi` 键清单声明 extensions/skills/prompts | 三家都以 npm 包分发，`pi.extensions` 指向入口 TS |
| `pi.registerTool` | 注册模型工具（TypeBox schema、renderCall/renderResult） | 三家的 spawn/stop/status 工具全走这里；lite 靠隐身注册省 token |
| `pi.events` | 进程内事件总线（emit/on） | gotgenes/tintinweb 的生命周期事件、nicobailon 的 v1 RPC 全走这里；**lite 完全不用** |
| `pi.appendEntry` | 向会话持久化自定义类型条目 | gotgenes 落 `subagents:record`；nicobailon 落 lifecycle 工件 |
| `getAgentDir()` / `CONFIG_DIR_NAME` | 用户级配置目录（默认 ~/.pi/agent） | 三家的全局 agent 目录、全局配置都以此为准 |
| `parseFrontmatter` | 真 YAML frontmatter 解析（SDK 导出） | gotgenes 与官方示例直接用；lite 自写朴素解析器（故意的，零依赖） |
| `createAgentSession` | SDK 会话原语 | gotgenes、lite 的进程内隔离子会话都建在它上面 |
| 容器化/隔离（containerization.md） | Docker/Sandboxes/OpenShell/Gondolin 四档隔离 | 与 subagent 正交：隔离的是整个 Pi 进程或工具执行，不是「子代理」概念 |
| `pi.events` 跨进程边界 | 文档明说 in-process only | 跨进程协调各家自谋（文件工件、pi-intercom、NDJSON 协议） |

## 官方示例（宿主认可的参考实现）

**有证据的事实**（https://github.com/earendil-works/pi/tree/main/packages/coding-agent/examples/extensions/subagent ，取证 2026-09-30）：

- 执行模型：**spawn 独立 pi 子进程**（`node:child_process`），每个子代理独立上下文窗口；支持单发 / 并行（MAX_PARALLEL_TASKS=8、MAX_CONCURRENCY=4）/ 链式 `{previous}` 占位；JSON 模式收结构化输出；Ctrl+C 传播终止。
- agent 发现（agents.ts）：`~/.pi/agent/agents`（用户，默认）+ `.pi/agents/`（项目，`agentScope: "both"|"project"` 显式开启，不受信项目先确认）；frontmatter `{name, description, tools, model}`，`tools` 接受逗号串或数组两种写法——这个「两种写法都收」的宽容度也被 gotgenes 继承。
- 自带 4 个示例 agent（scout/planner/reviewer/worker）与 3 个工作流 prompt。
- 与生态差异：示例是子进程模型且**无后台、无事件接缝**；gotgenes/lite 是进程内 `createAgentSession` 模型，nicobailon 前台进程内 + 后台分离 runner。官方示例未跟进这些演进。

宿主仓库 subagent 相关 issue（GitHub search，348 条命中）主要是宿主侧配套：#8250（open，subagent 进度与失败可靠性）、#9436/#9872（closed，官方 example 缺陷）。**未见**「内建 subagent」或「统一接缝 RFC」类 issue。

## 生态走向判断

**有证据的部分**：

- 三大活跃实现（nicobailon 142 版、gotgenes 189 版、lite 39 版）在取证前一周内都发过版，生态极活跃；但三者接缝互不相认（见 compat-matrix.md）。
- 趋同只发生在**文件约定**：三家全都认 `.pi/agents/*.md`；三家全都以 `~/.pi/agent/agents/` 为用户级目录；frontmatter 核心字段 `name/description/tools/model` 三家同义。
- 社区统一尝试都还很边缘：`pi-subagent-model-selection`（共享小模型策略，下载量未入榜）、`@zhushanwen` 的 engine-protocol v1（NDJSON stdio，自家消费）、`pi-subagent-monitor` 的 SQLite 状态库（读侧兼容「任意 generator」）。
- gotgenes 是唯一明文把「让其他扩展构建其上」写进自我定位的（README：a typed API and lifecycle events **other extensions build on**），并为此维护 ADR/决策文档（0005 record 准入、0002 generative seam）。

**推测的部分**：

- 宿主短期不会收编：subagent 的价值分散（编排/隔离/权限/成本）超出宿主想内建的范围；官方示例停留在子进程+JSON 模式的最小形态。
- 「进程内单一服务对象」不会成为标准——nicobailon 用版本化事件 RPC 就是为了避免符号冲突与形状锁定；lite 干脆不做接缝。SpecRune 的适配层应以「**工具面探测 + 文件约定 + 各家接缝逐一适配**」为骨架，而不是等统一标准。

## 对 SpecRune 的直接含义

1. SpecRune 当前依赖的 `Symbol.for("@gotgenes/pi-subagents:service")` 是**一家之言**，不是社区标准；把它当作「适配器之一」而非「底座」是正确方向。
2. agent markdown 是可复用的公共资产：SpecRune 若维护自己的 agent 定义，应写在 `.pi/agents/*.md`，三家的发现器都能读到（字段取交集即安全）。
3. 需要跨进程/跨实现共享状态时，参考 pi-subagent-monitor 的 SQLite 与 nicobailon 的文件工件思路——文件比进程内符号活得久。
