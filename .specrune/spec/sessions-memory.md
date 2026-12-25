# 会话记录与记忆检索

## 注入上下文的归档路径自发现（PATHS Archive 行） {#archive-path-self-discovery}

### 契约 {#archive-path-contract}

SESSION CONTEXT 的 `## PATHS` 段在 Spec 行后追加静态一行 `Archive: .specrune/tasks/archive/<YYYY-MM>/`；静态文本不破坏稳定段逐字节不变（req:injection-chain#injection-pipeline-hard-constraints）。这是对「与上游逐字对齐」约定的显式偏离（登记偏差）：一行静态路径消灭一类反复出现的路径幻觉，收益大于逐字一致的边际价值。仅改文本渲染，`--json` 不动。

验证：go test ./internal/specrune（RenderSessionText 的 PATHS 四行断言）。

### 非目标 {#archive-path-non-goals}

不改 workflow.md 与技能文档；不给 `task list-archive` 帮助加路径（属 req:cli-contract#cli-self-discovery-contract 范畴）；不在注入文本里列归档内容（易变状态禁入注入块）。

验证：人工审阅（边界声明，不可机械判定）。

### 守护机制 {#archive-path-guard}

渲染测试断言 PATHS 段 Workspace / Tasks / Spec / Archive 四行齐备，Archive 行逐字符等于契约文本；缺一即红——防后人把它当对齐缺口删回去。

验证：go test ./internal/specrune（PATHS 渲染断言）。

## workspace 会话 journal 的读侧：时间线注入 + `session log` {#workspace-session-journal-read}

### 角色定位与机制 {#journal-read-role}

**角色：跨会话时间线**——做过什么、属于哪个任务、结果如何、接到哪。与活规格（该怎么做）、tasks（这次做什么）语域不重叠。机制是「注入指针 + 下钻命令」：只注入则轮转后的跨文件拼接留给模型，只加命令则写了没人读。

- 注入面走 volatile 段：两条 hook 路径都走 stable/volatile 拆分，不经过 default；时间线不能进 stable——记录会被并行会话或手动写入改动，而 stable 在 system prompt 里，一次变化让整段重算。
- default 逐字节不变（与上游对齐），因此不登记为上游偏差。
- 段名用 `## RECENT SESSIONS`，避开 stable 禁用词。
- `session log` 排序复用既有 journal 排序（按数字后缀升序），不重写第二份实现；选项 `-n` / `--grep` / `--session` / `--json`。

验证：go test ./internal/specrune ./internal/cli（时间线注入与 session log 排序断言）。

### 字段取舍与体积 {#journal-read-fields}

注入段约 300–500 字节：`task=` 只在与标题不同时输出（写入侧常填标题副本）；`next:` 只挂最新一条（更早的是历史事实，显示会诱导执行过期动作）；提示语合并为一行（选项形式在 help）。两条教训：去重判据必须是**原文**相等，截断只用于显示；`Task` 并非恒等于标题，归属实际由标题承载。摘要不进注入正文；`Next Steps` 缺失静默省略。

验证：go test ./internal/specrune ./internal/cli（注入字段与体积断言）。

### 与 `mem` 的分工 {#journal-read-vs-mem}

写侧同步传 `--next-step`（此前 flag 存在却从不传，填充率低是写侧缺口）。跨会话回忆顺序不可颠倒：`session log`（已蒸馏、进版本库、跨机器）答「做过什么/结果如何」；`specrune mem`（原始对话、单机、宿主私有）答「当初为什么那么定」。路由只在 `specrune-update-spec` 第 3 步一处，其它步骤回指。

验证：人工审阅（路由约定，不可机械判定）。

### 磁盘格式未变 {#journal-read-disk-format}

`Next Steps` 渲染早已存在，本节只让命令开始传值；落盘形态与 `index.md` 摘要表不改（改它是磁盘格式变更且对注入零帮助）。模板哈希有意不刷新：同批手改安装副本会让哈希记录陈旧，而 `update --yes` 会连带重写无关文档。

验证：go test ./internal/specrune（磁盘格式与模板哈希断言）。

### 守护机制 {#journal-read-guard}

接线必须有从磁盘出发的真实入口测试（解析层与渲染层各自为政时中间赋值没人测，变异验证曾让两包全绿而注入少整段），并分别断言 volatile 有、default 无；顺序按数值不按字典序（字典序条数齐全而顺序全错，看起来正常）；skill frontmatter 的 `description` 必须宿主可解析（`: ` 会让宿主静默不注册技能）且 `name` 与目录名一致；退出码：查无结果 0 + 提示，`--session` 未命中 1，参数组合非法 2；`--json` 空值归一成 `[]`。

验证：go test ./internal/specrune ./internal/cli（时间线接线、顺序、frontmatter、退出码与空值形状断言）。

### 写侧已废弃 {#journal-write-side-retired}

`journal-N.md` 不再追加、开发者 `index.md` 不再生成、轮转与跨分支取号删除。会话收尾改写逐会话记录（req:sessions-memory#session-record-authoritative），既有 journal 由一次性转换迁走，读侧只认记录（req:sessions-memory#read-side-single-generation）。本节读侧接口与输出形状继续有效。

验证：人工审阅（废弃声明；行为由 go test ./internal/specrune 的 journal 转换与读侧断言覆盖）。

### JOURNAL FILE 注入段已删 {#journal-injection-removed}

`## JOURNAL FILE` / `Active file` / `Line count` 注入段随存储改造删除：journal 不再追加与轮转，行数无意义，三个渲染面都不再出现；随之成为孤儿的取活跃文件与数行函数一并删除。判据：一个注入段的读者消失时，段与它唯一的数据源一起删，不留空壳。

验证：go test ./internal/specrune（稳定/易变段不含 JOURNAL FILE 断言）。

---

## 任务记录 worktree 路径 {#task-worktree-path-record}

来源 issue #12：只做「记录 + 展示」，**不**建树、不清场、不设门禁。

### 行为 {#worktree-path-behavior}

- **写入**：`task start` 时若当前 checkout 是 linked git worktree 且该任务 `worktree_path` 为空，写入当前 worktree 根的绝对路径。
- **不写**：主检出内 `start` 不动该字段（保持 `null`）。
- **不覆盖**：非空时绝不改写，与 `branch` 同纪律。
- **宽容失败**：写入失败不让 `start` 失败（退出码 0），以警告报告，字段未改动。
- **展示**：`context`、`task show`、`task start` 人读输出在有值时各增一行；`context --json` 与任务摘要 JSON 增加 `worktreePath`，空值省键；无值时所有输出与改动前逐字节相同。

验证：go test ./internal/specrune ./internal/cli（worktree 识别、写入与展示断言）。

### 判据与锚点 {#worktree-path-criteria}

判定用 `MainWorktreeRoot` 作探测器；写入值始终是 `repoRoot` 且只填空值；唯一写入点是 `recordStartState`（与 `branch` 同一次读写、同一容错）；展示读原始 JSON 的 `worktree_path`。磁盘语义以 req:core/disk-format#task-json-keys 为准。

验证：go test ./internal/specrune ./internal/cli（单一写入点与判定断言）。

### 明确不做（Out of Scope） {#worktree-path-out-of-scope}

不开删 git worktree；归档不自动清场或报告残留；`start` 不检测「另一 worktree 已占用同一任务」；不做相对路径便携化；不加 CLI 子命令或开放手工改该字段（只由 `start` 自动写）。

验证：人工审阅（边界声明，不可机械判定）。

### 风险与留痕 {#worktree-path-risks}

可见性：记录写进发起 `start` 的 checkout 的 `task.json`，依赖「在 worktree 内执行 start、记录随任务提交」的使用假设。绝对路径含机器本地信息，与 creator/assignee 同量级，用户已接受。回滚：纯新增字段值，老代码忽略该键，无数据损坏。

验证：人工审阅（风险记录，不可机械判定）。

## `mem search` 评分与作用域契约

> 已拆到 req:mem-search-scoring#mem-search-scoring。

## 逐会话权威记录与派生读取投影 {#session-record-authoritative}

### 背景与定位 {#record-background-positioning}

旧存储层把会话收尾写进共享 journal（追加、有轮转上限）与开发者 index（整体重写、跨 worktree 人工择一侧、并行 last-writer-wins）。本节以**逐会话独立记录**取代两者：每条记录可稳定寻址，并行会话与 worktree 合并退化为「合并两个不同文件集合」，冲突面归零。

- 记录是权威记忆；不再有索引文件，浏览/检索走 `session log`，机器上下文走注入段。
- 显示序号 `#N` 是投影视图，不是存储值；稳定 ID 才是唯一寻址。
- 身份降为记录内元数据：记录路径不含开发者名；无身份时 `developer` 为空，记录照常可写（延续 req:injection-chain#injection-core-mechanisms 的无身份优雅降级）。

验证：人工审阅（存储模型说明；行为由 go test ./internal/specrune 的记录测试覆盖）。

### 记录契约 {#record-contract}

路径 `.specrune/sessions/<id>.md`，`<id>` 为 UTC 时刻 + 4 位随机 hex（文件名排序即时间序，同秒冲突查重换随机位）。记录 = YAML 风格键值 frontmatter（`schema` / `id` / `session` / `created` / `developer` / `platform` / `branch` / `task` / `status` / `title`） + 与旧 journal 同构的正文章节（Git Commits / Summary / Main Changes / Testing / Next Steps）。frontmatter 是无嵌套键值子集，未知键读侧保留；结构版本不兼容变更时递增，读侧对未知版本尽力解析；畸形记录（缺闭合定界或 id）读取时跳过该条、不整体失败（用户数据可能被手改）。

验证：go test ./internal/specrune（记录格式、未知键与畸形记录断言）。

### 无索引文件 {#record-no-index-file}

不生成任何索引文件：旧开发者 index 与工作区总索引一并解除跟踪（加 gitignore 规则并 `git rm --cached`，本地文件与 git 历史保留）。理由：index 是 journal 的派生投影、无脚本消费，删除跟踪零信息损失。不新建缓存，查询直接读记录与旧 journal。

验证：go test ./internal/specrune（不生成索引与 gitignore 规则断言）。

### 写侧流程与重试收敛 {#record-write-flow-retry}

会话收尾：组记录 → 重试收敛（记录头带 `session`；已有同 `session` 且 `status` 为 `Pending` 的记录则覆盖同一条文件、沿用原 id 与 created，否则新生成；同 session 的 `Completed` 不动——它不是重试）→ 首次写入才建 `.specrune/sessions/`，原子写 → 自动提交只 stage 新记录与当前任务目录 → 默认 `Completed`，自动提交被 gitignore 挡住或失败时改写 `Pending`（落盘未提交），重跑同 session 覆盖并重试；当前在任务的 `base_branch` 上而任务记着另一工作分支时同样跳过自动提交（收尾提交随任务 PR 落地，req:task-lifecycle#wrapup-rides-the-pr）：落盘、`Pending`、命令非零退出，回工作分支重跑即收敛。不再：追加 journal、生成 index、跨分支取号、并行 worktree 告警。

验证：go test ./internal/specrune ./internal/cli（重试收敛、Pending 与分支跳过断言）。

### 读侧双代聚合与投影序 {#record-read-dual-generation}

已废弃（2026-10-09）：双代聚合由 req:sessions-memory#read-side-single-generation 取代，读侧只聚合 `.specrune/sessions/<id>.md`。

验证：人工审阅（废弃记录；现行行为见单代读侧断言）。

### init 与迁移 {#record-init-migration}

fresh 安装不铺 journal/index 模板、不写 `.gitattributes` 归并规则、不预建 sessions 目录。既有仓库：旧 journal 一次性迁移为记录（req:sessions-memory#journal-to-session-conversion），读侧收敛为单代（req:sessions-memory#read-side-single-generation），旧 index 解除跟踪（req:sessions-memory#record-no-index-file）。`import` / `update` 撤除旧归并规则（req:engineering#legacy-merge-union-removed）。

验证：go test ./internal/specrune（init 不预建、.gitattributes 撤除断言）。

### 身份元数据化 {#record-identity-metadata}

`Developer()` 职责收窄为：记录内 `developer` 元数据、任务 assignee 默认值、MY TASKS 过滤。不再路由任何写入路径——记录目录全局、与开发者名无关。清空开发者文件且无环境变量时收尾仍能写记录，`developer` 字段为空。

验证：go test ./internal/specrune ./internal/cli（无身份写记录断言）。

---

## 旧 journal → 逐会话记录的一次性转换 {#journal-to-session-conversion}

### 定位 {#conversion-positioning}

`import` 把旧 journal 逐块转成逐会话记录（格式见 req:sessions-memory#record-contract 与 req:core/disk-format#session-record-file）。journal 语料的解析知识只留在这次一次性转换里，运行期读路径不再需要它。

验证：人工审阅（定位说明，不可机械判定）。

### 契约 {#conversion-contract}

- **来源**：枚举 `.specrune/workspace/*/journal-*.md`（多开发者全遍历），`developer` 取目录名；解析复用读侧同一个解析器。
- **逐字保留**：每个可解析块转成一条记录，正文是该块原文；frontmatter 只搬 title/Task/Branch/Status，Date 派生 created（缺 Date 合成最旧日期）。
- **保序**：created 严格递增，迁移后排序与迁移前逐条一致；无 Date 的块排最前。
- **幂等**：frontmatter 记来源键（developer|fileNum|seq），已存在即跳过；重复转换不新增、不改写。
- **坏块不拖垮整批，也不删源**：无标题或文件内无块跳过后逐条计进 import 报告（来源 + 块序 + 原因）。含坏块的源文件保留不删，保留按文件粒度，同文件好块照常转换；清理成功后 workspace 整树删除（index 是派生投影不另迁移），有保留项时整棵保留现场并如实报告。
- **触发**：旧根与新根两条 `import` 路径各执行一次（新根见 req:sessions-memory#specrune-repo-conversion）。

验证：go test ./internal/specrune ./internal/cli（转换逐字保留、排序、幂等与坏块保留断言）。

### `--dry-run` {#conversion-dry-run}

`--dry-run` 在既有报告外追加「将转换 N 条记录；将跳过 M 个坏块」，不落盘。

验证：go test ./internal/cli（dry-run 报告与不落盘断言）。

---

## 读侧收敛为单代 + 补齐 sessions 保护 {#read-side-single-generation}

### 读路径只认逐会话记录 {#read-single-generation}

运行期读路径不再读旧 journal：时间线只聚合 `.specrune/sessions/<id>.md`，按 created 稳定排序投影 `#N`（缺 created 视为最旧，同刻以记录 ID 兜底）。既有查询函数签名不变，正文恒返回记录文件全文。legacy journal 解析只保留在一次性转换器内，读侧不再引用。

验证：go test ./internal/specrune（单代读路径与排序投影断言）。

### `.specrune` 仓库的转换入口 {#specrune-repo-conversion}

任何已是 `.specrune` 的仓库跑 `import`，也在备份之后、补缺之前执行幂等的 journal→记录转换——只要旧 journal 还在（含本仓自身）。幂等判据仍是来源键；已转换条目跳过，源 journal 仍移除（原件在 import 全量备份中）。新根 `--dry-run` 同样追加转换预览，不落盘。

验证：go test ./internal/cli ./internal/specrune（新根 import 转换与 dry-run 断言）。

### `sessions/` 的保护与清单排除 {#sessions-protection-manifest-exclusion}

`.specrune/sessions/` 是用户数据（权威记忆），与 workspace/tasks/spec 同级：进 `ProtectedPaths`（任何模板/迁移动作不得触碰）；进哈希排除模式（不进 `.template-hashes.json`，故 `update` 的「不再分发」差集不会误报记录为孤儿）。

验证：go test ./internal/specrune（保护路径与哈希排除断言）。

---

## session log 时间线视图：`--timeline` {#timeline-view-contract}

`session log --timeline` 是同一批会话条目的升序（旧→新）视图：一记录一行，行格式 `<日期> <#编号> <状态> <标题>`，空字段省略、标题不截断（截断会切掉 grep 要找的词）。默认全部条数（列表默认 3 条）；显式 `-n N` 取最近 N 条仍正序；`--grep` 命中集与既有相同，只换渲染，零命中仍是 0 + 提示；`--json` 输出升序数组，复用列表检查点（req:core/cli-command-surface#json-bypass-discipline 计数不变）；`--timeline` 与 `--session` 同用、`-n` 非法均为用法错 2；无记录 0；非 TTY 或 `--json` 零 ANSI。

不引入存储侧「首行前缀契约」：记录首行是 frontmatter 定界，前缀会冲突并造出第二格式；可 grep 的稳定形态落在视图上，磁盘格式零改动。

验证：go test ./internal/cli（timeline 渲染、-n/-grep/--json 与退出码断言）。

## 附录

> 来历、权衡与实测记录；判据与契约在正文，锚点位置未变。

### 背景 {#archive-path-background}

2026-09-26 实录：agent 要读已归档任务的 task.json，从注入的「Tasks: .specrune/tasks/」外推出不存在的归档路径而失败；真实路径只写在 workflow.md 与技能文档，每会话必达的注入文本没有它，冷启动只能猜。同类问题见 req:cli-contract#cli-self-discovery-contract。

验证：人工审阅（历史记录）。

### 背景：journal 此前只写不读 {#journal-read-background}

旧 `.specrune/workspace/<dev>/journal-N.md` 从未进入后续会话上下文：注入只给路径与行数，全仓零处读正文，上游同款缺口；代价是每场会话白付一次自动提交、一次索引重生成与轮转判断。调查记录留在会话历史。

验证：人工审阅（历史记录）。
