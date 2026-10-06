# SpecRune × 上游 Trellis 功能对比清单

> 对比对象：[mindfold-ai/Trellis](https://github.com/mindfold-ai/Trellis)（对标基线 v0.6.17 / v0.7.0-beta，AGPL-3.0）
> SpecRune 基线：v0.1.2（`docs/需求规格.md`，2026-09-28 代码校准，含 §26 per-call 终态与 §27 逐轮会话快照）
> 整理日期：2026-09-28（初版 2026-09-27）

## 0. 口径与判定符号

| 项 | 说明 |
|---|---|
| 上游侧依据 | 官方文档站 `docs.trytrellis.app`（2026-09-27 读取：`index` / `start/everyday-use` / `advanced/{multi-platform,architecture,configuration,channel,custom-agents,custom-spec-template-marketplace,roadmap,appendix-b}` / `beta/advanced/{dynamic-spec-loading,dynamic-workflow-switching,custom-workflow}` / `skills-market/mem-recall`）、官方 `README.md`，以及本仓 `docs/需求规格.md` §1.1 的 2026-09-23 实测数据。**未克隆上游源码**（clean-room，见需求规格 §1.2），故上游侧结论限于「公开文档所声明的行为」，不保证与实现逐字一致。 |
| SpecRune 侧依据 | `docs/需求规格.md`（v0.1.2，§N 只追加；注入链终态以 §26 的 per-call 改写为准，§25 描述「常驻 + 缓存」的段落已被 §26.3 整体作废）+ `core/internal/cli` 命令面实测枚举 + `.trellis/config.yaml` 实铺内容。 |
| ✅ | 双方都有，且能力大致等价 |
| 🟡 | 部分覆盖 / 形态不同 / 覆盖面明显更窄 |
| ❌ | 上游有、SpecRune 无 |
| ⬆ | SpecRune 有、上游无（差异化） |
| 🚫 | SpecRune 明确不做（非目标） |

> 「⬆」不等于更优。凡标 ⬆ 的行都在 §4 给了代价或前置条件。

---

## 1. 速览结论

| 维度 | 结论 |
|---|---|
| **工程基座** | SpecRune 全面占优：单静态二进制（无 Node/Python 运行时）、注入链为 stdio 帧管道（每调用现开一个 `hook-serve` 子进程、用完即毁，父子同生共死，三平台统一）。代价是二进制 5–12MB、平台覆盖从 22 降到 2。 |
| **注入正确性** | SpecRune 占优：前缀逐字节稳定、稳定段/易变段二分、零条目门控、取消会话身份推断。上游在这几处有已登记的 issue（#595 / #573 / #608 / #511 / #415）。 |
| **可观测性** | SpecRune 独有：只读控制台 API（HTTP + SSE，只服务当前 cwd 仓库；可视化前端由社区 fork github.com/52mzd/SpecRune 独立实现，不随本仓库分发）+ 注入快照回放/diff 数据面（子代理快照 + 逐轮会话快照）。跨仓库中控已随守护进程 / 注册表删除（§2.7）。上游注入过程是纯黑盒。 |
| **CLI 工程面** | SpecRune 独有：帮助自发现契约、根帮助意图路由、输出样式体系与环境变量契约、`specs --check` 引用 CI 闸门。上游无对应机制。 |
| **覆盖面** | SpecRune 明显落后：22 平台配置化 → 2；动态规范加载、workflow 变体库 + 优先级链、自定义子代理/技能/命令/钩子、模板 marketplace 均无。 |
| **多 agent 协作** | 上游 channel 运行时（13 个子命令）远强于 SpecRune；SpecRune 已整体移除该能力（v0.1.2，理由为零使用），只剩主会话派发子代理。 |
| **生态** | 上游有 marketplace（spec 模板 registry + 技能目录 + 社区）；SpecRune §6.2 明确不做。 |
| **最需要复核的一条** | 需求规格 §4.1 裁决「上游没有自动匹配机制」时，依据的是 0.6 线。上游 0.7 beta 已引入 **Dynamic Spec Loading**（spec frontmatter `paths` + 触碰文件时注入 + 首次变更阻断握手）。该裁决的论据已过期，见 §6.1。 |

---

## 2. 能力清单

### 2.1 安装与项目骨架

| 能力 | 上游 Trellis | SpecRune | 判定 |
|---|---|---|---|
| 分发形态 | npm 全局包 `@mindfoldhq/trellis` | 单一静态二进制，`CGO_ENABLED=0`，47 个 target | 各有优劣 |
| 运行时依赖 | Node ≥18 + Python ≥3.9 | 无（stdlib + 7 个直接依赖） | ⬆ |
| 首次 init 交互 | 开发者身份（默认取 git user）、已初始化三选一菜单 | 同语义；额外有 monorepo 探测确认（go.work / pnpm-workspace / workspaces / .gitmodules），需求规格 §6.1-1 | ✅ |
| 引导任务 | `00-bootstrap-guidelines` | 同名任务 + prd 内置「模板是候选起点不是契约」显式去模板指令与 index.md 同步要求（§19） | ⬆ |
| spec 模板来源 | init 写 `frontend/` `backend/` `guides/` 空占位；更多模板走 marketplace | 按项目类型分派候选模板集，`guides/` 预填 | 🟡 |
| 平台选择面 | 22 个平台 flag（`--cursor --opencode --codex …`） | `--platform` / `--opencode`，交互多选框 | ❌ |
| 幂等重跑 | 支持 | 支持；`.trellis/spec/` 预存在时整块跳过（视为用户领地，`--force` 也不例外） | ⬆ |
| 版本与模板指纹 | `.trellis/.version` + `.trellis/.template-hashes.json` | 同名同义 | ✅ |

### 2.2 规范体系与上下文注入

| 能力 | 上游 Trellis | SpecRune | 判定 |
|---|---|---|---|
| 规范目录约定 | `.trellis/spec/<package>/<layer>/<file>.md`，「层 = 含 index.md 的目录」 | 同一约定，包与层从路径推导 | ✅ |
| 选取机制 | 人工清单 `implement.jsonl` / `check.jsonl` + `get_context.py --mode packages` 发现 | 同一机制，**明确不做** scope 自动匹配（§4.1 裁决） | ✅ |
| 零条目门控 | 无（#573：大量任务在无规范上下文下运行） | `task start` 报错拒绝，`--allow-empty-context` 显式 bypass | ⬆ |
| 注入载体 | 宿主 hook / extension 调 Python 脚本，1500ms 缓存打补丁 | Go 侧编译（进程内，跨进程自调用已塌陷）；Pi 侧稳定内容进 `systemPromptOptions.sections`，易变内容走 append-only 消息 | ⬆ |
| 前缀缓存稳定 | 无保证（#595） | 稳定段/易变段二分 + 哨兵标记，字节稳定为硬约束（§4.3-1） | ⬆ |
| 逐轮取上下文成本 | 每轮 spawn Python 子进程 | 两个宿主共用 stdio 帧管道；每次调用现开一个 `specrune hook-serve` 子进程、用完即毁（不做逐轮复用，§26.1 / §26.3）；预算按方法分档 800ms / 200ms（§26.2） | ⬆ |
| 动态规范加载 | 0.7 beta 有：spec frontmatter `paths` 匹配，触碰文件时投递；`spec_injection` 预算 + 刷新窗口 + 首次变更阻断握手 | 无 | ❌ |
| 注入预算 | `max_spec_chars` / `max_total_chars` / `refresh_window_seconds` | `context_injection.max_file_bytes` / `max_artifact_bytes` / `max_total_bytes` | ✅ |
| 逐轮 workflow-state 面包屑 | `UserPromptSubmit` hook 注入 `[workflow-state:*]` | `workflow.state` 经 `specrune hook-serve` 桥（每次调用现开一个进程）+ `prompt_injection.skip_keyword` 逃生阀 | ✅ |
| 注入可观测性 | 无 | 注入快照：全文 + 逐条「为何被选中」+ 逐条「因预算被裁」，保留 50 份，支持 diff（§4.4）；另有逐轮「会话快照」——稳定段字节变化时落盘（§27） | ⬆ |

### 2.3 任务与工作流

| 能力 | 上游 Trellis | SpecRune | 判定 |
|---|---|---|---|
| `task.json` schema | 20 字段（`worktree_path` / `commit` / `pr_url` 为占位） | 同构可读，写入走自有扩展命名空间 | ✅ |
| 状态词表 | `planning` / `in_progress` / `completed`（读侧兼容 `review` 等自定义） | 同 + `done`；读侧兼容任意字符串（§4.2、§15.2） | ✅ |
| 状态写入者 | create / start / archive 三个 | 四个：`set-status` 补上 `done` 的写入者，并追加 `notes`、清全部会话指针 | ⬆ |
| task 子命令数 | 14（`task.py`） | 20（`specrune task`），超集：多 `rename` / `show` / `set-status` / `set-meta` | ⬆ |
| 父子任务 | `create --parent` / `add-subtask` / `remove-subtask` | 同 | ✅ |
| 会话绑定 | `.trellis/.runtime/sessions/<key>.json`，但有 single-session fallback（#608 / #511 / #415 病灶） | 每会话一份文件；worktree 天然隔离；**取消全部推断路径**，无身份即无活跃任务（§4.2） | ⬆ |
| 会话身份传递 | 改写用户 bash 命令前缀 | 仍用命令前缀注入 `TRELLIS_CONTEXT_ID`（与上游同构，§13.4），但同时维护扩展侧内存键与核心侧会话表 | 🟡 |
| 生命周期 hooks | `after_create/start/finish/archive`，注入 `TASK_JSON_PATH`，fail-open | 同四事件、同环境变量、同 fail-open 语义 | ✅ |
| 归档自动提交 | `session_auto_commit` 控制 | 同；且「未提交」必须如实报告，禁止谎报 `✓ 已自动提交`（§16.2） | ⬆ |
| `workflow.md` 解析 | `## Phase Index` / `#### X.Y` / `[workflow-state:*]` / 平台标记对 | 同一份格式，同一解析器语义 | ✅ |
| workflow 变体库 | 0.7：`.trellis/workflows/<id>.md` + 四级优先级链（`task.json` > `.developer` > `config.default_workflow` > 全局） | 无变体库；只有全局模板切换（`specrune workflow` 列 native / tdd） | ❌ |
| 逐任务固定 workflow | `task.py create --workflow` / `task.py workflow [--clear]` | 无 | ❌ |
| 改前校验 | `trellis workflow --save` 缺标记时告警 + `get_context.py --mode phase` 手工校验 | 无对应校验面 | ❌ |
| 会话边界命令 | `start` / `finish-work` / `continue` 三个（按平台落 slash command、prompt、workflow file、skill 四种形态） | 同三个：`.pi/prompts/specrune-{start,finish-work,continue}.md` + `.opencode/commands/specrune/*.md` | ✅ |
| 自动触发技能 | brainstorm / before-dev / check / update-spec / break-loop | 同五个 `specrune-*`，另加 session-insight / spec-bootstrap / meta | ✅ |

### 2.4 记忆与跨会话检索

| 能力 | 上游 Trellis | SpecRune | 判定 |
|---|---|---|---|
| workspace journal | `.trellis/workspace/<dev>/journal-N.md` + `add_session.py` + 自动提交 + `max_journal_lines` 轮转 | 同（`session.record`，进程内直调） | ✅ |
| `mem` 子命令 | `list` / `search` / `context` / `extract` / `projects` | 同五个，参数形态基本一致 | ✅ |
| `mem` 平台来源 | Claude Code / Codex / Devin CLI / Grok / OpenCode / Pi / ZCode（7） | **完全重合的同 7 家**（claude / codex / grok / opencode / pi / zcode / devin），JSONL + 纯 Go SQLite | ✅ |
| `mem` 的平台盲区 | 未在文档中逐平台标注 | OpenCode 会话表无 `task.py` 边界事件，`--phase` 对其告警并返回全量；其余 6 家支持切片 | ⬆ 更诚实 |
| `mem --include-children` | 无 | 有：合并 OpenCode 子智能体会话 | ⬆ |
| `mem` 评分与清洗 | `(3×user + assistant)/turns`；剥离 prompt 注入与工具调用，compaction 打标记 | 同；另有 `jscompat` 与 JS 逐位对拍（大小写折叠、UTF-16 长度、时间戳语义） | ⬆ |
| `extract --phase` | 按 `task.py create/start` 边界切分规划窗口 | 同——且能切**上游 Trellis 写下的**会话（`mem/phase.go` 解析 `task.py` 调用） | ⬆ |
| session-insight 技能 | `trellis-session-insight` | `specrune-session-insight` | ✅ |
| 团队级跨人记忆 | 0.7 roadmap，未交付 | 无 | ❌（上游也没有） |
| 中文优先 | 0.7 roadmap 提「Chinese localization」，未交付 | 文档、模板、CLI 文案原生中文（§7 #193） | ⬆ |

### 2.5 子代理与多 agent

| 能力 | 上游 Trellis | SpecRune | 判定 |
|---|---|---|---|
| 三个子代理 | `trellis-research` / `implement` / `check`（18 平台真子代理，Kilo/Antigravity/Devin inline） | 同三角色，Pi 进程内派发（pi-subagents `SubagentsService`） | ✅ |
| 派发上下文供给 | hook 注入或 pull-based prelude（JSONL → prd → design → implement） | `context compile` 一次编译（异步 CLI）+ 进程内 spawn，编译—派发两步模型（§4.5） | ✅ |
| 失败呈现 | 退出码会说谎（#625 / #626） | 终态 `completed/failed/aborted/timeout`，非 `completed` 一律 `isError: true` | ⬆ |
| 角色工具集 | 平台 agent frontmatter `tools` | `.pi/agents/specrune-*.md` frontmatter 声明，pi-subagents 原生加载，本仓不重复维护 | ✅ |
| 递归闸门 | 弱（环境变量） | `parentSession` 会话头字段，判定宁漏关不误关 | ⬆ |
| 自主权放弃项 | — | 明确放弃「主会话崩溃后子代理继续存活」；无进程树取消问题 | 🟡 权衡 |
| 自定义子代理 | 文档化完整（12 种平台文件格式表、修改内置、context 注入扩展法） | v0.1.2 随 channel 一并移除 agent 定义基建，用户侧无自定义面 | ❌ |
| `codex.dispatch_mode` | `inline` / `sub-agent` | `auto` / `inline`（`config.go` 已读） | ✅ |
| channel 多 agent 运行时 | 13 个子命令：create / run / spawn / send / wait / messages / interrupt / kill / forum / thread / context / title / rm / prune；状态在 `~/.trellis/channels/`，支持 forum 线程、并行 reviewer、worker 空闲 TTL | 整体移除（§6.1-10 墓碑）；仅保留恒空集的 `subagent list` 与 SSE 通道以稳住 API 契约 | 🚫 有意 |

### 2.6 平台适配

| 能力 | 上游 Trellis | SpecRune | 判定 |
|---|---|---|---|
| 平台数量 | 22 个配置化平台 + 任意读 `.agents/skills/` 的 agent | 2 个深度集成宿主（Pi、OpenCode v2）+ CLI 核心平台无关 | ❌ 覆盖面差 10 倍 |
| 资产形态 | 每平台 hooks / agents / commands / skills / prompts（25 个适配器、226 个模板文件） | `.pi/{extensions,agents,prompts,settings.json}`、`.opencode/{plugins,agents,commands}`、共享根 `.agents/skills` | 🟡 |
| 能力矩阵公开 | 有（逐平台勾选表） | `specrune platforms` 查询命令 | 🟡 |
| 宿主原生物境变量 | 分散在各 configurator | 统一 `platformProjectEnv` 表（14 个 `*_PROJECT_DIR`，表序敏感：`CLAUDE_PROJECT_DIR` 最后查）+ 契约测试 | ⬆ |
| 会话身份三通道 | 主要靠 shell 前缀 | 显式传入 → 环境变量 → 30 秒 shell 票据（须新鲜 + 属本仓库 + 匹配子命令且唯一命中） | ⬆ |
| Windows 支持 | Python 脚本 + `CLAUDE_BASH_MAINTAIN_PROJECT_WORKING_DIR=1` 修 cwd | 交叉编译静态二进制，无 Python / Node 依赖；注入链为 stdio 管道，**无最低系统版本约束**（stdio 管道在旧系统上同样可用，不再需要 AF_UNIX 探针与 108 字节路径断言） | ⬆ |
| 工作区隔离 | `.trellis/.runtime/` + worktree 各自目录 | 同 | ✅ |

### 2.7 可观测性与运行时

| 能力 | 上游 Trellis | SpecRune | 判定 |
|---|---|---|---|
| 只读控制台 API | 无 | HTTP + SSE：任务/规范/快照/会话详情与快照 diff 数据面（§18）；可视化（六板块、双主题、列表截断可见化等）由社区 fork 前端实现，§21 视觉契约已随前端迁出废弃 | ⬆ |
| 注入快照 | 无 | 有：子代理快照（§4.4）+ 逐轮会话快照（§27，`Kind=session`），控制台可回放任意两份并 diff | ⬆ |
| ~~常驻守护进程~~ **已随守护进程一并删除** | 无（每次 hook 起进程） | 注入链是宿主每次调用现开的 `specrune hook-serve` **子进程** + stdio 帧管道，用完即毁、父子同生共死、不开任何端口（§26.1）。与上游同为「每次调用起进程」，差异在共用的 LSP 式帧协议桥与统一的预算 / 降级契约 | 🟡 形态相似，桥不同 |
| ~~守护进程安全~~ **不适用** | 不适用 | **无套接字即无鉴权面**：桥只与自己的父进程通信，不接受外部连接；令牌 / 对端 UID 校验 / 路径白名单四类防线随对象消失 | 🚫 不适用 |
| ~~版本一致性~~ **不适用** | 不适用 | 父子必然同版本，**无跨进程版本协商故无错配**；`upgrade` 命令仍不设（§3.4、§6.2） | 🚫 不适用 |
| ~~跨仓库中控~~ **已随注册表一并删除** | 无守护进程，天然做不到 | 看板只服务当前 cwd 的仓库（D1，§6.1-7） | 🚫 有意 |
| 注入降级 | 缓存 1500ms | 扩展侧微缓存（16 条，失败降级路径）+ 按方法分档硬超时（`session.context` 800ms / 其余 200ms）+ 熔断 3 次 / 冷却 30s（§26.2 / §26.5） | ⬆ |

### 2.8 生命周期与版本管理

| 能力 | 上游 Trellis | SpecRune | 判定 |
|---|---|---|---|
| `update` | 模板 hash 三向合并、`-f` / `-s` / `--dry-run` / `--migrate` | 同能力；改为逐文件询问（覆盖 / 跳过 / `.new` 副本 / 剩余全部生效），`--migrate` 逐条询问 + 先备份 | ⬆ |
| 破坏性迁移 | 输出 `MIGRATION REQUIRED` 阻断并提示 | `--migrate` 显式执行，重命名/删除类逐条确认 | ✅ |
| config 新增节 | `configSectionsAdded` 追加式幂等合并 | 未见对应机制 | ❌ |
| `uninstall` | 有 | 有（`--yes` 脏卸载） | ✅ |
| `ablate` / `restore` | 有（项目外恢复事务；托管路径被改则 restore 拒写） | 有 | ✅ |
| 网络自更新 `upgrade` | 有（latest / beta / rc 通道、`--tag`、`--dry-run`） | 明确不做（§3.4 / §6.2） | 🚫 |
| 模板 marketplace | 有（`init --registry gh:owner/repo`，`index.json` 契约、marketplace / direct 双模式、`#ref` 固定） | 明确不做（§6.2） | 🚫 |
| 资源市场（技能 / 模板目录） | 有（`npx skills add`、文档站模板目录） | 无 | 🚫 |

### 2.9 扩展与定制面

| 能力 | 上游 Trellis | SpecRune | 判定 |
|---|---|---|---|
| 自定义 skills | 文档化（`advanced/custom-skills`） | 由 `specrune-meta` 技能的 `references/customization.md` / `platform-files.md` 承载，但无上游那样的逐平台格式对照表 | 🟡 |
| 自定义 slash 命令 | 文档化（按平台文件形态表） | `.pi/prompts`、`.opencode/commands` 由 init 铺好，属工具资产而非用户扩展点 | 🟡 |
| 自定义 hooks | 文档化 | 仅任务生命周期四事件（`config.yaml`） | 🟡 |
| 自定义 workflow | 文档化（parser 敏感标记清单 + 四个校验命令 + 安全编辑边界） | 读同一份 `workflow.md` 并解析；无创建/校验/告警面 | 🟡 |
| 自定义子代理 | 文档化 | 无（见 §2.5） | ❌ |
| 自描述元技能 | `trellis-meta` | `specrune-meta` | ✅ |

### 2.10 CLI 工程面（上游无对应机制）

| 能力 | 上游 Trellis | SpecRune | 判定 |
|---|---|---|---|
| 帮助自发现契约 | 有 `-h`，无一致性契约 | §14：每组 `help/-h/--help` 退出码 0、未知子命令报错附全清单、清单与帮助一致性由测试锁死 | ⬆ |
| 根帮助意图路由 | 无 | 「我想做 X → 用哪条命令」速查段 + 根级别名文档化（`tasks`/`spec`/`snapshots`） | ⬆ |
| 输出样式体系 | 纯文本 | `internal/ui` + lipgloss v2 一色一义 + huh v2 交互组件；非 TTY / `NO_COLOR` 零 ANSI；`--json` 逐字节不变（§20） | ⬆ |
| 环境变量契约 | 无 | §13：每个读取点必须登记，`env_contract_test.go` 三类守护 | ⬆ |
| 规格引用校验 | 无 | `specrune specs --check`：`index-ref` / `path-ref` / `section-ref` 三类真错误决定退出码 1/0/2；另归类 `path-example`（占位模式、机器本地路径、Go 包路径、行号锚点）照样逐条输出但不计退出码（需求规格 §12.5） | ⬆ |
| 退出码分层 | 约定式 | `UsageError` = 2、失败 = 1、`silentExit` 不打印噪声 | ⬆ |
| IPC 参数完整性 | 不适用 | §16：CLI 行为开关必须原样过 IPC；「未提交」不得谎报 | ⬆ |

---

## 3. SpecRune 独有能力汇总（上游完全缺失）

1. **只读控制台 API**——任务/规范/快照/会话读取端点 + SSE（只服务当前 cwd 仓库，跨仓库中控已删；任务看板等可视化由社区 fork 的前端消费本 API 实现）。
2. **注入快照**——命中原因与裁剪原因逐条落盘，使「上一轮注入了什么、为何」可反查（§4.4）；逐轮稳定段字节变化另落会话快照，让不派发子代理的宿主（OpenCode）也能看到注入变化（§27）。
3. **注入链的跨运行时统一**——stdio 帧管道在 Node（Pi）与 Bun（OpenCode）上行为一致，两个宿主共用同一座 `hook-serve` 桥，**不必各写一份传输层**（§26.1）。~~常驻守护进程~~ 已随其整层删除。
4. **前缀缓存字节稳定硬约束**——稳定段/易变段二分 + 哨兵幂等。
5. **零条目门控 + 显式 bypass**——把「静默地没有规范」变成「显式地选择没有规范」。
6. **取消会话身份推断**——从结构上消灭 #608 / #511 / #415 那一类误绑定。
7. **`specs --check` 引用 CI 闸门**——规格引用悬空即红。
8. **CLI 自发现契约 + 意图路由 + 样式体系 + 环境变量契约**——面向 agent 调用者的工程化投入。
9. **零运行时依赖**——不需要 Node、不需要 Python（上游 #503「Python 命令探测结果写死」的根治）。
10. **中文优先**——文档、模板、CLI 文案。

## 4. ⬆ 能力的代价与前置条件（不全是净收益）

| 项 | 代价 / 条件 |
|---|---|
| 单二进制 | 5–12MB（上游 TS + Python 依赖树更大但按需安装）；放弃了「技术挑战」这一项（§2、§10.6） |
| 只保留 2 个深度宿主 | 团队成员用 Cursor / Codex / Copilot 等时，只吃得到 `.agents/skills` 共享层，**拿不到会话注入、逐轮面包屑、子代理上下文** |
| ~~注入经守护进程~~ **已消解（2026-09-27）** | ~~守护进程是单点故障~~ → 注入链是宿主每次调用现开的子进程，**父子同生共死、用完即毁**：不存在「另一个进程挂掉、全局失去注入」。降级面是 spawn 失败，靠微缓存 + 分档预算 + 熔断兜底（§26.5） |
| ~~N 宿主 = N 子进程 = N 份缓存~~ **已消解（2026-09-28）** | ~~多窗口各持一份冷缓存~~ → per-call 后**进程内无任何跨调用状态**，N 个宿主彼此完全独立；每轮多付约 18ms 进程启动（相对 372ms 的 git 成本约 5%），换取 §26.3 整类「长命进程状态变脏」故障消失（§26.4） |
| 子代理进程内化 | 明确放弃「主会话崩溃后子代理继续存活」；`subagent list` 恒空，SSE 的子代理事件流无生产者（退化为 5s tick 兜底；恒空集兼容壳保留以稳住 API 契约，§26.5） |
| 无 `upgrade` 命令 | 版本更替依赖本仓库构建分发；父子进程必然同版本，**无跨进程版本协商故无错配**（§3.4、§6.2） |
| 无 marketplace | 团队跨仓库统一规范起点要自己同步 `.trellis/spec/` |
| 去模板指令（§19） | 依赖执行引导任务的 AI 真的照做；是提示词约束，不是机制约束 |

---

## 5. SpecRune 缺失项清单（按影响排序）

| # | 缺失 | 上游形态 | 影响 | 是否有意 |
|---|---|---|---|---|
| 1 | 平台覆盖 | 22 个配置化平台 | **高**：非 Pi / OpenCode 用户拿不到注入 | 现实取舍（§2「目标场景：自己或小团队」） |
| 2 | 动态规范加载 | 0.7 beta：`paths` frontmatter + 触碰注入 + 阻断握手 | **高**：大仓里规范命中靠人工清单维护 | 需复核（见 §6.1） |
| 3 | workflow 变体库 + 优先级链 | 0.7：`.trellis/workflows/` + 四级优先级 + 逐任务固定 | 中高：多团队 / 多类任务走不同流程时无处安放 | 未实现，SpecRune 只有全局模板切换 |
| 4 | 自定义子代理 / 技能 / 命令 / 钩子 | 四篇文档 + 12 平台格式表 | 中：团队无法按自己的流程扩展 | v0.1.2 随 channel 一并移除基建 |
| 5 | channel 多 agent 运行时 | 13 子命令，chat + forum 双形态 | 中：跨 agent 协作只剩主会话派发 | **有意移除**（零使用记录，§6.1-10） |
| 6 | 模板 marketplace | `--registry` + `index.json` 契约 | 中 | **有意不做**（§6.2） |
| 7 | 网络自更新 `upgrade` | npm 通道升级 | 低 | **有意不做**（§3.4） |
| 8 | `config` 新增节的追加式幂等合并 | `configSectionsAdded` | 低—中：`trellis update` 往老项目 config 补新节要手工 | 未实现 |
| 9 | TDD 模板的 skill 化分发 | roadmap 0.7 | 低：SpecRune 已有 tdd 模板，缺的是「经 meta 技能切换」的通路 | 部分 |
| 10 | 团队级跨人记忆 | roadmap 0.7 | 低 | 上游也未交付 |

---

## 6. 需要复核的判断与风险

### 6.1 §4.1「上游没有自动匹配机制」这一裁决的论据已过期

需求规格 §4.1 备注写于 2026-09-24，论据是「上游规范文件没有 frontmatter，选取完全靠人工清单」。上游 **0.7 beta 已引入 Dynamic Spec Loading**：规范 frontmatter 支持 `paths` 列表，宿主在 agent 读取 / 修改匹配文件时投递规范正文，并配 `spec_injection` 预算与刷新窗口；Codex / OpenCode 上首次命中会阻断一次变更做「读规范→重试」握手。

这不是同一个东西（一个是按任务清单选规范，一个是按文件路径选规范），但它落在同一个问题上：**规范选取要不要从纯人工清单往前走**。建议在下次动 §4.1 前先答三个问题：

1. `paths` frontmatter 与 SpecRune 已解析但仅供展示的 frontmatter（§4.1 列出 `scope`/`globs`/`tags`/`priority`/`always`）是同一块地皮，采纳会不会让「仅展示」变成「真生效」、进而冲击前缀稳定性？
2. 「触碰文件即注入」是逐轮易变内容，与 §4.3-1 的稳定段硬约束直接冲突——落地上要么进 append-only 消息（每轮多一段，token 成本谁付），要么放弃字节稳定（回到 #595）。
3. 不采纳的话，是否至少在 `specs --check` 里把 `globs` 校验挂上（§12.3 明确「不校验 `globs`：无权威文件清单可对」）——0.7 的 `paths` 机制一旦流行，`globs` 悬空会成为新的引用腐化源。

### 6.2 存量与迁移的三个未验证项

1. **宿主侧文件不是读兼容的**：`.trellis/` 数据格式读兼容上游（§7 矩阵），但上游的 hook / agent / command 文件普遍内嵌 `python3 ./.trellis/scripts/task.py …` 调用，而 SpecRune 不提供 `.trellis/scripts/`。`specrune init` 覆盖到上游初始化过的仓库时，这些文件的命运（清理、并存还是变成坏引用）在本仓没有对应决策记录。建议做一次真实迁移演练并把结论写进规格。
2. **`.agents/skills/specrune-channel/` 是孤儿**（2026-09-28 复核仍在）：v0.1.2 已删除 `specrune channel` 整组命令与该技能文档，但本仓 `.agents/skills/` 下仍留着 6 个文件（`SKILL.md` + `references/` 里 command-reference / forum / progress-debugging / workers / workflows）。uninstall 不清理历史版本装过的文件（§文首 v0.1.2 存量交代），这类孤儿会持续积累。
3. **`.trellis/workflow/agents/` 同理**：v0.1.2 移除了 agent 定义基建，需求规格已声明历史 init 过的仓库可能残留该目录且 uninstall 不再清理，可手动删除。

### 6.3 上游 0.7 仍在 beta

需求规格 §8 已列「上游格式演化」为风险。本清单的上游侧结论取自 0.7 beta 文档，其中 Dynamic Spec Loading、Dynamic Workflow Switching、workflow 变体库都标注了平台限制（例如 OMP 扩展仍读全局 `workflow.md`、Snow 仍读全局 workflow）。**0.7 转正时这些限制大概率收敛，届时对比结论要重跑。**

### 6.4 对比之外的自查：规格写了但代码未落地

以下不是「与上游对比」的格子，是枚举 SpecRune 实际命令面时顺带查出的规格↔代码偏差。前 5 条已由本次逐条核验。

| 规格承诺 | 代码状态 | 影响 |
|---|---|---|
| ~~内存缓存上限可配，防长跑无界增长~~ **已消解** | ~~只有磁盘侧 50 份快照上限；内存缓存无上限~~ → 常驻版曾以「桥内会话上下文缓存上限 256 条」收口（§25.2 / §26.3）；per-call 改写后**进程内缓存整体删除**（§26.3 作废），无缓存即无无界增长的对象 | 🚫 已消解 |
| ~~崩溃恢复「连续失败 3 次后停止重试并在 TUI 明确告警」~~ **已消解** | ~~`EnsureDaemon` 无重试计数，无告警载体~~ → 熔断 3 次 / 冷却 30s **本来就实现在两个 TS 侧**（`MAX_SPAWN_FAILURES` / `RETRY_COOLDOWN_MS`），并被规格 §26.5 收为契约 | 🚫 已消解（前提本身是 daemon） |
| ~~`daemon.reload` 重载配置与规范索引~~ **已随守护进程一并删除** | 零调用者（方法常量 + handler switch，无客户端）——10 个死方法之一 | 🚫 已删除 |
| 用注入快照做前缀字节稳定的回归验证（§8） | §27 补上了**逐轮稳定段**的自动化闸门：同段两次不落盘、变段落一份（`session_snapshot_test.go` + `TestHookServeRoundTrip` 家族）；稳定段 hash 即字节稳定的可观测口径。子代理 `context.compile` 的 `CompileResult.Stable` / `PreviousSnapshotID` 仍**无测试断言**，渲染层 `sessionctx_render_test.go` 覆盖的是另一段 | **中**：逐轮路径已闭环，子代理路径仍缺断言 |
| 归档时生成任务摘要并回写规范（§7 #597） | **已闭环（2026-10-05，§44）**：`ArchiveTask` 在所有硬校验之后把 design.md 的决策段与备选段提取出来，回写进 `.trellis/spec/<layer>/decisions/`；`specrune specs` 正常收录，自动提交带上新文件 | ✓ 已闭环 |
| 「上下文编译逻辑只存在于 Go 一处」（§4.3-5 单实现） | **已消解（2026-09-27）**：6 个 RPC 方法 daemon 已分发、CLI 一律本地直调（`workflow.phase` / `task.rename` / `task.validate` / `task.listContext` / `snapshot.get` / `snapshot.diff`）——跨进程自调用塌陷后**只塌成一条路径**，「同一逻辑两套路径」在结构上不再可能 | 🚫 已消解 |
| ~~`record.md` 出现在控制台任务产物枚举里~~ **已随 v0.4.0 控制台删除而消解** | 枚举随 `internal/console` 删除；常量 `FileRecord` 也已零调用方删除（2026-10-05，`10-05-dead-code-cleanup`），`record.md` 在 `core/` 内零出现 | 🚫 已消解 |
| 未登记在规格的已实现选项 | `init --dir`、`snapshot show --full`、`inject --quiet`、`mem --include-children`、`context --mode` 取值清单（~~`console --no-daemon`~~ 读盘已升为唯一路径不再是选项，§6.1-7；~~`daemon status` 的开机自启行~~ 随自启删除；~~`console --addr/--open`~~ 随 v0.4.0 控制台删除） | 低：规格漂移 |
| 解析但从不读取的选项 | `update --json`、`uninstall --json`；~~`console --json`~~（随 v0.4.0 控制台删除）；`task set-branch/base-branch/scope/meta` 的 `--json`（§15.2 已自认是「同族怪癖」） | 低 |
| ~~死常量 `trellis.DirContext` 全仓无引用~~ **已删（2026-10-05，`10-05-dead-code-cleanup`）** | 同批另删 `trellis.FileRecord`；两个常量在全仓（含 `core/` 与 spec）均零引用 | ✓ 已删 |

---

## 7. 数据格式兼容矩阵

| 上游路径 / 字段 | SpecRune | 依据 |
|---|---|---|
| `.trellis/spec/**` | 读；init 预存在时整块跳过 | §5、§6.1-1 |
| `.trellis/tasks/**/task.json` | 读兼容任意 status；写加 `notes` / `set-status` / `meta` 等扩展字段 | §4.2、§15.2 |
| `.trellis/tasks/**/{prd,design,implement,record}.md` | 读 + 注入（固定顺序 prd → design → implement） | §4.1 |
| `.trellis/tasks/**/{implement,check}.jsonl` | 读 + 校验（`task validate` / `list-context`） | §6.1-4 |
| `.trellis/tasks/**/research/*.md` | 读；经 manifest 引用进后续阶段 | §4.5 |
| `.trellis/tasks/archive/<YYYY-MM>/` | 读 + 写（归档与 `list-archive`） | §17.2 |
| `.trellis/workspace/<dev>/journal-N.md` | 读 + 写（`session.record`） | §5、§3.3 |
| `.trellis/config.yaml` | 读自写 YAML 子集；已支持 `session_commit_message` / `max_journal_lines` / `session_auto_commit` / `hooks.*` / `packages` / `default_package` / `spec_scope` / `context_injection.*` / `prompt_injection.skip_keyword` / `codex.dispatch_mode` | `.trellis/config.yaml`、`core/internal/trellis/config.go` |
| `.trellis/workflow.md` | 读 + 写（模板切换） | §6.1-12 |
| `.trellis/.developer` | 读 + 写（init 交互、join 任务） | §6.1-1 |
| `.trellis/.version` / `.template-hashes.json` | 读 + 写 | `.trellis/` 实测 |
| `.trellis/.runtime/sessions/<key>.json` | 读 + 写 | §4.2 |
| `.trellis/scripts/**`（Python） | **不提供**；`mem extract --phase` 反而会解析其中的 `task.py create/start` 边界 | `core/internal/mem/phase.go` |
| `.trellis/.specrune/` | SpecRune 自有命名空间（快照 / 索引 / 状态），默认 gitignore，可整目录删除重建 | §5 |
| ~~用户级 `SpecRune/`（缓存）与配置目录~~ **已随守护进程一并删除** | ~~套接字 / pid / 令牌 / 日志 / `repos.json`~~ → **终态只有仓库内 `.trellis/.specrune/` 一层**（快照 / 索引 / 状态）；per-call 后连 `.trellis/.runtime/` 下的缓存失效哨兵文件也不复存在（§10.4 墓碑、§26.3 作废） |

---

## 8. 上游缺陷修复对照（需求规格 §7）

| 上游 issue | 问题 | SpecRune 对策 | 代码位置 |
|---|---|---|---|
| #549 / #608 | 会话身份跨嵌套继承导致任务误绑定 | 取消身份推断，绑定必须显式 | `trellis/active.go`、`session` 绑定文件 |
| #511 | 创建任务时静默覆盖进行中任务 | 冲突检测并报错 | `task create` |
| #415 | 多 worktree 合并时 Session 冲突 | 绑定文件按 worktree 天然隔离 | `.trellis/.runtime/sessions/` |
| #503 | Python 命令探测结果跨 OS 写死 | 无 Python 依赖，静态单二进制 | `core/go.mod` |
| #595 | 注入导致 prompt-cache 前缀不稳定 | 字节稳定硬约束 + 快照可验证（逐轮稳定段变化另落会话快照） | §4.3-1、§4.4、§27 |
| #573 | 大量任务在无规范上下文下运行 | 零条目门控 + 显式 bypass | §4.1 |
| #537 | 子代理派发被误用为 Skill | 派发接口类型化校验 | §4.5 |
| #625 / #626 | 子进程退出码 0 但实际失败 | 终态由 pi-subagents 状态机判定并如实透传 | §4.5 |
| #627 | 子代理默认不开放搜索工具 | 工具集由 `.pi/agents/*.md` frontmatter 按角色声明 | §6.1-5 |
| #597 | 任务归档后知识丢失 | **已闭环（2026-10-05，§44）**——`ArchiveTask` 自动从 design.md 提取决策段与备选段、回写进 `.trellis/spec/<layer>/decisions/`，`specrune specs` 能发现、归档自动提交带上。**这不再是提示词约束，是机制约束**；`workflow.md` Phase 3 与 `specrune-update-spec` 降为补充渠道（§44.2） | 需求规格 §44 |
| #193 | 中文支持不足 | 全中文优先 | 全仓 |
| #567 | 任务引用路径穿越 | `ResolveTaskRef`（EvalSymlinks + within）收敛，`/api/task` 越界统一 404 | §18.2 |

---

## 9. 一句话总结

**SpecRune 用「窄而深」换掉了上游的「宽而全」**：它在注入正确性、运行时工程与可观测性上把上游的已登记缺陷逐条堵死并做了上游没有的差异化能力（控制台、快照、CLI 契约、引用闸门、跨运行时统一的 stdio 注入桥），代价是平台覆盖从 22 降到 2、生态与定制面基本清空、以及三项需要主动复核的判断（动态规范加载、workflow 变体库、迁移兼容）。channel 的移除是一次「零使用事实压过上游一致性」的裁决；守护进程的移除是第二次——理由是「它唯一不可替代的能力（§25 缓存）只需要一个活得够久的进程，不需要一个跨进程共享的进程」（需求规格 §26）；per-call 改写是第三次——实测证明那笔缓存从未命中，于是「活得够久的进程」这个前提本身也被去掉。三次裁决的共同形状：**上游一致性让位于本仓库的实测事实**。

对比之外还有一笔内部账（§6.4）：**内存缓存上限、崩溃重试上限、6 个 RPC 方法两套实现这三条已随守护进程退役消解**（前两条本就实现在两个 TS 侧，第三条因跨进程自调用塌陷而不可能再发生）；随后 per-call 改写把进程内缓存整体删除（§26.3 作废），缓存上限连对象一起消失。**逐轮路径的快照字节稳定闸门已由 §27 补上**——稳定段字节变化落会话快照，且有行为测试锁死「同段不落、变段落」。**仍挂账的只剩子代理路径**：`CompileResult.Stable` / `PreviousSnapshotID` 已实现但无测试断言，§4.3-1 在 `context.compile` 这一侧仍缺自动化闸门。这条与「上游比缺什么」无关，它动的是 SpecRune 自己对外承诺的硬约束。
