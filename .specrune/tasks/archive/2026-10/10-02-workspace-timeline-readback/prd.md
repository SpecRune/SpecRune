# 让 workspace 时间线在后续工作中真正被引用

## Goal

`.trellis/workspace/` 的会话 journal 目前是**只写不读**的：每场会话为它付一次自动提交、一次索引重生成、一次轮转判断，1026 行正文没有一行进入过任何后续会话的上下文。本任务把它变成可读资产——注入最近会话摘要作为指针，新增 `specrune session log` 下钻命令（正确处理 journal-N 轮转），并给跨会话回忆建立 journal 与 mem 的分工。

## Confirmed facts

### 只写不读（已逐处核实）

- **注入只有路径与行数**：`core/internal/trellis/sessionctx.go:414-427` 的 `appendJournalSection` 输出 `## JOURNAL FILE` + `Active file` + `Line count`，三行，从不含正文。default / stable / volatile 三个渲染面都调它（`sessionctx.go:250` / `:287`），所以三条注入路径一律拿不到内容。
- **全仓零处读正文**：`.agents/` 与 `core/internal/trellis/assets/` 下 `workspace` 仅命中 `specrune-meta`（讲目录结构）与 `finish-work.md`（写）。唯一的跨会话回忆机制 `specrune-session-insight` 全文只指向 `specrune mem`，而 mem 读的是各宿主本地会话库（Pi JSONL / OpenCode SQLite），与 workspace 无关。
- **上游同款缺口，非 fork 所致**：上游 `common/session_context.py` 的 `get_context_text` 里 `## JOURNAL FILE` 段同样是 `Active file` + `Line count` 收尾。而上游文档写着 "Start a new session, and the AI knows what you did yesterday"，架构图把 `Session history from .trellis/workspace/` 画进输入端——宣传与实现不符，本任务修的正是这个缺口。

### 宿主实际走哪条注入面（决定了摘要放哪）

- OpenCode 插件发 `session.context` + `mode: "split"`（`core/internal/trellis/ocplatform/plugin.ts:452`），`plugin_contract_test.go:37` 把 `mode: "split"` 断言死；Pi 走 hook-serve 同理。**两条 hook 路径拿的都是 stable + volatile，不是 default。**
- default 模式只有手动 `specrune context`（即 `/trellis:start` 第 1 步）会打印。

### stable 段是摘要的合法归属

- stable 的定义是「会话内不变」（`sessionctx.go:263-274`）。journal 条目只在 finish-work 写一次，会话中途永不变，按定义属于 stable 而非 volatile。
- 现有测试 `TestRenderSessionStableExcludesVolatile`（`sessionctx_render_test.go:67-79`）只禁 `GIT STATUS` / `CURRENT TASK` / `ACTIVE TASKS` / `MY TASKS` / `JOURNAL FILE` 字样，新增 `## RECENT SESSIONS` 段可干净通过。

### 字段填充率极不均衡（决定了摘要取哪些字段）

本机 `journal-1.md` 实测 36 条：

| 字段 | 填充 | git log / ACTIVE TASKS 给不了的独有价值 |
|---|---|---|
| Title / Date / Task / Branch / Status | 36/36 | **任务归属**、**结果状态** |
| Git Commits | 35/36 | 与 commit 的对应 |
| Main Changes / Testing | 13/36 | 弱（git log 近似） |
| **Next Steps** | **11/36** | **「上次做到哪」的接续面包屑** |

根因在写侧：`assets/commands/finish-work.md:65-76` 第 4 步只传 `--title` / `--commit` / `--summary`；`--next-step` flag 存在（`core/internal/cli/session.go:47`）但命令文档从不传。那 11 条是当时 agent 即兴加的。

条目形状是契约而非排版（`session.go:1045-1050` 注释）：`## Session N: {title}` + 指纹标记 + `**Date**:` / `**Task**:` / `**Branch**:` + `### Summary` + `### Git Commits` + `### Status`。`### Next Steps` 渲染在 Status 段内（`session.go:1104` 追加在 `[OK] **Completed**` 之后）。

### 可复用的既有件

- `journalFiles()`（`session.go:514-541`）已按**数字后缀**升序排，正确处理了 `journal-10` 排在 `journal-2` 之后的问题——下钻命令直接复用，不重写。
- `sessionHeadingRe`（`session.go:93`）与 `journalTrailingRe`（`session.go:94`）可解析条目边界与文件编号。

## Requirements

### R1 注入最近会话摘要（stable 段）

- `RenderSessionStable` 在 `## PATHS` 之前插入 `## RECENT SESSIONS` 段，取当前开发者 journal 中**最近 3 条**条目（不足 3 条按实际条数）。
- 每条一行：`#<编号> <日期> · <标题> · [task=<任务>] · <状态> · <最近 commit 的 7 位短 hash>`。
  - **`task=` 只在与标题不相同时输出**（实现期按 dogfood 实测修正）。初版无条件输出，理由是「任务归属」被列为 git log 给不了的独有价值；实测发现写入侧把 `**Task**` 写成标题的副本（`session.go:1092` 的 `"**Task**: " + title`），打两遍纯浪费。但**历史条目未必同文**——Session 34 的标题是「删除 console API（fork 改 Rust 直…」，其 Task 是「删除 console API（52mzd fork 改 Rust 直读磁盘…」。所以判据是「不相等才输出」，不是删掉这一栏。
  - 结论随之修正：**任务归属实际由标题承载**（标题就是任务名），`task=` 栏在多数条目上不提供额外信息。原稿「摘要含 git log 给不了的独有价值 = 任务归属 + 状态」中的任务归属一栏，应理解为由标题承载。
- **`next:` 只挂在最新一条上**（实现期修正）。更早的 Next Steps 是历史事实而非待办，显示它会诱导模型执行已过期的动作；实测它在 3 条摘要里占约 90 字节。
- 摘要**不注入 `### Summary` 正文**——实测最长的 Summary 是一整面墙，无条件注入会挤爆上下文预算。
- `Next Steps` 缺失时静默省略（旧条目不报错、不刷警告）。
- 无 journal 文件或未初始化时该段整体省略，不输出空标题。
- 体积：验收线 300–500 字节，**实测 462 字节**（本仓标题全中文，一个字 3 字节。初版实测 822 字节，靠「去掉与标题重复的 task 栏 + next 只留最新 + 提示语合并为一行」降进验收线——三处都是先站得住、顺带省字节，不是为凑数字而砍）。
- **不进 default 模式**：`TestRenderSessionTextDefaultByteStable`（`sessionctx_render_test.go:58`）逐字节锁死且注明与上游对齐，default 保持一字不变，因此不登记规格偏差。

### R2 新增 `specrune session log` 下钻命令

- `specrune session log` 是 `session` 族的第二个子命令（该族当前只有 `record`；`core/internal/cli/session.go:14-19` 的注释已说明「读」与「写」分立是有意的）。
- 默认输出最近 3 条会话的摘要行，格式与 R1 注入一致——同一份渲染，两处复用，不各写一套。
- 选项：
  - `-n <条数>`：条数，默认 3。
  - `--grep <关键词>`：跨**全部** journal 文件（`journal-1.md` … `journal-N.md`）按编号升序扫描条目，输出命中条目的标题行与命中上下文。
  - `--session <编号>`：输出该条完整正文。
  - `--json`：结构化输出，供程序消费。
- **跨文件排序复用 `journalFiles()`**，不得按文件名字典序处理。
- 无 journal 时输出明确提示，不静默返回空。

### R3 补写侧：让接续能力成立

- `assets/commands/finish-work.md` 第 4 步的命令补上 `--next-step`，并在正文里说明「下一步接着做什么」这一项的用途（供下次会话接续，不是给本次会话看）。
- 该步骤同时说明：已有 journal 的旧条目不会补写 `Next Steps`，摘要里缺失属正常，不视为错误。

### R4 建立 journal 与 mem 的分工

- `assets/skills/specrune-session-insight/SKILL.md` 重写：加一张分流表——journal 管「做过什么 / 属于哪个任务 / 结果如何 / 接到哪」（便宜、已蒸馏、进版本库、跨机器跨宿主），mem 管「为什么这么定」（原始对话、单机、宿主私有、可被清理）。
- 明确先后顺序：问「做过什么 / 谁动过 / 接到哪」先 journal；问「为什么这么定」才 mem。顺序错了两边都拿不到最优答案——journal 的摘要有损，mem 跨库搜索常捞出无关会话。
- `specrune mem` 的既有命令与语义一字不改。

### R5 路由铺到两个流程点

- `assets/skills/specrune-brainstorm/SKILL.md` 规划流程第 2 步（现为 `specrune mem search "<topic>"`，`SKILL.md:51`）补上 journal 一路，指向 `specrune-session-insight`——brainstorm 重跑风险是 journal 最该被读的场合。
- `assets/skills/specrune-break-loop/SKILL.md` 第 2 节「Why earlier fixes failed」补一行先查历史同款问题。
- 两处均以一行指回 `specrune-session-insight` 为限，不复制其内容。

### R6 同步已安装副本

模板（`core/internal/trellis/assets/`）改动后，`.agents/skills/`、`.opencode/`、`.pi/` 下的安装副本须同批更新，保持 `.trellis/.template-hashes.json` 一致。

## Acceptance Criteria

- [ ] `specrune context --mode stable` 输出含 `## RECENT SESSIONS`，最多 3 行摘要，体积 300–500 字节
- [ ] 摘要每行含任务归属与状态；`### Summary` 正文不出现在注入里
- [ ] 有 `Next Steps` 的条目摘录首条，缺失的静默省略
- [ ] 无 journal / 未初始化时 `## RECENT SESSIONS` 整段消失
- [ ] `specrune context`（default 模式）输出与改动前逐字节一致（`TestRenderSessionTextDefaultByteStable` 不改即通过）
- [ ] `TestRenderSessionStableExcludesVolatile` 仍通过（新增段名不在其禁用词表内）
- [ ] `specrune session log` 默认输出最近 3 条；`-n 1` / `-n 10` 生效
- [ ] 跨 11 个以上 journal 文件时，`--grep` 输出的条目编号严格升序（数字序，非字典序）
- [ ] `specrune session log --session <编号>` 输出该条完整正文
- [ ] `specrune session log --json` 输出合法 JSON
- [ ] 无 journal 时 `specrune session log` 输出明确提示且退出码为 0
- [ ] `finish-work.md` 第 4 步含 `--next-step`；实际跑一次 `session record` 确认新条目摘录里出现 `next:`
- [ ] `specrune-session-insight` 含 journal / mem 分流表与先后顺序说明
- [ ] `specrune-brainstorm` 第 2 步与 `specrune-break-loop` 第 2 节各有一行指向 `specrune-session-insight`
- [ ] 模板与安装副本**内容**一致：`git diff --no-index --ignore-cr-at-eol` 对 7 个安装副本逐一无差异（字节差为 Windows CRLF，属宿主换行分组，不是漂移）
      - ~~`specrune update` 报无漂移~~ **该判据不成立，改判**（2026-10-02 实现期）：改资产时同步手改安装副本必然让 `.template-hashes.json` 的记录哈希陈旧，`update` 据此把这 7 个文件报成「被你改过」——**这是本仓既有状态**（`.trellis/workflow.md` 在本任务之前就已在该列表里，上游 d08d0b3 同样是「模板×2 与安装副本同批」）。刷新哈希需跑 `specrune update --yes`，它会连带重写本任务不涉及的 `.trellis/workflow.md`，代价不对等，故不做。已登记为需求规格 §33.5
- [ ] `cd core && go build ./... && go test -count=1 ./...` 全绿

## Out of Scope

- **不给 console 加会话历史视图**：`docs/需求规格.md:1017`（§18.3）已把「会话历史内容查看」列为非目标，理由是 `specrune mem` 已覆盖。本任务不撤销该判定。
- **不把 journal 注入子代理**：`implement.jsonl` / `check.jsonl` 是人工策展的规范清单，journal 是历史不是规范，混入会污染子代理上下文。
- **不改 `max_journal_lines` 与轮转策略**：轮转本身工作正常。
- **不追溯补写旧条目的 `Next Steps`**：36 条历史里 25 条缺失，回填要么靠猜要么靠 `mem` 重读，成本高于收益。
- **不改 `specrune mem` 的实现**：分流只改 skill 路由文本。
- **不给摘要加配置开关**（如「注入几条」写进 config.yaml）：一个常量够了，等真有第二个消费者再说。

## Key Decisions

| 决策 | 选择 | 理由 |
|---|---|---|
| workspace 的角色 | 跨会话时间线 | spec 管「该怎么做」、task 管「这次做什么」、journal 管「发生过什么」，三者语域不重叠；且 journal 已蒸馏进版本库，跨机器跨宿主可读，这是 mem 给不了的 |
| 机制 | 注入指针 + 下钻命令 | 只注入则轮转后拼接留给模型；只加命令则重蹈「写了没人叫它读」的覆辙 |
| 注入面 | 只进 stable | OpenCode / Pi 都走 split，stable 是零成本覆盖；default 保持逐字节对齐上游 |
| 注入字段 | 满填充字段 + 读侧补写侧 | 只用满填充字段则「接续」缺一半；补 `--next-step` 后接续能力成立 |
| 路由范围 | 分流表 + 两处钩子 | brainstorm / break-loop 会被流程强制加载但不会自发去拿 session-insight，需要一行指引 |

## Risks

- **摘要常被无视**：注入不等于被读。对策是 R4 分流表 + R5 两处钩子，让「什么时候该读」有明确触发条件，而非指望模型自发联想。
- **上下文膨胀**：stable 段每轮都在。300–500 字节是硬上限，超出即削减条数而非加字段。
- **`Next Steps` 长期为空**：改了写侧但旧条目不会补，短期内摘要里仍多数没有 `next:`。这是接受的代价（见 Out of Scope），不因此加缺失告警。

## Open Questions

无。用户已就角色、机制、注入字段与写侧、路由范围、注入面五项作出裁决。