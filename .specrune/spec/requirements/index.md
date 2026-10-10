# Requirements 行为规格（产品做什么 · 契约是什么）

> 覆盖 `.specrune/spec/requirements/`：产品行为与范围的**权威**（normative），
> 读者是计划与实现阶段。`.specrune/spec/backend/` 讲 `core/` 的 Go 怎么写，
> 讲实现时以它为准；讲行为与契约时以本层为准（`backend/**` 里的行为复述正在清成
> 一行 `req:` 指针）。为什么这么定的来龙去脉在 `backend/decisions/` 与任务执行记录里。
>
> **锚点**：每个契约块标题带 `{#slug}`（文件内唯一，新增契约=新增块，不依赖追加位置）。
> 引用写作 `req:<file>#<slug>`；跨层写 `req:backend/<file>#<slug>`。
> 旧 `§N` 引用经同目录 `anchors.json` 双认解析——那是子①→子② 之间的**临时别名表**，
> 切锚完成后（子②）连同 `§N` 支持一并移除，旧号的历史入口在 git 历史里。

## 文件清单（Guidelines Index）

| 文件 | 覆盖范围 |
|------|----------|
| [scope.md](./scope.md) | 背景与目标、已确认的关键决策、v0.1 功能范围、里程碑、清单与模板差集（§1 §2 §6 §9 §46） |
| [architecture.md](./architecture.md) | 系统架构与组件树、数据契约、注入链终态进程形态、落盘键大小写映射（§3 §5 §26 §28） |
| [injection-chain.md](./injection-chain.md) | 核心机制设计、逐轮注入预算分档、面包屑 `{task}` 槽位、主题优先装配（§4 §25 §42 §57） |
| [injection-runtime.md](./injection-runtime.md) | 去模板指令、OpenCode RPC 接线、shell 票据、逐轮会话快照、workflow-state 口径、注入链缺陷修复（§19 §23 §24 §27 §32 §34） |
| [task-lifecycle.md](./task-lifecycle.md) | 任务状态终结通路、task create slug、任务取消态与 set-meta、终态语义（§15 §31 §35 §36） |
| [task-workflow.md](./task-workflow.md) | ValidateWorkflow 不变量、task start 捡回 canceled、design.md 别名、决策回写 `decisions/`（§40 §41 §43 §44） |
| [sessions-memory.md](./sessions-memory.md) | 归档路径自发现、journal 读侧、worktree 路径、mem search、逐会话权威记录（§17 §33 §49 §50 §51 §54 §55） |
| [cli-contract.md](./cli-contract.md) | 环境变量继承、CLI 自发现、IPC 参数完整性、交互样式、task validate 退出码（§13 §14 §16 §20 §45） |
| [cli-commands.md](./cli-commands.md) | 控制台详情视图、视觉系统、repo prune、upgrade、safe-file-delete、选项登记（§18 §21 §22 §29 §37 §47） |
| [subagents.md](./subagents.md) | 子代理运输层多扩展兼容、Codex 宿主接入（§30 §48） |
| [consistency.md](./consistency.md) | 规格引用校验、面包屑路由层、流程表面一致性（§12 §38 §39） |
| [engineering.md](./engineering.md) | 上游缺陷修复清单、风险与未决项、Go 工程约束、命名核查、元数据根改名、import 迁移、journal 归并撤除（§7 §8 §10 §11 §52 §53 §56） |

## 何时读

| 场景 | 先读 |
|------|------|
| 定「产品做什么 / 契约是什么」，或需要引用行为条款时 | 本层；按上表定位主题文件 |
| 写或改 `core/` 的 Go 代码 | `backend/index.md`（实现约定）；行为依据回本层取 |
| 注入链 / 快照 / 面包屑的运行时语义 | [injection-chain.md](./injection-chain.md)、[injection-runtime.md](./injection-runtime.md) |
| 任务状态机、归档、决策回写 | [task-lifecycle.md](./task-lifecycle.md)、[task-workflow.md](./task-workflow.md) |
| 会话记录与 `mem` | [sessions-memory.md](./sessions-memory.md) |
| CLI 命令面与退出码契约 | [cli-contract.md](./cli-contract.md)、[cli-commands.md](./cli-commands.md) |

> 迁移备注（子①）：本层由旧单体需求规格文档按主题机械拆分而来，内容未逐字重写；
> 顶部修订记录与「已废弃的 §N」附录已删（理由在 git 历史、`backend/decisions/` 与会话记录）。
> 分节编号（§N）不再作为锚点身份，只经 `anchors.json` 过渡。
