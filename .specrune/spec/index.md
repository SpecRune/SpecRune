# 规格索引（单层规格树）

> `.specrune/spec/` 是**单层**规格树（本仓库形态：未声明 `packages`）：
>
> - **根目录下的 `.md`**（本文件所在处）是产品行为与范围的**权威**（normative），读者是计划与
>   实现阶段；
> - **`<layer>/` 子目录**（如 `core/`、`npm/`、`plugins/`、`guides/`）是**实现约定**：`core/` 讲 `core/`
>   的 Go 怎么写、跑什么；`npm/` 讲打包与发布；`plugins/` 讲宿主插件；`guides/` 是跨层的写作与
>   判断约定。讲实现时以它们为准。
>
> 这两类曾经分处 `requirements/` 与 `backend/` 两棵并列子树，靠目录名区分谁是权威。合并成单层后
> 判据改为**目录深度**：根目录 = 散文（行为契约），子目录 = 实现规范（`isRootProse`）。
> monorepo 在 `spec/` 下多一层包目录（`<pkg>/<layer>/`），根 vs 子目录的分界不变；
> 两种布局的判据与路径写法见 req:core/disk-format#spec-layout-shapes。
> 散文文件的反引号 token 不参与 `path-ref` 校验（多是描述性引用与故意不存在的反例），
> 但 markdown 链接 `[text](rel-path)` 照查：跳过围栏与行内反引号内的链接，目标剥
> `#fragment` 后按链接所在目录解析；散文链接的 path-ref 不进 `specs --fix` 自动修复
> （解析基准与自愈器错位，改写会改错行）。锚点与 index 仍全量校验。
> 来龙去脉在任务执行记录里。
>
> **锚点**：每个契约块标题带 `{#slug}`（文件内唯一，新增契约=新增块，不依赖追加位置）。
> 引用写作 `req:<layer>/<file>#<slug>`（根目录散文省略 `<layer>/`）；带层前缀的写法在
> `spec/<layer>/<file>.md` 找不到时回退根目录找同名文件，故跨层引用不必写绝对路径。
> 旧 `§N` 号只存在于 git 历史里，不再是解析路径。
>
> **历史留在 git，不留在这里**：退役的契约正文删掉，只留一行指针与 slug；「当初为什么这样、
> 后来为什么改」写在任务记录或 `.specrune/sessions/`，不进规格。文件里退役块占比超 10% 时
> `specs --check` 会以 `retired-budget` 警告提醒（req:spec-health#retired-budget）。
>
> **写入前检索既有契约**：写新契约（或改既有块）前，先 `rg -n '<关键token>' .specrune/spec/`
> 搜同一契约的现行描述，再 `specrune session log --grep '<关键token>'` 搜历史裁决；逐条判定
> ——同题同规＝重复（改指针或扩写，不另起一块）、同题异规＝**冲突**（先裁决再写，不留两条
> 现行描述）、同词异题＝放行、同词同域两义与同概念异名＝**漂移**（写成 `{#term-<word>}`
> 块归一；同词两义要给两侧各起名字）。
> 判据与处置见 req:write-time-conflict#write-time-contract。
>
> **取代关系显式化**：新块取代旧块时，新块内写一行 `取代：req:<file>#<slug>`（多个逗号
> 分隔）；旧块改成 `req:` 指针，或在其顶部加一行
> `> 已被 req:<file>#<slug> 取代（<日期>）；正文保留为历史。`。两处 `req:` 都受
> req:consistency#spec-ref-check 的 anchor-ref 校验（指向不存在的锚点即红）。
>
> **墓碑压缩**：退役契约的正文删掉后，多个退役 slug 可以并列挂在同一个标题行
> （`### 已退役：X {#a} {#b}`），不必一个 slug 占一个标题——后者会把删正文省下的行又还回去。

## 文件清单（Guidelines Index）

### 行为契约（本目录）

| 文件 | 覆盖范围 |
|------|----------|
| [scope.md](./scope.md) | 背景与目标、已确认的关键决策、改动取向（外部项目优先）、v0.1 功能范围、里程碑、清单与模板差集的范围声明（req:scope#background-and-goals req:scope#confirmed-decisions req:scope#external-project-first req:scope#v01-feature-scope req:scope#milestones req:scope#manifest-template-diff req:core/manifest-diff#manifest-diff） |
| [architecture.md](./architecture.md) | 系统架构与组件树、数据契约、注入链终态进程形态、落盘键大小写映射（req:architecture#architecture req:architecture#data-contract req:architecture#injection-bridge-percall req:architecture#disk-key-case-mapping） |
| [injection-chain.md](./injection-chain.md) | 核心机制设计、逐轮注入预算分档、主题优先装配（req:injection-chain#injection-core-mechanisms req:injection-chain#injection-budget-tiers req:injection-chain#research-package-priority） |
| [subagent-dispatch.md](./subagent-dispatch.md) | 子代理派发：三步流程、四类硬约束、research 触发线与角色技能加载（req:subagent-dispatch#subagent-dispatch） |
| [injection-runtime.md](./injection-runtime.md) | OpenCode RPC 接线、shell 票据、逐轮会话快照、workflow-state 口径、注入链缺陷修复（req:injection-runtime#opencode-rpc-injection req:injection-runtime#windows-shell-ticket req:injection-runtime#per-round-session-snapshot req:injection-runtime#workflow-state-consistency req:injection-runtime#injection-defect-fixes） |
| [task-lifecycle.md](./task-lifecycle.md) | task create slug、任务取消态与 set-meta、终态语义、收尾提交随 PR 落地（req:task-lifecycle#task-create-slug-required req:task-lifecycle#task-cancel-and-setmeta req:task-lifecycle#terminal-state-done-merge req:task-lifecycle#wrapup-rides-the-pr） |
| [task-decomposition.md](./task-decomposition.md) | 复杂任务拆分判据、`depends_on` 依赖表与 `task next` 取活、父任务 finish 闸门（req:task-decomposition#task-decomposition req:task-decomposition#task-decomposition-keys req:task-decomposition#task-decomposition-gate req:task-decomposition#task-next-contract req:task-decomposition#dep-satisfied req:task-decomposition#task-parent-finish-gate req:task-decomposition#task-depends-on-contract req:task-decomposition#decomposition-compat） |
| [task-workflow.md](./task-workflow.md) | ValidateWorkflow 不变量、task start 捡回 canceled、激活后自动闭环、决策摘要受控提升、design.md 别名与写入侧标题权威（req:task-workflow#validate-workflow-invariant req:task-workflow#task-start-revives-canceled req:task-workflow#autonomous-after-start req:task-workflow#autonomous-after-start-contract req:task-workflow#autonomous-after-start-non-goals req:task-workflow#autonomous-after-start-guard req:task-workflow#decision-summary-promotion req:task-workflow#design-alias-convention req:task-workflow#design-alternatives-write-side req:task-workflow#prd-skeleton-alignment req:phase2-review#phase2-review-contract） |
| [phase2-review.md](./phase2-review.md) | Phase 2 review 闭环：账本 R1-R7（含变异证据）、fresh 复审、green 判定与策略检查点（req:phase2-review#phase2-review-contract req:phase2-review#phase2-review-guard） |
| [sessions-memory.md](./sessions-memory.md) | 归档路径自发现、journal 读侧、worktree 路径、逐会话权威记录、session log 时间线视图（req:sessions-memory#archive-path-self-discovery req:sessions-memory#workspace-session-journal-read req:sessions-memory#task-worktree-path-record req:sessions-memory#session-record-authoritative req:sessions-memory#journal-to-session-conversion req:sessions-memory#read-side-single-generation req:sessions-memory#timeline-view-contract） |
| [upgrade-contract.md](./upgrade-contract.md) | `upgrade` 自更新与项目安装自动跟随升级（req:upgrade-contract#upgrade-behavior-contract req:upgrade-contract#auto-update-contract req:upgrade-contract#upgrade-known-limits） |
| [cli-contract.md](./cli-contract.md) | 环境变量继承、CLI 自发现、IPC 参数完整性、交互样式（req:cli-contract#env-inheritance-contract req:cli-contract#cli-self-discovery-contract req:cli-contract#ipc-payload-autocommit-reporting req:cli-contract#cli-interaction-style req:task-validate-contract#task-validate-contract） |
| [cli-commands.md](./cli-commands.md) | `workflow` 子命令与 sync 契约、控制台详情视图、视觉系统、repo prune、safe-file-delete、选项登记（req:cli-commands#workflow-command-contract req:cli-commands#workflow-sync-contract req:cli-commands#console-detail-view req:cli-commands#console-visual-system req:cli-commands#stale-repo-prune req:upgrade-contract#upgrade-behavior-contract req:upgrade-contract#auto-update-contract req:cli-commands#safe-file-delete req:cli-commands#option-registration-cleanup） |
| [skills-commands.md](./skills-commands.md) | 技能安装模式与 `skills` 子命令：两种 scope 与落点、install / remove / status / migrate 命令契约、复制形态副本的逐文件刷新、禁用与旧副本清理（req:skills-commands#skills-two-modes req:skills-commands#skills-command-contract req:skills-commands#skills-copy-refresh req:skills-commands#skills-migrate-contract req:skills-commands#skills-disabled-legacy-setup） |
| [external-tracker.md](./external-tracker.md) | 任务正文的本地 / 在线两种归属、`task tracker` 与 `task doc` 命令面、issue body 分节与漂移判据（req:external-tracker#tracker-modes req:external-tracker#tracker-command-surface req:external-tracker#tracker-body-sections） |
| [subagents.md](./subagents.md) | 子代理派发归宿主工具、DSH 宿主接入、check 子代理的 review 轮次与账本边界（req:subagents#subagent-host-dispatch req:subagents#dsh-host-integration req:subagents#check-review-round-boundary） |
| [codex-host.md](./codex-host.md) | Codex 宿主接入：范围与资产、安装预检、会话注入、派发一致性与交付恢复（req:codex-host#codex-scope-assets req:codex-host#codex-native-plugin req:codex-host#codex-install-preflight req:codex-host#codex-session-injection req:codex-host#codex-dispatch-consistency req:codex-host#codex-delivery-recovery） |
| [consistency.md](./consistency.md) | 规格引用校验与孤儿检测（req:consistency#spec-ref-check req:consistency#index-orphan req:consistency#ref-coverage-rulings） |
| [workflow-surface-consistency.md](./workflow-surface-consistency.md) | 跨模板路由与失实描述的一致性判据（req:workflow-surface-consistency#contract） |
| [task-validate-contract.md](./task-validate-contract.md) | `task validate` 的退出码契约：house rule、故障形态、测试判据（req:task-validate-contract#task-validate-contract req:task-validate-contract#house-rule-exit-code） |
| [breadcrumb-routing.md](./breadcrumb-routing.md) | 面包屑路由层：块内容驱动 step、唤醒 skill 的块级契约与守护（req:breadcrumb-routing#breadcrumb-routing） |
| [runtime-artifact-example.md](./runtime-artifact-example.md) | 判据⑤：运行期产物目录示例的分类（req:runtime-artifact-example#runtime-artifact-example-rule） |
| [spec-health.md](./spec-health.md) | 规格树健康度：退役块体积预算与体积基线（req:spec-health#retired-budget req:spec-health#spec-tree-baseline） |
| [spec-assertion.md](./spec-assertion.md) | 规格断言 `has-count`：第六类检查的语法、求值、写法错误与作者规矩（req:spec-assertion#spec-assertion req:spec-assertion#spec-assertion-syntax req:spec-assertion#spec-assertion-eval req:spec-assertion#spec-assertion-errors req:spec-assertion#spec-assertion-authoring req:spec-assertion#spec-assertion-reporting req:spec-assertion#spec-assertion-limits req:spec-assertion#spec-assertion-guard） |
| [write-time-conflict.md](./write-time-conflict.md) | 写入时的契约冲突检查与 supersedes 链（req:write-time-conflict#write-time-goal req:write-time-conflict#write-time-contract req:write-time-conflict#write-time-validation req:write-time-conflict#write-time-non-goals req:write-time-conflict#write-time-guard） |
| [engineering.md](./engineering.md) | 上游缺陷修复清单、风险与未决项、Go 工程约束、元数据根改名、import 迁移、装配存在才装、journal 归并撤除（req:engineering#upstream-defect-fixes req:engineering#risk-and-open-items req:engineering#go-engineering-constraints req:engineering#metadata-root-rename req:engineering#import-unified-migration req:engineering#import-assemble-presence-gated req:engineering#legacy-merge-union-removed） |
| [breadcrumb-task-placeholder.md](./breadcrumb-task-placeholder.md) | 面包屑 `{task}` 槽位的填值契约（req:breadcrumb-task-placeholder#breadcrumb-task-placeholder） |
| [mem-search-scoring.md](./mem-search-scoring.md) | `mem search` 评分与作用域契约（req:mem-search-scoring#mem-search-scoring） |
| [naming-review.md](./naming-review.md) | 命名核查记录（req:naming-review#naming-review） |
| [task-set-status-pathway.md](./task-set-status-pathway.md) | 任务状态终结通路 `task set-status`（req:task-set-status-pathway#task-set-status-pathway） |

### 实现约定与写作指南（子目录）

| 目录 | 覆盖范围 |
|------|----------|
| [core/](./core/) | `core/` 的 Go 实现约定：命令面、磁盘格式、IPC、存储、内存、jscompat、UI、工作流模板、清单与模板集合的差集（req:core/manifest-diff#manifest-diff req:core/manifest-diff#manifest-diff-exclusions） |
| [npm/](./npm/) | `npm/` 的打包与发布契约，含自动测试覆盖（req:npm/npm-distribution#package-model req:npm/npm-distribution#launcher-contract req:npm/npm-distribution#stage-contract req:npm/npm-distribution#publish-contract req:npm/npm-distribution#ci-coverage req:npm/npm-distribution#install-awareness） |
| [plugins/](./plugins/) | DSH 面板迁移与历史状态（req:plugins/dsh-panel-state#scope） |
| [guides/](./guides/) | 跨层约定：命令清单、技能与包的写作禁令、构建/日志/测试纪律、插件协议与平台边界 |

## 何时读

| 场景 | 先读 |
|------|------|
| 定「产品做什么 / 契约是什么」，或需要引用行为条款时 | 本目录；按上表定位主题文件 |
| 写或改 `core/` 的 Go 代码 | [core/](./core/)；行为依据回本目录取 |
| 打包、发布、宿主安装器 | [npm/](./npm/)；行为依据回本目录取 |
| 改 `plugins/` 下的插件 | [plugins/](./plugins/)；宿主派发见 [subagents.md](./subagents.md) |
| 写或改规范文件本身（篇幅预算、附录切分） | [guides/quality-guidelines.md](./guides/quality-guidelines.md) 的篇幅预算节；超限处置先查 `spec check` 顶部字节数 |
| 注入链 / 快照 / 面包屑的运行时语义 | [injection-chain.md](./injection-chain.md)、[injection-runtime.md](./injection-runtime.md) |
| 改子代理派发、角色技能加载、research 触发线 | [subagent-dispatch.md](./subagent-dispatch.md)；宿主接入与角色集合在 [subagents.md](./subagents.md) |
| 任务状态机、归档 | [task-lifecycle.md](./task-lifecycle.md)、[task-workflow.md](./task-workflow.md) |
| 会话记录与 `mem` | [sessions-memory.md](./sessions-memory.md) |
| CLI 命令面与退出码契约 | [cli-contract.md](./cli-contract.md)、[cli-commands.md](./cli-commands.md)；技能安装与副本刷新见 [skills-commands.md](./skills-commands.md) |

> 迁移备注：本目录的文件由旧单体需求规格文档按主题机械拆分而来，内容未逐字重写；
> 顶部修订记录与「已废弃的 §N」附录已删（理由在 git 历史与会话记录）。
> 分节编号（§N）不再作为锚点身份。
>
> 2026-10-24：`requirements/` 与 `backend/` 两棵并列子树合并为单层——散文文件升到 `spec/` 根目录，
> 实现约定留在子目录，写作指南留在 `guides/` 子目录。原 `backend/index.md` 已删，本文件是各层的
> 总索引（`guides/` 自己另有一份，管该层目录与去向）。
>
> 2026-11-26：子目录从单一 `backend/` 拆开，按**代码刀口**取名：`core/` 管 `core/` 的 Go、
> `npm/` 管打包发布、`plugins/` 管宿主插件。原先装进 `backend/` 但跨刀口的几份没地方可放：
> 构建/日志/测试纪律对全仓成立，插件协议与平台边界是 `core/` 与 `plugins/` 的共同约束——
> 它们进 `guides/`，跟着该层已有的定义「同一条约束只写一处，这里只放两边都装不下的」。
> 旧层名 `backend/` 不再存在，其 `req:backend/<file>` 引用已全量重写；引用根级散文的写法
> 引用根级散文的老写法（`req:backend/injection-chain#…`）也收成了 `req:injection-chain#…`。
