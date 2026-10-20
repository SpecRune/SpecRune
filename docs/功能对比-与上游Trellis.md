# SpecRune × 上游 Trellis 功能对比清单

> 对比对象：[mindfold-ai/Trellis](https://github.com/mindfold-ai/Trellis)（对标基线 v0.6.17 / v0.7.0-beta，AGPL-3.0）
> SpecRune 基线：v0.5.3+（行为规格层 `.specrune/spec/requirements/`，2026-10-13 代码校准，含 req:cli-commands#upgrade-command 自更新、req:subagents#subagent-transport-compat 双运输层、req:subagents#codex-host-integration 第四宿主、req:task-lifecycle#task-cancel-and-setmeta/req:task-lifecycle#terminal-state-done-merge 终态语义、req:cli-contract#task-validate-exit-code/req:scope#manifest-template-diff 校验与清单差集、req:spec-assertion#spec-assertion 第六类检查、req:consistency#index-orphan 孤儿检测、req:write-time-conflict#write-time-contract 写入冲突闸门）
> 整理日期：2026-10-13（初版 2026-09-27；2026-09-28 校准到 req:architecture#injection-bridge-percall/req:injection-runtime#per-round-session-snapshot；2026-10-06 推到 v0.4.0 终态；本次推到 v0.5.3+，主变更是宿主 2→4 与 `specs --check` 三类→六类）
>
> **2026-10-09 路径口径更新：** SpecRune 元数据根已由 `.trellis/` 改为 `.specrune/`
> （req:engineering#metadata-root-rename，任务 `10-09-journal-to-session-migration`）。下文 SpecRune 侧凡指
> **本仓落盘路径**，`.trellis/...` 均应读作 `.specrune/...`；**上游 Trellis 侧**路径
> （含 `~/.trellis/`、上游 `.trellis/scripts/`、`.trellis/workflows/` 等）保持 `.trellis`
> 不变。旧 journal 已由 `import` 一次性迁移为逐会话记录（req:sessions-memory#journal-to-session-conversion），运行期读侧收敛为单代（req:sessions-memory#read-side-single-generation）。

## 2026-10-13 宿主扩到四个的补记

**四个宿主各走各的桥，不是四宿主共用一座**——这是本段唯一要防误读的地方：

| 宿主 | 注入桥 | 事件适配 |
|---|---|---|
| Pi | `specrune hook-serve`（stdio 帧协议） | 扩展 `session_start` / `before_agent_start` |
| OpenCode v2 | `specrune hook-serve`（同上，共用） | 插件 `session.context` / `workflow.state` |
| Claude Code | `specrune hook-claude` | `.claude/settings.json` 事件 hooks（`HookCommand` 常量钉死，`ccplatform/embed.go:63`） |
| Codex | `specrune codex-hook` | `.codex/hooks.json` 原生事件（单事件 JSON 输入输出） |

四条路径**复用同一套 Go 业务**（上下文编译、快照、预算、熔断），差别只在事件外壳。
Pi 与 OpenCode 是唯一真正共用 `hook-serve` 帧桥的一对；把 Claude Code / Codex 也说成
「走 hook-serve」是错的——它们各有专用适配命令。

宿主接入按时间：Pi / OpenCode（v0.1.1）→ Claude Code（2026-09-30 `ccplatform`，
当时代码注释自称「第三平台」）→ Codex（2026-10-05 起，2026-10-07 接入原生 hooks）。
四个平台经 `RegisterPlatform` 自注册（`core/internal/trellis/platform_registry.go`），
ID 字典序维护、撞号 panic——安装、模板表、勾选框、旗标、`platforms` 展示全部从
registry 派生，不再各写一份 switch。

Codex hooks 需用户在 `/hooks` 审阅信任，故
`DefaultOn()` 为 false（不随 init 一次回车全装）。2026-10-18 已完成 Linux / Codex 0.163.0
的本地宿主验收，发现并修复两处失败交付问题；结果与版本边界见
[真实宿主验收报告](codex-host-acceptance.md)。当前契约见
[req:subagents#codex-host-integration](../.specrune/spec/requirements/subagents.md#codex-host-integration)。

## 0. 口径与判定符号

| 项 | 说明 |
|---|---|
| 上游侧依据 | 官方文档站 `docs.trytrellis.app`（2026-09-27 读取：`index` / `start/everyday-use` / `advanced/{multi-platform,architecture,configuration,channel,custom-agents,custom-spec-template-marketplace,roadmap,appendix-b}` / `beta/advanced/{dynamic-spec-loading,dynamic-workflow-switching,custom-workflow}` / `skills-market/mem-recall`）、官方 `README.md`，以及本仓行为规格层（`.specrune/spec/requirements/`）req:scope#upstream-status 的 2026-09-23 实测数据。**未克隆上游源码**（clean-room，见 req:scope#why-rewrite-not-fork），故上游侧结论限于「公开文档所声明的行为」，不保证与实现逐字一致。 |
| SpecRune 侧依据 | 行为规格层 `.specrune/spec/requirements/`（v0.5.3+；注入链终态以 req:architecture#injection-bridge-percall 的 per-call 改写为准，req:injection-chain#injection-budget-tiers 描述「常驻 + 缓存」的段落已被 req:architecture#bridge-no-cache 整体作废；控制台整层以 req:scope#goals / req:scope#what-is-in-scope 的 v0.4.0 修订为准）+ `core/internal/cli` 命令面实测枚举（本次逐条跑过 `--help` / `task help` / `platforms` / `specs --check`，并探过 `set-status done`、`console`、`subagent` 三条已消失或已改口的面）+ `.specrune/config.yaml` 实铺内容 + `.github/workflows/ci.yml` 实际门禁步骤。**上游侧本次未重读**：见 §6.3，2026-10-13 复核确认上游自 2026-09-29 起无提交、npm dist-tags 逐字未变，故上游各列沿用 2026-09-27 读取的文档结论。 |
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
| **工程基座** | SpecRune 全面占优：单静态二进制（无 Node/Python 运行时）、注入链为 stdio 帧管道（每调用现开一个桥子进程、用完即毁，父子同生共死）。代价是二进制 5–12MB、平台覆盖从 22 降到 4。 |
| **注入正确性** | SpecRune 占优：前缀逐字节稳定、稳定段/易变段二分、零条目门控、取消会话身份推断、注入体量 15KB 硬上限、稳定段不采集 git（req:injection-runtime#stable-segment-no-git，实测 466ms → 33ms）。上游在这几处有已登记的 issue（#595 / #573 / #608 / #511 / #415）。 |
| **可观测性** | SpecRune 独有：注入快照回放/diff（子代理快照 + 逐轮会话快照，`snapshot list/show/diff` 三个子命令）、workspace 会话时间线注入（`## RECENT SESSIONS`，462 字节）+ `session log` 下钻。**只读控制台 API 已在 v0.4.0 整体删除**（fork 改 Rust 直读 `.specrune/`），本仓库现在零网络服务面——这一格从「HTTP + SSE 看板」缩成「CLI + 快照文件」。上游注入过程仍是纯黑盒。 |
| **CLI 工程面** | SpecRune 独有：帮助自发现契约、根帮助意图路由、输出样式体系与环境变量契约、**退出码只由判定结果决定**（`specs --check` req:consistency#example-classification-exit-code 与 `task validate` req:cli-contract#task-validate-exit-code 两条命令同一条 house rule，`--json` 不豁免）、`specs --check` 引用 CI 闸门。上游无对应机制。 |
| **覆盖面** | SpecRune 明显落后：22 平台配置化 → 4；动态规范加载、workflow 变体库 + 优先级链、自定义子代理/技能/命令/钩子、模板 marketplace 均无。 |
| **多 agent 协作** | 上游 channel 运行时（13 个子命令）远强于 SpecRune；SpecRune 已整体移除该能力（v0.1.2，理由为零使用），只剩主会话派发子代理。 |
| **生态** | 上游有 marketplace（spec 模板 registry + 技能目录 + 社区）；SpecRune req:scope#explicitly-not-in-scope 明确不做。 |
| **最需要复核的一条** | req:injection-chain#spec-layering-and-injection 裁决「上游没有自动匹配机制」时，依据的是 0.6 线。上游 0.7 beta 已引入 **Dynamic Spec Loading**（spec frontmatter `paths` + 触碰文件时注入 + 首次变更阻断握手）。该裁决的论据已过期，见 §6.1。 |

---

## 2. 能力清单

### 2.1 安装与项目骨架

| 能力 | 上游 Trellis | SpecRune | 判定 |
|---|---|---|---|
| 分发形态 | npm 全局包 `@mindfoldhq/trellis` | 单一静态二进制，`CGO_ENABLED=0`，可构建 47 个 target（`go tool dist list`）；**实际发布 6 个**（windows / linux / darwin × amd64 / arm64，`v*` tag 触发 `release.yml`，附 `checksums.txt`） | 各有优劣 |
| 运行时依赖 | Node ≥18 + Python ≥3.9 | 无（stdlib + 7 个直接依赖） | ⬆ |
| 首次 init 交互 | 开发者身份（默认取 git user）、已初始化三选一菜单 | 同语义；额外有 monorepo 探测确认（go.work / pnpm-workspace / workspaces / .gitmodules），req:scope#what-is-in-scope | ✅ |
| 引导任务 | `00-bootstrap-guidelines` | 同名任务 + prd 内置「模板是候选起点不是契约」显式去模板指令与 index.md 同步要求（req:injection-runtime#bootstrap-instruction-removal） | ⬆ |
| spec 模板来源 | init 写 `frontend/` `backend/` `guides/` 空占位；更多模板走 marketplace | 按项目类型分派候选模板集，`guides/` 预填 | 🟡 |
| 平台选择面 | 22 个平台 flag（`--cursor --opencode --codex …`） | 4 个平台 flag（`--pi` / `--opencode` / `--claude` / `--codex`）+ `--platform` 单选（存量路径），交互多选框从 registry 派生 | ❌ |
| 幂等重跑 | 支持 | 支持；`.specrune/spec/` 预存在时整块跳过（视为用户领地，`--force` 也不例外） | ⬆ |
| 版本与模板指纹 | `.trellis/.version` + `.trellis/.template-hashes.json` | `.specrune/.version` + `.specrune/.template-hashes.json`（同义，根名随 req:engineering#metadata-root-rename 改名） | ✅ |

### 2.2 规范体系与上下文注入

| 能力 | 上游 Trellis | SpecRune | 判定 |
|---|---|---|---|
| 规范目录约定 | `.trellis/spec/<package>/<layer>/<file>.md`，「层 = 含 index.md 的目录」 | 同一约定（`.specrune/spec/<package>/<layer>/<file>.md`），包与层从路径推导 | ✅ |
| 选取机制 | 人工清单 `implement.jsonl` / `check.jsonl` + `get_context.py --mode packages` 发现 | 同一机制，**明确不做** scope 自动匹配（req:injection-chain#spec-layering-and-injection 裁决） | ✅ |
| 零条目门控 | 无（#573：大量任务在无规范上下文下运行） | `task start` 报错拒绝，`--allow-empty-context` 显式 bypass | ⬆ |
| 注入载体 | 宿主 hook / extension 调 Python 脚本，1500ms 缓存打补丁 | Go 侧编译（进程内，跨进程自调用已塌陷）；Pi 侧稳定内容进 `systemPromptOptions.sections`，易变内容走 append-only 消息 | ⬆ |
| 前缀缓存稳定 | 无保证（#595） | 稳定段/易变段二分 + 哨兵标记，字节稳定为硬约束（req:injection-chain#injection-pipeline-hard-constraints） | ⬆ |
| 逐轮取上下文成本 | 每轮 spawn Python 子进程 | 每次调用现开一个桥子进程、用完即毁（不做逐轮复用，req:architecture#injection-bridge-process-shape / req:architecture#bridge-no-cache）；Pi 与 OpenCode 共用 `specrune hook-serve`，Claude Code 走 `hook-claude`、Codex 走 `codex-hook`；预算按方法分档 800ms / 200ms（req:architecture#bridge-budget-tiers） | ⬆ |
| 动态规范加载 | 0.7 beta 有：spec frontmatter `paths` 匹配，触碰文件时投递；`spec_injection` 预算 + 刷新窗口 + 首次变更阻断握手 | 无 | ❌ |
| 注入预算 | `max_spec_chars` / `max_total_chars` / `refresh_window_seconds` | `context_injection.max_file_bytes` / `max_artifact_bytes` / `max_total_bytes` | ✅ |
| 逐轮 workflow-state 面包屑 | `UserPromptSubmit` hook 注入 `[workflow-state:*]` | `workflow.state` 经 `specrune hook-serve` 桥（每次调用现开一个进程）+ `prompt_injection.skip_keyword` 逃生阀 | ✅ |
| 注入可观测性 | 无 | 注入快照：全文 + 逐条「为何被选中」+ 逐条「因预算被裁」，保留 50 份，支持 diff（req:injection-chain#injection-snapshot）；另有逐轮「会话快照」——稳定段字节变化时落盘（req:injection-runtime#per-round-session-snapshot）。注入体量有 15KB 硬上限（split 两段合计，`injection_invariants_test.go` 守护），超限即降级而不是无声塞爆 | ⬆ |

### 2.3 任务与工作流

| 能力 | 上游 Trellis | SpecRune | 判定 |
|---|---|---|---|
| `task.json` schema | 20 字段（`worktree_path` / `commit` / `pr_url` 为占位） | 同构可读，写入走自有扩展命名空间 | ✅ |
| 状态词表 | `planning` / `in_progress` / `completed`（读侧兼容 `review` 等自定义） | 读侧兼容任意字符串（req:injection-chain#task-state-machine-binding）；写侧收为**四值** `planning` / `in_progress` / `completed` / `canceled`，`done` 已从写白名单移除（`set-status done` 报退出码 2，但读侧仍认，老仓库进度不倒退），新增 `canceled`（req:task-lifecycle#task-cancel-and-setmeta / req:task-lifecycle#terminal-state-done-merge） | 🟡 更严 |
| 终态语义 | 「完成」一词兼表两义：算完成 + 不再需要上下文 | 两个谓词正式解耦：`IsTerminalStatus` = `completed ∨ done`（**不含** `canceled`，驱动 `completedAt` 与子任务进度）；`IsUnboundStatus` = **仅** `canceled`（唯一管解绑的谓词）。不变式：**解绑 = 这个任务不会再需要上下文 = 归档或取消，不是完成**——`task finish` 写 `completed` 却保留指针（req:task-lifecycle#terminal-state-done-merge） | ⬆ |
| 状态写入者 | create / start / archive 三个 | 四个：`set-status` 是唯一的人工写入者（可写 `--note` 追加 `notes`）；`start` 可直接把 `canceled` 捡回 `in_progress` 并自动留痕「从 canceled 捡回」（req:task-workflow#task-start-revives-canceled）；`archive` 对非 `canceled` 的补 `completed`（**仅当日期缺失**，首次完成日期不可变） | ⬆ |
| task 子命令数 | 14（`task.py`） | 19（`specrune task`，本次逐条核对 `task help`），超集：多 `rename` / `show` / `validate` / `set-status` / `set-meta` / `set-branch` / `set-base-branch` / `set-scope` | ⬆ |
| slug 来源 | `create` 自动 Slugify 标题 | `--slug` **必填**（req:task-lifecycle#task-create-slug-required）：不再从标题推导——修的是「走引导面」这个根，不是做一个更好的推导；不做拼音 / 音译；保留校验（拒路径分隔符 / `..` / `MM-DD` 日期前缀，承上游 #377） | 🟡 形态不同 |
| 归档知识回写 | 无（#597：归档后知识丢失） | 无 | — |
| 父子任务 | `create --parent` / `add-subtask` / `remove-subtask` | 同 | ✅ |
| 会话绑定 | `.trellis/.runtime/sessions/<key>.json`，但有 single-session fallback（#608 / #511 / #415 病灶） | 每会话一份文件；worktree 天然隔离；**取消全部推断路径**，无身份即无活跃任务（req:injection-chain#task-state-machine-binding） | ⬆ |
| 会话身份传递 | 改写用户 bash 命令前缀 | 仍用命令前缀注入 `TRELLIS_CONTEXT_ID`（与上游同构，req:cli-contract#env-extension-side-notes），但同时维护扩展侧内存键与核心侧会话表 | 🟡 |
| 生命周期 hooks | `after_create/start/finish/archive`，注入 `TASK_JSON_PATH`，fail-open | 同四事件、同环境变量、同 fail-open 语义 | ✅ |
| 归档自动提交 | `session_auto_commit` 控制 | 同；且「未提交」必须如实报告，禁止谎报 `✓ 已自动提交`（req:cli-contract#ipc-payload-contract） | ⬆ |
| `workflow.md` 解析 | `## Phase Index` / `#### X.Y` / `[workflow-state:*]` / 平台标记对 | 同一份格式，同一解析器语义；但块正文升级为**路由层**：每块点名该用的 skill、给出编号 step id 与 `specrune context --mode phase --step N.N` 取全文命令，`{task}` 槽位由 `BuildBreadcrumb` 填真值（空值原样保留，不填空串）（req:consistency#breadcrumb-routing / req:breadcrumb-task-placeholder#breadcrumb-task-placeholder） | ⬆ |
| 改前校验 | `trellis workflow --save` 缺标记时**告警** + `get_context.py --mode phase` 手工校验 | `specrune task validate` 真阻断，退出码 0 / 1 / 2 三分（req:cli-contract#task-validate-exit-code）：结构 4 项 + **每个标 `[required]` 的步骤必须被至少一个块正文引用且块状态与阶段相符**（req:task-workflow#validate-workflow-invariant，注释宣称零实现的那条不变量已落地）+ design.md 必须有备选段（只认 `## 备选方案` / `## Alternatives considered` 两个别名，另接受二者同现的双语双锚形态如 `## 备选方案 (Alternatives considered)`，req:task-workflow#design-alias-convention） | ⬆ |
| workflow 变体库 | 0.7：`.trellis/workflows/<id>.md` + 四级优先级链（`task.json` > `.developer` > `config.default_workflow` > 全局） | 无变体库；只有全局模板切换（`specrune workflow` 列 native / tdd） | ❌ |
| 逐任务固定 workflow | `task.py create --workflow` / `task.py workflow [--clear]` | 无 | ❌ |
| 会话边界命令 | `start` / `finish-work` / `continue` 三个（按平台落 slash command、prompt、workflow file、skill 四种形态） | 同三个：`.pi/prompts/specrune-{start,finish-work,continue}.md` + `.opencode/commands/specrune/*.md` | ✅ |
| 自动触发技能 | brainstorm / before-dev / check / update-spec / break-loop | 同五个 `specrune-*`，另加 session-insight / spec-bootstrap / meta | ✅ |

### 2.4 记忆与跨会话检索

| 能力 | 上游 Trellis | SpecRune | 判定 |
|---|---|---|---|
| workspace journal 写侧 | `.trellis/workspace/<dev>/journal-N.md` + `add_session.py` + 自动提交 + `max_journal_lines` 轮转 | 同（`session record`，进程内直调），另补 `--content-file` / `--stdin` / `--commit-subject` / `--idempotency-key` | ✅ |
| workspace journal 读侧 | 文档宣称「AI 知道你昨天干了什么」，但 `session_context.py` 同款缺口——journal 基本只写不读 | **有**（req:sessions-memory#workspace-session-journal-read）：`specrune session log` 下钻（`-n` / `--grep` / `--session` / `--json`，排序按记录 `created`（req:sessions-memory#read-side-single-generation 单代），退出码 0/1/2 三分）+ **`--timeline` 升序紧凑单行视图**（`<日期> <#编号> <状态> <标题>`，与注入 stable 段走 `trellis.RenderTimelineLines` 同一份实现，不另写一套，req:sessions-memory#timeline-view-contract）+ 逐轮 stable 面注入 `## RECENT SESSIONS` 段（实测 462 字节，只挂最新一条的 `next:`，不注入 `### Summary` 正文；`default` 面逐字节不变） | ⬆ |
| `mem` 子命令 | `list` / `search` / `context` / `extract` / `projects` | 同五个，参数形态基本一致 | ✅ |
| `mem` 平台来源 | Claude Code / Codex / Devin CLI / Grok / OpenCode / Pi / ZCode（7） | **完全重合的同 7 家**（claude / codex / grok / opencode / pi / zcode / devin），JSONL + 纯 Go SQLite | ✅ |
| `mem` 的平台盲区 | 未在文档中逐平台标注 | OpenCode 会话表无 `task.py` 边界事件，`--phase` 对其告警并返回全量；其余 6 家支持切片 | ⬆ 更诚实 |
| `mem --include-children` | 无 | 有：合并 OpenCode 子智能体会话 | ⬆ |
| `mem` 评分与清洗 | `(3×user + assistant)/turns`；剥离 prompt 注入与工具调用，compaction 打标记 | 计数改**轮级**（每命中轮按角色计 1）；排序**广度优先**（`3×user + assistant`）、同广度按密度破平（req:mem-search-scoring#hit-count-per-round、req:mem-search-scoring#sort-breadth-first-density）；另有 `jscompat` 与 JS 逐位对拍（大小写折叠、UTF-16 长度、时间戳语义） | ⬆ |
| `extract --phase` | 按 `task.py create/start` 边界切分规划窗口 | 同——且能切**上游 Trellis 写下的**会话（`mem/phase.go` 解析 `task.py` 调用） | ⬆ |
| session-insight 技能 | `trellis-session-insight` | `specrune-session-insight` | ✅ |
| 团队级跨人记忆 | 0.7 roadmap，未交付 | 无 | ❌（上游也没有） |
| 中文优先 | 0.7 roadmap 提「Chinese localization」，未交付 | 文档、模板、CLI 文案原生中文（req:engineering#upstream-defect-fixes #193） | ⬆ |

### 2.5 子代理与多 agent

| 能力 | 上游 Trellis | SpecRune | 判定 |
|---|---|---|---|
| 三个子代理 | `trellis-research` / `implement` / `check`（18 平台真子代理，Kilo/Antigravity/Devin inline） | 同三角色，Pi 进程内派发，**运输层可插拔**：`SubagentTransport` 接口挂两个完整适配器——GG（`@gotgenes/pi-subagents`，`Symbol.for` 服务接缝，**每次派发现场探测、禁止缓存**）与 NB（`pi-subagents`，版本化 RPC `request/reply` + `ready` 广播，正探测结果按会话缓存、负结果不缓存）。`pi-subagents-lite` 与裸装**报错引导**，不做内建兜底（req:subagents#subagent-transport-compat） | ⬆ |
| 派发上下文供给 | hook 注入或 pull-based prelude（JSONL → prd → design → implement） | `context compile` 一次编译（异步 CLI）+ 进程内 spawn，编译—派发两步模型（req:injection-chain#subagent-dispatch） | ✅ |
| research 车道台账 | 无 | 两条新根命令（v0.5.x 新增）：`dispatch <slug>` 派发前落底单（`.dispatch/`，把「塞给调查员什么」写成文件），`--package` 主题优先装配；`doctor [--json] [--fix]` 校验 research 证据卡与 manifest 引用。底单还承担**两本账闭环**——裸 `context compile` 自动采用本任务最近一张带信号底单的有效优先集并在 `Warnings` 标明来源，显式声明优先、底单不覆盖人的决定（req:injection-chain#research-package-priority） | ⬆ |
| 失败呈现 | 退出码会说谎（#625 / #626） | 接口只出口 `completed / failed / aborted / timeout` 四值，非 `completed` 一律 `isError: true`；两侧终态词表各自归一（GG 七值含 `steered`，`steered` 是终态非错误；NB 读顶层 `state` + 结果集 + 进程退出证明作底，且 `success:true` **不作**成功证据）（req:subagents#transport-adapter-seam、req:subagents#transport-state-normalization） | ⬆ |
| 角色工具集 | 平台 agent frontmatter `tools` | `.pi/agents/specrune-*.md` frontmatter 声明，pi-subagents 原生加载，本仓不重复维护 | ✅ |
| 递归闸门 | 弱（环境变量） | `parentSession` 会话头字段，判定宁漏关不误关 | ⬆ |
| 自主权放弃项 | — | 明确放弃「主会话崩溃后子代理继续存活」；无进程树取消问题 | 🟡 权衡 |
| 自定义子代理 | 文档化完整（12 种平台文件格式表、修改内置、context 注入扩展法） | v0.1.2 随 channel 一并移除 agent 定义基建，用户侧无自定义面 | ❌ |
| `codex.dispatch_mode` | `inline` / `sub-agent` | `auto` / `inline`（`config.go` 已读） | ✅ |
| channel 多 agent 运行时 | 13 个子命令：create / run / spawn / send / wait / messages / interrupt / kill / forum / thread / context / title / rm / prune；状态在 `~/.trellis/channels/`，支持 forum 线程、并行 reviewer、worker 空闲 TTL | 整体移除（req:scope#what-is-in-scope 墓碑）：`specrune channel` 13 子命令 + `internal/channel/` 整包删除。**「留个恒空集稳住 API 契约」的兼容壳随后也没了对象**——控制台删除后 `subagent list` 与子代理 SSE 通道一并归零（本次实测 `subagent` 已是未知命令） | 🚫 有意 |

### 2.6 平台适配

| 能力 | 上游 Trellis | SpecRune | 判定 |
|---|---|---|---|
| 平台数量 | 22 个配置化平台 + 任意读 `.agents/skills/` 的 agent | **4 个深度集成宿主**（Pi、OpenCode v2、Claude Code、Codex）+ CLI 核心平台无关；平台经 `RegisterPlatform` 自注册（ID 字典序、撞号 panic），安装 / 模板表 / 勾选框 / 旗标 / 展示全部从 registry 派生 | ❌ 覆盖面差 5 倍 |
| 资产形态 | 每平台 hooks / agents / commands / skills / prompts（25 个适配器、226 个模板文件） | `.pi/{extensions,agents,prompts,settings.json}`、`.opencode/{plugins,agents,commands}`、`.claude/{settings.json,agents,commands,skills}`、`.codex/{hooks.json,agents}`、共享根 `.agents/skills`（9 个 `specrune-*` 技能，不分平台各落一份） | 🟡 |
| 能力矩阵公开 | 有（逐平台勾选表） | `specrune platforms` 查询命令 | 🟡 |
| 宿主原生物境变量 | 分散在各 configurator | 统一 `platformProjectEnv` 表（14 个 `*_PROJECT_DIR`，表序敏感：`CLAUDE_PROJECT_DIR` 最后查）+ 契约测试 | ⬆ |
| 会话身份三通道 | 主要靠 shell 前缀 | 显式传入 → 环境变量 → 30 秒 shell 票据（须新鲜 + 属本仓库 + 匹配子命令且唯一命中） | ⬆ |
| Windows 支持 | Python 脚本 + `CLAUDE_BASH_MAINTAIN_PROJECT_WORKING_DIR=1` 修 cwd | 交叉编译静态二进制，无 Python / Node 依赖；注入链为 stdio 管道，**无最低系统版本约束**（stdio 管道在旧系统上同样可用，不再需要 AF_UNIX 探针与 108 字节路径断言） | ⬆ |
| 工作区隔离 | `.trellis/.runtime/` + worktree 各自目录 | 同 | ✅ |

### 2.7 可观测性与运行时

| 能力 | 上游 Trellis | SpecRune | 判定 |
|---|---|---|---|
| ~~只读控制台 API~~ **已整层删除（v0.4.0）** | 无 | 曾是 HTTP + SSE 九端点 + 5s tick（req:cli-commands#console-detail-view），随 fork 客户端改 Rust 直读 `.specrune/` 而失去唯一消费者，`internal/console` 整包与 `cli console` 命令、`SPECRUNE_CONSOLE_ADDR` 之和环境变量一并删除。**本仓库现在零网络服务面**，磁盘格式契约迁 `.specrune/spec/backend/disk-format.md` | 🚫 已删 |
| 注入快照 | 无 | 有：子代理快照（req:injection-chain#injection-snapshot）+ 逐轮会话快照（req:injection-runtime#per-round-session-snapshot，`Kind=session`）；未变时**不新建快照、只就地标 `stable: true`**（req:injection-runtime#snapshot-stable-positive-fact——stable 是正面事实，不是「没有新快照」），淘汰时同步清 Latest | ⬆ |
| 快照回放入口 | 无 | `snapshot list` / `show` / `diff` 三个子命令（前缀缓存友好性 diff 即其主用途），控制台删除后这是唯一读法 | ⬆ |
| ~~常驻守护进程~~ **已随守护进程一并删除** | 无（每次 hook 起进程） | 注入链是宿主每次调用现开的 `specrune hook-serve` **子进程** + stdio 帧管道，用完即毁、父子同生共死、不开任何端口（req:architecture#injection-bridge-process-shape）。与上游同为「每次调用起进程」，差异在共用的 LSP 式帧协议桥与统一的预算 / 降级契约 | 🟡 形态相似，桥不同 |
| ~~守护进程安全~~ **不适用** | 不适用 | **无套接字即无鉴权面**：桥只与自己的父进程通信，不接受外部连接；令牌 / 对端 UID 校验 / 路径白名单四类防线随对象消失 | 🚫 不适用 |
| ~~版本一致性~~ **不适用** | 不适用 | 父子必然同版本，**无跨进程版本协商故无错配**。注意：这不是「不用管升级」——`upgrade` 已实现（req:cli-commands#upgrade-command），错配退化为「PATH 上是旧二进制」这个普通问题 | 🚫 不适用 |
| ~~跨仓库中控~~ **已随注册表与控制台一并删除** | 无守护进程，天然做不到 | 先随守护进程删除注册表（D1，req:scope#what-is-in-scope），后随控制台删除看板；本仓库零跨仓库聚合面 | 🚫 有意 |
| 注入降级 | 缓存 1500ms | 扩展侧微缓存（`CACHE_LIMIT = 16`，失败降级路径）+ 按方法分档硬超时（`session.context` 800ms / 其余 200ms）+ 熔断（`MAX_SPAWN_FAILURES = 3` / `RETRY_COOLDOWN_MS = 30_000`，两侧各一份）+ 桥卡死也计入熔断且成功清零（req:injection-runtime#circuit-breaker-covers-bridge）；降级必须说真话（req:injection-runtime#degradation-truthful） | ⬆ |

### 2.8 生命周期与版本管理

| 能力 | 上游 Trellis | SpecRune | 判定 |
|---|---|---|---|
| `update` | 模板 hash 三向合并、`-f` / `-s` / `--dry-run` / `--migrate` | 同能力；改为逐文件询问（覆盖 / 跳过 / `.new` 副本 / 剩余全部生效），`--migrate` 逐条询问 + 先备份 | ⬆ |
| 破坏性迁移 | 输出 `MIGRATION REQUIRED` 阻断并提示 | `--migrate` 显式执行，重命名/删除类逐条确认 | ✅ |
| config 新增节 | `configSectionsAdded` 追加式幂等合并 | 未见对应机制 | ❌ |
| `uninstall` | 有 | 有（`--yes` 脏卸载） | ✅ |
| `ablate` / `restore` | 有（项目外恢复事务；托管路径被改则 restore 拒写） | 有 | ✅ |
| 网络自更新 `upgrade` | 有（latest / beta / rc 通道、`--tag`、`--dry-run`） | **有，但窄**（v0.1.3 推翻了 v0.1.1「不设 upgrade」的裁决，req:cli-commands#upgrade-command）：从 GitHub Release `latest` 下载 `specrune_<tag>_<os>_<arch>`，SHA256 校验后走 `exe → exe.old → 原路径` 的 rename 链原子替换；唯一 flag 是 `--check`（只查不装）。私有仓必须配 `GITHUB_TOKEN` / `GH_TOKEN`，否则报错形态是 404 | 🟡 通道更窄 |
| 模板 marketplace | 有（`init --registry gh:owner/repo`，`index.json` 契约、marketplace / direct 双模式、`#ref` 固定） | 明确不做（req:scope#explicitly-not-in-scope） | 🚫 |
| 资源市场（技能 / 模板目录） | 有（`npx skills add`、文档站模板目录） | 无 | 🚫 |

### 2.9 扩展与定制面

| 能力 | 上游 Trellis | SpecRune | 判定 |
|---|---|---|---|
| 自定义 skills | 文档化（`advanced/custom-skills`） | 由 `specrune-meta` 技能的 `references/customization.md` / `platform-files.md` 承载，但无上游那样的逐平台格式对照表 | 🟡 |
| 自定义 slash 命令 | 文档化（按平台文件形态表） | `.pi/prompts`、`.opencode/commands` 由 init 铺好，属工具资产而非用户扩展点 | 🟡 |
| 自定义 hooks | 文档化 | 仅任务生命周期四事件（`config.yaml`） | 🟡 |
| 自定义 workflow | 文档化（parser 敏感标记清单 + 四个校验命令 + 安全编辑边界） | 读同一份 `workflow.md` 并解析；**校验面已补上**（`task validate` 真阻断：结构 4 项 + 必做步可达性 + 两份模板参数化跑，req:consistency#workflow-surface-consistency/req:task-workflow#validate-workflow-invariant），仍无创建面与「缺标记告警」式的柔性提示 | 🟡 |
| 自定义子代理 | 文档化 | 无（见 §2.5） | ❌ |
| 自描述元技能 | `trellis-meta` | `specrune-meta` | ✅ |

### 2.10 CLI 工程面（上游无对应机制）

| 能力 | 上游 Trellis | SpecRune | 判定 |
|---|---|---|---|
| 帮助自发现契约 | 有 `-h`，无一致性契约 | req:cli-contract#cli-self-discovery-contract：每组 `help/-h/--help` 退出码 0、未知子命令报错附全清单、清单与帮助一致性由测试锁死 | ⬆ |
| 根帮助意图路由 | 无 | 「我想做 X → 用哪条命令」速查段 + 根级别名文档化（`tasks`/`spec`/`snapshots`） | ⬆ |
| 输出样式体系 | 纯文本 | `internal/ui` + lipgloss v2 一色一义 + huh v2 交互组件；非 TTY / `NO_COLOR` 零 ANSI；`--json` 逐字节不变（req:cli-contract#cli-interaction-style） | ⬆ |
| 环境变量契约 | 无 | req:cli-contract#env-inheritance-contract：每个读取点必须登记，`env_contract_test.go` 三类守护 | ⬆ |
| 规格引用校验 | 无 | `specrune specs --check`：**六类检查**，五类真错误决定退出码 1/0/2——`index-ref`（index.md 指南表断链）/ `path-ref`（正文路径引用无法解析）/ `anchor-ref`（`req:` 前缀解析不到锚点）/ `index-orphan`（本层 index.md 未收录的孤儿页）/ `assertion`（第六类，契约块 ```assert 围栏对代码事实的断言，`has-count <路径> <字面量> <整数>`）；另归类 `path-example`（占位模式、机器本地路径、Go 包路径、**运行期目录**、**文档后缀裸文件名**、行号锚点）照样逐条输出但不计退出码（req:consistency#example-classification-exit-code、req:consistency#index-orphan、req:spec-assertion#spec-assertion）。**闸门已接进 CI**：`speccheck_gate_test.go` 拿本仓真实规格树跑 `CheckSpecRefs`，经 `task test` 首行前置 `-count=1` 聚焦执行，非 `path-example` 问题即红 | ⬆ |
| 退出码分层 | 约定式 | `UsageError` = 2、失败 = 1、`silentExit` 不打印噪声。**house rule：退出码只由判定结果决定，与输出形态无关**——`specs --check`（req:consistency#example-classification-exit-code）与 `task validate`（req:cli-contract#task-validate-exit-code）两条命令同守此律，`--json` 不豁免（json 分支打完载荷才按 `code != 0` 决定是否 `silentExit`） | ⬆ |
| IPC 参数完整性 | 不适用 | req:cli-contract#ipc-payload-autocommit-reporting：CLI 行为开关必须原样过 IPC；「未提交」不得谎报 | ⬆ |

---

## 3. SpecRune 独有能力汇总（上游完全缺失）

1. **注入快照**——命中原因与裁剪原因逐条落盘，使「上一轮注入了什么、为何」可反查（req:injection-chain#injection-snapshot）；逐轮稳定段字节变化另落会话快照，让不派发子代理的宿主（OpenCode）也能看到注入变化（req:injection-runtime#per-round-session-snapshot）；`snapshot diff` 是唯一读法与前缀缓存友好性的自动化闸门。~~只读控制台 API~~ 已随 v0.4.0 整层删除。
2. **注入链的跨运行时统一**——stdio 帧管道在 Node（Pi）与 Bun（OpenCode）上行为一致，两个宿主共用同一座 `hook-serve` 桥，**不必各写一份传输层**（req:architecture#injection-bridge-process-shape）。Claude Code 与 Codex 另配 `hook-claude` / `codex-hook` 两个事件适配命令，但**复用同一套 Go 业务**（上下文编译、快照、预算、熔断）——多一个宿主只多一层事件外壳，不多一份注入逻辑。~~常驻守护进程~~ 已随其整层删除。
3. **前缀缓存字节稳定硬约束**——稳定段/易变段二分 + 哨兵幂等 + 注入体量 15KB 硬上限 + 稳定段不采集 git（req:injection-runtime#stable-segment-no-git，466ms → 33ms）。
4. **零条目门控 + 显式 bypass**——把「静默地没有规范」变成「显式地选择没有规范」。
5. **取消会话身份推断**——从结构上消灭 #608 / #511 / #415 那一类误绑定。
6. **两个真阻断的校验面**——`specs --check`（引用悬空即红）+ `task validate`（必做步不可达、备选段缺失即红），且退出码**只由判定结果决定**，`--json` 不豁免（req:consistency#example-classification-exit-code / req:cli-contract#task-validate-exit-code）。
7. **面包屑即路由层**——`[workflow-state:*]` 块正文点名 skill、给出编号 step 与取全文命令；`{task}` 槽位填真值（req:consistency#breadcrumb-routing / req:breadcrumb-task-placeholder#breadcrumb-task-placeholder）。
8. **子代理运输层可插拔**——GG + NB 双适配器现场探测，Lite 与裸装报错引导（req:subagents#subagent-transport-compat）。
9. **CLI 自发现契约 + 意图路由 + 样式体系 + 环境变量契约**——面向 agent 调用者的工程化投入。
10. **零运行时依赖**——不需要 Node、不需要 Python（上游 #503「Python 命令探测结果写死」的根治）。
11. **中文优先**——文档、模板、CLI 文案。
12. **规格对代码的机器断言**——契约块内 ```assert 围栏写「某文件某字面量出现 N 次」，`specs --check` 第六类检查逐条真跑代码判真假（req:spec-assertion#spec-assertion-syntax）。上游的校验只验「规格之间自洽」，从不验「规格声称的代码事实是否还成立」——规格写完就与代码脱钩，正是不对称的第 6 条。
13. **孤儿页检测**——`index-orphan` 检查本层 index.md 未收录的规范文件（req:consistency#index-orphan）。机械可判，接在引用闸门后面跑。
14. **写入时契约冲突闸门**——落笔前先检索同题契约，同题同规判重复、同题异规判冲突并阻断、同词异题放行，取代关系显式化（req:write-time-conflict#write-time-contract）。上游的规范目录没有「写之前先对账」这一层。
15. **平台注册表**——平台经 `RegisterPlatform` 自注册、ID 字典序、撞号 panic，安装/模板/勾选框/旗标/展示全派生（`core/internal/trellis/platform_registry.go`）。上游是 25 个 configurator 文件各写各的（§2.6「资产形态」）。

## 4. ⬆ 能力的代价与前置条件（不全是净收益）

| 项 | 代价 / 条件 |
|---|---|
| 单二进制 | 5–12MB（上游 TS + Python 依赖树更大但按需安装）；放弃了「技术挑战」这一项（req:scope#confirmed-decisions、req:engineering#zig-to-go-tradeoff） |
| 只保留 4 个深度宿主 | 团队成员用 Cursor / Copilot 等未装配平台时，只吃得到 `.agents/skills` 共享层，**拿不到会话注入、逐轮面包屑、子代理上下文**；另 Codex 侧 hooks 需用户手动信任（`DefaultOn()` 为 false），装上不等于生效 |
| ~~注入经守护进程~~ **已消解（2026-09-27）** | ~~守护进程是单点故障~~ → 注入链是宿主每次调用现开的子进程，**父子同生共死、用完即毁**：不存在「另一个进程挂掉、全局失去注入」。降级面是 spawn 失败，靠微缓存 + 分档预算 + 熔断兜底（req:architecture#bridge-degradation-contract） |
| ~~N 宿主 = N 子进程 = N 份缓存~~ **已消解（2026-09-28）** | ~~多窗口各持一份冷缓存~~ → per-call 后**进程内无任何跨调用状态**，N 个宿主彼此完全独立；每轮多付约 18ms 进程启动（相对 372ms 的 git 成本约 5%），换取 req:architecture#bridge-no-cache 整类「长命进程状态变脏」故障消失（req:architecture#bridge-no-resident-state） |
| 子代理进程内化 | 明确放弃「主会话崩溃后子代理继续存活」；无进程树取消问题 |
| 双运输层适配（req:subagents#subagent-transport-compat） | 两套适配器各自的终态词表、事件通道、runId 语义都要各自归一到同一个四值出口，NB 侧还要额外靠 `asyncSnapshot.runs[]` → `details.results[]` → `lifecycleStatus.processTerminal` 三处证据按序收敛；NB 的 `success:true` 不作成功证据。代价是每次派发都要现场探测（GG 探测结果**禁止缓存**），且 Lite / 裸装用户直接报错引导而非降级 |
| 面包屑即路由层（req:consistency#breadcrumb-routing / req:breadcrumb-task-placeholder#breadcrumb-task-placeholder） | 块正文里写死的 skill 名、step id 与 `{task}` 占位符，把「提示词契约」升级成「代码里填的值 + 测试里逐条断言的约束」；改流程要同时改 `workflow.md` 与安装副本，`ValidateWorkflow` 会因必做步不可达直接报红（req:task-workflow#validate-workflow-invariant） |
| `upgrade` 只有一条通道（req:cli-commands#upgrade-command） | 只查 GitHub Release `latest`（天然排除 prerelease），无 beta / rc 通道、无 `--tag`、**无 dry-run**、无交互确认（显式调用即确认）；`checksums.txt` 未签名，只防传输损坏不防投毒；升级对象取 `os.Executable()` 不做 PATH 搜索。相对地，「错配退化为 PATH 上是旧二进制」这个普通问题变得更常见（v0.1.3 推翻了 v0.1.1「不设 upgrade」的裁决） |
| 无 marketplace | 团队跨仓库统一规范起点要自己同步 `.specrune/spec/` |
| 去模板指令（req:injection-runtime#bootstrap-instruction-removal） | 依赖执行引导任务的 AI 真的照做；是提示词约束，不是机制约束 |

---

## 5. SpecRune 缺失项清单（按影响排序）

| # | 缺失 | 上游形态 | 影响 | 是否有意 |
|---|---|---|---|---|
| 1 | 平台覆盖 | 22 个配置化平台 | **高**：非 Pi / OpenCode / Claude Code / Codex 用户拿不到注入 | 现实取舍（req:scope#confirmed-decisions「目标场景：自己或小团队」）。2026-09-30 补 Claude Code、2026-10-05 补 Codex，覆盖面由 2 升到 4，仍是 22 的零头 |
| 2 | 动态规范加载 | 0.7 beta：`paths` frontmatter + 触碰注入 + 阻断握手 | **高**：大仓里规范命中靠人工清单维护 | 需复核（见 §6.1） |
| 3 | workflow 变体库 + 优先级链 | 0.7：`.trellis/workflows/` + 四级优先级 + 逐任务固定 | 中高：多团队 / 多类任务走不同流程时无处安放 | 未实现，SpecRune 只有全局模板切换 |
| 4 | 自定义子代理 / 技能 / 命令 / 钩子 | 四篇文档 + 12 平台格式表 | 中：团队无法按自己的流程扩展 | v0.1.2 随 channel 一并移除基建 |
| 5 | channel 多 agent 运行时 | 13 子命令，chat + forum 双形态 | 中：跨 agent 协作只剩主会话派发 | **有意移除**（零使用记录，req:scope#what-is-in-scope） |
| 6 | 模板 marketplace | `--registry` + `index.json` 契约 | 中 | **有意不做**（req:scope#explicitly-not-in-scope） |
| 7 | 网络自更新的通道广度 | npm latest / beta / rc 三通道 + `--tag` | 低—中：SpecRune 的 `upgrade` 只有 `latest` 一条（req:cli-commands#upgrade-command），预发布版要手工下载 | 部分（v0.1.3 推翻了「不做自更新」，剩下的只是通道窄） |
| 8 | `config` 新增节的追加式幂等合并 | `configSectionsAdded` | 低—中：`trellis update` 往老项目 config 补新节要手工 | 未实现 |
| 9 | TDD 模板的 skill 化分发 | roadmap 0.7 | 低：SpecRune 已有 tdd 模板，缺的是「经 meta 技能切换」的通路 | 部分 |
| 10 | 团队级跨人记忆 | roadmap 0.7 | 低 | 上游也未交付 |

---

## 6. 需要复核的判断与风险

### 6.1 req:injection-chain#spec-layering-and-injection「上游没有自动匹配机制」这一裁决的论据已过期

req:injection-chain#spec-layering-and-injection 备注写于 2026-09-24，论据是「上游规范文件没有 frontmatter，选取完全靠人工清单」。上游 **0.7 beta 已引入 Dynamic Spec Loading**：规范 frontmatter 支持 `paths` 列表，宿主在 agent 读取 / 修改匹配文件时投递规范正文，并配 `spec_injection` 预算与刷新窗口；Codex / OpenCode 上首次命中会阻断一次变更做「读规范→重试」握手。

这不是同一个东西（一个是按任务清单选规范，一个是按文件路径选规范），但它落在同一个问题上：**规范选取要不要从纯人工清单往前走**。建议在下次动 req:injection-chain#spec-layering-and-injection 前先答三个问题：

1. `paths` frontmatter 与 SpecRune 已解析但仅供展示的 frontmatter（req:injection-chain#spec-layering-and-injection 列出 `scope`/`globs`/`tags`/`priority`/`always`）是同一块地皮，采纳会不会让「仅展示」变成「真生效」、进而冲击前缀稳定性？
2. 「触碰文件即注入」是逐轮易变内容，与 req:injection-chain#injection-pipeline-hard-constraints 的稳定段硬约束直接冲突——落地上要么进 append-only 消息（每轮多一段，token 成本谁付），要么放弃字节稳定（回到 #595）。
3. 不采纳的话，是否至少在 `specs --check` 里把 `globs` 校验挂上（req:consistency#check-scope-classes 明确「不校验 `globs`：无权威文件清单可对」）——0.7 的 `paths` 机制一旦流行，`globs` 悬空会成为新的引用腐化源。

### 6.2 存量与迁移的三个未验证项

1. **宿主侧文件不是读兼容的**：`.trellis/` 数据格式读兼容上游（§7 矩阵），但上游的 hook / agent / command 文件普遍内嵌 `python3 ./.trellis/scripts/task.py …` 调用，而 SpecRune 不提供 `.trellis/scripts/`。`specrune init` 覆盖到上游初始化过的仓库时，这些文件的命运（清理、并存还是变成坏引用）在本仓没有对应决策记录。建议做一次真实迁移演练并把结论写进规格。
2. ~~**`.agents/skills/specrune-channel/` 是孤儿**~~ **已消解（2026-10-05，req:cli-commands#safe-file-delete）**：`safe-file-delete` 首次投入使用，`AllMigrations()` 新增 12 条迁移条目（`.agents/skills/` 6 + `.pi/skills/` 6），内容哈希命中才删——改过 → `skip-modified`、缺失 → `skip-missing`、受保护 → `skip-protected`，当前模板仍拥有的路径不删。本次实测本仓 `.agents/skills/` 只剩 8 个活技能，channel 那批已不在盘上。**注意 `.pi/skills/` 那 6 条在多数仓库命中 `skip-missing` 属正常**（rename-dir 迁移已把它们搬走），保留条目是为覆盖「从未跑过 `--migrate`」的存量仓库
3. **`.trellis/workflow/agents/` 仍未纳管**：v0.1.2 移除了 agent 定义基建，req:scope#manifest-diff-not-done 明确「不改这一批」。本仓实测该目录在 git 历史里从未被创建过（`git log --all -- .trellis/workflow/agents` 为空），`core/` 内零引用——**对 SpecRune 自己经手过的仓库它是假想风险**，只对「手工塞过这个目录」的仓库成立，可手动删除

### 6.3 上游 0.7 仍在 beta（2026-10-13 复核：仍没转正）

req:engineering#risk-and-open-items 已列「上游格式演化」为风险。本次经 **npm registry 与 GitHub API 实测**复核了上游的真实发布状态，结论是**上游自 2026-09-29 起完全没动**：

| 项 | 2026-09-23 实测（req:scope#upstream-status） | 2026-10-06 复核 | 2026-10-13 复核 | 变化 |
|---|---|---|---|---|
| npm `latest` | 0.6.17（2026-09-11） | 0.6.17 | 0.6.17 | 无 |
| npm `beta` | 0.7.0-beta.4 | 0.7.0-beta.4 | 0.7.0-beta.4 | 无 |
| npm `rc` | — | 0.6.0-rc.0 | 0.6.0-rc.0 | 无 |
| Star / Fork | 14,784 / 841 | 14,875 / 852 | 14,927 / 856 | +52 / +15 |
| Open issues | 64 | 80 | 80 | 无 |
| 最后 push | — | 2026-09-29 | **2026-09-29** | 无 |
| 许可 / 归档 | AGPL-3.0 | — | AGPL-3.0 / 未归档 | 无 |

即：stable 线自 2026-09-11 起未发新版，beta 仍是 beta.4，仓库最后 push 已停在 **14 天前的 2026-09-29**。npm `time.modified` 停在 2026-09-11，即包面一个月无变动。**本清单的上游侧结论因此不需要重跑**——2026-09-27 读的那批 0.7 beta 文档描述的能力，到今天仍然只存在于 beta 通道；本次未重读上游文档站，属**有意沿用**而非遗漏。

本清单的上游侧结论取自 0.7 beta 文档，其中 Dynamic Spec Loading、Dynamic Workflow Switching、workflow 变体库都标注了平台限制（例如 OMP 扩展仍读全局 `workflow.md`、Snow 仍读全局 workflow）。**0.7 转正时这些限制大概率收敛，届时对比结论要重跑**——但从 open issues 自 10-06 起零增长、最后 push 停在 09-29 看，转正还没到日程上。

> **本清单的偏置方向**：上游静止而 SpecRune 在动（201 次提交），所以这份文档会**单向漂移**——过期的几乎必然是 SpecRune 侧那几列。本次校准的 5 处失实全部属此类（宿主数、校验类别数、挂账清单、基线版本、star/fork），上游侧无一失实。下次复核时按同样的方向预期：**先查 SpecRune 侧有没有漂移，再看上游有没有动**。

### 6.4 对比之外的自查：规格写了但代码未落地

以下不是「与上游对比」的格子，是枚举 SpecRune 实际命令面时顺带查出的规格↔代码偏差。本次（2026-10-06）逐条核验了前 7 条，并新增 4 条本次新查出的偏差。

| 规格承诺 | 代码状态 | 影响 |
|---|---|---|
| ~~内存缓存上限可配，防长跑无界增长~~ **已消解** | ~~只有磁盘侧 50 份快照上限；内存缓存无上限~~ → 常驻版曾以「桥内会话上下文缓存上限 256 条」收口（req:injection-chain#budget-tier-contract / req:architecture#bridge-no-cache）；per-call 改写后**进程内缓存整体删除**（req:architecture#bridge-no-cache 作废），无缓存即无无界增长的对象 | 🚫 已消解 |
| ~~崩溃恢复「连续失败 3 次后停止重试并在 TUI 明确告警」~~ **已消解** | ~~`EnsureDaemon` 无重试计数，无告警载体~~ → 熔断 3 次 / 冷却 30s **本来就实现在两个 TS 侧**（`MAX_SPAWN_FAILURES` / `RETRY_COOLDOWN_MS`），并被 req:architecture#bridge-degradation-contract 收为契约 | 🚫 已消解（前提本身是 daemon） |
| ~~`daemon.reload` 重载配置与规范索引~~ **已随守护进程一并删除** | 零调用者（方法常量 + handler switch，无客户端）——10 个死方法之一 | 🚫 已删除 |
| 用注入快照做前缀字节稳定的回归验证（req:engineering#risk-and-open-items） | req:injection-runtime#per-round-session-snapshot 补上了**逐轮稳定段**的自动化闸门：同段两次不落盘、变段落一份（`session_snapshot_test.go` + `TestHookServeRoundTrip` 家族）；稳定段 hash 即字节稳定的可观测口径。**子代理路径也已闭环（2026-10-06）**：`compile_stable_test.go` 锁首次基线、同段两次 `Stable=true`、变化段失配、角色分桶隔离（`injection-chain.md` §11 必测表已同步） | ✓ 已闭环 |
| 「上下文编译逻辑只存在于 Go 一处」（req:injection-chain#injection-pipeline-hard-constraints 单实现） | **已消解（2026-09-27）**：6 个 RPC 方法 daemon 已分发、CLI 一律本地直调（`workflow.phase` / `task.rename` / `task.validate` / `task.listContext` / `snapshot.get` / `snapshot.diff`）——跨进程自调用塌陷后**只塌成一条路径**，「同一逻辑两套路径」在结构上不再可能 | 🚫 已消解 |
| ~~`record.md` 出现在控制台任务产物枚举里~~ **已随 v0.4.0 控制台删除而消解** | 枚举随 `internal/console` 删除；常量 `FileRecord` 也已零调用方删除（2026-10-05，`10-05-dead-code-cleanup`），`record.md` 在 `core/` 内零出现 | 🚫 已消解 |
| ~~未登记在规格的已实现选项~~ **已登记（2026-10-06，req:cli-commands#option-registration-cleanup）** | `init --dir`、`init --json`、`snapshot show --full`、`inject --quiet`、`mem --include-children`、`session record --content-file/--stdin/--idempotency-key`、`context --mode` 取值清单已全部登记进 req:cli-commands#option-registration-cleanup（~~`console --no-daemon`~~ 读盘已升为唯一路径不再是选项，req:scope#what-is-in-scope；~~`daemon status` 的开机自启行~~ 随自启删除；~~`console --addr/--open`~~ 随 v0.4.0 控制台删除） | ✓ 已登记 |
| 解析但从不读取的选项 | ~~`update --json`、`uninstall --json`（声明即死，两文件内无 `boolFlag("json")`）；`task set-branch/base-branch/scope/meta` 的 `--json`（`taskSetField` 无任何 json 分支，req:task-set-status-pathway#set-status-contract 已自认是「同族怪癖」）~~ **六处已删（2026-10-06）**；~~`workflow --marketplace` / `-m` 被读但只用于触发硬错误「离线构建不可用」~~ **已删（2026-10-06）**：marketplace 有意不做（req:scope#explicitly-not-in-scope），恒不可用的 flag 是死面，误用走 stdlib 未定义 flag 路径（`TestWorkflowMarketplaceFlagIsGone` 锁裁决） | 低 |
| ~~`--json` 护栏只锁一个方向~~ **已补（2026-10-06）** | `json_style_test.go` 新增 `TestJSONFlagDeclarationsHaveReaders`：AST 扫描全部 `parseArgs` 声明，声明 `"json"` 的函数必须有读点；flags 原样下传的路由器进具名豁免名单（现仅 `mem.go:cmdMem`）。变异验证：声明加回即红 | ✓ 已闭环 |
| ~~`task help` 与实现不一致~~ **已修（2026-10-06）** | 帮助词表改四值、解绑描述改为真话（仅 canceled 解绑）、示例改 `completed`；`TestTaskHelpStatusVocabulary` 从 `TaskStatusValues()` 派生正向断言 + `\bdone\b` 负向黑名单 | ✓ 已修 |
| ~~`init` 的未文档选项~~ **已消解（2026-10-06，req:cli-commands#option-registration-cleanup）** | 三个选项（`--dir` / `--platform` / `--json`）已写进 initHelp 并由 `TestInitHelpListsImplementedFlags` 守护；五个别名（`--dev`、`--assignee`、`--desc`、`--root`、`--contextKey`）已删（全仓零使用核实），误用走正名报错自纠（req:cli-contract#cli-discovery-contract） | ✓ 已消解 |
| ~~`specs --check` 未接进 CI~~ **已接（2026-10-06）** | `speccheck_gate_test.go` 拿本仓真实规格树跑 `CheckSpecRefs`，非 `path-example` 问题即红；锚点缺失 `t.Fatal` 不跳过。缓存洞在调用层堵死：`Taskfile` test 首行前置 `-count=1` 聚焦跑 + 守护测试锁正则 | ✓ 已接 |
| ~~死常量 `trellis.DirContext` 全仓无引用~~ **已删（2026-10-05，`10-05-dead-code-cleanup`）** | 同批另删 `trellis.FileRecord`；两个常量在全仓（含 `core/` 与 spec）均零引用；同批另删 14 个零调用方符号 | ✓ 已删 |

---

## 7. 数据格式兼容矩阵

| 上游路径 / 字段 | SpecRune | 依据 |
|---|---|---|
| `.trellis/spec/**` | 读；init 预存在时整块跳过 | req:architecture#data-contract、req:scope#what-is-in-scope |
| `.trellis/tasks/**/task.json` | 读兼容任意 status；写加 `notes` / `set-status` / `meta` 等扩展字段；写侧状态收为四值（`done` 只读不写） | req:injection-chain#task-state-machine-binding、req:task-set-status-pathway#set-status-contract、req:task-lifecycle#terminal-state-done-merge |
| `.trellis/tasks/**/{prd,design,implement,record}.md` | 读 + 注入（固定顺序 prd → design → implement） | req:injection-chain#spec-layering-and-injection |
| `.trellis/tasks/**/{implement,check}.jsonl` | 读 + 校验（`task validate` / `list-context`） | req:scope#what-is-in-scope |
| `.trellis/tasks/**/research/*.md` | 读；经 manifest 引用进后续阶段 | req:injection-chain#subagent-dispatch |
| `.trellis/tasks/archive/<YYYY-MM>/` | 读 + 写（归档与 `list-archive`） | req:sessions-memory#archive-path-contract |
| `.trellis/workspace/<dev>/journal-N.md` | 读 + 写（`session.record`） | req:architecture#data-contract、req:architecture#daemon-rpc-retired |
| `.trellis/config.yaml` | 读自写 YAML 子集；已支持 `session_commit_message` / `max_journal_lines` / `session_auto_commit` / `hooks.*` / `packages` / `default_package` / `spec_scope` / `context_injection.*` / `prompt_injection.skip_keyword` / `codex.dispatch_mode` | `.trellis/config.yaml`、`core/internal/trellis/config.go` |
| `.trellis/workflow.md` | 读 + 写（模板切换） | req:scope#what-is-in-scope |
| `.trellis/.developer` | 读 + 写（init 交互、join 任务） | req:scope#what-is-in-scope |
| `.trellis/.version` / `.template-hashes.json` | 读 + 写 | `.trellis/` 实测 |
| `.trellis/.runtime/sessions/<key>.json` | 读 + 写 | req:injection-chain#task-state-machine-binding |
| `.trellis/scripts/**`（Python） | **不提供**；`mem extract --phase` 反而会解析其中的 `task.py create/start` 边界 | `core/internal/mem/phase.go` |
| `.trellis/.specrune/` | SpecRune 自有命名空间（快照 / 索引 / 状态），默认 gitignore，可整目录删除重建 | req:architecture#data-contract |
| ~~用户级 `SpecRune/`（缓存）与配置目录~~ **已随守护进程一并删除** | ~~套接字 / pid / 令牌 / 日志 / `repos.json`~~ → **终态只有仓库内 `.trellis/.specrune/` 一层**（快照 / 索引 / 状态）；per-call 后连 `.trellis/.runtime/` 下的缓存失效哨兵文件也不复存在 | req:engineering#runtime-directory-retired 墓碑、req:architecture#bridge-no-cache 作废 |

---

## 8. 上游缺陷修复对照（req:engineering#upstream-defect-fixes）

| 上游 issue | 问题 | SpecRune 对策 | 代码位置 |
|---|---|---|---|
| #549 / #608 | 会话身份跨嵌套继承导致任务误绑定 | 取消身份推断，绑定必须显式 | `trellis/active.go`、`session` 绑定文件 |
| #511 | 创建任务时静默覆盖进行中任务 | 冲突检测并报错 | `task create` |
| #415 | 多 worktree 合并时 Session 冲突 | 绑定文件按 worktree 天然隔离 | `.trellis/.runtime/sessions/` |
| #503 | Python 命令探测结果跨 OS 写死 | 无 Python 依赖，静态单二进制 | `core/go.mod` |
| #595 | 注入导致 prompt-cache 前缀不稳定 | 字节稳定硬约束 + 快照可验证（逐轮稳定段变化另落会话快照） | req:injection-chain#injection-pipeline-hard-constraints、req:injection-chain#injection-snapshot、req:injection-runtime#per-round-session-snapshot |
| #573 | 大量任务在无规范上下文下运行 | 零条目门控 + 显式 bypass | req:injection-chain#spec-layering-and-injection |
| #537 | 子代理派发被误用为 Skill | 派发接口类型化校验 | req:injection-chain#subagent-dispatch |
| #625 / #626 | 子进程退出码 0 但实际失败 | 终态由**所探测到的运输层**的终态体系判定并归一为四值词表，如实透传；NB 侧 `success:true` 不作成功证据，进程已退出却读不出成败词时按 failed 收敛并注「结果不可读」 | req:injection-chain#subagent-dispatch、req:subagents#transport-adapter-seam、req:subagents#transport-state-normalization |
| #627 | 子代理默认不开放搜索工具 | 工具集由 `.pi/agents/*.md` frontmatter 按角色声明 | req:scope#what-is-in-scope |
| #377 | slug 全局唯一 / 目录名冲突 | `task create --slug` 必填且校验拒 `MM-DD` 日期前缀、路径分隔符与 `..` | req:task-lifecycle#task-create-slug-required |
| #193 | 中文支持不足 | 全中文优先 | 全仓 |
| #567 | 任务引用路径穿越 | `ResolveTaskRef`（EvalSymlinks + within）收敛，`/api/task` 越界统一 404 | req:cli-commands#console-detail-contract |

---

## 9. 一句话总结

**SpecRune 用「窄而深」换掉了上游的「宽而全」**：它在注入正确性、运行时工程与流程自洽性上把上游的已登记缺陷逐条堵死，并做了上游没有的差异化能力（注入快照回放、两个真阻断的校验面、面包屑路由层、可插拔子代理运输层、CLI 契约、跨运行时统一的注入桥、规格对代码的机器断言），代价是平台覆盖从 22 降到 4、生态与定制面基本清空、以及三项需要主动复核的判断（动态规范加载、workflow 变体库、迁移兼容）。

四轮「上游一致性让位于本仓库实测事实」的裁决，形状完全一致：

| 轮次 | 裁决 | 推翻它的证据 |
|---|---|---|
| 1 | channel 运行时整体移除（13 子命令 → 墓碑） | `~/.trellis/channels` 零使用记录 |
| 2 | 常驻守护进程整层删除 | 它唯一不可替代的能力（req:injection-chain#injection-budget-tiers 缓存）只需要一个活得够久的进程，不需要一个跨进程共享的进程（req:architecture#injection-bridge-percall） |
| 3 | per-call 改写，把「活得够久的进程」这个前提也去掉 | 实测证明那笔缓存从未命中（req:architecture#bridge-no-cache / req:architecture#bridge-no-resident-state） |
| 4 | 只读控制台 API 整层删除 | fork 客户端改 Rust 直读 `.specrune/`，`/api/*` 失去唯一消费者（v0.4.0 / req:scope#goals） |

反向的一轮也成立：**v0.1.3 推翻了 v0.1.1「不设 `upgrade`」的裁决**（req:cli-commands#upgrade-command）——同一种形状，只是证据方向相反。所以这四条不是「越来越保守」，是同一条判据反复执行：留下能被实测支撑的部分，删掉不能的。

对比之外还有一笔内部账（§6.4）：**内存缓存上限、崩溃重试上限、6 个 RPC 方法两套实现这三条已随守护进程退役消解**（前两条本就实现在两个 TS 侧，第三条因跨进程自调用塌陷而不可能再发生）；随后 per-call 改写把进程内缓存整体删除，缓存上限连对象一起消失；channel skill 孤儿由 `safe-file-delete` 收口（req:cli-commands#safe-file-delete），14 个零调用方符号已清（2026-10-05）。

**§9 曾列的三笔挂账已全部闭环**（这三笔都不是「与上游比缺什么」，而是 SpecRune 自己对外承诺的东西没兑现；本次逐条回查了代码，三笔都有测试为证）：

| # | 当时的挂账 | 闭环凭据 |
|---|---|---|
| 1 | 子代理路径的字节稳定闸门——`context.compile` 的 `CompileResult.Stable` / `PreviousSnapshotID` 零测试断言，req:injection-chain#injection-pipeline-hard-constraints 在这一侧仍是口头承诺 | `compile_stable_test.go`（8KB）：锁首次基线、同段两次 `Stable=true`、变化段失配、角色分桶隔离。口头承诺已成行为锁定 |
| 2 | `specs --check` 没有自动触发路径，文档反复称它为「CI 闸门」却名不副实 | `speccheck_gate_test.go` 拿本仓真实规格树跑 `CheckSpecRefs`，非 `path-example` 问题即红、锚点缺失 `t.Fatal` 不跳过；经 `Taskfile` `test` 首行 `-count=1` 聚焦执行（堵死缓存洞）。CI 里 `task test` 必经此门 |
| 3 | `task help` 仍把 `done` 列为可用状态并演示 `set-status <ref> done`，照抄即报错 | `TestTaskHelpStatusVocabulary`：正向从 `TaskStatusValues()` 派生（白名单扩充时帮助不同步会先红，不焊死四值），负向 `\bdone\b` 词边界黑名单；扫描全文而非单行 |

**这次闭环暴露的教训值得留着**：三笔里没有一笔是「没做」，全是「做了但没人验证它真的在做」。文档里的「已接 CI」「已修」在补上测试之前都只是**声明**——而声明与实现的偏差恰好是本清单 §6.4 整节在追的东西。所以现在判断任何「已闭环」的条目，一律追问一句：**哪条测试锁住它？**答不上来的按未闭环记。

**接下来真正该盯的**（都不是欠账，是新长的）：

1. **动态规范加载**（§6.1）——上游 0.7 beta 的 `paths` frontmatter 与 req:injection-chain#spec-layering-and-injection 的裁决论据仍冲突，裁决未做。
2. **workflow 变体库**（§5 第 3 项）——多团队走不同流程时无处安放，未实现。
3. **存量迁移的真实演练**（§6.2 第 1 项）——宿主侧文件内嵌 `python3 ./.trellis/scripts/task.py`，`init` 覆盖到上游仓库时这些文件的命运仍无决策记录。
4. **Codex 宿主验收**（本文件头）——2026-10-18 已在 Linux / Codex 0.163.0 验证 hooks 信任、父子身份和长输出恢复；其它宿主版本与运行模式仍需独立验收，见 [验收报告](codex-host-acceptance.md)。
